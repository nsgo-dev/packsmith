package client

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var (
	// ErrFolderTaken means two addons bring a folder of the same name.
	ErrFolderTaken = errors.New("folder belongs to another addon")
	// ErrNotFound means a folder is no longer in the game.
	ErrNotFound = errors.New("folder not found in the game")
)

// originalsPath keeps the folders this app did not install but replaced. They are never pruned.
const originalsPath = dataPath + "/originals"

// Item is a downloaded addon to install or update.
type Item struct {
	ID, Name, Version string
	Published         time.Time
	SHA256            string // Archive's, as already checked.
	Archive           string // The zip file on disk.
	Repo              string
	Origin            Origin   // OriginRelease when empty.
	Packs             []string // Added to the packs the addon already belongs to.
}

// Adoption makes this app manage folders that are already in the game.
type Adoption struct {
	ID, Name, Repo, Version string
	Folders                 []string
}

// Change is one step in the history. It touches only the addons it names.
type Change struct {
	Kind    Kind
	Label   string // What the history shows.
	Put     []Item // An installed addon keeps its pin and stays off if it is off.
	Remove  []string
	Enable  []string // May name addons also in Put.
	Disable []string
	Adopt   []Adoption
	Pack    *string // The new active pack, unless nil.
	// RemoveSettings also takes away the saved settings of the addons in Remove. The game must be closed.
	RemoveSettings bool
}

// Result is what a change did, as folder names.
type Result struct {
	ID                    string
	New, Updated, Removed []string // In the game's addon folder.
	Skipped               []string // Programs left out of the archives.
}

// Apply carries out a change or, if it fails, changes nothing. Folders it replaces and the game's settings are kept for Undo.
// The game may be open: it reads the new addons when its interface reloads.
func (c *Client) Apply(ch Change) (Result, error) {
	unlock, err := c.lock()
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	if _, err := c.recover(); err != nil {
		return Result{}, err
	}
	state, err := c.State()
	if err != nil {
		return Result{}, err
	}
	if ch.RemoveSettings {
		if err := c.closed(); err != nil {
			return Result{}, err
		}
	}
	r, err := c.newOp(ch.Kind, ch.Label)
	if err != nil {
		return Result{}, err
	}
	res := Result{ID: r.ID}
	err = c.plan(&r, &res, ch, state)
	if err == nil && len(r.Moves) > 0 {
		var s Snapshot
		s, _, err = c.snapshot(ReasonChange, false)
		r.Settings = s.ID
	}
	if err != nil || len(r.After) == 0 && r.PackAfter == nil {
		return Result{}, errors.Join(err, c.removeAll(c.op(r.ID)))
	}
	if err := c.commit(r); err != nil {
		return Result{}, err
	}
	// What is left over only costs space, so failing to delete it does not fail the change.
	for id := range r.After {
		_ = os.Remove(c.path(home(id, true)))
	}
	_ = c.prune()
	return res, nil
}

