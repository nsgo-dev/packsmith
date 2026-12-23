package client

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrNotManaged means this app has no addon with that id.
var ErrNotManaged = errors.New("addon is not managed")

// Origin is where an addon came from.
type Origin string

const (
	OriginRelease Origin = "release"
	OriginZip     Origin = "zip"
	OriginAdopted Origin = "adopted" // It was in the game before this app managed it.
)

// Installed is an addon this app manages.
type Installed struct {
	Name      string            `json:"name"`
	Version   string            `json:"version,omitempty"`
	Published time.Time         `json:"published,omitzero"`
	SHA256    string            `json:"sha256,omitempty"` // The archive's.
	Folders   []string          `json:"folders"`
	Digests   map[string]string `json:"digests,omitempty"` // By folder, to notice changed files. Adopted addons have none.
	Origin    Origin            `json:"origin"`
	Repo      string            `json:"repo,omitempty"`
	Packs     []string          `json:"packs,omitempty"` // The packs that brought it; none when it was added alone.
	Disabled  bool              `json:"disabled,omitempty"`
	Pin       string            `json:"pin,omitempty"` // The version to stay on.
}

// State is what this app manages. Addons is keyed by catalog id, "gh:owner/repo" or "local:Folder".
type State struct {
	Schema     int                  `json:"schema"`
	ActivePack string               `json:"active_pack,omitempty"`
	Addons     map[string]Installed `json:"addons,omitempty"`
}

func (c *Client) statePath() string { return filepath.Join(c.data(), "state.json") }

// State returns what this app manages. If its file is damaged or gone, the copy beside it counts, and without that what the recorded changes add up to.
func (c *Client) State() (State, error) {
	for _, path := range []string{c.statePath(), c.statePath() + ".bak"} {
		var s State
		err := readJSON(path, &s)
		if err == nil {
			if s.Addons == nil {
				s.Addons = map[string]Installed{}
			}
			return s, nil
		}
		if !errors.Is(err, errDamaged) && !errors.Is(err, fs.ErrNotExist) {
			return State{}, err
		}
	}
	s := State{Schema: schema, Addons: map[string]Installed{}}
	records, err := c.records()
	if err != nil {
		return State{}, err
	}
	for _, r := range records {
		if r.Status == done {
			s.set(r.After, r.PackAfter)
		}
	}
	return s, nil
}

// set changes the named addons, dropping those that are nil, and the pack unless it is nil.
func (s *State) set(addons map[string]*Installed, pack *string) {
	for id, a := range addons {
		if a == nil {
			delete(s.Addons, id)
		} else {
			s.Addons[id] = *a
		}
	}
	if pack != nil {
		s.ActivePack = *pack
	}
}

func (c *Client) saveState(s State) error {
	s.Schema = schema
	if err := c.writeJSON(c.statePath(), s); err != nil {
		return err
	}
	return c.writeJSON(c.statePath()+".bak", s)
}

// SetPin keeps the addon on version, or lets it update again when version is empty. It changes no addon files and is not part of the history.
func (c *Client) SetPin(id, version string) error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := c.recover(); err != nil {
		return err
	}
	s, err := c.State()
	if err != nil {
		return err
	}
	a, ok := s.Addons[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotManaged, id)
	}
	a.Pin = version
	s.Addons[id] = a
	return c.saveState(s)
}

// key turns an addon id into a folder name. It escapes ':' and '/', which Windows does not allow, and never gives a name starting with "%o" or "%w".
func key(id string) string { return url.QueryEscape(id) }

// home is the directory holding an addon's folders.
func home(id string, disabled bool) string {
	if disabled {
		return dataPath + "/disabled/" + key(id)
	}
	return addonsPath
}

// junk is what file managers leave in folders, which is no change to an addon.
func junk(name string) bool {
	name = strings.ToLower(name)
	return name == ".ds_store" || name == "thumbs.db" || name == "desktop.ini" || strings.HasPrefix(name, "._")
}

// digest identifies the names and contents of everything in dir.
func digest(dir string) (string, error) {
	h := sha256.New()
	fsys := os.DirFS(dir)
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || junk(d.Name()) {
			return nil
		}
		fmt.Fprintf(h, "%q\n", name)
		if !d.Type().IsRegular() {
			return nil
		}
		f, err := fsys.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		n, err := io.Copy(h, f)
		fmt.Fprintf(h, "\n%d\n", n)
		return err
	})
	return hex.EncodeToString(h.Sum(nil)), err
}
