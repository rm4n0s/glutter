package codecplay

import (
	"bytes"
	"context"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/widgets"
)

func TestTheFilesHoldTheTone(t *testing.T) {
	for _, f := range FilesNamed(NameMP3, NameOgg, NameOpus) {
		t.Run(f.Name, func(t *testing.T) {
			dec, err := f.Open(t.Context(), bytes.NewReader(f.Data))
			if err != nil {
				t.Fatal(err)
			}
			if got := dec.Format(); got != (audio.Format{Rate: Rate, Channels: Channels}) {
				t.Errorf("format %+v", got)
			}
			m := &meter{Decoder: dec, keep: make([]float32, 0, Frames)}
			buf := make([]float32, 4096*Channels)
			for {
				_, err := m.Read(buf)
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			left := m.keep[Rate/10 : len(m.keep)-Rate/10]
			r := Result{Name: f.Name, Frames: m.frames, PlayNanos: int64(Seconds * time.Second)}
			r.Amp, r.Residual = Tone(left, Rate)
			r.Jumps = Jumps(left, Rate, Amplitude)
			if p := r.Problems(); len(p) > 0 {
				t.Errorf("%v (%+v)", p, r)
			}
		})
	}
}

func TestRunPlaysEachFileOnTheFakeDevice(t *testing.T) {
	// The device of the test's own rate, and one of 44.1 kHz, as a browser's often is: the stream resamples, and its end must still
	// come (a resampled stream kept a frame queued after its flush once, and the run never saw a file end). With RunOpts.Gain the
	// report is the same and the device plays the tone at the gain (the Mac's tests play at 1e-4, step 79.1).
	// The Opus file alone is what the tests that -run PlaysAnOpus selects play (step 82.4).
	tests := []struct {
		name  string
		rate  int
		gain  float64
		files []string
	}{
		{"the device of the test", 0, 0, nil},
		{"a device of 44.1 kHz", 44100, 0, nil},
		{"a gain of 1e-4", 0, 1e-4, nil},
		{"the Opus file", 0, 0, []string{NameOpus}},
		{"the Opus file on a device of 44.1 kHz", 44100, 0, []string{NameOpus}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if raceEnabled && len(tt.files) > 0 {
				// Under the race detector Opus decodes at about six times real time, which beside the other cases and the rest of
				// the suite can fall behind the device; the cases of the MP3 and the Ogg file check Run's goroutines there.
				t.Skip("the Opus file plays on the fake device without the race detector")
			}
			t.Parallel()
			runOnFakeDevice(t, tt.rate, tt.gain, tt.files)
		})
	}
}

func TestFilesNamed(t *testing.T) {
	tests := []struct {
		names []string
		want  []string
	}{
		{nil, []string{NameMP3, NameOgg}},
		{[]string{NameOpus}, []string{NameOpus}},
		{[]string{NameOpus, "flac", NameMP3}, []string{NameOpus, NameMP3}},
		{NamesFromEnv(" opus, ,ogg "), []string{NameOpus, NameOgg}},
		{NamesFromEnv(""), []string{NameMP3, NameOgg}},
	}
	for _, tt := range tests {
		var got []string
		for _, f := range FilesNamed(tt.names...) {
			got = append(got, f.Name)
		}
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("FilesNamed(%q) = %v, want %v", tt.names, got, tt.want)
		}
	}
}

// runOnFakeDevice runs Run on the fake device of a tester, or on one of its own at rate, pulled as a sound card takes the sound,
// at a gain (0 is none), with the files of names (none for Files), and checks the results and what the device played.
func runOnFakeDevice(t *testing.T, rate int, gain float64, names []string) {
	ts := gluttertest.New(t)
	ts.PumpWidget(widgets.NewSizedBox(nil))
	const id = "fake-of-the-rate"
	if rate != 0 {
		ts.Audio().AddDevice(audio.DeviceInfo{ID: id, Name: "a device of its own rate", Kind: audio.Playback, Format: audio.Format{Rate: rate, Channels: 2}})
		ts.Audio().SetDefault(id)
	}
	sys := audio.ForBinding(ts.Binding)
	var lines []string
	print := func(line string) { lines = append(lines, line) }
	var results []Result
	work := errors.Async(func() error {
		var err error
		results, err = Run(t.Context(), sys, print, RunOpts{Gain: gain, Files: names})
		return err
	})
	done := make(chan error, 1)
	go func() { done <- work() }()
	// The fake device plays when it is pulled: 10 ms of sound every 10 ms, as a sound card takes it.
	var td *gluttertest.TestAudioDevice
	var played []float32
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	var err error
loop:
	for {
		select {
		case err = <-done:
			break loop
		case <-ticker.C:
		}
		if td == nil {
			// Devices, not Playback, which fails the test while Run has not opened the device yet (a tick can come first under load).
			for _, d := range ts.Audio().Devices() {
				if rate == 0 || d.ID() == id {
					td = d
				}
			}
			if td == nil {
				continue
			}
		}
		format := td.Format()
		piece := make([]float32, format.Frames(10*time.Millisecond)*format.Channels)
		td.PullInto(piece)
		played = append(played, piece...)
	}
	if err != nil {
		t.Fatal(err)
	}
	files := FilesNamed(names...)
	if len(results) != len(files) {
		t.Fatalf("%d results: %v", len(results), lines)
	}
	for _, r := range results {
		if p := r.Problems(); len(p) > 0 {
			t.Errorf("%v (%+v)", p, r)
		}
	}
	got, _, _ := Parse(strings.Join(lines, "\n"))
	if len(got) != len(files) {
		t.Fatalf("the printed results %+v", got)
	}
	for i, f := range files {
		if got[i].Name != f.Name {
			t.Errorf("the printed results %+v", got)
		}
	}
	// What the device played has the tone where it played, in the format of the device.
	format := td.Format()
	left := make([]float32, 0, len(played)/format.Channels)
	for i := 0; i+format.Channels <= len(played); i += format.Channels {
		left = append(left, played[i])
	}
	scale := 1.0
	if gain > 0 {
		scale = gain
	}
	first := -1
	for i, v := range left {
		if math.Abs(float64(v)) > 0.1*scale {
			first = i
			break
		}
	}
	if first < 0 {
		t.Fatal("the device played no sound")
	}
	window := left[first+format.Rate/2 : first+format.Rate*3/2]
	if amp, residual := Tone(window, format.Rate); math.Abs(amp/scale-Amplitude) > 0.02 || residual > 1e-3 {
		t.Errorf("the device played a tone of %.4f with %.5f of the energy outside it", amp, residual)
	}
}

func TestReportLinesRoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		log     string
		results int
		done    bool
		errTag  string
	}{
		{"two results and the end", "x\n" + Result{Name: "mp3", Frames: Frames}.Line() + "\nI/Go: " + Result{Name: "ogg", Amp: 0.5}.Line() + "\n" + DoneLine + "\n", 2, true, ""},
		{"an error", DoneLine + " err=CodecPlayTimedOut\n", 0, true, "CodecPlayTimedOut"},
		{"not ended", StartLine + " name=mp3\n", 0, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, done, errTag := Parse(tt.log)
			if len(results) != tt.results || done != tt.done || errTag != tt.errTag {
				t.Errorf("%d results, done %v, error %q", len(results), done, errTag)
			}
		})
	}
	r := Result{Name: "ogg", Frames: 7, DecodeNanos: 8, PlayNanos: 9, Starved: 1, Amp: 0.25, Residual: 0.001, Jumps: 2}
	if got, _, _ := Parse(r.Line()); len(got) != 1 || got[0] != r {
		t.Errorf("%+v, want %+v", got, r)
	}
}

func TestProblemsNameWhatIsWrong(t *testing.T) {
	good := Result{Name: "mp3", Frames: Frames, Amp: Amplitude, Residual: 1e-5, PlayNanos: int64(Seconds * time.Second)}
	tests := []struct {
		name   string
		change func(r *Result)
		want   string
	}{
		{"good", func(*Result) {}, ""},
		{"frames", func(r *Result) { r.Frames-- }, "frames"},
		{"amplitude", func(r *Result) { r.Amp = 0.4 }, "amplitude"},
		{"residual", func(r *Result) { r.Residual = 0.01 }, "energy"},
		{"jumps", func(r *Result) { r.Jumps = 3 }, "jumps"},
		{"starved", func(r *Result) { r.Starved = 1 }, "ran out"},
		{"too fast", func(r *Result) { r.PlayNanos = int64(time.Second) }, "played in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := good
			tt.change(&r)
			p := r.Problems()
			if tt.want == "" {
				if len(p) != 0 {
					t.Errorf("problems %v", p)
				}
				return
			}
			if len(p) != 1 || !strings.Contains(p[0], tt.want) {
				t.Errorf("problems %v, want one about %q", p, tt.want)
			}
		})
	}
}

func TestErrorsHaveTheirRoutes(t *testing.T) {
	ts := gluttertest.New(t)
	ts.PumpWidget(widgets.NewSizedBox(nil))
	sys := audio.ForBinding(ts.Binding)
	// Nothing pulls the device, so the first file never ends; the context ends first.
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	_, err := Run(ctx, sys, func(string) {})
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
	}
	if !appErr.HasRoute("Run->playFile.CodecPlayTimedOut") {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the cause of %v is not the end of the context", err)
	}
}

func TestHeardNamesWhatIsWrong(t *testing.T) {
	sine := func(amp float64, frames int) []float32 {
		out := make([]float32, frames)
		for i := range out {
			out[i] = float32(amp * math.Sin(2*math.Pi*ToneHz*float64(i)/Rate))
		}
		return out
	}
	gap := sine(Amplitude, Rate)
	for i := 1000; i < 1100; i++ {
		gap[i] = 0
	}
	tests := []struct {
		name string
		left []float32
		want []string
	}{
		{"the tone", sine(Amplitude, Rate), nil},
		{"too short", sine(Amplitude, 100), []string{"frames recorded"}},
		{"too quiet", sine(0.3, Rate), []string{"amplitude"}},
		{"a gap", gap, []string{"jumps"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Heard("mp3", tt.left, Rate)
			if len(got) != len(tt.want) {
				t.Fatalf("%v, want %d problems about %v", got, len(tt.want), tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("%q, want one about %q", got[i], w)
				}
			}
		})
	}
}
