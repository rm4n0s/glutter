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

// TestIOSTellsWhetherTheDesktopShowsTrayIcons is the issue "The tray's availability" (step 60.1) on iOS, in the Simulator (step
// 61.1): examples/dev/trayavailable, the app of the Wine, emulator and macOS runners, built for the Simulator, asks
// desktop.TrayAvailable from a goroutine, places a SystemTray and prints the report of internal/issues into its console. An iPhone
// shows no tray icons, so the answer is no and the tray reports TrayUnavailable (its cause DBusUnavailableOnIOS).
func TestIOSTellsWhetherTheDesktopShowsTrayIcons(t *testing.T) {
	h := iostest.New(t)
	dev, res := installed(t, h, "./examples/dev/trayavailable")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	app, err := h.Launch(ctx, dev.UDID, res.Info.ID)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if _, err := app.WaitFor(issues.DoneLine, 3*time.Minute); err != nil {
		t.Fatalf("the app did not finish the reproduction: %v\noutput:\n%s", err, strings.Join(app.Output(), "\n"))
	}
	out := app.Output()
	rep, err := issues.ParseTrayAvailable(out)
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
