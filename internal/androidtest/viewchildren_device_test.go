//go:build glutter_android

package androidtest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/issues"
)

// TestAndroidAViewKeepsDrawingWhenItsOverlaysComeAndGo is the issue "viewport3d.View stops drawing when Children goes
// from none to one (or back)" (step 68.1) on the emulator, with Vulkan: examples/dev/viewchildren changes the overlays
// and the navigation of a 3D view, picks a plate of the scene after each change, and logs the report of internal/issues.
func TestAndroidAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	appID := installApp(ctx, t, e, "./examples/dev/viewchildren")
	t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
	if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": "vulkan"}); err != nil {
		t.Fatal(Describe(err))
	}
	log, err := e.WaitLog(ctx, appID, issues.DoneLine, 5*time.Minute)
	if err != nil {
		t.Fatal(Describe(err))
	}
	rep, err := issues.ParseViewChildren(strings.Split(log, "\n"))
	if err != nil {
		t.Fatal(Describe(err))
	}
	t.Logf("%s", strings.Join(rep.Lines(), "\n"))
	if rep.Platform != "android" {
		t.Errorf("the app ran as %q, want android", rep.Platform)
	}
	for _, p := range rep.Problems() {
		t.Error(p)
	}
	if t.Failed() {
		t.Logf("the log:\n%s", log)
	}
}
