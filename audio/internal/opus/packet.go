// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the TOC byte and the frame packing of src/opus.c
// (parse_size, opus_packet_get_samples_per_frame, opus_packet_parse_impl; RFC 6716 §3) and opus_packet_has_lbrr of
// src/opus_decoder.c. Changed: translated to Go, the frames as
// slices of the packet, an error with a reason in place of OPUS_INVALID_PACKET.

package opus

import "github.com/rm4n0s/errors"

// maxFrames is the most frames of a packet: 120 ms of 2.5 ms frames.
const maxFrames = 48

// Modes of the TOC byte.
const (
	modeSILKOnly = 1000 + iota
	modeHybrid
	modeCELTOnly
)

// Bandwidths of the TOC byte, as OPUS_BANDWIDTH_* numbers them.
const (
	bandwidthNarrowband    = 1101
	bandwidthMediumband    = 1102
	bandwidthWideband      = 1103
	bandwidthSuperwideband = 1104
	bandwidthFullband      = 1105
)

// packetMode is opus_packet_get_mode.
func packetMode(toc byte) int {
	switch {
	case toc&0x80 != 0:
		return modeCELTOnly
	case toc&0x60 == 0x60:
		return modeHybrid
	}
	return modeSILKOnly
}

// packetBandwidth is opus_packet_get_bandwidth.
func packetBandwidth(toc byte) int {
	switch {
	case toc&0x80 != 0:
		bw := bandwidthMediumband + int((toc>>5)&0x3)
		if bw == bandwidthMediumband {
			bw = bandwidthNarrowband
		}
		return bw
	case toc&0x60 == 0x60:
		if toc&0x10 != 0 {
			return bandwidthFullband
		}
		return bandwidthSuperwideband
	}
	return bandwidthNarrowband + int((toc>>5)&0x3)
}

// packetChannels is opus_packet_get_nb_channels.
func packetChannels(toc byte) int {
	if toc&0x4 != 0 {
		return 2
	}
	return 1
}

// samplesPerFrame is opus_packet_get_samples_per_frame: the samples of each frame of a packet with the TOC byte toc at the rate fs.
func samplesPerFrame(toc byte, fs int) int {
	switch {
	case toc&0x80 != 0:
		return (fs << ((toc >> 3) & 0x3)) / 400
	case toc&0x60 == 0x60:
		if toc&0x08 != 0 {
			return fs / 50
		}
		return fs / 100
	}
	size := int((toc >> 3) & 0x3)
	if size == 3 {
		return fs * 60 / 1000
	}
	return (fs << size) / 100
}

// parseSize is parse_size: a frame's length of one or two bytes, and the bytes it took (-1 when data is too short).
func parseSize(data []byte) (size, n int) {
	switch {
	case len(data) < 1:
		return -1, -1
	case data[0] < 252:
		return int(data[0]), 1
	case len(data) < 2:
		return -1, -1
	}
	return 4*int(data[1]) + int(data[0]), 2
}

// packet is a parsed packet.
type packet struct {
	toc    byte
	count  int
	frames [maxFrames][]byte
	// size is the bytes of the packet up to the end of its padding: of the whole packet unless it is self-delimited.
	size int
}

