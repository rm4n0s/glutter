//go:build linux && !android

package gst

import (
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/leaktest"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/ui"
)

// TestLeaksGStreamerPlayers opens a video, shows its first frame, plays it a little and closes the player, again and again
// (step 84.2, SPEC §15 "Memory over time"): a closed player releases its pipeline, its callback's handle and its C strings, so
// the players, the handles, the C blocks of package dl, the Go heap and the goroutines stay flat. GStreamer's own C heap still
// grows, less and less: 36 KB a player over the first 50, 11 KB over the next 150, and 1.7 KB from 200 to 800
// (LEAKTEST_SCALE=20), with one malloc arena as with many; that is GStreamer's caches filling and the heap's fragments, not a
// pipeline that stays (one holds hundreds of KB of buffers). So the test measures after 60 players, past the fastest growth
// (under the race detector the first 50 grew by 41 KB a player), and the C heap may grow by at most 40 KB a player from N to 4N.
func TestLeaksGStreamerPlayers(t *testing.T) {
	v := newTestVideo(t)
	src := platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path("count-320x240-vp9.webm")}
	// heapAllowed is the C heap in KB less 40 KB for each player opened so far: it must not grow.
	steps := 0
	heapAllowed := func() int { b, _ := dl.CHeapInUse(); return int(b>>10) - 40*steps }
	leaktest.Run(t, "gst/players closed", func() func() {
		return func() {
			steps++
			rec := newRecorder()
			p, err := v.Open(src, rec)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			rec.waitFor(t, 0, "the first frame", 30*time.Second, func(e event) bool { return e.kind == "frame" })
			p.Play()
			time.Sleep(50 * time.Millisecond)
			p.Close()
			waitReleased(t, v)
		}
	}, leaktest.Opts{N: 10, Warmup: 60, Counters: map[string]func() int{
		"players":                     v.Players,
		"handles":                     handleCount,
		"cblocks":                     func() int { return int(dl.LiveBlocks()) },
		"cheapKB less 40 KB a player": heapAllowed,
	}})
}

// loopSink is a platform.VideoSink that keeps no events, so that an hour of frames does not grow the test's own memory: it
// counts the loops (a frame whose time is a second before the last one's) and the failures.
type loopSink struct {
	mu     sync.Mutex
	last   time.Duration
	loops  int
	frames int
	err    error
	signal chan struct{}
}

func (s *loopSink) Frame(_ *ui.Image, at time.Duration) {
	s.mu.Lock()
	s.frames++
	if at+time.Second < s.last {
		s.loops++
		select {
		case s.signal <- struct{}{}:
		default:
		}
	}
	s.last = at
	s.mu.Unlock()
}
func (s *loopSink) Failed(err error) {
	s.mu.Lock()
	s.err = err
	s.mu.Unlock()
	select {
	case s.signal <- struct{}{}:
	default:
	}
}
func (s *loopSink) Ready(platform.VideoInfo)       {}
func (s *loopSink) Playing(bool)                   {}
func (s *loopSink) Buffering(bool)                 {}
func (s *loopSink) Buffered([]platform.VideoRange) {}
func (s *loopSink) Ended()                         {}

// waitLoop waits until the player has looped once more than it had.
func (s *loopSink) waitLoop(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	want := s.loops + 1
	s.mu.Unlock()
	deadline := time.After(10 * time.Second)
	for {
		s.mu.Lock()
		loops, frames, err := s.loops, s.frames, s.err
		s.mu.Unlock()
		if err != nil {
			t.Fatalf("the player failed after %d loops: %v", loops, err)
		}
		if loops >= want {
			return
		}
		select {
		case <-s.signal:
		case <-deadline:
			t.Fatalf("no loop within 10 s, after %d loops and %d frames", loops, frames)
		}
	}
}

// TestLeaksGStreamerPlayerThatLoops plays one video that loops, a step being one more loop of its two seconds (step 84.6,
// SPEC §15 "Memory over time"): the frames that the player copies, its buffers and its seeks to the start release what they
// hold, so the Go heap, the goroutines, the handles, the C blocks of package dl and the C heap stay flat. The default run is
// 15 loops (half a minute); LEAKTEST_SCALE=150 makes it 1,803 loops, an hour. The player plays while the heap is measured, so a
// frame that its goroutine is copying may be live at one measurement and not at the other: the slack of the Go heap is three
// frames (the first hour's run failed on one frame of 300 KB, which a heap profile showed in copyFrame). The C heap is counted in
// MB, and may grow by one: the hour grew it by 0.7 MB, less and less, as GStreamer's caches fill (TestLeaksGStreamerPlayers).
func TestLeaksGStreamerPlayerThatLoops(t *testing.T) {
	v := newTestVideo(t)
	sink := &loopSink{signal: make(chan struct{}, 1)}
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path("count-320x240-vp9.webm")}, sink)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		p.Close()
		waitReleased(t, v)
	})
	p.SetLooping(true)
	p.Play()
	cheapMB := func() int { b, _ := dl.CHeapInUse(); return int(b >> 20) }
	const frameBytes = 320 * 240 * 4
	res := leaktest.Run(t, "gst/player that loops", func() func() {
		return func() { sink.waitLoop(t) }
	}, leaktest.Opts{N: 3, Warmup: 3, SlackBytes: 3 * frameBytes, CounterSlack: 1, Counters: map[string]func() int{
		"players": v.Players,
		"handles": handleCount,
		"cblocks": func() int { return int(dl.LiveBlocks()) },
		"cheapMB": cheapMB,
	}})
	sink.mu.Lock()
	t.Logf("%d loops, %d frames; C heap %v MB at the base, after N and after 4N", sink.loops, sink.frames, res.Counters["cheapMB"])
	sink.mu.Unlock()
}
