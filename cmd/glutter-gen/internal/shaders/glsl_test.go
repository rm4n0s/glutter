package shaders

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

// nagaStyleGLSL writes, for an entry point of a WGSL module the parser accepts, the GLSL ES 3.00 in the shape
// naga 30 gives it: a uniform block for each uniform buffer the entry reads and a sampler uniform for each
// texture.
func nagaStyleGLSL(t *testing.T, src, entry string) string {
	t.Helper()
	m, err := Parse(src, true)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("#version 300 es\n\nprecision highp float;\nprecision highp int;\n\n")
	for _, e := range m.Entries {
		if e.Name != entry {
			continue
		}
		stage, suffix := "Vertex", "vs"
		if e.Stage == "Fragment" {
			stage, suffix = "Fragment", "fs"
		}
		for i, bd := range e.Bindings {
			name := "_group_" + strconv.Itoa(bd.Group) + "_binding_" + strconv.Itoa(bd.Binding) + "_" + suffix
			switch bd.Kind {
			case KindUniform:
				b.WriteString("layout(std140) uniform T_block_" + strconv.Itoa(i) + stage + " { T " + name + "; };\n\n")
			case KindTexture:
				b.WriteString("uniform highp sampler2D " + name + ";\n\n")
			}
		}
		b.WriteString("void main() {\n    return;\n}\n")
	}
	return b.String()
}

// glslEntryOf parses the WGSL and returns the reason and the samplers that glslUnsupported gives its entry.
func glslEntryOf(t *testing.T, src, entry string) (string, map[[2]int][2]int) {
	t.Helper()
	m, err := Parse(src, true)
	if err != nil {
		t.Fatal(err)
	}
	stripped := stripComments(src)
	bodies, err := functionBodies(stripped)
	if err != nil {
		t.Fatal(err)
	}
	structs := map[string]string{}
	for _, st := range structDecl.FindAllStringSubmatch(stripped, -1) {
		structs[st[1]] = st[2]
	}
	for _, e := range m.Entries {
		if e.Name == entry {
			return glslUnsupported(m, e, bodies, structs)
		}
	}
	t.Fatalf("no entry %s", entry)
	return "", nil
}

const glslDecls = `
struct U { k: vec4<f32> }
@group(0) @binding(0) var<uniform> u: U;
@group(1) @binding(0) var tex: texture_2d<f32>;
@group(1) @binding(1) var samp_a: sampler;
@group(1) @binding(2) var samp_b: sampler;
@group(1) @binding(3) var plain: texture_2d<f32>;
@group(2) @binding(0) var<storage, read> items: array<vec4<f32>>;
@group(2) @binding(1) var out_tex: texture_storage_2d<rgba8unorm, write>;
`

