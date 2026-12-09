//go:build js && wasm

package main

import (
	"bytes"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// partialRun is what the modes partial and scroll saw with one setting of the raster cache.
type partialRun struct {
	CacheAfter int `json:"cacheAfter"`
	Frames     int `json:"frames"`
	// Partial is how many frames drew less than half of the canvas; Scrolled how many moved the pixels of the last frame, and
	// Moved the pictures whose kept commands were moved, over all the frames.
	Partial  int `json:"partial"`
	Scrolled int `json:"scrolled"`
	Moved    int `json:"moved"`
	// Differ are the frames whose pixels differ from those of the frame drawn whole.
	Differ []partialDiff `json:"differ"`
	Error  string        `json:"error"`
}

// partialDiff is a frame that differs.
type partialDiff struct {
	Frame int       `json:"frame"`
	Diff  diffStats `json:"diff"`
	// Sample is the first pixels that differ: x, y, then the four bytes of each frame.
	Sample [][10]int `json:"sample"`
}

// partialResult is the result of the modes partial and scroll.
type partialResult struct {
	Runs []partialRun `json:"runs"`
}

// partial draws the 120 frames of gputest.PartialFrames twice, on two canvases: with a renderer that draws only what changed
// into the frame texture it keeps (RendererOpts.Damage, which the engine sets from step 83.4), and with one that draws each
// frame whole in the order of the scene, and compares what each read back, as TestVulkanPartialFramesAreWholeFrames does.
func partial() partialResult {
	return partialFrames(gputest.PartialFrames, false)
}

// scroll is partial with the frames of a list that scrolls (gputest.ScrollFrames, then gputest.ScrollFramesFilling), in which
// the renderer that draws by parts moves the kept commands of the rows and the pixels of the last frame, and the one that draws
// whole frames flattens every picture (RendererOpts.NoKeptCommands).
func scroll() partialResult {
	return partialFrames(func(n int, text func(s string, argb uint32) *ui.Paragraph) []*ui.Scene {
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
		view += 2
	}
	return res
}

func partialRunOf(scenes []*ui.Scene, after, view int, scroll bool) partialRun {
	run := partialRun{CacheAfter: after, Frames: len(scenes)}
	w, h := gputest.PartialWidth, gputest.PartialHeight
	pc, wc := newCanvas(view, w, h), newCanvas(view+1, w, h)
	defer pc.Call("remove")
	defer wc.Call("remove")
	parts, err := newRigWith(view, w, h, func(o *explicit.RendererOpts) { o.Damage, o.RasterCacheAfter = true, after })
	if err != nil {
		run.Error = "Acquire: " + describe(err)
		return run
	}
	defer parts.r.Close()
	whole, err := newRigWith(view+1, w, h, func(o *explicit.RendererOpts) {
		o.KeepOrder, o.NoKeptCommands, o.RasterCacheAfter = true, scroll, after
	})
	if err != nil {
		run.Error = "Acquire: " + describe(err)
		return run
	}
	defer whole.r.Close()
	for i, scene := range scenes {
		a, err := parts.frame(scene)
		if err != nil {
			run.Error = "frame by parts: " + describe(err)
			return run
		}
		st := parts.r.LastFrame()
		if st.DamagedPixels < w*h/2 {
			run.Partial++
		}
		if st.Scrolled {
			run.Scrolled++
		}
		run.Moved += st.PicturesMoved
		b, err := whole.frame(scene)
		if err != nil {
			run.Error = "whole frame: " + describe(err)
			return run
		}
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
