package catalog

import (
	"slices"
	"testing"
)

func TestBannedFolders(t *testing.T) {
	list, err := BannedFolders()
	if err != nil {
		t.Fatal(err)
	}
	match := func(folder string) bool {
		return slices.ContainsFunc(list, func(b Banned) bool { return b.Is(folder) })
	}
	for _, f := range []string{"BiaoGe", "biaoge", "BiaoGeX", "BiaoGeUpdater", "ZongLan", "TuanJian", "HanHua", "NinjaWatcher"} {
		if !match(f) {
			t.Errorf("%s is not listed", f)
		}
	}
	for _, f := range []string{"BGLite", "BGLite_Plus", "BiaoGe2", "Biao", "MyBiaoGe", ""} {
		if match(f) {
			t.Errorf("%s is listed", f)
		}
	}
	for _, b := range list {
		if b.Official != (b.Source == "https://wow.blizzard.cn/news/trr/20261029/43039_1318123.html") {
			t.Errorf("%s: official is %v for %s", b.Folder, b.Official, b.Source)
		}
	}
	c, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Addons {
		if slices.ContainsFunc(a.Folders, match) {
			t.Errorf("the catalog offers banned addon %s", a.ID)
		}
	}
}

func TestParseBannedRejects(t *testing.T) {
	good := `{"folder":"A","region":"cn","source":"https://example.com/n","date":"2026-10-29"}`
	if _, err := parseBanned([]byte("[" + good + "]")); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"json":     `[`,
		"repeated": `[` + good + `,{"folder":"a","region":"cn","source":"https://example.com/n","date":"2026-10-29"}]`,
		"folder":   `[{"folder":"../A","region":"cn","source":"https://example.com/n","date":"2026-10-29"}]`,
		"region":   `[{"folder":"A","source":"https://example.com/n","date":"2026-10-29"}]`,
		"source":   `[{"folder":"A","region":"cn","source":"x","date":"2026-10-29"}]`,
		"date":     `[{"folder":"A","region":"cn","source":"https://example.com/n","date":"October"}]`,
	} {
		if _, err := parseBanned([]byte(data)); err == nil {
			t.Errorf("%s: parsed, want an error", name)
		}
	}
}
