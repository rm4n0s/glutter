// Code ported from stb_vorbis.c of stb (public domain or MIT, third_party/stb/LICENSE): the decoding of an audio packet
// (codebook_decode*, draw_line, decode_residue, do_floor, vorbis_decode_initial, vorbis_decode_packet_rest without its
// positions, vorbis_finish_frame). Changed: translated to Go; a packet that names a codebook, a floor point or a sample past
// the end of its tables is cut short there instead of read out of bounds; a sparse codebook of lookup type 2 takes its
// values by symbol (stb takes them by the index of the sorted codewords, which is another order); residue type 0 decodes every
// partition (stb adds only the first: see residueDecode).

package ogg

func (v *vorbis) decodeScalarRaw(c *codebook) int {
	b := &v.br
	b.prepHuffman()
	if c.codewords == nil && c.sortedCodewords == nil {
		return -1
	}
	useBinary := c.codewords == nil
	if c.entries > 8 {
		useBinary = c.sortedCodewords != nil
	}
	if useBinary {
		code := bitReverse(b.acc)
		x, n := 0, c.sortedEntries
		for n > 1 {
			m := x + n>>1
			if c.sortedCodewords[m] <= code {
				x = m
				n -= n >> 1
			} else {
				n >>= 1
			}
		}
		if !c.sparse {
			x = c.sortedValue(x)
			if x < 0 {
				b.validBits = 0
				return -1
			}
		}
		l := int(c.codewordLengths[x])
		if b.validBits >= l {
			b.acc >>= uint(l)
			b.validBits -= l
			return x
		}
		b.validBits = 0
		return -1
	}
	for i := 0; i < c.entries; i++ {
		l := c.codewordLengths[i]
		if l == noCode {
			continue
		}
		mask := uint32(2)<<(l-1) - 1
		if c.codewords[i] == b.acc&mask {
			if b.validBits >= int(l) {
				b.acc >>= l
				b.validBits -= int(l)
				return i
			}
			b.validBits = 0
			return -1
		}
	}
	b.validBits = 0
	return -1
}

// decodeRaw decodes a codeword: the symbol, or for a sparse codebook the index of its sorted codeword; -1 at the end of the
// packet (DECODE_RAW).
func (v *vorbis) decodeRaw(c *codebook) int {
	b := &v.br
	if b.validBits < fastHuffmanLength {
		b.prepHuffman()
	}
	x := int(c.fastHuffman[b.acc&fastHuffmanMask])
	if x >= 0 {
		cl := int(c.codewordLengths[x])
		b.acc >>= uint(cl)
		b.validBits -= cl
		if b.validBits < 0 {
			b.validBits = 0
			return -1
		}
		return x
	}
	return v.decodeScalarRaw(c)
}

// decode decodes the symbol of a codeword (DECODE).
func (v *vorbis) decode(c *codebook) int {
	x := v.decodeRaw(c)
	if c.sparse {
		x = c.sortedValue(x)
	}
	return x
}

// vectorBase is where the values of the vector of decoded value z start in c.multiplicands, or -1 when they are not there.
func (c *codebook) vectorBase(z int) int {
	if c.sparse && !c.expanded {
		// Lookup type 2 holds the values by symbol; a sparse codebook decodes the index of a sorted codeword.
		z = c.sortedValue(z)
	}
	base := z * c.dimensions
	if z < 0 || base+c.dimensions > len(c.multiplicands) {
		return -1
	}
	return base
}

func (v *vorbis) codebookDecodeStart(c *codebook) int {
	if c.lookupType == 0 {
		return -1
	}
	return v.decodeRaw(c)
}

func (v *vorbis) codebookDecode(c *codebook, output []float32, n int) bool {
	z := v.codebookDecodeStart(c)
	if z < 0 {
		return false
	}
	n = min(n, c.dimensions)
	base := c.vectorBase(z)
	if base < 0 {
		return false
	}
	if c.sequenceP {
		var last float32
		for i := 0; i < n; i++ {
			val := c.multiplicands[base+i] + last
			output[i] += val
			last = val + c.minimumValue
		}
	} else {
		for i := 0; i < n; i++ {
			output[i] += c.multiplicands[base+i]
		}
	}
	return true
}

