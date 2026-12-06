package gles

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// scrollRows are n rows of a list, each a picture of its own color, 200 x 19 pixels.
func scrollRows(n int) []*ui.Picture {
	rows := make([]*ui.Picture, n)
	for i := range rows {
		rec := ui.NewPictureRecorder()
		ui.NewCanvas(rec).DrawRect(ui.NewRectFromLTWH(0, 0, 200, 19), solidPaint(0xFF000000|uint32(i)*0x101987))
		rows[i] = rec.EndRecording()
	}
	return rows
}

// scrollScene is a list of the rows, 20 pixels apart, in a clip of a 200 x 150 surface below a band of top pixels, moved up by
// scroll pixels, with the badge (if there is one) drawn over it.
func scrollScene(rows []*ui.Picture, top, scroll float64, badge *ui.Picture) *ui.Scene {
	b := ui.NewSceneBuilder()
	b.PushClipRect(ui.NewRectFromLTWH(0, top, 200, 150-top))
	for i, p := range rows {
		b.AddPicture(ui.Offset{Dy: top + float64(i*20) - scroll}, p)
	}
	b.Pop()
	if badge != nil {
		b.AddPicture(ui.Offset{}, badge)
	}
	return b.Build()
}

// TestScrolledFramesMoveTheKeptFrame: a frame of RendererOpts.Partial whose only change is that the rows of a list moved by whole
// pixels moves the pixels of the kept frame through a scratch framebuffer (two copies) and draws what came into view, and the
// commands of a picture drawn again under a translation are moved instead of made again (step 73.2).
func TestScrolledFramesMoveTheKeptFrame(t *testing.T) {
	rows := scrollRows(12)
	badge := damagePicture(ui.NewRectFromLTWH(150, 100, 20, 20))
	tests := []struct {
		name     string
		opts     RendererOpts
		top      float64 // the band above the list; 20 when 0
		scrolls  []float64
		badge    *ui.Picture
		scrolled []bool
		blits    []int // copies between framebuffers in each frame
		moved    bool  // the last frame moved the commands of pictures
	}{
		{
			name:     "a list that scrolls by whole pixels moves the kept frame",
			opts:     RendererOpts{Partial: true},
			scrolls:  []float64{0, 7, 14, 21},
			scrolled: []bool{false, true, true, true},
			blits:    []int{1, 3, 3, 3},
			moved:    true,
		},
		{
			// The boxes of the row that left at the top and of the strip that came into view at the bottom span the surface.
			name:     "a list that fills the surface scrolls",
			opts:     RendererOpts{Partial: true},
			top:      -1,
			scrolls:  []float64{0, 7, 14, 21},
			scrolled: []bool{false, true, true, true},
			blits:    []int{1, 3, 3, 3},
			moved:    true,
		},
		{
			name:     "a badge over the list is drawn in a box of its own",
			opts:     RendererOpts{Partial: true},
			scrolls:  []float64{0, 7, 14},
			badge:    badge,
			scrolled: []bool{false, true, true},
			blits:    []int{1, 3, 3},
			moved:    true,
		},
		{
			name:     "a move by a fraction of a pixel draws the part",
			opts:     RendererOpts{Partial: true},
			scrolls:  []float64{0, 7.5, 15},
			scrolled: []bool{false, false, false},
			blits:    []int{1, 1, 1},
		},
		{
			name:     "NoScroll draws the part",
			opts:     RendererOpts{Partial: true, NoScroll: true},
			scrolls:  []float64{0, 7, 14},
			scrolled: []bool{false, false, false},
			blits:    []int{1, 1, 1},
			moved:    true,
		},
		{
			name:     "NoKeptCommands flattens every picture",
			opts:     RendererOpts{Partial: true, NoKeptCommands: true},
			scrolls:  []float64{0, 7, 14},
			scrolled: []bool{false, true, true},
			blits:    []int{1, 3, 3},
		},
		{
			name:     "without Partial nothing is moved but the commands",
			opts:     RendererOpts{},
			scrolls:  []float64{0, 7, 14},
			scrolled: []bool{false, false, false},
			blits:    []int{0, 0, 0},
			moved:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, e := newLossyRenderer(tt.opts)
			s, err := r.Attach(gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb})
			if err != nil {
				t.Fatal(err)
			}
			top := tt.top
			switch top {
			case 0:
				top = 20
			case -1:
				top = 0
			}
			for i, sc := range tt.scrolls {
				gl := e.loads[len(e.loads)-1]
				gl.resetCalls()
				clears := gl.clears
				if err := r.Render(s, scrollScene(rows, top, sc, tt.badge), ui.Size{Width: 200, Height: 150}, 1); err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
				st := r.LastFrame()
				if st.Scrolled != tt.scrolled[i] {
					t.Errorf("frame %d: scrolled %v, want %v (%+v)", i, st.Scrolled, tt.scrolled[i], st)
				}
				if n := gl.calls["blitFramebuffer"]; n != tt.blits[i] {
					t.Errorf("frame %d: %d copies, want %d", i, n, tt.blits[i])
				}
				if st.Scrolled && (gl.clears > clears || st.DamageRects == 0) {
					t.Errorf("frame %d scrolled, and cleared %v or reported a whole frame (%+v)", i, gl.clears > clears, st)
				}
			}
			if moved := r.LastFrame().PicturesMoved; tt.moved != (moved > 0) {
				t.Errorf("the last frame moved the commands of %d pictures", moved)
			}
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestScrollLeaksNoFramebufferOrCommands: the scratch framebuffer that scrolls move pixels through is deleted after shrinkWindow frames without
// a scroll and forgotten with a lost context, and the kept commands of a picture go after a frame that does not draw it.
func TestScrollLeaksNoFramebufferOrCommands(t *testing.T) {
	rows := scrollRows(12)
	size := ui.Size{Width: 200, Height: 150}
	r, e := newLossyRenderer(RendererOpts{Partial: true})
	s, err := r.Attach(gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb})
	if err != nil {
		t.Fatal(err)
	}
	gs := s.(*glSurface)
	render := func(scene *ui.Scene) {
		t.Helper()
		if err := r.Render(s, scene, size, 1); err != nil {
			t.Fatal(err)
		}
	}
	for _, sc := range []float64{0, 7, 14} {
		render(scrollScene(rows, 20, sc, nil))
	}
	if gs.scratch == nil || gs.kept.Len() == 0 {
		t.Fatalf("after a scroll: scratch %v, %d kept pictures", gs.scratch, gs.kept.Len())
	}
	gl := e.loads[0]
	live := gl.liveCount("framebuffer")
	still := scrollScene(rows, 20, 14, nil)
	for range shrinkWindow - 1 {
		render(still)
	}
	if gs.scratch == nil {
		t.Fatalf("the scratch framebuffer went before %d frames without a scroll", shrinkWindow)
	}
	render(still)
	if gs.scratch != nil || gl.liveCount("framebuffer") != live-1 {
		t.Errorf("after %d frames without a scroll: scratch %v, %d framebuffers live, %d before", shrinkWindow, gs.scratch,
			gl.liveCount("framebuffer"), live)
	}
	render(scrollScene(rows, 20, 21, nil))
	if gs.scratch == nil {
		t.Fatal("a scroll made no scratch framebuffer")
	}
	e.onLost()
	e.onRestored()
	render(scrollScene(rows, 20, 28, nil))
	if gs.scratch != nil || r.LastFrame().Scrolled {
		t.Errorf("after a lost context: scratch %v, scrolled %v", gs.scratch, r.LastFrame().Scrolled)
	}
	render(damageScene(damagePicture(ui.NewRectFromLTWH(0, 0, 10, 10))))
	if n := gs.kept.Len(); n != 0 {
		t.Errorf("%d pictures are kept after a frame without them", n)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestTheBuilderGivesBackItsLargestFrame: the arrays of the frame builder that are four times larger than the most that the frames
// of a window of shrinkWindow frames put in them are given back at its end.
func TestTheBuilderGivesBackItsLargestFrame(t *testing.T) {
	big := ui.NewPictureRecorder()
	c := ui.NewCanvas(big)
	for i := range 4000 {
		c.DrawRect(ui.NewRectFromLTWH(float64(i%190), float64(i/190), 3, 3), solidPaint(0xFF000000|uint32(i)))
	}
	r, _ := newLossyRenderer()
	s, err := r.Attach(gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb})
	if err != nil {
		t.Fatal(err)
	}
	size := ui.Size{Width: 200, Height: 150}
	if err := r.Render(s, damageScene(big.EndRecording()), size, 1); err != nil {
		t.Fatal(err)
	}
	largest := cap(r.builder.frame.data[pipeShape])
	small := damageScene(damagePicture(ui.NewRectFromLTWH(0, 0, 10, 10)))
	for range 2 * shrinkWindow {
		if err := r.Render(s, small, size, 1); err != nil {
			t.Fatal(err)
		}
	}
	if n := cap(r.builder.frame.data[pipeShape]); n >= largest/4 {
		t.Errorf("the shapes' array holds %d floats after %d small frames, %d after the large one", n, 2*shrinkWindow, largest)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}
