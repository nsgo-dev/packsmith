package client

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/packsmith/internal/game"
)

const forever = "## Interface: 16001\n"

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("got error %v, want %v", err, target)
	}
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%+v\nwant\n%+v", got, want)
	}
}

func newClient(t *testing.T) *Client {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "_forever_", ".flavor.info"), "Product Flavor!STRING:0\nwowf\n")
	return open(t, root)
}

func open(t *testing.T, root string) *Client {
	t.Helper()
	list := Versions(root)
	if len(list) == 0 {
		t.Fatal("no game")
	}
	c := list[0]
	c.running = func(string) (bool, error) { return false, nil }
	return c
}

func archive(t *testing.T, files map[string]string) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "a.zip"))
	check(t, err)
	z := zip.NewWriter(f)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w, err := z.Create(name)
		check(t, err)
		_, err = w.Write([]byte(files[name]))
		check(t, err)
	}
	check(t, errors.Join(z.Close(), f.Close()))
	return f.Name()
}

// item is an addon with one file per folder that holds its version.
func item(t *testing.T, id, version string, folders ...string) Item {
	t.Helper()
	files := map[string]string{}
	for _, f := range folders {
		files[f+"/"+f+".toc"] = forever
		files[f+"/main.lua"] = version
	}
	return Item{ID: id, Name: strings.ToUpper(id), Version: version, Archive: archive(t, files)}
}

func put(t *testing.T, c *Client, items ...Item) Result {
	t.Helper()
	res, err := c.Apply(Change{Kind: KindInstall, Put: items})
	check(t, err)
	return res
}

// tree is every file below dir, leaving out this app's own data.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == dir {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".packsmith" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	check(t, err)
	return out
}

// view is everything that makes up the player's setup: the game's files, what is off, the originals, and the state.
func view(t *testing.T, c *Client) map[string]string {
	t.Helper()
	out := tree(t, c.Dir)
	for _, dir := range []string{"disabled", "originals"} {
		for name, text := range tree(t, filepath.Join(c.data(), dir)) {
			out[dir+"/"+name] = text
		}
	}
	s, err := c.State()
	check(t, err)
	data, err := json.Marshal(s)
	check(t, err)
	out["state"] = string(data)
	return out
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	check(t, err)
	return string(data)
}

func TestOneAddonAtATime(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.addons(), "Mine", "Mine.toc"), "mine")
	res := put(t, c, item(t, "a", "1", "Alpha", "Alpha_Extra"))
	equal(t, res.New, []string{"Alpha", "Alpha_Extra"})
	put(t, c, item(t, "b", "1", "Beta"))
	first := view(t, c)
	if first["Interface/AddOns/Alpha/main.lua"] != "1" || first["Interface/AddOns/Beta/main.lua"] != "1" || first["Interface/AddOns/Mine/Mine.toc"] != "mine" {
		t.Fatalf("installed %v", first)
	}
	res = put(t, c, item(t, "a", "2", "Alpha", "Alpha_New"))
	equal(t, []any{res.New, res.Updated, res.Removed}, []any{[]string{"Alpha_New"}, []string{"Alpha"}, []string{"Alpha_Extra"}})
	res, err := c.Apply(Change{Kind: KindRemove, Label: "Alpha", Remove: []string{"a"}})
	check(t, err)
	equal(t, res.Removed, []string{"Alpha", "Alpha_New"})
	if !exists(c.AddonDir("Beta")) || exists(c.AddonDir("Alpha")) {
		t.Fatal("removing one addon changed another")
	}
	check(t, c.Undo(false))
	check(t, c.Undo(false))
	equal(t, view(t, c), first)
	h, err := c.History()
	check(t, err)
	if len(h) != 4 || h[0].Kind != KindRemove || h[0].Label != "Alpha" || !h[0].Undone || !h[1].Undone || h[2].Undone {
		t.Fatalf("history is %+v", h)
	}
	check(t, c.Undo(false))
	check(t, c.Undo(false))
	equal(t, tree(t, c.Dir), map[string]string{".flavor.info": "Product Flavor!STRING:0\nwowf\n", "Interface/AddOns/Mine/Mine.toc": "mine"})
	want(t, c.Undo(false), ErrNothingToUndo)
}

