// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the CELT decoder of celt/celt_decoder.c
// (struct OpusCustomDecoder, celt_decoder_init, OPUS_RESET_STATE, deemphasis, celt_synthesis, tf_decode, celt_plc_pitch_search,
// prefilter_and_fold, celt_decode_lost and celt_decode_with_ec; RFC 6716 §4.3). Changed: translated to Go, floating point only,
// for the 48 kHz mode of Opus (no custom modes, no QEXT, no deep PLC, no DRED), with every buffer in the decoder's state, so that
// a frame allocates nothing.

package opus

import "github.com/rm4n0s/errors"

// maxFrame is the most samples of a CELT frame for each channel: 20 ms at 48 kHz.
const maxFrame = modeShortMdct << modeMaxLM

// plcLagStep is the step of the lag window of the concealment's prediction (0.008f), a variable so that its square is rounded
// to float32 as libopus rounds it.
var plcLagStep = float32(0.008)

// maxPacket is the most bytes of a frame (1275, RFC 6716 §3.4 R2).
const maxPacket = 1275

// The kinds of frame of the decoder's last_frame_type.
const (
	frameNone = iota
	frameNormal
	framePLCNoise
	framePLCPeriodic
)

// celtDecoder is OpusCustomDecoder of the 48 kHz mode.
type celtDecoder struct {
	channels       int // channels: of the output
	streamChannels int // stream_channels: of the stream
	downsample     int
	start, end     int
	disableInv     bool

	// From here on, what reset clears (DECODER_RESET_START).
	rng                                   uint32
	decodeErr                             bool
	lastPitchIndex                        int
	lossDuration                          int
	plcDuration                           int
	lastFrameType                         int
	skipPLC                               bool
	postfilterPeriod, postfilterPeriodOld int
	postfilterGain, postfilterGainOld     float32
	postfilterTapset, postfilterTapsetOld int
	prefilterAndFold                      bool
	preemphMemD                           [2]float32
	decodeMem                             [2][decodeBufferSize + modeOverlap]float32
	oldBandE, oldLogE                     [2 * modeNbEBands]float32
	oldLogE2, backgroundLogE              [2 * modeNbEBands]float32
	lpc                                   [2][lpcOrder]float32

	// Scratch memory of a frame.
	dec           rangeDecoder
	bands         bandCtx
	alloc         allocation
	plc           plcScratch
	x             [2 * maxFrame]float32
	freq          [maxFrame]float32
	freq2         [maxFrame]float32
	tfRes         [modeNbEBands]int
	capv          [modeNbEBands]int
	offsets       [modeNbEBands]int
	fineQuant     [modeNbEBands]int
	pulses        [modeNbEBands]int
	finePriority  [modeNbEBands]int
	collapseMasks [2 * modeNbEBands]uint8
}

// init is celt_decoder_init: a decoder of channels channels whose output is at rate (48, 24, 16, 12 or 8 kHz).
func (d *celtDecoder) init(rate, channels int) error {
	if channels < 1 || channels > 2 {
		return errors.New(TagOpusDecoderInvalid, "an Opus decoder has 1 or 2 channels", "channels", channels)
	}
	ds := resamplingFactor(rate)
	if ds == 0 {
		return errors.New(TagOpusDecoderInvalid, "Opus decodes at 48, 24, 16, 12 or 8 kHz", "rate", rate)
	}
	d.channels = channels
	d.streamChannels = channels
	d.downsample = ds
	d.start = 0
	d.end = modeEffEBands
	d.disableInv = channels == 1
	d.reset()
	return nil
}

// reset is OPUS_RESET_STATE.
func (d *celtDecoder) reset() {
	d.rng = 0
	d.decodeErr = false
	d.lastPitchIndex = 0
	d.lossDuration = 0
	d.plcDuration = 0
	d.postfilterPeriod, d.postfilterPeriodOld = 0, 0
	d.postfilterGain, d.postfilterGainOld = 0, 0
	d.postfilterTapset, d.postfilterTapsetOld = 0, 0
	d.prefilterAndFold = false
	d.preemphMemD = [2]float32{}
	d.decodeMem = [2][decodeBufferSize + modeOverlap]float32{}
	d.oldBandE = [2 * modeNbEBands]float32{}
	d.backgroundLogE = [2 * modeNbEBands]float32{}
	d.lpc = [2][lpcOrder]float32{}
	for i := range d.oldLogE {
		d.oldLogE[i] = -28
		d.oldLogE2[i] = -28
	}
	d.skipPLC = true
	d.lastFrameType = frameNone
}

