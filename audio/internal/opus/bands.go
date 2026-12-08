// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the decoder's side of celt/bands.c (quant_all_bands,
// quant_band, quant_band_stereo, quant_partition, compute_theta, quant_band_n1, the Hadamard interleaving, haar1, stereo_merge,
// anti_collapse, denormalise_bands and the bit-exact helpers; RFC 6716 §4.3.4) and isqrt32 of celt/mathops.c. Changed: translated
// to Go, floating point only, the decoder's paths only (no theta RDO, no encoder resynthesis, no QEXT), with the scratch memory in
// the decoder's state, so that a frame allocates nothing.

package opus

import "math"

// lcgRand is celt_lcg_rand.
func lcgRand(seed uint32) uint32 { return 1664525*seed + 1013904223 }

// fracMul16 is FRAC_MUL16.
func fracMul16(a, b int) int { return (16384 + int(int32(int16(a))*int32(int16(b)))) >> 15 }

// bitexactCos is bitexact_cos.
func bitexactCos(x int16) int16 {
	tmp := (4096 + int32(x)*int32(x)) >> 13
	x2 := int(tmp)
	x2 = (32767 - x2) + fracMul16(x2, -7651+fracMul16(x2, 8277+fracMul16(-626, x2)))
	return int16(1 + x2)
}

// bitexactLog2Tan is bitexact_log2tan.
func bitexactLog2Tan(isin, icos int) int {
	lc := ilog(uint32(icos))
	ls := ilog(uint32(isin))
	icos <<= 15 - lc
	isin <<= 15 - ls
	return (ls-lc)*(1<<11) + fracMul16(isin, fracMul16(isin, -2597)+7932) - fracMul16(icos, fracMul16(icos, -2597)+7932)
}

// isqrt32 is isqrt32.
func isqrt32(val uint32) uint32 {
	g := uint32(0)
	bshift := (ilog(val) - 1) >> 1
	b := uint32(1) << uint(bshift)
	for {
		t := ((g << 1) + b) << uint(bshift)
		if t <= val {
			g += b
			val -= t
		}
		b >>= 1
		bshift--
		if bshift < 0 {
			break
		}
	}
	return g
}

// The sizes of the scratch memory of the band decoding.
const (
	maxBandN = 176                                  // the widest band: 8 × (100 − 78)
	maxNorm  = 8 * 78                               // M × eBands[nbEBands−1]
	maxFreq  = modeNbShortMdcts * modeShortMdct * 2 // the coefficients of two channels
)

var orderyTable = [...]int{
	1, 0,
	3, 0, 2, 1,
	7, 0, 4, 3, 6, 1, 5, 2,
	15, 0, 8, 7, 12, 3, 11, 4, 14, 1, 9, 6, 13, 2, 10, 5,
}

var bitInterleaveTable = [16]uint8{0, 1, 1, 1, 2, 3, 3, 3, 2, 3, 3, 3, 2, 3, 3, 3}

var bitDeinterleaveTable = [16]uint8{
	0x00, 0x03, 0x0C, 0x0F, 0x30, 0x33, 0x3C, 0x3F,
	0xC0, 0xC3, 0xCC, 0xCF, 0xF0, 0xF3, 0xFC, 0xFF,
}

var exp2Table8 = [8]int{16384, 17866, 19483, 21247, 23170, 25267, 27554, 30048}

// bandCtx is struct band_ctx of the decoder, with the scratch memory.
type bandCtx struct {
	i             int
	intensity     int
	spread        int
	tfChange      int
	ec            *rangeDecoder
	remainingBits int32
	seed          uint32
	disableInv    bool
	iy            [maxBandN]int
	tmp           [maxBandN]float32
	norm          [2 * maxNorm]float32
}

// splitCtx is struct split_ctx.
type splitCtx struct {
	inv    bool
	imid   int
	iside  int
	delta  int
	itheta int
	qalloc int
}

