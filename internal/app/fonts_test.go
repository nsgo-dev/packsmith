package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/packsmith/internal/client"
)

// TestFonts gives the game a font on offer, updates it and goes back to the game's own.
func TestFonts(t *testing.T) {
	game := newGame(t)
	write(t, filepath.Join(game, "WTF", "Config.wtf"), "SET textLocale \"zhCN\"\n")
	src := newSource("v1")
	app := start(t, src, game, "zh-Hans")
	app.WaitFor("id:nav-manage", wait)
	visit(app, "fonts")
	app.WaitFor("id:font-current-default", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:font-use-wenkai") })
	app.Press("id:font-use-wenkai")
	app.WaitFor("id:font-current-wenkai", wait)
	if _, err := os.Stat(filepath.Join(game, "Fonts", "ARKai_T.TTF")); err != nil {
		t.Fatal(err)
	}
	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	if f, err := c.Font(); err != nil || f != (client.Font{ID: "wenkai", Name: "霞鹜文楷", Version: "v1"}) {
		t.Fatalf("font %+v, %v", f, err)
	}

	src.version.Store("v2")
	visit(app, "history")
	visit(app, "fonts")
	app.WaitFor("id:font-update", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:font-update") })
	app.Press("id:font-update")
	app.WaitFor("id:font-current-wenkai", wait)
	if f, _ := c.Font(); f.Version != "v2" {
		t.Fatalf("font %+v after the update", f)
	}

	app.WaitUntil(wait, func() bool { return app.Enabled("id:font-use-default") })
	app.Press("id:font-use-default")
	app.WaitFor("id:font-current-default", wait)
	if left, _ := os.ReadDir(filepath.Join(game, "Fonts")); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// TestFontUnreachable leaves the game's font alone when the download fails.
func TestFontUnreachable(t *testing.T) {
	game := newGame(t)
	src := newSource("v1")
	src.fail.Store("lxgw/yozai-font")
	app := start(t, src, game, "zh-Hans")
	app.WaitFor("id:nav-manage", wait)
	visit(app, "fonts")
	app.WaitUntil(wait, func() bool { return app.Enabled("id:font-use-yozai") })
	app.Press("id:font-use-yozai")
	app.WaitFor("id:font-use-yozai", wait)
	app.WaitFor("id:font-current-default", wait)
	if _, err := os.Stat(filepath.Join(game, "Fonts")); err == nil {
		t.Fatal("the font folder was made")
	}
}
