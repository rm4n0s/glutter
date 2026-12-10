//go:build darwin

package corevideo

import (
	"sync"
	"unsafe"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/darwin/cf"
	"github.com/rm4n0s/glutter/internal/platform/darwin/dl"
)

// FormatBGRA is the pixel format 'BGRA' of Core Video (kCVPixelFormatType_32BGRA): four bytes a pixel, blue, green, red and
// alpha. The video player asks AVFoundation for it.
//
// Flutter: no counterpart
const FormatBGRA = 0x42475241

// lockReadOnly is kCVPixelBufferLock_ReadOnly.
const lockReadOnly = 1

// funcs are the functions of Core Video that the package calls.
type funcs struct {
	width, height, bytesPerRow func(b uintptr) uint64
	pixelFormat                func(b uintptr) uint32
	lock, unlock               func(b uintptr, flags uint64) int32
	baseAddress                func(b uintptr) uintptr
	cacheCreate                func(alloc, cacheAttrs, device, textureAttrs uintptr, out *uintptr) int32
	cacheTexture               func(alloc, cache, image, textureAttrs uintptr, format, width, height, plane uint64, out *uintptr) int32
	textureGet                 func(t uintptr) uintptr
	cacheFlush                 func(cache uintptr, options uint64)
}

// table binds Core Video once: a failure is dl's (MacOSFrameworkMissing, SymbolMissing).
var table = sync.OnceValues(func() (*funcs, error) {
	lib, err := dl.OpenFramework("CoreVideo")
	if err != nil {
		return nil, err
	}
	f := new(funcs)
	for _, b := range []struct {
		fptr   any
		symbol string
	}{
		{&f.width, "CVPixelBufferGetWidth"}, {&f.height, "CVPixelBufferGetHeight"},
		{&f.bytesPerRow, "CVPixelBufferGetBytesPerRow"}, {&f.pixelFormat, "CVPixelBufferGetPixelFormatType"},
		{&f.lock, "CVPixelBufferLockBaseAddress"}, {&f.unlock, "CVPixelBufferUnlockBaseAddress"},
		{&f.baseAddress, "CVPixelBufferGetBaseAddress"}, {&f.cacheCreate, "CVMetalTextureCacheCreate"},
		{&f.cacheTexture, "CVMetalTextureCacheCreateTextureFromImage"}, {&f.textureGet, "CVMetalTextureGetTexture"},
		{&f.cacheFlush, "CVMetalTextureCacheFlush"},
	} {
		if err := lib.Bind(b.fptr, b.symbol); err != nil {
			return nil, err
		}
	}
	return f, nil
})

// Load binds Core Video. It fails with the errors of package dl when the system has no Core Video, or not every function
// of it that the package calls.
//
// Flutter: no counterpart
func Load() error {
	_, err := table()
	return err
}

// PixelBuffer is a CVPixelBufferRef: a frame that AVFoundation decoded, in the memory of an IOSurface. The methods other
// than Retain and Release need Load to have succeeded.
//
// Flutter: no counterpart
type PixelBuffer uintptr

// Retain adds a reference to the buffer and returns it.
//
// Flutter: no counterpart
func (b PixelBuffer) Retain() PixelBuffer { return PixelBuffer(cf.Retain(cf.Ref(b))) }

// Release gives up a reference to the buffer. 0 does nothing.
//
// Flutter: no counterpart
func (b PixelBuffer) Release() { cf.Release(cf.Ref(b)) }

// Size is the size of the buffer in pixels.
//
// Flutter: no counterpart
func (b PixelBuffer) Size() (width, height int) {
	f, err := table()
	if err != nil || b == 0 {
		return 0, 0
	}
	return int(f.width(uintptr(b))), int(f.height(uintptr(b)))
}

// Format is the pixel format of the buffer, such as FormatBGRA.
//
// Flutter: no counterpart
func (b PixelBuffer) Format() uint32 {
	f, err := table()
	if err != nil || b == 0 {
		return 0
	}
	return f.pixelFormat(uintptr(b))
}

