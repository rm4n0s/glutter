package gpu

import (
	"image"
	"math"
	"reflect"

	"github.com/rm4n0s/glutter/internal/gpu/opsig"
	"github.com/rm4n0s/glutter/ui"
)

// Scroll says how a scene differs from the scene before it when all that changed is that the
// pictures inside one rectangle clip moved by the same whole number of pixels, as the rows of a
// list that scrolled (step 72.5): a renderer that kept the last frame moves its pixels inside Clip
// by (DX, DY) and draws Redraw only.
//
// Flutter: no counterpart
type Scroll struct {
	// Clip is the rectangle of pixels of the clip, from the top left.
	Clip image.Rectangle
	// DX and DY are how far the pictures moved, in pixels.
	DX, DY int
	// Redraw are the parts of the surface to draw: those of Clip that the moved pixels do not give
	// (the strip that came into view, the places of the pictures that came or went, and what is
	// drawn over the clip), and the places of the pictures over the clip that changed.
	Redraw []image.Rectangle
}

// scrollPicture is a picture of a scene with the transform it is drawn under, and whether it is
// drawn after the clip of the scroll (over it) or before (under it).
type scrollPicture struct {
	pic  *ui.Picture
	m    ui.Matrix4
	over bool
	// changed marks the picture of this scene that replaces the one before it in the list.
	changed bool
}

// scrollFind is the walk of FindScroll over the two scenes.
type scrollFind struct {
	found  bool
	clip   ui.Rect // the clip, in pixels, once found
	dx, dy float32
	redraw []ui.Rect
	// pics are the pictures outside the clip of the scroll, which are the same in both scenes.
	pics []scrollPicture
	// inside says that the walk is in a clip that is tried as one that did not change: the scroll
	// cannot be in it.
	inside bool
	failed bool
}

// FindScroll says whether cur differs from prev, for a surface of w x h pixels, only in that the
// pictures inside one rectangle clip moved by the same whole number of pixels, and how. It says no
// for anything else: other layers than containers, transforms, rectangle clips and pictures; a
// clip whose edges are not whole pixels; pictures under the clip that draw in it other than fills
// of one color that cover it (the moved pixels would carry them along); a move as large as the
// clip; pictures inside the clip in another order. The pictures are matched by identity, as a
// framework that kept the layer of each row draws them.
//
// Flutter: no counterpart
func FindScroll(prev, cur *ui.Scene, w, h int) (Scroll, bool) {
	if prev == nil || cur == nil || prev == cur || w <= 0 || h <= 0 {
		return Scroll{}, false
	}
	f := &scrollFind{}
	id := *ui.NewMatrix4Identity()
	f.walk(prev.Root(), cur.Root(), id)
	if f.failed || !f.found {
		return Scroll{}, false
	}
	clip := f.clip
	for i, p := range f.pics {
		if !p.over {
			// What is under the clip moves with its pixels: only fills of one color over all of it.
			if !uniformUnder(p, clip) {
				return Scroll{}, false
			}
			continue
		}
		// What is over the clip is drawn again where it reaches into it, and where the moved pixels
		// carried what it drew in the last frame; a picture that changed is drawn again wherever it
		// was or is.
		r, ok := pictureReach(p)
		if !ok {
			return Scroll{}, false
		}
		if p.changed || (i+1 < len(f.pics) && f.pics[i+1].changed) {
			f.redraw = append(f.redraw, r)
		} else if r.Overlaps(clip) {
			f.redraw = append(f.redraw, r.Intersect(clip))
		}
		if p.changed {
			continue
		}
		if r.Overlaps(clip) {
			if moved := shiftRect(r.Intersect(clip), f.dx, f.dy); moved.Overlaps(clip) {
				f.redraw = append(f.redraw, moved.Intersect(clip))
			}
		}
	}
	s := Scroll{Clip: image.Rect(int(clip.Left), int(clip.Top), int(clip.Right), int(clip.Bottom)), DX: int(f.dx), DY: int(f.dy)}
	moved := s.Clip.Add(image.Pt(s.DX, s.DY)).Intersect(s.Clip)
	if moved.Empty() {
		return Scroll{}, false
	}
	// The strips of the clip that the moved pixels do not cover.
	if moved.Min.Y > s.Clip.Min.Y {
		s.Redraw = append(s.Redraw, image.Rect(s.Clip.Min.X, s.Clip.Min.Y, s.Clip.Max.X, moved.Min.Y))
	}
	if moved.Max.Y < s.Clip.Max.Y {
		s.Redraw = append(s.Redraw, image.Rect(s.Clip.Min.X, moved.Max.Y, s.Clip.Max.X, s.Clip.Max.Y))
	}
	if moved.Min.X > s.Clip.Min.X {
		s.Redraw = append(s.Redraw, image.Rect(s.Clip.Min.X, moved.Min.Y, moved.Min.X, moved.Max.Y))
	}
	if moved.Max.X < s.Clip.Max.X {
		s.Redraw = append(s.Redraw, image.Rect(moved.Max.X, moved.Min.Y, s.Clip.Max.X, moved.Max.Y))
	}
	surface := image.Rect(0, 0, w, h)
	for _, r := range f.redraw {
		if px := PixelRect(r.Inflate(1)).Intersect(surface); !px.Empty() {
			s.Redraw = append(s.Redraw, px)
		}
	}
	return s, true
}

