//go:build js && wasm

package webgpu

import (
	"image"

	"syscall/js"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/ui"
)

// encoder records the commands of one frame into a GPUCommandEncoder.
type encoder struct {
	d     *Device
	enc   js.Value
	pass  *pass
	cpass *computePass
	reads []*readJob
	// completes are the functions of OnComplete.
	completes []func()
}

var _ explicit.Encoder = (*encoder)(nil)

// Begin implements explicit.Device. It fails with WebGPUFrameOpen when the previous frame was not
// submitted, and with GPUDeviceLost when the device was lost.
func (d *Device) Begin() (explicit.Encoder, error) {
	if d.open != nil {
		return nil, errors.New(tagWebGPUFrameOpen, "Begin was called before the frame in progress was submitted")
	}
	if err := d.usable(); err != nil {
		return nil, err
	}
	v, err := tryCall("createCommandEncoder", func() js.Value { return d.dev.Call("createCommandEncoder") })
	if err != nil {
		return nil, err
	}
	e := &encoder{d: d, enc: v}
	d.open = e
	d.groups.nextFrame()
	d.p.freeDead()
	return e, nil
}

// BeginPass implements explicit.Encoder. The target must be a texture of this device with
// TextureRenderTarget.
func (e *encoder) BeginPass(target explicit.Texture, load explicit.LoadOp, clear ui.Color) explicit.Pass {
	return e.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{
		Target: target, Load: load, Clear: [4]float64{float64(clear.R), float64(clear.G), float64(clear.B), float64(clear.A)},
	}}})
}

// BeginRenderPass implements explicit.Encoder. The attachments must be textures of this device with
// TextureRenderTarget, 2D or a view made by Layer.
func (e *encoder) BeginRenderPass(desc explicit.PassDesc) explicit.Pass {
	if e.pass != nil || e.cpass != nil {
		panic(errors.New(tagWebGPUPassNotEnded, "BeginPass was called before the previous pass ended"))
	}
	owned := true
	for _, c := range desc.Color {
		owned = owned && e.d.owns(c.Target) && (c.Resolve == nil || e.d.owns(c.Resolve))
	}
	if desc.Depth != nil {
		owned = owned && e.d.owns(desc.Depth.Target)
	}
	if !owned {
		panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "texture"))
	}
	e.d.limits.CheckPass(desc)
	e.d.limits.CheckTimestamps(e.d.features, desc.Timestamps)
	first, args := e.d.beginPassArgs(e.enc, desc)
	p := e.d.p.helper.Call("beginPass", args...)
	clear(args) // the slice is kept for the next pass, not what it held
	e.d.passArgs = args[:0]
	e.pass = &pass{e: e, p: p, target: first}
	return e.pass
}

// owns reports whether the texture was made by this device.
func (d *Device) owns(tex explicit.Texture) bool {
	t, ok := tex.(*texture)
	return ok && t.d == d
}

// beginPassArgs returns the arguments of the helper's beginPass for the pass (script_js.go), in the device's reused
// slice, and the first attachment, whose size clips the scissor: the encoder; the number of color attachments, then for
// each its view, its resolve view or null, 1 to load, 1 to discard and the four floats of the clear color; the depth
// view or null, then 1 to load, 1 to discard, the clear depth, 1 when the format has stencil, 1 to load the stencil,
// 1 to discard it and the clear stencil; the query set of the timestamps or null, then the indices of the beginning
// and the end (-1 for none).
func (d *Device) beginPassArgs(enc js.Value, desc explicit.PassDesc) (*texture, []any) {
	var first *texture
	args := append(d.passArgs[:0], enc, len(desc.Color))
	for _, c := range desc.Color {
		t := c.Target.(*texture)
		if first == nil {
			first = t
		}
		resolve := js.Null()
		if c.Resolve != nil {
			resolve = c.Resolve.(*texture).targetView()
		}
		args = append(args, t.targetView(), resolve, flag(c.Load == explicit.LoadLoad), flag(c.Store == explicit.StoreDiscard),
			c.Clear[0], c.Clear[1], c.Clear[2], c.Clear[3])
	}
	if dp := desc.Depth; dp != nil {
		t := dp.Target.(*texture)
		if first == nil {
			first = t
		}
		args = append(args, t.targetView(), flag(dp.DepthLoad == explicit.LoadLoad), flag(dp.DepthStore == explicit.StoreDiscard), dp.ClearDepth,
			flag(t.desc.Format.HasStencil()), flag(dp.StencilLoad == explicit.LoadLoad), flag(dp.StencilStore == explicit.StoreDiscard), float64(dp.ClearStencil))
	} else {
		args = append(args, js.Null())
	}
	if ts := desc.Timestamps; ts != nil && (ts.Begin >= 0 || ts.End >= 0) {
		q, ok := ts.Set.(*querySet)
		if !ok {
			panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "query set"))
		}
		args = append(args, q.set, ts.Begin, ts.End)
	} else {
		args = append(args, js.Null())
	}
	return first, args
}

