package main

import (
	"regexp"

	cube "github.com/rm4n0s/glutter/examples/gpu-triangle/shaders"
	"github.com/rm4n0s/glutter/gpu"
	v3d "github.com/rm4n0s/glutter/viewport3d/shaders"
)

// glslShaders are the shaders whose GLSL ES 3.00 the mode glsl compiles in the browser (step 67.1, SPEC
// §27.13): those of viewport3d and of examples/gpu-triangle.
func glslShaders() []*gpu.Shader {
	return []*gpu.Shader{
		v3d.Env, v3d.EnvRender, v3d.Grid, v3d.Line, v3d.Mesh, v3d.Pbr, v3d.PbrTex, v3d.Pick, v3d.Point, v3d.Section, v3d.Select, v3d.Shadow, v3d.ShadowTex, v3d.Tonemap,
		cube.Cube,
	}
}

// glslVarying is a declaration that passes a value from the vertex stage to the fragment stage in naga's
// GLSL: `smooth out vec3 _vs2fs_location0;` in the one and `smooth in vec3 _vs2fs_location0;` in the other.
var glslVarying = regexp.MustCompile(`(?m)^((?:flat|smooth|centroid|noperspective)[ \w]*?) (in|out) (\w+) (_vs2fs_location\d+);$`)

// glslPairs are the pairs of a vertex and a fragment entry point of the shader that a pipeline may join: each
// value the fragment entry takes, the vertex entry gives, with the same type and interpolation (WebGPU's own
// rule for the inter-stage variables). Only those are linked: a pair that WebGPU would refuse too is no test of
// the GLSL.
func glslPairs(s *gpu.Shader) [][2]gpu.EntryPoint {
	var out [][2]gpu.EntryPoint
	for _, v := range s.Entries {
		if v.Stage != gpu.ShaderStageVertex || v.GLSL == "" {
			continue
		}
		gives := map[string]bool{}
		for _, m := range glslVarying.FindAllStringSubmatch(v.GLSL, -1) {
			if m[2] == "out" {
				gives[m[1]+" "+m[3]+" "+m[4]] = true
			}
		}
		for _, f := range s.Entries {
			if f.Stage != gpu.ShaderStageFragment || f.GLSL == "" {
				continue
			}
			ok := true
			for _, m := range glslVarying.FindAllStringSubmatch(f.GLSL, -1) {
				if m[2] == "in" && !gives[m[1]+" "+m[3]+" "+m[4]] {
					ok = false
					break
				}
			}
			if ok {
				out = append(out, [2]gpu.EntryPoint{v, f})
			}
		}
	}
	return out
}
