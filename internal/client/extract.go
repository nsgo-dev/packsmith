package client

import (
	"archive/zip"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/packsmith/internal/game"
)

const (
	maxFiles = 100_000
	maxBytes = 4 << 30
)

var (
	// ErrUnsafeArchive means an archive holds paths or sizes no addon needs.
	ErrUnsafeArchive = errors.New("unsafe addon archive")
	// ErrNoAddon means an archive holds no addon folder.
	ErrNoAddon = errors.New("no addon in the archive")
	// ErrVersion means none of the addons in an archive is made for this version of the game.
	ErrVersion = errors.New("no support for this version of the game")
)

// programs are files the game never reads but a player could open by mistake.
var programs = []string{".exe", ".dll", ".bat", ".cmd", ".ps1", ".vbs", ".js", ".lnk", ".scr", ".msi", ".sh", ".command", ".app", ".dylib", ".so"}

// FolderInfo is an addon folder in an archive.
type FolderInfo struct {
	Name, Title, Version string
	Supported            bool // Whether it is made for the version of the game asked for.
}

// Inspection is what installing an archive would add.
type Inspection struct {
	Folders   []FolderInfo
	Skipped   []string // Programs in it that are never unpacked.
	Supported bool     // Whether one of the folders is.
}

// Inspect looks into an addon archive without unpacking it, to see what it would add to the version v of the game.
func Inspect(archive string, v game.Version) (Inspection, error) {
	z, err := openZip(archive)
	if err != nil {
		return Inspection{}, err
	}
	defer z.Close()
	roots, err := layout(z)
	if err != nil {
		return Inspection{}, err
	}
	var out Inspection
	for _, r := range roots {
		t, _, err := readTOC(z, r.dir, r.name, v)
		if err != nil {
			return Inspection{}, err
		}
		out.Folders = append(out.Folders, FolderInfo{Name: r.name, Title: t.Title, Version: t.Version, Supported: t.supports(v)})
		out.Supported = out.Supported || t.supports(v)
	}
	for _, f := range z.File {
		if _, rel, ok := rootOf(roots, f.Name); ok {
			if skip := program(rel); skip != "" {
				skip = strings.TrimSuffix(f.Name, rel) + skip
				if !slices.Contains(out.Skipped, skip) {
					out.Skipped = append(out.Skipped, skip)
				}
			}
		}
	}
	return out, nil
}

// extract unpacks the addon folders of an archive into dir and returns what it found. It refuses anything that could write outside dir, and archives without an addon for this version of the game.
func (c *Client) extract(archive, dir string) (Inspection, error) {
	in, err := Inspect(archive, c.Game)
	if err != nil {
		return in, err
	}
	if !in.Supported {
		return in, ErrVersion
	}
	z, err := openZip(archive)
	if err != nil {
		return in, err
	}
	defer z.Close()
	roots, err := layout(z)
	if err != nil {
		return in, err
	}
	left := int64(maxBytes)
	for _, f := range z.File {
		root, rel, ok := rootOf(roots, f.Name)
		if !ok || program(rel) != "" {
			continue
		}
		target := filepath.Join(dir, root.name, filepath.FromSlash(rel))
		if f.Mode().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return in, err
			}
			continue
		}
		n, err := c.extractFile(f, target, left)
		if err != nil {
			return in, err
		}
		left -= n
	}
	return in, nil
}

// openZip opens an archive after checking the names, kinds and number of its files.
func openZip(archive string) (*zip.ReadCloser, error) {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	if len(z.File) > maxFiles {
		return nil, errors.Join(fmt.Errorf("%w: %d files", ErrUnsafeArchive, len(z.File)), z.Close())
	}
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if strings.ContainsAny(name, `\:`) || !local(name) || !f.Mode().IsRegular() && !f.Mode().IsDir() {
			return nil, errors.Join(fmt.Errorf("%w: %q", ErrUnsafeArchive, f.Name), z.Close())
		}
	}
	return z, nil
}

// root is an addon folder in an archive: its path there and the name it gets in the game.
type root struct{ dir, name string }

// layout finds the addon folders at any depth, such as below Interface/AddOns or a copy of a repository. An addon folder inside another one is part of that.
func layout(z *zip.ReadCloser) ([]root, error) {
	tocs := map[string][]string{}
	for _, f := range z.File {
		dir, file := path.Split(f.Name)
		dir = strings.TrimSuffix(dir, "/")
		parts := strings.Split(dir, "/")
		if stem, ok := tocStem(file); ok && dir != "" && !containsFold(parts, "__MACOSX") && !containsFold(parts, settingsPath) {
			tocs[dir] = append(tocs[dir], stem)
		}
	}
	dirs := make([]string, 0, len(tocs))
	for dir := range tocs {
		dirs = append(dirs, dir)
	}
	slices.SortFunc(dirs, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), strings.Compare(a, b))
	})
	var roots []root
	for _, dir := range dirs {
		if _, _, inside := rootOf(roots, dir); inside {
			continue
		}
		name := addonName(path.Base(dir), tocs[dir])
		if name == "" {
			continue
		}
		if strings.TrimRight(name, ". ") != name {
			// Windows would drop the end, and the folder would have another name than the one recorded.
			return nil, fmt.Errorf("%w: folder named %q", ErrUnsafeArchive, name)
		}
		if slices.ContainsFunc(roots, func(r root) bool { return strings.EqualFold(r.name, name) }) {
			return nil, fmt.Errorf("%w: two folders named %q", ErrUnsafeArchive, name)
		}
		roots = append(roots, root{dir, name})
	}
	if len(roots) == 0 {
		return nil, ErrNoAddon
	}
	for _, f := range z.File {
		for _, r := range roots {
			if within(strings.ToLower(f.Name), strings.ToLower(r.dir)) && !within(f.Name, r.dir) {
				return nil, fmt.Errorf("%w: names differ only in case: %q", ErrUnsafeArchive, f.Name)
			}
		}
	}
	return roots, nil
}

// rootOf returns the addon folder that name is in, and the rest of its path.
func rootOf(roots []root, name string) (root, string, bool) {
	for _, r := range roots {
		if within(name, r.dir) {
			return r, name[len(r.dir)+1:], true
		}
	}
	return root{}, "", false
}

// program returns the path up to the first part that is a program, or nothing. Windows drops dots and spaces at the end of a name, so they do not hide one.
func program(rel string) string {
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		if slices.Contains(programs, strings.ToLower(path.Ext(strings.TrimRight(p, ". ")))) {
			return strings.Join(parts[:i+1], "/")
		}
	}
	return ""
}

func (c *Client) extractFile(f *zip.File, target string, limit int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	in, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	c.stepped()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return 0, fmt.Errorf("%w: names differ only in case: %q", ErrUnsafeArchive, f.Name)
	}
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if err := errors.Join(err, out.Close()); err != nil {
		return n, err
	}
	if n > limit {
		return n, fmt.Errorf("%w: too large", ErrUnsafeArchive)
	}
	return n, nil
}
