# Glutter's copy of go-text/typesetting

This directory is `github.com/go-text/typesetting` v0.3.4 (Unlicense OR BSD-3-Clause, see `LICENSE`), without its tests, test
data and `testutils`, as packages of Glutter's own module: `github.com/rm4n0s/glutter/internal/third_party/typesetting/...`. Until
1.21.1 it was a module of its own in `third_party/typesetting`, used through a `replace` directive of Glutter's `go.mod`, which Go
reads only when Glutter is the main module: a program that is not Glutter got the unchanged go-text and, from 1.20, did not build
(step 75.1). It is changed in these places (SPEC D39, steps 37.1, 72.6, 73.6, 75.1 and 83.2):

- `font/opentype/tables/xvar_src.go`: `Gvar.parseGlyphVariationDatas` keeps the bytes of the `gvar` table and no longer parses the
  variation data of every glyph; `Gvar.GlyphCount` and `Gvar.GlyphVariation(glyph)` parse one glyph's data when it is asked for.
  `GlyphVariationDatas` stays empty.
- `font/variations.go`: `gvar` keeps the table and unpacks the deltas of a glyph the first time that glyph is drawn with variations
  (`gvarGlyphs.glyphVariations`, under a mutex, kept for the next time). Opening a variable font such as macOS's `SFNS.ttf` held
  about 31 MB for this table alone; it holds almost nothing now. The outlines are the same: the outlines of every glyph of
  `Roboto-Variable.ttf` and `SFNS.ttf` at four settings of the axes hash to the same value with v0.3.4 and with this copy.
- `font/opentype/reader.go` (step 72.6): `BytesResource`, a `Resource` with a `Bytes` method; `Loader.RawTable` of such a
  resource returns a part of its bytes (with the capacity cut to the table) instead of reading a copy. The parsers only read the
  tables. A face of `Roboto-Variable.ttf`, which Glutter embeds, held a copy of 2 MB of its tables; it holds none now.
- `font/opentype/tables/glyphs_glyf_src.go` (step 73.6): `LazyGlyf`, the `glyf` table read one glyph at a time (the bytes of the
  table and the offsets of `loca`; `Glyph(i)` parses glyph i, `Bounds(i)` reads only its header). `font.Font.glyf` is a `LazyGlyf`
  (`font/font.go`, and its uses in `font/glyphs.go`, `font/metrics.go`, `font/renderer.go`, `font/variations.go`); the extents of
  a glyph of a font without variations read only its header. `ParseGlyf` parsed the points of every glyph when the font was
  opened: 0.8 MB of the 1.6 MB that a face of `Roboto-Variable.ttf` held. An invalid glyph is now an empty glyph, where the eager
  parsing dropped the whole table. The outlines, extents and vertical origins of every glyph of `Roboto-Variable.ttf` and
  `CupertinoIcons.ttf`, at three settings of the axes, hash to the same values as before.
- Two files (`harfbuzz/aat_layout_trak.go`, `internal/unicodedata/vertical_orientation.go`) were put through `gofmt` so that
  `gofmt -l .` of Glutter is clean.
- Step 75.1: every import of `github.com/go-text/typesetting` is `github.com/rm4n0s/glutter/internal/third_party/typesetting`;
  `go.mod`, `go.sum` and `CODEOWNERS` are gone; the three `//go:generate` lines of `font/cff/cff2.go`, `font/cff/cff_src.go` and
  `font/opentype/tables/tables.go` are comments, because their generator is in `typesetting-utils`, which Glutter does not have
  (their output, the `_gen.go` files, is kept). `golangci-lint`, `glutter-gen apicheck` and `glutter-gen errcheck` leave the
  directory out.
- Step 83.2: `fontscan/substitutions.go` normalizes the families of `familySubstitution` on the first use of the table
  (`substitutions()`, under a `sync.Once`, which `fontscan/match.go` calls), not in an `init` function. A program that never
  matches a family by the font scan (a web build, which has no system fonts) then neither keeps the table nor spends its start
  on it. The matches are the same.

- Step 37.4 adds an optional per-face outline and extent source for fonts with Apple’s `hvgl` table. The existing OpenType tables still supply character mapping, advances, variations and shaping. The Darwin backend obtains native glyph data from Core Text.

To go back to the module: rewrite the imports to `github.com/go-text/typesetting`, require it in `go.mod` and delete this
directory. Glutter's test `internal/text.TestOpeningAVariableFontKeepsLittle` fails with the unchanged module, and
`internal/text` does not build with it.
