package app

import (
	"archive/zip"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/network"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
)

const wait = 15 * time.Second

// boxes is a small font with the characters the Chinese game needs, all drawn as boxes.
//
//go:embed testdata/boxes.ttf
var boxes []byte

// TestMain gives the platform the main thread under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// fakeSource publishes every addon at version, with the folders the catalog says. With hold set, downloads wait for it or for a cancel.
type fakeSource struct {
	cat     catalog.Catalog
	version atomic.Value
	fail    atomic.Value // The repository that does not answer, or "*" for all.
	broken  atomic.Value // The repository whose downloads break off.
	breaks  atomic.Int32
	hold    chan struct{}
	looks   atomic.Int32
	loose   string // The repository whose release does not say which game it is for.
	links   []connection
	bigfoot []string            // What BigFoot brings besides its own folders and DBM-Core.
	hidden  map[string][]string // Folders in the archives of a repository that neither its release nor the catalog lists.
}

func (s *fakeSource) down(repo string) bool {
	f, _ := s.fail.Load().(string)
	return f == "*" || f == repo
}

func (s *fakeSource) release(repo, version string, day int) source.Release {
	r := s.plain(repo, version, day)
	if strings.HasPrefix(repo, "bigfoot-wow/") {
		// A collection brings folders that other addons have too.
		r.Folders = append([]string{"BigFoot", "BigFootChat", "DBM-Core"}, s.bigfoot...)
	}
	return r
}

func (s *fakeSource) plain(repo, version string, day int) source.Release {
	return source.Release{Repo: repo, Version: version, Asset: "Addon-" + version + ".zip", URL: "https://github.com/" + repo + "/" + version, Size: int64(len(repo)) * 140_000, SHA256: strings.Repeat("0", 60) + fmt.Sprintf("%04d", len(repo)),
		Published: time.Date(2026, 12, day, 9, 0, 0, 0, time.UTC), Page: "https://github.com/" + repo + "/releases", Notes: "## What's new\n\n- Fixed **quest markers** in Durotar\n- Faster start"}
}

// day dates a version, so that v2 is newer than v1.
func day(version string) int { return 10 + int(version[1]-'0') }

func (s *fakeSource) Latest(_ context.Context, q source.Query) (source.Release, error) {
	s.looks.Add(1)
	if s.down(q.Repo) {
		return source.Release{}, source.ErrRateLimited
	}
	if s.loose != "" && q.Repo == s.loose && q.Asset == "" {
		return source.Release{}, source.ErrNoRelease
	}
	v := s.version.Load().(string)
	return s.release(q.Repo, v, day(v)), nil
}

func (s *fakeSource) Releases(ctx context.Context, q source.Query) ([]source.Release, error) {
	latest, err := s.Latest(ctx, q)
	if err != nil {
		return nil, err
	}
	return []source.Release{latest, s.release(q.Repo, "v0.9", 1)}, nil
}

func (s *fakeSource) Assets(_ context.Context, repo string) ([]source.Release, error) {
	if repo == s.loose {
		return []source.Release{s.release(repo, "v1", day("v1"))}, nil
	}
	return nil, source.ErrNoRelease
}

func (s *fakeSource) Tag(_ context.Context, q source.Query) (string, error) {
	if s.down(q.Repo) {
		return "", source.ErrRateLimited
	}
	return s.version.Load().(string), nil
}

