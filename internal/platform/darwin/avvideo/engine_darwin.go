//go:build darwin

package avvideo

import (
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/darwin"
	"github.com/rm4n0s/glutter/internal/platform/darwin/corevideo"
	"github.com/rm4n0s/glutter/internal/platform/darwin/dl"
	"github.com/rm4n0s/glutter/internal/platform/darwin/objcx"
	"github.com/rm4n0s/glutter/ui"
)

// New makes the video player of macOS ("macos") or iOS ("ios"): AVFoundation's.
//
// Flutter: no counterpart
func New(platformName string) *Video { return newVideo(platformName, avSystem{name: platformName}) }

// headerFieldsKey is the option of AVURLAsset that gives the headers of the HTTP requests of a URL (AVURLAssetHTTPHeaderFieldsKey,
// which the SDK does not declare; video_player_avfoundation uses it too).
const headerFieldsKey = "AVURLAssetHTTPHeaderFieldsKey"

// avLib is what the engine needs of AVFoundation, Core Media and Quartz Core, loaded once.
type avLib struct {
	currentMediaTime func() float64
	mediaSubType     func(desc uintptr) uint32
	// The constants of the frameworks: AVMediaTypeVideo, and the keys of the attributes of the output's pixel buffers.
	mediaTypeVideo, keyFormat, keyIOSurface, keyMetal objc.ID
}

// loadAV loads the frameworks. A failure is the tag VideoUnsupported (with the tag of dl's error as its cause): the system
// has no AVFoundation.
func loadAV(platformName string) (*avLib, error) {
	r := loadAVOnce()
	if err := r.err; err != nil {
		cause := ""
		if appErr, ok := errors.FromError(err); ok {
			cause = appErr.Tag
		}
		return nil, errors.New(platform.TagVideoUnsupported, "the system has no AVFoundation", "platform", platformName,
			"codec", "", "cause", cause, "missing", r.missing)
	}
	return r.l, nil
}

// avLoad is what loading the frameworks gave: the library, or what was missing and dl's error.
type avLoad struct {
	l       *avLib
	missing string
	err     error
}

// loadAVOnce loads the frameworks once.
var loadAVOnce = sync.OnceValue(func() avLoad {
	if err := corevideo.Load(); err != nil {
		return avLoad{missing: "CoreVideo", err: err}
	}
	l := new(avLib)
	libs := map[string]*dl.Lib{}
	for _, name := range []string{"AVFoundation", "CoreMedia", "QuartzCore", "CoreVideo"} {
		lib, err := dl.OpenFramework(name)
		if err != nil {
			return avLoad{missing: name, err: err}
		}
		libs[name] = lib
	}
	if err := libs["QuartzCore"].Bind(&l.currentMediaTime, "CACurrentMediaTime"); err != nil {
		return avLoad{missing: "CACurrentMediaTime", err: err}
	}
	if err := libs["CoreMedia"].Bind(&l.mediaSubType, "CMFormatDescriptionGetMediaSubType"); err != nil {
		return avLoad{missing: "CMFormatDescriptionGetMediaSubType", err: err}
	}
	for _, c := range []struct {
		lib    string
		symbol string
		out    *objc.ID
	}{
		{"AVFoundation", "AVMediaTypeVideo", &l.mediaTypeVideo},
		{"CoreVideo", "kCVPixelBufferPixelFormatTypeKey", &l.keyFormat},
		{"CoreVideo", "kCVPixelBufferIOSurfacePropertiesKey", &l.keyIOSurface},
		{"CoreVideo", "kCVPixelBufferMetalCompatibilityKey", &l.keyMetal},
	} {
		addr, err := libs[c.lib].Symbol(c.symbol)
		if err != nil {
			return avLoad{missing: c.symbol, err: err}
		}
		*c.out = *(*objc.ID)(dl.Pointer(addr))
	}
	return avLoad{l: l}
})

// avSystem makes AVFoundation's engines.
type avSystem struct{ name string }

// prepare implements system: an autorelease pool around fn.
func (avSystem) prepare(fn func()) { objcx.WithPool(fn) }

