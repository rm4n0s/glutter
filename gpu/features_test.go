package gpu_test

import (
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/gpu"
)

// glslShader is the test shader with the GLSL that a compatibility device needs (the recording device compiles
// nothing, so any text does), and a second texture for the rule of the mip ranges.
var glslShader = &gpu.Shader{Name: "glsl", Entries: []gpu.EntryPoint{
	{Name: "vs", Stage: gpu.ShaderStageVertex, GLSL: "#version 300 es\n", Inputs: testShader.Entries[0].Inputs, Bindings: testShader.Entries[0].Bindings},
	{Name: "fs", Stage: gpu.ShaderStageFragment, GLSL: "#version 300 es\n", Bindings: []gpu.ShaderBinding{
		{Name: "tex", Group: 1, Binding: 0, Kind: gpu.BindingSampledTexture},
		{Name: "samp", Group: 1, Binding: 1, Kind: gpu.BindingSampler},
		{Name: "tex2", Group: 1, Binding: 2, Kind: gpu.BindingSampledTexture},
	}},
	{Name: "fs_storage", Stage: gpu.ShaderStageFragment, GLSLUnsupported: "storage buffer"},
	testShader.Entries[2],
}}

// newCompatHarness is a harness whose recording device is a compatibility device (Opts.GPUCompatibility).
func newCompatHarness(t *testing.T) *harness {
	t.Helper()
	return finishHarness(t, gluttertest.New(t, gluttertest.Opts{GPU: true, GPUCompatibility: true}))
}

func TestTheFeaturesOfTheDevices(t *testing.T) {
	tests := []struct {
		name   string
		h      func(t *testing.T) *harness
		full   bool
		limits gpu.Limits
	}{
		{"a full device", newHarness, true, gpu.Limits{MaxUniformBufferBindingSize: 64 << 10, MaxTextureDimension2D: 8192, MaxStorageBuffersPerShaderStage: 8}},
		{"a compatibility device", newCompatHarness, false, gpu.Limits{MaxUniformBufferBindingSize: 16384, MaxTextureDimension2D: 2048}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := tt.h(t)
			f := h.d.Features()
			if f.Compute != tt.full || f.StorageBuffers != tt.full || f.IndirectDraw != tt.full || f.IndependentBlend != tt.full || f.Compatibility == tt.full {
				t.Errorf("features = %+v", f)
			}
			l := h.d.Limits()
			if l.MaxUniformBufferBindingSize != tt.limits.MaxUniformBufferBindingSize || l.MaxTextureDimension2D != tt.limits.MaxTextureDimension2D ||
				l.MaxStorageBuffersPerShaderStage != tt.limits.MaxStorageBuffersPerShaderStage || l.MaxTextureArrayLayers != 256 {
				t.Errorf("limits = %+v", l)
			}
			if !tt.full && (l.MaxStorageTexturesPerShaderStage != 0 || l.MaxComputeInvocationsPerWorkgroup != 0 || l.MaxComputeWorkgroupsPerDimension != 0) {
				t.Errorf("a compatibility device has storage or compute limits: %+v", l)
			}
			// A device that is lost and opened again is of the same kind.
			h.rec.Lose()
			h.ts.Pump()
			d, err := gpu.DeviceOfBinding(h.ts.Binding)
			if err != nil {
				t.Fatal(err)
			}
			if d.Features().Compatibility == tt.full {
				t.Errorf("after a loss: features = %+v", d.Features())
			}
		})
	}
}

