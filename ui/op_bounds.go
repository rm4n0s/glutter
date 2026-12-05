package ui

import "math"

// OpBounds returns the rectangle, in the coordinates an operation is drawn in, that holds every
// pixel a drawing operation can change, strokes, shadows and anti-aliasing included, and false
// when the operation fills its clip or its reach is not known: a color or a paint that fills the
// canvas, an atlas, a paint with an image or mask filter, a paragraph whose layout cannot tell. An
// operation that draws nothing (a save, a clip, a transform, a nil picture) gives an empty
// rectangle and true. A rectangle with no area counts: a hairline along an axis has one, and
// draws a pixel's width around it.
//
// Flutter: no counterpart (SkRecordFillBounds in Skia's src/core/SkRecordDraw.cpp)
func OpBounds(op DisplayOp) (Rect, bool) {
	switch v := op.(type) {
	case OpSave, OpSaveLayer, OpRestore, OpTransform, OpClipRect, OpClipRRect, OpClipRSuperellipse, OpClipPath:
		return Rect{}, true
	case OpDrawColor, OpDrawPaint, OpDrawAtlas:
		return Rect{}, false
	case OpDrawPicture:
		if v.Picture == nil {
			return Rect{}, true
		}
		if l := v.Picture.list; l.reachKnown {
			return l.reach, true
		}
		// A picture that no canvas recorded draws inside its cull rectangle.
		return v.Picture.CullRect(), true
	case OpDrawParagraph:
		if v.Paragraph == nil {
			return Rect{}, true
		}
		if v.Paragraph.bounds == nil {
			return Rect{}, false
		}
		return v.Paragraph.bounds.PaintBounds().Shift(v.Offset), true
	case OpDrawImage:
		if spreads(&v.Paint) {
			return Rect{}, false
		}
		if v.Image == nil {
			return Rect{}, true
		}
		if v.Image.data == nil {
			return Rect{}, false
		}
		return NewRectFromLTWH(v.Offset.Dx, v.Offset.Dy, float64(v.Image.Width()), float64(v.Image.Height())), true
	case OpDrawImageRect:
		return v.Dst, !spreads(&v.Paint)
	case OpDrawImageNine:
		return v.Dst, !spreads(&v.Paint)
	case OpDrawVertices:
		if spreads(&v.Paint) {
			return Rect{}, false
		}
		if v.Vertices == nil || len(v.Vertices.Positions()) == 0 {
			return Rect{}, true
		}
		return pointsBounds(v.Vertices.Positions()), true
	case OpDrawShadow:
		if b, ok := shadowBounds(v); ok {
			return b.Inflate(2), true
		}
		return Rect{}, false
	}
	return shapeBounds(op)
}

// spreads says that the filters of a paint spread what it draws past its geometry.
func spreads(p *Paint) bool { return p.MaskFilter() != nil || p.ImageFilter() != nil }

// shapeBounds is OpBounds for the shapes: their geometry, grown by half the width of a stroke (or
// a miter's length), and false for a paint with filters and for what is not a shape. It keeps
// to gpu.ShapeBounds, which a test of package gpu checks.
func shapeBounds(op DisplayOp) (Rect, bool) {
	var r Rect
	var p *Paint
	stroked := false
	switch v := op.(type) {
	case OpDrawRect:
		r, p = v.Rect, &v.Paint
	case OpDrawRRect:
		r, p = v.RRect.OuterRect(), &v.Paint
	case OpDrawOval:
		r, p = v.Rect, &v.Paint
	case OpDrawCircle:
		r, p = NewRectFromCircle(v.Center, v.Radius), &v.Paint
	case OpDrawDRRect:
		r, p = v.Outer.OuterRect(), &v.Paint
	case OpDrawRSuperellipse:
		r, p = v.RSuperellipse.OuterRect(), &v.Paint
	case OpDrawArc:
		r, p = v.Rect, &v.Paint
	case OpDrawPath:
		r, p = v.Path.GetBounds(), &v.Paint
	case OpDrawLine:
		r = Rect{Left: min(v.P1.Dx, v.P2.Dx), Top: min(v.P1.Dy, v.P2.Dy), Right: max(v.P1.Dx, v.P2.Dx), Bottom: max(v.P1.Dy, v.P2.Dy)}
		p, stroked = &v.Paint, true
	case OpDrawPoints:
		if len(v.Points) == 0 {
			return Rect{}, true
		}
		r, p, stroked = pointsBounds(v.Points), &v.Paint, true
	default:
		return Rect{}, false
	}
	if spreads(p) {
		return Rect{}, false
	}
	if stroked || p.Style() == PaintingStyleStroke {
		grow := max(p.StrokeWidth(), 0) / 2 * max(math.Sqrt2, p.StrokeMiterLimit())
		r = Rect{Left: r.Left - grow, Top: r.Top - grow, Right: r.Right + grow, Bottom: r.Bottom + grow}
	}
	return r, r.IsFinite()
}

func pointsBounds(points []Offset) Rect {
	r := Rect{Left: math.Inf(1), Top: math.Inf(1), Right: math.Inf(-1), Bottom: math.Inf(-1)}
	for _, pt := range points {
		r = Rect{Left: min(r.Left, pt.Dx), Top: min(r.Top, pt.Dy), Right: max(r.Right, pt.Dx), Bottom: max(r.Bottom, pt.Dy)}
	}
	return r
}

// The constants of Skia's shadows, as package gpu has them: the light is 600 pixels above the
// surface with a radius of 800, the ambient blur grows by half a pixel for every pixel of
// elevation up to 300.
const (
	shadowLightHeight = 600.0
	shadowLightRadius = 800.0
)

func shadowBlurSigma(radius float64) float64 {
	if radius > 0 {
		return 0.57735*radius + 0.5
	}
	return 0
}

// shadowBounds is gpu.ShadowBounds, which a test of package gpu compares it with: the rectangle,
// in the path's coordinates, that Canvas.drawShadow can change.
func shadowBounds(op OpDrawShadow) (Rect, bool) {
	b := op.Path.GetBounds()
	if !b.IsFinite() || !(op.Elevation > 0) || op.Elevation >= shadowLightHeight {
		return b, b.IsFinite()
	}
	z := op.Elevation
	ambient := shadowBlurSigma(min(z*0.5, 300))
	spot := shadowBlurSigma(shadowLightRadius * z / (shadowLightHeight - z))
	scale := shadowLightHeight / (shadowLightHeight - z)
	dy := z * (shadowLightHeight + b.Height()/2) / (shadowLightHeight - z)
	cx, cy := (b.Left+b.Right)/2, (b.Top+b.Bottom)/2
	spotRect := Rect{
		Left: cx + (b.Left-cx)*scale, Right: cx + (b.Right-cx)*scale,
		Top: cy + (b.Top-cy)*scale + dy, Bottom: cy + (b.Bottom-cy)*scale + dy,
	}
	out := b.Inflate(3 * ambient).ExpandToInclude(spotRect.Inflate(3 * spot))
	return out, out.IsFinite()
}
