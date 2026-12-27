// Package setup takes addons from their authors' releases to the game: it finds the releases, adds what they need and downloads them.
package setup

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/source"
)

const (
	// parallel is how many requests or downloads run at once.
	parallel = 4
	// fullLook is how long an unchanged tag is trusted. Some authors publish one release per game version, so the newest tag may not be the one looked for.
	fullLook = 24 * time.Hour
)

// ErrBanned means an archive holds an addon that Chinese servers do not allow.
var ErrBanned = errors.New("addon is not allowed on Chinese servers")

// Source finds and downloads releases.
type Source interface {
	Latest(ctx context.Context, q source.Query) (source.Release, error)
	Releases(ctx context.Context, q source.Query) ([]source.Release, error)
	Assets(ctx context.Context, repo string) ([]source.Release, error)
	Tag(ctx context.Context, q source.Query) (string, error)
	Download(ctx context.Context, r source.Release, dir string, progress func(int64)) (string, error)
}

// Found is the newest release of an addon as last read. After a failure Err is set and Release stays the one read before.
type Found struct {
	Release source.Release
	Tag     string    // The repository's newest tag then.
	At      time.Time // When the releases themselves were read.
	Err     error     `json:"-"`
}

// each runs f for every index, a few at a time.
func each(n int, f func(i int)) {
	slots := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			f(i)
		})
	}
	wg.Wait()
}

// Check reads the newest release of every query, by addon id. A failure of one leaves the others alone. Where the repository's newest tag has not changed it keeps what is known, which spares GitHub's hourly limit.
func Check(ctx context.Context, src Source, queries map[string]source.Query, known map[string]Found) map[string]Found {
	ids := make([]string, 0, len(queries))
	for id := range queries {
		ids = append(ids, id)
	}
	found := make([]Found, len(ids))
	each(len(ids), func(i int) { found[i] = check(ctx, src, queries[ids[i]], known[ids[i]]) })
	out := make(map[string]Found, len(ids))
	for i, id := range ids {
		out[id] = found[i]
	}
	return out
}

func check(ctx context.Context, src Source, q source.Query, known Found) Found {
	known.Err = nil
	// Without the tag the releases still say what is newest.
	tag, tagErr := src.Tag(ctx, q)
	if tagErr == nil && known.Release.URL != "" && known.Tag == tag && time.Since(known.At) < fullLook {
		return known
	}
	r, err := src.Latest(ctx, q)
	if err != nil {
		// Being out of requests is no reason to doubt a release whose tag is still the newest.
		if !errors.Is(err, source.ErrRateLimited) || tagErr != nil || known.Release.URL == "" || known.Tag != tag {
			known.Err = err
		}
		return known
	}
	return Found{Release: r, Tag: tag, At: time.Now().Round(0)}
}

// Missing returns what the addons need that the game does not have yet, by catalog id. An addon needs nothing whose folder is already there.
func Missing(cat catalog.Catalog, ids, folders []string) []string {
	var out []string
	for _, id := range cat.WithRequires(ids) {
		a, _ := cat.Addon(id)
		if !slices.Contains(ids, id) && !has(folders, a.Folders[0]) {
			out = append(out, id)
		}
	}
	return out
}

// Want is an addon to download.
type Want struct {
	ID, Name string
	Query    source.Query // Where to look again if the release is gone.
	Release  source.Release
	Packs    []string
}

// Fetch downloads the addons into cache and checks that none is banned. It returns those that worked in order, and what went wrong with the others by id. progress receives the share of an addon's download, from 0 to 1, from several goroutines.
func Fetch(ctx context.Context, src Source, wants []Want, cache string, progress func(id string, share float64)) ([]client.Item, map[string]error) {
	items := make([]client.Item, len(wants))
	errs := make([]error, len(wants))
	each(len(wants), func(i int) {
		w := wants[i]
		report := func(n int64) { progress(w.ID, min(1, float64(n)/float64(max(w.Release.Size, 1)))) }
		path, err := src.Download(ctx, w.Release, cache, report)
		if errors.Is(err, source.ErrReplaced) {
			if w.Release, err = src.Latest(ctx, w.Query); err == nil {
				path, err = src.Download(ctx, w.Release, cache, report)
			}
		}
		if err == nil {
			err = Allowed(path)
		}
		if err != nil {
			errs[i] = err
			return
		}
		sum := w.Release.SHA256
		if sum == "" {
			// The source lists none, so the one computed while downloading counts.
			sum = strings.TrimSuffix(filepath.Base(path), ".zip")
		}
		items[i] = client.Item{ID: w.ID, Name: w.Name, Version: w.Release.Version, Published: w.Release.Published, SHA256: sum, Archive: path, Repo: w.Release.Repo, Origin: client.OriginRelease, Packs: w.Packs}
	})
	failed := map[string]error{}
	var ok []client.Item
	for i, w := range wants {
		if errs[i] != nil {
			failed[w.ID] = errs[i]
		} else {
			ok = append(ok, items[i])
		}
	}
	return ok, failed
}

// Allowed returns ErrBanned if the archive holds a folder of an addon that is not allowed.
func Allowed(archive string) error {
	// The names of the folders are the same whatever version of the game they are for.
	in, err := client.Inspect(archive, game.Version{})
	if err != nil {
		return err
	}
	for _, f := range in.Folders {
		if _, bad := Banned(f.Name); bad {
			return fmt.Errorf("%s: %w", f.Name, ErrBanned)
		}
	}
	return nil
}

// Banned looks the folder up in the list of addons that are not allowed.
func Banned(folder string) (catalog.Banned, bool) {
	// The list ships with the app and its tests read it, so it always parses.
	list, _ := catalog.BannedFolders()
	for _, b := range list {
		if b.Is(folder) {
			return b, true
		}
	}
	return catalog.Banned{}, false
}

// Switch turns the state towards a pack: it turns the pack's own addons on and those another pack brought off. What the player added alone stays as it is.
func Switch(state client.State, pack string, members []string) client.Change {
	ch := client.Change{Kind: client.KindPack, Pack: &pack}
	for id, a := range state.Addons {
		member := slices.Contains(members, id)
		switch {
		case member && a.Disabled:
			ch.Enable = append(ch.Enable, id)
		case !member && !a.Disabled && len(a.Packs) > 0:
			ch.Disable = append(ch.Disable, id)
		}
	}
	slices.Sort(ch.Enable)
	slices.Sort(ch.Disable)
	return ch
}

func has(folders []string, name string) bool {
	return slices.ContainsFunc(folders, func(f string) bool { return strings.EqualFold(f, name) })
}
