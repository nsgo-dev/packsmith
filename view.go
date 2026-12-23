package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/locales"
)

// language is the catalog's tag for the language the app shows.
func language(cx *core.Scope) string {
	if strings.HasPrefix(cx.Env().Locale(), "zh") {
		return "zh-Hans"
	}
	return "en"
}

// view is the main window: the packs and the management pages in the sidebar, the selected one beside it, and an addon's details at the end.
func (m *model) view(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	m.toaster = ui.NewToaster(cx)
	// The game opens and quits while another app is in front.
	core.Watch(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive }, func(active bool) {
		if active {
			m.look()
			m.refresh()
		}
	})
	return core.View{Style: ui.FillRest, Children: []core.Node{
		ui.SidebarShell{TestID: "shell", Variant: ui.SidebarShellInset, DefaultWidth: 220, MinWidth: 190, MaxWidth: 320,
			Open: m.sidebarOpen.Get, OnOpenChange: m.setSidebar, Width: m.sidebarWidth.Get, OnWidthChange: m.setSidebarWidth,
			ToggleLabel: locales.ToggleSidebar(cx), ResizeLabel: locales.ResizeSidebar(cx),
			Sidebar:       []core.Node{m.sidebar(cx)},
			SidebarFooter: []core.Node{m.gameRow(cx)},
			Actions: []core.Node{
				core.Text{TestID: "checked", ContentFunc: func() string {
					if at := m.checked.Get(); !at.IsZero() {
						return locales.CheckedAt(cx, at.Local())
					}
					return ""
				}, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Faint)},
				core.Show{When: m.checking.Get, Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{Width: core.Pt(32), Height: core.Pt(32), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{ui.Spinner{Size: 16, Label: locales.Loading(cx)}}}
				}, Else: func(cx *core.Scope) core.Node {
					return ui.IconButton{TestID: "check", Icon: lucide.RefreshCw, Label: locales.CheckUpdates(cx), Size: 32, IconSize: 16, Disabled: m.busy, OnPress: m.checkNow}
				}},
			},
			Content:           []core.Node{core.Show{When: func() bool { return m.game.Get() != nil || m.page.Get() == pageSettings }, Then: m.content, Else: m.missing}},
			Right:             []core.Node{core.Dynamic(m.details)},
			RightHeader:       []core.Node{core.View{Style: core.Style{FlexGrow: 1}}, ui.IconButton{TestID: "close-details", Icon: lucide.X, Label: locales.Close(cx), Size: 32, IconSize: 16, OnPress: func() { m.addon.Set("") }}},
			RightOpen:         func() bool { return m.addon.Get() != "" },
			RightDefaultWidth: 264, RightMinWidth: 240, RightMaxWidth: 360, RightResizeLabel: locales.Details(cx),
		},
		m.switchDialog(cx),
		ui.Toasts{Toaster: m.toaster, Placement: ui.ToastBottomEnd, CloseLabel: locales.Dismiss(cx), Polite: true},
	}}
}

func (m *model) busy() bool { return m.job.Get().active }

