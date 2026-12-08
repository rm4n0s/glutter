package mp3

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/rm4n0s/errors"
)

const tagReaderBroke = "ReaderBroke"

// brokenFile is a file whose reads fail from an offset to another, whose seeks fail from a number of them on (or a seek to the
// end), whose Close fails, and which can end a context when it is read to its end.
type brokenFile struct {
	*bytes.Reader
	readsFrom, readsTo int64
	seeksOK, seeks     int
	noSeekToEnd        bool
	cancelAtEOF        context.CancelFunc
}

func (b *brokenFile) Read(p []byte) (int, error) {
	pos, _ := b.Reader.Seek(0, io.SeekCurrent)
	if pos >= b.readsFrom && pos < b.readsTo {
		return 0, errors.New(tagReaderBroke, "the reader broke")
	}
	if pos < b.readsFrom && int64(len(p)) > b.readsFrom-pos {
		p = p[:b.readsFrom-pos]
	}
	n, err := b.Reader.Read(p)
	if errors.Is(err, io.EOF) && b.cancelAtEOF != nil {
		b.cancelAtEOF()
	}
	return n, err
}

func (b *brokenFile) Seek(off int64, whence int) (int64, error) {
	if whence == io.SeekEnd && b.noSeekToEnd {
		return 0, errors.New(tagReaderBroke, "no seek to the end")
	}
	if b.seeks++; b.seeks > b.seeksOK {
		return 0, errors.New(tagReaderBroke, "the seek broke")
	}
	return b.Reader.Seek(off, whence)
}

func (b *brokenFile) Close() error { return errors.New(tagReaderBroke, "the close broke") }

func broken(data []byte) *brokenFile {
	return &brokenFile{Reader: bytes.NewReader(data), readsFrom: 1 << 40, readsTo: 1 << 40, seeksOK: 1 << 30}
}

// decodeBytesWork is the work of a case that decodes bytes.
func decodeBytesWork(data []byte) func(t *testing.T) error {
	return func(*testing.T) error { _, err := DecodeBytes(data); return err }
}

func TestErrorsHaveTheirRoutes(t *testing.T) {
	good := readFile(t, "cbr128-44k-joint.mp3")
	long := bytes.Repeat(readFile(t, "layer2-44k-stereo.mp3"), 20)
	infoOnly := splitFrames(t, good)[0]
	unknown := readFile(t, "layer2-22k-mono.mp3")
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name   string
		do     func(t *testing.T) error
		route  string
		reason string
	}{
		{"a file too short", decodeBytesWork([]byte("\xff\xfb\x90")),
			"DecodeBytes->decode->newStream.MP3Invalid", "fewer than 10 bytes"},
		{"no frame", decodeBytesWork(make([]byte, 5000)),
			"DecodeBytes->decode->newStream.MP3Invalid", "no frame was found"},
		{"no samples", decodeBytesWork(infoOnly),
			"DecodeBytes->decode.MP3Invalid", "no frame of samples"},
		{"Decode's reader fails", func(t *testing.T) error {
			f := broken(good)
			f.readsFrom = 100
			_, err := Decode(t.Context(), f)
			return err
		}, "Decode.MP3ReadFailed", ""},
		{"Decode's context ends before the read", func(t *testing.T) error {
			_, err := Decode(canceled, bytes.NewReader(good))
			return err
		}, "Decode.MP3ReadFailed", ""},
		{"Decode's context ends while the frames are decoded", func(t *testing.T) error {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f := broken(good)
			f.cancelAtEOF = cancel
			_, err := Decode(ctx, f)
			return err
		}, "Decode->decode.MP3ReadFailed", ""},
		{"NewDecoder's context ends", func(t *testing.T) error {
			_, err := NewDecoder(canceled, bytes.NewReader(good))
			return err
		}, "NewDecoder->newStream->stream.trailingTags->stream.readAt->stream.readFull.MP3ReadFailed", ""},
		{"no seek to the end", func(t *testing.T) error {
			f := broken(good)
			f.noSeekToEnd = true
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->newStream->stream.trailingTags.MP3ReadFailed", ""},
		{"a seek of the tags fails", func(t *testing.T) error {
			f := broken(good)
			f.seeksOK = 1
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->newStream->stream.trailingTags->stream.readAt->stream.seekTo.MP3ReadFailed", ""},
		{"the read of the first frames fails", func(t *testing.T) error {
			f := broken(good)
			f.readsFrom, f.readsTo = 200, int64(len(good)-200) // the tags at the end are read
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->newStream->stream.decodeNextFrame->stream.fill->stream.readClamped->stream.readFull.MP3ReadFailed", ""},
		{"a read of the frames fails", func(t *testing.T) error {
			f := broken(long)
			f.readsFrom, f.readsTo = 70000, int64(len(long)-200)
			dec, err := NewDecoder(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			_, err = dec.Read(make([]float32, 1<<20))
			return err
		}, "Decoder.Read->stream.read->stream.decodeNextFrame->stream.fill->stream.readClamped->stream.readFull.MP3ReadFailed", ""},
		{"the seek of SeekFrame fails", func(t *testing.T) error {
			f := broken(good)
			dec, err := NewDecoder(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			f.seeksOK = f.seeks
			return dec.SeekFrame(0)
		}, "Decoder.SeekFrame->stream.seekFrame->stream.seekToStart->stream.restart->stream.seekTo.MP3ReadFailed", ""},
		{"a seek before the start", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(good))
			if err != nil {
				t.Fatal(err)
			}
			return dec.SeekFrame(-1)
		}, "Decoder.SeekFrame.MP3SeekOutOfRange", ""},
		{"a seek past the frames of the header", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(good))
			if err != nil {
				t.Fatal(err)
			}
			return dec.SeekFrame(dec.Frames() + 1)
		}, "Decoder.SeekFrame.MP3SeekOutOfRange", ""},
		{"a seek past the end of a file of no known length", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(unknown))
			if err != nil {
				t.Fatal(err)
			}
			return dec.SeekFrame(1 << 40)
		}, "Decoder.SeekFrame.MP3SeekOutOfRange", ""},
		{"a close that fails", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), broken(good))
			if err != nil {
				t.Fatal(err)
			}
			return dec.Close()
		}, "Decoder.Close.MP3CloseFailed", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.do(t)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if tt.reason != "" && appErr.Metadata["reason"] != tt.reason {
				t.Errorf("reason %v, want %q", appErr.Metadata["reason"], tt.reason)
			}
		})
	}
	// A reader that is not an io.Closer closes with no error, and a context that ends is the cause of the error.
	dec, err := NewDecoder(t.Context(), bytes.NewReader(good))
	if err != nil || dec.Close() != nil {
		t.Errorf("close of a bytes.Reader: %v", err)
	}
	if _, err := Decode(canceled, bytes.NewReader(good)); !errors.Is(err, context.Canceled) {
		t.Errorf("Decode with a context that ended: %v, want its cause context.Canceled", err)
	}
}
