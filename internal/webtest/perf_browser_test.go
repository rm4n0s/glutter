//go:build glutter_browser

package webtest

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// TestBrowserPerfMeasuresTheCounter runs the measurement that scripts/perf-web.sh makes, on the
// counter in each browser: the starts are timed (the later ones with app.wasm in the cache), the
// idle counter asks for no frame and arms no timer while nothing happens, the CPU time of the
// browser is read, and a click on the floating action button is answered by a frame. The idle
// counter is measured once the renderer gave back what its frames needed, explicit.IdleGiveBack
// after the last frame (step 73.6): the timer of that one wake fell in the window about one run
// in three.
func TestBrowserPerfMeasuresTheCounter(t *testing.T) {
	dir := t.TempDir()
	if _, err := webtool.Build(context.Background(), webtool.BuildOptions{Package: "./examples/counter", Dir: ModuleRoot(t), OutDir: dir}); err != nil {
		t.Fatal(err)
	}
	EachBrowser(t, func(t *testing.T, b Browser) {
		t.Run("idle", func(t *testing.T) {
			res, err := Perf(context.Background(), PerfOptions{
				Dir: dir, Browser: b, Width: 480, Height: 640, Loads: 2, Settle: explicit.IdleGiveBack + time.Second, Measure: 3 * time.Second, Timeout: 90 * time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.FirstFrames) != 2 || res.FirstFrames[0] <= 0 || res.FirstFrames[1] <= 0 {
				t.Errorf("FirstFrames = %v, want two times", res.FirstFrames)
			}
			// The program's name holds its hash and it is immutable (step 83.2): the second load takes it from the cache without
			// a byte over the network, not even a request to revalidate it.
			if res.WasmRequests != 1 {
				t.Errorf("the server answered %d requests for the program in two loads, want one", res.WasmRequests)
			}
			t.Logf("%s: the program took %v bytes over the network in the two loads", b, startBytes(res.Starts))
			if res.Renderer == "" {
				t.Error("the renderer of the first frame was not read")
			}
			if res.RAFCalls != 0 || res.TimerCalls != 0 {
				t.Errorf("the idle counter asked for %d animation frames and %d timers, want none", res.RAFCalls, res.TimerCalls)
			}
			if res.Window < 2*time.Second || res.CPU < 0 {
				t.Errorf("window %v, CPU %v", res.Window, res.CPU)
			}
		})
		t.Run("click", func(t *testing.T) {
			res, err := Perf(context.Background(), PerfOptions{
				Dir: dir, Browser: b, Width: 480, Height: 640, Loads: 1, Timeout: 90 * time.Second,
				Clicks: [][2]float64{{436, 596}}, ClickGap: 600 * time.Millisecond,
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Clicks) != 1 {
				t.Fatalf("Clicks = %v, want one", res.Clicks)
			}
			if c := res.Clicks[0]; c.Latency <= 0 || len(c.Frames) == 0 || c.Max <= 0 {
				t.Errorf("the click was not answered by a frame: %+v", c)
			}
		})
		t.Run("blank", func(t *testing.T) {
			res, err := Perf(context.Background(), PerfOptions{Browser: b, Blank: true, Settle: time.Second, Measure: 2 * time.Second, Timeout: 60 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			if res.Window < time.Second || len(res.FirstFrames) != 0 {
				t.Errorf("window %v, first frames %v", res.Window, res.FirstFrames)
			}
		})
	})
}

// TestBrowserPerfStartsTheFrameworkBeforeTheDevice measures the counter's start in Chromium with WebGPU (step 83.3): the
// framework starts and builds the first frame while the browser gives the WebGPU device, which the loader asked for while the
// program downloaded, so the engine's stages show the first frame waiting for the device after the framework started, and the
// warm starts are no slower than step 83.1's (0.93 s; the targets and the medians of record are docs/PERFORMANCE.md's, from
// glutter-web perf runs on an idle machine).
func TestBrowserPerfStartsTheFrameworkBeforeTheDevice(t *testing.T) {
	dir := t.TempDir()
	if _, err := webtool.Build(context.Background(), webtool.BuildOptions{Package: "./examples/counter", Dir: ModuleRoot(t), OutDir: dir}); err != nil {
		t.Fatal(err)
	}
	EachBrowser(t, func(t *testing.T, b Browser) {
		if b != Chromium {
			t.Skip("the start is measured in Chromium, whose WebGPU device is most of it")
		}
		res, err := Perf(context.Background(), PerfOptions{
			Dir: dir, Browser: b, Loads: 4, Settle: time.Second, Measure: time.Second, Timeout: 2 * time.Minute,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(res.Renderer, "webgpu") {
			t.Skipf("the renderer is %q: this browser gave no WebGPU device", res.Renderer)
		}
		at := map[string]time.Duration{}
		for _, st := range res.ColdStages {
			if _, ok := at[st.Stage]; !ok {
				at[st.Stage] = st.SinceRun
			}
		}
		started, okStarted := at["framework started"]
		waits, okWaits := at["first frame waits for the GPU device"]
		if !okStarted || !okWaits || waits < started {
			t.Errorf("the cold start's stages are %+v: want the first frame waiting for the GPU device after the framework started", res.ColdStages)
		}
		if len(res.FirstFrames) != 4 {
			t.Fatalf("FirstFrames = %v, want four", res.FirstFrames)
		}
		warm := append([]time.Duration(nil), res.FirstFrames[1:]...)
		slices.Sort(warm)
		t.Logf("first frames: cold %v, warm %v", res.FirstFrames[0], warm)
		if median := warm[1]; median > 930*time.Millisecond {
			t.Errorf("the warm first frame took %v (median of three), more than step 83.1's 0.93 s", median)
		}
	})
}

// startBytes are the bytes of the program over the network in each start.
func startBytes(starts []PerfStart) []int64 {
	out := make([]int64, len(starts))
	for i, s := range starts {
		out[i] = s.Bytes
	}
	return out
}
