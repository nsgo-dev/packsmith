// Package look computes the app's colors and holds its artwork. Colors are chosen in OKLCH, where equal steps look equal, so that what is drawn for one hue works for every other.
package look

import (
	"embed"
	"math"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// LCH is the color of lightness l, chroma c and hue h in degrees. Chroma is lowered until the screen can show it.
func LCH(l, c, h float64) core.Color {
	sin, cos := math.Sincos(h * math.Pi / 180)
	for {
		rgb := linear(l, c*cos, c*sin)
		if c <= 0 || rgb.shown() {
			return rgb.color()
		}
		c = max(0, c-0.002)
	}
}

type linearRGB [3]float64

func linear(l, a, b float64) linearRGB {
	cube := func(v float64) float64 { return v * v * v }
	x, y, z := cube(l+.3963377774*a+.2158037573*b), cube(l-.1055613458*a-.0638541728*b), cube(l-.0894841775*a-1.291485548*b)
	return linearRGB{4.0767416621*x - 3.3077115913*y + .2309699292*z, -1.2684380046*x + 2.6097574011*y - .3413193965*z, -.0041960863*x - .7034186147*y + 1.707614701*z}
}

func (c linearRGB) shown() bool {
	for _, v := range c {
		if v < -.0005 || v > 1.0005 {
			return false
		}
	}
	return true
}

func (c linearRGB) color() core.Color {
	var hex uint32
	for _, v := range c {
		v = min(1, max(0, v))
		if v <= .0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - .055
		}
		hex = hex<<8 | uint32(math.Round(v*255))
	}
	return core.RGB(hex)
}

// Hue moves hues between yellow and green, which look like mud when dark, to the nearer of the two.
func Hue(h float64) float64 {
	switch {
	case h > 74 && h <= 112:
		return 74
	case h > 112 && h < 140:
		return 140
	}
	return h
}

// LetterHue is the hue of an addon without a picture: near its category's, so that neighbors differ but belong together.
func LetterHue(category float64, id string) float64 {
	n := uint32(7)
	for _, b := range []byte(id) {
		n = n*31 + uint32(b)
	}
	return math.Mod(category+float64(n%49)-24+360, 360)
}

// Tone is a hue with how much of it to use, from 0 for gray to 1.
type Tone struct{ Hue, Amount float64 }

func (t Tone) of(l, c float64) core.Color { return LCH(l, c*t.Amount, t.Hue) }

// Plinth is the ground a picture stands on, from its middle outward.
func (t Tone) Plinth(dark bool) (in, out core.Color) {
	if dark {
		return t.of(.43, .058), t.of(.29, .0638)
	}
	return t.of(.945, .055), t.of(.83, .0605)
}

// Hero is the wide ground of an addon's page, from start to end, and the veil that keeps its text readable.
func (t Tone) Hero() (stops [3]core.Color, veil core.Color) {
	return [3]core.Color{t.of(.23, .045), t.of(.37, .075), t.of(.52, .1)}, t.of(.235, .045)
}

// Stage is the ground of the large picture on an addon's page.
func (t Tone) Stage() (in, out core.Color) { return t.of(.56, .08), t.of(.38, .065) }

// Token is the dark tile a small picture stands on where there is room for a larger one.
func (t Tone) Token() core.Color { return LCH(.27, .03, t.Hue) }

// Letter is the tile and the ink of an addon's first letter.
func (t Tone) Letter() (top, bottom, ink core.Color) {
	// White on gold cannot be read.
	if t.Hue >= 45 && t.Hue <= 115 {
		return LCH(.82, .13, t.Hue), LCH(.68, .13, t.Hue), core.RGB(0x2A1A03)
	}
	return LCH(.585, .125, t.Hue), LCH(.48, .115, t.Hue), core.RGB(0xFFFFFF)
}

// Ghost is a category's sign behind a letter.
func Ghost(hue float64, dark bool) core.Color {
	if dark {
		return LCH(.72, .1, hue).Faded(.3)
	}
	return LCH(.55, .12, hue).Faded(.26)
}

// CategoryTile and CategorySign are a category's ground and the icon on it.
func CategoryTile(hue float64, dark bool) core.Color {
	if dark {
		return LCH(.30, .05, hue)
	}
	return LCH(.90, .06, hue)
}

func CategorySign(hue float64, dark bool) core.Color {
	if dark {
		return LCH(.76, .115, hue)
	}
	return LCH(.56, .115, hue)
}

// Shade is what a page is colored with: the ground, the cards on it and a glow at the top.
type Shade struct{ Ground, Card, Glow core.Color }

// World is the colors a pack or an addon lends the page.
type World struct{ Dark, Light Shade }

func world(bg, card, glow, lightBg, lightGlow uint32) World {
	return World{Shade{core.RGB(bg), core.RGB(card), core.RGB(glow)}, Shade{core.RGB(lightBg), core.RGB(0xFFFFFF), core.RGB(lightGlow)}}
}

// Worlds are the built-in packs' by id, and "" is the world without a pack.
var Worlds = map[string]World{
	"dungeon":  world(0x161112, 0x221B1C, 0x3A1218, 0xF3EDEB, 0xF1D9D2),
	"leveling": world(0x0F1613, 0x19231F, 0x0F3A2B, 0xEBF1EC, 0xCFE6D6),
	"full":     world(0x0D1516, 0x172223, 0x0C3839, 0xE9F1F0, 0xC4E3E0),
	"light":    world(0x151410, 0x22201A, 0x39310F, 0xF2F0EA, 0xF3E3A6),
	"healer":   world(0x171114, 0x241B1F, 0x421728, 0xF5ECEE, 0xF4D0D9),
	"":         world(0x11141A, 0x1B2029, 0x1D2B45, 0xEDEFF3, 0xD5DEEE),
}

// OwnWorld is the world of a pack the player made.
func OwnWorld(h float64) World {
	return World{Shade{LCH(.18, .014, h), LCH(.235, .018, h), LCH(.28, .07, h)}, Shade{LCH(.953, .009, h), core.RGB(0xFFFFFF), LCH(.9, .035, h)}}
}

// World is the world of an addon's page.
func (t Tone) World() World {
	return World{Shade{t.of(.178, .012), t.of(.235, .016), t.of(.29, .05)}, Shade{t.of(.955, .009), core.RGB(0xFFFFFF), t.of(.9, .04)}}
}

// Own are the colors of the cover and the scene drawn for a pack the player made.
type Own struct{ Cover, Scene, Glow, Tile, Panel core.Color }

func OwnColors(h float64) Own {
	return Own{Cover: LCH(.25, .055, h), Scene: LCH(.23, .055, h), Glow: LCH(.42, .1, h), Tile: LCH(.37, .05, h), Panel: LCH(.2, .04, h)}
}

//go:embed art
var files embed.FS

var art = sync.OnceValue(func() map[string][]byte {
	out := map[string][]byte{}
	entries, _ := files.ReadDir("art")
	for _, e := range entries {
		if data, err := files.ReadFile("art/" + e.Name()); err == nil {
			out[e.Name()] = data
		}
	}
	return out
})

// Cover returns the drawing on the cover of a built-in pack or a section, or nil. The drawings are in assets/art, rendered at twice their size.
func Cover(id string) []byte { return art()[id+"-cover.png"] }

// Scene returns the wide drawing of a built-in pack, or nil.
func Scene(id string) []byte { return art()[id+"-scene.jpg"] }