func TestGLSLUnsupported(t *testing.T) {
	tests := []struct {
		name, src, entry string
		reason           string
		samplers         map[[2]int][2]int
	}{
		{"a uniform", `@vertex fn vs() -> @builtin(position) vec4<f32> { return u.k; }`, "vs", "", map[[2]int][2]int{}},
		{"a texture with its sampler", `@fragment fn fs() -> @location(0) vec4<f32> { return textureSample(tex, samp_a, vec2<f32>(0.5)); }`,
			"fs", "", map[[2]int][2]int{{1, 0}: {1, 1}}},
		{"a sampler in a function the entry calls", `fn read() -> vec4<f32> { return textureSampleLevel(tex, samp_b, vec2<f32>(0.5), 0.0); }
@fragment fn fs() -> @location(0) vec4<f32> { return read(); }`, "fs", "", map[[2]int][2]int{{1, 0}: {1, 2}}},
		{"a texture read only with textureLoad", `@fragment fn fs() -> @location(0) vec4<f32> { return textureLoad(plain, vec2<i32>(0, 0), 0) * f32(textureDimensions(plain).x); }`,
			"fs", "", map[[2]int][2]int{}},
		{"textureGather with a component", `@fragment fn fs() -> @location(0) vec4<f32> { return textureGather(1, tex, samp_a, vec2<f32>(0.5)); }`,
			"fs", "", map[[2]int][2]int{{1, 0}: {1, 1}}},
		{"one texture with one sampler twice", `@fragment fn fs() -> @location(0) vec4<f32> { return textureSample(tex, samp_a, vec2<f32>(0.5)) + textureSample(tex, samp_a, vec2<f32>(0.2)); }`,
			"fs", "", map[[2]int][2]int{{1, 0}: {1, 1}}},
		{"a storage buffer", `@vertex fn vs(@builtin(vertex_index) i: u32) -> @builtin(position) vec4<f32> { return items[i]; }`, "vs", glslNoStorageBuffer, nil},
		{"a storage texture", `@compute @workgroup_size(1) fn cs() { textureStore(out_tex, vec2<i32>(0, 0), vec4<f32>(1.0)); }
@fragment fn fs() -> @location(0) vec4<f32> { textureStore(out_tex, vec2<i32>(0, 0), vec4<f32>(1.0)); return vec4<f32>(1.0); }`, "fs", glslNoStorageTexture, nil},
		{"one texture with two samplers", `@fragment fn fs() -> @location(0) vec4<f32> { return textureSample(tex, samp_a, vec2<f32>(0.5)) + textureSample(tex, samp_b, vec2<f32>(0.5)); }`,
			"fs", glslTwoSamplers, nil},
		{"a texture passed to a function", `fn read(t: texture_2d<f32>, s: sampler) -> vec4<f32> { return textureSample(t, s, vec2<f32>(0.5)); }
@fragment fn fs() -> @location(0) vec4<f32> { return read(tex, samp_a); }`, "fs", glslPassedTexture, nil},
		{"sample_index", `@fragment fn fs(@builtin(sample_index) s: u32) -> @location(0) vec4<f32> { return vec4<f32>(f32(s)); }`, "fs", glslPerSample, nil},
		{"sample_mask in a struct", `struct In { @builtin(sample_mask) m: u32 }
@fragment fn fs(i: In) -> @location(0) vec4<f32> { return vec4<f32>(f32(i.m)); }`, "fs", glslPerSample, nil},
		{"an input interpolated per sample", `struct In { @location(0) @interpolate(perspective, sample) v: f32 }
@fragment fn fs(i: In) -> @location(0) vec4<f32> { return vec4<f32>(i.v); }`, "fs", glslPerSample, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason, samplers := glslEntryOf(t, glslDecls+tt.src, tt.entry)
			if reason != tt.reason {
				t.Errorf("reason = %q, want %q", reason, tt.reason)
			}
			if tt.reason == "" && !reflect.DeepEqual(samplers, tt.samplers) {
				t.Errorf("samplers = %v, want %v", samplers, tt.samplers)
			}
		})
	}
}

