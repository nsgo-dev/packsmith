package catalog

import (
	"embed"
	"strings"
	"sync"
)

//go:embed icons
var iconFiles embed.FS

var icons = sync.OnceValue(func() map[string][]byte {
	out := map[string][]byte{}
	entries, _ := iconFiles.ReadDir("icons")
	for _, e := range entries {
		if data, err := iconFiles.ReadFile("icons/" + e.Name()); err == nil {
			out[strings.TrimSuffix(e.Name(), ".png")] = data
		}
	}
	return out
})

// Picture returns the addon's own picture as a PNG, or nil if it has none. cmd/genicons writes them.
func Picture(id string) []byte { return icons()[id] }
