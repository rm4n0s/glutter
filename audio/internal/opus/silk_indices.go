// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the entropy decoding of a SILK frame and its parameters,
// from silk/decode_indices.c, silk/decode_pulses.c, silk/shell_coder.c (the decoder), silk/code_signs.c (silk_decode_signs),
// silk/gain_quant.c (silk_gains_dequant), silk/decode_pitch.c, silk/decode_parameters.c, silk/stereo_decode_pred.c and
// silk/stereo_MS_to_LR.c (RFC 6716 §4.2.7). Changed: translated to Go.

package opus

// decodeIndices is silk_decode_indices: the side information of a frame.
func (ch *silkChannel) decodeIndices(dec *rangeDecoder, frameIndex int, decodeLBRR bool, condCoding int) {
	ix := &ch.indices
	var t int
	if decodeLBRR || ch.vadFlags[frameIndex] {
		t = dec.icdf(silkTypeOffsetVADICDF[:], 8) + 2
	} else {
		t = dec.icdf(silkTypeOffsetNoVADICDF[:], 8)
	}
	ix.signalType = int8(t >> 1)
	ix.quantOffsetType = int8(t & 1)
	// The gains.
	if condCoding == codeConditionally {
		ix.gainsIndices[0] = int8(dec.icdf(silkDeltaGainICDF[:], 8))
	} else {
		ix.gainsIndices[0] = int8(dec.icdf(silkGainICDF[int(ix.signalType)*8:], 8) << 3)
		ix.gainsIndices[0] += int8(dec.icdf(silkUniform8ICDF[:], 8))
	}
	for i := 1; i < ch.nbSubfr; i++ {
		ix.gainsIndices[i] = int8(dec.icdf(silkDeltaGainICDF[:], 8))
	}
	// The NLSFs.
	cb := ch.nlsfCB
	ix.nlsfIndices[0] = int8(dec.icdf(cb.cb1ICDF[(int(ix.signalType)>>1)*cb.nVectors:], 8))
	var ecIx [silkMaxLPCOrder]int16
	var predQ8 [silkMaxLPCOrder]uint8
	nlsfUnpack(ecIx[:], predQ8[:], cb, int(ix.nlsfIndices[0]))
	for i := range cb.order {
		v := dec.icdf(cb.ecICDF[ecIx[i]:], 8)
		switch v {
		case 0:
			v -= dec.icdf(silkNLSFExtICDF[:], 8)
		case 2 * nlsfQuantMaxAmplitude:
			v += dec.icdf(silkNLSFExtICDF[:], 8)
		}
		ix.nlsfIndices[i+1] = int8(v - nlsfQuantMaxAmplitude)
	}
	if ch.nbSubfr == silkMaxNbSubfr {
		ix.nlsfInterpCoefQ2 = int8(dec.icdf(silkNLSFInterpolationFactorICDF[:], 8))
	} else {
		ix.nlsfInterpCoefQ2 = 4
	}
	if ix.signalType == typeVoiced {
		// The pitch lags.
		absolute := true
		if condCoding == codeConditionally && ch.ecPrevSignalType == typeVoiced {
			delta := dec.icdf(silkPitchDeltaICDF[:], 8)
			if delta > 0 {
				delta -= 9
				ix.lagIndex = ch.ecPrevLagIndex + int16(delta)
				absolute = false
			}
		}
		if absolute {
			ix.lagIndex = int16(dec.icdf(silkPitchLagICDF[:], 8) * (ch.fsKHz >> 1))
			ix.lagIndex += int16(dec.icdf(ch.pitchLagLowBitsICDF, 8))
		}
		ch.ecPrevLagIndex = ix.lagIndex
		ix.contourIndex = int8(dec.icdf(ch.pitchContourICDF, 8))
		// The LTP gains.
		ix.perIndex = int8(dec.icdf(silkLTPPerIndexICDF[:], 8))
		gainICDF := silkLTPGainICDFs[ix.perIndex]
		for k := range ch.nbSubfr {
			ix.ltpIndex[k] = int8(dec.icdf(gainICDF, 8))
		}
		if condCoding == codeIndependently {
			ix.ltpScaleIndex = int8(dec.icdf(silkLTPScaleICDF[:], 8))
		} else {
			ix.ltpScaleIndex = 0
		}
	}
	ch.ecPrevSignalType = int(ix.signalType)
	ix.seed = int8(dec.icdf(silkUniform4ICDF[:], 8))
}

// silkLTPGainICDFs and silkLTPVQs are silk_LTP_gain_iCDF_ptrs and silk_LTP_vq_ptrs_Q7.
var (
	silkLTPGainICDFs = [3][]uint8{silkLTPGainICDF0[:], silkLTPGainICDF1[:], silkLTPGainICDF2[:]}
	silkLTPVQs       = [3][]int8{silkLTPGainVQ0[:], silkLTPGainVQ1[:], silkLTPGainVQ2[:]}
)

