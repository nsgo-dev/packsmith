// Package catalog describes the addons and packs on offer. It only says where authors publish their addons; it never carries addon files.
package catalog

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/packsmith/internal/game"
)

// Schema is the catalog format this build reads.
const Schema = 3

// iconHost serves GitHub's account pictures.
const iconHost = "https://avatars.githubusercontent.com/"

//go:embed catalog.json
var builtin []byte

// Text is a string by language tag. English is always present.
type Text map[string]string

// In returns the text in lang, or in English when it has no translation.
func (t Text) In(lang string) string {
	if s := t[lang]; s != "" {
		return s
	}
	return t["en"]
}

// Category is a group of addons that do the same kind of job.
type Category struct {
	ID   string `json:"id"`
	Name Text   `json:"name"`
}

// Addon is one addon and where it is released: the GitHub repository of its author, or the Gitee repositories of a publisher.
type Addon struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	GitHub    string            `json:"github,omitempty"`
	Gitee     map[string]string `json:"gitee,omitempty"` // Repositories on gitee.com by the id of a version of the game, instead of GitHub.
	Category  string            `json:"category"`
	Summary   Text              `json:"summary"`
	Note      Text              `json:"note,omitempty"`      // What a player must know before installing it.
	Icon      string            `json:"icon,omitempty"`      // The address of a picture on GitHub for cmd/genicons, for an addon whose archive holds none.
	Requires  []string          `json:"requires,omitempty"`  // Addons it cannot run without.
	Conflicts []string          `json:"conflicts,omitempty"` // Addons that do the same job, so only one of them should be on. Parse completes it in both directions.
	Folders   []string          `json:"folders"`             // What it puts in Interface/AddOns, the main folder first.
	Asset     string            `json:"asset,omitempty"`     // A pattern for the whole file name, for authors who publish no release.json.
	Assets    map[string]string `json:"assets,omitempty"`    // Patterns by the id of a version of the game, where its files have other names than Asset.
	Tukui     string            `json:"tukui,omitempty"`     // Its name on tukui.org, if the author publishes the files there.
	License   string            `json:"license,omitempty"`   // As the author states it, empty if nothing is stated.
}

// AssetFor is the pattern for the names of the files for v.
func (a Addon) AssetFor(v game.Version) string { return cmp.Or(a.Assets[v.ID], a.Asset) }

// RepoFor is the repository that releases a for v, or empty if there is none.
func (a Addon) RepoFor(v game.Version) string { return cmp.Or(a.GitHub, a.Gitee[v.ID]) }

// PageFor is the web page of that repository and the name of its site, or empty.
func (a Addon) PageFor(v game.Version) (site, address string) {
	switch repo := a.RepoFor(v); {
	case repo == "":
		return "", ""
	case a.GitHub != "":
		return "GitHub", "https://github.com/" + repo
	default:
		return "Gitee", "https://gitee.com/" + repo
	}
}

// Pack is a named set of addons installed together.
type Pack struct {
	ID      string   `json:"id"`
	Name    Text     `json:"name"`
	Summary Text     `json:"summary"`
	Addons  []string `json:"addons"`
	// Versions holds other lists by the id of a version of the game, for a pack whose addons bring different things there.
	Versions map[string][]string `json:"versions,omitempty"`
}

// For returns the ids of the pack's addons for v.
func (p Pack) For(v game.Version) []string {
	if ids, ok := p.Versions[v.ID]; ok {
		return ids
	}
	return p.Addons
}

// Unavailable is a well-known addon that cannot be installed, so a search for it gets an answer.
type Unavailable struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
	Reason  Text     `json:"reason"`
	Use     []string `json:"use,omitempty"`    // Addons to use instead, the closest first. It can be empty.
	Always  bool     `json:"always,omitempty"` // The reason holds for every version of the game, not only for Forever.
}

