//go:build linux && !android && glutter_display

package examples

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/issues"
)

// TestDisplayAnAppInTheTrayBuildsWhileItsWindowIsHidden is the issue "An app in the tray" (step 65.1)
// on the Linux desktop, on a real display server: examples/dev/hiddentray, on a Wayland compositor
// (scripts/headless-wayland.sh) and on an X server (scripts/headless-x11.sh), with the renderer that
// the machine gives and with the software renderer. The app asks for its window to be minimized and
// reads IsMinimized, hides its window, changes the state from a goroutine, and prints the report of
// internal/issues: the window is really off the screen, the platform gives no frame, and the tree is
// built all the same. Before the step nothing was built until the window was shown. The app is given
// no session bus, so that its tray reaches nothing of the desktop of the machine. Run it with
// `scripts/headless-wayland.sh -- go test -tags glutter_display -run AnAppInTheTrayBuildsWhileItsWindowIsHidden -v ./examples`
// and again under scripts/headless-x11.sh.
func TestDisplayAnAppInTheTrayBuildsWhileItsWindowIsHidden(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "hiddentray")
	build, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(build, "go", "build", "-o", bin, "./examples/dev/hiddentray")
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./examples/dev/hiddentray: %v\n%s", err, out)
	}
	nobody := "unix:path=" + filepath.Join(t.TempDir(), "nobody")
	for _, tt := range []struct {
		name, backend, display, renderer string
	}{
		{"wayland", "wayland", "WAYLAND_DISPLAY", ""},
		{"wayland, the software renderer", "wayland", "WAYLAND_DISPLAY", "soft"},
		{"x11", "x11", "DISPLAY", ""},
		{"x11, the software renderer", "x11", "DISPLAY", "soft"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if os.Getenv(tt.display) == "" {
				t.Skipf("%s is not set (run under scripts/headless-%s.sh)", tt.display, tt.backend)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			app := exec.CommandContext(ctx, bin)
			app.WaitDelay = 5 * time.Second
			app.Env = append(os.Environ(), "GLUTTER_BACKEND="+tt.backend, "DBUS_SESSION_BUS_ADDRESS="+nobody)
			if tt.renderer != "" {
				app.Env = append(app.Env, "GLUTTER_RENDERER="+tt.renderer)
			}
			out, err := app.CombinedOutput()
			if err != nil {
				t.Fatalf("the app failed: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), issues.DoneLine) {
				t.Fatalf("the app did not finish the reproduction:\n%s", out)
			}
			rep, err := issues.ParseHiddenTray(strings.Split(string(out), "\n"))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s", strings.Join(rep.Lines(), "\n"))
			if rep.Platform != "linux-"+tt.backend {
				t.Errorf("the app ran as %q, want linux-%s", rep.Platform, tt.backend)
			}
			for _, p := range rep.Problems() {
				t.Error(p)
			}
			if t.Failed() {
				t.Logf("the output:\n%s", out)
			}
		})
	}
}
