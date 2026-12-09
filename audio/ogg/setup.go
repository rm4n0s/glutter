// Code ported from stb_vorbis.c of stb (public domain or MIT, third_party/stb/LICENSE): the reading of the setup header of
// Vorbis I (start_decoder: codebooks, floors, residues, mappings and modes) and what it precomputes (the Huffman tables, the
// twiddles of the inverse MDCT, the windows). Changed: translated to Go over a packet held whole (the Ogg pages are read by
// page.go and packets.go, which are not stb's), the identification and comment headers read from their bytes, memory from Go
// instead of stb's allocator, and floor 0, which stb does not decode, refused with an error that says so.

package ogg

import (
	"math"
	"slices"

	"github.com/rm4n0s/errors"
)

const (
	fastHuffmanLength = 10 // STB_VORBIS_FAST_HUFFMAN_LENGTH
	fastHuffmanSize   = 1 << fastHuffmanLength
	fastHuffmanMask   = fastHuffmanSize - 1
	noCode            = 255
	codebookLimit     = 1 << 18
	maxChannels       = 8
)

// bitReader reads the bits of a packet, least significant first, as stb_vorbis's get_bits and prep_huffman do: past the end
// of the packet validBits is -1 and every read gives 0.
type bitReader struct {
	data      []byte
	pos       int
	acc       uint32
	validBits int
}

func (b *bitReader) reset(data []byte) {
	b.data, b.pos, b.acc, b.validBits = data, 0, 0, 0
}

func (b *bitReader) getBits(n int) uint32 {
	if b.validBits < 0 {
		return 0
	}
	if b.validBits < n {
		if n > 24 {
			z := b.getBits(24)
			z += b.getBits(n-24) << 24
			return z
		}
		if b.validBits == 0 {
			b.acc = 0
		}
		for b.validBits < n {
			if b.pos >= len(b.data) {
				b.validBits = -1
				return 0
			}
			b.acc += uint32(b.data[b.pos]) << uint(b.validBits)
			b.pos++
			b.validBits += 8
		}
	}
	z := b.acc & (1<<uint(n) - 1)
	b.acc >>= uint(n)
	b.validBits -= n
	return z
}

func (b *bitReader) prepHuffman() {
	if b.validBits > 24 {
		return
	}
	if b.validBits == 0 {
		b.acc = 0
	}
	for {
		if b.pos >= len(b.data) {
			return
		}
		b.acc += uint32(b.data[b.pos]) << uint(b.validBits)
		b.pos++
		b.validBits += 8
		if b.validBits > 24 {
			return
		}
	}
}

func bitReverse(n uint32) uint32 {
	n = (n&0xAAAAAAAA)>>1 | (n&0x55555555)<<1
	n = (n&0xCCCCCCCC)>>2 | (n&0x33333333)<<2
	n = (n&0xF0F0F0F0)>>4 | (n&0x0F0F0F0F)<<4
	n = (n&0xFF00FF00)>>8 | (n&0x00FF00FF)<<8
	return n>>16 | n<<16
}

// ilog is the specification's ilog: the number of bits of n, 0 for n <= 0.
func ilog(n int) int {
	if n <= 0 {
		return 0
	}
	l := 0
	for n > 0 {
		l++
		n >>= 1
	}
	return l
}

func float32Unpack(x uint32) float32 {
	mantissa := x & 0x1fffff
	sign := x & 0x80000000
	exp := (x & 0x7fe00000) >> 21
	res := float64(mantissa)
	if sign != 0 {
		res = -res
	}
	return float32(math.Ldexp(float64(float32(res)), int(exp)-788))
}

// codebook is a codebook of the setup header (Codebook).
type codebook struct {
	dimensions, entries int
	codewordLengths     []uint8
	minimumValue        float32
	deltaValue          float32
	valueBits           uint8
	lookupType          uint8
	sequenceP           bool
	sparse              bool
	lookupValues        uint32
	multiplicands       []float32
	codewords           []uint32
	fastHuffman         [fastHuffmanSize]int16
	sortedCodewords     []uint32
	// sortedValues has a slot before the first, -1, so that the symbol of -1 (no code) is -1 (stb's sorted_values[-1]).
	sortedValues  []int
	sortedEntries int
	// expanded says that the values of lookup type 1 were expanded for each sorted codeword (the type is then 2).
	expanded bool
}

