package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/packsmith/internal/game"
)

var archive = bytes.Repeat([]byte("0123456789abcdef"), 16<<10)

func release1(address string) Release {
	return Release{Repo: "o/r", Version: "v1", URL: address, Size: int64(len(archive)), SHA256: sum(string(archive))}
}

// serveArchive counts requests and records the Range each asked for.
func serveArchive(t *testing.T, h func(w http.ResponseWriter, r *http.Request, n int)) (string, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		n := len(ranges)
		mu.Unlock()
		h(w, r, n)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/a.zip", func() []string { mu.Lock(); defer mu.Unlock(); return ranges }
}

func whole(w http.ResponseWriter, r *http.Request) {
	http.ServeContent(w, r, "a.zip", time.Time{}, bytes.NewReader(archive))
}

// half sends the first half of the archive and drops the connection.
func half(w http.ResponseWriter) {
	w.Header().Set("Content-Length", fmt.Sprint(len(archive)))
	w.Write(archive[:len(archive)/2])
	http.NewResponseController(w).Flush()
	panic(http.ErrAbortHandler)
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

func wantArchive(t *testing.T, dir, path string, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, archive) {
		t.Fatalf("saved %d other bytes", len(b))
	}
	if got := names(t, dir); got != sum(string(archive))+".zip" {
		t.Errorf("the folder holds %q", got)
	}
}

var fast = GitHub{pause: time.Millisecond}

func ignore(int64) {}

func TestDownloadOnce(t *testing.T) {
	address, ranges := serveArchive(t, func(w http.ResponseWriter, r *http.Request, _ int) { whole(w, r) })
	dir := filepath.Join(t.TempDir(), "new")
	for range 2 {
		last := int64(0)
		path, err := fast.Download(ctx, release1(address), dir, func(n int64) { last = n })
		wantArchive(t, dir, path, err)
		if last != int64(len(archive)) {
			t.Errorf("progress ended at %d", last)
		}
	}
	if len(ranges()) != 1 {
		t.Errorf("made %d requests, want the second download to reuse the first", len(ranges()))
	}
	// A damaged copy in the cache is replaced.
	path := filepath.Join(dir, sum(string(archive))+".zip")
	if err := os.WriteFile(path, []byte("damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, err := fast.Download(ctx, release1(address), dir, ignore)
	wantArchive(t, dir, path, err)
}

func TestDownloadResumesAfterDrop(t *testing.T) {
	address, ranges := serveArchive(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			half(w)
		}
		whole(w, r)
	})
	dir := t.TempDir()
	path, err := fast.Download(ctx, release1(address), dir, ignore)
	wantArchive(t, dir, path, err)
	if got, want := ranges(), fmt.Sprintf("bytes=%d-", len(archive)/2); len(got) != 2 || got[0] != "" || got[1] != want {
		t.Errorf("asked for %q, want the rest from %s", got, want)
	}
}

func TestDownloadServersWithoutRanges(t *testing.T) {
	for name, second := range map[string]func(w http.ResponseWriter, r *http.Request){
		"ignores": func(w http.ResponseWriter, _ *http.Request) { w.Write(archive) },
		"refuses": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Write(archive)
		},
		"wrong part": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 7-%d/%d", len(archive)-1, len(archive)))
				w.WriteHeader(http.StatusPartialContent)
				w.Write(archive[7:])
				return
			}
			w.Write(archive)
		},
	} {
		t.Run(name, func(t *testing.T) {
			address, _ := serveArchive(t, func(w http.ResponseWriter, r *http.Request, n int) {
				if n == 1 {
					half(w)
				}
				second(w, r)
			})
			dir := t.TempDir()
			path, err := fast.Download(ctx, release1(address), dir, ignore)
			wantArchive(t, dir, path, err)
		})
	}
}

func TestDownloadContinuesAcrossCalls(t *testing.T) {
	var up atomic.Bool
	address, ranges := serveArchive(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			half(w)
		}
		if !up.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		whole(w, r)
	})
	dir := t.TempDir()
	if _, err := fast.Download(ctx, release1(address), dir, ignore); !errors.Is(err, ErrNetwork) {
		t.Fatalf("got %v, want ErrNetwork", err)
	}
	if got := names(t, dir); got != sum(string(archive))+".part" || len(ranges()) != 3 {
		t.Fatalf("the folder holds %q after %d requests", got, len(ranges()))
	}
	up.Store(true)
	first := int64(0)
	path, err := fast.Download(ctx, release1(address), dir, func(n int64) {
		if first == 0 {
			first = n
		}
	})
	wantArchive(t, dir, path, err)
	if first <= int64(len(archive)/2) {
		t.Errorf("progress started at %d", first)
	}
}

