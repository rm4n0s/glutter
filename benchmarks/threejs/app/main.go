//go:build js && wasm

// The Glutter app of the 3D comparison of docs/BENCHMARKS.md, which the driver
// (../driver) builds for the web and loads beside the three.js page (../page): it opens
// the device of the renderer the query asks for (?api=webgl or webgpu), draws the scene
// of the query (terrace, shared, separate, moving, onebox) into a target of 1920x1080
// with 4x multisampling for secs seconds, with at most q frames in flight, and posts the
// frames a second, the CPU time of a frame and a picture. It uses internal packages to
// draw without a window or a widget tree, as the three.js page draws into a target.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"strconv"
	"sync"
	"syscall/js"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gpu"
	igpu "github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/webgpu"
	"github.com/rm4n0s/glutter/internal/gpuhost"
	"github.com/rm4n0s/glutter/internal/platform/web"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
)

type cleanups []func()

func (c *cleanups) Helper()           {}
func (c *cleanups) Cleanup(fn func()) { *c = append(*c, fn) }

type report struct {
	FPS     float64   `json:"fps"`
	CPUMs   float64   `json:"cpuMs"`
	P99Ms   float64   `json:"p99Ms"`
	Frames  int       `json:"frames"`
	Draws   int       `json:"draws"`
	Pose    []float64 `json:"pose"`
	PNG     string    `json:"png"`
	Adapter string    `json:"adapter"`
	Error   string    `json:"error"`
}

func post(r report) {
	body, _ := json.Marshal(map[string]any{"kind": "cmp", "data": r})
	js.Global().Call("fetch", web.ResultsPath, map[string]any{"method": "POST", "headers": map[string]any{"Content-Type": "application/json"}, "body": string(body)})
	select {}
}

func param(n string) string {
	v := js.Global().Get("URLSearchParams").New(js.Global().Get("location").Get("search")).Call("get", n)
	if v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}

func fail(what string, err error) { post(report{Error: what + ": " + err.Error()}) }

