//go:build linux && !android

// Package gst is the video player of the Linux desktop (step 84.2, SPEC §34.3): GStreamer's playbin, called through purego,
// with an appsink that takes the frames as RGBA and the system's audio sink (PulseAudio or ALSA, which playbin picks), so that
// GStreamer keeps the picture in step with the sound. A goroutine of each player watches its bus and runs its commands, and
// another pulls its frames; neither touches the framework. The frames are copied into ui.Images; a later step may import the
// decoder's dmabufs without the copy.
//
// Flutter: no counterpart
package gst

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
	"github.com/rm4n0s/glutter/ui"
)

// platformName is the platform in the metadata of the errors.
const platformName = "linux"

// installGStreamer says what to install for GStreamer itself and playbin.
const installGStreamer = "dnf install gstreamer1 gstreamer1-plugins-base; apt install libgstreamer1.0-0 gstreamer1.0-plugins-base"

// pollTimeout is how long a goroutine of a player waits for GStreamer before it looks at its commands and its end again.
const pollTimeout = 10 * time.Millisecond

// Video is the video player of the Linux desktop. GStreamer is loaded by the first Open, so that an app that plays no video
// never loads it.
//
// Flutter: no counterpart
type Video struct {
	once sync.Once
	lib  *library
	err  error
	// audioSink, when not empty, is the factory of the audio sink instead of playbin's choice: the tests play into a fakesink,
	// so that they never touch the sound of the machine.
	audioSink string
	// players counts the players whose pipelines are not released yet.
	players atomic.Int64
}

// New returns the video player of the Linux desktop.
//
// Flutter: no counterpart
func New() *Video { return &Video{} }

// Platform implements platform.Video.
func (v *Video) Platform() string { return platformName }

// Players returns how many players hold a pipeline: those that are open, and those that are closed but still release it.
func (v *Video) Players() int { return int(v.players.Load()) }

// Open implements platform.Video: it makes a playbin of the source and prerolls it. Without GStreamer or playbin it fails with
// VideoUnsupported; a source that is no source, or a file that is not there, fails with VideoOpenFailed. What GStreamer finds
// while it opens the source comes to the sink.
func (v *Video) Open(src platform.VideoSource, sink platform.VideoSink) (platform.VideoPlayer, error) {
	v.once.Do(func() { v.lib, v.err = loadLibrary() })
	if v.err != nil {
		return nil, v.err
	}
	l := v.lib
	for _, f := range []string{"playbin", "appsink", "videoconvert"} {
		if !l.hasFactory(f) {
			return nil, errors.New(tagVideoUnsupported, "GStreamer lacks an element that plays a video", "platform", platformName,
				"codec", "", "install", installGStreamer, "element", f)
		}
	}
	p := &player{v: v, lib: l, sink: sink, src: src, speed: 1, done: make(chan struct{}), ready: make(chan struct{}),
		framesDone: make(chan struct{}), wake: make(chan struct{}, 1)}
	var uri string
	switch src.Kind {
	case platform.VideoSourceFile:
		if !filepath.IsAbs(src.URI) {
			return nil, errors.New(tagVideoOpenFailed, "the path of the file is not absolute", "platform", platformName,
				"source", src.URI, "reason", "relative path")
		}
		if _, err := os.Stat(src.URI); err != nil {
			return nil, errors.NewErr(tagVideoOpenFailed, err).SetMetadata("platform", platformName, "source", src.URI,
				"reason", "the file cannot be read")
		}
		uri = (&url.URL{Scheme: "file", Path: src.URI}).String()
	case platform.VideoSourceAsset:
		// playbin reads a URI: the bytes of the asset go to a temporary file, which the player removes when it closes.
		f, err := os.CreateTemp("", "glutter-video-*"+path.Ext(src.URI))
		if err != nil {
			return nil, errors.NewErr(tagVideoOpenFailed, err).SetMetadata("platform", platformName, "source", src.URI,
				"reason", "the temporary file of the asset cannot be made")
		}
		p.tmpFile = f.Name()
		_, werr := f.Write(src.Data)
		cerr := f.Close()
		if werr == nil {
			werr = cerr
		}
		if werr != nil {
			_ = os.Remove(p.tmpFile)
			return nil, errors.NewErr(tagVideoOpenFailed, werr).SetMetadata("platform", platformName, "source", src.URI,
				"reason", "the temporary file of the asset cannot be written")
		}
		uri = (&url.URL{Scheme: "file", Path: p.tmpFile}).String()
	case platform.VideoSourceNetwork:
		uri = src.URI
	default:
		return nil, errors.New(tagVideoOpenFailed, "the source has no kind", "platform", platformName, "source", src.URI,
			"reason", "no source")
	}

	p.pipeline = l.makeElement("playbin")
	p.appsink = l.makeElement("appsink")
	if p.pipeline == 0 || p.appsink == 0 {
		if p.appsink != 0 {
			l.objectUnref(p.appsink)
		}
		if p.pipeline != 0 {
			l.objectUnref(p.pipeline)
		}
		p.removeTmp()
		return nil, errors.New(tagVideoUnsupported, "GStreamer did not make playbin", "platform", platformName, "codec", "",
			"install", installGStreamer)
	}
	caps := cString("video/x-raw,format=RGBA", l.capsFromString)
	l.appSinkSetCaps(p.appsink, caps)
	l.miniObjectUnref(caps)
	l.appSinkSetMaxBuffers(p.appsink, 2)
	l.appSinkSetDrop(p.appsink, 1)
	l.setString(p.pipeline, "uri", uri)
	l.setElement(p.pipeline, "video-sink", p.appsink) // playbin takes the floating reference
	l.setFlags(p.pipeline, "flags", "GstPlayFlags", playFlags)
	if v.audioSink != "" {
		if a := l.makeElement(v.audioSink); a != 0 {
			if l.hasProperty(a, "sync") {
				l.setBool(a, "sync", true)
			}
			l.setElement(p.pipeline, "audio-sink", a)
		}
	}
	if src.Kind == platform.VideoSourceNetwork && len(src.HTTPHeaders) > 0 {
		p.handle = addHandle(p)
		cString("source-setup", func(sig uintptr) uint64 {
			return l.signalConnectData(p.pipeline, sig, callbacks().sourceSetup, p.handle, 0, 0)
		})
	}
	p.bus = l.elementGetBus(p.pipeline)
	v.players.Add(1)
	l.elementSetState(p.pipeline, statePaused) // a failure comes as an error on the bus
	go p.run()
	go p.pullFrames()
	return p, nil
}

