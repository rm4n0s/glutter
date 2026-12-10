//go:build linux && !android && glutter_display

package examples

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/procstat"
)

// TestVideoPerfOnLinux measures examples/video playing the 1080p H.264 video on Linux (step 84.6, docs/PERFORMANCE.md "Video on
// every platform"): the CPU and the memory of the app's process, whose GStreamer decodes in its own threads, with each renderer.
// It runs only with GLUTTER_VIDEO_PERF=1, under scripts/headless-audio.sh (so that the sound never reaches the machine's) and
// scripts/headless-x11.sh.
func TestVideoPerfOnLinux(t *testing.T) {
	skipUnlessVideoPerf(t)
	if os.Getenv("GLUTTER_AUDIO_SERVER_RUNTIME") == "" || os.Getenv("DISPLAY") == "" {
		t.Skip("run under scripts/headless-audio.sh and scripts/headless-x11.sh")
	}
	bin := filepath.Join(t.TempDir(), "video")
	build, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(build, "go", "build", "-o", bin, "./examples/video")
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./examples/video: %v\n%s", err, out)
	}
	chosen := regexp.MustCompile(`renderer chosen.*`)
	for _, renderer := range []string{"vulkan", "gles", "soft"} {
		t.Run(renderer, func(t *testing.T) {
			var out bytes.Buffer
			app := exec.Command(bin)
			app.Dir = ".."
			app.Env = append(os.Environ(), "GLUTTER_BACKEND=x11", "GLUTTER_RENDERER="+renderer, "GLUTTER_VIDEO="+perfVideo)
			app.Stdout, app.Stderr = &out, &out
			app.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := app.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() { _ = app.Wait(); close(done) }() // the group is killed below: its status says nothing
			defer func() {
				_ = syscall.Kill(-app.Process.Pid, syscall.SIGKILL) // it may have ended already
				<-done
			}()
			alive := func() bool {
				select {
				case <-done:
					return false
				default:
					return true
				}
			}
			u := measureVideo(t, func() (procstat.Usage, error) {
				return procstat.Of("/proc", procstat.InGroups(app.Process.Pid))
			}, alive)
			t.Logf("%s: %v; %s", renderer, u, chosen.Find(out.Bytes()))
			if u.CoreShare < 0.01 {
				t.Errorf("the app used %.1f%% of a core: it does not play the video\n%s", 100*u.CoreShare, out.Bytes())
			}
		})
	}
}
