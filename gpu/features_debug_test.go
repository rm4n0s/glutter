//go:build debug_mode

package gpu_test

import (
	"testing"

	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/internal/goid"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
	"github.com/rm4n0s/glutter/internal/gpuhost"
)

// noIndirectDevice is a gpu.Device over a recording device with compute and without indirect draws, so that an
// indirect dispatch reaches its check.
func noIndirectDevice(t *testing.T) *gpu.Device {
	t.Helper()
	app := gpuhost.NewBinding(t, nil)
	fake := fakedevice.New()
	fake.Supported.IndirectDraw = false
	app.Host.Open(fake)
	app.RunPosted()
	d, err := gpu.DeviceOfBinding(app.Binding)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestTheEncodingNeedsTheFeatures: the encoding calls that need a missing feature are programmer errors.
func TestTheEncodingNeedsTheFeatures(t *testing.T) {
	tests := []struct {
		name string
		do   func(t *testing.T) func()
	}{
		{"a compute pass without Compute", func(t *testing.T) func() {
			h := newCompatHarness(t)
			enc := h.d.NewCommandEncoder()
			return func() { enc.BeginComputePass(gpu.ComputePassDesc{}) }
		}},
		{"DrawIndirect without IndirectDraw", func(t *testing.T) func() {
			h := newCompatHarness(t)
			p, buf := compatPass(h)
			return func() { p.DrawIndirect(buf, 0) }
		}},
		{"DrawIndexedIndirect without IndirectDraw", func(t *testing.T) func() {
			h := newCompatHarness(t)
			p, buf := compatPass(h)
			return func() { p.DrawIndexedIndirect(buf, 0) }
		}},
		{"DispatchWorkgroupsIndirect without IndirectDraw", func(t *testing.T) func() {
			d := noIndirectDevice(t)
			buf := must(d.NewBuffer(gpu.BufferDesc{Size: 64, Usage: gpu.BufferUsageStorage}))
			p := d.NewCommandEncoder().BeginComputePass(gpu.ComputePassDesc{})
			return func() { p.DispatchWorkgroupsIndirect(buf, 0) }
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := panicOf(tt.do(t))
			if err == nil {
				t.Fatal("no panic")
			}
			wantTag(t, err, gpu.TagGPUEncodingInvalid, "")
		})
	}
}

// compatPass begins a render pass on a compatibility device and returns it with a vertex buffer.
func compatPass(h *harness) (*gpu.RenderPass, *gpu.Buffer) {
	color := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4}, Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageRenderAttachment}))
	buf := must(h.d.NewBuffer(gpu.BufferDesc{Size: 64, Usage: gpu.BufferUsageVertex}))
	return h.d.NewCommandEncoder().BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.RenderPassColorAttachment{{View: color.View()}}}), buf
}

// TestTheRulesOfACompatibilityDeviceForTheEncoding: rule 2 (one range of mip levels of a texture in a draw), rule
// 5 (a texture is copied only into a read-back buffer) and the copies into an index buffer (only from a buffer of
// copies) of SPEC §27.13 are programmer errors on a compatibility device and nothing on a full one.
func TestTheRulesOfACompatibilityDeviceForTheEncoding(t *testing.T) {
	tests := []struct {
		name  string
		do    func(h *harness) func()
		panic bool
	}{
		{"rule 2: two mip ranges of one texture in a draw", func(h *harness) func() {
			return h.drawWith(func(tex *gpu.Texture) (*gpu.TextureView, *gpu.TextureView) { return tex.View(), tex.LevelView(1) })
		}, true},
		{"rule 2: one mip range twice", func(h *harness) func() {
			return h.drawWith(func(tex *gpu.Texture) (*gpu.TextureView, *gpu.TextureView) { return tex.LevelView(1), tex.LevelView(1) })
		}, false},
		{"rule 5: a copy into a buffer that is not only a read-back buffer", func(h *harness) func() {
			return h.copyInto(gpu.BufferUsageCopySrc | gpu.BufferUsageCopyDst | gpu.BufferUsageUniform)
		}, true},
		{"rule 5: a copy into a read-back buffer", func(h *harness) func() {
			return h.copyInto(gpu.BufferUsageCopySrc | gpu.BufferUsageCopyDst)
		}, false},
		{"a copy into an index buffer from a vertex buffer", func(h *harness) func() {
			return h.copyIntoIndex(gpu.BufferUsageCopySrc | gpu.BufferUsageVertex)
		}, true},
		{"a copy into an index buffer from a buffer of copies", func(h *harness) func() {
			return h.copyIntoIndex(gpu.BufferUsageCopySrc | gpu.BufferUsageCopyDst)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := panicOf(tt.do(newCompatHarness(t)))
			if tt.panic {
				if err == nil {
					t.Fatal("no panic on a compatibility device")
				}
				wantTag(t, err, gpu.TagGPUEncodingInvalid, "")
			} else if err != nil {
				t.Fatalf("a compatibility device panicked: %v", err)
			}
			if err := panicOf(tt.do(newHarness(t))); err != nil {
				t.Errorf("a full device panicked: %v", err)
			}
		})
	}
}

