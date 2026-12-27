// Package app is the window: its pages, its menu and what they do with the game.
package app

import (
	"context"
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/updater/updatehttp"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/network"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
)

// New is the app as players run it, for nsgo.Run.
func New() (func(*core.Scope), error) {
	cat, err := catalog.Builtin()
	if err != nil {
		return nil, err
	}
	index, err := setup.Index()
	if err != nil {
		return nil, err
	}
	return window(deps{catalog: cat, index: index, connect: connect, test: test, discover: client.Discover, detectBattleNet: client.DiscoverBattleNet, installing: installing}), nil
}

// connect reaches GitHub over the player's proxy, with a prefix for downloads. The app's own updates take the same proxy.
func connect(cfg network.Config, prefix string) setup.Source {
	http := network.New(cfg)
	updatehttp.Use(http)
	return source.Any{GitHub: source.GitHub{HTTP: http, Prefix: prefix}}
}

// test tries the addresses the app needs.
func test(ctx context.Context, cfg network.Config) []network.Result {
	return network.Test(ctx, network.New(cfg), []string{"https://api.github.com", "https://github.com"})
}

// window is the app over d: its menu and main window.
func window(d deps) func(*core.Scope) {
	return func(app *core.Scope) {
		if d.cache == "" {
			d.cache = filepath.Join(app.CacheDir(), "downloads")
		}
		if d.packs == "" {
			d.packs = filepath.Join(app.DataDir(), "packs")
		}
		if d.every == 0 {
			d.every = freshFor
		}
		m := newModel(app, d)
		app.Effect(func() { desktop.SetApplicationMenu(app, m.menu(app)) })
		nsgo.SetMainView(app, m.view)
	}
}
