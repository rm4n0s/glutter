package layout

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/opsig"
	"github.com/rm4n0s/glutter/ui"
)

// paintOf returns what a laid-out paragraph emits to be drawn.
func paintOf(p ui.ParagraphLayout) []ui.ParagraphDraw {
	var out []ui.ParagraphDraw
	p.(ui.ParagraphPainter).PaintParagraph(func(d ui.ParagraphDraw) { out = append(out, d) })
	return out
}

func paintColor(p ui.Paint) ui.Color      { return p.Color() }
func maskOf(p ui.Paint) *ui.MaskFilter    { return p.MaskFilter() }
func styleOf(p ui.Paint) ui.PaintingStyle { return p.Style() }
func widthOf(p ui.Paint) float64          { return p.StrokeWidth() }

func styled(e *Engine, text string, size float64, opts ui.TextStyleOpts, ps *ui.ParagraphStyle) *paragraph {
	opts.FontFamily = "Roboto"
	opts.FontSize = ui.Ptr(size)
	p := build(e, text, ui.NewTextStyle(opts), ps).(*paragraph)
	p.Layout(ui.NewParagraphConstraints(400))
	return p
}

func TestPaintEmitsOneSnappedPathPerGlyphWithAnOutline(t *testing.T) {
	e := bundledEngine(t)
	// The space has no outline: three glyphs, two paths.
	got := paintOf(styled(e, "H I", 20, ui.TextStyleOpts{}, nil))
	if len(got) != 2 {
		t.Fatalf("%d pieces, want 2", len(got))
	}
	for i, d := range got {
		op, ok := d.Op.(ui.OpDrawPath)
		if !ok || !d.Snap || d.Matrix != nil {
			t.Errorf("piece %d: %T snap=%v matrix=%v", i, d.Op, d.Snap, d.Matrix)
		}
		if paintColor(op.Paint) != ui.NewColor(0xFF000000) {
			t.Errorf("piece %d: color %v", i, paintColor(op.Paint))
		}
	}
	if got[1].Offset.Dx <= got[0].Offset.Dx || got[0].Offset.Dy != got[1].Offset.Dy {
		t.Errorf("the glyphs go right along one baseline: %v then %v", got[0].Offset, got[1].Offset)
	}
	// The same glyph at the same size is the same path, so the renderers can cache it.
	again := paintOf(styled(e, "H", 20, ui.TextStyleOpts{}, nil))
	if again[0].Op.(ui.OpDrawPath).Path != got[0].Op.(ui.OpDrawPath).Path {
		t.Error("a glyph's path is made once")
	}
	other := paintOf(styled(e, "H", 21, ui.TextStyleOpts{}, nil))
	if other[0].Op.(ui.OpDrawPath).Path == got[0].Op.(ui.OpDrawPath).Path {
		t.Error("another size has another path")
	}
}

func TestPaintTheForegroundPaintReplacesTheColor(t *testing.T) {
	e := bundledEngine(t)
	fg := ui.NewPaint()
	fg.SetColor(ui.NewColor(0xFF112233))
	got := paintOf(styled(e, "H", 20, ui.TextStyleOpts{Foreground: fg}, nil))
	if c := paintColor(got[0].Op.(ui.OpDrawPath).Paint); c != ui.NewColor(0xFF112233) {
		t.Errorf("color %v", c)
	}
	red := ui.NewColor(0xFFFF0000)
	got = paintOf(styled(e, "H", 20, ui.TextStyleOpts{Color: &red}, nil))
	if c := paintColor(got[0].Op.(ui.OpDrawPath).Paint); c != red {
		t.Errorf("color %v", c)
	}
}