// flag is 1 for true and 0 for false, as the helper's beginPass takes its switches.
func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CopyTexture implements explicit.Encoder.
func (e *encoder) CopyTexture(src explicit.Texture, r image.Rectangle, dst explicit.Texture, at image.Point) {
	s, ok1 := src.(*texture)
	t, ok2 := dst.(*texture)
	if !ok1 || !ok2 || s.d != e.d || t.d != e.d {
		panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "texture"))
	}
	e.enc.Call("copyTextureToTexture",
		map[string]any{"texture": s.tex, "mipLevel": s.base, "origin": []any{r.Min.X, r.Min.Y, s.baseLayer}},
		map[string]any{"texture": t.tex, "mipLevel": t.base, "origin": []any{at.X, at.Y, t.baseLayer}},
		[]any{r.Dx(), r.Dy(), 1})
}

// readJob is a ReadTexture that waits for the frame to finish and the buffer to map.
type readJob struct {
	id     int
	d      *Device
	buffer js.Value
	pitch  int
	rect   image.Rectangle
	format explicit.TextureFormat
	done   func(*image.RGBA, error)
	// doneBytes, when set, gets the bytes of the format and done is not used.
	doneBytes func([]byte, int, error)
	// doneRaw, when set, is a ReadBuffer: it gets the size bytes of the buffer and nothing else is used.
	doneRaw func([]byte, error)
	size    int
}

// fail tells whoever asked for the read that it did not happen.
func (j *readJob) fail(err error) {
	if j.doneRaw != nil {
		j.doneRaw(nil, err)
		return
	}
	if j.doneBytes != nil {
		j.doneBytes(nil, 0, err)
		return
	}
	j.done(nil, err)
}

// ReadTexture implements explicit.Encoder: the rectangle is copied into a buffer that the CPU can
// map, and done runs in a later task, once the GPU finished and the browser mapped the buffer; it
// runs on the UI goroutine (SPEC §9.5, §23.3). Submit starts the mapping.
func (e *encoder) ReadTexture(src explicit.Texture, r image.Rectangle, done func(*image.RGBA, error)) {
	e.read(src, r, &readJob{done: done})
}

// ReadTextureBytes implements explicit.Encoder: like ReadTexture, with the bytes of the format.
func (e *encoder) ReadTextureBytes(src explicit.Texture, r image.Rectangle, done func([]byte, int, error)) {
	e.read(src, r, &readJob{doneBytes: done})
}

