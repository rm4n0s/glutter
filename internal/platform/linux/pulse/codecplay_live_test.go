//go:build linux && !android && glutter_audio

package pulse_test

// The playback of the decoders on Linux (step 78.4): examples/dev/codecplay plays the MP3 and the Ogg file of internal/codecplay
// (and, for -run PlaysAnOpus, its Ogg Opus file; step 82.4) with Device.Play, through PulseAudio or through ALSA (which reaches the same private server through PipeWire's ALSA plug-in),
// while the test records the monitor of the sink. It needs a display for the app, so it is run with
//
//	scripts/headless-audio.sh -- scripts/headless-x11.sh -- go test -tags glutter_audio -run PlaysAnMP3AndAnOgg -v ./internal/platform/linux/pulse

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/codecplay"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/linux/pulse"
)

// keeper keeps the left channel of a stereo recording.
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

// buildCodecPlay builds examples/dev/codecplay into a directory of the test.
func buildCodecPlay(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "codecplay")
	build := exec.Command("go", "build", "-o", exe, "./examples/dev/codecplay")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return exe
}

func TestLivePlaysAnMP3AndAnOgg(t *testing.T) { livePlays(t, nil) }

// TestLivePlaysAnOpus plays the Ogg Opus file of internal/codecplay as TestLivePlaysAnMP3AndAnOgg plays the others (step 82.4).
func TestLivePlaysAnOpus(t *testing.T) { livePlays(t, []string{codecplay.NameOpus}) }

// livePlays runs examples/dev/codecplay with the files of names (none for codecplay.Files) through each backend, and checks what
// the sink's monitor recorded of each and the app's report.
func livePlays(t *testing.T, names []string) {
	requireServer(t)
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no display for the app: run this under scripts/headless-x11.sh too")
	}
	exe := buildCodecPlay(t)
	files := codecplay.FilesNamed(names...)
	// What the server shows of the stream of each backend: the client API of a PulseAudio client, the node of the ALSA plug-in.
	for _, backend := range []struct{ name, api string }{{"pulse", `client.api = "pipewire-pulse"`}, {"alsa", `node.name = "alsa_playback.`}} {
		t.Run(backend.name, func(t *testing.T) {
			svc := pulse.New(pulse.Options{AppName: "codecplay-test"})
			rec := &keeper{}
			dev, err := svc.Open(context.Background(), platform.AudioCapture, platform.AudioOpenOptions{ID: "glutter_sink.monitor", Format: stereo}, rec)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = dev.Close() }()
			sync := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe)
			cmd.Env = append(os.Environ(), "GLUTTER_CODECPLAY_SYNC="+sync, "GLUTTER_AUDIO_BACKEND="+backend.name, "GLUTTER_RENDERER=soft",
				codecplay.FilesEnv+"="+strings.Join(names, ","))
			var out strings.Builder
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() { ended <- cmd.Wait() }()
			var cpuAt []time.Duration // the CPU time of the app when each file starts and at the end
			for i, f := range files {
				waitFile(t, filepath.Join(sync, f.Name), ended, &out)
				cpuAt = append(cpuAt, cpuOf(t, cmd.Process.Pid))
				start := rec.frames()
				if i == 0 {
					if inputs := pactl(t, "list", "sink-inputs"); !strings.Contains(inputs, backend.api) {
						t.Errorf("the stream is not the %s backend's (%s):\n%s", backend.name, backend.api, inputs)
					}
				}
				// One second from half a second after the start: the sound of the middle of the file.
				eventually(t, "the recording of "+f.Name, 5*time.Second, func() bool { return rec.frames() >= start+rate*3/2 })
				for _, p := range codecplay.Heard(f.Name, rec.part(start+rate/2, start+rate*3/2), rate) {
					t.Error(p)
				}
			}
			waitFile(t, filepath.Join(sync, "done"), ended, &out)
			cpuAt = append(cpuAt, cpuOf(t, cmd.Process.Pid))
			for i, f := range files {
				// The app draws nothing while it plays, so its CPU time is the playback: the decoder's goroutine, the stream and the
				// backend's thread.
				t.Logf("%s: the app took %v of CPU in the %d s of its playback (%.1f%% of a core)", f.Name, cpuAt[i+1]-cpuAt[i], codecplay.Seconds,
					100*(cpuAt[i+1]-cpuAt[i]).Seconds()/codecplay.Seconds)
			}
			select {
			case err := <-ended:
				if err != nil {
					t.Errorf("the app: %v\n%s", err, out.String())
				}
			case <-time.After(30 * time.Second):
				t.Fatalf("the app did not end after its report\n%s", out.String())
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
		})
	}
}

// cpuOf is the CPU time that a process has taken, from the user and system ticks of /proc/<pid>/stat (100 a second).
func cpuOf(t *testing.T, pid int) time.Duration {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		t.Fatal(err)
	}
	// The fields after the name, which is in parentheses and may hold spaces: utime and stime are the 12th and 13th of them.
	fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+1:]))
	user, err1 := strconv.Atoi(fields[11])
	system, err2 := strconv.Atoi(fields[12])
	if err1 != nil || err2 != nil {
		t.Fatalf("/proc/%d/stat: %s", pid, data)
	}
	return time.Duration(user+system) * 10 * time.Millisecond
}

// waitFile waits until the app makes a file, and fails when it ends first.
func waitFile(t *testing.T, path string, ended chan error, out *strings.Builder) {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		select {
		case err := <-ended:
			ended <- err
			t.Fatalf("the app ended before %s: %v\n%s", filepath.Base(path), err, out.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %s in a minute\n%s", filepath.Base(path), out.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}