// parsePacket is opus_packet_parse_impl: the TOC byte and the frames of data into p. A self-delimited packet (the streams of a
// multistream packet but the last, RFC 6716 appendix B) gives the length of its last frame too.
func parsePacket(data []byte, selfDelimited bool, p *packet) error {
	if len(data) == 0 {
		return errors.New(TagOpusPacketInvalid, "the packet is empty", "reason", "empty packet")
	}
	framesize := samplesPerFrame(data[0], 48000)
	cbr := false
	toc := data[0]
	pos := 1
	length := len(data) - 1
	lastSize := length
	var sizes [maxFrames]int
	var count, pad int
	switch toc & 0x3 {
	case 0:
		count = 1
	case 1:
		count = 2
		cbr = true
		if !selfDelimited {
			if length&1 != 0 {
				return errors.New(TagOpusPacketInvalid, "two frames of the same length have an odd number of bytes",
					"reason", "odd CBR length", "bytes", length)
			}
			lastSize = length / 2
			sizes[0] = lastSize
		}
	case 2:
		count = 2
		size, n := parseSize(data[pos:])
		if size < 0 || size > length-n {
			return errors.New(TagOpusPacketInvalid, "the first of two frames is longer than the packet",
				"reason", "frame length", "bytes", length)
		}
		sizes[0] = size
		length -= n
		pos += n
		lastSize = length - size
	default:
		if length < 1 {
			return errors.New(TagOpusPacketInvalid, "the packet has no frame count", "reason", "no frame count")
		}
		ch := data[pos]
		pos++
		count = int(ch & 0x3f)
		if count <= 0 || framesize*count > 5760 {
			return errors.New(TagOpusPacketInvalid, "the packet has no frames or more than 120 ms of them",
				"reason", "frame count", "frames", count)
		}
		length--
		if ch&0x40 != 0 {
			for {
				if length <= 0 {
					return errors.New(TagOpusPacketInvalid, "the packet ends in its padding length", "reason", "padding")
				}
				b := int(data[pos])
				pos++
				length--
				tmp := b
				if b == 255 {
					tmp = 254
				}
				length -= tmp
				pad += tmp
				if b != 255 {
					break
				}
			}
		}
		if length < 0 {
			return errors.New(TagOpusPacketInvalid, "the padding is longer than the packet", "reason", "padding")
		}
		cbr = ch&0x80 == 0
		if !cbr {
			lastSize = length
			for i := range count - 1 {
				size, n := parseSize(data[pos : pos+length])
				if size < 0 || size > length-n {
					return errors.New(TagOpusPacketInvalid, "a frame is longer than the packet",
						"reason", "frame length", "frame", i)
				}
				sizes[i] = size
				length -= n
				pos += n
				lastSize -= n + size
			}
			if lastSize < 0 {
				return errors.New(TagOpusPacketInvalid, "the frames are longer than the packet", "reason", "frame length")
			}
		} else if !selfDelimited {
			lastSize = length / count
			if lastSize*count != length {
				return errors.New(TagOpusPacketInvalid, "frames of the same length do not divide the packet",
					"reason", "CBR length", "bytes", length, "frames", count)
			}
			for i := range count - 1 {
				sizes[i] = lastSize
			}
		}
	}
	if selfDelimited {
		size, n := parseSize(data[pos : pos+length])
		if size < 0 || size > length-n {
			return errors.New(TagOpusPacketInvalid, "the last frame is longer than the packet", "reason", "frame length")
		}
		length -= n
		pos += n
		if cbr {
			if size*count > length {
				return errors.New(TagOpusPacketInvalid, "frames of the same length are longer than the packet",
					"reason", "frame length")
			}
			for i := range count - 1 {
				sizes[i] = size
			}
		} else if n+size > lastSize {
			return errors.New(TagOpusPacketInvalid, "the last frame is longer than the packet", "reason", "frame length")
		}
		sizes[count-1] = size
	} else {
		if lastSize > maxPacket {
			return errors.New(TagOpusPacketInvalid, "a frame is longer than 1275 bytes",
				"reason", "frame too long", "bytes", lastSize)
		}
		sizes[count-1] = lastSize
	}
	for i := range count {
		p.frames[i] = data[pos : pos+sizes[i] : pos+sizes[i]]
		pos += sizes[i]
	}
	p.toc = toc
	p.count = count
	p.size = pos + pad
	return nil
}

// PacketHasLBRR is opus_packet_has_lbrr: whether the packet has SILK's LBRR data, the forward error correction of the packet before
// it, which DecodeFEC recovers.
func PacketHasLBRR(data []byte) bool {
	if len(data) == 0 || packetMode(data[0]) == modeCELTOnly {
		return false
	}
	nbFrames := 1
	if fs := samplesPerFrame(data[0], 48000); fs > 960 {
		nbFrames = fs / 960
	}
	var p packet
	if err := parsePacket(data, false, &p); err != nil || len(p.frames[0]) == 0 {
		return false
	}
	b := p.frames[0][0]
	lbrr := (b>>(7-nbFrames))&1 != 0
	if packetChannels(data[0]) == 2 {
		lbrr = lbrr || (b>>(6-2*nbFrames))&1 != 0
	}
	return lbrr
}
