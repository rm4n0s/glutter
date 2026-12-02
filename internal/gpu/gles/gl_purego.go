//go:build linux

package gles

import (
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
)

// glLib is the purego implementation of glAPI. Each field is one driver function,
// bound by name in the table of loadGL.
type glLib struct {
	getStringFn   func(name uint32) uintptr
	getStringiFn  func(name, index uint32) uintptr
	getIntegervFn func(name uint32, data uintptr)
	getErrorFn    func() uint32

	viewportFn          func(x, y, w, h int32)
	scissorFn           func(x, y, w, h int32)
	enableFn            func(c uint32)
	disableFn           func(c uint32)
	blendFuncFn         func(src, dst uint32)
	blendFuncSeparateFn func(srcRGB, dstRGB, srcA, dstA uint32)
	blendEquationFn     func(mode uint32)
	colorMaskFn         func(r, g, b, a uint32)
	clearColorFn        func(r, g, b, a float32)
	clearStencilFn      func(s int32)
	clearFn             func(mask uint32)
	stencilFuncFn       func(fn uint32, ref int32, mask uint32)
	stencilOpFn         func(fail, zfail, zpass uint32)
	stencilMaskFn       func(mask uint32)
	pixelStoreiFn       func(name uint32, v int32)

	createShaderFn       func(kind uint32) uint32
	shaderSourceFn       func(shader uint32, count int32, strs, lengths uintptr)
	compileShaderFn      func(shader uint32)
	getShaderivFn        func(shader, name uint32, params uintptr)
	getShaderInfoLogFn   func(shader uint32, bufSize int32, length, log uintptr)
	deleteShaderFn       func(shader uint32)
	createProgramFn      func() uint32
	attachShaderFn       func(program, shader uint32)
	linkProgramFn        func(program uint32)
	getProgramivFn       func(program, name uint32, params uintptr)
	getProgramInfoLogFn  func(program uint32, bufSize int32, length, log uintptr)
	getProgramBinaryFn   func(program uint32, bufSize int32, length, format, binary uintptr)
	programBinaryFn      func(program, format uint32, binary uintptr, length int32)
	programParameteriFn  func(program, name uint32, value int32)
	useProgramFn         func(program uint32)
	deleteProgramFn      func(program uint32)
	getUniformLocationFn func(program uint32, name uintptr) int32
	getAttribLocationFn  func(program uint32, name uintptr) int32
	uniform1iFn          func(loc, v int32)
	uniform1fFn          func(loc int32, v float32)
	uniform2fFn          func(loc int32, x, y float32)
	uniform3fFn          func(loc int32, x, y, z float32)
	uniform4fFn          func(loc int32, x, y, z, w float32)
	uniform1fvFn         func(loc, count int32, v uintptr)
	uniform4fvFn         func(loc, count int32, v uintptr)
	uniformMatrix3fvFn   func(loc, count int32, transpose uint32, v uintptr)
	uniformMatrix4fvFn   func(loc, count int32, transpose uint32, v uintptr)

	genBuffersFn               func(n int32, buffers uintptr)
	deleteBuffersFn            func(n int32, buffers uintptr)
	bindBufferFn               func(target, buffer uint32)
	bufferDataFn               func(target uint32, size int, data uintptr, usage uint32)
	bufferSubDataFn            func(target uint32, offset, size int, data uintptr)
	genVertexArraysFn          func(n int32, arrays uintptr)
	deleteVertexArraysFn       func(n int32, arrays uintptr)
	bindVertexArrayFn          func(array uint32)
	enableVertexAttribArrayFn  func(index uint32)
	disableVertexAttribArrayFn func(index uint32)
	vertexAttribPointerFn      func(index uint32, size int32, kind uint32, normalized uint32, stride int32, offset uintptr)
	vertexAttribIPointerFn     func(index uint32, size int32, kind uint32, stride int32, offset uintptr)
	vertexAttribDivisorFn      func(index, divisor uint32)
	drawArraysFn               func(mode uint32, first, count int32)
	drawArraysInstancedFn      func(mode uint32, first, count, instances int32)
	drawElementsFn             func(mode uint32, count int32, kind uint32, offset uintptr)
	drawElementsInstancedFn    func(mode uint32, count int32, kind uint32, offset uintptr, instances int32)

	genTexturesFn       func(n int32, textures uintptr)
	deleteTexturesFn    func(n int32, textures uintptr)
	activeTextureFn     func(unit uint32)
	bindTextureFn       func(target, texture uint32)
	texParameteriFn     func(target, name uint32, value int32)
	texImage2DFn        func(target uint32, level, internalFormat, w, h, border int32, format, kind uint32, data uintptr)
	texSubImage2DFn     func(target uint32, level, x, y, w, h int32, format, kind uint32, data uintptr)
	generateMipmapFn    func(target uint32)
	copyTexSubImage2DFn func(target uint32, level, xoffset, yoffset, x, y, w, h int32)

	genFramebuffersFn         func(n int32, ids uintptr)
	deleteFramebuffersFn      func(n int32, ids uintptr)
	bindFramebufferFn         func(target, fb uint32)
	framebufferTexture2DFn    func(target, attachment, texTarget, texture uint32, level int32)
	checkFramebufferStatusFn  func(target uint32) uint32
	genRenderbuffersFn        func(n int32, ids uintptr)
	deleteRenderbuffersFn     func(n int32, ids uintptr)
	bindRenderbufferFn        func(target, rb uint32)
	renderbufferStorageFn     func(target, format uint32, w, h int32)
	framebufferRenderbufferFn func(target, attachment, rbTarget, rb uint32)
	blitFramebufferFn         func(sx0, sy0, sx1, sy1, dx0, dy0, dx1, dy1 int32, mask, filter uint32)
	readPixelsFn              func(x, y, w, h int32, format, kind uint32, pixels uintptr)

	bindBufferBaseFn                 func(target, index, buffer uint32)
	bindBufferRangeFn                func(target, index, buffer uint32, offset, size int)
	copyBufferSubDataFn              func(readTarget, writeTarget uint32, readOffset, writeOffset, size int)
	genSamplersFn                    func(n int32, ids uintptr)
	deleteSamplersFn                 func(n int32, ids uintptr)
	bindSamplerFn                    func(unit, sampler uint32)
	samplerParameteriFn              func(sampler, name uint32, value int32)
	samplerParameterfFn              func(sampler, name uint32, value float32)
	texStorage2DFn                   func(target uint32, levels int32, internalFormat uint32, w, h int32)
	texStorage3DFn                   func(target uint32, levels int32, internalFormat uint32, w, h, depth int32)
	texSubImage3DFn                  func(target uint32, level, x, y, z, w, h, depth int32, format, kind uint32, data uintptr)
	texParameterfFn                  func(target, name uint32, value float32)
	renderbufferStorageMultisampleFn func(target uint32, samples int32, format uint32, w, h int32)
	getInternalformativFn            func(target, format, name uint32, bufSize int32, params uintptr)

	getUniformBlockIndexFn    func(program uint32, name uintptr) uint32
	uniformBlockBindingFn     func(program, index, binding uint32)
	uniform1uiFn              func(loc int32, v uint32)
	framebufferTextureLayerFn func(target, attachment, texture uint32, level, layer int32)
	drawBuffersFn             func(n int32, bufs uintptr)
	readBufferFn              func(src uint32)
	clearBufferfvFn           func(buffer uint32, drawBuffer int32, values uintptr)
	clearBufferivFn           func(buffer uint32, drawBuffer int32, values uintptr)
	clearBufferuivFn          func(buffer uint32, drawBuffer int32, values uintptr)
	clearBufferfiFn           func(buffer uint32, drawBuffer int32, depth float32, stencil int32)
	invalidateFramebufferFn   func(target uint32, n int32, attachments uintptr)
	depthFuncFn               func(fn uint32)
	depthMaskFn               func(on uint32)
	polygonOffsetFn           func(factor, units float32)
	cullFaceFn                func(mode uint32)
	frontFaceFn               func(mode uint32)
	stencilFuncSeparateFn     func(face, fn uint32, ref int32, mask uint32)
	stencilOpSeparateFn       func(face, fail, zfail, zpass uint32)
	stencilMaskSeparateFn     func(face, mask uint32)
	blendEquationSeparateFn   func(modeRGB, modeAlpha uint32)
	blendColorFn              func(r, g, b, a float32)
	// The calls of OES_draw_buffers_indexed, which only a GL ES 3.2 driver (or one with the
	// extension) has: bound when eglGetProcAddress finds them, nil otherwise.
	enableiFn                func(capability, index uint32)
	disableiFn               func(capability, index uint32)
	blendFuncSeparateiFn     func(buf, srcRGB, dstRGB, srcAlpha, dstAlpha uint32)
	blendEquationSeparateiFn func(buf, modeRGB, modeAlpha uint32)
	colorMaskiFn             func(buf, r, g, b, a uint32)

	// The copies and reads of the GPU device (step 67.5). A GLsync is a pointer, which syncs keeps
	// under the uint32 name that glAPI uses.
	fenceSyncFn      func(condition, flags uint32) uintptr
	clientWaitSyncFn func(sync uintptr, flags uint32, timeout uint64) uint32
	deleteSyncFn     func(sync uintptr)
	mapBufferRangeFn func(target uint32, offset, length int, access uint32) uintptr
	unmapBufferFn    func(target uint32) uint8
	syncs            map[uint32]uintptr
	nextSync         uint32

	flushFn  func()
	finishFn func()

	// scratch is C memory that Go data is copied into for a call: Go memory is
	// never handed to the driver. It grows and is freed by release.
	scratch    uintptr
	scratchCap int
	// ids is a small C buffer for the IDs that gen and delete functions pass.
	ids uintptr
}

