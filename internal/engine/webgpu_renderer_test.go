package engine

import (
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/webgpu"
)

// TestWebGPURendererWithoutAStartupDeviceFailsAtTheFirstFrame: a renderer made while Run did not get
// a WebGPU device (the engine's tests, or a connectDisplay that was not run) says so with
// WebGPUUnavailable from its first frame, which is what makes auto go on to WebGL 2.
func TestWebGPURendererWithoutAStartupDeviceFailsAtTheFirstFrame(t *testing.T) {
	r := newWebGPURenderer(&Config{Getenv: func(string) string { return "" }}, quiet())
	defer r.Close()
	_, err := r.Draw(gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb, Window: 1}, 8, 8, nil, false)
	appErr, ok := errors.FromError(err)
	if !ok || appErr.Tag != tagWebGPUUnavailable {
		t.Fatalf("Draw = %v, want WebGPUUnavailable", err)
	}
}

// TestWebGPURendererSaysWhileItsFirstDeviceIsComing: while the provider says GPUDevicePending for the first device
// (webgpu.Start asked for it without waiting, step 83.3), a frame draws nothing and fails with GPUDevicePending, so
// that the chooser keeps the renderer on trial; the provider's failure, when the device does not come, is the
// frame's error.
func TestWebGPURendererSaysWhileItsFirstDeviceIsComing(t *testing.T) {
	opens := 0
	cfg := &Config{Getenv: func(string) string { return "" }, webgpuOpen: func(gpu.SurfaceHandle) (explicit.Device, error) {
		opens++
		if opens < 3 {
			return nil, errors.New(explicit.GPUDevicePending, "the device is still coming")
		}
		return nil, errors.New(webgpu.TagUnavailable, "no adapter")
	}}
	r := newWebGPURenderer(cfg, quiet())
	defer r.Close()
	h := gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb, Window: 1}
	for i := range 2 {
		_, err := r.Draw(h, 8, 8, nil, false)
		appErr, ok := errors.FromError(err)
		if !ok || !appErr.HasRoute("webgpuRenderer.Draw.GPUDevicePending") {
			t.Fatalf("frame %d: Draw = %v, want GPUDevicePending via webgpuRenderer.Draw", i, err)
		}
	}
	_, err := r.Draw(h, 8, 8, nil, false)
	if appErr, ok := errors.FromError(err); !ok || appErr.Tag != webgpu.TagUnavailable {
		t.Fatalf("Draw after the device failed = %v, want WebGPUUnavailable", err)
	}
}

func TestCloseWebGPUIsSafeWithoutAStartupDevice(t *testing.T) {
	var c Config
	c.closeWebGPU() // nothing was started: nothing happens
	closed := 0
	c.webgpuClose = func() { closed++ }
	c.closeWebGPU()
	if closed != 1 {
		t.Errorf("closed %d times, want 1", closed)
	}
}

// TestWebGPULastResort: only the loss that the explicit renderer gives up on (a second one within
// ten seconds) and a new device that the browser refuses switch the page to WebGL 2.
func TestWebGPULastResort(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"a device lost twice", errors.New(tagGPUDeviceLost, "the WebGPU device was lost"), true},
		{"a new device that was refused", errors.New(tagWebGPUDeviceFailed, "the adapter did not give a device"), true},
		{"a call that threw", errors.New(tagWebGPUCallFailed, "a call threw"), false},
		{"no WebGPU at all", errors.New(tagWebGPUUnavailable, "no navigator.gpu"), false},
		{"an adapter that draws on the CPU", errors.New(tagWebGPUSoftwareAdapter, "software"), false},
		{"a size that is not positive", errors.New(tagRendererSizeInvalid, "bad size"), false},
		{"not an application error", plainError{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := webgpuLastResort(tc.err); got != tc.want {
				t.Errorf("webgpuLastResort(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// TestWebGPUAllowsSoftware: only WebGPU asked for by name keeps an adapter that draws on the CPU; auto, under
// either of its spellings, goes on to WebGL 2 (step 67.10).
func TestWebGPUAllowsSoftware(t *testing.T) {
	tests := []struct {
		want string
		ok   bool
	}{
		{"auto", false},
		{"", false},
		{"webgpu", true},
		{"webgl", false},
		{"soft", false},
	}
	for _, tc := range tests {
		t.Run("renderer "+tc.want, func(t *testing.T) {
			if got := webgpuAllowsSoftware(tc.want); got != tc.ok {
				t.Errorf("webgpuAllowsSoftware(%q) = %v, want %v", tc.want, got, tc.ok)
			}
		})
	}
}

type plainError struct{}

func (plainError) Error() string { return "deadline" }

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagRendererSizeInvalid   = "RendererSizeInvalid"
	tagWebGPUCallFailed      = "WebGPUCallFailed"
	tagWebGPUDeviceFailed    = "WebGPUDeviceFailed"
	tagGPUDeviceLost         = "GPUDeviceLost"
	tagWebGPUSoftwareAdapter = "WebGPUSoftwareAdapter"
)
