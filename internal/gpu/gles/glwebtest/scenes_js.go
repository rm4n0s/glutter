//go:build js && wasm

package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu/explicit/devicetest"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/ui"
)

// scenesResult is the result of the mode scenes.
type scenesResult struct {
	Renderer string              `json:"renderer"`
	Error    string              `json:"error"`
	Results  []devicetest.Result `json:"results"`
	// GLErrors are the GL errors that the device logged after its submissions (CheckErrors).
	GLErrors []string `json:"glErrors"`
}

// scenes runs the scenes of devicetest on the GPU device of step 67.4 over the WebGL 2 context of a
// renderer (SPEC §27.13), as gpuwebtest runs them on WebGPU: a scene that needs a feature the device has
// not is skipped by that feature. The reads are delivered by Poll, which Settle calls between the
// browser's tasks.
func scenes() scenesResult {
	var res scenesResult
	canvas := newCanvas(0, 64, 64)
	defer canvas.Call("remove")
	r := gles.NewRenderer(gles.RendererOpts{Background: ui.NewColor(0), HasBackground: true})
	defer func() { _ = r.Close() }()
	if _, err := r.Attach(handleOf(0)); err != nil {
		res.Error = "Attach: " + err.Error()
		return res
	}
	res.Renderer = r.DeviceName()
	log := slog.New(&collectHandler{out: &res.GLErrors})
	dev, err := gles.NewGPUDevice(r.Context(), gles.GPUDeviceOpts{CheckErrors: true, Log: log})
	if err != nil {
		res.Error = "NewGPUDevice: " + err.Error()
		return res
	}
	defer func() { _ = dev.Close() }()
	env := &devicetest.Env{Dev: dev, Pixels: true, Settle: func() { time.Sleep(time.Millisecond); dev.Poll() }}
	c, results := devicetest.NewCollector()
	devicetest.Run(c, env)
	res.Results = results()
	return res
}

// collectHandler is a slog.Handler that keeps each record as a line of text: the GL errors that the
// device logs.
type collectHandler struct {
	out   *[]string
	attrs []slog.Attr
}

// Enabled implements slog.Handler.
func (h *collectHandler) Enabled(context.Context, slog.Level) bool { return true }

// Handle implements slog.Handler.
func (h *collectHandler) Handle(_ context.Context, r slog.Record) error {
	line := r.Message
	for _, a := range h.attrs {
		line += fmt.Sprintf(" %s=%v", a.Key, a.Value)
	}
	r.Attrs(func(a slog.Attr) bool {
		line += fmt.Sprintf(" %s=%v", a.Key, a.Value)
		return true
	})
	*h.out = append(*h.out, line)
	return nil
}

// WithAttrs implements slog.Handler.
func (h *collectHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &collectHandler{out: h.out, attrs: append(append([]slog.Attr(nil), h.attrs...), attrs...)}
}

// WithGroup implements slog.Handler.
func (h *collectHandler) WithGroup(string) slog.Handler { return h }
