package gles

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/leaktest"
)

// testShader is a shader for the tests of the device's pipelines: a uniform buffer that both stages read
// (group 0, binding 0), a texture read with a sampler (group 1, bindings 0 and 1), a uint texture read with
// textureLoad (group 1, binding 2), and a vertex entry that reads instance_index. The fake GL compiles any
// text.
var testShader = &explicit.Shader{Name: "test", Entries: []explicit.EntryPoint{
	{Name: "vs", Stage: explicit.ShaderStageVertex, GLSL: "vertex", Bindings: []explicit.ShaderBinding{
		{Name: "u", Group: 0, Binding: 0, Kind: explicit.BindingUniformBuffer, GLName: "U_block_0Vertex"},
	}},
	{Name: "vs_instance", Stage: explicit.ShaderStageVertex, GLSL: "vertex", ReadsInstanceIndex: true},
	{Name: "fs", Stage: explicit.ShaderStageFragment, GLSL: "fragment", Bindings: []explicit.ShaderBinding{
		{Name: "u", Group: 0, Binding: 0, Kind: explicit.BindingUniformBuffer, GLName: "U_block_0Fragment"},
		{Name: "tex", Group: 1, Binding: 0, Kind: explicit.BindingSampledTexture, GLName: "_group_1_binding_0_fs", GLSampler: &explicit.BindingRef{Group: 1, Binding: 1}},
		{Name: "smp", Group: 1, Binding: 1, Kind: explicit.BindingSampler},
		{Name: "ids", Group: 1, Binding: 2, Kind: explicit.BindingSampledTexture, Sample: explicit.SampleTypeUint, GLName: "_group_1_binding_2_fs"},
	}},
	{Name: "fs_plain", Stage: explicit.ShaderStageFragment, GLSL: "fragment"},
	{Name: "fs_storage", Stage: explicit.ShaderStageFragment, GLSLUnsupported: "storage buffer"},
}}

// vertexLayouts are a buffer of vertices and a buffer of instances.
var vertexLayouts = []explicit.VertexBufferLayout{
	{Stride: 16, Attributes: []explicit.VertexAttribute{{Location: 0, Format: explicit.VertexFloat32x3}, {Location: 1, Format: explicit.VertexUnorm8x4, Offset: 12}}},
	{Stride: 8, PerInstance: true, Attributes: []explicit.VertexAttribute{{Location: 2, Format: explicit.VertexUint32x2}}},
}

// mustPipeline makes a pipeline or fails the test.
func mustPipeline(t testing.TB, d *GPUDevice, desc explicit.PipelineDesc) *gpuPipeline {
	t.Helper()
	if desc.Shader == nil {
		desc.Shader = testShader
	}
	if desc.VertexEntry == "" {
		desc.VertexEntry, desc.FragmentEntry = "vs", "fs"
	}
	p, err := d.NewPipeline(desc)
	if err != nil {
		t.Fatal(err)
	}
	return p.(*gpuPipeline)
}

// mustTexture makes a texture or fails the test.
func mustTexture(t testing.TB, d *GPUDevice, desc explicit.TextureDesc) *gpuTexture {
	t.Helper()
	tex, err := d.NewTexture(desc)
	if err != nil {
		t.Fatal(err)
	}
	return tex.(*gpuTexture)
}

// mustBuffer makes a buffer or fails the test.
func mustBuffer(t testing.TB, d *GPUDevice, size int, usage explicit.BufferUsage) *gpuBuffer {
	t.Helper()
	b, err := d.NewBuffer(size, usage)
	if err != nil {
		t.Fatal(err)
	}
	return b.(*gpuBuffer)
}

// mustBegin begins an encoder or fails the test.
func mustBegin(t testing.TB, d *GPUDevice) explicit.Encoder {
	t.Helper()
	enc, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

// rgbaTarget is the description of a render target of 8 × 8 RGBA8 pixels.
var rgbaTarget = explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureRenderTarget | explicit.TextureSampled}

// callsAfter returns the calls of the fake from the n-th on, without getError and getInteger.
func callsAfter(g *fakeGL, n int) []string {
	return callsOf(&fakeGL{log: g.log[n:]})
}

// has reports whether the calls have one that starts with each prefix, in this order.
func has(calls []string, prefixes ...string) bool {
	i := 0
	for _, c := range calls {
		if i < len(prefixes) && strings.HasPrefix(c, prefixes[i]) {
			i++
		}
	}
	return i == len(prefixes)
}

