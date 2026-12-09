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
