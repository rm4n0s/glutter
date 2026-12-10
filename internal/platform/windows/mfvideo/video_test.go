package mfvideo

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// fakeEngine is a scripted engine: the test queues frames and sends events, and reads the calls.
type fakeEngine struct {
	mu       sync.Mutex
	calls    []string
	frames   []time.Duration // the times of the frames that tick gives, in order
	w, h     int
	duration time.Duration
	failPlay bool
	closed   bool
	// sticky makes tick say the last frame again when no new one is queued, as Wine's engine does while it is paused.
	sticky  bool
	last    time.Duration
	hasLast bool
}

func (e *fakeEngine) record(call string) {
	e.mu.Lock()
	e.calls = append(e.calls, call)
	e.mu.Unlock()
}

func (e *fakeEngine) play() error {
	e.record("play")
	e.mu.Lock()
	fail := e.failPlay
	e.mu.Unlock()
	if fail {
		return errors.New(platform.TagVideoPlaybackFailed, "the media engine does not play", "platform", platformName)
	}
	return nil
}
func (e *fakeEngine) pause() error                { e.record("pause"); return nil }
func (e *fakeEngine) seek(at time.Duration) error { e.record("seek " + at.String()); return nil }
func (e *fakeEngine) setLoop(loop bool) error {
	if loop {
		e.record("loop on")
	} else {
		e.record("loop off")
	}
	return nil
}
func (e *fakeEngine) setVolume(float64) error { e.record("volume"); return nil }
func (e *fakeEngine) setRate(float64) error   { e.record("rate"); return nil }
func (e *fakeEngine) info() (int, int, time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.w, e.h, e.duration
}
func (e *fakeEngine) buffered() []platform.VideoRange {
	return []platform.VideoRange{{Start: 0, End: time.Second}}
}
func (e *fakeEngine) tick() (time.Duration, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.frames) == 0 {
		return e.last, e.sticky && e.hasLast
	}
	at := e.frames[0]
	e.frames = e.frames[1:]
	e.last, e.hasLast = at, true
	return at, true
}
func (e *fakeEngine) frame(w, h int) *ui.Image { return ui.NewImageFromRGBA(make([]byte, w*h*4), w, h) }
func (e *fakeEngine) close()                   { e.record("close"); e.mu.Lock(); e.closed = true; e.mu.Unlock() }

func (e *fakeEngine) queue(at ...time.Duration) {
	e.mu.Lock()
	e.frames = append(e.frames, at...)
	e.mu.Unlock()
}

func (e *fakeEngine) queued() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.frames)
}

func (e *fakeEngine) callList() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.calls)
}

// fakeSystem opens one fakeEngine, or fails as the test says.
type fakeSystem struct {
	eng       *fakeEngine
	enterFail bool
	openFail  bool

	mu     sync.Mutex
	events func(event, param1, param2 uint32)
	opened chan struct{}
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{eng: &fakeEngine{w: 4, h: 2, duration: 2 * time.Second}, opened: make(chan struct{})}
}

func (s *fakeSystem) enter() (func(), error) {
	if s.enterFail {
		return nil, errors.New(platform.TagVideoUnsupported, "Windows has no Media Foundation", "platform", platformName, "codec", "")
	}
	return func() {}, nil
}

func (s *fakeSystem) open(src platform.VideoSource, events func(event, param1, param2 uint32)) (engine, error) {
	if s.openFail {
		return nil, errors.New(platform.TagVideoOpenFailed, "the media engine refused the source", "platform", platformName,
			"source", src.URI)
	}
	s.mu.Lock()
	s.events = events
	s.mu.Unlock()
	close(s.opened)
	return s.eng, nil
}

// send gives the player an event of its engine, as a thread of Media Foundation would.
func (s *fakeSystem) send(t *testing.T, kind, param1, param2 uint32) {
	t.Helper()
	select {
	case <-s.opened:
	case <-time.After(5 * time.Second):
		t.Fatal("the engine was not opened")
	}
	s.mu.Lock()
	events := s.events
	s.mu.Unlock()
	events(kind, param1, param2)
}

