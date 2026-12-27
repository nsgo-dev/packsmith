package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/packsmith/internal/network"
)

// released is a copy from the disk image, which reads the signed manifest and replaces itself.
var released = nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true, AutomaticChecks: true,
	Origin: core.UpdaterOrigin{Kind: core.UpdaterOriginBundle, Path: "/Applications/Packsmith.app", Writable: true}})

// newVersion is what a check finds once version 9.0 is out.
func newVersion(bool) core.UpdateCheck {
	return core.UpdateCheck{App: "Packsmith", Current: "0.3.0", Version: "9.0", URL: "https://github.com/nsgo-dev/packsmith/releases/tag/v9.0",
		Download: "https://github.com/nsgo-dev/packsmith/releases/download/v9.0/packsmith-9.0-macos-universal.dmg", SHA256: strings.Repeat("0", 64), Size: 1}
}

func TestUpdateApp(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "zh-Hans", released)
	app.ChooseMenu("Packsmith", "检查 Packsmith 更新…")
	if len(app.UpdateChecks) == 0 {
		t.Skip("the platform's own updater answers under nsgo test -target")
	}
	if a := app.Alerts(); len(a) != 1 || a[0].Title != "已是最新版本" {
		t.Fatalf("without a new version: %+v", a)
	}
	app.Answer(0)
	app.Update = newVersion
	visit(app, "settings")
	app.WaitFor("id:check-app", wait)
	app.Press("id:check-app")
	if a := app.Alerts(); len(a) != 1 || !strings.Contains(a[0].Message, "9.0") {
		t.Fatalf("with a new version: %+v", a)
	}
	app.Answer(1)
	if got := app.Find("id:app-version").Text; !strings.Contains(got, "9.0 可用") || app.Restarts != 0 {
		t.Errorf("after Later the settings say %q, with %d restarts", got, app.Restarts)
	}
}

// TestUpdateWaits quits for an update while addons download: the app goes only once they are in the game.
func TestUpdateWaits(t *testing.T) {
	for _, updating := range []bool{true, false} {
		src := newSource("v1")
		src.hold = make(chan struct{})
		game := newGame(t)
		app := startWith(t, deps{installing: func(*core.Scope) bool { return updating }}, src, game, "zh-Hans", released)
		visit(app, "light")
		app.WaitFor("id:pack-light", wait)
		app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-light") })
		app.Press("id:pack-light")
		app.RequestQuit(false)
		if !updating {
			if app.Quits != 1 {
				t.Error("without an update the app does not quit when asked")
			}
			close(src.hold)
			continue
		}
		if app.Quits != 0 {
			t.Fatal("the app quit in the middle of a change")
		}
		close(src.hold)
		app.WaitUntil(wait, func() bool { return app.Quits == 1 })
		if installed(t, game) == "" {
			t.Error("the app quit before the addons were in the game")
		}
	}
}

func TestUpdateSettings(t *testing.T) {
	quiet := deps{test: func(context.Context, network.Config) []network.Result { return nil }}
	app := startWith(t, quiet, newSource("v1"), newGame(t), "zh-Hans", released, nsgotest.Size(940, 1200))
	visit(app, "settings")
	app.WaitFor("id:auto-check", wait)
	app.Press("id:auto-check")
	if app.Find("id:auto-check").Props.Checked {
		t.Error("the app still looks for new versions")
	}
	for _, c := range []struct {
		prefix string
		want   []string
	}{
		{"https://mirror.example", []string{"https://mirror.example/"}},
		{"http://mirror.example/", nil},
		{"https://mirror.example/?url=", []string{"https://mirror.example/?url="}},
		{"", nil},
	} {
		app.Clear("id:prefix")
		if c.prefix != "" {
			app.Type("id:prefix", c.prefix)
		}
		app.Press("id:test-network")
		app.Press("id:check-app")
		app.Answer(0)
		if got := app.UpdateRequests[len(app.UpdateRequests)-1].Mirrors; !slices.Equal(got, c.want) {
			t.Errorf("with the prefix %q the mirrors are %q, want %q", c.prefix, got, c.want)
		}
	}
}

// TestDevelopmentBuild cannot turn on checks that such a build never makes.
func TestDevelopmentBuild(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "zh-Hans", nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterDevelopment}))
	visit(app, "settings")
	app.WaitFor("id:auto-check", wait)
	if app.Enabled("id:auto-check") {
		t.Error("the switch does nothing here, yet it can be pressed")
	}
}
