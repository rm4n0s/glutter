// Code ported from stb_vorbis.c of stb (public domain or MIT, third_party/stb/LICENSE): the inverse MDCT (inverse_mdct and
// its imdct_step3_* loops and iter_54). Changed: translated to Go, with the pointers that stb moves backwards turned into
// indices of the buffers.

package ogg

// step3Iter0Loop is imdct_step3_iter0_loop: e is the buffer, i0 the index of ee0, kOff the offset of ee2 from it.
func step3Iter0Loop(n int, e []float32, i0, kOff int, a []float32) {
	e0, e2 := i0, i0+kOff
	ai := 0
	for i := n >> 2; i > 0; i-- {
		for q := 0; q < 8; q += 2 {
			k0020 := e[e0-q] - e[e2-q]
			k0121 := e[e0-q-1] - e[e2-q-1]
			e[e0-q] += e[e2-q]
			e[e0-q-1] += e[e2-q-1]
			e[e2-q] = k0020*a[ai] - k0121*a[ai+1]
			e[e2-q-1] = k0121*a[ai] + k0020*a[ai+1]
			ai += 8
		}
		e0 -= 8
		e2 -= 8
	}
}

// step3InnerRLoop is imdct_step3_inner_r_loop.
func step3InnerRLoop(lim int, e []float32, d0, kOff int, a []float32, k1 int) {
	e0, e2 := d0, d0+kOff
	ai := 0
	for i := lim >> 2; i > 0; i-- {
		for q := 0; q < 8; q += 2 {
			k0020 := e[e0-q] - e[e2-q]
			k0121 := e[e0-q-1] - e[e2-q-1]
			e[e0-q] += e[e2-q]
			e[e0-q-1] += e[e2-q-1]
			e[e2-q] = k0020*a[ai] - k0121*a[ai+1]
			e[e2-q-1] = k0121*a[ai] + k0020*a[ai+1]
			ai += k1
		}
		e0 -= 8
		e2 -= 8
	}
}

// step3InnerSLoop is imdct_step3_inner_s_loop.
func step3InnerSLoop(n int, e []float32, i0, kOff int, a []float32, aOff, k0 int) {
	A0, A1 := a[0], a[1]
	A2, A3 := a[aOff], a[aOff+1]
	A4, A5 := a[aOff*2], a[aOff*2+1]
	A6, A7 := a[aOff*3], a[aOff*3+1]
	e0, e2 := i0, i0+kOff
	for i := n; i > 0; i-- {
		k00 := e[e0] - e[e2]
		k11 := e[e0-1] - e[e2-1]
		e[e0] = e[e0] + e[e2]
		e[e0-1] = e[e0-1] + e[e2-1]
		e[e2] = k00*A0 - k11*A1
		e[e2-1] = k11*A0 + k00*A1

		k00 = e[e0-2] - e[e2-2]
		k11 = e[e0-3] - e[e2-3]
		e[e0-2] = e[e0-2] + e[e2-2]
		e[e0-3] = e[e0-3] + e[e2-3]
		e[e2-2] = k00*A2 - k11*A3
		e[e2-3] = k11*A2 + k00*A3

		k00 = e[e0-4] - e[e2-4]
		k11 = e[e0-5] - e[e2-5]
		e[e0-4] = e[e0-4] + e[e2-4]
		e[e0-5] = e[e0-5] + e[e2-5]
		e[e2-4] = k00*A4 - k11*A5
		e[e2-5] = k11*A4 + k00*A5

		k00 = e[e0-6] - e[e2-6]
		k11 = e[e0-7] - e[e2-7]
		e[e0-6] = e[e0-6] + e[e2-6]
		e[e0-7] = e[e0-7] + e[e2-7]
		e[e2-6] = k00*A6 - k11*A7
		e[e2-7] = k11*A6 + k00*A7

		e0 -= k0
		e2 -= k0
	}
}

// iter54 is iter_54 at index z of e.
func iter54(e []float32, z int) {
	k00 := e[z] - e[z-4]
	y0 := e[z] + e[z-4]
	y2 := e[z-2] + e[z-6]
	k22 := e[z-2] - e[z-6]

	e[z] = y0 + y2
	e[z-2] = y0 - y2

	k33 := e[z-3] - e[z-7]

	e[z-4] = k00 + k33
	e[z-6] = k00 - k33

	k11 := e[z-1] - e[z-5]
	y1 := e[z-1] + e[z-5]
	y3 := e[z-3] + e[z-7]

	e[z-1] = y1 + y3
	e[z-3] = y1 - y3
	e[z-5] = k11 - k22
	e[z-7] = k11 + k22
}

