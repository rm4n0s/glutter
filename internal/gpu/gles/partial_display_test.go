//go:build glutter_display

package gles

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// partialText makes the paragraphs of gputest.PartialFrames.
func partialText() func(s string, argb uint32) *ui.Paragraph {
	engine := proof.BundledTextEngine()
	return func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(200))
		return p
	}
}

// partialFrame is a frame that a test drew and read back, with what the renderer said of it.
type partialFrame struct {
	pix   []byte
	stats FrameStats
}

// drawFrames draws the scenes one after the other into a surface of the window with a renderer of the options, and reads each
// frame back.
func drawFrames(h gpu.SurfaceHandle, w, ht int, opts RendererOpts, scenes []*ui.Scene) ([]partialFrame, error) {
	r := NewRenderer(opts)
	defer func() { _ = r.Close() }()
	s, err := r.Attach(h)
	if err != nil {
		return nil, err
	}
	var out []partialFrame
	for _, scene := range scenes {
		img, err := r.RenderCapture(s, scene, ui.Size{Width: float64(w), Height: float64(ht)}, 1)
		if err != nil {
			return nil, err
		}
		out = append(out, partialFrame{pix: img.Pix, stats: r.LastFrame()})
	}
	return out, nil
}

// TestGLESPartialFramesAreWholeFrames: frames that draw only the part that changed into the texture of the last frame have the
// pixels of frames drawn whole (step 73.1), with and without the raster cache.
func TestGLESPartialFramesAreWholeFrames(t *testing.T) {
	scenes := gputest.PartialFrames(120, partialText())
	size := ui.Size{Width: gputest.PartialWidth, Height: gputest.PartialHeight}
	onDisplaySized(t, size, 10*time.Minute, func(h gpu.SurfaceHandle, w, ht int) error {
		if w != gputest.PartialWidth || ht != gputest.PartialHeight {
			return errors.New(tagTestWindowSize, "the window does not have the size asked for", "width", w, "height", ht)
		}
		for _, after := range []int{0, 3} {
			with, err := drawFrames(h, w, ht, RendererOpts{Partial: true, RasterCacheAfter: after}, scenes)
			if err != nil {
				return err
			}
			without, err := drawFrames(h, w, ht, RendererOpts{RasterCacheAfter: after}, scenes)
			if err != nil {
				return err
			}
			partial := 0
			for i := range with {
				if st := with[i].stats; st.DamagedPixels < w*ht/2 {
					partial++
				}
				if without[i].stats.DamagedPixels != 0 {
					t.Errorf("cache after %d, frame %d: a renderer without the option reports damage %+v", after, i, without[i].stats)
				}
				if !bytes.Equal(with[i].pix, without[i].pix) {
					t.Errorf("cache after %d, frame %d differs from the whole frame: %s", after, i, pixDiff(with[i].pix, without[i].pix, w))
				}
			}
			if partial < len(with)/2 {
				t.Errorf("cache after %d: only %d of %d frames changed a part", after, partial, len(with))
			}
		}
		return nil
	})
}

// pixDiff says how many pixels of two frames of the width differ, and the box they are in.
func pixDiff(a, b []byte, w int) string {
	n, minX, minY, maxX, maxY := 0, w, 1<<30, -1, -1
	for i := 0; i+3 < len(a) && i+3 < len(b); i += 4 {
		if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] || a[i+3] != b[i+3] {
			n++
			x, y := (i/4)%w, (i/4)/w
			minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
		}
	}
	return fmt.Sprintf("%d pixels in x %d..%d, y %d..%d", n, minX, maxX, minY, maxY)
}

