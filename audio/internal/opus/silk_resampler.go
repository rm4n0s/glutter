// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the decoder's resampler of SILK, silk/resampler.c,
// silk/resampler_private_IIR_FIR.c and silk/resampler_private_up2_HQ.c, with the constants of silk/resampler_rom.h,
// silk/resampler_private.h and silk/resampler_structs.h. Changed: translated to Go, with only what the decoder's output at 48 kHz
// takes from SILK's 8, 12 or 16 kHz (the copy, the 2x upsampler and the IIR and FIR interpolation; no downsampling).

package opus

// The constants of the resampler.
const (
	resamplerMaxIIROrder    = 6
	resamplerOrderFIR12     = 8
	resamplerMaxBatchSizeMs = 10
	resamplerMaxBatchSizeIn = resamplerMaxBatchSizeMs * silkMaxFsKHz
	resamplerUseCopy        = 0
	resamplerUseUp2HQ       = 1
	resamplerUseIIRFIR      = 2
)

// The all-pass coefficients of the 2x upsampler (silk_resampler_up2_hq_0 and _1).
var (
	resamplerUp2HQ0 = [3]int32{1746, 14986, 39083 - 65536}
	resamplerUp2HQ1 = [3]int32{6854, 25769, 55542 - 65536}
)

// resamplerDelayDec is delay_matrix_dec, by the input rate (8, 12, 16 kHz) and the output rate (8, 12, 16, 24, 48, 96 kHz).
var resamplerDelayDec = [3][6]int8{
	{4, 0, 2, 0, 0, 0},
	{0, 9, 4, 7, 4, 4},
	{0, 3, 12, 7, 7, 7},
}

// resamplerRateID is rateID.
func resamplerRateID(r int32) int {
	b2i := func(b bool) int32 {
		if b {
			return 1
		}
		return 0
	}
	return int(min(5, (((r>>12)-b2i(r > 16000))>>b2i(r > 24000))-1))
}

// silkResampler is silk_resampler_state_struct, for the decoder.
type silkResampler struct {
	sIIR        [resamplerMaxIIROrder]int32
	sFIR        [resamplerOrderFIR12]int16
	delayBuf    [96]int16
	function    int
	batchSize   int
	invRatioQ16 int32
	fsInKHz     int
	fsOutKHz    int
	inputDelay  int
	buf         [2*resamplerMaxBatchSizeIn + resamplerOrderFIR12]int16
}

// init is silk_resampler_init for the decoder: from fsIn (8, 12 or 16 kHz) to fsOut, which is not lower.
func (s *silkResampler) init(fsIn, fsOut int32) {
	*s = silkResampler{}
	s.inputDelay = int(resamplerDelayDec[resamplerRateID(fsIn)][resamplerRateID(fsOut)])
	s.fsInKHz = int(fsIn / 1000)
	s.fsOutKHz = int(fsOut / 1000)
	s.batchSize = s.fsInKHz * resamplerMaxBatchSizeMs
	up2x := uint(0)
	switch {
	case fsOut == fsIn*2:
		s.function = resamplerUseUp2HQ
	case fsOut > fsIn:
		s.function = resamplerUseIIRFIR
		up2x = 1
	default:
		s.function = resamplerUseCopy
	}
	s.invRatioQ16 = ((fsIn << (14 + up2x)) / fsOut) << 2
	// The ratio is rounded up.
	for smulww(s.invRatioQ16, fsOut) < fsIn<<up2x {
		s.invRatioQ16++
	}
}

// resample is silk_resampler: inLen samples of in (at least 1 ms) into out.
func (s *silkResampler) resample(out []int16, in []int16, inLen int) {
	nSamples := s.fsInKHz - s.inputDelay
	copy(s.delayBuf[s.inputDelay:s.inputDelay+nSamples], in[:nSamples])
	switch s.function {
	case resamplerUseUp2HQ:
		resamplerUp2HQ(&s.sIIR, out, s.delayBuf[:], s.fsInKHz)
		resamplerUp2HQ(&s.sIIR, out[s.fsOutKHz:], in[nSamples:], inLen-s.fsInKHz)
	case resamplerUseIIRFIR:
		s.iirFIR(out, s.delayBuf[:], s.fsInKHz)
		s.iirFIR(out[s.fsOutKHz:], in[nSamples:], inLen-s.fsInKHz)
	default:
		copy(out[:s.fsInKHz], s.delayBuf[:s.fsInKHz])
		copy(out[s.fsOutKHz:s.fsOutKHz+inLen-s.fsInKHz], in[nSamples:nSamples+inLen-s.fsInKHz])
	}
	copy(s.delayBuf[:s.inputDelay], in[inLen-s.inputDelay:inLen])
}

