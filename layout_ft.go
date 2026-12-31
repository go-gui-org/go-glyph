//go:build android || linux || darwin || windows

package glyph

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-text/typesetting/font"
	xbidi "golang.org/x/text/unicode/bidi"
)

// shapedGlyph is one HarfBuzz output glyph in device pixels, retained from
// the layout-time shaping pass so the renderer can rasterize it by id without
// re-shaping. xOff/yOff are the glyph's positioning offsets (mark placement);
// xAdv/yAdv are its advances.
type shapedGlyph struct {
	gid        uint32
	xAdv, yAdv float64
	xOff, yOff float64
}

// charFontOverride holds per-character font and position adjustments
// for rich text runs.
type charFontOverride struct {
	font      ftFont
	style     TextStyle
	yShift    float64
	xPad      float64
	styleKey  uint64 // appearance identity of a rich run; 0 otherwise
	isColor   bool   // fallback is a color-emoji font (CBDT/CBLC)
	isRichRun bool   // override comes from a rich-text run (style is authored)
}

// fontOverrides maps grapheme clusters to charFontOverride entries. The
// distinct overrides of a layout are few (one per rich run, plus one per
// fallback font a run needs), so each cluster holds a 4-byte index into a
// small table rather than its own copy of the override. A nil
// *fontOverrides has no overrides.
type fontOverrides struct {
	table []charFontOverride
	idx   []int32 // per cluster index into table; -1 = no override
	// derived dedupes entries made from another entry by derive.
	derived map[derivedKey]int32
}

// derivedKey names an entry derived from table[base] (or from nothing when
// base is -1): the same base with a fallback font path at a size, or marked
// as color emoji.
type derivedKey struct {
	base  int32
	path  string
	size  float64
	emoji bool
}

// newFontOverrides returns an empty table for n clusters.
func newFontOverrides(n int) *fontOverrides {
	o := &fontOverrides{idx: make([]int32, n)}
	for i := range o.idx {
		o.idx[i] = -1
	}
	return o
}

// at returns cluster ci's override, or nil when it has none. The pointer is
// into the table and valid until the next add or derive.
func (o *fontOverrides) at(ci int) *charFontOverride {
	if o == nil || ci >= len(o.idx) || o.idx[ci] < 0 {
		return nil
	}
	return &o.table[o.idx[ci]]
}

// add appends an entry and returns its index.
func (o *fontOverrides) add(ov charFontOverride) int32 {
	o.table = append(o.table, ov)
	return int32(len(o.table) - 1)
}

// derive returns the index of the entry for key, building it once with
// build(table[key.base]) (a zero override when key.base is -1).
func (o *fontOverrides) derive(key derivedKey,
	build func(charFontOverride) charFontOverride) int32 {

	if i, ok := o.derived[key]; ok {
		return i
	}
	var base charFontOverride
	if key.base >= 0 {
		base = o.table[key.base]
	}
	i := o.add(build(base))
	if o.derived == nil {
		o.derived = make(map[derivedKey]int32)
	}
	o.derived[key] = i
	return i
}

// richStyleKey hashes the parts of a rich run's style that change how its
// glyphs rasterize. Glyphs rasterize from item.Style, so items must split
// wherever this key changes.
func richStyleKey(style TextStyle, yShift float64) uint64 {
	k := fnvOffsetBasis
	k = fnvHashString(k, style.FontName)
	k = fnvHashF32(k, style.Size)
	k = fnvHashU64(k, uint64(style.Typeface))
	k = fnvHashColor(k, style.Color)
	k = fnvHashColor(k, style.BgColor)
	k = fnvHashF32(k, float32(yShift))
	if style.Underline {
		k = fnvHashU64(k, 1)
	}
	if style.Strikethrough {
		k = fnvHashU64(k, 2)
	}
	if style.Object != nil {
		k = fnvHashString(k, style.Object.ID)
		k = fnvHashF32(k, style.Object.Width)
		k = fnvHashF32(k, style.Object.Height)
	}
	return k
}

// LayoutText shapes and wraps text using FreeType+HarfBuzz.
func (ctx *Context) LayoutText(text string, cfg TextConfig) (Layout, error) {
	if len(text) == 0 {
		return Layout{}, nil
	}
	if err := ValidateTextInput(text, MaxTextLength, "LayoutText"); err != nil {
		return Layout{}, err
	}

	font := ctx.createFTFont(cfg.Style)
	if font.face == nil {
		return Layout{}, fmt.Errorf("failed to create FT font")
	}
	defer font.close()

	clusters := segmentGraphemes(ctx.scratch.clusters, text)
	overrides, fbFonts := ctx.buildScriptFallbacks(clusters, font, cfg)
	layout := ctx.buildLayout(clusters, text, font, cfg, overrides)
	ctx.scratch.clusters = recycleScratch(clusters)
	for i := range fbFonts {
		fbFonts[i].close()
	}
	return layout, nil
}

// buildScriptFallbacks creates override entries for grapheme
// clusters whose glyphs are missing from the primary font. Returns
// the overrides map and a list of opened fallback fonts to close
// after layout.
func (ctx *Context) buildScriptFallbacks(clusters []graphemeCluster,
	baseFont ftFont, cfg TextConfig) (
	*fontOverrides, []ftFont) {

	if len(ctx.fallbackPaths) == 0 {
		return nil, nil
	}
	fontSize := float64(parseSizeFromStyle(cfg.Style)) *
		float64(ctx.scaleFactor)
	// Grid callers (CellWidth set) fit ideograph faces to two cells (#207).
	cellEm := gridCellEm(cfg.Style)

	var overrides *fontOverrides
	fontByPath := make(map[string]ftFont)
	var fontsToClose []ftFont

	// ensureFont builds (once) the shaping ftFont for a chosen fallback path.
	// Only fonts actually selected for a cluster get a HarfBuzz font; probing
	// uses the cached face's cmap and never allocates a shaper. The face opens
	// at the cap-height-matched size (fallbackFitScale), not the primary's
	// size, so the fallback's letters are as tall as the surrounding text; the
	// glyphs are shaped at that size too, so advances stay consistent with
	// what the renderer rasterizes.
	ensureFont := func(path string) ftFont {
		fb, opened := fontByPath[path]
		if !opened {
			fit := fallbackFitScale(baseFont.cf, loadCachedFace(path), cellEm)
			fb = newFTFontFromPath(ctx.ftLib, path, fontSize*fit, baseFont.vary)
			fb.fit = fit
			fontByPath[path] = fb
			if fb.face != nil {
				fontsToClose = append(fontsToClose, fb)
			}
		}
		return fb
	}

	for ci, cl := range clusters {
		if isHardLineBreak(cl.text) {
			continue
		}
		// Emoji clusters prefer a color font even when the base font
		// carries a monochrome glyph for the codepoint (DejaVu covers
		// many emoji as text), so they still render in color.
		wantColor := clusterIsEmoji(cl.text)
		// Coverage is decided by a cheap cmap lookup, not by shaping. The base
		// font covers the vast majority of clusters, and shaping each cluster
		// against dozens of fallback fonts was the dominant re-layout cost on
		// scroll/resize for text the base font lacks.
		if !wantColor && baseFont.covers(cl.text) {
			continue
		}
		// The fallback decision for this cluster is base-independent, so reuse
		// the memoized result. The negative case (no fallback covers it, e.g.
		// Chakma/Javanese with no installed font) is cached too, which is what
		// stops every scroll re-layout from rescanning all fallback fonts.
		res, ok := ctx.fallbackResolve[cl.text]
		if !ok {
			path, isColor := ctx.probeFallback(cl.text, wantColor, ensureFont)
			res = fbResolution{path: path, isColor: isColor}
			ctx.cacheFallback(cl.text, res)
		}
		if res.path == "" {
			continue // no fallback: base font renders (tofu)
		}
		fb := ensureFont(res.path)
		if fb.face == nil {
			continue
		}
		if overrides == nil {
			overrides = newFontOverrides(len(clusters))
		}
		overrides.idx[ci] = overrides.derive(
			derivedKey{base: -1, path: res.path, emoji: res.isColor},
			func(charFontOverride) charFontOverride {
				return charFontOverride{font: fb, isColor: res.isColor}
			})
	}
	return overrides, fontsToClose
}

