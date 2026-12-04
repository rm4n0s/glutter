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

// TestWineAViewKeepsDrawingWhenItsOverlaysComeAndGo is the issue "viewport3d.View stops drawing when Children goes from
// none to one (or back)" (step 68.1) on Windows, under Wine, with Direct3D 12: examples/dev/viewchildren, built for
// Windows, changes the overlays and the navigation of a 3D view, picks a plate of the scene after each change, and
// prints the report of internal/issues. Run it with
// `go test -tags glutter_wine -p 1 -run AViewKeepsDrawingWhenItsOverlaysComeAndGo -v ./examples`.
func TestWineAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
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
		Package: "./examples/dev/viewchildren", Dir: h.Root, Out: filepath.Join(t.TempDir(), "viewchildren.exe"),
	})
	if err != nil {
		t.Fatalf("glutter-windows build ./examples/dev/viewchildren: %v", err)
	}
	run, err := h.Run(ctx, res.Exes[0].Path, winetest.RunOptions{Env: []string{"GLUTTER_RENDERER=d3d12"}, Timeout: 5 * time.Minute})
	if err != nil || run.ExitCode != 0 {
		t.Fatalf("the app: %v, status %d\n%s", err, run.ExitCode, run.Output)
	}
	if !strings.Contains(run.Output, issues.DoneLine) {
		t.Fatalf("the app did not finish the reproduction:\n%s", run.Output)
	}
	rep, err := issues.ParseViewChildren(strings.Split(run.Output, "\n"))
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
