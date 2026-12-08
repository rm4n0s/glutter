// Command gentestdata writes the test files of audio/mp3: short sounds made from numbers (sines, a sweep, noise, bursts,
// silence; no recording of anyone), encoded by ffmpeg with LAME, its MPEG-1 Layer II encoder and TwoLAME, frames of Layer I
// that this program writes itself (ffmpeg has no encoder of Layer I: their bit allocations, scale factors and samples are
// numbers from a fixed sequence, in the syntax of ISO/IEC 11172-3), and for most of them
// the samples that ffmpeg's own decoder gives, as 24-bit little-endian PCM (.s24), which the tests compare with. files.json lists
// them. The sounds are public domain (CC0 1.0). Run it from audio/mp3 (go generate does): go run ./internal/gentestdata testdata
//
// Each file is made by
//
//	ffmpeg -hide_banner -loglevel error -y -i <sound>.wav <encoder options> -fflags +bitexact -map_metadata -1 <name>.mp3
//
// and its samples by ffmpeg's decoder of floats (mp3float, or mp2float for Layer II: ffmpeg's default for Layer II is its decoder
// of 16-bit samples, which is not precise enough to compare with)
//
//	ffmpeg -hide_banner -loglevel error -y -c:a mp3float -i <name>.mp3 -f s24le -c:a pcm_s24le <name>.s24
//
// It fails with MP3GenFFmpegMissing when there is no ffmpeg on the PATH.
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"
)

func main() {
	dir := "testdata"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := run(context.Background(), dir); err != nil {
		slog.Error("the test files of audio/mp3 were not made", "err", err)
		os.Exit(1)
	}
}

// File is an entry of files.json.
type File struct {
	// Name is the name of the file without .mp3; Sound the sound it holds.
	Name, Sound string
	// Rate, Channels and Frames are those of the sound that was encoded.
	Rate, Channels, Frames int
	// Version is 1, 2 or 25, Layer 1 to 3, BitRate in kbit/s (0 for a file of variable rate).
	Version, Layer, BitRate int
	// Gapless says that the file has LAME's header with the delay and the padding, so that it decodes to exactly Frames frames.
	Gapless bool
	// Intensity says that the intensity stereo bit is set in every header of joint stereo after the encoding: LAME never uses
	// intensity stereo, so this makes frames that do (a decoder reads the scale factors of the second channel as positions).
	Intensity bool `json:",omitempty"`
	// Reference says that <name>.s24 holds the samples that ffmpeg decodes (the silence has none: its samples are 0).
	Reference bool
	// Args are the options of the encoder.
	Args []string
}

