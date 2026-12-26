package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/packs"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

// order is a set of addons to install in one step.
type order struct {
	ids      []string
	kind     client.Kind
	label    string
	pack     *pack                     // The pack to make active, if the addons come as one.
	releases map[string]source.Release // Versions other than the newest.
	pin      bool                      // Stay on those versions.
	disable  []string                  // Turn off with it, such as an addon that does the same job.
	enable   []string                  // Turn on with it.
}

func (m *model) setTasks(change func(map[string]task)) {
	tasks := maps.Clone(m.tasks.GetUntracked())
	change(tasks)
	m.tasks.Set(tasks)
}

func (m *model) fail(errs map[string]error) {
	failed := maps.Clone(m.failed.GetUntracked())
	maps.Copy(failed, errs)
	m.failed.Set(failed)
}

// start downloads and installs an order. Addons that fail are left out and say why; the others go in.
func (m *model) start(o order) {
	c := m.game.GetUntracked()
	if c == nil {
		return
	}
	state := m.state.GetUntracked()
	ids := append(setup.Missing(m.catalog, o.ids, m.folders.GetUntracked()), o.ids...)
	ids = slices.DeleteFunc(ids, func(id string) bool { _, running := m.tasks.GetUntracked()[id]; return running })
	var fetch []string
	for _, id := range ids {
		in, have := state.Addons[id]
		// A pack leaves its addons that are current alone and only turns them on.
		if _, newer := m.update(id); o.pack != nil && have && !newer && in.Origin != client.OriginAdopted {
			continue
		}
		if m.queryOf(id).Repo != "" {
			fetch = append(fetch, id)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	failed := maps.Clone(m.failed.GetUntracked())
	m.setTasks(func(t map[string]task) {
		for _, id := range fetch {
			t[id] = task{}
			m.cancels[id] = cancel
			delete(failed, id)
		}
	})
	m.failed.Set(failed)
	m.err.Set(nil)

	unknown, wants := map[string]source.Query{}, map[string]setup.Want{}
	known, v := m.knownNow(), m.versionNow()
	for _, id := range fetch {
		w := setup.Want{ID: id, Name: m.info(id).Name, Query: m.queryOf(id), Release: o.releases[id]}
		if o.pack != nil {
			w.Packs = []string{o.pack.id}
		}
		if w.Release.URL == "" {
			w.Release = known[id].Release
			// Installing what an old check found would skip a release that fixes it.
			if w.Release.URL == "" || time.Since(known[id].At) > m.every || known[id].Err != nil {
				unknown[id] = m.queryOf(id)
			}
		}
		wants[id] = w
	}
	src, known, games := m.source, maps.Clone(known), m.games.GetUntracked()
	m.spawn(func(app context.Context) {
		defer cancel()
		stop := context.AfterFunc(app, cancel)
		defer stop()
		errs := map[string]error{}
		found := setup.Check(ctx, src, unknown, known)
		var list []setup.Want
		for _, id := range fetch {
			w := wants[id]
			if f, ok := found[id]; ok {
				w.Release = f.Release
				if f.Err != nil && w.Release.URL == "" {
					errs[id] = f.Err
					continue
				}
			}
			list = append(list, w)
		}
		percent := map[string]int{}
		items, bad := setup.Fetch(ctx, src, list, m.cache, func(id string, share float64) {
			m.cx.Post(func() {
				// The window redraws only for a visible step.
				if n := int(share * 100); n != percent[id] {
					percent[id] = n
					m.setTasks(func(t map[string]task) {
						if _, ok := t[id]; ok {
							t[id] = task{share: share}
						}
					})
				}
			})
		})
		maps.Copy(errs, bad)
		var result client.Result
		var err error
		applied := false
		if ctx.Err() == nil && (len(items) > 0 || (o.pack != nil || len(o.enable) > 0) && len(errs) == 0) {
			m.cx.Post(func() {
				m.setTasks(func(t map[string]task) {
					for _, it := range items {
						t[it.ID] = task{share: 1, installing: true}
					}
				})
			})
			m.changing.Lock()
			result, err = m.apply(c, o, items)
			m.changing.Unlock()
			applied = err == nil
		}
		_ = source.Prune(m.cache, archives(games), cacheLimit)
		show, cancelled := m.read(c), ctx.Err() != nil
		m.cx.Post(func() {
			m.setTasks(func(t map[string]task) {
				for _, id := range fetch {
					delete(t, id)
					delete(m.cancels, id)
				}
			})
			m.learn(v, found)
			show()
			if !cancelled {
				m.fail(errs)
			}
			if err != nil {
				m.err.Set(err)
			}
			if len(errs) > 0 && !cancelled {
				m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastError, Title: locales.SomeFailed(m.cx, len(errs)), Description: m.hint(result), Duration: 10 * time.Second})
			} else if applied {
				m.told = nil
				m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: m.kindTitle(o.kind, o.label), Description: m.hint(result), Duration: 10 * time.Second})
			}
		})
	})
}

