package app

import (
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/locales"
)

// libraryPage is every addon on offer, with a single-select category filter bar at the top.
func (m *model) libraryPage(cx *core.Scope) core.Node {
	return core.View{
		TestID: "page",
		Style:  ui.FillRest,
		StyleFunc: func() core.Style {
			top := core.Points(22) + m.room()
			if narrow(cx) {
				top = 16 + m.room()
			}
			return core.Style{Padding: core.Edges{Top: top}}
		},
		Children: []core.Node{
			core.Dynamic(m.libraryHeader),
			m.categoryFilters(cx),
			core.Dynamic(m.results),
		},
	}
}

func (m *model) libraryHeader(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	query, category := m.query.Get(), m.category.Get()
	title := locales.Library(cx)
	head := []core.Node{}
	if query != "" {
		found := m.offer(m.catalog.Search(query, category, language(cx)))
		title = "“" + query + "”"
		head = append(head, pageTitle(func() string { return title }),
			text(strconv.Itoa(len(found)), typeText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Faint))
	} else {
		head = append(head, pageTitle(func() string { return title }))
	}
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{Padding: core.Edges{Left: leftMargin(cx), Right: margin(cx)}}
		},
		Children: []core.Node{header(head...)},
	}
}

func (m *model) categoryFilters(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	chip := func(id, title string, icon func() *core.SVG) core.Node {
		selected := func() bool { return m.category.Get() == id }
		ink := func() core.Color {
			if selected() {
				return colors.Background()
			}
			return colors.Muted()
		}
		return ringed(cx, 1, core.View{
			TestID:   "category-" + id,
			Role:     core.RoleButton,
			Label:    title,
			Selected: selected,
			OnPress:  func(core.PressEvent) { m.category.Set(id) },
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
				Height: core.Pt(32), Padding: core.Symmetric(0, 12),
				CornerRadius: 16, BorderCurve: core.BorderCurveContinuous,
				BorderWidth: 1, FlexShrink: core.NoShrink, Cursor: core.CursorPointer,
			},
			StyleFunc: func() core.Style {
				if selected() {
					return core.Style{Background: colors.Text(), BorderColor: colors.Text()}
				}
				return core.Style{
					Background:  colors.Surface(),
					BorderColor: colors.Line(),
					Hover:       &core.Style{Background: colors.Hover()},
				}
			},
			Children: []core.Node{
				glyph(icon, 14, ink),
				core.Text{
					Content:  title,
					MaxLines: 1,
					Style:    buttonText,
					StyleFunc: func() core.Style {
						if selected() {
							return core.Style{Color: colors.Background()}
						}
						return core.Style{Color: colors.Text()}
					},
				},
			},
		})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		items := []core.Node{chip("", locales.AllAddons(cx), lucide.LayoutGrid)}
		offer := m.offer(m.catalog.Addons)
		for _, c := range m.catalog.Categories {
			if !slices.ContainsFunc(offer, func(a catalog.Addon) bool { return a.Category == c.ID }) {
				continue
			}
			items = append(items, chip(c.ID, c.Name.In(language(cx)), categoryIcon(c.ID)))
		}
		return core.Scroll{
			TestID:        "categories",
			Horizontal:    true,
			HideIndicator: true,
			NoShrink:      true,
			Style:         core.Style{FlexShrink: core.NoShrink, Margin: core.Edges{Bottom: 6}},
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
					StyleFunc: func() core.Style {
						return core.Style{Padding: core.Edges{Left: leftMargin(cx), Right: margin(cx), Top: 2, Bottom: 10}}
					},
					Children: items,
				},
			},
		}
	})
}

// results are the addons of the chosen filter that match the search.
func (m *model) results(cx *core.Scope) core.Node {
	query, category := m.query.Get(), m.category.Get()
	found := m.offer(m.catalog.Search(query, category, language(cx)))
	var gone []core.Node
	for _, u := range m.catalog.SearchUnavailable(query) {
		// The other reasons are about Forever.
		if u.Always || m.version() == game.Forever {
			gone = append(gone, m.unavailableRow(cx, u))
		}
	}
	n := 3
	if narrow(cx) {
		n = 2
	}
	left, right := leftMargin(cx), margin(cx)
	var top core.Node
	if len(gone) > 0 {
		top = vstack(core.Style{Margin: core.Edges{Bottom: 2}}, gone...)
	}
	if len(found) == 0 {
		if len(gone) == 0 {
			gone = append(gone, empty(cx, locales.NoMatches(cx)))
		}
		return core.Scroll{Style: ui.FillRest, Children: []core.Node{vstack(core.Style{Padding: core.Edges{Left: left, Right: right, Top: 2, Bottom: 28}}, gone...)}}
	}
	return core.List{
		Style:         ui.FillRest.Merge(core.Style{Padding: core.Edges{Left: left, Right: right, Top: 2, Bottom: 28}}),
		NumColumns:    n,
		Gap:           10,
		ColumnGap:     10,
		EstimatedSize: cardHeight,
		Count:         func() int { return len(found) },
		Key:           func(i int) any { return found[i].ID },
		Row:           func(cx *core.Scope, r core.ListRow) core.Node { return m.addonCard(cx, found[r.Index()].ID) },
		Header:        top,
	}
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
