package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/network"
	"github.com/nsgo-dev/packsmith/internal/packs"
)

// TestPacks installs a pack, switches to another, which turns the first one's addons off, and undoes it.
func TestPacks(t *testing.T) {
	game := newGame(t)
	putAddon(t, game, "TomTom", "## Interface: 16001\n## Title: TomTom\n## Version: 4.4.0\n")
	app := start(t, newSource("v1"), game, "zh-Hans")
	installPack(t, app, "light")
	settle(app)
	app.Screenshot("pack")
	if got := installed(t, game); got != "Bartender4 Plater Questie TomTom" {
		t.Fatalf("installed %q", got)
	}
	visit(app, "full")
	app.WaitFor("id:pack-full", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-full") })
	app.Press("id:pack-full")
	app.WaitFor("id:switch", wait)
	settle(app)
	app.Screenshot("switch")
	app.Press("id:switch")
	app.WaitFor("id:current-full", wait)
	if got := on(t, game); got != "bigwigs ellesmereui littlewigs questie" {
		t.Fatalf("switched to %q", got)
	}
	visit(app, "history")
	app.WaitFor("id:undo", wait)
	app.Press("id:undo")
	app.WaitFor("id:undo-addons", wait)
	settle(app)
	app.Screenshot("undo")
	app.Press("id:undo-addons")
	app.WaitFor("text:已撤销", wait)
	settle(app)
	app.Screenshot("history")
	if got := on(t, game); got != "bartender4 plater questie" {
		t.Fatalf("undone to %q", got)
	}
}

// TestBrowse finds an addon, learns why a well-known one is missing and installs one with what it needs.
func TestBrowse(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans")
	visit(app, "browse")
	app.WaitFor("id:addon-questie", wait)
	settle(app)
	app.Screenshot("library")
	fill(app, "id:search", "weakauras")
	app.WaitFor("id:unavailable", wait)
	settle(app)
	app.Screenshot("unavailable")
	fill(app, "id:search", "guidelime")
	app.WaitFor("id:install-guidelime", wait)
	app.Press("id:install-guidelime")
	app.WaitForGone("id:install-guidelime", wait)
	app.WaitUntil(wait, func() bool { return on(t, game) == "guidelime questie" })
	fill(app, "id:search", "zzz")
	app.WaitFor("text:没有匹配的插件", wait)
}

// TestFindsWay goes to a category, a search and an addon, and back again.
func TestFindsWay(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "zh-Hans")
	visit(app, "browse")
	app.WaitFor("id:category-bags", wait)
	app.Press("id:category-bags")
	app.WaitFor("id:addon-betterbags", wait)
	if app.Exists("id:addon-questie") {
		t.Fatal("the bags show a quest addon")
	}
	app.Press("id:nav-packs")
	app.WaitFor("id:shelf", wait)
	fill(app, "id:search", "questie")
	app.WaitFor("id:addon-questie", wait)
	app.Press("id:addon-questie")
	app.WaitFor("id:back", wait)
	settle(app)
	app.Press("id:back")
	app.WaitForGone("id:details", wait)
	if got := app.Find("id:page-title").Text; got != "“questie”" {
		t.Fatalf("went back to %q", got)
	}
	app.Press("id:clear-search")
	app.WaitUntil(wait, func() bool { return app.Find("id:page-title").Text == "插件库" })
	visit(app, "healer")
	app.WaitFor("id:back", wait)
	app.Press("id:back")
	app.WaitFor("id:shelf", wait)
}

