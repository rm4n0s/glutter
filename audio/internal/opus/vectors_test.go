package opus

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// vectorsDir is where scripts/fetch-reference.sh puts the test vectors of RFC 8251; the tests that read them skip without them.
func vectorsDir(t testing.TB) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "reference", "opus_testvectors", "opus_newvectors")
	if _, err := os.Stat(filepath.Join(dir, "testvector01.bit")); err != nil {
		t.Skip("reference/opus_testvectors is missing: run scripts/fetch-reference.sh")
	}
	return dir
}

// vectorPacket is a packet of a test vector, with the final range of the encoder that made it.
type vectorPacket struct {
	data []byte
	rng  uint32
}

// readVector reads a .bit file of opus_demo: for each packet its length and the encoder's final range, as 32-bit big-endian
// numbers, then its bytes.
func readVector(t testing.TB, path string) []vectorPacket {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var packets []vectorPacket
	for len(b) > 0 {
		if len(b) < 8 {
			t.Fatalf("%s: a packet's header is cut", path)
		}
		n := int(binary.BigEndian.Uint32(b))
		rng := binary.BigEndian.Uint32(b[4:])
		b = b[8:]
		if n > len(b) {
			t.Fatalf("%s: a packet is cut", path)
		}
		packets = append(packets, vectorPacket{data: b[:n:n], rng: rng})
		b = b[n:]
	}
	return packets
}