// files are the test files: a few of every kind of the plan of step 78.2.
var files = []File{
	{Name: "cbr128-44k-joint", Sound: "bursts", Rate: 44100, Channels: 2, Version: 1, Layer: 3, BitRate: 128, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "128k"}},
	{Name: "cbr320-48k-stereo", Sound: "sweep", Rate: 48000, Channels: 2, Version: 1, Layer: 3, BitRate: 320, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "320k", "-joint_stereo", "0"}},
	{Name: "cbr32-32k-mono", Sound: "sine", Rate: 32000, Channels: 1, Version: 1, Layer: 3, BitRate: 32, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "32k"}},
	{Name: "cbr192-44k-noise", Sound: "noise", Rate: 44100, Channels: 2, Version: 1, Layer: 3, BitRate: 192, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "192k", "-write_id3v1", "1"}},
	{Name: "vbr-44k", Sound: "bursts", Rate: 44100, Channels: 2, Version: 1, Layer: 3, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-q:a", "2"}},
	{Name: "silence-44k", Sound: "silence", Rate: 44100, Channels: 2, Version: 1, Layer: 3, BitRate: 128, Gapless: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "128k", "-id3v2_version", "0"}},
	{Name: "mpeg2-22k-mono", Sound: "sweep", Rate: 22050, Channels: 1, Version: 2, Layer: 3, BitRate: 64, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "64k"}},
	{Name: "mpeg2-24k-joint", Sound: "bursts", Rate: 24000, Channels: 2, Version: 2, Layer: 3, BitRate: 96, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "96k"}},
	{Name: "mpeg2-16k-vbr", Sound: "sine", Rate: 16000, Channels: 2, Version: 2, Layer: 3, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-q:a", "6"}},
	{Name: "mpeg25-8k-mono", Sound: "sine", Rate: 8000, Channels: 1, Version: 25, Layer: 3, BitRate: 16, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "16k"}},
	{Name: "mpeg25-11k-stereo", Sound: "sweep", Rate: 11025, Channels: 2, Version: 25, Layer: 3, BitRate: 32, Gapless: true, Reference: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "32k"}},
	// Frames that use intensity stereo, which LAME does not make: no reference, because these frames, whose scale factors were
	// written for another stereo, are not what an encoder makes, and on them ffmpeg's decoder and dr_mp3 do not agree.
	{Name: "intensity-44k", Sound: "sweep", Rate: 44100, Channels: 2, Version: 1, Layer: 3, BitRate: 128, Gapless: true,
		Intensity: true, Args: []string{"-c:a", "libmp3lame", "-b:a", "128k"}},
	{Name: "intensity-22k", Sound: "bursts", Rate: 22050, Channels: 2, Version: 2, Layer: 3, BitRate: 64, Gapless: true,
		Intensity: true, Args: []string{"-c:a", "libmp3lame", "-b:a", "64k"}},
	{Name: "layer2-44k-stereo", Sound: "sweep", Rate: 44100, Channels: 2, Version: 1, Layer: 2, BitRate: 192, Reference: true,
		Args: []string{"-c:a", "mp2", "-b:a", "192k", "-f", "mp2"}},
	{Name: "layer2-48k-joint", Sound: "bursts", Rate: 48000, Channels: 2, Version: 1, Layer: 2, BitRate: 128, Reference: true,
		Args: []string{"-c:a", "libtwolame", "-b:a", "128k", "-mode", "joint_stereo", "-f", "mp2"}},
	{Name: "layer2-22k-mono", Sound: "sine", Rate: 22050, Channels: 1, Version: 2, Layer: 2, BitRate: 64, Reference: true,
		Args: []string{"-c:a", "mp2", "-b:a", "64k", "-f", "mp2"}},
	{Name: "layer1-44k-stereo", Sound: "layer1", Rate: 44100, Channels: 2, Version: 1, Layer: 1, BitRate: 192, Reference: true},
	{Name: "layer1-32k-joint", Sound: "layer1", Rate: 32000, Channels: 2, Version: 1, Layer: 1, BitRate: 192, Reference: true,
		Args: []string{"joint"}},
	// Longer files for the seeks, which compare the decoder with itself: no reference.
	{Name: "long-44k-vbr", Sound: "bursts", Rate: 44100, Channels: 2, Version: 1, Layer: 3, Gapless: true,
		Args: []string{"-c:a", "libmp3lame", "-q:a", "7"}},
	{Name: "long-22k-mono", Sound: "sweep", Rate: 22050, Channels: 1, Version: 2, Layer: 3, BitRate: 32, Gapless: true,
		Args: []string{"-c:a", "libmp3lame", "-b:a", "32k"}},
}

// seconds is how long each file is: short ones keep the references small (a few hundred KB in all), long ones have enough
// MP3 frames for a seek that decodes 16 of them first.
func seconds(f File) float64 {
	switch {
	case strings.HasPrefix(f.Name, "long-"):
		return 3
	case f.Rate >= 44100:
		return 0.15
	default:
		return 0.25
	}
}

