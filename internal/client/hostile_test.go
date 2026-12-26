package client

import (
	"errors"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/packsmith/internal/game"
)

// everyUndo undoes the latest change on copies of start, crashing before every step, and hands each recovered copy to verify.
func everyUndo(t *testing.T, start *Client, verify func(c *Client)) {
	t.Helper()
	for n := 0; ; n++ {
		dir := filepath.Join(t.TempDir(), "game")
		check(t, os.CopyFS(dir, os.DirFS(start.Dir)))
		c := open(t, dir)
		crashed := crashAt(t, c, n, func(c *Client) error { return c.Undo(false) })
		if crashed {
			_, err := c.Recover()
			check(t, err)
			if h, _ := c.History(); !h[0].Undone {
				check(t, c.Undo(false))
			}
		}
		verify(c)
		if !crashed {
			return
		}
	}
}

// TestCrashInUndoAfterDeleting deletes an updated folder by hand, so that undoing has nothing to take back there. A repeat must not take the old version just put back for the new one.
func TestCrashInUndoAfterDeleting(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha", "Extra"))
	put(t, c, item(t, "a", "2", "Alpha", "Extra"))
	check(t, os.RemoveAll(c.AddonDir("Alpha")))
	everyUndo(t, c, func(c *Client) {
		equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "1")
		equal(t, read(t, filepath.Join(c.AddonDir("Extra"), "main.lua")), "1")
	})
}

// TestUndoKeepsNewFolder checks that a folder put in the game by hand outlives the change that pushed it out.
func TestUndoKeepsNewFolder(t *testing.T) {
	c := newClient(t)
	now := time.Now()
	c.now = func() time.Time { return now }
	put(t, c, item(t, "a", "1", "Alpha"))
	_, err := c.Apply(Change{Remove: []string{"a"}})
	check(t, err)
	write(t, filepath.Join(c.AddonDir("Alpha"), "own.lua"), "by hand")
	now = now.Add(opsAge)
	check(t, c.Undo(false))
	now = now.Add(opsAge)
	for range keepOps + 1 {
		put(t, c, item(t, "b", "1", "Beta"))
	}
	equal(t, read(t, filepath.Join(c.data(), "originals", "Alpha", "own.lua")), "by hand")
}

// TestUndoRemoveKeepsNewSettings checks that settings written since the addon was removed are in a snapshot before the old ones replace them.
func TestUndoRemoveKeepsNewSettings(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	file := filepath.Join(c.settings(), "Account", "ME", "SavedVariables", "Alpha.lua")
	write(t, file, "old")
	_, err := c.Apply(Change{Remove: []string{"a"}, RemoveSettings: true})
	check(t, err)
	write(t, file, "new")
	check(t, c.Undo(false))
	equal(t, read(t, file), "old")
	all, err := c.Snapshots()
	check(t, err)
	check(t, c.RestoreSnapshot(all[0].ID, Part{Kind: PartAll}))
	equal(t, read(t, file), "new")
}

// TestSettingsBehindLinks restores settings into a folder that has since become a link out of the game.
func TestSettingsBehindLinks(t *testing.T) {
	c := newClient(t)
	outside := t.TempDir()
	put(t, c, item(t, "a", "1", "Alpha"))
	write(t, filepath.Join(c.settings(), "Config.wtf"), "config")
	account := filepath.Join(c.settings(), "Account", "ME")
	write(t, filepath.Join(account, "SavedVariables", "Alpha.lua"), "1")
	put(t, c, item(t, "a", "2", "Alpha"))
	all, err := c.Snapshots()
	check(t, err)
	check(t, os.RemoveAll(account))
	if err := os.Symlink(outside, account); err != nil {
		t.Skip(err)
	}
	want(t, c.RestoreSnapshot(all[0].ID, Part{Kind: PartAll}), ErrLinked)
	// The addons still go back, and the settings that cannot are no reason to be stuck.
	want(t, c.Undo(true), ErrLinked)
	equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "1")
	equal(t, len(tree(t, outside)), 0)
	put(t, c, item(t, "a", "3", "Alpha"))
	h, _ := c.History()
	equal(t, h[1].Undone, true)
}