// sinkEvent is one call of the sink.
type sinkEvent struct {
	kind string // ready, frame, buffering, buffered, ended, failed, playing
	info platform.VideoInfo
	at   time.Duration
	on   bool
	err  error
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
func (r *recorder) Ready(info platform.VideoInfo)         { r.add(sinkEvent{kind: "ready", info: info}) }
func (r *recorder) Frame(_ *ui.Image, at time.Duration)   { r.add(sinkEvent{kind: "frame", at: at}) }
func (r *recorder) Playing(on bool)                       { r.add(sinkEvent{kind: "playing", on: on}) }
func (r *recorder) Buffering(on bool)                     { r.add(sinkEvent{kind: "buffering", on: on}) }
func (r *recorder) Buffered(ranges []platform.VideoRange) { r.add(sinkEvent{kind: "buffered"}) }
func (r *recorder) Ended()                                { r.add(sinkEvent{kind: "ended"}) }
func (r *recorder) Failed(err error)                      { r.add(sinkEvent{kind: "failed", err: err}) }

func (r *recorder) list() []sinkEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

func (r *recorder) kinds() string {
	var ks []string
	for _, e := range r.list() {
		ks = append(ks, e.kind)
	}
	return strings.Join(ks, " ")
}

// waitFor waits until cond holds, or fails the test.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func asset() platform.VideoSource {
	return platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "videos/count.mp4", Data: []byte{1, 2, 3}}
}

// TestPlayerOfAnEngine: the player says Ready with the engine's size and length and that an asset is loaded whole, shows the
// first frame that the engine gives, gives the frames with their times and keeps the time of the last as its position,
// drops the frames of a seek that is not done, and at the end pauses the engine, keeps the length as its position and says Ended.
func TestPlayerOfAnEngine(t *testing.T) {
	sys := newFakeSystem()
	v := &Video{sys: sys}
	rec := &recorder{}
	p, err := v.Open(asset(), rec)
	if err != nil {
		t.Fatal(err)
	}
	sys.send(t, eventLoadedMetadata, 0, 0)
	waitFor(t, "ready", func() bool { return strings.HasPrefix(rec.kinds(), "ready buffered") })
	if got := rec.list()[0].info; got.Width != 4 || got.Height != 2 || got.Duration != 2*time.Second {
		t.Errorf("Ready gave %+v, want 4x2, 2s", got)
	}
	sys.eng.queue(0)
	waitFor(t, "the first frame", func() bool { return strings.Count(rec.kinds(), "frame") == 1 })

	p.Play()
	sys.eng.queue(33*time.Millisecond, 66*time.Millisecond)
	waitFor(t, "two more frames", func() bool { return strings.Count(rec.kinds(), "frame") == 3 })
	if got := p.Position(); got != 66*time.Millisecond {
		t.Errorf("the position is %v, want the time of the last frame, 66ms", got)
	}

	p.Pause()
	p.SeekTo(1500 * time.Millisecond)
	if got := p.Position(); got != 1500*time.Millisecond {
		t.Errorf("the position after SeekTo is %v, want 1.5s", got)
	}
	waitFor(t, "the seek", func() bool { return slices.Contains(sys.eng.callList(), "seek 1.5s") })
	sys.eng.queue(100 * time.Millisecond) // a frame of the time before the seek
	waitFor(t, "the frame before the seek to be taken", func() bool { return sys.eng.queued() == 0 })
	time.Sleep(5 * pollInterval)
	if n := strings.Count(rec.kinds(), "frame"); n != 3 {
		t.Errorf("%d frames after a seek that is not done, want the 3 before it", n)
	}
	sys.send(t, eventSeeked, 0, 0)
	sys.eng.queue(1500 * time.Millisecond)
	waitFor(t, "the frame of the seek", func() bool { return strings.Count(rec.kinds(), "frame") == 4 })
	if got := rec.list()[len(rec.list())-1].at; got != 1500*time.Millisecond {
		t.Errorf("the frame after the seek is at %v, want 1.5s", got)
	}

	p.Play()
	sys.send(t, eventEnded, 0, 0)
	waitFor(t, "the end", func() bool { return strings.HasSuffix(rec.kinds(), "ended") })
	if got := p.Position(); got != 2*time.Second {
		t.Errorf("the position at the end is %v, want the length, 2s", got)
	}
	calls := sys.eng.callList()
	if calls[len(calls)-1] != "pause" {
		t.Errorf("the engine's calls end with %q, want pause after the end: %v", calls[len(calls)-1], calls)
	}

	p.Close()
	waitFor(t, "the release", func() bool { return v.Players() == 0 })
	if !slices.Contains(sys.eng.callList(), "close") {
		t.Error("the engine was not closed")
	}
	n := len(rec.list())
	sys.send(t, eventEnded, 0, 0)
	time.Sleep(10 * pollInterval)
	if len(rec.list()) != n {
		t.Errorf("the sink was told %v after Close", rec.list()[n:])
	}
}

