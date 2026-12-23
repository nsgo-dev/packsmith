package main

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/internal/setup"
	"github.com/houko/packsmith/internal/source"
	"github.com/houko/packsmith/locales"
)

const iconColumn core.Points = 36

var centered = core.Style{AlignSelf: core.AlignCenter}

// The filters of the installed addons.
const (
	filterUpdates  = "updates"
	filterOff      = "off"
	filterProblems = "problems"
)

func small(id, text string, variant ui.ButtonVariant, disabled func() bool, press func()) core.Node {
	return ui.Button{TestID: id, Text: text, Variant: variant, Size: ui.SizeSmall, Disabled: disabled, OnPress: press, Style: core.Style{AlignSelf: core.AlignCenter}}
}

func header(title func() string, actions ...core.Node) core.Node {
	return hstack(core.Style{Gap: 8}, append([]core.Node{pageTitle(title), core.View{Style: core.Style{FlexGrow: 1}}}, actions...)...)
}

// browsePage is the library: every addon on offer, by search and category.
func (m *model) browsePage(cx *core.Scope) []core.Node {
	options := []ui.Option[string]{{Value: "", Label: locales.AllCategories(cx)}}
	for _, c := range m.catalog.Categories {
		options = append(options, ui.Option[string]{Value: c.ID, Label: c.Name.In(language(cx)), TestID: "category-" + c.ID})
	}
	return []core.Node{
		header(func() string { return locales.Library(cx) }, ui.Button{TestID: "add", Text: locales.AddAddon(cx), Icon: lucide.Plus, Variant: ui.ButtonSecondary, OnPress: m.addSheet}),
		hstack(core.Style{Gap: 8},
			ui.Input{TestID: "search", Value: m.query.Get, OnChange: m.query.Set, Placeholder: locales.SearchLibrary(cx, strconv.Itoa(len(m.catalog.Addons))), Label: locales.Search(cx), Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}},
			ui.Select[string]{TestID: "category", Label: locales.Category(cx), Style: core.Style{Width: core.Pt(150)}, Value: m.category.Get, OnChange: m.category.Set, Options: options},
		),
		core.Dynamic(func(cx *core.Scope) core.Node {
			query, lang := m.query.Get(), language(cx)
			var sections []core.Node
			if missing := m.catalog.SearchUnavailable(query); len(missing) > 0 {
				var rows []core.Node
				for _, u := range missing {
					rows = append(rows, m.unavailableRow(cx, u))
				}
				sections = append(sections, table(cx, rows...))
			}
			found := m.catalog.Search(query, m.category.Get(), lang)
			var rows []core.Node
			for _, a := range found {
				rows = append(rows, m.addonRow(cx, a.ID, nil))
			}
			if len(rows) > 0 {
				sections = append(sections, table(cx, rows...))
			}
			if len(sections) == 0 {
				return empty(cx, lucide.SearchX, func() string { return locales.NoMatches(cx) })
			}
			return vstack(core.Style{Gap: 16}, sections...)
		}),
	}
}

// unavailableRow says why a well-known addon is not on offer, and what does its job.
func (m *model) unavailableRow(cx *core.Scope, u catalog.Unavailable) core.Node {
	colors := ui.ColorsOf(cx)
	text := []core.Node{core.Text{Content: u.Name, Style: ui.TypeLabel}, core.Text{Content: u.Reason.In(language(cx)), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}}
	if len(u.Use) > 0 {
		links := []core.Node{core.Text{Content: locales.UseInstead(cx), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}}
		for _, id := range u.Use {
			links = append(links, small("use-"+id, m.info(id).Name, ui.ButtonSecondary, nil, func() { m.showAddon(id) }))
		}
		text = append(text, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 6, Margin: core.Edges{Top: 6}}, Children: links})
	}
	return core.View{TestID: "unavailable", Style: rowStyle, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(iconColumn), Height: core.Pt(iconColumn), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
			core.Icon{SVG: lucide.CircleSlash(), Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}, StyleFunc: ui.Colored(colors.Faint)}}},
		vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 2}, text...),
	}}
}

