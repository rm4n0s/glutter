//go:build windows && glutter_wine

package mfvideo

// These tests run inside Wine (scripts/wine-exec.sh), with the sound of Wine's media engine going to the private audio server of
// scripts/headless-audio.sh, which plays to no sound card; without it they skip, and never play on the machine's:
//
//	scripts/headless-audio.sh -- env GOOS=windows go test -tags glutter_wine -exec "$PWD/scripts/wine-exec.sh" -run PlaysAVideo ./internal/platform/windows/mfvideo
//
// Wine 11's media engine plays through its GStreamer, so what it plays is what the host's GStreamer has the plugins of.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/ui"
)

func requirePrivateAudio(t *testing.T) {
	t.Helper()
	if os.Getenv("GLUTTER_AUDIO_SERVER_RUNTIME") == "" {
		t.Skip("no private audio server: run this with scripts/headless-audio.sh, so that the sound never reaches the machine's")
	}
}

// wineEvent is one call of the sink, with the number its frame shows.
type wineEvent struct {
	kind   string
	info   platform.VideoInfo
	number int
	at     time.Duration
	wall   time.Time
	err    error
}

// wineRecorder is a platform.VideoSink that keeps the events.
type wineRecorder struct {
	mu     sync.Mutex
	events []wineEvent
}

func (r *wineRecorder) add(e wineEvent) {
	e.wall = time.Now()
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
}
func (r *wineRecorder) Ready(info platform.VideoInfo) { r.add(wineEvent{kind: "ready", info: info}) }
func (r *wineRecorder) Frame(img *ui.Image, at time.Duration) {
	n, ok := fake.VideoFrameNumber(img.Pixels(), 4*img.Width(), 0, 0, img.Width(), img.Height())
	if !ok {
		n = -1
	}
	r.add(wineEvent{kind: "frame", number: n, at: at})
}
func (r *wineRecorder) Playing(bool)                   {}
func (r *wineRecorder) Buffering(bool)                 {}
func (r *wineRecorder) Buffered([]platform.VideoRange) { r.add(wineEvent{kind: "buffered"}) }
func (r *wineRecorder) Ended()                         { r.add(wineEvent{kind: "ended"}) }
func (r *wineRecorder) Failed(err error)               { r.add(wineEvent{kind: "failed", err: err}) }

func (r *wineRecorder) since(i int) []wineEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]wineEvent(nil), r.events[min(i, len(r.events)):]...)
}

