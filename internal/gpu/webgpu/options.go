package webgpu

import (
	"log/slog"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu"
)

// Options are the optional parameters of Start and Acquire.
//
// Flutter: no counterpart
type Options struct {
	// Logger gets the log of the backend: a lost device, the messages the browser's validation
	// reports; slog.Default() when nil.
	Logger *slog.Logger
	// Post runs fn on the UI goroutine. The browser's callbacks (a finished read-back, a lost
	// device, a device that came after a loss) call it so that their work happens where the
	// framework runs (SPEC §23.3). When nil, fn runs inside the callback.
	Post func(fn func())
	// OnDeviceReady is called on the UI goroutine, through Post, when the first device that Start
	// asked for, or the device that was asked for after a loss, has arrived (or its request failed);
	// the handle is the window that Open last said GPUDevicePending for. The engine asks for a frame
	// of that window, which opens the device.
	OnDeviceReady func(h gpu.SurfaceHandle)
	// Timeout is how long the browser may take to give the first adapter and device; 20 seconds
	// when zero. The request then fails with WebGPUDeviceFailed.
	Timeout time.Duration
	// AllowSoftware keeps an adapter that draws on the CPU (SoftwareAdapter), with a warning in
	// the log. When false, Acquire, or Open for the first device of Start, destroys its device and
	// fails with WebGPUSoftwareAdapter. The engine sets it only for WebGPU asked for by name; auto
	// goes on to WebGL 2 (SPEC §9.6).
	AllowSoftware bool
}
