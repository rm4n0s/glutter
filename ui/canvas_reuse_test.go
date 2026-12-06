package ui

import (
	"reflect"
	"testing"
)

// drawRun records a run of operations of a child: a save, a transform, a clip, some rectangles and a restore, as a
// render object's paint does.
func drawRun(c *Canvas, at float64, n int) {
	c.Save()
	c.Translate(at, 0)
	c.ClipRect(NewRectFromLTWH(0, 0, 400, 400))
	p := NewPaint()
	for i := 0; i < n; i++ {
		p.SetColor(NewColor(0xFF000000 | uint32(i*977)))
		c.DrawRect(NewRectFromLTWH(float64(i%20)*12, float64(i/20)*12, 10, 10), p)
	}
	c.Restore()
}

// TestAppendRecordedRecordsWhatTheCanvasWouldRecord records a picture with a run in the middle, then a second
// picture that copies the run from the first instead of drawing it: the operations are the same, the groups the
// same when the run is grouped again, and copied as they are when it was made of whole groups.
func TestAppendRecordedRecordsWhatTheCanvasWouldRecord(t *testing.T) {
	tests := []struct {
		name   string
		n      int
		groups bool
	}{
		{"a few operations grouped again", 3, false},
		{"many operations grouped again", 200, false},
		{"many operations with their groups", 200, true},
		{"nothing", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := func(middle func(c *Canvas)) *DisplayList {
				r := NewPictureRecorder()
				c := NewCanvas(r)
				drawRun(c, 0, 40)
				middle(c)
				drawRun(c, 30, 40)
				return r.EndRecording().DisplayList()
			}
			var from, to CanvasMark
			first := record(func(c *Canvas) {
				from = c.Mark(tt.groups)
				drawRun(c, 5, tt.n)
				to = c.Mark(tt.groups)
			})
			fresh := record(func(c *Canvas) {
				c.Mark(tt.groups)
				drawRun(c, 5, tt.n)
				c.Mark(tt.groups)
			})
			copied := record(func(c *Canvas) {
				c.Mark(tt.groups)
				if !c.AppendRecorded(first, from, to, tt.groups) {
					t.Fatal("AppendRecorded refused the range")
				}
				c.Mark(tt.groups)
			})
			if !reflect.DeepEqual(copied.Ops(), fresh.Ops()) {
				t.Errorf("the operations differ: %d copied, %d drawn", len(copied.Ops()), len(fresh.Ops()))
			}
			if !reflect.DeepEqual(copied.all, fresh.all) {
				t.Errorf("the groups differ:\n%v copied\n%v drawn", copied.all, fresh.all)
			}
			if a, b := fmtReach(copied), fmtReach(fresh); a != b {
				t.Errorf("the reach is %s copied, %s drawn", a, b)
			}
		})
	}
}

func fmtReach(d *DisplayList) string {
	r, ok := d.Reach()
	return r.String() + map[bool]string{true: " known", false: " unknown"}[ok]
}

// TestAppendRecordedRefusesWhatIsNotARange gives AppendRecorded marks that are not a range of the list.
func TestAppendRecordedRefusesWhatIsNotARange(t *testing.T) {
	r := NewPictureRecorder()
	c := NewCanvas(r)
	drawRun(c, 0, 40)
	from := c.Mark(true)
	drawRun(c, 0, 40)
	to := c.Mark(true)
	list := r.EndRecording().DisplayList()
	tests := []struct {
		name     string
		list     *DisplayList
		from, to CanvasMark
		groups   bool
	}{
		{"no list", nil, from, to, false},
		{"backwards", list, to, from, false},
		{"past the end", list, from, CanvasMark{Ops: to.Ops + 1, Groups: to.Groups}, false},
		{"groups past the end", list, from, CanvasMark{Ops: to.Ops, Groups: to.Groups + 100}, true},
		{"not whole groups", list, CanvasMark{Ops: from.Ops + 1, Groups: from.Groups}, to, true},
		{"operations without groups", list, CanvasMark{Ops: from.Ops, Groups: from.Groups}, CanvasMark{Ops: to.Ops, Groups: from.Groups}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r2 := NewPictureRecorder()
			c2 := NewCanvas(r2)
			if c2.AppendRecorded(tt.list, tt.from, tt.to, tt.groups) {
				t.Error("AppendRecorded took the range")
			}
			if n := len(r2.EndRecording().DisplayList().Ops()); n != 0 {
				t.Errorf("%d operations were recorded", n)
			}
		})
	}
}

// TestCanvasStateIsWhatADrawingDependsOn compares the states of canvases.
func TestCanvasStateIsWhatADrawingDependsOn(t *testing.T) {
	tests := []struct {
		name string
		do   func(c *Canvas)
		same bool
	}{
		{"nothing", func(*Canvas) {}, true},
		{"a drawing", func(c *Canvas) { c.DrawRect(NewRectFromLTWH(0, 0, 1, 1), NewPaint()) }, true},
		{"a translation", func(c *Canvas) { c.Translate(1, 0) }, false},
		{"a clip", func(c *Canvas) { c.ClipRect(NewRectFromLTWH(0, 0, 10, 10)) }, false},
		{"a save", func(c *Canvas) { c.Save() }, false},
		{"a layer", func(c *Canvas) { c.SaveLayer(nil, NewPaint()) }, false},
		{"a save restored", func(c *Canvas) { c.Save(); c.Translate(3, 3); c.Restore() }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewCanvas(NewPictureRecorder())
			if c.State() != InitialCanvasState() {
				t.Fatal("a new canvas is not in the initial state")
			}
			tt.do(c)
			if got := c.State() == InitialCanvasState(); got != tt.same {
				t.Errorf("the state is the initial one: %v, want %v", got, tt.same)
			}
		})
	}
}
