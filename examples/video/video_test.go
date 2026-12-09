package main

import (
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
)

func pageState(ts *gluttertest.Tester) *videoState {
	return gluttertest.StateOf[*videoState](ts, gluttertest.ByType[*VideoPage]())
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

// newTester pumps the app with the test platform's player, which plays the asset as a video of 320x240, two seconds at 30
// frames a second, whose frames show their numbers.
func newTester(t *testing.T, spec gluttertest.VideoSpec) *gluttertest.Tester {
	t.Helper()
	ts := gluttertest.New(t, gluttertest.Opts{Size: m.Size{Width: 640, Height: 560}, Assets: assets})
	ts.Video().Add(videoAsset, spec)
	ts.PumpWidget(NewVideoApp())
	return ts
}

func TestThePagePlaysTheVideoAndPausesIt(t *testing.T) {
	ts := newTester(t, gluttertest.VideoSpec{Width: 320, Height: 240, Duration: 2 * time.Second, FPS: 30})
	s := pageState(ts)
	settle(t, ts, "the start of the playback", func() bool { return s.controller.Value().IsPlaying })
	if !s.controller.Value().IsLooping {
		t.Error("the video does not loop")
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

func TestThePageSaysWhatToInstallForACodecItCannotPlay(t *testing.T) {
	ts := newTester(t, gluttertest.VideoSpec{Width: 320, Height: 240, Duration: 2 * time.Second, FPS: 30, Unsupported: true, Codec: "H.264"})
	s := pageState(ts)
	settle(t, ts, "the failure", func() bool { return s.failure != "" })
	if !strings.Contains(s.failure, "H.264") {
		t.Errorf("the page says %q, which does not name the codec", s.failure)
	}
	if ts.Count(gluttertest.ByType[*m.CircularProgressIndicator]()) != 0 {
		t.Error("the page still waits")
	}
}
