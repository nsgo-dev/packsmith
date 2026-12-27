package app

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"

	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

// setMirror has the app's own updates come through the player's download mirror first. The updater takes only https addresses, so with another one it goes to GitHub itself.
func (m *model) setMirror(prefix string) {
	mirror, err := source.Mirror(prefix)
	if err != nil || mirror == "" || updater.SetMirrors(m.cx, []string{mirror}) != nil {
		_ = updater.SetMirrors(m.cx, nil)
	}
}

// installing reports whether a new version of the app is being put into place, which ends in a restart.
func installing(cx *core.Scope) bool { return updater.Status(cx).Phase == updater.PhaseInstalling }

// finishBeforeUpdate lets work on the addons end before the app restarts into its new version. The player may have started it while the update was downloading.
func (m *model) finishBeforeUpdate(installing func(*core.Scope) bool) {
	updating := false
	m.cx.Effect(func() { updating = installing(m.cx) || updating })
	m.cx.OnQuitRequest(func(q *core.QuitRequest) {
		if !updating || q.Forced() || !core.Untracked(m.cx, m.busy) {
			return
		}
		quit := q.Defer()
		m.cx.Effect(func() {
			if quit != nil && !m.busy() {
				quit(true)
				quit = nil
			}
		})
	})
}

// updateLines are the lines of the settings about the app itself.
func (m *model) updateLines(cx *core.Scope) []core.Node {
	version := func() string {
		s := updater.Status(cx)
		switch {
		case s.Phase == updater.PhaseDownloading:
			return locales.Downloading(cx, strconv.Itoa(int(s.Fraction()*100)))
		case s.Phase == updater.PhaseInstalling:
			return locales.Installing(cx)
		case s.Available.Version != "":
			return locales.AppVersionNew(cx, core.App().Version, s.Available.Version)
		}
		return locales.AppVersion(cx, core.App().Version)
	}
	working := func() bool {
		p := updater.Status(cx).Phase
		return p == updater.PhaseDownloading || p == updater.PhaseInstalling
	}
	// Some builds never look for updates, such as those of nsgo dev.
	fixed := func() bool {
		managed := updater.Status(cx).Capability.Managed
		return managed != updater.ManagedSelf && managed != updater.ManagedPage
	}
	return []core.Node{
		setting(
			name(cx, "Packsmith", core.Text{TestID: "app-version", ContentFunc: version, MaxLines: 1, Style: typeMeta.Merge(core.Style{FontVariant: core.FontTabularNums}), StyleFunc: ui.Colored(ui.ColorsOf(cx).Faint)}),
			little(ui.Button{TestID: "check-app", Text: locales.CheckUpdates(cx), Variant: ui.ButtonSecondary, Disabled: working, OnPress: func() { updater.Check(cx) }}),
		),
		setting(
			name(cx, locales.AutoCheck(cx)),
			toggle(cx, "auto-check", locales.AutoCheck(cx), fixed, func() bool { return updater.Status(cx).AutomaticChecks }, func(on bool) { updater.SetAutomaticChecks(cx, on) }),
		),
	}
}
