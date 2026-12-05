//go:build linux && glutter_display

package vulkan

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// TestVulkanPartialFramesAreWholeFrames: frames that draw only the part that changed have the pixels of frames drawn whole.
func TestVulkanPartialFramesAreWholeFrames(t *testing.T) {
	lavapipe(t)
	engine := proof.BundledTextEngine()
	text := func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(200))
		return p
	}
	scenes := gputest.PartialFrames(120, text)
	frames := func(extra ...func(*explicit.RendererOpts)) []*drawJob {
		var jobs []*drawJob
		for i, s := range scenes {
			jobs = append(jobs, &drawJob{name: fmt.Sprint("frame ", i), scene: s, width: gputest.PartialWidth, height: gputest.PartialHeight})
		}
		drawOnWindow(t, jobs, extra...)
		return jobs
	}
	for _, after := range []int{0, 3} {
		cache := func(o *explicit.RendererOpts) { o.RasterCacheAfter = after }
		// The whole frames are also drawn in the order of the scene.
		with, without := frames(cache, func(o *explicit.RendererOpts) { o.Damage = true }), frames(cache, func(o *explicit.RendererOpts) { o.KeepOrder = true })
		partial := 0
		for i := range with {
			if st := with[i].stats; st.DamagedPixels < gputest.PartialWidth*gputest.PartialHeight/2 {
				partial++
			}
			if !bytes.Equal(with[i].got.Pix, without[i].got.Pix) {
				d := gputest.DiffRect(with[i].got, without[i].got, with[i].got.Bounds())
				t.Errorf("cache after %d, frame %d differs from the whole frame: %+v", after, i, d)
				if testing.Verbose() && i < 3 {
					t.Log(with[i].stats)
				}
			}
		}
		if partial < len(with)/2 {
			t.Errorf("only %d of %d frames changed a part", partial, len(with))
		}
	}
}
