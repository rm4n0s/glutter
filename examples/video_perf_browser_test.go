//go:build linux && glutter_browser

package examples

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// TestVideoPerfInChromium measures examples/video playing the 1080p H.264 video in Chromium (step 84.6, docs/PERFORMANCE.md
// "Video on every platform"), with WebGPU and with WebGL 2: the CPU of every process of the browser (its GPU process decodes the
// video and the page copies each frame into its texture), the proportional memory of them all, and the Go runtime's memory in
// the page. It runs only with GLUTTER_VIDEO_PERF=1. The browser plays the sound to no server.
func TestVideoPerfInChromium(t *testing.T) {
	skipUnlessVideoPerf(t)
	out := t.TempDir()
	// A video with sound plays only after a gesture of the user, unless the browser is told otherwise.
	t.Setenv(webtest.ExtraFlagsEnv, "--autoplay-policy=no-user-gesture-required")
	ctx := context.Background()
	if _, err := webtool.Build(ctx, webtool.BuildOptions{Package: "./examples/video", Dir: webtest.ModuleRoot(t), OutDir: out}); err != nil {
		t.Fatalf("building examples/video for the web: %v", err)
	}
	for _, renderer := range []string{"webgpu", "webgl"} {
		t.Run(renderer, func(t *testing.T) {
			res, err := webtest.Perf(ctx, webtest.PerfOptions{
				Dir: out, Browser: webtest.Chromium, Width: 640, Height: 640,
				Query: map[string][]string{"GLUTTER_RENDERER": {renderer}, "GLUTTER_VIDEO": {perfVideo}},
				Loads: 1, Settle: perfVideoSettle, Measure: perfVideoWindow, Timeout: 3 * time.Minute,
			})
			if err != nil {
				t.Fatal(err)
			}
			share := float64(res.CPU) / float64(res.Window)
			t.Logf("%s: %.0f%% of a core for every process of the browser, PSS %d MB, the page's Go heap %d MB and Go memory %d MB at the start of the window",
				renderer, 100*share, res.PSS>>20, res.GoHeapStartMB, res.GoSysStartMB)
			if share < 0.05 {
				t.Errorf("the browser used %.1f%% of a core: the page does not play the video\n%s", 100*share, res.Summary())
			}
			if os.Getenv("GLUTTER_VIDEO_DEBUG") != "" {
				t.Log(res.Summary())
			}
		})
	}
}