// addonRow is an addon with what can be done with it. Pressing it shows its details.
func (m *model) addonRow(cx *core.Scope, id string, end core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	a := m.info(id)
	summary := func() string {
		if err := m.failed.Get()[id]; err != nil {
			return message(cx, err)
		}
		if s := a.Summary.In(language(cx)); s != "" {
			return s
		}
		return strings.TrimPrefix(id, "gh:")
	}
	cells := []core.Node{
		tile(cx, a, iconColumn),
		vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 1},
			core.Text{Content: a.Name, MaxLines: 1, Style: ui.TypeLabel},
			core.Text{ContentFunc: summary, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: func() core.Style {
				if m.failed.Get()[id] != nil {
					return core.Style{Color: colors.Danger()}
				}
				return core.Style{Color: colors.Muted()}
			}}),
		m.action(cx, id),
	}
	if end != nil {
		cells = append(cells, end)
	}
	return ui.ContextMenu{Trigger: core.View{TestID: "addon-" + id, Role: core.RoleButton, Label: a.Name, OnPress: func(core.PressEvent) { m.showAddon(id) }, Style: rowStyle,
		StyleFunc: func() core.Style {
			s := core.Style{Hover: &core.Style{Background: colors.Hover()}, Active: &core.Style{Background: colors.Pressed()}}
			if m.addon.Get() == id {
				s.Background = colors.Pressed()
			}
			return s
		}, Children: cells}, Children: m.addonMenu(cx, id)}
}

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

// action is the end of an addon's row: its version, and the button for what comes next.
func (m *model) action(cx *core.Scope, id string) core.Node {
	colors := ui.ColorsOf(cx)
	// Progress must not rebuild the row, so only the kind of action does.
	kind := core.NewMemo(cx, func() actionKind { return m.next(id) })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		installed := func() string { return version(m.state.Get().Addons[id].Version) }
		noGame := func() bool { return m.game.Get() == nil }
		switch kind.Get() {
		case actionBusy:
			return m.progress(cx, id)
		case actionInstall:
			return small("install-"+id, locales.Install(cx), ui.ButtonSecondary, noGame, func() { m.install(id) })
		case actionUpdate:
			return hstack(core.Style{Gap: 8},
				figures(installed, colors.Faint),
				core.Icon{SVG: lucide.ArrowRight(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}, StyleFunc: ui.Colored(colors.Faint)},
				figures(func() string { return version(m.found.Get()[id].Release.Version) }, colors.Accent),
				small("update-"+id, locales.Update(cx), ui.ButtonPrimary, nil, func() { m.updateAddons([]string{id}) }))
		case actionRepair:
			return hstack(core.Style{Gap: 8}, ui.Badge{Text: locales.FilesChanged(cx), Variant: ui.BadgeWarn, Style: centered},
				small("repair-"+id, locales.Repair(cx), ui.ButtonSecondary, func() bool { return m.queryOf(id).Repo == "" }, func() { m.repair(id) }))
		}
		return hstack(core.Style{Gap: 6},
			core.Show{When: func() bool { return m.state.Get().Addons[id].Pin != "" }, Then: func(*core.Scope) core.Node {
				return core.Icon{SVG: lucide.Lock(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}, StyleFunc: ui.Colored(colors.Muted)}
			}},
			figures(installed, colors.Muted),
			core.Show{When: func() bool { return !m.state.Get().Addons[id].Disabled }, Then: func(*core.Scope) core.Node {
				return core.Icon{SVG: lucide.CircleCheck(), Label: locales.Installed(cx), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}, StyleFunc: ui.Colored(colors.Up)}
			}})
	})
}

func (m *model) progress(cx *core.Scope, id string) core.Node {
	label := func() string {
		if t := m.tasks.Get()[id]; !t.installing {
			return locales.Downloading(cx, strconv.Itoa(int(t.share*100)))
		}
		return locales.Installing(cx)
	}
	return hstack(core.Style{Gap: 6},
		vstack(core.Style{Width: core.Pt(130), Gap: 5},
			core.Text{TestID: "progress-" + id, ContentFunc: label, Style: ui.TypeCaption.Merge(core.Style{FontVariant: core.FontTabularNums})},
			ui.Progress{LabelFunc: label, Value: func() float32 { return float32(m.tasks.Get()[id].share * 100) }}),
		// Moving the folders takes a moment and must not stop halfway, so only the download can be cancelled.
		ui.IconButton{TestID: "cancel-" + id, Icon: lucide.X, Label: locales.Cancel(cx), Size: 28, IconSize: 14, Disabled: func() bool { return m.tasks.Get()[id].installing }, OnPress: func() { m.cancel(id) }})
}

