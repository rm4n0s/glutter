//go:build js && wasm

package main

import (
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/devicetest"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpuhost"
	"github.com/rm4n0s/glutter/ui"
)

// gpuAPIResult is the result of the mode gpuapi, as the WebGPU page app's (internal/gpu/webgpu/gpuwebtest).
type gpuAPIResult struct {
	// Error says what failed before the checks could run.
	Error string `json:"error"`
	// Events are the kinds of the device events of the renderer, in order.
	Events []string `json:"events"`
	// Triangle is the pixel that a triangle drawn through package gpu left in the texture, read back.
	Triangle [4]int `json:"triangle"`
	// OnLost is how many times the OnLost function ran after the context was lost; AfterLoss are the tags of the
	// calls on the lost device (a buffer, a submission).
	OnLost    int      `json:"onLost"`
	AfterLoss []string `json:"afterLoss"`
	// NewDevice is whether the device that the renderer opened over the restored context drew the triangle again.
	NewDevice [4]int `json:"newDevice"`
	// Leaked is whether the buffer that was not released was logged when the app ended.
	Leaked bool `json:"leaked"`
}

// cleanups runs what the program registers, as a test does when it ends.
type cleanups []func()

func (c *cleanups) Helper()           {}
func (c *cleanups) Cleanup(fn func()) { *c = append(*c, fn) }

// gpuAPI runs package gpu over the GPU device that the renderer opens at its first frame (RendererOpts.GPUDevice,
// step 67.6): a triangle read back (the frames of the renderer poll the device), the loss of the context under it
// (WEBGL_lose_context), what the calls on the lost device return, the device that the renderer opens after the
// restoration, and a leak at the end.
func gpuAPI() gpuAPIResult {
	var res gpuAPIResult
	canvas := newCanvas(0, 64, 64)
	defer canvas.Call("remove")
	var app *gpuhost.App
	var first explicit.Device
	restored := false
	r := gles.NewRenderer(gles.RendererOpts{
		Background: ui.NewColor(0), HasBackground: true, GPUDevice: true,
		OnContextRestored: func() { restored = true },
		OnDevice: func(e explicit.DeviceEvent) {
			res.Events = append(res.Events, e.Kind.String())
			switch {
			case app == nil && e.Kind == explicit.DeviceOpened:
				first = e.Device
			case app == nil:
			case e.Kind == explicit.DeviceOpened:
				app.Host.Open(e.Device)
			case e.Kind == explicit.DeviceLost:
				app.Host.Lose()
			}
		},
	})
	defer func() { _ = r.Close() }()
	s, err := r.Attach(handleOf(0))
	if err != nil {
		res.Error = "Attach: " + describe(err)
		return res
	}
	size := ui.Size{Width: 64, Height: 64}
	frame := func() error { return r.Render(s, nil, size, 1) }
	if err := frame(); err != nil {
		res.Error = "the first frame: " + describe(err)
		return res
	}
	if first == nil {
		res.Error = "the renderer opened no GPU device at its first frame"
		return res
	}
	var tb cleanups
	app = gpuhost.NewBinding(&tb, first)
	defer func() {
		for i := len(tb) - 1; i >= 0; i-- {
			tb[i]()
		}
	}()
	pump := func(done func() bool) bool {
		for i := 0; i < 600; i++ {
			if err := frame(); err != nil {
				return false
			}
			app.RunPosted()
			if done() {
				return true
			}
			time.Sleep(10 * time.Millisecond)
		}
		return false
	}
	d, err := gpu.DeviceOfBinding(app.Binding)
	if err != nil {
		res.Error = "DeviceOfBinding: " + describe(err)
		return res
	}
	if res.Triangle, err = drawTriangle(d, pump); err != nil {
		res.Error = "the triangle: " + describe(err)
		return res
	}

	d.OnLost(func(error) { res.OnLost++ })
	leaky, err := d.NewBuffer(gpu.BufferDesc{Label: "leaky", Size: 64, Usage: gpu.BufferUsageVertex})
	if err != nil {
		res.Error = "the buffer: " + describe(err)
		return res
	}
	ext := canvas.Call("getContext", "webgl2").Call("getExtension", "WEBGL_lose_context")
	ext.Call("loseContext")
	time.Sleep(300 * time.Millisecond) // the browser's event is a task of its own
	if err := frame(); err != nil {
		res.Error = "the frame while the context is lost: " + describe(err)
		return res
	}
	app.RunPosted()
	_, err = d.NewBuffer(gpu.BufferDesc{Size: 4, Usage: gpu.BufferUsageVertex})
	res.AfterLoss = append(res.AfterLoss, tagOf(err).Tag)
	res.AfterLoss = append(res.AfterLoss, tagOf(d.Queue().Submit()).Tag)
	leaky.Release() // the device is gone: nothing to free
	ext.Call("restoreContext")
	for i := 0; i < 100 && !restored; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if err := frame(); err != nil { // the context is made again, and a new device opened
		res.Error = "the frame after the restoration: " + describe(err)
		return res
	}
	app.RunPosted()
	nd, err := gpu.DeviceOfBinding(app.Binding)
	if err != nil {
		res.Error = "DeviceOfBinding after the restoration: " + describe(err)
		return res
	}
	if res.NewDevice, err = drawTriangle(nd, pump); err != nil {
		res.Error = "the triangle on the new device: " + describe(err)
		return res
	}
	if _, err := nd.NewBuffer(gpu.BufferDesc{Label: "leaky again", Size: 64, Usage: gpu.BufferUsageVertex}); err != nil {
		res.Error = "the buffer on the new device: " + describe(err)
		return res
	}
	app.Host.ClearLogs()
	app.Host.End()
	res.Leaked = app.Host.LogContains("leaky again")
	return res
}

