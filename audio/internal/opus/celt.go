// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the decoder's parts of celt/celt.c (comb_filter,
// comb_filter_const_c, init_caps, tf_select_table, resampling_factor) and the icdf tables of celt/celt.h (RFC 6716 §4.3). Changed:
// translated to Go, floating point only, with the history before a filtered block given as an offset into its buffer.

package opus

// The pitch post filter's limits (COMBFILTER_MINPERIOD, COMBFILTER_MAXPERIOD).
const (
	combFilterMinPeriod = 15
	combFilterMaxPeriod = 1024
)

// combFilterGains are the taps of the three tapsets of the post filter.
var combFilterGains = [3][3]float32{
	{0.3066406250, 0.2170410156, 0.1296386719},
	{0.4638671875, 0.2680664062, 0},
	{0.7998046875, 0.1000976562, 0},
}

// combFilterConst is comb_filter_const_c: y[yo+i] = x[xo+i] filtered with the constant taps g10, g11 and g12 at the period t.
// x has t+2 samples of history before xo. y and x may be the same buffer at the same offset: the filter then feeds back on its
// output, as it does in libopus.
func combFilterConst(y []float32, yo int, x []float32, xo, t, n int, g10, g11, g12 float32) {
	x4 := x[xo-t-2]
	x3 := x[xo-t-1]
	x2 := x[xo-t]
	x1 := x[xo-t+1]
	for i := range n {
		x0 := x[xo+i-t+2]
		y[yo+i] = x[xo+i] + g10*x2 + g11*(x1+x3) + g12*(x0+x4)
		x4 = x3
		x3 = x2
		x2 = x1
		x1 = x0
	}
}

// combFilter is comb_filter: the pitch post filter over n samples, cross-faded with the window over overlap samples from the
// period t0, gain g0 and tapset0 of the previous block to t1, g1 and tapset1.
func combFilter(y []float32, yo int, x []float32, xo, t0, t1, n int, g0, g1 float32, tapset0, tapset1 int,
	window []float32, overlap int) {
	if g0 == 0 && g1 == 0 {
		copy(y[yo:yo+n], x[xo:xo+n])
		return
	}
	t0 = max(t0, combFilterMinPeriod)
	t1 = max(t1, combFilterMinPeriod)
	g00 := g0 * combFilterGains[tapset0][0]
	g01 := g0 * combFilterGains[tapset0][1]
	g02 := g0 * combFilterGains[tapset0][2]
	g10 := g1 * combFilterGains[tapset1][0]
	g11 := g1 * combFilterGains[tapset1][1]
	g12 := g1 * combFilterGains[tapset1][2]
	x1 := x[xo-t1+1]
	x2 := x[xo-t1]
	x3 := x[xo-t1-1]
	x4 := x[xo-t1-2]
	if g0 == g1 && t0 == t1 && tapset0 == tapset1 {
		overlap = 0
	}
	i := 0
	for ; i < overlap; i++ {
		x0 := x[xo+i-t1+2]
		f := window[i] * window[i]
		y[yo+i] = x[xo+i] +
			((1-f)*g00)*x[xo+i-t0] +
			((1-f)*g01)*(x[xo+i-t0+1]+x[xo+i-t0-1]) +
			((1-f)*g02)*(x[xo+i-t0+2]+x[xo+i-t0-2]) +
			(f*g10)*x2 +
			(f*g11)*(x1+x3) +
			(f*g12)*(x0+x4)
		x4 = x3
		x3 = x2
		x2 = x1
		x1 = x0
	}
	if g1 == 0 {
		copy(y[yo+overlap:yo+n], x[xo+overlap:xo+n])
		return
	}
	combFilterConst(y, yo+i, x, xo+i, t1, n-i, g10, g11, g12)
}

// initCaps is init_caps: the most bits that each band can take, in 1/8 bits.
func initCaps(capv []int, lm, c int) {
	for i := range modeNbEBands {
		n := int(eBands[i+1]-eBands[i]) << lm
		capv[i] = (int(cache.caps[modeNbEBands*(2*lm+c-1)+i]) + 64) * c * n >> 2
	}
}

// tfSelectTable is tf_select_table: the time-frequency changes of a band, by LM, transient flag, tf_select and tf_res.
var tfSelectTable = [4][8]int8{
	{0, -1, 0, -1, 0, -1, 0, -1},
	{0, -1, 0, -2, 1, 0, 1, -1},
	{0, -2, 0, -3, 2, 0, 1, -1},
	{0, -2, 0, -3, 3, 0, 1, -1},
}

// The icdf tables of the frame header.
var (
	trimICDF   = []uint8{126, 124, 119, 109, 87, 41, 19, 9, 4, 2, 0}
	spreadICDF = []uint8{25, 23, 2, 0}
	tapsetICDF = []uint8{2, 1, 0}
)

// resamplingFactor is resampling_factor: how much the 48 kHz output is decimated for a rate, 0 for a rate that Opus does not
// have.
func resamplingFactor(rate int) int {
	switch rate {
	case 48000:
		return 1
	case 24000:
		return 2
	case 16000:
		return 3
	case 12000:
		return 4
	case 8000:
		return 6
	}
	return 0
}
