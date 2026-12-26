package app

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

// gameName is what players call a version of the game.
func gameName(cx *core.Scope, v game.Version) string {
	switch v {
	case game.Retail:
		return locales.GameRetail(cx)
	case game.Classic:
		return locales.GameClassic(cx)
	case game.Anniversary:
		return locales.GameAnniversary(cx)
	case game.Era:
		return locales.GameEra(cx)
	case game.Titan:
		return locales.GameTitan(cx)
	}
	return locales.GameForever(cx)
}

// versionOf is the version of c, or Forever, which the catalog is made for, while no game is found.
func versionOf(c *client.Client) game.Version {
	if c == nil {
		return game.Forever
	}
	return c.Game
}

// version is the version of the game that shows. What is on offer and every release belong to it.
func (m *model) version() game.Version { return versionOf(m.game.Get()) }

func (m *model) versionNow() game.Version { return versionOf(m.game.GetUntracked()) }

// known are the newest releases for the version that shows, by addon id.
func (m *model) known() map[string]setup.Found { return m.found.Get()[m.version().ID] }

func (m *model) knownNow() map[string]setup.Found { return m.found.GetUntracked()[m.versionNow().ID] }

// learn keeps newly read releases for v, for the next launch too.
func (m *model) learn(v game.Version, found map[string]setup.Found) {
	all := maps.Clone(m.found.GetUntracked())
	mine := maps.Clone(all[v.ID])
	if mine == nil {
		mine = map[string]setup.Found{}
	}
	maps.Copy(mine, found)
	all[v.ID] = mine
	m.found.Set(all)
	// Without the saved copy the next launch only asks again.
	_ = m.releases[v.ID].Set(mine)
}

// supported finds the catalog's addons that can be installed into the version that shows: those that had a release for it, as had all they need. The catalog is made for Forever, where that is every addon, so the answer there is nil.
func (m *model) supported() map[string]bool {
	if m.version() == game.Forever {
		return nil
	}
	known, out := m.known(), map[string]bool{}
	for _, a := range m.catalog.Addons {
		if !slices.ContainsFunc(m.catalog.WithRequires([]string{a.ID}), func(id string) bool { return known[id].Release.URL == "" }) {
			out[a.ID] = true
		}
	}
	return out
}

// offered reports whether the catalog's addon can be installed into the version that shows.
func (m *model) offered(id string) bool {
	return m.version() == game.Forever || m.offers.Get()[id]
}

// offer keeps the addons on offer.
func (m *model) offer(list []catalog.Addon) []catalog.Addon {
	return slices.DeleteFunc(slices.Clone(list), func(a catalog.Addon) bool { return !m.offered(a.ID) })
}

// match finds the addon on offer that these folders in the game belong to.
func (m *model) match(folders []string) (catalog.Addon, bool) {
	a, ok := m.catalog.Match(folders)
	return a, ok && m.offered(a.ID)
}

// assetKey is what the file name pattern a player picked for an addon is kept under. The file for one version of the game says nothing about another's.
func assetKey(v game.Version, id string) string {
	if v == game.Forever {
		return id
	}
	return v.ID + " " + id
}

// queryOf is where to find an addon's releases for the version that shows.
func (m *model) queryOf(id string) source.Query {
	v := m.version()
	q := setup.QueryOf(v, m.info(id))
	if a, listed := m.catalog.Addon(id); listed && v != game.Forever && a.Assets[v.ID] == "" && m.index[v.ID][id].Release.URL == "" {
		// This pattern names files for Forever. The index holds the addons whose files were found to be for this version too.
		q.Asset = ""
	}
	return q
}

// find returns the installed versions of the game: those in the folders the player chose, by version, those beside the one used last, and then those of more.
func find(chosen map[string]string, last string, more func() []*client.Client) []*client.Client {
	found := map[string]*client.Client{}
	add := func(list []*client.Client) {
		for _, c := range list {
			if found[c.Game.ID] == nil {
				found[c.Game.ID] = c
			}
		}
	}
	for id, dir := range chosen {
		if c, err := client.Open(dir); err == nil && c.Game.ID == id {
			add([]*client.Client{c})
		}
	}
	add(client.Versions(last))
	if more != nil {
		add(more())
	}
	return slices.Collect(maps.Values(found))
}