func (ctx *bandCtx) deinterleaveHadamard(x []float32, n0, stride int, hadamard bool) {
	n := n0 * stride
	tmp := ctx.tmp[:n]
	if hadamard {
		ordery := orderyTable[stride-2:]
		for i := range stride {
			for j := range n0 {
				tmp[ordery[i]*n0+j] = x[j*stride+i]
			}
		}
	} else {
		for i := range stride {
			for j := range n0 {
				tmp[i*n0+j] = x[j*stride+i]
			}
		}
	}
	copy(x, tmp)
}

func (ctx *bandCtx) interleaveHadamard(x []float32, n0, stride int, hadamard bool) {
	n := n0 * stride
	tmp := ctx.tmp[:n]
	if hadamard {
		ordery := orderyTable[stride-2:]
		for i := range stride {
			for j := range n0 {
				tmp[j*stride+i] = x[ordery[i]*n0+j]
			}
		}
	} else {
		for i := range stride {
			for j := range n0 {
				tmp[j*stride+i] = x[i*n0+j]
			}
		}
	}
	copy(x, tmp)
}

// haar1 is haar1.
func haar1(x []float32, n0, stride int) {
	n0 >>= 1
	for i := range stride {
		for j := range n0 {
			tmp1 := float32(.70710678) * x[stride*2*j+i]
			tmp2 := float32(.70710678) * x[stride*(2*j+1)+i]
			x[stride*2*j+i] = tmp1 + tmp2
			x[stride*(2*j+1)+i] = tmp1 - tmp2
		}
	}
}

func computeQN(n, b, offset, pulseCap int, stereo bool) int {
	n2 := 2*n - 1
	if stereo && n == 2 {
		n2--
	}
	qb := (b + n2*offset) / n2
	qb = min(b-pulseCap-(4<<bitRes), qb)
	qb = min(8<<bitRes, qb)
	if qb < (1 << bitRes >> 1) {
		return 1
	}
	qn := exp2Table8[qb&0x7] >> (14 - (qb >> bitRes))
	return (qn + 1) >> 1 << 1
}

func (ctx *bandCtx) computeTheta(sctx *splitCtx, n int, b *int, bb, b0, lm int, stereo bool, fill *int) {
	ec := ctx.ec
	i := ctx.i
	pulseCap := int(logN400[i]) + lm*(1<<bitRes)
	off := qthetaOffset
	if stereo && n == 2 {
		off = qthetaOffsetTwoPhase
	}
	offset := (pulseCap >> 1) - off
	qn := computeQN(n, *b, offset, pulseCap, stereo)
	if stereo && i >= ctx.intensity {
		qn = 1
	}
	itheta := 0
	inv := false
	tell := int(ec.tellFrac())
	if qn != 1 {
		switch {
		case stereo && n > 2:
			const p0 = 3
			x0 := qn / 2
			ft := uint32(p0*(x0+1) + x0)
			fs := int(ec.decode(ft))
			var x int
			if fs < (x0+1)*p0 {
				x = fs / p0
			} else {
				x = x0 + 1 + (fs - (x0+1)*p0)
			}
			var fl, fh int
			if x <= x0 {
				fl, fh = p0*x, p0*(x+1)
			} else {
				fl, fh = (x-1-x0)+(x0+1)*p0, (x-x0)+(x0+1)*p0
			}
			ec.update(uint32(fl), uint32(fh), ft)
			itheta = x
		case b0 > 1 || stereo:
			itheta = int(ec.uint(uint32(qn + 1)))
		default:
			ft := ((qn >> 1) + 1) * ((qn >> 1) + 1)
			fm := int(ec.decode(uint32(ft)))
			var fs, fl int
			if fm < ((qn>>1)*((qn>>1)+1))>>1 {
				itheta = int((isqrt32(8*uint32(fm)+1) - 1) >> 1)
				fs = itheta + 1
				fl = itheta * (itheta + 1) >> 1
			} else {
				itheta = int((2*uint32(qn+1) - isqrt32(8*uint32(ft-fm-1)+1)) >> 1)
				fs = qn + 1 - itheta
				fl = ft - ((qn + 1 - itheta) * (qn + 2 - itheta) >> 1)
			}
			ec.update(uint32(fl), uint32(fl+fs), uint32(ft))
		}
		itheta = int(uint32(itheta*16384) / uint32(qn))
	} else if stereo {
		if *b > 2<<bitRes && ctx.remainingBits > 2<<bitRes {
			inv = ec.bitLogp(2)
		}
		if ctx.disableInv {
			inv = false
		}
		itheta = 0
	}
	qalloc := int(ec.tellFrac()) - tell
	*b -= qalloc
	var imid, iside, delta int
	switch itheta {
	case 0:
		imid, iside = 32767, 0
		*fill &= (1 << bb) - 1
		delta = -16384
	case 16384:
		imid, iside = 0, 32767
		*fill &= ((1 << bb) - 1) << bb
		delta = 16384
	default:
		imid = int(bitexactCos(int16(itheta)))
		iside = int(bitexactCos(int16(16384 - itheta)))
		delta = fracMul16((n-1)<<7, bitexactLog2Tan(iside, imid))
	}
	*sctx = splitCtx{inv: inv, imid: imid, iside: iside, delta: delta, itheta: itheta, qalloc: qalloc}
}

