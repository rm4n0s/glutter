package webtool

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
)

// WasmLayout is what a WebAssembly module holds, by part (the WebAssembly binary format, §5.5).
//
// Flutter: no counterpart
type WasmLayout struct {
	// Sections are the sizes of the sections in order, custom sections by their name ("name", "go:buildid").
	Sections []WasmSection
	// Imports is the number of imported functions, which come before the module's own in the function index space.
	Imports int
	// Bodies are the sizes in bytes of the module's own functions (their bodies in the code section, with their length).
	Bodies []int
	// Names are the names of the functions from the name section, by index (imports included); empty without it.
	Names map[int]string
	// DataSegments is the number of segments of the data section, and DataBytes the bytes they hold.
	DataSegments int
	DataBytes    int64
}

// WasmSection is the size of one section of a module.
//
// Flutter: no counterpart
type WasmSection struct {
	ID   byte
	Name string
	Size int64
}

// ParseWasm reads the layout of a module. It fails with WebWasmInvalid when data is not a module it can read, with the
// metadata "reason".
//
// Flutter: no counterpart
func ParseWasm(data []byte) (*WasmLayout, error) {
	if len(data) < 8 || string(data[:4]) != "\x00asm" {
		return nil, errors.New(tagWebWasmInvalid, "the file is not a WebAssembly module", "reason", "no magic number")
	}
	l := &WasmLayout{Names: map[int]string{}}
	r := wasmReader{b: data[8:]}
	for !r.done() {
		id := r.byte()
		body := r.bytes(int(r.uleb()))
		if r.bad {
			return nil, errors.New(tagWebWasmInvalid, "a section goes past the end of the module", "reason", "a section is cut",
				"section", len(l.Sections))
		}
		s := WasmSection{ID: id, Size: int64(len(body))}
		sr := wasmReader{b: body}
		switch id {
		case 0:
			s.Name = string(sr.bytes(int(sr.uleb())))
			if s.Name == "name" {
				readNames(&sr, l.Names)
			}
		case 2:
			l.Imports = countFunctionImports(&sr)
		case 10:
			for range sr.uleb() {
				start := len(sr.b)
				n := int(sr.uleb())
				sr.bytes(n)
				l.Bodies = append(l.Bodies, start-len(sr.b))
			}
		case 11:
			for range sr.uleb() {
				switch sr.uleb() {
				case 0:
					sr.constExpr()
				case 2:
					sr.uleb()
					sr.constExpr()
				}
				n := int(sr.uleb())
				sr.bytes(n)
				l.DataSegments++
				l.DataBytes += int64(n)
			}
		}
		if sr.bad {
			return nil, errors.New(tagWebWasmInvalid, "a section of the module cannot be read", "reason", "a section does not parse",
				"section", int(id), "name", s.Name)
		}
		l.Sections = append(l.Sections, s)
	}
	return l, nil
}

// CodeBytes is the size of the code of the module's functions.
func (l *WasmLayout) CodeBytes() int64 {
	var n int64
	for _, b := range l.Bodies {
		n += int64(b)
	}
	return n
}

// PackageSize is the bytes of one Go package in a module.
//
// Flutter: no counterpart
type PackageSize struct {
	Package string
	Bytes   int64
}

// CodeByPackage sums the code of the functions by the Go package that their names give, largest first. Functions with no
// name are under "".
//
// Flutter: no counterpart
func (l *WasmLayout) CodeByPackage() []PackageSize {
	sums := map[string]int64{}
	for i, b := range l.Bodies {
		sums[GoPackageOf(l.Names[l.Imports+i])] += int64(b)
	}
	return sortedSizes(sums)
}

// GoPackageOf is the package of a Go function as the wasm name section writes it, with each '/' of the path as '_'
// ("github.com_rm4n0s_glutter_material.init"): up to the first '.' after the domain of a module path
// ("github.com_rm4n0s_glutter_material"), still with '_' for '/' (an '_' of a package's own name, as in third_party, cannot be
// told from one; Size turns them back with the list of the packages). The equality functions of types are "type:".
//
// Flutter: no counterpart
func GoPackageOf(name string) string {
	if strings.HasPrefix(name, "type_.") || strings.HasPrefix(name, "type:") {
		return "type:"
	}
	rest, prefix := name, ""
	for _, d := range []string{"github.com_", "golang.org_", "gopkg.in_"} {
		if strings.HasPrefix(name, d) {
			prefix, rest = d, name[len(d):]
		}
	}
	dot := strings.IndexByte(rest, '.')
	if dot < 0 {
		return name
	}
	return prefix + rest[:dot]
}