// step3InnerSLoopLd654 is imdct_step3_inner_s_loop_ld654.
func step3InnerSLoopLd654(n int, e []float32, i0 int, a []float32, baseN int) {
	aOff := baseN >> 3
	A2 := a[aOff]
	z := i0
	base := z - 16*n
	for z > base {
		k00 := e[z] - e[z-8]
		k11 := e[z-1] - e[z-9]
		l00 := e[z-2] - e[z-10]
		l11 := e[z-3] - e[z-11]
		e[z] = e[z] + e[z-8]
		e[z-1] = e[z-1] + e[z-9]
		e[z-2] = e[z-2] + e[z-10]
		e[z-3] = e[z-3] + e[z-11]
		e[z-8] = k00
		e[z-9] = k11
		e[z-10] = (l00 + l11) * A2
		e[z-11] = (l11 - l00) * A2

		k00 = e[z-4] - e[z-12]
		k11 = e[z-5] - e[z-13]
		l00 = e[z-6] - e[z-14]
		l11 = e[z-7] - e[z-15]
		e[z-4] = e[z-4] + e[z-12]
		e[z-5] = e[z-5] + e[z-13]
		e[z-6] = e[z-6] + e[z-14]
		e[z-7] = e[z-7] + e[z-15]
		e[z-12] = k11
		e[z-13] = -k00
		e[z-14] = (l11 - l00) * A2
		e[z-15] = (l00 + l11) * -A2

		iter54(e, z)
		iter54(e, z-8)
		z -= 16
	}
}

