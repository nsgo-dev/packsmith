package source

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// busy holds a lock for each archive path being downloaded, because two downloads of one file would write into the same .part.
var busy sync.Map

func lock(path string) chan struct{} {
	l, _ := busy.LoadOrStore(path, make(chan struct{}, 1))
	return l.(chan struct{})
}

// Download saves r in dir and returns its path, reusing an earlier download. A download that breaks off leaves <sha256>.part, and the next one continues it. progress receives the bytes present so far, which can go back when a server makes the download start over.
func (g GitHub) Download(ctx context.Context, r Release, dir string, progress func(int64)) (string, error) {
	sum := strings.ToLower(r.SHA256)
	if !validSum(sum) {
		return "", fmt.Errorf("%s %s: %w", r.Repo, r.Version, ErrNoChecksum)
	}
	path := filepath.Join(dir, sum+".zip")
	l := lock(path)
	select {
	case l <- struct{}{}:
		defer func() { <-l }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if have, err := hashFile(path); err == nil && have == sum {
		// Prune removes the files unused for longest first.
		now := time.Now()
		os.Chtimes(path, now, now)
		progress(r.Size)
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	part := filepath.Join(dir, sum+".part")
	err := g.retry(ctx, func() error {
		resumed, err := g.fill(ctx, r, part, progress)
		if err != nil {
			return err
		}
		if err = verify(part, sum); !resumed || !errors.Is(err, ErrChecksum) {
			return err
		}
		// The part kept from before may have been damaged, for example by a power failure, so the file gets one chance from nothing.
		if _, err := g.fill(ctx, r, part, progress); err != nil {
			return err
		}
		return verify(part, sum)
	})
	if err != nil {
		return "", fmt.Errorf("download %s %s: %w", r.Repo, r.Version, err)
	}
	return path, os.Rename(part, path)
}

// ValidatePrefix checks what a player enters as the address of a mirror, such as https://mirror.example/. An empty one means no mirror. The error never repeats the address, which may hold a password.
func ValidatePrefix(prefix string) error {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return nil
	}
	u, err := url.Parse(prefix)
	// After a # nothing would reach the server.
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || strings.Contains(prefix, "#") {
		return fmt.Errorf("%w: it needs to start with https:// and a host", ErrPrefix)
	}
	return nil
}

// Mirror is what goes right before an address to read it through the mirror a player entered, or "" without one.
func Mirror(prefix string) (string, error) {
	prefix = strings.TrimSpace(prefix)
	if err := ValidatePrefix(prefix); err != nil || prefix == "" {
		return "", err
	}
	if !strings.HasSuffix(prefix, "/") && !strings.HasSuffix(prefix, "=") {
		prefix += "/"
	}
	return prefix, nil
}

// address is where to download r from.
func (g GitHub) address(r Release) (string, error) {
	prefix, err := Mirror(g.Prefix)
	if err != nil {
		return r.URL, err
	}
	return prefix + r.URL, nil
}

// fill completes the file part with what is missing of r and reports whether it continued an earlier one.
func (g GitHub) fill(ctx context.Context, r Release, part string, progress func(int64)) (resumed bool, err error) {
	have := int64(0)
	if info, err := os.Stat(part); err == nil && info.Size() <= r.Size {
		have = info.Size()
	}
	if have > 0 && have == r.Size {
		progress(have)
		return true, nil
	}
	address, err := g.address(r)
	if err != nil {
		return false, err
	}
	res, err := send(ctx, g.client(), http.MethodGet, address, rangeHeader(have))
	if err == nil && res.StatusCode == http.StatusPartialContent && !strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)) {
		res.Body.Close()
		err = errRange
	}
	if have > 0 && errors.Is(err, errRange) {
		have = 0
		res, err = send(ctx, g.client(), http.MethodGet, address, rangeHeader(0))
	}
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent {
		// The server sends the whole file whatever it was asked for.
		have = 0
	}
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if err := f.Truncate(have); err != nil {
		return false, err
	}
	if _, err := f.Seek(have, io.SeekStart); err != nil {
		return false, err
	}
	// One byte past the listed size is enough to notice a longer file.
	body := &counter{r: io.LimitReader(res.Body, r.Size+1-have), n: have, report: func(n int64) { progress(min(n, r.Size)) }}
	if _, err := io.Copy(f, body); err != nil {
		return false, err
	}
	if err := f.Sync(); err != nil {
		return false, err
	}
	return have > 0, f.Close()
}

// verify checks the whole file and removes it if it is not the one GitHub lists.
func verify(part, sum string) error {
	have, err := hashFile(part)
	if err != nil {
		return err
	}
	if have == sum {
		return nil
	}
	return errors.Join(ErrChecksum, os.Remove(part))
}

type counter struct {
	r      io.Reader
	n      int64
	last   time.Time
	report func(int64)
}

// Read marks a failure as one of the network, which tells it apart from a full disk on the writing side.
func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if err != nil || time.Since(c.last) > 100*time.Millisecond {
		c.last = time.Now()
		c.report(c.n)
	}
	if err != nil && err != io.EOF {
		err = fmt.Errorf("%w: %w", ErrNetwork, err)
	}
	return n, err
}

func validSum(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size && s == strings.ToLower(s)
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

// Kept returns a release whose archive with that SHA-256 is still in dir, so that Download needs no network for it.
func Kept(dir, sum string) (Release, bool) {
	path := filepath.Join(dir, sum+".zip")
	info, err := os.Stat(path)
	if !validSum(sum) || err != nil {
		return Release{}, false
	}
	if have, err := hashFile(path); err != nil || have != sum {
		return Release{}, false
	}
	return Release{URL: "file://" + filepath.ToSlash(path), Size: info.Size(), SHA256: sum}, true
}

// Prune removes the archives and unfinished downloads in dir that were unused for longest, until all of them together take at most maxBytes. Archives whose SHA-256 is in keep stay whatever their size, and so does everything the app did not download.
func Prune(dir string, keep []string, maxBytes int64) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var total int64
	var old []fs.FileInfo
	for _, e := range entries {
		sum, ext, _ := strings.Cut(e.Name(), ".")
		if !e.Type().IsRegular() || !validSum(sum) || ext != "zip" && ext != "part" {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		total += info.Size()
		if !slices.ContainsFunc(keep, func(k string) bool { return strings.EqualFold(k, sum) }) {
			old = append(old, info)
		}
	}
	slices.SortFunc(old, func(a, b fs.FileInfo) int {
		return cmp.Or(a.ModTime().Compare(b.ModTime()), strings.Compare(a.Name(), b.Name()))
	})
	var failed error
	for _, info := range old {
		if total <= maxBytes {
			break
		}
		sum, _, _ := strings.Cut(info.Name(), ".")
		l := lock(filepath.Join(dir, sum+".zip"))
		select {
		case l <- struct{}{}:
		default:
			// It is being downloaded right now.
			continue
		}
		err := os.Remove(filepath.Join(dir, info.Name()))
		<-l
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = errors.Join(failed, err)
			continue
		}
		total -= info.Size()
	}
	return failed
}
