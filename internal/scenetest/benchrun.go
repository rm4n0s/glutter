package scenetest

import (
	"time"

	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/viewport3d"
)

// BenchWidth and BenchHeight are the size of the frames of the benchmarks of SPEC §27.10 (with 4x multisampling).
const (
	BenchWidth  = 1920
	BenchHeight = 1080
)

// BenchReport is what RunBench measured.
type BenchReport struct {
	// Frames is the number of frames measured, Draws the draws of one of them.
	Frames int `json:"frames"`
	Draws  int `json:"draws"`
	// FPS is the frames a second, with at most two frames in flight, so that the GPU's time is in it.
	FPS float64 `json:"fps"`
	// CPUMs is the time of a frame on the calling goroutine in milliseconds: Draw, Finish and Submit. In a browser it is
	// the wall time of the main thread, which runs nothing else meanwhile.
	CPUMs float64 `json:"cpuMs"`
	// Error says what failed; the numbers are then not set.
	Error string `json:"error"`
}

// RunBench draws frames frames of the scene at BenchWidth x BenchHeight with 4x multisampling into textures of its own, as the
// display benchmarks of viewport3d do, and measures them (step 67.11: the million triangles in the browsers). poll hands over
// what the device finished (the page apps' frames of their renderer and their posted functions); between two polls the loop
// sleeps a millisecond, which gives a browser its event loop. The first three frames, which make the pipelines, the buffers and
// the edges, are not measured.
func RunBench(d *gpu.Device, poll func(), scene *viewport3d.Scene, cam *viewport3d.Camera, frames int) BenchReport {
	size := gpu.Extent3D{Width: BenchWidth, Height: BenchHeight, DepthOrArrayLayers: 1}
	resolve, err := d.NewTexture(gpu.TextureDesc{Label: "bench resolve", Size: size, Format: gpu.TextureFormatRGBA8Unorm,
		Usage: gpu.TextureUsageRenderAttachment | gpu.TextureUsageTextureBinding})
	if err != nil {
		return BenchReport{Error: err.Error()}
	}
	defer resolve.Release()
	color, err := d.NewTexture(gpu.TextureDesc{Label: "bench color", Size: size, Format: gpu.TextureFormatRGBA8Unorm, SampleCount: 4,
		Usage: gpu.TextureUsageRenderAttachment})
	if err != nil {
		return BenchReport{Error: err.Error()}
	}
	defer color.Release()
	depth, err := d.NewTexture(gpu.TextureDesc{Label: "bench depth", Size: size, Format: gpu.TextureFormatDepth24PlusStencil8, SampleCount: 4,
		Usage: gpu.TextureUsageRenderAttachment})
	if err != nil {
		return BenchReport{Error: err.Error()}
	}
	defer depth.Release()
	r := viewport3d.NewRenderer(scene, cam)
	r.Init(d)
	defer r.Dispose()
	inFlight := 0
	frame := func() (time.Duration, error) {
		start := time.Now()
		f := gpu.ViewFrame{Device: d, Encoder: d.NewCommandEncoder(), Color: color, Resolve: resolve, Depth: depth, Width: BenchWidth,
			Height: BenchHeight, DevicePixelRatio: 1, Time: time.Second}
		r.Draw(&f)
		if err := d.Queue().Submit(f.Encoder.Finish()); err != nil {
			return 0, err
		}
		spent := time.Since(start)
		inFlight++
		d.Queue().OnSubmittedWorkDone(func() { inFlight-- })
		return spent, nil
	}
	wait := func(limit int) bool {
		for i := 0; inFlight > limit && i < 60000; i++ {
			poll()
			if inFlight > limit {
				time.Sleep(time.Millisecond)
			}
		}
		return inFlight <= limit
	}
	for i := 0; i < 3; i++ {
		if _, err := frame(); err != nil {
			return BenchReport{Error: err.Error()}
		}
		if !wait(0) {
			return BenchReport{Error: "the GPU did not finish the first frames"}
		}
	}
	rep := BenchReport{Frames: frames, Draws: r.Stats().Draws}
	if rep.Draws == 0 {
		return BenchReport{Error: "the frame drew nothing"}
	}
	var cpu time.Duration
	start := time.Now()
	for i := 0; i < frames; i++ {
		if !wait(1) {
			return BenchReport{Error: "the GPU did not finish its frames"}
		}
		spent, err := frame()
		if err != nil {
			return BenchReport{Error: err.Error()}
		}
		cpu += spent
	}
	if !wait(0) {
		return BenchReport{Error: "the GPU did not finish its frames"}
	}
	elapsed := time.Since(start)
	rep.FPS = float64(frames) / elapsed.Seconds()
	rep.CPUMs = float64(cpu) / float64(frames) / 1e6
	return rep
}
