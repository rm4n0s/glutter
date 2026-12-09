package explicit

import (
	"fmt"
	"image"
	"log/slog"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// The frame is what a draw list becomes before any draw call is recorded: the data of each
// pipeline's instances or vertices and the draw calls that use them, in order. Building it
// first lets the renderer fail on an unsupported feature before it draws anything, and upload
// each pipeline's data once. The textures that the frame needs (coverage tiles, clip masks,
// images) are made, and their pixels queued with the device, while it is built.

// FrameStats says what the last frame did.
//
// Flutter: no counterpart
type FrameStats struct {
	// Commands is the number of drawing commands the frame walked. The commands inside a layer
	// whose pixels the raster cache has are not walked (gpu.FlattenOpts.Retained), and the lines of a
	// paragraph that lie outside the clip are not expanded into commands, so neither is counted.
	Commands int
	// Drawn is the number of commands drawn.
	Drawn int
	// PicturesMoved is the number of pictures whose kept commands were moved instead of made again
	// (gpu.KeptCommands, step 72.5).
	PicturesMoved int
	// Scrolled says that the frame moved the pixels of the last one inside a clip and drew only what came into view and what lies
	// over the clip (gpu.FindScroll, step 72.5).
	Scrolled bool
	// Culled is the number of commands that were left out, counted in Drawn, because they lie
	// outside the part of the surface their clip reaches (SPEC §9.3, "Culling").
	Culled int
	// Skipped is the number of commands left out because the renderer cannot draw them
	// yet, which only a renderer with SkipUnsupported does, or because the coverage atlas
	// had no room for their shape (AtlasFull).
	Skipped int
	// AtlasFull is the number of shapes left out because the coverage atlas was as large as a
	// frame may make it (gpu.AtlasFramePages) and every tile in it was in use; the shapes inside a
	// shadow are counted too. Unsupported then has gpu.FeatureAtlasFull.
	AtlasFull int
	// Instances is the number of instanced primitives sent to the GPU (shapes, coverage
	// tiles and image rectangles), Vertices the number of vertices, and Batches the number
	// of draw calls that drew them.
	Instances, Vertices, Batches int
	// TilesRasterized, ClipMasksBuilt and ImagesUploaded count the work the frame did that an
	// earlier frame's cache could have saved: coverage tiles rasterized, clip masks made and
	// images uploaded.
	TilesRasterized, ClipMasksBuilt, ImagesUploaded int
	// AtlasRequests is the number of times the frame asked the coverage atlas for the tiles of a
	// shape; a shape that culling leaves out asks for none.
	AtlasRequests int
	// CachedLayersMade is the number of layers drawn into a texture that the raster cache keeps,
	// and CachedLayersDrawn the number drawn from such a texture instead of from their contents
	// (SPEC §9.1 "Raster cache").
	CachedLayersMade, CachedLayersDrawn int
	// DamagedPixels is the number of pixels the frame told the compositor to update, and
	// DamageRects the number of rectangles they were in: the whole window and 0 when the frame
	// was presented whole (SPEC §9.1 "Damage").
	DamagedPixels, DamageRects int
	// Unsupported lists the features that caused skipped commands, once each.
	Unsupported []string
}

// pipeKind is one of the shader pipelines that draw a kind of primitive.
type pipeKind int

const (
	pipeShape    pipeKind = iota // analytic shapes: instanced quads (shaders/shape.wgsl)
	pipeMask                     // coverage atlas tiles: instanced quads (shaders/mask.wgsl)
	pipeImage                    // image rectangles: instanced quads (shaders/image.wgsl)
	pipeVertices                 // triangles from vertices (shaders/vertices.wgsl)
	pipeLayer                    // a layer composited into its parent (shaders/layer.wgsl)
	numPipes
)

// itemFloats is the size of an item of each pipeline in floats: an instance, or for the
// vertices pipeline one vertex.
var itemFloats = [numPipes]int{pipeShape: gpu.ShapeFloats, pipeMask: 16, pipeImage: gpu.ImageFloats, pipeVertices: gpu.VertexFloats, pipeLayer: 12}

// vertexParams are the uniforms of a draw of the vertices pipeline.
type vertexParams struct {
	paint  [4]float32 // premultiplied
	clip   [4]float32 // left, top, right, bottom in pixels
	mode   int32      // blend index of the paint with the vertex colors
	colors bool
	// atTexture says that the shader is evaluated at the texture coordinates.
	atTexture bool
}

// callOp is what a draw call does.
type callOp int

const (
	opDraw       callOp = iota // draws items of its pipeline
	opBeginLayer               // starts drawing into a new layer, see drawCall.rect
	opComposite                // ends the innermost layer and draws it into its parent, as one item of pipeLayer
	opDrawCached               // draws the texture of a layer of the raster cache, as one item of pipeLayer
)

// callKey is what two draws must share to be one draw call.
type callKey struct {
	op      callOp
	pipe    pipeKind
	blend   gpu.FixedBlend
	scissor image.Rectangle // in pixels of the surface
	// clip is the coverage mask of the clip's shapes, or nil.
	clip *clipMask
	// page is the atlas page of a coverage tile, and img the image of an image rectangle.
	page int
	img  *imageEntry
	vert vertexParams
	// spec is the paint's shader, color filter and blend; never nil for a draw.
	spec *gpu.PaintSpec
	// seq is not 0 for a call that must not be merged with any other: one that reads the pixels
	// under it.
	seq int
	// eff is what a layer does besides compositing, for opBeginLayer and opComposite; cache is the
	// layer that opDrawCached draws, and keep says that the layer an opComposite draws is kept in
	// the raster cache.
	eff   *effect
	cache *layerEntry
	keep  *layerKeep
}

// drawCall is a run of items drawn with one state.
type drawCall struct {
	callKey
	first, count int // the items, in the pipeline's data
	// rect is the pixels of the surface that a layer covers, for opBeginLayer and opComposite. For opDraw it holds the pixels that the
	// items cover.
	rect image.Rectangle
}

// replaceBlend writes the shader's output as it is: the blend of a paint whose shader blends
// with the destination.
var replaceBlend = gpu.FixedBlend{Src: gpu.BlendFactorOne, Dst: gpu.BlendFactorZero}

// frameBuilder turns the commands of a draw list into instances. It calls the device only to
// make and fill the textures that the commands need.
type frameBuilder struct {
	// glyphClip is the clip of the last glyph drawGlyph drew (step 73.4).
	glyphClip glyphClip
	w, h      int
	skip      bool // unsupported commands are skipped and counted instead of failing
	res       *resources
	// cache is the raster cache while the frame is of a window, else nil.
	cache *gpu.LayerCache[Texture]

	data  [numPipes][]float32
	calls []drawCall
	// frames is the number of frames of the window of shrinkWindow frames so far, and peakData and
	// peakCalls the most that one of them put in data and calls: at the end of the window, an
	// array four times larger than that is given back (step 72.6).
	frames    int
	peakData  [numPipes]int
	peakCalls int
	stats     FrameStats
	// skipping is the depth of the unsupported group being skipped; 0 when none.
	skipping int
	// reasons are the unsupported features seen, to count each once.
	reasons map[string]bool
	// specs interns the paint specs of the frame.
	specs map[gpu.PaintSpec]*gpu.PaintSpec
	// zeroSpec is the interned zero spec (plainSpec), nil until a frame asks for it; lastSpec is the spec that intern gave
	// last, so that a run of commands with one paint hashes nothing.
	zeroSpec, lastSpec *gpu.PaintSpec
	// seq numbers the draw calls that read the pixels under them, which are never merged.
	seq int
	// layers are the groups being drawn, innermost last; culled is the depth of a group with
	// nothing to draw, whose commands are dropped.
	layers []*layerRec
	culled int
	// contexts are the shape contexts of the commands being drawn, one for each level of draws
	// inside draws (a filtered shape draws the shape again); they are kept between frames so
	// that a command makes no allocation for its context. depth is the number in use.
	contexts []*shapeContext
	depth    int
	// part is the part of the surface that the frame draws again: the whole of it, or the box of what changed (SPEC §9.1,
	// "Damage"). The layers are drawn whole, because a filter reads the pixels around what it covers; what a layer puts on the
	// surface is cut.
	part image.Rectangle
	// boxes, when there are more than one, are the rectangles of part that the frame draws (a frame that scrolled, step 72.5): each
	// gets the background, and a draw is cut to each it reaches. A layer cannot be cut so: one at the top level sets boxesFailed,
	// and the renderer builds the frame again whole.
	boxes       []image.Rectangle
	boxesFailed bool
	// keepOrder is RendererOpts.KeepOrder.
	keepOrder bool
	// textures are the textures the scene's texture layers name, dev the device they belong to, and log
	// the renderer's log; missing is the ids already logged, so that a texture that is not there is logged once.
	textures *TextureRegistry
	dev      Device
	log      *slog.Logger
	missing  map[int64]bool
}

// shrink gives back, at the end of a window of shrinkWindow frames, the arrays that are four times
// larger than the most that a frame of the window put in them. It is called before the frame that
// was built last is cleared.
func (b *frameBuilder) shrink() {
	b.frames++
	for i := range b.data {
		b.peakData[i] = max(b.peakData[i], len(b.data[i]))
	}
	b.peakCalls = max(b.peakCalls, len(b.calls))
	if b.frames < shrinkWindow {
		return
	}
	const floor = minDynamicBuffer / 4 // floats
	for i := range b.data {
		if cap(b.data[i]) > floor && cap(b.data[i]) >= 4*b.peakData[i] {
			b.data[i] = nil
		}
	}
	if cap(b.calls) > 64 && cap(b.calls) >= 4*b.peakCalls {
		clear(b.calls)
		b.calls = nil
	}
	b.frames, b.peakData, b.peakCalls = 0, [numPipes]int{}, 0
}

// giveBack drops the arrays that the frames needed, for a renderer that stopped drawing
// (Renderer.GiveBackIfIdle); the next frame makes them again.
func (b *frameBuilder) giveBack() {
	for i := range b.data {
		b.data[i] = nil
	}
	clear(b.calls)
	b.calls = nil
	b.frames, b.peakData, b.peakCalls = 0, [numPipes]int{}, 0
}

// reset makes the builder ready for a frame of w x h pixels, keeping the memory of the frame before
// it: the data of the pipelines, the draw calls, the paint specs and the contexts. What a frame
// holds on to is copied to the device by upload before the next frame starts building.
func (b *frameBuilder) reset(w, h int, skip bool, res *resources) {
	b.shrink()
	for i := range b.data {
		b.data[i] = b.data[i][:0]
	}
	clear(b.calls)
	b.calls = b.calls[:0]
	clear(b.layers)
	b.layers = b.layers[:0]
	// The specs of old frames are dropped now and then, so that a changing gradient does not
	// grow the table for ever.
	if len(b.specs) > maxInternedSpecs || b.res != res {
		clear(b.specs)
		b.zeroSpec, b.lastSpec = nil, nil
	}
	clear(b.reasons)
	b.w, b.h, b.skip, b.res = w, h, skip, res
	b.part = image.Rect(0, 0, w, h)
	b.boxes, b.boxesFailed = b.boxes[:0], false
	b.cache = nil
	b.stats = FrameStats{}
	b.skipping, b.seq, b.culled, b.depth = 0, 0, 0, 0
}

// maxInternedSpecs is how many paint specs the table of a builder holds between frames.
const maxInternedSpecs = 1024

// context returns the shape context of the command, one level deeper than the draw that is running.
func (b *frameBuilder) context(c gpu.Command, outer image.Rectangle) *shapeContext {
	if b.depth == len(b.contexts) {
		b.contexts = append(b.contexts, new(shapeContext))
	}
	sc := b.contexts[b.depth]
	b.depth++
	*sc = shapeContext{b: b, c: c, t: gpu.AffineOf(&c.Transform), outer: outer, geom: gpu.PixelRect(c.Clip.Bounds).Intersect(b.room())}
	return sc
}

// release gives back the context that the last call of context returned.
func (b *frameBuilder) release() { b.depth-- }

// plainSpec returns the interned spec of a paint with no shader, no color filter and a blend that the blend unit does:
// the zero spec, found without hashing it. Most paints are such a color, and a spec is about 130 floats, which the map
// of intern hashes one by one (slow in wasm: in a game's frame in Chromium the hashing was 7% of the main thread).
func (b *frameBuilder) plainSpec() *gpu.PaintSpec {
	if b.zeroSpec == nil {
		b.zeroSpec = b.intern(&gpu.PaintSpec{})
	}
	return b.zeroSpec
}

// intern returns the one PaintSpec that equals sp.
func (b *frameBuilder) intern(sp *gpu.PaintSpec) *gpu.PaintSpec {
	// The commands of a run share a paint: comparing with the last spec is cheaper than hashing its floats (step 77.2).
	if b.lastSpec != nil && *b.lastSpec == *sp {
		return b.lastSpec
	}
	if p, ok := b.specs[*sp]; ok {
		b.lastSpec = p
		return p
	}
	if b.specs == nil {
		b.specs = map[gpu.PaintSpec]*gpu.PaintSpec{}
	}
	p := new(gpu.PaintSpec)
	*p = *sp
	b.specs[*p] = p
	b.lastSpec = p
	return p
}

// target is the rectangle of the surface that is being drawn into: the part that the frame draws again, or the
// innermost layer.
func (b *frameBuilder) target() image.Rectangle {
	if n := len(b.layers); n > 0 {
		return b.layers[n-1].rect
	}
	return b.part
}

// room is the rectangle that a layer may take: the whole surface, or the innermost layer.
func (b *frameBuilder) room() image.Rectangle {
	if len(b.layers) > 0 {
		return b.target()
	}
	return image.Rect(0, 0, b.w, b.h)
}

// startPart makes the frame draw only a part of the surface, whose pixels are those of the frame before it: the part is filled
// with the background first, as a clear does for a whole frame.
func (b *frameBuilder) startPart(part image.Rectangle, bg ui.Color) error {
	b.part = part
	surface := gpu.Clip{Bounds: ui.NewRectFromLTWH(0, 0, float64(b.w), float64(b.h))}
	fill := func(c ui.Color, mode ui.BlendMode) error {
		_, err := b.draw(gpu.Command{Kind: gpu.CommandDraw, Op: ui.OpDrawColor{Color: c, BlendMode: mode}, Transform: *ui.NewMatrix4Identity(), Clip: surface})
		return err
	}
	if bg.A < 1 {
		return fill(ui.NewColor(0xFFFFFFFF), ui.BlendModeDstOut)
	}
	return fill(bg, ui.BlendModeSrcOver)
}

// startBoxes starts a frame that draws the boxes of part only: each is filled with the background as startPart fills a part.
func (b *frameBuilder) startBoxes(boxes []image.Rectangle, bg ui.Color) error {
	b.part = boxes[0]
	for _, r := range boxes[1:] {
		b.part = b.part.Union(r)
	}
	b.boxes = append(b.boxes[:0], boxes...)
	for _, r := range boxes {
		c := gpu.Clip{Bounds: rectOf(r)}
		op := ui.OpDrawColor{Color: bg, BlendMode: ui.BlendModeSrcOver}
		if bg.A < 1 {
			op = ui.OpDrawColor{Color: ui.NewColor(0xFFFFFFFF), BlendMode: ui.BlendModeDstOut}
		}
		if _, err := b.draw(gpu.Command{Kind: gpu.CommandDraw, Op: op, Transform: *ui.NewMatrix4Identity(), Clip: c}); err != nil {
			return err
		}
	}
	return nil
}

// drawInBoxes draws a command cut to each box it reaches, and says whether it drew in one.
func (b *frameBuilder) drawInBoxes(c gpu.Command) (bool, error) {
	any := false
	for _, r := range b.boxes {
		box := rectOf(r)
		if !c.Clip.Bounds.Overlaps(box) {
			continue
		}
		cut := c
		cut.Clip = gpu.Clip{Bounds: c.Clip.Bounds.Intersect(box), Shapes: c.Clip.Shapes}
		drawn, err := b.draw(cut)
		if err != nil {
			return any, err
		}
		any = any || drawn
	}
	return any, nil
}

// items returns the number of items of the pipeline.
func (b *frameBuilder) items(p pipeKind) int { return len(b.data[p]) / itemFloats[p] }

// unsupported is called for a feature the renderer cannot draw. In strict mode it returns
// GPUNotImplemented; when skipping it records the feature and returns nil and the caller
// leaves the command out.
func (b *frameBuilder) unsupported(what string) error {
	if !b.skip {
		return errors.New(tagGPUNotImplemented, "the GPU renderer cannot draw this yet", "feature", what)
	}
	b.leftOut(what)
	return nil
}

// atlasFull is called for a shape that the coverage atlas has no room for in this frame: the
// shape is left out and counted, in every mode. A frame never fails for it: the app would stop
// (SPEC §9.1, "General paths").
func (b *frameBuilder) atlasFull() {
	b.stats.AtlasFull++
	b.leftOut(gpu.FeatureAtlasFull)
}

// leftOut records the reason of a command that is left out, once.
func (b *frameBuilder) leftOut(what string) {
	if !b.reasons[what] {
		if b.reasons == nil {
			b.reasons = map[string]bool{}
		}
		b.reasons[what] = true
		b.stats.Unsupported = append(b.stats.Unsupported, what)
	}
}

// command adds one command of the draw list. It does not keep c.
func (b *frameBuilder) command(c *gpu.Command) error {
	switch c.Kind {
	case gpu.CommandBeginLayer:
		if b.skipping > 0 {
			b.skipping++
			return nil
		}
		if b.culled > 0 {
			b.culled++
			return nil
		}
		if len(b.boxes) > 1 && len(b.layers) == 0 {
			b.boxesFailed = true
		}
		return b.beginLayer(*c)
	case gpu.CommandEndLayer:
		switch {
		case b.skipping > 0:
			b.skipping--
		case b.culled > 0:
			b.culled--
		default:
			return b.endLayer()
		}
		return nil
	}
	b.stats.Commands++
	switch {
	case b.skipping > 0:
		b.stats.Skipped++
		return nil
	case b.culled > 0:
		b.stats.Drawn++
		return nil
	}
	var drawn bool
	var err error
	switch {
	case len(b.boxes) > 1 && len(b.layers) == 0:
		drawn, err = b.drawInBoxes(*c)
	case c.Ink != nil && !gpu.HasPerspective(&c.Transform):
		// A glyph of a paragraph, as draw draws it, without a copy of the command (step 73.4).
		drawn, err = b.drawGlyph(c)
	default:
		drawn, err = b.draw(*c)
	}
	if err != nil {
		return err
	}
	if drawn {
		b.stats.Drawn++
	} else {
		b.stats.Skipped++
	}
	return nil
}

// drawGlyph is draw for a glyph that the text engine shares, under a transform without a
// perspective. The pixels of the clip are worked out once for the glyphs of a paragraph, which
// share it.
func (b *frameBuilder) drawGlyph(c *gpu.Command) (bool, error) {
	if c.Clip.IsEmpty() {
		return true, nil
	}
	if !c.Clip.IsRect() {
		return b.draw(*c)
	}
	target := b.target()
	if !b.glyphClip.ok || b.glyphClip.bounds != c.Clip.Bounds || b.glyphClip.target != target {
		b.glyphClip = glyphClip{ok: true, bounds: c.Clip.Bounds, target: target, outer: gpu.PixelRect(c.Clip.Bounds).Intersect(target)}
	}
	if b.glyphClip.outer.Empty() {
		return true, nil
	}
	return b.glyph(c, b.glyphClip.outer)
}

// glyphClip is the clip of the last glyph that drawGlyph drew, and its pixels in the target.
type glyphClip struct {
	ok            bool
	bounds        ui.Rect
	target, outer image.Rectangle
}

// draw makes the instances of a drawing command. It reports whether the command was drawn,
// or at least needed no drawing; false means it is unsupported and was skipped.
func (b *frameBuilder) draw(c gpu.Command) (bool, error) {
	if c.Clip.IsEmpty() {
		return true, nil
	}
	if gpu.HasPerspective(&c.Transform) {
		// The atlases are keyed by a linear transform: the shape is drawn with the affine map that agrees with the
		// projective one at its center (SPEC §9.12).
		t, ok := gpu.AffinePerspective(c.Op, &c.Transform)
		if !ok {
			return false, b.unsupported("perspective transform")
		}
		c.Transform = t
	}
	// A layer that blurs a shape reaches past the surface, and what is drawn into it does too.
	outer := gpu.PixelRect(c.Clip.Bounds).Intersect(b.target())
	if outer.Empty() {
		return true, nil
	}
	if c.Ink != nil && c.Clip.IsRect() {
		return b.glyph(&c, outer)
	}
	// Culling (SPEC §9.3): a command that leaves the clip untouched is done before its paint is
	// read, its geometry hashed, its clip mask made or the atlas asked.
	isTexture := c.Kind == gpu.CommandTexture
	if !isTexture && gpu.OutsideClip(c.Op, &c.Transform, outer) {
		b.stats.Culled++
		return true, nil
	}
	var hasImageFilter, hasMaskFilter bool
	if !isTexture {
		hasImageFilter, hasMaskFilter = gpu.PaintFilters(c.Op)
	}
	if hasImageFilter {
		if q, with := gpu.PaintAccess(c.Op); q != nil {
			return b.filteredDraw(c, q, with)
		}
	}
	sc := b.context(c, outer)
	defer b.release()
	cb := c.Clip.Bounds
	sc.clip = [4]float32{float32(cb.Left), float32(cb.Top), float32(cb.Right), float32(cb.Bottom)}
	if !c.Clip.IsRect() {
		mask, empty, err := b.res.clipMask(c.Clip, b.w, b.h)
		if err != nil {
			return false, err
		}
		if empty {
			return true, nil
		}
		sc.mask = mask
	}

	if hasMaskFilter {
		if q, with := gpu.PaintAccess(c.Op); q != nil {
			if handled, ok, err := sc.maskFiltered(q, with); handled {
				return ok, err
			}
		}
	}

	if isTexture {
		return sc.texture(c.Layer.(*ui.TextureLayer))
	}
	var (
		ok  bool
		err error
	)
	switch v := c.Op.(type) {
	case ui.OpDrawShadow:
		ok, err = sc.shadow(v)
	case ui.OpDrawRect:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string { return e.RRect(v.Rect, [4]ui.Radius{}, &v.Paint) })
	case ui.OpDrawRRect:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string {
			return e.RRect(gpu.RectOfRRect(v.RRect), gpu.RadiiOfRRect(v.RRect), &v.Paint)
		})
	case ui.OpDrawOval:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string { return e.RRect(v.Rect, gpu.OvalRadii(v.Rect), &v.Paint) })
	case ui.OpDrawCircle:
		r := ui.NewRectFromCircle(v.Center, v.Radius)
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string { return e.RRect(r, gpu.OvalRadii(r), &v.Paint) })
	case ui.OpDrawDRRect:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string { return e.DRRect(v.Outer, v.Inner, &v.Paint) })
	case ui.OpDrawRSuperellipse:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string { return e.Superellipse(v.RSuperellipse, &v.Paint) })
	case ui.OpDrawLine:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string {
			return e.Segments([]ui.Offset{v.P1, v.P2}, &v.Paint, true, ui.PointModeLines)
		})
	case ui.OpDrawPoints:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string { return e.Segments(v.Points, &v.Paint, false, v.Mode) })
	case ui.OpDrawPath, ui.OpDrawArc:
		var p ui.Paint
		gpu.CopyPaintOf(c.Op, &p)
		ok, err = sc.pathMask(c.Op, &p)
	case ui.OpDrawColor:
		fill := ui.NewPaint()
		fill.SetColor(v.Color)
		fill.SetBlendMode(v.BlendMode)
		ok, err = sc.shape(fill, func(e *gpu.ShapeEncoder) string { e.Fill(); return "" })
	case ui.OpDrawPaint:
		ok, err = sc.shape(&v.Paint, func(e *gpu.ShapeEncoder) string { e.Fill(); return "" })
	case ui.OpDrawImage:
		w, h := float64(v.Image.Width()), float64(v.Image.Height())
		ok, err = sc.imageRect(v.Image, ui.NewRectFromLTWH(0, 0, w, h), ui.NewRectFromLTWH(v.Offset.Dx, v.Offset.Dy, w, h), &v.Paint)
	case ui.OpDrawImageRect:
		ok, err = sc.imageRect(v.Image, v.Src, v.Dst, &v.Paint)
	case ui.OpDrawImageNine:
		ok, err = sc.imageNine(v)
	case ui.OpDrawAtlas:
		ok, err = sc.imageAtlas(v)
	case ui.OpDrawVertices:
		ok, err = sc.vertices(v)
	default:
		return false, b.unsupported("operation " + fmt.Sprintf("%T", c.Op))
	}
	return ok, err
}

