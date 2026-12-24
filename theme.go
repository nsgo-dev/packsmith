package main

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
)

// The one color that asks for action, with what is written on it.
var (
	ember        = core.RGB(0xFF9E3D)
	emberHover   = core.RGB(0xFFB160)
	emberPressed = core.RGB(0xEE8B2A)
	emberInk     = core.RGB(0x241203)
)

// The type sizes. Lines are fixed so that Chinese and Latin text take the same room.
var (
	typeHero    = core.Style{FontSize: 68, LineHeight: 76, FontWeight: ui.Bold, LetterSpacingEm: -0.01}
	typeHeroLow = core.Style{FontSize: 48, LineHeight: 56, FontWeight: ui.Bold, LetterSpacingEm: -0.01}
	typeDisplay = core.Style{FontSize: 38, LineHeight: 46, FontWeight: ui.Bold, LetterSpacingEm: -0.015}
	typePage    = core.Style{FontSize: 20, LineHeight: 28, FontWeight: ui.Bold}
	typeSection = core.Style{FontSize: 17, LineHeight: 24, FontWeight: ui.Semibold}
	typeLead    = core.Style{FontSize: 15, LineHeight: 22}
	typeName    = core.Style{FontSize: 13.5, LineHeight: 20, FontWeight: ui.Semibold}
	typeText    = core.Style{FontSize: 13, LineHeight: 19}
	typeSmall   = core.Style{FontSize: 12.5, LineHeight: 18}
	typeMeta    = core.Style{FontSize: 12, LineHeight: 18, FontVariant: core.FontTabularNums}
	typeBadge   = core.Style{FontSize: 11, LineHeight: 18, FontWeight: ui.Bold, FontVariant: core.FontTabularNums}
)

// calm is the theme of every page. It is gray, so that the ember is left for the one thing to do next, and the only other colors are the addons' pictures and what a pack's drawing is about.
func calm() *core.Theme {
	t := core.DefaultTheme()
	t.Dark = palette(core.RGB(0x222327), core.RGB(0x2E2F34), inks{
		chrome: core.RGB(0x1B1C20), text: core.RGB(0xF4F4F5), soft: core.RGB(0xC2C2C9), faint: core.RGB(0xACACB4), hair: ui.White(.085), fill: ui.White(.075), fill2: ui.White(.14),
		danger: core.RGB(0xFF8272), good: core.RGB(0x4FD3AE), track: core.RGB(0x52535A), on: core.RGB(0x9A9BA4), pop: core.RGB(0x393A40)})
	t.Light = palette(core.RGB(0xF6F6F8), core.RGB(0xFFFFFF), inks{
		chrome: core.RGB(0xECECF0), text: core.RGB(0x18181B), soft: core.RGB(0x515157), faint: core.RGB(0x616168), hair: ui.Black(.09), fill: ui.Black(.055), fill2: ui.Black(.1),
		danger: core.RGB(0xA52014), good: core.RGB(0x0B7A5E), track: core.RGB(0xBDBDC3), on: core.RGB(0x45454C), pop: core.RGB(0xFFFFFF)})
	return t
}

type inks struct {
	chrome, text, soft, faint, hair, fill, fill2, danger, good, track, on, pop core.Color
}

func palette(ground, card core.Color, k inks) core.Palette {
	return core.Palette{
		Background: ground, Surface: card, SurfaceHover: k.fill, SurfacePressed: k.fill2, Border: k.hair, Text: k.text, TextMuted: k.soft,
		Accent: ember, AccentHover: emberHover, AccentPressed: emberPressed, AccentText: emberInk,
		Danger: k.danger, Warning: k.danger, Success: k.good, Selection: ember.Faded(.3), Focus: k.text.Faded(.75), Scrollbar: k.text.Faded(.3),
		// The accent fills switches and marks, which only tell a state, so it is gray.
		Colors: map[string]core.Color{
			"inset": k.chrome, "raised": k.pop, "field": k.fill, "fieldBorder": k.hair, "line": k.hair, "faint": k.faint, "accentFill": k.on,
			"light": k.text, "onLight": ground, "track": k.track, "knob": core.RGB(0xFFFFFF), "code": k.text, "info": k.text.Faded(.75), "down": k.danger,
			"pop": k.pop,
		},
	}
}

