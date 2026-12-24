package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/locales"
)

var grow = core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}

// grid lays children out in the columns given, following it.
func grid(columns func() core.GridTracks, gap core.Points, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Display: core.DisplayGrid, Gap: gap}, StyleFunc: func() core.Style { return core.Style{GridTemplateColumns: columns()} }, Children: children}
}

func columns(n int) core.GridTracks {
	return core.GridTracks("repeat(" + strconv.Itoa(n) + ", minmax(0, 1fr))")
}

// surface is a card's look: its ground, corners and lift.
func surface(cx *core.Scope) func() core.Style {
	return func() core.Style {
		return core.Style{Background: ui.ColorsOf(cx).Surface(), CornerRadius: 12, BorderCurve: core.BorderCurveContinuous, Shadows: cardShadow(cx)}
	}
}

// pressable is a surface that answers the pointer.
func pressable(cx *core.Scope) func() core.Style {
	base := surface(cx)
	return func() core.Style {
		s := base()
		hover := core.RGB(0xFAFAFB)
		if cx.Dark() {
			hover = ui.White(.05).Over(s.Background)
		}
		s.Hover = &core.Style{Background: hover}
		s.Active = &core.Style{Background: hover, Transform: core.Transform{Scale: .99}}
		s.Transition = core.Transition{Duration: 120 * time.Millisecond, Easing: core.EaseOut}
		return s
	}
}

// list is a card of rows with a line between them.
func list(cx *core.Scope, rows ...core.Node) core.Node {
	var children []core.Node
	for i, r := range rows {
		if i > 0 {
			children = append(children, divider(cx))
		}
		children = append(children, r)
	}
	return core.View{StyleFunc: surface(cx), Children: children}
}

func divider(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{Height: core.Pt(1), FlexShrink: core.NoShrink}, StyleFunc: ui.Filled(ui.ColorsOf(cx).Line)}
}

// below is the space over a part of a page, which has less in a narrow window.
func below(cx *core.Scope, usual, slim core.Points) func() core.Style {
	return func() core.Style {
		if narrow(cx) {
			return core.Style{Margin: core.Edges{Top: slim}}
		}
		return core.Style{Margin: core.Edges{Top: usual}}
	}
}

// row is a line of a list.
func row(height core.Points, cells ...core.Node) core.Node {
	return hstack(core.Style{Gap: 14, MinHeight: core.Pt(height), Padding: core.Edges{Left: 16, Right: 12}}, cells...)
}

// name is a title over a subtitle, taking the room the rest leaves.
func name(cx *core.Scope, title string, subtitle ...core.Node) core.Node {
	return vstack(grow, append([]core.Node{text(title, typeName, ui.ColorsOf(cx).Text)}, subtitle...)...)
}

func pageTitle(text func() string) core.Node {
	return core.Text{TestID: "page-title", ContentFunc: text, Role: core.RoleHeader, MaxLines: 1, Style: typePage.Merge(core.Style{FlexShrink: core.NoShrink})}
}

// header is a page's title with its actions at the end.
func header(cells ...core.Node) core.Node {
	return hstack(core.Style{Gap: 8, Height: core.Pt(36), Margin: core.Edges{Bottom: 12}, FlexShrink: core.NoShrink}, cells...)
}

func spacer() core.Node { return core.View{Style: core.Style{FlexGrow: 1}} }

func sectionTitle(text string) core.Node {
	return core.Text{Content: text, Role: core.RoleHeader, Style: typeSection}
}

// more is the button of a menu.
func more(cx *core.Scope, id string, items ...core.Node) core.Node {
	return ui.Menu{TestID: id, Trigger: ui.Button{Icon: lucide.Ellipsis, IconSize: 17, Label: locales.More(cx), Variant: ui.ButtonGhost, Style: core.Style{Width: core.Pt(32), Height: core.Pt(32), CornerRadius: 8}}, Children: items}
}

// empty says a page has nothing to show.
func empty(cx *core.Scope, text string, actions ...core.Node) core.Node {
	return core.View{Style: center.Merge(core.Style{Padding: core.Symmetric(96, 0), Gap: 16}), Children: append([]core.Node{
		core.Text{TestID: "empty", Content: text, Style: typeLead, StyleFunc: ui.Colored(ui.ColorsOf(cx).Muted)}}, actions...)}
}

// room is what the banners take at the top of a page, below the navigation.
func (m *model) room() core.Points {
	if h := m.noticed.Get(); h > 0 {
		return h + 8
	}
	return 0
}

