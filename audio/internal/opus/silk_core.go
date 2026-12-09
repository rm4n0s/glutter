// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): silk/decode_core.c and silk/LPC_analysis_filter.c, the
// excitation and the LTP and LPC synthesis of a SILK frame (RFC 6716 §4.2.7.9). Changed: translated to Go, the unrolled filters
// written as loops in the same order of operations, with the scratch memory in the channel's state.

package opus

// lpcAnalysisFilter is silk_LPC_analysis_filter: the residual of in through the MA filter b of order d; the first d samples of out
// are 0.
func lpcAnalysisFilter(out, in []int16, b []int16, n, d int) {
	for ix := d; ix < n; ix++ {
		p := ix - 1
		outQ12 := smulbb(int32(in[p]), int32(b[0]))
		// Overflow wraps, so that two wraps can cancel; only invalid streams make them.
		for j := 1; j < d; j++ {
			outQ12 = int32(uint32(outQ12) + uint32(int32(in[p-j])*int32(b[j])))
		}
		outQ12 = int32(uint32(int32(in[p+1])<<12) - uint32(outQ12))
		out[ix] = int16(sat16(rshiftRound(outQ12, 12)))
	}
	clear(out[:d])
}

// lpcSynthesisStep is the short-term prediction of decode_core.c, PLC.c and CNG.c at sample i of s (which has silkMaxLPCOrder
// samples of history first).
func lpcSynthesisStep(s []int32, i int, aQ12 []int16, order int) int32 {
	// Starting at order/2 avoids the bias of smlawb, which always rounds down.
	pred := int32(order >> 1)
	for j := range order {
		pred = smlawb(pred, s[silkMaxLPCOrder+i-j-1], int32(aQ12[j]))
	}
	return pred
}

