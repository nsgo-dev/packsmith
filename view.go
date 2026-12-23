package main

import (
	"strconv"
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

func (m *model) view(cx *core.Scope) core.Node {
	return ui.PlainShell{Title: "Packsmith", Content: []core.Node{
		core.Show{When: func() bool { return m.game.Get() != nil }, Then: m.main, Else: m.missing},
	}}
}

// missing asks where the game is.
func (m *model) missing(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 16, Padding: core.All(24)}, Children: []core.Node{
		core.Text{TestID: "missing", ContentFunc: func() string { return locales.GameMissing(cx) }, Style: ui.TypeTitle},
		ui.Button{TestID: "choose", TextFunc: func() string { return locales.ChooseFolder(cx) }, OnPress: m.choose},
		m.notice(cx),
	}}
}

func (m *model) main(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	confirm := core.NewSignal(cx, false)
	busy := func() bool { return m.job.Get().active }
	var cards []core.Node
	for _, p := range m.catalog.Packs {
		cards = append(cards, m.card(cx, p))
	}
	return core.Scroll{Style: ui.FillRest, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(24), Gap: 16}, Children: []core.Node{
			hstack(core.Style{Gap: 8},
				core.Text{TestID: "dir", ContentFunc: func() string {
					if c := m.game.Get(); c != nil {
						return c.Dir
					}
					return ""
				}, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1}), StyleFunc: ui.Colored(colors.Muted)},
				ui.Button{TestID: "change", TextFunc: func() string { return locales.ChangeFolder(cx) }, Variant: ui.ButtonGhost, Disabled: busy, OnPress: m.choose},
			),
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStretch, Gap: 16}, Children: cards},
			m.notice(cx),
			core.Show{When: m.canUndo.Get, Then: func(cx *core.Scope) core.Node {
				return ui.Button{TestID: "undo", TextFunc: func() string { return locales.Undo(cx) }, Icon: lucide.Undo2, Variant: ui.ButtonGhost,
					Style: core.Style{AlignSelf: core.AlignStart}, Disabled: busy, OnPress: func() { confirm.Set(true) }}
			}},
			m.undoDialog(cx, confirm),
		}},
	}}
}

// card is a pack: its addons with their newest versions, and what can be done with it.
func (m *model) card(cx *core.Scope, p catalog.Pack) core.Node {
	colors := ui.ColorsOf(cx)
	mine := func() bool { return m.job.Get().pack == p.ID }
	rows := []core.Node{core.Text{ContentFunc: func() string { return p.Name.In(language(cx)) }, Role: core.RoleHeader, Style: ui.TypeTitle}}
	for _, a := range m.catalog.AddonsOf(p) {
		rows = append(rows, vstack(core.Style{},
			hstack(core.Style{Gap: 8},
				core.Text{Content: a.Name, Style: ui.TypeLabel.Merge(core.Style{FlexGrow: 1})},
				core.Text{ContentFunc: func() string { return shortVersion(m.latest.Get()[a.ID].Version) }, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Faint)},
			),
			core.Text{ContentFunc: func() string { return a.Summary.In(language(cx)) }, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		))
	}
	rows = append(rows, core.View{Style: core.Style{FlexGrow: 1}}, core.Show{When: mine,
		Then: func(cx *core.Scope) core.Node { return m.progress(cx) },
		Else: func(cx *core.Scope) core.Node {
			return ui.Button{TestID: "install-" + p.ID, Style: core.Style{Width: core.Pct(100)}, OnPress: func() { m.install(p) },
				Disabled: func() bool { return m.job.Get().active || m.latest.Get() == nil || m.status(p) == current },
				TextFunc: func() string {
					switch m.status(p) {
					case outdated:
						return locales.Update(cx)
					case current:
						return locales.UpToDate(cx)
					case other:
						return locales.SwitchPack(cx)
					}
					return locales.Install(cx)
				}}
		},
	})
	return core.View{TestID: "pack-" + p.ID, Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Padding: core.All(16), Gap: 12, CornerRadius: 12, BorderWidth: 1},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Surface(), BorderColor: colors.Border()} }, Children: rows}
}

func (m *model) progress(cx *core.Scope) core.Node {
	label := func() string {
		if share := m.job.Get().share; share < 1 {
			return locales.Downloading(cx, strconv.Itoa(int(share*100)))
		}
		return locales.Installing(cx)
	}
	return hstack(core.Style{Gap: 12, MinHeight: core.Pt(32)},
		vstack(core.Style{FlexGrow: 1, Gap: 6},
			core.Text{TestID: "progress", ContentFunc: label, Style: ui.TypeCaption},
			ui.Progress{LabelFunc: label, Value: func() float32 { return float32(m.job.Get().share * 100) }},
		),
		// Moving the folders takes a moment and must not stop halfway, so only the download can be cancelled.
		core.Show{When: func() bool { return m.job.Get().share < 1 }, Then: func(cx *core.Scope) core.Node {
			return ui.Button{TestID: "cancel", TextFunc: func() string { return locales.Cancel(cx) }, Variant: ui.ButtonGhost, OnPress: func() { m.stop() }}
		}},
	)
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

func hstack(style core.Style, children ...core.Node) core.Node {
	style.Direction, style.AlignItems = core.Row, core.AlignCenter
	return core.View{Style: style, Children: children}
}

func vstack(style core.Style, children ...core.Node) core.Node {
	return core.View{Style: style, Children: children}
}
