// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the bit allocation of celt/rate.c and celt/rate.h
// (clt_compute_allocation, interp_bits2pulses, bits2pulses, get_pulses; RFC 6716 §4.3.3). Changed: translated to Go, the decoder's
// side only (the encoder's skip decision is left out), over the 48 kHz mode.

package opus

const (
	allocSteps   = 6
	logMaxPseudo = 6
	maxFineBits  = 8
	fineOffset   = 21
	qthetaOffset = 4
	// qthetaOffsetTwoPhase is QTHETA_OFFSET_TWOPHASE.
	qthetaOffsetTwoPhase = 16
)

var log2FracTable = [24]uint8{
	0,
	8, 13,
	16, 19, 21, 23,
	24, 26, 27, 28, 29, 30, 31, 32,
	32, 33, 34, 34, 35, 36, 36, 37, 37,
}

// getPulses is get_pulses.
func getPulses(i int) int {
	if i < 8 {
		return i
	}
	return (8 + (i & 7)) << ((i >> 3) - 1)
}

// bits2pulses is bits2pulses.
func bits2pulses(band, lm, nbits int) int {
	lm++
	c := cache.bits[cache.index[lm*modeNbEBands+band]:]
	lo, hi := 0, int(c[0])
	nbits--
	for range logMaxPseudo {
		mid := (lo + hi + 1) >> 1
		if int(c[mid]) >= nbits {
			hi = mid
		} else {
			lo = mid
		}
	}
	loBits := -1
	if lo != 0 {
		loBits = int(c[lo])
	}
	if nbits-loBits <= int(c[hi])-nbits {
		return lo
	}
	return hi
}

// pulses2bits is pulses2bits.
func pulses2bits(band, lm, pulses int) int {
	lm++
	if pulses == 0 {
		return 0
	}
	return int(cache.bits[int(cache.index[lm*modeNbEBands+band])+pulses]) + 1
}

// allocation holds the arrays of computeAllocation, so that a frame allocates nothing.
type allocation struct {
	bits1, bits2, thresh, trimOffset [modeNbEBands]int
}

// interpBits2Pulses is interp_bits2pulses, the decoder's side.
func interpBits2Pulses(start, end, skipStart int, bits1, bits2, thresh, capv []int, total int32, balanceOut *int32,
	skipRsv int, intensity *int, intensityRsv int, dualStereo *int, dualStereoRsv int, bits, ebits, finePriority []int,
	c, lm int, ec *rangeDecoder) int {
	allocFloor := c << bitRes
	stereo := 0
	if c > 1 {
		stereo = 1
	}
	logM := lm << bitRes
	lo, hi := 0, 1<<allocSteps
	for range allocSteps {
		mid := (lo + hi) >> 1
		psum := int32(0)
		done := false
		for j := end - 1; j >= start; j-- {
			tmp := bits1[j] + int(int32(mid)*int32(bits2[j])>>allocSteps)
			if tmp >= thresh[j] || done {
				done = true
				psum += int32(min(tmp, capv[j]))
			} else if tmp >= allocFloor {
				psum += int32(allocFloor)
			}
		}
		if psum > total {
			hi = mid
		} else {
			lo = mid
		}
	}
	psum := int32(0)
	done := false
	for j := end - 1; j >= start; j-- {
		tmp := bits1[j] + int(int32(lo)*int32(bits2[j])>>allocSteps)
		if tmp < thresh[j] && !done {
			if tmp >= allocFloor {
				tmp = allocFloor
			} else {
				tmp = 0
			}
		} else {
			done = true
		}
		tmp = min(tmp, capv[j])
		bits[j] = tmp
		psum += int32(tmp)
	}
	codedBands := end
	for ; ; codedBands-- {
		j := codedBands - 1
		if j <= skipStart {
			total += int32(skipRsv)
			break
		}
		left := total - psum
		percoeff := int32(uint32(left) / uint32(eBands[codedBands]-eBands[start]))
		left -= int32(eBands[codedBands]-eBands[start]) * percoeff
		rem := max(int(left)-int(eBands[j]-eBands[start]), 0)
		bandWidth := int(eBands[codedBands] - eBands[j])
		bandBits := bits[j] + int(percoeff)*bandWidth + rem
		if bandBits >= max(thresh[j], allocFloor+(1<<bitRes)) {
			if ec.bitLogp(1) {
				break
			}
			psum += 1 << bitRes
			bandBits -= 1 << bitRes
		}
		psum -= int32(bits[j] + intensityRsv)
		if intensityRsv > 0 {
			intensityRsv = int(log2FracTable[j-start])
		}
		psum += int32(intensityRsv)
		if bandBits >= allocFloor {
			psum += int32(allocFloor)
			bits[j] = allocFloor
		} else {
			bits[j] = 0
		}
	}
	if intensityRsv > 0 {
		*intensity = start + int(ec.uint(uint32(codedBands+1-start)))
	} else {
		*intensity = 0
	}
	if *intensity <= start {
		total += int32(dualStereoRsv)
		dualStereoRsv = 0
	}
	if dualStereoRsv > 0 {
		*dualStereo = 0
		if ec.bitLogp(1) {
			*dualStereo = 1
		}
	} else {
		*dualStereo = 0
	}
	left := total - psum
	percoeff := int32(uint32(left) / uint32(eBands[codedBands]-eBands[start]))
	left -= int32(eBands[codedBands]-eBands[start]) * percoeff
	for j := start; j < codedBands; j++ {
		bits[j] += int(percoeff) * int(eBands[j+1]-eBands[j])
	}
	for j := start; j < codedBands; j++ {
		tmp := int(min(left, int32(eBands[j+1]-eBands[j])))
		bits[j] += tmp
		left -= int32(tmp)
	}
	balance := int32(0)
	j := start
	for ; j < codedBands; j++ {
		n0 := int(eBands[j+1] - eBands[j])
		n := n0 << lm
		bit := int32(bits[j]) + balance
		var excess int32
		if n > 1 {
			excess = max(bit-int32(capv[j]), 0)
			bits[j] = int(bit - excess)
			den := c * n
			if c == 2 && n > 2 && *dualStereo == 0 && j < *intensity {
				den++
			}
			nclogn := den * (int(logN400[j]) + logM)
			offset := (nclogn >> 1) - den*fineOffset
			if n == 2 {
				offset += den << bitRes >> 2
			}
			if bits[j]+offset < den*2<<bitRes {
				offset += nclogn >> 2
			} else if bits[j]+offset < den*3<<bitRes {
				offset += nclogn >> 3
			}
			ebits[j] = max(0, bits[j]+offset+(den<<(bitRes-1)))
			ebits[j] = int(uint32(ebits[j])/uint32(den)) >> bitRes
			if c*ebits[j] > bits[j]>>bitRes {
				ebits[j] = bits[j] >> stereo >> bitRes
			}
			ebits[j] = min(ebits[j], maxFineBits)
			finePriority[j] = 0
			if ebits[j]*(den<<bitRes) >= bits[j]+offset {
				finePriority[j] = 1
			}
			bits[j] -= c * ebits[j] << bitRes
		} else {
			excess = max(0, bit-int32(c<<bitRes))
			bits[j] = int(bit - excess)
			ebits[j] = 0
			finePriority[j] = 1
		}
		if excess > 0 {
			extraFine := min(int(excess>>(stereo+bitRes)), maxFineBits-ebits[j])
			ebits[j] += extraFine
			extraBits := extraFine * c << bitRes
			finePriority[j] = 0
			if int32(extraBits) >= excess-balance {
				finePriority[j] = 1
			}
			excess -= int32(extraBits)
		}
		balance = excess
	}
	*balanceOut = balance
	for ; j < end; j++ {
		ebits[j] = bits[j] >> stereo >> bitRes
		bits[j] = 0
		finePriority[j] = 0
		if ebits[j] < 1 {
			finePriority[j] = 1
		}
	}
	return codedBands
}