// glyph draws a glyph that the text engine shares, under a clip that is a rectangle: what draw and pathMask do for a path with a plain
// color, without reading its paint and its outline.
func (b *frameBuilder) glyph(c *gpu.Command, outer image.Rectangle) (bool, error) {
	if gpu.OutsideClipCommand(c, outer) {
		b.stats.Culled++
		return true, nil
	}
	tiles, err := b.res.masks.Glyph(c.Ink, &c.Transform, outer)
	if err != nil {
		if appErr, ok := errors.FromError(err); ok && appErr.Tag == TagAtlasFull {
			b.atlasFull()
			return false, nil
		}
		return false, err
	}
	blend, _ := gpu.FixedBlendOf(ui.BlendModeSrcOver)
	key := callKey{pipe: pipeMask, blend: blend, scissor: outer, spec: b.plainSpec()}
	col, cb := c.Ink.Color, &c.Clip.Bounds
	for _, t := range tiles {
		if t.X0 >= outer.Max.X || t.X1 <= outer.Min.X || t.Y0 >= outer.Max.Y || t.Y1 <= outer.Min.Y {
			continue
		}
		in := [16]float32{
			float32(t.X0), float32(t.Y0), float32(t.X1), float32(t.Y1), float32(t.AX), float32(t.AY), 0, 0,
			col.R * col.A, col.G * col.A, col.B * col.A, col.A,
			float32(cb.Left), float32(cb.Top), float32(cb.Right), float32(cb.Bottom),
		}
		key.page = t.Page
		b.add(key, in[:], image.Rect(t.X0, t.Y0, t.X1, t.Y1))
	}
	return true, nil
}

