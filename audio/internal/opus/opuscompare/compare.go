// Package opuscompare is opus_compare of libopus at 48 kHz: the metric that says whether an Opus decoder's output is close enough
// to a reference's (RFC 8251's test vectors are checked with it). The tests of audio/internal/opus and audio/ogg use it.
//
// Code ported from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE): the metric of src/opus_compare.c. Changed: translated
// to Go, the files given as samples, the result returned in place of printed; the metric and its threshold are unchanged.
package opuscompare

import "math"

const (
	compareBands   = 21
	compareFreqs   = 240
	compareWinSize = 480
	compareWinStep = 120
)

// compareBandEdges are BANDS: the bands of CELT, in bins of the comparison's window.
var compareBandEdges = [compareBands + 1]int{0, 2, 4, 6, 8, 10, 12, 14, 16, 20, 24, 28, 32, 40, 48, 56, 68, 80, 96, 120, 156, 200}

// bandEnergy is band_energy.
func bandEnergy(out, ps []float32, bands []int, nbands int, in []float32, nchannels, nframes, windowSz, step, downsample int) {
	window := make([]float32, windowSz)
	c := make([]float32, windowSz)
	s := make([]float32, windowSz)
	x := make([]float32, nchannels*windowSz)
	psSz := windowSz / 2
	const pi = float32(3.14159265)
	for xj := range windowSz {
		window[xj] = 0.5 - 0.5*float32(math.Cos(float64((2*pi/float32(windowSz-1))*float32(xj))))
	}
	for xj := range windowSz {
		c[xj] = float32(math.Cos(float64((2 * pi / float32(windowSz)) * float32(xj))))
	}
	for xj := range windowSz {
		s[xj] = float32(math.Sin(float64((2 * pi / float32(windowSz)) * float32(xj))))
	}
	for xi := range nframes {
		for ci := range nchannels {
			for xk := range windowSz {
				x[ci*windowSz+xk] = window[xk] * in[(xi*step+xk)*nchannels+ci]
			}
		}
		xj := 0
		for bi := range nbands {
			var p [2]float32
			for ; xj < bands[bi+1]; xj++ {
				for ci := range nchannels {
					var re, im float32
					ti := 0
					for xk := range windowSz {
						re += c[ti] * x[ci*windowSz+xk]
						im -= s[ti] * x[ci*windowSz+xk]
						ti += xj
						if ti >= windowSz {
							ti -= windowSz
						}
					}
					re *= float32(downsample)
					im *= float32(downsample)
					ps[(xi*psSz+xj)*nchannels+ci] = re*re + im*im + 100000
					p[ci] += ps[(xi*psSz+xj)*nchannels+ci]
				}
			}
			if out != nil {
				out[(xi*nbands+bi)*nchannels] = p[0] / float32(bands[bi+1]-bands[bi])
				if nchannels == 2 {
					out[(xi*nbands+bi)*nchannels+1] = p[1] / float32(bands[bi+1]-bands[bi])
				}
			}
		}
	}
}