// walk compares a layer of the last scene with the one in its place in this scene.
func (f *scrollFind) walk(a, b ui.Layer, m ui.Matrix4) {
	if f.failed {
		return
	}
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		f.failed = true
		return
	}
	switch va := a.(type) {
	case *ui.ContainerLayer:
		f.children(a, b, m)
	case *ui.TransformLayer:
		vb := b.(*ui.TransformLayer)
		if va.Matrix != vb.Matrix {
			f.failed = true
			return
		}
		mm := m
		mm.MultiplyBy(&va.Matrix)
		f.children(a, b, mm)
	case *ui.PictureLayer:
		vb := b.(*ui.PictureLayer)
		ma, mb := m, m
		ma.Translate(float32(va.Offset.Dx), float32(va.Offset.Dy), 0)
		mb.Translate(float32(vb.Offset.Dx), float32(vb.Offset.Dy), 0)
		if va.Offset != vb.Offset || !sameDrawing(va.Picture, vb.Picture) {
			// Over the clip, a picture that changed (a scroll bar) is drawn again where it was and
			// where it is; under it, the moved pixels would carry what it drew.
			if !f.found || f.inside {
				f.failed = true
				return
			}
			f.pics = append(f.pics, scrollPicture{pic: va.Picture, m: ma, over: true}, scrollPicture{pic: vb.Picture, m: mb, over: true, changed: true})
			return
		}
		f.pics = append(f.pics, scrollPicture{pic: va.Picture, m: ma, over: f.found})
	case *ui.ClipRectLayer:
		vb := b.(*ui.ClipRectLayer)
		if va.Rect != vb.Rect || va.ClipBehavior != vb.ClipBehavior {
			f.failed = true
			return
		}
		// The same clip with the same layers under it, or the clip of the scroll.
		npics, nredraw, inside := len(f.pics), len(f.redraw), f.inside
		f.inside = true
		f.children(a, b, m)
		f.inside = inside
		if !f.failed {
			return
		}
		f.failed, f.pics, f.redraw = false, f.pics[:npics], f.redraw[:nredraw]
		if f.found || f.inside || va.ClipBehavior == ui.ClipNone {
			f.failed = true
			return
		}
		f.scrollClip(va, vb, m)
	default:
		f.failed = true
	}
}

func (f *scrollFind) children(a, b ui.Layer, m ui.Matrix4) {
	ca, cb := a.Children(), b.Children()
	if len(ca) != len(cb) {
		f.failed = true
		return
	}
	for i := range ca {
		f.walk(ca[i], cb[i], m)
		if f.failed {
			return
		}
	}
}

