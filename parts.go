package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/look"
	"github.com/houko/packsmith/locales"
)

// categorySigns are the icon and the hue of each category.
var categorySigns = map[string]struct {
	icon func() *core.SVG
	hue  float64
}{
	"quests": {lucide.ScrollText, 80}, "map": {lucide.Map, 150}, "full-interface": {lucide.LayoutDashboard, 178}, "action-bars": {lucide.RectangleEllipsis, 255},
	"unit-frames": {lucide.CircleUserRound, 225}, "raid-frames": {lucide.Grid3x3, 5}, "nameplates": {lucide.HeartPulse, 30}, "bags": {lucide.Backpack, 58},
	"combat": {lucide.Swords, 22}, "dungeons-raids": {lucide.Castle, 340}, "class": {lucide.WandSparkles, 305}, "tooltips": {lucide.MessageSquareText, 205},
	"professions": {lucide.Pickaxe, 140}, "auction-mail": {lucide.Gavel, 70}, "chat": {lucide.MessagesSquare, 235}, "utility": {lucide.Wrench, 275},
}

// categoryHue is a category's hue, and the utilities' for an addon that has none.
func categoryHue(id string) float64 {
	if s, ok := categorySigns[id]; ok {
		return s.hue
	}
	return categorySigns["utility"].hue
}

func categoryIcon(id string) func() *core.SVG {
	if s, ok := categorySigns[id]; ok {
		return s.icon
	}
	return lucide.Puzzle
}

// at places a view inside its parent.
func at(left, top, width, height core.Points) core.Style {
	return core.Style{Position: core.Absolute, Left: core.Pt(left), Top: core.Pt(top), Width: core.Pt(width), Height: core.Pt(height)}
}

// covering fills the parent without taking room or presses.
var covering = core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), PointerEvents: core.PointerEventsNone}

var center = core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}

func stop(c core.Color, at core.Length) core.ColorStop { return core.ColorStop{Color: c, At: at} }

func radial(x, y float32, in, out core.Color) core.Gradient {
	return core.Gradient{Kind: core.GradientRadial, Center: core.ObjectPosition{X: core.PositionAxis{Offset: core.Pct(x)}, Y: core.PositionAxis{Offset: core.Pct(y)}}, Stops: []core.ColorStop{stop(in, core.Pct(0)), stop(out, core.Pct(100))}}
}

func glyph(icon func() *core.SVG, size core.Points, color func() core.Color) core.Node {
	return core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink}, StyleFunc: ui.Colored(color)}
}

// text is one line in the given type and color.
func text(content string, style core.Style, color func() core.Color) core.Node {
	return core.Text{Content: content, MaxLines: 1, Style: style, StyleFunc: ui.Colored(color)}
}

func textFunc(content func() string, style core.Style, color func() core.Color) core.Node {
	return core.Text{ContentFunc: content, MaxLines: 1, Style: style, StyleFunc: ui.Colored(color)}
}

// plinth is the colored ground every addon's picture stands on, which makes one set of pictures of all ages and styles. Without a picture the addon's first letter stands there, before the sign of its category.
type plinth struct {
	addon  catalog.Addon
	style  core.Style  // Its size and corners.
	height core.Points // What the picture is sized by.
	off    func() bool // The addon is turned off.
	scene  bool        // It lies on a scene or a cover, where the appearance does not matter.
	size   core.Points // The picture's size, where the usual one does not fit.
	id     string
}

func (m *model) plinth(p plinth) core.Node {
	tone := m.toneOf(p.addon)
	info, pictured := catalog.InfoOf(p.addon.ID)
	return core.Func(func(cx *core.Scope) core.Node {
		dark := func() bool { return p.scene || cx.Dark() || info.Pale }
		var children []core.Node
		if !pictured && p.height >= 60 {
			size := min(p.height*.88, 120)
			children = append(children, core.Icon{SVG: categoryIcon(p.addon.Category)(), Style: core.Style{Position: core.Absolute, Width: core.Pt(size), Height: core.Pt(size), Right: core.Pt(-size * .14), Bottom: core.Pt(-size * .16)},
				StyleFunc: func() core.Style { return core.Style{Color: look.Ghost(categoryHue(p.addon.Category), dark())} }})
		}
		children = append(children, picture(p.addon, tone, p.height, p.size))
		return core.View{TestID: p.id, AccessibilityElementsHidden: func() bool { return true }, Style: center.Merge(core.Style{Overflow: core.Hidden, FlexShrink: core.NoShrink}).Merge(p.style), StyleFunc: func() core.Style {
			in, out := tone.Plinth(dark())
			s := core.Style{Gradients: []core.Gradient{radial(50, 38, in, out)}}
			if p.off != nil && p.off() {
				s.Filters, s.Opacity = []core.Filter{core.Grayscale(1)}, core.Alpha(.6)
			}
			return s
		}, Children: children}
	})
}

