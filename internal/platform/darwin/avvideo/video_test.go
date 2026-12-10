package avvideo

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// fakeFrame is a frame of the scripted engine, which counts its releases.
type fakeFrame struct {
	n        int
	released atomic.Int32
}

func (f *fakeFrame) handle() any      { return f.n }
func (f *fakeFrame) size() (int, int) { return 4, 2 }
func (f *fakeFrame) pixels() *ui.Image {
	pix := make([]byte, 4*2*4)
	pix[0] = byte(f.n)
	return ui.NewImageFromRGBA(pix, 4, 2)
}
func (f *fakeFrame) release() { f.released.Add(1) }

// fakeEngine is a scripted engine: the test sets the item's status, queues frames and moves the time, and reads the calls.
type fakeEngine struct {
	mu       sync.Mutex
	calls    []string
	st       int
	fail     failure
	w, h     int
	duration time.Duration
	queue    []time.Duration
	at       time.Duration
	wait     bool
	ranges   []platform.VideoRange
	made     []*fakeFrame
	closed   bool
	// noDecoder is the codec of a video track that has no decoder.
	noDecoder string
}

func (e *fakeEngine) record(call string) {
	e.mu.Lock()
	e.calls = append(e.calls, call)
	e.mu.Unlock()
}

func (e *fakeEngine) status() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st
}

func (e *fakeEngine) failure() failure {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fail
}

func (e *fakeEngine) info() (int, int, time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.w, e.h, e.duration
}

func (e *fakeEngine) start() { e.record("start") }

func (e *fakeEngine) decodable() (bool, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.noDecoder == "", e.noDecoder
}

func (e *fakeEngine) setRate(rate float64) {
	if rate == 0 {
		e.record("pause")
	} else {
		e.record("rate " + time.Duration(rate*float64(time.Second)).String())
	}
}

func (e *fakeEngine) seek(at time.Duration, toEnd bool) {
	if toEnd {
		e.record("seek end " + at.String())
		return
	}
	e.record("seek " + at.String())
}

func (e *fakeEngine) setVolume(float64) { e.record("volume") }

func (e *fakeEngine) now() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.at
}

func (e *fakeEngine) waiting() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.wait
}

func (e *fakeEngine) buffered() []platform.VideoRange {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.ranges)
}

func (e *fakeEngine) frame() (frame, time.Duration, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.queue) == 0 {
		return nil, 0, false
	}
	at := e.queue[0]
	e.queue = e.queue[1:]
	f := &fakeFrame{n: len(e.made) + 1}
	e.made = append(e.made, f)
	return f, at, true
}

func (e *fakeEngine) close() {
	e.record("close")
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
}

// set changes the engine under its lock.
func (e *fakeEngine) set(fn func(e *fakeEngine)) {
	e.mu.Lock()
	fn(e)
	e.mu.Unlock()
}

func (e *fakeEngine) queued() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.queue)
}

func (e *fakeEngine) callList() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.calls)
}

func (e *fakeEngine) frames() []*fakeFrame {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.made)
}

// fakeSystem opens one fakeEngine, or fails as the test says.
type fakeSystem struct {
	eng      *fakeEngine
	openFail bool
	prepares atomic.Int32

	mu  sync.Mutex
	src platform.VideoSource
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{eng: &fakeEngine{w: 4, h: 2, duration: 2 * time.Second}}
}

func (s *fakeSystem) open(src platform.VideoSource) (engine, error) {
	s.mu.Lock()
	s.src = src
	s.mu.Unlock()
	if s.openFail {
		return nil, errors.New(platform.TagVideoOpenFailed, "AVFoundation made no player of the source", "platform", "macos",
			"source", src.URI, "reason", "AVPlayer")
	}
	return s.eng, nil
}

func (s *fakeSystem) prepare(fn func()) {
	s.prepares.Add(1)
	fn()
}

func (s *fakeSystem) opened() platform.VideoSource {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.src
}

// sinkEvent is one call of the sink.
type sinkEvent struct {
	kind   string // ready, frame, buffering, buffered, ended, failed, playing
	info   platform.VideoInfo
	at     time.Duration
	on     bool
	ranges []platform.VideoRange
	err    error
	image  bool
}

