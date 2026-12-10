// Package mfvideo is the video player of Windows (step 84.5, SPEC §34.3): Media Foundation's media engine (IMFMediaEngine) in
// frame-server mode, which decodes the video and plays its sound through the system's audio, while each new frame is copied
// into a bitmap of the imaging component (TransferVideoFrame) and from there into a ui.Image that the renderer uploads (a later
// step may share a Direct3D 11 texture without the copy). A goroutine of each player, locked to a thread in COM's multithreaded
// apartment, makes the engine, runs the commands, reads the engine's events and asks it for frames; it never touches the
// framework. The logic of the player is plain Go over an engine (this file); engine_windows.go is Media Foundation's.
//
// Flutter: no counterpart
package mfvideo

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// platformName is the platform in the metadata of the errors.
const platformName = "windows"

// pollInterval is how often a player asks its engine for a new frame: the engine tells of none (OnVideoStreamTick is a question).
const pollInterval = 4 * time.Millisecond

// seekTimeout is how long a player waits for the end of a seek before it takes frames again without it.
const seekTimeout = 2 * time.Second

// stepAfter is how long a paused player waits for the frame of its position (after the metadata, or after a seek) before it
// plays the engine, muted, to the first frame: Wine's media engine shows no frame of a seek while it is paused (SPEC §34.3).
const stepAfter = 150 * time.Millisecond

// A step takes the first frame whose time is from stepEarly before the position to stepLate after it (the frames of the time
// before a seek still come first: Wine says that a seek is done before it is), and gives up after stepTimeout.
const (
	stepEarly   = 50 * time.Millisecond
	stepLate    = 250 * time.Millisecond
	stepTimeout = 1500 * time.Millisecond
)

// The events of an engine that the player reads (MF_MEDIA_ENGINE_EVENT; win32 has their constants, checked against the headers).
const (
	eventProgress         = 2
	eventError            = 5
	eventLoadedMetadata   = 10
	eventSeeked           = 17
	eventEnded            = 19
	eventFormatChange     = 1000
	eventDownloadComplete = 1004
	eventBufferingStarted = 1005
	eventBufferingEnded   = 1006
)

// The codes of MF_MEDIA_ENGINE_ERR, in the event of an error.
const (
	errAborted         = 1
	errNetwork         = 2
	errDecode          = 3
	errSrcNotSupported = 4
	errEncrypted       = 5
)

// engine is one media engine, used only on the thread of its player. A method that fails returns an error with the tag
// VideoPlaybackFailed.
type engine interface {
	play() error
	pause() error
	seek(at time.Duration) error
	setLoop(loop bool) error
	setVolume(volume float64) error
	setRate(rate float64) error
	// info is the size of the frames and the length of the video, once the metadata are loaded.
	info() (w, h int, duration time.Duration)
	// buffered is the parts of the source that are loaded.
	buffered() []platform.VideoRange
	// tick says whether a new frame is ready, and its time.
	tick() (pts time.Duration, ok bool)
	// frame copies the frame that tick said into a new image of the size; nil when it cannot.
	frame(w, h int) *ui.Image
	// close shuts the engine down and releases what it holds.
	close()
}

// system makes engines: Media Foundation on Windows (engine_windows.go), a scripted one in the tests.
type system interface {
	// enter readies the calling goroutine, which is locked to its thread, for an engine (COM's multithreaded apartment and
	// Media Foundation); leave undoes it. It fails with VideoUnsupported.
	enter() (leave func(), err error)
	// open makes the engine of a source, whose events (an MF_MEDIA_ENGINE_EVENT and its two numbers) it gives to events from any
	// thread. It fails with VideoUnsupported (no media engine) or VideoOpenFailed.
	open(src platform.VideoSource, events func(event, param1, param2 uint32)) (engine, error)
}

// Video is the video player of Windows: Media Foundation's media engine for each video (SPEC §34.3).
//
// Flutter: no counterpart
type Video struct {
	sys     system
	players atomic.Int32
	// trace, when set (by a test), gets a line for each event of an engine, each frame and each step.
	trace func(format string, args ...any)
}

var _ platform.Video = (*Video)(nil)

// Platform implements platform.Video.
func (v *Video) Platform() string { return platformName }

// Players returns how many players hold an engine: those that are open, and those that are closed but still release it.
func (v *Video) Players() int { return int(v.players.Load()) }