func (v *vorbis) codebookDecodeStep(c *codebook, output []float32, n, step int) bool {
	z := v.codebookDecodeStart(c)
	if z < 0 {
		return false
	}
	n = min(n, c.dimensions)
	base := c.vectorBase(z)
	if base < 0 {
		return false
	}
	var last float32
	for i := 0; i < n; i++ {
		val := c.multiplicands[base+i] + last
		output[i*step] += val
		if c.sequenceP {
			last = val
		}
	}
	return true
}

// codebookDecodeDeinterleaveRepeat decodes vectors into the channels in turn, from channel cInter at sample pInter, for
// totalDecode values (residue type 2).
func (v *vorbis) codebookDecodeDeinterleaveRepeat(c *codebook, outputs [][]float32, ch int, cInter, pInter *int, n, totalDecode int) bool {
	ci, pi := *cInter, *pInter
	effective := c.dimensions
	if c.lookupType == 0 {
		return false
	}
	for totalDecode > 0 {
		var last float32
		z := v.decodeRaw(c)
		if z < 0 {
			return false
		}
		if ci+pi*ch+effective > n*ch {
			effective = n*ch - pi*ch - ci
		}
		base := c.vectorBase(z)
		if base < 0 || effective <= 0 {
			return false
		}
		for i := 0; i < effective; i++ {
			val := c.multiplicands[base+i] + last
			if outputs[ci] != nil {
				outputs[ci][pi] += val
			}
			if ci++; ci == ch {
				ci = 0
				pi++
			}
			if c.sequenceP {
				last = val
			}
		}
		totalDecode -= effective
	}
	*cInter, *pInter = ci, pi
	return true
}

