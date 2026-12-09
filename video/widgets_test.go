package video

import (
	"image"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// atTopLeft puts the child, of the size, at the top left of the view.
func atTopLeft(w, h float64, child widgets.Widget) widgets.Widget {
	return widgets.NewDirectionality(ui.TextDirectionLTR, widgets.NewAlign(
		widgets.NewSizedBox(child, widgets.SizedBoxOpts{Width: foundation.Some(w), Height: foundation.Some(h)}),
		widgets.AlignOpts{Alignment: painting.AlignmentTopLeft}))
}

// shownFrame is the number of the frame of the test platform that the view shows at the top left, 64x48.
func shownFrame(t *testing.T, ts *gluttertest.Tester) int {
	t.Helper()
	n, ok := gluttertest.VideoFrameNumber(ts.Screenshot(), image.Rect(0, 0, 64, 48))
	if !ok {
		t.Fatal("the view shows no frame of the test platform")
	}
	return n
}

// TestVideoPlayerShowsTheFrameOfTheTime plays a video of 10 frames a second and reads the number of the frame that the
// view shows as the fake clock moves, after a pause, a seek and at the end.
func TestVideoPlayerShowsTheFrameOfTheTime(t *testing.T) {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 100, Height: 100}})
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{Width: 64, Height: 48, Duration: 2 * time.Second, FPS: 10})
	defer c.Dispose()
	ts.PumpWidget(atTopLeft(64, 48, NewVideoPlayer(c)))
	if ts.Count(gluttertest.ByType[*widgets.Texture]()) != 0 {
		t.Error("a texture is shown before the player is open")
	}
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	ts.PumpWidget(atTopLeft(64, 48, NewVideoPlayer(c)))
	ts.Pump()
	if got := shownFrame(t, ts); got != 0 {
		t.Errorf("before playing the view shows frame %d, want 0", got)
	}
	c.Play()
	steps := []struct {
		name string
		do   func()
		want int
	}{
		{"after 350 ms", func() { ts.Pump(350 * time.Millisecond) }, 3},
		{"after 1.2 s", func() { ts.Pump(850 * time.Millisecond) }, 12},
		{"paused", func() { c.Pause(); ts.Pump(500 * time.Millisecond) }, 12},
		{"a seek", func() { c.SeekTo(1550 * time.Millisecond); ts.Pump() }, 15},
		{"playing on", func() { c.Play(); ts.Pump(200 * time.Millisecond) }, 17},
		{"the end", func() {
			for range 6 {
				ts.Pump(100 * time.Millisecond)
			}
		}, 19},
	}
	for _, s := range steps {
		s.do()
		if got := shownFrame(t, ts); got != s.want {
			t.Errorf("%s: the view shows frame %d, want %d", s.name, got, s.want)
		}
	}
}

// TestVideoPlayerGoldenOfThreeFrames shows three players of the same video at three times.
func TestVideoPlayerGoldenOfThreeFrames(t *testing.T) {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 220, Height: 60}})
	var cs []*VideoPlayerController
	for range 3 {
		c := NewVideoPlayerControllerFile("/v.mp4")
		cs = append(cs, c)
		defer c.Dispose()
	}
	ts.Video().Add(cs[0].DataSource(), gluttertest.VideoSpec{Width: 64, Height: 48, Duration: 2 * time.Second, FPS: 10})
	for i, c := range cs {
		if err := initialized(t, ts, c); err != nil {
			t.Fatal(err)
		}
		c.SeekTo(time.Duration(3+7*i) * 100 * time.Millisecond)
	}
	var row []widgets.Widget
	for _, c := range cs {
		row = append(row, widgets.NewPadding(painting.NewEdgeInsetsAll(4),
			widgets.NewSizedBox(NewVideoPlayer(c), widgets.SizedBoxOpts{Width: foundation.Some(64.0), Height: foundation.Some(48.0)})))
	}
	ts.PumpWidget(widgets.NewDirectionality(ui.TextDirectionLTR, widgets.NewColoredBox(ui.NewColor(0xFF202020),
		widgets.NewRow(row))))
	ts.Pump()
	for i := range cs {
		r := image.Rect(4+72*i, 4, 4+72*i+64, 52)
		if n, ok := gluttertest.VideoFrameNumber(ts.Screenshot(), r); !ok || n != 3+7*i {
			t.Errorf("player %d shows frame %d (%v), want %d", i, n, ok, 3+7*i)
		}
	}
	ts.MatchesGolden("video_three_frames")
}

