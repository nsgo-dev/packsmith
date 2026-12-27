package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/packs"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

// choice is an answer to a question. Every question can also be cancelled.
type choice struct {
	id, text     string
	main, danger bool
	run          func()
}

type question struct {
	title, body string
	choices     []choice
}

func (m *model) ask(q question) {
	m.question.Set(q)
	m.asking.Set(true)
}

// questionDialog shows the question being asked. It stays the same while it fades out.
func (m *model) questionDialog(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		q := m.question.Get()
		actions := []ui.AlertAction{{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, Role: core.AlertCancel}}
		for _, c := range q.choices {
			variant := ui.ButtonSecondary
			if c.main {
				variant = ui.ButtonPrimary
			}
			if c.danger {
				variant = ui.ButtonDanger
			}
			actions = append(actions, ui.AlertAction{TestID: c.id, Text: c.text, Variant: variant, Default: c.main, OnPress: c.run})
		}
		return ui.AlertDialog{Open: m.asking.Get, OnOpenChange: func(open bool, _ base.Reason) { m.asking.Set(open) }, Title: q.title, Description: q.body, Actions: actions, StyleFunc: popped(cx)}
	})
}

// sheet is a dialog with fields.
type sheet struct {
	title string
	body  func(cx *core.Scope) []core.Node
}

func (m *model) openSheet(title string, body func(cx *core.Scope) []core.Node) {
	m.sheet.Set(sheet{title: title, body: body})
	m.sheetOpen.Set(true)
}

func (m *model) closeSheet() { m.sheetOpen.Set(false) }

func (m *model) sheetDialog(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		s := m.sheet.Get()
		if s.body == nil {
			return core.View{}
		}
		return ui.Dialog{Open: m.sheetOpen.Get, OnOpenChange: func(open bool, _ base.Reason) { m.sheetOpen.Set(open) }, Title: s.title, StyleFunc: popped(cx),
			Children: []core.Node{core.View{TestID: "sheet", Style: core.Style{Width: core.Pct(100), Gap: 14}, Children: s.body(cx)}}}
	})
}

// buttons are a sheet's actions, at its end.
func (m *model) buttons(cx *core.Scope, actions ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 8, Margin: core.Edges{Top: 4}},
		Children: append([]core.Node{ui.Button{TestID: "sheet-cancel", Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, OnPress: m.closeSheet}}, actions...)}
}

func field(cx *core.Scope, label string, control core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	return vstack(core.Style{Gap: 6}, core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}, control)
}

// scrollBox keeps a long list inside a sheet.
func scrollBox(cx *core.Scope, count int, rows ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Scroll{Style: core.Style{Height: core.Pt(min(260, core.Points(count)*34+12)), CornerRadius: 8, BorderWidth: 1}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} },
		Children: []core.Node{core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: rows}}}
}

// ticks are check boxes over a list, all ticked at first.
func ticks(cx *core.Scope, ids []string, label func(id string) string) (map[string]*core.Signal[bool], core.Node) {
	on := map[string]*core.Signal[bool]{}
	var rows []core.Node
	for _, id := range ids {
		s := core.NewSignal(cx, true)
		on[id] = s
		rows = append(rows, core.View{Style: core.Style{Height: core.Pt(34), JustifyContent: core.JustifyCenter}, Children: []core.Node{ui.Checkbox{TestID: "tick-" + id, Text: label(id), Checked: s.Get, OnChange: s.Set}}})
	}
	return on, scrollBox(cx, len(ids), rows...)
}

func ticked(ids []string, on map[string]*core.Signal[bool]) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !on[id].Get() })
}