// TestAddPack puts a pack next to the one in use, which turns off nothing but an addon that does the same job, and then switches, which keeps what was added.
func TestAddPack(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans")
	add := func(id string) {
		visit(app, id)
		app.WaitFor("id:add-pack", wait)
		app.WaitUntil(wait, func() bool { return app.Enabled("id:add-pack") })
		app.Press("id:add-pack")
	}
	installPack(t, app, "light")
	add("tank")
	app.WaitFor("id:add", wait)
	settle(app)
	app.Screenshot("add-pack")
	app.Press("id:add")
	app.WaitForGone("id:add-pack", wait)
	if got := on(t, game); got != "bartender4 bigwigs littlewigs mini-overshields quartz questie threat-plates threatclassic2" {
		t.Fatalf("after adding the tank's: %q", got)
	}
	visit(app, "packs")
	app.WaitFor("id:current-light", wait)

	// What is there already but off is only turned on.
	visit(app, "installed")
	app.WaitFor("id:switch-quartz", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:switch-quartz") })
	app.Press("id:switch-quartz")
	app.WaitUntil(wait, func() bool { return !strings.Contains(on(t, game), "quartz") })
	add("tank")
	app.WaitForGone("id:add-pack", wait)
	if got := on(t, game); !strings.Contains(got, "quartz") {
		t.Fatalf("quartz stayed off: %q", got)
	}

	visit(app, "leveling")
	app.WaitFor("id:pack-leveling", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-leveling") })
	app.Press("id:pack-leveling")
	app.WaitFor("id:switch", wait)
	settle(app)
	app.Press("id:switch")
	app.WaitFor("id:current-leveling", wait)
	if got := on(t, game); strings.Contains(got, "bartender4") || !strings.Contains(got, "threat-plates") {
		t.Fatalf("after the switch: %q", got)
	}
}

// TestShelf checks that every pack is on the packs page without scrolling sideways, however wide the window is.
func TestShelf(t *testing.T) {
	c, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []core.Points{860, 1180, 1720} {
		app := start(t, newSource("v1"), newGame(t), "zh-Hans", nsgotest.Size(width, 760))
		visit(app, "packs")
		app.WaitFor("id:shelf", wait)
		settle(app)
		var right core.Points
		side := sidebarWidthFor(width)
		for _, p := range c.Packs {
			b := app.Find("id:nav-" + p.ID).Bounds()
			if b.Origin.X < side+24 || b.Origin.X+b.Size.Width > width-24 {
				t.Errorf("at %v the book of %s is at %v", width, p.ID, b)
			}
			right = max(right, b.Origin.X+b.Size.Width)
		}
		if right < width-48 {
			t.Errorf("at %v the rows end at %v", width, right)
		}
	}
}

// TestPagesStartAtTop goes from a scrolled page to others, which must not take over how far it was scrolled.
func TestPagesStartAtTop(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "en", nsgotest.Size(860, 560))
	visit(app, "full")
	for _, next := range []string{"nav-packs", "nav-welcome", "nav-packs", "nav-leveling"} {
		settle(app)
		app.Scroll("id:page", 100)
		if app.Find("id:page").Offset.Y == 0 {
			t.Fatalf("the page before %s did not scroll", next)
		}
		app.Press("id:" + next)
		settle(app)
		if y := app.Find("id:page").Offset.Y; y != 0 {
			t.Errorf("%s opened scrolled by %v", next, y)
		}
	}
}

// TestKeepsPlace goes to an addon and back, turns one off by keyboard and resizes the window, none of which may lose the place.
func TestKeepsPlace(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans", nsgotest.Size(860, 560))
	visit(app, "full")
	app.WaitFor("id:pack-full", wait)
	settle(app)
	app.Scroll("id:page", 290)
	app.Press("id:addon-bigwigs")
	app.WaitFor("id:details", wait)
	app.Key("Escape")
	app.WaitForGone("id:details", wait)
	app.Key("Escape")
	app.WaitFor("id:shelf", wait)

	installPack(t, app, "light")
	visit(app, "installed")
	app.WaitFor("id:switch-questie", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:switch-questie") })
	app.Focus("id:switch-questie")
	app.Key("Space")
	app.WaitUntil(wait, func() bool { return on(t, game) == "bartender4 plater" })
	app.WaitUntil(wait, func() bool { return app.Enabled("id:switch-questie") })
	settle(app)
	if app.Find("id:switch-questie").Style.Outline.Width != 2 {
		t.Error("turning an addon off by keyboard loses its place")
	}
}

// TestBannerMakesRoom shows a banner above a page's buttons, not over them.
func TestBannerMakesRoom(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "zh-Hans")
	visit(app, "browse")
	app.WaitFor("id:addon-questie", wait)
	bad := filepath.Join(t.TempDir(), "bad.zip")
	if err := writeZip(bad, "1", "BiaoGe"); err != nil {
		t.Fatal(err)
	}
	app.DropFiles("id:shell", "file://"+bad)
	app.WaitFor("id:error", wait)
	settle(app)
	for _, page := range []string{"welcome", "browse", "installed", "checkup"} {
		visit(app, page)
		settle(app)
		title, banner := app.Find("id:page-title").Bounds(), app.Find("id:error").Bounds()
		if title.Origin.Y < banner.Origin.Y+banner.Size.Height {
			t.Errorf("%s: the banner at %v covers the title at %v", page, banner, title)
		}
	}
	app.Screenshot("banner")
}

// TestConflict asks before two addons do the same job.
func TestConflict(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans")
	visit(app, "browse")
	app.WaitFor("id:addon-questie", wait)
	for _, id := range []string{"bartender4", "dominos"} {
		fill(app, "id:search", id)
		app.WaitFor("id:install-"+id, wait)
		app.WaitUntil(wait, func() bool { return app.Enabled("id:install-" + id) })
		app.Press("id:install-" + id)
		if id == "dominos" {
			app.WaitFor("id:replace", wait)
			settle(app)
			app.Screenshot("conflict")
			app.Press("id:replace")
		}
		app.WaitForGone("id:install-"+id, wait)
		app.WaitForGone("id:progress-"+id, wait)
	}
	if got := on(t, game); got != "dominos" {
		t.Fatalf("on: %q", got)
	}
}

// TestManage updates, switches, repairs and uninstalls single addons.
func TestManage(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	installPack(t, start(t, src, game, "zh-Hans"), "light")
	src.version.Store("v2")
	write(t, filepath.Join(game, "Interface", "AddOns", "Plater", "Plater.toc"), "changed")

	app := start(t, src, game, "zh-Hans")
	visit(app, "installed")
	app.WaitFor("id:update-questie", wait)
	app.WaitFor("id:repair-plater", wait)
	settle(app)
	app.Screenshot("installed")
	app.Press("id:update-all")
	app.WaitForGone("id:update-all", wait)
	app.WaitForGone("id:repair-plater", wait)
	app.WaitFor("text:已更新 3 个插件", wait)

	app.Press("id:switch-questie")
	app.WaitUntil(wait, func() bool { return on(t, game) == "bartender4 plater" })
	app.WaitUntil(wait, func() bool { return app.Enabled("id:switch-questie") })
	app.Press("id:filter-off")
	app.WaitForGone("id:addon-plater", wait)
	if got := installed(t, game); got != "Bartender4 Plater" {
		t.Fatalf("the game still sees %q", got)
	}
	app.Press("id:addon-questie")
	app.WaitFor("id:uninstall", wait)
	settle(app)
	app.Screenshot("details")
	app.Press("id:uninstall")
	app.WaitFor("id:uninstall-addon", wait)
	settle(app)
	app.Screenshot("uninstall")
	app.Press("id:uninstall-addon")
	app.WaitForGone("id:addon-questie", wait)
}

// TestNeeded turns off an addon that another needs.
func TestNeeded(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "en-US")
	visit(app, "browse")
	app.WaitFor("id:addon-questie", wait)
	fill(app, "id:search", "guidelime")
	app.WaitFor("id:install-guidelime", wait)
	app.Press("id:install-guidelime")
	app.WaitUntil(wait, func() bool { return on(t, game) == "guidelime questie" })
	app.Press("id:nav-installed")
	app.WaitFor("id:switch-questie", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:switch-questie") })
	app.Press("id:switch-questie")
	app.WaitFor("id:off-all", wait)
	settle(app)
	app.Press("id:off-all")
	app.WaitUntil(wait, func() bool { return on(t, game) == "" && app.Enabled("id:switch-questie") })
}

// TestGoBack installs an older version, which then stays until it is unlocked.
func TestGoBack(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v2"), game, "zh-Hans", nsgotest.Size(940, 1100))
	installPack(t, app, "light")
	app.Press("id:addon-questie")
	app.WaitFor("id:tab-notes", wait)
	app.Press("id:tab-notes")
	app.WaitFor("id:version-v0.9", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:version-v0.9") })
	settle(app)
	app.Screenshot("versions")
	app.Press("id:version-v0.9")
	app.WaitFor("id:unlock", wait)
	if app.Exists("id:update-questie") {
		t.Fatal("a locked addon offers an update")
	}
	app.WaitUntil(wait, func() bool { return app.Enabled("id:unlock") })
	app.Press("id:unlock")
	app.WaitUntil(wait, func() bool { return app.Exists("id:update-questie") })
}

// TestOneFails installs a pack of which one addon cannot be read; the others go in.
func TestOneFails(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	src.fail.Store("Nevcairiel/Bartender4")
	for _, a := range src.cat.Addons {
		if a.ID == "bartender4" {
			src.fail.Store(a.GitHub)
		}
	}
	app := start(t, src, game, "zh-Hans")
	visit(app, "light")
	app.WaitFor("id:pack-light", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-light") })
	app.Press("id:pack-light")
	app.WaitUntil(wait, func() bool { return on(t, game) == "plater questie" })
	app.WaitForGone("id:progress-questie", wait)
	settle(app)
	app.Screenshot("one-fails")
	if !slices.ContainsFunc(app.Texts(), func(s string) bool { return strings.Contains(s, "限制了请求次数") }) {
		t.Fatalf("does not say why: %q", app.Texts())
	}
	src.fail.Store("")
	app.Press("id:install-bartender4")
	app.WaitUntil(wait, func() bool { return on(t, game) == "bartender4 plater questie" })
}

func TestCancelDownload(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	src.hold = make(chan struct{})
	app := start(t, src, game, "en-US")
	visit(app, "light")
	app.WaitFor("id:pack-light", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-light") })
	app.Press("id:pack-light")
	app.WaitUntil(wait, func() bool { return app.Exists("label:Downloading 50%") })
	settle(app)
	app.Screenshot("downloading")
	app.Press("id:cancel-questie")
	app.WaitForGone("id:progress-questie", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-light") })
	if app.Exists("id:error") {
		t.Fatalf("a cancel shows %q", app.Find("id:error").Text)
	}
	if _, err := os.Stat(filepath.Join(game, "Interface")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a cancel touched the game: %v", err)
	}
}

// TestAdopt takes over an addon the player installed by hand, then updates it.
func TestAdopt(t *testing.T) {
	game := newGame(t)
	putAddon(t, game, "Questie", "## Interface: 16001\n## Title: Questie\n## Version: 0.1\n")
	putAddon(t, game, "MyAddon", "## Interface: 16001\n## Title: My Addon\n")
	app := start(t, newSource("v1"), game, "zh-Hans")
	app.WaitFor("id:nav-installed", wait)
	app.Press("id:nav-installed")
	app.WaitFor("id:adopt", wait)
	settle(app)
	app.Screenshot("adoptable")
	app.Press("id:adopt")
	app.WaitFor("id:adopt-now", wait)
	settle(app)
	app.Screenshot("adopt")
	app.Press("id:adopt-now")
	app.WaitFor("id:update-questie", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:update-questie") })
	app.Press("id:update-questie")
	app.WaitForGone("id:update-questie", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:found-switch-MyAddon") })
	app.Press("id:found-switch-MyAddon")
	app.WaitUntil(wait, func() bool { return installed(t, game) == "Questie" && app.Enabled("id:switch-questie") })
}

// TestCheckup shows a forbidden addon first and deletes every copy of it.
func TestCheckup(t *testing.T) {
	game := newGame(t)
	putAddon(t, game, "BiaoGe", "## Interface: 16001\n## Title: BiaoGe\n")
	putAddon(t, game, "Old", "## Interface: 11507\n## Title: Old\n")
	putAddon(t, game, "Needy", "## Interface: 16001\n## Title: Needy\n## Dependencies: Questie\n")
	app := start(t, newSource("v1"), game, "zh-Hans")
	app.WaitFor("id:manage-count", wait)
	visit(app, "checkup")
	app.WaitFor("id:fix-banned-BiaoGe", wait)
	settle(app)
	app.Screenshot("checkup")
	app.Press("id:fix-banned-BiaoGe")
	app.WaitFor("id:purge", wait)
	settle(app)
	app.Press("id:purge")
	app.WaitForGone("id:fix-banned-BiaoGe", wait)
	if got := installed(t, game); got != "Needy Old" {
		t.Fatalf("left %q", got)
	}
}

// TestBackups backs settings up, brings them back, saves them to a file and reads that again.
func TestBackups(t *testing.T) {
	game := newGame(t)
	lua := func(name string) string {
		return filepath.Join(game, "WTF", "Account", "ME#1", "Realm", name, "SavedVariables", "Questie.lua")
	}
	write(t, lua("Ann"), "ann")
	write(t, lua("Bob"), "bob")
	app := start(t, newSource("v1"), game, "zh-Hans")
	visit(app, "backups")
	app.WaitFor("id:back-up", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:back-up") })
	app.Press("id:back-up")
	app.WaitFor("id:restore-0", wait)
	settle(app)
	app.Screenshot("backups")
	write(t, lua("Ann"), "broken")
	app.WaitUntil(wait, func() bool { return app.Enabled("id:restore-0") })
	app.Press("id:restore-0")
	app.WaitFor("id:restore-now", wait)
	settle(app)
	app.Screenshot("restore")
	app.Press("id:restore-now")
	read := func(name string) string { data, _ := os.ReadFile(lua(name)); return string(data) }
	app.WaitUntil(wait, func() bool { return read("Ann") == "ann" })

	out := filepath.Join(t.TempDir(), "settings.zip")
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.WaitUntil(wait, func() bool { return app.Enabled("id:restore-0") })
	app.Press("id:backup-menu-0")
	app.WaitFor("id:export-settings", wait)
	app.Press("id:export-settings")
	app.WaitUntil(wait, func() bool { _, err := os.Stat(out); return err == nil })
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: out, Name: "settings.zip"}} }
	settle(app)
	app.Press("id:backups-menu")
	app.WaitFor("id:import-settings", wait)
	app.Press("id:import-settings")
	app.WaitFor("id:restore-1", wait)

	settle(app)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:back-up") })
	app.Press("id:backups-menu")
	app.WaitFor("id:copy-settings", wait)
	app.Press("id:copy-settings")
	app.WaitFor("id:copy-now", wait)
	settle(app)
	app.Screenshot("copy")
	app.Press("id:copy-now")
	app.WaitUntil(wait, func() bool { return read("Bob") == "ann" })
}

// TestDropZip reviews a dropped zip before it goes in, and refuses a forbidden one.
func TestDropZip(t *testing.T) {
	game, dir := newGame(t), t.TempDir()
	good, bad := filepath.Join(dir, "good.zip"), filepath.Join(dir, "bad.zip")
	if err := errors.Join(writeZip(good, "1.2", "Handy"), writeZip(bad, "1", "BiaoGe")); err != nil {
		t.Fatal(err)
	}
	app := start(t, newSource("v1"), game, "zh-Hans")
	app.WaitFor("id:shell", wait)
	app.DropFiles("id:shell", "file://"+bad)
	app.WaitFor("id:error", wait)
	app.DropFiles("id:shell", "file://"+good)
	app.WaitFor("id:review-install", wait)
	settle(app)
	app.Screenshot("review")
	app.Press("id:review-install")
	app.WaitUntil(wait, func() bool { return on(t, game) == "local:Handy" })
}

// TestAddFromGitHub installs an addon the library lacks from its address.
func TestAddFromGitHub(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans")
	visit(app, "installed")
	app.WaitFor("id:add", wait)
	app.Press("id:add")
	app.WaitFor("id:address", wait)
	fill(app, "id:address", "nonsense")
	app.Press("id:find")
	app.WaitFor("id:sheet-error", wait)
	settle(app)
	app.Screenshot("add")
	fill(app, "id:address", "https://github.com/someone/Handy")
	app.Press("id:find")
	app.WaitFor("id:review-install", wait)
	settle(app)
	app.Press("id:review-install")
	app.WaitUntil(wait, func() bool { return on(t, game) == "gh:someone/Handy" })
}

// TestOwnPack saves the installed addons as a pack, shares it and reads the code in another app.
func TestOwnPack(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "zh-Hans")
	installPack(t, app, "light")
	app.Press("id:nav-installed")
	app.WaitFor("id:installed-menu", wait)
	app.Press("id:installed-menu")
	app.WaitFor("id:new-pack", wait)
	app.Press("id:new-pack")
	app.WaitFor("id:pack-name", wait)
	fill(app, "id:pack-name", "我的练级包")
	settle(app)
	app.Screenshot("new-pack")
	app.Press("id:save-pack")
	app.WaitFor("id:share", wait)
	settle(app)
	app.Screenshot("own-pack")
	app.Press("id:share")
	code := app.Clipboard
	if p, err := packs.Decode(code); err != nil || p.Name != "我的练级包" || len(p.Entries) != 3 {
		t.Fatalf("shared %+v, %v", p, err)
	}

	game := newGame(t)
	app = start(t, newSource("v1"), game, "zh-Hans")
	app.Press("id:nav-installed")
	app.WaitFor("id:installed-menu", wait)
	app.Press("id:installed-menu")
	app.WaitFor("id:import-pack", wait)
	app.Press("id:import-pack")
	app.WaitFor("id:pack-code", wait)
	fill(app, "id:pack-code", code[:len(code)-4])
	app.Press("id:read-code")
	app.WaitFor("id:sheet-error", wait)
	fill(app, "id:pack-code", code)
	app.Press("id:read-code")
	app.WaitFor("id:save-pack", wait)
	settle(app)
	app.Screenshot("import-pack")
	app.Press("id:save-pack")
	app.WaitFor("text:安装整套", wait)
	settle(app)
	app.WaitUntil(wait, func() bool { return app.Enabled("text:安装整套") })
	app.Press("text:安装整套")
	app.WaitUntil(wait, func() bool { return on(t, game) == "bartender4 plater questie" })
}

func TestNetwork(t *testing.T) {
	src := newSource("v1")
	var tried network.Config
	app := startWith(t, deps{test: func(_ context.Context, cfg network.Config) []network.Result {
		tried = cfg
		return []network.Result{{URL: "https://api.github.com", Err: network.ErrProxy}}
	}}, src, newGame(t), "zh-Hans", nsgotest.Size(940, 900))
	visit(app, "settings")
	app.WaitFor("id:proxy-mode", wait)
	app.Press("id:proxy-mode")
	app.WaitFor("id:proxy-mode-1", wait)
	app.Press("id:proxy-mode-1")
	app.WaitFor("id:proxy", wait)
	fill(app, "id:proxy", "http://127.0.0.1:7890")
	fill(app, "id:prefix", "https://mirror.example/")
	app.Press("id:test-network")
	app.WaitUntil(wait, func() bool { return strings.Contains(app.Find("id:network-result").Text, "代理") })
	settle(app)
	app.Screenshot("network")
	want := connection{network.Config{Mode: network.Manual, Proxy: "http://127.0.0.1:7890"}, "https://mirror.example/"}
	if got := src.links[len(src.links)-1]; got != want || tried != want.Config {
		t.Fatalf("connected over %+v and tried %+v", got, tried)
	}
}

func TestSettings(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans")
	installPack(t, app, "light")
	visit(app, "settings")
	app.WaitFor("id:language", wait)
	settle(app)
	app.Screenshot("settings")
	app.Press("id:appearance-dark")
	settle(app)
	app.Screenshot("settings-dark")
	app.Press("id:language")
	app.WaitFor("id:language-2", wait)
	app.Press("id:language-2")
	app.WaitFor("text:Appearance", wait)
	for key, want := range map[string]string{"locale": "en", "appearance": "dark"} {
		if saved, _ := app.Storage().GetItem(key); !strings.Contains(saved, want) {
			t.Errorf("%s is saved as %q, want %s", key, saved, want)
		}
	}
	app.WaitUntil(wait, func() bool { return app.Enabled("id:clear") })
	app.Press("id:clear")
	app.WaitUntil(wait, func() bool { return !app.Enabled("id:clear") })
	if got := installed(t, game); got != "Bartender4 Plater Questie" {
		t.Errorf("clearing downloads left %q", got)
	}
}

func TestChooseFolder(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), filepath.Join(game, "missing"), "en-US")
	app.WaitFor("id:missing", wait)
	pick := t.TempDir()
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: pick}} }
	app.Press("id:choose")
	app.WaitFor("id:error", wait)
	app.Screenshot("missing")
	pick = game
	app.Press("id:choose")
	app.WaitForGone("id:missing", wait)
	visit(app, "installed")
	app.WaitFor("id:open-folder", wait)
	if texts := app.Texts(); !slices.Contains(texts, game) {
		t.Fatalf("shows %q, want the folder %s", texts, game)
	}
}