// silkDecodePulses is silk_decode_pulses: the excitation's pulses of a frame.
func silkDecodePulses(dec *rangeDecoder, pulses []int16, signalType, quantOffsetType, frameLength int) {
	var sumPulses, nLshifts [silkMaxNbShellBlocks]int
	rateLevelIndex := dec.icdf(silkRateLevelsICDF[(signalType>>1)*9:], 8)
	iter := frameLength >> silkLog2ShellFrame
	if iter*silkShellFrameLength < frameLength {
		iter++ // only 10 ms at 12 kHz
	}
	cdf := silkPulsesPerBlockICDF[rateLevelIndex*18:]
	for i := range iter {
		nLshifts[i] = 0
		sumPulses[i] = dec.icdf(cdf, 8)
		for sumPulses[i] == silkMaxPulses+1 {
			nLshifts[i]++
			// After 10 LSBs, the table is shifted so that silkMaxPulses+1 cannot come again.
			off := (silkNRateLevels - 1) * 18
			if nLshifts[i] == 10 {
				off++
			}
			sumPulses[i] = dec.icdf(silkPulsesPerBlockICDF[off:], 8)
		}
	}
	for i := range iter {
		block := pulses[i*silkShellFrameLength : (i+1)*silkShellFrameLength]
		if sumPulses[i] > 0 {
			silkShellDecoder(block, dec, sumPulses[i])
		} else {
			clear(block)
		}
	}
	for i := range iter {
		if nLshifts[i] == 0 {
			continue
		}
		nLS := nLshifts[i]
		block := pulses[i*silkShellFrameLength:]
		for k := range silkShellFrameLength {
			absQ := int32(block[k])
			for range nLS {
				absQ <<= 1
				absQ += int32(dec.icdf(silkLSBICDF[:], 8))
			}
			block[k] = int16(absQ)
		}
		// The sign decoding sees the block as having pulses.
		sumPulses[i] |= nLS << 5
	}
	silkDecodeSigns(dec, pulses, frameLength, signalType, quantOffsetType, &sumPulses)
}

// decodeSplit is decode_split.
func decodeSplit(child1, child2 *int16, dec *rangeDecoder, p int, shellTable []uint8) {
	if p > 0 {
		*child1 = int16(dec.icdf(shellTable[silkShellCodeTableOffsets[p]:], 8))
		*child2 = int16(p) - *child1
	} else {
		*child1 = 0
		*child2 = 0
	}
}

// silkShellDecoder is silk_shell_decoder: the 16 pulse amplitudes of a shell block of pulses4 pulses.
func silkShellDecoder(pulses0 []int16, dec *rangeDecoder, pulses4 int) {
	var pulses3 [2]int16
	var pulses2 [4]int16
	var pulses1 [8]int16
	t0, t1, t2, t3 := silkShellCodeTable0[:], silkShellCodeTable1[:], silkShellCodeTable2[:], silkShellCodeTable3[:]
	decodeSplit(&pulses3[0], &pulses3[1], dec, pulses4, t3)
	decodeSplit(&pulses2[0], &pulses2[1], dec, int(pulses3[0]), t2)
	decodeSplit(&pulses1[0], &pulses1[1], dec, int(pulses2[0]), t1)
	decodeSplit(&pulses0[0], &pulses0[1], dec, int(pulses1[0]), t0)
	decodeSplit(&pulses0[2], &pulses0[3], dec, int(pulses1[1]), t0)
	decodeSplit(&pulses1[2], &pulses1[3], dec, int(pulses2[1]), t1)
	decodeSplit(&pulses0[4], &pulses0[5], dec, int(pulses1[2]), t0)
	decodeSplit(&pulses0[6], &pulses0[7], dec, int(pulses1[3]), t0)
	decodeSplit(&pulses2[2], &pulses2[3], dec, int(pulses3[1]), t2)
	decodeSplit(&pulses1[4], &pulses1[5], dec, int(pulses2[2]), t1)
	decodeSplit(&pulses0[8], &pulses0[9], dec, int(pulses1[4]), t0)
	decodeSplit(&pulses0[10], &pulses0[11], dec, int(pulses1[5]), t0)
	decodeSplit(&pulses1[6], &pulses1[7], dec, int(pulses2[3]), t1)
	decodeSplit(&pulses0[12], &pulses0[13], dec, int(pulses1[6]), t0)
	decodeSplit(&pulses0[14], &pulses0[15], dec, int(pulses1[7]), t0)
}

