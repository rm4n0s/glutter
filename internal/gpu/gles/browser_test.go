//go:build glutter_browser

package gles_test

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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/goldens"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/devicetest"
	"github.com/rm4n0s/glutter/internal/gpu/gles/resourcetest"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// These tests run the gles renderer on WebGL 2 in real browsers (SPEC §17 "Browser tests"). The
// program is internal/gpu/gles/glwebtest: its mode says what it does, and it posts what it saw.
// Headless Chromium gets its WebGL 2 from SwiftShader (the flag is in internal/webtest/browser.go
// with its reason); Firefox from whatever its headless mode finds. Nothing is skipped when a
// browser has no WebGL 2: the test fails, saying so.

var (
	glwebOnce sync.Once
	glwebDir  string
	glwebErr  error
)

func glwebSite(t *testing.T) string {
	t.Helper()
	glwebOnce.Do(func() {
		if glwebDir, glwebErr = os.MkdirTemp("", "glutter-web-gltest-"); glwebErr != nil {
			return
		}
		_, glwebErr = webtool.Build(context.Background(), webtool.BuildOptions{
			Debug:   true,
			Package: "./internal/gpu/gles/glwebtest", Dir: webtest.ModuleRoot(t), OutDir: glwebDir,
		})
	})
	if glwebErr != nil {
		t.Fatalf("building the WebGL test program for the web: %v", glwebErr)
	}
	return glwebDir
}

func TestMain(m *testing.M) {
	code := m.Run()
	if glwebDir != "" {
		_ = os.RemoveAll(glwebDir) // a temporary directory: a leftover is harmless
	}
	os.Exit(code)
}

// await runs the program in the browser with the query and returns the result it posts.
func await(t *testing.T, b webtest.Browser, query url.Values, timeout time.Duration) json.RawMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout+30*time.Second)
	defer cancel()
	res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: glwebSite(t), Browser: b, Query: query, Width: 480, Height: 640, Timeout: timeout}, "glweb")
	if err != nil {
		t.Fatalf("Await in %s: %v", b, err)
	}
	return res.Data
}

type diffStats struct{ Pixels, Over8, Over32, Over96, Max int }

type sceneResult struct {
	Name            string    `json:"name"`
	Width           int       `json:"width"`
	Height          int       `json:"height"`
	Frame           diffStats `json:"frame"`
	Snapshot        diffStats `json:"snapshot"`
	SnapshotVsFrame diffStats `json:"snapshotVsFrame"`
	Repeat          diffStats `json:"repeat"`
	Skipped         int       `json:"skipped"`
	Unsupported     []string  `json:"unsupported"`
	Error           string    `json:"error"`
}

type parityResult struct {
	Scenes   []sceneResult `json:"scenes"`
	Renderer string        `json:"renderer"`
}

func (d diffStats) gputest() gputest.Diff {
	return gputest.Diff{Pixels: d.Pixels, Over8: d.Over8, Over32: d.Over32, Over96: d.Over96, Max: d.Max}
}