func TestPaintOrderIsBackgroundShadowGlyphsDecoration(t *testing.T) {
	e := bundledEngine(t)
	bg := ui.NewPaint()
	bg.SetColor(ui.NewColor(0xFFFFFF00))
	blue := ui.NewColor(0xFF0000FF)
	p := styled(e, "HH", 20, ui.TextStyleOpts{
		Background: bg,
		Decoration: ui.Ptr(ui.TextDecorationUnderline),
		Shadows:    []ui.Shadow{ui.NewShadow(ui.ShadowOpts{Color: &blue, Offset: ui.Offset{Dx: 2, Dy: 3}, BlurRadius: 4})},
	}, nil)
	got := paintOf(p)
	// background, 2 shadows, 2 glyphs, underline
	if len(got) != 6 {
		t.Fatalf("%d pieces: %v", len(got), got)
	}
	rect, ok := got[0].Op.(ui.OpDrawRect)
	if !ok || paintColor(rect.Paint) != ui.NewColor(0xFFFFFF00) || got[0].Snap {
		t.Errorf("background: %+v", got[0])
	}
	l := p.lines[0]
	if rect.Rect.Top != l.baseline-l.runs[0].run.ascent || rect.Rect.Bottom != l.baseline+l.runs[0].run.descent || rect.Rect.Width() <= 0 {
		t.Errorf("the background covers the run: %v", rect.Rect)
	}
	shadow, glyph := got[1], got[3]
	sp := shadow.Op.(ui.OpDrawPath)
	if paintColor(sp.Paint) != blue || maskOf(sp.Paint) == nil {
		t.Errorf("shadow paint: %+v", sp.Paint)
	}
	if !shadow.Snap || shadow.Offset.Dx != glyph.Offset.Dx+2 || shadow.Offset.Dy != glyph.Offset.Dy+3 {
		t.Errorf("the shadow is the glyph moved by the offset: %v vs %v", shadow.Offset, glyph.Offset)
	}
	if sp.Path != glyph.Op.(ui.OpDrawPath).Path {
		t.Error("the shadow draws the glyph's outline")
	}
	if line, ok := got[5].Op.(ui.OpDrawRect); !ok || got[5].Snap || line.Rect.Width() <= 0 {
		t.Errorf("underline: %+v", got[5])
	}
	// A shadow without blur has no mask filter.
	flat := paintOf(styled(e, "H", 20, ui.TextStyleOpts{Shadows: []ui.Shadow{ui.NewShadow()}}, nil))
	if maskOf(flat[0].Op.(ui.OpDrawPath).Paint) != nil {
		t.Error("a shadow with no blur is not blurred")
	}
}

func TestPaintDecorationStyles(t *testing.T) {
	e := bundledEngine(t)
	tests := []struct {
		name  string
		style ui.TextDecorationStyle
		check func(t *testing.T, got []ui.ParagraphDraw)
	}{
		{"solid", ui.TextDecorationStyleSolid, func(t *testing.T, got []ui.ParagraphDraw) {
			if len(got) != 1 {
				t.Errorf("%d lines", len(got))
			}
		}},
		{"unspecified is solid", ui.TextDecorationStyleUnspecified, func(t *testing.T, got []ui.ParagraphDraw) {
			if len(got) != 1 {
				t.Errorf("%d lines", len(got))
			}
		}},
		{"double", ui.TextDecorationStyleDouble, func(t *testing.T, got []ui.ParagraphDraw) {
			if len(got) != 2 {
				t.Fatalf("%d lines", len(got))
			}
			a, b := got[0].Op.(ui.OpDrawRect).Rect, got[1].Op.(ui.OpDrawRect).Rect
			if b.Top-a.Top != DoubleDecorationSpacing || a.Left != b.Left || a.Right != b.Right {
				t.Errorf("%v and %v", a, b)
			}
		}},
		{"dotted", ui.TextDecorationStyleDotted, func(t *testing.T, got []ui.ParagraphDraw) {
			if len(got) < 10 {
				t.Fatalf("%d dots", len(got))
			}
			a, b := got[0].Op.(ui.OpDrawRect).Rect, got[1].Op.(ui.OpDrawRect).Rect
			if a.Width() != a.Height() || b.Left-a.Left != 2*a.Width() {
				t.Errorf("dots %v %v", a, b)
			}
		}},
		{"dashed", ui.TextDecorationStyleDashed, func(t *testing.T, got []ui.ParagraphDraw) {
			if len(got) < 3 {
				t.Fatalf("%d dashes", len(got))
			}
			a, b := got[0].Op.(ui.OpDrawRect).Rect, got[1].Op.(ui.OpDrawRect).Rect
			if a.Width() != 4*a.Height() || b.Left-a.Left != 6*a.Height() {
				t.Errorf("dashes %v %v", a, b)
			}
			last := got[len(got)-1].Op.(ui.OpDrawRect).Rect
			if last.Width() > a.Width() {
				t.Errorf("the last dash is cut at the end: %v", last)
			}
		}},
		{"wavy", ui.TextDecorationStyleWavy, func(t *testing.T, got []ui.ParagraphDraw) {
			if len(got) != 1 {
				t.Fatalf("%d pieces", len(got))
			}
			op, ok := got[0].Op.(ui.OpDrawPath)
			if !ok || styleOf(op.Paint) != ui.PaintingStyleStroke || widthOf(op.Paint) <= 0 {
				t.Errorf("wavy: %+v", got[0].Op)
			}
		}},
	}
	for _, tt := range tests {
		p := styled(e, "Wave", 40, ui.TextStyleOpts{Decoration: ui.Ptr(ui.TextDecorationUnderline), DecorationStyle: tt.style}, nil)
		// The four glyphs come first, then the decoration.
		decor := paintOf(p)[4:]
		t.Run(tt.name, func(t *testing.T) { tt.check(t, decor) })
	}
}

