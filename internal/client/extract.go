package client

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	maxFiles = 100_000
	maxBytes = 4 << 30
	maxTOC   = 1 << 20
)

// ErrUnsafeArchive means an archive holds paths or sizes no addon needs.
var ErrUnsafeArchive = errors.New("unsafe addon archive")

// extract unpacks an addon archive into dir and returns the addon folders it holds. It refuses anything that could write outside dir, and archives without a Forever addon.
func extract(path, dir string) ([]string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	if len(z.File) > maxFiles {
		return nil, fmt.Errorf("%w: %d files", ErrUnsafeArchive, len(z.File))
	}
	var folders []string
	left := int64(maxBytes)
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if strings.ContainsAny(name, `\:`) || !filepath.IsLocal(filepath.FromSlash(name)) || !f.Mode().IsRegular() && !f.Mode().IsDir() {
			return nil, fmt.Errorf("%w: %q", ErrUnsafeArchive, f.Name)
		}
		folder, _, nested := strings.Cut(name, "/")
		if !nested && !f.Mode().IsDir() {
			// The game reads only folders, so a loose readme beside them is left out.
			continue
		}
		if !slices.Contains(folders, folder) {
			if containsFold(folders, folder) {
				return nil, fmt.Errorf("%w: folders differ only in case: %q", ErrUnsafeArchive, folder)
			}
			folders = append(folders, folder)
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if f.Mode().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
			continue
		}
		n, err := extractFile(f, target, left)
		if err != nil {
			return nil, err
		}
		left -= n
	}
	supported := false
	for _, folder := range folders {
		found, forever, err := readTOC(filepath.Join(dir, folder))
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("%w: %q is not an addon folder", ErrUnsafeArchive, folder)
		}
		supported = supported || forever
	}
	if !supported {
		return nil, fmt.Errorf("%s does not support WoW Forever", filepath.Base(path))
	}
	return folders, nil
}

func extractFile(f *zip.File, target string, limit int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	in, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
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

// readTOC looks for the folder's own .toc files, Name.toc or Name_Flavor.toc, and whether one declares interface 16xxx, WoW Forever's.
func readTOC(dir string) (found, forever bool, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, false, err
	}
	base := strings.ToLower(filepath.Base(dir))
	for _, e := range entries {
		rest, ok := strings.CutPrefix(strings.ToLower(e.Name()), base)
		if !ok || e.IsDir() || rest != ".toc" && !(strings.HasSuffix(rest, ".toc") && strings.ContainsAny(rest[:1], "_-")) {
			continue
		}
		found = true
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			return false, false, err
		}
		data, err := io.ReadAll(io.LimitReader(f, maxTOC))
		f.Close()
		if err != nil {
			return false, false, err
		}
		forever = forever || declaresForever(string(data))
	}
	return found, forever, nil
}

func declaresForever(toc string) bool {
	for line := range strings.Lines(toc) {
		directive, ok := strings.CutPrefix(strings.TrimSpace(line), "##")
		if !ok {
			continue
		}
		key, value, ok := strings.Cut(directive, ":")
		if !ok || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(key)), "interface") {
			continue
		}
		for v := range strings.SplitSeq(value, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n/1000 == 16 {
				return true
			}
		}
	}
	return false
}

func containsFold(list []string, name string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, name) })
}
