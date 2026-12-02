package gles

import (
	"fmt"
	"image"
	"math"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/ui"
)

// gpuEncoder is an encoder of the GPU device. GL is immediate: each method makes its GL calls at once,
// and Submit puts the context back as the 2D renderer expects it (SPEC §27.13).
type gpuEncoder struct {
	d    *GPUDevice
	pass *gpuPass
	// err is the first thing that failed (a framebuffer that is not complete); Submit returns it.
	err error
	// done are the functions that run from Poll after Submit: the reads and OnComplete, in order.
	done []func()
}

var _ explicit.Encoder = (*gpuEncoder)(nil)

// Begin implements explicit.Device. It fails with GLDeviceFrameOpen when the previous encoder was not
// submitted, and with GLDeviceClosed after Close.
func (d *GPUDevice) Begin() (explicit.Encoder, error) {
	if err := d.usable(); err != nil {
		return nil, err
	}
	if d.open != nil {
		return nil, errors.New(tagGLDeviceFrameOpen, "Begin was called before the encoder in progress was submitted")
	}
	d.st.forget()
	e := &gpuEncoder{d: d}
	d.open = e
	return e, nil
}

// BeginPass implements explicit.Encoder.
func (e *gpuEncoder) BeginPass(target explicit.Texture, load explicit.LoadOp, clear ui.Color) explicit.Pass {
	return e.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{
		Target: target, Load: load, Clear: [4]float64{float64(clear.R), float64(clear.G), float64(clear.B), float64(clear.A)},
	}}})
}

// fboKey is the attachments of a framebuffer: for each color attachment and for the depth attachment,
// the texture (the one that owns the GL object, never a view), its level and its layer.
type fboKey struct {
	colors [maxGPUColors]attachment
	depth  attachment
}

// attachment is one attachment of a framebuffer; a nil texture is none.
type attachment struct {
	tex          *gpuTexture
	level, layer int
}

// attachmentOf is the attachment of a texture or of a view of one.
func attachmentOf(t *gpuTexture) attachment {
	root := t
	if t.parent != nil {
		root = t.parent
	}
	return attachment{tex: root, level: t.base, layer: t.baseLayer}
}

// BeginRenderPass implements explicit.Encoder: it binds the framebuffer of the attachments (made the
// first time), sets the viewport and clears what the pass clears. A framebuffer that is not complete
// makes the pass draw nothing and Submit return GLDeviceFramebufferIncomplete.
func (e *gpuEncoder) BeginRenderPass(desc explicit.PassDesc) explicit.Pass {
	if e.pass != nil {
		panic(errors.New(tagGLDevicePassNotEnded, "BeginPass was called before the previous pass ended"))
	}
	d := e.d
	owned := true
	for _, c := range desc.Color {
		owned = owned && d.owns(c.Target) && (c.Resolve == nil || d.owns(c.Resolve))
	}
	if desc.Depth != nil {
		owned = owned && d.owns(desc.Depth.Target)
	}
	if !owned {
		panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "texture"))
	}
	d.limits.CheckPass(desc)
	d.limits.CheckTimestamps(d.features, desc.Timestamps)
	p := &gpuPass{e: e, desc: desc}
	e.pass = p
	if d.closed {
		p.broken = true
		return p
	}
	var key fboKey
	for i, c := range desc.Color {
		t := c.Target.(*gpuTexture)
		key.colors[i] = attachmentOf(t)
		p.size = image.Pt(t.desc.Width, t.desc.Height)
	}
	if desc.Depth != nil {
		t := desc.Depth.Target.(*gpuTexture)
		key.depth = attachmentOf(t)
		p.size = image.Pt(t.desc.Width, t.desc.Height)
	}
	fbo, err := d.framebuffer(key, len(desc.Color))
	if err != nil {
		if e.err == nil {
			e.err = err
		}
		p.broken = true
		return p
	}
	p.fbo = fbo
	d.bindFramebuffer(fbo)
	d.gl.viewport(0, 0, int32(p.size.X), int32(p.size.Y))
	p.clear()
	return p
}

// owns reports whether the texture was made by this device.
func (d *GPUDevice) owns(tex explicit.Texture) bool {
	t, ok := tex.(*gpuTexture)
	return ok && t.d == d
}

// bindFramebuffer binds a framebuffer for drawing and reading, and tells the 2D device.
func (d *GPUDevice) bindFramebuffer(fbo uint32) {
	if d.dev.state.framebuffer == fbo {
		return
	}
	d.gl.bindFramebuffer(glFramebuffer, fbo)
	d.dev.state.framebuffer = fbo
}