// plan unpacks the new addons into the folder of r and fills in what r moves and records.
func (c *Client) plan(r *record, res *Result, ch Change, state State) error {
	after := maps.Clone(state.Addons)
	staged := map[string]bool{}
	r.Before, r.After = map[string]*Installed{}, map[string]*Installed{}
	touch := func(id string) error {
		if strings.Trim(id, ".") == "" {
			return fmt.Errorf("invalid addon id %q", id)
		}
		if _, ok := r.Before[id]; ok {
			return fmt.Errorf("%s is in the change twice", id)
		}
		r.Before[id] = nil
		if a, ok := state.Addons[id]; ok {
			r.Before[id] = &a
		}
		return nil
	}
	inGame, err := names(c.addons())
	if err != nil {
		return err
	}

	for _, id := range ch.Remove {
		if _, ok := state.Addons[id]; !ok {
			return fmt.Errorf("%w: %s", ErrNotManaged, id)
		}
		if err := touch(id); err != nil {
			return err
		}
		delete(after, id)
	}
	for _, a := range ch.Adopt {
		if err := touch(a.ID); err != nil {
			return err
		}
		if _, ok := state.Addons[a.ID]; ok {
			return fmt.Errorf("%s is already managed", a.ID)
		}
		in := Installed{Name: a.Name, Version: a.Version, Repo: a.Repo, Origin: OriginAdopted}
		for _, f := range a.Folders {
			// Folders deleted since the scan do not matter as long as some are left.
			if real, ok := inGame[strings.ToLower(f)]; ok {
				in.Folders = append(in.Folders, real)
			}
		}
		if len(in.Folders) == 0 {
			return fmt.Errorf("%w: %s", ErrNotFound, strings.Join(a.Folders, ", "))
		}
		after[a.ID] = in
	}
	for _, it := range ch.Put {
		if err := touch(it.ID); err != nil {
			return err
		}
		dir := filepath.Join(c.op(r.ID), "new", key(it.ID))
		in, err := c.extract(it.Archive, dir)
		if err != nil {
			return fmt.Errorf("%s: %w", cmp.Or(it.Name, it.ID), err)
		}
		res.Skipped = append(res.Skipped, in.Skipped...)
		old := state.Addons[it.ID]
		now := Installed{Name: it.Name, Version: it.Version, Published: it.Published, SHA256: it.SHA256, Origin: it.Origin, Repo: it.Repo, Packs: slices.Clone(old.Packs), Disabled: old.Disabled, Pin: old.Pin, Digests: map[string]string{}}
		if now.Origin == "" {
			now.Origin = OriginRelease
		}
		for _, p := range it.Packs {
			if !slices.Contains(now.Packs, p) {
				now.Packs = append(now.Packs, p)
			}
		}
		for _, f := range in.Folders {
			now.Folders = append(now.Folders, f.Name)
			if now.Digests[f.Name], err = digest(filepath.Join(dir, f.Name)); err != nil {
				return err
			}
		}
		after[it.ID] = now
		staged[it.ID] = true
	}
	for i, id := range slices.Concat(ch.Enable, ch.Disable) {
		a, ok := after[id]
		if !ok {
			return fmt.Errorf("%w: %s", ErrNotManaged, id)
		}
		off := i >= len(ch.Enable)
		if a.Disabled == off {
			continue
		}
		if _, ok := r.Before[id]; !ok {
			if err := touch(id); err != nil {
				return err
			}
		}
		a.Disabled = off
		after[id] = a
	}
	if err := unshared(after); err != nil {
		return err
	}
	for id := range r.Before {
		r.After[id] = nil
		if a, ok := after[id]; ok {
			r.After[id] = &a
		}
	}
	if ch.Pack != nil {
		r.PackBefore, r.PackAfter = &state.ActivePack, ch.Pack
	}
	if err := c.planMoves(r, staged); err != nil {
		return err
	}
	if ch.RemoveSettings {
		if err := c.planSettings(r, ch.Remove); err != nil {
			return err
		}
	}
	res.count(r.Moves, inGame)
	return nil
}

// unshared checks that no folder comes with two addons.
func unshared(addons map[string]Installed) error {
	owner := map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(addons)) {
		for _, f := range addons[id].Folders {
			low := strings.ToLower(f)
			if other, ok := owner[low]; ok {
				return fmt.Errorf("%w: %s comes with both %s and %s", ErrFolderTaken, f, cmp.Or(addons[other].Name, other), cmp.Or(addons[id].Name, id))
			}
			owner[low] = id
		}
	}
	return nil
}

