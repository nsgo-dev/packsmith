package client

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/image/font/sfnt"
)

var (
	// ErrNotFont means a file is no TrueType or OpenType font.
	ErrNotFont = errors.New("not a font")
	// ErrFontLacks means a font has no characters for the language of the game.
	ErrFontLacks = errors.New("font lacks the characters of the game's language")
)

// fontsPath is where the game looks for fonts before it uses its own.
const fontsPath = "Fonts"

// latinFonts are the files the game and many addons ask for in every language.
var latinFonts = []string{"FRIZQT__.TTF", "ARIALN.TTF", "MORPHEUS.TTF", "SKURRI.TTF"}

// script is what the game in one language asks of a font: the files it reads besides latinFonts, and some of the characters it writes.
type script struct {
	files  []string
	sample string
}

var scripts = map[string]script{
	"zhCN": {[]string{"ARKai_T.TTF", "ARKai_C.TTF", "ARHei.TTF"}, "的一是不了人我在有这中大来上国说们到时装备魔兽任务"},
	"zhTW": {[]string{"bLEI00D.TTF", "bHEI00M.TTF", "bHEI01B.TTF", "bKAI00M.TTF", "arheiuhk_bd.TTF"}, "的一是不了人我在有這中大來上國說們到時裝備魔獸任務"},
	"koKR": {[]string{"2002.TTF", "2002B.TTF", "K_Damage.TTF", "K_Pagetext.TTF"}, "가나다라마바사이그는을한전사마법"},
	"ruRU": {[]string{"FRIZQT___CYR.TTF", "MORPHEUS_CYR.TTF", "SKURRI_CYR.TTF"}, "АБВЖЯабвжъыэюя"},
}

// latinSample is what every font needs: names and numbers are written with it in every language.
const latinSample = "ABCXYZabcxyz0123456789"

// Font is the font the game was given. The zero value is the game's own.
type Font struct {
	ID      string `json:"id,omitempty"` // Of one the app offers, empty for the player's own file.
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

// fontRecord says what was put in the font folder. It is written before anything there changes, so a file counts as this app's only if it also holds the same bytes as the copy kept.
type fontRecord struct {
	Schema int      `json:"schema"`
	Font   Font     `json:"font"`
	Files  []string `json:"files,omitempty"`
	Moving bool     `json:"moving,omitempty"` // The files are being put in or taken out; a crash leaves it so.
	Stale  bool     `json:"stale,omitempty"`  // The game was open, so what it drew with the font before must go once it is closed.
}

func (c *Client) fontPath(name string) string { return filepath.Join(c.data(), "fonts", name) }

func (c *Client) fontRecord() (fontRecord, error) {
	var r fontRecord
	if err := readJSON(c.fontPath("font.json"), &r); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fontRecord{}, err
	}
	return r, nil
}

// Font is the font the game was given last.
func (c *Client) Font() (Font, error) {
	r, err := c.fontRecord()
	if r.Moving {
		return Font{}, err
	}
	return r.Font, err
}

// FontFile is the copy kept of the font in use.
func (c *Client) FontFile() string { return c.fontPath("current.ttf") }

var textLocale = regexp.MustCompile(`(?mi)^\s*SET\s+textLocale\s+"([A-Za-z]{4})"`)

// language is the one the game shows, or empty before it has run.
func (c *Client) language() string {
	data, err := os.ReadFile(filepath.Join(c.settings(), "Config.wtf"))
	if err != nil {
		return ""
	}
	if m := textLocale.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	return ""
}

// readFont checks that the game can use a file, and returns the name in it.
func readFont(path, language string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	font, err := sfnt.ParseReaderAt(f)
	if err != nil {
		return "", errors.Join(ErrNotFont, err)
	}
	for _, r := range latinSample + scripts[language].sample {
		if i, err := font.GlyphIndex(nil, r); err != nil || i == 0 {
			return "", ErrFontLacks
		}
	}
	// A font without a name is still a font.
	name, _ := font.Name(nil, sfnt.NameIDFull)
	return name, nil
}