// startUp opens the game used last, or else the first one found.
func (m *model) startUp() {
	chosen, last := m.dirs.GetUntracked(), m.dir.GetUntracked()
	c, err := client.Open(last)
	if err != nil {
		m.setGames(find(chosen, last, m.discover))
		if list := m.games.GetUntracked(); len(list) > 0 {
			m.open(list[0])
		}
		return
	}
	m.setGames(find(chosen, last, nil))
	m.open(m.listed(c))
	// Looking on every disk can take a while, and the player need not wait for it.
	m.spawn(func(context.Context) {
		list := find(chosen, last, m.discover)
		m.cx.Post(func() {
			// A folder chosen meanwhile knows better.
			if maps.Equal(chosen, m.dirs.GetUntracked()) {
				m.setGames(list)
			}
		})
	})
}

// setGames takes in which versions of the game are there. One that was there before stays the same client.
func (m *model) setGames(list []*client.Client) {
	before := m.games.GetUntracked()
	list = slices.Clone(list)
	for i, c := range list {
		if j := slices.IndexFunc(before, func(old *client.Client) bool { return old.Dir == c.Dir && old.Game == c.Game }); j >= 0 {
			list[i] = before[j]
		}
	}
	slices.SortFunc(list, func(a, b *client.Client) int { return slices.Index(game.All, a.Game) - slices.Index(game.All, b.Game) })
	for c, stop := range m.watching {
		if !slices.Contains(list, c) {
			stop()
			delete(m.watching, c)
			delete(m.wasRunning, c)
		}
	}
	m.games.Set(list)
	if len(list) < 2 {
		// The one that shows is counted as it is read.
		return
	}
	m.spawn(func(context.Context) {
		counts := map[string]int{}
		for _, c := range list {
			state, err1 := c.State()
			others, err2 := c.Scan()
			if errors.Join(err1, err2) == nil {
				counts[c.Game.ID] = len(state.Addons) + len(others)
			}
		}
		m.cx.Post(func() { m.counts.Set(counts) })
	})
}

// listed returns the client of the list that stands for the same folder as c.
func (m *model) listed(c *client.Client) *client.Client {
	for _, known := range m.games.GetUntracked() {
		if known.Dir == c.Dir && known.Game == c.Game {
			return known
		}
	}
	return c
}

// total is how many addons a version of the game has, managed here or not.
func (m *model) total(c *client.Client) int {
	if m.game.Get() == c {
		return len(m.state.Get().Addons) + len(m.others.Get())
	}
	return m.counts.Get()[c.Game.ID]
}

// switchTo shows another version of the game, also at the next launch.
func (m *model) switchTo(id string) {
	i := slices.IndexFunc(m.games.GetUntracked(), func(c *client.Client) bool { return c.Game.ID == id })
	if i < 0 || m.versionNow().ID == id || core.Untracked(m.cx, m.busy) {
		return
	}
	c := m.games.GetUntracked()[i]
	// Without the saved path the next launch only starts with the other one.
	_ = m.dir.Set(c.Dir)
	m.open(c)
}

// leave forgets what belongs to the game that showed until now.
func (m *model) leave(c *client.Client) {
	m.counts.Set(withCount(m.counts.GetUntracked(), c.Game.ID, core.Untracked(m.cx, func() int { return m.total(c) })))
	m.state.Set(client.State{})
	m.others.Set(nil)
	m.folders.Set(nil)
	m.history.Set(nil)
	m.snapshots.Set(nil)
	m.problems.Set(nil)
	m.font.Set(client.Font{})
	m.recovered.Set(false)
	m.failed.Set(map[string]error{})
	m.versions.Set(map[string][]source.Release{})
	m.filter.Set("")
	m.addon.Set("")
	m.told = nil
}

func withCount(counts map[string]int, id string, n int) map[string]int {
	out := maps.Clone(counts)
	if out == nil {
		out = map[string]int{}
	}
	out[id] = n
	return out
}

// gameSelect chooses the version of the game that shows, once there are several.
func (m *model) gameSelect(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return len(m.games.Get()) > 1 }, Then: func(cx *core.Scope) core.Node {
		return ui.Select[string]{
			TestID: "game", LabelFunc: func() string { return locales.CheckGame(cx) },
			Style:    core.Style{Width: core.Pct(100), Height: core.Pt(34), CornerRadius: 9, Margin: core.Edges{Bottom: 8}},
			Value:    func() string { return m.version().ID },
			OnChange: m.switchTo,
			Disabled: m.busy,
			OptionsFunc: func() []ui.Option[string] {
				var out []ui.Option[string]
				for _, c := range m.games.Get() {
					out = append(out, ui.Option[string]{Value: c.Game.ID, Label: gameName(cx, c.Game), TestID: "game-" + c.Game.ID})
				}
				return out
			},
		}
	}}
}
