//go:build linux && glutter_wine

package examples

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/procstat"
	"github.com/rm4n0s/glutter/internal/winetest"
	"github.com/rm4n0s/glutter/internal/wintool"
)

// TestVideoPerfUnderWine measures examples/video playing the 1080p H.264 video under Wine (step 84.6, docs/PERFORMANCE.md
// "Video on every platform"), with Direct3D 12 (vkd3d on lavapipe, so the GPU's work is on the CPU too) and the software
// renderer: the CPU and the memory of the app's process, where Wine's media engine decodes through the host's GStreamer, and of
// every process of the prefix (wineserver, the services). It runs only with GLUTTER_VIDEO_PERF=1, under
// scripts/headless-audio.sh.
func TestVideoPerfUnderWine(t *testing.T) {
	skipUnlessVideoPerf(t)
	if os.Getenv("GLUTTER_AUDIO_SERVER_RUNTIME") == "" {
		t.Skip("run under scripts/headless-audio.sh, so that the sound never reaches the machine's")
	}
	h, err := winetest.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := h.Stop(stop); err != nil {
			t.Errorf("Stop: %v", err)
		}
		if left := winetest.Leftovers(h.Root); len(left) > 0 {
			t.Errorf("processes left running:\n%s", strings.Join(left, "\n"))
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	res, err := wintool.Build(ctx, wintool.ExecRunner{}, wintool.BuildOptions{
		Package: "./examples/video", Dir: h.Root, Out: filepath.Join(t.TempDir(), "video.exe"),
	})
	if err != nil {
		t.Fatalf("glutter-windows build ./examples/video: %v", err)
	}
	prefix := winetest.PrefixDir(h.Root, h.Environment())
	for _, renderer := range []string{"d3d12", "soft"} {
		t.Run(renderer, func(t *testing.T) {
			var ended atomic.Bool
			runDone := make(chan error, 1)
			go func() {
				_, err := h.Run(ctx, res.Exes[0].Path, winetest.RunOptions{
					Env:     []string{"GLUTTER_RENDERER=" + renderer, "GLUTTER_VIDEO=" + perfVideo},
					Timeout: perfVideoSettle + perfVideoWindow + 15*time.Second,
				})
				ended.Store(true)
				runDone <- err
			}()
			app := func(p procstat.Process) bool {
				return strings.EqualFold(p.Name, "video.exe") && procstat.WithEnv("WINEPREFIX", prefix)(p)
			}
			// The settle starts when the program does; Wine's start takes a few seconds of its own.
			deadline := time.Now().Add(time.Minute)
			for {
				u, err := procstat.Of("/proc", app)
				if err != nil {
					t.Fatal(err)
				}
				if u.Processes > 0 {
					break
				}
				if time.Now().After(deadline) || ended.Load() {
					t.Fatal("video.exe did not start")
				}
				time.Sleep(100 * time.Millisecond)
			}
			// The read of the app's process also reads every process of the prefix, at the same moments.
			var whole []procstat.Usage
			var wholeAt []time.Time
			u := measureVideo(t, func() (procstat.Usage, error) {
				w, err := procstat.Of("/proc", procstat.WithEnv("WINEPREFIX", prefix))
				if err != nil {
					return procstat.Usage{}, err
				}
				whole, wholeAt = append(whole, w), append(wholeAt, time.Now())
				return procstat.Of("/proc", app)
			}, func() bool { return !ended.Load() })
			all := videoUsage{
				CoreShare: float64(whole[1].CPU-whole[0].CPU) / float64(wholeAt[1].Sub(wholeAt[0])),
				PSS:       whole[1].PSS, RSS: whole[1].RSS, Processes: whole[1].Processes,
			}
			t.Logf("%s: the app: %v; every process of the prefix: %v", renderer, u, all)
			if u.CoreShare < 0.01 {
				t.Errorf("the app used %.1f%% of a core: it does not play the video", 100*u.CoreShare)
			}
			if err := <-runDone; err != nil {
				t.Logf("the run ended with %v (its timeout ends it)", err)
			}
		})
	}
}
