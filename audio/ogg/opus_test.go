package ogg

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio/internal/opus/opuscompare"
)

// opusFiles are the files of one Opus stream.
func opusFiles(t testing.TB) []testFile {
	var out []testFile
	for _, f := range loadFiles(t) {
		if len(f.Chain) == 0 && f.Codec == "Opus" {
			out = append(out, f)
		}
	}
	return out
}

// referenceS16 reads the samples of ffmpeg's libopus decoder.
func referenceS16(t testing.TB, name string) []int16 {
	t.Helper()
	data := readFile(t, name+".s16")
	out := make([]int16, len(data)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(data[2*i:]))
	}
	return out
}

// toInt16 is what ffmpeg makes of a float sample: rounded to the nearest, ties to even, and clipped.
func toInt16(x float32) int16 {
	return int16(max(min(math.RoundToEven(float64(x)*32768), 32767), -32768))
}

func TestOpusGivesTheSamplesOfLibopus(t *testing.T) {
	for _, f := range opusFiles(t) {
		if !f.Reference {
			continue
		}
		t.Run(f.Name, func(t *testing.T) {
			t.Parallel()
			a := decodeOK(t, readFile(t, f.Name+".ogg"))
			if a.Format.Rate != 48000 || a.Format.Channels != f.Channels {
				t.Errorf("format %+v, want 48000 Hz and %d channels", a.Format, f.Channels)
			}
			if a.Frames() != f.Frames {
				t.Errorf("%d frames, want the %d that were encoded", a.Frames(), f.Frames)
			}
			if a.Vendor == "" || a.BitRate != 0 {
				t.Errorf("vendor %q and bit rate %d, want a vendor and no bit rate", a.Vendor, a.BitRate)
			}
			for k, v := range f.Tags {
				if got := a.Tags.Get(k); got != v {
					t.Errorf("tag %s %q, want %q", k, got, v)
				}
			}
			ref := referenceS16(t, f.Name)
			ch := f.Channels
			if len(ref)/ch != a.Frames() {
				t.Fatalf("libopus gives %d frames, the decoder %d", len(ref)/ch, a.Frames())
			}
			// ffmpeg gives three channels in the order of 3.0 (FL FR FC) whatever the mapping family, so it swaps the last two of
			// family 255, which has no positions, and which the decoder gives in the file's order.
			refOf := []int{0, 1, 2, 3, 4, 5, 6, 7}
			if f.Family == 255 && ch == 3 {
				refOf = []int{0, 2, 1}
			}
			// opus_compare compares one or two channels: each channel is compared alone, as the mono output of a stereo
			// reference whose two channels are that channel.
			worst := 0
			for c := range ch {
				r := make([]int16, 2*a.Frames())
				out := make([]int16, a.Frames())
				for i := range out {
					rc := ref[i*ch+refOf[c]]
					r[2*i], r[2*i+1] = rc, rc
					out[i] = toInt16(a.Samples[i*ch+c])
					worst = max(worst, absInt(int(out[i])-int(r[2*i])))
				}
				q, weighted, ok := opuscompare.Compare(r, out, 1)
				if !ok || q < 0 {
					t.Errorf("channel %d fails opus_compare: quality %.1f %%, internal weighted error %f", c, q, weighted)
				}
			}
			t.Logf("the largest difference from libopus is %d in 16 bits", worst)
			if worst > 1 {
				t.Errorf("a sample is %d steps of 16 bits from libopus's, want at most 1", worst)
			}
		})
	}
}

func TestTheOpusDecoderGivesWhatDecodeGives(t *testing.T) {
	for _, f := range opusFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".ogg")
			a := decodeOK(t, data)
			for _, piece := range []int{1, 1000, 100000} {
				dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				if dec.Format() != a.Format || dec.Frames() != int64(a.Frames()) {
					t.Errorf("the decoder says %+v and %d frames, Decode %+v and %d", dec.Format(), dec.Frames(), a.Format, a.Frames())
				}
				got, err := readAll(t, dec, piece)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got, a.Samples) {
					t.Errorf("in pieces of %d frames: %d samples, not the %d of Decode", piece, len(got), len(a.Samples))
				}
			}
		})
	}
}

