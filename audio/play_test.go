package audio_test

import (
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/gluttertest"
)

// tagTestDecoderFailed is the tag of the error that a testDecoder makes at its failAt frame.
const tagTestDecoderFailed = "TestDecoderFailed"

// tagTestDecoderSeekFailed is the tag of the error of SeekFrame of a testDecoder with failSeek.
const tagTestDecoderSeekFailed = "TestDecoderSeekFailed"

// testDecoder is a sound of a known number of frames whose samples say where they are: sample c of frame i is value(i, c).
type testDecoder struct {
	format audio.Format
	frames int64
	// failAt is the frame at which Read fails (0: never); stall makes Read return no frames and no error.
	failAt   int64
	stall    bool
	failSeek bool
	pos      atomic.Int64
	closed   atomic.Int32
	reads    atomic.Int32
}

// value is sample c of frame i: exact in float32, and different for the frames of a few thousand.
func value(i int64, c int) float32 { return float32((i*2+int64(c))%4096)/4096 - 0.5 }

func (d *testDecoder) Format() audio.Format { return d.format }
func (d *testDecoder) Frames() int64        { return d.frames }

func (d *testDecoder) Read(out []float32) (int, error) {
	d.reads.Add(1)
	if d.stall {
		return 0, nil
	}
	pos := d.pos.Load()
	if d.failAt > 0 && pos >= d.failAt {
		return 0, errors.New(tagTestDecoderFailed, "the test decoder fails here", "frame", pos)
	}
	ch := d.format.Channels
	n := min(int64(len(out)/ch), d.frames-pos)
	if d.failAt > 0 {
		n = min(n, d.failAt-pos)
	}
	for i := int64(0); i < n; i++ {
		for c := 0; c < ch; c++ {
			out[int(i)*ch+c] = value(pos+i, c)
		}
	}
	d.pos.Store(pos + n)
	if pos+n == d.frames {
		return int(n), io.EOF
	}
	return int(n), nil
}

func (d *testDecoder) SeekFrame(frame int64) error {
	if d.failSeek {
		return errors.New(tagTestDecoderSeekFailed, "the test decoder does not seek", "frame", frame)
	}
	d.pos.Store(frame)
	return nil
}

func (d *testDecoder) Close() error {
	d.closed.Add(1)
	return nil
}

// waitFor waits up to five seconds for a condition that a goroutine of the stream makes true.
func waitFor(t testing.TB, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("waited five seconds for %s", what)
		}
		time.Sleep(100 * time.Microsecond)
	}
}

// pullPlayed pulls frames from the device in pieces of chunk frames, each once the stream has the piece queued or the decoder has
// given everything it will.
func pullPlayed(t *testing.T, td *gluttertest.TestAudioDevice, st *audio.Stream, frames, chunk int, done func() bool) []float32 {
	t.Helper()
	ch := td.Format().Channels
	out := make([]float32, 0, frames*ch)
	piece := make([]float32, chunk*ch)
	for len(out) < frames*ch {
		waitFor(t, "the stream to be filled", func() bool {
			return st.Queued() >= st.Format().Duration(chunk) || done()
		})
		td.PullInto(piece)
		out = append(out, piece...)
	}
	return out[:frames*ch]
}

func TestPlayGivesEveryFrameInOrder(t *testing.T) {
	tests := []struct {
		name   string
		frames int64
		ahead  time.Duration
	}{
		{"a sound longer than the stream keeps", 20000, 50 * time.Millisecond},
		{"a sound shorter than the stream keeps", 1000, 0},
		{"one frame", 1, 0},
		{"Ahead below its least", 5000, time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, dev, td := setup(t)
			dec := &testDecoder{format: audio.Format{Rate: 48000, Channels: 2}, frames: tt.frames}
			st := dev.Play(dec, audio.PlayOpts{Ahead: tt.ahead})
			defer st.Close()
			got := pullPlayed(t, td, st, int(tt.frames)+500, 480, func() bool { return dec.pos.Load() == tt.frames })
			for i := int64(0); i < tt.frames; i++ {
				for c := 0; c < 2; c++ {
					if s := got[i*2+int64(c)]; s != value(i, c) {
						t.Fatalf("sample %d of frame %d is %v, want %v", c, i, s, value(i, c))
					}
				}
			}
			for i := tt.frames * 2; i < int64(len(got)); i++ {
				if got[i] != 0 {
					t.Fatalf("sample %d after the end is %v", i, got[i])
				}
			}
			// A sound that ends closes its decoder; the stream stays until it is closed.
			waitFor(t, "the decoder to be closed", func() bool { return dec.closed.Load() == 1 })
			if err := st.Put([]float32{0, 0}); !errors.Is(err, &errors.Error{Tag: audio.TagWrongKind}) {
				t.Errorf("Put on a played stream: %v", err)
			}
		})
	}
}