// framebuffer returns the framebuffer of the attachments, made and checked the first time: a 2D texture
// or a cube face with framebufferTexture2D, an array layer or a 3D slice with framebufferTextureLayer, a
// multisampled texture with framebufferRenderbuffer; depth at DEPTH_ATTACHMENT, or DEPTH_STENCIL_ATTACHMENT
// for a format with stencil. It fails with GLDeviceFramebufferIncomplete (metadata status).
func (d *GPUDevice) framebuffer(key fboKey, colors int) (uint32, error) {
	if fbo, ok := d.fbos[key]; ok {
		return fbo, nil
	}
	g := d.gl
	fbo := g.genFramebuffer()
	d.bindFramebuffer(fbo)
	bufs := make([]uint32, 0, max(colors, 1))
	for i := 0; i < colors; i++ {
		d.attach(glColorAttachment0+uint32(i), key.colors[i])
		bufs = append(bufs, glColorAttachment0+uint32(i))
	}
	if t := key.depth.tex; t != nil {
		point := uint32(glDepthAttachment)
		if t.desc.Format.HasStencil() {
			point = glDepthStencilAttachment
		}
		d.attach(point, key.depth)
	}
	if colors == 0 {
		bufs = append(bufs, glNone)
		g.readBuffer(glNone)
	}
	g.drawBuffers(bufs)
	if status := g.checkFramebufferStatus(glFramebuffer); status != glFramebufferComplete {
		d.bindFramebuffer(0)
		g.deleteFramebuffer(fbo)
		return 0, errors.New(tagGLDeviceFramebufferIncomplete, "the attachments of the pass do not make a complete framebuffer",
			"status", fmt.Sprintf("0x%x", status), "colors", colors)
	}
	d.fbos[key] = fbo
	for _, a := range append(key.colors[:colors:colors], key.depth) {
		if a.tex != nil {
			a.tex.fbos = append(a.tex.fbos, key)
		}
	}
	return fbo, nil
}

// attach attaches a level and layer of a texture to the framebuffer that is bound.
func (d *GPUDevice) attach(point uint32, a attachment) {
	g, t := d.gl, a.tex
	switch t.target {
	case glRenderbuffer:
		g.framebufferRenderbuffer(glFramebuffer, point, glRenderbuffer, t.id)
	case glTexture2D:
		g.framebufferTexture2D(glFramebuffer, point, glTexture2D, t.id, int32(a.level))
	case glTextureCubeMap:
		g.framebufferTexture2D(glFramebuffer, point, glTextureCubeMapPositiveX+uint32(a.layer), t.id, int32(a.level))
	default:
		g.framebufferTextureLayer(glFramebuffer, point, t.id, int32(a.level), int32(a.layer))
	}
}

// dropFramebuffers deletes the framebuffers that a texture is attached to, when it is destroyed.
func (d *GPUDevice) dropFramebuffers(t *gpuTexture) {
	for _, key := range t.fbos {
		fbo, ok := d.fbos[key]
		if !ok {
			continue
		}
		delete(d.fbos, key)
		if d.dev.state.framebuffer == fbo {
			d.bindFramebuffer(0)
		}
		d.gl.deleteFramebuffer(fbo)
	}
	t.fbos = nil
}

// gpuPass is a render pass of the GPU device.
type gpuPass struct {
	e    *gpuEncoder
	desc explicit.PassDesc
	fbo  uint32
	size image.Point
	// broken says that the framebuffer is not complete: the pass draws nothing.
	broken bool

	pipeline *gpuPipeline
	groups   [maxGPUBindings]passGroup
	vertex   [maxGPUSlots]vertexBuffer
	index    *gpuBuffer
	// indexOffset is the offset of the index buffer and indexType its type (UNSIGNED_SHORT or
	// UNSIGNED_INT).
	indexOffset int
	indexType   uint32
	stencilRef  uint32
}

// passGroup is a bind group set with SetBindGroup, with its dynamic offsets.
type passGroup struct {
	g       *gpuBindGroup
	offsets [maxGPUBindings]uint32
}

// vertexBuffer is a vertex buffer set with SetVertexBuffer.
type vertexBuffer struct {
	b      *gpuBuffer
	offset int
}

var _ explicit.Pass = (*gpuPass)(nil)