func TestPaintLineThroughAndOverline(t *testing.T) {
	e := bundledEngine(t)
	red := ui.NewColor(0xFFFF0000)
	p := styled(e, "H", 40, ui.TextStyleOpts{
		Decoration:      ui.Ptr(ui.CombineTextDecorations(ui.TextDecorationOverline, ui.TextDecorationLineThrough, ui.TextDecorationUnderline)),
		DecorationColor: &red,
	}, nil)
	got := paintOf(p)[1:]
	if len(got) != 3 {
		t.Fatalf("%d lines", len(got))
	}
	ys := map[float64]bool{}
	for _, d := range got {
		r := d.Op.(ui.OpDrawRect)
		if paintColor(r.Paint) != red {
			t.Errorf("color %v", paintColor(r.Paint))
		}
		ys[r.Rect.Top] = true
	}
	if len(ys) != 3 {
		t.Errorf("the three lines are at three heights: %v", ys)
	}
}

func TestPaintSkipsPlaceholders(t *testing.T) {
	e := bundledEngine(t)
	bg := ui.NewPaint()
	bg.SetColor(ui.NewColor(0xFFFF0000))
	b := ui.NewParagraphBuilder(e, nil)
	b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: "Roboto", FontSize: ui.Ptr(20.0), Background: bg}))
	b.AddPlaceholder(30, 30, ui.PlaceholderAlignmentBaseline, ui.AddPlaceholderOpts{Baseline: ui.TextBaselineAlphabetic})
	p := b.Build().Layouter()
	p.Layout(ui.NewParagraphConstraints(400))
	if got := paintOf(p); len(got) != 0 {
		t.Errorf("a placeholder is left to the widget that fills it: %v", got)
	}
}

func TestPaintEllipsisBackground(t *testing.T) {
	e := bundledEngine(t)
	bg := ui.NewPaint()
	bg.SetColor(ui.NewColor(0xFFFFFF00))
	p := build(e, "A long text that does not fit on the line", ui.NewTextStyle(ui.TextStyleOpts{FontFamily: "Roboto", FontSize: ui.Ptr(20.0), Background: bg}),
		ui.NewParagraphStyle(ui.ParagraphStyleOpts{MaxLines: ui.Ptr(1), Ellipsis: "…"})).(*paragraph)
	p.Layout(ui.NewParagraphConstraints(120))
	var right float64
	for _, d := range paintOf(p) {
		if r, ok := d.Op.(ui.OpDrawRect); ok && r.Rect.Right > right {
			right = r.Rect.Right
		}
	}
	if right < 100 || right > 120.01 {
		t.Errorf("the background reaches the ellipsis at the end of the line: %v", right)
	}
}

func TestPaintGlyphCachesAreBounded(t *testing.T) {
	e := bundledEngine(t)
	p := styled(e, "H", 20, ui.TextStyleOpts{}, nil)
	face, gid := p.runs[0].face, p.runs[0].glyphs[0].id
	for i := 0; i < maxCachedGlyphs+10; i++ {
		e.glyphPath(face, gid, 10+float64(i)/100)
	}
	// The cache is full, not emptied: it keeps the most recent glyphs and drops the oldest.
	if n := e.paths.len(); n != maxCachedGlyphs {
		t.Errorf("%d cached paths, want %d", n, maxCachedGlyphs)
	}
	if _, ok := e.paths.get(glyphKey{face, gid, 10}); ok {
		t.Error("the oldest outline is still cached")
	}
	if _, ok := e.paths.get(glyphKey{face, gid, 10 + float64(maxCachedGlyphs+9)/100}); !ok {
		t.Error("the newest outline is not cached")
	}
}

