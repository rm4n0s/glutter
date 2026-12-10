package video

import (
	"net/url"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// contextOf pumps a widget and returns its BuildContext.
func contextOf(ts *gluttertest.Tester) widgets.BuildContext {
	var bc widgets.BuildContext
	ts.PumpWidget(widgets.NewBuilder(func(c widgets.BuildContext) widgets.Widget {
		bc = c
		return widgets.NewSizedBoxShrink(nil)
	}))
	return bc
}

// initialized opens the controller and pumps until Initialize answers.
func initialized(t *testing.T, ts *gluttertest.Tester, c *VideoPlayerController) error {
	t.Helper()
	done := c.Initialize(contextOf(ts))
	for range 100 {
		select {
		case err := <-done:
			return err
		default:
		}
		ts.Pump()
		time.Sleep(time.Millisecond) // lets the goroutine of an asset run
	}
	t.Fatal("Initialize did not answer")
	return nil
}

// player is the test platform's player of the controller (the last one opened).
func player(t *testing.T, ts *gluttertest.Tester) *gluttertest.TestVideoPlayer {
	t.Helper()
	ps := ts.Video().Players()
	if len(ps) == 0 {
		t.Fatal("no player was opened")
	}
	return ps[len(ps)-1]
}

func TestVideoPlayerControllerSources(t *testing.T) {
	u, err := url.Parse("https://example.com/a.mp4")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		make   func() *VideoPlayerController
		source string
		kind   DataSourceType
	}{
		{"asset", func() *VideoPlayerController { return NewVideoPlayerControllerAsset("videos/a.mp4") }, "videos/a.mp4", DataSourceTypeAsset},
		{"asset of a package", func() *VideoPlayerController {
			return NewVideoPlayerControllerAsset("a.mp4", VideoPlayerControllerAssetOpts{Package: "pkg"})
		}, "packages/pkg/a.mp4", DataSourceTypeAsset},
		{"network URL", func() *VideoPlayerController {
			return NewVideoPlayerControllerNetworkURL(u, VideoPlayerControllerNetworkURLOpts{HTTPHeaders: map[string]string{"Auth": "x"}})
		}, "https://example.com/a.mp4", DataSourceTypeNetwork},
		{"file", func() *VideoPlayerController { return NewVideoPlayerControllerFile("/videos/a b.mp4") }, "/videos/a b.mp4", DataSourceTypeFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t, gluttertest.Opts{Assets: fstest.MapFS{
				"videos/a.mp4":       {Data: []byte("video")},
				"packages/pkg/a.mp4": {Data: []byte("video of a package")},
			}})
			ts.Video().Add(tt.source, gluttertest.VideoSpec{Width: 320, Height: 240, Duration: 3 * time.Second})
			c := tt.make()
			defer c.Dispose()
			if c.DataSourceType() != tt.kind {
				t.Errorf("DataSourceType = %v, want %v", c.DataSourceType(), tt.kind)
			}
			if c.PlayerID() != UninitializedPlayerID {
				t.Errorf("PlayerID before Initialize = %d", c.PlayerID())
			}
			if err := initialized(t, ts, c); err != nil {
				t.Fatalf("Initialize: %v", err)
			}
			v := c.Value()
			if !v.IsInitialized || v.Duration != 3*time.Second || v.Size != (ui.Size{Width: 320, Height: 240}) || v.AspectRatio() != 320.0/240 {
				t.Errorf("value = %v", v)
			}
			if c.PlayerID() == UninitializedPlayerID {
				t.Error("PlayerID is not set after Initialize")
			}
			if got := player(t, ts).State().Source; got != tt.source {
				t.Errorf("the player opened %q, want %q", got, tt.source)
			}
		})
	}
}

