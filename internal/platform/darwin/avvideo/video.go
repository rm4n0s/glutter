// Package avvideo is the video player of macOS and iOS (step 88.1, SPEC §34.3): AVFoundation's AVPlayer, which decodes the
// video and plays its sound through the system's audio, with an AVPlayerItemVideoOutput whose frames are CVPixelBuffers in
// IOSurfaces. The frames stay in the platform (platform.VideoHostFrames): the Metal renderer makes a texture of each buffer
// through CVMetalTextureCache, without a copy, and a renderer that cannot (soft) gets the frame's pixels, read once for each
// frame. A goroutine of each player, locked to a thread, makes the player, runs the commands, reads the state of the item and
// asks the output for frames; it never touches the framework. The logic of the player is plain Go over an engine (this file);
// engine_darwin.go is AVFoundation's. AVFoundation tells an item's status through the main run loop, which the app's UI thread
// runs.
//
// Flutter: no counterpart (video_player_avfoundation's FVPVideoPlayer)
package avvideo

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// pollInterval is how often a player asks its output for a new frame and reads the state of its item.
const pollInterval = 4 * time.Millisecond

// seekTimeout is how long a player drops the frames that are far from a seek's time before it takes them again.
const seekTimeout = 2 * time.Second

// After a seek a player takes the first frame whose time is from seekEarly before the seek's time to seekLate after it: the
// output may still give a frame of the time before the seek.
const (
	seekEarly = 50 * time.Millisecond
	seekLate  = 250 * time.Millisecond
)

// The statuses of an item (AVPlayerItemStatus).
const (
	itemUnknown = 0
	itemReady   = 1
	itemFailed  = 2
)

// The codes of AVFoundationErrorDomain that say that the system cannot play the video, rather than that it could not read
// it: AVErrorFileFormatNotRecognized (a container that AVFoundation does not read, such as WebM), AVErrorDecoderNotFound and
// AVErrorContentIsNotAuthorized (protected content).
const (
	avErrorFileFormatNotRecognized = -11828
	avErrorDecoderNotFound         = -11833
	avErrorContentIsNotAuthorized  = -11835
)

// avFoundationErrorDomain is the domain of AVFoundation's errors.
const avFoundationErrorDomain = "AVFoundationErrorDomain"

// engine is one AVPlayer with its item and its output, used only on the goroutine of its player.
type engine interface {
	// status is the status of the item: itemUnknown, itemReady or itemFailed.
	status() int
	// failure describes why the item failed.
	failure() failure
	// info is the size of the frames (turned as the video's track says) and the length of the video, once the item is ready.
	info() (w, h int, duration time.Duration)
	// decodable says, once the item is ready, whether the system has a decoder of the video's track, and its codec when not.
	decodable() (ok bool, codec string)
	// start readies the item, once it is ready, to give frames.
	start()
	// setRate sets the rate of the playback: 0 pauses.
	setRate(rate float64)
	// seek goes to a time with no tolerance; toEnd says that it is the end of the video, which needs some.
	seek(at time.Duration, toEnd bool)
	// setVolume sets the volume of the sound, from 0 to 1.
	setVolume(volume float64)
	// now is the time of the playback.
	now() time.Duration
	// waiting says that the player waits for data to play at its rate.
	waiting() bool
	// buffered is the parts of the source that are loaded.
	buffered() []platform.VideoRange
	// frame takes the new frame of now, if the output has one, with its time; the caller owns it.
	frame() (f frame, at time.Duration, ok bool)
	// close stops the player and releases what it holds.
	close()
}

// frame is a frame that the output gave: a CVPixelBuffer.
type frame interface {
	// handle is what a renderer makes a texture of (a corevideo.PixelBuffer).
	handle() any
	// size is the size of the frame in pixels.
	size() (w, h int)
	// pixels reads the frame into a new image; nil when it cannot.
	pixels() *ui.Image
	// release gives the frame back.
	release()
}

// failure is what AVFoundation says of an item that failed: its error and the error under it, and the codec of the video's
// track when the tracks were read.
type failure struct {
	domain, description, reason string
	code                        int64
	underDomain                 string
	underCode                   int64
	codec                       string
}

// system makes engines: AVFoundation on macOS and iOS (engine_darwin.go), a scripted one in the tests.
type system interface {
	// open makes the engine of a file or a URL (an asset is written to a file first). It fails with VideoUnsupported (no
	// AVFoundation) or VideoOpenFailed.
	open(src platform.VideoSource) (engine, error)
	// prepare readies the calling goroutine, which is locked to its thread, for a turn of an engine (an autorelease pool):
	// fn runs inside it.
	prepare(fn func())
}