// sortedValue is c->sorted_values[x], with -1 for x = -1.
func (c *codebook) sortedValue(x int) int { return c.sortedValues[x+1] }

func (c *codebook) addEntry(huffCode uint32, symbol, count, length int, values []uint32) {
	if !c.sparse {
		c.codewords[symbol] = huffCode
	} else {
		c.codewords[count] = huffCode
		c.codewordLengths[count] = uint8(length)
		values[count] = uint32(symbol)
	}
}

func (c *codebook) computeCodewords(lengths []uint8, n int, values []uint32) bool {
	var available [32]uint32
	m := 0
	k := 0
	for k < n && lengths[k] >= noCode {
		k++
	}
	if k == n {
		return true
	}
	c.addEntry(0, k, m, int(lengths[k]), values)
	m++
	for i := 1; i <= int(lengths[k]); i++ {
		available[i] = 1 << uint(32-i)
	}
	for i := k + 1; i < n; i++ {
		z := int(lengths[i])
		if z == noCode {
			continue
		}
		for z > 0 && available[z] == 0 {
			z--
		}
		if z == 0 {
			return false
		}
		res := available[z]
		available[z] = 0
		c.addEntry(bitReverse(res), i, m, int(lengths[i]), values)
		m++
		if z != int(lengths[i]) {
			for y := int(lengths[i]); y > z; y-- {
				available[y] = res + 1<<uint(32-y)
			}
		}
	}
	return true
}

func (c *codebook) computeAcceleratedHuffman() {
	for i := range c.fastHuffman {
		c.fastHuffman[i] = -1
	}
	n := c.entries
	if c.sparse {
		n = c.sortedEntries
	}
	n = min(n, 32767)
	for i := 0; i < n; i++ {
		if c.codewordLengths[i] <= fastHuffmanLength {
			var z uint32
			if c.sparse {
				z = bitReverse(c.sortedCodewords[i])
			} else {
				z = c.codewords[i]
			}
			for z < fastHuffmanSize {
				c.fastHuffman[z] = int16(i)
				z += 1 << c.codewordLengths[i]
			}
		}
	}
}

func (c *codebook) includeInSort(length uint8) bool {
	if c.sparse {
		return true
	}
	return length != noCode && length > fastHuffmanLength
}

func (c *codebook) computeSortedHuffman(lengths []uint8, values []uint32) {
	if !c.sparse {
		k := 0
		for i := 0; i < c.entries; i++ {
			if c.includeInSort(lengths[i]) {
				c.sortedCodewords[k] = bitReverse(c.codewords[i])
				k++
			}
		}
	} else {
		for i := 0; i < c.sortedEntries; i++ {
			c.sortedCodewords[i] = bitReverse(c.codewords[i])
		}
	}
	slices.Sort(c.sortedCodewords[:c.sortedEntries])
	c.sortedCodewords[c.sortedEntries] = 0xffffffff

	n := c.entries
	if c.sparse {
		n = c.sortedEntries
	}
	for i := 0; i < n; i++ {
		var huffLen uint8
		if c.sparse {
			huffLen = lengths[values[i]]
		} else {
			huffLen = lengths[i]
		}
		if !c.includeInSort(huffLen) {
			continue
		}
		code := bitReverse(c.codewords[i])
		x, m := 0, c.sortedEntries
		for m > 1 {
			mid := x + m>>1
			if c.sortedCodewords[mid] <= code {
				x = mid
				m -= m >> 1
			} else {
				m >>= 1
			}
		}
		if c.sparse {
			c.sortedValues[x+1] = int(values[i])
			c.codewordLengths[x] = huffLen
		} else {
			c.sortedValues[x+1] = i
		}
	}
}

// lookup1Values is the number of values of a codebook of lookup type 1: the largest r with r^dim <= entries, or -1.
func lookup1Values(entries, dim int) int {
	entriesd := float64(entries)
	r := int(math.Floor(math.Exp(math.Log(entriesd) / float64(dim))))
	if math.Floor(math.Pow(float64(r)+1, float64(dim))) <= entriesd {
		r++
	}
	if math.Pow(float64(r)+1, float64(dim)) <= entriesd {
		return -1
	}
	if math.Floor(math.Pow(float64(r), float64(dim))) > entriesd {
		return -1
	}
	return r
}

