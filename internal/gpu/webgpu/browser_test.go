//go:build glutter_browser

package webgpu_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/goldens"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/devicetest"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/gpu/webgpu"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// These tests run the explicit renderer on WebGPU in real browsers (SPEC §17 "Browser tests"). The
// program is internal/gpu/webgpu/gpuwebtest: its mode says what it does, and it posts what it saw.
// Headless Chromium gets WebGPU from the flags in internal/webtest/browser.go (the machine's Vulkan
// GPU; SwiftShader's software adapter only where the flags of a test ask for it); Firefox gets it
// from a preference, where its build has it. Chromium without
// WebGPU fails every test; Firefox without it skips them, saying why in the log and in the skip.

var (
	gpuwebOnce sync.Once
	gpuwebDir  string
	gpuwebErr  error
)

func gpuwebSite(t *testing.T) string {
	t.Helper()
	gpuwebOnce.Do(func() {
		if gpuwebDir, gpuwebErr = os.MkdirTemp("", "glutter-web-gpuwebtest-"); gpuwebErr != nil {
			return
		}
		_, gpuwebErr = webtool.Build(context.Background(), webtool.BuildOptions{
			Debug:   true,
			Package: "./internal/gpu/webgpu/gpuwebtest", Dir: webtest.ModuleRoot(t), OutDir: gpuwebDir,
		})
	})
	if gpuwebErr != nil {
		t.Fatalf("building the WebGPU test program for the web: %v", gpuwebErr)
	}
	return gpuwebDir
}

func TestMain(m *testing.M) {
	code := m.Run()
	if gpuwebDir != "" {
		_ = os.RemoveAll(gpuwebDir) // a temporary directory: a leftover is harmless
	}
	os.Exit(code)
}

// await runs the program in the browser with the query and returns the result it posts.
func await(t *testing.T, b webtest.Browser, query url.Values, timeout time.Duration) json.RawMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout+30*time.Second)
	defer cancel()
	res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: gpuwebSite(t), Browser: b, Query: query, Width: 480, Height: 640, Timeout: timeout}, "gpuweb")
	if err != nil {
		if appErr, ok := errors.FromError(err); ok {
			t.Fatalf("Await in %s: %v (%v)", b, err, appErr.Metadata)
		}
		t.Fatalf("Await in %s: %v", b, err)
	}
	return res.Data
}

// eachBrowserWithWebGPU runs fn for each browser that has WebGPU. Chromium must: the flag that
// turns it on is kept in internal/webtest, and an adapter that is missing there is a failure. A
// browser build without WebGPU (Firefox on Linux, unless its build has the implementation) skips
// its subtest, with the reason that the program found.
func eachBrowserWithWebGPU(t *testing.T, fn func(t *testing.T, b webtest.Browser)) {
	t.Helper()
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var p struct {
			Available bool   `json:"available"`
			Tag       string `json:"tag"`
			Message   string `json:"message"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"probe"}}, time.Minute), &p); err != nil {
			t.Fatal(err)
		}
		if !p.Available {
			if b == webtest.Chromium {
				t.Fatalf("Chromium has no WebGPU (%s: %s): the flags in internal/webtest/browser.go should give it", p.Tag, p.Message)
			}
			t.Skipf("%s has no WebGPU in this environment (%s: %s)", b, p.Tag, p.Message)
		}
		fn(t, b)
	})
}

type diffStats struct{ Pixels, Over8, Over32, Over96, Max int }

func (d diffStats) gputest() gputest.Diff {
	return gputest.Diff{Pixels: d.Pixels, Over8: d.Over8, Over32: d.Over32, Over96: d.Over96, Max: d.Max}
}

type sceneResult struct {
	Name        string    `json:"name"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Frame       diffStats `json:"frame"`
	Snapshot    diffStats `json:"snapshot"`
	Repeat      diffStats `json:"repeat"`
	Skipped     int       `json:"skipped"`
	Unsupported []string  `json:"unsupported"`
	Error       string    `json:"error"`
}

type parityResult struct {
	Scenes     []sceneResult `json:"scenes"`
	Renderer   string        `json:"renderer"`
	Validation []string      `json:"validation"`
}

// TestBrowserEveryProofSceneMatchesSoftware is the parity test of step 3.6 on WebGPU: every proof
// scene (the goldens of the proof tool) is drawn by the explicit renderer into a canvas, read back
// in a later task, and is within the tolerance that the Vulkan and GLES renderers have
// (gputest.ProofTolerances) of what the software renderer draws. The renderer skips nothing; its
// snapshot is the software renderer's, so it is the same pixels; a frame drawn twice is the same
// twice; and the browser reports no validation error for any call.
func TestBrowserEveryProofSceneMatchesSoftware(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res parityResult
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"parity"}}, 10*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s draws with %q", b, res.Renderer)
		if len(res.Validation) != 0 {
			t.Errorf("the browser reported %d validation errors, the first: %s", len(res.Validation), res.Validation[0])
		}
		got := map[string]sceneResult{}
		for _, s := range res.Scenes {
			got[s.Name] = s
		}
		for _, name := range proof.Names() {
			t.Run(name, func(t *testing.T) {
				s, ok := got[name]
				if !ok {
					t.Fatalf("the program did not draw the scene %q", name)
				}
				if s.Error != "" {
					t.Fatalf("the scene failed: %s", s.Error)
				}
				tol, ok := gputest.ProofTolerances[name]
				if !ok {
					t.Fatalf("the proof scene %q has no tolerance in gputest.ProofTolerances", name)
				}
				if s.Skipped != 0 {
					t.Errorf("the renderer skipped %d commands: %v", s.Skipped, s.Unsupported)
				}
				tol.Check(t, name+" frame", s.Frame.gputest())
				if s.Snapshot.Max != 0 {
					t.Errorf("the snapshot (drawn by soft) differs from soft by up to %d levels", s.Snapshot.Max)
				}
				if s.Repeat.Max != 0 {
					t.Errorf("the frame drawn a second time differs from the first by up to %d levels", s.Repeat.Max)
				}
			})
		}
		if len(got) != len(proof.Names()) {
			t.Errorf("the program drew %d scenes, there are %d", len(got), len(proof.Names()))
		}
	})
}