// apply puts the downloaded addons into the game.
func (m *model) apply(c *client.Client, o order, items []client.Item) (client.Result, error) {
	change := client.Change{Kind: o.kind, Label: o.label, Put: items, Enable: o.enable}
	state, err := c.State()
	if err != nil {
		return client.Result{}, err
	}
	if o.pack != nil {
		change = setup.Switch(state, o.pack.id, o.pack.members)
		change.Label, change.Put = o.label, items
	}
	for _, id := range o.disable {
		if a, ok := state.Addons[id]; ok && !a.Disabled && !slices.Contains(change.Disable, id) {
			change.Disable = append(change.Disable, id)
		}
	}
	result, err := c.Apply(change)
	if err != nil {
		return result, err
	}
	if o.pin {
		for _, it := range items {
			if err := c.SetPin(it.ID, it.Version); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

// archives are the checksums of what is installed in the games, whose downloads repair it without a network.
func archives(games []*client.Client) []string {
	var out []string
	for _, c := range games {
		state, err := c.State()
		if err != nil {
			continue
		}
		for _, a := range state.Addons {
			if a.SHA256 != "" {
				out = append(out, a.SHA256)
			}
		}
	}
	return out
}

func (m *model) cancel(id string) {
	if stop, ok := m.cancels[id]; ok {
		stop()
	}
}

// hint says how an open game takes up what changed.
func (m *model) hint(r client.Result) string {
	switch {
	case !m.running.GetUntracked():
		return ""
	case len(r.Removed) > 0:
		return locales.HintRestart(m.cx)
	case len(r.New) > 0:
		return locales.HintNew(m.cx)
	}
	return locales.ReloadHint(m.cx)
}

// install installs one addon, first asking when another does the same job.
func (m *model) install(id string) {
	a := m.info(id)
	o := order{ids: []string{id}, kind: client.KindInstall, label: a.Name}
	var rivals, names []string
	for _, r := range a.Conflicts {
		if in, ok := m.state.GetUntracked().Addons[r]; ok && !in.Disabled {
			rivals, names = append(rivals, r), append(names, in.Name)
		}
	}
	if len(rivals) == 0 {
		m.start(o)
		return
	}
	list := m.list(names)
	m.ask(question{title: locales.ConflictTitle(m.cx, a.Name), body: locales.ConflictBody(m.cx, a.Name, list), choices: []choice{
		{id: "keep-both", text: locales.KeepBoth(m.cx), run: func() { m.start(o) }},
		{id: "replace", text: locales.TurnOffOther(m.cx, list), main: true, run: func() { o.disable = rivals; m.start(o) }},
	}})
}

func (m *model) list(names []string) string { return strings.Join(names, locales.ListSeparator(m.cx)) }

func (m *model) updateAddons(ids []string) {
	label := m.info(ids[0]).Name
	if len(ids) > 1 {
		label = locales.CountAddons(m.cx, len(ids))
	}
	m.start(order{ids: ids, kind: client.KindUpdate, label: label})
}

// repair installs the version again that should be there.
func (m *model) repair(id string) {
	in := m.state.GetUntracked().Addons[id]
	o := order{ids: []string{id}, kind: client.KindRepair, label: in.Name}
	if m.knownNow()[id].Release.Version == in.Version || in.Pin == "" {
		m.start(o)
		return
	}
	src, q := m.source, m.queryOf(id)
	m.spawn(func(ctx context.Context) {
		list, err := src.Releases(ctx, q)
		m.cx.Post(func() {
			i := slices.IndexFunc(list, func(r source.Release) bool { return r.Version == in.Version })
			if err == nil && i < 0 {
				err = source.ErrNoRelease
			}
			if err != nil {
				m.fail(map[string]error{id: err})
				return
			}
			o.releases = map[string]source.Release{id: list[i]}
			m.start(o)
		})
	})
}

// goTo installs a version the player picked. An older one stays until it is unlocked.
func (m *model) goTo(id string, r source.Release) {
	newest := m.knownNow()[id].Release.Version == r.Version
	kind := client.KindRollback
	if newest {
		kind = client.KindUpdate
	}
	if _, have := m.state.GetUntracked().Addons[id]; !have {
		kind = client.KindInstall
	}
	m.start(order{ids: []string{id}, kind: kind, label: m.info(id).Name + " " + version(r.Version), releases: map[string]source.Release{id: r}, pin: !newest})
}

func (m *model) setPin(id, version string) {
	c := m.game.GetUntracked()
	m.do(func(context.Context) error { return c.SetPin(id, version) }, nil)
}

// change applies a change without downloads and says how it went.
func (m *model) change(ch client.Change) {
	c := m.game.GetUntracked()
	var result client.Result
	m.do(func(context.Context) (err error) { result, err = c.Apply(ch); return err }, func() {
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: m.kindTitle(ch.Kind, ch.Label), Description: m.hint(result), Duration: 10 * time.Second})
	})
}

// setEnabled turns an addon on or off, asking first when others need it.
func (m *model) setEnabled(id string, on bool) {
	state := m.state.GetUntracked()
	a := state.Addons[id]
	if on {
		m.change(client.Change{Kind: client.KindEnable, Label: a.Name, Enable: []string{id}})
		return
	}
	var needing, names []string
	for other, in := range state.Addons {
		if !in.Disabled && slices.Contains(m.info(other).Requires, id) {
			needing, names = append(needing, other), append(names, in.Name)
		}
	}
	if len(needing) == 0 {
		m.change(client.Change{Kind: client.KindDisable, Label: a.Name, Disable: []string{id}})
		return
	}
	m.ask(question{title: locales.NeededTitle(m.cx, a.Name), body: locales.NeededBody(m.cx, m.list(names), a.Name), choices: []choice{
		{id: "off-all", text: locales.TurnOffAll(m.cx), main: true, run: func() {
			m.change(client.Change{Kind: client.KindDisable, Label: a.Name, Disable: append(needing, id)})
		}},
	}})
}

func (m *model) uninstall(id string) {
	a := m.state.GetUntracked().Addons[id]
	remove := func(settings bool) func() {
		return func() {
			m.addon.Set("")
			m.change(client.Change{Kind: client.KindRemove, Label: a.Name, Remove: []string{id}, RemoveSettings: settings})
		}
	}
	m.ask(question{title: locales.UninstallTitle(m.cx, a.Name), body: locales.UninstallBody(m.cx), choices: []choice{
		{id: "uninstall-all", text: locales.UninstallAll(m.cx), danger: true, run: remove(true)},
		{id: "uninstall-addon", text: locales.UninstallAddon(m.cx), main: true, run: remove(false)},
	}})
}

// adoption makes the app manage an addon it found, as the catalog's if it is there.
func (m *model) adoption(f client.Found) client.Adoption {
	if a, ok := m.match(f.Folders); ok {
		if _, taken := m.state.GetUntracked().Addons[a.ID]; !taken {
			return client.Adoption{ID: a.ID, Name: a.Name, Repo: a.GitHub, Version: f.Version, Folders: f.Folders}
		}
	}
	return client.Adoption{ID: "local:" + f.Name, Name: f.Title, Version: f.Version, Folders: f.Folders}
}

// adoptable are the found addons the catalog knows, which can then be updated.
func (m *model) adoptable() []client.Adoption {
	var out []client.Adoption
	seen := map[string]bool{}
	for _, f := range m.others.Get() {
		if a := m.adoption(f); a.Repo != "" && !seen[a.ID] {
			seen[a.ID] = true
			out = append(out, a)
		}
	}
	return out
}

func (m *model) adopt(list []client.Adoption) {
	label := list[0].Name
	if len(list) > 1 {
		label = locales.CountAddons(m.cx, len(list))
	}
	c := m.game.GetUntracked()
	m.do(func(context.Context) error {
		_, err := c.Apply(client.Change{Kind: client.KindAdopt, Label: label, Adopt: list})
		return err
	}, func() { m.checkInstalled(nil) })
}

// turnOffFound turns off an addon this app did not install, by managing it from then on.
func (m *model) turnOffFound(f client.Found) {
	a := m.adoption(f)
	m.change(client.Change{Kind: client.KindDisable, Label: a.Name, Adopt: []client.Adoption{a}, Disable: []string{a.ID}})
}

func (m *model) removeFound(f client.Found) {
	a, c := m.adoption(f), m.game.GetUntracked()
	m.ask(question{title: locales.UninstallTitle(m.cx, a.Name), body: locales.UninstallBody(m.cx), choices: []choice{{id: "uninstall-addon", text: locales.UninstallAddon(m.cx), main: true, run: func() {
		var result client.Result
		m.do(func(context.Context) error {
			if _, err := c.Apply(client.Change{Kind: client.KindAdopt, Label: a.Name, Adopt: []client.Adoption{a}}); err != nil {
				return err
			}
			var err error
			result, err = c.Apply(client.Change{Kind: client.KindRemove, Label: a.Name, Remove: []string{a.ID}})
			return err
		}, func() {
			m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: m.kindTitle(client.KindRemove, a.Name), Description: m.hint(result), Duration: 10 * time.Second})
		})
	}}}})
}

