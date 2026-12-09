// Package codecplay is the reproduction that the playback tests of the decoders share on every platform (step 78.4, SPEC §28.3,
// §17): a sine of 440 Hz at half of full scale, three seconds of 48 kHz stereo, in an MP3 file, an Ogg Vorbis file and an Ogg Opus
// file (step 82.4), which go generate makes from numbers with ffmpeg (internal/gen). Run plays them (the MP3 and the Vorbis file, or
// the files that RunOpts.Files names) one after the other with audio.Device.Play, as an app plays music, and reports for each what
// the decoder gave (the tone, its frames), how fast it decoded and whether the stream ever ran out of samples before the end. A platform's test runs it in an app (examples/dev/codecplay, or the browser's
// audiotest) and checks the report, and where it can, the recording of what the device played, with Tone and Jumps.
//
// It is plain Go with no OS tag, and does not import testing, because the apps of the device tests link it.
package codecplay

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/audio/mp3"
	"github.com/rm4n0s/glutter/audio/ogg"
)

// The sound of the files.
const (
	ToneHz    = 440.0
	Amplitude = 0.5
	Rate      = 48000
	Channels  = 2
	Seconds   = 3
	Frames    = Rate * Seconds
)

// The lines of the report. A program prints them on lines of their own; Parse reads them back from a log.
const (
	// StartLine begins the line printed when a file starts to play: "codecplay start name=<name>".
	StartLine = "codecplay start"
	// ResultLine begins the line of the result of a file.
	ResultLine = "codecplay result"
	// DoneLine is printed when Run returns, with "err=<tag>" after it when it failed.
	DoneLine = "codecplay done"
)

// The names of the files.
const (
	NameMP3  = "mp3"
	NameOgg  = "ogg"
	NameOpus = "opus"
)

// FilesEnv is the variable of the environment that names the files that an app of the tests plays, separated by commas (such as
// "opus", for the tests that -run PlaysAnOpus selects); without it the app plays Files.
const FilesEnv = "GLUTTER_CODECPLAY_FILES"

var (
	//go:embed sine440.mp3
	mp3File []byte
	//go:embed sine440.ogg
	oggFile []byte
	//go:embed sine440.opus
	opusFile []byte
)

// File is one of the files that Run plays.
type File struct {
	// Name is NameMP3, NameOgg or NameOpus.
	Name string
	// Data is the file.
	Data []byte
	// Open makes the decoder of the file.
	Open func(ctx context.Context, r io.ReadSeeker) (audio.Decoder, error)
}

// Files returns the files that Run plays when RunOpts.Files names none, in order: the MP3 and the Ogg Vorbis file.
func Files() []File {
	return FilesNamed(NameMP3, NameOgg)
}

// FilesNamed returns the files of names, in their order; a name that is not one of the files is left out, and no name gives
// Files.
func FilesNamed(names ...string) []File {
	if len(names) == 0 {
		return Files()
	}
	openOgg := func(ctx context.Context, r io.ReadSeeker) (audio.Decoder, error) { return ogg.NewDecoder(ctx, r) }
	var out []File
	for _, name := range names {
		switch name {
		case NameMP3:
			out = append(out, File{Name: NameMP3, Data: mp3File, Open: func(ctx context.Context, r io.ReadSeeker) (audio.Decoder, error) {
				return mp3.NewDecoder(ctx, r)
			}})
		case NameOgg:
			out = append(out, File{Name: NameOgg, Data: oggFile, Open: openOgg})
		case NameOpus:
			out = append(out, File{Name: NameOpus, Data: opusFile, Open: openOgg})
		}
	}
	return out
}

