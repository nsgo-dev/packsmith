package client

import (
	"archive/zip"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func newClient(t *testing.T) *Client {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "_forever_", ".flavor.info"), "Product Flavor!STRING:0\nwowf\n")
	c, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	c.running = func(string) (bool, error) { return false, nil }
	return c
}

func archive(t *testing.T, files map[string]string) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "a.zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, text := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	return f.Name()
}

func addon(t *testing.T, id, folder, body string) Item {
	return Item{Addon: id, Version: body, Archive: archive(t, map[string]string{
		folder + "/" + folder + ".toc": "## Interface: 11509, 16001\r\n", folder + "/main.lua": body})}
}

// tree is every file the game sees, leaving out this app's own data.
func tree(t *testing.T, c *Client) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(c.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == c.data() {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		rel, _ := filepath.Rel(c.Dir, path)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func same(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Fatalf("files are\n%v\nwant\n%v", got, want)
	}
}

func TestInstallSwitchAndUndo(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.addons(), "Mine", "Mine.toc"), "mine")
	write(t, filepath.Join(c.addons(), "alpha", "old.lua"), "the user's own alpha")
	write(t, filepath.Join(c.settings(), "Config.wtf"), "before")
	original := tree(t, c)

	if err := c.Install("one", []Item{addon(t, "a", "Alpha", "1"), addon(t, "b", "Beta", "1")}); err != nil {
		t.Fatal(err)
	}
	first := tree(t, c)
	if first["Interface/AddOns/Alpha/main.lua"] != "1" || first["Interface/AddOns/Mine/Mine.toc"] != "mine" {
		t.Fatalf("installed %v", first)
	}
	if err := c.Install("two", []Item{addon(t, "a", "Alpha", "2")}); err != nil {
		t.Fatal(err)
	}
	second := tree(t, c)
	if _, left := second["Interface/AddOns/Beta/main.lua"]; left || second["Interface/AddOns/Alpha/main.lua"] != "2" {
		t.Fatalf("switched to %v", second)
	}
	if err := c.Undo(false); err != nil {
		t.Fatal(err)
	}
	same(t, tree(t, c), first)
	if s, _ := c.State(); s.Pack != "one" || s.Addons["b"].Version != "1" {
		t.Fatalf("state is %+v", s)
	}
	write(t, filepath.Join(c.settings(), "Config.wtf"), "after")
	if err := c.Undo(true); err != nil {
		t.Fatal(err)
	}
	same(t, tree(t, c), original)
	if err := c.Undo(true); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("got %v, want ErrNothingToUndo", err)
	}
}

// TestUndoKeepsSettings undoes only the addons unless asked for the settings too.
func TestUndoKeepsSettings(t *testing.T) {
	c := newClient(t)
	config := filepath.Join(c.settings(), "Config.wtf")
	write(t, config, "before")
	if err := c.Install("one", []Item{addon(t, "a", "Alpha", "1")}); err != nil {
		t.Fatal(err)
	}
	write(t, config, "after")
	if err := c.Undo(false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(config); string(got) != "after" {
		t.Fatalf("settings are %q", got)
	}
}

// TestRecover stops an install after each move, as a crash would, and expects the next start to put everything back.
func TestRecover(t *testing.T) {
	const moves = 4
	for stop := range moves + 1 {
		c := newClient(t)
		write(t, filepath.Join(c.addons(), "alpha", "old.lua"), "old alpha")
		write(t, filepath.Join(c.addons(), "Beta", "old.lua"), "old beta")
		original := tree(t, c)
		r := record{ID: "x", Status: pending, Moved: []string{"alpha", "Beta"}, Added: []string{"Alpha", "Beta"}}
		backup := c.backup(r.ID)
		if err := errors.Join(os.MkdirAll(filepath.Join(backup, "AddOns"), 0o755), c.save(r)); err != nil {
			t.Fatal(err)
		}
		steps := []func(){
			func() { _ = os.Rename(filepath.Join(c.addons(), "alpha"), filepath.Join(backup, "AddOns", "alpha")) },
			func() { _ = os.Rename(filepath.Join(c.addons(), "Beta"), filepath.Join(backup, "AddOns", "Beta")) },
			func() { write(t, filepath.Join(c.addons(), "Alpha", "new.lua"), "new") },
			func() { write(t, filepath.Join(c.addons(), "Beta", "new.lua"), "new") },
		}
		for _, step := range steps[:stop] {
			step()
		}
		if ok, err := c.Recover(); !ok || err != nil {
			t.Fatalf("after %d moves: %v, %v", stop, ok, err)
		}
		same(t, tree(t, c), original)
		if ok, err := c.Recover(); ok || err != nil {
			t.Fatalf("recovered twice: %v, %v", ok, err)
		}
	}
}

func TestFailedInstallChangesNothing(t *testing.T) {
	toc := "## Interface: 16001"
	for name, files := range map[string]map[string]string{
		"parent path":  {"A/A.toc": toc, "../evil.lua": "x"},
		"backslash":    {"A/A.toc": toc, `A\..\..\evil.lua`: "x"},
		"absolute":     {"A/A.toc": toc, "/evil.lua": "x"},
		"no toc":       {"A/main.lua": "x"},
		"other flavor": {"A/A.toc": "## Interface: 120107"},
		"case clash":   {"A/A.toc": toc, "a/a.toc": toc},
		"empty":        {},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClient(t)
			write(t, filepath.Join(c.addons(), "A", "old.lua"), "old")
			before := tree(t, c)
			if err := c.Install("p", []Item{{Addon: "a", Archive: archive(t, files)}}); err == nil {
				t.Fatal("installed, want an error")
			}
			same(t, tree(t, c), before)
			left, _ := filepath.Glob(filepath.Join(c.data(), "staging-*"))
			if len(left) != 0 {
				t.Fatalf("left %v behind", left)
			}
		})
	}
}

