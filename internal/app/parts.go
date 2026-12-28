package app

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/look"
	"github.com/nsgo-dev/packsmith/locales"
)

var categoryIcons = map[string]func() *core.SVG{
	"quests": lucide.ScrollText, "map": lucide.Map, "full-interface": lucide.LayoutDashboard, "action-bars": lucide.RectangleEllipsis,
	"unit-frames": lucide.CircleUserRound, "raid-frames": lucide.Grid3x3, "nameplates": lucide.HeartPulse, "bags": lucide.Backpack,
	"combat": lucide.Swords, "dungeons-raids": lucide.Castle, "class": lucide.WandSparkles, "tooltips": lucide.MessageSquareText,
	"professions": lucide.Pickaxe, "auction-mail": lucide.Gavel, "chat": lucide.MessagesSquare, "utility": lucide.Wrench,
}

func categoryIcon(id string) func() *core.SVG {
	if icon, ok := categoryIcons[id]; ok {
		return icon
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

func glyph(icon func() *core.SVG, size core.Points, color core.Color) core.Node {
	return core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink, Color: color}}
}

// glyphFunc is a glyph whose color follows what color reads.
func glyphFunc(icon func() *core.SVG, size core.Points, color func() core.Color) core.Node {
	return core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink}, StyleFunc: func() core.Style { return core.Style{Color: color()} }}
}

// text is one line in the given type and color.
func text(content string, style core.Style, color core.Color) core.Node {
	return core.Text{Content: content, MaxLines: 1, Style: style.Merge(core.Style{Color: color})}
}

func textFunc(content func() string, style core.Style, color core.Color) core.Node {
	return core.Text{ContentFunc: content, MaxLines: 1, Style: style.Merge(core.Style{Color: color})}
}

// plinth is the ground every addon's picture stands on. Without a picture the addon's first letter stands there.
type plinth struct {
	addon  catalog.Addon
	style  core.Style  // Its size and corners.
	height core.Points // What the picture is sized by.
	off    func() bool // The addon is turned off.
	size   core.Points // The picture's size, where the usual one does not fit.
}

func (m *model) plinth(p plinth) core.Node {
	info, _ := catalog.InfoOf(p.addon.ID)
	return core.Func(func(cx *core.Scope) core.Node {
		return core.View{AccessibilityElementsHidden: func() bool { return true }, Style: center.Merge(core.Style{Overflow: core.Hidden, FlexShrink: core.NoShrink}).Merge(p.style), StyleFunc: func() core.Style {
			s := core.Style{Background: either(cx, core.RGB(0xEAEAEE), core.RGB(0x3D3E45))}
			if info.Pale {
				s.Background = core.RGB(0x3D3E45)
			}
			if p.off != nil && p.off() {
				s.Filters, s.Opacity = []core.Filter{core.Grayscale(1)}, core.Alpha(.6)
			}
			return s
		}, Children: []core.Node{picture(p.addon, p.height, p.size)}}
	})
}

// picture is an addon's picture or letter at the size that suits ground of the given height.
func picture(a catalog.Addon, height, size core.Points) core.Node {
	info, ok := catalog.InfoOf(a.ID)
	frame := []core.BoxShadow{ui.Shadow(0, 2, 5, 0, ui.Black(.28))}
	if !ok {
		if size == 0 {
			size = height * .6
		}
		return core.View{Style: center.Merge(core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * .22, BorderCurve: core.BorderCurveContinuous, Background: core.RGB(0x6C6D77)}), Children: []core.Node{
			core.Text{Content: initial(a.Name), Style: core.Style{FontSize: size * .46, LineHeight: size * .6, FontWeight: ui.Bold, Color: core.RGB(0xFFFFFF)}},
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
		return core.View{Style: center.Merge(core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * .22, BorderCurve: core.BorderCurveContinuous, Background: core.RGB(0x1C1C1E), Shadows: frame}), Children: []core.Node{image(a.ID, min(50, size*.7), 0)}}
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
	return []core.BoxShadow{ui.Shadow(0, 0, 0, 1, ui.Black(.05)), ui.Shadow(0, 1, 2, 0, ui.Black(.07)), ui.Shadow(0, 5, 14, 0, ui.Black(.05))}
}

func coverShadow(cx *core.Scope) []core.BoxShadow {
	if cx.Dark() {
		return []core.BoxShadow{ui.Shadow(0, 1, 1, 0, ui.Black(.5)), ui.Shadow(0, 6, 10, 0, ui.Black(.35)), ui.Shadow(0, 18, 30, 0, ui.Black(.42))}
	}
	return []core.BoxShadow{ui.Shadow(0, 1, 2, 0, ui.Black(.3)), ui.Shadow(0, 6, 12, 0, ui.Black(.16)), ui.Shadow(0, 18, 32, 0, ui.Black(.18))}
}

var coverCorners = core.Corners{TopLeft: 4, TopRight: 10, BottomRight: 10, BottomLeft: 4}

// book is a cover of the given width: art, the title, and the spine a hardbound book has.
func book(cx *core.Scope, art core.Node, title string, width core.Points, marks ...core.Node) core.Node {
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
		core.Text{Content: title, MaxLines: 2, Style: core.Style{Position: core.Absolute, Left: core.Pt(18 * scale), Top: core.Pt(13 * scale), Right: core.Pt(36), FontSize: size, LineHeight: size * 1.25, FontWeight: ui.Bold}, StyleFunc: func() core.Style { return core.Style{Color: either(cx, core.RGB(0x18181B), core.RGB(0xFFFFFF))} }},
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

// drawing is the artwork for the appearance shown.
func drawing(id string, of func(id string, dark bool) []byte) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node { return pictured(of(id, cx.Dark())) })
}

