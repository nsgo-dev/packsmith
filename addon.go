package main

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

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
	return ground(cx, core.Scroll{TestID: "details", Style: ui.FillRest, OnScroll: func(e core.ScrollEvent) { m.addonPassed.Set(e.Offset.Y > 8) }, Children: []core.Node{
		m.addonHead(cx, a),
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
		}}}})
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

func (m *model) addonHead(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 28, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
		return core.Style{Padding: core.Edges{Left: margin(cx), Right: margin(cx), Top: navHeight + 16 + m.room()}}
	}, Children: []core.Node{
		m.plinth(plinth{addon: a, height: 140, size: 96, style: core.Style{Width: core.Pt(140), Height: core.Pt(140), CornerRadius: 24, BorderCurve: core.BorderCurveContinuous}}),
		vstack(grow,
			m.backLink(cx, m.pageName(cx)),
			core.View{Tooltip: hint(a.Name, 16), Children: []core.Node{core.Text{TestID: "addon-title", ContentFunc: func() string { return m.info(a.ID).Name }, MaxLines: 1, Role: core.RoleHeader, Style: typeDisplay, StyleFunc: ui.Colored(colors.Text)}}},
			core.Text{Content: summary(cx, a), MaxLines: 1, Style: typeLead.Merge(core.Style{Margin: core.Edges{Top: 2, Bottom: 14}}), StyleFunc: ui.Colored(colors.Muted)},
			hstack(core.Style{Gap: 14, MinHeight: core.Pt(40)}, m.addonAction(cx, a.ID), core.Show{When: func() bool { _, ok := m.state.Get().Addons[a.ID]; return ok }, Then: func(cx *core.Scope) core.Node { return m.switchOf(cx, a.ID) }}),
		),
	}}
}

// switchOf turns an installed addon on and off.
func (m *model) switchOf(cx *core.Scope, id string) core.Node {
	return toggle(cx, "switch-"+id, m.about(id).Name, m.busy, func() bool { return !m.state.Get().Addons[id].Disabled }, func(on bool) { m.setEnabled(id, on) })
}

// addonAction is the main button of an addon's page.
func (m *model) addonAction(cx *core.Scope, id string) core.Node {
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
		return hstack(core.Style{Gap: 6}, glyph(lucide.Check, 16, colors.Muted), text(locales.Installed(cx), heroText, colors.Muted))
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
		children = append(children, boxed("note", lucide.Info, colors.Muted, note))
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
		end = core.View{Style: core.Style{Padding: core.Edges{Right: 12}}, Children: []core.Node{text(locales.Installed(cx), buttonText, colors.Muted)}}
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
	fact(locales.ColumnLatest(cx), version(r.Version), colors.Text)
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
