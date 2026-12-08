// Code ported from stb_vorbis.c of stb (public domain or MIT, third_party/stb/LICENSE): the decoder of Vorbis I
// (start_decoder for the setup header, the codebook, floor and residue decoding, the inverse coupling, the inverse MDCT and the
// overlap of the windows: vorbis_decode_initial, vorbis_decode_packet_rest, vorbis_finish_frame). Changed: translated to Go
// over a packet held whole, the position of the samples kept by stream.go from the granule positions of the pages, memory from
// Go (made once by newVorbis), the pointers turned into slices and offsets, and every read of a table checked, so that a packet
// that lies is cut short instead of read out of bounds.

package ogg

import (
	"math"
	"slices"

	"github.com/rm4n0s/errors"
)

// vorbis is the state of a decoder of one logical stream (stb_vorbis).
type vorbis struct {
	header
	blocksize [2]int

	codebooks    []codebook
	floorTypes   []uint16
	floors       []floor1
	residueTypes []uint16
	residues     []residue
	mappings     []mapping
	modes        []mode

	br bitReader

	channelBuffers [maxChannels][]float32
	previousWindow [maxChannels][]float32
	previousLength int
	finalY         [maxChannels][]int16

	// a, b, c are the twiddles of the inverse MDCT, window the slopes of the windows and bitRev the bit reversal, for each
	// block size.
	a, b, c, window [2][]float32
	bitRev          [2][]uint16
	// buf2 is the work buffer of the inverse MDCT; partClassdata that of the residues.
	buf2          []float32
	partClassdata [maxChannels][][]uint8
}

// newVorbis reads the setup header (the third packet) of a stream whose identification header is h.
func newVorbis(h header, p []byte) (*vorbis, error) {
	v := &vorbis{header: h, blocksize: [2]int{h.blocksize0, h.blocksize1}}
	if err := v.readSetup(p); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *vorbis) readSetup(p []byte) error {
	if len(p) < 7 || p[0] != 5 || string(p[1:7]) != "vorbis" {
		return errors.New(TagInvalid, "the setup header is not one", "reason", "not a Vorbis setup header")
	}
	b := &v.br
	b.reset(p[7:])
	maxBlocksize := v.blocksize1

	// Codebooks.
	count := int(b.getBits(8)) + 1
	if b.validBits < 0 {
		return errors.New(TagInvalid, "the setup header is cut", "reason", "the setup header ends in the codebooks")
	}
	v.codebooks = make([]codebook, count)
	for i := range v.codebooks {
		if reason := v.readCodebook(&v.codebooks[i]); reason != "" {
			return errors.New(TagInvalid, "a codebook is not valid", "reason", reason, "codebook", i)
		}
	}

	// Time domain transforms, which are not used.
	x := int(b.getBits(6)) + 1
	for range x {
		if b.getBits(16) != 0 {
			return errors.New(TagInvalid, "a time domain transform", "reason", "a time domain transform is not 0")
		}
	}

	// Floors.
	count = int(b.getBits(6)) + 1
	if b.validBits < 0 {
		return errors.New(TagInvalid, "the setup header is cut", "reason", "the setup header ends in the floors")
	}
	v.floorTypes = make([]uint16, count)
	v.floors = make([]floor1, count)
	longestFloorlist := 0
	for i := range v.floors {
		v.floorTypes[i] = uint16(b.getBits(16))
		if v.floorTypes[i] > 1 {
			return errors.New(TagInvalid, "a floor of an unknown type", "reason", "a floor type is not 0 or 1", "type", v.floorTypes[i])
		}
		if v.floorTypes[i] == 0 {
			// Floor 0 (line spectral pairs) has not been made by an encoder since 2000; stb_vorbis does not decode it.
			return errors.New(TagCodecUnsupported, "Vorbis with floor 0 is not supported", "codec", "Vorbis floor 0")
		}
		g := &v.floors[i]
		if reason := v.readFloor1(g); reason != "" {
			return errors.New(TagInvalid, "a floor is not valid", "reason", reason, "floor", i)
		}
		longestFloorlist = max(longestFloorlist, g.values)
	}

	// Residues.
	count = int(b.getBits(6)) + 1
	if b.validBits < 0 {
		return errors.New(TagInvalid, "the setup header is cut", "reason", "the setup header ends in the residues")
	}
	v.residueTypes = make([]uint16, count)
	v.residues = make([]residue, count)
	maxVector := uint32(maxBlocksize * v.channels)
	for i := range v.residues {
		if reason := v.readResidue(i, maxVector); reason != "" {
			return errors.New(TagInvalid, "a residue is not valid", "reason", reason, "residue", i)
		}
	}

	// Mappings.
	count = int(b.getBits(6)) + 1
	if b.validBits < 0 {
		return errors.New(TagInvalid, "the setup header is cut", "reason", "the setup header ends in the mappings")
	}
	v.mappings = make([]mapping, count)
	for i := range v.mappings {
		if reason := v.readMapping(&v.mappings[i]); reason != "" {
			return errors.New(TagInvalid, "a mapping is not valid", "reason", reason, "mapping", i)
		}
	}

	// Modes.
	count = int(b.getBits(6)) + 1
	v.modes = make([]mode, count)
	for i := range v.modes {
		m := &v.modes[i]
		m.blockflag = uint8(b.getBits(1))
		windowtype := b.getBits(16)
		transformtype := b.getBits(16)
		m.mapping = uint8(b.getBits(8))
		switch {
		case b.validBits < 0:
			return errors.New(TagInvalid, "the setup header is cut", "reason", "the setup header ends in the modes")
		case windowtype != 0 || transformtype != 0:
			return errors.New(TagInvalid, "a mode is not valid", "reason", "a window or transform type is not 0", "mode", i)
		case int(m.mapping) >= len(v.mappings):
			return errors.New(TagInvalid, "a mode is not valid", "reason", "a mode names a mapping that is not there", "mode", i)
		}
	}

	v.previousLength = 0
	for i := 0; i < v.channels; i++ {
		v.channelBuffers[i] = make([]float32, v.blocksize1)
		v.previousWindow[i] = make([]float32, v.blocksize1/2)
		v.finalY[i] = make([]int16, longestFloorlist)
	}
	for bi, n := range v.blocksize {
		v.initBlocksize(bi, n)
	}
	v.buf2 = make([]float32, v.blocksize1/2)
	maxPartRead := 0
	for i := range v.residues {
		r := &v.residues[i]
		actualSize := uint32(v.blocksize1/2) * uint32(map[bool]int{true: v.channels, false: 1}[v.residueTypes[i] == 2])
		nRead := min(r.end, actualSize) - min(r.begin, actualSize)
		maxPartRead = max(maxPartRead, int(nRead/r.partSize))
	}
	for i := 0; i < v.channels; i++ {
		v.partClassdata[i] = make([][]uint8, maxPartRead)
	}
	return nil
}

