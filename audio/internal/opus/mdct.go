// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the floating-point FFT of celt/kiss_fft.c
// (opus_fft_impl, kf_bfly2 to kf_bfly5) and the inverse MDCT of celt/mdct.c (clt_mdct_backward_c), which libopus took from
// KISS FFT (Mark Borgerding, BSD-3-Clause). Changed: translated to Go over interleaved float32 slices (the complex value k at 2k and
// 2k+1), only the radices and sizes of the standard 48 kHz mode, the tables generated from static_modes_float.h.

package opus

// kissCpx is kiss_twiddle_cpx: a complex twiddle.
type kissCpx struct{ r, i float32 }

// fftState is kiss_fft_state of a static mode.
type fftState struct {
	nfft    int
	scale   float32
	shift   int
	factors [16]int16
	bitrev  []int16
}

// maxFactors is MAXFACTORS.
const maxFactors = 8

func fftBfly2(f []float32, m, n int) {
	const tw = float32(0.7071067812)
	// m is 4: the radix 2 comes after a radix 4.
	for i := range n {
		o := 16 * i // 8 complex values a group
		for k := range 4 {
			a, b := o+2*k, o+2*(k+4)
			var tr, ti float32
			switch k {
			case 0:
				tr, ti = f[b], f[b+1]
			case 1:
				tr = (f[b] + f[b+1]) * tw
				ti = (f[b+1] - f[b]) * tw
			case 2:
				tr, ti = f[b+1], -f[b]
			case 3:
				tr = (f[b+1] - f[b]) * tw
				ti = -(f[b+1] + f[b]) * tw
			}
			f[b], f[b+1] = f[a]-tr, f[a+1]-ti
			f[a], f[a+1] = f[a]+tr, f[a+1]+ti
		}
	}
	_ = m
}

func fftBfly4(f []float32, fstride int, tw []kissCpx, m, n, mm int) {
	if m == 1 {
		for i := range n {
			o := 8 * i
			s0r, s0i := f[o]-f[o+4], f[o+1]-f[o+5]
			f[o], f[o+1] = f[o]+f[o+4], f[o+1]+f[o+5]
			s1r, s1i := f[o+2]+f[o+6], f[o+3]+f[o+7]
			f[o+4], f[o+5] = f[o]-s1r, f[o+1]-s1i
			f[o], f[o+1] = f[o]+s1r, f[o+1]+s1i
			s1r, s1i = f[o+2]-f[o+6], f[o+3]-f[o+7]
			f[o+2], f[o+3] = s0r+s1i, s0i-s1r
			f[o+6], f[o+7] = s0r-s1i, s0i+s1r
		}
		return
	}
	m2, m3 := 2*m, 3*m
	for i := range n {
		base := i * mm
		t1, t2, t3 := 0, 0, 0
		for j := range m {
			p0 := 2 * (base + j)
			p1, p2, p3 := p0+2*m, p0+2*m2, p0+2*m3
			w1, w2, w3 := tw[t1], tw[t2], tw[t3]
			s0r := f[p1]*w1.r - f[p1+1]*w1.i
			s0i := f[p1]*w1.i + f[p1+1]*w1.r
			s1r := f[p2]*w2.r - f[p2+1]*w2.i
			s1i := f[p2]*w2.i + f[p2+1]*w2.r
			s2r := f[p3]*w3.r - f[p3+1]*w3.i
			s2i := f[p3]*w3.i + f[p3+1]*w3.r
			s5r, s5i := f[p0]-s1r, f[p0+1]-s1i
			f[p0], f[p0+1] = f[p0]+s1r, f[p0+1]+s1i
			s3r, s3i := s0r+s2r, s0i+s2i
			s4r, s4i := s0r-s2r, s0i-s2i
			f[p2], f[p2+1] = f[p0]-s3r, f[p0+1]-s3i
			t1 += fstride
			t2 += fstride * 2
			t3 += fstride * 3
			f[p0], f[p0+1] = f[p0]+s3r, f[p0+1]+s3i
			f[p1], f[p1+1] = s5r+s4i, s5i-s4r
			f[p3], f[p3+1] = s5r-s4i, s5i+s4r
		}
	}
}

func fftBfly3(f []float32, fstride int, tw []kissCpx, m, n, mm int) {
	m2 := 2 * m
	epi3 := tw[fstride*m]
	for i := range n {
		base := i * mm
		t1, t2 := 0, 0
		for k := range m {
			p0 := 2 * (base + k)
			p1, p2 := p0+2*m, p0+2*m2
			w1, w2 := tw[t1], tw[t2]
			s1r := f[p1]*w1.r - f[p1+1]*w1.i
			s1i := f[p1]*w1.i + f[p1+1]*w1.r
			s2r := f[p2]*w2.r - f[p2+1]*w2.i
			s2i := f[p2]*w2.i + f[p2+1]*w2.r
			s3r, s3i := s1r+s2r, s1i+s2i
			s0r, s0i := s1r-s2r, s1i-s2i
			t1 += fstride
			t2 += fstride * 2
			f[p1] = f[p0] - s3r*.5
			f[p1+1] = f[p0+1] - s3i*.5
			s0r *= epi3.i
			s0i *= epi3.i
			f[p0], f[p0+1] = f[p0]+s3r, f[p0+1]+s3i
			f[p2] = f[p1] + s0i
			f[p2+1] = f[p1+1] - s0r
			f[p1] += -s0i
			f[p1+1] += s0r
		}
	}
}