// clear clears what the pass clears (LoadClear and LoadDontCare, which GL ES 3.0 has not): a clear obeys
// the scissor and the write masks, so they are reset first.
func (p *gpuPass) clear() {
	d := p.e.d
	g := d.gl
	cleared := false
	prepare := func() {
		if cleared {
			return
		}
		cleared = true
		g.disable(glScissorTest)
		g.colorMask(true, true, true, true)
		g.depthMask(true)
		g.stencilMask(0xFFFFFFFF)
		d.st.afterClear()
	}
	for i, c := range p.desc.Color {
		if c.Load == explicit.LoadLoad {
			continue
		}
		prepare()
		switch c.Target.Desc().Format {
		case explicit.TextureFormatR32Uint, explicit.TextureFormatRG32Uint:
			g.clearBufferuiv(glColor, int32(i), []uint32{clearUint(c.Clear[0]), clearUint(c.Clear[1]), clearUint(c.Clear[2]), clearUint(c.Clear[3])})
		default:
			g.clearBufferfv(glColor, int32(i), []float32{float32(c.Clear[0]), float32(c.Clear[1]), float32(c.Clear[2]), float32(c.Clear[3])})
		}
	}
	dp := p.desc.Depth
	if dp == nil {
		return
	}
	stencil := dp.Target.Desc().Format.HasStencil()
	depthClear, stencilClear := dp.DepthLoad != explicit.LoadLoad, stencil && dp.StencilLoad != explicit.LoadLoad
	switch {
	case depthClear && stencilClear:
		prepare()
		g.clearBufferfi(glDepthStencil, 0, float32(dp.ClearDepth), int32(dp.ClearStencil))
	case depthClear:
		prepare()
		g.clearBufferfv(glDepth, 0, []float32{float32(dp.ClearDepth)})
	case stencilClear:
		prepare()
		g.clearBufferiv(glStencil, 0, []int32{int32(dp.ClearStencil)})
	}
}

// clearUint is a clear value of an integer format: the whole number, clamped to the range of a uint32.
func clearUint(v float64) uint32 {
	return uint32(math.Max(0, math.Min(v, math.MaxUint32)))
}

// SetPipeline implements explicit.Pass.
func (p *gpuPass) SetPipeline(pl explicit.Pipeline) {
	gp, ok := pl.(*gpuPipeline)
	if !ok || gp.d != p.e.d {
		panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "pipeline"))
	}
	p.pipeline = gp
}

// SetBindGroup implements explicit.Pass.
func (p *gpuPass) SetBindGroup(group int, g explicit.BindGroup, dynamicOffsets ...uint32) {
	d := p.e.d
	d.limits.CheckSetBindGroup(group, dynamicOffsets)
	bg, ok := g.(*gpuBindGroup)
	if !ok || bg.d != d {
		panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "bind group"))
	}
	if group < 0 || group >= maxGPUBindings {
		return
	}
	pg := passGroup{g: bg}
	copy(pg.offsets[:], dynamicOffsets)
	p.groups[group] = pg
}

// SetVertexBuffer implements explicit.Pass.
func (p *gpuPass) SetVertexBuffer(slot int, b explicit.Buffer, offset int) {
	d := p.e.d
	d.limits.CheckSetVertexBuffer(slot)
	if slot < 0 || slot >= maxGPUSlots {
		return
	}
	p.vertex[slot] = vertexBuffer{d.buffer(b), offset}
}

// SetIndexBuffer implements explicit.Pass.
func (p *gpuPass) SetIndexBuffer(b explicit.Buffer, offset int) {
	p.index, p.indexOffset, p.indexType = p.e.d.buffer(b), offset, glUnsignedShort
}

// SetIndexBuffer32 implements explicit.Pass.
func (p *gpuPass) SetIndexBuffer32(b explicit.Buffer, offset int) {
	p.index, p.indexOffset, p.indexType = p.e.d.buffer(b), offset, glUnsignedInt
}

// buffer returns the device's buffer of b, and panics with GLDeviceForeignResource when it is not one.
func (d *GPUDevice) buffer(b explicit.Buffer) *gpuBuffer {
	gb, ok := b.(*gpuBuffer)
	if !ok || gb.d != d {
		panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "buffer"))
	}
	return gb
}

