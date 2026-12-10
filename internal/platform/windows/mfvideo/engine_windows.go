//go:build windows

package mfvideo

import (
	"net/url"
	"path"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/windows/uia/callshim"
	"github.com/rm4n0s/glutter/internal/platform/windows/win32"
	"github.com/rm4n0s/glutter/ui"
)

// New returns the video player of Windows.
//
// Flutter: no counterpart
func New() *Video { return &Video{sys: mfSystem{}} }

// mfSystem makes Media Foundation's media engines.
type mfSystem struct{}

// installMediaFeaturePack says what an N edition of Windows, which has no Media Foundation, needs.
const installMediaFeaturePack = "the Media Feature Pack of Windows (Settings, Apps, Optional features)"

// enter puts the thread in COM's multithreaded apartment, where the engine and its callbacks are free-threaded, and starts Media
// Foundation.
func (mfSystem) enter() (func(), error) {
	if hr := win32.CoInitializeExHR(win32.COInitMultithreaded); hr.Failed() {
		return nil, errors.New(platform.TagVideoUnsupported, "the player's thread cannot use COM", "platform", platformName,
			"codec", "", "hresult", hr.String())
	}
	if hr := startMediaFoundation(); hr.Failed() {
		win32.CoUninitialize()
		return nil, errors.New(platform.TagVideoUnsupported, "Windows has no Media Foundation", "platform", platformName,
			"codec", "", "install", installMediaFeaturePack, "hresult", hr.String())
	}
	return win32.CoUninitialize, nil
}

// startMediaFoundation starts Media Foundation once for the process, which keeps it to the end (like sharedNotifyEnv, state
// that Windows forces): MFShutdown waits for the pending work of every engine, and under Wine it waits for good for an engine
// that was shut down while it loaded its source (step 84.5 found it with players closed as soon as they were opened).
var startMediaFoundation = sync.OnceValue(win32.MFStartup)

// open makes a media engine in frame-server mode (a callback and an output format, no window, no DXGI manager) with the
// imaging component's factory for its frames, and gives it the source. The engine opens the source in the background: what it
// finds comes as events.
func (mfSystem) open(src platform.VideoSource, events func(event, param1, param2 uint32)) (engine, error) {
	env, err := sharedNotifyEnv()
	if err != nil {
		cause := ""
		if appErr, ok := errors.FromError(err); ok {
			cause = appErr.Tag
		}
		return nil, errors.New(platform.TagVideoUnsupported, "the callback of the media engine could not be made", "platform",
			platformName, "codec", "", "cause", cause)
	}
	factory, hr := win32.CoCreateInstanceHR(&win32.CLSIDMFMediaEngineClassFactory, &win32.IIDMFMediaEngineClassFactory,
		win32.CLSCTXInprocServer)
	if hr.Failed() {
		return nil, errors.New(platform.TagVideoUnsupported, "Windows has no media engine", "platform", platformName, "codec", "",
			"install", installMediaFeaturePack, "hresult", hr.String())
	}
	defer factory.Release()
	attrs, hr := win32.MFCreateAttributes(2)
	if hr.Failed() {
		return nil, errors.New(platform.TagVideoUnsupported, "the attributes of the media engine could not be made", "platform",
			platformName, "codec", "", "hresult", hr.String())
	}
	defer attrs.Release()
	cb, err := env.host.NewObject(&notifyTarget{events: events}, env.typ)
	if err != nil {
		return nil, errors.New(platform.TagVideoUnsupported, "the callback of the media engine could not be made", "platform",
			platformName, "codec", "")
	}
	defer cb.Release() // the attributes and the engine keep their own references
	if hr := win32.FromResult(attrs.Call(win32.IMFAttributesSetUnknown, uintptr(unsafe.Pointer(&win32.MFMediaEngineCallback)), cb.Ptr())); hr.Failed() {
		return nil, errors.New(platform.TagVideoUnsupported, "the media engine does not take its callback", "platform",
			platformName, "codec", "", "hresult", hr.String())
	}
	if hr := win32.FromResult(attrs.Call(win32.IMFAttributesSetUINT32, uintptr(unsafe.Pointer(&win32.MFMediaEngineVideoOutputFormat)),
		win32.DXGIFormatB8G8R8A8Unorm)); hr.Failed() {
		return nil, errors.New(platform.TagVideoUnsupported, "the media engine does not take its output format", "platform",
			platformName, "codec", "", "hresult", hr.String())
	}
	var ptr uintptr
	if hr := win32.FromResult(factory.Call(win32.IMFMediaEngineClassFactoryCreateInstance, 0, attrs.Ptr(),
		uintptr(unsafe.Pointer(&ptr)))); hr.Failed() {
		return nil, errors.New(platform.TagVideoUnsupported, "Windows did not make a media engine", "platform", platformName,
			"codec", "", "hresult", hr.String())
	}
	e := &mfEngine{eng: win32.ObjectFromPtr(ptr)}
	wic, hr := win32.CoCreateInstanceHR(&win32.CLSIDWICImagingFactory, &win32.IIDWICImagingFactory, win32.CLSCTXInprocServer)
	if hr.Failed() {
		e.close()
		return nil, errors.New(platform.TagVideoUnsupported, "Windows has no imaging component for the frames", "platform",
			platformName, "codec", "", "hresult", hr.String())
	}
	e.wic = wic
	if err := e.setSource(src); err != nil {
		e.close()
		return nil, err
	}
	return e, nil
}

