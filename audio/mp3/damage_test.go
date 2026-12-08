package mp3

import (
	"bytes"
	"io"
	"slices"
	"strconv"
	"testing"

	"github.com/rm4n0s/errors"
)

func TestTheTablesCoverAGranule(t *testing.T) {
	sum := func(row []uint8) (n, bands int) {
		for _, w := range row {
			if w == 0 {
				break
			}
			n += int(w)
			bands++
		}
		return n, bands
	}
	for i := range scfLong {
		if n, bands := sum(scfLong[i][:]); n != 576 || bands != 22 {
			t.Errorf("long bands %d: %d lines in %d bands, want 576 in 22", i, n, bands)
		}
		if n, bands := sum(scfShort[i][:]); n != 576 || bands != 39 {
			t.Errorf("short bands %d: %d lines in %d bands, want 576 in 39", i, n, bands)
		}
		if n, _ := sum(scfMixed[i][:]); n != 576 {
			t.Errorf("mixed bands %d: %d lines, want 576", i, n)
		}
	}
	for i := range scfPartitions {
		for k := 0; k < len(scfPartitions[i]); k += 4 {
			if n, _ := sum(scfPartitions[i][k : k+4]); n > 39 {
				t.Errorf("partition %d at %d has %d scale factors, more than the 39 of a channel", i, k, n)
			}
		}
	}
}

// decodeOK decodes a file that the test expects to decode.
func decodeOK(t *testing.T, data []byte) *Audio {
	t.Helper()
	a, err := DecodeBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDecodeSkipsTheTagsAtTheEnd(t *testing.T) {
	data := readFile(t, "cbr128-44k-joint.mp3")
	want := decodeOK(t, data)
	id3v1 := append([]byte("TAG"), make([]byte, 125)...)
	apeFooter := func(header bool) []byte {
		items := []byte("\x05\x00\x00\x00\x00\x00\x00\x00Title\x00Glutt")
		footer := make([]byte, 32)
		copy(footer, "APETAGEX")
		footer[8], footer[9] = 0xD0, 0x07 // version 2000
		size := len(items) + 32
		footer[12] = byte(size)
		footer[16] = 1 // one item
		var out []byte
		if header {
			h := slices.Clone(footer)
			h[23] = 0xA0 // has a header, this is it
			out = append(out, h...)
			footer[23] = 0x80
		}
		out = append(out, items...)
		return append(out, footer...)
	}
	lyrics := func() []byte {
		body := []byte("LYRICSBEGININD00002" + "10")
		size := strconv.Itoa(len(body))
		for len(size) < 6 {
			size = "0" + size
		}
		return append(body, []byte(size+"LYRICS200")...)
	}
	tests := []struct {
		name string
		tail []byte
	}{
		{"ID3v1", id3v1},
		{"APEv2 with its header", apeFooter(true)},
		{"APEv2 without its header", apeFooter(false)},
		{"Lyrics3v2", lyrics()},
		{"Lyrics3v2 before ID3v1", append(lyrics(), id3v1...)},
		{"APE before Lyrics3v2 before ID3v1", append(append(apeFooter(true), lyrics()...), id3v1...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeOK(t, append(slices.Clone(data), tt.tail...))
			if !slices.Equal(got.Samples, want.Samples) {
				t.Errorf("%d frames, want the %d of the file without the tag", got.Frames(), want.Frames())
			}
		})
	}
}

func TestDecodeFindsTheFirstFrameAfterBytesThatAreNotOne(t *testing.T) {
	junk := append(make([]byte, 100), []byte("not a frame \xff\xfb\x90 nor this \xff")...)
	for _, name := range []string{"silence-44k", "layer2-44k-stereo", "layer1-44k-stereo"} {
		t.Run(name, func(t *testing.T) {
			data := readFile(t, name+".mp3")
			want := decodeOK(t, data)
			got := decodeOK(t, append(slices.Clone(junk), data...))
			if !slices.Equal(got.Samples, want.Samples) {
				t.Errorf("%d frames after the junk, want %d", got.Frames(), want.Frames())
			}
		})
	}
}

// frames splits the frames of a file without tags at the end, after its ID3v2 tag.
func splitFrames(t *testing.T, data []byte) [][]byte {
	t.Helper()
	p := 0
	if string(data[:3]) == "ID3" {
		p = 10 + (int(data[6]&0x7F)<<21 | int(data[7]&0x7F)<<14 | int(data[8]&0x7F)<<7 | int(data[9]&0x7F))
	}
	var out [][]byte
	for p+hdrSize <= len(data) {
		h := data[p:]
		if !hdrValid(h) {
			t.Fatalf("no frame at %d", p)
		}
		n := hdrFrameBytes(h, 0) + hdrPadding(h)
		out = append(out, data[p:p+n])
		p += n
	}
	return out
}

func TestAFreeFormatFileDecodes(t *testing.T) {
	// The frames of a file of constant rate, without its Info frame, with the bit rate index 0 in every header: the free
	// format, whose frames have the same size and so are found by the next sync word.
	data := readFile(t, "cbr128-44k-joint.mp3")
	want := decodeOK(t, data)
	dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	delay := int(dec.s.delay)
	var free []byte
	for _, f := range splitFrames(t, data)[1:] {
		f = slices.Clone(f)
		f[2] &= 0x0F
		free = append(free, f...)
	}
	got := decodeOK(t, free)
	if got.BitRate != 0 || got.Layer != 3 {
		t.Errorf("bit rate %d, layer %d: want the free format (0) of Layer III", got.BitRate, got.Layer)
	}
	ch := want.Format.Channels
	if len(got.Samples) < (delay+want.Frames())*ch {
		t.Fatalf("%d frames, fewer than the %d of the file and its delay", got.Frames(), delay+want.Frames())
	}
	if !slices.Equal(got.Samples[delay*ch:(delay+want.Frames())*ch], want.Samples) {
		t.Error("the free format gives other samples than the file it was made of")
	}
}

func TestAChangeOfFormatEndsTheFile(t *testing.T) {
	// A first part of more frames than the ten that confirm the first frame, which would otherwise be taken for junk.
	one := readFile(t, "layer2-44k-stereo.mp3")
	first := slices.Concat(one, one, one)
	want := decodeOK(t, first)
	got := decodeOK(t, append(slices.Clone(first), readFile(t, "layer2-22k-mono.mp3")...))
	if got.Format != want.Format {
		t.Errorf("format %+v, want the first file's %+v", got.Format, want.Format)
	}
	// The last frame before the change is not confirmed by the one after it, so it may be lost.
	if got.Frames() > want.Frames() || got.Frames() < want.Frames()-1152 || !slices.Equal(got.Samples, want.Samples[:len(got.Samples)]) {
		t.Errorf("%d frames, want the first %d or one MP3 frame fewer", got.Frames(), want.Frames())
	}
}

// checkDamaged decodes a damaged file, which must give an MP3Invalid error or samples, never panic; and goes through a decoder
// with a seek back and forth.
func checkDamaged(t testing.TB, data []byte) *Audio {
	a, err := DecodeBytes(data)
	if err != nil {
		appErr, ok := errors.FromError(err)
		if !ok || appErr.Tag != TagInvalid {
			t.Fatalf("a damaged file failed with %v, want %s", err, TagInvalid)
		}
		return nil
	}
	dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode read the file and NewDecoder failed: %v", err)
	}
	buf := make([]float32, 4096*dec.Format().Channels)
	for _, frame := range []int64{int64(a.Frames()) / 2, 1, int64(a.Frames())} {
		if err := dec.SeekFrame(frame); err != nil {
			t.Fatalf("seek to %d of %d: %v", frame, a.Frames(), err)
		}
		if _, err := dec.Read(buf); err != nil && !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
	}
	return a
}