// SetScissor implements explicit.Pass. The rectangle is clipped to the target. There is no flip: row 0
// of a target is its top row (SPEC §27.13).
func (p *gpuPass) SetScissor(r image.Rectangle) {
	if p.broken {
		return
	}
	r = r.Intersect(image.Rectangle{Max: p.size})
	s := &p.e.d.st
	v := [4]int32{int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy())}
	if !s.scissorSet || !s.scissorOn {
		p.e.d.gl.enable(glScissorTest)
	}
	if !s.scissorSet || s.scissor != v {
		p.e.d.gl.scissor(v[0], v[1], v[2], v[3])
	}
	s.scissorOn, s.scissor, s.scissorSet = true, v, true
}

// SetStencilReference implements explicit.Pass.
func (p *gpuPass) SetStencilReference(ref uint32) { p.stencilRef = ref }

// Draw implements explicit.Pass.
func (p *gpuPass) Draw(vertices, instances, firstVertex, firstInstance int) {
	if p.pipeline != nil {
		explicit.CheckFirstIndices(p.pipeline.vertex, firstVertex, 0, firstInstance)
	}
	if !p.prepare(0, firstInstance) || vertices <= 0 || instances <= 0 {
		return
	}
	p.e.d.gl.drawArraysInstanced(p.pipeline.mode, int32(firstVertex), int32(vertices), int32(instances))
}

// DrawIndexed implements explicit.Pass.
func (p *gpuPass) DrawIndexed(indices, instances, firstIndex, baseVertex, firstInstance int) {
	if p.pipeline != nil {
		explicit.CheckFirstIndices(p.pipeline.vertex, 0, baseVertex, firstInstance)
	}
	if p.index == nil || !p.prepare(baseVertex, firstInstance) || indices <= 0 || instances <= 0 {
		return
	}
	size := 2
	if p.indexType == glUnsignedInt {
		size = 4
	}
	p.e.d.gl.drawElementsInstanced(p.pipeline.mode, int32(indices), p.indexType, p.indexOffset+firstIndex*size, int32(instances))
}

// DrawIndirect implements explicit.Pass: WebGL 2 has no indirect draws, and package gpu refuses them
// (SPEC §27.13), so it does nothing.
func (p *gpuPass) DrawIndirect(explicit.Buffer, int) {}

// DrawIndexedIndirect implements explicit.Pass: it does nothing, as DrawIndirect.
func (p *gpuPass) DrawIndexedIndirect(explicit.Buffer, int) {}

// End implements explicit.Pass: it resolves the multisampled attachments into their resolve targets
// with blitFramebuffer, then tells GL that what the pass does not store can be dropped.
func (p *gpuPass) End() {
	e := p.e
	e.pass = nil
	d := e.d
	if p.broken {
		return
	}
	g := d.gl
	var discard []uint32
	for i, c := range p.desc.Color {
		if c.Resolve != nil {
			rt := c.Resolve.(*gpuTexture)
			var key fboKey
			key.colors[0] = attachmentOf(rt)
			dst, err := d.framebuffer(key, 1)
			if err != nil {
				if e.err == nil {
					e.err = err
				}
				continue
			}
			g.bindFramebuffer(glReadFramebuffer, p.fbo)
			g.bindFramebuffer(glDrawFramebuffer, dst)
			d.dev.state.framebuffer = unknownFramebuffer
			g.readBuffer(glColorAttachment0 + uint32(i))
			if d.st.scissorSet && d.st.scissorOn || !d.st.scissorSet {
				g.disable(glScissorTest)
				d.st.scissorOn, d.st.scissorSet = false, true
			}
			g.blitFramebuffer(0, 0, int32(p.size.X), int32(p.size.Y), 0, 0, int32(p.size.X), int32(p.size.Y), glColorBufferBit, glNearest)
			g.readBuffer(glColorAttachment0)
			d.bindFramebuffer(p.fbo)
		}
		if c.Store == explicit.StoreDiscard {
			discard = append(discard, glColorAttachment0+uint32(i))
		}
	}
	if dp := p.desc.Depth; dp != nil {
		stencil := dp.Target.Desc().Format.HasStencil()
		switch {
		case stencil && dp.DepthStore == explicit.StoreDiscard && dp.StencilStore == explicit.StoreDiscard:
			discard = append(discard, glDepthStencilAttachment)
		case !stencil && dp.DepthStore == explicit.StoreDiscard:
			discard = append(discard, glDepthAttachment)
		}
	}
	if len(discard) > 0 {
		g.invalidateFramebuffer(glFramebuffer, discard)
	}
}

