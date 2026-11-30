//go:build linux || darwin || windows

package glyph

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// ligatureFontPath finds one of the coding fonts that ship code ligatures in calt.
// The repo has no ligature font in testdata, so the test uses one the machine
// has and skips otherwise (same approach as the SF variable-font tests).
func ligatureFontPath(t *testing.T) string {
	t.Helper()
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, "Library/Fonts/FiraCodeNerdFont-Regular.ttf"),
		filepath.Join(home, "Library/Fonts/JetBrainsMono[wght].ttf"),
		"/usr/share/fonts/truetype/firacode/FiraCode-Regular.ttf",
		"/usr/share/fonts/TTF/FiraCode-Regular.ttf",
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skip("needs a font with code ligatures (Fira Code or JetBrains Mono)")
	return ""
}

// shapedIDs returns the glyph IDs f produces for text.
func shapedIDs(t *testing.T, f ftFont, text string) []uint32 {
	t.Helper()
	buf := f.shape(text)
	if buf == nil {
		t.Fatalf("shape(%q) returned nil", text)
	}
	defer releaseShapeBuffer(buf)
	ids := make([]uint32, len(buf.Info))
	for i, in := range buf.Info {
		ids[i] = uint32(in.Glyph)
	}
	return ids
}

// TestFTFontFeaturesDisableLigatures is the regression test for user
// OpenType features being dropped before HarfBuzz. With liga/calt off, a
// ligature sequence must shape to the same glyphs as its characters shaped
// one at a time; with defaults it must not.
func TestFTFontFeaturesDisableLigatures(t *testing.T) {
	path := ligatureFontPath(t)
	plain := openFTFont(path, 16, varSpec{})
	if plain.face == nil {
		t.Fatal("font did not load")
	}
	off := plain
	off.feats = shapingFeatures(&FontFeatures{OpenTypeFeatures: []FontFeature{
		{"liga", 0}, {"calt", 0}, {"clig", 0}, {"dlig", 0},
	}})

	for _, text := range []string{"->", "===", "!="} {
		var single []uint32
		for _, r := range text {
			single = append(single, shapedIDs(t, plain, string(r))...)
		}
		if got := shapedIDs(t, plain, text); slices.Equal(got, single) {
			t.Errorf("%q: default shaping shows no ligature; font unsuitable", text)
		}
		if got := shapedIDs(t, off, text); !slices.Equal(got, single) {
			t.Errorf("%q with ligatures off = %v, want %v", text, got, single)
		}
	}
}

func TestShapingFeatures(t *testing.T) {
	if got := shapingFeatures(nil); got != nil {
		t.Errorf("nil features = %v, want nil", got)
	}
	// subs/sups are synthesized by size, so HarfBuzz must not see them.
	got := shapingFeatures(&FontFeatures{OpenTypeFeatures: []FontFeature{
		{"subs", 1}, {"sups", 1}, {"bad", 1}, {"toolong", 1}, {"tnum", 1},
	}})
	if len(got) != 1 || got[0].Value != 1 {
		t.Errorf("got %+v, want only tnum", got)
	}
}
