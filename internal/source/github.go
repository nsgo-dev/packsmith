// Package source finds and downloads addon releases from their authors' GitHub repositories.
package source

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/packsmith/internal/game"
)

const (
	// recent is how many releases are looked at. Some authors publish one per game version, so the one asked for may not be near the top.
	recent = 30
	// tries is how often a request is made before a network failure is reported.
	tries       = 3
	maxMetadata = 8 << 20
	maxNotes    = 64 << 10
)

var (
	// ErrNoRelease means no recent stable release has a file for the version of the game asked for.
	ErrNoRelease = errors.New("no release supports this version of the game")
	// ErrNoChecksum means GitHub lists no SHA-256 for the file, so a download could not be verified.
	ErrNoChecksum = errors.New("the release has no checksum")
	// ErrRateLimited means GitHub refused the request until its hourly limit resets.
	ErrRateLimited = errors.New("GitHub rate limit reached")
	// ErrNotFound means the repository or file does not exist, or is private.
	ErrNotFound = errors.New("not found on GitHub")
	// ErrNetwork means a server could not be reached, broke off or failed, also after repeated tries.
	ErrNetwork = errors.New("the connection failed")
	// ErrChecksum means a download is not the file GitHub lists.
	ErrChecksum = errors.New("download does not match its checksum")
	// ErrPrefix means the address put before downloads is not a web address.
	ErrPrefix = errors.New("not a download address prefix")
	// ErrNotRepo means the input names no GitHub repository.
	ErrNotRepo = errors.New("not a GitHub repository")

	// errRange means a server cannot continue a download where it stopped.
	errRange = errors.New("range not available")
)

// Query names an addon to look for.
type Query struct {
	Game  game.Version // The version of the game to find a file for.
	Repo  string       // owner/repo
	Asset string       // A regular expression for the file name, used only for a release without a release.json. The first match counts.
	Tukui string       // The addon's name on tukui.org, for one whose files are there instead of on GitHub. Only Any reads it.
	Gitee string       // The owner/repo on gitee.com, for one that is published there. Only Any reads it.
}

// Release is one downloadable addon archive.
type Release struct {
	Repo      string // As asked for, also if the repository has moved since.
	Version   string
	Asset     string // The file name.
	URL       string
	Size      int64
	SHA256    string // Empty where only an MD5 is listed. The name of the downloaded file then says it.
	MD5       string `json:",omitempty"`
	Parts     []Part `json:",omitempty"` // The pieces to download, for an archive published in several.
	Published time.Time
	Page      string   // Where the author describes the release.
	Notes     string   // The author's description, in Markdown.
	Folders   []string `json:",omitempty"` // The addon folders in it, where the publisher lists them.
}

// GitHub reads releases. The zero value talks to github.com with http.DefaultClient, which never gives up on a silent server.
type GitHub struct {
	HTTP   *http.Client
	API    string // Instead of https://api.github.com.
	Web    string // Instead of https://github.com.
	Prefix string // Put before the address of an archive to download it through a mirror. It never applies to what the checksum comes from. ValidatePrefix tells whether it can be used.

	pause time.Duration // Before the second try, one second if zero.
}

type asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
	URL    string `json:"browser_download_url"`
}