// glSymbols is the table of every driver function the renderer binds, in one
// place so that a missing one is a clear SymbolMissing (docs/IMPLEMENTATION.md
// step 3.1).
func (g *glLib) glSymbols() []struct {
	fptr   any
	symbol string
} {
	return []struct {
		fptr   any
		symbol string
	}{
		{&g.getStringFn, "glGetString"}, {&g.getStringiFn, "glGetStringi"}, {&g.getIntegervFn, "glGetIntegerv"}, {&g.getErrorFn, "glGetError"},
		{&g.viewportFn, "glViewport"}, {&g.scissorFn, "glScissor"}, {&g.enableFn, "glEnable"}, {&g.disableFn, "glDisable"},
		{&g.blendFuncFn, "glBlendFunc"}, {&g.blendFuncSeparateFn, "glBlendFuncSeparate"}, {&g.blendEquationFn, "glBlendEquation"},
		{&g.colorMaskFn, "glColorMask"}, {&g.clearColorFn, "glClearColor"}, {&g.clearStencilFn, "glClearStencil"}, {&g.clearFn, "glClear"},
		{&g.stencilFuncFn, "glStencilFunc"}, {&g.stencilOpFn, "glStencilOp"}, {&g.stencilMaskFn, "glStencilMask"}, {&g.pixelStoreiFn, "glPixelStorei"},
		{&g.createShaderFn, "glCreateShader"}, {&g.shaderSourceFn, "glShaderSource"}, {&g.compileShaderFn, "glCompileShader"},
		{&g.getShaderivFn, "glGetShaderiv"}, {&g.getShaderInfoLogFn, "glGetShaderInfoLog"}, {&g.deleteShaderFn, "glDeleteShader"},
		{&g.createProgramFn, "glCreateProgram"}, {&g.attachShaderFn, "glAttachShader"}, {&g.linkProgramFn, "glLinkProgram"},
		{&g.getProgramivFn, "glGetProgramiv"}, {&g.getProgramInfoLogFn, "glGetProgramInfoLog"}, {&g.useProgramFn, "glUseProgram"},
		{&g.getProgramBinaryFn, "glGetProgramBinary"}, {&g.programBinaryFn, "glProgramBinary"}, {&g.programParameteriFn, "glProgramParameteri"},
		{&g.deleteProgramFn, "glDeleteProgram"}, {&g.getUniformLocationFn, "glGetUniformLocation"}, {&g.getAttribLocationFn, "glGetAttribLocation"},
		{&g.uniform1iFn, "glUniform1i"}, {&g.uniform1fFn, "glUniform1f"}, {&g.uniform2fFn, "glUniform2f"}, {&g.uniform3fFn, "glUniform3f"},
		{&g.uniform4fFn, "glUniform4f"}, {&g.uniform1fvFn, "glUniform1fv"}, {&g.uniform4fvFn, "glUniform4fv"},
		{&g.uniformMatrix3fvFn, "glUniformMatrix3fv"}, {&g.uniformMatrix4fvFn, "glUniformMatrix4fv"},
		{&g.genBuffersFn, "glGenBuffers"}, {&g.deleteBuffersFn, "glDeleteBuffers"}, {&g.bindBufferFn, "glBindBuffer"},
		{&g.bufferDataFn, "glBufferData"}, {&g.bufferSubDataFn, "glBufferSubData"},
		{&g.genVertexArraysFn, "glGenVertexArrays"}, {&g.deleteVertexArraysFn, "glDeleteVertexArrays"}, {&g.bindVertexArrayFn, "glBindVertexArray"},
		{&g.enableVertexAttribArrayFn, "glEnableVertexAttribArray"}, {&g.disableVertexAttribArrayFn, "glDisableVertexAttribArray"},
		{&g.vertexAttribPointerFn, "glVertexAttribPointer"}, {&g.vertexAttribIPointerFn, "glVertexAttribIPointer"}, {&g.vertexAttribDivisorFn, "glVertexAttribDivisor"},
		{&g.drawArraysFn, "glDrawArrays"}, {&g.drawArraysInstancedFn, "glDrawArraysInstanced"},
		{&g.drawElementsFn, "glDrawElements"}, {&g.drawElementsInstancedFn, "glDrawElementsInstanced"},
		{&g.genTexturesFn, "glGenTextures"}, {&g.deleteTexturesFn, "glDeleteTextures"}, {&g.activeTextureFn, "glActiveTexture"},
		{&g.bindTextureFn, "glBindTexture"}, {&g.texParameteriFn, "glTexParameteri"}, {&g.texImage2DFn, "glTexImage2D"},
		{&g.texSubImage2DFn, "glTexSubImage2D"}, {&g.generateMipmapFn, "glGenerateMipmap"}, {&g.copyTexSubImage2DFn, "glCopyTexSubImage2D"},
		{&g.genFramebuffersFn, "glGenFramebuffers"}, {&g.deleteFramebuffersFn, "glDeleteFramebuffers"}, {&g.bindFramebufferFn, "glBindFramebuffer"},
		{&g.framebufferTexture2DFn, "glFramebufferTexture2D"}, {&g.checkFramebufferStatusFn, "glCheckFramebufferStatus"},
		{&g.genRenderbuffersFn, "glGenRenderbuffers"}, {&g.deleteRenderbuffersFn, "glDeleteRenderbuffers"}, {&g.bindRenderbufferFn, "glBindRenderbuffer"},
		{&g.renderbufferStorageFn, "glRenderbufferStorage"}, {&g.framebufferRenderbufferFn, "glFramebufferRenderbuffer"},
		{&g.blitFramebufferFn, "glBlitFramebuffer"}, {&g.readPixelsFn, "glReadPixels"},
		{&g.bindBufferBaseFn, "glBindBufferBase"}, {&g.bindBufferRangeFn, "glBindBufferRange"}, {&g.copyBufferSubDataFn, "glCopyBufferSubData"},
		{&g.genSamplersFn, "glGenSamplers"}, {&g.deleteSamplersFn, "glDeleteSamplers"}, {&g.bindSamplerFn, "glBindSampler"},
		{&g.samplerParameteriFn, "glSamplerParameteri"}, {&g.samplerParameterfFn, "glSamplerParameterf"},
		{&g.texStorage2DFn, "glTexStorage2D"}, {&g.texStorage3DFn, "glTexStorage3D"}, {&g.texSubImage3DFn, "glTexSubImage3D"},
		{&g.texParameterfFn, "glTexParameterf"}, {&g.renderbufferStorageMultisampleFn, "glRenderbufferStorageMultisample"},
		{&g.getInternalformativFn, "glGetInternalformativ"},
		{&g.getUniformBlockIndexFn, "glGetUniformBlockIndex"}, {&g.uniformBlockBindingFn, "glUniformBlockBinding"},
		{&g.uniform1uiFn, "glUniform1ui"}, {&g.framebufferTextureLayerFn, "glFramebufferTextureLayer"},
		{&g.drawBuffersFn, "glDrawBuffers"}, {&g.readBufferFn, "glReadBuffer"},
		{&g.clearBufferfvFn, "glClearBufferfv"}, {&g.clearBufferivFn, "glClearBufferiv"}, {&g.clearBufferuivFn, "glClearBufferuiv"},
		{&g.clearBufferfiFn, "glClearBufferfi"}, {&g.invalidateFramebufferFn, "glInvalidateFramebuffer"},
		{&g.depthFuncFn, "glDepthFunc"}, {&g.depthMaskFn, "glDepthMask"}, {&g.polygonOffsetFn, "glPolygonOffset"},
		{&g.cullFaceFn, "glCullFace"}, {&g.frontFaceFn, "glFrontFace"},
		{&g.stencilFuncSeparateFn, "glStencilFuncSeparate"}, {&g.stencilOpSeparateFn, "glStencilOpSeparate"},
		{&g.stencilMaskSeparateFn, "glStencilMaskSeparate"}, {&g.blendEquationSeparateFn, "glBlendEquationSeparate"},
		{&g.blendColorFn, "glBlendColor"},
		{&g.fenceSyncFn, "glFenceSync"}, {&g.clientWaitSyncFn, "glClientWaitSync"}, {&g.deleteSyncFn, "glDeleteSync"},
		{&g.mapBufferRangeFn, "glMapBufferRange"}, {&g.unmapBufferFn, "glUnmapBuffer"},
		{&g.flushFn, "glFlush"}, {&g.finishFn, "glFinish"},
	}
}

