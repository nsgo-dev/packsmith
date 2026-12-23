package main

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/look"
	"github.com/houko/packsmith/locales"
)

const (
	navHeight = 52
	narrowAt  = 1000 // Below this width the pages take their narrow form.
)

// slim holds whether the window is narrow, so that what is built by it is built again only when that changes and not at every width.
var slim = core.NewKey[func() bool]("slim", nil)

func narrow(cx *core.Scope) bool {
	if is := slim.Use(cx); is != nil {
		return is()
	}
	return cx.Env().Window().Width < narrowAt
}

// margin is what a page keeps clear at its sides.
func margin(cx *core.Scope) core.Points {
	if narrow(cx) {
		return 24
	}
	return 32
}

// view is the main window: the page, an addon's page over it, and the navigation over both.
func (m *model) view(cx *core.Scope) core.Node {
	m.toaster, m.field = ui.NewToaster(cx), &core.Ref{}
	slim.Provide(cx, core.NewMemo(cx, func() bool { return cx.Env().Window().Width < narrowAt }).Get)
	// Dialogs and menus hear Escape first.
	cx.OnBackPress(func() bool {
		if m.query.GetUntracked() != "" && m.field.HoldsFocus() {
			m.query.Set("")
			return true
		}
		if !core.Untracked(cx, m.canGoBack) {
			return false
		}
		m.back()
		return true
	})
	if desktop.IsAvailable(cx) {
		desktop.SetTitleBar(cx, desktop.TitleBarHidden, navHeight)
	}
	// The game opens and quits while another app is in front.
	core.Watch(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive }, func(active bool) {
		if active {
			m.look()
			m.refresh()
		}
	})
	return core.View{Style: ui.FillRest, OnFileDrop: m.drop, Children: []core.Node{themed(m.theme, func(cx *core.Scope) core.Node {
		return core.View{TestID: "shell", Style: ui.FillRest, StyleFunc: func() core.Style { return core.Style{Color: ui.ColorsOf(cx).Text()} }, Children: []core.Node{
			// It comes first for the keyboard and for screen readers.
			m.navigation(),
			// The page stays as it was under an addon's.
			core.View{Style: ui.FillRest, Disabled: func() bool { return m.addon.Get() != "" }, StyleFunc: func() core.Style {
				if m.addon.Get() != "" {
					return core.Style{Visibility: core.VisibilityHidden}
				}
				return core.Style{}
			}, Children: []core.Node{core.Dynamic(m.content)}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				id := m.addon.Get()
				if id == "" {
					return core.View{}
				}
				return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}, Children: []core.Node{m.addonPage(cx, id)}}
			}),
			m.notice(cx),
			m.sheetDialog(cx),
			m.questionDialog(cx),
			ui.Toasts{Toaster: m.toaster, Placement: ui.ToastBottomEnd, CloseLabel: locales.Dismiss(cx), Polite: true, StyleFunc: popped(cx)},
		}}
	})}}
}

// theme colors everything but a scene: by the addon shown, the pack shown or the pack in use.
func (m *model) theme() *core.Theme {
	if id := m.addon.Get(); id != "" {
		return themeOf(m.toneOfID(id).World())
	}
	if id := m.page.Get(); m.isPack(id) {
		return themeOf(m.worldOf(id))
	}
	if m.game.Get() == nil {
		return themeOf(look.Worlds[""])
	}
	return themeOf(m.worldOf(m.state.Get().ActivePack))
}

func (m *model) isPack(page string) bool { return page != "" && page[0] != '/' }

// ground is the page's color with a glow at the top.
func ground(cx *core.Scope, children ...core.Node) core.Node {
	return core.View{Style: ui.FillRest, StyleFunc: func() core.Style {
		glow, bg := role(cx, "glow"), ui.ColorsOf(cx).Background()
		return core.Style{Background: bg, Gradients: []core.Gradient{{Kind: core.GradientRadial, Center: core.ObjectPosition{X: core.PositionAxis{Offset: core.Pct(12)}, Y: core.PositionAxis{Offset: core.Pt(-60)}},
			Stops: []core.ColorStop{stop(glow, core.Pct(0)), stop(glow.Faded(0), core.Pct(58))}}}}
	}, Children: children}
}

func (m *model) content(cx *core.Scope) core.Node {
	m.passed.Set(false)
	page := m.page.Get()
	if m.game.Get() == nil && page != pageSettings && page != pageBrowse && !m.isPack(page) {
		return ground(cx, m.startPage(cx))
	}
	switch page {
	case pageBrowse:
		return ground(cx, m.libraryPage(cx))
	case pageInstalled:
		return ground(cx, m.installedPage(cx))
	case pageCheckup, pageBackups, pageHistory, pageSettings:
		return ground(cx, m.managePage(cx, page))
	case pageHome:
		return ground(cx, m.homePage(cx))
	}
	return ground(cx, m.packPage(cx, page))
}