func (ctx *bandCtx) quantBandN1(x, y, lowbandOut []float32) uint32 {
	cur := x
	for range 1 + boolInt(y != nil) {
		sign := uint32(0)
		if ctx.remainingBits >= 1<<bitRes {
			sign = ctx.ec.bits(1)
			ctx.remainingBits -= 1 << bitRes
		}
		if sign != 0 {
			cur[0] = -1
		} else {
			cur[0] = 1
		}
		cur = y
	}
	if lowbandOut != nil {
		lowbandOut[0] = x[0]
	}
	return 1
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (ctx *bandCtx) quantPartition(x []float32, n, b, bb int, lowband []float32, lm int, gain float32, fill int) uint32 {
	i := ctx.i
	b0 := bb
	var cm uint32
	c := cache.bits[cache.index[(lm+1)*modeNbEBands+i]:]
	if lm != -1 && b > int(c[c[0]])+12 && n > 2 {
		var sctx splitCtx
		n >>= 1
		y := x[n:]
		lm--
		if bb == 1 {
			fill = (fill & 1) | (fill << 1)
		}
		bb = (bb + 1) >> 1
		ctx.computeTheta(&sctx, n, &b, bb, b0, lm, false, &fill)
		mid := (1. / 32768) * float32(sctx.imid)
		side := (1. / 32768) * float32(sctx.iside)
		delta, itheta := sctx.delta, sctx.itheta
		if b0 > 1 && itheta&0x3fff != 0 {
			if itheta > 8192 {
				delta -= delta >> (4 - lm)
			} else {
				delta = min(0, delta+(n<<bitRes>>(5-lm)))
			}
		}
		mbits := max(0, min(b, (b-delta)/2))
		sbits := b - mbits
		ctx.remainingBits -= int32(sctx.qalloc)
		var nextLowband2 []float32
		if lowband != nil {
			nextLowband2 = lowband[n:]
		}
		rebalance := ctx.remainingBits
		if mbits >= sbits {
			cm = ctx.quantPartition(x, n, mbits, bb, lowband, lm, gain*mid, fill)
			rebalance = int32(mbits) - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitRes && itheta != 0 {
				sbits += int(rebalance) - (3 << bitRes)
			}
			cm |= ctx.quantPartition(y, n, sbits, bb, nextLowband2, lm, gain*side, fill>>bb) << uint(b0>>1)
		} else {
			cm = ctx.quantPartition(y, n, sbits, bb, nextLowband2, lm, gain*side, fill>>bb) << uint(b0>>1)
			rebalance = int32(sbits) - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitRes && itheta != 16384 {
				mbits += int(rebalance) - (3 << bitRes)
			}
			cm |= ctx.quantPartition(x, n, mbits, bb, lowband, lm, gain*mid, fill)
		}
		return cm
	}
	q := bits2pulses(i, lm, b)
	currBits := pulses2bits(i, lm, q)
	ctx.remainingBits -= int32(currBits)
	for ctx.remainingBits < 0 && q > 0 {
		ctx.remainingBits += int32(currBits)
		q--
		currBits = pulses2bits(i, lm, q)
		ctx.remainingBits -= int32(currBits)
	}
	if q != 0 {
		k := getPulses(q)
		return algUnquant(x, n, k, ctx.spread, bb, ctx.ec, gain, ctx.iy[:])
	}
	cmMask := uint32(1)<<uint(bb) - 1
	fill &= int(cmMask)
	if fill == 0 {
		clear(x[:n])
		return 0
	}
	if lowband == nil {
		for j := range n {
			ctx.seed = lcgRand(ctx.seed)
			x[j] = float32(int32(ctx.seed) >> 20)
		}
		cm = cmMask
	} else {
		for j := range n {
			ctx.seed = lcgRand(ctx.seed)
			tmp := float32(1.0 / 256)
			if ctx.seed&0x8000 == 0 {
				tmp = -tmp
			}
			x[j] = lowband[j] + tmp
		}
		cm = uint32(fill)
	}
	renormaliseVector(x, n, gain)
	return cm
}

func (ctx *bandCtx) quantBand(x []float32, n, b, bb int, lowband []float32, lm int, lowbandOut []float32, gain float32,
	lowbandScratch []float32, fill int) uint32 {
	n0 := n
	b0 := bb
	timeDivide := 0
	recombine := 0
	longBlocks := b0 == 1
	nB := int(uint32(n) / uint32(bb))
	if n == 1 {
		return ctx.quantBandN1(x, nil, lowbandOut)
	}
	tfChange := ctx.tfChange
	if tfChange > 0 {
		recombine = tfChange
	}
	if lowbandScratch != nil && lowband != nil && (recombine != 0 || (nB&1 == 0 && tfChange < 0) || b0 > 1) {
		copy(lowbandScratch[:n], lowband[:n])
		lowband = lowbandScratch
	}
	for k := range recombine {
		if lowband != nil {
			haar1(lowband, n>>k, 1<<k)
		}
		fill = int(bitInterleaveTable[fill&0xF]) | int(bitInterleaveTable[fill>>4])<<2
	}
	bb >>= recombine
	nB <<= recombine
	for nB&1 == 0 && tfChange < 0 {
		if lowband != nil {
			haar1(lowband, nB, bb)
		}
		fill |= fill << bb
		bb <<= 1
		nB >>= 1
		timeDivide++
		tfChange++
	}
	b0 = bb
	nB0 := nB
	if b0 > 1 && lowband != nil {
		ctx.deinterleaveHadamard(lowband, nB>>recombine, b0<<recombine, longBlocks)
	}
	cm := ctx.quantPartition(x, n, b, bb, lowband, lm, gain, fill)
	if b0 > 1 {
		ctx.interleaveHadamard(x, nB>>recombine, b0<<recombine, longBlocks)
	}
	nB = nB0
	bb = b0
	for range timeDivide {
		bb >>= 1
		nB <<= 1
		cm |= cm >> uint(bb)
		haar1(x, nB, bb)
	}
	for k := range recombine {
		cm = uint32(bitDeinterleaveTable[cm])
		haar1(x, n0>>k, 1<<k)
	}
	bb <<= recombine
	if lowbandOut != nil {
		nn := sqrt32(float32(n0))
		for j := range n0 {
			lowbandOut[j] = nn * x[j]
		}
	}
	cm &= (1 << uint(bb)) - 1
	return cm
}

// stereoMerge is stereo_merge.
func stereoMerge(x, y []float32, mid float32, n int) {
	xp := innerProd(y, x, n)
	side := innerProd(y, y, n)
	xp = mid * xp
	el := mid*mid + side - 2*xp
	er := mid*mid + side + 2*xp
	if er < 6e-4 || el < 6e-4 {
		copy(y[:n], x[:n])
		return
	}
	lgain := rsqrt(el)
	rgain := rsqrt(er)
	for j := range n {
		l := mid * x[j]
		r := y[j]
		x[j] = lgain * (l - r)
		y[j] = rgain * (l + r)
	}
}

func (ctx *bandCtx) quantBandStereo(x, y []float32, n, b, bb int, lowband []float32, lm int, lowbandOut, lowbandScratch []float32,
	fill int) uint32 {
	if n == 1 {
		return ctx.quantBandN1(x, y, lowbandOut)
	}
	origFill := fill
	var sctx splitCtx
	ctx.computeTheta(&sctx, n, &b, bb, bb, lm, true, &fill)
	mid := (1. / 32768) * float32(sctx.imid)
	side := (1. / 32768) * float32(sctx.iside)
	delta, itheta := sctx.delta, sctx.itheta
	var cm uint32
	if n == 2 {
		mbits := b
		sbits := 0
		if itheta != 0 && itheta != 16384 {
			sbits = 1 << bitRes
		}
		mbits -= sbits
		c := itheta > 8192
		ctx.remainingBits -= int32(sctx.qalloc + sbits)
		x2, y2 := x, y
		if c {
			x2, y2 = y, x
		}
		sign := 0
		if sbits != 0 {
			sign = int(ctx.ec.bits(1))
		}
		sign = 1 - 2*sign
		cm = ctx.quantBand(x2, n, mbits, bb, lowband, lm, lowbandOut, 1, lowbandScratch, origFill)
		y2[0] = -float32(sign) * x2[1]
		y2[1] = float32(sign) * x2[0]
		x[0] = mid * x[0]
		x[1] = mid * x[1]
		y[0] = side * y[0]
		y[1] = side * y[1]
		tmp := x[0]
		x[0] = tmp - y[0]
		y[0] = tmp + y[0]
		tmp = x[1]
		x[1] = tmp - y[1]
		y[1] = tmp + y[1]
	} else {
		mbits := max(0, min(b, (b-delta)/2))
		sbits := b - mbits
		ctx.remainingBits -= int32(sctx.qalloc)
		rebalance := ctx.remainingBits
		if mbits >= sbits {
			cm = ctx.quantBand(x, n, mbits, bb, lowband, lm, lowbandOut, 1, lowbandScratch, fill)
			rebalance = int32(mbits) - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitRes && itheta != 0 {
				sbits += int(rebalance) - (3 << bitRes)
			}
			cm |= ctx.quantBand(y, n, sbits, bb, nil, lm, nil, side, nil, fill>>bb)
		} else {
			cm = ctx.quantBand(y, n, sbits, bb, nil, lm, nil, side, nil, fill>>bb)
			rebalance = int32(sbits) - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitRes && itheta != 16384 {
				mbits += int(rebalance) - (3 << bitRes)
			}
			cm |= ctx.quantBand(x, n, mbits, bb, lowband, lm, lowbandOut, 1, lowbandScratch, fill)
		}
	}
	if n != 2 {
		stereoMerge(x, y, mid, n)
	}
	if sctx.inv {
		for j := range n {
			y[j] = -y[j]
		}
	}
	return cm
}

func specialHybridFolding(norm, norm2 []float32, start, m int, dualStereo bool) {
	n1 := m * int(eBands[start+1]-eBands[start])
	n2 := m * int(eBands[start+2]-eBands[start+1])
	if n2 > n1 {
		copy(norm[n1:n2], norm[2*n1-n2:n1])
		if dualStereo {
			copy(norm2[n1:n2], norm2[2*n1-n2:n1])
		}
	}
}

// quantAllBands is quant_all_bands, the decoder's side: the normalized coefficients of every band into x (and y for stereo).
func (ctx *bandCtx) quantAllBands(start, end int, x, y []float32, collapseMasks []uint8, pulses []int, shortBlocks bool,
	spread int, dualStereo bool, intensity int, tfRes []int, totalBits, balance int32, ec *rangeDecoder, lm, codedBands int,
	seed *uint32, disableInv bool) {
	c := 1
	if y != nil {
		c = 2
	}
	m := 1 << lm
	bb := 1
	if shortBlocks {
		bb = m
	}
	normOffset := m * int(eBands[start])
	normLen := m*int(eBands[modeNbEBands-1]) - normOffset
	norm := ctx.norm[:normLen]
	norm2 := ctx.norm[normLen : 2*normLen]
	lowbandScratch := x[m*int(eBands[modeEffEBands-1]):]
	lowbandOffset := 0
	updateLowband := true
	ctx.ec = ec
	ctx.intensity = intensity
	ctx.seed = *seed
	ctx.spread = spread
	ctx.disableInv = disableInv
	for i := start; i < end; i++ {
		ctx.i = i
		last := i == end-1
		xb := x[m*int(eBands[i]):]
		var yb []float32
		if y != nil {
			yb = y[m*int(eBands[i]):]
		}
		n := m*int(eBands[i+1]) - m*int(eBands[i])
		tell := int32(ec.tellFrac())
		if i != start {
			balance -= tell
		}
		remainingBits := totalBits - tell - 1
		ctx.remainingBits = remainingBits
		b := 0
		if i <= codedBands-1 {
			currBalance := balance / int32(min(3, codedBands-i))
			b = max(0, min(16383, int(min(remainingBits+1, int32(pulses[i])+currBalance))))
		}
		if (m*int(eBands[i])-n >= m*int(eBands[start]) || i == start+1) && (updateLowband || lowbandOffset == 0) {
			lowbandOffset = i
		}
		if i == start+1 {
			specialHybridFolding(norm, norm2, start, m, dualStereo)
		}
		ctx.tfChange = tfRes[i]
		scratch := lowbandScratch
		if last {
			scratch = nil
		}
		effectiveLowband := -1
		var xcm, ycm uint32
		if lowbandOffset != 0 && (spread != spreadAggressive || bb > 1 || ctx.tfChange < 0) {
			effectiveLowband = max(0, m*int(eBands[lowbandOffset])-normOffset-n)
			foldStart := lowbandOffset
			for {
				foldStart--
				if m*int(eBands[foldStart]) <= effectiveLowband+normOffset {
					break
				}
			}
			foldEnd := lowbandOffset - 1
			for {
				foldEnd++
				if foldEnd >= i || m*int(eBands[foldEnd]) >= effectiveLowband+normOffset+n {
					break
				}
			}
			for foldI := foldStart; ; {
				xcm |= uint32(collapseMasks[foldI*c+0])
				ycm |= uint32(collapseMasks[foldI*c+c-1])
				foldI++
				if foldI >= foldEnd {
					break
				}
			}
		} else {
			xcm = (1 << uint(bb)) - 1
			ycm = xcm
		}
		if dualStereo && i == intensity {
			dualStereo = false
			for j := range m*int(eBands[i]) - normOffset {
				norm[j] = .5 * (norm[j] + norm2[j])
			}
		}
		var lowbandX, lowbandY, outX, outY []float32
		if effectiveLowband != -1 {
			lowbandX = norm[effectiveLowband:]
			lowbandY = norm2[effectiveLowband:]
		}
		if !last {
			outX = norm[m*int(eBands[i])-normOffset:]
			outY = norm2[m*int(eBands[i])-normOffset:]
		}
		if dualStereo {
			xcm = ctx.quantBand(xb, n, b/2, bb, lowbandX, lm, outX, 1, scratch, int(xcm))
			ycm = ctx.quantBand(yb, n, b/2, bb, lowbandY, lm, outY, 1, scratch, int(ycm))
		} else {
			if yb != nil {
				xcm = ctx.quantBandStereo(xb, yb, n, b, bb, lowbandX, lm, outX, scratch, int(xcm|ycm))
			} else {
				xcm = ctx.quantBand(xb, n, b, bb, lowbandX, lm, outX, 1, scratch, int(xcm|ycm))
			}
			ycm = xcm
		}
		collapseMasks[i*c+0] = uint8(xcm)
		collapseMasks[i*c+c-1] = uint8(ycm)
		balance += int32(pulses[i]) + tell
		updateLowband = b > n<<bitRes
	}
	*seed = ctx.seed
}

// antiCollapse is anti_collapse, the decoder's side.
func antiCollapse(x []float32, collapseMasks []uint8, lm, c, size, start, end int, logE, prev1LogE, prev2LogE []float32,
	pulses []int, seed uint32) {
	for i := start; i < end; i++ {
		n0 := int(eBands[i+1] - eBands[i])
		depth := int(uint32(1+pulses[i])/uint32(n0)) >> lm
		thresh := .5 * exp2(-.125*float32(depth))
		sqrt1 := rsqrt(float32(n0 << lm))
		for ch := range c {
			prev1 := prev1LogE[ch*modeNbEBands+i]
			prev2 := prev2LogE[ch*modeNbEBands+i]
			if c == 1 {
				prev1 = max(prev1, prev1LogE[modeNbEBands+i])
				prev2 = max(prev2, prev2LogE[modeNbEBands+i])
			}
			ediff := logE[ch*modeNbEBands+i] - min(prev1, prev2)
			ediff = max(0, ediff)
			r := 2 * exp2(-ediff)
			if lm == 3 {
				r *= 1.41421356
			}
			r = min(thresh, r)
			r = r * sqrt1
			xb := x[ch*size+(int(eBands[i])<<lm):]
			renormalize := false
			for k := range 1 << lm {
				if collapseMasks[i*c+ch]&(1<<uint(k)) == 0 {
					for j := range n0 {
						seed = lcgRand(seed)
						if seed&0x8000 != 0 {
							xb[(j<<lm)+k] = r
						} else {
							xb[(j<<lm)+k] = -r
						}
					}
					renormalize = true
				}
			}
			if renormalize {
				renormaliseVector(xb, n0<<lm, 1)
			}
		}
	}
}

// exp2 is celt_exp2: 2^x, computed in double as libopus does.
func exp2(x float32) float32 { return float32(math.Exp(0.6931471805599453094 * float64(x))) }

// denormaliseBands is denormalise_bands: the coefficients of a channel from its normalized bands and their energies.
func denormaliseBands(x, freq []float32, bandLogE []float32, start, end, m, downsample int, silence bool) {
	n := m * modeShortMdct
	bound := m * int(eBands[end])
	if downsample != 1 {
		bound = min(bound, n/downsample)
	}
	if silence {
		bound = 0
		start, end = 0, 0
	}
	f := 0
	xi := m * int(eBands[start])
	if start != 0 {
		for range m * int(eBands[start]) {
			freq[f] = 0
			f++
		}
	} else {
		f += m * int(eBands[start])
	}
	for i := start; i < end; i++ {
		j := m * int(eBands[i])
		bandEnd := m * int(eBands[i+1])
		lg := bandLogE[i] + eMeans[i]
		g := exp2(min(32, lg))
		for ; j < bandEnd; j++ {
			freq[f] = x[xi] * g
			f++
			xi++
		}
	}
	clear(freq[bound:n])
}
