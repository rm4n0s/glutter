// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): what the packet loss concealment of the CELT decoder
// needs from celt/celt_lpc.c (_celt_lpc, celt_fir_c, celt_iir, _celt_autocorr) and celt/pitch.c (pitch_downsample, celt_fir5,
// pitch_search, find_best_pitch, celt_pitch_xcorr_c). Changed: translated to Go, floating point only, the unrolled kernels written
// as the plain loops they unroll, with the scratch memory in the decoder's state, so that a lost frame allocates nothing.

package opus

const (
	// lpcOrder is CELT_LPC_ORDER.
	lpcOrder = 24
	// maxPeriod is MAX_PERIOD: the longest pitch period, and the excitation the concealment keeps.
	maxPeriod = 1024
	// decodeBufferSize is DECODE_BUFFER_SIZE (DEC_PITCH_BUF_SIZE): the history of the decoder's output, for each channel.
	decodeBufferSize = 2048
	// plcPitchLagMax and plcPitchLagMin are PLC_PITCH_LAG_MAX and PLC_PITCH_LAG_MIN.
	plcPitchLagMax = 720
	plcPitchLagMin = 100
)

// The sizes of the pitch search of the concealment.
const (
	plcLPLen    = decodeBufferSize >> 1             // the history decimated by 2
	plcSearchN  = decodeBufferSize - plcPitchLagMax // pitch_search's len
	plcMaxPitch = plcPitchLagMax - plcPitchLagMin   // pitch_search's max_pitch
)

// plcScratch is the scratch memory of the concealment.
type plcScratch struct {
	lp     [plcLPLen]float32
	xLP4   [plcSearchN >> 2]float32
	yLP4   [(plcSearchN + plcMaxPitch) >> 2]float32
	xcorr  [plcMaxPitch >> 1]float32
	xx     [maxPeriod]float32
	exc    [maxPeriod + lpcOrder]float32
	firTmp [maxPeriod]float32
	iirY   [decodeBufferSize + lpcOrder]float32
	etmp   [modeOverlap]float32
}

// lpc is _celt_lpc: the p coefficients of the linear prediction of the autocorrelation ac (Levinson-Durbin).
func lpc(out []float32, ac []float32, p int) {
	clear(out[:p])
	errv := ac[0]
	if ac[0] <= 1e-10 {
		return
	}
	for i := range p {
		var rr float32
		for j := range i {
			rr += out[j] * ac[i-j]
		}
		rr += ac[i+1]
		r := -rr / errv
		out[i] = r
		for j := range (i + 1) >> 1 {
			tmp1 := out[j]
			tmp2 := out[i-1-j]
			out[j] = tmp1 + r*tmp2
			out[i-1-j] = tmp2 + r*tmp1
		}
		errv = errv - (r*r)*errv
		if errv <= .001*ac[0] {
			break
		}
	}
}

// fir is celt_fir_c: y[i] = x[xo+i] + Σ num[j]·x[xo+i-j-1], with ord samples of history before xo. y is not x.
func fir(x []float32, xo int, num []float32, y []float32, n, ord int) {
	for i := range n {
		sum := x[xo+i]
		for j := range ord {
			sum += num[ord-1-j] * x[xo+i+j-ord]
		}
		y[i] = sum
	}
}

// iir is celt_iir: the all-pole filter den over n samples of x into y (which may be x), with the filter's memory in mem, newest
// first. It sums in libopus's order (four outputs at a time, as an FIR filter whose last taps are patched up), so that its
// rounding is libopus's. scratch has room for n+ord samples.
func iir(x []float32, den []float32, y []float32, n, ord int, mem []float32, scratch []float32) {
	// scratch holds the negated outputs, oldest first, after ord samples of the memory.
	yy := scratch[:n+ord]
	for i := range ord {
		yy[i] = -mem[ord-i-1]
	}
	clear(yy[ord:])
	i := 0
	for ; i < n-3; i += 4 {
		sum0, sum1, sum2, sum3 := x[i], x[i+1], x[i+2], x[i+3]
		for j := range ord {
			r := den[ord-1-j]
			sum0 += r * yy[i+j]
			sum1 += r * yy[i+j+1]
			sum2 += r * yy[i+j+2]
			sum3 += r * yy[i+j+3]
		}
		yy[i+ord] = -sum0
		y[i] = sum0
		sum1 += yy[i+ord] * den[0]
		yy[i+ord+1] = -sum1
		y[i+1] = sum1
		sum2 += yy[i+ord+1] * den[0]
		sum2 += yy[i+ord] * den[1]
		yy[i+ord+2] = -sum2
		y[i+2] = sum2
		sum3 += yy[i+ord+2] * den[0]
		sum3 += yy[i+ord+1] * den[1]
		sum3 += yy[i+ord] * den[2]
		yy[i+ord+3] = -sum3
		y[i+3] = sum3
	}
	// Every call has n a multiple of 4; the rest is filtered one sample at a time.
	for ; i < n; i++ {
		sum := x[i]
		for j := range ord {
			sum += den[ord-1-j] * yy[i+j]
		}
		yy[i+ord] = -sum
		y[i] = sum
	}
	for i := range ord {
		mem[i] = y[n-i-1]
	}
}