// notice shows, over every page, what the user should know before anything else.
func (m *model) notice(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	banner := func(id string, icon func() *core.SVG, color func() core.Color, text func() string, dismiss func()) core.Node {
		return core.View{Role: core.RoleAlert, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Edges{Left: 14, Right: 8, Top: 6, Bottom: 6}, MinHeight: core.Pt(44), CornerRadius: 12, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1, PointerEvents: core.PointerEventsAuto},
			StyleFunc: func() core.Style {
				return core.Style{Background: role(cx, "pop"), BorderColor: colors.Line(), Shadows: []core.BoxShadow{ui.Shadow(0, 8, 24, 0, ui.Black(.25))}}
			}, Children: []core.Node{
				glyph(icon, 16, color),
				core.Text{TestID: id, ContentFunc: text, Style: typeText.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)})},
				ui.IconButton{Icon: lucide.X, Label: locales.Dismiss(cx), Size: 28, IconSize: 14, OnPress: dismiss},
			}}
	}
	return core.View{OnLayout: func(b core.Bounds) { m.noticed.Set(b.Size.Height) }, Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(12), Gap: 8, PointerEvents: core.PointerEventsBoxNone}, StyleFunc: func() core.Style { return core.Style{Padding: core.Edges{Left: leftMargin(cx), Right: margin(cx)}} }, Children: []core.Node{
		core.Show{When: m.recovered.Get, Then: func(*core.Scope) core.Node {
			return banner("recovered", lucide.Info, colors.Muted, func() string { return locales.Recovered(cx) }, func() { m.recovered.Set(false) })
		}},
		core.Show{When: func() bool { return m.err.Get() != nil }, Then: func(*core.Scope) core.Node {
			return banner("error", lucide.TriangleAlert, colors.Danger, func() string {
				if err := m.err.Get(); err != nil {
					return message(cx, err)
				}
				return ""
			}, func() { m.err.Set(nil) })
		}},
	}}
}

// cardHeight is that of a card in the library and among the installed addons.
const cardHeight core.Points = 74

var cardCorners = core.Corners{TopLeft: 12, BottomLeft: 12}

// addonCard is an addon in the library, with a button for what can be done next. Pressing the card opens the addon's page.
func (m *model) addonCard(cx *core.Scope, id string) core.Node {
	a := m.about(id)
	return m.pressCard(cx, a, core.Style{Padding: core.Edges{Right: 10}, Gap: 11},
		m.plinth(plinth{addon: a, height: cardHeight, style: core.Style{Width: core.Pt(66), Height: core.Pt(cardHeight), CornerRadii: cardCorners}}),
		vstack(grow, text(a.Name, typeName, ui.ColorsOf(cx).Text), m.line(cx, id, func(cx *core.Scope) core.Node {
			return core.Text{Content: summary(cx, a), MaxLines: 2, Style: typeSmall.Merge(core.Style{LineHeight: 17}), StyleFunc: ui.Colored(ui.ColorsOf(cx).Muted)}
		})),
		m.action(cx, id))
}

func (m *model) pressCard(cx *core.Scope, a catalog.Addon, style core.Style, cells ...core.Node) core.Node {
	return ui.ContextMenu{Trigger: ringed(cx, 2, core.View{TestID: "addon-" + a.ID, Role: core.RoleButton, Label: a.Name, Tooltip: hint(a.Name, 14), OnPress: func(core.PressEvent) { m.showAddon(a.ID) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(cardHeight), MinWidth: core.Pt(0), Cursor: core.CursorPointer}.Merge(style), StyleFunc: pressable(cx), Children: cells}), Children: m.addonMenu(cx, a.ID)}
}

func summary(cx *core.Scope, a catalog.Addon) string {
	if s := a.Summary.In(language(cx)); s != "" {
		return s
	}
	return strings.TrimPrefix(a.ID, "gh:")
}

// line is what a card says below the name: usually rest, but how far the work on the addon is, or what went wrong with it.
func (m *model) line(cx *core.Scope, id string, rest func(*core.Scope) core.Node) core.Node {
	busy := func() bool { _, ok := m.tasks.Get()[id]; return ok }
	return core.Show{When: busy, Then: func(cx *core.Scope) core.Node { return m.progress(cx, id) }, Else: func(cx *core.Scope) core.Node {
		return core.Show{When: func() bool { return m.failed.Get()[id] != nil }, Then: func(cx *core.Scope) core.Node {
			return trouble(cx, func() string {
				if err := m.failed.Get()[id]; err != nil {
					return message(cx, err)
				}
				return ""
			})
		}, Else: rest}
	}}
}