// resamplerUp2HQ is silk_resampler_private_up2_HQ: n samples of in upsampled 2x into out by two chains of three all-pass sections.
func resamplerUp2HQ(st *[resamplerMaxIIROrder]int32, out []int16, in []int16, n int) {
	for k := range n {
		in32 := int32(in[k]) << 10
		// The even output sample.
		y := in32 - st[0]
		x := smulwb(y, resamplerUp2HQ0[0])
		out1 := st[0] + x
		st[0] = in32 + x
		y = out1 - st[1]
		x = smulwb(y, resamplerUp2HQ0[1])
		out2 := st[1] + x
		st[1] = out1 + x
		y = out2 - st[2]
		x = smlawb(y, y, resamplerUp2HQ0[2])
		out1 = st[2] + x
		st[2] = out2 + x
		out[2*k] = int16(sat16(rshiftRound(out1, 10)))
		// The odd output sample.
		y = in32 - st[3]
		x = smulwb(y, resamplerUp2HQ1[0])
		out1 = st[3] + x
		st[3] = in32 + x
		y = out1 - st[4]
		x = smulwb(y, resamplerUp2HQ1[1])
		out2 = st[4] + x
		st[4] = out1 + x
		y = out2 - st[5]
		x = smlawb(y, y, resamplerUp2HQ1[2])
		out1 = st[5] + x
		st[5] = out2 + x
		out[2*k+1] = int16(sat16(rshiftRound(out1, 10)))
	}
}

// iirFIRInterpol is silk_resampler_private_IIR_FIR_INTERPOL: the 2x upsampled buf interpolated by the 12 fractional FIR filters.
// It returns the samples written.
func iirFIRInterpol(out []int16, buf []int16, maxIndexQ16, indexIncrementQ16 int32) int {
	n := 0
	fir := &silkResamplerFracFIR12
	for indexQ16 := int32(0); indexQ16 < maxIndexQ16; indexQ16 += indexIncrementQ16 {
		t := int(smulwb(indexQ16&0xFFFF, 12))
		b := buf[indexQ16>>16:]
		r := smulbb(int32(b[0]), int32(fir[t*4+0]))
		r = smlabb(r, int32(b[1]), int32(fir[t*4+1]))
		r = smlabb(r, int32(b[2]), int32(fir[t*4+2]))
		r = smlabb(r, int32(b[3]), int32(fir[t*4+3]))
		r = smlabb(r, int32(b[4]), int32(fir[(11-t)*4+3]))
		r = smlabb(r, int32(b[5]), int32(fir[(11-t)*4+2]))
		r = smlabb(r, int32(b[6]), int32(fir[(11-t)*4+1]))
		r = smlabb(r, int32(b[7]), int32(fir[(11-t)*4+0]))
		out[n] = int16(sat16(rshiftRound(r, 15)))
		n++
	}
	return n
}

// iirFIR is silk_resampler_private_IIR_FIR: 2x upsampling followed by FIR interpolation.
func (s *silkResampler) iirFIR(out []int16, in []int16, inLen int) {
	buf := s.buf[:2*s.batchSize+resamplerOrderFIR12]
	copy(buf[:resamplerOrderFIR12], s.sFIR[:])
	indexIncrementQ16 := s.invRatioQ16
	var nSamplesIn int
	for {
		nSamplesIn = min(inLen, s.batchSize)
		resamplerUp2HQ(&s.sIIR, buf[resamplerOrderFIR12:], in, nSamplesIn)
		maxIndexQ16 := int32(nSamplesIn) << (16 + 1)
		out = out[iirFIRInterpol(out, buf, maxIndexQ16, indexIncrementQ16):]
		in = in[nSamplesIn:]
		inLen -= nSamplesIn
		if inLen <= 0 {
			break
		}
		copy(buf[:resamplerOrderFIR12], buf[nSamplesIn<<1:nSamplesIn<<1+resamplerOrderFIR12])
	}
	copy(s.sFIR[:], buf[nSamplesIn<<1:nSamplesIn<<1+resamplerOrderFIR12])
}