// TestBrowserScenes runs the scenes that every backend of the explicit device runs (SPEC §27.12) on
// the browser's WebGPU: formats, depth, stencil, multisampling, texture kinds, four attachments, the
// clip space and the vertex formats, with no validation error from the browser.
func TestBrowserScenes(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Results    []devicetest.Result `json:"results"`
			Renderer   string              `json:"renderer"`
			Validation []string            `json:"validation"`
			Error      string              `json:"error"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"scenes"}}, 5*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		t.Logf("%s runs the scenes on %q", b, res.Renderer)
		if len(res.Validation) != 0 {
			t.Errorf("the browser reported %d validation errors, the first: %s", len(res.Validation), res.Validation[0])
		}
		if len(res.Results) < 20 {
			t.Errorf("the program ran %d parts of scenes, want every one", len(res.Results))
		}
		for _, r := range res.Results {
			t.Run(r.Name, func(t *testing.T) {
				if r.Skipped != "" {
					t.Skip(r.Skipped)
				}
				for _, f := range r.Failures {
					t.Error(f)
				}
			})
		}
	})
}

// TestBrowserDrawsAFrameThatFillsTheAtlas draws, with the browser's WebGPU, the frame that stopped
// Fishball (step 46.1): shadows whose masks need more tiles at once than the eight pages the
// coverage atlas keeps. It is the reproduction that every platform runs (internal/issues): the
// frame is drawn with nothing left out; a small frame after it frees the pages over the eight; and
// the first frame again, on pages made again, has the pixels it had, with no validation error
// from the browser.
func TestBrowserDrawsAFrameThatFillsTheAtlas(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Lines      []string `json:"lines"`
			Renderer   string   `json:"renderer"`
			Validation []string `json:"validation"`
			Error      string   `json:"error"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"issue"}, "issue": {issues.AtlasFullName}}, 5*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s draws with %q", b, res.Renderer)
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		if len(res.Validation) != 0 {
			t.Errorf("the browser reported %d validation errors, the first: %s", len(res.Validation), res.Validation[0])
		}
		rep, err := issues.ParseAtlasFull(res.Lines)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range rep.Lines() {
			t.Log(line)
		}
		for _, problem := range rep.Problems() {
			t.Error(problem)
		}
	})
}