// sceneTheme is that of what is written on a scene, whose ground is not as even as a page's.
func sceneTheme() *core.Theme {
	t := calm()
	t.Dark.TextMuted, t.Light.TextMuted = core.RGB(0xDADAE0), core.RGB(0x3A3A40)
	return t
}

// either is a color for each appearance.
func either(cx *core.Scope, light, dark core.Color) core.Color {
	if cx.Dark() {
		return dark
	}
	return light
}

// themed builds children in the theme t gives, following it in place.
func themed(t func() *core.Theme, build func(cx *core.Scope) core.Node) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		cx.SetTheme(core.Untracked(cx, t))
		cx.Effect(func() { cx.SetTheme(t()) })
		return build(cx)
	})
}

// popped is the ground of what opens over the pages, which the toolkit would give the page's own color.
func popped(cx *core.Scope) func() core.Style {
	return func() core.Style { return core.Style{Background: role(cx, "pop")} }
}

// ringed shows the keyboard's focus around v, at the distance given: less than nothing where the ring would be cut off or touch a neighbour.
func ringed(cx *core.Scope, offset core.Points, v core.View) core.View {
	base := v.StyleFunc
	v.StyleFunc = func() core.Style {
		var s core.Style
		if base != nil {
			s = base()
		}
		s.FocusVisible = &core.Style{OutlineWidth: 2, OutlineOffset: offset, OutlineColor: cx.Palette().Focus}
		return s
	}
	return v
}

// toggle is the toolkit's switch with a ring for the keyboard's focus, which ui.Switch does not draw (https://github.com/nsgo-dev/nsgo/issues/5508).
func toggle(cx *core.Scope, id, label string, disabled, on func() bool, change func(bool)) core.Node {
	look := ui.NewSwitchLook(cx, on, ui.SizeDefault)
	// It is disabled while the change is made, which takes the focus away.
	ref, held := &core.Ref{}, false
	core.Watch(cx, disabled, func(off bool) {
		if !off && held {
			held = false
			cx.Post(ref.Focus)
		}
	})
	flip := func(v bool) {
		held = ref.HoldsFocus()
		change(v)
	}
	return base.Switch{Ref: ref, TestID: id, Label: label, Disabled: disabled, Checked: on, OnChange: flip, Style: core.Style{Margin: core.All(-8), Padding: core.All(8), CornerRadius: 18},
		StyleFunc: func() core.Style {
			return core.Style{FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -6, OutlineColor: cx.Palette().Focus}}
		}, TrackStyleFunc: look.Track, ThumbStyleFunc: look.Thumb}
}

// entry is a field whose focus shows as clearly as everything else's.
func entry(cx *core.Scope, in ui.Input) core.Node {
	focused, blur := core.NewSignal(cx, false), in.OnBlur
	in.OnFocus = func() { focused.Set(true) }
	in.OnBlur = func() {
		focused.Set(false)
		if blur != nil {
			blur()
		}
	}
	in.StyleFunc = func() core.Style {
		if !focused.Get() {
			return core.Style{}
		}
		c := cx.Palette().Focus
		return core.Style{BorderColor: c, Shadows: []core.BoxShadow{ui.Shadow(0, 0, 0, 1, c)}}
	}
	return in
}

func role(cx *core.Scope, name string) core.Color { return cx.Palette().Colors[name] }

// lead is the member whose picture a pack of the player's own shows large: the most vivid one.
func lead(p pack) string {
	best, most := "", -1.0
	for _, id := range p.members {
		if info, ok := catalog.InfoOf(id); ok && info.Chroma > most {
			best, most = id, info.Chroma
		}
	}
	if best == "" && len(p.members) > 0 {
		best = p.members[0]
	}
	return best
}
