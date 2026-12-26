package client

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// maxSettingsFile is more than any addon has a use for; the game takes minutes to load such a file or fails.
const maxSettingsFile = 1 << 30

// ProblemKind is what is wrong with an addon or a settings file.
type ProblemKind string

const (
	ProblemMissing    ProblemKind = "missing"    // A folder of a managed addon is gone.
	ProblemChanged    ProblemKind = "changed"    // Files of a managed addon are not those that were installed.
	ProblemNested     ProblemKind = "nested"     // The addon is one folder too deep. Detail lists the folders inside. FixFolder repairs it.
	ProblemBranch     ProblemKind = "branch"     // The folder has a GitHub name such as Name-main. Detail is the right one. FixFolder repairs it.
	ProblemVersion    ProblemKind = "version"    // The addon declares no support for this version of the game.
	ProblemDependency ProblemKind = "dependency" // A folder it needs, in Detail, is not in the game.
	ProblemTemporary  ProblemKind = "temporary"  // A leftover temporary settings file; Detail is its path in the game directory.
	ProblemHuge       ProblemKind = "huge"       // A settings file over 1 GB; Detail is its path in the game directory.
)

// Problem is one finding of Health.
type Problem struct {
	Kind   ProblemKind
	Addon  string // The id of a managed addon, or empty.
	Folder string
	Detail string
	Bytes  int64 // Of a settings file.
}

// ErrFolderExists means the name a folder should get is already in use.
var ErrFolderExists = errors.New("a folder of that name already exists")

// Health looks for reasons why addons do not work. It reads every file of the managed addons.
func (c *Client) Health() ([]Problem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.State()
	if err != nil {
		return nil, err
	}
	tocs, err := c.readAddons()
	if err != nil {
		return nil, err
	}
	var out []Problem
	owner := map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(s.Addons)) {
		a := s.Addons[id]
		found, err := c.checkFiles(id, a)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
		if a.Disabled {
			continue
		}
		read, supported := "", false
		for name, t := range tocs {
			if containsFold(a.Folders, name) {
				owner[name] = id
				supported = supported || t.supports(c.Game)
				if read == "" || name < read {
					read = name
				}
			}
		}
		if read != "" && !supported {
			out = append(out, Problem{Kind: ProblemVersion, Addon: id, Folder: read})
		}
	}
	for _, f := range group(unmanaged(tocs, s), c.Game) {
		if !f.Supported {
			out = append(out, Problem{Kind: ProblemVersion, Folder: f.Name})
		}
	}

	folders, err := c.Folders()
	if err != nil {
		return nil, err
	}
	reported := map[string]bool{}
	for _, name := range folders {
		t, ok := tocs[name]
		if !ok {
			if p, ok := c.misplaced(name); ok && !managedFolder(s, name) {
				out = append(out, p)
			}
			continue
		}
		for _, d := range t.Requires {
			// One line per addon is enough when several of its modules need the same.
			who := owner[name]
			if who == "" {
				who = family(name)
			}
			once := who + "/" + strings.ToLower(d)
			if !ofGame(d) && !containsFold(folders, d) && !reported[once] {
				reported[once] = true
				out = append(out, Problem{Kind: ProblemDependency, Addon: owner[name], Folder: name, Detail: d})
			}
		}
	}
	files, err := c.checkSettings()
	return append(out, files...), err
}

func managedFolder(s State, name string) bool {
	for _, a := range s.Addons {
		if containsFold(a.Folders, name) {
			return true
		}
	}
	return false
}

// checkFiles compares the folders of a managed addon with what was installed.
func (c *Client) checkFiles(id string, a Installed) ([]Problem, error) {
	dir := c.path(home(id, a.Disabled))
	present, err := names(dir)
	if err != nil {
		return nil, err
	}
	var out []Problem
	for _, f := range a.Folders {
		real, ok := present[strings.ToLower(f)]
		if !ok {
			out = append(out, Problem{Kind: ProblemMissing, Addon: id, Folder: f})
			continue
		}
		if a.Digests[f] == "" {
			continue
		}
		// Files that cannot be read are not as they were installed either.
		if d, err := digest(filepath.Join(dir, real)); err != nil || d != a.Digests[f] {
			out = append(out, Problem{Kind: ProblemChanged, Addon: id, Folder: f})
		}
	}
	return out, nil
}

