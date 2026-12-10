//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"syscall/js"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/internal/platform/web"
	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/ui"
)

// result is what the program posts as the result "video". A field that a mode does not fill stays empty.
type result struct {
	Mode string `json:"mode"`
	// FrameCallback says that the browser has requestVideoFrameCallback.
	FrameCallback bool `json:"frameCallback"`

	// play: the renderer asked for, the video, the lines of videotest.Script, and the error that ended the run (its tag and
	// message).
	Renderer string   `json:"renderer"`
	Video    string   `json:"video"`
	Lines    []string `json:"lines"`
	Tag      string   `json:"tag"`
	Error    string   `json:"error"`

	// codecs: one for each test video, and the <video> elements left in the page after every player was closed.
	Codecs       []codecResult `json:"codecs"`
	LeftElements int           `json:"leftElements"`

	// errors: what each source that fails gave.
	Errors []errorResult `json:"errors"`

	// gesture: the error of the play with sound (its tag and its reason), and what the muted video did: its error's tag, the
	// frames it gave and its position after it played for 0.6 s.
	RefusedTag    string `json:"refusedTag"`
	RefusedReason string `json:"refusedReason"`
	MutedTag      string `json:"mutedTag"`
	MutedFrames   int    `json:"mutedFrames"`
	MutedMs       int64  `json:"mutedMs"`
}

// errorResult is what one source of the mode "errors" gave: its error's tag, route and reason, or Ready and the frames it gave.
type errorResult struct {
	Name   string `json:"name"`
	Tag    string `json:"tag"`
	Route  string `json:"route"`
	Reason string `json:"reason"`
	Codec  string `json:"codec"`
	Ready  bool   `json:"ready"`
	Frames int    `json:"frames"`
}

// codecResult is what the browser does with one test video.
type codecResult struct {
	Name    string `json:"name"`
	CanPlay string `json:"canPlay"`
	// Ready says that it opened; Width, Height and DurationMs are what Ready said, Frames the frames it gave while it played
	// for 0.5 s muted, and PositionMs its position then.
	Ready      bool  `json:"ready"`
	Width      int   `json:"width"`
	Height     int   `json:"height"`
	DurationMs int64 `json:"durationMs"`
	Frames     int   `json:"frames"`
	PositionMs int64 `json:"positionMs"`
	// Tag, Codec and Reason are those of the error it gave.
	Tag    string `json:"tag"`
	Codec  string `json:"codec"`
	Reason string `json:"reason"`
}

func main() {
	res := result{Mode: os.Getenv("GLUTTER_VIDEO_MODE")}
	res.FrameCallback = js.Global().Get("HTMLVideoElement").Get("prototype").Get("requestVideoFrameCallback").Truthy()
	switch res.Mode {
	case "play":
		play(&res)
	case "codecs":
		codecs(&res)
	case "gesture":
		gesture(&res)
	case "errors":
		failures(&res)
	default:
		res.Error = "unknown mode " + res.Mode
	}
	postResult("video", res)
}

// event is what a player told, for the modes that read it on a goroutine.
type event struct {
	kind string
	info platform.VideoInfo
	err  error
}

// chanSink sends the events of a player to a channel; the frames are counted.
type chanSink struct {
	events chan event
}

func newChanSink() *chanSink { return &chanSink{events: make(chan event, 1024)} }

func (s *chanSink) send(e event) {
	select {
	case s.events <- e:
	default:
	}
}
func (s *chanSink) Ready(info platform.VideoInfo)          { s.send(event{kind: "ready", info: info}) }
func (s *chanSink) Frame(*ui.Image, time.Duration)         { s.send(event{kind: "frame"}) }
func (s *chanSink) Playing(bool)                           {}
func (s *chanSink) Buffering(bool)                         {}
func (s *chanSink) Buffered([]platform.VideoRange)         {}
func (s *chanSink) Ended()                                 { s.send(event{kind: "ended"}) }
func (s *chanSink) Failed(err error)                       { s.send(event{kind: "failed", err: err}) }
func (s *chanSink) wait(kinds ...string) (event, bool)     { return s.waitFor(10*time.Second, kinds...) }
func (s *chanSink) count(d time.Duration, kind string) int { return countFor(s.events, d, kind) }

func (s *chanSink) waitFor(d time.Duration, kinds ...string) (event, bool) {
	deadline := time.After(d)
	for {
		select {
		case e := <-s.events:
			for _, k := range kinds {
				if e.kind == k {
					return e, true
				}
			}
		case <-deadline:
			return event{}, false
		}
	}
}

func countFor(events chan event, d time.Duration, kind string) int {
	n := 0
	deadline := time.After(d)
	for {
		select {
		case e := <-events:
			if e.kind == kind {
				n++
			}
		case <-deadline:
			return n
		}
	}
}