// floor1 is a floor of type 1 (Floor1).
type floor1 struct {
	partitions         uint8
	partitionClassList [32]uint8
	classDimensions    [16]uint8
	classSubclasses    [16]uint8
	classMasterbooks   [16]uint8
	subclassBooks      [16][8]int16
	xList              [31*8 + 2]uint16
	sortedOrder        [31*8 + 2]uint8
	neighbors          [31*8 + 2][2]uint8
	floor1Multiplier   uint8
	rangeBits          uint8
	values             int
}

// residue is a residue of the setup header (Residue).
type residue struct {
	begin, end      uint32
	partSize        uint32
	classifications uint8
	classbook       uint8
	classdata       [][]uint8
	residueBooks    [][8]int16
}

type mappingChannel struct {
	magnitude, angle, mux uint8
}

type mapping struct {
	chan_         []mappingChannel
	couplingSteps uint16
	submaps       uint8
	submapFloor   [16]uint8
	submapResidue [16]uint8
}

type mode struct {
	blockflag uint8
	mapping   uint8
}

// header is what the identification header says.
type header struct {
	channels       int
	rate           int
	blocksize0     int
	blocksize1     int
	bitrateNominal int32
}

// parseIdentification reads the identification header of Vorbis I.
func parseIdentification(p []byte) (header, error) {
	var h header
	if len(p) < 30 || p[0] != 1 || string(p[1:7]) != "vorbis" {
		return h, errors.New(TagInvalid, "the identification header is not one", "reason", "not a Vorbis identification header")
	}
	if le32(p[7:]) != 0 {
		return h, errors.New(TagInvalid, "a version of Vorbis other than I", "reason", "the Vorbis version is not 0", "version", le32(p[7:]))
	}
	h.channels = int(p[11])
	h.rate = int(le32(p[12:]))
	h.bitrateNominal = int32(le32(p[20:]))
	log0, log1 := int(p[28]&15), int(p[28]>>4)
	h.blocksize0, h.blocksize1 = 1<<uint(log0), 1<<uint(log1)
	switch {
	case h.channels == 0:
		return h, errors.New(TagInvalid, "no channel", "reason", "the identification header has no channel")
	case h.channels > maxChannels:
		return h, errors.New(TagInvalid, "more channels than 8", "reason", "too many channels", "channels", h.channels)
	case h.rate == 0 || h.rate > 768000:
		return h, errors.New(TagInvalid, "a rate that cannot be played", "reason", "the rate is not from 1 to 768000", "rate", h.rate)
	case log0 < 8 || log0 > 13 || log1 < 8 || log1 > 13 || log0 > log1:
		// The specification allows blocks of 64 from 2^6, but no encoder makes them and stb_vorbis refuses them.
		return h, errors.New(TagInvalid, "block sizes that are not supported", "reason", "the block sizes are not from 256 to 8192", "log0", log0, "log1", log1)
	case p[29]&1 == 0:
		return h, errors.New(TagInvalid, "no framing bit", "reason", "the identification header has no framing bit")
	}
	return h, nil
}

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// parseComments reads the comment header: the vendor and the fields NAME=value, the names in upper case.
func parseComments(p []byte, magic string) (string, Tags, error) {
	if len(p) < len(magic) || string(p[:len(magic)]) != magic {
		reason := "not a Vorbis comment header"
		if magic == "OpusTags" {
			reason = "not an OpusTags header"
		}
		return "", nil, errors.New(TagInvalid, "the comment header is not one", "reason", reason)
	}
	p = p[len(magic):]
	read := func() (string, bool) {
		if len(p) < 4 {
			return "", false
		}
		n := le32(p)
		p = p[4:]
		if uint64(n) > uint64(len(p)) {
			return "", false
		}
		s := string(p[:n])
		p = p[n:]
		return s, true
	}
	vendor, ok := read()
	if !ok || len(p) < 4 {
		return "", nil, errors.New(TagInvalid, "the comment header is cut", "reason", "the vendor goes past the comment header")
	}
	count := le32(p)
	p = p[4:]
	tags := Tags{}
	for i := uint32(0); i < count; i++ {
		s, ok := read()
		if !ok {
			return "", nil, errors.New(TagInvalid, "the comment header is cut", "reason", "a comment goes past the comment header", "comment", i)
		}
		name, value, found := cut(s, '=')
		if !found {
			continue
		}
		tags.add(name, value)
	}
	return vendor, tags, nil
}

func cut(s string, sep byte) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}
