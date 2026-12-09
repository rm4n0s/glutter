// Command gen writes the files of package codecplay: a sine of 440 Hz at half of full scale, three seconds of 48 kHz stereo made
// from numbers (public domain, CC0 1.0), encoded by ffmpeg with LAME at 192 kbit/s (sine440.mp3), with libvorbis at quality 5
// (sine440.ogg) and with libopus at 128 kbit/s into an Ogg file (sine440.opus, step 82.4). Run it from internal/codecplay (go
// generate does): go run ./internal/gen .
//
// Each file is made by
//
//	ffmpeg -hide_banner -loglevel error -y -i sine440.wav <encoder options> -fflags +bitexact -map_metadata -1 <file>
//
// It fails with CodecPlayGenFFmpegMissing when there is no ffmpeg on the PATH.
package main

import (
	"context"
	"encoding/binary"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/rm4n0s/errors"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := run(context.Background(), dir); err != nil {
		slog.Error("the files of internal/codecplay were not made", "err", err)
		os.Exit(1)
	}
}

// The sound, as package codecplay says it.
const (
	toneHz    = 440.0
	amplitude = 0.5
	rate      = 48000
	channels  = 2
	seconds   = 3
)

// encoders are the files and the options of ffmpeg that make them.
var encoders = []struct {
	file string
	args []string
}{
	{"sine440.mp3", []string{"-c:a", "libmp3lame", "-b:a", "192k"}},
	{"sine440.ogg", []string{"-c:a", "libvorbis", "-q:a", "5"}},
	{"sine440.opus", []string{"-c:a", "libopus", "-b:a", "128k"}},
}

func run(ctx context.Context, dir string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.NewErr(tagGenFFmpegMissing, err)
	}
	tmp, err := os.MkdirTemp("", "codecplay-gen-")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "the temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	wav := filepath.Join(tmp, "sine440.wav")
	if err := os.WriteFile(wav, makeWAV(), 0o644); err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", wav)
	}
	for _, e := range encoders {
		out := filepath.Join(dir, e.file)
		args := append([]string{"-hide_banner", "-loglevel", "error", "-y", "-i", wav}, e.args...)
		args = append(args, "-fflags", "+bitexact", "-map_metadata", "-1", out)
		if msg, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
			return errors.NewErr(tagGenEncodeFailed, err).SetMetadata("file", out, "output", string(msg))
		}
	}
	return nil
}

// makeWAV makes the sound as a WAV file of 16-bit samples.
func makeWAV() []byte {
	frames := rate * seconds
	n := frames * channels
	data := make([]byte, 44+2*n)
	copy(data[0:], "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+2*n))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], channels)
	binary.LittleEndian.PutUint32(data[24:], rate)
	binary.LittleEndian.PutUint32(data[28:], rate*channels*2)
	binary.LittleEndian.PutUint16(data[32:], channels*2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(2*n))
	for i := 0; i < frames; i++ {
		v := int16(math.Round(amplitude * 32767 * math.Sin(2*math.Pi*toneHz*float64(i)/rate)))
		for c := 0; c < channels; c++ {
			binary.LittleEndian.PutUint16(data[44+2*(i*channels+c):], uint16(v))
		}
	}
	return data
}

const (
	tagGenFFmpegMissing = "CodecPlayGenFFmpegMissing"
	tagGenEncodeFailed  = "CodecPlayGenEncodeFailed"
	tagGenWriteFailed   = "CodecPlayGenWriteFailed"
)
