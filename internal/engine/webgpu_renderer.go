package engine

import (
	"image"
	"log/slog"
	"os"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/webgpu"
	"github.com/rm4n0s/glutter/ui"
)

// newWebGPURenderer makes the WebGPU renderer: the explicit renderer over the browser's WebGPU
// device, which connectDisplay asked for at startup. It has no damage to report: the browser presents the
// whole canvas. A capture (the proof screenshot) finishes in a later task, and reaches the engine through
// Config.captured; a snapshot is drawn by the software renderer (SPEC §9.3).
func newWebGPURenderer(cfg *Config, log *slog.Logger) renderer {
	getenv := cfg.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	opts := explicit.RendererOpts{
		Background: ui.NewColor(developmentColor), HasBackground: true, Log: log, SkipUnsupported: cfg.SkipUnsupported,
		OnDevice: cfg.gpuEvent, Textures: cfg.gpuTextures,
		OnCapture: func(img *image.RGBA, err error) {
			if cfg.captured != nil {
				cfg.captured(img, err)
			}
		},
	}
	if !cfg.DisableRasterCache && getenv(RasterCacheEnv) != "0" {
		opts.RasterCacheAfter = rasterCacheAfter
	}
	r := &webgpuRenderer{log: log}
	r.Renderer = webgpu.NewRenderer(func(h gpu.SurfaceHandle) (explicit.Device, error) {
		if cfg.webgpuOpen == nil {
			return nil, errors.New(tagWebGPUUnavailable, "the engine did not start WebGPU")
		}
		dev, err := cfg.webgpuOpen(h)
		r.waiting = !r.opened && explicit.IsDevicePending(err)
		r.opened = r.opened || err == nil
		return dev, err
	}, opts)
	return r
}

// webgpuRenderer is the engine's renderer over WebGPU: the explicit renderer, which names itself
// in the log when its first frame is presented.
type webgpuRenderer struct {
	*webgpu.Renderer
	log       *slog.Logger
	announced bool
	// opened is set once a device was opened; waiting while the first device is still coming (the
	// open function said GPUDevicePending in the frame that is being drawn).
	opened, waiting bool
}

// Draw draws a frame and, the first time, tells the log which adapter draws. While the first device
// is still coming (webgpu.Start asked for it without waiting, step 83.3) it draws nothing and fails
// with GPUDevicePending, which the chooser and the engine take for a frame that waits for its device:
// the explicit renderer itself returns no error then, as it does after the loss of a device, but the
// renderer is not chosen until a frame of it was presented.
func (r *webgpuRenderer) Draw(h gpu.SurfaceHandle, width, height int, scene *ui.Scene, capture bool) (*image.RGBA, error) {
	r.waiting = false
	img, err := r.Renderer.Draw(h, width, height, scene, capture)
	if err == nil && r.waiting {
		r.waiting = false
		return nil, errors.New(explicit.GPUDevicePending, "the browser has not given the first WebGPU device yet")
	}
	if err == nil && !r.announced && r.Describe() != "" {
		r.announced = true
		r.log.Info("WebGPU renderer ready", "device", r.Describe())
	}
	return img, err
}

// closeWebGPU destroys the device that the web's connectDisplay got, when Run ends before a renderer
// opened it (the platform could not start).
func (c *Config) closeWebGPU() {
	if c.webgpuClose != nil {
		c.webgpuClose()
	}
}

// webgpuLastResort says whether the error of a frame of the WebGPU renderer is its last resort
// (SPEC §9.5): a second lost device within ten seconds (GPUDeviceLost, from the explicit renderer's
// rule) or a new device that the browser would not give (WebGPUDeviceFailed). The chooser then
// switches the page to the next renderer of the list, WebGL 2, on a new canvas. Any other error of a
// frame is the app's to see, as it is for every renderer.
func webgpuLastResort(err error) bool {
	appErr, ok := errors.FromError(err)
	return ok && (appErr.Tag == webgpu.TagDeviceLost || appErr.Tag == webgpu.TagDeviceFailed)
}

// webgpuAllowsSoftware says whether the web's connectDisplay keeps a WebGPU adapter that draws on the CPU
// (webgpu.Options.AllowSoftware): only when WebGPU was asked for by name. Under auto (want "" or "auto") such
// an adapter makes Acquire fail with WebGPUSoftwareAdapter, and the chooser goes on to WebGL 2 (SPEC §9.6,
// step 67.10), as Linux's auto refuses a CPU device (step 32.3).
func webgpuAllowsSoftware(want string) bool { return want == "webgpu" }

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagWebGPUUnavailable = "WebGPUUnavailable"
)