// computeAllocation is clt_compute_allocation, the decoder's side.
func (a *allocation) computeAllocation(start, end int, offsets, capv []int, allocTrim int, intensity, dualStereo *int,
	total int32, balance *int32, pulses, ebits, finePriority []int, c, lm int, ec *rangeDecoder) int {
	total = max(total, 0)
	skipStart := start
	skipRsv := 0
	if total >= 1<<bitRes {
		skipRsv = 1 << bitRes
	}
	total -= int32(skipRsv)
	intensityRsv, dualStereoRsv := 0, 0
	if c == 2 {
		intensityRsv = int(log2FracTable[end-start])
		if int32(intensityRsv) > total {
			intensityRsv = 0
		} else {
			total -= int32(intensityRsv)
			if total >= 1<<bitRes {
				dualStereoRsv = 1 << bitRes
			}
			total -= int32(dualStereoRsv)
		}
	}
	bits1, bits2, thresh, trimOffset := a.bits1[:], a.bits2[:], a.thresh[:], a.trimOffset[:]
	for j := start; j < end; j++ {
		w := int(eBands[j+1] - eBands[j])
		thresh[j] = max(c<<bitRes, (3*w<<lm<<bitRes)>>4)
		trimOffset[j] = c * w * (allocTrim - 5 - lm) * (end - j - 1) * (1 << (lm + bitRes)) >> 6
		if w<<lm == 1 {
			trimOffset[j] -= c << bitRes
		}
	}
	lo, hi := 1, modeNbAlloc-1
	for {
		done := false
		psum := 0
		mid := (lo + hi) >> 1
		for j := end - 1; j >= start; j-- {
			n := int(eBands[j+1] - eBands[j])
			bitsj := c * n * int(bandAllocation[mid*modeNbEBands+j]) << lm >> 2
			if bitsj > 0 {
				bitsj = max(0, bitsj+trimOffset[j])
			}
			bitsj += offsets[j]
			if bitsj >= thresh[j] || done {
				done = true
				psum += min(bitsj, capv[j])
			} else if bitsj >= c<<bitRes {
				psum += c << bitRes
			}
		}
		if int32(psum) > total {
			hi = mid - 1
		} else {
			lo = mid + 1
		}
		if lo > hi {
			break
		}
	}
	hi = lo
	lo--
	for j := start; j < end; j++ {
		n := int(eBands[j+1] - eBands[j])
		bits1j := c * n * int(bandAllocation[lo*modeNbEBands+j]) << lm >> 2
		var bits2j int
		if hi >= modeNbAlloc {
			bits2j = capv[j]
		} else {
			bits2j = c * n * int(bandAllocation[hi*modeNbEBands+j]) << lm >> 2
		}
		if bits1j > 0 {
			bits1j = max(0, bits1j+trimOffset[j])
		}
		if bits2j > 0 {
			bits2j = max(0, bits2j+trimOffset[j])
		}
		if lo > 0 {
			bits1j += offsets[j]
		}
		bits2j += offsets[j]
		if offsets[j] > 0 {
			skipStart = j
		}
		bits2j = max(0, bits2j-bits1j)
		bits1[j] = bits1j
		bits2[j] = bits2j
	}
	return interpBits2Pulses(start, end, skipStart, bits1, bits2, thresh, capv, total, balance, skipRsv, intensity,
		intensityRsv, dualStereo, dualStereoRsv, pulses, ebits, finePriority, c, lm, ec)
}