// glOptionalSymbols are the functions of OES_draw_buffers_indexed: their GL ES 3.2 names, then their
// names in the extension. A driver without either leaves them nil, and hasExtension says it has not
// the extension.
func (g *glLib) glOptionalSymbols() []struct {
	fptr    any
	symbols []string
} {
	return []struct {
		fptr    any
		symbols []string
	}{
		{&g.enableiFn, []string{"glEnablei", "glEnableiOES"}},
		{&g.disableiFn, []string{"glDisablei", "glDisableiOES"}},
		{&g.blendFuncSeparateiFn, []string{"glBlendFuncSeparatei", "glBlendFuncSeparateiOES"}},
		{&g.blendEquationSeparateiFn, []string{"glBlendEquationSeparatei", "glBlendEquationSeparateiOES"}},
		{&g.colorMaskiFn, []string{"glColorMaski", "glColorMaskiOES"}},
	}
}

// loadGL binds the GL functions that the renderer uses. They are resolved through
// eglGetProcAddress (SPEC §9.1), which needs a current context on older drivers,
// so call it after makeCurrent. A function that no driver entry point provides
// gives SymbolMissing, naming it.
func loadGL(egl eglAPI) (glAPI, error) {
	g := new(glLib)
	for _, b := range g.glSymbols() {
		address := egl.getProcAddress(b.symbol)
		if address == 0 {
			return nil, errors.New(tagSymbolMissing, "the GL driver has no such function",
				"library", "eglGetProcAddress", "symbol", b.symbol)
		}
		purego.RegisterFunc(b.fptr, address)
	}
	for _, b := range g.glOptionalSymbols() {
		for _, symbol := range b.symbols {
			if address := egl.getProcAddress(symbol); address != 0 {
				purego.RegisterFunc(b.fptr, address)
				break
			}
		}
	}
	g.ids = dl.Calloc(1, 16)
	return g, nil
}

