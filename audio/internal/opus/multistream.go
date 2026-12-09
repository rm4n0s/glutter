// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the multistream decoder of
// src/opus_multistream_decoder.c (opus_multistream_decoder_init, opus_multistream_packet_validate,
// opus_multistream_decode_native with opus_copy_channel_out_float, OPUS_RESET_STATE and OPUS_SET_GAIN) and the layout of
// src/opus_multistream.c (validate_layout, get_left_channel, get_right_channel, get_mono_channel), with
// opus_packet_get_nb_samples of src/opus_decoder.c (RFC 7845 §5.1.1). Changed: translated to Go, at 48 kHz only, with the float
// output and the buffer of a stream in the decoder's state, so that a packet allocates nothing; the channels of each stream are
// found once, when the decoder is made.

package opus

import "github.com/rm4n0s/errors"

// MultistreamDecoder decodes the packets of an Opus multistream (the streams of an Ogg Opus file whose channel mapping family
// is not 0), as libopus's opus_multistream_decode_float does: each packet holds one packet of each stream, all self-delimited
// but the last, and each stream's channels go to the output channels that the mapping names.
type MultistreamDecoder struct {
	channels, streams, coupled int
	// mapping is the stream channel of each output channel: below 2·coupled the left or right channel of a coupled stream, then
	// a mono stream, and 255 for a silent channel.
	mapping []byte
	decs    []*Decoder
	buf     [2 * maxFrameSize]float32
}

// NewMultistreamDecoder is opus_multistream_decoder_create at 48 kHz: channels output channels (1 to 255) from streams streams
// (at least 1), of which the first coupled are stereo, with the stream channel of each output channel in mapping (255 for a
// silent one). It fails with OpusDecoderInvalid for a layout that libopus refuses.
func NewMultistreamDecoder(channels, streams, coupled int, mapping []byte) (*MultistreamDecoder, error) {
	if channels > 255 || channels < 1 || coupled > streams || streams < 1 || coupled < 0 || streams > 255-coupled {
		return nil, errors.New(TagOpusDecoderInvalid, "the streams of a multistream decoder are not valid",
			"channels", channels, "streams", streams, "coupled", coupled)
	}
	if len(mapping) != channels {
		return nil, errors.New(TagOpusDecoderInvalid, "the mapping does not have one entry for each channel",
			"channels", channels, "mapping", len(mapping))
	}
	for i, m := range mapping {
		if int(m) >= streams+coupled && m != 255 {
			return nil, errors.New(TagOpusDecoderInvalid, "the mapping names a channel that no stream has",
				"channel", i, "mapping", int(m), "streamChannels", streams+coupled)
		}
	}
	d := &MultistreamDecoder{channels: channels, streams: streams, coupled: coupled, mapping: append([]byte(nil), mapping...)}
	for s := range streams {
		ch := 1
		if s < coupled {
			ch = 2
		}
		dec, err := NewDecoder(ch)
		if err != nil {
			return nil, err
		}
		d.decs = append(d.decs, dec)
	}
	return d, nil
}

// Channels is the number of output channels.
func (d *MultistreamDecoder) Channels() int { return d.channels }

// Reset is OPUS_RESET_STATE: every stream's decoder as it was made.
func (d *MultistreamDecoder) Reset() {
	for _, dec := range d.decs {
		dec.Reset()
	}
}

// SetGain is OPUS_SET_GAIN for every stream (the output gain of an Ogg Opus header, in 1/256 dB).
func (d *MultistreamDecoder) SetGain(q8 int) {
	for _, dec := range d.decs {
		dec.SetGain(q8)
	}
}