func (s *fakeSource) Download(ctx context.Context, r source.Release, dir string, progress func(int64)) (string, error) {
	progress(r.Size / 2)
	if s.hold != nil {
		select {
		case <-s.hold:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if b, _ := s.broken.Load().(string); b == r.Repo {
		s.breaks.Add(1)
		return "", source.ErrNetwork
	}
	progress(r.Size)
	_, folder, _ := strings.Cut(r.Repo, "/")
	for _, a := range s.cat.Addons {
		if a.GitHub == r.Repo {
			folder = a.Folders[0]
		}
	}
	if slices.ContainsFunc(catalog.Fonts, func(f catalog.Font) bool { return f.GitHub == r.Repo }) {
		path := filepath.Join(dir, "font.ttf")
		return path, errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(path, boxes, 0o644))
	}
	path := filepath.Join(dir, strings.ReplaceAll(r.Repo, "/", "-")+r.Version+".zip")
	if len(r.Folders) > 0 {
		return path, writeZip(path, r.Version, r.Folders...)
	}
	return path, writeZip(path, r.Version, append([]string{folder}, s.hidden[r.Repo]...)...)
}

func writeZip(path, version string, folders ...string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	for _, folder := range folders {
		w, createErr := z.Create(folder + "/" + folder + ".toc")
		if err = errors.Join(err, createErr); err == nil {
			_, err = w.Write([]byte("## Interface: 16001, 120107, 50504, 20506, 11509, 38002\n## Title: " + folder + "\n## Version: " + version + "\n"))
		}
	}
	return errors.Join(err, z.Close(), f.Close())
}

// putAddon puts an addon into the game by hand.
func putAddon(t *testing.T, game, folder, toc string) {
	t.Helper()
	write(t, filepath.Join(game, "Interface", "AddOns", folder, folder+".toc"), toc)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func newGame(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "packsmith-test-")
	if err != nil {
		t.Fatal(err)
	}
	// The app still reads and writes for a moment after a test has seen enough.
	t.Cleanup(func() {
		for range 50 {
			if err = os.RemoveAll(root); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Error(err)
	})
	dir := filepath.Join(root, "_forever_")
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, ".flavor.info"), []byte("Product Flavor!STRING:0\nwowf\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	return dir
}

// addVersion installs another version of the game beside game.
func addVersion(t *testing.T, beside string, v game.Version) string {
	t.Helper()
	dir := filepath.Join(filepath.Dir(beside), v.Dir)
	write(t, filepath.Join(dir, ".flavor.info"), "Product Flavor!STRING:0\n"+v.Code+"\n")
	return dir
}

func newSource(version string) *fakeSource {
	cat, err := catalog.Builtin()
	if err != nil {
		panic(err)
	}
	s := &fakeSource{cat: cat}
	s.version.Store(version)
	return s
}

func start(t *testing.T, src *fakeSource, game, locale string, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	return startWith(t, deps{}, src, game, locale, opts...)
}

// startWith starts the app with d, filling in what a test leaves out.
func startWith(t *testing.T, d deps, src *fakeSource, game, locale string, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	d.catalog, d.cache = src.cat, t.TempDir()
	if d.packs == "" {
		d.packs = t.TempDir()
	}
	if d.connect == nil {
		d.connect = func(cfg network.Config, prefix string) setup.Source {
			src.links = append(src.links, connection{cfg, prefix})
			return src
		}
	}
	d.discover = func() []*client.Client { return client.Versions(game) }
	if d.installing == nil {
		d.installing = installing
	}
	if d.detectBattleNet == nil {
		d.detectBattleNet = func() (client.BattleNet, bool) {
			return client.BattleNet{Path: "/Applications/Battle.net.app"}, true
		}
	}
	return nsgotest.StartApp(t, window(d), append([]nsgotest.Option{nsgotest.Size(1180, 760),
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: locale})}, opts...)...)
}

// settle ends animations before a screenshot or a press on what moves.
func settle(app *nsgotest.App) { app.Advance(time.Second) }

// fill replaces a field's text.
func fill(app *nsgotest.App, field, text string) {
	app.Clear(field)
	app.Type(field, text)
}

// visit goes to a page or a pack as a user does: a pack stands on the packs page and the sections of the manage page beside each other.
func visit(app *nsgotest.App, page string) {
	switch page {
	case "checkup", "backups", "fonts", "history", "settings":
		app.WaitFor("id:nav-manage", wait)
		app.Press("id:nav-manage")
	case "welcome", "packs", "browse", "installed":
	default:
		app.WaitFor("id:nav-packs", wait)
		app.Press("id:nav-packs")
	}
	app.WaitFor("id:nav-"+page, wait)
	app.Press("id:nav-" + page)
}

// installPack installs a pack from its page.
func installPack(t *testing.T, app *nsgotest.App, id string) {
	t.Helper()
	visit(app, id)
	app.WaitFor("id:pack-"+id, wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:pack-" + id) })
	app.Press("id:pack-" + id)
	app.WaitFor("id:current-"+id, wait)
}

func installed(t *testing.T, game string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(game, "Interface", "AddOns"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

// on lists the addons that are turned on.
func on(t *testing.T, game string) string {
	t.Helper()
	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	state, err := c.State()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for id, a := range state.Addons {
		if !a.Disabled {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return strings.Join(ids, " ")
}

func TestShortVersion(t *testing.T) {
	for tag, want := range map[string]string{"bundle/v12.22.0+v1.1.16": "12.22.0", "Plater-v664": "664", "4.19.3": "4.19.3", "v431.2": "431.2", "": ""} {
		if got := shortVersion(tag); got != want {
			t.Errorf("%q: got %q, want %q", tag, got, want)
		}
	}
}