// release frees the C memory the library holds.
func (g *glLib) release() {
	if g.scratch != 0 {
		dl.Free(g.scratch)
		g.scratch, g.scratchCap = 0, 0
	}
	if g.ids != 0 {
		dl.Free(g.ids)
		g.ids = 0
	}
	g.syncs = nil
}

// put copies data into the scratch memory and returns its address; 0 for no data.
func (g *glLib) put(data []byte) uintptr {
	if len(data) == 0 {
		return 0
	}
	if len(data) > g.scratchCap {
		if g.scratch != 0 {
			dl.Free(g.scratch)
		}
		g.scratchCap = max(len(data), 2*g.scratchCap, 4096)
		g.scratch = dl.Malloc(uintptr(g.scratchCap))
	}
	copy(dl.Bytes(g.scratch, len(data)), data)
	return g.scratch
}

// int32Bytes is the memory of the values, which put copies into C memory.
func int32Bytes(v []int32) []byte {
	if len(v) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&v[0])), len(v)*4)
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// genOne calls a glGen* function for one object and returns its ID.
func (g *glLib) genOne(fn func(n int32, ids uintptr)) uint32 {
	fn(1, g.ids)
	return *(*uint32)(dl.Pointer(g.ids))
}

// deleteOne calls a glDelete* function for one ID.
func (g *glLib) deleteOne(fn func(n int32, ids uintptr), id uint32) {
	*(*uint32)(dl.Pointer(g.ids)) = id
	fn(1, g.ids)
}

func (g *glLib) getString(name uint32) string { return dl.GoString(g.getStringFn(name)) }
func (g *glLib) getStringi(name, index uint32) string {
	return dl.GoString(g.getStringiFn(name, index))
}
func (g *glLib) getInteger(name uint32) int32 {
	*(*int32)(dl.Pointer(g.ids)) = 0
	g.getIntegervFn(name, g.ids)
	return *(*int32)(dl.Pointer(g.ids))
}
func (g *glLib) getError() uint32 { return g.getErrorFn() }