// Decode is opus_multistream_decode_float: the packet into out (the output channels interleaved), as many samples for each
// channel as the packet holds, which out must have room for. A nil or empty packet is a lost one: Decode conceals
// len(out)/Channels() samples (a multiple of 120) in every stream. It returns the samples for each channel, and fails with
// OpusPacketInvalid (with a reason) for a packet that is not one packet of each stream of the same length.
func (d *MultistreamDecoder) Decode(packet []byte, out []float32) (int, error) {
	frameSize := min(len(out)/d.channels, maxFrameSize)
	if frameSize <= 0 {
		return 0, errors.New(TagOpusPacketInvalid, "the output has no room for a sample", "reason", "output too short")
	}
	plc := len(packet) == 0
	if !plc {
		if len(packet) < 2*d.streams-1 {
			return 0, errors.New(TagOpusPacketInvalid, "the packet is too short for its streams",
				"reason", "multistream too short", "bytes", len(packet), "streams", d.streams)
		}
		samples, err := d.validate(packet)
		if err != nil {
			return 0, err
		}
		if samples > frameSize {
			return 0, errors.New(TagOpusPacketInvalid, "the output is shorter than the packet",
				"reason", "output too short", "frameSize", frameSize, "samples", samples)
		}
	}
	data := packet
	for s, dec := range d.decs {
		var in []byte
		if !plc {
			in = data
		}
		n, err := dec.decodeNative(in, d.buf[:frameSize*dec.channels], frameSize, false, s != d.streams-1)
		if err != nil {
			return 0, err
		}
		if !plc {
			data = data[dec.pkt.size:]
		}
		frameSize = n
		if s < d.coupled {
			d.copyOut(out, 2*s, 0, 2, frameSize)
			d.copyOut(out, 2*s+1, 1, 2, frameSize)
		} else {
			d.copyOut(out, s+d.coupled, 0, 1, frameSize)
		}
	}
	for c, m := range d.mapping {
		if m == 255 {
			for i := range frameSize {
				out[i*d.channels+c] = 0
			}
		}
	}
	return frameSize, nil
}

// copyOut is opus_copy_channel_out_float for every output channel that the mapping gives the stream channel id: channel off of
// the stream's buffer, whose samples are stride apart.
func (d *MultistreamDecoder) copyOut(out []float32, id, off, stride, frameSize int) {
	for c, m := range d.mapping {
		if int(m) != id {
			continue
		}
		for i := range frameSize {
			out[i*d.channels+c] = d.buf[i*stride+off]
		}
	}
}

// validate is opus_multistream_packet_validate: every stream's packet parses, and all have the same length, which it returns.
func (d *MultistreamDecoder) validate(data []byte) (int, error) {
	var p packet
	samples := 0
	for s := range d.streams {
		if len(data) == 0 {
			return 0, errors.New(TagOpusPacketInvalid, "the packet ends before its last stream",
				"reason", "missing stream", "stream", s)
		}
		if err := parsePacket(data, s != d.streams-1, &p); err != nil {
			return 0, err
		}
		n := PacketSamples(data[:p.size])
		if n < 0 {
			return 0, errors.New(TagOpusPacketInvalid, "a stream's packet is longer than 120 ms",
				"reason", "packet too long", "stream", s)
		}
		if s != 0 && n != samples {
			return 0, errors.New(TagOpusPacketInvalid, "the streams of the packet have different lengths",
				"reason", "streams of different lengths", "stream", s, "samples", n, "first", samples)
		}
		samples = n
		data = data[p.size:]
	}
	return samples, nil
}

// PacketSamples is opus_packet_get_nb_samples at 48 kHz: the samples of each channel that a packet holds, from its TOC byte and
// frame count, or -1 when it has no TOC byte, no frame count, or more than 120 ms.
func PacketSamples(data []byte) int {
	if len(data) < 1 {
		return -1
	}
	count := 1
	switch data[0] & 0x3 {
	case 0:
	case 3:
		if len(data) < 2 {
			return -1
		}
		count = int(data[1] & 0x3f)
	default:
		count = 2
	}
	n := count * samplesPerFrame(data[0], 48000)
	if n*25 > 48000*3 {
		return -1
	}
	return n
}