// addSheet installs an addon from an address or a file.
func (m *model) addSheet() {
	if m.game.GetUntracked() == nil {
		return
	}
	m.openSheet(strings.TrimSuffix(locales.AddAddon(m.cx), "…"), func(cx *core.Scope) []core.Node {
		colors := ui.ColorsOf(cx)
		address, problem := core.NewSignal(cx, ""), core.NewSignal(cx, "")
		finding := core.NewSignal(cx, false)
		files := core.NewSignalFunc[[]source.Release](cx, nil, nil)
		fail := func(err error) {
			finding.Set(false)
			problem.Set(message(cx, err))
		}
		find := func() {
			repo, err := source.ParseRepo(address.GetUntracked())
			if err != nil {
				fail(err)
				return
			}
			problem.Set("")
			files.Set(nil)
			if a, ok := m.matching(repo); ok {
				m.closeSheet()
				m.show(pageBrowse)
				m.query.Set(a.Name)
				m.showAddon(a.ID)
				return
			}
			finding.Set(true)
			src, v := m.source, m.versionNow()
			m.spawn(func(ctx context.Context) {
				r, err := src.Latest(ctx, source.Query{Game: v, Repo: repo})
				if errors.Is(err, source.ErrNoRelease) {
					// The author may support this version of the game without saying so in the release, which the file itself then shows.
					var all []source.Release
					if all, err = src.Assets(ctx, repo); err == nil && len(all) > 0 {
						m.cx.Post(func() { finding.Set(false); files.Set(all) })
						return
					}
				}
				m.cx.Post(func() {
					if err != nil {
						fail(err)
						return
					}
					m.fetchForReview(r, "", fail)
				})
			})
		}
		return []core.Node{
			field(cx, locales.RepoAddress(cx), hstack(core.Style{Gap: 8},
				entry(cx, ui.Input{TestID: "address", Value: address.Get, OnChange: address.Set, OnSubmit: func(string) { find() }, Placeholder: "https://github.com/…", Label: locales.RepoAddress(cx), AutoFocus: true, Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}}),
				ui.Button{TestID: "find", Text: locales.Find(cx), Busy: finding.Get, Disabled: func() bool { return strings.TrimSpace(address.Get()) == "" }, OnPress: find})),
			core.Show{When: func() bool { return problem.Get() != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: "sheet-error", ContentFunc: problem.Get, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Danger)}
			}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				if len(files.Get()) == 0 {
					return core.View{}
				}
				var rows []core.Node
				for _, r := range files.Get() {
					rows = append(rows, ui.Button{TestID: "file-" + r.Asset, Text: r.Asset, Variant: ui.ButtonGhost, Disabled: finding.Get, OnPress: func() { finding.Set(true); m.fetchForReview(r, patternOf(r.Asset), fail) }})
				}
				return field(cx, locales.PickAsset(cx, gameName(cx, m.version())), scrollBox(cx, len(rows), rows...))
			}),
			m.buttons(cx, ui.Button{TestID: "pick-zip", Text: locales.PickZip(cx), Icon: lucide.FolderOpen, Variant: ui.ButtonSecondary, OnPress: func() { m.pickFile(".zip", m.reviewZip) }}),
		}
	})
}

// fetchForReview downloads a release so that the player sees what is in it before it goes into the game.
func (m *model) fetchForReview(r source.Release, pattern string, fail func(error)) {
	src, v := m.source, m.versionNow()
	m.spawn(func(ctx context.Context) {
		path, err := src.Download(ctx, r, m.cache, func(int64) {})
		var in client.Inspection
		if err == nil {
			err = setup.Allowed(path)
		}
		if err == nil {
			in, err = client.Inspect(path, v)
		}
		if err == nil && !in.Supported {
			err = client.ErrVersion
		}
		m.cx.Post(func() {
			if err != nil {
				fail(err)
				return
			}
			id := "gh:" + r.Repo
			r.Folders = foldersOf(in)
			o, clash := m.resolve(order{ids: []string{id}, kind: client.KindInstall, label: m.info(id).Name, releases: map[string]source.Release{id: r}})
			m.review(in, r.Repo, clash.replaced, func() {
				if pattern != "" {
					assets := maps.Clone(m.assets.GetUntracked())
					assets[assetKey(v, id)] = pattern
					_ = m.assets.Set(assets)
				}
				m.learn(v, map[string]setup.Found{id: {Release: r, At: time.Now().Round(0)}})
				m.start(o)
			})
		})
	})
}

