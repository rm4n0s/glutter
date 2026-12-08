package main

import "math"

// fft is a radix-2 fast Fourier transform of a fixed size, with its tables made once: a frame of the player computes a
// spectrum without allocating.
type fft struct {
	n        int
	rev      []int
	cos, sin []float64
	re, im   []float64
	window   []float64
}

// newFFT makes the transform of n points (a power of two) with a Hann window.
func newFFT(n int) *fft {
	f := &fft{n: n, rev: make([]int, n), cos: make([]float64, n/2), sin: make([]float64, n/2),
		re: make([]float64, n), im: make([]float64, n), window: make([]float64, n)}
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i := range f.rev {
		r := 0
		for b := 0; b < bits; b++ {
			r |= (i >> b & 1) << (bits - 1 - b)
		}
		f.rev[i] = r
	}
	for i := range f.cos {
		a := -2 * math.Pi * float64(i) / float64(n)
		f.cos[i], f.sin[i] = math.Cos(a), math.Sin(a)
	}
	for i := range f.window {
		f.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1))
	}
	return f
}

// power transforms n samples (windowed) and writes the power of the first n/2 bins into out, scaled so that a full-scale sine
// gives about 1 at its bin.
func (f *fft) power(samples []float32, out []float64) {
	n := f.n
	for i := 0; i < n; i++ {
		var v float64
		if i < len(samples) {
			v = float64(samples[i])
		}
		j := f.rev[i]
		f.re[j], f.im[j] = v*f.window[i], 0
	}
	for size := 2; size <= n; size <<= 1 {
		half, step := size/2, n/size
		for start := 0; start < n; start += size {
			for k := 0; k < half; k++ {
				c, s := f.cos[k*step], f.sin[k*step]
				a, b := start+k, start+k+half
				tr := f.re[b]*c - f.im[b]*s
				ti := f.re[b]*s + f.im[b]*c
				f.re[b], f.im[b] = f.re[a]-tr, f.im[a]-ti
				f.re[a], f.im[a] = f.re[a]+tr, f.im[a]+ti
			}
		}
	}
	// A Hann window halves the amplitude of a sine; a sine of amplitude A puts A*n/4 in its bin.
	scale := 4 / float64(n)
	for i := 0; i < n/2 && i < len(out); i++ {
		re, im := f.re[i]*scale, f.im[i]*scale
		out[i] = re*re + im*im
	}
}
