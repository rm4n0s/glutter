package gles

import (
	"image"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// glyphClip is the clip of the last glyph that drawGlyph drew, and what it gives a draw: its pixels in the target, the scissor
// of those and its rectangle for the shader. The glyphs of a paragraph share one clip.
type glyphClip struct {
	ok            bool
	bounds        ui.Rect
	target, outer image.Rectangle
	scissor       [4]int
	clip          [4]float32
}

// drawGlyph is draw for a glyph that the text engine shares (gpu.Command.Ink), under a transform without a perspective: its
// coverage comes from MaskCache.Glyph, which finds a glyph drawn before by its identity, with no hash of its outline, and its
// paint, which has only a color, takes the plain spec, so that nothing is interned for it. The pixels of a rectangle clip are
// worked out once for the glyphs that share it. A glyph under a clip that is not a rectangle is drawn by draw, as a path.
// This is the explicit renderer's drawGlyph (step 73.4), for gles and webgl (step 77.2).
func (b *frameBuilder) drawGlyph(c *gpu.Command) (bool, error) {
	if c.Clip.IsEmpty() {
		return true, nil
	}
	if !c.Clip.IsRect() || b.res == nil {
		return b.draw(*c)
	}
	target := b.target()
	if gc := &b.glyphClip; !gc.ok || gc.bounds != c.Clip.Bounds || gc.target != target {
		cb := c.Clip.Bounds
		outer := pixelRect(cb).Intersect(target)
		*gc = glyphClip{
			ok: true, bounds: cb, target: target, outer: outer,
			scissor: [4]int{outer.Min.X, outer.Min.Y, outer.Dx(), outer.Dy()},
			clip:    [4]float32{float32(cb.Left), float32(cb.Top), float32(cb.Right), float32(cb.Bottom)},
		}
	}
	gc := &b.glyphClip
	if gc.outer.Empty() {
		return true, nil
	}
	// Culling (SPEC §9.1), from the bounds of the outline that the ink carries.
	if gpu.OutsideClipCommand(c, gc.outer) {
		b.stats.Culled++
		return true, nil
	}
	tiles, err := b.res.masks.Glyph(c.Ink, &c.Transform, gc.outer)
	if err != nil {
		if appErr, ok := errors.FromError(err); ok && appErr.Tag == gpu.TagAtlasFull {
			b.atlasFull()
			return false, nil
		}
		return false, err
	}
	col := c.Ink.Color
	key := callKey{pipe: pipeMask, blend: blendFuncs[ui.BlendModeSrcOver], scissor: gc.scissor, spec: b.plainSpec()}
	for _, t := range tiles {
		if t.X0 >= gc.outer.Max.X || t.X1 <= gc.outer.Min.X || t.Y0 >= gc.outer.Max.Y || t.Y1 <= gc.outer.Min.Y {
			continue
		}
		in := [16]float32{
			float32(t.X0), float32(t.Y0), float32(t.X1), float32(t.Y1), float32(t.AX), float32(t.AY), 0, 0,
			col.R * col.A, col.G * col.A, col.B * col.A, col.A,
			gc.clip[0], gc.clip[1], gc.clip[2], gc.clip[3],
		}
		key.tex = b.res.pages[t.Page]
		b.frame.add(key, in[:], 1, image.Rect(t.X0, t.Y0, t.X1, t.Y1))
	}
	return true, nil
}

// plainSpec returns the interned spec of a paint without a shader or a filter.
func (b *frameBuilder) plainSpec() *paintSpec {
	if b.zeroSpec == nil {
		b.zeroSpec = b.intern(&paintSpec{})
	}
	return b.zeroSpec
}