// player is one playbin and its goroutines.
type player struct {
	v    *Video
	lib  *library
	sink platform.VideoSink
	src  platform.VideoSource

	pipeline, appsink, bus uintptr
	tmpFile                string
	handle                 uintptr // the user data of the source-setup callback; 0 without one

	done       chan struct{} // closed by Close
	ready      chan struct{} // closed once Ready was said
	framesDone chan struct{} // closed when pullFrames ends
	wake       chan struct{}

	mu       sync.Mutex // the commands, and the sink's calls with closed
	commands []func()
	closed   bool

	pulling atomic.Bool // the pipeline is asked to play: pullFrames pulls samples, not the preroll
	ended   atomic.Bool // the pipeline ended and does not loop: pullFrames says so once it took the last frame

	posMu    sync.Mutex
	position time.Duration
	seeks    int64 // counts SeekTo, so that a position asked of GStreamer before a seek does not replace the seek's

	// The state of run's goroutine.
	opened, wantPlaying, looping, buffering, failed bool
	speed                                           float64
	pendingSeek                                     time.Duration
	hasPendingSeek                                  bool
	duration                                        time.Duration
	rotation                                        int
	missing                                         []string
}

// tell calls fn with the sink unless the player is closed, one call at a time.
func (p *player) tell(fn func(platform.VideoSink)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		fn(p.sink)
	}
}

// do queues a command for run's goroutine.
func (p *player) do(fn func()) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.commands = append(p.commands, fn)
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Play implements platform.VideoPlayer.
func (p *player) Play() {
	p.do(func() {
		p.wantPlaying = true
		if !p.buffering {
			p.lib.elementSetState(p.pipeline, statePlaying)
			p.pulling.Store(true)
		}
	})
}

// Pause implements platform.VideoPlayer.
func (p *player) Pause() {
	p.do(func() {
		p.wantPlaying = false
		p.lib.elementSetState(p.pipeline, statePaused)
		p.pulling.Store(false)
	})
}