// probeFallback scans the fallback fonts for one that covers text, returning
// the winning path and whether it is a color font. An empty path means no
// fallback covers the cluster. Coverage uses each font's cmap via the resident
// coverage cache (no parsed face, no shaping) so scanning the full fallback set
// stays cheap and allocation-light; only color/emoji candidates are shaped, via
// ensureFont, to confirm a real glyph for multi-codepoint sequences. The
// heavyweight face is loaded (and LRU-cached) only for the winning font.
func (ctx *Context) probeFallback(text string, wantColor bool,
	ensureFont func(string) ftFont) (string, bool) {

	if wantColor {
		// Hold out for a color font; fallbackPaths lists color-emoji fonts
		// ahead of CJK, so this succeeds when one is installed and otherwise
		// leaves the base text glyph.
		//
		// A single-codepoint cluster (the overwhelmingly common emoji case) is
		// decided by cmap coverage alone: shaping cannot produce a glyph for a
		// codepoint the cmap lacks, and a ligature needs at least two
		// codepoints. Skipping the face load + HarfBuzz shape keeps a
		// post-eviction re-probe a resident-map lookup instead of a file
		// parse; only multi-codepoint sequences (ZWJ families, flags) are
		// shaped to confirm a real glyph. Ignorable-only clusters are not
		// single (see singleCodepoint) and take the shape path, which finds
		// no glyphs and reports no fallback — coverage would claim the first
		// color font and hand the invisible character a full emoji cell.
		single := singleCodepoint(text)
		for _, path := range ctx.fallbackPaths {
			cov := loadCoverage(path)
			if cov == nil || !cov.color {
				continue
			}
			if single {
				if !cov.covers(text) {
					continue
				}
			} else {
				fb := ensureFont(path)
				if fb.face == nil || !fb.hasGlyphs(text) {
					continue
				}
			}
			return path, true
		}
		return "", false
	}

	// Text presentation: prefer a monochrome font so default-text symbols and
	// default-text emoji (e.g. U+2733 ✳, ❄ ❤ ☀ — Emoji but not
	// Emoji_Presentation) render as their text glyph rather than a color-emoji
	// font that merely happens to cover the codepoint and sorts earlier. Fall
	// back to a color font only if nothing monochrome covers it, so a codepoint
	// that lives solely in a color font still renders instead of going tofu.
	// The same ordering drives the render-side text path (loadGlyphFT), so a
	// cluster resolved here and one rasterized there pick the same font.
	mono, color := orderTextFallbacks(ctx.fallbackPaths, ctx.fallbackBase, text)
	if len(mono) > 0 {
		return mono[0], false
	}
	if len(color) > 0 {
		return color[0], true
	}
	return "", false
}

// emojiAdvance returns the advance, in pixels at em size em, of a color-emoji
// cluster in the first color fallback font that draws all of it. ok is false
// when no color font does. It reads the font's own advance, not the line
// height, so an emoji takes the width a browser gives it.
//
// The fallback font of the cluster is not always a color font: rich text
// marks emoji clusters color but keeps the run's text font (see
// LayoutRichText). So the color font is looked up here, in the same order
// probeFallback uses, with the cheap cmap coverage cache first.
//
// An sbix font takes the CoreText box and side bearings (sbixEmojiMetrics),
// which the rasterizer also uses.
func (ctx *Context) emojiAdvance(text string, em float64) (float64, bool) {
	if !(em > 0) {
		return 0, false
	}
	for _, path := range ctx.fallbackPaths {
		cov := loadCoverage(path)
		if cov == nil || !cov.color || !cov.covers(text) {
			continue
		}
		// Color fonts draw from their base face (renderColorGlyph), so
		// the advance comes from it too: no variations.
		f := openFTFont(path, em, varSpec{})
		buf := f.shape(text)
		if buf == nil {
			continue
		}
		boxScale, bearing := 1.0, 0.0
		if f.cf != nil && f.cf.sbix {
			boxScale, _, bearing = sbixEmojiMetrics(em, float64(ctx.scaleFactor))
		}
		// Every glyph must be real: a ZWJ sequence the font cannot join
		// shapes to its parts, and a .notdef among them means this font
		// does not draw the cluster.
		w, ok := 0.0, len(buf.Info) > 0
		for i := range buf.Info {
			if buf.Info[i].Glyph == 0 {
				ok = false
				break
			}
			w += float64(buf.Pos[i].XAdvance) / 64.0 * boxScale
		}
		releaseShapeBuffer(buf)
		if ok && w > 0 {
			// Once per cluster, not per glyph: the cluster is one box.
			return w + 2*bearing, true
		}
	}
	return 0, false
}

// emSize returns the em size f was asked for, before the cap-height fit
// scale of a fallback face. Browsers do not fit emoji to the text font's
// cap height, so emoji metrics use this size.
func emSize(f ftFont) float64 {
	if f.fit > 0 {
		return f.size / f.fit
	}
	return f.size
}

// singleCodepoint reports whether text carries exactly one non-ignorable
// codepoint, counting variation selectors, joiners and bidi marks as
// ignorable. Such clusters are decidable by cmap coverage alone. A cluster of
// only ignorables (a lone ZWJ or VS16) is NOT single: shaping it produces no
// glyphs at all, so no font can "cover" it — coverage would claim the first
// color font and hand the invisible character a full emoji cell.
func singleCodepoint(text string) bool {
	n := 0
	for _, r := range text {
		if isDefaultIgnorable(r) {
			continue
		}
		n++
		if n > 1 {
			return false
		}
	}
	return n == 1
}

