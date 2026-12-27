package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/network"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
)

// asked is a source that remembers for which versions of the game it was asked, and says so in the version of a release.
type asked struct {
	*fakeSource
	mu    sync.Mutex
	games []string
}

func (a *asked) Latest(ctx context.Context, q source.Query) (source.Release, error) {
	a.mu.Lock()
	a.games = append(a.games, q.Game.ID)
	a.mu.Unlock()
	r, err := a.fakeSource.Latest(ctx, q)
	r.Version += "-" + q.Game.ID
	return r, err
}

func (a *asked) Releases(ctx context.Context, q source.Query) ([]source.Release, error) {
	r, err := a.Latest(ctx, q)
	return []source.Release{r}, err
}

// staleIndex is the built-in index as an old build has it, so that installing looks for newer releases.
func staleIndex(t *testing.T) map[string]map[string]setup.Found {
	t.Helper()
	index, err := setup.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, found := range index {
		for id, f := range found {
			found[id] = setup.Found{Release: f.Release}
		}
	}
	return index
}

// pick switches to another version of the game in the sidebar.
func pick(app *nsgotest.App, v game.Version) {
	ready(app, "game")
	ready(app, "game-"+v.ID)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:game") })
	settle(app)
}

func versionIn(t *testing.T, dir, id string) string {
	t.Helper()
	c, err := client.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	state, err := c.State()
	if err != nil {
		t.Fatal(err)
	}
	return state.Addons[id].Version
}

// TestVersionsOfTheGame switches between two installed versions. Each has its own library, releases and addons.
func TestVersionsOfTheGame(t *testing.T) {
	forever := newGame(t)
	retail := addVersion(t, forever, game.Retail)
	putAddon(t, retail, "Mine", "## Interface: 120107\n")
	src := &asked{fakeSource: newSource("v1")}
	app := startWith(t, deps{index: staleIndex(t), connect: func(network.Config, string) setup.Source { return src }}, src.fakeSource, forever, "en")

	// Forever comes first, and Questie is on offer there.
	visit(app, "browse")
	app.WaitFor("id:addon-questie", wait)
	app.WaitFor("text:WoW: Forever", wait)

	pick(app, game.Retail)
	app.WaitForGone("id:addon-questie", wait)
	fill(app, "id:search", "NDui")
	app.WaitFor("id:install-ndui", wait)
	app.Press("id:install-ndui")
	app.WaitUntil(wait, func() bool { return on(t, retail) == "ndui" })
	if got := on(t, forever); got != "" {
		t.Fatalf("Forever got %q", got)
	}
	src.mu.Lock()
	if slices.Contains(src.games, "forever") || !slices.Contains(src.games, "retail") {
		t.Errorf("releases were read for %v", src.games)
	}
	src.mu.Unlock()
	if got := versionIn(t, retail, "ndui"); got != "v1-retail" {
		t.Errorf("Retail got %q", got)
	}

	// The installed page lists both with their own count, and switches too.
	visit(app, "installed")
	app.WaitFor("id:version-header-retail", wait)
	app.WaitFor("id:found-Mine", wait)
	app.WaitFor("text:2 addons", wait)
	app.WaitUntil(wait, func() bool { return app.Enabled("id:game") })
	app.Press("id:game-version-forever")
	app.WaitFor("id:version-header-forever", wait)
	app.WaitForGone("id:found-Mine", wait)
	app.WaitFor("text:0 addons", wait)
	app.WaitFor("text:2 addons", wait)
}

// TestPacksPerVersion leaves out what a version of the game has no release for.
func TestPacksPerVersion(t *testing.T) {
	forever := newGame(t)
	retail := addVersion(t, forever, game.Retail)
	src := newSource("v1")
	app := startWith(t, deps{index: staleIndex(t)}, src, forever, "en")
	visit(app, "leveling")
	app.WaitFor("id:pack-leveling", wait)
	if app.Exists("id:left-out") {
		t.Fatal("Forever leaves addons out")
	}

	// Retail has too few of its addons, so its page gives way to the list.
	pick(app, game.Retail)
	app.WaitFor("id:packs-carousel", wait)
	if app.Exists("id:nav-leveling") {
		t.Fatal("the pack is still on offer")
	}
	installPack(t, app, "light")
	app.WaitFor("id:left-out", wait)
	if got := on(t, retail); strings.Contains(got, "questie") || len(strings.Fields(got)) != 2 {
		t.Fatalf("installed %q", got)
	}
}

// TestFindGames prefers the folders the player chose, then those beside the last one.
func TestFindGames(t *testing.T) {
	one, two := newGame(t), newGame(t)
	addVersion(t, one, game.Retail)
	era := addVersion(t, two, game.Era)
	dirs := func(list []*client.Client) map[string]string {
		out := map[string]string{}
		for _, c := range list {
			out[c.Game.ID] = c.Dir
		}
		return out
	}
	more := func() []*client.Client { return client.Versions(filepath.Dir(two)) }
	got := dirs(find(map[string]string{"forever": one, "titan": era, "classic": "/nowhere"}, "", more))
	if len(got) != 2 || got["forever"] != one || got["era"] != era {
		t.Errorf("got %v", got)
	}
	got = dirs(find(nil, one, more))
	if len(got) != 3 || got["forever"] != one || got["era"] != era {
		t.Errorf("got %v", got)
	}
}

// TestUnavailableEverywhere gives the reasons that hold for every version of the game under each, and the others only under Forever.
func TestUnavailableEverywhere(t *testing.T) {
	forever := newGame(t)
	addVersion(t, forever, game.Retail)
	app := start(t, newSource("v1"), forever, "zh-Hans")
	pick(app, game.Retail)
	visit(app, "browse")
	for _, name := range []string{"老农", "有爱"} {
		fill(app, "id:search", name)
		app.WaitFor("id:unavailable", wait)
		app.WaitFor("id:use-bigfoot", wait)
	}
	settle(app)
	app.Screenshot("unavailable-retail")
	fill(app, "id:search", "weakauras")
	app.WaitForGone("id:unavailable", wait)
}
