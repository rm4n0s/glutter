package webtool

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/web"
)

func TestBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a wasm program")
	}
	out := filepath.Join(t.TempDir(), "site")
	// A build of an earlier version, whose files the build removes.
	if err := os.MkdirAll(filepath.Join(out, "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := []string{"app.wasm", "app.wasm.gz", "app.0000000000000000.wasm", "app.0000000000000000.wasm.gz", "wasm_exec.1111111111111111.js",
		"fonts/Roboto.2222222222222222.ttf"}
	for _, name := range append(stale, "notes.txt") {
		if err := os.WriteFile(filepath.Join(out, filepath.FromSlash(name)), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Build(context.Background(), BuildOptions{Package: "./testdata/hello", OutDir: out, HostElement: "#stage", Body: `<div id="stage"></div>`})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(name))); err == nil {
			t.Errorf("the build kept %s of the earlier build", name)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "notes.txt")); err != nil {
		t.Errorf("the build removed a file that is not one of its own: %v", err)
	}
	wasm, err := os.ReadFile(filepath.Join(out, res.Wasm))
	if err != nil {
		t.Fatal(err)
	}
	if res.Wasm != HashedName("app.wasm", wasm) || !IsHashedName(res.Wasm) {
		t.Errorf("the program is %s, want app.<hash>.wasm of its contents (%s)", res.Wasm, HashedName("app.wasm", wasm))
	}
	if !bytes.HasPrefix(wasm, []byte("\x00asm")) {
		t.Error("the program is not a WebAssembly module")
	}
	gz, err := os.ReadFile(filepath.Join(out, res.Wasm+".gz"))
	if err != nil {
		t.Fatal(err)
	}
	if unzipped := gunzip(t, gz); !bytes.Equal(unzipped, wasm) {
		t.Errorf("%s.gz does not hold %s", res.Wasm, res.Wasm)
	}
	if res.WasmSize != int64(len(wasm)) || res.GzipSize != int64(len(gz)) || res.BrotliSize != -1 || res.Dir != out {
		t.Errorf("result %+v, want sizes %d, %d and -1 in %s", res, len(wasm), len(gz), out)
	}
	// wasm_exec.js is the one of the Go that built the program, under a name with its hash.
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(goroot)), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Page.WasmExec != HashedName("wasm_exec.js", want) {
		t.Errorf("wasm_exec.js is %s, want %s", res.Page.WasmExec, HashedName("wasm_exec.js", want))
	}
	got, err := os.ReadFile(filepath.Join(out, res.Page.WasmExec))
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s is not the wasm_exec.js of GOROOT (err %v)", res.Page.WasmExec, err)
	}
	// The audio worklet is the one the toolkit embeds, and it registers the processors that the platform opens by name.
	worklet, err := os.ReadFile(filepath.Join(out, web.AudioWorkletFile))
	if err != nil || string(worklet) != AudioWorkletJS() {
		t.Errorf("%s is not the embedded worklet (err %v)", web.AudioWorkletFile, err)
	}
	for _, name := range []string{web.AudioPlaybackProcessor, web.AudioCaptureProcessor} {
		if !strings.Contains(string(worklet), `registerProcessor("`+name+`"`) {
			t.Errorf("the worklet does not register %q", name)
		}
	}
	// A program that does not link package widgets gets no fonts.
	if len(res.Page.Fonts) != 0 {
		t.Errorf("fonts %v for a program without widgets", res.Page.Fonts)
	}
	index, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<title>hello</title>", `"hostElement":"#stage"`, `"wasm":"` + res.Wasm + `"`, `<div id="stage">`,
		`<script src="` + res.Page.WasmExec + `">`} {
		if !strings.Contains(string(index), want) {
			t.Errorf("index.html lacks %q", want)
		}
	}
}

// TestBuildWritesTheFontsOfAnApp builds the counter: Roboto and the Material icons are files beside the program, which the
// loader fetches, and so are the Cupertino icons, which material links; none of them is in the program.
func TestBuildWritesTheFontsOfAnApp(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the counter for the web")
	}
	out := t.TempDir()
	res, err := Build(context.Background(), BuildOptions{Package: "./examples/counter", Dir: filepath.Join("..", ".."), OutDir: out})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	wasm, err := os.ReadFile(filepath.Join(out, res.Wasm))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Page.StartFonts, []string{"Roboto", "MaterialIcons"}; !slices.Equal(got, want) {
		t.Errorf("start fonts %v, want %v", got, want)
	}
	for _, f := range BundledFonts() {
		name, ok := res.Page.Fonts[f.Family]
		if !ok {
			t.Errorf("the build has no file for %s", f.Family)
			continue
		}
		data := f.Data()
		if name != "fonts/"+HashedName(f.File, data) {
			t.Errorf("%s is in %s, want fonts/%s", f.Family, name, HashedName(f.File, data))
		}
		got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, data) {
			t.Errorf("%s is not the bundled font (err %v)", name, err)
		}
		gz, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)+".gz"))
		if err != nil || !bytes.Equal(gunzip(t, gz), data) {
			t.Errorf("%s.gz does not hold the font (err %v)", name, err)
		}
		if embeddedIn(wasm, data) {
			t.Errorf("the program embeds %s, which the page fetches", f.Family)
		}
	}
}

