package packs

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func sample() Pack {
	return Pack{
		Schema: Schema,
		Name:   "周末团本 <Raid> & more",
		Author: "Mo",
		Notes:  "Boss timers first.",
		Entries: []Entry{
			{ID: "questie"},
			{ID: "bigwigs", Version: "v371.2"},
			{Repo: "Owner-1/Some.Addon_x", Version: "1.15.8-2"},
		},
	}
}

func many(n int) []Entry {
	out := make([]Entry, n)
	for i := range out {
		out[i].ID = fmt.Sprintf("addon-%d", i)
	}
	return out
}

func TestCodeRoundTrip(t *testing.T) {
	p := sample()
	p.ID = "my-0123456789abcdef"
	code, err := Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(code, "PSM1:") {
		t.Fatalf("code %q has no prefix", code)
	}
	wrapped := " \t\r\n" + code[:3] + "\n" + code[3:30] + "\r\n" + code[30:] + "\n\n "
	for _, in := range []string{code, wrapped} {
		got, err := Decode(in)
		if err != nil {
			t.Fatal(err)
		}
		if want := sample(); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}

func TestSchemaIsFilledIn(t *testing.T) {
	p := sample()
	p.Schema = 0
	code, err := Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Decode(code); err != nil || got.Schema != Schema {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// The largest pack that passes validation, with nothing for the compressor to find, must still fit every size limit.
func TestLargestPackFits(t *testing.T) {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	r := rand.New(rand.NewPCG(1, 2))
	random := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = letters[r.IntN(len(letters))]
		}
		return string(b)
	}
	p := Pack{Schema: Schema, Name: strings.Repeat("<", maxName), Author: strings.Repeat("&", maxName), Notes: strings.Repeat(">", maxNotes)}
	for range MaxEntries {
		p.Entries = append(p.Entries, Entry{Repo: random(39) + "/" + random(100), Version: random(maxVersion)})
	}
	code, err := Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Decode(code); err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("round trip failed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "big"+Ext)
	if err := WriteFile(path, p); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFile(path); err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("file round trip failed: %v", err)
	}
}

func TestDecodeRefusesEveryChangedCharacter(t *testing.T) {
	code, err := Encode(sample())
	if err != nil {
		t.Fatal(err)
	}
	for i := range code {
		other := byte('A')
		if code[i] == other {
			other = 'B'
		}
		if _, err := Decode(code[:i] + string(other) + code[i+1:]); !errors.Is(err, ErrDamaged) {
			t.Fatalf("character %d changed: got %v", i, err)
		}
		if _, err := Decode(code[:i]); !errors.Is(err, ErrDamaged) {
			t.Fatalf("cut at %d: got %v", i, err)
		}
	}
}

func TestDecodeRefuses(t *testing.T) {
	good, err := Encode(sample())
	if err != nil {
		t.Fatal(err)
	}
	bomb := `{"schema":1,"name":"` + strings.Repeat("a", 5<<20) + `"}`
	for name, c := range map[string]struct {
		code string
		want error
	}{
		"empty":             {"", ErrDamaged},
		"not a code":        {"https://github.com/o/r", ErrDamaged},
		"prefix only":       {"PSM1:", ErrDamaged},
		"no version":        {"PSM:" + good[5:], ErrDamaged},
		"version zero":      {"PSM0:" + good[5:], ErrDamaged},
		"padded version":    {"PSM01:" + good[5:], ErrDamaged},
		"lower case":        {"psm1:" + good[5:], ErrDamaged},
		"space inside":      {good[:20] + " " + good[20:], ErrDamaged},
		"base64 padding":    {good + "=", ErrDamaged},
		"trailing text":     {good + " thanks", ErrDamaged},
		"newer code":        {"PSM2:anything at all", ErrNewerVersion},
		"much newer code":   {"PSM99999999999999999999999:x", ErrNewerVersion},
		"newer schema":      {seal([]byte(`{"schema":2,"name":"A","entries":[{"id":"a"}],"extra":true}`)), ErrNewerVersion},
		"long input":        {"PSM1:" + strings.Repeat("A", maxCode), ErrTooLarge},
		"expands too far":   {seal([]byte(bomb)), ErrTooLarge},
		"data after stream": {frame(append(compress([]byte(`{"schema":1,"name":"A","entries":[{"id":"a"}]}`)), 0)), ErrDamaged},
	} {
		if _, err := Decode(c.code); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for name, data := range map[string]string{
		"not json":        `hello`,
		"null":            `null`,
		"no schema":       `{"name":"A","entries":[{"id":"a"}]}`,
		"two documents":   `{"schema":1,"name":"A","entries":[{"id":"a"}]}{}`,
		"unknown field":   `{"schema":1,"name":"A","entries":[{"id":"a"}],"settings":{}}`,
		"files":           `{"schema":1,"name":"A","entries":[{"id":"a","files":["x"]}]}`,
		"id":              `{"schema":1,"id":"my-0123456789abcdef","name":"A","entries":[{"id":"a"}]}`,
		"invalid UTF-8":   "{\"schema\":1,\"name\":\"\xff\",\"entries\":[{\"id\":\"a\"}]}",
		"traversal":       `{"schema":1,"name":"A","entries":[{"repo":"../x"}]}`,
		"address":         `{"schema":1,"name":"A","entries":[{"repo":"https://github.com/o/r"}]}`,
		"control in name": `{"schema":1,"name":"A\u0007","entries":[{"id":"a"}]}`,
	} {
		if _, err := parse([]byte(data)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: got %v, want ErrDamaged", name, err)
		}
	}
}

func TestValidation(t *testing.T) {
	entry := func(e ...Entry) func(*Pack) { return func(p *Pack) { p.Entries = e } }
	for name, c := range map[string]struct {
		change func(*Pack)
		want   error
	}{
		"newer schema":      {func(p *Pack) { p.Schema = 2 }, ErrNewerVersion},
		"negative schema":   {func(p *Pack) { p.Schema = -1 }, ErrInvalid},
		"no name":           {func(p *Pack) { p.Name = " " }, ErrInvalid},
		"long name":         {func(p *Pack) { p.Name = strings.Repeat("字", maxName+1) }, ErrInvalid},
		"line in name":      {func(p *Pack) { p.Name = "a\nb" }, ErrInvalid},
		"text direction":    {func(p *Pack) { p.Name = "a\u202eb" }, ErrInvalid},
		"direction mark":    {func(p *Pack) { p.Name = "a\u200f1" }, ErrInvalid},
		"arabic mark":       {func(p *Pack) { p.Author = "a\u061cb" }, ErrInvalid},
		"invisible name":    {func(p *Pack) { p.Name = "\u200b\u2060\ufeff" }, ErrInvalid},
		"empty accent name": {func(p *Pack) { p.Name = " \u0301" }, ErrInvalid},
		"version is a root": {entry(Entry{ID: "a", Version: "/1"}), ErrInvalid},
		"version is a URL":  {entry(Entry{ID: "a", Version: "https://x.example/1"}), ErrInvalid},
		"empty part":        {entry(Entry{ID: "a", Version: "a//b"}), ErrInvalid},
		"version ends in /": {entry(Entry{ID: "a", Version: "a/"}), ErrInvalid},
		"hidden part":       {entry(Entry{ID: "a", Version: "a/./b"}), ErrInvalid},
		"invalid UTF-8":     {func(p *Pack) { p.Name = "a\xff" }, ErrInvalid},
		"long author":       {func(p *Pack) { p.Author = strings.Repeat("a", maxName+1) }, ErrInvalid},
		"control in author": {func(p *Pack) { p.Author = "\x00" }, ErrInvalid},
		"long notes":        {func(p *Pack) { p.Notes = strings.Repeat("a", maxNotes+1) }, ErrInvalid},
		"control in notes":  {func(p *Pack) { p.Notes = "a\x1b[31m" }, ErrInvalid},
		"no entries":        {entry(), ErrInvalid},
		"too many entries":  {entry(many(MaxEntries + 1)...), ErrTooLarge},
		"empty entry":       {entry(Entry{Version: "1"}), ErrInvalid},
		"id and repo":       {entry(Entry{ID: "a", Repo: "o/r"}), ErrInvalid},
		"id is a path":      {entry(Entry{ID: "../a"}), ErrInvalid},
		"id upper case":     {entry(Entry{ID: "Questie"}), ErrInvalid},
		"id with line end":  {entry(Entry{ID: "a\n"}), ErrInvalid},
		"long id":           {entry(Entry{ID: strings.Repeat("a", 65)}), ErrInvalid},
		"same id twice":     {entry(Entry{ID: "a"}, Entry{ID: "a", Version: "1"}), ErrInvalid},
		"same repo twice":   {entry(Entry{Repo: "o/r"}, Entry{Repo: "O/R"}), ErrInvalid},
		"version is a path": {entry(Entry{ID: "a", Version: "../1"}), ErrInvalid},
		"dots in version":   {entry(Entry{ID: "a", Version: "1..2"}), ErrInvalid},
		"space in version":  {entry(Entry{ID: "a", Version: "1 2"}), ErrInvalid},
		"long version":      {entry(Entry{ID: "a", Version: strings.Repeat("1", maxVersion+1)}), ErrInvalid},
	} {
		p := sample()
		c.change(&p)
		if _, err := Encode(p); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	for _, repo := range []string{
		"owner", "/r", "o/", "o/r/x", "o/..", "o/.", "o\\r", "C:\\a", "/etc/passwd", "~/a", "o /r", "o/r?x", "o/r#x", "o/r.git", "o/R.GIT",
		"https://github.com/o/r", "github.com/o/r", "git@github.com:o/r", "-o/r", "o/%2e%2e", "o/r\n", strings.Repeat("a", 40) + "/r", "o/" + strings.Repeat("a", 101),
	} {
		p := sample()
		p.Entries = []Entry{{Repo: repo}}
		if _, err := Encode(p); !errors.Is(err, ErrInvalid) {
			t.Errorf("repo %q: got %v, want ErrInvalid", repo, err)
		}
	}
	// Names, owners and tags that exist: Questie's release tags hold a slash, and accounts managed by a company an underscore.
	p := sample()
	p.Name = "👨\u200d👩\u200d👧 团队"
	p.Entries = []Entry{{ID: "questie", Version: "bundle/v12.22.0+v1.1.16"}, {ID: "lootreserve", Version: "2026-12-17"}, {Repo: "some_corp/addon", Version: "12.1-030"}}
	if code, err := Encode(p); err != nil {
		t.Errorf("real names: %v", err)
	} else if _, err := Decode(code); err != nil {
		t.Errorf("real names do not come back: %v", err)
	}
	p = sample()
	p.Entries = many(MaxEntries)
	if _, err := Encode(p); err != nil {
		t.Errorf("%d entries: %v", MaxEntries, err)
	}
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "raid"+Ext)
	p := sample()
	p.ID = "my-0123456789abcdef"
	if err := WriteFile(path, p); err != nil {
		t.Fatal(err)
	}
	p.Name = "Second"
	if err := WriteFile(path, p); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := p
	want.ID = ""
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(p.ID)) || bytes.Contains(data, []byte(dir)) {
		t.Fatalf("the file carries the local id or path: %s", data)
	}

	p.Name = ""
	if err := WriteFile(path, p); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, data) {
		t.Fatal("a refused write changed the file")
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatalf("temporary files left: %v", files)
	}
}

