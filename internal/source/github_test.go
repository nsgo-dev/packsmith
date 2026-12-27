package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/packsmith/internal/game"
)

var ctx = context.Background()

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// hub is a small GitHub with one repository, o/r. Files are served by name, and requests are counted by path.
type hub struct {
	GitHub
	files map[string]string

	mu   sync.Mutex
	hits map[string]int
}

func (h *hub) count(path string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hits[path]
}

func newHub(t *testing.T, releases []release, files map[string]string) *hub {
	t.Helper()
	h := &hub{files: files, hits: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.hits[r.URL.Path]++
		h.mu.Unlock()
		if r.URL.Path == "/repos/o/r/releases" {
			json.NewEncoder(w).Encode(releases)
			return
		}
		content, ok := h.files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, content)
	}))
	t.Cleanup(srv.Close)
	for i := range releases {
		for j := range releases[i].Assets {
			a := &releases[i].Assets[j]
			a.URL = srv.URL + "/" + releases[i].Tag + "/" + a.Name
		}
	}
	h.GitHub = GitHub{API: srv.URL, Web: srv.URL, pause: time.Millisecond}
	return h
}

func zip(name, content string) asset {
	return asset{Name: name, Size: int64(len(content)), Digest: "sha256:" + sum(content)}
}

func day(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }

var info = asset{Name: "release.json"}

const (
	foreverMeta = `{"releases":[{"filename":"nolib.zip","nolib":true,"metadata":[{"flavor":"forever"}]},{"filename":"a.zip","metadata":[{"flavor":"mainline"},{"flavor":"forever"}]}]}`
	retailMeta  = `{"releases":[{"filename":"a.zip","metadata":[{"flavor":"mainline"}]}]}`
)