// ReadBGRA locks the buffer for reading and calls fn with its pixels, rows of stride bytes, and unlocks it: fn must not keep
// the slice. It fails with CoreVideoFailed when the buffer is not FormatBGRA or cannot be locked.
//
// Flutter: no counterpart
func (b PixelBuffer) ReadBGRA(fn func(pix []byte, stride int)) error {
	f, err := table()
	if err != nil {
		return err
	}
	if format := f.pixelFormat(uintptr(b)); format != FormatBGRA {
		return errors.New(TagCoreVideoFailed, "the pixel buffer is not BGRA", "call", "CVPixelBufferGetPixelFormatType",
			"format", format)
	}
	if st := f.lock(uintptr(b), lockReadOnly); st != 0 {
		return errors.New(TagCoreVideoFailed, "the pixel buffer could not be locked", "call", "CVPixelBufferLockBaseAddress",
			"status", st)
	}
	defer f.unlock(uintptr(b), lockReadOnly)
	h, stride, base := int(f.height(uintptr(b))), int(f.bytesPerRow(uintptr(b))), f.baseAddress(uintptr(b))
	if base == 0 || h == 0 {
		return errors.New(TagCoreVideoFailed, "the pixel buffer has no memory", "call", "CVPixelBufferGetBaseAddress")
	}
	fn(unsafe.Slice((*byte)(dl.Pointer(base)), stride*h), stride) // the memory of the IOSurface, locked
	return nil
}

// TextureCache is a CVMetalTextureCacheRef: it makes Metal textures of pixel buffers that share their memory. It is used on
// one goroutine at a time (the renderer's UI thread).
//
// Flutter: no counterpart
type TextureCache struct {
	f   *funcs
	ref uintptr
}

// NewTextureCache makes the cache of a Metal device (an id<MTLDevice>). It fails as Load does, or with CoreVideoFailed.
//
// Flutter: no counterpart
func NewTextureCache(device uintptr) (*TextureCache, error) {
	f, err := table()
	if err != nil {
		return nil, err
	}
	var ref uintptr
	if st := f.cacheCreate(0, 0, device, 0, &ref); st != 0 || ref == 0 {
		return nil, errors.New(TagCoreVideoFailed, "Core Video made no Metal texture cache", "call", "CVMetalTextureCacheCreate",
			"status", st)
	}
	return &TextureCache{f: f, ref: ref}, nil
}

// Texture makes a texture of the whole buffer with the Metal pixel format (an MTLPixelFormat, such as BGRA8Unorm for a
// FormatBGRA buffer): the caller owns it. It fails with CoreVideoFailed.
//
// Flutter: no counterpart
func (c *TextureCache) Texture(b PixelBuffer, metalFormat uint64) (Texture, error) {
	w, h := c.f.width(uintptr(b)), c.f.height(uintptr(b))
	var t uintptr
	if st := c.f.cacheTexture(0, c.ref, uintptr(b), 0, metalFormat, w, h, 0, &t); st != 0 || t == 0 {
		return 0, errors.New(TagCoreVideoFailed, "Core Video made no Metal texture of the pixel buffer",
			"call", "CVMetalTextureCacheCreateTextureFromImage", "status", st, "width", w, "height", h)
	}
	return Texture(t), nil
}

// Flush lets the cache free the textures that nobody holds any more.
//
// Flutter: no counterpart
func (c *TextureCache) Flush() { c.f.cacheFlush(c.ref, 0) }

// Close releases the cache. The textures it made stay valid until they are released.
//
// Flutter: no counterpart
func (c *TextureCache) Close() {
	if c.ref != 0 {
		cf.Release(cf.Ref(c.ref))
		c.ref = 0
	}
}

// Texture is a CVMetalTextureRef: a Metal texture that shares the memory of a pixel buffer, which it keeps.
//
// Flutter: no counterpart
type Texture uintptr

// Metal is the id<MTLTexture> of the texture, which the texture owns: retain it to keep it after the texture is released.
//
// Flutter: no counterpart
func (t Texture) Metal() uintptr {
	f, err := table()
	if err != nil || t == 0 {
		return 0
	}
	return f.textureGet(uintptr(t))
}

// Release gives up a reference to the texture. 0 does nothing.
//
// Flutter: no counterpart
func (t Texture) Release() { cf.Release(cf.Ref(t)) }

// TagCoreVideoFailed is the error of a call of Core Video that failed: its metadata has the call and its status.
//
// Flutter: no counterpart
const TagCoreVideoFailed = "CoreVideoFailed"