// alignedError is the lag from -3 to 3 frames at which got is closest to want (both of ch channels), and the energy of the
// difference at that lag over the energy of want.
func alignedError(got, want []float32, ch int) (int, float64) {
	frames := min(len(got), len(want)) / ch
	bestLag, best := 0, math.Inf(1)
	var energy float64
	for i := 3 * ch; i < (frames-3)*ch; i++ {
		energy += float64(want[i]) * float64(want[i])
	}
	for lag := -3; lag <= 3; lag++ {
		var e float64
		for i := 3; i < frames-3; i++ {
			for c := range ch {
				d := float64(got[(i+lag)*ch+c]) - float64(want[i*ch+c])
				e += d * d
			}
		}
		if e < best {
			bestLag, best = lag, e
		}
	}
	return bestLag, best / max(energy, 1e-30)
}

func TestOpusSeekFrameGivesWhatDecodeGivesFromThere(t *testing.T) {
	for _, f := range opusFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".ogg")
			a := decodeOK(t, data)
			dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			frames := a.Frames()
			ch := a.Format.Channels
			seeks := []int{frames, 0, frames / 2, frames / 2, 1, frames - 1, 3839, 3840, 3841}
			for i := 0; len(seeks) < 20; i++ {
				seeks = append(seeks, (i*7919+frames/3)%frames)
			}
			const length = 3000
			buf := make([]float32, length*ch)
			for _, s := range seeks {
				if s > frames {
					continue
				}
				if err := dec.SeekFrame(int64(s)); err != nil {
					t.Fatalf("seek to %d: %v", s, err)
				}
				n, err := dec.Read(buf)
				if err != nil && !errors.Is(err, io.EOF) {
					t.Fatal(err)
				}
				want := a.Samples[s*ch : min(len(a.Samples), (s+length)*ch)]
				if n*ch != len(want) {
					t.Fatalf("after a seek to %d: %d frames, Decode has %d", s, n, len(want)/ch)
				}
				if slices.Equal(buf[:n*ch], want) || n < 100 {
					continue
				}
				// A seek decodes from 80 ms before the frame, with a decoder that starts there: its samples converge on those of
				// a decoding from the start, but are not the same. They must be at the same place, and close.
				lag, rel := alignedError(buf[:n*ch], want, ch)
				if lag != 0 || rel > 1e-3 {
					t.Errorf("after a seek to %d: closest at a lag of %d frames, with an error of %.2g of the energy", s, lag, rel)
				}
			}
		})
	}
}

func TestAnOpusChainedFileGoesOnAcrossLinks(t *testing.T) {
	one := decodeOK(t, readFile(t, "opus-6k-mono-speech.ogg"))
	a := decodeOK(t, readFile(t, "chain-opus.ogg"))
	if want := slices.Concat(one.Samples, one.Samples); !slices.Equal(a.Samples, want) {
		t.Errorf("%d frames, want the %d of the two links", a.Frames(), len(want))
	}
	dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "chain-opus.ogg")))
	if err != nil {
		t.Fatal(err)
	}
	if dec.Frames() != -1 {
		t.Errorf("Frames of a chained file %d, want -1", dec.Frames())
	}
	got, err := readAll(t, dec, 777)
	if err != nil || !slices.Equal(got, a.Samples) {
		t.Errorf("the decoder gives %d samples (%v), Decode %d", len(got), err, len(a.Samples))
	}
	if err := dec.SeekFrame(int64(one.Frames()) + 10); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 100)
	if n, _ := dec.Read(buf); n != 100 || !slices.Equal(buf, one.Samples[10:110]) {
		t.Errorf("after a seek into the second link: %d frames, not those of the second link", n)
	}
}

func TestALinkOfAnotherCodecEndsTheFile(t *testing.T) {
	for _, tt := range []struct{ file, first, codec string }{
		{"chain-vorbis-opus", "q3-22k-mono", "Opus"},
		{"chain-opus-vorbis", "opus-64k-stereo-music", "Vorbis"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			first := decodeOK(t, readFile(t, tt.first+".ogg"))
			data := readFile(t, tt.file+".ogg")
			if a := decodeOK(t, data); !slices.Equal(a.Samples, first.Samples) {
				t.Errorf("Decode gives %d frames, want the %d of the first link", a.Frames(), first.Frames())
			}
			dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			got, err := readAll(t, dec, 1000)
			appErr, ok := errors.FromError(err)
			if !ok || appErr.Tag != TagFormatChanged || appErr.Metadata["codec"] != tt.codec {
				t.Fatalf("the end of the first link: %v, want %s with the codec %s", err, TagFormatChanged, tt.codec)
			}
			if !slices.Equal(got, first.Samples) {
				t.Errorf("the decoder gives %d frames before the change, want %d", len(got), first.Frames())
			}
		})
	}
}