func trouble(cx *core.Scope, text func() string) core.Node {
	colors := ui.ColorsOf(cx)
	return hstack(core.Style{Gap: 5}, glyph(lucide.TriangleAlert, 13, colors.Danger), core.Text{ContentFunc: text, MaxLines: 2, Style: typeSmall.Merge(core.Style{LineHeight: 17, FlexShrink: core.Shrink(1)}), StyleFunc: ui.Colored(colors.Danger)})
}

// progress is a bar in the ember, with what it shows in words for those who cannot see it.
func (m *model) progress(cx *core.Scope, id string) core.Node {
	share := func() float64 { return m.tasks.Get()[id].share }
	label := func() string {
		if m.tasks.Get()[id].installing {
			return locales.Installing(cx)
		}
		return locales.Downloading(cx, strconv.Itoa(int(share()*100)))
	}
	return core.View{TestID: "progress-" + id, Role: core.RoleProgressBar, LabelFunc: label, Style: core.Style{Height: core.Pt(6), CornerRadius: 3, Overflow: core.Hidden, Margin: core.Edges{Top: 7, Bottom: 5}}, StyleFunc: ui.Filled(ui.ColorsOf(cx).Pressed), Children: []core.Node{
		core.View{Style: core.Style{Height: core.Pt(6), CornerRadius: 3, Background: ember}, StyleFunc: func() core.Style { return core.Style{Width: core.Pct(float32(share() * 100))} }},
	}}
}

// action is the button at the end of a card, which says what comes next.
func (m *model) action(cx *core.Scope, id string) core.Node {
	colors := ui.ColorsOf(cx)
	title := m.about(id).Name
	// Progress must not rebuild the card, so only the kind of action does.
	kind := core.NewMemo(cx, func() actionKind { return m.next(id) })
	button := func(test string, icon func() *core.SVG, label string, tint func() core.Color, disabled func() bool, press func()) core.Node {
		return core.View{Style: core.Style{CornerRadius: 8, FlexShrink: core.NoShrink}, StyleFunc: ui.Filled(colors.Hover), Children: []core.Node{
			ui.IconButton{TestID: test, Icon: icon, Label: label, Size: 32, IconSize: 17, Tint: tint, Disabled: disabled, OnPress: press}}}
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		switch kind.Get() {
		case actionBusy:
			// Moving the folders takes a moment and must not stop halfway, so only the download can be cancelled.
			return button("cancel-"+id, lucide.X, locales.Cancel(cx), colors.Text, func() bool { return m.tasks.Get()[id].installing }, func() { m.cancel(id) })
		case actionInstall:
			icon := lucide.Download
			if m.failed.Get()[id] != nil {
				icon = lucide.RotateCw
			}
			return button("install-"+id, icon, locales.InstallNamed(cx, title), colors.Text, func() bool { return m.game.Get() == nil }, func() { m.install(id) })
		case actionUpdate:
			return button("update-"+id, lucide.ArrowUp, locales.UpdateNamed(cx, title), colors.Text, nil, func() { m.updateAddons([]string{id}) })
		case actionRepair:
			return button("repair-"+id, lucide.Wrench, locales.RepairNamed(cx, title), colors.Danger, func() bool { return m.queryOf(id).Repo == "" }, func() { m.repair(id) })
		}
		return core.View{TestID: "installed-" + id, Style: center.Merge(core.Style{Width: core.Pt(32), Height: core.Pt(32)}), Children: []core.Node{
			core.Icon{SVG: lucide.Check(), Label: locales.Installed(cx), Style: core.Style{Width: core.Pt(17), Height: core.Pt(17)}, StyleFunc: ui.Colored(colors.Faint)}}}
	})
}

// versions is the installed version, and the one an update brings.
func (m *model) versionLine(cx *core.Scope, id string) core.Node {
	colors := ui.ColorsOf(cx)
	installed := func() string { return version(m.state.Get().Addons[id].Version) }
	return hstack(core.Style{Gap: 5},
		core.Show{When: func() bool { return m.state.Get().Addons[id].Pin != "" }, Then: func(*core.Scope) core.Node { return glyph(lucide.Lock, 12, colors.Faint) }},
		textFunc(installed, typeSmall.Merge(core.Style{FontVariant: core.FontTabularNums, FlexShrink: core.Shrink(1)}), colors.Faint),
		core.Show{When: func() bool { _, ok := m.update(id); return ok }, Then: func(cx *core.Scope) core.Node {
			return core.Group{glyph(lucide.ArrowRight, 12, colors.Faint), textFunc(func() string { return version(m.found.Get()[id].Release.Version) }, typeSmall.Merge(core.Style{FontVariant: core.FontTabularNums, FontWeight: ui.Semibold}), colors.Text)}
		}})
}
