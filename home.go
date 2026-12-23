package main

import (
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/look"
	"github.com/houko/packsmith/locales"
)

// featured is the pack the home page opens with: the one in use, or the first on offer.
func (m *model) featured() pack {
	all := m.allPacks()
	if i := slices.IndexFunc(all, func(p pack) bool { return p.id == m.state.Get().ActivePack }); i >= 0 {
		return all[i]
	}
	return all[0]
}

func (m *model) homePage(cx *core.Scope) core.Node {
	// Installing an addon must not draw the page anew, only another pack.
	shown := core.NewMemo(cx, func() string { return m.featured().id })
	height := func() core.Points {
		if narrow(cx) {
			return 296
		}
		return 376
	}
	return m.scenePage("page", m.passed, height, core.Dynamic(func(cx *core.Scope) core.Node {
		p, ok := m.pack(shown.Get())
		if !ok {
			return core.View{}
		}
		return core.View{Style: ui.FillRest, Children: []core.Node{m.scene(p), m.homeCopy(p), m.updatesPanel(p)}}
	}), m.shelf(cx), m.categoryTiles(cx))
}

// homeCopy is what the scene says of the pack.
func (m *model) homeCopy(p pack) core.Node {
	k := m.inkOf(p.id)
	return themed(k.theme, func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		body := []core.Node{
			core.Show{When: func() bool { return m.state.Get().ActivePack == p.id }, Then: func(cx *core.Scope) core.Node {
				return core.View{TestID: "current-" + p.id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Margin: core.Edges{Bottom: 4}}, Children: []core.Node{
					glyph(lucide.Check, 14, colors.Up), text(locales.InUse(cx), buttonText, colors.Up)}}
			}},
			heroTitle(cx, p.name),
		}
		if p.summary != "" {
			body = append(body, core.Text{Content: p.summary, MaxLines: 1, Style: typeLead.Merge(core.Style{Margin: core.Edges{Top: 6}}), StyleFunc: ui.Colored(colors.Muted)})
		}
		body = append(body, hstack(core.Style{Gap: 8, Margin: core.Edges{Top: 20}},
			core.Show{When: func() bool { return m.state.Get().ActivePack == p.id }, Then: func(cx *core.Scope) core.Node {
				return core.Show{When: m.running.Get, Then: m.playButton, Else: func(cx *core.Scope) core.Node {
					return hero(ui.Button{TestID: "battlenet", Text: locales.OpenBattleNet(cx), Icon: lucide.Play, OnPress: m.openBattleNet})
				}}
			}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				b := ui.Button{TestID: "open-pack", Text: locales.OpenPack(cx), OnPress: func() { m.show(p.id) }}
				if m.state.Get().ActivePack == p.id {
					b.Variant = ui.ButtonSecondary
				}
				return hero(b)
			})))
		return core.View{Style: core.Style{Position: core.Absolute}, StyleFunc: func() core.Style {
			s := core.Style{Left: core.Pt(margin(cx)), Bottom: core.Pt(36), MaxWidth: core.Pt(520)}
			if narrow(cx) {
				s.Bottom, s.MaxWidth = core.Pt(22), core.Pt(470)
			}
			return s
		}, Children: body}
	})
}

func heroTitle(cx *core.Scope, title string) core.Node {
	n := utf8.RuneCountInString(title)
	long := n > 12 || n > 6 && len(title) > 2*n
	colors := ui.ColorsOf(cx)
	return core.View{Tooltip: hint(title, 9), Children: []core.Node{core.Text{TestID: "page-title", Content: title, MaxLines: 1, Role: core.RoleHeader, StyleFunc: func() core.Style {
		if long || narrow(cx) {
			return typeHeroLow.Merge(core.Style{Color: colors.Text()})
		}
		return typeHero.Merge(core.Style{Color: colors.Text(), Margin: core.Edges{Left: -3}})
	}}}}
}