func TestTheOpusChannelsAreInSDLsOrder(t *testing.T) {
	// As TestTheChannelsAreInSDLsOrder: each channel of 5.1 has a tone of its own in SDL's order, which libopus's encoder put
	// in Vorbis's order (mapping family 1).
	a := decodeOK(t, readFile(t, "opus-256k-5.1-sine.ogg"))
	for c := 0; c < 6; c++ {
		f := 220 * float64(c+2) / 2
		if got := toneOf(a, c); math.Abs(got-f) > 15 {
			t.Errorf("channel %d of 5.1 has a tone of %.0f Hz, want %.0f Hz", c, got, f)
		}
	}
}

// withHead returns an Opus file with a byte of its OpusHead changed, its CRCs made right again.
func withHead(t *testing.T, name string, off int, value ...byte) []byte {
	t.Helper()
	data := slices.Clone(readFile(t, name+".ogg"))
	at := bytes.Index(data, []byte("OpusHead"))
	if at < 0 {
		t.Fatalf("no OpusHead in %s", name)
	}
	copy(data[at+off:], value)
	fixCRCs(data)
	return data
}

func TestTheOutputGainOfTheOpusHeadIsApplied(t *testing.T) {
	plain := decodeOK(t, readFile(t, "opus-64k-stereo-music.ogg"))
	// 6 dB in 1/256 dB.
	louder := decodeOK(t, withHead(t, "opus-64k-stereo-music", 16, 0x00, 0x06))
	var p, l float64
	for i := range plain.Samples {
		p += float64(plain.Samples[i]) * float64(plain.Samples[i])
		l += float64(louder.Samples[i]) * float64(louder.Samples[i])
	}
	if ratio, want := math.Sqrt(l/p), math.Pow(10, 6.0/20); math.Abs(ratio-want) > 0.01 {
		t.Errorf("a gain of 6 dB makes the sound %.3f times louder, want %.3f", ratio, want)
	}
}

func TestThePreSkipIsDropped(t *testing.T) {
	a := decodeOK(t, readFile(t, "opus-64k-stereo-music.ogg"))
	data := readFile(t, "opus-64k-stereo-music.ogg")
	at := bytes.Index(data, []byte("OpusHead"))
	preSkip := int(binary.LittleEndian.Uint16(data[at+10:]))
	// The same packets with 480 more frames of pre-skip: the same samples, 480 frames later.
	more := preSkip + 480
	b := decodeOK(t, withHead(t, "opus-64k-stereo-music", 10, byte(more), byte(more>>8)))
	ch := a.Format.Channels
	if b.Frames() != a.Frames()-480 || !slices.Equal(b.Samples, a.Samples[480*ch:]) {
		t.Errorf("with 480 more frames of pre-skip: %d frames, want the last %d of the file's %d", b.Frames(), a.Frames()-480, a.Frames())
	}
	dec, err := NewDecoder(t.Context(), bytes.NewReader(withHead(t, "opus-64k-stereo-music", 10, byte(more), byte(more>>8))))
	if err != nil {
		t.Fatal(err)
	}
	if dec.Frames() != int64(b.Frames()) {
		t.Errorf("the decoder says %d frames, Decode gives %d", dec.Frames(), b.Frames())
	}
}

