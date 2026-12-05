package gles

import (
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// gpuBuffer is a buffer of the GPU device: one GL buffer, or two for a buffer that is an index buffer
// and something else, because WebGL never lets a buffer that was an element array be bound to another
// target, nor the other way around (WebGL 2 §5.1). Every write goes into both.
type gpuBuffer struct {
	d     *GPUDevice
	size  int
	usage explicit.BufferUsage
	// data is the GL buffer of the vertex, uniform and copy uses (ARRAY_BUFFER, UNIFORM_BUFFER,
	// COPY_*_BUFFER), and index the GL buffer of the index use (ELEMENT_ARRAY_BUFFER); 0 for a use
	// the buffer does not have.
	data, index uint32
	// shadow keeps the bytes of a buffer that is only copied into and out of: a read-back buffer,
	// which a texture is read into on the CPU (SPEC §27.13 rule 5), or a staging buffer, which a copy
	// into an index buffer or a texture takes its bytes from (gpucopy.go). stale says that a copy from
	// a buffer without one wrote into it on the GPU, so that it no longer holds the bytes.
	shadow    []byte
	stale     bool
	destroyed bool
}

var _ explicit.Buffer = (*gpuBuffer)(nil)

// Size implements explicit.Buffer.
func (b *gpuBuffer) Size() int { return b.size }

// Usage implements explicit.Buffer.
func (b *gpuBuffer) Usage() explicit.BufferUsage { return b.usage }

// Destroy implements explicit.Buffer: it deletes the GL buffers. Twice is fine.
func (b *gpuBuffer) Destroy() {
	if b.destroyed {
		return
	}
	b.destroyed = true
	b.d.st.forgetBuffer(b.data)
	if b.d.lost {
		b.data, b.index = 0, 0 // they went with the context
	}
	if b.data != 0 {
		b.d.gl.deleteBuffer(b.data)
		b.data = 0
	}
	if b.index != 0 {
		b.d.gl.deleteBuffer(b.index)
		b.index = 0
	}
	b.shadow = nil
	delete(b.d.buffers, b)
}

// copyOnly reports whether the usage is copies and nothing else.
func copyOnly(u explicit.BufferUsage) bool {
	const copies = explicit.BufferCopySource | explicit.BufferCopyDestination
	return u != 0 && u&^copies == 0
}

// NewBuffer implements explicit.Device. A buffer with the storage, indirect or query-resolve usage
// fails with GPUFeatureUnavailable: WebGL 2 has none of them.
func (d *GPUDevice) NewBuffer(size int, usage explicit.BufferUsage) (explicit.Buffer, error) {
	d.limits.CheckBuffer(size, usage)
	if err := d.usable(); err != nil {
		return nil, err
	}
	if usage&(explicit.BufferStorage|explicit.BufferIndirect|explicit.BufferQueryResolve) != 0 {
		return nil, errors.New(tagGPUFeatureUnavailable, "the GL device has no storage, indirect or query buffers", "feature", "StorageBuffers", "usage", int(usage))
	}
	b := &gpuBuffer{d: d, size: size, usage: usage}
	hint := bufferHint(usage)
	if usage&explicit.BufferIndex != 0 {
		// The element array binding is state of the vertex array: the 2D renderer's is not touched.
		d.dev.BindVertexArray(0)
		b.index = d.gl.genBuffer()
		d.gl.bindBuffer(glElementArrayBuffer, b.index)
		d.gl.bufferData(glElementArrayBuffer, size, nil, hint)
		d.gl.bindBuffer(glElementArrayBuffer, 0)
	}
	if usage&^explicit.BufferIndex != 0 {
		b.data = d.gl.genBuffer()
		d.gl.bindBuffer(glArrayBuffer, b.data)
		d.gl.bufferData(glArrayBuffer, size, nil, hint)
		d.unbindArrayBuffer()
	}
	if copyOnly(usage) {
		b.shadow = make([]byte, size)
	}
	d.buffers[b] = struct{}{}
	return b, nil
}

// bufferHint is the usage hint of a buffer's storage. ANGLE (the WebGL of Chromium) keeps a buffer with the hint
// DYNAMIC_DRAW in the memory of the CPU, which the GPU then reads over the bus at every draw: a mesh of a million triangles
// drew at a third of its speed. So the buffers of vertices and indices are STATIC_DRAW, also those that are written at each
// frame (their writes are copied on the GPU); the uniform buffers, which are small and written at each frame, stay dynamic.
func bufferHint(usage explicit.BufferUsage) uint32 {
	if usage&(explicit.BufferVertex|explicit.BufferIndex) != 0 {
		return glStaticDraw
	}
	return glDynamicDraw
}

// unbindArrayBuffer binds no ARRAY_BUFFER, and tells the 2D device, which caches the binding.
func (d *GPUDevice) unbindArrayBuffer() {
	d.gl.bindBuffer(glArrayBuffer, 0)
	d.dev.state.arrayBuffer = 0
}

// WriteBuffer implements explicit.Device: the bytes go into each GL buffer of the buffer, and into the
// copy that a read-back buffer keeps.
func (d *GPUDevice) WriteBuffer(b explicit.Buffer, offset int, data []byte) {
	gb, ok := b.(*gpuBuffer)
	if !ok || gb.d != d {
		panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "buffer"))
	}
	if offset < 0 || offset+len(data) > gb.size {
		panic(errors.New(tagGLDeviceWriteOutOfRange, "the write is outside the buffer", "offset", offset, "bytes", len(data), "size", gb.size))
	}
	if len(data) == 0 || gb.destroyed || d.gone() {
		return
	}
	d.writeBufferGL(gb, offset, data)
}

// bytes returns the bytes of a buffer that keeps them in Go, or nil.
func (b *gpuBuffer) bytes() []byte {
	if b.stale {
		return nil
	}
	return b.shadow
}

// writeIndex writes data into the index buffer of a buffer at offset. The element array binding is state
// of the vertex array, so the 2D renderer's vertex array is unbound first.
func (d *GPUDevice) writeIndex(b *gpuBuffer, offset int, data []byte) {
	d.dev.BindVertexArray(0)
	d.gl.bindBuffer(glElementArrayBuffer, b.index)
	d.gl.bufferSubData(glElementArrayBuffer, offset, data)
	d.gl.bindBuffer(glElementArrayBuffer, 0)
}

// writeBufferGL writes data into each GL buffer of a buffer at offset, and into its copy in Go.
func (d *GPUDevice) writeBufferGL(gb *gpuBuffer, offset int, data []byte) {
	if gb.index != 0 {
		d.writeIndex(gb, offset, data)
	}
	if gb.data != 0 {
		d.gl.bindBuffer(glArrayBuffer, gb.data)
		d.gl.bufferSubData(glArrayBuffer, offset, data)
		d.unbindArrayBuffer()
	}
	if gb.shadow != nil {
		copy(gb.shadow[offset:], data)
	}
}