// clusterIsEmoji reports whether a grapheme cluster should render with a
// color-emoji font. A cluster qualifies if it carries VS16 (U+FE0F), a ZWJ /
// keycap combiner, or a regional-indicator flag, or if any base codepoint
// defaults to emoji presentation (isEmojiBase). VS15 (U+FE0E) is the opposite
// request — it forces the monochrome text glyph even for an emoji base — so it
// disqualifies the cluster. Only VS15/VS16 carry presentation meaning; the
// other variation selectors (VS1–VS14) are not emoji signals and are ignored.
//
// Base classification is driven by the generated emojiBaseRanges table (the
// Unicode Emoji_Presentation property) rather than coarse Unicode-block ranges.
// Two distinct hazards make block ranges wrong:
//
//   - Plain non-emoji symbols — alchemical, chess, playing cards, box-drawing,
//     the media triangles ⏴⏵⏶⏷, the heavy asterisk U+2731 ✱ — share blocks with
//     emoji. Forcing them down the color-only path made fallback give up and the
//     base font's .notdef box ("tofu") render.
//   - Default-text emoji — U+2733 ✳, ❄ ❤ ☀ ✂ ➡ — carry the Emoji property but
//     NOT Emoji_Presentation. Bare, Unicode renders them as the monochrome text
//     glyph (as Core Text / Ghostty do); only an explicit VS16 (U+FE0F) selects
//     the color form, caught here by the presentation-selector pre-pass.
//
// So isEmojiBase matches only default-emoji codepoints; everything else keeps
// its monochrome text-font fallback. See internal/genemoji for the table's rule.
func clusterIsEmoji(cluster string) bool {
	// Presentation selectors override the base default and take precedence
	// over it regardless of position in the cluster: VS16 (U+FE0F) forces
	// emoji (color), VS15 (U+FE0E) forces text (monochrome). VS15 must win
	// even over an emojiBase codepoint, and the base is iterated first, so
	// this override is a separate pre-pass. (Starship emits U+23FA+VS15 for
	// an SGR-colored record dot — it must stay text so the fg color applies.)
	for _, r := range cluster {
		switch r {
		case 0xFE0F: // VS16: emoji presentation
			return true
		case 0xFE0E: // VS15: text presentation
			return false
		}
	}
	for _, r := range cluster {
		switch {
		case r == 0x200D || r == 0x20E3: // ZWJ, keycap combiner
			return true
		case r >= 0x1F1E6 && r <= 0x1F1FF: // regional indicators (flags)
			return true
		default:
			if isEmojiBase(r) {
				return true
			}
		}
	}
	return false
}

// isEmojiBase reports whether r is a base codepoint that defaults to emoji
// (color) presentation, via binary search over the generated emojiBaseRanges
// table. The table's lowest member is U+231A, so the sub-range fast-path also
// skips the search for the overwhelmingly common ASCII / Latin text case.
func isEmojiBase(r rune) bool {
	if r < 0x2300 {
		return false
	}
	i := sort.Search(len(emojiBaseRanges), func(i int) bool {
		return emojiBaseRanges[i][1] >= r
	})
	return i < len(emojiBaseRanges) && r >= emojiBaseRanges[i][0]
}

// LayoutRichText shapes multi-styled text.
//
// Each run is limited to MaxTextLength bytes and all runs together to
// MaxRichTextLength. An empty run is allowed and contributes nothing.
func (ctx *Context) LayoutRichText(rt RichText,
	cfg TextConfig) (Layout, error) {
	total, err := validateRichRuns(rt)
	if err != nil || total == 0 {
		return Layout{}, err
	}

	type runRange struct {
		start, end int
		style      TextStyle
		resolved   TextStyle
		font       ftFont
		yShift     float64
		xPad       float64
	}
	runs := make([]runRange, 0, len(rt.Runs))
	var fbFonts []ftFont
	// Close every font this call opens, also on an early return or a panic.
	defer func() {
		for _, r := range runs {
			r.font.close()
		}
		for i := range fbFonts {
			fbFonts[i].close()
		}
	}()

	var fullText strings.Builder
	fullText.Grow(total)
	idx := 0
	for _, run := range rt.Runs {
		if run.Text == "" {
			continue // an empty run owns no cluster and no item
		}
		merged := mergeStyles(cfg.Style, run.Style)
		resolved := merged
		f := ctx.createFTFont(merged)
		var yShift, xPad float64

		if resolved.Features != nil {
			baseSize := float64(parseSizeFromStyle(resolved))
			for _, feat := range resolved.Features.OpenTypeFeatures {
				if feat.Value != 1 {
					continue
				}
				switch feat.Tag {
				case "subs":
					small := resolved
					small.Size = float32(baseSize * 0.58)
					resolved = small
					f.close()
					f = ctx.createFTFont(small)
					yShift = -baseSize * 0.4
					xPad = baseSize * 0.08
				case "sups":
					small := resolved
					small.Size = float32(baseSize * 0.58)
					resolved = small
					f.close()
					f = ctx.createFTFont(small)
					yShift = baseSize * 0.65
					xPad = baseSize * 0.08
				}
			}
		}

		fullText.WriteString(run.Text)
		runs = append(runs, runRange{
			start: idx, end: idx + len(run.Text),
			style: run.Style, resolved: resolved, font: f,
			yShift: yShift, xPad: xPad,
		})
		idx += len(run.Text)
	}
	text := fullText.String()

	baseFont := ctx.createFTFont(cfg.Style)
	if baseFont.face == nil {
		return Layout{}, fmt.Errorf("failed to create FT font at LayoutRichText")
	}
	defer baseFont.close()

	// One table entry per run, in run order, so a run's entry index is its
	// run index.
	clusters := segmentGraphemes(ctx.scratch.clusters, text)
	overrides := newFontOverrides(len(clusters))
	for _, r := range runs {
		overrides.add(charFontOverride{
			font:      r.font,
			style:     r.resolved,
			yShift:    r.yShift,
			xPad:      r.xPad,
			styleKey:  richStyleKey(r.resolved, r.yShift),
			isRichRun: true,
		})
	}
	// Runs and clusters are both in byte order, so one pass assigns each
	// cluster its run.
	ri := 0
	for ci, cl := range clusters {
		for ri+1 < len(runs) && cl.byteI >= runs[ri].end {
			ri++
		}
		overrides.idx[ci] = int32(ri)
		// Emoji clusters are marked color so the renderer uses the
		// color-font path instead of monochrome glyphs.
		if clusterIsEmoji(cl.text) {
			overrides.idx[ci] = overrides.derive(
				derivedKey{base: int32(ri), emoji: true},
				func(ov charFontOverride) charFontOverride {
					ov.isColor = true
					return ov
				})
		}
	}

	// Script fallback: a run carries an authored font, but that font may
	// lack glyphs for a cluster (e.g. ✓ U+2713 in Helvetica). Without this
	// pass the run font shapes the cluster to .notdef and the renderer draws
	// tofu. LayoutText solves this in buildScriptFallbacks; the rich-text
	// path needs the same probe, swapping the run's font for a covering
	// fallback while keeping the run's size and authored style.
	fbFonts = ctx.applyRichScriptFallbacks(clusters, overrides, baseFont,
		float64(cfg.Style.CellWidth)*float64(ctx.scaleFactor))

	layout := ctx.buildLayout(clusters, text, baseFont, cfg, overrides)
	ctx.scratch.clusters = recycleScratch(clusters)

	// Apply per-run styles to items. Runs are sorted and do not overlap, so
	// the run holding an item's first byte is found by binary search.
	for i := range layout.Items {
		item := &layout.Items[i]
		k := sort.Search(len(runs), func(k int) bool {
			return runs[k].end > item.StartIndex
		})
		if k == len(runs) || runs[k].start > item.StartIndex {
			continue
		}
		r := runs[k]
		item.Style = r.resolved
		if r.style.Color.A > 0 {
			item.Color = r.style.Color
		}
		if r.style.BgColor.A > 0 {
			item.BgColor = r.style.BgColor
			item.HasBgColor = true
		}
		if r.style.Underline {
			item.HasUnderline = true
		}
		if r.style.Strikethrough {
			item.HasStrikethrough = true
		}
		if r.style.Object != nil {
			item.IsObject = true
			item.ObjectID = r.style.Object.ID
		}
	}
	return layout, nil
}