// NamesFromEnv splits the value of FilesEnv into names, or gives none for an empty value.
func NamesFromEnv(value string) []string {
	var out []string
	for _, name := range strings.Split(value, ",") {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// Result is what Run saw of one file.
type Result struct {
	Name string
	// Frames is the number of frames that the decoder gave.
	Frames int64
	// DecodeNanos is the time spent in Read of the decoder, and PlayNanos the time from Play until the stream had played all.
	DecodeNanos, PlayNanos int64
	// Starved counts the times that the stream had nothing queued before the decoder's end: a gap in the sound.
	Starved int
	// Amp and Residual are the tone of the left channel of what the decoder gave, without its first and last tenth of a second:
	// the amplitude of a sine of ToneHz fitted to it and the share of the energy that the sine does not explain. Jumps counts
	// the steps between two samples that are larger than a sine of the amplitude has.
	Amp, Residual float64
	Jumps         int
}

// Realtime is how many seconds of sound a second of decoding gave.
func (r Result) Realtime() float64 {
	if r.DecodeNanos <= 0 {
		return 0
	}
	return float64(r.Frames) / Rate / (float64(r.DecodeNanos) / 1e9)
}

// Problems returns what is wrong with a result, or nothing.
func (r Result) Problems() []string {
	var out []string
	if r.Frames != Frames {
		out = append(out, fmt.Sprintf("%s: the decoder gave %d frames, want %d", r.Name, r.Frames, Frames))
	}
	if math.Abs(r.Amp-Amplitude) > 0.02 {
		out = append(out, fmt.Sprintf("%s: the tone has an amplitude of %.4f, want %.2f", r.Name, r.Amp, Amplitude))
	}
	if r.Residual > 1e-3 {
		out = append(out, fmt.Sprintf("%s: %.5f of the energy is not the tone", r.Name, r.Residual))
	}
	if r.Jumps > 0 {
		out = append(out, fmt.Sprintf("%s: %d jumps in what the decoder gave", r.Name, r.Jumps))
	}
	if r.Starved > 0 {
		out = append(out, fmt.Sprintf("%s: the stream ran out of samples %d times before the end", r.Name, r.Starved))
	}
	if r.PlayNanos < int64(Seconds*time.Second*9/10) {
		out = append(out, fmt.Sprintf("%s: it played in %v, want about %d s", r.Name, time.Duration(r.PlayNanos), Seconds))
	}
	return out
}

// Line is the result as a line of the report.
func (r Result) Line() string {
	return fmt.Sprintf("%s name=%s frames=%d decodeNanos=%d playNanos=%d starved=%d amp=%.6f residual=%.8f jumps=%d",
		ResultLine, r.Name, r.Frames, r.DecodeNanos, r.PlayNanos, r.Starved, r.Amp, r.Residual, r.Jumps)
}

// Parse reads the results and the end of a report from a log: the results in order, whether the done line is there, and the tag
// of its error ("" when it has none).
func Parse(log string) (results []Result, done bool, errTag string) {
	for _, line := range strings.Split(log, "\n") {
		if i := strings.Index(line, DoneLine); i >= 0 {
			done = true
			if _, tag, ok := strings.Cut(line[i:], "err="); ok {
				errTag = strings.TrimSpace(tag)
			}
			continue
		}
		i := strings.Index(line, ResultLine+" ")
		if i < 0 {
			continue
		}
		var r Result
		for _, f := range strings.Fields(line[i+len(ResultLine):]) {
			k, v, _ := strings.Cut(f, "=")
			n, _ := strconv.ParseInt(v, 10, 64)
			x, _ := strconv.ParseFloat(v, 64)
			switch k {
			case "name":
				r.Name = v
			case "frames":
				r.Frames = n
			case "decodeNanos":
				r.DecodeNanos = n
			case "playNanos":
				r.PlayNanos = n
			case "starved":
				r.Starved = int(n)
			case "amp":
				r.Amp = x
			case "residual":
				r.Residual = x
			case "jumps":
				r.Jumps = int(n)
			}
		}
		results = append(results, r)
	}
	return results, done, errTag
}

// Tone fits a sine of ToneHz to samples of one channel at a rate, and returns its amplitude and the share of the energy that it
// does not explain.
func Tone(samples []float32, rate int) (amp, residual float64) {
	var i, q, energy float64
	for n, v := range samples {
		ph := 2 * math.Pi * ToneHz * float64(n) / float64(rate)
		i += float64(v) * math.Cos(ph)
		q += float64(v) * math.Sin(ph)
		energy += float64(v) * float64(v)
	}
	n := float64(len(samples))
	if n == 0 || energy == 0 {
		return 0, 1
	}
	amp = 2 * math.Hypot(i, q) / n
	return amp, max(energy-amp*amp/2*n, 0) / energy
}

// Jumps counts the steps between two samples of one channel at a rate that are more than half as large again as the largest step
// of a sine of ToneHz and the amplitude: a gap or a click.
func Jumps(samples []float32, rate int, amplitude float64) int {
	limit := float32(1.5 * amplitude * 2 * math.Pi * ToneHz / float64(rate))
	n := 0
	for i := 1; i < len(samples); i++ {
		if d := samples[i] - samples[i-1]; d > limit || -d > limit {
			n++
		}
	}
	return n
}

// Heard checks a recording of what a device played while a file played: the left channel, at a rate, of a part in the middle of
// the file. It has the tone at the amplitude of the file (within 0.03: the encoders and the device's mix move it a little), with
// at most 1% of the energy outside it, and no jump. It returns what is wrong, or nothing.
func Heard(name string, left []float32, rate int) []string {
	var out []string
	if len(left) < rate/2 {
		return []string{fmt.Sprintf("%s: %d frames recorded, want at least half a second", name, len(left))}
	}
	amp, residual := Tone(left, rate)
	if math.Abs(amp-Amplitude) > 0.03 {
		out = append(out, fmt.Sprintf("%s: the device played a tone of amplitude %.4f, want %.2f", name, amp, Amplitude))
	}
	if residual > 0.01 {
		out = append(out, fmt.Sprintf("%s: %.4f of the energy of what the device played is not the tone", name, residual))
	}
	if n := Jumps(left, rate, Amplitude); n > 0 {
		out = append(out, fmt.Sprintf("%s: %d jumps in what the device played", name, n))
	}
	return out
}

// Run opens the default playback device of sys and plays each file with Device.Play, one after the other, printing a start line
// when one starts and its result line when it has played. It returns the results; it fails with the error of the device or a
// decoder, untouched, or with CodecPlayTimedOut when a file has not played in ten seconds. It must not run on the UI thread: it
// waits for the sound. The report is made of what the decoders give, before the device's gain, so a run with RunOpts.Gain is
// checked as one without it.
func Run(ctx context.Context, sys *audio.System, print func(line string), opts ...RunOpts) ([]Result, error) {
	var o RunOpts
	switch len(opts) {
	case 0:
	case 1:
		o = opts[0]
	default:
		panic("codecplay.Run: more than one RunOpts")
	}
	dev, err := sys.OpenPlayback(ctx)
	if err != nil {
		return nil, err
	}
	if o.Gain > 0 {
		dev.SetGain(o.Gain)
	}
	var results []Result
	for _, f := range FilesNamed(o.Files...) {
		r, err := playFile(ctx, dev, f, print)
		if err != nil {
			_ = dev.Close()
			return results, err
		}
		results = append(results, r)
		print(r.Line())
	}
	if err := dev.Close(); err != nil {
		return results, err
	}
	return results, nil
}

// RunOpts are the options of Run.
type RunOpts struct {
	// Gain is the gain of the device (Device.SetGain); 0 leaves it at 1. The tests of a machine whose only output is its
	// speakers, such as the Mac's, play at 1e-4, which nobody hears.
	Gain float64
	// Files names the files to play (NameMP3, NameOgg, NameOpus), in order; none plays Files.
	Files []string
}

// playFile plays one file and waits until it has played.
func playFile(ctx context.Context, dev *audio.Device, f File, print func(string)) (Result, error) {
	dec, err := f.Open(ctx, bytes.NewReader(f.Data))
	if err != nil {
		return Result{}, err
	}
	m := &meter{Decoder: dec, keep: make([]float32, 0, Frames)}
	failed := make(chan error, 1)
	start := time.Now()
	st := dev.Play(m, audio.PlayOpts{OnError: func(err error) { failed <- err }})
	defer st.Close()
	print(StartLine + " name=" + f.Name)
	r := Result{Name: f.Name}
	deadline := time.Now().Add(10 * time.Second)
	filled := false
	for {
		select {
		case err := <-failed:
			return r, err
		case <-ctx.Done():
			return r, errors.NewErr(TagTimedOut, ctx.Err()).SetMetadata("file", f.Name)
		case <-time.After(5 * time.Millisecond):
		}
		queued := st.Queued()
		ended := m.ended()
		switch {
		case queued > 0:
			filled = true
		case ended:
			r.PlayNanos = time.Since(start).Nanoseconds()
			m.mu.Lock()
			r.Frames, r.DecodeNanos = m.frames, m.nanos
			left := m.keep
			m.mu.Unlock()
			if cut := Rate / 10; len(left) > 2*cut {
				left = left[cut : len(left)-cut]
			}
			r.Amp, r.Residual = Tone(left, Rate)
			r.Jumps = Jumps(left, Rate, Amplitude)
			return r, nil
		case filled:
			// Nothing queued before the decoder's end: the device took all, and the sound has a gap.
			r.Starved++
			filled = false
		}
		if time.Now().After(deadline) {
			return r, errors.New(TagTimedOut, "the file did not play in ten seconds", "file", f.Name, "frames", m.framesNow())
		}
	}
}

// meter is a decoder that keeps the left channel of what it gives and the time it takes.
type meter struct {
	audio.Decoder
	mu     sync.Mutex
	keep   []float32
	frames int64
	nanos  int64
	eof    bool
}

func (m *meter) Read(out []float32) (int, error) {
	start := time.Now()
	n, err := m.Decoder.Read(out)
	took := time.Since(start).Nanoseconds()
	ch := m.Format().Channels
	m.mu.Lock()
	m.nanos += took
	m.frames += int64(n)
	for i := 0; i < n && len(m.keep) < cap(m.keep); i++ {
		m.keep = append(m.keep, out[i*ch])
	}
	if errors.Is(err, io.EOF) {
		m.eof = true
	}
	m.mu.Unlock()
	return n, err
}

func (m *meter) ended() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.eof
}

func (m *meter) framesNow() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.frames
}

const (
	// TagTimedOut is the tag of the error of Run when a file has not played in ten seconds, or the context ended.
	TagTimedOut = "CodecPlayTimedOut"
)
