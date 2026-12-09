package main

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/leaktest"
)

// dftPower is the power of each bin of a direct transform of the windowed samples, scaled as fft.power scales it.
func dftPower(samples []float32, window []float64) []float64 {
	n := len(samples)
	out := make([]float64, n/2)
	for k := range out {
		var re, im float64
		for i, v := range samples {
			a := -2 * math.Pi * float64(k*i) / float64(n)
			x := float64(v) * window[i]
			re += x * math.Cos(a)
			im += x * math.Sin(a)
		}
		re, im = re*4/float64(n), im*4/float64(n)
		out[k] = re*re + im*im
	}
	return out
}

func TestTheFFTIsTheDirectTransform(t *testing.T) {
	const n = 256
	seed := uint32(3)
	tests := []struct {
		name string
		at   func(i int) float64
	}{
		{"a sine on a bin", func(i int) float64 { return 0.5 * math.Sin(2*math.Pi*16*float64(i)/n) }},
		{"two sines between bins", func(i int) float64 {
			return 0.3*math.Sin(2*math.Pi*7.3*float64(i)/n) + 0.2*math.Cos(2*math.Pi*40.6*float64(i)/n)
		}},
		{"noise", func(int) float64 { seed = seed*1664525 + 1013904223; return float64(int32(seed)) / (1 << 31) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFFT(n)
			samples := make([]float32, n)
			for i := range samples {
				samples[i] = float32(tt.at(i))
			}
			got := make([]float64, n/2)
			f.power(samples, got)
			want := dftPower(samples, f.window)
			for k := range want {
				if math.Abs(got[k]-want[k]) > 1e-9*math.Max(1, want[k]) {
					t.Fatalf("bin %d: %g, the direct transform %g", k, got[k], want[k])
				}
			}
		})
	}
}

func TestTheSpectrumOfASineIsItsBand(t *testing.T) {
	for _, hz := range []float64{100, 1000, 5000} {
		t.Run(time.Duration(hz).String(), func(t *testing.T) {
			v := newVisuals()
			v.setRate(48000)
			sine := func(at int64, out []float32) {
				for i := range out {
					out[i] = float32(0.5 * math.Sin(2*math.Pi*hz*float64(at-int64(len(out))+int64(i))/48000))
				}
			}
			for i := 0; i < 5; i++ {
				v.update(int64(i)*4800, time.Duration(i+1)*frame, sine)
			}
			best := 0
			for b := range v.bars {
				if v.bars[b] > v.bars[best] {
					best = b
				}
			}
			bin := int(math.Round(hz / (48000.0 / fftSize)))
			if bin < v.edges[best] || bin >= v.edges[best+1]+1 {
				t.Errorf("the tallest bar is band %d (bins %d to %d), the sine is at bin %d", best, v.edges[best], v.edges[best+1], bin)
			}
			// A sine of half of full scale is -6 dB: most of the height.
			if v.bars[best] < 0.85 {
				t.Errorf("the bar of the sine is %.2f high", v.bars[best])
			}
		})
	}
}

func TestBarsFallAndTheirPeaksHold(t *testing.T) {
	tests := []struct {
		name          string
		steps         []float64 // the level of each frame of 100 ms
		bar, peak     float64
		heldAtLeast   time.Duration
		heldUnderHold bool
	}{
		{"a bar rises at once", []float64{0.8}, 0.8, 0.8, 0, true},
		{"a bar falls at its rate", []float64{0.8, 0}, 0.8 - fall*0.1, 0.8, 100 * time.Millisecond, true},
		{"a peak falls after its hold", []float64{0.8, 0, 0, 0, 0, 0, 0, 0}, 0, 0.8 - peakFall*0.2, peakHold, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := newVisuals()
			for _, level := range tt.steps {
				v.setBar(0, level, 100*time.Millisecond)
			}
			if math.Abs(v.bars[0]-tt.bar) > 1e-9 || math.Abs(v.peaks[0]-tt.peak) > 1e-9 {
				t.Errorf("bar %.3f and peak %.3f, want %.3f and %.3f", v.bars[0], v.peaks[0], tt.bar, tt.peak)
			}
		})
	}
}

