package main

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/look"
	"github.com/nsgo-dev/packsmith/locales"
)

const (
	titleBarHeight core.Points = 44
	sidebarWide    core.Points = 216
	sidebarNarrow  core.Points = 184
	narrowWindow   core.Points = 960
	narrowAt       core.Points = 820 // Below this content width the pages take their narrow form.
)

// pane holds the content pane's width, and slim whether it is narrow.
var (
	pane = core.NewKey[func() core.Points]("pane", nil)
	slim = core.NewKey[func() bool]("slim", nil)
)

func sidebarWidthFor(windowWidth core.Points) core.Points {
	if windowWidth < narrowWindow {
		return sidebarNarrow
	}
	return sidebarWide
}

func paneWidth(cx *core.Scope) core.Points {
	if w := pane.Use(cx); w != nil {
		return w()
	}
	w := cx.Env().Window().Width
	return max(w-sidebarWidthFor(w), 320)
}

func narrow(cx *core.Scope) bool {
	if is := slim.Use(cx); is != nil {
		return is()
	}
	return paneWidth(cx) < narrowAt
}

// margin is what a page keeps clear at its sides.
func margin(cx *core.Scope) core.Points {
	if narrow(cx) {
		return 24
	}
	return 32
}

// accentMark is the ember accent adjusted for readability on light surfaces.
func accentMark(cx *core.Scope) core.Color {
	return either(cx, core.RGB(0xD97706), ember)
}

// view is the main window: a custom sidebar beside a full-bleed content stage, an addon's page over it, and dialogs.
func (m *model) view(cx *core.Scope) core.Node {
	m.toaster, m.field = ui.NewToaster(cx), &core.Ref{}
	width := core.NewMemo(cx, func() core.Points {
		w := cx.Env().Window().Width
		return max(w-sidebarWidthFor(w), 320)
	})
	pane.Provide(cx, width.Get)
	slim.Provide(cx, core.NewMemo(cx, func() bool { return width.Get() < narrowAt }).Get)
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
		desktop.SetTitleBar(cx, desktop.TitleBarHidden, titleBarHeight)
	}
	// The game opens and quits while another app is in front.
	core.Watch(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive }, func(active bool) {
		if active {
			m.reread()
			m.refresh()
		}
	})
	return core.View{TestID: "shell", Style: ui.FillRest, OnFileDrop: m.drop, Children: []core.Node{themed(calm, func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		return core.View{Style: ui.FillRest, StyleFunc: func() core.Style {
			return core.Style{Background: colors.Background(), Color: colors.Text()}
		}, Children: []core.Node{
			core.View{Style: ui.FillRest.Merge(core.Style{Direction: core.Row}), Children: []core.Node{
				m.sidebar(cx),
				m.stage(cx),
			}},
			m.sheetDialog(cx),
			m.questionDialog(cx),
			ui.Toasts{Toaster: m.toaster, Placement: ui.ToastBottomEnd, CloseLabel: locales.Dismiss(cx), Polite: true, StyleFunc: popped(cx)},
		}}
	})}}
}

