package main

import (
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/look"
	"github.com/nsgo-dev/packsmith/locales"
)

// carouselPacks picks the packs featured in the top carousel: the active pack first, then curated built-in packs.
func (m *model) carouselPacks() []pack {
	all := m.allPacks()
	if len(all) == 0 {
		return nil
	}
	var slides []pack
	seen := map[string]bool{}
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		if i := slices.IndexFunc(all, func(p pack) bool { return p.id == id }); i >= 0 {
			seen[id] = true
			slides = append(slides, all[i])
		}
	}
	add(m.state.Get().ActivePack)
	for _, id := range []string{"leveling", "full", "elvui-pack", "dungeon", "light"} {
		if len(slides) >= 5 {
			break
		}
		add(id)
	}
	for _, p := range all {
		if len(slides) >= 5 {
			break
		}
		add(p.id)
	}
	return slides
}

func (m *model) homePage(cx *core.Scope) core.Node {
	// Keep the carousel stable when addons install; only rebuild slide order when packs or active pack change.
	slideIDs := core.NewMemoFunc(cx, func() []string {
		slides := m.carouselPacks()
		ids := make([]string, len(slides))
		for i, p := range slides {
			ids[i] = p.id
		}
		return ids
	}, slices.Equal[[]string])
	index := core.NewSignal(cx, 0)
	reset := make(chan struct{}, 1)
	stop := make(chan struct{})
	cx.Cleanup(func() { close(stop) })
	go func() {
		ticker := time.NewTicker(8 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-reset:
				ticker.Reset(8 * time.Second)
			case <-ticker.C:
				cx.Post(func() {
					n := len(core.Untracked(cx, slideIDs.Get))
					if n > 1 {
						index.Set((index.GetUntracked() + 1) % n)
					}
				})
			}
		}
	}()
	jump := func(next int) {
		n := len(slideIDs.GetUntracked())
		if n == 0 {
			return
		}
		next = ((next % n) + n) % n
		index.Set(next)
		select {
		case reset <- struct{}{}:
		default:
		}
	}
	height := func() core.Points {
		if narrow(cx) {
			return 276
		}
		return 348
	}
	heroCarousel := core.Dynamic(func(cx *core.Scope) core.Node {
		ids := slideIDs.Get()
		if len(ids) == 0 {
			return core.View{}
		}
		cur := index.Get()
		if cur >= len(ids) {
			cur = 0
		}
		p, ok := m.pack(ids[cur])
		if !ok {
			return core.View{}
		}
		return core.View{
			TestID: "packs-carousel",
			Style:  ui.FillRest,
			Children: []core.Node{
				m.scene(p),
				m.carouselOverlay(p, cur, len(ids), jump),
			},
		}
	})
	return m.scenePage("page", height, heroCarousel, m.shelf(cx))
}

