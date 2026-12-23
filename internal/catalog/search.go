package catalog

import (
	"cmp"
	"slices"
	"strings"
)

// Search returns the addons of a category that match every word of query, the best match first. An empty category means all of them, an empty query matches everything. Names count most, then the category, so a search for bags puts bag addons before a whole interface that has bags too. Summaries in lang count more than those in other languages.
func (c Catalog) Search(query, category, lang string) []Addon {
	whole := normal(query)
	words := strings.Fields(whole)
	type hit struct {
		addon Addon
		rank  int
	}
	var hits []hit
	for _, a := range c.Addons {
		if category != "" && a.Category != category {
			continue
		}
		rank := 0
		if name := strings.ToLower(a.Name); name != whole && a.ID != whole {
			for _, w := range words {
				rank = max(rank, c.rank(a, name, w, lang))
			}
		}
		if rank < noMatch {
			hits = append(hits, hit{a, rank})
		}
	}
	slices.SortStableFunc(hits, func(x, y hit) int { return cmp.Compare(x.rank, y.rank) })
	out := make([]Addon, len(hits))
	for i, h := range hits {
		out[i] = h.addon
	}
	return out
}

const noMatch = 7

// rank says where in an addon a word is found, from 1 for the start of the name to noMatch. The main folder counts as a name, because it is what players see on disk.
func (c Catalog) rank(a Addon, name, word, lang string) int {
	in := func(s string) bool { return strings.Contains(strings.ToLower(s), word) }
	category := slices.IndexFunc(c.Categories, func(g Category) bool { return g.ID == a.Category })
	switch {
	case strings.HasPrefix(name, word):
		return 1
	case in(name) || in(a.ID) || in(a.Folders[0]):
		return 2
	case category >= 0 && anyText(c.Categories[category].Name, in):
		return 3
	case in(a.Summary.In(lang)):
		return 4
	case in(a.GitHub):
		return 5
	case anyText(a.Summary, in):
		return 6
	}
	return noMatch
}

func anyText(t Text, match func(string) bool) bool {
	for _, s := range t {
		if match(s) {
			return true
		}
	}
	return false
}

// normal prepares what a player typed. Text fields turn an apostrophe into a curly one.
func normal(query string) string {
	return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(query), " ")), "’", "'")
}

// SearchUnavailable returns the known addons that cannot be installed and whose name or alias holds query, first those where one starts with it. An empty query finds none.
func (c Catalog) SearchUnavailable(query string) []Unavailable {
	query = normal(query)
	if query == "" {
		return nil
	}
	var first, rest []Unavailable
	for _, u := range c.Unavailable {
		names := strings.ToLower(u.Name + "\n" + strings.Join(u.Aliases, "\n"))
		switch {
		case strings.Contains("\n"+names, "\n"+query):
			first = append(first, u)
		case strings.Contains(names, query):
			rest = append(rest, u)
		}
	}
	return append(first, rest...)
}