// prepare makes the GL state of a draw: the program, the fixed-function state, the resources of the bind
// groups and the vertex array. It reports false when there is nothing to draw with (a broken pass, no
// pipeline, a device that is closed).
func (p *gpuPass) prepare(baseVertex, firstInstance int) bool {
	d := p.e.d
	pl := p.pipeline
	if p.broken || pl == nil || pl.destroyed || d.closed {
		return false
	}
	g := d.gl
	if d.st.program != pl.prog.id {
		g.useProgram(pl.prog.id)
		d.st.program = pl.prog.id
		d.dev.state.program = pl.prog.id
	}
	if loc := pl.prog.firstInstance; loc >= 0 {
		if v, ok := d.st.firstInstance[pl.prog.id]; !ok || v != uint32(firstInstance) {
			g.uniform1ui(loc, uint32(firstInstance))
			if d.st.firstInstance == nil {
				d.st.firstInstance = map[uint32]uint32{}
			}
			d.st.firstInstance[pl.prog.id] = uint32(firstInstance)
		}
	}
	want := pl.fixed
	want.stencilRef = int32(p.stencilRef)
	d.setFixed(&want)
	if !d.st.scissorSet {
		g.disable(glScissorTest)
		d.st.scissorOn, d.st.scissorSet = false, true
	}
	p.bindResources()
	p.bindVertices(baseVertex, firstInstance)
	return true
}

// bindResources binds what the program reads from the groups that are set: each uniform buffer at its
// binding point with its dynamic offset, each texture on its unit with the sampler object of the sampler
// the GLSL reads it with (or the device's default sampler), and the mip range of a view of one level. A
// call that would change nothing is not made.
func (p *gpuPass) bindResources() {
	d := p.e.d
	g, s, prog := d.gl, &d.st, p.pipeline.prog
	for point, ref := range prog.blocks {
		if point >= maxGPUBindings {
			break
		}
		e, offset, ok := p.entry(ref)
		if !ok || e.buffer == nil || e.buffer.destroyed {
			continue
		}
		want := rangeState{e.buffer.data, e.offset + int(offset), e.size}
		if !s.rangeKnown[point] || s.ranges[point] != want {
			g.bindBufferRange(glUniformBuffer, uint32(point), want.buffer, want.offset, want.size)
			s.ranges[point], s.rangeKnown[point] = want, true
			s.usedRanges |= 1 << point
		}
	}
	for unit, tu := range prog.units {
		if unit >= maxGPUUnits {
			break
		}
		e, _, ok := p.entry(tu.ref)
		if !ok || e.texture == nil {
			continue
		}
		t := e.texture
		root := t
		if t.parent != nil {
			root = t.parent
		}
		if root.destroyed {
			continue
		}
		sampler := d.defaultSampler
		if tu.sampler != nil {
			if se, _, ok := p.entry(*tu.sampler); ok && se.sampler != nil && !se.sampler.destroyed {
				sampler = se.sampler.id
			}
		}
		want := unitState{tu.target, root.id, sampler}
		if !s.unitKnown[unit] || s.units[unit].target != want.target || s.units[unit].texture != want.texture {
			d.activeUnit(uint32(unit))
			g.bindTexture(want.target, want.texture)
			if want.target == glTexture2D && unit < maxTrackedUnits {
				d.dev.state.texture[unit] = want.texture
			}
		}
		if !s.unitKnown[unit] || s.units[unit].sampler != want.sampler {
			g.bindSampler(uint32(unit), want.sampler)
		}
		s.units[unit], s.unitKnown[unit] = want, true
		s.usedUnits |= 1 << unit
		p.setLevels(unit, t, root)
	}
}

// setLevels gives the GL texture on the unit the mip range that the view samples: one level for a view
// made by Level, every level for the texture (SPEC §27.13 rule 2: one range of a texture in a draw).
// Submit sets back the textures that were changed.
func (p *gpuPass) setLevels(unit int, view, root *gpuTexture) {
	d := p.e.d
	levels := root.desc.MipLevels
	base, last := 0, levels-1
	if view != root {
		base, last = view.base, view.base
	}
	have, changed := d.st.levels[root.id]
	if !changed {
		have = levelRange{target: root.target, base: 0, last: levels - 1, levels: levels}
	}
	if have.base == base && have.last == last {
		return
	}
	d.activeUnit(uint32(unit))
	g := d.gl
	if have.base != base {
		g.texParameteri(root.target, glTextureBaseLevel, int32(base))
	}
	if have.last != last {
		g.texParameteri(root.target, glTextureMaxLevel, int32(last))
	}
	if d.st.levels == nil {
		d.st.levels = map[uint32]levelRange{}
	}
	d.st.levels[root.id] = levelRange{target: root.target, base: base, last: last, levels: levels}
}

