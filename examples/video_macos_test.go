//go:build darwin && !ios && glutter_display

package examples

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/mactool"
	"github.com/rm4n0s/glutter/internal/videotest"
)

// The video of a Mac app (step 88.1): examples/dev/videoplay, built as a signed bundle, plays each test video with AVFoundation
// as a texture layer, with Metal (a texture of each CVPixelBuffer, made by CVMetalTextureCache without a copy) and with the
// software renderer (the frame's pixels), reads back every frame that the renderer drew and runs videotest.Script on them: it
// plays, seeks, plays to the end and loops. AVFoundation reads no WebM: the VP9 and AV1 videos fail with VideoUnsupported and
// their codec. The sound plays on the Mac's output at a volume of 1e-4 (GLUTTER_VIDEOPLAY_VOLUME), which nobody near the
// speakers hears. Run it with `go test -tags glutter_display -run PlaysAVideo -v ./examples`.

// macVideoTolerance is the tolerance of the Mac: Linux's.
var macVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 5, EarlyMs: 150, LateMs: 400, MinDistinct: 15}

// TestMacOSPlaysAVideo runs the script of the display tests on each test video, with metal and soft.
func TestMacOSPlaysAVideo(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	res, err := mactool.Build(ctx, mactool.BuildOptions{Debug: true, Package: "./examples/dev/videoplay", Dir: "..",
		Out: filepath.Join(dir, "videoplay.app"), Name: "videoplay"})
	if err != nil {
		t.Fatalf("glutter-macos build ./examples/dev/videoplay: %v", err)
	}
	videos := append(append([]videotest.Video(nil), videotest.Videos...), videotest.MPEG2)
	for _, renderer := range []string{"metal", "soft"} {
		t.Run(renderer, func(t *testing.T) {
			for _, vid := range videos {
				t.Run(vid.Name, func(t *testing.T) {
					out := runVideoplay(ctx, t, res.Layout.Executable, renderer, vid.Name)
					var lines []string
					for _, line := range strings.Split(out, "\n") {
						line = strings.TrimSpace(line)
						if f := strings.Fields(line); len(f) > 0 && strings.Contains(" FRAME SEEK ENDED LOOPED FAILED NO-END NO-LOOP ENDED-IN-LOOP ", " "+f[0]+" ") {
							lines = append(lines, line)
						}
					}
					if vid.Container == "webm" {
						// AVFoundation opens no WebM: the player says so, with the codec that it read from the file.
						if len(lines) != 1 || !strings.HasPrefix(lines[0], "FAILED") || !strings.Contains(out, "err.Tag=VideoUnsupported") ||
							!strings.Contains(out, "codec:"+vid.Codec) {
							t.Errorf("want one FAILED line with VideoUnsupported and codec:%s; the output:\n%s", vid.Codec, out)
						}
						return
					}
					problems := videotest.Problems(lines, macVideoTolerance)
					for _, p := range problems {
						t.Error(p)
					}
					if len(problems) > 0 || testing.Verbose() {
						t.Logf("the app's lines:\n%s", strings.Join(lines, "\n"))
					}
				})
			}
		})
	}
}

// runVideoplay runs the bundle's executable with a renderer and a video, and returns its output; it fails the test when the
// app fails or does not finish its script.
func runVideoplay(ctx context.Context, t *testing.T, exe, renderer, video string) string {
	t.Helper()
	run, stop := context.WithTimeout(ctx, 3*time.Minute)
	defer stop()
	var out strings.Builder
	cmd := exec.CommandContext(run, exe)
	cmd.Env = append(os.Environ(), "GLUTTER_MACOS_ACCESSORY=1", "GLUTTER_RENDERER="+renderer, "GLUTTER_VIDEO="+video,
		"GLUTTER_VIDEOPLAY_VOLUME=1e-4")
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil || !strings.Contains(out.String(), "VIDEOPLAY DONE") {
		t.Fatalf("the app: %v\n%s", err, out.String())
	}
	return out.String()
}
