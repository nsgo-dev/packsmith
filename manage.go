package main

import (
	"context"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/internal/look"
	"github.com/houko/packsmith/locales"
)

// managePage puts a section's cover and the spines of all four beside the section.
func (m *model) managePage(cx *core.Scope, page string) core.Node {
	sections := []struct {
		page, id string
		title    string
		icon     func() *core.SVG
		hue      float64
	}{
		{pageCheckup, "checkup", locales.Checkup(cx), lucide.Stethoscope, 55}, {pageBackups, "backups", locales.SettingsBackups(cx), lucide.Archive, 205},
		{pageHistory, "history", locales.History(cx), lucide.Clock, 150}, {pageSettings, "settings", locales.Settings(cx), lucide.Settings, 295},
	}
	colors := ui.ColorsOf(cx)
	var spines []core.Node
	var stand core.Node
	for _, s := range sections {
		on := s.page == page
		if on {
			stand = core.Dynamic(func(cx *core.Scope) core.Node {
				return book(cx, drawing(look.Cover(s.id)), s.title, coverInks[s.id], standWidth(cx))
			})
		}
		color := colors.Muted
		if on {
			color = colors.Text
		}
		sign := func() core.Color { return look.CategorySign(s.hue, cx.Dark()) }
		cells := []core.Node{
			core.View{Style: at(0, 0, 4, 44), StyleFunc: ui.Filled(sign)},
			glyph(s.icon, 18, sign), core.Text{Content: s.title, MaxLines: 1, Style: grow.Merge(heroText), StyleFunc: ui.Colored(color)},
		}
		if s.page == pageCheckup {
			cells = append(cells, core.Show{When: func() bool { return len(m.findings()) > 0 }, Then: func(*core.Scope) core.Node {
				return pill("problem-count", func() int { return len(m.findings()) }, badgeRed)
			}})
		}
		spines = append(spines, ringed(cx, 2, core.View{TestID: "nav-" + s.id, Role: core.RoleButton, Label: s.title, Selected: func() bool { return on }, OnPress: func(core.PressEvent) { m.show(s.page) },
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Height: core.Pt(44), Padding: core.Edges{Left: 20, Right: 14}, Overflow: core.Hidden, CornerRadii: core.Corners{TopLeft: 4, TopRight: 9, BottomRight: 9, BottomLeft: 4}, Cursor: core.CursorPointer},
			StyleFunc: func() core.Style {
				if on {
					return core.Style{Background: colors.Pressed()}
				}
				return core.Style{Background: colors.Hover(), Hover: &core.Style{Background: colors.Pressed()}}
			}, Children: cells}))
	}
	var body []core.Node
	switch page {
	case pageCheckup:
		body = m.checkupPage(cx)
	case pageBackups:
		body = m.backupsPage(cx)
	case pageHistory:
		body = m.historyPage(cx)
	case pageSettings:
		body = m.settingsPage(cx)
	}
	return m.twoColumns(cx, vstack(core.Style{Gap: 18}, stand, vstack(core.Style{Gap: 6}, spines...)), body...)
}