// carouselOverlay displays the active carousel pack's title and description on the left,
// a View Pack action on the right, and slide controls along the bottom.
func (m *model) carouselOverlay(p pack, current, total int, jump func(int)) core.Node {
	return themed(sceneTheme, func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		leftBody := []core.Node{
			core.Show{When: func() bool { return m.state.Get().ActivePack == p.id }, Then: func(cx *core.Scope) core.Node {
				return core.View{TestID: "current-" + p.id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Margin: core.Edges{Bottom: 4}}, Children: []core.Node{
					glyph(lucide.Check, 14, colors.Text), text(locales.InUse(cx), buttonText, colors.Text)}}
			}},
			heroTitle(cx, p.name),
		}
		if p.summary != "" {
			leftBody = append(leftBody, core.Text{Content: p.summary, MaxLines: 2, Style: typeLead.Merge(core.Style{Margin: core.Edges{Top: 6}}), StyleFunc: ui.Colored(colors.Muted)})
		}
		viewBtn := hero(ui.Button{
			TestID:   "open-pack",
			Text:     locales.OpenPack(cx),
			Icon:     lucide.ArrowRight,
			IconSize: 16,
			OnPress:  func() { m.show(p.id) },
			Style:    core.Style{FlexShrink: core.NoShrink, Padding: core.Symmetric(0, 20)},
		})
		navBtn := func(testID, label string, icon func() *core.SVG, onPress func()) core.Node {
			return ringed(cx, 0, core.View{
				TestID:  testID,
				Role:    core.RoleButton,
				Label:   label,
				OnPress: func(core.PressEvent) { onPress() },
				Style: core.Style{
					Width: core.Pt(30), Height: core.Pt(30), CornerRadius: 15,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					BorderWidth: 1, Cursor: core.CursorPointer, FlexShrink: core.NoShrink,
					BackdropFilters: []core.Filter{core.Blur(16)},
				},
				StyleFunc: func() core.Style {
					return core.Style{
						Background:  either(cx, core.RGBA(0xFFFFFF, .72), core.RGBA(0x1B1C20, .62)),
						BorderColor: colors.Line(),
						Hover:       &core.Style{Background: either(cx, core.RGBA(0xFFFFFF, .92), core.RGBA(0x2E2F34, .85))},
					}
				},
				Children: []core.Node{glyph(icon, 15, colors.Text)},
			})
		}
		var dots []core.Node
		for i := range total {
			idx := i
			active := idx == current
			w := core.Points(7)
			if active {
				w = 22
			}
			dots = append(dots, ringed(cx, 2, core.View{
				TestID:   "carousel-dot-" + strconv.Itoa(idx),
				Role:     core.RoleButton,
				Label:    strconv.Itoa(idx+1) + " / " + strconv.Itoa(total),
				Selected: func() bool { return active },
				OnPress:  func(core.PressEvent) { jump(idx) },
				Style:    core.Style{Height: core.Pt(18), Padding: core.Symmetric(0, 2), JustifyContent: core.JustifyCenter, Cursor: core.CursorPointer},
				Children: []core.Node{
					core.View{
						Style: core.Style{Width: core.Pt(w), Height: core.Pt(6), CornerRadius: 3},
						StyleFunc: func() core.Style {
							if active {
								return core.Style{Background: accentMark(cx)}
							}
							return core.Style{Background: colors.Text().Faded(.32)}
						},
					},
				},
			}))
		}
		controls := core.Show{When: func() bool { return total > 1 }, Then: func(*core.Scope) core.Node {
			return hstack(core.Style{Gap: 10, Margin: core.Edges{Top: 18}},
				navBtn("carousel-prev", locales.PreviousSlide(cx), lucide.ChevronLeft, func() { jump(current - 1) }),
				hstack(core.Style{Gap: 4}, dots...),
				navBtn("carousel-next", locales.NextSlide(cx), lucide.ChevronRight, func() { jump(current + 1) }),
			)
		}}
		return core.View{
			Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), JustifyContent: core.JustifyEnd},
			StyleFunc: func() core.Style {
				pad := core.Edges{Top: 28 + m.room(), Left: leftMargin(cx), Right: margin(cx), Bottom: 24}
				if narrow(cx) {
					pad.Top, pad.Bottom = 20+m.room(), 18
				}
				return core.Style{Padding: pad}
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignEnd, JustifyContent: core.JustifySpaceBetween, Gap: 20, RowGap: 14},
					Children: []core.Node{
						vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(260), MinWidth: core.Pt(0), MaxWidth: core.Pt(560)}, leftBody...),
						viewBtn,
					},
				},
				controls,
			},
		}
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

