package shaders

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
)

// naga writes GLSL ES 3.00 for one entry point of a WGSL module at a time (`--profile es300 --entry-point e
// --compact`),
// the text that WebGL 2 compiles (SPEC §27.13). A GL program has no groups and bindings: naga names a uniform
// block `<Type>_block_<n><Stage>` with one member `_group_<g>_binding_<b>_<vs|fs>`, and a texture one sampler
// uniform `_group_<g>_binding_<b>_<vs|fs>` that holds the texture and the sampler it is read with together.
// This file decides which entry points GLSL ES 3.00 cannot express, has naga write the others, reads the names
// of the declarations, finds the sampler of each texture in the WGSL, and checks the text against the entry
// point. naga's coordinate-space adjustment stays on: the vertex shader flips y and remaps z (SPEC §27.13).

// The reasons why an entry point has no GLSL (EntryPoint.GLSLUnsupported). A compute entry point has neither
// a text nor a reason: WebGL 2 has no compute (Features.Compute).
const (
	glslNoStorageBuffer  = "storage buffer"
	glslNoStorageTexture = "storage texture"
	glslTwoSamplers      = "texture with two samplers"
	glslPassedTexture    = "texture passed to a function"
	glslPerSample        = "per-sample shading"
)

// glslEntry is what glslOf makes of one entry point.
type glslEntry struct {
	// text is the GLSL ES 3.00; "" when unsupported is set or the entry is a compute entry.
	text string
	// unsupported is why there is no text (one of the glslNo... reasons).
	unsupported string
	// names maps a binding (group, binding) to the name a GL program finds it by: the uniform block of a
	// uniform buffer, the sampler uniform of a texture.
	names map[[2]int]string
	// samplers maps a texture (group, binding) to the sampler (group, binding) the entry reads it with; a
	// texture read only with textureLoad and the like has none.
	samplers map[[2]int][2]int
}

var (
	// glslBlock is naga's declaration of a uniform buffer.
	glslBlock = regexp.MustCompile(`^layout\(std140\) uniform (\w+) \{ [\w ]+ _group_(\d+)_binding_(\d+)_(?:vs|fs)(?:\[\d+\])?; \};$`)
	// glslSampler is naga's declaration of a texture and its sampler.
	glslSampler = regexp.MustCompile(`^uniform highp (?:[iu]?sampler(?:2D|2DArray|3D|Cube)) (_group_(\d+)_binding_(\d+)_(?:vs|fs));$`)
	// glslFirstInstance is the uniform that naga adds to a vertex shader that reads instance_index: the first
	// instance of the draw, which gl_InstanceID leaves out. The device sets it.
	glslFirstInstance = "uniform uint naga_vs_first_instance;"
	// glslBindingName is any name of a resource in the text.
	glslBindingName = regexp.MustCompile(`_group_(\d+)_binding_(\d+)_(?:vs|fs)\b`)
	// glslSampleCalls are the builtins that read a texture with a sampler: the texture is the first argument
	// and the sampler the second (textureGather's are the second and third when it starts with a component).
	// glslTextureOnly are those that take a texture without a sampler.
	glslSampleCalls  = []string{"textureSample", "textureSampleLevel", "textureSampleBias", "textureSampleGrad", "textureSampleCompare", "textureSampleCompareLevel", "textureSampleBaseClampToEdge", "textureGather", "textureGatherCompare"}
	glslTextureOnly  = []string{"textureLoad", "textureDimensions", "textureNumLevels", "textureNumLayers"}
	glslCall         = regexp.MustCompile(`\b(\w+)\s*\(`)
	glslInterpSample = regexp.MustCompile(`@interpolate\([^)]*\bsample\s*\)`)
)