// scenePage is a page that opens with a scene, which scrolls away under the navigation.
func (m *model) scenePage(id string, passed *core.Signal[bool], height func() core.Points, scene core.Node, body ...core.Node) core.Node {
	tall := func() core.Points { return height() + m.room() }
	past := func(e core.ScrollEvent) { passed.Set(e.Offset.Y > core.Untracked(m.cx, tall)-navHeight) }
	return core.Scroll{TestID: id, Style: ui.FillRest, OnScroll: past, Children: append([]core.Node{
		core.View{Style: core.Style{FlexShrink: core.NoShrink, Overflow: core.Hidden}, StyleFunc: func() core.Style { return core.Style{Height: core.Pt(tall())} }, Children: []core.Node{scene}},
	}, body...)}
}

// past reports whether what the window shows has scrolled past its scene.
func (m *model) past() bool {
	if m.addon.Get() != "" {
		return m.addonPassed.Get()
	}
	return m.passed.Get()
}

// onScene is the ink the navigation is written in while a scene lies under it.
func (m *model) onScene() (ink, bool) {
	if m.past() {
		return ink{}, false
	}
	if id := m.addon.Get(); id != "" {
		return m.addonInk(id), true
	}
	switch page := m.page.Get(); {
	case m.isPack(page):
		return m.inkOf(page), true
	case m.game.Get() == nil && page != pageSettings && page != pageBrowse:
		return m.inkOf(""), true
	case page == pageHome:
		return m.inkOf(m.state.Get().ActivePack), true
	}
	return ink{}, false
}

// navigation is the bar over every page. Its empty part drags the window.
func (m *model) navigation() core.Node {
	return themed(func() *core.Theme {
		if k, ok := m.onScene(); ok {
			return k.theme()
		}
		return m.theme()
	}, func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		item := func(id string, label func(*core.Scope) string, count func() int, badge core.Color, pages ...string) core.Node {
			selected := func() bool {
				page := m.page.Get()
				for _, p := range pages {
					if p == page {
						return true
					}
				}
				return id == "home" && m.isPack(page)
			}
			children := []core.Node{core.Text{ContentFunc: func() string { return label(cx) }, Style: navText, StyleFunc: func() core.Style {
				if selected() {
					return core.Style{Color: colors.Text()}
				}
				return core.Style{Color: colors.Muted()}
			}}}
			if count != nil {
				children = append(children, core.Show{When: func() bool { return count() > 0 }, Then: func(*core.Scope) core.Node { return pill(id+"-count", count, badge) }})
			}
			return ringed(cx, -2, core.View{TestID: "nav-" + id, Role: core.RoleButton, OnPress: func(core.PressEvent) { m.query.Set(""); m.show(pages[0]) },
				Selected: selected,
				Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, Height: core.Pt(40), CornerRadius: 11, BorderCurve: core.BorderCurveContinuous, Cursor: core.CursorPointer},
				StyleFunc: func() core.Style {
					s := core.Style{Padding: core.Symmetric(0, 20), Hover: &core.Style{Background: colors.Hover()}}
					if narrow(cx) {
						s.Padding = core.Symmetric(0, 13)
					}
					if selected() {
						s.Background, s.Hover = colors.Pressed(), nil
					}
					return s
				}, Children: children})
		}
		return core.View{TestID: "navigation", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn}, Style: core.Style{Position: core.Absolute, ZIndex: 1, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Height: core.Pt(navHeight), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
			StyleFunc: func() core.Style {
				bar := desktop.TitleBar(cx)
				s := core.Style{Padding: core.Edges{Left: max(20, bar.Left+14), Right: margin(cx) + bar.Right}}
				if m.past() {
					s.Background, s.BackdropFilters = colors.Background().Faded(.92), []core.Filter{core.Blur(20)}
				}
				return s
			}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, Gap: 4, FlexShrink: core.NoShrink}, Children: []core.Node{
					item("home", locales.Home, nil, 0, pageHome),
					item("browse", locales.Library, nil, 0, pageBrowse),
					item("installed", locales.InstalledAddons, func() int { return len(m.updates()) }, ember, pageInstalled),
					item("manage", locales.Manage, func() int { return len(m.findings()) }, badgeRed, pageCheckup, pageBackups, pageHistory, pageSettings),
				}},
				core.View{Style: core.Style{FlexGrow: 1}},
				m.searchField(cx),
				core.Show{When: m.checking.Get, Then: func(*core.Scope) core.Node {
					return core.View{Style: center.Merge(core.Style{Width: core.Pt(32), Height: core.Pt(32)}), Children: []core.Node{ui.Spinner{Size: 16, Label: locales.Loading(cx)}}}
				}, Else: func(cx *core.Scope) core.Node {
					return ui.IconButton{TestID: "check", Icon: lucide.RefreshCw, Label: locales.CheckUpdates(cx), Size: 32, IconSize: 16, Disabled: m.busy, OnPress: m.checkNow,
						Tooltip: func() string {
							if at := m.checked.Get(); !at.IsZero() {
								return locales.CheckedAt(cx, at.Local())
							}
							return locales.CheckUpdates(cx)
						}}
				}},
				// The home page has it on its scene while a pack is in use.
				core.Show{When: func() bool {
					return m.game.Get() != nil && (m.page.Get() != pageHome || m.addon.Get() != "" || m.featured().id != m.state.Get().ActivePack)
				}, Then: m.playButton},
			}}
	})
}