// open implements system: an AVURLAsset of the file or the URL (with the source's headers), its AVPlayerItem and an AVPlayer.
// The item reads the source while the player's goroutine waits for its status.
func (s avSystem) open(src platform.VideoSource) (engine, error) {
	l, err := loadAV(s.name)
	if err != nil {
		return nil, err
	}
	var url objc.ID
	if src.Kind == platform.VideoSourceFile {
		url = objcx.NewFileURL(src.URI)
	} else {
		url = objcx.NewURL(src.URI)
	}
	if url == 0 {
		return nil, errors.New(platform.TagVideoOpenFailed, "the URL is not one", "platform", s.name, "source", src.URI,
			"reason", "NSURL refused it")
	}
	defer objcx.Release(url)
	var opts objc.ID
	if src.Kind == platform.VideoSourceNetwork && len(src.HTTPHeaders) > 0 {
		var keys, values []objc.ID
		for k, v := range src.HTTPHeaders {
			keys, values = append(keys, objcx.NewString(k)), append(values, objcx.NewString(v))
		}
		headers := objcx.NewDictionary(keys, values)
		for i := range keys {
			objcx.Release(keys[i])
			objcx.Release(values[i])
		}
		key := objcx.NewString(headerFieldsKey)
		opts = objcx.NewDictionary([]objc.ID{key}, []objc.ID{headers})
		objcx.Release(key)
		objcx.Release(headers)
		defer objcx.Release(opts)
	}
	e := &avEngine{l: l}
	e.asset = objcx.Retain(objc.ID(objcx.MustClass("AVURLAsset")).Send(objcx.Sel("URLAssetWithURL:options:"), url, opts))
	if e.asset == 0 {
		return nil, errors.New(platform.TagVideoOpenFailed, "AVFoundation made no asset of the source", "platform", s.name,
			"source", src.URI, "reason", "AVURLAsset")
	}
	e.item = objcx.Retain(objc.ID(objcx.MustClass("AVPlayerItem")).Send(objcx.Sel("playerItemWithAsset:"), e.asset))
	e.player = objcx.Retain(objc.ID(objcx.MustClass("AVPlayer")).Send(objcx.Sel("playerWithPlayerItem:"), e.item))
	format := objcx.NewNumberInt(corevideo.FormatBGRA)
	surface := objcx.NewDictionary(nil, nil)
	metal := objcx.NewNumberBool(true)
	attrs := objcx.NewDictionary([]objc.ID{l.keyFormat, l.keyIOSurface, l.keyMetal}, []objc.ID{format, surface, metal})
	objcx.Release(format)
	objcx.Release(surface)
	objcx.Release(metal)
	e.output = objc.ID(objcx.MustClass("AVPlayerItemVideoOutput")).Send(objcx.Sel("alloc")).
		Send(objcx.Sel("initWithPixelBufferAttributes:"), attrs)
	objcx.Release(attrs)
	if e.item == 0 || e.player == 0 || e.output == 0 {
		e.close()
		return nil, errors.New(platform.TagVideoOpenFailed, "AVFoundation made no player of the source", "platform", s.name,
			"source", src.URI, "reason", "AVPlayer")
	}
	return e, nil
}

// avEngine is an AVPlayer, its item and asset, and the output of its frames.
type avEngine struct {
	l                           *avLib
	asset, item, player, output objc.ID
	added                       bool
}

var _ engine = (*avEngine)(nil)

func (e *avEngine) status() int { return int(objc.Send[int64](e.item, objcx.Sel("status"))) }

// failure implements engine: the item's error, the error under it, and the codec of the video's track when the asset has
// read its tracks.
func (e *avEngine) failure() failure {
	var f failure
	if nserr := e.item.Send(objcx.Sel("error")); nserr != 0 {
		f.domain = objcx.String(nserr.Send(objcx.Sel("domain")))
		f.code = objc.Send[int64](nserr, objcx.Sel("code"))
		f.description = objcx.String(nserr.Send(objcx.Sel("localizedDescription")))
		f.reason = objcx.String(nserr.Send(objcx.Sel("localizedFailureReason")))
		key := objcx.NewString("NSUnderlyingError")
		under := nserr.Send(objcx.Sel("userInfo")).Send(objcx.Sel("objectForKey:"), key)
		objcx.Release(key)
		if under != 0 {
			f.underDomain = objcx.String(under.Send(objcx.Sel("domain")))
			f.underCode = objc.Send[int64](under, objcx.Sel("code"))
		}
	}
	if track := e.videoTrack(); track != 0 {
		f.codec = e.trackCodec(track)
	}
	return f
}

// trackCodec is the name of the codec of a track, from its first format description, or "".
func (e *avEngine) trackCodec(track objc.ID) string {
	descs := track.Send(objcx.Sel("formatDescriptions"))
	if objcx.ArrayCount(descs) == 0 {
		return ""
	}
	return codecName(e.l.mediaSubType(uintptr(objcx.ArrayAt(descs, 0))))
}

// decodable implements engine: the video track's isDecodable. The iOS Simulator readies an item of MPEG-2 and never decodes a
// frame of it, without an error; the track says that it has no decoder.
func (e *avEngine) decodable() (ok bool, codec string) {
	track := e.videoTrack()
	if track == 0 || !objc.Send[bool](track, objcx.Sel("respondsToSelector:"), objcx.Sel("isDecodable")) {
		return true, ""
	}
	if objc.Send[bool](track, objcx.Sel("isDecodable")) {
		return true, ""
	}
	return false, e.trackCodec(track)
}

// videoTrack is the first video track of the asset, or 0 (it does not load the tracks: they are read once the item is ready
// or has failed).
func (e *avEngine) videoTrack() objc.ID {
	tracks := e.asset.Send(objcx.Sel("tracksWithMediaType:"), e.l.mediaTypeVideo)
	if tracks == 0 || objcx.ArrayCount(tracks) == 0 {
		return 0
	}
	return objcx.ArrayAt(tracks, 0)
}