func TestTheGPUDeviceMapsThePipelineState(t *testing.T) {
	topologies := map[explicit.PrimitiveTopology]uint32{
		explicit.TopologyTriangleList: glTriangles, explicit.TopologyTriangleStrip: glTriangleStrip, explicit.TopologyLineList: glLines,
		explicit.TopologyLineStrip: glLineStrip, explicit.TopologyPointList: glPoints,
	}
	for in, want := range topologies {
		if got := topology(in); got != want {
			t.Errorf("topology(%d) = 0x%x, want 0x%x", in, got, want)
		}
	}
	compares := map[explicit.CompareFunc]uint32{
		explicit.CompareUnspecified: glAlways, explicit.CompareNever: glNever, explicit.CompareLess: glLess, explicit.CompareEqual: glEqual,
		explicit.CompareLessEqual: glLequal, explicit.CompareGreater: glGreater, explicit.CompareNotEqual: glNotequal,
		explicit.CompareGreaterEqual: glGequal, explicit.CompareAlways: glAlways,
	}
	for in, want := range compares {
		if got := compareFunc(in); got != want {
			t.Errorf("compareFunc(%d) = 0x%x, want 0x%x", in, got, want)
		}
	}
	ops := map[explicit.StencilOp]uint32{
		explicit.StencilKeep: glKeep, explicit.StencilZero: glZero, explicit.StencilReplace: glReplace, explicit.StencilInvert: glInvert,
		explicit.StencilIncrementClamp: glIncr, explicit.StencilDecrementClamp: glDecr, explicit.StencilIncrementWrap: glIncrWrap,
		explicit.StencilDecrementWrap: glDecrWrap,
	}
	for in, want := range ops {
		if got := stencilOp(in); got != want {
			t.Errorf("stencilOp(%d) = 0x%x, want 0x%x", in, got, want)
		}
	}
	factors := map[explicit.BlendFactor]uint32{
		explicit.BlendFactorUnspecified: glOne, explicit.BlendZero: glZero, explicit.BlendOne: glOne, explicit.BlendSrcAlpha: glSrcAlpha,
		explicit.BlendOneMinusSrcAlpha: glOneMinusSrcAlpha, explicit.BlendDstAlpha: glDstAlpha, explicit.BlendOneMinusDstAlpha: glOneMinusDstAlpha,
	}
	for in, want := range factors {
		if got := blendFactor(in); got != want {
			t.Errorf("blendFactor(%d) = 0x%x, want 0x%x", in, got, want)
		}
	}
}

func TestThePipelineStateMakesItsGLCalls(t *testing.T) {
	rgba := explicit.TextureFormatRGBA8Unorm
	tests := []struct {
		name string
		desc explicit.PipelineDesc
		want []string
	}{
		{"the defaults: no culling, counter-clockwise is GL's clockwise, no depth, no blend",
			explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}}},
			[]string{"disable2884", "frontFace2304", "disable2929", "depthFunc513", "depthMasktrue", "disable32823", "disable2960",
				"stencilFuncSeparate1028 519 0 4294967295", "stencilFuncSeparate1029 519 0 4294967295",
				"stencilOpSeparate1028 7680 7680 7680", "stencilOpSeparate1029 7680 7680 7680", "stencilMask4294967295",
				"disable3042", "colorMasktrue true true true"}},
		{"back culling with clockwise in front: GL's counter-clockwise",
			explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}}, CullMode: explicit.CullBack, FrontFace: explicit.FrontFaceCW},
			[]string{"enable2884", "cullFace1029", "frontFace2305"}},
		{"front culling", explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}}, CullMode: explicit.CullFront},
			[]string{"enable2884", "cullFace1028"}},
		{"a depth test that writes, with a bias",
			explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}},
				DepthStencil: explicit.DepthStencilState{Format: explicit.TextureFormatDepth32Float, DepthWrite: true, DepthCompare: explicit.CompareGreaterEqual, DepthBias: 2, DepthBiasSlopeScale: 1.5}},
			[]string{"enable2929", "depthFunc518", "depthMasktrue", "enable32823", "polygonOffset1.5 2"}},
		{"a depth test that does not write",
			explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}},
				DepthStencil: explicit.DepthStencilState{Format: explicit.TextureFormatDepth32Float, DepthCompare: explicit.CompareLess}},
			[]string{"enable2929", "depthFunc513", "depthMaskfalse"}},
		{"a stencil that marks and one that tests, with masks",
			explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}},
				DepthStencil: explicit.DepthStencilState{Format: explicit.TextureFormatDepth24PlusStencil8, StencilReadMask: 0x0F, StencilWriteMask: 0xF0,
					StencilFront: explicit.StencilFaceState{Compare: explicit.CompareAlways, PassOp: explicit.StencilReplace},
					StencilBack:  explicit.StencilFaceState{Compare: explicit.CompareEqual, FailOp: explicit.StencilIncrementWrap, DepthFailOp: explicit.StencilInvert}}},
			[]string{"enable2960", "stencilFuncSeparate1028 519 0 15", "stencilFuncSeparate1029 514 0 15",
				"stencilOpSeparate1028 7680 7680 7681", "stencilOpSeparate1029 34055 5386 7680", "stencilMask240"}},
		{"a blend",
			explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba, WriteMask: explicit.ColorWriteRed | explicit.ColorWriteAlpha,
				Blend: explicit.BlendState{Enabled: true, SrcFactor: explicit.BlendSrcAlpha, DstFactor: explicit.BlendOneMinusSrcAlpha}}}},
			[]string{"enable3042", "blendFuncSeparate770 771 770 771", "blendEquation32774", "colorMasktrue false false true"}},
		{"no blend for an integer target",
			explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: explicit.TextureFormatR32Uint,
				Blend: explicit.BlendState{Enabled: true, SrcFactor: explicit.BlendOne, DstFactor: explicit.BlendOne}}}},
			[]string{"disable3042"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeGL{}
			d := newTestGPUDevice(t, g)
			fixed := fixedOf(tt.desc)
			d.st.forget()
			n := len(g.log)
			d.setFixed(&fixed)
			calls := callsAfter(g, n)
			if !has(calls, tt.want...) {
				t.Errorf("calls\n%s\nwant in this order\n%s", strings.Join(calls, "\n"), strings.Join(tt.want, "\n"))
			}
			n = len(g.log)
			d.setFixed(&fixed)
			if again := callsAfter(g, n); len(again) != 0 {
				t.Errorf("the same state again made the calls %v", again)
			}
		})
	}
}

