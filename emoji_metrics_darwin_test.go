//go:build darwin && !ios

package glyph

import (
	"math"
	"os"
	"testing"

	"github.com/go-text/typesetting/font"
)

// appleColorEmoji is the system color-emoji font. Every test here measures
// against what CoreText (and so Safari and Chrome on macOS) does with it.
const appleColorEmoji = "/System/Library/Fonts/Apple Color Emoji.ttc"

// emojiTestContext returns a Context, or skips when Apple Color Emoji is
// missing or not among the color fallbacks.
func emojiTestContext(t *testing.T) *Context {
	t.Helper()
	if _, err := os.Stat(appleColorEmoji); err != nil {
		t.Skipf("Apple Color Emoji not installed: %v", err)
	}
	ctx, err := NewContext(1.0)
	if err != nil {
		t.Fatalf("NewContext: %v", err)
	}
	t.Cleanup(ctx.Free)
	return ctx
}

// emojiAdvanceIn returns the summed advance of the color-emoji glyphs in a
// layout, and how many there were.
func emojiAdvanceIn(l Layout) (adv float64, n int) {
	for _, it := range l.Items {
		if !it.UseOriginalColor {
			continue
		}
		for gi := it.GlyphStart; gi < it.GlyphStart+it.GlyphCount; gi++ {
			adv += l.Glyphs[gi].XAdvance
			n++
		}
	}
	return adv, n
}

// coreTextAdvances is the advance CoreText gives an Apple Color Emoji glyph
// at each point size (CTFontGetAdvancesForGlyphs). Below 24 pt CoreText draws
// emoji larger than 1 em, so a 13 pt emoji takes 17 pt.
var coreTextAdvances = []struct{ size, adv float64 }{
	{10, 13}, {13, 17}, {16, 21}, {20, 23}, {24, 25}, {32, 32},
}

// emojiAdvanceAt lays out one emoji in parentheses with layout and returns the
// emoji advance in logical pixels.
func emojiAdvanceAt(t *testing.T, scale float32,
	layout func(*Context) (Layout, error)) float64 {

	t.Helper()
	emojiTestContext(t)
	ctx, err := NewContext(scale)
	if err != nil {
		t.Fatalf("NewContext: %v", err)
	}
	t.Cleanup(ctx.Free)
	l, err := layout(ctx)
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	adv, n := emojiAdvanceIn(l)
	if n != 1 {
		t.Fatalf("emoji glyphs = %d, want 1", n)
	}
	return adv
}

// A color emoji advances as CoreText advances it. The curve is in points, so
// the logical advance is the same at every scale factor.
func TestEmojiAdvanceMatchesCoreText(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		for _, tc := range coreTextAdvances {
			adv := emojiAdvanceAt(t, scale, func(ctx *Context) (Layout, error) {
				return ctx.LayoutText("(\U0001F513)", TextConfig{
					Style: TextStyle{FontName: "Sans", Size: float32(tc.size)},
				})
			})
			if math.Abs(adv-tc.adv) > 0.5 {
				t.Errorf("size %v scale %v: advance = %v, want %v",
					tc.size, scale, adv, tc.adv)
			}
		}
	}
}

// Rich text marks emoji clusters color while the run font stays the text
// font, so the advance must still come from the color font.
func TestRichTextEmojiAdvanceMatchesCoreText(t *testing.T) {
	for _, tc := range coreTextAdvances {
		adv := emojiAdvanceAt(t, 1, func(ctx *Context) (Layout, error) {
			return ctx.LayoutRichText(RichText{Runs: []StyleRun{
				{Text: "(\U0001F513)",
					Style: TextStyle{FontName: "Sans", Size: float32(tc.size)}},
			}}, TextConfig{})
		})
		if math.Abs(adv-tc.adv) > 0.5 {
			t.Errorf("size %v: advance = %v, want %v", tc.size, adv, tc.adv)
		}
	}
}

// A grid caller reserves its own emoji cell (EmojiBoxWidth), so the CoreText
// curve must not change the advance it was built against: one line height.
func TestEmojiBoxWidthKeepsLineHeightAdvance(t *testing.T) {
	var height float64
	adv := emojiAdvanceAt(t, 1, func(ctx *Context) (Layout, error) {
		l, err := ctx.LayoutText("\U0001F513", TextConfig{
			Style: TextStyle{FontName: "Sans", Size: 13, EmojiBoxWidth: 16},
		})
		if len(l.Lines) > 0 {
			height = float64(l.Lines[0].Rect.Height)
		}
		return l, err
	})
	if math.Abs(adv-height) > 0.5 {
		t.Errorf("advance = %v, want line height %v", adv, height)
	}
}