func (g *glLib) viewport(x, y, w, h int32)                  { g.viewportFn(x, y, w, h) }
func (g *glLib) scissor(x, y, w, h int32)                   { g.scissorFn(x, y, w, h) }
func (g *glLib) enable(c uint32)                            { g.enableFn(c) }
func (g *glLib) disable(c uint32)                           { g.disableFn(c) }
func (g *glLib) blendFunc(src, dst uint32)                  { g.blendFuncFn(src, dst) }
func (g *glLib) blendFuncSeparate(a, b, c, d uint32)        { g.blendFuncSeparateFn(a, b, c, d) }
func (g *glLib) blendEquation(mode uint32)                  { g.blendEquationFn(mode) }
func (g *glLib) colorMask(r, gr, b, a bool)                 { g.colorMaskFn(b2u(r), b2u(gr), b2u(b), b2u(a)) }
func (g *glLib) clearColor(r, gr, b, a float32)             { g.clearColorFn(r, gr, b, a) }
func (g *glLib) clearStencil(s int32)                       { g.clearStencilFn(s) }
func (g *glLib) clear(mask uint32)                          { g.clearFn(mask) }
func (g *glLib) stencilFunc(fn uint32, ref int32, m uint32) { g.stencilFuncFn(fn, ref, m) }
func (g *glLib) stencilOp(fail, zfail, zpass uint32)        { g.stencilOpFn(fail, zfail, zpass) }
func (g *glLib) stencilMask(mask uint32)                    { g.stencilMaskFn(mask) }
func (g *glLib) pixelStorei(name uint32, v int32)           { g.pixelStoreiFn(name, v) }

func (g *glLib) createShader(kind uint32) uint32 { return g.createShaderFn(kind) }
func (g *glLib) shaderSource(shader uint32, source string) {
	str := dl.CString(source)
	defer dl.Free(str)
	// glShaderSource takes an array of string pointers; one string, null
	// terminated, so no lengths.
	*(*uintptr)(dl.Pointer(g.ids)) = str
	g.shaderSourceFn(shader, 1, g.ids, 0)
}
func (g *glLib) compileShader(shader uint32) { g.compileShaderFn(shader) }
func (g *glLib) getShaderiv(shader, name uint32) int32 {
	*(*int32)(dl.Pointer(g.ids)) = 0
	g.getShaderivFn(shader, name, g.ids)
	return *(*int32)(dl.Pointer(g.ids))
}
func (g *glLib) getShaderInfoLog(shader uint32) string {
	n := g.getShaderiv(shader, glInfoLogLength)
	return g.infoLog(n, func(size int32, length, log uintptr) { g.getShaderInfoLogFn(shader, size, length, log) })
}
func (g *glLib) deleteShader(shader uint32) { g.deleteShaderFn(shader) }
func (g *glLib) createProgram() uint32      { return g.createProgramFn() }
func (g *glLib) attachShader(p, s uint32)   { g.attachShaderFn(p, s) }
func (g *glLib) linkProgram(p uint32)       { g.linkProgramFn(p) }
func (g *glLib) getProgramiv(program, name uint32) int32 {
	*(*int32)(dl.Pointer(g.ids)) = 0
	g.getProgramivFn(program, name, g.ids)
	return *(*int32)(dl.Pointer(g.ids))
}
func (g *glLib) getProgramInfoLog(program uint32) string {
	n := g.getProgramiv(program, glInfoLogLength)
	return g.infoLog(n, func(size int32, length, log uintptr) { g.getProgramInfoLogFn(program, size, length, log) })
}

func (g *glLib) programBinaryFormats() int32 {
	*(*int32)(dl.Pointer(g.ids)) = 0
	g.getIntegervFn(glNumProgramBinaryFormats, g.ids)
	return *(*int32)(dl.Pointer(g.ids))
}

func (g *glLib) getProgramBinary(program uint32) (uint32, []byte, bool) {
	n := g.getProgramiv(program, glProgramBinaryLength)
	if n <= 0 {
		return 0, nil, false
	}
	binary := dl.Malloc(uintptr(n))
	defer dl.Free(binary)
	length, format := g.ids+8, g.ids+12
	*(*int32)(dl.Pointer(length)), *(*uint32)(dl.Pointer(format)) = 0, 0
	g.getProgramBinaryFn(program, n, length, format, binary)
	got := int(*(*int32)(dl.Pointer(length)))
	if got <= 0 || got > int(n) {
		return 0, nil, false
	}
	return *(*uint32)(dl.Pointer(format)), append([]byte(nil), dl.Bytes(binary, got)...), true
}

func (g *glLib) programBinary(program, format uint32, data []byte) {
	g.programBinaryFn(program, format, g.put(data), int32(len(data)))
}

func (g *glLib) programParameteri(program, name uint32, value int32) {
	g.programParameteriFn(program, name, value)
}

// infoLog reads an info log of up to n bytes through the callback.
func (g *glLib) infoLog(n int32, read func(size int32, length, log uintptr)) string {
	if n <= 1 {
		return ""
	}
	log := dl.Malloc(uintptr(n))
	defer dl.Free(log)
	length := g.ids + 8
	*(*int32)(dl.Pointer(length)) = 0
	read(n, length, log)
	got := int(*(*int32)(dl.Pointer(length)))
	return string(dl.Bytes(log, min(got, int(n))))
}

