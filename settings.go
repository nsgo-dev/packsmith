package main

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/houko/packsmith/internal/look"
	"github.com/houko/packsmith/internal/network"
	"github.com/houko/packsmith/internal/source"
	"github.com/houko/packsmith/locales"
)

// looks are the appearances to choose from, by the name each is saved under.
var looks = map[string]core.Appearance{"": core.AppearanceSystem, "light": core.AppearanceLight, "dark": core.AppearanceDark}

// sizes are the bytes on disk the settings can free or show.
type sizes struct{ downloads, backups int64 }

// setLocale and setLook apply a choice and keep it. A save that fails loses it only at the next launch.
func (m *model) setLocale(locale string) {
	m.cx.SetLocale(locale)
	_ = m.locale.Set(locale)
}

func (m *model) setLook(name string) {
	m.cx.SetAppearance(looks[name])
	_ = m.appearance.Set(name)
}

// measure reads how much disk the downloads and the backups take.
func (m *model) measure() {
	c := m.game.GetUntracked()
	go func() {
		var s sizes
		s.downloads = dirSize(m.cache)
		if c != nil {
			s.backups = dirSize(filepath.Dir(c.Backups()))
		}
		m.cx.Post(func() { m.sizes.Set(s) })
	}()
}

// clearDownloads deletes the archives kept so that installing again needs no download.
func (m *model) clearDownloads() {
	if m.busy() {
		return
	}
	if err := os.RemoveAll(m.cache); err != nil {
		m.err.Set(err)
	}
	m.measure()
}

// setLink reaches GitHub another way from the next request on.
func (m *model) setLink(link connection) {
	_ = m.link.Set(link)
	m.source = m.connect(link.Config, strings.TrimSpace(link.Prefix))
}

// dirSize adds up the files below dir. What cannot be read counts as nothing, since the size only informs.
func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
		return nil
	})
	return n
}

func (m *model) settingsPage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	noGame := func() bool { return m.game.Get() == nil }
	number := func(value func() int64) core.Node {
		return textFunc(func() string { return megabytes(value()) }, typeText.Merge(core.Style{FontVariant: core.FontTabularNums}), colors.Faint)
	}
	reveal := func(id string, dir func() string, disabled func() bool) core.Node {
		return ui.IconButton{TestID: id, Icon: lucide.FolderOpen, Label: locales.ShowFolder(cx), Size: 32, IconSize: 16, Disabled: disabled, OnPress: func() { m.revealPath(cx, dir()) }}
	}
	general := list(cx,
		setting(name(cx, locales.Language(cx)), ui.Select[string]{TestID: "language", Label: locales.Language(cx), Style: selectStyle, Value: m.locale.Get, OnChange: m.setLocale,
			Options: []ui.Option[string]{{Value: "", Label: locales.FollowSystem(cx)}, {Value: "zh-Hans", Label: "简体中文"}, {Value: "en", Label: "English"}}}),
		m.lookChoice(cx),
	)
	game := list(cx, setting(
		name(cx, locales.GameFolder(cx), textFunc(func() string {
			if c := m.game.Get(); c != nil {
				return c.Dir
			}
			return locales.GameMissing(cx)
		}, typeMeta, colors.Faint)),
		reveal("reveal-game", func() string { return m.game.GetUntracked().Dir }, noGame),
		little(ui.Button{TestID: "change-folder", Text: locales.Change(cx), Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: m.choose}),
	))
	storage := list(cx,
		setting(name(cx, locales.Downloads(cx)), number(func() int64 { return m.sizes.Get().downloads }),
			little(ui.Button{TestID: "clear", Text: locales.Clear(cx), Variant: ui.ButtonSecondary, Disabled: func() bool { return m.busy() || m.sizes.Get().downloads == 0 }, OnPress: m.clearDownloads})),
		setting(name(cx, locales.Backups(cx)), number(func() int64 { return m.sizes.Get().backups }),
			reveal("reveal-backups", func() string { return filepath.Dir(m.game.GetUntracked().Backups()) }, func() bool { return noGame() || m.sizes.Get().backups == 0 })),
	)
	section := func(title string, body core.Node) core.Node {
		return core.View{StyleFunc: func() core.Style {
			if narrow(cx) {
				return core.Style{Gap: 6}
			}
			return core.Style{Direction: core.Row, Gap: 20}
		}, Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				if narrow(cx) {
					return core.Style{}
				}
				return core.Style{Width: core.Pt(84), Padding: core.Edges{Top: 14}, FlexShrink: core.NoShrink}
			}, Children: []core.Node{core.Text{Content: title, Role: core.RoleHeader, Style: heroText}}},
			core.View{StyleFunc: func() core.Style {
				if narrow(cx) {
					return core.Style{}
				}
				return grow
			}, Children: []core.Node{body}},
		}}
	}
	return []core.Node{vstack(core.Style{Gap: 14},
		section(locales.General(cx), general),
		section(locales.GameSection(cx), game),
		section(locales.Network(cx), m.networkCard(cx)),
		section(locales.Storage(cx), storage))}
}