// gunzip returns what the gzip data holds.
func gunzip(t *testing.T, gz []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestHashedNames(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"app.0123456789abcdef.wasm", true}, {"app.0123456789abcdef.wasm.gz", true}, {"app.0123456789abcdef.wasm.br", true},
		{"/fonts/Roboto.0123456789abcdef.ttf", true}, {"wasm_exec.0123456789abcdef.js", true},
		{"app.wasm", false}, {"index.html", false}, {"app.0123456789ABCDEF.wasm", false}, {"app.0123456789abcde.wasm", false},
		{"app.0123456789abcdef.wasm.zip", false}, {"glutter-audio-worklet.js", false},
	}
	for _, tt := range tests {
		if got := IsHashedName(tt.name); got != tt.want {
			t.Errorf("IsHashedName(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
	if got := HashedName("app.wasm", []byte("x")); got != "app.2d711642b726b044.wasm" {
		t.Errorf("HashedName = %q", got)
	}
}

func TestBuildRelease(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a wasm program")
	}
	dir := t.TempDir()
	debug, err := Build(context.Background(), BuildOptions{Package: "./testdata/hello", OutDir: filepath.Join(dir, "debug"), Debug: true})
	if err != nil {
		t.Fatal(err)
	}
	release, err := Build(context.Background(), BuildOptions{Package: "./testdata/hello", OutDir: filepath.Join(dir, "release")})
	if err != nil {
		t.Fatal(err)
	}
	if release.WasmSize >= debug.WasmSize {
		t.Errorf("the release build (%d bytes) is not smaller than the debug one (%d): -s -w did not apply", release.WasmSize, debug.WasmSize)
	}
}

func TestBuildFailures(t *testing.T) {
	tests := []struct {
		name string
		opts BuildOptions
		tag  string
		fn   string
		meta string
	}{
		{"no package", BuildOptions{OutDir: t.TempDir()}, "WebBuildFailed", "Build", ""},
		{"does not compile", BuildOptions{Package: "./testdata/broken", OutDir: t.TempDir()}, "WebBuildFailed", "Build->runGo", "undefined"},
		{"no such package", BuildOptions{Package: "./testdata/nothing", OutDir: t.TempDir()}, "WebBuildFailed", "Build->runGo", "nothing"},
		{"output directory is a file", BuildOptions{Package: "./testdata/hello", OutDir: filepath.Join(fileIn(t), "sub")}, "WebWriteFailed", "Build", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Build(context.Background(), tc.opts)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if appErr.Tag != tc.tag || !appErr.HasRoute(tc.fn+"."+tc.tag) {
				t.Errorf("got %s via %s, want %s via %s", appErr.Tag, appErr.Route(), tc.tag, tc.fn)
			}
			if out, _ := appErr.Metadata["output"].(string); tc.meta != "" && !strings.Contains(out, tc.meta) {
				t.Errorf("the output of the go command %q does not mention %q", out, tc.meta)
			}
		})
	}
}

// fileIn makes a plain file and returns its path.
func fileIn(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestBuildWithBrotli writes the brotli copy of the program with the brotli program, when it is installed.
func TestBuildWithBrotli(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a wasm program")
	}
	brotli, err := exec.LookPath("brotli")
	if err != nil {
		t.Skip("the brotli program is not installed")
	}
	out := t.TempDir()
	res, err := Build(context.Background(), BuildOptions{Package: "./testdata/hello", OutDir: out, Brotli: true})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	wasm, err := os.ReadFile(filepath.Join(out, res.Wasm))
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(out, res.Wasm+".br"))
	if err != nil || st.Size() != res.BrotliSize {
		t.Fatalf("%s.br: %v, size %d, want %d", res.Wasm, err, st.Size(), res.BrotliSize)
	}
	plain, err := exec.Command(brotli, "-d", "-c", filepath.Join(out, res.Wasm+".br")).Output()
	if err != nil || !bytes.Equal(plain, wasm) {
		t.Errorf("%s.br does not hold the program (err %v)", res.Wasm, err)
	}
}

func TestWriteBrotliFailsWithWebBuildFailed(t *testing.T) {
	tests := []struct {
		name     string
		noBrotli bool
	}{
		{"a file that is not there", false},
		{"no brotli program", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := exec.LookPath("brotli"); err != nil && !tt.noBrotli {
				t.Skip("the brotli program is not installed")
			}
			if tt.noBrotli {
				t.Setenv("PATH", t.TempDir())
			}
			_, err := writeBrotli(context.Background(), filepath.Join(t.TempDir(), "none.wasm"))
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute("writeBrotli.WebBuildFailed") {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}