var navText = core.Style{FontSize: 15, LineHeight: 20, FontWeight: ui.Semibold}

// badgeRed counts problems.
var badgeRed = core.RGB(0xFF8272)

// pill is a count on a badge.
func pill(id string, count func() int, ground core.Color) core.Node {
	ink := emberInk
	if ground == badgeRed {
		ink = core.RGB(0x330A05)
	}
	return core.View{Style: center.Merge(core.Style{Height: core.Pt(18), MinWidth: core.Pt(18), CornerRadius: 9, Padding: core.Symmetric(0, 5), Background: ground, FlexShrink: core.NoShrink}), Children: []core.Node{
		core.Text{TestID: id, ContentFunc: func() string { return strconv.Itoa(count()) }, Style: typeBadge.Merge(core.Style{Color: ink})}}}
}

// searchField searches the library from every page.
func (m *model) searchField(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{Height: core.Pt(32), JustifyContent: core.JustifyCenter}, StyleFunc: func() core.Style {
		if narrow(cx) {
			return core.Style{Width: core.Pt(176)}
		}
		return core.Style{Width: core.Pt(264)}
	}, Children: []core.Node{
		entry(cx, ui.Input{Ref: m.field, TestID: "search", Value: m.query.Get, OnChange: m.search, PlaceholderFunc: func() string {
			if narrow(cx) {
				return locales.Search(cx)
			}
			return locales.SearchLibrary(cx, strconv.Itoa(len(m.catalog.Addons)))
		}, Label: locales.Search(cx),
			Style: core.Style{Height: core.Pt(32), CornerRadius: 9, BorderWidth: 0, Padding: core.Edges{Left: 32, Right: 30}}}),
		core.View{Style: at(10, 8, 16, 16).Merge(core.Style{PointerEvents: core.PointerEventsNone}), Children: []core.Node{glyph(lucide.Search, 15, colors.Faint)}},
		core.Show{When: func() bool { return m.query.Get() != "" }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Position: core.Absolute, Right: core.Pt(3), Top: core.Pt(3)}, Children: []core.Node{ui.IconButton{TestID: "clear-search", Icon: lucide.X, Label: locales.ClearSearch(cx), Size: 26, IconSize: 14, OnPress: func() { m.query.Set("") }}}}
		}},
	}}
}

// search looks for query in the whole library, wherever the user is.
func (m *model) search(query string) {
	if query != "" && m.query.GetUntracked() == "" {
		m.category.Set("")
	}
	m.query.Set(query)
	if query != "" && (m.page.GetUntracked() != pageBrowse || m.addon.GetUntracked() != "") {
		m.show(pageBrowse)
	}
}

// playButton opens Battle.net, or says that the game runs.
func (m *model) playButton(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		switch {
		case m.running.Get():
			return core.View{TestID: "running", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, Height: core.Pt(32)}, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4}, StyleFunc: ui.Filled(colors.Up)}, text(locales.GameRunning(cx), buttonText, colors.Muted)}}
		case narrow(cx):
			return ui.IconButton{TestID: "battlenet", Icon: lucide.Play, Label: locales.OpenBattleNet(cx), Size: 32, IconSize: 16, OnPress: m.openBattleNet}
		}
		return big(ui.Button{TestID: "battlenet", Text: locales.OpenBattleNet(cx), Icon: lucide.Play, IconSize: 14, Variant: ui.ButtonSecondary, OnPress: m.openBattleNet, Style: core.Style{Height: core.Pt(32)}})
	})
}
