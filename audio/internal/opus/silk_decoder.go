// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the state of the SILK decoder (silk_decoder_state,
// silk_decoder_control, SideInfoIndices, silk_PLC_struct, silk_CNG_struct and stereo_dec_state of silk/structs.h, the constants of
// silk/define.h) and silk/init_decoder.c, silk/decoder_set_fs.c, silk/decode_frame.c and silk/dec_API.c (RFC 6716 §4.2). Changed:
// translated to Go, without what only the encoder, the deep PLC, OSCE and DRED need, with the decoder's scratch memory in its
// state, so that a frame allocates nothing, and with the output at 48 kHz only.

package opus

// The constants of silk/define.h that the decoder reads.
const (
	silkMaxFramesPerPacket = 3
	silkMaxFsKHz           = 16
	silkMaxNbSubfr         = 4
	silkSubFrameLengthMs   = 5
	silkLTPMemLengthMs     = 20
	silkMaxSubFrameLength  = silkSubFrameLengthMs * silkMaxFsKHz
	silkMaxFrameLength     = silkSubFrameLengthMs * silkMaxNbSubfr * silkMaxFsKHz
	silkLTPOrder           = 5
	silkShellFrameLength   = 16
	silkLog2ShellFrame     = 4
	silkMaxNbShellBlocks   = silkMaxFrameLength / silkShellFrameLength
	silkNRateLevels        = 10
	silkMaxPulses          = 16
	silkStereoInterpLenMs  = 8
	silkStereoQuantSubStep = 5
	silkBWEAfterLossQ16    = 63570
	silkCNGBufMaskMax      = 255
	silkCNGGainSmthQ16     = 4634
	silkCNGGainSmthThrQ16  = 46396
	silkCNGNLSFSmthQ16     = 16348
	silkQuantLevelAdjQ10   = 80
	silkNLevelsQGain       = 64
	silkMaxDeltaGainQuant  = 36
	silkMinDeltaGainQuant  = -4
	// silkGainOffset and silkGainInvScaleQ16 are OFFSET and INV_SCALE_Q16 of silk/gain_quant.c.
	silkGainOffset      = (2*128)/6 + 16*128
	silkGainInvScaleQ16 = (65536 * (((88 - 2) * 128) / 6)) / (silkNLevelsQGain - 1)
)

// The signal types and the kinds of conditional coding of a frame.
const (
	typeNoVoiceActivity = 0
	typeUnvoiced        = 1
	typeVoiced          = 2

	codeIndependently             = 0
	codeIndependentlyNoLTPScaling = 1
	codeConditionally             = 2
)

// The flags of silk_Decode (FLAG_DECODE_NORMAL, FLAG_PACKET_LOST, FLAG_DECODE_LBRR).
const (
	flagDecodeNormal = 0
	flagPacketLost   = 1
	flagDecodeLBRR   = 2
)

// silkSideInfo is SideInfoIndices.
type silkSideInfo struct {
	gainsIndices     [silkMaxNbSubfr]int8
	ltpIndex         [silkMaxNbSubfr]int8
	nlsfIndices      [silkMaxLPCOrder + 1]int8
	lagIndex         int16
	contourIndex     int8
	signalType       int8
	quantOffsetType  int8
	nlsfInterpCoefQ2 int8
	perIndex         int8
	ltpScaleIndex    int8
	seed             int8
}

// silkPLCState is silk_PLC_struct.
type silkPLCState struct {
	pitchLQ8        int32
	ltpCoefQ14      [silkLTPOrder]int16
	prevLPCQ12      [silkMaxLPCOrder]int16
	lastFrameLost   bool
	randSeed        int32
	randScaleQ14    int16
	concEnergy      int32
	concEnergyShift int
	prevLTPScaleQ14 int16
	prevGainQ16     [2]int32
	fsKHz           int
	nbSubfr         int
	subfrLength     int
}

// silkCNGState is silk_CNG_struct.
type silkCNGState struct {
	excBufQ14   [silkMaxFrameLength]int32
	smthNLSFQ15 [silkMaxLPCOrder]int16
	synthState  [silkMaxLPCOrder]int32
	smthGainQ16 int32
	randSeed    int32
	fsKHz       int
}

// silkDecControl is silk_decoder_control.
type silkDecControl struct {
	pitchL      [silkMaxNbSubfr]int
	gainsQ16    [silkMaxNbSubfr]int32
	predCoefQ12 [2][silkMaxLPCOrder]int16
	ltpCoefQ14  [silkLTPOrder * silkMaxNbSubfr]int16
	ltpScaleQ14 int32
}

