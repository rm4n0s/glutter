//go:build glutter_ios

package iostest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/iostest"
	"github.com/rm4n0s/glutter/internal/issues"
)

// TestIOSAViewKeepsDrawingWhenItsOverlaysComeAndGo is the issue "viewport3d.View stops drawing when Children goes from none
// to one (or back)" (step 68.1) on iOS, in the Simulator, with Metal (step 69.1): examples/dev/viewchildren, the app of the
// Linux, Wine, emulator and macOS runners, built for the Simulator, changes the overlays and the navigation of a 3D view,
// picks a plate of the scene after each change, and prints the report of internal/issues into its console.
func TestIOSAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	h := iostest.New(t)
	dev, res := installed(t, h, "./examples/dev/viewchildren")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	app, err := h.Launch(ctx, dev.UDID, res.Info.ID)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if _, err := app.WaitFor(issues.DoneLine, 5*time.Minute); err != nil {
		t.Fatalf("the app did not finish the reproduction: %v\noutput:\n%s", err, strings.Join(app.Output(), "\n"))
	}
	out := app.Output()
	rep, err := issues.ParseViewChildren(out)
	if err != nil {
		t.Fatalf("the report: %+v", err)
	}
	for _, line := range rep.Lines() {
		t.Log(line)
	}
	if rep.Platform != "ios" {
		t.Errorf("the app ran as %q, want ios", rep.Platform)
	}
	for _, p := range rep.Problems() {
		t.Error(p)
	}
	if t.Failed() {
		t.Logf("the output:\n%s", strings.Join(out, "\n"))
	}
}
