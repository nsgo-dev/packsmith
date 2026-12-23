package client

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
)

// Purge deletes addon folders for good: from the game, from the disabled and original ones and from everything kept for undoing, so that no later step brings them back. It cannot be undone. Names match in any case, and names that are nowhere are fine.
func (c *Client) Purge(folders []string) error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := c.recover(); err != nil {
		return err
	}
	// The game's folder comes last, so after a crash the folder is still found there and purging it again finishes the job. Until then nothing brings it back.
	var errs []error
	kept := os.DirFS(c.data())
	for _, pattern := range []string{"ops/*/*/*/*", "damaged/*/*/*/*", "originals/*", "disabled/*/*"} {
		found, err := fs.Glob(kept, pattern)
		errs = append(errs, err)
		for _, rel := range found {
			if containsFold(folders, path.Base(rel)) {
				errs = append(errs, c.removeAll(filepath.Join(c.data(), filepath.FromSlash(rel))))
			}
		}
	}
	errs = append(errs, c.forget(folders))
	inGame, err := names(c.addons())
	errs = append(errs, err)
	for _, name := range inGame {
		if containsFold(folders, name) {
			errs = append(errs, c.removeAll(c.AddonDir(name)))
		}
	}
	return errors.Join(errs...)
}

// forget drops folders from the state and from every recorded change.
func (c *Client) forget(folders []string) error {
	s, err := c.State()
	if err != nil {
		return err
	}
	changed := false
	for id, a := range s.Addons {
		if left := without(&a, folders); left != &a {
			changed = true
			s.set(map[string]*Installed{id: left}, nil)
		}
	}
	if changed {
		if err := c.saveState(s); err != nil {
			return err
		}
	}
	records, err := c.records()
	if err != nil {
		return err
	}
	for _, r := range records {
		changed := false
		r.Moves = slices.DeleteFunc(r.Moves, func(m move) bool {
			purged := !within(m.From, settingsPath) && !within(m.To, settingsPath) && (containsFold(folders, path.Base(m.From)) || containsFold(folders, path.Base(m.To)))
			changed = changed || purged
			return purged
		})
		for _, addons := range []map[string]*Installed{r.Before, r.After} {
			for id, a := range addons {
				if left := without(a, folders); left != a {
					addons[id] = left
					changed = true
				}
			}
		}
		if !changed {
			continue
		}
		for id := range maps.Clone(r.Before) {
			if r.Before[id] == nil && r.After[id] == nil {
				delete(r.Before, id)
				delete(r.After, id)
			}
		}
		if len(r.Moves) == 0 && len(r.Before) == 0 && r.PackAfter == nil {
			// Nothing is left of it to show or undo.
			err = c.drop(r.ID)
		} else {
			err = c.save(r)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// without returns a itself if it has none of folders, a copy lacking them, or nil if none is left.
func without(a *Installed, folders []string) *Installed {
	if a == nil || !slices.ContainsFunc(a.Folders, func(f string) bool { return containsFold(folders, f) }) {
		return a
	}
	left := *a
	left.Folders = nil
	for _, f := range a.Folders {
		if !containsFold(folders, f) {
			left.Folders = append(left.Folders, f)
		}
	}
	if len(left.Folders) == 0 {
		return nil
	}
	left.Digests = maps.Clone(a.Digests)
	maps.DeleteFunc(left.Digests, func(f string, _ string) bool { return containsFold(folders, f) })
	return &left
}