// TestVideoPlayerControllerStates steps the controller's value and the player's state through what an app does, with the
// fake clock: the video is 2 seconds of 10 frames a second.
func TestVideoPlayerControllerStates(t *testing.T) {
	type check struct {
		position         time.Duration
		playing, ended   bool
		playerPlaying    bool
		playerPosition   time.Duration
		volume, speed    float64
		looping          bool
		playerSeeksAtMin int
	}
	tests := []struct {
		name  string
		steps func(ts *gluttertest.Tester, c *VideoPlayerController)
		want  check
	}{
		{"initialized", func(*gluttertest.Tester, *VideoPlayerController) {}, check{volume: 1, speed: 1}},
		{"play", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.Play()
			ts.Pump(500 * time.Millisecond)
		}, check{position: 500 * time.Millisecond, playing: true, playerPlaying: true, playerPosition: 500 * time.Millisecond, volume: 1, speed: 1}},
		{"pause", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.Play()
			ts.Pump(700 * time.Millisecond)
			c.Pause()
			ts.Pump(time.Second)
		}, check{position: 700 * time.Millisecond, playerPosition: 700 * time.Millisecond, volume: 1, speed: 1}},
		{"seek", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SeekTo(1250 * time.Millisecond)
			ts.Pump()
		}, check{position: 1250 * time.Millisecond, playerPosition: 1250 * time.Millisecond, volume: 1, speed: 1, playerSeeksAtMin: 1}},
		{"seek clamps", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SeekTo(5 * time.Second)
			ts.Pump()
		}, check{position: 2 * time.Second, playerPosition: 2 * time.Second, ended: true, volume: 1, speed: 1, playerSeeksAtMin: 1}},
		{"seek clamps below", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SeekTo(-time.Second)
			ts.Pump()
		}, check{volume: 1, speed: 1, playerSeeksAtMin: 1}},
		{"plays to the end", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.Play()
			for range 25 {
				ts.Pump(100 * time.Millisecond)
			}
		}, check{position: 2 * time.Second, ended: true, playerPosition: 2 * time.Second, volume: 1, speed: 1}},
		{"plays from the start after the end", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.Play()
			for range 25 {
				ts.Pump(100 * time.Millisecond)
			}
			c.Play()
			ts.Pump(300 * time.Millisecond)
		}, check{position: 300 * time.Millisecond, playing: true, playerPlaying: true, playerPosition: 300 * time.Millisecond, volume: 1, speed: 1}},
		{"loops at the end", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SetLooping(true)
			c.Play()
			for range 25 {
				ts.Pump(100 * time.Millisecond)
			}
		}, check{position: 500 * time.Millisecond, playing: true, playerPlaying: true, playerPosition: 500 * time.Millisecond, volume: 1, speed: 1, looping: true}},
		{"speed", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SetPlaybackSpeed(2)
			c.Play()
			ts.Pump(400 * time.Millisecond)
		}, check{position: 800 * time.Millisecond, playing: true, playerPlaying: true, playerPosition: 800 * time.Millisecond, volume: 1, speed: 2}},
		{"volume", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SetVolume(0.25)
			ts.Pump()
		}, check{volume: 0.25, speed: 1}},
		{"volume clamps", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SetVolume(3)
			ts.Pump()
		}, check{volume: 1, speed: 1}},
		{"volume clamps below", func(ts *gluttertest.Tester, c *VideoPlayerController) {
			c.SetVolume(-1)
			ts.Pump()
		}, check{volume: 0, speed: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t)
			ts.Video().Add("v.mp4", gluttertest.VideoSpec{Duration: 2 * time.Second, FPS: 10})
			c := NewVideoPlayerControllerFile("/v.mp4")
			ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{Duration: 2 * time.Second, FPS: 10})
			defer c.Dispose()
			if err := initialized(t, ts, c); err != nil {
				t.Fatal(err)
			}
			tt.steps(ts, c)
			v, p := c.Value(), player(t, ts).State()
			w := tt.want
			if v.Position != w.position || v.IsPlaying != w.playing || v.IsCompleted != w.ended || v.Volume != w.volume ||
				v.PlaybackSpeed != w.speed || v.IsLooping != w.looping {
				t.Errorf("value = %v\nwant position %v, playing %v, completed %v, volume %v, speed %v, looping %v", v, w.position,
					w.playing, w.ended, w.volume, w.speed, w.looping)
			}
			if p.Playing != w.playerPlaying || p.Position != w.playerPosition || p.Volume != w.volume || p.Looping != w.looping ||
				p.Seeks < w.playerSeeksAtMin {
				t.Errorf("player = %+v", p)
			}
			if w.playing && p.Speed != w.speed {
				t.Errorf("player speed = %v, want %v", p.Speed, w.speed)
			}
		})
	}
}

