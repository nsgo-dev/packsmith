package client

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

const boxes = "testdata/boxes.ttf"

// chineseGame is a game in Chinese with a font of the player's, glyphs the game has drawn and a file it knows nothing of.
func chineseGame(t *testing.T) *Client {
	c := newClient(t)
	write(t, c.path("WTF/Config.wtf"), "SET audioLocale \"enUS\"\nSET textLocale \"zhCN\"\n")
	write(t, c.path("Fonts/arhei.ttf"), "mine")
	write(t, c.path("Fonts/615960.slug"), "drawn")
	write(t, c.path("Fonts/-2378.slugo"), "drawn")
	write(t, c.path("Fonts/notes.txt"), "keep")
	return c
}

// fontsIn lists the font folder, each file with what it holds if that is short.
func fontsIn(t *testing.T, c *Client) string {
	t.Helper()
	entries, err := os.ReadDir(c.path(fontsPath))
	check(t, err)
	font, err := os.ReadFile(boxes)
	check(t, err)
	var out []string
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(c.path(fontsPath), e.Name()))
		check(t, err)
		if bytes.Equal(data, font) {
			data = []byte("FONT")
		}
		out = append(out, strings.ToLower(e.Name())+"="+string(data[:min(8, len(data))]))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

const (
	before = "-2378.slugo=drawn 615960.slug=drawn arhei.ttf=mine notes.txt=keep"
	after  = "arhei.ttf=FONT arialn.ttf=FONT arkai_c.ttf=FONT arkai_t.ttf=FONT frizqt__.ttf=FONT morpheus.ttf=FONT notes.txt=keep skurri.ttf=FONT"
	reset  = "arhei.ttf=mine notes.txt=keep"
)

func TestFont(t *testing.T) {
	c := chineseGame(t)
	check(t, c.SetFont(Font{ID: "boxes", Version: "v1"}, boxes))
	if got := fontsIn(t, c); got != after {
		t.Fatalf("after setting: %s", got)
	}
	if f, err := c.Font(); err != nil || f != (Font{ID: "boxes", Name: "Packsmith Boxes", Version: "v1"}) {
		t.Fatalf("font %+v, %v", f, err)
	}
	// The copy in use can be set again, as an update does.
	check(t, c.SetFont(Font{ID: "boxes", Version: "v2"}, c.FontFile()))
	if got := fontsIn(t, c); got != after {
		t.Fatalf("after setting again: %s", got)
	}
	check(t, c.ResetFont())
	check(t, c.ResetFont())
	if got := fontsIn(t, c); got != reset {
		t.Fatalf("after resetting: %s", got)
	}
	if f, err := c.Font(); err != nil || f != (Font{}) {
		t.Fatalf("font %+v, %v", f, err)
	}
}

// TestFontReplaced puts a file of the player's in place of the app's, which a reset must leave there without losing the first one.
func TestFontReplaced(t *testing.T) {
	c := chineseGame(t)
	check(t, c.SetFont(Font{}, boxes))
	check(t, os.Remove(c.path("Fonts/ARHei.TTF")))
	write(t, c.path("Fonts/ARHei.TTF"), "newer")
	check(t, c.ResetFont())
	if got := fontsIn(t, c); got != "arhei.ttf=newer notes.txt=keep" {
		t.Fatalf("got %s", got)
	}
	kept, err := filepath.Glob(c.fontPath("replaced/*/*"))
	check(t, err)
	if len(kept) != 1 {
		t.Fatalf("kept %v", kept)
	}
}

func TestFontRefused(t *testing.T) {
	c := chineseGame(t)
	latin := filepath.Join(t.TempDir(), "latin.ttf")
	check(t, os.WriteFile(latin, goregular.TTF, 0o644))
	text := filepath.Join(t.TempDir(), "text.ttf")
	write(t, text, "no font")
	want(t, c.SetFont(Font{}, latin), ErrFontLacks)
	want(t, c.SetFont(Font{}, text), ErrNotFont)
	if got := fontsIn(t, c); got != before {
		t.Fatalf("a refused font changed %s", got)
	}
	// In English the same font will do.
	write(t, c.path("WTF/Config.wtf"), "SET textLocale \"enUS\"\n")
	check(t, c.SetFont(Font{}, latin))
	if _, err := os.Stat(c.path("Fonts/ARKai_T.TTF")); err == nil {
		t.Fatal("the English game was given a Chinese file")
	}
}

// TestFontWhileOpen keeps the glyphs until the game is closed, since it writes them again until then.
func TestFontWhileOpen(t *testing.T) {
	c := chineseGame(t)
	open := true
	c.running = func(string) (bool, error) { return open, nil }
	check(t, c.SetFont(Font{}, boxes))
	check(t, c.RefreshFont())
	if got := fontsIn(t, c); !strings.Contains(got, "615960.slug=drawn") {
		t.Fatalf("while open: %s", got)
	}
	open = false
	check(t, c.RefreshFont())
	if got := fontsIn(t, c); got != after {
		t.Fatalf("once closed: %s", got)
	}
	// Later glyphs are of the new font and stay.
	write(t, c.path("Fonts/1.slug"), "new")
	check(t, c.RefreshFont())
	if _, err := os.Stat(c.path("Fonts/1.slug")); err != nil {
		t.Fatal(err)
	}
}

// TestFontCrash stops at every change on disk. The next start must find the font whole or the player's own files, and never lose one of those.
func TestFontCrash(t *testing.T) {
	errCrash := errors.New("crash")
	for name, tt := range map[string]struct {
		prepare, run func(*Client) error
	}{
		"set":    {func(*Client) error { return nil }, func(c *Client) error { return c.SetFont(Font{ID: "a"}, boxes) }},
		"switch": {func(c *Client) error { return c.SetFont(Font{ID: "a"}, boxes) }, func(c *Client) error { return c.SetFont(Font{ID: "b"}, boxes) }},
		"reset":  {func(c *Client) error { return c.SetFont(Font{ID: "a"}, boxes) }, func(c *Client) error { return c.ResetFont() }},
	} {
		t.Run(name, func(t *testing.T) {
			for at := 1; ; at++ {
				c := chineseGame(t)
				check(t, tt.prepare(c))
				crashed := func() (crashed bool) {
					defer func() {
						if r := recover(); r != nil {
							if r != errCrash {
								panic(r)
							}
							crashed = true
						}
					}()
					n := 0
					c.step = func() {
						if n++; n == at {
							panic(errCrash)
						}
					}
					check(t, tt.run(c))
					return false
				}()
				again := open(t, c.Dir)
				check(t, again.RefreshFont())
				f, err := again.Font()
				check(t, err)
				got := fontsIn(t, again)
				if f == (Font{}) && got != reset && got != before || f != (Font{}) && got != after && got != strings.Replace(after, "arhei", "-2378.slugo=drawn 615960.slug=drawn arhei", 1) {
					t.Fatalf("step %d: font %+v with %s", at, f, got)
				}
				check(t, again.ResetFont())
				if got := fontsIn(t, again); got != reset && got != before {
					t.Fatalf("step %d: reset to %s", at, got)
				}
				if !crashed {
					if at < 5 {
						t.Fatalf("only %d steps", at)
					}
					return
				}
			}
		})
	}
}