// silkDecodeSigns is silk_decode_signs.
func silkDecodeSigns(dec *rangeDecoder, pulses []int16, length, signalType, quantOffsetType int,
	sumPulses *[silkMaxNbShellBlocks]int) {
	var icdf [2]uint8
	icdfBase := silkSignICDF[7*(quantOffsetType+signalType<<1):]
	length = (length + silkShellFrameLength/2) >> silkLog2ShellFrame
	for i := range length {
		p := sumPulses[i]
		if p <= 0 {
			continue
		}
		icdf[0] = icdfBase[min(p&0x1F, 6)]
		q := pulses[i*silkShellFrameLength:]
		for j := range silkShellFrameLength {
			if q[j] > 0 {
				// silk_dec_map: 0 is negative, 1 positive.
				q[j] *= int16(dec.icdf(icdf[:], 8)<<1 - 1)
			}
		}
	}
}

// silkGainsDequant is silk_gains_dequant: the gains of the subframes, in Q16, from their indices.
func silkGainsDequant(gainQ16 []int32, ind []int8, prevInd *int8, conditional bool, nbSubfr int) {
	for k := range nbSubfr {
		prev := int(*prevInd)
		if k == 0 && !conditional {
			// The gain index goes down by at most 16 steps (about 21.8 dB).
			prev = max(int(ind[k]), prev-16)
		} else {
			indTmp := int(ind[k]) + silkMinDeltaGainQuant
			threshold := 2*silkMaxDeltaGainQuant - silkNLevelsQGain + prev
			if indTmp > threshold {
				prev += indTmp<<1 - threshold
			} else {
				prev += indTmp
			}
		}
		prev = limitInt(int(int8(prev)), 0, silkNLevelsQGain-1)
		*prevInd = int8(prev)
		gainQ16[k] = log2lin(min(smulwb(silkGainInvScaleQ16, int32(prev))+silkGainOffset, 3967))
	}
}

// The pitch codebooks of silk/pitch_est_defines.h.
const (
	peMinLagMs          = 2
	peMaxLagMs          = 18
	peNbCbksStage2Ext   = 11
	peNbCbksStage2_10ms = 3
	peNbCbksStage3Max   = 34
	peNbCbksStage3_10ms = 12
)

// silkDecodePitch is silk_decode_pitch: the pitch lag of each subframe.
func silkDecodePitch(lagIndex int16, contourIndex int8, pitchLags []int, fsKHz, nbSubfr int) {
	var cb []int8
	var cbkSize int
	switch {
	case fsKHz == 8 && nbSubfr == silkMaxNbSubfr:
		cb, cbkSize = silkCBLagsStage2[:], peNbCbksStage2Ext
	case fsKHz == 8:
		cb, cbkSize = silkCBLagsStage210ms[:], peNbCbksStage2_10ms
	case nbSubfr == silkMaxNbSubfr:
		cb, cbkSize = silkCBLagsStage3[:], peNbCbksStage3Max
	default:
		cb, cbkSize = silkCBLagsStage310ms[:], peNbCbksStage3_10ms
	}
	minLag := peMinLagMs * fsKHz
	maxLag := peMaxLagMs * fsKHz
	lag := minLag + int(lagIndex)
	for k := range nbSubfr {
		pitchLags[k] = limitInt(lag+int(cb[k*cbkSize+int(contourIndex)]), minLag, maxLag)
	}
}

// decodeParameters is silk_decode_parameters: the gains, the LPC and LTP coefficients and the pitch lags of a frame.
func (ch *silkChannel) decodeParameters(ctrl *silkDecControl, condCoding int) {
	ix := &ch.indices
	silkGainsDequant(ctrl.gainsQ16[:], ix.gainsIndices[:], &ch.lastGainIndex, condCoding == codeConditionally, ch.nbSubfr)
	var nlsfQ15, nlsf0Q15 [silkMaxLPCOrder]int16
	nlsfDecode(nlsfQ15[:], ix.nlsfIndices[:], ch.nlsfCB)
	nlsf2a(ctrl.predCoefQ12[1][:], nlsfQ15[:], ch.lpcOrder)
	// Just after a reset (a change of the internal rate), no interpolation.
	if ch.firstFrameAfterReset {
		ix.nlsfInterpCoefQ2 = 4
	}
	if ix.nlsfInterpCoefQ2 < 4 {
		for i := range ch.lpcOrder {
			nlsf0Q15[i] = int16(int32(ch.prevNLSFQ15[i]) + (int32(ix.nlsfInterpCoefQ2)*(int32(nlsfQ15[i])-int32(ch.prevNLSFQ15[i])))>>2)
		}
		nlsf2a(ctrl.predCoefQ12[0][:], nlsf0Q15[:], ch.lpcOrder)
	} else {
		copy(ctrl.predCoefQ12[0][:ch.lpcOrder], ctrl.predCoefQ12[1][:ch.lpcOrder])
	}
	copy(ch.prevNLSFQ15[:ch.lpcOrder], nlsfQ15[:ch.lpcOrder])
	// After a loss, the bandwidth of the LPC coefficients is expanded.
	if ch.lossCnt != 0 {
		bwexpander(ctrl.predCoefQ12[0][:], ch.lpcOrder, silkBWEAfterLossQ16)
		bwexpander(ctrl.predCoefQ12[1][:], ch.lpcOrder, silkBWEAfterLossQ16)
	}
	if ix.signalType == typeVoiced {
		silkDecodePitch(ix.lagIndex, ix.contourIndex, ctrl.pitchL[:], ch.fsKHz, ch.nbSubfr)
		cbk := silkLTPVQs[ix.perIndex]
		for k := range ch.nbSubfr {
			v := int(ix.ltpIndex[k])
			for i := range silkLTPOrder {
				ctrl.ltpCoefQ14[k*silkLTPOrder+i] = int16(int32(cbk[v*silkLTPOrder+i]) << 7)
			}
		}
		ctrl.ltpScaleQ14 = int32(silkLTPScalesTableQ14[ix.ltpScaleIndex])
	} else {
		clear(ctrl.pitchL[:ch.nbSubfr])
		clear(ctrl.ltpCoefQ14[:silkLTPOrder*ch.nbSubfr])
		ix.perIndex = 0
		ctrl.ltpScaleQ14 = 0
	}
}