func (m *model) sidebar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	packs := ui.SidebarSection{Title: locales.Packs(cx)}
	for _, p := range m.catalog.Packs {
		packs.Items = append(packs.Items, ui.SidebarItem{ID: p.ID, TestID: "nav-" + p.ID, Icon: lucide.Package, TextFunc: func() string { return p.Name.In(language(cx)) },
			Trailing: core.Group{
				core.Show{When: func() bool { return m.job.Get().pack == p.ID }, Then: func(*core.Scope) core.Node { return ui.Spinner{Size: 14} }},
				core.Show{When: func() bool { return m.job.Get().pack != p.ID && m.status(p) == current }, Then: func(*core.Scope) core.Node {
					return core.Icon{SVG: lucide.Check(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)}, StyleFunc: ui.Colored(colors.Muted)}
				}},
				core.Show{When: func() bool { return m.job.Get().pack != p.ID && m.status(p) == outdated }, Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4}, StyleFunc: func() core.Style { return core.Style{Background: colors.Accent()} }}
				}},
			}})
	}
	return ui.Sidebar{TestID: "sidebar", Selected: m.page.Get, OnSelect: m.show, Sections: []ui.SidebarSection{packs, {Title: locales.Manage(cx), Items: []ui.SidebarItem{
		{ID: pageInstalled, TestID: "nav-installed", Icon: lucide.Puzzle, TextFunc: func() string { return locales.InstalledAddons(cx) },
			Trailing: core.Text{ContentFunc: func() string {
				if n := len(m.state.Get().Addons) + len(m.others.Get()); n > 0 {
					return fmt.Sprint(n)
				}
				return ""
			}, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
		{ID: pageHistory, TestID: "nav-history", Icon: lucide.Clock, TextFunc: func() string { return locales.History(cx) }},
		{ID: pageSettings, TestID: "nav-settings", Icon: lucide.Settings, TextFunc: func() string { return locales.Settings(cx) }},
	}}}}
}

// gameRow says which game the app works on, and changes it.
func (m *model) gameRow(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return m.game.Get() != nil }, Then: func(cx *core.Scope) core.Node {
		return ui.ListRow{TestID: "change", Icon: lucide.HardDrive, TitleFunc: func() string { return locales.Game(cx) },
			SubtitleFunc: func() string {
				if c := m.game.Get(); c != nil {
					return c.Dir
				}
				return ""
			}, LabelFunc: func() string { return locales.ChangeFolder(cx) }, Disabled: m.busy, OnPress: m.choose, Style: core.Style{FlexGrow: 1}}
	}}
}

func (m *model) missing(cx *core.Scope) core.Node {
	return core.View{Style: ui.FillRest.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 16, Padding: core.All(24)}), Children: []core.Node{
		core.Text{TestID: "missing", ContentFunc: func() string { return locales.GameMissing(cx) }, Style: ui.TypeHeading},
		ui.Button{TestID: "choose", TextFunc: func() string { return locales.ChooseFolder(cx) }, OnPress: m.choose},
		m.notice(cx),
	}}
}

func (m *model) content(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		page := []core.Node{m.notice(cx)}
		switch id := m.page.Get(); id {
		case pageInstalled:
			page = append(page, m.installedPage(cx)...)
		case pageHistory:
			page = append(page, m.historyPage(cx)...)
		case pageSettings:
			page = append(page, m.settingsPage(cx)...)
		default:
			if p, ok := m.pack(id); ok {
				page = append(page, m.packPage(cx, p)...)
			}
		}
		return core.Scroll{Style: ui.FillRest, Children: []core.Node{
			core.View{Style: core.Style{Padding: core.Edges{Top: 4, Left: 28, Right: 28, Bottom: 28}, Gap: 20}, Children: page},
		}}
	})
}

func pageTitle(text func() string) core.Node {
	return core.Text{TestID: "page-title", ContentFunc: text, Role: core.RoleHeader, Style: core.Style{FontSize: 24, LineHeight: 30, FontWeight: ui.Bold}}
}

// glyphs stand for the addons whose authors publish no picture.
var glyphs = map[string]struct {
	icon  func() *core.SVG
	color core.Color
}{
	"bartender4": {lucide.RectangleEllipsis, core.RGB(0x4F6BED)},
	"plater":     {lucide.HeartPulse, core.RGB(0xD9485F)},
}