// finalRange is OPUS_GET_FINAL_RANGE: the state of the range decoder after the last frame.
func (d *celtDecoder) finalRange() uint32 { return d.rng }

// deemphasis is deemphasis: the de-emphasis of the n samples of each channel at the decoder's output into pcm (interleaved,
// decimated by downsample), added to what pcm holds when accum is true.
func (d *celtDecoder) deemphasis(pcm []float32, n int, accum bool) {
	const verySmall = 1e-30
	const sigToRes = 1 / float32(32768)
	cc := d.channels
	coef0 := preemph[0]
	nd := n / d.downsample
	scratch := d.freq[:n]
	for c := range cc {
		x := d.decodeMem[c][decodeBufferSize-n:]
		m := d.preemphMemD[c]
		switch {
		case d.downsample > 1:
			for j := range n {
				tmp := x[j] + verySmall + m
				m = coef0 * tmp
				scratch[j] = tmp
			}
			if accum {
				for j := range nd {
					pcm[j*cc+c] += sigToRes * scratch[j*d.downsample]
				}
			} else {
				for j := range nd {
					pcm[j*cc+c] = sigToRes * scratch[j*d.downsample]
				}
			}
		case accum:
			for j := range n {
				tmp := x[j] + m + verySmall
				m = coef0 * tmp
				pcm[j*cc+c] += sigToRes * tmp
			}
		default:
			for j := range n {
				tmp := x[j] + verySmall + m
				m = coef0 * tmp
				pcm[j*cc+c] = sigToRes * tmp
			}
		}
		d.preemphMemD[c] = m
	}
}

// synthesis is celt_synthesis: the bands of x, with the energies oldBandE, through the inverse MDCT into the last n samples of
// each channel's history (and the overlap after them).
func (d *celtDecoder) synthesis(x []float32, oldBandE []float32, start, effEnd, c, cc int, isTransient bool, lm int,
	silence bool) {
	n := modeShortMdct << lm
	m := 1 << lm
	b, nb, shift := 1, modeShortMdct<<lm, modeMaxLM-lm
	if isTransient {
		b, nb, shift = m, modeShortMdct, modeMaxLM
	}
	freq := d.freq[:n]
	window := window120[:]
	out := func(ch int) []float32 { return d.decodeMem[ch][decodeBufferSize-n:] }
	switch {
	case cc == 2 && c == 1:
		// A mono stream into two channels.
		denormaliseBands(x, freq, oldBandE, start, effEnd, m, d.downsample, silence)
		for blk := range b {
			mdctBackward(freq[blk:], out(0)[nb*blk:], window, modeOverlap, shift, b)
		}
		for blk := range b {
			mdctBackward(freq[blk:], out(1)[nb*blk:], window, modeOverlap, shift, b)
		}
	case cc == 1 && c == 2:
		// A stereo stream mixed down to mono.
		freq2 := d.freq2[:n]
		denormaliseBands(x, freq, oldBandE, start, effEnd, m, d.downsample, silence)
		denormaliseBands(x[n:], freq2, oldBandE[modeNbEBands:], start, effEnd, m, d.downsample, silence)
		for i := range n {
			freq[i] = .5*freq[i] + .5*freq2[i]
		}
		for blk := range b {
			mdctBackward(freq[blk:], out(0)[nb*blk:], window, modeOverlap, shift, b)
		}
	default:
		for ch := range cc {
			denormaliseBands(x[ch*n:], freq, oldBandE[ch*modeNbEBands:], start, effEnd, m, d.downsample, silence)
			for blk := range b {
				mdctBackward(freq[blk:], out(ch)[nb*blk:], window, modeOverlap, shift, b)
			}
		}
	}
}