func TestPutKeepsPinPacksAndDisabled(t *testing.T) {
	c := newClient(t)
	it := item(t, "gh:o/r", "1", "Alpha")
	it.Packs = []string{"one"}
	put(t, c, it)
	check(t, c.SetPin("gh:o/r", "1"))
	res, err := c.Apply(Change{Kind: KindDisable, Disable: []string{"gh:o/r"}})
	check(t, err)
	equal(t, res.Removed, []string{"Alpha"})
	it = item(t, "gh:o/r", "2", "Alpha")
	it.Packs = []string{"two", "one"}
	res = put(t, c, it)
	if len(res.New)+len(res.Updated)+len(res.Removed) != 0 || exists(c.AddonDir("Alpha")) {
		t.Fatalf("updating an addon that is off changed the game: %+v", res)
	}
	s, err := c.State()
	check(t, err)
	a := s.Addons["gh:o/r"]
	if a.Pin != "1" || !a.Disabled || !slices.Equal(a.Packs, []string{"one", "two"}) || a.Origin != OriginRelease {
		t.Fatalf("state is %+v", a)
	}
	equal(t, read(t, filepath.Join(c.data(), "disabled", "gh%3Ao%2Fr", "Alpha", "main.lua")), "2")
	// An update can turn the addon on in the same change.
	_, err = c.Apply(Change{Kind: KindPack, Put: []Item{item(t, "gh:o/r", "3", "Alpha")}, Enable: []string{"gh:o/r"}})
	check(t, err)
	equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "3")
	want(t, c.SetPin("nope", "1"), ErrNotManaged)
}

func TestUndoAndPins(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	put(t, c, item(t, "a", "2", "Alpha"))
	check(t, c.SetPin("a", "2"))
	check(t, c.Undo(false))
	s, _ := c.State()
	equal(t, s.Addons["a"].Pin, "")
	_, err := c.Apply(Change{Kind: KindDisable, Disable: []string{"a"}})
	check(t, err)
	check(t, c.SetPin("a", "1"))
	check(t, c.Undo(false))
	s, _ = c.State()
	equal(t, s.Addons["a"].Pin, "1")
}

func TestSwitchPacksWithoutDownloads(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.settings(), "Config.wtf"), "x")
	one, two := "one", "two"
	_, err := c.Apply(Change{Kind: KindPack, Put: []Item{item(t, "a", "1", "Alpha"), item(t, "solo", "1", "Solo")}, Pack: &one})
	check(t, err)
	before := tree(t, c.Dir)
	_, err = c.Apply(Change{Kind: KindPack, Put: []Item{item(t, "b", "1", "Beta")}, Disable: []string{"a"}, Pack: &two})
	check(t, err)
	if exists(c.AddonDir("Alpha")) || !exists(c.AddonDir("Beta")) || !exists(c.AddonDir("Solo")) {
		t.Fatal("wrong addons after the switch")
	}
	res, err := c.Apply(Change{Kind: KindPack, Enable: []string{"a"}, Disable: []string{"b"}, Pack: &one})
	check(t, err)
	equal(t, []any{res.New, res.Removed}, []any{[]string{"Alpha"}, []string{"Beta"}})
	equal(t, tree(t, c.Dir), before)
	if s, _ := c.State(); s.ActivePack != "one" || !s.Addons["b"].Disabled {
		t.Fatalf("state is %+v", s)
	}
	check(t, c.Undo(false))
	if s, _ := c.State(); s.ActivePack != "two" || !s.Addons["a"].Disabled || s.Addons["b"].Disabled {
		t.Fatalf("undone to %+v", s)
	}
}

func TestNothingToDo(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	res, err := c.Apply(Change{Kind: KindEnable, Enable: []string{"a"}})
	check(t, err)
	equal(t, res, Result{})
	h, _ := c.History()
	equal(t, len(h), 1)
}

