package gles

import "github.com/rm4n0s/glutter/internal/gpu/explicit"

// The sizes of the GPU device's tables of state: the color attachments of a pass (WebGPU allows 8),
// the vertex buffers of a pipeline, and the texture units and uniform binding points a submission can
// use.
const (
	maxGPUColors   = 8
	maxGPUSlots    = 8
	maxGPUUnits    = 32
	maxGPUBindings = 24
)

// fixedState is the fixed-function state of a draw: what a pipeline says, with the stencil reference of
// the pass. The GPU device sets a field only when it differs from what it set last (gpuState).
type fixedState struct {
	cull      bool
	cullFace  uint32
	frontFace uint32

	depthTest bool
	depthFunc uint32
	depthMask bool

	offset               bool
	offsetSlope, offsetU float32

	stencil                bool
	front, back            stencilFace
	stencilRef             int32
	stencilRead, stencilWr uint32

	// targets is how many color attachments the pipeline writes; blends and masks are theirs.
	targets int
	blends  [maxGPUColors]blendTarget
	masks   [maxGPUColors]uint8
}

// stencilFace is the stencil test and operations of one kind of face.
type stencilFace struct {
	fn, fail, zfail, zpass uint32
}

// blendTarget is the blend of one color attachment; the factors only count when on.
type blendTarget struct {
	on       bool
	src, dst uint32
}

// unitState is what a texture unit has bound.
type unitState struct {
	target, texture, sampler uint32
}

// rangeState is a uniform binding point's buffer range.
type rangeState struct {
	buffer       uint32
	offset, size int
}

// gpuState is the GL state that the GPU device set inside the submission that is open, so that a draw
// makes only the calls that change something: every call from WebAssembly into WebGL costs about a
// microsecond (SPEC §27.13). Begin and Submit forget it, since the 2D renderer changes the context
// between submissions. known says which parts are trusted.
type gpuState struct {
	fixed      fixedState
	fixedKnown bool
	scissorOn  bool
	scissor    [4]int32
	scissorSet bool // scissorOn and scissor are trusted
	program    uint32
	units      [maxGPUUnits]unitState
	unitKnown  [maxGPUUnits]bool
	ranges     [maxGPUBindings]rangeState
	rangeKnown [maxGPUBindings]bool
	// firstInstance is the value of naga_vs_first_instance of each program set this submission.
	firstInstance map[uint32]uint32
	// levels are the textures whose BASE_LEVEL and MAX_LEVEL a view of one level changed: Submit sets
	// them back to the whole range.
	levels map[uint32]levelRange
	// usedUnits and usedRanges are the units and binding points that Submit unbinds.
	usedUnits  uint64
	usedRanges uint64
}

// levelRange is the mip range that a GL texture samples, and what it is a texture of.
type levelRange struct {
	target     uint32
	base, last int
	levels     int
}

// forget makes nothing trusted.
func (s *gpuState) forget() {
	levels, firsts := s.levels, s.firstInstance
	*s = gpuState{}
	clear(levels)
	clear(firsts)
	s.levels, s.firstInstance = levels, firsts
}

// forgetTexture drops what the state says of a GL texture that is deleted, or was unbound behind the
// device's back (an upload unbinds it).
func (s *gpuState) forgetTexture(id uint32) {
	for u := range s.units {
		if s.units[u].texture == id {
			s.unitKnown[u] = false
		}
	}
	delete(s.levels, id)
}

// forgetSampler drops what the state says of a sampler object that is deleted.
func (s *gpuState) forgetSampler(id uint32) {
	for u := range s.units {
		if s.units[u].sampler == id {
			s.unitKnown[u] = false
		}
	}
}

// forgetBuffer drops what the state says of a GL buffer that is deleted: GL unbinds a deleted buffer
// from the binding points of the context.
func (s *gpuState) forgetBuffer(id uint32) {
	for i := range s.ranges {
		if s.ranges[i].buffer == id {
			s.rangeKnown[i] = false
		}
	}
}

