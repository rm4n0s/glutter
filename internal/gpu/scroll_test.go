package gpu_test

import (
	"image"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/ui"
)

// TestFindScroll checks what FindScroll says of two scenes (step 72.5): a list in a clip whose
// rows moved by whole pixels is a scroll, with the strip that came into view, the rows that came
// or went and what lies over the list to draw again; anything else is not.
func TestFindScroll(t *testing.T) {
	const w, h = 400, 300
	rows := make([]*ui.Picture, 20)
	for i := range rows {
		rows[i] = gputest.PictureOf(func(c *ui.Canvas) {
			c.DrawRect(ui.NewRectFromLTWH(4, 4, 300, 32), gputest.FillPaint(0xFF000000|uint32(i)*0x0A0B0C))
		})
	}
	white := func() *ui.Picture {
		return gputest.PictureOf(func(c *ui.Canvas) { c.DrawRect(ui.NewRectFromLTWH(0, 0, w, h), gputest.FillPaint(0xFFFFFFFF)) })
	}
	under, bar := white(), gputest.PictureOf(func(c *ui.Canvas) {
		c.DrawRect(ui.NewRectFromLTWH(390, 0, 10, 300), gputest.FillPaint(0x40000000))
	})
	pattern := gputest.PictureOf(func(c *ui.Canvas) {
		c.DrawImageRect(gputest.Pattern(24), ui.NewRectFromLTWH(0, 0, 24, 24), ui.NewRectFromLTWH(0, 0, w, h), ui.NewPaint())
	})
	type list struct {
		scroll  float64
		clip    ui.Rect // the clip, by default (0, 20, 400, 280)
		under   *ui.Picture
		over    *ui.Picture
		replace int // a row whose picture is new, if not 0
		swap    bool
		opacity bool
	}
	replaced := gputest.PictureOf(func(c *ui.Canvas) { c.DrawOval(ui.NewRectFromLTWH(4, 4, 30, 30), gputest.FillPaint(0xFFFF0000)) })
	scene := func(l list) *ui.Scene {
		b := ui.NewSceneBuilder()
		if l.under != nil {
			b.AddPicture(ui.Offset{}, l.under)
		}
		clip := l.clip
		if clip == (ui.Rect{}) {
			clip = ui.NewRectFromLTWH(0, 20, 400, 260)
		}
		b.PushClipRect(clip)
		if l.opacity {
			b.PushOpacity(200)
		}
		first := int(l.scroll) / 40
		var order []int
		for i := first; i < first+8 && i < len(rows); i++ {
			order = append(order, i)
		}
		if l.swap {
			order[1], order[2] = order[2], order[1]
		}
		for _, i := range order {
			p := rows[i]
			if l.replace != 0 && i == l.replace {
				p = replaced
			}
			b.PushOffset(0, 20+float64(i*40)-l.scroll)
			b.AddPicture(ui.Offset{}, p)
			b.Pop()
		}
		if l.opacity {
			b.Pop()
		}
		b.Pop()
		if l.over != nil {
			b.AddPicture(ui.Offset{}, l.over)
		}
		return b.Build()
	}
	tests := []struct {
		name     string
		prev     list
		cur      list
		ok       bool
		dy       int
		redraw   []image.Rectangle // rectangles that must be in Redraw
		noRedraw []image.Point     // points that must not be
	}{
		{name: "rows that moved up by whole pixels", prev: list{scroll: 10}, cur: list{scroll: 17}, ok: true, dy: -7,
			redraw: []image.Rectangle{image.Rect(0, 273, 400, 280)}, noRedraw: []image.Point{{100, 100}, {100, 270}}},
		{name: "rows that moved down", prev: list{scroll: 50}, cur: list{scroll: 30}, ok: true, dy: 20,
			redraw: []image.Rectangle{image.Rect(0, 20, 400, 40)}, noRedraw: []image.Point{{100, 200}}},
		{name: "a white background under the list", prev: list{scroll: 10, under: under}, cur: list{scroll: 17, under: white()}, ok: true, dy: -7},
		{name: "a scroll bar over the list that moved", prev: list{scroll: 10, over: bar}, cur: list{scroll: 17, over: gputest.PictureOf(func(c *ui.Canvas) {
			c.DrawRect(ui.NewRectFromLTWH(390, 5, 10, 300), gputest.FillPaint(0x40000000))
		})}, ok: true, dy: -7, redraw: []image.Rectangle{image.Rect(390, 0, 400, 300)}, noRedraw: []image.Point{{100, 100}}},
		{name: "a row painted again", prev: list{scroll: 0}, cur: list{scroll: 5, replace: 3}, ok: true, dy: -5,
			redraw: []image.Rectangle{image.Rect(4, 139, 34, 169)}, noRedraw: []image.Point{{100, 60}}},
		// The background is compared only once the scroll is found (step 73.2): one of another color fails it.
		{name: "a background under the list that changed", prev: list{scroll: 10, under: under}, cur: list{scroll: 17, under: gputest.PictureOf(func(c *ui.Canvas) {
			c.DrawRect(ui.NewRectFromLTWH(0, 0, w, h), gputest.FillPaint(0xFF000000))
		})}},
		{name: "a fraction of a pixel", prev: list{scroll: 10}, cur: list{scroll: 10.5}},
		// float32 transforms move a row laid out at a whole number of device pixels of a fractional ratio by a hair
		// less or more than whole pixels (step 77.3).
		{name: "a hair less than whole pixels", prev: list{scroll: 10}, cur: list{scroll: 16.999}, ok: true, dy: -7,
			redraw: []image.Rectangle{image.Rect(0, 274, 400, 280)}},
		{name: "a hair more than whole pixels", prev: list{scroll: 10}, cur: list{scroll: 17.001}, ok: true, dy: -7},
		{name: "a hundredth of a pixel", prev: list{scroll: 10}, cur: list{scroll: 17.01}},
		{name: "no move", prev: list{scroll: 10}, cur: list{scroll: 10}},
		{name: "a pattern under the list", prev: list{scroll: 10, under: pattern}, cur: list{scroll: 17, under: pattern}},
		{name: "a clip between pixels", prev: list{scroll: 10, clip: ui.NewRectFromLTWH(0, 20.5, 400, 260)}, cur: list{scroll: 17, clip: ui.NewRectFromLTWH(0, 20.5, 400, 260)}},
		{name: "another clip", prev: list{scroll: 10}, cur: list{scroll: 17, clip: ui.NewRectFromLTWH(0, 21, 400, 260)}},
		{name: "rows in another order", prev: list{scroll: 0}, cur: list{scroll: 5, swap: true}},
		{name: "an opacity layer in the list", prev: list{scroll: 10, opacity: true}, cur: list{scroll: 17, opacity: true}},
		{name: "a move as large as the clip", prev: list{scroll: 0}, cur: list{scroll: 280}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := gpu.FindScroll(scene(tt.prev), scene(tt.cur), w, h)
			if ok != tt.ok {
				t.Fatalf("FindScroll says %v (%+v), want %v", ok, s, tt.ok)
			}
			if !ok {
				return
			}
			if s.DX != 0 || s.DY != tt.dy || s.Clip != image.Rect(0, 20, 400, 280) {
				t.Errorf("the scroll is %+v, want a move of %d in (0,20)-(400,280)", s, tt.dy)
			}
			covers := func(p image.Point) bool {
				for _, r := range s.Redraw {
					if p.In(r) {
						return true
					}
				}
				return false
			}
			for _, r := range tt.redraw {
				for y := r.Min.Y; y < r.Max.Y; y++ {
					for x := r.Min.X; x < r.Max.X; x++ {
						if !covers(image.Pt(x, y)) {
							t.Fatalf("(%d,%d) of %v is not drawn again: %v", x, y, r, s.Redraw)
						}
					}
				}
			}
			for _, p := range tt.noRedraw {
				if covers(p) {
					t.Errorf("%v is drawn again: %v", p, s.Redraw)
				}
			}
		})
	}
}