// misplaced recognises a folder without its own .toc file that was unpacked by hand one level too deep, or from a copy of a repository.
func (c *Client) misplaced(folder string) (Problem, bool) {
	fsys := os.DirFS(c.addons())
	own, err := stems(fsys, folder)
	if err != nil {
		return Problem{}, false
	}
	if name := addonName(folder, own); name != "" {
		return Problem{Kind: ProblemBranch, Folder: folder, Detail: name}, true
	}
	inner := innerAddons(fsys, folder)
	if len(inner) == 0 {
		return Problem{}, false
	}
	return Problem{Kind: ProblemNested, Folder: folder, Detail: strings.Join(inner, ", ")}, true
}

// innerAddons lists the addon folders directly in folder.
func innerAddons(fsys fs.FS, folder string) []string {
	entries, err := fs.ReadDir(fsys, folder)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if s, err := stems(fsys, path.Join(folder, e.Name())); err == nil && addonName(e.Name(), s) == e.Name() {
			out = append(out, e.Name())
		}
	}
	return out
}

func (c *Client) checkSettings() ([]Problem, error) {
	if !exists(c.settings()) {
		return nil, nil
	}
	var out []Problem
	err := fs.WalkDir(os.DirFS(c.settings()), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			// The game may be open and replacing its files.
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		p := Problem{Detail: settingsPath + "/" + rel, Bytes: info.Size()}
		switch {
		case isTemporary(rel):
			p.Kind = ProblemTemporary
		case info.Size() > maxSettingsFile:
			p.Kind = ProblemHuge
		default:
			return nil
		}
		out = append(out, p)
		return nil
	})
	return out, err
}

// FixFolder repairs a ProblemNested or ProblemBranch, which can be undone. What it finds in the folder now decides, not p.
func (c *Client) FixFolder(p Problem) error {
	if p.Kind != ProblemNested && p.Kind != ProblemBranch {
		return fmt.Errorf("a folder cannot fix the problem %q", p.Kind)
	}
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
	present, err := names(c.addons())
	if err != nil {
		return err
	}
	folder, ok := present[strings.ToLower(p.Folder)]
	if !ok || p.Folder == "" {
		return fmt.Errorf("%w: %s", ErrNotFound, p.Folder)
	}
	if managedFolder(s, folder) {
		return fmt.Errorf("%w: %s", ErrFolderTaken, folder)
	}
	found, ok := c.misplaced(folder)
	if !ok {
		return nil
	}
	r, err := c.newOp(KindRepair, folder)
	if err != nil {
		return err
	}
	if err := c.planFix(&r, found, present); err != nil {
		return errors.Join(err, c.removeAll(c.op(r.ID)))
	}
	if err := c.commit(r); err != nil {
		return err
	}
	_ = c.prune()
	return nil
}

func (c *Client) planFix(r *record, p Problem, present map[string]string) error {
	from := addonsPath + "/" + p.Folder
	free := func(name string) error {
		if _, taken := present[strings.ToLower(name)]; taken && !strings.EqualFold(name, p.Folder) {
			return fmt.Errorf("%w: %s", ErrFolderExists, name)
		}
		return nil
	}
	if p.Kind == ProblemBranch {
		r.Moves = []move{{from, addonsPath + "/" + p.Detail}}
		return free(p.Detail)
	}
	// The outer folder leaves whole and copies of the inner ones come in, because undoing relies on nothing being moved twice.
	keep := originalsPath + "/" + p.Folder
	if exists(c.path(keep)) {
		keep = opPath(r.ID, "old", ownerNone, p.Folder)
	}
	r.Moves = []move{{from, keep}}
	for _, inner := range innerAddons(os.DirFS(c.addons()), p.Folder) {
		if err := free(inner); err != nil {
			return err
		}
		staged := opPath(r.ID, "new", ownerNone, inner)
		if err := c.copyDir(filepath.Join(c.path(from), inner), c.path(staged)); err != nil {
			return err
		}
		r.Moves = append(r.Moves, move{staged, addonsPath + "/" + inner})
	}
	return nil
}

func (c *Client) copyDir(from, to string) error {
	return filepath.WalkDir(from, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, name)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			// Links stay behind in the kept copy.
			return nil
		}
		_, err = c.copyFile(name, filepath.Join(to, rel))
		return err
	})
}