// SeekTo implements platform.VideoPlayer.
func (p *player) SeekTo(at time.Duration) {
	p.posMu.Lock()
	p.seeks++
	p.position = at
	p.posMu.Unlock()
	p.do(func() { p.seek(at) })
}

// SetLooping implements platform.VideoPlayer.
func (p *player) SetLooping(looping bool) { p.do(func() { p.looping = looping }) }

// SetVolume implements platform.VideoPlayer.
func (p *player) SetVolume(volume float64) {
	p.do(func() { p.lib.setDouble(p.pipeline, "volume", min(max(volume, 0), 1)) })
}

// SetSpeed implements platform.VideoPlayer: GStreamer changes the rate with a seek to where the playback is.
func (p *player) SetSpeed(speed float64) {
	p.do(func() {
		if speed <= 0 || speed == p.speed {
			return
		}
		p.speed = speed
		if p.opened {
			p.seek(p.Position())
		}
	})
}

// Position implements platform.VideoPlayer.
func (p *player) Position() time.Duration {
	p.posMu.Lock()
	defer p.posMu.Unlock()
	return p.position
}

// setPosition keeps a position that GStreamer gave, unless a seek came after seeks was read: the seek's position stays.
func (p *player) setPosition(at time.Duration, seeks int64) {
	p.posMu.Lock()
	defer p.posMu.Unlock()
	if p.seeks == seeks {
		p.position = at
	}
}

// Close implements platform.VideoPlayer: the sink is not called after it returns, and run's goroutine releases the pipeline.
func (p *player) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.commands = nil
	p.mu.Unlock()
	close(p.done)
}

// seek goes to a time at the player's speed; before the source is open it is kept for then.
func (p *player) seek(at time.Duration) {
	p.ended.Store(false)
	if !p.opened {
		p.pendingSeek, p.hasPendingSeek = at, true
		return
	}
	p.lib.elementSeek(p.pipeline, p.speed, formatTime, seekFlagFlush|seekFlagAccurate, seekTypeSet, int64(at), seekTypeNone, -1)
}

// run watches the bus and runs the commands until the player is closed, then releases the pipeline.
func (p *player) run() {
	l := p.lib
	for {
		select {
		case <-p.done:
			p.release()
			return
		default:
		}
		p.mu.Lock()
		cmds := p.commands
		p.commands = nil
		p.mu.Unlock()
		for _, c := range cmds {
			c()
		}
		if msg := l.busTimedPop(p.bus, uint64(pollTimeout)); msg != 0 {
			p.onMessage(msg)
			l.miniObjectUnref(msg)
		}
		if p.opened && p.wantPlaying {
			p.posMu.Lock()
			seeks := p.seeks
			p.posMu.Unlock()
			var pos int64
			if l.elementQueryPosition(p.pipeline, formatTime, unsafe.Pointer(&pos)) != 0 && pos >= 0 {
				p.setPosition(time.Duration(pos), seeks)
			}
		}
	}
}

// release ends the pipeline once pullFrames has ended, and removes what the player made.
func (p *player) release() {
	<-p.framesDone
	l := p.lib
	l.elementSetState(p.pipeline, stateNull)
	l.objectUnref(p.bus)
	l.objectUnref(p.pipeline)
	if p.handle != 0 {
		removeHandle(p.handle)
	}
	p.removeTmp()
	p.v.players.Add(-1)
}

func (p *player) removeTmp() {
	if p.tmpFile != "" {
		_ = os.Remove(p.tmpFile)
	}
}