// fixedOf is the fixed-function state of a pipeline (SPEC §27.13). The front face is swapped: naga's
// GLSL turns y around at the end of each vertex function, which mirrors every triangle; the cull mode
// and the stencil faces follow the front face, so they are not swapped.
func fixedOf(desc explicit.PipelineDesc) fixedState {
	var s fixedState
	switch desc.CullMode {
	case explicit.CullFront:
		s.cull, s.cullFace = true, glFront
	case explicit.CullBack:
		s.cull, s.cullFace = true, glBack
	}
	s.frontFace = glCw
	if desc.FrontFace == explicit.FrontFaceCW {
		s.frontFace = glCcw
	}
	ds := desc.DepthStencil
	s.depthFunc, s.depthMask = glLess, true
	if ds.Format.IsDepthStencil() {
		s.depthTest, s.depthFunc, s.depthMask = true, compareFunc(ds.DepthCompare), ds.DepthWrite
		if ds.DepthBias != 0 || ds.DepthBiasSlopeScale != 0 {
			s.offset, s.offsetSlope, s.offsetU = true, ds.DepthBiasSlopeScale, float32(ds.DepthBias)
		}
	}
	s.front, s.back = stencilFaceOf(ds.StencilFront), stencilFaceOf(ds.StencilBack)
	s.stencilRead, s.stencilWr = allBits(ds.StencilReadMask), allBits(ds.StencilWriteMask)
	trivial := stencilFace{glAlways, glKeep, glKeep, glKeep}
	s.stencil = ds.Format.HasStencil() && (s.front != trivial || s.back != trivial)
	if !s.stencil {
		s.front, s.back, s.stencilRead, s.stencilWr = trivial, trivial, 0xFFFFFFFF, 0xFFFFFFFF
	}
	targets := desc.Targets()
	s.targets = min(len(targets), maxGPUColors)
	for i, t := range targets[:s.targets] {
		integer := t.Format == explicit.TextureFormatR32Uint || t.Format == explicit.TextureFormatRG32Uint
		if t.Blend.Enabled && !integer {
			s.blends[i] = blendTarget{on: true, src: blendFactor(t.Blend.SrcFactor), dst: blendFactor(t.Blend.DstFactor)}
		}
		s.masks[i] = uint8(t.WriteMask.Bits())
	}
	return s
}

// allBits is a stencil mask, with 0 meaning every bit.
func allBits(m uint32) uint32 {
	if m == 0 {
		return 0xFFFFFFFF
	}
	return m
}

// independent reports whether the targets of the state differ in blend or write mask, which needs
// the calls of OES_draw_buffers_indexed.
func (s *fixedState) independent() bool {
	for i := 1; i < s.targets; i++ {
		if s.blends[i] != s.blends[0] || s.masks[i] != s.masks[0] {
			return true
		}
	}
	return false
}

// stencilFaceOf is the GL state of a stencil face.
func stencilFaceOf(f explicit.StencilFaceState) stencilFace {
	return stencilFace{compareFunc(f.Compare), stencilOp(f.FailOp), stencilOp(f.DepthFailOp), stencilOp(f.PassOp)}
}

// compareFunc is the GL function of a comparison; unspecified is always.
func compareFunc(c explicit.CompareFunc) uint32 {
	switch c {
	case explicit.CompareNever:
		return glNever
	case explicit.CompareLess:
		return glLess
	case explicit.CompareEqual:
		return glEqual
	case explicit.CompareLessEqual:
		return glLequal
	case explicit.CompareGreater:
		return glGreater
	case explicit.CompareNotEqual:
		return glNotequal
	case explicit.CompareGreaterEqual:
		return glGequal
	}
	return glAlways
}

// stencilOp is the GL operation of a stencil operation.
func stencilOp(o explicit.StencilOp) uint32 {
	switch o {
	case explicit.StencilZero:
		return glZero
	case explicit.StencilReplace:
		return glReplace
	case explicit.StencilInvert:
		return glInvert
	case explicit.StencilIncrementClamp:
		return glIncr
	case explicit.StencilDecrementClamp:
		return glDecr
	case explicit.StencilIncrementWrap:
		return glIncrWrap
	case explicit.StencilDecrementWrap:
		return glDecrWrap
	}
	return glKeep
}

// blendFactor is the GL factor of a blend factor; unspecified is one.
func blendFactor(f explicit.BlendFactor) uint32 {
	switch f {
	case explicit.BlendZero:
		return glZero
	case explicit.BlendSrcAlpha:
		return glSrcAlpha
	case explicit.BlendOneMinusSrcAlpha:
		return glOneMinusSrcAlpha
	case explicit.BlendDstAlpha:
		return glDstAlpha
	case explicit.BlendOneMinusDstAlpha:
		return glOneMinusDstAlpha
	}
	return glOne
}

// topology is the GL mode of a topology.
func topology(t explicit.PrimitiveTopology) uint32 {
	switch t {
	case explicit.TopologyTriangleStrip:
		return glTriangleStrip
	case explicit.TopologyLineList:
		return glLines
	case explicit.TopologyLineStrip:
		return glLineStrip
	case explicit.TopologyPointList:
		return glPoints
	}
	return glTriangles
}

