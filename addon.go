package main

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/source"
	"github.com/houko/packsmith/locales"
)

func (m *model) addonInk(id string) ink {
	_, veil := m.toneOfID(id).Hero()
	return lightInk(veil.Faded(.85))
}

// canGoBack reports whether the page was opened from another one.
func (m *model) canGoBack() bool { return m.addon.Get() != "" || m.isPack(m.page.Get()) }

// back returns to the page an addon or a pack was opened from.
func (m *model) back() {
	switch {
	case m.addon.GetUntracked() != "":
		m.addon.Set("")
		if from := m.from; from != nil {
			m.from = nil
			// The page takes the focus again once it shows.
			m.cx.Post(from.Focus)
		}
	case m.isPack(m.page.GetUntracked()):
		m.show(pageHome)
	}
}

// backLink names the page it returns to.
func (m *model) backLink(cx *core.Scope, title string) core.Node {
	colors := ui.ColorsOf(cx)
	return ringed(cx, 0, core.View{TestID: "back", Role: core.RoleButton, Label: locales.Back(cx), OnPress: func(core.PressEvent) { m.back() },
		Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, AlignSelf: core.AlignStart, Gap: 6, Height: core.Pt(28), Padding: core.Edges{Left: 8, Right: 10}, Margin: core.Edges{Left: -8, Bottom: 2}, CornerRadius: 8, Cursor: core.CursorPointer},
		StyleFunc: func() core.Style { return core.Style{Hover: &core.Style{Background: colors.Hover()}} }, Children: []core.Node{
			glyph(lucide.ArrowLeft, 15, colors.Muted), text(title, buttonText, colors.Muted)}})
}

// pageName is what a link back to the page shown says.
func (m *model) pageName(cx *core.Scope) string {
	switch page := m.page.Get(); page {
	case pageHome:
		return locales.Home(cx)
	case pageBrowse:
		return locales.Library(cx)
	case pageInstalled:
		return locales.InstalledAddons(cx)
	case pageCheckup, pageBackups, pageHistory, pageSettings:
		return locales.Manage(cx)
	default:
		p, _ := m.pack(page)
		return p.name
	}
}

// addonPage is everything about one addon.
func (m *model) addonPage(cx *core.Scope, id string) core.Node {
	a := m.about(id)
	m.addonPassed.Set(false)
	height := func() core.Points {
		if narrow(cx) {
			return 220
		}
		return 252
	}
	return ground(cx, m.scenePage("details", m.addonPassed, height, m.addonScene(a),
		core.View{Style: core.Style{Gap: 44, Display: core.DisplayGrid, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
			s := core.Style{GridTemplateColumns: "minmax(0, 1fr) 260px 150px", Padding: core.Edges{Left: margin(cx), Right: margin(cx), Bottom: 32}}
			if narrow(cx) {
				s.GridTemplateColumns, s.Gap = "minmax(0, 1fr) 230px", 28
			} else if len(m.packsOf(id)) == 0 {
				s.GridTemplateColumns = "minmax(0, 1fr) 260px"
			}
			return s
		}, Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node { return m.addonNotes(cx, a) }),
			core.Dynamic(func(cx *core.Scope) core.Node { return m.addonFacts(cx, a) }),
			core.Dynamic(func(cx *core.Scope) core.Node {
				list := m.packsOf(id)
				if narrow(cx) || len(list) == 0 {
					return nil
				}
				return core.View{Style: core.Style{Padding: core.Edges{Top: 28}}, Children: []core.Node{m.bookButton(cx, list[0], 150)}}
			}),
		}}))
}

// packsOf are the packs an addon belongs to, the one in use first.
func (m *model) packsOf(id string) []pack {
	var out []pack
	for _, p := range m.allPacks() {
		if slices.Contains(p.members, id) {
			if p.id == m.state.Get().ActivePack {
				out = append([]pack{p}, out...)
			} else {
				out = append(out, p)
			}
		}
	}
	return out
}

