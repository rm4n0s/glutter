package gles_test

import (
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpuhost"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/viewport3d"
)

// comparisonGLCalls draws a scene of the 3D comparison (benchmarks/threejs) as the benchmark's app does, on WebGL 2's device over
// the fake GL, for a few frames, and returns the GL calls of the last one by name (without the reads of state).
func comparisonGLCalls(t *testing.T, name string, still bool) map[string]int {
	t.Helper()
	dev, calls := gles.NewCountingGPUDevice(t)
	app := gpuhost.NewBinding(t, dev)
	d, err := gpu.DeviceOfBinding(app.Binding)
	if err != nil {
		t.Fatal(err)
	}
	cmp := scenetest.NewComparison(name, 200, 100)
	const w, h = 200, 100
	tex := func(samples int, f gpu.TextureFormat, u gpu.TextureUsage) *gpu.Texture {
		x, err := d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: w, Height: h, DepthOrArrayLayers: 1}, Format: f, SampleCount: samples, Usage: u})
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	resolve := tex(1, gpu.TextureFormatRGBA8Unorm, gpu.TextureUsageRenderAttachment|gpu.TextureUsageTextureBinding)
	color := tex(4, gpu.TextureFormatRGBA8Unorm, gpu.TextureUsageRenderAttachment)
	depth := tex(4, gpu.TextureFormatDepth24PlusStencil8, gpu.TextureUsageRenderAttachment)
	r := viewport3d.NewRenderer(cmp.Scene, cmp.Camera)
	r.Init(d)
	t.Cleanup(r.Dispose)
	var last map[string]int
	for f := 0; f < 5; f++ {
		if !still {
			cmp.Update(float64(f) * 0.01)
		}
		calls()
		fr := gpu.ViewFrame{Device: d, Encoder: d.NewCommandEncoder(), Color: color, Resolve: resolve, Depth: depth, Width: w, Height: h, DevicePixelRatio: 1, Time: time.Second}
		r.Draw(&fr)
		if err := d.Queue().Submit(fr.Encoder.Finish()); err != nil {
			t.Fatal(err)
		}
		dev.Poll()
		last = calls()
	}
	return last
}

// TestAFrameOfTheComparisonScenesMakesFewGLCalls: a frame of each scene of the 3D comparison makes at most the GL calls that step
// 73.5 reached on WebGL 2's device (112 for one draw before it: the 2D state was put back after each submission), none of them
// for each of 10,000 moving instances (budgets that fail if they grow back).
func TestAFrameOfTheComparisonScenesMakesFewGLCalls(t *testing.T) {
	tests := []struct {
		name   string
		scene  string
		still  bool
		budget int
	}{
		{"10,000 items of one mesh, still", "shared", true, 44},
		{"10,000 items of one mesh", "shared", false, 44},
		{"10,000 moving instances", "moving", false, 47},
		{"a mesh of a million triangles", "terrace", false, 47},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kinds := comparisonGLCalls(t, tt.scene, tt.still)
			var names []string
			total := 0
			for k, n := range kinds {
				names = append(names, k+"="+strconv.Itoa(n))
				total += n
			}
			sort.Strings(names)
			if total > tt.budget {
				t.Errorf("%d calls, budget %d: %s", total, tt.budget, strings.Join(names, " "))
			}
		})
	}
}