func TestGPUFeatureUnavailable(t *testing.T) {
	blend := gpu.BlendState{Enabled: true, SrcFactor: gpu.BlendFactorSrcAlpha, DstFactor: gpu.BlendFactorOneMinusSrcAlpha}
	twoTargets := func(second gpu.ColorTargetState) func(*gpu.RenderPipelineDesc) {
		return func(p *gpu.RenderPipelineDesc) {
			p.Fragment.Targets = []gpu.ColorTargetState{{Format: gpu.TextureFormatRGBA8Unorm}, second}
		}
	}
	tests := []struct {
		name    string
		do      func(h *harness, m *gpu.ShaderModule) error
		feature string
		route   string
		reason  string
	}{
		{"a compute pipeline", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewComputePipeline(gpu.ComputePipelineDesc{Label: "p", Module: m, EntryPoint: "cs"})
			return err
		}, "compute", "Device.NewComputePipeline.GPUFeatureUnavailable", ""},
		{"a storage buffer", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewBuffer(gpu.BufferDesc{Label: "p", Size: 64, Usage: gpu.BufferUsageStorage | gpu.BufferUsageCopyDst})
			return err
		}, "storage-buffers", "Device.NewBuffer->Device.validateBuffer.GPUFeatureUnavailable", ""},
		{"an indirect buffer", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewBuffer(gpu.BufferDesc{Label: "p", Size: 64, Usage: gpu.BufferUsageIndirect})
			return err
		}, "indirect-draw", "Device.NewBuffer->Device.validateBuffer.GPUFeatureUnavailable", ""},
		{"a storage texture", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewTexture(gpu.TextureDesc{Label: "p", Size: gpu.Extent3D{Width: 4, Height: 4}, Format: gpu.TextureFormatRGBA8Unorm,
				Usage: gpu.TextureUsageStorageBinding | gpu.TextureUsageTextureBinding})
			return err
		}, "compute", "Device.NewTexture->Device.validateTexture.GPUFeatureUnavailable", ""},
		{"targets with different blends", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewRenderPipeline(h.pipelineDesc(m, twoTargets(gpu.ColorTargetState{Format: gpu.TextureFormatRGBA8Unorm, Blend: blend})))
			return err
		}, "independent-blend", "Device.NewRenderPipeline.GPUFeatureUnavailable", ""},
		{"targets with different write masks", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewRenderPipeline(h.pipelineDesc(m, twoTargets(gpu.ColorTargetState{Format: gpu.TextureFormatRGBA8Unorm, WriteMask: gpu.ColorWriteMaskRed})))
			return err
		}, "independent-blend", "Device.NewRenderPipeline.GPUFeatureUnavailable", ""},
		{"an entry point without GLSL", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewRenderPipeline(h.pipelineDesc(m, func(p *gpu.RenderPipelineDesc) { p.Fragment.EntryPoint = "fs_storage" }))
			return err
		}, "glsl", "Device.NewRenderPipeline.GPUFeatureUnavailable", "storage buffer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("on a compatibility device", func(t *testing.T) {
				h := newCompatHarness(t)
				err := tt.do(h, must(h.d.NewShaderModule(glslShader)))
				wantTag(t, err, gpu.TagGPUFeatureUnavailable, tt.route)
				appErr, _ := errors.FromError(err)
				if appErr.Metadata["feature"] != tt.feature || appErr.Metadata["label"] != "p" {
					t.Errorf("metadata = %v, want feature %q and label p", appErr.Metadata, tt.feature)
				}
				if tt.reason != "" && appErr.Metadata["reason"] != tt.reason {
					t.Errorf("reason = %v, want %q", appErr.Metadata["reason"], tt.reason)
				}
			})
			t.Run("on a full device", func(t *testing.T) {
				h := newHarness(t)
				if err := tt.do(h, must(h.d.NewShaderModule(glslShader))); err != nil {
					t.Errorf("err = %v", err)
				}
			})
		})
	}
}

// TestTargetsThatActAlikeNeedNoIndependentBlend: targets that differ only in the factors of a blend that is off, and
// in a write mask of every channel written as 0 or as the four channels, act alike, so a device without IndependentBlend makes the pipeline.
func TestTargetsThatActAlikeNeedNoIndependentBlend(t *testing.T) {
	h := newCompatHarness(t)
	m := must(h.d.NewShaderModule(glslShader))
	_, err := h.d.NewRenderPipeline(h.pipelineDesc(m, func(p *gpu.RenderPipelineDesc) {
		p.Fragment.Targets = []gpu.ColorTargetState{{Format: gpu.TextureFormatRGBA8Unorm},
			{Format: gpu.TextureFormatRGBA8Unorm, Blend: gpu.BlendState{SrcFactor: gpu.BlendFactorSrcAlpha},
				WriteMask: gpu.ColorWriteMaskRed | gpu.ColorWriteMaskGreen | gpu.ColorWriteMaskBlue | gpu.ColorWriteMaskAlpha}}
	}))
	if err != nil {
		t.Errorf("err = %v", err)
	}
}

