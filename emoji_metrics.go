//go:build android || linux || darwin || windows

package glyph

import "runtime"

// sbixEmojiMetrics returns how an Apple Color Emoji (sbix) glyph is drawn at a
// size of px device pixels, on a display with the given scale factor:
//
//   - boxScale is the factor on the font's own 1 em box,
//   - drop is how far the box goes below its bearings, in device pixels,
//   - bearing is the space added on each side of the box, in device pixels.
//
// The advance and the bitmap both come from here, so they agree. If they do
// not, emojiQuadBox shrinks the emoji back into the advance.
func sbixEmojiMetrics(px, scale float64) (boxScale, drop, bearing float64) {
	// Only macOS has CoreText behavior to match. Other systems keep the 1 em
	// box and the drop that sbix fonts had before.
	if runtime.GOOS != "darwin" {
		return 1, 0.125 * px, 0
	}
	if !(scale > 0) {
		scale = 1
	}
	pt := px / scale
	if !(pt > 0) {
		return 1, 0, 0
	}
	box, dropPt, bearingPt := coreTextEmojiCurve(pt)
	return box / pt, dropPt * scale, bearingPt * scale
}

// coreTextEmojiCurve is the box side, the drop below the baseline and the side
// bearing that CoreText gives Apple Color Emoji at pt points. All results are
// in points. No font table holds these values: CoreText enlarges small emoji
// so that they stay readable. The values were measured with
// CTFontGetBoundingRectsForGlyphs and CTFontGetAdvancesForGlyphs.
//
// The curve is a function of points, not device pixels: 13 pt on a Retina
// display is 26 px, and it still gets the 13 pt box.
func coreTextEmojiCurve(pt float64) (box, drop, bearing float64) {
	switch {
	case pt <= 16:
		return 1.25 * pt, 0.25 * pt, 0.02875 * pt
	case pt < 24:
		// Meets the other two ranges: box 20 and drop 4 at 16 pt, box 24
		// and drop 3 at 24 pt. The bearing falls from 0.46 to 0.252.
		return pt/2 + 12, 6 - pt/8, 0.46 - (pt-16)*0.026
	case pt < 29:
		return pt, pt / 8, 0.252 * (29 - pt) / 5
	default:
		return pt, pt / 8, 0
	}
}