// tfDecode is tf_decode: the time-frequency resolution of each band.
func tfDecode(start, end int, isTransient bool, tfRes []int, lm int, dec *rangeDecoder) {
	budget := int(dec.storage) * 8
	tell := dec.tell()
	logp := 4
	if isTransient {
		logp = 2
	}
	tfSelectRsv := 0
	if lm > 0 && tell+logp+1 <= budget {
		tfSelectRsv = 1
	}
	budget -= tfSelectRsv
	tfChanged, curr := 0, 0
	for i := start; i < end; i++ {
		if tell+logp <= budget {
			curr ^= boolInt(dec.bitLogp(uint(logp)))
			tell = dec.tell()
			tfChanged |= curr
		}
		tfRes[i] = curr
		logp = 5
		if isTransient {
			logp = 4
		}
	}
	tr := 4 * boolInt(isTransient)
	tfSelect := 0
	if tfSelectRsv != 0 && tfSelectTable[lm][tr+0+tfChanged] != tfSelectTable[lm][tr+2+tfChanged] {
		tfSelect = boolInt(dec.bitLogp(1))
	}
	for i := start; i < end; i++ {
		tfRes[i] = int(tfSelectTable[lm][tr+2*tfSelect+tfRes[i]])
	}
}

// plcPitchSearch is celt_plc_pitch_search: the pitch period of the decoder's history.
func (d *celtDecoder) plcPitchSearch() int {
	mem := [2][]float32{d.decodeMem[0][:], d.decodeMem[1][:]}
	lp := d.plc.lp[:]
	d.plc.pitchDownsample(&mem, lp, plcLPLen, d.channels, 2)
	pitch := d.plc.pitchSearch(lp[plcPitchLagMax>>1:], lp, plcSearchN, plcMaxPitch)
	return plcPitchLagMax - pitch
}

// prefilterFold is prefilter_and_fold: the pre-filter and a simulated TDAC over the overlap of the concealed audio, so that it
// blends with the MDCT of the next frame.
func (d *celtDecoder) prefilterFold(n int) {
	etmp := d.plc.etmp[:]
	window := window120[:]
	for c := range d.channels {
		mem := d.decodeMem[c][:]
		combFilter(etmp, 0, mem, decodeBufferSize-n, d.postfilterPeriodOld, d.postfilterPeriod, modeOverlap,
			-d.postfilterGainOld, -d.postfilterGain, d.postfilterTapsetOld, d.postfilterTapset, nil, 0)
		for i := range modeOverlap / 2 {
			mem[decodeBufferSize-n+i] = window[i]*etmp[modeOverlap-1-i] + window[modeOverlap-i-1]*etmp[i]
		}
	}
}

// postfilter runs the pitch post filter over the n samples of each channel that synthesis made: the first short block cross-fades
// from the old filter to the current one, the rest of the frame from the current one to the period t, gain g and tapset tapset.
func (d *celtDecoder) postfilter(n int, lm int, t int, g float32, tapset int) {
	window := window120[:]
	d.postfilterPeriod = max(d.postfilterPeriod, combFilterMinPeriod)
	d.postfilterPeriodOld = max(d.postfilterPeriodOld, combFilterMinPeriod)
	for c := range d.channels {
		mem := d.decodeMem[c][:]
		o := decodeBufferSize - n
		combFilter(mem, o, mem, o, d.postfilterPeriodOld, d.postfilterPeriod, modeShortMdct, d.postfilterGainOld,
			d.postfilterGain, d.postfilterTapsetOld, d.postfilterTapset, window, modeOverlap)
		if lm != 0 {
			combFilter(mem, o+modeShortMdct, mem, o+modeShortMdct, d.postfilterPeriod, t, n-modeShortMdct,
				d.postfilterGain, g, d.postfilterTapset, tapset, window, modeOverlap)
		}
	}
}

