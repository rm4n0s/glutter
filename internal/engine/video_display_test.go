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
	"strconv"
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
		start   time.Time
		phase   = "open"
		until   time.Time
		frames  int // the frames that the player gave
		mark    int
		lastN   = -1
		ended   bool
		sawHigh bool
		out     []string
	)
	say := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	finish := func() {
		phase = "done"
		if player != nil {
			player.Close()
		}
		d.Post(stop)
	}
	sink := &videoChildSink{}
	sink.on = func(kind string, img *ui.Image, at time.Duration, err error) {
		switch kind {
		case "ready":
			// The renderer first draws what the measured part draws: frames that change, frames that do not, a seek. Its
			// first draw of each makes a pipeline, which takes up to two seconds on a CPU renderer (llvmpipe).
			phase = "warm"
		case "frame":
			frameMu.Lock()
			latest = img
			frameMu.Unlock()
			frames++
		case "ended":
			if phase == "loop" {
				say("ENDED-IN-LOOP")
			}
			ended = true
		case "failed":
			say("FAILED %v", err)
			finish()
		}
	}
	captured := func(img *image.RGBA) {
		if phase == "done" || phase == "open" {
			return
		}
		n, ok := fake.VideoFrameNumber(img.Pix, img.Stride, 0, 0, img.Rect.Dx(), img.Rect.Dy())
		if !ok {
			n = -1
		}
		if frames == 0 {
			return // nothing from the player was drawn yet
		}
		now := time.Now()
		switch phase {
		case "warm":
			if n == 0 {
				player.Play()
				phase = "warm-play"
			}
		case "warm-play":
			if player.Position() >= 600*time.Millisecond {
				player.Pause()
				phase, until = "warm-pause", now.Add(500*time.Millisecond)
			}
		case "warm-pause":
			if now.After(until) {
				player.SeekTo(0)
				phase, mark = "warm-seek", frames
			}
		case "warm-seek":
			if frames > mark && n == 0 {
				phase, until = "warm-rest", now.Add(300*time.Millisecond)
			}
		case "warm-rest":
			if now.After(until) {
				start = now
				player.Play()
				phase = "play"
			}
		case "play":
			say("FRAME %d %d %d", now.Sub(start).Milliseconds(), player.Position().Milliseconds(), n)
			if player.Position() >= time.Second {
				player.Pause()
				phase, until = "settle", now.Add(400*time.Millisecond)
			}
		case "settle":
			if now.After(until) {
				player.SeekTo((45*time.Second + time.Second/2) / videotest.FPS)
				phase, mark = "seek", frames
			}
		case "seek":
			if frames > mark {
				say("SEEK 45 %d", n)
				ended = false
				player.SetLooping(false)
				player.SeekTo(1800 * time.Millisecond)
				player.Play()
				phase, until = "end", now.Add(10*time.Second)
			}
		case "end":
			lastN = n
			switch {
			case ended:
				phase, mark = "ended", frames
			case now.After(until):
				say("NO-END")
				finish()
			}
		case "ended":
			say("ENDED %d", lastN)
			player.SetLooping(true)
			player.SeekTo(1700 * time.Millisecond)
			player.Play()
			phase, until = "loop", now.Add(10*time.Second)
		case "loop":
			if n >= 50 {
				sawHigh = true
			}
			switch {
			case sawHigh && n >= 0 && n < 10:
				say("LOOPED %d", n)
				finish()
			case now.After(until):
				say("NO-LOOP")
				finish()
			}
		}
	}
	cfg := engine.Config{
		Backend:  backend,
		Renderer: rendererName,
		Window:   platform.WindowConfig{Title: "video", AppID: "dev.glutter.videotest", Size: ui.Size{Width: 320, Height: 240}},
		Hooks:    engine.Hooks{Window: func(w platform.Window, end func()) { win, stop = w, end }},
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
			d.OnDrawFrame = func() {
				size := d.View(win.ID()).PhysicalSize()
				b := ui.NewSceneBuilder()
				b.AddTexture(texID, ui.AddTextureOpts{Width: size.Width, Height: size.Height})
				if err := d.View(win.ID()).Render(b.Build()); err != nil {
					t.Errorf("Render: %v", err)
				}
				if phase != "done" {
					d.ScheduleFrame()
				}
			}
			d.ScheduleFrame()
			return nil
		},
	}
	engine.CaptureEveryFrame(&cfg, captured)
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
	var frames [][3]int
	seek, end, looped := -2, -2, false
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 4 && f[0] == "FRAME":
			var v [3]int
			for i := range 3 {
				v[i], _ = strconv.Atoi(f[i+1])
			}
			frames = append(frames, v)
		case len(f) == 3 && f[0] == "SEEK":
			seek, _ = strconv.Atoi(f[2])
		case len(f) == 2 && f[0] == "ENDED":
			end, _ = strconv.Atoi(f[1])
		case len(f) == 2 && f[0] == "LOOPED":
			looped = true
		case len(f) > 0 && (f[0] == "FAILED" || f[0] == "NO-END" || f[0] == "NO-LOOP" || f[0] == "ENDED-IN-LOOP"):
			t.Errorf("the app says: %s", line)
		}
	}
	if !strings.Contains(string(out), "\nDONE") {
		t.Fatalf("the app did not finish:\n%s", out)
	}
	// While playing: every frame shows a number, the numbers never go back, they are the numbers of the player's position, and
	// they follow the clock.
	distinct := map[int]bool{}
	var wallZero float64
	for i, f := range frames {
		wall, pos, n := float64(f[0]), float64(f[1]), f[2]
		if n < 0 {
			t.Errorf("a drawn frame shows no number (%v)", f)
			continue
		}
		distinct[n] = true
		if i > 0 && n < frames[i-1][2] {
			t.Errorf("a drawn frame shows %d after %d", n, frames[i-1][2])
		}
		// The window shows the frame of the player's position, or one up to 5 frames (about 150 ms) behind it: the frame is
		// drawn at the next frame of the window, and GStreamer's position runs a little ahead when the playback starts.
		if lag := pos*videotest.FPS/1000 - float64(n); lag < -1.5 || lag > 5 {
			t.Errorf("at the position %.0f ms the window shows %d, want about %.0f", pos, n, pos*videotest.FPS/1000)
		}
		at := float64(n) * 1000 / videotest.FPS
		if i == 0 {
			wallZero = wall - at
			continue
		}
		if late := wall - wallZero - at; late < -150 || late > 400 {
			t.Errorf("frame %d was drawn %.0f ms from its time", n, late)
		}
	}
	if len(distinct) < 15 {
		t.Errorf("only %d frames of the video were drawn in a second of playback", len(distinct))
	}
	if seek != 45 {
		t.Errorf("after the seek to frame 45 the window shows %d", seek)
	}
	if end != videotest.Frames-1 {
		t.Errorf("at the end the window shows %d, want %d", end, videotest.Frames-1)
	}
	if !looped {
		t.Error("the looping video did not start again")
	}
	if t.Failed() {
		t.Logf("the app's output:\n%s", out)
	}
}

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