// applyRichScriptFallbacks swaps a rich-text run's authored font for a
// covering fallback on any cluster the run font (or, for the base run, the
// base font) cannot render, mirroring buildScriptFallbacks for the plain-text
// path. Without it a cluster the authored font lacks — e.g. ✓ (U+2713) in a
// proportional body font — shapes to .notdef and renders as tofu. The run's
// size and authored style (color, weight, decorations) are preserved; only
// the shaping face changes, at the run font's pixel size so the fallback glyph
// matches the surrounding text. Returns the opened fallback fonts to close
// after layout. Emoji clusters (isColor) are left alone: the renderer's color
// path resolves those by text, not by a shaped glyph id.
//
// cellPx is the grid cell width in device px (0 when the caller is not a grid);
// it selects the two-cell ideograph fit (see fallbackFitScale).
func (ctx *Context) applyRichScriptFallbacks(clusters []graphemeCluster,
	overrides *fontOverrides, baseFont ftFont, cellPx float64) []ftFont {

	if len(ctx.fallbackPaths) == 0 {
		return nil
	}

	// Keyed by path AND size: rich text mixes sizes (headings, sub/
	// superscript at 0.58×), and a fallback font's advances are shaped at its
	// pixel size, so the same path at two sizes must be two distinct fonts.
	// The variations of the run (vary) select the instance of a variable
	// fallback, so they are part of the key too.
	type fontKey struct {
		path string
		size float64
		vary uint64
	}
	fontByKey := make(map[fontKey]ftFont)
	var fontsToClose []ftFont
	ensureFont := func(path string, size float64, v varSpec) ftFont {
		k := fontKey{path, size, v.hash()}
		fb, opened := fontByKey[k]
		if !opened {
			fb = newFTFontFromPath(ctx.ftLib, path, size, v)
			fontByKey[k] = fb
			if fb.face != nil {
				fontsToClose = append(fontsToClose, fb)
			}
		}
		return fb
	}

	for ci, cl := range clusters {
		if isHardLineBreak(cl.text) {
			continue
		}
		base := overrides.idx[ci]
		runFont := baseFont
		if ov := overrides.at(ci); ov != nil {
			if ov.isColor {
				continue // color emoji resolves by text, not glyph id
			}
			if ov.font.face != nil {
				runFont = ov.font
			}
		}
		if runFont.covers(cl.text) {
			continue
		}
		res, cached := ctx.fallbackResolve[cl.text]
		if !cached {
			fontSize := runFont.size
			path, isColor := ctx.probeFallback(cl.text, false,
				func(p string) ftFont { return ensureFont(p, fontSize, runFont.vary) })
			res = fbResolution{path: path, isColor: isColor}
			ctx.cacheFallback(cl.text, res)
		}
		if res.path == "" {
			continue // no fallback: run font renders (tofu)
		}
		// Cap-height matched against the run's own font, so a fallback inside
		// a heading scales off the heading rather than the body text. The
		// scaled size is part of fontKey, so two runs at different sizes keep
		// their own faces.
		// A grid caller declares the cell once on cfg.Style (see mergeStyles),
		// so the run's cell in em is that width over the run's own size.
		fit := fallbackFitScale(runFont.cf, loadCachedFace(res.path),
			cellEmAt(cellPx, runFont.size))
		fb := ensureFont(res.path, runFont.size*fit, runFont.vary)
		if fb.face == nil {
			continue
		}
		fb.fit = fit
		overrides.idx[ci] = overrides.derive(
			derivedKey{base: base, path: res.path, size: fb.size, emoji: res.isColor},
			func(ov charFontOverride) charFontOverride {
				ov.font = fb
				ov.isColor = res.isColor
				ov.isRichRun = true
				return ov
			})
	}
	return fontsToClose
}

// charInfo is buildLayout's per-cluster working record: the measured cluster
// plus its shaped-glyph stream. Package-scoped (rather than local to
// buildLayout) so instances can live in the Context's layoutScratch and be
// reused across layout calls.
type charInfo struct {
	text     string
	width    float64
	byteI    int
	byteL    int
	yShift   float64
	xPad     float64
	isColor  bool
	isObject bool
	objWidth float64 // InlineObject width at scale factor, 0 if none
	absorbed bool    // consumed by a ligature; not a caret stop
	styleKey uint64  // per-run appearance identity; splits items
	// The cluster's shaped-glyph stream (HarfBuzz output owned by this
	// cluster), in visual order. nGlyphs == 0 means the cluster was not
	// shaped (newline, color emoji, unloaded font) and falls back to
	// text-based rasterization. Almost every cluster is a single glyph, so
	// the first is stored inline (glyph0) and glyphsEx is allocated only
	// for the rare multi-glyph cluster (ligatures, marks) — avoiding a
	// per-cluster slice allocation on the common path.
	glyph0   shapedGlyph
	glyphsEx []shapedGlyph
	nGlyphs  int
}

// glyphAt returns the cluster's j-th shaped glyph (0-based, j < nGlyphs).
func (c *charInfo) glyphAt(j int) shapedGlyph {
	if j == 0 {
		return c.glyph0
	}
	return c.glyphsEx[j-1]
}

// layoutScratch holds buildLayout's working buffers, reused across layout
// calls on the same Context (documented not safe for concurrent use, so a
// single set suffices). These slices never escape into the returned Layout —
// every value the Layout needs is copied into its own slices — so reusing
// them removes the largest steady-state allocations of a layout pass
// (~11 KB/op on a 44-cluster line) without changing results.
type layoutScratch struct {
	clusters  []graphemeCluster
	chars     []charInfo
	charFonts []ftFont
	bidiChars []charBidiInfo
	canBreak  []bool
	startRune []int
}

// maxLayoutScratch caps the element capacity a scratch slice may keep between
// layouts. A pathological layout (multi-megabyte paste) grows the buffers to
// millions of entries; retaining that would pin the growth on the Context
// forever. Oversized buffers are dropped and reallocated small on the next
// layout — same policy as shapeBufMaxRetain.
const maxLayoutScratch = 4096

