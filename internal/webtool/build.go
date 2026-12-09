package webtool

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/web"
)

// BuildOptions are the parameters of Build.
//
// Flutter: no counterpart
type BuildOptions struct {
	// Package is the main package to build, as `go build` takes it: "./examples/counter".
	Package string
	// OutDir is the directory to write the build to; it is created.
	OutDir string
	// Debug builds with -tags debug_mode (foundation.DebugMode) and does not strip the
	// program; without it the build is a release, stripped with -ldflags=-s -w (SPEC §23.1).
	Debug bool
	// Symbols keeps the names of the functions (the wasm name section) in a release build: it
	// is built without -ldflags=-s -w, so that a CPU profile of the browser names Go's
	// functions. A debug build always keeps them.
	Symbols bool
	// Dir is the directory to run the go command in, which Package is relative to. The
	// default is the current directory.
	Dir string
	// HostElement is the CSS selector of the element the view fills; empty fills the page.
	HostElement string
	// Body is HTML for the body of index.html, before the loader: the host element when
	// HostElement is set. Empty by default.
	Body string
	// Title is the title of index.html; the base name of Package when empty.
	Title string
	// Env is added to the environment of the go command.
	Env []string
	// Brotli also writes the copies compressed by brotli (.br) of app.wasm and of the fonts, with the brotli program,
	// which must be installed: Go's standard library has no brotli encoder (step 83.2). Without it only the gzip copies
	// are written.
	Brotli bool
}

// BuildResult says what Build wrote, all in OutDir.
//
// Flutter: no counterpart
type BuildResult struct {
	// Dir is the directory of the build.
	Dir string
	// Wasm is the name of the program in Dir: app.<hash>.wasm.
	Wasm string
	// WasmSize and GzipSize are the sizes of the program and of its gzip copy in bytes, BrotliSize of its brotli copy
	// (-1 without one).
	WasmSize, GzipSize, BrotliSize int64
	// Page is what index.html was made of: a test that serves other pages from the build makes them with it.
	Page Page
}

// Build builds the package for js/wasm with the standard Go toolchain (TinyGo is not
// supported, D18) and writes the directory that any static web server can serve
// (SPEC §23.1): index.html, glutter-audio-worklet.js (the audio worklet, SPEC §28.3), and files whose names hold a hash
// of their contents (step 83.2), which a server lets the browser keep for good: wasm_exec.<hash>.js (copied from
// $(go env GOROOT)/lib/wasm, which must match the Go that builds), app.<hash>.wasm with app.<hash>.wasm.gz (and
// app.<hash>.wasm.br with BuildOptions.Brotli), and the fonts that Glutter bundles under fonts/, each with its .gz,
// which the page fetches instead of the program embedding them. The hashed files of an earlier build in the directory
// are removed. It fails with WebBuildFailed when the go command (or the brotli program) fails (its output is in the
// error's metadata) and with WebWriteFailed when a file cannot be written.
//
// Flutter: no counterpart (flutter build web)
func Build(ctx context.Context, o BuildOptions) (*BuildResult, error) {
	if o.Package == "" {
		return nil, errors.New(tagWebBuildFailed, "there is no package to build")
	}
	if err := os.MkdirAll(filepath.Join(o.OutDir, fontsDir), 0o755); err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", o.OutDir)
	}
	if err := removeHashed(o.OutDir); err != nil {
		return nil, err
	}
	env := append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	env = append(env, o.Env...)
	tmpWasm := filepath.Join(o.OutDir, "app.wasm.tmp")
	args := []string{"build", "-o", tmpWasm}
	if o.Debug {
		args = append(args, "-tags", "debug_mode")
	} else if !o.Symbols {
		args = append(args, "-ldflags=-s -w")
	}
	args = append(args, o.Package)
	if _, err := runGo(ctx, o.Dir, env, args...); err != nil {
		return nil, err
	}
	wasmBytes, err := os.ReadFile(tmpWasm)
	if err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", tmpWasm)
	}
	if err := os.Remove(tmpWasm); err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", tmpWasm)
	}
	deps, err := runGo(ctx, o.Dir, env, "list", "-deps", o.Package)
	if err != nil {
		return nil, err
	}
	goroot, err := runGo(ctx, o.Dir, env, "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	execJS, err := os.ReadFile(filepath.Join(strings.TrimSpace(goroot), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("what", "wasm_exec.js of GOROOT")
	}
	res := &BuildResult{Dir: o.OutDir, WasmSize: int64(len(wasmBytes)), BrotliSize: -1}
	res.Wasm = HashedName("app.wasm", wasmBytes)
	if res.GzipSize, err = writeCompressed(filepath.Join(o.OutDir, res.Wasm), wasmBytes, true); err != nil {
		return nil, err
	}
	if o.Brotli {
		if res.BrotliSize, err = writeBrotli(ctx, filepath.Join(o.OutDir, res.Wasm)); err != nil {
			return nil, err
		}
	}
	execName := HashedName("wasm_exec.js", execJS)
	if _, err := writeCompressed(filepath.Join(o.OutDir, execName), execJS, false); err != nil {
		return nil, err
	}
	audioPath := filepath.Join(o.OutDir, web.AudioWorkletFile)
	if err := os.WriteFile(audioPath, []byte(AudioWorkletJS()), 0o644); err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", audioPath)
	}
	title := o.Title
	if title == "" {
		title = path.Base(filepath.ToSlash(o.Package))
	}
	res.Page = Page{Title: title, HostElement: o.HostElement, Body: o.Body, Wasm: res.Wasm, WasmExec: execName, Fonts: map[string]string{}}
	linked := map[string]bool{}
	for _, p := range strings.Fields(deps) {
		linked[p] = true
	}
	for _, f := range BundledFonts() {
		if f.Package != "" && !linked[f.Package] {
			continue
		}
		data := f.Data()
		name := fontsDir + "/" + HashedName(f.File, data)
		if _, err := writeCompressed(filepath.Join(o.OutDir, filepath.FromSlash(name)), data, true); err != nil {
			return nil, err
		}
		if o.Brotli {
			if _, err := writeBrotli(ctx, filepath.Join(o.OutDir, filepath.FromSlash(name))); err != nil {
				return nil, err
			}
		}
		res.Page.Fonts[f.Family] = name
		if f.Start {
			res.Page.StartFonts = append(res.Page.StartFonts, f.Family)
		}
	}
	index, err := IndexHTML(res.Page)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(o.OutDir, "index.html"), index, 0o644); err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", filepath.Join(o.OutDir, "index.html"))
	}
	return res, nil
}

