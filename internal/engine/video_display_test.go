//go:build linux && !android && glutter_display

package engine_test

import (
	"context"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/ui"
)

// videoChildEnv holds "<backend>:<renderer>:<video>" for the app of TestDisplayPlaysAVideo; it is empty in a normal run.
const videoChildEnv = "GLUTTER_VIDEO_CHILD"

// videoChildSink hands the events of the player to the UI thread.
type videoChildSink struct {
	post func(func())
	on   func(kind string, img *ui.Image, at time.Duration, err error)
}

func (s *videoChildSink) Ready(platform.VideoInfo) { s.post(func() { s.on("ready", nil, 0, nil) }) }
func (s *videoChildSink) Frame(img *ui.Image, at time.Duration) {
	s.post(func() { s.on("frame", img, at, nil) })
}
func (s *videoChildSink) Playing(bool)                   {}
func (s *videoChildSink) Buffering(bool)                 {}
func (s *videoChildSink) Buffered([]platform.VideoRange) {}
func (s *videoChildSink) Ended()                         { s.post(func() { s.on("ended", nil, 0, nil) }) }
func (s *videoChildSink) Failed(err error)               { s.post(func() { s.on("failed", nil, 0, err) }) }

// TestDisplayVideoChild is the app of TestDisplayPlaysAVideo: it plays a test video with the platform's player (GStreamer) as a
// texture layer that fills its window, reads back every frame that the renderer drew, and prints what each showed while it
// plays, after a seek, at the end and in a loop. It does nothing in a normal run.
func TestDisplayVideoChild(t *testing.T) {
	spec := os.Getenv(videoChildEnv)
	if spec == "" {
		t.Skip("run by TestDisplayPlaysAVideo")
	}
	parts := strings.SplitN(spec, ":", 3)
	backend, rendererName, name := parts[0], parts[1], parts[2]
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var (
		d       *ui.PlatformDispatcher
		win     platform.Window
		stop    func()
		player  platform.VideoPlayer
		texID   int64
		frameMu sync.Mutex
		latest  *ui.Image
		out     []string
	)
	script := &videotest.Script{Say: func(line string) { out = append(out, line) }}
	script.Done = func() {
		if player != nil {
			player.Close()
		}
		d.Post(stop)
	}
	sink := &videoChildSink{}
	sink.on = func(kind string, img *ui.Image, _ time.Duration, err error) {
		switch kind {
		case "ready":
			script.Ready()
		case "frame":
			frameMu.Lock()
			latest = img
			frameMu.Unlock()
			script.Frame()
		case "ended":
			script.Ended()
		case "failed":
			script.Failed(err)
		}
	}
	captured := func(img *image.RGBA) {
		n, ok := fake.VideoFrameNumber(img.Pix, img.Stride, 0, 0, img.Rect.Dx(), img.Rect.Dy())
		if !ok {
			n = -1
		}
		script.Drawn(n)
	}
	cfg := engine.Config{
		Backend:    backend,
		Renderer:   rendererName,
		Window:     platform.WindowConfig{Title: "video", AppID: "dev.glutter.videotest", Size: ui.Size{Width: 320, Height: 240}},
		Hooks:      engine.Hooks{Window: func(w platform.Window, end func()) { win, stop = w, end }},
		EveryFrame: captured,
		Start: func(disp *ui.PlatformDispatcher) error {
			d = disp
			var host platform.VideoHost
			if !d.HostAs(&host) {
				return errors.New(tagVideoHostMissing, "the engine is no VideoHost")
			}
			textures := host.VideoTextures()
			texID = textures.RegisterFrames(func() *ui.Image {
				frameMu.Lock()
				defer frameMu.Unlock()
				return latest
			})
			sink.post = func(fn func()) {
				d.Post(func() {
					fn()
					textures.MarkFrameAvailable(texID)
				})
			}
			var err error
			player, err = host.Video().Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path(name)}, sink)
			if err != nil {
				return err
			}
			script.Player = player
			d.OnDrawFrame = func() {
				size := d.View(win.ID()).PhysicalSize()
				b := ui.NewSceneBuilder()
				b.AddTexture(texID, ui.AddTextureOpts{Width: size.Width, Height: size.Height})
				if err := d.View(win.ID()).Render(b.Build()); err != nil {
					t.Errorf("Render: %v", err)
				}
				if !script.Over() {
					d.ScheduleFrame()
				}
			}
			d.ScheduleFrame()
			return nil
		},
	}
	if err := engine.Run(ctx, cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, l := range out {
		fmt.Println(l)
	}
	fmt.Println("DONE")
}

