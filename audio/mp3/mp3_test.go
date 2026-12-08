package mp3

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
	Name, Sound             string
	Rate, Channels, Frames  int
	Version, Layer, BitRate int
	Gapless, Reference      bool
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

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// reference reads the samples that ffmpeg decodes, 24-bit little-endian.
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

var wantVersion = map[int]Version{1: Version1, 2: Version2, 25: Version25}

// The limits of the "full accuracy" test of ISO/IEC 11172-4: an RMS difference under 2^-15/sqrt(12) of full scale and no
// sample off by more than 2^-14.
var (
	maxRMS = math.Pow(2, -15) / math.Sqrt(12)
	maxAbs = math.Pow(2, -14)
)

func TestDecodeGivesTheSamplesOfTheReferenceDecoder(t *testing.T) {
	for _, f := range loadFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			a, err := DecodeBytes(readFile(t, f.Name+".mp3"))
			if err != nil {
				t.Fatal(err)
			}
			if a.Format.Rate != f.Rate || a.Format.Channels != f.Channels {
				t.Errorf("format %+v, want %d Hz and %d channels", a.Format, f.Rate, f.Channels)
			}
			if a.Version != wantVersion[f.Version] || a.Layer != f.Layer {
				t.Errorf("%v layer %d, want %v layer %d", a.Version, a.Layer, wantVersion[f.Version], f.Layer)
			}
			if f.BitRate != 0 && a.BitRate != f.BitRate {
				t.Errorf("bit rate %d, want %d", a.BitRate, f.BitRate)
			}
			if f.Gapless && a.Frames() != f.Frames {
				t.Errorf("%d frames, want the %d that were encoded", a.Frames(), f.Frames)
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
			if len(ref) != len(a.Samples) {
				t.Errorf("%d frames, the reference decoder gives %d", a.Frames(), len(ref)/f.Channels)
			}
			n := min(len(ref), len(a.Samples))
			var sum, worst float64
			at := 0
			for i := 0; i < n; i++ {
				d := math.Abs(float64(a.Samples[i]) - float64(ref[i]))
				sum += d * d
				if d > worst {
					worst, at = d, i
				}
			}
			rms := math.Sqrt(sum / float64(n))
			if rms >= maxRMS || worst > maxAbs {
				t.Errorf("RMS difference %.3g (limit %.3g), worst %.3g at frame %d (limit %.3g)", rms, maxRMS, worst, at/f.Channels, maxAbs)
			}
			t.Logf("RMS difference %.3g, worst %.3g", rms, worst)
		})
	}
}

// readAll reads a decoder to its end in pieces of a number of frames.
func readAll(t testing.TB, dec *Decoder, piece int) []float32 {
	t.Helper()
	buf := make([]float32, piece*dec.Format().Channels)
	var out []float32
	for {
		n, err := dec.Read(buf)
		out = append(out, buf[:n*dec.Format().Channels]...)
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

func TestTheDecoderGivesWhatDecodeGives(t *testing.T) {
	for _, f := range loadFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".mp3")
			a, err := DecodeBytes(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, piece := range []int{1, 1000, 100000} {
				dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				if dec.Format() != a.Format || dec.Version() != a.Version || dec.Layer() != a.Layer || dec.BitRate() != a.BitRate {
					t.Errorf("the decoder says %+v %v %d %d, Decode %+v %v %d %d", dec.Format(), dec.Version(), dec.Layer(), dec.BitRate(),
						a.Format, a.Version, a.Layer, a.BitRate)
				}
				if f.Gapless && dec.Frames() != int64(f.Frames) {
					t.Errorf("Frames %d, want %d", dec.Frames(), f.Frames)
				}
				if !f.Gapless && dec.Frames() != -1 {
					t.Errorf("Frames %d of a file with no Xing header, want -1", dec.Frames())
				}
				if got := readAll(t, dec, piece); !slices.Equal(got, a.Samples) {
					t.Errorf("in pieces of %d frames: %d samples, not the %d of Decode", piece, len(got), len(a.Samples))
				}
			}
		})
	}
}

func TestSeekFrameGivesWhatDecodeGivesFromThere(t *testing.T) {
	for _, f := range loadFiles(t) {
		t.Run(f.Name, func(t *testing.T) {
			data := readFile(t, f.Name+".mp3")
			a, err := DecodeBytes(data)
			if err != nil {
				t.Fatal(err)
			}
			dec, err := NewDecoder(t.Context(), bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			frames := a.Frames()
			ch := a.Format.Channels
			// 20 frames in an order that goes back and forth: the end, the start, the middle, the frame just read, and the rest.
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
