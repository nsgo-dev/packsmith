package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

//go:embed banned.json
var banned []byte

// Banned is an addon folder the operator of a region does not allow. Having it in the game counts as a violation there, even if it is not loaded.
type Banned struct {
	Folder   string `json:"folder"`
	Region   string `json:"region"`   // Where the rule holds, such as cn.
	Source   string `json:"source"`   // The address of the notice or report.
	Date     string `json:"date"`     // The day of the notice, as 2006-01-02.
	Official bool   `json:"official"` // Whether Source is the operator's own page and not a report about it.
}

// Is reports whether folder is this one. Only the whole name counts, ignoring case: BGLite, which is allowed, must never match a relative of it.
func (b Banned) Is(folder string) bool { return strings.EqualFold(b.Folder, folder) }

// BannedFolders is the list shipped with the app. It cannot be complete, so an addon missing from it is not known to be allowed.
func BannedFolders() ([]Banned, error) { return parseBanned(banned) }

func parseBanned(data []byte) ([]Banned, error) {
	var list []Banned
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("read banned addons: %w", err)
	}
	seen := map[string]bool{}
	for _, b := range list {
		key := b.Region + "/" + strings.ToLower(b.Folder)
		if !folderPattern.MatchString(b.Folder) || b.Region == "" || seen[key] {
			return nil, fmt.Errorf("banned folder %q is invalid, repeated or has no region", b.Folder)
		}
		seen[key] = true
		if u, err := url.Parse(b.Source); err != nil || u.Scheme != "https" || u.Host == "" {
			return nil, fmt.Errorf("banned folder %q has no source", b.Folder)
		}
		if _, err := time.Parse(time.DateOnly, b.Date); err != nil {
			return nil, fmt.Errorf("banned folder %q: %w", b.Folder, err)
		}
	}
	return list, nil
}