func sortedSizes(sums map[string]int64) []PackageSize {
	out := make([]PackageSize, 0, len(sums))
	for k, v := range sums {
		out = append(out, PackageSize{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bytes != out[j].Bytes {
			return out[i].Bytes > out[j].Bytes
		}
		return out[i].Package < out[j].Package
	})
	return out
}

// readNames reads the function names subsection of a name section.
func readNames(r *wasmReader, names map[int]string) {
	for !r.done() && !r.bad {
		sub := r.byte()
		body := r.bytes(int(r.uleb()))
		if sub != 1 {
			continue
		}
		sr := wasmReader{b: body}
		for range sr.uleb() {
			idx := int(sr.uleb())
			names[idx] = string(sr.bytes(int(sr.uleb())))
		}
		r.bad = r.bad || sr.bad
	}
}

// countFunctionImports counts the imported functions of an import section.
func countFunctionImports(r *wasmReader) int {
	n := 0
	for range r.uleb() {
		r.bytes(int(r.uleb())) // module
		r.bytes(int(r.uleb())) // name
		switch r.byte() {
		case 0: // a function: its type
			r.uleb()
			n++
		case 1: // a table: its element type and limits
			r.byte()
			r.limits()
		case 2: // a memory
			r.limits()
		case 3: // a global: its type and mutability
			r.byte()
			r.byte()
		default:
			r.bad = true
		}
	}
	return n
}

// wasmReader reads the values of the binary format; bad says that it went past the end.
type wasmReader struct {
	b   []byte
	bad bool
}

func (r *wasmReader) done() bool { return len(r.b) == 0 || r.bad }

func (r *wasmReader) byte() byte {
	if len(r.b) == 0 {
		r.bad = true
		return 0
	}
	c := r.b[0]
	r.b = r.b[1:]
	return c
}

func (r *wasmReader) uleb() uint64 {
	v, n := binary.Uvarint(r.b)
	if n <= 0 {
		r.bad = true
		return 0
	}
	r.b = r.b[n:]
	return v
}

func (r *wasmReader) bytes(n int) []byte {
	if n < 0 || n > len(r.b) {
		r.bad = true
		r.b = nil
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *wasmReader) limits() {
	if r.byte()&1 != 0 {
		r.uleb()
	}
	r.uleb()
}

// constExpr skips a constant expression, which ends with the opcode end (0x0b); the offsets of data segments are i32.const.
func (r *wasmReader) constExpr() {
	for !r.bad {
		switch r.byte() {
		case 0x0b:
			return
		case 0x41, 0x42, 0x23: // i32.const, i64.const, global.get
			r.uleb()
		default:
			r.bad = true
		}
	}
}

// SizeOptions are the parameters of Size.
//
// Flutter: no counterpart
type SizeOptions struct {
	// Package is the main package, as Build takes it; Dir is where the go command runs.
	Package, Dir string
}

// SizeReport is what Size measured of a package's app.wasm.
//
// Flutter: no counterpart
type SizeReport struct {
	// Raw is the size of the release build (stripped, as Build makes it), Gzip of it compressed by gzip at its best level and
	// Brotli by the brotli program at quality 11, -1 where there is no brotli program.
	Raw, Gzip, Brotli int64
	// Layout is the layout of the release build.
	Layout *WasmLayout
	// Code is the code by package, from a build that keeps the names of the functions (the code is the release build's).
	Code []PackageSize
	// Embedded are the files that the packages embed (go:embed), by package, largest first: they are in the data section.
	Embedded []PackageSize
}

// Size builds a package as Build does and measures its app.wasm: the whole, compressed, by section and by package. It fails
// with WebBuildFailed when the go command fails, WebWasmInvalid when a module cannot be read, and WebWriteFailed when the
// temporary files cannot be written.
//
// Flutter: no counterpart (flutter build web --analyze-size)
func Size(ctx context.Context, o SizeOptions) (*SizeReport, error) {
	tmp, err := os.MkdirTemp("", "glutter-web-size-")
	if err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", "the temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmp) }() // a temporary directory: a leftover is harmless
	env := append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	release, named := filepath.Join(tmp, "release.wasm"), filepath.Join(tmp, "named.wasm")
	if _, err := runGo(ctx, o.Dir, env, "build", "-o", release, "-ldflags=-s -w", o.Package); err != nil {
		return nil, err
	}
	if _, err := runGo(ctx, o.Dir, env, "build", "-o", named, o.Package); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(release)
	if err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", release)
	}
	rep := &SizeReport{Raw: int64(len(data)), Brotli: -1}
	if rep.Layout, err = ParseWasm(data); err != nil {
		return nil, err
	}
	var zipped bytes.Buffer
	zw, err := gzip.NewWriterLevel(&zipped, gzip.BestCompression)
	if err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", "gzip")
	}
	if _, err := zw.Write(data); err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", "gzip")
	}
	if err := zw.Close(); err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", "gzip")
	}
	rep.Gzip = int64(zipped.Len())
	if brotli, err := exec.LookPath("brotli"); err == nil {
		out, err := exec.CommandContext(ctx, brotli, "-q", "11", "-c", release).Output()
		if err != nil {
			return nil, errors.NewErr(tagWebBuildFailed, err).SetMetadata("command", "brotli -q 11")
		}
		rep.Brotli = int64(len(out))
	}
	namedData, err := os.ReadFile(named)
	if err != nil {
		return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", named)
	}
	namedLayout, err := ParseWasm(namedData)
	if err != nil {
		return nil, err
	}
	list, err := runGo(ctx, o.Dir, env, "list", "-deps", "-f", "{{.ImportPath}}|{{.Dir}}|{{join .EmbedFiles \"|\"}}", o.Package)
	if err != nil {
		return nil, err
	}
	sums := map[string]int64{}
	paths := map[string]string{} // the name section's form of each package's path, to the path
	for _, line := range strings.Split(strings.TrimSpace(list), "\n") {
		parts := strings.Split(line, "|")
		if len(parts) < 3 {
			continue
		}
		paths[strings.ReplaceAll(parts[0], "/", "_")] = parts[0]
		if parts[2] == "" {
			continue
		}
		for _, f := range parts[2:] {
			content, err := os.ReadFile(filepath.Join(parts[1], f))
			if err != nil {
				return nil, errors.NewErr(tagWebWriteFailed, err).SetMetadata("path", filepath.Join(parts[1], f))
			}
			// The linker drops an embedded file that nothing reaches (a font that a web build fetches, step 83.2).
			if embeddedIn(data, content) {
				sums[parts[0]] += int64(len(content))
			}
		}
	}
	rep.Embedded = sortedSizes(sums)
	code := map[string]int64{}
	for _, c := range namedLayout.CodeByPackage() {
		name := c.Package
		if p, ok := paths[name]; ok {
			name = p
		}
		code[name] += c.Bytes
	}
	rep.Code = sortedSizes(code)
	return rep, nil
}

