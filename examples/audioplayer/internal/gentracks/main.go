// Command gentracks writes the tracks of examples/audioplayer: three short pieces of music made from numbers by a small synthesizer
// (pads of chords, a bass line, a melody and drums; no recording of anyone, so they are public domain, CC0 1.0), as WAV files that
// ffmpeg encodes:
//
//	morning-loop.ogg  16 s of 44.1 kHz stereo, libvorbis at quality 3, with TITLE, ARTIST, LOOPSTART and LOOPLENGTH (an intro of
//	                  4 s and a loop of 12 s)
//	city-lights.mp3   20 s of 44.1 kHz stereo, LAME at 128 kbit/s
//	bells.wav         6 s of 22.05 kHz mono, 16-bit PCM (written by this program, not encoded)
//
// with
//
//	ffmpeg -hide_banner -loglevel error -y -i <track>.wav <encoder options> -fflags +bitexact -map_metadata -1 [-metadata ...] <file>
//
// Run it from examples/audioplayer (go generate does): go run ./internal/gentracks tracks. It fails with AudioPlayerGenFFmpegMissing
// when there is no ffmpeg on the PATH.
package main

import (
	"context"
	"encoding/binary"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/rm4n0s/errors"
)

func main() {
	dir := "tracks"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := run(context.Background(), dir); err != nil {
		slog.Error("the tracks of examples/audioplayer were not made", "err", err)
		os.Exit(1)
	}
}

// track is a file to make: its music, and how ffmpeg encodes it (no encoder: the WAV is the file).
type track struct {
	file     string
	music    func() *song
	encoder  []string
	metadata []string
}

var tracks = []track{
	{"morning-loop.ogg", morningLoop, []string{"-c:a", "libvorbis", "-q:a", "3"},
		[]string{"TITLE=Morning Loop", "ARTIST=Glutter", "LOOPSTART=" + strconv.Itoa(4*44100), "LOOPLENGTH=" + strconv.Itoa(12*44100)}},
	{"city-lights.mp3", cityLights, []string{"-c:a", "libmp3lame", "-b:a", "128k"}, nil},
	{"bells.wav", bells, nil, nil},
}

func run(ctx context.Context, dir string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.NewErr(tagGenFFmpegMissing, err)
	}
	tmp, err := os.MkdirTemp("", "gentracks-")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "the temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for _, tr := range tracks {
		s := tr.music()
		out := filepath.Join(dir, tr.file)
		if tr.encoder == nil {
			if err := os.WriteFile(out, s.wav(), 0o644); err != nil {
				return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", out)
			}
			continue
		}
		wav := filepath.Join(tmp, tr.file+".wav")
		if err := os.WriteFile(wav, s.wav(), 0o644); err != nil {
			return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", wav)
		}
		args := append([]string{"-hide_banner", "-loglevel", "error", "-y", "-i", wav}, tr.encoder...)
		args = append(args, "-fflags", "+bitexact", "-map_metadata", "-1")
		for _, m := range tr.metadata {
			args = append(args, "-metadata", m)
		}
		args = append(args, out)
		if msg, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
			return errors.NewErr(tagGenEncodeFailed, err).SetMetadata("file", out, "output", string(msg))
		}
	}
	return nil
}

// song is a buffer of stereo samples at a rate, which the instruments add into.
type song struct {
	rate, channels int
	left, right    []float64
	seed           uint32
}

func newSong(rate, channels int, seconds float64) *song {
	n := int(seconds * float64(rate))
	return &song{rate: rate, channels: channels, left: make([]float64, n), right: make([]float64, n), seed: 1}
}

// noise is a number from -1 to 1, the same ones each run.
func (s *song) noise() float64 {
	s.seed = s.seed*1664525 + 1013904223
	return float64(int32(s.seed)) / (1 << 31)
}

