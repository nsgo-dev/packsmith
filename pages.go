package main

import (
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/locales"
)

// The widths of the tables' columns.
const (
	iconColumn    core.Points = 36
	versionColumn core.Points = 84
	sizeColumn    core.Points = 64
	linkColumn    core.Points = 28
)

const none = "–"

// packPage shows a pack: what can be done with it, and each addon's installed and newest versions.
func (m *model) packPage(cx *core.Scope, p catalog.Pack) []core.Node {
	colors := ui.ColorsOf(cx)
	addons := m.catalog.AddonsOf(p)
	info := func() string {
		latest := m.latest.Get()
		if latest == nil {
			return locales.PackCount(cx, len(addons))
		}
		var size int64
		for _, a := range addons {
			size += latest[a.ID].Size
		}
		return locales.PackInfo(cx, len(addons), megabytes(size))
	}
	rows := make([]core.Node, 0, len(addons))
	for _, a := range addons {
		rows = append(rows, m.addonRow(cx, a))
	}
	return []core.Node{
		hstack(core.Style{Gap: 16},
			packIcon(cx, addons),
			vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 2},
				pageTitle(func() string { return p.Name.In(language(cx)) }),
				core.Text{ContentFunc: info, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
			),
			core.Show{When: func() bool { return m.job.Get().pack == p.ID }, Then: m.progress, Else: func(cx *core.Scope) core.Node { return m.installButton(cx, p) }},
		),
		table(cx, headRow(cx,
			firstHead(cx),
			cell(cx, versionColumn, func() string { return locales.ColumnInstalled(cx) }),
			cell(cx, versionColumn, func() string { return locales.ColumnLatest(cx) }),
			cell(cx, sizeColumn, func() string { return locales.ColumnSize(cx) }),
			core.View{Style: core.Style{Width: core.Pt(linkColumn)}},
		), rows...),
	}
}

func (m *model) addonRow(cx *core.Scope, a catalog.Addon) core.Node {
	return row(
		tile(cx, a, iconColumn),
		name(cx, a.Name, func() string { return a.Summary.In(language(cx)) }),
		cell(cx, versionColumn, func() string {
			if in, ok := m.state.Get().Addons[a.ID]; ok {
				return shortVersion(in.Version)
			}
			return none
		}),
		cell(cx, versionColumn, func() string {
			if r, ok := m.latest.Get()[a.ID]; ok {
				return shortVersion(r.Version)
			}
			return none
		}),
		cell(cx, sizeColumn, func() string {
			if r, ok := m.latest.Get()[a.ID]; ok {
				return megabytes(r.Size)
			}
			return none
		}),
		ui.IconButton{Icon: lucide.ExternalLink, Label: locales.OpenPage(cx, a.Name), Size: linkColumn, IconSize: 14,
			OnPress: func() { cx.OpenURL("https://github.com/"+a.GitHub, nil) }},
	)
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

func (m *model) installButton(cx *core.Scope, p catalog.Pack) core.Node {
	return ui.Button{TestID: "install-" + p.ID, Style: core.Style{MinWidth: core.Pt(96)}, OnPress: func() { m.install(p) },
		Disabled: func() bool { return m.busy() || m.latest.Get() == nil || m.status(p) == current },
		TextFunc: func() string {
			switch m.status(p) {
			case outdated:
				return locales.Update(cx)
			case current:
				return locales.UpToDate(cx)
			case other:
				return locales.SwitchPack(cx)
			}
			return locales.Install(cx)
		}}
}

func (m *model) progress(cx *core.Scope) core.Node {
	label := func() string {
		if share := m.job.Get().share; share < 1 {
			return locales.Downloading(cx, strconv.Itoa(int(share*100)))
		}
		return locales.Installing(cx)
	}
	return hstack(core.Style{Gap: 12},
		vstack(core.Style{Width: core.Pt(180), Gap: 6},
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
	page := []core.Node{pageTitle(func() string { return locales.InstalledAddons(cx) })}
	state, others := m.state.Get(), m.others.Get()
	head := func() core.Node {
		return headRow(cx, firstHead(cx), cell(cx, versionColumn, func() string { return locales.ColumnVersion(cx) }))
	}
	var rows []core.Node
	for _, a := range m.catalog.Addons {
		if in, ok := state.Addons[a.ID]; ok {
			rows = append(rows, row(tile(cx, a, iconColumn), name(cx, a.Name, func() string { return a.Summary.In(language(cx)) }), cell(cx, versionColumn, func() string { return shortVersion(in.Version) })))
		}
	}
	if len(rows) > 0 {
		page = append(page, vstack(core.Style{Gap: 10}, sectionTitle(locales.FromPack(cx)), table(cx, head(), rows...)))
	}
	if len(others) > 0 {
		rows = nil
		for _, f := range others {
			var folder func() string
			if f.Name != f.Title {
				folder = func() string { return f.Name }
			}
			rows = append(rows, row(tile(cx, catalog.Addon{}, iconColumn), name(cx, f.Title, folder), cell(cx, versionColumn, func() string {
				if f.Version == "" {
					return none
				}
				return f.Version
			})))
		}
		page = append(page, vstack(core.Style{Gap: 10}, sectionTitle(locales.Others(cx)), table(cx, head(), rows...)))
	}
	if len(page) == 1 {
		page = append(page, empty(cx, func() string { return locales.NoAddons(cx) }))
	}
	return page
}

// historyPage lists the installs, the last one still in place with a way to undo it.
func (m *model) historyPage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	page := []core.Node{pageTitle(func() string { return locales.History(cx) })}
	entries := m.history.Get()
	if len(entries) == 0 {
		return append(page, empty(cx, func() string { return locales.NoHistory(cx) }))
	}
	confirm := core.NewSignal(cx, false)
	last := slices.IndexFunc(entries, func(e client.Entry) bool { return !e.Undone })
	var rows []core.Node
	for i, e := range entries {
		title := e.Pack
		for _, p := range m.catalog.Packs {
			if p.ID == e.Pack {
				title = p.Name.In(language(cx))
			}
		}
		cells := []core.Node{
			core.Icon{SVG: lucide.Package(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18)}, StyleFunc: ui.Colored(colors.Muted)},
			name(cx, title, func() string { return locales.InstallTime(cx, e.Time.Local()) }),
		}
		switch {
		case e.Undone:
			cells = append(cells, ui.Badge{Text: locales.Undone(cx)})
		case i == last:
			cells = append(cells, ui.Button{TestID: "undo", TextFunc: func() string { return locales.Undo(cx) }, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: func() { confirm.Set(true) }})
		}
		rows = append(rows, row(cells...))
	}
	return append(page, table(cx, nil, rows...), m.undoDialog(cx, confirm))
}