func TestTargetsThatDifferUseTheIndexedCalls(t *testing.T) {
	g := &fakeGL{extensionList: []string{extDrawBuffersIndexed}}
	d := newTestGPUDevice(t, g)
	rgba := explicit.TextureFormatRGBA8Unorm
	blend := explicit.BlendState{Enabled: true, SrcFactor: explicit.BlendSrcAlpha, DstFactor: explicit.BlendOneMinusSrcAlpha}
	fixed := fixedOf(explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}, {Format: rgba, Blend: blend}, {Format: explicit.TextureFormatR32Uint, WriteMask: explicit.ColorWriteRed}}})
	if !fixed.independent() {
		t.Fatal("targets that differ are not independent")
	}
	d.st.forget()
	n := len(g.log)
	d.setFixed(&fixed)
	want := []string{"disablei3042 0", "colorMaski0 true true true true", "enablei3042 1", "blendFuncSeparatei1 770 771 770 771",
		"blendEquationSeparatei1 32774 32774", "colorMaski1 true true true true", "disablei3042 2", "colorMaski2 true false false false"}
	if calls := callsAfter(g, n); !has(calls, want...) {
		t.Errorf("calls\n%s\nwant\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	// Then targets that agree: one call for every draw buffer.
	same := fixedOf(explicit.PipelineDesc{ColorTargets: []explicit.ColorTargetState{{Format: rgba}}})
	n = len(g.log)
	d.setFixed(&same)
	if calls := callsAfter(g, n); !has(calls, "disable3042", "colorMasktrue true true true") {
		t.Errorf("calls after the indexed ones: %v", calls)
	}
	if _, err := newTestGPUDevice(t, nil).NewPipeline(explicit.PipelineDesc{Shader: testShader, VertexEntry: "vs", FragmentEntry: "fs",
		ColorTargets: []explicit.ColorTargetState{{Format: rgba}, {Format: rgba, Blend: blend}}}); err == nil {
		t.Error("targets that differ were made without OES_draw_buffers_indexed")
	}
}

func TestTheLinkBindsTheBlocksAndTheUnits(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	p := mustPipeline(t, d, explicit.PipelineDesc{})
	calls := callsOf(g)
	want := []string{"createShader", "shaderSource", "compileShader", "createShader", "shaderSource", "compileShader", "createProgram",
		"linkProgram", fmt.Sprintf("useProgram%d", p.prog.id)}
	if !has(calls, want...) {
		t.Fatalf("calls\n%s\nwant\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	var blocks, units []string
	for _, c := range calls {
		switch {
		case strings.HasPrefix(c, "uniformBlockBinding"):
			blocks = append(blocks, c)
		case strings.HasPrefix(c, "uniform1i"):
			units = append(units, c)
		}
	}
	id := p.prog.id
	vLoc, fLoc := g.locs[fmt.Sprintf("%d/block:U_block_0Vertex", id)], g.locs[fmt.Sprintf("%d/block:U_block_0Fragment", id)]
	wantBlocks := []string{fmt.Sprintf("uniformBlockBinding%d %d 0", id, vLoc), fmt.Sprintf("uniformBlockBinding%d %d 0", id, fLoc)}
	if !slices.Equal(blocks, wantBlocks) {
		t.Errorf("block bindings %v, want %v: the buffer that both stages read has point 0 in both", blocks, wantBlocks)
	}
	texLoc, idsLoc := g.locs[fmt.Sprintf("%d/_group_1_binding_0_fs", id)], g.locs[fmt.Sprintf("%d/_group_1_binding_2_fs", id)]
	wantUnits := []string{fmt.Sprintf("uniform1i%d 0", texLoc), fmt.Sprintf("uniform1i%d 1", idsLoc)}
	if !slices.Equal(units, wantUnits) {
		t.Errorf("sampler units %v, want %v", units, wantUnits)
	}
	if len(p.prog.units) != 2 || *p.prog.units[0].sampler != (explicit.BindingRef{Group: 1, Binding: 1}) || p.prog.units[1].sampler != nil {
		t.Errorf("units = %+v, want the texture with the sampler (1,1) and the uint texture with none", p.prog.units)
	}
	if p.prog.firstInstance != -1 {
		t.Errorf("firstInstance = %d for an entry that does not read instance_index", p.prog.firstInstance)
	}
	// A second pipeline of the same entries shares the program; the last one deletes it.
	q := mustPipeline(t, d, explicit.PipelineDesc{CullMode: explicit.CullBack})
	if q.prog != p.prog || g.calls["createProgram"] != 1 {
		t.Errorf("the second pipeline made a program of its own (%d programs)", g.calls["createProgram"])
	}
	p.Destroy()
	if g.liveCount("program") != 1 {
		t.Errorf("the program went with the first of two pipelines")
	}
	q.Destroy()
	if g.liveCount("program") != 0 || g.liveCount("vao") != 0 {
		t.Errorf("%d programs and %d vertex arrays after the last pipeline", g.liveCount("program"), g.liveCount("vao"))
	}
}

// drawScene makes a pipeline with the test layouts, a target, the buffers and a bind group of each group,
// and begins a pass that has them set.
type drawScene struct {
	d      *GPUDevice
	g      *fakeGL
	p      *gpuPipeline
	target *gpuTexture
	vb, ib *gpuBuffer
	inst   *gpuBuffer
	ub     *gpuBuffer
	enc    explicit.Encoder
	pass   explicit.Pass
}

func newDrawScene(t testing.TB) *drawScene {
	t.Helper()
	g := &fakeGL{}
	return newDrawSceneOn(t, newTestGPUDevice(t, g), g)
}

// newDrawSceneOn is newDrawScene over a device that exists (a renderer's).
func newDrawSceneOn(t testing.TB, d *GPUDevice, g *fakeGL) *drawScene {
	t.Helper()
	s := &drawScene{d: d, g: g}
	s.p = mustPipeline(t, d, explicit.PipelineDesc{VertexBuffers: vertexLayouts, ColorTargets: []explicit.ColorTargetState{{Format: explicit.TextureFormatRGBA8Unorm}}})
	s.target = mustTexture(t, d, rgbaTarget)
	tex := mustTexture(t, d, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, MipLevels: 3, Usage: explicit.TextureSampled})
	ids := mustTexture(t, d, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatR32Uint, Usage: explicit.TextureSampled})
	smp, err := d.NewSampler(explicit.SamplerDesc{MinFilter: explicit.FilterLinear})
	if err != nil {
		t.Fatal(err)
	}
	ub := mustBuffer(t, d, 512, explicit.BufferUniform)
	s.ub = ub
	s.vb = mustBuffer(t, d, 256, explicit.BufferVertex)
	s.inst = mustBuffer(t, d, 64, explicit.BufferVertex)
	s.ib = mustBuffer(t, d, 64, explicit.BufferIndex)
	g0, err := d.NewBindGroup(s.p, 0, []explicit.Binding{{Binding: 0, Buffer: ub, Size: 64}})
	if err != nil {
		t.Fatal(err)
	}
	g1, err := d.NewBindGroup(s.p, 1, []explicit.Binding{{Binding: 0, Texture: tex.Level(1)}, {Binding: 1, Sampler: smp}, {Binding: 2, Texture: ids}})
	if err != nil {
		t.Fatal(err)
	}
	s.enc = mustBegin(t, d)
	s.pass = s.enc.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{Target: s.target}}})
	s.pass.SetPipeline(s.p)
	s.pass.SetBindGroup(0, g0, 256)
	s.pass.SetBindGroup(1, g1)
	s.pass.SetVertexBuffer(0, s.vb, 32)
	s.pass.SetVertexBuffer(1, s.inst, 8)
	s.pass.SetIndexBuffer(s.ib, 4)
	return s
}

