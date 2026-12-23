package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/houko/packsmith/internal/packs"
)

// choose opens a menu and picks from it.
func choose(app *nsgotest.App, menu, item string) {
	settle(app)
	app.Press("id:" + menu)
	app.WaitFor("id:"+item, wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:" + item) })
	app.Press("id:" + item)
}

// ready waits until a button can be pressed, and presses it.
func ready(app *nsgotest.App, id string) {
	app.WaitFor("id:"+id, wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:" + id) })
	settle(app)
	app.Press("id:" + id)
}

// TestPackFile writes a pack to a file, reads it in another app without one of its addons, renames it and deletes it.
func TestPackFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "light"+packs.Ext)
	app := start(t, newSource("v1"), newGame(t), "zh-Hans")
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	visit(app, "light")
	app.WaitFor("id:pack-info", wait)
	choose(app, "pack-menu", "export-pack")
	app.WaitUntil(wait, func() bool { p, err := packs.ReadFile(out); return err == nil && len(p.Entries) == 3 })

	dir := t.TempDir()
	app = startWith(t, deps{packs: dir}, newSource("v1"), newGame(t), "zh-Hans")
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: out, Name: filepath.Base(out)}} }
	app.Press("id:nav-installed")
	app.WaitFor("id:installed-menu", wait)
	choose(app, "installed-menu", "import-pack")
	ready(app, "pack-file")
	ready(app, "tick-plater")
	ready(app, "save-pack")
	saved := func() []packs.Pack { list, _, _ := packs.Store{Dir: dir}.List(); return list }
	app.WaitUntil(wait, func() bool { return len(saved()) == 1 && len(saved()[0].Entries) == 2 })

	app.WaitFor("id:pack-info", wait)
	choose(app, "pack-menu", "rename-pack")
	app.WaitFor("id:pack-name", wait)
	fill(app, "id:pack-name", "新名字")
	ready(app, "save-pack")
	app.WaitUntil(wait, func() bool { return len(saved()) == 1 && saved()[0].Name == "新名字" })
	settle(app)
	choose(app, "pack-menu", "remove-pack")
	ready(app, "delete-pack")
	app.WaitUntil(wait, func() bool { return len(saved()) == 0 })
	if app.Exists("id:error") {
		t.Fatal(app.Texts())
	}
}

// TestFoundAddons turns off and uninstalls addons the app did not install.
func TestFoundAddons(t *testing.T) {
	game := newGame(t)
	for _, name := range []string{"Mine", "Other"} {
		putAddon(t, game, name, "## Interface: 16001\n## Title: "+name+"\n")
	}
	app := start(t, newSource("v1"), game, "zh-Hans")
	app.Press("id:nav-installed")
	app.WaitFor("id:found-menu-Mine", wait)
	choose(app, "found-menu-Mine", "found-off")
	app.WaitUntil(wait, func() bool { return installed(t, game) == "Other" && app.Enabled("id:found-switch-Other") })
	app.WaitForGone("id:found-Mine", wait)
	choose(app, "found-menu-Other", "found-remove")
	ready(app, "uninstall-addon")
	app.WaitUntil(wait, func() bool { return installed(t, game) == "" })
	app.WaitForGone("id:found-Other", wait)
	visit(app, "history")
	ready(app, "undo")
	ready(app, "undo-addons")
	app.WaitUntil(wait, func() bool { return installed(t, game) == "Other" })
}

// TestSettingsToo uninstalls an addon with its settings, and undoes the installation of a pack with the settings changed since.
func TestSettingsToo(t *testing.T) {
	game := newGame(t)
	lua := filepath.Join(game, "WTF", "Account", "ME#1", "SavedVariables", "Questie.lua")
	read := func() string { data, _ := os.ReadFile(lua); return string(data) }
	write(t, lua, "before")
	app := start(t, newSource("v1"), game, "zh-Hans")
	installPack(t, app, "light")
	write(t, lua, "after")
	visit(app, "history")
	ready(app, "undo")
	ready(app, "undo-all")
	app.WaitUntil(wait, func() bool { return on(t, game) == "" && read() == "before" })

	installPack(t, app, "light")
	app.Press("id:nav-installed")
	ready(app, "addon-questie")
	ready(app, "uninstall")
	ready(app, "uninstall-all")
	app.WaitUntil(wait, func() bool {
		_, err := os.Stat(lua)
		return os.IsNotExist(err) && installed(t, game) == "Bartender4 Plater"
	})
}

