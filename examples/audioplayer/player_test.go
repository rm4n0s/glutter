package main

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/ui"
)

const frame = 16 * time.Millisecond

// newPlayer pumps the player and waits until its device is open and its first track is ready (playing when autoPlay).
func newPlayer(t testing.TB, autoPlay bool, opts ...gluttertest.Opts) (*gluttertest.Tester, *playerState) {
	t.Helper()
	ts := gluttertest.New(t, opts...)
	ts.SetViewSize(ui.Size{Width: 720, Height: 720})
	ts.PumpWidget(newApp(appOpts{autoPlay: autoPlay}))
	s := gluttertest.StateOf[*playerState](ts, gluttertest.ByType[*playerPage]())
	waitUntil(t, ts, "the first track", func() bool { return s.stream != nil })
	return ts, s
}

// waitUntil pumps the tester until a condition that a goroutine makes true holds, for at most five seconds.
func waitUntil(t testing.TB, ts *gluttertest.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("waited five seconds for %s", what)
		}
		ts.Pump()
		time.Sleep(time.Millisecond)
	}
}

// play pulls frames of the device's format from the fake device, in pieces of 10 ms, each once the stream has it queued or the
// track has ended, with a frame of the player after each piece.
func play(t testing.TB, ts *gluttertest.Tester, s *playerState, frames int) {
	t.Helper()
	td := ts.Audio().Playback()
	format := td.Format()
	piece := format.Frames(10 * time.Millisecond)
	buf := make([]float32, piece*format.Channels)
	for done := 0; done < frames; done += piece {
		st, tp := s.stream, s.tap
		deadline := time.Now().Add(5 * time.Second)
		for st.Queued() < format.Duration(piece) && !tp.ended() && time.Now().Before(deadline) {
			time.Sleep(100 * time.Microsecond)
		}
		td.PullInto(buf)
		ts.Pump(frame)
	}
}

func TestThePlayheadFollowsTheDevice(t *testing.T) {
	ts, s := newPlayer(t, true)
	format := ts.Audio().Playback().Format()
	play(t, ts, s, format.Rate*3/2)
	// A second and a half of the device is a second and a half of the track, in the track's frames (44.1 kHz).
	want := int64(s.rate) * 3 / 2
	if got := s.vis.position; math.Abs(float64(got-want)) > float64(s.rate)/50 {
		t.Errorf("the playhead is at %d, want about %d", got, want)
	}
	if got := s.vis.position; got != s.stream.Position() {
		t.Errorf("the visuals show %d, the stream is at %d", got, s.stream.Position())
	}
	if len(ts.Elements(gluttertest.ByText("0:01"))) != 1 {
		t.Error("the time does not show 0:01")
	}
	// The spectrum of music has bars.
	tallest := 0.0
	for _, b := range s.vis.bars {
		tallest = math.Max(tallest, b)
	}
	if tallest < 0.2 {
		t.Errorf("the tallest bar is %.2f while the music plays", tallest)
	}
}

func TestATapOrADragOnTheWaveSeeks(t *testing.T) {
	ts, s := newPlayer(t, true)
	ts.Tap(gluttertest.ByKey(waveKey))
	ts.Pump(frame)
	if got, want := s.stream.Position(), s.frames/2; math.Abs(float64(got-want)) > float64(s.frames)/100 {
		t.Errorf("a tap in the middle of the wave seeks to %d, want about %d", got, want)
	}
	ts.Drag(gluttertest.ByKey(waveKey), ui.Offset{Dx: -s.width / 4})
	ts.Pump(frame)
	if got, want := s.stream.Position(), s.frames/4; math.Abs(float64(got-want)) > float64(s.frames)/50 {
		t.Errorf("a drag to a quarter of the wave seeks to %d, want about %d", got, want)
	}
	if s.vis.dragging {
		t.Error("the wave is still dragged after the drag")
	}
}

func TestPlayAndPausePauseTheDeviceAndTheTicker(t *testing.T) {
	ts, s := newPlayer(t, true)
	ts.Tap(gluttertest.ByTooltip("Pause"))
	ts.Pump(frame)
	if s.playing || s.ticker.IsActive() || s.dev.State() != audio.DeviceStatePaused {
		t.Errorf("after Pause: playing %v, ticker %v, device %v", s.playing, s.ticker.IsActive(), s.dev.State())
	}
	ts.Tap(gluttertest.ByTooltip("Play"))
	ts.Pump(frame)
	if !s.playing || !s.ticker.IsActive() || s.dev.State() != audio.DeviceStateRunning {
		t.Errorf("after Play: playing %v, ticker %v, device %v", s.playing, s.ticker.IsActive(), s.dev.State())
	}
}

