//go:build js && wasm

package main

import (
	"strconv"
	"syscall/js"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/scheduler"
	"github.com/rm4n0s/glutter/ui"
)

// callsResult is the result of the mode calls (step 83.4): what a steady frame of the scene of 2,000 texts of
// docs/BENCHMARKS.md (40 rows of 50, under a bar that changes in every frame) asks of JavaScript, in the real engine.
// The numbers are the means over the frames that the canvas presented while they were counted.
type callsResult struct {
	// WebGPU is whether the canvas has a webgpu context: the renderer that drew.
	WebGPU bool `json:"webgpu"`
	// Frames is how many frames were presented while the calls were counted.
	Frames int `json:"frames"`
	// Crossings are the calls from Go into JavaScript of a frame: every one goes through Reflect.get, set, apply or
	// construct in wasm_exec.js (a property read, a property write, a call, a new).
	Crossings float64 `json:"crossings"`
	// GPUCalls are the calls of a frame to the WebGPU API (the device, the queue, the encoders, the canvas context, the
	// textures and buffers), made by Go or by the helper script.
	GPUCalls float64 `json:"gpuCalls"`
	// Creates are the objects of a frame that the device makes (buffers, textures, samplers, bind groups, pipelines,
	// shader modules), and not the command encoder and the view of the canvas's texture, which every frame makes.
	Creates float64 `json:"creates"`
	// WriteBytes are the bytes of a frame that queue.writeBuffer uploads: the instances and the uniforms of what the
	// frame draws again.
	WriteBytes float64 `json:"writeBytes"`
}

// counters counts, while __calls.on is set, the calls into JavaScript, the calls of the WebGPU API, the objects made
// and the bytes written, and the frames presented (getCurrentTexture).
const counters = `
(function () {
	const c = globalThis.__calls = {on: false, crossings: 0, gpu: 0, creates: 0, bytes: 0, frames: 0};
	for (const k of ["get", "set", "apply", "construct"]) {
		const f = Reflect[k];
		Reflect[k] = function (...a) { if (c.on) { c.crossings++; } return f(...a); };
	}
	const everyFrame = {createCommandEncoder: true, createView: true};
	for (const cls of ["GPUDevice", "GPUQueue", "GPUCommandEncoder", "GPURenderPassEncoder", "GPUComputePassEncoder", "GPUCanvasContext", "GPUTexture", "GPUBuffer"]) {
		const C = globalThis[cls];
		if (!C) { continue; }
		for (const name of Object.getOwnPropertyNames(C.prototype)) {
			const d = Object.getOwnPropertyDescriptor(C.prototype, name);
			if (!d || typeof d.value !== "function" || name === "constructor") { continue; }
			const f = d.value;
			C.prototype[name] = function (...a) {
				if (c.on) {
					c.gpu++;
					if (name.startsWith("create") && !everyFrame[name]) { c.creates++; }
					if (name === "writeBuffer") { c.bytes += a.length > 4 && a[4] !== undefined ? a[4] : a[2].byteLength - (a[3] || 0); }
					if (name === "getCurrentTexture") { c.frames++; }
				}
				return f.apply(this, a);
			};
		}
	}
})();
`

// callsApp runs the scene in the engine, and counts the calls of its frames once they are steady.
func callsApp() error {
	eval(counters)
	go func() { postResult(observeCalls()) }()
	return m.RunApp(newCallsPage(), m.RunAppOpts{Window: m.WindowConfig{Title: "WebGPU calls"}})
}

// observeCalls lets the app start and its frames settle, counts for two seconds, and reports the means.
func observeCalls() callsResult {
	time.Sleep(4 * time.Second)
	c := js.Global().Get("__calls")
	c.Set("on", true)
	time.Sleep(2 * time.Second)
	c.Set("on", false)
	res := callsResult{Frames: c.Get("frames").Int()}
	if res.Frames > 0 {
		n := float64(res.Frames)
		res.Crossings = c.Get("crossings").Float() / n
		res.GPUCalls = c.Get("gpu").Float() / n
		res.Creates = c.Get("creates").Float() / n
		res.WriteBytes = c.Get("bytes").Float() / n
	}
	if canvas := js.Global().Get("document").Call("querySelector", "canvas["+viewAttribute+"]"); canvas.Truthy() {
		res.WebGPU = canvas.Call("getContext", "webgpu").Truthy()
	}
	return res
}

// callsPage is the scene: 40 rows of 50 texts, and above them a bar whose length changes in every frame.
type callsPage struct{ m.StatefulWidget }

func newCallsPage() *callsPage { return &callsPage{} }

func (p *callsPage) CreateState() m.State { return &callsPageState{} }

type callsPageState struct {
	m.StateOf[*callsPage]
	m.SingleTickerProvider
	ticker *scheduler.Ticker
	bar    *foundation.ValueNotifier[float64]
	still  m.Widget
	n      int
}

func (s *callsPageState) InitState() {
	s.bar = foundation.NewValueNotifier(0.0)
	text := m.TextStyle{Color: foundation.Some(ui.NewColor(0xFF202020)), FontSize: foundation.Some(14.0)}
	rows := make([]m.Widget, 0, 40)
	for r := range 40 {
		cells := make([]m.Widget, 0, 50)
		for c := range 50 {
			cells = append(cells, m.NewSizedBox(m.NewText(strconv.Itoa((r*50+c)%100), m.TextOpts{Style: &text, MaxLines: foundation.Some(1)}),
				m.SizedBoxOpts{Width: foundation.Some(24.0), Height: foundation.Some(19.0)}))
		}
		rows = append(rows, m.NewRow(cells))
	}
	s.still = m.NewColumn(rows)
	s.ticker = s.CreateTicker(func(time.Duration) {
		s.n++
		s.bar.SetValue(float64(s.n%400) / 400)
	})
	s.ticker.Start()
}

func (s *callsPageState) Dispose() { s.ticker.Dispose() }

func (s *callsPageState) Build(bc m.BuildContext) m.Widget {
	bar := m.NewValueListenableBuilder(s.bar, func(_ m.BuildContext, v float64, _ m.Widget) m.Widget {
		return m.NewSizedBox(m.NewAlign(
			m.NewSizedBox(m.NewColoredBox(ui.NewColor(0xFF3060D0), nil), m.SizedBoxOpts{Width: foundation.Some(10 + 1190*v), Height: foundation.Some(10.0)}),
			m.AlignOpts{Alignment: painting.AlignmentCenterLeft}),
			m.SizedBoxOpts{Width: foundation.Some(1200.0), Height: foundation.Some(10.0)})
	}, nil)
	return m.NewDirectionality(ui.TextDirectionLTR, m.NewColoredBox(ui.NewColor(0xFFFFFFFF), m.NewColumn([]m.Widget{bar, s.still})))
}
