package client

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var (
	ann = Character{"ME#1", "龙之 召唤", "安娜"}
	bob = Character{"ME#1", "龙之 召唤", "Bob"}
)

// withSettings makes a WTF folder where every file holds text.
func withSettings(t *testing.T, c *Client, text string) {
	t.Helper()
	for _, rel := range []string{
		"Config.wtf",
		"Account/ME#1/cache.md5",
		"Account/ME#1/bindings-cache.wtf",
		"Account/ME#1/macros-cache.txt",
		"Account/ME#1/edit-mode-cache-account.txt",
		"Account/ME#1/SavedVariables/Alpha.lua",
		"Account/ME#1/SavedVariables/Alpha.lua.bak",
		"Account/ME#1/SavedVariables/Beta.lua",
		"Account/ME#1/SavedVariables/Blizzard_Console.lua",
		ann.dir() + "/cache.md5",
		ann.dir() + "/layout-local.txt",
		ann.dir() + "/bindings-cache.wtf",
		ann.dir() + "/macros-cache.txt",
		ann.dir() + "/SavedVariables/Alpha.lua",
		ann.dir() + "/SavedVariables/Gamma.lua",
		bob.dir() + "/SavedVariables/Alpha.lua",
	} {
		write(t, filepath.Join(c.settings(), filepath.FromSlash(rel)), text+" "+rel)
	}
}