// picture is an addon's picture or letter at the size that suits ground of the given height.
func picture(a catalog.Addon, tone look.Tone, height, size core.Points) core.Node {
	info, ok := catalog.InfoOf(a.ID)
	frame := []core.BoxShadow{ui.Shadow(0, 2, 5, 0, ui.Black(.28))}
	if !ok {
		if size == 0 {
			size = height * .6
		}
		top, bottom, ink := tone.Letter()
		return core.View{Style: center.Merge(core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * .22, BorderCurve: core.BorderCurveContinuous, Shadows: append(frame, ui.Inner(0, 1, 0, ui.White(.25))),
			Gradients: []core.Gradient{{Kind: core.GradientLinear, Angle: 180, Stops: []core.ColorStop{stop(top, core.Pct(0)), stop(bottom, core.Pct(100))}}}}), Children: []core.Node{
			core.Text{Content: initial(a.Name), Style: core.Style{FontSize: size * .46, LineHeight: size * .6, FontWeight: ui.Bold, Color: ink}},
		}}
	}
	// A small picture is not blown up but stands on a tile of its own.
	token := info.Px < 64 && height >= 72
	switch {
	case size > 0:
	case token:
		size = height * .5
	case info.Full:
		size = height * .6
	default:
		size = height * .65
	}
	if token && size*.7 > core.Points(info.Px) {
		return core.View{Style: center.Merge(core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * .22, BorderCurve: core.BorderCurveContinuous, Background: tone.Token(), Shadows: frame}), Children: []core.Node{image(a.ID, min(50, size*.7), 0)}}
	}
	if !info.Full {
		return image(a.ID, size, 0)
	}
	return core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * .22, BorderCurve: core.BorderCurveContinuous, Shadows: frame}, Children: []core.Node{image(a.ID, size, size*.22)}}
}

func image(id string, size, radius core.Points) core.Node {
	return core.Image{Source: core.ImageSource{Data: catalog.Picture(id)}, ElementsHidden: true, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: radius, BorderCurve: core.BorderCurveContinuous, Overflow: core.Hidden}}
}

func initial(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeftFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
	if r == utf8.RuneError {
		return "?"
	}
	return string(unicode.ToUpper(r))
}

// cardShadow lifts a card off the page.
func cardShadow(cx *core.Scope) []core.BoxShadow {
	if cx.Dark() {
		return []core.BoxShadow{ui.Inner(0, 1, 0, ui.White(.055)), ui.Shadow(0, 1, 2, 0, ui.Black(.35))}
	}
	return []core.BoxShadow{ui.Shadow(0, 0, 0, 1, core.RGBA(0x3C190F, .05)), ui.Shadow(0, 1, 2, 0, core.RGBA(0x3C190F, .07)), ui.Shadow(0, 5, 14, 0, core.RGBA(0x3C190F, .05))}
}

func coverShadow(cx *core.Scope) []core.BoxShadow {
	if cx.Dark() {
		return []core.BoxShadow{ui.Shadow(0, 1, 1, 0, ui.Black(.5)), ui.Shadow(0, 6, 10, 0, ui.Black(.35)), ui.Shadow(0, 18, 30, 0, ui.Black(.42))}
	}
	return []core.BoxShadow{ui.Shadow(0, 1, 2, 0, core.RGBA(0x32140A, .3)), ui.Shadow(0, 6, 12, 0, core.RGBA(0x32140A, .16)), ui.Shadow(0, 18, 32, 0, core.RGBA(0x32140A, .18))}
}

var coverInks = map[string]core.Color{
	"dungeon": core.RGB(0xFFF6F0), "full": core.RGB(0xFFF6F0), "leveling": core.RGB(0x10291F), "light": core.RGB(0x1B1A17), "healer": core.RGB(0x3A0815),
	"checkup": core.RGB(0x2A0F06), "backups": core.RGB(0x0B3A42), "history": core.RGB(0xF3F7E2), "settings": core.RGB(0xFFF8EC),
}