// planMoves lists the renames between the addons before and after r. Old folders leave first. Folders that are not on disk are left out, so deleting one by hand blocks nothing.
func (c *Client) planMoves(r *record, staged map[string]bool) error {
	var out, in []move
	kept := map[string]bool{} // Folders already bound for originals.
	// Folders that leave with one addon may be brought by another one, or stay for it.
	brought, adopted := map[string]bool{}, map[string]bool{}
	for id, now := range r.After {
		if now == nil {
			continue
		}
		for _, f := range now.Folders {
			if staged[id] {
				brought[strings.ToLower(f)] = true
			} else if r.Before[id] == nil {
				adopted[strings.ToLower(f)] = true
			}
		}
	}
	// keep is where a folder this app did not install goes when it is replaced.
	keep := func(folder, owner string) string {
		original := originalsPath + "/" + folder
		if low := strings.ToLower(folder); !kept[low] && !exists(c.path(original)) {
			kept[low] = true
			return original
		}
		return opPath(r.ID, "old", owner, folder)
	}
	for _, id := range slices.Sorted(maps.Keys(r.Before)) {
		was, now := r.Before[id], r.After[id]
		if was == nil && !staged[id] {
			// An adopted addon is in the game, also when the same change turns it off.
			in := *now
			in.Disabled = false
			was = &in
		}
		if was != nil {
			from := home(id, was.Disabled)
			present, err := names(c.path(from))
			if err != nil {
				return err
			}
			for _, f := range was.Folders {
				real, ok := present[strings.ToLower(f)]
				if !ok {
					continue
				}
				low := strings.ToLower(f)
				switch {
				case now == nil && !was.Disabled && adopted[low]:
				case was.Origin == OriginAdopted && (staged[id] || now == nil && brought[low]):
					out = append(out, move{from + "/" + real, keep(real, key(id))})
				case staged[id] || now == nil:
					out = append(out, move{from + "/" + real, opPath(r.ID, "old", key(id), real)})
				case was.Disabled != now.Disabled:
					in = append(in, move{from + "/" + real, home(id, now.Disabled) + "/" + real})
				}
			}
		}
		if staged[id] {
			for _, f := range now.Folders {
				in = append(in, move{opPath(r.ID, "new", key(id), f), home(id, now.Disabled) + "/" + f})
			}
		}
	}
	leaves := map[string]bool{}
	for _, m := range slices.Concat(out, in) {
		leaves[strings.ToLower(m.From)] = true
	}
	for _, m := range in {
		dir, folder := path.Split(m.To)
		present, err := names(c.path(dir))
		if err != nil {
			return err
		}
		real, ok := present[strings.ToLower(folder)]
		if !ok || leaves[strings.ToLower(m.To)] {
			continue
		}
		to := opPath(r.ID, "old", ownerNone, real)
		if within(m.To, addonsPath) {
			to = keep(real, ownerNone)
		}
		out = append(out, move{dir + real, to})
	}
	r.Moves = append(out, in...)
	return nil
}

// planSettings takes the saved settings of the addons ids away.
func (c *Client) planSettings(r *record, ids []string) error {
	files, err := settingsFiles(c.settings())
	if err != nil {
		return err
	}
	for _, rel := range files {
		for _, id := range ids {
			if a := r.Before[id]; a != nil && containsFold(a.Folders, savedBy(rel)) {
				r.Moves = append(r.Moves, move{settingsPath + "/" + rel, opPath(r.ID, "old", ownerSettings, rel)})
			}
		}
	}
	return nil
}

// count sorts the folders that moves brings into or takes out of the game, which held inGame before.
func (res *Result) count(moves []move, inGame map[string]string) {
	arrived := map[string]bool{}
	for _, m := range moves {
		if folder := path.Base(m.To); within(m.To, addonsPath) {
			arrived[strings.ToLower(folder)] = true
			if _, ok := inGame[strings.ToLower(folder)]; ok {
				res.Updated = append(res.Updated, folder)
			} else {
				res.New = append(res.New, folder)
			}
		}
	}
	for _, m := range moves {
		if folder := path.Base(m.From); within(m.From, addonsPath) && !arrived[strings.ToLower(folder)] {
			res.Removed = append(res.Removed, folder)
		}
	}
	slices.Sort(res.New)
	slices.Sort(res.Updated)
	slices.Sort(res.Removed)
}
