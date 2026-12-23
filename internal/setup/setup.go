// Package setup takes a pack from its authors' releases to the game: it finds the releases, downloads them and installs them together.
package setup

import (
	"context"
	"fmt"
	"sync"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/internal/source"
)

// Source finds and downloads releases.
type Source interface {
	Latest(ctx context.Context, repo string) (source.Release, error)
	Download(ctx context.Context, r source.Release, dir string, progress func(int64)) (string, error)
}

// each runs f for every addon at once and returns the first failure in the pack's order, stopping the others.
func each(ctx context.Context, addons []catalog.Addon, f func(ctx context.Context, i int, a catalog.Addon) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	for i, a := range addons {
		wg.Go(func() {
			if err := f(ctx, i, a); err != nil {
				cancel(fmt.Errorf("%s: %w", a.Name, err))
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

// Latest returns the newest release of each addon, by addon id.
func Latest(ctx context.Context, src Source, addons []catalog.Addon) (map[string]source.Release, error) {
	found := make([]source.Release, len(addons))
	err := each(ctx, addons, func(ctx context.Context, i int, a catalog.Addon) (err error) {
		found[i], err = src.Latest(ctx, a.GitHub)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]source.Release, len(addons))
	for i, a := range addons {
		out[a.ID] = found[i]
	}
	return out, nil
}

// Install downloads the releases into cache and installs them as pack. progress receives the share downloaded, from 0 to 1, and may be called from several goroutines.
func Install(ctx context.Context, src Source, c *client.Client, pack string, addons []catalog.Addon, releases map[string]source.Release, cache string, progress func(float64)) error {
	var (
		mu    sync.Mutex
		total int64
		read  = make([]int64, len(addons))
		items = make([]client.Item, len(addons))
	)
	for _, a := range addons {
		total += releases[a.ID].Size
	}
	err := each(ctx, addons, func(ctx context.Context, i int, a catalog.Addon) error {
		r := releases[a.ID]
		path, err := src.Download(ctx, r, cache, func(n int64) {
			mu.Lock()
			defer mu.Unlock()
			read[i] = n
			var sum int64
			for _, n := range read {
				sum += n
			}
			progress(float64(sum) / float64(max(total, 1)))
		})
		items[i] = client.Item{Addon: a.ID, Version: r.Version, Archive: path}
		return err
	})
	if err != nil {
		return err
	}
	return c.Install(pack, items)
}
