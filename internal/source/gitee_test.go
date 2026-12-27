package source

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/packsmith/internal/game"
)

func md5sum(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }

// pack is a small Gitee with one repository, o/pack. A file is any path below releases/download.
type pack struct {
	Any
	mu    sync.Mutex
	files map[string]string
	reads map[string]int
}

func newGitee(t *testing.T) *pack {
	p := &pack{files: map[string]string{}, reads: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		name := strings.TrimPrefix(r.URL.Path, "/o/pack/releases/download/")
		body, ok := p.files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		p.reads[name]++
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	// The mirror must not be used, so one that does not exist is no problem.
	p.Any = Any{GitHub: GitHub{HTTP: srv.Client(), Prefix: "http://127.0.0.1:1/", pause: 1}, Gitee: srv.URL}
	return p
}

func (p *pack) file(version, name, body string) map[string]any {
	p.files[version+"/"+name] = body
	return map[string]any{"name": name, "url": p.Gitee + "/o/pack/releases/download/" + version + "/" + name, "size": len(body), "md5": md5sum(body)}
}

// publish makes a release of the parts the newest and returns its manifest, which change may alter.
func (p *pack) publish(t *testing.T, version string, change func(m map[string]any), parts ...string) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	whole := strings.Join(parts, "")
	full := map[string]any{"name": "full.zip", "size": len(whole), "md5": md5sum(whole)}
	if len(parts) == 1 {
		full = p.file(version, "full.zip", whole)
	} else {
		var list []any
		for i, body := range parts {
			list = append(list, p.file(version, "full.zip.00"+string(rune('1'+i)), body))
		}
		full["parts"] = list
	}
	m := map[string]any{"version": version, "managed_root": "Interface/AddOns", "update_time": 1798020660, "full": full,
		"files": p.file(version, "files.json", `{"files":{"Interface/AddOns/B/B.toc":{},"Interface/AddOns/A (x)/A.toc":{},"Interface/AddOns/B/b.lua":{}}}`)}
	if change != nil {
		change(m)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p.files["latest/manifest.json"] = string(data)
}

func TestGitee(t *testing.T) {
	q := Query{Game: game.Forever, Repo: "o/pack", Gitee: "o/pack"}
	for name, parts := range map[string][]string{"whole": {"archive"}, "split": {"arc", "hi", "ve"}} {
		t.Run(name, func(t *testing.T) {
			p, dir := newGitee(t), t.TempDir()
			p.publish(t, "1.0", nil, parts...)
			if tag, err := p.Tag(ctx, q); tag != "1.0" || err != nil {
				t.Fatalf("tag %q, %v", tag, err)
			}
			r, err := p.Latest(ctx, q)
			if err != nil || r.Version != "1.0" || r.Size != 7 || r.SHA256 != "" || r.URL == "" || r.Published.Year() != 2026 || !slices.Equal(r.Folders, []string{"A (x)", "B"}) {
				t.Fatalf("latest %+v, %v", r, err)
			}
			if list, err := p.Releases(ctx, q); err != nil || len(list) != 1 {
				t.Fatalf("releases %v, %v", list, err)
			}
			last := int64(0)
			path, err := p.Download(ctx, r, dir, func(n int64) {
				if n < last {
					t.Errorf("progress went from %d to %d", last, n)
				}
				last = n
			})
			data, _ := os.ReadFile(path)
			if err != nil || string(data) != "archive" || last != 7 || filepath.Base(path) != sum("archive")+".zip" {
				t.Fatalf("download %q at %s, progress %d, %v", data, path, last, err)
			}
			if left, _ := os.ReadDir(dir); len(left) != 1 {
				t.Errorf("left %v", left)
			}

			// The next release takes the files of this one away.
			p.files = map[string]string{}
			if again, err := p.Download(ctx, r, dir, func(int64) {}); err != nil || again != path {
				t.Errorf("a kept file needs no server: %q, %v", again, err)
			}
			if _, err := p.Download(ctx, r, t.TempDir(), func(int64) {}); !errors.Is(err, ErrReplaced) {
				t.Errorf("a file that is gone gives %v", err)
			}
		})
	}
}

// TestGiteeDamaged refuses a file with another MD5 and keeps nothing of it, and continues with the parts that are whole.
func TestGiteeDamaged(t *testing.T) {
	p, dir := newGitee(t), t.TempDir()
	p.publish(t, "1.0", nil, "arc", "hive")
	r, err := p.Latest(ctx, Query{Repo: "o/pack", Gitee: "o/pack"})
	if err != nil {
		t.Fatal(err)
	}
	p.files["1.0/full.zip.002"] = "HIVE"
	if _, err := p.Download(ctx, r, dir, func(int64) {}); !errors.Is(err, ErrChecksum) {
		t.Fatalf("got %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Fatalf("left %v", left)
	}
	p.files["1.0/full.zip.002"] = "hive"
	if _, err := p.Download(ctx, r, dir, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	if n := p.reads["1.0/full.zip.001"]; n != 1 {
		t.Errorf("the first part was read %d times", n)
	}
}

func TestGiteeRefuses(t *testing.T) {
	for name, change := range map[string]func(m map[string]any){
		"another host":   func(m map[string]any) { m["full"].(map[string]any)["url"] = "https://elsewhere.example/full.zip" },
		"another folder": func(m map[string]any) { m["managed_root"] = "WTF" },
		"no version":     func(m map[string]any) { m["version"] = "" },
		"no checksum":    func(m map[string]any) { m["full"].(map[string]any)["md5"] = "" },
		"no size":        func(m map[string]any) { m["full"].(map[string]any)["size"] = 0 },
		"wrong list":     func(m map[string]any) { m["files"].(map[string]any)["md5"] = md5sum("x") },
	} {
		p := newGitee(t)
		p.publish(t, "1.0", change, "archive")
		if r, err := p.Latest(ctx, Query{Repo: "o/pack", Gitee: "o/pack"}); err == nil {
			t.Errorf("%s: got %+v", name, r)
		}
	}
	p := newGitee(t)
	if _, err := p.Latest(ctx, Query{Repo: "o/pack", Gitee: "o/pack"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no release gives %v", err)
	}
	if _, err := p.Latest(ctx, Query{Repo: "../x", Gitee: "../x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a path gives %v", err)
	}
}

// TestGiteePruned downloads in parts while another download makes room.
func TestGiteePruned(t *testing.T) {
	p, dir := newGitee(t), t.TempDir()
	p.publish(t, "1.0", nil, "arc", "hi", "ve")
	r, err := p.Latest(ctx, Query{Game: game.Forever, Repo: "o/pack", Gitee: "o/pack"})
	if err != nil {
		t.Fatal(err)
	}
	path, err := p.Download(ctx, r, dir, func(int64) {
		if err := Prune(dir, nil, 0); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	kept, ok := Kept(dir, sum("archive"))
	if again, err := p.Download(ctx, kept, dir, func(int64) {}); !ok || err != nil || again != path {
		t.Fatalf("kept %v, %q, %v", ok, again, err)
	}
	if err := os.WriteFile(path, []byte("damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := Kept(dir, sum("archive")); ok {
		t.Fatal("a damaged archive was kept")
	}
}