func predictPoint(x, x0, x1, y0, y1 int) int {
	dy := y1 - y0
	adx := x1 - x0
	err := abs(dy) * (x - x0)
	off := err / adx
	if dy < 0 {
		return y0 - off
	}
	return y0 + off
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// drawLine multiplies output by the floor's line from (x0, y0) to (x1, y1), up to n (draw_line with LINE_OP a *= b).
func drawLine(output []float32, x0, y0, x1, y1, n int) {
	dy := y1 - y0
	adx := x1 - x0
	ady := abs(dy)
	x, y := x0, y0
	err := 0
	base := dy / adx
	sy := base + 1
	if dy < 0 {
		sy = base - 1
	}
	ady -= abs(base) * adx
	x1 = min(x1, n)
	if x < x1 {
		output[x] *= inverseDBTable[y&255]
		for x++; x < x1; x++ {
			err += ady
			if err >= adx {
				err -= adx
				y += sy
			} else {
				y += base
			}
			output[x] *= inverseDBTable[y&255]
		}
	}
}

func (v *vorbis) residueDecode(book *codebook, target []float32, offset, n int, rtype uint16) bool {
	if rtype == 0 {
		// Each vector of the partition goes to its samples at intervals of step (§8.6.3 of the specification).
		// Deviation: stb_vorbis gives n-offset-k as the length, which is less than 1 after the first partition, so that it
		// reads the codewords of the other partitions and adds nothing; the length here is the dimensions of the codebook,
		// as far as the buffer goes.
		step := n / book.dimensions
		for k := 0; k < step; k++ {
			at := offset + k
			if at >= len(target) || !v.codebookDecodeStep(book, target[at:], min(book.dimensions, (len(target)-at+step-1)/step), step) {
				return false
			}
		}
		return true
	}
	for k := 0; k < n; {
		if offset >= len(target) || !v.codebookDecode(book, target[offset:], min(n-k, len(target)-offset)) {
			return false
		}
		k += book.dimensions
		offset += book.dimensions
	}
	return true
}

// decodeResidue decodes residue rn into the buffers of ch channels, n samples each (decode_residue).
func (v *vorbis) decodeResidue(buffers [][]float32, ch, n, rn int, doNotDecode []bool) {
	r := &v.residues[rn]
	rtype := v.residueTypes[rn]
	classbook := &v.codebooks[r.classbook]
	classwords := classbook.dimensions
	actualSize := uint32(n)
	if rtype == 2 {
		actualSize = uint32(n * ch)
	}
	nRead := min(r.end, actualSize) - min(r.begin, actualSize)
	partRead := int(nRead / r.partSize)
	partClassdata := v.partClassdata[:]

	for i := 0; i < ch; i++ {
		if !doNotDecode[i] {
			clear(buffers[i][:n])
		}
	}

	if rtype == 2 && ch != 1 {
		j := 0
		for j < ch && doNotDecode[j] {
			j++
		}
		if j == ch {
			return
		}
		for pass := 0; pass < 8; pass++ {
			pcount, classSet := 0, 0
			for pcount < partRead {
				z0 := int(r.begin) + pcount*int(r.partSize)
				cInter, pInter := z0%ch, z0/ch
				if pass == 0 {
					q := v.decode(classbook)
					if q < 0 || q >= len(r.classdata) {
						return
					}
					partClassdata[0][classSet] = r.classdata[q]
				}
				for i := 0; i < classwords && pcount < partRead; i, pcount = i+1, pcount+1 {
					z := int(r.begin) + pcount*int(r.partSize)
					c := partClassdata[0][classSet][i]
					b := r.residueBooks[c][pass]
					if b >= 0 {
						if !v.codebookDecodeDeinterleaveRepeat(&v.codebooks[b], buffers, ch, &cInter, &pInter, n, int(r.partSize)) {
							return
						}
					} else {
						z += int(r.partSize)
						cInter, pInter = z%ch, z/ch
					}
				}
				classSet++
			}
		}
		return
	}

	for pass := 0; pass < 8; pass++ {
		pcount, classSet := 0, 0
		for pcount < partRead {
			if pass == 0 {
				for j := 0; j < ch; j++ {
					if doNotDecode[j] {
						continue
					}
					temp := v.decode(classbook)
					if temp < 0 || temp >= len(r.classdata) {
						return
					}
					partClassdata[j][classSet] = r.classdata[temp]
				}
			}
			for i := 0; i < classwords && pcount < partRead; i, pcount = i+1, pcount+1 {
				for j := 0; j < ch; j++ {
					if doNotDecode[j] {
						continue
					}
					c := partClassdata[j][classSet][i]
					b := r.residueBooks[c][pass]
					if b >= 0 {
						offset := int(r.begin) + pcount*int(r.partSize)
						if !v.residueDecode(&v.codebooks[b], buffers[j][:n], offset, int(r.partSize), rtype) {
							return
						}
					}
				}
			}
			classSet++
		}
	}
}

// doFloor multiplies target by the floor of channel i, whose points are finalY (do_floor with the floor deferred).
func (v *vorbis) doFloor(m *mapping, i, n int, target []float32, finalY []int16) bool {
	n2 := n >> 1
	s := m.chan_[i].mux
	floor := m.submapFloor[s]
	if v.floorTypes[floor] == 0 {
		return false
	}
	g := &v.floors[floor]
	lx, ly := 0, int(finalY[0])*int(g.floor1Multiplier)
	for q := 1; q < g.values; q++ {
		j := g.sortedOrder[q]
		if finalY[j] >= 0 {
			hy := int(finalY[j]) * int(g.floor1Multiplier)
			hx := int(g.xList[j])
			if lx != hx {
				drawLine(target, lx, ly, hx, hy, n2)
			}
			lx, ly = hx, hy
		}
	}
	for j := lx; j < n2; j++ {
		target[j] *= inverseDBTable[ly&255]
	}
	return true
}

// window is how an audio packet overlaps the next and the one before (the left and right of vorbis_decode_initial).
type window struct {
	mode                                     int
	leftStart, leftEnd, rightStart, rightEnd int
}

// decodeInitial reads the start of an audio packet: its mode and its window. ok is false for a packet that is not audio or
// that names no mode.
func (v *vorbis) decodeInitial(p []byte) (window, bool) {
	var w window
	b := &v.br
	b.reset(p)
	if b.getBits(1) != 0 {
		return w, false
	}
	i := int(b.getBits(ilog(len(v.modes) - 1)))
	if b.validBits < 0 || i >= len(v.modes) {
		return w, false
	}
	w.mode = i
	m := &v.modes[i]
	var n int
	prev, next := uint32(0), uint32(0)
	if m.blockflag != 0 {
		n = v.blocksize1
		prev = b.getBits(1)
		next = b.getBits(1)
	} else {
		n = v.blocksize0
	}
	windowCenter := n >> 1
	if m.blockflag != 0 && prev == 0 {
		w.leftStart = (n - v.blocksize0) >> 2
		w.leftEnd = (n + v.blocksize0) >> 2
	} else {
		w.leftStart = 0
		w.leftEnd = windowCenter
	}
	if m.blockflag != 0 && next == 0 {
		w.rightStart = (n*3 - v.blocksize0) >> 2
		w.rightEnd = (n*3 + v.blocksize0) >> 2
	} else {
		w.rightStart = windowCenter
		w.rightEnd = n
	}
	return w, true
}

// decodePacketRest decodes the rest of an audio packet into the channel buffers: the floors, the residues, the inverse
// coupling and the inverse MDCT (vorbis_decode_packet_rest without the positions, which the caller keeps).
func (v *vorbis) decodePacketRest(w window) {
	m := &v.modes[w.mode]
	n := v.blocksize[m.blockflag]
	mp := &v.mappings[m.mapping]
	n2 := n >> 1
	b := &v.br
	var zeroChannel, reallyZeroChannel [maxChannels]bool

	for i := 0; i < v.channels; i++ {
		s := mp.chan_[i].mux
		floor := mp.submapFloor[s]
		g := &v.floors[floor]
		if b.getBits(1) == 0 {
			zeroChannel[i] = true
			continue
		}
		rangeList := [4]int{256, 128, 86, 64}
		rng := rangeList[g.floor1Multiplier-1]
		offset := 2
		finalY := v.finalY[i]
		finalY[0] = int16(b.getBits(ilog(rng) - 1))
		finalY[1] = int16(b.getBits(ilog(rng) - 1))
		for j := 0; j < int(g.partitions); j++ {
			pclass := g.partitionClassList[j]
			cdim := int(g.classDimensions[pclass])
			cbits := g.classSubclasses[pclass]
			csub := 1<<cbits - 1
			cval := 0
			if cbits != 0 {
				cval = v.decode(&v.codebooks[g.classMasterbooks[pclass]])
			}
			for k := 0; k < cdim; k++ {
				book := g.subclassBooks[pclass][cval&csub]
				cval >>= cbits
				if book >= 0 {
					finalY[offset] = int16(v.decode(&v.codebooks[book]))
				} else {
					finalY[offset] = 0
				}
				offset++
			}
		}
		if b.validBits < 0 {
			// The packet ends in the floor: the channel is silent, as the specification says.
			zeroChannel[i] = true
			continue
		}
		var step2 [31*8 + 2]bool
		step2[0], step2[1] = true, true
		for j := 2; j < g.values; j++ {
			low := int(g.neighbors[j][0])
			high := int(g.neighbors[j][1])
			pred := predictPoint(int(g.xList[j]), int(g.xList[low]), int(g.xList[high]), int(finalY[low]), int(finalY[high]))
			val := int(finalY[j])
			highroom := rng - pred
			lowroom := pred
			room := lowroom * 2
			if highroom < lowroom {
				room = highroom * 2
			}
			if val != 0 {
				step2[low], step2[high], step2[j] = true, true, true
				switch {
				case val >= room && highroom > lowroom:
					finalY[j] = int16(val - lowroom + pred)
				case val >= room:
					finalY[j] = int16(pred - val + highroom - 1)
				case val&1 != 0:
					finalY[j] = int16(pred - (val+1)>>1)
				default:
					finalY[j] = int16(pred + val>>1)
				}
			} else {
				step2[j] = false
				finalY[j] = int16(pred)
			}
		}
		for j := 0; j < g.values; j++ {
			if !step2[j] {
				finalY[j] = -1
			}
		}
	}

	// A channel coupled with one that is not silent is decoded.
	reallyZeroChannel = zeroChannel
	for i := 0; i < int(mp.couplingSteps); i++ {
		mg, an := mp.chan_[i].magnitude, mp.chan_[i].angle
		if !zeroChannel[mg] || !zeroChannel[an] {
			zeroChannel[mg], zeroChannel[an] = false, false
		}
	}

	for i := 0; i < int(mp.submaps); i++ {
		var buffers [maxChannels][]float32
		var doNotDecode [maxChannels]bool
		ch := 0
		for j := 0; j < v.channels; j++ {
			if int(mp.chan_[j].mux) == i {
				if zeroChannel[j] {
					doNotDecode[ch] = true
					buffers[ch] = nil
				} else {
					buffers[ch] = v.channelBuffers[j]
				}
				ch++
			}
		}
		v.decodeResidue(buffers[:ch], ch, n2, int(mp.submapResidue[i]), doNotDecode[:ch])
	}

	// Inverse coupling.
	for i := int(mp.couplingSteps) - 1; i >= 0; i-- {
		m1 := v.channelBuffers[mp.chan_[i].magnitude]
		a1 := v.channelBuffers[mp.chan_[i].angle]
		for j := 0; j < n2; j++ {
			var a2, m2 float32
			if m1[j] > 0 {
				if a1[j] > 0 {
					m2, a2 = m1[j], m1[j]-a1[j]
				} else {
					a2, m2 = m1[j], m1[j]+a1[j]
				}
			} else {
				if a1[j] > 0 {
					m2, a2 = m1[j], m1[j]+a1[j]
				} else {
					a2, m2 = m1[j], m1[j]-a1[j]
				}
			}
			m1[j] = m2
			a1[j] = a2
		}
	}

	// The floors.
	for i := 0; i < v.channels; i++ {
		if reallyZeroChannel[i] {
			clear(v.channelBuffers[i][:n2])
		} else {
			v.doFloor(mp, i, n, v.channelBuffers[i], v.finalY[i])
		}
	}

	for i := 0; i < v.channels; i++ {
		v.inverseMDCT(v.channelBuffers[i], n, int(m.blockflag))
	}
}

// getWindow is the slope of the window of a block whose overlap is n samples.
func (v *vorbis) getWindow(n int) []float32 {
	switch n * 2 {
	case v.blocksize0:
		return v.window[0]
	case v.blocksize1:
		return v.window[1]
	}
	return nil
}

// finishFrame overlaps the packet just decoded with the one before, keeps its right part for the next, and returns how many
// samples it gives from left (vorbis_finish_frame).
func (v *vorbis) finishFrame(n, left, right int) int {
	if v.previousLength < 0 {
		return 0
	}
	if v.previousLength != 0 {
		pn := v.previousLength
		w := v.getWindow(pn)
		if w == nil {
			return 0
		}
		for i := 0; i < v.channels; i++ {
			cb, pw := v.channelBuffers[i][left:left+pn], v.previousWindow[i]
			for j := 0; j < pn; j++ {
				cb[j] = cb[j]*w[j] + pw[j]*w[pn-1-j]
			}
		}
	}
	prev := v.previousLength
	v.previousLength = n - right
	if v.previousLength <= 0 {
		v.previousLength = -1
	}
	for i := 0; i < v.channels; i++ {
		copy(v.previousWindow[i], v.channelBuffers[i][right:max(n, right)])
	}
	if prev == 0 {
		return 0
	}
	right = min(right, n)
	return right - left
}

// inverseDBTable is the table of the decibels of floor 1, from the specification (inverse_db_table).
var inverseDBTable = [256]float32{
	1.0649863e-07, 1.1341951e-07, 1.2079015e-07, 1.2863978e-07, 1.3699951e-07, 1.4590251e-07, 1.5538408e-07, 1.6548181e-07,
	1.7623575e-07, 1.8768855e-07, 1.9988561e-07, 2.1287530e-07, 2.2670913e-07, 2.4144197e-07, 2.5713223e-07, 2.7384213e-07,
	2.9163793e-07, 3.1059021e-07, 3.3077411e-07, 3.5226968e-07, 3.7516214e-07, 3.9954229e-07, 4.2550680e-07, 4.5315863e-07,
	4.8260743e-07, 5.1396998e-07, 5.4737065e-07, 5.8294187e-07, 6.2082472e-07, 6.6116941e-07, 7.0413592e-07, 7.4989464e-07,
	7.9862701e-07, 8.5052630e-07, 9.0579828e-07, 9.6466216e-07, 1.0273513e-06, 1.0941144e-06, 1.1652161e-06, 1.2409384e-06,
	1.3215816e-06, 1.4074654e-06, 1.4989305e-06, 1.5963394e-06, 1.7000785e-06, 1.8105592e-06, 1.9282195e-06, 2.0535261e-06,
	2.1869758e-06, 2.3290978e-06, 2.4804557e-06, 2.6416497e-06, 2.8133190e-06, 2.9961443e-06, 3.1908506e-06, 3.3982101e-06,
	3.6190449e-06, 3.8542308e-06, 4.1047004e-06, 4.3714470e-06, 4.6555282e-06, 4.9580707e-06, 5.2802740e-06, 5.6234160e-06,
	5.9888572e-06, 6.3780469e-06, 6.7925283e-06, 7.2339451e-06, 7.7040476e-06, 8.2047000e-06, 8.7378876e-06, 9.3057248e-06,
	9.9104632e-06, 1.0554501e-05, 1.1240392e-05, 1.1970856e-05, 1.2748789e-05, 1.3577278e-05, 1.4459606e-05, 1.5399272e-05,
	1.6400004e-05, 1.7465768e-05, 1.8600792e-05, 1.9809576e-05, 2.1096914e-05, 2.2467911e-05, 2.3928002e-05, 2.5482978e-05,
	2.7139006e-05, 2.8902651e-05, 3.0780908e-05, 3.2781225e-05, 3.4911534e-05, 3.7180282e-05, 3.9596466e-05, 4.2169667e-05,
	4.4910090e-05, 4.7828601e-05, 5.0936773e-05, 5.4246931e-05, 5.7772202e-05, 6.1526565e-05, 6.5524908e-05, 6.9783085e-05,
	7.4317983e-05, 7.9147585e-05, 8.4291040e-05, 8.9768747e-05, 9.5602426e-05, 0.00010181521, 0.00010843174, 0.00011547824,
	0.00012298267, 0.00013097477, 0.00013948625, 0.00014855085, 0.00015820453, 0.00016848555, 0.00017943469, 0.00019109536,
	0.00020351382, 0.00021673929, 0.00023082423, 0.00024582449, 0.00026179955, 0.00027881276, 0.00029693158, 0.00031622787,
	0.00033677814, 0.00035866388, 0.00038197188, 0.00040679456, 0.00043323036, 0.00046138411, 0.00049136745, 0.00052329927,
	0.00055730621, 0.00059352311, 0.00063209358, 0.00067317058, 0.00071691700, 0.00076350630, 0.00081312324, 0.00086596457,
	0.00092223983, 0.00098217216, 0.0010459992, 0.0011139742, 0.0011863665, 0.0012634633, 0.0013455702, 0.0014330129,
	0.0015261382, 0.0016253153, 0.0017309374, 0.0018434235, 0.0019632195, 0.0020908006, 0.0022266726, 0.0023713743,
	0.0025254795, 0.0026895994, 0.0028643847, 0.0030505286, 0.0032487691, 0.0034598925, 0.0036847358, 0.0039241906,
	0.0041792066, 0.0044507950, 0.0047400328, 0.0050480668, 0.0053761186, 0.0057254891, 0.0060975636, 0.0064938176,
	0.0069158225, 0.0073652516, 0.0078438871, 0.0083536271, 0.0088964928, 0.009474637, 0.010090352, 0.010746080,
	0.011444421, 0.012188144, 0.012980198, 0.013823725, 0.014722068, 0.015678791, 0.016697687, 0.017782797,
	0.018938423, 0.020169149, 0.021479854, 0.022875735, 0.024362330, 0.025945531, 0.027631618, 0.029427276,
	0.031339626, 0.033376252, 0.035545228, 0.037855157, 0.040315199, 0.042935108, 0.045725273, 0.048696758,
	0.051861348, 0.055231591, 0.058820850, 0.062643361, 0.066714279, 0.071049749, 0.075666962, 0.080584227,
	0.085821044, 0.091398179, 0.097337747, 0.10366330, 0.11039993, 0.11757434, 0.12521498, 0.13335215,
	0.14201813, 0.15124727, 0.16107617, 0.17154380, 0.18269168, 0.19456402, 0.20720788, 0.22067342,
	0.23501402, 0.25028656, 0.26655159, 0.28387361, 0.30232132, 0.32196786, 0.34289114, 0.36517414,
	0.38890521, 0.41417847, 0.44109412, 0.46975890, 0.50028648, 0.53279791, 0.56742212, 0.60429640,
	0.64356699, 0.68538959, 0.72993007, 0.77736504, 0.82788260, 0.88168307, 0.9389798, 1.0,
}
