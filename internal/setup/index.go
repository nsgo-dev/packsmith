package setup

import (
	"embed"
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/source"
)

//go:generate go run -C ../.. ./cmd/genindex

//go:embed releases/*.json
var releases embed.FS

// Index is every catalog addon's newest release for each version of the game when the app was built, by the ids of the version and the addon. An addon that is missing had none.
func Index() (map[string]map[string]Found, error) {
	out := map[string]map[string]Found{}
	for _, v := range game.All {
		data, err := releases.ReadFile("releases/" + v.ID + ".json")
		if err != nil {
			return nil, err
		}
		var found map[string]Found
		if err := json.Unmarshal(data, &found); err != nil {
			return nil, fmt.Errorf("read the built-in releases for %s: %w", v.ID, err)
		}
		out[v.ID] = found
	}
	return out, nil
}

// QueryOf is where to find the releases of a for v.
func QueryOf(v game.Version, a catalog.Addon) source.Query {
	return source.Query{Game: v, Repo: a.RepoFor(v), Asset: a.AssetFor(v), Tukui: a.Tukui, Gitee: a.Gitee[v.ID]}
}
