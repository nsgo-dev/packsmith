package main

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/look"
	"github.com/houko/packsmith/locales"
)

// libraryPage is every addon on offer, by search and category.
func (m *model) libraryPage(cx *core.Scope) core.Node {
	return core.View{TestID: "page", Style: ui.FillRest.Merge(core.Style{Direction: core.Row}), StyleFunc: func() core.Style {
		s := core.Style{Padding: core.Edges{Top: navHeight + 12 + m.room(), Left: margin(cx) - 10}, Gap: 26}
		if narrow(cx) {
			s.Padding.Top -= 12
			s.Gap = 10
		}
		return s
	}, Children: []core.Node{m.categoryColumn(cx), core.Dynamic(m.results)}}
}

func (m *model) categoryColumn(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	counts := map[string]int{"": len(m.catalog.Addons)}
	for _, a := range m.catalog.Addons {
		counts[a.Category]++
	}
	item := func(id, title string, icon func() *core.SVG, tint func() core.Color) core.Node {
		selected := func() bool { return m.category.Get() == id }
		cells := []core.Node{glyph(icon, 16, tint), core.Show{When: func() bool { return !narrow(cx) }, Then: func(*core.Scope) core.Node {
			return core.Group{
				core.Text{Content: title, MaxLines: 1, Style: grow.Merge(buttonText), StyleFunc: func() core.Style {
					if selected() {
						return core.Style{Color: colors.Text()}
					}
					return core.Style{Color: colors.Muted()}
				}},
				text(strconv.Itoa(counts[id]), typeMeta, colors.Faint),
			}
		}}}
		var tip core.Node
		if narrow(cx) {
			tip = core.Text{Content: title + " " + strconv.Itoa(counts[id]), Style: typeSmall}
		}
		return ringed(cx, -2, core.View{TestID: "category-" + id, Role: core.RoleButton, Label: title, Selected: selected, Tooltip: tip, OnPress: func(core.PressEvent) { m.category.Set(id) },
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(36), Padding: core.Symmetric(0, 10), CornerRadius: 8, FlexShrink: core.NoShrink, Cursor: core.CursorPointer},
			StyleFunc: func() core.Style {
				s := core.Style{Hover: &core.Style{Background: colors.Hover()}}
				if selected() {
					s = core.Style{Background: colors.Pressed()}
				}
				if narrow(cx) {
					s.JustifyContent = core.JustifyCenter
				}
				return s
			}, Children: cells})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		items := []core.Node{item("", locales.AllAddons(cx), lucide.LayoutGrid, colors.Muted)}
		for _, c := range m.catalog.Categories {
			items = append(items, item(c.ID, c.Name.In(language(cx)), categoryIcon(c.ID), func() core.Color { return look.CategorySign(categoryHue(c.ID), cx.Dark()) }))
		}
		width := core.Points(194)
		if narrow(cx) {
			width = 44
		}
		return core.Scroll{TestID: "categories", HideIndicator: true, Style: core.Style{Width: core.Pt(width), FlexShrink: core.NoShrink}, Children: []core.Node{vstack(core.Style{Gap: 1, Padding: core.Edges{Bottom: 20}}, items...)}}
	})
}

// results are the addons of the category chosen that match the search.
func (m *model) results(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	query, category := m.query.Get(), m.category.Get()
	found := m.catalog.Search(query, category, language(cx))
	title := locales.AllAddons(cx)
	for _, c := range m.catalog.Categories {
		if c.ID == category {
			title = c.Name.In(language(cx))
		}
	}
	head := []core.Node{}
	if query != "" {
		title = "“" + query + "”"
	}
	head = append(head, pageTitle(func() string { return title }))
	if query != "" {
		head = append(head, text(strconv.Itoa(len(found)), typeText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Faint))
	}
	head = append(head, spacer(), big(ui.Button{TestID: "add", Text: locales.AddAddon(cx), Icon: lucide.Plus, Variant: ui.ButtonSecondary, OnPress: m.addSheet}))

	var gone []core.Node
	for _, u := range m.catalog.SearchUnavailable(query) {
		gone = append(gone, m.unavailableRow(cx, u))
	}
	n := 3
	if narrow(cx) {
		n = 2
	}
	side := margin(cx)
	var top core.Node
	if len(gone) > 0 {
		top = vstack(core.Style{Margin: core.Edges{Bottom: 2}}, gone...)
	}
	body := core.Node(core.List{Style: ui.FillRest.Merge(core.Style{Padding: core.Edges{Left: 2, Right: side, Top: 2, Bottom: 28}}), NumColumns: n, Gap: 10, ColumnGap: 10, EstimatedSize: cardHeight,
		Count: func() int { return len(found) }, Key: func(i int) any { return found[i].ID },
		Row:    func(cx *core.Scope, r core.ListRow) core.Node { return m.addonCard(cx, found[r.Index()].ID) },
		Header: top})
	if len(found) == 0 {
		if len(gone) == 0 {
			gone = append(gone, empty(cx, locales.NoMatches(cx)))
		}
		body = core.Scroll{Style: ui.FillRest, Children: []core.Node{vstack(core.Style{Padding: core.Edges{Left: 2, Right: side, Top: 2}}, gone...)}}
	}
	return vstack(grow.Merge(core.Style{AlignSelf: core.AlignStretch}), core.View{Style: core.Style{Padding: core.Edges{Right: side, Left: 2}}, Children: []core.Node{header(head...)}}, body)
}

// unavailableRow says why a well-known addon is not on offer, and what does its job.
func (m *model) unavailableRow(cx *core.Scope, u catalog.Unavailable) core.Node {
	colors := ui.ColorsOf(cx)
	cells := []core.Node{vstack(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(180)}, text(u.Name, typeName, colors.Text), core.Text{Content: u.Reason.In(language(cx)), Style: typeSmall, StyleFunc: ui.Colored(colors.Muted)})}
	if len(u.Use) > 0 {
		links := []core.Node{text(locales.UseInstead(cx), typeText, colors.Muted)}
		for _, id := range u.Use {
			links = append(links, little(ui.Button{TestID: "use-" + id, Text: m.about(id).Name, Variant: ui.ButtonSecondary, OnPress: func() { m.showAddon(id) }}))
		}
		cells = append(cells, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 8, FlexShrink: core.Shrink(1)}, Children: links})
	}
	return core.View{TestID: "unavailable", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, MinHeight: core.Pt(62), Padding: core.Edges{Top: 10, Bottom: 10, Left: 16, Right: 12}, CornerRadius: 12, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: cells}
}
