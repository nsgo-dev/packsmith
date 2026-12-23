package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// keepBackups is how many installs can be undone; older backups are deleted.
const keepBackups = 5

var (
	// ErrGameRunning means the game must be closed first.
	ErrGameRunning = errors.New("the game is running")
	// ErrNothingToUndo means no install is left to undo.
	ErrNothingToUndo = errors.New("nothing to undo")
)

// Installed is an addon this app put into the game.
type Installed struct {
	Version string   `json:"version"`
	Folders []string `json:"folders"`
}

// State is what this app has installed.
type State struct {
	Pack   string               `json:"pack,omitempty"`
	Addons map[string]Installed `json:"addons,omitempty"`
}

// Item is a downloaded addon to install.
type Item struct {
	Addon, Version, Archive string
}

type status string

const (
	pending status = "pending" // The install has started; a crash leaves it so.
	done    status = "done"
	undoing status = "undoing"
	undone  status = "undone"
)

// record is the journal of one install, written before anything moves so that it can be undone from any point.
type record struct {
	ID          string    `json:"id"`
	Time        time.Time `json:"time"`
	Pack        string    `json:"pack"`
	Status      status    `json:"status"`
	Moved       []string  `json:"moved"` // Folders moved out of AddOns, by their names on disk.
	Added       []string  `json:"added"`
	Previous    State     `json:"previous"`
	HasSettings bool      `json:"has_settings"`
	Restore     bool      `json:"restore_settings"`
}

func (c *Client) statePath() string       { return filepath.Join(c.data(), "state.json") }
func (c *Client) backup(id string) string { return filepath.Join(c.data(), "backups", id) }

// State returns what this app has installed.
func (c *Client) State() (State, error) {
	var s State
	err := readJSON(c.statePath(), &s)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, nil
	}
	return s, err
}

// Install replaces the pack this app installed before with items. Folders it replaces and the game's settings are backed up, and a failure puts everything back.
func (c *Client) Install(pack string, items []Item) (err error) {
	if err := c.ready(); err != nil {
		return err
	}
	previous, err := c.State()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.data(), 0o755); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(c.data(), "staging-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	next := State{Pack: pack, Addons: map[string]Installed{}}
	var added []string
	for _, it := range items {
		dir := filepath.Join(staging, it.Addon)
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
		folders, err := extract(it.Archive, dir)
		if err != nil {
			return fmt.Errorf("%s: %w", it.Addon, err)
		}
		for _, f := range folders {
			if containsFold(added, f) {
				return fmt.Errorf("%s: folder %s also comes with another addon of the pack", it.Addon, f)
			}
			added = append(added, f)
		}
		next.Addons[it.Addon] = Installed{Version: it.Version, Folders: folders}
	}

	if err := os.MkdirAll(c.addons(), 0o755); err != nil {
		return err
	}
	replaced := slices.Clone(added)
	for _, a := range previous.Addons {
		replaced = append(replaced, a.Folders...)
	}
	entries, err := os.ReadDir(c.addons())
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	r := record{ID: now.Format("20060102T150405.000000000"), Time: now, Pack: pack, Status: pending, Added: added, Previous: previous}
	for _, e := range entries {
		if containsFold(replaced, e.Name()) {
			r.Moved = append(r.Moved, e.Name())
		}
	}
	backup := c.backup(r.ID)
	if err := os.MkdirAll(filepath.Join(backup, "AddOns"), 0o755); err != nil {
		return err
	}
	if exists(c.settings()) {
		if err := os.CopyFS(filepath.Join(backup, "WTF"), os.DirFS(c.settings())); err != nil {
			return errors.Join(fmt.Errorf("back up settings: %w", err), os.RemoveAll(backup))
		}
		r.HasSettings = true
	}
	// Extracting and copying take a while, so look again before anything moves.
	if err := c.closed(); err != nil {
		return errors.Join(err, os.RemoveAll(backup))
	}
	if err := c.save(r); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, c.undo(r))
		}
	}()
	for _, f := range r.Moved {
		if err := os.Rename(filepath.Join(c.addons(), f), filepath.Join(backup, "AddOns", f)); err != nil {
			return err
		}
	}
	for id, a := range next.Addons {
		for _, f := range a.Folders {
			if err := os.Rename(filepath.Join(staging, id, f), filepath.Join(c.addons(), f)); err != nil {
				return err
			}
		}
	}
	if err := writeJSON(c.statePath(), next); err != nil {
		return err
	}
	r.Status = done
	if err := c.save(r); err != nil {
		return err
	}
	// Old backups only cost space, so failing to delete one does not fail the install.
	_ = c.prune()
	return nil
}

// CanUndo reports whether an install is left to undo.
func (c *Client) CanUndo() (bool, error) {
	_, err := c.last()
	if errors.Is(err, ErrNothingToUndo) {
		return false, nil
	}
	return err == nil, err
}