// recorder is a platform.VideoSink that keeps what it is told.
type recorder struct {
	mu     sync.Mutex
	events []sinkEvent
}

func (r *recorder) add(e sinkEvent) {
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
}
func (r *recorder) Ready(info platform.VideoInfo) { r.add(sinkEvent{kind: "ready", info: info}) }
func (r *recorder) Frame(img *ui.Image, at time.Duration) {
	r.add(sinkEvent{kind: "frame", at: at, image: img != nil})
}
func (r *recorder) Playing(on bool)   { r.add(sinkEvent{kind: "playing", on: on}) }
func (r *recorder) Buffering(on bool) { r.add(sinkEvent{kind: "buffering", on: on}) }
func (r *recorder) Buffered(ranges []platform.VideoRange) {
	r.add(sinkEvent{kind: "buffered", ranges: ranges})
}
func (r *recorder) Ended()           { r.add(sinkEvent{kind: "ended"}) }
func (r *recorder) Failed(err error) { r.add(sinkEvent{kind: "failed", err: err}) }

func (r *recorder) list() []sinkEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

func (r *recorder) count(kind string) int {
	n := 0
	for _, e := range r.list() {
		if e.kind == kind {
			n++
		}
	}
	return n
}

// waitFor waits until cond holds, or fails the test.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// videoFile writes a file for a player to open and returns its path.
func videoFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// openFile opens a player of a file over the system, and closes it at the end of the test, waiting until it released its
// engine.
func openFile(t *testing.T, sys *fakeSystem) (*Video, *player, *recorder) {
	t.Helper()
	v := newVideo("macos", sys)
	rec := &recorder{}
	pl, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videoFile(t, "v.mp4", []byte("mp4"))}, rec)
	if err != nil {
		t.Fatal(err)
	}
	p := pl.(*player)
	t.Cleanup(func() { closeAndWait(t, p) })
	return v, p, rec
}

func closeAndWait(t *testing.T, p *player) {
	t.Helper()
	p.Close()
	select {
	case <-p.finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the player did not release its engine")
	}
}

// checkReleased checks that every frame that the engine gave was released once.
func checkReleased(t *testing.T, e *fakeEngine) {
	t.Helper()
	for _, f := range e.frames() {
		if n := f.released.Load(); n != 1 {
			t.Errorf("frame %d was released %d times", f.n, n)
		}
	}
}

func TestPlayerOfAnEngine(t *testing.T) {
	sys := newFakeSystem()
	e := sys.eng
	v, p, rec := openFile(t, sys)
	p.Play()
	time.Sleep(10 * pollInterval)
	if rec.count("ready") != 0 {
		t.Fatal("the player said it was ready before its item was")
	}
	e.set(func(e *fakeEngine) { e.st = itemReady })
	waitFor(t, "ready", func() bool { return rec.count("ready") == 1 })
	if got := rec.list()[0].info; got.Width != 4 || got.Height != 2 || got.Duration != 2*time.Second {
		t.Errorf("Ready(%+v), want 4x2 for 2s", got)
	}
	waitFor(t, "buffered", func() bool { return rec.count("buffered") == 1 })
	for _, ev := range rec.list() {
		if ev.kind == "buffered" && !slices.Equal(ev.ranges, []platform.VideoRange{{Start: 0, End: 2 * time.Second}}) {
			t.Errorf("Buffered(%v), want the whole file", ev.ranges)
		}
	}
	waitFor(t, "the rate", func() bool { return slices.Contains(e.callList(), "rate 1s") })
	if calls := e.callList(); calls[0] != "start" {
		t.Errorf("calls %v, want start first", calls)
	}

	e.set(func(e *fakeEngine) { e.queue = append(e.queue, 0, 40*time.Millisecond, 80*time.Millisecond) })
	waitFor(t, "three frames", func() bool { return rec.count("frame") == 3 })
	for _, ev := range rec.list() {
		if ev.kind == "frame" && ev.image {
			t.Error("a frame came to the sink with an image: the player keeps its frames")
		}
	}
	if got := p.Position(); got != 80*time.Millisecond {
		t.Errorf("Position() = %v, want 80ms", got)
	}
	handle, w, h, ok := p.HostFrame()
	if !ok || handle != 3 || w != 4 || h != 2 {
		t.Errorf("HostFrame() = %v %dx%d %v, want frame 3, 4x2", handle, w, h, ok)
	}
	img := p.FramePixels()
	if img == nil || img.Width() != 4 || p.FramePixels() != img {
		t.Error("FramePixels does not give the newest frame's pixels once")
	}
	frames := e.frames()
	if frames[0].released.Load() != 1 || frames[1].released.Load() != 1 || frames[2].released.Load() != 0 {
		t.Error("the older frames were not released, or the newest was")
	}

	e.set(func(e *fakeEngine) { e.queue, e.at = append(e.queue, 2*time.Second-40*time.Millisecond), 2*time.Second })
	waitFor(t, "the end", func() bool { return rec.count("ended") == 1 })
	if got := p.Position(); got != 2*time.Second {
		t.Errorf("Position() at the end = %v, want 2s", got)
	}
	if calls := e.callList(); calls[len(calls)-1] != "pause" {
		t.Errorf("calls %v, want a pause at the end", calls)
	}
	time.Sleep(10 * pollInterval)
	if rec.count("ended") != 1 {
		t.Error("the end was said more than once")
	}
	closeAndWait(t, p)
	if !slices.Contains(e.callList(), "close") || v.Players() != 0 {
		t.Errorf("the engine was not closed (calls %v, %d players)", e.callList(), v.Players())
	}
	if _, _, _, ok := p.HostFrame(); ok {
		t.Error("HostFrame gave a frame after the player released them")
	}
	checkReleased(t, e)
	n := len(rec.list())
	p.Play()
	p.SeekTo(time.Second)
	time.Sleep(5 * pollInterval)
	if len(rec.list()) != n {
		t.Error("the sink was called after Close")
	}
}

