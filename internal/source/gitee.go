package source

import (
	"cmp"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	giteeWeb = "https://gitee.com"
	// giteeRoot is where every file of a pack goes in the game.
	giteeRoot = "Interface/AddOns"
	// The packs are around 100 MB.
	maxGitee = 1 << 30
)

// Part is a piece of an archive that is published in several. Joined in order they are the archive.
type Part struct {
	URL  string
	Size int64
	MD5  string
}

type giteeFile struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
	MD5  string `json:"md5"`
}

// giteeManifest is the manifest.json BigFoot publishes with each release.
type giteeManifest struct {
	Version string `json:"version"`
	Root    string `json:"managed_root"`
	Updated int64  `json:"update_time"`
	Full    struct {
		giteeFile
		Parts []giteeFile `json:"parts"` // Instead of a URL, for an archive over Gitee's limit for one file.
	} `json:"full"`
	Files giteeFile `json:"files"` // Lists every file in the archive.
}

func (s Any) giteeBase(repo string) string {
	return cmp.Or(s.Gitee, giteeWeb) + "/" + repo + "/releases/"
}

// manifest reads the manifest of the newest release. Its address needs no API, whose few anonymous requests are soon used up.
func (s Any) manifest(ctx context.Context, repo string) (giteeManifest, error) {
	var m giteeManifest
	if !validRepo(repo) {
		return m, fmt.Errorf("gitee.com %q: %w", repo, ErrNotFound)
	}
	base := s.giteeBase(repo) + "download/"
	if err := s.getJSON(ctx, base+"latest/manifest.json", &m); err != nil {
		return m, fmt.Errorf("read %s from gitee.com: %w", repo, err)
	}
	files := append([]giteeFile{m.Files}, m.Full.Parts...)
	if len(m.Full.Parts) == 0 {
		files = append(files, m.Full.giteeFile)
	}
	var total int64
	for _, f := range files {
		if !strings.HasPrefix(f.URL, base) || !validMD5(f.MD5) || f.Size <= 0 || f.Size > maxGitee {
			return m, fmt.Errorf("read %s from gitee.com: unexpected file %q", repo, f.Name)
		}
		total += f.Size
	}
	if m.Version == "" || m.Root != giteeRoot || !validMD5(m.Full.MD5) || total-m.Files.Size != m.Full.Size {
		return m, fmt.Errorf("read %s from gitee.com: unexpected answer", repo)
	}
	return m, nil
}

// giteeLatest returns the newest release. The manifest lists an MD5, which tells a damaged download but, like the files, only comes from Gitee.
func (s Any) giteeLatest(ctx context.Context, q Query) (Release, error) {
	m, err := s.manifest(ctx, q.Gitee)
	if err != nil {
		return Release{}, err
	}
	folders, err := s.giteeFolders(ctx, m.Files)
	if err != nil {
		return Release{}, fmt.Errorf("read %s from gitee.com: %w", q.Gitee, err)
	}
	base := s.giteeBase(q.Gitee)
	r := Release{Repo: q.Repo, Version: m.Version, Asset: m.Full.Name, URL: m.Full.URL, Size: m.Full.Size, MD5: m.Full.MD5, Folders: folders, Page: base + "tag/" + m.Version}
	if m.Updated > 0 {
		r.Published = time.Unix(m.Updated, 0).UTC()
	}
	for _, p := range m.Full.Parts {
		r.Parts = append(r.Parts, Part{URL: p.URL, Size: p.Size, MD5: p.MD5})
	}
	if len(r.Parts) > 0 {
		r.URL = r.Parts[0].URL
	}
	return r, nil
}