func (m *model) checkupPage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	checks := []struct {
		check check
		id    string
		title string
		icon  func() *core.SVG
	}{
		{checkBanned, "banned", locales.CheckBanned(cx), lucide.Ban}, {checkFiles, "files", locales.CheckFiles(cx), lucide.FileCheck}, {checkNeeds, "needs", locales.CheckNeeds(cx), lucide.Link2},
		{checkPlace, "place", locales.CheckPlace(cx), lucide.FolderTree}, {checkGame, "game", locales.CheckGame(cx), lucide.Gamepad2}, {checkRivals, "rivals", locales.CheckRivals(cx), lucide.Copy},
		{checkSettings, "settings", locales.CheckSettings(cx), lucide.FileCog},
	}
	const all = -1
	only := core.NewSignal(cx, all)
	counts := core.NewMemo(cx, func() [checkSettings + 1]int {
		var n [checkSettings + 1]int
		for _, f := range m.findings() {
			n[f.check]++
		}
		return n
	})
	count := func(c check) int { return counts.Get()[c] }
	var tiles []core.Node
	for _, c := range checks {
		bad := func() bool { return count(c.check) > 0 }
		tiles = append(tiles, ringed(cx, 2, core.View{TestID: "check-" + c.id, Role: core.RoleButton, Label: c.title, Disabled: func() bool { return !bad() }, Selected: func() bool { return only.Get() == int(c.check) },
			OnPress: func(core.PressEvent) {
				if only.GetUntracked() == int(c.check) {
					only.Set(all)
				} else {
					only.Set(int(c.check))
				}
			},
			Style: core.Style{Height: core.Pt(72), CornerRadius: 10, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1.5, Padding: core.Edges{Top: 10, Bottom: 8, Left: 11, Right: 10}, JustifyContent: core.JustifySpaceBetween, MinWidth: core.Pt(0)},
			StyleFunc: func() core.Style {
				s := core.Style{Background: colors.Hover(), BorderColor: colors.Danger().Faded(0)}
				if bad() {
					s.Background, s.Cursor = colors.Danger().Faded(.15), core.CursorPointer
					s.Hover = &core.Style{Background: colors.Danger().Faded(.24)}
				}
				if only.Get() == int(c.check) && bad() {
					s.BorderColor = colors.Danger()
				}
				return s
			}, Children: []core.Node{
				core.Show{When: bad, Then: func(*core.Scope) core.Node {
					return hstack(core.Style{JustifyContent: core.JustifySpaceBetween}, glyph(c.icon, 18, colors.Danger), textFunc(func() string { return strconv.Itoa(count(c.check)) }, heroText.Merge(core.Style{FontWeight: ui.Bold}), colors.Danger))
				}, Else: func(*core.Scope) core.Node {
					return hstack(core.Style{JustifyContent: core.JustifySpaceBetween}, glyph(c.icon, 18, colors.Muted), glyph(lucide.Check, 15, colors.Up))
				}},
				text(c.title, buttonText, colors.Text),
			}}))
	}
	return []core.Node{
		header(pageTitle(func() string {
			if n := len(m.findings()); n > 0 {
				return locales.Problems(cx, n)
			}
			return locales.NoProblems(cx)
		}), spacer(), textFunc(func() string {
			if at := m.readAt.Get(); !at.IsZero() {
				return locales.CheckedAt(cx, at.Local())
			}
			return ""
		}, typeText.Merge(core.Style{FontVariant: core.FontTabularNums, Margin: core.Edges{Right: 4}}), colors.Faint), big(ui.Button{TestID: "recheck", Text: locales.CheckAgain(cx), Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: func() {
			m.do(func(context.Context) error { return nil }, func() {
				if len(m.findings()) == 0 {
					m.say(locales.NoProblems(cx))
				}
			})
		}})),
		grid(func() core.GridTracks {
			if narrow(cx) {
				return columns(4)
			}
			return columns(7)
		}, 8, tiles...),
		core.Dynamic(func(cx *core.Scope) core.Node {
			var rows []core.Node
			which := only.Get()
			if which != all && count(check(which)) == 0 {
				which = all
			}
			for _, f := range m.findings() {
				if which == all || f.check == check(which) {
					rows = append(rows, m.findingRow(cx, f))
				}
			}
			return vstack(core.Style{Gap: 10, Margin: core.Edges{Top: 18}}, rows...)
		}),
	}
}

func (m *model) findingRow(cx *core.Scope, f finding) core.Node {
	const high = 84
	colors := ui.ColorsOf(cx)
	a := stranger(f.title)
	if f.addon != "" {
		a = m.info(f.addon)
	}
	cells := []core.Node{
		m.plinth(plinth{addon: a, height: high, style: core.Style{Width: core.Pt(high), Height: core.Pt(high), CornerRadii: cardCorners}}),
		name(cx, f.title, core.Text{Content: f.text, MaxLines: 2, Style: typeSmall, StyleFunc: ui.Colored(colors.Muted)}),
	}
	if f.fix != "" {
		b := ui.Button{TestID: "fix-" + f.id, Text: f.fix, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: f.run}
		if f.severe {
			b.Variant = ui.ButtonDanger
		}
		cells = append(cells, big(b))
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, Height: core.Pt(high), Padding: core.Edges{Right: 16}}, StyleFunc: surface(cx), Children: cells}
}