// Video is the video player of macOS and iOS: an AVPlayer for each video (SPEC §34.3).
//
// Flutter: no counterpart
type Video struct {
	name    string
	sys     system
	players atomic.Int32
	// trace, when set (by a test), gets a line for each frame and each change of the item.
	trace func(format string, args ...any)
}

var _ platform.Video = (*Video)(nil)

// newVideo makes the player of the platform (the name of the errors' metadata) over a system.
func newVideo(platformName string, sys system) *Video { return &Video{name: platformName, sys: sys} }

// Platform implements platform.Video.
func (v *Video) Platform() string { return v.name }

// Players returns how many players hold an engine: those that are open, and those that are closed but still release it.
func (v *Video) Players() int { return int(v.players.Load()) }

// Open implements platform.Video: a file that is not there, or a path that is not absolute, fails with VideoOpenFailed;
// what AVFoundation finds while it opens the source comes to the sink. An asset is written to a temporary file, which the
// player removes when it is closed: AVFoundation reads files and URLs.
func (v *Video) Open(src platform.VideoSource, sink platform.VideoSink) (platform.VideoPlayer, error) {
	switch src.Kind {
	case platform.VideoSourceFile:
		if !filepath.IsAbs(src.URI) {
			return nil, errors.New(platform.TagVideoOpenFailed, "the path of the file is not absolute", "platform", v.name,
				"source", src.URI, "reason", "relative path")
		}
		if _, err := os.Stat(src.URI); err != nil {
			return nil, errors.NewErr(platform.TagVideoOpenFailed, err).SetMetadata("platform", v.name, "source", src.URI,
				"reason", "the file cannot be read")
		}
	case platform.VideoSourceAsset, platform.VideoSourceNetwork:
	default:
		return nil, errors.New(platform.TagVideoOpenFailed, "the source has no kind", "platform", v.name, "source", src.URI,
			"reason", "no source")
	}
	p := &player{v: v, sink: sink, src: src, volume: 1, speed: 1, done: make(chan struct{}), finished: make(chan struct{}),
		wake: make(chan struct{}, 1)}
	v.players.Add(1)
	go p.run()
	return p, nil
}

// player is one engine and its goroutine.
type player struct {
	v    *Video
	sink platform.VideoSink
	src  platform.VideoSource

	done     chan struct{} // closed by Close
	finished chan struct{} // closed when run has released the engine
	wake     chan struct{}

	mu       sync.Mutex // the commands, and the sink's calls with closed
	commands []func()
	closed   bool

	posMu    sync.Mutex
	position time.Duration
	seeks    int64 // counts SeekTo, so that a frame from before a seek does not replace the seek's position

	// frameMu guards the frames: latest is the newest that the output gave, lent the one that HostFrame gave last, which
	// stays until the next HostFrame (a renderer keeps its own reference to it from the draw that asked); each is released
	// when it is neither. pixFrame and pix are the pixels of a frame that FramePixels read. framesGone is set once run
	// released them.
	frameMu      sync.Mutex
	latest, lent frame
	pixFrame     frame
	pix          *ui.Image
	framesGone   bool

	// The state of run's goroutine.
	eng                                             engine
	path                                            string // the file that the engine reads, "" for a URL
	temp                                            string // the temporary file of an asset, removed at the end
	opened, failed, wantPlaying, looping, buffering bool
	seeking                                         bool
	seekTarget                                      time.Duration
	seekStarted                                     time.Time
	volume, speed                                   float64
	pendingSeek                                     time.Duration
	hasPendingSeek                                  bool
	duration                                        time.Duration
	ranges                                          []platform.VideoRange
}

var (
	_ platform.VideoPlayer     = (*player)(nil)
	_ platform.VideoHostFrames = (*player)(nil)
)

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
		if p.opened {
			p.eng.setRate(p.speed)
		}
	})
}

