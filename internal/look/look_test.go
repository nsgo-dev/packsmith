package look

import "testing"

func TestArt(t *testing.T) {
	for _, id := range []string{"dungeon", "leveling", "full", "elvui-pack", "light", "healer"} {
		for _, dark := range []bool{false, true} {
			if Cover(id, dark) == nil || Scene(id, dark) == nil {
				t.Errorf("%s has no artwork, dark %v", id, dark)
			}
		}
	}
}
