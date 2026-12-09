// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the fixed-point arithmetic of SILK, from silk/macros.h,
// silk/SigProc_FIX.h, silk/Inlines.h, silk/typedef.h, silk/log2lin.c, silk/bwexpander.c, silk/bwexpander_32.c,
// silk/sum_sqr_shift.c, silk/LPC_inv_pred_gain.c, silk/LPC_fit.c and silk/sort.c. Changed: translated
// to Go, the macros as functions on int32 (whose overflow wraps, as libopus's _ovflw macros ask), in the forms of a platform with
// fast 64-bit multiplication (OPUS_FAST_INT64), which x86-64 and arm64 are. SILK's decoder is integer arithmetic even in the
// floating-point build of libopus, so this port gives libopus's samples exactly.

package opus

import "math/bits"

// The limits of silk/typedef.h.
const (
	silkInt32Max = 0x7FFFFFFF
	silkInt32Min = -0x80000000
	silkInt16Max = 0x7FFF
	silkInt16Min = -0x8000
)

// silkMaxOrderLPC is SILK_MAX_ORDER_LPC.
const silkMaxOrderLPC = 24

func smulwb(a, b int32) int32    { return int32((int64(a) * int64(int16(b))) >> 16) }
func smlawb(a, b, c int32) int32 { return a + int32((int64(b)*int64(int16(c)))>>16) }
func smulbb(a, b int32) int32    { return int32(int16(a)) * int32(int16(b)) }
func smlabb(a, b, c int32) int32 { return a + int32(int16(b))*int32(int16(c)) }
func smultt(a, b int32) int32    { return (a >> 16) * (b >> 16) }
func smulww(a, b int32) int32    { return int32((int64(a) * int64(b)) >> 16) }
func smlaww(a, b, c int32) int32 { return a + int32((int64(b)*int64(c))>>16) }
func smmul(a, b int32) int32     { return int32((int64(a) * int64(b)) >> 32) }

// addSat32 is silk_ADD_SAT32.
func addSat32(a, b int32) int32 {
	s := int64(a) + int64(b)
	return int32(max(min(s, silkInt32Max), silkInt32Min))
}

// subSat32 is silk_SUB_SAT32.
func subSat32(a, b int32) int32 {
	s := int64(a) - int64(b)
	return int32(max(min(s, silkInt32Max), silkInt32Min))
}

// sat16 is silk_SAT16.
func sat16(a int32) int32 { return max(min(a, silkInt16Max), silkInt16Min) }

// limit32 is silk_LIMIT.
func limit32(a, limit1, limit2 int32) int32 {
	if limit1 > limit2 {
		return max(min(a, limit1), limit2)
	}
	return max(min(a, limit2), limit1)
}

// limitInt is silk_LIMIT_int.
func limitInt(a, limit1, limit2 int) int {
	if limit1 > limit2 {
		return max(min(a, limit1), limit2)
	}
	return max(min(a, limit2), limit1)
}

// abs32 is silk_abs.
func abs32(a int32) int32 {
	if a > 0 {
		return a
	}
	return -a
}

// rshiftRound is silk_RSHIFT_ROUND.
func rshiftRound(a int32, shift uint) int32 {
	if shift == 1 {
		return (a >> 1) + (a & 1)
	}
	return ((a >> (shift - 1)) + 1) >> 1
}

// rshiftRound64 is silk_RSHIFT_ROUND64.
func rshiftRound64(a int64, shift uint) int64 {
	if shift == 1 {
		return (a >> 1) + (a & 1)
	}
	return ((a >> (shift - 1)) + 1) >> 1
}

// lshiftSat32 is silk_LSHIFT_SAT32.
func lshiftSat32(a int32, shift uint) int32 {
	return limit32(a, int32(silkInt32Min)>>shift, int32(silkInt32Max)>>shift) << shift
}

// silkRand is silk_RAND.
func silkRand(seed int32) int32 { return int32(907633515 + uint32(seed)*196314165) }

// clz32 is silk_CLZ32.
func clz32(x int32) int32 { return int32(bits.LeadingZeros32(uint32(x))) }

// ror32 is silk_ROR32.
func ror32(a int32, rot int) int32 {
	x := uint32(a)
	switch {
	case rot == 0:
		return a
	case rot < 0:
		m := uint(-rot)
		return int32((x << m) | (x >> (32 - m)))
	}
	r := uint(rot)
	return int32((x << (32 - r)) | (x >> r))
}

// clzFrac is silk_CLZ_FRAC: the leading zeros of in and the 7 bits after its leading one.
func clzFrac(in int32) (lz, fracQ7 int32) {
	lz = clz32(in)
	return lz, ror32(in, int(24-lz)) & 0x7f
}

// sqrtApprox is silk_SQRT_APPROX.
func sqrtApprox(x int32) int32 {
	if x <= 0 {
		return 0
	}
	lz, fracQ7 := clzFrac(x)
	y := int32(46214) // sqrt(2) * 32768
	if lz&1 != 0 {
		y = 32768
	}
	y >>= lz >> 1
	return smlawb(y, y, smulbb(213, fracQ7))
}