// recycleScratch returns s emptied for reuse, or nil when its capacity
// exceeds maxLayoutScratch. Elements are cleared first so pointer fields
// (cluster text substrings, face pointers, per-cluster glyph slices) do not
// pin the just-built layout's text beyond the Layout's own lifetime.
func recycleScratch[T any](s []T) []T {
	if cap(s) > maxLayoutScratch {
		return nil
	}
	clear(s)
	return s[:0]
}

// buildLayout creates a Layout from measured text with word wrapping.
func (ctx *Context) buildLayout(clusters []graphemeCluster, text string, baseFont ftFont,
	cfg TextConfig,
	overrides *fontOverrides) Layout {

	ascent, descent, leading := baseFont.metrics()
	lineHeight := recommendedLineHeight(ascent, descent, leading, baseFont.size)
	pixelScale := 1.0 / float64(ctx.scaleFactor)
	// Underline and strikethrough come from the base font for every item,
	// fallback and emoji items included, so a decorated line keeps one
	// position and weight across font changes, as browsers draw it.
	deco := baseFont.decorations()

	if cfg.Orientation == OrientationVertical {
		return ctx.buildVerticalLayout(clusters, text, baseFont, cfg,
			overrides,
			ascent, descent, lineHeight, pixelScale)
	}

	// Measure each grapheme cluster. Working buffers come from the Context's
	// scratch (returned via recycleScratch before this function exits).
	sc := &ctx.scratch
	chars := sc.chars
	if cap(chars) < len(clusters) {
		chars = make([]charInfo, 0, len(clusters))
	}
	// charFonts[i] is the font used to measure chars[i]; parallel slice so
	// the run-shaping pass below can detect font boundaries.
	charFonts := sc.charFonts
	if cap(charFonts) < len(clusters) {
		charFonts = make([]ftFont, 0, len(clusters))
	}
	for ci, cl := range clusters {
		var yShift, xPad float64
		var isColor bool
		var styleKey uint64
		var isObject bool
		var objWidth float64
		measureFont := baseFont
		if ov := overrides.at(ci); ov != nil {
			if ov.font.face != nil {
				measureFont = ov.font
			}
			yShift = ov.yShift
			xPad = ov.xPad
			isColor = ov.isColor
			// Rich-text runs carry an authored style; glyphs rasterize
			// from item.Style, so items must split wherever a run's
			// rasterized appearance changes. The key is hashed once per
			// run (richStyleKey). Script fallbacks (LayoutText) are not
			// rich runs and keep key 0.
			styleKey = ov.styleKey
			if ov.style.Object != nil {
				isObject = true
				objWidth = float64(ov.style.Object.Width) * float64(ctx.scaleFactor)
			}
		}
		chars = append(chars, charInfo{
			text: cl.text, byteI: cl.byteI, byteL: cl.byteL,
			yShift: yShift, xPad: xPad, isColor: isColor,
			isObject: isObject, objWidth: objWidth,
			styleKey: styleKey,
		})
		charFonts = append(charFonts, measureFont)
	}

	// Fill cluster widths from contextual run shaping. Shaping each cluster
	// in isolation yields isolated-form glyphs and advances; scripts with
	// joining/ligatures (Arabic, Indic) must be shaped as a run so a word's
	// advances are correct. A run is a maximal span of consecutive text
	// clusters sharing one font; newlines and color-emoji cells keep their
	// fixed widths and break runs. Clusters absorbed into a ligature (e.g.
	// the alef of a lam-alef) get zero advance, matching the single glyph
	// the renderer produces for them.
	scale := float64(ctx.scaleFactor)
	for ri := 0; ri < len(chars); {
		ch := chars[ri]
		if isHardLineBreak(ch.text) {
			chars[ri].width = ch.xPad * scale
			ri++
			continue
		}
		if ch.isObject {
			chars[ri].width = ch.objWidth + ch.xPad*scale
			ri++
			continue
		}
		if ch.isColor {
			// A color emoji advances by the color font's own advance at the
			// em size. Apple Color Emoji on macOS follows CoreText, which
			// takes more than 1 em below 29 pt (sbixEmojiMetrics). The text
			// font's line height (1.18 em for SF) left a gap after each
			// emoji. A grid caller (EmojiBoxWidth) keeps the line-height
			// cell it was built against, and so does a cluster no color
			// font draws.
			w, ok := 0.0, false
			if cfg.Style.EmojiBoxWidth <= 0 {
				w, ok = ctx.emojiAdvance(ch.text, emSize(charFonts[ri]))
			}
			if !ok {
				w = lineHeight
			}
			chars[ri].width = w + ch.xPad*scale
			ri++
			continue
		}
		f := charFonts[ri]
		rj := ri + 1
		// A run is one font at one size. Sub/superscripts reuse the base
		// face at a reduced size (same .ttf, so same face pointer); the size
		// check keeps them out of the base run, otherwise they would be shaped
		// with the base font and take a base-size advance while rendering
		// small, leaving a gap after the glyph. Inline objects end a run too:
		// an object takes its declared width, not the placeholder glyph's
		// shaped advance, so it must not be shaped with the text around it.
		for rj < len(chars) && !chars[rj].isColor && !chars[rj].isObject &&
			!isHardLineBreak(chars[rj].text) &&
			charFonts[rj].face == f.face && charFonts[rj].size == f.size {
			rj++
		}
		runStart := chars[ri].byteI
		runEnd := chars[rj-1].byteI + chars[rj-1].byteL
		buf := f.shape(text[runStart:runEnd])
		// A nil buffer (shaping failed) or an empty one (no output glyphs for
		// non-empty text) both fall back to per-cluster measurement. Without
		// the len==0 guard an empty buffer would leave every cluster with no
		// glyph, marking the whole run absorbed and suppressing its caret stops.
		if buf == nil || len(buf.Info) == 0 {
			releaseShapeBuffer(buf) // nil-safe; empty buffers still recycle
			for k := ri; k < rj; k++ {
				chars[k].width = f.measureString(chars[k].text) +
					chars[k].xPad*scale
			}
			ri = rj
			continue
		}
		// Starting rune index (within the run) of each cluster. The scratch
		// buffer is safe to reuse across runs: every element is written below
		// before the glyph-assignment loop reads any.
		if cap(sc.startRune) < rj-ri {
			sc.startRune = make([]int, rj-ri)
		}
		startRune := sc.startRune[:rj-ri]
		acc := 0
		for k := ri; k < rj; k++ {
			startRune[k-ri] = acc
			acc += utf8.RuneCountInString(chars[k].text)
			chars[k].width = chars[k].xPad * scale
		}
		// Accumulate each shaped glyph's advance onto its owning cluster and
		// record the glyph in that cluster's stream. HarfBuzz sets a merged
		// glyph's cluster to the smallest rune index it covers, so the owning
		// cluster is the last one starting at or before that rune.
		for gi := range buf.Info {
			c := int(buf.Info[gi].Cluster)
			k := sort.Search(len(startRune), func(i int) bool {
				return startRune[i] > c
			}) - 1
			if k < 0 {
				k = 0
			}
			pos := buf.Pos[gi]
			ci := &chars[ri+k]
			ci.width += float64(pos.XAdvance) / 64.0
			sg := shapedGlyph{
				gid:  uint32(buf.Info[gi].Glyph),
				xAdv: float64(pos.XAdvance) / 64.0,
				yAdv: float64(pos.YAdvance) / 64.0,
				xOff: float64(pos.XOffset) / 64.0,
				yOff: float64(pos.YOffset) / 64.0,
			}
			if ci.nGlyphs == 0 {
				ci.glyph0 = sg
			} else {
				ci.glyphsEx = append(ci.glyphsEx, sg)
			}
			ci.nGlyphs++
		}
		// Every glyph has been copied out into shapedGlyph values; the pooled
		// buffer is done. Released here (not deferred) so a long layout does
		// not hold one buffer per run until the function returns.
		releaseShapeBuffer(buf)
		// A cluster that received no glyph from a run that shaped successfully
		// was absorbed into a neighbouring ligature (e.g. the alef of a
		// lam-alef, or the second half of an "fi"). Its advance is ~0 and the
		// caret must not stop inside it — carets land only at ligature
		// boundaries.
		for k := ri; k < rj; k++ {
			if chars[k].nGlyphs == 0 {
				chars[k].absorbed = true
			}
		}
		ri = rj
	}

	if cfg.Style.LetterSpacing != 0 {
		spacing := float64(cfg.Style.LetterSpacing) *
			float64(ctx.scaleFactor)
		for i := range len(chars) - 1 {
			if isHardLineBreak(chars[i].text) {
				continue
			}
			if isHardLineBreak(chars[i+1].text) {
				continue
			}
			// Spacing goes between visual units. A ligature is one unit, so
			// its clusters get no spacing between them: the gap goes after
			// the ligature's last (absorbed) cluster instead.
			if chars[i+1].absorbed {
				continue
			}
			chars[i].width += spacing
		}
	}

	// UAX #14 line-break opportunities for CJK and non-space wrap.
	charText := func(i int) string { return chars[i].text }
	charByte := func(i int) int { return chars[i].byteI }
	canBreakBefore := lineBreakOpportunities(sc.canBreak, text, len(chars), charByte)

	// Word-wrap into lines.
	wrapWidth := float64(-1)
	if cfg.Block.Width > 0 {
		wrapWidth = float64(cfg.Block.Width) * float64(ctx.scaleFactor)
	}
	indentUnits := float64(cfg.Block.Indent) * float64(ctx.scaleFactor)
	lines := wrapLines(nil, len(chars), cfg.Block.Wrap, wrapWidth,
		indentUnits,
		func(i int) float64 { return chars[i].width }, charText, canBreakBefore)

	// Build bidi char info once for all lines. Fully overwritten before use,
	// so the reused scratch needs no clearing.
	bidiChars := sc.bidiChars
	if cap(bidiChars) < len(chars) {
		bidiChars = make([]charBidiInfo, len(chars))
	} else {
		bidiChars = bidiChars[:len(chars)]
	}
	for i, ch := range chars {
		bidiChars[i] = charBidiInfo{byteI: ch.byteI, byteL: ch.byteL}
	}

	// Build Layout structures. allGlyphs/charRects/logAttrs run about one
	// entry per cluster, so presize to avoid append regrowth reallocation.
	allGlyphs := make([]Glyph, 0, len(chars))
	// Hit-test data (char rects, log attrs, their index maps, charRTL) is
	// over half of what a layout allocates, and only cursor and selection
	// queries read it. NoHitTesting skips all of it; the renderer and the
	// measure calls read only glyphs, items, lines and sizes.
	hitTest := !cfg.NoHitTesting
	var charRects []CharRect
	var charRectByIndex map[int]int
	var logAttrs []LogAttr
	var logAttrByIndex map[int]int
	if hitTest {
		charRects = make([]CharRect, 0, len(chars))
		// The maps get one entry per processed char (plus the end-of-text
		// attr), so presize to allocate their buckets once instead of growing
		// through several rehashes while filling.
		charRectByIndex = make(map[int]int, len(chars))
		// Every cluster contributes exactly one attr, either in the line loop
		// or in a post-pass for consumed spaces and hard breaks. +1 leaves room
		// for the end-of-text attr without a regrowth copy.
		logAttrs = make([]LogAttr, 0, len(chars)+1)
		logAttrByIndex = make(map[int]int, len(chars)+1)
	}
	// Exactly one Line per wrapped line, and at least one Item per line
	// (more when font/color/style splits occur mid-line).
	layoutLines := make([]Line, 0, len(lines))
	items := make([]Item, 0, len(lines))

	var totalWidth, totalHeight float64
	lineY := float64(0)

	baseColor := cfg.Style.Color
	if baseColor.A == 0 {
		baseColor = Color{0, 0, 0, 255}
	}

	// Bidi state. paraDir is the base direction of the paragraph the
	// current line is in; every wrapped line of a paragraph uses it.
	// lineRTL (reused per line) flags the line's chars in RTL runs, and
	// charRTL, parallel to charRects, is allocated at the first RTL char.
	paraDir := xbidi.LeftToRight
	var lineRTL []bool
	var charRTL []bool

	for lineIdx, li := range lines {
		if li.endChar < li.startChar {
			li.endChar = li.startChar
		}
		if (lineIdx == 0 || isHardLineBreak(chars[li.startChar-1].text)) &&
			li.startChar < len(chars) {
			paraDir = paragraphDirection(text[chars[li.startChar].byteI:])
		}

		linePixelW := li.width
		// Indent first: it narrows the width that alignment works inside.
		indentPx := lineIndent(indentUnits, li.paraStart)
		var alignOffset float64
		if wrapWidth > 0 {
			avail := wrapWidth - indentPx
			switch cfg.Block.Align {
			case AlignCenter:
				alignOffset = (avail - linePixelW) / 2
			case AlignRight:
				alignOffset = avail - linePixelW
			}
		}

		startByteIdx := 0
		if li.startChar < len(chars) {
			startByteIdx = chars[li.startChar].byteI
		} else if len(chars) > 0 {
			last := chars[len(chars)-1]
			startByteIdx = last.byteI + last.byteL
		}

		lineLen := 0
		if li.endChar > li.startChar && li.endChar <= len(chars) {
			lastCh := chars[li.endChar-1]
			lineLen = lastCh.byteI + lastCh.byteL - startByteIdx
		}

		cx := alignOffset + indentPx

		itemStart := len(allGlyphs)
		itemX := cx
		itemColor := false // whether the current item is a color-emoji run
		itemStyleKey := uint64(0)
		itemFace := baseFont.face
		itemPath := baseFont.path
		// itemSize is the pixel size the item's glyphs were shaped at, and
		// itemFit the cap-height match folded into it. The renderer re-derives
		// the size from the item's style, so it needs the factor, not the
		// size: a rich-text run's own size already rides on Item.Style.
		itemSize := baseFont.size
		itemFit := baseFont.fit
		// Logical byte span of the current item. Clusters are visited in
		// visual order, so for an RTL run the first-visited cluster is the
		// logical last; track min/max to keep StartIndex/Length logical.
		itemMinByte, itemMaxByte := startByteIdx, startByteIdx
		itemFirst := true

		flushItem := func(useOrig bool) {
			gc := len(allGlyphs) - itemStart
			if gc <= 0 {
				return
			}
			var w float64
			for _, gl := range allGlyphs[itemStart : itemStart+gc] {
				w += gl.XAdvance
			}
			length := itemMaxByte - itemMinByte
			if length < 0 {
				length = 0
			}
			items = append(items, Item{
				Style:                  cfg.Style,
				Width:                  w,
				X:                      itemX * pixelScale,
				Y:                      (lineY + ascent) * pixelScale,
				Ascent:                 ascent * pixelScale,
				Descent:                descent * pixelScale,
				GlyphStart:             itemStart,
				GlyphCount:             gc,
				StartIndex:             itemMinByte,
				Length:                 length,
				FontPath:               itemPath,
				FontScale:              itemFit,
				Color:                  baseColor,
				UseOriginalColor:       useOrig,
				UnderlineOffset:        deco.ulOffset * pixelScale,
				UnderlineThickness:     deco.ulThick * pixelScale,
				StrikethroughOffset:    deco.stOffset * pixelScale,
				StrikethroughThickness: deco.stThick * pixelScale,
				// Emoji items keep the line too: it runs under the whole
				// decorated span, as on WASM and in browsers.
				HasUnderline:     cfg.Style.Underline,
				HasStrikethrough: cfg.Style.Strikethrough,
				HasBgColor:       cfg.Style.BgColor.A > 0,
				BgColor:          cfg.Style.BgColor,
				StrokeWidth:      cfg.Style.StrokeWidth,
				StrokeColor:      cfg.Style.StrokeColor,
				HasStroke:        cfg.Style.StrokeWidth > 0 && !useOrig,
			})
			itemStart = len(allGlyphs)
		}

		var order []int
		order, lineRTL = visualOrderForLineDir(text, bidiChars,
			li.startChar, li.endChar, paraDir, lineRTL)

		processChar := func(ci int) {
			ch := chars[ci]
			if isHardLineBreak(ch.text) {
				return
			}

			// Split the item whenever the color-emoji state changes (so
			// emoji glyphs get their own item with UseOriginalColor set,
			// otherwise the color bitmap renders tinted and unscaled), the
			// style-run appearance changes (so each run's glyphs rasterize
			// with its own font size and color), or the measure font
			// changes. Splitting at font boundaries keeps each item's text a
			// single-script run, so the renderer reshapes exactly the run the
			// layout measured — essential for Arabic joining/ligatures, which
			// break when a mixed-script line is shaped as one unit.
			// The size is part of the split test alongside the face: the same
			// face can appear at two sizes (a rich-text size run, or a
			// cap-height-matched fallback next to the same font used
			// unscaled), and one item carries a single FontScale.
			face := charFonts[ci].face
			size := charFonts[ci].size
			if len(allGlyphs) > itemStart &&
				(ch.isColor != itemColor || ch.styleKey != itemStyleKey ||
					face != itemFace || size != itemSize) {
				flushItem(itemColor)
				itemX = cx
				itemFirst = true
			}
			itemColor = ch.isColor
			itemStyleKey = ch.styleKey
			itemFace = face
			itemSize = size
			itemFit = charFonts[ci].fit
			itemPath = charFonts[ci].path
			if itemFirst {
				itemMinByte = ch.byteI
				itemMaxByte = ch.byteI + ch.byteL
				itemFirst = false
			} else {
				itemMinByte = min(itemMinByte, ch.byteI)
				itemMaxByte = max(itemMaxByte, ch.byteI+ch.byteL)
			}

			// Emit the cluster's shaped-glyph stream when present, else a
			// single text-keyed glyph (GlyphID 0) that the renderer rasterizes
			// via re-shaping. The stream's advances must total ch.width so the
			// pen, CharRects and item width stay consistent: the glyphs carry
			// their HarfBuzz advances and the remainder (leading pad plus
			// letter spacing) rides on the last glyph. A single unshifted glyph
			// reproduces the old Glyph exactly, with GlyphID now populated.
			if ch.nGlyphs > 0 {
				var hbSum float64
				for j := 0; j < ch.nGlyphs; j++ {
					hbSum += ch.glyphAt(j).xAdv
				}
				extra := ch.width - hbSum
				last := ch.nGlyphs - 1
				for j := 0; j < ch.nGlyphs; j++ {
					sg := ch.glyphAt(j)
					xOff := sg.xOff
					if j == 0 {
						xOff += ch.xPad
					}
					adv := sg.xAdv
					if j == last {
						adv += extra
					}
					allGlyphs = append(allGlyphs, Glyph{
						Index:     uint32(ch.byteI),
						Codepoint: uint32(ch.byteL),
						GlyphID:   sg.gid,
						Shaped:    true,
						XOffset:   xOff * pixelScale,
						YOffset:   (sg.yOff + ch.yShift) * pixelScale,
						XAdvance:  adv * pixelScale,
						YAdvance:  sg.yAdv * pixelScale,
					})
				}
			} else {
				allGlyphs = append(allGlyphs, Glyph{
					Index:     uint32(ch.byteI),
					Codepoint: uint32(ch.byteL),
					XOffset:   ch.xPad * pixelScale,
					XAdvance:  ch.width * pixelScale,
					YOffset:   ch.yShift * pixelScale,
				})
			}

			if !hitTest {
				cx += ch.width
				return
			}
			crIdx := len(charRects)
			charRects = append(charRects, CharRect{
				Rect: Rect{
					X:      float32(cx * pixelScale),
					Y:      float32(lineY * pixelScale),
					Width:  float32(ch.width * pixelScale),
					Height: float32(lineHeight * pixelScale),
				},
				Index: ch.byteI,
			})
			charRectByIndex[ch.byteI] = crIdx
			rtl := order != nil && lineRTL[ci-li.startChar]
			if rtl && charRTL == nil {
				charRTL = make([]bool, crIdx, cap(charRects))
			}
			if charRTL != nil {
				charRTL = append(charRTL, rtl)
			}

			attrIdx := len(logAttrs)
			// Word flags are not set here: this loop runs in visual
			// (bidi) order, while word runs are a property of logical
			// order. applyWordAttrs fills them in once, below.
			logAttrs = append(logAttrs, LogAttr{
				IsCursorPosition: !ch.absorbed,
				IsLineBreak:      isHardLineBreak(ch.text),
			})
			logAttrByIndex[ch.byteI] = attrIdx
			cx += ch.width
		}

		if order != nil {
			for _, ci := range order {
				processChar(ci)
			}
		} else {
			for ci := li.startChar; ci < li.endChar; ci++ {
				processChar(ci)
			}
		}

		flushItem(itemColor)

		layoutLines = append(layoutLines, Line{
			StartIndex: startByteIdx,
			Length:     lineLen,
			IsParagraphStart: lineIdx == 0 ||
				(li.startChar > 0 &&
					isHardLineBreak(chars[li.startChar-1].text)),
			Rect: Rect{
				X:      float32((alignOffset + indentPx) * pixelScale),
				Y:      float32(lineY * pixelScale),
				Width:  float32(linePixelW * pixelScale),
				Height: float32(lineHeight * pixelScale),
			},
		})

		totalWidth = max(totalWidth, indentPx+linePixelW)
		lineY += lineHeight
		if cfg.Block.LineSpacing > 0 && lineIdx < len(lines)-1 {
			lineY += float64(cfg.Block.LineSpacing) *
				float64(ctx.scaleFactor)
		}
	}
	totalHeight = lineY

	if hitTest {
		logAttrs = appendHardLineBreakAttrs(text, logAttrs, logAttrByIndex)
		logAttrs = appendWrapSpaceAttrs(lines, charText, charByte, logAttrs, logAttrByIndex)

		endAttrIdx := len(logAttrs)
		logAttrs = append(logAttrs, LogAttr{IsCursorPosition: true})
		logAttrByIndex[len(text)] = endAttrIdx

		applyWordAttrs(text, logAttrs, logAttrByIndex)
	}

	// Hand the working buffers back to the Context for the next layout.
	// Nothing below reads them, and none of their contents were retained by
	// the Layout being returned.
	sc.chars = recycleScratch(chars)
	sc.charFonts = recycleScratch(charFonts)
	sc.bidiChars = recycleScratch(bidiChars)
	sc.canBreak = recycleScratch(canBreakBefore)
	sc.startRune = recycleScratch(sc.startRune)

	result := Layout{
		Text:            text,
		Items:           items,
		Glyphs:          allGlyphs,
		CharRects:       charRects,
		CharRectByIndex: charRectByIndex,
		Lines:           layoutLines,
		LogAttrs:        logAttrs,
		LogAttrByIndex:  logAttrByIndex,
		charRTL:         charRTL,
		Width:           float32(totalWidth * pixelScale),
		Height:          float32(totalHeight * pixelScale),
		VisualWidth:     float32(totalWidth * pixelScale),
		VisualHeight:    float32(totalHeight * pixelScale),
	}
	if hitTest {
		result.buildPositionCaches()
	}
	return result
}