// purge deletes addons that are not allowed on Chinese servers, for good.
func (m *model) purge(folder string) {
	c := m.game.GetUntracked()
	m.ask(question{title: locales.PurgeTitle(m.cx, folder), body: locales.PurgeBody(m.cx), choices: []choice{{id: "purge", text: locales.DeleteForever(m.cx), danger: true, run: func() {
		m.do(func(context.Context) error { return c.Purge([]string{folder}) }, nil)
	}}}})
}

// requestPack installs a pack, first saying what it turns off.
func (m *model) requestPack(p pack) {
	state := m.state.GetUntracked()
	start := func() { m.start(order{ids: p.members, kind: client.KindPack, label: p.name, pack: &p}) }
	var off, rivals []string
	for _, id := range setup.Switch(state, p.id, p.members).Disable {
		off = append(off, state.Addons[id].Name)
	}
	for id, in := range state.Addons {
		if in.Disabled || slices.Contains(p.members, id) || slices.Contains(off, in.Name) {
			continue
		}
		if slices.ContainsFunc(p.members, func(member string) bool { return slices.Contains(m.info(member).Conflicts, id) }) {
			rivals = append(rivals, id)
			off = append(off, in.Name)
		}
	}
	if len(off) == 0 {
		start()
		return
	}
	slices.Sort(off)
	m.ask(question{title: locales.SwitchTitle(m.cx, p.name), body: locales.SwitchBody(m.cx, m.list(off)), choices: []choice{{id: "switch", text: locales.SwitchPack(m.cx), main: true, run: func() {
		m.start(order{ids: p.members, kind: client.KindPack, label: p.name, pack: &p, disable: rivals})
	}}}})
}