func TestVideoPlayerRotation(t *testing.T) {
	tests := []struct {
		name     string
		rotation int
		turns    int
	}{
		{"none", 0, -1},
		{"180", 180, 2},
		{"90", 90, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t)
			c := NewVideoPlayerControllerFile("/v.mp4")
			ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{Rotation: tt.rotation})
			defer c.Dispose()
			if err := initialized(t, ts, c); err != nil {
				t.Fatal(err)
			}
			ts.PumpWidget(atTopLeft(64, 48, NewVideoPlayer(c)))
			boxes := ts.Widgets(gluttertest.ByType[*widgets.RotatedBox]())
			if tt.turns < 0 {
				if len(boxes) != 0 {
					t.Error("a RotatedBox for no rotation")
				}
				return
			}
			if len(boxes) != 1 || boxes[0].(*widgets.RotatedBox).QuarterTurns() != tt.turns {
				t.Errorf("RotatedBoxes = %v, want one of %d turns", boxes, tt.turns)
			}
		})
	}
}

func TestVideoPlayerRotationNotOfQuarterTurnsPanics(t *testing.T) {
	if !foundation.DebugMode {
		t.Skip("a debug check")
	}
	ts := gluttertest.New(t)
	c := NewVideoPlayerControllerFile("/v.mp4")
	defer c.Dispose()
	c.playerID = 1
	v := c.Value()
	v.RotationCorrection = 45
	c.SetValue(v)
	ts.PumpWidget(NewVideoPlayer(c))
	appErr, ok := errors.FromError(ts.TakeError())
	if !ok {
		t.Fatal("no error")
	}
	if !appErr.HasRoute("videoPlayerState.Build." + TagVideoRotationInvalid) {
		t.Errorf("route %s", appErr.Route())
	}
}

// TestVideoPlayerFollowsAnotherController checks that a VideoPlayer given another controller shows its frames.
func TestVideoPlayerFollowsAnotherController(t *testing.T) {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 100, Height: 100}})
	a, b := NewVideoPlayerControllerFile("/a.mp4"), NewVideoPlayerControllerFile("/b.mp4")
	defer a.Dispose()
	defer b.Dispose()
	ts.Video().Add(a.DataSource(), gluttertest.VideoSpec{Width: 64, Height: 48})
	ts.Video().Add(b.DataSource(), gluttertest.VideoSpec{Width: 64, Height: 48})
	for _, c := range []*VideoPlayerController{a, b} {
		if err := initialized(t, ts, c); err != nil {
			t.Fatal(err)
		}
	}
	b.SeekTo(time.Second)
	ts.PumpWidget(atTopLeft(64, 48, NewVideoPlayer(a)))
	if got := shownFrame(t, ts); got != 0 {
		t.Errorf("a shows frame %d", got)
	}
	ts.PumpWidget(atTopLeft(64, 48, NewVideoPlayer(b)))
	if got := shownFrame(t, ts); got != 10 {
		t.Errorf("b shows frame %d", got)
	}
}

// fakeInitialized makes a controller whose value says that it is initialized, without a player, as the package's tests
// do with their FakeController.
func fakeInitialized(duration, position time.Duration) *VideoPlayerController {
	c := NewVideoPlayerControllerFile("/v.mp4")
	v := c.Value()
	v.Duration, v.Position, v.IsInitialized = duration, position, true
	c.SetValue(v)
	return c
}

// The tests of VideoProgressIndicator are ported from the package's video_player_test.dart (5 cases: the reparenting,
// a video of no duration, the two of the scrubbing, the colors), with the fractions it shows and its indeterminate state.