// TestRestoreParts brings back one part of a backup at a time, and deletes the backup.
func TestRestoreParts(t *testing.T) {
	game := newGame(t)
	account := filepath.Join(game, "WTF", "Account", "ME#1")
	files := map[string]string{
		"bindings": filepath.Join(account, "bindings-cache.wtf"), "macros": filepath.Join(account, "macros-cache.txt"), "layouts": filepath.Join(account, "edit-mode-cache-account.txt"),
		"addon": filepath.Join(account, "SavedVariables", "Questie.lua"), "character": filepath.Join(account, "Realm", "Ann", "SavedVariables", "Plater.lua"),
	}
	for _, path := range files {
		write(t, path, "good")
	}
	app := start(t, newSource("v1"), game, "zh-Hans")
	visit(app, "backups")
	ready(app, "back-up")
	app.WaitFor("id:restore-0", wait)
	// Each restoration first backs up what it replaces, which moves the good backup down by one.
	for i, part := range []string{"bindings", "macros", "layouts", "addon", "character"} {
		for _, path := range files {
			write(t, path, "broken before "+part)
		}
		ready(app, "restore-"+strconv.Itoa(i))
		app.WaitFor("id:part", wait)
		choose(app, "part", "part-"+part)
		if part == "addon" {
			app.WaitFor("id:part-which-addon", wait)
			settle(app)
			app.Press("id:part-which-addon")
			settle(app)
			app.Press("text:Questie")
		}
		ready(app, "restore-now")
		app.WaitUntil(wait, func() bool { data, _ := os.ReadFile(files[part]); return string(data) == "good" })
		for other, path := range files {
			if data, _ := os.ReadFile(path); other != part && string(data) != "broken before "+part {
				t.Errorf("restoring %s also changed %s", part, other)
			}
		}
	}
	app.WaitUntil(wait, func() bool { return app.Enabled("id:back-up") })
	before := backups(app)
	choose(app, "backup-menu-0", "delete-settings")
	ready(app, "delete-backup")
	app.WaitUntil(wait, func() bool { return backups(app) == before-1 })
}

// backups counts the backups listed.
func backups(app *nsgotest.App) int {
	n := 0
	for app.Exists("id:restore-" + strconv.Itoa(n)) {
		n++
	}
	return n
}

// TestPickFiles installs an addon from a zip file, and one whose author does not mark the file for Forever.
func TestPickFiles(t *testing.T) {
	game, zip, src := newGame(t), filepath.Join(t.TempDir(), "handy.zip"), newSource("v1")
	if err := writeZip(zip, "Handy", "1.2"); err != nil {
		t.Fatal(err)
	}
	src.loose = "someone/Quiet"
	app := start(t, src, game, "zh-Hans")
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: zip, Name: "handy.zip"}} }
	visit(app, "browse")
	ready(app, "add")
	ready(app, "pick-zip")
	ready(app, "review-install")
	app.WaitUntil(wait, func() bool { return on(t, game) == "local:Handy" })

	visit(app, "browse")
	ready(app, "add")
	app.WaitFor("id:address", wait)
	fill(app, "id:address", "https://github.com/someone/Quiet")
	app.Press("id:find")
	ready(app, "file-Addon-v1.zip")
	ready(app, "review-install")
	app.WaitUntil(wait, func() bool { return on(t, game) == "gh:someone/Quiet local:Handy" })

	// Later versions are then found by the name of the file chosen.
	src.version.Store("v2")
	ready(app, "check")
	ready(app, "update-gh:someone/Quiet")
	app.WaitForGone("id:update-gh:someone/Quiet", wait)
}

// TestLinks presses what leads elsewhere: updates, a replacement for a missing addon, GitHub, Battle.net, another folder and a second look.
func TestLinks(t *testing.T) {
	game, other, src := newGame(t), newGame(t), newSource("v1")
	installPack(t, start(t, src, game, "zh-Hans"), "light")
	src.version.Store("v2")
	app := start(t, src, game, "zh-Hans")
	ready(app, "show-updates")
	app.WaitFor("id:update-questie", wait)
	ready(app, "addon-questie")
	if os.Getenv("NSGO_TEST_TARGET") == "" { // A real window would open the player's browser and Battle.net.
		ready(app, "github")
		if !slices.Contains(app.OpenedURLs, "https://github.com/Questie/Questie") {
			t.Errorf("opened %q", app.OpenedURLs)
		}
		app.Press("id:nav-home")
		app.OpenURL = func(string) bool { return false }
		ready(app, "battlenet")
		app.WaitUntil(wait, func() bool {
			return slices.ContainsFunc(app.Texts(), func(s string) bool { return strings.Contains(s, "战网") && s != "打开战网" })
		})
	}

	visit(app, "checkup")
	ready(app, "recheck")
	app.WaitUntil(wait, func() bool { return app.Enabled("id:recheck") })

	visit(app, "settings")
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: other}} }
	ready(app, "change-folder")
	app.WaitUntil(wait, func() bool { return slices.Contains(app.Texts(), other) })
	app.Press("id:nav-home")
	app.WaitForGone("id:show-updates", wait)
}
