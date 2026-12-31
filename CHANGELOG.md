# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [v1.33.0] - 2026-12-31

### Changed

- **Small color emoji on macOS are the size CoreText draws them.** Apple Color
  Emoji was 1 em at every size. Below 24 pt the bitmap is now larger than 1 em,
  and below 29 pt the advance is too: at 13 pt the box is 16.25 pt and the
  advance is 17 pt. Line height does not change. Grid callers (`EmojiBoxWidth`)
  keep their cell. Other color fonts do not change.

## [v1.32.0] - 2026-12-29

### Added

- **Semibold text (go-gui-org/go-gui#1725).** `TypefaceSemibold` and
  `TypefaceSemiboldItalic` ask for weight 600. Text draws with the first of
  these that the family has: a semibold face, a variable face set to 600, the
  bold face, the regular face. Helvetica and DejaVu Sans have no semibold face,
  so there semibold looks the same as bold.

### Fixed

- **Bold works in families that ship only as a variable font.** The weight of
  the style did not set the `wght` axis, so SF (the macOS system font) drew bold
  text as regular. It now draws bold. Text in such a font changes its look and
  its width. A `wght` value in `VariationAxes` still wins.
- **A "Semibold" keyword in a font name now applies on native builds.** It was
  ignored, so "Family Semibold" drew as regular. The web build already applied
  it.

## [v1.31.0] - 2026-11-30

### Added

- **OpenType features reach the shaper (#212).**
  `TextStyle.Features.OpenTypeFeatures` was dropped before HarfBuzz, so only
  `subs` and `sups` had any effect, and those are made by size, not by shaping.
  Features such as `liga=0` or `calt=0` now apply. Use them to turn off code
  ligatures in fonts like Fira Code and JetBrains Mono. `subs`, `sups` and tags
  that are not 4 bytes are skipped. A style with no features shapes as before.
- go-gui's `tnum` (tabular numbers) in content transitions now takes effect.

## [v1.30.0] - 2026-11-25

### Added

- **`Layout.LineEndCursorPos` (#206).** Returns the caret at the end of a line
  by line index. Use it to draw the caret at the end of a soft-wrapped line. It
  uses the right-to-left data of the layout, which callers cannot get.

### Fixed

- **The caret at the end of right-to-left text is on the correct edge (#206).**
  `GetCursorPos` at the end of a line now puts the caret on the trailing edge of
  the last char of the line, in logical order. For a Hebrew line that is the
  left edge. Before, it was always the right edge, so the start and the end of a
  Hebrew word had the same caret. On a mixed line the caret follows the last
  char: after `abc אבג` it is at the left edge of `ג`.

## [v1.29.3] - 2026-11-24

### Fixed

- **CJK ideographs fill their two terminal cells (#207).** A grid caller (one
  that sets `TextStyle.CellWidth`) now gets a fallback face with ideographs
  sized so one ideograph is exactly two cells wide, clamped to 0.8×–1.3×.
  Before, the face was sized to match the primary font's cap height, so an
  ideograph filled only 80–85% of its box and a gap showed after each one.
  Callers that do not set `CellWidth` keep the cap-height fit. Ghostty sizes CJK
  fallbacks the same way.

## [v1.29.2] - 2026-11-22

### Changed

- **Dependency updates (#204).** The pinned golangci-lint goes from v2.14.0 to
  v2.15.0 and pkgsite from v0.6.0 to v0.7.0. `backend/ebitengine` and the
  examples now require go-glyph v1.29.1. The public API does not change.

## [v1.29.1] - 2026-11-22

### Fixed

- **Hinted bowls no longer lean (#198).** With hinting on, a stem whose width
  was not near a whole pixel kept its width and snapped only its left edge. In
  an "o" the left wall then had a crisp outer edge and the right wall a crisp
  inner edge, so the letter leaned. Both stem edges now snap: the width rounds
  to whole pixels (at least 1) and the stem stays centered. Stems can draw
  slightly thinner or heavier than the raw outline.

### Changed

- **Hinting runs only at fractional scales (#198).** `EnableHinting` and
  `SetHinting(true)` now snap stems only when the scale factor is fractional,
  such as 1.25 or 1.5, the case hinting was added for (#191). At a whole scale
  (1, 2) text keeps the raw outline, which looked better there
  (go-gui-org/go-gui#1334). Hinted text still has uneven letter spacing: the
  snap moves the ink but not the advances, so a gap can be up to about 1 px off
  the font's spacing. This is now a documented limit of `EnableHinting`.

## [v1.29.0] - 2026-11-22

### Added

- **`RendererConfig.EnableHinting`.** Turns on the stem snapping that v1.28.0
  added (#191). `Renderer.SetHinting` and `TextSystem.SetHinting` still switch
  it at run time.

### Changed

- **Stem hinting is off by default (go-gui-org/go-gui#1334).** v1.28.0 turned it
  on. The snap moves only the x position of a stem and not the advances, so
  straight and curved letters in one word look out of step and bowls lean
  (#198). Text now keeps its exact outlines unless the caller asks for hinting.
  To keep the v1.28.0 look, set `RendererConfig{EnableHinting: true}` or call
  `TextSystem.SetHinting(true)`. go-gui sets the value for each window, so its
  apps do not depend on this default.

### Deprecated

- **`RendererConfig.DisableHinting`.** Hinting is off by default, so the field
  is not needed. It still works and wins over `EnableHinting`, so a caller that
  set it for v1.28.0 keeps unhinted text.

## [v1.28.0] - 2026-11-19

### Added

- **`RendererConfig.DisableHinting`, `Renderer.SetHinting`,
  `TextSystem.SetHinting`.** Turn off the stem snapping described below. A
  change clears the glyph cache. No effect on WASM.

- **Variable fonts follow `VariationAxes`, with automatic optical sizing
  (#194).** Variable fonts drew their default instance at every size, and
  `TextStyle.Features.VariationAxes` had no effect. `opsz` is now set to the
  point size (px / scale factor), clamped to the axis and rounded to half
  points, as CoreText and browsers do. A caller `opsz` in `VariationAxes`
  replaces it. Each axis set gets a cached instance face sharing the parsed font
  (at most 64 per font). The shaper gets the point size (HarfBuzz Ptem), so the
  AAT `trak` table applies at the real size. The glyph cache key includes
  `VariationAxes`. SF widths now match CoreText within 1%.

- **Stems are darkened on macOS to match Core Graphics weight (#194).** Before
  the fill, each glyph outline moves outward by a fraction of a pixel (the
  `FT_Outline_EmboldenXY` method). The amount grows with the size (with a cap)
  and with the luminance bucket of the text color. Advances do not change, so
  layout does not change. Strokes are not darkened. macOS only.

### Fixed

- Vertical stems are now sharp at fractional scales such as 125%, not spread
  over two gray columns (#191). The pure-Go raster path did not align stems to
  the pixel grid. Light x-axis hinting now finds the vertical stems of each
  outline glyph and moves them to the pixel grid. A stem within 0.25 px of a
  whole width is rounded to it. Any other stem keeps its width, so letters keep
  their weight. Only its left edge moves to the grid. The rest of the outline
  moves by linear interpolation. Only the bitmap changes: advance widths, layout
  and caret positions stay the same. Hinting is on by default for render sizes
  up to 48 px. Slanted (italic) stems, color glyphs and WASM are not changed.

- Light text on a dark background no longer looks thin, dim and soft (#189). The
  pure-Go raster path wrote raw glyph coverage. The old Windows GDI backend
  applied gamma 1.8, and that step was lost in #37. Glyph coverage is now
  corrected by the luminance of the text color: light text gets gamma 1.8,
  mid-luminance text gets gamma 1.4, and dark text keeps raw coverage. The curve
  is part of the glyph cache key, so the same glyph drawn dark and light uses
  two atlas entries. Color glyphs and emoji are not changed. WASM is not
  changed, because Canvas2D does its own gamma.

- **Windows line box uses OS/2 typo metrics when the font lacks
  `USE_TYPO_METRICS` (#195).** Segoe UI's line box came from hhea (2210/514 @
  2048 = 1.33 em), ~12% taller than SF on macOS. On Windows, the line box is now
  built from the OS/2 typo metrics: the recommended line height of the typo
  values (1.15 em floor), with the extra space split evenly above and below (CSS
  half-leading). Leading is folded in, so `FontMetrics().LineGap` reports 0 for
  those fonts. Typo values apply only when ascent+descent >= 0.75 em and the
  typo line is shorter than hhea, so placeholder or hostile values fall back
  instead of growing a line. Segoe UI at 16 px: line advance 21.28 -> 18.40 px;
  bitmap emoji sized by `Item.Ascent` renders ~23% smaller.

## [v1.27.0] - 2026-11-17

### Added

- **`ErrTextSystemFreed`.** Returned by `TextSystem` methods called after
  `Free`.
- **`CursorPosition.Width`.** It is 0 on horizontal layouts. On a vertical
  layout the caret is a horizontal bar `Width` wide at `Y`, with `Height` 0.
  Code that draws its own caret must check `Width`.

### Changed

- **Layout-cache pruning is throttled.** `Commit` scans the layout cache for
  expired entries at most every quarter of the eviction age (1.25 s by default),
  not every frame. Cache eviction no longer allocates. An unused entry can now
  live up to 25% longer than `evictionAge`.
- **Doc tools moved to a separate module.** gomarkdoc and pkgsite now live in a
  separate `tools/docs` module. go-glyph's `go.mod` no longer brings about 55
  tool-only modules (go-git, viper, cobra, ...) into consumers' module graphs.
  `docs/api/API.md` no longer documents example programs.
- **Font sizes are clamped to `MinFontSize`–`MaxFontSize`.** Font sizes are now
  clamped to `MinFontSize` (0.1) – `MaxFontSize` (500) on every backend. This
  applies to `TextStyle.Size` and to sizes in font names. Infinite and NaN sizes
  still fall back to the font-name size or 16. Before, sizes were unbounded, and
  the native shaper could compute an out-of-range scale and return infinite
  layout geometry. `ValidateSize` now rejects NaN.

### Fixed

- **Screen readers hear a line change that came during the debounce.**
  `Announcer.AnnounceLineNumber` marked a line as announced even when the
  debounce dropped the message, so that line was never read. It now marks the
  line only when it posts the message.
- **Caret, selection and click-to-caret work on vertical layouts.** On
  `OrientationVertical`, `GetCursorPos` returned a caret as tall as the whole
  column, `GetSelectionRects` covered the whole column, and `GetClosestOffset`
  returned 0. They now follow the chars in the column.
- **Drawing emoji from several Contexts at once is race-free.** Glyph rendering
  now holds the shared font's lock when it reads glyph data. Before, a color
  emoji drawn in one window could change the bitmap size that another window
  read at the same time.
- **`Block.Indent` geometry.** Indented lines now wrap inside `Block.Width`, and
  `Line.Rect.X`, the caret and `Layout.Width` include the indent. A negative
  indent is now a real hanging indent: the first line of each paragraph starts
  at 0 and the following lines start at `-Indent`. Before, the first line was
  drawn left of the box. A positive indent now applies to the first line of
  every paragraph, not only the layout's first line.
- **`TextSystem` no longer panics after `Free`.** Measuring, layout and font
  methods return `ErrTextSystemFreed`, and `ListFontFamilies` returns nil.
  Before, they dereferenced the freed context.
- **Shaping from several Contexts at once is race-free.** Two Contexts (for
  example, two go-gui windows) that lay out text with the same font on different
  goroutines no longer race on the font's internal caches. Shaped widths no
  longer depend on the size at which a color glyph was last drawn.
- **Font discovery skips non-regular files.** A named pipe or other special file
  with a font extension in a font directory no longer hangs `NewContext`.
  `AddFontFile` on such a path now returns an error instead of blocking.
- **Malformed fonts no longer crash the process.** A font whose tables make the
  parser panic no longer crashes font discovery, `AddFontFile`, or glyph
  rendering. The font or glyph is skipped. A panic inside the color-glyph path
  no longer leaves the shared face locked.
- **Undo history cap and no-op mutations.** `UndoManager` now enforces
  `maxHistory` while typing, not only on flush and redo, and no longer records
  mutations that changed nothing. Before, such a mutation cleared the redo
  stack.
- **Deletes on layouts without hit-test data.** Backspace, Delete and word/line
  deletes no longer remove the whole text before the caret when the layout was
  built without hit-test data (`NoHitTesting`, or a layout cached by
  `DrawText`/`TextWidth`). Backspace and Delete fall back to grapheme
  segmentation, and word/line deletes do nothing.
- **Caret at a soft wrap that consumes no space.** With `WrapChar` or a CJK
  break, the caret at the start of a wrapped line was drawn at the left edge of
  the line above. It now sits on the line it moves to, as the cursor movement
  functions already assume.
- **Inline object width after same-font text.** Inline objects in
  `LayoutRichText` keep their declared `Width` on native backends when they
  follow text in the same font. The placeholder glyph's advance replaced it
  before, and following text overlapped the object.

## [v1.26.5] - 2026-11-13

### Fixed

- **CR and CRLF are hard line breaks (#159).** Lone CR and CRLF pairs now break
  lines like LF does. `GetParagraphAtIndex` also stops scanning once the
  paragraph end is found instead of walking the whole text.

### Changed

- **Bump x/image, x/text, x/pkgsite and ebiten (#161).** `x/image` v0.48.0,
  `x/text` v0.44.0, `x/pkgsite` v0.6.0 and `ebiten` v2.10.6, with transitive
  `x/*` bumps and `go mod tidy` across all modules.

## [v1.26.4] - 2026-10-12

### Fixed

- **Color emoji take the emoji font's own width, size and baseline, as in a
  browser (#156).** A color emoji used to take one line height of the text font
  as its advance (1.18 em with SF), and its bitmap was stretched over the text
  font's line box. This left a gap after each emoji and drew it too low. Now the
  advance comes from the color font (1 em for Apple Color Emoji). The bitmap is
  scaled to the em and placed by the font's bearings. Apple Color Emoji also
  drops 0.125 em, where CoreText draws it. Grid callers that set `EmojiBoxWidth`
  keep their cell.

## [v1.26.3] - 2026-10-10

### Changed

- **Two fewer heap allocations per layout and per glyph load (#154).** The font
  fallback path list is built in a buffer the caller keeps on the stack, and the
  monospace check matches case without making a lowercase copy of the font name.
  `BenchmarkLayoutText` goes from 34 to 32 allocations per op.
- **`golang.org/x/image` and `golang.org/x/text` are bumped, and `go fix`
  modernizers are applied (#153).** A module that builds against go-glyph picks
  up the newer `x/image`, `x/sys`, `x/text` and `x/tools` versions.

## [v1.26.2] - 2026-10-06

### Changed

- **Draw and measure calls cache layouts without hit-test data (#151).**
  `DrawText`, `TextWidth`, `TextHeight`, and `InkBounds` never read character
  rects, log attrs, or the cursor and word caches, which were over half of what
  a layout build allocated. Their cached layouts now skip that data.
  `LayoutTextCached` rebuilds such an entry in place with the data when it needs
  it. In a terminal redraw stress test, peak footprint fell about 30% and bytes
  allocated by half.
- **golangci-lint is pinned in a `tools/lint` module (#150).** Local lint and CI
  use the same version.

## [v1.26.1] - 2026-09-30

### Fixed

- **Latin fallback uses the default sans face before CJK (#147).** A Latin
  letter the primary face lacks resolved to the first monochrome font that
  covers it: the CJK collection, keeping about 30 MB resident for one glyph. The
  default sans face is now tried first for Latin, Greek, Cyrillic, and
  script-neutral text it covers. Other scripts keep tier order.

## [v1.26.0] - 2026-09-23

### Added

- **`Renderer.DrawCompositionTransformed`.** Draws the IME preedit underlines
  and cursor through an affine transform. Use it with `DrawLayoutTransformed` so
  the feedback stays on the rotated glyphs.
- **Affine transform helpers.** `IsIdentity`, `IsFinite`, `AffineScale`,
  `Inverse`, and `AffineRotationAround`, with non-finite transform guards.
  Backgrounds and decorations now rotate with glyphs through the new
  `TransformedFillBackend` (#134).
- **Shared font-name parsing.** Native and WASM Pango font-name parsing is one
  implementation (`fontname.go`), with a shared WASM CSS font builder and a
  face-path encoding plus TTC loader (`facepath_puregoft.go`) (#139).
- **Shared wrap and draw helpers.** Wrapping logic is unified into
  `layout_wrap_shared.go` for both FreeType and WASM, and background,
  decoration, and gradient-extent computation is shared (`draw_fill_shared.go`,
  `gradient.go`) so the atlas and WASM paths cannot drift apart (#141, #142).

### Fixed

- **Render path correctness, atlas memory, and decorations (#143).**
  `DrawLayoutPlaced` no longer applies the subpixel bin twice; upright
  placements snap to the device pixel grid and rotated ones rasterize at bin 0.
  Strokes use the fill's subpixel bin. `GlyphAtlas.Reset` deletes queued
  textures and drops extra pages, and `PurgeGlyphCache` reclaims GPU and heap
  memory. Non-finite placements are skipped on both paths. The draw origin is
  folded in before snapping. Atlas heap use is halved (one staging buffer),
  every backend implements `RectTextureUpdater` (`UpdateTextureRect`), and cache
  eviction is O(1). Underlines and strikethroughs use the font's post and OS-2
  metrics with em-based fallbacks on both paths.
- **Layout correctness, undo/redo, bidi ordering, and WASM parity (#142).**
  Wrapped-line width uses the correct prefix width, with shared UAX #14 (CJK)
  line-break support on WASM. `DeleteBackward` and `DeleteSelection` report the
  range convention `UndoManager` expects, and all public mutation helpers clamp
  out-of-range cursors and stale layouts. `LayoutRichText` accepts empty runs
  and bounds total length with `MaxRichTextLength`. Clicks on a character's
  trailing half move the caret past it. Bidi implements UAX #9 rule L2 with
  per-paragraph direction, correct RTL caret edges, and one selection rectangle
  per visually contiguous piece. Letter spacing skips ligature interiors, and
  word attributes stay paired inside grapheme clusters.
- **Draw path correctness (#141).** WASM no longer applies fill alpha twice,
  diagonal gradients get a fill style, and vertical gradient spans stop
  double-counting the draw origin. Atlas gradient strips sample each glyph's own
  top, leave color-emoji bitmaps unmultiplied, and place scaled emoji through
  the shared `emojiQuadBox`.
- **Font discovery against script-font aliasing and relative dirs (#140).**
  Generic aliases match whole family names through a ranked table, relative
  directories are never walked, Windows falls back through `%SystemRoot%`, Linux
  reads `XDG_DATA_HOME` and `XDG_DATA_DIRS`, and discovery results are cached
  per process with per-`Context` copies.
- **Context review findings (#139).** Generic aliases prefer the Regular-weight
  upright face, every `.ttc` face is registered, the renderer resolves names
  through its own `Context`, NaN and Inf scales and sizes are rejected, CJK
  needles no longer match Devanagari and Khmer families, the fallback eviction
  queue is a fixed-capacity ring buffer, and `Context.Free` clears every cache.
- **IME composition review findings (#138).**
- **An empty preedit now ends IME composition.** `HandleMarkedText("")` was
  rejected by input validation, so the old preedit stayed on screen after the
  user deleted it.
- **`SetClauses` copies its input.** It kept the caller's slice, and a later
  `ClearClauses` + `HandleClause` wrote into the caller's memory.
- **The preedit cursor offset is clamped** to the preedit and moved to a rune
  start. A bad offset put the caret in committed text or hid it.
- **Clauses are clipped to the preedit**, so a bad clause cannot underline
  committed text. `HandleClause` and `SetClauses` keep at most 256 clauses.
  Negative clause starts shrink the clause, negative `Start` positions clamp to
  0, and empty clauses are dropped.
- **`HandleClause` sets `SelectedClause`** for a selected clause.
- **Bitmap raster hardening (#136).** Allocation limits, oversize downscale, and
  COLR foreground handling.
- **Glyph atlas hardening (#135).** Bounds checks, nil-backend guards, and
  overflow fixes with saturated sizing and documented `Reset` invalidation.
- **Box drawing review findings (#137).** `drawBoxGlyphTo` guards kind and
  codepoint mismatches, saturating int conversion, with per-item validation
  hoisted out of the fill loop.
- **Dead key + space gives the accent alone.** Added ý, Ý and Ÿ.
- **`DrawComposition` keeps the cursor color's alpha** and scales it by about
  70%. Before, it replaced the alpha with 178. It no longer allocates per frame.

### Changed

These break the v1 API on purpose. go-gui and its sibling repos are the only
clients, and none of them call these functions.

- **BREAKING: `CompositionState.HandleMarkedText` returns `error`, and
  `HandleInsertText` returns `(string, error)`.** Before, invalid input was
  dropped with no signal.
- **BREAKING: `CompositionState.CompositionBounds` and `GetClauseRects` take
  `*Layout`, like the other layout query methods.** A nil layout gives no
  result.

### Removed

- `Renderer.DrawLayoutWithComposition`. It ignored the composition state. Use
  `DrawLayout`, then `DrawComposition`.
- `CompositionCommitted`. No code set this phase.

## [v1.25.2] - 2026-09-16

### Changed

- **Dependencies updated (#132).** typesetting v0.3.4 to v0.3.5, x/image v0.44
  to v0.46, x/text v0.40 to v0.42, ebiten v2.9.9 to v2.9.11. The typesetting
  `replace` directive is gone, because the fork now matches upstream v0.3.5.
  Consumers resolve the same upstream typesetting module that glyph builds
  against.

## [v1.25.1] - 2026-09-09

### Fixed

- **Word wrap no longer emits a zero-length line before a word that is wider
  than the wrap width.** uniseg reports a line-break opportunity directly after
  a hard newline. When the next word overflowed, the wrap pass took that
  opportunity even though it sat at the line's own start, and produced an empty
  line whose `StartIndex` duplicated the following line's. `MoveCursorUp`
  skipped that line during its line search, then landed back on it, so a caret
  below an overlong unbroken line could not be moved up past the line above it.
  Vertical caret motion now walks the full text.
- **`GetCursorPos` answers for the byte a soft wrap consumed.** A wrap breaks at
  a space, and that space belongs to no line, so it carries no log attribute —
  yet it is the index `MoveCursorUp`, `MoveCursorDown` and a click past a line's
  right edge all return for the end of that line. `GetCursorPos` refused it, so
  a caller was handed a caret index it could not draw: moving up or down through
  a wrapped paragraph with a preferred x beyond the lines (which an overlong
  unbreakable line sets) made the caret disappear on every line but the first
  and the last. It now returns the line's end geometry for such an index.

## [v1.25.0] - 2026-09-04

### Added

- **`(*TextSystem).SetDPIScale` and `DPIScale`, so a window that moves to a
  display with a different scale factor can re-shape and re-rasterize at the new
  density.** A `TextSystem` took its scale from the backend once, at
  construction, and neither `Context` nor `Renderer` could be re-pointed
  afterwards: text stayed at the density of the display the window was created
  on while the host's own geometry followed the new one. `SetDPIScale` updates
  both and purges the layout and glyph caches, whose keys do not carry the
  scale. An unchanged or non-positive value is a no-op, so a resize handler may
  call it every frame.
- **`SetDPIScale` on the bundled backends** (`ebitengine`, `android`, `ios`,
  `web`, `gpu`), which own the logical-to-physical placement scale. Pair it with
  `(*TextSystem).SetDPIScale`: one moves the glyphs, the other moves the quads
  they are drawn into.

## [v1.24.0] - 2026-08-30

### Added

- **`RectTextureUpdater`, an optional `DrawBackend` extension for sub-rectangle
  texture uploads (#125).** Implement it on a backend whose draw calls sample a
  texture at the moment they are issued, and the renderer will push newly
  rasterized glyphs to the GPU mid-frame at a cost proportional to the new
  glyphs rather than to the whole page. Purely additive — a backend that does
  not implement it compiles and behaves exactly as before, batching to
  `(*Renderer).Commit` at the frame boundary.

### Fixed

- **Text no longer renders blank on its first appearance under OpenGL (#125).**
  The atlas rasterizes a glyph into CPU staging on first use and deferred the
  GPU upload to `Commit`, on the documented assumption that hosts commit before
  the render pass samples the textures. True for Metal and for software
  renderers, which record commands and rasterize at present time; false for
  OpenGL, where `glDrawArrays` samples the texture as it stands at that point in
  the command stream. A quad emitted in the same pass that rasterized its glyph
  therefore sampled empty texels, and the text appeared only on the next frame —
  which, in an app that draws on demand, could mean whenever the user next moved
  the mouse. Each page now tracks the region rasterized into since its last
  upload and sends it between the resolve pass and the emit passes, gated on
  `RectTextureUpdater` so backends that do not need it do not pay whole-page
  transfers per draw call.

## [v1.23.0] - 2026-08-18

### Added

- **Word segmentation is available without a `Layout` (#119).**
  `WordBoundsInString`, `WordStartLeft`, and `WordStartRight` apply the same
  class-run rules as `GetWordAtIndex` and `MoveCursorWordLeft`/`Right` to a
  plain string, for callers that need word motion before a layout exists — a
  text field with no measurer, or a headless test. The only difference is
  grapheme clusters: with no `LogAttrs` to consult, a ZWJ between word runes
  splits them, so callers holding a `Layout` should keep using the methods. A
  test asserts the two agree at every index of a corpus covering every class
  transition.

### Fixed

- **Word boundaries are real segmentation, not a whitespace test (#119).**
  `LogAttr.IsWordStart`/`IsWordEnd` came from a space-or-tab comparison, so
  `foo.bar.baz` was one word, `a+b` was one word, and CJK text had no interior
  boundaries at all — Ctrl+Left jumped a whole line of Japanese and double-click
  selected it. Words are now maximal runs of one rune class (whitespace,
  punctuation, word, Han, Hiragana, Katakana), so punctuation runs are words of
  their own and Japanese script transitions end a word. The flags are filled by
  one post-pass over the finished attribute table, shared by the FreeType and
  wasm backends and by the vertical layout paths, which had no word flags
  before. `GetWordAtIndex` is now total — every index yields a meaningful range,
  and an index in a whitespace run returns the run, matching the platform
  convention.

- **Wasm caret no longer stops inside a mandatory ligature (#120).** The
  Canvas2D backend set `LogAttr.IsCursorPosition` to `true` for every grapheme
  cluster, while the FreeType backend uses HarfBuzz cluster data and rejects
  positions inside a ligature. The wasm layout now infers the merge from
  `measureText` prefix widths on runs of joining scripts (Arabic, Syriac,
  Indic), draws the merged span in a single `fillText` — so the ligature
  actually forms, which per-cluster drawing never did — and marks the absorbed
  clusters zero-width and non-caret-stops. Latin runs are untouched: they cost
  no extra canvas calls, and the caret still stops inside an `fi`, as browsers
  do.

## [v1.22.0] - 2026-08-15

### Changed

- **`backend/ebitengine` is now its own module.** The root module previously
  required `hajimehoshi/ebiten/v2` solely for `backend/ebitengine`, dragging in
  the `oto/v3` audio stack and its transitive deps (gomobile, hideconsole, xgb,
  purego) for every consumer of go-glyph. The submodule keeps the same import
  path (`github.com/go-gui-org/go-glyph/backend/ebitengine`), so existing
  imports compile unchanged; the root `go.mod` no longer requires ebiten.
  `examples/demo` gains a require + replace for the submodule. CI builds the
  module on Linux (headless, build only) and tests it on macOS/Windows.

- **`make prepush` local validation gate.** New target running `test-race`,
  `vet`, `lint` (the CI-faithful package scope), `nocgo` (`CGO_ENABLED=0`
  build/vet/test of the root package), and `cross-build`.

## [v1.21.0] - 2026-08-14

### Added

- **Ink bounds: `(*TextSystem).InkBounds` and `(*Context).LayoutInkBounds`.**
  Both report the box a run actually paints into, in layout coordinates. The
  advance box a layout reports (`Width`/`Height`) spans the full ascent and
  descent plus every glyph's side bearings, whether or not the glyph paints
  there, so centring a single glyph on it — an icon, a check mark — leaves it
  visibly high and off to one side. Callers that centre one glyph inside a drawn
  frame centre on the ink box instead. The native path unions per-glyph outline
  extents; the Canvas2D path measures each run through `actualBoundingBox*`.
  Both report `ok=false` when a glyph cannot be measured (unloadable face,
  bitmap-only colour glyph, vertical orientation), so callers fall back to the
  advance box rather than mis-place the glyph.

## [v1.20.2] - 2026-08-13

### Fixed

- **Font cache memory is now reclaimed without new face churn.** The byte budget
  alone bounds retention only while new faces keep arriving; a session that
  loaded a big working set (e.g. a full ucs-detect sweep) held the budget's
  worth of faces forever. A background sweeper now evicts faces untouched for a
  short idle age and releases the memory deterministically, and the fallback
  resolution cache evicts FIFO instead of clearing the whole map on overflow, so
  scrolling a large buffer does not re-probe every cluster. Emoji fallback gets
  a fast path too: single-codepoint clusters are decided by cmap coverage alone,
  skipping the face load and HarfBuzz shape on a post-eviction re-probe.

## [v1.20.1] - 2026-08-12

### Fixed

- **The face LRU is now byte-budgeted, not entry-budgeted.** A single typeface
  with many faces (e.g. every box-drawing glyph as its own face at multiple
  sizes) previously evicted only when the count of entries exceeded the cap, so
  a large atlas-backed face could pin hundreds of megabytes while the cache
  looked small. The cache now tracks total resident bytes against a ceiling
  (default ~384 MB), evicting least-recently-used faces by byte weight, with a
  per-entry floor so a single oversized face cannot starve the rest. TUI-heavy
  workloads (terminals, editors) no longer balloon resident memory when
  switching between many fonts or sizes.

## [v1.20.0] - 2026-08-11

### Added

- **Box-drawing and block-element characters are now drawn procedurally at cell
  size.** Rendering U+2500–257F and U+2580–259F through the font gives visibly
  uneven TUI frames, and three separate causes stack. The cell origin's
  sub-pixel phase renders a 1px stem crisp in bin 0 and split across two columns
  in the others, so a fractional cell advance walks the bins and the border
  alternates between crisp and half-lit. A font's box glyph need not span the
  full advance or line box, so neighbouring cells gap at the join — and by how
  much is font-dependent. And the stem thickness comes from the font's design at
  that ppem, so it is not an integer number of pixels. Snapping at the caller
  fixes only the first. These codepoints now bypass the font entirely: every
  dimension is in whole physical pixels, stems are centered by integer division
  so the same weight lands at the same offset in every cell, and the drawn
  extent is the full cell box so neighbours abut. Shades (U+2591–2593) are
  uniform coverage fills rather than the font's stipple, so they stay flat under
  scaling. kitty, Alacritty, WezTerm and Ghostty all do this, for the same
  reasons (issue #99).

  On by default. `TextStyle.NoBuiltinBoxGlyphs` keeps the font's own glyphs;
  stroked runs (`StrokeWidth` > 0) always use the font, since a built-in fill
  inside a font-derived outline would not match. The cell defaults to
  `ceil(advance × scale)` by the run's ascent+descent, which fixes the weight
  and the phase but leaves a sub-pixel overlap wherever the advance is
  fractional — grid callers should set `TextStyle.CellWidth` and `CellHeight` to
  their real cell, which is what makes the joins exact. The atlas key is the
  cell geometry alone: the sub-pixel bin is deliberately absent (four identical
  copies would reintroduce the phase variation) and so is the font identity, so
  two faces at one cell size share the entry and a frame looks the same
  whichever monospace face the user picked.

- **Powerline separators U+E0B0–E0B3 are drawn when the font has none.** These
  are private-use codepoints, so a patched Nerd Font legitimately owns them and
  draws them to match the rest of its E0Bx family. Synthesis is therefore gated
  on an authoritative `.notdef` from the item's own face: the alternative in
  that case is tofu, not a different look.

- **The built-in box glyphs now reach WASM too.** The web backend has no
  rasterizer — it redraws text with Canvas2D `fillText` every frame — so there
  was no atlas for the geometry to land in, and box art in the browser kept all
  three artifacts the feature exists to remove. The drawing code now emits
  through a small sink: native backends fill a coverage buffer for the atlas as
  before, and WASM replays the identical geometry as `fillRect` calls and, for
  the arcs (U+256D–2570), diagonals (U+2571–2573) and Powerline chevrons, as
  stroked paths. Nothing is uploaded or cached per glyph, and the result is
  resolution-independent. A layout drawn under a rotation or skew keeps the
  font's glyphs, since snapping a cell to the pixel grid means nothing once the
  cell is no longer on it; U+E0B0–E0B3 also stay font-driven on WASM, because
  Canvas2D cannot report a `.notdef` (issue #101).

### Changed

- **The Canvas2D backend works at the device pixel ratio.** `BeginFrame` leaves
  the frame's base transform at the backend's `dpiScale` rather than the
  identity, so callers keep drawing in logical units on a canvas backed by
  physical pixels — which is what gives the built-in box glyphs a real pixel
  grid to snap to on a HiDPI display. A transformed layout composes with that
  base instead of replacing it. Pass the display's `devicePixelRatio` to
  `web.New` and size the canvas' drawing buffer accordingly, as
  `examples/showcase_web` now does; passing 1.0 keeps the previous behavior
  exactly.

### Fixed

- **Built-in box glyphs no longer gap inside a coalesced multi-cell run.** The
  cell-abutment guarantee held only when the caller drew one cell per
  `DrawText`, not when a terminal coalesces a span of same-styled cells into a
  single draw call — an entire `────────` frame rule in one call. Inside a run
  the pen steps by the font's fractional advance and each origin was floored to
  a whole physical pixel independently, so consecutive origins stepped by
  alternating floor and ceil of that advance while every bitmap stayed a
  constant `round(cell × scale)` wide. Wherever the step exceeded the bitmap
  width the cells failed to meet and a 1-pixel gap opened, on roughly a third of
  the boundaries at 1x and 2x. When the item declares a cell
  (`TextStyle.CellWidth`) and the glyph took the built-in path, its origin is
  now quantized to the nearest whole cell slot measured from the item's origin,
  using the same integer the bitmap width came from, so step and width agree by
  construction. Nearest slot rather than a running count, so a run whose advance
  and declared cell disagree slightly self-corrects instead of drifting, and no
  cell moves more than half a cell from where the pen put it. Font glyphs in the
  same run keep their existing placement, and both the atlas and Canvas2D paths
  are covered (issue #102).

- **WASM layout at a scale factor other than 1.0.** The Canvas2D layout divided
  every metric — advances, ascent, descent, item positions, wrap width — by the
  context's scale factor, on the assumption that `measureText` had returned
  physical pixels. It never did: the measurement font is built at the logical
  CSS size. Any scale but 1.0 therefore shrank the advances while leaving the
  drawn glyphs at full size, and the text piled up on itself. The layout is now
  logical throughout, and the device pixel ratio lives in the canvas transform
  where the browser applies it.

- **WASM layout items carry their `TextStyle`.** The Canvas2D layout left
  `Item.Style` zero and passed only the CSS font string along, so anything the
  renderer reads off the style was invisible to it — including
  `NoBuiltinBoxGlyphs`, `CellWidth` and `CellHeight`, which meant a grid
  caller's declared cell was ignored and the box-glyph opt-out never took.
  `LayoutRichText` assigns the run's merged style per item.

- **Rich-text runs inherit the grid geometry from the base style.**
  `mergeStyles` copied the run style wholesale and fell back to
  `TextConfig.Style` for only `FontName`, `Size` and `Color`, so every other
  field was dropped — and `LayoutRichText` is what stamps that result onto
  `Item.Style`. A grid caller that declared `CellWidth`/`CellHeight` once on the
  base style therefore got advance-derived cells for rich text, with the
  fractional-advance overlap the declared cell exists to remove, and a drawn box
  that did not match its grid. `EmojiBoxWidth` was lost the same way, and
  `NoBuiltinBoxGlyphs` on the base style never took effect at all, so a
  proportional-text opt-out silently rendered built-in box art. The three
  geometry fields now fall back to the base style when the run leaves them at 0.
  `NoBuiltinBoxGlyphs` has no unset sentinel, so it is the OR of the two:
  setting it on the base style opts out every run, and a run cannot opt back in
  (issue #105).

## [v1.19.0] - 2026-08-06

### Added

- **Fallback glyphs match the primary font's cap height.** Fallback faces were
  opened at the primary font's pixel size, which equalizes the em, not the
  visible letter size: a CJK or icon face reserves its em for other shapes, so
  its Latin and symbol glyphs read as "small" next to the surrounding text.
  Fallback faces now open at a size scaled by the cap-height ratio (what kitty
  and WezTerm do), so fallback letters are as tall as the primary's.
  `fallbackFitScale` measures the cap height lazily per face (memoized,
  panic-recovered like the rest of the font path) and clamps the correction to
  [0.8, 1.3] with a 0.02 deadband. Items split on size as well as face, and the
  fit rides to the renderer on `Item.FontScale`. PUA clusters are additionally
  re-ranked by Nerd Font probe coverage (`rankIconFallbacks`), dropping
  candidates that cover no probe rune so an unrelated glyph does not silently
  stand in for a missing icon.

### Fixed

- **Bare family key prefers the upright face on a weight tie.** When a family
  name resolves to several faces of equal weight, the resolver now picks the
  upright one instead of leaving the choice to registration order.
- **Scratch `CachedGlyph` slices are reused across draw calls.** The terminal
  steady-state frame path no longer allocates ~3000 slices per frame (issue
  #92); `BenchmarkTerminalFrame1500` pins the target at 0 allocs/op.

## [v1.18.3] - 2026-08-06

### Fixed

- **Atlas uploads batch to the frame boundary (per-call upload storm).**
  `drawLayoutImpl` and `DrawLayoutPlaced` defer dirty-page uploads to `Commit`
  instead of uploading the whole atlas page per draw call. A terminal frame
  issues hundreds of per-glyph text calls, so the v1.18.2 per-call upload
  multiplied the 4 MiB page transfer into GB-scale main-thread traffic whenever
  a frame rasterized any new glyph (measured: 1500 fresh glyphs cost 355 ms /
  5.86 GB of uploads; frame-boundary batching costs 17 ms / 43 MB). The
  issue-#89 guarantee is preserved — hosts call `Commit` after their draw pass
  and before the render pass samples the textures, so the upload still lands
  before the quads' first appearance.

## [v1.18.2] - 2026-08-05

### Fixed

- **Glyph atlas uploads now precede textured draws (one-frame lag).**
  `drawLayoutImpl` and `DrawLayoutPlaced` resolve every glyph in the layout,
  upload dirty atlas pages once, then emit quads. Previously the first
  appearance of a glyph sampled CPU-staging texels and rendered blank for one
  frame — most visible as text popping in one frame late.

## [v1.18.1] - 2026-08-05

### Fixed

- **Newline bytes are caret stops for paragraph cursor movement.** The caret now
  stops at `\n` inside a paragraph when moving left/right through text, so
  editing a multi-line paragraph behaves like an editor instead of skipping to
  the paragraph start/end.

## [v1.18.0] - 2026-07-26

### Added

- **Memory reclamation after a full clear.** `TextSystem.Purge` drops the layout
  cache and glyph cache and resets atlas pages without tearing down the
  `TextSystem`, so callers can reclaim heap and atlas memory mid-session — e.g.
  a terminal handling `CSI 3 J`. Supporting entry points: `GlyphAtlas.Reset` and
  `Renderer.PurgeGlyphCache` (both the common and wasm renderers).

### Changed

- **Dependencies: `go-gui-org/typesetting` pseudo-version bumped.**

## [v1.17.3] - 2026-07-19

### Changed

- **Layout: fewer allocations across the shaping pipeline.** Scratch buffers are
  reused across layout calls, grapheme segmentation runs once per layout,
  glyph-to-cluster assignment uses binary search, and the bidi pass is skipped
  for pure-LTR lines.
- **Fonts: parseFace opens lazily.** Font files are no longer fully slurped at
  parse time; the face opens on-demand, matching parseCoverage behavior.
- **Raster: scratch buffers reused.** Rasterizes and color paths share pooled
  scratch buffers.
- **Renderer: sampled glyph-cache eviction.** Cache ages are folded into
  glyph-cache values and eviction uses sampling rather than a full sweep.

## [v1.17.2] - 2026-07-18

### Added

- **Background cache warming.** The CJK fallback coverage cache is warmed
  asynchronously at `NewContext` time, reducing first-shaping latency without
  any API change.

## [v1.17.1] - 2026-07-17

### Changed

- **Struct field alignment.** `ftFont` and `Glyph` fields are reordered to
  minimize padding on 64-bit targets, shrinking per-instance memory with no API
  change.

## [v1.17.0] - 2026-07-17

### Added

- **CJK fallback follows the session locale.** The CJK fallback tier is
  reordered so the family matching the session locale (`LC_ALL` > `LC_CTYPE` >
  `LANG`) leads — zh-Hans/zh-Hant/ja/ko resolve to PingFang SC/TC, Hiragino/Yu
  Gothic, Apple SD Gothic/Malgun, etc. — so Han-unified ideographs render in the
  reader's regional shapes, matching how native terminals route CJK. Non-CJK or
  unset locales keep discovery order.
- **Font family enumeration.** New `(*TextSystem).ListFontFamilies()` returns
  the collected font family names (system discovery plus
  `RegisterAppFont`/`AddFontFile`), sorted case-insensitively and de-duplicated
  by case fold (first-seen display case wins). Leading-`"."` private names and
  generic aliases are excluded by construction. Not safe for concurrent use —
  call from the main/UI thread.

### Fixed

- **Fallback text no longer renders bold or italic.** Fallback tiers kept the
  first-walked face per family, and lexical walk order puts `-Bold` ahead of
  `-Regular`, so CJK/script fallback text could render in the wrong weight. The
  face closest to Regular weight (upright preferred on ties) now wins regardless
  of filename order.
- **Render-side text fallback matches layout selection.** The text rasterization
  path re-derived fallback from the raw tier list (color and emoji fonts first,
  no coverage filter), so a cluster rasterized by text could pick a different
  font than layout chose. Both now share one selection policy: monochrome fonts
  in fallback order, color fonts only as a last resort.
- **Default-ignorable coverage completed.** `isDefaultIgnorable` now covers the
  full Unicode 17.0 `Default_Ignorable_Code_Point` set (CGJ, Arabic letter mark,
  Hangul fillers, Mongolian variation selectors, bidi embeddings,
  shorthand/musical format controls, …), so clusters carrying these code points
  are not forced to a spurious fallback or tofu.

## [v1.16.2] - 2026-07-14

### Fixed

- **Text symbols across many blocks no longer render as tofu, and default-text
  emoji render as text.** v1.16.1 fixed the Misc Technical block one codepoint
  set at a time; the same over-broad classification remained elsewhere.
  `clusterIsEmoji` matched whole Unicode blocks (U+2600–U+27BF, U+1F000–U+1F0FF,
  U+1F300–U+1FAFF) as emoji. Two failures resulted: (1) the ~760 plain text
  symbols interleaved in those blocks — heavy asterisk U+2731 ✱, mahjong tiles,
  playing cards, alchemical and chess symbols, Supplemental Arrows-C — took the
  color-only path, found no color glyph, and rendered as the base font's
  `.notdef` box; (2) default-text emoji such as U+2733 ✳ (eight-spoked
  asterisk), ❄ ❤ ☀ ✂ — which carry the Emoji property but NOT Emoji_Presentation
  — were forced to their color form instead of the monochrome text glyph Unicode
  specifies. Replaced the block heuristics with a generated `emojiBaseRanges`
  table built from the Unicode **Emoji_Presentation** property, consulted by
  binary search. Now only default-emoji codepoints take the color path; text
  symbols keep their monochrome text-font fallback, and a default-text emoji
  goes color only when an explicit VS16 (U+FE0F) requests it — matching Core
  Text and Ghostty. The text-presentation fallback also now prefers a monochrome
  font over a color-emoji font that merely happens to cover the codepoint (and
  sorts earlier in the fallback list), falling back to color only when nothing
  monochrome covers it — so a reclassified glyph such as ✳ actually resolves to
  Menlo rather than Apple Color Emoji.
- **Rich text items propagate InlineObject metadata.** `IsObject` and `ObjectID`
  now survive layout so callers can identify object runs post-shape.
- **Script fallback prevents symbol tofu in rich text.** `LayoutRichText` falls
  back through script-specific shapers when the primary font lacks a glyph.
- **VS15 (U+FE0E) honored as a text-presentation request.** The variation
  selector now forces text presentation, matching VS16's color override.

### Changed

- Added `internal/genemoji` (wired into `go generate`) that regenerates
  `emoji_table.go` from a pinned Unicode `emoji-data.txt` release (currently
  17.0.0). Bump the version constant and re-generate to adopt newer emoji.
- **Face cache capacity raised** from 128 to 512 to prevent parse thrash under
  many-font workloads.
- **CI: macOS tests** probe fallback fonts via cmap cache to avoid OOM.

### Notes

- This release replaces the upstream `go-text/typesetting` dependency with
  `go-gui-org/typesetting` (PR #267, branch `fix/cff2-index-offsize-oob-alloc`)
  via a `replace` directive pending upstream merge. Consumers should not be
  affected.

## [v1.16.1] - 2026-07-12

### Fixed

- **Text symbols no longer render as tofu.** Codepoints such as U+23F5 ⏵ (the
  media triangles ⏴⏵⏶⏷) fell through to the base font's `.notdef` box instead of
  a real glyph. Two causes: `clusterIsEmoji` matched the whole Misc Technical
  block (U+2300–U+23FF), forcing a color-only fallback the triangles have no
  glyph for; and Apple's `.LastResort` font — which maps every codepoint to a
  placeholder box — shadowed real fonts (STIX) in the general fallback tier.
  Narrowed the emoji classification to the codepoints Unicode marks Emoji and
  excluded `.LastResort` from the fallback set, so such symbols now resolve to a
  real fallback glyph, matching Core Text.

## [v1.16.0] - 2026-07-12

### Added

- **Recommended line height.** `TextMetrics.LineHeight` reports the
  baseline-to-baseline advance a caller should use when stacking lines:
  ascent+descent+leading (the font's own line-gap hint), floored to 1.15×em so
  fonts with a zero line-gap hint — or synthesized fallback metrics — do not
  render cramped. Prefer it over `Height` for line stacking.

### Changed

- Multi-line layout now uses the recommended line height instead of
  ascent+descent, so the font's line-gap leading is no longer discarded and
  wrapped text stacks with correct spacing.
- **Shaped-glyph-stream rendering (pure-Go text backend).** Layout builds
  `Layout.Glyphs` directly from HarfBuzz output — each glyph carries its
  resolved glyph id, advances, and mark-positioning offsets — and the renderer
  rasterizes by glyph id, dropping the second per-glyph shaping pass. This
  positions combining marks across grapheme clusters, and makes the glyph count
  independent of the grapheme count (ligatures collapse clusters, marks add
  glyphs). Text that is unshaped, color emoji, or from a missing font falls back
  to the previous text-based rasterization.
- Carets now stop only at ligature boundaries, not inside a ligature (a
  ligature-absorbed cluster is no longer a cursor position).
- `Glyph.GlyphID` widened from `uint16` to `uint32` (fonts can exceed 65535
  glyphs).

### Fixed

- Combining marks are now x/y-offset relative to their base instead of advancing
  past it.

### Notes

- `DrawLayoutPlaced` callers must size the placement slice to
  `len(layout.Glyphs)` and index it by `GlyphInfo.Index` — the glyph count is no
  longer the grapheme count. The package doc example shows the pattern.

## [v1.15.0] - 2026-07-11

### Changed

- **Pure-Go text backends on all non-Darwin platforms.** Linux, Android, macOS,
  and Windows replace the cgo FreeType+HarfBuzz stack with `go-text/typesetting`
  (shaping, font parsing, discovery) and `golang.org/x/image/vector`
  (rasterization). Color emoji decode CBDT/sbix bitmaps; stroked text uses a
  pure-Go path stroker. The library now builds with `CGO_ENABLED=0` on these
  platforms — no `libfreetype`/`libharfbuzz`, no vendored static libs, no system
  packages. Android shares the Linux engine, differing only in font discovery
  (`/system/fonts` via go-text); example apps still use cgo for their platform
  shells. (#31, #32, #33, #35, #36, #37)

### Fixed

- Rich-text emoji rendering and baseline alignment. (#38)
- Increase subscript/superscript yShift for improved positioning. (#40)
- Render COLR v0 color emoji and stop the whitespace-dot fallback. (#41)

### Removed

- Vendored FreeType+HarfBuzz static libraries and headers (all of `deps/`), the
  Android/Docker dep-build scripts, and the `glyph_system` build tag — the
  library no longer links any C text library on the pure-Go platforms. (#31)

## [2.0.0] - 2026-07-08

### Added

- **FreeType+HarfBuzz text backend (Linux default).** Pango/CGo code path
  removed; Linux now uses statically-linked FreeType+HarfBuzz with color emoji
  support. Links only OS-default libraries (libc, libm, libz, libstdc++).
  Includes bidi, CJK line-wrap, pure-Go font discovery, and `AddFontBytes`.
  (#10, #16)
- **Native GLX backend on Linux.** `backend/gpu` now uses native GLX for OpenGL
  context and window handling — no SDL2 required. Links only X11, GL, and GLX.
  (#11, #18)
- **Native WGL backend on Windows.** `backend/gpu` now uses native WGL for
  OpenGL context and window handling — no SDL2 required. Links only `opengl32`,
  `gdi32`, `user32`. (#17, #19)
- **Vendored static libraries.** FreeType+HarfBuzz static libs are vendored in
  the repository; no build script required on Linux.
- **Darwin ASCII monospace fast-path.** Pure-Go shaping for ASCII content in
  monospace fonts skips CoreText, yielding ~500× speedup for cached layouts (68
  ns/op, 0 allocs). (#13, #15)

### Removed

- **Pango** text backend removed entirely. FreeType+HarfBuzz is now the sole
  Linux text path.
- **SDL2 backend** deleted (`backend/sdl2` module and `demo_sdl2` example). All
  GPU backends (macOS, Linux, Windows) now use native OS windowing.
- **ROADMAP.md** retired; planning moves to GitHub issues and project board.
- Stale BSD/MSYS2 install instructions removed from README.

### Changed

- **Breaking (Linux GPU):** `gpu.New()` parameter is now
  `*gpu.X11Handle{Display, Window}` instead of `SDL_Window*`. `WindowFlag()` and
  `WindowDrawableSize()` removed from the Linux backend.
- **Breaking (Windows GPU):** `gpu.New()` parameter is now
  `*gpu.Win32Handle{HWND}` instead of `SDL_Window*`. `WindowFlag()` and
  `WindowDrawableSize()` removed from the Windows backend.
- Linux: system pkg-config FreeType+HarfBuzz used by default (static vendored
  libs remain as fallback for systems without pkg-config).
- README rewritten for conciseness; expanded godoc for public API.

### Fixed

- `uniseg` used for wasm grapheme fallback, fixing emoji sequence rendering in
  wasm builds. (#8, #9)
- Layout items now split at rich-text run boundaries respecting per-run
  appearance; Pango markup demo dropped. (#22)
- PNG support enabled in vendored FreeType for color bitmap glyphs.
- CI modernized: removed stale Pango/SDL2 dependencies from Linux, Windows, and
  macOS jobs; lint now uses filtered package list with direct golangci-lint
  download.

## [1.14.0] - 2026-07-10

### Changed

- **Windows:** DirectWrite backend rewritten from CGo to pure syscall bindings,
  removing the C compiler requirement for the DirectWrite path. (#28)

### Fixed

- **Windows:** color emoji rendering in DirectWrite fixed after CGo→syscall
  port. (#29)
- Docs: stale SDL2 prerequisite description corrected in CONTRIBUTING.md.

## [1.13.1] - 2026-07-09

### Fixed

- **Windows:** detect proportional font substitution when the configured font
  family is unavailable and fall back to Consolas, preserving fixed-advance grid
  rendering. (#25)

### Changed

- Refactor: deduplicate draw and renderer logic between FreeType (Linux) and
  CoreText (Darwin) paths. (#23)

## [1.12.0] - 2026-06-28

### Added

- **`TextStyle.EmojiBoxWidth`:** grid callers (e.g. terminals) can set a target
  cell-box width (logical px) so color/emoji glyphs scale to fill their reserved
  cells at any DPI, instead of the font's narrower natural emoji advance.
  Implemented for the CoreText (Metal), pango (Linux) and Android draw paths;
  Windows carries a documented TODO; 0 keeps the previous sizing.

### Fixed

- **Emoji ZWJ ligatures:** couple/kiss sequences that CoreText decomposes into a
  zero-advance lead fragment plus a trailing glyph are now coalesced before
  per-cluster re-rasterization, so the whole grapheme reforms its ligature
  instead of rendering components (e.g. a standalone heart overflowing the
  cell).

## [1.11.0] - 2026-06-21

### Added

- **GPU backend tests:** batch vertex ordering, multi-quad offset, reset
  capacity retention, nil-window error guard, stub-platform DPI clamping and
  NaN/Inf handling (`backend/gpu/backend_test.go`,
  `backend/gpu/backend_stub_test.go`).

### Changed

- **`backend/sdl2` extracted to separate Go module** at
  `github.com/go-gui-org/go-glyph/backend/sdl2`. Root module no longer depends
  on `github.com/veandco/go-sdl2`. Downstream users who do not use the SDL2
  backend will no longer pull the binding.
- **`backend/gpu` Metal path no longer requires SDL2 C headers on macOS.**
  `metalInit` accepts `CAMetalLayer*` directly instead of `SDL_Window*`. Removed
  `-I/opt/homebrew/include/SDL2` and `-I/usr/local/include/SDL2` CGO flags. The
  caller (e.g. go-gui) owns window and layer creation.
- **Breaking (macOS):** `gpu.New()` parameter is now `CAMetalLayer*` instead of
  `SDL_Window*`. `WindowFlag()` and `WindowDrawableSize()` removed from macOS
  Metal backend (still present on Linux/Windows OpenGL).
- **DPI guard hardened:** `!(dpiScale > 0)` catches NaN, ±Inf, zero, and
  negative in one IEEE-754 expression. Removed `dpiScale` round-trip through CGo
  — C init functions never used it.
- Updated `demo_gpu` and `showcase_gpu` examples with platform-split helpers for
  the new API.
- CI: bumped GitHub Actions to latest major versions.

### Security

- `gpu.New()` nil-window guard returns error before CGo instead of passing a nil
  pointer to C.
- `metalInit` NULL guard in C returns early before any allocation.
- `backend/gpu` Metal path links only Apple frameworks (Metal, QuartzCore,
  Foundation) — no third-party C libraries.

## [1.10.0] - 2026-06-14

### Added

- **Phase B regression tests** (9 new test files, 15 fuzz targets, 1,378 LOC):
  cache-key regression, layout equivalence across Pango/Darwin, backend contract
  tests, accessibility manager tests, layout mutation and query fuzzing.
- **Phase C benchmarks:** `BenchmarkLayoutText`, `BenchmarkLayoutTextCached`,
  `BenchmarkLayoutRichText` in `context_darwin_test.go`. Baseline on Apple M5:
  cached layout 68 ns/op (0 allocs, ~500× faster than uncached 33.7 µs).
- Platform matrix in `doc.go` and `README.md` (shaper/rasterizer per OS). All
  six backends documented: ebitengine, gpu, sdl2, web, android, ios.
- **`GradientDiagonal`** direction for gradient text fills (top-left to
  bottom-right). De-duplicated `gradientColorForGlyph` across all draw backends.

### Changed

- **Phase D de-duplication:** Extracted `parseSizeFromStyle` and `mergeStyles`
  to `layout_shared.go` (pure Go, no build tags). Removed duplicates from
  `layout_darwin.go`, `layout_wasm.go`, `layout_android.go`.
- Prerequisites in `README.md` now list platform-specific requirements (macOS
  and Windows need no native C libraries for the root package).
- Module path: `github.com/mike-ward/go-glyph` →
  `github.com/go-gui-org/go-glyph`.
- Migrated `.golangci.yml` to v2 schema.
- README audited for stale sections: expanded backend table (6 backends),
  examples table (8 entries), clarified macOS prerequisites, removed false
  go.mod claim.

### Fixed

- **Glyph cache key collision:** cache keys now hash text (plus features, with
  GlyphID as ligature tiebreaker) — `GlyphID` alone was not unique across fonts
  or sizes.
- FreeType download: added SourceForge fallback and XZ validation.
- CGo export comments: added Go-style comments to single exported consts in
  `pango_cgo.go` for staticcheck compliance.
- Ebitengine CI: fixed headless environment detection in `examples/gpu`.
- Build tag on `layout_shared.go` and `layout_shared_test.go` (was breaking
  non-Darwin builds).
- `parseSizeFromFontName` stub for Linux and unsupported platforms.
- CONTRIBUTING license corrected to MIT (was incorrectly PolyForm
  Noncommercial).

## [1.8.1] - 2026-06-03

### Changed

- Reorder struct fields for optimal memory alignment across 10 files; reduces
  struct sizes by eliminating inter-field padding

## [1.8.0] - 2026-05-24

### Added

- Darwin: shaped glyph rendering via CTLine cluster shaping with OpenType
  calt/liga support
- Darwin: paragraph-level bidirectional reordering via
  `golang.org/x/text/unicode/bidi`
- Context: monospace-aware fallback font families with deduplication

### Fixed

- Darwin: duplicate-glyph bug in RTL shapeTextClusters

### Changed

- examples: add `golang.org/x/text` to go.mod/go.sum for all example modules

## [1.7.1] - 2026-05-16

### Fixed

- Darwin: wrap CGo entry points in `@autoreleasepool` to drain Apple-framework
  autoreleases
- Darwin: memoize font-name parsing; wire metrics cache to eliminate per-miss
  CGo allocs

### Changed

- examples/showcase_gpu: discard `Destroy`/`EndFrame` errors explicitly
  (errcheck)

## [1.7.0] - 2026-04-30

### Added

- Darwin: CoreText backend is now the default; legacy Pango path moved behind
  the `glyph_pango` build tag
- Darwin: arbitrary OpenType feature tags forwarded to CoreText
- Darwin: font variation axes and inline-object placeholders
- Darwin: per-run style by splitting per-line Items at run boundaries

### Fixed

- Darwin: preserve RGB channels for color emoji
- Darwin: pass sub/sup OpenType features through to CoreText
- Darwin: restore sub/sup size-scaling fallback
- README.md formatting

### Changed

- Darwin: drop dead types, gate metrics cache helpers behind build tag

## [1.6.5] - 2026-04-13

### Changed

- Modernize codebase with Go 1.26 idioms: min/max builtins, for-range loops,
  clear(), variadic max(), deleted redundant helpers

## [1.6.4] - 2026-04-08

### Added

- DirectWrite color emoji support on Windows
- Claude automation prompts and configuration

### Fixed

- Windows DPI handling in DirectWrite backend

### Changed

- Tidy example module dependencies to match root go.mod

## [1.6.3] - 2026-04-05

### Changed

- Update dependencies: ebiten v2.9.9, uniseg v0.4.7, purego v0.10.0

## [1.6.2] - 2026-04-05

### Fixed

- Correctness and robustness issues from adversarial code review

### Changed

- Windows CI: native CGo job with MSYS2, dynamic path resolution

## [1.6.1] - 2026-04-02

### Fixed

- Windows: `AddFontFile` now registers fonts via `AddFontResourceExW` instead of
  silently succeeding as a no-op
- Windows: grapheme clusters now render full cluster text instead of only the
  first rune (fixes emoji sequences and combining marks)
- Windows: malformed Pango markup returns error and falls back to plain text
  instead of silently truncating content

### Changed

- README: description and architecture reflect multi-platform backends (GDI on
  Windows, CoreText on iOS)
