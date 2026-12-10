//go:build glutter_ios

package iostest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/iostest"
	"github.com/rm4n0s/glutter/internal/videotest"
)

// iosVideoTolerance is the tolerance of the Simulator: the Mac's.
var iosVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 5, EarlyMs: 150, LateMs: 400, MinDistinct: 15}

// TestIOSPlaysAVideo: examples/dev/videoplay, built for the Simulator, plays each test video with AVFoundation (step
// 88.1) as a texture layer, with Metal (a texture of each CVPixelBuffer, without a copy) and with the software renderer, reads
// back every frame that the renderer drew and runs videotest.Script on them, which it prints into its console: it plays,
// seeks, plays to the end and loops. AVFoundation reads no WebM: the VP9 and AV1 videos fail with VideoUnsupported and their
// codec, and so does the MPEG-2 video, whose track the Simulator has no decoder of (it readies the item and never gives a
// frame; the track's isDecodable says so). The Simulator plays the sound on the Mac's output, at a volume of 1e-4 (GLUTTER_VIDEOPLAY_VOLUME). Run it with
// `go test -p 1 -tags 'glutter_ios debug_mode' -run PlaysAVideo -v ./internal/iostest`.
func TestIOSPlaysAVideo(t *testing.T) {
	h := iostest.New(t)
	dev, res := installed(t, h, "./examples/dev/videoplay")
	videos := append(append([]videotest.Video(nil), videotest.Videos...), videotest.MPEG2)
	for _, renderer := range []string{"metal", "soft"} {
		t.Run(renderer, func(t *testing.T) {
			for _, vid := range videos {
				t.Run(vid.Name, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
					defer cancel()
					app, err := h.Launch(ctx, dev.UDID, res.Info.ID, "GLUTTER_RENDERER="+renderer, "GLUTTER_VIDEO="+vid.Name,
						"GLUTTER_VIDEOPLAY_VOLUME=1e-4")
					if err != nil {
						t.Fatalf("launch: %v", err)
					}
					defer app.Stop()
					if _, err := app.WaitFor("VIDEOPLAY DONE", 3*time.Minute); err != nil {
						t.Fatalf("the app did not finish its script: %v\noutput:\n%s", err, strings.Join(app.Output(), "\n"))
					}
					out := strings.Join(app.Output(), "\n")
					var lines []string
					for _, line := range app.Output() {
						line = strings.TrimSpace(line)
						if f := strings.Fields(line); len(f) > 0 && strings.Contains(" FRAME SEEK ENDED LOOPED FAILED NO-END NO-LOOP ENDED-IN-LOOP ", " "+f[0]+" ") {
							lines = append(lines, line)
						}
					}
					if vid.Container == "webm" || vid.Codec == "mpeg2" {
						// AVFoundation opens no WebM, and iOS decodes no MPEG-2: the player says so, with the codec.
						if len(lines) != 1 || !strings.HasPrefix(lines[0], "FAILED") || !strings.Contains(out, "err.Tag=VideoUnsupported") ||
							!strings.Contains(out, "codec:"+vid.Codec) {
							t.Errorf("want one FAILED line with VideoUnsupported and codec:%s; the output:\n%s", vid.Codec, out)
						}
						return
					}
					problems := videotest.Problems(lines, iosVideoTolerance)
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
