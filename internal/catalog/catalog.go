// Package catalog describes the addon packs. A pack only names addons and where their authors publish them; it never carries addon files.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Schema is the catalog format this build reads.
const Schema = 1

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

// Addon is one addon and the GitHub repository its author releases it from.
type Addon struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	GitHub  string `json:"github"`
	Summary Text   `json:"summary"`
	Icon    string `json:"icon,omitempty"` // The address of the addon's own picture on GitHub, if it has one.
}

// Pack is a named set of addons installed together.
type Pack struct {
	ID     string   `json:"id"`
	Name   Text     `json:"name"`
	Addons []string `json:"addons"`
}

// Catalog is every addon and pack on offer.
type Catalog struct {
	Schema int     `json:"schema"`
	Addons []Addon `json:"addons"`
	Packs  []Pack  `json:"packs"`
}

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_-][A-Za-z0-9._-]*$`)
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
	addons := map[string]bool{}
	for _, a := range c.Addons {
		switch {
		case !idPattern.MatchString(a.ID):
			return Catalog{}, fmt.Errorf("invalid addon id %q", a.ID)
		case addons[a.ID]:
			return Catalog{}, fmt.Errorf("duplicate addon %q", a.ID)
		case a.Name == "" || a.Summary["en"] == "":
			return Catalog{}, fmt.Errorf("addon %q needs a name and an English summary", a.ID)
		case !repoPattern.MatchString(a.GitHub):
			return Catalog{}, fmt.Errorf("addon %q has invalid repository %q", a.ID, a.GitHub)
		case a.Icon != "" && !strings.HasPrefix(a.Icon, iconHost):
			return Catalog{}, fmt.Errorf("addon %q has an icon outside GitHub", a.ID)
		}
		addons[a.ID] = true
	}
	packs := map[string]bool{}
	for _, p := range c.Packs {
		switch {
		case !idPattern.MatchString(p.ID):
			return Catalog{}, fmt.Errorf("invalid pack id %q", p.ID)
		case packs[p.ID]:
			return Catalog{}, fmt.Errorf("duplicate pack %q", p.ID)
		case p.Name["en"] == "" || len(p.Addons) == 0:
			return Catalog{}, fmt.Errorf("pack %q needs an English name and addons", p.ID)
		}
		packs[p.ID] = true
		seen := map[string]bool{}
		for _, id := range p.Addons {
			if !addons[id] || seen[id] {
				return Catalog{}, fmt.Errorf("pack %q lists unknown or repeated addon %q", p.ID, id)
			}
			seen[id] = true
		}
	}
	return c, nil
}

// AddonsOf returns the pack's addons in order.
func (c Catalog) AddonsOf(p Pack) []Addon {
	out := make([]Addon, 0, len(p.Addons))
	for _, id := range p.Addons {
		for _, a := range c.Addons {
			if a.ID == id {
				out = append(out, a)
			}
		}
	}
	return out
}
