//go:build darwin

package corevideo

import (
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/darwin/dl"
	"github.com/rm4n0s/glutter/internal/platform/darwin/objcx"
)

// formatOneComponent8 is kCVPixelFormatType_OneComponent8 ('L008'): a format that is not BGRA.
const formatOneComponent8 = 0x4c303038

// mtlPixelFormatBGRA8Unorm is MTLPixelFormatBGRA8Unorm.
const mtlPixelFormatBGRA8Unorm = 80

// testLib is what the tests call besides the package: they make the buffers that AVFoundation would, and a Metal device.
type testLib struct {
	create    func(alloc uintptr, w, h uint64, format uint32, attrs uintptr, out *uintptr) int32
	lock      func(b uintptr, flags uint64) int32
	unlock    func(b uintptr, flags uint64) int32
	base      func(b uintptr) uintptr
	stride    func(b uintptr) uint64
	device    func() uintptr
	keyIOSurf objc.ID
	keyMetal  objc.ID
}

func loadTestLib(t *testing.T) *testLib {
	t.Helper()
	if err := Load(); err != nil {
		t.Fatal(err)
	}
	if err := objcx.Init(); err != nil {
		t.Fatal(err)
	}
	cv, err := dl.OpenFramework("CoreVideo")
	if err != nil {
		t.Fatal(err)
	}
	mtl, err := dl.OpenFramework("Metal")
	if err != nil {
		t.Fatal(err)
	}
	l := &testLib{}
	for _, b := range []struct {
		lib    *dl.Lib
		fptr   any
		symbol string
	}{
		{cv, &l.create, "CVPixelBufferCreate"}, {cv, &l.lock, "CVPixelBufferLockBaseAddress"},
		{cv, &l.unlock, "CVPixelBufferUnlockBaseAddress"}, {cv, &l.base, "CVPixelBufferGetBaseAddress"},
		{cv, &l.stride, "CVPixelBufferGetBytesPerRow"}, {mtl, &l.device, "MTLCreateSystemDefaultDevice"},
	} {
		if err := b.lib.Bind(b.fptr, b.symbol); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		out    *objc.ID
		symbol string
	}{{&l.keyIOSurf, "kCVPixelBufferIOSurfacePropertiesKey"}, {&l.keyMetal, "kCVPixelBufferMetalCompatibilityKey"}} {
		addr, err := cv.Symbol(c.symbol)
		if err != nil {
			t.Fatal(err)
		}
		*c.out = *(*objc.ID)(dl.Pointer(addr))
	}
	return l
}

// buffer makes a pixel buffer of the format, in an IOSurface that Metal can read when surface is set, filled with the bytes
// of pattern, and releases it at the end of the test.
func (l *testLib) buffer(t *testing.T, w, h int, format uint32, surface bool, pattern func(x, y int) [4]byte) PixelBuffer {
	t.Helper()
	var attrs objc.ID
	if surface {
		props := objcx.NewDictionary(nil, nil)
		yes := objcx.NewNumberBool(true)
		attrs = objcx.NewDictionary([]objc.ID{l.keyIOSurf, l.keyMetal}, []objc.ID{props, yes})
		objcx.Release(props)
		objcx.Release(yes)
		defer objcx.Release(attrs)
	}
	var ref uintptr
	if st := l.create(0, uint64(w), uint64(h), format, uintptr(attrs), &ref); st != 0 || ref == 0 {
		t.Fatalf("CVPixelBufferCreate: %d", st)
	}
	b := PixelBuffer(ref)
	t.Cleanup(b.Release)
	if pattern != nil {
		if st := l.lock(ref, 0); st != 0 {
			t.Fatalf("CVPixelBufferLockBaseAddress: %d", st)
		}
		stride := int(l.stride(ref))
		pix := unsafe.Slice((*byte)(dl.Pointer(l.base(ref))), stride*h)
		for y := range h {
			for x := range w {
				copy(pix[y*stride+x*4:], func() []byte { p := pattern(x, y); return p[:] }())
			}
		}
		l.unlock(ref, 0)
	}
	return b
}

