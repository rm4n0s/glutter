// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the Opus decoder of src/opus_decoder.c (struct
// OpusDecoder, opus_decoder_init, smooth_fade, opus_decode_frame, opus_decode_native, opus_decode_float and OPUS_RESET_STATE; RFC
// 6716 §4). Changed: translated to Go, at 48 kHz only, with the float output of opus_decode_float (no soft clipping), without the
// deep PLC, DRED, OSCE and QEXT, and with every buffer in the decoder's state, so that a packet allocates nothing.

package opus

import "github.com/rm4n0s/errors"

// The frame sizes of 48 kHz.
const (
	f20  = 48000 / 50
	f10  = f20 >> 1
	f5   = f10 >> 1
	f2_5 = f5 >> 1
	// maxFrameSize is the longest packet: 120 ms.
	maxFrameSize = 48000 / 25 * 3
)

// Decoder decodes the packets of an Opus stream at 48 kHz, as libopus's opus_decode_float does.
type Decoder struct {
	channels   int
	silk       silkDecoder
	celt       celtDecoder
	decCtl     silkDecControlStruct
	decodeGain int

	// From here on, what Reset clears (OPUS_DECODER_RESET_START).
	streamChannels     int
	bandwidth          int
	mode               int
	prevMode           int
	frameSize          int
	prevRedundancy     bool
	lastPacketDuration int
	rangeFinal         uint32

	// Scratch memory of a packet.
	dec               rangeDecoder
	pkt               packet
	pcmTransitionCELT [f5 * 2]float32
	pcmTransitionSILK [f5 * 2]float32
	redundantAudio    [f5 * 2]float32
	pcmSILK           [f10 * 2]float32
}

// NewDecoder is opus_decoder_create: a decoder of channels (1 or 2) channels at 48 kHz.
func NewDecoder(channels int) (*Decoder, error) {
	if channels != 1 && channels != 2 {
		return nil, errors.New(TagOpusDecoderInvalid, "an Opus decoder has 1 or 2 channels", "channels", channels)
	}
	d := &Decoder{channels: channels}
	if err := d.celt.init(48000, channels); err != nil {
		return nil, err
	}
	d.silk.init()
	d.decCtl.apiSampleRate = 48000
	d.decCtl.nChannelsAPI = channels
	d.streamChannels = channels
	d.prevMode = 0
	d.frameSize = 48000 / 400
	return d, nil
}

// Channels is the number of channels of the decoder's output.
func (d *Decoder) Channels() int { return d.channels }

// Reset is OPUS_RESET_STATE: the decoder as it was made, for a stream that does not go on from the last packet.
func (d *Decoder) Reset() {
	d.bandwidth = 0
	d.mode = 0
	d.prevMode = 0
	d.prevRedundancy = false
	d.lastPacketDuration = 0
	d.rangeFinal = 0
	d.celt.reset()
	d.silk.reset()
	d.streamChannels = d.channels
	d.frameSize = 48000 / 400
}

// FinalRange is OPUS_GET_FINAL_RANGE: the state of the range decoder after the last packet, which an encoder's can be checked
// against.
func (d *Decoder) FinalRange() uint32 { return d.rangeFinal }

// LastPacketDuration is OPUS_GET_LAST_PACKET_DURATION: the samples of each channel of the last packet decoded or concealed.
func (d *Decoder) LastPacketDuration() int { return d.lastPacketDuration }

// SetGain is OPUS_SET_GAIN: a gain applied to the output, in 1/256 dB (the output gain of an Ogg Opus header), from -32768 to
// 32767.
func (d *Decoder) SetGain(q8 int) { d.decodeGain = max(min(q8, 32767), -32768) }

// Decode is opus_decode_float: the packet into out (the channels interleaved, scaled to ±1; a loud stream may go past it), as many
// samples for each channel as the packet holds, which out must have room for (at most 120 ms, 5,760 samples). A nil or empty
// packet is a lost one: Decode conceals len(out)/Channels() samples, a multiple of 2.5 ms (120 samples). It returns the samples
// for each channel.
func (d *Decoder) Decode(packet []byte, out []float32) (int, error) {
	return d.decodeNative(packet, out, len(out)/d.channels, false, false)
}

// DecodeFEC is opus_decode_float with decode_fec: the packet that comes after a lost one gives, from its forward error correction
// (SILK's LBRR data), the lost packet's last len(out)/Channels() samples, and conceals the rest. Without that data it conceals all
// of them. It returns the samples for each channel.
func (d *Decoder) DecodeFEC(packet []byte, out []float32) (int, error) {
	return d.decodeNative(packet, out, len(out)/d.channels, true, false)
}