func TestASteadyOpusReadAllocatesNothing(t *testing.T) {
	dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "opus-long-stereo.ogg")))
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096*dec.Format().Channels)
	read := func() {
		if _, err := dec.Read(buf); err != nil {
			t.Fatal(err)
		}
	}
	// The first reads make the buffers of the frames, which grow to hold the frames of the longest page (about a second).
	for range 60 {
		read()
	}
	if n := testing.AllocsPerRun(100, read); n != 0 {
		t.Errorf("a read of 4,096 frames allocates %v times", n)
	}
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func TestOpusErrorsHaveTheirRoutes(t *testing.T) {
	const head = "DecodeBytes->decode->newStream->newOpusStream->opusStream.readHeaders->parseOpusHead."
	mono, surround, family255 := "opus-6k-mono-speech", "opus-256k-5.1-sine", "opus-96k-255-3ch"
	headWork := func(name string, off int, value ...byte) func(t *testing.T) error {
		return func(t *testing.T) error { _, err := DecodeBytes(withHead(t, name, off, value...)); return err }
	}
	starts := pageStarts(t, readFile(t, mono+".ogg"))
	long := readFile(t, "opus-long-stereo.ogg")
	tests := []struct {
		name   string
		do     func(t *testing.T) error
		route  string
		reason string
		codec  string
	}{
		{"the headers cut", decodeBytesWork(readFile(t, mono+".ogg")[:starts[1]]),
			"DecodeBytes->decode->newStream->newOpusStream->opusStream.readHeaders.OggInvalid", "the file ends in the Opus headers", ""},
		{"a version 1.0", headWork(mono, 8, 0x10), head + "OggCodecUnsupported", "", "Opus version 16"},
		{"no channel", headWork(mono, 9, 0), head + "OggInvalid", "the OpusHead has no channel", ""},
		{"family 0 with 3 channels", headWork(mono, 9, 3), head + "OggInvalid", "family 0 has more than 2 channels", ""},
		{"family 1 with no mapping table", headWork(mono, 18, 1), head + "OggInvalid", "the OpusHead is cut", ""},
		{"family 1 with 9 channels", headWork(surround, 9, 9), head + "OggInvalid", "family 1 has more than 8 channels", ""},
		{"family 2", headWork(surround, 18, 2), head + "OggCodecUnsupported", "", "Opus channel mapping family 2"},
		{"family 255 with 9 channels", headWork(family255, 9, 9), head + "OggCodecUnsupported", "", "Opus of more than 8 channels"},
		{"no stream", headWork(surround, 19, 0), head + "OggInvalid", "the streams of the OpusHead are not valid", ""},
		{"a mapping of no stream", headWork(surround, 21, 200), head + "OggInvalid",
			"the channel mapping names a channel that no stream has", ""},
		{"no OpusTags", func(t *testing.T) error {
			_, err := DecodeBytes(changed(t, readFile(t, mono+".ogg"), "OpusTags", 0, 'X'))
			return err
		},
			"DecodeBytes->decode->newStream->newOpusStream->opusStream.readHeaders->parseComments.OggInvalid", "not an OpusTags header", ""},
		{"a link of Vorbis", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "chain-opus-vorbis.ogg")))
			if err != nil {
				t.Fatal(err)
			}
			_, err = dec.Read(make([]float32, 1<<20))
			return err
		}, "Decoder.Read->opusStream.read->opusStream.decodeNext->opusStream.nextLink.OggFormatChanged", "", "Vorbis"},
		{"a link of Opus after Vorbis", func(t *testing.T) error {
			dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "chain-vorbis-opus.ogg")))
			if err != nil {
				t.Fatal(err)
			}
			_, err = dec.Read(make([]float32, 1<<20))
			return err
		}, "Decoder.Read->stream.read->stream.decodeNext->stream.nextLink.OggFormatChanged", "", "Opus"},
		{"the seek to the end fails", func(t *testing.T) error {
			f := broken(long)
			f.noSeekToEnd = true
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->opusStream.frames->findLastPage.OggReadFailed", "", ""},
		{"the seek back from the last pages fails", func(t *testing.T) error {
			f := broken(long)
			f.seeksOK = 2
			_, err := NewDecoder(t.Context(), f)
			return err
		}, "NewDecoder->opusStream.frames->pageReader.resync.OggReadFailed", "", ""},
		{"a read of the packets fails", func(t *testing.T) error {
			f := broken(long)
			f.readsFrom, f.readsTo = 30000, int64(len(long)-70000)
			dec, err := NewDecoder(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			_, err = readAll(t, dec, 1<<16)
			return err
		}, "Decoder.Read->opusStream.read->opusStream.decodeNext->packetReader.next->pageReader.next->pageReader.fill.OggReadFailed", "", ""},
		{"the seek of SeekFrame fails", func(t *testing.T) error {
			f := broken(long)
			dec, err := NewDecoder(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			f.seeksOK = f.seeks
			return dec.SeekFrame(dec.Frames() / 2)
		}, "Decoder.SeekFrame->opusStream.seekFrame->opusStream.bisect->findPage->pageReader.seek.OggReadFailed", "", ""},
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
			if tt.codec != "" && appErr.Metadata["codec"] != tt.codec {
				t.Errorf("codec %v, want %q", appErr.Metadata["codec"], tt.codec)
			}
		})
	}
}