// entry returns the resource of a binding in the groups that are set, with the dynamic offset of a
// uniform buffer.
func (p *gpuPass) entry(ref explicit.BindingRef) (groupEntry, uint32, bool) {
	if ref.Group < 0 || ref.Group >= maxGPUBindings {
		return groupEntry{}, 0, false
	}
	pg := &p.groups[ref.Group]
	if pg.g == nil {
		return groupEntry{}, 0, false
	}
	e, ok := pg.g.entries[ref.Binding]
	if !ok {
		return groupEntry{}, 0, false
	}
	var offset uint32
	for i, b := range pg.g.uniforms {
		if b == ref.Binding && i < len(pg.offsets) {
			offset = pg.offsets[i]
			break
		}
	}
	return e, offset, true
}

// activeUnit makes a texture unit the active one, and tells the 2D device.
func (d *GPUDevice) activeUnit(unit uint32) {
	if d.dev.state.activeUnit == unit {
		return
	}
	d.gl.activeTexture(glTexture0 + unit)
	d.dev.state.activeUnit = unit
}

// bindVertices binds the pipeline's vertex array and sets it up again when the vertex buffers, their
// offsets, the index buffer, the base vertex or the first instance changed since it was set up. WebGL 2
// has no base vertex and no first instance, so they move the pointers instead: by the base vertex times
// the stride for a buffer of vertices, by the first instance times the stride for one of instances.
func (p *gpuPass) bindVertices(baseVertex, firstInstance int) {
	d := p.e.d
	pl := p.pipeline
	d.dev.BindVertexArray(pl.vao)
	var key vertexKey
	for slot := range pl.desc.VertexBuffers {
		if slot >= maxGPUSlots {
			break
		}
		if vb := p.vertex[slot]; vb.b != nil && !vb.b.destroyed {
			key.buffers[slot], key.offsets[slot] = vb.b.data, vb.offset
		}
	}
	if p.index != nil && !p.index.destroyed {
		key.index = p.index.index
	}
	key.baseVertex, key.firstInstance = baseVertex, firstInstance
	if pl.vaoSet && pl.vaoKey == key {
		return
	}
	g := d.gl
	for slot, layout := range pl.desc.VertexBuffers {
		if slot >= maxGPUSlots || key.buffers[slot] == 0 {
			continue
		}
		g.bindBuffer(glArrayBuffer, key.buffers[slot])
		d.dev.state.arrayBuffer = key.buffers[slot]
		move := baseVertex
		divisor := uint32(0)
		if layout.PerInstance {
			move, divisor = firstInstance, 1
		}
		for _, a := range layout.Attributes {
			size, kind, normalized, integer := vertexFormat(a.Format)
			loc := uint32(a.Location)
			offset := key.offsets[slot] + a.Offset + move*layout.Stride
			g.enableVertexAttribArray(loc)
			if integer {
				g.vertexAttribIPointer(loc, size, kind, int32(layout.Stride), offset)
			} else {
				g.vertexAttribPointer(loc, size, kind, normalized, int32(layout.Stride), offset)
			}
			g.vertexAttribDivisor(loc, divisor)
		}
	}
	if key.index != 0 && (!pl.vaoSet || pl.vaoKey.index != key.index) {
		g.bindBuffer(glElementArrayBuffer, key.index)
	}
	pl.vaoKey, pl.vaoSet = key, true
}

