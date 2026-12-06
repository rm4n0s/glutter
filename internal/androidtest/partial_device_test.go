//go:build glutter_android

package androidtest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/androidtool"
)

// TestAndroidGLESPartialFramesAreWholeFrames: on the emulator's OpenGL ES the gles renderer that draws only the part of the window
// that changed, into the texture of the last frame, reads back the pixels of one that draws each frame whole, over the frames of
// gputest.PartialFrames (step 73.1). The parity app draws them through the window with GLUTTER_PARITY_PARTIAL=1.
func TestAndroidGLESPartialFramesAreWholeFrames(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	appID := installAppWith(ctx, t, e, "./examples/dev/android-parity", androidtool.BuildOptions{})
	if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": "gles", "GLUTTER_PARITY_PARTIAL": "1"}); err != nil {
		t.Fatal(Describe(err))
	}
	if err := e.WaitExit(ctx, appID, 12*time.Minute); err != nil {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("%s\n%s", Describe(err), log)
	}
	files, err := e.PullAppDir(ctx, appID, "files/partial/gles")
	if err != nil {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("%s\n%s", Describe(err), log)
	}
	if _, ok := files["DONE"]; !ok {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("the run did not finish (files: %d)\n%s", len(files), log)
	}
	lines := strings.Split(strings.TrimSpace(string(files["report.txt"])), "\n")
	t.Logf("report: %v", lines)
	var frames, partial int
	if _, err := fmt.Sscanf(lines[0], "frames %d partial %d", &frames, &partial); err != nil || frames == 0 {
		t.Fatalf("the first line of the report is %q", lines[0])
	}
	for _, l := range lines[1:] {
		t.Errorf("a frame drawn by parts differs from the whole frame: %s", l)
	}
	if partial < frames/2 {
		t.Errorf("only %d of %d frames drew a part", partial, frames)
	}
}
