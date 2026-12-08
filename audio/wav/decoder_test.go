package wav

import (
	"bytes"
	"context"
	"io"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
)

// readDecoder reads a decoder to its end in pieces of a number of frames.
func readDecoder(t *testing.T, dec *Decoder, piece int) []float32 {
	t.Helper()
	ch := dec.Format().Channels
	var out []float32
	buf := make([]float32, piece*ch)
	for {
		n, err := dec.Read(buf)
		out = append(out, buf[:n*ch]...)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Fatal("Read gave no frames and no error")
		}
	}
}

func TestDecoderSeeksToTheFrameAskedFor(t *testing.T) {
	data := pcm16(100, -100, 200, -200, 300, -300, 400, -400, 500, -500)
	whole, err := DecodeBytes(file{tag: 1, channels: 2, rate: 8000, bits: 16, before: chunk("LIST", []byte("INFOabc")), data: data}.bytes())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		frame int64
	}{
		{"the start", 0},
		{"the middle", 2},
		{"the last frame", 4},
		{"the end", 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec, err := NewDecoder(context.Background(), bytes.NewReader(file{tag: 1, channels: 2, rate: 8000, bits: 16, before: chunk("LIST", []byte("INFOabc")), data: data}.bytes()))
			if err != nil {
				t.Fatal(err)
			}
			readDecoder(t, dec, 3) // to the end, so the seek goes back
			if err := dec.SeekFrame(tt.frame); err != nil {
				t.Fatal(err)
			}
			if got, want := readDecoder(t, dec, 2), whole.Samples[tt.frame*2:]; !slices.Equal(got, want) {
				t.Errorf("after a seek to %d: %v, want %v", tt.frame, got, want)
			}
		})
	}
}

// brokenFile is a file whose reads fail past an offset, whose seeks fail from a number of them on, and whose Close fails.
type brokenFile struct {
	*bytes.Reader
	readsFrom int64
	seeks     int
	seeksOK   int
}

func (b *brokenFile) Read(p []byte) (int, error) {
	if pos, _ := b.Reader.Seek(0, io.SeekCurrent); pos >= b.readsFrom {
		return 0, errors.New(tagReaderBroke, "the reader broke")
	}
	return b.Reader.Read(p)
}

func (b *brokenFile) Seek(off int64, whence int) (int64, error) {
	if b.seeks++; b.seeks > b.seeksOK {
		return 0, errors.New(tagReaderBroke, "the seek broke")
	}
	return b.Reader.Seek(off, whence)
}

func (b *brokenFile) Close() error { return errors.New(tagReaderBroke, "the close broke") }

func TestDecoderErrorsHaveTheirRoutes(t *testing.T) {
	good := file{tag: 1, channels: 1, rate: 8000, bits: 16, data: pcm16(1, 2, 3, 4)}.bytes()
	head := int64(len(good) - 8)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name  string
		ctx   context.Context
		file  *brokenFile
		do    func(dec *Decoder) error
		route string
	}{
		{"not a WAV file", context.Background(), &brokenFile{Reader: bytes.NewReader([]byte("OggS0000WAVE")), readsFrom: 99, seeksOK: 9}, nil,
			"NewDecoder->readHeader.WAVInvalid"},
		{"no frame", context.Background(), &brokenFile{Reader: bytes.NewReader(file{tag: 1, channels: 2, rate: 8000, bits: 16, data: []byte{1, 2}}.bytes()), readsFrom: 99, seeksOK: 9}, nil,
			"NewDecoder.WAVInvalid"},
		{"the context ended", canceled, &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99, seeksOK: 9}, nil,
			"NewDecoder->readHeader.WAVReadFailed"},
		{"the first seek", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99}, nil,
			"NewDecoder.WAVReadFailed"},
		{"the seek to the end", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99, seeksOK: 1}, nil,
			"NewDecoder.WAVReadFailed"},
		{"the seek back", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99, seeksOK: 2}, nil,
			"NewDecoder.WAVReadFailed"},
		{"a read of the samples", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: head, seeksOK: 9},
			func(dec *Decoder) error { _, err := dec.Read(make([]float32, 4)); return err }, "Decoder.Read.WAVReadFailed"},
		{"a seek out of the file", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99, seeksOK: 9},
			func(dec *Decoder) error { return dec.SeekFrame(5) }, "Decoder.SeekFrame.WAVSeekOutOfRange"},
		{"a seek before the start", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99, seeksOK: 9},
			func(dec *Decoder) error { return dec.SeekFrame(-1) }, "Decoder.SeekFrame.WAVSeekOutOfRange"},
		{"a seek that fails", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99, seeksOK: 3},
			func(dec *Decoder) error { return dec.SeekFrame(1) }, "Decoder.SeekFrame.WAVReadFailed"},
		{"a close that fails", context.Background(), &brokenFile{Reader: bytes.NewReader(good), readsFrom: 99, seeksOK: 9},
			func(dec *Decoder) error { return dec.Close() }, "Decoder.Close.WAVCloseFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec, err := NewDecoder(tt.ctx, tt.file)
			if tt.do != nil {
				if err != nil {
					t.Fatal(err)
				}
				err = tt.do(dec)
			}
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
	// A reader that is not an io.Closer closes with no error.
	dec, err := NewDecoder(context.Background(), bytes.NewReader(good))
	if err != nil || dec.Close() != nil {
		t.Errorf("close of a bytes.Reader: %v", err)
	}
}