func (m *model) addonMenu(cx *core.Scope, id string) []core.Node {
	a := m.info(id)
	installed := func() (client.Installed, bool) { in, ok := m.state.Get().Addons[id]; return in, ok }
	missing := func() bool { _, ok := installed(); return !ok || m.busy() }
	menu := []core.Node{ui.MenuItem{Text: locales.Details(cx), Icon: lucide.PanelRight, OnSelect: func() { m.addon.Set(""); m.showAddon(id) }}}
	if a.GitHub != "" {
		menu = append(menu, ui.MenuItem{Text: locales.OpenPage(cx, a.Name), Icon: lucide.ExternalLink, OnSelect: func() { cx.OpenURL("https://github.com/"+a.GitHub, nil) }})
	}
	return append(menu,
		ui.MenuItem{Text: locales.ShowFolder(cx), Icon: lucide.FolderOpen, Disabled: func() bool { in, ok := installed(); return !ok || in.Disabled }, OnSelect: func() { m.reveal(cx, id) }},
		ui.MenuSeparator{},
		ui.MenuItem{Text: locales.Reinstall(cx), Icon: lucide.RotateCw, Disabled: func() bool { return missing() || a.GitHub == "" }, OnSelect: func() { m.repair(id) }},
		ui.MenuItem{Text: locales.Uninstall(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, Disabled: missing, OnSelect: func() { m.uninstall(id) }},
	)
}

func (m *model) reveal(cx *core.Scope, id string) {
	if folders := m.state.GetUntracked().Addons[id].Folders; len(folders) > 0 {
		m.revealPath(cx, m.game.GetUntracked().AddonDir(folders[0]))
	}
}

// packPage shows a pack: what can be done with it, and its addons.
func (m *model) packPage(cx *core.Scope, id string) []core.Node {
	colors := ui.ColorsOf(cx)
	p, ok := m.pack(id)
	if !ok {
		return nil
	}
	var addons []catalog.Addon
	var rows []core.Node
	for _, id := range p.members {
		addons = append(addons, m.info(id))
		rows = append(rows, m.addonRow(cx, id, nil))
	}
	info := func() string {
		var size int64
		for _, id := range p.members {
			r := m.found.Get()[id].Release
			if r.URL == "" {
				return locales.CountAddons(cx, len(p.members))
			}
			size += r.Size
		}
		return locales.PackInfo(cx, len(p.members), megabytes(size))
	}
	actions := []core.Node{ui.IconButton{TestID: "share", Icon: lucide.Share2, Label: locales.CopyCode(cx), Size: 28, IconSize: 16, OnPress: func() { m.sharePack(p) }}}
	menu := []core.Node{
		ui.MenuItem{TestID: "export-pack", Text: locales.SaveToFile(cx), Icon: lucide.Download, OnSelect: func() { m.exportPack(p) }},
	}
	if p.mine {
		menu = append(menu,
			ui.MenuItem{TestID: "rename-pack", Text: locales.RenamePack(cx), Icon: lucide.Pencil, OnSelect: func() { m.renameSheet(p) }},
			ui.MenuItem{TestID: "remove-pack", Text: locales.DeletePack(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { m.deletePack(p) }})
	}
	actions = append(actions, ui.Menu{TestID: "pack-menu", Trigger: ui.Button{Icon: lucide.Ellipsis, Label: locales.More(cx), Variant: ui.ButtonGhost}, Children: menu}, m.packAction(cx, p))
	text := []core.Node{pageTitle(func() string { return p.name })}
	if p.summary != "" {
		text = append(text, core.Text{Content: p.summary, MaxLines: 2, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)})
	}
	text = append(text, core.Text{TestID: "pack-info", ContentFunc: info, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
	return []core.Node{
		// The actions go below the text where the details leave little room.
		hstack(core.Style{Gap: 16, Wrap: core.Wrap}, packIcon(cx, addons), vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(170), Gap: 3}, text...), hstack(core.Style{Gap: 6}, actions...)),
		table(cx, rows...),
	}
}

// packAction installs the pack or, with nothing left to install, goes on to the game.
func (m *model) packAction(cx *core.Scope, p pack) core.Node {
	status := core.NewMemo(cx, func() packStatus { return m.status(p) })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		busy := func() bool {
			return slices.ContainsFunc(p.members, func(id string) bool { _, ok := m.tasks.Get()[id]; return ok })
		}
		wide := core.Style{MinWidth: core.Pt(96)}
		switch status.Get() {
		case current:
			return core.Show{When: m.running.Get, Then: func(cx *core.Scope) core.Node {
				return ui.Badge{TestID: "current-" + p.id, Text: locales.InUse(cx), Variant: ui.BadgeSuccess, Style: centered}
			}, Else: func(cx *core.Scope) core.Node {
				return hstack(core.Style{Gap: 8}, ui.Badge{TestID: "current-" + p.id, Text: locales.InUse(cx), Variant: ui.BadgeSuccess, Style: centered},
					ui.Button{TestID: "battlenet", Text: locales.OpenBattleNet(cx), OnPress: m.openBattleNet})
			}}
		case outdated:
			return ui.Button{TestID: "pack-" + p.id, Style: wide, Text: locales.Update(cx), Busy: busy, OnPress: func() {
				var newer []string
				for _, id := range p.members {
					if _, ok := m.update(id); ok {
						newer = append(newer, id)
					}
				}
				m.updateAddons(newer)
			}}
		}
		text := locales.InstallPack(cx)
		if m.state.Get().ActivePack != "" && m.state.Get().ActivePack != p.id {
			text = locales.SwitchPack(cx)
		}
		return ui.Button{TestID: "pack-" + p.id, Style: wide, Text: text, Busy: busy, Disabled: func() bool { return m.game.Get() == nil }, OnPress: func() { m.requestPack(p) }}
	})
}

