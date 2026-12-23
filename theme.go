package main

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/look"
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

// themeOf colors ordinary pages in w.
func themeOf(w look.World) *core.Theme {
	t := core.DefaultTheme()
	t.Dark = palette(w.Dark, inks{
		text: core.RGB(0xF6F3F1), soft: core.RGB(0xB4AEAD), faint: core.RGB(0xA09A99), hair: ui.White(.085), fill: ui.White(.085), fill2: ui.White(.14),
		danger: core.RGB(0xFF8272), good: core.RGB(0x4FD3AE), focus: ember, track: core.RGB(0x57504F), on: core.RGB(0x2E9678), pop: core.RGB(0x2B2324)})
	t.Light = palette(w.Light, inks{
		text: core.RGB(0x1B1716), soft: core.RGB(0x554E4C), faint: core.RGB(0x645C5A), hair: core.RGBA(0x280F0A, .09), fill: core.RGBA(0x32140C, .07), fill2: core.RGBA(0x32140C, .12),
		danger: core.RGB(0xA52014), good: core.RGB(0x0B7A5E), focus: core.RGB(0xC2590A), track: core.RGB(0xA89F9C), on: core.RGB(0x0B7A5E), pop: core.RGB(0xFFFFFF)})
	return t
}

type inks struct {
	text, soft, faint, hair, fill, fill2, danger, good, focus, track, on, pop core.Color
}

func palette(s look.Shade, k inks) core.Palette {
	return core.Palette{
		Background: s.Ground, Surface: s.Card, SurfaceHover: k.fill, SurfacePressed: k.fill2, Border: k.hair, Text: k.text, TextMuted: k.soft,
		Accent: ember, AccentHover: emberHover, AccentPressed: emberPressed, AccentText: emberInk,
		Danger: k.danger, Warning: k.danger, Success: k.good, Selection: ember.Faded(.3), Focus: k.focus, Scrollbar: k.text.Faded(.3),
		// The accent fills switches and marks, which only tell a state, so it is green.
		Colors: map[string]core.Color{
			"inset": k.fill, "raised": k.pop, "field": k.fill, "fieldBorder": k.hair, "line": k.hair, "faint": k.faint, "accentFill": k.on,
			"light": k.text, "onLight": s.Ground, "track": k.track, "knob": core.RGB(0xFFFFFF), "code": k.text, "info": k.focus, "down": k.danger,
			"glow": s.Glow, "pop": k.pop,
		},
	}
}

// ink is what is written on a scene, which looks the same in both appearances.
type ink struct {
	text, soft, faint, fill, fill2 core.Color
	solid, onSolid                 core.Color // The main button.
	good                           core.Color
	panel                          core.Color // The ground of a panel over the scene, always dark.
	light                          bool       // The ink is light, as on a dark scene.
}

func lightInk(panel core.Color) ink {
	return ink{text: core.RGB(0xFFF6F0), soft: core.RGBA(0xFFF0E8, .82), faint: core.RGBA(0xFFF0E8, .72), fill: core.RGBA(0xFFEBE1, .13), fill2: core.RGBA(0xFFEBE1, .2),
		solid: core.RGB(0xFFF3EA), onSolid: core.RGB(0x2B0D12), good: core.RGB(0x6FE3C3), panel: panel, light: true}
}

// sceneInks are the built-in packs'.
var sceneInks = map[string]ink{
	"dungeon": lightInk(core.RGBA(0x18080D, .78)),
	"full":    lightInk(core.RGBA(0x05181C, .78)),
	"leveling": {text: core.RGB(0x10291F), soft: core.RGBA(0x0C281D, .84), faint: core.RGBA(0x0C281D, .78), fill: core.RGBA(0x0C281D, .09), fill2: core.RGBA(0x0C281D, .14),
		solid: core.RGB(0x10291F), onSolid: core.RGB(0xFFF9E8), good: core.RGB(0x10291F), panel: core.RGBA(0x081E16, .82)},
	"light": {text: core.RGB(0x1B1A17), soft: core.RGBA(0x1B1A17, .86), faint: core.RGBA(0x1B1A17, .8), fill: core.RGBA(0x1B1A17, .1), fill2: core.RGBA(0x1B1A17, .16),
		solid: core.RGB(0x1B1A17), onSolid: core.RGB(0xFFF9E8), good: core.RGB(0x1B1A17), panel: core.RGBA(0x1A1812, .9)},
	"healer": {text: core.RGB(0x33040F), soft: core.RGBA(0x2D030D, .94), faint: core.RGBA(0x2D030D, .92), fill: core.RGBA(0xFFECEE, .24), fill2: core.RGBA(0xFFECEE, .36),
		solid: core.RGB(0x33040F), onSolid: core.RGB(0xFFF9E8), good: core.RGB(0x33040F), panel: core.RGBA(0x300816, .84)},
}