// shapeContext is a drawing command being turned into primitives.
type shapeContext struct {
	b *frameBuilder
	c gpu.Command
	t gpu.Affine2D
	// outer is the pixels the clip reaches, clip its rectangle with fractional edges, and mask
	// the coverage of its shapes (nil when the clip is a rectangle). outer is cut to the part of the
	// surface that the frame draws, and is the scissor; geom is not, and is what the geometry of a
	// draw is cut to, so that a draw in a frame that draws a part makes the quads of the same draw in
	// a whole frame, and the pixels that the driver interpolates are the same (as gles has it, step
	// 77.2; step 83.4 found a pixel a level away on WebGPU in Chromium and Firefox, next to the edge of
	// a part).
	outer image.Rectangle
	geom  image.Rectangle
	clip  [4]float32
	mask  *clipMask
}

// paintInfo is what a paint gives the pipelines.
type paintInfo struct {
	blend gpu.FixedBlend
	color [4]float32 // premultiplied; for an image or a shader, its alpha in all four components
	aa    bool
	spec  *gpu.PaintSpec
}

// paintStatus says what to do with a paint.
type paintStatus int

const (
	paintDraw        paintStatus = iota // draw with the info
	paintNothing                        // the paint draws nothing: the command is done
	paintUnsupported                    // the command is skipped, or failed with the error
)

