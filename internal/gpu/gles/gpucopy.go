package gles

import (
	"image"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// The copies of the encoder (SPEC §27.13, "Copies"). GL runs them in order with the draws, so they need
// no fence, but for the copy of a texture into a buffer, which is a read (gpuread.go).

// CopyTexture implements explicit.Encoder: a blit from a framebuffer of the source's level and layer to
// one of the destination's. A blit copies every color format, floats and integers too, where
// copyTexSubImage2D refuses some (GL ES 3.0 converts only between normalized formats), and it reaches a
// layer of an array, a face of a cube and a level alike.
func (e *gpuEncoder) CopyTexture(src explicit.Texture, r image.Rectangle, dst explicit.Texture, at image.Point) {
	d := e.d
	s, t := d.texture(src), d.texture(dst)
	if d.gone() || r.Empty() || s.rootDestroyed() || t.rootDestroyed() {
		return
	}
	var from, to fboKey
	from.colors[0], to.colors[0] = attachmentOf(s), attachmentOf(t)
	read, err := d.framebuffer(from, 1)
	if err == nil {
		var draw uint32
		if draw, err = d.framebuffer(to, 1); err == nil {
			g := d.gl
			d.bindReadFramebuffer(read)
			g.bindFramebuffer(glDrawFramebuffer, draw)
			d.scissorOff()
			g.blitFramebuffer(int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y),
				int32(at.X), int32(at.Y), int32(at.X+r.Dx()), int32(at.Y+r.Dy()), glColorBufferBit, glNearest)
			d.bindFramebuffer(0)
			return
		}
	}
	if e.err == nil {
		e.err = err
	}
}

// rootDestroyed reports whether the texture that owns the GL object of a texture or view is destroyed.
func (t *gpuTexture) rootDestroyed() bool {
	if t.parent != nil {
		return t.parent.destroyed
	}
	return t.destroyed
}

// scissorOff turns the scissor test off, which a clear or a blit obeys, unless the cache says it is off.
func (d *GPUDevice) scissorOff() {
	if !d.st.scissorSet || d.st.scissorOn {
		d.gl.disable(glScissorTest)
		d.st.scissorOn, d.st.scissorSet = false, true
	}
}

// CopyBuffer implements explicit.Encoder: copyBufferSubData between the GL buffers of the vertex,
// uniform and copy uses. WebGL copies nothing between an element array buffer and another, so the
// index buffer of a destination that has one gets the bytes from the source's copy in Go (a buffer of
// copies only keeps one: the staging buffers of package gpu's writes are such); a source without it
// makes Submit return GPUFeatureUnavailable (metadata feature IndexBufferCopy), which package gpu
// prevents (SPEC §27.13).
func (e *gpuEncoder) CopyBuffer(src explicit.Buffer, srcOffset int, dst explicit.Buffer, dstOffset, size int) {
	d := e.d
	d.limits.CheckCopyBuffer(src, srcOffset, dst, dstOffset, size)
	s, t := d.buffer(src), d.buffer(dst)
	if d.gone() || s.destroyed || t.destroyed || size <= 0 {
		return
	}
	g := d.gl
	if s.data != 0 && t.data != 0 {
		g.bindBuffer(glCopyReadBuffer, s.data)
		g.bindBuffer(glCopyWriteBuffer, t.data)
		g.copyBufferSubData(glCopyReadBuffer, glCopyWriteBuffer, srcOffset, dstOffset, size)
		g.bindBuffer(glCopyReadBuffer, 0)
		g.bindBuffer(glCopyWriteBuffer, 0)
	}
	bytes := s.bytes()
	if t.index != 0 {
		if bytes == nil {
			if e.err == nil {
				e.err = errors.New(tagGPUFeatureUnavailable, "WebGL copies into an index buffer only from a buffer of copies (BufferCopySource|BufferCopyDestination)",
					"feature", "IndexBufferCopy", "src_usage", int(s.usage), "dst_usage", int(t.usage))
			}
		} else {
			d.writeIndex(t, dstOffset, bytes[srcOffset:srcOffset+size])
		}
	}
	if t.shadow != nil {
		if bytes != nil {
			copy(t.shadow[dstOffset:], bytes[srcOffset:srcOffset+size])
		} else {
			t.stale = true
		}
	}
}