// mfEngine is one media engine and the bitmap that its frames are copied into.
type mfEngine struct {
	eng, wic, bitmap win32.Object
	bw, bh           int
}

// setSource gives the engine its source: the bytes of an asset through a byte stream in memory (named by the asset's
// extension, which tells the engine its container), a file by its file URL, and a URL as it is. It fails with VideoOpenFailed.
func (e *mfEngine) setSource(src platform.VideoSource) error {
	if src.Kind == platform.VideoSourceAsset {
		stream, hr := win32.SHCreateMemStream(src.Data)
		if hr.Failed() {
			return errors.New(platform.TagVideoOpenFailed, "the asset could not be put in a stream", "platform", platformName,
				"source", src.URI, "reason", "memory", "hresult", hr.String())
		}
		defer stream.Release()
		bs, hr := win32.MFCreateByteStreamOnStream(stream)
		if hr.Failed() {
			return errors.New(platform.TagVideoOpenFailed, "the asset could not be put in a byte stream", "platform", platformName,
				"source", src.URI, "reason", "byte stream", "hresult", hr.String())
		}
		defer bs.Release()
		var ex uintptr
		if hr := win32.FromResult(e.eng.Call(win32.IUnknownQueryInterface, uintptr(unsafe.Pointer(&win32.IIDMFMediaEngineEx)),
			uintptr(unsafe.Pointer(&ex)))); hr.Failed() {
			return errors.New(platform.TagVideoOpenFailed, "the media engine cannot read a byte stream", "platform", platformName,
				"source", src.URI, "reason", "no IMFMediaEngineEx", "hresult", hr.String())
		}
		engEx := win32.ObjectFromPtr(ex)
		defer engEx.Release()
		name, err := win32.SysAllocString("asset" + path.Ext(src.URI))
		if err != nil {
			return errors.New(platform.TagVideoOpenFailed, "the name of the asset could not be copied", "platform", platformName,
				"source", src.URI, "reason", "memory")
		}
		defer win32.SysFreeString(name)
		if hr := win32.FromResult(engEx.Call(win32.IMFMediaEngineExSetSourceFromByteStream, bs.Ptr(), name)); hr.Failed() {
			return errors.New(platform.TagVideoOpenFailed, "the media engine refused the asset", "platform", platformName,
				"source", src.URI, "reason", "SetSourceFromByteStream", "hresult", hr.String())
		}
		return nil
	}
	uri := src.URI
	if src.Kind == platform.VideoSourceFile {
		uri = (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(src.URI)}).String()
	}
	bstr, err := win32.SysAllocString(uri)
	if err != nil {
		return errors.New(platform.TagVideoOpenFailed, "the URL of the source could not be copied", "platform", platformName,
			"source", src.URI, "reason", "memory")
	}
	defer win32.SysFreeString(bstr)
	if hr := win32.FromResult(e.eng.Call(win32.IMFMediaEngineSetSource, bstr)); hr.Failed() {
		return errors.New(platform.TagVideoOpenFailed, "the media engine refused the source", "platform", platformName,
			"source", src.URI, "reason", "SetSource", "hresult", hr.String())
	}
	return nil
}

