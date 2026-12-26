package app

import (
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/locales"
)

// packPage is a pack: its scene with what can be done with it, its addons, and what it would turn off.
func (m *model) packPage(cx *core.Scope, id string) core.Node {
	p, ok := m.pack(id)
	if !ok {
		return core.View{}
	}
	height := func() core.Points {
		if narrow(cx) {
			return 284
		}
		return 368
	}
	var members core.Node
	n := len(p.members)
	if n > 5 {
		var cards []core.Node
		for _, id := range p.members {
			cards = append(cards, m.addonCard(cx, id))
		}
		members = grid(func() core.GridTracks {
			if narrow(cx) {
				return columns(2)
			}
			return columns(3)
		}, 10, cards...)
	} else {
		var cards []core.Node
		for _, id := range p.members {
			cards = append(cards, m.memberCard(cx, id))
		}
		members = grid(func() core.GridTracks {
			if narrow(cx) {
				return columns(3)
			}
			return columns(max(3, n))
		}, 14, cards...)
	}
	return m.scenePage("page", height, core.View{Style: ui.FillRest, Children: []core.Node{m.scene(p), m.packCopy(p)}},
		core.View{Style: core.Style{Gap: 18, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
			return core.Style{Padding: core.Edges{Top: 20, Bottom: 32, Left: leftMargin(cx), Right: margin(cx)}}
		}, Children: []core.Node{members, m.leftOut(cx, p), m.turnedOffBy(cx, p)}})
}

func (m *model) packCopy(p pack) core.Node {
	return themed(sceneTheme, func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		round := func(b ui.Button) ui.Button {
			b.Variant, b.IconSize = ui.ButtonSecondary, 17
			b.Style = core.Style{Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 10}
			return b
		}
		menu := []core.Node{ui.MenuItem{TestID: "export-pack", Text: locales.SaveToFile(cx), Icon: lucide.Download, OnSelect: func() { m.exportPack(p) }}}
		if p.mine {
			menu = append(menu,
				ui.MenuItem{TestID: "rename-pack", Text: locales.RenamePack(cx), Icon: lucide.Pencil, OnSelect: func() { m.renameSheet(p) }},
				ui.MenuSeparator{},
				ui.MenuItem{TestID: "remove-pack", Text: locales.DeletePack(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { m.deletePack(p) }})
		}
		info := []core.Node{heroTitle(cx, p.name)}
		if p.summary != "" {
			info = append(info, core.Text{Content: p.summary, MaxLines: 2, Style: typeLead.Merge(core.Style{Margin: core.Edges{Top: 6}}), StyleFunc: ui.Colored(colors.Muted)})
		}
		info = append(info, core.Text{TestID: "pack-info", ContentFunc: func() string {
			var size int64
			for _, id := range p.members {
				r := m.known()[id].Release
				if r.URL == "" {
					return locales.CountAddons(cx, len(p.members))
				}
				size += r.Size
			}
			return locales.PackInfo(cx, len(p.members), megabytes(size))
		}, MaxLines: 1, Style: buttonText.Merge(core.Style{FontVariant: core.FontTabularNums, Margin: core.Edges{Top: 10}}), StyleFunc: ui.Colored(colors.Text)})

		actions := hstack(core.Style{Gap: 8, FlexShrink: core.NoShrink},
			m.packAction(cx, p),
			round(ui.Button{TestID: "share", Icon: lucide.Share2, Label: locales.CopyCode(cx), OnPress: func() { m.sharePack(p) }}),
			// The menu opens over the scene but looks as everywhere.
			themed(calm, func(cx *core.Scope) core.Node {
				b := round(ui.Button{Icon: lucide.Ellipsis, Label: locales.More(cx)})
				b.Tint = ui.ColorsOf(cx).Text
				b.Variant = ui.ButtonGhost
				return core.View{Style: core.Style{CornerRadius: 10}, StyleFunc: ui.Filled(ui.ColorsOf(cx).Hover), Children: []core.Node{ui.Menu{TestID: "pack-menu", Trigger: b, Children: menu}}}
			}),
		)

		return core.View{
			Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), JustifyContent: core.JustifySpaceBetween},
			StyleFunc: func() core.Style {
				pad := core.Edges{Top: 24 + m.room(), Bottom: 28, Left: leftMargin(cx), Right: margin(cx)}
				if narrow(cx) {
					pad.Top, pad.Bottom = 18+m.room(), 20
				}
				return core.Style{Padding: pad}
			},
			Children: []core.Node{
				m.backLink(cx, locales.Packs(cx)),
				core.View{
					Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignEnd, JustifyContent: core.JustifySpaceBetween, Gap: 20, RowGap: 14},
					Children: []core.Node{
						vstack(core.Style{FlexGrow: 1, FlexBasis: core.Pt(260), MinWidth: core.Pt(0), MaxWidth: core.Pt(560)}, info...),
						actions,
					},
				},
			},
		}
	})
}

