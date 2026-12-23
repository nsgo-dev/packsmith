// Command genicon draws the app icon, and the logo the window shows, from assets/logo.svg.
package main

import (
	"errors"
	"image/png"
	"log"
	"os"

	"github.com/nsgo-dev/nsgo/image/svg"
)

func main() {
	src, err := os.ReadFile("assets/logo.svg")
	if err != nil {
		log.Fatal(err)
	}
	for path, size := range map[string]int{"assets/Icon.png": 1024, "internal/look/logo.png": 384} {
		icon, err := svg.Rasterize(src, size, size)
		if err != nil {
			log.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			log.Fatal(err)
		}
		if err := errors.Join(png.Encode(f, icon), f.Close()); err != nil {
			log.Fatal(err)
		}
	}
}