func TestVideoPlayerControllerBeforeInitializeDoesNotCallThePlayer(t *testing.T) {
	ts := gluttertest.New(t)
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{OpenDelay: time.Second})
	defer c.Dispose()
	done := c.Initialize(contextOf(ts))
	c.Play()
	c.SeekTo(time.Second)
	if p := player(t, ts).State(); p.Plays != 0 || p.Seeks != 0 {
		t.Errorf("the player was asked before it was open: %+v", p)
	}
	if !c.Value().IsPlaying {
		t.Error("Play before the video is open is remembered")
	}
	ts.Pump(time.Second)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Once it is open the controller asks the player for what it remembers.
	if p := player(t, ts).State(); !p.Playing || p.Seeks != 0 {
		t.Errorf("the player after it opened: %+v", p)
	}
}

func TestVideoPlayerControllerSetPlaybackSpeedPanicsBelowZero(t *testing.T) {
	for _, speed := range []float64{0, -1} {
		func() {
			defer func() {
				appErr, ok := errors.FromError(asError(recover()))
				if !ok {
					t.Fatalf("speed %v: no *errors.Error panic", speed)
				}
				if !appErr.HasRoute("VideoPlayerController.SetPlaybackSpeed." + TagVideoPlaybackSpeedInvalid) {
					t.Errorf("speed %v: route %s", speed, appErr.Route())
				}
			}()
			NewVideoPlayerControllerFile("/v.mp4").SetPlaybackSpeed(speed)
		}()
	}
}

// asError is the error of a recovered panic, or nil.
func asError(r any) error {
	err, _ := r.(error)
	return err
}

func TestVideoPlayerControllerDispose(t *testing.T) {
	ts := gluttertest.New(t)
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	c.Play()
	ts.Pump(100 * time.Millisecond)
	c.Dispose()
	c.Dispose() // a second call does nothing
	if !player(t, ts).State().Closed {
		t.Error("the player is not closed")
	}
	// The calls after Dispose do nothing.
	c.Play()
	c.Pause()
	c.SeekTo(time.Second)
	c.SetVolume(0.5)
	c.SetLooping(true)
	c.SetCaptionOffset(time.Second)
	if _, ok := c.Position(); ok {
		t.Error("Position after Dispose is ok")
	}
	ts.Pump(time.Second)
}

func TestVideoPlayerControllerPausesWhileTheAppIsPaused(t *testing.T) {
	tests := []struct {
		name       string
		background bool
		wantPaused bool
	}{
		{"pauses", false, true},
		{"plays on with AllowBackgroundPlayback", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t)
			c := NewVideoPlayerControllerFile("/v.mp4", VideoPlayerControllerFileOpts{VideoPlayerOptions: VideoPlayerOptions{AllowBackgroundPlayback: tt.background}})
			ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
			defer c.Dispose()
			if err := initialized(t, ts, c); err != nil {
				t.Fatal(err)
			}
			c.Play()
			ts.SetLifecycleState(ui.AppLifecycleStatePaused)
			ts.Pump()
			if got := !c.Value().IsPlaying; got != tt.wantPaused {
				t.Errorf("paused = %v, want %v", got, tt.wantPaused)
			}
			ts.SetLifecycleState(ui.AppLifecycleStateResumed)
			ts.Pump()
			if !c.Value().IsPlaying {
				t.Error("the video does not play again when the app comes back")
			}
		})
	}
}