// decodeLost is celt_decode_lost: n samples of each channel that conceal a lost frame, by noise with the last energies or by the
// pitch of the last frames.
func (d *celtDecoder) decodeLost(n, lm int) {
	c := d.channels
	start := d.start
	lossDuration := d.lossDuration
	frameType := framePLCPeriodic
	if d.plcDuration >= 40 || start != 0 || d.skipPLC {
		frameType = framePLCNoise
	}
	if frameType == framePLCNoise {
		end := d.end
		effEnd := max(start, min(end, modeEffEBands))
		x := d.x[:c*n]
		for ch := range c {
			copy(d.decodeMem[ch][:], d.decodeMem[ch][n:decodeBufferSize+modeOverlap])
		}
		if d.prefilterAndFold {
			d.prefilterFold(n)
		}
		decay := float32(.5)
		if lossDuration == 0 {
			decay = 1.5
		}
		for ch := range c {
			for i := start; i < end; i++ {
				k := ch*modeNbEBands + i
				d.oldBandE[k] = max(d.backgroundLogE[k], d.oldBandE[k]-decay)
			}
		}
		seed := d.rng
		for ch := range c {
			for i := start; i < effEnd; i++ {
				boffs := n*ch + int(eBands[i])<<lm
				blen := int(eBands[i+1]-eBands[i]) << lm
				for j := range blen {
					seed = lcgRand(seed)
					x[boffs+j] = float32(int32(seed) >> 20)
				}
				renormaliseVector(x[boffs:], blen, 1)
			}
		}
		d.rng = seed
		d.synthesis(x, d.oldBandE[:], start, effEnd, c, c, false, lm, false)
		d.postfilter(n, lm, d.postfilterPeriod, d.postfilterGain, d.postfilterTapset)
		d.postfilterPeriodOld = d.postfilterPeriod
		d.postfilterGainOld = d.postfilterGain
		d.postfilterTapsetOld = d.postfilterTapset
		d.prefilterAndFold = false
		// Skip the regular concealment until two packets come one after the other.
		d.skipPLC = true
	} else {
		d.concealPeriodic(n)
		d.prefilterAndFold = true
	}
	d.lossDuration = min(10000, lossDuration+(1<<lm))
	d.plcDuration = min(10000, d.plcDuration+(1<<lm))
	d.lastFrameType = frameType
}

// concealPeriodic is the pitch-based branch of celt_decode_lost: the excitation of the last pitch periods, extrapolated and
// decaying, through the linear prediction of the history.
func (d *celtDecoder) concealPeriodic(n int) {
	window := window120[:]
	fade := float32(1)
	var pitchIndex int
	if d.lastFrameType != framePLCPeriodic {
		pitchIndex = d.plcPitchSearch()
		d.lastPitchIndex = pitchIndex
	} else {
		pitchIndex = d.lastPitchIndex
		fade = .8
	}
	excLength := min(2*pitchIndex, maxPeriod)
	excBuf := d.plc.exc[:]
	exc := excBuf[lpcOrder:]
	firTmp := d.plc.firTmp[:excLength]
	for ch := range d.channels {
		buf := d.decodeMem[ch][:]
		lpcC := d.lpc[ch][:]
		var s1 float32
		for i := range maxPeriod + lpcOrder {
			excBuf[i] = buf[decodeBufferSize-maxPeriod-lpcOrder+i]
		}
		if d.lastFrameType != framePLCPeriodic {
			var ac [lpcOrder + 1]float32
			autocorr(exc, ac[:], window, modeOverlap, lpcOrder, maxPeriod, d.plc.xx[:])
			ac[0] *= 1.0001
			lagWindow := plcLagStep * plcLagStep
			for i := 1; i <= lpcOrder; i++ {
				ac[i] -= ac[i] * lagWindow * float32(i) * float32(i)
			}
			lpc(lpcC, ac[:], lpcOrder)
		}
		// The excitation of the excLength samples before the loss.
		fir(excBuf, lpcOrder+maxPeriod-excLength, lpcC, firTmp, excLength, lpcOrder)
		copy(exc[maxPeriod-excLength:maxPeriod], firTmp)
		// How fast the waveform decays, so that the concealment adds no energy to a decaying segment.
		var decay float32
		{
			e1, e2 := float32(1), float32(1)
			decayLength := excLength >> 1
			for i := range decayLength {
				e := exc[maxPeriod-decayLength+i]
				e1 += e * e
				e = exc[maxPeriod-2*decayLength+i]
				e2 += e * e
			}
			e1 = min(e1, e2)
			// SHR32(E1, 1) of libopus is E1 in floating point.
			decay = sqrt32(e1 / e2)
		}
		copy(buf[:decodeBufferSize-n], buf[n:decodeBufferSize])
		extrapolationOffset := maxPeriod - pitchIndex
		extrapolationLen := n + modeOverlap
		attenuation := fade * decay
		for i, j := 0, 0; i < extrapolationLen; i, j = i+1, j+1 {
			if j >= pitchIndex {
				j -= pitchIndex
				attenuation *= decay
			}
			buf[decodeBufferSize-n+i] = attenuation * exc[extrapolationOffset+j]
			tmp := buf[decodeBufferSize-maxPeriod-n+extrapolationOffset+j]
			s1 += tmp * tmp
		}
		var lpcMem [lpcOrder]float32
		for i := range lpcOrder {
			lpcMem[i] = buf[decodeBufferSize-n-1-i]
		}
		syn := buf[decodeBufferSize-n : decodeBufferSize-n+extrapolationLen]
		iir(syn, lpcC, syn, extrapolationLen, lpcOrder, lpcMem[:], d.plc.iirY[:])
		// An explosion of the synthesis (or a NaN) silences it; more energy than expected is attenuated.
		var s2 float32
		for _, v := range syn {
			s2 += v * v
		}
		if !(s1 > 0.2*s2) {
			clear(syn)
		} else if s1 < s2 {
			ratio := sqrt32((s1 + 1) / (s2 + 1))
			for i := range modeOverlap {
				g := 1 - window[i]*(1-ratio)
				syn[i] = g * syn[i]
			}
			for i := modeOverlap; i < extrapolationLen; i++ {
				syn[i] = ratio * syn[i]
			}
		}
	}
}

