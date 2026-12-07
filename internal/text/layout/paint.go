package layout

import (
	"math"
	"sort"

	"github.com/rm4n0s/glutter/internal/gpu/opsig"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font"
	ot "github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype/tables"
	"github.com/rm4n0s/glutter/ui"
)

// glyphKey identifies the outline of a glyph at a size.
type glyphKey struct {
	face *font.Face
	gid  font.GID
	size float64
}

// colorKey identifies the picture of a color glyph: a COLR glyph with a foreground color, or
// a bitmap glyph with the pixels per em of the strike that its size picks.
type colorKey struct {
	face *font.Face
	gid  font.GID
	fg   ui.Color
	ppem uint16
}

// maxCachedGlyphs bounds each of the glyph caches; when one is full, the entry that was
// used least recently is dropped.
const maxCachedGlyphs = 1 << 14

// glyphPath returns the outline of a glyph as a path with its origin at the pen position and
// y growing down, scaled to the size; nil if the glyph has no outline. The same path is
// returned for the same glyph and size, so that the renderers recognize it.
func (e *Engine) glyphPath(face *font.Face, gid font.GID, size float64) *ui.Path {
	key := glyphKey{face, gid, size}
	if p, ok := e.paths.get(key); ok {
		return p
	}
	var path *ui.Path
	if out, ok := face.GlyphDataOutline(tables.GlyphID(gid)); ok && len(out.Segments) > 0 {
		path = outlinePath(out.Segments, size/float64(face.Upem()), -size/float64(face.Upem()))
	}
	e.paths.put(key, path)
	return path
}

// outlinePath converts a glyph outline in font units to a path, scaling x by sx and y by sy.
func outlinePath(segments []font.Segment, sx, sy float64) *ui.Path {
	path := ui.NewPath()
	open := false
	pt := func(i int, s font.Segment) (float64, float64) {
		return float64(s.Args[i].X) * sx, float64(s.Args[i].Y) * sy
	}
	for _, s := range segments {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if open {
				path.Close()
			}
			x, y := pt(0, s)
			path.MoveTo(x, y)
			open = true
		case ot.SegmentOpLineTo:
			x, y := pt(0, s)
			path.LineTo(x, y)
		case ot.SegmentOpQuadTo:
			x1, y1 := pt(0, s)
			x2, y2 := pt(1, s)
			path.QuadraticBezierTo(x1, y1, x2, y2)
		case ot.SegmentOpCubeTo:
			x1, y1 := pt(0, s)
			x2, y2 := pt(1, s)
			x3, y3 := pt(2, s)
			path.CubicTo(x1, y1, x2, y2, x3, y3)
		}
	}
	if open {
		path.Close()
	}
	return path
}

// inkKey identifies a glyph drawn with a color.
type inkKey struct {
	glyphKey
	color ui.Color
}

// inkOf returns the glyph as a paint of the color draws it, or nil for a glyph without an outline.
func (e *Engine) inkOf(face *font.Face, gid font.GID, size float64, color ui.Color) *ui.GlyphInk {
	key := inkKey{glyphKey{face, gid, size}, color}
	slot := &e.inkFront[inkSlotOf(gid, size, color)]
	if slot.full && slot.key == key {
		return slot.ink
	}
	if ink, ok := e.inks.get(key); ok {
		*slot = inkSlot{key: key, ink: ink, full: true}
		return ink
	}
	var ink *ui.GlyphInk
	if path := e.glyphPath(face, gid, size); path != nil {
		paint := ui.NewPaint()
		paint.SetColor(color)
		ink = &ui.GlyphInk{Op: ui.OpDrawPath{Path: path, Paint: *paint}, Color: color, Bounds: path.GetBounds()}
		ink.Signature, _ = opsig.Op(ink.Op)
	}
	e.inks.put(key, ink)
	*slot = inkSlot{key: key, ink: ink, full: true}
	return ink
}

// inkFrontSlots is the number of slots of Engine.inkFront.
const inkFrontSlots = 1024

// inkSlot is a slot of Engine.inkFront: an ink and its key, when full is set.
type inkSlot struct {
	key  inkKey
	ink  *ui.GlyphInk
	full bool
}

// inkSlotOf is the slot of Engine.inkFront for an ink: a hash of the glyph, the size and the color
// (two faces may share a slot; the key tells them apart).
func inkSlotOf(gid font.GID, size float64, c ui.Color) int {
	h := uint64(gid)*0x9E3779B97F4A7C15 ^ math.Float64bits(size)
	h ^= uint64(math.Float32bits(c.R))<<1 ^ uint64(math.Float32bits(c.G))<<17 ^ uint64(math.Float32bits(c.B))<<33 ^ uint64(math.Float32bits(c.A))
	h *= 0xD6E8FEB86659FD93
	return int(h>>32) & (inkFrontSlots - 1)
}