// TestBrowserAutoDoesNotKeepASoftwareWebGPUAdapter is the reproduction of the owner's report of 2026-12-01
// (internal/issues software-adapter, step 67.10): Chrome with only "Unsafe WebGPU" switched on gave
// SwiftShader's adapter, which draws on the CPU, and auto kept it, so examples/cad was slow. The page app runs
// an app through the engine three times: in a Chromium told to give its software adapter
// (--use-webgpu-adapter=swiftshader, the rest of the browser still on the GPU) under auto, which ends on
// WebGL 2 and logs why; in the same Chromium with WebGPU asked for by name, which keeps the adapter and warns;
// and in the test's usual Chromium under auto, which keeps the GPU's adapter as before. Chromium only: Firefox
// on Linux has no WebGPU, and no flag that gives a software adapter.
func TestBrowserAutoDoesNotKeepASoftwareWebGPUAdapter(t *testing.T) {
	const swiftShader = "--use-webgpu-adapter=swiftshader"
	tests := []struct {
		name     string
		flags    string
		query    url.Values
		renderer string
		software bool
		logs     []string // parts of the engine's log
	}{
		{"auto on SwiftShader", swiftShader, url.Values{}, "webgl", true,
			[]string{"renderer not usable, trying the next", webgpu.TagSoftwareAdapter, "renderer chosen"}},
		{"webgpu by name on SwiftShader", swiftShader, url.Values{"GLUTTER_RENDERER": {"webgpu"}}, "webgpu", true,
			[]string{"WARN the WebGPU adapter draws on the CPU (software): expect it to be slow"}},
		{"auto on the GPU", "", url.Values{}, "webgpu", false, nil},
	}
	t.Run(string(webtest.Chromium), func(t *testing.T) {
		if _, err := webtest.Locate(webtest.Chromium, nil); err != nil {
			t.Fatal(err)
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Setenv(webtest.ExtraFlagsEnv, tc.flags)
				q := url.Values{"mode": {"issue"}, "issue": {issues.SoftwareAdapterName}}
				for k, v := range tc.query {
					q[k] = v
				}
				var res struct {
					Lines []string `json:"lines"`
					Log   string   `json:"log"`
					Error string   `json:"error"`
				}
				if err := json.Unmarshal(await(t, webtest.Chromium, q, 3*time.Minute), &res); err != nil {
					t.Fatal(err)
				}
				if res.Error != "" {
					t.Fatalf("%s\n%s", res.Error, res.Log)
				}
				rep, err := issues.ParseSoftwareAdapter(res.Lines)
				if err != nil {
					t.Fatal(err)
				}
				for _, line := range rep.Lines() {
					t.Log(line)
				}
				t.Log(res.Log)
				for _, problem := range rep.Problems() {
					t.Error(problem)
				}
				if rep.Renderer != tc.renderer || rep.Software != tc.software {
					t.Errorf("the page ended with %q on an adapter that is software: %v; want %q and %v", rep.Renderer, rep.Software, tc.renderer, tc.software)
				}
				for _, want := range tc.logs {
					if !strings.Contains(res.Log, want) {
						t.Errorf("the log does not say %q:\n%s", want, res.Log)
					}
				}
				if !tc.software && strings.Contains(res.Log, "draws on the CPU") {
					t.Errorf("the log calls the GPU's adapter software:\n%s", res.Log)
				}
			})
		}
	})
}

type tagResult struct {
	Tag   string `json:"tag"`
	Route string `json:"route"`
}