// TestLinkedAddon replaces and purges a folder that is a link to a developer's copy, which must stay as it is.
func TestLinkedAddon(t *testing.T) {
	c := newClient(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "Alpha.toc"), forever)
	check(t, os.MkdirAll(c.addons(), 0o755))
	if err := os.Symlink(outside, c.AddonDir("Alpha")); err != nil {
		t.Skip(err)
	}
	put(t, c, item(t, "a", "1", "Alpha"))
	check(t, c.Undo(false))
	if to, err := os.Readlink(c.AddonDir("Alpha")); err != nil || to != outside {
		t.Fatalf("the link is gone: %q, %v", to, err)
	}
	put(t, c, item(t, "a", "1", "Alpha"))
	check(t, c.Purge([]string{"alpha"}))
	equal(t, tree(t, outside), map[string]string{"Alpha.toc": forever})
}

// readOnly makes dir refuse changes until the test ends.
func readOnly(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs directory permissions")
	}
	check(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

// TestImpossibleUndo fails to undo half way, for as long as something is in the way. The change must stay done and others possible.
func TestImpossibleUndo(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"), item(t, "b", "1", "Beta"))
	_, err := c.Apply(Change{Kind: KindDisable, Disable: []string{"a", "b"}})
	check(t, err)
	before := view(t, c)
	readOnly(t, c.path(home("a", true)))
	if c.Undo(false) == nil {
		t.Fatal("undone without the right to")
	}
	equal(t, view(t, c), before)
	put(t, c, item(t, "c", "1", "Gamma"))
	check(t, c.Undo(false))
	check(t, os.Chmod(c.path(home("a", true)), 0o755))
	check(t, c.Undo(false))
	equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "1")
}

// TestFullDisk refuses all writes of this app in the middle of a change. The folders must be back at once and not only after the next start.
func TestFullDisk(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	before := tree(t, c.Dir)
	c.step = func() {
		if !exists(c.AddonDir("Alpha")) {
			readOnly(t, c.data())
			ops, _ := filepath.Glob(filepath.Join(c.Backups(), "*"))
			readOnly(t, ops[len(ops)-1])
		}
	}
	if _, err := c.Apply(Change{Disable: []string{"a"}}); err == nil {
		t.Fatal("no error")
	}
	c.step = nil
	equal(t, tree(t, c.Dir), before)
}

// TestUndeletable leaves something this app cannot delete where it cleans up.
func TestUndeletable(t *testing.T) {
	c := newClient(t)
	stuck := filepath.Join(c.op("20200101T000000.000000000"), "new", "a", "Alpha")
	write(t, filepath.Join(stuck, "x.lua"), "x")
	readOnly(t, stuck)
	put(t, c, item(t, "a", "1", "Alpha"))
	check(t, c.Undo(false))
}

// TestLostRecord deletes the record of a change, whose folder still holds what the player had.
func TestLostRecord(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	res := put(t, c, item(t, "a", "2", "Alpha"))
	check(t, os.Remove(filepath.Join(c.op(res.ID), "record.json")))
	put(t, c, item(t, "b", "1", "Beta"))
	equal(t, read(t, filepath.Join(c.op(res.ID), "old", "a", "Alpha", "main.lua")), "1")
}

func TestAdoptAndDisable(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.AddonDir("Alpha"), "Alpha.toc"), "mine")
	before := tree(t, c.Dir)
	_, err := c.Apply(Change{Kind: KindDisable, Adopt: []Adoption{{ID: "local:Alpha", Name: "Alpha", Folders: []string{"Alpha"}}}, Disable: []string{"local:Alpha"}})
	check(t, err)
	if exists(c.AddonDir("Alpha")) {
		t.Fatal("the addon is still on")
	}
	equal(t, read(t, filepath.Join(c.path(home("local:Alpha", true)), "Alpha", "Alpha.toc")), "mine")
	check(t, c.Undo(false))
	equal(t, tree(t, c.Dir), before)
}

