package ogg

import (
	"bytes"
	"context"
	"io"
	"slices"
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

// changed returns a file with a byte of a header changed: at off from where marker is found, set to value; the CRCs are made
// right again, so that the header reaches the decoder.
func changed(t *testing.T, data []byte, marker string, off int, value byte) []byte {
	t.Helper()
	at := bytes.Index(data, []byte(marker))
	if at < 0 {
		t.Fatalf("no %q in the file", marker)
	}
	out := slices.Clone(data)
	out[at+off] = value
	fixCRCs(out)
	return out
}

func TestErrorsHaveTheirRoutes(t *testing.T) {
	good := readFile(t, "q3-22k-mono.ogg")
	long := readFile(t, "long-44k.ogg")
	starts := pageStarts(t, good)
	// The headers end on a page of their own (libvorbis puts the first audio packet on a new page).
	headersOnly := good[:starts[2]]
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	const ident, comments, setup = "\x01vorbis", "\x03vorbis", "\x05vorbis"
	parse := "DecodeBytes->decode->newStream->stream.readHeaders->parseIdentification.OggInvalid"
	tests := []struct {
		name   string
		do     func(t *testing.T) error
		route  string
		reason string
	}{
		{"no page", decodeBytesWork(make([]byte, 5000)),
			"DecodeBytes->decode->newStream.OggInvalid", "no logical stream starts with a Vorbis or Opus header"},
		{"a FLAC file", decodeBytesWork(readFile(t, "flac.ogg")),
			"DecodeBytes->decode->newStream.OggCodecUnsupported", ""},
		{"the headers cut", decodeBytesWork(good[:starts[1]]),
			"DecodeBytes->decode->newStream->stream.readHeaders.OggInvalid", "the file ends in the Vorbis headers"},
		{"a version other than 0", func(t *testing.T) error { _, err := DecodeBytes(changed(t, good, ident, 7, 1)); return err },
			parse, "the Vorbis version is not 0"},
		{"no channel", func(t *testing.T) error { _, err := DecodeBytes(changed(t, good, ident, 11, 0)); return err },
			parse, "the identification header has no channel"},
		{"9 channels", func(t *testing.T) error { _, err := DecodeBytes(changed(t, good, ident, 11, 9)); return err },
			parse, "too many channels"},
		{"a rate of 0", func(t *testing.T) error {
			data := changed(t, good, ident, 12, 0)
			data = changed(t, data, ident, 13, 0)
			_, err := DecodeBytes(data)
			return err
		}, parse, "the rate is not from 1 to 768000"},
		{"block sizes of 2^15", func(t *testing.T) error { _, err := DecodeBytes(changed(t, good, ident, 28, 0xff)); return err },
			parse, "the block sizes are not from 256 to 8192"},
		{"no framing bit", func(t *testing.T) error { _, err := DecodeBytes(changed(t, good, ident, 29, 0)); return err },
			parse, "the identification header has no framing bit"},
		{"a vendor longer than the comment header", func(t *testing.T) error {
			_, err := DecodeBytes(changed(t, good, comments, 10, 0x7f))
			return err
		}, "DecodeBytes->decode->newStream->stream.readHeaders->parseComments.OggInvalid", "the vendor goes past the comment header"},
		{"a codebook without its sync pattern", func(t *testing.T) error {
			_, err := DecodeBytes(changed(t, good, setup, 8, 'X'))
			return err
		}, "DecodeBytes->decode->newStream->stream.readHeaders->newVorbis->vorbis.readSetup.OggInvalid", "no codebook sync pattern"},
		{"no samples", decodeBytesWork(headersOnly),
			"DecodeBytes->decode.OggInvalid", "no audio packet gives samples"},
		{"Decode's reader fails", func(t *testing.T) error {
			f := broken(good)
			f.readsFrom = 100
			_, err := Decode(t.Context(), f)
			return err
		}, "Decode.OggReadFailed", ""},
		{"Decode's context ends before the read", func(t *testing.T) error {
			_, err := Decode(canceled, bytes.NewReader(good))
			return err
		}, "Decode.OggReadFailed", ""},
		{"Decode's context ends while the packets are decoded", func(t *testing.T) error {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f := broken(good)
			f.cancelAtEOF = cancel
			_, err := Decode(ctx, f)
			return err
		}, "Decode->decode.OggReadFailed", ""},
		{"NewDecoder's context ends", func(t *testing.T) error {
			_, err := NewDecoder(canceled, bytes.NewReader(good))
			return err
		}, "NewDecoder->newStream->pageReader.next->pageReader.fill.OggReadFailed", ""},
		{"no seek to the end", func(t *testing.T) error {
			f := broken(good)
			f.noSeekToEnd = true
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->stream.frames->findLastPage.OggReadFailed", ""},
		{"the seek to the last pages fails", func(t *testing.T) error {
			f := broken(good)
			f.seeksOK = 1
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->stream.frames->findLastPage->pageReader.seek.OggReadFailed", ""},
		{"the seek back from the last pages fails", func(t *testing.T) error {
			f := broken(good)
			f.seeksOK = 2
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->stream.frames->pageReader.resync.OggReadFailed", ""},
		{"a read of the packets fails", func(t *testing.T) error {
			f := broken(long)
			f.readsFrom, f.readsTo = 200000, int64(len(long)-70000) // the last pages are read for Frames
			dec, err := NewDecoder(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			_, err = readAll(t, dec, 1<<16)
			return err
		}, "Decoder.Read->stream.read->stream.decodeNext->packetReader.next->pageReader.next->pageReader.fill.OggReadFailed", ""},
		{"the seek of SeekFrame fails", func(t *testing.T) error {
			f := broken(long)
			dec, err := NewDecoder(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			f.seeksOK = f.seeks
			return dec.SeekFrame(dec.Frames() / 2)
		}, "Decoder.SeekFrame->stream.seekFrame->stream.bisect->findPage->pageReader.seek.OggReadFailed", ""},
		{"a link of another format", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "chain-other.ogg")))
			if err != nil {
				t.Fatal(err)
			}
			_, err = dec.Read(make([]float32, 1<<20))
			return err
		}, "Decoder.Read->stream.read->stream.decodeNext->stream.nextLink->stream.readHeaders.OggFormatChanged", ""},
		{"a seek before the start", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(good))
			if err != nil {
				t.Fatal(err)
			}
			return dec.SeekFrame(-1)
		}, "Decoder.SeekFrame.OggSeekOutOfRange", ""},
		{"a seek past the end", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(good))
			if err != nil {
				t.Fatal(err)
			}
			return dec.SeekFrame(dec.Frames() + 1)
		}, "Decoder.SeekFrame.OggSeekOutOfRange", ""},
		{"a seek past the end of a chained file", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "chain-same.ogg")))
			if err != nil {
				t.Fatal(err)
			}
			return dec.SeekFrame(1 << 40)
		}, "Decoder.SeekFrame.OggSeekOutOfRange", ""},
		{"a close that fails", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), broken(good))
			if err != nil {
				t.Fatal(err)
			}
			return dec.Close()
		}, "Decoder.Close.OggCloseFailed", ""},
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
