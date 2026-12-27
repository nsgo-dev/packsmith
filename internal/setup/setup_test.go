package setup

import (
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/source"
)

type fake struct {
	tag      string
	fail     string // The repository that does not answer.
	folder   string
	failWith error
	looks    atomic.Int32
}

func (f *fake) Latest(_ context.Context, q source.Query) (source.Release, error) {
	f.looks.Add(1)
	if q.Repo == f.fail {
		return source.Release{}, cmp.Or(f.failWith, source.ErrNetwork)
	}
	return source.Release{Repo: q.Repo, Version: f.tag, URL: q.Repo, Size: 10}, nil
}
func (f *fake) Releases(context.Context, source.Query) ([]source.Release, error) { return nil, nil }
func (f *fake) Assets(context.Context, string) ([]source.Release, error)         { return nil, nil }
func (f *fake) Tag(context.Context, source.Query) (string, error)                { return f.tag, nil }
func (f *fake) Download(_ context.Context, r source.Release, dir string, progress func(int64)) (string, error) {
	if r.Repo == f.fail {
		return "", source.ErrNetwork
	}
	progress(r.Size)
	path := filepath.Join(dir, strings.ReplaceAll(r.Repo, "/", "-")+".zip")
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	z := zip.NewWriter(file)
	w, err := z.Create(f.folder + "/" + f.folder + ".toc")
	if err == nil {
		_, err = w.Write([]byte("## Interface: 16001\n"))
	}
	return path, errors.Join(err, z.Close(), file.Close())
}

func TestCheckKeepsOthersAndSparesRequests(t *testing.T) {
	src := &fake{tag: "v1", fail: "o/bad"}
	queries := map[string]source.Query{"a": {Repo: "o/a"}, "bad": {Repo: "o/bad"}, "b": {Repo: "o/b"}}
	found := Check(t.Context(), src, queries, nil)
	if found["a"].Release.Version != "v1" || found["b"].Release.Version != "v1" || !errors.Is(found["bad"].Err, source.ErrNetwork) {
		t.Fatalf("got %+v", found)
	}
	src.fail = ""
	delete(queries, "bad")
	before := src.looks.Load()
	if again := Check(t.Context(), src, queries, found); src.looks.Load() != before || again["a"].Release.Version != "v1" {
		t.Error("an unchanged tag was looked up again")
	}
	old := found["a"]
	old.At = time.Now().Add(-2 * fullLook)
	Check(t.Context(), src, map[string]source.Query{"a": queries["a"]}, map[string]Found{"a": old})
	if src.looks.Load() != before+1 {
		t.Error("an old look was trusted")
	}
	src.tag, src.fail = "v2", "o/a"
	kept := Check(t.Context(), src, map[string]source.Query{"a": queries["a"]}, found)["a"]
	if kept.Err == nil || kept.Release.Version != "v1" {
		t.Errorf("a failure lost the release: %+v", kept)
	}
}

func TestMissing(t *testing.T) {
	cat, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if got := Missing(cat, []string{"littlewigs"}, nil); !slices.Equal(got, []string{"bigwigs"}) {
		t.Errorf("got %v", got)
	}
	if got := Missing(cat, []string{"littlewigs"}, []string{"bigwigs"}); len(got) != 0 {
		t.Errorf("BigWigs is there already, got %v", got)
	}
}

func TestFetchGoesOnPastFailures(t *testing.T) {
	src := &fake{tag: "v1", fail: "o/bad", folder: "Fine"}
	wants := []Want{{ID: "bad", Release: source.Release{Repo: "o/bad"}}, {ID: "a", Release: source.Release{Repo: "o/a", Version: "v1", Size: 10}}}
	items, failed := Fetch(t.Context(), src, wants, t.TempDir(), func(string, float64) {})
	if len(items) != 1 || items[0].ID != "a" || !errors.Is(failed["bad"], source.ErrNetwork) {
		t.Fatalf("got %+v, %v", items, failed)
	}
}

// replaced has only the newest release, like tukui.org.
type replaced struct{ *fake }

func (r replaced) Download(ctx context.Context, rel source.Release, dir string, progress func(int64)) (string, error) {
	if rel.Version != r.tag {
		return "", source.ErrReplaced
	}
	return r.fake.Download(ctx, rel, dir, progress)
}

func TestFetchFollowsReplacedRelease(t *testing.T) {
	want := Want{ID: "a", Query: source.Query{Repo: "o/a"}, Release: source.Release{Repo: "o/a", Version: "v1"}}
	items, failed := Fetch(t.Context(), replaced{&fake{tag: "v2", folder: "A"}}, []Want{want}, t.TempDir(), func(string, float64) {})
	if len(failed) != 0 || len(items) != 1 || items[0].Version != "v2" {
		t.Errorf("got %+v, %v", items, failed)
	}
}

