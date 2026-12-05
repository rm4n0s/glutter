package ui

import "testing"

func fill(argb uint32) *Paint {
	p := NewPaint()
	p.SetColor(NewColor(argb))
	return p
}

// TestACanvasDividesItsOperationsIntoGroups checks the groups that a canvas makes as it records
// (step 72.4): none for a small picture, compact runs in order that cover every operation, a big
// drawing apart from the small ones after it, layers marked, clipped drawings counted as drawing
// nothing, and bounds in the coordinates the canvas started with.
func TestACanvasDividesItsOperationsIntoGroups(t *testing.T) {
	cells := func(c *Canvas, n int) {
		for i := 0; i < n; i++ {
			c.DrawRect(NewRectFromLTWH(float64(i%40*20), float64(i/40*20), 16, 16), fill(0xFF404040))
		}
	}
	tests := []struct {
		name   string
		record func(c *Canvas)
		check  func(t *testing.T, ops []DisplayOp, groups []OpGroup)
	}{
		{"a small picture has none", func(c *Canvas) { cells(c, groupMinOps-1) }, func(t *testing.T, _ []DisplayOp, groups []OpGroup) {
			if groups != nil {
				t.Errorf("groups = %v, want none", groups)
			}
		}},
		{"a grid of cells", func(c *Canvas) { cells(c, 400) }, func(t *testing.T, ops []DisplayOp, groups []OpGroup) {
			for _, g := range groups {
				if !g.Draws || g.Layer || g.Unbounded || g.End-g.Start > groupMaxOps {
					t.Fatalf("group %+v", g)
				}
				if a := (g.Bounds.Width() + 2) * (g.Bounds.Height() + 2); a > groupSpread*18*18 {
					t.Errorf("group %+v covers %v square pixels, more than %d cells", g, a, groupSpread)
				}
			}
		}},
		{"a background, a bar and cells", func(c *Canvas) {
			c.DrawRect(NewRectFromLTWH(0, 0, 800, 600), fill(0xFFFFFFFF))
			c.DrawRect(NewRectFromLTWH(0, 0, 700, 10), fill(0xFF3060D0))
			c.Translate(0, 12)
			cells(c, 100)
		}, func(t *testing.T, _ []DisplayOp, groups []OpGroup) {
			if g := groups[0]; g.Start != 0 || g.End != 1 {
				t.Errorf("the background is in %+v, want a group of its own", g)
			}
			// The transform after the bar draws nothing: it is in the bar's group.
			if g := groups[1]; g.Start != 1 || g.End != 3 || g.Bounds != NewRectFromLTWH(0, 0, 700, 10) {
				t.Errorf("the bar is in %+v, want a group of its own", g)
			}
			if g := groups[2]; g.Bounds.Top != 12 {
				t.Errorf("the first cells are in %+v, want them moved down by the transform", g)
			}
		}},
		{"a layer", func(c *Canvas) {
			cells(c, 20)
			c.SaveLayer(nil, fill(0x80000000))
			cells(c, 40)
			c.Restore()
			cells(c, 20)
		}, func(t *testing.T, ops []DisplayOp, groups []OpGroup) {
			for _, g := range groups {
				inLayer := g.End > 20 && g.Start <= 61
				if g.Layer != inLayer {
					t.Errorf("group %+v: Layer = %v, want %v", g, g.Layer, inLayer)
				}
			}
		}},
		{"drawings clipped away", func(c *Canvas) {
			cells(c, 40)
			c.Save()
			c.ClipRect(Rect{})
			cells(c, 40)
			c.Restore()
		}, func(t *testing.T, ops []DisplayOp, groups []OpGroup) {
			for _, g := range groups {
				if g.Start > 42 && g.Draws {
					t.Errorf("group %+v of clipped drawings draws", g)
				}
			}
		}},
		{"a paint that fills the clip", func(c *Canvas) {
			cells(c, 40)
			c.DrawPaint(fill(0x20FF0000))
			cells(c, 40)
		}, func(t *testing.T, ops []DisplayOp, groups []OpGroup) {
			for _, g := range groups {
				fills := g.Start <= 40 && g.End > 40
				if fills != (g.Start == 40 && g.End == 41) {
					t.Errorf("the paint is in %+v, want a group of its own", g)
				}
				if fills && g.Bounds != RectLargest {
					t.Errorf("the paint reaches %v, want the clip", g.Bounds)
				}
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := NewPictureRecorder()
			tt.record(NewCanvas(rec))
			list := rec.EndRecording().DisplayList()
			ops, groups := list.Ops(), list.Groups()
			next := 0
			for _, g := range groups {
				if g.Start != next || g.End <= g.Start {
					t.Fatalf("group %+v does not start at %d", g, next)
				}
				next = g.End
			}
			if groups != nil && next != len(ops) {
				t.Fatalf("the groups end at %d of %d operations", next, len(ops))
			}
			tt.check(t, ops, groups)
		})
	}
	if NewPictureFromOps(RectLargest, make([]DisplayOp, 100)).DisplayList().Groups() != nil {
		t.Error("a picture made from operations has groups")
	}
}
