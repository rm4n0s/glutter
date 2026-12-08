// Code ported from dr_mp3.h of dr_libs (public domain or MIT-0, third_party/dr_libs/LICENSE), which is based on minimp3: the
// decoder of one frame (drmp3dec_decode_frame and what it calls: the bit stream, the header, Layers I and II, Layer III with its
// side information, scale factors, Huffman decoding, stereo, reordering, alias reduction and IMDCT, and the polyphase synthesis).
// Changed: translated to Go with the scalar paths only (no SIMD), samples out as float32 (DR_MP3_FLOAT_OUTPUT), arrays and
// slices for the pointers, and the reads past the end of the main data, which the C code makes into the bytes after it, give
// zeros past the end of the buffer instead.

package mp3

const (
	maxBitReservoirBytes   = 511
	maxFreeFormatFrameSize = 2304 // more than the standard's
	maxL3FramePayloadBytes = maxFreeFormatFrameSize
	maxFrameSyncMatches    = 10
	hdrSize                = 4
	shortBlockType         = 2
	stopBlockType          = 3
	modeMono               = 3
	modeJointStereo        = 1
	// bitsDequantizerOut and maxScf set the scale of the Layer III samples (DRMP3_BITS_DEQUANTIZER_OUT, DRMP3_MAX_SCF).
	bitsDequantizerOut = -1
	maxScf             = 255 + bitsDequantizerOut*4 - 210
	maxScfi            = (maxScf + 3) &^ 3
	// maxSamplesPerFrame is the most samples of a frame: 1,152 frames of two channels.
	maxSamplesPerFrame = 1152 * 2
)

// frameInfo is what decodeFrame says of the frame it found (drmp3dec_frame_info).
type frameInfo struct {
	// frameBytes is how many bytes the call consumed: what it skipped before the frame and the frame; skipped is the part
	// before the frame.
	frameBytes, skipped  int
	channels, sampleRate int
	// layer is 0 when no whole frame was found, else 1, 2 or 3.
	layer, bitrateKbps int
}

// bitStream reads bits from the start of buf, most significant first, up to limit bits (drmp3_bs).
type bitStream struct {
	buf        []byte
	pos, limit int
}

func (bs *bitStream) init(data []byte, bytes int) {
	bs.buf = data
	bs.pos = 0
	bs.limit = bytes * 8
}

// getBits reads n bits; past the limit it gives 0, and the position still moves (drmp3_bs_get_bits).
func (bs *bitStream) getBits(n int) uint32 {
	s := uint(bs.pos & 7)
	shl := n + int(s)
	p := bs.pos >> 3
	if bs.pos += n; bs.pos > bs.limit || n == 0 {
		return 0
	}
	var cache uint32
	next := uint32(bs.buf[p]) & (255 >> s)
	p++
	for {
		if shl -= 8; shl <= 0 {
			break
		}
		cache |= next << uint(shl)
		next = uint32(bs.buf[p])
		p++
	}
	return cache | next>>uint(-shl)
}

// The fields of a header, h[0:4] (DRMP3_HDR_*).
func hdrIsMono(h []byte) bool          { return h[3]&0xC0 == 0xC0 }
func hdrIsMSStereo(h []byte) bool      { return h[3]&0xE0 == 0x60 }
func hdrIsFreeFormat(h []byte) bool    { return h[2]&0xF0 == 0 }
func hdrIsCRC(h []byte) bool           { return h[1]&1 == 0 }
func hdrTestPadding(h []byte) bool     { return h[2]&0x2 != 0 }
func hdrTestMPEG1(h []byte) bool       { return h[1]&0x8 != 0 }
func hdrTestNotMPEG25(h []byte) bool   { return h[1]&0x10 != 0 }
func hdrTestIStereo(h []byte) bool     { return h[3]&0x10 != 0 }
func hdrTestMSStereo(h []byte) bool    { return h[3]&0x20 != 0 }
func hdrGetStereoMode(h []byte) int    { return int(h[3]>>6) & 3 }
func hdrGetStereoModeExt(h []byte) int { return int(h[3]>>4) & 3 }
func hdrGetLayer(h []byte) int         { return int(h[1]>>1) & 3 }
func hdrGetBitrate(h []byte) int       { return int(h[2] >> 4) }
func hdrGetSampleRate(h []byte) int    { return int(h[2]>>2) & 3 }
func hdrIsFrame576(h []byte) bool      { return h[1]&14 == 2 }
func hdrIsLayer1(h []byte) bool        { return h[1]&6 == 6 }

