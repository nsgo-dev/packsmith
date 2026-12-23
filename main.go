//go:generate go run ./cmd/genicon

// Command packsmith installs World of Warcraft: Forever addon packs straight from their authors' releases, and undoes it.
package main

import (
	"log"
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/internal/source"
	"github.com/houko/packsmith/locales"
)

func main() {
	cat, err := catalog.Builtin()
	if err != nil {
		log.Fatal(err)
	}
	nsgo.Run(App(deps{catalog: cat, source: source.GitHub{}, discover: client.Discover}), nsgo.WindowSize(940, 600), nsgo.WindowMaterial(core.WindowMaterialSidebar))
}

// App is the app over d: its menu and main window.
func App(d deps) func(*core.Scope) {
	return func(app *core.Scope) {
		if d.cache == "" {
			d.cache = filepath.Join(app.CacheDir(), "downloads")
		}
		app.Effect(func() { desktop.SetApplicationMenu(app, menu(app)) })
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node { return newModel(cx, d).view(cx) })
	}
}

func menu(cx *core.Scope) []desktop.MenuItem {
	return []desktop.MenuItem{
		{Label: "Packsmith", Items: []desktop.MenuItem{
			{Role: desktop.MenuAbout}, {Separator: true},
			{Role: desktop.MenuHide}, {Role: desktop.MenuHideOthers}, {Role: desktop.MenuShowAll}, {Separator: true},
			{Role: desktop.MenuQuit},
		}},
		{Label: locales.File(cx), Items: []desktop.MenuItem{{Role: desktop.MenuClose}}},
		{Label: locales.Edit(cx), Items: []desktop.MenuItem{{Role: desktop.MenuCopy}, {Role: desktop.MenuSelectAll}}},
		{Label: locales.Window(cx), Items: []desktop.MenuItem{{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}}},
	}
}
