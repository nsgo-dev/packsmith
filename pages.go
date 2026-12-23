package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/locales"
)

const iconColumn core.Points = 36

// packPage shows a pack: what can be done with it, and its addons with their versions.
func (m *model) packPage(cx *core.Scope, p catalog.Pack) []core.Node {
	colors := ui.ColorsOf(cx)
	addons := m.catalog.AddonsOf(p)
	rows := make([]core.Node, 0, len(addons))
	for _, a := range addons {
		rows = append(rows, m.addonRow(cx, a))
	}
	return []core.Node{
		hstack(core.Style{Gap: 16},
			packIcon(cx, addons),
			vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 4},
				pageTitle(func() string { return p.Name.In(language(cx)) }),
				core.Show{When: func() bool { return m.latest.Get() != nil }, Then: func(cx *core.Scope) core.Node {
					return core.Text{ContentFunc: func() string {
						var size int64
						for _, a := range addons {
							size += m.latest.Get()[a.ID].Size
						}
						return locales.PackInfo(cx, len(addons), megabytes(size))
					}, MaxLines: 1, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}
				}, Else: func(*core.Scope) core.Node { return ui.SkeletonBlock{Width: core.Pt(120), Height: core.Pt(14)} }},
			),
			core.Show{When: func() bool { return m.job.Get().pack == p.ID }, Then: m.progress, Else: func(cx *core.Scope) core.Node { return m.packAction(cx, p) }},
		),
		table(cx, rows...),
	}
}

// packAction installs the pack or, with nothing left to install, goes on to the game.
func (m *model) packAction(cx *core.Scope, p catalog.Pack) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{When: func() bool { return m.status(p) == current }, Then: func(cx *core.Scope) core.Node {
		return hstack(core.Style{Gap: 12},
			hstack(core.Style{Gap: 5},
				core.Icon{SVG: lucide.CircleCheck(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}, StyleFunc: ui.Colored(colors.Up)},
				core.Text{TestID: "current-" + p.ID, ContentFunc: func() string { return locales.UpToDate(cx) }, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
			),
			ui.Button{TestID: "battlenet", TextFunc: func() string { return locales.OpenBattleNet(cx) }, OnPress: m.openBattleNet},
		)
	}, Else: func(cx *core.Scope) core.Node {
		return ui.Button{TestID: "install-" + p.ID, Style: core.Style{MinWidth: core.Pt(96)}, OnPress: func() { m.request(p) },
			Disabled: func() bool { return m.busy() || m.running.Get() || m.latest.Get() == nil },
			TextFunc: func() string {
				switch m.status(p) {
				case outdated:
					return locales.Update(cx)
				case other:
					return locales.SwitchPack(cx)
				}
				return locales.Install(cx)
			}}
	}}
}

// addonRow is an addon of a pack. Pressing it shows its details.
func (m *model) addonRow(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	toggle := func() {
		if m.addon.GetUntracked() == a.ID {
			m.addon.Set("")
		} else {
			m.addon.Set(a.ID)
		}
	}
	return ui.ContextMenu{Trigger: core.View{TestID: "addon-" + a.ID, Role: core.RoleButton, Label: a.Name, OnPress: func(core.PressEvent) { toggle() }, Style: rowStyle,
		StyleFunc: func() core.Style {
			s := core.Style{Hover: &core.Style{Background: colors.Hover()}, Active: &core.Style{Background: colors.Pressed()}}
			if m.addon.Get() == a.ID {
				s.Background = colors.Pressed()
			}
			return s
		},
		Children: []core.Node{
			tile(cx, a, iconColumn),
			name(cx, a.Name, func() string { return a.Summary.In(language(cx)) }),
			m.version(cx, a),
			core.Icon{SVG: lucide.ChevronRight(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)}, StyleFunc: ui.Colored(colors.Faint)},
		}}, Children: m.addonMenu(cx, a)}
}

func (m *model) addonMenu(cx *core.Scope, a catalog.Addon) []core.Node {
	return []core.Node{
		ui.MenuItem{Text: locales.Details(cx), Icon: lucide.PanelRight, OnSelect: func() { m.addon.Set(a.ID) }},
		ui.MenuItem{Text: locales.ReleaseNotes(cx), Icon: lucide.FileText, Disabled: func() bool { return m.latest.Get()[a.ID].Page == "" }, OnSelect: func() { cx.OpenURL(m.latest.GetUntracked()[a.ID].Page, nil) }},
		ui.MenuSeparator{},
		ui.MenuItem{Text: locales.ShowFolder(cx), Icon: lucide.FolderOpen, Disabled: func() bool { return len(m.state.Get().Addons[a.ID].Folders) == 0 }, OnSelect: func() { m.reveal(cx, m.state.GetUntracked().Addons[a.ID].Folders[0]) }},
		ui.MenuItem{Text: locales.OpenPage(cx, a.Name), Icon: lucide.ExternalLink, OnSelect: func() { openRepo(cx, a) }},
	}
}

func openRepo(cx *core.Scope, a catalog.Addon) { cx.OpenURL("https://github.com/"+a.GitHub, nil) }