// hdrGetMySampleRate numbers the nine rates: 0 to 2 for MPEG-2.5, 3 to 5 for MPEG-2, 6 to 8 for MPEG-1.
func hdrGetMySampleRate(h []byte) int {
	return hdrGetSampleRate(h) + (int(h[1]>>3)&1+int(h[1]>>4)&1)*3
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func hdrValid(h []byte) bool {
	return h[0] == 0xff &&
		(h[1]&0xF0 == 0xf0 || h[1]&0xFE == 0xe2) &&
		hdrGetLayer(h) != 0 &&
		hdrGetBitrate(h) != 15 &&
		hdrGetSampleRate(h) != 3
}

// hdrCompare says that h2 is a valid header of the same stream as h1: the same version, layer, rate and free format.
func hdrCompare(h1, h2 []byte) bool {
	return hdrValid(h2) &&
		(h1[1]^h2[1])&0xFE == 0 &&
		(h1[2]^h2[2])&0x0C == 0 &&
		hdrIsFreeFormat(h1) == hdrIsFreeFormat(h2)
}

func hdrBitrateKbps(h []byte) int {
	return 2 * int(halfRate[b2i(hdrTestMPEG1(h))][hdrGetLayer(h)-1][hdrGetBitrate(h)])
}

func hdrSampleRateHz(h []byte) int {
	return int(sampleRates[hdrGetSampleRate(h)]) >> uint(b2i(!hdrTestMPEG1(h))) >> uint(b2i(!hdrTestNotMPEG25(h)))
}

func hdrFrameSamples(h []byte) int {
	if hdrIsLayer1(h) {
		return 384
	}
	return 1152 >> uint(b2i(hdrIsFrame576(h)))
}

func hdrFrameBytes(h []byte, freeFormatSize int) int {
	frameBytes := hdrFrameSamples(h) * hdrBitrateKbps(h) * 125 / hdrSampleRateHz(h)
	if hdrIsLayer1(h) {
		frameBytes &^= 3 // slot align
	}
	if frameBytes != 0 {
		return frameBytes
	}
	return freeFormatSize
}

func hdrPadding(h []byte) int {
	if !hdrTestPadding(h) {
		return 0
	}
	if hdrIsLayer1(h) {
		return 4
	}
	return 1
}

// l12ScaleInfo is the bit allocation and the scale factors of a frame of Layer I or II (drmp3_L12_scale_info).
type l12ScaleInfo struct {
	scf                     [3 * 64]float32
	totalBands, stereoBands uint8
	bitalloc, scfcod        [64]uint8
}

// deqL12 is the dequantizer of Layers I and II (g_deq_L12 of drmp3_L12_read_scalefactors): three steps of 2^(-1/3) for each
// number of levels. It is made by the same float divisions as the C table's DRMP3_DQ(x).
var deqL12 = func() (t [18 * 3]float32) {
	levels := [18]float32{3, 7, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 16383, 32767, 65535, 3, 5, 9}
	steps := [3]float32{9.53674316e-07, 7.56931807e-07, 6.00777173e-07}
	for i, x := range levels {
		for j, s := range steps {
			t[3*i+j] = s / x
		}
	}
	return t
}()

func l12SubbandAllocTable(hdr []byte, sci *l12ScaleInfo) []subbandAlloc {
	var alloc []subbandAlloc
	mode := hdrGetStereoMode(hdr)
	var nbands int
	stereoBands := 32
	switch mode {
	case modeMono:
		stereoBands = 0
	case modeJointStereo:
		stereoBands = hdrGetStereoModeExt(hdr)<<2 + 4
	}
	switch {
	case hdrIsLayer1(hdr):
		alloc = allocL1[:]
		nbands = 32
	case !hdrTestMPEG1(hdr):
		alloc = allocL2M2[:]
		nbands = 30
	default:
		sampleRateIdx := hdrGetSampleRate(hdr)
		kbps := hdrBitrateKbps(hdr) >> uint(b2i(mode != modeMono))
		if kbps == 0 { // free format
			kbps = 192
		}
		alloc = allocL2M1[:]
		nbands = 27
		if kbps < 56 {
			alloc = allocL2M1LowRate[:]
			nbands = 8
			if sampleRateIdx == 2 {
				nbands = 12
			}
		} else if kbps >= 96 && sampleRateIdx != 1 {
			nbands = 30
		}
	}
	sci.totalBands = uint8(nbands)
	sci.stereoBands = uint8(min(stereoBands, nbands))
	return alloc
}

func l12ReadScalefactors(bs *bitStream, pba []uint8, scfcod []uint8, bands int, scf []float32) {
	k := 0
	for i := 0; i < bands; i++ {
		var s float32
		ba := int(pba[i])
		mask := 0
		if ba != 0 {
			mask = 4 + (19>>scfcod[i])&3
		}
		for m := 4; m != 0; m >>= 1 {
			if mask&m != 0 {
				b := int(bs.getBits(6))
				s = deqL12[ba*3-6+b%3] * float32(int32(1<<21>>uint(b/3)))
			}
			scf[k] = s
			k++
		}
	}
}

func l12ReadScaleInfo(hdr []byte, bs *bitStream, sci *l12ScaleInfo) {
	subbandAllocs := l12SubbandAllocTable(hdr, sci)
	k, baBits := 0, 0
	baCodeTab := bitAllocCodes[:]
	for i := 0; i < int(sci.totalBands); i++ {
		if i == k {
			a := subbandAllocs[0]
			subbandAllocs = subbandAllocs[1:]
			k += int(a.bandCount)
			baBits = int(a.codeTabWidth)
			baCodeTab = bitAllocCodes[a.tabOffset:]
		}
		ba := baCodeTab[bs.getBits(baBits)]
		sci.bitalloc[2*i] = ba
		if i < int(sci.stereoBands) {
			ba = baCodeTab[bs.getBits(baBits)]
		}
		if sci.stereoBands != 0 {
			sci.bitalloc[2*i+1] = ba
		} else {
			sci.bitalloc[2*i+1] = 0
		}
	}
	for i := 0; i < 2*int(sci.totalBands); i++ {
		switch {
		case sci.bitalloc[i] == 0:
			sci.scfcod[i] = 6
		case hdrIsLayer1(hdr):
			sci.scfcod[i] = 2
		default:
			sci.scfcod[i] = uint8(bs.getBits(2))
		}
	}
	l12ReadScalefactors(bs, sci.bitalloc[:], sci.scfcod[:], int(sci.totalBands)*2, sci.scf[:])
	for i := int(sci.stereoBands); i < int(sci.totalBands); i++ {
		sci.bitalloc[2*i+1] = 0
	}
}

// l12DequantizeGranule reads the samples of a granule into grbuf: a group of each sub-band of the two channels, the second
// channel 576 samples after the first.
func l12DequantizeGranule(grbuf []float32, bs *bitStream, sci *l12ScaleInfo, groupSize int) int {
	for j := 0; j < 4; j++ {
		dst := groupSize * j
		choff := 576
		for i := 0; i < 2*int(sci.totalBands); i++ {
			ba := int(sci.bitalloc[i])
			if ba != 0 {
				if ba < 17 {
					half := 1<<uint(ba-1) - 1
					for k := 0; k < groupSize; k++ {
						grbuf[dst+k] = float32(int(bs.getBits(ba)) - half)
					}
				} else {
					mod := uint32(2<<uint(ba-17)) + 1         // 3, 5, 9
					code := bs.getBits(int(mod + 2 - mod>>3)) // 5, 7, 10
					for k := 0; k < groupSize; k, code = k+1, code/mod {
						grbuf[dst+k] = float32(int(code%mod) - int(mod/2))
					}
				}
			}
			dst += choff
			choff = 18 - choff
		}
	}
	return groupSize * 4
}

func l12ApplyScf384(sci *l12ScaleInfo, scf []float32, dst []float32) {
	sb := int(sci.stereoBands) * 18
	copy(dst[576+sb:576+int(sci.totalBands)*18], dst[sb:int(sci.totalBands)*18])
	for i := 0; i < int(sci.totalBands); i++ {
		d := dst[i*18:]
		s := scf[i*6:]
		for k := 0; k < 12; k++ {
			d[k] *= s[0]
			d[k+576] *= s[3]
		}
	}
}

// grInfo is the side information of a granule of one channel (drmp3_L3_gr_info).
type grInfo struct {
	sfbtab                                                     []uint8
	part23Length, bigValues, scalefacCompress                  uint16
	globalGain, blockType, mixedBlockFlag, nLongSfb, nShortSfb uint8
	tableSelect, regionCount, subblockGain                     [3]uint8
	preflag, scalefacScale, count1Table, scfsi                 uint8
}

// l3ReadSideInfo reads the side information of a frame of Layer III into gr, a granule and channel each, and returns
// main_data_begin, or -1 when the frame is not valid.
func l3ReadSideInfo(bs *bitStream, gr []grInfo, hdr []byte) int {
	var tables, scfsi uint32
	var mainDataBegin, part23Sum int
	grCount := 2
	if hdrIsMono(hdr) {
		grCount = 1
	}
	srIdx := hdrGetMySampleRate(hdr)
	if srIdx != 0 {
		srIdx--
	}
	if hdrTestMPEG1(hdr) {
		grCount *= 2
		mainDataBegin = int(bs.getBits(9))
		scfsi = bs.getBits(7 + grCount)
	} else {
		mainDataBegin = int(bs.getBits(8+grCount) >> uint(grCount))
	}
	g := 0
	for {
		gi := &gr[g]
		if hdrIsMono(hdr) {
			scfsi <<= 4
		}
		gi.part23Length = uint16(bs.getBits(12))
		part23Sum += int(gi.part23Length)
		gi.bigValues = uint16(bs.getBits(9))
		if gi.bigValues > 288 {
			return -1
		}
		gi.globalGain = uint8(bs.getBits(8))
		if hdrTestMPEG1(hdr) {
			gi.scalefacCompress = uint16(bs.getBits(4))
		} else {
			gi.scalefacCompress = uint16(bs.getBits(9))
		}
		gi.sfbtab = scfLong[srIdx][:]
		gi.nLongSfb = 22
		gi.nShortSfb = 0
		if bs.getBits(1) != 0 {
			gi.blockType = uint8(bs.getBits(2))
			if gi.blockType == 0 {
				return -1
			}
			gi.mixedBlockFlag = uint8(bs.getBits(1))
			gi.regionCount[0] = 7
			gi.regionCount[1] = 255
			if gi.blockType == shortBlockType {
				scfsi &= 0x0F0F
				if gi.mixedBlockFlag == 0 {
					gi.regionCount[0] = 8
					gi.sfbtab = scfShort[srIdx][:]
					gi.nLongSfb = 0
					gi.nShortSfb = 39
				} else {
					gi.sfbtab = scfMixed[srIdx][:]
					gi.nLongSfb = 6
					if hdrTestMPEG1(hdr) {
						gi.nLongSfb = 8
					}
					gi.nShortSfb = 30
				}
			}
			tables = bs.getBits(10)
			tables <<= 5
			gi.subblockGain[0] = uint8(bs.getBits(3))
			gi.subblockGain[1] = uint8(bs.getBits(3))
			gi.subblockGain[2] = uint8(bs.getBits(3))
		} else {
			gi.blockType = 0
			gi.mixedBlockFlag = 0
			tables = bs.getBits(15)
			gi.regionCount[0] = uint8(bs.getBits(4))
			gi.regionCount[1] = uint8(bs.getBits(3))
			gi.regionCount[2] = 255
		}
		gi.tableSelect[0] = uint8(tables >> 10)
		gi.tableSelect[1] = uint8((tables >> 5) & 31)
		gi.tableSelect[2] = uint8(tables & 31)
		if hdrTestMPEG1(hdr) {
			gi.preflag = uint8(bs.getBits(1))
		} else {
			gi.preflag = uint8(b2i(gi.scalefacCompress >= 500))
		}
		gi.scalefacScale = uint8(bs.getBits(1))
		gi.count1Table = uint8(bs.getBits(1))
		gi.scfsi = uint8((scfsi >> 12) & 15)
		scfsi <<= 4
		g++
		if grCount--; grCount == 0 {
			break
		}
	}
	if part23Sum+bs.pos > bs.limit+mainDataBegin*8 {
		return -1
	}
	return mainDataBegin
}

func l3ReadScalefactors(scf []uint8, istPos []uint8, scfSize []uint8, scfCount []uint8, bitbuf *bitStream, scfsi int) {
	o := 0
	for i := 0; i < 4 && scfCount[i] != 0; i, scfsi = i+1, scfsi*2 {
		cnt := int(scfCount[i])
		switch {
		case scfsi&8 != 0:
			copy(scf[o:o+cnt], istPos[o:o+cnt])
		case scfSize[i] == 0:
			clear(scf[o : o+cnt])
			clear(istPos[o : o+cnt])
		default:
			bits := int(scfSize[i])
			maxScf := -1
			if scfsi < 0 {
				maxScf = 1<<uint(bits) - 1
			}
			for k := 0; k < cnt; k++ {
				s := int(bitbuf.getBits(bits))
				if s == maxScf {
					istPos[o+k] = 255
				} else {
					istPos[o+k] = uint8(s)
				}
				scf[o+k] = uint8(s)
			}
		}
		o += cnt
	}
	scf[o], scf[o+1], scf[o+2] = 0, 0, 0
}

// l3LdexpQ2 multiplies y by 2^(-expQ2/4).
func l3LdexpQ2(y float32, expQ2 int) float32 {
	for {
		e := min(30*4, expQ2)
		y *= expFrac[e&3] * float32(int32(1<<30>>uint(e>>2)))
		if expQ2 -= e; expQ2 <= 0 {
			return y
		}
	}
}

func l3DecodeScalefactors(hdr []byte, istPos []uint8, bs *bitStream, gr *grInfo, scf []float32, ch int) {
	scfPartition := scfPartitions[b2i(gr.nShortSfb != 0)+b2i(gr.nLongSfb == 0)][:]
	var scfSize [4]uint8
	var iscf [40]uint8
	scfShift := int(gr.scalefacScale) + 1
	scfsi := int(gr.scfsi)
	if hdrTestMPEG1(hdr) {
		part := scfcDecode[gr.scalefacCompress]
		scfSize[0] = part >> 2
		scfSize[1] = scfSize[0]
		scfSize[2] = part & 3
		scfSize[3] = scfSize[2]
	} else {
		ist := b2i(hdrTestIStereo(hdr) && ch != 0)
		sfc := int(gr.scalefacCompress) >> uint(ist)
		k := ist * 3 * 4
		for sfc >= 0 {
			modprod := 1
			for i := 3; i >= 0; i-- {
				scfSize[i] = uint8(sfc / modprod % int(scfMod[k+i]))
				modprod *= int(scfMod[k+i])
			}
			sfc -= modprod
			k += 4
		}
		scfPartition = scfPartition[k:]
		scfsi = -16
	}
	l3ReadScalefactors(iscf[:], istPos, scfSize[:], scfPartition, bs, scfsi)

	if gr.nShortSfb != 0 {
		sh := uint(3 - scfShift)
		for i := 0; i < int(gr.nShortSfb); i += 3 {
			n := int(gr.nLongSfb) + i
			iscf[n+0] += gr.subblockGain[0] << sh
			iscf[n+1] += gr.subblockGain[1] << sh
			iscf[n+2] += gr.subblockGain[2] << sh
		}
	} else if gr.preflag != 0 {
		for i := 0; i < 10; i++ {
			iscf[11+i] += preamp[i]
		}
	}

	gainExp := int(gr.globalGain) + bitsDequantizerOut*4 - 210
	if hdrIsMSStereo(hdr) {
		gainExp -= 2
	}
	gain := l3LdexpQ2(float32(int32(1<<(maxScfi/4))), maxScfi-gainExp)
	for i := 0; i < int(gr.nLongSfb)+int(gr.nShortSfb); i++ {
		scf[i] = l3LdexpQ2(gain, int(iscf[i])<<uint(scfShift))
	}
}

func l3Pow43(x int) float32 {
	if x < 129 {
		return pow43[16+x]
	}
	mult := float32(256)
	if x < 1024 {
		mult = 16
		x <<= 3
	}
	sign := 2 * x & 64
	frac := float32((x&63)-sign) / float32((x&^63)+sign)
	return pow43[16+((x+sign)>>6)] * (1 + frac*((4.0/3)+frac*(2.0/9))) * mult
}

// huffReader is the bit cache of l3Huffman (bs_cache, bs_sh and bs_next_ptr of drmp3_L3_huffman).
type huffReader struct {
	buf   []byte
	next  int
	cache uint32
	sh    int
}

// at gives the byte at i of the buffer, or 0 past its end.
func (h *huffReader) at(i int) uint32 {
	if i < len(h.buf) {
		return uint32(h.buf[i])
	}
	return 0
}

func (h *huffReader) peek(n int) uint32 { return h.cache >> uint(32-n) }

func (h *huffReader) flush(n int) {
	h.cache <<= uint(n)
	h.sh += n
}

func (h *huffReader) check() {
	for h.sh >= 0 {
		h.cache |= h.at(h.next) << uint(h.sh)
		h.next++
		h.sh -= 8
	}
}

func (h *huffReader) pos() int { return h.next*8 - 24 + h.sh }

func l3Huffman(dst []float32, bs *bitStream, gr *grInfo, scf []float32, layer3grLimit int) {
	var one float32
	ireg, bigValCnt := 0, int(gr.bigValues)
	sfb := gr.sfbtab
	si, fi, d := 0, 0, 0
	h := huffReader{buf: bs.buf, next: bs.pos / 8}
	h.cache = (((h.at(h.next)*256+h.at(h.next+1))*256+h.at(h.next+2))*256 + h.at(h.next+3)) << uint(bs.pos&7)
	h.sh = (bs.pos & 7) - 8
	h.next += 4
	var np int

	for bigValCnt > 0 {
		tabNum := gr.tableSelect[ireg]
		sfbCnt := int(gr.regionCount[ireg])
		ireg++
		codebook := huffTabs[huffTabIndex[tabNum]:]
		linbits := int(linBits[tabNum])
		for {
			np = int(sfb[si]) / 2
			si++
			pairs := min(bigValCnt, np)
			one = scf[fi]
			fi++
			for pairs > 0 {
				w := 5
				leaf := int(codebook[h.peek(w)])
				for leaf < 0 {
					h.flush(w)
					w = leaf & 7
					leaf = int(codebook[int(h.peek(w))-(leaf>>3)])
				}
				h.flush(leaf >> 8)
				for j := 0; j < 2; j, d, leaf = j+1, d+1, leaf>>4 {
					lsb := leaf & 0x0F
					if lsb == 15 && linbits != 0 {
						lsb += int(h.peek(linbits))
						h.flush(linbits)
						h.check()
						if int32(h.cache) < 0 {
							dst[d] = -one * l3Pow43(lsb)
						} else {
							dst[d] = one * l3Pow43(lsb)
						}
					} else {
						dst[d] = pow43[16+lsb-16*int(h.cache>>31)] * one
					}
					if lsb != 0 {
						h.flush(1)
					}
				}
				h.check()
				pairs--
			}
			if bigValCnt -= np; bigValCnt <= 0 {
				break
			}
			if sfbCnt--; sfbCnt < 0 {
				break
			}
		}
	}

	codebookCount1 := huffTab32[:]
	if gr.count1Table != 0 {
		codebookCount1 = huffTab33[:]
	}
	np = 1 - bigValCnt
	for ; ; d += 4 {
		leaf := int(codebookCount1[h.peek(4)])
		if leaf&8 == 0 {
			leaf = int(codebookCount1[(leaf>>3)+int(h.cache<<4>>uint(32-(leaf&3)))])
		}
		h.flush(leaf & 7)
		if h.pos() > layer3grLimit {
			break
		}
		// DRMP3_RELOAD_SCALEFACTOR and DRMP3_DEQ_COUNT1, for each pair of the quadruple.
		stop := false
		for pair := 0; pair < 2; pair++ {
			if np--; np == 0 {
				np = int(sfb[si]) / 2
				si++
				if np == 0 {
					stop = true
					break
				}
				one = scf[fi]
				fi++
			}
			for s := 2 * pair; s < 2*pair+2; s++ {
				if leaf&(128>>uint(s)) != 0 {
					if int32(h.cache) < 0 {
						dst[d+s] = -one
					} else {
						dst[d+s] = one
					}
					h.flush(1)
				}
			}
		}
		if stop {
			break
		}
		h.check()
	}
	bs.pos = layer3grLimit
}

func l3MidsideStereo(left []float32, n int) {
	for i := 0; i < n; i++ {
		a := left[i]
		b := left[i+576]
		left[i] = a + b
		left[i+576] = a - b
	}
}

func l3IntensityStereoBand(left []float32, n int, kl, kr float32) {
	for i := 0; i < n; i++ {
		left[i+576] = left[i] * kr
		left[i] = left[i] * kl
	}
}

func l3StereoTopBand(right []float32, sfb []uint8, nbands int, maxBand *[3]int) {
	maxBand[0], maxBand[1], maxBand[2] = -1, -1, -1
	o := 0
	for i := 0; i < nbands; i++ {
		for k := 0; k < int(sfb[i]); k += 2 {
			if right[o+k] != 0 || right[o+k+1] != 0 {
				maxBand[i%3] = i
				break
			}
		}
		o += int(sfb[i])
	}
}

func l3StereoProcess(left []float32, istPos []uint8, sfb []uint8, hdr []byte, maxBand *[3]int, mpeg2Sh int) {
	mpeg1 := hdrTestMPEG1(hdr)
	maxPos := 64
	if mpeg1 {
		maxPos = 7
	}
	o := 0
	for i := 0; sfb[i] != 0; i++ {
		ipos := int(istPos[i])
		if i > maxBand[i%3] && ipos < maxPos {
			var kl, kr float32
			s := float32(1)
			if hdrTestMSStereo(hdr) {
				s = 1.41421356
			}
			if mpeg1 {
				kl = pan[2*ipos]
				kr = pan[2*ipos+1]
			} else {
				kl = 1
				kr = l3LdexpQ2(1, (ipos+1)>>1<<uint(mpeg2Sh))
				if ipos&1 != 0 {
					kl = kr
					kr = 1
				}
			}
			l3IntensityStereoBand(left[o:], int(sfb[i]), kl*s, kr*s)
		} else if hdrTestMSStereo(hdr) {
			l3MidsideStereo(left[o:], int(sfb[i]))
		}
		o += int(sfb[i])
	}
}

func l3IntensityStereo(left []float32, istPos []uint8, gr []grInfo, hdr []byte) {
	var maxBand [3]int
	nSfb := int(gr[0].nLongSfb) + int(gr[0].nShortSfb)
	maxBlocks := 1
	if gr[0].nShortSfb != 0 {
		maxBlocks = 3
	}
	l3StereoTopBand(left[576:], gr[0].sfbtab, nSfb, &maxBand)
	if gr[0].nLongSfb != 0 {
		m := max(maxBand[0], maxBand[1], maxBand[2])
		maxBand[0], maxBand[1], maxBand[2] = m, m, m
	}
	for i := 0; i < maxBlocks; i++ {
		defaultPos := 0
		if hdrTestMPEG1(hdr) {
			defaultPos = 3
		}
		itop := nSfb - maxBlocks + i
		prev := itop - maxBlocks
		if maxBand[i] >= prev {
			istPos[itop] = uint8(defaultPos)
		} else {
			istPos[itop] = istPos[prev]
		}
	}
	l3StereoProcess(left, istPos, gr[0].sfbtab, hdr, &maxBand, int(gr[1].scalefacCompress&1))
}

func l3Reorder(grbuf []float32, scratch []float32, sfb []uint8) {
	src, dst := 0, 0
	for k := 0; sfb[k] != 0; k += 3 {
		n := int(sfb[k])
		for i := 0; i < n; i, src = i+1, src+1 {
			scratch[dst] = grbuf[src]
			scratch[dst+1] = grbuf[src+n]
			scratch[dst+2] = grbuf[src+2*n]
			dst += 3
		}
		src += 2 * n
	}
	copy(grbuf, scratch[:dst])
}

func l3Antialias(grbuf []float32, nbands int) {
	for o := 0; nbands > 0; nbands, o = nbands-1, o+18 {
		g := grbuf[o:]
		for i := 0; i < 8; i++ {
			u := g[18+i]
			d := g[17-i]
			g[18+i] = u*antialias[0][i] - d*antialias[1][i]
			g[17-i] = u*antialias[1][i] + d*antialias[0][i]
		}
	}
}

func l3Dct3x9(y *[9]float32) {
	var s0, s1, s2, s3, s4, s5, s6, s7, s8, t0, t2, t4 float32

	s0, s2, s4, s6, s8 = y[0], y[2], y[4], y[6], y[8]
	t0 = s0 + s6*0.5
	s0 -= s6
	t4 = (s4 + s2) * 0.93969262
	t2 = (s8 + s2) * 0.76604444
	s6 = (s4 - s8) * 0.17364818
	s4 += s8 - s2

	s2 = s0 - s4*0.5
	y[4] = s4 + s0
	s8 = t0 - t2 + s6
	s0 = t0 - t4 + t2
	s4 = t0 + t4 - s6

	s1, s3, s5, s7 = y[1], y[3], y[5], y[7]

	s3 *= 0.86602540
	t0 = (s5 + s1) * 0.98480775
	t4 = (s5 - s7) * 0.34202014
	t2 = (s1 + s7) * 0.64278761
	s1 = (s1 - s5 - s7) * 0.86602540

	s5 = t0 - s3 - t2
	s7 = t4 - s3 - t0
	s3 = t4 + s3 - t2

	y[0] = s4 - s7
	y[1] = s2 + s1
	y[2] = s0 - s3
	y[3] = s8 + s5
	y[5] = s8 - s5
	y[6] = s0 + s3
	y[7] = s2 - s1
	y[8] = s4 + s7
}

func l3Imdct36(grbuf []float32, overlap []float32, window []float32, nbands int) {
	for j := 0; j < nbands; j++ {
		g := grbuf[18*j : 18*j+18]
		ov := overlap[9*j : 9*j+9]
		var co, si [9]float32
		co[0] = -g[0]
		si[0] = g[17]
		for i := 0; i < 4; i++ {
			si[8-2*i] = g[4*i+1] - g[4*i+2]
			co[1+2*i] = g[4*i+1] + g[4*i+2]
			si[7-2*i] = g[4*i+4] - g[4*i+3]
			co[2+2*i] = -(g[4*i+3] + g[4*i+4])
		}
		l3Dct3x9(&co)
		l3Dct3x9(&si)

		si[1] = -si[1]
		si[3] = -si[3]
		si[5] = -si[5]
		si[7] = -si[7]

		for i := 0; i < 9; i++ {
			ovl := ov[i]
			sum := co[i]*twid9[9+i] + si[i]*twid9[0+i]
			ov[i] = co[i]*twid9[0+i] - si[i]*twid9[9+i]
			g[i] = ovl*window[0+i] - sum*window[9+i]
			g[17-i] = ovl*window[9+i] + sum*window[0+i]
		}
	}
}

func l3Idct3(x0, x1, x2 float32, dst *[3]float32) {
	m1 := x1 * 0.86602540
	a1 := x0 - x2*0.5
	dst[1] = x0 + x2
	dst[0] = a1 + m1
	dst[2] = a1 - m1
}

func l3Imdct12(x []float32, dst []float32, overlap []float32) {
	var co, si [3]float32
	l3Idct3(-x[0], x[6]+x[3], x[12]+x[9], &co)
	l3Idct3(x[15], x[12]-x[9], x[6]-x[3], &si)
	si[1] = -si[1]
	for i := 0; i < 3; i++ {
		ovl := overlap[i]
		sum := co[i]*twid3[3+i] + si[i]*twid3[0+i]
		overlap[i] = co[i]*twid3[0+i] - si[i]*twid3[3+i]
		dst[i] = ovl*twid3[2-i] - sum*twid3[5-i]
		dst[5-i] = ovl*twid3[5-i] + sum*twid3[2-i]
	}
}

func l3ImdctShort(grbuf []float32, overlap []float32, nbands int) {
	for b := 0; b < nbands; b++ {
		g := grbuf[18*b : 18*b+18]
		ov := overlap[9*b : 9*b+9]
		var tmp [18]float32
		copy(tmp[:], g)
		copy(g[:6], ov[:6])
		l3Imdct12(tmp[:], g[6:], ov[6:])
		l3Imdct12(tmp[1:], g[12:], ov[6:])
		l3Imdct12(tmp[2:], ov, ov[6:])
	}
}

func l3ChangeSign(grbuf []float32) {
	for o := 18; o < 18+16*36; o += 36 {
		for i := 1; i < 18; i += 2 {
			grbuf[o+i] = -grbuf[o+i]
		}
	}
}

func l3ImdctGr(grbuf []float32, overlap []float32, blockType uint8, nLongBands int) {
	if nLongBands != 0 {
		l3Imdct36(grbuf, overlap, mdctWindow[0][:], nLongBands)
		grbuf = grbuf[18*nLongBands:]
		overlap = overlap[9*nLongBands:]
	}
	switch blockType {
	case shortBlockType:
		l3ImdctShort(grbuf, overlap, 32-nLongBands)
	case stopBlockType:
		l3Imdct36(grbuf, overlap, mdctWindow[1][:], 32-nLongBands)
	default:
		l3Imdct36(grbuf, overlap, mdctWindow[0][:], 32-nLongBands)
	}
}

func (d *frameDecoder) l3SaveReservoir() {
	s := &d.scratch
	pos := (s.bs.pos + 7) / 8
	remains := s.bs.limit/8 - pos
	if remains > maxBitReservoirBytes {
		pos += remains - maxBitReservoirBytes
		remains = maxBitReservoirBytes
	}
	if remains > 0 {
		copy(d.reservBuf[:remains], s.maindata[pos:pos+remains])
	}
	d.reserv = max(remains, 0)
}

func (d *frameDecoder) l3RestoreReservoir(bs *bitStream, mainDataBegin int) bool {
	s := &d.scratch
	frameBytes := (bs.limit - bs.pos) / 8
	bytesHave := min(d.reserv, mainDataBegin)
	copy(s.maindata[:bytesHave], d.reservBuf[max(0, d.reserv-mainDataBegin):])
	copy(s.maindata[bytesHave:bytesHave+frameBytes], bs.buf[bs.pos/8:])
	s.bs.init(s.maindata[:], bytesHave+frameBytes)
	return d.reserv >= mainDataBegin
}

func (d *frameDecoder) l3Decode(gr []grInfo, nch int) {
	s := &d.scratch
	for ch := 0; ch < nch; ch++ {
		layer3grLimit := s.bs.pos + int(gr[ch].part23Length)
		l3DecodeScalefactors(d.header[:], s.istPos[ch][:], &s.bs, &gr[ch], s.scf[:], ch)
		l3Huffman(s.grbuf[576*ch:576*ch+576], &s.bs, &gr[ch], s.scf[:], layer3grLimit)
	}

	if hdrTestIStereo(d.header[:]) {
		l3IntensityStereo(s.grbuf[:], s.istPos[1][:], gr, d.header[:])
	} else if hdrIsMSStereo(d.header[:]) {
		l3MidsideStereo(s.grbuf[:], 576)
	}

	for ch := 0; ch < nch; ch++ {
		g := &gr[ch]
		aaBands := 31
		nLongBands := 0
		if g.mixedBlockFlag != 0 {
			nLongBands = 2 << uint(b2i(hdrGetMySampleRate(d.header[:]) == 2))
		}
		buf := s.grbuf[576*ch : 576*ch+576]
		if g.nShortSfb != 0 {
			aaBands = nLongBands - 1
			l3Reorder(buf[nLongBands*18:], s.syn[:], g.sfbtab[g.nLongSfb:])
		}
		l3Antialias(buf, aaBands)
		l3ImdctGr(buf, d.mdctOverlap[ch][:], g.blockType, nLongBands)
		l3ChangeSign(buf)
	}
}

func dctII(grbuf []float32, n int) {
	for k := 0; k < n; k++ {
		var t [4][8]float32
		y := grbuf[k:]
		for i := 0; i < 8; i++ {
			x0 := y[i*18]
			x1 := y[(15-i)*18]
			x2 := y[(16+i)*18]
			x3 := y[(31-i)*18]
			t0 := x0 + x3
			t1 := x1 + x2
			t2 := (x1 - x2) * sec[3*i+0]
			t3 := (x0 - x3) * sec[3*i+1]
			t[0][i] = t0 + t1
			t[1][i] = (t0 - t1) * sec[3*i+2]
			t[2][i] = t3 + t2
			t[3][i] = (t3 - t2) * sec[3*i+2]
		}
		for i := 0; i < 4; i++ {
			x := &t[i]
			x0, x1, x2, x3, x4, x5, x6, x7 := x[0], x[1], x[2], x[3], x[4], x[5], x[6], x[7]
			xt := x0 - x7
			x0 += x7
			x7 = x1 - x6
			x1 += x6
			x6 = x2 - x5
			x2 += x5
			x5 = x3 - x4
			x3 += x4
			x4 = x0 - x3
			x0 += x3
			x3 = x1 - x2
			x1 += x2
			x[0] = x0 + x1
			x[4] = (x0 - x1) * 0.70710677
			x5 = x5 + x6
			x6 = (x6 + x7) * 0.70710677
			x7 = x7 + xt
			x3 = (x3 + x4) * 0.70710677
			x5 -= x7 * 0.198912367 // rotate by PI/8
			x7 += x5 * 0.382683432
			x5 -= x7 * 0.198912367
			x0 = xt - x6
			xt += x6
			x[1] = (xt + x7) * 0.50979561
			x[2] = (x4 + x3) * 0.54119611
			x[3] = (x0 - x5) * 0.60134488
			x[5] = (x0 + x5) * 0.89997619
			x[6] = (x4 - x3) * 1.30656302
			x[7] = (xt - x7) * 2.56291556
		}
		o := 0
		for i := 0; i < 7; i, o = i+1, o+4*18 {
			y[o+0*18] = t[0][i]
			y[o+1*18] = t[2][i] + t[3][i] + t[3][i+1]
			y[o+2*18] = t[1][i] + t[1][i+1]
			y[o+3*18] = t[2][i+1] + t[3][i] + t[3][i+1]
		}
		y[o+0*18] = t[0][7]
		y[o+1*18] = t[2][7] + t[3][7]
		y[o+2*18] = t[1][7]
		y[o+3*18] = t[3][7]
	}
}

// scalePCM turns a sample of the synthesis into one of -1 to 1 (drmp3d_scale_pcm with DR_MP3_FLOAT_OUTPUT).
func scalePCM(sample float32) float32 { return sample * (1.0 / 32768.0) }

func synthPair(pcm []float32, nch int, z []float32) {
	var a float32
	a = (z[14*64] - z[0]) * 29
	a += (z[1*64] + z[13*64]) * 213
	a += (z[12*64] - z[2*64]) * 459
	a += (z[3*64] + z[11*64]) * 2037
	a += (z[10*64] - z[4*64]) * 5153
	a += (z[5*64] + z[9*64]) * 6574
	a += (z[8*64] - z[6*64]) * 37489
	a += z[7*64] * 75038
	pcm[0] = scalePCM(a)

	z = z[2:]
	a = z[14*64] * 104
	a += z[12*64] * 1567
	a += z[10*64] * 9727
	a += z[8*64] * 64019
	a += z[6*64] * -9975
	a += z[4*64] * -45
	a += z[2*64] * 146
	a += z[0*64] * -5
	pcm[16*nch] = scalePCM(a)
}

// synth makes 64 samples of each channel from xl (and xr, 576 after it), lins being the state of the filter.
func synth(xl []float32, dstl []float32, nch int, lins []float32) {
	xr := xl[576*(nch-1):]
	dstr := dstl[nch-1:]
	const zlin = 15 * 64
	w := 0

	lins[zlin+4*15] = xl[18*16]
	lins[zlin+4*15+1] = xr[18*16]
	lins[zlin+4*15+2] = xl[0]
	lins[zlin+4*15+3] = xr[0]

	lins[zlin+4*31] = xl[1+18*16]
	lins[zlin+4*31+1] = xr[1+18*16]
	lins[zlin+4*31+2] = xl[1]
	lins[zlin+4*31+3] = xr[1]

	synthPair(dstr, nch, lins[4*15+1:])
	synthPair(dstr[32*nch:], nch, lins[4*15+64+1:])
	synthPair(dstl, nch, lins[4*15:])
	synthPair(dstl[32*nch:], nch, lins[4*15+64:])

	for i := 14; i >= 0; i-- {
		var a, b [4]float32

		lins[zlin+4*i] = xl[18*(31-i)]
		lins[zlin+4*i+1] = xr[18*(31-i)]
		lins[zlin+4*i+2] = xl[1+18*(31-i)]
		lins[zlin+4*i+3] = xr[1+18*(31-i)]
		lins[zlin+4*(i+16)] = xl[1+18*(1+i)]
		lins[zlin+4*(i+16)+1] = xr[1+18*(1+i)]
		lins[zlin+4*(i-16)+2] = xl[18*(1+i)]
		lins[zlin+4*(i-16)+3] = xr[18*(1+i)]

		// DRMP3_S0(0) DRMP3_S2(1) DRMP3_S1(2) DRMP3_S2(3) DRMP3_S1(4) DRMP3_S2(5) DRMP3_S1(6) DRMP3_S2(7)
		for k := 0; k < 8; k++ {
			w0 := synthWindow[w]
			w1 := synthWindow[w+1]
			w += 2
			vz := lins[zlin+4*i-k*64:]
			vy := lins[zlin+4*i-(15-k)*64:]
			for j := 0; j < 4; j++ {
				switch {
				case k == 0:
					b[j] = vz[j]*w1 + vy[j]*w0
					a[j] = vz[j]*w0 - vy[j]*w1
				case k&1 == 0:
					b[j] += vz[j]*w1 + vy[j]*w0
					a[j] += vz[j]*w0 - vy[j]*w1
				default:
					b[j] += vz[j]*w1 + vy[j]*w0
					a[j] += vy[j]*w1 - vz[j]*w0
				}
			}
		}

		dstr[(15-i)*nch] = scalePCM(a[1])
		dstr[(17+i)*nch] = scalePCM(b[1])
		dstl[(15-i)*nch] = scalePCM(a[0])
		dstl[(17+i)*nch] = scalePCM(b[0])
		dstr[(47-i)*nch] = scalePCM(a[3])
		dstr[(49+i)*nch] = scalePCM(b[3])
		dstl[(47-i)*nch] = scalePCM(a[2])
		dstl[(49+i)*nch] = scalePCM(b[2])
	}
}

func synthGranule(qmfState []float32, grbuf []float32, nbands int, nch int, pcm []float32, lins []float32) {
	for i := 0; i < nch; i++ {
		dctII(grbuf[576*i:], nbands)
	}
	copy(lins[:15*64], qmfState[:15*64])
	for i := 0; i < nbands; i += 2 {
		synth(grbuf[i:], pcm[32*nch*i:], nch, lins[i*64:])
	}
	if nch == 1 {
		for i := 0; i < 15*64; i += 2 {
			qmfState[i] = lins[nbands*64+i]
		}
	} else {
		copy(qmfState[:15*64], lins[nbands*64:nbands*64+15*64])
	}
}

func hdrIsNull(h []byte) bool { return h[0] == 0 && h[1] == 0 && h[2] == 0 && h[3] == 0 }

// hdrIsID3v1 says that a whole ID3v1 tag ends the data there, so that a "TAG" in the samples is not taken for the end.
func hdrIsID3v1(h []byte, bytesLeft int) bool {
	return bytesLeft == 128 && h[0] == 'T' && h[1] == 'A' && h[2] == 'G'
}

func hdrIsNullOrTag(h []byte, bytesLeft int) bool { return hdrIsNull(h) || hdrIsID3v1(h, bytesLeft) }

// matchFrame says that the frames after the one at the start of hdr follow it: up to maxFrameSyncMatches of them.
func matchFrame(hdr []byte, frameBytes int) bool {
	mp3Bytes := len(hdr)
	i := 0
	for nmatch := 0; nmatch < maxFrameSyncMatches; nmatch++ {
		i += hdrFrameBytes(hdr[i:], frameBytes) + hdrPadding(hdr[i:])
		if i+hdrSize > mp3Bytes {
			return nmatch > 0
		}
		if hdrIsNullOrTag(hdr[i:], mp3Bytes-i) {
			return nmatch > 0
		}
		if !hdrCompare(hdr, hdr[i:]) {
			return false
		}
	}
	return true
}

// findFrame finds the first frame of mp3 that the frames after it confirm, and returns where it starts and how long it is
// with its padding (0 when there is none).
func findFrame(mp3 []byte, freeFormatBytes *int) (int, int) {
	mp3Bytes := len(mp3)
	for i := 0; i < mp3Bytes-hdrSize; i++ {
		h := mp3[i:]
		if !hdrValid(h) {
			continue
		}
		frameBytes := hdrFrameBytes(h, *freeFormatBytes)
		frameAndPadding := frameBytes + hdrPadding(h)

		for k := hdrSize; frameBytes == 0 && k < maxFreeFormatFrameSize && i+2*k < mp3Bytes-hdrSize; k++ {
			if hdrCompare(h, h[k:]) {
				fb := k - hdrPadding(h)
				nextfb := fb + hdrPadding(h[k:])
				if i+k+nextfb+hdrSize > mp3Bytes || !hdrCompare(h, h[k+nextfb:]) {
					continue
				}
				frameAndPadding = k
				frameBytes = fb
				*freeFormatBytes = fb
			}
		}

		if (frameBytes != 0 && i+frameAndPadding <= mp3Bytes && matchFrame(h, frameBytes)) ||
			(i == 0 && frameAndPadding == mp3Bytes) {
			return i, frameAndPadding
		}
		*freeFormatBytes = 0
	}
	return mp3Bytes, 0
}

// scratch is what a frame needs while it is decoded (drmp3dec_scratch).
type scratch struct {
	bs       bitStream
	maindata [maxBitReservoirBytes + maxL3FramePayloadBytes]byte
	grInfo   [4]grInfo
	grbuf    [2 * 576]float32
	scf      [40]float32
	syn      [(18 + 15) * 2 * 32]float32
	istPos   [2][39]uint8
}

// frameDecoder decodes one frame after another, keeping what goes from one to the next: the overlap of the IMDCT, the state of
// the synthesis filter, the bit reservoir and the header of the stream (drmp3dec).
type frameDecoder struct {
	mdctOverlap     [2][9 * 32]float32
	qmfState        [15 * 2 * 32]float32
	reserv          int
	freeFormatBytes int
	header          [4]byte
	reservBuf       [maxBitReservoirBytes]byte
	scratch         scratch
}

// reset makes the next frame start a stream (drmp3dec_init).
func (d *frameDecoder) reset() { d.header[0] = 0 }

// decodeFrame decodes the first frame of mp3 into pcm (which has room for maxSamplesPerFrame samples) and returns the number of
// frames of samples it made: 0 when it found no frame, or a frame of Layer III whose bit reservoir is not there (after a seek), or
// one that is not valid. info.frameBytes says how much of mp3 it consumed; 0 means that it needs more data
// (drmp3dec_decode_frame).
func (d *frameDecoder) decodeFrame(mp3 []byte, pcm []float32) (int, frameInfo) {
	var info frameInfo
	mp3Bytes := len(mp3)
	i, frameSize, success := 0, 0, true

	d.scratch.istPos = [2][39]uint8{}

	if mp3Bytes > 4 && d.header[0] == 0xff && hdrCompare(d.header[:], mp3) {
		frameSize = hdrFrameBytes(mp3, d.freeFormatBytes) + hdrPadding(mp3)
		if frameSize != mp3Bytes && (frameSize+hdrSize > mp3Bytes || !hdrCompare(mp3, mp3[frameSize:])) {
			frameSize = 0
		}
		// Deviation: a frame shorter than its header (a free-format size of 0 that a damaged stream leaves) is not one; the C
		// code would read before the frame.
		if frameSize < hdrSize {
			frameSize = 0
		}
	}
	if frameSize == 0 {
		*d = frameDecoder{}
		i, frameSize = findFrame(mp3, &d.freeFormatBytes)
		if frameSize == 0 || i+frameSize > mp3Bytes {
			info.frameBytes = i
			return 0, info
		}
	}

	hdr := mp3[i : i+frameSize]
	copy(d.header[:], hdr)
	info.frameBytes = i + frameSize
	info.skipped = i
	info.channels = 2
	if hdrIsMono(hdr) {
		info.channels = 1
	}
	info.sampleRate = hdrSampleRateHz(hdr)
	info.layer = 4 - hdrGetLayer(hdr)
	info.bitrateKbps = hdrBitrateKbps(hdr)

	var bsFrame bitStream
	bsFrame.init(hdr[hdrSize:], frameSize-hdrSize)
	if hdrIsCRC(hdr) {
		bsFrame.getBits(16)
	}

	if info.layer == 3 {
		mainDataBegin := l3ReadSideInfo(&bsFrame, d.scratch.grInfo[:], hdr)
		if mainDataBegin < 0 || bsFrame.pos > bsFrame.limit {
			d.reset()
			return 0, info
		}
		success = d.l3RestoreReservoir(&bsFrame, mainDataBegin)
		if success {
			grans := 1
			if hdrTestMPEG1(hdr) {
				grans = 2
			}
			for igr := 0; igr < grans; igr++ {
				d.scratch.grbuf = [2 * 576]float32{}
				d.l3Decode(d.scratch.grInfo[igr*info.channels:], info.channels)
				synthGranule(d.qmfState[:], d.scratch.grbuf[:], 18, info.channels, pcm[576*info.channels*igr:], d.scratch.syn[:])
			}
		}
		d.l3SaveReservoir()
	} else {
		var sci l12ScaleInfo
		l12ReadScaleInfo(hdr, &bsFrame, &sci)
		d.scratch.grbuf = [2 * 576]float32{}
		out := 0
		for i, igr := 0, 0; igr < 3; igr++ {
			if i += l12DequantizeGranule(d.scratch.grbuf[i:], &bsFrame, &sci, info.layer|1); i == 12 {
				i = 0
				l12ApplyScf384(&sci, sci.scf[igr:], d.scratch.grbuf[:])
				synthGranule(d.qmfState[:], d.scratch.grbuf[:], 12, info.channels, pcm[out:], d.scratch.syn[:])
				d.scratch.grbuf = [2 * 576]float32{}
				out += 384 * info.channels
			}
			if bsFrame.pos > bsFrame.limit {
				d.reset()
				return 0, info
			}
		}
	}
	if !success {
		return 0, info
	}
	return hdrFrameSamples(d.header[:]), info
}
