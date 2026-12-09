//go:build linux && !android

package gst

import (
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/leaktest"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
	"github.com/rm4n0s/glutter/internal/videotest"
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
