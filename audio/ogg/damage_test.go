package ogg

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
)

// pageStarts are the offsets of the pages of a file.
func pageStarts(t *testing.T, data []byte) []int {
	t.Helper()
	out := pageStartsOf(data)
	if len(out) == 0 {
		t.Fatal("no page")
	}
	return out
}

// pageStartsOf are the offsets of the pages of a file of whole pages.
func pageStartsOf(data []byte) []int {
	var out []int
	for p := 0; p+pageHeaderSize <= len(data) && string(data[p:p+4]) == "OggS"; {
		out = append(out, p)
		n := int(data[p+26])
		size := pageHeaderSize + n
		for _, s := range data[p+pageHeaderSize : p+pageHeaderSize+n] {
			size += int(s)
		}
		p += size
	}
	return out
}

func TestAPageWithABadCRCIsSkipped(t *testing.T) {
	data := readFile(t, "long-44k.ogg")
	whole := decodeOK(t, data)
	starts := pageStarts(t, data)
	// A byte of the body of a page in the middle changed: its CRC is wrong, the page is skipped, and the packet it ends or
	// begins is lost; the file decodes on after it.
	damaged := slices.Clone(data)
	p := starts[len(starts)/2]
	damaged[p+pageHeaderSize+int(damaged[p+26])+10] ^= 0xFF
	a := decodeOK(t, damaged)
	// The page held the packets of about a second (a page holds up to 64 KB, and this file has 8 KB a second).
	pageFrames := granuleOf(data, starts[len(starts)/2+1]) - granuleOf(data, p)
	if lost := int64(whole.Frames() - a.Frames()); lost <= 0 || lost > pageFrames+2048 {
		t.Errorf("%d frames lost with a bad page that held %d", lost, pageFrames)
	}
	// After it the decoder is back in step: the end of the file is that of the file.
	end := 4096 * 2
	if !slices.Equal(a.Samples[len(a.Samples)-end:], whole.Samples[len(whole.Samples)-end:]) {
		t.Error("the samples at the end differ after a bad page")
	}
	// The samples before the page are those of the file.
	n := whole.Frames() / 4
	if !slices.Equal(a.Samples[:n*2], whole.Samples[:n*2]) {
		t.Error("the samples before the bad page differ")
	}
}

func granuleOf(data []byte, page int) int64 {
	return int64(binary.LittleEndian.Uint64(data[page+6:]))
}

// withSerial gives the pages of a file another serial number.
func withSerial(data []byte, serial uint32) []byte {
	out := slices.Clone(data)
	for _, p := range pageStartsOf(out) {
		binary.LittleEndian.PutUint32(out[p+14:], serial)
	}
	fixCRCs(out)
	return out
}

func TestDecodeSkipsBytesThatAreNotPages(t *testing.T) {
	data := readFile(t, "q3-22k-mono.ogg")
	want := decodeOK(t, data)
	junk := append(make([]byte, 100), []byte("OggS not a page OggS\x00\x00")...)
	got := decodeOK(t, append(slices.Clone(junk), data...))
	if !slices.Equal(got.Samples, want.Samples) {
		t.Errorf("%d frames after the junk, want %d", got.Frames(), want.Frames())
	}
}

func TestAPageOfAnotherStreamIsSkipped(t *testing.T) {
	// The pages of an Opus file put among those of a Vorbis file, as in a file of two logical streams.
	vorbis := readFile(t, "q3-22k-mono.ogg")
	opus := withSerial(readFile(t, "opus-6k-mono-speech.ogg"), 0x6f707573)
	vs, os := pageStarts(t, vorbis), pageStarts(t, opus)
	var mixed []byte
	// The first pages of both streams, then the rest of each in turn.
	mixed = append(mixed, vorbis[:vs[1]]...)
	mixed = append(mixed, opus[:os[1]]...)
	mixed = append(mixed, vorbis[vs[1]:]...)
	mixed = append(mixed, opus[os[1]:]...)
	want := decodeOK(t, vorbis)
	got := decodeOK(t, mixed)
	if !slices.Equal(got.Samples, want.Samples) {
		t.Errorf("%d frames from a file of two streams, want the %d of its Vorbis stream", got.Frames(), want.Frames())
	}
}

