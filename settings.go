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

func (m *model) setLook(look string) {
	m.cx.SetAppearance(looks[look])
	_ = m.appearance.Set(look)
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
	width := core.Style{Width: core.Pt(160), AlignSelf: core.AlignCenter}
	general := card(cx, 14,
		row(name(cx, locales.Language(cx), nil), ui.Select[string]{TestID: "language", Label: locales.Language(cx), Style: width, Value: m.locale.Get, OnChange: m.setLocale,
			Options: []ui.Option[string]{{Value: "", Label: locales.FollowSystem(cx)}, {Value: "zh-Hans", Label: "简体中文"}, {Value: "en", Label: "English"}}}),
		row(name(cx, locales.Appearance(cx), nil), ui.Select[string]{TestID: "appearance", Label: locales.Appearance(cx), Style: width, Value: m.appearance.Get, OnChange: m.setLook,
			Options: []ui.Option[string]{{Value: "", Label: locales.FollowSystem(cx)}, {Value: "light", Label: locales.Light(cx)}, {Value: "dark", Label: locales.Dark(cx)}}}),
	)
	button := func(id, label string, disabled func() bool, press func()) core.Node {
		return ui.Button{TestID: id, Text: label, Variant: ui.ButtonSecondary, Disabled: disabled, OnPress: press}
	}
	reveal := func(id string, dir func() string, disabled func() bool) core.Node {
		return ui.IconButton{TestID: id, Icon: lucide.FolderOpen, Label: locales.ShowFolder(cx), Size: 28, IconSize: 16, Disabled: disabled, OnPress: func() { m.revealPath(cx, dir()) }}
	}
	noGame := func() bool { return m.game.Get() == nil }
	game := card(cx, 14, row(
		name(cx, locales.GameFolder(cx), func() string {
			if c := m.game.Get(); c != nil {
				return c.Dir
			}
			return locales.GameMissing(cx)
		}),
		reveal("reveal-game", func() string { return m.game.GetUntracked().Dir }, noGame),
		button("change-folder", locales.Change(cx), m.busy, m.choose),
	))
	storage := card(cx, 14,
		row(name(cx, locales.Downloads(cx), func() string { return megabytes(m.sizes.Get().downloads) }),
			button("clear", locales.Clear(cx), func() bool { return m.busy() || m.sizes.Get().downloads == 0 }, m.clearDownloads)),
		row(name(cx, locales.Backups(cx), func() string {
			return megabytes(m.sizes.Get().backups)
		}),
			reveal("reveal-backups", func() string { return filepath.Dir(m.game.GetUntracked().Backups()) }, func() bool { return noGame() || m.sizes.Get().backups == 0 })),
	)
	section := func(title string, body core.Node) core.Node {
		return vstack(core.Style{Gap: 10}, sectionTitle(title), body)
	}
	return []core.Node{
		pageTitle(func() string { return locales.Settings(cx) }),
		section(locales.General(cx), general),
		section(locales.GameSection(cx), game),
		section(locales.Network(cx), m.networkCard(cx)),
		section(locales.Storage(cx), storage),
	}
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
	wide := core.Style{Width: core.Pt(260), AlignSelf: core.AlignCenter}
	return card(cx, 14,
		vstack(core.Style{}, row(name(cx, locales.Proxy(cx), nil), ui.Select[network.Mode]{TestID: "proxy-mode", Label: locales.Proxy(cx), Style: core.Style{Width: core.Pt(160), AlignSelf: core.AlignCenter}, Value: mode.Get, OnChange: func(v network.Mode) { mode.Set(v); apply() },
			Options: []ui.Option[network.Mode]{{Value: network.System, Label: locales.FollowSystem(cx)}, {Value: network.Manual, Label: locales.ProxyManual(cx)}, {Value: network.None, Label: locales.ProxyNone(cx)}}}),
			core.Show{When: func() bool { return mode.Get() == network.Manual }, Then: func(cx *core.Scope) core.Node {
				return vstack(core.Style{}, core.View{Style: core.Style{Height: core.Pt(1), Margin: core.Edges{Left: 14}}, StyleFunc: func() core.Style { return core.Style{Background: colors.Line()} }}, row(name(cx, locales.ProxyAddress(cx), nil), ui.Input{TestID: "proxy", Value: proxy.Get, OnChange: proxy.Set, OnBlur: func() { apply() }, OnSubmit: func(string) { apply() }, Placeholder: "http://127.0.0.1:7890", Label: locales.ProxyAddress(cx), Style: wide}))
			}}),
		row(name(cx, locales.Prefix(cx), func() string { return locales.PrefixHint(cx) }), ui.Input{TestID: "prefix", Value: prefix.Get, OnChange: prefix.Set, OnBlur: func() { apply() }, OnSubmit: func(string) { apply() }, Placeholder: "https://", Label: locales.Prefix(cx), Style: wide}),
		row(core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}, Children: []core.Node{core.Text{TestID: "network-result", ContentFunc: func() string { return cmp.Or(problem.Get(), result.Get()) }, Style: ui.TypeCaption, StyleFunc: func() core.Style {
			if problem.Get() != "" {
				return core.Style{Color: colors.Danger()}
			}
			return core.Style{Color: colors.Muted()}
		}}}}, ui.Button{TestID: "test-network", Text: locales.TestConnection(cx), Variant: ui.ButtonSecondary, Busy: testing.Get, OnPress: test}),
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