// missing are the members of a pack that are not on, split into those to install and those to turn on.
func (m *model) missing(p pack) (absent, off []string) {
	state := m.state.Get()
	for _, id := range p.members {
		if in, ok := state.Addons[id]; !ok {
			absent = append(absent, id)
		} else if in.Disabled {
			off = append(off, id)
		}
	}
	return absent, off
}

// addPack puts the addons of a pack next to those in use, which stay on unless they do the same job. They count as added one by one, so a later switch to another pack keeps them.
func (m *model) addPack(p pack) {
	absent, off := m.missing(p)
	o := order{ids: absent, enable: off, kind: client.KindInstall, label: p.name}
	var names []string
	for id, in := range m.state.GetUntracked().Addons {
		if !in.Disabled && !slices.Contains(p.members, id) && slices.ContainsFunc(p.members, func(member string) bool { return slices.Contains(m.info(member).Conflicts, id) }) {
			o.disable, names = append(o.disable, id), append(names, in.Name)
		}
	}
	if len(names) == 0 {
		m.start(o)
		return
	}
	slices.Sort(names)
	m.ask(question{title: locales.AddTitle(m.cx, p.name), body: locales.SwitchBody(m.cx, m.list(names)), choices: []choice{{id: "add", text: locales.AddPack(m.cx), main: true, run: func() { m.start(o) }}}})
}