// Pause implements platform.VideoPlayer.
func (p *player) Pause() {
	p.do(func() {
		p.wantPlaying = false
		if p.opened {
			p.eng.setRate(0)
		}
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

// SetLooping implements platform.VideoPlayer: AVPlayer stops at the end, and the player seeks to the start and plays again.
func (p *player) SetLooping(looping bool) { p.do(func() { p.looping = looping }) }

// SetVolume implements platform.VideoPlayer.
func (p *player) SetVolume(volume float64) {
	p.do(func() {
		p.volume = min(max(volume, 0), 1)
		if p.opened {
			p.eng.setVolume(p.volume)
		}
	})
}

// SetSpeed implements platform.VideoPlayer.
func (p *player) SetSpeed(speed float64) {
	p.do(func() {
		if speed <= 0 {
			return
		}
		p.speed = speed
		if p.opened && p.wantPlaying {
			p.eng.setRate(speed)
		}
	})
}

// Position implements platform.VideoPlayer: the time of the last frame, seek or end.
func (p *player) Position() time.Duration {
	p.posMu.Lock()
	defer p.posMu.Unlock()
	return p.position
}

// setPosition keeps a position of the engine, unless a seek came after seeks was read: the seek's position stays.
func (p *player) setPosition(at time.Duration, seeks int64) {
	p.posMu.Lock()
	defer p.posMu.Unlock()
	if p.seeks == seeks {
		p.position = at
	}
}

func (p *player) seekCount() int64 {
	p.posMu.Lock()
	defer p.posMu.Unlock()
	return p.seeks
}

// Close implements platform.VideoPlayer: the sink is not called after it returns, and run's goroutine releases the engine.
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

// HostFrame implements platform.VideoHostFrames: the newest frame's CVPixelBuffer, which the Metal renderer makes a texture
// of. The buffer stays until the next call, which lends the newest again.
func (p *player) HostFrame() (handle any, width, height int, ok bool) {
	p.frameMu.Lock()
	var drop frame
	if p.lent != p.latest {
		drop, p.lent = p.lent, p.latest
	}
	f := p.lent
	p.frameMu.Unlock()
	if drop != nil {
		drop.release()
	}
	if f == nil {
		return nil, 0, 0, false
	}
	w, h := f.size()
	return f.handle(), w, h, true
}

// FramePixels implements platform.VideoHostFrames: the newest frame read into an image, once for each frame.
func (p *player) FramePixels() *ui.Image {
	p.frameMu.Lock()
	defer p.frameMu.Unlock()
	if p.latest == nil {
		return nil
	}
	if p.pixFrame != p.latest {
		if img := p.latest.pixels(); img != nil {
			p.pixFrame, p.pix = p.latest, img
		}
	}
	return p.pix
}

// keepFrame makes f the newest frame, and releases the one before unless HostFrame lent it (the next HostFrame releases that
// one).
func (p *player) keepFrame(f frame) {
	p.frameMu.Lock()
	if p.framesGone {
		p.frameMu.Unlock()
		f.release()
		return
	}
	old := p.latest
	p.latest = f
	drop := old != nil && old != p.lent
	p.frameMu.Unlock()
	if drop {
		old.release()
	}
}

// dropFrames releases the frames at the end of run: HostFrame gives none after it.
func (p *player) dropFrames() {
	p.frameMu.Lock()
	latest, lent := p.latest, p.lent
	p.latest, p.lent, p.pixFrame, p.pix = nil, nil, nil, nil
	p.framesGone = true
	p.frameMu.Unlock()
	if latest != nil {
		latest.release()
	}
	if lent != nil && lent != latest {
		lent.release()
	}
}

// seek goes to a time; before the item is ready it is kept for then. Until a frame near the time comes, the frames that the
// output still gives are of the time before the seek, and are dropped.
func (p *player) seek(at time.Duration) {
	if !p.opened {
		p.pendingSeek, p.hasPendingSeek = at, true
		return
	}
	p.seeking, p.seekTarget, p.seekStarted = true, at, time.Now()
	p.eng.seek(at, p.duration > 0 && at >= p.duration)
}

// fail tells the sink of an error, after which the player says nothing more.
func (p *player) fail(err error) {
	if p.failed {
		return
	}
	p.failed = true
	p.tell(func(s platform.VideoSink) { s.Failed(err) })
}

// tracef writes a line of the trace, if there is one.
func (p *player) tracef(format string, args ...any) {
	if p.v.trace != nil {
		p.v.trace(format, args...)
	}
}

// run makes the engine, then runs the commands, reads the item and asks for frames until the player is closed, and then
// releases the engine and the frames.
func (p *player) run() {
	defer p.v.players.Add(-1)
	defer close(p.finished)
	runtime.LockOSThread() // the autorelease pools of the engine are the thread's
	defer runtime.UnlockOSThread()
	defer p.dropFrames()
	src, err := p.source()
	if err != nil {
		p.fail(err)
		return
	}
	if p.temp != "" {
		defer func() { _ = os.Remove(p.temp) }()
	}
	eng, err := p.open(src)
	if err != nil {
		p.fail(err)
		return
	}
	p.eng = eng
	defer p.v.sys.prepare(eng.close)
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-p.wake:
		case <-ticker.C:
		}
		p.v.sys.prepare(p.turn)
	}
}

// open makes the engine of the source in an autorelease pool.
func (p *player) open(src platform.VideoSource) (eng engine, err error) {
	p.v.sys.prepare(func() { eng, err = p.v.sys.open(src) })
	return eng, err
}

// turn is one turn of run: the commands, the state of the item, and a frame.
func (p *player) turn() {
	p.mu.Lock()
	cmds := p.commands
	p.commands = nil
	p.mu.Unlock()
	for _, c := range cmds {
		if !p.failed {
			c()
		}
	}
	if p.failed {
		return
	}
	switch p.eng.status() {
	case itemReady:
		if !p.opened {
			if ok, codec := p.eng.decodable(); !ok {
				p.tracef("no decoder of %q", codec)
				p.fail(errors.New(platform.TagVideoUnsupported, p.v.name+" has no decoder of the video", "platform", p.v.name,
					"codec", codec, "reason", "the video's track is not decodable"))
				return
			}
			p.sayReady()
		}
	case itemFailed:
		p.onFailure(p.eng.failure())
		return
	}
	if !p.opened {
		return
	}
	p.pollFrame()
	p.checkEnd()
	p.checkBuffering()
}

// source is the source that the engine opens: an asset is written to a temporary file with the extension of its name, which
// tells AVFoundation its container.
func (p *player) source() (platform.VideoSource, error) {
	switch p.src.Kind {
	case platform.VideoSourceFile:
		p.path = p.src.URI
	case platform.VideoSourceAsset:
		f, err := os.CreateTemp("", "glutter-video-*"+filepath.Ext(p.src.URI))
		if err != nil {
			return platform.VideoSource{}, errors.NewErr(platform.TagVideoOpenFailed, err).SetMetadata("platform", p.v.name,
				"source", p.src.URI, "reason", "the asset cannot be written to a file")
		}
		p.temp = f.Name()
		_, err = f.Write(p.src.Data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return platform.VideoSource{}, errors.NewErr(platform.TagVideoOpenFailed, err).SetMetadata("platform", p.v.name,
				"source", p.src.URI, "reason", "the asset cannot be written to a file")
		}
		p.path = p.temp
		return platform.VideoSource{Kind: platform.VideoSourceFile, URI: p.temp}, nil
	}
	return p.src, nil
}

// onFailure fails the player with what AVFoundation said: VideoUnsupported for a container or a codec that it cannot play
// (with the codec, from the track or, for a file that AVFoundation cannot open, from the file itself), VideoOpenFailed for a
// source it could not read, and VideoPlaybackFailed once the video played.
func (p *player) onFailure(f failure) {
	p.tracef("failed %s %d %q %s %d codec %q", f.domain, f.code, f.description, f.underDomain, f.underCode, f.codec)
	reason := f.description
	if f.reason != "" {
		reason += ": " + f.reason
	}
	unsupported := f.domain == avFoundationErrorDomain && (f.code == avErrorFileFormatNotRecognized ||
		f.code == avErrorDecoderNotFound || f.code == avErrorContentIsNotAuthorized)
	var err error
	switch {
	case p.opened:
		err = errors.New(platform.TagVideoPlaybackFailed, "the video could not be played", "platform", p.v.name,
			"reason", reason, "domain", f.domain, "code", f.code, "underlyingDomain", f.underDomain, "underlyingCode", f.underCode)
	case unsupported:
		codec := f.codec
		if codec == "" && p.path != "" {
			codec = sniffCodec(p.path)
		}
		err = errors.New(platform.TagVideoUnsupported, p.v.name+" cannot play the video", "platform", p.v.name,
			"codec", codec, "reason", reason, "domain", f.domain, "code", f.code, "underlyingDomain", f.underDomain,
			"underlyingCode", f.underCode)
	default:
		err = errors.New(platform.TagVideoOpenFailed, "the video could not be opened", "platform", p.v.name,
			"source", p.src.URI, "reason", reason, "domain", f.domain, "code", f.code, "underlyingDomain", f.underDomain,
			"underlyingCode", f.underCode)
	}
	p.fail(err)
}

// sayReady says that the source is open (its size and length, and that a file or an asset is loaded whole), then gives the
// engine what the app asked for meanwhile. A paused player shows the frame of its position, which the output gives when
// the item is ready, or after the seek.
func (p *player) sayReady() {
	p.opened = true
	p.eng.start()
	w, h, d := p.eng.info()
	p.duration = d
	p.tracef("ready %dx%d %v", w, h, d)
	info := platform.VideoInfo{Width: w, Height: h, Duration: d}
	p.tell(func(s platform.VideoSink) { s.Ready(info) })
	if p.src.Kind != platform.VideoSourceNetwork && d > 0 {
		whole := []platform.VideoRange{{Start: 0, End: d}}
		p.tell(func(s platform.VideoSink) { s.Buffered(whole) })
	}
	if p.volume != 1 {
		p.eng.setVolume(p.volume)
	}
	if p.hasPendingSeek {
		p.hasPendingSeek = false
		p.seek(p.pendingSeek)
	}
	if p.wantPlaying {
		p.eng.setRate(p.speed)
	}
}

// pollFrame asks the output for the frame of now and keeps it, with its time, and tells the sink (with no image: the frame
// stays in the platform). After a seek, a frame that is far from the seek's time is dropped.
func (p *player) pollFrame() {
	if p.seeking && time.Since(p.seekStarted) > seekTimeout {
		p.tracef("the seek to %v timed out", p.seekTarget)
		p.seeking = false
	}
	seeks := p.seekCount()
	f, at, ok := p.eng.frame()
	if !ok {
		return
	}
	if p.seeking {
		if at < p.seekTarget-seekEarly || at > p.seekTarget+seekLate {
			p.tracef("drop %v: not near %v", at, p.seekTarget)
			f.release()
			return
		}
		p.seeking = false
	}
	p.tracef("frame %v", at)
	p.keepFrame(f)
	p.setPosition(at, seeks)
	p.tell(func(s platform.VideoSink) { s.Frame(nil, at) })
}

// checkEnd sees whether a playing player reached the end: one that loops seeks to the start and plays on, another shows
// its last frame, stays at the end, paused, and says so.
func (p *player) checkEnd() {
	if !p.wantPlaying || p.seeking || p.duration <= 0 || p.eng.now() < p.duration {
		return
	}
	if p.looping {
		p.tracef("loop")
		p.seek(0)
		p.eng.setRate(p.speed)
		return
	}
	p.pollFrame() // the last frame, if the output has it ready
	p.wantPlaying = false
	p.eng.setRate(0)
	p.setPosition(p.duration, p.seekCount())
	p.tell(func(s platform.VideoSink) { s.Ended() })
}

// checkBuffering tells the sink when a playing player starts or stops waiting for data, and the loaded parts of a URL when
// they change.
func (p *player) checkBuffering() {
	buffering := p.wantPlaying && p.eng.waiting()
	if buffering != p.buffering {
		p.buffering = buffering
		p.tell(func(s platform.VideoSink) { s.Buffering(buffering) })
	}
	if p.src.Kind != platform.VideoSourceNetwork {
		return
	}
	if ranges := p.eng.buffered(); !slices.Equal(ranges, p.ranges) {
		p.ranges = ranges
		p.tell(func(s platform.VideoSink) { s.Buffered(ranges) })
	}
}

// sniffLimit is how much of a file sniffCodec reads.
const sniffLimit = 64 << 10

// sniffCodec names the codec of a file that AVFoundation cannot open, from its first bytes: the CodecID of the video track
// of a Matroska or WebM file ("vp9", "vp8", "av1", or "webm" when it names none of them), or "" for another file.
func sniffCodec(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	head, err := io.ReadAll(io.LimitReader(f, sniffLimit))
	if err != nil || !bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		return ""
	}
	for _, c := range []struct{ id, name string }{{"V_VP9", "vp9"}, {"V_VP8", "vp8"}, {"V_AV1", "av1"}} {
		if bytes.Contains(head, []byte(c.id)) {
			return c.name
		}
	}
	return "webm"
}

// codecName names the codec of a CMVideoCodecType as the test videos do ("h264", "hevc", "vp9", "av1", "mpeg2"), or gives
// its four characters.
func codecName(code uint32) string {
	switch c := fourCC(code); c {
	case "avc1", "avc3":
		return "h264"
	case "hvc1", "hev1":
		return "hevc"
	case "vp09":
		return "vp9"
	case "vp08":
		return "vp8"
	case "av01":
		return "av1"
	case "mp2v":
		return "mpeg2"
	default:
		return c
	}
}

// fourCC turns a four-character code (a CMVideoCodecType such as 'avc1') into its text, or into its number when it is not
// printable.
func fourCC(code uint32) string {
	b := []byte{byte(code >> 24), byte(code >> 16), byte(code >> 8), byte(code)}
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return "0x" + strconv.FormatUint(uint64(code), 16)
		}
	}
	return strings.TrimSpace(string(b))
}
