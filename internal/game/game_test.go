package game

import "testing"

// TestLoads checks each version against the patch it runs and against those of all others.
func TestLoads(t *testing.T) {
	patches := map[string]string{"forever": "1.60.1", "retail": "12.1.7", "classic": "5.5.4", "anniversary": "2.5.6", "era": "1.15.9", "titan": "3.80.2"}
	numbers := map[string]int{"forever": 16001, "retail": 120107, "classic": 50504, "anniversary": 20506, "era": 11509, "titan": 38002}
	for _, v := range All {
		for id := range patches {
			if got := v.Loads(numbers[id]); got != (v.ID == id) {
				t.Errorf("%s loads %d: %v", v.ID, numbers[id], got)
			}
			if got := v.LoadsPatch(patches[id]); got != (v.ID == id) {
				t.Errorf("%s loads %s: %v", v.ID, patches[id], got)
			}
		}
		for _, patch := range []string{"", "1", "x.60.1", "1.60.1.7", "1.-60.1"} {
			if v.LoadsPatch(patch) {
				t.Errorf("%s loads %q", v.ID, patch)
			}
		}
		if got, ok := ByCode(v.Code); !ok || got != v {
			t.Errorf("%s is found as %v", v.Code, got)
		}
	}
	if !Forever.LoadsPatch("1.60") {
		t.Error("a patch without its last part is unknown")
	}
	// An addon of an earlier expansion is outdated on retail.
	if Retail.Loads(110207) {
		t.Error("retail loads an addon of the expansion before")
	}
	if _, ok := ByCode("wowt"); ok {
		t.Error("the test realm passes for a version")
	}
}