// inverseMDCT turns the n/2 coefficients at the start of buffer into n samples (inverse_mdct).
func (v *vorbis) inverseMDCT(buffer []float32, n, blocktype int) {
	n2, n4, n8 := n>>1, n>>2, n>>3
	buf2 := v.buf2[:n2]
	A := v.a[blocktype]

	// IMDCT algorithm from "The use of multirate filter banks for coding of high quality digital audio": steps 1 and 2.
	{
		d := n2 - 2
		aa := 0
		e := 0
		for e != n2 {
			buf2[d+1] = buffer[e]*A[aa] - buffer[e+2]*A[aa+1]
			buf2[d] = buffer[e]*A[aa+1] + buffer[e+2]*A[aa]
			d -= 2
			aa += 2
			e += 4
		}
		e = n2 - 3
		for d >= 0 {
			buf2[d+1] = -buffer[e+2]*A[aa] - -buffer[e]*A[aa+1]
			buf2[d] = -buffer[e+2]*A[aa+1] + -buffer[e]*A[aa]
			d -= 2
			aa += 2
			e -= 4
		}
	}

	u := buffer
	vv := buf2
	{
		aa := n2 - 8
		e0, e1 := n4, 0
		d0, d1 := n4, 0
		for aa >= 0 {
			v4120 := vv[e0+1] - vv[e1+1]
			v4020 := vv[e0] - vv[e1]
			u[d0+1] = vv[e0+1] + vv[e1+1]
			u[d0] = vv[e0] + vv[e1]
			u[d1+1] = v4120*A[aa+4] - v4020*A[aa+5]
			u[d1] = v4020*A[aa+4] + v4120*A[aa+5]

			v4120 = vv[e0+3] - vv[e1+3]
			v4020 = vv[e0+2] - vv[e1+2]
			u[d0+3] = vv[e0+3] + vv[e1+3]
			u[d0+2] = vv[e0+2] + vv[e1+2]
			u[d1+3] = v4120*A[aa] - v4020*A[aa+1]
			u[d1+2] = v4020*A[aa] + v4120*A[aa+1]

			aa -= 8
			d0 += 4
			d1 += 4
			e0 += 4
			e1 += 4
		}
	}

	ld := ilog(n) - 1

	// Step 3.
	step3Iter0Loop(n>>4, u, n2-1-n4*0, -(n >> 3), A)
	step3Iter0Loop(n>>4, u, n2-1-n4*1, -(n >> 3), A)

	step3InnerRLoop(n>>5, u, n2-1-n8*0, -(n >> 4), A, 16)
	step3InnerRLoop(n>>5, u, n2-1-n8*1, -(n >> 4), A, 16)
	step3InnerRLoop(n>>5, u, n2-1-n8*2, -(n >> 4), A, 16)
	step3InnerRLoop(n>>5, u, n2-1-n8*3, -(n >> 4), A, 16)

	l := 2
	for ; l < (ld-3)>>1; l++ {
		k0 := n >> uint(l+2)
		k02 := k0 >> 1
		lim := 1 << uint(l+1)
		for i := 0; i < lim; i++ {
			step3InnerRLoop(n>>uint(l+4), u, n2-1-k0*i, -k02, A, 1<<uint(l+3))
		}
	}
	for ; l < ld-6; l++ {
		k0 := n >> uint(l+2)
		k1 := 1 << uint(l+3)
		k02 := k0 >> 1
		rlim := n >> uint(l+6)
		lim := 1 << uint(l+1)
		a0 := 0
		i0 := n2 - 1
		for r := rlim; r > 0; r-- {
			step3InnerSLoop(lim, u, i0, -k02, A[a0:], k1, k0)
			a0 += k1 * 4
			i0 -= 8
		}
	}
	step3InnerSLoopLd654(n>>5, u, n2-1, A, n)

	// Step 4, 5 and 6: the bit reversal.
	{
		bitrev := v.bitRev[blocktype]
		d0, d1 := n4-4, n2-4
		bi := 0
		for d0 >= 0 {
			k4 := int(bitrev[bi])
			vv[d1+3] = u[k4+0]
			vv[d1+2] = u[k4+1]
			vv[d0+3] = u[k4+2]
			vv[d0+2] = u[k4+3]

			k4 = int(bitrev[bi+1])
			vv[d1+1] = u[k4+0]
			vv[d1+0] = u[k4+1]
			vv[d0+1] = u[k4+2]
			vv[d0+0] = u[k4+3]

			d0 -= 4
			d1 -= 4
			bi += 2
		}
	}

	// Step 7.
	{
		C := v.c[blocktype]
		ci := 0
		d, e := 0, n2-4
		for d < e {
			a02 := vv[d] - vv[e+2]
			a11 := vv[d+1] + vv[e+3]

			b0 := C[ci+1]*a02 + C[ci]*a11
			b1 := C[ci+1]*a11 - C[ci]*a02

			b2 := vv[d] + vv[e+2]
			b3 := vv[d+1] - vv[e+3]

			vv[d] = b2 + b0
			vv[d+1] = b3 + b1
			vv[e+2] = b2 - b0
			vv[e+3] = b1 - b3

			a02 = vv[d+2] - vv[e]
			a11 = vv[d+3] + vv[e+1]

			b0 = C[ci+3]*a02 + C[ci+2]*a11
			b1 = C[ci+3]*a11 - C[ci+2]*a02

			b2 = vv[d+2] + vv[e]
			b3 = vv[d+3] - vv[e+1]

			vv[d+2] = b2 + b0
			vv[d+3] = b3 + b1
			vv[e] = b2 - b0
			vv[e+1] = b1 - b3

			ci += 4
			d += 4
			e -= 4
		}
	}

	// Step 8 and the decoding of the output.
	{
		B := v.b[blocktype]
		bi := n2 - 8
		e := n2 - 8
		d0, d1, d2, d3 := 0, n2-4, n2, n-4
		for e >= 0 {
			p3 := buf2[e+6]*B[bi+7] - buf2[e+7]*B[bi+6]
			p2 := -buf2[e+6]*B[bi+6] - buf2[e+7]*B[bi+7]

			buffer[d0+0] = p3
			buffer[d1+3] = -p3
			buffer[d2+0] = p2
			buffer[d3+3] = p2

			p1 := buf2[e+4]*B[bi+5] - buf2[e+5]*B[bi+4]
			p0 := -buf2[e+4]*B[bi+4] - buf2[e+5]*B[bi+5]

			buffer[d0+1] = p1
			buffer[d1+2] = -p1
			buffer[d2+1] = p0
			buffer[d3+2] = p0

			p3 = buf2[e+2]*B[bi+3] - buf2[e+3]*B[bi+2]
			p2 = -buf2[e+2]*B[bi+2] - buf2[e+3]*B[bi+3]

			buffer[d0+2] = p3
			buffer[d1+1] = -p3
			buffer[d2+2] = p2
			buffer[d3+1] = p2

			p1 = buf2[e+0]*B[bi+1] - buf2[e+1]*B[bi+0]
			p0 = -buf2[e+0]*B[bi+0] - buf2[e+1]*B[bi+1]

			buffer[d0+3] = p1
			buffer[d1+0] = -p1
			buffer[d2+3] = p0
			buffer[d3+0] = p0

			bi -= 8
			e -= 8
			d0 += 4
			d2 += 4
			d1 -= 4
			d3 -= 4
		}
	}
}