func TestPlayerLendsItsFrameUntilTheNextHostFrame(t *testing.T) {
	sys := newFakeSystem()
	e := sys.eng
	e.st = itemReady
	_, p, rec := openFile(t, sys)
	waitFor(t, "ready", func() bool { return rec.count("ready") == 1 })
	e.set(func(e *fakeEngine) { e.queue = append(e.queue, 0) })
	waitFor(t, "a frame", func() bool { return rec.count("frame") == 1 })
	if h, _, _, _ := p.HostFrame(); h != 1 {
		t.Fatalf("HostFrame() = %v, want frame 1", h)
	}
	e.set(func(e *fakeEngine) { e.queue = append(e.queue, 40*time.Millisecond, 80*time.Millisecond) })
	waitFor(t, "two more frames", func() bool { return rec.count("frame") == 3 })
	frames := e.frames()
	if frames[0].released.Load() != 0 {
		t.Error("the lent frame was released before the next HostFrame")
	}
	if frames[1].released.Load() != 1 {
		t.Error("a frame that was never lent was not released when a newer came")
	}
	if h, _, _, _ := p.HostFrame(); h != 3 {
		t.Errorf("HostFrame() = %v, want frame 3", h)
	}
	if frames[0].released.Load() != 1 {
		t.Error("the frame lent before was not released by the next HostFrame")
	}
	if h, _, _, _ := p.HostFrame(); h != 3 || frames[2].released.Load() != 0 {
		t.Error("a second HostFrame of the same frame released it")
	}
	closeAndWait(t, p)
	checkReleased(t, e)
}

func TestPlayerKeepsWhatTheAppAskedBeforeTheSourceOpened(t *testing.T) {
	sys := newFakeSystem()
	e := sys.eng
	_, p, rec := openFile(t, sys)
	p.SetVolume(0.5)
	p.SetSpeed(2)
	p.SeekTo(time.Second)
	p.Play()
	time.Sleep(5 * pollInterval)
	if calls := e.callList(); len(calls) != 0 {
		t.Fatalf("the engine was called before its item was ready: %v", calls)
	}
	if got := p.Position(); got != time.Second {
		t.Errorf("Position() after SeekTo = %v, want 1s", got)
	}
	e.set(func(e *fakeEngine) { e.st = itemReady })
	waitFor(t, "ready", func() bool { return rec.count("ready") == 1 })
	waitFor(t, "the rate", func() bool { return len(e.callList()) >= 4 })
	if got, want := e.callList(), []string{"start", "volume", "seek 1s", "rate 2s"}; !slices.Equal(got, want) {
		t.Errorf("calls %v, want %v", got, want)
	}
}

