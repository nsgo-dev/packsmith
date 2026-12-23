package setup

import (
	"context"
	"errors"
	"testing"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/source"
)

type failing struct{ bad string }

func (f failing) Latest(ctx context.Context, repo string) (source.Release, error) {
	if repo == f.bad {
		return source.Release{}, source.ErrNoRelease
	}
	<-ctx.Done() // Waits for the failure to stop it.
	return source.Release{}, ctx.Err()
}

func (failing) Download(context.Context, source.Release, string, func(int64)) (string, error) {
	return "", errors.ErrUnsupported
}

func TestFirstFailureStopsTheRest(t *testing.T) {
	addons := []catalog.Addon{{ID: "a", Name: "A", GitHub: "o/a"}, {ID: "b", Name: "B", GitHub: "o/b"}}
	if _, err := Latest(context.Background(), failing{bad: "o/b"}, addons); !errors.Is(err, source.ErrNoRelease) {
		t.Fatalf("got %v, want ErrNoRelease", err)
	}
}