func TestFolderTaken(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Lib"))
	before := view(t, c)
	for _, ch := range []Change{
		{Put: []Item{item(t, "b", "1", "Beta", "lib")}},
		{Put: []Item{item(t, "x", "1", "New"), item(t, "y", "1", "new")}},
		{Adopt: []Adoption{{ID: "local:Lib", Name: "Local", Folders: []string{"Lib"}}}},
	} {
		_, err := c.Apply(ch)
		want(t, err, ErrFolderTaken)
		equal(t, view(t, c), before)
	}
	_, err := c.Apply(Change{Put: []Item{item(t, "b", "1", "lib")}})
	if !strings.Contains(err.Error(), "A and B") {
		t.Fatalf("both addons should be named: %v", err)
	}
	// An addon leaving in the same change makes room.
	_, err = c.Apply(Change{Put: []Item{item(t, "b", "2", "Lib")}, Remove: []string{"a"}})
	check(t, err)
	equal(t, read(t, filepath.Join(c.AddonDir("Lib"), "main.lua")), "2")
	check(t, c.Undo(false))
	equal(t, view(t, c), before)
}

func TestBadChanges(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	before := view(t, c)
	for _, ch := range []Change{
		{Remove: []string{"nope"}},
		{Enable: []string{"nope"}},
		{Remove: []string{"a"}, Put: []Item{item(t, "a", "2", "Alpha")}},
		{Remove: []string{"a"}, Disable: []string{"a"}},
		{Put: []Item{item(t, "..", "2", "Evil")}},
		{Adopt: []Adoption{{ID: "local:Gone", Folders: []string{"Gone"}}}},
	} {
		if _, err := c.Apply(ch); err == nil {
			t.Errorf("%+v was applied", ch)
		}
		equal(t, view(t, c), before)
	}
	h, _ := c.History()
	equal(t, len(h), 1)
}

// TestOriginals replaces a folder of the player's own many times and still has it at the end.
func TestOriginals(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.addons(), "alpha", "alpha.toc"), "the player's own")
	before := tree(t, c.Dir)
	put(t, c, item(t, "a", "0", "Alpha"))
	check(t, c.Undo(false))
	equal(t, tree(t, c.Dir), before)
	for range 12 {
		put(t, c, item(t, "a", "1", "Alpha"))
		c.now = func() time.Time { return time.Now().Add(100 * 24 * time.Hour) }
	}
	records, err := c.records()
	check(t, err)
	if len(records) >= 12 {
		t.Fatalf("nothing was pruned: %d changes", len(records))
	}
	equal(t, read(t, filepath.Join(c.data(), "originals", "alpha", "alpha.toc")), "the player's own")
}

func TestAdopt(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.addons(), "Alpha", "Alpha.toc"), "by hand")
	before := tree(t, c.Dir)
	_, err := c.Apply(Change{Kind: KindAdopt, Adopt: []Adoption{{ID: "a", Name: "Alpha", Repo: "o/a", Folders: []string{"alpha", "Gone"}}}})
	check(t, err)
	equal(t, tree(t, c.Dir), before)
	s, _ := c.State()
	equal(t, s.Addons["a"], Installed{Name: "Alpha", Repo: "o/a", Origin: OriginAdopted, Folders: []string{"Alpha"}})
	put(t, c, item(t, "a", "2", "Alpha"))
	equal(t, read(t, filepath.Join(c.data(), "originals", "Alpha", "Alpha.toc")), "by hand")
	check(t, c.Undo(false))
	equal(t, tree(t, c.Dir), before)
	check(t, c.Undo(false))
	s, _ = c.State()
	equal(t, len(s.Addons), 0)
	equal(t, tree(t, c.Dir), before)
}