// TestBrowserDrawsAFrameThatFillsTheAtlas draws, with the browser's WebGL 2, the frame that stopped
// Fishball (step 46.1): shadows whose masks need more tiles at once than the eight pages the
// coverage atlas keeps. It is the reproduction that every platform runs (internal/issues): the
// frame is drawn with nothing left out; a small frame after it frees the pages over the eight; and
// the first frame again, on pages made again, has the pixels it had.
func TestBrowserDrawsAFrameThatFillsTheAtlas(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Lines    []string `json:"lines"`
			Renderer string   `json:"renderer"`
			Error    string   `json:"error"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"issue"}, "issue": {issues.AtlasFullName}}, 5*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s draws with %q", b, res.Renderer)
		if res.Error != "" {
			t.Fatal(res.Error)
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

// TestBrowserEveryProofSceneMatchesSoftware is the parity test of step 3.6 on WebGL 2: every
// proof scene (the goldens of the proof tool) is drawn by the gles renderer into a canvas and
// read back, and is within the tolerance that the display tests give the GPU (gputest.ProofTolerances)
// of what the software renderer draws. The renderer skips nothing; its snapshot, an offscreen
// framebuffer, is within the same tolerance, and a frame drawn twice is the same twice.
func TestBrowserEveryProofSceneMatchesSoftware(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res parityResult
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"parity"}}, 8*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s draws with %q", b, res.Renderer)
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
				tol.Check(t, name+" snapshot", s.Snapshot.gputest())
				if s.Repeat.Max != 0 {
					t.Errorf("the frame drawn a second time differs from the first by up to %d levels", s.Repeat.Max)
				}
				t.Logf("snapshot against frame: %+v", s.SnapshotVsFrame)
				if s.SnapshotVsFrame.Max != 0 {
					t.Errorf("the snapshot differs from the frame by up to %d levels", s.SnapshotVsFrame.Max)
				}
			})
		}
		if len(got) != len(proof.Names()) {
			t.Errorf("the program drew %d scenes, there are %d", len(got), len(proof.Names()))
		}
	})
}

type tagResult struct {
	Tag   string `json:"tag"`
	Route string `json:"route"`
}

// TestBrowserGPUShadersCompileAsGLSL: the browser's WebGL 2 compiles the GLSL ES 3.00 that the generator wrote
// for every vertex and fragment entry point of the shaders of viewport3d and examples/gpu-triangle, and links
// every pair of them that a pipeline may join (step 67.1, SPEC §27.13).
func TestBrowserGPUShadersCompileAsGLSL(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Renderer string `json:"renderer"`
			Compiled []struct {
				Shader, Entry, Log string
				OK                 bool
			} `json:"compiled"`
			Linked []struct {
				Shader, Vertex, Fragment, Log string
				OK                            bool
			} `json:"linked"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"glsl"}}, 2*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		t.Logf("%s: %s, %d texts, %d programs", b, res.Renderer, len(res.Compiled), len(res.Linked))
		if len(res.Compiled) < 39 || len(res.Linked) < 36 { // the counts of step 67.1; later steps add shaders
			t.Errorf("only %d texts and %d programs were tried", len(res.Compiled), len(res.Linked))
		}
		for _, c := range res.Compiled {
			if !c.OK {
				t.Errorf("%s %s does not compile: %s", c.Shader, c.Entry, c.Log)
			}
		}
		for _, l := range res.Linked {
			if !l.OK {
				t.Errorf("%s %s with %s does not link: %s", l.Shader, l.Vertex, l.Fragment, l.Log)
			}
		}
	})
}

// TestBrowserGPUDeviceResources: the GPU device of step 67.3 over the WebGL 2 context of the renderer
// makes and fills a texture of every format and kind, a buffer of every usage and a sampler with no GL
// error, and says that it is a compatibility device with textures of at least 2,048 texels.
func TestBrowserGPUDeviceResources(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Renderer string `json:"renderer"`
			Error    string `json:"error"`
			Features struct {
				Compatibility, Compute, StorageBuffers, IndirectDraw, TimestampQuery bool
				Float32Filterable, IndependentBlend                                  bool
			} `json:"features"`
			Limits struct {
				MaxTextureSize, MaxUniformBindingSize, UniformOffsetAlignment, MaxStorageBuffersPerStage int
			} `json:"limits"`
			Made         int      `json:"made"`
			Multisampled []string `json:"multisampled"`
			Failed       []string `json:"failed"`
			GLErrors     []string `json:"glErrors"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"resources"}}, time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		t.Logf("%s: %s; %d resources; 4 samples: %v; features %+v; limits %+v", b, res.Renderer, res.Made, res.Multisampled, res.Features, res.Limits)
		for _, f := range res.Failed {
			t.Errorf("not made: %s", f)
		}
		for _, e := range res.GLErrors {
			t.Errorf("%s", e)
		}
		f := res.Features
		if !f.Compatibility || f.Compute || f.StorageBuffers || f.IndirectDraw || f.TimestampQuery {
			t.Errorf("features = %+v, want a compatibility device without compute, storage, indirect draws or timestamps", f)
		}
		if res.Limits.MaxTextureSize < 2048 || res.Limits.MaxStorageBuffersPerStage != 0 {
			t.Errorf("limits = %+v, want textures of at least 2,048 texels and no storage", res.Limits)
		}
		if want := resourcetest.Expected + len(res.Multisampled); res.Made != want {
			t.Errorf("%d resources made, want %d", res.Made, want)
		}
		if !slices.Contains(res.Multisampled, "RGBA8Unorm") {
			t.Errorf("RGBA8Unorm has no 4 samples: %v", res.Multisampled)
		}
	})
}

// TestBrowserGPUDeviceScenes runs the scenes that every backend runs (SPEC §27.12) on the GPU device over
// WebGL 2 in each browser: every scene passes or is skipped by a feature that WebGL 2 has not (named in
// the output), with no GL error after any submission.
func TestBrowserGPUDeviceScenes(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Renderer string              `json:"renderer"`
			Error    string              `json:"error"`
			Results  []devicetest.Result `json:"results"`
			GLErrors []string            `json:"glErrors"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"scenes"}}, 5*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		t.Logf("%s runs the scenes on %q", b, res.Renderer)
		for _, e := range res.GLErrors {
			t.Errorf("%s", e)
		}
		if len(res.Results) < 20 {
			t.Errorf("the program ran %d parts of scenes, want every one", len(res.Results))
		}
		var skipped []string
		for _, r := range res.Results {
			t.Run(r.Name, func(t *testing.T) {
				if r.Skipped != "" {
					skipped = append(skipped, r.Name+" ("+r.Skipped+")")
					t.Skip(r.Skipped)
				}
				for _, f := range r.Failures {
					t.Error(f)
				}
			})
		}
		t.Logf("skipped: %s", strings.Join(skipped, "; "))
	})
}