// div32VarQ is silk_DIV32_varQ: a good approximation of (a32 << qres) / b32.
func div32VarQ(a32, b32 int32, qres int) int32 {
	aHeadrm := clz32(abs32(a32)) - 1
	a32Nrm := a32 << aHeadrm
	bHeadrm := clz32(abs32(b32)) - 1
	b32Nrm := b32 << bHeadrm
	b32Inv := (silkInt32Max >> 2) / (b32Nrm >> 16)
	result := smulwb(a32Nrm, b32Inv)
	a32Nrm = int32(uint32(a32Nrm) - uint32(smmul(b32Nrm, result))<<3)
	result = smlawb(result, a32Nrm, b32Inv)
	lshift := int(29 + aHeadrm - bHeadrm - int32(qres))
	switch {
	case lshift < 0:
		return lshiftSat32(result, uint(-lshift))
	case lshift < 32:
		return result >> uint(lshift)
	}
	return 0
}

// inverse32VarQ is silk_INVERSE32_varQ: a good approximation of (1 << qres) / b32.
func inverse32VarQ(b32 int32, qres int) int32 {
	bHeadrm := clz32(abs32(b32)) - 1
	b32Nrm := b32 << bHeadrm
	b32Inv := (silkInt32Max >> 2) / (b32Nrm >> 16)
	result := b32Inv << 16
	errQ32 := ((int32(1) << 29) - smulwb(b32Nrm, b32Inv)) << 3
	result = smlaww(result, errQ32, b32Inv)
	lshift := int(61 - bHeadrm - int32(qres))
	switch {
	case lshift <= 0:
		return lshiftSat32(result, uint(-lshift))
	case lshift < 32:
		return result >> uint(lshift)
	}
	return 0
}

// log2lin is silk_log2lin: about 2^(inLogQ7/128).
func log2lin(inLogQ7 int32) int32 {
	if inLogQ7 < 0 {
		return 0
	} else if inLogQ7 >= 3967 {
		return silkInt32Max
	}
	out := int32(1) << (inLogQ7 >> 7)
	fracQ7 := inLogQ7 & 0x7F
	if inLogQ7 < 2048 {
		return out + (out*smlawb(fracQ7, smulbb(fracQ7, 128-fracQ7), -174))>>7
	}
	return out + (out>>7)*smlawb(fracQ7, smulbb(fracQ7, 128-fracQ7), -174)
}

// bwexpander is silk_bwexpander: the chirp of an AR filter of d coefficients in Q12.
func bwexpander(ar []int16, d int, chirpQ16 int32) {
	chirpMinusOneQ16 := chirpQ16 - 65536
	for i := range d - 1 {
		ar[i] = int16(rshiftRound(chirpQ16*int32(ar[i]), 16))
		chirpQ16 += rshiftRound(chirpQ16*chirpMinusOneQ16, 16)
	}
	ar[d-1] = int16(rshiftRound(chirpQ16*int32(ar[d-1]), 16))
}

// bwexpander32 is silk_bwexpander_32.
func bwexpander32(ar []int32, d int, chirpQ16 int32) {
	chirpMinusOneQ16 := chirpQ16 - 65536
	for i := range d - 1 {
		ar[i] = smulww(chirpQ16, ar[i])
		chirpQ16 += rshiftRound(chirpQ16*chirpMinusOneQ16, 16)
	}
	ar[d-1] = smulww(chirpQ16, ar[d-1])
}

// sumSqrShift is silk_sum_sqr_shift: the energy of x, shifted right so that it fits in an int32 with two bits of headroom, and the
// shift.
func sumSqrShift(x []int16, n int) (energy int32, shift int) {
	shft := 31 - int(clz32(int32(n)))
	nrg := int32(n)
	i := 0
	for ; i < n-1; i += 2 {
		tmp := uint32(smulbb(int32(x[i]), int32(x[i])))
		tmp = uint32(int32(tmp) + int32(x[i+1])*int32(x[i+1]))
		nrg = int32(uint32(nrg) + tmp>>uint(shft))
	}
	if i < n {
		tmp := uint32(smulbb(int32(x[i]), int32(x[i])))
		nrg = int32(uint32(nrg) + tmp>>uint(shft))
	}
	shft = max(0, shft+3-int(clz32(nrg)))
	nrg = 0
	i = 0
	for ; i < n-1; i += 2 {
		tmp := uint32(smulbb(int32(x[i]), int32(x[i])))
		tmp = uint32(int32(tmp) + int32(x[i+1])*int32(x[i+1]))
		nrg = int32(uint32(nrg) + tmp>>uint(shft))
	}
	if i < n {
		tmp := uint32(smulbb(int32(x[i]), int32(x[i])))
		nrg = int32(uint32(nrg) + tmp>>uint(shft))
	}
	return nrg, shft
}