// TestBrowserUnavailable: every way WebGPU can fail has its tag, and its route starts at the call
// that the program made. A browser without navigator.gpu or without an adapter is WebGPUUnavailable,
// an adapter that gives no device or an Acquire that is not answered in time is WebGPUDeviceFailed,
// a WGSL module that the browser rejects is ShaderModuleInvalid, an adapter that says it is
// SwiftShader's (its info made so) is WebGPUSoftwareAdapter; then the swapchains of canvases that
// cannot be used.
func TestBrowserUnavailable(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			NoGPU      tagResult `json:"noGPU"`
			NoAdapter  tagResult `json:"noAdapter"`
			NoDevice   tagResult `json:"noDevice"`
			BadShader  tagResult `json:"badShader"`
			Timeout    tagResult `json:"timeout"`
			Software   tagResult `json:"software"`
			OpenOfNil  tagResult `json:"openOfNil"`
			Taken      tagResult `json:"taken"`
			NoCanvas   tagResult `json:"noCanvas"`
			WrongKind  tagResult `json:"wrongKind"`
			Fresh      bool      `json:"fresh"`
			Validation []string  `json:"validation"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"unavailable"}}, time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, tag, route string
			got              tagResult
		}{
			{"no navigator.gpu", "WebGPUUnavailable", "Acquire.", res.NoGPU},
			{"no adapter", "WebGPUUnavailable", "Acquire.", res.NoAdapter},
			{"no device", "WebGPUDeviceFailed", "Acquire.", res.NoDevice},
			{"a shader the browser rejects", "ShaderModuleInvalid", "Acquire.", res.BadShader},
			{"no answer in time", "WebGPUDeviceFailed", "Acquire.", res.Timeout},
			{"an adapter that draws on the CPU", "WebGPUSoftwareAdapter", "Acquire.", res.Software},
			{"no provider", "WebGPUUnavailable", "Open", res.OpenOfNil},
			{"canvas with a 2D context", "WebGPUContextUnavailable", "newSwapchain", res.Taken},
			{"view without a canvas", "WebGPUCanvasNotFound", "newSwapchain", res.NoCanvas},
			{"handle of another kind", "WebGPUSurfaceKindUnsupported", "newSwapchain", res.WrongKind},
		} {
			if tc.got.Tag != tc.tag || !strings.Contains(tc.got.Route, tc.route) || !strings.Contains(tc.got.Route, tc.tag) {
				t.Errorf("%s: got %s via %s, want %s via a route with %s", tc.name, tc.got.Tag, tc.got.Route, tc.tag, tc.route)
			}
		}
		if !res.Fresh {
			t.Error("a new canvas gave no swapchain")
		}
		if len(res.Validation) != 0 {
			t.Errorf("the browser reported validation errors: %v", res.Validation)
		}
	})
}

// TestBrowserStartDoesNotWait: webgpu.Start asks for the device without waiting (step 83.3). Open says GPUDevicePending
// until the device has come, OnDeviceReady then names the window, and the next Open gives the device; a browser that
// does not answer in time and an adapter that draws on the CPU are Open's errors. A device that the page asked for
// ahead, as the loader does (globalThis.glutterGPU), is taken without asking the browser again, and
// DiscardPageDevice destroys one that no renderer will take.
func TestBrowserStartDoesNotWait(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Pending      string    `json:"pending"`
			Ready        bool      `json:"ready"`
			Opened       tagResult `json:"opened"`
			Timeout      tagResult `json:"timeout"`
			Software     tagResult `json:"software"`
			AdapterCalls int       `json:"adapterCalls"`
			EarlyTaken   bool      `json:"earlyTaken"`
			Discarded    string    `json:"discarded"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"start"}}, 2*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v", res)
		if res.Pending != "pending" {
			t.Errorf("Open before the device came gave %q, want pending", res.Pending)
		}
		if !res.Ready || res.Opened.Tag != "" {
			t.Errorf("OnDeviceReady named the window: %v; the Open after it gave %+v, want the device", res.Ready, res.Opened)
		}
		for _, tc := range []struct {
			name, tag string
			got       tagResult
		}{
			{"no answer in time", "WebGPUDeviceFailed", res.Timeout},
			{"an adapter that draws on the CPU", "WebGPUSoftwareAdapter", res.Software},
		} {
			if tc.got.Tag != tc.tag || !strings.Contains(tc.got.Route, "Provider.Open."+tc.tag) {
				t.Errorf("%s: got %s via %s, want %s via Provider.Open", tc.name, tc.got.Tag, tc.got.Route, tc.tag)
			}
		}
		if res.AdapterCalls != 1 || !res.EarlyTaken {
			t.Errorf("with a device asked for by the page, the browser was asked for %d adapters and the device was taken: %v; want 1 and true",
				res.AdapterCalls, res.EarlyTaken)
		}
		if res.Discarded != "destroyed" {
			t.Errorf("the page's device after DiscardPageDevice was lost with %q, want destroyed", res.Discarded)
		}
	})
}

// TestBrowserDeviceLost: GPUDevice.destroy() takes the device away under a running renderer, as a
// driver reset would. The frame after it finds the device lost (GPUDeviceLost inside the renderer,
// the path Vulkan's loss takes), makes every resource again, and, because the browser's new device
// is not there yet and the UI goroutine does not wait for a promise, draws nothing and fails with
// nothing; the owner is told when the device has come, and the frame after that is the first frame
// again, pixel for pixel. A second loss less than ten seconds after the first ends with
// GPUDeviceLost.
func TestBrowserDeviceLost(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			First          bool      `json:"first"`
			DuringLoss     string    `json:"duringLoss"`
			Ready          int       `json:"ready"`
			DrewDuringLoss bool      `json:"drewDuringLoss"`
			AfterError     string    `json:"afterError"`
			AfterVsFirst   diffStats `json:"afterVsFirst"`
			SecondLoss     string    `json:"secondLoss"`
			Validation     []string  `json:"validation"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"loss"}}, 2*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v", res)
		if !res.First {
			t.Fatalf("the first frame failed: %s", res.AfterError)
		}
		if res.DuringLoss != "pending" {
			t.Errorf("the frame after the loss gave %q, want pending: nothing drawn, no error", res.DuringLoss)
		}
		if res.DrewDuringLoss {
			t.Error("the frame after the loss drew something: it should have found the device lost")
		}
		if res.Ready != 1 {
			t.Errorf("the owner was told %d times that the new device came, want 1", res.Ready)
		}
		if res.AfterError != "" {
			t.Fatalf("after the new device came: %s", res.AfterError)
		}
		if res.AfterVsFirst.Max != 0 {
			t.Errorf("the frame on the new device differs from the first by up to %d levels", res.AfterVsFirst.Max)
		}
		if res.SecondLoss != "GPUDeviceLost" {
			t.Errorf("the second loss within ten seconds gave %q, want GPUDeviceLost", res.SecondLoss)
		}
	})
}

// TestBrowserGPUPackage runs package gpu over the WebGPU device (step 30.4): a triangle drawn into a texture and
// read back (the read finishes in a task of the browser), then GPUDevice.destroy() under the app: the OnLost
// function runs once, the calls on the lost device return GPUDeviceLost, the device that comes later draws the
// triangle again, and a buffer that was not released is logged when the app ends.
func TestBrowserGPUPackage(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error      string   `json:"error"`
			Triangle   [4]int   `json:"triangle"`
			OnLost     int      `json:"onLost"`
			AfterLoss  []string `json:"afterLoss"`
			NewDevice  [4]int   `json:"newDevice"`
			Leaked     bool     `json:"leaked"`
			Validation []string `json:"validation"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"gpuapi"}}, 2*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v", res)
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		want := [4]int{64, 128, 191, 255}
		for name, got := range map[string][4]int{"the triangle": res.Triangle, "the triangle on the new device": res.NewDevice} {
			for i := range want {
				if d := got[i] - want[i]; d < -1 || d > 1 {
					t.Errorf("%s left the pixel %v, want %v", name, got, want)
					break
				}
			}
		}
		if res.OnLost != 1 {
			t.Errorf("OnLost ran %d times, want once", res.OnLost)
		}
		if len(res.AfterLoss) != 2 || res.AfterLoss[0] != "GPUDeviceLost" || res.AfterLoss[1] != "GPUDeviceLost" {
			t.Errorf("the calls on the lost device returned %v, want GPUDeviceLost twice", res.AfterLoss)
		}
		if !res.Leaked {
			t.Error("the buffer that was not released was not logged when the app ended")
		}
		if len(res.Validation) != 0 {
			t.Errorf("the browser reported validation errors: %v", res.Validation)
		}
	})
}