func asset(name string) platform.VideoSource {
	data, err := videotest.Files.ReadFile(name)
	if err != nil {
		panic(err) // the test videos are embedded
	}
	return platform.VideoSource{Kind: platform.VideoSourceAsset, URI: name, Data: data}
}

func describe(err error) (tag, codec, reason string) {
	if appErr, ok := errors.FromError(err); ok {
		c, _ := appErr.Metadata["codec"].(string)
		r, _ := appErr.Metadata["reason"].(string)
		return appErr.Tag, c, r
	}
	return "none", "", fmt.Sprint(err)
}

// codecs opens each test video and then the MPEG-2 one, muted, and plays it for half a second.
func codecs(res *result) {
	v := web.NewVideo()
	probe := js.Global().Get("document").Call("createElement", "video")
	for _, vid := range append(slices.Clone(videotest.Videos), videotest.MPEG2) {
		c := codecResult{Name: vid.Name, CanPlay: probe.Call("canPlayType", vid.MIME).String()}
		sink := newChanSink()
		p, err := v.Open(asset(vid.Name), sink)
		if err != nil {
			c.Tag, c.Codec, c.Reason = describe(err)
			res.Codecs = append(res.Codecs, c)
			continue
		}
		e, ok := sink.wait("ready", "failed")
		switch {
		case !ok:
			c.Tag = "Timeout"
		case e.kind == "failed":
			c.Tag, c.Codec, c.Reason = describe(e.err)
		default:
			c.Ready, c.Width, c.Height, c.DurationMs = true, e.info.Width, e.info.Height, e.info.Duration.Milliseconds()
			p.SetVolume(0)
			p.Play()
			c.Frames = sink.count(500*time.Millisecond, "frame")
			c.PositionMs = p.Position().Milliseconds()
		}
		p.Close()
		res.Codecs = append(res.Codecs, c)
	}
	res.LeftElements = js.Global().Get("document").Call("querySelectorAll", "video").Length()
}

// failures opens sources that fail: bytes that are no video, a file, a URL that is not there, and a video of another origin
// whose server does not allow it (GLUTTER_VIDEO_NO_CORS) beside one whose server does (GLUTTER_VIDEO_CORS).
func failures(res *result) {
	v := web.NewVideo()
	sources := []struct {
		name string
		src  platform.VideoSource
	}{
		{"no video", platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "noise.webm", Data: []byte(strings.Repeat("not a video ", 400))}},
		{"file", platform.VideoSource{Kind: platform.VideoSourceFile, URI: "/tmp/count.webm"}},
		{"missing", platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: "/missing/count.webm"}},
		{"other origin without CORS", platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: os.Getenv("GLUTTER_VIDEO_NO_CORS")}},
		{"other origin with CORS", platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: os.Getenv("GLUTTER_VIDEO_CORS")}},
	}
	for _, s := range sources {
		r := errorResult{Name: s.name}
		note := func(err error) {
			r.Tag, r.Codec, r.Reason = describe(err)
			if appErr, ok := errors.FromError(err); ok {
				r.Route = appErr.Route()
			}
		}
		sink := newChanSink()
		p, err := v.Open(s.src, sink)
		if err != nil {
			note(err)
			res.Errors = append(res.Errors, r)
			continue
		}
		e, ok := sink.wait("ready", "failed")
		switch {
		case !ok:
			r.Tag = "Timeout"
		case e.kind == "failed":
			note(e.err)
		default:
			r.Ready = true
			p.SetVolume(0)
			p.Play()
			r.Frames = sink.count(400*time.Millisecond, "frame")
			if px, ok := p.(platform.VideoHostFrames); ok && px.FramePixels() == nil {
				r.Tag = "NoPixels"
			}
		}
		p.Close()
		res.Errors = append(res.Errors, r)
	}
}

// gesture plays a video with sound, which a browser without a gesture refuses, and then one with the volume 0.
func gesture(res *result) {
	v := web.NewVideo()
	const name = "count-320x240-vp9.webm"
	sink := newChanSink()
	p, err := v.Open(asset(name), sink)
	if err != nil {
		res.RefusedTag, _, res.RefusedReason = describe(err)
		return
	}
	if _, ok := sink.wait("ready"); !ok {
		res.RefusedTag = "NotReady"
		return
	}
	p.Play()
	if e, ok := sink.waitFor(3*time.Second, "failed"); ok {
		res.RefusedTag, _, res.RefusedReason = describe(e.err)
	} else {
		res.RefusedTag = "NotRefused"
	}
	p.Close()

	sink = newChanSink()
	p, err = v.Open(asset(name), sink)
	if err != nil {
		res.MutedTag, _, _ = describe(err)
		return
	}
	defer p.Close()
	if _, ok := sink.wait("ready"); !ok {
		res.MutedTag = "NotReady"
		return
	}
	p.SetVolume(0)
	p.Play()
	n := 0
	deadline := time.After(600 * time.Millisecond)
	for done := false; !done; {
		select {
		case e := <-sink.events:
			switch e.kind {
			case "frame":
				n++
			case "failed":
				res.MutedTag, _, _ = describe(e.err)
			}
		case <-deadline:
			done = true
		}
	}
	res.MutedFrames, res.MutedMs = n, p.Position().Milliseconds()
}