func TestPlayLoopsWithNoGapAndNoRepeatedFrame(t *testing.T) {
	tests := []struct {
		name      string
		loopStart int64
	}{
		{"from the start", 0},
		{"from frame 200", 200},
	}
	const frames = 1000
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, dev, td := setup(t)
			dec := &testDecoder{format: audio.Format{Rate: 48000, Channels: 2}, frames: frames}
			st := dev.Play(dec, audio.PlayOpts{Loop: true, LoopStart: tt.loopStart, Ahead: 30 * time.Millisecond})
			got := pullPlayed(t, td, st, 4500, 480, func() bool { return false })
			want := int64(0)
			for i := 0; i < 4500; i++ {
				if s := got[i*2]; s != value(want, 0) {
					t.Fatalf("frame %d of the playback is %v, want frame %d of the sound", i, s, want)
				}
				if want++; want == frames {
					want = tt.loopStart
				}
			}
			st.Close()
			if dec.closed.Load() != 1 {
				t.Errorf("the decoder was closed %d times when Close returned", dec.closed.Load())
			}
		})
	}
}

func TestPlayCloseEndsTheGoroutine(t *testing.T) {
	tests := []struct {
		name  string
		close func(st *audio.Stream, dev *audio.Device)
	}{
		{"the stream is closed", func(st *audio.Stream, _ *audio.Device) { st.Close() }},
		{"the device is closed", func(_ *audio.Stream, dev *audio.Device) {
			if err := dev.Close(); err != nil {
				t.Fatal(err)
			}
		}},
		{"both, twice", func(st *audio.Stream, dev *audio.Device) {
			st.Close()
			st.Close()
			_ = dev.Close()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester, _, dev, _ := setup(t)
			dec := &testDecoder{format: audio.Format{Rate: 44100, Channels: 1}, frames: 1 << 40}
			st := dev.Play(dec)
			waitFor(t, "the stream to be filled", func() bool { return st.Queued() >= 200*time.Millisecond })
			tt.close(st, dev)
			if dec.closed.Load() != 1 {
				t.Fatalf("the decoder was closed %d times when Close returned", dec.closed.Load())
			}
			reads := dec.reads.Load()
			time.Sleep(10 * time.Millisecond)
			if dec.reads.Load() != reads {
				t.Error("the decoder was read after Close")
			}
			tester.Pump(0)
			if errs := tester.TakeErrors(); len(errs) != 0 {
				t.Errorf("errors reported: %v", errs)
			}
		})
	}
}

