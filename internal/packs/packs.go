// Package packs keeps and shares the player's own packs. A pack only names addons, by catalog id or by the author's GitHub repository. It never carries files, settings, local paths or anything read from the game folder.
package packs

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Schema is the pack format this build reads and writes.
	Schema = 1
	// MaxEntries is the most addons one pack can name.
	MaxEntries = 200
	// Ext is the extension of a pack file.
	Ext = ".packsmith"
)

// Lengths of the free text, in characters.
const (
	maxName    = 80 // Also for the author.
	maxNotes   = 2000
	maxVersion = 100
)

// Sizes in bytes. The largest valid pack is about 80 KiB as indented JSON, and a code is a third longer than what it holds when nothing compresses, so every valid pack fits.
const (
	maxJSON = 128 << 10
	maxCode = 192 << 10
)

var (
	// ErrDamaged means the text or file is not a complete, valid pack.
	ErrDamaged = errors.New("the pack is damaged or incomplete")
	// ErrNewerVersion means the pack was made by a newer Packsmith.
	ErrNewerVersion = errors.New("the pack needs a newer version of Packsmith")
	// ErrTooLarge means the pack is over the limit on size or on addons.
	ErrTooLarge = errors.New("the pack is too large")
	// ErrInvalid means a pack made here cannot be saved or shared as it is, for example because it has no name.
	ErrInvalid = errors.New("the pack is not valid")
)

// Pack is a named list of addons.
type Pack struct {
	Schema  int     `json:"schema"`
	ID      string  `json:"-"` // Names the pack in this computer's Store. It is never shared, so saving an imported pack cannot replace one the player has.
	Name    string  `json:"name"`
	Author  string  `json:"author,omitempty"`
	Notes   string  `json:"notes,omitempty"`
	Entries []Entry `json:"entries"`
}

// Entry is one addon: either ID or Repo is set.
type Entry struct {
	ID      string `json:"id,omitempty"`      // A catalog id. The catalog of this build may not have it.
	Repo    string `json:"repo,omitempty"`    // "owner/repo" on GitHub.
	Version string `json:"version,omitempty"` // The release to use. Empty means the newest.
}

var (
	codePattern  = regexp.MustCompile(`^PSM([1-9][0-9]*):`)
	addonPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	repoPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}/[A-Za-z0-9_-][A-Za-z0-9._-]{0,99}$`)
	// Release tags may be grouped with slashes, as Questie's bundle/v12.22.0 is.
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*(/[A-Za-z0-9][A-Za-z0-9._+-]*)*$`)

	// Strict refuses codes whose unused last bits are set, so a pack has only one spelling per payload.
	encoding = base64.RawURLEncoding.Strict()
	newlines = strings.NewReplacer("\r", "", "\n", "")
)

// checksumSize is how much of the SHA-256 goes into a code. It is there to notice a bad copy, not to prove who made the pack.
const checksumSize = 8

// Encode returns the pack as a code to paste in a chat.
func Encode(p Pack) (string, error) {
	p, err := prepare(p)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return seal(data), nil
}

// seal makes the code that holds data.
func seal(data []byte) string { return frame(compress(data)) }

// frame puts the prefix and checksum on compressed data.
func frame(compressed []byte) string {
	sum := sha256.Sum256(compressed)
	return fmt.Sprintf("PSM%d:%s", Schema, encoding.EncodeToString(append(sum[:checksumSize], compressed...)))
}

func compress(data []byte) []byte {
	var out bytes.Buffer
	w, _ := flate.NewWriter(&out, flate.BestCompression) // Fails only for an unknown level, and writing to memory cannot fail.
	_, _ = w.Write(data)
	_ = w.Close()
	return out.Bytes()
}

// Decode reads a code. Chats and mails wrap long lines, so line breaks and surrounding space are ignored; nothing else is.
func Decode(code string) (Pack, error) {
	if len(code) > maxCode {
		return Pack{}, fmt.Errorf("%w: the code has %d characters", ErrTooLarge, len(code))
	}
	code = newlines.Replace(strings.TrimSpace(code))
	m := codePattern.FindStringSubmatch(code)
	if m == nil {
		return Pack{}, fmt.Errorf("%w: not a pack code", ErrDamaged)
	}
	if m[1] != "1" {
		return Pack{}, fmt.Errorf("%w: code version %.20s", ErrNewerVersion, m[1])
	}
	raw, err := encoding.DecodeString(code[len(m[0]):])
	if err != nil {
		return Pack{}, fmt.Errorf("%w: %.200v", ErrDamaged, err)
	}
	if len(raw) < checksumSize {
		return Pack{}, fmt.Errorf("%w: the code is cut off", ErrDamaged)
	}
	if sum := sha256.Sum256(raw[checksumSize:]); !bytes.Equal(sum[:checksumSize], raw[:checksumSize]) {
		return Pack{}, fmt.Errorf("%w: the checksum does not match", ErrDamaged)
	}
	rest := bytes.NewReader(raw[checksumSize:])
	data, err := io.ReadAll(io.LimitReader(flate.NewReader(rest), maxJSON+1))
	if err != nil {
		return Pack{}, fmt.Errorf("%w: %.200v", ErrDamaged, err)
	}
	if len(data) <= maxJSON && rest.Len() > 0 {
		return Pack{}, fmt.Errorf("%w: data after the pack", ErrDamaged)
	}
	return parse(data)
}