// theme writes in k on a scene, where the main button is k's solid one.
func (k ink) theme() *core.Theme {
	t := core.DefaultTheme()
	p := palette(look.Shade{Ground: k.panel, Card: k.fill, Glow: 0}, inks{text: k.text, soft: k.soft, faint: k.faint, hair: k.fill, fill: k.fill, fill2: k.fill2, danger: core.RGB(0xFF8272), good: k.good,
		focus: k.text, track: k.fill2, on: core.RGB(0x2E9678), pop: core.RGB(0x2B2324)})
	p.Accent, p.AccentHover, p.AccentPressed, p.AccentText = k.solid, k.solid.Faded(.92), k.solid.Faded(.84), k.onSolid
	t.Dark, t.Light = p, p
	return t
}

// panelTheme writes on a panel over a scene, whose ground is dark whatever the scene is.
func panelTheme(ground core.Color) *core.Theme {
	t := themeOf(look.Worlds[""])
	t.Dark.Background = ground
	t.Light = t.Dark
	return t
}

// themed builds children in the theme t gives, following it in place.
func themed(t func() *core.Theme, build func(cx *core.Scope) core.Node) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		cx.SetTheme(core.Untracked(cx, t))
		cx.Effect(func() { cx.SetTheme(t()) })
		return build(cx)
	})
}

// emberText is the ember for text and icons, dark enough to read on light ground.
func emberText(cx *core.Scope) func() core.Color {
	return func() core.Color {
		if ui.ColorsOf(cx).Text().Dark() {
			return core.RGB(0x9A4700)
		}
		return core.RGB(0xFFB260)
	}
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

// worldOf is what a pack lends the pages: the built-in ones have their own, the player's take the color of a member.
func (m *model) worldOf(id string) look.World {
	if w, ok := look.Worlds[id]; ok {
		return w
	}
	if p, ok := m.pack(id); ok {
		return look.OwnWorld(m.packHue(p))
	}
	return look.Worlds[""]
}

func (m *model) inkOf(id string) ink {
	if k, ok := sceneInks[id]; ok {
		return k
	}
	if p, ok := m.pack(id); ok {
		return lightInk(look.OwnColors(m.packHue(p)).Panel.Faded(.8))
	}
	return lightInk(core.RGBA(0x11141A, .8))
}

// packHue is that of the member with the most vivid picture, or of the first one's letter.
func (m *model) packHue(p pack) float64 {
	hue, most := 260.0, -1.0
	for i, id := range p.members {
		if info, ok := catalog.InfoOf(id); ok && info.Chroma > most {
			hue, most = look.Hue(info.Hue), info.Chroma
		} else if i == 0 && !ok {
			hue = m.toneOfID(id).Hue
		}
	}
	return hue
}

func (m *model) toneOfID(id string) look.Tone {
	a, ok := m.catalog.Addon(id)
	if !ok {
		a.ID = id
	}
	return m.toneOf(a)
}

// toneOf is the color of an addon's picture, or of its letter.
func (m *model) toneOf(a catalog.Addon) look.Tone {
	if info, ok := catalog.InfoOf(a.ID); ok {
		return look.Tone{Hue: look.Hue(info.Hue), Amount: min(1, info.Chroma/.06)}
	}
	return look.Tone{Hue: look.LetterHue(categoryHue(a.Category), a.ID), Amount: 1}
}