// TestBrowserUnavailable: a canvas that has a 2D context gives no WebGL 2 context (a canvas keeps
// the first kind it was asked for), and every failure of making the context has its tag; a new
// canvas gives one.
func TestBrowserUnavailable(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Taken     tagResult `json:"taken"`
			NoCanvas  tagResult `json:"noCanvas"`
			WrongKind tagResult `json:"wrongKind"`
			Fresh     bool      `json:"fresh"`
			Second    tagResult `json:"second"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"unavailable"}}, time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, tag, route string
			got              tagResult
		}{
			{"canvas with a 2D context", "WebGL2Unavailable", "Attach->", res.Taken},
			{"view without a canvas", "WebGLCanvasNotFound", "Attach->", res.NoCanvas},
			{"handle of another kind", "WebGLSurfaceKindUnsupported", "Attach->", res.WrongKind},
			{"second view on one context", "EGLSurfaceFailed", "Attach->", res.Second},
		} {
			if tc.got.Tag != tc.tag || !strings.Contains(tc.got.Route, tc.route) || !strings.Contains(tc.got.Route, tc.tag) {
				t.Errorf("%s: got %s via %s, want %s via a route with %s", tc.name, tc.got.Tag, tc.got.Route, tc.tag, tc.route)
			}
		}
		if !res.Fresh {
			t.Error("a new canvas gave no WebGL 2 context")
		}
	})
}

// TestBrowserContextLoss: WEBGL_lose_context takes the context away. While it is lost, Render
// draws nothing and fails nothing, and a read-back and a snapshot are WebGLContextLost. When the
// browser restores it, the callback is told once, and the frame after that is the first frame
// again, pixel for pixel: every resource was made again, and the frame is drawn whole.
func TestBrowserContextLoss(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			First            bool      `json:"first"`
			LostCapture      string    `json:"lostCapture"`
			LostRenderOK     bool      `json:"lostRenderOK"`
			LostSnapshot     string    `json:"lostSnapshot"`
			Restored         int       `json:"restored"`
			AfterError       string    `json:"afterError"`
			AfterVsFirst     diffStats `json:"afterVsFirst"`
			SnapshotVsFirst  diffStats `json:"snapshotVsFirst"`
			AfterRenderError string    `json:"afterRenderError"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"loss"}}, time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v", res)
		if !res.First {
			t.Fatalf("the first frame failed: %s", res.AfterError)
		}
		if res.LostCapture != "WebGLContextLost" {
			t.Errorf("the read-back while lost: %q, want WebGLContextLost", res.LostCapture)
		}
		if !res.LostRenderOK {
			t.Error("Render failed while the context was lost")
		}
		if res.LostSnapshot != "WebGLContextLost" {
			t.Errorf("the snapshot while lost: %q, want WebGLContextLost", res.LostSnapshot)
		}
		if res.Restored != 1 {
			t.Errorf("the restoration reached the renderer's callback %d times, want 1", res.Restored)
		}
		if res.AfterError != "" || res.AfterRenderError != "" {
			t.Fatalf("after the restoration: %q, %q", res.AfterError, res.AfterRenderError)
		}
		if res.AfterVsFirst.Max != 0 || res.SnapshotVsFirst.Max != 0 {
			t.Errorf("the frames after the restoration differ from the first: frame %+v, snapshot %+v", res.AfterVsFirst, res.SnapshotVsFirst)
		}
	})
}

