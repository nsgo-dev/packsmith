package app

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
		m.show(pagePacks)
	}
}

// backLink is a translucent pill button returning to the previous page.
func (m *model) backLink(cx *core.Scope, title string) core.Node {
	colors := ui.ColorsOf(cx)
	return ringed(cx, 1, core.View{
		TestID:  "back",
		Role:    core.RoleButton,
		Label:   locales.Back(cx),
		OnPress: func(core.PressEvent) { m.back() },
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, AlignSelf: core.AlignStart,
			Gap: 6, Height: core.Pt(34), Padding: core.Edges{Left: 10, Right: 14},
			CornerRadius: 17, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
			Cursor: core.CursorPointer, BackdropFilters: []core.Filter{core.Blur(16)},
		},
		StyleFunc: func() core.Style {
			return core.Style{
				Background:  either(cx, core.RGBA(0xFFFFFF, .78), core.RGBA(0x1E1F24, .68)),
				BorderColor: colors.Line(),
				Shadows:     []core.BoxShadow{ui.Shadow(0, 2, 10, 0, ui.Black(.08))},
				Hover:       &core.Style{Background: either(cx, core.RGBA(0xFFFFFF, .96), core.RGBA(0x2E2F34, .92))},
			}
		},
		Children: []core.Node{
			glyph(lucide.ArrowLeft, 15, colors.Text),
			text(title, buttonText, colors.Text),
		},
	})
}

// pageName is what a link back to the page shown says.
func (m *model) pageName(cx *core.Scope) string {
	switch page := m.page.Get(); page {
	case pageWelcome:
		return locales.Welcome(cx)
	case pagePacks:
		return locales.Packs(cx)
	case pageBrowse:
		return locales.Library(cx)
	case pageInstalled:
		return locales.InstalledAddons(cx)
	case pageCheckup, pageBackups, pageFonts, pageHistory, pageSettings:
		return locales.Settings(cx)
	default:
		p, _ := m.pack(page)
		return p.name
	}
}

// addonPage shows the addon's key information at the top, followed by switchable Description and Release Notes tabs.
func (m *model) addonPage(cx *core.Scope, id string) core.Node {
	a := m.about(id)
	tab := core.NewSignal(cx, "overview")
	colors := ui.ColorsOf(cx)
	return ground(cx, core.Scroll{TestID: "details", Style: ui.FillRest, Children: []core.Node{
		m.addonHead(cx, a),
		core.Dynamic(func(cx *core.Scope) core.Node { return m.addonErrors(cx, a) }),
		core.View{
			Style: core.Style{FlexShrink: core.NoShrink, Borders: core.Edges{Bottom: 1}},
			StyleFunc: func() core.Style {
				return core.Style{
					Padding:      core.Edges{Top: 12, Left: leftMargin(cx), Right: margin(cx)},
					BorderColors: core.EdgeColors{Bottom: colors.Line()},
				}
			},
			Children: []core.Node{
				ui.Tabs[string]{
					TestID:   "addon-tabs",
					Variant:  ui.TabsUnderline,
					Value:    tab.Get,
					OnChange: tab.Set,
					Options: []ui.Option[string]{
						{Value: "overview", Label: locales.AddonDescription(cx), TestID: "tab-overview"},
						{Value: "notes", Label: locales.ReleaseNotes(cx), TestID: "tab-notes"},
					},
				},
			},
		},
		core.View{
			Style: core.Style{FlexShrink: core.NoShrink},
			StyleFunc: func() core.Style {
				return core.Style{Padding: core.Edges{Top: 22, Left: leftMargin(cx), Right: margin(cx), Bottom: 36}}
			},
			Children: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					if tab.Get() == "notes" {
						return m.addonReleaseNotes(cx, a)
					}
					return m.addonOverview(cx, a)
				}),
			},
		},
	}})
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

func (m *model) categoryName(cx *core.Scope, id string) string {
	for _, c := range m.catalog.Categories {
		if c.ID == id {
			return c.Name.In(language(cx))
		}
	}
	return ""
}