func TestVideoProgressIndicatorListensAfterReparenting(t *testing.T) {
	ts := gluttertest.New(t)
	c := fakeInitialized(100*time.Millisecond, 50*time.Millisecond)
	defer c.Dispose()
	key := widgets.NewGlobalKey[widgets.State]()
	indicator := NewVideoProgressIndicator(c, false, VideoProgressIndicatorOpts{Key: key})
	ts.PumpWidget(material.NewMaterialApp(material.MaterialAppOpts{Home: indicator}))
	ts.Pump()
	ts.PumpWidget(material.NewMaterialApp(material.MaterialAppOpts{Home: widgets.NewSizedBox(indicator)}))
	if key.CurrentContext().(widgets.Element).Dirty() {
		t.Error("dirty after the reparenting")
	}
	v := c.Value()
	v.Position = 100 * time.Millisecond
	c.SetValue(v)
	if !key.CurrentContext().(widgets.Element).Dirty() {
		t.Error("a change of the value does not make the indicator dirty")
	}
}

func TestVideoProgressIndicatorOfNoDuration(t *testing.T) {
	ts := gluttertest.New(t)
	c := fakeInitialized(0, 0)
	defer c.Dispose()
	ts.PumpWidget(material.NewMaterialApp(material.MaterialAppOpts{Home: NewVideoProgressIndicator(c, false)}))
	if err := ts.TakeError(); err != nil {
		t.Error(err)
	}
}

func TestVideoProgressIndicatorFractions(t *testing.T) {
	tests := []struct {
		name         string
		initialized  bool
		position     time.Duration
		buffered     []DurationRange
		wantBuffered foundation.Opt[float64]
		wantPlayed   foundation.Opt[float64]
	}{
		{"not initialized", false, 0, nil, foundation.None[float64](), foundation.None[float64]()},
		{"a quarter played, half loaded", true, time.Second,
			[]DurationRange{{0, time.Second}, {time.Second, 2 * time.Second}}, foundation.Some(0.5), foundation.Some(0.25)},
		{"nothing loaded", true, 0, nil, foundation.Some(0.0), foundation.Some(0.0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t)
			c := fakeInitialized(4*time.Second, tt.position)
			defer c.Dispose()
			v := c.Value()
			v.IsInitialized, v.Buffered = tt.initialized, tt.buffered
			c.SetValue(v)
			ts.PumpWidget(material.NewMaterialApp(material.MaterialAppOpts{Home: NewVideoProgressIndicator(c, false)}))
			ws := ts.Widgets(gluttertest.ByType[*material.LinearProgressIndicator]())
			if !tt.initialized {
				if len(ws) != 1 || ws[0].(*material.LinearProgressIndicator).Value().IsSome() {
					t.Errorf("want one indeterminate indicator, got %d", len(ws))
				}
				return
			}
			if len(ws) != 2 {
				t.Fatalf("%d indicators, want 2", len(ws))
			}
			if got := ws[0].(*material.LinearProgressIndicator).Value(); got != tt.wantBuffered {
				t.Errorf("buffered = %v, want %v", got, tt.wantBuffered)
			}
			if got := ws[1].(*material.LinearProgressIndicator).Value(); got != tt.wantPlayed {
				t.Errorf("played = %v, want %v", got, tt.wantPlayed)
			}
			if got := ws[1].(*material.LinearProgressIndicator).BackgroundColor(); got != foundation.Some(ui.NewColor(0)) {
				t.Errorf("the played indicator's background = %v, want transparent", got)
			}
		})
	}
}

func TestVideoProgressIndicatorScrubbing(t *testing.T) {
	tests := []struct {
		name        string
		to          func(r image.Rectangle) ui.Offset
		wantPlaying bool
		wantEnd     bool
	}{
		{"restarts on release if already playing", func(image.Rectangle) ui.Offset { return ui.Offset{Dx: 1} }, true, false},
		{"does not restart when dragging to the end", func(r image.Rectangle) ui.Offset {
			return ui.Offset{Dx: float64(r.Dx()) / 2}
		}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 400, Height: 100}})
			c := NewVideoPlayerControllerFile("/v.mp4")
			ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{Duration: 4 * time.Second})
			defer c.Dispose()
			if err := initialized(t, ts, c); err != nil {
				t.Fatal(err)
			}
			indicator := NewVideoProgressIndicator(c, true)
			ts.PumpWidget(widgets.NewDirectionality(ui.TextDirectionLTR, indicator))
			c.Play()
			if !c.Value().IsPlaying {
				t.Fatal("not playing")
			}
			center := ts.Center(gluttertest.ByWidget(indicator))
			size := ts.Size(gluttertest.ByWidget(indicator))
			ts.DragFrom(center, tt.to(image.Rect(0, 0, int(size.Width), int(size.Height))))
			ts.Pump()
			v := c.Value()
			if v.IsPlaying != tt.wantPlaying {
				t.Errorf("playing = %v, want %v", v.IsPlaying, tt.wantPlaying)
			}
			if tt.wantEnd && v.Position != v.Duration {
				t.Errorf("position = %v, want the end %v", v.Position, v.Duration)
			}
			if !tt.wantEnd && v.Position >= v.Duration {
				t.Errorf("position = %v, want before the end", v.Position)
			}
		})
	}
}

