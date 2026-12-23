package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrGameRunning means the game must be closed first: it writes its settings when it quits, over any put back before.
	ErrGameRunning = errors.New("the game is running")
	// ErrBusy means another window of this app is changing the same game.
	ErrBusy = errors.New("another window is changing this game")
	// ErrNothingToUndo means no change is left to undo.
	ErrNothingToUndo = errors.New("nothing to undo")
)

// Changes are kept for undoing until they are too old or take too much space, but never fewer than keepOps.
const (
	keepOps  = 5
	opsAge   = 30 * 24 * time.Hour
	opsBytes = 2 << 30
)

// lockWait is longer than most changes take.
const lockWait = 30 * time.Second

// Kind is what a change does.
type Kind string

const (
	KindInstall  Kind = "install"
	KindUpdate   Kind = "update"
	KindRemove   Kind = "remove"
	KindEnable   Kind = "enable"
	KindDisable  Kind = "disable"
	KindRollback Kind = "rollback"
	KindPack     Kind = "pack"
	KindAdopt    Kind = "adopt"
	KindRepair   Kind = "repair"

	// kindSettings puts settings files in place. It is journalled like the others but not part of the history, because the settings from before are in a snapshot.
	kindSettings Kind = "settings"
)

type status string

const (
	pending status = "pending" // The change has started; a crash leaves it so.
	done    status = "done"
	undoing status = "undoing"
	undone  status = "undone"
)

// move is one rename. Both paths are relative to the game directory, with slashes.
type move struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// record is the journal of one change, written before anything moves so that it can be undone from any point.
type record struct {
	Schema     int                   `json:"schema"`
	ID         string                `json:"id"`
	Time       time.Time             `json:"time"`
	Kind       Kind                  `json:"kind"`
	Label      string                `json:"label,omitempty"`
	Status     status                `json:"status"`
	Moves      []move                `json:"moves,omitempty"`
	Before     map[string]*Installed `json:"before,omitempty"` // Only the addons it touches; null where there was none.
	After      map[string]*Installed `json:"after,omitempty"`
	PackBefore *string               `json:"pack_before,omitempty"`
	PackAfter  *string               `json:"pack_after,omitempty"`
	Settings   string                `json:"settings,omitempty"` // The snapshot from before it.
	Restore    bool                  `json:"restore,omitempty"`  // Whether undoing it puts that snapshot back.
	Whole      bool                  `json:"whole,omitempty"`    // While undoing, whether it had been carried out whole and not interrupted.
}

// Entry is one change in the history.
type Entry struct {
	ID     string
	Time   time.Time
	Kind   Kind
	Label  string
	Undone bool
}

// Backups is where what changes replaced is kept.
func (c *Client) Backups() string { return filepath.Join(c.data(), "ops") }

func (c *Client) op(id string) string { return filepath.Join(c.Backups(), id) }

// opPath is a place in the change's own folder. Everything a change keeps is three levels deep there, which Purge relies on.
func opPath(id, area, owner, name string) string {
	return path.Join(dataPath, "ops", id, area, owner, name)
}

// Owners in opPath that are no addon. key never returns them.
const (
	ownerNone     = "%other"
	ownerSettings = "%wtf"
)

// newOp makes the folder of a new change. Without a record in it, Recover takes the folder for the rest of a crash and deletes it.
func (c *Client) newOp(kind Kind, label string) (record, error) {
	records, err := c.records()
	if err != nil {
		return record{}, err
	}
	now := c.now().UTC()
	// The order of changes must hold even when the clock was set back.
	if n := len(records); n > 0 && !now.After(records[n-1].Time) {
		now = records[n-1].Time.Add(1)
	}
	r := record{Schema: schema, ID: stamp(now), Time: now, Kind: kind, Label: label, Status: pending}
	return r, os.MkdirAll(c.op(r.ID), 0o755)
}

func stamp(t time.Time) string { return t.UTC().Format("20060102T150405.000000000") }

func (c *Client) save(r record) error {
	return c.writeJSON(filepath.Join(c.op(r.ID), "record.json"), r)
}

// commit carries out r, whose new files are already in its folder. A failure puts everything back.
func (c *Client) commit(r record) error {
	if err := c.save(r); err != nil {
		return errors.Join(err, c.removeAll(c.op(r.ID)))
	}
	if err := c.run(r); err != nil {
		return errors.Join(err, c.undo(r))
	}
	return nil
}

func (c *Client) run(r record) error {
	for _, m := range r.Moves {
		if err := c.move(c.path(m.From), c.path(m.To)); err != nil {
			return err
		}
	}
	if len(r.After) > 0 || r.PackAfter != nil {
		s, err := c.State()
		if err != nil {
			return err
		}
		s.set(r.After, r.PackAfter)
		if err := c.saveState(s); err != nil {
			return err
		}
	}
	r.Status = done
	return c.save(r)
}