type chooseResult struct {
	Error     string `json:"error"`
	Canvases  int    `json:"canvases"`
	WebGPU    bool   `json:"webgpu"`
	WebGL2    bool   `json:"webgl2"`
	Context2D bool   `json:"context2d"`
}

// TestBrowserRendererChoice: the engine's web renderer list is webgpu, webgl, then soft (SPEC
// §9.6). The canvas of the app tells which one was chosen, because a canvas has the one kind of
// context it was first asked for. Auto and webgpu choose WebGPU; webgl and soft are asked for by
// name; when the browser has no WebGPU (the test hides navigator.gpu) auto falls back to WebGL 2
// on a new canvas, leaving one canvas in the page, and to soft when WebGL 2 is gone too, while
// webgpu by name ends RunApp with WebGPUUnavailable.
func TestBrowserRendererChoice(t *testing.T) {
	tests := []struct {
		name  string
		query url.Values
		want  chooseResult
	}{
		{"auto", url.Values{}, chooseResult{Canvases: 1, WebGPU: true}},
		{"webgpu by name", url.Values{"GLUTTER_RENDERER": {"webgpu"}}, chooseResult{Canvases: 1, WebGPU: true}},
		{"webgl by name", url.Values{"GLUTTER_RENDERER": {"webgl"}}, chooseResult{Canvases: 1, WebGL2: true}},
		{"soft by name", url.Values{"GLUTTER_RENDERER": {"soft"}}, chooseResult{Canvases: 1, Context2D: true}},
		{"auto without WebGPU", url.Values{"poison": {"1"}}, chooseResult{Canvases: 1, WebGL2: true}},
		{"auto without WebGPU or WebGL 2", url.Values{"poison": {"1"}, "poisongl": {"1"}}, chooseResult{Canvases: 1, Context2D: true}},
		{"webgpu by name without WebGPU", url.Values{"GLUTTER_RENDERER": {"webgpu"}, "poison": {"1"}}, chooseResult{Error: "WebGPUUnavailable"}},
		{"gles on the web", url.Values{"GLUTTER_RENDERER": {"gles"}}, chooseResult{Error: "RendererUnavailable"}},
	}
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				q := url.Values{"mode": {"choose"}}
				for k, v := range tc.query {
					q[k] = v
				}
				var got chooseResult
				if err := json.Unmarshal(await(t, b, q, time.Minute), &got); err != nil {
					t.Fatal(err)
				}
				if got != tc.want {
					t.Errorf("got %+v, want %+v", got, tc.want)
				}
			})
		}
	})
}

type switchResult struct {
	StartedOnWebGPU bool   `json:"startedOnWebGPU"`
	Canvases        int    `json:"canvases"`
	WebGPU          bool   `json:"webgpu"`
	WebGL2          bool   `json:"webgl2"`
	Context2D       bool   `json:"context2d"`
	Devices         int    `json:"devices"`
	Log             string `json:"log"`
}