// foreground is the paint that draws the text of a style.
func foreground(st *ui.ResolvedTextStyle) *ui.Paint {
	if st.Foreground != nil {
		return ui.NewPaintFrom(st.Foreground)
	}
	p := ui.NewPaint()
	p.SetColor(st.Color)
	return p
}

// PaintParagraph implements ui.ParagraphPainter: for each line, the backgrounds, the shadows,
// the glyphs and the decorations of its runs.
//
// Flutter: engine/src/flutter/third_party/skia/modules/skparagraph/src/TextLine.cpp TextLine::paint
func (p *paragraph) PaintParagraph(emit func(ui.ParagraphDraw)) {
	p.ensureLaidOut()
	p.paintLines(0, len(p.lines), emit)
}

// minRowsLines is the number of lines under which PaintParagraphRows paints them all: finding
// the lines that show would cost more than painting them.
const minRowsLines = 32

// PaintParagraphRows is PaintParagraph for the lines that can reach the rows from top to
// bottom, in the coordinates of the paragraph (textdraw.RowPainter): a long text drawn through
// a small window costs the lines of the window, not the lines of the text. A line can reach
// past its box by the glyphs and shadows it draws (twice the largest font size, and the
// offset and blur of the shadows), so the lines within that distance are painted too.
func (p *paragraph) PaintParagraphRows(top, bottom float64, emit func(ui.ParagraphDraw)) {
	p.ensureLaidOut()
	if len(p.lines) < minRowsLines {
		p.paintLines(0, len(p.lines), emit)
		return
	}
	reach := p.paintReach()
	// The lines are stacked from the top of the paragraph down.
	first := sort.Search(len(p.lines), func(i int) bool { l := p.lines[i]; return l.top+l.height+reach >= top })
	last := sort.Search(len(p.lines), func(i int) bool { return p.lines[i].top-reach > bottom })
	p.paintLines(first, last, emit)
}

// PaintBounds implements textdraw.BoundsPainter: the box of the paragraph, grown by the distance
// the drawing of a line can reach past it.
func (p *paragraph) PaintBounds() ui.Rect {
	p.ensureLaidOut()
	if p.paintBoundsMade {
		return p.paintBounds
	}
	p.paintBounds, p.paintBoundsMade = p.measurePaintBounds(), true
	return p.paintBounds
}

func (p *paragraph) measurePaintBounds() ui.Rect {
	reach := p.paintReach()
	right, bottom := max(p.Width(), p.LongestLine()), p.Height()
	for _, l := range p.lines {
		right = max(right, l.left+l.widthWithSpaces)
		bottom = max(bottom, l.top+l.height)
	}
	return ui.Rect{Left: -reach, Top: -reach, Right: right + reach, Bottom: bottom + reach}
}

// PaintSignature implements opsig.Signed: the signature of everything PaintParagraph emits,
// which two paragraphs that draw the same share. The damage tracker asks for it each time a
// picture with the paragraph is recorded again, so it is made once for a layout (it costs
// the length of the text) and kept until the paragraph is laid out again.
func (p *paragraph) PaintSignature() (uint64, bool) {
	p.ensureLaidOut()
	if !p.paintSigMade {
		// The glyphs, which are most of what a paragraph draws, are signed from their shared inks
		// and places (Draws.AddInk), without making their draws; what the paragraph draws besides
		// is signed from its draws.
		var d opsig.Draws
		p.paintLinesTo(0, len(p.lines), d.Add, &d)
		p.paintSig, p.paintSigOK = d.Sum()
		p.paintSigMade = true
	}
	return p.paintSig, p.paintSigOK
}

// paintReach is how far the drawing of a line can reach past its box, above and below.
func (p *paragraph) paintReach() float64 {
	reach := 0.0
	for _, st := range p.styles {
		r := 2 * st.FontSize
		for _, sh := range st.Shadows {
			r = max(r, 2*st.FontSize+math.Abs(sh.Offset.Dy)+3*sh.BlurSigma())
		}
		reach = max(reach, r)
	}
	return reach
}

// paintLines paints the lines from first up to last (not included).
func (p *paragraph) paintLines(first, last int, emit func(ui.ParagraphDraw)) {
	p.paintLinesTo(first, last, emit, nil)
}