func (m *model) undo(settings bool) {
	c := m.game.GetUntracked()
	m.do(func(context.Context) error { return c.Undo(settings) }, func() {
		hint := ""
		if m.running.GetUntracked() {
			hint = locales.HintRestart(m.cx)
		}
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: locales.UndoneToast(m.cx), Description: hint, Duration: 10 * time.Second})
	})
}

// openBattleNet opens Blizzard's launcher, which starts the game signed in.
func (m *model) openBattleNet() {
	m.cx.OpenURL("battlenet://", func(opened bool) {
		if !opened {
			m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastError, Title: locales.NoBattleNet(m.cx)})
		}
	})
}

// say shows a short message about something that worked.
func (m *model) say(title string) {
	m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: title})
}

// backUpAfterGame keeps the settings the game just wrote.
func (m *model) backUpAfterGame(c *client.Client) {
	backUp := func(context.Context) error {
		// A font changed while the game was open needs the game closed to be finished.
		fontErr := c.RefreshFont()
		_, _, err := c.TakeSnapshot(reasonQuit, false)
		// A game that never saved anything has nothing to back up.
		if errors.Is(err, client.ErrNoSettings) {
			err = nil
		}
		return errors.Join(fontErr, err)
	}
	if m.game.GetUntracked() == c {
		m.do(backUp, nil)
		return
	}
	m.spawn(func(ctx context.Context) {
		m.changing.Lock()
		err := backUp(ctx)
		m.changing.Unlock()
		if err != nil {
			m.cx.Post(func() { m.err.Set(err) })
		}
	})
}

func (m *model) backUpNow() {
	c := m.game.GetUntracked()
	m.do(func(context.Context) error { _, _, err := c.TakeSnapshot("", true); return err }, func() { m.say(locales.BackedUp(m.cx)) })
}

func (m *model) restore(id string, part client.Part) {
	c := m.game.GetUntracked()
	m.do(func(context.Context) error { return c.RestoreSnapshot(id, part) }, func() { m.say(locales.Restored(m.cx)) })
}

func (m *model) deleteSnapshot(s client.Snapshot) {
	c := m.game.GetUntracked()
	m.ask(question{title: locales.DeleteBackupTitle(m.cx), body: locales.DeleteBackupBody(m.cx, s.Time.Local()), choices: []choice{{id: "delete-backup", text: locales.Delete(m.cx), danger: true, run: func() {
		m.do(func(context.Context) error { return c.DeleteSnapshot(s.ID) }, nil)
	}}}})
}

