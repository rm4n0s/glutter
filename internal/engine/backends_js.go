//go:build js

package engine

import (
	"context"
	"github.com/rm4n0s/glutter/internal/gpu/shadercache"
	"image"
	"log/slog"
	"os"
	"runtime/debug"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/canvas2d"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/webgpu"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/web"
	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/ui"
)

// This file is what Run uses on the web (GOOS=js): the page's canvas for the platform, WebGPU
// through the explicit renderer, WebGL 2 through the gles renderer and then the software renderer
// into a 2D canvas for the renderer, and only the bundled fonts (SPEC §9.6, §23).

// connectDisplay makes the web platform: it finds the host element of the page. The error
// of the platform comes back unchanged (BackendUnavailable outside a page,
// HostElementNotFound, WebConfigInvalid).
//
// It also asks the browser for the WebGPU device when the renderer can be WebGPU (auto, or asked for
// by name), without waiting for it (webgpu.Start, step 83.3): the framework starts and builds the first
// frame while the browser answers, and the renderer's first frame waits for the device without
// drawing (the chooser keeps WebGPU on trial, GPUDevicePending), until webgpu.Options.OnDeviceReady
// asks for the frame again. The page's loader has usually asked for the adapter and the device already,
// while the program downloaded: the provider takes them, and another renderer destroys that device
// (webgpu.DiscardPageDevice). Why there is no device comes from the renderer's first frame, so that
// auto then falls to WebGL 2 and a renderer asked for by name ends Run with it. Under auto an adapter
// that draws on the CPU is one more reason (WebGPUSoftwareAdapter, webgpuAllowsSoftware).
func connectDisplay(cfg *Config, getenv func(string) string, log *slog.Logger) (connection, error) {
	tuneGC()
	want := cfg.Renderer
	if want == "" {
		want = getenv(RendererEnv)
	}
	if want == "" || want == rendererAuto || want == "webgpu" {
		prov := webgpu.Start(webgpu.Options{
			Logger:        log,
			Post:          func(fn func()) { cfg.postToUI(fn) },
			OnDeviceReady: func(h gpu.SurfaceHandle) { cfg.redrawWindow(h) },
			AllowSoftware: webgpuAllowsSoftware(want),
		})
		cfg.webgpuOpen, cfg.webgpuClose = prov.Open, prov.Close
	} else {
		webgpu.DiscardPageDevice()
	}
	p, err := web.New(web.Options{Logger: log})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// postToUI runs fn on the UI thread once Run has made the platform; before that there is no other
// thread to run it on.
func (c *Config) postToUI(fn func()) {
	if c.post != nil {
		c.post(fn)
		return
	}
	fn()
}

// redrawWindow asks for a frame of the window, when Run has set the hook.
func (c *Config) redrawWindow(h gpu.SurfaceHandle) {
	if c.redraw != nil {
		c.redraw(h)
	}
}

// screenshotPath is the file of the self-capture: the value of GLUTTER_SCREENSHOT.
func screenshotPath(value string, _ func(string) string) string { return value }

// processStart says it does not know when the process started.
func processStart() (time.Time, bool) { return time.Time{}, false }

// rendererCandidates is the web's list in the order auto tries them (SPEC §9.6): webgl, the gles
// renderer on WebGL 2, then soft, drawing into a 2D canvas. The chooser puts a new canvas in
// place before each try after the first, because a canvas keeps the first kind of context it was
// asked for.
func rendererCandidates() []rendererCandidate {
	return []rendererCandidate{
		{Name: "webgpu", New: newWebGPURenderer, SwitchOn: webgpuLastResort}, {Name: "webgl", New: newWebGLRenderer}, {Name: "soft", New: newCanvasRenderer},
	}
}

// newWebGLRenderer makes the gles renderer over WebGL 2. It has no damage to report: the browser
// presents the whole canvas.
func newWebGLRenderer(cfg *Config, log *slog.Logger) renderer {
	return newGLRenderer("webgl", gles.NewRenderer, false, cfg, log)
}

// canvasRenderer is the engine's renderer for the web's last resort: soft draws the frame
// and putImageData puts it into the window's canvas.
type canvasRenderer struct {
	log       *slog.Logger
	renderer  *canvas2d.Renderer
	surfaces  map[gpu.SurfaceHandle]gpu.Surface
	announced bool
}

func newCanvasRenderer(cfg *Config, log *slog.Logger) renderer {
	return &canvasRenderer{
		log:      log,
		renderer: canvas2d.New(canvas2d.Options{Background: ui.NewColor(developmentColor), Frames: cfg.frames()}),
		surfaces: map[gpu.SurfaceHandle]gpu.Surface{},
	}
}

// Describe names the renderer for the log.
func (r *canvasRenderer) Describe() string { return "soft: 2D canvas (putImageData)" }

func (r *canvasRenderer) Draw(h gpu.SurfaceHandle, width, height int, scene *ui.Scene, capture bool) (*image.RGBA, error) {
	surface, ok := r.surfaces[h]
	if !ok {
		var err error
		if surface, err = r.renderer.Attach(h); err != nil {
			return nil, err
		}
		r.surfaces[h] = surface
		if !r.announced {
			r.announced = true
			r.log.Info("2D canvas renderer ready")
		}
	}
	size := ui.Size{Width: float64(width), Height: float64(height)}
	if capture {
		return r.renderer.RenderCapture(surface, scene, size, 1)
	}
	return nil, r.renderer.Render(surface, scene, size, 1)
}

// Invalidate does nothing: every frame is drawn whole.
func (r *canvasRenderer) Invalidate(gpu.SurfaceHandle) {}

func (r *canvasRenderer) Release(h gpu.SurfaceHandle) {
	if surface, ok := r.surfaces[h]; ok {
		surface.Destroy()
		delete(r.surfaces, h)
	}
}

func (r *canvasRenderer) Close() {
	for h := range r.surfaces {
		r.Release(h)
	}
	_ = r.renderer.Close() // closing the renderer only marks it; there is nothing to report
}

// bundledOnly is the font matcher of the web: there are no system fonts, so a family that
// is not bundled or loaded by the app matches nothing, and a character with no font draws as
// a missing-glyph box (SPEC §23.6).
type bundledOnly struct{}

// Match returns no system font.
func (bundledOnly) Match(context.Context, string, int, bool, string) ([]text.FontFile, error) {
	return nil, nil
}

// SystemFontMatcher returns the matcher that has no system fonts: the text.Collection then
// uses the bundled fonts and the fonts the app loads, and never scans a directory
// (SPEC §23.6).
//
// Flutter: no counterpart
func SystemFontMatcher(context.Context, *slog.Logger) text.Matcher { return bundledOnly{} }

// Web GC settings (SPEC §23.1, "Decided in step 21.7"). A WebAssembly program has one thread, so the garbage
// collector's work is taken from the frames; a build of a screen allocates megabytes (a page of the gallery: 5.7 MB
// in 57,000 objects), and with the default of collecting when the heap has doubled, a click on the gallery's
// navigation spent a quarter of its time in the collector. The collector runs when the heap has grown to five times
// what was live after the last one, unless the program set GOGC itself, and a soft limit keeps that from using
// more memory than a page should.
const (
	webGCPercent   = 400
	webMemoryLimit = 768 << 20
)

// tuneGC sets the web's GC percent and memory limit, except where the page's query gave GOGC or GOMEMLIMIT.
func tuneGC() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(webGCPercent)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(webMemoryLimit)
	}
}

