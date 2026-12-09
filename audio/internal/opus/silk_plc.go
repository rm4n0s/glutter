// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the packet loss concealment and the comfort noise of
// SILK, silk/PLC.c (without the deep PLC) and silk/CNG.c (RFC 6716 §4.4). Changed: translated to Go, with the scratch memory in the
// channel's state.

package opus

// The constants of silk/PLC.h.
const (
	plcBWECoefQ16           = 64881 // SILK_FIX_CONST(BWE_COEF, 16), BWE_COEF 0.99
	vPitchGainStartMinQ14   = 11469
	vPitchGainStartMaxQ14   = 15565
	plcMaxPitchLagMs        = 18
	plcRandBufSize          = 128
	plcRandBufMask          = plcRandBufSize - 1
	log2InvLPCGainHighThres = 3
	log2InvLPCGainLowThres  = 8
	pitchDriftFacQ16        = 655
)

// The attenuations of the concealment, for the first lost frame and the ones after it.
var (
	plcHarmAttQ15         = [2]int32{32440, 31130}
	plcRandAttenuateVQ15  = [2]int32{31130, 26214}
	plcRandAttenuateUVQ15 = [2]int32{32440, 29491}
)

// plcReset is silk_PLC_Reset.
func (ch *silkChannel) plcReset() {
	ch.plc.pitchLQ8 = int32(ch.frameLength) << (8 - 1)
	ch.plc.prevGainQ16 = [2]int32{1 << 16, 1 << 16}
	ch.plc.subfrLength = 20
	ch.plc.nbSubfr = 2
}

// plcRun is silk_PLC: a lost frame concealed into frame, or the concealment's state updated from a decoded one.
func (ch *silkChannel) plcRun(ctrl *silkDecControl, frame []int16, lost bool) {
	if ch.fsKHz != ch.plc.fsKHz {
		ch.plcReset()
		ch.plc.fsKHz = ch.fsKHz
	}
	if lost {
		ch.plcConceal(ctrl, frame)
		ch.lossCnt++
	} else {
		ch.plcUpdate(ctrl)
	}
}

// plcUpdate is silk_PLC_update.
func (ch *silkChannel) plcUpdate(ctrl *silkDecControl) {
	plc := &ch.plc
	ch.prevSignalType = int(ch.indices.signalType)
	var ltpGainQ14 int32
	if ch.indices.signalType == typeVoiced {
		// The parameters of the last subframe with a pitch pulse.
		for j := 0; j*ch.subfrLength < ctrl.pitchL[ch.nbSubfr-1]; j++ {
			if j == ch.nbSubfr {
				break
			}
			var temp int32
			for i := range silkLTPOrder {
				temp += int32(ctrl.ltpCoefQ14[(ch.nbSubfr-1-j)*silkLTPOrder+i])
			}
			if temp > ltpGainQ14 {
				ltpGainQ14 = temp
				copy(plc.ltpCoefQ14[:], ctrl.ltpCoefQ14[(ch.nbSubfr-1-j)*silkLTPOrder:])
				plc.pitchLQ8 = int32(ctrl.pitchL[ch.nbSubfr-1-j]) << 8
			}
		}
		plc.ltpCoefQ14 = [silkLTPOrder]int16{}
		plc.ltpCoefQ14[silkLTPOrder/2] = int16(ltpGainQ14)
		// The LTP coefficients are limited.
		if ltpGainQ14 < vPitchGainStartMinQ14 {
			scaleQ10 := (int32(vPitchGainStartMinQ14) << 10) / max(ltpGainQ14, 1)
			for i := range silkLTPOrder {
				plc.ltpCoefQ14[i] = int16(smulbb(int32(plc.ltpCoefQ14[i]), scaleQ10) >> 10)
			}
		} else if ltpGainQ14 > vPitchGainStartMaxQ14 {
			scaleQ14 := (int32(vPitchGainStartMaxQ14) << 14) / max(ltpGainQ14, 1)
			for i := range silkLTPOrder {
				plc.ltpCoefQ14[i] = int16(smulbb(int32(plc.ltpCoefQ14[i]), scaleQ14) >> 14)
			}
		}
	} else {
		plc.pitchLQ8 = smulbb(int32(ch.fsKHz), 18) << 8
		plc.ltpCoefQ14 = [silkLTPOrder]int16{}
	}
	copy(plc.prevLPCQ12[:ch.lpcOrder], ctrl.predCoefQ12[1][:ch.lpcOrder])
	plc.prevLTPScaleQ14 = int16(ctrl.ltpScaleQ14)
	copy(plc.prevGainQ16[:], ctrl.gainsQ16[ch.nbSubfr-2:ch.nbSubfr])
	plc.subfrLength = ch.subfrLength
	plc.nbSubfr = ch.nbSubfr
}