// decode is celt_decode_with_ec: a CELT frame of data (nil or of at most one byte for a lost one) into pcm, frameSize samples for
// each channel at the output rate, interleaved, added to what pcm holds when accum is true. dec is the range decoder of a hybrid
// frame, which SILK began, or nil. It returns the samples decoded for each channel.
func (d *celtDecoder) decode(data []byte, pcm []float32, frameSize int, dec *rangeDecoder, accum bool) (int, error) {
	frameSize *= d.downsample
	lm := 0
	for ; lm <= modeMaxLM; lm++ {
		if modeShortMdct<<lm == frameSize {
			break
		}
	}
	if lm > modeMaxLM {
		return 0, errors.New(TagOpusPacketInvalid, "the frame has a size that CELT does not have",
			"reason", "frame size", "frameSize", frameSize)
	}
	if len(data) > maxPacket {
		return 0, errors.New(TagOpusPacketInvalid, "the frame is longer than 1275 bytes",
			"reason", "frame too long", "bytes", len(data))
	}
	cc := d.channels
	c := d.streamChannels
	start, end := d.start, d.end
	m := 1 << lm
	n := m * modeShortMdct
	effEnd := min(end, modeEffEBands)
	if len(pcm) < cc*frameSize/d.downsample {
		return 0, errors.New(TagOpusPacketInvalid, "the output is shorter than the frame",
			"reason", "output too short", "samples", len(pcm), "frameSize", frameSize/d.downsample)
	}
	if len(data) <= 1 {
		d.decodeLost(n, lm)
		d.deemphasis(pcm, n, accum)
		return frameSize / d.downsample, nil
	}
	// The pitch-based concealment waits for two packets in a row.
	if d.lossDuration == 0 {
		d.skipPLC = false
	}
	if dec == nil {
		d.dec.init(data)
		dec = &d.dec
	}
	oldBandE := d.oldBandE[:]
	if c == 1 {
		for i := range modeNbEBands {
			oldBandE[i] = max(oldBandE[i], oldBandE[modeNbEBands+i])
		}
	}
	totalBits := int32(len(data) * 8)
	tell := int32(dec.tell())
	silence := false
	switch {
	case tell >= totalBits:
		silence = true
	case tell == 1:
		silence = dec.bitLogp(15)
	}
	if silence {
		// Pretend that every remaining bit was read.
		tell = int32(len(data) * 8)
		dec.nbitsTotal += int(tell) - dec.tell()
	}
	var postfilterGain float32
	postfilterPitch, postfilterTapset := 0, 0
	if start == 0 && tell+16 <= totalBits {
		if dec.bitLogp(1) {
			octave := int(dec.uint(6))
			postfilterPitch = (16 << octave) + int(dec.bits(uint(4+octave))) - 1
			qg := int(dec.bits(3))
			if int32(dec.tell())+2 <= totalBits {
				postfilterTapset = dec.icdf(tapsetICDF, 2)
			}
			postfilterGain = .09375 * float32(qg+1)
		}
		tell = int32(dec.tell())
	}
	isTransient := false
	if lm > 0 && tell+3 <= totalBits {
		isTransient = dec.bitLogp(3)
		tell = int32(dec.tell())
	}
	intraEner := false
	if tell+3 <= totalBits {
		intraEner = dec.bitLogp(3)
	}
	// After a loss, a prediction of the energy that cannot be too loud.
	if !intraEner && d.lossDuration != 0 {
		missing := min(10, d.lossDuration>>lm)
		var safety float32
		switch lm {
		case 0:
			safety = 1.5
		case 1:
			safety = .5
		}
		for ch := range 2 {
			for i := start; i < end; i++ {
				k := ch*modeNbEBands + i
				if oldBandE[k] < max(d.oldLogE[k], d.oldLogE2[k]) {
					e0, e1, e2 := oldBandE[k], d.oldLogE[k], d.oldLogE2[k]
					slope := max(e1-e0, .5*(e2-e0))
					slope = min(slope, 2)
					e0 -= max(0, float32(1+missing)*slope)
					oldBandE[k] = max(-20, e0)
				} else {
					oldBandE[k] = min(oldBandE[k], d.oldLogE[k], d.oldLogE2[k])
				}
				oldBandE[k] -= safety
			}
		}
	}
	unquantCoarseEnergy(start, end, oldBandE, intraEner, dec, c, lm)
	tfRes := d.tfRes[:]
	tfDecode(start, end, isTransient, tfRes, lm, dec)
	tell = int32(dec.tell())
	spreadDecision := spreadNormal
	if tell+4 <= totalBits {
		spreadDecision = dec.icdf(spreadICDF, 5)
	}
	capv := d.capv[:]
	initCaps(capv, lm, c)
	offsets := d.offsets[:]
	dynallocLogp := 6
	totalBits <<= bitRes
	tellFrac := int32(dec.tellFrac())
	for i := start; i < end; i++ {
		width := c * int(eBands[i+1]-eBands[i]) << lm
		// quanta is 6 bits, but no more than 1 bit a sample and no less than 1/8 bit a sample.
		quanta := min(width<<bitRes, max(6<<bitRes, width))
		dynallocLoopLogp := dynallocLogp
		boost := 0
		for tellFrac+int32(dynallocLoopLogp<<bitRes) < totalBits && boost < capv[i] {
			flag := dec.bitLogp(uint(dynallocLoopLogp))
			tellFrac = int32(dec.tellFrac())
			if !flag {
				break
			}
			boost += quanta
			totalBits -= int32(quanta)
			dynallocLoopLogp = 1
		}
		offsets[i] = boost
		if boost > 0 {
			dynallocLogp = max(2, dynallocLogp-1)
		}
	}
	allocTrim := 5
	if tellFrac+(6<<bitRes) <= totalBits {
		allocTrim = dec.icdf(trimICDF, 7)
	}
	bits := int32(len(data)*8)<<bitRes - int32(dec.tellFrac()) - 1
	antiCollapseRsv := int32(0)
	if isTransient && lm >= 2 && bits >= int32(lm+2)<<bitRes {
		antiCollapseRsv = 1 << bitRes
	}
	bits -= antiCollapseRsv
	var intensity, dualStereo int
	var balance int32
	pulses := d.pulses[:]
	fineQuant := d.fineQuant[:]
	finePriority := d.finePriority[:]
	codedBands := d.alloc.computeAllocation(start, end, offsets, capv, allocTrim, &intensity, &dualStereo, bits, &balance,
		pulses, fineQuant, finePriority, c, lm, dec)
	unquantFineEnergy(start, end, oldBandE, fineQuant, dec, c)
	for ch := range cc {
		copy(d.decodeMem[ch][:], d.decodeMem[ch][n:decodeBufferSize+modeOverlap])
	}
	x := d.x[:c*n]
	var y []float32
	if c == 2 {
		y = x[n:]
	}
	collapseMasks := d.collapseMasks[:c*modeNbEBands]
	shortBlocks := isTransient
	d.bands.quantAllBands(start, end, x[:n], y, collapseMasks, pulses, shortBlocks, spreadDecision, dualStereo != 0,
		intensity, tfRes, int32(len(data)*(8<<bitRes))-antiCollapseRsv, balance, dec, lm, codedBands, &d.rng, d.disableInv)
	antiCollapseOn := false
	if antiCollapseRsv > 0 {
		antiCollapseOn = dec.bits(1) != 0
	}
	unquantEnergyFinalise(start, end, oldBandE, fineQuant, finePriority, len(data)*8-dec.tell(), dec, c)
	if antiCollapseOn {
		antiCollapse(x, collapseMasks, lm, c, n, start, end, oldBandE, d.oldLogE[:], d.oldLogE2[:], pulses, d.rng)
	}
	if silence {
		for i := range c * modeNbEBands {
			oldBandE[i] = -28
		}
	}
	if d.prefilterAndFold {
		d.prefilterFold(n)
	}
	d.synthesis(x, oldBandE, start, effEnd, c, cc, isTransient, lm, silence)
	d.postfilter(n, lm, postfilterPitch, postfilterGain, postfilterTapset)
	d.postfilterPeriodOld = d.postfilterPeriod
	d.postfilterGainOld = d.postfilterGain
	d.postfilterTapsetOld = d.postfilterTapset
	d.postfilterPeriod = postfilterPitch
	d.postfilterGain = postfilterGain
	d.postfilterTapset = postfilterTapset
	if lm != 0 {
		d.postfilterPeriodOld = d.postfilterPeriod
		d.postfilterGainOld = d.postfilterGain
		d.postfilterTapsetOld = d.postfilterTapset
	}
	if c == 1 {
		copy(oldBandE[modeNbEBands:], oldBandE[:modeNbEBands])
	}
	if !isTransient {
		d.oldLogE2 = d.oldLogE
		d.oldLogE = d.oldBandE
	} else {
		for i := range 2 * modeNbEBands {
			d.oldLogE[i] = min(d.oldLogE[i], oldBandE[i])
		}
	}
	// The noise floor rises by at most 2.4 dB a second, unless packets were missing (DTX).
	maxBackgroundIncrease := float32(min(160, d.lossDuration+m)) * 0.001
	for i := range 2 * modeNbEBands {
		d.backgroundLogE[i] = min(d.backgroundLogE[i]+maxBackgroundIncrease, oldBandE[i])
	}
	// In case start or end change.
	for ch := range 2 {
		for i := range start {
			oldBandE[ch*modeNbEBands+i] = 0
			d.oldLogE[ch*modeNbEBands+i] = -28
			d.oldLogE2[ch*modeNbEBands+i] = -28
		}
		for i := end; i < modeNbEBands; i++ {
			oldBandE[ch*modeNbEBands+i] = 0
			d.oldLogE[ch*modeNbEBands+i] = -28
			d.oldLogE2[ch*modeNbEBands+i] = -28
		}
	}
	d.rng = dec.rng
	d.deemphasis(pcm, n, accum)
	d.lossDuration = 0
	d.plcDuration = 0
	d.lastFrameType = frameNormal
	d.prefilterAndFold = false
	if dec.tell() > 8*len(data) {
		return 0, errors.New(TagOpusPacketInvalid, "the frame reads past its end",
			"reason", "frame overrun", "bytes", len(data))
	}
	if dec.err {
		d.decodeErr = true
	}
	return frameSize / d.downsample, nil
}

// TagOpusPacketInvalid is the tag of the error of a packet or frame that the decoder cannot decode; its metadata "reason" says
// why.
const TagOpusPacketInvalid = "OpusPacketInvalid"

// TagOpusDecoderInvalid is the tag of the error of a decoder asked for a rate or a number of channels that Opus does not have.
const TagOpusDecoderInvalid = "OpusDecoderInvalid"