func pictured(data []byte) core.Node {
	return core.Image{Source: core.ImageSource{Data: data}, ElementsHidden: true, ResizeMode: core.Cover, Style: covering.Merge(core.Style{Width: core.Pct(100), Height: core.Pct(100)})}
}

// ownGround is that of the cover and the scene of a pack of the player's own.
func ownGround(cx *core.Scope) core.Color { return either(cx, core.RGB(0xDFE0E6), core.RGB(0x33343A)) }

// cover is a pack as a book. The player's own packs show their members' pictures.
func (m *model) cover(cx *core.Scope, p pack, width core.Points) core.Node {
	scale := width / 180
	art := drawing(p.id, look.Cover)
	if p.mine {
		art = core.View{Style: covering.Merge(core.Style{Overflow: core.Hidden}), StyleFunc: func() core.Style { return core.Style{Background: ownGround(cx)} }, Children: []core.Node{
			m.sheetOf(p.all, 5, 5, 52*scale, 7*scale, -34*scale, 74*scale),
			core.View{Style: covering.Merge(center).Merge(core.Style{Top: core.Pt(40 * scale)}), Children: []core.Node{m.stand(p, 100*scale)}},
		}}
	}
	mark := core.Show{When: func() bool { return m.state.Get().ActivePack == p.id }, Then: func(cx *core.Scope) core.Node {
		return core.View{Style: center.Merge(core.Style{Position: core.Absolute, Right: core.Pt(11), Top: core.Pt(17 * scale), Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 11, Shadows: []core.BoxShadow{ui.Shadow(0, 1, 3, 0, ui.Black(.3))}}), StyleFunc: func() core.Style { return core.Style{Background: either(cx, core.RGB(0x18181B), core.RGB(0xFFFFFF))} }, Children: []core.Node{
			core.Icon{SVG: lucide.Check(), Label: locales.InUse(cx), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)}, StyleFunc: func() core.Style { return core.Style{Color: either(cx, core.RGB(0xFFFFFF), core.RGB(0x18181B))} }}}}
	}}
	return book(cx, art, p.name, width, mark)
}

// sheetOf lays the pictures of the addons out as a tilted sheet of gray tiles.
func (m *model) sheetOf(ids []string, columns, rows int, size, gap, left, top core.Points) core.Node {
	var tiles []core.Node
	for r := range rows {
		for c := range columns {
			a := m.about(ids[(3*r+c)%len(ids)])
			x := core.Points(c) * (size + gap)
			if r%2 == 1 {
				x -= (size + gap) / 2
			}
			tiles = append(tiles, core.View{Style: at(x, core.Points(r)*(size+gap), size, size).Merge(center).Merge(core.Style{CornerRadius: size * .22, BorderCurve: core.BorderCurveContinuous, Background: core.RGBA(0x808089, .3)}), Children: []core.Node{
				picture(a, size, size*.78)}})
		}
	}
	return core.View{AccessibilityElementsHidden: func() bool { return true }, Style: at(left, top, core.Points(columns)*(size+gap), core.Points(rows)*(size+gap)).Merge(core.Style{PointerEvents: core.PointerEventsNone, Opacity: core.Alpha(.5), Filters: []core.Filter{core.Grayscale(1)}, Transform: core.Transform{Rotate: -14}}), Children: tiles}
}

// stand is the tile with the picture that a pack of the player's own is known by.
func (m *model) stand(p pack, size core.Points) core.Node {
	return m.plinth(plinth{addon: m.about(lead(p)), height: size, size: size * .62, style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size * .2, BorderCurve: core.BorderCurveContinuous, Shadows: []core.BoxShadow{{Spread: 1, Color: ui.White(.12), Inset: true}, ui.Shadow(0, 12, 28, 0, ui.Black(.5))}}})
}

// scene is a pack's wide picture, filling its parent and darker behind the text.
func (m *model) scene(p pack) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		fade := func(angle float32, stops func(shade core.Color) []core.ColorStop) core.Node {
			return core.View{Style: covering, StyleFunc: func() core.Style {
				return core.Style{Gradients: []core.Gradient{{Kind: core.GradientLinear, Angle: angle, Stops: stops(either(cx, core.RGB(0xF6F6F8), core.RGB(0x26272B)))}}}
			}}
		}
		layers := []core.Node{drawing(p.id, look.Scene)}
		if p.mine {
			layers = []core.Node{
				core.View{Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Width: core.Pt(850), Height: core.Pct(100)}, Children: []core.Node{m.sheetOf(p.all, 9, 7, 96, 14, 0, 40)}},
				core.View{Style: covering.Merge(center), Children: []core.Node{m.stand(p, 170)}},
			}
		}
		layers = append(layers, fade(90, func(shade core.Color) []core.ColorStop {
			return []core.ColorStop{stop(shade.Faded(.08), core.Pct(0)), stop(shade.Faded(.45), core.Pct(24)), stop(shade.Faded(.28), core.Pct(42)), stop(shade.Faded(0), core.Pct(60))}
		}), fade(180, func(shade core.Color) []core.ColorStop {
			return []core.ColorStop{stop(shade.Faded(.36), core.Pt(0)), stop(shade.Faded(0), core.Pt(80))}
		}))
		return core.View{Style: covering.Merge(core.Style{Overflow: core.Hidden}), StyleFunc: func() core.Style { return core.Style{Background: ownGround(cx)} }, Children: layers}
	})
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