// read records the copy of the rectangle of src into a buffer that can be mapped and queues job for
// Submit.
func (e *encoder) read(src explicit.Texture, r image.Rectangle, job *readJob) {
	s, ok := src.(*texture)
	if !ok || s.d != e.d {
		panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "texture"))
	}
	d := e.d
	d.limits.CheckRead(s.desc, job.doneBytes != nil)
	pitch := d.limits.AlignedRowPitch(r.Dx(), s.desc.Format.BytesPerPixel())
	buf, err := tryCall("createBuffer", func() js.Value {
		return d.dev.Call("createBuffer", map[string]any{"size": pitch * r.Dy(), "usage": bufferMapRead | bufferCopyDst})
	})
	if err != nil {
		job.fail(err)
		return
	}
	e.enc.Call("copyTextureToBuffer",
		map[string]any{"texture": s.tex, "mipLevel": s.base, "origin": []any{r.Min.X, r.Min.Y, s.baseLayer}, "aspect": s.aspect()},
		map[string]any{"buffer": buf, "bytesPerRow": pitch, "rowsPerImage": r.Dy()},
		[]any{r.Dx(), r.Dy(), 1})
	job.d, job.buffer, job.pitch, job.rect, job.format = d, buf, pitch, r, s.desc.Format
	e.reads = append(e.reads, job)
}

// Submit implements explicit.Encoder: it sends the frame to the queue, then starts mapping the
// buffers of the reads. It does not wait for the GPU.
func (e *encoder) Submit() error {
	d := e.d
	if d.open != e {
		return errors.New(tagWebGPUFrameNotOpen, "Submit was called on a frame that is not the one in progress")
	}
	d.open = nil
	after := d.after
	d.after = nil
	if err := d.usable(); err != nil {
		return err
	}
	_, err := tryCall("submit", func() js.Value {
		cb := e.enc.Call("finish")
		return d.queue.Call("submit", []any{cb})
	})
	if err != nil {
		return err
	}
	for _, fn := range after {
		fn()
	}
	p := d.p
	for _, job := range e.reads {
		p.mu.Lock()
		p.nextID++
		job.id = p.nextID
		p.reads[job.id] = job
		p.mu.Unlock()
		p.helper.Call("map", job.buffer, job.id)
	}
	for _, fn := range e.completes {
		p.waitForQueue(d, fn)
	}
	return nil
}

// onMapped is the browser telling that a read-back buffer is mapped: the pixels are copied out,
// the buffer is released, and the owner hears of it on the UI goroutine.
func (p *Provider) onMapped(id int) {
	job := p.takeRead(id)
	if job == nil {
		return
	}
	rng := job.buffer.Call("getMappedRange")
	view := js.Global().Get("Uint8Array").New(rng)
	raw := make([]byte, view.Length())
	js.CopyBytesToGo(raw, view)
	job.buffer.Call("unmap")
	job.buffer.Call("destroy")
	if job.doneRaw != nil {
		data := raw[:job.size]
		p.post(func() { job.doneRaw(data, nil) })
		return
	}
	if job.doneBytes != nil {
		rowBytes := job.rect.Dx() * job.format.BytesPerPixel()
		data := packRows(raw, job.pitch, rowBytes, job.rect.Dy())
		p.post(func() { job.doneBytes(data, rowBytes, nil) })
		return
	}
	img := unpackRows(raw, job.pitch, job.rect.Dx(), job.rect.Dy(), job.format)
	p.post(func() { job.done(img, nil) })
}

// onMapFailed is the browser failing to map a read-back buffer: the device was lost, or destroyed.
func (p *Provider) onMapFailed(id int, message string) {
	job := p.takeRead(id)
	if job == nil {
		return
	}
	var err error
	if lost := job.d.loss.err(); lost != nil {
		err = lost
	} else {
		err = errors.New(tagWebGPUReadFailed, "the browser could not map the buffer of a read-back", "message", message)
	}
	p.post(func() { job.fail(err) })
}

func (p *Provider) takeRead(id int) *readJob {
	p.mu.Lock()
	defer p.mu.Unlock()
	job := p.reads[id]
	delete(p.reads, id)
	return job
}

// pass records the draws of one render pass.
type pass struct {
	e        *encoder
	p        js.Value
	target   *texture
	pipeline *pipeline
}

// checkFirstIndices is the rule of SPEC §27.1 for the draw: a shader that reads instance_index or
// vertex_index is drawn from 0.
func (p *pass) checkFirstIndices(firstVertex, baseVertex, firstInstance int) {
	if p.pipeline != nil {
		explicit.CheckFirstIndices(p.pipeline.vertex, firstVertex, baseVertex, firstInstance)
	}
}