// updatesPanel lists the updates over the scene, or what the pack holds when there are none.
func (m *model) updatesPanel(p pack) core.Node {
	const most = 3
	ground := m.inkOf(p.id).panel
	return core.Show{When: func() bool { return len(m.state.Get().Addons) > 0 }, Then: func(*core.Scope) core.Node {
		return themed(func() *core.Theme { return panelTheme(ground) }, func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			ids := core.NewMemoFunc(cx, func() []string {
				list := m.updates()
				if len(list) == 0 {
					for _, id := range p.members {
						if _, ok := m.state.Get().Addons[id]; ok {
							list = append(list, id)
						}
					}
				}
				return list
			}, slices.Equal[[]string])
			return core.View{Style: core.Style{Position: core.Absolute, CornerRadius: 14, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1, BorderColor: core.RGBA(0xFFDCC8, .1), Padding: core.Edges{Top: 14, Left: 8, Right: 8, Bottom: 8}, Background: ground, BackdropFilters: []core.Filter{core.Blur(24)}, Shadows: []core.BoxShadow{ui.Shadow(0, 16, 40, 0, ui.Black(.35))}},
				StyleFunc: func() core.Style {
					s := core.Style{Right: core.Pt(margin(cx)), Bottom: core.Pt(36), Width: core.Pt(324), Color: colors.Text()}
					if narrow(cx) {
						s.Bottom, s.Width = core.Pt(22), core.Pt(304)
					}
					return s
				}, Children: []core.Node{
					hstack(core.Style{Gap: 8, Padding: core.Edges{Left: 8, Right: 6}, Margin: core.Edges{Bottom: 8}, MinHeight: core.Pt(28)},
						core.Show{When: func() bool { return len(m.updates()) > 0 }, Then: func(cx *core.Scope) core.Node {
							return core.Group{
								ringed(cx, 2, core.View{TestID: "show-updates", Role: core.RoleButton, Style: grow.Merge(core.Style{Cursor: core.CursorPointer}), OnPress: func(core.PressEvent) { m.filter.Set(filterUpdates); m.show(pageInstalled) }, Children: []core.Node{
									core.Text{ContentFunc: func() string { return locales.Updates(cx, len(m.updates())) }, MaxLines: 1, Style: typeLead.Merge(core.Style{FontWeight: ui.Semibold})}}}),
								little(ui.Button{TestID: "update-all", Text: locales.UpdateAll(cx), Disabled: m.busy, OnPress: func() { m.updateAddons(m.updates()) }}),
							}
						}, Else: func(cx *core.Scope) core.Node {
							return core.Group{
								core.Text{Content: locales.AllCurrent(cx), MaxLines: 1, Style: grow.Merge(typeLead).Merge(core.Style{FontWeight: ui.Semibold})},
								core.Text{TestID: "checked", ContentFunc: func() string {
									if at := m.checked.Get(); !at.IsZero() {
										return at.Local().Format("15:04")
									}
									return ""
								}, Style: typeText.Merge(core.Style{FontVariant: core.FontTabularNums}), StyleFunc: ui.Colored(colors.Faint)},
							}
						}}),
					core.Dynamic(func(cx *core.Scope) core.Node {
						var rows []core.Node
						for _, id := range ids.Get()[:min(most, len(ids.Get()))] {
							a := m.about(id)
							rows = append(rows, ringed(cx, -2, core.View{Role: core.RoleButton, Label: a.Name, OnPress: func(core.PressEvent) { m.showAddon(id) },
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Height: core.Pt(52), Padding: core.Edges{Left: 8, Right: 6}, CornerRadius: 9, Cursor: core.CursorPointer}, StyleFunc: func() core.Style { return core.Style{Hover: &core.Style{Background: colors.Hover()}} }, Children: []core.Node{
									m.plinth(plinth{addon: a, height: 40, scene: true, style: core.Style{Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 10}}),
									vstack(grow, text(a.Name, typeName.Merge(core.Style{FontSize: 14}), colors.Text), m.line(cx, id, func(cx *core.Scope) core.Node { return m.versionLine(cx, id) })),
									core.Show{When: func() bool { return m.next(id) != actionInstalled }, Then: func(cx *core.Scope) core.Node { return m.action(cx, id) }},
								}}))
						}
						return vstack(core.Style{}, rows...)
					}),
				}}
		})
	}}
}

// shelf shows every pack as a book. It scrolls sideways once the books do not fit.
func (m *model) shelf(cx *core.Scope) core.Node {
	const gap, narrowGap = 20, 16
	width := core.NewMemo(cx, func() core.Points {
		if narrow(cx) {
			return 138
		}
		return min(200, max(160, (cx.Env().Window().Width-2*margin(cx)-5*gap)/6))
	})
	active := core.NewMemo(cx, func() string { return m.state.Get().ActivePack })
	return vstack(core.Style{FlexShrink: core.NoShrink},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(34)}, StyleFunc: func() core.Style {
			return core.Style{Margin: core.Edges{Top: 22, Left: margin(cx), Right: margin(cx)}}
		}, Children: []core.Node{
			sectionTitle(locales.Packs(cx)), spacer(),
			big(ui.Button{TestID: "import-pack", Text: locales.ImportPack(cx), Icon: lucide.Import, Variant: ui.ButtonSecondary, OnPress: m.importSheet}),
			big(ui.Button{TestID: "new-pack", Text: locales.NewPack(cx), Icon: lucide.PackagePlus, Variant: ui.ButtonSecondary, Disabled: func() bool { return len(m.state.Get().Addons) == 0 }, OnPress: m.newPackSheet}),
		}},
		// The shadows need the room around the books.
		core.Scroll{TestID: "shelf", Horizontal: true, HideIndicator: true, NoShrink: true, Style: core.Style{Margin: core.Edges{Bottom: -20}}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			w, active := width.Get(), active.Get()
			all := m.allPacks()
			slices.SortStableFunc(all, func(a, b pack) int {
				switch {
				case a.id == active:
					return -1
				case b.id == active:
					return 1
				}
				return 0
			})
			var books []core.Node
			for _, p := range all {
				books = append(books, m.bookButton(cx, p, w))
			}
			return core.View{Style: core.Style{Direction: core.Row}, StyleFunc: func() core.Style {
				s := core.Style{Gap: gap, Padding: core.Edges{Top: 14, Bottom: 56, Left: margin(cx), Right: margin(cx)}}
				if narrow(cx) {
					s.Gap = narrowGap
				}
				return s
			}, Children: books}
		})}})
}

