package main

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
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
	return source.Release{Version: s.version.Load().(string), URL: repo, Size: int64(len(repo)) * 1_400_000,
		Published: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), Page: "https://github.com/" + repo + "/releases"}, nil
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

func start(t *testing.T, src *fakeSource, game, locale string, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	return startEvery(t, 0, src, game, locale, opts...)
}

// startEvery starts the app looking for updates that often.
func startEvery(t *testing.T, every time.Duration, src *fakeSource, game, locale string, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	cat, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	d := deps{catalog: cat, source: src, cache: t.TempDir(), every: every, discover: func() (*client.Client, error) { return client.Open(game) }}
	return nsgotest.StartApp(t, App(d), append([]nsgotest.Option{nsgotest.Size(940, 600),
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: locale})}, opts...)...)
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
	app.WaitFor("id:current-light", wait)
	if got := installed(t, game); got != "Bartender4 Plater-Nameplates Questie TomTom" {
		t.Fatalf("installed %q", got)
	}
	app.Press("id:nav-installed")
	app.WaitFor("text:TomTom", wait)
	app.Screenshot("installed")

	app.Press("id:nav-full")
	waitText(t, app, "install-full", "换成这套")
	app.Press("id:install-full")
	app.WaitFor("text:会移除 Bartender4、Plater，安装 EllesmereUI、BigWigs。之后可以在“安装记录”里撤销。", wait)
	app.Advance(time.Second)
	app.Screenshot("switch")
	app.Press("id:switch")
	app.WaitFor("id:current-full", wait)
	if got := installed(t, game); got != "BigWigs EllesmereUI Questie TomTom" {
		t.Fatalf("switched to %q", got)
	}
	app.Press("id:addon-ellesmereui")
	app.WaitFor("id:details", wait)
	app.Advance(time.Second)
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
	app.WaitFor("id:current-light", wait)
}

func TestUpdate(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "en-US")
	waitText(t, app, "install-light", "Install")
	app.Press("id:nav-full")
	waitText(t, app, "install-full", "Install")
	app.Press("id:install-full")
	app.WaitFor("id:current-full", wait)

	// The next launch opens on the pack in use.
	app = start(t, newSource("v2"), game, "en-US")
	waitText(t, app, "install-full", "Update")
	app.Screenshot("update")
	app.Press("id:install-full")
	app.WaitFor("id:current-full", wait)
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

func TestSearch(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "en-US")
	waitText(t, app, "install-light", "Install")
	app.Press("id:install-light")
	app.WaitFor("id:current-light", wait)
	app.Press("id:nav-installed")
	app.WaitFor("id:addon-plater", wait)
	app.Type("id:search", "action")
	app.WaitForGone("id:addon-plater", wait)
	if !app.Exists("id:addon-bartender4") {
		t.Fatal("the search by what an addon does misses it")
	}
	app.Type("id:search", "zzz")
	app.WaitFor("text:No matching addons", wait)
}

// TestRelaunchKeepsReleases launches again with what the first launch saved, while GitHub refuses.
func TestRelaunchKeepsReleases(t *testing.T) {
	game, src := newGame(t), newSource("v1")
	app := start(t, src, game, "en-US")
	waitText(t, app, "install-light", "Install")
	saved, ok := app.Storage().GetItem("releases")
	if !ok {
		t.Fatal("nothing was saved")
	}
	src.fail.Store(true)
	app = start(t, src, game, "en-US", nsgotest.Storage(map[string]string{"releases": saved}))
	app.Advance(time.Second)
	if app.Exists("id:check-error") {
		t.Fatal("the launch asked GitHub again")
	}
	app.Press("id:check")
	app.WaitFor("id:check-error", wait)
}

