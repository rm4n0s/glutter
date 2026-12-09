package ogg

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
)

// testFile is an entry of testdata/files.json, which internal/gentestdata writes.
type testFile struct {
	Name, Sound            string
	Rate, Channels, Frames int
	Quality                float64
	Reference              bool
	Chain                  []string
	Codec                  string
	Family                 int
	Tags                   map[string]string
}

func loadFiles(t testing.TB) []testFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "files.json"))
	if err != nil {
		t.Fatal(err)
	}
	var files []testFile
	if err := json.Unmarshal(data, &files); err != nil {
		t.Fatal(err)
	}
	return files
}

// soundFiles are the files of one Vorbis or Opus stream.
func soundFiles(t testing.TB) []testFile {
	return append(vorbisFiles(t), opusFiles(t)...)
}

// vorbisFiles are the files of one Vorbis stream.
func vorbisFiles(t testing.TB) []testFile {
	var out []testFile
	for _, f := range loadFiles(t) {
		if len(f.Chain) == 0 && f.Codec == "" {
			out = append(out, f)
		}
	}
	return out
}

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func reference(t testing.TB, name string) []float32 {
	t.Helper()
	data := readFile(t, name+".s24")
	out := make([]float32, len(data)/3)
	for i := range out {
		v := int32(uint32(data[3*i])<<8|uint32(data[3*i+1])<<16|uint32(data[3*i+2])<<24) >> 8
		out[i] = float32(v) / (1 << 23)
	}
	return out
}

// refChannels is where each channel of ffmpeg's samples is in the decoder's: ffmpeg gives 3 and 5 channels as they are
// (3.0: FL FR FC; 5.0: FL FR FC SL SR), which the decoder gives as 5.1; the others are in SDL's order in both.
var refChannels = map[int][]int{3: {0, 1, 2}, 5: {0, 1, 2, 4, 5}}

func decodeOK(t testing.TB, data []byte) *Audio {
	t.Helper()
	a, err := DecodeBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDecodeGivesTheSamplesOfTheReferenceDecoder(t *testing.T) {
	for _, f := range vorbisFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			a := decodeOK(t, readFile(t, f.Name+".ogg"))
			wantCh := len(channelOrders[f.Channels])
			if a.Format.Rate != f.Rate || a.Format.Channels != wantCh {
				t.Errorf("format %+v, want %d Hz and %d channels", a.Format, f.Rate, wantCh)
			}
			if a.Frames() != f.Frames {
				t.Errorf("%d frames, want the %d that were encoded", a.Frames(), f.Frames)
			}
			for k, v := range f.Tags {
				if got := a.Tags.Get(k); got != v {
					t.Errorf("tag %s %q, want %q", k, got, v)
				}
			}
			if f.Sound == "silence" {
				for i, v := range a.Samples {
					if math.Abs(float64(v)) > 1.0/(1<<20) {
						t.Fatalf("sample %d of the silence is %g", i, v)
					}
				}
			}
			if !f.Reference {
				return
			}
			ref := reference(t, f.Name)
			chans := refChannels[f.Channels]
			if chans == nil {
				for c := 0; c < f.Channels; c++ {
					chans = append(chans, c)
				}
			}
			// ffmpeg's frames are not counted as the specification says (it gives a whole last packet for some files and ends
			// before the last page for others), so its samples are compared where both have them; the frames were compared with
			// those that were encoded.
			refFrames := len(ref) / f.Channels
			if refFrames < a.Frames()*8/10 {
				t.Errorf("the reference decoder gives %d frames of the %d", refFrames, a.Frames())
			}
			worst, at := 0.0, 0
			for i := 0; i < min(refFrames, a.Frames()); i++ {
				for c, oc := range chans {
					d := math.Abs(float64(a.Samples[i*wantCh+oc]) - float64(ref[i*f.Channels+c]))
					if d > worst {
						worst, at = d, i
					}
				}
			}
			if worst > 1.0/(1<<14) {
				t.Errorf("a sample %.3g from the reference at frame %d (limit %.3g)", worst, at, 1.0/(1<<14))
			}
			t.Logf("worst difference %.3g", worst)
		})
	}
}

func readAll(t testing.TB, dec *Decoder, piece int) ([]float32, error) {
	t.Helper()
	buf := make([]float32, piece*dec.Format().Channels)
	var out []float32
	for {
		n, err := dec.Read(buf)
		out = append(out, buf[:n*dec.Format().Channels]...)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		if n == 0 {
			t.Fatal("Read gave no frames and no error")
		}
	}
}