// plcEnergy is silk_PLC_energy: the energies of the last two subframes' excitations.
func (ch *silkChannel) plcEnergy(prevGainQ10 *[2]int32) (energy1 int32, shift1 int, energy2 int32, shift2 int) {
	n := ch.subfrLength
	buf := ch.excBuf[:2*n]
	for k := range 2 {
		for i := range n {
			buf[k*n+i] = int16(sat16(smulww(ch.excQ14[i+(k+ch.nbSubfr-2)*n], prevGainQ10[k]) >> 8))
		}
	}
	energy1, shift1 = sumSqrShift(buf, n)
	energy2, shift2 = sumSqrShift(buf[n:], n)
	return energy1, shift1, energy2, shift2
}

// plcConceal is silk_PLC_conceal: a lost frame from the last pitch, LTP and LPC coefficients and a random excitation.
func (ch *silkChannel) plcConceal(ctrl *silkDecControl, frame []int16) {
	plc := &ch.plc
	sLTPQ14 := ch.sLTPQ15[:ch.ltpMemLength+ch.frameLength]
	sLTP := ch.sLTP[:ch.ltpMemLength]
	prevGainQ10 := [2]int32{plc.prevGainQ16[0] >> 6, plc.prevGainQ16[1] >> 6}
	if ch.firstFrameAfterReset {
		plc.prevLPCQ12 = [silkMaxLPCOrder]int16{}
	}
	energy1, shift1, energy2, shift2 := ch.plcEnergy(&prevGainQ10)
	var randBuf []int32
	if energy1>>uint(shift2) < energy2>>uint(shift1) {
		// The first subframe has the lower energy.
		randBuf = ch.excQ14[max(0, (plc.nbSubfr-1)*plc.subfrLength-plcRandBufSize):]
	} else {
		randBuf = ch.excQ14[max(0, plc.nbSubfr*plc.subfrLength-plcRandBufSize):]
	}
	bQ14 := plc.ltpCoefQ14[:]
	randScaleQ14 := plc.randScaleQ14
	lossIdx := min(1, ch.lossCnt)
	harmGainQ15 := plcHarmAttQ15[lossIdx]
	var randGainQ15 int32
	if ch.prevSignalType == typeVoiced {
		randGainQ15 = plcRandAttenuateVQ15[lossIdx]
	} else {
		randGainQ15 = plcRandAttenuateUVQ15[lossIdx]
	}
	// The LPC concealment: bandwidth expansion of the last LPC coefficients.
	bwexpander(plc.prevLPCQ12[:], ch.lpcOrder, plcBWECoefQ16)
	var aQ12 [silkMaxLPCOrder]int16
	copy(aQ12[:ch.lpcOrder], plc.prevLPCQ12[:ch.lpcOrder])
	if ch.lossCnt == 0 {
		// The first lost frame.
		randScaleQ14 = 1 << 14
		if ch.prevSignalType == typeVoiced {
			// Less random noise for voiced frames.
			for i := range silkLTPOrder {
				randScaleQ14 -= bQ14[i]
			}
			randScaleQ14 = max(3277, randScaleQ14) // 0.2
			randScaleQ14 = int16(smulbb(int32(randScaleQ14), int32(plc.prevLTPScaleQ14)) >> 14)
		} else {
			// Less random noise for unvoiced frames with a high LPC gain.
			invGainQ30 := lpcInversePredGain(plc.prevLPCQ12[:], ch.lpcOrder)
			downScaleQ30 := min(int32(1<<30)>>log2InvLPCGainHighThres, invGainQ30)
			downScaleQ30 = max(int32(1<<30)>>log2InvLPCGainLowThres, downScaleQ30)
			downScaleQ30 <<= log2InvLPCGainHighThres
			randGainQ15 = smulwb(downScaleQ30, randGainQ15) >> 14
		}
	}
	randSeed := plc.randSeed
	lag := int(rshiftRound(plc.pitchLQ8, 8))
	sLTPBufIdx := ch.ltpMemLength
	// The LTP state re-whitened and scaled.
	idx := ch.ltpMemLength - lag - ch.lpcOrder - silkLTPOrder/2
	lpcAnalysisFilter(sLTP[idx:], ch.outBuf[idx:], aQ12[:], ch.ltpMemLength-idx, ch.lpcOrder)
	invGainQ30 := inverse32VarQ(plc.prevGainQ16[1], 46)
	invGainQ30 = min(invGainQ30, silkInt32Max>>1)
	for i := idx + ch.lpcOrder; i < ch.ltpMemLength; i++ {
		sLTPQ14[i] = smulwb(invGainQ30, int32(sLTP[i]))
	}
	// The LTP synthesis.
	for range ch.nbSubfr {
		p := sLTPBufIdx - lag + silkLTPOrder/2
		for range ch.subfrLength {
			ltpPredQ12 := int32(2)
			for t := range silkLTPOrder {
				ltpPredQ12 = smlawb(ltpPredQ12, sLTPQ14[p-t], int32(bQ14[t]))
			}
			p++
			randSeed = silkRand(randSeed)
			r := (randSeed >> 25) & plcRandBufMask
			sLTPQ14[sLTPBufIdx] = smlawb(ltpPredQ12, randBuf[r], int32(randScaleQ14)) << 2
			sLTPBufIdx++
		}
		// The LTP gain and the excitation's gain go down, and the pitch lag slowly up.
		for j := range silkLTPOrder {
			bQ14[j] = int16(smulbb(harmGainQ15, int32(bQ14[j])) >> 15)
		}
		randScaleQ14 = int16(smulbb(int32(randScaleQ14), randGainQ15) >> 15)
		plc.pitchLQ8 = smlawb(plc.pitchLQ8, plc.pitchLQ8, pitchDriftFacQ16)
		plc.pitchLQ8 = min(plc.pitchLQ8, smulbb(plcMaxPitchLagMs, int32(ch.fsKHz))<<8)
		lag = int(rshiftRound(plc.pitchLQ8, 8))
	}
	// The LPC synthesis.
	sLPC := sLTPQ14[ch.ltpMemLength-silkMaxLPCOrder:]
	copy(sLPC[:silkMaxLPCOrder], ch.sLPCQ14Buf[:])
	for i := range ch.frameLength {
		pred := lpcSynthesisStep(sLPC, i, aQ12[:], ch.lpcOrder)
		sLPC[silkMaxLPCOrder+i] = addSat32(sLPC[silkMaxLPCOrder+i], lshiftSat32(pred, 4))
		frame[i] = int16(sat16(sat16(rshiftRound(smulww(sLPC[silkMaxLPCOrder+i], prevGainQ10[1]), 8))))
	}
	copy(ch.sLPCQ14Buf[:], sLPC[ch.frameLength:ch.frameLength+silkMaxLPCOrder])
	plc.randSeed = randSeed
	plc.randScaleQ14 = randScaleQ14
	for i := range silkMaxNbSubfr {
		ctrl.pitchL[i] = lag
	}
}

