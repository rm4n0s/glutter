package opus

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/errors"
)

// TestCELTConcealsAsLibopus decodes the first packets of testvector01 with some of them lost, each concealed for its own duration,
// and compares the samples with libopus's (testdata/plc.json, made by go generate with libopus built from reference/opus). The
// samples differ by at most one step of 16 bits: Go may fuse a multiplication and an addition where C does not, on arm64.
func TestCELTConcealsAsLibopus(t *testing.T) {
	dir := vectorsDir(t)
	b, err := os.ReadFile(filepath.Join("testdata", "plc.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name     string
		Vector   string
		Channels int
		Packets  int
		Lost     []int
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			want := readPCM16(t, filepath.Join("testdata", c.Name+".s16"))
			lost := map[int]bool{}
			for _, l := range c.Lost {
				lost[l] = true
			}
			v := new(celtVectorDecoder)
			if err := v.celt.init(48000, c.Channels); err != nil {
				t.Fatal(err)
			}
			var got []int16
			kinds := map[int]int{}
			for i, p := range readVector(t, filepath.Join(dir, "testvector"+c.Vector+".bit"))[:c.Packets] {
				data := p.data
				if lost[i] {
					var lp packet
					if err := parsePacket(p.data, false, &lp); err != nil {
						t.Fatal(err)
					}
					v.lastDuration = samplesPerFrame(lp.toc, 48000) * lp.count
					data = nil
				}
				got, _ = v.decodePacket(t, data, got)
				if data == nil {
					kinds[v.celt.lastFrameType]++
				}
			}
			if kinds[framePLCPeriodic] == 0 || kinds[framePLCNoise] == 0 {
				t.Errorf("concealed by pitch %d times and by noise %d times, want both", kinds[framePLCPeriodic],
					kinds[framePLCNoise])
			}
			if len(got) != len(want) {
				t.Fatalf("%d samples, libopus %d", len(got), len(want))
			}
			exact := 0
			for i := range got {
				d := int(got[i]) - int(want[i])
				if d < -1 || d > 1 {
					t.Fatalf("sample %d (frame %d of 20 ms): %d, libopus %d", i, i/c.Channels/maxFrame, got[i], want[i])
				}
				if d == 0 {
					exact++
				}
			}
			t.Logf("%d of %d samples equal to libopus's", exact, len(got))
		})
	}
}

// TestCELTConcealsLostPackets decodes testvector01 with packets dropped in patterns that reach both kinds of concealment (the
// pitch-based one after a good packet, the noise one at the start and after long losses), and checks that the output stays finite
// and bounded and that the decoder goes back to the encoder's final range after the losses.
func TestCELTConcealsLostPackets(t *testing.T) {
	dir := vectorsDir(t)
	tests := []struct {
		name     string
		channels int
		lost     func(i int) bool
	}{
		{"every 50th packet", 2, func(i int) bool { return i%50 == 25 }},
		{"every 50th packet, mono", 1, func(i int) bool { return i%50 == 25 }},
		{"bursts of 8", 2, func(i int) bool { return i%200 >= 100 && i%200 < 108 }},
		{"the first 3 packets", 2, func(i int) bool { return i < 3 }},
		{"every other packet", 1, func(i int) bool { return i%2 == 1 }},
	}
	packets := readVector(t, filepath.Join(dir, "testvector01.bit"))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			v := new(celtVectorDecoder)
			if err := v.celt.init(48000, tt.channels); err != nil {
				t.Fatal(err)
			}
			v.lastFrameSize, v.lastDuration = maxFrame, maxFrame
			var out []int16
			kinds := map[int]int{}
			i := 0
			v.onFrame = func(pcm []float32) {
				for _, s := range pcm {
					if math.IsNaN(float64(s)) || math.IsInf(float64(s), 0) || math.Abs(float64(s)) > 4 {
						t.Fatalf("packet %d: sample %v", i, s)
					}
				}
			}
			for j, p := range packets {
				i = j
				data := p.data
				if tt.lost(i) {
					data = nil
				}
				var rng uint32
				out, rng = v.decodePacket(t, data, out[:0])
				if data == nil {
					kinds[v.celt.lastFrameType]++
				} else if rng != p.rng {
					t.Fatalf("packet %d: final range %#x after a loss, the encoder's %#x", i, rng, p.rng)
				}
			}
			if kinds[framePLCPeriodic]+kinds[framePLCNoise] == 0 {
				t.Fatal("no packet was concealed")
			}
			t.Logf("concealed: %d by pitch, %d by noise", kinds[framePLCPeriodic], kinds[framePLCNoise])
		})
	}
}