// decodeCore is silk_decode_core: the excitation of the pulses through the LTP and LPC synthesis into xq.
func (ch *silkChannel) decodeCore(ctrl *silkDecControl, xq []int16, pulses []int16) {
	ix := &ch.indices
	sLTP := ch.sLTP[:ch.ltpMemLength]
	sLTPQ15 := ch.sLTPQ15[:ch.ltpMemLength+ch.frameLength]
	resQ14 := ch.resQ14[:ch.subfrLength]
	sLPCQ14 := ch.sLPCQ14[:ch.subfrLength+silkMaxLPCOrder]
	offsetQ10 := int32(silkQuantizationOffsetsQ10[ix.signalType>>1][ix.quantOffsetType])
	nlsfInterpolation := ix.nlsfInterpCoefQ2 < 1<<2
	// The excitation.
	randSeed := int32(ix.seed)
	for i := range ch.frameLength {
		randSeed = silkRand(randSeed)
		e := int32(pulses[i]) << 14
		if e > 0 {
			e -= silkQuantLevelAdjQ10 << 4
		} else if e < 0 {
			e += silkQuantLevelAdjQ10 << 4
		}
		e += offsetQ10 << 4
		if randSeed < 0 {
			e = -e
		}
		ch.excQ14[i] = e
		randSeed = int32(uint32(randSeed) + uint32(int32(pulses[i])))
	}
	copy(sLPCQ14[:silkMaxLPCOrder], ch.sLPCQ14Buf[:])
	exc := ch.excQ14[:]
	out := xq
	sLTPBufIdx := ch.ltpMemLength
	lag := 0
	var aQ12 [silkMaxLPCOrder]int16
	for k := range ch.nbSubfr {
		res := resQ14
		copy(aQ12[:ch.lpcOrder], ctrl.predCoefQ12[k>>1][:ch.lpcOrder])
		bQ14 := ctrl.ltpCoefQ14[k*silkLTPOrder : (k+1)*silkLTPOrder]
		signalType := int(ix.signalType)
		gainQ10 := ctrl.gainsQ16[k] >> 6
		invGainQ31 := inverse32VarQ(ctrl.gainsQ16[k], 47)
		// The gain adjustment.
		var gainAdjQ16 int32 = 1 << 16
		if ctrl.gainsQ16[k] != ch.prevGainQ16 {
			gainAdjQ16 = div32VarQ(ch.prevGainQ16, ctrl.gainsQ16[k], 16)
			for i := range silkMaxLPCOrder {
				sLPCQ14[i] = smulww(gainAdjQ16, sLPCQ14[i])
			}
		}
		ch.prevGainQ16 = ctrl.gainsQ16[k]
		// No abrupt change from a voiced concealment to unvoiced decoding.
		if ch.lossCnt != 0 && ch.prevSignalType == typeVoiced && ix.signalType != typeVoiced && k < silkMaxNbSubfr/2 {
			clear(bQ14)
			bQ14[silkLTPOrder/2] = 4096 // SILK_FIX_CONST(0.25, 14)
			signalType = typeVoiced
			ctrl.pitchL[k] = ch.lagPrev
		}
		if signalType == typeVoiced {
			lag = ctrl.pitchL[k]
			// Re-whitening.
			if k == 0 || (k == 2 && nlsfInterpolation) {
				startIdx := ch.ltpMemLength - lag - ch.lpcOrder - silkLTPOrder/2
				if k == 2 {
					copy(ch.outBuf[ch.ltpMemLength:ch.ltpMemLength+2*ch.subfrLength], xq[:2*ch.subfrLength])
				}
				lpcAnalysisFilter(sLTP[startIdx:], ch.outBuf[startIdx+k*ch.subfrLength:], aQ12[:], ch.ltpMemLength-startIdx,
					ch.lpcOrder)
				// After the re-whitening the LTP state is unscaled; the LTP is scaled down against inter-packet dependency.
				if k == 0 {
					invGainQ31 = smulwb(invGainQ31, ctrl.ltpScaleQ14) << 2
				}
				for i := range lag + silkLTPOrder/2 {
					sLTPQ15[sLTPBufIdx-i-1] = smulwb(invGainQ31, int32(sLTP[ch.ltpMemLength-i-1]))
				}
			} else if gainAdjQ16 != 1<<16 {
				for i := range lag + silkLTPOrder/2 {
					sLTPQ15[sLTPBufIdx-i-1] = smulww(gainAdjQ16, sLTPQ15[sLTPBufIdx-i-1])
				}
			}
		}
		// The long-term prediction.
		if signalType == typeVoiced {
			p := sLTPBufIdx - lag + silkLTPOrder/2
			for i := range ch.subfrLength {
				// Starting at 2 avoids the bias of smlawb.
				ltpPredQ13 := int32(2)
				for t := range silkLTPOrder {
					ltpPredQ13 = smlawb(ltpPredQ13, sLTPQ15[p-t], int32(bQ14[t]))
				}
				p++
				res[i] = exc[i] + ltpPredQ13<<1
				sLTPQ15[sLTPBufIdx] = res[i] << 1
				sLTPBufIdx++
			}
		} else {
			res = exc[:ch.subfrLength]
		}
		for i := range ch.subfrLength {
			pred := lpcSynthesisStep(sLPCQ14, i, aQ12[:], ch.lpcOrder)
			sLPCQ14[silkMaxLPCOrder+i] = addSat32(res[i], lshiftSat32(pred, 4))
			out[i] = int16(sat16(rshiftRound(smulww(sLPCQ14[silkMaxLPCOrder+i], gainQ10), 8)))
		}
		copy(sLPCQ14[:silkMaxLPCOrder], sLPCQ14[ch.subfrLength:ch.subfrLength+silkMaxLPCOrder])
		exc = exc[ch.subfrLength:]
		out = out[ch.subfrLength:]
	}
	copy(ch.sLPCQ14Buf[:], sLPCQ14[:silkMaxLPCOrder])
}

// silkQuantizationOffsetsQ10 is silk_Quantization_Offsets_Q10 (OFFSET_UVL_Q10, OFFSET_UVH_Q10, OFFSET_VL_Q10, OFFSET_VH_Q10).
var silkQuantizationOffsetsQ10 = [2][2]int16{{100, 240}, {32, 100}}
