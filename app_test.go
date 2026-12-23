package main

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/internal/source"
)

const wait = 5 * time.Second

// TestMain gives the platform the main thread under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// fakeSource publishes every addon at version, as a folder named after its repository. With hold set, downloads wait for it or for a cancel.
type fakeSource struct {
	version atomic.Value
	fail    atomic.Bool
	hold    chan struct{}
}

func (s *fakeSource) Latest(_ context.Context, repo string) (source.Release, error) {
	if s.fail.Load() {
		return source.Release{}, source.ErrRateLimited
	}
	return source.Release{Version: s.version.Load().(string), URL: repo, Size: int64(len(repo)) * 1_400_000}, nil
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
	progress(r.Size)
	_, name, _ := strings.Cut(r.URL, "/")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "*.zip")
	if err != nil {
		return "", err
	}
	z := zip.NewWriter(f)
	w, err := z.Create(name + "/" + name + ".toc")
	if err == nil {
		_, err = w.Write([]byte("## Interface: 16001\n## Version: " + r.Version))
	}
	return f.Name(), errors.Join(err, z.Close(), f.Close())
}

func newGame(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "_forever_")
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, ".flavor.info"), []byte("Product Flavor!STRING:0\nwowf\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newSource(version string) *fakeSource {
	s := &fakeSource{}
	s.version.Store(version)
	return s
}

func start(t *testing.T, src *fakeSource, game, locale string) *nsgotest.App {
	t.Helper()
	cat, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	d := deps{catalog: cat, source: src, cache: t.TempDir(), discover: func() (*client.Client, error) { return client.Open(game) }}
	return nsgotest.StartApp(t, App(d), nsgotest.Size(940, 600),
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: locale}))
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

func waitText(t *testing.T, app *nsgotest.App, id, want string) {
	t.Helper()
	app.WaitFor("id:"+id+" >> text:"+want, wait)
}

func TestInstallSwitchUndo(t *testing.T) {
	game := newGame(t)
	own := filepath.Join(game, "Interface", "AddOns", "TomTom")
	if err := errors.Join(os.MkdirAll(own, 0o755), os.WriteFile(filepath.Join(own, "TomTom.toc"), []byte("## Interface: 16001\n## Title: TomTom\n## Version: 4.4.0\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	app := start(t, newSource("v12.22.0"), game, "zh-Hans")
	waitText(t, app, "install-light", "安装")
	app.Screenshot("start")
	app.Press("id:install-light")
	waitText(t, app, "install-light", "已是最新")
	if got := installed(t, game); got != "Bartender4 Plater-Nameplates Questie TomTom" {
		t.Fatalf("installed %q", got)
	}
	app.Press("id:nav-installed")
	app.WaitFor("text:TomTom", wait)
	app.Screenshot("installed")

	app.Press("id:nav-full")
	waitText(t, app, "install-full", "换成这套")
	app.Press("id:install-full")
	waitText(t, app, "install-full", "已是最新")
	if got := installed(t, game); got != "BigWigs EllesmereUI Questie TomTom" {
		t.Fatalf("switched to %q", got)
	}
	app.Screenshot("current")

	app.Press("id:nav-history")
	app.Press("id:undo")
	app.WaitFor("id:undo-addons", wait)
	app.Advance(time.Second)
	app.Screenshot("undo")
	app.Press("id:undo-addons")
	app.WaitFor("text:已撤销", wait)
	app.Advance(time.Second)
	app.Screenshot("history")
	if got := installed(t, game); got != "Bartender4 Plater-Nameplates Questie TomTom" {
		t.Fatalf("undone to %q", got)
	}
	app.Press("id:nav-light")
	waitText(t, app, "install-light", "已是最新")
}

func TestUpdate(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "en-US")
	waitText(t, app, "install-light", "Install")
	app.Press("id:nav-full")
	waitText(t, app, "install-full", "Install")
	app.Press("id:install-full")
	waitText(t, app, "install-full", "Up to Date")

	// The next launch opens on the pack in use.
	app = start(t, newSource("v2"), game, "en-US")
	waitText(t, app, "install-full", "Update")
	app.Screenshot("update")
	app.Press("id:install-full")
	waitText(t, app, "install-full", "Up to Date")
}

func TestCancelDownload(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	src.hold = make(chan struct{})
	app := start(t, src, game, "en-US")
	waitText(t, app, "install-light", "Install")
	app.Press("id:install-light")
	app.WaitFor("text:/^Downloading (49|50)%$/", wait)
	app.Screenshot("downloading")
	app.Press("id:cancel")
	waitText(t, app, "install-light", "Install")
	if app.Exists("id:error") {
		t.Fatalf("a cancel shows %q", app.Find("id:error").Text)
	}
	if _, err := os.Stat(filepath.Join(game, "Interface")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a cancel touched the game: %v", err)
	}
}

func TestEmptyPages(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "en-US")
	for _, page := range []struct{ nav, text string }{{"nav-installed", "No addons installed"}, {"nav-history", "No installs yet"}} {
		app.Press("id:" + page.nav)
		app.WaitFor("text:"+page.text, wait)
	}
}

func TestCheckFailsThenRetries(t *testing.T) {
	src := newSource("v1")
	src.fail.Store(true)
	app := start(t, src, newGame(t), "en-US")
	app.WaitFor("id:check-error", wait)
	if got := app.Find("id:check-error").Text; !strings.Contains(got, "limiting requests") {
		t.Fatalf("shows %q", got)
	}
	src.fail.Store(false)
	app.Press("id:retry")
	app.WaitForGone("id:check-error", wait)
	waitText(t, app, "install-light", "Install")
}

func TestChooseFolder(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), filepath.Join(game, "missing"), "en-US")
	app.WaitFor("id:missing", wait)
	pick := t.TempDir()
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: pick}} }
	app.Press("id:choose")
	app.WaitFor("id:error", wait)
	app.Screenshot("missing")
	pick = game
	app.Press("id:choose")
	app.WaitFor("id:change", wait)
	if texts := app.Texts(); !slices.Contains(texts, game) {
		t.Fatalf("shows %q, want the folder %s", texts, game)
	}
}

func TestShortVersion(t *testing.T) {
	for tag, want := range map[string]string{"bundle/v12.22.0+v1.1.16": "12.22.0", "Plater-v664": "664", "4.19.3": "4.19.3", "v431.2": "431.2", "": ""} {
		if got := shortVersion(tag); got != want {
			t.Errorf("%q: got %q, want %q", tag, got, want)
		}
	}
}
