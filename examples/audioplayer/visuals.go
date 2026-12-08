package main

import (
	"math"
	"sync"
	"time"

	"github.com/rm4n0s/glutter/foundation"
)

// The look of the spectrum.
const (
	fftSize   = 2048
	bandCount = 48
	lowHz     = 40.0
	highHz    = 16000.0
	// floorDB is the level of an empty bar; a full-scale sine is 0 dB.
	floorDB = -72.0
	// fall is how fast a bar falls, in heights a second; a peak mark holds for peakHold and then falls at peakFall.
	fall     = 1.6
	peakHold = 500 * time.Millisecond
	peakFall = 0.8
	// scopeTime is how much of the wave the oscilloscope shows.
	scopeTime = 20 * time.Millisecond
)

// visuals is what the painters draw, which the ticker of the player brings up to date at each frame: the spectrum's bars and their
// peak marks, the wave at the playhead, and where the playhead is. Its buffers are made once, so a frame allocates nothing. It is a
// Listenable: the painters repaint when it notifies, without a rebuild.
type visuals struct {
	foundation.ChangeNotifier

	fft     *fft
	samples []float32
	power   []float64
	// edges are the bins where each band starts, bandCount+1 of them.
	edges []int
	rate  int

	bars, peaks []float64
	held        []time.Duration // how long each peak mark has held
	scope       []float32       // the wave from a rising zero crossing, scopeFrames long
	scopeFrames int
	// scopeGain makes a quiet wave as tall as a loud one: it eases towards 0.9 over the peak of the wave, at most 8.
	scopeGain float64

	// position and frames are where the playhead is in the track and how long it is; dragging is set while the wave is dragged,
	// and dragAt is then the frame under the finger.
	position, frames int64
	dragging         bool
	dragAt           int64
	last             time.Duration
}

func newVisuals() *visuals {
	v := &visuals{
		fft:     newFFT(fftSize),
		samples: make([]float32, fftSize),
		power:   make([]float64, fftSize/2),
		edges:   make([]int, bandCount+1),
		bars:    make([]float64, bandCount),
		peaks:   make([]float64, bandCount),
		held:    make([]time.Duration, bandCount),
		scope:   make([]float32, 0, fftSize),
	}
	v.setRate(44100)
	return v
}

// setRate sets the rate of the track, which places the bands on the bins of the transform and sets the length of the oscilloscope's
// wave.
func (v *visuals) setRate(rate int) {
	if rate == v.rate {
		return
	}
	v.rate = rate
	top := math.Min(highHz, float64(rate)/2*0.95)
	binHz := float64(rate) / fftSize
	for i := range v.edges {
		f := lowHz * math.Pow(top/lowHz, float64(i)/bandCount)
		v.edges[i] = max(1, int(math.Round(f/binHz)))
	}
	// A band narrower than a bin takes the next bin.
	for i := 1; i < len(v.edges); i++ {
		v.edges[i] = max(v.edges[i], v.edges[i-1]+1)
	}
	v.scopeFrames = min(int(float64(rate)*scopeTime.Seconds()), fftSize/2)
}

// clear empties the bars and the wave, for a track that starts.
func (v *visuals) clear() {
	clear(v.bars)
	clear(v.peaks)
	clear(v.held)
	v.scope = v.scope[:0]
	v.scopeGain = 0
	v.last = 0
}

// update brings the visuals to the frame at, with the samples before it from src, elapsed being the time of the ticker. It does
// not allocate.
func (v *visuals) update(at int64, elapsed time.Duration, src func(at int64, out []float32)) {
	dt := elapsed - v.last
	if v.last == 0 || dt < 0 || dt > 200*time.Millisecond {
		dt = 16 * time.Millisecond
	}
	v.last = elapsed
	v.position = at
	src(at, v.samples)
	v.fft.power(v.samples, v.power)
	for b := 0; b < bandCount; b++ {
		lo, hi := v.edges[b], min(v.edges[b+1], len(v.power))
		p := 0.0
		for i := lo; i < hi; i++ {
			p = math.Max(p, v.power[i])
		}
		v.setBar(b, levelOf(p), dt)
	}
	v.updateScope(dt)
	v.NotifyListeners()
}

// setBar moves bar b to a level: up at once, down at the rate of fall; its peak mark follows.
func (v *visuals) setBar(b int, level float64, dt time.Duration) {
	if level >= v.bars[b] {
		v.bars[b] = level
	} else {
		v.bars[b] = math.Max(level, v.bars[b]-fall*dt.Seconds())
	}
	switch {
	case v.bars[b] >= v.peaks[b]:
		v.peaks[b], v.held[b] = v.bars[b], 0
	case v.held[b] < peakHold:
		v.held[b] += dt
	default:
		v.peaks[b] = math.Max(v.bars[b], v.peaks[b]-peakFall*dt.Seconds())
	}
}

// levelOf is the height of a bar, 0 to 1, of a power: decibels from floorDB to 0.
func levelOf(power float64) float64 {
	if power <= 0 {
		return 0
	}
	db := 10 * math.Log10(power)
	return math.Min(1, math.Max(0, (db-floorDB)/-floorDB))
}

// updateScope takes the wave of the oscilloscope from the end of the samples: it starts at the last rising zero crossing that leaves
// a whole wave after it, so that a steady tone stands still.
func (v *visuals) updateScope(dt time.Duration) {
	n := v.scopeFrames
	end := len(v.samples) - n
	start := end
	for i := end; i > end-n && i > 0; i-- {
		if v.samples[i-1] < 0 && v.samples[i] >= 0 {
			start = i
			break
		}
	}
	v.scope = append(v.scope[:0], v.samples[start:start+n]...)
	peak := float32(0)
	for _, x := range v.scope {
		peak = max(peak, x, -x)
	}
	target := math.Min(0.9/math.Max(float64(peak), 0.9/8), 8)
	if v.scopeGain == 0 {
		v.scopeGain = target
	}
	v.scopeGain += (target - v.scopeGain) * math.Min(1, dt.Seconds()*4)
}

// shown is the frame that the wave's playhead shows: under the finger while the wave is dragged.
func (v *visuals) shown() int64 {
	if v.dragging {
		return v.dragAt
	}
	return v.position
}

// waveColumns is how many columns the wave of a track is made of; the painter spreads them over its width.
const waveColumns = 600

// wave is the shape of a whole track, made on a goroutine from a second decoder: for each column the smallest and the largest sample
// of its frames, mixed to one channel. done counts the columns made, which the painter shows as they come.
type wave struct {
	mu       sync.Mutex
	low, top []float32
	done     int
}

func newWave() *wave {
	return &wave{low: make([]float32, waveColumns), top: make([]float32, waveColumns)}
}

// column returns column i, and false when it is not made yet.
func (w *wave) column(i int) (low, top float32, ok bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if i >= w.done {
		return 0, 0, false
	}
	return w.low[i], w.top[i], true
}

// set makes columns from done on.
func (w *wave) set(from int, low, top []float32) {
	w.mu.Lock()
	copy(w.low[from:], low)
	copy(w.top[from:], top)
	w.done = from + len(low)
	w.mu.Unlock()
}