// plcGlueFrames is silk_PLC_glue_frames: the energy of the first good frame after a loss faded in from the concealed one.
func (ch *silkChannel) plcGlueFrames(frame []int16, length int) {
	plc := &ch.plc
	if ch.lossCnt != 0 {
		plc.concEnergy, plc.concEnergyShift = sumSqrShift(frame, length)
		plc.lastFrameLost = true
		return
	}
	if plc.lastFrameLost {
		energy, energyShift := sumSqrShift(frame, length)
		if energyShift > plc.concEnergyShift {
			plc.concEnergy >>= uint(energyShift - plc.concEnergyShift)
		} else if energyShift < plc.concEnergyShift {
			energy >>= uint(plc.concEnergyShift - energyShift)
		}
		if energy > plc.concEnergy {
			lz := clz32(plc.concEnergy) - 1
			plc.concEnergy <<= uint(lz)
			energy >>= uint(max(24-lz, 0))
			fracQ24 := plc.concEnergy / max(energy, 1)
			gainQ16 := sqrtApprox(fracQ24) << 4
			slopeQ16 := ((int32(1) << 16) - gainQ16) / int32(length)
			// Four times steeper, so that onsets after DTX are not missed.
			slopeQ16 <<= 2
			for i := range length {
				frame[i] = int16(smulwb(gainQ16, int32(frame[i])))
				gainQ16 += slopeQ16
				if gainQ16 > 1<<16 {
					break
				}
			}
		}
	}
	plc.lastFrameLost = false
}