// onMessage reads a message of the bus.
func (p *player) onMessage(msg uintptr) {
	l := p.lib
	switch messageType(msg) {
	case messageError:
		p.busError(msg)
	case messageElement:
		if l.isMissingPluginMessage(msg) != 0 {
			p.missing = append(p.missing, l.takeString(l.missingPluginMessageDescription(msg)))
		}
	case messageTag:
		var tags uintptr
		l.messageParseTag(msg, unsafe.Pointer(&tags))
		if tags != 0 {
			var s uintptr
			if cString("image-orientation", func(t uintptr) int32 { return l.tagListGetString(tags, t, unsafe.Pointer(&s)) }) != 0 {
				switch l.takeString(s) {
				case "rotate-90":
					p.rotation = 90
				case "rotate-180":
					p.rotation = 180
				case "rotate-270":
					p.rotation = 270
				}
			}
			l.miniObjectUnref(tags)
		}
	case messageAsyncDone:
		if !p.opened && !p.failed {
			p.opened = true
			p.sayReady()
		}
	case messageBuffering:
		var percent int32
		l.messageParseBuffer(msg, unsafe.Pointer(&percent))
		switch {
		case percent < 100 && !p.buffering:
			p.buffering = true
			if p.wantPlaying {
				l.elementSetState(p.pipeline, statePaused)
				p.pulling.Store(false)
			}
			p.tell(func(s platform.VideoSink) { s.Buffering(true) })
		case percent >= 100 && p.buffering:
			p.buffering = false
			if p.wantPlaying {
				l.elementSetState(p.pipeline, statePlaying)
				p.pulling.Store(true)
			}
			p.tell(func(s platform.VideoSink) { s.Buffering(false) })
		}
	case messageClockLost:
		if p.wantPlaying {
			l.elementSetState(p.pipeline, statePaused)
			l.elementSetState(p.pipeline, statePlaying)
		}
	case messageEOS:
		if messageSrc(msg) != p.pipeline {
			return
		}
		if p.looping {
			p.seek(0)
			return
		}
		p.ended.Store(true)
	}
}

// sayReady says that the source is open: its size, its length and its rotation, and that a file is loaded whole.
func (p *player) sayReady() {
	l := p.lib
	var dur int64
	if l.elementQueryDuration(p.pipeline, formatTime, unsafe.Pointer(&dur)) != 0 && dur > 0 {
		p.duration = time.Duration(dur)
	}
	info := platform.VideoInfo{Duration: p.duration, Rotation: p.rotation}
	if pad := cString("sink", func(n uintptr) uintptr { return l.elementGetStaticPad(p.appsink, n) }); pad != 0 {
		if caps := l.padGetCurrentCaps(pad); caps != 0 {
			info.Width, info.Height = l.capsSize(caps)
			l.miniObjectUnref(caps)
		}
		l.objectUnref(pad)
	}
	p.tell(func(s platform.VideoSink) {
		s.Ready(info)
		if p.src.Kind != platform.VideoSourceNetwork && p.duration > 0 {
			s.Buffered([]platform.VideoRange{{Start: 0, End: p.duration}})
		}
	})
	close(p.ready)
	if p.hasPendingSeek {
		p.hasPendingSeek = false
		p.seek(p.pendingSeek)
	}
}

// busError turns an error of the bus into the error of the player: before the source is open, a codec without its plugin
// is VideoUnsupported and the rest VideoOpenFailed; afterwards it is VideoPlaybackFailed. The player says nothing after it.
func (p *player) busError(msg uintptr) {
	if p.failed {
		return
	}
	l := p.lib
	var gerr, debug uintptr
	l.messageParseError(msg, unsafe.Pointer(&gerr), unsafe.Pointer(&debug))
	var domain uint32
	var code int32
	reason := ""
	if gerr != 0 {
		e := (*gError)(dl.Pointer(gerr))
		domain, code, reason = e.domain, e.code, dl.GoString(e.message)
		l.errorFree(gerr)
	}
	details := l.takeString(debug)
	p.failed = true
	var err error
	switch {
	case p.opened:
		err = errors.New(tagVideoPlaybackFailed, "the playback cannot go on", "platform", platformName, "reason", reason,
			"details", details)
	case len(p.missing) > 0 || (domain == l.streamErrorQuark() && code == streamErrorCodecNotFound):
		codec := strings.Join(p.missing, ", ")
		err = errors.New(tagVideoUnsupported, "GStreamer has no plugin for the codec of the video", "platform", platformName,
			"codec", codec, "install", installFor(codec), "reason", reason)
	default:
		err = errors.New(tagVideoOpenFailed, "GStreamer cannot open the source", "platform", platformName, "source", p.src.URI,
			"reason", reason, "details", details)
	}
	p.tell(func(s platform.VideoSink) { s.Failed(err) })
}

