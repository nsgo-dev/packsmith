//go:build live

package setup

import (
	"context"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/source"
)

// withToken signs API requests, because the catalog has more addons than GitHub allows anonymous requests in an hour. Downloads go to other hosts and never see the token.
type withToken string

func (t withToken) RoundTrip(req *http.Request) (*http.Response, error) {
	if t != "" && req.URL.Host == "api.github.com" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+string(t))
	}
	return http.DefaultTransport.RoundTrip(req)
}

// TestLiveCatalog downloads the newest release of every addon in the catalog for each version of the game that the index lists it for, checks that it is made for that version, and for Forever compares the folders in it with those listed. Set GITHUB_TOKEN, or GitHub stops answering partway. It moves about 400 MB for each version; -run 'TestLiveCatalog/^forever$/^questie$' checks one addon.
func TestLiveCatalog(t *testing.T) {
	cat, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	gh := source.Any{GitHub: source.GitHub{HTTP: &http.Client{Transport: withToken(os.Getenv("GITHUB_TOKEN"))}}}
	index, err := Index()
	if err != nil {
		t.Fatal(err)
	}
	slots := make(chan struct{}, 4)
	for _, v := range game.All {
		t.Run(v.ID, func(t *testing.T) {
			for _, a := range cat.Addons {
				if _, ok := index[v.ID][a.ID]; !ok {
					continue
				}
				t.Run(a.ID, func(t *testing.T) {
					t.Parallel()
					slots <- struct{}{}
					defer func() { <-slots }()
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
					defer cancel()
					r, err := gh.Latest(ctx, QueryOf(v, a))
					if err != nil {
						t.Fatal(err)
					}
					path, err := gh.Download(ctx, r, t.TempDir(), func(int64) {})
					if err != nil {
						t.Fatal(err)
					}
					in, err := client.Inspect(path, v)
					if err != nil {
						t.Fatal(err)
					}
					if !in.Supported {
						t.Errorf("%s is not made for %s", r.Asset, v.ID)
					}
					t.Logf("%s, skipped files: %v", r.Asset, in.Skipped)
					// Authors split their addons differently for other versions, which nothing here relies on.
					if v != game.Forever {
						return
					}
					var got []string
					for _, f := range in.Folders {
						got = append(got, f.Name)
					}
					want := slices.Clone(a.Folders)
					if len(r.Folders) > 0 {
						// The catalog names only the main folder of a collection. The rest is listed with each release.
						if !slices.Contains(got, a.Folders[0]) {
							t.Errorf("%s lacks %s", r.Asset, a.Folders[0])
						}
						want = slices.Clone(r.Folders)
					}
					slices.Sort(got)
					slices.Sort(want)
					if !slices.Equal(got, want) {
						t.Errorf("%s holds %s, the catalog lists %s", r.Asset, strings.Join(got, " "), strings.Join(want, " "))
					}
				})
			}
		})
	}
}