// details is the panel about one addon.
func (m *model) details(cx *core.Scope) core.Node {
	id := m.addon.Get()
	if id == "" {
		return core.View{}
	}
	return core.Scroll{TestID: "details", Style: ui.FillRest, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node { return m.aboutAddon(cx, id) })}}
}

func (m *model) aboutAddon(cx *core.Scope, id string) core.Node {
	colors := ui.ColorsOf(cx)
	a := m.info(id)
	in, have := m.state.Get().Addons[id]
	list := m.versions.Get()[id]
	r := m.found.Get()[id].Release
	if len(list) > 0 {
		r = list[0]
	}
	owner, _, _ := strings.Cut(a.GitHub, "/")
	var facts []core.Node
	fact := func(label, value string) {
		if value != "" {
			facts = append(facts, hstack(core.Style{Gap: 12},
				core.Text{Content: label, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1}), StyleFunc: ui.Colored(colors.Muted)},
				core.Text{Content: value, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontVariant: core.FontTabularNums, FlexShrink: core.Shrink(1)})}))
		}
	}
	names := func(ids []string) string {
		var out []string
		for _, id := range ids {
			out = append(out, m.info(id).Name)
		}
		return m.list(out)
	}
	fact(locales.ColumnInstalled(cx), version(in.Version))
	fact(locales.ColumnLatest(cx), version(r.Version))
	if !r.Published.IsZero() {
		fact(locales.Released(cx), locales.Day(cx, r.Published.Local()))
	}
	if r.Size > 0 {
		fact(locales.ColumnSize(cx), megabytes(r.Size))
	}
	fact(locales.Author(cx), owner)
	fact(locales.Needs(cx), names(a.Requires))

	wide := core.Style{Width: core.Pct(100)}
	button := func(test, text string, icon func() *core.SVG, press func()) core.Node {
		return ui.Button{TestID: test, Text: text, Icon: icon, Variant: ui.ButtonSecondary, Style: wide, Disabled: m.busy, OnPress: press}
	}
	children := []core.Node{core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
		tile(cx, a, 64),
		core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 2}, Children: []core.Node{
			core.Text{Content: a.Name, Role: core.RoleHeader, Style: ui.TypeTitle.Merge(core.Style{TextAlign: core.TextAlignCenter})},
			core.Text{Content: a.Summary.In(language(cx)), Style: ui.TypeCaption.Merge(core.Style{TextAlign: core.TextAlignCenter}), StyleFunc: ui.Colored(colors.Muted)},
		}},
		m.action(cx, id),
	}}}
	if note := a.Note.In(language(cx)); note != "" {
		children = append(children, core.Text{TestID: "note", Content: note, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
	}
	children = append(children, vstack(core.Style{Gap: 10}, facts...))
	var actions []core.Node
	if in.Pin != "" {
		actions = append(actions, button("unlock", locales.Unlock(cx, version(in.Pin)), lucide.LockOpen, func() { m.setPin(id, "") }))
	} else if have && a.GitHub != "" && in.Version != "" {
		actions = append(actions, button("lock", locales.Lock(cx), lucide.Lock, func() { m.setPin(id, in.Version) }))
	}
	if have && !in.Disabled {
		actions = append(actions, button("reveal", locales.ShowFolder(cx), lucide.FolderOpen, func() { m.reveal(cx, id) }))
	}
	if a.GitHub != "" {
		actions = append(actions, button("github", "GitHub", lucide.ExternalLink, func() { cx.OpenURL("https://github.com/"+a.GitHub, nil) }))
	}
	if have {
		actions = append(actions, button("uninstall", locales.Uninstall(cx), lucide.Trash, func() { m.uninstall(id) }))
	}
	children = append(children, vstack(core.Style{Gap: 8}, actions...))
	if err := m.found.Get()[id].Err; err != nil && len(list) == 0 {
		children = append(children, core.Text{TestID: "details-error", Content: message(cx, err), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Danger)})
	}
	if r.Notes != "" {
		children = append(children, vstack(core.Style{Gap: 8}, sectionTitle(locales.ReleaseNotes(cx)), core.View{TestID: "notes", Children: []core.Node{textview.TextView{Markdown: r.Notes, Styles: ui.TextViewStyles(cx)}}}))
	}
	if len(list) > 1 {
		var rows []core.Node
		for _, r := range list[:min(len(list), 8)] {
			rows = append(rows, m.versionRow(cx, id, r, in.Version == r.Version))
		}
		children = append(children, vstack(core.Style{Gap: 6}, append([]core.Node{sectionTitle(locales.Versions(cx))}, rows...)...))
	}
	return core.View{Style: core.Style{Padding: core.Edges{Top: 4, Left: 20, Right: 20, Bottom: 20}, Gap: 20}, Children: children}
}