// tile is an addon's picture, or a glyph where its author publishes none.
func tile(cx *core.Scope, a catalog.Addon, size core.Points) core.Node {
	colors := ui.ColorsOf(cx)
	box := core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * 0.22, BorderCurve: core.BorderCurveContinuous, Overflow: core.Hidden, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	glyphBox := core.Style{Width: core.Pt(size * 0.58), Height: core.Pt(size * 0.58)}
	if g, ok := glyphs[a.ID]; ok {
		box.Background, glyphBox.Color = g.color, core.RGB(0xFFFFFF)
		return core.View{Style: box, Children: []core.Node{core.Icon{SVG: g.icon(), Style: glyphBox}}}
	}
	children := []core.Node{core.Icon{SVG: lucide.Puzzle(), Style: glyphBox, StyleFunc: ui.Colored(colors.Muted)}}
	if a.Icon != "" {
		// The glyph shows until the picture covers it, and stays without a network.
		children = append(children, core.Image{Source: core.Src(a.Icon), ElementsHidden: true, Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pt(size), Height: core.Pt(size)}})
	}
	return core.View{Style: box, StyleFunc: func() core.Style { return core.Style{Background: colors.Inset()} }, Children: children}
}

// table is a card of rows that start with an icon.
func table(cx *core.Scope, rows ...core.Node) core.Node { return card(cx, 14+iconColumn+12, rows...) }

// card is rows on a bordered surface, the lines between them starting at inset.
func card(cx *core.Scope, inset core.Points, rows ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	var children []core.Node
	for i, r := range rows {
		if i > 0 {
			children = append(children, core.View{Style: core.Style{Height: core.Pt(1), Margin: core.Edges{Left: inset}}, StyleFunc: func() core.Style { return core.Style{Background: colors.Line()} }})
		}
		children = append(children, r)
	}
	return core.View{Style: core.Style{CornerRadius: 12, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1, Overflow: core.Hidden},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line(), Background: colors.Surface()} }, Children: children}
}

func row(cells ...core.Node) core.Node { return hstack(rowStyle, cells...) }

var rowStyle = core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(10, 14), Gap: 12, MinHeight: core.Pt(56)}

// name is a row's title over its subtitle, taking the room the rest leaves.
func name(cx *core.Scope, title string, subtitle func() string) core.Node {
	colors := ui.ColorsOf(cx)
	children := []core.Node{core.Text{Content: title, MaxLines: 1, Style: ui.TypeLabel}}
	if subtitle != nil {
		children = append(children, core.Text{ContentFunc: subtitle, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
	}
	return vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 1}, children...)
}

// figures is small text whose digits line up from row to row.
func figures(text func() string, color func() core.Color) core.Node {
	return core.Text{ContentFunc: text, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontVariant: core.FontTabularNums}), StyleFunc: ui.Colored(color)}
}

func sectionTitle(text string) core.Node {
	return core.Text{Content: text, Role: core.RoleHeader, Style: ui.TypeTitle}
}

// empty says a page has nothing to show.
func empty(cx *core.Scope, icon func() *core.SVG, text func() string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.Symmetric(88, 0), Gap: 12}, Children: []core.Node{
		core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(32), Height: core.Pt(32)}, StyleFunc: ui.Colored(colors.Faint)},
		core.Text{TestID: "empty", ContentFunc: text, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}}}
}

// notice shows what the user should know before anything else on the page.
func (m *model) notice(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Group{
		core.Show{When: m.recovered.Get, Then: func(cx *core.Scope) core.Node {
			return banner("recovered", lucide.Info, colors.Accent, func() string { return locales.Recovered(cx) })
		}},
		core.Show{When: func() bool { return m.err.Get() != nil }, Then: func(cx *core.Scope) core.Node {
			return banner("error", lucide.TriangleAlert, colors.Danger, func() string { return message(cx, m.err.Get()) },
				ui.IconButton{Icon: lucide.X, Label: locales.Dismiss(cx), Size: 28, IconSize: 14, OnPress: func() { m.err.Set(nil) }})
		}},
		core.Show{When: func() bool { return m.checkErr.Get() != nil }, Then: func(cx *core.Scope) core.Node {
			return banner("check-error", lucide.TriangleAlert, colors.Danger, func() string { return message(cx, m.checkErr.Get()) },
				ui.Button{TestID: "retry", TextFunc: func() string { return locales.Retry(cx) }, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() { m.check(false, nil) }})
		}},
	}
}