func (g *glLib) useProgram(p uint32)    { g.useProgramFn(p) }
func (g *glLib) deleteProgram(p uint32) { g.deleteProgramFn(p) }
func (g *glLib) getUniformLocation(program uint32, name string) int32 {
	s := dl.CString(name)
	defer dl.Free(s)
	return g.getUniformLocationFn(program, s)
}
func (g *glLib) getAttribLocation(program uint32, name string) int32 {
	s := dl.CString(name)
	defer dl.Free(s)
	return g.getAttribLocationFn(program, s)
}
func (g *glLib) uniform1i(loc, v int32)                  { g.uniform1iFn(loc, v) }
func (g *glLib) uniform1f(loc int32, v float32)          { g.uniform1fFn(loc, v) }
func (g *glLib) uniform2f(loc int32, x, y float32)       { g.uniform2fFn(loc, x, y) }
func (g *glLib) uniform3f(loc int32, x, y, z float32)    { g.uniform3fFn(loc, x, y, z) }
func (g *glLib) uniform4f(loc int32, x, y, z, w float32) { g.uniform4fFn(loc, x, y, z, w) }
func (g *glLib) uniform1fv(loc int32, v []float32) {
	g.uniform1fvFn(loc, int32(len(v)), g.put(floatBytes(v)))
}
func (g *glLib) uniform4fv(loc int32, v []float32) {
	g.uniform4fvFn(loc, int32(len(v)/4), g.put(floatBytes(v)))
}
func (g *glLib) uniformMatrix3fv(loc int32, v []float32) {
	g.uniformMatrix3fvFn(loc, int32(len(v)/9), 0, g.put(floatBytes(v)))
}
func (g *glLib) uniformMatrix4fv(loc int32, v []float32) {
	g.uniformMatrix4fvFn(loc, int32(len(v)/16), 0, g.put(floatBytes(v)))
}

func (g *glLib) genBuffer() uint32           { return g.genOne(g.genBuffersFn) }
func (g *glLib) deleteBuffer(b uint32)       { g.deleteOne(g.deleteBuffersFn, b) }
func (g *glLib) bindBuffer(target, b uint32) { g.bindBufferFn(target, b) }
func (g *glLib) bufferData(target uint32, size int, data []byte, usage uint32) {
	g.bufferDataFn(target, size, g.put(data), usage)
}
func (g *glLib) bufferSubData(target uint32, offset int, data []byte) {
	g.bufferSubDataFn(target, offset, len(data), g.put(data))
}
func (g *glLib) genVertexArray() uint32            { return g.genOne(g.genVertexArraysFn) }
func (g *glLib) deleteVertexArray(a uint32)        { g.deleteOne(g.deleteVertexArraysFn, a) }
func (g *glLib) bindVertexArray(a uint32)          { g.bindVertexArrayFn(a) }
func (g *glLib) enableVertexAttribArray(i uint32)  { g.enableVertexAttribArrayFn(i) }
func (g *glLib) disableVertexAttribArray(i uint32) { g.disableVertexAttribArrayFn(i) }
func (g *glLib) vertexAttribPointer(index uint32, size int32, kind uint32, normalized bool, stride int32, offset int) {
	g.vertexAttribPointerFn(index, size, kind, b2u(normalized), stride, uintptr(offset))
}
func (g *glLib) vertexAttribIPointer(index uint32, size int32, kind uint32, stride int32, offset int) {
	g.vertexAttribIPointerFn(index, size, kind, stride, uintptr(offset))
}
func (g *glLib) vertexAttribDivisor(index, divisor uint32)  { g.vertexAttribDivisorFn(index, divisor) }
func (g *glLib) drawArrays(mode uint32, first, count int32) { g.drawArraysFn(mode, first, count) }
func (g *glLib) drawArraysInstanced(mode uint32, first, count, instances int32) {
	g.drawArraysInstancedFn(mode, first, count, instances)
}
func (g *glLib) drawElements(mode uint32, count int32, kind uint32, offset int) {
	g.drawElementsFn(mode, count, kind, uintptr(offset))
}
func (g *glLib) drawElementsInstanced(mode uint32, count int32, kind uint32, offset int, instances int32) {
	g.drawElementsInstancedFn(mode, count, kind, uintptr(offset), instances)
}

func (g *glLib) genTexture() uint32                         { return g.genOne(g.genTexturesFn) }
func (g *glLib) deleteTexture(t uint32)                     { g.deleteOne(g.deleteTexturesFn, t) }
func (g *glLib) activeTexture(unit uint32)                  { g.activeTextureFn(unit) }
func (g *glLib) bindTexture(target, t uint32)               { g.bindTextureFn(target, t) }
func (g *glLib) texParameteri(target, name uint32, v int32) { g.texParameteriFn(target, name, v) }
func (g *glLib) texImage2D(target uint32, level, internalFormat, w, h int32, format, kind uint32, data []byte) {
	g.texImage2DFn(target, level, internalFormat, w, h, 0, format, kind, g.put(data))
}
func (g *glLib) texSubImage2D(target uint32, level, x, y, w, h int32, format, kind uint32, data []byte) {
	g.texSubImage2DFn(target, level, x, y, w, h, format, kind, g.put(data))
}
func (g *glLib) generateMipmap(target uint32) { g.generateMipmapFn(target) }
func (g *glLib) copyTexSubImage2D(target uint32, level, xo, yo, x, y, w, h int32) {
	g.copyTexSubImage2DFn(target, level, xo, yo, x, y, w, h)
}

