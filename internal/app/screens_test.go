package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/packsmith/internal/game"
)

// TestScreens visits every page in each form the window takes, for the screenshots.
func TestScreens(t *testing.T) {
	for _, tt := range []struct {
		name, locale string
		width, high  core.Points
		look         string
	}{{"dark", "zh-Hans", 1180, 760, "dark"}, {"light", "zh-Hans", 1180, 760, "light"}, {"narrow", "zh-Hans", 860, 560, "dark"}, {"english", "en", 1180, 760, "dark"}, {"english-narrow", "en", 860, 560, "light"}} {
		t.Run(tt.name, func(t *testing.T) {
			game, src := newGame(t), newSource("v1.0")
			putAddon(t, game, "TellMeWhen", "## Interface: 16001\n## Title: TellMeWhen\n## Version: 12.0\n")
			putAddon(t, game, "BiaoGe", "## Interface: 16001\n## Title: BiaoGe\n## Version: 1.0\n")
			app := start(t, src, game, tt.locale, nsgotest.Size(tt.width, tt.high))
			shot := func(name string) {
				settle(app)
				app.Screenshot(tt.name + "-" + name)
			}
			visit(app, "settings")
			app.WaitFor("id:appearance-"+tt.look, wait)
			app.Press("id:appearance-" + tt.look)
			shot("settings")
			app.Press("id:nav-welcome")
			shot("welcome")
			installPack(t, app, "dungeon")
			shot("pack-current")
			app.Press("id:nav-packs")
			shot("packs-current")
			src.version.Store("v2.0")
			app.Press("id:nav-welcome")
			app.Press("id:check")
			app.WaitFor("id:update-all", wait)
			app.Advance(20e9)
			shot("welcome-updates")
			app.Press("id:nav-packs")
			shot("packs")
			app.Press("id:nav-leveling")
			shot("pack")
			app.Press("id:nav-browse")
			shot("library")
			app.Press("id:category-action-bars")
			shot("library-bars")
			fill(app, "id:search", "wa")
			shot("search")
			app.Press("id:nav-installed")
			shot("installed")
			app.Press("id:addon-bigwigs")
			app.WaitFor("id:addon-overview", wait)
			shot("addon")
			app.Press("id:tab-notes")
			app.WaitFor("id:notes", wait)
			shot("addon-notes")
			for _, section := range []string{"checkup", "backups", "history"} {
				visit(app, section)
				shot(section)
			}
		})
	}
}

// TestGameScreens shows the pages that differ with several versions of the game installed.
func TestGameScreens(t *testing.T) {
	for _, tt := range []struct {
		name, locale string
		width, high  core.Points
	}{{"games", "zh-Hans", 1180, 760}, {"games-narrow", "en", 860, 560}} {
		t.Run(tt.name, func(t *testing.T) {
			forever := newGame(t)
			for _, v := range game.All[1:] {
				addVersion(t, forever, v)
			}
			app := startWith(t, deps{index: staleIndex(t)}, newSource("v1.0"), forever, tt.locale, nsgotest.Size(tt.width, tt.high))
			shot := func(name string) {
				settle(app)
				app.Screenshot(tt.name + "-" + name)
			}
			app.WaitUntil(wait, func() bool { return app.Exists("id:game") && app.Enabled("id:game") })
			shot("welcome")
			app.Press("id:game")
			app.WaitFor("id:game-titan", wait)
			shot("menu")
			app.Press("id:game-anniversary")
			app.WaitUntil(wait, func() bool { return app.Enabled("id:game") })
			visit(app, "browse")
			shot("library")
			installPack(t, app, "dungeon")
			shot("pack")
			visit(app, "installed")
			app.WaitFor("id:version-header-anniversary", wait)
			shot("installed")
		})
	}
}

// TestImages takes the pictures of docs/images: a pack in use, with three addons of the player's own that have updates.
func TestImages(t *testing.T) {
	for _, locale := range []string{"en", "zh-Hans"} {
		for _, look := range []string{"light", "dark"} {
			name := locale[:2] + "-" + look
			t.Run(name, func(t *testing.T) {
				src := newSource("v2.0")
				app := start(t, src, newGame(t), locale)
				shot := func(page string) {
					settle(app)
					app.Screenshot(page + "-" + name)
				}
				visit(app, "settings")
				app.WaitFor("id:appearance-"+look, wait)
				app.Press("id:appearance-" + look)
				installPack(t, app, "raid")
				src.version.Store("v1.0")
				visit(app, "browse")
				app.Press("id:category-action-bars")
				for _, id := range []string{"bartender4", "masque", "tullarange"} {
					app.WaitFor("id:install-"+id, wait)
					app.Press("id:install-" + id)
					app.WaitForGone("id:install-"+id, wait)
				}
				src.version.Store("v2.0")
				app.Press("id:nav-welcome")
				app.WaitUntil(wait, func() bool { return app.Enabled("id:check") })
				app.Press("id:check")
				app.WaitFor("id:update-all", wait)
				app.Advance(20e9)
				app.Press("id:nav-packs")
				app.WaitFor("id:carousel-dot-0", wait)
				app.Press("id:carousel-dot-0") // Keeps the pack in use on show for another turn of the carousel.
				shot("home")
				app.Press("id:nav-browse")
				app.Press("id:category-action-bars")
				shot("library")
				visit(app, "damage")
				app.Hover("id:addon-plater") // The press on the shelf leaves this card hovered until the pointer goes.
				app.HoverOut()
				shot("pack")
			})
		}
	}
}