func (m *model) reveal(cx *core.Scope, folder string) {
	desktop.RevealFile(cx, m.game.GetUntracked().AddonDir(folder), func(err error) {
		if err != nil {
			m.err.Set(err)
		}
	})
}

// version is an addon's version: the one installed, the one an update brings, or the one an install would.
func (m *model) version(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{When: func() bool { return m.latest.Get() == nil && m.state.Get().Addons[a.ID].Version == "" },
		Then: func(*core.Scope) core.Node { return ui.SkeletonBlock{Width: core.Pt(52), Height: core.Pt(12)} },
		Else: func(cx *core.Scope) core.Node {
			update := func() (from, to string, ok bool) {
				in, r := m.state.Get().Addons[a.ID], m.latest.Get()[a.ID]
				return shortVersion(in.Version), shortVersion(r.Version), in.Version != "" && r.Version != "" && in.Version != r.Version
			}
			return core.Show{When: func() bool { _, _, ok := update(); return ok },
				Then: func(cx *core.Scope) core.Node {
					return hstack(core.Style{Gap: 6},
						figures(func() string { from, _, _ := update(); return from }, colors.Faint),
						core.Icon{SVG: lucide.ArrowRight(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}, StyleFunc: ui.Colored(colors.Faint)},
						figures(func() string { _, to, _ := update(); return to }, colors.Accent))
				},
				Else: func(*core.Scope) core.Node {
					return figures(func() string {
						if from, to, _ := update(); from == "" {
							return to
						} else {
							return from
						}
					}, colors.Muted)
				}}
		}}
}

// details is the panel about one addon.
func (m *model) details(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	i := slices.IndexFunc(m.catalog.Addons, func(a catalog.Addon) bool { return a.ID == m.addon.Get() })
	if i < 0 {
		return core.View{}
	}
	a := m.catalog.Addons[i]
	r, in := m.latest.Get()[a.ID], m.state.Get().Addons[a.ID]
	owner, _, _ := strings.Cut(a.GitHub, "/")
	var facts []core.Node
	fact := func(label, value string) {
		if value != "" {
			facts = append(facts, hstack(core.Style{Gap: 12},
				core.Text{Content: label, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1}), StyleFunc: ui.Colored(colors.Muted)},
				core.Text{Content: value, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontVariant: core.FontTabularNums})}))
		}
	}
	fact(locales.ColumnInstalled(cx), shortVersion(in.Version))
	fact(locales.ColumnLatest(cx), shortVersion(r.Version))
	if !r.Published.IsZero() {
		fact(locales.Released(cx), locales.Day(cx, r.Published.Local()))
	}
	if r.Size > 0 {
		fact(locales.ColumnSize(cx), megabytes(r.Size))
	}
	fact(locales.Author(cx), owner)
	if len(in.Folders) > 0 {
		fact(locales.Folders(cx), strconv.Itoa(len(in.Folders)))
	}
	wide := core.Style{Width: core.Pct(100)}
	actions := []core.Node{}
	if r.Page != "" {
		actions = append(actions, ui.Button{TestID: "notes", Text: locales.ReleaseNotes(cx), Icon: lucide.FileText, Variant: ui.ButtonSecondary, Style: wide, OnPress: func() { cx.OpenURL(r.Page, nil) }})
	}
	actions = append(actions, ui.Button{Text: "GitHub", Icon: lucide.ExternalLink, Variant: ui.ButtonSecondary, Style: wide, OnPress: func() { openRepo(cx, a) }})
	if len(in.Folders) > 0 {
		actions = append(actions, ui.Button{TestID: "reveal", Text: locales.ShowFolder(cx), Icon: lucide.FolderOpen, Variant: ui.ButtonSecondary, Style: wide, OnPress: func() { m.reveal(cx, in.Folders[0]) }})
	}
	return core.Scroll{TestID: "details", Style: ui.FillRest, Children: []core.Node{core.View{Style: core.Style{Padding: core.Edges{Top: 4, Left: 20, Right: 20, Bottom: 20}, Gap: 20}, Children: []core.Node{
		core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			tile(cx, a, 64),
			core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 2}, Children: []core.Node{
				core.Text{Content: a.Name, Role: core.RoleHeader, Style: ui.TypeTitle},
				core.Text{Content: a.Summary.In(language(cx)), Style: ui.TypeCaption.Merge(core.Style{TextAlign: core.TextAlignCenter}), StyleFunc: ui.Colored(colors.Muted)},
			}},
		}},
		vstack(core.Style{Gap: 10}, facts...),
		vstack(core.Style{Gap: 8}, actions...),
	}}}}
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