func (g *glLib) genFramebuffer() uint32           { return g.genOne(g.genFramebuffersFn) }
func (g *glLib) deleteFramebuffer(f uint32)       { g.deleteOne(g.deleteFramebuffersFn, f) }
func (g *glLib) bindFramebuffer(target, f uint32) { g.bindFramebufferFn(target, f) }
func (g *glLib) framebufferTexture2D(target, attachment, texTarget, texture uint32, level int32) {
	g.framebufferTexture2DFn(target, attachment, texTarget, texture, level)
}
func (g *glLib) checkFramebufferStatus(target uint32) uint32 {
	return g.checkFramebufferStatusFn(target)
}
func (g *glLib) genRenderbuffer() uint32           { return g.genOne(g.genRenderbuffersFn) }
func (g *glLib) deleteRenderbuffer(r uint32)       { g.deleteOne(g.deleteRenderbuffersFn, r) }
func (g *glLib) bindRenderbuffer(target, r uint32) { g.bindRenderbufferFn(target, r) }
func (g *glLib) renderbufferStorage(target, format uint32, w, h int32) {
	g.renderbufferStorageFn(target, format, w, h)
}
func (g *glLib) framebufferRenderbuffer(target, attachment, rbTarget, rb uint32) {
	g.framebufferRenderbufferFn(target, attachment, rbTarget, rb)
}
func (g *glLib) blitFramebuffer(sx0, sy0, sx1, sy1, dx0, dy0, dx1, dy1 int32, mask, filter uint32) {
	g.blitFramebufferFn(sx0, sy0, sx1, sy1, dx0, dy0, dx1, dy1, mask, filter)
}
func (g *glLib) readPixels(x, y, w, h int32, format, kind uint32, pixels []byte) {
	mem := dl.Malloc(uintptr(len(pixels)))
	defer dl.Free(mem)
	g.readPixelsFn(x, y, w, h, format, kind, mem)
	copy(pixels, dl.Bytes(mem, len(pixels)))
}

func (g *glLib) bindBufferBase(target, index, b uint32) { g.bindBufferBaseFn(target, index, b) }
func (g *glLib) bindBufferRange(target, index, b uint32, offset, size int) {
	g.bindBufferRangeFn(target, index, b, offset, size)
}
func (g *glLib) copyBufferSubData(rt, wt uint32, ro, wo, size int) {
	g.copyBufferSubDataFn(rt, wt, ro, wo, size)
}
func (g *glLib) genSampler() uint32         { return g.genOne(g.genSamplersFn) }
func (g *glLib) deleteSampler(s uint32)     { g.deleteOne(g.deleteSamplersFn, s) }
func (g *glLib) bindSampler(unit, s uint32) { g.bindSamplerFn(unit, s) }
func (g *glLib) samplerParameteri(s, name uint32, v int32) {
	g.samplerParameteriFn(s, name, v)
}
func (g *glLib) samplerParameterf(s, name uint32, v float32) {
	g.samplerParameterfFn(s, name, v)
}
func (g *glLib) texStorage2D(target uint32, levels int32, f uint32, w, h int32) {
	g.texStorage2DFn(target, levels, f, w, h)
}
func (g *glLib) texStorage3D(target uint32, levels int32, f uint32, w, h, d int32) {
	g.texStorage3DFn(target, levels, f, w, h, d)
}
func (g *glLib) texSubImage3D(target uint32, level, x, y, z, w, h, d int32, format, kind uint32, data []byte) {
	g.texSubImage3DFn(target, level, x, y, z, w, h, d, format, kind, g.put(data))
}
func (g *glLib) texParameterf(target, name uint32, v float32) { g.texParameterfFn(target, name, v) }
func (g *glLib) renderbufferStorageMultisample(target uint32, samples int32, f uint32, w, h int32) {
	g.renderbufferStorageMultisampleFn(target, samples, f, w, h)
}
func (g *glLib) getInternalformatSamples(target, f uint32) []int32 {
	*(*int32)(dl.Pointer(g.ids)) = 0
	g.getInternalformativFn(target, f, glNumSampleCounts, 1, g.ids)
	n := *(*int32)(dl.Pointer(g.ids))
	if n <= 0 {
		return nil
	}
	mem := dl.Calloc(uintptr(n), 4)
	defer dl.Free(mem)
	g.getInternalformativFn(target, f, glSamples, n, mem)
	out := make([]int32, n)
	for i := range out {
		out[i] = *(*int32)(dl.Pointer(mem + uintptr(4*i)))
	}
	return out
}

// hasExtension finds the WebGL name of an extension (EXT_color_buffer_float) or its GL name
// (GL_EXT_color_buffer_float) in the list of the driver's extensions.
func (g *glLib) hasExtension(name string) bool {
	if name == extDrawBuffersIndexed && (g.enableiFn == nil || g.disableiFn == nil || g.blendFuncSeparateiFn == nil ||
		g.blendEquationSeparateiFn == nil || g.colorMaskiFn == nil) {
		return false
	}
	n := g.getInteger(glNumExtensions)
	for i := int32(0); i < n; i++ {
		if e := g.getStringi(glExtensions, uint32(i)); e == name || e == "GL_"+name {
			return true
		}
	}
	return false
}