func TestInstallRefusesSharedFolders(t *testing.T) {
	c := newClient(t)
	err := c.Install("p", []Item{addon(t, "a", "Lib", "1"), addon(t, "b", "lib", "1")})
	if err == nil || !strings.Contains(err.Error(), "another addon") {
		t.Fatalf("got %v", err)
	}
}

// TestRunningGame changes addons while the game is open, but not the settings it would write over.
func TestRunningGame(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.settings(), "Config.wtf"), "old")
	c.running = func(string) (bool, error) { return true, nil }
	if err := c.Install("p", []Item{addon(t, "a", "Alpha", "1")}); err != nil {
		t.Fatal(err)
	}
	if err := c.Undo(true); !errors.Is(err, ErrGameRunning) {
		t.Errorf("undo with settings: got %v", err)
	}
	if !exists(c.AddonDir("Alpha")) {
		t.Error("the refused undo took the addon away")
	}
	if err := c.Undo(false); err != nil {
		t.Fatal(err)
	}
	if exists(c.AddonDir("Alpha")) {
		t.Error("the addon is still there")
	}
}

func TestPrune(t *testing.T) {
	c := newClient(t)
	for range KeepBackups + 2 {
		if err := c.Install("p", []Item{addon(t, "a", "Alpha", "1")}); err != nil {
			t.Fatal(err)
		}
	}
	if records, err := c.records(); err != nil || len(records) != KeepBackups {
		t.Fatalf("kept %d backups, %v", len(records), err)
	}
}

func TestOpenRejectsOtherFlavors(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".flavor.info"), "Product Flavor!STRING:0\nwow_classic\n")
	if _, err := Open(dir); !errors.Is(err, ErrNotForever) {
		t.Fatalf("got %v, want ErrNotForever", err)
	}
}

func TestOthersAndHistory(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.addons(), "ElvUI", "ElvUI.toc"), "## Interface: 16001\r\n## Title: |cff1784d1ElvUI|r\r\n## Version: 16.01\r\n")
	write(t, filepath.Join(c.addons(), "ElvUI_Options", "ElvUI_Options.toc"), "## Title: Options\n")
	write(t, filepath.Join(c.addons(), "notes.txt"), "not an addon")
	for _, pack := range []string{"one", "two"} {
		if err := c.Install(pack, []Item{addon(t, "a", "Alpha", "1")}); err != nil {
			t.Fatal(err)
		}
	}
	others, err := c.Others()
	if want := (Folder{Name: "ElvUI", Title: "ElvUI", Version: "16.01"}); err != nil || len(others) != 1 || others[0] != want {
		t.Fatalf("got %+v, %v", others, err)
	}
	if err := c.Undo(false); err != nil {
		t.Fatal(err)
	}
	h, err := c.History()
	if err != nil || len(h) != 2 || h[0].Pack != "two" || !h[0].Undone || h[1].Pack != "one" || h[1].Undone {
		t.Fatalf("got %+v, %v", h, err)
	}
}