func main() {
	const W, H = 1920, 1080
	canvas := js.Global().Get("document").Call("createElement", "canvas")
	canvas.Call("setAttribute", "data-glutter-view", "0")
	canvas.Set("width", 64)
	canvas.Set("height", 64)
	js.Global().Get("document").Get("body").Call("appendChild", canvas)
	handle := igpu.SurfaceHandle{Kind: igpu.SurfaceKindWeb, Window: 0}

	var mu sync.Mutex
	var posted []func()
	runPosted := func() {
		mu.Lock()
		fns := posted
		posted = nil
		mu.Unlock()
		for _, fn := range fns {
			fn()
		}
	}
	var dev explicit.Device
	poll := func() {}
	if param("api") == "webgpu" {
		prov, err := webgpu.Acquire(context.Background(), webgpu.Options{Timeout: time.Minute, OnDeviceReady: func(igpu.SurfaceHandle) {},
			Post: func(fn func()) { mu.Lock(); posted = append(posted, fn); mu.Unlock() }})
		if err != nil {
			fail("Acquire", err)
		}
		if dev, err = prov.Open(handle); err != nil {
			fail("Open", err)
		}
	} else {
		r := gles.NewRenderer(gles.RendererOpts{Background: ui.NewColor(0), HasBackground: true, GPUDevice: true,
			OnDevice: func(e explicit.DeviceEvent) {
				if e.Kind == explicit.DeviceOpened && dev == nil {
					dev = e.Device
				}
			}})
		s, err := r.Attach(handle)
		if err != nil {
			fail("Attach", err)
		}
		if err := r.Render(s, nil, ui.Size{Width: 64, Height: 64}, 1); err != nil {
			fail("Render", err)
		}
		poll = dev.(interface{ Poll() }).Poll
	}
	var tb cleanups
	app := gpuhost.NewBinding(&tb, dev)
	d, err := gpu.DeviceOfBinding(app.Binding)
	if err != nil {
		fail("DeviceOfBinding", err)
	}

	// A yield to the event loop without the 4 ms clamp of nested timers: the three.js page has the same one.
	ch := js.Global().Get("MessageChannel").New()
	woken := make(chan struct{}, 1)
	ch.Get("port1").Set("onmessage", js.FuncOf(func(js.Value, []js.Value) any { woken <- struct{}{}; return nil }))
	port2 := ch.Get("port2")
	yield := func() {
		port2.Call("postMessage", 0)
		<-woken
		poll()
		runPosted()
		app.RunPosted()
	}

	// The scene.
	name := param("scene")
	var scene *viewport3d.Scene
	var cam *viewport3d.Camera
	switch name {
	case "terrace":
		scene, cam = scenetest.TerraceScene(W, H)
	case "onebox":
		scene = viewport3d.NewScene()
		scene.Add(viewport3d.NewItem(scenetest.Box(0.8, 0.8, 0.8), viewport3d.NewPhongMaterial()))
		cam = scenetest.Isometric(scene, W, H)
	case "shared", "moving":
		scene, cam = scenetest.InstancedScene(W, H)
	case "separate":
		scene, cam = scenetest.SeparateScene(W, H)
	}
	scene.SetStyle(viewport3d.SceneStyle{DisplayMode: viewport3d.DisplayModeShaded, Background: foundation.Some(ui.NewColor(0xFF22272E))})
	items := scene.Items()
	var inst *viewport3d.Instances
	if name == "moving" {
		n := len(items)
		inst = viewport3d.NewInstances(items[0].Mesh(), items[0].Material(), n, viewport3d.InstancesOpts{Bounds: foundation.Some(vecmath.NewBox3(vecmath.Vec3{X: -2, Y: -2, Z: -2}, vecmath.Vec3{X: 102, Y: 102, Z: 2}))})
		scene.Clear()
		items = nil
		scene.AddInstances(inst)
	}
	start := cam.Pose()
	update := func(t float64) {
		p := start
		p.Orientation = vecmath.NewQuatAxisAngle(vecmath.Vec3Y, 0.4*math.Sin(t)).Mul(start.Orientation)
		cam.SetPose(p)
		if name == "moving" {
			for i := 0; i < inst.Count(); i++ {
				inst.SetPosition(i, vecmath.Vec3{X: float64(i % 100), Y: float64(i / 100), Z: math.Sin(float64(i)*0.1 + t)})
			}
		}
	}

	tex := func(samples int, f gpu.TextureFormat, u gpu.TextureUsage) *gpu.Texture {
		t, err := d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: W, Height: H, DepthOrArrayLayers: 1}, Format: f, SampleCount: samples, Usage: u})
		if err != nil {
			fail("NewTexture", err)
		}
		return t
	}
	resolve := tex(1, gpu.TextureFormatRGBA8Unorm, gpu.TextureUsageRenderAttachment|gpu.TextureUsageCopySrc|gpu.TextureUsageTextureBinding)
	color := tex(4, gpu.TextureFormatRGBA8Unorm, gpu.TextureUsageRenderAttachment)
	depth := tex(4, gpu.TextureFormatDepth24PlusStencil8, gpu.TextureUsageRenderAttachment)
	r := viewport3d.NewRenderer(scene, cam)
	r.Init(d)
	inFlight := 0
	frame := func(t float64) time.Duration {
		t0 := time.Now()
		update(t)
		f := gpu.ViewFrame{Device: d, Encoder: d.NewCommandEncoder(), Color: color, Resolve: resolve, Depth: depth, Width: W, Height: H, DevicePixelRatio: 1, Time: time.Second}
		r.Draw(&f)
		if err := d.Queue().Submit(f.Encoder.Finish()); err != nil {
			fail("Submit", err)
		}
		spent := time.Since(t0)
		inFlight++
		d.Queue().OnSubmittedWorkDone(func() { inFlight-- })
		return spent
	}
	for i := 0; i < 30; i++ {
		frame(float64(i) * 0.01)
		for inFlight > 0 {
			yield()
		}
	}
	secs, _ := strconv.ParseFloat(param("secs"), 64)
	depthQ := 1
	if v, err := strconv.Atoi(param("q")); err == nil {
		depthQ = v
	}
	rep := report{Draws: r.Stats().Draws, Pose: []float64{start.Target.X, start.Target.Y, start.Target.Z, start.Distance, start.Orientation.X, start.Orientation.Y, start.Orientation.Z, start.Orientation.W, cam.FieldOfView()}}
	var cpu []float64
	begin := time.Now()
	for time.Since(begin).Seconds() < secs {
		for inFlight > depthQ {
			yield()
		}
		cpu = append(cpu, float64(frame(float64(len(cpu))*0.01))/1e6)
	}
	for inFlight > 0 {
		yield()
	}
	elapsed := time.Since(begin).Seconds()
	rep.Frames = len(cpu)
	rep.FPS = float64(len(cpu)) / elapsed
	rep.CPUMs, rep.P99Ms = stats(cpu)

	// One picture, at the start pose, to see that both draw the same.
	update(0)
	enc := d.NewCommandEncoder()
	f := gpu.ViewFrame{Device: d, Encoder: enc, Color: color, Resolve: resolve, Depth: depth, Width: W, Height: H, DevicePixelRatio: 1, Time: time.Second}
	r.Draw(&f)
	buf, err := d.NewBuffer(gpu.BufferDesc{Size: W * 4 * H, Usage: gpu.BufferUsageCopySrc | gpu.BufferUsageCopyDst})
	if err != nil {
		fail("NewBuffer", err)
	}
	enc.CopyTextureToBuffer(gpu.TextureCopy{Texture: resolve}, gpu.BufferCopy{Buffer: buf, Layout: gpu.DataLayout{BytesPerRow: W * 4}}, gpu.Extent3D{Width: W, Height: H, DepthOrArrayLayers: 1})
	if err := f.Submit(); err != nil {
		fail("Submit", err)
	}
	done := false
	buf.Read(0, W*4*H, func(b []byte, err error) {
		done = true
		if err != nil {
			rep.Error = err.Error()
			return
		}
		img := image.NewRGBA(image.Rect(0, 0, W, H))
		copy(img.Pix, b)
		small := image.NewRGBA(image.Rect(0, 0, W/2, H/2))
		for y := 0; y < H/2; y++ {
			for x := 0; x < W/2; x++ {
				small.Set(x, y, img.At(2*x, 2*y))
			}
		}
		var out bytes.Buffer
		_ = png.Encode(&out, small)
		rep.PNG = base64.StdEncoding.EncodeToString(out.Bytes())
	})
	for !done {
		yield()
	}
	if n, ok := dev.(interface{ Description() string }); ok {
		rep.Adapter = n.Description()
	}
	post(rep)
}

func stats(v []float64) (mean, p99 float64) {
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	s := append([]float64(nil), v...)
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	return sum / float64(len(v)), s[len(s)*99/100]
}