// Catalog is every addon and pack on offer. Addons are in the order of their categories.
type Catalog struct {
	Schema      int           `json:"schema"`
	Categories  []Category    `json:"categories"`
	Addons      []Addon       `json:"addons"`
	Packs       []Pack        `json:"packs"`
	Unavailable []Unavailable `json:"unavailable"`
}

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_-][A-Za-z0-9._-]*$`)
	// folderPattern accepts what real addon folders are called and nothing that could leave the addon directory.
	folderPattern = regexp.MustCompile(`^[A-Za-z0-9_!-][A-Za-z0-9_!. -]*$`)
)

// Builtin is the catalog shipped with the app.
func Builtin() (Catalog, error) { return Parse(builtin) }

// Parse reads and validates a catalog.
func Parse(data []byte) (Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return Catalog{}, fmt.Errorf("read catalog: %w", err)
	}
	if c.Schema != Schema {
		return Catalog{}, fmt.Errorf("catalog schema %d is not supported, want %d", c.Schema, Schema)
	}
	for _, check := range []func() error{c.checkCategories, c.checkAddons, c.checkRequires, c.linkConflicts, c.checkPacks, c.checkUnavailable} {
		if err := check(); err != nil {
			return Catalog{}, err
		}
	}
	return c, nil
}

func (c Catalog) checkCategories() error {
	seen := map[string]bool{}
	for _, g := range c.Categories {
		if !idPattern.MatchString(g.ID) || seen[g.ID] || g.Name["en"] == "" {
			return fmt.Errorf("category %q is invalid, repeated or has no English name", g.ID)
		}
		seen[g.ID] = true
	}
	return nil
}

func (c Catalog) checkAddons() error {
	seen := map[string]bool{}
	owner := map[string]string{} // Folder to addon id. Windows and macOS ignore case, so the key does too.
	for _, a := range c.Addons {
		switch {
		case !idPattern.MatchString(a.ID):
			return fmt.Errorf("invalid addon id %q", a.ID)
		case seen[a.ID]:
			return fmt.Errorf("duplicate addon %q", a.ID)
		case a.Name == "" || a.Summary["en"] == "":
			return fmt.Errorf("addon %q needs a name and an English summary", a.ID)
		case len(a.Note) > 0 && a.Note["en"] == "":
			return fmt.Errorf("addon %q has a note without English", a.ID)
		case (a.GitHub == "") == (len(a.Gitee) == 0):
			return fmt.Errorf("addon %q needs a repository on either GitHub or Gitee", a.ID)
		case a.GitHub != "" && !repoPattern.MatchString(a.GitHub):
			return fmt.Errorf("addon %q has invalid repository %q", a.ID, a.GitHub)
		case a.Icon != "" && !strings.HasPrefix(a.Icon, iconHost):
			return fmt.Errorf("addon %q has an icon outside GitHub", a.ID)
		case !slices.ContainsFunc(c.Categories, func(g Category) bool { return g.ID == a.Category }):
			return fmt.Errorf("addon %q has unknown category %q", a.ID, a.Category)
		case len(a.Folders) == 0:
			return fmt.Errorf("addon %q lists no folders", a.ID)
		}
		seen[a.ID] = true
		for _, f := range a.Folders {
			if !folderPattern.MatchString(f) {
				return fmt.Errorf("addon %q has invalid folder %q", a.ID, f)
			}
			if other, used := owner[strings.ToLower(f)]; used {
				return fmt.Errorf("folder %q belongs to both %q and %q", f, other, a.ID)
			}
			owner[strings.ToLower(f)] = a.ID
		}
		if a.Asset != "" {
			if err := checkPattern(a.Asset); err != nil {
				return fmt.Errorf("addon %q: %w", a.ID, err)
			}
		}
		for id, repo := range a.Gitee {
			if !slices.ContainsFunc(game.All, func(v game.Version) bool { return v.ID == id }) || !repoPattern.MatchString(repo) {
				return fmt.Errorf("addon %q has invalid Gitee repository %q for %q", a.ID, repo, id)
			}
		}
		for id, pattern := range a.Assets {
			if !slices.ContainsFunc(game.All, func(v game.Version) bool { return v != game.Forever && v.ID == id }) {
				return fmt.Errorf("addon %q has an asset pattern for %q, which is no other version of the game", a.ID, id)
			}
			if err := checkPattern(pattern); err != nil {
				return fmt.Errorf("addon %q for %s: %w", a.ID, id, err)
			}
		}
	}
	return nil
}

// checkPattern refuses an unanchored pattern, which would also accept the file of another version of the game.
func checkPattern(pattern string) error {
	if !strings.HasPrefix(pattern, "^") || !strings.HasSuffix(pattern, "$") {
		return fmt.Errorf("asset pattern %q does not cover the whole name", pattern)
	}
	_, err := regexp.Compile(pattern)
	return err
}

func (c Catalog) checkRequires() error {
	done := map[string]bool{}
	var visit func(id string, path []string) error
	visit = func(id string, path []string) error {
		if slices.Contains(path, id) {
			return fmt.Errorf("addons require each other: %s", strings.Join(append(path, id), ", "))
		}
		if done[id] {
			return nil
		}
		a, ok := c.Addon(id)
		if !ok {
			return fmt.Errorf("addon %q requires unknown addon %q", path[len(path)-1], id)
		}
		for i, need := range a.Requires {
			if slices.Contains(a.Requires[:i], need) {
				return fmt.Errorf("addon %q requires %q twice", id, need)
			}
			if err := visit(need, append(path, id)); err != nil {
				return err
			}
		}
		done[id] = true
		return nil
	}
	for _, a := range c.Addons {
		if err := visit(a.ID, nil); err != nil {
			return err
		}
	}
	return nil
}

// linkConflicts makes every conflict known to both addons, so the file names each pair once and callers can ask either side.
func (c Catalog) linkConflicts() error {
	for i, a := range c.Addons {
		for _, id := range a.Conflicts {
			j := slices.IndexFunc(c.Addons, func(b Addon) bool { return b.ID == id })
			if j < 0 || j == i {
				return fmt.Errorf("addon %q conflicts with itself or unknown addon %q", a.ID, id)
			}
			if !slices.Contains(c.Addons[j].Conflicts, a.ID) {
				c.Addons[j].Conflicts = append(c.Addons[j].Conflicts, a.ID)
			}
		}
	}
	for _, a := range c.Addons {
		if x, y, found := c.clash([]string{a.ID}); found {
			return fmt.Errorf("addon %q needs both %q and %q, which conflict", a.ID, x, y)
		}
	}
	return nil
}

// clash finds two addons that conflict among ids and what they require.
func (c Catalog) clash(ids []string) (x, y string, found bool) {
	all := c.WithRequires(ids)
	for _, id := range all {
		a, _ := c.Addon(id)
		for _, other := range a.Conflicts {
			if slices.Contains(all, other) {
				return id, other, true
			}
		}
	}
	return "", "", false
}

func (c Catalog) checkPacks() error {
	packs := map[string]bool{}
	for _, p := range c.Packs {
		switch {
		case !idPattern.MatchString(p.ID):
			return fmt.Errorf("invalid pack id %q", p.ID)
		case packs[p.ID]:
			return fmt.Errorf("duplicate pack %q", p.ID)
		case p.Name["en"] == "" || p.Summary["en"] == "" || len(p.Addons) == 0:
			return fmt.Errorf("pack %q needs an English name, an English summary and addons", p.ID)
		}
		packs[p.ID] = true
		for id, ids := range p.Versions {
			if len(ids) == 0 || !slices.ContainsFunc(game.All, func(v game.Version) bool { return v.ID == id }) {
				return fmt.Errorf("pack %q has no addons for %q or it is no version of the game", p.ID, id)
			}
		}
		for _, v := range game.All {
			if err := c.checkMembers(p.ID, p.For(v)); err != nil {
				return err
			}
		}
		// Every version may have a list of its own.
		if err := c.checkMembers(p.ID, p.Addons); err != nil {
			return err
		}
	}
	return nil
}

func (c Catalog) checkMembers(pack string, ids []string) error {
	for i, id := range ids {
		if _, ok := c.Addon(id); !ok || slices.Contains(ids[:i], id) {
			return fmt.Errorf("pack %q lists unknown or repeated addon %q", pack, id)
		}
	}
	// A pack shows what it installs, so nothing may come along unseen.
	for _, id := range c.WithRequires(ids) {
		if !slices.Contains(ids, id) {
			return fmt.Errorf("pack %q is missing required addon %q", pack, id)
		}
	}
	if x, y, found := c.clash(ids); found {
		return fmt.Errorf("pack %q has %q and %q, which conflict", pack, x, y)
	}
	return nil
}

func (c Catalog) checkUnavailable() error {
	names := map[string]bool{}
	for _, a := range c.Addons {
		names[strings.ToLower(a.Name)] = true
	}
	for _, u := range c.Unavailable {
		if u.Name == "" || u.Reason["en"] == "" {
			return fmt.Errorf("unavailable addon %q needs a name and an English reason", u.Name)
		}
		for _, name := range append([]string{u.Name}, u.Aliases...) {
			if name == "" || names[strings.ToLower(name)] {
				return fmt.Errorf("unavailable addon %q uses the empty or taken name %q", u.Name, name)
			}
			names[strings.ToLower(name)] = true
		}
		for i, id := range u.Use {
			if _, ok := c.Addon(id); !ok || slices.Contains(u.Use[:i], id) {
				return fmt.Errorf("unavailable addon %q suggests unknown or repeated addon %q", u.Name, id)
			}
		}
	}
	return nil
}

// Addon returns the addon with this id.
func (c Catalog) Addon(id string) (Addon, bool) {
	i := slices.IndexFunc(c.Addons, func(a Addon) bool { return a.ID == id })
	if i < 0 {
		return Addon{}, false
	}
	return c.Addons[i], true
}

// Pack returns the pack with this id.
func (c Catalog) Pack(id string) (Pack, bool) {
	i := slices.IndexFunc(c.Packs, func(p Pack) bool { return p.ID == id })
	if i < 0 {
		return Pack{}, false
	}
	return c.Packs[i], true
}

// AddonsOf returns the pack's addons in order.
func (c Catalog) AddonsOf(p Pack) []Addon {
	out := make([]Addon, 0, len(p.Addons))
	for _, id := range p.Addons {
		if a, ok := c.Addon(id); ok {
			out = append(out, a)
		}
	}
	return out
}

// WithRequires returns ids and everything they need, each once and after what it needs itself. Ids the catalog does not know are left out.
func (c Catalog) WithRequires(ids []string) []string {
	var out []string
	var add func(id string)
	add = func(id string) {
		a, ok := c.Addon(id)
		if !ok || slices.Contains(out, id) {
			return
		}
		for _, need := range a.Requires {
			add(need)
		}
		out = append(out, id)
	}
	for _, id := range ids {
		add(id)
	}
	return out
}

// Match finds the addon that these folders in the game belong to. Its main folder must be among them; leftovers of an addon are not the addon. Among several matches one that the others require wins, as an addon and its modules can look like one group, then the one with the most folders.
func (c Catalog) Match(folders []string) (Addon, bool) {
	have := map[string]bool{}
	for _, f := range folders {
		have[strings.ToLower(f)] = true
	}
	var found []Addon
	for _, a := range c.Addons {
		if have[strings.ToLower(a.Folders[0])] {
			found = append(found, a)
		}
	}
	var best Addon
	most := 0
	for _, a := range found {
		if slices.ContainsFunc(found, func(b Addon) bool { return b.ID != a.ID && slices.Contains(c.WithRequires([]string{a.ID}), b.ID) }) {
			continue
		}
		n := 0
		for _, f := range a.Folders {
			if have[strings.ToLower(f)] {
				n++
			}
		}
		if n > most {
			best, most = a, n
		}
	}
	return best, most > 0
}
