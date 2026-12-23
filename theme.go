package main

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/houko/packsmith/internal/catalog"
)

const ink = 0x0D1118

// neutral is the accent outside the packs' cards.
var neutral = core.RGB(0xE8ECF3)

// theme is the app's dark look with accent on its buttons, whose text is dark because every accent is light.
func theme(accent core.Color) *core.Theme {
	t := core.DefaultTheme()
	d := &t.Dark
	d.Background, d.Surface, d.Border = core.RGB(ink), core.RGB(0x161C27), core.RGB(0x273041)
	d.Text, d.TextMuted = core.RGB(0xEEF1F6), core.RGB(0x9AA5B8)
	d.Accent, d.AccentHover, d.AccentPressed, d.AccentText = accent, accent.Faded(0.9), accent.Faded(0.8), core.RGB(ink)
	d.SetColor("accentFill", accent)
	t.Radius = 10
	return t
}

// tintOf is the pack's color, whose form the catalog has checked.
func tintOf(p catalog.Pack) core.Color {
	n, err := strconv.ParseUint(p.Tint[1:], 16, 32)
	if err != nil {
		return neutral
	}
	return core.RGB(uint32(n))
}
