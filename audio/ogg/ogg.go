// Package ogg reads Ogg Vorbis and Ogg Opus files (SPEC §28.3): the Ogg pages (RFC 3533) with their CRC checked, the first
// logical stream that is Vorbis or Opus, and the audio in it, 1 to 8 channels, turned into SDL's channel order, with the samples
// out as float32 from -1 to 1, ready for audio.Stream.Put, or read as they play through audio.Device.Play. An Opus stream (RFC
// 7845) is always at 48 kHz, its pre-skip dropped, its end trimmed and its output gain applied. The comment header's fields
// (TITLE, ARTIST, and LOOPSTART and LOOPLENGTH, which games use for the loop of a music) are in the tags. A chained file goes on
// across links of the same codec and format; a link of another codec or format ends it. A file that lies ends where it can no
// longer be read; it never makes this package panic.
//
// The Vorbis decoder is plain Go ported from stb_vorbis.c of stb (public domain or MIT, third_party/stb/LICENSE), and the Opus
// decoder (audio/internal/opus) from libopus (BSD-3-Clause, third_party/opus/LICENSE); the Ogg layer is Glutter's. Each ported
// file says what it takes and how it is changed. Flutter has no audio.
//
// Flutter: no counterpart
package ogg

import (
	"bytes"
	"context"
	"io"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
)

// Tags are the fields of the comment header of a Vorbis or Opus stream: for each name in upper case, its values in the order of
// the file.
//
// Flutter: no counterpart
type Tags map[string][]string

