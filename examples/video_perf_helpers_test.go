//go:build linux && (glutter_display || glutter_wine || glutter_browser)

package examples

import (
	"os"
	"testing"
	"time"
)

// The measurements of a video's playback of docs/PERFORMANCE.md, "Video on every platform" (step 84.6): examples/video, a
// release build, plays the 1080p H.264 test video in a loop; after perfVideoSettle the CPU time and the memory of its processes
// are read over perfVideoWindow. The tests run only with GLUTTER_VIDEO_PERF=1 (-run VideoPerf), one at a time.
const (
	perfVideo       = "count-1920x1080-h264.mp4"
	perfVideoSettle = 5 * time.Second
	perfVideoWindow = 10 * time.Second
)

// skipUnlessVideoPerf skips a measurement that was not asked for.
func skipUnlessVideoPerf(t *testing.T) {
	t.Helper()
	if os.Getenv("GLUTTER_VIDEO_PERF") == "" {
		t.Skip("GLUTTER_VIDEO_PERF is not set: the measurements of a video's playback run only when asked for")
	}
}