// shelf shows every pack as a book, in as many rows as they need.
func (m *model) shelf(cx *core.Scope) core.Node {
	gap := func() core.Points {
		if narrow(cx) {
			return 16
		}
		return 20
	}
	// The books take the whole width, so that every row ends where the page does.
	width := core.NewMemo(cx, func() core.Points {
		least, room := core.Points(160), paneWidth(cx)-2*margin(cx)
		if narrow(cx) {
			least = 138
		}
		n := max(1, core.Points(int((room+gap())/(least+gap()))))
		return core.Points(int((room - (n-1)*gap()) / n))
	})
	active := core.NewMemo(cx, func() string { return m.state.Get().ActivePack })
	return vstack(core.Style{FlexShrink: core.NoShrink},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(34)}, StyleFunc: func() core.Style {
			return core.Style{Margin: core.Edges{Top: 22, Left: leftMargin(cx), Right: margin(cx)}}
		}, Children: []core.Node{
			sectionTitle(locales.Packs(cx)), spacer(),
			big(ui.Button{TestID: "import-pack", Text: locales.ImportPack(cx), Icon: lucide.Import, Variant: ui.ButtonSecondary, OnPress: m.importSheet}),
			big(ui.Button{TestID: "new-pack", Text: locales.NewPack(cx), Icon: lucide.PackagePlus, Variant: ui.ButtonSecondary, Disabled: func() bool { return len(m.state.Get().Addons) == 0 }, OnPress: m.newPackSheet}),
		}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			w, active := width.Get(), active.Get()
			// The pack in use comes first, then the player's own.
			rank := func(p pack) int {
				switch {
				case p.id == active:
					return 0
				case p.mine:
					return 1
				}
				return 2
			}
			all := m.allPacks()
			slices.SortStableFunc(all, func(a, b pack) int { return rank(a) - rank(b) })
			var books []core.Node
			for _, p := range all {
				books = append(books, m.bookButton(cx, p, w))
			}
			return core.View{TestID: "shelf", Style: core.Style{Direction: core.Row, Wrap: core.Wrap}, StyleFunc: func() core.Style {
				return core.Style{Gap: gap(), Padding: core.Edges{Top: 14, Bottom: 36, Left: leftMargin(cx), Right: margin(cx)}}
			}, Children: books}
		}))
}

// bookButton is a cover that opens its pack.
func (m *model) bookButton(cx *core.Scope, p pack, width core.Points) core.Node {
	return ringed(cx, 2, core.View{TestID: "nav-" + p.id, Tooltip: hint(p.name, 12), Role: core.RoleButton, Label: p.name, OnPress: func(core.PressEvent) { m.show(p.id) },
		Style:    core.Style{FlexShrink: core.NoShrink, Cursor: core.CursorPointer, CornerRadii: coverCorners, Transition: core.Transition{Duration: 180 * time.Millisecond, Easing: core.EaseOut, Properties: core.TransitionTransform}, Hover: &core.Style{Transform: core.Transform{TranslateY: -4}}},
		Children: []core.Node{m.cover(cx, p, width)}})
}

// startPage asks for the game, with the packs that wait for it below.
func (m *model) startPage(cx *core.Scope) core.Node {
	height := func() core.Points {
		if narrow(cx) {
			return 310
		}
		return 370
	}
	return m.scenePage("page", height, themed(sceneTheme, func(cx *core.Scope) core.Node {
		return core.View{Style: ui.FillRest.Merge(center), StyleFunc: func() core.Style {
			return core.Style{Background: ownGround(cx), Padding: core.Edges{Top: m.room(), Left: sidebarWidth(cx)}}
		}, Children: []core.Node{
			core.Image{Source: core.ImageSource{Data: look.Logo}, ElementsHidden: true, Style: core.Style{Width: core.Pt(128), Height: core.Pt(128)}},
			core.Text{TestID: "missing", Content: locales.GameMissing(cx), Style: core.Style{FontSize: 28, LineHeight: 38, FontWeight: ui.Bold, Margin: core.Edges{Top: 14, Bottom: 20}}, StyleFunc: ui.Colored(ui.ColorsOf(cx).Text)},
			hero(ui.Button{TestID: "choose", Text: locales.ChooseFolder(cx), Icon: lucide.FolderOpen, OnPress: m.choose}),
		}}
	}), m.shelf(cx))
}