// exportSettings writes a backup to a file the player chooses.
func (m *model) exportSettings(id string) {
	c := m.game.GetUntracked()
	m.spawn(func(context.Context) {
		dir, err := os.MkdirTemp("", "packsmith-")
		path := filepath.Join(dir, "settings.zip")
		if err == nil {
			err = c.ExportSettings(id, path)
		}
		m.cx.Post(func() {
			if err != nil {
				_ = os.RemoveAll(dir)
				m.err.Set(err)
				return
			}
			m.cx.SaveFile(core.SaveOptions{Name: "WoW " + strings.ToUpper(c.Game.ID[:1]) + c.Game.ID[1:] + " Settings.zip", Path: path}, func(saved bool, _ string, err error) {
				_ = os.RemoveAll(dir)
				if err != nil {
					m.err.Set(err)
				} else if saved {
					m.say(locales.Saved(m.cx))
				}
			})
		})
	})
}

func (m *model) importSettings() {
	c := m.game.GetUntracked()
	m.pickFile(".zip", func(path string) {
		m.do(func(context.Context) error { _, err := c.ImportSettings(path); return err }, func() { m.say(locales.Imported(m.cx)) })
	})
}

func (m *model) pickFile(ext string, done func(path string)) {
	m.cx.PickFiles(core.PickFilesOptions{Types: []string{ext}}, func(files []core.File, err error) {
		if err != nil {
			m.err.Set(err)
		} else if len(files) > 0 {
			done(files[0].Path)
		}
	})
}

func (m *model) store() packs.Store { return packs.Store{Dir: m.deps.packs} }

// loadPacks reads the player's packs. A damaged one is left out, and stays on disk.
func (m *model) loadPacks() {
	list, _, err := m.store().List()
	if err != nil {
		m.err.Set(err)
	}
	m.mine.Set(list)
}

func (m *model) savePack(p packs.Pack) {
	saved, err := m.store().Save(p)
	if err != nil {
		m.err.Set(err)
		return
	}
	m.loadPacks()
	m.show(saved.ID)
}

// packOf describes a pack for sharing. An addon from a zip file has no address to share and is left out.
func (m *model) packOf(name string, ids []string) packs.Pack {
	p := packs.Pack{Name: name}
	for _, id := range ids {
		if repo, ok := strings.CutPrefix(id, "gh:"); ok {
			p.Entries = append(p.Entries, packs.Entry{Repo: repo})
		} else if _, ok := m.catalog.Addon(id); ok {
			p.Entries = append(p.Entries, packs.Entry{ID: id})
		}
	}
	return p
}

func (m *model) sharePack(p pack) {
	code, err := packs.Encode(m.packOf(p.name, p.all))
	if err != nil {
		m.err.Set(err)
		return
	}
	m.cx.SetClipboard(code)
	m.say(locales.CodeCopied(m.cx))
}

func (m *model) exportPack(p pack) {
	dir, err := os.MkdirTemp("", "packsmith-")
	path := filepath.Join(dir, "pack"+packs.Ext)
	if err == nil {
		err = packs.WriteFile(path, m.packOf(p.name, p.all))
	}
	if err != nil {
		m.err.Set(err)
		return
	}
	m.cx.SaveFile(core.SaveOptions{Name: strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(p.name) + packs.Ext, Path: path}, func(saved bool, _ string, err error) {
		_ = os.RemoveAll(dir)
		if err != nil {
			m.err.Set(err)
		} else if saved {
			m.say(locales.Saved(m.cx))
		}
	})
}

func (m *model) deletePack(p pack) {
	m.ask(question{title: locales.DeletePackTitle(m.cx, p.name), body: locales.DeletePackBody(m.cx), choices: []choice{{id: "delete-pack", text: locales.Delete(m.cx), danger: true, run: func() {
		if err := m.store().Delete(p.id); err != nil {
			m.err.Set(err)
			return
		}
		m.loadPacks()
		m.show(pageInstalled)
	}}}})
}

// matching reports the addon on offer that is published from repo.
func (m *model) matching(repo string) (catalog.Addon, bool) {
	i := slices.IndexFunc(m.catalog.Addons, func(a catalog.Addon) bool { return strings.EqualFold(a.GitHub, repo) && m.offered(a.ID) })
	if i < 0 {
		return catalog.Addon{}, false
	}
	return m.catalog.Addons[i], true
}
