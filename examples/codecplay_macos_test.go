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

	"github.com/rm4n0s/glutter/internal/codecplay"
	"github.com/rm4n0s/glutter/internal/mactool"
)

// TestMacOSPlaysAnMP3AndAnOgg: examples/dev/codecplay, built as a signed bundle with glutter-macos's library, plays the MP3 and
// the Ogg file of internal/codecplay through the public package (Device.Play, step 78.4) on Core Audio's default output (step
// 79.1): each decodes to its frames and its tone on the Mac's arm64 CPU, and plays for its three seconds without the stream
// running dry. The Mac has no loopback device, so what is checked is the app's report, as on the Android emulator; the app plays
// at a gain of 1e-4 (GLUTTER_CODECPLAY_GAIN), which nobody near the speakers hears, and the report is made before the gain. Run
// it with `go test -tags glutter_display -run PlaysAnMP3AndAnOgg -v ./examples`.
func TestMacOSPlaysAnMP3AndAnOgg(t *testing.T) { macOSCodecPlays(t, nil) }

// TestMacOSPlaysAnOpus plays the Ogg Opus file of internal/codecplay as TestMacOSPlaysAnMP3AndAnOgg plays the others: the Opus
// decoder on the Mac's arm64 CPU, whose fused multiply-add moves its floats within opus_compare's threshold (step 87.1).
func TestMacOSPlaysAnOpus(t *testing.T) { macOSCodecPlays(t, []string{codecplay.NameOpus}) }

// macOSCodecPlays runs examples/dev/codecplay as a bundle with the files of names (none for codecplay.Files), and checks its
// report.
func macOSCodecPlays(t *testing.T, names []string) {
	files := codecplay.FilesNamed(names...)
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	res, err := mactool.Build(ctx, mactool.BuildOptions{Debug: true, Package: "./examples/dev/codecplay", Dir: "..",
		Out: filepath.Join(dir, "codecplay.app"), Name: "codecplay"})
	if err != nil {
		t.Fatalf("glutter-macos build ./examples/dev/codecplay: %v", err)
	}
	sync := filepath.Join(dir, "sync")
	if err := os.Mkdir(sync, 0o700); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	run, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	cmd := exec.CommandContext(run, res.Layout.Executable)
	cmd.Env = append(os.Environ(), "GLUTTER_MACOS_ACCESSORY=1", "GLUTTER_RENDERER=metal", "GLUTTER_CODECPLAY_GAIN=1e-4",
		"GLUTTER_CODECPLAY_SYNC="+sync, codecplay.FilesEnv+"="+strings.Join(names, ","))
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		t.Fatalf("the app: %v\n%s", err, out.String())
	}
	report, err := os.ReadFile(filepath.Join(sync, "done"))
	if err != nil {
		t.Fatalf("the app wrote no report: %v\n%s", err, out.String())
	}
	results, done, errTag := codecplay.Parse(string(report))
	if !done || errTag != "" || len(results) != len(files) {
		t.Fatalf("the run: done %v, error %q, %d results\n%s", done, errTag, len(results), report)
	}
	for _, r := range results {
		for _, p := range r.Problems() {
			t.Error(p)
		}
		t.Logf("%s: decoded at %.0f times real time, played in %v", r.Name, r.Realtime(), time.Duration(r.PlayNanos))
	}
	if t.Failed() {
		t.Logf("the output:\n%s", out.String())
	}
}