// glslUnsupported returns why GLSL ES 3.00 cannot express the entry point e of the module m, read from the
// WGSL src (comments stripped) and its function bodies; "" when it can. It also returns the sampler that
// each texture of the entry is read with.
func glslUnsupported(m Module, e Entry, bodies map[string]string, structs map[string]string) (string, map[[2]int][2]int) {
	for _, b := range e.Bindings {
		switch b.Kind {
		case KindStorageRO, KindStorage:
			return glslNoStorageBuffer, nil
		case KindStorageTexture:
			return glslNoStorageTexture, nil
		}
	}
	head := bodies[e.Name]
	if i := strings.IndexByte(head, '{'); i >= 0 {
		head = head[:i]
	}
	if takesBuiltin(bodies[e.Name], structs, "sample_index") || takesBuiltin(bodies[e.Name], structs, "sample_mask") || glslInterpSample.MatchString(head) {
		return glslPerSample, nil
	}
	for st, body := range structs {
		if regexp.MustCompile(`\b`+regexp.QuoteMeta(st)+`\b`).MatchString(head) && glslInterpSample.MatchString(body) {
			return glslPerSample, nil
		}
	}
	kinds := map[string]Binding{}
	for _, b := range m.Bindings {
		if b.Kind == KindTexture || b.Kind == KindSampler {
			kinds[b.Name] = b
		}
	}
	samplers := map[[2]int][2]int{}
	reach := reachable(e.Name, bodies)
	sort.Strings(reach)
	for _, fn := range reach {
		body := bodies[fn]
		// The uses of a texture or a sampler that are not where a builtin takes it are a function call that
		// passes it on: the generator would not see the sampler that the callee reads it with.
		builtinUses := map[string]int{}
		for _, loc := range glslCall.FindAllStringSubmatchIndex(body, -1) {
			name := body[loc[2]:loc[3]]
			args := callArgs(body[loc[1]:])
			switch {
			case contains(glslSampleCalls, name):
				ti := 0
				if name == "textureGather" && len(args) > 0 {
					if _, ok := kinds[args[0]]; !ok {
						ti = 1
					}
				}
				if len(args) < ti+2 {
					continue
				}
				tex, okT := kinds[args[ti]]
				smp, okS := kinds[args[ti+1]]
				if !okT || !okS || tex.Kind != KindTexture || smp.Kind != KindSampler {
					continue
				}
				builtinUses[tex.Name]++
				builtinUses[smp.Name]++
				key, val := [2]int{tex.Group, tex.Binding}, [2]int{smp.Group, smp.Binding}
				if old, ok := samplers[key]; ok && old != val {
					return glslTwoSamplers, nil
				}
				samplers[key] = val
			case contains(glslTextureOnly, name):
				if len(args) > 0 {
					if tex, ok := kinds[args[0]]; ok && tex.Kind == KindTexture {
						builtinUses[tex.Name]++
					}
				}
			}
		}
		for name := range kinds {
			uses := len(regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).FindAllStringIndex(body, -1))
			if uses > builtinUses[name] {
				return glslPassedTexture, nil
			}
		}
	}
	return "", samplers
}

// callArgs splits the arguments of a call whose text starts just after the opening parenthesis, at the
// commas outside nested parentheses and brackets, each trimmed.
func callArgs(s string) []string {
	var args []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth == 0 {
				if a := strings.TrimSpace(s[start:i]); a != "" || len(args) > 0 {
					args = append(args, a)
				}
				return args
			}
			depth--
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return args
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// glslOf has naga write the GLSL ES 3.00 of the entry point e of the module m, whose expanded WGSL is in the
// file expanded and whose text without comments is src, and reads and checks it. tmp is a directory for
// naga's output. An entry that GLSL ES 3.00 cannot express gets its reason, and naga does not run.
//
// validate, when not nil, checks the text written to a file (glslangValidator; stage is "vert" or "frag").
func glslOf(m Module, e Entry, src string, naga Compiler, expanded, tmp string, validate func(file, stage string) error) (glslEntry, error) {
	if e.Stage == "Compute" {
		return glslEntry{}, nil
	}
	bodies, err := functionBodies(src)
	if err != nil {
		return glslEntry{}, err
	}
	structs := map[string]string{}
	for _, st := range structDecl.FindAllStringSubmatch(src, -1) {
		structs[st[1]] = st[2]
	}
	reason, samplers := glslUnsupported(m, e, bodies, structs)
	if reason != "" {
		return glslEntry{unsupported: reason}, nil
	}
	ext := ".vert"
	if e.Stage == "Fragment" {
		ext = ".frag"
	}
	out := filepath.Join(tmp, strings.TrimSuffix(filepath.Base(expanded), ".wgsl")+"."+e.Name+ext)
	if err := naga.CompileGLSL(expanded, out, e.Name); err != nil {
		return glslEntry{}, err
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		return glslEntry{}, errors.NewErr(tagShadersReadFailed, err).SetMetadata("file", out)
	}
	text := string(raw)
	names, err := readGLSL(text, e)
	if err != nil {
		return glslEntry{}, err
	}
	if err := checkGLSL(names, samplers, e); err != nil {
		return glslEntry{}, err
	}
	if validate != nil {
		if err := validate(out, strings.TrimPrefix(ext, ".")); err != nil {
			return glslEntry{}, err
		}
	}
	return glslEntry{text: text, names: names, samplers: samplers}, nil
}

// readGLSL reads the names of the declarations of naga's GLSL for the entry point e. It fails with
// ShadersGLSLUnexpected when the text has a shape that the generator does not know: a carriage return, an
// #extension line, or a uniform it cannot read.
func readGLSL(text string, e Entry) (map[[2]int]string, error) {
	if strings.Contains(text, "\r") {
		return nil, errors.New(tagShadersGLSLUnexpected, "the GLSL has a carriage return, which a raw string cannot hold", "entry", e.Name)
	}
	names := map[[2]int]string{}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "#extension") {
			return nil, errors.New(tagShadersGLSLUnexpected, "the GLSL needs an extension, which WebGL 2 may not have", "entry", e.Name, "line", line)
		}
		var g, b, name string
		if mm := glslBlock.FindStringSubmatch(line); mm != nil {
			name, g, b = mm[1], mm[2], mm[3]
		} else if mm := glslSampler.FindStringSubmatch(line); mm != nil {
			name, g, b = mm[1], mm[2], mm[3]
		} else if line == glslFirstInstance {
			continue
		} else if strings.HasPrefix(line, "uniform ") || strings.HasPrefix(line, "layout(std140)") || strings.HasPrefix(line, "buffer ") || strings.Contains(line, " buffer ") {
			return nil, errors.New(tagShadersGLSLUnexpected, "the GLSL declares a uniform in a form that the generator does not know", "entry", e.Name, "line", line)
		} else {
			continue
		}
		group, _ := strconv.Atoi(g)
		binding, _ := strconv.Atoi(b)
		key := [2]int{group, binding}
		if _, ok := names[key]; ok {
			return nil, errors.New(tagShadersGLSLUnexpected, "the GLSL declares one binding twice", "entry", e.Name, "group", group, "binding", binding)
		}
		names[key] = name
	}
	// Every resource the text names is declared.
	for _, mm := range glslBindingName.FindAllStringSubmatch(text, -1) {
		group, _ := strconv.Atoi(mm[1])
		binding, _ := strconv.Atoi(mm[2])
		if _, ok := names[[2]int{group, binding}]; !ok {
			return nil, errors.New(tagShadersGLSLUnexpected, "the GLSL names a resource that it does not declare in a form the generator knows", "entry", e.Name, "name", mm[0])
		}
	}
	return names, nil
}