func TestGlyphPathKeepsTheOutlinesInUse(t *testing.T) {
	e := bundledEngine(t)
	e.paths = newLRU[glyphKey, *ui.Path](3)
	p := styled(e, "H", 20, ui.TextStyleOpts{}, nil)
	face, gid := p.runs[0].face, p.runs[0].glyphs[0].id
	first := e.glyphPath(face, gid, 10)
	e.glyphPath(face, gid, 11)
	e.glyphPath(face, gid, 12)
	if e.glyphPath(face, gid, 10) != first { // a hit: 10 is the most recent again
		t.Fatal("the same glyph and size gave another path")
	}
	e.glyphPath(face, gid, 13) // full: 11, the least recently used, goes
	for size, want := range map[float64]bool{10: true, 11: false, 12: true, 13: true} {
		if _, ok := e.paths.get(glyphKey{face, gid, size}); ok != want {
			t.Errorf("size %v cached = %v, want %v", size, ok, want)
		}
	}
	if again := e.glyphPath(face, gid, 11); again == nil || len(again.Segments()) == 0 {
		t.Error("an outline that was dropped is made again")
	}
}

func TestPaintColorEmojiIsAPicture(t *testing.T) {
	e := systemEngine(t, "😀")
	p := styled(e, "😀", 32, ui.TextStyleOpts{}, nil)
	var pics int
	for _, d := range paintOf(p) {
		if pic, ok := d.Op.(ui.OpDrawPicture); ok {
			pics++
			if pic.Picture == nil || d.Matrix == nil || !d.Snap {
				t.Errorf("color glyph: %+v", d)
			}
			// The glyph is flipped and scaled from font units to the size.
			if m := d.Matrix.Storage(); m[5] >= 0 || m[0] <= 0 {
				t.Errorf("matrix %v", m)
			}
		}
	}
	if pics == 0 {
		t.Skip("the emoji font of the machine has no COLR glyphs")
	}
	again := paintOf(p)
	first := paintOf(p)
	if again[0].Op.(ui.OpDrawPicture).Picture != first[0].Op.(ui.OpDrawPicture).Picture {
		t.Error("a color glyph's picture is made once")
	}
}

// rowsOf returns what a laid-out paragraph emits to be drawn within the rows from top to bottom.
func rowsOf(p *paragraph, top, bottom float64) []ui.ParagraphDraw {
	var out []ui.ParagraphDraw
	p.PaintParagraphRows(top, bottom, func(d ui.ParagraphDraw) { out = append(out, d) })
	return out
}

func manyLines(n int) string {
	text := ""
	for i := 0; i < n; i++ {
		text += "Line of text\n"
	}
	return text
}

func TestPaintParagraphRowsEmitsTheLinesThatReachTheRows(t *testing.T) {
	e := bundledEngine(t)
	opts := ui.TextStyleOpts{Decoration: ui.Ptr(ui.TextDecorationUnderline), Shadows: []ui.Shadow{{Color: ui.NewColor(0x80000000), Offset: ui.Offset{Dx: 1, Dy: 2}}}}
	p := styled(e, manyLines(400), 16, opts, nil)
	all := paintOf(p)
	// Every piece is in the rows it is asked for when it lies in them: the pieces of the lines
	// in the window all come, and those far from the window do not.
	lineHeight := p.lines[1].top - p.lines[0].top
	tests := []struct {
		name        string
		top, bottom float64
	}{
		{"the first lines", 0, 3 * lineHeight},
		{"the middle", 200 * lineHeight, 215 * lineHeight},
		{"the last lines", 395 * lineHeight, 500 * lineHeight},
		{"a single row", 100 * lineHeight, 100 * lineHeight},
		{"rows above the text", -1000, -500},
		{"rows below the text", 1e6, 2e6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rowsOf(p, tt.top, tt.bottom)
			if len(got) > len(all)/4 {
				t.Errorf("%d pieces of %d: the lines far from the rows were painted", len(got), len(all))
			}
			// Each piece that the full painting makes within the rows is in the result, in order.
			var want []ui.ParagraphDraw
			for _, d := range all {
				if y := pieceY(d); y >= tt.top && y <= tt.bottom {
					want = append(want, d)
				}
			}
			next := 0
			for _, d := range got {
				if next < len(want) && sameDraw(d, want[next]) {
					next++
				}
			}
			if next != len(want) {
				t.Errorf("%d of the %d pieces inside the rows are missing or out of order", len(want)-next, len(want))
			}
		})
	}
	// The whole range is the whole painting.
	if got := rowsOf(p, -1e9, 1e9); len(got) != len(all) {
		t.Errorf("the whole range made %d pieces, want %d", len(got), len(all))
	}
}

