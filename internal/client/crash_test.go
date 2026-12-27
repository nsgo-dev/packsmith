package client

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

type crash struct{}

// crashAt runs f and stops it before its nth change on disk. It reports whether f got that far.
func crashAt(t *testing.T, c *Client, n int, f func(*Client) error) (crashed bool) {
	t.Helper()
	c.step = func() {
		if n--; n < 0 {
			panic(crash{})
		}
	}
	defer func() {
		c.step = nil
		if r := recover(); r != nil {
			if _, ok := r.(crash); !ok {
				panic(r)
			}
			crashed = true
		}
	}()
	check(t, f(c))
	return false
}

// TestCrash stops every kind of change, and undoing it, before every single step. The next start must find exactly the setup from before or after it, and nothing in between.
func TestCrash(t *testing.T) {
	one, two := "one", "two"
	base := func(t *testing.T, c *Client) {
		saved := filepath.Join(c.settings(), "Account", "ME", "SavedVariables")
		write(t, filepath.Join(saved, "Alpha.lua"), "alpha before")
		write(t, filepath.Join(c.settings(), "Config.wtf"), "config")
		write(t, filepath.Join(c.addons(), "Mine", "Mine.toc"), "mine")
		_, err := c.Apply(Change{Kind: KindPack, Pack: &one, Put: []Item{item(t, "a", "1", "Alpha", "Alpha_Extra"), item(t, "off", "1", "Off")}})
		check(t, err)
		_, err = c.Apply(Change{Kind: KindDisable, Disable: []string{"off"}})
		check(t, err)
	}
	for name, make := range map[string]func(t *testing.T) Change{
		"install": func(t *testing.T) Change {
			return Change{Kind: KindInstall, Put: []Item{item(t, "b", "1", "Beta", "mine")}}
		},
		"update": func(t *testing.T) Change {
			return Change{Kind: KindUpdate, Put: []Item{item(t, "a", "2", "Alpha", "Alpha_New")}}
		},
		"update while off": func(t *testing.T) Change {
			return Change{Kind: KindUpdate, Put: []Item{item(t, "off", "2", "Off")}}
		},
		"remove": func(*testing.T) Change {
			return Change{Kind: KindRemove, Remove: []string{"a"}, RemoveSettings: true}
		},
		"replace": func(t *testing.T) Change {
			return Change{Kind: KindInstall, Remove: []string{"a", "off"}, Put: []Item{item(t, "all", "1", "Alpha", "Off", "Omega")}}
		},
		"enable":  func(*testing.T) Change { return Change{Kind: KindEnable, Enable: []string{"off"}} },
		"disable": func(*testing.T) Change { return Change{Kind: KindDisable, Disable: []string{"a"}} },
		"pack": func(t *testing.T) Change {
			return Change{Kind: KindPack, Pack: &two, Put: []Item{item(t, "c", "1", "Gamma")}, Enable: []string{"off"}, Disable: []string{"a"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := make(t)
			apply := func(c *Client) error { _, err := c.Apply(change); return err }
			start := newClient(t)
			base(t, start)
			t.Run("apply", func(t *testing.T) { everyCrash(t, start, apply) })
			check(t, apply(start))
			write(t, filepath.Join(start.settings(), "Account", "ME", "SavedVariables", "Alpha.lua"), "alpha after")
			write(t, filepath.Join(start.settings(), "Account", "ME", "SavedVariables", "New.lua"), "new")
			t.Run("undo", func(t *testing.T) { everyCrash(t, start, func(c *Client) error { return c.Undo(true) }) })
		})
	}
}

func TestCrashInSettings(t *testing.T) {
	c := newClient(t)
	account := filepath.Join(c.settings(), "Account", "ME")
	write(t, filepath.Join(account, "SavedVariables", "Alpha.lua"), "1")
	write(t, filepath.Join(account, "R", "A", "SavedVariables", "Alpha.lua"), "1")
	write(t, filepath.Join(account, "R", "B", "SavedVariables", "Alpha.lua"), "b")
	s, _, err := c.TakeSnapshot("", true)
	check(t, err)
	write(t, filepath.Join(account, "SavedVariables", "Alpha.lua"), "2")
	write(t, filepath.Join(account, "SavedVariables", "Beta.lua"), "2")
	everyCrash(t, c, func(c *Client) error { return c.RestoreSnapshot(s.ID, Part{Kind: PartAll}) })
	everyCrash(t, c, func(c *Client) error {
		return c.CopyCharacter(Character{"ME", "R", "A"}, Character{"ME", "R", "B"}, nil, false)
	})
}

func TestCrashInFixFolder(t *testing.T) {
	for name, files := range map[string][]string{"nested": {"Foo/Foo/Foo.toc", "Foo/Bar/Bar.toc"}, "branch": {"Foo-main/Foo.toc"}} {
		t.Run(name, func(t *testing.T) {
			c := newClient(t)
			for _, f := range files {
				write(t, filepath.Join(c.addons(), f), forever)
			}
			problems, err := c.Health()
			check(t, err)
			everyCrash(t, c, func(c *Client) error { return c.FixFolder(problems[0]) })
			check(t, c.FixFolder(problems[0]))
			everyCrash(t, c, func(c *Client) error { return c.Undo(false) })
		})
	}
}

// everyCrash runs f on copies of start, stopping one step later each time. Each time the restarts after it are stopped as well, each a few steps later than the one before, until one gets through.
func everyCrash(t *testing.T, start *Client, f func(*Client) error) {
	t.Helper()
	clone := func() *Client {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "game")
		check(t, os.CopyFS(dir, os.DirFS(start.Dir)))
		return open(t, dir)
	}
	before := view(t, start)
	finished := clone()
	check(t, f(finished))
	after := view(t, finished)
	if maps.Equal(before, after) {
		t.Fatal("the change does nothing")
	}
	for n := 0; ; n++ {
		c := clone()
		crashed := crashAt(t, c, n, f)
		if !crashed {
			equal(t, view(t, c), after)
			if n < 4 {
				t.Fatalf("only %d steps", n)
			}
			t.Logf("%d steps", n)
			return
		}
		for k := n % 3; ; k += 3 {
			c = open(t, c.Dir)
			if !crashAt(t, c, k, func(c *Client) error { _, err := c.Recover(); return err }) {
				break
			}
		}
		if again, err := c.Recover(); again || err != nil {
			t.Fatalf("step %d: recovered twice: %v, %v", n, again, err)
		}
		got := view(t, c)
		switch {
		case maps.Equal(got, after):
		case maps.Equal(got, before):
			// Nothing left behind may stop the next try.
			check(t, f(c))
			equal(t, view(t, c), after)
		default:
			t.Fatalf("a crash before step %d left\n%v\nbefore was\n%v\nafter is\n%v", n, got, before, after)
		}
		left, _ := filepath.Glob(filepath.Join(c.data(), "*", ".partial-*"))
		check(t, os.RemoveAll(c.Dir))
		if len(left) > 0 {
			t.Fatalf("step %d left %v", n, left)
		}
	}
}
