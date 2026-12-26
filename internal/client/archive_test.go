package client

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/packsmith/internal/game"
)

func TestParseTOC(t *testing.T) {
	got := parseTOC("\ufeff## Interface: 11508, 16001\r\n##Title:|cff1784d1Elv|r|cnRED:UI|r |TInterface\\x:0|t\r\n## Title-zhCN: x\n## Version: 16.01\n## RequiredDeps: A, B\n## Dependencies: b, C\n## OptionalDeps: D\n## Group: ElvUI\n## X-Part-Of: Elv\nmain.lua\n# ## Version: 2\n")
	equal(t, got, toc{Title: "ElvUI", Version: "16.01", Group: "ElvUI", PartOf: "Elv", Requires: []string{"A", "B", "C"}, Interfaces: []int{11508, 16001}})
	for _, v := range game.All {
		if got.supports(v) != (v == game.Forever || v == game.Era) {
			t.Errorf("%s: supported is %v", v.ID, got.supports(v))
		}
	}
}

func TestReadTOCPrefersTheGame(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "A", "A.toc"), "## Interface: 120107\n## Version: retail\n## RequiredDeps: X\n")
	write(t, filepath.Join(dir, "A", "A_Forever.toc"), "## Interface: 16001\n## Version: forever\n")
	write(t, filepath.Join(dir, "A", "A_Wrath.toc"), "## Interface: 30405\n## Version: wrath\n")
	write(t, filepath.Join(dir, "A", "AB.toc"), "## Interface: 16001\n## Version: other\n")
	for v, want := range map[game.Version]toc{
		game.Forever: {Title: "A", Version: "forever", Interfaces: []int{16001}},
		game.Retail:  {Title: "A", Version: "retail", Requires: []string{"X"}, Interfaces: []int{120107}},
		game.Era:     {Title: "A", Version: "retail", Requires: []string{"X"}, Interfaces: []int{120107}},
	} {
		got, ok, err := readTOC(os.DirFS(dir), "A", "A", v)
		check(t, err)
		equal(t, []any{got, ok}, []any{want, true})
	}
}

func TestAddonName(t *testing.T) {
	for _, tt := range []struct {
		folder string
		stems  []string
		want   string
	}{
		{"Foo", []string{"foo"}, "Foo"},
		{"Foo", []string{"Foo_Vanilla", "Foo-Classic"}, "Foo"},
		{"Foo-main", []string{"Foo", "Foo_Vanilla"}, "Foo"},
		{"wow-foo-master", []string{"Foo"}, "Foo"},
		{"Foo-1.2.3", []string{"Foo"}, "Foo"},
		{"Foo-main", []string{"Foo", "Bar"}, ""},
		{"docs", []string{"Foo"}, ""},
		{"Foo", nil, ""},
	} {
		if got := addonName(tt.folder, tt.stems); got != tt.want {
			t.Errorf("%s with %v: got %q, want %q", tt.folder, tt.stems, got, tt.want)
		}
	}
}

func TestArchiveLayouts(t *testing.T) {
	for name, tt := range map[string]struct {
		files map[string]string
		want  map[string]string
	}{
		"release":           {map[string]string{"A/A.toc": forever, "A/x.lua": "x", "README.md": "x"}, map[string]string{"A/A.toc": forever, "A/x.lua": "x"}},
		"byte order mark":   {map[string]string{"A/A.toc": "\ufeff" + forever}, map[string]string{"A/A.toc": "\ufeff" + forever}},
		"game path":         {map[string]string{"Interface/AddOns/A/A.toc": forever, "Interface/AddOns/B/B.toc": "", "WTF/Config.wtf": "evil", "WTF/B/C/C.toc": forever}, map[string]string{"A/A.toc": forever, "B/B.toc": ""}},
		"repository":        {map[string]string{"A-main/A.toc": forever, "A-main/Libs/L/L.toc": "", "A-main/x.lua": "x"}, map[string]string{"A/A.toc": forever, "A/Libs/L/L.toc": "", "A/x.lua": "x"}},
		"repository of two": {map[string]string{"r-master/A/A.toc": forever, "r-master/B/B.toc": forever, "r-master/README": ""}, map[string]string{"A/A.toc": forever, "B/B.toc": forever}},
		"mac":               {map[string]string{"A/A.toc": forever, "__MACOSX/A/._A.toc": "x", "__MACOSX/B/B.toc": forever}, map[string]string{"A/A.toc": forever}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClient(t)
			path := archive(t, tt.files)
			in, err := Inspect(path, game.Forever)
			check(t, err)
			res := put(t, c, Item{ID: "a", Archive: path})
			var folders []string
			for _, f := range in.Folders {
				folders = append(folders, f.Name)
			}
			equal(t, res.New, folders)
			equal(t, tree(t, c.addons()), tt.want)
			if exists(c.settings()) {
				t.Fatal("the archive wrote settings")
			}
		})
	}
}

