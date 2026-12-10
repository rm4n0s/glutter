// Command gen writes the test videos of package videotest (step 84.2, SPEC §34.5): two seconds at 30 frames a second, in which
// each frame is fake.VideoFrame of its number (a color from the number and the number's 8 bits as squares in the top quarter,
// large enough to survive the compression), and the sound is a sine of 440 Hz at half of full scale, 48 kHz stereo; all made from
// numbers (public domain, CC0 1.0). Each size (320x240 and 1920x1080) is encoded by ffmpeg as H.264 in MP4 (libx264, AAC), VP9 in
// WebM (libvpx-vp9, Opus) and AV1 in WebM (libsvtav1, Opus), with a key frame every second. With -mpeg2 it also writes the
// 320x240 video as MPEG-2 in MP4 without sound (mpeg2video, step 84.4), a codec that the Android emulator cannot decode. Run it with
// the directory of package videotest as its argument; go generate ./video does, with -mpeg2.
//
// It fails with VideoGenFFmpegMissing when there is no ffmpeg on the PATH.
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/fake"
)

func main() {
	mpeg2 := flag.Bool("mpeg2", false, "also write the 320x240 video as MPEG-2 in MP4")
	flag.Parse()
	dir := "."
	if flag.NArg() > 0 {
		dir = flag.Arg(0)
	}
	if err := run(context.Background(), dir, *mpeg2); err != nil {
		slog.Error("the test videos were not made", "err", err)
		os.Exit(1)
	}
}

// The videos, as package videotest says them.
const (
	fps       = 30
	frames    = 60
	toneHz    = 440.0
	amplitude = 0.5
	rate      = 48000
	channels  = 2
)

// sizes are the sizes of the frames.
var sizes = [][2]int{{320, 240}, {1920, 1080}}

// encoders are the codecs, the containers and the options of ffmpeg that make them.
var encoders = []struct {
	codec, ext string
	args       []string
}{
	{"h264", "mp4", []string{"-c:v", "libx264", "-preset", "slow", "-crf", "23", "-pix_fmt", "yuv420p", "-profile:v", "high",
		"-c:a", "aac", "-b:a", "64k", "-movflags", "+faststart"}},
	{"vp9", "webm", []string{"-c:v", "libvpx-vp9", "-crf", "36", "-b:v", "0", "-row-mt", "1", "-pix_fmt", "yuv420p",
		"-c:a", "libopus", "-b:a", "48k"}},
	{"av1", "webm", []string{"-c:v", "libsvtav1", "-crf", "40", "-preset", "8", "-pix_fmt", "yuv420p",
		"-c:a", "libopus", "-b:a", "48k"}},
}

// mpeg2Encoder makes the video of a codec that the Android emulator has no decoder for.
var mpeg2Encoder = []string{"-c:v", "mpeg2video", "-q:v", "4", "-pix_fmt", "yuv420p", "-an", "-movflags", "+faststart"}

func run(ctx context.Context, dir string, mpeg2 bool) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.NewErr(tagVideoGenFFmpegMissing, err)
	}
	tmp, err := os.MkdirTemp("", "videotest-gen-")
	if err != nil {
		return errors.NewErr(tagVideoGenWriteFailed, err).SetMetadata("file", "the temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	wav := filepath.Join(tmp, "sine440.wav")
	if err := os.WriteFile(wav, makeWAV(), 0o644); err != nil {
		return errors.NewErr(tagVideoGenWriteFailed, err).SetMetadata("file", wav)
	}
	for _, size := range sizes {
		w, h := size[0], size[1]
		raw := filepath.Join(tmp, fmt.Sprintf("count-%dx%d.rgba", w, h))
		if err := writeFrames(raw, w, h); err != nil {
			return err
		}
		all := encoders
		if mpeg2 && w == 320 {
			all = append(all[:len(all):len(all)], struct {
				codec, ext string
				args       []string
			}{"mpeg2", "mp4", mpeg2Encoder})
		}
		for _, e := range all {
			out := filepath.Join(dir, fmt.Sprintf("count-%dx%d-%s.%s", w, h, e.codec, e.ext))
			args := []string{"-hide_banner", "-loglevel", "error", "-y",
				"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", w, h), "-r", fmt.Sprint(fps), "-i", raw,
				"-i", wav, "-g", fmt.Sprint(fps), "-shortest"}
			args = append(args, e.args...)
			args = append(args, "-fflags", "+bitexact", "-map_metadata", "-1", out)
			if msg, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
				return errors.NewErr(tagVideoGenEncodeFailed, err).SetMetadata("file", out, "output", string(msg))
			}
		}
	}
	return nil
}

// writeFrames writes the frames as raw RGBA, one after another.
func writeFrames(path string, w, h int) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return errors.NewErr(tagVideoGenWriteFailed, err).SetMetadata("file", path)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = errors.NewErr(tagVideoGenWriteFailed, cerr).SetMetadata("file", path)
		}
	}()
	for n := range frames {
		if _, err := f.Write(fake.VideoFrame(n, w, h).Pixels()); err != nil {
			return errors.NewErr(tagVideoGenWriteFailed, err).SetMetadata("file", path)
		}
	}
	return nil
}

// makeWAV makes the sound as a WAV file of 16-bit samples, two seconds long.
func makeWAV() []byte {
	n := rate * frames / fps
	data := make([]byte, 0, 44+n*channels*2)
	le := binary.LittleEndian
	data = append(data, "RIFF"...)
	data = le.AppendUint32(data, uint32(36+n*channels*2))
	data = append(data, "WAVEfmt "...)
	data = le.AppendUint32(data, 16)
	data = le.AppendUint16(data, 1)
	data = le.AppendUint16(data, channels)
	data = le.AppendUint32(data, rate)
	data = le.AppendUint32(data, rate*channels*2)
	data = le.AppendUint16(data, channels*2)
	data = le.AppendUint16(data, 16)
	data = append(data, "data"...)
	data = le.AppendUint32(data, uint32(n*channels*2))
	for i := range n {
		v := int16(math.Round(amplitude * 32767 * math.Sin(2*math.Pi*toneHz*float64(i)/rate)))
		for range channels {
			data = le.AppendUint16(data, uint16(v))
		}
	}
	return data
}

// The tags of the errors of the generator.
const (
	tagVideoGenFFmpegMissing = "VideoGenFFmpegMissing"
	tagVideoGenWriteFailed   = "VideoGenWriteFailed"
	tagVideoGenEncodeFailed  = "VideoGenEncodeFailed"
)
