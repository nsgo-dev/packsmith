package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverBattleNet(t *testing.T) {
	empty := t.TempDir()
	if _, ok := discoverBattleNetIn([]string{empty}); ok {
		t.Fatal("found Battle.net in an empty folder")
	}

	root := t.TempDir()
	want := battleNetPaths(root)[0]
	if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := discoverBattleNetIn([]string{empty, root})
	if !ok {
		t.Fatal("did not find Battle.net")
	}
	if got.Path != want {
		t.Fatalf("got %q, want %q", got.Path, want)
	}
}