// vertexFormat is how GL reads a vertex format: the number of components, their type, whether they are
// normalized, and whether the shader reads integers (vertexAttribIPointer).
func vertexFormat(f explicit.VertexFormat) (size int32, kind uint32, normalized, integer bool) {
	switch f {
	case explicit.VertexFloat32:
		return 1, glFloat, false, false
	case explicit.VertexFloat32x2:
		return 2, glFloat, false, false
	case explicit.VertexFloat32x3:
		return 3, glFloat, false, false
	case explicit.VertexFloat32x4:
		return 4, glFloat, false, false
	case explicit.VertexUnorm8x2:
		return 2, glUnsignedByte, true, false
	case explicit.VertexUnorm8x4:
		return 4, glUnsignedByte, true, false
	case explicit.VertexSnorm8x2:
		return 2, glByte, true, false
	case explicit.VertexSnorm8x4:
		return 4, glByte, true, false
	case explicit.VertexUnorm16x2:
		return 2, glUnsignedShort, true, false
	case explicit.VertexUnorm16x4:
		return 4, glUnsignedShort, true, false
	case explicit.VertexSnorm16x2:
		return 2, glShort, true, false
	case explicit.VertexSnorm16x4:
		return 4, glShort, true, false
	case explicit.VertexFloat16x2:
		return 2, glHalfFloat, false, false
	case explicit.VertexFloat16x4:
		return 4, glHalfFloat, false, false
	case explicit.VertexUint32:
		return 1, glUnsignedInt, false, true
	case explicit.VertexUint32x2:
		return 2, glUnsignedInt, false, true
	case explicit.VertexUint32x3:
		return 3, glUnsignedInt, false, true
	case explicit.VertexUint32x4:
		return 4, glUnsignedInt, false, true
	case explicit.VertexSint32:
		return 1, glInt, false, true
	case explicit.VertexSint32x2:
		return 2, glInt, false, true
	case explicit.VertexSint32x3:
		return 3, glInt, false, true
	case explicit.VertexSint32x4:
		return 4, glInt, false, true
	case explicit.VertexUint8x2:
		return 2, glUnsignedByte, false, true
	case explicit.VertexUint8x4:
		return 4, glUnsignedByte, false, true
	case explicit.VertexSint8x2:
		return 2, glByte, false, true
	case explicit.VertexSint8x4:
		return 4, glByte, false, true
	case explicit.VertexUint16x2:
		return 2, glUnsignedShort, false, true
	case explicit.VertexUint16x4:
		return 4, glUnsignedShort, false, true
	case explicit.VertexSint16x2:
		return 2, glShort, false, true
	case explicit.VertexSint16x4:
		return 4, glShort, false, true
	}
	return 4, glFloat, false, false
}

// OnComplete implements explicit.Encoder: fn runs from Poll after Submit (GL runs the commands in order,
// and the device's reads wait for them).
func (e *gpuEncoder) OnComplete(fn func()) { e.done = append(e.done, fn) }

// Submit implements explicit.Encoder: it puts the context back as the 2D renderer expects it, then hands
// the reads and the OnComplete functions to Poll. It returns what failed while encoding
// (GLDeviceFramebufferIncomplete), and GLDeviceFrameNotOpen for an encoder that is not the open one.
func (e *gpuEncoder) Submit() error {
	d := e.d
	if d.open != e {
		return errors.New(tagGLDeviceFrameNotOpen, "Submit was called on an encoder that is not the one in progress")
	}
	if e.pass != nil {
		e.pass.End()
	}
	d.open = nil
	if !d.closed {
		d.restore()
	}
	d.ready = append(d.ready, e.done...)
	e.done = nil
	if len(d.ready) > 0 && d.opts.Soon != nil {
		d.opts.Soon(d.Poll)
	}
	return e.err
}

// restore puts the context back as the 2D renderer expects it after a submission: no vertex array,
// framebuffer or program, no sampler object or texture on the units the submission used, no buffer range,
// every texture with its whole mip range, and GL's defaults for the state the 2D renderer does not set;
// then the 2D device's ResetState sets the rest and forgets what it cached. With CheckErrors the GL
// errors are logged.
func (d *GPUDevice) restore() {
	g, s := d.gl, &d.st
	g.bindVertexArray(0)
	g.bindFramebuffer(glFramebuffer, 0)
	g.useProgram(0)
	for id, lr := range s.levels {
		if lr.base == 0 && lr.last == lr.levels-1 {
			continue
		}
		g.activeTexture(glTexture0)
		g.bindTexture(lr.target, id)
		g.texParameteri(lr.target, glTextureBaseLevel, 0)
		g.texParameteri(lr.target, glTextureMaxLevel, int32(lr.levels-1))
		g.bindTexture(lr.target, 0)
	}
	for unit := 0; unit < maxGPUUnits; unit++ {
		if s.usedUnits&(1<<unit) == 0 {
			continue
		}
		g.bindSampler(uint32(unit), 0)
		g.activeTexture(glTexture0 + uint32(unit))
		g.bindTexture(s.units[unit].target, 0)
	}
	g.activeTexture(glTexture0)
	for point := 0; point < maxGPUBindings; point++ {
		if s.usedRanges&(1<<point) != 0 {
			g.bindBufferBase(glUniformBuffer, uint32(point), 0)
		}
	}
	g.bindBuffer(glUniformBuffer, 0)
	g.disable(glDepthTest)
	g.depthMask(true)
	g.depthFunc(glLess)
	g.disable(glCullFace)
	g.frontFace(glCcw)
	g.disable(glPolygonOffsetFill)
	d.dev.ResetState()
	s.forget()
	if d.opts.CheckErrors {
		for i := 0; i < 16; i++ {
			code := g.getError()
			if code == glNoError {
				break
			}
			d.opts.Log.Error("the GL device made a GL error", "gl_error", fmt.Sprintf("0x%x", code))
		}
	}
}