var _ explicit.Pass = (*pass)(nil)

// SetPipeline implements explicit.Pass.
func (p *pass) SetPipeline(pl explicit.Pipeline) {
	pp, ok := pl.(*pipeline)
	if !ok || pp.d != p.e.d {
		panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "pipeline"))
	}
	p.pipeline = pp
	d := p.e.d
	d.put(opSetPipeline, handleOf(d.p, pp, &pp.h, pp.pipe))
}

// SetBindGroup implements explicit.Pass. The dynamic offsets go in the command stream, which the helper hands to
// setBindGroup as they are.
func (p *pass) SetBindGroup(group int, g explicit.BindGroup, dynamicOffsets ...uint32) {
	d := p.e.d
	d.limits.CheckSetBindGroup(group, dynamicOffsets)
	bg, ok := g.(*bindGroup)
	if !ok {
		panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "bind group"))
	}
	d.put(opSetBindGroup, uint32(group), handleOf(d.p, bg, &bg.h, bg.g), uint32(len(dynamicOffsets)))
	d.put(dynamicOffsets...)
}

// SetVertexBuffer implements explicit.Pass.
func (p *pass) SetVertexBuffer(slot int, b explicit.Buffer, offset int) {
	d := p.e.d
	d.limits.CheckSetVertexBuffer(slot)
	vb, ok := b.(*buffer)
	if !ok || vb.d != d {
		panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "buffer"))
	}
	d.put(opSetVertexBuffer, uint32(slot), handleOf(d.p, vb, &vb.h, vb.buf), uint32(offset))
}

// SetIndexBuffer implements explicit.Pass.
func (p *pass) SetIndexBuffer(b explicit.Buffer, offset int) {
	ib, ok := b.(*buffer)
	if !ok || ib.d != p.e.d {
		panic(errors.New(tagWebGPUForeignResource, "the resource was not made by this WebGPU device", "resource", "buffer"))
	}
	d := p.e.d
	d.put(opSetIndexBuffer, handleOf(d.p, ib, &ib.h, ib.buf), 0, uint32(offset))
}

// SetScissor implements explicit.Pass. The rectangle is clipped to the target.
func (p *pass) SetScissor(r image.Rectangle) {
	r = r.Intersect(image.Rect(0, 0, p.target.desc.Width, p.target.desc.Height))
	p.e.d.put(opSetScissor, uint32(r.Min.X), uint32(r.Min.Y), uint32(r.Dx()), uint32(r.Dy()))
}

// SetStencilReference implements explicit.Pass.
func (p *pass) SetStencilReference(ref uint32) {
	p.e.d.put(opSetStencilReference, ref)
}

// Draw implements explicit.Pass.
func (p *pass) Draw(vertices, instances, firstVertex, firstInstance int) {
	p.checkFirstIndices(firstVertex, 0, firstInstance)
	p.e.d.put(opDraw, uint32(vertices), uint32(instances), uint32(firstVertex), uint32(firstInstance))
}

// DrawIndexed implements explicit.Pass.
func (p *pass) DrawIndexed(indices, instances, firstIndex, baseVertex, firstInstance int) {
	p.checkFirstIndices(0, baseVertex, firstInstance)
	p.e.d.put(opDrawIndexed, uint32(indices), uint32(instances), uint32(firstIndex), uint32(int32(baseVertex)), uint32(firstInstance))
}

// End implements explicit.Pass: the helper makes the calls of the command stream and ends the pass.
func (p *pass) End() {
	p.e.d.flushAndEnd(p.p)
	p.e.pass = nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagWebGPUFrameNotOpen = "WebGPUFrameNotOpen"
	tagWebGPUFrameOpen    = "WebGPUFrameOpen"
	tagWebGPUPassNotEnded = "WebGPUPassNotEnded"
	tagWebGPUReadFailed   = "WebGPUReadFailed"
)