// Get returns the first value of a field, whose name is matched without case, or "".
//
// Flutter: no counterpart
func (t Tags) Get(name string) string {
	if v := t[strings.ToUpper(name)]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func (t Tags) add(name, value string) {
	name = strings.ToUpper(name)
	t[name] = append(t[name], value)
}

// Audio is a decoded Ogg Vorbis or Ogg Opus file.
//
// Flutter: no counterpart
type Audio struct {
	// Format is the sample rate (48 kHz for Opus) and the number of channels (6 for a Vorbis file, or an Opus file of mapping
	// family 1, of 3 or 5 channels, which become 5.1).
	Format audio.Format
	// Samples are the interleaved samples from -1 to 1 in SDL's channel order, a whole number of frames.
	Samples []float32
	// Vendor is the encoder that the comment header names, and Tags its fields.
	Vendor string
	Tags   Tags
	// BitRate is the nominal bit rate of the identification header in kbit/s (0 when it gives none, as Opus never does).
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

// Decode reads a whole Ogg Vorbis or Ogg Opus file from r. It fails with OggInvalid when r is not one (with a reason), with
// OggCodecUnsupported when its streams are of another codec (FLAC, Speex; the metadata "codec" names it) or its Opus stream has
// a channel mapping that this package does not read, and with OggReadFailed when r fails or ctx ends. A link of a chained file of
// another codec or format ends the samples.
//
// Flutter: no counterpart
func Decode(ctx context.Context, r io.Reader) (*Audio, error) {
	data, err := io.ReadAll(&ctxReader{ctx, r})
	if err != nil {
		return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the file")
	}
	return decode(ctx, data)
}

// DecodeBytes reads a whole Ogg Vorbis or Ogg Opus file from data, as Decode does.
//
// Flutter: no counterpart
func DecodeBytes(data []byte) (*Audio, error) {
	return decode(context.Background(), data)
}

// decode decodes a file held in memory through the same code as a Decoder; ctx is looked at between the packets.
func decode(ctx context.Context, data []byte) (*Audio, error) {
	s, err := newStream(context.Background(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	info := s.info()
	ch := info.format.Channels
	var samples []float32
	buf := make([]float32, 4096*ch)
	for {
		if err := ctx.Err(); err != nil {
			return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the packets")
		}
		n, err := s.read(buf, 4096)
		if err != nil {
			return nil, err
		}
		samples = append(samples, buf[:n*ch]...)
		if n < 4096 {
			break
		}
	}
	if len(samples) == 0 {
		return nil, errors.New(TagInvalid, "the file has no samples", "reason", "no audio packet gives samples")
	}
	return &Audio{Format: info.format, Samples: samples, Vendor: info.vendor, Tags: info.tags, BitRate: info.bitRate}, nil
}

// Decoder reads the samples of an Ogg Vorbis or Ogg Opus file as they are asked for, so that a long file plays without being
// held whole in memory (audio.Device.Play).
//
// Flutter: no counterpart
type Decoder struct {
	s      codecStream
	frames int64
	info   streamInfo
}

var _ audio.Decoder = (*Decoder)(nil)

// NewDecoder reads the start of an Ogg Vorbis or Ogg Opus file from r (its headers and its first packets) and the granule
// position of its last page, with a seek to the end, for Frames. It fails as Decode does (also when ctx ends while the start is read).
// Close closes r when it is an io.Closer.
//
// Flutter: no counterpart
func NewDecoder(ctx context.Context, r io.ReadSeeker) (*Decoder, error) {
	s, err := newStream(ctx, r)
	if err != nil {
		return nil, err
	}
	frames, err := s.frames()
	if err != nil {
		return nil, err
	}
	return &Decoder{s: s, frames: frames, info: s.info()}, nil
}

// Format returns the rate and the channels of the file (48 kHz for Opus; 6 channels for a file of 3 or 5, as Audio.Format).
//
// Flutter: no counterpart
func (d *Decoder) Format() audio.Format { return d.info.format }

// Frames returns the number of frames of the file, from the granule position of its last page, or -1 when it has none or
// the file is chained.
//
// Flutter: no counterpart
func (d *Decoder) Frames() int64 { return d.frames }

// Tags returns the fields of the comment header.
//
// Flutter: no counterpart
func (d *Decoder) Tags() Tags { return d.info.tags }

// Vendor returns the encoder that the comment header names.
//
// Flutter: no counterpart
func (d *Decoder) Vendor() string { return d.info.vendor }

// BitRate returns the nominal bit rate of the file in kbit/s, as Audio.BitRate.
//
// Flutter: no counterpart
func (d *Decoder) BitRate() int { return d.info.bitRate }

// Read reads the next frames into out, as audio.Decoder says: at most len(out)/Channels, and io.EOF with the last ones. It
// fails with OggReadFailed when the reader fails, and with OggFormatChanged after the last frame before a link of a chained
// file of another codec or format.
//
// Flutter: no counterpart
func (d *Decoder) Read(out []float32) (int, error) {
	want := len(out) / d.info.format.Channels
	if want == 0 {
		return 0, nil
	}
	n, err := d.s.read(out, want)
	if err != nil {
		return n, err
	}
	if n < want {
		if changed := d.s.changed(); changed != nil {
			return n, changed
		}
		return n, io.EOF
	}
	return n, nil
}

// SeekFrame makes the next Read begin at a frame, from 0 to Frames (any frame not before 0 when Frames is -1). It searches the
// pages by bisection on their granule positions, as stb_vorbis does, and decodes from there (an Opus stream from 80 ms before
// the frame, as RFC 7845 asks); a file of no known length is read from the start. It fails with OggSeekOutOfRange for a frame outside the file (Read then begins at the end) and with
// OggReadFailed when the reader fails.
//
// Flutter: no counterpart
func (d *Decoder) SeekFrame(frame int64) error {
	if frame < 0 || (d.frames >= 0 && frame > d.frames) {
		return errors.New(TagSeekOutOfRange, "the frame is not in the file", "frame", frame, "frames", d.frames)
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

// Close closes the reader of the decoder when it is an io.Closer. It fails with OggCloseFailed when that fails.
//
// Flutter: no counterpart
func (d *Decoder) Close() error {
	c, ok := d.s.source().(io.Closer)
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

// ctxReadSeeker is a ctxReader that seeks.
type ctxReadSeeker struct {
	ctx context.Context
	r   io.ReadSeeker
}

func (c *ctxReadSeeker) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func (c *ctxReadSeeker) Seek(off int64, whence int) (int64, error) { return c.r.Seek(off, whence) }

// The tags of the errors of this package (SPEC §28.7).
const (
	// TagInvalid is the tag of the error of a file that is not an Ogg Vorbis or Ogg Opus file this package reads: no Vorbis or
	// Opus stream, a header that is not valid, no samples. Its metadata "reason" says which.
	//
	// Flutter: no counterpart
	TagInvalid = "OggInvalid"
	// TagReadFailed is the tag of the error of a reader that failed, or whose context ended, while the file was read.
	//
	// Flutter: no counterpart
	TagReadFailed = "OggReadFailed"
	// TagCodecUnsupported is the tag of the error of an Ogg file with no Vorbis or Opus stream whose streams are of another
	// codec, of a Vorbis stream with floor 0, or of an Opus stream of a channel mapping family other than 0, 1 and 255, of more
	// than 8 channels, or of a version other than 0.x. Its metadata "codec" names it (FLAC, Speex, Opus channel mapping family 2).
	//
	// Flutter: no counterpart
	TagCodecUnsupported = "OggCodecUnsupported"
	// TagFormatChanged is the tag of the error of Decoder.Read at a link of a chained file whose codec, rate or channels are not
	// those of the links before (the metadata "codec" names another codec).
	//
	// Flutter: no counterpart
	TagFormatChanged = "OggFormatChanged"
	// TagSeekOutOfRange is the tag of the error of Decoder.SeekFrame to a frame that is not in the file.
	//
	// Flutter: no counterpart
	TagSeekOutOfRange = "OggSeekOutOfRange"
	// TagCloseFailed is the tag of the error of Decoder.Close when the reader fails to close.
	//
	// Flutter: no counterpart
	TagCloseFailed = "OggCloseFailed"
)