func TestLatest(t *testing.T) {
	h := newHub(t, []release{
		{Tag: "v4", Draft: true, Published: day(9)},
		{Tag: "v3-beta", Prerelease: true, Published: day(8)},
		{Tag: "v1", Published: day(1), Assets: []asset{info, zip("a.zip", "old")}},
		{Tag: "v2", Published: day(2), Page: "page", Notes: "news", Assets: []asset{info, zip("a.zip", "data")}},
	}, map[string]string{"v1/release.json": foreverMeta, "v2/release.json": foreverMeta})
	got, err := h.Latest(ctx, Query{Game: game.Forever, Repo: "o/r"})
	want := Release{Repo: "o/r", Version: "v2", Asset: "a.zip", URL: h.API + "/v2/a.zip", Size: 4, SHA256: sum("data"), Published: day(2), Page: "page", Notes: "news"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if h.count("/v1/release.json") != 0 {
		t.Error("read an older release although the newest fits")
	}
}

func TestReleaseSelection(t *testing.T) {
	noDigest := asset{Name: "a.zip", Size: 4}
	for name, c := range map[string]struct {
		assets []asset
		meta   string
		query  string
		want   string
		err    error
	}{
		"other game":           {assets: []asset{info, zip("a.zip", "data")}, meta: retailMeta, err: ErrNoRelease},
		"metadata over query":  {assets: []asset{info, zip("a.zip", "data")}, meta: retailMeta, query: `a\.zip`, err: ErrNoRelease},
		"no checksum":          {assets: []asset{info, noDigest}, meta: foreverMeta, err: ErrNoChecksum},
		"other checksum":       {assets: []asset{info, {Name: "a.zip", Digest: "md5:00"}}, meta: foreverMeta, err: ErrNoChecksum},
		"no metadata":          {assets: []asset{zip("a.zip", "data")}, err: ErrNoRelease},
		"pattern":              {assets: []asset{zip("A-1.zip", "x"), zip("A-1-Forever.zip", "data")}, query: `^A-[0-9.]+-Forever\.zip$`, want: "A-1-Forever.zip"},
		"pattern misses":       {assets: []asset{zip("A-1.zip", "x")}, query: `Forever`, err: ErrNoRelease},
		"pattern, no checksum": {assets: []asset{noDigest}, query: `a`, err: ErrNoChecksum},
		"no files":             {query: `a`, err: ErrNoRelease},
	} {
		h := newHub(t, []release{{Tag: "v", Assets: c.assets}}, map[string]string{"v/release.json": c.meta})
		q := Query{Game: game.Forever, Repo: "o/r", Asset: c.query}
		r, err := h.Latest(ctx, q)
		if !errors.Is(err, c.err) || r.Asset != c.want {
			t.Errorf("%s: latest is %q, %v", name, r.Asset, err)
		}
		if _, err := h.Releases(ctx, q); !errors.Is(err, c.err) {
			t.Errorf("%s: releases failed with %v", name, err)
		}
	}
	h := newHub(t, nil, nil)
	if _, err := h.Latest(ctx, Query{Game: game.Forever, Repo: "o/r", Asset: "("}); err == nil {
		t.Error("accepted a broken pattern")
	}
	if _, err := h.Latest(ctx, Query{Game: game.Forever, Repo: "o/r"}); !errors.Is(err, ErrNoRelease) {
		t.Errorf("no releases: got %v", err)
	}
	if _, err := h.Latest(ctx, Query{Repo: "o/gone"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no repository: got %v", err)
	}
	if _, err := h.Latest(ctx, Query{Repo: "../user"}); !errors.Is(err, ErrNotRepo) {
		t.Errorf("a path: got %v", err)
	}
}

// TestFilePerVersion picks the file and the release made for each version of the game.
func TestFilePerVersion(t *testing.T) {
	h := newHub(t, []release{
		{Tag: "v3", Published: day(3), Assets: []asset{info, zip("a.zip", "retail"), zip("a-bcc.zip", "bcc"), zip("a-forever.zip", "forever")}},
		{Tag: "v2", Published: day(2), Assets: []asset{info, zip("a.zip", "old")}},
	}, map[string]string{
		"v3/release.json": `{"releases":[{"filename":"a.zip","metadata":[{"flavor":"mainline","interface":120107}]},{"filename":"a-bcc.zip","metadata":[{"flavor":"bcc","interface":20506}]},{"filename":"a-forever.zip","metadata":[{"flavor":"forever","interface":16001}]},{"filename":"a.zip","metadata":[{"flavor":"mists","interface":40402}]}]}`,
		"v2/release.json": `{"releases":[{"filename":"a.zip","metadata":[{"flavor":"classic","interface":11509},{"flavor":"mainline","interface":110207}]}]}`,
	})
	for v, want := range map[game.Version]string{game.Forever: "v3 a-forever.zip", game.Retail: "v3 a.zip", game.Anniversary: "v3 a-bcc.zip", game.Era: "v2 a.zip"} {
		r, err := h.Latest(ctx, Query{Game: v, Repo: "o/r"})
		if got := r.Version + " " + r.Asset; err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", v.ID, got, err, want)
		}
	}
	// The release from the last expansion does not count, nor does a number that does not fit its flavor.
	if list, err := h.Releases(ctx, Query{Game: game.Retail, Repo: "o/r"}); err != nil || len(list) != 1 {
		t.Errorf("retail: got %+v, %v", list, err)
	}
	for _, v := range []game.Version{game.Classic, game.Titan} {
		if _, err := h.Latest(ctx, Query{Game: v, Repo: "o/r"}); !errors.Is(err, ErrNoRelease) {
			t.Errorf("%s: got %v", v.ID, err)
		}
	}
}

// Some authors publish one release per game version, so most of the list is for other games.
func TestReleasesPerGameVersion(t *testing.T) {
	var all []release
	files := map[string]string{}
	for i := range 20 {
		tag := fmt.Sprintf("v%d", 20-i)
		all = append(all, release{Tag: tag, Published: day(20 - i), Assets: []asset{info, zip("a.zip", tag)}})
		files[tag+"/release.json"] = retailMeta
	}
	files["v12/release.json"], files["v3/release.json"], files["v2/release.json"] = foreverMeta, foreverMeta, foreverMeta
	all[17].Assets[1].Digest = "" // v3, from before GitHub had checksums.
	files["v5/release.json"] = "not json"
	h := newHub(t, all, files)
	got, err := h.Releases(ctx, Query{Game: game.Forever, Repo: "o/r"})
	if err != nil || len(got) != 2 || got[0].Version != "v12" || got[1].Version != "v2" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if r, err := h.Latest(ctx, Query{Game: game.Forever, Repo: "o/r"}); err != nil || r.Version != "v12" {
		t.Errorf("latest is %q, %v", r.Version, err)
	}
}

func TestReleasesFailsRatherThanLeaveGaps(t *testing.T) {
	h := newHub(t, []release{{Tag: "v2", Published: day(2), Assets: []asset{info, zip("a.zip", "2")}}, {Tag: "v1", Published: day(1), Assets: []asset{info, zip("a.zip", "1")}}}, map[string]string{"v2/release.json": foreverMeta, "v1/release.json": foreverMeta})
	base := http.DefaultTransport
	h.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/release.json" {
			return nil, errors.New("unplugged")
		}
		return base.RoundTrip(r)
	})}
	if _, err := h.Releases(ctx, Query{Game: game.Forever, Repo: "o/r"}); !errors.Is(err, ErrNetwork) {
		t.Errorf("got %v, want ErrNetwork", err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNotesAreCapped(t *testing.T) {
	h := newHub(t, []release{{Tag: "v", Notes: "x" + strings.Repeat("魔", maxNotes), Assets: []asset{zip("a.zip", "data")}}}, nil)
	r, err := h.Latest(ctx, Query{Game: game.Forever, Repo: "o/r", Asset: "a"})
	if err != nil || len(r.Notes) > maxNotes || len(r.Notes) < maxNotes-3 || !utf8.ValidString(r.Notes) {
		t.Errorf("got %d bytes, %v", len(r.Notes), err)
	}
}

func TestAssets(t *testing.T) {
	h := newHub(t, []release{
		{Tag: "v3", Published: day(3), Assets: []asset{{Name: "notes.txt"}}},
		{Tag: "v2", Published: day(2), Assets: []asset{zip("Classic.zip", "c"), {Name: "bare.zip"}, zip("Forever.ZIP", "f"), {Name: "src.tar.gz"}}},
	}, nil)
	got, err := h.Assets(ctx, "o/r")
	if err != nil || len(got) != 2 || got[0].Asset != "Classic.zip" || got[1].Asset != "Forever.ZIP" || got[1].Version != "v2" || got[1].Repo != "o/r" {
		t.Errorf("got %+v, %v", got, err)
	}
	h = newHub(t, []release{{Tag: "v", Assets: []asset{{Name: "bare.zip"}}}}, nil)
	if _, err := h.Assets(ctx, "o/r"); !errors.Is(err, ErrNoChecksum) {
		t.Errorf("no checksum: got %v", err)
	}
	if _, err := newHub(t, nil, nil).Assets(ctx, "o/r"); !errors.Is(err, ErrNoRelease) {
		t.Errorf("nothing: got %v", err)
	}
}

func TestTag(t *testing.T) {
	followed := false
	mux := http.NewServeMux()
	to := func(from, target string) {
		mux.HandleFunc(from, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target, http.StatusFound) })
	}
	to("/o/r/releases/latest", "/o/r/releases/tag/v1%2B2/x")
	to("/o/old/releases/latest", "/o/r/releases/latest")
	to("/o/none/releases/latest", "/o/none/releases")
	to("/o/loop/releases/latest", "/o/loop/releases/latest")
	to("/o/away/releases/latest", "https://elsewhere.invalid/o/away/releases/tag/v1")
	mux.HandleFunc("/o/busy/releases/latest", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
	mux.HandleFunc("/o/r/releases/tag/", func(http.ResponseWriter, *http.Request) { followed = true })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	g := GitHub{Web: srv.URL, API: "http://unused.invalid", pause: time.Millisecond}
	for repo, want := range map[string]error{"o/r": nil, "o/old": nil, "o/none": ErrNoRelease, "o/loop": ErrNoRelease, "o/missing": ErrNotFound, "o/busy": ErrRateLimited, "o": ErrNotRepo} {
		tag, err := g.Tag(ctx, repo)
		if !errors.Is(err, want) || want == nil && tag != "v1+2/x" {
			t.Errorf("%s: got %q, %v", repo, tag, err)
		}
	}
	if tag, err := g.Tag(ctx, "o/away"); err == nil {
		t.Errorf("another host: got %q", tag)
	}
	if followed {
		t.Error("followed the redirect")
	}
}

func TestRetries(t *testing.T) {
	for name, c := range map[string]struct {
		status   int
		header   string
		failures int
		requests int
		err      error
	}{
		"recovers":         {status: 502, failures: 2, requests: 3},
		"gives up":         {status: 503, failures: 9, requests: 3, err: ErrNetwork},
		"rate limit":       {status: 403, header: "X-RateLimit-Remaining", failures: 9, requests: 1, err: ErrRateLimited},
		"secondary limit":  {status: 429, failures: 9, requests: 1, err: ErrRateLimited},
		"missing for good": {status: 404, failures: 9, requests: 1, err: ErrNotFound},
	} {
		requests := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if requests++; requests <= c.failures {
				if c.header != "" {
					w.Header().Set(c.header, "0")
				}
				w.WriteHeader(c.status)
				return
			}
			fmt.Fprintf(w, `[{"tag_name":"v","assets":[{"name":"a.zip","digest":"sha256:%s"}]}]`, sum("x"))
		}))
		_, err := GitHub{API: srv.URL, pause: time.Millisecond}.Latest(ctx, Query{Game: game.Forever, Repo: "o/r", Asset: "a"})
		srv.Close()
		if !errors.Is(err, c.err) || requests != c.requests {
			t.Errorf("%s: got %v after %d requests", name, err, requests)
		}
	}
}

func TestCancelStopsRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := GitHub{API: srv.URL, pause: time.Hour}.Latest(short, Query{Game: game.Forever, Repo: "o/r"})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("got %v after %v", err, time.Since(start))
	}
}

func TestParseRepo(t *testing.T) {
	for _, in := range []string{
		"o/r.x", " o/r.x ", "o/r.x.git", "https://github.com/o/r.x", "http://github.com/o/r.x/", "github.com/o/r.x", "https://www.GitHub.com/o/r.x.git", "https://github.com/o/r.x?tab=readme-ov-file#install",
		"https://github.com/o/r.x/releases", "https://github.com/o/r.x/releases/latest", "https://github.com/o/r.x/releases/tag/v1.0", "https://github.com/o/r.x/releases/tag/a/b%2B1",
	} {
		if got, err := ParseRepo(in); got != "o/r.x" || err != nil {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	for _, in := range []string{
		"", "o", "o/", "/r", "o/r/x", "o/.git", "o/..", "../r", "-o/r", "o/r x", `o\r`, "o/r?x", "o/%2e%2e", "github.com/o", "https://github.com", "https://gitlab.com/o/r", "https://github.com.evil.example/o/r",
		"https://evil.example/github.com/o/r", "https://user@github.com/o/r", "https://github.com:444/o/r", "https://github.com@evil.example/o/r", "ftp://github.com/o/r", "https://api.github.com/o/r",
		"https://github.com/o/r/issues", "https://github.com/o/r/tree/main", "https://github.com/o/r/releases/tag", "https://github.com/o/r/releases/tag/../../../x/y", "https://github.com/o/r/releases/download/v1/a.zip",
		"https://github.com/o//r", "https://github.com/o/%2e%2e", "https://github.com/o/.git", "https://github.com/o%2Fr/x", "git@github.com:o/r.git", "file:///o/r", "javascript:o/r",
	} {
		if got, err := ParseRepo(in); !errors.Is(err, ErrNotRepo) || got != "" {
			t.Errorf("%q: got %q, %v, want ErrNotRepo", in, got, err)
		}
	}
}
