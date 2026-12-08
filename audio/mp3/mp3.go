// Package mp3 reads MP3 files (SPEC §28.3): MPEG-1, MPEG-2 and MPEG-2.5 audio of Layers I, II and III, mono or stereo (joint,
// intensity and mid-side), at every bit rate and in the free format, with the samples out as float32 from -1 to 1, ready for
// audio.Stream.Put, or read as they play through audio.Device.Play. It skips an ID3v2 tag at the start and ID3v1, APE and
// Lyrics3v2 tags at the end, finds the frames by their sync words, and reads the Xing or Info header of the first frame with
// LAME's delay and padding, so that a file that LAME (or ffmpeg with it) made gives exactly the samples that were encoded. The
// CRC of a frame is not checked. A file that lies (a frame past the end, a header that changes the rate) ends where it can no
// longer be read; it never makes this package panic.
//
// It is plain Go ported from dr_mp3.h of dr_libs (public domain or MIT-0, third_party/dr_libs/LICENSE), which is based on
// minimp3; each ported file says what it takes and how it is changed. Flutter has no audio.
//
// Flutter: no counterpart
package mp3

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
)

// Version is the version of MPEG of a file.
//
// Flutter: no counterpart
type Version int

const (
	// VersionUnspecified is no version: the zero value.
	//
	// Flutter: no counterpart
	VersionUnspecified Version = iota
	// Version1 is MPEG-1 (ISO/IEC 11172-3): 32, 44.1 and 48 kHz.
	//
	// Flutter: no counterpart
	Version1
	// Version2 is MPEG-2 (ISO/IEC 13818-3): 16, 22.05 and 24 kHz.
	//
	// Flutter: no counterpart
	Version2
	// Version25 is MPEG-2.5, an extension of MPEG-2 to 8, 11.025 and 12 kHz.
	//
	// Flutter: no counterpart
	Version25
)

// String names the version as MPEG does.
//
// Flutter: no counterpart
func (v Version) String() string {
	switch v {
	case Version1:
		return "MPEG-1"
	case Version2:
		return "MPEG-2"
	case Version25:
		return "MPEG-2.5"
	}
	return "unspecified"
}

// Audio is a decoded MP3 file.
//
// Flutter: no counterpart
type Audio struct {
	// Format is the sample rate and the number of channels.
	Format audio.Format
	// Samples are the interleaved samples from about -1 to 1 (a loud file can go a little past them), a whole number of frames.
	Samples []float32
	// Version and Layer are those of the first frame.
	Version Version
	Layer   int
	// BitRate is in kbit/s: the average that the Xing header of a file gives, else the rate of the first frame (0 for a file
	// in the free format).
	BitRate int
}

// Frames is the number of frames of the file.
//
// Flutter: no counterpart
func (a *Audio) Frames() int { return len(a.Samples) / a.Format.Channels }

// Duration is how long the file plays at its own rate.
//
// Flutter: no counterpart
func (a *Audio) Duration() time.Duration { return a.Format.Duration(a.Frames()) }

// Decode reads a whole MP3 file from r. It fails with MP3Invalid when r holds no MP3 frame or no samples (with a reason), and
// with MP3ReadFailed when r fails or ctx ends.
//
// Flutter: no counterpart
func Decode(ctx context.Context, r io.Reader) (*Audio, error) {
	data, err := io.ReadAll(&ctxReader{ctx, r})
	if err != nil {
		return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the file")
	}
	return decode(ctx, data)
}

// DecodeBytes reads a whole MP3 file from data, as Decode does.
//
// Flutter: no counterpart
func DecodeBytes(data []byte) (*Audio, error) {
	return decode(context.Background(), data)
}

