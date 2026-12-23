package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/packs"
	"github.com/houko/packsmith/locales"
)

// language is the catalog's tag for the language the app shows.
func language(cx *core.Scope) string {
	if strings.HasPrefix(cx.Env().Locale(), "zh") {
		return "zh-Hans"
	}
	return "en"
}

// view is the main window: the pages and packs in the sidebar, the selected one beside it, and an addon's details at the end.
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
	return core.View{Style: ui.FillRest, OnFileDrop: m.drop, Children: []core.Node{
		ui.SidebarShell{TestID: "shell", Variant: ui.SidebarShellInset, DefaultWidth: 220, MinWidth: 190, MaxWidth: 320,
			Open: m.sidebarOpen.Get, OnOpenChange: m.setSidebar, Width: m.sidebarWidth.Get, OnWidthChange: m.setSidebarWidth,
			ToggleLabel: locales.ToggleSidebar(cx), ResizeLabel: locales.ResizeSidebar(cx),
			Sidebar:       []core.Node{m.sidebar(cx)},
			SidebarFooter: []core.Node{m.gameRow(cx)},
			Actions: []core.Node{
				core.Text{TestID: "checked", ContentFunc: func() string {
					if at := m.checked.Get(); !at.IsZero() && len(m.state.Get().Addons) > 0 {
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
			RightDefaultWidth: 288, RightMinWidth: 250, RightMaxWidth: 440, RightResizeLabel: locales.Details(cx),
		},
		m.sheetDialog(cx),
		m.questionDialog(cx),
		ui.Toasts{Toaster: m.toaster, Placement: ui.ToastBottomEnd, CloseLabel: locales.Dismiss(cx), Polite: true},
	}}
}

// drop takes a file dragged onto the window: an addon's zip or a pack.
func (m *model) drop(uris []string) {
	if len(uris) == 0 || m.game.GetUntracked() == nil {
		return
	}
	f, err := core.FileFromURL(uris[0])
	switch {
	case err != nil:
		m.err.Set(err)
	case strings.EqualFold(filepath.Ext(f.Name), packs.Ext):
		p, err := packs.ReadFile(f.Path)
		if err != nil {
			m.err.Set(err)
			return
		}
		m.reviewPack(p)
	default:
		m.reviewZip(f.Path)
	}
}

func (m *model) sidebar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	count := func(n func() int, color func() core.Color) core.Node {
		return core.Text{ContentFunc: func() string {
			if n := n(); n > 0 {
				return strconv.Itoa(n)
			}
			return ""
		}, Style: ui.TypeCaption, StyleFunc: ui.Colored(color)}
	}
	item := func(id, test string, icon func() *core.SVG, text func(*core.Scope) string, trailing core.Node) ui.SidebarItem {
		return ui.SidebarItem{ID: id, TestID: "nav-" + test, Icon: icon, TextFunc: func() string { return text(cx) }, Trailing: trailing}
	}
	return ui.Sidebar{TestID: "sidebar", Selected: m.page.Get, OnSelect: m.show, SectionsFunc: func() []ui.SidebarSection {
		sets := ui.SidebarSection{Title: locales.Packs(cx)}
		for _, p := range m.allPacks() {
			icon := lucide.Package
			if p.mine {
				icon = lucide.PackageOpen
			}
			sets.Items = append(sets.Items, ui.SidebarItem{ID: p.id, TestID: "nav-" + p.id, Icon: icon, Text: p.name,
				Trailing: core.Show{When: func() bool { return m.status(p) != available }, Then: func(*core.Scope) core.Node {
					return core.Icon{SVG: lucide.Check(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)}, StyleFunc: ui.Colored(colors.Muted)}
				}}})
		}
		return []ui.SidebarSection{
			{Title: locales.Addons(cx), Items: []ui.SidebarItem{
				item(pageBrowse, "browse", lucide.Search, locales.Library, nil),
				item(pageInstalled, "installed", lucide.Puzzle, locales.InstalledAddons, core.Group{
					core.Show{When: func() bool { return len(m.updates()) > 0 }, Then: func(*core.Scope) core.Node {
						return ui.Badge{TestID: "update-count", TextFunc: func() string { return strconv.Itoa(len(m.updates())) }, Variant: ui.BadgeAccent}
					}, Else: func(*core.Scope) core.Node {
						return count(func() int { return len(m.state.Get().Addons) + len(m.others.Get()) }, colors.Muted)
					}},
				}),
			}},
			sets,
			{Title: locales.Manage(cx), Items: []ui.SidebarItem{
				item(pageBackups, "backups", lucide.Archive, locales.SettingsBackups, nil),
				item(pageCheckup, "checkup", lucide.Stethoscope, locales.Checkup, core.Show{When: func() bool { return len(m.findings()) > 0 }, Then: func(*core.Scope) core.Node {
					return ui.Badge{TestID: "problem-count", TextFunc: func() string { return strconv.Itoa(len(m.findings())) }, Variant: ui.BadgeWarn}
				}}),
				item(pageHistory, "history", lucide.Clock, locales.History, nil),
				item(pageSettings, "settings", lucide.Settings, locales.Settings, nil),
			}},
		}
	}}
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
		case pageBrowse:
			page = m.browsePage(cx)
		case pageInstalled:
			page = m.installedPage(cx)
		case pageBackups:
			page = m.backupsPage(cx)
		case pageCheckup:
			page = m.checkupPage(cx)
		case pageHistory:
			page = m.historyPage(cx)
		case pageSettings:
			page = m.settingsPage(cx)
		default:
			page = m.packPage(cx, id)
		}
		return core.Scroll{TestID: "page", Style: ui.FillRest, Children: []core.Node{
			core.View{Style: core.Style{Padding: core.Edges{Top: 4, Left: 28, Right: 28, Bottom: 28}, Gap: 20}, Children: append([]core.Node{m.notice(cx)}, page...)},
		}}
	})
}