// checkDamaged decodes a damaged file, which must give an error of this package or samples, never panic; and goes through a
// decoder with seeks.
func checkDamaged(t testing.TB, data []byte) *Audio {
	a, err := DecodeBytes(data)
	if err != nil {
		appErr, ok := errors.FromError(err)
		if !ok || (appErr.Tag != TagInvalid && appErr.Tag != TagCodecUnsupported) {
			t.Fatalf("a damaged file failed with %v, want %s", err, TagInvalid)
		}
		return nil
	}
	dec, err := NewDecoder(context.Background(), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode read the file and NewDecoder failed: %v", err)
	}
	buf := make([]float32, 4096*dec.Format().Channels)
	for _, frame := range []int64{int64(a.Frames()) / 2, 1, 0} {
		err := dec.SeekFrame(frame)
		if appErr, ok := errors.FromError(err); err != nil && (!ok || appErr.Tag != TagSeekOutOfRange) {
			t.Fatalf("seek to %d of %d: %v", frame, a.Frames(), err)
		}
		if _, err := dec.Read(buf); err != nil && !errors.Is(err, io.EOF) {
			if appErr, ok := errors.FromError(err); !ok || appErr.Tag != TagFormatChanged {
				t.Fatal(err)
			}
		}
	}
	return a
}

func TestAFileThatEndsEarlyGivesTheSamplesBeforeTheEnd(t *testing.T) {
	for _, f := range soundFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".ogg")
			whole := decodeOK(t, data)
			for i := 1; i <= 12; i++ {
				cut := len(data) * i / 13
				a := checkDamaged(t, data[:cut])
				if a == nil {
					continue
				}
				// The last page is not there to say where the samples end, so the last frame may be longer.
				ch := whole.Format.Channels
				n := min(len(a.Samples), len(whole.Samples))
				n -= n % ch
				if !slices.Equal(a.Samples[:n], whole.Samples[:n]) {
					t.Errorf("cut at %d of %d bytes: %d frames that are not the start of the file's %d", cut, len(data), a.Frames(), whole.Frames())
				}
			}
		})
	}
}

func TestADamagedFileNeverPanics(t *testing.T) {
	for _, f := range soundFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".ogg")
			seed := uint32(len(data))
			for i := 0; i < 40; i++ {
				damaged := slices.Clone(data)
				seed = seed*1664525 + 1013904223
				at := int(seed>>8) % len(data)
				for k := at; k < min(len(data), at+1+i%8); k++ {
					seed = seed*1664525 + 1013904223
					damaged[k] = byte(seed >> 24)
				}
				// Half of them with the CRC of the damaged page made right again, so that the damage reaches the decoder.
				if i%2 == 0 {
					fixCRCs(damaged)
				}
				checkDamaged(t, damaged)
			}
		})
	}
}

// fixCRCs sets the CRC of each page that can be found.
func fixCRCs(data []byte) {
	for p := 0; p+pageHeaderSize <= len(data); p++ {
		if string(data[p:p+4]) != "OggS" {
			continue
		}
		n := int(data[p+26])
		if p+pageHeaderSize+n > len(data) {
			return
		}
		size := pageHeaderSize + n
		for _, s := range data[p+pageHeaderSize : p+pageHeaderSize+n] {
			size += int(s)
		}
		if p+size > len(data) {
			return
		}
		binary.LittleEndian.PutUint32(data[p+22:], 0)
		binary.LittleEndian.PutUint32(data[p+22:], crcUpdate(0, data[p:p+size]))
		p += size - 1
	}
}

func FuzzDecode(f *testing.F) {
	for _, file := range loadFiles(f) {
		data := readFile(f, file.Name+".ogg")
		if len(data) > 64<<10 {
			continue
		}
		f.Add(data)
		f.Add(data[:len(data)/3])
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		fixCRCs(data)
		checkDamaged(t, data)
	})
}
