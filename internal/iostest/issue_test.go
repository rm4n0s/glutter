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

// runIssue installs internal/iostest/issueapp on an iPhone, launches it with GLUTTER_ISSUE naming the issue and returns the lines it
// printed once it printed issues.DoneLine; it fails the test with the app's error when the app printed issues.FailedLine.
func runIssue(t *testing.T, issue string) []string {
	t.Helper()
	h := iostest.New(t)
	dev, res := installed(t, h, "./internal/iostest/issueapp")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	app, err := h.Launch(ctx, dev.UDID, res.Info.ID, issues.Env+"="+issue)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		out := app.Output()
		for _, line := range out {
			if strings.Contains(line, issues.FailedLine) {
				t.Fatalf("the app failed: %s\noutput:\n%s", line, strings.Join(out, "\n"))
			}
			if strings.Contains(line, issues.DoneLine) {
				return out
			}
		}
		if app.Ended() {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the app did not end its report; output:\n%s", strings.Join(app.Output(), "\n"))
	return nil
}

// TestIOSDrawsAFrameThatFillsTheAtlas runs the reproduction of the issue of step 46.1 (internal/issues, atlas-full) on the Metal of
// the Simulator, in an app that draws its frames with the explicit renderer, strict, into a texture of 1920x1080 (step 47.1). The
// check is the one of every other platform.
func TestIOSDrawsAFrameThatFillsTheAtlas(t *testing.T) {
	out := runIssue(t, issues.AtlasFullName)
	rep, err := issues.ParseAtlasFull(out)
	if err != nil {
		t.Fatalf("the report: %+v", err)
	}
	for _, line := range rep.Lines() {
		t.Log(line)
	}
	for _, problem := range rep.Problems() {
		t.Error(problem)
	}
}

// TestIOSKeepsTheMipmapsOfAPicture runs the reproduction of Fishball's issue of step 49.1 (internal/issues, soft-mipmaps) with the
// software renderer of iOS, in an app that draws its frames with shmwindow into the window's IOSurfaces as the engine does (step
// 50.1). The check is the one of every other platform.
func TestIOSKeepsTheMipmapsOfAPicture(t *testing.T) {
	out := runIssue(t, issues.SoftMipmapsName)
	rep, err := issues.ParseSoftMipmaps(out)
	if err != nil {
		t.Fatalf("the report: %+v", err)
	}
	for _, line := range rep.Lines() {
		t.Log(line)
	}
	for _, problem := range rep.Problems() {
		t.Error(problem)
	}
}

// TestIOSLaysOutAndPaintsWithoutBuildingAString checks the allocation budgets and panic context from step 52.1 in the Simulator.
func TestIOSLaysOutAndPaintsWithoutBuildingAString(t *testing.T) {
	out := runIssue(t, issues.GuardAllocsName)
	rep, err := issues.ParseGuardAllocs(out)
	if err != nil {
		t.Fatalf("the report: %+v", err)
	}
	for _, line := range rep.Lines() {
		t.Log(line)
	}
	for _, problem := range rep.Problems() {
		t.Error(problem)
	}
}

// TestIOSHoversOnlyWhenThePointerMoves runs the reproduction of Theatro's issue of step 58.1 (internal/issues, still-hover) on the path of
// the iPad pointer's hover, in an app in the Simulator (step 59.1): the places go through the conversion of what UIHoverGestureRecognizer
// reports and the platform's pointer converter to the handler (ios.Platform.SendHover), not through UIKit's recognizer, because the
// headless Simulator has no pointer to move. The check is the one of every other platform.
func TestIOSHoversOnlyWhenThePointerMoves(t *testing.T) {
	out := runIssue(t, issues.StillHoverName)
	rep, err := issues.ParseStillHover(out)
	if err != nil {
		t.Fatalf("the report: %+v", err)
	}
	for _, line := range rep.Lines() {
		t.Log(line)
	}
	for _, problem := range rep.Problems() {
		t.Error(problem)
	}
}

// TestIOSMetalLayerFollowsItsView runs the reproduction of the issue of step 64.1 (internal/issues, metal-layer) in the Simulator: a
// Metal swap chain on the window's layer, configured at the view's size, the scene turned to landscape, and configured again. The
// layer must have the view's size after each configure and no autoresizing mask: a real iPhone's CALayer has none and raised
// NSInvalidArgumentException at setAutoresizingMask:, which the Simulator's answers, so the mask is what shows the issue here. The
// check is the one of macOS (metal.TestMacOSMetalLayerFollowsItsView).
func TestIOSMetalLayerFollowsItsView(t *testing.T) {
	out := runIssue(t, issues.MetalLayerName)
	rep, err := issues.ParseMetalLayer(out)
	if err != nil {
		t.Fatalf("the report: %+v", err)
	}
	for _, line := range rep.Lines() {
		t.Log(line)
	}
	if rep.Platform != "ios" {
		t.Errorf("the app ran as %q, want ios", rep.Platform)
	}
	for _, problem := range rep.Problems() {
		t.Error(problem)
	}
}