func TestADrawBindsWhatThePipelineReads(t *testing.T) {
	s := newDrawScene(t)
	n := len(s.g.log)
	s.pass.DrawIndexed(6, 2, 3, 5, 1)
	calls := callsAfter(s.g, n)
	vb, inst := s.vb.data, s.inst.data
	want := []string{
		fmt.Sprintf("useProgram%d", s.p.prog.id),
		fmt.Sprintf("bindBufferRange%d 0 %d 256 64", glUniformBuffer, s.ub.data),
		"bindTexture3553", "bindSampler0", "texParameteri3553 33084 1", "texParameteri3553 33085 1",
		"activeTexture33985", "bindTexture3553", fmt.Sprintf("bindSampler1 %d", s.d.defaultSampler),
		fmt.Sprintf("bindVertexArray%d", s.p.vao),
		// The base vertex 5 moves the pointers of the vertices by 5 × 16 bytes, the first instance 1 those of
		// the instances by 1 × 8.
		fmt.Sprintf("bindBuffer%d %d", glArrayBuffer, vb), "enableVertexAttribArray0", "vertexAttribPointer0 3 5126 false 16 112",
		"vertexAttribDivisor0 0", "enableVertexAttribArray1", "vertexAttribPointer1 4 5121 true 16 124", "vertexAttribDivisor1 0",
		fmt.Sprintf("bindBuffer%d %d", glArrayBuffer, inst), "enableVertexAttribArray2", "vertexAttribIPointer2 2 5125 8 16",
		"vertexAttribDivisor2 1",
		fmt.Sprintf("bindBuffer%d %d", glElementArrayBuffer, s.ib.index),
		// The first index 3 of 16-bit indices after the offset 4.
		"drawElementsInstanced4 6 5123 10 2",
	}
	if !has(calls, want...) {
		t.Errorf("calls\n%s\nwant in this order\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	n = len(s.g.log)
	s.pass.DrawIndexed(6, 2, 9, 5, 1)
	if again := callsAfter(s.g, n); !slices.Equal(again, []string{"drawElementsInstanced4 6 5123 22 2"}) {
		t.Errorf("a second draw with the same state made the calls %v, want the draw only", again)
	}
	n = len(s.g.log)
	s.pass.DrawIndexed(3, 1, 0, 0, 1)
	if again := callsAfter(s.g, n); !has(again, "vertexAttribPointer0 3 5126 false 16 32") || has(again, "bindBufferRange") || has(again, "bindTexture") {
		t.Errorf("a draw with another base vertex made the calls %v, want the pointers set again and nothing else bound", again)
	}
	n = len(s.g.log)
	s.pass.Draw(3, 1, 4, 0)
	if again := callsAfter(s.g, n); !has(again, "vertexAttribIPointer2 2 5125 8 8", "drawArraysInstanced4 4 3 1") {
		t.Errorf("a draw from vertex 4 made the calls %v", again)
	}
}

func TestTheFirstInstanceGoesToNagasUniform(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	p := mustPipeline(t, d, explicit.PipelineDesc{VertexEntry: "vs_instance", FragmentEntry: "fs_plain"})
	if p.prog.firstInstance < 0 {
		t.Fatal("no location for naga_vs_first_instance")
	}
	enc := mustBegin(t, d)
	pass := enc.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{Target: mustTexture(t, d, rgbaTarget)}}})
	pass.SetPipeline(p)
	n := len(g.log)
	pass.Draw(4, 2, 0, 0)
	pass.Draw(4, 2, 0, 0)
	if calls := callsAfter(g, n); !has(calls, fmt.Sprintf("uniform1ui%d 0", p.prog.firstInstance)) || g.calls["uniform1ui"] != 1 {
		t.Errorf("calls %v, want naga_vs_first_instance set to 0 once", calls)
	}
	pass.End()
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
}