// The emoji bitmap is rasterized at the requested em size and placed by the
// font's own bearings. At this size CoreText draws an Apple Color Emoji glyph
// as a 1 em square from 0.125 em below the baseline to 0.875 em above it (measured
// with CTFontGetBoundingRectsForGlyphs and by drawing the glyph). The old
// path returned the raw strike bitmap with a guessed top, and the drawer
// stretched it over the text font's line box.
func TestEmojiBitmapPlacement(t *testing.T) {
	emojiTestContext(t)
	backend := newMockBackend()
	atlas, err := NewGlyphAtlas(backend, 512, 512)
	if err != nil {
		t.Fatalf("NewGlyphAtlas: %v", err)
	}
	defer atlas.Free()

	const size = 100
	item := Item{
		Style:            TextStyle{Size: size},
		Ascent:           97,
		Descent:          21,
		UseOriginalColor: true,
	}
	res, err := loadGlyphFT(atlas, nil, "\U0001F513", "", 0, item, 0, 1.0, curveNone, true)
	if err != nil {
		t.Fatalf("loadGlyphFT: %v", err)
	}
	cg := res.Cached
	near1 := func(got, want int) bool { return got >= want-1 && got <= want+1 }
	if !near1(cg.Width, size) || !near1(cg.Height, size) {
		t.Errorf("bitmap = %dx%d, want %dx%d (1 em)",
			cg.Width, cg.Height, size, size)
	}
	if !near1(cg.Left, 0) {
		t.Errorf("Left = %d, want 0", cg.Left)
	}
	if want := size * 7 / 8; !near1(cg.Top, want) {
		t.Errorf("Top = %d, want %d (0.875 em above the baseline)",
			cg.Top, want)
	}
}

// Below 24 pt the bitmap is larger than 1 em and drops further, and the curve
// follows points, not device pixels: 13 pt on a 2x display is 26 px but must
// still get the 13 pt treatment.
func TestSmallEmojiBitmapPlacement(t *testing.T) {
	emojiTestContext(t)
	atlas, err := NewGlyphAtlas(newMockBackend(), 512, 512)
	if err != nil {
		t.Fatalf("NewGlyphAtlas: %v", err)
	}
	defer atlas.Free()

	// Box 16.25 pt, 3.25 pt below the baseline, 0.37 pt side bearing.
	for _, tc := range []struct {
		scale           float32
		side, left, top int
	}{
		{1, 16, 0, 13},
		{2, 33, 1, 26},
	} {
		item := Item{Style: TextStyle{Size: 13}, UseOriginalColor: true}
		res, err := loadGlyphFT(atlas, nil, "\U0001F513", "", 0, item, 0,
			tc.scale, curveNone, true)
		if err != nil {
			t.Fatalf("loadGlyphFT: %v", err)
		}
		cg := res.Cached
		if cg.Width != tc.side || cg.Height != tc.side ||
			cg.Left != tc.left || cg.Top != tc.top {
			t.Errorf("scale %v: %dx%d left %d top %d, want %dx%d left %d top %d",
				tc.scale, cg.Width, cg.Height, cg.Left, cg.Top,
				tc.side, tc.side, tc.left, tc.top)
		}
	}
}

// The measured CoreText box for Apple Color Emoji (upem 800, a 1 em square on
// the baseline per the sbix table), on both sides of each range boundary.
func TestColorGlyphBoxSmallSizes(t *testing.T) {
	apple := font.GlyphExtents{YBearing: 800, Width: 800, Height: -800}
	for _, tc := range []struct {
		size, scale float64
		want        colorBox
	}{
		{10, 1, colorBox{w: 13, h: 13, left: 0, top: 10}},
		{16, 1, colorBox{w: 20, h: 20, left: 0, top: 16}},
		{20, 1, colorBox{w: 22, h: 22, left: 0, top: 19}},
		{24, 1, colorBox{w: 24, h: 24, left: 0, top: 21}},
		{32, 2, colorBox{w: 40, h: 40, left: 1, top: 32}},
		{64, 2, colorBox{w: 64, h: 64, left: 0, top: 56}},
	} {
		got, ok := colorGlyphBox(apple, true, tc.size, tc.scale, 800, true)
		if !ok || got != tc.want {
			t.Errorf("%v px at %vx: got %+v ok=%v, want %+v",
				tc.size, tc.scale, got, ok, tc.want)
		}
	}
}

// One cluster is one rasterized box, so it gets the side bearings once, even
// when it shapes to more than one glyph. Two faces that Apple Color Emoji
// cannot join with a ZWJ stay two glyphs.
func TestEmojiAdvanceAddsBearingOncePerCluster(t *testing.T) {
	ctx := emojiTestContext(t)
	got, ok := ctx.emojiAdvance("\U0001F600\u200D\U0001F600", 13)
	if !ok {
		t.Fatal("no color font draws the cluster")
	}
	// Two 16.25 pt boxes and one pair of 0.37375 pt side bearings.
	if want := 2*16.25 + 2*0.37375; math.Abs(got-want) > 0.05 {
		t.Errorf("advance = %v, want %v", got, want)
	}
}