// packAction installs or updates the pack, or says that it is in use.
func (m *model) packAction(cx *core.Scope, p pack) core.Node {
	status := core.NewMemo(cx, func() packStatus { return m.status(p) })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		busy := func() bool {
			return slices.ContainsFunc(p.members, func(id string) bool { _, ok := m.tasks.Get()[id]; return ok })
		}
		switch status.Get() {
		case current:
			return core.View{TestID: "current-" + p.id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, Height: core.Pt(40), Margin: core.Edges{Right: 8}}, Children: []core.Node{
				glyph(lucide.Check, 16, colors.Text), text(locales.InUse(cx), heroText, colors.Text)}}
		case outdated:
			return hero(ui.Button{TestID: "pack-" + p.id, Text: locales.Update(cx), Icon: lucide.ArrowUp, Style: core.Style{MinWidth: core.Pt(96)}, Busy: busy, OnPress: func() {
				var newer []string
				for _, id := range p.members {
					if _, ok := m.update(id); ok {
						newer = append(newer, id)
					}
				}
				m.updateAddons(newer)
			}})
		}
		ready := func() bool { return m.game.Get() != nil && len(p.members) > 0 && (!m.busy() || busy()) }
		text, inUse := locales.InstallPack(cx), m.state.Get().ActivePack
		other := inUse != "" && inUse != p.id
		if other {
			text = locales.SwitchPack(cx)
		}
		install := hero(ui.Button{TestID: "pack-" + p.id, Text: text, Icon: lucide.Download, Style: core.Style{MinWidth: core.Pt(96)}, Busy: busy, Disabled: func() bool { return !ready() }, OnPress: func() { m.requestPack(p) }})
		if !other {
			return install
		}
		return core.Group{install, core.Show{When: func() bool { absent, off := m.missing(p); return len(absent)+len(off) > 0 }, Then: func(cx *core.Scope) core.Node {
			return hero(ui.Button{TestID: "add-pack", Text: locales.AddPack(cx), Icon: lucide.Plus, Variant: ui.ButtonSecondary, Disabled: func() bool { return !ready() || busy() }, OnPress: func() { m.addPack(p) }})
		}}}
	})
}

