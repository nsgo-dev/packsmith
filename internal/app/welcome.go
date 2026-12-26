package app

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/look"
	"github.com/nsgo-dev/packsmith/locales"
)

// welcomeSceneID picks a scenic built-in artwork for the welcome stage: the active pack's when built in, or the leveling landscape by default.
func (m *model) welcomeSceneID() string {
	if active := m.state.Get().ActivePack; active != "" {
		if p, ok := m.pack(active); ok && !p.mine {
			return p.id
		}
	}
	if _, ok := m.pack("leveling"); ok {
		return "leveling"
	}
	if len(m.catalog.Packs) > 0 {
		return m.catalog.Packs[0].ID
	}
	return ""
}

// welcomePage is the launcher-style home page: full-bleed hero with Logo/name at top-left and Battle.net launch at top-right, paired with detection and update cards.
func (m *model) welcomePage(cx *core.Scope) core.Node {
	height := func() core.Points {
		if narrow(cx) {
			return 184
		}
		return 232
	}
	return m.scenePage("page", height, m.welcomeHero(cx), m.welcomePanels(cx))
}

func (m *model) welcomeHero(cx *core.Scope) core.Node {
	sceneID := core.NewMemo(cx, m.welcomeSceneID)
	backdrop := core.Func(func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		return core.View{Style: covering.Merge(core.Style{Overflow: core.Hidden}), StyleFunc: func() core.Style {
			return core.Style{Background: ownGround(cx)}
		}, Children: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node {
				if id := sceneID.Get(); id != "" {
					return drawing(id, look.Scene)
				}
				return core.View{}
			}),
			// Subtle readability veil only behind foreground content, keeping the left artwork rich under the frosted sidebar.
			core.View{Style: covering, StyleFunc: func() core.Style {
				shade := colors.Background()
				return core.Style{Gradients: []core.Gradient{{
					Kind: core.GradientLinear, Angle: 90,
					Stops: []core.ColorStop{
						stop(shade.Faded(.08), core.Pct(0)),
						stop(shade.Faded(.28), core.Pct(24)),
						stop(shade.Faded(.18), core.Pct(56)),
						stop(shade.Faded(0), core.Pct(85)),
					},
				}}}
			}},
			// Seamless fade into the page background at the bottom edge.
			core.View{Style: covering, StyleFunc: func() core.Style {
				shade := colors.Background()
				return core.Style{Gradients: []core.Gradient{{
					Kind: core.GradientLinear, Angle: 180,
					Stops: []core.ColorStop{
						stop(shade.Faded(.28), core.Pct(0)),
						stop(shade.Faded(0), core.Pct(28)),
						stop(shade.Faded(.45), core.Pct(74)),
						stop(shade, core.Pct(100)),
					},
				}}}
			}},
		}}
	})
	foreground := themed(sceneTheme, func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		return core.View{
			Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), JustifyContent: core.JustifyStart},
			StyleFunc: func() core.Style {
				pad := core.Edges{Top: 28 + m.room(), Left: leftMargin(cx), Right: margin(cx), Bottom: 24}
				if narrow(cx) {
					pad.Top, pad.Bottom = 22+m.room(), 18
				}
				return core.Style{Padding: pad}
			},
			Children: []core.Node{
				hstack(core.Style{JustifyContent: core.JustifySpaceBetween, Gap: 16},
					hstack(core.Style{Gap: 14, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
						core.Image{Source: core.ImageSource{Data: look.Logo}, ElementsHidden: true, Style: core.Style{Width: core.Pt(44), Height: core.Pt(44), FlexShrink: core.NoShrink}},
						core.Text{TestID: "page-title", Content: "Packsmith", Role: core.RoleHeader, MaxLines: 1, Style: core.Style{FontSize: 28, LineHeight: 36, FontWeight: ui.Bold, LetterSpacingEm: -0.015}, StyleFunc: ui.Colored(colors.Text)},
					),
					m.playButton(cx),
				),
			},
		}
	})
	return core.View{Style: ui.FillRest, Children: []core.Node{backdrop, foreground}}
}

func (m *model) welcomePanels(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{FlexShrink: core.NoShrink},
		StyleFunc: func() core.Style {
			return core.Style{Padding: core.Edges{Top: 4, Left: leftMargin(cx), Right: margin(cx), Bottom: 36}}
		},
		Children: []core.Node{
			grid(func() core.GridTracks {
				if narrow(cx) {
					return columns(1)
				}
				return columns(2)
			}, 16, m.detectCard(cx), m.updatesCard(cx)),
		},
	}
}