// smoothFade is smooth_fade: in1 faded into in2 over overlap samples with the square of CELT's window.
func smoothFade(in1, in2, out []float32, overlap, channels int, window []float32) {
	for c := range channels {
		for i := range overlap {
			w := window[i]
			w = w * w
			out[i*channels+c] = w*in2[i*channels+c] + (1-w)*in1[i*channels+c]
		}
	}
}

// celtEndBand is the last band of CELT for a bandwidth.
func celtEndBand(bandwidth int) int {
	switch bandwidth {
	case bandwidthNarrowband:
		return 13
	case bandwidthMediumband, bandwidthWideband:
		return 17
	case bandwidthSuperwideband:
		return 19
	}
	return 21
}

// decodeFrame is opus_decode_frame: a frame of data (nil, or of at most one byte, for a lost one) into pcm, at most frameSize
// samples for each channel. decodeFEC decodes SILK's LBRR data in place of the frame. It returns the samples for each channel.
func (d *Decoder) decodeFrame(data []byte, pcm []float32, frameSize int, decodeFEC bool) (int, error) {
	ch := d.channels
	if frameSize < f2_5 {
		return 0, errors.New(TagOpusPacketInvalid, "the output is shorter than 2.5 ms",
			"reason", "output too short", "frameSize", frameSize)
	}
	frameSize = min(frameSize, maxFrameSize)
	length := len(data)
	// A frame of 0 or 1 byte (1 or 2 with the TOC byte) is concealed, for no longer than the TOC byte says.
	if length <= 1 {
		data = nil
		frameSize = min(frameSize, d.frameSize)
	}
	var audiosize, mode, bandwidth int
	if data != nil {
		audiosize = d.frameSize
		mode = d.mode
		bandwidth = d.bandwidth
		d.dec.init(data)
	} else {
		audiosize = frameSize
		// The concealment runs in the last mode (CELT after a frame with CELT redundancy).
		mode = d.prevMode
		if d.prevRedundancy {
			mode = modeCELTOnly
		}
		bandwidth = 0
		if mode == 0 {
			// Before any packet, all the decoder can give is silence.
			clear(pcm[:audiosize*ch])
			return audiosize, nil
		}
		// The concealment runs on 2.5 (CELT), 5 (CELT), 10 or 20 ms, not on 12.5 or 30 ms.
		if audiosize > f20 {
			for audiosize > 0 {
				ret, err := d.decodeFrame(nil, pcm, min(audiosize, f20), false)
				if err != nil {
					return 0, err
				}
				pcm = pcm[ret*ch:]
				audiosize -= ret
			}
			return frameSize, nil
		} else if audiosize < f20 {
			if audiosize > f10 {
				audiosize = f10
			} else if mode != modeSILKOnly && audiosize > f5 && audiosize < f10 {
				audiosize = f5
			}
		}
	}
	celtAccum := mode != modeCELTOnly
	transition := data != nil && d.prevMode > 0 &&
		((mode == modeCELTOnly && d.prevMode != modeCELTOnly && !d.prevRedundancy) ||
			(mode != modeCELTOnly && d.prevMode == modeCELTOnly))
	var pcmTransition []float32
	if transition && mode == modeCELTOnly {
		pcmTransition = d.pcmTransitionCELT[:f5*ch]
		if _, err := d.decodeFrame(nil, pcmTransition, min(f5, audiosize), false); err != nil {
			return 0, err
		}
	}
	if audiosize > frameSize {
		return 0, errors.New(TagOpusPacketInvalid, "the output is shorter than the frame",
			"reason", "output too short", "frameSize", frameSize, "samples", audiosize)
	}
	frameSize = audiosize
	// SILK.
	if mode != modeCELTOnly {
		pcmTooSmall := frameSize < f10
		pcmPtr := pcm
		if pcmTooSmall {
			pcmPtr = d.pcmSILK[:f10*ch]
		}
		if d.prevMode == modeCELTOnly {
			d.silk.reset()
		}
		// SILK's concealment does not make frames shorter than 10 ms.
		d.decCtl.payloadSizeMs = max(10, 1000*audiosize/48000)
		if data != nil {
			d.decCtl.nChannelsInternal = d.streamChannels
			if mode == modeSILKOnly {
				switch bandwidth {
				case bandwidthNarrowband:
					d.decCtl.internalSampleRate = 8000
				case bandwidthMediumband:
					d.decCtl.internalSampleRate = 12000
				default:
					d.decCtl.internalSampleRate = 16000
				}
			} else {
				d.decCtl.internalSampleRate = 16000
			}
		}
		lostFlag := flagDecodeNormal
		if data == nil {
			lostFlag = flagPacketLost
		} else if decodeFEC {
			lostFlag = flagDecodeLBRR
		}
		for decoded := 0; decoded < frameSize; {
			n := d.silk.decode(&d.decCtl, lostFlag, decoded == 0, &d.dec, pcmPtr)
			pcmPtr = pcmPtr[n*ch:]
			decoded += n
		}
		if pcmTooSmall {
			copy(pcm[:frameSize*ch], d.pcmSILK[:frameSize*ch])
		}
	}
	startBand := 0
	redundancy, celtToSILK := false, false
	redundancyBytes := 0
	if !decodeFEC && mode != modeCELTOnly && data != nil && d.dec.tell()+17+20*boolInt(mode == modeHybrid) <= 8*length {
		// A redundant band of 0 to 8 kHz.
		if mode == modeHybrid {
			redundancy = d.dec.bitLogp(12)
		} else {
			redundancy = true
		}
		if redundancy {
			celtToSILK = d.dec.bitLogp(1)
			// At least two bytes, in the SILK case because of the check above.
			if mode == modeHybrid {
				redundancyBytes = int(d.dec.uint(256)) + 2
			} else {
				redundancyBytes = length - (d.dec.tell()+7)>>3
			}
			length -= redundancyBytes
			// Never so in a valid packet; what follows is not normative.
			if length*8 < d.dec.tell() {
				length = 0
				redundancyBytes = 0
				redundancy = false
			}
			// The raw bits of the range decoder end before the redundancy.
			d.dec.storage -= uint32(redundancyBytes)
		}
	}
	if mode != modeCELTOnly {
		startBand = 17
	}
	if redundancy {
		transition = false
	}
	if transition && mode != modeCELTOnly {
		pcmTransition = d.pcmTransitionSILK[:f5*ch]
		if _, err := d.decodeFrame(nil, pcmTransition, min(f5, audiosize), false); err != nil {
			return 0, err
		}
	}
	if bandwidth != 0 {
		d.celt.end = celtEndBand(bandwidth)
	}
	d.celt.streamChannels = d.streamChannels
	redundantAudio := d.redundantAudio[:f5*ch]
	var redundantRng uint32
	var redundantData []byte
	if redundancy {
		redundantData = data[length : length+redundancyBytes]
	}
	// The redundant frame of 5 ms from CELT to SILK. It is decoded even when the last frame did not use CELT, for the final range.
	if redundancy && celtToSILK {
		d.celt.start = 0
		if _, err := d.celt.decode(redundantData, redundantAudio, f5, nil, false); err != nil {
			return 0, err
		}
		redundantRng = d.celt.finalRange()
	}
	// After the concealment.
	d.celt.start = startBand
	var celtErr error
	if mode != modeSILKOnly {
		celtFrameSize := min(f20, frameSize)
		// The previous CELT state is discarded.
		if mode != d.prevMode && d.prevMode > 0 && !d.prevRedundancy {
			d.celt.reset()
		}
		var celtData []byte
		var dec *rangeDecoder
		if !decodeFEC && data != nil {
			celtData = data[:length]
			dec = &d.dec
		}
		_, celtErr = d.celt.decode(celtData, pcm, celtFrameSize, dec, celtAccum)
		d.rangeFinal = d.celt.finalRange()
	} else {
		if !celtAccum {
			clear(pcm[:frameSize*ch])
		}
		// From hybrid to SILK, CELT's MDCT fades out by decoding a frame of silence.
		if d.prevMode == modeHybrid && (!redundancy || !celtToSILK || !d.prevRedundancy) {
			d.celt.start = 0
			silence := [2]byte{0xFF, 0xFF}
			if _, err := d.celt.decode(silence[:], pcm, f2_5, nil, celtAccum); err != nil {
				return 0, err
			}
		}
		d.rangeFinal = d.dec.rng
	}
	window := window120[:]
	// The redundant frame of 5 ms from SILK to CELT.
	if redundancy && !celtToSILK {
		d.celt.reset()
		d.celt.start = 0
		if _, err := d.celt.decode(redundantData, redundantAudio, f5, nil, false); err != nil {
			return 0, err
		}
		redundantRng = d.celt.finalRange()
		tail := pcm[ch*(frameSize-f2_5):]
		smoothFade(tail, redundantAudio[ch*f2_5:], tail, f2_5, ch, window)
	}
	// The redundant frame from CELT to SILK, unless the last frame did not use CELT (when the first redundant frame of a change
	// from SILK was lost).
	if redundancy && celtToSILK && (d.prevMode != modeSILKOnly || d.prevRedundancy) {
		copy(pcm[:ch*f2_5], redundantAudio[:ch*f2_5])
		smoothFade(redundantAudio[ch*f2_5:], pcm[ch*f2_5:], pcm[ch*f2_5:], f2_5, ch, window)
	}
	if transition {
		if audiosize >= f5 {
			copy(pcm[:ch*f2_5], pcmTransition[:ch*f2_5])
			smoothFade(pcmTransition[ch*f2_5:], pcm[ch*f2_5:], pcm[ch*f2_5:], f2_5, ch, window)
		} else {
			// Too short for a clean change; this is the best that can be done.
			smoothFade(pcmTransition, pcm, pcm, f2_5, ch, window)
		}
	}
	if d.decodeGain != 0 {
		gain := exp2(6.48814081e-4 * float32(d.decodeGain))
		for i := range frameSize * ch {
			pcm[i] *= gain
		}
	}
	if length <= 1 {
		d.rangeFinal = 0
	} else {
		d.rangeFinal ^= redundantRng
	}
	d.prevMode = mode
	d.prevRedundancy = redundancy && !celtToSILK
	if celtErr != nil {
		return 0, celtErr
	}
	return audiosize, nil
}

