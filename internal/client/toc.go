package client

import (
	"cmp"
	"errors"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/packsmith/internal/game"
)

const maxTOC = 1 << 20

// toc is what an addon folder's .toc files say.
type toc struct {
	Title, Version string
	Group, PartOf  string   // The addon this folder belongs to, by its Group and X-Part-Of tags.
	Requires       []string // Folders it does not load without.
	Interfaces     []int    // The interface numbers it is made for.
}

// markup is the game's inline color, texture and link codes.
var markup = regexp.MustCompile(`\|c[0-9A-Fa-f]{8}|\|cn[^:]*:|\|r|\|T[^|]*\|t|\|A[^|]*\|a`)

func parseTOC(text string) toc {
	var t toc
	// Some editors start the file with a byte order mark.
	for line := range strings.Lines(strings.TrimPrefix(text, "\ufeff")) {
		directive, ok := strings.CutPrefix(strings.TrimSpace(line), "##")
		if !ok {
			continue
		}
		name, value, ok := strings.Cut(directive, ":")
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			continue
		}
		switch name = strings.ToLower(strings.TrimSpace(name)); {
		case name == "title":
			t.Title = strings.TrimSpace(markup.ReplaceAllString(value, ""))
		case name == "version":
			t.Version = strings.TrimSpace(markup.ReplaceAllString(value, ""))
		case name == "group":
			t.Group = value
		case name == "x-part-of":
			t.PartOf = value
		case name == "requireddeps" || strings.HasPrefix(name, "dep"):
			// The game reads every tag starting with Dep as Dependencies.
			for d := range strings.SplitSeq(value, ",") {
				if d = strings.TrimSpace(d); d != "" && !containsFold(t.Requires, d) {
					t.Requires = append(t.Requires, d)
				}
			}
		case strings.HasPrefix(name, "interface"):
			for v := range strings.SplitSeq(value, ",") {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					t.Interfaces = append(t.Interfaces, n)
				}
			}
		}
	}
	return t
}

// supports reports whether the addon is made for v.
func (t toc) supports(v game.Version) bool { return slices.ContainsFunc(t.Interfaces, v.Loads) }

// tocStem returns the file's name without .toc, and whether it is a .toc file.
func tocStem(file string) (string, bool) {
	ext := path.Ext(file)
	return strings.TrimSuffix(file, ext), strings.EqualFold(ext, ".toc") && !junk(file)
}

// belongs reports whether the game reads stem.toc in the folder name: Name.toc or Name_Flavor.toc.
func belongs(stem, name string) bool {
	if len(stem) < len(name) || !strings.EqualFold(stem[:len(name)], name) {
		return false
	}
	return len(stem) == len(name) || strings.ContainsAny(stem[len(name):len(name)+1], "_-")
}

// addonName returns the name a folder needs for the game to read its .toc files, given their stems. That is the folder's own name, or for a copy of a repository, such as Name-main, the files'. It is empty if the folder is no addon.
func addonName(folder string, stems []string) string {
	if len(stems) == 0 {
		return ""
	}
	if slices.ContainsFunc(stems, func(s string) bool { return belongs(s, folder) }) {
		return folder
	}
	name := slices.MinFunc(stems, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
	})
	for _, s := range stems {
		if !belongs(s, name) {
			return ""
		}
	}
	low := strings.ToLower(folder)
	if strings.HasPrefix(low, strings.ToLower(name)+"-") || strings.HasSuffix(low, "-main") || strings.HasSuffix(low, "-master") {
		return name
	}
	return ""
}

// stems lists the .toc files directly in dir, without their extension.
func stems(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if s, ok := tocStem(e.Name()); ok && !e.IsDir() {
			out = append(out, s)
		}
	}
	return out, nil
}

// readTOC reads the .toc files of the addon name in dir and reports whether it has any. Where several exist, the one for v describes the addon.
func readTOC(fsys fs.FS, dir, name string, v game.Version) (toc, bool, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return toc{}, false, err
	}
	var best toc
	bestRank := -1
	for _, e := range entries {
		stem, ok := tocStem(e.Name())
		if !ok || e.IsDir() || !belongs(stem, name) {
			continue
		}
		f, err := fsys.Open(path.Join(dir, e.Name()))
		if err != nil {
			return toc{}, false, err
		}
		data, err := io.ReadAll(io.LimitReader(f, maxTOC))
		if err := errors.Join(err, f.Close()); err != nil {
			return toc{}, false, err
		}
		t := parseTOC(string(data))
		// The game prefers Name_Flavor.toc of its own flavor to Name.toc, and ignores other flavors'.
		rank := 0
		switch flavored := len(stem) > len(name); {
		case t.supports(v) && flavored:
			rank = 3
		case t.supports(v):
			rank = 2
		case !flavored:
			rank = 1
		}
		if rank > bestRank {
			best, bestRank = t, rank
		}
	}
	if best.Title == "" {
		best.Title = name
	}
	return best, bestRank >= 0, nil
}

func containsFold(list []string, name string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, name) })
}
