// Package shaders implements the `glutter-gen shaders` subcommand: it compiles the
// WGSL shaders of the explicit renderer to SPIR-V and to HLSL (shader model 5.1) with naga,
// and writes the Go file that holds them (D20, D25).
//
// Flutter: no counterpart.
package shaders

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
)

const (
	defaultDir  = "internal/gpu/explicit"
	shadersDir  = "shaders"
	generated   = "shaders_gen.go"
	defaultNaga = "naga"
	// defaultPackage is the package that shaders_gen.go belongs to by default: the generated code
	// refers to the types of this package without a qualifier.
	defaultPackage = "explicit"
	explicitImport = "github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// Compiler is naga, or a stand-in for it in tests.
type Compiler interface {
	// Version is naga's version, such as "30.0.1".
	Version() (string, error)
	// Compile validates the WGSL file and writes its SPIR-V to the second file.
	Compile(wgsl, spirv string) error
	// CompileHLSL writes the HLSL for shader model 5.1 of the WGSL file to the second file,
	// as naga writes it (hlsl.go rewrites it afterwards).
	CompileHLSL(wgsl, hlsl string) error
	// CompileMSL writes the Metal Shading Language 2.4 of the WGSL file to the second file, as naga
	// writes it (msl.go rewrites it afterwards).
	CompileMSL(wgsl, msl string) error
	// CompileGLSL writes the GLSL ES 3.00 of one entry point of the WGSL file to the second file, whose
	// extension (.vert or .frag) names the stage, as naga writes it (glsl.go reads and checks it).
	CompileGLSL(wgsl, out, entry string) error
}

// Naga runs the naga command.
type Naga struct {
	// Path is the command; "naga" when empty.
	Path string
	// App makes the errors those of glutter-gen gpushaders (GPUShadersNagaMissing, GPUShadersCompileFailed).
	App bool
}

func (n Naga) path() string {
	if n.Path == "" {
		return defaultNaga
	}
	return n.Path
}

// Version runs `naga --version`. It fails with ShadersNagaMissing when naga is not
// installed.
func (n Naga) Version() (string, error) {
	out, err := exec.Command(n.path(), "--version").Output()
	if err != nil {
		if n.App {
			return "", errors.NewErr(tagGPUShadersNagaMissing, err).SetMetadata("command", n.path(), "install", nagaInstall)
		}
		return "", errors.NewErr(tagShadersNagaMissing, err).SetMetadata("command", n.path(),
			"install", "cargo install naga-cli --locked")
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return "", errors.New(tagShadersNagaVersionUnknown, "naga --version printed nothing", "command", n.path())
	}
	return fields[len(fields)-1], nil
}

// Compile runs `naga in.wgsl out.spv`, which validates the shader and writes the
// SPIR-V. It fails with ShadersNagaFailed, carrying naga's message, when the
// shader is not valid.
func (n Naga) Compile(wgsl, spirv string) error {
	out, err := exec.Command(n.path(), wgsl, spirv).CombinedOutput()
	if err != nil {
		if n.App {
			return errors.NewErr(tagGPUShadersCompileFailed, err).SetMetadata("file", wgsl, "output", string(out))
		}
		return errors.NewErr(tagShadersNagaFailed, err).SetMetadata("file", wgsl, "output", string(out))
	}
	return nil
}

// hlslShaderModel is the shader model of the HLSL (D25): 5.1 has register spaces.
const hlslShaderModel = "51"

// CompileHLSL runs `naga in.wgsl out.hlsl --shader-model 51`. It fails with ShadersNagaFailed,
// carrying naga's message, when naga cannot write the HLSL.
func (n Naga) CompileHLSL(wgsl, hlsl string) error {
	out, err := exec.Command(n.path(), wgsl, hlsl, "--shader-model", hlslShaderModel).CombinedOutput()
	if err != nil {
		if n.App {
			return errors.NewErr(tagGPUShadersCompileFailed, err).SetMetadata("file", wgsl, "output", string(out))
		}
		return errors.NewErr(tagShadersNagaFailed, err).SetMetadata("file", wgsl, "output", string(out))
	}
	return nil
}

// mslVersion is the version of the Metal Shading Language of the MSL (SPEC §29.5).
const mslVersion = "2.4"

// CompileMSL runs `naga in.wgsl out.metal --metal-version 2.4`. It fails with ShadersNagaFailed, carrying
// naga's message, when naga cannot write the MSL.
func (n Naga) CompileMSL(wgsl, msl string) error {
	out, err := exec.Command(n.path(), wgsl, msl, "--metal-version", mslVersion).CombinedOutput()
	if err != nil {
		if n.App {
			return errors.NewErr(tagGPUShadersCompileFailed, err).SetMetadata("file", wgsl, "output", string(out))
		}
		return errors.NewErr(tagShadersNagaFailed, err).SetMetadata("file", wgsl, "output", string(out))
	}
	return nil
}

// glslProfile is the profile of the GLSL: GLSL ES 3.00, which WebGL 2 compiles (SPEC §27.13).
const glslProfile = "es300"

// CompileGLSL runs `naga in.wgsl out.vert --profile es300 --entry-point entry --compact` (or out.frag). With
// --compact naga leaves out what the entry point does not reach: without it, it writes every global of the
// module, and a storage texture that only a compute entry point writes makes the text need a feature that GLSL
// ES 3.00 does not have. It fails with ShadersNagaFailed, carrying naga's message, when naga cannot write the
// GLSL.
func (n Naga) CompileGLSL(wgsl, out, entry string) error {
	msg, err := exec.Command(n.path(), wgsl, out, "--profile", glslProfile, "--entry-point", entry, "--compact").CombinedOutput()
	if err != nil {
		if n.App {
			return errors.NewErr(tagGPUShadersCompileFailed, err).SetMetadata("file", wgsl, "entry", entry, "output", string(msg))
		}
		return errors.NewErr(tagShadersNagaFailed, err).SetMetadata("file", wgsl, "entry", entry, "output", string(msg))
	}
	return nil
}

// Run executes `glutter-gen shaders [-dir dir] [-naga command]` with the arguments
// that follow the subcommand name. In dir (internal/gpu/explicit) it reads
// shaders/*.wgsl, writes shaders/*.spv and shaders_gen.go (which holds the HLSL), and removes the .spv of a
// shader that is gone.
//
// Flutter: no counterpart
func Run(args []string) error {
	flags := flag.NewFlagSet("shaders", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", defaultDir, "the package directory with shaders/*.wgsl")
	naga := flags.String("naga", defaultNaga, "the naga command")
	pkg := flags.String("package", defaultPackage, "the name of the Go package of shaders_gen.go; another package than explicit imports it")
	gpu := flags.Bool("gpu", false, "allow compute entry points, storage bindings and instance_index (SPEC §27.1)")
	if err := flags.Parse(args); err != nil {
		return errors.NewErr(tagShadersBadFlags, err).SetMetadata("args", args)
	}
	if err := Generate(*pkg, *dir, *dir, Naga{Path: *naga}, *gpu); err != nil {
		return err
	}
	return removeStale(*dir)
}

// Generate reads srcDir/shaders/*.wgsl and writes outDir/shaders/*.spv and
// outDir/shaders_gen.go, which holds the HLSL of each shader (naga's, rewritten by rewriteHLSL and
// checked against the WGSL by checkHLSL). The files are the same for the same shaders and the same
// naga, so a test can generate into a temporary directory and compare.
//
// gpu allows what the shaders of an app may have and the 2D renderer's may not (Parse).
//
// The generated file is in the Go package pkg. A package other than explicit gets the types of
// explicit by their qualified names (a package of test shaders, which no program that is not a test
// links).
func Generate(pkg, srcDir, outDir string, naga Compiler, gpu bool) error {
	files, err := filepath.Glob(filepath.Join(srcDir, shadersDir, "*.wgsl"))
	if err != nil {
		return errors.NewErr(tagShadersReadFailed, err).SetMetadata("dir", srcDir)
	}
	sort.Strings(files)
	if len(files) == 0 {
		return errors.New(tagShadersNoShaders, "there is no shaders/*.wgsl in the directory", "dir", srcDir)
	}
	version, err := naga.Version()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(outDir, shadersDir), 0o755); err != nil {
		return errors.NewErr(tagShadersWriteFailed, err).SetMetadata("dir", outDir)
	}
	// naga compiles the text with the includes expanded, which is also the text of the
	// generated file; it is written to a temporary directory under the file's name.
	tmp, err := os.MkdirTemp("", "glutter-shaders-")
	if err != nil {
		return errors.NewErr(tagShadersWriteFailed, err).SetMetadata("dir", os.TempDir())
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	var names []string
	mods := map[string]Module{}
	srcs := map[string]string{}
	hlsls := map[string]string{}
	msls := map[string]string{}
	glsls := map[string]map[string]glslEntry{}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".wgsl")
		c, err := compile(file, tmp, filepath.Join(outDir, shadersDir, name+".spv"), naga, gpu, false, nil)
		if err != nil {
			return err
		}
		names = append(names, name)
		mods[name], srcs[name], hlsls[name], msls[name], glsls[name] = c.mod, c.src, c.hlsl, c.msl, c.glsl
	}
	code, err := render(pkg, version, names, mods, srcs, hlsls, msls, glsls)
	if err != nil {
		return err
	}
	path := filepath.Join(outDir, generated)
	if err := os.WriteFile(path, code, 0o644); err != nil {
		return errors.NewErr(tagShadersWriteFailed, err).SetMetadata("file", path)
	}
	return nil
}

// compiled is what compile makes of one WGSL file.
type compiled struct {
	mod  Module
	src  string
	hlsl string
	msl  string
	// glsl is the GLSL of each entry point by its name (gpu only; nil otherwise).
	glsl map[string]glslEntry
}

// compile expands the includes of a WGSL file, reads its bindings and entry points, has naga write the
// SPIR-V (to spv) and the HLSL, and rewrites and checks the HLSL (tmp is a directory for the files that
// naga is given and the HLSL it writes). app is a shader of an app (glutter-gen gpushaders). With gpu it also
// has naga write the GLSL ES 3.00 of each entry point (glslOf), which validateGLSL checks when it is not nil.
func compile(file, tmp, spv string, naga Compiler, gpu, app bool, validateGLSL func(file, stage string) error) (compiled, error) {
	name := strings.TrimSuffix(filepath.Base(file), ".wgsl")
	src, err := expand(file, nil)
	if err != nil {
		return compiled{}, err
	}
	mod, err := parse(src, gpu, app)
	if err != nil {
		return compiled{}, wrapParse(err, file)
	}
	expanded := filepath.Join(tmp, filepath.Base(file))
	if err := os.WriteFile(expanded, []byte(src), 0o644); err != nil {
		return compiled{}, errors.NewErr(tagShadersWriteFailed, err).SetMetadata("file", expanded)
	}
	if err := naga.Compile(expanded, spv); err != nil {
		return compiled{}, err
	}
	hlslFile := filepath.Join(tmp, name+".hlsl")
	if err := naga.CompileHLSL(expanded, hlslFile); err != nil {
		return compiled{}, err
	}
	raw, err := os.ReadFile(hlslFile)
	if err != nil {
		return compiled{}, errors.NewErr(tagShadersReadFailed, err).SetMetadata("file", hlslFile)
	}
	hlsl, err := rewriteHLSL(string(raw), gpu)
	if err != nil {
		return compiled{}, wrapParse(err, file)
	}
	if err := checkHLSL(hlsl, mod); err != nil {
		return compiled{}, wrapParse(err, file)
	}
	mslFile := filepath.Join(tmp, name+".metal")
	if err := naga.CompileMSL(expanded, mslFile); err != nil {
		return compiled{}, err
	}
	rawMSL, err := os.ReadFile(mslFile)
	if err != nil {
		return compiled{}, errors.NewErr(tagShadersReadFailed, err).SetMetadata("file", mslFile)
	}
	msl, err := rewriteMSL(string(rawMSL), mod)
	if err != nil {
		return compiled{}, wrapParse(err, file)
	}
	if err := checkMSL(msl, mod); err != nil {
		return compiled{}, wrapParse(err, file)
	}
	c := compiled{mod: mod, src: src, hlsl: hlsl, msl: msl}
	if gpu || app {
		c.glsl = map[string]glslEntry{}
		stripped := stripComments(src)
		for _, e := range mod.Entries {
			g, err := glslOf(mod, e, stripped, naga, expanded, tmp, validateGLSL)
			if err != nil {
				return compiled{}, wrapParse(err, file)
			}
			if strings.Contains(g.text, "`") {
				return compiled{}, errors.New(tagShadersBacktick, "the GLSL cannot hold a backquote: it is written as a raw string", "shader", name, "entry", e.Name)
			}
			c.glsl[e.Name] = g
		}
	}
	return c, nil
}

// includeLine is a line that includes another file, relative to the including file's directory.
var includeLine = regexp.MustCompile(`(?m)^[ \t]*//#include[ \t]+"([^"]+)"[ \t]*$`)

// expand reads a WGSL file and replaces each `//#include "file"` line with the text of the file,
// which may include others (what several shaders share: the paint, the blend modes). stack is
// the files being expanded, to find a cycle. It fails with ShadersIncludeMissing for a file that
// cannot be read and ShadersIncludeCycle for one that includes itself.
func expand(file string, stack []string) (string, error) {
	for _, f := range stack {
		if f == file {
			return "", errors.New(tagShadersIncludeCycle, "a shader includes itself", "file", file, "stack", stack)
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		if len(stack) > 0 {
			return "", errors.NewErr(tagShadersIncludeMissing, err).SetMetadata("file", file, "includedBy", stack[len(stack)-1])
		}
		return "", errors.NewErr(tagShadersReadFailed, err).SetMetadata("file", file)
	}
	var failure error
	text := includeLine.ReplaceAllStringFunc(string(data), func(line string) string {
		if failure != nil {
			return line
		}
		name := includeLine.FindStringSubmatch(line)[1]
		inc, err := expand(filepath.Join(filepath.Dir(file), name), append(append([]string(nil), stack...), file))
		if err != nil {
			failure = err
			return line
		}
		return strings.TrimRight(inc, "\n")
	})
	return text, failure
}

// wrapParse adds the file to the metadata of an error of Parse, keeping its tag.
func wrapParse(err error, file string) error {
	if appErr, ok := errors.FromError(err); ok {
		appErr.Metadata["file"] = file
	}
	return err
}

// removeStale deletes the .spv files of shaders that have no .wgsl.
func removeStale(dir string) error {
	spvs, err := filepath.Glob(filepath.Join(dir, shadersDir, "*.spv"))
	if err != nil {
		return errors.NewErr(tagShadersReadFailed, err).SetMetadata("dir", dir)
	}
	for _, spv := range spvs {
		wgsl := strings.TrimSuffix(spv, ".spv") + ".wgsl"
		if _, err := os.Stat(wgsl); err == nil {
			continue
		}
		if err := os.Remove(spv); err != nil {
			return errors.NewErr(tagShadersWriteFailed, err).SetMetadata("file", spv)
		}
	}
	return nil
}

// glslFields is the GLSL fields of a generated entry point: its text as a raw string, or why it has none.
func glslFields(g glslEntry) string {
	if g.text != "" {
		return ", GLSL: `" + g.text + "`"
	}
	if g.unsupported != "" {
		return fmt.Sprintf(", GLSLUnsupported: %q", g.unsupported)
	}
	return ""
}

// glslBindingFields is the GLSL fields of a generated binding of an entry point: the name of its declaration
// and, for a texture, the sampler it is read with (q qualifies the type of the reference).
func glslBindingFields(g glslEntry, bd Binding, q string) string {
	key := [2]int{bd.Group, bd.Binding}
	extra := ""
	if n, ok := g.names[key]; ok {
		extra += fmt.Sprintf(", GLName: %q", n)
	}
	if s, ok := g.samplers[key]; ok && g.text != "" && bd.Kind == KindTexture {
		extra += fmt.Sprintf(", GLSampler: &%sBindingRef{Group: %d, Binding: %d}", q, s[0], s[1])
	}
	return extra
}

var nameParts = regexp.MustCompile(`[a-zA-Z0-9]+`)

// goName turns a file name such as "blur_pass" into "BlurPass".
func goName(name string) string {
	var b strings.Builder
	for _, p := range nameParts.FindAllString(name, -1) {
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

// render makes the text of shaders_gen.go.
func render(pkg, version string, names []string, mods map[string]Module, srcs, hlsls, msls map[string]string, glsls map[string]map[string]glslEntry) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by glutter-gen shaders; DO NOT EDIT.\n")
	fmt.Fprintf(&b, "// Compiled from shaders/*.wgsl with naga %s (D20), HLSL for shader model 5.1 (D25), MSL 2.4 (D33).\n\n", version)
	q := ""
	if pkg == defaultPackage {
		b.WriteString("package explicit\n\nimport _ \"embed\"\n")
	} else {
		fmt.Fprintf(&b, "package %s\n\nimport (\n\t_ \"embed\"\n\n\t\"%s\"\n)\n", pkg, explicitImport)
		q = "explicit."
	}
	for _, name := range names {
		if strings.Contains(srcs[name], "`") {
			return nil, errors.New(tagShadersBacktick, "a WGSL file cannot hold a backquote: it is written as a raw string", "shader", name)
		}
		if strings.Contains(hlsls[name], "`") {
			return nil, errors.New(tagShadersBacktick, "the HLSL cannot hold a backquote: it is written as a raw string", "shader", name)
		}
		if strings.Contains(msls[name], "`") {
			return nil, errors.New(tagShadersBacktick, "the MSL cannot hold a backquote: it is written as a raw string", "shader", name)
		}
		id := goName(name)
		fmt.Fprintf(&b, "\n//go:embed shaders/%s.spv\nvar spirv%s []byte\n", name, id)
		fmt.Fprintf(&b, "\n// Shader%s is shaders/%s.wgsl.\n//\n// Flutter: no counterpart\n", id, name)
		fmt.Fprintf(&b, "var Shader%s = &%sShader{\n\tName: %q,\n\tWGSL: `%s`,\n\tSPIRV: spirv%s,\n\tHLSL: `%s`,\n\tMSL: `%s`,\n\tEntries: []%sEntryPoint{\n", id, q, name, srcs[name], id, hlsls[name], msls[name], q)
		for _, e := range mods[name].Entries {
			extra := ""
			if e.Stage == "Compute" {
				extra += fmt.Sprintf(", WorkgroupSize: [3]int{%d, %d, %d}", e.WorkgroupSize[0], e.WorkgroupSize[1], e.WorkgroupSize[2])
			}
			if e.ReadsInstanceIndex {
				extra += ", ReadsInstanceIndex: true"
			}
			if e.ReadsVertexIndex {
				extra += ", ReadsVertexIndex: true"
			}
			g := glsls[name][e.Name]
			extra += glslFields(g)
			fmt.Fprintf(&b, "\t\t{Name: %q, Stage: %sShaderStage%s%s, Bindings: []%sShaderBinding{\n", e.Name, q, e.Stage, extra, q)
			for _, bd := range e.Bindings {
				class, space, index := bd.Register()
				extra := ""
				if bd.Dim != "" {
					extra += ", Dimension: " + q + bd.Dim
				}
				if bd.Sample != "" {
					extra += ", Sample: " + q + bd.Sample
				}
				if bd.StorageFormat != "" {
					extra += ", StorageFormat: " + q + bd.StorageFormat
				}
				extra += glslBindingFields(g, bd, q)
				fmt.Fprintf(&b, "\t\t\t{Name: %q, Group: %d, Binding: %d, Kind: %s%s%s, Register: %sShaderRegister{Class: %q, Space: %d, Index: %d}, MetalIndex: %d},\n",
					bd.Name, bd.Group, bd.Binding, q, bd.Kind, extra, q, class, space, index, bd.MetalIndex)
			}
			b.WriteString("\t\t}},\n")
		}
		b.WriteString("\t},\n}\n")
	}
	out, err := format.Source(b.Bytes())
	if err != nil {
		return nil, errors.NewErr(tagShadersFormatFailed, err)
	}
	return out, nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	// tagGPUShadersCompileFailed is the tag of the error of naga refusing the WGSL of an app's shader
	// (glutter-gen gpushaders); the metadata are "file" and naga's messages in "output".
	tagGPUShadersCompileFailed = "GPUShadersCompileFailed"
	// tagGPUShadersNagaMissing is the tag of the error of gpushaders when naga is not installed; the
	// metadata are the "command" and the "install" command.
	tagGPUShadersNagaMissing     = "GPUShadersNagaMissing"
	tagShadersBacktick           = "ShadersBacktick"
	tagShadersBadFlags           = "ShadersBadFlags"
	tagShadersFormatFailed       = "ShadersFormatFailed"
	tagShadersIncludeCycle       = "ShadersIncludeCycle"
	tagShadersIncludeMissing     = "ShadersIncludeMissing"
	tagShadersNagaFailed         = "ShadersNagaFailed"
	tagShadersNagaMissing        = "ShadersNagaMissing"
	tagShadersNagaVersionUnknown = "ShadersNagaVersionUnknown"
	tagShadersNoShaders          = "ShadersNoShaders"
	tagShadersReadFailed         = "ShadersReadFailed"
	tagShadersWriteFailed        = "ShadersWriteFailed"
)
