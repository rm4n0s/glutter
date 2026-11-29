//go:build glutter_android

package androidtest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/issues"
)

// TestAndroidAnAppInTheTrayBuildsWhileItsWindowIsHidden is the issue "An app in the tray" (step 65.1) on the
// emulator: examples/dev/hiddentray asks for its window to be minimized and reads IsMinimized, asks for its window
// to be hidden, changes its state from a goroutine and logs the report of internal/issues. Android has no windows
// that an app hides and no tray: the app stays on the screen, its own frames build the changed state, and the
// controller still answers that it was asked to minimize.
func TestAndroidAnAppInTheTrayBuildsWhileItsWindowIsHidden(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	appID := installApp(ctx, t, e, "./examples/dev/hiddentray")
	t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
	if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": "soft"}); err != nil {
		t.Fatal(Describe(err))
	}
	log, err := e.WaitLog(ctx, appID, issues.DoneLine, 2*time.Minute)
	if err != nil {
		t.Fatal(Describe(err))
	}
	rep, err := issues.ParseHiddenTray(strings.Split(log, "\n"))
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
