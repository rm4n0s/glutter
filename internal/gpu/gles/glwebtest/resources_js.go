//go:build js && wasm

package main

import (
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/gles/resourcetest"
	"github.com/rm4n0s/glutter/ui"
)

// resourcesResult is the result of the mode resources.
type resourcesResult struct {
	Renderer string            `json:"renderer"`
	Error    string            `json:"error"`
	Features explicit.Features `json:"features"`
	Limits   explicit.Limits   `json:"limits"`
	resourcetest.Result
}

// resources makes the GPU device of step 67.3 over the WebGL 2 context of a renderer and runs
// resourcetest on it: a texture of every format and kind, a buffer of every usage and a sampler, with
// the GL errors after each call, and the features and the limits (SPEC §27.13).
func resources() resourcesResult {
	var res resourcesResult
	canvas := newCanvas(0, 64, 64)
	defer canvas.Call("remove")
	r := gles.NewRenderer(gles.RendererOpts{Background: ui.NewColor(0), HasBackground: true})
	defer func() { _ = r.Close() }()
	if _, err := r.Attach(handleOf(0)); err != nil {
		res.Error = "Attach: " + err.Error()
		return res
	}
	res.Renderer = r.DeviceName()
	d, err := gles.NewGPUDevice(r.Context(), gles.GPUDeviceOpts{CheckErrors: true})
	if err != nil {
		res.Error = "NewGPUDevice: " + err.Error()
		return res
	}
	res.Features, res.Limits = d.Features(), d.Limits()
	res.Result = resourcetest.Run(d)
	return res
}