func (m *model) addonScene(a catalog.Addon) core.Node {
	tone := m.toneOf(a)
	stops, veil := tone.Hero()
	linear := func(angle float32, s ...core.ColorStop) core.Gradient {
		return core.Gradient{Kind: core.GradientLinear, Angle: angle, Stops: s}
	}
	return themed(m.addonInk(a.ID).theme, func(cx *core.Scope) core.Node {
		return core.View{Style: ui.FillRest, Children: []core.Node{
			core.View{Style: covering.Merge(core.Style{Overflow: core.Hidden, Gradients: []core.Gradient{linear(100, stop(stops[0], core.Pct(0)), stop(stops[1], core.Pct(55)), stop(stops[2], core.Pct(100)))}}), Children: []core.Node{
				core.View{Style: core.Style{Position: core.Absolute, Right: core.Pt(-60), Top: core.Pt(0), Width: core.Pt(600), Height: core.Pct(100)}, Children: []core.Node{addonPattern(a)}},
			}},
			core.View{Style: covering.Merge(core.Style{Gradients: []core.Gradient{linear(90, stop(veil, core.Pct(46)), stop(veil.Faded(.8), core.Pct(62)), stop(veil.Faded(.05), core.Pct(94)))}})},
			core.View{Style: covering.Merge(core.Style{Gradients: []core.Gradient{linear(180, stop(veil.Faded(.9), core.Pt(0)), stop(veil.Faded(.7), core.Pt(44)), stop(veil.Faded(0), core.Pt(100)))}})},
			core.Dynamic(func(cx *core.Scope) core.Node { return m.addonHead(cx, a) }),
		}}
	})
}

// addonPattern repeats an addon's picture as a tilted sheet of tiles, or the sign of its category where there is no good picture.
func addonPattern(a catalog.Addon) core.Node {
	const size, gap, rows, columns = 80, 12, 6, 8
	info, pictured := catalog.InfoOf(a.ID)
	var tiles []core.Node
	for r := range rows {
		for c := range columns {
			x := core.Points(c) * (size + gap)
			if r%2 == 1 {
				x += (size + gap) / 2
			}
			var inner core.Node
			if pictured && info.Px >= 64 {
				inner = image(a.ID, 60, 0)
			} else {
				inner = glyph(categoryIcon(a.Category), 36, func() core.Color { return ui.White(.5) })
			}
			tiles = append(tiles, core.View{Style: at(x, core.Points(r)*(size+gap), size, size).Merge(center).Merge(core.Style{CornerRadius: 18, BorderCurve: core.BorderCurveContinuous, Background: ui.Black(.26)}), Children: []core.Node{inner}})
		}
	}
	return core.View{AccessibilityElementsHidden: func() bool { return true }, Style: at(0, -120, columns*(size+gap), rows*(size+gap)).Merge(core.Style{PointerEvents: core.PointerEventsNone, Transform: core.Transform{Rotate: -14}}), Children: tiles}
}

func (m *model) addonHead(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	tone := m.toneOf(a)
	in, out := tone.Stage()
	stage, title, pic, top := core.Points(152), typeDisplay, core.Points(104), core.Points(68)
	if info, ok := catalog.InfoOf(a.ID); ok && !info.Full {
		pic = 112
	}
	if narrow(cx) {
		stage, title, pic, top = 132, typeDisplay.Merge(core.Style{FontSize: 30, LineHeight: 38}), pic-14, 62
	}
	return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(margin(cx)), Right: core.Pt(margin(cx)), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 28}, StyleFunc: func() core.Style { return core.Style{Top: core.Pt(top + m.room())} }, Children: []core.Node{
		core.View{Style: center.Merge(core.Style{Width: core.Pt(stage), Height: core.Pt(stage), CornerRadius: 26, BorderCurve: core.BorderCurveContinuous, FlexShrink: core.NoShrink, Gradients: []core.Gradient{radial(50, 36, in, out)}, Shadows: []core.BoxShadow{{Spread: 1, Color: ui.White(.14), Inset: true}, ui.Shadow(0, 12, 28, 0, ui.Black(.35))}}), Children: []core.Node{picture(a, tone, stage, pic)}},
		vstack(grow,
			m.backLink(cx, m.pageName(cx)),
			core.View{Tooltip: hint(a.Name, 16), Children: []core.Node{core.Text{TestID: "addon-title", ContentFunc: func() string { return m.info(a.ID).Name }, MaxLines: 1, Role: core.RoleHeader, Style: title, StyleFunc: ui.Colored(colors.Text)}}},
			core.Text{Content: summary(cx, a), MaxLines: 1, Style: typeLead.Merge(core.Style{Margin: core.Edges{Top: 2, Bottom: 16}}), StyleFunc: ui.Colored(colors.Muted)},
			hstack(core.Style{Gap: 14, MinHeight: core.Pt(40)}, m.addonAction(a.ID), core.Show{When: func() bool { _, ok := m.state.Get().Addons[a.ID]; return ok }, Then: func(cx *core.Scope) core.Node { return m.switchOf(cx, a.ID) }}),
		),
	}}
}

// switchOf turns an installed addon on and off.
func (m *model) switchOf(cx *core.Scope, id string) core.Node {
	return toggle(cx, "switch-"+id, m.about(id).Name, m.busy, func() bool { return !m.state.Get().Addons[id].Disabled }, func(on bool) { m.setEnabled(id, on) })
}

