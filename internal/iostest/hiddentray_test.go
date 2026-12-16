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

// TestIOSAnAppInTheTrayBuildsWhileItsWindowIsHidden verifies that iOS still builds after a request to hide its scene window.
func TestIOSAnAppInTheTrayBuildsWhileItsWindowIsHidden(t *testing.T) {
	h := iostest.New(t)
	dev, res := installed(t, h, "./examples/dev/hiddentray")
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
	rep, err := issues.ParseHiddenTray(out)
	if err != nil {
		t.Fatalf("the report: %+v\n%s", err, strings.Join(out, "\n"))
	}
	t.Log(strings.Join(rep.Lines(), "\n"))
	if rep.Platform != "ios" || rep.Hides != issues.HiddenTrayNo {
		t.Errorf("platform %q hides %q, want ios hides no", rep.Platform, rep.Hides)
	}
	for _, problem := range rep.Problems() {
		t.Error(problem)
	}
}