func (r *wineRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

// waitFor waits until an event from index i on satisfies ok, and returns it.
func (r *wineRecorder) waitFor(t *testing.T, i int, what string, timeout time.Duration, ok func(wineEvent) bool) wineEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, e := range r.since(i) {
			if e.kind == "failed" && what != "failed" {
				t.Fatalf("waiting for %s, the player failed: %v", what, e.err)
			}
			if ok(e) {
				return e
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %s within %v; events: %s", what, timeout, describeWine(r.since(i)))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func describeWine(events []wineEvent) string {
	var b strings.Builder
	for _, e := range events {
		switch e.kind {
		case "frame":
			fmt.Fprintf(&b, " frame%d@%v", e.number, e.at.Round(time.Millisecond))
		case "failed":
			fmt.Fprintf(&b, " failed(%v)", e.err)
		default:
			b.WriteString(" " + e.kind)
		}
	}
	return b.String()
}

func waitReleasedWine(t *testing.T, v *Video) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for v.Players() != 0 {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<20)
			buf = buf[:runtime.Stack(buf, true)]
			t.Fatalf("%d players still hold an engine:\n%s", v.Players(), buf)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func assetOf(t *testing.T, name string) platform.VideoSource {
	t.Helper()
	data, err := videotest.Files.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return platform.VideoSource{Kind: platform.VideoSourceAsset, URI: name, Data: data}
}

// TestWinePlaysAVideo plays each test video as an asset with Wine's media engine (-run PlaysAVideo): the size and the length,
// the first frame before Play, the numbers of the frames rise with the clock and none is far from its time, a seek while paused
// lands on its frame, the end, and the loop that starts again without an end. Two things of Wine's engine are allowed for (SPEC
// §34.3): the times of an MP4's frames ignore its edit list, so they are a frame or two after the frame that they show (the
// offset of the first frame, the same for all), and the last frame of a video is not shown before the end.
func TestWinePlaysAVideo(t *testing.T) {
	requirePrivateAudio(t)
	v := New()
	for _, vid := range append(videotest.Videos, videotest.MPEG2) {
		t.Run(vid.Name, func(t *testing.T) {
			if os.Getenv("GLUTTER_MFVIDEO_TRACE") != "" {
				start := time.Now()
				v.trace = func(format string, args ...any) {
					fmt.Fprintf(os.Stderr, "%6d %s\n", time.Since(start).Milliseconds(), fmt.Sprintf(format, args...))
				}
				defer func() { v.trace = nil }()
			}
			rec := &wineRecorder{}
			p, err := v.Open(assetOf(t, vid.Name), rec)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer func() {
				p.Close()
				waitReleasedWine(t, v)
			}()
			ready := rec.waitFor(t, 0, "ready", 30*time.Second, func(e wineEvent) bool { return e.kind == "ready" })
			if ready.info.Width != vid.Width || ready.info.Height != vid.Height {
				t.Errorf("the size is %dx%d, want %dx%d", ready.info.Width, ready.info.Height, vid.Width, vid.Height)
			}
			if d := ready.info.Duration - videotest.Duration; d < -50*time.Millisecond || d > 50*time.Millisecond {
				t.Errorf("the duration is %v, want about %v", ready.info.Duration, videotest.Duration)
			}
			first := rec.waitFor(t, 0, "the first frame", 10*time.Second, func(e wineEvent) bool { return e.kind == "frame" })
			if first.number != 0 {
				t.Errorf("the first frame shows %d, want 0: %s", first.number, describeWine(rec.since(0)))
			}
			offset := first.at
			if maxOffset := 2 * time.Second / videotest.FPS; offset < 0 || offset > maxOffset+time.Millisecond ||
				vid.Container != "mp4" && offset != 0 {
				t.Errorf("the first frame is at %v, want 0 (or up to two frames for an MP4 under Wine)", offset)
			}

			mark := rec.count()
			p.Play()
			rec.waitFor(t, mark, "a frame past 0.8 s", 10*time.Second, func(e wineEvent) bool {
				return e.kind == "frame" && e.at >= 800*time.Millisecond
			})
			p.Pause()
			var frames []wineEvent
			for _, e := range rec.since(mark) {
				if e.kind == "frame" {
					frames = append(frames, e)
				}
			}
			if testing.Verbose() {
				t.Logf("frames: %s", describeWine(frames))
			}
			if len(frames) < 12 {
				t.Errorf("only %d frames in 0.8 s of playback, want at least 12: %s", len(frames), describeWine(frames))
			}
			var wallZero time.Time
			for i, f := range frames {
				if f.number < 0 {
					t.Errorf("frame %d shows no number", i)
					continue
				}
				if want := float64(f.at-offset) * videotest.FPS / float64(time.Second); math.Abs(float64(f.number)-want) > 0.5 {
					t.Errorf("the frame of %v shows %d, want %.0f", f.at, f.number, want)
				}
				if i > 0 && f.number <= frames[i-1].number {
					t.Errorf("frame %d shows %d after %d", i, f.number, frames[i-1].number)
				}
				if wallZero.IsZero() {
					wallZero = f.wall.Add(-f.at)
					continue
				}
				if late := f.wall.Sub(wallZero) - f.at; late < -150*time.Millisecond || late > 400*time.Millisecond {
					t.Errorf("the frame of %v came %v from its time", f.at, late)
				}
			}

			// A seek while paused lands on its frame: the middle of the frames 30, 45 and 12.
			time.Sleep(300 * time.Millisecond)
			for _, n := range []int{30, 45, 12} {
				at := (time.Duration(n)*time.Second + time.Second/2) / videotest.FPS
				mark = rec.count()
				p.SeekTo(at)
				want := videotest.FrameAt(at)
				f := rec.waitFor(t, mark, fmt.Sprintf("the frame of the seek to %v", at), 10*time.Second, func(e wineEvent) bool {
					return e.kind == "frame"
				})
				if f.number != want {
					t.Errorf("the seek to %v shows %d, want %d: %s", at, f.number, want, describeWine(rec.since(mark)))
				}
				time.Sleep(200 * time.Millisecond)
				if more := rec.since(mark); len(more) > 1 {
					t.Errorf("a seek while paused gave more than its frame: %s", describeWine(more))
				}
			}

			// The end.
			mark = rec.count()
			p.SeekTo(1800 * time.Millisecond)
			p.Play()
			rec.waitFor(t, mark, "the end", 10*time.Second, func(e wineEvent) bool { return e.kind == "ended" })
			last := -1
			for _, e := range rec.since(mark) {
				if e.kind == "frame" {
					last = e.number
				}
			}
			if last != videotest.Frames-1 && last != videotest.Frames-2 {
				t.Errorf("the last frame before the end shows %d, want %d (or the one before it, under Wine): %s", last,
					videotest.Frames-1, describeWine(rec.since(mark)))
			}
			if p.Position() != ready.info.Duration {
				t.Errorf("the position at the end is %v, want %v", p.Position(), ready.info.Duration)
			}

			// The loop: past the end the frames start again, and no end is said.
			mark = rec.count()
			p.SetLooping(true)
			p.SeekTo(1700 * time.Millisecond)
			p.Play()
			rec.waitFor(t, mark, "a frame of the second time round", 10*time.Second, func(e wineEvent) bool {
				return e.kind == "frame" && e.number >= 0 && e.number < 10
			})
			p.Pause()
			for _, e := range rec.since(mark) {
				if e.kind == "ended" {
					t.Error("a looping player said Ended")
				}
			}
		})
	}
}

// TestWinePlaysAVideoFromAFile: a file is opened by its path, and its first frame comes.
func TestWinePlaysAVideoFromAFile(t *testing.T) {
	requirePrivateAudio(t)
	src := assetOf(t, videotest.Videos[0].Name)
	path := filepath.Join(t.TempDir(), "count video.mp4") // a space, which the file URL escapes
	if err := os.WriteFile(path, src.Data, 0o600); err != nil {
		t.Fatal(err)
	}
	v := New()
	rec := &wineRecorder{}
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: path}, rec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		p.Close()
		waitReleasedWine(t, v)
	}()
	f := rec.waitFor(t, 0, "the first frame", 30*time.Second, func(e wineEvent) bool { return e.kind == "frame" })
	if f.number != 0 {
		t.Errorf("the first frame shows %d, want 0", f.number)
	}
}