func (m *model) versionRow(cx *core.Scope, id string, r source.Release, current bool) core.Node {
	colors := ui.ColorsOf(cx)
	var end core.Node = small("version-"+r.Version, locales.Install(cx), ui.ButtonGhost, m.busy, func() { m.goTo(id, r) })
	if current {
		end = ui.Badge{Text: locales.Installed(cx), Style: centered}
	}
	return hstack(core.Style{Gap: 8, MinHeight: core.Pt(34)},
		vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}, figures(func() string { return version(r.Version) }, colors.Text), figures(func() string { return locales.Day(cx, r.Published.Local()) }, colors.Faint)), end)
}

// packIcon is a folder of the pack's first four addons, as a phone shows one.
func packIcon(cx *core.Scope, addons []catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	var tiles []core.Node
	for _, a := range addons[:min(4, len(addons))] {
		tiles = append(tiles, tile(cx, a, 25))
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignContent: core.AlignStart, Width: core.Pt(72), Height: core.Pt(72), Padding: core.All(8), Gap: 4, CornerRadius: 16, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Surface(), BorderColor: colors.Line()} }, Children: tiles}
}

// installedPage lists every addon in the game: those managed here, then the ones that came another way.
func (m *model) installedPage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	tabs := func() []ui.Option[string] {
		label := func(text string, n int) string {
			if n == 0 {
				return text
			}
			return text + " " + strconv.Itoa(n)
		}
		off, broken := 0, 0
		for id, a := range m.state.Get().Addons {
			if a.Disabled {
				off++
			}
			if m.troubled(id) {
				broken++
			}
		}
		return []ui.Option[string]{
			{Value: "", Label: locales.FilterAll(cx), TestID: "filter-all"}, {Value: filterUpdates, Label: label(locales.FilterUpdates(cx), len(m.updates())), TestID: "filter-updates"},
			{Value: filterOff, Label: label(locales.FilterOff(cx), off), TestID: "filter-off"}, {Value: filterProblems, Label: label(locales.FilterProblems(cx), broken), TestID: "filter-problems"},
		}
	}
	return []core.Node{
		header(func() string { return locales.InstalledAddons(cx) },
			core.Show{When: func() bool { return len(m.updates()) > 0 }, Then: func(cx *core.Scope) core.Node {
				return ui.Button{TestID: "update-all", Text: locales.UpdateAll(cx), Disabled: m.busy, OnPress: func() { m.updateAddons(m.updates()) }}
			}},
			ui.Menu{TestID: "installed-menu", Trigger: ui.Button{Icon: lucide.Ellipsis, Label: locales.More(cx), Variant: ui.ButtonGhost}, Children: []core.Node{
				ui.MenuItem{TestID: "new-pack", Text: locales.NewPack(cx), Icon: lucide.PackagePlus, Disabled: func() bool { return len(m.state.Get().Addons) == 0 }, OnSelect: m.newPackSheet},
				ui.MenuItem{TestID: "import-pack", Text: locales.ImportPack(cx), Icon: lucide.PackageOpen, OnSelect: m.importSheet},
			}},
			ui.Button{TestID: "add", Text: locales.AddAddon(cx), Icon: lucide.Plus, Variant: ui.ButtonSecondary, OnPress: m.addSheet}),
		core.Show{When: func() bool { return len(m.adoptable()) > 0 }, Then: func(cx *core.Scope) core.Node {
			return banner("adoptable", lucide.Sparkles, colors.Accent, func() string { return locales.Adoptable(cx, len(m.adoptable())) }, small("adopt", locales.AdoptMore(cx), ui.ButtonSecondary, m.busy, m.adoptSheet))
		}},
		core.Show{When: func() bool { return len(m.state.Get().Addons) > 0 }, Then: func(*core.Scope) core.Node {
			return ui.Tabs[string]{TestID: "filter", Label: locales.InstalledAddons(cx), OptionsFunc: tabs, Value: m.filter.Get, OnChange: m.filter.Set, Style: core.Style{AlignSelf: core.AlignStart}}
		}},
		core.Dynamic(m.installedLists),
	}
}