// checkGLSL checks the names of the GLSL against the entry point: each uniform buffer and texture that the
// entry reads has a name, the text names no other binding, and each sampler of a texture is a binding the
// entry reads. It fails with ShadersGLSLMismatch.
func checkGLSL(names map[[2]int]string, samplers map[[2]int][2]int, e Entry) error {
	want := map[[2]int]bool{}
	reads := map[[2]int]bool{}
	for _, b := range e.Bindings {
		key := [2]int{b.Group, b.Binding}
		reads[key] = true
		if b.Kind == KindUniform || b.Kind == KindTexture {
			want[key] = true
			if _, ok := names[key]; !ok {
				return errors.New(tagShadersGLSLMismatch, "the GLSL does not declare a binding that the entry point reads", "entry", e.Name, "binding", b.Name)
			}
		}
	}
	var extra []string
	for key := range names {
		if !want[key] {
			extra = append(extra, names[key])
		}
	}
	if len(extra) > 0 {
		sort.Strings(extra)
		return errors.New(tagShadersGLSLMismatch, "the GLSL declares a binding that the entry point does not read", "entry", e.Name, "names", extra)
	}
	for tex, smp := range samplers {
		if want[tex] && !reads[smp] {
			return errors.New(tagShadersGLSLMismatch, "a texture is read with a sampler that the entry point does not read", "entry", e.Name,
				"group", tex[0], "binding", tex[1])
		}
	}
	return nil
}

// glslang is the validator of the GLSL (Khronos' reference compiler); GenerateApp runs it when installed.
const glslang = "glslangValidator"

// validateWithGlslang compiles a GLSL text with glslangValidator when it is installed (stage is "vert" or
// "frag"). A text it refuses is ShadersGLSLInvalid, with its messages.
func validateWithGlslang(file, stage string) error {
	path, err := exec.LookPath(glslang)
	if err != nil {
		return nil // not installed: nothing to check with
	}
	out, err := exec.Command(path, "-S", stage, file).CombinedOutput()
	if err != nil {
		return errors.NewErr(tagShadersGLSLInvalid, err).SetMetadata("file", file, "output", string(out))
	}
	return nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	// tagShadersGLSLInvalid is the tag of the error of a GLSL text that glslangValidator refuses; the
	// metadata are "file" and the validator's "output".
	tagShadersGLSLInvalid = "ShadersGLSLInvalid"
	// tagShadersGLSLMismatch is the tag of the error of naga's GLSL not declaring what the entry point reads.
	tagShadersGLSLMismatch = "ShadersGLSLMismatch"
	// tagShadersGLSLUnexpected is the tag of the error of naga's GLSL having a shape the generator does not know.
	tagShadersGLSLUnexpected = "ShadersGLSLUnexpected"
)