func TestTheDecoderGivesWhatDecodeGives(t *testing.T) {
	for _, f := range vorbisFiles(t) {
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

func TestSeekFrameGivesWhatDecodeGivesFromThere(t *testing.T) {
	for _, f := range vorbisFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".ogg")
			a := decodeOK(t, data)
			dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			frames := a.Frames()
			ch := a.Format.Channels
			seeks := []int{frames, 0, frames / 2, frames / 2, 1, frames - 1}
			for i := 0; len(seeks) < 20; i++ {
				seeks = append(seeks, (i*7919+frames/3)%frames)
			}
			buf := make([]float32, 3000*ch)
			for _, s := range seeks {
				if err := dec.SeekFrame(int64(s)); err != nil {
					t.Fatalf("seek to %d: %v", s, err)
				}
				n, err := dec.Read(buf)
				if err != nil && !errors.Is(err, io.EOF) {
					t.Fatal(err)
				}
				want := a.Samples[s*ch : min(len(a.Samples), (s+3000)*ch)]
				if !slices.Equal(buf[:n*ch], want) {
					t.Errorf("after a seek to %d: %d frames that differ from Decode's %d", s, n, len(want)/ch)
				}
			}
		})
	}
}

func TestAChainedFileGoesOnAcrossLinksOfTheSameFormat(t *testing.T) {
	one := decodeOK(t, readFile(t, "q-1-8k-mono.ogg"))
	a := decodeOK(t, readFile(t, "chain-same.ogg"))
	if want := slices.Concat(one.Samples, one.Samples); !slices.Equal(a.Samples, want) {
		t.Errorf("%d frames, want the %d of the two links", a.Frames(), len(want))
	}
	dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "chain-same.ogg")))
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
	if n, _ := dec.Read(make([]float32, 100)); n != 100 {
		t.Errorf("after a seek into the second link: %d frames, want 100", n)
	}
}

func TestALinkOfAnotherFormatEndsTheFile(t *testing.T) {
	first := decodeOK(t, readFile(t, "q3-22k-mono.ogg"))
	data := readFile(t, "chain-other.ogg")
	a := decodeOK(t, data)
	if !slices.Equal(a.Samples, first.Samples) {
		t.Errorf("Decode gives %d frames, want the %d of the first link", a.Frames(), first.Frames())
	}
	dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got, err := readAll(t, dec, 1000)
	appErr, ok := errors.FromError(err)
	if !ok || appErr.Tag != TagFormatChanged {
		t.Fatalf("the end of the first link: %v, want %s", err, TagFormatChanged)
	}
	if !slices.Equal(got, first.Samples) {
		t.Errorf("the decoder gives %d frames before the change, want %d", len(got), first.Frames())
	}
}

func TestAFLACFileIsRefusedWithItsCodec(t *testing.T) {
	_, err := DecodeBytes(readFile(t, "flac.ogg"))
	appErr, ok := errors.FromError(err)
	if !ok || appErr.Tag != TagCodecUnsupported || appErr.Metadata["codec"] != "FLAC" {
		t.Fatalf("a FLAC file: %v, want %s with the codec FLAC", err, TagCodecUnsupported)
	}
}

func TestTheChannelsAreInSDLsOrder(t *testing.T) {
	// Each channel of the sound was given a tone of its own in ffmpeg's order of 5.1, which is SDL's (FL FR FC LFE BL BR):
	// 110 Hz times its place plus 2. The encoder put them in Vorbis's order (FL FC FR BL BR LFE), and the decoder must give
	// them back in SDL's.
	a := decodeOK(t, readFile(t, "q2-22k-5.1.ogg"))
	for c := 0; c < 6; c++ {
		f := 220 * float64(c+2) / 2
		if got := toneOf(a, c); math.Abs(got-f) > 15 {
			t.Errorf("channel %d of 5.1 has a tone of %.0f Hz, want %.0f Hz", c, got, f)
		}
	}
}

// toneOf is the frequency at which channel c of a has most of its power, from 100 to 1000 Hz in steps of 5.
func toneOf(a *Audio, c int) float64 {
	best, bestF := 0.0, 0.0
	ch := a.Format.Channels
	n := a.Frames()
	for f := 100.0; f <= 1000; f += 5 {
		var re, im float64
		for i := 0; i < n; i++ {
			x := float64(a.Samples[i*ch+c])
			w := 2 * math.Pi * f * float64(i) / float64(a.Format.Rate)
			re += x * math.Cos(w)
			im += x * math.Sin(w)
		}
		if p := re*re + im*im; p > best {
			best, bestF = p, f
		}
	}
	return bestF
}

func TestASteadyReadAllocatesNothing(t *testing.T) {
	dec, err := NewDecoder(t.Context(), bytes.NewReader(readFile(t, "long-44k.ogg")))
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096*dec.Format().Channels)
	read := func() {
		if _, err := dec.Read(buf); err != nil {
			t.Fatal(err)
		}
	}
	// The first reads make the buffers of the packets and of the frames.
	for range 20 {
		read()
	}
	if n := testing.AllocsPerRun(100, read); n != 0 {
		t.Errorf("a read of 4,096 frames allocates %v times", n)
	}
}