// TestGameOpen installs and undoes while a process that looks like the game runs, then quits it.
func TestGameOpen(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("stands in for the game by its name in macOS's process list")
	}
	game := newGame(t)
	c, err := client.Open(game)
	if err != nil {
		t.Fatal(err)
	}
	wow := &exec.Cmd{Path: "/bin/sleep", Args: []string{filepath.Join(c.Dir, "World of Warcraft"), "60"}}
	if err := wow.Start(); err != nil {
		t.Fatal(err)
	}
	quit := sync.OnceFunc(func() { _ = wow.Process.Kill(); _ = wow.Wait() })
	t.Cleanup(quit)

	app := start(t, newSource("v1"), game, "zh-Hans")
	waitText(t, app, "install-light", "安装")
	app.Press("id:install-light")
	app.WaitFor("id:current-light", wait)
	app.WaitFor("text:在游戏里输入 /reload 生效", wait)
	app.Advance(time.Second)
	app.Screenshot("running")
	if app.Exists("id:battlenet") {
		t.Error("offers to open Battle.net while the game is open")
	}
	app.Press("id:nav-history")
	app.Press("id:undo")
	app.WaitFor("id:undo-all", wait)
	app.Press("id:undo-addons")
	app.WaitFor("text:已撤销", wait)

	app.Press("id:nav-light")
	waitText(t, app, "install-light", "安装")
	app.Press("id:install-light")
	app.WaitFor("id:current-light", wait)
	quit()
	app.WaitFor("id:battlenet", wait)
}

// TestTellsOfUpdates publishes a release while the app is open.
func TestTellsOfUpdates(t *testing.T) {
	src := newSource("v1")
	app := startEvery(t, 200*time.Millisecond, src, newGame(t), "zh-Hans")
	waitText(t, app, "install-light", "安装")
	app.Press("id:install-light")
	app.WaitFor("id:current-light", wait)
	app.Press("id:nav-history")
	src.version.Store("v2")
	app.WaitFor("text:3 个插件有更新", wait)
	app.Advance(time.Second)
	app.Screenshot("told")
	app.Press("text:查看详情")
	waitText(t, app, "install-light", "更新")
}

func TestSettings(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "zh-Hans")
	waitText(t, app, "install-light", "安装")
	app.Press("id:install-light")
	app.WaitFor("id:current-light", wait)
	app.Press("id:nav-settings")
	app.WaitFor("id:language", wait)
	app.Advance(time.Second)
	app.WaitFor("text:/MB · 可以撤销最近 5 次安装$/", wait)
	app.Screenshot("settings")

	app.Press("id:appearance")
	app.WaitFor("id:appearance-2", wait)
	app.Press("id:appearance-2")
	app.Advance(time.Second)
	app.Screenshot("settings-dark")
	app.Press("id:language")
	app.WaitFor("id:language-2", wait)
	app.Press("id:language-2")
	app.WaitFor("text:Appearance", wait)
	for key, want := range map[string]string{"locale": "en", "appearance": "dark"} {
		if saved, _ := app.Storage().GetItem(key); !strings.Contains(saved, want) {
			t.Errorf("%s is saved as %q, want %s", key, saved, want)
		}
	}
	app.Press("id:nav-light")
	app.WaitForGone("id:language", wait)
	if texts := app.Texts(); !slices.Contains(texts, "Light") {
		t.Errorf("shows %q in English", texts)
	}
}

// TestClearDownloads frees the cache and leaves what is installed alone.
func TestClearDownloads(t *testing.T) {
	game := newGame(t)
	app := start(t, newSource("v1"), game, "en-US")
	waitText(t, app, "install-light", "Install")
	app.Press("id:install-light")
	app.WaitFor("id:current-light", wait)
	app.Press("id:nav-settings")
	app.WaitFor("id:clear", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:clear") })
	app.Press("id:clear")
	app.WaitUntil(wait, func() bool { return !app.Enabled("id:clear") })
	if left, err := os.ReadDir(filepath.Join(game, "Interface", "AddOns")); err != nil || len(left) != 3 {
		t.Errorf("%d addons are left, %v", len(left), err)
	}
}

func TestDark(t *testing.T) {
	app := start(t, newSource("v1"), newGame(t), "zh-Hans", nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-Hans", Dark: true}))
	waitText(t, app, "install-light", "安装")
	app.Press("id:addon-questie")
	app.WaitFor("id:details", wait)
	app.Advance(time.Second)
	app.Screenshot("dark")
}

func TestShortVersion(t *testing.T) {
	for tag, want := range map[string]string{"bundle/v12.22.0+v1.1.16": "12.22.0", "Plater-v664": "664", "4.19.3": "4.19.3", "v431.2": "431.2", "": ""} {
		if got := shortVersion(tag); got != want {
			t.Errorf("%q: got %q, want %q", tag, got, want)
		}
	}
}
