//go:build js && wasm

package main

import (
	"sync/atomic"
	"syscall/js"
	"time"

	"github.com/rm4n0s/glutter/gpu"
	m "github.com/rm4n0s/glutter/material"
)

// viewRestoreResult is the result of the mode viewrestore.
type viewRestoreResult struct {
	// Error is the tag of what RunApp returned, empty while the app runs.
	Error string `json:"error"`
	// WebGL2 says that the app's canvas has a WebGL 2 context.
	WebGL2 bool `json:"webgl2"`
	// Inits and Disposes are how many times the view's OnInit and OnDispose ran before the context was lost and
	// after it was restored; Paints how many times its paint function ran before the loss, while the context was
	// lost and after the restoration, and NewDevicePaints how many of those after it drew on the device of the
	// second OnInit.
	InitsBefore     int `json:"initsBefore"`
	InitsAfter      int `json:"initsAfter"`
	DisposesBefore  int `json:"disposesBefore"`
	DisposesAfter   int `json:"disposesAfter"`
	PaintsBefore    int `json:"paintsBefore"`
	PaintsWhileOff  int `json:"paintsWhileOff"`
	PaintsAfter     int `json:"paintsAfter"`
	NewDevicePaints int `json:"newDevicePaints"`
}

// viewCounts are what the view of the app saw; the observer reads them from another goroutine.
type viewCounts struct {
	inits, disposes, paints, newDevicePaints atomic.Int64
	// second is the device of the second OnInit (UI thread only).
	second *gpu.Device
}

// viewRestoreApp runs an app with a gpu.View through the engine on WebGL 2 (navigator.gpu hidden), loses the
// context of its canvas with WEBGL_lose_context and has it restored: the renderer loses its GPU device, opens a new
// one, and the view runs OnDispose and OnInit again and draws on the new device (step 67.6).
func viewRestoreApp() error {
	js.Global().Get("Function").New(`Object.defineProperty(navigator, 'gpu', {value: undefined, configurable: true});`).Invoke()
	counts := &viewCounts{}
	go func() { postResult(observeViewRestore(counts)) }()
	err := m.RunApp(&viewApp{counts: counts}, m.RunAppOpts{Window: m.WindowConfig{Title: "GL web test"}})
	if err != nil {
		postResult(viewRestoreResult{Error: tagOf(err).Tag})
	}
	select {}
}

// observeViewRestore waits for the app's view, loses and restores the context, and reports what the view saw.
func observeViewRestore(c *viewCounts) viewRestoreResult {
	var res viewRestoreResult
	time.Sleep(2 * time.Second)
	canvases := js.Global().Get("document").Call("querySelectorAll", "canvas["+viewAttribute+"]")
	if canvases.Length() == 0 {
		return res
	}
	gl := canvases.Index(0).Call("getContext", "webgl2")
	res.WebGL2 = gl.Truthy()
	if !res.WebGL2 {
		return res
	}
	res.InitsBefore, res.DisposesBefore, res.PaintsBefore = int(c.inits.Load()), int(c.disposes.Load()), int(c.paints.Load())
	ext := gl.Call("getExtension", "WEBGL_lose_context")
	ext.Call("loseContext")
	time.Sleep(400 * time.Millisecond)
	res.PaintsWhileOff = int(c.paints.Load())
	ext.Call("restoreContext")
	time.Sleep(2 * time.Second)
	res.InitsAfter, res.DisposesAfter, res.PaintsAfter = int(c.inits.Load()), int(c.disposes.Load()), int(c.paints.Load())
	res.NewDevicePaints = int(c.newDevicePaints.Load())
	return res
}

// viewApp is a Material app with a continuous gpu.View that clears its target.
type viewApp struct {
	m.StatelessWidget
	counts *viewCounts
}

func (a *viewApp) Build(bc m.BuildContext) m.Widget {
	c := a.counts
	paint := func(f *gpu.ViewFrame) {
		c.paints.Add(1)
		if c.second != nil && f.Device == c.second {
			c.newDevicePaints.Add(1)
		}
		attachment := gpu.RenderPassColorAttachment{View: f.Color.View(), ClearValue: gpu.Color{R: 0.2, G: 0.6, B: 0.9, A: 1}}
		if f.Resolve != nil {
			attachment.ResolveTarget = f.Resolve.View()
		}
		f.Encoder.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.RenderPassColorAttachment{attachment}}).End()
	}
	view := gpu.NewView(paint, gpu.ViewOpts{
		Continuous: true, SampleCount: 4, DepthFormat: gpu.TextureFormatDepth32Float,
		OnInit: func(d *gpu.Device) {
			if c.inits.Add(1) == 2 {
				c.second = d
			}
		},
		OnDispose: func() { c.disposes.Add(1) },
		Fallback:  m.NewText("no GPU device"),
	})
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "GL web test",
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       m.NewScaffold(m.ScaffoldOpts{Body: m.NewCenter(m.NewSizedBox(view, m.SizedBoxOpts{Width: m.Some(120.0), Height: m.Some(80.0)}))}),
	})
}
