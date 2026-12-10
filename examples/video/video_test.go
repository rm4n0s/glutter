package main

import (
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/video"
)

func viewState(ts *gluttertest.Tester) *videoState {
	return gluttertest.StateOf[*videoState](ts, gluttertest.ByType[*VideoView]())
}

// settle pumps frames until done says that what the page waits for came back to the UI thread.
func settle(t *testing.T, ts *gluttertest.Tester, what string, done func() bool) {
	t.Helper()
	for range 300 {
		ts.Pump(10 * time.Millisecond)
		if done() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s did not happen", what)
}

// newTester pumps the app with the test platform's player, which plays each asset as a video of its size, two seconds at 30
// frames a second, whose frames show their numbers. change changes the spec of every video.
func newTester(t *testing.T, change func(*gluttertest.VideoSpec)) *gluttertest.Tester {
	t.Helper()
	ts := gluttertest.New(t, gluttertest.Opts{Size: m.Size{Width: 640, Height: 640}, Assets: assets})
	for _, c := range []codec{codecH264, codecVP9, codecAV1} {
		for _, r := range []resolution{resolutionSmall, resolutionHD} {
			spec := gluttertest.VideoSpec{Width: 320, Height: 240, Duration: 2 * time.Second, FPS: 30}
			if r == resolutionHD {
				spec.Width, spec.Height = 1920, 1080
			}
			if change != nil {
				change(&spec)
			}
			ts.Video().Add(videoAsset(c, r), spec)
		}
	}
	ts.PumpWidget(NewVideoApp())
	return ts
}

// playing waits until the view's video plays.
func playing(t *testing.T, ts *gluttertest.Tester) *videoState {
	t.Helper()
	var s *videoState
	settle(t, ts, "the start of the playback", func() bool {
		s = viewState(ts)
		return s.controller.Value().IsPlaying
	})
	return s
}

func TestThePagePlaysTheVideoAndPausesIt(t *testing.T) {
	ts := newTester(t, nil)
	s := playing(t, ts)
	if !s.controller.Value().IsLooping {
		t.Error("the video does not loop")
	}
	if got := s.controller.DataSource(); got != videoAsset(codecH264, resolutionSmall) {
		t.Errorf("the page starts with %q", got)
	}
	ts.Pump(500 * time.Millisecond)
	if p := s.controller.Value().Position; p < 400*time.Millisecond || p > 600*time.Millisecond {
		t.Errorf("after half a second the position is %v", p)
	}
	if ts.Count(gluttertest.ByType[*m.LinearProgressIndicator]()) == 0 {
		t.Error("no progress bar")
	}
	ts.Tap(gluttertest.ByTooltip("Play or pause"))
	ts.Pump()
	if s.controller.Value().IsPlaying {
		t.Error("the button did not pause the video")
	}
	at := s.controller.Value().Position
	ts.Pump(time.Second)
	if p := s.controller.Value().Position; p != at {
		t.Errorf("a paused video moved from %v to %v", at, p)
	}
	if ts.Count(gluttertest.ByText("0.5 s / 2.0 s")) != 1 {
		t.Error("the page does not show the position and the length")
	}
	ts.Tap(gluttertest.ByTooltip("Play or pause"))
	ts.Pump()
	if !s.controller.Value().IsPlaying {
		t.Error("the button did not play the video again")
	}
}

func TestThePageSeeks(t *testing.T) {
	ts := newTester(t, nil)
	s := playing(t, ts)
	ts.Tap(gluttertest.ByTooltip("Play or pause"))
	ts.Pump()
	bar := gluttertest.ByType[*video.VideoProgressIndicator]()
	at, size := ts.TopLeft(bar), ts.Size(bar)
	ts.TapAt(m.Offset{Dx: at.Dx + size.Width*3/4, Dy: at.Dy + size.Height/2})
	ts.Pump(100 * time.Millisecond)
	if p := s.controller.Value().Position; p < 1400*time.Millisecond || p > 1600*time.Millisecond {
		t.Errorf("a tap at three quarters of the bar went to %v, not 1.5 s", p)
	}
	if ts.Count(gluttertest.ByText("1.5 s / 2.0 s")) != 1 {
		t.Error("the page does not show the new position")
	}
	ts.Tap(gluttertest.ByTooltip("Back to the start"))
	ts.Pump(100 * time.Millisecond)
	if p := s.controller.Value().Position; p != 0 {
		t.Errorf("the button went to %v, not the start", p)
	}
	if s.controller.Value().IsPlaying {
		t.Error("a seek played the paused video")
	}
}

func TestThePageChoosesAVideo(t *testing.T) {
	ts := newTester(t, nil)
	first := playing(t, ts).controller
	ts.Tap(gluttertest.ByText("VP9"))
	ts.Pump()
	ts.Tap(gluttertest.ByText("1080p"))
	ts.Pump()
	s := playing(t, ts)
	want := videoAsset(codecVP9, resolutionHD)
	if s.controller == first || s.controller.DataSource() != want {
		t.Fatalf("the page plays %q, not %q", s.controller.DataSource(), want)
	}
	if w := s.controller.Value().Size.Width; w != 1920 {
		t.Errorf("the 1080p video is %v wide", w)
	}
	if n := ts.Video().OpenPlayers(); n != 1 {
		t.Errorf("%d players are open: the page did not close the ones of the videos it left", n)
	}
	var sources []string
	for _, p := range ts.Video().Players() {
		sources = append(sources, p.State().Source)
	}
	// The view of the 320x240 VP9 video, shown for one frame, may be disposed before its player opens (under wasm it is).
	if n := len(sources); n < 2 || n > 3 || sources[0] != videoAsset(codecH264, resolutionSmall) || sources[n-1] != want {
		t.Errorf("the page opened %q", sources)
	}
}

func TestThePageSaysWhatToInstallForACodecItCannotPlay(t *testing.T) {
	ts := newTester(t, func(spec *gluttertest.VideoSpec) { spec.Unsupported, spec.Codec = true, "H.264" })
	var s *videoState
	settle(t, ts, "the failure", func() bool {
		s = viewState(ts)
		return s.failure != ""
	})
	if !strings.Contains(s.failure, "H.264") {
		t.Errorf("the page says %q, which does not name the codec", s.failure)
	}
	if ts.Count(gluttertest.ByType[*m.CircularProgressIndicator]()) != 0 {
		t.Error("the page still waits")
	}
}

func TestGLUTTERVIDEOChoosesTheVideoToStartWith(t *testing.T) {
	for _, tc := range []struct {
		value string
		c     codec
		r     resolution
	}{
		{"", codecH264, resolutionSmall},
		{"count-1920x1080-h264.mp4", codecH264, resolutionHD},
		{"count-320x240-vp9.webm", codecVP9, resolutionSmall},
		{"count-1920x1080-av1.webm", codecAV1, resolutionHD},
		{"assets/count-1920x1080-av1.webm", codecH264, resolutionSmall},
		{"count-1920x1080-mpeg2.mp4", codecH264, resolutionSmall},
	} {
		c, r := startVideo(func(k string) string {
			if k == "GLUTTER_VIDEO" {
				return tc.value
			}
			return ""
		})
		if c != tc.c || r != tc.r {
			t.Errorf("GLUTTER_VIDEO=%q starts with %v, %v; want %v, %v", tc.value, c, r, tc.c, tc.r)
		}
	}
}
