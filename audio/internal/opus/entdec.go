// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the range decoder of celt/entdec.c, celt/entcode.c,
// celt/entcode.h and celt/mfrngcod.h (RFC 6716 §4.1). Changed: translated to Go, the buffer a slice, the division by small numbers
// left to Go (celt_udiv's table is an optimization that gives the same quotients).

// Package opus decodes Opus packets (RFC 6716, with the updates of RFC 8251): the CELT layer, and from step 82.2 the SILK layer and
// the hybrid mode. It is a port of the floating-point decoder of libopus; the encoder is not here. It is plain Go, with no OS tags.
package opus

import "math/bits"

// The constants of the range coder (mfrngcod.h).
const (
	ecSymBits   = 8
	ecCodeBits  = 32
	ecSymMax    = (1 << ecSymBits) - 1
	ecCodeTop   = uint32(1) << (ecCodeBits - 1)
	ecCodeBot   = ecCodeTop >> ecSymBits
	ecCodeExtra = (ecCodeBits-2)%ecSymBits + 1
	ecWindowSz  = 32
	ecUintBits  = 8
	// bitRes is the resolution of ecTellFrac: 1/8 bit.
	bitRes = 3
)

// ilog is EC_ILOG: the number of bits of x, 0 for 0.
func ilog(x uint32) int { return bits.Len32(x) }

// rangeDecoder is ec_dec.
type rangeDecoder struct {
	buf        []byte
	storage    uint32
	endOffs    uint32
	endWindow  uint32
	nendBits   int
	nbitsTotal int
	offs       uint32
	rng        uint32
	val        uint32
	ext        uint32
	rem        int
	err        bool
}

func (d *rangeDecoder) readByte() int {
	if d.offs < d.storage {
		b := d.buf[d.offs]
		d.offs++
		return int(b)
	}
	return 0
}

func (d *rangeDecoder) readByteFromEnd() int {
	if d.endOffs < d.storage {
		d.endOffs++
		return int(d.buf[d.storage-d.endOffs])
	}
	return 0
}

func (d *rangeDecoder) normalize() {
	for d.rng <= ecCodeBot {
		d.nbitsTotal += ecSymBits
		d.rng <<= ecSymBits
		sym := d.rem
		d.rem = d.readByte()
		sym = (sym<<ecSymBits | d.rem) >> (ecSymBits - ecCodeExtra)
		d.val = ((d.val << ecSymBits) + (ecSymMax &^ uint32(sym))) & (ecCodeTop - 1)
	}
}

// init is ec_dec_init over buf.
func (d *rangeDecoder) init(buf []byte) {
	*d = rangeDecoder{buf: buf, storage: uint32(len(buf))}
	d.nbitsTotal = ecCodeBits + 1 - ((ecCodeBits-ecCodeExtra)/ecSymBits)*ecSymBits
	d.rng = 1 << ecCodeExtra
	d.rem = d.readByte()
	d.val = d.rng - 1 - uint32(d.rem>>(ecSymBits-ecCodeExtra))
	d.normalize()
}

// decode is ec_decode.
func (d *rangeDecoder) decode(ft uint32) uint32 {
	d.ext = d.rng / ft
	s := d.val / d.ext
	return ft - min(s+1, ft)
}

// decodeBin is ec_decode_bin.
func (d *rangeDecoder) decodeBin(nbits uint) uint32 {
	d.ext = d.rng >> nbits
	s := d.val / d.ext
	return (1 << nbits) - min(s+1, 1<<nbits)
}

// update is ec_dec_update.
func (d *rangeDecoder) update(fl, fh, ft uint32) {
	s := d.ext * (ft - fh)
	d.val -= s
	if fl > 0 {
		d.rng = d.ext * (fh - fl)
	} else {
		d.rng -= s
	}
	d.normalize()
}

// bitLogp is ec_dec_bit_logp: a bit whose probability of being 1 is 1/2^logp.
func (d *rangeDecoder) bitLogp(logp uint) bool {
	r := d.rng
	v := d.val
	s := r >> logp
	ret := v < s
	if !ret {
		d.val = v - s
		d.rng = r - s
	} else {
		d.rng = s
	}
	d.normalize()
	return ret
}

// icdf is ec_dec_icdf: a symbol of an inverse cumulative table of 2^ftb.
func (d *rangeDecoder) icdf(icdf []uint8, ftb uint) int {
	s := d.rng
	v := d.val
	r := s >> ftb
	ret := -1
	var t uint32
	for {
		t = s
		ret++
		s = r * uint32(icdf[ret])
		if v >= s {
			break
		}
	}
	d.val = v - s
	d.rng = t - s
	d.normalize()
	return ret
}

// uint is ec_dec_uint: a value in [0, ft).
func (d *rangeDecoder) uint(ft uint32) uint32 {
	ft--
	ftb := ilog(ft)
	if ftb > ecUintBits {
		ftb -= ecUintBits
		f := (ft >> uint(ftb)) + 1
		s := d.decode(f)
		d.update(s, s+1, f)
		t := s<<uint(ftb) | d.bits(uint(ftb))
		if t <= ft {
			return t
		}
		d.err = true
		return ft
	}
	ft++
	s := d.decode(ft)
	d.update(s, s+1, ft)
	return s
}

// bits is ec_dec_bits: raw bits from the end of the buffer.
func (d *rangeDecoder) bits(n uint) uint32 {
	window := d.endWindow
	available := d.nendBits
	if uint(available) < n {
		for {
			window |= uint32(d.readByteFromEnd()) << uint(available)
			available += ecSymBits
			if available > ecWindowSz-ecSymBits {
				break
			}
		}
	}
	ret := window & ((uint32(1) << n) - 1)
	window >>= n
	available -= int(n)
	d.endWindow = window
	d.nendBits = available
	d.nbitsTotal += int(n)
	return ret
}

// tell is ec_tell: the bits used so far, rounded up.
func (d *rangeDecoder) tell() int { return d.nbitsTotal - ilog(d.rng) }

var tellFracCorrection = [8]uint32{35733, 38967, 42495, 46340, 50535, 55109, 60097, 65535}

// tellFrac is ec_tell_frac: the bits used so far in 1/8 bits.
func (d *rangeDecoder) tellFrac() uint32 {
	nbits := uint32(d.nbitsTotal) << bitRes
	l := ilog(d.rng)
	r := d.rng >> uint(l-16)
	b := (r >> 12) - 8
	if r > tellFracCorrection[b] {
		b++
	}
	return nbits - (uint32(l<<3) + b)
}