// differing lists the files that are not the same in a and b.
func differing(a, b map[string]string) []string {
	var out []string
	for name := range a {
		if b[name] != a[name] {
			out = append(out, name)
		}
	}
	for name := range b {
		if _, ok := a[name]; !ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func TestSnapshots(t *testing.T) {
	c := newClient(t)
	_, taken, err := c.TakeSnapshot("x", true)
	if taken || err != nil {
		t.Fatalf("took a snapshot of nothing: %v", err)
	}
	withSettings(t, c, "one")
	write(t, filepath.Join(c.settings(), "Account", "crash.lua.tmp"), "junk")
	first, taken, err := c.TakeSnapshot("quit", false)
	check(t, err)
	if !taken || first.Reason != "quit" || first.Manual || first.Bytes == 0 {
		t.Fatalf("took %+v", first)
	}
	write(t, filepath.Join(c.settings(), "Account", "ME#1", "cache.md5"), "only the game's own check changed")
	again, taken, err := c.TakeSnapshot("quit", false)
	check(t, err)
	equal(t, []any{again.ID, taken}, []any{first.ID, false})
	// A manual request keeps the identical automatic one from being thinned out.
	again, taken, err = c.TakeSnapshot("by hand", true)
	check(t, err)
	equal(t, []any{again.ID, taken, again.Manual, again.Reason}, []any{first.ID, false, true, "by hand"})
	withSettings(t, c, "two")
	second, _, err := c.TakeSnapshot("", false)
	check(t, err)
	list, err := c.Snapshots()
	check(t, err)
	if len(list) != 2 || list[0].ID != second.ID || list[1] != again {
		t.Fatalf("listed %+v", list)
	}
	check(t, c.DeleteSnapshot(first.ID))
	want(t, c.DeleteSnapshot(first.ID), ErrNoSnapshot)
	want(t, c.DeleteSnapshot("../.."), ErrNoSnapshot)
	want(t, c.RestoreSnapshot(first.ID, Part{Kind: PartAll}), ErrNoSnapshot)
}

func TestRestoreParts(t *testing.T) {
	c := newClient(t)
	withSettings(t, c, "one")
	s, _, err := c.TakeSnapshot("", true)
	check(t, err)
	original := tree(t, c.settings())
	for name, tt := range map[string]struct {
		part Part
		want []string
	}{
		"addon":     {Part{Kind: PartAddon, Addon: "alpha"}, []string{"Account/ME#1/SavedVariables/Alpha.lua", "Account/ME#1/SavedVariables/Alpha.lua.bak", bob.dir() + "/SavedVariables/Alpha.lua", ann.dir() + "/SavedVariables/Alpha.lua"}},
		"character": {Part{Kind: PartCharacter, Character: bob}, []string{bob.dir() + "/SavedVariables/Alpha.lua", bob.dir() + "/SavedVariables/New.lua"}},
		"bindings":  {Part{Kind: PartBindings}, []string{"Account/ME#1/bindings-cache.wtf", ann.dir() + "/bindings-cache.wtf"}},
		"macros":    {Part{Kind: PartMacros}, []string{"Account/ME#1/macros-cache.txt", ann.dir() + "/macros-cache.txt"}},
		"layouts":   {Part{Kind: PartLayouts}, []string{"Account/ME#1/edit-mode-cache-account.txt", ann.dir() + "/layout-local.txt"}},
	} {
		withSettings(t, c, "two")
		write(t, filepath.Join(c.settings(), bob.dir(), "SavedVariables", "New.lua"), "since then")
		before := tree(t, c.settings())
		check(t, c.RestoreSnapshot(s.ID, tt.part))
		after := tree(t, c.settings())
		slices.Sort(tt.want)
		if got := differing(before, after); !slices.Equal(got, tt.want) {
			t.Errorf("%s changed %v, want %v", name, got, tt.want)
		}
		for _, rel := range tt.want {
			equal(t, after[rel], original[rel])
		}
	}

	withSettings(t, c, "three")
	before := tree(t, c.settings())
	c.running = func(string) (bool, error) { return true, nil }
	want(t, c.RestoreSnapshot(s.ID, Part{Kind: PartAll}), ErrGameRunning)
	c.running = func(string) (bool, error) { return false, nil }
	want(t, c.RestoreSnapshot(s.ID, Part{Kind: PartAddon, Addon: "Nope"}), ErrNoSettings)
	want(t, c.RestoreSnapshot(s.ID, Part{Kind: PartAddon}), ErrNoSettings)
	want(t, c.RestoreSnapshot(s.ID, Part{Kind: "typo"}), ErrNoSettings)
	equal(t, tree(t, c.settings()), before)

	check(t, c.RestoreSnapshot(s.ID, Part{Kind: PartAll}))
	equal(t, differing(tree(t, c.settings()), original), []string{"Account/ME#1/cache.md5", ann.dir() + "/cache.md5"})
	// What was there just before the restore can be brought back, and the history shows none of this.
	list, err := c.Snapshots()
	check(t, err)
	equal(t, list[0].Reason, ReasonRestore)
	check(t, c.RestoreSnapshot(list[0].ID, Part{Kind: PartAll}))
	equal(t, tree(t, c.settings()), before)
	h, err := c.History()
	check(t, err)
	equal(t, len(h), 0)
	want(t, c.Undo(false), ErrNothingToUndo)
	ops, err := names(c.Backups())
	check(t, err)
	equal(t, len(ops), 0)
}

func TestUndoWithSettings(t *testing.T) {
	c := newClient(t)
	withSettings(t, c, "one")
	before := tree(t, c.Dir)
	put(t, c, item(t, "a", "1", "Alpha"))
	write(t, filepath.Join(c.settings(), "Config.wtf"), "changed")
	write(t, filepath.Join(c.settings(), "Account", "ME#1", "SavedVariables", "New.lua"), "new")
	check(t, c.Undo(true))
	equal(t, tree(t, c.Dir), before)

	put(t, c, item(t, "a", "1", "Alpha"))
	write(t, filepath.Join(c.settings(), "Config.wtf"), "changed")
	list, err := c.Snapshots()
	check(t, err)
	for _, s := range list {
		check(t, c.DeleteSnapshot(s.ID))
	}
	want(t, c.Undo(true), ErrNoSnapshot)
	check(t, c.Undo(false))
	equal(t, read(t, filepath.Join(c.settings(), "Config.wtf")), "changed")
}

func TestRemoveWithSettings(t *testing.T) {
	c := newClient(t)
	withSettings(t, c, "one")
	put(t, c, item(t, "a", "1", "Alpha", "Alpha_Extra"))
	before := tree(t, c.Dir)
	_, err := c.Apply(Change{Kind: KindRemove, Remove: []string{"a"}, RemoveSettings: true})
	check(t, err)
	equal(t, differing(tree(t, c.settings()), before)[0] != "", true)
	names, err := c.SettingsAddons(nil)
	check(t, err)
	equal(t, names, []string{"Beta", "Gamma"})
	check(t, c.Undo(false))
	equal(t, tree(t, c.Dir), before)
}

func TestSnapshotRetention(t *testing.T) {
	c := newClient(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local)
	c.now = func() time.Time { return now }
	config := filepath.Join(c.settings(), "Config.wtf")
	write(t, config, "manual")
	manual, _, err := c.TakeSnapshot("", true)
	check(t, err)
	for day := range 60 {
		for range 3 {
			now = now.Add(time.Hour)
			write(t, config, now.String())
			_, taken, err := c.TakeSnapshot("", false)
			check(t, err)
			if !taken {
				t.Fatalf("no snapshot on day %d", day)
			}
		}
		now = now.Add(21 * time.Hour)
	}
	list, err := c.Snapshots()
	check(t, err)
	days, weeks := map[string]int{}, 0
	for _, s := range list {
		switch age := now.Sub(s.Time); {
		case s.Manual:
			equal(t, s.ID, manual.ID)
		case age < 7*24*time.Hour:
			days[s.Time.Local().Format(time.DateOnly)]++
		case age < 31*24*time.Hour:
			weeks++
		default:
			t.Errorf("an automatic snapshot of %s is left", s.Time)
		}
	}
	if len(days) != 7 || weeks < 3 || weeks > 5 {
		t.Fatalf("kept %v days and %d weeks", days, weeks)
	}
	more := maps.Values(days)
	if slices.Max(slices.Collect(more)) != 3 || len(list) > 1+3+6+5 {
		t.Fatalf("kept %d snapshots: %v", len(list), days)
	}
	// The settings from before a change that can be undone stay, and so does the newest however old.
	it := item(t, "a", "1", "Alpha")
	write(t, config, "before the change")
	put(t, c, it)
	now = now.Add(time.Hour)
	write(t, config, "after")
	_, _, err = c.TakeSnapshot("", false)
	check(t, err)
	now = now.Add(90 * 24 * time.Hour)
	_, _, err = c.TakeSnapshot("", false)
	check(t, err)
	list, err = c.Snapshots()
	check(t, err)
	equal(t, len(list), 3)
	check(t, c.Undo(true))
	equal(t, read(t, config), "before the change")
}

func TestExportAndImport(t *testing.T) {
	c := newClient(t)
	withSettings(t, c, "one")
	s, _, err := c.TakeSnapshot("", false)
	check(t, err)
	file := filepath.Join(t.TempDir(), "move.zip")
	check(t, c.ExportSettings(s.ID, file))

	other := newClient(t)
	write(t, filepath.Join(other.settings(), "Config.wtf"), "this computer's")
	write(t, filepath.Join(other.settings(), "Account", "OTHER", "SavedVariables", "Alpha.lua"), "of another account")
	mine := tree(t, other.settings())
	in, err := other.ImportSettings(file)
	check(t, err)
	if !in.Manual || in.Reason != ReasonImport {
		t.Fatalf("imported %+v", in)
	}
	equal(t, tree(t, other.settings()), mine)
	check(t, other.RestoreSnapshot(in.ID, Part{Kind: PartAll}))
	got, exported := tree(t, other.settings()), tree(t, c.settings())
	for name, text := range mine {
		equal(t, got[name], text)
	}
	equal(t, len(got), len(exported)-3+2)
	equal(t, got[ann.dir()+"/SavedVariables/Alpha.lua"], exported[ann.dir()+"/SavedVariables/Alpha.lua"])

	for name, tt := range map[string]struct {
		files map[string]string
		want  error
	}{
		"parent path": {map[string]string{"WTF/Account/A/x.lua": "x", "WTF/../../x.lua": "x"}, ErrUnsafeArchive},
		"no settings": {map[string]string{"A/A.toc": forever, "WTF/Config.wtf": "x", "WTF/Account/cache.md5": "x", "WTF/Account/run.exe": "x"}, ErrNoSettings},
	} {
		if _, err := other.ImportSettings(archive(t, tt.files)); err == nil {
			t.Errorf("%s was imported", name)
		} else {
			want(t, err, tt.want)
		}
	}
	list, err := other.Snapshots()
	check(t, err)
	equal(t, len(list), 2)
	files, err := os.ReadDir(filepath.Dir(file))
	check(t, err)
	equal(t, len(files), 1)
}

func TestCharacters(t *testing.T) {
	c := newClient(t)
	withSettings(t, c, "one")
	// A realm without files is no character's.
	check(t, os.MkdirAll(filepath.Join(c.settings(), "Account", "ME#1", "Realm", "Empty"), 0o755))
	got, err := c.Characters()
	check(t, err)
	equal(t, got, []Character{bob, ann})
	addons, err := c.SettingsAddons(nil)
	check(t, err)
	equal(t, addons, []string{"Alpha", "Beta", "Gamma"})
	addons, err = c.SettingsAddons(&bob)
	check(t, err)
	equal(t, addons, []string{"Alpha"})
}

func TestCopyCharacter(t *testing.T) {
	c := newClient(t)
	withSettings(t, c, "one")
	before := tree(t, c.settings())
	copied := func(addons []string, more bool) []string {
		t.Helper()
		check(t, c.CopyCharacter(ann, bob, addons, more))
		after := tree(t, c.settings())
		out := differing(before, after)
		list, err := c.Snapshots()
		check(t, err)
		check(t, c.RestoreSnapshot(list[0].ID, Part{Kind: PartAll}))
		equal(t, tree(t, c.settings()), before)
		return out
	}
	to := bob.dir()
	equal(t, copied([]string{"gamma"}, false), []string{to + "/SavedVariables/Gamma.lua"})
	equal(t, copied(nil, true), []string{to + "/SavedVariables/Alpha.lua", to + "/SavedVariables/Gamma.lua", to + "/bindings-cache.wtf", to + "/macros-cache.txt"})
	want(t, c.CopyCharacter(ann, bob, []string{}, false), ErrNoSettings)
	want(t, c.CopyCharacter(ann, Character{"ME#1", "..", ".."}, nil, false), ErrNoCharacter)
	c.running = func(string) (bool, error) { return true, nil }
	want(t, c.CopyCharacter(ann, bob, nil, false), ErrGameRunning)
	equal(t, tree(t, c.settings()), before)
}
