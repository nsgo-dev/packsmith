package catalog

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/packsmith/internal/game"
)

func mustBuiltin(t *testing.T) Catalog {
	t.Helper()
	c, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ids(addons []Addon) []string {
	out := make([]string, len(addons))
	for i, a := range addons {
		out[i] = a.ID
	}
	return out
}

// sample is a small valid catalog that tests change.
func sample() Catalog {
	text := Text{"en": "x"}
	addon := func(id, folder string) Addon {
		return Addon{ID: id, Name: strings.ToUpper(id), GitHub: "o/" + id, Category: "bags", Summary: text, Folders: []string{folder}}
	}
	return Catalog{
		Schema:     Schema,
		Categories: []Category{{ID: "bags", Name: Text{"en": "Bags", "zh-Hans": "背包"}}},
		Addons:     []Addon{addon("a", "A"), addon("b", "B"), addon("c", "C")},
		Packs:      []Pack{{ID: "p", Name: text, Summary: text, Addons: []string{"a"}}},
	}
}

func parse(t *testing.T, c Catalog) (Catalog, error) {
	t.Helper()
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return Parse(data)
}

func TestBuiltin(t *testing.T) {
	c := mustBuiltin(t)
	translated := func(what string, texts ...Text) {
		for _, s := range texts {
			if s["en"] == "" || s["zh-Hans"] == "" {
				t.Errorf("%s is not in both languages: %v", what, s)
			}
		}
	}
	last := 0
	for _, a := range c.Addons {
		translated(a.ID, a.Summary)
		if a.Note != nil {
			translated(a.ID, a.Note)
		}
		i := slices.IndexFunc(c.Categories, func(g Category) bool { return g.ID == a.Category })
		if i < last {
			t.Errorf("%s is out of the category order", a.ID)
		}
		last = i
		if got, ok := c.Match(a.Folders); !ok || got.ID != a.ID {
			t.Errorf("the folders of %s match %q", a.ID, got.ID)
		}
	}
	for _, g := range c.Categories {
		translated(g.ID, g.Name)
		if len(c.Search("", g.ID, "en")) == 0 {
			t.Errorf("category %s is empty", g.ID)
		}
	}
	for _, p := range c.Packs {
		translated(p.ID, p.Name, p.Summary)
		if got := len(c.AddonsOf(p)); got != len(p.Addons) {
			t.Errorf("pack %s resolves %d addons, want %d", p.ID, got, len(p.Addons))
		}
	}
	for _, u := range c.Unavailable {
		translated(u.Name, u.Reason)
	}
	if p, ok := c.Pack("full"); !ok || !slices.Equal(p.Addons, []string{"ellesmereui", "questie", "bigwigs", "littlewigs"}) {
		t.Errorf("full pack is %v", p.Addons)
	}
}

// TestAssetPatterns checks each pattern against the file its author published for Forever and against another name it must refuse.
func TestAssetPatterns(t *testing.T) {
	c := mustBuiltin(t)
	for id, names := range map[string][2]string{
		"healbot":                  {"HealBot_26.12.18.zip", "HealBot_26.12.18.zip.sig"},
		"pawn":                     {"Pawn-2.14.12-Forever.zip", "Pawn-2.14.12.zip"},
		"spell-activation-overlay": {"SpellActivationOverlay-3.2.5-forever.zip", "SpellActivationOverlay-3.2.5-universal.zip"},
		"tiptac":                   {"TipTac-v26.11.11-release-Forever.zip", "TipTac-v26.11.11-release-Vanilla.zip"},
	} {
		a, _ := c.Addon(id)
		p := regexp.MustCompile(a.Asset)
		if a.Asset == "" || !p.MatchString(names[0]) || p.MatchString(names[1]) {
			t.Errorf("%s: pattern %q", id, a.Asset)
		}
	}
}

// TestVersionPatterns checks the patterns for authors who publish a file of another name for each version of the game.
func TestVersionPatterns(t *testing.T) {
	c := mustBuiltin(t)
	pawn, _ := c.Addon("pawn")
	files := map[game.Version]string{
		game.Forever: "Pawn-2.14.12-Forever.zip", game.Retail: "Pawn-2.14.12.zip", game.Classic: "Pawn-2.14.12-Pandaria.zip",
		game.Anniversary: "Pawn-2.14.12-BurningCrusade.zip", game.Era: "Pawn-2.14.12-Classic.zip",
	}
	for v := range files {
		p := regexp.MustCompile(pawn.AssetFor(v))
		for other, file := range files {
			if p.MatchString(file) != (other == v) {
				t.Errorf("%s: pattern %q and %s", v.ID, p, file)
			}
		}
	}
	// An addon without a pattern for a version uses the one it has.
	if healbot, _ := c.Addon("healbot"); healbot.AssetFor(game.Retail) != healbot.Asset || healbot.Asset == "" {
		t.Errorf("healbot has the pattern %q", healbot.AssetFor(game.Retail))
	}
}

func TestParseRejects(t *testing.T) {
	if _, err := parse(t, sample()); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(c *Catalog){
		"schema":                func(c *Catalog) { c.Schema = 1 },
		"addon id":              func(c *Catalog) { c.Addons[0].ID = "A b" },
		"duplicate":             func(c *Catalog) { c.Addons[1].ID = "a" },
		"repository":            func(c *Catalog) { c.Addons[0].GitHub = "../../x" },
		"summary":               func(c *Catalog) { c.Addons[0].Summary = Text{"zh-Hans": "x"} },
		"note":                  func(c *Catalog) { c.Addons[0].Note = Text{"zh-Hans": "x"} },
		"icon":                  func(c *Catalog) { c.Addons[0].Icon = "https://example.com/a.png" },
		"category":              func(c *Catalog) { c.Addons[0].Category = "x" },
		"repeated category":     func(c *Catalog) { c.Categories = append(c.Categories, c.Categories[0]) },
		"no folders":            func(c *Catalog) { c.Addons[0].Folders = nil },
		"folder path":           func(c *Catalog) { c.Addons[0].Folders = []string{"../A"} },
		"shared folder":         func(c *Catalog) { c.Addons[1].Folders = []string{"B", "a"} },
		"asset pattern":         func(c *Catalog) { c.Addons[0].Asset = "^(.zip$" },
		"loose asset pattern":   func(c *Catalog) { c.Addons[0].Asset = "A.zip" },
		"version pattern":       func(c *Catalog) { c.Addons[0].Assets = map[string]string{"retail": "^(.zip$"} },
		"loose version pattern": func(c *Catalog) { c.Addons[0].Assets = map[string]string{"retail": "A.zip"} },
		"unknown version":       func(c *Catalog) { c.Addons[0].Assets = map[string]string{"x": "^A.zip$"} },
		"second Forever":        func(c *Catalog) { c.Addons[0].Assets = map[string]string{"forever": "^A.zip$"} },
		"unknown require":       func(c *Catalog) { c.Addons[0].Requires = []string{"x"} },
		"own require":           func(c *Catalog) { c.Addons[0].Requires = []string{"a"} },
		"circle": func(c *Catalog) {
			c.Addons[0].Requires, c.Addons[1].Requires, c.Addons[2].Requires = []string{"b"}, []string{"c"}, []string{"a"}
		},
		"unknown conflict":   func(c *Catalog) { c.Addons[0].Conflicts = []string{"x"} },
		"own conflict":       func(c *Catalog) { c.Addons[0].Conflicts = []string{"a"} },
		"required conflict":  func(c *Catalog) { c.Addons[0].Requires, c.Addons[1].Conflicts = []string{"b"}, []string{"a"} },
		"conflicting needs":  func(c *Catalog) { c.Addons[0].Requires, c.Addons[1].Conflicts = []string{"b", "c"}, []string{"c"} },
		"pack summary":       func(c *Catalog) { c.Packs[0].Summary = nil },
		"pack addon":         func(c *Catalog) { c.Packs[0].Addons = []string{"x"} },
		"pack repeat":        func(c *Catalog) { c.Packs[0].Addons = []string{"a", "a"} },
		"pack require":       func(c *Catalog) { c.Addons[0].Requires = []string{"b"} },
		"pack version":       func(c *Catalog) { c.Packs[0].Versions = map[string][]string{"x": {"a"}} },
		"pack version none":  func(c *Catalog) { c.Packs[0].Versions = map[string][]string{"retail": {}} },
		"pack version addon": func(c *Catalog) { c.Packs[0].Versions = map[string][]string{"retail": {"x"}} },
		"pack conflict":      func(c *Catalog) { c.Packs[0].Addons, c.Addons[1].Conflicts = []string{"a", "b"}, []string{"a"} },
		"alternative": func(c *Catalog) {
			c.Unavailable = []Unavailable{{Name: "X", Reason: Text{"en": "x"}, Use: []string{"x"}}}
		},
		"reason": func(c *Catalog) { c.Unavailable = []Unavailable{{Name: "X"}} },
		"taken name": func(c *Catalog) {
			c.Unavailable = []Unavailable{{Name: "X", Aliases: []string{"a"}, Reason: Text{"en": "x"}}}
		},
	} {
		c := sample()
		change(&c)
		if _, err := parse(t, c); err == nil {
			t.Errorf("%s: parsed, want an error", name)
		}
	}
	if _, err := Parse([]byte("{")); err == nil {
		t.Error("broken JSON parsed")
	}
}

func TestConflictsAreSymmetric(t *testing.T) {
	c := mustBuiltin(t)
	for _, a := range c.Addons {
		for _, id := range a.Conflicts {
			if b, _ := c.Addon(id); !slices.Contains(b.Conflicts, a.ID) {
				t.Errorf("%s conflicts with %s but not the other way", a.ID, id)
			}
		}
	}
	bigwigs, _ := c.Addon("bigwigs")
	if !slices.Equal(bigwigs.Conflicts, []string{"bigfoot", "dbm"}) {
		t.Errorf("bigwigs conflicts with %v", bigwigs.Conflicts)
	}
}

func TestSearch(t *testing.T) {
	c := mustBuiltin(t)
	for _, tt := range []struct {
		query, category, lang string
		first                 string
	}{
		{"questie", "", "en", "questie"},
		{"  BIGWIGS ", "", "en", "bigwigs"},
		{"dbm", "", "en", "dbm"},
		{"all things", "", "en", "allthethings"},
		{"背包", "", "zh-Hans", "betterbags"},
		{"背包", "", "en", "betterbags"},
		{"姓名板", "", "zh-Hans", "plater"},
		{"funkydude/badboy", "", "en", "badboy"},
		{"", "bags", "en", "betterbags"},
		{"nevcairiel", "bags", "en", "inventorian"},
		{"healbot", "bags", "en", ""},
		// Players know these by their folder or type them with a curly apostrophe.
		{"totalRP3", "", "en", "total-rp-3"},
		{"SkillUpForever", "", "zh-Hans", "skillup-forever"},
		{"what’s training", "", "en", "whats-training"},
		{"elvui", "", "zh-Hans", "elvui"},
		{"cell", "", "zh-Hans", "cell"},
		{"no such addon", "", "en", ""},
	} {
		got := ids(c.Search(tt.query, tt.category, tt.lang))
		if tt.first == "" && len(got) != 0 || tt.first != "" && (len(got) == 0 || got[0] != tt.first) {
			t.Errorf("%q in %q: got %v, want %q first", tt.query, tt.category, got, tt.first)
		}
	}
	if got := len(c.Search(" ", "", "en")); got != len(c.Addons) {
		t.Errorf("an empty search finds %d addons, want all %d", got, len(c.Addons))
	}
}

func TestSearchRanksNamesFirst(t *testing.T) {
	c := sample()
	c.Addons[0].Summary = Text{"en": "for mail", "zh-Hans": "邮件"}
	c.Addons[1].Name = "Big Mail"
	c.Addons[2].Name = "Mailbox"
	if got := ids(c.Search("mail", "", "en")); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Errorf("got %v", got)
	}
	c.Addons[1].Summary = Text{"en": "x", "zh-Hans": "mail"}
	c.Addons[1].Name, c.Addons[2].Name = "B", "C"
	if got := ids(c.Search("mail", "", "zh-Hans")); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("the language in use does not come first: %v", got)
	}
}

