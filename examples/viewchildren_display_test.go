//go:build linux && !android && glutter_display

package examples

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/issues"
)

// TestDisplayAViewKeepsDrawingWhenItsOverlaysComeAndGo is the issue "viewport3d.View stops drawing when Children goes
// from none to one (or back)" (step 68.1) on the Linux desktop, with Vulkan: examples/dev/viewchildren, on a Wayland
// compositor (scripts/headless-wayland.sh) and on an X server (scripts/headless-x11.sh), changes the overlays and the
// navigation of a 3D view, picks a plate of the scene after each change, and prints the report of internal/issues.
// Before the step every pick after the first child came was answered with PickUnavailable. OpenGL ES has no GPU device
// on the desktop, so the view shows its fallback there. Run it with
// `scripts/headless-wayland.sh -- go test -tags glutter_display -run AViewKeepsDrawingWhenItsOverlaysComeAndGo -v ./examples`
// and again under scripts/headless-x11.sh.
func TestDisplayAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "viewchildren")
	build, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(build, "go", "build", "-tags", "debug_mode", "-o", bin, "./examples/dev/viewchildren")
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./examples/dev/viewchildren: %v\n%s", err, out)
	}
	// Mesa's lavapipe presents to every compositor; the driver of a GPU needs one that draws with it.
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686"}[runtime.GOARCH]
	icd := "/usr/share/vulkan/icd.d/lvp_icd." + arch + ".json"
	if _, err := os.Stat(icd); err != nil {
		t.Skip("Mesa's lavapipe is not installed (sudo dnf install mesa-vulkan-drivers)")
	}
	nobody := "unix:path=" + filepath.Join(t.TempDir(), "nobody")
	for _, tt := range []struct{ backend, display string }{{"wayland", "WAYLAND_DISPLAY"}, {"x11", "DISPLAY"}} {
		t.Run(tt.backend, func(t *testing.T) {
			if os.Getenv(tt.display) == "" {
				t.Skipf("%s is not set (run under scripts/headless-%s.sh)", tt.display, tt.backend)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			app := exec.CommandContext(ctx, bin)
			app.WaitDelay = 5 * time.Second
			app.Env = append(os.Environ(), "GLUTTER_BACKEND="+tt.backend, "GLUTTER_RENDERER=vulkan", "VK_DRIVER_FILES="+icd, "DBUS_SESSION_BUS_ADDRESS="+nobody)
			out, err := app.CombinedOutput()
			if err != nil {
				t.Fatalf("the app failed: %v\n%s", err, out)
			}
			checkViewChildren(t, "linux-"+tt.backend, string(out))
		})
	}
}

// checkViewChildren reads the report of examples/dev/viewchildren from its output and checks it.
func checkViewChildren(t *testing.T, platform, out string) {
	t.Helper()
	if !strings.Contains(out, issues.DoneLine) {
		t.Fatalf("the app did not finish the reproduction:\n%s", out)
	}
	rep, err := issues.ParseViewChildren(strings.Split(out, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", strings.Join(rep.Lines(), "\n"))
	if rep.Platform != platform {
		t.Errorf("the app ran as %q, want %s", rep.Platform, platform)
	}
	for _, p := range rep.Problems() {
		t.Error(p)
	}
	if t.Failed() {
		t.Logf("the output:\n%s", out)
	}
}