// cngReset is silk_CNG_Reset.
func (ch *silkChannel) cngReset() {
	stepQ15 := int32(silkInt16Max) / int32(ch.lpcOrder+1)
	var acc int32
	for i := range ch.lpcOrder {
		acc += stepQ15
		ch.cng.smthNLSFQ15[i] = int16(acc)
	}
	ch.cng.smthGainQ16 = 0
	ch.cng.randSeed = 3176576
}

// cngExc is silk_CNG_exc.
func cngExc(excQ14 []int32, excBufQ14 []int32, length int, randSeed *int32) {
	excMask := silkCNGBufMaskMax
	for excMask > length {
		excMask >>= 1
	}
	seed := *randSeed
	for i := range length {
		seed = silkRand(seed)
		excQ14[i] = excBufQ14[int(seed>>24)&excMask]
	}
	*randSeed = seed
}

// cngRun is silk_CNG: the comfort noise's parameters updated from a frame without voice activity, and the noise added to frame
// when it was lost.
func (ch *silkChannel) cngRun(ctrl *silkDecControl, frame []int16, length int) {
	cng := &ch.cng
	if ch.fsKHz != cng.fsKHz {
		ch.cngReset()
		cng.fsKHz = ch.fsKHz
	}
	if ch.lossCnt == 0 && ch.prevSignalType == typeNoVoiceActivity {
		for i := range ch.lpcOrder {
			cng.smthNLSFQ15[i] += int16(smulwb(int32(ch.prevNLSFQ15[i])-int32(cng.smthNLSFQ15[i]), silkCNGNLSFSmthQ16))
		}
		// The subframe with the highest gain.
		var maxGainQ16 int32
		subfr := 0
		for i := range ch.nbSubfr {
			if ctrl.gainsQ16[i] > maxGainQ16 {
				maxGainQ16 = ctrl.gainsQ16[i]
				subfr = i
			}
		}
		n := ch.subfrLength
		copy(cng.excBufQ14[n:n*ch.nbSubfr], cng.excBufQ14[:(ch.nbSubfr-1)*n])
		copy(cng.excBufQ14[:n], ch.excQ14[subfr*n:(subfr+1)*n])
		for i := range ch.nbSubfr {
			cng.smthGainQ16 += smulwb(ctrl.gainsQ16[i]-cng.smthGainQ16, silkCNGGainSmthQ16)
			// A smoothed gain 3 dB above the subframe's adapts faster.
			if smulww(cng.smthGainQ16, silkCNGGainSmthThrQ16) > ctrl.gainsQ16[i] {
				cng.smthGainQ16 = ctrl.gainsQ16[i]
			}
		}
	}
	if ch.lossCnt == 0 {
		clear(cng.synthState[:ch.lpcOrder])
		return
	}
	// The comfort noise of a lost frame (or of DTX).
	sig := ch.cngSigQ14[:length+silkMaxLPCOrder]
	gainQ16 := smulww(int32(ch.plc.randScaleQ14), ch.plc.prevGainQ16[1])
	if gainQ16 >= 1<<21 || cng.smthGainQ16 > 1<<23 {
		gainQ16 = smultt(gainQ16, gainQ16)
		gainQ16 = smultt(cng.smthGainQ16, cng.smthGainQ16) - gainQ16<<5
		gainQ16 = sqrtApprox(gainQ16) << 16
	} else {
		gainQ16 = smulww(gainQ16, gainQ16)
		gainQ16 = smulww(cng.smthGainQ16, cng.smthGainQ16) - gainQ16<<5
		gainQ16 = sqrtApprox(gainQ16) << 8
	}
	gainQ10 := gainQ16 >> 6
	cngExc(sig[silkMaxLPCOrder:], cng.excBufQ14[:], length, &cng.randSeed)
	var aQ12 [silkMaxLPCOrder]int16
	nlsf2a(aQ12[:], cng.smthNLSFQ15[:], ch.lpcOrder)
	copy(sig[:silkMaxLPCOrder], cng.synthState[:])
	for i := range length {
		pred := lpcSynthesisStep(sig, i, aQ12[:], ch.lpcOrder)
		sig[silkMaxLPCOrder+i] = addSat32(sig[silkMaxLPCOrder+i], lshiftSat32(pred, 4))
		frame[i] = int16(sat16(int32(frame[i]) + sat16(rshiftRound(smulww(sig[silkMaxLPCOrder+i], gainQ10), 8))))
	}
	copy(cng.synthState[:], sig[length:length+silkMaxLPCOrder])
}