func TestAPassClearsItsAttachments(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	color := mustTexture(t, d, rgbaTarget)
	ids := mustTexture(t, d, explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatR32Uint, Usage: explicit.TextureRenderTarget})
	kept := mustTexture(t, d, rgbaTarget)
	ds := mustTexture(t, d, explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatDepth24PlusStencil8, Usage: explicit.TextureRenderTarget})
	enc := mustBegin(t, d)
	n := len(g.log)
	enc.BeginRenderPass(explicit.PassDesc{
		Color: []explicit.ColorAttachment{{Target: color, Clear: [4]float64{1, 0, 0.5, 1}}, {Target: ids, Clear: [4]float64{7, 0, 0, 0}}, {Target: kept, Load: explicit.LoadLoad}},
		Depth: &explicit.DepthAttachment{Target: ds, ClearDepth: 1, ClearStencil: 3, DepthStore: explicit.StoreDiscard, StencilStore: explicit.StoreDiscard},
	}).End()
	calls := callsAfter(g, n)
	want := []string{"genFramebuffer", "bindFramebuffer", fmt.Sprintf("framebufferTexture2D%d %d %d %d 0", glFramebuffer, glColorAttachment0, glTexture2D, color.id),
		fmt.Sprintf("framebufferTexture2D%d %d %d %d 0", glFramebuffer, glColorAttachment0+1, glTexture2D, ids.id),
		fmt.Sprintf("framebufferTexture2D%d %d %d %d 0", glFramebuffer, glColorAttachment0+2, glTexture2D, kept.id),
		fmt.Sprintf("framebufferTexture2D%d %d %d %d 0", glFramebuffer, glDepthStencilAttachment, glTexture2D, ds.id),
		fmt.Sprintf("drawBuffers[%d %d %d]", glColorAttachment0, glColorAttachment0+1, glColorAttachment0+2), "checkFramebufferStatus",
		"viewport0 0 8 8", "disable3089", "colorMasktrue true true true", "depthMasktrue", "stencilMask4294967295",
		"clearBufferfv6144 0 [1 0 0.5 1]", "clearBufferuiv6144 1 [7 0 0 0]", "clearBufferfi34041 0 1 3",
		fmt.Sprintf("invalidateFramebuffer%d [%d]", glFramebuffer, glDepthStencilAttachment),
	}
	if !has(calls, want...) || has(calls, "clearBufferfv6144 2") {
		t.Errorf("calls\n%s\nwant in this order\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	// The same attachments again use the same framebuffer.
	enc = mustBegin(t, d)
	enc.BeginRenderPass(explicit.PassDesc{
		Color: []explicit.ColorAttachment{{Target: color}, {Target: ids}, {Target: kept, Load: explicit.LoadLoad}},
		Depth: &explicit.DepthAttachment{Target: ds},
	}).End()
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	if g.calls["genFramebuffer"] != 1 {
		t.Errorf("%d framebuffers for one set of attachments", g.calls["genFramebuffer"])
	}
	ds.Destroy()
	if g.liveCount("framebuffer") != 0 {
		t.Errorf("the framebuffer stayed after its depth texture was destroyed")
	}
}

func TestLayersAndFacesAreAttachedWithTheirTargets(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	cube := mustTexture(t, d, explicit.TextureDesc{Kind: explicit.TextureKindCube, Width: 8, Height: 8, MipLevels: 2, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureRenderTarget})
	array := mustTexture(t, d, explicit.TextureDesc{Kind: explicit.TextureKind2DArray, Width: 8, Height: 8, DepthOrLayers: 3, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureRenderTarget})
	enc := mustBegin(t, d)
	n := len(g.log)
	enc.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{Target: cube.Layer(1, 4)}}}).End()
	enc.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{Target: array.Layer(0, 2)}}}).End()
	calls := callsAfter(g, n)
	want := []string{fmt.Sprintf("framebufferTexture2D%d %d %d %d 1", glFramebuffer, glColorAttachment0, glTextureCubeMapPositiveX+4, cube.id), "viewport0 0 4 4",
		fmt.Sprintf("framebufferTextureLayer%d %d %d 0 2", glFramebuffer, glColorAttachment0, array.id)}
	if !has(calls, want...) {
		t.Errorf("calls\n%s\nwant\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
}

func TestAPassResolvesItsMultisampledAttachment(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	ms := mustTexture(t, d, explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatRGBA8Unorm, SampleCount: 4, Usage: explicit.TextureRenderTarget})
	resolved := mustTexture(t, d, rgbaTarget)
	enc := mustBegin(t, d)
	n := len(g.log)
	enc.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{Target: ms, Resolve: resolved, Store: explicit.StoreDiscard}}}).End()
	calls := callsAfter(g, n)
	want := []string{fmt.Sprintf("framebufferRenderbuffer%d %d %d %d", glFramebuffer, glColorAttachment0, glRenderbuffer, ms.id),
		fmt.Sprintf("framebufferTexture2D%d %d %d %d 0", glFramebuffer, glColorAttachment0, glTexture2D, resolved.id),
		fmt.Sprintf("bindFramebuffer%d", glReadFramebuffer), fmt.Sprintf("bindFramebuffer%d", glDrawFramebuffer),
		fmt.Sprintf("readBuffer%d", glColorAttachment0), fmt.Sprintf("blitFramebuffer0 0 8 8 0 0 8 8 %d %d", glColorBufferBit, glNearest),
		fmt.Sprintf("invalidateFramebuffer%d [%d]", glFramebuffer, glColorAttachment0)}
	if !has(calls, want...) {
		t.Errorf("calls\n%s\nwant\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
}

// TestSubmitPutsTheContextBack: Submit puts back what the GPU device itself needs (no vertex array, every texture with its
// whole mip range), and settle, which the 2D renderer calls before it uses the context, the rest; a second settle does
// nothing (step 73.5: the 2D state was put back after each submission).
func TestSubmitPutsTheContextBack(t *testing.T) {
	s := newDrawScene(t)
	s.pass.SetScissor(image.Rect(1, 2, 5, 7))
	s.pass.DrawIndexed(3, 1, 0, 0, 0)
	s.pass.End()
	n := len(s.g.log)
	if err := s.enc.Submit(); err != nil {
		t.Fatal(err)
	}
	calls := callsAfter(s.g, n)
	want := []string{
		"bindVertexArray0",
		// The view of level 1 changed the mip range of its texture: it is set back.
		"bindTexture3553", "texParameteri3553 33084 0", "texParameteri3553 33085 2", "bindTexture3553 0",
	}
	if !has(calls, want...) {
		t.Errorf("the calls of Submit\n%s\nwant in this order\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if slices.Contains(calls, "disable3024") {
		t.Errorf("Submit put back the 2D state:\n%s", strings.Join(calls, "\n"))
	}
	if s.d.dev.state.vao != 0 {
		t.Errorf("the 2D device's cache after Submit: %+v", s.d.dev.state)
	}
	if s.d.st.fixedKnown || s.d.st.unitKnown[0] || s.d.st.rangeKnown[0] || len(s.d.st.levels) != 0 {
		t.Errorf("the GPU device kept its cache after Submit")
	}
	n = len(s.g.log)
	s.d.settle()
	calls = callsAfter(s.g, n)
	want = []string{
		fmt.Sprintf("bindFramebuffer%d 0", glFramebuffer), "useProgram0",
		"bindSampler0 0", "activeTexture33984", "bindTexture3553 0", "bindSampler1 0", "activeTexture33985", "bindTexture3553 0",
		"activeTexture33984", fmt.Sprintf("bindBufferBase%d 0 0", glUniformBuffer), fmt.Sprintf("bindBuffer%d 0", glUniformBuffer),
		"disable2929", "depthMasktrue", "depthFunc513", "disable2884", "frontFace2305", "disable32823",
		// Then the 2D device's ResetState.
		"disable2929", "disable2884", "disable3024",
	}
	if !has(calls, want...) {
		t.Errorf("the calls of settle\n%s\nwant in this order\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if s.d.dev.state.vao != 0 || s.d.dev.state.program != 0 || s.d.dev.state.framebuffer != 0 || s.d.dev.state.scissorOn {
		t.Errorf("the 2D device's cache after settle: %+v", s.d.dev.state)
	}
	n = len(s.g.log)
	s.d.settle()
	if calls := callsAfter(s.g, n); len(calls) != 0 {
		t.Errorf("a second settle made calls: %v", calls)
	}
}

func TestReadsAndOnCompleteRunFromPoll(t *testing.T) {
	g := &fakeGL{keepData: true, pixels: []byte{10, 20, 30, 40, 50, 60, 70, 80}}
	d := newTestGPUDevice(t, g)
	bgra := mustTexture(t, d, explicit.TextureDesc{Width: 2, Height: 1, Format: explicit.TextureFormatBGRA8Unorm, Usage: explicit.TextureRenderTarget | explicit.TextureCopySource})
	enc := mustBegin(t, d)
	var order []string
	enc.ReadTextureBytes(bgra, image.Rect(0, 0, 2, 1), func(data []byte, rowBytes int, err error) {
		if err != nil {
			t.Fatal(err)
		}
		order = append(order, fmt.Sprintf("bytes%v %d", data, rowBytes))
	})
	enc.ReadTexture(bgra, image.Rect(0, 0, 2, 1), func(img *image.RGBA, err error) {
		if err != nil {
			t.Fatal(err)
		}
		order = append(order, fmt.Sprintf("image%v", img.Pix))
	})
	enc.OnComplete(func() { order = append(order, "complete") })
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	if len(order) != 0 {
		t.Fatalf("done ran inside Submit: %v", order)
	}
	d.Poll()
	// readPixels gives RGBA; the bytes of BGRA have red and blue swapped back, the image has RGBA.
	want := []string{"bytes[30 20 10 40 70 60 50 80] 8", "image[10 20 30 40 50 60 70 80]", "complete"}
	if !slices.Equal(order, want) {
		t.Errorf("Poll ran %v, want %v", order, want)
	}
	d.Poll()
	if len(order) != 3 {
		t.Errorf("a second Poll ran them again")
	}
}

func TestRepackTurnsReadPixelsIntoTheFormat(t *testing.T) {
	f32 := func(vs ...float32) []byte { return floatBytes(vs) }
	u32 := func(vs ...uint32) []byte { return uint32Bytes(vs) }
	tests := []struct {
		format explicit.TextureFormat
		raw    []byte
		want   []byte
	}{
		{explicit.TextureFormatRGBA8Unorm, []byte{1, 2, 3, 4}, []byte{1, 2, 3, 4}},
		{explicit.TextureFormatBGRA8Unorm, []byte{1, 2, 3, 4}, []byte{3, 2, 1, 4}},
		{explicit.TextureFormatR8Unorm, []byte{9, 0, 0, 255, 8, 0, 0, 255}, []byte{9, 8}},
		{explicit.TextureFormatRGBA32Float, f32(0.5, 1, 2, 3), f32(0.5, 1, 2, 3)},
		{explicit.TextureFormatRGBA16Float, f32(0.25, 0.5, 2, 1), []byte{0x00, 0x34, 0x00, 0x38, 0x00, 0x40, 0x00, 0x3C}},
		{explicit.TextureFormatR32Float, f32(-3.5, 0, 0, 1), f32(-3.5)},
		{explicit.TextureFormatR32Uint, u32(7, 0, 0, 1), u32(7)},
		{explicit.TextureFormatRG32Uint, u32(7, 9, 0, 1), u32(7, 9)},
	}
	for _, tt := range tests {
		n := len(tt.want) / tt.format.BytesPerPixel()
		if got := repack(append([]byte(nil), tt.raw...), tt.format, n); !slices.Equal(got, tt.want) {
			t.Errorf("repack of format %d = %v, want %v", tt.format, got, tt.want)
		}
	}
}

func TestTheGPUDeviceDrawErrorRoutes(t *testing.T) {
	tests := []struct {
		name, tag, route string
		run              func(t *testing.T) error
	}{
		{"a pipeline without a shader", tagGPUInvalidDescriptor, "GPUDevice.NewPipeline.GPUInvalidDescriptor", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewPipeline(explicit.PipelineDesc{})
			return err
		}},
		{"a pipeline of an entry the shader has not", tagGPUInvalidDescriptor, "GPUDevice.NewPipeline.GPUInvalidDescriptor", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewPipeline(explicit.PipelineDesc{Shader: testShader, VertexEntry: "vs", FragmentEntry: "nothing"})
			return err
		}},
		{"a pipeline of an entry without GLSL", tagGLDeviceShaderUnsupported, "GPUDevice.NewPipeline.GLDeviceShaderUnsupported", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewPipeline(explicit.PipelineDesc{Shader: testShader, VertexEntry: "vs", FragmentEntry: "fs_storage"})
			return err
		}},
		{"a fragment shader that does not compile", tagShaderCompileFailed, "GPUDevice.NewPipeline->GPUDevice.linkProgram->Device.compile.ShaderCompileFailed", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, &fakeGL{failShader: "fragment"}).NewPipeline(explicit.PipelineDesc{Shader: testShader, VertexEntry: "vs", FragmentEntry: "fs"})
			return err
		}},
		{"a program that does not link", tagShaderCompileFailed, "GPUDevice.NewPipeline->GPUDevice.linkProgram.ShaderCompileFailed", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, &fakeGL{failLink: true}).NewPipeline(explicit.PipelineDesc{Shader: testShader, VertexEntry: "vs", FragmentEntry: "fs"})
			return err
		}},
		{"targets that differ without independent blend", tagGPUFeatureUnavailable, "GPUDevice.NewPipeline.GPUFeatureUnavailable", func(t *testing.T) error {
			rgba := explicit.TextureFormatRGBA8Unorm
			_, err := newTestGPUDevice(t, nil).NewPipeline(explicit.PipelineDesc{Shader: testShader, VertexEntry: "vs", FragmentEntry: "fs",
				ColorTargets: []explicit.ColorTargetState{{Format: rgba}, {Format: rgba, WriteMask: explicit.ColorWriteRed}}})
			return err
		}},
		{"a bind group of a group the shader has not", tagGPUInvalidDescriptor, "GPUDevice.NewBindGroup.GPUInvalidDescriptor", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			_, err := d.NewBindGroup(mustPipeline(t, d, explicit.PipelineDesc{}), 3, nil)
			return err
		}},
		{"a bind group of a binding the shader has not", tagGPUInvalidDescriptor, "GPUDevice.NewBindGroup.GPUInvalidDescriptor", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			_, err := d.NewBindGroup(mustPipeline(t, d, explicit.PipelineDesc{}), 1, []explicit.Binding{{Binding: 7}})
			return err
		}},
		{"a pass whose framebuffer is not complete", tagGLDeviceFramebufferIncomplete,
			"gpuEncoder.BeginRenderPass->GPUDevice.framebuffer.GLDeviceFramebufferIncomplete", func(t *testing.T) error {
				d := newTestGPUDevice(t, &fakeGL{fbStatus: 0x8CD6})
				enc := mustBegin(t, d)
				enc.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{Target: mustTexture(t, d, rgbaTarget)}}}).End()
				return enc.Submit()
			}},
		{"a second encoder before the first is submitted", tagGLDeviceFrameOpen, "GPUDevice.Begin.GLDeviceFrameOpen", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			mustBegin(t, d)
			_, err := d.Begin()
			return err
		}},
		{"an encoder submitted twice", tagGLDeviceFrameNotOpen, "gpuEncoder.Submit.GLDeviceFrameNotOpen", func(t *testing.T) error {
			enc := mustBegin(t, newTestGPUDevice(t, nil))
			if err := enc.Submit(); err != nil {
				t.Fatal(err)
			}
			return enc.Submit()
		}},
		{"an encoder of a closed device", tagGLDeviceClosed, "GPUDevice.Begin->GPUDevice.usable.GLDeviceClosed", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			if err := d.Close(); err != nil {
				t.Fatal(err)
			}
			_, err := d.Begin()
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appErr := routeOf(t, tt.run(t), tt.tag)
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if tt.tag == tagShaderCompileFailed && appErr.Metadata["log"] == "" {
				t.Errorf("the error has no log: %v", appErr.Metadata)
			}
			if tt.tag == tagGLDeviceShaderUnsupported && (appErr.Metadata["entry"] != "fs_storage" || appErr.Metadata["reason"] != "storage buffer") {
				t.Errorf("metadata = %v, want the entry and the reason", appErr.Metadata)
			}
		})
	}
}