// SetFont makes the game use the font in file from its next start on. Files of the same names that the player put there are kept for ResetFont. A font without a name is given the one in the file.
func (c *Client) SetFont(font Font, file string) error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	language := c.language()
	name, err := readFont(file, language)
	if err != nil {
		return err
	}
	font.Name = cmp.Or(font.Name, name, strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)))
	// The copy comes first: file may be the one in use.
	fresh := c.fontPath("new.ttf")
	if err := c.removeAll(fresh); err != nil {
		return err
	}
	if _, err := c.copyFile(file, fresh); err != nil {
		return errors.Join(err, c.removeAll(fresh))
	}
	if err := c.resetFont(); err != nil {
		return errors.Join(c.held(err), c.removeAll(fresh))
	}
	if err := rename(fresh, c.FontFile()); err != nil {
		return err
	}
	files := slices.Concat(latinFonts, scripts[language].files)
	if language == "" {
		for _, s := range scripts {
			files = append(files, s.files...)
		}
	}
	slices.Sort(files)
	r := fontRecord{Schema: schema, Font: font, Files: files, Moving: true, Stale: true}
	if err := c.saveFont(r); err != nil {
		return err
	}
	if err := c.placeFont(files); err != nil {
		return errors.Join(c.held(err), c.resetFont())
	}
	r.Moving = false
	if err := c.saveFont(r); err != nil {
		return err
	}
	return c.clearFontCache()
}

func (c *Client) saveFont(r fontRecord) error { return c.writeJSON(c.fontPath("font.json"), r) }

// held explains err by the game when it is open, as Windows then refuses to touch the fonts it reads.
func (c *Client) held(err error) error {
	if running, _ := c.running(c.Dir); running {
		return errors.Join(ErrGameRunning, err)
	}
	return err
}

func (c *Client) placeFont(files []string) error {
	there, err := names(c.path(fontsPath))
	if err != nil {
		return err
	}
	for _, name := range files {
		to := filepath.Join(c.path(fontsPath), name)
		if old, ok := there[strings.ToLower(name)]; ok {
			if err := c.move(filepath.Join(c.path(fontsPath), old), c.fontPath(filepath.Join("originals", old))); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		c.stepped()
		// One font under many names takes its size only once, where the disk can do that.
		if os.Link(c.FontFile(), to) == nil {
			continue
		}
		if _, err := c.copyFile(c.FontFile(), to); err != nil {
			return err
		}
	}
	return nil
}

// ResetFont gives the game its own font again, or the files the player had put there.
func (c *Client) ResetFont() error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := c.resetFont(); err != nil {
		return c.held(err)
	}
	return c.clearFontCache()
}

// resetFont can run again after a crash at any point of it or of SetFont.
func (c *Client) resetFont() error {
	r, err := c.fontRecord()
	if err != nil {
		return err
	}
	if len(r.Files) > 0 && !r.Moving {
		r.Moving = true
		if err := c.saveFont(r); err != nil {
			return err
		}
	}
	there, err := names(c.path(fontsPath))
	if err != nil {
		return err
	}
	for _, name := range r.Files {
		// A file the player has replaced since is theirs.
		if have, ok := there[strings.ToLower(name)]; ok && sameFile(filepath.Join(c.path(fontsPath), have), c.FontFile()) {
			if err := c.removeAll(filepath.Join(c.path(fontsPath), have)); err != nil {
				return err
			}
			delete(there, strings.ToLower(name))
		}
	}
	originals, err := names(c.fontPath("originals"))
	if err != nil {
		return err
	}
	for low, name := range originals {
		from := c.fontPath(filepath.Join("originals", name))
		if _, taken := there[low]; taken {
			// The player's newer file wins, and the older one stays where it can be found.
			if err := c.move(from, c.fontPath(filepath.Join("replaced", stamp(c.now()), name))); err != nil {
				return err
			}
			continue
		}
		if err := c.move(from, filepath.Join(c.path(fontsPath), name)); err != nil {
			return err
		}
	}
	if len(r.Files) == 0 {
		return nil
	}
	if err := c.saveFont(fontRecord{Schema: schema, Stale: true}); err != nil {
		return err
	}
	return c.removeAll(c.FontFile())
}

// fontCache matches what the game keeps of the glyphs it has drawn, by the number of the font. It makes them again.
var fontCache = regexp.MustCompile(`^-?[0-9]+\.slugo?$`)

// RefreshFont takes back a change of the font that a crash interrupted, and finishes one made while the game was open once it is closed.
func (c *Client) RefreshFont() error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if r, err := c.fontRecord(); err != nil {
		return err
	} else if r.Moving {
		if err := c.resetFont(); err != nil {
			return c.held(err)
		}
	}
	return c.clearFontCache()
}

// clearFontCache deletes the glyphs drawn with the font before, or leaves that to RefreshFont while the game is open.
func (c *Client) clearFontCache() error {
	r, err := c.fontRecord()
	if err != nil || !r.Stale {
		return err
	}
	if err := c.closed(); errors.Is(err, ErrGameRunning) {
		return nil
	} else if err != nil {
		return err
	}
	there, err := names(c.path(fontsPath))
	if err != nil {
		return err
	}
	for _, name := range there {
		if fontCache.MatchString(name) {
			if err := c.removeAll(filepath.Join(c.path(fontsPath), name)); err != nil {
				return err
			}
		}
	}
	r.Stale = false
	return c.saveFont(r)
}