func (m *model) addonHead(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	metaItem := func(icon func() *core.SVG, value string) core.Node {
		return hstack(core.Style{Gap: 5}, glyph(icon, 13, colors.Faint), text(value, typeMeta, colors.Muted))
	}
	return core.View{
		Style: core.Style{FlexShrink: core.NoShrink, Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style {
			return core.Style{
				Background:   colors.Inset(),
				BorderColors: core.EdgeColors{Bottom: colors.Line()},
				Padding:      core.Edges{Top: 24 + m.room(), Left: leftMargin(cx), Right: margin(cx), Bottom: 22},
			}
		},
		Children: []core.Node{
			m.backLink(cx, m.pageName(cx)),
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 20, RowGap: 14, Margin: core.Edges{Top: 18}},
				Children: []core.Node{
					m.plinth(plinth{addon: a, height: 92, size: 64, style: core.Style{Width: core.Pt(92), Height: core.Pt(92), CornerRadius: 20, BorderCurve: core.BorderCurveContinuous}}),
					vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(260), MinWidth: core.Pt(0), Gap: 4},
						core.View{Tooltip: hint(a.Name, 16), Children: []core.Node{
							core.Text{TestID: "addon-title", ContentFunc: func() string { return m.info(a.ID).Name }, MaxLines: 1, Role: core.RoleHeader, Style: core.Style{FontSize: 28, LineHeight: 34, FontWeight: ui.Bold, LetterSpacingEm: -0.015}, StyleFunc: ui.Colored(colors.Text)},
						}},
						core.Text{Content: summary(cx, a), MaxLines: 2, Style: typeLead, StyleFunc: ui.Colored(colors.Muted)},
						core.Dynamic(func(cx *core.Scope) core.Node {
							in, have := m.state.Get().Addons[a.ID]
							r := m.latest(a.ID)
							var items []core.Node
							if owner, _, _ := strings.Cut(a.RepoFor(m.version()), "/"); owner != "" {
								items = append(items, metaItem(lucide.User, owner))
							}
							if cat := m.categoryName(cx, a.Category); cat != "" {
								items = append(items, metaItem(categoryIcon(a.Category), cat))
							}
							if have && in.Version != "" {
								items = append(items, metaItem(lucide.Check, locales.ColumnInstalled(cx)+" "+version(in.Version)))
							}
							if r.Version != "" {
								items = append(items, metaItem(lucide.Tag, version(r.Version)))
							}
							if r.Size > 0 {
								items = append(items, metaItem(lucide.HardDrive, megabytes(r.Size)))
							}
							if !r.Published.IsZero() {
								items = append(items, metaItem(lucide.Calendar, locales.Day(cx, r.Published.Local())))
							}
							return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 14, RowGap: 6, Margin: core.Edges{Top: 6}}, Children: items}
						}),
					),
					hstack(core.Style{Gap: 12, MinHeight: core.Pt(40), FlexShrink: core.NoShrink},
						m.addonAction(cx, a.ID),
						core.Show{When: func() bool { _, ok := m.state.Get().Addons[a.ID]; return ok }, Then: func(cx *core.Scope) core.Node { return m.switchOf(cx, a.ID) }},
					),
				},
			},
			core.Dynamic(func(cx *core.Scope) core.Node { return m.addonTools(cx, a) }),
		},
	}
}

func (m *model) addonTools(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	id := a.ID
	in, have := m.state.Get().Addons[id]
	var tools []core.Node
	tool := func(test, title string, icon func() *core.SVG, danger bool, disabled func() bool, press func()) {
		variant := ui.ButtonSecondary
		if danger {
			variant = ui.ButtonDanger
		}
		b := little(ui.Button{TestID: test, Text: title, Icon: icon, IconSize: 14, Variant: variant, Disabled: disabled, OnPress: press})
		if !danger {
			b.Tint = colors.Text
		}
		tools = append(tools, b)
	}
	if in.Pin != "" {
		tool("unlock", locales.Unlock(cx, version(in.Pin)), lucide.LockOpen, false, m.busy, func() { m.setPin(id, "") })
	} else if have && a.RepoFor(m.version()) != "" && in.Version != "" {
		tool("lock", locales.Lock(cx), lucide.Lock, false, m.busy, func() { m.setPin(id, in.Version) })
	}
	if have && !in.Disabled {
		tool("reveal", locales.ShowFolder(cx), lucide.FolderOpen, false, nil, func() { m.reveal(cx, id) })
	}
	if site, address := a.PageFor(m.version()); address != "" {
		tool("github", site, lucide.ExternalLink, false, nil, func() { cx.OpenURL(address, nil) })
	}
	if have {
		tool("uninstall", locales.Uninstall(cx), lucide.Trash, true, m.busy, func() { m.uninstall(id) })
	}
	if len(tools) == 0 {
		return nil
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 8, Margin: core.Edges{Top: 14}}, Children: tools}
}