// The constants of LPC_inv_pred_gain.c.
const (
	invPredQA     = 24
	invPredALimit = 16773022 // SILK_FIX_CONST(0.99975, QA)
	// invPredMinGainQ30 is SILK_FIX_CONST(1.0f / MAX_PREDICTION_POWER_GAIN, 30).
	invPredMinGainQ30 = 107374
)

// mul32FracQ is MUL32_FRAC_Q.
func mul32FracQ(a, b int32, q uint) int32 { return int32(rshiftRound64(int64(a)*int64(b), q)) }

// lpcInversePredGainQA is LPC_inverse_pred_gain_QA_c: the inverse of the prediction gain of the coefficients aQA, in Q30, or 0
// when the filter is unstable. It changes aQA.
func lpcInversePredGainQA(aQA []int32, order int) int32 {
	invGainQ30 := int32(1 << 30)
	k := order - 1
	for ; k > 0; k-- {
		if aQA[k] > invPredALimit || aQA[k] < -invPredALimit {
			return 0
		}
		rcQ31 := -(aQA[k] << (31 - invPredQA))
		rcMult1Q30 := (1 << 30) - smmul(rcQ31, rcQ31)
		invGainQ30 = smmul(invGainQ30, rcMult1Q30) << 2
		if invGainQ30 < invPredMinGainQ30 {
			return 0
		}
		mult2Q := 32 - clz32(abs32(rcMult1Q30))
		rcMult2 := inverse32VarQ(rcMult1Q30, int(mult2Q+30))
		for n := range (k + 1) >> 1 {
			tmp1 := aQA[n]
			tmp2 := aQA[k-n-1]
			tmp64 := rshiftRound64(int64(subSat32(tmp1, mul32FracQ(tmp2, rcQ31, 31)))*int64(rcMult2), uint(mult2Q))
			if tmp64 > silkInt32Max || tmp64 < silkInt32Min {
				return 0
			}
			aQA[n] = int32(tmp64)
			tmp64 = rshiftRound64(int64(subSat32(tmp2, mul32FracQ(tmp1, rcQ31, 31)))*int64(rcMult2), uint(mult2Q))
			if tmp64 > silkInt32Max || tmp64 < silkInt32Min {
				return 0
			}
			aQA[k-n-1] = int32(tmp64)
		}
	}
	if aQA[k] > invPredALimit || aQA[k] < -invPredALimit {
		return 0
	}
	rcQ31 := -(aQA[0] << (31 - invPredQA))
	rcMult1Q30 := (1 << 30) - smmul(rcQ31, rcQ31)
	invGainQ30 = smmul(invGainQ30, rcMult1Q30) << 2
	if invGainQ30 < invPredMinGainQ30 {
		return 0
	}
	return invGainQ30
}

// lpcInversePredGain is silk_LPC_inverse_pred_gain_c, for coefficients in Q12.
func lpcInversePredGain(aQ12 []int16, order int) int32 {
	var atmpQA [silkMaxOrderLPC]int32
	var dcResp int32
	for k := range order {
		dcResp += int32(aQ12[k])
		atmpQA[k] = int32(aQ12[k]) << (invPredQA - 12)
	}
	if dcResp >= 4096 {
		return 0
	}
	return lpcInversePredGainQA(atmpQA[:], order)
}

// lpcFit is silk_LPC_fit: the coefficients aQIN in Q(qin) as int16 in Q(qout), bandwidth-expanded until they fit.
func lpcFit(aQOUT []int16, aQIN []int32, qout, qin uint, d int) {
	idx := 0
	i := 0
	for ; i < 10; i++ {
		var maxabs int32
		for k := range d {
			absval := abs32(aQIN[k])
			if absval > maxabs {
				maxabs = absval
				idx = k
			}
		}
		maxabs = rshiftRound(maxabs, qin-qout)
		if maxabs <= silkInt16Max {
			break
		}
		maxabs = min(maxabs, 163838)
		chirpQ16 := 65470 - ((maxabs-silkInt16Max)<<14)/((maxabs*int32(idx+1))>>2) // SILK_FIX_CONST(0.999, 16) is 65470
		bwexpander32(aQIN, d, chirpQ16)
	}
	if i == 10 {
		for k := range d {
			aQOUT[k] = int16(sat16(rshiftRound(aQIN[k], qin-qout)))
			aQIN[k] = int32(aQOUT[k]) << (qin - qout)
		}
		return
	}
	for k := range d {
		aQOUT[k] = int16(rshiftRound(aQIN[k], qin-qout))
	}
}

// insertionSortIncreasingInt16 is silk_insertion_sort_increasing_all_values_int16.
func insertionSortIncreasingInt16(a []int16, n int) {
	for i := 1; i < n; i++ {
		value := a[i]
		j := i - 1
		for ; j >= 0 && value < a[j]; j-- {
			a[j+1] = a[j]
		}
		a[j+1] = value
	}
}