// setFixed makes the GL calls that take the context from what the state says to want, and records
// want. Every part is set when the state is not known.
func (d *GPUDevice) setFixed(want *fixedState) {
	g, s := d.gl, &d.st
	have, known := &s.fixed, s.fixedKnown
	if !known || have.cull != want.cull {
		enableIf(g, glCullFace, want.cull)
	}
	if want.cull && (!known || !have.cull || have.cullFace != want.cullFace) {
		g.cullFace(want.cullFace)
	}
	if !known || have.frontFace != want.frontFace {
		g.frontFace(want.frontFace)
	}
	if !known || have.depthTest != want.depthTest {
		enableIf(g, glDepthTest, want.depthTest)
	}
	if !known || have.depthFunc != want.depthFunc {
		g.depthFunc(want.depthFunc)
	}
	if !known || have.depthMask != want.depthMask {
		g.depthMask(want.depthMask)
	}
	if !known || have.offset != want.offset {
		enableIf(g, glPolygonOffsetFill, want.offset)
	}
	if want.offset && (!known || have.offsetSlope != want.offsetSlope || have.offsetU != want.offsetU) {
		g.polygonOffset(want.offsetSlope, want.offsetU)
	}
	if !known || have.stencil != want.stencil {
		enableIf(g, glStencilTest, want.stencil)
	}
	if !known || have.front.fn != want.front.fn || have.stencilRef != want.stencilRef || have.stencilRead != want.stencilRead {
		g.stencilFuncSeparate(glFront, want.front.fn, want.stencilRef, want.stencilRead)
	}
	if !known || have.back.fn != want.back.fn || have.stencilRef != want.stencilRef || have.stencilRead != want.stencilRead {
		g.stencilFuncSeparate(glBack, want.back.fn, want.stencilRef, want.stencilRead)
	}
	if !known || have.front != want.front {
		g.stencilOpSeparate(glFront, want.front.fail, want.front.zfail, want.front.zpass)
	}
	if !known || have.back != want.back {
		g.stencilOpSeparate(glBack, want.back.fail, want.back.zfail, want.back.zpass)
	}
	if !known || have.stencilWr != want.stencilWr {
		g.stencilMask(want.stencilWr)
	}
	d.setBlends(want)
	// setBlends recorded what each draw buffer has; the rest is want.
	blends, masks := have.blends, have.masks
	*have = *want
	have.blends, have.masks = blends, masks
	s.fixedKnown = true
}

// afterClear records what a clear of a pass set: no scissor, every channel, depth and stencil bit
// written (gpupass.go).
func (s *gpuState) afterClear() {
	s.scissorOn, s.scissorSet = false, true
	if !s.fixedKnown {
		return
	}
	for i := range s.fixed.masks {
		s.fixed.masks[i] = 15
	}
	s.fixed.depthMask, s.fixed.stencilWr = true, 0xFFFFFFFF
}

// setBlends sets the blend and the write mask of each target: with the calls for every draw buffer when
// the targets agree, with the indexed calls of OES_draw_buffers_indexed when they differ. The state
// records each draw buffer.
func (d *GPUDevice) setBlends(want *fixedState) {
	g, s := d.gl, &d.st
	have, known := &s.fixed, s.fixedKnown
	if !want.independent() {
		b, m := want.blends[0], want.masks[0]
		same := known
		for i := 0; i < maxGPUColors && same; i++ {
			same = have.blends[i] == b && have.masks[i] == m
		}
		if same {
			return
		}
		onChanged, funcChanged, maskChanged := !known, !known, !known
		for i := 0; i < maxGPUColors; i++ {
			onChanged = onChanged || have.blends[i].on != b.on
			funcChanged = funcChanged || (b.on && (!have.blends[i].on || have.blends[i].src != b.src || have.blends[i].dst != b.dst))
			maskChanged = maskChanged || have.masks[i] != m
		}
		if onChanged {
			enableIf(g, glBlend, b.on)
		}
		if b.on && funcChanged {
			g.blendFuncSeparate(b.src, b.dst, b.src, b.dst)
			g.blendEquation(glFuncAdd)
		}
		if maskChanged {
			g.colorMask(m&1 != 0, m&2 != 0, m&4 != 0, m&8 != 0)
		}
		for i := range have.blends {
			have.blends[i], have.masks[i] = b, m
		}
		return
	}
	for i := 0; i < want.targets; i++ {
		b, m, buf := want.blends[i], want.masks[i], uint32(i)
		if !known || have.blends[i].on != b.on {
			if b.on {
				g.enablei(glBlend, buf)
			} else {
				g.disablei(glBlend, buf)
			}
		}
		if b.on && (!known || !have.blends[i].on || have.blends[i].src != b.src || have.blends[i].dst != b.dst) {
			g.blendFuncSeparatei(buf, b.src, b.dst, b.src, b.dst)
			g.blendEquationSeparatei(buf, glFuncAdd, glFuncAdd)
		}
		if !known || have.masks[i] != m {
			g.colorMaski(buf, m&1 != 0, m&2 != 0, m&4 != 0, m&8 != 0)
		}
		have.blends[i], have.masks[i] = b, m
	}
	if !known {
		// The draw buffers past the targets were not set: a mask no draw buffer can have makes the next
		// pipeline set them.
		for i := want.targets; i < maxGPUColors; i++ {
			have.masks[i] = 0xFF
		}
	}
}

// enableIf enables or disables a capability.
func enableIf(g glAPI, capability uint32, on bool) {
	if on {
		g.enable(capability)
	} else {
		g.disable(capability)
	}
}
