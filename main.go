//go:generate go run ./cmd/genicon

// Command packsmith installs World of Warcraft: Forever addon packs straight from their authors' releases, and undoes it.
package main

import (
	"context"
	"log"
	"path/filepath"
	"strconv"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/network"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

func main() {
	cat, err := catalog.Builtin()
	if err != nil {
		log.Fatal(err)
	}
	index, err := setup.Index()
	if err != nil {
		log.Fatal(err)
	}
	nsgo.Run(App(deps{catalog: cat, index: index, connect: connect, test: test, discover: client.Discover, detectBattleNet: client.DiscoverBattleNet}),
		nsgo.WindowSize(1180, 760),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 860, MinHeight: 560}))
}

// connect reaches GitHub over the player's proxy, with a prefix for downloads.
func connect(cfg network.Config, prefix string) setup.Source {
	return source.Any{GitHub: source.GitHub{HTTP: network.New(cfg), Prefix: prefix}}
}

// test tries the addresses the app needs.
func test(ctx context.Context, cfg network.Config) []network.Result {
	return network.Test(ctx, network.New(cfg), []string{"https://api.github.com", "https://github.com"})
}

// App is the app over d: its menu and main window.
func App(d deps) func(*core.Scope) {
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

func (m *model) menu(cx *core.Scope) []desktop.MenuItem {
	var view []desktop.MenuItem
	n := 0
	page := func(label, id string) {
		n++
		view = append(view, desktop.MenuItem{Label: label, Shortcut: "mod+" + strconv.Itoa(n), Checkable: true, Checked: m.page.Get() == id, OnSelect: func() { m.show(id) }})
	}
	page(locales.Welcome(cx), pageWelcome)
	page(locales.Packs(cx), pagePacks)
	page(locales.Library(cx), pageBrowse)
	page(locales.InstalledAddons(cx), pageInstalled)
	view = append(view, desktop.MenuItem{Separator: true})
	page(locales.Settings(cx), pageSettings)
	page(locales.Checkup(cx), pageCheckup)
	page(locales.SettingsBackups(cx), pageBackups)
	page(locales.History(cx), pageHistory)
	view = append(view, desktop.MenuItem{Separator: true},
		desktop.MenuItem{Label: locales.Back(cx), Shortcut: "mod+[", Disabled: !m.canGoBack(), OnSelect: m.back})
	return []desktop.MenuItem{
		{Label: "Packsmith", Items: []desktop.MenuItem{
			{Role: desktop.MenuAbout}, {Separator: true},
			{Label: locales.SettingsMenu(cx), Shortcut: "mod+,", OnSelect: func() { m.show(pageSettings) }}, {Separator: true},
			{Role: desktop.MenuHide}, {Role: desktop.MenuHideOthers}, {Role: desktop.MenuShowAll}, {Separator: true},
			{Role: desktop.MenuQuit},
		}},
		{Label: locales.File(cx), Items: []desktop.MenuItem{
			{Label: locales.AddAddon(cx), Shortcut: "mod+n", OnSelect: m.addSheet},
			{Label: locales.ImportPack(cx), OnSelect: m.importSheet}, {Separator: true},
			{Label: locales.CheckUpdates(cx), Shortcut: "mod+r", OnSelect: m.checkNow},
			{Label: locales.ChooseFolder(cx), Shortcut: "mod+o", OnSelect: m.choose},
			{Separator: true}, {Role: desktop.MenuClose},
		}},
		{Label: locales.Edit(cx), Items: []desktop.MenuItem{
			{Role: desktop.MenuUndo}, {Role: desktop.MenuRedo}, {Separator: true},
			{Role: desktop.MenuCut}, {Role: desktop.MenuCopy}, {Role: desktop.MenuPaste}, {Role: desktop.MenuSelectAll}, {Separator: true},
			{Label: locales.Search(cx), Shortcut: "mod+f", OnSelect: func() { m.field.Focus() }},
		}},
		{Label: locales.View(cx), Items: view},
		{Label: locales.Window(cx), Items: []desktop.MenuItem{{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}}},
	}
}