func TestFetchRefusesBannedAddons(t *testing.T) {
	items, failed := Fetch(t.Context(), &fake{folder: "biaoge"}, []Want{{ID: "x", Release: source.Release{Repo: "o/x"}}}, t.TempDir(), func(string, float64) {})
	if len(items) != 0 || !errors.Is(failed["x"], ErrBanned) {
		t.Fatalf("got %+v, %v", items, failed)
	}
}

func TestSwitch(t *testing.T) {
	state := client.State{Addons: map[string]client.Installed{
		"old": {Packs: []string{"one"}}, "both": {Packs: []string{"one"}}, "alone": {}, "back": {Packs: []string{"two"}, Disabled: true}, "off": {Disabled: true},
	}}
	ch := Switch(state, "two", []string{"both", "back", "new"})
	if !slices.Equal(ch.Disable, []string{"old"}) || !slices.Equal(ch.Enable, []string{"back"}) || *ch.Pack != "two" {
		t.Fatalf("got %+v", ch)
	}
}

func TestCheckOutOfRequests(t *testing.T) {
	known := map[string]Found{"a": {Release: source.Release{Version: "v1", URL: "x"}, Tag: "v1"}}
	queries := map[string]source.Query{"a": {Repo: "o/a"}}
	src := &fake{tag: "v1", fail: "o/a", failWith: source.ErrRateLimited}
	if f := Check(t.Context(), src, queries, known)["a"]; f.Err != nil || f.Release.Version != "v1" {
		t.Errorf("an unchanged tag gives %+v", f)
	}
	src.tag = "v2"
	if f := Check(t.Context(), src, queries, known)["a"]; !errors.Is(f.Err, source.ErrRateLimited) || f.Release.Version != "v1" {
		t.Errorf("a new tag gives %+v", f)
	}
}

func TestIndexCoversCatalog(t *testing.T) {
	cat, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	index, err := Index()
	if err != nil {
		t.Fatal(err)
	}
	// What Gitee publishes has an MD5 instead, and a list of its folders.
	complete := func(v game.Version, a catalog.Addon, r source.Release) bool {
		return r.Repo == a.RepoFor(v) && r.URL != "" && (len(r.SHA256) == 64 || a.Gitee[v.ID] != "" && len(r.MD5) == 32 && slices.Contains(r.Folders, a.Folders[0]))
	}
	for _, a := range cat.Addons {
		if f := index[game.Forever.ID][a.ID]; !complete(game.Forever, a, f.Release) {
			t.Errorf("%s: %+v", a.ID, f)
		}
	}
	for _, v := range game.All {
		if len(index[v.ID]) == 0 {
			t.Errorf("%s has no addons", v.ID)
		}
		// A pattern for one version stands for a file that was found to be made for it.
		for _, a := range cat.Addons {
			if a.Assets[v.ID] == "" {
				continue
			}
			file := index[v.ID][a.ID].Release.Asset
			if ok, err := regexp.MatchString(QueryOf(v, a).Asset, file); err != nil || !ok {
				t.Errorf("%s, %s: the pattern does not match %q, %v", v.ID, a.ID, file, err)
			}
		}
		// What a pack lists for one version has to be there, and none of it may be in a collection beside it.
		for _, p := range cat.Packs {
			if len(p.Versions) == 0 {
				continue
			}
			for _, id := range p.For(v) {
				a, _ := cat.Addon(id)
				if index[v.ID][id].Release.URL == "" {
					t.Errorf("%s: %s has no release of %s", v.ID, p.ID, id)
				}
				for _, other := range p.For(v) {
					brought := index[v.ID][other].Release.Folders
					if other != id && slices.ContainsFunc(a.Folders, func(f string) bool { return has(brought, f) }) {
						t.Errorf("%s: %s already brings %s", v.ID, other, id)
					}
				}
			}
		}
		for id, f := range index[v.ID] {
			if a, ok := cat.Addon(id); !ok || !complete(v, a, f.Release) {
				t.Errorf("%s, %s: %+v", v.ID, id, f)
			}
			// These authors publish one file for all versions. Where there are others, assets has to name them.
			only := []string{"auctioneer", "dbm-raids"}
			if v != game.Forever && strings.Contains(strings.ToLower(f.Release.Asset), "forever") && !slices.Contains(only, id) {
				t.Errorf("%s, %s: %s is the file for Forever", v.ID, id, f.Release.Asset)
			}
		}
	}
}