// TestRelink gives the folders of a managed addon to another id, as linking it to a repository does.
func TestRelink(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.AddonDir("Alpha"), "Alpha.toc"), "mine")
	before := tree(t, c.Dir)
	adopt := func(id string) Change {
		return Change{Kind: KindAdopt, Adopt: []Adoption{{ID: id, Folders: []string{"Alpha"}}}}
	}
	_, err := c.Apply(adopt("local:Alpha"))
	check(t, err)
	ch := adopt("gh:o/a")
	ch.Remove = []string{"local:Alpha"}
	_, err = c.Apply(ch)
	check(t, err)
	equal(t, tree(t, c.Dir), before)
	// Replacing it under yet another id still replaces a folder this app did not install.
	_, err = c.Apply(Change{Kind: KindInstall, Remove: []string{"gh:o/a"}, Put: []Item{item(t, "a", "1", "Alpha")}})
	check(t, err)
	equal(t, read(t, filepath.Join(c.data(), "originals", "Alpha", "Alpha.toc")), "mine")
	for range 3 {
		check(t, c.Undo(false))
	}
	equal(t, tree(t, c.Dir), before)
}

// TestCrashInPurge checks that a listed folder still in the game or in the state can be purged again after a crash.
func TestCrashInPurge(t *testing.T) {
	for n := 0; ; n++ {
		c := newClient(t)
		put(t, c, item(t, "a", "1", "Bad", "Good"))
		put(t, c, item(t, "a", "2", "Bad", "Good"))
		purge := func(c *Client) error { return c.Purge([]string{"bad"}) }
		crashed := crashAt(t, c, n, purge)
		if crashed && exists(c.AddonDir("Bad")) {
			check(t, purge(c))
		}
		s, err := c.State()
		check(t, err)
		equal(t, s.Addons["a"].Folders, []string{"Good"})
		check(t, c.Undo(false))
		equal(t, exists(c.AddonDir("Bad")), false)
		if !crashed {
			return
		}
	}
}

// TestTwoClients has a second window start while the first is in the middle of a change, which is no crash to clean up.
func TestTwoClients(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha"))
	other := open(t, c.Dir)
	started, recovered := false, make(chan error, 1)
	c.step = func() {
		if !started {
			started = true
			go func() {
				again, err := other.Recover()
				if again {
					err = errors.New("took back a running change")
				}
				recovered <- err
			}()
		}
		time.Sleep(20 * time.Millisecond)
	}
	put(t, c, item(t, "a", "2", "Alpha"))
	check(t, <-recovered)
	equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "2")
}

func TestRecoverWritesNothingNew(t *testing.T) {
	c := newClient(t)
	_, err := c.Recover()
	check(t, err)
	if exists(c.data()) {
		t.Fatal("only looking left a folder in the game")
	}
}

