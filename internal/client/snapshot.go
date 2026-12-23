package client

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var (
	// ErrNoSnapshot means a settings backup does not exist any more.
	ErrNoSnapshot = errors.New("settings backup not found")
	// ErrNoSettings means there are no saved settings of the kind asked for.
	ErrNoSettings = errors.New("no saved settings found")
	// ErrLinked means settings would go through a link, which may lead out of the game.
	ErrLinked = errors.New("settings folder is a link")
)

// Reasons of the snapshots this package takes itself.
const (
	ReasonChange  = "change"  // Before addons changed.
	ReasonRestore = "restore" // Before settings were restored.
	ReasonCopy    = "copy"    // Before settings were copied to another character.
	ReasonImport  = "import"  // Read from an exported file.
)

// Snapshot is a dated copy of the game's settings.
type Snapshot struct {
	ID     string    `json:"id"`
	Time   time.Time `json:"time"`
	Reason string    `json:"reason,omitempty"`
	Bytes  int64     `json:"bytes"`
	Manual bool      `json:"manual,omitempty"` // Kept until deleted; the others are thinned out over time.
}

// snapshotFile is the file beside the copied settings.
type snapshotFile struct {
	Schema int `json:"schema"`
	Snapshot
	// Partial marks an import, which leaves files out. Restoring it adds and replaces files but deletes none.
	Partial bool `json:"partial,omitempty"`
}

// PartKind says which settings to restore.
type PartKind string

const (
	PartAll       PartKind = "all"
	PartAddon     PartKind = "addon"     // The saved variables of one addon, for all characters.
	PartCharacter PartKind = "character" // Everything of one character.
	PartBindings  PartKind = "bindings"
	PartMacros    PartKind = "macros"
	PartLayouts   PartKind = "layouts" // Of the game's own interface.
)

// Part is the settings to restore.
type Part struct {
	Kind      PartKind
	Addon     string // For PartAddon, a name from SettingsAddons.
	Character Character
}

// includes reports whether rel, a path in the WTF folder, is in the part.
func (p Part) includes(rel string) bool {
	base := strings.ToLower(path.Base(rel))
	switch p.Kind {
	case PartAll:
		return true
	case PartAddon:
		name := savedBy(rel)
		return name != "" && strings.EqualFold(name, p.Addon)
	case PartCharacter:
		return within(strings.ToLower(rel), strings.ToLower(p.Character.dir()))
	case PartBindings:
		return strings.HasPrefix(base, "bindings-")
	case PartMacros:
		return strings.HasPrefix(base, "macros-")
	case PartLayouts:
		return strings.HasPrefix(base, "layout-") || strings.HasPrefix(base, "edit-mode-cache")
	}
	return false
}

// partial starts the name of a snapshot still being written.
const partial = ".partial-"

func (c *Client) snapshots() string { return filepath.Join(c.data(), "settings") }

// snapshotDir holds the settings themselves.
func (c *Client) snapshotDir(id string) string {
	return filepath.Join(c.snapshots(), id, settingsPath)
}

// settingsFiles lists the files to copy in a WTF folder, as slash paths. It leaves out cache.md5, which the game compares with its server and which must never be put back, temporary files, which can grow without limit, and links.
func settingsFiles(dir string) ([]string, error) {
	if !exists(dir) {
		return nil, nil
	}
	var out []string
	err := fs.WalkDir(os.DirFS(dir), ".", func(rel string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			// The game may be open and replacing its files.
			return nil
		}
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && !isCacheMD5(rel) && !isTemporary(rel) && !junk(d.Name()) {
			out = append(out, rel)
		}
		return nil
	})
	return out, err
}

func isCacheMD5(rel string) bool  { return strings.EqualFold(path.Base(rel), "cache.md5") }
func isTemporary(rel string) bool { return strings.EqualFold(path.Ext(rel), ".tmp") }

// isConfig reports whether rel is the file with the settings of the computer, such as its graphics.
func isConfig(rel string) bool { return strings.EqualFold(rel, "Config.wtf") }

