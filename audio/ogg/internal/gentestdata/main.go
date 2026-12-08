// Command gentestdata writes the test files of audio/ogg: short sounds made from numbers (sines, a sweep, noise, bursts; no
// recording of anyone), encoded by ffmpeg with libvorbis at qualities -1 to 10, 1 to 8 channels and 8 to 96 kHz, and for
// most of them the samples that ffmpeg's own Vorbis decoder gives, as 24-bit little-endian PCM (.s24), which the tests compare
// with; a chained file of two links of the same format, one whose second link has another rate, and an Opus file (the
// codec that is not read). files.json lists them. The sounds are public domain (CC0 1.0). Run it from audio/ogg (go generate
// does): go run ./internal/gentestdata testdata
//
// Each file is made by
//
//	ffmpeg -hide_banner -loglevel error -y -i <sound>.wav <encoder options> -fflags +bitexact -map_metadata -1 <name>.ogg
//
// and its samples by
//
//	ffmpeg -hide_banner -loglevel error -y -c:a vorbis -i <name>.ogg -f s24le -c:a pcm_s24le <name>.s24
//
// A chained file is two files one after the other, the serial number of each link set to one of its own. It fails with OggGenFFmpegMissing when there is no ffmpeg on the PATH.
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
		slog.Error("the test files of audio/ogg were not made", "err", err)
		os.Exit(1)
	}
}

// File is an entry of files.json.
type File struct {
	// Name is the name of the file without .ogg; Sound the sound it holds.
	Name, Sound string
	// Rate, Channels and Frames are those of the sound that was encoded.
	Rate, Channels, Frames int
	// Quality is the quality of libvorbis.
	Quality float64
	// Reference says that <name>.s24 holds the samples that ffmpeg decodes.
	Reference bool
	// Chain names the files of a chained file, which is made of them and not encoded; Codec is the codec of a file of
	// another codec.
	Chain []string `json:",omitempty"`
	Codec string   `json:",omitempty"`
	// Tags are the fields of the comment header that the file was given.
	Tags map[string]string `json:",omitempty"`
}

var files = []File{
	{Name: "q-1-8k-mono", Sound: "sine", Rate: 8000, Channels: 1, Quality: -1, Reference: true},
	{Name: "q0-11k-stereo", Sound: "sweep", Rate: 11025, Channels: 2, Quality: 0, Reference: true},
	{Name: "q3-22k-mono", Sound: "bursts", Rate: 22050, Channels: 1, Quality: 3, Reference: true},
	{Name: "q3-44k-stereo", Sound: "bursts", Rate: 44100, Channels: 2, Quality: 3, Reference: true,
		Tags: map[string]string{"TITLE": "Bursts", "ARTIST": "Glutter", "LOOPSTART": "1000", "LOOPLENGTH": "4000"}},
	{Name: "q6-48k-stereo", Sound: "sweep", Rate: 48000, Channels: 2, Quality: 6, Reference: true},
	{Name: "q10-44k-noise", Sound: "noise", Rate: 44100, Channels: 2, Quality: 10, Reference: true},
	{Name: "q4-96k-stereo", Sound: "sweep", Rate: 96000, Channels: 2, Quality: 4, Reference: true},
	{Name: "q2-22k-3ch", Sound: "sine", Rate: 22050, Channels: 3, Quality: 2, Reference: true},
	{Name: "q2-22k-quad", Sound: "sine", Rate: 22050, Channels: 4, Quality: 2, Reference: true},
	{Name: "q2-22k-5ch", Sound: "sine", Rate: 22050, Channels: 5, Quality: 2, Reference: true},
	{Name: "q2-22k-5.1", Sound: "sine", Rate: 22050, Channels: 6, Quality: 2, Reference: true},
	{Name: "q2-22k-6.1", Sound: "sine", Rate: 22050, Channels: 7, Quality: 2, Reference: true},
	{Name: "q2-22k-7.1", Sound: "sine", Rate: 22050, Channels: 8, Quality: 2, Reference: true},
	{Name: "silence-44k", Sound: "silence", Rate: 44100, Channels: 2, Quality: 3},
	// A longer file for the seeks, which compare the decoder with itself: more than the 64 KB under which a seek reads page
	// by page, so that the bisection runs, and more than the 128 KB that the reader of the pages holds, so that it seeks.
	{Name: "long-44k", Sound: "bursts", Rate: 44100, Channels: 2, Quality: 0},
	{Name: "chain-same", Chain: []string{"q-1-8k-mono", "q-1-8k-mono"}, Rate: 8000, Channels: 1},
	{Name: "chain-other", Chain: []string{"q3-22k-mono", "q-1-8k-mono"}, Rate: 22050, Channels: 1},
	{Name: "opus", Sound: "sine", Rate: 48000, Channels: 1, Codec: "Opus"},
}

// seconds is how long each file is.
func seconds(f File) float64 {
	switch {
	case strings.HasPrefix(f.Name, "long-"):
		return 40
	case f.Channels > 2:
		return 0.12
	case f.Rate >= 44100:
		return 0.15
	default:
		return 0.25
	}
}

