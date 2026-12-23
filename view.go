package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/packs"
	"github.com/nsgo-dev/packsmith/locales"
)

// language is the catalog's tag for the language the app shows.
func language(cx *core.Scope) string {
	if strings.HasPrefix(cx.Env().Locale(), "zh") {
		return "zh-Hans"
	}
	return "en"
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

func (m *model) undoDialog(cx *core.Scope, open *core.Signal[bool]) core.Node {
	return ui.AlertDialog{Open: open.Get, OnOpenChange: func(o bool, _ base.Reason) { open.Set(o) }, StyleFunc: popped(cx),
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