func banner(id string, icon func() *core.SVG, color func() core.Color, text func() string, actions ...core.Node) core.Node {
	children := append([]core.Node{
		core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}, StyleFunc: ui.Colored(color)},
		core.Text{TestID: id, ContentFunc: text, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)})},
	}, actions...)
	return core.View{Role: core.RoleAlert, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(8, 14), MinHeight: core.Pt(44), CornerRadius: 10, BorderCurve: core.BorderCurveContinuous},
		StyleFunc: func() core.Style { return core.Style{Background: color().Faded(0.12)} }, Children: children}
}

// switchDialog says which addons go and come before switching packs.
func (m *model) switchDialog(cx *core.Scope) core.Node {
	next := func() (catalog.Pack, bool) { return m.pack(m.switching.Get()) }
	// The words stay while the dialog fades out, when no pack is being switched to anymore.
	title, body := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	cx.Effect(func() {
		p, ok := next()
		if !ok {
			return
		}
		var removed, added []string
		state := m.state.Get()
		for _, a := range m.catalog.Addons {
			_, had := state.Addons[a.ID]
			switch has := slices.Contains(p.Addons, a.ID); {
			case had && !has:
				removed = append(removed, a.Name)
			case has && !had:
				added = append(added, a.Name)
			}
		}
		list := func(names []string) string {
			return strings.Join(names, locales.ListSeparator(cx))
		}
		title.Set(locales.SwitchTitle(cx, p.Name.In(language(cx))))
		body.Set(locales.SwitchBody(cx, list(removed), list(added)))
	})
	return ui.AlertDialog{Open: func() bool { _, ok := next(); return ok }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			m.switching.Set("")
		}
	}, TitleFunc: title.Get, DescriptionFunc: body.Get, Actions: []ui.AlertAction{
		{TextFunc: func() string { return locales.Cancel(cx) }, Variant: ui.ButtonSecondary, Role: core.AlertCancel},
		{TestID: "switch", TextFunc: func() string { return locales.SwitchPack(cx) }, Default: true, OnPress: func() {
			if p, ok := m.pack(m.switching.GetUntracked()); ok {
				m.install(p)
			}
		}},
	}}
}

func (m *model) undoDialog(cx *core.Scope, open *core.Signal[bool]) core.Node {
	return ui.AlertDialog{Open: open.Get, OnOpenChange: func(o bool, _ base.Reason) { open.Set(o) },
		TitleFunc: func() string { return locales.UndoTitle(cx) }, DescriptionFunc: func() string { return locales.UndoBody(cx) },
		Actions: []ui.AlertAction{
			{TextFunc: func() string { return locales.Cancel(cx) }, Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{TestID: "undo-all", TextFunc: func() string { return locales.UndoAll(cx) }, Variant: ui.ButtonDanger, OnPress: func() { m.undo(true) }},
			{TestID: "undo-addons", TextFunc: func() string { return locales.UndoAddons(cx) }, Default: true, OnPress: func() { m.undo(false) }},
		}}
}

// shortVersion leaves out what release tags put around the number, as in Plater-v664 and bundle/v12.22.0+v1.1.16.
func shortVersion(tag string) string {
	tag = tag[strings.LastIndexAny(tag, "/-")+1:]
	tag, _, _ = strings.Cut(tag, "+")
	return strings.TrimPrefix(tag, "v")
}

// version writes a tag as a version people recognize.
func version(tag string) string {
	s := shortVersion(tag)
	if s != "" && s[0] >= '0' && s[0] <= '9' {
		return "v" + s
	}
	return s
}

// megabytes writes a size as the desktops' file managers do, in powers of ten.
func megabytes(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }

func hstack(style core.Style, children ...core.Node) core.Node {
	style.Direction, style.AlignItems = core.Row, core.AlignCenter
	return core.View{Style: style, Children: children}
}

func vstack(style core.Style, children ...core.Node) core.Node {
	return core.View{Style: style, Children: children}
}