// addonAction is the main button of an addon's page.
func (m *model) addonAction(id string) core.Node {
	return themed(func() *core.Theme { return panelTheme(m.addonInk(id).panel) }, func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		kind := core.NewMemo(cx, func() actionKind { return m.next(id) })
		return core.Dynamic(func(cx *core.Scope) core.Node {
			latest := func() string { return version(m.found.Get()[id].Release.Version) }
			switch kind.Get() {
			case actionBusy:
				return hstack(core.Style{Gap: 10}, core.View{Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{m.progress(cx, id)}}, m.action(cx, id))
			case actionInstall:
				return hero(ui.Button{TestID: "install-" + id, Text: locales.Install(cx), Icon: lucide.Download, Disabled: func() bool { return m.game.Get() == nil }, OnPress: func() { m.install(id) }})
			case actionUpdate:
				return hero(ui.Button{TestID: "update-" + id, TextFunc: func() string { return locales.UpdateTo(cx, latest()) }, Icon: lucide.ArrowUp, OnPress: func() { m.updateAddons([]string{id}) }})
			case actionRepair:
				return hstack(core.Style{Gap: 14}, hero(ui.Button{TestID: "repair-" + id, Text: locales.Repair(cx), Icon: lucide.Wrench, Disabled: func() bool { return m.queryOf(id).Repo == "" }, OnPress: func() { m.repair(id) }}), trouble(cx, func() string { return locales.FilesChanged(cx) }))
			}
			return hstack(core.Style{Gap: 6}, glyph(lucide.Check, 16, colors.Up), text(locales.Installed(cx), heroText, colors.Up))
		})
	})
}

func (m *model) addonNotes(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	releases := m.versions.Get()[a.ID]
	r := m.latest(a.ID)
	var children []core.Node
	boxed := func(id string, icon func() *core.SVG, color func() core.Color, content string) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 10, AlignItems: core.AlignCenter, Padding: core.Symmetric(11, 14), Margin: core.Edges{Top: 24}, CornerRadius: 10}, StyleFunc: ui.Filled(colors.Hover), Children: []core.Node{
			glyph(icon, 16, color), core.Text{TestID: id, Content: content, Style: typeText.Merge(core.Style{FlexShrink: core.Shrink(1)})}}}
	}
	if err := m.failed.Get()[a.ID]; err != nil {
		children = append(children, boxed("addon-error", lucide.TriangleAlert, colors.Danger, message(cx, err)))
	}
	if err := m.found.Get()[a.ID].Err; err != nil && r.URL == "" {
		children = append(children, boxed("details-error", lucide.TriangleAlert, colors.Danger, message(cx, err)))
	}
	if note := a.Note.In(language(cx)); note != "" {
		children = append(children, boxed("note", lucide.Info, emberText(cx), note))
	}
	if r.Notes != "" {
		children = append(children, hstack(core.Style{Gap: 8, Height: core.Pt(34), Margin: core.Edges{Top: 22, Bottom: 10}}, sectionTitle(locales.ReleaseNotes(cx)), text(version(r.Version), typeText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Faint)),
			core.View{TestID: "notes", Children: []core.Node{textview.TextView{Markdown: r.Notes, Styles: notesStyles(cx)}}})
	}
	if len(releases) > 1 {
		in := m.state.Get().Addons[a.ID]
		children = append(children, core.View{Style: core.Style{Margin: core.Edges{Top: 22, Bottom: 10}}, Children: []core.Node{sectionTitle(locales.Versions(cx))}})
		for _, r := range releases[:min(len(releases), 8)] {
			children = append(children, m.versionRow(cx, a.ID, r, in.Version == r.Version))
		}
	}
	return vstack(core.Style{MinWidth: core.Pt(0)}, children...)
}

// notesStyles keeps the headings inside release notes below the page's own.
func notesStyles(cx *core.Scope) textview.Styles {
	styles := ui.TextViewStyles(cx)
	for part, size := range map[textview.Part]core.Style{textview.PartHeading1: {FontSize: 15, LineHeight: 22}, textview.PartHeading2: {FontSize: 15, LineHeight: 22}, textview.PartHeading3: {FontSize: 13, LineHeight: 19}} {
		size.FontWeight = ui.Semibold
		styles[part] = styles[part].Merge(size)
	}
	return styles
}

// latest is the newest release known of an addon. A check can find one that the list of versions does not have yet.
func (m *model) latest(id string) source.Release {
	r := m.found.Get()[id].Release
	if list := m.versions.Get()[id]; len(list) > 0 && !r.Published.After(list[0].Published) {
		return list[0]
	}
	return r
}

