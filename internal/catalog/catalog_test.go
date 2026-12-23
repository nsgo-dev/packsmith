package catalog

import (
	"strings"
	"testing"
)

func TestBuiltin(t *testing.T) {
	c, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.Packs {
		if got := len(c.AddonsOf(p)); got != len(p.Addons) {
			t.Errorf("pack %s resolves %d addons, want %d", p.ID, got, len(p.Addons))
		}
	}
}

func TestParseRejects(t *testing.T) {
	addon := `{"id":"a","name":"A","github":"o/r","summary":{"en":"s"}}`
	for name, data := range map[string]string{
		"schema":     `{"schema":2}`,
		"repository": `{"schema":1,"addons":[{"id":"a","name":"A","github":"../../x","summary":{"en":"s"}}]}`,
		"duplicate":  `{"schema":1,"addons":[` + addon + `,` + addon + `]}`,
		"unknown":    `{"schema":1,"addons":[` + addon + `],"packs":[{"id":"p","name":{"en":"P"},"addons":["b"]}]}`,
		"icon":       `{"schema":1,"addons":[{"id":"a","name":"A","github":"o/r","icon":"https://example.com/a.png","summary":{"en":"s"}}]}`,
		"json":       `{`,
	} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: parsed, want an error", name)
		}
	}
}

func TestTextFallsBackToEnglish(t *testing.T) {
	if got := (Text{"en": "Light"}).In("zh-Hans"); !strings.EqualFold(got, "light") {
		t.Fatalf("got %q", got)
	}
}