// drawWith returns a draw of glslShader whose textures are the two views of a texture of three mip levels.
func (h *harness) drawWith(views func(*gpu.Texture) (*gpu.TextureView, *gpu.TextureView)) func() {
	m := must(h.d.NewShaderModule(glslShader))
	tex := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4}, MipLevelCount: 3, Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageTextureBinding}))
	a, b := views(tex)
	textures := must(h.texturesOf(m, a, b))
	pipe := must(h.d.NewRenderPipeline(h.pipelineDesc(m, nil)))
	uniform := must(h.d.NewBuffer(gpu.BufferDesc{Size: 256, Usage: gpu.BufferUsageUniform}))
	camera := must(h.d.NewBindGroup(gpu.BindGroupDesc{Layout: pipe.BindGroupLayout(0), Entries: []gpu.BindGroupEntry{{Binding: 0, Buffer: uniform, Size: 64}}}))
	color := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4}, Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageRenderAttachment}))
	vertices := must(h.d.NewBuffer(gpu.BufferDesc{Size: 72, Usage: gpu.BufferUsageVertex}))
	return func() {
		p := h.d.NewCommandEncoder().BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.RenderPassColorAttachment{{View: color.View()}}})
		p.SetPipeline(pipe)
		p.SetBindGroup(0, camera, 0)
		p.SetBindGroup(1, textures)
		p.SetVertexBuffer(0, vertices, 0)
		p.Draw(3, 1, 0, 0)
	}
}

// copyInto returns a copy of a texture into a new buffer of the usage.
func (h *harness) copyInto(usage gpu.BufferUsage) func() {
	tex := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4}, Format: gpu.TextureFormatRGBA8Unorm, Usage: gpu.TextureUsageCopySrc | gpu.TextureUsageTextureBinding}))
	buf := must(h.d.NewBuffer(gpu.BufferDesc{Size: 4 * 256, Usage: usage}))
	return func() {
		h.d.NewCommandEncoder().CopyTextureToBuffer(gpu.TextureCopy{Texture: tex}, gpu.BufferCopy{Buffer: buf, Layout: gpu.DataLayout{BytesPerRow: 256}}, gpu.Extent3D{Width: 4, Height: 4, DepthOrArrayLayers: 1})
	}
}

// copyIntoIndex returns a copy from a new buffer of the usage into an index buffer.
func (h *harness) copyIntoIndex(usage gpu.BufferUsage) func() {
	src := must(h.d.NewBuffer(gpu.BufferDesc{Size: 64, Usage: usage}))
	dst := must(h.d.NewBuffer(gpu.BufferDesc{Size: 64, Usage: gpu.BufferUsageIndex | gpu.BufferUsageCopyDst}))
	return func() { h.d.NewCommandEncoder().CopyBufferToBuffer(src, 0, dst, 0, 64) }
}

// The calls that a frame makes many times (the commands of a pass, the views of a texture, the writes of the queue)
// check the goroutine where telling goroutines apart is cheap (amd64 and arm64), and leave it to BeginRenderPass and
// Submit where it walks the stack (wasm): SPEC §27.2, "Threads".
func TestFrequentCallsCheckTheGoroutineWhereItIsCheap(t *testing.T) {
	h := newHarness(t)
	color := must(h.d.NewTexture(gpu.TextureDesc{Size: gpu.Extent3D{Width: 4, Height: 4}, Format: gpu.TextureFormatRGBA8Unorm,
		Usage: gpu.TextureUsageRenderAttachment | gpu.TextureUsageTextureBinding}))
	buf := must(h.d.NewBuffer(gpu.BufferDesc{Size: 16, Usage: gpu.BufferUsageVertex | gpu.BufferUsageCopyDst}))
	pipe := must(h.d.NewRenderPipeline(h.pipelineDesc(h.module(), nil)))
	pass := h.d.NewCommandEncoder().BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.RenderPassColorAttachment{{View: color.View()}}})
	tests := []struct {
		name string
		call func()
	}{
		{"RenderPass.SetStencilReference", func() { pass.SetStencilReference(1) }},
		{"Texture.View", func() { color.View() }},
		{"Texture.LevelView", func() { color.LevelView(0) }},
		{"Queue.WriteBuffer", func() { h.d.Queue().WriteBuffer(buf, 0, make([]byte, 16)) }},
		{"RenderPipeline.BindGroupLayout", func() { pipe.BindGroupLayout(0) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got error
			done := make(chan struct{})
			go func() {
				defer close(done)
				got = panicOf(tt.call)
			}()
			<-done
			if !goid.TokenIsCheap() {
				if got != nil {
					t.Fatalf("the call on another goroutine panicked where the goroutine is not checked: %v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("the call on another goroutine did not panic")
			}
			wantTag(t, got, gpu.TagGPUWrongThread, "")
		})
	}
}