// readCodebook reads a codebook, and returns why it is not valid, or "".
func (v *vorbis) readCodebook(c *codebook) string {
	b := &v.br
	if b.getBits(8) != 0x42 || b.getBits(8) != 0x43 || b.getBits(8) != 0x56 {
		return "no codebook sync pattern"
	}
	x := b.getBits(8)
	c.dimensions = int(b.getBits(8)<<8 + x)
	x = b.getBits(8)
	y := b.getBits(8)
	c.entries = int(b.getBits(8)<<16 + y<<8 + x)
	ordered := b.getBits(1) != 0
	if !ordered {
		c.sparse = b.getBits(1) != 0
	}
	if c.dimensions == 0 && c.entries != 0 {
		return "a codebook of no dimension"
	}
	if c.entries != 0 && codebookLimit/c.entries < c.dimensions {
		return "a codebook too large"
	}
	if b.validBits < 0 {
		return "the setup header ends in a codebook"
	}

	lengths := make([]uint8, c.entries)
	total := 0
	if ordered {
		currentEntry := 0
		currentLength := int(b.getBits(5)) + 1
		for currentEntry < c.entries {
			limit := c.entries - currentEntry
			n := int(b.getBits(ilog(limit)))
			switch {
			case b.validBits < 0:
				return "the setup header ends in a codebook"
			case currentLength >= 32:
				return "a codeword longer than 31 bits"
			case currentEntry+n > c.entries:
				return "more lengths than entries"
			}
			for k := currentEntry; k < currentEntry+n; k++ {
				lengths[k] = uint8(currentLength)
			}
			currentEntry += n
			currentLength++
		}
	} else {
		for j := 0; j < c.entries; j++ {
			present := true
			if c.sparse {
				present = b.getBits(1) != 0
			}
			if b.validBits < 0 {
				return "the setup header ends in a codebook"
			}
			if present {
				lengths[j] = uint8(b.getBits(5) + 1)
				total++
				if lengths[j] == 32 {
					return "a codeword of 32 bits"
				}
			} else {
				lengths[j] = noCode
			}
		}
	}
	if c.sparse && total >= c.entries>>2 {
		// Not sparse enough to be worth it.
		c.sparse = false
	}

	sortedCount := 0
	if c.sparse {
		sortedCount = total
	} else {
		for _, l := range lengths {
			if l > fastHuffmanLength && l != noCode {
				sortedCount++
			}
		}
	}
	c.sortedEntries = sortedCount

	var values []uint32
	if !c.sparse {
		c.codewordLengths = lengths
		c.codewords = make([]uint32, c.entries)
	} else if c.sortedEntries > 0 {
		c.codewordLengths = make([]uint8, c.sortedEntries)
		c.codewords = make([]uint32, c.sortedEntries)
		values = make([]uint32, c.sortedEntries)
	}
	if !c.computeCodewords(lengths, c.entries, values) {
		return "the codeword lengths do not make a tree"
	}
	if c.sortedEntries > 0 {
		c.sortedCodewords = make([]uint32, c.sortedEntries+1)
		c.sortedValues = make([]int, c.sortedEntries+1)
		c.sortedValues[0] = -1
		c.computeSortedHuffman(lengths, values)
	} else {
		c.sortedValues = []int{-1}
	}
	if c.sparse {
		c.codewords = nil
	}
	if c.codewordLengths == nil {
		c.codewordLengths = []uint8{}
	}
	c.computeAcceleratedHuffman()

	c.lookupType = uint8(b.getBits(4))
	if c.lookupType > 2 {
		return "a lookup type other than 0, 1 and 2"
	}
	if c.lookupType == 0 {
		return ""
	}
	c.minimumValue = float32Unpack(b.getBits(32))
	c.deltaValue = float32Unpack(b.getBits(32))
	c.valueBits = uint8(b.getBits(4) + 1)
	c.sequenceP = b.getBits(1) != 0
	if c.lookupType == 1 {
		n := lookup1Values(c.entries, c.dimensions)
		if n < 0 {
			return "no number of values for lookup type 1"
		}
		c.lookupValues = uint32(n)
	} else {
		c.lookupValues = uint32(c.entries * c.dimensions)
	}
	if c.lookupValues == 0 {
		return "a lookup of no value"
	}
	if uint64(c.lookupValues)*uint64(c.valueBits) > uint64(len(b.data))*8 {
		return "more lookup values than the setup header holds"
	}
	mults := make([]uint16, c.lookupValues)
	for j := range mults {
		q := b.getBits(int(c.valueBits))
		if b.validBits < 0 {
			return "the setup header ends in the lookup values"
		}
		mults[j] = uint16(q)
	}

	if c.lookupType == 1 {
		// The values of lookup type 1 expanded for each entry, so that decoding needs no division (and the type becomes 2).
		cblen := c.entries
		if c.sparse {
			if c.sortedEntries == 0 {
				return ""
			}
			cblen = c.sortedEntries
		}
		c.multiplicands = make([]float32, cblen*c.dimensions)
		var last float32
		for j := 0; j < cblen; j++ {
			z := uint32(j)
			if c.sparse {
				z = uint32(c.sortedValue(j))
			}
			div := uint32(1)
			for k := 0; k < c.dimensions; k++ {
				off := (z / div) % c.lookupValues
				val := float32(mults[off])*c.deltaValue + c.minimumValue + last
				c.multiplicands[j*c.dimensions+k] = val
				if c.sequenceP {
					last = val
				}
				if k+1 < c.dimensions {
					if div > math.MaxUint32/c.lookupValues {
						return "a lookup too large"
					}
					div *= c.lookupValues
				}
			}
		}
		c.lookupType = 2
		c.expanded = true
		return ""
	}
	c.multiplicands = make([]float32, c.lookupValues)
	var last float32
	for j := range c.multiplicands {
		val := float32(mults[j])*c.deltaValue + c.minimumValue + last
		c.multiplicands[j] = val
		if c.sequenceP {
			last = val
		}
	}
	return ""
}

