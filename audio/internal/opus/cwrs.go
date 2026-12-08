// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): celt/cwrs.c, the decoding of a PVQ codeword into the
// pulses of a band (RFC 6716 §4.3.4.2). Changed: translated to Go; the table CELT_PVQ_U_DATA is computed from its recurrence
// (U(N,K) = U(N-1,K) + U(N,K-1) + U(N-1,K-1)) instead of copied, with the same values wherever the decoder reads it.

package opus

// pvqRows and pvqCols bound the table: rows up to 14 (the smaller of N and K) and columns up to 176 (the larger), the largest band
// that splitting a band of a standard Opus mode makes.
const (
	pvqRows = 15
	pvqCols = 178
)

// pvqU is CELT_PVQ_U_ROW: pvqU[min(n,k)][max(n,k)] = U(n,k), saturated at the largest uint32 where the true value does not fit
// (the decoder never reads those).
var pvqU = func() (t [pvqRows][pvqCols]uint32) {
	var u [pvqRows][pvqCols]uint64
	for n := range pvqRows {
		for k := range pvqCols {
			switch {
			case n == 0 && k == 0:
				u[n][k] = 1
			case n == 0:
				u[n][k] = 0
			case k == 0:
				u[n][k] = 0
			default:
				// The table's U(0,0) is 1 and U(0,k) and U(n,0) are 0 otherwise; the recurrence keeps U symmetric.
				u[n][k] = sat(u[n-1][k] + u[n][k-1] + u[n-1][k-1])
			}
		}
	}
	for i := range pvqRows {
		for j := range pvqCols {
			v := u[i][j]
			if v > 0xFFFFFFFF {
				v = 0xFFFFFFFF
			}
			t[i][j] = uint32(v)
		}
	}
	return t
}()

// sat keeps a value of the recurrence from overflowing uint64 in the corner of the table that the decoder never reads.
func sat(v uint64) uint64 { return min(v, 1<<62) }

// pvqUAt is CELT_PVQ_U(n, k).
func pvqUAt(n, k int) uint32 { return pvqU[min(n, k)][max(n, k)] }

// pvqV is CELT_PVQ_V(n, k): the number of codewords of k pulses in n dimensions.
func pvqV(n, k int) uint32 { return pvqUAt(n, k) + pvqUAt(n, k+1) }

// cwrsi turns the index i into the pulses of y (n of them, k pulses in all) and returns their energy.
func cwrsi(n, k int, i uint32, y []int) float32 {
	var yy float32
	yi := 0
	for n > 2 {
		var p, q uint32
		var s int
		if k >= n {
			row := &pvqU[n]
			p = row[k+1]
			if i >= p {
				s = -1
				i -= p
			}
			k0 := k
			q = row[n]
			if q > i {
				k = n
				for {
					k--
					p = pvqU[k][n]
					if p <= i {
						break
					}
				}
			} else {
				for p = row[k]; p > i; p = row[k] {
					k--
				}
			}
			i -= p
			val := (k0 - k + s) ^ s
			y[yi] = val
			yi++
			yy += float32(val * val)
		} else {
			p = pvqU[k][n]
			q = pvqU[k+1][n]
			if p <= i && i < q {
				i -= p
				y[yi] = 0
				yi++
			} else {
				if i >= q {
					s = -1
					i -= q
				}
				k0 := k
				for {
					k--
					p = pvqU[k][n]
					if p <= i {
						break
					}
				}
				i -= p
				val := (k0 - k + s) ^ s
				y[yi] = val
				yi++
				yy += float32(val * val)
			}
		}
		n--
	}
	// n == 2
	p := uint32(2*k + 1)
	s := 0
	if i >= p {
		s = -1
		i -= p
	}
	k0 := k
	k = int((i + 1) >> 1)
	if k != 0 {
		i -= uint32(2*k - 1)
	}
	val := (k0 - k + s) ^ s
	y[yi] = val
	yi++
	yy += float32(val * val)
	// n == 1
	s = -int(i)
	val = (k + s) ^ s
	y[yi] = val
	yy += float32(val * val)
	return yy
}

// decodePulses is decode_pulses: k pulses in n dimensions from the range decoder.
func (d *rangeDecoder) decodePulses(y []int, n, k int) float32 {
	return cwrsi(n, k, d.uint(pvqV(n, k)), y)
}