// WriteFile writes the pack to a file for sharing, replacing the file in one step.
func WriteFile(path string, p Pack) error {
	p, err := prepare(p)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(path, append(data, '\n')); err != nil {
		return fmt.Errorf("write pack: %w", err)
	}
	return nil
}

// ReadFile reads a file made by WriteFile. The pack has no ID.
func ReadFile(path string) (Pack, error) {
	// Looked at before opening, because opening a pipe would wait for ever.
	info, err := os.Stat(path)
	if err != nil {
		return Pack{}, fmt.Errorf("read pack: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Pack{}, fmt.Errorf("%w: %s is not a file", ErrDamaged, filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return Pack{}, fmt.Errorf("read pack: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxJSON+1))
	if err != nil {
		return Pack{}, fmt.Errorf("read pack: %w", err)
	}
	return parse(data)
}

// parse reads the JSON of a pack that comes from outside. data may be cut one byte over the limit.
func parse(data []byte) (Pack, error) {
	if len(data) > maxJSON {
		return Pack{}, fmt.Errorf("%w: over %d KiB", ErrTooLarge, maxJSON>>10)
	}
	// The JSON package would quietly replace bad bytes.
	if !utf8.Valid(data) {
		return Pack{}, fmt.Errorf("%w: the text is not UTF-8", ErrDamaged)
	}
	// The schema is read alone first: a newer pack may have fields this build would call damage.
	var head struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Pack{}, fmt.Errorf("%w: %.200v", ErrDamaged, err)
	}
	if head.Schema > Schema {
		return Pack{}, fmt.Errorf("%w: pack format %d", ErrNewerVersion, head.Schema)
	}
	var p Pack
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Pack{}, fmt.Errorf("%w: %.200v", ErrDamaged, err)
	}
	if err := p.validate(); errors.Is(err, ErrInvalid) {
		return Pack{}, fmt.Errorf("%w: %.200v", ErrDamaged, err)
	} else if err != nil {
		return Pack{}, err
	}
	return p, nil
}

// prepare fills in the schema of a pack made here and validates it.
func prepare(p Pack) (Pack, error) {
	if p.Schema == 0 {
		p.Schema = Schema
	}
	return p, p.validate()
}

func (p Pack) validate() error {
	switch {
	case p.Schema > Schema:
		return fmt.Errorf("%w: pack format %d", ErrNewerVersion, p.Schema)
	case p.Schema != Schema:
		return fmt.Errorf("%w: unknown pack format %d", ErrInvalid, p.Schema)
	case !strings.ContainsFunc(p.Name, visible):
		return fmt.Errorf("%w: it has no name", ErrInvalid)
	case len(p.Entries) == 0:
		return fmt.Errorf("%w: it has no addons", ErrInvalid)
	case len(p.Entries) > MaxEntries:
		return fmt.Errorf("%w: %d addons, the limit is %d", ErrTooLarge, len(p.Entries), MaxEntries)
	}
	if err := errors.Join(checkText("name", p.Name, maxName), checkText("author", p.Author, maxName), checkText("notes", p.Notes, maxNotes)); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range p.Entries {
		switch {
		case (e.ID == "") == (e.Repo == ""):
			return fmt.Errorf("%w: an addon needs either an id or a repository", ErrInvalid)
		case e.ID != "" && !addonPattern.MatchString(e.ID):
			return fmt.Errorf("%w: addon id %.80q", ErrInvalid, e.ID)
		case e.Repo != "" && (!repoPattern.MatchString(e.Repo) || strings.HasSuffix(strings.ToLower(e.Repo), ".git")):
			return fmt.Errorf("%w: repository %.80q is not owner/repo", ErrInvalid, e.Repo)
		case e.Version != "" && (len(e.Version) > maxVersion || !versionPattern.MatchString(e.Version) || strings.Contains(e.Version, "..")):
			return fmt.Errorf("%w: version %.80q", ErrInvalid, e.Version)
		}
		// GitHub ignores case in names. An id has no slash, so the two kinds cannot clash.
		key := strings.ToLower(e.ID + e.Repo)
		if seen[key] {
			return fmt.Errorf("%w: %s is listed twice", ErrInvalid, key)
		}
		seen[key] = true
	}
	return nil
}

// visible reports whether r shows up on its own, unlike spaces, accents and zero-width characters.
func visible(r rune) bool { return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S) }

// checkText accepts one line of text. Besides control characters it refuses those that reorder text or break lines, because a stranger's pack could use them to show a name that is not the real one.
func checkText(field, s string, limit int) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("%w: the %s is not UTF-8", ErrInvalid, field)
	}
	if n := utf8.RuneCountInString(s); n > limit {
		return fmt.Errorf("%w: the %s has %d characters, the limit is %d", ErrInvalid, field, n, limit)
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == 0x061c || r == 0x200e || r == 0x200f || r >= 0x2028 && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return fmt.Errorf("%w: the %s has the control character %U", ErrInvalid, field, r)
		}
	}
	return nil
}
