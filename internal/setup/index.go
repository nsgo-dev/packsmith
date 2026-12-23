package setup

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:generate go run -C ../.. ./cmd/genindex

//go:embed releases.json
var releases []byte

// Index is every catalog addon's newest release when the app was built, by addon id.
func Index() (map[string]Found, error) {
	var out map[string]Found
	if err := json.Unmarshal(releases, &out); err != nil {
		return nil, fmt.Errorf("read the built-in releases: %w", err)
	}
	return out, nil
}