func TestDownloadRecoversFromDamagedPart(t *testing.T) {
	for name, part := range map[string][]byte{"shorter": []byte("garbage"), "complete": bytes.Repeat([]byte("x"), len(archive)), "longer": bytes.Repeat([]byte("x"), len(archive)+9), "good": archive} {
		t.Run(name, func(t *testing.T) {
			address, _ := serveArchive(t, func(w http.ResponseWriter, r *http.Request, _ int) { whole(w, r) })
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, sum(string(archive))+".part"), part, 0o644); err != nil {
				t.Fatal(err)
			}
			path, err := fast.Download(ctx, release1(address), dir, ignore)
			wantArchive(t, dir, path, err)
		})
	}
}

func TestDownloadRejectsOtherContent(t *testing.T) {
	changed := bytes.Clone(archive)
	changed[100] = '!'
	for name, content := range map[string][]byte{"changed": changed, "longer": append(bytes.Clone(archive), "more"...), "shorter": archive[:100], "empty": nil} {
		address, ranges := serveArchive(t, func(w http.ResponseWriter, _ *http.Request, _ int) { w.Write(content) })
		dir := t.TempDir()
		if _, err := fast.Download(ctx, release1(address), dir, ignore); !errors.Is(err, ErrChecksum) {
			t.Errorf("%s: got %v, want ErrChecksum", name, err)
		}
		if left := names(t, dir); left != "" || len(ranges()) != 1 {
			t.Errorf("%s: left %q after %d requests", name, left, len(ranges()))
		}
	}
	for _, bad := range []string{"", "abc", strings.Repeat("z", 64)} {
		if _, err := fast.Download(ctx, Release{SHA256: bad}, t.TempDir(), ignore); !errors.Is(err, ErrNoChecksum) {
			t.Errorf("checksum %q: got %v, want ErrNoChecksum", bad, err)
		}
	}
}

func TestPrefixAppliesOnlyToArchives(t *testing.T) {
	h := newHub(t, []release{{Tag: "v1", Assets: []asset{info, zip("a.zip", "data")}}}, map[string]string{"v1/release.json": foreverMeta, "v1/a.zip": "data"})
	answer := "data"
	var paths []string
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.RequestURI)
		fmt.Fprint(w, answer)
	}))
	defer mirror.Close()
	for _, c := range []struct{ prefix, before string }{{"", "/"}, {"/", "/"}, {"/get/", "/get/"}, {"/?url=", "/?url="}} {
		paths, h.Prefix = nil, mirror.URL+c.prefix
		r, err := h.Latest(ctx, Query{Game: game.Forever, Repo: "o/r"})
		if err != nil || len(paths) != 0 {
			t.Fatalf("got %v, and the mirror was asked for %q", err, paths)
		}
		if _, err := h.Download(ctx, r, t.TempDir(), ignore); err != nil || len(paths) != 1 || paths[0] != c.before+r.URL {
			t.Errorf("%q: got %v, asked for %q", c.prefix, err, paths)
		}
	}
	if h.count("/v1/a.zip") != 0 {
		t.Error("downloaded from GitHub despite the mirror")
	}
	answer = "evil"
	r, err := h.Latest(ctx, Query{Game: game.Forever, Repo: "o/r"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Download(ctx, r, t.TempDir(), ignore); !errors.Is(err, ErrChecksum) {
		t.Errorf("a changed file from the mirror: got %v, want ErrChecksum", err)
	}
}

func TestBadPrefix(t *testing.T) {
	for _, prefix := range []string{"", "https://mirror.example", "https://mirror.example/", " https://mirror.example/get/ ", "http://127.0.0.1:8080/?url="} {
		if err := ValidatePrefix(prefix); err != nil {
			t.Errorf("%q: %v", prefix, err)
		}
	}
	for _, prefix := range []string{"mirror.example", "mirror.example/get/", "ftp://mirror.example/", "https://", "https:///get/", "https://user:secret@mirror.example/", "https://mirror.example/#", "https://mirror.example/#/", "file:///tmp/", "%zz", "https://mirror example/"} {
		err := ValidatePrefix(prefix)
		if !errors.Is(err, ErrPrefix) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: got %v, want ErrPrefix", prefix, err)
		}
		g := fast
		g.Prefix = prefix
		if _, err := g.Download(ctx, release1("https://github.com/o/r/releases/download/v1/a.zip"), t.TempDir(), ignore); !errors.Is(err, ErrPrefix) || errors.Is(err, ErrNetwork) {
			t.Errorf("%q: the download failed with %v, want ErrPrefix", prefix, err)
		}
	}
	// Space around a pasted address does no harm.
	address, _ := serveArchive(t, func(w http.ResponseWriter, r *http.Request, _ int) { whole(w, r) })
	g := fast
	g.Prefix = " " + strings.TrimSuffix(address, "a.zip") + "\n"
	dir := t.TempDir()
	path, err := g.Download(ctx, release1("https://github.com/o/r/a.zip"), dir, ignore)
	wantArchive(t, dir, path, err)
}