// info implements engine: the natural size of the video track turned by its preferred transform, and the asset's duration
// (the item's may be indefinite).
func (e *avEngine) info() (w, h int, duration time.Duration) {
	duration = objc.Send[cmTime](e.asset, objcx.Sel("duration")).duration()
	track := e.videoTrack()
	if track == 0 {
		size := objc.Send[darwin.CGSize](e.item, objcx.Sel("presentationSize"))
		return int(size.Width + 0.5), int(size.Height + 0.5), duration
	}
	size := objc.Send[darwin.CGSize](track, objcx.Sel("naturalSize"))
	w, h = turned(size.Width, size.Height, objc.Send[cgAffineTransform](track, objcx.Sel("preferredTransform")))
	return w, h, duration
}

// start implements engine: a video whose track turns gets a video composition of the asset's properties, which turns its
// frames, and the item gets the output.
func (e *avEngine) start() {
	if e.added {
		return
	}
	e.added = true
	if track := e.videoTrack(); track != 0 && !objc.Send[cgAffineTransform](track, objcx.Sel("preferredTransform")).identity() {
		comp := objc.ID(objcx.MustClass("AVVideoComposition")).Send(objcx.Sel("videoCompositionWithPropertiesOfAsset:"), e.asset)
		if comp != 0 {
			e.item.Send(objcx.Sel("setVideoComposition:"), comp)
		}
	}
	e.item.Send(objcx.Sel("addOutput:"), e.output)
}

func (e *avEngine) setRate(rate float64) { e.player.Send(objcx.Sel("setRate:"), float32(rate)) }

func (e *avEngine) seek(at time.Duration, toEnd bool) {
	tol := cmTime{Value: 0, Timescale: 1, Flags: cmTimeValid}
	if toEnd {
		// A seek to the end with no tolerance never ends (video_player_avfoundation, flutter/flutter#124475).
		tol = cmTime{Value: 1, Timescale: 1000, Flags: cmTimeValid}
	}
	e.player.Send(objcx.Sel("seekToTime:toleranceBefore:toleranceAfter:"), timeOf(at), tol, tol)
}

func (e *avEngine) setVolume(volume float64) { e.player.Send(objcx.Sel("setVolume:"), float32(volume)) }

func (e *avEngine) now() time.Duration {
	return objc.Send[cmTime](e.player, objcx.Sel("currentTime")).duration()
}

func (e *avEngine) waiting() bool {
	return objc.Send[int64](e.player, objcx.Sel("timeControlStatus")) == timeControlWaiting
}

func (e *avEngine) buffered() []platform.VideoRange {
	ranges := e.item.Send(objcx.Sel("loadedTimeRanges"))
	n := objcx.ArrayCount(ranges)
	out := make([]platform.VideoRange, 0, n)
	for i := range n {
		r := objc.Send[cmTimeRange](objcx.ArrayAt(ranges, i), objcx.Sel("CMTimeRangeValue"))
		start := r.Start.duration()
		out = append(out, platform.VideoRange{Start: start, End: start + r.Duration.duration()})
	}
	return out
}

// frame implements engine: the pixel buffer that the output has for the item's time of now, with its time of display.
func (e *avEngine) frame() (frame, time.Duration, bool) {
	at := objc.Send[cmTime](e.output, objcx.Sel("itemTimeForHostTime:"), e.l.currentMediaTime())
	if !objc.Send[bool](e.output, objcx.Sel("hasNewPixelBufferForItemTime:"), at) {
		return nil, 0, false
	}
	var shown cmTime
	buf := objc.Send[uintptr](e.output, objcx.Sel("copyPixelBufferForItemTime:itemTimeForDisplay:"), at, &shown)
	if buf == 0 {
		return nil, 0, false
	}
	if shown.Flags&cmTimeValid == 0 {
		shown = at
	}
	return &avFrame{buf: corevideo.PixelBuffer(buf)}, shown.duration(), true
}

// close implements engine: the player stops and lets the item go, and everything is released.
func (e *avEngine) close() {
	if e.player != 0 {
		e.player.Send(objcx.Sel("pause"))
		e.player.Send(objcx.Sel("replaceCurrentItemWithPlayerItem:"), objc.ID(0))
	}
	if e.added {
		e.item.Send(objcx.Sel("removeOutput:"), e.output)
	}
	for _, id := range []*objc.ID{&e.output, &e.player, &e.item, &e.asset} {
		objcx.Release(*id)
		*id = 0
	}
}

// avFrame is a pixel buffer that the output gave, which the frame owns.
type avFrame struct{ buf corevideo.PixelBuffer }

func (f *avFrame) handle() any { return f.buf }

func (f *avFrame) size() (int, int) { return f.buf.Size() }

func (f *avFrame) release() { f.buf.Release() }

// pixels implements frame: the BGRA buffer read into an RGBA image (a video is opaque, so it is premultiplied as it is).
func (f *avFrame) pixels() *ui.Image {
	w, h := f.buf.Size()
	if w <= 0 || h <= 0 {
		return nil
	}
	out := make([]byte, w*h*4)
	if err := f.buf.ReadBGRA(func(pix []byte, stride int) { bgraToRGBA(out, pix, w, h, stride) }); err != nil {
		return nil
	}
	return ui.NewImageFromRGBA(out, w, h)
}
