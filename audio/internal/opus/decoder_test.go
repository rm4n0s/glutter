package opus

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio/internal/opus/opuscompare"
)

// demoInt16 is how opus_demo writes a sample as 16 bits: opus_decode24's 24-bit sample, rounded.
func demoInt16(x float32) int16 {
	s := int32(math.RoundToEven(float64(x * 8388608)))
	s = max(min(s, 0x007fff00), -0x007fff00)
	return int16((s + 128) >> 8)
}

// decodeVector decodes the packets of a test vector with a decoder of channels channels, as opus_demo does: a lost packet (an
// empty one) is concealed for the duration of the last packet. It checks the final range of every packet that follows a received
// one against the encoder's, and returns the samples as 16-bit integers. lost, when not nil, drops packets.
func decodeVector(t testing.TB, packets []vectorPacket, channels int, lost func(i int) bool) []int16 {
	t.Helper()
	d, err := NewDecoder(channels)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]float32, maxFrameSize*channels)
	var out []int16
	lostPrev := true
	for i, p := range packets {
		data := p.data
		if lost != nil && lost(i) {
			data = nil
		}
		var n int
		if len(data) == 0 {
			n, err = d.Decode(nil, pcm[:d.LastPacketDuration()*channels])
		} else {
			n, err = d.Decode(data, pcm)
		}
		if err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		for _, s := range pcm[:n*channels] {
			if math.IsNaN(float64(s)) || math.IsInf(float64(s), 0) {
				t.Fatalf("packet %d: sample %v", i, s)
			}
			out = append(out, demoInt16(s))
		}
		isLost := len(data) == 0
		if p.rng != 0 && !isLost && !lostPrev && d.FinalRange() != p.rng {
			t.Fatalf("packet %d (TOC %#x): final range %#x, the encoder's %#x", i, data[0], d.FinalRange(), p.rng)
		}
		lostPrev = isLost
	}
	return out
}

// TestVectorsPassOpusCompare decodes the twelve test vectors of RFC 8251 (SILK, CELT, hybrid and the changes between them) in mono
// and in stereo, checks the final range of every packet against the encoder's, as opus_demo does, and compares the output with the
// reference's with opus_compare's metric.
func TestVectorsPassOpusCompare(t *testing.T) {
	dir := vectorsDir(t)
	for _, vector := range []string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12"} {
		for _, channels := range []int{1, 2} {
			name := "testvector" + vector + map[int]string{1: "-mono", 2: "-stereo"}[channels]
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				packets := readVector(t, filepath.Join(dir, "testvector"+vector+".bit"))
				refName := "testvector" + vector + map[int]string{1: "m.dec", 2: ".dec"}[channels]
				ref := readPCM16(t, filepath.Join(dir, refName))
				out := decodeVector(t, packets, channels, nil)
				q, weighted, ok := opuscompare.Compare(ref, out, channels)
				if !ok {
					t.Fatalf("%d samples for each channel, the reference has %d", len(out)/channels, len(ref)/2)
				}
				t.Logf("quality %.1f %% (internal weighted error %f)", q, weighted)
				if q < 0 {
					t.Errorf("the output fails opus_compare: quality %.1f %%, internal weighted error %f", q, weighted)
				}
			})
		}
	}
}

// plcCase is an entry of testdata/plc.json (internal/genplcref's Case).
type plcCase struct {
	Name     string
	Vector   string
	Stream   string
	Channels int
	First    int
	Packets  int
	Lost     []int
	FEC      bool
}