func TestPixelBufferReadsItsPixels(t *testing.T) {
	l := loadTestLib(t)
	objcx.WithPool(func() {
		b := l.buffer(t, 5, 3, FormatBGRA, true, func(x, y int) [4]byte { return [4]byte{byte(x), byte(y), 7, 255} })
		if w, h := b.Size(); w != 5 || h != 3 {
			t.Errorf("Size() = %dx%d, want 5x3", w, h)
		}
		if b.Format() != FormatBGRA {
			t.Errorf("Format() = %#x, want BGRA", b.Format())
		}
		calls := 0
		err := b.ReadBGRA(func(pix []byte, stride int) {
			calls++
			if stride < 5*4 || len(pix) != stride*3 {
				t.Errorf("stride %d, %d bytes, want rows of at least 20 bytes", stride, len(pix))
				return
			}
			for y := range 3 {
				for x := range 5 {
					if got := pix[y*stride+x*4 : y*stride+x*4+4]; got[0] != byte(x) || got[1] != byte(y) || got[2] != 7 {
						t.Fatalf("pixel %d,%d = %v", x, y, got)
					}
				}
			}
		})
		if err != nil || calls != 1 {
			t.Errorf("ReadBGRA: %v, %d calls", err, calls)
		}
		if b2 := b.Retain(); b2 != b {
			t.Error("Retain gave another buffer")
		} else {
			b2.Release()
		}
	})
}

func TestTextureCacheWrapsAPixelBuffer(t *testing.T) {
	l := loadTestLib(t)
	objcx.WithPool(func() {
		dev := objc.ID(l.device())
		if dev == 0 {
			t.Skip("no Metal device")
		}
		defer objcx.Release(dev)
		cache, err := NewTextureCache(uintptr(dev))
		if err != nil {
			t.Fatal(err)
		}
		defer cache.Close()
		b := l.buffer(t, 64, 32, FormatBGRA, true, func(x, y int) [4]byte { return [4]byte{1, 2, 3, 255} })
		tex, err := cache.Texture(b, mtlPixelFormatBGRA8Unorm)
		if err != nil {
			t.Fatal(err)
		}
		mt := objc.ID(tex.Metal())
		if mt == 0 {
			t.Fatal("the texture has no Metal texture")
		}
		w, h := objc.Send[uint64](mt, objcx.Sel("width")), objc.Send[uint64](mt, objcx.Sel("height"))
		format := objc.Send[uint64](mt, objcx.Sel("pixelFormat"))
		if w != 64 || h != 32 || format != mtlPixelFormatBGRA8Unorm {
			t.Errorf("the Metal texture is %dx%d of format %d, want 64x32 BGRA8Unorm", w, h, format)
		}
		if objc.Send[uintptr](mt, objcx.Sel("iosurface")) == 0 {
			t.Error("the Metal texture does not share the buffer's IOSurface")
		}
		tex.Release()
		cache.Flush()
	})
}

func TestCoreVideoErrors(t *testing.T) {
	l := loadTestLib(t)
	tests := []struct {
		name  string
		call  func(t *testing.T) error
		route string
	}{
		{"a buffer that is not BGRA", func(t *testing.T) error {
			return l.buffer(t, 4, 4, formatOneComponent8, false, nil).ReadBGRA(func([]byte, int) {})
		}, "PixelBuffer.ReadBGRA.CoreVideoFailed"},
		{"a cache of no device", func(*testing.T) error {
			_, err := NewTextureCache(0)
			return err
		}, "NewTextureCache.CoreVideoFailed"},
		{"a buffer that Metal cannot read", func(t *testing.T) error {
			dev := objc.ID(l.device())
			if dev == 0 {
				t.Skip("no Metal device")
			}
			defer objcx.Release(dev)
			cache, err := NewTextureCache(uintptr(dev))
			if err != nil {
				t.Fatal(err)
			}
			defer cache.Close()
			_, err = cache.Texture(l.buffer(t, 4, 4, FormatBGRA, false, nil), mtlPixelFormatBGRA8Unorm)
			return err
		}, "TextureCache.Texture.CoreVideoFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			objcx.WithPool(func() { err = tt.call(t) })
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["call"] == nil {
				t.Errorf("metadata %v, want the call", appErr.Metadata)
			}
		})
	}
}