func TestPlayerDropsTheFramesOfBeforeASeek(t *testing.T) {
	sys := newFakeSystem()
	e := sys.eng
	e.st = itemReady
	_, p, rec := openFile(t, sys)
	waitFor(t, "ready", func() bool { return rec.count("ready") == 1 })
	p.SeekTo(time.Second)
	waitFor(t, "the seek", func() bool { return slices.Contains(e.callList(), "seek 1s") })
	e.set(func(e *fakeEngine) { e.queue = append(e.queue, 40*time.Millisecond, 80*time.Millisecond, time.Second) })
	waitFor(t, "the frames", func() bool { return e.queued() == 0 && rec.count("frame") >= 1 })
	var at []time.Duration
	for _, ev := range rec.list() {
		if ev.kind == "frame" {
			at = append(at, ev.at)
		}
	}
	if !slices.Equal(at, []time.Duration{time.Second}) {
		t.Errorf("frames at %v, want only the seek's", at)
	}
	if got := p.Position(); got != time.Second {
		t.Errorf("Position() = %v, want 1s", got)
	}
	p.SeekTo(2 * time.Second)
	waitFor(t, "the seek to the end", func() bool { return slices.Contains(e.callList(), "seek end 2s") })
	closeAndWait(t, p)
	checkReleased(t, e)
}

func TestPlayerLoops(t *testing.T) {
	sys := newFakeSystem()
	e := sys.eng
	e.st = itemReady
	_, p, rec := openFile(t, sys)
	p.SetLooping(true)
	p.Play()
	waitFor(t, "the rate", func() bool { return slices.Contains(e.callList(), "rate 1s") })
	e.set(func(e *fakeEngine) { e.at = 2 * time.Second })
	waitFor(t, "the loop", func() bool { return slices.Contains(e.callList(), "seek 0s") })
	e.set(func(e *fakeEngine) { e.at, e.queue = 0, append(e.queue, 0) })
	waitFor(t, "the first frame again", func() bool { return rec.count("frame") == 1 })
	if rec.count("ended") != 0 {
		t.Error("a player that loops said that it ended")
	}
	calls := e.callList()
	if i := slices.Index(calls, "seek 0s"); i < 0 || i+1 >= len(calls) || calls[i+1] != "rate 1s" {
		t.Errorf("calls %v, want the rate again after the seek to the start", calls)
	}
}

func TestPlayerBuffering(t *testing.T) {
	sys := newFakeSystem()
	e := sys.eng
	e.st = itemReady
	e.duration = 0 // a live stream
	v := newVideo("macos", sys)
	rec := &recorder{}
	pl, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: "https://example.com/v.m3u8",
		HTTPHeaders: map[string]string{"A": "b"}}, rec)
	if err != nil {
		t.Fatal(err)
	}
	p := pl.(*player)
	defer closeAndWait(t, p)
	waitFor(t, "ready", func() bool { return rec.count("ready") == 1 })
	if src := sys.opened(); src.URI != "https://example.com/v.m3u8" || src.HTTPHeaders["A"] != "b" {
		t.Errorf("the engine opened %+v", src)
	}
	p.Play()
	e.set(func(e *fakeEngine) { e.wait = true })
	waitFor(t, "buffering", func() bool { return rec.count("buffering") == 1 })
	e.set(func(e *fakeEngine) {
		e.wait = false
		e.ranges = []platform.VideoRange{{Start: 0, End: 3 * time.Second}}
	})
	waitFor(t, "the end of buffering", func() bool { return rec.count("buffering") == 2 })
	waitFor(t, "the ranges", func() bool { return rec.count("buffered") == 1 })
	time.Sleep(5 * pollInterval)
	if got := rec.count("buffered"); got != 1 {
		t.Errorf("Buffered was said %d times for ranges that did not change", got)
	}
	var on []bool
	for _, ev := range rec.list() {
		if ev.kind == "buffering" {
			on = append(on, ev.on)
		}
	}
	if !slices.Equal(on, []bool{true, false}) {
		t.Errorf("Buffering(%v), want true then false", on)
	}
}

