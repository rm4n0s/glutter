package opus

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
)

// selfDelimited makes a packet of one frame (code 0) self-delimited (RFC 6716 Appendix B): its frame's length after the TOC
// byte.
func selfDelimited(p []byte) []byte {
	n := len(p) - 1
	out := []byte{p[0]}
	if n < 252 {
		out = append(out, byte(n))
	} else {
		out = append(out, byte(252+n&3), byte((n-252)>>2))
	}
	return append(out, p[1:]...)
}

// codeZeroPackets are packets of one frame (code 0) made of the first frame of each packet of a test vector.
func codeZeroPackets(t *testing.T, vector string) [][]byte {
	t.Helper()
	var out [][]byte
	var pk packet
	for _, p := range readVector(t, filepath.Join(vectorsDir(t), "testvector"+vector+".bit")) {
		if len(p.data) == 0 || parsePacket(p.data, false, &pk) != nil {
			continue
		}
		out = append(out, append([]byte{p.data[0] &^ 3}, pk.frames[0]...))
	}
	if len(out) < 200 {
		t.Fatalf("vector %s has %d packets", vector, len(out))
	}
	return out
}

// TestMultistreamDecodesEachStreamIntoItsChannels decodes packets of two streams (a coupled one and a mono one, both made of
// the same packet of a test vector) with mappings that copy, silence and reorder channels, and compares each output channel with
// what a decoder of one stream gives.
func TestMultistreamDecodesEachStreamIntoItsChannels(t *testing.T) {
	for _, vector := range []string{"01", "02", "05", "10"} {
		packets := codeZeroPackets(t, vector)
		for _, mapping := range [][]byte{{0, 1, 2}, {2, 255, 0, 1, 0}, {1}} {
			t.Run(vector+"/"+string(rune('0'+len(mapping))), func(t *testing.T) {
				ms, err := NewMultistreamDecoder(len(mapping), 2, 1, mapping)
				if err != nil {
					t.Fatal(err)
				}
				stereo, err := NewDecoder(2)
				if err != nil {
					t.Fatal(err)
				}
				mono, err := NewDecoder(1)
				if err != nil {
					t.Fatal(err)
				}
				ch := len(mapping)
				out := make([]float32, maxFrameSize*ch)
				s := make([]float32, maxFrameSize*2)
				m := make([]float32, maxFrameSize)
				for i, p := range packets[:200] {
					var n int
					if i%17 == 16 {
						// A lost packet: every stream conceals.
						n, err = ms.Decode(nil, out[:960*ch])
						if _, err := stereo.Decode(nil, s[:960*2]); err != nil {
							t.Fatal(err)
						}
						if _, err := mono.Decode(nil, m[:960]); err != nil {
							t.Fatal(err)
						}
					} else {
						n, err = ms.Decode(append(selfDelimited(p), p...), out)
						if _, err := stereo.Decode(p, s); err != nil {
							t.Fatal(err)
						}
						if _, err := mono.Decode(p, m); err != nil {
							t.Fatal(err)
						}
					}
					if err != nil {
						t.Fatalf("packet %d: %v", i, err)
					}
					for c, id := range mapping {
						for k := range n {
							var want float32
							switch id {
							case 0, 1:
								want = s[2*k+int(id)]
							case 2:
								want = m[k]
							}
							if out[k*ch+c] != want {
								t.Fatalf("packet %d, channel %d (stream channel %d), sample %d: %g, want %g", i, c, id, k, out[k*ch+c], want)
							}
						}
					}
				}
			})
		}
	}
}

func TestMultistreamSetGainAndReset(t *testing.T) {
	packets := codeZeroPackets(t, "01")
	ms, err := NewMultistreamDecoder(1, 1, 0, []byte{0})
	if err != nil {
		t.Fatal(err)
	}
	one, err := NewDecoder(1)
	if err != nil {
		t.Fatal(err)
	}
	ms.SetGain(-1536)
	one.SetGain(-1536)
	out, want := make([]float32, maxFrameSize), make([]float32, maxFrameSize)
	for i, p := range packets[:60] {
		if i == 30 {
			ms.Reset()
			one.Reset()
		}
		n, err := ms.Decode(p, out)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := one.Decode(p, want); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(out[:n], want[:n]) {
			t.Fatalf("packet %d differs from a decoder of one stream with the same gain and reset", i)
		}
	}
	if ms.Channels() != 1 {
		t.Errorf("Channels %d, want 1", ms.Channels())
	}
}

