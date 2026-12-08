// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the decoding of the band energies of
// celt/quant_bands.c (unquant_coarse_energy, unquant_fine_energy, unquant_energy_finalise; RFC 6716 §4.3.2). Changed: translated to
// Go, floating point only, without the extra precision of the QEXT extension.

package opus

// eMeans is eMeans (the floating-point one): the mean energy of each band, in log2 units.
var eMeans = [25]float32{
	6.437500, 6.250000, 5.750000, 5.312500, 5.062500,
	4.812500, 4.500000, 4.375000, 4.875000, 4.687500,
	4.562500, 4.437500, 4.875000, 4.625000, 4.312500,
	4.500000, 4.375000, 4.625000, 4.750000, 4.437500,
	3.750000, 3.750000, 3.750000, 3.750000, 3.750000,
}

var (
	predCoef  = [4]float32{29440 / 32768., 26112 / 32768., 21248 / 32768., 16384 / 32768.}
	betaCoef  = [4]float32{30147 / 32768., 22282 / 32768., 12124 / 32768., 6554 / 32768.}
	betaIntra = float32(4915 / 32768.)
	// smallEnergyICDF is small_energy_icdf.
	smallEnergyICDF = []uint8{2, 1, 0}
)

// unquantCoarseEnergy is unquant_coarse_energy.
func unquantCoarseEnergy(start, end int, oldEBands []float32, intra bool, dec *rangeDecoder, c, lm int) {
	in := 0
	if intra {
		in = 1
	}
	probModel := eProbModel[lm*84+in*42:]
	var prev [2]float32
	var coef, beta float32
	if intra {
		coef = 0
		beta = betaIntra
	} else {
		beta = betaCoef[lm]
		coef = predCoef[lm]
	}
	budget := int32(dec.storage * 8)
	for i := start; i < end; i++ {
		for ch := range c {
			var qi int
			tell := int32(dec.tell())
			switch {
			case budget-tell >= 15:
				pi := 2 * min(i, 20)
				qi = dec.laplace(uint32(probModel[pi])<<7, int(probModel[pi+1])<<6)
			case budget-tell >= 2:
				qi = dec.icdf(smallEnergyICDF, 2)
				qi = (qi >> 1) ^ -(qi & 1)
			case budget-tell >= 1:
				qi = 0
				if dec.bitLogp(1) {
					qi = -1
				}
			default:
				qi = -1
			}
			q := float32(qi)
			k := i + ch*modeNbEBands
			oldEBands[k] = max(-9, oldEBands[k])
			tmp := coef*oldEBands[k] + prev[ch] + q
			oldEBands[k] = tmp
			prev[ch] = prev[ch] + q - beta*q
		}
	}
}

// unquantFineEnergy is unquant_fine_energy (prev_quant is NULL without QEXT).
func unquantFineEnergy(start, end int, oldEBands []float32, extraQuant []int, dec *rangeDecoder, c int) {
	for i := start; i < end; i++ {
		extra := extraQuant[i]
		if extra <= 0 {
			continue
		}
		if dec.tell()+c*extra > int(dec.storage)*8 {
			continue
		}
		for ch := range c {
			q2 := dec.bits(uint(extra))
			offset := (float32(q2)+.5)*float32(int32(1)<<(14-extra))*(1./16384) - .5
			offset *= float32(int32(1)<<14) * (1. / 16384)
			oldEBands[i+ch*modeNbEBands] += offset
		}
	}
}

// unquantEnergyFinalise is unquant_energy_finalise.
func unquantEnergyFinalise(start, end int, oldEBands []float32, fineQuant, finePriority []int, bitsLeft int, dec *rangeDecoder, c int) {
	for prio := range 2 {
		for i := start; i < end && bitsLeft >= c; i++ {
			if fineQuant[i] >= maxFineBits || finePriority[i] != prio {
				continue
			}
			for ch := range c {
				q2 := dec.bits(1)
				offset := (float32(q2) - .5) * float32(int32(1)<<(14-fineQuant[i]-1)) * (1. / 16384)
				if oldEBands != nil {
					oldEBands[i+ch*modeNbEBands] += offset
				}
				bitsLeft--
			}
		}
	}
}