// TestBrowserLastResortSwitchesToWebGL: WebGPU's last resort (SPEC §9.5, §9.6) in the real engine. The
// app starts on WebGPU; then its device is taken away twice within ten seconds (GPUDevice.destroy(), as in
// TestBrowserDeviceLost), or once with the browser giving no new device. The chooser closes the WebGPU
// renderer, puts a new canvas in place and draws the frame with WebGL 2: the page ends with one canvas
// whose context is WebGL 2, and the log says so.
func TestBrowserLastResortSwitchesToWebGL(t *testing.T) {
	tests := []struct {
		name  string
		query url.Values
	}{
		{"a second loss within ten seconds", url.Values{"mode": {"switch"}}},
		{"a new device that the browser will not give", url.Values{"mode": {"switch"}, "refuse": {"1"}}},
	}
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var res switchResult
				if err := json.Unmarshal(await(t, b, tc.query, 2*time.Minute), &res); err != nil {
					t.Fatal(err)
				}
				t.Logf("%+v", res)
				if !res.StartedOnWebGPU {
					t.Fatal("the app did not start on WebGPU")
				}
				if res.Canvases != 1 || !res.WebGL2 || res.WebGPU || res.Context2D {
					t.Errorf("the page ends with %d canvases, webgpu %v, webgl2 %v, 2d %v; want one canvas with WebGL 2",
						res.Canvases, res.WebGPU, res.WebGL2, res.Context2D)
				}
				for _, want := range []string{"renderer given up, switching to the next", "renderer=webgpu"} {
					if !strings.Contains(res.Log, want) {
						t.Errorf("the log does not say %q:\n%s", want, res.Log)
					}
				}
				if strings.Count(res.Log, "renderer chosen") != 2 {
					t.Errorf("the log should have two choices (WebGPU, then WebGL 2):\n%s", res.Log)
				}
			})
		}
	})
}

// TestBrowserLastResortNeverSwitchesAName: WebGPU asked for by name (GLUTTER_RENDERER=webgpu) is never
// replaced (SPEC §9.6): the second loss within ten seconds ends RunApp with GPUDeviceLost, as Vulkan's
// does, and the loader shows that in the page.
func TestBrowserLastResortNeverSwitchesAName(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, err := webtest.Await(ctx, webtest.ShotOptions{
			Dir: gpuwebSite(t), Browser: b, Width: 480, Height: 640, Timeout: 2 * time.Minute,
			Query: url.Values{"mode": {"switch"}, "GLUTTER_RENDERER": {"webgpu"}},
		}, "gpuweb")
		appErr, ok := errors.FromError(err)
		if !ok || appErr.Tag != "WebAppFailed" {
			t.Fatalf("got %v, want WebAppFailed: the app should end with the loss", err)
		}
		for _, field := range []string{"log", "shown"} {
			if text, _ := appErr.Metadata[field].(string); !strings.Contains(text, "GPUDeviceLost") {
				t.Errorf("%s of the failure is %q, want it to name GPUDeviceLost", field, text)
			}
		}
	})
}

// TestBrowserLoaderShowsAStartFailure: GLUTTER_RENDERER=webgpu on a browser without WebGPU (the test hides
// navigator.gpu) ends RunApp with WebGPUUnavailable (SPEC §9.6), and the loader puts the error into the
// page for the user, not only into the console (SPEC §23.1). The loader reports the text of the element it
// made.
func TestBrowserLoaderShowsAStartFailure(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, err := webtest.Await(ctx, webtest.ShotOptions{
			Dir: gpuwebSite(t), Browser: b, Width: 480, Height: 640, Timeout: 2 * time.Minute,
			Query: url.Values{"mode": {"failstart"}, "GLUTTER_RENDERER": {"webgpu"}},
		}, "gpuweb")
		appErr, ok := errors.FromError(err)
		if !ok || appErr.Tag != "WebAppFailed" {
			t.Fatalf("got %v, want WebAppFailed", err)
		}
		shown, _ := appErr.Metadata["shown"].(string)
		for _, want := range []string{"The app stopped with an error", "exit code 1", "WebGPUUnavailable"} {
			if !strings.Contains(shown, want) {
				t.Errorf("the page shows %q, want it to say %q", shown, want)
			}
		}
	})
}

