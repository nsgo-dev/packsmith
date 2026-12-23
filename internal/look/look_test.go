package look

import "testing"

func TestArt(t *testing.T) {
	for _, id := range []string{"dungeon", "leveling", "full", "light", "healer"} {
		if Cover(id) == nil || Scene(id) == nil {
			t.Errorf("%s has no artwork", id)
		}
	}
}