func (e *mfEngine) play() error {
	if hr := win32.FromResult(e.eng.Call(win32.IMFMediaEnginePlay)); hr.Failed() {
		return errors.New(platform.TagVideoPlaybackFailed, "the media engine does not play", "platform", platformName,
			"reason", "IMFMediaEngine::Play", "hresult", hr.String())
	}
	return nil
}

func (e *mfEngine) pause() error {
	if hr := win32.FromResult(e.eng.Call(win32.IMFMediaEnginePause)); hr.Failed() {
		return errors.New(platform.TagVideoPlaybackFailed, "the media engine does not pause", "platform", platformName,
			"reason", "IMFMediaEngine::Pause", "hresult", hr.String())
	}
	return nil
}

// seek calls SetCurrentTime, whose time is a double, through the shim that puts it in its floating-point register (SPEC §25.2).
func (e *mfEngine) seek(at time.Duration) error {
	fn := e.eng.Method(win32.IMFMediaEngineSetCurrentTime)
	if hr := win32.FromResult(callshim.Call(fn, e.eng.Ptr(), at.Seconds(), 0, 0)); hr.Failed() {
		return errors.New(platform.TagVideoPlaybackFailed, "the media engine does not seek", "platform", platformName,
			"reason", "IMFMediaEngine::SetCurrentTime", "hresult", hr.String())
	}
	return nil
}

func (e *mfEngine) setLoop(loop bool) error {
	var b uintptr
	if loop {
		b = 1
	}
	if hr := win32.FromResult(e.eng.Call(win32.IMFMediaEngineSetLoop, b)); hr.Failed() {
		return errors.New(platform.TagVideoPlaybackFailed, "the media engine does not loop", "platform", platformName,
			"reason", "IMFMediaEngine::SetLoop", "hresult", hr.String())
	}
	return nil
}

func (e *mfEngine) setVolume(volume float64) error {
	fn := e.eng.Method(win32.IMFMediaEngineSetVolume)
	if hr := win32.FromResult(callshim.Call(fn, e.eng.Ptr(), volume, 0, 0)); hr.Failed() {
		return errors.New(platform.TagVideoPlaybackFailed, "the media engine does not set the volume", "platform", platformName,
			"reason", "IMFMediaEngine::SetVolume", "hresult", hr.String())
	}
	return nil
}

func (e *mfEngine) setRate(rate float64) error {
	fn := e.eng.Method(win32.IMFMediaEngineSetPlaybackRate)
	if hr := win32.FromResult(callshim.Call(fn, e.eng.Ptr(), rate, 0, 0)); hr.Failed() {
		return errors.New(platform.TagVideoPlaybackFailed, "the media engine does not set the speed", "platform", platformName,
			"reason", "IMFMediaEngine::SetPlaybackRate", "hresult", hr.String())
	}
	return nil
}

// info reads the size of the frames, and the length from the range that the engine can seek in: GetDuration returns a double,
// which syscall does not read on arm64, while IMFMediaTimeRange::GetEnd writes it through a pointer.
func (e *mfEngine) info() (w, h int, duration time.Duration) {
	var cx, cy uint32
	e.eng.Call(win32.IMFMediaEngineGetNativeVideoSize, uintptr(unsafe.Pointer(&cx)), uintptr(unsafe.Pointer(&cy)))
	if ranges := e.ranges(win32.IMFMediaEngineGetSeekable); len(ranges) > 0 {
		duration = ranges[len(ranges)-1].End
	}
	return int(cx), int(cy), duration
}

func (e *mfEngine) buffered() []platform.VideoRange { return e.ranges(win32.IMFMediaEngineGetBuffered) }

