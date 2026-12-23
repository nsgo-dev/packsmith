// Command genicon draws assets/Icon.png from assets/logo.svg.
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
	icon, err := svg.Rasterize(src, 1024, 1024)
	if err != nil {
		log.Fatal(err)
	}
	f, err := os.Create("assets/Icon.png")
	if err != nil {
		log.Fatal(err)
	}
	if err := errors.Join(png.Encode(f, icon), f.Close()); err != nil {
		log.Fatal(err)
	}
}