// TestTheRulesOfACompatibilityDeviceForBindGroups: rule 1 (a shader reads every layer of a texture) and rule 3 (a
// multisampled texture is never read by a shader) of SPEC §27.13.
func TestTheRulesOfACompatibilityDeviceForBindGroups(t *testing.T) {
	tests := []struct {
		name   string
		do     func(h *harness, m *gpu.ShaderModule) error
		compat string // the route on a compatibility device
		full   string // the route on a full device; "" for none
	}{
		{"rule 1: a layer of an array", func(h *harness, m *gpu.ShaderModule) error {
			arr := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4, DepthOrArrayLayers: 2}, Kind: gpu.TextureKind2DArray,
				Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageTextureBinding}))
			_, err := h.textures(m, arr.LayerView(0, 1))
			return err
		}, "Device.NewBindGroup.GPUInvalidDescriptor", ""},
		{"rule 1: a face of a cube", func(h *harness, m *gpu.ShaderModule) error {
			cube := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4, DepthOrArrayLayers: 6}, Kind: gpu.TextureKindCube,
				Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageTextureBinding}))
			_, err := h.textures(m, cube.LayerView(0, 3))
			return err
		}, "Device.NewBindGroup.GPUInvalidDescriptor", ""},
		{"rule 1: a mip level is fine", func(h *harness, m *gpu.ShaderModule) error {
			tex := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4}, MipLevelCount: 3,
				Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageTextureBinding}))
			_, err := h.textures(m, tex.LevelView(1))
			return err
		}, "", ""},
		{"rule 3: a multisampled texture that a shader reads", func(h *harness, m *gpu.ShaderModule) error {
			_, err := h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4}, SampleCount: 4,
				Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageRenderAttachment | gpu.TextureUsageTextureBinding})
			return err
		}, "Device.NewTexture->Device.validateTexture.GPUInvalidDescriptor", "Device.NewTexture->Device.validateTexture.GPUInvalidDescriptor"},
	}
	check := func(t *testing.T, err error, route string, rule bool) {
		t.Helper()
		if route == "" {
			if err != nil {
				t.Errorf("err = %v", err)
			}
			return
		}
		wantTag(t, err, gpu.TagGPUInvalidDescriptor, route)
		if appErr, _ := errors.FromError(err); rule && appErr.Metadata["rule"] != 1 {
			t.Errorf("metadata = %v, want rule 1", appErr.Metadata)
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule1 := tt.compat == "Device.NewBindGroup.GPUInvalidDescriptor"
			h := newCompatHarness(t)
			check(t, tt.do(h, must(h.d.NewShaderModule(glslShader))), tt.compat, rule1)
			h = newHarness(t)
			check(t, tt.do(h, must(h.d.NewShaderModule(glslShader))), tt.full, false)
		})
	}
}

// textures makes the bind group of group 1 of glslShader's pipeline, with the view for both textures.
func (h *harness) textures(m *gpu.ShaderModule, v *gpu.TextureView) (*gpu.BindGroup, error) {
	return h.texturesOf(m, v, v)
}

// texturesOf makes the bind group of group 1 of glslShader's pipeline: tex, a sampler, tex2.
func (h *harness) texturesOf(m *gpu.ShaderModule, tex, tex2 *gpu.TextureView) (*gpu.BindGroup, error) {
	p := must(h.d.NewRenderPipeline(h.pipelineDesc(m, nil)))
	smp := must(h.d.NewSampler(gpu.SamplerDesc{}))
	return h.d.NewBindGroup(gpu.BindGroupDesc{Layout: p.BindGroupLayout(1), Entries: []gpu.BindGroupEntry{
		{Binding: 0, TextureView: tex}, {Binding: 1, Sampler: smp}, {Binding: 2, TextureView: tex2}}})
}
