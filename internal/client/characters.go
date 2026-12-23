package client

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// ErrNoCharacter means the game has no settings of a character: it has never logged in here.
var ErrNoCharacter = errors.New("character not found")

// Character is one the game has settings for.
type Character struct{ Account, Realm, Name string }

// dir is the character's folder in the WTF folder.
func (ch Character) dir() string { return path.Join("Account", ch.Account, ch.Realm, ch.Name) }

const savedVariables = "SavedVariables"

// Characters lists the characters with settings, by account, realm and name.
func (c *Client) Characters() ([]Character, error) {
	files, err := settingsFiles(c.settings())
	if err != nil {
		return nil, err
	}
	found := map[Character]bool{}
	for _, rel := range files {
		// Account/<account>/<realm>/<name>/<file>
		parts := strings.Split(rel, "/")
		if len(parts) >= 5 && strings.EqualFold(parts[0], "Account") && !containsFold(parts[1:4], savedVariables) {
			found[Character{parts[1], parts[2], parts[3]}] = true
		}
	}
	return slices.SortedFunc(maps.Keys(found), func(a, b Character) int { return strings.Compare(a.dir(), b.dir()) }), nil
}

// savedBy returns the addon whose saved variables the settings file rel holds, or nothing.
func savedBy(rel string) string {
	dir, base := path.Split(rel)
	if !strings.EqualFold(path.Base(dir), savedVariables) {
		return ""
	}
	if strings.EqualFold(path.Ext(base), ".bak") {
		base = base[:len(base)-len(".bak")]
	}
	if !strings.EqualFold(path.Ext(base), ".lua") {
		return ""
	}
	return base[:len(base)-len(".lua")]
}

// SettingsAddons lists the addons with saved variables, those of ch only unless it is nil. The game's own are left out.
func (c *Client) SettingsAddons(ch *Character) ([]string, error) {
	files, err := settingsFiles(c.settings())
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for _, rel := range files {
		name := savedBy(rel)
		low := strings.ToLower(name)
		if name == "" || strings.HasPrefix(low, "blizzard_") || ch != nil && !within(rel, ch.dir()) {
			continue
		}
		found[low] = name
	}
	var out []string
	for _, low := range slices.Sorted(maps.Keys(found)) {
		out = append(out, found[low])
	}
	return out, nil
}

// CopyCharacter copies the saved variables of addons, or of all when nil, from one character to another, and its key bindings and macros with bindingsAndMacros. Settings that addons keep for the whole account are not affected. The game must be closed; a snapshot is taken first.
func (c *Client) CopyCharacter(from, to Character, addons []string, bindingsAndMacros bool) error {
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
	known, err := c.Characters()
	if err != nil {
		return err
	}
	for _, ch := range []Character{from, to} {
		if !slices.Contains(known, ch) {
			return fmt.Errorf("%w: %s - %s", ErrNoCharacter, ch.Name, ch.Realm)
		}
	}
	if from == to {
		return nil
	}
	files, err := settingsFiles(c.settings())
	if err != nil {
		return err
	}
	put := map[string]string{}
	for _, rel := range files {
		if !within(rel, from.dir()) {
			continue
		}
		wanted := bindingsAndMacros && (Part{Kind: PartBindings}.includes(rel) || Part{Kind: PartMacros}.includes(rel))
		if name := savedBy(rel); name != "" {
			wanted = addons == nil || containsFold(addons, name)
		}
		if wanted {
			put[path.Join(to.dir(), strings.TrimPrefix(rel, from.dir()))] = filepath.Join(c.settings(), filepath.FromSlash(rel))
		}
	}
	if len(put) == 0 {
		return ErrNoSettings
	}
	if err := c.replaceSettings(ReasonCopy, put, func(string) bool { return false }); err != nil {
		return err
	}
	_ = c.pruneSnapshots()
	return nil
}
