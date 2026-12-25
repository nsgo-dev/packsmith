package look_test

import (
	"testing"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/look"
)

func TestArt(t *testing.T) {
	c, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.Packs {
		for _, dark := range []bool{false, true} {
			if look.Cover(p.ID, dark) == nil || look.Scene(p.ID, dark) == nil {
				t.Errorf("%s has no artwork, dark %v", p.ID, dark)
			}
		}
	}
	for _, f := range catalog.Fonts {
		for _, dark := range []bool{false, true} {
			if look.Font(f.ID, dark) == nil {
				t.Errorf("the font %s has no preview, dark %v", f.ID, dark)
			}
		}
	}
}
