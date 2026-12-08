package opus

import (
	"bytes"
	"testing"

	"github.com/rm4n0s/errors"
)

func TestParsePacket(t *testing.T) {
	// celt20 is the TOC byte of a fullband CELT packet of 20 ms frames in stereo, frame count code 0.
	const celt20 = 0xfc
	long := append([]byte{celt20}, bytes.Repeat([]byte{7}, maxPacket+1)...)
	tests := []struct {
		name          string
		data          []byte
		selfDelimited bool
		frames        [][]byte
		size          int
		reason        string
	}{
		{name: "one frame", data: []byte{celt20, 1, 2, 3}, frames: [][]byte{{1, 2, 3}}, size: 4},
		{name: "two frames of the same length", data: []byte{celt20 | 1, 1, 2, 3, 4}, frames: [][]byte{{1, 2}, {3, 4}}, size: 5},
		{name: "two frames of the same length in an odd number of bytes", data: []byte{celt20 | 1, 1, 2, 3}, reason: "odd CBR length"},
		{name: "two frames of their own lengths", data: []byte{celt20 | 2, 1, 9, 8, 7}, frames: [][]byte{{9}, {8, 7}}, size: 5},
		{name: "a first frame longer than the packet", data: []byte{celt20 | 2, 5, 9, 8}, reason: "frame length"},
		{name: "a length in two bytes", data: append([]byte{celt20 | 2, 252, 0}, make([]byte, 252+3)...),
			frames: [][]byte{make([]byte, 252), make([]byte, 3)}, size: 3 + 255},
		{name: "three frames of the same length", data: []byte{celt20 | 3, 3, 1, 2, 3, 4, 5, 6},
			frames: [][]byte{{1, 2}, {3, 4}, {5, 6}}, size: 8},
		{name: "frames of the same length that do not divide the packet", data: []byte{celt20 | 3, 3, 1, 2, 3, 4},
			reason: "CBR length"},
		{name: "frames of their own lengths", data: []byte{celt20 | 3, 0x80 | 3, 1, 2, 9, 8, 8, 7, 7, 7},
			frames: [][]byte{{9}, {8, 8}, {7, 7, 7}}, size: 10},
		{name: "padding", data: []byte{celt20 | 3, 0x40 | 2, 2, 1, 2, 3, 4, 0, 0}, frames: [][]byte{{1, 2}, {3, 4}}, size: 9},
		{name: "padding of 254 bytes and more", data: append([]byte{celt20 | 3, 0x40 | 1, 255, 1, 5}, make([]byte, 255)...),
			frames: [][]byte{{5}}, size: 5 + 255},
		{name: "a padding length past the end", data: []byte{celt20 | 3, 0x40 | 1}, reason: "padding"},
		{name: "padding longer than the packet", data: []byte{celt20 | 3, 0x40 | 1, 9, 1}, reason: "padding"},
		{name: "no frame count", data: []byte{celt20 | 3}, reason: "no frame count"},
		{name: "no frames", data: []byte{celt20 | 3, 0}, reason: "frame count"},
		{name: "more than 120 ms", data: []byte{celt20 | 3, 7, 1, 2, 3, 4, 5, 6, 7}, reason: "frame count"},
		{name: "frames of their own lengths longer than the packet", data: []byte{celt20 | 3, 0x80 | 2, 9, 1}, reason: "frame length"},
		{name: "a frame longer than 1275 bytes", data: long, reason: "frame too long"},
		{name: "an empty packet", data: nil, reason: "empty packet"},
		{name: "self-delimited", data: []byte{celt20, 2, 1, 2, 9, 9}, selfDelimited: true, frames: [][]byte{{1, 2}}, size: 4},
		{name: "self-delimited frames of the same length", data: []byte{celt20 | 1, 1, 1, 2, 9}, selfDelimited: true,
			frames: [][]byte{{1}, {2}}, size: 4},
		{name: "a self-delimited frame longer than the packet", data: []byte{celt20, 5, 1}, selfDelimited: true,
			reason: "frame length"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p packet
			err := parsePacket(tt.data, tt.selfDelimited, &p)
			if tt.reason != "" {
				appErr, ok := errors.FromError(err)
				if !ok {
					t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
				}
				if !appErr.HasRoute("parsePacket.OpusPacketInvalid") {
					t.Errorf("unexpected failure path: %s", appErr.Route())
				}
				if appErr.Metadata["reason"] != tt.reason {
					t.Errorf("reason %v, want %q", appErr.Metadata["reason"], tt.reason)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.count != len(tt.frames) {
				t.Fatalf("%d frames, want %d", p.count, len(tt.frames))
			}
			for i, f := range tt.frames {
				if !bytes.Equal(p.frames[i], f) {
					t.Errorf("frame %d is %v, want %v", i, p.frames[i], f)
				}
			}
			if p.size != tt.size {
				t.Errorf("size %d, want %d", p.size, tt.size)
			}
			if p.toc != tt.data[0] {
				t.Errorf("TOC %#x, want %#x", p.toc, tt.data[0])
			}
		})
	}
}

func TestTOC(t *testing.T) {
	tests := []struct {
		toc       byte
		mode      int
		bandwidth int
		channels  int
		samples   int
	}{
		{0x00, modeSILKOnly, bandwidthNarrowband, 1, 480},
		{0x18, modeSILKOnly, bandwidthNarrowband, 1, 2880},
		{0x2c, modeSILKOnly, bandwidthMediumband, 2, 960},
		{0x48, modeSILKOnly, bandwidthWideband, 1, 960},
		{0x60, modeHybrid, bandwidthSuperwideband, 1, 480},
		{0x78, modeHybrid, bandwidthFullband, 1, 960},
		{0x80, modeCELTOnly, bandwidthNarrowband, 1, 120},
		{0xa4, modeCELTOnly, bandwidthWideband, 2, 120},
		{0xd0, modeCELTOnly, bandwidthSuperwideband, 1, 480},
		{0xf8, modeCELTOnly, bandwidthFullband, 1, 960},
	}
	for _, tt := range tests {
		if m := packetMode(tt.toc); m != tt.mode {
			t.Errorf("TOC %#x: mode %d, want %d", tt.toc, m, tt.mode)
		}
		if b := packetBandwidth(tt.toc); b != tt.bandwidth {
			t.Errorf("TOC %#x: bandwidth %d, want %d", tt.toc, b, tt.bandwidth)
		}
		if c := packetChannels(tt.toc); c != tt.channels {
			t.Errorf("TOC %#x: %d channels, want %d", tt.toc, c, tt.channels)
		}
		if n := samplesPerFrame(tt.toc, 48000); n != tt.samples {
			t.Errorf("TOC %#x: %d samples, want %d", tt.toc, n, tt.samples)
		}
	}
}