func TestKindOfFindsTheKindFromTheFirstBytes(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"an ID3 tag", []byte("ID3\x04\x00"), kindMP3},
		{"a frame", []byte{0xFF, 0xFB, 0x90, 0x00}, kindMP3},
		{"an Ogg page", []byte("OggS\x00\x02"), kindOgg},
		{"an Ogg page of Opus", append(append([]byte("OggS\x00\x02"), make([]byte, 20)...), "\x01\x13OpusHead"...), kindOpus},
		{"a WAVE file", []byte("RIFF\x24\x00\x00\x00WAVEfmt "), kindWAV},
		{"a RIFF file of another kind", []byte("RIFF\x24\x00\x00\x00AVI LIST"), kindUnknown},
		{"text", []byte("hello"), kindUnknown},
		{"nothing", nil, kindUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kindOf(tt.data); got != tt.want {
				t.Errorf("%s, want %s", got, tt.want)
			}
		})
	}
}

func TestTheTapKeepsTheFramesBeforeTheOneAsked(t *testing.T) {
	tracks, err := builtInTracks()
	if err != nil {
		t.Fatal(err)
	}
	dec, _, err := openTrack(context.Background(), tracks[2]) // the bells: mono
	if err != nil {
		t.Fatal(err)
	}
	tp := newTap(dec)
	buf := make([]float32, 1000)
	if _, err := tp.Read(buf); err != nil {
		t.Fatal(err)
	}
	want := append([]float32(nil), buf[900:1000]...)
	got := make([]float32, 100)
	tp.window(1000, got)
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("frame %d of the window is %v, the decoder gave %v", 900+i, got[i], want[i])
		}
	}
	// Frames that were not read, or before the start, are zeros.
	tp.window(1050, got)
	if got[99] != 0 || got[0] != buf[950] {
		t.Errorf("the window past what was read: %v ... %v", got[0], got[99])
	}
	tp.window(10, got)
	if got[0] != 0 || got[99] != buf[9] {
		t.Errorf("the window at the start: %v ... %v", got[0], got[99])
	}
	// A seek moves where the next frames go.
	if err := tp.SeekFrame(5000); err != nil {
		t.Fatal(err)
	}
	if _, err := tp.Read(buf[:10]); err != nil {
		t.Fatal(err)
	}
	tp.window(5010, got[:10])
	if got[9] != buf[9] {
		t.Errorf("after a seek the window has %v, the decoder gave %v", got[9], buf[9])
	}
}

func TestErrorsHaveTheirRoutes(t *testing.T) {
	tests := []struct {
		name  string
		do    func() error
		route string
	}{
		{"a track that the program does not carry", func() error { _, err := readTrack("nothing.ogg"); return err },
			"readTrack.AudioPlayerTrackMissing"},
		{"a file that cannot be read", func() error { _, err := readTrackFile(filepath.Join(t.TempDir(), "missing.mp3")); return err },
			"readTrackFile.AudioPlayerReadFailed"},
		{"a file of no kind the player reads", func() error {
			_, _, err := openTrack(context.Background(), newTrack("notes.txt", []byte("notes")))
			return err
		}, "openTrack.AudioPlayerUnknownKind"},
		{"a wave that is no longer wanted", func() error {
			tracks, err := builtInTracks()
			if err != nil {
				t.Fatal(err)
			}
			// The first batch of columns ends the context, as a change of track does.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			return fillWave(ctx, tracks[0], newWave(), cancel)
		}, "fillWave.AudioPlayerWaveCanceled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.do()
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}

// TestLeaksPlayingSeekingAndChangingTracks plays, seeks and changes tracks again and again (SPEC §15, "Memory over time"): the
// live heap and the goroutines stay flat, so the streams, their goroutines and the waves of the tracks that were left are let go.
func TestLeaksPlayingSeekingAndChangingTracks(t *testing.T) {
	leaktest.Run(t, "audioplayer/play, seek and change tracks", func() func() {
		ts, s := newPlayer(t, true, gluttertest.Opts{DiscardScenes: true})
		ts.ClearLogs()
		step := 0
		return func() {
			step++
			switch step % 3 {
			case 0:
				s.next()
			case 1:
				s.seek(s.width * float64(step%7) / 7)
			default:
				play(t, ts, s, 960)
			}
			ts.Pump(frame)
			ts.ClearLogs()
		}
	}, leaktest.Opts{N: 60})
}
