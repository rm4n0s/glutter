package wav

import (
	"context"
	"io"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
)

// Decoder reads the samples of a WAV file as they are asked for, so that a long file plays without being held whole in memory
// (audio.Device.Play). It reads the file of the subset of Decode.
//
// Flutter: no counterpart
type Decoder struct {
	format audio.Format
	f      *format
	// src is the file; start is the offset of its first frame, frames the number of its frames, pos the next frame to read.
	src           io.ReadSeeker
	start, frames int64
	pos           int64
	// raw holds the bytes of a Read, kept between calls.
	raw []byte
}

var _ audio.Decoder = (*Decoder)(nil)

// NewDecoder reads the header of a WAV file from r, up to its samples, which Read then reads as they are asked for. The data chunk
// is taken to the end of the file when it says it is longer (a file written to a pipe says 0 or 0xFFFFFFFF). It fails as Decode
// does, with WAVInvalid and WAVReadFailed (also when ctx ends while the header is read). Close closes r when it is an io.Closer, so
// a decoder given to audio.Device.Play closes its file when the stream is done with it.
//
// Flutter: no counterpart
func NewDecoder(ctx context.Context, r io.ReadSeeker) (*Decoder, error) {
	f, size, err := readHeader(&ctxReader{ctx, r})
	if err != nil {
		return nil, err
	}
	start, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the start of the data chunk")
	}
	end, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the end of the file")
	}
	if _, err := r.Seek(start, io.SeekStart); err != nil {
		return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the start of the data chunk")
	}
	bytes := end - start
	if size != 0 && size != 0xFFFFFFFF {
		bytes = min(bytes, size)
	}
	frames := bytes / int64(f.block)
	if frames == 0 {
		return nil, errors.New(TagInvalid, "the data chunk holds no frame", "bytes", bytes)
	}
	return &Decoder{format: audio.Format{Rate: f.rate, Channels: f.channels}, f: f, src: r, start: start, frames: frames}, nil
}

// Format returns the rate and the channels of the file.
//
// Flutter: no counterpart
func (d *Decoder) Format() audio.Format { return d.format }

// Frames returns the number of frames of the file.
//
// Flutter: no counterpart
func (d *Decoder) Frames() int64 { return d.frames }

// BitsPerSample is the size of the samples in the file.
//
// Flutter: no counterpart
func (d *Decoder) BitsPerSample() int { return d.f.bits }

// Float says that the samples of the file are IEEE float.
//
// Flutter: no counterpart
func (d *Decoder) Float() bool { return d.f.float }

// Read reads the next frames into out, as audio.Decoder says: at most len(out)/Channels, and io.EOF after the last one. It fails
// with WAVReadFailed when the reader fails or the file is shorter than it was when the decoder was made.
//
// Flutter: no counterpart
func (d *Decoder) Read(out []float32) (int, error) {
	n := min(int64(len(out)/d.f.channels), d.frames-d.pos)
	if n <= 0 {
		return 0, io.EOF
	}
	size := int(n) * d.f.block
	if cap(d.raw) < size {
		d.raw = make([]byte, size)
	}
	raw := d.raw[:size]
	if _, err := io.ReadFull(d.src, raw); err != nil {
		return 0, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the samples", "frame", d.pos)
	}
	d.f.convert(out[:int(n)*d.f.channels], raw)
	d.pos += n
	if d.pos == d.frames {
		return int(n), io.EOF
	}
	return int(n), nil
}

// SeekFrame makes the next Read begin at a frame, from 0 to Frames. It fails with WAVSeekOutOfRange for a frame outside them and
// with WAVReadFailed when the reader cannot seek.
//
// Flutter: no counterpart
func (d *Decoder) SeekFrame(frame int64) error {
	if frame < 0 || frame > d.frames {
		return errors.New(TagSeekOutOfRange, "the frame is not in the file", "frame", frame, "frames", d.frames)
	}
	if _, err := d.src.Seek(d.start+frame*int64(d.f.block), io.SeekStart); err != nil {
		return errors.NewErr(TagReadFailed, err).SetMetadata("while", "a seek", "frame", frame)
	}
	d.pos = frame
	return nil
}

// Close closes the reader of the decoder when it is an io.Closer. It fails with WAVCloseFailed when that fails.
//
// Flutter: no counterpart
func (d *Decoder) Close() error {
	c, ok := d.src.(io.Closer)
	if !ok {
		return nil
	}
	if err := c.Close(); err != nil {
		return errors.NewErr(TagCloseFailed, err)
	}
	return nil
}

// The tags of the errors of Decoder.
const (
	// TagSeekOutOfRange is the tag of the error of a Decoder.SeekFrame to a frame that is not in the file.
	//
	// Flutter: no counterpart
	TagSeekOutOfRange = "WAVSeekOutOfRange"
	// TagCloseFailed is the tag of the error of a Decoder whose reader failed to close.
	//
	// Flutter: no counterpart
	TagCloseFailed = "WAVCloseFailed"
)