// Undo reverses the latest change not yet undone, and puts the game's settings from before it back with restoreSettings. If only the settings cannot be put back, the change is undone all the same and the error says why; their snapshot stays.
func (c *Client) Undo(restoreSettings bool) error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := c.recover(); err != nil {
		return err
	}
	records, err := c.records()
	if err != nil {
		return err
	}
	for _, r := range slices.Backward(records) {
		if r.Status != done || r.Kind == kindSettings {
			continue
		}
		r.Restore = restoreSettings && r.Settings != ""
		if r.Restore {
			if _, err := c.findSnapshot(r.Settings); err != nil {
				return err
			}
			if err := c.closed(); err != nil {
				return err
			}
		}
		if slices.ContainsFunc(r.Moves, func(m move) bool { return within(m.From, settingsPath) }) {
			// Settings files the change took away come back over those written since.
			if _, _, err := c.snapshot(ReasonRestore, false); err != nil {
				return err
			}
		}
		return c.undo(r)
	}
	return ErrNothingToUndo
}

// undo reverses r from wherever it stopped. Every step checks the disk first, so running it again after a crash finishes the job.
func (c *Client) undo(r record) error {
	was := r
	if r.Status != undoing {
		r.Whole = r.Status == done
		// Only now is it plain which moves there are to take back. Later, an old folder put back looks like the new one that was there.
		r.Moves = slices.DeleteFunc(slices.Clone(r.Moves), func(m move) bool { return !c.happened(r, m) })
	}
	r.Status = undoing
	if err := c.save(r); err != nil && was.Status != pending {
		// A pending change is undone after a restart anyway, so on a full disk its folders can go back without this.
		return err
	}
	for i, m := range slices.Backward(r.Moves) {
		if err := c.reverse(r, m); err != nil {
			if was.Status == done {
				err = errors.Join(err, c.redo(was, r.Moves[i:]))
			}
			return err
		}
	}
	var unrestored error
	if r.Restore {
		// Trying again may fail in the same way, and must not block everything after.
		if err := c.restore(r.Settings, Part{Kind: PartAll}); err != nil && !errors.Is(err, ErrNoSettings) {
			unrestored = fmt.Errorf("the addons are back, but not the settings: %w", err)
		}
	}
	if len(r.Before) > 0 || r.PackBefore != nil {
		s, err := c.State()
		if err != nil {
			return err
		}
		before := map[string]*Installed{}
		for id, a := range r.Before {
			// A pin set since then stays, unless it was for the version that is going away.
			if cur, ok := s.Addons[id]; ok && a != nil && cur.Version == a.Version {
				kept := *a
				kept.Pin = cur.Pin
				a = &kept
			}
			before[id] = a
		}
		s.set(before, r.PackBefore)
		if err := c.saveState(s); err != nil {
			return err
		}
	}
	r.Status = undone
	return errors.Join(c.save(r), unrestored)
}

// redo carries out moves of r again after undoing r failed, so that r stays done and a lasting obstacle does not block other changes.
func (c *Client) redo(r record, moves []move) error {
	for _, m := range moves {
		if from, to := c.path(m.From), c.path(m.To); exists(from) && !exists(to) {
			if err := c.move(from, to); err != nil {
				return err
			}
		}
	}
	r.Restore = false
	return c.save(r)
}

// happened reports whether m was carried out and there is still something to take back.
func (c *Client) happened(r record, m move) bool {
	if !exists(c.path(m.To)) {
		return false
	}
	if !exists(c.path(m.From)) {
		return true
	}
	// With both there, either the move did not happen and something else is at to, or it did and something new has taken the old place. It did if only this change puts files at to.
	if within(m.To, dataPath+"/ops/"+r.ID) || within(m.To, originalsPath) {
		return true
	}
	// The same goes for an addon turned off, unless this change also moved something away from there, which may be back already.
	return r.Whole && within(m.To, dataPath) && !slices.ContainsFunc(r.Moves, func(o move) bool { return strings.EqualFold(o.From, m.To) })
}

// reverse takes back one move if it happened. Folders deleted or added by hand since then never make it fail, and nothing is deleted.
func (c *Client) reverse(r record, m move) error {
	from, to := c.path(m.From), c.path(m.To)
	if !c.happened(r, m) {
		return nil
	}
	if exists(from) {
		// A folder this app did not install goes where it would when an addon replaces it, if that is free.
		aside := ""
		if within(m.From, addonsPath) {
			aside = originalsPath + "/" + path.Base(m.From)
		}
		for n := 0; aside == "" || exists(c.path(aside)); n++ {
			aside = opPath(r.ID, "aside", strconv.Itoa(n), path.Base(m.From))
		}
		if err := c.move(from, c.path(aside)); err != nil {
			return err
		}
	}
	return c.move(to, from)
}

// Recover takes back a change that a crash interrupted, or finishes undoing one, and reports whether there was any.
func (c *Client) Recover() (bool, error) {
	if !exists(c.data()) {
		return false, nil
	}
	unlock, err := c.lock()
	if err != nil {
		return false, err
	}
	defer unlock()
	return c.recover()
}

