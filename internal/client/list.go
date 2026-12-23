package client

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Folder is an addon in the game that this app did not install.
type Folder struct {
	Name    string // The folder's.
	Title   string
	Version string
}

// Entry is one install in the history.
type Entry struct {
	ID     string
	Time   time.Time
	Pack   string
	Undone bool
}

// Others lists the addons this app did not install, by title. An addon's own modules, folders named after it as in ElvUI_Options, are left out.
func (c *Client) Others() ([]Folder, error) {
	state, err := c.State()
	if err != nil {
		return nil, err
	}
	var managed []string
	for _, a := range state.Addons {
		managed = append(managed, a.Folders...)
	}
	entries, err := os.ReadDir(c.addons())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Folder
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || containsFold(managed, e.Name()) {
			continue
		}
		module := slices.ContainsFunc(entries, func(p os.DirEntry) bool { return strings.HasPrefix(e.Name(), p.Name()+"_") })
		f, ok, err := readFolder(filepath.Join(c.addons(), e.Name()))
		if err != nil {
			return nil, err
		}
		if ok && !module {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b Folder) int { return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return out, nil
}

// History lists the installs still backed up, newest first.
func (c *Client) History() ([]Entry, error) {
	records, err := c.records()
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, r := range slices.Backward(records) {
		out = append(out, Entry{ID: r.ID, Time: r.Time, Pack: r.Pack, Undone: r.Status == undone})
	}
	return out, nil
}

// markup is the game's inline color, texture and link codes.
var markup = regexp.MustCompile(`\|c[0-9A-Fa-f]{8}|\|cn[^:]*:|\|r|\|T[^|]*\|t|\|A[^|]*\|a`)

// readFolder reads an addon folder's title and version from its first .toc file, and reports whether it has one.
func readFolder(dir string) (Folder, bool, error) {
	// Glob would read brackets in the path as a pattern.
	entries, err := os.ReadDir(dir)
	if err != nil {
		// A loose file or a dangling link is no addon.
		return Folder{}, false, nil
	}
	f := Folder{Name: filepath.Base(dir), Title: filepath.Base(dir)}
	for _, e := range entries {
		if !strings.EqualFold(filepath.Ext(e.Name()), ".toc") || !strings.HasPrefix(strings.ToLower(e.Name()), strings.ToLower(f.Name)) {
			continue
		}
		file, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			return Folder{}, false, err
		}
		data, err := io.ReadAll(io.LimitReader(file, maxTOC))
		file.Close()
		if err != nil {
			return Folder{}, false, err
		}
		for line := range strings.Lines(string(data)) {
			key, value, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "##"), ":")
			value = strings.TrimSpace(markup.ReplaceAllString(value, ""))
			if !ok || value == "" || !strings.HasPrefix(line, "##") {
				continue
			}
			switch strings.TrimSpace(key) {
			case "Title":
				f.Title = value
			case "Version":
				f.Version = value
			}
		}
		return f, true, nil
	}
	return Folder{}, false, nil
}
