//go:build darwin && !ios && glutter_display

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
	"github.com/rm4n0s/glutter/internal/mactool"
)

// TestMacOSTellsWhetherTheDesktopShowsTrayIcons is the issue "The tray's availability" (step 60.1) on macOS (step 61.1):
// examples/dev/trayavailable, built as a signed bundle with glutter-macos's library (mactool), asks desktop.TrayAvailable from a
// goroutine, places a SystemTray (an NSStatusItem of the menu bar) and prints the report of internal/issues. A Mac has a menu bar,
// so the answer is yes and the tray is shown (it reports nothing). The app is an accessory app, which never takes the focus. Run it
// with `go test -tags glutter_display -run TellsWhetherTheDesktopShowsTrayIcons -v ./examples`.
func TestMacOSTellsWhetherTheDesktopShowsTrayIcons(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	res, err := mactool.Build(ctx, mactool.BuildOptions{Debug: true, Package: "./examples/dev/trayavailable", Dir: "..",
		Out: filepath.Join(dir, "trayavailable.app"), Name: "trayavailable"})
	if err != nil {
		t.Fatalf("glutter-macos build ./examples/dev/trayavailable: %v", err)
	}
	var out strings.Builder
	run, stop := context.WithTimeout(ctx, 3*time.Minute)
	defer stop()
	cmd := exec.CommandContext(run, res.Layout.Executable)
	cmd.Env = append(os.Environ(), "GLUTTER_MACOS_ACCESSORY=1")
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		t.Fatalf("the app: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), issues.DoneLine) {
		t.Fatalf("the app did not finish the reproduction:\n%s", out.String())
	}
	rep, err := issues.ParseTrayAvailable(strings.Split(out.String(), "\n"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", strings.Join(rep.Lines(), "\n"))
	if rep.Platform != "macos" {
		t.Errorf("the app ran as %q, want macos", rep.Platform)
	}
	for _, p := range rep.Problems() {
		t.Error(p)
	}
	if t.Failed() {
		t.Logf("the output:\n%s", out.String())
	}
}