// sidebar is the fixed launcher navigation column on the left.
func (m *model) sidebar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	navItem := func(id, testID string, label func(*core.Scope) string, icon func() *core.SVG, selected func() bool, onPress func(), badge core.Node) core.Node {
		iconColor := func() core.Color {
			if selected() {
				return accentMark(cx)
			}
			return colors.Muted()
		}
		cells := []core.Node{
			glyph(icon, 17, iconColor),
			core.Text{
				ContentFunc: func() string { return label(cx) },
				MaxLines:    1,
				Style:       core.Style{FontSize: 13.5, LineHeight: 20, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
				StyleFunc: func() core.Style {
					if selected() {
						return core.Style{Color: colors.Text(), FontWeight: ui.Semibold}
					}
					return core.Style{Color: colors.Muted(), FontWeight: ui.Medium}
				},
			},
		}
		if badge != nil {
			cells = append(cells, badge)
		}
		return ringed(cx, -2, core.View{
			TestID:    testID,
			Role:      core.RoleButton,
			LabelFunc: func() string { return label(cx) },
			Selected:  selected,
			OnPress:   func(core.PressEvent) { onPress() },
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
				Height: core.Pt(38), Padding: core.Symmetric(0, 12),
				CornerRadius: 10, BorderCurve: core.BorderCurveContinuous,
				Cursor: core.CursorPointer, FlexShrink: core.NoShrink,
			},
			StyleFunc: func() core.Style {
				if selected() {
					return core.Style{Background: colors.Pressed()}
				}
				return core.Style{Hover: &core.Style{Background: colors.Hover()}}
			},
			Children: append([]core.Node{
				core.Show{When: selected, Then: func(*core.Scope) core.Node {
					return core.View{
						Style:     core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(10), Bottom: core.Pt(10), Width: core.Pt(3), CornerRadius: 2, PointerEvents: core.PointerEventsNone},
						StyleFunc: ui.Filled(func() core.Color { return accentMark(cx) }),
					}
				}},
			}, cells...),
		})
	}
	goTo := func(page string) func() {
		return func() {
			m.query.Set("")
			m.show(page)
		}
	}
	brand := core.View{
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Style:   core.Style{FlexShrink: core.NoShrink},
		StyleFunc: func() core.Style {
			top := core.Points(16)
			if bar := desktop.TitleBar(cx); bar.Left > 0 || bar.Top > 0 {
				top = max(titleBarHeight, bar.Top) + 2
			}
			return core.Style{Padding: core.Edges{Top: top, Left: 16, Right: 14, Bottom: 14}}
		},
		Children: []core.Node{
			hstack(core.Style{Gap: 10},
				core.Image{Source: core.ImageSource{Data: look.Logo}, ElementsHidden: true, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), FlexShrink: core.NoShrink}},
				core.Text{Content: "Packsmith", MaxLines: 1, Style: core.Style{FontSize: 15, LineHeight: 20, FontWeight: ui.Bold, LetterSpacingEm: -0.01}, StyleFunc: ui.Colored(colors.Text)},
			),
		},
	}
	primary := core.Scroll{
		TestID:        "sidebar",
		HideIndicator: true,
		Style:         ui.FillRest,
		Children: []core.Node{
			core.View{
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
				Style:   core.Style{Padding: core.Edges{Top: 10, Left: 10, Right: 10, Bottom: 12}, Gap: 3},
				Children: []core.Node{
					navItem(pageWelcome, "nav-welcome", locales.Welcome, lucide.House,
						func() bool { return m.page.Get() == pageWelcome }, goTo(pageWelcome), nil),
					navItem(pagePacks, "nav-packs", locales.Packs, lucide.Package,
						func() bool { page := m.page.Get(); return page == pagePacks || m.isPack(page) }, goTo(pagePacks), nil),
					navItem(pageBrowse, "nav-browse", locales.Library, lucide.LayoutGrid,
						func() bool { return m.page.Get() == pageBrowse }, goTo(pageBrowse), nil),
					navItem(pageInstalled, "nav-installed", locales.InstalledAddons, lucide.Layers,
						func() bool { return m.page.Get() == pageInstalled }, goTo(pageInstalled),
						core.Show{When: func() bool { return len(m.updates()) > 0 }, Then: func(*core.Scope) core.Node {
							return pill("installed-count", func() int { return len(m.updates()) }, false)
						}}),
				},
			},
		},
	}
	footer := core.View{
		TestID: "sidebar-footer",
		Style:  core.Style{FlexShrink: core.NoShrink, Padding: core.Edges{Top: 10, Bottom: 12, Left: 10, Right: 10}, Borders: core.Edges{Top: 1}},
		StyleFunc: func() core.Style {
			return core.Style{BorderColors: core.EdgeColors{Top: colors.Line()}}
		},
		Children: []core.Node{
			navItem(pageSettings, "nav-manage", locales.Settings, lucide.Settings,
				func() bool { return m.isManage(m.page.Get()) },
				func() {
					m.query.Set("")
					if !m.isManage(m.page.GetUntracked()) {
						m.show(pageSettings)
					} else {
						m.addon.Set("")
					}
				},
				core.Show{When: func() bool { return len(m.findings()) > 0 }, Then: func(*core.Scope) core.Node {
					return pill("manage-count", func() int { return len(m.findings()) }, true)
				}}),
		},
	}
	return core.View{
		TestID: "sidebar-panel",
		Style:  core.Style{FlexShrink: core.NoShrink, Borders: core.Edges{Right: 1}},
		StyleFunc: func() core.Style {
			w := sidebarWidthFor(cx.Env().Window().Width)
			return core.Style{
				Width: core.Pt(w), MinWidth: core.Pt(w),
				Background:   colors.Inset(),
				BorderColors: core.EdgeColors{Right: colors.Line()},
			}
		},
		Children: []core.Node{
			brand,
			core.View{Style: core.Style{Padding: core.Symmetric(0, 12), FlexShrink: core.NoShrink}, Children: []core.Node{m.searchField(cx)}},
			primary,
			footer,
		},
	}
}

