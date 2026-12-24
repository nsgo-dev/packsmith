package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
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