func (m *model) troubled(id string) bool {
	return m.failed.Get()[id] != nil || m.found.Get()[id].Err != nil || slices.ContainsFunc(m.problems.Get(), func(p client.Problem) bool { return p.Addon == id })
}

func (m *model) installedLists(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	state, others, filter := m.state.Get(), m.others.Get(), m.filter.Get()
	if len(state.Addons)+len(others) == 0 {
		return core.View{Style: core.Style{AlignItems: core.AlignCenter}, Children: []core.Node{
			empty(cx, lucide.Puzzle, func() string { return locales.NoAddons(cx) }),
			ui.Button{TestID: "go-browse", Text: locales.OpenLibrary(cx), OnPress: func() { m.show(pageBrowse) }}}}
	}
	ids := slices.SortedFunc(maps.Keys(state.Addons), func(a, b string) int {
		return strings.Compare(strings.ToLower(state.Addons[a].Name), strings.ToLower(state.Addons[b].Name))
	})
	var mine, rest, sections []core.Node
	for _, id := range ids {
		_, newer := m.update(id)
		if filter == filterUpdates && !newer || filter == filterOff && !state.Addons[id].Disabled || filter == filterProblems && !m.troubled(id) {
			continue
		}
		mine = append(mine, m.addonRow(cx, id, ui.Switch{TestID: "switch-" + id, Label: state.Addons[id].Name, Size: ui.SizeSmall, Disabled: m.busy,
			Checked: func() bool { return !m.state.Get().Addons[id].Disabled }, OnChange: func(on bool) { m.setEnabled(id, on) }}))
	}
	if filter == "" {
		for _, f := range others {
			rest = append(rest, row(tile(cx, m.info(m.adoption(f).ID), iconColumn), name(cx, f.Title, func() string {
				if f.Name != f.Title {
					return f.Name
				}
				return ""
			}), figures(func() string { return version(f.Version) }, colors.Muted),
				ui.Menu{TestID: "found-menu-" + f.Name, Trigger: ui.Button{Icon: lucide.Ellipsis, Label: locales.More(cx), Variant: ui.ButtonGhost}, Children: []core.Node{
					ui.MenuItem{Text: locales.ShowFolder(cx), Icon: lucide.FolderOpen, OnSelect: func() { m.revealPath(cx, m.game.GetUntracked().AddonDir(f.Name)) }},
					ui.MenuItem{TestID: "found-off", Text: locales.TurnOff(cx), Icon: lucide.PowerOff, Disabled: m.busy, OnSelect: func() { m.turnOffFound(f) }},
					ui.MenuItem{TestID: "found-remove", Text: locales.Uninstall(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, Disabled: m.busy, OnSelect: func() { m.removeFound(f) }},
				}},
				ui.Switch{TestID: "found-switch-" + f.Name, Label: f.Title, Size: ui.SizeSmall, Disabled: m.busy, Checked: func() bool { return true }, OnChange: func(bool) { m.turnOffFound(f) }}))
		}
	}
	if len(mine) > 0 {
		sections = append(sections, table(cx, mine...))
	}
	if len(rest) > 0 {
		sections = append(sections, vstack(core.Style{Gap: 10}, sectionTitle(locales.Others(cx)), table(cx, rest...)))
	}
	if len(sections) == 0 {
		return empty(cx, lucide.CircleCheck, func() string { return locales.NothingHere(cx) })
	}
	return vstack(core.Style{Gap: 20}, sections...)
}

// finding is one result of the checkup, with its fix.
type finding struct {
	id, title, text, fix string
	severe               bool
	run                  func()
}

// findings are everything that keeps addons from working, worst first.
func (m *model) findings() []finding {
	cx := m.cx
	var banned, broken, minor []finding
	state := m.state.Get()
	for _, folder := range m.folders.Get() {
		if b, bad := setup.Banned(folder); bad {
			source := locales.BannedReported(cx, b.Date)
			if b.Official {
				source = locales.BannedOfficial(cx, b.Date)
			}
			banned = append(banned, finding{id: "banned-" + folder, title: folder, text: source, fix: locales.DeleteForever(cx), severe: true, run: func() { m.purge(folder) }})
		}
	}
	for i, p := range m.problems.Get() {
		title := p.Folder
		if a, ok := state.Addons[p.Addon]; ok {
			title = a.Name
		}
		f := finding{id: string(p.Kind) + "-" + strconv.Itoa(i), title: title}
		switch p.Kind {
		case client.ProblemMissing, client.ProblemChanged:
			f.text, f.fix, f.run = locales.ProblemFiles(cx), locales.Repair(cx), func() { m.repair(p.Addon) }
			if m.queryOf(p.Addon).Repo == "" {
				f.fix = ""
			}
			broken = append(broken, f)
		case client.ProblemNested, client.ProblemBranch:
			c := m.game.Get()
			f.text, f.fix, f.run = locales.ProblemPlace(cx), locales.Fix(cx), func() { m.do(func(context.Context) error { return c.FixFolder(p) }, nil) }
			broken = append(broken, f)
		case client.ProblemDependency:
			f.text = locales.ProblemNeeds(cx, p.Detail)
			if a, ok := m.catalog.Match([]string{p.Detail}); ok {
				f.fix, f.run = locales.InstallNamed(cx, a.Name), func() { m.install(a.ID) }
			}
			broken = append(broken, f)
		case client.ProblemNoForever:
			f.text = locales.ProblemOld(cx)
			if in, ok := state.Addons[p.Addon]; ok && !in.Disabled {
				f.fix, f.run = locales.TurnOff(cx), func() { m.setEnabled(p.Addon, false) }
			} else if i := slices.IndexFunc(m.others.Get(), func(o client.Found) bool { return slices.Contains(o.Folders, p.Folder) }); i >= 0 {
				other := m.others.Get()[i]
				f.fix, f.run = locales.TurnOff(cx), func() { m.turnOffFound(other) }
			}
			minor = append(minor, f)
		case client.ProblemTemporary, client.ProblemHuge:
			f.title, f.text, f.fix = p.Detail, locales.ProblemFile(cx, megabytes(p.Bytes)), locales.ShowFolder(cx)
			f.run = func() { m.revealPath(m.cx, filepath.Join(m.game.GetUntracked().Dir, filepath.FromSlash(p.Detail))) }
			minor = append(minor, f)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(state.Addons)) {
		for _, rival := range m.info(id).Conflicts {
			other, ok := state.Addons[rival]
			if in := state.Addons[id]; ok && id < rival && !in.Disabled && !other.Disabled {
				minor = append(minor, finding{id: "rivals-" + id, title: in.Name + " · " + other.Name, text: locales.ProblemRivals(cx), fix: locales.TurnOffOther(cx, other.Name), run: func() { m.setEnabled(rival, false) }})
			}
		}
	}
	return slices.Concat(banned, broken, minor)
}

func (m *model) checkupPage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	c := m.game.GetUntracked()
	return []core.Node{
		header(func() string { return locales.Checkup(cx) }, ui.Button{TestID: "recheck", Text: locales.CheckAgain(cx), Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: func() {
			m.do(func(context.Context) error { return nil }, func() {
				if len(m.findings()) == 0 {
					m.say(locales.NoProblems(cx))
				}
			})
		}}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			found := m.findings()
			if len(found) == 0 || c == nil {
				return empty(cx, lucide.CircleCheck, func() string { return locales.NoProblems(cx) })
			}
			var rows []core.Node
			for _, f := range found {
				color := colors.Warn
				if f.severe {
					color = colors.Danger
				}
				cells := []core.Node{
					core.View{Style: core.Style{Width: core.Pt(iconColumn), AlignItems: core.AlignCenter}, Children: []core.Node{core.Icon{SVG: lucide.TriangleAlert(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18)}, StyleFunc: ui.Colored(color)}}},
					vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 2}, core.Text{Content: f.title, MaxLines: 1, Style: ui.TypeLabel}, core.Text{Content: f.text, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}),
				}
				if f.fix != "" {
					cells = append(cells, small("fix-"+f.id, f.fix, ui.ButtonSecondary, m.busy, f.run))
				}
				rows = append(rows, row(cells...))
			}
			return table(cx, rows...)
		}),
	}
}