// paint reads the parts of a paint that the pipelines draw.
func (s *shapeContext) paint(p *ui.Paint, useShader bool) (info paintInfo, status paintStatus, err error) {
	return s.paintWith(p, useShader, s.t)
}

// paintWith reads a paint. With useShader false the paint's shader does not apply (images);
// toDevice is the transform the shader is set under. For paintUnsupported, unsupported has been
// called, and err is its result.
func (s *shapeContext) paintWith(p *ui.Paint, useShader bool, toDevice gpu.Affine2D) (info paintInfo, status paintStatus, err error) {
	mode := p.BlendMode()
	if mode == ui.BlendModeDst {
		return info, paintNothing, nil
	}
	var sp gpu.PaintSpec
	sp.SetColorFilter(p.ColorFilter(), p.InvertColors())
	info.aa = p.IsAntiAlias()
	if !s.b.setBlend(&info, &sp, mode) {
		return info, paintUnsupported, s.b.unsupported("blend mode " + mode.String())
	}
	col := p.Color()
	plain := p.ColorFilter() == nil && !p.InvertColors() && sp.ReadBlend == 0
	if sh := p.Shader(); useShader && sh != nil {
		plain = false
		if status, err := s.shaderSpec(&sp, sh, toDevice); status != paintDraw {
			return info, status, err
		}
		a := float32(col.Alpha()) / 255
		info.color = [4]float32{a, a, a, a}
	} else if !useShader {
		a := float32(col.Alpha()) / 255
		info.color = [4]float32{a, a, a, a}
	} else {
		a := col.A
		info.color = [4]float32{col.R * a, col.G * a, col.B * a, a}
	}
	if plain {
		info.spec = s.b.plainSpec()
	} else {
		info.spec = s.b.intern(&sp)
	}
	return info, paintDraw, nil
}