type chooseResult struct {
	Error          string `json:"error"`
	Canvases       int    `json:"canvases"`
	WebGL2         bool   `json:"webgl2"`
	Context2D      bool   `json:"context2d"`
	FramesBefore   int    `json:"framesBefore"`
	FramesWhileOff int    `json:"framesWhileOff"`
	FramesAfter    int    `json:"framesAfter"`
}

// TestBrowserRendererChoice: the engine's web renderer list is webgpu, webgl, then soft (SPEC §9.6);
// this program hides navigator.gpu, so it is webgl then soft (WebGPU's choices are tested in
// internal/gpu/webgpu), and webgpu by name is WebGPUUnavailable. The
// canvas of the app tells which one was chosen, because a canvas has the one kind of context it was
// first asked for: auto and webgl choose WebGL 2, soft the 2D canvas, and when the browser has no
// WebGL 2 (the test makes getContext answer null for it) auto falls back to soft on a new canvas,
// leaving one canvas in the page, while webgl by name fails with WebGL2Unavailable.
func TestBrowserRendererChoice(t *testing.T) {
	tests := []struct {
		name  string
		query url.Values
		want  chooseResult
	}{
		{"auto", url.Values{}, chooseResult{Canvases: 1, WebGL2: true}},
		{"webgl by name", url.Values{"GLUTTER_RENDERER": {"webgl"}}, chooseResult{Canvases: 1, WebGL2: true}},
		{"soft by name", url.Values{"GLUTTER_RENDERER": {"soft"}}, chooseResult{Canvases: 1, Context2D: true}},
		{"auto without WebGL 2", url.Values{"poison": {"1"}}, chooseResult{Canvases: 1, Context2D: true}},
		{"webgl by name without WebGL 2", url.Values{"GLUTTER_RENDERER": {"webgl"}, "poison": {"1"}}, chooseResult{Error: "WebGL2Unavailable"}},
		{"gles on the web", url.Values{"GLUTTER_RENDERER": {"gles"}}, chooseResult{Error: "RendererUnavailable"}},
		{"webgpu by name without WebGPU", url.Values{"GLUTTER_RENDERER": {"webgpu"}}, chooseResult{Error: "WebGPUUnavailable"}},
	}
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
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
				if got.Error != tc.want.Error || got.Canvases != tc.want.Canvases || got.WebGL2 != tc.want.WebGL2 || got.Context2D != tc.want.Context2D {
					t.Errorf("got %+v, want %+v", got, tc.want)
				}
			})
		}
	})
}

// TestBrowserRestoreAsksForAFrame: an idle app asks for no frames; when its WebGL context is lost
// it still asks for none, and when the browser restores the context the renderer makes its
// resources again and asks the engine for a frame, which draws the last scene whole.
func TestBrowserRestoreAsksForAFrame(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var got chooseResult
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"restore"}}, time.Minute), &got); err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v", got)
		if !got.WebGL2 {
			t.Fatalf("the app has no WebGL 2 context: %+v", got)
		}
		if got.FramesWhileOff != got.FramesBefore {
			t.Errorf("frames were asked for while the context was lost: %d before, %d after the loss", got.FramesBefore, got.FramesWhileOff)
		}
		if got.FramesAfter <= got.FramesWhileOff {
			t.Errorf("no frame was asked for after the restoration: %d while lost, %d after", got.FramesWhileOff, got.FramesAfter)
		}
	})
}