// TestDeletedByHand changes the folders behind the app's back between all its steps.
func TestDeletedByHand(t *testing.T) {
	c := newClient(t)
	gone := func(paths ...string) {
		t.Helper()
		for _, p := range paths {
			check(t, os.RemoveAll(p))
		}
	}
	put(t, c, item(t, "a", "1", "Alpha", "Extra"))
	gone(c.AddonDir("Alpha"))
	put(t, c, item(t, "a", "2", "Alpha", "Extra"))
	gone(c.AddonDir("Alpha"), c.AddonDir("Extra"))
	_, err := c.Apply(Change{Disable: []string{"a"}})
	check(t, err)
	_, err = c.Apply(Change{Enable: []string{"a"}})
	check(t, err)
	_, err = c.Apply(Change{Remove: []string{"a"}})
	check(t, err)
	gone(filepath.Join(c.Dir, "Interface"))
	for range 5 {
		check(t, c.Undo(true))
	}
	_, err = c.History()
	check(t, err)
	s, _ := c.State()
	equal(t, len(s.Addons), 0)
	put(t, c, item(t, "a", "3", "Alpha"))
	equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "3")
}

// TestAddedByHand puts new folders where undoing wants to put old ones. The player's stay on disk.
func TestAddedByHand(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	_, err := c.Apply(Change{Remove: []string{"a"}})
	check(t, err)
	write(t, filepath.Join(c.AddonDir("Alpha"), "own.lua"), "by hand")
	check(t, c.Undo(false))
	equal(t, tree(t, c.AddonDir("Alpha")), map[string]string{"Alpha.toc": forever, "main.lua": "1"})
	equal(t, read(t, filepath.Join(c.data(), "originals", "Alpha", "own.lua")), "by hand")
	// With one kept there already, the next one stays with the change.
	_, err = c.Apply(Change{Remove: []string{"a"}})
	check(t, err)
	write(t, filepath.Join(c.AddonDir("Alpha"), "own.lua"), "newer")
	check(t, c.Undo(false))
	h, _ := c.History()
	equal(t, read(t, filepath.Join(c.op(h[0].ID), "aside", "0", "Alpha", "own.lua")), "newer")

	// Turning it back on finds a copy the player put there meanwhile.
	check(t, os.RemoveAll(filepath.Join(c.data(), "originals")))
	_, err = c.Apply(Change{Disable: []string{"a"}})
	check(t, err)
	write(t, filepath.Join(c.AddonDir("Alpha"), "own.lua"), "again")
	_, err = c.Apply(Change{Enable: []string{"a"}})
	check(t, err)
	equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "1")
	equal(t, read(t, filepath.Join(c.data(), "originals", "Alpha", "own.lua")), "again")
}

func TestStrayAndDamagedFiles(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	put(t, c, item(t, "a", "2", "Alpha"))
	put(t, c, item(t, "b", "1", "Beta"))
	for _, dir := range []string{c.Backups(), c.data(), c.addons(), c.snapshots(), filepath.Join(c.data(), "disabled"), filepath.Join(c.data(), "originals")} {
		write(t, filepath.Join(dir, ".DS_Store"), "finder")
	}
	h, err := c.History()
	check(t, err)
	write(t, filepath.Join(c.op(h[1].ID), "record.json"), `{"schema": 1, "id": "tru`)
	write(t, filepath.Join(c.op("evil"), "record.json"), `{"schema": 1, "id": "evil", "status": "done", "moves": [{"from": "../../x", "to": "Interface/x"}]}`)
	h, err = c.History()
	check(t, err)
	equal(t, len(h), 2)
	damaged, _ := names(filepath.Join(c.data(), "damaged"))
	equal(t, len(damaged), 2)
	put(t, c, item(t, "b", "2", "Beta"))
	for range 3 {
		check(t, c.Undo(false))
	}
	want(t, c.Undo(false), ErrNothingToUndo)
}

func TestDamagedState(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	put(t, c, item(t, "b", "1", "Beta"))
	good := view(t, c)
	for _, text := range []string{"", `{"schema": 1, "addo`, "null", "{}"} {
		write(t, c.statePath(), text)
		equal(t, view(t, c), good)
	}
	put(t, c, item(t, "b", "2", "Beta"))
	check(t, c.Undo(false))
	equal(t, view(t, c), good)
	// With both copies gone, the recorded changes still tell.
	write(t, c.statePath(), "x")
	write(t, c.statePath()+".bak", "x")
	equal(t, view(t, c), good)
}