// Poll runs the functions that are ready: the done functions of the reads and the OnComplete functions
// of the submissions so far. Nothing runs inside the call that asked for it; Poll is called from the
// event loop (opts.Soon) or by the owner.
//
// Flutter: no counterpart
func (d *GPUDevice) Poll() {
	ready := d.ready
	d.ready = nil
	for _, fn := range ready {
		fn()
	}
}

// ReadTexture implements explicit.Encoder: the rectangle is read when the call is made (the commands
// before it have run, GL being in order) and done gets it from Poll after Submit.
func (e *gpuEncoder) ReadTexture(src explicit.Texture, r image.Rectangle, done func(*image.RGBA, error)) {
	t := e.d.texture(src)
	e.d.limits.CheckRead(t.desc, false)
	data, rowBytes, err := e.d.readPixels(t, r)
	e.done = append(e.done, func() {
		if err != nil {
			done(nil, err)
			return
		}
		done(unpackRGBA(data, rowBytes, r.Dx(), r.Dy(), t.desc.Format), nil)
	})
}

// ReadTextureBytes implements explicit.Encoder: as ReadTexture, with the bytes of the format.
func (e *gpuEncoder) ReadTextureBytes(src explicit.Texture, r image.Rectangle, done func([]byte, int, error)) {
	t := e.d.texture(src)
	e.d.limits.CheckRead(t.desc, true)
	data, rowBytes, err := e.d.readPixels(t, r)
	e.done = append(e.done, func() { done(data, rowBytes, err) })
}

// readPixels reads the rectangle of a texture (a level or layer view) as the bytes of its format, the
// rows packed, the top row first. readPixels in WebGL 2 promises four channels of bytes, floats or
// unsigned integers, so the pixels are read in one of those and repacked (gpuread.go).
// TODO(step 67.5): read into a pixel pack buffer behind a fence, without blocking.
func (d *GPUDevice) readPixels(t *gpuTexture, r image.Rectangle) ([]byte, int, error) {
	f := t.desc.Format
	rowBytes := r.Dx() * f.BytesPerPixel()
	if d.closed || t.destroyed || (t.parent != nil && t.parent.destroyed) || r.Empty() {
		return make([]byte, rowBytes*max(r.Dy(), 0)), rowBytes, nil
	}
	var key fboKey
	key.colors[0] = attachmentOf(t)
	fbo, err := d.framebuffer(key, 1)
	if err != nil {
		return nil, 0, err
	}
	format, kind, bpp := readFormat(f)
	raw := make([]byte, r.Dx()*r.Dy()*bpp)
	g := d.gl
	g.bindFramebuffer(glReadFramebuffer, fbo)
	d.dev.state.framebuffer = unknownFramebuffer // the read and draw bindings differ now
	g.readPixels(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), format, kind, raw)
	if p := d.open; p != nil && p.pass != nil && !p.pass.broken {
		d.bindFramebuffer(p.pass.fbo)
	} else {
		d.bindFramebuffer(0)
	}
	return repack(raw, f, r.Dx()*r.Dy()), rowBytes, nil
}

// unknownFramebuffer is what the 2D device's cache of the framebuffer binding holds when the read and the
// draw bindings differ: no framebuffer has the name, so the next bind is made.
const unknownFramebuffer = 0xFFFFFFFF

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	// tagGLDeviceFrameOpen: Begin before the encoder in progress was submitted.
	tagGLDeviceFrameOpen = "GLDeviceFrameOpen"
	// tagGLDeviceFrameNotOpen: Submit of an encoder that is not the one in progress.
	tagGLDeviceFrameNotOpen = "GLDeviceFrameNotOpen"
	// tagGLDevicePassNotEnded: a pass begun before the previous one ended (a programmer error: a panic).
	tagGLDevicePassNotEnded = "GLDevicePassNotEnded"
	// tagGLDeviceFramebufferIncomplete: the attachments of a pass do not make a complete framebuffer.
	tagGLDeviceFramebufferIncomplete = "GLDeviceFramebufferIncomplete"
)
