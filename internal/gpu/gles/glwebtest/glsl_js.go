//go:build js && wasm

package main

import (
	"strings"
	"syscall/js"

	"github.com/rm4n0s/glutter/gpu"
)

// glslEntries are the entry points of the shader that have GLSL.
func glslEntries(s *gpu.Shader) []gpu.EntryPoint {
	var out []gpu.EntryPoint
	for _, e := range s.Entries {
		if strings.TrimSpace(e.GLSL) != "" {
			out = append(out, e)
		}
	}
	return out
}

// glslCompiled is what the browser said of one GLSL text.
type glslCompiled struct {
	Shader string `json:"shader"`
	Entry  string `json:"entry"`
	OK     bool   `json:"ok"`
	Log    string `json:"log"`
}

// glslLinked is what the browser said of one program of a vertex and a fragment entry point.
type glslLinked struct {
	Shader   string `json:"shader"`
	Vertex   string `json:"vertex"`
	Fragment string `json:"fragment"`
	OK       bool   `json:"ok"`
	Log      string `json:"log"`
}

// glslResult is the result of the mode glsl.
type glslResult struct {
	Renderer string         `json:"renderer"`
	Compiled []glslCompiled `json:"compiled"`
	Linked   []glslLinked   `json:"linked"`
	Error    string         `json:"error"`
}

// compileGLSL has the browser's WebGL 2 compile every GLSL text of the shaders of viewport3d and
// examples/gpu-triangle, and link each pair of a vertex and a fragment entry point that a pipeline may join
// (step 67.1, SPEC §27.13). It calls WebGL itself, with no renderer: the text is what is tested.
func compileGLSL() glslResult {
	var res glslResult
	canvas := newCanvas(0, 16, 16)
	defer canvas.Call("remove")
	gl := canvas.Call("getContext", "webgl2")
	if gl.IsNull() || gl.IsUndefined() {
		res.Error = "the browser gave no WebGL 2 context"
		return res
	}
	res.Renderer = gl.Call("getParameter", gl.Get("VERSION")).String()
	compile := func(e gpu.EntryPoint) (js.Value, bool, string) {
		kind := gl.Get("VERTEX_SHADER")
		if e.Stage == gpu.ShaderStageFragment {
			kind = gl.Get("FRAGMENT_SHADER")
		}
		sh := gl.Call("createShader", kind)
		gl.Call("shaderSource", sh, e.GLSL)
		gl.Call("compileShader", sh)
		ok := gl.Call("getShaderParameter", sh, gl.Get("COMPILE_STATUS")).Truthy()
		return sh, ok, gl.Call("getShaderInfoLog", sh).String()
	}
	for _, s := range glslShaders() {
		for _, e := range glslEntries(s) {
			sh, ok, log := compile(e)
			gl.Call("deleteShader", sh)
			res.Compiled = append(res.Compiled, glslCompiled{Shader: s.Name, Entry: e.Name, OK: ok, Log: log})
		}
		for _, p := range glslPairs(s) {
			vs, okV, logV := compile(p[0])
			fs, okF, logF := compile(p[1])
			l := glslLinked{Shader: s.Name, Vertex: p[0].Name, Fragment: p[1].Name}
			if okV && okF {
				prog := gl.Call("createProgram")
				gl.Call("attachShader", prog, vs)
				gl.Call("attachShader", prog, fs)
				gl.Call("linkProgram", prog)
				l.OK = gl.Call("getProgramParameter", prog, gl.Get("LINK_STATUS")).Truthy()
				l.Log = gl.Call("getProgramInfoLog", prog).String()
				gl.Call("deleteProgram", prog)
			} else {
				l.Log = "did not compile: " + logV + logF
			}
			gl.Call("deleteShader", vs)
			gl.Call("deleteShader", fs)
			res.Linked = append(res.Linked, l)
		}
	}
	return res
}