func cardIconBadge(cx *core.Scope, icon func() *core.SVG) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style:     center.Merge(core.Style{Width: core.Pt(34), Height: core.Pt(34), CornerRadius: 10, BorderCurve: core.BorderCurveContinuous, FlexShrink: core.NoShrink}),
		StyleFunc: ui.Filled(colors.Hover),
		Children:  []core.Node{glyph(icon, 17, colors.Text)},
	}
}

func (m *model) detectCard(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	battleNetRow := core.Dynamic(func(cx *core.Scope) core.Node {
		ok := m.hasBattleNet.Get()
		b := m.battleNet.Get()
		var icon, sub core.Node
		var trailing []core.Node
		if ok {
			icon = glyph(lucide.Check, 16, colors.Up)
			sub = text(b.Path, typeMeta, colors.Faint)
			trailing = append(trailing, text(locales.BattleNetFound(cx), typeSmall.Merge(core.Style{FontWeight: ui.Semibold, FlexShrink: core.NoShrink}), colors.Up))
			if b.Path != "" {
				trailing = append(trailing, ui.IconButton{TestID: "reveal-battlenet", Icon: lucide.FolderOpen, Label: locales.ShowFolder(cx), Size: 28, IconSize: 15, OnPress: func() { m.revealPath(cx, b.Path) }})
			}
		} else {
			icon = glyph(lucide.TriangleAlert, 16, colors.Danger)
			sub = text(locales.BattleNetMissing(cx), typeMeta, colors.Danger)
		}
		return core.View{
			TestID:   "battlenet-status",
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(48), Padding: core.Symmetric(8, 0)},
			Children: append([]core.Node{icon, name(cx, locales.BattleNet(cx), sub)}, trailing...),
		}
	})
	gameRow := core.Dynamic(func(cx *core.Scope) core.Node {
		// The other versions of the game follow the one that shows.
		var others []core.Node
		for _, c := range m.games.Get() {
			if c == m.game.Get() {
				continue
			}
			others = append(others, divider(cx), core.View{
				TestID: "game-status-" + c.Game.ID,
				Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(48), Padding: core.Symmetric(8, 0)},
				Children: []core.Node{
					glyph(lucide.Check, 16, colors.Up),
					name(cx, gameName(cx, c.Game), text(c.Dir, typeMeta, colors.Faint)),
					ui.IconButton{TestID: "reveal-game-" + c.Game.ID, Icon: lucide.FolderOpen, Label: locales.ShowFolder(cx), Size: 28, IconSize: 15, OnPress: func() { m.revealPath(cx, c.Dir) }},
				},
			})
		}
		c := m.game.Get()
		if c != nil {
			return vstack(core.Style{}, append([]core.Node{core.View{
				TestID: "game-status",
				Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(48), Padding: core.Symmetric(8, 0)},
				Children: []core.Node{
					glyph(lucide.Check, 16, colors.Up),
					name(cx, gameName(cx, c.Game), text(c.Dir, typeMeta, colors.Faint)),
					ui.IconButton{TestID: "reveal-game", Icon: lucide.FolderOpen, Label: locales.ShowFolder(cx), Size: 28, IconSize: 15, OnPress: func() { m.revealPath(cx, c.Dir) }},
					little(ui.Button{TestID: "change-folder", Text: locales.Change(cx), Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: m.choose}),
				},
			}}, others...)...)
		}
		return core.View{
			TestID: "game-status",
			Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(48), Padding: core.Symmetric(8, 0)},
			Children: []core.Node{
				glyph(lucide.TriangleAlert, 16, colors.Danger),
				name(cx, locales.GameAny(cx), core.Text{TestID: "missing", Content: locales.GameMissing(cx), MaxLines: 1, Style: typeMeta, StyleFunc: ui.Colored(colors.Danger)}),
				little(ui.Button{TestID: "choose", Text: locales.ChooseFolder(cx), Icon: lucide.FolderOpen, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: m.choose}),
			},
		}
	})
	return core.View{
		Style:     core.Style{Padding: core.Edges{Top: 16, Left: 18, Right: 18, Bottom: 12}, Gap: 10, MinWidth: core.Pt(0)},
		StyleFunc: surface(cx),
		Children: []core.Node{
			hstack(core.Style{Gap: 10, MinHeight: core.Pt(34)},
				cardIconBadge(cx, lucide.Radar),
				core.Text{Content: locales.BattleNetCheck(cx), Role: core.RoleHeader, MaxLines: 1, Style: typeSection.Merge(grow)},
				little(ui.Button{TestID: "detect-battlenet", Text: locales.DetectAgain(cx), Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: m.detectEnvironment}),
			),
			divider(cx),
			vstack(core.Style{}, battleNetRow, divider(cx), gameRow),
		},
	}
}