// TestBrowserGPUDeviceLost loses the WebGL context under the GPU device while a read waits, in each
// browser: the read gets GPUDeviceLost from Poll, Begin fails with it, and after the restoration a new
// device over the context draws a scene of devicetest (SPEC §27.13, "Loss"; step 67.5).
func TestBrowserGPUDeviceLost(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error      string                      `json:"error"`
			ReadDone   bool                        `json:"readDone"`
			ReadError  struct{ Tag, Route string } `json:"readError"`
			BeginError struct{ Tag string }        `json:"beginError"`
			Restored   int                         `json:"restored"`
			Scene      devicetest.Result           `json:"scene"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"gpuloss"}}, 2*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		if !res.ReadDone || res.ReadError.Tag != explicit.TagGPUDeviceLost || !strings.Contains(res.ReadError.Route, "GPUDevice.Poll.GPUDeviceLost") {
			t.Errorf("the waiting read: done %v, error %+v; want GPUDeviceLost from GPUDevice.Poll", res.ReadDone, res.ReadError)
		}
		if res.BeginError.Tag != explicit.TagGPUDeviceLost {
			t.Errorf("Begin on the lost device: %q, want GPUDeviceLost", res.BeginError.Tag)
		}
		if res.Restored != 1 {
			t.Errorf("the restoration reached the renderer %d times, want 1", res.Restored)
		}
		if res.Scene.Name == "" || res.Scene.Skipped != "" || len(res.Scene.Failures) > 0 {
			t.Errorf("the scene on the new device: %+v", res.Scene)
		}
	})
}

// TestBrowserGPUPackageOnWebGL runs package gpu over the GPU device that the gles renderer opens at its first frame, in
// each browser, as TestBrowserGPUPackage does over WebGPU: a triangle read back, the loss of the context under it,
// the calls on the lost device, the device that the renderer opens after the restoration, and a leak at the end
// (SPEC §27.13; step 67.6).
func TestBrowserGPUPackageOnWebGL(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error     string   `json:"error"`
			Events    []string `json:"events"`
			Triangle  [4]int   `json:"triangle"`
			OnLost    int      `json:"onLost"`
			AfterLoss []string `json:"afterLoss"`
			NewDevice [4]int   `json:"newDevice"`
			Leaked    bool     `json:"leaked"`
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
		if !slices.Equal(res.Events, []string{"opened", "lost", "opened", "closed"}) && !slices.Equal(res.Events, []string{"opened", "lost", "opened"}) {
			t.Errorf("the renderer's device events = %v, want opened, lost, opened", res.Events)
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
	})
}

// TestBrowserTextureLayerOnWebGL draws the texture layers of step 30.5 (a rotated, clipped, half transparent layer
// of an 8-bit, a BGRA and a half-float texture of the renderer's GPU device) with the gles renderer in each browser,
// and compares each frame with the software renderer's image of the same pixels, with the tolerance of the Vulkan
// test (SPEC §27.13, "The texture layer in gles"; step 67.6).
func TestBrowserTextureLayerOnWebGL(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error string `json:"error"`
			Cases []struct {
				Name    string    `json:"name"`
				Error   string    `json:"error"`
				Diff    diffStats `json:"diff"`
				Drawn   int       `json:"drawn"`
				Skipped int       `json:"skipped"`
				Middle  [4]int    `json:"middle"`
			} `json:"cases"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"texture"}}, 2*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		cases := gputest.TextureCases()
		if len(res.Cases) != len(cases) {
			t.Fatalf("%d cases, want %d", len(res.Cases), len(cases))
		}
		for i, c := range res.Cases {
			if c.Error != "" {
				t.Errorf("%s: %s", c.Name, c.Error)
				continue
			}
			if c.Skipped != 0 || c.Drawn == 0 {
				t.Errorf("%s: drawn %d, skipped %d", c.Name, c.Drawn, c.Skipped)
			}
			if c.Middle[0] == 0xFF && c.Middle[1] == 0xFF && c.Middle[2] == 0xFF {
				t.Errorf("%s: the middle of the texture layer shows the background", c.Name)
			}
			if c.Diff.Max > 2 {
				t.Errorf("%s: a pixel differs from the software image by %d levels, want at most 2", c.Name, c.Diff.Max)
			}
			cases[i].Tolerance.Check(t, c.Name, gputest.Diff{Pixels: c.Diff.Pixels, Over8: c.Diff.Over8, Over32: c.Diff.Over32, Over96: c.Diff.Over96, Max: c.Diff.Max})
		}
	})
}