// silkChannel is silk_decoder_state: the decoder of one channel.
type silkChannel struct {
	// From here on, what silk_reset_decoder clears (SILK_DECODER_STATE_RESET_START).
	prevGainQ16          int32
	excQ14               [silkMaxFrameLength]int32
	sLPCQ14Buf           [silkMaxLPCOrder]int32
	outBuf               [silkMaxFrameLength + 2*silkMaxSubFrameLength]int16
	lagPrev              int
	lastGainIndex        int8
	fsKHz                int
	fsAPIHz              int32
	nbSubfr              int
	frameLength          int
	subfrLength          int
	ltpMemLength         int
	lpcOrder             int
	prevNLSFQ15          [silkMaxLPCOrder]int16
	firstFrameAfterReset bool
	pitchLagLowBitsICDF  []uint8
	pitchContourICDF     []uint8
	nFramesDecoded       int
	nFramesPerPacket     int
	ecPrevSignalType     int
	ecPrevLagIndex       int16
	vadFlags             [silkMaxFramesPerPacket]bool
	lbrrFlag             bool
	lbrrFlags            [silkMaxFramesPerPacket]bool
	resampler            silkResampler
	nlsfCB               *silkNLSFCB
	indices              silkSideInfo
	cng                  silkCNGState
	lossCnt              int
	prevSignalType       int
	plc                  silkPLCState

	// Scratch memory of a frame.
	ctrl      silkDecControl
	pulses    [silkMaxFrameLength]int16
	sLTP      [silkMaxFrameLength]int16
	sLTPQ15   [2 * silkMaxFrameLength]int32
	sLPCQ14   [silkMaxSubFrameLength + silkMaxLPCOrder]int32
	resQ14    [silkMaxSubFrameLength]int32
	cngSigQ14 [silkMaxFrameLength + silkMaxLPCOrder]int32
	excBuf    [2 * silkMaxSubFrameLength]int16
}

// silkStereoState is stereo_dec_state.
type silkStereoState struct {
	predPrevQ13 [2]int16
	sMid        [2]int16
	sSide       [2]int16
}

// silkDecControlStruct is silk_DecControlStruct, the decoder's controls.
type silkDecControlStruct struct {
	nChannelsAPI       int
	nChannelsInternal  int
	apiSampleRate      int32
	internalSampleRate int32
	payloadSizeMs      int
	prevPitchLag       int
}

// silkDecoder is silk_decoder of silk/dec_API.c.
type silkDecoder struct {
	channels             [2]silkChannel
	stereo               silkStereoState
	nChannelsAPI         int
	nChannelsInternal    int
	prevDecodeOnlyMiddle bool

	// Scratch memory of a frame.
	out1       [2][silkMaxFrameLength + 2]int16
	out2       [3 * silkMaxFrameLength]int16
	lbrrPulses [silkMaxFrameLength]int16
}

// reset is silk_reset_decoder.
func (ch *silkChannel) reset() {
	*ch = silkChannel{}
	ch.firstFrameAfterReset = true
	ch.prevGainQ16 = 65536
	ch.cngReset()
	ch.plcReset()
}