// Undo puts back the addons from before the last install, and the game's settings from then with restoreSettings.
func (c *Client) Undo(restoreSettings bool) error {
	if err := c.ready(); err != nil {
		return err
	}
	r, err := c.last()
	if err != nil {
		return err
	}
	r.Restore = restoreSettings && r.HasSettings
	return c.undo(r)
}

// Recover undoes an install or finishes an undo that a crash interrupted, and reports whether there was one.
func (c *Client) Recover() (bool, error) {
	records, err := c.records()
	if err != nil {
		return false, err
	}
	recovered := false
	for _, r := range slices.Backward(records) {
		if r.Status != pending && r.Status != undoing {
			continue
		}
		if err := c.closed(); err != nil {
			return recovered, err
		}
		if err := c.undo(r); err != nil {
			return recovered, err
		}
		recovered = true
	}
	return recovered, nil
}

// ready makes sure files may move: the game is closed and no earlier install is left halfway.
func (c *Client) ready() error {
	if err := c.closed(); err != nil {
		return err
	}
	_, err := c.Recover()
	return err
}

func (c *Client) closed() error {
	running, err := c.running(c.Dir)
	if err != nil {
		return err
	}
	if running {
		return ErrGameRunning
	}
	return nil
}

// undo reverses r from wherever it stopped. Every step checks the disk first, so running it again after a crash finishes the job.
func (c *Client) undo(r record) error {
	r.Status = undoing
	if err := c.save(r); err != nil {
		return err
	}
	backup := c.backup(r.ID)
	removed := filepath.Join(backup, "undone")
	if err := os.MkdirAll(removed, 0o755); err != nil {
		return err
	}
	for _, f := range r.Added {
		// A folder of the same name that has not moved to the backup is still the user's own.
		i := slices.IndexFunc(r.Moved, func(m string) bool { return strings.EqualFold(m, f) })
		if i >= 0 && !exists(filepath.Join(backup, "AddOns", r.Moved[i])) {
			continue
		}
		from := filepath.Join(c.addons(), f)
		if !exists(from) {
			continue
		}
		if err := os.Rename(from, filepath.Join(removed, f)); err != nil {
			return err
		}
	}
	for _, f := range r.Moved {
		from := filepath.Join(backup, "AddOns", f)
		if !exists(from) {
			continue
		}
		if err := os.Rename(from, filepath.Join(c.addons(), f)); err != nil {
			return err
		}
	}
	if r.Restore {
		if err := c.restoreSettings(backup); err != nil {
			return fmt.Errorf("restore settings: %w", err)
		}
	}
	if err := writeJSON(c.statePath(), r.Previous); err != nil {
		return err
	}
	r.Status = undone
	return c.save(r)
}

// restoreSettings swaps in a copy of the backed up settings and keeps the current ones in the backup.
func (c *Client) restoreSettings(backup string) error {
	replaced := filepath.Join(backup, "WTF-replaced")
	if exists(replaced) && exists(c.settings()) {
		return nil
	}
	fresh := filepath.Join(backup, "WTF-copy")
	if err := os.RemoveAll(fresh); err != nil {
		return err
	}
	if err := os.CopyFS(fresh, os.DirFS(filepath.Join(backup, "WTF"))); err != nil {
		return err
	}
	if exists(c.settings()) {
		if err := os.Rename(c.settings(), replaced); err != nil {
			return err
		}
	}
	return os.Rename(fresh, c.settings())
}

func (c *Client) save(r record) error {
	return writeJSON(filepath.Join(c.backup(r.ID), "record.json"), r)
}

// records returns every install, oldest first.
func (c *Client) records() ([]record, error) {
	entries, err := os.ReadDir(filepath.Join(c.data(), "backups"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []record
	for _, e := range entries {
		var r record
		err := readJSON(filepath.Join(c.backup(e.Name()), "record.json"), &r)
		if errors.Is(err, fs.ErrNotExist) {
			// The backup was still being copied, so nothing had moved.
			continue
		}
		if err != nil {
			return nil, err
		}
		if r.ID != e.Name() {
			return nil, fmt.Errorf("backup %s holds the record of %q", e.Name(), r.ID)
		}
		out = append(out, r)
	}
	return out, nil
}

func (c *Client) last() (record, error) {
	records, err := c.records()
	if err != nil {
		return record{}, err
	}
	for _, r := range slices.Backward(records) {
		if r.Status == done {
			return r, nil
		}
	}
	return record{}, ErrNothingToUndo
}

func (c *Client) prune() error {
	records, err := c.records()
	if err != nil || len(records) <= keepBackups {
		return err
	}
	for _, r := range records[:len(records)-keepBackups] {
		if err := os.RemoveAll(c.backup(r.ID)); err != nil {
			return err
		}
	}
	return nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

// writeJSON replaces path in one step, so a crash leaves the old file or the new one.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