// ranges reads the IMFMediaTimeRange that the method at index gives.
func (e *mfEngine) ranges(index int) []platform.VideoRange {
	var ptr uintptr
	if hr := win32.FromResult(e.eng.Call(index, uintptr(unsafe.Pointer(&ptr)))); hr.Failed() || ptr == 0 {
		return nil
	}
	tr := win32.ObjectFromPtr(ptr)
	defer tr.Release()
	n := int(uint32(tr.Call(win32.IMFMediaTimeRangeGetLength)))
	out := make([]platform.VideoRange, 0, n)
	for i := range n {
		var start, end float64
		if win32.FromResult(tr.Call(win32.IMFMediaTimeRangeGetStart, uintptr(i), uintptr(unsafe.Pointer(&start)))).Failed() ||
			win32.FromResult(tr.Call(win32.IMFMediaTimeRangeGetEnd, uintptr(i), uintptr(unsafe.Pointer(&end)))).Failed() {
			continue
		}
		out = append(out, platform.VideoRange{Start: seconds(start), End: seconds(end)})
	}
	return out
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// tick asks whether a new frame is ready (S_OK) and its time, in units of 100 ns.
func (e *mfEngine) tick() (time.Duration, bool) {
	var pts int64
	if win32.FromResult(e.eng.Call(win32.IMFMediaEngineOnVideoStreamTick, uintptr(unsafe.Pointer(&pts)))) != win32.SOK {
		return 0, false
	}
	return time.Duration(pts) * 100, true
}

// frame copies the frame into the bitmap (made again when the size changes) and from there into a new image.
func (e *mfEngine) frame(w, h int) *ui.Image {
	if e.bitmap.IsNil() || e.bw != w || e.bh != h {
		if !e.bitmap.IsNil() {
			e.bitmap.Release()
			e.bitmap = win32.Object{}
		}
		var ptr uintptr
		if win32.FromResult(e.wic.Call(win32.IWICImagingFactoryCreateBitmap, uintptr(w), uintptr(h),
			uintptr(unsafe.Pointer(&win32.GUIDWICPixelFormat32bppBGRA)), win32.WICBitmapCacheOnLoad,
			uintptr(unsafe.Pointer(&ptr)))).Failed() {
			return nil
		}
		e.bitmap, e.bw, e.bh = win32.ObjectFromPtr(ptr), w, h
	}
	dst := win32.Rect{Right: int32(w), Bottom: int32(h)}
	if win32.FromResult(e.eng.Call(win32.IMFMediaEngineTransferVideoFrame, e.bitmap.Ptr(), 0, uintptr(unsafe.Pointer(&dst)), 0)).Failed() {
		return nil
	}
	rc := win32.WICRect{Width: int32(w), Height: int32(h)}
	var lockPtr uintptr
	if win32.FromResult(e.bitmap.Call(win32.IWICBitmapLock, uintptr(unsafe.Pointer(&rc)), win32.WICBitmapLockRead,
		uintptr(unsafe.Pointer(&lockPtr)))).Failed() {
		return nil
	}
	lock := win32.ObjectFromPtr(lockPtr)
	defer lock.Release()
	var stride, size uint32
	var data uintptr
	if win32.FromResult(lock.Call(win32.IWICBitmapLockGetStride, uintptr(unsafe.Pointer(&stride)))).Failed() ||
		win32.FromResult(lock.Call(win32.IWICBitmapLockGetDataPointer, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)))).Failed() ||
		data == 0 {
		return nil
	}
	return imageOfBGRA(win32.Bytes(data, int(size)), int(stride), w, h)
}

// close shuts the engine down (it lets go of its callback and stops its threads) and releases it and the bitmap.
func (e *mfEngine) close() {
	if !e.eng.IsNil() {
		e.eng.Call(win32.IMFMediaEngineShutdown)
		e.eng.Release()
		e.eng = win32.Object{}
	}
	for _, o := range []*win32.Object{&e.bitmap, &e.wic} {
		if !o.IsNil() {
			o.Release()
			*o = win32.Object{}
		}
	}
}