// pieceY is where a piece lies vertically: the baseline of a glyph, the top of a rectangle.
func pieceY(d ui.ParagraphDraw) float64 {
	if r, ok := d.Op.(ui.OpDrawRect); ok {
		return d.Offset.Dy + r.Rect.Top
	}
	return d.Offset.Dy
}

func sameDraw(a, b ui.ParagraphDraw) bool {
	return a.Offset == b.Offset && a.Snap == b.Snap && (a.Matrix == nil) == (b.Matrix == nil)
}

func TestPaintParagraphRowsOfAShortParagraphPaintsItAll(t *testing.T) {
	e := bundledEngine(t)
	p := styled(e, manyLines(minRowsLines-2), 16, ui.TextStyleOpts{}, nil)
	if got, all := rowsOf(p, 0, 1), paintOf(p); len(got) != len(all) {
		t.Errorf("%d pieces of %d for a paragraph of %d lines", len(got), len(all), len(p.lines))
	}
}

func TestPaintBoundsHoldsEverythingTheParagraphDraws(t *testing.T) {
	e := bundledEngine(t)
	tests := []struct {
		name string
		text string
		opts ui.TextStyleOpts
		size float64
	}{
		{"plain text", manyLines(50), ui.TextStyleOpts{}, 16},
		{"a shadow that reaches far", manyLines(40), ui.TextStyleOpts{Shadows: []ui.Shadow{{Color: ui.NewColor(0xFF000000), Offset: ui.Offset{Dx: 30, Dy: 40}, BlurRadius: 6}}}, 14},
		{"big text", manyLines(10), ui.TextStyleOpts{}, 80},
		{"a decoration", manyLines(40), ui.TextStyleOpts{Decoration: ui.Ptr(ui.TextDecorationUnderline | ui.TextDecorationOverline)}, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := styled(e, tt.text, tt.size, tt.opts, nil)
			box := p.PaintBounds()
			for i, d := range paintOf(p) {
				var local ui.Rect
				switch op := d.Op.(type) {
				case ui.OpDrawPath:
					local = op.Path.GetBounds()
				case ui.OpDrawRect:
					local = op.Rect
				default:
					continue
				}
				r := local.Shift(d.Offset)
				if r.Left < box.Left || r.Top < box.Top || r.Right > box.Right || r.Bottom > box.Bottom {
					t.Fatalf("piece %d reaches %v, outside the box %v", i, r, box)
				}
			}
		})
	}
}

