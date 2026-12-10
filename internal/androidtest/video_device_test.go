//go:build glutter_android

package androidtest

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/androidtool"
	"github.com/rm4n0s/glutter/internal/videotest"
)

// Video on Android (step 84.4): examples/dev/videoplay plays each test video with the platform's player (MediaPlayer into an
// ImageReader, VideoPlayers.java) as a texture layer that fills its window, reads back every frame that the renderer drew, and
// logs the lines of videotest.Script.

// androidVideoTolerance is how far the drawn frames may be from MediaPlayer's position and from the clock on the emulator: those
// of Linux, except that LagMax is 8, because MediaPlayer's position runs from start() while its first new frame comes about 200 ms
// later (step 84.4 saw frame 0 at the position 190 to 268 ms), and MinDistinct is 12, because the emulator's CPU decodes, converts
// and uploads a 1080p frame (step 84.4 drew 13 of a second's 30 of the AV1 video with OpenGL ES, and 15 or more of the others).
var androidVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 8, EarlyMs: 150, LateMs: 400, MinDistinct: 12}

// androidSlowDecodeTolerance is the 1080p AV1 video's: the emulator's software AV1 decoder, on its 4 cores, gives its frames with
// gaps of up to 1.4 s (step 84.4 counted 32 frames in 10 s of playback), so only the numbers, the seek, the end and the loop are
// checked, not the timing. A real phone's is a manual check (docs/MANUAL-CHECKS.md § 84.4).
var androidSlowDecodeTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 60, EarlyMs: 150, LateMs: 3000, MinDistinct: 1}

// videoplayDone is the last line of the app's run.
const videoplayDone = "VIDEOPLAY DONE"

// videoplayLines is the app's log as the lines it printed, without logcat's prefix.
func videoplayLines(log string) []string {
	var out []string
	for _, line := range strings.Split(log, "\n") {
		if i := strings.Index(line, "): "); i >= 0 {
			line = line[i+3:]
		}
		out = append(out, strings.TrimSpace(line))
	}
	return out
}

// runVideoplay runs the app with the video and the renderer, and returns its lines once it is done.
func runVideoplay(ctx context.Context, t *testing.T, e *Emulator, appID, renderer, name string) []string {
	t.Helper()
	if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": renderer, "GLUTTER_VIDEO": name,
		"GLUTTER_VIDEOPLAY_TRACE": os.Getenv("GLUTTER_VIDEOPLAY_TRACE"),
		// A surface of the size of the Linux test's window: the app reads back every frame, and the whole screen takes the
		// emulator's software GPU 100 to 180 ms a frame.
		"GLUTTER_DEV_SURFACE_SIZE": "320x240"}); err != nil {
		t.Fatal(Describe(err))
	}
	log, err := e.WaitLog(ctx, appID, videoplayDone, 2*time.Minute)
	if err != nil {
		t.Fatalf("%v\n%s", Describe(err), log)
	}
	_, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID)
	return videoplayLines(log)
}

// TestEmulatorPlaysAVideo plays each test video with Vulkan and with OpenGL ES (-run PlaysAVideo): as on Linux, the numbers rise
// with the clock and none is far from its time, a seek lands on its frame, the end shows the last frame, and the loop starts again.
func TestEmulatorPlaysAVideo(t *testing.T) {
	e := Shared(t, "glutter-37-audio")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	appID := installAppWith(ctx, t, e, "./examples/dev/videoplay", androidtool.BuildOptions{})
	t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
	for _, renderer := range []string{"vulkan", "gles"} {
		for _, vid := range videotest.Videos {
			t.Run(renderer+"/"+vid.Name, func(t *testing.T) {
				lines := runVideoplay(ctx, t, e, appID, renderer, vid.Name)
				tol := androidVideoTolerance
				if vid.Codec == "av1" && vid.Width > 640 {
					tol = androidSlowDecodeTolerance
				}
				for _, p := range videotest.Problems(lines, tol) {
					t.Error(p)
				}
				if t.Failed() {
					t.Logf("the app's lines:\n%s", strings.Join(lines, "\n"))
				}
			})
		}
	}
}

// TestEmulatorPlaysAVideoOfACodecItHasNot opens the MPEG-2 video, whose codec the emulator has no decoder for (-run PlaysAVideo):
// the player says VideoUnsupported with the codec, before MediaPlayer starts.
func TestEmulatorPlaysAVideoOfACodecItHasNot(t *testing.T) {
	e := Shared(t, "glutter-37-audio")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	appID := installAppWith(ctx, t, e, "./examples/dev/videoplay", androidtool.BuildOptions{})
	t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
	lines := runVideoplay(ctx, t, e, appID, "vulkan", videotest.MPEG2.Name)
	log := strings.Join(lines, "\n")
	for _, want := range []string{"err.Tag=VideoUnsupported", "codec:video/mpeg2", "platform:android",
		"goVideoEvent->bridge.videoEvent->videoPlayer.onEvent.VideoUnsupported", "FAILED"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log has no %q", want)
		}
	}
	if t.Failed() {
		t.Logf("the app's lines:\n%s", log)
	}
}