// setBlend sets how a blend mode is drawn into the paint info and spec: through the blend unit
// if it can, else through the shader that reads the pixels under the draw. False says that the
// mode is not known.
func (b *frameBuilder) setBlend(info *paintInfo, sp *gpu.PaintSpec, mode ui.BlendMode) bool {
	if blend, ok := gpu.FixedBlendOf(mode); ok {
		info.blend = blend
		return true
	}
	idx, ok := gpu.BlendIndex(mode)
	if !ok {
		return false
	}
	info.blend = replaceBlend
	sp.ReadBlend = int32(idx + 1)
	return true
}

// shaderSpec fills the shader part of a spec for the shader sh under the transform that takes the
// shader's local space to the surface.
func (s *shapeContext) shaderSpec(sp *gpu.PaintSpec, sh ui.Shader, toDevice gpu.Affine2D) (paintStatus, error) {
	switch v := sh.(type) {
	case *ui.Gradient:
		r, what := sp.SetGradient(v, toDevice)
		return s.status(r, what)
	case *ui.ImageShader:
		img := v.Image()
		if img == nil || img.IsDisposed() {
			return paintUnsupported, errors.New(tagGPUImageDisposed, "the image was disposed, or is nil, and cannot be drawn")
		}
		r, err := sp.SetImageShader(v, toDevice, func(img *ui.Image) (any, int, error) {
			entry, err := s.b.res.imageTexture(img)
			if err != nil {
				return nil, 0, err
			}
			return entry.tex, entry.levels, nil
		})
		if err != nil {
			if appErr, isErr := errors.FromError(err); isErr && appErr.Tag == TagGPUImageTooLarge && s.b.skip {
				return paintUnsupported, s.b.unsupported("image larger than the textures of the device")
			}
			return paintUnsupported, err
		}
		return s.status(r, "")
	}
	return paintUnsupported, s.b.unsupported("paint shader")
}