// TestPaintSignatureIsOfWhatTheParagraphDraws checks the signature that the damage tracker
// compares paragraphs by (opsig.Signed): two paragraphs that draw the same have one
// signature, whatever objects they are, a paragraph that draws something else has another,
// and a paragraph that is laid out again has the signature of its new lines.
func TestPaintSignatureIsOfWhatTheParagraphDraws(t *testing.T) {
	e := bundledEngine(t)
	const text = "the quick brown fox jumps over the lazy dog"
	sig := func(p *paragraph) uint64 {
		t.Helper()
		s, ok := p.PaintSignature()
		if !ok {
			t.Fatal("the paragraph has no signature")
		}
		return s
	}
	base := sig(laidOut(t, e, text, 14, 400, nil))
	red := ui.NewTextStyle(ui.TextStyleOpts{FontFamily: "Roboto", FontSize: ui.Ptr(14.0), Color: ui.Ptr(ui.NewColor(0xFFFF0000))})
	colored := build(e, text, red, nil).(*paragraph)
	colored.Layout(ui.NewParagraphConstraints(400))
	tests := []struct {
		name string
		para *paragraph
		same bool
	}{
		{"the same text made again", laidOut(t, e, text, 14, 400, nil), true},
		{"the same lines at another width", laidOut(t, e, text, 14, 500, nil), true},
		{"a letter more", laidOut(t, e, text+"s", 14, 400, nil), false},
		{"another size", laidOut(t, e, text, 15, 400, nil), false},
		{"another color", colored, false},
		{"wrapped into two lines", laidOut(t, e, text, 14, 150, nil), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sig(tt.para)
			if (got == base) != tt.same {
				t.Errorf("signature = %x, the base is %x; want same = %v", got, base, tt.same)
			}
			// It is the signature of the draws.
			var d opsig.Draws
			tt.para.PaintParagraph(d.Add)
			if want, _ := d.Sum(); got != want {
				t.Errorf("signature = %x, the draws give %x", got, want)
			}
		})
	}

	// Laid out again: the signature follows the lines, each time.
	p := laidOut(t, e, text, 14, 400, nil)
	for _, step := range []struct {
		width float64
		same  bool
	}{{400, true}, {150, false}, {400, true}, {120, false}, {500, true}} {
		p.Layout(ui.NewParagraphConstraints(step.width))
		if got := sig(p); (got == base) != step.same {
			t.Errorf("laid out again at %v: signature = %x, the base is %x; want same = %v", step.width, got, base, step.same)
		}
		if again := sig(p); again != sig(p) {
			t.Errorf("laid out at %v: two signatures of one layout differ", step.width)
		}
	}
}

// TestTheKeptSignatureIsTheWalkedOne: the signature that a paragraph keeps, which signs its glyphs
// from their shared inks and places (step 72.4), is the signature of the draws it emits, for text
// of every kind of draw, whether the paragraph was painted before it was signed or after.
func TestTheKeptSignatureIsTheWalkedOne(t *testing.T) {
	e := bundledEngine(t)
	fg := ui.NewPaint()
	fg.SetColor(ui.NewColor(0xFF00AA00))
	bg := ui.NewPaint()
	bg.SetColor(ui.NewColor(0xFFFFEE00))
	one := ui.NewParagraphStyle(ui.ParagraphStyleOpts{MaxLines: ui.Ptr(1), Ellipsis: "…"})
	tests := []struct {
		name string
		text string
		opts ui.TextStyleOpts
		ps   *ui.ParagraphStyle
	}{
		{"plain text", "the quick brown fox", ui.TextStyleOpts{}, nil},
		{"lines", manyLines(5), ui.TextStyleOpts{}, nil},
		{"a foreground paint", "the quick brown fox", ui.TextStyleOpts{Foreground: fg}, nil},
		{"a background", "the quick brown fox", ui.TextStyleOpts{Background: bg}, nil},
		{"a shadow", "the quick brown fox", ui.TextStyleOpts{Shadows: []ui.Shadow{{Color: ui.NewColor(0x80000000), Offset: ui.Offset{Dx: 1, Dy: 2}, BlurRadius: 3}}}, nil},
		{"decorations", "the quick brown fox", ui.TextStyleOpts{Decoration: ui.Ptr(ui.TextDecorationUnderline | ui.TextDecorationLineThrough)}, nil},
		{"a wavy decoration", "the quick brown fox", ui.TextStyleOpts{Decoration: ui.Ptr(ui.TextDecorationUnderline), DecorationStyle: ui.TextDecorationStyleWavy}, nil},
		{"an ellipsis", strings.Repeat("the quick brown fox ", 10), ui.TextStyleOpts{}, one},
		{"right to left", "שלום עולם and more", ui.TextStyleOpts{}, nil},
		{"no text", "", ui.TextStyleOpts{}, nil},
	}
	walked := func(p *paragraph) uint64 {
		var d opsig.Draws
		p.PaintParagraph(d.Add)
		s, _ := d.Sum()
		return s
	}
	for _, tt := range tests {
		for _, paintedFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, painted first %v", tt.name, paintedFirst), func(t *testing.T) {
				p := styled(e, tt.text, 14, tt.opts, tt.ps)
				var want uint64
				if paintedFirst {
					want = walked(p)
				}
				got, ok := p.PaintSignature()
				if !ok {
					t.Fatal("the paragraph has no signature")
				}
				if !paintedFirst {
					want = walked(p)
				}
				if got != want {
					t.Errorf("the kept signature is %x, the draws give %x", got, want)
				}
			})
		}
	}
}
