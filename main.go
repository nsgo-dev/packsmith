//go:generate go run ./cmd/genicon

// Command packsmith installs World of Warcraft: Forever addon packs straight from their authors' releases, and undoes it.
package main

import (
	"log"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/packsmith/internal/app"
)

func main() {
	window, err := app.New()
	if err != nil {
		log.Fatal(err)
	}
	nsgo.Run(window, nsgo.WindowSize(1180, 760), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 860, MinHeight: 560}))
}
