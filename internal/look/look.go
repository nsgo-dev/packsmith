// Package look holds the app's artwork.
package look

import (
	"embed"
	"sync"
)

// Logo is the app icon, for the window.
//
//go:embed logo.png
var Logo []byte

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

// Cover returns the drawing on the cover of a built-in pack for an appearance, or nil. The drawings are in assets/art, rendered at twice their size.
func Cover(id string, dark bool) []byte { return art()[id+"-cover-"+appearance(dark)+".png"] }

// Scene returns the wide drawing of a built-in pack, or nil.
func Scene(id string, dark bool) []byte { return art()[id+"-scene-"+appearance(dark)+".jpg"] }

// Font returns a line written in a font on offer, 330 by 32 at twice its size, or nil.
func Font(id string, dark bool) []byte { return art()["font-"+id+"-"+appearance(dark)+".png"] }

func appearance(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}