// TestSleepingGame is no test: TestGameRunning runs this binary with it under the game's name.
func TestSleepingGame(t *testing.T) {
	if os.Getenv("PACKSMITH_SLEEPING_GAME") == "" {
		t.Skip("only runs as a child process")
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

// TestGameRunning finds the game also when the player chose its folder through a link or in another case.
func TestGameRunning(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	dir := filepath.Join(root, "Game", game.Forever.Dir)
	exe := filepath.Join(dir, "World of Warcraft Forever.app", "Contents", "MacOS", "World of Warcraft")
	self, err := os.Executable()
	check(t, err)
	data, err := os.ReadFile(self)
	check(t, err)
	write(t, exe, "")
	check(t, os.WriteFile(exe, data, 0o755))
	check(t, os.Chmod(exe, 0o755))
	link := filepath.Join(root, "link")
	check(t, os.Symlink(dir, link))
	dirs := []string{dir, link, strings.Replace(dir, "Game", "gAME", 1)}
	for _, d := range dirs {
		running, err := gameRunning(d)
		check(t, err)
		equal(t, running, false)
	}
	game := exec.Command(exe, "-test.run=^TestSleepingGame$")
	game.Env = append(os.Environ(), "PACKSMITH_SLEEPING_GAME=1")
	in, err := game.StdinPipe()
	check(t, err)
	check(t, game.Start())
	defer func() { _ = in.Close(); _ = game.Wait() }()
	for _, d := range dirs {
		running, err := gameRunning(d)
		check(t, err)
		if !running {
			t.Errorf("not seen from %s", d)
		}
	}
}

func TestFolderNamesWindowsChanges(t *testing.T) {
	for _, name := range []string{"Foo.", "Foo "} {
		_, err := Inspect(archive(t, map[string]string{name + "/" + name + ".toc": forever}), game.Forever)
		want(t, err, ErrUnsafeArchive)
	}
}

// TestUndoOffKeepsNewFolder turns an addon off, after which the player puts a copy in the game. Undoing brings the managed files back, or the state would vouch for files that are not its own.
func TestUndoOffKeepsNewFolder(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Alpha", "Extra"))
	_, err := c.Apply(Change{Disable: []string{"a"}})
	check(t, err)
	write(t, filepath.Join(c.AddonDir("Alpha"), "own.lua"), "by hand")
	everyUndo(t, c, func(c *Client) {
		equal(t, read(t, filepath.Join(c.AddonDir("Alpha"), "main.lua")), "1")
		equal(t, read(t, filepath.Join(c.AddonDir("Extra"), "main.lua")), "1")
		equal(t, read(t, filepath.Join(c.data(), "originals", "Alpha", "own.lua")), "by hand")
	})
}

// TestRandomSteps mixes changes, undoing, crashes and the player's own doing. No step may fail for a reason that is not its own, nothing the player put in the game may vanish, and the state must describe the disk.
func TestRandomSteps(t *testing.T) {
	seeds := uint64(12)
	if testing.Short() {
		seeds = 4
	}
	for seed := range seeds {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 1))
			c := newClient(t)
			byHand := seed%2 == 1 // Whether the player also deletes managed folders.
			folders := map[string][]string{"a": {"Alpha", "Extra"}, "b": {"Beta", "extra"}, "c": {"Gamma"}, "d": {"Alpha", "Delta"}}
			ids := []string{"a", "b", "c", "d"}
			all := []string{"Alpha", "Extra", "Beta", "Gamma", "Delta"}
			mine := map[string]bool{}
			var log []string
			for step := range 25 {
				id, folder := ids[r.IntN(len(ids))], all[r.IntN(len(all))]
				var name string
				var f func(c *Client) error
				apply := func(kind string, ch Change) {
					name = kind + " " + id
					f = func(c *Client) error { _, err := c.Apply(ch); return err }
				}
				switch r.IntN(9) {
				case 0, 1, 2:
					apply("put", Change{Put: []Item{item(t, id, strconv.Itoa(step), folders[id]...)}})
				case 3:
					apply("remove", Change{Remove: []string{id}})
				case 4:
					apply("off", Change{Disable: []string{id}})
				case 5:
					apply("on", Change{Enable: []string{id}})
				case 6:
					apply("adopt", Change{Adopt: []Adoption{{ID: id, Folders: folders[id]}}, Disable: []string{id}})
				case 7:
					name, f = "undo", func(c *Client) error { return c.Undo(false) }
				case 8:
					if !exists(c.AddonDir(folder)) {
						name = "add " + folder
						text := "mine " + strconv.Itoa(step)
						write(t, filepath.Join(c.AddonDir(folder), folder+".toc"), text)
						mine[text] = true
					} else if text := read(t, filepath.Join(c.AddonDir(folder), folder+".toc")); byHand && !mine[text] {
						name = "delete " + folder
						check(t, os.RemoveAll(c.AddonDir(folder)))
					}
				}
				var err error
				if f != nil {
					if r.IntN(2) == 0 {
						n := r.IntN(25)
						if crashAt(t, c, n, func(c *Client) error { err = f(c); return nil }) {
							name += " crashed at " + strconv.Itoa(n)
							c = open(t, c.Dir)
							_, err = c.Recover()
						}
					} else {
						err = f(c)
					}
				}
				log = append(log, name)
				t.Log(name, err)
				if err != nil && !errors.Is(err, ErrFolderTaken) && !errors.Is(err, ErrNotManaged) && !errors.Is(err, ErrNothingToUndo) && !errors.Is(err, ErrNotFound) && !strings.Contains(err.Error(), "already managed") {
					t.Fatalf("%v: %v", log, err)
				}
				left := map[string]bool{}
				check(t, filepath.WalkDir(c.Dir, func(path string, d fs.DirEntry, err error) error {
					if err == nil && filepath.Ext(path) == ".toc" {
						left[read(t, path)] = true
					}
					return err
				}))
				for text := range mine {
					if !left[text] {
						t.Fatalf("%v: lost %q", log, text)
					}
				}
				problems, err := c.Health()
				check(t, err)
				for _, p := range problems {
					if !byHand && (p.Kind == ProblemMissing || p.Kind == ProblemChanged) {
						t.Fatalf("%v: %+v", log, p)
					}
				}
			}
		})
	}
}