// drawTriangle draws a triangle that covers a 16 by 16 texture through package gpu, copies it into a buffer, reads
// the buffer back, and returns the pixel (0, 0). pump runs frames until the read is done.
func drawTriangle(d *gpu.Device, pump func(done func() bool) bool) ([4]int, error) {
	m, err := d.NewShaderModule(gpuhost.ShaderOf(devicetest.ShaderFill))
	if err != nil {
		return [4]int{}, err
	}
	defer m.Release()
	pipe, err := d.NewRenderPipeline(gpu.RenderPipelineDesc{
		Vertex:   gpu.VertexState{Module: m, EntryPoint: "vs_full"},
		Fragment: gpu.FragmentState{Module: m, EntryPoint: "fs_float", Targets: []gpu.ColorTargetState{{Format: gpu.TextureFormatRGBA8Unorm}}},
	})
	if err != nil {
		return [4]int{}, err
	}
	defer pipe.Release()
	const size = 16
	tex, err := d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: size, Height: size}, Format: gpu.TextureFormatRGBA8Unorm,
		Usage: gpu.TextureUsageRenderAttachment | gpu.TextureUsageCopySrc})
	if err != nil {
		return [4]int{}, err
	}
	defer tex.Release()
	rowBytes := d.Limits().BytesPerRowAlignment
	buf, err := d.NewBuffer(gpu.BufferDesc{Size: rowBytes * size, Usage: gpu.BufferUsageCopySrc | gpu.BufferUsageCopyDst})
	if err != nil {
		return [4]int{}, err
	}
	defer buf.Release()
	enc := d.NewCommandEncoder()
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.RenderPassColorAttachment{{View: tex.View(), ClearValue: gpu.Color{A: 1}}}})
	pass.SetPipeline(pipe)
	pass.Draw(3, 1, 0, 0)
	pass.End()
	enc.CopyTextureToBuffer(gpu.TextureCopy{Texture: tex}, gpu.BufferCopy{Buffer: buf, Layout: gpu.DataLayout{BytesPerRow: rowBytes}}, gpu.Extent3D{Width: size, Height: size, DepthOrArrayLayers: 1})
	if err := d.Queue().Submit(enc.Finish()); err != nil {
		return [4]int{}, err
	}
	var got []byte
	var readErr error
	finished := false
	buf.Read(0, rowBytes*size, func(data []byte, err error) { got, readErr, finished = data, err, true })
	if !pump(func() bool { return finished }) {
		return [4]int{}, errors.New(tagGLWebTestReadTimeout, "the read of the texture did not finish in time")
	}
	if readErr != nil {
		return [4]int{}, readErr
	}
	return [4]int{int(got[0]), int(got[1]), int(got[2]), int(got[3])}, nil
}

// describe is the tag and the message of an error of this module, or its text.
func describe(err error) string {
	if appErr, ok := errors.FromError(err); ok {
		return appErr.Tag + ": " + appErr.Message
	}
	return err.Error()
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagGLWebTestReadTimeout = "GLWebTestReadTimeout"
)
