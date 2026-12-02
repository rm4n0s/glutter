package gles

import (
	"encoding/binary"
	"image"
	"math"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// The reads of the GPU device never block (SPEC §27.13, "Read-back and work done"): a texture is read
// into a temporary pixel pack buffer, a fence follows, and Poll hands the bytes over once the fence is
// signaled; ReadBuffer and OnComplete are a fence and nothing else. The records wait in d.pending in
// the order they were made, and Poll stops at the first fence that is not signaled.

// pendingWork is a read or the OnComplete functions of a submission, behind a fence.
type pendingWork struct {
	// sync is the fence after the commands the work waits for; 0 for work that waits for nothing (it
	// failed, or its device is closed), whose raw and err are already known.
	sync uint32
	// pack is the temporary pixel pack buffer of a read of a texture, size bytes; 0 for none.
	pack uint32
	size int
	// src is the buffer that a ReadBuffer reads, size bytes from offset.
	src    *gpuBuffer
	offset int
	raw    []byte
	err    error
	// done gets the bytes (of pack or of src; nil for OnComplete) or the error.
	done func(raw []byte, err error)
}

// OnComplete implements explicit.Encoder: fn runs from Poll once the fence that Submit makes after the
// encoder's commands is signaled.
func (e *gpuEncoder) OnComplete(fn func()) { e.complete = append(e.complete, fn) }

// Poll hands over the work that is done, in order: the bytes of the reads whose fences are signaled, and
// the OnComplete functions of the submissions that the GPU has finished. It never waits: work behind a
// fence that is not signaled stays, with the work after it, and Poll asks opts.Soon to call it again. On
// a lost device every read gets GPUDeviceLost, and after Close GLDeviceClosed; the OnComplete functions
// run. The renderer calls it at each frame; nothing runs inside the call that made the work.
//
// Flutter: no counterpart
func (d *GPUDevice) Poll() {
	if d.polling {
		return // a done function called it: the loop below goes on
	}
	d.polling = true
	defer func() { d.polling = false }()
	var gone error
	for len(d.pending) > 0 {
		w := d.pending[0]
		switch {
		case w.sync == 0:
		case d.lost:
			if gone == nil {
				gone = errors.New(explicit.TagGPUDeviceLost, "the WebGL context was lost", "cause", d.lostCause)
			}
			w.err = gone
		case d.closed:
			if gone == nil {
				gone = errors.New(tagGLDeviceClosed, "the GL device was closed before the work was done")
			}
			w.err = gone
		default:
			signaled, failed := d.gl.clientWaitSync(w.sync)
			if failed {
				w.err = errors.New(tagGLDeviceReadFailed, "the fence of the work failed (the context may be lost)")
			} else if !signaled {
				if d.opts.Soon != nil {
					d.opts.Soon(d.Poll)
				}
				return
			} else {
				w.raw, w.err = d.collect(&w)
			}
		}
		d.release(&w)
		d.pending[0] = pendingWork{}
		d.pending = d.pending[1:]
		w.done(w.raw, w.err)
	}
	d.pending = d.pending[:0]
}

// collect reads the bytes of work whose fence is signaled: the pack buffer of a read of a texture, or the
// range of a buffer. It fails with GLDeviceReadFailed for a buffer destroyed before it was read.
func (d *GPUDevice) collect(w *pendingWork) ([]byte, error) {
	var buf uint32
	switch {
	case w.pack != 0:
		buf = w.pack
	case w.src != nil:
		if w.src.destroyed {
			return nil, errors.New(tagGLDeviceReadFailed, "the buffer was destroyed before it was read", "size", w.size)
		}
		buf = w.src.data
	default:
		return nil, nil
	}
	raw := make([]byte, w.size)
	d.gl.bindBuffer(glCopyReadBuffer, buf)
	d.gl.getBufferSubData(glCopyReadBuffer, w.offset, raw)
	d.gl.bindBuffer(glCopyReadBuffer, 0)
	return raw, nil
}

// release deletes the fence and the pack buffer of work that is handed over, unless the context is lost
// (they went with it).
func (d *GPUDevice) release(w *pendingWork) {
	if d.lost {
		return
	}
	if w.sync != 0 {
		d.gl.deleteSync(w.sync)
	}
	if w.pack != 0 {
		d.gl.deleteBuffer(w.pack)
	}
}

// fence makes a fence after the commands so far and flushes them, without which some browsers never
// signal it.
func (d *GPUDevice) fence() uint32 {
	sync := d.gl.fenceSync()
	d.gl.flush()
	return sync
}

// ReadTexture implements explicit.Encoder: the rectangle is read behind a fence and done gets it from
// Poll.
func (e *gpuEncoder) ReadTexture(src explicit.Texture, r image.Rectangle, done func(*image.RGBA, error)) {
	t := e.d.texture(src)
	e.d.limits.CheckRead(t.desc, false)
	f, w, h := t.desc.Format, r.Dx(), r.Dy()
	e.readTexture(t, 0, [3]int{r.Min.X, r.Min.Y, 0}, [3]int{w, h, 1}, func(data []byte, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(unpackRGBA(data, w*f.BytesPerPixel(), w, h, f), nil)
	})
}

// ReadTextureBytes implements explicit.Encoder: as ReadTexture, with the bytes of the format.
func (e *gpuEncoder) ReadTextureBytes(src explicit.Texture, r image.Rectangle, done func([]byte, int, error)) {
	t := e.d.texture(src)
	e.d.limits.CheckRead(t.desc, true)
	rowBytes := r.Dx() * t.desc.Format.BytesPerPixel()
	e.readTexture(t, 0, [3]int{r.Min.X, r.Min.Y, 0}, [3]int{r.Dx(), r.Dy(), 1}, func(data []byte, err error) {
		done(data, rowBytes, err)
	})
}

// readTexture reads a box of a level of a texture (or of a view) into a temporary pixel pack buffer,
// a layer or slice at a time, in the forms of readFormat, and adds the work behind a fence: done gets
// the bytes of the format, the rows packed and the top row first, layer after layer. A texture that is
// destroyed, an empty box and a closed device give zeros without a fence; a lost device gives
// GPUDeviceLost from Poll.
func (e *gpuEncoder) readTexture(t *gpuTexture, level int, origin, size [3]int, done func([]byte, error)) {
	d := e.d
	f := t.desc.Format
	n := max(size[0], 0) * max(size[1], 0) * max(size[2], 0)
	root := t
	if t.parent != nil {
		root = t.parent
	}
	switch {
	case d.lost:
		e.pending = append(e.pending, pendingWork{sync: lostFence, done: done})
		return
	case d.closed || root.destroyed || n == 0:
		e.pending = append(e.pending, pendingWork{raw: make([]byte, n*f.BytesPerPixel()), done: done})
		return
	}
	format, kind, bpp := readFormat(f)
	g := d.gl
	pack := g.genBuffer()
	g.bindBuffer(glPixelPackBuffer, pack)
	g.bufferData(glPixelPackBuffer, n*bpp, nil, glStreamRead)
	layer := size[0] * size[1] * bpp
	for z := 0; z < size[2]; z++ {
		var key fboKey
		key.colors[0] = attachment{tex: root, level: t.base + level, layer: t.baseLayer + origin[2] + z}
		fbo, err := d.framebuffer(key, 1)
		if err != nil {
			g.bindBuffer(glPixelPackBuffer, 0)
			g.deleteBuffer(pack)
			e.pending = append(e.pending, pendingWork{err: err, done: done})
			return
		}
		d.bindReadFramebuffer(fbo)
		g.readPixelsToBuffer(int32(origin[0]), int32(origin[1]), int32(size[0]), int32(size[1]), format, kind, z*layer)
	}
	g.bindBuffer(glPixelPackBuffer, 0)
	d.bindFramebuffer(0)
	e.pending = append(e.pending, pendingWork{sync: d.fence(), pack: pack, size: n * bpp, done: func(raw []byte, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(repack(raw, f, n), nil)
	}})
}

// lostFence is the fence of work made on a lost device: no fence, but not 0, so that Poll gives the
// work GPUDeviceLost instead of handing it over as it is.
const lostFence = ^uint32(0)

// bindReadFramebuffer binds a framebuffer to read from, and tells the 2D device that its cache of the
// framebuffer binding is no longer right (the read and the draw bindings differ).
func (d *GPUDevice) bindReadFramebuffer(fbo uint32) {
	d.gl.bindFramebuffer(glReadFramebuffer, fbo)
	d.dev.state.framebuffer = unknownFramebuffer
}

// ReadBuffer implements explicit.Encoder: a fence, and done gets the bytes from Poll once it is signaled
// (after the work before it, so after a CopyTextureToBuffer into the buffer has written it).
func (e *gpuEncoder) ReadBuffer(src explicit.Buffer, offset, size int, done func([]byte, error)) {
	d := e.d
	b := d.buffer(src)
	d.limits.CheckReadBuffer(src, offset, size)
	w := pendingWork{src: b, offset: offset, size: size, done: done}
	switch {
	case d.lost:
		w.sync = lostFence
	case d.closed || b.destroyed || size <= 0:
		w.src, w.raw = nil, make([]byte, max(size, 0))
	default:
		w.sync = d.fence()
	}
	e.pending = append(e.pending, w)
}

// readFormat is how the GPU device reads a texture format with readPixels, which WebGL 2 promises only
// for four channels (SPEC §27.13): the format, the type, and the bytes of a pixel read.
func readFormat(f explicit.TextureFormat) (format, kind uint32, bpp int) {
	switch f {
	case explicit.TextureFormatRGBA32Float, explicit.TextureFormatRGBA16Float, explicit.TextureFormatR32Float:
		return glRgba, glFloat, 16
	case explicit.TextureFormatR32Uint, explicit.TextureFormatRG32Uint:
		return glRgbaInteger, glUnsignedInt, 16
	}
	return glRgba, glUnsignedByte, 4
}

// repack turns n pixels read in the form of readFormat into the bytes of the format: BGRA gets its bytes
// 0 and 2 swapped back, R8 keeps the first byte, RGBA16Float gets its floats as half floats, R32Float
// and R32Uint keep the first word, RG32Uint the first two.
func repack(raw []byte, f explicit.TextureFormat, n int) []byte {
	switch f {
	case explicit.TextureFormatRGBA8Unorm, explicit.TextureFormatRGBA32Float:
		return raw
	case explicit.TextureFormatBGRA8Unorm:
		return swapRedBlue(raw, raw)
	}
	bpp := f.BytesPerPixel()
	_, _, read := readFormat(f)
	out := make([]byte, n*bpp)
	for i := 0; i < n; i++ {
		px := raw[i*read:]
		dst := out[i*bpp:]
		switch f {
		case explicit.TextureFormatR8Unorm:
			dst[0] = px[0]
		case explicit.TextureFormatRGBA16Float:
			for c := 0; c < 4; c++ {
				v := math.Float32frombits(binary.LittleEndian.Uint32(px[c*4:]))
				binary.LittleEndian.PutUint16(dst[c*2:], explicit.Float16Bits(v))
			}
		case explicit.TextureFormatR32Float, explicit.TextureFormatR32Uint:
			copy(dst[:4], px[:4])
		case explicit.TextureFormatRG32Uint:
			copy(dst[:8], px[:8])
		}
	}
	return out
}

// unpackRGBA turns the bytes of a format, w × h pixels in rows of rowBytes, into an image, as the other
// backends do for ReadTexture: BGRA is swapped and a one-channel texture becomes gray.
func unpackRGBA(data []byte, rowBytes, w, h int, f explicit.TextureFormat) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bpp := f.BytesPerPixel()
	for y := 0; y < h; y++ {
		row := data[y*rowBytes:]
		dst := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			p := row[x*bpp:]
			switch f {
			case explicit.TextureFormatBGRA8Unorm:
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = p[2], p[1], p[0], p[3]
			case explicit.TextureFormatR8Unorm:
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = p[0], p[0], p[0], 255
			default:
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = p[0], p[1], p[2], p[3]
			}
		}
	}
	return img
}
