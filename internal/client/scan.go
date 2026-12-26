package client

import (
	"cmp"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/packsmith/internal/game"
)

// Found is an addon in the game that this app does not manage.
type Found struct {
	Name           string // Its main folder.
	Title, Version string
	Folders        []string // All its folders, sorted.
	Requires       []string // Folders of other addons it does not load without.
	Supported      bool     // Whether one of the folders is made for this version of the game.
}

// Folders lists every folder in the game's addon folder, whether it is a working addon or not.
func (c *Client) Folders() ([]string, error) {
	entries, err := names(c.addons())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, low := range slices.Sorted(maps.Keys(entries)) {
		if name := entries[low]; !strings.HasPrefix(name, ".") && isDir(c.AddonDir(name)) {
			out = append(out, name)
		}
	}
	return out, nil
}

// Scan lists the addons this app does not manage, by title. The folders of one addon are recognised by their tags and dependencies.
func (c *Client) Scan() ([]Found, error) {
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
	return group(unmanaged(tocs, s), c.Game), nil
}

// readAddons reads the .toc files of every folder the game would show as an addon.
func (c *Client) readAddons() (map[string]toc, error) {
	folders, err := c.Folders()
	if err != nil {
		return nil, err
	}
	out := map[string]toc{}
	fsys := os.DirFS(c.addons())
	for _, name := range folders {
		// The game cannot read a folder this app cannot, so it is no addon.
		if t, ok, err := readTOC(fsys, name, name, c.Game); err == nil && ok {
			out[name] = t
		}
	}
	return out, nil
}

func unmanaged(tocs map[string]toc, s State) map[string]toc {
	var managed []string
	for _, a := range s.Addons {
		managed = append(managed, a.Folders...)
	}
	out := maps.Clone(tocs)
	maps.DeleteFunc(out, func(name string, _ toc) bool { return containsFold(managed, name) })
	return out
}

// family is the start of a folder name that the modules of one addon share: DBM for DBM-Core and DBM-GUI.
func family(name string) string {
	if i := strings.IndexAny(name, "-_"); i > 0 {
		name = name[:i]
	}
	return strings.ToLower(name)
}

// group joins folders into addons. Dependencies alone do not make two folders one addon, as LittleWigs needs BigWigs; they must also share the start of their names.
func group(tocs map[string]toc, v game.Version) []Found {
	real := map[string]string{}
	parent := map[string]string{}
	for name := range tocs {
		real[strings.ToLower(name)] = name
		parent[name] = name
	}
	var top func(string) string
	top = func(name string) string {
		if parent[name] != name {
			parent[name] = top(parent[name])
		}
		return parent[name]
	}
	join := func(a, b string) { parent[top(a)] = top(b) }
	tagged := map[string]string{} // The first folder with each Group tag.
	named := map[string]bool{}    // Folders others say they belong to.
	for _, name := range slices.Sorted(maps.Keys(tocs)) {
		t := tocs[name]
		for _, tag := range []string{t.Group, t.PartOf} {
			if main, ok := real[strings.ToLower(tag)]; ok && main != name {
				join(name, main)
				named[main] = true
			}
		}
		if tag := strings.ToLower(t.Group); tag != "" {
			if first, ok := tagged[tag]; ok {
				join(name, first)
			} else {
				tagged[tag] = name
			}
		}
		for _, d := range t.Requires {
			if main, ok := real[strings.ToLower(d)]; ok && family(main) == family(name) {
				join(name, main)
			}
		}
	}
	members := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(tocs)) {
		members[top(name)] = append(members[top(name)], name)
	}
	var out []Found
	for _, folders := range members {
		// The main folder is the one the others name, and else the one that needs none of them.
		rank := func(name string) int {
			if named[name] {
				return 0
			}
			if !slices.ContainsFunc(tocs[name].Requires, func(d string) bool { return containsFold(folders, d) }) {
				return 1
			}
			return 2
		}
		main := slices.MinFunc(folders, func(a, b string) int {
			return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(len(a), len(b)), strings.Compare(a, b))
		})
		f := Found{Name: main, Title: tocs[main].Title, Version: tocs[main].Version, Folders: folders}
		for _, name := range folders {
			f.Supported = f.Supported || tocs[name].supports(v)
			for _, d := range tocs[name].Requires {
				if !containsFold(folders, d) && !containsFold(f.Requires, d) && !ofGame(d) {
					f.Requires = append(f.Requires, d)
				}
			}
		}
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Found) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), strings.Compare(a.Name, b.Name))
	})
	return out
}

// ofGame reports whether the folder is one of the game's own addons, which are not in the addon folder.
func ofGame(folder string) bool { return strings.HasPrefix(strings.ToLower(folder), "blizzard_") }
