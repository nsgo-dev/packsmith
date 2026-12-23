//go:build live

package setup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/internal/source"
)

// TestLivePacks installs every built-in pack from its real releases into a throwaway game directory, then undoes it.
func TestLivePacks(t *testing.T) {
	cat, err := catalog.Builtin()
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
			addons := cat.AddonsOf(p)
			releases, err := Latest(ctx, source.GitHub{}, addons)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			if err := Install(ctx, source.GitHub{}, c, p.ID, addons, releases, t.TempDir(), func(float64) {}); err != nil {
				t.Fatal(err)
			}
			state, err := c.State()
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range addons {
				t.Logf("%s %s: %d folders", a.ID, state.Addons[a.ID].Version, len(state.Addons[a.ID].Folders))
			}
			t.Logf("installed in %s", time.Since(start).Round(time.Second))
			if err := c.Undo(true); err != nil {
				t.Fatal(err)
			}
			left, err := os.ReadDir(filepath.Join(dir, "Interface", "AddOns"))
			if err != nil || len(left) != 0 {
				t.Fatalf("undo left %v, %v", left, err)
			}
		})
	}
}