// Snapshots lists the settings backups, newest first.
func (c *Client) Snapshots() ([]Snapshot, error) {
	files, err := c.snapshotFiles()
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, f := range files {
		out = append(out, f.Snapshot)
	}
	return out, nil
}

// snapshotFiles reads the snapshots, newest first. What is no snapshot is passed over.
func (c *Client) snapshotFiles() ([]snapshotFile, error) {
	entries, err := names(c.snapshots())
	if err != nil {
		return nil, err
	}
	var out []snapshotFile
	for _, name := range entries {
		var s snapshotFile
		if err := readJSON(filepath.Join(c.snapshots(), name, "snapshot.json"), &s); err == nil && s.ID == name {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b snapshotFile) int { return strings.Compare(b.ID, a.ID) })
	return out, nil
}

func (c *Client) findSnapshot(id string) (snapshotFile, error) {
	all, err := c.snapshotFiles()
	if err != nil {
		return snapshotFile{}, err
	}
	for _, s := range all {
		if s.ID == id {
			return s, nil
		}
	}
	return snapshotFile{}, fmt.Errorf("%w: %s", ErrNoSnapshot, id)
}

// TakeSnapshot copies the game's settings. If the newest snapshot already holds the same, or there are no settings, it takes none and reports so; a manual request then marks that snapshot as manual, so that it is kept.
func (c *Client) TakeSnapshot(reason string, manual bool) (s Snapshot, taken bool, err error) {
	unlock, err := c.lock()
	if err != nil {
		return Snapshot{}, false, err
	}
	defer unlock()
	if _, err := c.recover(); err != nil {
		return Snapshot{}, false, err
	}
	s, taken, err = c.snapshot(reason, manual)
	if err == nil {
		// Old snapshots only cost space.
		_ = c.pruneSnapshots()
	}
	return s, taken, err
}

func (c *Client) snapshot(reason string, manual bool) (Snapshot, bool, error) {
	files, err := settingsFiles(c.settings())
	if err != nil || len(files) == 0 {
		return Snapshot{}, false, err
	}
	all, err := c.snapshotFiles()
	if err != nil {
		return Snapshot{}, false, err
	}
	if len(all) > 0 && !all[0].Partial && c.unchanged(files, all[0].ID) {
		newest := all[0]
		if manual && !newest.Manual {
			newest.Manual, newest.Reason = true, reason
			err = c.writeJSON(filepath.Join(c.snapshots(), newest.ID, "snapshot.json"), newest)
		}
		return newest.Snapshot, false, err
	}
	s, err := c.writeSnapshot(snapshotFile{Snapshot: Snapshot{Reason: reason, Manual: manual}}, func(dir string) (int64, error) {
		var total int64
		for _, rel := range files {
			n, err := c.copyFile(filepath.Join(c.settings(), filepath.FromSlash(rel)), filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return 0, err
			}
			total += n
		}
		return total, nil
	})
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("back up settings: %w", err)
	}
	return s, true, nil
}

// unchanged reports whether the snapshot id holds exactly files, as they are in the game now.
func (c *Client) unchanged(files []string, id string) bool {
	old, err := settingsFiles(c.snapshotDir(id))
	if err != nil || !slices.Equal(files, old) {
		return false
	}
	for _, rel := range files {
		if !sameFile(filepath.Join(c.settings(), filepath.FromSlash(rel)), filepath.Join(c.snapshotDir(id), filepath.FromSlash(rel))) {
			return false
		}
	}
	return true
}

// writeSnapshot makes a snapshot of what fill puts into the folder it is given. The snapshot appears only once it is complete.
func (c *Client) writeSnapshot(s snapshotFile, fill func(dir string) (int64, error)) (Snapshot, error) {
	all, err := c.snapshotFiles()
	if err != nil {
		return Snapshot{}, err
	}
	now := c.now().UTC()
	if len(all) > 0 && !now.After(all[0].Time) {
		now = all[0].Time.Add(1)
	}
	s.Schema, s.ID, s.Time = schema, stamp(now), now
	tmp := filepath.Join(c.snapshots(), partial+s.ID)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return Snapshot{}, err
	}
	s.Bytes, err = fill(filepath.Join(tmp, settingsPath))
	if err == nil {
		err = c.writeJSON(filepath.Join(tmp, "snapshot.json"), s)
	}
	if err == nil {
		err = c.move(tmp, filepath.Join(c.snapshots(), s.ID))
	}
	if err != nil {
		return Snapshot{}, errors.Join(err, c.removeAll(tmp))
	}
	return s.Snapshot, nil
}

