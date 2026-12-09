//go:build linux && glutter_wine && glutter_audio

package wasapi_test

// The playback of the decoders under Wine (step 78.4): examples/dev/codecplay, built for Windows, plays the MP3 and the Ogg file of
// internal/codecplay with Device.Play through WASAPI, which Wine's winepulse sends to the private server of
// scripts/headless-audio.sh, while the host records the monitor of the sink. Run it with
//
//	scripts/headless-audio.sh -- go test -tags 'glutter_wine glutter_audio' -p 1 -run PlaysAnMP3AndAnOgg -v ./internal/platform/windows/wasapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/codecplay"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/linux/pulse"
	"github.com/rm4n0s/glutter/internal/winetest"
	"github.com/rm4n0s/glutter/internal/wintool"
)

// keeper keeps the left channel of a stereo recording, with the number of frames so far.
type keeper struct {
	mu   sync.Mutex
	left []float32
}

func (k *keeper) Fill([]float32) {}
func (k *keeper) Capture(in []float32) {
	k.mu.Lock()
	for i := 0; i+2 <= len(in); i += 2 {
		k.left = append(k.left, in[i])
	}
	k.mu.Unlock()
}
func (k *keeper) StateChanged(platform.AudioState) {}

func (k *keeper) frames() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.left)
}

func (k *keeper) part(from, to int) []float32 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]float32(nil), k.left[from:min(to, len(k.left))]...)
}

func TestWinePlaysAnMP3AndAnOgg(t *testing.T) { winePlays(t, nil) }

// TestWinePlaysAnOpus plays the Ogg Opus file of internal/codecplay as TestWinePlaysAnMP3AndAnOgg plays the others (step 82.4).
func TestWinePlaysAnOpus(t *testing.T) { winePlays(t, []string{codecplay.NameOpus}) }

// winePlays runs examples/dev/codecplay under Wine with the files of names (none for codecplay.Files), and checks what the sink's
// monitor recorded of each and the app's report.
func winePlays(t *testing.T, names []string) {
	requireHostServer(t)
	files := codecplay.FilesNamed(names...)
	h, err := winetest.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if left := winetest.Leftovers(h.Root); len(left) > 0 {
			t.Errorf("processes left running:\n%s", strings.Join(left, "\n"))
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	dir := t.TempDir()
	res, err := wintool.Build(ctx, wintool.ExecRunner{}, wintool.BuildOptions{
		Package: "./examples/dev/codecplay", Dir: h.Root, Out: filepath.Join(dir, "codecplay.exe"),
	})
	if err != nil {
		t.Fatalf("glutter-windows build ./examples/dev/codecplay: %v", err)
	}
	svc := pulse.New(pulse.Options{AppName: "codecplay-wine-test"})
	rec := &keeper{}
	dev, err := svc.Open(context.Background(), platform.AudioCapture, platform.AudioOpenOptions{ID: "glutter_sink.monitor", Format: platform.AudioFormat{Rate: rate, Channels: 2}}, rec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dev.Close() }()
	sync := filepath.Join(dir, "sync")
	if err := os.Mkdir(sync, 0o700); err != nil {
		t.Fatal(err)
	}
	type result struct {
		run winetest.Result
		err error
	}
	ended := make(chan result, 1)
	work := func() {
		run, err := h.Run(ctx, res.Exes[0].Path, winetest.RunOptions{
			Env: []string{"GLUTTER_RENDERER=soft", "GLUTTER_CODECPLAY_SYNC=" + wintool.WineLauncher{}.ProgramPath(sync),
				codecplay.FilesEnv + "=" + strings.Join(names, ",")},
			Timeout: 4 * time.Minute,
		})
		ended <- result{run, err}
	}
	go work()
	var final *result
	wait := func(name string) bool {
		deadline := time.Now().Add(3 * time.Minute)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(filepath.Join(sync, name)); err == nil {
				return true
			}
			select {
			case r := <-ended:
				final = &r
				t.Errorf("the app ended before %s: %v, status %d\n%s", name, r.err, r.run.ExitCode, r.run.Output)
				return false
			default:
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Errorf("no %s in three minutes", name)
		return false
	}
	for _, f := range files {
		if !wait(f.Name) {
			break
		}
		start := rec.frames()
		deadline := time.Now().Add(10 * time.Second)
		for rec.frames() < start+rate*3/2 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		for _, p := range codecplay.Heard(f.Name, rec.part(start+rate/2, start+rate*3/2), rate) {
			t.Error(p)
		}
	}
	if final == nil && wait("done") {
		r := <-ended
		final = &r
	}
	if final == nil {
		r := <-ended
		final = &r
	}
	if final.err != nil || final.run.ExitCode != 0 {
		t.Fatalf("the app: %v, status %d\n%s", final.err, final.run.ExitCode, final.run.Output)
	}
	report, err := os.ReadFile(filepath.Join(sync, "done"))
	if err != nil {
		t.Fatal(err)
	}
	results, done, errTag := codecplay.Parse(string(report))
	if !done || errTag != "" || len(results) != len(files) {
		t.Fatalf("the report: done %v, error %q, %d results\n%s", done, errTag, len(results), report)
	}
	for _, r := range results {
		for _, p := range r.Problems() {
			t.Error(p)
		}
		t.Logf("%s: decoded at %.0f times real time, played in %v", r.Name, r.Realtime(), time.Duration(r.PlayNanos))
	}
}