func TestAFileThatEndsEarlyGivesTheSamplesBeforeTheEnd(t *testing.T) {
	for _, f := range loadFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".mp3")
			whole := decodeOK(t, data)
			for i := 1; i <= 12; i++ {
				cut := len(data) * i / 13
				a := checkDamaged(t, data[:cut])
				if a == nil {
					continue
				}
				if len(a.Samples) > len(whole.Samples) || !slices.Equal(a.Samples, whole.Samples[:len(a.Samples)]) {
					t.Errorf("cut at %d of %d bytes: %d frames that are not the start of the file's %d", cut, len(data), a.Frames(), whole.Frames())
				}
			}
		})
	}
}

func TestADamagedFileNeverPanics(t *testing.T) {
	for _, f := range loadFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".mp3")
			seed := uint32(len(data))
			for i := 0; i < 40; i++ {
				damaged := slices.Clone(data)
				// A run of bytes from a fixed sequence somewhere in the file: headers, side information or samples.
				seed = seed*1664525 + 1013904223
				at := int(seed>>8) % len(data)
				for k := at; k < min(len(data), at+1+i%8); k++ {
					seed = seed*1664525 + 1013904223
					damaged[k] = byte(seed >> 24)
				}
				checkDamaged(t, damaged)
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	for _, file := range loadFiles(f) {
		data := readFile(f, file.Name+".mp3")
		f.Add(data)
		f.Add(data[:len(data)/3])
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkDamaged(t, data)
	})
}