// bookButton is a cover that opens its pack.
func (m *model) bookButton(cx *core.Scope, p pack, width core.Points) core.Node {
	return ringed(cx, 2, core.View{TestID: "nav-" + p.id, Tooltip: hint(p.name, 12), Role: core.RoleButton, Label: p.name, OnPress: func(core.PressEvent) { m.show(p.id) },
		Style:    core.Style{FlexShrink: core.NoShrink, Cursor: core.CursorPointer, CornerRadii: coverCorners, Transition: core.Transition{Duration: 180 * time.Millisecond, Easing: core.EaseOut, Properties: core.TransitionTransform}, Hover: &core.Style{Transform: core.Transform{TranslateY: -4}}},
		Children: []core.Node{m.cover(cx, p, width)}})
}

// categoryTiles lead into the library.
func (m *model) categoryTiles(cx *core.Scope) core.Node {
	counts := map[string]int{}
	for _, a := range m.catalog.Addons {
		counts[a.Category]++
	}
	var tiles []core.Node
	for _, c := range m.catalog.Categories {
		colors, hue, title := ui.ColorsOf(cx), categoryHue(c.ID), c.Name.In(language(cx))
		tiles = append(tiles, ringed(cx, 2, core.View{TestID: "tile-" + c.ID, Role: core.RoleButton, Label: title, OnPress: func(core.PressEvent) { m.category.Set(c.ID); m.show(pageBrowse) },
			Style: core.Style{Height: core.Pt(60), CornerRadius: 10, BorderCurve: core.BorderCurveContinuous, Overflow: core.Hidden, Padding: core.Symmetric(9, 11), Cursor: core.CursorPointer},
			StyleFunc: func() core.Style {
				bg := look.CategoryTile(hue, cx.Dark())
				return core.Style{Background: bg, Hover: &core.Style{Background: colors.Hover().Over(bg)}}
			}, Children: []core.Node{
				core.Icon{SVG: categoryIcon(c.ID)(), Style: core.Style{Position: core.Absolute, Right: core.Pt(-4), Bottom: core.Pt(-9), Width: core.Pt(42), Height: core.Pt(42)}, StyleFunc: func() core.Style { return core.Style{Color: look.CategorySign(hue, cx.Dark()).Faded(.62)} }},
				text(title, buttonText, colors.Text), text(strconv.Itoa(counts[c.ID]), typeMeta, colors.Muted),
			}}))
	}
	return core.View{Style: core.Style{Gap: 14, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
		return core.Style{Padding: core.Edges{Left: margin(cx), Right: margin(cx), Bottom: 32}}
	}, Children: []core.Node{
		sectionTitle(locales.Categories(cx)),
		grid(func() core.GridTracks {
			if narrow(cx) {
				return columns(4)
			}
			return columns(8)
		}, 8, tiles...),
	}}
}

// startPage asks for the game, with the packs that wait for it below.
func (m *model) startPage(cx *core.Scope) core.Node {
	height := func() core.Points {
		if narrow(cx) {
			return 330
		}
		return 392
	}
	return m.scenePage("page", m.passed, height, themed(m.inkOf("").theme, func(cx *core.Scope) core.Node {
		piece := func(top, bottom uint32) core.Node {
			return core.View{Style: core.Style{Width: core.Pt(51), Height: core.Pt(51), CornerRadius: 13, BorderCurve: core.BorderCurveContinuous, Gradients: []core.Gradient{{Kind: core.GradientLinear, Angle: 180, Stops: []core.ColorStop{stop(core.RGB(top), core.Pct(0)), stop(core.RGB(bottom), core.Pct(100))}}}}}
		}
		return core.View{Style: ui.FillRest.Merge(center).Merge(core.Style{Gradients: []core.Gradient{radial(50, 34, core.RGB(0x2C3A52), core.RGB(0x0D1118))}}), StyleFunc: func() core.Style { return core.Style{Padding: core.Edges{Top: navHeight + m.room()}} }, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 9, Width: core.Pt(112)}, Children: []core.Node{piece(0xFFC27A, 0xE8872B), piece(0x41506A, 0x41506A), piece(0x41506A, 0x41506A), piece(0x63E2C1, 0x27A585)}},
			core.Text{TestID: "missing", Content: locales.GameMissing(cx), Style: core.Style{FontSize: 28, LineHeight: 38, FontWeight: ui.Bold, Margin: core.Edges{Top: 26, Bottom: 20}}, StyleFunc: ui.Colored(ui.ColorsOf(cx).Text)},
			themed(func() *core.Theme { return themeOf(look.Worlds[""]) }, func(cx *core.Scope) core.Node {
				return hero(ui.Button{TestID: "choose", Text: locales.ChooseFolder(cx), Icon: lucide.FolderOpen, OnPress: m.choose})
			}),
		}}
	}), m.shelf(cx))
}
