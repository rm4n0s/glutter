//go:build darwin && !ios && glutter_display

package examples

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/mactool"
)

// TestMacOSAnAppInTheTrayBuildsWhileItsWindowIsHidden runs the hidden-tray reproduction in an app with a real macOS status item.
func TestMacOSAnAppInTheTrayBuildsWhileItsWindowIsHidden(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	res, err := mactool.Build(ctx, mactool.BuildOptions{Debug: true, Package: "./examples/dev/hiddentray", Dir: "..",
		Out: filepath.Join(t.TempDir(), "hiddentray.app"), Name: "hiddentray"})
	if err != nil {
		t.Fatalf("build hiddentray: %v", err)
	}
	run, stop := context.WithTimeout(ctx, 3*time.Minute)
	defer stop()
	cmd := exec.CommandContext(run, res.Layout.Executable)
	cmd.Env = append(cmd.Environ(), "GLUTTER_MACOS_ACCESSORY=1")
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run hiddentray: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), issues.DoneLine) {
		t.Fatalf("the app did not finish the reproduction:\n%s", out)
	}
	rep, err := issues.ParseHiddenTray(strings.Split(string(out), "\n"))
	if err != nil {
		t.Fatalf("the report: %+v\n%s", err, out)
	}
	t.Log(strings.Join(rep.Lines(), "\n"))
	if rep.Platform != "macos" || rep.Hides != issues.HiddenTrayYes {
		t.Errorf("platform %q hides %q, want macos hides yes", rep.Platform, rep.Hides)
	}
	for _, problem := range rep.Problems() {
		t.Error(problem)
	}
	if t.Failed() {
		t.Logf("the app output:\n%s", out)
	}
}
