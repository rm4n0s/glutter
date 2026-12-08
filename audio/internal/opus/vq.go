// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the decoder's side of celt/vq.c (alg_unquant,
// exp_rotation, normalise_residual, extract_collapse_mask, renormalise_vector; RFC 6716 §4.3.4). Changed: translated to Go,
// floating point only, without the QEXT refinement; the pulses go into a buffer of the caller, so that a frame allocates nothing.

package opus

import "math"

const (
	spreadNone       = 0
	spreadLight      = 1
	spreadNormal     = 2
	spreadAggressive = 3
)

var spreadFactor = [3]int{15, 10, 5}

// cosNorm is celt_cos_norm: cos(pi/2 x), computed in double as libopus does.
func cosNorm(x float32) float32 { return float32(math.Cos((.5 * math.Pi) * float64(x))) }

// rsqrt is celt_rsqrt.
func rsqrt(x float32) float32 { return 1 / float32(math.Sqrt(float64(x))) }

// sqrt32 is celt_sqrt.
func sqrt32(x float32) float32 { return float32(math.Sqrt(float64(x))) }

// innerProd is celt_inner_prod: the sum of x[i]*y[i] in order.
func innerProd(x, y []float32, n int) float32 {
	var xy float32
	for i := range n {
		xy += x[i] * y[i]
	}
	return xy
}

func expRotation1(x []float32, n, stride int, c, s float32) {
	ms := -s
	for i := range n - stride {
		x1, x2 := x[i], x[i+stride]
		x[i+stride] = c*x2 + s*x1
		x[i] = c*x1 + ms*x2
	}
	for i := n - 2*stride - 1; i >= 0; i-- {
		x1, x2 := x[i], x[i+stride]
		x[i+stride] = c*x2 + s*x1
		x[i] = c*x1 + ms*x2
	}
}

// expRotation is exp_rotation: the spreading rotation of the band, in the direction dir.
func expRotation(x []float32, n, dir, stride, k, spread int) {
	if 2*k >= n || spread == spreadNone {
		return
	}
	factor := spreadFactor[spread-1]
	gain := float32(n) / float32(n+factor*k)
	theta := .5 * (gain * gain)
	c := cosNorm(theta)
	s := cosNorm(1 - theta)
	stride2 := 0
	if n >= 8*stride {
		stride2 = 1
		for (stride2*stride2+stride2)*stride+(stride>>2) < n {
			stride2++
		}
	}
	n = int(uint32(n) / uint32(stride))
	for i := range stride {
		b := x[i*n:]
		if dir < 0 {
			if stride2 != 0 {
				expRotation1(b, n, stride2, s, c)
			}
			expRotation1(b, n, 1, c, s)
		} else {
			expRotation1(b, n, 1, c, -s)
			if stride2 != 0 {
				expRotation1(b, n, stride2, s, -c)
			}
		}
	}
}

func normaliseResidual(iy []int, x []float32, n int, ryy, gain float32) {
	g := rsqrt(ryy) * gain
	for i := range n {
		x[i] = float32(iy[i]) * g
	}
}

func extractCollapseMask(iy []int, n, b int) uint32 {
	if b <= 1 {
		return 1
	}
	n0 := int(uint32(n) / uint32(b))
	var mask uint32
	for i := range b {
		tmp := 0
		for j := range n0 {
			tmp |= iy[i*n0+j]
		}
		if tmp != 0 {
			mask |= 1 << uint(i)
		}
	}
	return mask
}

// algUnquant is alg_unquant: k pulses in the n coefficients of x, normalized to gain and spread; iy is room for n pulses. It
// returns the collapse mask of the b blocks.
func algUnquant(x []float32, n, k, spread, b int, dec *rangeDecoder, gain float32, iy []int) uint32 {
	iy = iy[:n]
	ryy := dec.decodePulses(iy, n, k)
	normaliseResidual(iy, x, n, ryy, gain)
	expRotation(x, n, -1, b, k, spread)
	return extractCollapseMask(iy, n, b)
}

// renormaliseVector is renormalise_vector.
func renormaliseVector(x []float32, n int, gain float32) {
	e := float32(1e-15) + innerProd(x, x, n)
	g := rsqrt(e) * gain
	for i := range n {
		x[i] = g * x[i]
	}
}
