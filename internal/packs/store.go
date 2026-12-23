package packs

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ErrNotFound means the store has no pack with that id.
var ErrNotFound = errors.New("the pack no longer exists")

// storeID is an id made by Save. The prefix keeps it apart from the ids of the built-in packs, and the pattern keeps it safe as a file name.
var storeID = regexp.MustCompile(`^my-[0-9a-f]{16}$`)

// Store keeps the player's packs, one file each, in Dir. Every change replaces or removes one file in one step, so a crash leaves the old pack or the new one. Changes to the same pack must not run at the same time, or the last one wins.
type Store struct {
	Dir string
}

// Skipped is a stored pack that could not be read. Its file is left alone; Delete removes it.
type Skipped struct {
	ID  string
	Err error
}

// List returns the packs by name, and those it could not read. Files the store did not name itself are ignored.
func (s Store) List() ([]Pack, []Skipped, error) {
	files, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("list packs: %w", err)
	}
	var packs []Pack
	var skipped []Skipped
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), Ext)
		if !ok || !storeID.MatchString(id) {
			continue
		}
		p, err := ReadFile(s.path(id))
		if err != nil {
			skipped = append(skipped, Skipped{ID: id, Err: err})
			continue
		}
		p.ID = id
		packs = append(packs, p)
	}
	slices.SortFunc(packs, func(a, b Pack) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return packs, skipped, nil
}

// Save stores the pack and returns it as stored. A pack without an ID is new and gets one; a pack with an ID replaces the stored one.
func (s Store) Save(p Pack) (Pack, error) {
	p, err := prepare(p)
	if err != nil {
		return Pack{}, err
	}
	if p.ID == "" {
		var b [8]byte
		_, _ = rand.Read(b[:]) // Never fails: it stops the program instead.
		p.ID = "my-" + hex.EncodeToString(b[:])
	}
	if !storeID.MatchString(p.ID) {
		return Pack{}, fmt.Errorf("%w: pack id %q", ErrInvalid, p.ID)
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return Pack{}, fmt.Errorf("save pack: %w", err)
	}
	if err := WriteFile(s.path(p.ID), p); err != nil {
		return Pack{}, err
	}
	return p, nil
}

// Rename changes the name of a stored pack.
func (s Store) Rename(id, name string) error {
	if !storeID.MatchString(id) {
		return ErrNotFound
	}
	p, err := ReadFile(s.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	p.Name = name
	return WriteFile(s.path(id), p)
}

// Delete removes a stored pack, readable or not.
func (s Store) Delete(id string) error {
	if !storeID.MatchString(id) {
		return ErrNotFound
	}
	err := os.Remove(s.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete pack: %w", err)
	}
	return nil
}

func (s Store) path(id string) string { return filepath.Join(s.Dir, id+Ext) }

// writeAtomic replaces path in one step, so a crash leaves the old file or the new one.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // Does nothing once renamed.
	_, err = f.Write(data)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	// Makes the rename itself survive a power cut. Windows cannot do this for a folder and the file is already whole, so a failure does not matter.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