// TestDecoderConcealsAsLibopus decodes packets of the test vectors and of the streams with FEC of testdata with some of them lost,
// each concealed for its own duration or recovered from the next packet's FEC, and compares the samples with libopus's
// (testdata/plc.json, made by go generate with libopus built from reference/opus). The cases reach the concealment of CELT (by
// pitch and by noise), of SILK and of the hybrid mode, around the changes of mode, and SILK's LBRR data. The samples differ by at
// most one step of 16 bits: Go may fuse a multiplication and an addition of CELT where C does not, on arm64.
func TestDecoderConcealsAsLibopus(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "plc.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []plcCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var packets []vectorPacket
			if c.Stream != "" {
				packets = readVector(t, filepath.Join("testdata", c.Stream))
			} else {
				packets = readVector(t, filepath.Join(vectorsDir(t), "testvector"+c.Vector+".bit"))
			}
			packets = packets[c.First : c.First+c.Packets]
			want := readPCM16(t, filepath.Join("testdata", c.Name+".s16"))
			lost := map[int]bool{}
			for _, l := range c.Lost {
				lost[l] = true
			}
			d, err := NewDecoder(c.Channels)
			if err != nil {
				t.Fatal(err)
			}
			pcm := make([]float32, maxFrameSize*c.Channels)
			var got []int16
			recovered := 0
			for i, p := range packets {
				var n int
				switch {
				case !lost[i]:
					n, err = d.Decode(p.data, pcm)
				case c.FEC && i+1 < len(packets):
					if PacketHasLBRR(packets[i+1].data) {
						recovered++
					}
					n, err = d.DecodeFEC(packets[i+1].data, pcm[:durationOf(t, p.data)*c.Channels])
				default:
					n, err = d.Decode(nil, pcm[:durationOf(t, p.data)*c.Channels])
				}
				if err != nil {
					t.Fatalf("packet %d: %v", i, err)
				}
				for _, s := range pcm[:n*c.Channels] {
					got = append(got, float2Int16(s))
				}
			}
			if c.FEC && recovered == 0 {
				t.Error("no lost packet has LBRR data after it")
			}
			if len(got) != len(want) {
				t.Fatalf("%d samples, libopus %d", len(got), len(want))
			}
			exact := 0
			for i := range got {
				diff := int(got[i]) - int(want[i])
				if diff < -1 || diff > 1 {
					t.Fatalf("sample %d (20 ms frame %d): %d, libopus %d", i, i/c.Channels/maxFrame, got[i], want[i])
				}
				if diff == 0 {
					exact++
				}
			}
			t.Logf("%d of %d samples equal to libopus's (%d packets recovered from LBRR data)", exact, len(got), recovered)
		})
	}
}

// durationOf is the samples of each channel of a packet.
func durationOf(t testing.TB, data []byte) int {
	t.Helper()
	var p packet
	if err := parsePacket(data, false, &p); err != nil {
		t.Fatal(err)
	}
	return samplesPerFrame(p.toc, 48000) * p.count
}

// TestDecoderConcealsLostPackets drops packets of a CELT, a SILK, a hybrid vector and of one that changes between SILK and hybrid
// in patterns that reach every kind of concealment, and checks that the output stays finite (decodeVector) and that the decoder
// goes back to the encoder's final range after each loss.
func TestDecoderConcealsLostPackets(t *testing.T) {
	dir := vectorsDir(t)
	patterns := []struct {
		name string
		lost func(i int) bool
	}{
		{"every 50th packet", func(i int) bool { return i%50 == 25 }},
		{"bursts of 8", func(i int) bool { return i%200 >= 100 && i%200 < 108 }},
		{"the first 3 packets", func(i int) bool { return i < 3 }},
		{"every other packet", func(i int) bool { return i%2 == 1 }},
	}
	for _, vector := range []string{"01", "02", "05", "12"} {
		packets := readVector(t, filepath.Join(dir, "testvector"+vector+".bit"))
		for _, p := range patterns {
			for _, channels := range []int{1, 2} {
				t.Run(fmt.Sprintf("testvector%s/%s/%d", vector, p.name, channels), func(t *testing.T) {
					t.Parallel()
					decodeVector(t, packets, channels, p.lost)
				})
			}
		}
	}
}