func (m *model) updatesCard(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style:     core.Style{Padding: core.Edges{Top: 16, Left: 18, Right: 18, Bottom: 16}, Gap: 12, MinWidth: core.Pt(0), JustifyContent: core.JustifySpaceBetween},
		StyleFunc: surface(cx),
		Children: []core.Node{
			vstack(core.Style{Gap: 12},
				hstack(core.Style{Gap: 10, MinHeight: core.Pt(34)},
					cardIconBadge(cx, lucide.RefreshCw),
					core.Text{Content: locales.CheckUpdates(cx), Role: core.RoleHeader, MaxLines: 1, Style: typeSection.Merge(grow)},
					textFunc(func() string {
						if at := m.checkedAt(); !at.IsZero() {
							return locales.CheckedAt(cx, at.Local())
						}
						return ""
					}, typeMeta.Merge(core.Style{FlexShrink: core.NoShrink}), colors.Faint),
				),
				divider(cx),
				core.Dynamic(func(cx *core.Scope) core.Node {
					checking := m.checking.Get()
					updates := m.updates()
					switch {
					case checking:
						return core.View{
							TestID: "updates-status",
							Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(44)},
							Children: []core.Node{
								ui.Spinner{Size: 18, Label: locales.Loading(cx)},
								text(locales.CheckingUpdates(cx), typeLead.Merge(core.Style{FontWeight: ui.Semibold}), colors.Text),
							},
						}
					case len(updates) > 0:
						var icons []core.Node
						for i, id := range updates {
							if i == 5 {
								break
							}
							icons = append(icons, m.plinth(plinth{addon: m.about(id), height: 32, style: core.Style{Width: core.Pt(32), Height: core.Pt(32), CornerRadius: 8}}))
						}
						return core.View{
							TestID: "updates-status",
							Style:  core.Style{Gap: 10, Padding: core.Symmetric(4, 0)},
							Children: []core.Node{
								hstack(core.Style{Gap: 8},
									glyph(lucide.ArrowUp, 17, func() core.Color { return accentMark(cx) }),
									text(locales.Updates(cx, len(updates)), typeLead.Merge(core.Style{FontWeight: ui.Semibold}), colors.Text),
								),
								hstack(core.Style{Gap: 6}, icons...),
							},
						}
					default:
						return core.View{
							TestID: "updates-status",
							Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(44)},
							Children: []core.Node{
								glyph(lucide.Check, 18, colors.Up),
								text(locales.AllCurrent(cx), typeLead.Merge(core.Style{FontWeight: ui.Semibold}), colors.Text),
							},
						}
					}
				}),
			),
			core.Dynamic(func(cx *core.Scope) core.Node {
				updates := m.updates()
				var actions []core.Node
				if len(updates) > 0 {
					actions = append(actions,
						big(ui.Button{TestID: "update-all", Text: locales.UpdateAll(cx), Disabled: m.busy, OnPress: func() { m.updateAddons(m.updates()) }}),
						big(ui.Button{TestID: "show-updates", Text: locales.ShowUpdates(cx), Variant: ui.ButtonSecondary, OnPress: func() { m.filter.Set(filterUpdates); m.show(pageInstalled) }}),
					)
				}
				actions = append(actions, big(ui.Button{
					TestID:   "check",
					Text:     locales.CheckUpdates(cx),
					Icon:     lucide.RefreshCw,
					Variant:  ui.ButtonSecondary,
					Busy:     m.checking.Get,
					Disabled: func() bool { return m.busy() || m.checking.Get() },
					OnPress:  m.checkNow,
				}))
				return hstack(core.Style{Gap: 8, Wrap: core.Wrap}, actions...)
			}),
		},
	}
}