// backupsPage lists the copies of the game's settings.
func (m *model) backupsPage(cx *core.Scope) []core.Node {
	reasons := map[string]string{client.ReasonChange: locales.ReasonChange(cx), client.ReasonRestore: locales.ReasonRestore(cx), client.ReasonCopy: locales.ReasonCopy(cx), client.ReasonImport: locales.ReasonImport(cx), reasonQuit: locales.ReasonQuit(cx), "": locales.ReasonManual(cx)}
	return []core.Node{
		header(func() string { return locales.SettingsBackups(cx) },
			ui.Menu{TestID: "backups-menu", Trigger: ui.Button{Icon: lucide.Ellipsis, Label: locales.More(cx), Variant: ui.ButtonGhost}, Children: []core.Node{
				ui.MenuItem{TestID: "copy-settings", Text: locales.CopySettings(cx), Icon: lucide.Users, OnSelect: m.copySheet},
				ui.MenuItem{TestID: "import-settings", Text: locales.ImportSettings(cx), Icon: lucide.Upload, Disabled: m.busy, OnSelect: m.importSettings},
			}},
			ui.Button{TestID: "back-up", Text: locales.BackUpNow(cx), Disabled: m.busy, OnPress: m.backUpNow}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			list := m.snapshots.Get()
			if len(list) == 0 {
				return empty(cx, lucide.Archive, func() string { return locales.NoBackups(cx) })
			}
			var rows []core.Node
			for i, s := range list {
				rows = append(rows, row(
					vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 1}, core.Text{Content: locales.InstallTime(cx, s.Time.Local()), Style: ui.TypeLabel}, core.Text{Content: reasons[s.Reason], Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}),
					figures(func() string { return megabytes(s.Bytes) }, colors.Muted),
					small("restore-"+strconv.Itoa(i), locales.RestoreMore(cx), ui.ButtonSecondary, m.busy, func() { m.restoreSheet(s) }),
					ui.Menu{TestID: "backup-menu-" + strconv.Itoa(i), Trigger: ui.Button{Icon: lucide.Ellipsis, Label: locales.More(cx), Variant: ui.ButtonGhost}, Children: []core.Node{
						ui.MenuItem{TestID: "export-settings", Text: locales.SaveToFile(cx), Icon: lucide.Download, OnSelect: func() { m.exportSettings(s.ID) }},
						ui.MenuItem{TestID: "delete-settings", Text: locales.DeleteMore(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, Disabled: m.busy, OnSelect: func() { m.deleteSnapshot(s) }},
					}}))
			}
			return card(cx, 14, rows...)
		}),
	}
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

