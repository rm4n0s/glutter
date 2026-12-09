package webtool

import (
	"context"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

// wasmModule builds a small module: an import section with a function, a memory and a global, a code section of the given
// body sizes, a data section of the given segment sizes, and a name section with the names.
func wasmModule(bodies, segments []int, names map[int]string) []byte {
	leb := func(v int) []byte {
		var out []byte
		for {
			c := byte(v & 0x7f)
			v >>= 7
			if v != 0 {
				out = append(out, c|0x80)
				continue
			}
			return append(out, c)
		}
	}
	str := func(s string) []byte { return append(leb(len(s)), s...) }
	section := func(id byte, body []byte) []byte { return append(append([]byte{id}, leb(len(body))...), body...) }
	out := []byte("\x00asm\x01\x00\x00\x00")
	var imp []byte
	imp = append(imp, leb(3)...)
	imp = append(append(append(imp, str("go")...), str("debug")...), 0, 0)      // a function of type 0
	imp = append(append(append(imp, str("env")...), str("mem")...), 2, 1, 1, 2) // a memory with a maximum
	imp = append(append(append(imp, str("env")...), str("g")...), 3, 0x7f, 1)   // a mutable global i32
	out = append(out, section(2, imp)...)
	var code []byte
	code = append(code, leb(len(bodies))...)
	for _, n := range bodies {
		code = append(code, leb(n)...)
		code = append(code, make([]byte, n)...)
	}
	out = append(out, section(10, code)...)
	var data []byte
	data = append(data, leb(len(segments))...)
	for i, n := range segments {
		data = append(data, 0, 0x41)
		data = append(data, leb(i*1000)...)
		data = append(data, 0x0b)
		data = append(data, leb(n)...)
		data = append(data, make([]byte, n)...)
	}
	out = append(out, section(11, data)...)
	var fn []byte
	fn = append(fn, leb(len(names))...)
	for i := 0; i < len(bodies)+1; i++ {
		if name, ok := names[i]; ok {
			fn = append(append(fn, leb(i)...), str(name)...)
		}
	}
	var nameSec []byte
	nameSec = append(nameSec, str("name")...)
	nameSec = append(nameSec, 1)
	nameSec = append(nameSec, leb(len(fn))...)
	nameSec = append(nameSec, fn...)
	return append(out, section(0, nameSec)...)
}

func TestParseWasm(t *testing.T) {
	names := map[int]string{
		0: "go.debug",
		1: "github.com_rm4n0s_glutter_material.init",
		2: "github.com_rm4n0s_glutter_material.NewThemeData",
		3: "runtime.mallocgc",
		4: "type_.eq.[2]int",
	}
	l, err := ParseWasm(wasmModule([]int{100, 300, 50, 7}, []int{20, 2000}, names))
	if err != nil {
		t.Fatal(err)
	}
	if l.Imports != 1 || len(l.Bodies) != 4 || l.DataSegments != 2 || l.DataBytes != 2020 {
		t.Fatalf("imports %d, bodies %v, segments %d of %d bytes", l.Imports, l.Bodies, l.DataSegments, l.DataBytes)
	}
	// Each body counts its length (one byte here, two for 300).
	if got, want := l.CodeBytes(), int64(101+302+51+8); got != want {
		t.Errorf("code %d bytes, want %d", got, want)
	}
	got := l.CodeByPackage()
	want := []PackageSize{{"github.com_rm4n0s_glutter_material", 403}, {"runtime", 51}, {"type:", 8}}
	if len(got) != len(want) {
		t.Fatalf("by package %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("by package %v, want %v", got, want)
		}
	}
	var sections []string
	for _, s := range l.Sections {
		sections = append(sections, string(rune('0'+s.ID))+s.Name)
	}
	if strings.Join(sections, ",") != "2,:,;,0name" {
		t.Errorf("sections %v", sections)
	}
}

func TestGoPackageOf(t *testing.T) {
	tests := []struct{ name, want string }{
		{"github.com_rm4n0s_glutter_material.init", "github.com_rm4n0s_glutter_material"},
		{"github.com_rm4n0s_glutter_internal_gpu_explicit.__Renderer_.drawScene", "github.com_rm4n0s_glutter_internal_gpu_explicit"},
		{"golang.org_x_image_draw.Draw", "golang.org_x_image_draw"},
		{"crypto_internal_fips140_nistec_fiat.p521Mul", "crypto_internal_fips140_nistec_fiat"},
		{"runtime.mallocgc", "runtime"},
		{"type_.eq.[2]int", "type:"},
		{"wasm_pc_f_loop", "wasm_pc_f_loop"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := GoPackageOf(tt.name); got != tt.want {
			t.Errorf("GoPackageOf(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestParseWasmErrors(t *testing.T) {
	good := wasmModule([]int{10}, []int{5}, map[int]string{1: "main.main"})
	tests := []struct {
		name, reason string
		data         []byte
	}{
		{"not a module", "no magic number", []byte("not wasm at all")},
		{"a cut section", "a section is cut", good[:len(good)-3]},
		{"a section that does not parse", "a section does not parse", append([]byte("\x00asm\x01\x00\x00\x00"), 10, 2, 5, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseWasm(tt.data)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute("ParseWasm.WebWasmInvalid") {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["reason"] != tt.reason {
				t.Errorf("reason %v, want %q", appErr.Metadata["reason"], tt.reason)
			}
		})
	}
}

func TestSize(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a wasm program twice")
	}
	rep, err := Size(context.Background(), SizeOptions{Package: "./testdata/hello"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Raw <= 0 || rep.Gzip <= 0 || rep.Gzip >= rep.Raw || rep.Layout.CodeBytes() <= 0 {
		t.Fatalf("raw %d, gzip %d, code %d", rep.Raw, rep.Gzip, rep.Layout.CodeBytes())
	}
	if rep.Brotli >= rep.Raw {
		t.Errorf("brotli %d of %d bytes", rep.Brotli, rep.Raw)
	}
	found := map[string]bool{}
	for _, c := range rep.Code {
		found[c.Package] = true
	}
	for _, p := range []string{"runtime", "main", "internal/strconv"} {
		if !found[p] {
			t.Errorf("no code of %s among %v", p, rep.Code)
		}
	}
	text := rep.Text(5)
	for _, want := range []string{"raw ", "gzip ", "code ", "data "} {
		if !strings.Contains(text, want) {
			t.Errorf("the text has no %q:\n%s", want, text)
		}
	}
}

func TestSizeErrors(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go command")
	}
	_, err := Size(context.Background(), SizeOptions{Package: "./testdata/broken"})
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
	}
	if !appErr.HasRoute("Size->runGo.WebBuildFailed") {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
}
