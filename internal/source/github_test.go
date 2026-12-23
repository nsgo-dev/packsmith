package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func serve(t *testing.T, releases func(base string) string, meta, file string) (GitHub, *int) {
	t.Helper()
	downloads := 0
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/repos/o/r/releases", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, releases(srv.URL)) })
	mux.HandleFunc("/release.json", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, meta) })
	mux.HandleFunc("/a.zip", func(w http.ResponseWriter, _ *http.Request) { downloads++; fmt.Fprint(w, file) })
	return GitHub{API: srv.URL}, &downloads
}

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func listing(digest string) func(string) string {
	return func(base string) string {
		return fmt.Sprintf(`[{"tag_name":"v3-beta","prerelease":true},{"tag_name":"v2","assets":[{"name":"release.json","browser_download_url":"%[1]s/release.json"},{"name":"a.zip","size":4,"digest":"%[2]s","browser_download_url":"%[1]s/a.zip"}]}]`, base, digest)
	}
}

const foreverMeta = `{"releases":[{"filename":"nolib.zip","nolib":true,"metadata":[{"flavor":"forever"}]},{"filename":"a.zip","metadata":[{"flavor":"mainline"},{"flavor":"forever"}]}]}`

func TestLatestAndDownload(t *testing.T) {
	g, downloads := serve(t, listing("sha256:"+sum("data")), foreverMeta, "data")
	r, err := g.Latest(context.Background(), "o/r")
	if err != nil || r.Version != "v2" {
		t.Fatalf("got %+v, %v", r, err)
	}
	dir, last := t.TempDir(), int64(0)
	for range 2 {
		path, err := g.Download(context.Background(), r, dir, func(n int64) { last = n })
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(path); string(b) != "data" || last != 4 {
			t.Fatalf("saved %q after %d bytes", b, last)
		}
	}
	if *downloads != 1 {
		t.Fatalf("downloaded %d times, want the second to reuse the first", *downloads)
	}
}

func TestDownloadRejectsOtherContent(t *testing.T) {
	for _, body := range []string{"evil", "data and more", "da"} {
		g, _ := serve(t, listing("sha256:"+sum("data")), foreverMeta, body)
		r, err := g.Latest(context.Background(), "o/r")
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if _, err := g.Download(context.Background(), r, dir, func(int64) {}); !errors.Is(err, ErrChecksum) {
			t.Errorf("%q: got %v, want ErrChecksum", body, err)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%q: left %d files behind", body, len(left))
		}
	}
}

func TestLatestRejects(t *testing.T) {
	g, _ := serve(t, listing("sha256:"+sum("data")), `{"releases":[{"filename":"a.zip","metadata":[{"flavor":"mainline"}]}]}`, "")
	if _, err := g.Latest(context.Background(), "o/r"); !errors.Is(err, ErrNoRelease) {
		t.Errorf("retail only: got %v, want ErrNoRelease", err)
	}
	g, _ = serve(t, listing(""), foreverMeta, "")
	if _, err := g.Latest(context.Background(), "o/r"); err == nil {
		t.Error("accepted a file without a checksum")
	}
}