// defaultShaderCacheDir is the directory of the shader cache when Config names none: the web has no home,
// so the environment names none (SPEC §9.7).
func defaultShaderCacheDir(getenv func(string) string) string { return shadercache.Dir(getenv) }

// SystemFontMapper returns nil: the text.Collection reads the system font files (step 73.6 maps them on
// Linux and Android).
//
// Flutter: no counterpart
func SystemFontMapper() text.FileMapper { return nil }

// processPaths is the folders service of a page: it has none (step 80.1), since a page has no file system.
func processPaths(string) platform.Paths { return platform.UnavailablePaths{Name: "web"} }

// processPrefs is the settings store of a page: its localStorage (step 80.2).
func processPrefs(string) platform.Prefs { return web.NewPrefs() }

// processSecrets is the secret store of a page: it has none (step 81.1), since nothing a page keeps is hidden from its own scripts.
func processSecrets() platform.Secrets { return platform.UnavailableSecrets{Name: "web"} }

// processVideo is the video player of the platform (step 84.3, SPEC §34.3): a <video> element for each player, whose frames
// the renderers copy from the browser.
func processVideo() platform.Video { return web.NewVideo() }

// processHTTP is the HTTP client of a page: the browser's fetch, so that the program does not link net/http (step 83.2).
func processHTTP() platform.HTTP { return web.NewFetch() }

// PageFonts returns the fonts that the loader fetched before the program started: the bundled fonts of the first frame, which a
// web build keeps beside app.wasm instead of in it (step 83.2).
//
// Flutter: no counterpart
func PageFonts() []platform.FontFile { return web.PageFonts() }

// FetchPageFont fetches the file of a font family that the page names (glutterConfig.fonts) and that the loader did not fetch:
// the Cupertino icons (step 83.2). It blocks; it is never called on the UI goroutine.
//
// Flutter: no counterpart
func FetchPageFont(ctx context.Context, family string) ([]byte, error) {
	return web.FetchPageFont(ctx, family)
}
