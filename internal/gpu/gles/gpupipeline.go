package gles

import (
	"sort"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// gpuProgram is the GL program of the GLSL of a vertex and a fragment entry point of a shader. The
// pipelines made of the same three share it, and the last one to go deletes it.
type gpuProgram struct {
	key  programKey
	id   uint32
	refs int
	// blocks are the uniform buffers that the program reads: blocks[i] is bound at the binding point i.
	blocks []explicit.BindingRef
	// units are the textures that it samples: units[i] is read through the texture unit i.
	units []textureUnit
	// firstInstance is the location of naga's naga_vs_first_instance, which a vertex entry that reads
	// instance_index adds to gl_InstanceID (SPEC §27.13); -1 when it has none.
	firstInstance int32
}

// programKey is what a program is made of.
type programKey struct {
	shader           *explicit.Shader
	vertex, fragment string
}

// textureUnit is a texture binding of a program: the binding, the sampler it is read with (nil for a
// texture read only with textureLoad, which gets the device's default sampler) and the GL target of
// its dimension.
type textureUnit struct {
	ref     explicit.BindingRef
	sampler *explicit.BindingRef
	target  uint32
}

// gpuPipeline is a pipeline of the GPU device: its program, its fixed-function state, and the vertex
// array of its vertex layout.
type gpuPipeline struct {
	d      *GPUDevice
	desc   explicit.PipelineDesc
	prog   *gpuProgram
	vertex explicit.EntryPoint
	mode   uint32
	fixed  fixedState
	// groups are the bindings of each group that the entry points read, by binding number.
	groups [][]explicit.ShaderBinding
	// vao is the vertex array of the pipeline, and vaoKey what it was last set up with.
	vao       uint32
	vaoKey    vertexKey
	vaoSet    bool
	destroyed bool
}

var _ explicit.Pipeline = (*gpuPipeline)(nil)

// vertexKey is what the vertex array of a pipeline was set up with: the GL buffer and the offset of each
// slot, the index buffer, and the base vertex and the first instance that moved the pointers (WebGL 2
// has neither).
type vertexKey struct {
	buffers                   [maxGPUSlots]uint32
	offsets                   [maxGPUSlots]int
	index                     uint32
	baseVertex, firstInstance int
}

// Desc implements explicit.Pipeline.
func (p *gpuPipeline) Desc() explicit.PipelineDesc { return p.desc }

// Destroy implements explicit.Pipeline: it deletes the vertex array, and the program when no other
// pipeline uses it. Twice is fine.
func (p *gpuPipeline) Destroy() {
	if p.destroyed {
		return
	}
	p.destroyed = true
	d := p.d
	delete(d.pipelines, p)
	if d.gone() {
		return
	}
	if p.vao != 0 {
		if d.dev.state.vao == p.vao {
			d.dev.BindVertexArray(0)
		}
		d.gl.deleteVertexArray(p.vao)
		p.vao = 0
	}
	d.releaseProgram(p.prog)
}

// NewPipeline implements explicit.Device. The GL program of the shader and the two entry points is
// made by the first pipeline of them and shared by the others (SPEC §27.13). It fails with
// GLDeviceShaderUnsupported when an entry point has no GLSL (metadata entry and reason, the entry's
// GLSLUnsupported), with GPUInvalidDescriptor when the shader has no such entry, with
// GPUFeatureUnavailable for targets that differ in blend or write mask without IndependentBlend, and
// with ShaderCompileFailed (metadata log) when the GLSL does not compile or link.
func (d *GPUDevice) NewPipeline(desc explicit.PipelineDesc) (explicit.Pipeline, error) {
	d.limits.CheckPipeline(desc)
	if err := d.usable(); err != nil {
		return nil, err
	}
	if desc.Shader == nil {
		return nil, errors.New(tagGPUInvalidDescriptor, "a pipeline needs a shader", "field", "Shader")
	}
	vs, okV := desc.Shader.Entry(desc.VertexEntry)
	fs, okF := desc.Shader.Entry(desc.FragmentEntry)
	if !okV || !okF {
		return nil, errors.New(tagGPUInvalidDescriptor, "the shader has no such entry point", "field", "VertexEntry",
			"shader", desc.Shader.Name, "vertex", desc.VertexEntry, "fragment", desc.FragmentEntry)
	}
	for _, e := range []explicit.EntryPoint{vs, fs} {
		if e.GLSL == "" {
			return nil, errors.New(tagGLDeviceShaderUnsupported, "the entry point has no GLSL", "entry", e.Name, "reason", e.GLSLUnsupported)
		}
	}
	fixed := fixedOf(desc)
	if fixed.independent() && !d.features.IndependentBlend {
		return nil, errors.New(tagGPUFeatureUnavailable, "the color targets differ in blend or write mask", "feature", "IndependentBlend")
	}
	key := programKey{desc.Shader, vs.Name, fs.Name}
	prog := d.programs[key]
	if prog == nil {
		var err error
		if prog, err = d.linkProgram(key, vs, fs); err != nil {
			return nil, err
		}
		d.programs[key] = prog
	}
	prog.refs++
	p := &gpuPipeline{d: d, desc: desc, prog: prog, vertex: vs, mode: topology(desc.Topology), fixed: fixed, groups: groupsOf(vs, fs)}
	p.desc.VertexBuffers = append([]explicit.VertexBufferLayout(nil), desc.VertexBuffers...)
	p.desc.ColorTargets = append([]explicit.ColorTargetState(nil), desc.ColorTargets...)
	p.vao = d.gl.genVertexArray()
	d.pipelines[p] = struct{}{}
	return p, nil
}

// linkProgram compiles and links the GLSL of the two entry points, then gives each uniform block its
// binding point and each sampler uniform its texture unit: 0, 1, 2, ... in the order of the group and the
// binding, for both stages (a buffer or a texture that both read has a name in each).
func (d *GPUDevice) linkProgram(key programKey, vs, fs explicit.EntryPoint) (*gpuProgram, error) {
	g := d.gl
	vid, err := d.dev.compile(key.shader.Name+":"+vs.Name, "vertex shader", glVertexShader, vs.GLSL)
	if err != nil {
		return nil, err
	}
	fid, err := d.dev.compile(key.shader.Name+":"+fs.Name, "fragment shader", glFragmentShader, fs.GLSL)
	if err != nil {
		g.deleteShader(vid)
		return nil, err
	}
	id := g.createProgram()
	g.attachShader(id, vid)
	g.attachShader(id, fid)
	g.linkProgram(id)
	g.deleteShader(vid)
	g.deleteShader(fid)
	if g.getProgramiv(id, glLinkStatus) == 0 {
		log := g.getProgramInfoLog(id)
		g.deleteProgram(id)
		return nil, errors.New(tagShaderCompileFailed, "the GLSL of the entry points did not link",
			"program", key.shader.Name+":"+vs.Name+"+"+fs.Name, "stage", "link", "log", log)
	}
	p := &gpuProgram{key: key, id: id, firstInstance: -1}
	blocks := map[explicit.BindingRef]uint32{}
	units := map[explicit.BindingRef]int{}
	for _, b := range append(append([]explicit.ShaderBinding(nil), vs.Bindings...), fs.Bindings...) {
		ref := explicit.BindingRef{Group: b.Group, Binding: b.Binding}
		switch b.Kind {
		case explicit.BindingUniformBuffer:
			blocks[ref] = 0
		case explicit.BindingSampledTexture:
			units[ref] = 0
		}
	}
	p.blocks = sortedRefs(blocks)
	for i, ref := range p.blocks {
		blocks[ref] = uint32(i)
	}
	for i, ref := range sortedRefs(units) {
		units[ref] = i
		p.units = append(p.units, textureUnit{ref: ref})
	}
	g.useProgram(id)
	d.st.program = id
	d.dev.state.program = id
	for _, e := range []explicit.EntryPoint{vs, fs} {
		for _, b := range e.Bindings {
			ref := explicit.BindingRef{Group: b.Group, Binding: b.Binding}
			switch b.Kind {
			case explicit.BindingUniformBuffer:
				if i := g.getUniformBlockIndex(id, b.GLName); i != glInvalidIndex {
					g.uniformBlockBinding(id, i, blocks[ref])
				}
			case explicit.BindingSampledTexture:
				u := units[ref]
				p.units[u].target = dimensionTarget(b.Dimension)
				if b.GLSampler != nil {
					p.units[u].sampler = b.GLSampler
				}
				if loc := g.getUniformLocation(id, b.GLName); loc >= 0 {
					g.uniform1i(loc, int32(u))
				}
			}
		}
	}
	if vs.ReadsInstanceIndex {
		p.firstInstance = g.getUniformLocation(id, "naga_vs_first_instance")
	}
	return p, nil
}

// releaseProgram drops a pipeline's use of a program, and deletes the program after the last one.
func (d *GPUDevice) releaseProgram(p *gpuProgram) {
	p.refs--
	if p.refs > 0 {
		return
	}
	delete(d.programs, p.key)
	if d.st.program == p.id {
		d.st.program = 0
	}
	if d.dev.state.program == p.id {
		d.dev.state.program = 0
		d.gl.useProgram(0)
	}
	delete(d.st.firstInstance, p.id)
	d.gl.deleteProgram(p.id)
}

// sortedRefs is the bindings of a set in the order of their group and binding.
func sortedRefs[V any](set map[explicit.BindingRef]V) []explicit.BindingRef {
	out := make([]explicit.BindingRef, 0, len(set))
	for ref := range set {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Binding < out[j].Binding
	})
	return out
}