var selectStyle = core.Style{Width: core.Pt(176), Height: core.Pt(32), CornerRadius: 8, AlignSelf: core.AlignCenter}

// setting is a line of the settings.
func setting(cells ...core.Node) core.Node {
	return hstack(core.Style{Gap: 10, MinHeight: core.Pt(48), Padding: core.Edges{Left: 16, Right: 14, Top: 7, Bottom: 7}}, cells...)
}

// lookChoice shows each appearance as a small window.
func (m *model) lookChoice(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	light, dark := look.Worlds["dungeon"].Light.Ground, look.Worlds["dungeon"].Dark.Ground
	option := func(id, value, title string, left, right core.Color) core.Node {
		on := func() bool { return m.appearance.Get() == value }
		block := func(x core.Points, c uint32) core.Node {
			s := at(x, 39, 24, 20)
			s.CornerRadius, s.Background = 2, core.RGB(c)
			return core.View{Style: s}
		}
		scene := at(0, 0, 112, 32)
		scene.Gradients = []core.Gradient{{Kind: core.GradientLinear, Angle: 90, Stops: []core.ColorStop{stop(core.RGB(0x3D1220), core.Pct(0)), stop(core.RGB(0xA9362B), core.Pct(45)), stop(core.RGB(0xFF9A45), core.Pct(55)), stop(core.RGB(0xA9362B), core.Pct(65)), stop(core.RGB(0x3D1220), core.Pct(100))}}}
		return ringed(cx, 2, core.View{TestID: "appearance-" + id, Role: core.RoleRadio, Label: title, Checked: on, OnPress: func(core.PressEvent) { m.setLook(value) }, Style: core.Style{Gap: 4, AlignItems: core.AlignCenter, Cursor: core.CursorPointer}, Children: []core.Node{
			core.View{Style: core.Style{Padding: core.All(2), BorderWidth: 2, CornerRadius: 12}, StyleFunc: func() core.Style {
				if on() {
					return core.Style{BorderColor: ember}
				}
				return core.Style{BorderColor: ember.Faded(0)}
			}, Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(112), Height: core.Pt(66), CornerRadius: 8, Overflow: core.Hidden, Background: left}, Children: []core.Node{
				core.View{Style: at(56, 0, 56, 66).Merge(core.Style{Background: right})}, core.View{Style: scene}, block(12, 0x13807A), block(44, 0xFFCB1F), block(76, 0xE9546F),
			}}}},
			core.Text{Content: title, Style: typeSmall.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: func() core.Style {
				if on() {
					return core.Style{Color: colors.Text()}
				}
				return core.Style{Color: colors.Muted()}
			}},
		}})
	}
	return core.View{TestID: "appearance", Role: core.RoleRadioGroup, Label: locales.Appearance(cx), Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Edges{Left: 16, Right: 10, Top: 12, Bottom: 12}}, Children: []core.Node{
		name(cx, locales.Appearance(cx)),
		option("system", "", locales.FollowSystem(cx), light, dark), option("light", "light", locales.Light(cx), light, light), option("dark", "dark", locales.Dark(cx), dark, dark),
	}}
}