// decodeNative is opus_decode_native: a packet (nil or empty for a lost one) into pcm, which has room for frameSize samples of
// each channel.
func (d *Decoder) decodeNative(data []byte, pcm []float32, frameSize int, decodeFEC, selfDelimited bool) (int, error) {
	ch := d.channels
	if len(pcm) < frameSize*ch {
		frameSize = len(pcm) / ch
	}
	// Concealment and FEC take multiples of 2.5 ms.
	if (decodeFEC || len(data) == 0) && frameSize%(48000/400) != 0 {
		return 0, errors.New(TagOpusPacketInvalid, "a lost packet is concealed in multiples of 2.5 ms",
			"reason", "concealed length", "frameSize", frameSize)
	}
	if len(data) == 0 {
		pcmCount := 0
		for pcmCount < frameSize {
			ret, err := d.decodeFrame(nil, pcm[pcmCount*ch:], frameSize-pcmCount, false)
			if err != nil {
				return 0, err
			}
			pcmCount += ret
		}
		d.lastPacketDuration = pcmCount
		return pcmCount, nil
	}
	packetMode := packetMode(data[0])
	packetBandwidth := packetBandwidth(data[0])
	packetFrameSize := samplesPerFrame(data[0], 48000)
	packetStreamChannels := packetChannels(data[0])
	p := &d.pkt
	if err := parsePacket(data, selfDelimited, p); err != nil {
		return 0, err
	}
	if decodeFEC {
		// Without FEC in the packet, the concealment runs.
		if frameSize < packetFrameSize || packetMode == modeCELTOnly || d.mode == modeCELTOnly {
			return d.decodeNative(nil, pcm, frameSize, false, false)
		}
		// The concealment runs on everything but the length that the FEC may have.
		durationCopy := d.lastPacketDuration
		if frameSize-packetFrameSize != 0 {
			if _, err := d.decodeNative(nil, pcm, frameSize-packetFrameSize, false, false); err != nil {
				d.lastPacketDuration = durationCopy
				return 0, err
			}
		}
		d.mode = packetMode
		d.bandwidth = packetBandwidth
		d.frameSize = packetFrameSize
		d.streamChannels = packetStreamChannels
		if _, err := d.decodeFrame(p.frames[0], pcm[ch*(frameSize-packetFrameSize):], packetFrameSize, true); err != nil {
			return 0, err
		}
		d.lastPacketDuration = frameSize
		return frameSize, nil
	}
	if p.count*packetFrameSize > frameSize {
		return 0, errors.New(TagOpusPacketInvalid, "the output is shorter than the packet",
			"reason", "output too short", "frameSize", frameSize, "samples", p.count*packetFrameSize)
	}
	// The state changes last, so that an invalid packet does not change it.
	d.mode = packetMode
	d.bandwidth = packetBandwidth
	d.frameSize = packetFrameSize
	d.streamChannels = packetStreamChannels
	nbSamples := 0
	for i := range p.count {
		ret, err := d.decodeFrame(p.frames[i], pcm[nbSamples*ch:], frameSize-nbSamples, false)
		if err != nil {
			return 0, err
		}
		nbSamples += ret
	}
	d.lastPacketDuration = nbSamples
	return nbSamples, nil
}
