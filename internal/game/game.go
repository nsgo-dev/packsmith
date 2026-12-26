// Package game lists the versions of World of Warcraft that Packsmith knows, and how each is told apart on disk and in releases.
package game

import (
	"strconv"
	"strings"
)

// Version is one of the games Battle.net installs side by side. An addon made for one does not load in another.
type Version struct {
	ID     string // How Packsmith's own files name it.
	Dir    string // Its folder in the World of Warcraft folder.
	Code   string // Its Battle.net product, on the last line of .flavor.info.
	Flavor string // How addon packagers name it in release.json.
	// The interface numbers it loads, from low up to but without high.
	low, high int
}

// The interface numbers follow the expansion each version has reached. When Blizzard moves one on, its range and Flavor move too.
var (
	Forever     = Version{ID: "forever", Dir: "_forever_", Code: "wowf", Flavor: "forever", low: 16000, high: 17000}
	Retail      = Version{ID: "retail", Dir: "_retail_", Code: "wow", Flavor: "mainline", low: 120000, high: 1000000}
	Classic     = Version{ID: "classic", Dir: "_classic_", Code: "wow_classic", Flavor: "mists", low: 50000, high: 60000}
	Anniversary = Version{ID: "anniversary", Dir: "_anniversary_", Code: "wow_anniversary", Flavor: "bcc", low: 20000, high: 30000}
	Era         = Version{ID: "era", Dir: "_classic_era_", Code: "wow_classic_era", Flavor: "classic", low: 11000, high: 12000}
	Titan       = Version{ID: "titan", Dir: "_classic_titan_", Code: "wow_classic_titan", Flavor: "titan", low: 38000, high: 39000}
)

// All is every version, in the order they are offered.
var All = []Version{Forever, Retail, Classic, Anniversary, Era, Titan}

// ByCode returns the version with this Battle.net product. Test realms and betas have codes of their own and are not among them.
func ByCode(code string) (Version, bool) {
	for _, v := range All {
		if v.Code == code {
			return v, true
		}
	}
	return Version{}, false
}

// Loads reports whether v loads an addon made for this interface number, such as 16001.
func (v Version) Loads(number int) bool { return v.low <= number && number < v.high }

// LoadsPatch is Loads for a patch as players write it, such as 1.60.1.
func (v Version) LoadsPatch(patch string) bool {
	parts := strings.Split(patch, ".")
	if len(parts) > 3 {
		return false
	}
	number := 0
	for i := range 3 {
		n := 0
		if i < len(parts) {
			var err error
			if n, err = strconv.Atoi(parts[i]); err != nil || n < 0 || n > 99 {
				return false
			}
		}
		number = number*100 + n
	}
	return v.Loads(number)
}