// giteeFolders returns the addon folders in the list of files at f.
func (s Any) giteeFolders(ctx context.Context, f giteeFile) ([]string, error) {
	data, err := s.get(ctx, f.URL)
	if err != nil {
		return nil, err
	}
	if sum := md5.Sum(data); hex.EncodeToString(sum[:]) != f.MD5 {
		return nil, fmt.Errorf("%s: %w", f.Name, ErrChecksum)
	}
	var list struct {
		Files map[string]json.RawMessage `json:"files"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	var out []string
	for name := range list.Files {
		rel, ok := strings.CutPrefix(name, giteeRoot+"/")
		folder, _, inside := strings.Cut(rel, "/")
		if !ok || !inside || folder == "" {
			return nil, fmt.Errorf("%s lists %q outside the addon folder", f.Name, name)
		}
		out = append(out, folder)
	}
	slices.Sort(out)
	if out = slices.Compact(out); len(out) == 0 {
		return nil, fmt.Errorf("%s lists no files", f.Name)
	}
	return out, nil
}

// giteeDownload is Download for a release with an MD5. The file gets the name of its SHA-256 like every other.
func (s Any) giteeDownload(ctx context.Context, r Release, dir string, progress func(int64)) (string, error) {
	parts := r.Parts
	if len(parts) == 0 {
		parts = []Part{{URL: r.URL, Size: r.Size, MD5: r.MD5}}
	}
	var files []string
	for _, p := range parts {
		files = append(files, filepath.Join(dir, giteeKey(p.URL, p.MD5)+".part"))
	}
	whole := files[0]
	busy := files
	if len(r.Parts) > 0 {
		whole = filepath.Join(dir, giteeKey("joined "+r.URL, r.MD5)+".part")
		busy = append(slices.Clone(files), whole)
	}
	for _, f := range busy {
		// Prune looks for this name before it removes the file.
		l := lock(strings.TrimSuffix(f, ".part") + ".zip")
		select {
		case l <- struct{}{}:
			defer func() { <-l }()
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if path := cached(dir, r); path != "" {
		progress(r.Size)
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	g := s.GitHub
	// A mirror of GitHub does not serve other sites.
	g.Prefix = ""
	var before int64
	for i, p := range parts {
		file := files[i]
		err := g.retry(ctx, func() error {
			_, err := g.fill(ctx, Release{URL: p.URL, Size: p.Size}, file, func(n int64) { progress(before + n) })
			return err
		})
		if err == nil {
			_, err = verifyMD5(file, p.MD5)
		}
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrChecksum) {
			// Gitee keeps only the last two releases.
			err = fmt.Errorf("%w: %w", ErrReplaced, err)
		}
		if err != nil {
			return "", fmt.Errorf("download %s %s: %w", r.Repo, r.Version, err)
		}
		before += p.Size
	}
	if len(r.Parts) > 0 {
		if err := join(whole, files); err != nil {
			return "", errors.Join(err, os.Remove(whole))
		}
	}
	sum, err := verifyMD5(whole, r.MD5)
	if err != nil {
		return "", fmt.Errorf("download %s %s: %w", r.Repo, r.Version, err)
	}
	path := filepath.Join(dir, sum+".zip")
	if err := os.Rename(whole, path); err != nil {
		return "", err
	}
	if len(r.Parts) > 0 {
		for _, f := range files {
			// What stays only costs space until it is pruned.
			_ = os.Remove(f)
		}
	}
	return path, nil
}

// giteeKey names an unfinished download so that Prune knows it.
func giteeKey(url, sum string) string {
	h := sha256.Sum256([]byte(url + "\n" + sum))
	return hex.EncodeToString(h[:])
}

// cached returns an earlier download of r, or nothing.
func cached(dir string, r Release) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		sum, ok := strings.CutSuffix(e.Name(), ".zip")
		if info, err := e.Info(); !ok || !validSum(sum) || err != nil || info.Size() != r.Size {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if m, _, err := hashBoth(path); err == nil && m == r.MD5 {
			// Prune removes the files unused for longest first.
			now := time.Now()
			_ = os.Chtimes(path, now, now)
			return path
		}
	}
	return ""
}

func join(to string, files []string) (err error) {
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	for _, f := range files {
		in, err := os.Open(f)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if err := errors.Join(err, in.Close()); err != nil {
			return err
		}
	}
	return out.Sync()
}

// verifyMD5 returns the SHA-256 of the file, or removes it if it has another MD5.
func verifyMD5(path, want string) (string, error) {
	have, sum, err := hashBoth(path)
	if err != nil {
		return "", err
	}
	if have != want {
		return "", errors.Join(ErrChecksum, os.Remove(path))
	}
	return sum, nil
}

func hashBoth(path string) (md5sum, sha256sum string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	m, s := md5.New(), sha256.New()
	if _, err := io.Copy(io.MultiWriter(m, s), f); err != nil {
		return "", "", err
	}
	return hex.EncodeToString(m.Sum(nil)), hex.EncodeToString(s.Sum(nil)), nil
}

func validMD5(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == md5.Size && s == strings.ToLower(s)
}