// reviewZip shows what is in a zip file and installs it if the player agrees.
func (m *model) reviewZip(path string) {
	v := m.versionNow()
	m.spawn(func(context.Context) {
		err := setup.Allowed(path)
		var in client.Inspection
		if err == nil {
			in, err = client.Inspect(path, v)
		}
		if err == nil && !in.Supported {
			err = client.ErrVersion
		}
		m.cx.Post(func() {
			if err != nil {
				m.closeSheet()
				m.err.Set(err)
				return
			}
			first, folders := in.Folders[0], foldersOf(in)
			id, title := "local:"+first.Name, first.Title
			// A file of an addon that is already managed is a version of it. One that only shares a folder, as with a collection, is not.
			owners, _ := m.owners(nil, []string{first.Name})
			for _, known := range owners {
				a := m.state.GetUntracked().Addons[known]
				main := a.Folders[0]
				if listed, ok := m.catalog.Addon(known); ok {
					main = listed.Folders[0]
				}
				if containsFold(folders, main) {
					id, title = known, a.Name
				}
			}
			replace, names := m.owners([]string{id}, folders)
			m.review(in, "", names, func() {
				m.change(client.Change{Kind: client.KindInstall, Label: title, Remove: replace, Put: []client.Item{{ID: id, Name: title, Version: first.Version, Archive: path, Origin: client.OriginZip}}})
			})
		})
	})
}

func foldersOf(in client.Inspection) []string {
	var out []string
	for _, f := range in.Folders {
		out = append(out, f.Name)
	}
	return out
}

func containsFold(list []string, name string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, name) })
}

// review shows what is in an archive, and which installed addons it replaces.
func (m *model) review(in client.Inspection, repo string, replaces []string, install func()) {
	m.openSheet(locales.ReviewTitle(m.cx), func(cx *core.Scope) []core.Node {
		colors := ui.ColorsOf(cx)
		from := locales.FromZip(cx)
		if repo != "" {
			from = "github.com/" + repo
		}
		var rows []core.Node
		for _, f := range in.Folders {
			rows = append(rows, hstack(core.Style{Height: core.Pt(34), Gap: 12}, core.Text{Content: f.Title, MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)})}, text(version(f.Version), typeMeta, colors.Muted)))
		}
		body := []core.Node{
			core.Text{TestID: "review-from", Content: from, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
			scrollBox(cx, len(rows), rows...),
			core.Text{Content: locales.NotReviewed(cx), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		}
		if len(replaces) > 0 {
			body = append(body, core.Text{TestID: "review-replaces", Content: locales.ReviewReplaces(cx, m.list(replaces)), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Warn)})
		}
		if len(in.Skipped) > 0 {
			body = append(body, core.Text{TestID: "review-skipped", Content: locales.SkippedFiles(cx, m.list(in.Skipped[:min(3, len(in.Skipped))])), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Warn)})
		}
		return append(body, m.buttons(cx, ui.Button{TestID: "review-install", Text: locales.Install(cx), OnPress: func() { m.closeSheet(); m.show(pageInstalled); install() }}))
	})
}