func TestReadFileRefuses(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big"+Ext)
	if err := os.WriteFile(big, bytes.Repeat([]byte(" "), maxJSON+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(big); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big file: got %v", err)
	}
	if _, err := ReadFile(dir); !errors.Is(err, ErrDamaged) {
		t.Errorf("folder: got %v", err)
	}
	if _, err := ReadFile(filepath.Join(dir, "none")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v", err)
	}
}

func FuzzDecode(f *testing.F) {
	code, err := Encode(sample())
	if err != nil {
		f.Fatal(err)
	}
	f.Add([]byte(code))
	f.Add([]byte("PSM2:abc"))
	f.Add([]byte(" PSM1:\r\n"))
	f.Add([]byte(`{"schema":1,"name":"A","entries":[{"id":"a"},{"repo":"o/r","version":"1.0"}]}`))
	f.Add([]byte(`{"schema":1,"name":"\ud800","author":"<b>","notes":"\u2028","entries":[{"repo":"../r"}]}`))
	f.Add([]byte(`{"schema":2}`))
	f.Add(compress([]byte(`{"schema":1,"name":"A","entries":[{"id":"a"}]}`)))
	f.Fuzz(func(t *testing.T, data []byte) {
		// The checksum stops nearly every raw input, so the same bytes also go in behind a correct one: as the compressed part, and as the JSON inside it.
		for _, in := range []string{string(data), frame(data), seal(data)} {
			p, err := Decode(in)
			if err != nil {
				if !errors.Is(err, ErrDamaged) && !errors.Is(err, ErrNewerVersion) && !errors.Is(err, ErrTooLarge) {
					t.Fatalf("unexpected kind of error: %v", err)
				}
				continue
			}
			for _, e := range p.Entries {
				if strings.Contains(e.ID+e.Repo+e.Version, "..") || strings.Count(e.Repo, "/") > 1 || strings.ContainsAny(e.ID+e.Repo+e.Version, `\:`) {
					t.Fatalf("accepted entry %+v", e)
				}
			}
			again, err := Encode(p)
			if err != nil {
				t.Fatalf("a decoded pack does not encode: %v", err)
			}
			if q, err := Decode(again); err != nil || !reflect.DeepEqual(p, q) {
				t.Fatalf("round trip: got %+v, %v, want %+v", q, err, p)
			}
		}
	})
}

// The error goes on screen, so a stranger's pack must not be able to fill it.
func TestErrorsStayShort(t *testing.T) {
	long := strings.Repeat("x", 100_000)
	for _, data := range []string{
		`{"schema":1,"` + long + `":1}`,
		`{"schema":1,"name":"A","entries":[{"id":"` + long + `"}]}`,
		`{"schema":1,"name":"A","entries":[{"repo":"` + long + `"}]}`,
		`{"schema":1,"name":"A","entries":[{"id":"a","version":"` + long + `"}]}`,
	} {
		if _, err := parse([]byte(data)); err == nil || len(err.Error()) > 400 {
			t.Errorf("%.60s: the error is missing or too long", data)
		}
	}
}