// TestBrowserViewport3DScenes draws the scenes of the 3D view (internal/scenetest, step 30.9) through package gpu on the
// browser's WebGPU and compares each picture with the golden that Vulkan on lavapipe made, within gputest.ScenesTolerance
// (SPEC §27.12), makes the picks of the same package and checks what they find; the browser reports no validation error.
func TestBrowserViewport3DScenes(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error      string   `json:"error"`
			Renderer   string   `json:"renderer"`
			Validation []string `json:"validation"`
			Scenes     []struct {
				Name  string `json:"name"`
				PNG   string `json:"png"`
				Error string `json:"error"`
			} `json:"scenes"`
			Picks []struct {
				Name    string `json:"name"`
				Problem string `json:"problem"`
				Error   string `json:"error"`
			} `json:"picks"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"viewport3d"}}, 5*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		t.Logf("%s draws the scenes on %q", b, res.Renderer)
		if len(res.Validation) != 0 {
			t.Errorf("the browser reported %d validation errors, the first: %s", len(res.Validation), res.Validation[0])
		}
		if len(res.Scenes) < 16 {
			t.Errorf("the program drew %d scenes, want every one", len(res.Scenes))
		}
		if want := len(scenetest.PickChecks()); len(res.Picks) != want {
			t.Errorf("the program made %d picks, want %d", len(res.Picks), want)
		}
		for _, p := range res.Picks {
			if p.Error != "" || p.Problem != "" {
				t.Errorf("pick of %s: %s %s", p.Name, p.Error, p.Problem)
			}
		}
		for _, s := range res.Scenes {
			if s.Error != "" {
				t.Errorf("%s: %s", s.Name, s.Error)
				continue
			}
			raw, err := base64.StdEncoding.DecodeString(s.PNG)
			if err != nil {
				t.Errorf("%s: %v", s.Name, err)
				continue
			}
			got, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Errorf("%s: %v", s.Name, err)
				continue
			}
			want, err := goldens.ReadPNG(filepath.Join("..", "..", "..", "viewport3d", "testdata", "goldens", s.Name+".png"))
			if err != nil {
				t.Errorf("%s: %v", s.Name, err)
				continue
			}
			gotRGBA := image.NewRGBA(got.Bounds())
			draw.Draw(gotRGBA, got.Bounds(), got, got.Bounds().Min, draw.Src)
			if gotRGBA.Bounds() != want.Bounds() {
				t.Errorf("%s: the picture is %v, the golden %v", s.Name, gotRGBA.Bounds(), want.Bounds())
				continue
			}
			gputest.ScenesTolerance.Check(t, s.Name, gputest.DiffRect(gotRGBA, want, want.Bounds()))
		}
	})
}

// TestBrowserBenchMillionTrianglesOnWebGPU is TestBrowserBenchMillionTrianglesOnWebGL of internal/gpu/gles on the browser's
// WebGPU: the million triangles of SPEC §27.10, 300 frames, and the numbers in the log (step 67.11).
func TestBrowserBenchMillionTrianglesOnWebGPU(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error      string                 `json:"error"`
			Renderer   string                 `json:"renderer"`
			Validation []string               `json:"validation"`
			Bench      *scenetest.BenchReport `json:"bench"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"viewport3d"}, "bench": {"1"}}, 5*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		if len(res.Validation) != 0 {
			t.Errorf("the browser reported %d validation errors, the first: %s", len(res.Validation), res.Validation[0])
		}
		if res.Bench == nil || res.Bench.Error != "" || res.Bench.Draws == 0 || res.Bench.FPS <= 0 {
			t.Fatalf("the benchmark did not run: %+v", res.Bench)
		}
		t.Logf("%s, %s: %.1f frames a second, %.2f ms of the main thread a frame, %d draws a frame (%d frames)",
			b, res.Renderer, res.Bench.FPS, res.Bench.CPUMs, res.Bench.Draws, res.Bench.Frames)
	})
}

// TestBrowserAViewKeepsDrawingWhenItsOverlaysComeAndGo is the issue "viewport3d.View stops drawing when Children goes
// from none to one (or back)" (internal/issues view-children, step 68.1) on WebGPU: the page app changes the overlays
// and the navigation of a 3D view and picks a plate of the scene after each change.
func TestBrowserAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Lines    []string `json:"lines"`
			Renderer string   `json:"renderer"`
			Error    string   `json:"error"`
		}
		q := url.Values{"mode": {"issue"}, "issue": {issues.ViewChildrenName}, "GLUTTER_RENDERER": {"webgpu"}}
		if err := json.Unmarshal(await(t, b, q, 3*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		rep, err := issues.ParseViewChildren(res.Lines)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range rep.Lines() {
			t.Log(line)
		}
		for _, problem := range rep.Problems() {
			t.Error(problem)
		}
	})
}

// callsResult is the result of the mode calls (gpuwebtest/calls_js.go).
type callsResult struct {
	WebGPU     bool    `json:"webgpu"`
	Frames     int     `json:"frames"`
	Crossings  float64 `json:"crossings"`
	GPUCalls   float64 `json:"gpuCalls"`
	Creates    float64 `json:"creates"`
	WriteBytes float64 `json:"writeBytes"`
}