// setFs is silk_decoder_set_fs: the internal rate of the channel (8, 12 or 16 kHz) and the rate of its output.
func (ch *silkChannel) setFs(fsKHz int, fsAPIHz int32) {
	ch.subfrLength = silkSubFrameLengthMs * fsKHz
	frameLength := ch.nbSubfr * ch.subfrLength
	if ch.fsKHz != fsKHz || ch.fsAPIHz != fsAPIHz {
		ch.resampler.init(int32(fsKHz*1000), fsAPIHz)
		ch.fsAPIHz = fsAPIHz
	}
	if ch.fsKHz != fsKHz || frameLength != ch.frameLength {
		if fsKHz == 8 {
			if ch.nbSubfr == silkMaxNbSubfr {
				ch.pitchContourICDF = silkPitchContourNBICDF[:]
			} else {
				ch.pitchContourICDF = silkPitchContour10msNBICDF[:]
			}
		} else {
			if ch.nbSubfr == silkMaxNbSubfr {
				ch.pitchContourICDF = silkPitchContourICDF[:]
			} else {
				ch.pitchContourICDF = silkPitchContour10msICDF[:]
			}
		}
		if ch.fsKHz != fsKHz {
			ch.ltpMemLength = silkLTPMemLengthMs * fsKHz
			if fsKHz == 8 || fsKHz == 12 {
				ch.lpcOrder = silkMinLPCOrder
				ch.nlsfCB = &silkNLSFCBNBMB
			} else {
				ch.lpcOrder = silkMaxLPCOrder
				ch.nlsfCB = &silkNLSFCBWB
			}
			switch fsKHz {
			case 16:
				ch.pitchLagLowBitsICDF = silkUniform8ICDF[:]
			case 12:
				ch.pitchLagLowBitsICDF = silkUniform6ICDF[:]
			default:
				ch.pitchLagLowBitsICDF = silkUniform4ICDF[:]
			}
			ch.firstFrameAfterReset = true
			ch.lagPrev = 100
			ch.lastGainIndex = 10
			ch.prevSignalType = typeNoVoiceActivity
			ch.outBuf = [len(ch.outBuf)]int16{}
			ch.sLPCQ14Buf = [silkMaxLPCOrder]int32{}
		}
		ch.fsKHz = fsKHz
		ch.frameLength = frameLength
	}
}

// decodeFrame is silk_decode_frame: a frame of the channel into out, decoded (lostFlag flagDecodeNormal or, with its LBRR flag,
// flagDecodeLBRR) or concealed. It returns the samples.
func (ch *silkChannel) decodeFrame(dec *rangeDecoder, out []int16, lostFlag, condCoding int) int {
	l := ch.frameLength
	ctrl := &ch.ctrl
	ctrl.ltpScaleQ14 = 0
	if lostFlag == flagDecodeNormal || (lostFlag == flagDecodeLBRR && ch.lbrrFlags[ch.nFramesDecoded]) {
		pulses := ch.pulses[:(l+silkShellFrameLength-1)&^(silkShellFrameLength-1)]
		ch.decodeIndices(dec, ch.nFramesDecoded, lostFlag == flagDecodeLBRR, condCoding)
		silkDecodePulses(dec, pulses, int(ch.indices.signalType), int(ch.indices.quantOffsetType), ch.frameLength)
		ch.decodeParameters(ctrl, condCoding)
		ch.decodeCore(ctrl, out, pulses)
		mvLen := ch.ltpMemLength - ch.frameLength
		copy(ch.outBuf[:mvLen], ch.outBuf[ch.frameLength:ch.frameLength+mvLen])
		copy(ch.outBuf[mvLen:mvLen+ch.frameLength], out[:ch.frameLength])
		ch.plcRun(ctrl, out, false)
		ch.lossCnt = 0
		ch.prevSignalType = int(ch.indices.signalType)
		ch.firstFrameAfterReset = false
	} else {
		ch.plcRun(ctrl, out, true)
		mvLen := ch.ltpMemLength - ch.frameLength
		copy(ch.outBuf[:mvLen], ch.outBuf[ch.frameLength:ch.frameLength+mvLen])
		copy(ch.outBuf[mvLen:mvLen+ch.frameLength], out[:ch.frameLength])
	}
	ch.cngRun(ctrl, out, l)
	ch.plcGlueFrames(out, l)
	ch.lagPrev = ctrl.pitchL[ch.nbSubfr-1]
	return l
}

// init is silk_InitDecoder.
func (d *silkDecoder) init() {
	for n := range d.channels {
		d.channels[n] = silkChannel{}
		d.channels[n].reset()
	}
	d.stereo = silkStereoState{}
	d.prevDecodeOnlyMiddle = false
}

// reset is silk_ResetDecoder.
func (d *silkDecoder) reset() {
	for n := range d.channels {
		d.channels[n].reset()
	}
	d.stereo = silkStereoState{}
	d.prevDecodeOnlyMiddle = false
}