// silkStereoDecodePred is silk_stereo_decode_pred: the predictors of mid and side.
func silkStereoDecodePred(dec *rangeDecoder, predQ13 *[2]int32) {
	var ix [2][3]int
	n := dec.icdf(silkStereoPredJointICDF[:], 8)
	ix[0][2] = n / 5
	ix[1][2] = n - 5*ix[0][2]
	for n := range 2 {
		ix[n][0] = dec.icdf(silkUniform3ICDF[:], 8)
		ix[n][1] = dec.icdf(silkUniform5ICDF[:], 8)
	}
	for n := range 2 {
		ix[n][0] += 3 * ix[n][2]
		lowQ13 := int32(silkStereoPredQuantQ13[ix[n][0]])
		stepQ13 := smulwb(int32(silkStereoPredQuantQ13[ix[n][0]+1])-lowQ13, 6554) // SILK_FIX_CONST(0.5 / STEREO_QUANT_SUB_STEPS, 16)
		predQ13[n] = smlabb(lowQ13, stepQ13, int32(2*ix[n][1]+1))
	}
	// The second predictor is subtracted from the first, which helps when they are applied.
	predQ13[0] -= predQ13[1]
}

// silkStereoDecodeMidOnly is silk_stereo_decode_mid_only: whether only the mid channel is coded.
func silkStereoDecodeMidOnly(dec *rangeDecoder) bool {
	return dec.icdf(silkStereoOnlyCodeMidICDF[:], 8) != 0
}

// silkStereoMSToLR is silk_stereo_MS_to_LR: mid x1 and side x2 (each with two samples of history first) into left and right.
func silkStereoMSToLR(state *silkStereoState, x1, x2 []int16, predQ13 *[2]int32, fsKHz, frameLength int) {
	copy(x1[:2], state.sMid[:])
	copy(x2[:2], state.sSide[:])
	copy(state.sMid[:], x1[frameLength:frameLength+2])
	copy(state.sSide[:], x2[frameLength:frameLength+2])
	pred0Q13 := int32(state.predPrevQ13[0])
	pred1Q13 := int32(state.predPrevQ13[1])
	interpLen := silkStereoInterpLenMs * fsKHz
	denomQ16 := int32(1<<16) / int32(interpLen)
	delta0Q13 := rshiftRound(smulbb(predQ13[0]-int32(state.predPrevQ13[0]), denomQ16), 16)
	delta1Q13 := rshiftRound(smulbb(predQ13[1]-int32(state.predPrevQ13[1]), denomQ16), 16)
	side := func(n int, p0, p1 int32) {
		sum := (int32(x1[n]) + int32(x1[n+2]) + int32(x1[n+1])<<1) << 9
		sum = smlawb(int32(x2[n+1])<<8, sum, p0)
		sum = smlawb(sum, int32(x1[n+1])<<11, p1)
		x2[n+1] = int16(sat16(rshiftRound(sum, 8)))
	}
	for n := range interpLen {
		pred0Q13 += delta0Q13
		pred1Q13 += delta1Q13
		side(n, pred0Q13, pred1Q13)
	}
	for n := interpLen; n < frameLength; n++ {
		side(n, predQ13[0], predQ13[1])
	}
	state.predPrevQ13[0] = int16(predQ13[0])
	state.predPrevQ13[1] = int16(predQ13[1])
	for n := range frameLength {
		sum := int32(x1[n+1]) + int32(x2[n+1])
		diff := int32(x1[n+1]) - int32(x2[n+1])
		x1[n+1] = int16(sat16(sum))
		x2[n+1] = int16(sat16(diff))
	}
}