func TestCallArgs(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"a, b, c) + 1", []string{"a", "b", "c"}},
		{"tex, s, vec2<f32>(x, y), arr[1, 2]) more", []string{"tex", "s", "vec2<f32>(x, y)", "arr[1, 2]"}},
		{") x", nil},
		{"unclosed", nil},
	}
	for _, tt := range tests {
		if got := callArgs(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("callArgs(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// glslShader is a module with a uniform that both stages read, a texture with its sampler, a texture that only
// textureLoad reads, a vertex entry that reads instance_index and one that reads a storage buffer.
const glslShader = `struct Frame { mvp: mat4x4<f32>, tint: vec4<f32> }
@group(0) @binding(0) var<uniform> frame: Frame;
@group(0) @binding(1) var color: texture_2d<f32>;
@group(0) @binding(2) var smp: sampler;
@group(0) @binding(3) var ids: texture_2d<u32>;
@group(1) @binding(0) var<storage, read> offsets: array<vec4<f32>>;

struct Out { @builtin(position) pos: vec4<f32>, @location(0) uv: vec2<f32> }

@vertex fn vs_main(@location(0) p: vec2<f32>, @builtin(instance_index) i: u32) -> Out {
	var o: Out;
	o.pos = frame.mvp * vec4<f32>(p + vec2<f32>(f32(i)), 0.0, 1.0);
	o.uv = p;
	return o;
}

@vertex fn vs_storage(@location(0) p: vec2<f32>, @builtin(instance_index) i: u32) -> Out {
	var o: Out;
	o.pos = frame.mvp * (vec4<f32>(p, 0.0, 1.0) + offsets[i]);
	o.uv = p;
	return o;
}

@fragment fn fs_main(in: Out) -> @location(0) vec4<f32> {
	let id = textureLoad(ids, vec2<i32>(in.pos.xy), 0).x;
	return textureSample(color, smp, in.uv) * frame.tint + vec4<f32>(f32(id));
}
`

// TestGLSLWithNaga runs the real naga over glslShader and checks the names it gives each binding, the sampler of
// each texture and the reason of the entry it cannot write.
func TestGLSLWithNaga(t *testing.T) {
	naga := appNaga(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "glsl.wgsl"), []byte(glslShader), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := compile(filepath.Join(dir, "glsl.wgsl"), t.TempDir(), filepath.Join(t.TempDir(), "glsl.spv"), naga, true, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	vs, fs, st := c.glsl["vs_main"], c.glsl["fs_main"], c.glsl["vs_storage"]
	if st.text != "" || st.unsupported != glslNoStorageBuffer {
		t.Errorf("vs_storage: text %d bytes, unsupported %q; want no text and %q", len(st.text), st.unsupported, glslNoStorageBuffer)
	}
	for _, want := range []string{"#version 300 es", "uniform uint naga_vs_first_instance;", "gl_Position.yz = vec2(-gl_Position.y, gl_Position.z * 2.0 - gl_Position.w);"} {
		if !strings.Contains(vs.text, want) {
			t.Errorf("the GLSL of vs_main lacks %q:\n%s", want, vs.text)
		}
	}
	if !strings.HasPrefix(vs.names[[2]int{0, 0}], "Frame_block_") || !strings.HasSuffix(vs.names[[2]int{0, 0}], "Vertex") {
		t.Errorf("the vertex block of frame is %q", vs.names[[2]int{0, 0}])
	}
	if len(vs.names) != 1 {
		t.Errorf("vs_main names %v, want only frame", vs.names)
	}
	wantFS := map[[2]int]string{{0, 1}: "_group_0_binding_1_fs", {0, 3}: "_group_0_binding_3_fs"}
	for k, v := range wantFS {
		if fs.names[k] != v {
			t.Errorf("fs_main names %v as %q, want %q", k, fs.names[k], v)
		}
	}
	if n := fs.names[[2]int{0, 0}]; !strings.HasPrefix(n, "Frame_block_") || !strings.HasSuffix(n, "Fragment") {
		t.Errorf("the fragment block of frame is %q", n)
	}
	if !reflect.DeepEqual(fs.samplers, map[[2]int][2]int{{0, 1}: {0, 2}}) {
		t.Errorf("fs_main samplers = %v, want color read with smp only", fs.samplers)
	}
}

// TestGLSLErrors makes naga's GLSL (the fake's) wrong in each way the generator finds, and checks the tag and
// the route of each error.
func TestGLSLErrors(t *testing.T) {
	const shader = `struct U { k: vec4<f32> }
@group(0) @binding(0) var<uniform> u: U;
@group(0) @binding(1) var tex: texture_2d<f32>;
@group(0) @binding(2) var smp: sampler;
@vertex fn vs_main() -> @builtin(position) vec4<f32> { return u.k; }
@fragment fn fs_main() -> @location(0) vec4<f32> { return textureSample(tex, smp, vec2<f32>(0.5)); }
`
	tests := []struct {
		name  string
		edit  func(string) string
		tag   string
		route string
	}{
		{"a carriage return", func(s string) string { return s + "\r\n" }, tagShadersGLSLUnexpected, "GenerateApp->compile->glslOf->readGLSL.ShadersGLSLUnexpected"},
		{"an extension", func(s string) string {
			return strings.Replace(s, "precision highp float;", "#extension GL_OES_sample_variables : require\nprecision highp float;", 1)
		},
			tagShadersGLSLUnexpected, "GenerateApp->compile->glslOf->readGLSL.ShadersGLSLUnexpected"},
		{"a uniform of an unknown form", func(s string) string { return s + "uniform vec4 stray;\n" }, tagShadersGLSLUnexpected, "GenerateApp->compile->glslOf->readGLSL.ShadersGLSLUnexpected"},
		{"a resource named but not declared", func(s string) string { return s + "// _group_3_binding_0_fs\n" }, tagShadersGLSLUnexpected, "GenerateApp->compile->glslOf->readGLSL.ShadersGLSLUnexpected"},
		{"a binding declared twice", func(s string) string {
			return strings.Replace(s, "uniform highp sampler2D _group_0_binding_1_fs;", "uniform highp sampler2D _group_0_binding_1_fs;\nuniform highp sampler2D _group_0_binding_1_fs;", 1)
		}, tagShadersGLSLUnexpected, "GenerateApp->compile->glslOf->readGLSL.ShadersGLSLUnexpected"},
		{"a missing declaration", func(s string) string {
			return strings.Replace(s, "uniform highp sampler2D _group_0_binding_1_fs;", "", 1)
		},
			tagShadersGLSLMismatch, "GenerateApp->compile->glslOf->checkGLSL.ShadersGLSLMismatch"},
		{"a declaration the entry does not read", func(s string) string { return s + "uniform highp sampler2D _group_0_binding_2_fs;\n" },
			tagShadersGLSLMismatch, "GenerateApp->compile->glslOf->checkGLSL.ShadersGLSLMismatch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.wgsl"), []byte(shader), 0o644); err != nil {
				t.Fatal(err)
			}
			// The fragment entry's text is the one made wrong; the vertex entry's stays right.
			naga := &fakeNaga{t: t, version: "1", glslEdit: func(s string) string {
				if strings.Contains(s, "_fs;") {
					return tt.edit(s)
				}
				return s
			}}
			err := GenerateApp(dir, t.TempDir(), naga, AppOptions{})
			wantAppRoute(t, err, tt.tag, tt.route)
		})
	}
}

// TestGLSLInvalid puts a glslangValidator that refuses everything on the PATH: the error is ShadersGLSLInvalid
// with its output.
func TestGLSLInvalid(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\necho 'ERROR: 0:1: refused'\nexit 2\n"
	if err := os.WriteFile(filepath.Join(bin, glslang), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	const shader = `struct U { x: f32 }
` + tinyShader
	if err := os.WriteFile(filepath.Join(dir, "a.wgsl"), []byte(shader), 0o644); err != nil {
		t.Fatal(err)
	}
	err := GenerateApp(dir, t.TempDir(), &fakeNaga{t: t, version: "1"}, AppOptions{ValidateGLSL: validateWithGlslang})
	wantAppRoute(t, err, tagShadersGLSLInvalid, "GenerateApp->compile->glslOf->validateWithGlslang.ShadersGLSLInvalid")
	appErr, _ := errors.FromError(err)
	if out, _ := appErr.Metadata["output"].(string); !strings.Contains(out, "refused") {
		t.Errorf("the error does not carry the validator's output: %v", appErr.Metadata)
	}
}

// TestGLSLValidationIsOptional: without glslangValidator on the PATH nothing is checked.
func TestGLSLValidationIsOptional(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := validateWithGlslang("missing.vert", "vert"); err != nil {
		t.Fatal(err)
	}
}

// TestGLSLOnlyForGPUShaders: the 2D renderer's shaders (glutter-gen shaders without -gpu) get no GLSL, and naga
// is not asked for any.
func TestGLSLOnlyForGPUShaders(t *testing.T) {
	naga := &fakeNaga{t: t, version: "1"}
	out := t.TempDir()
	if err := Generate(defaultPackage, writeShaders(t, map[string]string{"a.wgsl": tinyShader}), out, naga, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range naga.calls {
		if strings.Contains(c, ":glsl") {
			t.Errorf("naga was asked for GLSL: %v", naga.calls)
		}
	}
	data, err := os.ReadFile(filepath.Join(out, generated))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "GLSL") {
		t.Error("the 2D shaders have GLSL fields")
	}

	naga = &fakeNaga{t: t, version: "1"}
	if err := Generate("devicetest", writeShaders(t, map[string]string{"a.wgsl": tinyShader}), out, naga, true); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(naga.calls, []string{"a.wgsl", "a.wgsl:hlsl", "a.wgsl:msl", "a.wgsl:glsl:vs_main", "a.wgsl:glsl:fs_main"}) {
		t.Errorf("naga ran %v, want the GLSL of each entry point after the MSL", naga.calls)
	}
	data, err = os.ReadFile(filepath.Join(out, generated))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "GLSL: `#version 300 es") || !strings.Contains(string(data), `GLName: "T_block_0Vertex"`) {
		t.Errorf("the -gpu shaders lack their GLSL:\n%s", data)
	}
}
