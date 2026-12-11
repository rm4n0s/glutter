package gpu

import (
	"image"
	"math"
	"slices"

	"github.com/rm4n0s/glutter/ui"
)

// General paths (SPEC §9.1): a software rasterizer turns the shape into an 8-bit coverage
// mask, which is cached in the coverage atlas by the shape, the transform's linear part and
// its fractional translation, and the paint's stroke. The shape is cut into tiles of at most
// MaxAtlasTile pixels, anchored at the origin of the transformed shape's space, so that a
// shape drawn again at another whole-pixel offset, or only partly visible, finds its tiles.
// The GPU composites each tile with the paint's color. MaskCache is that cache for both GPU
// renderers: they give it the rasterizer and the way to put pixels in a page.

// The sizes of the coverage atlas.
const (
	// AtlasPageSize is the side of a page of the coverage atlas, and AtlasMaxPages the number
	// of pages it keeps: 8-bit pages, so 32 MB.
	//
	// Flutter: no counterpart
	AtlasPageSize = 2048
	// AtlasMaxPages is the number of pages the coverage atlas keeps from one frame to the next.
	//
	// Flutter: no counterpart
	AtlasMaxPages = 8
	// AtlasFramePages is the number of pages that the shapes of one frame may make the coverage
	// atlas grow to, 128 MB: a frame of many large shapes (the shadows of a screen of cards and
	// panels) needs more tiles at once than the atlas keeps, and they are all read by the draws
	// of the frame. The pages over AtlasMaxPages are freed when a frame does not use them. A
	// shape that still does not fit is left out of the frame.
	//
	// Flutter: no counterpart
	AtlasFramePages = 32
)

// MaskKey identifies a tile of the coverage of a shape.
//
// Flutter: no counterpart
type MaskKey struct {
	Geom   uint64     // a hash of the shape's geometry
	Style  uint64     // a hash of the paint's stroke and anti-aliasing
	Lin    [4]float32 // the linear part of the transform
	FX, FY float32    // the fractional part of its translation
	TX, TY int32      // the tile, in tiles from the origin of the shape's space
}

// MaskTile is a tile of coverage to draw: where it goes on the surface and where its texels
// are.
//
// Flutter: no counterpart
type MaskTile struct {
	Page           int // the atlas page
	X0, Y0, X1, Y1 int // the pixels of the surface it covers
	AX, AY         int // its top left texel on the page
}

// OpShape describes what an operation draws, for the atlas: a hash of its geometry, its
// bounds in its own coordinates, and its paint.
//
// Flutter: no counterpart
type OpShape struct {
	Geom   uint64
	Bounds ui.Rect
	Paint  *ui.Paint
	Stroke bool // the outline is stroked, not filled
}

// ShapeOf describes a shape-drawing operation; false for any other.
//
// Flutter: no counterpart
func ShapeOf(op ui.DisplayOp) (OpShape, bool) { return ShapeOfInto(op, new(ui.Paint)) }