// TestPlayerStepsToTheFrameOfAPausedSeek: an engine that gives no frame of a seek while it is paused (Wine's) is played, muted,
// to the first frame of the seek's time (one from before the seek is dropped) and paused again; the frames that it gives after that pause are held until the next play, and the volume
// comes back.
func TestPlayerStepsToTheFrameOfAPausedSeek(t *testing.T) {
	sys := newFakeSystem()
	v := &Video{sys: sys}
	rec := &recorder{}
	p, err := v.Open(asset(), rec)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	sys.send(t, eventLoadedMetadata, 0, 0)
	sys.eng.queue(0)
	waitFor(t, "the first frame", func() bool { return strings.Count(rec.kinds(), "frame") == 1 })
	n := len(sys.eng.callList())
	p.SeekTo(time.Second)
	waitFor(t, "the seek", func() bool { return slices.Contains(sys.eng.callList(), "seek 1s") })
	sys.send(t, eventSeeked, 0, 0)
	waitFor(t, "the step", func() bool { return slices.Contains(sys.eng.callList()[n:], "play") })
	waitFor(t, "the step's seek", func() bool { return len(sys.eng.callList()) >= n+4 })
	if got, want := sys.eng.callList()[n:], []string{"seek 1s", "volume", "play", "seek 1s"}; !slices.Equal(got, want) {
		t.Errorf("the engine was called %v, want %v", got, want)
	}
	sys.send(t, eventSeeked, 0, 0)
	sys.eng.queue(100*time.Millisecond, time.Second, time.Second+33*time.Millisecond) // a frame of the time before the seek first
	waitFor(t, "the frame of the seek", func() bool { return strings.Count(rec.kinds(), "frame") == 2 })
	if got := rec.list()[len(rec.list())-1].at; got != time.Second {
		t.Errorf("the step gave the frame of %v, want the seek's, 1s", got)
	}
	waitFor(t, "the pause", func() bool { return len(sys.eng.callList()) >= n+6 })
	if got, want := sys.eng.callList()[n:], []string{"seek 1s", "volume", "play", "seek 1s", "volume", "pause"}; !slices.Equal(got, want) {
		t.Errorf("the engine was called %v, want %v", got, want)
	}
	waitFor(t, "the frame after the pause to be taken", func() bool { return sys.eng.queued() == 0 })
	time.Sleep(5 * pollInterval)
	if got := strings.Count(rec.kinds(), "frame"); got != 2 {
		t.Errorf("%d frames, want 2: the frame after the step's pause is not the position's", got)
	}
	if got := p.Position(); got != time.Second {
		t.Errorf("the position is %v, want 1s", got)
	}
	p.Play()
	sys.eng.queue(time.Second + 66*time.Millisecond)
	waitFor(t, "a frame of the playback", func() bool { return strings.Count(rec.kinds(), "frame") == 3 })
}