type release struct {
	Tag        string    `json:"tag_name"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Published  time.Time `json:"published_at"`
	Page       string    `json:"html_url"`
	Notes      string    `json:"body"`
	Assets     []asset   `json:"assets"`
}

// metadata is the release.json the community packagers publish beside the archives.
type metadata struct {
	Releases []struct {
		Filename string `json:"filename"`
		NoLib    bool   `json:"nolib"`
		Metadata []struct {
			Flavor    string `json:"flavor"`
			Interface int    `json:"interface"` // Zero from packagers that leave it out.
		} `json:"metadata"`
	} `json:"releases"`
}

func (g GitHub) client() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return http.DefaultClient
}

// retry repeats try after a failure of the network or the server, with a growing pause.
func (g GitHub) retry(ctx context.Context, try func() error) error {
	pause := cmp.Or(g.pause, time.Second)
	for n := 1; ; n++ {
		err := try()
		if err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if n == tries || !errors.Is(err, ErrNetwork) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause * time.Duration(n)):
		}
	}
}

// send makes one request and sorts the failures by what can be done about them. Redirects that client does not follow are answers too.
func send(ctx context.Context, client *http.Client, method, address string, header http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, err
	}
	if header != nil {
		req.Header = header
	}
	req.Header.Set("User-Agent", "packsmith")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNetwork, err)
	}
	if res.StatusCode < 400 {
		return res, nil
	}
	res.Body.Close()
	kind := errors.New("refused")
	switch s := res.StatusCode; {
	case s == http.StatusTooManyRequests, s == http.StatusForbidden && (res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != ""):
		kind = ErrRateLimited
	case s == http.StatusNotFound:
		kind = ErrNotFound
	case s == http.StatusRequestedRangeNotSatisfiable:
		kind = errRange
	case s >= 500:
		kind = ErrNetwork
	}
	return nil, fmt.Errorf("%w: %s %s: %s", kind, method, address, res.Status)
}

func (g GitHub) getJSON(ctx context.Context, address string, v any) error {
	data, err := g.get(ctx, address)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// get reads a small file.
func (g GitHub) get(ctx context.Context, address string) (data []byte, err error) {
	err = g.retry(ctx, func() error {
		res, err := send(ctx, g.client(), http.MethodGet, address, nil)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if data, err = io.ReadAll(io.LimitReader(res.Body, maxMetadata)); err != nil {
			return fmt.Errorf("%w: %w", ErrNetwork, err)
		}
		return nil
	})
	return data, err
}

// stable returns the newest stable releases of repo, newest first.
func (g GitHub) stable(ctx context.Context, repo string) ([]release, error) {
	if !validRepo(repo) {
		return nil, fmt.Errorf("%q: %w", repo, ErrNotRepo)
	}
	var all []release
	if err := g.getJSON(ctx, fmt.Sprintf("%s/repos/%s/releases?per_page=%d", cmp.Or(g.API, "https://api.github.com"), repo, recent), &all); err != nil {
		return nil, fmt.Errorf("read the releases of %s: %w", repo, err)
	}
	all = slices.DeleteFunc(all, func(r release) bool { return r.Draft || r.Prerelease })
	slices.SortStableFunc(all, func(a, b release) int { return b.Published.Compare(a.Published) })
	return all, nil
}

// Latest returns the newest stable release for the game of q.
func (g GitHub) Latest(ctx context.Context, q Query) (Release, error) {
	pattern, err := compile(q)
	if err != nil {
		return Release{}, err
	}
	all, err := g.stable(ctx, q.Repo)
	if err != nil {
		return Release{}, err
	}
	// The newest one nearly always fits, so the others are read only if it does not.
	first := min(len(all), 1)
	for _, part := range [][]release{all[:first], all[first:]} {
		for _, f := range g.resolve(ctx, q, pattern, part) {
			if !errors.Is(f.err, ErrNoRelease) {
				return f.release, f.err
			}
		}
	}
	return Release{}, fmt.Errorf("%s: %w", q.Repo, ErrNoRelease)
}

// Releases returns the stable releases for the game of q among the newest 30, newest first. It leaves out those that cannot be installed, as files from before GitHub listed checksums.
func (g GitHub) Releases(ctx context.Context, q Query) ([]Release, error) {
	pattern, err := compile(q)
	if err != nil {
		return nil, err
	}
	all, err := g.stable(ctx, q.Repo)
	if err != nil {
		return nil, err
	}
	var out []Release
	reason := fmt.Errorf("%s: %w", q.Repo, ErrNoRelease)
	for _, f := range g.resolve(ctx, q, pattern, all) {
		switch {
		case f.err == nil:
			out = append(out, f.release)
		case ctx.Err() != nil, errors.Is(f.err, ErrNetwork), errors.Is(f.err, ErrRateLimited):
			// A list with gaps would look complete.
			return nil, f.err
		case errors.Is(reason, ErrNoRelease):
			reason = f.err
		}
	}
	if len(out) == 0 {
		return nil, reason
	}
	return out, nil
}

// Assets returns every archive of the newest stable release that has any, so that the player can pick one where neither a release.json nor a pattern does. Which versions of the game an archive supports is not known.
func (g GitHub) Assets(ctx context.Context, repo string) ([]Release, error) {
	all, err := g.stable(ctx, repo)
	if err != nil {
		return nil, err
	}
	for _, r := range all {
		var out []Release
		var missing error
		for _, a := range r.Assets {
			if !strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
				continue
			}
			if found, err := r.with(repo, a); err != nil {
				missing = err
			} else {
				out = append(out, found)
			}
		}
		if len(out) > 0 || missing != nil {
			if len(out) > 0 {
				missing = nil
			}
			return out, missing
		}
	}
	return nil, fmt.Errorf("%s: %w", repo, ErrNoRelease)
}

func compile(q Query) (*regexp.Regexp, error) {
	if q.Asset == "" {
		return nil, nil
	}
	p, err := regexp.Compile(q.Asset)
	if err != nil {
		return nil, fmt.Errorf("%s: file name pattern: %w", q.Repo, err)
	}
	return p, nil
}

type found struct {
	release Release
	err     error
}

// resolve finds the archive of each release, a few at a time, and keeps their order.
func (g GitHub) resolve(ctx context.Context, q Query, pattern *regexp.Regexp, releases []release) []found {
	out := make([]found, len(releases))
	slots := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, r := range releases {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			out[i].release, out[i].err = g.archive(ctx, q, pattern, r)
		})
	}
	wg.Wait()
	return out
}

// archive returns the archive of r for the game of q, or ErrNoRelease if it has none.
func (g GitHub) archive(ctx context.Context, q Query, pattern *regexp.Regexp, r release) (Release, error) {
	info, ok := find(r.Assets, "release.json")
	if !ok {
		if pattern != nil {
			for _, a := range r.Assets {
				if pattern.MatchString(a.Name) {
					return r.with(q.Repo, a)
				}
			}
		}
		return Release{}, ErrNoRelease
	}
	var m metadata
	if err := g.getJSON(ctx, info.URL, &m); err != nil {
		return Release{}, fmt.Errorf("read release.json of %s %s: %w", q.Repo, r.Tag, err)
	}
	for _, entry := range m.Releases {
		if entry.NoLib {
			continue
		}
		for _, meta := range entry.Metadata {
			// An addon packaged for an earlier expansion is outdated, also where its flavor stayed the same.
			if meta.Flavor != q.Game.Flavor || meta.Interface != 0 && !q.Game.Loads(meta.Interface) {
				continue
			}
			a, ok := find(r.Assets, entry.Filename)
			if !ok {
				return Release{}, fmt.Errorf("%s %s lists %s but does not contain it", q.Repo, r.Tag, entry.Filename)
			}
			return r.with(q.Repo, a)
		}
	}
	return Release{}, ErrNoRelease
}

func (r release) with(repo string, a asset) (Release, error) {
	sum, _ := strings.CutPrefix(a.Digest, "sha256:")
	if sum = strings.ToLower(sum); !validSum(sum) {
		return Release{}, fmt.Errorf("%s %s, %s: %w", repo, r.Tag, a.Name, ErrNoChecksum)
	}
	notes := r.Notes
	if len(notes) > maxNotes {
		// The cut may fall inside a character.
		notes = strings.ToValidUTF8(notes[:maxNotes], "")
	}
	return Release{Repo: repo, Version: r.Tag, Asset: a.Name, URL: a.URL, Size: a.Size, SHA256: sum, Published: r.Published, Page: r.Page, Notes: notes}, nil
}

func find(assets []asset, name string) (asset, bool) {
	i := slices.IndexFunc(assets, func(a asset) bool { return a.Name == name })
	if i < 0 {
		return asset{}, false
	}
	return assets[i], true
}

// Tag returns the tag of the release GitHub calls the latest, without spending any of the hourly limit. It only tells whether something changed: the release may be for another game version, so Latest decides.
func (g GitHub) Tag(ctx context.Context, repo string) (string, error) {
	if !validRepo(repo) {
		return "", fmt.Errorf("%q: %w", repo, ErrNotRepo)
	}
	client := *g.client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	address := cmp.Or(g.Web, "https://github.com") + "/" + repo + "/releases/latest"
	// A renamed repository first answers with its new address.
	for range 3 {
		var res *http.Response
		err := g.retry(ctx, func() (err error) {
			res, err = send(ctx, &client, http.MethodHead, address, nil)
			return err
		})
		if err != nil {
			return "", fmt.Errorf("read the latest tag of %s: %w", repo, err)
		}
		res.Body.Close()
		next, err := res.Location()
		if err != nil {
			return "", fmt.Errorf("read the latest tag of %s: no redirect but %s", repo, res.Status)
		}
		if next.Host != res.Request.URL.Host {
			return "", fmt.Errorf("read the latest tag of %s: redirected to %s", repo, next.Host)
		}
		if _, tag, ok := strings.Cut(next.Path, "/releases/tag/"); ok && tag != "" {
			return tag, nil
		}
		if !strings.HasSuffix(next.Path, "/releases/latest") {
			break
		}
		address = next.String()
	}
	return "", fmt.Errorf("%s: %w", repo, ErrNoRelease)
}

var (
	ownerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}$`)
	repoName  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