func TestEmptyPages(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "en-US")
	for _, page := range []struct{ nav, text string }{{"installed", "No addons installed"}, {"history", "Nothing changed yet"}, {"backups", "No settings backups yet"}, {"checkup", "No problems found"}} {
		visit(app, page.nav)
		app.WaitFor("text:"+page.text, wait)
		settle(app)
		app.Screenshot("empty-" + page.nav)
	}
}

// TestRelaunchSparesGitHub launches again with what the first launch saved, while GitHub refuses.
func TestRelaunchSparesGitHub(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	app := start(t, src, game, "en-US")
	installPack(t, app, "light")
	saved, ok := app.Storage().GetItem("found")
	if !ok {
		t.Fatal("nothing was saved")
	}
	looks := src.looks.Load()
	app = start(t, src, game, "en-US", nsgotest.Storage(map[string]string{"found": saved}))
	visit(app, "installed")
	app.WaitFor("id:addon-questie", wait)
	settle(app)
	if src.looks.Load() != looks {
		t.Error("the launch read the releases again")
	}
	src.fail.Store("*")
	app.Press("id:addon-questie")
	app.WaitFor("id:uninstall", wait)
	settle(app)
	if slices.ContainsFunc(app.Texts(), func(s string) bool { return strings.Contains(s, "limiting requests") }) {
		t.Error("an installed addon shows that its older versions could not be read, which looks like the uninstall failed")
	}
	visit(app, "welcome")
	app.WaitFor("id:check", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:check") })
	app.Press("id:check")
	app.WaitUntil(wait, func() bool {
		return slices.ContainsFunc(app.Texts(), func(s string) bool { return strings.Contains(s, "limiting requests") })
	})
}

// TestTellsOfUpdates publishes a release while the app is open.
func TestTellsOfUpdates(t *testing.T) {
	src := newSource("v1")
	app := startWith(t, deps{every: 200 * time.Millisecond}, src, newGame(t), "zh-Hans")
	installPack(t, app, "light")
	visit(app, "history")
	src.version.Store("v2")
	app.WaitFor("text:3 个插件有更新", wait)
	settle(app)
	app.Screenshot("told")
	app.Press("text:查看")
	app.WaitFor("id:update-questie", wait)
}

// TestGameOpen changes addons while a process that looks like the game runs, then quits it, which backs the settings up.
func TestGameOpen(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("stands in for the game by its name in macOS's process list")
	}
	game := newGame(t)
	write(t, filepath.Join(game, "WTF", "Config.wtf"), "SET x")
	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	wow := &exec.Cmd{Path: "/bin/sleep", Args: []string{filepath.Join(c.Dir, "World of Warcraft"), "60"}}
	if err := wow.Start(); err != nil {
		t.Fatal(err)
	}
	quit := sync.OnceFunc(func() { _ = wow.Process.Kill(); _ = wow.Wait() })
	t.Cleanup(quit)

	app := start(t, newSource("v1"), game, "zh-Hans")
	installPack(t, app, "light")
	app.WaitUntil(wait, func() bool {
		return slices.ContainsFunc(app.Texts(), func(s string) bool { return strings.Contains(s, "/reload") })
	})
	visit(app, "welcome")
	settle(app)
	app.Screenshot("running")
	if app.Exists("id:battlenet") {
		t.Error("offers to open Battle.net while the game is open")
	}
	write(t, filepath.Join(game, "WTF", "Config.wtf"), "SET y")
	quit()
	app.WaitFor("id:battlenet", wait)
	visit(app, "backups")
	app.WaitFor("text:退出游戏后自动备份", wait)
}

