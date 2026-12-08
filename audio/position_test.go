package audio_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/audio"
)

// pullFilled pulls frames device frames from a stream made by Play, piece by piece, each once the stream has the piece queued or
// the decoder has given all.
func pullFilled(t *testing.T, td interface{ PullInto([]float32) }, st *audio.Stream, dec *testDecoder, frames int) {
	t.Helper()
	const piece = 240
	buf := make([]float32, piece*2)
	for done := 0; done < frames; done += piece {
		waitFor(t, "the stream to be filled", func() bool {
			return st.Queued() >= st.Format().Duration(piece) || dec.pos.Load() == dec.frames
		})
		td.PullInto(buf)
	}
}

func TestStreamPositionFollowsWhatTheDeviceTakes(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T) (got, want int64)
	}{
		{"a stream that is put into", func(t *testing.T) (int64, int64) {
			_, _, dev, td := setup(t)
			st := dev.NewStream(td.Format())
			defer st.Close()
			if err := st.Put(make([]float32, 2*4800)); err != nil {
				t.Fatal(err)
			}
			td.Pull(480, 240)
			// What Clear drops was not taken: the position stays, and goes on with what is put after.
			st.Clear()
			if err := st.Put(make([]float32, 2*100)); err != nil {
				t.Fatal(err)
			}
			td.Pull(480, 240)
			return st.Position(), 480 + 100
		}},
		{"a callback stream", func(t *testing.T) (int64, int64) {
			_, _, dev, td := setup(t)
			st := dev.NewCallbackStream(td.Format(), func([]float32) {})
			defer st.Close()
			td.Pull(960, 240)
			return st.Position(), 960
		}},
		{"a decoder from its StartFrame, before the device takes anything", func(t *testing.T) (int64, int64) {
			_, _, dev, td := setup(t)
			dec := &testDecoder{format: td.Format(), frames: 10000}
			st := dev.Play(dec, audio.PlayOpts{StartFrame: 1000})
			defer st.Close()
			return st.Position(), 1000
		}},
		{"a decoder from its StartFrame", func(t *testing.T) (int64, int64) {
			_, _, dev, td := setup(t)
			dec := &testDecoder{format: td.Format(), frames: 10000}
			st := dev.Play(dec, audio.PlayOpts{StartFrame: 1000})
			defer st.Close()
			pullFilled(t, td, st, dec, 1200)
			return st.Position(), 2200
		}},
		{"a decoder that loops", func(t *testing.T) (int64, int64) {
			_, _, dev, td := setup(t)
			dec := &testDecoder{format: td.Format(), frames: 1000}
			st := dev.Play(dec, audio.PlayOpts{Loop: true, LoopStart: 200})
			defer st.Close()
			pullFilled(t, td, st, dec, 1680)
			// 1,000 frames, then from 200 again: 680 more.
			return st.Position(), 200 + 680
		}},
		{"a decoder that is cleared", func(t *testing.T) (int64, int64) {
			_, _, dev, td := setup(t)
			dec := &testDecoder{format: td.Format(), frames: 100000}
			st := dev.Play(dec, audio.PlayOpts{})
			defer st.Close()
			// Nothing is taken, so the stream fills to its Ahead and its goroutine waits (only the device's pull wakes it). Clear
			// drops what was decoded ahead; the decoder goes on after it, so the position is the decoder's next frame, not 0.
			waitFor(t, "the stream to be full", func() bool { return st.Queued() >= 250*time.Millisecond })
			st.Clear()
			return st.Position(), dec.pos.Load()
		}},
		{"a capture stream", func(t *testing.T) (int64, int64) {
			tester, sys, _, _ := setup(t)
			rec, err := sys.OpenCapture(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = rec.Close() }()
			td := tester.Audio().Capture()
			st := rec.NewStream(td.Format())
			defer st.Close()
			td.Push(make([]float32, 2*500))
			got := st.Get(make([]float32, 2*300))
			return st.Position(), int64(got)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, want := tt.run(t)
			if got != want {
				t.Errorf("Position is %d, want %d", got, want)
			}
		})
	}
}

func TestTheStreamOfADecoderOfAnotherRateCountsItsOwnFrames(t *testing.T) {
	_, _, dev, td := setup(t)
	format := td.Format()
	dec := &testDecoder{format: audio.Format{Rate: format.Rate / 2, Channels: format.Channels}, frames: 100000}
	st := dev.Play(dec, audio.PlayOpts{})
	defer st.Close()
	pullFilled(t, td, st, dec, 4800)
	// Half the rate: the device takes about half as many of the decoder's frames, less what the resampler keeps of them.
	if got := st.Position(); math.Abs(float64(got)-2400) > 8 {
		t.Errorf("Position is %d, want about 2400", got)
	}
}