func TestPacketSamples(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want int
	}{
		{"empty", nil, -1},
		{"SILK 20 ms, one frame", []byte{0x08}, 960},
		{"CELT 2.5 ms, two frames", []byte{0x81}, 240},
		{"CELT 20 ms, two frames of other lengths", []byte{0xfa}, 1920},
		{"hybrid 10 ms, code 3 with 4 frames", []byte{0x63, 0x04}, 1920},
		{"code 3 with no count", []byte{0x03}, -1},
		{"SILK 60 ms, code 3 with 3 frames: 180 ms", []byte{0x1b, 0x03}, -1},
		{"CELT 2.5 ms, code 3 with 48 frames", []byte{0x83, 0x30}, 5760},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PacketSamples(tt.data); got != tt.want {
				t.Errorf("PacketSamples(% x) = %d, want %d", tt.data, got, tt.want)
			}
		})
	}
}

func TestMultistreamErrors(t *testing.T) {
	packets := codeZeroPackets(t, "01")
	p := packets[0]
	two := func(t *testing.T) *MultistreamDecoder {
		ms, err := NewMultistreamDecoder(3, 2, 1, []byte{0, 1, 2})
		if err != nil {
			t.Fatal(err)
		}
		return ms
	}
	other := codeZeroPackets(t, "02")[0] // SILK: another length than CELT's
	tests := []struct {
		name   string
		do     func(t *testing.T) error
		route  string
		reason string
	}{
		{"no stream", func(t *testing.T) error { _, err := NewMultistreamDecoder(1, 0, 0, []byte{0}); return err },
			"NewMultistreamDecoder.OpusDecoderInvalid", ""},
		{"more coupled streams than streams", func(t *testing.T) error { _, err := NewMultistreamDecoder(2, 1, 2, []byte{0, 1}); return err },
			"NewMultistreamDecoder.OpusDecoderInvalid", ""},
		{"a mapping that is too short", func(t *testing.T) error { _, err := NewMultistreamDecoder(2, 1, 1, []byte{0}); return err },
			"NewMultistreamDecoder.OpusDecoderInvalid", ""},
		{"a mapping of no stream", func(t *testing.T) error { _, err := NewMultistreamDecoder(2, 1, 1, []byte{0, 2}); return err },
			"NewMultistreamDecoder.OpusDecoderInvalid", ""},
		{"no room for a sample", func(t *testing.T) error { _, err := two(t).Decode(p, nil); return err },
			"MultistreamDecoder.Decode.OpusPacketInvalid", "output too short"},
		{"too short for its streams", func(t *testing.T) error { _, err := two(t).Decode(p[:1], make([]float32, 3*maxFrameSize)); return err },
			"MultistreamDecoder.Decode.OpusPacketInvalid", "multistream too short"},
		{"a last stream missing", func(t *testing.T) error {
			_, err := two(t).Decode(selfDelimited(p), make([]float32, 3*maxFrameSize))
			return err
		}, "MultistreamDecoder.Decode->MultistreamDecoder.validate.OpusPacketInvalid", "missing stream"},
		{"streams of different lengths", func(t *testing.T) error {
			_, err := two(t).Decode(append(selfDelimited(p), other...), make([]float32, 3*maxFrameSize))
			return err
		}, "MultistreamDecoder.Decode->MultistreamDecoder.validate.OpusPacketInvalid", "streams of different lengths"},
		{"a stream that does not parse", func(t *testing.T) error {
			_, err := two(t).Decode([]byte{0x00, 250, 0x00, 0x00}, make([]float32, 3*maxFrameSize))
			return err
		}, "MultistreamDecoder.Decode->MultistreamDecoder.validate->parsePacket.OpusPacketInvalid", ""},
		{"an output shorter than the packet", func(t *testing.T) error {
			_, err := two(t).Decode(append(selfDelimited(p), p...), make([]float32, 3*120))
			return err
		}, "MultistreamDecoder.Decode.OpusPacketInvalid", "output too short"},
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
		})
	}
}
