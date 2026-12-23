package main

import (
	"fmt"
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

// view is the main window: the packs and the management pages in the sidebar, the selected one beside it.
func (m *model) view(cx *core.Scope) core.Node {
	open := core.NewSignal(cx, true)
	return ui.SidebarShell{TestID: "shell", Variant: ui.SidebarShellInset, DefaultWidth: 220, MinWidth: 190, MaxWidth: 320,
		Open: open.Get, OnOpenChange: open.Set, ToggleLabel: locales.ToggleSidebar(cx), ResizeLabel: locales.ResizeSidebar(cx),
		Sidebar:       []core.Node{m.sidebar(cx)},
		SidebarFooter: []core.Node{m.gameRow(cx)},
		Actions: []core.Node{ui.IconButton{TestID: "check", Icon: lucide.RefreshCw, Label: locales.CheckUpdates(cx), Size: 32, IconSize: 16,
			Disabled: m.busy, OnPress: m.check}},
		Content: []core.Node{core.Show{When: func() bool { return m.game.Get() != nil }, Then: m.content, Else: m.missing}},
	}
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
	return ui.Sidebar{TestID: "sidebar", Selected: m.page.Get, OnSelect: m.page.Set, Sections: []ui.SidebarSection{packs, {Title: locales.Manage(cx), Items: []ui.SidebarItem{
		{ID: pageInstalled, TestID: "nav-installed", Icon: lucide.Puzzle, TextFunc: func() string { return locales.InstalledAddons(cx) },
			Trailing: core.Text{ContentFunc: func() string {
				if n := len(m.state.Get().Addons) + len(m.others.Get()); n > 0 {
					return fmt.Sprint(n)
				}
				return ""
			}, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
		{ID: pageHistory, TestID: "nav-history", Icon: lucide.Clock, TextFunc: func() string { return locales.History(cx) }},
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
		var page []core.Node
		switch id := m.page.Get(); id {
		case pageInstalled:
			page = m.installedPage(cx)
		case pageHistory:
			page = m.historyPage(cx)
		default:
			for _, p := range m.catalog.Packs {
				if p.ID == id {
					page = m.packPage(cx, p)
				}
			}
		}
		return core.Scroll{Style: ui.FillRest, Children: []core.Node{
			core.View{Style: core.Style{Padding: core.Edges{Top: 4, Left: 28, Right: 28, Bottom: 28}, Gap: 20}, Children: append(page[:1:1], append([]core.Node{m.notice(cx)}, page[1:]...)...)},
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

// table is rows on a bordered card, under column titles when head is given.
func table(cx *core.Scope, head core.Node, rows ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	var children []core.Node
	if head != nil {
		children = append(children, head)
	}
	for _, r := range rows {
		if len(children) > 0 {
			children = append(children, core.View{Style: core.Style{Height: core.Pt(1)}, StyleFunc: func() core.Style { return core.Style{Background: colors.Line()} }})
		}
		children = append(children, r)
	}
	return core.View{Style: core.Style{CornerRadius: 10, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1, Overflow: core.Hidden},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: children}
}

func row(cells ...core.Node) core.Node {
	return hstack(core.Style{Padding: core.Symmetric(10, 14), Gap: 12, MinHeight: core.Pt(44)}, cells...)
}

// headRow titles the columns of a table's rows.
func headRow(cx *core.Scope, cells ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(6, 14), Gap: 12}, Children: cells}
}

// firstHead titles the column of name, over its icon too.
func firstHead(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{ContentFunc: func() string { return locales.ColumnAddon(cx) }, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}), StyleFunc: ui.Colored(colors.Muted)}
}

// name is a table's first column, which takes the room the others leave.
func name(cx *core.Scope, title string, subtitle func() string) core.Node {
	colors := ui.ColorsOf(cx)
	children := []core.Node{core.Text{Content: title, MaxLines: 1, Style: ui.TypeLabel}}
	if subtitle != nil {
		children = append(children, core.Text{ContentFunc: subtitle, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
	}
	return vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 1}, children...)
}

// cell is a table's narrow column of muted text.
func cell(cx *core.Scope, width core.Points, text func() string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{ContentFunc: text, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(width), FontVariant: core.FontTabularNums}), StyleFunc: ui.Colored(colors.Muted)}
}

func sectionTitle(text string) core.Node {
	return core.Text{Content: text, Role: core.RoleHeader, Style: ui.TypeTitle}
}

// empty says a page has nothing to show.
func empty(cx *core.Scope, text func() string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.Symmetric(72, 0)}, Children: []core.Node{
		core.Text{TestID: "empty", ContentFunc: text, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}}}
}

// notice shows what went wrong, with another try when the releases could not be read.
func (m *model) notice(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Group{
		core.Show{When: m.recovered.Get, Then: func(cx *core.Scope) core.Node {
			return core.Text{TestID: "recovered", ContentFunc: func() string { return locales.Recovered(cx) }, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}
		}},
		m.failure(cx, "error", m.err, nil),
		m.failure(cx, "check-error", m.checkErr, m.check),
	}
}

func (m *model) failure(cx *core.Scope, id string, failed *core.Signal[error], retry func()) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{When: func() bool { return failed.Get() != nil }, Then: func(cx *core.Scope) core.Node {
		children := []core.Node{core.Text{TestID: id, ContentFunc: func() string { return message(cx, failed.Get()) },
			Style: ui.TypeBody.Merge(core.Style{FlexShrink: core.Shrink(1)}), StyleFunc: ui.Colored(colors.Danger)}}
		if retry != nil {
			children = append(children, ui.Button{TestID: "retry", TextFunc: func() string { return locales.Retry(cx) }, Variant: ui.ButtonSecondary, OnPress: retry})
		}
		return hstack(core.Style{Gap: 12}, children...)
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

// megabytes writes a size as the desktops' file managers do, in powers of ten.
func megabytes(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }

func hstack(style core.Style, children ...core.Node) core.Node {
	style.Direction, style.AlignItems = core.Row, core.AlignCenter
	return core.View{Style: style, Children: children}
}

func vstack(style core.Style, children ...core.Node) core.Node {
	return core.View{Style: style, Children: children}
}