func TestPlayerOfAnAsset(t *testing.T) {
	sys := newFakeSystem()
	sys.eng.st = itemReady
	v := newVideo("ios", sys)
	rec := &recorder{}
	pl, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "assets/v.mp4", Data: []byte("the video")}, rec)
	if err != nil {
		t.Fatal(err)
	}
	p := pl.(*player)
	waitFor(t, "ready", func() bool { return rec.count("ready") == 1 })
	src := sys.opened()
	if src.Kind != platform.VideoSourceFile || filepath.Ext(src.URI) != ".mp4" {
		t.Errorf("the engine opened %+v, want a file with the asset's extension", src)
	}
	if data, err := os.ReadFile(src.URI); err != nil || string(data) != "the video" {
		t.Errorf("the file has %q (%v), want the asset", data, err)
	}
	closeAndWait(t, p)
	if _, err := os.Stat(src.URI); !os.IsNotExist(err) {
		t.Errorf("the asset's file is still there after Close (%v)", err)
	}
}

func TestPlayerErrorsOfOpen(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.mp4")
	for _, tc := range []struct {
		name  string
		src   platform.VideoSource
		route string
	}{
		{"relative", platform.VideoSource{Kind: platform.VideoSourceFile, URI: "v.mp4"}, "Video.Open.VideoOpenFailed"},
		{"missing", platform.VideoSource{Kind: platform.VideoSourceFile, URI: missing}, "Video.Open.VideoOpenFailed"},
		{"no kind", platform.VideoSource{URI: "v.mp4"}, "Video.Open.VideoOpenFailed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newVideo("macos", newFakeSystem())
			_, err := v.Open(tc.src, &recorder{})
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tc.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["platform"] != "macos" {
				t.Errorf("metadata %v, want the platform", appErr.Metadata)
			}
			if v.Players() != 0 {
				t.Error("a player that failed to open counts")
			}
		})
	}
}

func TestPlayerErrors(t *testing.T) {
	webm := append([]byte{0x1a, 0x45, 0xdf, 0xa3}, []byte("....webm....V_VP9....")...)
	for _, tc := range []struct {
		name      string
		file      []byte
		openFail  bool
		fail      failure
		afterPlay bool
		noDecoder string
		tag       string
		route     string
		codec     string
	}{
		{name: "the system makes no player", openFail: true, tag: platform.TagVideoOpenFailed,
			route: "player.run->player.open->fakeSystem.prepare->player.open.func1->fakeSystem.open.VideoOpenFailed"},
		{name: "a container that AVFoundation does not read", file: webm,
			fail: failure{domain: avFoundationErrorDomain, code: avErrorFileFormatNotRecognized, description: "Cannot Open",
				underDomain: "NSOSStatusErrorDomain", underCode: -12847},
			tag: platform.TagVideoUnsupported, route: "player.turn->player.onFailure.VideoUnsupported", codec: "vp9"},
		{name: "a codec that the system cannot decode", file: []byte("mp4"),
			fail: failure{domain: avFoundationErrorDomain, code: avErrorDecoderNotFound, description: "Cannot Decode",
				codec: "hevc"},
			tag: platform.TagVideoUnsupported, route: "player.turn->player.onFailure.VideoUnsupported", codec: "hevc"},
		{name: "a file that is not a video", file: []byte("mp4"),
			fail: failure{domain: "NSOSStatusErrorDomain", code: -12848, description: "The operation could not be completed",
				reason: "An unknown error occurred"},
			tag: platform.TagVideoOpenFailed, route: "player.turn->player.onFailure.VideoOpenFailed"},
		{name: "a failure while it plays", file: []byte("mp4"), afterPlay: true,
			fail: failure{domain: avFoundationErrorDomain, code: -11800, description: "The operation could not be completed"},
			tag:  platform.TagVideoPlaybackFailed, route: "player.turn->player.onFailure.VideoPlaybackFailed"},
		{name: "a ready item whose track has no decoder", file: []byte("mp4"), noDecoder: "mpeg2",
			tag: platform.TagVideoUnsupported, route: "player.turn.VideoUnsupported", codec: "mpeg2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys := newFakeSystem()
			sys.openFail = tc.openFail
			e := sys.eng
			if tc.afterPlay || tc.noDecoder != "" {
				e.st, e.noDecoder = itemReady, tc.noDecoder
			}
			v := newVideo("macos", sys)
			rec := &recorder{}
			pl, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videoFile(t, "v.mp4", tc.file)}, rec)
			if err != nil {
				t.Fatal(err)
			}
			p := pl.(*player)
			defer closeAndWait(t, p)
			if tc.afterPlay {
				waitFor(t, "ready", func() bool { return rec.count("ready") == 1 })
			}
			if tc.noDecoder == "" {
				e.set(func(e *fakeEngine) { e.st, e.fail = itemFailed, tc.fail })
			}
			waitFor(t, "the failure", func() bool { return rec.count("failed") == 1 })
			var err2 error
			for _, ev := range rec.list() {
				if ev.kind == "failed" {
					err2 = ev.err
				}
			}
			appErr, ok := errors.FromError(err2)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T", err2)
			}
			if appErr.Tag != tc.tag || !appErr.HasRoute(tc.route) {
				t.Errorf("tag %s, unexpected failure path: %s", appErr.Tag, appErr.Route())
			}
			if tc.codec != "" && appErr.Metadata["codec"] != tc.codec {
				t.Errorf("codec %v, want %s", appErr.Metadata["codec"], tc.codec)
			}
			if !tc.openFail && tc.noDecoder == "" && appErr.Metadata["domain"] != tc.fail.domain {
				t.Errorf("metadata %v, want the error's domain", appErr.Metadata)
			}
			time.Sleep(5 * pollInterval)
			if rec.count("failed") != 1 {
				t.Error("the failure was said more than once")
			}
			if tc.noDecoder != "" && rec.count("ready") != 0 {
				t.Error("a video without a decoder was said to be ready")
			}
		})
	}
}