// installFor says which packages have the GStreamer plugin of a codec that a missing-plugin message describes.
func installFor(codec string) string {
	switch {
	case strings.Contains(codec, "H.264"), strings.Contains(codec, "H.265"), strings.Contains(codec, "AAC"):
		return "dnf install gstreamer1-plugin-openh264 gstreamer1-plugin-libav; apt install gstreamer1.0-libav"
	case strings.Contains(codec, "AV1"):
		return "dnf install gstreamer1-plugins-bad-free; apt install gstreamer1.0-plugins-bad"
	case strings.Contains(codec, "VP8"), strings.Contains(codec, "VP9"), strings.Contains(codec, "Matroska"),
		strings.Contains(codec, "QuickTime"):
		return "dnf install gstreamer1-plugins-good; apt install gstreamer1.0-plugins-good"
	}
	return "dnf install gstreamer1-plugins-good gstreamer1-plugins-bad-free gstreamer1-plugin-libav; " +
		"apt install gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-libav"
}

// capsSize reads the width and the height of the first structure of caps.
func (l *library) capsSize(caps uintptr) (w, h int) {
	s := l.capsGetStructure(caps, 0)
	if s == 0 {
		return 0, 0
	}
	var cw, ch int32
	cString("width", func(f uintptr) int32 { return l.structureGetInt(s, f, unsafe.Pointer(&cw)) })
	cString("height", func(f uintptr) int32 { return l.structureGetInt(s, f, unsafe.Pointer(&ch)) })
	return int(cw), int(ch)
}

// pullFrames takes the frames of the appsink once the source is open, until the player is closed: a sample of the playback,
// or the preroll of a paused pipeline (its first frame, and the frame of a seek). A frame with the time of the frame before it
// is not said again.
func (p *player) pullFrames() {
	defer close(p.framesDone)
	select {
	case <-p.ready:
	case <-p.done:
		return
	}
	l := p.lib
	last := clockTimeNone
	for {
		select {
		case <-p.done:
			return
		default:
		}
		// A pull of a sample in a paused pipeline drops its preroll, so a paused player waits for the preroll (the frame of a
		// seek) and a playing one for the samples, of which the preroll is the first.
		var sample uintptr
		if p.pulling.Load() {
			sample = l.appSinkTryPullSample(p.appsink, uint64(pollTimeout))
		} else {
			sample = l.appSinkTryPullPreroll(p.appsink, uint64(pollTimeout))
		}
		if sample == 0 {
			if p.ended.Load() && l.appSinkIsEOS(p.appsink) != 0 && p.ended.CompareAndSwap(true, false) {
				p.posMu.Lock()
				p.position = p.duration
				p.posMu.Unlock()
				p.tell(func(s platform.VideoSink) { s.Ended() })
			}
			continue
		}
		buf := l.sampleGetBuffer(sample)
		if pts := bufferPTS(buf); buf != 0 && pts != last {
			if img := l.copyFrame(sample, buf); img != nil {
				last = pts
				at := time.Duration(0)
				if seg := l.sampleGetSegment(sample); seg != 0 && pts != clockTimeNone {
					if st := l.segmentToStreamTime(seg, formatTime, pts); st != clockTimeNone {
						at = time.Duration(st)
					}
				}
				p.tell(func(s platform.VideoSink) { s.Frame(img, at) })
			}
		}
		l.miniObjectUnref(sample)
	}
}

// copyFrame copies the RGBA pixels of a sample into an image; nil when the sample has no size or too few bytes.
func (l *library) copyFrame(sample, buf uintptr) *ui.Image {
	caps := l.sampleGetCaps(sample)
	if caps == 0 {
		return nil
	}
	w, h := l.capsSize(caps)
	if w <= 0 || h <= 0 {
		return nil
	}
	var info mapInfo
	if l.bufferMap(buf, unsafe.Pointer(&info), mapRead) == 0 {
		return nil
	}
	defer l.bufferUnmap(buf, unsafe.Pointer(&info))
	stride := int(info.size) / h
	if stride < 4*w {
		return nil
	}
	src := dl.Bytes(info.data, int(info.size))
	pix := make([]byte, 4*w*h)
	for y := range h {
		copy(pix[4*w*y:4*w*(y+1)], src[stride*y:stride*y+4*w])
	}
	return ui.NewImageFromRGBA(pix, w, h)
}

// The tags of the errors of the player: those of package platform.
const (
	tagVideoOpenFailed     = platform.TagVideoOpenFailed
	tagVideoUnsupported    = platform.TagVideoUnsupported
	tagVideoPlaybackFailed = platform.TagVideoPlaybackFailed
)