// RestoreSnapshot puts part of a snapshot back as it was then, after a snapshot of the current settings. The game must be closed. It never touches cache.md5.
func (c *Client) RestoreSnapshot(id string, part Part) error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := c.recover(); err != nil {
		return err
	}
	if err := c.closed(); err != nil {
		return err
	}
	if err := c.restore(id, part); err != nil {
		return err
	}
	_ = c.pruneSnapshots()
	return nil
}

func (c *Client) restore(id string, part Part) error {
	s, err := c.findSnapshot(id)
	if err != nil {
		return err
	}
	files, err := settingsFiles(c.snapshotDir(id))
	if err != nil {
		return err
	}
	put := map[string]string{}
	hasConfig := false
	for _, rel := range files {
		if part.includes(rel) {
			put[rel] = filepath.Join(c.snapshotDir(id), filepath.FromSlash(rel))
			hasConfig = hasConfig || isConfig(rel)
		}
	}
	if len(put) == 0 {
		return ErrNoSettings
	}
	return c.replaceSettings(ReasonRestore, put, func(rel string) bool {
		return !s.Partial && part.includes(rel) && (hasConfig || !isConfig(rel))
	})
}

// replaceSettings takes a snapshot, then puts files in place, by path in the WTF folder, and takes away those that remove names and files does not. It is one journalled step: a crash leaves all of it or nothing.
func (c *Client) replaceSettings(reason string, files map[string]string, remove func(rel string) bool) error {
	if _, _, err := c.snapshot(reason, false); err != nil {
		return err
	}
	list, err := settingsFiles(c.settings())
	if err != nil {
		return err
	}
	current := map[string]string{}
	for _, rel := range list {
		current[strings.ToLower(rel)] = rel
	}
	r, err := c.newOp(kindSettings, reason)
	if err != nil {
		return err
	}
	err = func() error {
		for rel, from := range files {
			old, had := current[strings.ToLower(rel)]
			delete(current, strings.ToLower(rel))
			if had && sameFile(from, filepath.Join(c.settings(), filepath.FromSlash(old))) {
				continue
			}
			if link := c.linked(rel); link != "" {
				return fmt.Errorf("%w: %s", ErrLinked, link)
			}
			staged := opPath(r.ID, "new", ownerSettings, rel)
			if _, err := c.copyFile(from, c.path(staged)); err != nil {
				return err
			}
			if had {
				r.Moves = append(r.Moves, move{settingsPath + "/" + old, opPath(r.ID, "old", ownerSettings, old)})
			}
			r.Moves = append(r.Moves, move{staged, settingsPath + "/" + rel})
		}
		for _, rel := range current {
			if remove(rel) {
				r.Moves = append(r.Moves, move{settingsPath + "/" + rel, opPath(r.ID, "old", ownerSettings, rel)})
			}
		}
		return nil
	}()
	if err != nil || len(r.Moves) == 0 {
		return errors.Join(err, c.removeAll(c.op(r.ID)))
	}
	if err := c.commit(r); err != nil {
		return err
	}
	// The next Recover deletes it if this fails.
	_ = c.drop(r.ID)
	return nil
}

// linked returns the first link on the way to rel in the WTF folder, or nothing. Snapshots leave links out, so nothing may be put behind or over one either.
func (c *Client) linked(rel string) string {
	for i := range rel + "/" {
		if i < len(rel) && rel[i] != '/' {
			continue
		}
		// Windows calls its folder links irregular files.
		info, err := os.Lstat(filepath.Join(c.settings(), filepath.FromSlash(rel[:i])))
		if err == nil && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return settingsPath + "/" + rel[:i]
		}
	}
	return ""
}