func TestPlayErrorsReachOnErrorWithTheirRoutes(t *testing.T) {
	tests := []struct {
		name    string
		dec     *testDecoder
		opts    audio.PlayOpts
		onError bool
		route   string
	}{
		{"an error of the decoder", &testDecoder{frames: 10000, failAt: 3000}, audio.PlayOpts{}, true,
			"Device.Play->Device.Play.func1->Stream.play->Stream.feed->testDecoder.Read.TestDecoderFailed"},
		{"to the error reporter without OnError", &testDecoder{frames: 10000, failAt: 3000}, audio.PlayOpts{}, false,
			"Device.Play->Device.Play.func1->Stream.play->Stream.feed->testDecoder.Read.TestDecoderFailed"},
		{"a decoder that stalls", &testDecoder{frames: 10000, stall: true}, audio.PlayOpts{}, true,
			"Device.Play->Device.Play.func1->Stream.play->Stream.feed.AudioDecoderStalled"},
		{"a loop past the end", &testDecoder{frames: 1000}, audio.PlayOpts{Loop: true, LoopStart: 1000}, true,
			"Device.Play->Device.Play.func1->Stream.play->Stream.feed.AudioLoopEmpty"},
		{"a seek to StartFrame that fails", &testDecoder{frames: 1000, failSeek: true}, audio.PlayOpts{StartFrame: 10}, true,
			"Device.Play->Device.Play.func1->Stream.play->Stream.feed->testDecoder.SeekFrame.TestDecoderSeekFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester, _, dev, td := setup(t)
			tt.dec.format = audio.Format{Rate: 48000, Channels: 2}
			var got []error
			if tt.onError {
				tt.opts.OnError = func(err error) { got = append(got, err) }
			}
			st := dev.Play(tt.dec, tt.opts)
			defer st.Close()
			buf := make([]float32, 2*480)
			waitFor(t, "the decoder to be closed", func() bool {
				td.PullInto(buf)
				return tt.dec.closed.Load() == 1
			})
			tester.Pump(0)
			if !tt.onError {
				got = tester.TakeErrors()
			}
			if len(got) != 1 {
				t.Fatalf("%d errors: %v", len(got), got)
			}
			appErr, ok := errors.FromError(got[0])
			if !ok {
				t.Fatalf("expected *errors.Error, got %T", got[0])
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}

func TestPlayPanics(t *testing.T) {
	tests := []struct {
		name string
		play func(tester *gluttertest.Tester, dev *audio.Device)
		tag  string
	}{
		{"two options", func(_ *gluttertest.Tester, dev *audio.Device) {
			dev.Play(&testDecoder{format: audio.Format{Rate: 48000, Channels: 2}}, audio.PlayOpts{}, audio.PlayOpts{})
		}, "MultipleOptions"},
		{"a format outside the limits", func(_ *gluttertest.Tester, dev *audio.Device) {
			dev.Play(&testDecoder{format: audio.Format{Rate: 500, Channels: 2}})
		}, audio.TagFormatUnsupported},
		{"a capture device", func(tester *gluttertest.Tester, _ *audio.Device) {
			rec, err := audio.ForBinding(tester.Binding).OpenCapture(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			rec.Play(&testDecoder{format: audio.Format{Rate: 48000, Channels: 1}})
		}, audio.TagFormatUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester, _, dev, _ := setup(t)
			defer func() {
				appErr, ok := errors.FromError(asError(recover()))
				if !ok || appErr.Tag != tt.tag {
					t.Errorf("panic %v, want the tag %s", appErr, tt.tag)
				}
			}()
			tt.play(tester, dev)
		})
	}
}

// asError is the value of a panic as an error, or nil.
func asError(v any) error {
	err, _ := v.(error)
	return err
}

func TestPlayDoesNotAllocate(t *testing.T) {
	tests := []struct {
		name   string
		format audio.Format
		loop   bool
	}{
		{"the device's format", audio.Format{Rate: 48000, Channels: 2}, false},
		{"another format, looping", audio.Format{Rate: 22050, Channels: 1}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, dev, td := setup(t)
			dec := &testDecoder{format: tt.format, frames: 1 << 40}
			if tt.loop {
				dec.frames = int64(tt.format.Rate) / 3
			}
			st := dev.Play(dec, audio.PlayOpts{Loop: tt.loop, Ahead: 40 * time.Millisecond})
			defer st.Close()
			buf := make([]float32, 480*2)
			step := func() {
				td.PullInto(buf)
				for st.Queued() < 20*time.Millisecond {
					time.Sleep(50 * time.Microsecond)
				}
			}
			for i := 0; i < 200; i++ {
				step()
			}
			if got := testing.AllocsPerRun(300, step); got != 0 {
				t.Errorf("%v allocations for a callback and its refill", got)
			}
		})
	}
}