func fftBfly5(f []float32, fstride int, tw []kissCpx, m, n, mm int) {
	ya := tw[fstride*m]
	yb := tw[fstride*2*m]
	for i := range n {
		base := i * mm
		for u := range m {
			p0 := 2 * (base + u)
			p1, p2, p3, p4 := p0+2*m, p0+4*m, p0+6*m, p0+8*m
			s0r, s0i := f[p0], f[p0+1]
			w1, w2, w3, w4 := tw[u*fstride], tw[2*u*fstride], tw[3*u*fstride], tw[4*u*fstride]
			s1r := f[p1]*w1.r - f[p1+1]*w1.i
			s1i := f[p1]*w1.i + f[p1+1]*w1.r
			s2r := f[p2]*w2.r - f[p2+1]*w2.i
			s2i := f[p2]*w2.i + f[p2+1]*w2.r
			s3r := f[p3]*w3.r - f[p3+1]*w3.i
			s3i := f[p3]*w3.i + f[p3+1]*w3.r
			s4r := f[p4]*w4.r - f[p4+1]*w4.i
			s4i := f[p4]*w4.i + f[p4+1]*w4.r
			s7r, s7i := s1r+s4r, s1i+s4i
			s10r, s10i := s1r-s4r, s1i-s4i
			s8r, s8i := s2r+s3r, s2i+s3i
			s9r, s9i := s2r-s3r, s2i-s3i
			f[p0] += s7r + s8r
			f[p0+1] += s7i + s8i
			s5r := s0r + (s7r*ya.r + s8r*yb.r)
			s5i := s0i + (s7i*ya.r + s8i*yb.r)
			s6r := s10i*ya.i + s9i*yb.i
			s6i := -(s10r*ya.i + s9r*yb.i)
			f[p1], f[p1+1] = s5r-s6r, s5i-s6i
			f[p4], f[p4+1] = s5r+s6r, s5i+s6i
			s11r := s0r + (s7r*yb.r + s8r*ya.r)
			s11i := s0i + (s7i*yb.r + s8i*ya.r)
			s12r := s9i*ya.i - s10i*yb.i
			s12i := s10r*yb.i - s9r*ya.i
			f[p2], f[p2+1] = s11r+s12r, s11i+s12i
			f[p3], f[p3+1] = s11r-s12r, s11i-s12i
		}
	}
}

// fft is opus_fft_impl: the FFT of the nfft complex values of f, in place, the input in bit-reversed order.
func (st *fftState) fft(f []float32) {
	shift := max(st.shift, 0)
	var fstride [maxFactors]int
	fstride[0] = 1
	l := 0
	var m int
	for {
		p := int(st.factors[2*l])
		m = int(st.factors[2*l+1])
		fstride[l+1] = fstride[l] * p
		l++
		if m == 1 {
			break
		}
	}
	m = int(st.factors[2*l-1])
	tw := fftTwiddles480[:]
	for i := l - 1; i >= 0; i-- {
		m2 := 1
		if i != 0 {
			m2 = int(st.factors[2*i-1])
		}
		switch st.factors[2*i] {
		case 2:
			fftBfly2(f, m, fstride[i])
		case 4:
			fftBfly4(f, fstride[i]<<shift, tw, m, fstride[i], m2)
		case 3:
			fftBfly3(f, fstride[i]<<shift, tw, m, fstride[i], m2)
		case 5:
			fftBfly5(f, fstride[i]<<shift, tw, m, fstride[i], m2)
		}
		m = m2
	}
}

// mdctN is the size of the largest MDCT of the 48 kHz mode (mode48000_960_120's mdct.n).
const mdctN = 1920

// mdctBackward is clt_mdct_backward_c: the inverse MDCT of the coefficients in[0], in[stride], ... into out, windowed with window
// over overlap samples at both ends. shift halves the size of the transform (0 to 3).
func mdctBackward(in []float32, out []float32, window []float32, overlap, shift, stride int) {
	n := mdctN
	trig := mdctTwiddles960[:]
	for range shift {
		n >>= 1
		trig = trig[n:]
	}
	n2 := n >> 1
	n4 := n >> 2
	st := &fftStates[shift]
	// Pre-rotate, stored in bit-reversed order.
	yp := out[overlap>>1:]
	xp1, xp2 := 0, stride*(n2-1)
	for i := range n4 {
		rev := int(st.bitrev[i])
		x1, x2 := in[xp1], in[xp2]
		yr := x2*trig[i] + x1*trig[n4+i]
		yi := x1*trig[i] - x2*trig[n4+i]
		yp[2*rev+1] = yr
		yp[2*rev] = yi
		xp1 += 2 * stride
		xp2 -= 2 * stride
	}
	st.fft(yp)
	// Post-rotate and de-shuffle from both ends at once, in place.
	p0, p1 := 0, n2-2
	for i := range (n4 + 1) >> 1 {
		re, im := yp[p0+1], yp[p0]
		t0, t1 := trig[i], trig[n4+i]
		yr := re*t0 + im*t1
		yi := re*t1 - im*t0
		re, im = yp[p1+1], yp[p1]
		yp[p0] = yr
		yp[p1+1] = yi
		t0, t1 = trig[n4-i-1], trig[n2-i-1]
		yr = re*t0 + im*t1
		yi = re*t1 - im*t0
		yp[p1] = yr
		yp[p0+1] = yi
		p0 += 2
		p1 -= 2
	}
	// Mirror on both sides for the TDAC.
	x1i, y1i := overlap-1, 0
	w1, w2 := 0, overlap-1
	for range overlap / 2 {
		x1, x2 := out[x1i], out[y1i]
		out[y1i] = x2*window[w2] - x1*window[w1]
		out[x1i] = x2*window[w1] + x1*window[w2]
		y1i++
		x1i--
		w1++
		w2--
	}
}
