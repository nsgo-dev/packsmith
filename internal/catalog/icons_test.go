package catalog

import (
	"bytes"
	"image/png"
	"testing"
)

func TestPictures(t *testing.T) {
	c := mustBuiltin(t)
	for id := range icons() {
		if _, ok := c.Addon(id); !ok {
			t.Errorf("%s.png belongs to no addon", id)
		}
		if _, ok := InfoOf(id); !ok {
			t.Errorf("icons.json lacks %s: run cmd/genicons", id)
		}
		im, err := png.DecodeConfig(bytes.NewReader(Picture(id)))
		if err != nil || im.Width != im.Height || im.Width > 160 {
			t.Errorf("%s.png: %+v, %v", id, im, err)
		}
	}
	for _, a := range c.Addons {
		if a.Icon != "" && Picture(a.ID) == nil {
			t.Errorf("%s has no picture: run cmd/genicons", a.ID)
		}
	}
	if Picture("no-such-addon") != nil {
		t.Error("an unknown addon has a picture")
	}
}
