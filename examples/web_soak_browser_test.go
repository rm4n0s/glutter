//go:build glutter_browser

package examples

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// The limits of the soak of examples/game3d in Chromium on WebGL 2 (step 67.11): what the page's memory may grow by from the
// start of the measurement to its end. The Go runtime's memory from the system (the WebAssembly memory, which never shrinks)
// is the number that a leak of the Go side moves for good; the JavaScript heap holds the browser's objects that the WebGL
// device makes (buffers, textures, programs and their wrappers).
const (
	soakGoSysGrowthMB   = 16
	soakJSHeapGrowthMB  = 16
	soakDefaultDuration = 600
)

// TestBrowserSoakGame3DOnWebGL runs examples/game3d (a release build, the level drawn at every frame) in Chromium with
// GLUTTER_RENDERER=webgl for GLUTTER_WEB_SOAK seconds (600 when it is set to 1; the test is skipped when it is not set, as the
// other soaks are), and reads the page's memory at the start and at the end of the measurement: the Go runtime's (the
// engine's frame statistics) and Chromium's JavaScript heap (performance.memory, every two seconds; its lows, since it rises
// and falls with the collections). Neither may grow by more than its limit, and the frames must keep coming. Run it alone,
// with -timeout over its length. GLUTTER_WEB_SOAK_RENDERER=webgpu runs the same soak on WebGPU, for a comparison.
func TestBrowserSoakGame3DOnWebGL(t *testing.T) {
	v := os.Getenv("GLUTTER_WEB_SOAK")
	if v == "" {
		t.Skip("GLUTTER_WEB_SOAK is not set: the soak of game3d on WebGL runs only when asked for (seconds, or 1 for 600)")
	}
	seconds, err := strconv.Atoi(v)
	if err != nil || seconds <= 0 {
		t.Fatalf("GLUTTER_WEB_SOAK=%q is not a number of seconds", v)
	}
	if seconds == 1 {
		seconds = soakDefaultDuration
	}
	measure := time.Duration(seconds) * time.Second
	renderer := os.Getenv("GLUTTER_WEB_SOAK_RENDERER") // webgl unless it says webgpu, for a comparison
	if renderer == "" {
		renderer = "webgl"
	}
	out, err := os.MkdirTemp("", "glutter-example-web-soak-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(out) }) // a temporary directory: a leftover is harmless
	// A full collection before each report of the JavaScript heap (the page calls gc()), and exact numbers.
	t.Setenv(webtest.ExtraFlagsEnv, "--js-flags=--expose-gc --enable-precise-memory-info")
	ctx := context.Background()
	if _, err := webtool.Build(ctx, webtool.BuildOptions{Package: "./examples/game3d", Dir: webtest.ModuleRoot(t), OutDir: out}); err != nil {
		t.Fatalf("building game3d for the web: %v", err)
	}
	res, err := webtest.Perf(ctx, webtest.PerfOptions{
		Dir: out, Browser: webtest.Chromium, Query: map[string][]string{"GLUTTER_RENDERER": {renderer}},
		Loads: 1, Settle: 10 * time.Second, Measure: measure, Timeout: measure + 3*time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Frames) == 0 || res.GoSysStartMB < 0 {
		t.Fatalf("the soak has no numbers: %d statistics lines, Go memory from %d MB", len(res.Frames), res.GoSysStartMB)
	}
	last := res.Frames[len(res.Frames)-1]
	fps := 0
	for _, f := range res.Frames {
		fps += f.FPS
	}
	// The JavaScript heap rises and falls with V8's collections: a leak raises its lows, so the lowest report of the first
	// quarter of the soak is compared with the lowest of the last quarter.
	n := len(res.JSHeap)
	if n < 8 {
		t.Fatalf("only %d reports of the JavaScript heap", n)
	}
	low := func(v []int64) float64 { return float64(slices.Min(v)) / (1 << 20) }
	jsFirst, jsLast := low(res.JSHeap[:n/4]), low(res.JSHeap[n-n/4:])
	var series []string
	for i := 0; i < n; i += max(1, n/20) {
		series = append(series, strconv.FormatFloat(float64(res.JSHeap[i])/(1<<20), 'f', 1, 64))
	}
	t.Logf("the JavaScript heap after a collection, MB, through the soak: %s", strings.Join(series, " "))
	t.Logf("%s, game3d on %s: %.1f frames a second; the Go heap %d MB then %d MB, the Go runtime's memory %d MB then %d MB, "+
		"the JavaScript heap %.1f MB then %.1f MB (its lows: %.1f MB in the first quarter, %.1f MB in the last; highest %.1f MB); "+
		"the browser took %.0f%% of a core",
		measure, res.Renderer, float64(fps)/float64(len(res.Frames)), res.GoHeapStartMB, last.GoHeapMB, res.GoSysStartMB, last.GoSysMB,
		float64(res.JSHeapStart)/(1<<20), float64(res.JSHeapEnd)/(1<<20), jsFirst, jsLast, float64(slices.Max(res.JSHeap))/(1<<20),
		100*res.CPU.Seconds()/res.Window.Seconds())
	if grew := last.GoSysMB - res.GoSysStartMB; grew > soakGoSysGrowthMB {
		t.Errorf("the Go runtime's memory grew by %d MB in %s, more than %d MB", grew, measure, soakGoSysGrowthMB)
	}
	if grew := jsLast - jsFirst; grew > soakJSHeapGrowthMB {
		t.Errorf("the lows of the JavaScript heap grew by %.1f MB in %s, more than %d MB", grew, measure, soakJSHeapGrowthMB)
	}
	if last.FPS == 0 {
		t.Error("the last second of the soak drew no frame")
	}
}