// TestBrowserASteadyFrameOfTextsCallsJavaScriptLittle: a steady frame of the scene of 2,000 texts of docs/BENCHMARKS.md, whose
// only change is a bar above the texts, drawn by the engine with WebGPU (step 83.4). It draws again only what changed:
// its uploads are a few hundred bytes, not the instances of every glyph; it makes no object of the device; and it calls
// into JavaScript and the WebGPU API a few dozen times.
func TestBrowserASteadyFrameOfTextsCallsJavaScriptLittle(t *testing.T) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		q := url.Values{"mode": {"calls"}, "GLUTTER_RENDERER": {"webgpu"}}
		res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: gpuwebSite(t), Browser: b, Query: q, Width: 1280, Height: 800, Timeout: time.Minute}, "gpuweb")
		if err != nil {
			t.Fatalf("Await in %s: %v", b, err)
		}
		var got callsResult
		if err := json.Unmarshal(res.Data, &got); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %+v", b, got)
		if !got.WebGPU || got.Frames < 10 {
			t.Fatalf("the page drew %d frames, on WebGPU: %v", got.Frames, got.WebGPU)
		}
		// Measured in step 83.4 in Chromium and Firefox: 19 crossings, 29 calls of the API, about 12 KB written (386 KB
		// when every frame is drawn whole, GLUTTER_DAMAGE=0), one object made in some 240 frames.
		limits := []struct {
			what       string
			got, limit float64
		}{
			{"calls into JavaScript", got.Crossings, maxSteadyCrossings},
			{"calls of the WebGPU API", got.GPUCalls, maxSteadyGPUCalls},
			{"bytes written", got.WriteBytes, maxSteadyWriteBytes},
			{"objects made", got.Creates, maxSteadyCreates},
		}
		for _, l := range limits {
			if l.got > l.limit {
				t.Errorf("%s in a steady frame: %.2f, more than %.2f", l.what, l.got, l.limit)
			}
		}
	})
}

// The limits of a steady frame of TestBrowserASteadyFrameOfTextsCallsJavaScriptLittle: what step 83.4 measured, and
// some room.
const (
	maxSteadyCrossings  = 24
	maxSteadyGPUCalls   = 36
	maxSteadyWriteBytes = 32 << 10
	maxSteadyCreates    = 0.05
)

// TestBrowserWebGPUPartialFramesAreWholeFrames: on WebGPU a renderer that draws only the part of the frame that changed, into
// the frame texture it keeps, reads back the pixels of one that draws each frame whole, over the 120 frames of
// gputest.PartialFrames, with and without the raster cache (step 83.4: the engine draws by parts with WebGPU too).
func TestBrowserWebGPUPartialFramesAreWholeFrames(t *testing.T) {
	browserPartialFrames(t, "partial")
}

// TestBrowserWebGPUScrolledFramesAreWholeFrames: the same with the frames of a list that scrolls, in which the renderer that
// draws by parts moves the kept commands of the rows and the pixels of the last frame.
func TestBrowserWebGPUScrolledFramesAreWholeFrames(t *testing.T) {
	browserPartialFrames(t, "scroll")
}

// browserPartialFrames runs the mode partial or scroll of gpuwebtest in each browser with WebGPU and checks what it saw.
func browserPartialFrames(t *testing.T, mode string) {
	eachBrowserWithWebGPU(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Runs []struct {
				CacheAfter int `json:"cacheAfter"`
				Frames     int `json:"frames"`
				Partial    int `json:"partial"`
				Scrolled   int `json:"scrolled"`
				Moved      int `json:"moved"`
				Differ     []struct {
					Frame  int       `json:"frame"`
					Diff   diffStats `json:"diff"`
					Sample [][10]int `json:"sample"`
				} `json:"differ"`
				Error string `json:"error"`
			} `json:"runs"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {mode}}, 8*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Runs) != 2 {
			t.Fatalf("%d runs, want 2", len(res.Runs))
		}
		for _, run := range res.Runs {
			if run.Error != "" {
				t.Errorf("cache after %d: %s", run.CacheAfter, run.Error)
				continue
			}
			t.Logf("cache after %d: %d of %d frames drew a part, %d scrolled, %d pictures moved", run.CacheAfter, run.Partial, run.Frames, run.Scrolled, run.Moved)
			for _, d := range run.Differ {
				t.Errorf("cache after %d, frame %d differs from the whole frame: %+v; x, y, by parts, whole: %v", run.CacheAfter, d.Frame, d.Diff, d.Sample)
			}
			switch mode {
			case "scroll":
				if run.Scrolled < run.Frames/2 || run.Moved < 100 {
					t.Errorf("cache after %d: %d of %d frames scrolled, %d pictures moved", run.CacheAfter, run.Scrolled, run.Frames, run.Moved)
				}
			default:
				if run.Partial < run.Frames/2 {
					t.Errorf("cache after %d: only %d of %d frames drew a part", run.CacheAfter, run.Partial, run.Frames)
				}
			}
		}
	})
}