func TestDownloadNoticesFileReplacedHalfway(t *testing.T) {
	other := bytes.Repeat([]byte("fedcba9876543210"), 16<<10)
	address, ranges := serveArchive(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			half(w)
		}
		http.ServeContent(w, r, "a.zip", time.Time{}, bytes.NewReader(other))
	})
	dir := t.TempDir()
	if _, err := fast.Download(ctx, release1(address), dir, ignore); !errors.Is(err, ErrChecksum) {
		t.Errorf("got %v, want ErrChecksum", err)
	}
	// The rest, then all of it once more, and nothing is kept to continue from.
	if left := names(t, dir); left != "" || len(ranges()) != 3 {
		t.Errorf("left %q after %d requests", left, len(ranges()))
	}
}

func TestDownloadCancelKeepsPart(t *testing.T) {
	stop := make(chan struct{})
	address, ranges := serveArchive(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("Content-Length", fmt.Sprint(len(archive)))
		w.Write(archive[:1000])
		http.NewResponseController(w).Flush()
		<-stop
	})
	defer close(stop)
	dir := t.TempDir()
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, err := fast.Download(canceled, release1(address), dir, func(int64) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want Canceled", err)
	}
	if len(ranges()) != 1 || names(t, dir) != sum(string(archive))+".part" {
		t.Errorf("made %d requests and left %q", len(ranges()), names(t, dir))
	}
}

func TestSameFileIsDownloadedOnceAtATime(t *testing.T) {
	address, ranges := serveArchive(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		time.Sleep(20 * time.Millisecond)
		whole(w, r)
	})
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := fast.Download(ctx, release1(address), dir, ignore); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(ranges()) != 1 {
		t.Errorf("made %d requests", len(ranges()))
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	if err := Prune(filepath.Join(dir, "missing"), nil, 0); err != nil {
		t.Errorf("a missing folder: %v", err)
	}
	put := func(name string, age int) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, make([]byte, 10), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-time.Duration(age) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }
	kept, oldest, active, newer, newest := put(sum("kept")+".zip", 9), put(sum("oldest")+".part", 8), put(sum("active")+".part", 7), put(sum("newer")+".zip", 2), put(sum("newest")+".zip", 1)
	others := []string{put("notes.txt", 99), put("short.zip", 99), put(sum("x")+".zip.bak", 99)}
	l := lock(filepath.Join(dir, sum("active")+".zip"))
	l <- struct{}{}
	keep := []string{strings.ToUpper(sum("kept"))}
	if err := Prune(dir, keep, 50); err != nil || !exists(oldest) {
		t.Errorf("removed a file although all fit: %v", err)
	}
	if err := Prune(dir, keep, 35); err != nil {
		t.Fatal(err)
	}
	if exists(oldest) || exists(newer) || !exists(kept) || !exists(active) || !exists(newest) {
		t.Errorf("left %q", names(t, dir))
	}
	<-l
	if err := Prune(dir, keep, 0); err != nil {
		t.Fatal(err)
	}
	if exists(active) || exists(newest) || !exists(kept) {
		t.Errorf("left %q", names(t, dir))
	}
	for _, path := range others {
		if !exists(path) {
			t.Errorf("removed %s", filepath.Base(path))
		}
	}
}