// status turns the result of a spec into what the builder does with the paint.
func (s *shapeContext) status(r gpu.PaintResult, what string) (paintStatus, error) {
	switch r {
	case gpu.PaintNothing:
		return paintNothing, nil
	case gpu.PaintUnsupported:
		return paintUnsupported, s.b.unsupported(what)
	}
	return paintDraw, nil
}

// key makes the call key of a primitive of the pipeline. A draw that reads the pixels under it is
// its own call, and its scissor box is just the pixels it covers, so that only they are copied;
// false says that there is nothing to draw.
func (s *shapeContext) key(pipe pipeKind, info paintInfo, covers image.Rectangle) (callKey, bool) {
	k := callKey{pipe: pipe, blend: info.blend, scissor: s.outer, clip: s.mask, spec: info.spec}
	if info.spec.ReadBlend != 0 {
		r := covers.Intersect(s.outer)
		if r.Empty() {
			return k, false
		}
		k.scissor = r
		s.b.seq++
		k.seq = s.b.seq
	}
	return k, true
}

// shape draws what draw makes with the paint's color and blend. A shape with no analytic
// form is drawn from the coverage atlas.
func (s *shapeContext) shape(p *ui.Paint, draw func(e *gpu.ShapeEncoder) (needsMask string)) (bool, error) {
	info, status, err := s.paint(p, true)
	if status != paintDraw {
		return status == paintNothing, err
	}
	enc := &gpu.ShapeEncoder{
		Transform: &s.c.Transform, T: s.t, Outer: s.geom, Clip: s.clip, ClipBounds: s.c.Clip.Bounds,
		Paint: gpu.ShapePaint{Color: info.color, Antialias: info.aa},
	}
	enc.Emit = func(in *gpu.ShapeInstance, covers image.Rectangle) {
		if key, ok := s.key(pipeShape, info, covers); ok {
			s.b.add(key, in[:], covers)
		}
	}
	if what := draw(enc); what != "" {
		var p ui.Paint
		if gpu.CopyPaintOf(s.c.Op, &p) {
			if _, isShape := gpu.ShapeOf(s.c.Op); isShape {
				return s.pathMask(s.c.Op, &p)
			}
		}
		return false, s.b.unsupported(what)
	}
	return true, nil
}