// TestDecodeAllocatesNothing checks that a decoded packet of each mode and a concealed one allocate nothing.
func TestDecodeAllocatesNothing(t *testing.T) {
	dir := vectorsDir(t)
	for _, vector := range []string{"01", "02", "05", "12"} {
		t.Run("testvector"+vector, func(t *testing.T) {
			packets := readVector(t, filepath.Join(dir, "testvector"+vector+".bit"))
			d, err := NewDecoder(2)
			if err != nil {
				t.Fatal(err)
			}
			pcm := make([]float32, maxFrameSize*2)
			i := 0
			if n := testing.AllocsPerRun(200, func() {
				if _, err := d.Decode(packets[i%len(packets)].data, pcm); err != nil {
					t.Fatal(err)
				}
				i++
			}); n != 0 {
				t.Errorf("a decoded packet allocates %v times", n)
			}
			if n := testing.AllocsPerRun(50, func() {
				if _, err := d.Decode(nil, pcm[:2*maxFrame]); err != nil {
					t.Fatal(err)
				}
			}); n != 0 {
				t.Errorf("a concealed packet allocates %v times", n)
			}
		})
	}
}

func TestPacketHasLBRR(t *testing.T) {
	fec := readVector(t, filepath.Join("testdata", "fec-speech-mono.bit"))
	with := 0
	for _, p := range fec {
		if PacketHasLBRR(p.data) {
			with++
		}
	}
	if with == 0 {
		t.Error("no packet of fec-speech-mono.bit has LBRR data")
	}
	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{"empty", nil, false},
		{"CELT", []byte{0xfc, 0xff, 0xff}, false},
		{"SILK, mono, LBRR flag set", []byte{0x08, 0x40}, true},
		{"SILK, mono, only the VAD flag", []byte{0x08, 0x80}, false},
		{"SILK, stereo, side's LBRR flag set", []byte{0x0c, 0x10}, true},
		{"SILK, empty frame", []byte{0x08}, false},
		{"invalid", []byte{0x09, 0x01, 0x02}, false},
	}
	for _, tt := range tests {
		if got := PacketHasLBRR(tt.data); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestDecoderErrors checks the errors of the decoder and their routes.
func TestDecoderErrors(t *testing.T) {
	tests := []struct {
		name   string
		run    func() error
		route  string
		reason string
	}{
		{"three channels", func() error {
			_, err := NewDecoder(3)
			return err
		}, "NewDecoder.OpusDecoderInvalid", ""},
		{"an invalid packet", func() error {
			return decodeWith([]byte{0xfc | 1, 1, 2, 3}, 2*maxFrame)
		}, "decodeWith->Decoder.Decode->Decoder.decodeNative->parsePacket.OpusPacketInvalid", "odd CBR length"},
		{"an output shorter than the packet", func() error {
			return decodeWith([]byte{0xfc, 1, 2, 3}, 2*maxFrame/2)
		}, "decodeWith->Decoder.Decode->Decoder.decodeNative.OpusPacketInvalid", "output too short"},
		{"a concealment of 1 ms", func() error {
			return decodeWith(nil, 2*48)
		}, "decodeWith->Decoder.Decode->Decoder.decodeNative.OpusPacketInvalid", "concealed length"},
		{"a FEC of 1 ms", func() error {
			d, err := NewDecoder(2)
			if err != nil {
				return err
			}
			_, err = d.DecodeFEC([]byte{0x08, 0x40}, make([]float32, 2*48))
			return err
		}, "Decoder.DecodeFEC->Decoder.decodeNative.OpusPacketInvalid", "concealed length"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.run()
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
}

// decodeWith decodes data with a new stereo decoder into an output of pcmLen samples.
func decodeWith(data []byte, pcmLen int) error {
	d, err := NewDecoder(2)
	if err != nil {
		return err
	}
	_, err = d.Decode(data, make([]float32, pcmLen))
	return err
}

// FuzzDecodePacket decodes arbitrary packets, and lost ones between them, with a mono and a stereo decoder: the decoder neither
// panics nor writes past its output, every sample is finite, and an error is OpusPacketInvalid.
func FuzzDecodePacket(f *testing.F) {
	for _, seed := range [][]byte{
		{0xfc, 0xff, 0xfe}, {0x08, 0x40, 0x12, 0x34}, {0x78, 0x9a, 0xbc, 0xde, 0xf0}, {0x0b, 0x83, 1, 2, 3, 4},
		{0xff, 0x43, 0x02, 5, 6, 7, 8, 9}, {0x4c, 0x80}, {0xe4},
	} {
		f.Add(seed, uint8(0))
	}
	f.Fuzz(func(t *testing.T, data []byte, lostFirst uint8) {
		for _, channels := range []int{1, 2} {
			d, err := NewDecoder(channels)
			if err != nil {
				t.Fatal(err)
			}
			pcm := make([]float32, maxFrameSize*channels+1)
			pcm[len(pcm)-1] = 12345
			if lostFirst&1 != 0 {
				if _, err := d.Decode(nil, pcm[:960*channels]); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				n, err := d.Decode(data, pcm[:len(pcm)-1])
				if err != nil {
					appErr, ok := errors.FromError(err)
					if !ok || appErr.Tag != TagOpusPacketInvalid {
						t.Fatalf("error %v", err)
					}
					continue
				}
				for _, s := range pcm[:n*channels] {
					if math.IsNaN(float64(s)) || math.IsInf(float64(s), 0) {
						t.Fatalf("sample %v", s)
					}
				}
			}
			if _, err := d.Decode(nil, pcm[:480*channels]); err != nil {
				t.Fatal(err)
			}
			if pcm[len(pcm)-1] != 12345 {
				t.Fatal("the decoder wrote past its output")
			}
		}
	})
}

// BenchmarkDecode decodes a CELT (testvector01: stereo music), a SILK (02) and a hybrid (05) vector in stereo and reports how many
// times faster than real time it goes.
func BenchmarkDecode(b *testing.B) {
	dir := vectorsDir(b)
	for _, bench := range []struct{ name, vector string }{{"CELT", "01"}, {"SILK", "02"}, {"hybrid", "05"}} {
		b.Run(bench.name, func(b *testing.B) {
			packets := readVector(b, filepath.Join(dir, "testvector"+bench.vector+".bit"))
			d, err := NewDecoder(2)
			if err != nil {
				b.Fatal(err)
			}
			pcm := make([]float32, maxFrameSize*2)
			samples := 0
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, p := range packets {
					n, err := d.Decode(p.data, pcm)
					if err != nil {
						b.Fatal(err)
					}
					samples += n
				}
			}
			b.ReportMetric(float64(samples)/48000/b.Elapsed().Seconds(), "x-realtime")
		})
	}
}

// TestDecoderSetGain decodes a vector with gains of the output (in 1/256 dB, as an Ogg Opus header gives them) and checks the ratio
// of each sample to the sample without gain.
func TestDecoderSetGain(t *testing.T) {
	packets := readVector(t, filepath.Join(vectorsDir(t), "testvector01.bit"))[:20]
	tests := []struct {
		q8    int
		ratio float64
	}{
		{0, 1}, {6 * 256, 1.99526}, {-6 * 256, 0.50119},
		{40000, math.Exp2(6.48814081e-4 * 32767)}, // clamped to 32767, about +128 dB
	}
	for _, tt := range tests {
		plain, err := NewDecoder(2)
		if err != nil {
			t.Fatal(err)
		}
		gained, err := NewDecoder(2)
		if err != nil {
			t.Fatal(err)
		}
		gained.SetGain(tt.q8)
		a := make([]float32, maxFrameSize*2)
		b := make([]float32, maxFrameSize*2)
		for i, p := range packets {
			n, err := plain.Decode(p.data, a)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := gained.Decode(p.data, b); err != nil {
				t.Fatal(err)
			}
			for j := range n * 2 {
				if math.Abs(float64(a[j])) < 1e-3 {
					continue
				}
				if r := float64(b[j] / a[j]); math.Abs(r-tt.ratio) > 1e-3*tt.ratio {
					t.Fatalf("gain %d, packet %d, sample %d: ratio %v, want %v", tt.q8, i, j, r, tt.ratio)
				}
			}
		}
	}
}