var coverCorners = core.Corners{TopLeft: 4, TopRight: 10, BottomRight: 10, BottomLeft: 4}

// book is a cover of the given width: art, the title, and the spine a hardbound book has.
func book(cx *core.Scope, art core.Node, title string, ink core.Color, width core.Points, marks ...core.Node) core.Node {
	height, scale := width*4/3, width/180
	size := core.Points(24)
	if width >= 200 {
		size = 30
	}
	// A longer title gets smaller letters, so that it stays clear of the mark at the corner.
	wide := ems(title)
	if room := width - 18*scale - 42; wide*size > room {
		size = max(size*.7, room/wide)
	}
	spine := func(at core.Points, c core.Color) core.ColorStop { return stop(c, core.Pt(at)) }
	inner := []core.Node{art,
		core.Text{Content: title, MaxLines: 2, Style: core.Style{Position: core.Absolute, Left: core.Pt(18 * scale), Top: core.Pt(13 * scale), Right: core.Pt(36), FontSize: size, LineHeight: size * 1.25, FontWeight: ui.Bold, Color: ink}},
	}
	inner = append(inner, marks...)
	inner = append(inner, core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(24), PointerEvents: core.PointerEventsNone, Gradients: []core.Gradient{{Kind: core.GradientLinear, Angle: 90, Stops: []core.ColorStop{
		spine(0, ui.White(.34)), spine(3, ui.White(.06)), spine(6, ui.Black(.26)), spine(8, ui.Black(.05)), spine(9, ui.White(.10)), spine(24, ui.White(0))}}}}},
		core.View{Style: covering.Merge(core.Style{CornerRadii: coverCorners, Shadows: []core.BoxShadow{{Spread: 1, Color: ui.White(.1), Inset: true}}})})
	return core.View{Style: core.Style{Width: core.Pt(width), Height: core.Pt(height), CornerRadii: coverCorners, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style { return core.Style{Shadows: coverShadow(cx)} }, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(width), Height: core.Pt(height), CornerRadii: coverCorners, Overflow: core.Hidden}, Children: inner},
	}}
}

// ems is about how wide a bold title is, in its own size.
func ems(title string) core.Points {
	var n core.Points
	for _, r := range title {
		switch {
		case r >= 0x2E80:
			n++
		case unicode.IsUpper(r) || r == 'm' || r == 'w':
			n += .74
		default:
			n += .6
		}
	}
	return n
}

// hint is a tooltip with a name that may not fit where it stands.
func hint(name string, fits core.Points) core.Node {
	if ems(name) <= fits {
		return nil
	}
	return core.Text{Content: name, Style: typeSmall}
}

func drawing(data []byte) core.Node {
	return core.Image{Source: core.ImageSource{Data: data}, ElementsHidden: true, ResizeMode: core.Cover, Style: covering.Merge(core.Style{Width: core.Pct(100), Height: core.Pct(100)})}
}

// cover is a pack as a book. The player's own packs show their members' pictures.
func (m *model) cover(cx *core.Scope, p pack, width core.Points) core.Node {
	scale := width / 180
	ink, ok := coverInks[p.id]
	art := drawing(look.Cover(p.id))
	if !ok {
		c := look.OwnColors(m.packHue(p))
		ink = core.RGB(0xFFF6F0)
		art = core.View{Style: covering.Merge(core.Style{Background: c.Cover, Overflow: core.Hidden}), Children: []core.Node{
			m.sheetOf(p.members, 5, 5, 52*scale, 7*scale, -34*scale, 74*scale, c.Tile),
			core.View{Style: covering.Merge(core.Style{Gradients: []core.Gradient{{Kind: core.GradientLinear, Angle: 180, Stops: []core.ColorStop{stop(c.Cover, core.Pct(0)), stop(c.Cover.Faded(.78), core.Pct(30)), stop(c.Cover.Faded(0), core.Pct(62))}}}})},
		}}
	}
	mark := core.Show{When: func() bool { return m.state.Get().ActivePack == p.id }, Then: func(cx *core.Scope) core.Node {
		return core.View{Style: center.Merge(core.Style{Position: core.Absolute, Right: core.Pt(11), Top: core.Pt(17 * scale), Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 11, Background: core.RGB(0x4FD3AE), Shadows: []core.BoxShadow{ui.Shadow(0, 1, 3, 0, ui.Black(.3))}}), Children: []core.Node{
			core.Icon{SVG: lucide.Check(), Label: locales.InUse(cx), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: core.RGB(0x06281F)}}}}
	}}
	return book(cx, art, p.name, ink, width, mark)
}

