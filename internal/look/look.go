// Package look holds the app's artwork.
package look

import (
	"embed"
	"sync"
)

//go:embed art
var files embed.FS

var art = sync.OnceValue(func() map[string][]byte {
	out := map[string][]byte{}
	entries, _ := files.ReadDir("art")
	for _, e := range entries {
		if data, err := files.ReadFile("art/" + e.Name()); err == nil {
			out[e.Name()] = data
		}
	}
	return out
})

// Cover returns the drawing on the cover of a built-in pack, or nil. The drawings are in assets/art, rendered at twice their size.
func Cover(id string) []byte { return art()[id+"-cover.png"] }

// Scene returns the wide drawing of a built-in pack, or nil.
func Scene(id string) []byte { return art()[id+"-scene.jpg"] }
