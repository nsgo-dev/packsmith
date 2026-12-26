package source

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/nsgo-dev/packsmith/internal/game"
)

func TestTukui(t *testing.T) {
	version, body, patch, files := "16.04", "archive", "1.60.1", 0
	host := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/addon/elvui":
			fmt.Fprintf(w, `{"slug":"elvui","version":%q,"patch":["12.1.5",%q],"last_update":"2026-12-02","url":"%s/v1/download/elvui/x"}`, version, patch, host)
		case "/v1/download/elvui/x":
			files++
			fmt.Fprint(w, body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host = srv.URL
	// The mirror must not be used, so one that does not exist is no problem.
	s := Any{GitHub: GitHub{HTTP: srv.Client(), Prefix: "http://127.0.0.1:1/"}, Tukui: srv.URL + "/v1"}
	q := Query{Game: game.Forever, Repo: "tukui-org/ElvUI", Tukui: "elvui"}
	ctx, dir, ignore := t.Context(), t.TempDir(), func(int64) {}

	if tag, err := s.Tag(ctx, q); tag != "16.04" || err != nil || files != 0 {
		t.Fatalf("tag %q, %v, %d files read", tag, err, files)
	}
	r, err := s.Latest(ctx, q)
	if err != nil || r.Repo != q.Repo || r.Version != "16.04" || r.Size != 7 || r.Published.Day() != 2 {
		t.Fatalf("latest %+v, %v", r, err)
	}
	path, err := s.Download(ctx, r, dir, ignore)
	if data, _ := os.ReadFile(path); err != nil || string(data) != "archive" {
		t.Fatalf("download %q, %v", data, err)
	}

	version = "16.05"
	if _, err := s.Download(ctx, r, dir, ignore); err != nil {
		t.Errorf("a kept file needs no server: %v", err)
	}
	if _, err := s.Download(ctx, r, t.TempDir(), ignore); !errors.Is(err, ErrReplaced) {
		t.Errorf("a newer version gives %v", err)
	}
	version, body = "16.04", "changed"
	if _, err := s.Download(ctx, r, t.TempDir(), ignore); !errors.Is(err, ErrReplaced) {
		t.Errorf("another file of the same version gives %v", err)
	}
	patch = "1.15.9"
	if _, err := s.Latest(ctx, q); !errors.Is(err, ErrNoRelease) {
		t.Errorf("no Forever version gives %v", err)
	}
	for _, v := range []game.Version{game.Era, game.Retail, game.Classic} {
		q.Game = v
		if _, err := s.Latest(ctx, q); (err == nil) != (v != game.Classic) {
			t.Errorf("%s: got %v", v.ID, err)
		}
	}
	q.Game = game.Era
	host = "https://elsewhere.example"
	if _, err := s.Latest(ctx, q); err == nil {
		t.Error("a file on another host is accepted")
	}
}