// decode decodes a file held in memory, through the same reads as a Decoder, so that both give the same samples; ctx is
// looked at between the frames.
func decode(ctx context.Context, data []byte) (*Audio, error) {
	s, err := newStream(context.Background(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var samples []float32
	if n := s.frames(); n > 0 {
		// The header can lie: it only sets where the samples begin.
		samples = make([]float32, 0, min(n, int64(len(data))*16, 1<<24)*int64(s.channels))
	}
	buf := make([]float32, 1152*4*s.channels)
	for {
		if err := ctx.Err(); err != nil {
			return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the frames")
		}
		want := len(buf) / s.channels
		n, err := s.read(buf, want)
		if err != nil {
			return nil, err
		}
		samples = append(samples, buf[:n*s.channels]...)
		if n < want {
			break
		}
	}
	if len(samples) == 0 {
		return nil, errors.New(TagInvalid, "the file has no samples", "reason", "no frame of samples", "frames", s.outFrames)
	}
	return &Audio{
		Format:  audio.Format{Rate: s.rate, Channels: s.channels},
		Samples: samples,
		Version: s.version,
		Layer:   s.layer,
		BitRate: s.bitrate,
	}, nil
}

// Decoder reads the samples of an MP3 file as they are asked for, so that a long file plays without being held whole in memory
// (audio.Device.Play).
//
// Flutter: no counterpart
type Decoder struct {
	s *stream
}

var _ audio.Decoder = (*Decoder)(nil)

// NewDecoder reads the start of an MP3 file from r: the tags, the first frame and its Xing or Info header, and then the frames
// as Read asks for them. It fails as Decode does, with MP3Invalid and MP3ReadFailed (also when ctx ends while the start is
// read). Close closes r when it is an io.Closer, so a decoder given to audio.Device.Play closes its file when the stream is done
// with it.
//
// Flutter: no counterpart
func NewDecoder(ctx context.Context, r io.ReadSeeker) (*Decoder, error) {
	s, err := newStream(ctx, r)
	if err != nil {
		return nil, err
	}
	return &Decoder{s: s}, nil
}

// Format returns the rate and the channels of the file.
//
// Flutter: no counterpart
func (d *Decoder) Format() audio.Format { return audio.Format{Rate: d.s.rate, Channels: d.s.channels} }

// Frames returns the number of frames of the file, which its Xing or Info header gives, or -1 when it has none.
//
// Flutter: no counterpart
func (d *Decoder) Frames() int64 { return d.s.frames() }

// Version returns the version of MPEG of the file.
//
// Flutter: no counterpart
func (d *Decoder) Version() Version { return d.s.version }

// Layer returns the layer of the file: 1, 2 or 3.
//
// Flutter: no counterpart
func (d *Decoder) Layer() int { return d.s.layer }

// BitRate returns the bit rate of the file in kbit/s, as Audio.BitRate.
//
// Flutter: no counterpart
func (d *Decoder) BitRate() int { return d.s.bitrate }

// Read reads the next frames into out, as audio.Decoder says: at most len(out)/Channels, and io.EOF with the last ones. It fails
// with MP3ReadFailed when the reader fails, after the frames it read.
//
// Flutter: no counterpart
func (d *Decoder) Read(out []float32) (int, error) {
	want := len(out) / d.s.channels
	if want == 0 {
		return 0, nil
	}
	n, err := d.s.read(out, want)
	if err != nil {
		return n, err
	}
	if n < want {
		return n, io.EOF
	}
	return n, nil
}

// SeekFrame makes the next Read begin at a frame, from 0 to Frames (any frame not before 0 when Frames is -1). A frame before
// the one read last costs a decoding of the 16 MP3 frames before it, as dr_mp3 does, so that the samples are those of a read from
// the start. It fails with MP3SeekOutOfRange for a frame outside the file (Read then begins at the end) and with MP3ReadFailed
// when the reader fails.
//
// Flutter: no counterpart
func (d *Decoder) SeekFrame(frame int64) error {
	n := d.s.frames()
	if frame < 0 || (n >= 0 && frame > n) {
		return errors.New(TagSeekOutOfRange, "the frame is not in the file", "frame", frame, "frames", n)
	}
	got, err := d.s.seekFrame(frame)
	if err != nil {
		return err
	}
	if got < frame {
		return errors.New(TagSeekOutOfRange, "the file ends before the frame", "frame", frame, "end", got)
	}
	return nil
}

// Close closes the reader of the decoder when it is an io.Closer. It fails with MP3CloseFailed when that fails.
//
// Flutter: no counterpart
func (d *Decoder) Close() error {
	c, ok := d.s.src.(io.Closer)
	if !ok {
		return nil
	}
	if err := c.Close(); err != nil {
		return errors.NewErr(TagCloseFailed, err)
	}
	return nil
}

// ctxReader stops reading when the context ends.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// The tags of the errors of this package (SPEC §28.7).
const (
	// TagInvalid is the tag of the error of a file that is not an MP3 file: no frame was found, or no frame of samples, or it
	// is shorter than a header. Its metadata "reason" says which.
	//
	// Flutter: no counterpart
	TagInvalid = "MP3Invalid"
	// TagReadFailed is the tag of the error of a reader that failed, or whose context ended, while the file was read.
	//
	// Flutter: no counterpart
	TagReadFailed = "MP3ReadFailed"
	// TagSeekOutOfRange is the tag of the error of Decoder.SeekFrame to a frame that is not in the file.
	//
	// Flutter: no counterpart
	TagSeekOutOfRange = "MP3SeekOutOfRange"
	// TagCloseFailed is the tag of the error of Decoder.Close when the reader fails to close.
	//
	// Flutter: no counterpart
	TagCloseFailed = "MP3CloseFailed"
)
