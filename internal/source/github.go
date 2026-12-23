// Package source finds and downloads addon releases from their authors' GitHub repositories.
package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// flavor is how addon packagers name World of Warcraft: Forever in release.json.
const flavor = "forever"

const maxMetadata = 8 << 20

var (
	// ErrNoRelease means no recent stable release declares Forever support.
	ErrNoRelease = errors.New("no release supports WoW Forever")
	// ErrRateLimited means GitHub refused the request until its hourly limit resets.
	ErrRateLimited = errors.New("GitHub rate limit reached")
	// ErrChecksum means a download is not the file GitHub lists.
	ErrChecksum = errors.New("download does not match its checksum")
)

// Release is one downloadable addon archive.
type Release struct {
	Version   string
	URL       string
	Size      int64
	SHA256    string
	Published time.Time
	Page      string // Where the author describes the release.
}

// GitHub reads releases. The zero value talks to api.github.com.
type GitHub struct {
	HTTP *http.Client
	API  string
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
	Assets     []asset   `json:"assets"`
}

// metadata is the release.json the community packagers publish beside the archives.
type metadata struct {
	Releases []struct {
		Filename string `json:"filename"`
		NoLib    bool   `json:"nolib"`
		Metadata []struct {
			Flavor string `json:"flavor"`
		} `json:"metadata"`
	} `json:"releases"`
}

func (g GitHub) client() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return http.DefaultClient
}

func (g GitHub) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "packsmith")
	res, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusOK {
		return res, nil
	}
	res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusForbidden && res.Header.Get("X-RateLimit-Remaining") == "0" {
		return nil, ErrRateLimited
	}
	return nil, fmt.Errorf("GET %s: %s", url, res.Status)
}

func (g GitHub) getJSON(ctx context.Context, url string, v any) error {
	res, err := g.get(ctx, url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, maxMetadata)).Decode(v)
}

// Latest returns the newest stable release of repo whose author marks it for Forever.
func (g GitHub) Latest(ctx context.Context, repo string) (Release, error) {
	api := g.API
	if api == "" {
		api = "https://api.github.com"
	}
	var releases []release
	if err := g.getJSON(ctx, api+"/repos/"+repo+"/releases?per_page=10", &releases); err != nil {
		return Release{}, err
	}
	for _, r := range releases {
		if r.Draft || r.Prerelease {
			continue
		}
		info, ok := find(r.Assets, "release.json")
		if !ok {
			continue
		}
		var m metadata
		if err := g.getJSON(ctx, info.URL, &m); err != nil {
			return Release{}, fmt.Errorf("read release.json of %s %s: %w", repo, r.Tag, err)
		}
		for _, entry := range m.Releases {
			if entry.NoLib {
				continue
			}
			for _, meta := range entry.Metadata {
				if meta.Flavor != flavor {
					continue
				}
				a, ok := find(r.Assets, entry.Filename)
				sum, hashed := strings.CutPrefix(a.Digest, "sha256:")
				if !ok || !hashed {
					return Release{}, fmt.Errorf("%s %s lists %s without a checksummed file", repo, r.Tag, entry.Filename)
				}
				return Release{Version: r.Tag, URL: a.URL, Size: a.Size, SHA256: sum, Published: r.Published, Page: r.Page}, nil
			}
		}
	}
	return Release{}, fmt.Errorf("%s: %w", repo, ErrNoRelease)
}

func find(assets []asset, name string) (asset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return asset{}, false
}

// Download saves r in dir and returns its path, reusing an earlier download. progress receives the bytes read so far.
func (g GitHub) Download(ctx context.Context, r Release, dir string, progress func(int64)) (string, error) {
	if b, err := hex.DecodeString(r.SHA256); err != nil || len(b) != sha256.Size {
		return "", ErrChecksum
	}
	path := filepath.Join(dir, r.SHA256+".zip")
	if sum, err := hashFile(path); err == nil && sum == r.SHA256 {
		progress(r.Size)
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	res, err := g.get(ctx, r.URL)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	tmp, err := os.CreateTemp(dir, "download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	// One byte past the listed size is enough to notice a longer file.
	body := &counter{r: io.LimitReader(res.Body, r.Size+1), report: progress}
	if _, err := io.Copy(io.MultiWriter(tmp, h), body); err != nil {
		return "", err
	}
	if body.n != r.Size || hex.EncodeToString(h.Sum(nil)) != r.SHA256 {
		return "", ErrChecksum
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	return path, os.Rename(tmp.Name(), path)
}

type counter struct {
	r      io.Reader
	n      int64
	last   time.Time
	report func(int64)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if err != nil || time.Since(c.last) > 100*time.Millisecond {
		c.last = time.Now()
		c.report(c.n)
	}
	return n, err
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