// add adds a sound that starts at a time: f gives its sample t seconds after its start, for its length; pan is from -1 (left)
// to 1 (right).
func (s *song) add(at, length, pan float64, f func(t float64) float64) {
	start := int(at * float64(s.rate))
	n := int(length * float64(s.rate))
	l, r := math.Sqrt((1-pan)/2), math.Sqrt((1+pan)/2)
	for i := 0; i < n && start+i < len(s.left); i++ {
		if start+i < 0 {
			continue
		}
		v := f(float64(i) / float64(s.rate))
		s.left[start+i] += v * l
		s.right[start+i] += v * r
	}
}

// hz is the frequency of a note, in semitones from A4.
func hz(semitones float64) float64 { return 440 * math.Pow(2, semitones/12) }

// envelope rises in attack seconds and falls by decay (an exponential rate) after it.
func envelope(t, attack, decay float64) float64 {
	if t < attack {
		return t / attack
	}
	return math.Exp(-(t - attack) * decay)
}

// pad is a chord held for a time, with three harmonics and a slow rise.
func (s *song) pad(at, length float64, notes []float64, level float64) {
	for i, n := range notes {
		f := hz(n)
		s.add(at, length+0.5, float64(i-1)*0.5, func(t float64) float64 {
			env := math.Min(t/0.4, 1) * math.Min(math.Max(length+0.5-t, 0)/0.5, 1)
			ph := 2 * math.Pi * f * t
			return level * env * (math.Sin(ph) + 0.4*math.Sin(2*ph) + 0.15*math.Sin(3*ph))
		})
	}
}

// bass is a plucked low note.
func (s *song) bass(at float64, note, level float64) {
	f := hz(note)
	s.add(at, 0.6, 0, func(t float64) float64 {
		ph := 2 * math.Pi * f * t
		return level * envelope(t, 0.005, 6) * (math.Sin(ph) + 0.5*math.Sin(2*ph))
	})
}

// lead is a note of the melody: odd harmonics, a little vibrato.
func (s *song) lead(at, length, note, level, pan float64) {
	f := hz(note)
	s.add(at, length+0.2, pan, func(t float64) float64 {
		vib := 1 + 0.004*math.Sin(2*math.Pi*5.5*t)
		ph := 2 * math.Pi * f * vib * t
		env := envelope(t, 0.01, 2.5) * math.Min(math.Max(length+0.2-t, 0)/0.2, 1)
		return level * env * (math.Sin(ph) + math.Sin(3*ph)/5 + math.Sin(5*ph)/12)
	})
}

// kick, snare and hat are the drums.
func (s *song) kick(at, level float64) {
	s.add(at, 0.4, 0, func(t float64) float64 {
		phase := 2 * math.Pi * (45*t + (120-45)/18.0*(1-math.Exp(-18*t)))
		return level * math.Exp(-t*9) * math.Sin(phase)
	})
}

func (s *song) snare(at, level float64) {
	s.add(at, 0.3, 0.1, func(t float64) float64 {
		return level * (0.7*s.noise()*math.Exp(-t*22) + 0.4*math.Sin(2*math.Pi*185*t)*math.Exp(-t*30))
	})
}

func (s *song) hat(at, level float64) {
	prev := 0.0
	s.add(at, 0.08, -0.3, func(t float64) float64 {
		n := s.noise()
		v := n - prev // a difference keeps the high part of the noise
		prev = n
		return level * v * math.Exp(-t*60)
	})
}

// beat plays a bar of drums of four beats of a length from at.
func (s *song) beat(at, beatLen float64, snare bool) {
	for b := 0; b < 4; b++ {
		t := at + float64(b)*beatLen
		if b%2 == 0 {
			s.kick(t, 0.9)
		} else if snare {
			s.snare(t, 0.5)
		}
		s.hat(t+beatLen/2, 0.25)
		s.hat(t, 0.15)
	}
}

// melody plays notes of a scale, chosen by the song's numbers, an eighth of a bar each, over the chords.
func (s *song) melody(at float64, bars int, barLen float64, scale []float64, level float64) {
	step := barLen / 8
	idx := len(scale) / 2
	for i := 0; i < bars*8; i++ {
		r := s.noise()
		switch {
		case r > 0.55:
			continue // a rest
		case r > 0:
			idx = min(idx+1, len(scale)-1)
		case r > -0.45:
			idx = max(idx-1, 0)
		default:
			idx = (idx + 2) % len(scale)
		}
		s.lead(at+float64(i)*step, step*1.6, scale[idx], level, 0.3)
	}
}

