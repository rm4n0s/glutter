//go:build js && wasm

package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"time"

	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpuhost"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/ui"
)

// viewport3DResult is the result of the mode viewport3d, as the WebGPU page app's (internal/gpu/webgpu/gpuwebtest).
type viewport3DResult struct {
	// Error says what failed before the scenes could be drawn.
	Error string `json:"error"`
	// Scenes are the pictures, one for each case of internal/scenetest, in the order of scenetest.Cases.
	Scenes []viewport3DScene `json:"scenes"`
	// Picks are the picks of internal/scenetest (SPEC §27.8), each with what was wrong with it, or nothing.
	Picks []viewport3DPick `json:"picks"`
	// Bench is the measurement of the million triangles of SPEC §27.10, with the query parameter bench, in place of the
	// scenes and the picks (step 67.11).
	Bench *scenetest.BenchReport `json:"bench,omitempty"`
}

// viewport3DPick is the result of one pick check: its name, what was wrong ("" for nothing) and the error that kept it
// from running.
type viewport3DPick struct {
	Name    string `json:"name"`
	Problem string `json:"problem"`
	Error   string `json:"error"`
}

// viewport3DScene is one picture: the name of the case, a PNG of it in base64, or what failed.
type viewport3DScene struct {
	Name  string `json:"name"`
	PNG   string `json:"png"`
	Error string `json:"error"`
}

// viewport3D draws the scenes of internal/scenetest through package gpu on the GPU device that the renderer opens over
// WebGL 2 (steps 67.7 to 67.9: the PBR scenes take the environment of render passes and the skins in textures), and
// makes the pick checks, for the test to compare with the goldens of viewport3d. The frames of the renderer poll the
// device, so that the reads finish.
func viewport3D() viewport3DResult {
	var res viewport3DResult
	canvas := newCanvas(0, 64, 64)
	defer canvas.Call("remove")
	var first explicit.Device
	r := gles.NewRenderer(gles.RendererOpts{
		Background: ui.NewColor(0), HasBackground: true, GPUDevice: true,
		OnDevice: func(e explicit.DeviceEvent) {
			if e.Kind == explicit.DeviceOpened && first == nil {
				first = e.Device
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
	if err := r.Render(s, nil, size, 1); err != nil {
		res.Error = "the first frame: " + describe(err)
		return res
	}
	if first == nil {
		res.Error = "the renderer opened no GPU device at its first frame"
		return res
	}
	var tb cleanups
	app := gpuhost.NewBinding(&tb, first)
	defer func() {
		for i := len(tb) - 1; i >= 0; i-- {
			tb[i]()
		}
	}()
	d, err := gpu.DeviceOfBinding(app.Binding)
	if err != nil {
		res.Error = "DeviceOfBinding: " + describe(err)
		return res
	}
	if param("bench") != "" {
		scene, cam := scenetest.TerraceScene(scenetest.BenchWidth, scenetest.BenchHeight)
		rep := scenetest.RunBench(d, func() {
			_ = r.Render(s, nil, size, 1) // it polls the device; a failed frame shows as frames that never finish
			app.RunPosted()
		}, scene, cam, 300)
		res.Bench = &rep
		return res
	}
	wait := func(done func() bool) {
		for i := 0; i < 600; i++ {
			if err := r.Render(s, nil, size, 1); err != nil {
				return
			}
			app.RunPosted()
			if done() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	for _, c := range scenetest.Cases() {
		scene := viewport3DScene{Name: c.Name}
		img, err := scenetest.Render(d, wait, c)
		if err != nil {
			scene.Error = describe(err)
		} else {
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				scene.Error = err.Error()
			} else {
				scene.PNG = base64.StdEncoding.EncodeToString(buf.Bytes())
			}
		}
		res.Scenes = append(res.Scenes, scene)
	}
	for _, c := range scenetest.PickChecks() {
		pick := viewport3DPick{Name: c.Name}
		problem, err := scenetest.RunPickCheck(d, wait, c)
		if err != nil {
			pick.Error = describe(err)
		}
		pick.Problem = problem
		res.Picks = append(res.Picks, pick)
	}
	return res
}