// TestBrowserAViewDrawsAgainAfterTheContextIsRestored runs an app with a gpu.View through the engine on WebGL 2 in each
// browser, and loses and restores the context of its canvas: the view runs OnDispose and OnInit again, and draws on
// the device that the renderer opened over the restored context (step 67.6).
func TestBrowserAViewDrawsAgainAfterTheContextIsRestored(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error                         string `json:"error"`
			WebGL2                        bool   `json:"webgl2"`
			InitsBefore, InitsAfter       int
			DisposesBefore, DisposesAfter int
			PaintsBefore, PaintsWhileOff  int
			PaintsAfter, NewDevicePaints  int
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"viewrestore"}}, time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v", res)
		if res.Error != "" || !res.WebGL2 {
			t.Fatalf("the app did not run on WebGL 2: %+v", res)
		}
		if res.InitsBefore != 1 || res.DisposesBefore != 0 || res.PaintsBefore == 0 {
			t.Errorf("before the loss: OnInit %d, OnDispose %d, paints %d; want 1, 0 and some", res.InitsBefore, res.DisposesBefore, res.PaintsBefore)
		}
		if res.InitsAfter != 2 || res.DisposesAfter != 1 {
			t.Errorf("after the restoration: OnInit %d, OnDispose %d; want 2 and 1", res.InitsAfter, res.DisposesAfter)
		}
		if res.NewDevicePaints == 0 || res.PaintsAfter <= res.PaintsWhileOff {
			t.Errorf("the view did not draw on the new device: %d paints on it, %d while lost, %d after", res.NewDevicePaints, res.PaintsWhileOff, res.PaintsAfter)
		}
	})
}

// TestBrowserViewport3DScenesOnWebGL draws every scene of internal/scenetest that uses no PBR material (steps 67.8 and
// 67.9 add those) through package gpu on the GPU device of the WebGL 2 renderer, and compares each picture with its
// golden, which Vulkan on lavapipe made, within gputest.ScenesTolerance, as TestBrowserViewport3DScenes does on WebGPU;
// it makes the pick checks of internal/scenetest; and in depth-plates no pixel of the farther plate shows through the
// nearer one, 1 mm in front of it at 10 m (step 67.7, SPEC §27.13).
func TestBrowserViewport3DScenesOnWebGL(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error  string `json:"error"`
			Scenes []struct {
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
		var want []string
		for _, c := range scenetest.Cases() {
			want = append(want, c.Name)
		}
		var got []string
		for _, s := range res.Scenes {
			got = append(got, s.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the program drew %v, want %v", got, want)
		}
		if n := len(scenetest.PickChecks()); len(res.Picks) != n {
			t.Errorf("the program made %d picks, want %d", len(res.Picks), n)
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
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Errorf("%s: %v", s.Name, err)
				continue
			}
			golden, err := goldens.ReadPNG(filepath.Join("..", "..", "..", "viewport3d", "testdata", "goldens", s.Name+".png"))
			if err != nil {
				t.Errorf("%s: %v", s.Name, err)
				continue
			}
			pic := image.NewRGBA(img.Bounds())
			draw.Draw(pic, img.Bounds(), img, img.Bounds().Min, draw.Src)
			if pic.Bounds() != golden.Bounds() {
				t.Errorf("%s: the picture is %v, the golden %v", s.Name, pic.Bounds(), golden.Bounds())
				continue
			}
			if s.Name == "depth-plates" {
				if n := showThrough(pic, golden); n != 0 {
					t.Errorf("depth-plates: %d pixels of the farther plate show through the nearer one (z-fighting)", n)
				}
			}
			gputest.ScenesTolerance.Check(t, s.Name, gputest.DiffRect(pic, golden, golden.Bounds()))
		}
	})
}

// showThrough counts the pixels of the picture of depth-plates that are inside the nearer (red) plate of the golden,
// with a margin of two pixels from its edges, and are not red: the farther (blue) plate showing through.
func showThrough(pic, golden *image.RGBA) int {
	red := func(img *image.RGBA, x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R > 160 && c.B < 120
	}
	n := 0
	b := golden.Bounds()
	for y := b.Min.Y + 2; y < b.Max.Y-2; y++ {
		for x := b.Min.X + 2; x < b.Max.X-2; x++ {
			inside := true
			for dy := -2; dy <= 2 && inside; dy++ {
				for dx := -2; dx <= 2 && inside; dx++ {
					inside = red(golden, x+dx, y+dy)
				}
			}
			if inside && !red(pic, x, y) {
				n++
			}
		}
	}
	return n
}

