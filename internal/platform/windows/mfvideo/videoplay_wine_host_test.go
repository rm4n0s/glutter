//go:build linux && glutter_wine

package mfvideo_test

// The video of a Windows app under Wine (step 84.5): examples/dev/videoplay, built for Windows, plays each test video with the
// media engine as a texture layer, with Direct3D 12 (vkd3d on lavapipe) and with the software renderer, reads back every frame
// that the renderer drew and runs videotest.Script on them. Its sound goes to the private server of scripts/headless-audio.sh;
// without it the test skips, so that it never plays on the machine's. Run it with
//
//	scripts/headless-audio.sh -- go test -tags glutter_wine -p 1 -run PlaysAVideo -v ./internal/platform/windows/mfvideo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/internal/winetest"
	"github.com/rm4n0s/glutter/internal/wintool"
)

// wineVideoTolerance is the tolerance of Wine. The lag is that of Linux and two frames more: Wine's media engine gives the times
// of an MP4's frames without its edit list, two frames after the frame shown for the H.264 videos. The end may show the frame
// before the last: Wine's engine ends a video without showing its last frame (SPEC §34.5).
var wineVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 7, EarlyMs: 150, LateMs: 400, MinDistinct: 15, EndShort: 1}

// TestWinePlaysAVideoInAnApp runs the script of the display test on each test video, with d3d12 and soft (-run PlaysAVideo).
func TestWinePlaysAVideoInAnApp(t *testing.T) {
	if os.Getenv("GLUTTER_AUDIO_SERVER_RUNTIME") == "" {
		t.Skip("no private audio server: run this with scripts/headless-audio.sh, so that the sound never reaches the machine's")
	}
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
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	res, err := wintool.Build(ctx, wintool.ExecRunner{}, wintool.BuildOptions{
		Package: "./examples/dev/videoplay", Dir: h.Root, Out: filepath.Join(t.TempDir(), "videoplay.exe"),
	})
	if err != nil {
		t.Fatalf("glutter-windows build ./examples/dev/videoplay: %v", err)
	}
	for _, renderer := range []string{"d3d12", "soft"} {
		t.Run(renderer, func(t *testing.T) {
			for _, vid := range videotest.Videos {
				t.Run(vid.Name, func(t *testing.T) {
					run, err := h.Run(ctx, res.Exes[0].Path, winetest.RunOptions{
						Env:     []string{"GLUTTER_RENDERER=" + renderer, "GLUTTER_VIDEO=" + vid.Name},
						Timeout: 3 * time.Minute,
					})
					if err != nil || run.ExitCode != 0 || !strings.Contains(run.Output, "VIDEOPLAY DONE") {
						t.Fatalf("the app: %v, status %d\n%s", err, run.ExitCode, run.Output)
					}
					var lines []string
					for _, line := range strings.Split(run.Output, "\n") {
						line = strings.TrimSpace(line)
						if f := strings.Fields(line); len(f) > 0 && strings.Contains(" FRAME SEEK ENDED LOOPED FAILED NO-END NO-LOOP ENDED-IN-LOOP ", " "+f[0]+" ") {
							lines = append(lines, line)
						}
					}
					problems := videotest.Problems(lines, wineVideoTolerance)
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