func TestLeaksGPUDevicePipelinesAndPasses(t *testing.T) {
	g := &fakeGL{quiet: true}
	d := newTestGPUDevice(t, g)
	var targets []explicit.Texture
	for i := 0; i < 10; i++ {
		targets = append(targets, mustTexture(t, d, explicit.TextureDesc{Width: 8 + i, Height: 8, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureRenderTarget}))
	}
	ub := mustBuffer(t, d, 256, explicit.BufferUniform)
	tex := mustTexture(t, d, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, MipLevels: 2, Usage: explicit.TextureSampled})
	count := func(kind string) func() int { return func() int { return g.liveCount(kind) } }
	leaktest.Run(t, "gles/gpu device pipelines and passes", func() func() {
		i := 0
		return func() {
			p, err := d.NewPipeline(explicit.PipelineDesc{Shader: testShader, VertexEntry: "vs", FragmentEntry: "fs", VertexBuffers: vertexLayouts,
				CullMode: explicit.CullMode(i % 3)})
			if err != nil {
				t.Fatal(err)
			}
			g0, err := d.NewBindGroup(p, 0, []explicit.Binding{{Binding: 0, Buffer: ub, Size: 64}})
			if err != nil {
				t.Fatal(err)
			}
			g1, err := d.NewBindGroup(p, 1, []explicit.Binding{{Binding: 0, Texture: tex.Level(i % 2)}})
			if err != nil {
				t.Fatal(err)
			}
			enc, err := d.Begin()
			if err != nil {
				t.Fatal(err)
			}
			pass := enc.BeginRenderPass(explicit.PassDesc{Color: []explicit.ColorAttachment{{Target: targets[i%len(targets)]}}})
			pass.SetPipeline(p)
			pass.SetBindGroup(0, g0, 0)
			pass.SetBindGroup(1, g1)
			pass.Draw(3, 1, 0, 0)
			pass.End()
			enc.OnComplete(func() {})
			if err := enc.Submit(); err != nil {
				t.Fatal(err)
			}
			d.Poll()
			g0.Destroy()
			g1.Destroy()
			p.Destroy()
			i++
		}
	}, leaktest.Opts{N: 1000, Warmup: 20, Counters: map[string]func() int{
		"programs": count("program"), "vertex arrays": count("vao"), "shaders": count("shader"),
		"framebuffers": func() int { return g.liveCount("framebuffer") - len(targets) },
	}})
	if g.liveCount("program") != 0 || g.liveCount("vao") != 0 || g.liveCount("framebuffer") != len(targets) {
		t.Errorf("%d programs, %d vertex arrays and %d framebuffers live", g.liveCount("program"), g.liveCount("vao"), g.liveCount("framebuffer"))
	}
	for _, tgt := range targets {
		tgt.Destroy()
	}
	if g.liveCount("framebuffer") != 0 {
		t.Errorf("%d framebuffers after their targets were destroyed", g.liveCount("framebuffer"))
	}
}

