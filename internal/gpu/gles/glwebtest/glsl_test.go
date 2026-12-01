package main

import (
	"testing"

	"github.com/rm4n0s/glutter/gpu"
)

// TestGLSLPairs: a pair is linked when the fragment entry takes nothing that the vertex entry does not give with
// the same type and interpolation.
func TestGLSLPairs(t *testing.T) {
	const head = "#version 300 es\n"
	vs := gpu.EntryPoint{Name: "vs", Stage: gpu.ShaderStageVertex, GLSL: head + "smooth out vec3 _vs2fs_location0;\nflat out uint _vs2fs_location1;\n"}
	tests := []struct {
		name string
		fs   string
		want bool
	}{
		{"takes all", "smooth in vec3 _vs2fs_location0;\nflat in uint _vs2fs_location1;\n", true},
		{"takes fewer", "flat in uint _vs2fs_location1;\n", true},
		{"takes nothing", "", true},
		{"takes one the vertex does not give", "smooth in vec3 _vs2fs_location2;\n", false},
		{"another type", "smooth in vec4 _vs2fs_location0;\n", false},
		{"another interpolation", "flat in vec3 _vs2fs_location0;\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &gpu.Shader{Entries: []gpu.EntryPoint{vs, {Name: "fs", Stage: gpu.ShaderStageFragment, GLSL: head + tt.fs},
				{Name: "none", Stage: gpu.ShaderStageFragment, GLSLUnsupported: "storage buffer"}}}
			if got := len(glslPairs(s)) == 1; got != tt.want {
				t.Errorf("linked = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestGLSLShadersHaveTexts: every vertex and fragment entry point of the shaders the browser test compiles has
// a text or a reason, and every entry with a text is in some pair, except fs_pbr: its vertex entry, vs_pbr,
// reads storage buffers and has no GLSL until step 67.9 (the browser compiles fs_pbr alone).
func TestGLSLShadersHaveTexts(t *testing.T) {
	alone := map[string]bool{"pbr fs_pbr": true}
	for _, s := range glslShaders() {
		paired := map[string]bool{}
		for _, p := range glslPairs(s) {
			paired[p[0].Name], paired[p[1].Name] = true, true
		}
		for _, e := range s.Entries {
			if e.Stage == gpu.ShaderStageCompute {
				continue
			}
			if (e.GLSL == "") == (e.GLSLUnsupported == "") {
				t.Errorf("%s %s: GLSL %d bytes, GLSLUnsupported %q: want exactly one", s.Name, e.Name, len(e.GLSL), e.GLSLUnsupported)
			}
			if e.GLSL != "" && !paired[e.Name] && !alone[s.Name+" "+e.Name] {
				t.Errorf("%s %s has GLSL that no pair links", s.Name, e.Name)
			}
		}
	}
}