// stage holds the active page, an addon's details over it, a subtle top window-drag strip, and banners.
func (m *model) stage(cx *core.Scope) core.Node {
	return core.View{
		TestID: "content",
		Style:  ui.FillRest.Merge(core.Style{Overflow: core.Hidden}),
		Children: []core.Node{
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
			// Top edge drag handle for moving the frameless window without obstructing page controls.
			core.View{
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
				Style:   core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Height: core.Pt(18)},
			},
			m.notice(cx),
		},
	}
}

func (m *model) isPack(page string) bool { return page != "" && page[0] != '/' }

func ground(cx *core.Scope, children ...core.Node) core.Node {
	return core.View{Style: ui.FillRest, StyleFunc: ui.Filled(ui.ColorsOf(cx).Background), Children: children}
}

func (m *model) content(cx *core.Scope) core.Node {
	page := m.page.Get()
	switch page {
	case pageWelcome:
		return m.welcomePage(cx)
	case pageBrowse:
		return m.libraryPage(cx)
	case pageCheckup, pageBackups, pageHistory, pageSettings:
		return m.managePage(cx, page)
	case pageInstalled:
		if m.game.Get() == nil {
			return m.startPage(cx)
		}
		return m.installedPage(cx)
	case pagePacks:
		if m.game.Get() == nil {
			return m.startPage(cx)
		}
		return m.homePage(cx)
	}
	return m.packPage(cx, page)
}

// scenePage is a page that opens with a scene above its scrollable body.
func (m *model) scenePage(id string, height func() core.Points, scene core.Node, body ...core.Node) core.Node {
	tall := func() core.Points { return height() + m.room() }
	return core.Scroll{TestID: id, Style: ui.FillRest, Children: append([]core.Node{
		core.View{Style: core.Style{FlexShrink: core.NoShrink, Overflow: core.Hidden}, StyleFunc: func() core.Style { return core.Style{Height: core.Pt(tall())} }, Children: []core.Node{scene}},
	}, body...)}
}

// pill is a count on a badge, red for problems.
func pill(id string, count func() int, problem bool) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		return core.View{Style: center.Merge(core.Style{Height: core.Pt(18), MinWidth: core.Pt(18), CornerRadius: 9, Padding: core.Symmetric(0, 5), FlexShrink: core.NoShrink}), StyleFunc: func() core.Style {
			if problem {
				return core.Style{Background: core.RGB(0xFF8272)}
			}
			return core.Style{Background: colors.Pressed()}
		}, Children: []core.Node{core.Text{TestID: id, ContentFunc: func() string { return strconv.Itoa(count()) }, Style: typeBadge, StyleFunc: func() core.Style {
			if problem {
				return core.Style{Color: core.RGB(0x330A05)}
			}
			return core.Style{Color: colors.Text()}
		}}}}
	})
}

// searchField searches the library from the sidebar.
func (m *model) searchField(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{Height: core.Pt(32), Width: core.Pct(100), JustifyContent: core.JustifyCenter}, Children: []core.Node{
		entry(cx, ui.Input{Ref: m.field, TestID: "search", Value: m.query.Get, OnChange: m.search, PlaceholderFunc: func() string {
			if cx.Env().Window().Width < narrowWindow {
				return locales.Search(cx)
			}
			return locales.SearchLibrary(cx, strconv.Itoa(len(m.catalog.Addons)))
		}, Label: locales.Search(cx),
			Style: core.Style{Height: core.Pt(32), Width: core.Pct(100), CornerRadius: 9, BorderWidth: 1, Padding: core.Edges{Left: 30, Right: 28}}}),
		core.View{Style: at(9, 8, 16, 16).Merge(core.Style{PointerEvents: core.PointerEventsNone}), Children: []core.Node{glyph(lucide.Search, 14, colors.Faint)}},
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
		if m.running.Get() {
			return core.View{
				TestID: "running",
				Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, AlignSelf: core.AlignStart, Gap: 8, Height: core.Pt(40), Padding: core.Symmetric(0, 16), CornerRadius: 11, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1},
				StyleFunc: func() core.Style {
					return core.Style{Background: colors.Surface().Faded(.75), BorderColor: colors.Line()}
				},
				Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4}, StyleFunc: ui.Filled(colors.Up)},
					text(locales.GameRunning(cx), heroText, colors.Text),
				},
			}
		}
		return hero(ui.Button{
			TestID:    "battlenet",
			Text:      locales.OpenBattleNet(cx),
			Icon:      lucide.Play,
			IconSize:  16,
			OnPress:   m.openBattleNet,
			Style:     core.Style{Height: core.Pt(44), AlignSelf: core.AlignStart, CornerRadius: 12, Padding: core.Symmetric(0, 22)},
			TextStyle: core.Style{FontSize: 15, LineHeight: 20, FontWeight: ui.Semibold},
		})
	})
}