func (m *model) addonErrors(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	r := m.latest(a.ID)
	var rows []core.Node
	boxed := func(id string, content string) core.Node {
		return core.View{
			Style:     core.Style{Direction: core.Row, Gap: 10, AlignItems: core.AlignCenter, Padding: core.Symmetric(11, 14), CornerRadius: 10},
			StyleFunc: ui.Filled(colors.Hover),
			Children:  []core.Node{glyph(lucide.TriangleAlert, 16, colors.Danger), core.Text{TestID: id, Content: content, Style: typeText.Merge(core.Style{FlexShrink: core.Shrink(1)})}},
		}
	}
	if err := m.failed.Get()[a.ID]; err != nil {
		rows = append(rows, boxed("addon-error", message(cx, err)))
	}
	if err := m.known()[a.ID].Err; err != nil && r.URL == "" {
		rows = append(rows, boxed("details-error", message(cx, err)))
	}
	if len(rows) == 0 {
		return nil
	}
	return core.View{
		Style: core.Style{Gap: 8, FlexShrink: core.NoShrink},
		StyleFunc: func() core.Style {
			return core.Style{Padding: core.Edges{Top: 14, Left: leftMargin(cx), Right: margin(cx)}}
		},
		Children: rows,
	}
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
		latest := func() string { return version(m.known()[id].Release.Version) }
		switch kind.Get() {
		case actionBusy:
			return hstack(core.Style{Gap: 10}, core.View{Style: core.Style{Width: core.Pt(180)}, Children: []core.Node{m.progress(cx, id)}}, m.action(cx, id))
		case actionInstall:
			return hero(ui.Button{TestID: "install-" + id, Text: locales.Install(cx), Icon: lucide.Download, Disabled: func() bool { return m.game.Get() == nil }, OnPress: func() { m.install(id) }})
		case actionUpdate:
			return hero(ui.Button{TestID: "update-" + id, TextFunc: func() string { return locales.UpdateTo(cx, latest()) }, Icon: lucide.ArrowUp, OnPress: func() { m.updateAddons([]string{id}) }})
		case actionRepair:
			return hstack(core.Style{Gap: 12}, hero(ui.Button{TestID: "repair-" + id, Text: locales.Repair(cx), Icon: lucide.Wrench, Disabled: func() bool { return m.queryOf(id).Repo == "" }, OnPress: func() { m.repair(id) }}), trouble(cx, func() string { return locales.FilesChanged(cx) }))
		}
		return hstack(core.Style{Gap: 6}, glyph(lucide.Check, 16, colors.Muted), text(locales.Installed(cx), heroText, colors.Muted))
	})
}