func validRepo(s string) bool {
	owner, name, _ := strings.Cut(s, "/")
	return ownerName.MatchString(owner) && repoName.MatchString(name) && name != "." && name != ".."
}

// ParseRepo returns the owner/repo in what a player typed: that itself, or the address of a repository or its releases on github.com.
func ParseRepo(input string) (string, error) {
	fail := fmt.Errorf("%q: %w", input, ErrNotRepo)
	s := strings.TrimSpace(input)
	if repo := strings.TrimSuffix(s, ".git"); validRepo(repo) {
		return repo, nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.User != nil {
		return "", fail
	}
	if host := strings.ToLower(u.Host); host != "github.com" && host != "www.github.com" {
		return "", fail
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.EscapedPath(), "/"), "/"), "/")
	if len(parts) < 2 || slices.Contains(parts, "") || slices.Contains(parts, ".") || slices.Contains(parts, "..") {
		return "", fail
	}
	repo, rest := parts[0]+"/"+strings.TrimSuffix(parts[1], ".git"), parts[2:]
	page := len(rest) == 0 || rest[0] == "releases" && (len(rest) == 1 || len(rest) == 2 && rest[1] == "latest" || len(rest) > 2 && rest[1] == "tag")
	if !page || !validRepo(repo) {
		return "", fail
	}
	return repo, nil
}

// rangeHeader asks for a file from an offset on. The encoding is fixed because an offset counts the bytes of the file itself.
func rangeHeader(from int64) http.Header {
	h := http.Header{"Accept-Encoding": {"identity"}}
	if from > 0 {
		h.Set("Range", "bytes="+strconv.FormatInt(from, 10)+"-")
	}
	return h
}
