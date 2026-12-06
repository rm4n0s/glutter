//go:build js && wasm

package main

import (
	"bytes"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// partialRun is what the mode partial saw with one setting of the raster cache.
type partialRun struct {
	CacheAfter int `json:"cacheAfter"`
	Frames     int `json:"frames"`
	// Partial is how many frames drew less than half of the canvas; Scrolled how many moved the pixels of the last frame, and
	// Moved the pictures whose kept commands were moved, over all the frames (the mode scroll).
	Partial  int `json:"partial"`
	Scrolled int `json:"scrolled"`
	Moved    int `json:"moved"`
	// Differ are the frames whose pixels differ from those of the frame drawn whole into the texture of the last frame too; Canvas
	// is how far the frames are from those drawn whole straight into a canvas, over all the frames.
	Differ []partialDiff `json:"differ"`
	Canvas diffStats     `json:"canvas"`
	// Restored is how many times the context of the renderer that draws parts came back, and
	// AfterRestore what the first frame after it drew, in pixels.
	Restored     int    `json:"restored"`
	AfterRestore int    `json:"afterRestore"`
	Error        string `json:"error"`
}

// partialDiff is a frame that differs.
type partialDiff struct {
	Frame int       `json:"frame"`
	Diff  diffStats `json:"diff"`
	// Sample is the first pixels that differ: x, y, then the four bytes of each frame.
	Sample [][10]int `json:"sample"`
}

// partialResult is the result of the mode partial.
type partialResult struct {
	Runs []partialRun `json:"runs"`
}

// partial draws the frames of gputest.PartialFrames three times, on three canvases: with a renderer that draws only what changed
// into the texture of the last frame (RendererOpts.Partial), with one that draws each frame whole into that texture (the surface is
// invalidated before each frame), and with one that draws each frame whole into the canvas, and compares what each read back (step
// 73.1). Halfway, the context of the first is lost and restored: the frame after it is drawn whole.
func partial() partialResult {
	return partialFrames(gputest.PartialFrames, false)
}

// scroll is partial with the frames of gputest.ScrollFrames, a list that scrolls, in which the renderer that draws by parts moves
// the kept commands of the rows and the pixels of the last frame, and the one that draws whole frames into the texture flattens every
// picture (RendererOpts.NoKeptCommands; step 73.2).
func scroll() partialResult {
	return partialFrames(func(n int, text func(s string, argb uint32) *ui.Paragraph) []*ui.Scene {
		// A list under a header, then one that fills the surface (the boxes of a frame that scrolled then span it).
		return append(gputest.ScrollFrames(n/2, text), gputest.ScrollFramesFilling(n-n/2, text)...)
	}, true)
}

// partialFrames is the modes partial and scroll, with the frames that frames makes.
func partialFrames(frames func(n int, text func(s string, argb uint32) *ui.Paragraph) []*ui.Scene, scroll bool) partialResult {
	engine := proof.BundledTextEngine()
	text := func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(200))
		return p
	}
	scenes := frames(120, text)
	var res partialResult
	view := 1
	for _, after := range []int{0, 3} {
		res.Runs = append(res.Runs, partialRunOf(scenes, after, view, scroll))
		view += 3
	}
	return res
}

func partialRunOf(scenes []*ui.Scene, after, view int, scroll bool) partialRun {
	run := partialRun{CacheAfter: after, Frames: len(scenes)}
	w, h := gputest.PartialWidth, gputest.PartialHeight
	size := ui.Size{Width: float64(w), Height: float64(h)}
	canvas := newCanvas(view, w, h)
	newCanvas(view+1, w, h)
	newCanvas(view+2, w, h)
	restored := 0
	parts := gles.NewRenderer(gles.RendererOpts{Partial: true, RasterCacheAfter: after, OnContextRestored: func() { restored++ }})
	defer func() { _ = parts.Close() }()
	whole := gles.NewRenderer(gles.RendererOpts{Partial: true, RasterCacheAfter: after, NoKeptCommands: scroll})
	defer func() { _ = whole.Close() }()
	direct := gles.NewRenderer(gles.RendererOpts{RasterCacheAfter: after})
	defer func() { _ = direct.Close() }()
	ps, err := parts.Attach(handleOf(view))
	if err != nil {
		run.Error = "Attach: " + err.Error()
		return run
	}
	ws, err := whole.Attach(handleOf(view + 1))
	if err != nil {
		run.Error = "Attach: " + err.Error()
		return run
	}
	ds, err := direct.Attach(handleOf(view + 2))
	if err != nil {
		run.Error = "Attach: " + err.Error()
		return run
	}
	// Firefox (on Mesa's software rasterizer) draws the first frame of a context a level away from the frames after it at a few
	// pixels, whatever the renderer does: each context draws one frame before the comparison.
	for _, warm := range []struct {
		r *gles.Renderer
		s gpu.Surface
	}{{parts, ps}, {whole, ws}, {direct, ds}} {
		if err := warm.r.Render(warm.s, scenes[0], size, 1); err != nil {
			run.Error = "warm-up: " + err.Error()
			return run
		}
		warm.r.Invalidate(warm.s)
	}
	for i, scene := range scenes {
		if i == len(scenes)/2 {
			ext := canvas.Call("getContext", "webgl2").Call("getExtension", "WEBGL_lose_context")
			ext.Call("loseContext")
			time.Sleep(300 * time.Millisecond) // the browser's event is a task of its own
			if err := parts.Render(ps, scene, size, 1); err != nil {
				run.Error = "Render while lost: " + err.Error()
				return run
			}
			ext.Call("restoreContext")
			for j := 0; j < 100 && restored == 0; j++ {
				time.Sleep(50 * time.Millisecond)
			}
			run.Restored = restored
		}
		a, err := parts.RenderCapture(ps, scene, size, 1)
		if err != nil {
			run.Error = "frame by parts: " + err.Error()
			return run
		}
		st := parts.LastFrame()
		if st.DamagedPixels < w*h/2 {
			run.Partial++
		}
		if st.Scrolled {
			run.Scrolled++
		}
		run.Moved += st.PicturesMoved
		if i == len(scenes)/2 {
			run.AfterRestore = st.DamagedPixels
		}
		whole.Invalidate(ws)
		b, err := whole.RenderCapture(ws, scene, size, 1)
		if err != nil {
			run.Error = "whole frame: " + err.Error()
			return run
		}
		c, err := direct.RenderCapture(ds, scene, size, 1)
		if err != nil {
			run.Error = "frame into the canvas: " + err.Error()
			return run
		}
		cd := diff(a, c)
		run.Canvas.Over8 += cd.Over8
		run.Canvas.Over32 += cd.Over32
		run.Canvas.Over96 += cd.Over96
		run.Canvas.Max = max(run.Canvas.Max, cd.Max)
		if !bytes.Equal(a.Pix, b.Pix) {
			d := partialDiff{Frame: i, Diff: diff(a, b)}
			for j := 0; j+3 < len(a.Pix) && len(d.Sample) < 4; j += 4 {
				if !bytes.Equal(a.Pix[j:j+4], b.Pix[j:j+4]) {
					d.Sample = append(d.Sample, [10]int{(j / 4) % w, (j / 4) / w, int(a.Pix[j]), int(a.Pix[j+1]), int(a.Pix[j+2]), int(a.Pix[j+3]), int(b.Pix[j]), int(b.Pix[j+1]), int(b.Pix[j+2]), int(b.Pix[j+3])})
					j += 4 * 997
				}
			}
			run.Differ = append(run.Differ, d)
		}
	}
	return run
}
