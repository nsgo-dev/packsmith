package catalog

import (
	"embed"
	"encoding/json"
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

//go:embed icons.json
var iconInfo []byte

// PictureInfo is what the app needs to know of a picture to show it well.
type PictureInfo struct {
	Hue    float64 `json:"hue"` // Its average color in OKLCH, in degrees.
	Chroma float64 `json:"chroma"`
	Px     int     `json:"px"`
	Full   bool    `json:"full"` // It fills its square, rather than being cut out.
	Pale   bool    `json:"pale"` // It would vanish on light ground.
}

var infos = sync.OnceValue(func() map[string]PictureInfo {
	var out map[string]PictureInfo
	// A test reads the file, so it cannot be wrong here.
	_ = json.Unmarshal(iconInfo, &out)
	return out
})

// InfoOf describes the picture of the addon, if it has one.
func InfoOf(id string) (PictureInfo, bool) {
	i, ok := infos()[id]
	return i, ok
}

// Picture returns the addon's own picture as a PNG, or nil if it has none. cmd/genicons writes them.
func Picture(id string) []byte { return icons()[id] }