// buildVerticalLayout produces a vertical (top-to-bottom) layout. Items
// split where the measuring font or a rich run's style changes, so each
// rich run keeps its own style.
func (ctx *Context) buildVerticalLayout(clusters []graphemeCluster,
	text string, baseFont ftFont,
	cfg TextConfig, overrides *fontOverrides,
	fontAscent, fontDescent, lineHeight, pixelScale float64) Layout {

	baseColor := cfg.Style.Color
	if baseColor.A == 0 {
		baseColor = Color{0, 0, 0, 255}
	}

	var allGlyphs []Glyph
	var charRects []CharRect
	var items []Item
	charRectByIndex := make(map[int]int, len(clusters))
	logAttrs := make([]LogAttr, 0, len(clusters)+1)
	logAttrByIndex := make(map[int]int, len(clusters)+1)

	penY := fontAscent

	// The open item: its first glyph, first byte, pen y, and split keys.
	itemStart, itemByte := 0, 0
	itemY := penY
	var itemFace *font.Face
	var itemSize float64
	var itemKey uint64
	flush := func(endByte int) {
		if len(allGlyphs) == itemStart {
			return
		}
		items = append(items, Item{
			Style:      cfg.Style,
			Width:      lineHeight * pixelScale,
			X:          fontAscent * pixelScale,
			Y:          itemY * pixelScale,
			Ascent:     fontAscent * pixelScale,
			Descent:    fontDescent * pixelScale,
			GlyphStart: itemStart,
			GlyphCount: len(allGlyphs) - itemStart,
			StartIndex: itemByte,
			Length:     endByte - itemByte,
			Color:      baseColor,
		})
		itemStart = len(allGlyphs)
	}

	for ci, cl := range clusters {
		if isHardLineBreak(cl.text) {
			continue
		}

		measureFont := baseFont
		var key uint64
		if ov := overrides.at(ci); ov != nil {
			if ov.font.face != nil {
				measureFont = ov.font
			}
			key = ov.styleKey
		}
		if len(allGlyphs) > itemStart &&
			(measureFont.face != itemFace || measureFont.size != itemSize ||
				key != itemKey) {
			flush(cl.byteI)
		}
		if len(allGlyphs) == itemStart {
			itemByte = cl.byteI
			itemY = penY
			itemFace, itemSize, itemKey = measureFont.face, measureFont.size, key
		}

		charW := measureFont.measureString(cl.text)
		centerX := (lineHeight - charW) / 2.0

		allGlyphs = append(allGlyphs, Glyph{
			Index:     uint32(cl.byteI),
			Codepoint: uint32(cl.byteL),
			XOffset:   centerX * pixelScale,
			XAdvance:  0,
			YAdvance:  -lineHeight * pixelScale,
		})

		crIdx := len(charRects)
		charRects = append(charRects, CharRect{
			Rect: Rect{
				X:      0,
				Y:      float32((penY - fontAscent) * pixelScale),
				Width:  float32(lineHeight * pixelScale),
				Height: float32(lineHeight * pixelScale),
			},
			Index: cl.byteI,
		})
		charRectByIndex[cl.byteI] = crIdx

		attrIdx := len(logAttrs)
		logAttrs = append(logAttrs, LogAttr{IsCursorPosition: true})
		logAttrByIndex[cl.byteI] = attrIdx

		penY += lineHeight
	}
	flush(len(text))

	logAttrs = appendHardLineBreakAttrs(text, logAttrs, logAttrByIndex)
	endIdx := len(logAttrs)
	logAttrs = append(logAttrs, LogAttr{IsCursorPosition: true})
	logAttrByIndex[len(text)] = endIdx

	applyWordAttrs(text, logAttrs, logAttrByIndex)

	totalH := penY

	lines := []Line{{
		StartIndex: 0,
		Length:     len(text),
		Rect: Rect{
			X: 0, Y: 0,
			Width:  float32(lineHeight * pixelScale),
			Height: float32(totalH * pixelScale),
		},
		IsParagraphStart: true,
	}}

	result := Layout{
		vertical:        true,
		Text:            text,
		Items:           items,
		Glyphs:          allGlyphs,
		CharRects:       charRects,
		CharRectByIndex: charRectByIndex,
		Lines:           lines,
		LogAttrs:        logAttrs,
		LogAttrByIndex:  logAttrByIndex,
		Width:           float32(lineHeight * pixelScale),
		Height:          float32(totalH * pixelScale),
		VisualWidth:     float32(lineHeight * pixelScale),
		VisualHeight:    float32(totalH * pixelScale),
	}
	result.buildPositionCaches()
	return result
}
