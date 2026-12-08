//go:build darwin && !ios && glutter_display

package docs_test

import (
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/consumertest"
)

// TestMacOSAnotherModuleBuildsWithGlutter is the issue "Glutter in another module" (step 75.1) on macOS (step 76.1): in the
// module of another program (internal/consumertest), `go run github.com/rm4n0s/glutter/cmd/glutter-macos build -debug` makes
// a bundle of its counter, as a visitor of the site would, and the bundle's executable runs with Metal as an accessory app (it
// never takes the focus) until the engine's self-capture saves its first frame and ends it. The log must have the engine's
// "first frame presented" line with Metal and no panic, and the frame more than one color. Run it with
// `go test -tags glutter_display -run AnotherModuleBuildsWithGlutter -v ./docs`.
func TestMacOSAnotherModuleBuildsWithGlutter(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Glutter's tool and an app in another module")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := consumertest.Module(t, root)
	dir := t.TempDir()
	app := filepath.Join(dir, "counter.app")
	consumertest.Go(t, mod, nil, "run", "github.com/rm4n0s/glutter/cmd/glutter-macos", "build", "-debug", "-name", "counter", "-o", app, "./counter")
	exe := filepath.Join(app, "Contents", "MacOS", "counter")
	if _, err := os.Stat(exe); err != nil {
		t.Fatalf("glutter-macos made no executable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	shot := filepath.Join(dir, "first-frame.png")
	var out strings.Builder
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), "GLUTTER_RENDERER=metal", "GLUTTER_FRAME_STATS=1", "GLUTTER_MACOS_ACCESSORY=1", "GLUTTER_SCREENSHOT="+shot)
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		t.Fatalf("the counter of another module: %v\n%s", err, out.String())
	}
	log := out.String()
	for _, bad := range []string{"panic:", "fatal error:", "goroutine "} {
		if strings.Contains(log, bad) {
			t.Errorf("the log has %q:\n%s", bad, log)
		}
	}
	first := ""
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "first frame presented") {
			first = line
			break
		}
	}
	if first == "" {
		t.Fatalf("the counter logged no first frame:\n%s", log)
	}
	if !strings.Contains(first, `renderer=metal`) && !strings.Contains(first, `renderer="metal`) {
		t.Errorf("the first frame was not drawn by Metal: %s", first)
	}
	t.Logf("first frame: %s", first)
	if n := frameColors(t, shot); n < 8 {
		t.Errorf("the frame has %d colors in a sample, want a drawn window", n)
	}
}

// frameColors reads the PNG that an app saved and counts its colors in a sample, up to 8.
func frameColors(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("the app saved no frame: %v", err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("the frame: %v", err)
	}
	colors := map[[3]uint32]bool{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y && len(colors) < 8; y += 3 {
		for x := b.Min.X; x < b.Max.X && len(colors) < 8; x += 3 {
			r, g, bl, _ := img.At(x, y).RGBA()
			colors[[3]uint32{r, g, bl}] = true
		}
	}
	return len(colors)
}