func (c *Client) recover() (bool, error) {
	// Data of a newer version must be left alone, so this comes before anything is written.
	if _, err := c.State(); err != nil {
		return false, err
	}
	records, err := c.records()
	if err != nil {
		return false, err
	}
	c.sweep()
	recovered := false
	for _, r := range slices.Backward(records) {
		if r.Status == pending || r.Status == undoing {
			if r.Restore || r.Kind == kindSettings {
				if err := c.closed(); err != nil {
					return recovered, err
				}
			}
			if err := c.undo(r); err != nil {
				return recovered, err
			}
			recovered = true
		}
		if r.Kind == kindSettings {
			// Its files are in place or back, so what is left only costs space.
			_ = c.drop(r.ID)
		}
	}
	return recovered, nil
}

// sweep deletes what a crash left half written. It only saves space, so what cannot be deleted stays.
func (c *Client) sweep() {
	ops, _ := names(c.Backups())
	for _, id := range ops {
		if isDir(c.op(id)) && c.unstarted(id) {
			_ = c.removeAll(c.op(id))
		}
	}
	for _, dir := range []string{c.data(), c.snapshots(), c.Backups()} {
		files, _ := names(dir)
		for _, name := range files {
			if strings.HasPrefix(name, ".write-") || strings.HasPrefix(name, partial) {
				_ = c.removeAll(filepath.Join(dir, name))
			}
		}
	}
}

// unstarted reports whether a crash came before the change had a record. With anything but new files in its folder, the record was lost later and the rest may be the player's only copy.
func (c *Client) unstarted(id string) bool {
	entries, err := os.ReadDir(c.op(id))
	return err == nil && !slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return e.Name() != "new" && !strings.HasPrefix(e.Name(), ".write-") && !junk(e.Name())
	})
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

// drop deletes a change. Renamed first, a half deleted one is no change any more.
func (c *Client) drop(id string) error {
	gone := c.op(partial + id)
	if err := c.move(c.op(id), gone); err != nil {
		return err
	}
	return c.removeAll(gone)
}

// records returns every change, oldest first. One that cannot be read is moved out of the way.
func (c *Client) records() ([]record, error) {
	entries, err := os.ReadDir(c.Backups())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []record
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), partial) {
			continue
		}
		var r record
		err := readJSON(filepath.Join(c.op(e.Name()), "record.json"), &r)
		if errors.Is(err, fs.ErrNotExist) {
			// The change was still being prepared, so nothing had moved.
			continue
		}
		if err == nil && !r.valid(e.Name()) {
			err = errDamaged
		}
		if errors.Is(err, errDamaged) {
			to := filepath.Join(c.data(), "damaged", e.Name())
			for n := 1; exists(to); n++ {
				to = filepath.Join(c.data(), "damaged", e.Name()+"-"+strconv.Itoa(n))
			}
			err = c.move(c.op(e.Name()), to)
			if err == nil {
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// valid reports whether r is the record of the folder name and moves files only inside the game directory.
func (r record) valid(name string) bool {
	return r.ID == name && !slices.ContainsFunc(r.Moves, func(m move) bool { return !local(m.From) || !local(m.To) })
}

// History lists the changes still kept, newest first.
func (c *Client) History() ([]Entry, error) {
	records, err := c.records()
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, r := range slices.Backward(records) {
		if r.Kind != kindSettings && r.Status != pending {
			out = append(out, Entry{ID: r.ID, Time: r.Time, Kind: r.Kind, Label: r.Label, Undone: r.Status != done})
		}
	}
	return out, nil
}

// prune deletes changes past the limits. Everything older than a deleted one goes too, because undoing works backwards without gaps.
func (c *Client) prune() error {
	records, err := c.records()
	if err != nil {
		return err
	}
	var total int64
	drop := false
	kept := 0
	var errs []error
	for _, r := range slices.Backward(records) {
		kept++
		total += size(c.op(r.ID))
		drop = drop || kept > keepOps && (c.now().Sub(r.Time) > opsAge || total > opsBytes)
		if drop {
			errs = append(errs, c.drop(r.ID))
		}
	}
	return errors.Join(append(errs, c.pruneSnapshots())...)
}

// lock keeps out other changes, also those of a second window: to that one, a change under way looks like the rest of a crash. The system drops the lock when the app ends.
func (c *Client) lock() (unlock func(), err error) {
	c.mu.Lock()
	defer func() {
		if err != nil {
			c.mu.Unlock()
		}
	}()
	if err := os.MkdirAll(c.data(), 0o755); err != nil {
		return nil, err
	}
	for start := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		f, taken, err := lockFile(filepath.Join(c.data(), "lock"))
		if err != nil {
			return nil, err
		}
		if !taken {
			return func() { _ = f.Close(); c.mu.Unlock() }, nil
		}
		if time.Since(start) > lockWait {
			return nil, ErrBusy
		}
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