// memberCard is an addon of a small pack.
func (m *model) memberCard(cx *core.Scope, id string) core.Node {
	a, colors := m.about(id), ui.ColorsOf(cx)
	const high = 146
	// Only Chinese says it in one line.
	lines := core.Points(34)
	if language(cx) != "en" {
		lines = 18
	}
	return ui.ContextMenu{Trigger: ringed(cx, 2, core.View{TestID: "addon-" + id, Role: core.RoleButton, Label: a.Name, Tooltip: hint(a.Name, 14), OnPress: func(core.PressEvent) { m.showAddon(id) }, Style: core.Style{MinWidth: core.Pt(0), Cursor: core.CursorPointer}, StyleFunc: pressable(cx), Children: []core.Node{
		m.plinth(plinth{addon: a, height: 112, size: 72, style: core.Style{Height: core.Pt(high), CornerRadii: core.Corners{TopLeft: 12, TopRight: 12}}}),
		vstack(core.Style{Padding: core.Edges{Top: 13, Left: 14, Right: 14, Bottom: 12}},
			text(a.Name, typeName.Merge(core.Style{FontSize: 14}), colors.Text),
			core.View{Style: core.Style{MinHeight: core.Pt(lines), Margin: core.Edges{Top: 2}}, Children: []core.Node{m.line(cx, id, func(cx *core.Scope) core.Node {
				return core.Text{Content: summary(cx, a), MaxLines: 2, Style: typeSmall.Merge(core.Style{LineHeight: 17}), StyleFunc: ui.Colored(colors.Muted)}
			})}},
			hstack(core.Style{Gap: 8, Margin: core.Edges{Top: 12}},
				core.Show{When: func() bool { _, ok := m.state.Get().Addons[id]; return ok }, Then: func(cx *core.Scope) core.Node {
					return core.Show{When: func() bool { _, ok := m.update(id); return ok }, Then: func(cx *core.Scope) core.Node { return m.versionLine(cx, id) }, Else: func(cx *core.Scope) core.Node {
						return hstack(core.Style{Gap: 4}, glyph(lucide.Check, 13, colors.Faint), text(locales.Installed(cx), typeMeta, colors.Faint))
					}}
				}, Else: func(*core.Scope) core.Node {
					return textFunc(func() string { return version(m.known()[id].Release.Version) }, typeMeta.Merge(core.Style{FlexShrink: core.Shrink(1)}), colors.Faint)
				}}, spacer(),
				textFunc(func() string {
					if t, ok := m.tasks.Get()[id]; ok {
						return strconv.Itoa(int(t.share*100)) + "%"
					}
					if n := m.known()[id].Release.Size; n > 0 {
						return megabytes(n)
					}
					return ""
				}, typeMeta.Merge(core.Style{FlexShrink: core.NoShrink}), colors.Faint))),
		// The pack installs its addons together, so one only needs its own button while it loads, after it failed, or later on.
		core.Show{When: func() bool {
			next := m.next(id)
			return next != actionInstalled && (next != actionInstall || m.failed.Get()[id] != nil)
		}, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(10), Right: core.Pt(10), CornerRadius: 8}, StyleFunc: ui.Filled(colors.Surface), Children: []core.Node{m.action(cx, id)}}
		}},
	}}), Children: m.addonMenu(cx, id)}
}

// leftOut says how many addons of the pack the version of the game that shows does without.
func (m *model) leftOut(cx *core.Scope, p pack) core.Node {
	n := len(p.all) - len(p.members)
	if n == 0 {
		return nil
	}
	return core.Text{TestID: "left-out", Content: locales.PackLeftOut(cx, n, gameName(cx, m.version())), Style: typeText, StyleFunc: ui.Colored(ui.ColorsOf(cx).Muted)}
}

// turnedOffBy lists the addons of the pack in use that this one does without.
func (m *model) turnedOffBy(cx *core.Scope, p pack) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		state := m.state.Get()
		if state.ActivePack == "" || state.ActivePack == p.id {
			return nil
		}
		other, _ := m.pack(state.ActivePack)
		cells := []core.Node{text(locales.WillTurnOff(cx), buttonText, colors.Text)}
		for _, id := range other.members {
			if in, ok := state.Addons[id]; ok && !in.Disabled && !slices.Contains(p.members, id) {
				a := m.info(id)
				cells = append(cells, hstack(core.Style{Gap: 8}, m.plinth(plinth{addon: a, height: 24, style: core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6}}), text(a.Name, typeText, colors.Muted)))
			}
		}
		if len(cells) == 1 {
			return nil
		}
		return core.View{TestID: "turned-off", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 20, RowGap: 10}, Children: cells}
	})
}