func TestDark(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "zh-Hans", nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-Hans", Dark: true}))
	visit(app, "browse")
	app.WaitFor("id:addon-questie", wait)
	app.Press("id:addon-questie")
	app.WaitFor("id:details", wait)
	app.WaitFor("id:addon-overview", wait)
	app.Press("id:tab-notes")
	app.WaitFor("id:notes", wait)
	settle(app)
	app.Screenshot("dark")
}

// TestElvUI switches to the ElvUI pack, which turns off what does the same jobs, also what is not of a pack.
func TestElvUI(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans")
	installPack(t, app, "light")
	visit(app, "browse")
	fill(app, "id:search", "betterbags")
	app.WaitFor("id:install-betterbags", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:install-betterbags") })
	app.Press("id:install-betterbags")
	app.WaitUntil(wait, func() bool { return strings.Contains(on(t, game), "betterbags") })
	visit(app, "elvui-pack")
	app.WaitFor("id:pack-elvui-pack", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-elvui-pack") })
	app.Press("id:pack-elvui-pack")
	app.WaitFor("id:switch", wait)
	settle(app)
	app.Press("id:switch")
	app.WaitFor("id:current-elvui-pack", wait)
	if got := on(t, game); got != "bigwigs elvui littlewigs questie" {
		t.Fatalf("switched to %q", got)
	}
}

// TestWelcomeAndSidebar verifies the sidebar navigation structure, bottom settings entry, Battle.net detection, and update check on the welcome page.
func TestWelcomeAndSidebar(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	hasBN := false
	app := startWith(t, deps{
		detectBattleNet: func() (client.BattleNet, bool) {
			if !hasBN {
				return client.BattleNet{}, false
			}
			return client.BattleNet{Path: "/Applications/Battle.net.app"}, true
		},
	}, src, game, "zh-Hans")

	for _, id := range []string{"nav-welcome", "nav-packs", "nav-browse", "nav-installed", "nav-manage"} {
		app.WaitFor("id:"+id, wait)
	}
	app.WaitFor("id:battlenet", wait)
	app.WaitFor("id:battlenet-status", wait)
	app.WaitFor("text:未检测到", wait)
	app.WaitFor("id:check", wait)

	// Re-detect picks up Battle.net once installed.
	hasBN = true
	app.WaitUntil(wait, func() bool { return app.Enabled("id:detect-battlenet") })
	app.Press("id:detect-battlenet")
	app.WaitFor("id:battlenet-status >> text:已安装", wait)

	// Bottom settings entry opens the settings page with manage sections.
	app.Press("id:nav-manage")
	app.WaitFor("id:language", wait)
	for _, id := range []string{"nav-settings", "nav-checkup", "nav-backups", "nav-history"} {
		app.WaitFor("id:"+id, wait)
	}

	// Installing a pack and checking updates from the welcome page shows updates and updates all addons.
	installPack(t, app, "light")
	visit(app, "welcome")
	src.version.Store("v2")
	app.WaitFor("id:check", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:check") })
	app.Press("id:check")
	app.WaitFor("id:update-all", wait)
	settle(app)
	app.Screenshot("welcome-updates")
	app.Press("id:update-all")
	app.WaitForGone("id:update-all", wait)
}

// TestRefinedPages verifies the overlaid sidebar without brand/footer line, welcome top-left/top-right bar,
// packs carousel without updates panel, pack detail layout, library top filters without Add button,
// addon detail tabs, installed game-version split with unified update check, and simplified settings.
func TestRefinedPages(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	write(t, filepath.Join(game, "WTF", "Account", "ME#1", "Realm", "Ann", "SavedVariables", "Questie.lua"), "ann")
	write(t, filepath.Join(game, "WTF", "Account", "ME#1", "Realm", "Bob", "SavedVariables", "Questie.lua"), "bob")
	app := start(t, src, game, "zh-Hans")

	// Sidebar: widened, overlaid over full-width stage, no logo/name inside sidebar, no bottom divider line.
	sidebar := app.Find("id:sidebar-panel")
	stage := app.Find("id:content")
	if sidebar.Bounds().Size.Width < 240 {
		t.Fatalf("sidebar width = %v, want >= 240", sidebar.Bounds().Size.Width)
	}
	if stage.Bounds().Origin.X != 0 || stage.Bounds().Size.Width != 1180 {
		t.Fatalf("stage bounds = %v, want full-width behind overlaid sidebar", stage.Bounds())
	}
	if app.Exists("id:sidebar-panel >> text:Packsmith") {
		t.Fatal("sidebar should not display the Packsmith logo/name")
	}

	// Welcome: Logo/name at top-left, Battle.net launch button at top-right.
	title := app.Find("id:page-title").Bounds()
	play := app.Find("id:battlenet").Bounds()
	if play.Origin.X <= title.Origin.X+title.Size.Width {
		t.Fatalf("expected battlenet button (%v) to the right of welcome title (%v)", play, title)
	}
	if title.Origin.Y > 120 || play.Origin.Y > 120 {
		t.Fatalf("expected welcome title (%v) and battlenet (%v) near top of hero", title, play)
	}

	// Packs: top carousel switches slides, View Pack is on the right, no check-updates panel.
	visit(app, "packs")
	app.WaitFor("id:packs-carousel", wait)
	firstTitle := app.Find("id:page-title").Text
	openPack := app.Find("id:open-pack").Bounds()
	packTitle := app.Find("id:page-title").Bounds()
	if openPack.Origin.X <= packTitle.Origin.X {
		t.Fatalf("expected open-pack (%v) to the right of pack title (%v)", openPack, packTitle)
	}
	if app.Exists("id:update-all") || app.Exists("id:check") {
		t.Fatal("packs page should not show update-check UI")
	}
	app.Press("id:carousel-next")
	app.WaitUntil(wait, func() bool { return app.Find("id:page-title").Text != firstTitle })
	app.Press("id:open-pack")
	app.WaitFor("id:back", wait)
	app.WaitFor("id:share", wait)
	app.WaitFor("id:pack-menu", wait)
	backBounds := app.Find("id:back").Bounds()
	detailTitle := app.Find("id:page-title").Bounds()
	shareBounds := app.Find("id:share").Bounds()
	if detailTitle.Origin.Y <= backBounds.Origin.Y {
		t.Fatalf("expected pack title (%v) below back button (%v)", detailTitle, backBounds)
	}
	if shareBounds.Origin.X <= detailTitle.Origin.X {
		t.Fatalf("expected pack actions (%v) on the right of pack title (%v)", shareBounds, detailTitle)
	}

	// Library: top single-select filter bar above grid, no Add Addon button.
	visit(app, "browse")
	app.WaitFor("id:categories", wait)
	app.WaitFor("id:addon-questie", wait)
	if app.Exists("id:add") {
		t.Fatal("library page should not have Add Addon button")
	}
	catsBounds := app.Find("id:categories").Bounds()
	addonBounds := app.Find("id:addon-questie").Bounds()
	if addonBounds.Origin.Y < catsBounds.Origin.Y+catsBounds.Size.Height {
		t.Fatalf("expected top filter bar (%v) above addon grid (%v)", catsBounds, addonBounds)
	}

	// Addon detail: top info + switchable Description / Release Notes tabs.
	app.Press("id:addon-questie")
	app.WaitFor("id:addon-overview", wait)
	if app.Exists("id:notes") {
		t.Fatal("release notes should be hidden while Description tab is active")
	}
	app.Press("id:tab-notes")
	app.WaitFor("id:notes", wait)
	app.Press("id:tab-overview")
	app.WaitFor("id:addon-overview", wait)
	app.Press("id:back")
	app.WaitForGone("id:details", wait)

	// Installed: game version list on left (clicking selects, does not open folder),
	// unified check-updates in top toolbar, and per-version actions on right.
	installPack(t, app, "light")
	visit(app, "installed")
	app.WaitFor("id:game-version-forever", wait)
	app.WaitFor("id:check-updates", wait)
	app.WaitFor("id:open-folder", wait)
	app.WaitFor("id:add", wait)
	app.WaitFor("id:sync-character-settings", wait)
	app.Press("id:game-version-forever")
	app.WaitFor("id:version-header-forever", wait)

	src.version.Store("v2")
	app.WaitUntil(wait, func() bool { return app.Enabled("id:check-updates") })
	app.Press("id:check-updates")
	app.WaitFor("id:update-all", wait)

	// Sync settings to another character directly from the game version page.
	app.WaitUntil(wait, func() bool { return app.Enabled("id:sync-character-settings") })
	app.Press("id:sync-character-settings")
	app.WaitFor("id:copy-now", wait)
	app.Press("id:sheet-cancel")
	app.WaitForGone("id:copy-now", wait)
}
