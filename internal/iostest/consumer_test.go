//go:build glutter_ios

package iostest_test

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/consumertest"
	"github.com/rm4n0s/glutter/internal/iostest"
)

// TestIOSAnotherModuleBuildsWithGlutter is the issue "Glutter in another module" (step 75.1) on iOS, in the Simulator (step
// 76.1): in the module of another program (internal/consumertest), `go run github.com/rm4n0s/glutter/cmd/glutter-ios build -sim
// -debug` makes a Simulator bundle of its counter, as a visitor of the site would; the bundle is installed on an iPhone and runs
// with Metal until the engine's self-capture saves its first frame in the app's container. The log must say that Metal drew and
// have no panic, and the frame must have more than one color.
func TestIOSAnotherModuleBuildsWithGlutter(t *testing.T) {
	root, err := iostest.ModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	h := iostest.New(t)
	mod := consumertest.Module(t, root)
	const id = "dev.glutter.consumer.counter"
	bundle := filepath.Join(t.TempDir(), "counter.app")
	consumertest.Go(t, mod, nil, "run", "github.com/rm4n0s/glutter/cmd/glutter-ios", "build", "-sim", "-debug", "-id", id, "-name", "counter", "-o", bundle, "./counter")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	dev, err := h.Device(ctx, "iphone")
	if err != nil {
		t.Fatalf("device: %v", err)
	}
	if err := h.Simctl.Install(ctx, dev.UDID, bundle); err != nil {
		t.Fatalf("install: %v", err)
	}
	container, err := h.Simctl.Container(ctx, dev.UDID, id)
	if err != nil {
		t.Fatalf("container: %v", err)
	}
	shot := filepath.Join(container, "Documents", "first-frame.png")
	if err := os.Remove(shot); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	app, err := h.Launch(ctx, dev.UDID, id, "GLUTTER_RENDERER=metal", "GLUTTER_SCREENSHOT="+shot)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	defer app.Stop()
	colors := -1
	for deadline := time.Now().Add(3 * time.Minute); colors < 0; {
		if f, err := os.Open(shot); err == nil {
			img, err := png.Decode(f)
			if cerr := f.Close(); cerr != nil {
				t.Error(cerr)
			}
			if err == nil {
				seen := map[[3]uint32]bool{}
				b := img.Bounds()
				for y := b.Min.Y; y < b.Max.Y && len(seen) < 8; y += 5 {
					for x := b.Min.X; x < b.Max.X && len(seen) < 8; x += 5 {
						r, g, bl, _ := img.At(x, y).RGBA()
						seen[[3]uint32{r, g, bl}] = true
					}
				}
				colors = len(seen)
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the counter of another module saved no frame; output:\n%s", strings.Join(app.Output(), "\n"))
		}
		time.Sleep(200 * time.Millisecond)
	}
	out := strings.Join(app.Output(), "\n")
	for _, bad := range []string{"panic:", "fatal error:", "goroutine "} {
		if strings.Contains(out, bad) {
			t.Errorf("the log has %q:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, `renderer="metal`) {
		t.Errorf("metal was not the renderer; output:\n%s", out)
	}
	if colors < 8 {
		t.Errorf("the frame has %d colors in a sample, want a drawn window", colors)
	}
}