// paintLinesTo is paintLines that, when sig is not nil, adds the draws of the glyphs that have a
// shared ink to sig itself instead of emitting them.
func (p *paragraph) paintLinesTo(first, last int, emit func(ui.ParagraphDraw), sig *opsig.Draws) {
	var cache glyphOps
	for li := first; li < last; li++ {
		l := p.lines[li]
		p.paintBackgrounds(l, emit)
		p.paintShadows(l, emit)
		p.paintGlyphs(l, &cache, emit, sig)
		for _, d := range p.lineDecorations(li, l, nil) {
			paintDecoration(d, emit)
		}
	}
}

// paintBackgrounds draws the background paints of the runs of a line.
func (p *paragraph) paintBackgrounds(l *line, emit func(ui.ParagraphDraw)) {
	var geo []runeBox // made when a run has a background: most lines have none
	for ri := range l.runs {
		pr := &l.runs[ri]
		st := p.styles[pr.run.style]
		if st.Background == nil || pr.run.ph != nil {
			continue
		}
		if geo == nil {
			geo = p.geometry(l)
		}
		x0, x1 := math.Inf(1), math.Inf(-1)
		for r := pr.start; r < pr.end && !pr.ellipsis; r++ {
			if b := geo[r-l.start]; b.run == ri {
				x0, x1 = min(x0, b.x0), max(x1, b.x1)
			}
		}
		if pr.ellipsis {
			x0, x1 = l.left+pr.x, l.left+pr.x+pr.width
		}
		if x1 <= x0 {
			continue
		}
		rect := ui.Rect{Left: x0, Top: l.baseline - pr.run.ascent, Right: x1, Bottom: l.baseline + pr.run.descent}
		emit(ui.ParagraphDraw{Op: ui.OpDrawRect{Rect: rect, Paint: *ui.NewPaintFrom(st.Background)}})
	}
}

// paintShadows draws the text shadows of the runs of a line: the glyph outlines in the color
// of the shadow, blurred, displaced.
func (p *paragraph) paintShadows(l *line, emit func(ui.ParagraphDraw)) {
	for ri := range l.runs {
		pr := &l.runs[ri]
		st := p.styles[pr.run.style]
		if pr.run.ph != nil || pr.run.face == nil {
			continue
		}
		for _, sh := range st.Shadows {
			paint := ui.NewPaint()
			paint.SetColor(sh.Color)
			if sigma := sh.BlurSigma(); sigma > 0 {
				paint.SetMaskFilter(ui.NewMaskFilterBlur(ui.BlurStyleNormal, sigma))
			}
			for _, g := range pr.glyphs {
				path := p.eng.glyphPath(pr.run.face, g.id, pr.run.size)
				if path == nil || p.drawsNothing(pr, &g) {
					continue
				}
				emit(ui.ParagraphDraw{
					Op:     ui.OpDrawPath{Path: path, Paint: *paint},
					Offset: ui.Offset{Dx: l.left + pr.x + g.xPos() + sh.Offset.Dx, Dy: l.baseline + g.y + sh.Offset.Dy},
					Snap:   true,
				})
			}
		}
	}
}

// glyphOpKey identifies the drawing operation of a glyph: the glyph of a face at a size, in a
// style.
type glyphOpKey struct {
	style *ui.ResolvedTextStyle
	face  *font.Face
	gid   font.GID
	size  float64
}

// glyphOps holds the operations that draw the glyphs of the lines painted so far, so that a
// letter that occurs a hundred times in a screen of text is one operation, not a hundred.
type glyphOps map[glyphOpKey]ui.DisplayOp