// scrollClip takes the clip a (in the last scene) and b (in this one) as the clip of the scroll,
// under the transform m.
func (f *scrollFind) scrollClip(a, b *ui.ClipRectLayer, m ui.Matrix4) {
	if !IsAxisAligned(&m) || HasPerspective(&m) {
		f.failed = true
		return
	}
	clip := m.TransformRect(a.Rect)
	for _, v := range []float64{clip.Left, clip.Top, clip.Right, clip.Bottom} {
		if v != math.Trunc(v) {
			f.failed = true
			return
		}
	}
	var pa, pb []scrollPicture
	if !gather(a, m, &pa) || !gather(b, m, &pb) {
		f.failed = true
		return
	}
	index := make(map[*ui.Picture]int, len(pa))
	for i, p := range pa {
		index[p.pic] = i
	}
	matched, last := 0, -1
	var dx, dy float32
	inB := make(map[*ui.Picture]bool, len(pb))
	for _, p := range pb {
		inB[p.pic] = true
		i, ok := index[p.pic]
		if !ok {
			// A picture that came: drawn again where it is now, in the clip.
			r, ok := pictureReach(p)
			if !ok {
				f.failed = true
				return
			}
			if r.Overlaps(clip) {
				f.redraw = append(f.redraw, r.Intersect(clip))
			}
			continue
		}
		if i < last {
			f.failed = true // another order
			return
		}
		last = i
		x, y, ok := shift(&pa[i].m, &p.m)
		if !ok || (matched > 0 && (x != dx || y != dy)) {
			f.failed = true
			return
		}
		dx, dy = x, y
		matched++
	}
	if matched == 0 || (dx == 0 && dy == 0) {
		f.failed = true
		return
	}
	for _, p := range pa {
		if inB[p.pic] {
			continue
		}
		// A picture that went: its pixels in the clip moved with the others, and are drawn over.
		r, ok := pictureReach(p)
		if !ok {
			f.failed = true
			return
		}
		if r.Overlaps(clip) {
			if moved := shiftRect(r.Intersect(clip), dx, dy); moved.Overlaps(clip) {
				f.redraw = append(f.redraw, moved.Intersect(clip))
			}
		}
	}
	f.found, f.clip, f.dx, f.dy = true, clip, dx, dy
}

// gather lists the pictures under a layer with their transforms; false for a layer of another
// kind than containers, transforms and pictures.
func gather(l ui.Layer, m ui.Matrix4, out *[]scrollPicture) bool {
	for _, c := range l.Children() {
		switch v := c.(type) {
		case *ui.ContainerLayer:
			if !gather(c, m, out) {
				return false
			}
		case *ui.TransformLayer:
			mm := m
			mm.MultiplyBy(&v.Matrix)
			if !gather(c, mm, out) {
				return false
			}
		case *ui.PictureLayer:
			mm := m
			mm.Translate(float32(v.Offset.Dx), float32(v.Offset.Dy), 0)
			*out = append(*out, scrollPicture{pic: v.Picture, m: mm})
		default:
			return false
		}
	}
	return true
}

// pictureReach is the rectangle of pixels that a picture can change, false when it cannot be
// bounded.
func pictureReach(p scrollPicture) (ui.Rect, bool) {
	if p.pic == nil {
		return ui.Rect{}, true
	}
	r, ok := p.pic.DisplayList().Reach()
	if !ok || HasPerspective(&p.m) {
		return ui.Rect{}, false
	}
	d := p.m.TransformRect(r)
	return d, d.IsFinite()
}

// uniformUnder says that a picture drawn under the clip leaves the same color everywhere in it:
// it does not reach the clip, or what reaches it are fills of one color that cover it.
func uniformUnder(p scrollPicture, clip ui.Rect) bool {
	if r, ok := pictureReach(p); ok && !r.Overlaps(clip) {
		return true
	}
	for _, op := range p.pic.DisplayList().Ops() {
		local, ok := ui.OpBounds(op)
		if ok {
			if d := p.m.TransformRect(local); d.IsFinite() && !d.Overlaps(clip) {
				continue
			}
		}
		switch v := op.(type) {
		case ui.OpDrawRect:
			d := p.m.TransformRect(v.Rect)
			if !plainFill(&v.Paint) || !IsAxisAligned(&p.m) || d.Left > clip.Left || d.Top > clip.Top || d.Right < clip.Right || d.Bottom < clip.Bottom {
				return false
			}
		case ui.OpDrawPaint:
			if !plainFill(&v.Paint) {
				return false
			}
		case ui.OpDrawColor:
		default:
			return false
		}
	}
	return true
}

// plainFill says that a paint fills with its color alone.
func plainFill(p *ui.Paint) bool {
	return p.Style() != ui.PaintingStyleStroke && p.Shader() == nil && p.MaskFilter() == nil && p.ImageFilter() == nil &&
		p.ColorFilter() == nil && !p.InvertColors() && p.BlendMode() == ui.BlendModeSrcOver
}

// shiftRect moves a rectangle by (dx, dy).
func shiftRect(r ui.Rect, dx, dy float32) ui.Rect {
	return ui.Rect{Left: r.Left + float64(dx), Top: r.Top + float64(dy), Right: r.Right + float64(dx), Bottom: r.Bottom + float64(dy)}
}

// sameDrawing says that two pictures draw the same: they are one, or their operations have the same
// signature (a framework records the picture around a list that scrolled again at each frame).
func sameDrawing(a, b *ui.Picture) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	sa, oka := opsig.Picture(a)
	sb, okb := opsig.Picture(b)
	return oka && okb && sa == sb
}
