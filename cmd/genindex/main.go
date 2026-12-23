// Command genindex writes the releases the catalog's addons have now, which the app starts from instead of spending GitHub's 60 anonymous requests an hour. Set GITHUB_TOKEN: the catalog has more addons than that.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
)

// withToken signs API requests only. Downloads go to other hosts and never see the token.
type withToken string

func (t withToken) RoundTrip(req *http.Request) (*http.Response, error) {
	if t != "" && req.URL.Host == "api.github.com" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+string(t))
	}
	return http.DefaultTransport.RoundTrip(req)
}

func main() {
	cat, err := catalog.Builtin()
	if err != nil {
		log.Fatal(err)
	}
	queries := map[string]source.Query{}
	for _, a := range cat.Addons {
		queries[a.ID] = source.Query{Repo: a.GitHub, Asset: a.Asset, Tukui: a.Tukui}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	found := setup.Check(ctx, source.Any{GitHub: source.GitHub{HTTP: &http.Client{Transport: withToken(os.Getenv("GITHUB_TOKEN"))}}}, queries, nil)
	for id, f := range found {
		if f.Err != nil {
			log.Fatalf("%s: %v", id, f.Err)
		}
		// The notes are read when somebody opens the details.
		f.Release.Notes = ""
		found[id] = f
	}
	data, err := json.MarshalIndent(found, "", " ")
	if err == nil {
		err = os.WriteFile("internal/setup/releases.json", append(data, '\n'), 0o644)
	}
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d releases", len(found))
}