// backupsPage lists the copies of the game's settings.
func (m *model) backupsPage(cx *core.Scope) []core.Node {
	type reason struct {
		text string
		icon func() *core.SVG
	}
	reasons := map[string]reason{client.ReasonChange: {locales.ReasonChange(cx), lucide.RefreshCw}, client.ReasonRestore: {locales.ReasonRestore(cx), lucide.ListRestart}, client.ReasonCopy: {locales.ReasonCopy(cx), lucide.Users},
		client.ReasonImport: {locales.ReasonImport(cx), lucide.Upload}, reasonQuit: {locales.ReasonQuit(cx), lucide.LogOut}, "": {locales.ReasonManual(cx), lucide.Hand}}
	return []core.Node{
		header(core.Show{When: func() bool { return len(m.snapshots.Get()) > 0 }, Then: func(cx *core.Scope) core.Node {
			return pageTitle(func() string { return locales.BackupCount(cx, len(m.snapshots.Get())) })
		}}, spacer(),
			more(cx, "backups-menu",
				ui.MenuItem{TestID: "copy-settings", Text: locales.CopySettings(cx), Icon: lucide.Users, OnSelect: m.copySheet},
				ui.MenuItem{TestID: "import-settings", Text: locales.ImportSettings(cx), Icon: lucide.Upload, Disabled: m.busy, OnSelect: m.importSettings}),
			big(ui.Button{TestID: "back-up", Text: locales.BackUpNow(cx), Icon: lucide.Archive, Disabled: m.busy, OnPress: m.backUpNow})),
		core.Dynamic(func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			all := m.snapshots.Get()
			if len(all) == 0 {
				return empty(cx, locales.NoBackups(cx))
			}
			var rows []core.Node
			for i, s := range all {
				why, ok := reasons[s.Reason]
				if !ok {
					why = reasons[""]
				}
				n := strconv.Itoa(i)
				rows = append(rows, row(62, glyph(why.icon, 18, colors.Muted), name(cx, locales.InstallTime(cx, s.Time.Local()), text(why.text, typeSmall, colors.Muted)),
					text(megabytes(s.Bytes), typeText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Faint),
					little(ui.Button{TestID: "restore-" + n, Text: locales.RestoreMore(cx), Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: func() { m.restoreSheet(s) }}),
					more(cx, "backup-menu-"+n,
						ui.MenuItem{TestID: "export-settings", Text: locales.SaveToFile(cx), Icon: lucide.Download, OnSelect: func() { m.exportSettings(s.ID) }},
						ui.MenuSeparator{},
						ui.MenuItem{TestID: "delete-settings", Text: locales.DeleteMore(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, Disabled: m.busy, OnSelect: func() { m.deleteSnapshot(s) }})))
			}
			return list(cx, rows...)
		}),
	}
}

// historyPage lists what changed, the last change still in place with a way to undo it.
func (m *model) historyPage(cx *core.Scope) []core.Node {
	confirm := core.NewSignal(cx, false)
	return []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			entries := m.history.Get()
			if len(entries) == 0 {
				return empty(cx, locales.NoHistory(cx))
			}
			last := slices.IndexFunc(entries, func(e client.Entry) bool { return !e.Undone })
			var rows []core.Node
			for i, e := range entries {
				cells := []core.Node{m.historyPicture(cx, e), name(cx, m.kindTitle(e.Kind, e.Label), text(locales.InstallTime(cx, e.Time.Local()), typeSmall, colors.Muted))}
				switch {
				case e.Undone:
					cells = append(cells, text(locales.Undone(cx), typeText, colors.Faint))
				case i == last:
					cells = append(cells, little(ui.Button{TestID: "undo", Text: locales.Undo(cx), Icon: lucide.Undo2, IconSize: 15, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: func() { confirm.Set(true) }}))
				}
				rows = append(rows, row(62, cells...))
			}
			return list(cx, rows...)
		}),
		m.undoDialog(cx, confirm),
	}
}

// historyPicture is what a change was about: an addon, a pack, or several addons at once.
func (m *model) historyPicture(cx *core.Scope, e client.Entry) core.Node {
	const size = 40
	box := core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 10, BorderCurve: core.BorderCurveContinuous}
	if e.Kind == client.KindPack {
		for _, p := range m.allPacks() {
			if data := look.Cover(p.id); p.name == e.Label && data != nil {
				return core.View{Style: box.Merge(core.Style{CornerRadius: 0, CornerRadii: core.Corners{TopLeft: 3, TopRight: 8, BottomRight: 8, BottomLeft: 3}, Overflow: core.Hidden}), Children: []core.Node{drawing(data)}}
			}
		}
	}
	if i := slices.IndexFunc(m.catalog.Addons, func(a catalog.Addon) bool { return a.Name == e.Label }); i >= 0 {
		return m.plinth(plinth{addon: m.catalog.Addons[i], height: size, style: box})
	}
	icon := lucide.Layers
	if e.Kind == client.KindPack {
		icon = lucide.Package
	}
	colors := ui.ColorsOf(cx)
	return core.View{Style: box.Merge(center), StyleFunc: ui.Filled(colors.Hover), Children: []core.Node{glyph(icon, 18, colors.Muted)}}
}