// Open implements platform.Video: a file that is not there, or a path that is not absolute, fails with VideoOpenFailed; what
// the engine finds while it opens the source comes to the sink. The headers of a URL are not sent: the media engine has no way
// to give them (SPEC §34.3).
func (v *Video) Open(src platform.VideoSource, sink platform.VideoSink) (platform.VideoPlayer, error) {
	switch src.Kind {
	case platform.VideoSourceFile:
		if !filepath.IsAbs(src.URI) {
			return nil, errors.New(platform.TagVideoOpenFailed, "the path of the file is not absolute", "platform", platformName,
				"source", src.URI, "reason", "relative path")
		}
		if _, err := os.Stat(src.URI); err != nil {
			return nil, errors.NewErr(platform.TagVideoOpenFailed, err).SetMetadata("platform", platformName, "source", src.URI,
				"reason", "the file cannot be read")
		}
	case platform.VideoSourceAsset, platform.VideoSourceNetwork:
	default:
		return nil, errors.New(platform.TagVideoOpenFailed, "the source has no kind", "platform", platformName, "source", src.URI,
			"reason", "no source")
	}
	p := &player{v: v, sink: sink, src: src, volume: 1, speed: 1, done: make(chan struct{}), finished: make(chan struct{}),
		wake: make(chan struct{}, 1)}
	v.players.Add(1)
	go p.run()
	return p, nil
}

// event is one event of an engine.
type event struct{ kind, param1, param2 uint32 }

// player is one engine and its goroutine.
type player struct {
	v    *Video
	sink platform.VideoSink
	src  platform.VideoSource

	done     chan struct{} // closed by Close
	finished chan struct{} // closed when run has released the engine
	wake     chan struct{}

	mu       sync.Mutex // the commands, the events, and the sink's calls with closed
	commands []func()
	events   []event
	closed   bool

	posMu    sync.Mutex
	position time.Duration
	seeks    int64 // counts SeekTo, so that a frame from before a seek does not replace the seek's position

	// The state of run's goroutine.
	eng                                             engine
	opened, failed, wantPlaying, looping, buffering bool
	seeking                                         bool
	// awaitFrame is set while a paused player has not shown the frame of its position (stepTarget) since awaitSince; stepping
	// while it plays the engine, muted, to that frame; holding once it paused it again, until the next play or seek (a frame that
	// the engine gives after the pause is not the position's).
	awaitFrame, stepping, holding bool
	awaitSince, stepStarted       time.Time
	stepTarget                    time.Duration
	lastSeen                      time.Duration // the time of the last frame that tick said
	seen                          bool
	seekStarted                   time.Time
	volume, speed                 float64
	pendingSeek                   time.Duration
	hasPendingSeek                bool
	w, h                          int
	duration                      time.Duration
}

var _ platform.VideoPlayer = (*player)(nil)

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
	p.poke()
}

func (p *player) poke() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// onEngineEvent is an event of the engine, on a thread of Media Foundation: it is queued for run's goroutine.
func (p *player) onEngineEvent(kind, param1, param2 uint32) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.events = append(p.events, event{kind, param1, param2})
	p.mu.Unlock()
	p.poke()
}

// Play implements platform.VideoPlayer.
func (p *player) Play() {
	p.do(func() {
		p.wantPlaying = true
		p.awaitFrame, p.holding = false, false
		if p.opened && !p.stepping {
			p.check(p.eng.play())
		}
	})
}

