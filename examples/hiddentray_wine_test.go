//go:build linux && glutter_wine

package examples

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/winetest"
	"github.com/rm4n0s/glutter/internal/wintool"
)

// TestWineAnAppInTheTrayBuildsWhileItsWindowIsHidden is the issue "An app in the tray" (step 65.1) on Windows,
// under Wine: examples/dev/hiddentray, built for Windows, asks for its window to be minimized and reads
// IsMinimized, hides its window (ShowWindow SW_HIDE), changes the state that the tooltip of its notify icon shows
// from a goroutine, and prints the report of internal/issues. The window is off the screen, Windows gives it no
// frame, and the tree is built all the same, so the icon says what is true. Before the step nothing was built
// until the window was shown. Run it with
// `go test -tags glutter_wine -p 1 -run AnAppInTheTrayBuildsWhileItsWindowIsHidden -v ./examples`.
func TestWineAnAppInTheTrayBuildsWhileItsWindowIsHidden(t *testing.T) {
	h, err := winetest.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := h.Stop(stop); err != nil {
			t.Errorf("Stop: %v", err)
		}
		if left := winetest.Leftovers(h.Root); len(left) > 0 {
			t.Errorf("processes left running:\n%s", strings.Join(left, "\n"))
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	res, err := wintool.Build(ctx, wintool.ExecRunner{}, wintool.BuildOptions{
		Debug:   true,
		Package: "./examples/dev/hiddentray", Dir: h.Root, Out: filepath.Join(t.TempDir(), "hiddentray.exe"),
	})
	if err != nil {
		t.Fatalf("glutter-windows build ./examples/dev/hiddentray: %v", err)
	}
	run, err := h.Run(ctx, res.Exes[0].Path, winetest.RunOptions{Env: []string{"GLUTTER_RENDERER=soft"}, Timeout: 5 * time.Minute})
	if err != nil || run.ExitCode != 0 {
		t.Fatalf("the app: %v, status %d\n%s", err, run.ExitCode, run.Output)
	}
	lines := strings.Split(run.Output, "\n")
	if !strings.Contains(run.Output, issues.DoneLine) {
		t.Fatalf("the app did not finish the reproduction:\n%s", run.Output)
	}
	rep, err := issues.ParseHiddenTray(lines)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", strings.Join(rep.Lines(), "\n"))
	if rep.Platform != "windows" {
		t.Errorf("the app ran as %q, want windows", rep.Platform)
	}
	for _, p := range rep.Problems() {
		t.Error(p)
	}
	if t.Failed() {
		t.Logf("the output:\n%s", run.Output)
	}
}
