// Package client changes the addons and settings of one installed version of World of Warcraft, one addon at a time, and can undo it.
package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/packsmith/internal/game"
)

const (
	addonsPath   = "Interface/AddOns"
	settingsPath = "WTF"
	dataPath     = ".packsmith"
)

// ErrNoGame means a directory holds no version of the game that Packsmith knows.
var ErrNoGame = errors.New("not a World of Warcraft directory")

// Client is one installed version of the game, in a directory of its own such as _forever_.
type Client struct {
	Dir  string
	Game game.Version
	// mu keeps changes one at a time.
	mu sync.Mutex
	// running reports whether the game runs from Dir.
	running func(dir string) (bool, error)
	now     func() time.Time
	// step, when set, runs before every change on disk. Tests stop there as a crash would.
	step func()
}

// Open opens the version of the game in dir itself.
func Open(dir string) (*Client, error) {
	// Battle.net writes the product code on the last line of .flavor.info.
	data, err := os.ReadFile(filepath.Join(dir, ".flavor.info"))
	if err != nil {
		return nil, errors.Join(ErrNoGame, err)
	}
	lines := strings.Fields(string(data))
	if len(lines) == 0 {
		return nil, ErrNoGame
	}
	v, ok := game.ByCode(lines[len(lines)-1])
	if !ok {
		return nil, ErrNoGame
	}
	return &Client{Dir: dir, Game: v, running: gameRunning, now: time.Now}, nil
}

// Versions returns the versions of the game that dir stands for, in the order of game.All. dir is a World of Warcraft directory or that of one version, which then comes first, before those beside it.
func Versions(dir string) []*Client {
	if dir == "" {
		return nil
	}
	var out []*Client
	root := dir
	if c, err := Open(dir); err == nil {
		out, root = append(out, c), filepath.Dir(filepath.Clean(dir))
	}
	for _, v := range game.All {
		// A folder can hold another version than its name says, which then is not the one looked for.
		if c, err := Open(filepath.Join(root, v.Dir)); err == nil && c.Game == v && (len(out) == 0 || out[0].Game != v) {
			out = append(out, c)
		}
	}
	return out
}

// Discover returns the first client of every version in the usual install locations, in the order of game.All.
func Discover() []*Client {
	var roots []string
	for _, root := range installRoots() {
		roots = append(roots, filepath.Join(root, "World of Warcraft"))
	}
	return discoverIn(roots)
}

func discoverIn(roots []string) []*Client {
	found := map[string]*Client{}
	for _, root := range roots {
		for _, c := range Versions(root) {
			if found[c.Game.ID] == nil {
				found[c.Game.ID] = c
			}
		}
	}
	var out []*Client
	for _, v := range game.All {
		if c := found[v.ID]; c != nil {
			out = append(out, c)
		}
	}
	return out
}

// Running reports whether the game is open.
func (c *Client) Running() (bool, error) { return c.running(c.Dir) }

// AddonDir is where the game keeps the addon folder name.
func (c *Client) AddonDir(name string) string { return filepath.Join(c.addons(), name) }

func (c *Client) addons() string   { return c.path(addonsPath) }
func (c *Client) settings() string { return c.path(settingsPath) }

// path is where rel, a slash path inside the game directory, is on disk.
func (c *Client) path(rel string) string { return filepath.Join(c.Dir, filepath.FromSlash(rel)) }

// data is inside the game directory so that moving addon folders stays on one volume, where a rename is atomic.
func (c *Client) data() string { return c.path(dataPath) }