func run(ctx context.Context, dir string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.NewErr(tagGenFFmpegMissing, err)
	}
	tmp, err := os.MkdirTemp("", "gentestdata-mp3-")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "the temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	list := make([]File, len(files))
	for i, f := range files {
		frames := int(math.Round(seconds(f) * float64(f.Rate)))
		out := filepath.Join(dir, f.Name+".mp3")
		if f.Layer == 1 {
			data, n := makeLayer1(f.Rate, len(f.Args) > 0, frames)
			f.Frames, f.Args = n, nil
			if err := os.WriteFile(out, data, 0o644); err != nil {
				return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", out)
			}
		} else {
			f.Frames = frames
			wav := filepath.Join(tmp, f.Name+".wav")
			if err := os.WriteFile(wav, makeWAV(sound(f.Sound, f.Rate, f.Channels, frames), f.Rate, f.Channels), 0o644); err != nil {
				return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", wav)
			}
			args := append([]string{"-hide_banner", "-loglevel", "error", "-y", "-i", wav}, f.Args...)
			args = append(args, "-fflags", "+bitexact", "-map_metadata", "-1", out)
			if msg, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
				return errors.NewErr(tagGenEncodeFailed, err).SetMetadata("file", out, "output", string(msg))
			}
			if f.Intensity {
				data, err := os.ReadFile(out)
				if err != nil {
					return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", out)
				}
				setIntensity(data)
				if err := os.WriteFile(out, data, 0o644); err != nil {
					return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", out)
				}
			}
		}
		if f.Reference {
			ref := filepath.Join(dir, f.Name+".s24")
			decoder := []string{"", "mp1float", "mp2float", "mp3float"}[f.Layer]
			args := []string{"-hide_banner", "-loglevel", "error", "-y", "-c:a", decoder, "-i", out, "-f", "s24le", "-c:a", "pcm_s24le", ref}
			if msg, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
				return errors.NewErr(tagGenEncodeFailed, err).SetMetadata("file", ref, "output", string(msg))
			}
		}
		list[i] = f
	}
	data, err := json.MarshalIndent(list, "", "\t")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "files.json")
	}
	if err := os.WriteFile(filepath.Join(dir, "files.json"), append(data, '\n'), 0o644); err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "files.json")
	}
	return nil
}

// sound makes the interleaved samples of a sound.
func sound(kind string, rate, channels, frames int) []float64 {
	out := make([]float64, frames*channels)
	seed := uint32(1)
	noise := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(int32(seed)) / (1 << 31)
	}
	r := float64(rate)
	for i := 0; i < frames; i++ {
		t := float64(i) / r
		for c := 0; c < channels; c++ {
			var v float64
			switch kind {
			case "sine":
				v = 0.3 * math.Sin(2*math.Pi*440*float64(c+2)/2*t)
			case "sweep":
				// From 40 Hz to 0.45 of the rate, exponentially, the second channel a quarter turn after the first.
				f0, f1, d := 40.0, 0.45*r, float64(frames)/r
				k := math.Log(f1 / f0)
				phase := 2 * math.Pi * f0 * d / k * (math.Exp(k*t/d) - 1)
				v = 0.35 * math.Sin(phase+float64(c)*math.Pi/2)
			case "noise":
				v = 0.25 * noise()
			case "bursts":
				// A low tone and, every 60 ms, a burst of noise that decays in 5 ms: the encoder's short blocks.
				since := math.Mod(t, 0.06)
				v = 0.15*math.Sin(2*math.Pi*220*float64(c+1)*t) + 0.4*noise()*math.Exp(-since/0.005)
			case "silence":
			}
			out[i*channels+c] = v
		}
	}
	return out
}

