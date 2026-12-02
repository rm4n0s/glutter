//go:build js && wasm

package main

import (
	"image"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/devicetest"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/ui"
)

// gpuLossResult is the result of the mode gpuloss.
type gpuLossResult struct {
	Error string `json:"error"`
	// ReadDone says that the read that waited when the context was lost got its done, ReadError is the
	// tag and the route of its error, and BeginError the tag of Begin on the lost device.
	ReadDone   bool      `json:"readDone"`
	ReadError  tagResult `json:"readError"`
	BeginError tagResult `json:"beginError"`
	// Restored is how many times the restoration reached the renderer, and Scene the result of a scene
	// of devicetest on a new device over the restored context.
	Restored int               `json:"restored"`
	Scene    devicetest.Result `json:"scene"`
}

// gpuLossScene is the scene of devicetest that the new device draws after the restoration.
const gpuLossScene = "depth test with three triangles"

// gpuLoss opens the GPU device over the context of a renderer, starts a read, loses the context with
// WEBGL_lose_context and tells the device (Lose, step 67.5), then has the context restored and draws a
// scene of devicetest on a new device over it (SPEC §27.13, "Loss").
func gpuLoss() gpuLossResult {
	var res gpuLossResult
	canvas := newCanvas(0, 64, 64)
	defer canvas.Call("remove")
	restored := 0
	r := gles.NewRenderer(gles.RendererOpts{Background: ui.NewColor(0), HasBackground: true, OnContextRestored: func() { restored++ }})
	defer func() { _ = r.Close() }()
	s, err := r.Attach(handleOf(0))
	if err != nil {
		res.Error = "Attach: " + err.Error()
		return res
	}
	size := ui.Size{Width: 64, Height: 64}
	scene := lossScene()
	if _, err := r.RenderCapture(s, scene, size, 1); err != nil {
		res.Error = "first frame: " + err.Error()
		return res
	}
	dev, err := gles.NewGPUDevice(r.Context(), gles.GPUDeviceOpts{})
	if err != nil {
		res.Error = "NewGPUDevice: " + err.Error()
		return res
	}
	tex, err := dev.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureRenderTarget | explicit.TextureCopySource})
	if err != nil {
		res.Error = "NewTexture: " + err.Error()
		return res
	}
	enc, err := dev.Begin()
	if err != nil {
		res.Error = "Begin: " + err.Error()
		return res
	}
	enc.ReadTextureBytes(tex, image.Rect(0, 0, 4, 4), func(_ []byte, _ int, err error) {
		res.ReadDone, res.ReadError = true, tagOf(err)
	})
	if err := enc.Submit(); err != nil {
		res.Error = "Submit: " + err.Error()
		return res
	}

	ext := canvas.Call("getContext", "webgl2").Call("getExtension", "WEBGL_lose_context")
	ext.Call("loseContext")
	time.Sleep(300 * time.Millisecond) // the browser's event is a task of its own
	_, lost := r.RenderCapture(s, scene, size, 1)
	dev.Lose(lost)
	dev.Poll()
	_, err = dev.Begin()
	res.BeginError = tagOf(err)
	_ = dev.Close()

	ext.Call("restoreContext")
	for i := 0; i < 100 && restored == 0; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	res.Restored = restored
	if _, err := r.RenderCapture(s, scene, size, 1); err != nil { // the context is made again
		res.Error = "the frame after the restoration: " + err.Error()
		return res
	}
	fresh, err := gles.NewGPUDevice(r.Context(), gles.GPUDeviceOpts{CheckErrors: true})
	if err != nil {
		res.Error = "NewGPUDevice after the restoration: " + err.Error()
		return res
	}
	defer func() { _ = fresh.Close() }()
	env := &devicetest.Env{Dev: fresh, Pixels: true, Settle: func() { time.Sleep(time.Millisecond); fresh.Poll() }}
	c, results := devicetest.NewCollector()
	for _, sc := range devicetest.Scenes() {
		if sc.Name == gpuLossScene {
			c.Run(sc.Name, func(t devicetest.T) { sc.Run(t, env) })
		}
	}
	if all := results(); len(all) > 0 {
		res.Scene = all[len(all)-1] // the scene comes after its parts, with their failures
	}
	return res
}