func (g *glLib) getUniformBlockIndex(program uint32, name string) uint32 {
	s := dl.CString(name)
	defer dl.Free(s)
	return g.getUniformBlockIndexFn(program, s)
}
func (g *glLib) uniformBlockBinding(program, index, binding uint32) {
	g.uniformBlockBindingFn(program, index, binding)
}
func (g *glLib) uniform1ui(loc int32, v uint32) { g.uniform1uiFn(loc, v) }
func (g *glLib) framebufferTextureLayer(target, attachment, texture uint32, level, layer int32) {
	g.framebufferTextureLayerFn(target, attachment, texture, level, layer)
}
func (g *glLib) drawBuffers(bufs []uint32) {
	g.drawBuffersFn(int32(len(bufs)), g.put(uint32Bytes(bufs)))
}
func (g *glLib) readBuffer(src uint32) { g.readBufferFn(src) }
func (g *glLib) clearBufferfv(buffer uint32, drawBuffer int32, v []float32) {
	g.clearBufferfvFn(buffer, drawBuffer, g.put(floatBytes(v)))
}
func (g *glLib) clearBufferiv(buffer uint32, drawBuffer int32, v []int32) {
	g.clearBufferivFn(buffer, drawBuffer, g.put(int32Bytes(v)))
}
func (g *glLib) clearBufferuiv(buffer uint32, drawBuffer int32, v []uint32) {
	g.clearBufferuivFn(buffer, drawBuffer, g.put(uint32Bytes(v)))
}
func (g *glLib) clearBufferfi(buffer uint32, drawBuffer int32, depth float32, stencil int32) {
	g.clearBufferfiFn(buffer, drawBuffer, depth, stencil)
}
func (g *glLib) invalidateFramebuffer(target uint32, attachments []uint32) {
	g.invalidateFramebufferFn(target, int32(len(attachments)), g.put(uint32Bytes(attachments)))
}
func (g *glLib) depthFunc(fn uint32)                 { g.depthFuncFn(fn) }
func (g *glLib) depthMask(on bool)                   { g.depthMaskFn(b2u(on)) }
func (g *glLib) polygonOffset(factor, units float32) { g.polygonOffsetFn(factor, units) }
func (g *glLib) cullFace(mode uint32)                { g.cullFaceFn(mode) }
func (g *glLib) frontFace(mode uint32)               { g.frontFaceFn(mode) }
func (g *glLib) stencilFuncSeparate(face, fn uint32, ref int32, mask uint32) {
	g.stencilFuncSeparateFn(face, fn, ref, mask)
}
func (g *glLib) stencilOpSeparate(face, fail, zfail, zpass uint32) {
	g.stencilOpSeparateFn(face, fail, zfail, zpass)
}
func (g *glLib) stencilMaskSeparate(face, mask uint32) { g.stencilMaskSeparateFn(face, mask) }
func (g *glLib) blendEquationSeparate(modeRGB, modeAlpha uint32) {
	g.blendEquationSeparateFn(modeRGB, modeAlpha)
}
func (g *glLib) blendColor(r, gr, b, a float32) { g.blendColorFn(r, gr, b, a) }
func (g *glLib) enablei(c, i uint32) {
	if g.enableiFn != nil {
		g.enableiFn(c, i)
	}
}
func (g *glLib) disablei(c, i uint32) {
	if g.disableiFn != nil {
		g.disableiFn(c, i)
	}
}
func (g *glLib) blendFuncSeparatei(buf, srcRGB, dstRGB, srcAlpha, dstAlpha uint32) {
	if g.blendFuncSeparateiFn != nil {
		g.blendFuncSeparateiFn(buf, srcRGB, dstRGB, srcAlpha, dstAlpha)
	}
}
func (g *glLib) blendEquationSeparatei(buf, modeRGB, modeAlpha uint32) {
	if g.blendEquationSeparateiFn != nil {
		g.blendEquationSeparateiFn(buf, modeRGB, modeAlpha)
	}
}
func (g *glLib) colorMaski(buf uint32, r, gr, b, a bool) {
	if g.colorMaskiFn != nil {
		g.colorMaskiFn(buf, b2u(r), b2u(gr), b2u(b), b2u(a))
	}
}

func (g *glLib) fenceSync() uint32 {
	sync := g.fenceSyncFn(glSyncGPUCommandsComplete, 0)
	if sync == 0 {
		return 0
	}
	if g.syncs == nil {
		g.syncs = map[uint32]uintptr{}
	}
	g.nextSync++
	if g.nextSync == 0 {
		g.nextSync = 1
	}
	g.syncs[g.nextSync] = sync
	return g.nextSync
}

func (g *glLib) clientWaitSync(sync uint32) (signaled, failed bool) {
	s, ok := g.syncs[sync]
	if !ok {
		return false, true
	}
	switch g.clientWaitSyncFn(s, 0, 0) {
	case glAlreadySignaled, glConditionSatisfied:
		return true, false
	case glWaitFailed:
		return false, true
	}
	return false, false
}

func (g *glLib) deleteSync(sync uint32) {
	if s, ok := g.syncs[sync]; ok {
		g.deleteSyncFn(s)
		delete(g.syncs, sync)
	}
}

// getBufferSubData maps the range for reading (GL ES has no glGetBufferSubData) and copies it.
func (g *glLib) getBufferSubData(target uint32, offset int, dst []byte) {
	if len(dst) == 0 {
		return
	}
	mem := g.mapBufferRangeFn(target, offset, len(dst), glMapReadBit)
	if mem == 0 {
		return
	}
	copy(dst, dl.Bytes(mem, len(dst)))
	g.unmapBufferFn(target)
}

// The pixel buffer variants pass the offset where the pointer to the pixels goes: with a pixel
// buffer bound, GL reads the pointer as an offset into it.
func (g *glLib) readPixelsToBuffer(x, y, w, h int32, format, kind uint32, offset int) {
	g.readPixelsFn(x, y, w, h, format, kind, uintptr(offset))
}
func (g *glLib) texSubImage2DFromBuffer(target uint32, level, x, y, w, h int32, format, kind uint32, offset int) {
	g.texSubImage2DFn(target, level, x, y, w, h, format, kind, uintptr(offset))
}
func (g *glLib) texSubImage3DFromBuffer(target uint32, level, x, y, z, w, h, d int32, format, kind uint32, offset int) {
	g.texSubImage3DFn(target, level, x, y, z, w, h, d, format, kind, uintptr(offset))
}

func (g *glLib) flush()  { g.flushFn() }
func (g *glLib) finish() { g.finishFn() }