func TestSniffCodec(t *testing.T) {
	ebml := []byte{0x1a, 0x45, 0xdf, 0xa3}
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"vp9", append(slices.Clone(ebml), "..V_VP9.."...), "vp9"},
		{"vp8", append(slices.Clone(ebml), "..V_VP8.."...), "vp8"},
		{"av1", append(slices.Clone(ebml), "..V_AV1.."...), "av1"},
		{"another webm", append(slices.Clone(ebml), "..V_THEORA.."...), "webm"},
		{"mp4", []byte("....ftypisom"), ""},
		{"empty", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sniffCodec(videoFile(t, "v", tc.data)); got != tc.want {
				t.Errorf("sniffCodec() = %q, want %q", got, tc.want)
			}
		})
	}
	if got := sniffCodec(filepath.Join(t.TempDir(), "missing")); got != "" {
		t.Errorf("sniffCodec of a missing file = %q", got)
	}
}

func TestCodecName(t *testing.T) {
	code := func(s string) uint32 { return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3]) }
	for _, tc := range []struct {
		code uint32
		want string
	}{
		{code("avc1"), "h264"},
		{code("hvc1"), "hevc"},
		{code("vp09"), "vp9"},
		{code("av01"), "av1"},
		{code("mp2v"), "mpeg2"},
		{code("apcn"), "apcn"},
		{code("jpeg"), "jpeg"},
		{0x00000001, "0x1"},
	} {
		if got := codecName(tc.code); got != tc.want {
			t.Errorf("codecName(%#x) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

func TestBGRAToRGBA(t *testing.T) {
	// Two rows of two pixels, with four bytes of padding at the end of each row.
	src := []byte{
		1, 2, 3, 0, 4, 5, 6, 0, 9, 9, 9, 9,
		7, 8, 9, 0, 10, 11, 12, 0, 9, 9, 9, 9,
	}
	dst := make([]byte, 16)
	bgraToRGBA(dst, src, 2, 2, 12)
	want := []byte{3, 2, 1, 255, 6, 5, 4, 255, 9, 8, 7, 255, 12, 11, 10, 255}
	if !slices.Equal(dst, want) {
		t.Errorf("bgraToRGBA() = %v, want %v", dst, want)
	}
}