// morningLoop is in A minor at 120 beats a minute: an intro of pads (4 s) and a loop of 12 s with drums, bass and the melody.
func morningLoop() *song {
	s := newSong(44100, 2, 16)
	const barLen = 2.0
	chords := [][]float64{{-12, -9, -5}, {-16, -12, -9}, {-9, -5, -2}, {-14, -10, -7}} // Am, F, C, G
	bassNotes := []float64{-36, -40, -33, -38}
	for bar := 0; bar < 8; bar++ {
		at := float64(bar) * barLen
		c := bar % 4
		s.pad(at, barLen, chords[c], 0.06)
		if bar >= 2 {
			s.beat(at, barLen/4, true)
			for b := 0; b < 4; b++ {
				s.bass(at+float64(b)*barLen/4, bassNotes[c], 0.35)
			}
		}
	}
	s.melody(4, 6, barLen, []float64{-12, -9, -7, -5, -2, 0, 3, 5, 7}, 0.12)
	return s
}

// cityLights is in D minor at 100 beats a minute, with a syncopated bass.
func cityLights() *song {
	s := newSong(44100, 2, 20)
	s.seed = 7
	const barLen = 2.4
	chords := [][]float64{{-7, -4, 0}, {-11, -7, -4}, {-14, -11, -7}, {-9, -5, -2}} // Dm, Bb, Gm, A
	bassNotes := []float64{-31, -35, -38, -36}
	for bar := 0; bar < 8; bar++ {
		at := float64(bar) * barLen
		c := bar % 4
		s.pad(at, barLen, chords[c], 0.05)
		s.beat(at, barLen/4, bar > 0)
		for _, b := range []float64{0, 0.75, 1.5, 2.5, 3} {
			s.bass(at+b*barLen/4, bassNotes[c], 0.3)
		}
	}
	s.melody(barLen, 7, barLen, []float64{-7, -5, -4, -2, 0, 1, 3, 5, 8}, 0.1)
	return s
}

// bells are struck notes of a major chord, mono.
func bells() *song {
	s := newSong(22050, 1, 6)
	for i, n := range []float64{0, 4, 7, 12, 7, 4, 0, -5, 0, 4, 7, 12} {
		f := hz(n)
		s.add(float64(i)*0.45, 2.5, 0, func(t float64) float64 {
			ph := 2 * math.Pi * f * t
			return 0.25 * math.Exp(-t*2.2) * (math.Sin(ph) + 0.5*math.Sin(2.76*ph) + 0.25*math.Sin(5.4*ph))
		})
	}
	return s
}

// wav returns the song as a WAV file of 16-bit samples, its peak brought to 0.8 of full scale.
func (s *song) wav() []byte {
	peak := 1e-9
	for i := range s.left {
		peak = math.Max(peak, math.Max(math.Abs(s.left[i]), math.Abs(s.right[i])))
	}
	scale := 0.8 / peak
	n := len(s.left) * s.channels
	data := make([]byte, 44+2*n)
	copy(data[0:], "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+2*n))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], uint16(s.channels))
	binary.LittleEndian.PutUint32(data[24:], uint32(s.rate))
	binary.LittleEndian.PutUint32(data[28:], uint32(s.rate*s.channels*2))
	binary.LittleEndian.PutUint16(data[32:], uint16(s.channels*2))
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(2*n))
	put := func(i int, v float64) {
		binary.LittleEndian.PutUint16(data[44+2*i:], uint16(int16(math.Round(v*scale*32767))))
	}
	for i := range s.left {
		if s.channels == 1 {
			put(i, (s.left[i]+s.right[i])/2)
			continue
		}
		put(2*i, s.left[i])
		put(2*i+1, s.right[i])
	}
	return data
}

const (
	tagGenFFmpegMissing = "AudioPlayerGenFFmpegMissing"
	tagGenEncodeFailed  = "AudioPlayerGenEncodeFailed"
	tagGenWriteFailed   = "AudioPlayerGenWriteFailed"
)