// TestGLESScrolledFramesAreWholeFrames: the frames of a list that scrolls, in which the rows keep their pictures and the renderer
// moves what it kept of them (their commands, and the pixels of the last frame), have the pixels of frames drawn whole with every
// picture flattened again (step 73.2), with and without the raster cache, for a list under a header and one that fills the surface.
func TestGLESScrolledFramesAreWholeFrames(t *testing.T) {
	// A list under a header, then one that fills the surface (the boxes of a frame that scrolled then span it).
	scenes := append(gputest.ScrollFrames(120, partialText()), gputest.ScrollFramesFilling(120, partialText())...)
	size := ui.Size{Width: gputest.PartialWidth, Height: gputest.PartialHeight}
	onDisplaySized(t, size, 10*time.Minute, func(h gpu.SurfaceHandle, w, ht int) error {
		if w != gputest.PartialWidth || ht != gputest.PartialHeight {
			return errors.New(tagTestWindowSize, "the window does not have the size asked for", "width", w, "height", ht)
		}
		for _, after := range []int{0, 3} {
			kept, err := drawFrames(h, w, ht, RendererOpts{Partial: true, RasterCacheAfter: after}, scenes)
			if err != nil {
				return err
			}
			fresh, err := drawFrames(h, w, ht, RendererOpts{NoKeptCommands: true, RasterCacheAfter: after}, scenes)
			if err != nil {
				return err
			}
			moved, scrolled := 0, 0
			for i := range kept {
				moved += kept[i].stats.PicturesMoved
				if kept[i].stats.Scrolled {
					scrolled++
				}
				if fresh[i].stats.PicturesMoved != 0 || fresh[i].stats.Scrolled {
					t.Fatalf("cache after %d, frame %d drawn fresh moved something: %+v", after, i, fresh[i].stats)
				}
				if !bytes.Equal(kept[i].pix, fresh[i].pix) {
					t.Errorf("cache after %d, frame %d differs from the frame drawn fresh: %s", after, i, pixDiff(kept[i].pix, fresh[i].pix, w))
				}
			}
			// Some 10 rows a frame; most frames move by whole pixels, and those move the kept frame and draw the boxes of the
			// rows that came into view and of the badge.
			t.Logf("cache after %d: %d pictures moved, %d of %d frames scrolled", after, moved, scrolled, len(kept))
			if moved < 100 || scrolled < 3*len(kept)/4 {
				t.Errorf("cache after %d: %d pictures moved and %d of %d frames scrolled", after, moved, scrolled, len(kept))
			}
		}
		return nil
	})
}

// TestGLESReorderedFramesAreFramesInOrder: the frames of a list that scrolls and of one where a part changes, whose items join
// earlier draw calls that they overlap none of on the way (step 77.2), have the pixels of the same frames drawn in the order of the
// scene (KeepOrder), in fewer draw calls.
func TestGLESReorderedFramesAreFramesInOrder(t *testing.T) {
	scenes := append(gputest.ScrollFrames(60, partialText()), gputest.PartialFrames(60, partialText())...)
	size := ui.Size{Width: gputest.PartialWidth, Height: gputest.PartialHeight}
	onDisplaySized(t, size, 10*time.Minute, func(h gpu.SurfaceHandle, w, ht int) error {
		if w != gputest.PartialWidth || ht != gputest.PartialHeight {
			return errors.New(tagTestWindowSize, "the window does not have the size asked for", "width", w, "height", ht)
		}
		reordered, err := drawFrames(h, w, ht, RendererOpts{}, scenes)
		if err != nil {
			return err
		}
		inOrder, err := drawFrames(h, w, ht, RendererOpts{KeepOrder: true}, scenes)
		if err != nil {
			return err
		}
		fewer := 0
		for i := range reordered {
			if reordered[i].stats.Batches < inOrder[i].stats.Batches {
				fewer++
			}
			if !bytes.Equal(reordered[i].pix, inOrder[i].pix) {
				t.Errorf("frame %d differs from the frame drawn in order: %s", i, pixDiff(reordered[i].pix, inOrder[i].pix, w))
			}
		}
		if fewer < len(reordered)/2 {
			t.Errorf("only %d of %d frames have fewer draw calls than in order", fewer, len(reordered))
		}
		return nil
	})
}