// playSink hands the events of the player to the UI thread.
type playSink struct {
	post func(func())
	on   func(kind string, err error)
}

func (s *playSink) Ready(platform.VideoInfo)       { s.post(func() { s.on("ready", nil) }) }
func (s *playSink) Frame(*ui.Image, time.Duration) { s.post(func() { s.on("frame", nil) }) }
func (s *playSink) Playing(bool)                   {}
func (s *playSink) Buffering(bool)                 {}
func (s *playSink) Buffered([]platform.VideoRange) {}
func (s *playSink) Ended()                         { s.post(func() { s.on("ended", nil) }) }
func (s *playSink) Failed(err error)               { s.post(func() { s.on("failed", err) }) }

// play runs videotest.Script on a test video drawn by the renderer, as the display test of Linux does.
func play(res *result) {
	res.Renderer, res.Video = os.Getenv("GLUTTER_RENDERER"), os.Getenv("GLUTTER_VIDEO_NAME")
	var (
		d      *ui.PlatformDispatcher
		win    platform.Window
		stop   func()
		player platform.VideoPlayer
		texID  int64
	)
	script := &videotest.Script{Say: func(line string) { res.Lines = append(res.Lines, line) }}
	script.Done = func() {
		if player != nil {
			player.Close()
		}
		d.Post(stop)
	}
	sink := &playSink{}
	sink.on = func(kind string, err error) {
		switch kind {
		case "ready":
			script.Ready()
		case "frame":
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
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	err := engine.Run(ctx, engine.Config{
		Renderer:   res.Renderer,
		Window:     platform.WindowConfig{Title: "video", Size: ui.Size{Width: 320, Height: 240}},
		Hooks:      engine.Hooks{Window: func(w platform.Window, end func()) { win, stop = w, end }},
		EveryFrame: captured,
		Start: func(disp *ui.PlatformDispatcher) error {
			d = disp
			var host platform.VideoHost
			if !d.HostAs(&host) {
				return errors.New(tagVideoHostMissing, "the engine is no VideoHost")
			}
			textures, ok := host.VideoTextures().(platform.VideoHostTextures)
			if !ok {
				return errors.New(tagVideoHostMissing, "the engine's textures take no frames of the platform")
			}
			sink.post = func(fn func()) {
				d.Post(func() {
					fn()
					host.VideoTextures().MarkFrameAvailable(texID)
				})
			}
			var err error
			src := platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: os.Getenv("GLUTTER_VIDEO_URL")}
			if src.URI == "" {
				src = asset(res.Video)
			}
			player, err = host.Video().Open(src, sink)
			if err != nil {
				return err
			}
			hf, ok := player.(platform.VideoHostFrames)
			if !ok {
				return errors.New(tagVideoHostMissing, "the web's player keeps no frames")
			}
			texID = textures.RegisterHostFrames(hf.FramePixels, hf.HostFrame)
			script.Player = player
			d.OnDrawFrame = func() {
				size := d.View(win.ID()).PhysicalSize()
				b := ui.NewSceneBuilder()
				b.AddTexture(texID, ui.AddTextureOpts{Width: size.Width, Height: size.Height})
				if err := d.View(win.ID()).Render(b.Build()); err != nil {
					script.Failed(err)
				}
				if !script.Over() {
					d.ScheduleFrame()
				}
			}
			d.ScheduleFrame()
			return nil
		},
	})
	if err != nil {
		res.Tag, _, _ = describe(err)
		res.Error = err.Error()
	}
}

// postResult sends the result to the test server and waits until it was sent.
func postResult(kind string, data any) {
	body, err := json.Marshal(map[string]any{"kind": kind, "data": data})
	if err != nil {
		panic(err)
	}
	done := make(chan struct{})
	var then js.Func
	then = js.FuncOf(func(js.Value, []js.Value) any {
		close(done)
		then.Release()
		return nil
	})
	init := map[string]any{"method": "POST", "headers": map[string]any{"Content-Type": "application/json"}, "body": string(body)}
	js.Global().Call("fetch", web.ResultsPath, init).Call("then", then, then)
	<-done
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagVideoHostMissing = "VideoHostMissing"
)