var kindIcons = map[client.Kind]func() *core.SVG{
	client.KindInstall: lucide.Download, client.KindUpdate: lucide.CircleArrowUp, client.KindRemove: lucide.Trash, client.KindEnable: lucide.Power, client.KindDisable: lucide.PowerOff,
	client.KindRollback: lucide.Undo2, client.KindPack: lucide.Package, client.KindAdopt: lucide.Sparkles, client.KindRepair: lucide.Wrench,
}

// historyPage lists what changed, the last change still in place with a way to undo it.
func (m *model) historyPage(cx *core.Scope) []core.Node {
	confirm := core.NewSignal(cx, false)
	return []core.Node{
		pageTitle(func() string { return locales.History(cx) }),
		core.Dynamic(func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			entries := m.history.Get()
			if len(entries) == 0 {
				return empty(cx, lucide.Clock, func() string { return locales.NoHistory(cx) })
			}
			last := slices.IndexFunc(entries, func(e client.Entry) bool { return !e.Undone })
			var rows []core.Node
			for i, e := range entries {
				icon := kindIcons[e.Kind]
				if icon == nil {
					icon = lucide.Puzzle
				}
				cells := []core.Node{
					core.View{Style: core.Style{Width: core.Pt(iconColumn), AlignItems: core.AlignCenter}, Children: []core.Node{core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18)}, StyleFunc: ui.Colored(colors.Muted)}}},
					name(cx, m.kindTitle(e.Kind, e.Label), func() string { return locales.InstallTime(cx, e.Time.Local()) }),
				}
				switch {
				case e.Undone:
					cells = append(cells, ui.Badge{Text: locales.Undone(cx), Style: core.Style{AlignSelf: core.AlignCenter}})
				case i == last:
					cells = append(cells, small("undo", locales.Undo(cx), ui.ButtonSecondary, m.busy, func() { confirm.Set(true) }))
				}
				rows = append(rows, row(cells...))
			}
			return table(cx, rows...)
		}),
		m.undoDialog(cx, confirm),
	}
}
