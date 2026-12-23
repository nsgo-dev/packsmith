// Package client installs addon packs into a World of Warcraft: Forever directory and undoes it.
package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const (
	flavorDir  = "_forever_"
	flavorCode = "wowf"
)

// ErrNotForever means a directory holds no WoW Forever client.
var ErrNotForever = errors.New("not a WoW Forever directory")

// Client is one installed game directory, the one named _forever_.
type Client struct {
	Dir string
	// running reports whether the game runs from Dir.
	running func(dir string) (bool, error)
}

// Open checks dir, which may be the game's directory or the World of Warcraft directory above it.
func Open(dir string) (*Client, error) {
	for _, d := range []string{dir, filepath.Join(dir, flavorDir)} {
		// Battle.net writes the product code on the last line of .flavor.info.
		data, err := os.ReadFile(filepath.Join(d, ".flavor.info"))
		if err != nil {
			continue
		}
		lines := strings.Fields(string(data))
		if len(lines) > 0 && lines[len(lines)-1] == flavorCode {
			return &Client{Dir: d, running: gameRunning}, nil
		}
	}
	return nil, ErrNotForever
}

// Discover returns the first client in the usual install locations.
func Discover() (*Client, error) {
	for _, root := range installRoots() {
		if c, err := Open(filepath.Join(root, "World of Warcraft")); err == nil {
			return c, nil
		}
	}
	return nil, ErrNotForever
}

// Running reports whether the game is open, which keeps its files from changing.
func (c *Client) Running() (bool, error) { return c.running(c.Dir) }

// AddonDir is where the game keeps the addon folder name.
func (c *Client) AddonDir(name string) string { return filepath.Join(c.addons(), name) }

func (c *Client) addons() string   { return filepath.Join(c.Dir, "Interface", "AddOns") }
func (c *Client) settings() string { return filepath.Join(c.Dir, "WTF") }

// data is inside the game directory so that moving addon folders stays on one volume, where a rename is atomic.
func (c *Client) data() string { return filepath.Join(c.Dir, ".packsmith") }