// dimensionTarget is the GL target of a texture binding's dimension.
func dimensionTarget(dim explicit.TextureDimension) uint32 {
	switch dim {
	case explicit.TextureDim2DArray:
		return glTexture2DArray
	case explicit.TextureDimCube:
		return glTextureCubeMap
	case explicit.TextureDim3D:
		return glTexture3D
	}
	return glTexture2D
}

// groupsOf is the bindings of each group that either entry point reads, by binding number: the layout of
// a bind group, whose uniform buffers take the dynamic offsets in this order.
func groupsOf(vs, fs explicit.EntryPoint) [][]explicit.ShaderBinding {
	seen := map[explicit.BindingRef]explicit.ShaderBinding{}
	highest := -1
	for _, e := range []explicit.EntryPoint{vs, fs} {
		for _, b := range e.Bindings {
			ref := explicit.BindingRef{Group: b.Group, Binding: b.Binding}
			if _, ok := seen[ref]; !ok {
				seen[ref] = b
			}
			highest = max(highest, b.Group)
		}
	}
	groups := make([][]explicit.ShaderBinding, highest+1)
	for _, ref := range sortedRefs(seen) {
		groups[ref.Group] = append(groups[ref.Group], seen[ref])
	}
	return groups
}

// gpuBindGroup is a bind group of the GPU device: the resources of its entries, which a draw binds. It
// has no GL object.
type gpuBindGroup struct {
	d *GPUDevice
	// entries are the resources by binding number.
	entries map[int]groupEntry
	// uniforms are the binding numbers of the uniform buffers, which take the dynamic offsets of
	// SetBindGroup in this order.
	uniforms []int
}