// Compare is opus_compare's main at 48 kHz: ref is the reference's stereo output, out the decoder's output of nchannels
// channels (a mono output is compared with the mix of the reference's two channels). It returns the quality metric, which passes
// at 0 or more, and the internal weighted error; ok is false when the lengths do not match.
func Compare(ref, out []int16, nchannels int) (q float64, weighted float64, ok bool) {
	xlength := len(ref) / 2
	x := make([]float32, 2*xlength)
	for i, v := range ref[:2*xlength] {
		x[i] = float32(v)
	}
	if nchannels == 1 {
		for xi := range xlength {
			x[xi] = float32(.5 * (float64(x[2*xi]) + float64(x[2*xi+1])))
		}
	}
	ylength := len(out) / nchannels
	y := make([]float32, nchannels*ylength)
	for i, v := range out[:nchannels*ylength] {
		y[i] = float32(v)
	}
	if xlength != ylength || xlength < compareWinSize {
		return 0, 0, false
	}
	ybands, yfreqs := compareBands, compareFreqs
	nframes := (xlength - compareWinSize + compareWinStep) / compareWinStep
	xb := make([]float32, nframes*compareBands*nchannels)
	bigX := make([]float32, nframes*compareFreqs*nchannels)
	bigY := make([]float32, nframes*yfreqs*nchannels)
	bandEnergy(xb, bigX, compareBandEdges[:], compareBands, x, nchannels, nframes, compareWinSize, compareWinStep, 1)
	bandEnergy(nil, bigY, compareBandEdges[:], ybands, y, nchannels, nframes, compareWinSize, compareWinStep, 1)
	for xi := range nframes {
		for bi := 1; bi < compareBands; bi++ {
			for ci := range nchannels {
				xb[(xi*compareBands+bi)*nchannels+ci] += 0.1 * xb[(xi*compareBands+bi-1)*nchannels+ci]
			}
		}
		for bi := compareBands - 1; bi > 0; {
			bi--
			for ci := range nchannels {
				xb[(xi*compareBands+bi)*nchannels+ci] += 0.03 * xb[(xi*compareBands+bi+1)*nchannels+ci]
			}
		}
		if xi > 0 {
			for bi := range compareBands {
				for ci := range nchannels {
					xb[(xi*compareBands+bi)*nchannels+ci] += 0.5 * xb[((xi-1)*compareBands+bi)*nchannels+ci]
				}
			}
		}
		if nchannels == 2 {
			for bi := range compareBands {
				l := xb[(xi*compareBands+bi)*nchannels+0]
				r := xb[(xi*compareBands+bi)*nchannels+1]
				xb[(xi*compareBands+bi)*nchannels+0] += 0.01 * r
				xb[(xi*compareBands+bi)*nchannels+1] += 0.01 * l
			}
		}
		for bi := range ybands {
			for xj := compareBandEdges[bi]; xj < compareBandEdges[bi+1]; xj++ {
				for ci := range nchannels {
					bigX[(xi*compareFreqs+xj)*nchannels+ci] += 0.1 * xb[(xi*compareBands+bi)*nchannels+ci]
					bigY[(xi*yfreqs+xj)*nchannels+ci] += 0.1 * xb[(xi*compareBands+bi)*nchannels+ci]
				}
			}
		}
	}
	for bi := range ybands {
		for xj := compareBandEdges[bi]; xj < compareBandEdges[bi+1]; xj++ {
			for ci := range nchannels {
				xtmp := bigX[xj*nchannels+ci]
				ytmp := bigY[xj*nchannels+ci]
				for xi := 1; xi < nframes; xi++ {
					xtmp2 := bigX[(xi*compareFreqs+xj)*nchannels+ci]
					ytmp2 := bigY[(xi*yfreqs+xj)*nchannels+ci]
					bigX[(xi*compareFreqs+xj)*nchannels+ci] += xtmp
					bigY[(xi*yfreqs+xj)*nchannels+ci] += ytmp
					xtmp = xtmp2
					ytmp = ytmp2
				}
			}
		}
	}
	maxCompare := compareBandEdges[compareBands]
	var errSum float64
	for xi := range nframes {
		var ef float64
		for bi := range ybands {
			var eb float64
			for xj := compareBandEdges[bi]; xj < compareBandEdges[bi+1] && xj < maxCompare; xj++ {
				for ci := range nchannels {
					re := bigY[(xi*yfreqs+xj)*nchannels+ci] / bigX[(xi*compareFreqs+xj)*nchannels+ci]
					im := float32(float64(re) - math.Log(float64(re)) - 1)
					// Less sensitive around the SILK/CELT cross-over, for the freedom of the filters.
					if xj >= 79 && xj <= 81 {
						im *= 0.1
					}
					if xj == 80 {
						im *= 0.1
					}
					eb += float64(im)
				}
			}
			eb /= float64((compareBandEdges[bi+1] - compareBandEdges[bi]) * nchannels)
			ef += eb * eb
		}
		ef /= compareBands
		ef *= ef
		errSum += ef * ef
	}
	weighted = math.Pow(errSum/float64(nframes), 1.0/16)
	q = 100 * (1 - 0.5*math.Log(1+weighted)/math.Log(1.13))
	return q, weighted, true
}