// addonOverview is the Description tab: author note, summary, extra technical details, and related packs.
func (m *model) addonOverview(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	var children []core.Node
	if note := a.Note.In(language(cx)); note != "" {
		children = append(children, core.View{
			Style:     core.Style{Direction: core.Row, Gap: 10, AlignItems: core.AlignCenter, Padding: core.Symmetric(12, 16), CornerRadius: 12},
			StyleFunc: ui.Filled(colors.Hover),
			Children:  []core.Node{glyph(lucide.Info, 16, colors.Muted), core.Text{TestID: "note", Content: note, Style: typeText.Merge(core.Style{FlexShrink: core.Shrink(1)})}},
		})
	}
	if desc := summary(cx, a); desc != "" {
		children = append(children, core.View{
			TestID:    "addon-overview",
			Style:     core.Style{Padding: core.Symmetric(16, 18), Gap: 6},
			StyleFunc: surface(cx),
			Children: []core.Node{
				core.Text{Content: desc, Style: typeLead, StyleFunc: ui.Colored(colors.Text)},
			},
		})
	}
	var detailRows []core.Node
	addFact := func(label, value string) {
		if value == "" {
			return
		}
		detailRows = append(detailRows, hstack(core.Style{Gap: 16, MinHeight: core.Pt(42), Padding: core.Symmetric(8, 16)},
			text(label, typeText.Merge(core.Style{Width: core.Pt(100), FlexShrink: core.NoShrink}), colors.Muted),
			core.Text{Content: value, Style: buttonText.Merge(core.Style{FontVariant: core.FontTabularNums, FlexGrow: 1, FlexShrink: core.Shrink(1)}), StyleFunc: ui.Colored(colors.Text)},
		))
	}
	var needs []string
	for _, req := range a.Requires {
		needs = append(needs, m.info(req).Name)
	}
	addFact(locales.Needs(cx), m.list(needs))
	addFact(locales.License(cx), a.License)
	folders := a.Folders
	if listed := m.latest(a.ID).Folders; len(listed) > 0 {
		folders = listed
	}
	addFact(locales.Folders(cx), strings.Join(folders, ", "))
	if len(detailRows) > 0 {
		children = append(children, list(cx, detailRows...))
	}
	if packs := m.packsOf(a.ID); len(packs) > 0 {
		var books []core.Node
		for _, p := range packs {
			books = append(books, m.bookButton(cx, p, 144))
		}
		children = append(children, vstack(core.Style{Gap: 12, Margin: core.Edges{Top: 6}},
			sectionTitle(locales.IncludedInPacks(cx)),
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 16}, Children: books},
		))
	}
	return vstack(core.Style{Gap: 16, MaxWidth: core.Pt(860)}, children...)
}

// addonReleaseNotes is the Release Notes tab: latest release changelog and version history.
func (m *model) addonReleaseNotes(cx *core.Scope, a catalog.Addon) core.Node {
	colors := ui.ColorsOf(cx)
	releases := m.versions.Get()[a.ID]
	r := m.latest(a.ID)
	var children []core.Node
	if r.Notes != "" {
		head := []core.Node{sectionTitle(locales.ReleaseNotes(cx))}
		if r.Version != "" {
			head = append(head, text(version(r.Version), typeText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Faint))
		}
		if !r.Published.IsZero() {
			head = append(head, text(locales.Day(cx, r.Published.Local()), typeText, colors.Faint))
		}
		children = append(children, core.View{
			Style:     core.Style{Padding: core.Symmetric(16, 18), Gap: 12},
			StyleFunc: surface(cx),
			Children: []core.Node{
				hstack(core.Style{Gap: 10}, head...),
				core.View{TestID: "notes", Children: []core.Node{textview.TextView{Markdown: r.Notes, Styles: notesStyles(cx)}}},
			},
		})
	} else {
		children = append(children, empty(cx, locales.NoReleaseNotes(cx)))
	}
	if len(releases) > 1 {
		in := m.state.Get().Addons[a.ID]
		var rows []core.Node
		for _, rel := range releases[:min(len(releases), 8)] {
			rows = append(rows, m.versionRow(cx, a.ID, rel, in.Version == rel.Version))
		}
		children = append(children, vstack(core.Style{Gap: 10, Margin: core.Edges{Top: 6}},
			sectionTitle(locales.Versions(cx)),
			list(cx, rows...),
		))
	}
	return vstack(core.Style{Gap: 16, MaxWidth: core.Pt(860)}, children...)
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
	r := m.known()[id].Release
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
	return hstack(core.Style{Gap: 14, Height: core.Pt(44), Padding: core.Symmetric(0, 16)},
		core.View{Style: core.Style{Width: core.Pt(110)}, Children: []core.Node{text(version(r.Version), buttonText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Text)}},
		core.Text{Content: locales.Day(cx, r.Published.Local()), MaxLines: 1, Style: grow.Merge(typeText), StyleFunc: ui.Colored(colors.Muted)},
		end,
	)
}