func TestRowsThatAreNotWholePixelsApartArePacked(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	tex := mustTexture(t, d, explicit.TextureDesc{Width: 2, Height: 2, Format: explicit.TextureFormatRGBA32Float, Usage: explicit.TextureSampled})
	// Rows of two 16-byte pixels with 8 bytes of padding: 40 bytes apart.
	data := make([]byte, 40*2)
	for i := range data {
		data[i] = byte(i)
	}
	n := len(g.log)
	d.WriteTexture(tex, 0, image.Rect(0, 0, 2, 2), data, 40)
	calls := callsAfter(g, n)
	if !has(calls, fmt.Sprintf("pixelStorei%d 2", glUnpackRowLength), "texSubImage2D3553 0 0 0 2 2 6408 5126 64") {
		t.Errorf("calls %v, want a row length of 2 pixels and the 64 bytes of the packed rows", calls)
	}
	want := append(append([]byte(nil), data[:32]...), data[40:72]...)
	if got := packBox(nil, data, [3]int{2, 2, 1}, 40, 2, 16); !slices.Equal(got, want) {
		t.Errorf("packBox = %v, want %v", got, want)
	}
	// Two images of one row, three rows apart.
	img := []byte{1, 2, 0, 0, 0, 0, 0, 0, 0, 3, 4, 0}
	if got := packBox(nil, img, [3]int{1, 1, 2}, 3, 3, 2); !slices.Equal(got, []byte{1, 2, 3, 4}) {
		t.Errorf("packBox of two images = %v, want [1 2 3 4]", got)
	}
}