func TestNewerSchema(t *testing.T) {
	for _, file := range []string{"state.json", "ops/x/record.json"} {
		t.Run(file, func(t *testing.T) {
			c := newClient(t)
			put(t, c, item(t, "a", "1", "Alpha"))
			write(t, filepath.Join(c.data(), file), `{"schema": 99, "addons": []}`)
			write(t, filepath.Join(c.settings(), "Config.wtf"), "x")
			before := tree(t, c.data())
			it := item(t, "b", "1", "Beta")
			_, applyErr := c.Apply(Change{Put: []Item{it}})
			_, recoverErr := c.Recover()
			_, _, snapErr := c.TakeSnapshot("", true)
			for _, err := range []error{applyErr, recoverErr, snapErr, c.Undo(false), c.SetPin("a", "1"), c.Purge([]string{"Alpha"})} {
				want(t, err, ErrNewerSchema)
			}
			equal(t, tree(t, c.data()), before)
			if !exists(c.AddonDir("Alpha")) || exists(c.AddonDir("Beta")) {
				t.Fatal("the game changed")
			}
		})
	}
}

// TestRunningGame changes addons while the game is open, but not the settings it would write over.
func TestRunningGame(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.settings(), "Config.wtf"), "old")
	c.running = func(string) (bool, error) { return true, nil }
	put(t, c, item(t, "a", "1", "Alpha"))
	want(t, c.Undo(true), ErrGameRunning)
	_, err := c.Apply(Change{Remove: []string{"a"}, RemoveSettings: true})
	want(t, err, ErrGameRunning)
	if !exists(c.AddonDir("Alpha")) {
		t.Fatal("a refused step took the addon away")
	}
	check(t, c.Undo(false))
	if exists(c.AddonDir("Alpha")) {
		t.Fatal("the addon is still there")
	}
}

func TestPruneChanges(t *testing.T) {
	c := newClient(t)
	now := time.Now()
	c.now = func() time.Time { return now }
	for range 8 {
		put(t, c, item(t, "a", "1", "Alpha"))
	}
	count := func() int {
		records, err := c.records()
		check(t, err)
		return len(records)
	}
	equal(t, count(), 8)
	now = now.Add(opsAge - time.Hour)
	put(t, c, item(t, "a", "2", "Alpha"))
	equal(t, count(), 9)
	now = now.Add(2 * time.Hour)
	put(t, c, item(t, "a", "3", "Alpha"))
	equal(t, count(), keepOps)
	// A sparse file stands in for large addons.
	records, _ := c.records()
	big := filepath.Join(c.op(records[1].ID), "big")
	write(t, big, "")
	check(t, os.Truncate(big, opsBytes+1))
	put(t, c, item(t, "a", "4", "Alpha"))
	put(t, c, item(t, "a", "5", "Alpha"))
	equal(t, count(), keepOps)
	// The clock going back does not change what the latest change is.
	now = now.Add(-1000 * time.Hour)
	put(t, c, item(t, "z", "1", "Zeta"))
	check(t, c.Undo(false))
	if exists(c.AddonDir("Zeta")) {
		t.Fatal("another change was undone")
	}
}

// flavor puts a version of the game into dir.
func flavor(t *testing.T, dir, code string) string {
	t.Helper()
	write(t, filepath.Join(dir, ".flavor.info"), "Product Flavor!STRING:0\n"+code+"\n")
	return dir
}

func TestOpen(t *testing.T) {
	for _, v := range game.All {
		c, err := Open(flavor(t, t.TempDir(), v.Code))
		check(t, err)
		equal(t, c.Game, v)
	}
	for _, code := range []string{"wowt", "wow_beta", ""} {
		_, err := Open(flavor(t, t.TempDir(), code))
		want(t, err, ErrNoGame)
	}
	_, err := Open(t.TempDir())
	want(t, err, ErrNoGame)
}