// TestDisplayPlaysAVideo plays each test video with GStreamer in a window of its own, with Vulkan and with OpenGL ES, on a
// Wayland compositor (scripts/headless-wayland.sh) and an X server (scripts/headless-x11.sh), and with the sound on the private
// audio server of scripts/headless-audio.sh (-run PlaysAVideo; step 84.2). From the frames that the renderer drew: the numbers
// rise with the clock and none is far from its time, a seek lands on its frame, the end shows the last frame, and the loop
// starts again without an end.
func TestDisplayPlaysAVideo(t *testing.T) {
	if os.Getenv("GLUTTER_AUDIO_SERVER_RUNTIME") == "" {
		t.Skip("no private audio server (run under scripts/headless-audio.sh), and the test does not play on the machine's")
	}
	registry := filepath.Join(t.TempDir(), "registry.bin")
	for _, display := range []struct{ backend, env string }{{"wayland", "WAYLAND_DISPLAY"}, {"x11", "DISPLAY"}} {
		for _, rendererName := range []string{"vulkan", "gles"} {
			for _, vid := range videotest.Videos {
				t.Run(display.backend+"/"+rendererName+"/"+vid.Name, func(t *testing.T) {
					if os.Getenv(display.env) == "" {
						t.Skipf("%s is not set (run under scripts/headless-%s.sh)", display.env, display.backend)
					}
					runVideoChild(t, display.backend, rendererName, vid.Name, registry)
				})
			}
		}
	}
}

func runVideoChild(t *testing.T, backend, rendererName, name, registry string) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run", "^TestDisplayVideoChild$", "-test.count=1", "-test.v")
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(os.Environ(), videoChildEnv+"="+backend+":"+rendererName+":"+name, "GLUTTER_BACKEND="+backend,
		"GST_REGISTRY="+registry)
	if icd := videoLavapipeICD(); icd != "" && rendererName == "vulkan" {
		cmd.Env = append(cmd.Env, "VK_DRIVER_FILES="+icd) // as the other display tests (SPEC §17)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the app failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "\nDONE") {
		t.Fatalf("the app did not finish:\n%s", out)
	}
	// The window shows the frame of the player's position, or one up to 5 frames (about 150 ms) behind it: the frame is drawn
	// at the next frame of the window, and GStreamer's position runs a little ahead when the playback starts.
	for _, p := range videotest.Problems(strings.Split(string(out), "\n"), linuxVideoTolerance) {
		t.Error(p)
	}
	if t.Failed() {
		t.Logf("the app's output:\n%s", out)
	}
}

// linuxVideoTolerance is how far the drawn frames may be from GStreamer's position and from the clock.
var linuxVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 5, EarlyMs: 150, LateMs: 400, MinDistinct: 15}

// videoLavapipeICD is lavapipe's driver file for the architecture of this test, or "" when it is not installed (as lavapipeICD
// of package engine's display tests).
func videoLavapipeICD() string {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686"}[runtime.GOARCH]
	file := "/usr/share/vulkan/icd.d/lvp_icd." + arch + ".json"
	if _, err := os.Stat(file); err != nil {
		return ""
	}
	return file
}

// tagVideoHostMissing is the tag of the error of a child app whose engine gives no video player.
const tagVideoHostMissing = "VideoHostMissing"