// fontsDir is the directory of a build that holds the bundled fonts.
const fontsDir = "fonts"

// hashedRe matches the base name of a file whose name holds the hash of its contents, with its compressed copies:
// "app.0123456789abcdef.wasm.gz".
var hashedRe = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[0-9a-f]{16}\.[a-z0-9]+(\.gz|\.br)?$`)

// IsHashedName says whether the base name of a path is one that HashedName makes, or a compressed copy of one: a file
// whose contents never change under that name, which a server lets the browser keep for good.
//
// Flutter: no counterpart
func IsHashedName(name string) bool { return hashedRe.MatchString(path.Base(name)) }

// HashedName puts the first 16 hexadecimal digits of the SHA-256 of the contents before the extension of a file name:
// "app.wasm" becomes "app.0123456789abcdef.wasm".
//
// Flutter: no counterpart
func HashedName(name string, data []byte) string {
	sum := sha256.Sum256(data)
	ext := path.Ext(name)
	return strings.TrimSuffix(name, ext) + "." + hex.EncodeToString(sum[:8]) + ext
}

// removeHashed removes the hashed files of an earlier build from the directory and its fonts directory, and the
// app.wasm and app.wasm.gz of a build before step 83.2.
func removeHashed(dir string) error {
	for _, d := range []string{dir, filepath.Join(dir, fontsDir)} {
		entries, err := os.ReadDir(d)
		if err != nil {
			return errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", d)
		}
		for _, e := range entries {
			name := e.Name()
			legacy := d == dir && (name == "app.wasm" || name == "app.wasm.gz")
			if e.IsDir() || (!IsHashedName(name) && !legacy) {
				continue
			}
			if err := os.Remove(filepath.Join(d, name)); err != nil {
				return errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", filepath.Join(d, name))
			}
		}
	}
	return nil
}

// writeCompressed writes the file and, when zip is set, its copy compressed by gzip at its best level beside it
// (file.gz), and returns the size of the copy (0 without one).
func writeCompressed(file string, data []byte, zip bool) (int64, error) {
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return 0, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", file)
	}
	if !zip {
		return 0, nil
	}
	var zipped bytes.Buffer
	zw, err := gzip.NewWriterLevel(&zipped, gzip.BestCompression)
	if err != nil {
		return 0, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", file+".gz")
	}
	if _, err := zw.Write(data); err != nil {
		return 0, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", file+".gz")
	}
	if err := zw.Close(); err != nil {
		return 0, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", file+".gz")
	}
	if err := os.WriteFile(file+".gz", zipped.Bytes(), 0o644); err != nil {
		return 0, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", file+".gz")
	}
	return int64(zipped.Len()), nil
}

// writeBrotli writes the copy of the file compressed by the brotli program at quality 11 beside it (file.br), and
// returns its size. Go's standard library has no brotli encoder (step 83.2): BuildOptions.Brotli asks for the program.
func writeBrotli(ctx context.Context, file string) (int64, error) {
	brotli, err := exec.LookPath("brotli")
	if err != nil {
		return 0, errors.NewErr(tagWebBuildFailed, err).SetMetadata("command", "brotli", "output", "the brotli program is not installed")
	}
	out, err := exec.CommandContext(ctx, brotli, "-q", "11", "-f", "-o", file+".br", file).CombinedOutput()
	if err != nil {
		return 0, errors.NewErr(tagWebBuildFailed, err).SetMetadata("command", "brotli -q 11", "output", string(out))
	}
	st, err := os.Stat(file + ".br")
	if err != nil {
		return 0, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", file+".br")
	}
	return st.Size(), nil
}

// runGo runs the go command and returns its combined output. It fails with
// WebBuildFailed, and the output of the command is in the metadata "output".
func runGo(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", errors.NewErr(tagWebBuildFailed, err).SetMetadata("command", "go "+strings.Join(args, " "), "output", string(out))
	}
	return string(out), nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagWebBuildFailed = "WebBuildFailed"
	tagWebWriteFailed = "WebWriteFailed"
)