func TestTheLoopButtonPlaysTheLoopOfTheTrack(t *testing.T) {
	ts, s := newPlayer(t, true)
	ts.Tap(gluttertest.ByTooltip("Loop"))
	ts.Pump(frame)
	if !s.loopOn || !s.stream.Format().Valid() {
		t.Fatal("the loop is not on")
	}
	_, l, err := openTrack(context.Background(), s.tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	if l.start != 4*44100 || l.length != 12*44100 {
		t.Fatalf("the loop of Morning Loop is %+v", l)
	}
	// From a little before the loop's end, the sound goes on from the loop's start.
	s.start(0, l.start+l.length-2000, true)
	format := ts.Audio().Playback().Format()
	play(t, ts, s, format.Rate/10)
	if got := s.stream.Position(); got < l.start || got > l.start+4410 {
		t.Errorf("after the loop's end the playhead is at %d, want just after %d", got, l.start)
	}
}

func TestTheNextTrackStartsWhenOneEnds(t *testing.T) {
	ts, s := newPlayer(t, true)
	s.start(2, 0, true)
	s.start(2, s.frames-s.frames/20, true) // the last 5% of the bells
	format := ts.Audio().Playback().Format()
	for i := 0; i < 100 && s.current == 2; i++ {
		play(t, ts, s, format.Rate/10)
	}
	if s.current != 0 {
		t.Errorf("after the last track the player plays track %d, want the first", s.current)
	}
}

func TestAFileThatIsNotSoundShowsItsError(t *testing.T) {
	ts, s := newPlayer(t, false)
	s.tracks = append(s.tracks, newTrack("notes.mp3", []byte("these are not the frames of an MP3 file")))
	s.start(len(s.tracks)-1, 0, true)
	ts.Pump(frame)
	ts.Pump(time.Second)
	if len(ts.Elements(gluttertest.ByTextContaining(tagUnknownKind))) != 1 {
		t.Errorf("no snack bar names %s", tagUnknownKind)
	}
	if s.current != 0 {
		t.Errorf("the player moved to track %d", s.current)
	}
}

func TestTheViewsAndTheVolume(t *testing.T) {
	ts, s := newPlayer(t, true)
	ts.Tap(gluttertest.ByText("Wave"))
	ts.Pump(frame)
	if s.view != viewScope {
		t.Errorf("the view is %s after a tap on Wave", s.view)
	}
	s.setVolume(0.3)
	if g := s.stream.Gain(); math.Abs(g-0.3) > 1e-6 {
		t.Errorf("the stream's gain is %v", g)
	}
	s.next()
	if g := s.stream.Gain(); math.Abs(g-0.3) > 1e-6 {
		t.Errorf("the next track's gain is %v", g)
	}
}

func TestTheWaveOfEachTrackIsMade(t *testing.T) {
	ts, s := newPlayer(t, false)
	for i := range s.tracks {
		s.start(i, 0, false)
		w := s.wave
		waitUntil(t, ts, "the wave", func() bool { _, _, ok := w.column(waveColumns - 1); return ok })
		// A wave of music is not flat: its tallest column reaches more than a tenth of full scale.
		tallest := float32(0)
		for c := 0; c < waveColumns; c++ {
			lo, hi, _ := w.column(c)
			tallest = max(tallest, hi, -lo)
		}
		if tallest < 0.1 || tallest > 1 {
			t.Errorf("track %d: the tallest column of its wave is %.3f", i, tallest)
		}
	}
}

// TestASteadyFrameOfThePlayerAllocatesNothing is the program's own part of a frame: the position, the window of the tap, the
// transform, the bars and the oscilloscope. (What the framework and the renderer allocate in a frame is measured in their packages.)
func TestASteadyFrameOfThePlayerAllocatesNothing(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector changes what a call allocates")
	}
	ts, s := newPlayer(t, true)
	play(t, ts, s, 4800)
	elapsed := time.Hour
	for i := 0; i < 30; i++ {
		elapsed += frame
		s.tick(elapsed)
	}
	if got := testing.AllocsPerRun(200, func() {
		elapsed += frame
		s.tick(elapsed)
	}); got != 0 {
		t.Errorf("a frame allocates %v times", got)
	}
}

func TestThePlayerLooksAsItShould(t *testing.T) {
	ts, s := newPlayer(t, false)
	w := s.wave
	waitUntil(t, ts, "the wave", func() bool { _, _, ok := w.column(waveColumns - 1); return ok })
	// The bars and the oscilloscope of a known sound at a known time: two tones, of 220 Hz and of 1,760 Hz.
	tone := func(at int64, out []float32) {
		for i := range out {
			x := float64(at-int64(len(out))+int64(i)) / float64(s.rate)
			out[i] = float32(0.4*math.Sin(2*math.Pi*220*x) + 0.1*math.Sin(2*math.Pi*1760*x))
		}
	}
	s.vis.update(s.frames/3, time.Second, tone)
	ts.Pump(frame)
	ts.MatchesGolden("player_spectrum")
	ts.Tap(gluttertest.ByText("Wave"))
	ts.Pump(frame)
	ts.Pump(time.Second) // the segmented button's animation
	ts.MatchesGolden("player_scope")
}