func TestVersions(t *testing.T) {
	ids := func(list []*Client) string {
		var out []string
		for _, c := range list {
			out = append(out, c.Game.ID)
		}
		return strings.Join(out, " ")
	}
	one, two := t.TempDir(), t.TempDir()
	flavor(t, filepath.Join(one, "_classic_era_"), "wow_classic_era")
	retail := flavor(t, filepath.Join(one, "_retail_"), "wow")
	flavor(t, filepath.Join(one, "_ptr_"), "wowt")
	flavor(t, filepath.Join(one, "_classic_"), "wowt")
	flavor(t, filepath.Join(two, "_retail_"), "wow")
	flavor(t, filepath.Join(two, "_forever_"), "wowf")
	equal(t, ids(Versions(one)), "retail era")
	equal(t, ids(Versions(filepath.Join(one, "_classic_era_"))), "era retail")
	equal(t, ids(Versions("")), "")
	equal(t, ids(Versions(t.TempDir())), "")
	// A copy under another name is known by what is in it.
	copied := flavor(t, filepath.Join(one, "My Retail"), "wow")
	equal(t, Versions(copied)[0].Dir, copied)
	equal(t, ids(Versions(copied)), "retail era")
	// The first place wins where two have the same version.
	found := discoverIn([]string{one, two})
	equal(t, ids(found), "forever retail era")
	equal(t, found[1].Dir, retail)
}

// TestApplyToAnotherVersion installs only what is made for the game in the folder.
func TestApplyToAnotherVersion(t *testing.T) {
	c := open(t, filepath.Dir(flavor(t, filepath.Join(t.TempDir(), "_retail_"), "wow")))
	_, err := c.Apply(Change{Put: []Item{item(t, "a", "1", "Alpha")}})
	want(t, err, ErrVersion)
	both := archive(t, map[string]string{"Beta/Beta.toc": "## Interface: 120107, 16001\n"})
	put(t, c, Item{ID: "b", Name: "B", Version: "1", Archive: both})
	addToGame(t, c, "Old", "## Interface: 110207\n")
	problems, err := c.Health()
	check(t, err)
	equal(t, problems, []Problem{{Kind: ProblemVersion, Folder: "Old"}})
}

func TestPurge(t *testing.T) {
	c := newClient(t)
	bad := "BiaoGe"
	write(t, filepath.Join(c.AddonDir(bad), bad+".toc"), "own")
	write(t, filepath.Join(c.AddonDir("Keep"), bad, "x.lua"), "part of another addon")
	put(t, c, item(t, "bad", "1", bad))
	put(t, c, item(t, "mixed", "1", "Mixed", "BGLite"), item(t, "bad", "2", bad))
	_, err := c.Apply(Change{Disable: []string{"bad"}})
	check(t, err)
	check(t, c.Purge([]string{"biaoge", "Nowhere"}))
	_ = filepath.WalkDir(c.Dir, func(path string, d fs.DirEntry, err error) error {
		if d.Name() == bad && !strings.Contains(path, "Keep") {
			t.Errorf("%s is left", path)
		}
		if d.Name() == "record.json" || strings.HasPrefix(d.Name(), "state.json") {
			if strings.Contains(read(t, path), `"BiaoGe"`) {
				t.Errorf("%s still names it", path)
			}
		}
		return nil
	})
	s, _ := c.State()
	if _, ok := s.Addons["bad"]; ok || len(s.Addons["mixed"].Folders) != 2 {
		t.Fatalf("state is %+v", s)
	}
	h, err := c.History()
	check(t, err)
	equal(t, len(h), 1)
	check(t, c.Undo(true))
	want(t, c.Undo(true), ErrNothingToUndo)
	if exists(c.AddonDir(bad)) || !exists(c.AddonDir("Keep")) {
		t.Fatal("undoing brought it back")
	}
	put(t, c, item(t, "mixed", "1", "Mixed", "BGLite"))
	check(t, c.Purge([]string{"Mixed"}))
	s, _ = c.State()
	equal(t, s.Addons["mixed"].Folders, []string{"BGLite"})
	check(t, c.Undo(false))
}
