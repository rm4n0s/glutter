package explicit_test

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// rects is a scene of n small rectangles of colors of their own.
func rects(n int) *ui.Scene {
	rec := ui.NewPictureRecorder()
	c := ui.NewCanvas(rec)
	for i := range n {
		x, y := float64(i%100)*4, float64(i/100%75)*4
		p := ui.NewPaint()
		p.SetColor(ui.NewColor(0xFF000000 | uint32(i*2654435761)>>8))
		c.DrawRect(ui.Rect{Left: x, Top: y, Right: x + 3, Bottom: y + 3}, p)
	}
	sb := ui.NewSceneBuilder()
	sb.AddPicture(ui.Offset{}, rec.EndRecording())
	return sb.Build()
}

// TestAQuietRendererGivesBackWhatItsLargestFrameNeeded: the buffers of the frames in flight grow
// for a frame with many shapes, and are given back when the frames after it need much less; the
// texture through which a scroll moves pixels is given back when nothing scrolls (step 72.6).
func TestAQuietRendererGivesBackWhatItsLargestFrameNeeded(t *testing.T) {
	engine := proof.BundledTextEngine()
	text := func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(300))
		return p
	}
	// The quiet frames change a little, so that each is drawn: a frame that changes nothing draws
	// nothing.
	big, small := rects(20000), [2]*ui.Scene{rects(10), rects(11)}
	n := 0
	quiet := func() *ui.Scene { n++; return small[n%2] }
	scroller := gputest.NewScroller(text)
	tests := []struct {
		name string
		// busy is the scene of the frames that make the renderer hold more, quiet that of those after.
		busy, quiet func() *ui.Scene
		w, h        int
		check       func(t *testing.T, busy, quiet fakedevice.Live, busyBytes, quietBytes int)
	}{
		{"buffers", func() *ui.Scene { return big }, quiet, 400, 300,
			func(t *testing.T, _, _ fakedevice.Live, busyBytes, quietBytes int) {
				if quietBytes*4 > busyBytes {
					t.Errorf("the buffers hold %d bytes after the quiet frames and %d after the busy ones: they were not given back", quietBytes, busyBytes)
				}
			}},
		{"scroll texture", scroller, quiet, gputest.PartialWidth, gputest.PartialHeight,
			func(t *testing.T, busy, quiet fakedevice.Live, _, _ int) {
				if quiet.Textures >= busy.Textures {
					t.Errorf("%d textures after the quiet frames and %d after the scrolling ones: the scroll texture was not given back", quiet.Textures, busy.Textures)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dev := fakedevice.New()
			dev.CompleteReadsOnSubmit, dev.Quiet = true, true
			r := explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) { return dev, nil },
				explicit.RendererOpts{Background: ui.NewColor(0xFFFFFFFF), HasBackground: true, Damage: true})
			defer r.Close()
			draw := func(s *ui.Scene) {
				if _, err := r.Draw(window, tt.w, tt.h, s, false); err != nil {
					t.Fatal(err)
				}
			}
			scrolled := false
			for range 20 {
				draw(tt.busy())
				scrolled = scrolled || r.LastFrame().Scrolled
			}
			if tt.name == "scroll texture" && !scrolled {
				t.Fatal("no frame scrolled")
			}
			busy, busyBytes := dev.Live(), dev.BufferBytes()
			// Each slot of the frames in flight watches a window of its own frames, and the window
			// that the busy frames ended in still counts them: two windows of quiet frames.
			for range 2 * explicit.ShrinkWindowForTest * explicit.FramesInFlight {
				draw(tt.quiet())
			}
			quiet, quietBytes := dev.Live(), dev.BufferBytes()
			t.Logf("busy %+v %d bytes, quiet %+v %d bytes", busy, busyBytes, quiet, quietBytes)
			tt.check(t, busy, quiet, busyBytes, quietBytes)
		})
	}
}
