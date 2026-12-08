// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): celt/laplace.c, the decoder of the Laplace-like
// distribution of the coarse energy (RFC 6716 §4.3.2.1). Changed: translated to Go.

package opus

const (
	laplaceLogMinP = 0
	laplaceMinP    = 1 << laplaceLogMinP
	laplaceNMin    = 16
)

// laplaceFreq1 is ec_laplace_get_freq1.
func laplaceFreq1(fs0 uint32, decay int) uint32 {
	ft := 32768 - laplaceMinP*(2*laplaceNMin) - fs0
	return uint32(int32(ft) * int32(16384-decay) >> 15)
}

// laplace is ec_laplace_decode.
func (d *rangeDecoder) laplace(fs uint32, decay int) int {
	val := 0
	fm := d.decodeBin(15)
	fl := uint32(0)
	if fm >= fs {
		val++
		fl = fs
		fs = laplaceFreq1(fs, decay) + laplaceMinP
		for fs > laplaceMinP && fm >= fl+2*fs {
			fs *= 2
			fl += fs
			fs = uint32(int32(fs-2*laplaceMinP) * int32(decay) >> 15)
			fs += laplaceMinP
			val++
		}
		if fs <= laplaceMinP {
			di := (fm - fl) >> (laplaceLogMinP + 1)
			val += int(di)
			fl += 2 * di * laplaceMinP
		}
		if fm < fl+fs {
			val = -val
		} else {
			fl += fs
		}
	}
	d.update(fl, min(fl+fs, 32768), 32768)
	return val
}
