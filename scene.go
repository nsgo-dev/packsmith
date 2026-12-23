package main

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/houko/packsmith/internal/catalog"
)

const sceneHeight core.Points = 216

func elementIcon(e catalog.Element) *core.SVG {
	switch e {
	case catalog.Quests:
		return lucide.ScrollText()
	case catalog.Bars:
		return lucide.RectangleEllipsis()
	case catalog.Nameplates:
		return lucide.HeartPulse()
	case catalog.Timers:
		return lucide.Timer()
	}
	return lucide.PanelsTopLeft()
}

// at is a box placed in the scene. Offsets are given in s.
func at(s core.Style, children ...core.Node) core.Node {
	s.Position = core.Absolute
	return core.View{Style: s, Children: children}
}

// scene pictures the game with the parts of the interface the addons draw, and no others. It is a drawing, not a screenshot: the game's own art is not ours to ship.
func scene(tint core.Color, addons []catalog.Addon) core.Node {
	shows := func(e catalog.Element) bool {
		return slices.ContainsFunc(addons, func(a catalog.Addon) bool { return slices.Contains(a.Shows, e) })
	}
	children := []core.Node{
		// The sun, then hills from far to near.
		at(core.Style{Left: core.Pct(50), Top: core.Pt(30), Width: core.Pt(84), Height: core.Pt(84), Margin: core.Edges{Left: -42}, CornerRadius: 42,
			Background: tint.Faded(0.55), Shadows: []core.BoxShadow{{Blur: 70, Spread: 16, Color: tint.Faded(0.45)}}}),
		hill(12, 118, 640, core.RGB(0x2A374D)),
		hill(92, 108, 560, core.RGB(0x212D40)),
		hill(46, 150, 1200, core.RGB(0x141C28)),
	}
	add := func(e catalog.Element, nodes ...core.Node) {
		if shows(e) {
			children = append(children, nodes...)
		}
	}
	children = append(children, figure(38, 118), figure(58, 126))
	add(catalog.Nameplates, nameplate(38, 98, 0.8), nameplate(58, 106, 0.45))
	add(catalog.Quests, questTracker(tint, shows(catalog.Minimap)))
	add(catalog.Minimap, minimap(tint))
	add(catalog.Frames, unitFrame(core.Style{Left: core.Pt(16), Top: core.Pt(16)}, core.RGB(0x4CC38A), 0.92), unitFrame(core.Style{Left: core.Pt(128), Top: core.Pt(16)}, core.RGB(0xE5605B), 0.6))
	add(catalog.Timers, timers(tint))
	add(catalog.Bars, actionBar(tint))
	return core.View{Style: core.Style{Height: core.Pt(sceneHeight), Overflow: core.Hidden, Background: core.RGB(0x18202E),
		Gradients: []core.Gradient{core.LinearGradient(180, core.RGB(0x111724), core.RGB(0x26344A), tint.Faded(0.35))}}, Children: children}
}

// hill is the top of a wide circle, centered at center percent of the scene.
func hill(center float32, top, diameter core.Points, c core.Color) core.Node {
	return at(core.Style{Left: core.Pct(center), Top: core.Pt(top), Width: core.Pt(diameter), Height: core.Pt(diameter), Margin: core.Edges{Left: -diameter / 2}, CornerRadius: diameter / 2, Background: c})
}

// figure is someone standing in the field, centered at left percent.
func figure(left float32, top core.Points) core.Node {
	c := core.RGB(0x090D14)
	return at(core.Style{Left: core.Pct(left), Top: core.Pt(top), Width: core.Pt(20), Margin: core.Edges{Left: -10}, AlignItems: core.AlignCenter, Gap: 1},
		core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5, Background: c}},
		core.View{Style: core.Style{Width: core.Pt(20), Height: core.Pt(26), CornerRadii: core.Corners{TopLeft: 9, TopRight: 9, BottomLeft: 3, BottomRight: 3}, Background: c}},
	)
}

func panel(s core.Style, children ...core.Node) core.Node {
	s.Background, s.BorderWidth, s.BorderColor = core.RGBA(0x0A0E15, 0.82), 1, core.RGBA(0xFFFFFF, 0.12)
	return core.View{Style: s, Children: children}
}

func bar(width core.Length, height core.Points, c core.Color) core.Node {
	return core.View{Style: core.Style{Width: width, Height: core.Pt(height), CornerRadius: height / 2, Background: c}}
}

func nameplate(left float32, top core.Points, health float32) core.Node {
	return at(core.Style{Left: core.Pct(left), Top: core.Pt(top), Width: core.Pt(58), Margin: core.Edges{Left: -29}},
		panel(core.Style{Padding: core.All(2), CornerRadius: 5}, bar(core.Pct(health*100), 6, core.RGB(0xE5605B))))
}

func questTracker(tint core.Color, belowMinimap bool) core.Node {
	top := core.Points(16)
	if belowMinimap {
		top = 92
	}
	var lines []core.Node
	for _, width := range []core.Points{62, 46, 54} {
		lines = append(lines, hstack(core.Style{Gap: 6},
			core.View{Style: core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: tint}}, bar(core.Pt(width), 4, core.RGBA(0xFFFFFF, 0.6))))
	}
	return at(core.Style{Right: core.Pt(16), Top: core.Pt(top)}, panel(core.Style{Padding: core.All(8), Gap: 7, CornerRadius: 7}, lines...))
}

func minimap(tint core.Color) core.Node {
	return at(core.Style{Right: core.Pt(16), Top: core.Pt(16)}, panel(core.Style{Width: core.Pt(66), Height: core.Pt(66), CornerRadius: 33, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Overflow: core.Hidden},
		at(core.Style{Left: core.Pt(-8), Top: core.Pt(30), Width: core.Pt(50), Height: core.Pt(50), CornerRadius: 25, Background: core.RGBA(0xFFFFFF, 0.08)}),
		core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: tint}}))
}

func unitFrame(s core.Style, health core.Color, share float32) core.Node {
	return at(s, panel(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Width: core.Pt(104), Padding: core.All(5), Gap: 6, CornerRadius: 8},
		core.View{Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 5, Background: health.Faded(0.35)}},
		vstack(core.Style{FlexGrow: 1, Gap: 4}, bar(core.Pct(share*100), 8, health), bar(core.Pct(70), 4, core.RGB(0x5B8DEF)))))
}

func timers(tint core.Color) core.Node {
	var bars []core.Node
	for _, share := range []float32{0.85, 0.6, 0.3} {
		bars = append(bars, panel(core.Style{Width: core.Pt(92), Padding: core.All(2), CornerRadius: 5}, bar(core.Pct(share*100), 6, tint)))
	}
	return at(core.Style{Left: core.Pt(16), Top: core.Pt(76), Gap: 5}, bars...)
}

func actionBar(tint core.Color) core.Node {
	var slots []core.Node
	for i := range 10 {
		c := core.RGBA(0xFFFFFF, 0.14)
		if i%3 == 0 {
			c = tint.Faded(0.75)
		}
		slots = append(slots, core.View{Style: core.Style{Width: core.Pt(20), Height: core.Pt(20), CornerRadius: 5, Background: c}})
	}
	return at(core.Style{Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(14), AlignItems: core.AlignCenter},
		panel(core.Style{Direction: core.Row, Padding: core.All(5), Gap: 4, CornerRadius: 9}, slots...))
}