// makeLayer1 writes frames of MPEG-1 Layer I at 192 kbit/s, stereo or joint stereo (with the bound at sub-band 8), with the
// bit allocations, scale factors and samples of a fixed sequence in the first 8 sub-bands, for at least frames frames of
// samples, and returns them with the number of frames of samples they hold.
func makeLayer1(rate int, joint bool, frames int) ([]byte, int) {
	rateIndex := map[int]byte{44100: 0, 48000: 1, 32000: 2}[rate]
	size := 384 * 192 * 125 / rate &^ 3
	mode, bound := byte(0), 32
	if joint {
		mode, bound = 0x50, 8 // joint stereo, mode extension 1: the bound at sub-band 8
	}
	seed := uint32(7)
	next := func(n uint32) uint32 {
		seed = seed*1664525 + 1013904223
		return (seed >> 8) % n
	}
	var out []byte
	count := (frames + 383) / 384
	for range count {
		frame := make([]byte, size)
		frame[0], frame[1], frame[2], frame[3] = 0xFF, 0xFF, 6<<4|rateIndex<<2, mode
		w := bitWriter{buf: frame, pos: 32}
		var alloc [2][32]int
		for sb := range 32 {
			for ch := range 2 {
				if ch == 1 && sb >= bound {
					alloc[1][sb] = alloc[0][sb]
					continue
				}
				code := 0
				if sb < 8 {
					code = 1 + int(next(4)) // 2 to 5 bits a sample
				}
				alloc[ch][sb] = code
				w.put(uint32(code), 4)
			}
		}
		for sb := range 32 {
			for ch := range 2 {
				if alloc[ch][sb] != 0 {
					w.put(12+next(29), 6)
				}
			}
		}
		for range 12 {
			for sb := range 32 {
				for ch := range 2 {
					if alloc[ch][sb] == 0 || (ch == 1 && sb >= bound) {
						continue
					}
					bits := alloc[ch][sb] + 1
					w.put(next(1<<uint(bits)-1), bits)
				}
			}
		}
		out = append(out, frame...)
	}
	return out, count * 384
}

// setIntensity sets the intensity stereo bit of the mode extension in each header of a file of Layer III, after its ID3v2 tag.
func setIntensity(data []byte) {
	p := 0
	if len(data) > 10 && string(data[:3]) == "ID3" {
		p = 10 + (int(data[6]&0x7F)<<21 | int(data[7]&0x7F)<<14 | int(data[8]&0x7F)<<7 | int(data[9]&0x7F))
	}
	kbps := [2][15]int{
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},     // MPEG-2 and 2.5
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}, // MPEG-1
	}
	for p+4 <= len(data) && data[p] == 0xFF && data[p+1]&0xE0 == 0xE0 {
		h := data[p:]
		mpeg1 := h[1]&0x08 != 0
		rate := [3]int{44100, 48000, 32000}[h[2]>>2&3]
		samples := 1152
		if !mpeg1 {
			rate /= 2
			samples = 576
			if h[1]&0x10 == 0 {
				rate /= 2
			}
		}
		br := kbps[map[bool]int{false: 0, true: 1}[mpeg1]][h[2]>>4]
		size := samples/8*br*1000/rate + int(h[2]>>1&1)
		if h[3]>>6 == 1 { // joint stereo
			h[3] |= 0x10
		}
		p += size
	}
}

// bitWriter writes bits into buf, most significant first, from bit pos.
type bitWriter struct {
	buf []byte
	pos int
}

func (w *bitWriter) put(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		if v>>uint(i)&1 != 0 {
			w.buf[w.pos>>3] |= 0x80 >> uint(w.pos&7)
		}
		w.pos++
	}
}

// makeWAV makes a WAV file of 16-bit samples.
func makeWAV(samples []float64, rate, channels int) []byte {
	data := make([]byte, 44+2*len(samples))
	copy(data[0:], "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+2*len(samples)))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], uint16(channels))
	binary.LittleEndian.PutUint32(data[24:], uint32(rate))
	binary.LittleEndian.PutUint32(data[28:], uint32(rate*channels*2))
	binary.LittleEndian.PutUint16(data[32:], uint16(channels*2))
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(2*len(samples)))
	for i, v := range samples {
		binary.LittleEndian.PutUint16(data[44+2*i:], uint16(int16(math.Round(v*32767))))
	}
	return data
}

const (
	tagGenFFmpegMissing = "MP3GenFFmpegMissing"
	tagGenEncodeFailed  = "MP3GenEncodeFailed"
	tagGenWriteFailed   = "MP3GenWriteFailed"
)