func (v *vorbis) readFloor1(g *floor1) string {
	b := &v.br
	maxClass := -1
	g.partitions = uint8(b.getBits(5))
	for j := 0; j < int(g.partitions); j++ {
		g.partitionClassList[j] = uint8(b.getBits(4))
		maxClass = max(maxClass, int(g.partitionClassList[j]))
	}
	for j := 0; j <= maxClass; j++ {
		g.classDimensions[j] = uint8(b.getBits(3) + 1)
		g.classSubclasses[j] = uint8(b.getBits(2))
		if b.validBits < 0 {
			return "the setup header ends in a floor"
		}
		if g.classSubclasses[j] != 0 {
			g.classMasterbooks[j] = uint8(b.getBits(8))
			if int(g.classMasterbooks[j]) >= len(v.codebooks) {
				return "a floor names a codebook that is not there"
			}
		}
		for k := 0; k < 1<<g.classSubclasses[j]; k++ {
			g.subclassBooks[j][k] = int16(b.getBits(8)) - 1
			if int(g.subclassBooks[j][k]) >= len(v.codebooks) {
				return "a floor names a codebook that is not there"
			}
		}
	}
	g.floor1Multiplier = uint8(b.getBits(2) + 1)
	g.rangeBits = uint8(b.getBits(4))
	g.xList[0] = 0
	g.xList[1] = 1 << g.rangeBits
	g.values = 2
	for j := 0; j < int(g.partitions); j++ {
		c := g.partitionClassList[j]
		for k := 0; k < int(g.classDimensions[c]); k++ {
			g.xList[g.values] = uint16(b.getBits(int(g.rangeBits)))
			g.values++
		}
	}
	type ordering struct{ x, id uint16 }
	var p [31*8 + 2]ordering
	for j := 0; j < g.values; j++ {
		p[j] = ordering{g.xList[j], uint16(j)}
	}
	slices.SortStableFunc(p[:g.values], func(a, b ordering) int { return int(a.x) - int(b.x) })
	for j := 0; j < g.values-1; j++ {
		if p[j].x == p[j+1].x {
			return "two points of a floor at the same place"
		}
	}
	for j := 0; j < g.values; j++ {
		g.sortedOrder[j] = uint8(p[j].id)
	}
	for j := 2; j < g.values; j++ {
		low, hi := 0, 0
		lowX, highX := -1, 65536
		for i := 0; i < j; i++ {
			x := int(g.xList[i])
			if x > lowX && x < int(g.xList[j]) {
				low, lowX = i, x
			}
			if x < highX && x > int(g.xList[j]) {
				hi, highX = i, x
			}
		}
		g.neighbors[j][0] = uint8(low)
		g.neighbors[j][1] = uint8(hi)
	}
	return ""
}