// readPCM16 reads a .dec file: 16-bit little-endian samples.
func readPCM16(t testing.TB, path string) []int16 {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

// float2Int16 is FLOAT2INT16.
func float2Int16(x float32) int16 {
	x *= 32768
	x = max(x, -32768)
	x = min(x, 32767)
	return int16(math.RoundToEven(float64(x)))
}

// celtVectorDecoder decodes the CELT-only packets of a test vector as opus_decode does, for step 82.1, before the Opus decoder of
// step 82.2.
type celtVectorDecoder struct {
	celt          celtDecoder
	lastFrameSize int
	lastDuration  int
	pcm           [maxFrame * 2]float32
	// onFrame, when set, sees the samples of each frame before they are made integers.
	onFrame func(pcm []float32)
}

// decodePacket decodes a packet (empty for a lost one) and appends its samples, as 16-bit integers, to out. It returns the final
// range.
func (v *celtVectorDecoder) decodePacket(t testing.TB, data []byte, out []int16) ([]int16, uint32) {
	t.Helper()
	ch := v.celt.channels
	if len(data) == 0 {
		// opus_demo asks for the duration of the last packet, which opus_decode_native conceals in frames of at most the last
		// packet's frame size.
		for done := 0; done < v.lastDuration; {
			n, err := v.celt.decode(nil, v.pcm[:], min(v.lastFrameSize, v.lastDuration-done), nil, false)
			done += n
			if err != nil {
				t.Fatal(err)
			}
			if v.onFrame != nil {
				v.onFrame(v.pcm[:n*ch])
			}
			for _, s := range v.pcm[:n*ch] {
				out = append(out, float2Int16(s))
			}
		}
		return out, 0
	}
	var p packet
	if err := parsePacket(data, false, &p); err != nil {
		t.Fatal(err)
	}
	if packetMode(p.toc) != modeCELTOnly {
		t.Fatalf("packet with TOC %#x is not CELT-only", p.toc)
	}
	switch packetBandwidth(p.toc) {
	case bandwidthNarrowband:
		v.celt.end = 13
	case bandwidthMediumband, bandwidthWideband:
		v.celt.end = 17
	case bandwidthSuperwideband:
		v.celt.end = 19
	default:
		v.celt.end = 21
	}
	v.celt.streamChannels = packetChannels(p.toc)
	frameSize := samplesPerFrame(p.toc, 48000)
	for _, frame := range p.frames[:p.count] {
		n, err := v.celt.decode(frame, v.pcm[:], frameSize, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if v.onFrame != nil {
			v.onFrame(v.pcm[:n*ch])
		}
		for _, s := range v.pcm[:n*ch] {
			out = append(out, float2Int16(s))
		}
	}
	v.lastFrameSize = frameSize
	v.lastDuration = frameSize * p.count
	return out, v.celt.finalRange()
}

// TestCELTVectorsPassOpusCompare decodes the test vectors of RFC 8251 that have only CELT packets (1, 7 and 11; vectors 8, 9 and
// 10 have SILK or hybrid packets too, and 12 has none of CELT: step 82.2 compares them) in mono and in stereo, checks the final range of
// each packet against the encoder's, as opus_demo does, and compares the output with the reference's with opus_compare's metric.
func TestCELTVectorsPassOpusCompare(t *testing.T) {
	dir := vectorsDir(t)
	tests := []struct {
		vector   string
		channels int
	}{
		{"01", 1}, {"01", 2},
		{"07", 1}, {"07", 2},
		{"11", 1}, {"11", 2},
	}
	for _, tt := range tests {
		name := "testvector" + tt.vector
		if tt.channels == 1 {
			name += "-mono"
		} else {
			name += "-stereo"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			packets := readVector(t, filepath.Join(dir, "testvector"+tt.vector+".bit"))
			refName := "testvector" + tt.vector + ".dec"
			if tt.channels == 1 {
				refName = "testvector" + tt.vector + "m.dec"
			}
			ref := readPCM16(t, filepath.Join(dir, refName))
			v := new(celtVectorDecoder)
			if err := v.celt.init(48000, tt.channels); err != nil {
				t.Fatal(err)
			}
			out := make([]int16, 0, len(ref))
			lostPrev := true
			for i, p := range packets {
				var rng uint32
				out, rng = v.decodePacket(t, p.data, out)
				lost := len(p.data) == 0
				if p.rng != 0 && !lost && !lostPrev && rng != p.rng {
					t.Fatalf("packet %d: final range %#x, the encoder's %#x", i, rng, p.rng)
				}
				lostPrev = lost
			}
			q, weighted, ok := opusCompare(ref, out, tt.channels)
			if !ok {
				t.Fatalf("%d samples for each channel, the reference has %d", len(out)/tt.channels, len(ref)/2)
			}
			t.Logf("quality %.1f %% (internal weighted error %f)", q, weighted)
			if q < 0 {
				t.Errorf("the output fails opus_compare: quality %.1f %%, internal weighted error %f", q, weighted)
			}
		})
	}
}

// TestCELTVectorsFinalRange decodes every CELT packet of the test vectors that have them, the ones among SILK and hybrid packets
// too, and checks its final range against the encoder's. What a CELT frame reads from the range decoder depends on its bytes and
// its TOC byte only, not on the decoder's state, so a packet decodes the encoder's symbols whatever came before it.
func TestCELTVectorsFinalRange(t *testing.T) {
	dir := vectorsDir(t)
	tests := []struct {
		vector string
		celt   int
	}{
		{"01", 2147}, {"07", 4186}, {"08", 1242}, {"09", 1332}, {"10", 1598}, {"11", 553},
	}
	for _, tt := range tests {
		t.Run("testvector"+tt.vector, func(t *testing.T) {
			t.Parallel()
			v := new(celtVectorDecoder)
			if err := v.celt.init(48000, 2); err != nil {
				t.Fatal(err)
			}
			var out []int16
			celt := 0
			for i, p := range readVector(t, filepath.Join(dir, "testvector"+tt.vector+".bit")) {
				if len(p.data) == 0 || packetMode(p.data[0]) != modeCELTOnly {
					continue
				}
				celt++
				var rng uint32
				out, rng = v.decodePacket(t, p.data, out[:0])
				if rng != p.rng {
					t.Fatalf("packet %d: final range %#x, the encoder's %#x", i, rng, p.rng)
				}
			}
			if celt != tt.celt {
				t.Errorf("%d CELT packets, want %d", celt, tt.celt)
			}
		})
	}
}
