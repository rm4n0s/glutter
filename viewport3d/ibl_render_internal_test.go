package viewport3d

import (
	"strconv"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/gpu"
)

// envCalls makes the environment once on a tester's device (the compatibility device with compat; the render passes forced on
// the full device with force) and returns the calls that the recording device saw, and the writes of the uniform buffer.
func envCalls(t *testing.T, compat, force bool, app func(d *gpu.Device) (*Environment, func())) ([]string, [][]byte) {
	t.Helper()
	ts := gluttertest.New(t, gluttertest.Opts{GPU: true, GPUCompatibility: compat})
	d, err := gpu.DeviceOfBinding(ts.Binding)
	if err != nil {
		t.Fatal(err)
	}
	var env *Environment
	if app != nil {
		var release func()
		env, release = app(d)
		defer release()
	}
	r := NewRenderer(NewScene(), NewCamera())
	r.Init(d)
	r.forceEnvRender = force
	defer r.Dispose()
	rec := ts.GPUDevice()
	rec.Reset()
	fake := rec.Device()
	fake.Writes = nil
	enc := d.NewCommandEncoder()
	if !r.ensureEnvironment(enc, env) {
		t.Fatal("the environment could not be made")
	}
	if err := d.Queue().Submit(enc.Finish()); err != nil {
		t.Fatal(err)
	}
	var uniforms [][]byte
	for _, w := range fake.Writes {
		if len(w.Data) > 2*envParamsStride {
			uniforms = append(uniforms, w.Data)
		}
	}
	return rec.Calls(), uniforms
}

// TestTheEnvironmentIsDrawnByRenderPassesWithoutCompute checks buildEnvironmentRender (step 67.8): on the compatibility device,
// and forced on the full device, the environment is made with no compute call, by six render passes for each level (one for each
// face, a full-screen triangle), each with its own record of the parameters (the size of the level and the face in options.z),
// and the levels are copied into the cubes as the compute passes' are.
func TestTheEnvironmentIsDrawnByRenderPassesWithoutCompute(t *testing.T) {
	appCube := func(d *gpu.Device) (*Environment, func()) {
		cube, err := d.NewTexture(gpu.TextureDesc{Kind: gpu.TextureKindCube, Size: gpu.Extent3D{Width: 8, Height: 8, DepthOrArrayLayers: 6}, MipLevelCount: 4,
			Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageTextureBinding})
		if err != nil {
			t.Fatal(err)
		}
		return NewEnvironment(cube), cube.Release
	}
	var defaultSizes, appSizes []int
	for l := 0; l < skyLevels; l++ {
		defaultSizes = append(defaultSizes, skySize>>l)
	}
	for l := 0; l < specularLevels; l++ {
		appSizes = append(appSizes, specularSize>>l)
	}
	appSizes = append(appSizes, irradianceSize)
	defaultSizes = append(defaultSizes, appSizes...)
	tests := []struct {
		name          string
		compat, force bool
		app           func(d *gpu.Device) (*Environment, func())
		sizes         []int
	}{
		{"the default environment on the compatibility device", true, false, nil, defaultSizes},
		{"the app's cube on the compatibility device", true, false, appCube, appSizes},
		{"the default environment, forced on the full device", false, true, nil, defaultSizes},
		{"the app's cube, forced on the full device", false, true, appCube, appSizes},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls, uniforms := envCalls(t, tt.compat, tt.force, tt.app)
			computeCalls, _ := envCalls(t, false, false, tt.app)
			for _, c := range calls {
				if strings.Contains(c, "Compute") {
					t.Fatalf("a compute call: %s", c)
				}
			}
			passes := countPrefixOf(calls, "BeginRenderPass(")
			if want := 6 * len(tt.sizes); passes != want {
				t.Errorf("%d render passes, want %d (six for each level)", passes, want)
			}
			if n := countPrefixOf(calls, "Draw(vertices=3 instances=1 "); n != passes {
				t.Errorf("%d triangles for %d passes", n, passes)
			}
			var offsets []string
			for _, c := range calls {
				if strings.HasPrefix(c, "SetBindGroup(") {
					offsets = append(offsets, c)
				}
			}
			for i := range offsets {
				if want := "SetBindGroup(group=0 offsets=[" + strconv.Itoa(i*envParamsStride) + "])"; i < passes && offsets[i] != want {
					t.Errorf("pass %d: %s, want %s", i, offsets[i], want)
					break
				}
			}
			if len(uniforms) != 1 {
				t.Fatalf("%d writes of the parameters, want 1", len(uniforms))
			}
			params := uniforms[0]
			if want := 6 * len(tt.sizes) * envParamsStride; len(params) != want {
				t.Fatalf("the parameters are %d bytes, want %d", len(params), want)
			}
			for i, size := range tt.sizes {
				for f := 0; f < 6; f++ {
					off := (i*6 + f) * envParamsStride
					if got := f32(params, off); got != float32(size) {
						t.Errorf("level %d face %d: size %v, want %d", i, f, got, size)
					}
					if got := f32(params, off+24); got != float32(f) {
						t.Errorf("level %d face %d: the face in options.z is %v", i, f, got)
					}
				}
			}
			if got, want := countPrefixOf(calls, "CopyTexture("), countPrefixOf(computeCalls, "CopyTexture("); got != want || got == 0 {
				t.Errorf("%d copies into the cubes, the compute passes make %d", got, want)
			}
		})
	}
}

// countPrefixOf counts the calls that start with the prefix.
func countPrefixOf(calls []string, prefix string) int {
	n := 0
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}