func (v *vorbis) readResidue(i int, maxVector uint32) string {
	b := &v.br
	r := &v.residues[i]
	v.residueTypes[i] = uint16(b.getBits(16))
	if v.residueTypes[i] > 2 {
		return "a residue type other than 0, 1 and 2"
	}
	r.begin = b.getBits(24)
	r.end = b.getBits(24)
	if r.end < r.begin {
		return "a residue that ends before it begins"
	}
	if r.end > maxVector {
		return "a residue longer than a block"
	}
	r.partSize = b.getBits(24) + 1
	if r.partSize > maxVector {
		return "a partition longer than a block"
	}
	r.classifications = uint8(b.getBits(6) + 1)
	r.classbook = uint8(b.getBits(8))
	if b.validBits < 0 {
		return "the setup header ends in a residue"
	}
	if int(r.classbook) >= len(v.codebooks) {
		return "a residue names a codebook that is not there"
	}
	var cascade [64]uint8
	for j := 0; j < int(r.classifications); j++ {
		var highBits uint8
		lowBits := uint8(b.getBits(3))
		if b.getBits(1) != 0 {
			highBits = uint8(b.getBits(5))
		}
		cascade[j] = highBits*8 + lowBits
	}
	if b.validBits < 0 {
		return "the setup header ends in a residue"
	}
	r.residueBooks = make([][8]int16, r.classifications)
	for j := range r.residueBooks {
		for k := 0; k < 8; k++ {
			if cascade[j]&(1<<uint(k)) != 0 {
				r.residueBooks[j][k] = int16(b.getBits(8))
				if b.validBits < 0 {
					return "the setup header ends in a residue"
				}
				if int(r.residueBooks[j][k]) >= len(v.codebooks) {
					return "a residue names a codebook that is not there"
				}
			} else {
				r.residueBooks[j][k] = -1
			}
		}
	}
	// classdata[j] is the classifications of the class word j, so that decoding needs no division.
	cb := &v.codebooks[r.classbook]
	classwords := cb.dimensions
	if cb.entries*classwords > codebookLimit {
		return "a classbook too large"
	}
	r.classdata = make([][]uint8, cb.entries)
	for j := range r.classdata {
		r.classdata[j] = make([]uint8, classwords)
		temp := j
		for k := classwords - 1; k >= 0; k-- {
			r.classdata[j][k] = uint8(temp % int(r.classifications))
			temp /= int(r.classifications)
		}
	}
	return ""
}

