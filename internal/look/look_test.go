package look

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestColors(t *testing.T) {
	dark, light := OwnWorld(300).Dark, OwnWorld(60).Light
	own, quests := OwnColors(180), Tone{Hue: 74, Amount: 1}
	in, _ := Tone{Hue: 271, Amount: 1}.Plinth(true)
	stops, veil := Tone{Hue: 271, Amount: 1}.Hero()
	for name, tt := range map[string]struct {
		got  core.Color
		want uint32
	}{
		"own ground": {dark.Ground, 0x121017}, "own card": {dark.Card, 0x1F1C25}, "own glow": {dark.Glow, 0x2E1F46}, "own light": {light.Ground, 0xF4EEEA},
		"cover": {own.Cover, 0x002822}, "scene": {own.Scene, 0x00231E}, "glow": {own.Glow, 0x015A4F}, "tile": {own.Tile, 0x1D4841},
		"category": {CategoryTile(80, true), 0x3B2B0D}, "sign": {CategorySign(80, false), 0x976B03},
		"token": {quests.Token(), 0x2F2416}, "hero": {stops[2], 0x5465A2}, "veil": {veil, 0x161C33}, "plinth": {in, 0x444E70},
	} {
		if want := core.RGB(tt.want); tt.got != want {
			t.Errorf("%s: got %08x, want %08x", name, uint32(tt.got), uint32(want))
		}
	}
}

func TestHues(t *testing.T) {
	for in, want := range map[float64]float64{74: 74, 100: 74, 113: 140, 139: 140, 140: 140, 10: 10} {
		if got := Hue(in); got != want {
			t.Errorf("Hue(%v) = %v, want %v", in, got, want)
		}
	}
	if a, b := LetterHue(80, "quickquest"), LetterHue(80, "quester"); a == b || a < 56 || a > 104 {
		t.Errorf("letter hues %v and %v", a, b)
	}
	if h := LetterHue(5, "a"); h < 0 || h >= 360 {
		t.Errorf("hue %v is off the circle", h)
	}
}

func TestArt(t *testing.T) {
	for id := range Worlds {
		if id != "" && (Cover(id) == nil || Scene(id) == nil) {
			t.Errorf("%s has no artwork", id)
		}
	}
	for _, id := range []string{"checkup", "backups", "history", "settings"} {
		if Cover(id) == nil {
			t.Errorf("%s has no cover", id)
		}
	}
}