func TestSearchUnavailable(t *testing.T) {
	c := mustBuiltin(t)
	for query, want := range map[string]string{"weakauras": "WeakAuras", "weak  auras": "WeakAuras", "omnicc": "OmniCC", "details": "Details!", "bagnon": "Bagnon", "atlasloot": "AtlasLoot", "auctionator": "Auctionator", "TOMTOM": "TomTom", "tsm": "TradeSkillMaster", "kui": "Kui Nameplates", "伤害统计": "Details!"} {
		got := c.SearchUnavailable(query)
		if len(got) == 0 || got[0].Name != want || len(got[0].Use) == 0 {
			t.Errorf("%q: got %v, want %s with an alternative", query, got, want)
		}
	}
	if got := append(c.SearchUnavailable(" "), c.SearchUnavailable("questie")...); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestMatch(t *testing.T) {
	c := mustBuiltin(t)
	for name, tt := range map[string]struct {
		folders []string
		want    string
	}{
		"case":               {[]string{"questie"}, "questie"},
		"some folders gone":  {[]string{"DBM-Core", "DBM-GUI"}, "dbm"},
		"addon with modules": {[]string{"DBM-Party-Forever", "DBM-Party-BC", "DBM-Party-MoP", "DBM-Raids-Forever", "DBM-Core"}, "dbm"},
		"module alone":       {[]string{"LittleWigs"}, "littlewigs"},
		"unknown beside":     {[]string{"Something", "Plater"}, "plater"},
		"leftover":           {[]string{"Dominos_Cast"}, ""},
		"similar name":       {[]string{"Questie2"}, ""},
		"nothing":            {nil, ""},
	} {
		got, ok := c.Match(tt.folders)
		if got.ID != tt.want || ok != (tt.want != "") {
			t.Errorf("%s: got %q, %v", name, got.ID, ok)
		}
	}
}

func TestWithRequires(t *testing.T) {
	c := mustBuiltin(t)
	for _, tt := range []struct{ ids, want []string }{
		{[]string{"littlewigs", "bigwigs"}, []string{"bigwigs", "littlewigs"}},
		{[]string{"guidelime"}, []string{"questie", "guidelime"}},
		{[]string{"plater", "dbm-pvp", "unknown", "dbm-raids", "plater"}, []string{"plater", "dbm", "dbm-pvp", "dbm-raids"}},
		{nil, nil},
	} {
		if got := c.WithRequires(tt.ids); !slices.Equal(got, tt.want) {
			t.Errorf("%v: got %v, want %v", tt.ids, got, tt.want)
		}
	}
}

func TestLookup(t *testing.T) {
	c := sample()
	if a, ok := c.Addon("b"); !ok || a.ID != "b" {
		t.Error("addon b not found")
	}
	if _, ok := c.Addon("x"); ok {
		t.Error("addon x found")
	}
	if p, ok := c.Pack("p"); !ok || p.ID != "p" {
		t.Error("pack p not found")
	}
	if _, ok := c.Pack("x"); ok {
		t.Error("pack x found")
	}
}

func TestTextFallsBackToEnglish(t *testing.T) {
	if got := (Text{"en": "Light"}).In("zh-Hans"); got != "Light" {
		t.Fatalf("got %q", got)
	}
}

func TestRepoFor(t *testing.T) {
	c := sample()
	c.Addons[1].GitHub, c.Addons[1].Gitee = "", map[string]string{"era": "o/b_era"}
	c, err := parse(t, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		id         string
		v          game.Version
		repo, page string
	}{
		{"a", game.Era, "o/a", "https://github.com/o/a"},
		{"b", game.Era, "o/b_era", "https://gitee.com/o/b_era"},
		{"b", game.Forever, "", ""},
	} {
		a, _ := c.Addon(tt.id)
		if _, page := a.PageFor(tt.v); a.RepoFor(tt.v) != tt.repo || page != tt.page {
			t.Errorf("%s for %s: %q, %q", tt.id, tt.v.ID, a.RepoFor(tt.v), page)
		}
	}
	for name, change := range map[string]func(a *Addon){
		"no repository":   func(a *Addon) { a.GitHub = "" },
		"both sites":      func(a *Addon) { a.Gitee = map[string]string{"era": "o/a"} },
		"unknown version": func(a *Addon) { a.GitHub, a.Gitee = "", map[string]string{"x": "o/a"} },
		"no owner":        func(a *Addon) { a.GitHub, a.Gitee = "", map[string]string{"era": "a"} },
	} {
		c := sample()
		change(&c.Addons[0])
		if _, err := parse(t, c); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
