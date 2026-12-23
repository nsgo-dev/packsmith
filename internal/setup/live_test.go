//go:build live

package setup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/network"
	"github.com/nsgo-dev/packsmith/internal/source"
)

// TestLivePacks installs every built-in pack from its real releases into a throwaway game directory, then undoes it.
func TestLivePacks(t *testing.T) {
	cat, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	// Starting from the built-in index, as the app does, needs no request of the hourly limit unless a release is new.
	index, err := Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range cat.Packs {
		t.Run(p.ID, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".flavor.info"), []byte("Product Flavor!STRING:0\nwowf\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			c, err := client.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			queries := map[string]source.Query{}
			for _, a := range cat.AddonsOf(p) {
				queries[a.ID] = source.Query{Repo: a.GitHub, Asset: a.Asset, Tukui: a.Tukui}
			}
			gh := source.Any{GitHub: source.GitHub{HTTP: network.New(network.Config{})}}
			var wants []Want
			for id, f := range Check(ctx, gh, queries, index) {
				if f.Err != nil {
					t.Fatal(id, f.Err)
				}
				wants = append(wants, Want{ID: id, Name: id, Release: f.Release, Packs: []string{p.ID}})
			}
			items, failed := Fetch(ctx, gh, wants, t.TempDir(), func(string, float64) {})
			if len(failed) > 0 {
				t.Fatal(failed)
			}
			change := Switch(client.State{}, p.ID, p.Addons)
			change.Put = items
			if _, err := c.Apply(change); err != nil {
				t.Fatal(err)
			}
			state, err := c.State()
			if err != nil {
				t.Fatal(err)
			}
			for id, a := range state.Addons {
				t.Logf("%s %s: %d folders", id, a.Version, len(a.Folders))
			}
			if problems, err := c.Health(); err != nil || len(problems) > 0 {
				t.Errorf("problems %v, %v", problems, err)
			}
			t.Logf("installed in %s", time.Since(start).Round(time.Second))
			if err := c.Undo(false); err != nil {
				t.Fatal(err)
			}
			left, err := os.ReadDir(filepath.Join(dir, "Interface", "AddOns"))
			if err != nil || len(left) != 0 {
				t.Fatalf("undo left %v, %v", left, err)
			}
		})
	}
}
