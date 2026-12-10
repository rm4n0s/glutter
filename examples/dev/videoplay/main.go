// Command videoplay is a development example (step 84.4): the app of the video tests of the devices. It plays a test video of
// internal/videotest (GLUTTER_VIDEO names it; count-320x240-h264.mp4 by default) as an asset, with the platform's player, as a
// texture layer that fills its window, reads back every frame that the renderer drew, and runs videotest.Script on them: it plays,
// seeks, plays to the end and loops. It prints the script's lines and then "VIDEOPLAY DONE" (on Android they are in the app's
// log), before its engine stops, and ends; an error of the player is logged too, with its tag and metadata. GLUTTER_RENDERER
// chooses the renderer, as in every app; GLUTTER_VIDEOPLAY_TRACE=1 prints the time of each frame that the player gives and that
// the renderer draws, and GLUTTER_VIDEOPLAY_VOLUME sets the volume of the sound (the Mac's test plays at 1e-4, which nobody near
// the speakers hears).
// A player whose frames stay in the platform (VideoHostFrames: AVFoundation's, step 88.1) is registered with its frames'
// handles, as package video does. It may use internal packages.
//
// Run it on the emulator with:
//
//	go run ./cmd/glutter-android run -env GLUTTER_RENDERER=vulkan -env GLUTTER_VIDEO=count-320x240-vp9.webm ./examples/dev/videoplay
package main

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/ui"
)

// doneLine is the last line of a run.
const doneLine = "VIDEOPLAY DONE"

// videoW and videoH are the most that the video fills, in pixels.
const videoW, videoH = 320, 240

func main() {
	if err := run(); err != nil {
		slog.Error("videoplay failed", "err", err)
		fmt.Println("VIDEOPLAY ERROR", err)
		os.Exit(1)
	}
}

// sink hands the events of the player to the UI thread.
type sink struct {
	trace bool
	start time.Time
	post  func(func())
	on    func(kind string, img *ui.Image, err error)
}

func (s *sink) Ready(platform.VideoInfo) { s.post(func() { s.on("ready", nil, nil) }) }
func (s *sink) Frame(img *ui.Image, at time.Duration) {
	if s.trace {
		fmt.Println("TRACE frame", time.Since(s.start).Milliseconds(), at.Milliseconds())
	}
	s.post(func() { s.on("frame", img, nil) })
}
func (s *sink) Playing(bool)                   {}
func (s *sink) Buffering(bool)                 {}
func (s *sink) Buffered([]platform.VideoRange) {}
func (s *sink) Ended()                         { s.post(func() { s.on("ended", nil, nil) }) }
func (s *sink) Failed(err error)               { s.post(func() { s.on("failed", nil, err) }) }

func run() error {
	name := os.Getenv("GLUTTER_VIDEO")
	if name == "" {
		name = "count-320x240-h264.mp4"
	}
	data, err := videotest.Files.ReadFile(name)
	if err != nil {
		return errors.NewErr(tagVideoplayNoVideo, err).SetMetadata("name", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var (
		d       *ui.PlatformDispatcher
		win     platform.Window
		stop    func()
		player  platform.VideoPlayer
		texID   int64
		frameMu sync.Mutex
		latest  *ui.Image
	)
	script := &videotest.Script{Say: func(line string) { fmt.Println(line) }}
	script.Done = func() {
		if player != nil {
			player.Close()
		}
		// The line comes before the engine stops: an iOS app's process ends with its engine, and Run never returns there.
		fmt.Println(doneLine)
		d.Post(stop)
	}
	sk := &sink{trace: os.Getenv("GLUTTER_VIDEOPLAY_TRACE") == "1", start: time.Now()}
	sk.on = func(kind string, img *ui.Image, err error) {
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
			slog.Error("videoplay: the player failed", "err", err)
			script.Failed(err)
		}
	}
	captured := func(img *image.RGBA) {
		if sk.trace {
			fmt.Println("TRACE drawn", time.Since(sk.start).Milliseconds())
		}
		n, ok := fake.VideoFrameNumber(img.Pix, img.Stride, 0, 0, min(img.Rect.Dx(), videoW), min(img.Rect.Dy(), videoH))
		if !ok {
			n = -1
		}
		script.Drawn(n)
	}
	cfg := engine.Config{
		Window:     platform.WindowConfig{Title: "videoplay", AppID: "dev.glutter.videoplay", Size: ui.Size{Width: 320, Height: 240}},
		Hooks:      engine.Hooks{Window: func(w platform.Window, end func()) { win, stop = w, end }},
		EveryFrame: captured,
		Start: func(disp *ui.PlatformDispatcher) error {
			d = disp
			var host platform.VideoHost
			if !d.HostAs(&host) {
				return errors.New(tagVideoplayNoHost, "the engine is no VideoHost")
			}
			textures := host.VideoTextures()
			// The sink's calls come to the UI thread after Start returns, when texID is set.
			sk.post = func(fn func()) {
				d.Post(func() {
					fn()
					textures.MarkFrameAvailable(texID)
				})
			}
			var err error
			player, err = host.Video().Open(platform.VideoSource{Kind: platform.VideoSourceAsset, URI: name, Data: data}, sk)
			if err != nil {
				return err
			}
			hf, keeps := player.(platform.VideoHostFrames)
			ht, takes := textures.(platform.VideoHostTextures)
			if keeps && takes {
				texID = ht.RegisterHostFrames(hf.FramePixels, hf.HostFrame)
			} else {
				texID = textures.RegisterFrames(func() *ui.Image {
					frameMu.Lock()
					defer frameMu.Unlock()
					return latest
				})
			}
			if v := os.Getenv("GLUTTER_VIDEOPLAY_VOLUME"); v != "" {
				volume, err := strconv.ParseFloat(v, 64)
				if err != nil {
					return errors.NewErr(tagVideoplayBadVolume, err).SetMetadata("volume", v)
				}
				player.SetVolume(volume)
			}
			script.Player = player
			d.OnDrawFrame = func() {
				size := d.View(win.ID()).PhysicalSize()
				b := ui.NewSceneBuilder()
				// The video fills at most 320x240 pixels at the top left: a phone's screen is far larger, and the emulator's
				// software GPU takes about 450 ms to draw a frame that changes all of it.
				b.AddTexture(texID, ui.AddTextureOpts{Width: min(size.Width, videoW), Height: min(size.Height, videoH)})
				if err := d.View(win.ID()).Render(b.Build()); err != nil {
					slog.Error("videoplay: Render failed", "err", err)
				}
				if !script.Over() {
					d.ScheduleFrame()
				}
			}
			d.ScheduleFrame()
			return nil
		},
	}
	return engine.Run(ctx, cfg)
}

// The tags of the errors of the app.
const (
	tagVideoplayNoVideo = "VideoplayNoVideo"
	tagVideoplayNoHost  = "VideoplayNoHost"
	// tagVideoplayBadVolume is the error of a GLUTTER_VIDEOPLAY_VOLUME that is not a number.
	tagVideoplayBadVolume = "VideoplayBadVolume"
)