// newPackSheet saves the installed addons as a pack.
func (m *model) newPackSheet() {
	m.openSheet(strings.TrimSuffix(locales.NewPack(m.cx), "…"), func(cx *core.Scope) []core.Node {
		title := core.NewSignal(cx, "")
		var ids []string
		left := 0
		for id, a := range m.state.GetUntracked().Addons {
			if strings.HasPrefix(id, "local:") {
				left++
			} else if !a.Disabled {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		on, list := ticks(cx, ids, func(id string) string { return m.info(id).Name })
		body := []core.Node{
			field(cx, locales.PackName(cx), entry(cx, ui.Input{TestID: "pack-name", Value: title.Get, OnChange: title.Set, Label: locales.PackName(cx), AutoFocus: true, MaxLength: 80})),
			field(cx, locales.InstalledAddons(cx), list),
		}
		if left > 0 {
			body = append(body, core.Text{Content: locales.ZipLeftOut(cx, left), Style: ui.TypeCaption})
		}
		return append(body, m.buttons(cx, ui.Button{TestID: "save-pack", Text: locales.Save(cx), Disabled: func() bool { return strings.TrimSpace(title.Get()) == "" || len(ticked(ids, on)) == 0 }, OnPress: func() {
			m.closeSheet()
			m.savePack(m.packOf(strings.TrimSpace(title.GetUntracked()), ticked(ids, on)))
		}}))
	})
}

// importSheet reads a pack from a code or a file.
func (m *model) importSheet() {
	m.openSheet(strings.TrimSuffix(locales.ImportPack(m.cx), "…"), func(cx *core.Scope) []core.Node {
		colors := ui.ColorsOf(cx)
		code, problem := core.NewSignal(cx, ""), core.NewSignal(cx, "")
		show := func(p packs.Pack, err error) {
			if err != nil {
				problem.Set(message(cx, err))
				return
			}
			m.reviewPack(p)
		}
		return []core.Node{
			field(cx, locales.PackCode(cx), entry(cx, ui.Input{TestID: "pack-code", Value: code.Get, OnChange: code.Set, Placeholder: "PSM1:…", Label: locales.PackCode(cx), Multiline: true, AutoFocus: true, Style: core.Style{Height: core.Pt(96)}})),
			core.Show{When: func() bool { return problem.Get() != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: "sheet-error", ContentFunc: problem.Get, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Danger)}
			}},
			m.buttons(cx,
				ui.Button{TestID: "pack-file", Text: locales.ChooseFile(cx), Icon: lucide.FolderOpen, Variant: ui.ButtonSecondary, OnPress: func() { m.pickFile(packs.Ext, func(path string) { show(packs.ReadFile(path)) }) }},
				ui.Button{TestID: "read-code", Text: locales.Continue(cx), Disabled: func() bool { return strings.TrimSpace(code.Get()) == "" }, OnPress: func() { show(packs.Decode(code.GetUntracked())) }}),
		}
	})
}

// reviewPack lets the player pick what to take from a pack somebody shared.
func (m *model) reviewPack(p packs.Pack) {
	m.openSheet(p.Name, func(cx *core.Scope) []core.Node {
		colors := ui.ColorsOf(cx)
		var ids []string
		unknown, outside := 0, false
		for _, e := range p.Entries {
			id := entryID(e)
			if _, ok := m.catalog.Addon(e.ID); e.ID != "" && !ok {
				unknown++
				continue
			}
			outside = outside || e.Repo != ""
			ids = append(ids, id)
		}
		on, list := ticks(cx, ids, func(id string) string {
			if repo, ok := strings.CutPrefix(id, "gh:"); ok {
				return locales.OutsideLibrary(cx, repo)
			}
			return m.info(id).Name
		})
		var body []core.Node
		if p.Author != "" || p.Notes != "" {
			body = append(body, core.Text{Content: strings.TrimSpace(p.Author + "  " + p.Notes), Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)})
		}
		body = append(body, list)
		if outside {
			body = append(body, core.Text{Content: locales.NotReviewed(cx), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
		}
		if unknown > 0 {
			body = append(body, core.Text{Content: locales.UnknownAddons(cx, unknown), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Warn)})
		}
		return append(body, m.buttons(cx, ui.Button{TestID: "save-pack", Text: locales.Save(cx), Disabled: func() bool { return len(ticked(ids, on)) == 0 }, OnPress: func() {
			m.closeSheet()
			keep := ticked(ids, on)
			p.Entries = slices.DeleteFunc(slices.Clone(p.Entries), func(e packs.Entry) bool { return !slices.Contains(keep, entryID(e)) })
			m.savePack(p)
		}}))
	})
}

