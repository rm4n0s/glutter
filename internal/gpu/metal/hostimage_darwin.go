//go:build darwin

package metal

import (
	"github.com/ebitengine/purego/objc"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/platform/darwin/corevideo"
)

var _ explicit.HostImageWrapper = (*Device)(nil)

// WrapHostImage implements explicit.HostImageWrapper (step 88.1): the handle is a corevideo.PixelBuffer of the video player
// (BGRA, in an IOSurface), which CVMetalTextureCache makes a BGRA8Unorm texture of, without a copy. The texture keeps the
// buffer; its Destroy gives both back once the GPU has finished the frames that may draw it. It reports false for another
// handle, a buffer of another format or size, or a cache that Core Video does not make (logged once).
func (d *Device) WrapHostImage(handle any, width, height int) (explicit.Texture, bool) {
	buf, ok := handle.(corevideo.PixelBuffer)
	if !ok || buf == 0 || d.closed || d.lost != nil {
		return nil, false
	}
	if w, h := buf.Size(); w != width || h != height || buf.Format() != corevideo.FormatBGRA {
		return nil, false
	}
	if d.cvCache == nil {
		if d.cvFailed {
			return nil, false
		}
		cache, err := corevideo.NewTextureCache(uintptr(d.dev))
		if err != nil {
			d.cvFailed = true
			d.log.Error("Metal draws the frames of videos from their pixels: Core Video made no texture cache", "err", err)
			return nil, false
		}
		d.cvCache = cache
	}
	cvTex, err := d.cvCache.Texture(buf, pixelFormatBGRA8Unorm)
	if err != nil {
		d.log.Error("a frame of a video is drawn from its pixels", "err", err)
		return nil, false
	}
	obj := retain(objc.ID(cvTex.Metal()))
	if obj == 0 {
		cvTex.Release()
		return nil, false
	}
	buf = buf.Retain()
	desc := explicit.TextureDesc{Width: width, Height: height, Format: explicit.TextureFormatBGRA8Unorm, MipLevels: 1,
		Usage: explicit.TextureSampled}.Normalized()
	return &texture{d: d, obj: obj, desc: desc, hosted: func() {
		cvTex.Release()
		buf.Release()
	}}, true
}

// deferred is what a destroyed texture of a frame gives back once the GPU has finished the frames up to serial.
type deferred struct {
	serial uint64
	fn     func()
}

// releaseAfterGPU runs fn once the GPU has finished every frame that was begun so far (and the one being recorded): at once
// when there is none.
func (d *Device) releaseAfterGPU(fn func()) {
	if d.open == nil && len(d.inflight) == 0 {
		fn()
		return
	}
	d.deferred = append(d.deferred, deferred{serial: d.serial, fn: fn})
}

// runDeferred gives back what the frames up to d.completed held, and lets the texture cache free its textures.
func (d *Device) runDeferred() {
	n := 0
	for _, df := range d.deferred {
		if df.serial <= d.completed {
			df.fn()
			continue
		}
		d.deferred[n] = df
		n++
	}
	if n != len(d.deferred) {
		clear(d.deferred[n:])
		d.deferred = d.deferred[:n]
		if d.cvCache != nil {
			d.cvCache.Flush()
		}
	}
}

// closeHosted gives back everything that waits, after the device waited for the GPU, and the texture cache.
func (d *Device) closeHosted() {
	for _, df := range d.deferred {
		df.fn()
	}
	d.deferred = nil
	if d.cvCache != nil {
		d.cvCache.Close()
		d.cvCache = nil
	}
}