// CopyBufferToTexture implements explicit.Encoder. From a buffer that keeps its bytes in Go (a buffer of
// copies: package gpu's staging buffers) the box is uploaded as WriteTextureRegion uploads it; from
// another buffer, which a BGRA8Unorm texture cannot take (its bytes are swapped on upload; Submit returns
// GPUFeatureUnavailable, metadata feature BGRACopy), through a pixel unpack buffer, with no copy on the CPU.
func (e *gpuEncoder) CopyBufferToTexture(src explicit.Buffer, layout explicit.BufferLayout, dst explicit.Texture, region explicit.TextureRegion) {
	d := e.d
	t := d.texture(dst)
	d.limits.CheckBufferTexture(src, layout, t.desc, region, true)
	s := d.buffer(src)
	if d.gone() || s.destroyed || t.rootDestroyed() || t.target == glRenderbuffer || region.Size[0] <= 0 || region.Size[1] <= 0 || region.Size[2] <= 0 {
		return
	}
	if bytes := s.bytes(); bytes != nil {
		d.upload(t, region.Level, region.Origin, region.Size, bytes[layout.Offset:], layout.BytesPerRow, layout.RowsPerImage)
		return
	}
	if t.f.swapRB {
		if e.err == nil {
			e.err = errors.New(tagGPUFeatureUnavailable, "WebGL copies into a BGRA8Unorm texture only from a buffer of copies (BufferCopySource|BufferCopyDestination)",
				"feature", "BGRACopy", "src_usage", int(s.usage))
		}
		return
	}
	g := d.gl
	bpp := t.desc.Format.BytesPerPixel()
	rows := max(layout.RowsPerImage, region.Size[1])
	g.bindBuffer(glPixelUnpackBuffer, s.data)
	g.pixelStorei(glUnpackAlignment, 1)
	g.pixelStorei(glUnpackRowLength, int32(layout.BytesPerRow/bpp))
	g.bindTexture(t.target, t.id)
	lvl := int32(t.base + region.Level)
	x, y, w, h := int32(region.Origin[0]), int32(region.Origin[1]), int32(region.Size[0]), int32(region.Size[1])
	z := t.baseLayer + region.Origin[2]
	switch t.target {
	case glTexture2D:
		g.texSubImage2DFromBuffer(glTexture2D, lvl, x, y, w, h, t.f.format, t.f.kind, layout.Offset)
	case glTextureCubeMap:
		for i := 0; i < region.Size[2]; i++ {
			g.texSubImage2DFromBuffer(glTextureCubeMapPositiveX+uint32(z+i), lvl, x, y, w, h, t.f.format, t.f.kind, layout.Offset+i*layout.BytesPerRow*rows)
		}
	default:
		if rows != region.Size[1] {
			g.pixelStorei(glUnpackImageHeight, int32(rows))
		}
		g.texSubImage3DFromBuffer(t.target, lvl, x, y, int32(z), w, h, int32(region.Size[2]), t.f.format, t.f.kind, layout.Offset)
		if rows != region.Size[1] {
			g.pixelStorei(glUnpackImageHeight, 0)
		}
	}
	d.unbindTexture(t.target)
	g.pixelStorei(glUnpackRowLength, 0)
	g.bindBuffer(glPixelUnpackBuffer, 0)
}

// CopyTextureToBuffer implements explicit.Encoder: the box is read as ReadTextureBytes reads (behind a
// fence, without blocking), and Poll writes its rows into the buffer as the layout says, into its GL
// buffers and its copy in Go. The buffer is a buffer of copies (SPEC §27.13 rule 5), read with ReadBuffer,
// which waits for the write; a copy out of it in the meantime would see the bytes from before. A copy
// that fails has no one to tell: it is logged.
func (e *gpuEncoder) CopyTextureToBuffer(src explicit.Texture, region explicit.TextureRegion, dst explicit.Buffer, layout explicit.BufferLayout) {
	d := e.d
	t := d.texture(src)
	d.limits.CheckBufferTexture(dst, layout, t.desc, region, false)
	b := d.buffer(dst)
	w, h, n := region.Size[0], region.Size[1], region.Size[2]
	row := w * t.desc.Format.BytesPerPixel()
	rows := max(layout.RowsPerImage, h)
	e.readTexture(t, region.Level, region.Origin, region.Size, func(data []byte, err error) {
		if err != nil {
			if !d.lost { // a lost device has nothing to copy, and its owner knows
				d.opts.Log.Error("the GL device could not copy a texture into a buffer", "err", err)
			}
			return
		}
		if b.destroyed || d.gone() {
			return
		}
		if layout.BytesPerRow == row && rows == h {
			d.writeBufferGL(b, layout.Offset, data[:row*h*n])
		} else {
			for z := 0; z < n; z++ {
				for y := 0; y < h; y++ {
					i := z*h + y
					d.writeBufferGL(b, layout.Offset+(z*rows+y)*layout.BytesPerRow, data[i*row:(i+1)*row])
				}
			}
		}
	})
}

// ResolveQuerySet implements explicit.Encoder: the device has no query sets (NewQuerySet fails), so
// there is nothing to resolve.
func (e *gpuEncoder) ResolveQuerySet(explicit.QuerySet, int, int, explicit.Buffer, int) {}

// BeginComputePass implements explicit.Encoder: WebGL 2 has no compute, and package gpu refuses a compute
// pass on the device (SPEC §27.13), so the pass does nothing.
func (e *gpuEncoder) BeginComputePass(explicit.ComputePassDesc) explicit.ComputePass {
	return noComputePass{}
}

// noComputePass is the compute pass of a device without compute: every call does nothing.
type noComputePass struct{}

// SetPipeline implements explicit.ComputePass.
func (noComputePass) SetPipeline(explicit.ComputePipeline) {}

// SetBindGroup implements explicit.ComputePass.
func (noComputePass) SetBindGroup(int, explicit.BindGroup, ...uint32) {}

// Dispatch implements explicit.ComputePass.
func (noComputePass) Dispatch(int, int, int) {}

// DispatchIndirect implements explicit.ComputePass.
func (noComputePass) DispatchIndirect(explicit.Buffer, int) {}

// End implements explicit.ComputePass.
func (noComputePass) End() {}