// TestBrowserBenchMillionTrianglesOnWebGL draws the million triangles of SPEC §27.10 (a stepped surface of 1,002,528
// triangles with its edges, 1920x1080, 4x multisampling) 300 times through package gpu on the WebGL 2 device, two frames in
// flight at most, and logs the frames a second and the main thread's time of a frame (step 67.11; SPEC §27.10 has the numbers
// beside WebGPU's, with no target). The test fails only when the frames cannot be drawn.
func TestBrowserBenchMillionTrianglesOnWebGL(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Error string                 `json:"error"`
			Bench *scenetest.BenchReport `json:"bench"`
		}
		if err := json.Unmarshal(await(t, b, url.Values{"mode": {"viewport3d"}, "bench": {"1"}}, 5*time.Minute), &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != "" {
			t.Fatal(res.Error)
		}
		if res.Bench == nil || res.Bench.Error != "" || res.Bench.Draws == 0 || res.Bench.FPS <= 0 {
			t.Fatalf("the benchmark did not run: %+v", res.Bench)
		}
		t.Logf("%s, WebGL 2: %.1f frames a second, %.2f ms of the main thread a frame, %d draws a frame (%d frames)",
			b, res.Bench.FPS, res.Bench.CPUMs, res.Bench.Draws, res.Bench.Frames)
	})
}

// TestBrowserAViewKeepsDrawingWhenItsOverlaysComeAndGo is the issue "viewport3d.View stops drawing when Children goes
// from none to one (or back)" (internal/issues view-children, step 68.1) on WebGL 2: the page app changes the overlays
// and the navigation of a 3D view and picks a plate of the scene after each change.
func TestBrowserAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		var res struct {
			Lines    []string `json:"lines"`
			Renderer string   `json:"renderer"`
			Error    string   `json:"error"`
		}
		q := url.Values{"mode": {"issue"}, "issue": {issues.ViewChildrenName}, "GLUTTER_RENDERER": {"webgl"}}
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

// TestBrowserPartialFramesAreWholeFrames: on WebGL 2 a renderer that draws only the part of the canvas that changed, into the texture
// of the last frame, reads back the pixels of one that draws each frame whole into that texture, over the 120 frames of
// gputest.PartialFrames, with and without the raster cache; the frame after a lost and restored context is drawn whole (step 73.1).
// They are also the pixels of frames drawn whole straight into the canvas. A draw in a frame that draws a part has the quads of the
// same draw in a whole frame (only the scissor is the part's): with quads cut to the part, the browsers' drivers interpolated a few
// pixels a level away.
func TestBrowserPartialFramesAreWholeFrames(t *testing.T) {
	browserPartialFrames(t, "partial")
}

// TestBrowserScrolledFramesAreWholeFrames: the same with the 120 frames of gputest.ScrollFrames, a list that scrolls, in which the
// renderer that draws by parts moves the kept commands of the rows and the pixels of the last frame, against one that flattens every
// picture of every frame (step 73.2).
func TestBrowserScrolledFramesAreWholeFrames(t *testing.T) {
	browserPartialFrames(t, "scroll")
}

// browserPartialFrames runs the mode partial or scroll of glwebtest in each browser and checks what it saw.
func browserPartialFrames(t *testing.T, mode string) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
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
				Canvas       diffStats `json:"canvas"`
				Restored     int       `json:"restored"`
				AfterRestore int       `json:"afterRestore"`
				Error        string    `json:"error"`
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
			t.Logf("cache after %d: %d of %d frames drew a part, %d scrolled, %d pictures moved; against the frames drawn into the canvas %+v",
				run.CacheAfter, run.Partial, run.Frames, run.Scrolled, run.Moved, run.Canvas)
			if run.Canvas.Max != 0 {
				t.Errorf("cache after %d: the frames differ from those drawn whole into the canvas by up to %d levels", run.CacheAfter, run.Canvas.Max)
			}
			for _, d := range run.Differ {
				t.Errorf("cache after %d, frame %d differs from the whole frame: %+v; x, y, by parts, whole: %v", run.CacheAfter, d.Frame, d.Diff, d.Sample)
			}
			switch mode {
			case "scroll":
				// Most frames move by whole pixels; the one after the restored context draws whole.
				if run.Scrolled < 3*run.Frames/4 || run.Moved < 100 {
					t.Errorf("cache after %d: %d of %d frames scrolled, %d pictures moved", run.CacheAfter, run.Scrolled, run.Frames, run.Moved)
				}
			default:
				if run.Partial < run.Frames/2 {
					t.Errorf("cache after %d: only %d of %d frames drew a part", run.CacheAfter, run.Partial, run.Frames)
				}
			}
			if run.Restored != 1 || run.AfterRestore != gputest.PartialWidth*gputest.PartialHeight {
				t.Errorf("cache after %d: restored %d times, the frame after it drew %d pixels", run.CacheAfter, run.Restored, run.AfterRestore)
			}
		}
	})
}