// paintGlyphs draws the glyphs of a line: outlines filled with the text paint, and color
// glyphs as their own pictures. ops is the cache of the operations of the outlines.
func (p *paragraph) paintGlyphs(l *line, ops *glyphOps, emit func(ui.ParagraphDraw), sig *opsig.Draws) {
	for ri := range l.runs {
		pr := &l.runs[ri]
		st := p.styles[pr.run.style]
		face := pr.run.face
		if pr.run.ph != nil || face == nil {
			continue
		}
		var paint *ui.Paint
		for gi := range pr.glyphs {
			g := &pr.glyphs[gi]
			if g.ink != nil && g.ink != noInk {
				off := ui.Offset{Dx: l.left + pr.x + g.xPos(), Dy: l.baseline + g.y}
				if sig != nil {
					sig.AddInk(g.ink.Signature, off)
				} else {
					emit(ui.ParagraphDraw{Ink: g.ink, Op: g.ink.Op, Offset: off, Snap: true})
				}
				continue
			}
			if g.ink == noInk || p.drawsNothing(pr, g) {
				continue
			}
			origin := ui.Offset{Dx: l.left + pr.x + g.xPos(), Dy: l.baseline + g.y}
			if pic := p.eng.colorGlyph(face, g.id, st.Color, pr.run.size); pic != nil {
				s := pr.run.size / float64(face.Upem())
				m := ui.NewMatrix4Diagonal3Values(float32(s), float32(-s), 1)
				emit(ui.ParagraphDraw{Op: ui.OpDrawPicture{Picture: pic}, Offset: origin, Matrix: m, Snap: true})
				continue
			}
			if st.Foreground == nil {
				// The next time the glyph is drawn, nothing is looked up.
				if g.ink = p.eng.inkOf(face, g.id, pr.run.size, st.Color); g.ink == nil {
					g.ink = noInk
					continue
				}
				if sig != nil {
					sig.AddInk(g.ink.Signature, origin)
					continue
				}
				emit(ui.ParagraphDraw{Ink: g.ink, Op: g.ink.Op, Offset: origin, Snap: true})
				continue
			}
			path := p.eng.glyphPath(face, g.id, pr.run.size)
			if path == nil {
				continue
			}
			key := glyphOpKey{st, face, g.id, pr.run.size}
			op, ok := (*ops)[key]
			if !ok {
				if paint == nil {
					paint = foreground(st)
				}
				op = ui.OpDrawPath{Path: path, Paint: *paint}
				if *ops == nil {
					*ops = glyphOps{}
				}
				(*ops)[key] = op
			}
			emit(ui.ParagraphDraw{Op: op, Offset: origin, Snap: true})
		}
	}
}

// paintDecoration draws one decoration line.
func paintDecoration(d DecorationSegment, emit func(ui.ParagraphDraw)) {
	paint := ui.NewPaint()
	paint.SetColor(d.Color)
	th := max(d.Thickness, 0.5)
	rect := func(x0, x1, y float64) {
		emit(ui.ParagraphDraw{Op: ui.OpDrawRect{Rect: ui.Rect{Left: x0, Top: y - th/2, Right: x1, Bottom: y + th/2}, Paint: *paint}})
	}
	dashes := func(on, off float64) {
		for x := d.X0; x < d.X1; x += on + off {
			rect(x, min(x+on, d.X1), d.Y)
		}
	}
	switch d.Style {
	case ui.TextDecorationStyleDouble:
		rect(d.X0, d.X1, d.Y)
		rect(d.X0, d.X1, d.Y+DoubleDecorationSpacing)
	case ui.TextDecorationStyleDotted:
		dashes(th, th)
	case ui.TextDecorationStyleDashed:
		dashes(4*th, 2*th)
	case ui.TextDecorationStyleWavy:
		emit(ui.ParagraphDraw{Op: ui.OpDrawPath{Path: wavyPath(d.X0, d.X1, d.Y, th), Paint: *strokePaint(d.Color, th)}})
	default:
		rect(d.X0, d.X1, d.Y)
	}
}

// strokePaint is a paint that strokes with a color and a width.
func strokePaint(c ui.Color, width float64) *ui.Paint {
	p := ui.NewPaint()
	p.SetColor(c)
	p.SetStyle(ui.PaintingStyleStroke)
	p.SetStrokeWidth(width)
	return p
}

// wavyPath is the sine-like line of a wavy decoration, from x0 to x1 around y; its quarter
// wave is as long as the thickness.
//
// Flutter: engine/src/flutter/third_party/skia/modules/skparagraph/src/Decorations.cpp Decorations::paint
func wavyPath(x0, x1, y, thickness float64) *ui.Path {
	path := ui.NewPath()
	path.MoveTo(x0, y)
	quarter := thickness
	x, cy, wave := x0, y, 0
	for x+quarter*2 < x1 {
		dy := -quarter
		if wave%2 != 0 {
			dy = quarter
		}
		path.QuadraticBezierTo(x+quarter, cy+dy, x+quarter*2, cy)
		x += quarter * 2
		wave++
	}
	if remaining := x1 - x; remaining > 0 {
		sign := 1.0
		if wave%2 == 0 {
			sign = -1
		}
		path.QuadraticBezierTo(x+remaining/2, cy+remaining/2*sign, x+remaining, cy+(remaining-remaining*remaining/(quarter*2))*sign)
	}
	return path
}