func TestVideoProgressIndicatorTapSeeks(t *testing.T) {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 400, Height: 100}})
	c := NewVideoPlayerControllerFile("/v.mp4")
	ts.Video().Add(c.DataSource(), gluttertest.VideoSpec{Duration: 4 * time.Second})
	defer c.Dispose()
	if err := initialized(t, ts, c); err != nil {
		t.Fatal(err)
	}
	indicator := NewVideoProgressIndicator(c, true)
	ts.PumpWidget(widgets.NewDirectionality(ui.TextDirectionLTR, indicator))
	ts.TapAt(ui.Offset{Dx: 100, Dy: ts.Center(gluttertest.ByWidget(indicator)).Dy})
	ts.Pump()
	if got := c.Value().Position; got != time.Second {
		t.Errorf("a tap at a quarter seeks to %v, want 1s", got)
	}
}

func TestVideoProgressColors(t *testing.T) {
	played, buffered, background := ui.NewColorFromRGBO(0, 0, 255, 0.75), ui.NewColorFromRGBO(0, 255, 0, 0.5), ui.NewColorFromRGBO(255, 255, 0, 0.25)
	colors := NewVideoProgressColors(VideoProgressColorsOpts{
		PlayedColor: foundation.Some(played), BufferedColor: foundation.Some(buffered), BackgroundColor: foundation.Some(background),
	})
	if colors.PlayedColor != played || colors.BufferedColor != buffered || colors.BackgroundColor != background {
		t.Errorf("colors = %+v", colors)
	}
	def := NewVideoProgressColors()
	if def.PlayedColor != ui.NewColorFromRGBO(255, 0, 0, 0.7) || def.BufferedColor != ui.NewColorFromRGBO(50, 50, 200, 0.2) ||
		def.BackgroundColor != ui.NewColorFromRGBO(200, 200, 200, 0.5) {
		t.Errorf("default colors = %+v", def)
	}
}

func TestClosedCaption(t *testing.T) {
	given := painting.NewTextStyle(painting.TextStyleOpts{FontSize: foundation.Some(14.725)})
	tests := []struct {
		name      string
		opts      ClosedCaptionOpts
		wantText  bool
		wantSize  float64
		wantWhite bool
	}{
		{"uses a default text style", ClosedCaptionOpts{Text: "foo"}, true, 36, true},
		{"uses the given text and style", ClosedCaptionOpts{Text: "foo", TextStyle: given}, true, 14.725, false},
		{"no text", ClosedCaptionOpts{}, false, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t)
			ts.PumpWidget(material.NewMaterialApp(material.MaterialAppOpts{Home: NewClosedCaption(tt.opts)}))
			texts := ts.Widgets(gluttertest.ByType[*widgets.Text]())
			if !tt.wantText {
				if len(texts) != 0 {
					t.Errorf("%d texts, want none", len(texts))
				}
				return
			}
			if len(texts) != 1 {
				t.Fatalf("%d texts, want 1", len(texts))
			}
			style := texts[0].(*widgets.Text).Style()
			if size, _ := style.FontSize.Get(); size != tt.wantSize {
				t.Errorf("font size = %v, want %v", size, tt.wantSize)
			}
			if tt.wantWhite && style.Color != foundation.Some(ui.NewColor(0xFFFFFFFF)) {
				t.Errorf("color = %v, want white", style.Color)
			}
		})
	}
}