// add appends an item that covers the pixels covers.
func (b *frameBuilder) add(key callKey, floats []float32, covers image.Rectangle) {
	b.addItems(key, floats, 1, covers)
}

// maxLookBack is how many draw calls an item may pass to join one of the same state.
const maxLookBack = 6

// addItems appends count items, whose floats are given, which cover the pixels covers. They join the last draw call of the same state
// that they can: an item may be drawn before the calls after it, as long as it overlaps none of them. A list whose rows have a picture
// and a text is then two draw calls, not two for each row.
func (b *frameBuilder) addItems(key callKey, floats []float32, count int, covers image.Rectangle) {
	first := b.items(key.pipe)
	b.data[key.pipe] = append(b.data[key.pipe], floats...)
	covers = covers.Inset(-1).Intersect(key.scissor)
	if key.seq == 0 && key.op == opDraw {
		far := maxLookBack
		if b.keepOrder {
			far = 1
		}
		for i := len(b.calls) - 1; i >= 0 && i >= len(b.calls)-far; i-- {
			c := &b.calls[i]
			if c.op != opDraw || c.seq != 0 {
				break
			}
			// The items of a call are side by side in the data of its pipeline.
			if c.pipe == key.pipe && c.first+c.count == first && c.callKey == key {
				c.count += count
				c.rect = c.rect.Union(covers)
				return
			}
			if c.rect.Overlaps(covers) {
				break
			}
		}
	}
	b.calls = append(b.calls, drawCall{callKey: key, first: first, count: count, rect: covers})
}

// blendState is the blend equation of a fixed blend.
func blendState(b gpu.FixedBlend) BlendState {
	factor := func(f gpu.BlendFactor) BlendFactor {
		switch f {
		case gpu.BlendFactorZero:
			return BlendZero
		case gpu.BlendFactorOneMinusSrcAlpha:
			return BlendOneMinusSrcAlpha
		case gpu.BlendFactorOneMinusDstAlpha:
			return BlendOneMinusDstAlpha
		}
		return BlendOne
	}
	return BlendState{Enabled: true, SrcFactor: factor(b.Src), DstFactor: factor(b.Dst)}
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagGPUImageDisposed  = "GPUImageDisposed"
	tagGPUNotImplemented = "GPUNotImplemented"
)