// embeddedIn says whether the program holds the file: whether runs of 32 bytes with no zero byte, taken from the start,
// the middle and the end of the file, are in it. The linker splits the data of a WebAssembly module at runs of zeros, so
// a whole file is not one run of the module's bytes. A file with no such run (empty, or mostly zeros) counts when it is
// shorter than a run or has none: it is too small to matter.
func embeddedIn(program, file []byte) bool {
	const run = 32
	found, tried := 0, 0
	for _, at := range []int{0, len(file) / 2, len(file) - 4*run} {
		if at < 0 {
			at = 0
		}
		// The first run of non-zero bytes from at.
		start := -1
		for i := at; i+run <= len(file) && i < at+4096; i++ {
			if bytes.IndexByte(file[i:i+run], 0) < 0 {
				start = i
				break
			}
		}
		if start < 0 {
			continue
		}
		tried++
		if bytes.Contains(program, file[start:start+run]) {
			found++
		}
	}
	return tried == 0 || found*2 > tried
}

// Text is the report as text: the sizes, the sections, the embedded files and the top packages of code.
func (r *SizeReport) Text(top int) string {
	var b strings.Builder
	mb := func(n int64) string { return fmt.Sprintf("%.2f MB", float64(n)/(1<<20)) }
	fmt.Fprintf(&b, "raw %s\ngzip %s\n", mb(r.Raw), mb(r.Gzip))
	if r.Brotli >= 0 {
		fmt.Fprintf(&b, "brotli %s\n", mb(r.Brotli))
	} else {
		b.WriteString("brotli n/a (no brotli program)\n")
	}
	var embedded int64
	for _, e := range r.Embedded {
		embedded += e.Bytes
	}
	fmt.Fprintf(&b, "code %s in %d functions\n", mb(r.Layout.CodeBytes()), len(r.Layout.Bodies))
	fmt.Fprintf(&b, "data %s in %d segments, of which embedded files %s\n", mb(r.Layout.DataBytes), r.Layout.DataSegments, mb(embedded))
	for _, s := range r.Layout.Sections {
		if s.Size >= 1<<16 {
			fmt.Fprintf(&b, "section %d %s %s\n", s.ID, s.Name, mb(s.Size))
		}
	}
	for _, e := range r.Embedded {
		fmt.Fprintf(&b, "embedded %s %s\n", mb(e.Bytes), e.Package)
	}
	for i, c := range r.Code {
		if i >= top {
			break
		}
		fmt.Fprintf(&b, "code %s %s\n", mb(c.Bytes), c.Package)
	}
	return b.String()
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagWebWasmInvalid = "WebWasmInvalid"
)
