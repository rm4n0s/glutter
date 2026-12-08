package gles

import (
	"image"
	"testing"

	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// testParagraph lays out a line of Roboto in the color argb.
func testParagraph(s string, argb uint32) *ui.Paragraph {
	b := ui.NewParagraphBuilder(proof.BundledTextEngine(), ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
	b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
	b.AddText(s)
	p := b.Build()
	p.Layout(ui.NewParagraphConstraints(180))
	return p
}

// TestGlyphsComeFromTheGlyphCache: the glyphs of a paragraph under a rectangle clip are drawn from the glyph cache with the plain
// spec, all in one draw call; under a clip that is not a rectangle they are path masks under the clip's mask (step 77.2).
func TestGlyphsComeFromTheGlyphCache(t *testing.T) {
	tests := []struct {
		name     string
		clip     func(c *ui.Canvas)
		wantCall int  // draw calls of the mask pipeline
		wantMask bool // the calls carry a clip mask
	}{
		{"no clip", func(*ui.Canvas) {}, 1, false},
		{"a rectangle clip", func(c *ui.Canvas) { c.ClipRect(ui.NewRectFromLTWH(5, 5, 150, 40)) }, 1, false},
		{"a rounded clip", func(c *ui.Canvas) {
			c.ClipRRect(ui.NewRRectFromRectAndRadius(ui.NewRectFromLTWH(5, 5, 150, 40), ui.NewRadiusCircular(8)))
		}, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, _, _ := newTestResources(t)
			b := frameWith(t, res, func(c *ui.Canvas) {
				tt.clip(c)
				c.DrawParagraph(testParagraph("Glyphs from a cache", 0xFF202020), ui.Offset{Dx: 10, Dy: 10})
			})
			calls, masked := 0, false
			for _, c := range b.frame.calls {
				if c.pipe != pipeMask {
					continue
				}
				calls++
				masked = masked || c.clip != nil
				if !tt.wantMask && c.spec != b.zeroSpec {
					t.Errorf("a glyph's spec is %p, want the plain spec %p", c.spec, b.zeroSpec)
				}
			}
			if calls != tt.wantCall || masked != tt.wantMask {
				t.Errorf("%d calls of the mask pipeline, clip mask %v; want %d, %v", calls, masked, tt.wantCall, tt.wantMask)
			}
			// "Glyphs from a cache" has 16 glyphs with ink; a glyph may take more than one tile.
			if n := b.frame.items(pipeMask); n < 16 {
				t.Errorf("%d tiles, want one at least for each of the 16 glyphs", n)
			}
			// The color of a glyph is the paragraph's, premultiplied.
			if in := b.frame.data[pipeMask][:16]; in[11] != 1 || in[8] < 0.12 || in[8] > 0.13 {
				t.Errorf("the color of a glyph's tile is %v, want 0x202020", in[8:12])
			}
		})
	}
}

// TestAnItemJoinsAnEarlierCallThatItDoesNotOverlap: an item joins the last draw call of its state up to maxLookBack calls back,
// when the calls it passes do not overlap it, and with KeepOrder only the call before it (step 77.2).
func TestAnItemJoinsAnEarlierCallThatItDoesNotOverlap(t *testing.T) {
	scissor := [4]int{0, 0, 200, 100}
	boxes := callKey{pipe: pipeShape, blend: blendFuncs[ui.BlendModeSrcOver], scissor: scissor}
	texts := callKey{pipe: pipeMask, blend: blendFuncs[ui.BlendModeSrcOver], scissor: scissor}
	// row adds the box and the text of row i of a list, the text starting at x and reaching down by reach pixels.
	row := func(f *frame, i, x, reach int) {
		f.add(boxes, make([]float32, itemFloats[pipeShape]), 1, image.Rect(0, 10*i, 8, 10*i+8))
		f.add(texts, make([]float32, itemFloats[pipeMask]), 1, image.Rect(x, 10*i, 60, 10*i+reach))
	}
	tests := []struct {
		name      string
		rows      int
		x, reach  int
		keepOrder bool
		between   func(f *frame, i int) // added after each row, when set
		want      int
	}{
		{name: "the rows of a list are two calls", rows: 8, x: 20, reach: 8, want: 2},
		{name: "with KeepOrder, two for each row", rows: 8, x: 20, reach: 8, keepOrder: true, want: 16},
		{name: "a text that reaches the next row's box keeps it in its place", rows: 4, x: 0, reach: 14, want: 8},
		{name: "a call that reads the pixels under it is passed by nothing", rows: 3, x: 20, reach: 8, between: func(f *frame, i int) {
			k := texts
			k.seq = i + 1
			f.add(k, make([]float32, itemFloats[pipeMask]), 1, image.Rect(100, 0, 110, 10))
		}, want: 9},
		{name: "an item passes at most maxLookBack calls", rows: 2, x: 20, reach: 8, between: func(f *frame, i int) {
			for j := range maxLookBack {
				k := boxes
				k.blend = blendFuncs[ui.BlendModeDstOver]
				k.scissor = [4]int{100 + j, 0, 1, 1}
				f.add(k, make([]float32, itemFloats[pipeShape]), 1, image.Rect(100+j, 0, 101+j, 1))
			}
		}, want: 2*2 + 2*maxLookBack},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &frame{keepOrder: tt.keepOrder}
			for i := range tt.rows {
				row(f, i, tt.x, tt.reach)
				if tt.between != nil {
					tt.between(f, i)
				}
			}
			if len(f.calls) != tt.want {
				t.Errorf("%d draw calls, want %d", len(f.calls), tt.want)
			}
			// The items of each call are side by side in the data of its pipeline, and every item is in a call.
			var held [numPipelines]int
			for _, c := range f.calls {
				held[c.pipe] += c.count
			}
			for p := range numPipelines {
				if held[p] != f.items(pipeline(p)) {
					t.Errorf("the calls of pipeline %d hold %d items of %d", p, held[p], f.items(pipeline(p)))
				}
			}
		})
	}
}

// TestInternKeepsTheLastSpec: intern gives the one spec of equal specs, through the last one it gave or the table.
func TestInternKeepsTheLastSpec(t *testing.T) {
	b := &frameBuilder{}
	a := b.intern(&paintSpec{Shader: 1})
	if got := b.intern(&paintSpec{Shader: 1}); got != a {
		t.Errorf("the same spec twice: %p, want %p", got, a)
	}
	c := b.intern(&paintSpec{Shader: 2})
	if c == a || b.lastSpec != c {
		t.Errorf("another spec: %p (last %p), want a new one", c, b.lastSpec)
	}
	if got := b.intern(&paintSpec{Shader: 1}); got != a || b.lastSpec != a {
		t.Errorf("the first spec again: %p (last %p), want %p from the table", got, b.lastSpec, a)
	}
}
