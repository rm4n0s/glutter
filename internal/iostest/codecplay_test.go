//go:build glutter_ios

package iostest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/codecplay"
	"github.com/rm4n0s/glutter/internal/iostest"
)

// TestIOSPlaysAnMP3AndAnOgg: examples/dev/codecplay, built for the Simulator, plays the MP3 and the Ogg file of internal/codecplay
// through the public package (Device.Play, step 78.4) on iOS's audio (step 79.1): each decodes to its frames and its tone, and
// plays for its three seconds without the stream running dry. The Simulator sends its sound to the Mac's output, which has no
// loopback device, so what is checked is the report that the app prints into its console, as on the Android emulator; the app
// plays at a gain of 1e-4 (GLUTTER_CODECPLAY_GAIN), which nobody near the speakers hears, and the report is made before the gain.
// In about one run in seven the stream of one file runs dry once or twice in the Simulator, which it never did on macOS through
// the same backend: the goroutine that feeds it is not woken for more than 125 ms (step 79.1; docs/MANUAL-CHECKS.md § 78.4).
func TestIOSPlaysAnMP3AndAnOgg(t *testing.T) { iosCodecPlays(t, nil) }

// TestIOSPlaysAnOpus plays the Ogg Opus file of internal/codecplay as TestIOSPlaysAnMP3AndAnOgg plays the others: the Opus
// decoder on the Mac's arm64 CPU, in the Simulator (step 87.1).
func TestIOSPlaysAnOpus(t *testing.T) { iosCodecPlays(t, []string{codecplay.NameOpus}) }

// iosCodecPlays runs examples/dev/codecplay in the Simulator with the files of names (none for codecplay.Files), and checks its
// report.
func iosCodecPlays(t *testing.T, names []string) {
	files := codecplay.FilesNamed(names...)
	h := iostest.New(t)
	dev, res := installed(t, h, "./examples/dev/codecplay")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	app, err := h.Launch(ctx, dev.UDID, res.Info.ID, "GLUTTER_CODECPLAY_GAIN=1e-4", codecplay.FilesEnv+"="+strings.Join(names, ","))
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if _, err := app.WaitFor(codecplay.DoneLine, 3*time.Minute); err != nil {
		t.Fatalf("the app did not finish the run: %v\noutput:\n%s", err, strings.Join(app.Output(), "\n"))
	}
	out := strings.Join(app.Output(), "\n")
	results, done, errTag := codecplay.Parse(out)
	if !done || errTag != "" || len(results) != len(files) {
		t.Fatalf("the run: done %v, error %q, %d results\n%s", done, errTag, len(results), out)
	}
	for _, r := range results {
		for _, p := range r.Problems() {
			t.Error(p)
		}
		t.Logf("%s: decoded at %.0f times real time, played in %v", r.Name, r.Realtime(), time.Duration(r.PlayNanos))
	}
	if t.Failed() {
		t.Logf("the output:\n%s", out)
	}
}