func (m *model) renameSheet(p pack) {
	m.openSheet(strings.TrimSuffix(locales.RenamePack(m.cx), "…"), func(cx *core.Scope) []core.Node {
		title := core.NewSignal(cx, p.name)
		return []core.Node{
			field(cx, locales.PackName(cx), entry(cx, ui.Input{TestID: "pack-name", Value: title.Get, OnChange: title.Set, Label: locales.PackName(cx), AutoFocus: true, MaxLength: 80})),
			m.buttons(cx, ui.Button{TestID: "save-pack", Text: locales.Save(cx), Disabled: func() bool { return strings.TrimSpace(title.Get()) == "" }, OnPress: func() {
				m.closeSheet()
				if err := m.store().Rename(p.id, strings.TrimSpace(title.GetUntracked())); err != nil {
					m.err.Set(err)
				}
				m.loadPacks()
			}}),
		}
	})
}

// adoptSheet lists the addons that were in the game before and can be updated from now on.
func (m *model) adoptSheet() {
	m.openSheet(locales.AdoptTitle(m.cx), func(cx *core.Scope) []core.Node {
		colors := ui.ColorsOf(cx)
		list := m.adoptable()
		var ids []string
		byID := map[string]client.Adoption{}
		for _, a := range list {
			ids = append(ids, a.ID)
			byID[a.ID] = a
		}
		on, rows := ticks(cx, ids, func(id string) string { return strings.TrimSpace(byID[id].Name + "  " + version(byID[id].Version)) })
		return []core.Node{
			rows,
			core.Text{Content: locales.AdoptBody(cx), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			m.buttons(cx, ui.Button{TestID: "adopt-now", Text: locales.Adopt(cx), Disabled: func() bool { return len(ticked(ids, on)) == 0 }, OnPress: func() {
				m.closeSheet()
				var take []client.Adoption
				for _, id := range ticked(ids, on) {
					take = append(take, byID[id])
				}
				m.adopt(take)
			}}),
		}
	})
}

// restoreSheet asks which part of a settings backup to bring back.
func (m *model) restoreSheet(s client.Snapshot) {
	c := m.game.GetUntracked()
	characters, err := c.Characters()
	addons, err2 := c.SettingsAddons(nil)
	if err := errors.Join(err, err2); err != nil {
		m.err.Set(err)
		return
	}
	m.openSheet(locales.RestoreTitle(m.cx, s.Time.Local()), func(cx *core.Scope) []core.Node {
		colors := ui.ColorsOf(cx)
		kind := core.NewSignal(cx, client.PartAll)
		addon, character := core.NewSignal(cx, first(addons)), core.NewSignal(cx, first(characters))
		options := []ui.Option[client.PartKind]{
			{Value: client.PartAll, Label: locales.PartAll(cx), TestID: "part-all"}, {Value: client.PartBindings, Label: locales.PartBindings(cx), TestID: "part-bindings"},
			{Value: client.PartMacros, Label: locales.PartMacros(cx), TestID: "part-macros"}, {Value: client.PartLayouts, Label: locales.PartLayouts(cx), TestID: "part-layouts"},
		}
		if len(addons) > 0 {
			options = append(options, ui.Option[client.PartKind]{Value: client.PartAddon, Label: locales.PartAddon(cx), TestID: "part-addon"})
		}
		if len(characters) > 0 {
			options = append(options, ui.Option[client.PartKind]{Value: client.PartCharacter, Label: locales.PartCharacter(cx), TestID: "part-character"})
		}
		wide := core.Style{Width: core.Pct(100)}
		return []core.Node{
			field(cx, locales.WhatToRestore(cx), ui.Select[client.PartKind]{TestID: "part", Label: locales.WhatToRestore(cx), Style: wide, Value: kind.Get, OnChange: kind.Set, Options: options}),
			core.Show{When: func() bool { return kind.Get() == client.PartAddon }, Then: func(cx *core.Scope) core.Node {
				return ui.Select[string]{TestID: "part-which-addon", Label: locales.PartAddon(cx), Style: wide, Searchable: true, Value: addon.Get, OnChange: addon.Set, Options: names(addons, func(s string) string { return s })}
			}},
			core.Show{When: func() bool { return kind.Get() == client.PartCharacter }, Then: func(cx *core.Scope) core.Node {
				return ui.Select[client.Character]{TestID: "part-which-character", Label: locales.PartCharacter(cx), Style: wide, Value: character.Get, OnChange: character.Set, Options: names(characters, characterName)}
			}},
			core.Text{Content: locales.RestoreHint(cx), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			m.gameOpenNote(cx),
			m.buttons(cx, ui.Button{TestID: "restore-now", Text: locales.Restore(cx), Disabled: m.running.Get, OnPress: func() {
				m.closeSheet()
				m.restore(s.ID, client.Part{Kind: kind.GetUntracked(), Addon: addon.GetUntracked(), Character: character.GetUntracked()})
			}}),
		}
	})
}

// copySheet copies one character's settings to another.
func (m *model) copySheet() {
	c := m.game.GetUntracked()
	characters, err := c.Characters()
	if err != nil {
		m.err.Set(err)
		return
	}
	m.openSheet(strings.TrimSuffix(locales.CopySettings(m.cx), "…"), func(cx *core.Scope) []core.Node {
		colors := ui.ColorsOf(cx)
		if len(characters) < 2 {
			return []core.Node{core.Text{TestID: "copy-few", Content: locales.CopyNeedsTwo(cx), Style: ui.TypeBody}, m.buttons(cx)}
		}
		from, to, keys := core.NewSignal(cx, characters[0]), core.NewSignal(cx, characters[1]), core.NewSignal(cx, false)
		wide := core.Style{Width: core.Pct(100)}
		return []core.Node{
			field(cx, locales.CopyFrom(cx), ui.Select[client.Character]{TestID: "copy-from", Label: locales.CopyFrom(cx), Style: wide, Value: from.Get, OnChange: from.Set, Options: names(characters, characterName)}),
			field(cx, locales.CopyTo(cx), ui.Select[client.Character]{TestID: "copy-to", Label: locales.CopyTo(cx), Style: wide, Value: to.Get, OnChange: to.Set, Options: names(characters, characterName)}),
			ui.Checkbox{TestID: "copy-keys", Text: locales.CopyKeys(cx), Checked: keys.Get, OnChange: keys.Set},
			core.Text{Content: locales.CopyHint(cx), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			m.gameOpenNote(cx),
			m.buttons(cx, ui.Button{TestID: "copy-now", Text: locales.Copy(cx), Disabled: func() bool { return m.running.Get() || from.Get() == to.Get() }, OnPress: func() {
				m.closeSheet()
				a, b, k := from.GetUntracked(), to.GetUntracked(), keys.GetUntracked()
				m.do(func(context.Context) error { return c.CopyCharacter(a, b, nil, k) }, func() { m.say(locales.Copied(m.cx)) })
			}}),
		}
	})
}

// gameOpenNote says why settings cannot change while the game is open.
func (m *model) gameOpenNote(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{When: m.running.Get, Then: func(cx *core.Scope) core.Node {
		return core.Text{TestID: "game-open", Content: locales.ErrGameRunning(cx), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Warn)}
	}}
}

func characterName(c client.Character) string { return c.Name + " · " + c.Realm }

func names[T comparable](list []T, label func(T) string) []ui.Option[T] {
	var out []ui.Option[T]
	for _, v := range list {
		out = append(out, ui.Option[T]{Value: v, Label: label(v)})
	}
	return out
}

func first[T any](list []T) T {
	var zero T
	if len(list) == 0 {
		return zero
	}
	return list[0]
}