// Pause implements platform.VideoPlayer.
func (p *player) Pause() {
	p.do(func() {
		p.wantPlaying = false
		if p.opened {
			p.endStep()
			p.check(p.eng.pause())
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

// SetLooping implements platform.VideoPlayer.
func (p *player) SetLooping(looping bool) {
	p.do(func() {
		p.looping = looping
		if p.opened {
			p.check(p.eng.setLoop(looping))
		}
	})
}

// SetVolume implements platform.VideoPlayer.
func (p *player) SetVolume(volume float64) {
	p.do(func() {
		p.volume = min(max(volume, 0), 1)
		if p.opened && !p.stepping {
			p.check(p.eng.setVolume(p.volume))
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
		if p.opened {
			p.check(p.eng.setRate(speed))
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
	p.commands, p.events = nil, nil
	p.mu.Unlock()
	close(p.done)
}

// seek goes to a time; before the source is open it is kept for then. Until the engine says that the seek is done, the frames
// that it still gives are of the time before it, and are dropped.
func (p *player) seek(at time.Duration) {
	if !p.opened {
		p.pendingSeek, p.hasPendingSeek = at, true
		return
	}
	p.seeking, p.seekStarted, p.holding = true, time.Now(), false
	p.check(p.eng.seek(at))
}

// check fails the player with the error of an engine's method, if there is one.
func (p *player) check(err error) {
	if err != nil {
		p.fail(err)
	}
}

// fail tells the sink of an error, after which the player says nothing more.
func (p *player) fail(err error) {
	if p.failed {
		return
	}
	p.failed = true
	p.tell(func(s platform.VideoSink) { s.Failed(err) })
}

// run makes the engine, then runs the commands, reads the events and asks for frames until the player is closed, and then
// releases the engine.
func (p *player) run() {
	defer p.v.players.Add(-1)
	defer close(p.finished)
	runtime.LockOSThread() // the engine's apartment is the thread's
	defer runtime.UnlockOSThread()
	leave, err := p.v.sys.enter()
	if err != nil {
		p.fail(err)
		return
	}
	defer leave()
	eng, err := p.v.sys.open(p.src, p.onEngineEvent)
	if err != nil {
		p.fail(err)
		return
	}
	p.eng = eng
	defer eng.close()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-p.wake:
		case <-ticker.C:
		}
		p.mu.Lock()
		cmds, evs := p.commands, p.events
		p.commands, p.events = nil, nil
		p.mu.Unlock()
		for _, c := range cmds {
			if !p.failed {
				c()
			}
		}
		for _, e := range evs {
			if !p.failed {
				p.onEvent(e)
			}
		}
		if p.opened && !p.failed {
			p.pollFrame()
		}
	}
}

// tracef writes a line of the trace, if there is one.
func (p *player) tracef(format string, args ...any) {
	if p.v.trace != nil {
		p.v.trace(format, args...)
	}
}

// onEvent reads an event of the engine.
func (p *player) onEvent(e event) {
	p.tracef("event %d %d %#x", e.kind, e.param1, e.param2)
	switch e.kind {
	case eventLoadedMetadata:
		if !p.opened {
			p.sayReady()
		}
	case eventFormatChange:
		if p.opened {
			p.w, p.h, _ = p.eng.info()
		}
	case eventSeeked:
		p.seeking = false
		if !p.wantPlaying {
			p.await()
		}
	case eventBufferingStarted, eventBufferingEnded:
		buffering := e.kind == eventBufferingStarted
		if buffering != p.buffering {
			p.buffering = buffering
			p.tell(func(s platform.VideoSink) { s.Buffering(buffering) })
		}
	case eventProgress, eventDownloadComplete:
		if p.opened && p.src.Kind == platform.VideoSourceNetwork {
			ranges := p.eng.buffered()
			p.tell(func(s platform.VideoSink) { s.Buffered(ranges) })
		}
	case eventEnded:
		if p.looping {
			return
		}
		p.pollFrame() // the last frame, if the engine has it ready
		p.wantPlaying, p.awaitFrame = false, false
		p.endStep()
		p.setPosition(p.duration, p.seekCount())
		p.check(p.eng.pause()) // the engine stays at the end, paused, as a player that ended is
		p.tell(func(s platform.VideoSink) { s.Ended() })
	case eventError:
		code, hr := e.param1, e.param2
		reason := errorReason(code)
		hresult := "0x" + strconv.FormatUint(uint64(hr), 16)
		problem := ""
		if !p.opened && p.src.Kind == platform.VideoSourceNetwork {
			// The engine does not tell a server that does not answer from a video that it cannot play: the server is asked.
			problem = serverProblem(p.src)
		}
		var err error
		switch {
		case p.opened:
			err = errors.New(platform.TagVideoPlaybackFailed, "the video could not be played", "platform", platformName,
				"reason", reason, "code", code, "hresult", hresult)
		case problem != "":
			err = errors.New(platform.TagVideoOpenFailed, "the video could not be opened", "platform", platformName,
				"source", p.src.URI, "reason", problem, "code", code, "hresult", hresult)
		case code == errSrcNotSupported || code == errEncrypted:
			// The engine does not say which codec it lacks.
			err = errors.New(platform.TagVideoUnsupported, "Windows cannot play the video", "platform", platformName,
				"codec", "", "reason", reason, "code", code, "hresult", hresult)
		default:
			err = errors.New(platform.TagVideoOpenFailed, "the video could not be opened", "platform", platformName,
				"source", p.src.URI, "reason", reason, "code", code, "hresult", hresult)
		}
		p.fail(err)
	}
}

// sayReady says that the source is open (its size and length, and that a file or an asset is loaded whole), then gives the
// engine what the app asked for meanwhile. A paused player shows its first frame, which the engine gives after the metadata.
func (p *player) sayReady() {
	p.opened = true
	p.w, p.h, p.duration = p.eng.info()
	info := platform.VideoInfo{Width: p.w, Height: p.h, Duration: p.duration}
	p.tell(func(s platform.VideoSink) { s.Ready(info) })
	if p.src.Kind != platform.VideoSourceNetwork && p.duration > 0 {
		whole := []platform.VideoRange{{Start: 0, End: p.duration}}
		p.tell(func(s platform.VideoSink) { s.Buffered(whole) })
	}
	if p.looping {
		p.check(p.eng.setLoop(true))
	}
	if p.volume != 1 {
		p.check(p.eng.setVolume(p.volume))
	}
	if p.speed != 1 {
		p.check(p.eng.setRate(p.speed))
	}
	if p.hasPendingSeek {
		p.hasPendingSeek = false
		p.seek(p.pendingSeek)
	} else if !p.wantPlaying {
		p.await()
	}
	if p.wantPlaying {
		p.check(p.eng.play())
	}
}

// pollFrame asks the engine for a new frame and gives it to the sink with its time. A paused player that still has no frame of
// its position after stepAfter steps to it.
func (p *player) pollFrame() {
	if p.seeking && time.Since(p.seekStarted) > seekTimeout {
		p.seeking = false
	}
	if p.stepping && time.Since(p.stepStarted) > stepTimeout {
		p.tracef("the step to %v timed out", p.stepTarget)
		p.awaitFrame = false
		p.endStep()
		if !p.wantPlaying {
			p.holding = true
			p.check(p.eng.pause())
		}
	}
	seeks := p.seekCount()
	pts, ok := p.eng.tick()
	if ok && p.seen && pts == p.lastSeen {
		ok = false // Wine's engine says S_OK for the frame it shows while it is paused, again and again
	} else if ok && !p.seeking {
		p.lastSeen, p.seen = pts, true // a frame said during a seek may be the seek's: it is taken when the seek is done
	}
	if ok {
		p.tracef("tick %v seeking=%v holding=%v await=%v stepping=%v", pts, p.seeking, p.holding, p.awaitFrame, p.stepping)
	}
	if !ok || p.seeking || p.holding || p.w <= 0 || p.h <= 0 {
		if !ok && p.awaitFrame && !p.stepping && !p.seeking && !p.wantPlaying && time.Since(p.awaitSince) > stepAfter {
			// Wine's engine plays from where it was before a seek made while it was paused, when that seek is slow (a 1080p
			// frame): the step seeks again once it plays.
			p.tracef("step to %v", p.stepTarget)
			p.stepping, p.stepStarted = true, time.Now()
			p.check(p.eng.setVolume(0))
			p.check(p.eng.play())
			p.seek(p.stepTarget)
		}
		return
	}
	if p.awaitFrame && (pts < p.stepTarget-stepEarly || pts > p.stepTarget+stepLate) {
		p.tracef("drop %v: not near %v", pts, p.stepTarget)
		return // a frame of the time before the seek
	}
	img := p.eng.frame(p.w, p.h)
	if img == nil {
		return
	}
	p.awaitFrame = false
	if p.stepping {
		p.endStep()
		if !p.wantPlaying {
			p.holding = true
			p.check(p.eng.pause())
		}
	}
	p.setPosition(pts, seeks)
	p.tell(func(s platform.VideoSink) { s.Frame(img, pts) })
}

// await starts the wait of a paused player for the frame of its position: until it comes, a frame far from the position is of
// the time before a seek, and is dropped.
func (p *player) await() {
	p.awaitFrame, p.awaitSince, p.stepTarget = true, time.Now(), p.Position()
}

// endStep ends a step to the frame of the position: the engine gets its volume back.
func (p *player) endStep() {
	if p.stepping {
		p.stepping = false
		p.check(p.eng.setVolume(p.volume))
	}
}

// serverProblem asks the server of a URL for its headers (HEAD, with the source's headers) and says what is wrong: that it does
// not answer, or the status it answers with; "" when it answers with the video (or does not take HEAD).
func serverProblem(src platform.VideoSource) string {
	req, err := http.NewRequest(http.MethodHead, src.URI, nil)
	if err != nil {
		return "the URL is not one: " + err.Error()
	}
	for k, v := range src.HTTPHeaders {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: serverTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "the server does not answer: " + err.Error()
	}
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented:
		return ""
	case resp.StatusCode >= 400:
		return resp.Status
	}
	return ""
}

// serverTimeout is how long serverProblem waits for the server.
const serverTimeout = 5 * time.Second

// errorReason names a code of MF_MEDIA_ENGINE_ERR.
func errorReason(code uint32) string {
	switch code {
	case errAborted:
		return "the loading was aborted"
	case errNetwork:
		return "the source could not be read"
	case errDecode:
		return "the video could not be decoded"
	case errSrcNotSupported:
		return "its container or codec is not supported"
	case errEncrypted:
		return "it is encrypted"
	}
	return "media engine error " + strconv.FormatUint(uint64(code), 10)
}