func (m *model) versionRow(cx *core.Scope, id string, r source.Release, current bool) core.Node {
	colors := ui.ColorsOf(cx)
	var end core.Node = little(ui.Button{TestID: "version-" + r.Version, Text: locales.Install(cx), Variant: ui.ButtonSecondary, Disabled: func() bool { return m.busy() || m.game.Get() == nil }, OnPress: func() { m.goTo(id, r) }})
	if current {
		end = core.View{Style: core.Style{Padding: core.Edges{Right: 12}}, Children: []core.Node{text(locales.Installed(cx), buttonText, colors.Up)}}
	}
	return core.Group{
		core.View{Style: core.Style{Height: core.Pt(1)}, StyleFunc: ui.Filled(colors.Line)},
		hstack(core.Style{Gap: 14, Height: core.Pt(42)},
			core.View{Style: core.Style{Width: core.Pt(110)}, Children: []core.Node{text(version(r.Version), buttonText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Text)}},
			core.Text{Content: locales.Day(cx, r.Published.Local()), MaxLines: 1, Style: grow.Merge(typeText), StyleFunc: ui.Colored(colors.Muted)}, end),
	}
}

func (m *model) addonFacts(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	id := a.ID
	in, have := m.state.Get().Addons[id]
	r := m.latest(id)
	var facts, tools []core.Node
	fact := func(label, value string, color func() core.Color) {
		if value != "" {
			facts = append(facts, hstack(core.Style{Gap: 12},
				text(label, typeText.Merge(core.Style{FlexGrow: 1, FlexShrink: core.NoShrink}), colors.Muted),
				text(value, buttonText.Merge(core.Style{FontVariant: core.FontTabularNums, FlexShrink: core.Shrink(1)}), color)))
		}
	}
	fact(locales.ColumnInstalled(cx), version(in.Version), colors.Text)
	color := colors.Text
	if _, newer := m.update(id); newer {
		color = emberText(cx)
	}
	fact(locales.ColumnLatest(cx), version(r.Version), color)
	if !r.Published.IsZero() {
		fact(locales.Released(cx), locales.Day(cx, r.Published.Local()), colors.Text)
	}
	if r.Size > 0 {
		fact(locales.ColumnSize(cx), megabytes(r.Size), colors.Text)
	}
	owner, _, _ := strings.Cut(a.GitHub, "/")
	fact(locales.Author(cx), owner, colors.Text)
	var needs []string
	for _, id := range a.Requires {
		needs = append(needs, m.info(id).Name)
	}
	fact(locales.Needs(cx), m.list(needs), colors.Text)

	tool := func(test, title string, icon func() *core.SVG, color func() core.Color, disabled func() bool, press func()) {
		sign := colors.Muted
		if test == "uninstall" {
			sign = color
		}
		tools = append(tools, ringed(cx, -2, core.View{TestID: test, Role: core.RoleButton, Label: title, Disabled: disabled, OnPress: func(core.PressEvent) { press() },
			Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(36), Padding: core.Symmetric(0, 10), CornerRadius: 8, Cursor: core.CursorPointer, Disabled: &core.Style{Opacity: core.Alpha(.4)}},
			StyleFunc: func() core.Style { return core.Style{Hover: &core.Style{Background: colors.Hover()}} },
			Children:  []core.Node{glyph(icon, 16, sign), text(title, buttonText, color)}}))
	}
	if in.Pin != "" {
		tool("unlock", locales.Unlock(cx, version(in.Pin)), lucide.LockOpen, colors.Text, m.busy, func() { m.setPin(id, "") })
	} else if have && a.GitHub != "" && in.Version != "" {
		tool("lock", locales.Lock(cx), lucide.Lock, colors.Text, m.busy, func() { m.setPin(id, in.Version) })
	}
	if have && !in.Disabled {
		tool("reveal", locales.ShowFolder(cx), lucide.FolderOpen, colors.Text, nil, func() { m.reveal(cx, id) })
	}
	if a.GitHub != "" {
		tool("github", "GitHub", lucide.ExternalLink, colors.Text, nil, func() { cx.OpenURL("https://github.com/"+a.GitHub, nil) })
	}
	if have {
		tool("uninstall", locales.Uninstall(cx), lucide.Trash, colors.Danger, m.busy, func() { m.uninstall(id) })
	}
	return vstack(core.Style{Padding: core.Edges{Top: 28}}, vstack(core.Style{Gap: 9}, facts...), vstack(core.Style{Margin: core.Edges{Top: 24, Left: -10, Right: -10}}, tools...))
}
