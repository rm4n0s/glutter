package main

import (
	"math"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/ui"
)

// colors are the colors of the painters, from the theme.
type colors struct {
	played, rest, head, bar, barTop, peak, line, grid ui.Color
}

// wavePainter draws the wave of a track: a bar for each column from its smallest to its largest sample, the part played in the
// played color, and the playhead. It repaints when the visuals notify (each frame while the sound plays).
type wavePainter struct {
	rendering.CustomPainterBase
	vis    *visuals
	wave   *wave
	colors colors
	paint  *ui.Paint
}

func newWavePainter(vis *visuals, w *wave, c colors) *wavePainter {
	return &wavePainter{CustomPainterBase: rendering.NewCustomPainterBase(vis), vis: vis, wave: w, colors: c, paint: ui.NewPaint()}
}

// Paint draws the columns that are made and the playhead.
func (p *wavePainter) Paint(canvas *ui.Canvas, size ui.Size) {
	mid := size.Height / 2
	head := 0.0
	if p.vis.frames > 0 {
		head = float64(p.vis.shown()) / float64(p.vis.frames) * size.Width
	}
	colWidth := size.Width / waveColumns
	p.paint.SetStyle(ui.PaintingStyleFill)
	for i := 0; i < waveColumns; i++ {
		low, top, ok := p.wave.column(i)
		if !ok {
			break
		}
		x := float64(i) * colWidth
		p.paint.SetColor(p.colors.rest)
		if x < head {
			p.paint.SetColor(p.colors.played)
		}
		h0 := mid - float64(top)*mid
		h1 := mid - float64(low)*mid
		if h1-h0 < 1 {
			h0, h1 = mid-0.5, mid+0.5
		}
		canvas.DrawRect(ui.NewRectFromLTRB(x, h0, x+math.Max(colWidth-1, 1), h1), p.paint)
	}
	p.paint.SetColor(p.colors.head)
	canvas.DrawRect(ui.NewRectFromLTRB(head-1, 0, head+1, size.Height), p.paint)
}

// ShouldRepaint is true for a painter of another wave or other colors; the frames of a playing sound come through the visuals.
func (p *wavePainter) ShouldRepaint(old rendering.CustomPainter) bool {
	o, ok := old.(*wavePainter)
	return !ok || o.wave != p.wave || o.colors != p.colors || o.vis != p.vis
}

// HitTest leaves the hits to the gesture detector around the painting.
func (p *wavePainter) HitTest(ui.Offset) foundation.Opt[bool] { return foundation.Opt[bool]{} }

// spectrumPainter draws the bars of the spectrum, from low to high frequencies, each with its peak mark.
type spectrumPainter struct {
	rendering.CustomPainterBase
	vis    *visuals
	colors colors
	paint  *ui.Paint
}

func newSpectrumPainter(vis *visuals, c colors) *spectrumPainter {
	return &spectrumPainter{CustomPainterBase: rendering.NewCustomPainterBase(vis), vis: vis, colors: c, paint: ui.NewPaint()}
}

// Paint draws the bars, whose color goes from bar at the bottom to barTop at full height, and the peak marks.
func (p *spectrumPainter) Paint(canvas *ui.Canvas, size ui.Size) {
	slot := size.Width / bandCount
	gap := math.Max(1, slot*0.2)
	p.paint.SetStyle(ui.PaintingStyleFill)
	p.paint.SetColor(p.colors.grid)
	for _, f := range []float64{0.25, 0.5, 0.75} {
		y := size.Height * f
		canvas.DrawRect(ui.NewRectFromLTRB(0, y, size.Width, y+1), p.paint)
	}
	for b := 0; b < bandCount; b++ {
		x0 := float64(b)*slot + gap/2
		x1 := float64(b+1)*slot - gap/2
		level := p.vis.bars[b]
		top := size.Height * (1 - level)
		p.paint.SetColor(lerpColor(p.colors.bar, p.colors.barTop, level))
		canvas.DrawRRect(ui.NewRRectFromRectXY(ui.NewRectFromLTRB(x0, top, x1, size.Height), math.Min(3, (x1-x0)/2), math.Min(3, (x1-x0)/2)), p.paint)
		peak := size.Height * (1 - p.vis.peaks[b])
		p.paint.SetColor(p.colors.peak)
		canvas.DrawRect(ui.NewRectFromLTRB(x0, peak-2, x1, peak), p.paint)
	}
}

// ShouldRepaint is true for a painter of other colors.
func (p *spectrumPainter) ShouldRepaint(old rendering.CustomPainter) bool {
	o, ok := old.(*spectrumPainter)
	return !ok || o.colors != p.colors || o.vis != p.vis
}

// scopePainter draws the wave at the playhead as a line, over a line at zero.
type scopePainter struct {
	rendering.CustomPainterBase
	vis    *visuals
	colors colors
	path   *ui.Path
	paint  *ui.Paint
}

func newScopePainter(vis *visuals, c colors) *scopePainter {
	return &scopePainter{CustomPainterBase: rendering.NewCustomPainterBase(vis), vis: vis, colors: c, path: ui.NewPath(), paint: ui.NewPaint()}
}

// Paint draws the zero line and the wave.
func (p *scopePainter) Paint(canvas *ui.Canvas, size ui.Size) {
	mid := size.Height / 2
	p.paint.SetStyle(ui.PaintingStyleFill)
	p.paint.SetColor(p.colors.grid)
	canvas.DrawRect(ui.NewRectFromLTRB(0, mid, size.Width, mid+1), p.paint)
	wave := p.vis.scope
	if len(wave) < 2 {
		return
	}
	p.path.Reset()
	for i, v := range wave {
		x := float64(i) / float64(len(wave)-1) * size.Width
		y := mid - math.Max(-1, math.Min(1, float64(v)*p.vis.scopeGain))*mid*0.95
		if i == 0 {
			p.path.MoveTo(x, y)
		} else {
			p.path.LineTo(x, y)
		}
	}
	p.paint.SetStyle(ui.PaintingStyleStroke)
	p.paint.SetStrokeWidth(2)
	p.paint.SetStrokeJoin(ui.StrokeJoinRound)
	p.paint.SetColor(p.colors.line)
	canvas.DrawPath(p.path, p.paint)
}

// ShouldRepaint is true for a painter of other colors.
func (p *scopePainter) ShouldRepaint(old rendering.CustomPainter) bool {
	o, ok := old.(*scopePainter)
	return !ok || o.colors != p.colors || o.vis != p.vis
}

// lerpColor mixes two colors: t of b and 1-t of a.
func lerpColor(a, b ui.Color, t float64) ui.Color {
	mix := func(x, y uint32) uint32 { return uint32(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	av, bv := a.ToARGB32(), b.ToARGB32()
	var out uint32
	for shift := 0; shift < 32; shift += 8 {
		out |= mix(av>>shift&0xFF, bv>>shift&0xFF) << shift
	}
	return ui.NewColor(out)
}