// layouts are the channel layouts of ffmpeg for the channels of Vorbis (§4.3.9 of the specification).
var layouts = map[int]string{1: "mono", 2: "stereo", 3: "3.0", 4: "quad", 5: "5.0(side)", 6: "5.1", 7: "6.1", 8: "7.1"}

func run(ctx context.Context, dir string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.NewErr(tagGenFFmpegMissing, err)
	}
	tmp, err := os.MkdirTemp("", "gentestdata-ogg-")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "the temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	list := make([]File, len(files))
	for i, f := range files {
		out := filepath.Join(dir, f.Name+".ogg")
		if len(f.Chain) > 0 {
			var data []byte
			for _, name := range f.Chain {
				part, err := os.ReadFile(filepath.Join(dir, name+".ogg"))
				if err != nil {
					return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", name)
				}
				// RFC 3533 asks for a serial number of its own for each link of a chained file.
				data = append(data, withSerial(part, uint32(0x676c7574+len(data)))...)
			}
			if err := os.WriteFile(out, data, 0o644); err != nil {
				return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", out)
			}
			list[i] = f
			continue
		}
		frames := int(math.Round(seconds(f) * float64(f.Rate)))
		f.Frames = frames
		wav := filepath.Join(tmp, f.Name+".wav")
		if err := os.WriteFile(wav, makeWAV(sound(f.Sound, f.Rate, f.Channels, frames), f.Rate, f.Channels), 0o644); err != nil {
			return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", wav)
		}
		args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", wav, "-af", "channelmap=channel_layout=" + layouts[f.Channels]}
		if f.Codec == "Opus" {
			args = append(args, "-c:a", "libopus", "-b:a", "32k")
		} else {
			args = append(args, "-c:a", "libvorbis", "-q:a", trimFloat(f.Quality))
		}
		args = append(args, "-fflags", "+bitexact", "-map_metadata", "-1")
		for _, k := range sortedKeys(f.Tags) {
			args = append(args, "-metadata", k+"="+f.Tags[k])
		}
		args = append(args, out)
		if msg, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
			return errors.NewErr(tagGenEncodeFailed, err).SetMetadata("file", out, "output", string(msg))
		}
		if f.Reference {
			ref := filepath.Join(dir, f.Name+".s24")
			args := []string{"-hide_banner", "-loglevel", "error", "-y", "-c:a", "vorbis", "-i", out, "-f", "s24le", "-c:a", "pcm_s24le", ref}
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

func trimFloat(q float64) string {
	return strings.TrimSuffix(strings.TrimRight(strings.TrimRight(fmtFloat(q), "0"), "."), ".")
}

func fmtFloat(q float64) string {
	b, _ := json.Marshal(q)
	return string(b)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := range keys {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

// sound makes the interleaved samples of a sound; each channel has a tone of its own, so that a channel in the wrong place
// shows.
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
				v = 0.3 * math.Sin(2*math.Pi*220*float64(c+2)/2*t)
			case "sweep":
				f0, f1, d := 40.0, 0.45*r, float64(frames)/r
				k := math.Log(f1 / f0)
				phase := 2 * math.Pi * f0 * d / k * (math.Exp(k*t/d) - 1)
				v = 0.35 * math.Sin(phase+float64(c)*math.Pi/2)
			case "noise":
				v = 0.25 * noise()
			case "bursts":
				since := math.Mod(t, 0.06)
				v = 0.15*math.Sin(2*math.Pi*220*float64(c+1)*t) + 0.4*noise()*math.Exp(-since/0.005)
			case "silence":
			}
			out[i*channels+c] = v
		}
	}
	return out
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

// withSerial returns the pages of an Ogg file with another serial number, and their CRCs made again.
func withSerial(data []byte, serial uint32) []byte {
	out := append([]byte(nil), data...)
	for p := 0; p+27 <= len(out); {
		n := int(out[p+26])
		size := 27 + n
		for _, s := range out[p+27 : p+27+n] {
			size += int(s)
		}
		binary.LittleEndian.PutUint32(out[p+14:], serial)
		binary.LittleEndian.PutUint32(out[p+22:], 0)
		binary.LittleEndian.PutUint32(out[p+22:], crc(out[p:p+size]))
		p += size
	}
	return out
}

// crc is the CRC of an Ogg page (RFC 3533: the polynomial 0x04c11db7, with no reflection and no final XOR).
func crc(b []byte) uint32 {
	var c uint32
	for _, x := range b {
		c ^= uint32(x) << 24
		for range 8 {
			if c&0x80000000 != 0 {
				c = c<<1 ^ 0x04c11db7
			} else {
				c <<= 1
			}
		}
	}
	return c
}

const (
	tagGenFFmpegMissing = "OggGenFFmpegMissing"
	tagGenEncodeFailed  = "OggGenEncodeFailed"
	tagGenWriteFailed   = "OggGenWriteFailed"
)