// TestPlayerOfAnEngineThatRepeatsItsFrame: an engine whose tick says the frame it shows again and again while it is paused
// (Wine's) gives that frame once, and a paused seek still steps to its frame.
func TestPlayerOfAnEngineThatRepeatsItsFrame(t *testing.T) {
	sys := newFakeSystem()
	sys.eng.sticky = true
	v := &Video{sys: sys}
	rec := &recorder{}
	p, err := v.Open(asset(), rec)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	sys.send(t, eventLoadedMetadata, 0, 0)
	sys.eng.queue(0)
	waitFor(t, "the first frame", func() bool { return strings.Count(rec.kinds(), "frame") == 1 })
	time.Sleep(20 * pollInterval)
	if n := strings.Count(rec.kinds(), "frame"); n != 1 {
		t.Errorf("%d frames from an engine that says its frame again, want 1", n)
	}
	n := len(sys.eng.callList())
	p.SeekTo(time.Second)
	waitFor(t, "the seek", func() bool { return slices.Contains(sys.eng.callList()[n:], "seek 1s") })
	sys.send(t, eventSeeked, 0, 0)
	waitFor(t, "the step", func() bool { return len(sys.eng.callList()) >= n+4 })
	sys.eng.queue(time.Second) // said before the engine tells that the step's seek is done
	waitFor(t, "the frame to be said", func() bool { return sys.eng.queued() == 0 })
	sys.send(t, eventSeeked, 0, 0)
	waitFor(t, "the frame of the seek", func() bool { return strings.Count(rec.kinds(), "frame") == 2 })
}

// TestPlayerKeepsWhatTheAppAskedBeforeTheSourceOpened: a play, a seek, a loop, a volume and a speed given before the engine has
// loaded the metadata reach it once it has; a looping player does not say Ended.
func TestPlayerKeepsWhatTheAppAskedBeforeTheSourceOpened(t *testing.T) {
	sys := newFakeSystem()
	v := &Video{sys: sys}
	rec := &recorder{}
	p, err := v.Open(asset(), rec)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.SetLooping(true)
	p.SetVolume(0.5)
	p.SetSpeed(2)
	p.SeekTo(time.Second)
	p.Play()
	waitFor(t, "the engine", func() bool { return v.Players() == 1 })
	time.Sleep(10 * pollInterval)
	if calls := sys.eng.callList(); len(calls) != 0 {
		t.Errorf("the engine was called before its metadata: %v", calls)
	}
	sys.send(t, eventLoadedMetadata, 0, 0)
	want := []string{"loop on", "volume", "rate", "seek 1s", "play"}
	waitFor(t, "the calls", func() bool { return len(sys.eng.callList()) >= len(want) })
	if got := sys.eng.callList(); !slices.Equal(got, want) {
		t.Errorf("the engine was called %v, want %v", got, want)
	}
	sys.send(t, eventEnded, 0, 0)
	time.Sleep(10 * pollInterval)
	if strings.Contains(rec.kinds(), "ended") {
		t.Error("a looping player said Ended")
	}
}

// TestPlayerBuffering: the engine's buffering events reach the sink once each, and the loaded parts of a URL come with its
// progress.
func TestPlayerBuffering(t *testing.T) {
	sys := newFakeSystem()
	v := &Video{sys: sys}
	rec := &recorder{}
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: "http://example.invalid/count.mp4"}, rec)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	sys.send(t, eventLoadedMetadata, 0, 0)
	sys.send(t, eventBufferingStarted, 0, 0)
	sys.send(t, eventBufferingStarted, 0, 0)
	sys.send(t, eventProgress, 0, 0)
	sys.send(t, eventBufferingEnded, 0, 0)
	waitFor(t, "the events", func() bool { return strings.Count(rec.kinds(), "buffering") == 2 })
	if got, want := rec.kinds(), "ready buffering buffered buffering"; got != want {
		t.Errorf("the sink was told %q, want %q (a URL is not loaded whole at once)", got, want)
	}
}