func TestInspect(t *testing.T) {
	in, err := Inspect(archive(t, map[string]string{"A/A.toc": "## Title: Addon\n## Version: 3\n", "A_X/A_X.toc": forever}), game.Forever)
	check(t, err)
	equal(t, in, Inspection{Folders: []FolderInfo{{Name: "A", Title: "Addon", Version: "3"}, {Name: "A_X", Title: "A_X", Supported: true}}, Supported: true})
}

func TestProgramsAreSkipped(t *testing.T) {
	c := newClient(t)
	res := put(t, c, Item{ID: "a", Archive: archive(t, map[string]string{
		"A/A.toc": forever, "A/run.EXE": "x", "A/x.lnk": "x", "A/hidden.exe. ": "x", "A/T.app/Contents/run": "x", "A/T.app/Info": "x", "A/js.lua": "x", "tool.bat": "outside",
	})})
	equal(t, res.Skipped, []string{"A/T.app", "A/hidden.exe. ", "A/run.EXE", "A/x.lnk"})
	equal(t, tree(t, c.addons()), map[string]string{"A/A.toc": forever, "A/js.lua": "x"})
	problems, err := c.Health()
	check(t, err)
	equal(t, len(problems), 0)
}

func TestRefusedArchives(t *testing.T) {
	for name, tt := range map[string]struct {
		files map[string]string
		want  error
	}{
		"parent path":      {map[string]string{"A/A.toc": forever, "../evil.lua": "x"}, ErrUnsafeArchive},
		"hidden parent":    {map[string]string{"A/A.toc": forever, "A/../../evil.lua": "x"}, ErrUnsafeArchive},
		"backslash":        {map[string]string{"A/A.toc": forever, `A\..\..\evil.lua`: "x"}, ErrUnsafeArchive},
		"absolute":         {map[string]string{"A/A.toc": forever, "/evil.lua": "x"}, ErrUnsafeArchive},
		"drive":            {map[string]string{"A/A.toc": forever, "C:/evil.lua": "x"}, ErrUnsafeArchive},
		"evil settings":    {map[string]string{"A/A.toc": forever, "WTF/../../evil.lua": "x"}, ErrUnsafeArchive},
		"folder case":      {map[string]string{"A/A.toc": forever, "a/a.toc": forever}, ErrUnsafeArchive},
		"path case":        {map[string]string{"A/A.toc": forever, "a/x.lua": ""}, ErrUnsafeArchive},
		"same folder":      {map[string]string{"A/A.toc": forever, "Interface/AddOns/A/A.toc": forever}, ErrUnsafeArchive},
		"no toc":           {map[string]string{"A/main.lua": "x"}, ErrNoAddon},
		"only a mac's":     {map[string]string{"__MACOSX/A/A.toc": forever}, ErrNoAddon},
		"another flavor's": {map[string]string{"A/A.toc": "## Interface: 120107"}, ErrVersion},
		"empty":            {nil, ErrNoAddon},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClient(t)
			write(t, filepath.Join(c.addons(), "A", "old.lua"), "old")
			before := view(t, c)
			_, err := c.Apply(Change{Put: []Item{{ID: "a", Archive: archive(t, tt.files)}}})
			want(t, err, tt.want)
			equal(t, view(t, c), before)
			left, _ := names(c.Backups())
			equal(t, len(left), 0)
		})
	}
}

func TestLinksAndSizesAreRefused(t *testing.T) {
	c := newClient(t)
	path := filepath.Join(t.TempDir(), "link.zip")
	f, err := os.Create(path)
	check(t, err)
	z := zip.NewWriter(f)
	h := &zip.FileHeader{Name: "A/link"}
	h.SetMode(os.ModeSymlink | 0o777)
	w, err := z.CreateHeader(h)
	check(t, err)
	_, err = w.Write([]byte("/etc"))
	check(t, errors.Join(err, z.Close(), f.Close()))
	_, err = Inspect(path, game.Forever)
	want(t, err, ErrUnsafeArchive)

	r, err := zip.OpenReader(archive(t, map[string]string{"A/A.toc": "0123456789"}))
	check(t, err)
	defer r.Close()
	if _, err := c.extractFile(r.File[0], filepath.Join(t.TempDir(), "ok"), 10); err != nil {
		t.Fatal(err)
	}
	_, err = c.extractFile(r.File[0], filepath.Join(t.TempDir(), "big"), 9)
	want(t, err, ErrUnsafeArchive)
}
