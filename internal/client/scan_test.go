package client

import (
	"os"
	"path/filepath"
	"testing"
)

func addToGame(t *testing.T, c *Client, name, toc string) {
	t.Helper()
	write(t, filepath.Join(c.addons(), name, filepath.Base(name)+".toc"), toc)
}

func TestScan(t *testing.T) {
	c := newClient(t)
	put(t, c, item(t, "a", "1", "Managed"))
	addToGame(t, c, "DBM-Core", forever+"## Title: |cffffe00aDeadly Boss Mods|r\n## Version: 5\n## Group: DBM-Core\n")
	addToGame(t, c, "DBM-GUI", forever+"## Dependencies: DBM-Core\n## Group: DBM-Core\n")
	addToGame(t, c, "DBM-Party-Vanilla", forever+"## RequiredDeps: DBM-Core, Blizzard_X\n")
	addToGame(t, c, "BigWigs", forever+"## OptionalDeps: Ace3\n")
	addToGame(t, c, "BigWigs_Core", forever+"## Dependencies: BigWigs\n")
	addToGame(t, c, "LittleWigs", forever+"## Dependencies: BigWigs\n")
	addToGame(t, c, "Beta", "## Interface: 120107\n")
	addToGame(t, c, "Beta_Tools", forever)
	addToGame(t, c, "Suite", forever)
	addToGame(t, c, "Helper", forever+"## X-Part-Of: suite\n")
	write(t, filepath.Join(c.addons(), "notes.txt"), "not an addon")
	write(t, filepath.Join(c.addons(), "Empty", "x.lua"), "")
	got, err := c.Scan()
	check(t, err)
	equal(t, got, []Found{
		{Name: "Beta", Title: "Beta", Folders: []string{"Beta"}},
		{Name: "Beta_Tools", Title: "Beta_Tools", Folders: []string{"Beta_Tools"}, Supported: true},
		{Name: "BigWigs", Title: "BigWigs", Folders: []string{"BigWigs", "BigWigs_Core"}, Supported: true},
		{Name: "DBM-Core", Title: "Deadly Boss Mods", Version: "5", Folders: []string{"DBM-Core", "DBM-GUI", "DBM-Party-Vanilla"}, Supported: true},
		{Name: "LittleWigs", Title: "LittleWigs", Folders: []string{"LittleWigs"}, Requires: []string{"BigWigs"}, Supported: true},
		{Name: "Suite", Title: "Suite", Folders: []string{"Helper", "Suite"}, Supported: true},
	})
	folders, err := c.Folders()
	check(t, err)
	equal(t, len(folders), 12)
}

func TestHealth(t *testing.T) {
	c := newClient(t)
	problems, err := c.Health()
	check(t, err)
	equal(t, len(problems), 0)
	put(t, c, item(t, "a", "1", "Alpha", "Gone"), item(t, "b", "1", "Beta"))
	write(t, filepath.Join(c.AddonDir("Beta"), ".DS_Store"), "finder")
	problems, err = c.Health()
	check(t, err)
	equal(t, len(problems), 0)

	check(t, os.RemoveAll(c.AddonDir("Gone")))
	write(t, filepath.Join(c.AddonDir("Alpha"), "main.lua"), "edited")
	addToGame(t, c, "Old", "## Interface: 120107\n")
	addToGame(t, c, "Needy", forever+"## Dependencies: Nowhere, Alpha\n")
	addToGame(t, c, "Deep/Deep", forever)
	write(t, filepath.Join(c.addons(), "Foo-main", "Foo.toc"), forever)
	write(t, filepath.Join(c.settings(), "Account", "X", "a.lua.tmp"), "123")
	huge := filepath.Join(c.settings(), "Account", "X", "SavedVariables", "Huge.lua")
	write(t, huge, "")
	check(t, os.Truncate(huge, maxSettingsFile+1))
	problems, err = c.Health()
	check(t, err)
	equal(t, problems, []Problem{
		{Kind: ProblemChanged, Addon: "a", Folder: "Alpha"},
		{Kind: ProblemMissing, Addon: "a", Folder: "Gone"},
		{Kind: ProblemVersion, Folder: "Old"},
		{Kind: ProblemNested, Folder: "Deep", Detail: "Deep"},
		{Kind: ProblemBranch, Folder: "Foo-main", Detail: "Foo"},
		{Kind: ProblemDependency, Folder: "Needy", Detail: "Nowhere"},
		{Kind: ProblemHuge, Detail: "WTF/Account/X/SavedVariables/Huge.lua", Bytes: maxSettingsFile + 1},
		{Kind: ProblemTemporary, Detail: "WTF/Account/X/a.lua.tmp", Bytes: 3},
	})
	check(t, os.Remove(huge))

	// Putting the same version again repairs it.
	_, err = c.Apply(Change{Kind: KindRepair, Put: []Item{item(t, "a", "1", "Alpha", "Gone")}})
	check(t, err)
	problems, err = c.Health()
	check(t, err)
	equal(t, problems[0].Kind, ProblemVersion)
}

func TestFixFolder(t *testing.T) {
	c := newClient(t)
	write(t, filepath.Join(c.addons(), "Deep", "Deep", "Deep.toc"), forever)
	write(t, filepath.Join(c.addons(), "Deep", "Deep", "sub", "x.lua"), "x")
	write(t, filepath.Join(c.addons(), "Deep", "read.me"), "x")
	write(t, filepath.Join(c.addons(), "Foo-main", "Foo.toc"), forever)
	write(t, filepath.Join(c.addons(), "Bar-master", "Bar.toc"), forever)
	write(t, filepath.Join(c.addons(), "Bar", "Bar.toc"), forever)
	before := tree(t, c.Dir)
	check(t, c.FixFolder(Problem{Kind: ProblemNested, Folder: "Deep"}))
	check(t, c.FixFolder(Problem{Kind: ProblemBranch, Folder: "Foo-main"}))
	want(t, c.FixFolder(Problem{Kind: ProblemBranch, Folder: "Bar-master"}), ErrFolderExists)
	want(t, c.FixFolder(Problem{Kind: ProblemBranch, Folder: "Nope"}), ErrNotFound)
	if c.FixFolder(Problem{Kind: ProblemMissing, Folder: "Foo"}) == nil {
		t.Fatal("fixed a problem it cannot fix")
	}
	equal(t, tree(t, c.addons()), map[string]string{"Deep/Deep.toc": forever, "Deep/sub/x.lua": "x", "Foo/Foo.toc": forever, "Bar/Bar.toc": forever, "Bar-master/Bar.toc": forever})
	h, err := c.History()
	check(t, err)
	if len(h) != 2 || h[0].Kind != KindRepair || h[0].Label != "Foo-main" {
		t.Fatalf("history is %+v", h)
	}
	check(t, c.Undo(false))
	check(t, c.Undo(false))
	equal(t, tree(t, c.Dir), before)
}
