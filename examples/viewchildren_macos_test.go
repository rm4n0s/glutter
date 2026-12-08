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

// TestMacOSAViewKeepsDrawingWhenItsOverlaysComeAndGo is the issue "viewport3d.View stops drawing when Children goes from
// none to one (or back)" (step 68.1) on macOS, with Metal (step 69.1): examples/dev/viewchildren, built as a signed bundle
// with glutter-macos's library (mactool), changes the overlays and the navigation of a 3D view, picks a plate of the scene
// after each change, and prints the report of internal/issues. Before the fix every pick after the first child came was
// answered with PickUnavailable. The app is an accessory app, which never takes the focus. Run it with
// `go test -tags glutter_display -run AViewKeepsDrawingWhenItsOverlaysComeAndGo -v ./examples`.
func TestMacOSAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	res, err := mactool.Build(ctx, mactool.BuildOptions{Debug: true, Package: "./examples/dev/viewchildren", Dir: "..",
		Out: filepath.Join(dir, "viewchildren.app"), Name: "viewchildren"})
	if err != nil {
		t.Fatalf("glutter-macos build ./examples/dev/viewchildren: %v", err)
	}
	var out strings.Builder
	run, stop := context.WithTimeout(ctx, 5*time.Minute)
	defer stop()
	cmd := exec.CommandContext(run, res.Layout.Executable)
	cmd.Env = append(os.Environ(), "GLUTTER_MACOS_ACCESSORY=1", "GLUTTER_RENDERER=metal")
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		t.Fatalf("the app: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), issues.DoneLine) {
		t.Fatalf("the app did not finish the reproduction:\n%s", out.String())
	}
	rep, err := issues.ParseViewChildren(strings.Split(out.String(), "\n"))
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
