//go:build linux || darwin || windows

package glyph

import (
	"testing"

	"github.com/go-text/typesetting/font"
)

// Semibold resolves to the semibold face, then the bold face, then the regular
// face. Italic styles follow the same order on the italic keys.
func TestResolveFontPathWeights(t *testing.T) {
	full := map[string]string{
		"F-Regular": "r", "F-Semibold": "s", "F-Bold": "b",
		"F-SemiboldItalic": "si", "F-BoldItalic": "bi",
	}
	boldOnly := map[string]string{"F-Regular": "r", "F-Bold": "b", "F-BoldItalic": "bi"}
	regOnly := map[string]string{"F-Regular": "r"}
	tests := []struct {
		name   string
		paths  map[string]string
		weight int
		italic bool
		want   string
	}{
		{"static semibold", full, cssWeightSemibold, false, "s"},
		{"static semibold italic", full, cssWeightSemibold, true, "si"},
		{"bold only", boldOnly, cssWeightSemibold, false, "b"},
		{"bold italic only", boldOnly, cssWeightSemibold, true, "bi"},
		{"regular only", regOnly, cssWeightSemibold, false, "r"},
		{"italic only", map[string]string{"F-Regular": "r", "F-Italic": "i"},
			cssWeightSemibold, true, "i"},
		{"bold ignores semibold", full, cssWeightBold, false, "b"},
		{"regular", full, cssWeightNormal, false, "r"},
	}
	for _, tc := range tests {
		if got := resolveFontPath(tc.paths, "F", tc.weight, tc.italic); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestStyleWeight(t *testing.T) {
	tests := []struct {
		style  TextStyle
		weight int
		italic bool
	}{
		{TextStyle{FontName: "F"}, 400, false},
		{TextStyle{FontName: "F", Typeface: TypefaceSemibold}, 600, false},
		{TextStyle{FontName: "F", Typeface: TypefaceSemiboldItalic}, 600, true},
		{TextStyle{FontName: "F", Typeface: TypefaceBold}, 700, false},
		{TextStyle{FontName: "F SemiBold 12"}, 600, false},
		{TextStyle{FontName: "F Bold 12"}, 700, false},
		{TextStyle{FontName: "F Semibold", Typeface: TypefaceBold}, 700, false},
		{TextStyle{FontName: "F Bold", Typeface: TypefaceSemibold}, 600, false},
		// Only trailing words are keywords: the rest is the family name.
		{TextStyle{FontName: "F Semibold Display"}, 400, false},
		{TextStyle{FontName: "F Semibold Display Bold 12"}, 700, false},
		{TextStyle{FontName: "F SEMIBOLD Italic 12"}, 600, true},
		{TextStyle{FontName: "Bold"}, 400, false},
		// Family parsing splits on any white space, so this must too.
		{TextStyle{FontName: "F Bold\n12"}, 700, false},
		{TextStyle{FontName: "F\u00a0Semibold\v12"}, 600, false},
	}
	for _, tc := range tests {
		_, _, weight, italic := resolveFTFontParams(tc.style, 1)
		if weight != tc.weight || italic != tc.italic {
			t.Errorf("%q/%d: got %d %v, want %d %v", tc.style.FontName,
				tc.style.Typeface, weight, italic, tc.weight, tc.italic)
		}
		if got := varSpecFor(tc.style, 1).weight; got != tc.weight {
			t.Errorf("%q/%d: varSpec weight %d, want %d", tc.style.FontName,
				tc.style.Typeface, got, tc.weight)
		}
	}
}

func TestStyleWeightAllocs(t *testing.T) {
	style := TextStyle{FontName: "Fira Code SemiBold Italic 12"}
	if n := testing.AllocsPerRun(100, func() { _ = styleWeight(style) }); n != 0 {
		t.Errorf("styleWeight allocs = %v, want 0", n)
	}
}

// A static 600 face gets the Semibold key and still competes for Regular.
func TestRegisterFontPathSemibold(t *testing.T) {
	paths := map[string]string{}
	weights := map[string]font.Weight{}
	italics := map[string]bool{}
	reg := func(w font.Weight, s font.Style, p string) {
		registerFontPath(paths, weights, italics, nil, "F",
			font.Aspect{Style: s, Weight: w}, p)
	}
	reg(font.WeightSemibold, font.StyleNormal, "s")
	reg(font.WeightNormal, font.StyleNormal, "r")
	reg(font.WeightSemibold, font.StyleItalic, "si")
	for key, want := range map[string]string{
		"F-Semibold": "s", "F-SemiboldItalic": "si", "F-Regular": "r", "F": "r",
	} {
		if paths[key] != want {
			t.Errorf("%s = %q, want %q", key, paths[key], want)
		}
	}
}

// A variable face fills the weight keys its wght range covers. A static face of
// the right weight wins in any walk order; a Black face does not.
func TestRegisterVariableWeights(t *testing.T) {
	paths := map[string]string{}
	weights := map[string]font.Weight{}
	italics := map[string]bool{}
	upright := func(w font.Weight) font.Aspect {
		return font.Aspect{Style: font.StyleNormal, Weight: w}
	}
	static := func(w font.Weight, p string) {
		registerFontPath(paths, weights, italics, nil, "F", upright(w), p)
	}
	vary := func(lo, hi float32) {
		registerVariableWeights(paths, weights, italics, "F",
			upright(font.WeightNormal), lo, hi, "var")
	}
	static(font.WeightBlack, "black")
	vary(100, 900)
	if paths["F-Bold"] != "var" || paths["F-Semibold"] != "var" {
		t.Fatalf("variable face did not fill: %v", paths)
	}
	static(font.WeightBold, "bold")
	static(font.WeightSemibold, "semi")
	vary(100, 900)
	if paths["F-Bold"] != "bold" || paths["F-Semibold"] != "semi" {
		t.Errorf("static face lost: %v", paths)
	}

	clear(paths)
	clear(weights)
	vary(100, 600)
	if paths["F-Semibold"] != "var" || paths["F-Bold"] != "" {
		t.Errorf("range 100..600: %v", paths)
	}
	clear(paths)
	clear(weights)
	vary(0, 0) // no wght axis
	if len(paths) != 0 {
		t.Errorf("no axis: %v", paths)
	}
}

// The requested weight drives wght for semibold and bold only, and a caller's
// own wght value still wins.
func TestDesignValuesWeight(t *testing.T) {
	cf := &cachedFace{axes: testAxes}
	tests := []struct {
		name string
		v    varSpec
		want float32
	}{
		{"regular keeps default", varSpec{weight: 400}, 400},
		{"semibold", varSpec{weight: 600}, 600},
		{"bold", varSpec{weight: 700}, 700},
		{"caller wins", varSpec{weight: 700,
			axes: []FontAxis{{Tag: "wght", Value: 300}}}, 300},
	}
	for _, tc := range tests {
		if key, _ := cf.designValues(28, tc.v); key[0] != tc.want {
			t.Errorf("%s: wght %v, want %v", tc.name, key[0], tc.want)
		}
	}
	if (varSpec{weight: 600}).hash() == (varSpec{weight: 700}).hash() {
		t.Error("weight is not part of the hash")
	}
}

// SF ships as a variable font only: Regular < Semibold < Bold must hold in the
// ink, and the renderer must load the instance layout shaped with.
func TestVariableSystemFontWeights(t *testing.T) {
	needSF(t)
	ctx, err := NewContext(1)
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Free()

	inks := make([]int, 0, 3)
	for _, tf := range []Typeface{TypefaceRegular, TypefaceSemibold, TypefaceBold} {
		style := TextStyle{FontName: "System Font", Size: 40, Typeface: tf}
		f := newFTFont(ctx.ftLib, ctx.fontPaths, style, 1)
		if f.face == nil {
			t.Fatal("no font")
		}
		t.Cleanup(f.close)
		_, px, _, _ := resolveFTFontParams(style, 1)
		if cf := loadFace(f.path, px, varSpecFor(style, 1)); cf != f.cf {
			t.Errorf("typeface %d: renderer face differs from layout face", tf)
		}
		atlas, err := NewGlyphAtlas(newMockBackend(), 256, 256)
		if err != nil {
			t.Fatal(err)
		}
		gid, ok := f.cf.face.NominalGlyph('H')
		if !ok {
			t.Fatal("no H glyph")
		}
		res := renderGlyphByID(atlas, f.path, px, 0, 0, uint32(gid),
			rasterOpts{vary: varSpecFor(style, 1)})
		if res == nil {
			t.Fatal("no raster")
		}
		sum := 0
		for i := 3; i < len(res.data); i += 4 {
			sum += int(res.data[i])
		}
		inks = append(inks, sum)
	}
	if inks[0] >= inks[1] || inks[1] >= inks[2] {
		t.Errorf("ink regular/semibold/bold = %v, want increasing", inks)
	}
}

// A variable face whose default weight is 600 or 700 takes the exact key in
// registerFontPath. A static face of that weight must still win in both walk
// orders, with the calls discovery makes.
func TestStaticBeatsVariableDefault(t *testing.T) {
	for _, w := range []font.Weight{font.WeightSemibold, font.WeightBold} {
		for _, staticFirst := range []bool{true, false} {
			paths := map[string]string{}
			weights := map[string]font.Weight{}
			italics := map[string]bool{}
			a := font.Aspect{Style: font.StyleNormal, Weight: w}
			static := func() {
				registerFontPath(paths, weights, italics, nil, "F", a, "static")
			}
			vary := func() {
				registerFontPath(paths, weights, italics, nil, "F", a, "var")
				registerVariableWeights(paths, weights, italics, "F", a,
					100, 900, "var")
			}
			if staticFirst {
				static()
				vary()
			} else {
				vary()
				static()
			}
			key := "F-Semibold"
			if w == font.WeightBold {
				key = "F-Bold"
			}
			if paths[key] != "static" {
				t.Errorf("weight %v static first %v: %s = %q", w, staticFirst,
					key, paths[key])
			}
		}
	}
}