// sheetOf lays the pictures of the addons out as a tilted sheet of tiles.
func (m *model) sheetOf(ids []string, columns, rows int, size, gap, left, top core.Points, ground core.Color) core.Node {
	var tiles []core.Node
	for r := range rows {
		for c := range columns {
			a := m.about(ids[(3*r+c)%len(ids)])
			x := core.Points(c) * (size + gap)
			if r%2 == 1 {
				x -= (size + gap) / 2
			}
			tiles = append(tiles, core.View{Style: at(x, core.Points(r)*(size+gap), size, size).Merge(center).Merge(core.Style{CornerRadius: size * .22, BorderCurve: core.BorderCurveContinuous, Background: ground}), Children: []core.Node{
				picture(a, m.toneOf(a), size, size*.78)}})
		}
	}
	return core.View{AccessibilityElementsHidden: func() bool { return true }, Style: at(left, top, core.Points(columns)*(size+gap), core.Points(rows)*(size+gap)).Merge(core.Style{PointerEvents: core.PointerEventsNone, Transform: core.Transform{Rotate: -14}}), Children: tiles}
}

// scene is a pack's wide picture, filling its parent.
func (m *model) scene(p pack) core.Node {
	c := look.OwnColors(m.packHue(p))
	fade := func(angle float32, stops ...core.ColorStop) core.Node {
		return core.View{Style: covering.Merge(core.Style{Gradients: []core.Gradient{{Kind: core.GradientLinear, Angle: angle, Stops: stops}}})}
	}
	if data := look.Scene(p.id); data != nil {
		layers := []core.Node{drawing(data)}
		// The dark scenes grow darker behind the text.
		if k := m.inkOf(p.id); k.light {
			shade := k.panel.Faded(.95)
			layers = append(layers, fade(90, stop(shade, core.Pct(0)), stop(shade.Faded(.5), core.Pct(29)), stop(shade.Faded(0), core.Pct(46))), fade(180, stop(shade.Faded(.75), core.Pt(0)), stop(shade.Faded(0), core.Pt(90))))
		}
		return core.View{Style: covering, Children: layers}
	}
	return core.View{Style: covering.Merge(core.Style{Background: c.Scene, Overflow: core.Hidden, Gradients: []core.Gradient{radial(64, 45, c.Glow, c.Scene)}}), Children: []core.Node{
		core.View{Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Width: core.Pt(850), Height: core.Pct(100)}, Children: []core.Node{m.sheetOf(p.members, 9, 7, 96, 14, 0, 40, c.Tile)}},
		fade(90, stop(c.Scene, core.Pct(0)), stop(c.Scene.Faded(.96), core.Pct(30)), stop(c.Scene.Faded(0), core.Pct(62))),
		fade(180, stop(c.Scene, core.Pt(0)), stop(c.Scene.Faded(.93), core.Pt(50)), stop(c.Scene.Faded(0), core.Pt(100))),
	}}
}

// The app's buttons are the toolkit's at this design's sizes. The toolkit pads and fills their faces itself.
var (
	buttonStyle      = core.Style{Height: core.Pt(34), CornerRadius: 9, AlignSelf: core.AlignCenter}
	smallButtonStyle = core.Style{Height: core.Pt(28), CornerRadius: 8, AlignSelf: core.AlignCenter}
	heroButtonStyle  = core.Style{Height: core.Pt(40), CornerRadius: 10, AlignSelf: core.AlignCenter}
	buttonText       = core.Style{FontSize: 13, LineHeight: 19, FontWeight: ui.Semibold}
	heroText         = core.Style{FontSize: 14, LineHeight: 20, FontWeight: ui.Semibold}
)

func styled(b ui.Button, box, text core.Style) ui.Button {
	b.Style, b.TextStyle = box.Merge(b.Style), text.Merge(b.TextStyle)
	if b.IconSize == 0 {
		b.IconSize = 16
	}
	return b
}

func big(b ui.Button) ui.Button    { return styled(b, buttonStyle, buttonText) }
func little(b ui.Button) ui.Button { return styled(b, smallButtonStyle, buttonText) }
func hero(b ui.Button) ui.Button   { return styled(b, heroButtonStyle, heroText) }