func TestVideoPlayerControllerPositionIsThePlayers(t *testing.T) {
	ts := gluttertest.New(t)
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
	defer c.Dispose()
	if _, ok := c.Position(); ok {
		t.Error("Position before Initialize is ok")
	}
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	c.Play()
	ts.Pump(250 * time.Millisecond)
	if p, ok := c.Position(); !ok || p != 250*time.Millisecond {
		t.Errorf("Position = %v, %v", p, ok)
	}
}

func TestVideoPlayerControllerCaptions(t *testing.T) {
	captions := NewSubRipCaptionFile("1\n00:00:00,500 --> 00:00:01,000\none\n\n2\n00:00:01,200 --> 00:00:01,500\ntwo\n")
	tests := []struct {
		name   string
		offset time.Duration
		seek   time.Duration
		want   string
	}{
		{"before the first", 0, 100 * time.Millisecond, ""},
		{"the first", 0, 600 * time.Millisecond, "one"},
		{"the start of the first", 0, 500 * time.Millisecond, "one"},
		{"the end of the first", 0, time.Second, "one"},
		{"a gap", 0, 1100 * time.Millisecond, ""},
		{"the second", 0, 1300 * time.Millisecond, "two"},
		{"after the last", 0, 1600 * time.Millisecond, ""},
		{"a positive offset", 700 * time.Millisecond, 600 * time.Millisecond, "two"},
		{"a negative offset", -700 * time.Millisecond, 1300 * time.Millisecond, "one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t)
			c := NewVideoPlayerControllerFile("/v.mp4", VideoPlayerControllerFileOpts{ClosedCaptionFile: captions})
			ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
			defer c.Dispose()
			if err := initialized(t, ts, c); err != nil {
				t.Fatal(err)
			}
			c.SetCaptionOffset(tt.offset)
			c.SeekTo(tt.seek)
			if got := c.Value().Caption.Text; got != tt.want {
				t.Errorf("caption = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVideoPlayerControllerCaptionsWhilePlayingAndChanged(t *testing.T) {
	ts := gluttertest.New(t)
	// The captions are not sorted in the file.
	captions := NewWebVTTCaptionFile("WEBVTT\n\n00:01.000 --> 00:01.500\nlater\n\n00:00.200 --> 00:00.600\nfirst\n")
	c := NewVideoPlayerControllerFile("/v.mp4", VideoPlayerControllerFileOpts{ClosedCaptionFile: captions})
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
	defer c.Dispose()
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	c.Play()
	ts.Pump(300 * time.Millisecond)
	if got := c.Value().Caption.Text; got != "first" {
		t.Errorf("caption at 0.3 s = %q", got)
	}
	ts.Pump(800 * time.Millisecond)
	if got := c.Value().Caption.Text; got != "later" {
		t.Errorf("caption at 1.1 s = %q", got)
	}
	c.SetClosedCaptionFile(NewWebVTTCaptionFile("WEBVTT\n\n00:01.000 --> 00:02.000\nother\n"))
	if got := c.Value().Caption.Text; got != "other" {
		t.Errorf("caption of the new file = %q", got)
	}
	if c.ClosedCaptionFile() == nil {
		t.Error("ClosedCaptionFile is nil")
	}
	c.SetClosedCaptionFile(nil)
	if got := c.Value().Caption; got != CaptionNone {
		t.Errorf("caption without a file = %v", got)
	}
}

func TestVideoPlayerControllerPlatformEvents(t *testing.T) {
	ts := gluttertest.New(t)
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
	defer c.Dispose()
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	// A sink of the player tells what the platform's player does by itself.
	s := c.sink
	s.Buffering(true)
	s.Buffered(nil)
	ts.Pump()
	if !c.Value().IsBuffering {
		t.Error("not buffering")
	}
	s.Buffering(false)
	ts.Pump()
	if c.Value().IsBuffering {
		t.Error("still buffering")
	}
	s.Playing(true)
	ts.Pump()
	if v := c.Value(); !v.IsPlaying || v.IsCompleted {
		t.Errorf("playing: %v", v)
	}
	s.Playing(false)
	ts.Pump()
	if c.Value().IsPlaying {
		t.Error("still playing")
	}
}

// TestVideoPlayerControllerFramesAreCoalesced checks that frames that come faster than the UI thread takes them do not
// queue: the UI thread gets the newest.
func TestVideoPlayerControllerFramesAreCoalesced(t *testing.T) {
	ts := gluttertest.New(t)
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
	defer c.Dispose()
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	frames := []*ui.Image{gluttertest.VideoFrame(1, 8, 8), gluttertest.VideoFrame(2, 8, 8), gluttertest.VideoFrame(3, 8, 8)}
	for i, f := range frames {
		c.sink.Frame(f, time.Duration(i)*100*time.Millisecond)
	}
	if n := len(c.sink.queue); n != 1 {
		t.Errorf("%d events are queued for three frames, want 1", n)
	}
	ts.FlushPosted()
	if c.frame != frames[2] {
		t.Error("the newest frame is not the one shown")
	}
}

// hostVideo opens hostPlayers, players that keep their frames (platform.VideoHostFrames, as the web's).
type hostVideo struct{}

func (hostVideo) Platform() string { return "test" }
func (hostVideo) Open(platform.VideoSource, platform.VideoSink) (platform.VideoPlayer, error) {
	return &hostPlayer{}, nil
}

type hostPlayer struct{ closed bool }

func (p *hostPlayer) Play()                            {}
func (p *hostPlayer) Pause()                           {}
func (p *hostPlayer) SeekTo(time.Duration)             {}
func (p *hostPlayer) SetLooping(bool)                  {}
func (p *hostPlayer) SetVolume(float64)                {}
func (p *hostPlayer) SetSpeed(float64)                 {}
func (p *hostPlayer) Position() time.Duration          { return 0 }
func (p *hostPlayer) Close()                           { p.closed = true }
func (p *hostPlayer) FramePixels() *ui.Image           { return nil }
func (p *hostPlayer) HostFrame() (any, int, int, bool) { return "element", 4, 4, true }

// hostTextures records how the controller registers its player.
type hostTextures struct {
	frames, hosts, marked int
	host                  func() (any, int, int, bool)
}

func (r *hostTextures) RegisterFrames(func() *ui.Image) int64 { r.frames++; return 7 }
func (r *hostTextures) UnregisterFrames(int64)                {}
func (r *hostTextures) MarkFrameAvailable(int64) bool         { r.marked++; return true }
func (r *hostTextures) RegisterHostFrames(_ func() *ui.Image, host func() (any, int, int, bool)) int64 {
	r.hosts++
	r.host = host
	return 7
}

// TestVideoPlayerControllerRegistersAPlayerThatKeepsItsFrames: a player that keeps its frames in the platform (the web's, step
// 84.3) is registered with its handle where the textures take one, and its frames (nil, since the platform keeps them) mark the
// source without replacing the frame of the controller.
func TestVideoPlayerControllerRegistersAPlayerThatKeepsItsFrames(t *testing.T) {
	ts := gluttertest.New(t)
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{})
	defer c.Dispose()
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	c.player.Close()
	c.sink.close()
	tex := &hostTextures{}
	c.textures = tex
	c.open(hostVideo{}, platform.VideoSource{Kind: platform.VideoSourceFile, URI: "/v.mp4"})
	if tex.hosts != 1 || tex.frames != 0 {
		t.Fatalf("registered %d sources of the platform's frames and %d of pixels, want 1 and 0", tex.hosts, tex.frames)
	}
	if h, w, _, ok := tex.host(); !ok || h != "element" || w != 4 {
		t.Errorf("the registered host frame is %v %d %v", h, w, ok)
	}
	shown := c.frame
	c.sink.Frame(nil, 100*time.Millisecond)
	ts.FlushPosted()
	if tex.marked != 1 {
		t.Errorf("a frame of the platform marked the source %d times, want 1", tex.marked)
	}
	if c.frame != shown {
		t.Error("a frame of the platform (nil) replaced the controller's frame")
	}
}
