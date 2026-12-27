// Command genindex writes the releases the catalog's addons have now for each version of the game, which the app starts from instead of spending GitHub's 60 anonymous requests an hour. Set GITHUB_TOKEN: the catalog has more addons than that. With addon ids as arguments it reads only those and keeps the rest.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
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

// once answers a repeated request from memory, because every version of the game is looked for in the same releases.
type once struct {
	http.RoundTripper
	seen sync.Map
}

func (o *once) RoundTrip(req *http.Request) (*http.Response, error) {
	key := req.Method + " " + req.URL.String()
	if data, ok := o.seen.Load(key); ok {
		return http.ReadResponse(bufio.NewReader(bytes.NewReader(data.([]byte))), req)
	}
	res, err := o.RoundTripper.RoundTrip(req)
	if err != nil || res.StatusCode >= 400 {
		return res, err
	}
	data, err := httputil.DumpResponse(res, true)
	if err != nil {
		return nil, errors.Join(err, res.Body.Close())
	}
	o.seen.Store(key, data)
	return res, nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cat, err := catalog.Builtin()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "genindex-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	direct := withToken(os.Getenv("GITHUB_TOKEN"))
	src := source.Any{GitHub: source.GitHub{HTTP: &http.Client{Transport: &once{RoundTripper: direct}}}}
	files := source.Any{GitHub: source.GitHub{HTTP: &http.Client{Transport: direct}}}

	before, err := setup.Index()
	if err != nil {
		return err
	}

	// Nothing is written unless every version could be read.
	only := os.Args[1:]
	index := map[string][]byte{}
	for _, v := range game.All {
		queries := map[string]source.Query{}
		for _, a := range cat.Addons {
			if q := setup.QueryOf(v, a); q.Repo != "" && (len(only) == 0 || slices.Contains(only, a.ID)) {
				queries[a.ID] = q
			}
		}
		found := setup.Check(ctx, src, queries, nil)
		for id, f := range found {
			// The catalog lists only addons for Forever. What it lacks elsewhere is no mistake.
			if v != game.Forever && (errors.Is(f.Err, source.ErrNoRelease) || errors.Is(f.Err, source.ErrNoChecksum)) {
				delete(found, id)
				continue
			}
			if f.Err != nil {
				return errors.Join(errors.New(v.ID+": "+id), f.Err)
			}
			// An archive can lack what its release.json says, and the file name patterns were written for Forever. Only the archive itself tells, and one that was listed before has been read.
			if v != game.Forever && (f.Release.SHA256 != before[v.ID][id].Release.SHA256 || f.Release.MD5 != before[v.ID][id].Release.MD5) {
				ok, err := madeFor(ctx, files, f.Release, dir, v)
				if err != nil {
					return errors.Join(errors.New(v.ID+": "+id), err)
				}
				if !ok {
					log.Printf("%s: %s is not made for it", v.ID, f.Release.Asset)
					delete(found, id)
					continue
				}
			}
			// The notes are read when somebody opens the details.
			f.Release.Notes = ""
			found[id] = f
		}
		if len(only) > 0 {
			for id, f := range before[v.ID] {
				if !slices.Contains(only, id) {
					found[id] = f
				}
			}
		}
		data, err := json.MarshalIndent(found, "", " ")
		if err != nil {
			return err
		}
		index[v.ID] = append(data, '\n')
		log.Printf("%s: %d of %d addons", v.ID, len(found), len(cat.Addons))
	}
	for id, data := range index {
		if err := os.WriteFile(filepath.Join("internal", "setup", "releases", id+".json"), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// madeFor reports whether the archive of r holds an addon for v.
func madeFor(ctx context.Context, files source.Any, r source.Release, dir string, v game.Version) (bool, error) {
	path, err := files.Download(ctx, r, dir, func(int64) {})
	if err != nil {
		return false, err
	}
	in, err := client.Inspect(path, v)
	return in.Supported, err
}
