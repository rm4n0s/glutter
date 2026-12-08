// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the static CELT mode of 48 kHz with frames of up to
// 960 samples (mode48000_960_120 of celt/static_modes_float.h, struct OpusCustomMode of celt/modes.h). Changed: translated to Go;
// only this mode, which every Opus stream uses.

package opus

// The constants of the 48 kHz mode.
const (
	modeOverlap      = 120 // overlap
	modeNbEBands     = 21  // nbEBands
	modeEffEBands    = 21  // effEBands
	modeMaxLM        = 3   // maxLM
	modeShortMdct    = 120 // shortMdctSize
	modeNbAlloc      = 11  // nbAllocVectors
	modeNbShortMdcts = 8   // nbShortMdcts
)

// preemph is the mode's preemph: the de-emphasis filter's coefficient first.
var preemph = [4]float32{0.85000610, 0.0, 1.0, 1.0}

// eBands is the mode's eBands (eband5ms): the edges of the bands in units of the shortest MDCT's bins.
var eBands = eband5ms[:]

// pulseCache is the mode's PulseCache.
type pulseCache struct {
	index []int16
	bits  []uint8
	caps  []uint8
}

var cache = pulseCache{index: cacheIndex50[:], bits: cacheBits50[:], caps: cacheCaps50[:]}