func pageTitle(text func() string) core.Node {
	return core.Text{TestID: "page-title", ContentFunc: text, Role: core.RoleHeader, Style: core.Style{FontSize: 24, LineHeight: 30, FontWeight: ui.Bold}}
}

// categoryColors tell the addons without a picture apart. White text is readable on each.
var categoryColors = map[string]core.Color{
	"quests": core.RGB(0xA16207), "map": core.RGB(0x15803D), "full-interface": core.RGB(0x4338CA), "action-bars": core.RGB(0x1D4ED8), "unit-frames": core.RGB(0x0E7490), "raid-frames": core.RGB(0x0F766E),
	"nameplates": core.RGB(0xBE123C), "bags": core.RGB(0x92400E), "combat": core.RGB(0xB91C1C), "dungeons-raids": core.RGB(0x7E22CE), "class": core.RGB(0xA21CAF), "tooltips": core.RGB(0x4D7C0F),
	"professions": core.RGB(0xC2410C), "auction-mail": core.RGB(0x854D0E), "chat": core.RGB(0x0369A1), "utility": core.RGB(0x475569),
}

// tile is an addon's picture, or its first letter on the color of its category where there is none.
func tile(cx *core.Scope, a catalog.Addon, size core.Points) core.Node {
	colors := ui.ColorsOf(cx)
	box := core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * 0.22, BorderCurve: core.BorderCurveContinuous, Overflow: core.Hidden, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	if data := catalog.Picture(a.ID); data != nil {
		return core.View{Style: box, StyleFunc: func() core.Style { return core.Style{Background: colors.Inset()} }, Children: []core.Node{
			core.Image{Source: core.ImageSource{Data: data}, ElementsHidden: true, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size)}},
		}}
	}
	color, ok := categoryColors[a.Category]
	if !ok {
		color = categoryColors["utility"]
	}
	box.Background = color
	letter, _ := utf8.DecodeRuneInString(strings.TrimLeftFunc(a.Name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
	if letter == utf8.RuneError {
		letter = '?'
	}
	return core.View{Style: box, AccessibilityElementsHidden: func() bool { return true }, Children: []core.Node{
		core.Text{Content: string(unicode.ToUpper(letter)), Style: core.Style{FontSize: size * 0.5, LineHeight: size * 0.6, FontWeight: ui.Bold, Color: core.RGB(0xFFFFFF)}},
	}}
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
func megabytes(n int64) string {
	if n < 100_000 {
		return fmt.Sprintf("%d KB", (n+999)/1000)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/1e6)
}

func hstack(style core.Style, children ...core.Node) core.Node {
	style.Direction, style.AlignItems = core.Row, core.AlignCenter
	return core.View{Style: style, Children: children}
}

func vstack(style core.Style, children ...core.Node) core.Node {
	return core.View{Style: style, Children: children}
}
