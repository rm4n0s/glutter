package video

import (
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/leaktest"
	"github.com/rm4n0s/glutter/ui"
)

// TestLeaksVideoPlayerControllers opens a video, shows and plays it, and disposes its controller, again and again (step
// 84.1, SPEC §15 "Memory over time"): a controller that is disposed lets its player and its frames go, so the open players,
// the sources of frames of the renderer, the heap and the goroutines stay flat.
func TestLeaksVideoPlayerControllers(t *testing.T) {
	ts := gluttertest.New(t, gluttertest.Opts{DiscardScenes: true, Size: ui.Size{Width: 100, Height: 100}})
	ts.Video().Add("/v.mp4", gluttertest.VideoSpec{Width: 64, Height: 48})
	leaktest.Run(t, "video/controllers disposed", func() func() {
		return func() {
			ts.ClearLogs()
			c := NewVideoPlayerControllerFile("/v.mp4")
			if err := initialized(t, ts, c); err != nil {
				t.Fatal(err)
			}
			ts.PumpWidget(atTopLeft(64, 48, NewVideoPlayer(c)))
			c.Play()
			ts.Pump(250 * time.Millisecond)
			ts.PumpWidget(atTopLeft(64, 48, nil))
			c.Dispose()
			ts.Pump()
			if n := ts.Video().OpenPlayers(); n != 0 {
				t.Fatalf("%d players are open after the dispose", n)
			}
		}
	}, leaktest.Opts{N: 100, Warmup: 20, Counters: map[string]func() int{
		"open players":  ts.Video().OpenPlayers,
		"frame sources": ts.Video().FrameSources,
	}})
	if n := ts.Video().FrameSources(); n != 0 {
		t.Errorf("%d sources of frames are registered after every controller was disposed", n)
	}
}
