// Command genicon renders the app icon, and the logo the window shows, from assets/AppIcon.icon. It needs macOS and Icon Composer, which comes with Xcode.
package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	ictool = "/Applications/Xcode.app/Contents/Applications/Icon Composer.app/Contents/Executables/ictool"
	srgb   = "/System/Library/ColorSync/Profiles/sRGB Profile.icc"
)

func run(name string, args ...string) {
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		log.Fatalf("%s: %v\n%s", filepath.Base(name), err, out)
	}
}

func main() {
	tmp, err := os.MkdirTemp("", "genicon")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	render := filepath.Join(tmp, "render.png")
	run(ictool, "assets/AppIcon.icon", "--export-image", "--output-file", render, "--platform", "macOS", "--rendition", "Default",
		"--width", "1024", "--height", "1024", "--scale", "1", "--design-generation", "27")
	// Icon Composer writes Display P3, which Windows and the window would show washed out.
	run("sips", "-m", srgb, render, "--out", "assets/Icon.png")
	// The window lays the logo out with the transparent margin of a macOS icon.
	run("sips", "-Z", "310", "-p", "384", "384", "assets/Icon.png", "--out", "internal/look/logo.png")
}