// decode is silk_Decode: a frame of every channel into out (interleaved, at the API's rate, scaled to ±1), decoded, concealed
// (flagPacketLost) or from the LBRR data (flagDecodeLBRR). newPacket says that this is the first call for a packet. It returns the
// samples for each channel.
func (d *silkDecoder) decode(ctl *silkDecControlStruct, lostFlag int, newPacket bool, dec *rangeDecoder, out []float32) int {
	chs := &d.channels
	if newPacket {
		for n := range ctl.nChannelsInternal {
			chs[n].nFramesDecoded = 0
		}
	}
	// A mono to stereo change in the stream: the second channel starts again.
	if ctl.nChannelsInternal > d.nChannelsInternal {
		chs[1] = silkChannel{}
		chs[1].reset()
	}
	stereoToMono := ctl.nChannelsInternal == 1 && d.nChannelsInternal == 2 && ctl.internalSampleRate == int32(1000*chs[0].fsKHz)
	if chs[0].nFramesDecoded == 0 {
		for n := range ctl.nChannelsInternal {
			switch ctl.payloadSizeMs {
			case 0, 10:
				chs[n].nFramesPerPacket = 1
				chs[n].nbSubfr = 2
			case 20:
				chs[n].nFramesPerPacket = 1
				chs[n].nbSubfr = 4
			case 40:
				chs[n].nFramesPerPacket = 2
				chs[n].nbSubfr = 4
			case 60:
				chs[n].nFramesPerPacket = 3
				chs[n].nbSubfr = 4
			}
			fsKHzDec := int(ctl.internalSampleRate>>10) + 1
			chs[n].setFs(fsKHzDec, ctl.apiSampleRate)
		}
	}
	if ctl.nChannelsAPI == 2 && ctl.nChannelsInternal == 2 && (d.nChannelsAPI == 1 || d.nChannelsInternal == 1) {
		d.stereo.predPrevQ13 = [2]int16{}
		d.stereo.sSide = [2]int16{}
		chs[1].resampler = chs[0].resampler
	}
	d.nChannelsAPI = ctl.nChannelsAPI
	d.nChannelsInternal = ctl.nChannelsInternal
	decodeOnlyMiddle := false
	var msPredQ13 [2]int32
	if lostFlag != flagPacketLost && chs[0].nFramesDecoded == 0 {
		// The first call for a packet: the VAD flags and the LBRR flags.
		for n := range ctl.nChannelsInternal {
			for i := range chs[n].nFramesPerPacket {
				chs[n].vadFlags[i] = dec.bitLogp(1)
			}
			chs[n].lbrrFlag = dec.bitLogp(1)
		}
		for n := range ctl.nChannelsInternal {
			chs[n].lbrrFlags = [silkMaxFramesPerPacket]bool{}
			if !chs[n].lbrrFlag {
				continue
			}
			if chs[n].nFramesPerPacket == 1 {
				chs[n].lbrrFlags[0] = true
				continue
			}
			icdf := silkLBRRFlags2ICDF[:]
			if chs[n].nFramesPerPacket == 3 {
				icdf = silkLBRRFlags3ICDF[:]
			}
			symbol := dec.icdf(icdf, 8) + 1
			for i := range chs[n].nFramesPerPacket {
				chs[n].lbrrFlags[i] = (symbol>>uint(i))&1 != 0
			}
		}
		if lostFlag == flagDecodeNormal {
			// Regular decoding skips the LBRR data.
			for i := range chs[0].nFramesPerPacket {
				for n := range ctl.nChannelsInternal {
					if !chs[n].lbrrFlags[i] {
						continue
					}
					if ctl.nChannelsInternal == 2 && n == 0 {
						silkStereoDecodePred(dec, &msPredQ13)
						if !chs[1].lbrrFlags[i] {
							decodeOnlyMiddle = silkStereoDecodeMidOnly(dec)
						}
					}
					condCoding := codeIndependently
					if i > 0 && chs[n].lbrrFlags[i-1] {
						condCoding = codeConditionally
					}
					chs[n].decodeIndices(dec, i, true, condCoding)
					silkDecodePulses(dec, d.lbrrPulses[:], int(chs[n].indices.signalType), int(chs[n].indices.quantOffsetType),
						chs[n].frameLength)
				}
			}
		}
	}
	// The predictor of mid and side.
	if ctl.nChannelsInternal == 2 {
		nfd := chs[0].nFramesDecoded
		if lostFlag == flagDecodeNormal || (lostFlag == flagDecodeLBRR && chs[0].lbrrFlags[nfd]) {
			silkStereoDecodePred(dec, &msPredQ13)
			if (lostFlag == flagDecodeNormal && !chs[1].vadFlags[nfd]) || (lostFlag == flagDecodeLBRR && !chs[1].lbrrFlags[nfd]) {
				decodeOnlyMiddle = silkStereoDecodeMidOnly(dec)
			} else {
				decodeOnlyMiddle = false
			}
		} else {
			for n := range 2 {
				msPredQ13[n] = int32(d.stereo.predPrevQ13[n])
			}
		}
	}
	// The first frame with side coding resets the side channel's prediction memory.
	if ctl.nChannelsInternal == 2 && !decodeOnlyMiddle && d.prevDecodeOnlyMiddle {
		c1 := &chs[1]
		c1.outBuf = [len(c1.outBuf)]int16{}
		c1.sLPCQ14Buf = [silkMaxLPCOrder]int32{}
		c1.lagPrev = 100
		c1.lastGainIndex = 10
		c1.prevSignalType = typeNoVoiceActivity
		c1.firstFrameAfterReset = true
	}
	hasSide := false
	if lostFlag == flagDecodeNormal {
		hasSide = !decodeOnlyMiddle
	} else {
		hasSide = !d.prevDecodeOnlyMiddle ||
			(ctl.nChannelsInternal == 2 && lostFlag == flagDecodeLBRR && chs[1].lbrrFlags[chs[1].nFramesDecoded])
	}
	nSamplesOutDec := 0
	for n := range ctl.nChannelsInternal {
		if n == 0 || hasSide {
			frameIndex := chs[0].nFramesDecoded - n
			var condCoding int
			switch {
			case frameIndex <= 0:
				condCoding = codeIndependently
			case lostFlag == flagDecodeLBRR:
				condCoding = codeIndependently
				if chs[n].lbrrFlags[frameIndex-1] {
					condCoding = codeConditionally
				}
			case n > 0 && d.prevDecodeOnlyMiddle:
				// A side frame skipped in this packet needs no LTP scaling: the LTP state is well defined.
				condCoding = codeIndependentlyNoLTPScaling
			default:
				condCoding = codeConditionally
			}
			nSamplesOutDec = chs[n].decodeFrame(dec, d.out1[n][2:], lostFlag, condCoding)
		} else {
			clear(d.out1[n][2 : 2+nSamplesOutDec])
		}
		chs[n].nFramesDecoded++
	}
	if ctl.nChannelsAPI == 2 && ctl.nChannelsInternal == 2 {
		silkStereoMSToLR(&d.stereo, d.out1[0][:], d.out1[1][:], &msPredQ13, chs[0].fsKHz, nSamplesOutDec)
	} else {
		copy(d.out1[0][:2], d.stereo.sMid[:])
		copy(d.stereo.sMid[:], d.out1[0][nSamplesOutDec:nSamplesOutDec+2])
	}
	nSamplesOut := int(int32(nSamplesOutDec) * ctl.apiSampleRate / int32(chs[0].fsKHz*1000))
	resampled := d.out2[:nSamplesOut]
	const int16ToRes = 1 / float32(32768)
	for n := range min(ctl.nChannelsAPI, ctl.nChannelsInternal) {
		chs[n].resampler.resample(resampled, d.out1[n][1:], nSamplesOutDec)
		if ctl.nChannelsAPI == 2 {
			for i := range nSamplesOut {
				out[n+2*i] = int16ToRes * float32(resampled[i])
			}
		} else {
			for i := range nSamplesOut {
				out[i] = int16ToRes * float32(resampled[i])
			}
		}
	}
	// Two channels from a mono stream.
	if ctl.nChannelsAPI == 2 && ctl.nChannelsInternal == 1 {
		if stereoToMono {
			// The right channel is resampled for a stereo stream that has just become mono.
			chs[1].resampler.resample(resampled, d.out1[0][1:], nSamplesOutDec)
			for i := range nSamplesOut {
				out[1+2*i] = int16ToRes * float32(resampled[i])
			}
		} else {
			for i := range nSamplesOut {
				out[1+2*i] = out[2*i]
			}
		}
	}
	// The pitch lag, at 48 kHz.
	if chs[0].prevSignalType == typeVoiced {
		multTab := [3]int{6, 4, 3}
		ctl.prevPitchLag = chs[0].lagPrev * multTab[(chs[0].fsKHz-8)>>2]
	} else {
		ctl.prevPitchLag = 0
	}
	if lostFlag == flagPacketLost {
		// Without the clamping of the gains after a loss, the energy does not bounce back when it was going down.
		for i := range d.nChannelsInternal {
			chs[i].lastGainIndex = 10
		}
	} else {
		d.prevDecodeOnlyMiddle = decodeOnlyMiddle
	}
	return nSamplesOut
}