// networkCard sets how the app reaches GitHub.
func (m *model) networkCard(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	link := m.link.GetUntracked()
	mode := core.NewSignal(cx, cmp.Or(link.Config.Mode, network.System))
	proxy, prefix := core.NewSignal(cx, link.Config.Proxy), core.NewSignal(cx, link.Prefix)
	problem, result := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	testing := core.NewSignal(cx, false)
	// An address counts once it is complete, so typing it changes nothing yet.
	apply := func() bool {
		next := connection{Config: network.Config{Mode: mode.GetUntracked(), Proxy: strings.TrimSpace(proxy.GetUntracked())}, Prefix: strings.TrimSpace(prefix.GetUntracked())}
		err := source.ValidatePrefix(next.Prefix)
		if next.Config.Mode == network.Manual {
			err = errors.Join(err, network.Validate(next.Config.Proxy))
		}
		if err != nil {
			problem.Set(locales.ErrAddress(cx))
			return false
		}
		problem.Set("")
		if next != m.link.GetUntracked() {
			m.setLink(next)
		}
		return true
	}
	test := func() {
		if !apply() {
			return
		}
		testing.Set(true)
		result.Set("")
		cfg := m.link.GetUntracked().Config
		m.spawn(func(ctx context.Context) {
			results := m.test(ctx, cfg)
			m.cx.Post(func() {
				testing.Set(false)
				text := locales.Reachable(cx)
				for _, r := range results {
					if r.Err != nil {
						problem.Set(message(cx, r.Err))
						return
					}
				}
				result.Set(text)
			})
		})
	}
	field := func(id, label, hint string, value *core.Signal[string]) core.Node {
		return entry(cx, ui.Input{TestID: id, Value: value.Get, OnChange: value.Set, OnBlur: func() { apply() }, OnSubmit: func(string) { apply() }, Placeholder: hint, Label: label, Style: core.Style{Width: core.Pt(240), Height: core.Pt(32), CornerRadius: 8, AlignSelf: core.AlignCenter}})
	}
	return list(cx,
		core.Group{setting(name(cx, locales.Proxy(cx)), ui.Select[network.Mode]{TestID: "proxy-mode", Label: locales.Proxy(cx), Style: selectStyle, Value: mode.Get, OnChange: func(v network.Mode) { mode.Set(v); apply() },
			Options: []ui.Option[network.Mode]{{Value: network.System, Label: locales.FollowSystem(cx)}, {Value: network.Manual, Label: locales.ProxyManual(cx)}, {Value: network.None, Label: locales.ProxyNone(cx)}}}), core.Show{When: func() bool { return mode.Get() == network.Manual }, Then: func(cx *core.Scope) core.Node {
			return core.Group{divider(cx), setting(name(cx, locales.ProxyAddress(cx)), field("proxy", locales.ProxyAddress(cx), "http://127.0.0.1:7890", proxy))}
		}}},
		setting(name(cx, locales.Prefix(cx), core.Text{Content: locales.PrefixHint(cx), Style: typeMeta, StyleFunc: ui.Colored(colors.Faint)}), field("prefix", locales.Prefix(cx), "https://", prefix)),
		setting(core.Text{TestID: "network-result", ContentFunc: func() string { return cmp.Or(problem.Get(), result.Get()) }, Style: grow.Merge(buttonText), StyleFunc: func() core.Style {
			if problem.Get() != "" {
				return core.Style{Color: colors.Danger()}
			}
			return core.Style{Color: colors.Up()}
		}}, little(ui.Button{TestID: "test-network", Text: locales.TestConnection(cx), Variant: ui.ButtonSecondary, Busy: testing.Get, OnPress: test})),
	)
}

// revealPath shows path in the system's file manager.
func (m *model) revealPath(cx *core.Scope, path string) {
	desktop.RevealFile(cx, path, func(err error) {
		if err != nil {
			m.err.Set(err)
		}
	})
}