// autocorr is _celt_autocorr: the autocorrelation of the n samples of x at the lags 0 to lag, after a window of overlap samples at
// both ends when overlap is not 0. xx is scratch of n samples.
func autocorr(x []float32, ac []float32, window []float32, overlap, lag, n int, xx []float32) {
	xp := x
	if overlap != 0 {
		copy(xx[:n], x[:n])
		for i := range overlap {
			w := window[i]
			xx[i] = x[i] * w
			xx[n-i-1] = x[n-i-1] * w
		}
		xp = xx
	}
	fastN := n - lag
	for k := 0; k <= lag; k++ {
		var sum float32
		for j := range fastN {
			sum += xp[j] * xp[j+k]
		}
		var d float32
		for i := k + fastN; i < n; i++ {
			d += xp[i] * xp[i-k]
		}
		ac[k] = sum + d
	}
}

// fir5 is celt_fir5: the five-tap filter num over x in place.
func fir5(x []float32, num *[5]float32, n int) {
	var mem0, mem1, mem2, mem3, mem4 float32
	for i := range n {
		sum := x[i]
		sum += num[0] * mem0
		sum += num[1] * mem1
		sum += num[2] * mem2
		sum += num[3] * mem3
		sum += num[4] * mem4
		mem4 = mem3
		mem3 = mem2
		mem2 = mem1
		mem1 = mem0
		mem0 = x[i]
		x[i] = sum
	}
}

// pitchDownsample is pitch_downsample: the c channels of x decimated by factor into xLP (n samples), whitened by a fourth-order
// prediction with a zero added.
func (s *plcScratch) pitchDownsample(x *[2][]float32, xLP []float32, n, c, factor int) {
	offset := factor / 2
	x0 := x[0]
	for i := 1; i < n; i++ {
		xLP[i] = .25*x0[factor*i-offset] + .25*x0[factor*i+offset] + .5*x0[factor*i]
	}
	xLP[0] = .25*x0[offset] + .5*x0[0]
	if c == 2 {
		x1 := x[1]
		for i := 1; i < n; i++ {
			xLP[i] += .25*x1[factor*i-offset] + .25*x1[factor*i+offset] + .5*x1[factor*i]
		}
		xLP[0] += .25*x1[offset] + .5*x1[0]
	}
	var ac [5]float32
	autocorr(xLP, ac[:], nil, 0, 4, n, nil)
	ac[0] *= 1.0001
	for i := 1; i <= 4; i++ {
		ac[i] -= ac[i] * (.008 * float32(i)) * (.008 * float32(i))
	}
	var lp [4]float32
	lpc(lp[:], ac[:], 4)
	tmp := float32(1)
	for i := range 4 {
		tmp = .9 * tmp
		lp[i] = lp[i] * tmp
	}
	const c1 = .8
	lp2 := [5]float32{lp[0] + .8, lp[1] + c1*lp[0], lp[2] + c1*lp[1], lp[3] + c1*lp[2], c1 * lp[3]}
	fir5(xLP, &lp2, n)
}

// innerProdAt is celt_inner_prod_c of x[0:n] and y[yo:yo+n].
func innerProdAt(x, y []float32, yo, n int) float32 {
	var xy float32
	for i := range n {
		xy += x[i] * y[yo+i]
	}
	return xy
}

// findBestPitch is find_best_pitch: the two lags of xcorr with the best normalized correlation.
func findBestPitch(xcorr, y []float32, n, maxPitch int) [2]int {
	syy := float32(1)
	bestNum := [2]float32{-1, -1}
	bestDen := [2]float32{0, 0}
	best := [2]int{0, 1}
	for j := range n {
		syy += y[j] * y[j]
	}
	for i := range maxPitch {
		if xcorr[i] > 0 {
			xcorr16 := xcorr[i] * 1e-12
			num := xcorr16 * xcorr16
			if num*bestDen[1] > bestNum[1]*syy {
				if num*bestDen[0] > bestNum[0]*syy {
					bestNum[1], bestDen[1], best[1] = bestNum[0], bestDen[0], best[0]
					bestNum[0], bestDen[0], best[0] = num, syy, i
				} else {
					bestNum[1], bestDen[1], best[1] = num, syy, i
				}
			}
		}
		syy += y[i+n]*y[i+n] - y[i]*y[i]
		syy = max(1, syy)
	}
	return best
}

// pitchSearch is pitch_search: the lag, from 0 to maxPitch, at which y best matches xLP, found at a quarter and then at half of
// the rate of the decimated signal.
func (s *plcScratch) pitchSearch(xLP, y []float32, n, maxPitch int) int {
	lag := n + maxPitch
	xLP4 := s.xLP4[:n>>2]
	yLP4 := s.yLP4[:lag>>2]
	xcorr := s.xcorr[:maxPitch>>1]
	for j := range xLP4 {
		xLP4[j] = xLP[2*j]
	}
	for j := range yLP4 {
		yLP4[j] = y[2*j]
	}
	for i := range maxPitch >> 2 {
		xcorr[i] = innerProdAt(xLP4, yLP4, i, n>>2)
	}
	best := findBestPitch(xcorr, yLP4, n>>2, maxPitch>>2)
	for i := range maxPitch >> 1 {
		xcorr[i] = 0
		if abs(i-2*best[0]) > 2 && abs(i-2*best[1]) > 2 {
			continue
		}
		xcorr[i] = max(-1, innerProdAt(xLP, y, i, n>>1))
	}
	best = findBestPitch(xcorr, y, n>>1, maxPitch>>1)
	offset := 0
	if best[0] > 0 && best[0] < (maxPitch>>1)-1 {
		a := xcorr[best[0]-1]
		b := xcorr[best[0]]
		c := xcorr[best[0]+1]
		if c-a > .7*(b-a) {
			offset = 1
		} else if a-c > .7*(b-c) {
			offset = -1
		}
	}
	return 2*best[0] - offset
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