// DeleteSnapshot deletes a settings backup.
func (c *Client) DeleteSnapshot(id string) error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := c.State(); err != nil {
		return err
	}
	if _, err := c.findSnapshot(id); err != nil {
		return err
	}
	return c.dropSnapshot(id)
}

func (c *Client) dropSnapshot(id string) error {
	// Renamed first, a half deleted one is no snapshot any more.
	gone := filepath.Join(c.snapshots(), partial+id)
	if err := c.removeAll(gone); err != nil {
		return err
	}
	if err := c.move(filepath.Join(c.snapshots(), id), gone); err != nil {
		return err
	}
	return c.removeAll(gone)
}

// pruneSnapshots thins out automatic snapshots: all from the last day, then one a day for a week, then one a week for a month. The newest and those the latest changes can go back to always stay.
func (c *Client) pruneSnapshots() error {
	all, err := c.snapshotFiles()
	if err != nil {
		return err
	}
	records, err := c.records()
	if err != nil {
		return err
	}
	needed := map[string]bool{}
	live := 0
	for _, r := range slices.Backward(records) {
		if r.Kind == kindSettings || r.Status == undone {
			continue
		}
		if live++; live <= keepOps {
			needed[r.Settings] = true
		}
	}
	covered := map[string]bool{}
	for i, s := range all {
		if s.Manual {
			continue
		}
		var period string
		switch age := c.now().Sub(s.Time); {
		case age < 24*time.Hour:
			continue
		case age < 7*24*time.Hour:
			period = s.Time.Local().Format(time.DateOnly)
		case age < 31*24*time.Hour:
			year, week := s.Time.Local().ISOWeek()
			period = fmt.Sprintf("%d week %d", year, week)
		}
		stays := i == 0 || needed[s.ID] || period != "" && !covered[period]
		covered[period] = true
		if !stays {
			if err := c.dropSnapshot(s.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// ExportSettings writes a snapshot to a zip file at path, without the settings of the computer. The file holds account and character names.
func (c *Client) ExportSettings(id, path string) (err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.findSnapshot(id); err != nil {
		return err
	}
	files, err := settingsFiles(c.snapshotDir(id))
	if err != nil {
		return err
	}
	files = slices.DeleteFunc(files, isConfig)
	if len(files) == 0 {
		return ErrNoSettings
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".export-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	z := zip.NewWriter(f)
	for _, rel := range files {
		if err := addToZip(z, filepath.Join(c.snapshotDir(id), filepath.FromSlash(rel)), settingsPath+"/"+rel); err != nil {
			return errors.Join(err, f.Close())
		}
	}
	if err := errors.Join(z.Close(), f.Sync(), f.Close()); err != nil {
		return err
	}
	return rename(f.Name(), path)
}

func addToZip(z *zip.Writer, from, name string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: info.ModTime()})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, in)
	return err
}

// ImportSettings makes a manual snapshot of an exported zip file and changes nothing in the game. The file must be the player's own: saved variables are code the game runs.
func (c *Client) ImportSettings(path string) (Snapshot, error) {
	unlock, err := c.lock()
	if err != nil {
		return Snapshot{}, err
	}
	defer unlock()
	if _, err := c.recover(); err != nil {
		return Snapshot{}, err
	}
	z, err := openZip(path)
	if err != nil {
		return Snapshot{}, err
	}
	defer z.Close()
	return c.writeSnapshot(snapshotFile{Snapshot: Snapshot{Reason: ReasonImport, Manual: true}, Partial: true}, func(dir string) (int64, error) {
		var total int64
		for _, f := range z.File {
			rel, ok := strings.CutPrefix(f.Name, settingsPath+"/")
			// Everything but Config.wtf is below Account.
			if !ok || !within(rel, "Account") || !f.Mode().IsRegular() || isCacheMD5(rel) || isTemporary(rel) || program(rel) != "" {
				continue
			}
			n, err := c.extractFile(f, filepath.Join(dir, filepath.FromSlash(rel)), maxBytes-total)
			if err != nil {
				return 0, err
			}
			total += n
		}
		if !exists(dir) {
			return 0, ErrNoSettings
		}
		return total, nil
	})
}
