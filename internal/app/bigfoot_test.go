package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/packs"
)

// obtain installs an addon from the library, pressing replace if it asks.
func obtain(t *testing.T, app *nsgotest.App, game, id string, replaces bool) {
	t.Helper()
	visit(app, "browse")
	fill(app, "id:search", id)
	app.WaitFor("id:install-"+id, wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:install-" + id) })
	app.Press("id:install-" + id)
	if replaces {
		app.WaitFor("id:replace", wait)
		settle(app)
		app.Screenshot("replace-with-" + id)
		app.Press("id:replace")
	}
	app.WaitUntil(wait, func() bool { return strings.Contains(" "+on(t, game)+" ", " "+id+" ") })
	// The window reads the game again after the disk has changed.
	app.WaitFor("id:installed-"+id, wait)
}

// TestCollection installs BigFoot, which brings folders of addons the library has too, so that one has to go for the other.
func TestCollection(t *testing.T) {
	game := newGame(t)
	app := startWith(t, deps{index: staleIndex(t)}, newSource("v1"), game, "zh-Hans")
	obtain(t, app, game, "plater", false)
	obtain(t, app, game, "dbm", false)
	obtain(t, app, game, "bigfoot", true)
	if got := on(t, game); got != "bigfoot plater" {
		t.Fatalf("got %q", got)
	}
	if got := installed(t, game); got != "BigFoot BigFootChat DBM-Core Plater" {
		t.Fatalf("the game holds %q", got)
	}
	obtain(t, app, game, "dbm", true)
	if got := installed(t, game); got != "DBM-Core Plater" {
		t.Fatalf("the game holds %q", got)
	}

	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Undo(false); err != nil {
		t.Fatal(err)
	}
	if got := on(t, game) + ": " + installed(t, game); got != "bigfoot plater: BigFoot BigFootChat DBM-Core Plater" {
		t.Fatalf("undone to %q", got)
	}
}

// TestCollectionPack switches to BigFoot as a pack and back to one that shares a folder with it.
func TestCollectionPack(t *testing.T) {
	game := newGame(t)
	app := startWith(t, deps{index: staleIndex(t)}, newSource("v1"), game, "zh-Hans")
	installPack(t, app, "raid")
	before := on(t, game)
	for _, to := range []string{"bigfoot-pack", "raid"} {
		visit(app, to)
		app.WaitFor("id:pack-"+to, wait)
		app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-" + to) })
		settle(app)
		app.Screenshot("switch-to-" + to)
		app.Press("id:pack-" + to)
		app.WaitFor("id:switch", wait)
		settle(app)
		app.Press("id:switch")
		app.WaitFor("id:current-"+to, wait)
		want := before
		if to == "bigfoot-pack" {
			want = "bigfoot cell gathermate2 plater skada"
		}
		if got := on(t, game); got != want {
			t.Fatalf("%s: got %q, want %q", to, got, want)
		}
	}
}

// TestCollectionFails keeps the addon that would be replaced when the download fails.
func TestCollectionFails(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	app := startWith(t, deps{index: staleIndex(t)}, src, game, "zh-Hans")
	obtain(t, app, game, "dbm", false)
	src.broken.Store("bigfoot-wow/forever")
	visit(app, "browse")
	fill(app, "id:search", "bigfoot")
	app.WaitFor("id:install-bigfoot", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:install-bigfoot") })
	app.Press("id:install-bigfoot")
	app.WaitFor("id:replace", wait)
	settle(app)
	app.Press("id:replace")
	app.WaitUntil(wait, func() bool { return src.breaks.Load() > 0 && app.Exists("id:install-bigfoot") })
	settle(app)
	if got := on(t, game); got != "dbm" {
		t.Fatalf("got %q", got)
	}
}

// TestCollectionZip adds a zip file that shares a folder with BigFoot. It says what goes, and is no version of BigFoot.
func TestCollectionZip(t *testing.T) {
	game := newGame(t)
	app := startWith(t, deps{index: staleIndex(t)}, newSource("v1"), game, "zh-Hans")
	obtain(t, app, game, "bigfoot", false)
	zip := filepath.Join(t.TempDir(), "dbm.zip")
	if err := writeZip(zip, "v9", "DBM-Core", "DBM-GUI"); err != nil {
		t.Fatal(err)
	}
	app.DropFiles("id:shell", "file://"+zip)
	app.WaitFor("id:review-replaces", wait)
	settle(app)
	app.Screenshot("review-replaces")
	app.Press("id:review-install")
	app.WaitUntil(wait, func() bool { return on(t, game) == "local:DBM-Core" })
	if got := installed(t, game); got != "DBM-Core DBM-GUI" {
		t.Fatalf("the game holds %q", got)
	}
}

// TestCollectionRequires fetches what an addon needs when it only came with the collection that goes.
func TestCollectionRequires(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	src.bigfoot = []string{"DBM-Raids-Forever"}
	app := startWith(t, deps{index: staleIndex(t)}, src, game, "zh-Hans")
	obtain(t, app, game, "bigfoot", false)
	obtain(t, app, game, "dbm-raids", true)
	if got := on(t, game) + ": " + installed(t, game); got != "dbm dbm-raids: DBM-Core DBM-Raids-Forever" {
		t.Fatalf("got %q", got)
	}
}

// TestCollectionHidden asks after the download when only the archive shows that two addons share a folder.
func TestCollectionHidden(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	plater, _ := src.cat.Addon("plater")
	src.hidden = map[string][]string{plater.GitHub: {"BigFootChat"}}
	app := startWith(t, deps{index: staleIndex(t)}, src, game, "zh-Hans")
	obtain(t, app, game, "bigfoot", false)
	obtain(t, app, game, "plater", true)
	if got := on(t, game) + ": " + installed(t, game); got != "plater: BigFootChat Plater" {
		t.Fatalf("got %q", got)
	}
}

// TestCollectionUpdate updates everything when the collection and an addon it brings were taken over separately.
func TestCollectionUpdate(t *testing.T) {
	game := newGame(t)
	for _, f := range []string{"BigFoot", "BigFootChat", "DBM-Core", "Plater"} {
		putAddon(t, game, f, "## Interface: 16001\n## Title: "+f+"\n## Version: 0.1\n")
	}
	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	src := newSource("v1")
	src.bigfoot = []string{"DBM-GUI", "DBM-StatusBarTimers", "Decursive", "HandyNotes", "WhisperPop"}
	var take []client.Adoption
	for id, folders := range map[string][]string{"bigfoot": {"BigFoot", "BigFootChat"}, "dbm": {"DBM-Core"}, "plater": {"Plater"}} {
		a, _ := src.cat.Addon(id)
		take = append(take, client.Adoption{ID: id, Name: a.Name, Repo: a.RepoFor(c.Game), Version: "0.1", Folders: folders})
	}
	if _, err := c.Apply(client.Change{Kind: client.KindAdopt, Label: "x", Adopt: take}); err != nil {
		t.Fatal(err)
	}
	app := startWith(t, deps{index: staleIndex(t)}, src, game, "zh-Hans")
	visit(app, "installed")
	app.WaitFor("id:update-all", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:update-all") })
	app.Press("id:update-all")
	app.WaitFor("id:replace", wait)
	settle(app)
	app.Screenshot("update-replaces")
	app.Press("id:replace")
	app.WaitUntil(wait, func() bool { return on(t, game) == "bigfoot plater" })
	if got := installed(t, game); got != "BigFoot BigFootChat DBM-Core DBM-GUI DBM-StatusBarTimers Decursive HandyNotes Plater WhisperPop" {
		t.Fatalf("the game holds %q", got)
	}
}

// TestCollectionAdopt takes over a collection as one addon with all it brings.
func TestCollectionAdopt(t *testing.T) {
	game := newGame(t)
	for _, f := range []string{"BigFoot", "BigFootChat", "DBM-Core", "Plater"} {
		putAddon(t, game, f, "## Interface: 16001\n## Title: "+f+"\n## Version: 0.1\n")
	}
	app := startWith(t, deps{index: staleIndex(t)}, newSource("v1"), game, "zh-Hans")
	visit(app, "installed")
	app.WaitFor("id:adopt", wait)
	app.Press("id:adopt")
	app.WaitFor("id:adopt-now", wait)
	settle(app)
	app.Press("id:adopt-now")
	app.WaitUntil(wait, func() bool { return on(t, game) == "bigfoot plater" })
	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	state, err := c.State()
	if err != nil || !slices.Contains(state.Addons["bigfoot"].Folders, "DBM-Core") {
		t.Fatalf("got %+v, %v", state.Addons["bigfoot"], err)
	}
}

// TestCollectionInPack installs a shared pack that names BigFoot and an addon it brings.
func TestCollectionInPack(t *testing.T) {
	game, dir := newGame(t), t.TempDir()
	mine, err := packs.Store{Dir: dir}.Save(packs.Pack{Name: "Mine", Entries: []packs.Entry{{ID: "dbm"}, {ID: "bigfoot"}, {ID: "plater"}}})
	if err != nil {
		t.Fatal(err)
	}
	app := startWith(t, deps{index: staleIndex(t), packs: dir}, newSource("v1"), game, "zh-Hans")
	visit(app, mine.ID)
	app.WaitFor("id:pack-"+mine.ID, wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-" + mine.ID) })
	app.Press("id:pack-" + mine.ID)
	app.WaitFor("id:switch", wait)
	settle(app)
	app.Screenshot("pack-leaves-out")
	app.Press("id:switch")
	app.WaitFor("id:current-"+mine.ID, wait)
	if got := on(t, game); got != "bigfoot plater" {
		t.Fatalf("got %q", got)
	}
}

// TestCollectionGone says that a locked version cannot be repaired once its author replaced it and its download is gone.
func TestCollectionGone(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	app := startWith(t, deps{index: staleIndex(t)}, src, game, "zh-Hans")
	obtain(t, app, game, "bigfoot", false)
	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(c.SetPin("bigfoot", "v1"), os.RemoveAll(filepath.Join(game, "Interface", "AddOns", "BigFoot"))); err != nil {
		t.Fatal(err)
	}
	src.version.Store("v2")
	app = startWith(t, deps{index: staleIndex(t)}, src, game, "zh-Hans")
	app.WaitFor("id:nav-manage", wait)
	visit(app, "installed")
	app.WaitFor("id:repair-bigfoot", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:repair-bigfoot") })
	app.Press("id:repair-bigfoot")
	app.WaitUntil(wait, func() bool {
		return slices.ContainsFunc(app.Texts(), func(s string) bool { return strings.Contains(s, "不再提供这个版本") })
	})
}
