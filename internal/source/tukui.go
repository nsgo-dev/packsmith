package source

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ErrReplaced means the server holds only a newer file than the one asked for. Latest tells which.
var ErrReplaced = errors.New("the release was replaced by a newer one")

const (
	tukuiAPI = "https://api.tukui.org/v1"
	// Nothing on tukui.org comes near this size.
	maxTukui = 200 << 20
)

var tukuiSlug = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// Any reads releases from wherever a Query says: tukui.org if Tukui is set, gitee.com if Gitee is, GitHub otherwise.
type Any struct {
	GitHub
	Tukui string // Instead of https://api.tukui.org/v1.
	Gitee string // Instead of https://gitee.com.
}

type tukuiAddon struct {
	Slug       string   `json:"slug"`
	URL        string   `json:"url"` // Works for a short while only.
	Version    string   `json:"version"`
	Patch      []string `json:"patch"`
	LastUpdate string   `json:"last_update"`
	Web        string   `json:"web_url"`
}

func (s Any) page(slug string) string {
	return cmp.Or(s.Tukui, tukuiAPI) + "/addon/" + slug
}

func (s Any) tukui(ctx context.Context, slug string) (tukuiAddon, error) {
	var a tukuiAddon
	if !tukuiSlug.MatchString(slug) {
		return a, fmt.Errorf("tukui.org %q: %w", slug, ErrNotFound)
	}
	if err := s.getJSON(ctx, s.page(slug), &a); err != nil {
		return a, fmt.Errorf("read %s from tukui.org: %w", slug, err)
	}
	base, err := url.Parse(s.page(slug))
	if err != nil {
		return a, err
	}
	file, err := url.Parse(a.URL)
	if err != nil || a.Version == "" || file.Scheme != base.Scheme || file.Host != base.Host {
		return a, fmt.Errorf("read %s from tukui.org: unexpected answer", slug)
	}
	return a, nil
}

// Tag returns what changes with every release of q, without spending any of GitHub's hourly limit.
func (s Any) Tag(ctx context.Context, q Query) (string, error) {
	if q.Gitee != "" {
		m, err := s.manifest(ctx, q.Gitee)
		return m.Version, err
	}
	if q.Tukui == "" {
		return s.GitHub.Tag(ctx, q.Repo)
	}
	a, err := s.tukui(ctx, q.Tukui)
	return a.Version, err
}

// Latest returns the newest release of q for its game. The server of tukui.org lists no checksum, so the file is read once to compute it: that tells later downloads apart from this one, but not whether the server itself was right.
func (s Any) Latest(ctx context.Context, q Query) (Release, error) {
	if q.Gitee != "" {
		return s.giteeLatest(ctx, q)
	}
	if q.Tukui == "" {
		return s.GitHub.Latest(ctx, q)
	}
	a, err := s.tukui(ctx, q.Tukui)
	if err != nil {
		return Release{}, err
	}
	if !slices.ContainsFunc(a.Patch, q.Game.LoadsPatch) {
		return Release{}, fmt.Errorf("%s: %w", q.Tukui, ErrNoRelease)
	}
	r := Release{Repo: q.Repo, Version: a.Version, Asset: q.Tukui + "-" + a.Version + ".zip", URL: s.page(q.Tukui), Page: a.Web}
	r.Published, _ = time.Parse(time.DateOnly, a.LastUpdate)
	err = s.retry(ctx, func() error {
		res, err := send(ctx, s.client(), http.MethodGet, a.URL, nil)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		h := sha256.New()
		if r.Size, err = io.Copy(h, io.LimitReader(res.Body, maxTukui)); err != nil {
			return fmt.Errorf("%w: %w", ErrNetwork, err)
		}
		r.SHA256 = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	if err != nil {
		return Release{}, fmt.Errorf("read %s from tukui.org: %w", q.Tukui, err)
	}
	return r, nil
}

// Releases returns the releases of q for its game, newest first. tukui.org keeps only one, and on gitee.com only the newest has a manifest.
func (s Any) Releases(ctx context.Context, q Query) ([]Release, error) {
	if q.Tukui == "" && q.Gitee == "" {
		return s.GitHub.Releases(ctx, q)
	}
	r, err := s.Latest(ctx, q)
	if err != nil {
		return nil, err
	}
	return []Release{r}, nil
}

// Download is like GitHub.Download. It returns ErrReplaced if tukui.org or gitee.com no longer has the file of r.
func (s Any) Download(ctx context.Context, r Release, dir string, progress func(int64)) (string, error) {
	if r.MD5 != "" {
		return s.giteeDownload(ctx, r, dir, progress)
	}
	slug, ok := strings.CutPrefix(r.URL, s.page(""))
	if !ok {
		return s.GitHub.Download(ctx, r, dir, progress)
	}
	if have, err := hashFile(filepath.Join(dir, r.SHA256+".zip")); err != nil || have != r.SHA256 {
		a, err := s.tukui(ctx, slug)
		if err != nil {
			return "", err
		}
		if a.Version != r.Version {
			return "", fmt.Errorf("%s %s: %w", slug, r.Version, ErrReplaced)
		}
		r.URL = a.URL
	}
	g := s.GitHub
	// A mirror of GitHub does not serve other sites.
	g.Prefix = ""
	path, err := g.Download(ctx, r, dir, progress)
	if errors.Is(err, ErrChecksum) {
		err = fmt.Errorf("%w: %w", ErrReplaced, err)
	}
	return path, err
}
