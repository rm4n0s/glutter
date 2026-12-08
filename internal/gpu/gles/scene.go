package gles

import (
	"image"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// drawScene draws the scene into the framebuffer that is bound, which is w x h
// pixels, over what is there. It flattens the scene, turns the commands into the
// frame's instances and vertices (failing before anything is drawn if one is
// unsupported, unless the renderer skips them), and draws the calls in order.
// Only part of the surface is drawn: when it is not the whole surface, the
// framebuffer holds the frame before, and the part is filled with the background
// first.
func (r *Renderer) drawScene(scene *ui.Scene, w, h int, useCache bool, part image.Rectangle) error {
	_, err := r.drawSceneWith(scene, w, h, sceneDraw{useCache: useCache, part: part})
	return err
}

// sceneDraw is what a frame draws of its scene.
type sceneDraw struct {
	// useCache lets the raster cache draw the layers it keeps.
	useCache bool
	// part is the part of the surface to draw; fill fills it with the background even when it is the whole surface (which is
	// otherwise cleared before).
	part image.Rectangle
	fill bool
	// boxes, when there are more than one, are the rectangles of part that a frame that scrolled draws (step 73.2).
	boxes []image.Rectangle
	// kept keeps the commands of the pictures between the frames of a surface (gpu.KeptCommands); nil flattens each.
	kept *gpu.KeptCommands
	// move, when set, moves the pixels of the last frame (a scroll): it runs after the frame is built and before it is drawn.
	// damage is what the frame then changes, for the compositor.
	move   func() error
	damage []image.Rectangle
}

// drawSceneWith is drawScene with the kept commands and the boxes of a scroll, and says whether the pixels of the last frame were
// moved. A frame of boxes with a layer at the top level (which cannot be cut to boxes) is built again, without moving the pixels,
// for the whole surface.
func (r *Renderer) drawSceneWith(scene *ui.Scene, w, h int, sd sceneDraw) (bool, error) {
	r.last = FrameStats{}
	if scene == nil {
		return false, nil
	}
	if r.res == nil {
		res, err := newResources(r.ctx.dev, r.ctx.gl)
		if err != nil {
			return false, err
		}
		r.res = res
	}
	r.res.beginFrame()
	defer r.res.endFrame()
	tiles0, clips0, images0, asks0 := r.res.masks.Rasterized, r.res.clipMasksBuilt, r.res.imagesUploaded, r.res.masks.Requests
	b := &r.builder
	cache, err := r.buildScene(scene, w, h, sd)
	if err == nil && b.boxesFailed {
		sd = sceneDraw{useCache: true, part: image.Rect(0, 0, w, h), fill: true, kept: sd.kept}
		cache, err = r.buildScene(scene, w, h, sd)
	}
	if err != nil {
		return false, err
	}
	if sd.kept != nil {
		b.stats.PicturesMoved = sd.kept.Reused
	}
	b.stats.Instances = b.frame.items(pipeShape) + b.frame.items(pipeMask) + b.frame.items(pipeImage) + b.frame.items(pipeLayer)
	b.stats.Vertices = b.frame.items(pipeVertices)
	for _, c := range b.frame.calls {
		if c.op != opBeginLayer {
			b.stats.Batches++
		}
	}
	b.stats.TilesRasterized = r.res.masks.Rasterized - tiles0
	b.stats.AtlasRequests = r.res.masks.Requests - asks0
	b.stats.ClipMasksBuilt = r.res.clipMasksBuilt - clips0
	b.stats.ImagesUploaded = r.res.imagesUploaded - images0
	if sd.move != nil {
		if err := sd.move(); err != nil {
			return false, err
		}
		b.stats.Scrolled = true
	}
	r.last = b.stats
	if err := r.drawFrame(&b.frame, w, h); err != nil {
		return false, err
	}
	if cache != nil {
		cache.EndFrame(r.ctx.dev.ReleaseFramebuffer)
	}
	return sd.move != nil, nil
}

// buildScene flattens the scene into the frame builder's frame, and returns the raster cache when the frame uses it.
func (r *Renderer) buildScene(scene *ui.Scene, w, h int, sd sceneDraw) (*layerCache, error) {
	fo := gpu.FlattenOpts{Bounds: ui.NewRectFromLTWH(0, 0, float64(w), float64(h)), Part: rectOf(sd.part), Kept: sd.kept}
	b := &r.builder
	b.reset(w, h, r.skip, r.res)
	b.gpuDev, b.textures, b.log = r.gpuDev, r.textures, r.log
	b.frame.keepOrder = r.keepOrder
	switch {
	case len(sd.boxes) > 1:
		if err := b.startBoxes(sd.boxes, r.bg); err != nil {
			return nil, err
		}
		fo.Boxes = make([]ui.Rect, len(sd.boxes))
		for i, rc := range sd.boxes {
			fo.Boxes[i] = rectOf(rc)
		}
	case sd.fill || sd.part != image.Rect(0, 0, w, h):
		if err := b.startPart(sd.part, r.bg); err != nil {
			return nil, err
		}
	}
	var cache *layerCache
	if sd.useCache && r.cache != nil {
		cache = r.cache
		b.cache = cache
		cache.BeginFrame(scene.Root())
		fo.Boundary = cache.Boundary
		fo.Retained = b.retained
	}
	if err := gpu.FlattenFunc(scene, b.command, fo); err != nil {
		return nil, err
	}
	return cache, nil
}

// vec4s is the number of vec4 attributes of each instanced pipeline.
var vec4s = [numPipelines]int{pipeShape: 12, pipeMask: 4, pipeImage: 8, pipeLayer: 3}

// setupVAO describes the attributes of a pipeline in its vertex array.
func (r *Renderer) setupVAO(p pipeline) uint32 {
	gl := r.ctx.gl
	return r.ctx.dev.VertexArray(programNames[p], func(uint32) {
		if p == pipeVertices {
			gl.enableVertexAttribArray(0)
			gl.enableVertexAttribArray(1)
			gl.enableVertexAttribArray(2)
			return
		}
		for i := uint32(0); i < uint32(vec4s[p]); i++ {
			gl.enableVertexAttribArray(i)
			gl.vertexAttribDivisor(i, 1)
		}
	})
}

// renderTarget is what is drawn into: the framebuffer that was bound when the
// frame started, or a layer's.
type renderTarget struct {
	fb   *Framebuffer // nil for the framebuffer that was bound at the start
	rect image.Rectangle
}

// dstGranule rounds up the size of the textures that hold a copy of the pixels
// under a draw, so that the pool does not fill with sizes.
const dstGranule = 64

// drawer is the state of drawing a frame's calls.
type drawer struct {
	r    *Renderer
	f    *frame
	bufs [numPipelines]*Buffer
	base uint32 // the framebuffer bound when the frame started
	cur  renderTarget
	open []renderTarget // the layers being drawn, outermost first, under cur

	// gen changes with the target, whose size and origin the programs hold.
	gen      int
	progGen  [numPipelines]int
	progInit [numPipelines]bool
	progs    [numPipelines]*Program
	lastSpec [numPipelines]*paintSpec
	current  pipeline
}

// drawFrame uploads the data of each pipeline once and issues the draw calls.
func (r *Renderer) drawFrame(f *frame, w, h int) error {
	if len(f.calls) == 0 {
		return nil
	}
	d := r.ctx.dev
	dr := &drawer{r: r, f: f, base: d.state.framebuffer, current: -1}
	dr.cur = renderTarget{rect: image.Rect(0, 0, w, h)}
	dr.gen = 1
	defer func() {
		for _, t := range append(dr.open, dr.cur) {
			if t.fb != nil {
				d.ReleaseFramebuffer(t.fb)
			}
		}
		d.bindFramebufferID(dr.base)
		d.SetScissor(false, 0, 0, 0, 0)
	}()
	for p := pipeline(0); p < numPipelines; p++ {
		if len(f.data[p]) == 0 {
			continue
		}
		buf, err := d.AcquireBuffer(glArrayBuffer, len(f.data[p])*4)
		if err != nil {
			return err
		}
		defer d.ReleaseBuffer(buf)
		if err := d.UploadBuffer(buf, floatBytes(f.data[p])); err != nil {
			return err
		}
		dr.bufs[p] = buf
	}
	d.Viewport(0, 0, w, h)
	d.SetBlend(true)
	d.BlendEquation(glFuncAdd)
	d.ColorMask(true, true, true, true)
	for i := range f.calls {
		if err := dr.call(&f.calls[i]); err != nil {
			return err
		}
	}
	return d.checkFrame("draw frame")
}

// enter makes the target the one drawn into.
func (dr *drawer) enter(t renderTarget) {
	d := dr.r.ctx.dev
	dr.cur = t
	if t.fb != nil {
		d.BindFramebuffer(t.fb)
	} else {
		d.bindFramebufferID(dr.base)
	}
	d.Viewport(0, 0, t.rect.Dx(), t.rect.Dy())
	dr.gen++
}

// call runs one draw call.
func (dr *drawer) call(c *drawCall) error {
	d := dr.r.ctx.dev
	gl := dr.r.ctx.gl
	var layer renderTarget
	var filtered *Framebuffer
	switch c.op {
	case opBeginLayer:
		return dr.beginLayer(c)
	case opDrawCached:
		layer = renderTarget{fb: c.cache.Tex, rect: c.cache.Rect}
	case opComposite:
		layer = dr.cur
		if c.count == 0 || c.keep == nil || !dr.r.cache.Put(c.keep.layer, c.keep.key, layer.fb, d.ReleaseFramebuffer) {
			defer d.ReleaseFramebuffer(layer.fb)
		}
		if c.count != 0 && c.eff != nil && len(c.eff.passes) > 0 {
			var err error
			filtered, err = dr.runPasses(layer.fb.Texture(), layer.rect.Dx(), layer.rect.Dy(), [2]int{layer.rect.Min.X, layer.rect.Min.Y}, c.eff.passes, nil)
			if err != nil {
				return err
			}
			defer d.ReleaseFramebuffer(filtered)
		}
		dr.enter(dr.open[len(dr.open)-1])
		dr.open = dr.open[:len(dr.open)-1]
		if c.count == 0 {
			return nil
		}
	}

	prog := dr.progs[c.pipe]
	if prog == nil {
		var err error
		if prog, err = d.Program(programNames[c.pipe]); err != nil {
			return err
		}
		dr.progs[c.pipe] = prog
	}
	if c.pipe != dr.current {
		d.BindVertexArray(dr.r.setupVAO(c.pipe))
		d.BindArrayBuffer(dr.bufs[c.pipe])
		d.UseProgram(prog)
		dr.current = c.pipe
	}
	if !dr.progInit[c.pipe] {
		dr.progInit[c.pipe] = true
		prog.SetInt("uAtlas", 0)
		prog.SetInt("uImage", 0)
		prog.SetInt("uLayer", 0)
		prog.SetInt("uLayerOwn", 4)
		prog.SetInt("uClipMask", 1)
		prog.SetInt("uPaintImage", 2)
		prog.SetInt("uDst", 3)
	}
	t := dr.cur
	if dr.progGen[c.pipe] != dr.gen {
		dr.progGen[c.pipe] = dr.gen
		prog.SetVec2("uSurface", float32(t.rect.Dx()), float32(t.rect.Dy()))
		prog.SetVec2("uOrigin", float32(t.rect.Min.X), float32(t.rect.Min.Y))
	}
	// Making the copy's texture binds it to unit 0, so it comes before the
	// textures of the draw are bound.
	if c.spec != nil && c.spec.ReadBlend != 0 {
		if err := dr.copyDestination(prog, c); err != nil {
			return err
		}
	}
	if c.op == opComposite || c.op == opDrawCached {
		src := layer.fb.Texture()
		if filtered != nil {
			src = filtered.Texture()
		}
		d.BindTexture(0, src)
		maskStyle, drawnOnly := int32(-1), int32(0)
		if c.eff != nil {
			maskStyle, drawnOnly = c.eff.mask, b2i(c.eff.drawnOnly)
			if maskStyle > 0 {
				d.BindTexture(4, layer.fb.Texture())
			}
		}
		prog.SetInt("uMaskStyle", maskStyle)
		prog.SetInt("uDrawnOnly", drawnOnly)
		prog.SetVec4("uLayerRect", float32(layer.rect.Min.X), float32(layer.rect.Min.Y), float32(layer.rect.Dx()), float32(layer.rect.Dy()))
	} else if c.tex != nil {
		d.BindTexture(0, c.tex)
	}
	if c.clip != nil {
		d.BindTexture(1, c.clip.tex)
		prog.SetVec4("uClipMaskRect", float32(c.clip.x), float32(c.clip.y), float32(c.clip.w), float32(c.clip.h))
	} else {
		d.BindTexture(1, dr.r.res.white)
		prog.SetVec4("uClipMaskRect", 0, 0, 0, 0)
	}
	if c.spec != nil && c.spec != dr.lastSpec[c.pipe] {
		dr.lastSpec[c.pipe] = c.spec
		applySpec(prog, c.spec)
	}
	if c.spec != nil && c.spec.Image != nil {
		d.BindTexture(2, c.spec.Image.(*Texture))
	}
	// The scissor box counts from the bottom left of the target.
	sx, sy, sw, sh := c.scissor[0], c.scissor[1], c.scissor[2], c.scissor[3]
	d.SetScissor(true, sx-t.rect.Min.X, t.rect.Dy()-(sy-t.rect.Min.Y)-sh, sw, sh)
	d.BlendFunc(c.blend.srcRGB, c.blend.dstRGB, c.blend.srcA, c.blend.dstA)
	stride := int32(itemFloats[c.pipe] * 4)
	base := c.first * int(stride)
	if c.pipe == pipeVertices {
		prog.SetVec4("uPaint", c.paint[0], c.paint[1], c.paint[2], c.paint[3])
		prog.SetInt("uMode", c.mode)
		prog.SetInt("uHasColors", b2i(c.hasColors))
		prog.SetInt("uAtTexture", b2i(c.atTexture))
		prog.SetVec4("uClip", c.clipRect[0], c.clipRect[1], c.clipRect[2], c.clipRect[3])
		gl.vertexAttribPointer(0, 2, glFloat, false, stride, base)
		gl.vertexAttribPointer(1, 4, glFloat, false, stride, base+8)
		gl.vertexAttribPointer(2, 2, glFloat, false, stride, base+24)
		gl.drawArrays(glTriangles, 0, int32(c.count))
		return nil
	}
	for i := 0; i < vec4s[c.pipe]; i++ {
		gl.vertexAttribPointer(uint32(i), 4, glFloat, false, stride, base+i*16)
	}
	gl.drawArraysInstanced(glTriangleStrip, 0, 4, int32(c.count))
	return nil
}

// beginLayer starts drawing into a new layer, cleared, or for a backdrop filter a
// filtered copy of the pixels under it.
func (dr *drawer) beginLayer(c *drawCall) error {
	d := dr.r.ctx.dev
	gl := dr.r.ctx.gl
	w, h := c.rect.Dx(), c.rect.Dy()
	var backdrop *Texture
	src := c.rect
	if c.eff != nil && c.eff.backdrop {
		// The copy is of the framebuffer that is bound now: the layer's parent. It is of the
		// pixels under the layer, unless the filter reads them from elsewhere.
		if !c.eff.src.Empty() {
			src = c.eff.src
		}
		t := dr.cur
		sw, sh := src.Dx(), src.Dy()
		tex, err := d.AcquireTexture(sw, sh, TextureFormatRGBA8)
		if err != nil {
			return err
		}
		defer d.ReleaseTexture(tex)
		if err := d.CopyFramebuffer(0, tex, src.Min.X-t.rect.Min.X, t.rect.Dy()-(src.Min.Y-t.rect.Min.Y)-sh, sw, sh); err != nil {
			return err
		}
		backdrop = tex
	}
	fb, err := d.AcquireFramebuffer(w, h, false)
	if err != nil {
		return err
	}
	dr.open = append(dr.open, dr.cur)
	if backdrop != nil {
		if _, err := dr.runPasses(backdrop, src.Dx(), src.Dy(), [2]int{src.Min.X, src.Min.Y}, c.eff.passes, fb); err != nil {
			return err
		}
		dr.enter(renderTarget{fb: fb, rect: c.rect})
		return nil
	}
	dr.enter(renderTarget{fb: fb, rect: c.rect})
	d.SetScissor(false, 0, 0, 0, 0)
	d.ColorMask(true, true, true, true)
	d.ClearColor(0, 0, 0, 0)
	gl.clear(glColorBufferBit)
	return nil
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// copyDestination copies the pixels of the call's scissor box, which are the ones
// it draws over, to a texture on unit 3, for a shader that blends with them.
func (dr *drawer) copyDestination(prog *Program, c *drawCall) error {
	d := dr.r.ctx.dev
	t := dr.cur
	sx, sy, sw, sh := c.scissor[0], c.scissor[1], c.scissor[2], c.scissor[3]
	round := func(v int) int { return min((v+dstGranule-1)/dstGranule*dstGranule, d.caps.MaxTextureSize) }
	tex, err := d.AcquireTexture(round(sw), round(sh), TextureFormatRGBA8)
	if err != nil {
		return err
	}
	defer d.ReleaseTexture(tex)
	if err := d.CopyFramebuffer(3, tex, sx-t.rect.Min.X, t.rect.Dy()-(sy-t.rect.Min.Y)-sh, sw, sh); err != nil {
		return err
	}
	prog.SetVec4("uDstRect", float32(sx), float32(sy+sh-1), 0, 0)
	return nil
}

// applySpec sets the uniforms of a paint.
func applySpec(prog *Program, sp *paintSpec) {
	prog.SetInt("uShader", sp.Shader)
	prog.SetVec4("uShaderXf0", sp.XF[0], sp.XF[1], sp.XF[2], sp.XF[3])
	prog.SetVec2("uShaderXf1", sp.XF[4], sp.XF[5])
	prog.SetVec4("uShaderP0", sp.P0[0], sp.P0[1], sp.P0[2], sp.P0[3])
	prog.SetVec4("uShaderP1", sp.P1[0], sp.P1[1], sp.P1[2], sp.P1[3])
	prog.SetInt("uTileX", sp.Tile[0])
	prog.SetInt("uTileY", sp.Tile[1])
	prog.SetInt("uRampCount", sp.RampN)
	if sp.RampN > 0 {
		n := int(sp.RampN)
		colors := make([]float32, 0, n*4)
		for i := 0; i < n; i++ {
			colors = append(colors, sp.RampCol[i][:]...)
		}
		prog.SetVec4s("uRampColor", colors)
		prog.SetFloats("uRampPos", sp.RampPos[:n])
	}
	prog.SetVec4("uPaintImageInfo", sp.ImgInfo[0], sp.ImgInfo[1], sp.ImgInfo[2], sp.ImgInfo[3])
	prog.SetVec4("uConstColor", sp.ConstCol[0], sp.ConstCol[1], sp.ConstCol[2], sp.ConstCol[3])
	prog.SetInt("uDither", b2i(sp.Dither))
	prog.SetInt("uFilter", sp.Filter)
	prog.SetVec4("uFilterColor", sp.FilterCol[0], sp.FilterCol[1], sp.FilterCol[2], sp.FilterCol[3])
	prog.SetInt("uFilterMode", sp.FilterBlend)
	if sp.Filter == gpu.FilterMatrix {
		prog.SetVec4s("uFilterMatrix", sp.FilterMat[:])
	}
	prog.SetInt("uInvert", b2i(sp.Invert))
	prog.SetInt("uBlend", sp.ReadBlend-1)
}
