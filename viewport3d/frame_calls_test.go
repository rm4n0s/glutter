package viewport3d_test

import (
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
	"github.com/rm4n0s/glutter/internal/gpuhost"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/viewport3d"
)

// comparisonCalls draws a scene of the 3D comparison as the benchmark's app does (a Renderer into textures of its own, on the
// device of a binding: here the fake one with the features of the browsers' devices, a compatibility one for WebGL 2) for a few
// frames, and returns the calls of the last one and the bytes it wrote into buffers.
func comparisonCalls(t *testing.T, name string, still, compat bool) ([]fakedevice.Call, int) {
	t.Helper()
	cmp := scenetest.NewComparison(name, 200, 100)
	fake := fakedevice.New()
	if compat {
		fake = fakedevice.NewCompatibility()
	}
	fake.Supported.OrderedWrites, fake.Supported.LastingBindGroups = true, true // as the devices of WebGPU and WebGL 2
	app := gpuhost.NewBinding(t, fake)
	d, err := gpu.DeviceOfBinding(app.Binding)
	if err != nil {
		t.Fatal(err)
	}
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
	for f := 0; f < 5; f++ {
		if !still {
			cmp.Update(float64(f) * 0.01)
		}
		fake.Reset()
		fr := gpu.ViewFrame{Device: d, Encoder: d.NewCommandEncoder(), Color: color, Resolve: resolve, Depth: depth, Width: w, Height: h, DevicePixelRatio: 1, Time: time.Second}
		r.Draw(&fr)
		if err := d.Queue().Submit(fr.Encoder.Finish()); err != nil {
			t.Fatal(err)
		}
	}
	calls := fake.Calls()
	bytes := 0
	for _, c := range calls {
		if c.Op == "WriteBuffer" {
			if _, b, ok := strings.Cut(c.Args, "bytes="); ok {
				n, _ := strconv.Atoi(b)
				bytes += n
			}
		}
	}
	return calls, bytes
}

// TestAFrameOfTheComparisonScenesMakesFewDeviceCalls: a frame of each scene of the 3D comparison makes at most the device calls
// that step 73.5 reached (on the devices of the browsers: writes in order, bind groups that last), and a frame of 10,000 moving
// instances makes no call for each of them: it uploads their matrices in one write (budgets that fail if they grow back).
func TestAFrameOfTheComparisonScenesMakesFewDeviceCalls(t *testing.T) {
	tests := []struct {
		name  string
		scene string
		still bool
		// calls is the budget of the frame's calls, writes of its buffer writes and bytes of the bytes they write.
		calls, writes, bytes int
	}{
		{"10,000 items of one mesh, still", "shared", true, 17, 1, 1024},
		{"10,000 items of one mesh", "shared", false, 17, 1, 1024},
		{"10,000 items of their own meshes", "separate", false, 17, 1, 1024},
		{"10,000 moving instances", "moving", false, 19, 2, 1536 + 10000*64},
		{"a mesh of a million triangles", "terrace", false, 16, 2, 1120},
	}
	for _, tt := range tests {
		for _, compat := range []bool{false, true} {
			t.Run(tt.name+map[bool]string{false: "", true: ", WebGL 2"}[compat], func(t *testing.T) {
				calls, bytes := comparisonCalls(t, tt.scene, tt.still, compat)
				kinds := map[string]int{}
				for _, c := range calls {
					kinds[c.Op]++
				}
				var names []string
				for k, n := range kinds {
					names = append(names, k+"="+strconv.Itoa(n))
				}
				sort.Strings(names)
				if len(calls) > tt.calls || kinds["WriteBuffer"] > tt.writes || bytes > tt.bytes || kinds["NewBindGroup"] > 0 {
					t.Errorf("%d calls (budget %d), %d writes (%d) of %d bytes (%d): %s", len(calls), tt.calls, kinds["WriteBuffer"], tt.writes,
						bytes, tt.bytes, strings.Join(names, " "))
				}
			})
		}
	}
}
