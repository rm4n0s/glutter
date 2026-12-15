//go:build !js

package examples

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// counterBytes is the size of examples/counter built for linux/amd64 without cgo when step 73.6 set the budget
// (Go 1.27.4): 40,293,336 bytes, where it was 53.2 MB before the step.
const counterBytes int64 = 40_293_336

// reflectMethods returns the functions that the linker's -dumpdep output marks <ReflectMethod>: functions that
// look methods up by reflection (reflect.Value.Method, MethodByName). When one is reachable the linker keeps
// every exported method of every type that may be put into an interface, because any of them may be called.
func reflectMethods(dumpdep string) []string {
	seen := map[string]bool{}
	var out []string
	for line := range strings.SplitSeq(dumpdep, "\n") {
		from, _, _ := strings.Cut(line, " -> ")
		name, ok := strings.CutSuffix(strings.TrimSpace(from), " <ReflectMethod>")
		if ok && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// TestTheProgramStaysSmall checks the budget of step 73.6: examples/counter, built for Linux, is at most 5% larger
// than when the budget was set, and the linker reaches no function that looks methods up by reflection. Such a
// function made the binary keep every exported method of the module and of its dependencies: godbus's Export,
// 13 MB of 53 (the D-Bus objects now give the bus tables of their methods, internal/dbus.Object). A failure of the
// second check names the function; follow the linker's graph (-ldflags=-dumpdep) to who calls it.
func TestTheProgramStaysSmall(t *testing.T) {
	if testing.Short() {
		t.Skip("builds examples/counter; skipped by -short")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out := filepath.Join(t.TempDir(), "counter")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", out, "-ldflags=-dumpdep", "./examples/counter")
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "GOFLAGS=")
	var dump strings.Builder
	cmd.Stderr = &dump
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build: %v\n%.2000s", err, dump.String())
	}
	tests := []struct {
		name  string
		check func(t *testing.T)
	}{
		{"size", func(t *testing.T) {
			fi, err := os.Stat(out)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("examples/counter: %d bytes, the budget's base %d", fi.Size(), counterBytes)
			if limit := counterBytes * 105 / 100; fi.Size() > limit {
				t.Errorf("examples/counter is %d bytes, more than the budget of %d (%d and 5%%)", fi.Size(), limit, counterBytes)
			}
		}},
		{"no method found by reflection", func(t *testing.T) {
			if !strings.Contains(dump.String(), " -> ") {
				t.Fatalf("the linker printed no graph for -dumpdep: %.500s", dump.String())
			}
			if fns := reflectMethods(dump.String()); len(fns) > 0 {
				t.Errorf("the program reaches functions that look methods up by reflection, so it keeps every exported method: %s",
					strings.Join(fns, ", "))
			}
		}},
		{"no unused service code", func(t *testing.T) {
			// The counter never asks for HTTP, video or PulseAudio playback.
			// Eager initialization can make their entry points reachable again.
			for _, symbol := range []string{
				"github.com/rm4n0s/glutter/painting.platformHTTPClient",
				"github.com/rm4n0s/glutter/internal/platform/linux/gst.onSourceSetup",
				"github.com/rm4n0s/glutter/internal/platform/linux/pulse.onStreamRequest",
			} {
				if strings.Contains(dump.String(), " -> "+symbol+"\n") {
					t.Errorf("the counter links unused service code: %s", symbol)
				}
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, tt.check)
	}
}

// webSizes are the limits of the release builds for the web (stripped, as glutter-web build makes them) that step 83.2 set, a
// little above the sizes it reached; the counter's raw limit is the target of step 83.1 itself. Brotli is checked when the
// brotli program is installed.
var webSizes = []struct {
	pkg                 string
	raw, gzip, brotli   int64
	reachedRaw, reached string
}{
	{"./examples/counter", 36 << 20, 7_700_000, 5_250_000, "35.97 MiB", "gzip 7.30 MiB, brotli 4.94 MiB"},
	{"./examples/gallery", 60 << 20, 11_250_000, 7_450_000, "58.46 MiB", "gzip 10.52 MiB, brotli 6.97 MiB"},
}

// TestTheWebProgramsStaySmall checks the web sizes of step 83.2 (docs/PERFORMANCE.md, "What a web app downloads and does
// before its first frame"): app.wasm raw, with gzip and with brotli under the limits of webSizes; and the counter links
// none of net/http, crypto/tls and crypto/x509 (the platform's fetch requests the network images, painting.HTTPClient).
func TestTheWebProgramsStaySmall(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the examples for the web; skipped by -short")
	}
	env := append(os.Environ(), "CGO_ENABLED=0", "GOOS=js", "GOARCH=wasm", "GOFLAGS=")
	t.Run("no net/http", func(t *testing.T) {
		cmd := exec.Command("go", "list", "-deps", "./examples/counter")
		cmd.Dir, cmd.Env = "..", env
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list: %v", err)
		}
		for _, pkg := range strings.Fields(string(out)) {
			if pkg == "net/http" || pkg == "crypto/tls" || pkg == "crypto/x509" {
				t.Errorf("the counter's web build links %s", pkg)
			}
		}
	})
	brotli, brotliErr := exec.LookPath("brotli")
	for _, ws := range webSizes {
		t.Run(filepath.Base(ws.pkg), func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "app.wasm")
			buildCtx, cancelBuild := context.WithTimeout(context.Background(), 5*time.Minute)
			cmd := exec.CommandContext(buildCtx, "go", "build", "-o", out, "-ldflags=-s -w", ws.pkg)
			cmd.Dir, cmd.Env = "..", env
			msg, err := cmd.CombinedOutput()
			cancelBuild()
			if err != nil {
				t.Fatalf("go build: %v\n%s", err, msg)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			var zipped bytes.Buffer
			zw, err := gzip.NewWriterLevel(&zipped, gzip.BestCompression)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := zw.Write(data); err != nil {
				t.Fatal(err)
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s: %d bytes, gzip %d (step 83.2 reached %s, %s)", ws.pkg, len(data), zipped.Len(), ws.reachedRaw, ws.reached)
			if int64(len(data)) > ws.raw {
				t.Errorf("%s is %d bytes for the web, more than the limit of %d", ws.pkg, len(data), ws.raw)
			}
			if int64(zipped.Len()) > ws.gzip {
				t.Errorf("%s is %d bytes with gzip, more than the limit of %d", ws.pkg, zipped.Len(), ws.gzip)
			}
			if brotliErr != nil {
				t.Log("the brotli program is not installed: brotli is not checked")
				return
			}
			brotliCtx, cancelBrotli := context.WithTimeout(context.Background(), 5*time.Minute)
			br, err := exec.CommandContext(brotliCtx, brotli, "-q", "11", "-c", out).Output()
			cancelBrotli()
			if err != nil {
				t.Fatalf("brotli: %v", err)
			}
			if int64(len(br)) > ws.brotli {
				t.Errorf("%s is %d bytes with brotli, more than the limit of %d", ws.pkg, len(br), ws.brotli)
			}
		})
	}
}
