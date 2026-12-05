package explicit

import (
	"image"
	"math/rand"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// TestScrollBoxesAreDisjointAndCoverTheRedraw: the boxes that a frame that scrolled draws do not
// overlap (a draw is cut to each, and would be drawn twice where two overlap), cover every
// rectangle to draw again, and are not many more pixels than those (step 72.5).
func TestScrollBoxesAreDisjointAndCoverTheRedraw(t *testing.T) {
	const w, h = 400, 300
	r := &Renderer{opts: RendererOpts{Background: ui.NewColor(0xFFFFFFFF), HasBackground: true}}
	rng := rand.New(rand.NewSource(72))
	cases := [][]image.Rectangle{
		{image.Rect(0, 293, 400, 300), image.Rect(391, 0, 400, 300)},   // a strip and a scroll bar
		{image.Rect(0, 0, 400, 20), image.Rect(0, 280, 400, 300)},      // two strips
		{image.Rect(10, 10, 50, 50), image.Rect(30, 30, 70, 70)},       // two that overlap a lot
		{image.Rect(0, 0, 10, 10), image.Rect(0, 0, 10, 10)},           // the same twice
		{image.Rect(100, 100, 120, 120), image.Rect(0, 0, 400, 5)},     // apart
		{image.Rect(-10, -10, 20, 20), image.Rect(390, 290, 420, 330)}, // past the surface
		{image.Rect(0, 0, 400, 300)},                                   // all of it: no scroll
	}
	for range 200 {
		var c []image.Rectangle
		for range 1 + rng.Intn(6) {
			x, y := rng.Intn(w), rng.Intn(h)
			c = append(c, image.Rect(x, y, x+1+rng.Intn(120), y+1+rng.Intn(60)))
		}
		cases = append(cases, c)
	}
	for ci, redraw := range cases {
		boxes, area, ok := r.scrollBoxes(gpu.Scroll{Clip: image.Rect(0, 0, w, h), Redraw: redraw}, w, h)
		need := 0
		var covered [w * h]bool
		for _, rc := range redraw {
			rc = rc.Intersect(image.Rect(0, 0, w, h))
			for y := rc.Min.Y; y < rc.Max.Y; y++ {
				for x := rc.Min.X; x < rc.Max.X; x++ {
					if !covered[y*w+x] {
						covered[y*w+x] = true
						need++
					}
				}
			}
		}
		if !ok {
			if 4*need <= 3*w*h/2 {
				t.Errorf("case %d: %d pixels to draw again, and no boxes", ci, need)
			}
			continue
		}
		sum := 0
		for i, a := range boxes {
			sum += a.Dx() * a.Dy()
			for _, b := range boxes[i+1:] {
				if a.Overlaps(b) {
					t.Fatalf("case %d: the boxes %v and %v overlap", ci, a, b)
				}
			}
		}
		if sum != area {
			t.Errorf("case %d: area %d, the boxes have %d", ci, area, sum)
		}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if !covered[y*w+x] {
					continue
				}
				in := false
				for _, b := range boxes {
					in = in || image.Pt(x, y).In(b)
				}
				if !in {
					t.Fatalf("case %d: the pixel (%d,%d) is to draw again and in no box of %v", ci, x, y, boxes)
				}
			}
		}
		if len(boxes) > maxScrollBoxes {
			t.Errorf("case %d: %d boxes", ci, len(boxes))
		}
	}
}
