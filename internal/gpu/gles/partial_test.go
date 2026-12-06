package gles

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// TestPartialFramesDrawWhatChanged: with RendererOpts.Partial a frame draws into the texture of the window's last frame only the box
// of what changed, and copies the texture to the window; the cases that draw a whole frame do (step 73.1).
func TestPartialFramesDrawWhatChanged(t *testing.T) {
	size := ui.Size{Width: 200, Height: 150}
	whole := 200 * 150
	still := damagePicture(ui.NewRectFromLTWH(0, 0, 50, 50))
	moving := damagePicture(ui.NewRectFromLTWH(100, 20, 30, 30))
	moved := damagePicture(ui.NewRectFromLTWH(100, 20, 30, 29))
	// The tile of the moving picture: x 64..192 and y 0..64 (it reaches pixel 131 with its margin).
	tile := 128 * 64
	type frame struct {
		scene *ui.Scene
		size  ui.Size
		// before runs before the frame is drawn.
		before func(r *Renderer, s gpu.Surface, e *lossyEGL)
	}
	tests := []struct {
		name   string
		opts   RendererOpts
		frames []frame
		pixels []int // DamagedPixels of each frame: what it drew
	}{
		{
			name:   "the first frame is whole, the same scene draws a pixel, a changed picture its tile",
			opts:   RendererOpts{Partial: true},
			frames: []frame{{scene: damageScene(still, moving)}, {scene: damageScene(still, moving)}, {scene: damageScene(still, moved)}},
			pixels: []int{whole, 1, tile},
		},
		{
			name:   "a resized surface is drawn whole",
			opts:   RendererOpts{Partial: true},
			frames: []frame{{scene: damageScene(still)}, {scene: damageScene(still), size: ui.Size{Width: 220, Height: 150}}, {scene: damageScene(still), size: ui.Size{Width: 220, Height: 150}}},
			pixels: []int{whole, 220 * 150, 1},
		},
		{
			name:   "a translucent background makes every frame whole",
			opts:   RendererOpts{Partial: true, Background: ui.NewColor(0x80FFFFFF), HasBackground: true},
			frames: []frame{{scene: damageScene(still, moving)}, {scene: damageScene(still, moved)}},
			pixels: []int{whole, whole},
		},
		{
			name:   "a transparent background is drawn by parts",
			opts:   RendererOpts{Partial: true, Background: ui.NewColor(0x00000000), HasBackground: true},
			frames: []frame{{scene: damageScene(still, moving)}, {scene: damageScene(still, moved)}},
			pixels: []int{whole, tile},
		},
		{
			name: "an invalidated surface is drawn whole",
			opts: RendererOpts{Partial: true},
			frames: []frame{{scene: damageScene(still)}, {scene: damageScene(still), before: func(r *Renderer, s gpu.Surface, _ *lossyEGL) {
				r.Invalidate(s)
			}}},
			pixels: []int{whole, whole},
		},
		{
			name:   "a frame without a scene is whole",
			opts:   RendererOpts{Partial: true},
			frames: []frame{{scene: damageScene(still)}, {scene: nil}, {scene: damageScene(still)}},
			pixels: []int{whole, whole, whole},
		},
		{
			name: "the frame after a lost and restored context is whole",
			opts: RendererOpts{Partial: true},
			frames: []frame{{scene: damageScene(still)}, {scene: damageScene(still), before: func(_ *Renderer, _ gpu.Surface, e *lossyEGL) {
				e.onLost()
				e.onRestored()
			}}, {scene: damageScene(still)}},
			pixels: []int{whole, whole, 1},
		},
		{
			name:   "without the option every frame is whole and reports nothing",
			opts:   RendererOpts{},
			frames: []frame{{scene: damageScene(still, moving)}, {scene: damageScene(still, moved)}},
			pixels: []int{0, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, e := newLossyRenderer(tt.opts)
			s, err := r.Attach(gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb})
			if err != nil {
				t.Fatal(err)
			}
			var pixels []int
			for i, f := range tt.frames {
				if f.before != nil {
					f.before(r, s, e)
				}
				sz := size
				if f.size != (ui.Size{}) {
					sz = f.size
				}
				before := e.loads[len(e.loads)-1]
				before.resetCalls()
				clears := before.clears
				if err := r.Render(s, f.scene, sz, 1); err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
				gl := e.loads[len(e.loads)-1]
				if gl != before {
					clears = 0 // the frame bound the GL again
				}
				st := r.LastFrame()
				pixels = append(pixels, st.DamagedPixels)
				blits := gl.calls["blitFramebuffer"]
				if tt.opts.Partial != (blits == 1) {
					t.Errorf("frame %d: %d copies of the kept frame to the window", i, blits)
				}
				// A whole frame clears; a part is filled with the background by a draw.
				drawnWhole := !tt.opts.Partial || st.DamagedPixels == int(sz.Width*sz.Height)
				if cleared := gl.clears > clears; cleared != drawnWhole {
					t.Errorf("frame %d: cleared %v, drawn whole %v", i, cleared, drawnWhole)
				}
			}
			if !equalInts(pixels, tt.pixels) {
				t.Errorf("drawn pixels = %v, want %v", pixels, tt.pixels)
			}
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestTheKeptFrameGoesWithItsSurface: the texture that keeps a window's last frame is given back when the surface is destroyed and
// when the renderer is closed, and one of the new size replaces it after a resize.
func TestTheKeptFrameGoesWithItsSurface(t *testing.T) {
	r, e := newLossyRenderer(RendererOpts{Partial: true})
	s, err := r.Attach(gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb})
	if err != nil {
		t.Fatal(err)
	}
	gs := s.(*glSurface)
	if err := r.Render(s, damageScene(damagePicture(ui.NewRectFromLTWH(0, 0, 10, 10))), ui.Size{Width: 64, Height: 48}, 1); err != nil {
		t.Fatal(err)
	}
	if gs.frame == nil || gs.frame.Width() != 64 || gs.frame.Height() != 48 || !gs.frame.inUse {
		t.Fatalf("the kept frame after the first frame: %+v", gs.frame)
	}
	first := gs.frame
	if err := r.Render(s, nil, ui.Size{Width: 80, Height: 48}, 1); err != nil {
		t.Fatal(err)
	}
	if gs.frame == first || gs.frame.Width() != 80 || first.inUse {
		t.Errorf("after a resize the kept frame is %dx%d, the old one in use %v", gs.frame.Width(), gs.frame.Height(), first.inUse)
	}
	second := gs.frame
	s.Destroy()
	if gs.frame != nil || second.inUse {
		t.Errorf("the kept frame was not given back with its surface")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	gl := e.loads[0]
	if n := gl.liveCount("framebuffer"); n != 0 {
		t.Errorf("%d framebuffers live after Close", n)
	}
}