// TestPlayerErrors: the errors of the engine, of making it and of the source, each with its tag and route.
func TestPlayerErrors(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(*fakeSystem)
		events [][3]uint32
		tag    string
		route  string
		meta   map[string]any
	}{
		{"source not supported", nil, [][3]uint32{{eventError, errSrcNotSupported, 0xC00D36C4}},
			platform.TagVideoUnsupported, "player.run->player.onEvent.VideoUnsupported",
			map[string]any{"codec": "", "hresult": "0xc00d36c4", "reason": "its container or codec is not supported"}},
		{"network", nil, [][3]uint32{{eventError, errNetwork, 0x80070002}},
			platform.TagVideoOpenFailed, "player.run->player.onEvent.VideoOpenFailed",
			map[string]any{"reason": "the source could not be read", "source": "videos/count.mp4"}},
		{"decode after the metadata", nil, [][3]uint32{{eventLoadedMetadata, 0, 0}, {eventError, errDecode, 0x80004005}},
			platform.TagVideoPlaybackFailed, "player.run->player.onEvent.VideoPlaybackFailed",
			map[string]any{"reason": "the video could not be decoded"}},
		{"no Media Foundation", func(s *fakeSystem) { s.enterFail = true }, nil,
			platform.TagVideoUnsupported, "player.run->fakeSystem.enter.VideoUnsupported", nil},
		{"a source the engine refuses", func(s *fakeSystem) { s.openFail = true }, nil,
			platform.TagVideoOpenFailed, "player.run->fakeSystem.open.VideoOpenFailed", nil},
		{"a play that fails", func(s *fakeSystem) { s.eng.failPlay = true }, [][3]uint32{{eventLoadedMetadata, 0, 0}},
			platform.TagVideoPlaybackFailed, "player.run->player.onEvent->player.sayReady->fakeEngine.play.VideoPlaybackFailed", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sys := newFakeSystem()
			if tt.setup != nil {
				tt.setup(sys)
			}
			v := &Video{sys: sys}
			rec := &recorder{}
			p, err := v.Open(asset(), rec)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			p.Play()
			for _, e := range tt.events {
				sys.send(t, e[0], e[1], e[2])
			}
			waitFor(t, "the failure", func() bool { return strings.Contains(rec.kinds(), "failed") })
			var got error
			for _, e := range rec.list() {
				if e.kind == "failed" {
					got = e.err
				}
			}
			appErr, ok := errors.FromError(got)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", got, got)
			}
			if appErr.Tag != tt.tag || !appErr.HasRoute(tt.route) {
				t.Errorf("got %s via %s, want %s via %s", appErr.Tag, appErr.Route(), tt.tag, tt.route)
			}
			if appErr.Metadata["platform"] != platformName {
				t.Errorf("the platform is %v", appErr.Metadata["platform"])
			}
			for k, want := range tt.meta {
				if appErr.Metadata[k] != want {
					t.Errorf("%s is %v, want %v", k, appErr.Metadata[k], want)
				}
			}
			if tt.events != nil {
				sys.send(t, eventEnded, 0, 0)
			}
			time.Sleep(5 * pollInterval)
			if n := strings.Count(rec.kinds(), "failed"); n != 1 || strings.Contains(rec.kinds(), "ended") {
				t.Errorf("after the failure the sink was told %q, want nothing more", rec.kinds())
			}
		})
	}
}