// ShapeOfInto is ShapeOf with the paint of the shape copied into dst, which the OpShape then
// points to: a caller that keeps dst on its stack makes no allocation for the operation.
//
// Flutter: no counterpart
func ShapeOfInto(op ui.DisplayOp, dst *ui.Paint) (OpShape, bool) {
	h := NewHasher()
	rr := func(left, top, right, bottom float64, radii ...float64) {
		h.F64(left)
		h.F64(top)
		h.F64(right)
		h.F64(bottom)
		for _, r := range radii {
			h.F64(r)
		}
	}
	switch v := op.(type) {
	case ui.OpDrawPath:
		*dst = v.Paint
		h.I(1)
		h.U64(v.Path.Fingerprint())
		return OpShape{h.Sum(), v.Path.GetBounds(), dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawRect:
		*dst = v.Paint
		h.I(2)
		rr(v.Rect.Left, v.Rect.Top, v.Rect.Right, v.Rect.Bottom)
		return OpShape{h.Sum(), v.Rect, dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawRRect:
		*dst = v.Paint
		h.I(3)
		r := v.RRect
		rr(r.Left, r.Top, r.Right, r.Bottom, r.TlRadiusX, r.TlRadiusY, r.TrRadiusX, r.TrRadiusY, r.BrRadiusX, r.BrRadiusY, r.BlRadiusX, r.BlRadiusY)
		return OpShape{h.Sum(), v.RRect.OuterRect(), dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawRSuperellipse:
		*dst = v.Paint
		h.I(4)
		r := v.RSuperellipse
		rr(r.Left, r.Top, r.Right, r.Bottom, r.TlRadiusX, r.TlRadiusY, r.TrRadiusX, r.TrRadiusY, r.BrRadiusX, r.BrRadiusY, r.BlRadiusX, r.BlRadiusY)
		return OpShape{h.Sum(), v.RSuperellipse.OuterRect(), dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawDRRect:
		*dst = v.Paint
		h.I(5)
		o, in := v.Outer, v.Inner
		rr(o.Left, o.Top, o.Right, o.Bottom, o.TlRadiusX, o.TlRadiusY, o.TrRadiusX, o.TrRadiusY, o.BrRadiusX, o.BrRadiusY, o.BlRadiusX, o.BlRadiusY)
		rr(in.Left, in.Top, in.Right, in.Bottom, in.TlRadiusX, in.TlRadiusY, in.TrRadiusX, in.TrRadiusY, in.BrRadiusX, in.BrRadiusY, in.BlRadiusX, in.BlRadiusY)
		return OpShape{h.Sum(), v.Outer.OuterRect(), dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawOval:
		*dst = v.Paint
		h.I(6)
		rr(v.Rect.Left, v.Rect.Top, v.Rect.Right, v.Rect.Bottom)
		return OpShape{h.Sum(), v.Rect, dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawCircle:
		*dst = v.Paint
		h.I(7)
		rr(v.Center.Dx, v.Center.Dy, v.Radius, 0)
		return OpShape{h.Sum(), ui.NewRectFromCircle(v.Center, v.Radius), dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawArc:
		*dst = v.Paint
		h.I(8)
		rr(v.Rect.Left, v.Rect.Top, v.Rect.Right, v.Rect.Bottom, v.StartAngle, v.SweepAngle)
		h.B(v.UseCenter)
		return OpShape{h.Sum(), v.Rect, dst, v.Paint.Style() == ui.PaintingStyleStroke}, true
	case ui.OpDrawLine:
		*dst = v.Paint
		h.I(9)
		rr(v.P1.Dx, v.P1.Dy, v.P2.Dx, v.P2.Dy)
		b := ui.Rect{Left: min(v.P1.Dx, v.P2.Dx), Top: min(v.P1.Dy, v.P2.Dy), Right: max(v.P1.Dx, v.P2.Dx), Bottom: max(v.P1.Dy, v.P2.Dy)}
		return OpShape{h.Sum(), b, dst, true}, true
	case ui.OpDrawPoints:
		*dst = v.Paint
		h.I(10)
		h.I(int(v.Mode))
		b := ui.Rect{Left: math.Inf(1), Top: math.Inf(1), Right: math.Inf(-1), Bottom: math.Inf(-1)}
		for _, p := range v.Points {
			h.F64(p.Dx)
			h.F64(p.Dy)
			b.Left, b.Top = min(b.Left, p.Dx), min(b.Top, p.Dy)
			b.Right, b.Bottom = max(b.Right, p.Dx), max(b.Bottom, p.Dy)
		}
		return OpShape{h.Sum(), b, dst, true}, true
	}
	return OpShape{}, false
}

// StyleKey hashes the parts of a paint that change the shape's coverage.
//
// Flutter: no counterpart
func StyleKey(p *ui.Paint, stroke bool) uint64 {
	h := NewHasher()
	h.B(stroke)
	h.B(p.IsAntiAlias())
	if stroke {
		h.F64(p.StrokeWidth())
		h.I(int(p.StrokeCap()))
		h.I(int(p.StrokeJoin()))
		h.F64(p.StrokeMiterLimit())
	}
	return h.Sum()
}

// MaskMargin is how far the coverage of the shape can reach beyond its bounds, in its own
// units, under a transform that scales lengths by scale: an edge pixel, and for a stroke
// half its width times its miter.
//
// Flutter: no counterpart
func MaskMargin(sh OpShape, scale float64) float64 {
	margin := 1 / scale
	if sh.Stroke {
		hw := sh.Paint.StrokeWidth() / 2
		if sh.Paint.StrokeWidth() <= 0 {
			hw = 0.5 / scale
		}
		margin += hw * max(sh.Paint.StrokeMiterLimit(), 1.5)
	}
	return margin
}

// MaskCache is the coverage atlas of a renderer and the tiling of shapes into it.
//
// Flutter: no counterpart
type MaskCache struct {
	atlas *Atlas[MaskKey]
	// made says which pages of the atlas the renderer has made, by index.
	made []bool
	// Rasterize makes the coverage of op under m over area: the rectangle it covers and one
	// coverage from 0 to 1 per pixel, row by row; nil when the shape covers nothing there. The
	// area is one tile, or a band of the tiles of a shape (MaxBandPixels). The cache reads the
	// coverage before it calls Rasterize again, so it can be the rasterizer's own memory.
	Rasterize func(op ui.DisplayOp, m *ui.Matrix4, area image.Rectangle) (rect image.Rectangle, cov []float32)
	// NewPage is called when the atlas has a new page at the index, which the renderer must
	// make: an 8-bit texture of PageSize pixels on each side. The index is the lowest one
	// without a page: the number of pages so far, or the index of a page that was freed.
	NewPage func(page int) error
	// FreePage is called when the atlas no longer has the page at the index: the renderer frees
	// its texture. No draw of the frame that ends reads it.
	FreePage func(page int)
	// Upload copies the bytes of a tile, w x h, row by row, to the page at (x, y). The bytes are
	// the cache's own: they are valid only during the call.
	Upload func(page, x, y, w, h int, data []byte) error
	// Rasterized counts the tiles that were rasterized, and Requests the calls of Tiles (a
	// shape that culling leaves out makes none).
	Rasterized, Requests int
	// mm and tiles are the working matrix and the result of Tiles, kept between calls so that a
	// frame of thousands of shapes makes no allocation for them.
	mm    ui.Matrix4
	tiles []MaskTile
	// glyphs are the tiles of the glyphs that the text engine shares, and entries those of the last call of Tiles.
	glyphs  map[inkKey]inkTiles
	entries []*AtlasEntry[MaskKey]
	// missing are the tiles of the shape of a call of Tiles that the atlas does not have, and bytes
	// the coverage of a tile as the bytes that are uploaded; kept between calls, as tiles.
	missing []missingTile
	bytes   []byte
	// glyphFront is a cache of one entry for each slot in front of glyphs (step 72.4): a hit costs
	// no hash of the key's floats. Its tiles are checked by the atlas when they are used, as those
	// of glyphs are.
	glyphFront *[glyphFrontSlots]glyphSlot
}

// inkKey identifies the coverage of a shared glyph: the glyph, the linear part of the transform and the part of a pixel that its origin
// is off the pixel grid.
type inkKey struct {
	ink    *ui.GlyphInk
	lin    [4]float32
	fx, fy float32
}

// inkTiles are the tiles of a shared glyph that is wholly visible. A glyph at the size of a text has one to four.
type inkTiles struct {
	n     int
	tiles [4]*AtlasEntry[MaskKey]
}

// glyphFrontSlots is the number of slots of MaskCache.glyphFront.
const glyphFrontSlots = 2048

// glyphSlot is a slot of MaskCache.glyphFront: the tiles of a glyph and its key, when full is set.
type glyphSlot struct {
	key  inkKey
	it   inkTiles
	full bool
}

// glyphSlotOf is the slot of MaskCache.glyphFront for a key: the signature of its ink, which is a
// hash of the glyph's outline and color, mixed with where it falls between pixels.
func glyphSlotOf(key *inkKey) int {
	h := key.ink.Signature ^ uint64(math.Float32bits(key.fx))<<7 ^ uint64(math.Float32bits(key.fy))<<29
	h *= 0x9E3779B97F4A7C15
	return int(h>>40) & (glyphFrontSlots - 1)
}

// maxInkGlyphs is how many glyphs a MaskCache remembers the tiles of; it starts again when it is full.
const maxInkGlyphs = 1 << 13

// Glyph is Tiles for a glyph that the text engine shares: one that was drawn before costs one lookup, with no hash of its outline and
// its paint. It may return tiles that are not in view.
//
// Flutter: no counterpart
func (c *MaskCache) Glyph(ink *ui.GlyphInk, m *ui.Matrix4, visible image.Rectangle) ([]MaskTile, error) {
	st := m.Storage()
	ox, oy := math.Floor(float64(st[12])), math.Floor(float64(st[13]))
	key := inkKey{ink: ink, lin: [4]float32{st[0], st[1], st[4], st[5]}, fx: float32(float64(st[12]) - ox), fy: float32(float64(st[13]) - oy)}
	if c.glyphFront == nil {
		c.glyphFront = new([glyphFrontSlots]glyphSlot)
	}
	slot := &c.glyphFront[glyphSlotOf(&key)]
	it, ok := slot.it, slot.full && slot.key == key
	if !ok {
		if it, ok = c.glyphs[key]; ok {
			*slot = glyphSlot{key: key, it: it, full: true}
		}
	}
	if ok {
		c.Requests++
		c.tiles = c.tiles[:0]
		kept := true
		for _, e := range it.tiles[:it.n] {
			if kept = c.atlas.Use(e); !kept {
				break
			}
			if !e.Empty {
				c.tiles = append(c.tiles, tileOf(e, int(ox), int(oy)))
			}
		}
		if kept {
			return c.tiles, nil
		}
		delete(c.glyphs, key)
		slot.full = false
	}
	var paint ui.Paint
	sh, ok := ShapeOfInto(ink.Op, &paint)
	if !ok {
		return nil, nil
	}
	t := AffineOf(m)
	scale := (&ShapeEncoder{T: t}).Scale()
	if !(scale > 0) {
		return nil, nil
	}
	tiles, whole, err := c.tilesOf(ink.Op, sh, m, MaskMargin(sh, scale), visible)
	if err != nil || !whole || len(c.entries) > len(inkTiles{}.tiles) {
		return tiles, err
	}
	if c.glyphs == nil || len(c.glyphs) >= maxInkGlyphs {
		c.glyphs = map[inkKey]inkTiles{}
	}
	it = inkTiles{n: len(c.entries)}
	copy(it.tiles[:], c.entries)
	c.glyphs[key] = it
	*slot = glyphSlot{key: key, it: it, full: true}
	return tiles, nil
}

// tileOf is the tile of an entry of a shape whose origin is at the pixel (ox, oy).
func tileOf(e *AtlasEntry[MaskKey], ox, oy int) MaskTile {
	return MaskTile{Page: e.Page, X0: ox + e.OX, Y0: oy + e.OY, X1: ox + e.OX + e.W, Y1: oy + e.OY + e.H, AX: e.X, AY: e.Y}
}

// NewMaskCache returns an empty cache whose atlas has pages of pageSize pixels: it keeps at
// most maxPages of them, and one frame may make it grow to framePages.
//
// Flutter: no counterpart
func NewMaskCache(pageSize, maxPages, framePages int) *MaskCache {
	return &MaskCache{atlas: NewAtlas[MaskKey](pageSize, maxPages).SetFrameLimit(framePages)}
}

// SetAtlas replaces the atlas, for tests that need a small one. It is for a cache that has
// made no page yet.
//
// Flutter: no counterpart
func (c *MaskCache) SetAtlas(a *Atlas[MaskKey]) { c.atlas = a }

// Atlas returns the atlas that holds the tiles.
//
// Flutter: no counterpart
func (c *MaskCache) Atlas() *Atlas[MaskKey] { return c.atlas }

// BeginFrame starts a frame: what is used from now on survives until the next.
//
// Flutter: no counterpart
func (c *MaskCache) BeginFrame() { c.atlas.BeginFrame() }

// EndFrame ends a frame: the pages over the number the atlas keeps that the frame did not use
// are freed (FreePage), with their tiles.
//
// Flutter: no counterpart
func (c *MaskCache) EndFrame() {
	for _, page := range c.atlas.EndFrame() {
		if page < len(c.made) && c.made[page] {
			c.made[page] = false
			if c.FreePage != nil {
				c.FreePage(page)
			}
		}
	}
}

// Clear forgets every tile and every page; the renderer frees the pages it made.
//
// Flutter: no counterpart
func (c *MaskCache) Clear() { c.atlas.Clear(); c.made = c.made[:0]; c.glyphs = nil }

// Tiles returns the tiles of coverage to draw for the shape under the transform, within the
// visible pixels, rasterizing and uploading the ones the atlas does not have. margin is how
// far the shape's coverage can reach beyond its bounds, in its own units. It fails with
// AtlasFull when a tile fits no page and the atlas is as large as a frame may make it; the
// renderer then leaves the shape out. The slice is the cache's own: it is valid until the
// next call of Tiles.
//
// Flutter: no counterpart
func (c *MaskCache) Tiles(op ui.DisplayOp, sh OpShape, m *ui.Matrix4, margin float64, visible image.Rectangle) ([]MaskTile, error) {
	tiles, _, err := c.tilesOf(op, sh, m, margin, visible)
	return tiles, err
}

// tilesOf is Tiles that also says whether the whole shape is visible: entries are then all its tiles.
func (c *MaskCache) tilesOf(op ui.DisplayOp, sh OpShape, m *ui.Matrix4, margin float64, visible image.Rectangle) ([]MaskTile, bool, error) {
	c.Requests++
	c.entries = c.entries[:0]
	st := m.Storage()
	e, f := float64(st[12]), float64(st[13])
	ox, oy := math.Floor(e), math.Floor(f)
	// The mask is made under the transform with only the fractional translation: it
	// is the same wherever on the surface a whole number of pixels takes it.
	c.mm = *m
	mm := &c.mm
	mm.SetEntry(0, 3, float32(e-ox))
	mm.SetEntry(1, 3, float32(f-oy))
	local := sh.Bounds.Inflate(margin)
	dev := mm.TransformRect(local)
	if !dev.IsFinite() {
		return nil, false, nil
	}
	bounds := image.Rect(int(math.Floor(dev.Left)), int(math.Floor(dev.Top)), int(math.Ceil(dev.Right)), int(math.Ceil(dev.Bottom)))
	// The part of the shape's space that shows.
	view := visible.Sub(image.Pt(int(ox), int(oy))).Intersect(bounds)
	if view.Empty() {
		return nil, false, nil
	}
	key := MaskKey{
		Geom: sh.Geom, Style: StyleKey(sh.Paint, sh.Stroke),
		Lin: [4]float32{st[0], st[1], st[4], st[5]},
		FX:  float32(e - ox), FY: float32(f - oy),
	}
	const t = MaxAtlasTile
	c.missing = c.missing[:0]
	for ty := FloorDiv(view.Min.Y, t); ty <= FloorDiv(view.Max.Y-1, t); ty++ {
		for tx := FloorDiv(view.Min.X, t); tx <= FloorDiv(view.Max.X-1, t); tx++ {
			key.TX, key.TY = int32(tx), int32(ty)
			entry := c.atlas.Get(key)
			if entry == nil {
				area := image.Rect(tx*t, ty*t, (tx+1)*t, (ty+1)*t).Intersect(bounds)
				c.missing = append(c.missing, missingTile{at: len(c.entries), key: key, area: area})
			}
			c.entries = append(c.entries, entry)
		}
	}
	var err error
	if len(c.missing) == 1 {
		miss := c.missing[0]
		c.entries[miss.at], err = c.rasterizeTile(op, mm, miss.key, miss.area)
	} else if len(c.missing) > 1 {
		err = c.rasterizeTiles(op, mm)
	}
	if err != nil {
		return nil, false, err
	}
	tiles := c.tiles[:0]
	for _, entry := range c.entries {
		if !entry.Empty {
			tiles = append(tiles, tileOf(entry, int(ox), int(oy)))
		}
	}
	c.tiles = tiles
	return tiles, view == bounds, nil
}

// MaxBandPixels is the most pixels that the coverage atlas asks the rasterizer for at once: the
// tiles of a shape that the atlas does not have are rasterized together, in bands of tiles of at
// most this area, rather than one by one. A shape that is new in every frame (a chart, a wave)
// and spans many tiles is then outlined and its edges are walked once a band, not once a tile;
// the bound keeps the rasterizer's memory, 12 bytes a pixel, at 12 MB.
//
// Flutter: no counterpart
const MaxBandPixels = 1 << 20

// missingTile is a tile of the shape of a call of Tiles that the atlas does not have: its index in
// entries, its key and the pixels it covers, in the shape's space.
type missingTile struct {
	at   int
	key  MaskKey
	area image.Rectangle
}

// rasterizeTiles makes the coverage of the tiles of missing, which are in rows from the top and
// from the left in a row, in bands of at most MaxBandPixels, and puts their entries in entries.
func (c *MaskCache) rasterizeTiles(op ui.DisplayOp, m *ui.Matrix4) error {
	first := 0
	band := c.missing[0].area
	for i := 1; i <= len(c.missing); i++ {
		if i < len(c.missing) {
			if u := band.Union(c.missing[i].area); u.Dx()*u.Dy() <= MaxBandPixels {
				band = u
				continue
			}
		}
		if err := c.rasterizeBand(op, m, band, c.missing[first:i]); err != nil {
			return err
		}
		if i < len(c.missing) {
			first, band = i, c.missing[i].area
		}
	}
	return nil
}

// rasterizeBand rasterizes the area of the band once and cuts the tiles of missing out of it.
func (c *MaskCache) rasterizeBand(op ui.DisplayOp, m *ui.Matrix4, band image.Rectangle, missing []missingTile) error {
	rect, cov := c.Rasterize(op, m, band)
	for _, miss := range missing {
		c.Rasterized++
		area := image.Rectangle{}
		if cov != nil {
			area = miss.area.Intersect(rect)
		}
		w, h := area.Dx(), area.Dy()
		data := c.bytes[:0]
		for y := area.Min.Y; y < area.Max.Y; y++ {
			at := (y-rect.Min.Y)*rect.Dx() + area.Min.X - rect.Min.X
			data = appendCoverageBytes(data, cov[at:at+w])
		}
		c.bytes = data
		any := slices.ContainsFunc(data, func(b byte) bool { return b != 0 })
		if !any {
			w, h = 0, 0
		}
		entry, err := c.atlas.Put(miss.key, w, h)
		if err != nil {
			return err
		}
		if any {
			if err := c.upload(entry, data); err != nil {
				return err
			}
			entry.OX, entry.OY = area.Min.X, area.Min.Y
		}
		c.entries[miss.at] = entry
	}
	return nil
}

// upload makes the page of the entry if the renderer has not, and copies the bytes of its tile there.
func (c *MaskCache) upload(entry *AtlasEntry[MaskKey], data []byte) error {
	for len(c.made) <= entry.Page {
		c.made = append(c.made, false)
	}
	if !c.made[entry.Page] {
		if err := c.NewPage(entry.Page); err != nil {
			return err
		}
		c.made[entry.Page] = true
	}
	return c.Upload(entry.Page, entry.X, entry.Y, entry.W, entry.H, data)
}

// rasterizeTile makes the coverage of the area of the shape, stores it in the atlas and
// uploads it.
func (c *MaskCache) rasterizeTile(op ui.DisplayOp, m *ui.Matrix4, key MaskKey, area image.Rectangle) (*AtlasEntry[MaskKey], error) {
	var rect image.Rectangle
	var cov []float32
	if !area.Empty() {
		rect, cov = c.Rasterize(op, m, area)
	}
	c.Rasterized++
	if cov == nil {
		return c.atlas.Put(key, 0, 0)
	}
	entry, err := c.atlas.Put(key, rect.Dx(), rect.Dy())
	if err != nil {
		return nil, err
	}
	c.bytes = appendCoverageBytes(c.bytes[:0], cov)
	if err := c.upload(entry, c.bytes); err != nil {
		return nil, err
	}
	entry.OX, entry.OY = rect.Min.X, rect.Min.Y
	return entry, nil
}

// CoverageBytes converts coverages from 0 to 1 to the bytes of an 8-bit texture.
//
// Flutter: no counterpart
func CoverageBytes(cov []float32) []byte { return appendCoverageBytes(make([]byte, 0, len(cov)), cov) }

// appendCoverageBytes appends the bytes of the coverages to b. It compares rather than calling min and
// max, which are calls of the runtime for floats in WebAssembly: there they made this loop, run for each
// pixel of a mask, most of the time of a frame that rasterizes a large shape.
func appendCoverageBytes(b []byte, cov []float32) []byte {
	n := len(b)
	b = slices.Grow(b, len(cov))[:n+len(cov)]
	out := b[n:]
	clear(out)
	for i, c := range cov {
		if c <= 0 {
			continue // most of the pixels of a large shape's mask: the cleared byte stays
		}
		if f := float64(c)*255 + 0.5; f >= 255 {
			out[i] = 255
		} else {
			out[i] = byte(f)
		}
	}
	return b
}

// FloorDiv divides rounding toward negative infinity.
//
// Flutter: no counterpart
func FloorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}