// groupEntry is one resource of a bind group.
type groupEntry struct {
	buffer       *gpuBuffer
	offset, size int
	texture      *gpuTexture
	sampler      *gpuSampler
}

var _ explicit.BindGroup = (*gpuBindGroup)(nil)

// Destroy implements explicit.BindGroup: a bind group has no GL object.
func (g *gpuBindGroup) Destroy() {}

// NewBindGroup implements explicit.Device: the entries are kept; a draw binds them. It fails with
// GPUInvalidDescriptor (metadata field) for a group or a binding that the pipeline's shader does not
// read.
func (d *GPUDevice) NewBindGroup(p explicit.Pipeline, group int, entries []explicit.Binding) (explicit.BindGroup, error) {
	d.limits.CheckBindGroup(group, entries)
	gp, ok := p.(*gpuPipeline)
	if !ok || gp.d != d {
		panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "pipeline"))
	}
	if err := d.usable(); err != nil {
		return nil, err
	}
	if group < 0 || group >= len(gp.groups) {
		return nil, errors.New(tagGPUInvalidDescriptor, "the pipeline has no such bind group", "field", "group", "group", group, "groups", len(gp.groups))
	}
	bg := &gpuBindGroup{d: d, entries: make(map[int]groupEntry, len(entries))}
	for _, e := range entries {
		var sb explicit.ShaderBinding
		found := false
		for _, b := range gp.groups[group] {
			if b.Binding == e.Binding {
				sb, found = b, true
				break
			}
		}
		if !found {
			return nil, errors.New(tagGPUInvalidDescriptor, "the shader has no such binding", "field", "Binding", "group", group, "binding", e.Binding)
		}
		d.limits.CheckBinding(sb, e)
		var ge groupEntry
		switch sb.Kind {
		case explicit.BindingUniformBuffer:
			b, ok := e.Buffer.(*gpuBuffer)
			if !ok || b.d != d {
				panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "buffer"))
			}
			ge.buffer, ge.offset, ge.size = b, e.Offset, e.Size
			if ge.size == 0 {
				ge.size = b.size - e.Offset
			}
		case explicit.BindingSampledTexture:
			ge.texture = d.texture(e.Texture)
		case explicit.BindingSampler:
			s, ok := e.Sampler.(*gpuSampler)
			if !ok || s.d != d {
				panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "sampler"))
			}
			ge.sampler = s
		}
		bg.entries[e.Binding] = ge
	}
	for _, b := range gp.groups[group] {
		if b.Kind == explicit.BindingUniformBuffer {
			bg.uniforms = append(bg.uniforms, b.Binding)
		}
	}
	return bg, nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	// tagGLDeviceShaderUnsupported: a pipeline of an entry point without GLSL (SPEC §27.13).
	tagGLDeviceShaderUnsupported = "GLDeviceShaderUnsupported"
)