// TestPlayerErrorsOfAURL: when the engine cannot open a URL, its server is asked (with the source's headers): one that answers
// with an error status, or does not answer, is VideoOpenFailed with what it said; one that answers is VideoUnsupported.
func TestPlayerErrorsOfAURL(t *testing.T) {
	var gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Token")
		if r.URL.Path == "/missing.mp4" {
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	tests := []struct {
		name, url, tag, reason string
	}{
		{"error status", srv.URL + "/missing.mp4", platform.TagVideoOpenFailed, "404 Not Found"},
		{"no server", gone.URL + "/count.mp4", platform.TagVideoOpenFailed, "the server does not answer"},
		{"a server that answers", srv.URL + "/count.mp4", platform.TagVideoUnsupported, "its container or codec is not supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sys := newFakeSystem()
			v := &Video{sys: sys}
			rec := &recorder{}
			p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: tt.url,
				HTTPHeaders: map[string]string{"X-Token": "t1"}}, rec)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			sys.send(t, eventError, errSrcNotSupported, 0x80004003)
			waitFor(t, "the failure", func() bool { return strings.Contains(rec.kinds(), "failed") })
			got := rec.list()[len(rec.list())-1].err
			appErr, ok := errors.FromError(got)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", got, got)
			}
			reason, _ := appErr.Metadata["reason"].(string)
			if appErr.Tag != tt.tag || !appErr.HasRoute("player.run->player.onEvent."+tt.tag) || !strings.HasPrefix(reason, tt.reason) {
				t.Errorf("got %s via %s %v, want %s with the reason %q", appErr.Tag, appErr.Route(), appErr.Metadata, tt.tag, tt.reason)
			}
		})
	}
	if gotHeader != "t1" {
		t.Errorf("the server got the header %q, want the source's t1", gotHeader)
	}
}

// TestPlayerErrorsOfOpen: a file that is not there, a relative path and a source with no kind fail in Open, with their routes.
func TestPlayerErrorsOfOpen(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.mp4")
	tests := []struct {
		name  string
		src   platform.VideoSource
		route string
	}{
		{"missing file", platform.VideoSource{Kind: platform.VideoSourceFile, URI: missing}, "Video.Open.VideoOpenFailed"},
		{"relative path", platform.VideoSource{Kind: platform.VideoSourceFile, URI: "count.mp4"}, "Video.Open.VideoOpenFailed"},
		{"no kind", platform.VideoSource{URI: "count.mp4"}, "Video.Open.VideoOpenFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &Video{sys: newFakeSystem()}
			p, err := v.Open(tt.src, &recorder{})
			if err == nil {
				p.Close()
				t.Fatal("Open succeeded")
			}
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute(tt.route) || appErr.Metadata["platform"] != platformName {
				t.Errorf("got %s via %s %v", appErr.Tag, appErr.Route(), appErr.Metadata)
			}
			if v.Players() != 0 {
				t.Errorf("%d players after a failed Open", v.Players())
			}
		})
	}
}

// TestFramesOfBGRAPixels: the BGRA rows of a bitmap, with the padding of their stride, become opaque RGBA; too few bytes give
// no image.
func TestFramesOfBGRAPixels(t *testing.T) {
	pix := []byte{
		10, 20, 30, 0, 40, 50, 60, 0, 99, 99,
		70, 80, 90, 0, 1, 2, 3, 0, 99, 99,
	}
	img := imageOfBGRA(pix, 10, 2, 2)
	if img == nil {
		t.Fatal("no image")
	}
	want := []byte{30, 20, 10, 255, 60, 50, 40, 255, 90, 80, 70, 255, 3, 2, 1, 255}
	if got := img.Pixels(); !slices.Equal(got, want) {
		t.Errorf("the pixels are %v, want %v", got, want)
	}
	for _, tt := range []struct {
		name         string
		stride, w, h int
	}{{"short", 10, 2, 3}, {"stride below the width", 4, 2, 2}, {"no size", 10, 0, 2}} {
		if img := imageOfBGRA(pix, tt.stride, tt.w, tt.h); img != nil {
			t.Errorf("%s: an image of %d bytes, want none", tt.name, len(pix))
		}
	}
}