// TestWinePlaysAVideoThatIsNoVideo: bytes that are no video fail with VideoUnsupported, and a URL whose server does not answer
// with VideoOpenFailed, each with the route of the engine's event.
func TestWinePlaysAVideoThatIsNoVideo(t *testing.T) {
	requirePrivateAudio(t)
	tests := []struct {
		name string
		src  platform.VideoSource
		tag  string
	}{
		{"bytes", platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "noise.mp4", Data: []byte(strings.Repeat("not a video ", 400))},
			platform.TagVideoUnsupported},
		{"missing URL", platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: "http://127.0.0.1:9/missing.mp4"},
			platform.TagVideoOpenFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := New()
			rec := &wineRecorder{}
			p, err := v.Open(tt.src, rec)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				p.Close()
				waitReleasedWine(t, v)
			}()
			e := rec.waitFor(t, 0, "failed", 30*time.Second, func(e wineEvent) bool { return e.kind == "failed" })
			appErr, ok := errors.FromError(e.err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", e.err, e.err)
			}
			t.Logf("%s: %s via %s %v", tt.name, appErr.Tag, appErr.Route(), appErr.Metadata)
			if appErr.Tag != tt.tag || !appErr.HasRoute("player.run->player.onEvent."+tt.tag) {
				t.Errorf("got %s via %s, want %s", appErr.Tag, appErr.Route(), tt.tag)
			}
		})
	}
}

// TestWinePlayersLeaveNothing opens and closes players one after the other, most of them at once, while their engine still loads
// the source: every engine is released and the callbacks of the engines are freed. (Each player's MFShutdown waited for good
// here, until Media Foundation was started once for the process.)
func TestWinePlayersLeaveNothing(t *testing.T) {
	requirePrivateAudio(t)
	env, err := sharedNotifyEnv()
	if err != nil {
		t.Fatal(err)
	}
	before := env.host.Stats().Objects
	v := New()
	src := assetOf(t, videotest.Videos[0].Name)
	for i := range 10 {
		rec := &wineRecorder{}
		p, err := v.Open(src, rec)
		if err != nil {
			t.Fatal(err)
		}
		if i%3 == 0 {
			rec.waitFor(t, 0, "the first frame", 30*time.Second, func(e wineEvent) bool { return e.kind == "frame" })
		}
		p.Close()
	}
	waitReleasedWine(t, v)
	deadline := time.Now().Add(10 * time.Second)
	for env.host.Stats().Objects != before {
		if time.Now().After(deadline) {
			t.Fatalf("%d callbacks of engines are alive, want %d", env.host.Stats().Objects, before)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