func (m *model) progress(cx *core.Scope) core.Node {
	label := func() string {
		if share := m.job.Get().share; share < 1 {
			return locales.Downloading(cx, strconv.Itoa(int(share*100)))
		}
		return locales.Installing(cx)
	}
	return hstack(core.Style{Gap: 12},
		vstack(core.Style{Width: core.Pt(150), Gap: 6},
			core.Text{TestID: "progress", ContentFunc: label, Style: ui.TypeCaption.Merge(core.Style{FontVariant: core.FontTabularNums})},
			ui.Progress{LabelFunc: label, Value: func() float32 { return float32(m.job.Get().share * 100) }},
		),
		// Moving the folders takes a moment and must not stop halfway, so only the download can be cancelled.
		core.Show{When: func() bool { return m.job.Get().share < 1 }, Then: func(cx *core.Scope) core.Node {
			return ui.Button{TestID: "cancel", TextFunc: func() string { return locales.Cancel(cx) }, Variant: ui.ButtonSecondary, OnPress: func() { m.stop() }}
		}},
	)
}

// installedPage lists every addon in the game: the pack's, then the ones that came another way.
func (m *model) installedPage(cx *core.Scope) []core.Node {
	state, others := m.state.Get(), m.others.Get()
	title := pageTitle(func() string { return locales.InstalledAddons(cx) })
	if len(state.Addons)+len(others) == 0 {
		return []core.Node{title, empty(cx, lucide.Puzzle, func() string { return locales.NoAddons(cx) })}
	}
	return []core.Node{
		hstack(core.Style{Gap: 16}, title, core.View{Style: core.Style{FlexGrow: 1}},
			ui.Input{TestID: "search", Value: m.query.Get, OnChange: m.query.Set, Placeholder: locales.Search(cx), Label: locales.Search(cx), Style: core.Style{Width: core.Pt(200)}}),
		core.Dynamic(func(cx *core.Scope) core.Node { return m.installedLists(cx, state, others) }),
	}
}

// installedLists are the installed addons that match the search.
func (m *model) installedLists(cx *core.Scope, state client.State, others []client.Folder) core.Node {
	colors := ui.ColorsOf(cx)
	query := strings.ToLower(strings.TrimSpace(m.query.Get()))
	matches := func(names ...string) bool {
		return slices.ContainsFunc(names, func(s string) bool { return strings.Contains(strings.ToLower(s), query) })
	}
	var mine, rest, sections []core.Node
	for _, a := range m.catalog.Addons {
		if in, ok := state.Addons[a.ID]; ok && matches(append(in.Folders, a.Name, a.Summary.In(language(cx)))...) {
			mine = append(mine, m.addonRow(cx, a))
		}
	}
	for _, f := range others {
		if !matches(f.Name, f.Title) {
			continue
		}
		var folder func() string
		if f.Name != f.Title {
			folder = func() string { return f.Name }
		}
		rest = append(rest, ui.ContextMenu{Trigger: row(tile(cx, catalog.Addon{}, iconColumn), name(cx, f.Title, folder), figures(func() string { return f.Version }, colors.Muted)),
			Children: []core.Node{ui.MenuItem{Text: locales.ShowFolder(cx), Icon: lucide.FolderOpen, OnSelect: func() { m.reveal(cx, f.Name) }}}})
	}
	if len(mine) > 0 {
		sections = append(sections, vstack(core.Style{Gap: 10}, sectionTitle(locales.FromPack(cx)), table(cx, mine...)))
	}
	if len(rest) > 0 {
		sections = append(sections, vstack(core.Style{Gap: 10}, sectionTitle(locales.Others(cx)), table(cx, rest...)))
	}
	if len(sections) == 0 {
		return empty(cx, lucide.SearchX, func() string { return locales.NoMatches(cx) })
	}
	return vstack(core.Style{Gap: 20}, sections...)
}

// historyPage lists the installs, the last one still in place with a way to undo it.
func (m *model) historyPage(cx *core.Scope) []core.Node {
	page := []core.Node{pageTitle(func() string { return locales.History(cx) })}
	entries := m.history.Get()
	if len(entries) == 0 {
		return append(page, empty(cx, lucide.Clock, func() string { return locales.NoHistory(cx) }))
	}
	confirm := core.NewSignal(cx, false)
	last := slices.IndexFunc(entries, func(e client.Entry) bool { return !e.Undone })
	var rows []core.Node
	for i, e := range entries {
		title, icon := e.Pack, tile(cx, catalog.Addon{}, iconColumn)
		if p, ok := m.pack(e.Pack); ok {
			title, icon = p.Name.In(language(cx)), tile(cx, m.catalog.AddonsOf(p)[0], iconColumn)
		}
		cells := []core.Node{icon, name(cx, title, func() string { return locales.InstallTime(cx, e.Time.Local()) })}
		switch {
		case e.Undone:
			cells = append(cells, ui.Badge{Text: locales.Undone(cx), Style: core.Style{AlignSelf: core.AlignCenter}})
		case i == last:
			cells = append(cells, ui.Button{TestID: "undo", TextFunc: func() string { return locales.Undo(cx) }, Variant: ui.ButtonSecondary,
				Disabled: func() bool { return m.busy() || m.running.Get() }, OnPress: func() { confirm.Set(true) }})
		}
		rows = append(rows, row(cells...))
	}
	return append(page, table(cx, rows...), m.undoDialog(cx, confirm))
}
