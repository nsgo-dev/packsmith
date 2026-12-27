package app

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/locales"
)

// The filters of the installed addons.
const (
	filterUpdates  = "updates"
	filterOff      = "off"
	filterProblems = "problems"
)

type actionKind uint8

const (
	actionNone actionKind = iota
	actionBusy
	actionInstall
	actionUpdate
	actionRepair
	actionInstalled
)

// next is what can be done with an addon.
func (m *model) next(id string) actionKind {
	in, have := m.state.Get().Addons[id]
	_, busy := m.tasks.Get()[id]
	_, newer := m.update(id)
	switch {
	case busy:
		return actionBusy
	case !have:
		return actionInstall
	case m.broken(id):
		return actionRepair
	case newer && !in.Disabled:
		return actionUpdate
	}
	return actionInstalled
}

func (m *model) broken(id string) bool {
	return slices.ContainsFunc(m.problems.Get(), func(p client.Problem) bool {
		return p.Addon == id && (p.Kind == client.ProblemMissing || p.Kind == client.ProblemChanged)
	})
}

func (m *model) addonMenu(cx *core.Scope, id string) []core.Node {
	a := m.about(id)
	installed := func() (client.Installed, bool) { in, ok := m.state.Get().Addons[id]; return in, ok }
	missing := func() bool { _, ok := installed(); return !ok || m.busy() }
	menu := []core.Node{ui.MenuItem{Text: locales.Details(cx), Icon: lucide.PanelRight, OnSelect: func() { m.addon.Set(""); m.showAddon(id) }}}
	// The menu is built once for the version of the game that shows, as is all around it.
	site, address := a.PageFor(m.versionNow())
	if address != "" {
		menu = append(menu, ui.MenuItem{Text: locales.OpenPage(cx, a.Name, site), Icon: lucide.ExternalLink, OnSelect: func() { cx.OpenURL(address, nil) }})
	}
	return append(menu,
		ui.MenuItem{Text: locales.ShowFolder(cx), Icon: lucide.FolderOpen, Disabled: func() bool { in, ok := installed(); return !ok || in.Disabled }, OnSelect: func() { m.reveal(cx, id) }},
		ui.MenuSeparator{},
		ui.MenuItem{Text: locales.Reinstall(cx), Icon: lucide.RotateCw, Disabled: func() bool { return missing() || m.queryOf(id).Repo == "" }, OnSelect: func() { m.repair(id) }},
		ui.MenuItem{Text: locales.Uninstall(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, Disabled: missing, OnSelect: func() { m.uninstall(id) }},
	)
}

func (m *model) reveal(cx *core.Scope, id string) {
	if folders := m.state.GetUntracked().Addons[id].Folders; len(folders) > 0 {
		m.revealPath(cx, m.game.GetUntracked().AddonDir(folders[0]))
	}
}

func (m *model) troubled(id string) bool {
	return m.failed.Get()[id] != nil || m.known()[id].Err != nil || slices.ContainsFunc(m.problems.Get(), func(p client.Problem) bool { return p.Addon == id })
}

// finding is one result of the checkup, with its fix.
type finding struct {
	id, title, text, fix string
	addon                string // Its id, if the app knows it.
	check                check
	severe               bool
	run                  func()
}

// check is one of the things the checkup looks at.
type check uint8

const (
	checkBanned check = iota
	checkFiles
	checkNeeds
	checkPlace
	checkGame
	checkRivals
	checkSettings
)

// findings are everything that keeps addons from working, worst first.
func (m *model) findings() []finding { return m.examined.Get() }

func (m *model) examine() []finding {
	cx := m.cx
	var banned, broken, minor []finding
	state := m.state.Get()
	for _, folder := range m.folders.Get() {
		if b, bad := setup.Banned(folder); bad {
			source := locales.BannedReported(cx, b.Date)
			if b.Official {
				source = locales.BannedOfficial(cx, b.Date)
			}
			banned = append(banned, finding{id: "banned-" + folder, check: checkBanned, title: folder, text: source, fix: locales.DeleteForever(cx), severe: true, run: func() { m.purge(folder) }})
		}
	}
	for i, p := range m.problems.Get() {
		title := p.Folder
		if a, ok := state.Addons[p.Addon]; ok {
			title = a.Name
		}
		f := finding{id: string(p.Kind) + "-" + strconv.Itoa(i), title: title, addon: p.Addon}
		switch p.Kind {
		case client.ProblemMissing, client.ProblemChanged:
			f.check = checkFiles
			f.text, f.fix, f.run = locales.ProblemFiles(cx), locales.Repair(cx), func() { m.repair(p.Addon) }
			if m.queryOf(p.Addon).Repo == "" {
				f.fix = ""
			}
			broken = append(broken, f)
		case client.ProblemNested, client.ProblemBranch:
			c := m.game.Get()
			f.check = checkPlace
			f.text, f.fix, f.run = locales.ProblemPlace(cx), locales.Fix(cx), func() { m.do(func(context.Context) error { return c.FixFolder(p) }, nil) }
			broken = append(broken, f)
		case client.ProblemDependency:
			f.check = checkNeeds
			f.text = locales.ProblemNeeds(cx, p.Detail)
			if a, ok := m.match([]string{p.Detail}); ok {
				f.fix, f.run = locales.InstallNamed(cx, a.Name), func() { m.install(a.ID) }
			}
			broken = append(broken, f)
		case client.ProblemVersion:
			f.check = checkGame
			f.text = locales.ProblemOld(cx, gameName(cx, m.version()))
			if in, ok := state.Addons[p.Addon]; ok && !in.Disabled {
				f.fix, f.run = locales.TurnOff(cx), func() { m.setEnabled(p.Addon, false) }
			} else if i := slices.IndexFunc(m.others.Get(), func(o client.Found) bool { return slices.Contains(o.Folders, p.Folder) }); i >= 0 {
				other := m.others.Get()[i]
				f.fix, f.run = locales.TurnOff(cx), func() { m.turnOffFound(other) }
			}
			minor = append(minor, f)
		case client.ProblemTemporary, client.ProblemHuge:
			f.check = checkSettings
			f.title, f.text, f.fix = p.Detail, locales.ProblemFile(cx, megabytes(p.Bytes)), locales.ShowFolder(cx)
			f.run = func() { m.revealPath(m.cx, filepath.Join(m.game.GetUntracked().Dir, filepath.FromSlash(p.Detail))) }
			minor = append(minor, f)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(state.Addons)) {
		for _, rival := range m.info(id).Conflicts {
			other, ok := state.Addons[rival]
			if in := state.Addons[id]; ok && id < rival && !in.Disabled && !other.Disabled {
				minor = append(minor, finding{id: "rivals-" + id, addon: id, check: checkRivals, title: in.Name + " · " + other.Name, text: locales.ProblemRivals(cx), fix: locales.TurnOffOther(cx, other.Name), run: func() { m.setEnabled(rival, false) }})
			}
		}
	}
	return slices.Concat(banned, broken, minor)
}

// kindTitle names a step in the history.
func (m *model) kindTitle(kind client.Kind, label string) string {
	cx := m.cx
	switch kind {
	case client.KindInstall:
		return locales.DidInstall(cx, label)
	case client.KindUpdate:
		return locales.DidUpdate(cx, label)
	case client.KindRemove:
		return locales.DidRemove(cx, label)
	case client.KindEnable:
		return locales.DidEnable(cx, label)
	case client.KindDisable:
		return locales.DidDisable(cx, label)
	case client.KindRollback:
		return locales.DidGoBack(cx, label)
	case client.KindPack:
		return locales.DidPack(cx, label)
	case client.KindAdopt:
		return locales.DidAdopt(cx, label)
	case client.KindRepair:
		return locales.DidRepair(cx, label)
	}
	return label
}