// TestCELTFrameAllocatesNothing checks that a decoded frame and a concealed one allocate nothing.
func TestCELTFrameAllocatesNothing(t *testing.T) {
	packets := readVector(t, filepath.Join(vectorsDir(t), "testvector01.bit"))
	var d celtDecoder
	if err := d.init(48000, 2); err != nil {
		t.Fatal(err)
	}
	var pcm [2 * maxFrame]float32
	var p packet
	i := 0
	decodeNext := func() {
		data := packets[i%len(packets)].data
		i++
		if err := parsePacket(data, false, &p); err != nil {
			t.Fatal(err)
		}
		d.streamChannels = packetChannels(p.toc)
		for _, f := range p.frames[:p.count] {
			if _, err := d.decode(f, pcm[:], samplesPerFrame(p.toc, 48000), nil, false); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := testing.AllocsPerRun(200, decodeNext); n != 0 {
		t.Errorf("a decoded packet allocates %v times", n)
	}
	if n := testing.AllocsPerRun(50, func() {
		if _, err := d.decode(nil, pcm[:], maxFrame, nil, false); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Errorf("a concealed frame allocates %v times", n)
	}
}

// TestCELTDecoderErrors checks the errors of the CELT decoder and their routes.
func TestCELTDecoderErrors(t *testing.T) {
	tests := []struct {
		name   string
		run    func() error
		route  string
		reason string
	}{
		{"three channels", func() error {
			var d celtDecoder
			return d.init(48000, 3)
		}, "celtDecoder.init.OpusDecoderInvalid", ""},
		{"a rate Opus does not have", func() error {
			var d celtDecoder
			return d.init(44100, 2)
		}, "celtDecoder.init.OpusDecoderInvalid", ""},
		{"a frame size CELT does not have", func() error {
			return decodeOne(make([]byte, 10), 2*maxFrame, 100)
		}, "decodeOne->celtDecoder.decode.OpusPacketInvalid", "frame size"},
		{"a frame longer than 1275 bytes", func() error {
			return decodeOne(make([]byte, maxPacket+1), 2*maxFrame, maxFrame)
		}, "decodeOne->celtDecoder.decode.OpusPacketInvalid", "frame too long"},
		{"an output shorter than the frame", func() error {
			return decodeOne(make([]byte, 10), maxFrame, maxFrame)
		}, "decodeOne->celtDecoder.decode.OpusPacketInvalid", "output too short"},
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

// decodeOne decodes data with a new stereo decoder into an output of pcmLen samples.
func decodeOne(data []byte, pcmLen, frameSize int) error {
	d := new(celtDecoder)
	if err := d.init(48000, 2); err != nil {
		return err
	}
	_, err := d.decode(data, make([]float32, pcmLen), frameSize, nil, false)
	return err
}

// BenchmarkCELTDecode decodes testvector01 (stereo music, 2,147 packets of 20 ms) and reports how many times faster than real
// time it goes.
func BenchmarkCELTDecode(b *testing.B) {
	packets := readVector(b, filepath.Join(vectorsDir(b), "testvector01.bit"))
	var d celtDecoder
	if err := d.init(48000, 2); err != nil {
		b.Fatal(err)
	}
	var pcm [2 * maxFrame]float32
	var p packet
	samples := 0
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, pk := range packets {
			if err := parsePacket(pk.data, false, &p); err != nil {
				b.Fatal(err)
			}
			d.streamChannels = packetChannels(p.toc)
			for _, f := range p.frames[:p.count] {
				n, err := d.decode(f, pcm[:], samplesPerFrame(p.toc, 48000), nil, false)
				if err != nil {
					b.Fatal(err)
				}
				samples += n
			}
		}
	}
	b.ReportMetric(float64(samples)/48000/b.Elapsed().Seconds(), "x-realtime")
}