func (v *vorbis) readMapping(m *mapping) string {
	b := &v.br
	if b.getBits(16) != 0 {
		return "a mapping type other than 0"
	}
	m.chan_ = make([]mappingChannel, v.channels)
	m.submaps = 1
	if b.getBits(1) != 0 {
		m.submaps = uint8(b.getBits(4) + 1)
	}
	if b.getBits(1) != 0 {
		m.couplingSteps = uint16(b.getBits(8) + 1)
		if int(m.couplingSteps) > v.channels {
			return "more coupling steps than channels"
		}
		for k := 0; k < int(m.couplingSteps); k++ {
			m.chan_[k].magnitude = uint8(b.getBits(ilog(v.channels - 1)))
			m.chan_[k].angle = uint8(b.getBits(ilog(v.channels - 1)))
			switch {
			case b.validBits < 0:
				return "the setup header ends in a mapping"
			case int(m.chan_[k].magnitude) >= v.channels || int(m.chan_[k].angle) >= v.channels:
				return "a coupling names a channel that is not there"
			case m.chan_[k].magnitude == m.chan_[k].angle:
				return "a channel coupled with itself"
			}
		}
	}
	if b.getBits(2) != 0 {
		return "the reserved bits of a mapping are not 0"
	}
	if m.submaps > 1 {
		for j := 0; j < v.channels; j++ {
			m.chan_[j].mux = uint8(b.getBits(4))
			if m.chan_[j].mux >= m.submaps {
				return "a channel names a submap that is not there"
			}
		}
	}
	for j := 0; j < int(m.submaps); j++ {
		b.getBits(8)
		m.submapFloor[j] = uint8(b.getBits(8))
		m.submapResidue[j] = uint8(b.getBits(8))
		if int(m.submapFloor[j]) >= len(v.floors) {
			return "a submap names a floor that is not there"
		}
		if int(m.submapResidue[j]) >= len(v.residues) {
			return "a submap names a residue that is not there"
		}
	}
	return ""
}

func (v *vorbis) initBlocksize(bi, n int) {
	n2, n4, n8 := n>>1, n>>2, n>>3
	a, b, c := make([]float32, n2), make([]float32, n2), make([]float32, n4)
	for k, k2 := 0, 0; k < n4; k, k2 = k+1, k2+2 {
		a[k2] = float32(math.Cos(4 * float64(k) * math.Pi / float64(n)))
		a[k2+1] = float32(-math.Sin(4 * float64(k) * math.Pi / float64(n)))
		b[k2] = float32(math.Cos(float64(k2+1)*math.Pi/float64(n)/2)) * 0.5
		b[k2+1] = float32(math.Sin(float64(k2+1)*math.Pi/float64(n)/2)) * 0.5
	}
	for k, k2 := 0, 0; k < n8; k, k2 = k+1, k2+2 {
		c[k2] = float32(math.Cos(2 * float64(k2+1) * math.Pi / float64(n)))
		c[k2+1] = float32(-math.Sin(2 * float64(k2+1) * math.Pi / float64(n)))
	}
	window := make([]float32, n2)
	for i := range window {
		s := float32(math.Sin((float64(i) + 0.5) / float64(n2) * 0.5 * math.Pi))
		window[i] = float32(math.Sin(0.5 * math.Pi * float64(s*s)))
	}
	ld := ilog(n) - 1
	rev := make([]uint16, n8)
	for i := range rev {
		rev[i] = uint16((bitReverse(uint32(i)) >> uint(32-ld+3)) << 2)
	}
	v.a[bi], v.b[bi], v.c[bi], v.window[bi], v.bitRev[bi] = a, b, c, window, rev
}
