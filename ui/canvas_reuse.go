package ui

import "slices"

// CanvasState is the state a canvas draws under at a point of its recording: the transform, the bounds of the clip,
// the depth of the save stack and the number of layers open. A drawing made under two equal states records the same
// operations and the same groups, which is what package rendering needs to keep the recording of a render object
// whose paint did not change (SPEC §7, step 73.3). It is comparable with ==.
//
// Flutter: no counterpart
type CanvasState struct {
	ctm           Matrix4
	clip          Rect
	depth, layers int
}

// InitialCanvasState is the state of a new canvas made with no cull rectangle: the one a canvas that a
// rendering.PaintingContext starts has.
//
// Flutter: no counterpart
func InitialCanvasState() CanvasState {
	return CanvasState{ctm: *NewMatrix4Identity(), clip: RectLargest}
}

// State returns the state the canvas draws under now.
//
// Flutter: no counterpart
func (c *Canvas) State() CanvasState {
	return CanvasState{ctm: c.state.ctm, clip: c.state.clip, depth: len(c.stack), layers: c.layers}
}

// CanvasMark is a point of the recording of a canvas.
//
// Flutter: no counterpart
type CanvasMark struct {
	// Ops is the number of operations recorded before the point, and Groups the number of groups of operations closed
	// before it (OpGroup).
	Ops, Groups int
}

// Mark returns the point the recording has reached. With closeGroup the group being filled is closed first, so that
// what is recorded next starts a group: the operations between two such marks are then made of whole groups, which
// AppendRecorded can copy as they are.
//
// Flutter: no counterpart
func (c *Canvas) Mark(closeGroup bool) CanvasMark {
	if closeGroup && c.recorder != nil {
		c.closeGroup(len(c.ops))
	}
	return CanvasMark{Ops: len(c.ops), Groups: len(c.groups)}
}

// RecordedOps returns the operations recorded between two marks of the recording that goes on, for a check that
// compares them with an earlier recording. The slice is the canvas's own: callers must not change it or keep it.
//
// Flutter: no counterpart
func (c *Canvas) RecordedOps(from, to CanvasMark) []DisplayOp {
	if from.Ops < 0 || from.Ops > to.Ops || to.Ops > len(c.ops) {
		return nil
	}
	return c.ops[from.Ops:to.Ops]
}

// AppendRecorded records again the operations of a list between two marks of the canvas that recorded it. They must
// have been drawn under the state this canvas has now, and have left the state as they found it (SPEC §7, step 73.3).
// With groups, the marks were taken with the group closed and the groups between them are copied with the
// operations, starting a group before them and another after them; without, each operation is grouped as it would
// be if it were drawn again, so that the picture is the one a new recording makes. It returns false, and records
// nothing, when the marks are not a range of the list or the canvas is no longer recording.
//
// Flutter: no counterpart
func (c *Canvas) AppendRecorded(list *DisplayList, from, to CanvasMark, groups bool) bool {
	if c.recorder == nil || list == nil || from.Ops < 0 || from.Ops > to.Ops || to.Ops > len(list.ops) {
		return false
	}
	if !groups {
		for _, op := range list.ops[from.Ops:to.Ops] {
			c.replay(op)
		}
		return true
	}
	all := list.all
	if from.Groups < 0 || from.Groups > to.Groups || to.Groups > len(all) {
		return false
	}
	if from.Groups == to.Groups {
		return from.Ops == to.Ops
	}
	if all[from.Groups].Start != from.Ops || all[to.Groups-1].End != to.Ops {
		return false
	}
	c.closeGroup(len(c.ops))
	shift := len(c.ops) - from.Ops
	c.ops = append(c.ops, list.ops[from.Ops:to.Ops]...)
	// One allocation for the copied groups, not one for each doubling: a frame that copies the recordings of thousands of
	// operations would otherwise make garbage twice their size (step 73.7).
	c.groups = slices.Grow(c.groups, to.Groups-from.Groups)
	for _, g := range all[from.Groups:to.Groups] {
		g.Start += shift
		g.End += shift
		c.groups = append(c.groups, g)
		switch {
		case g.Unbounded:
			c.reachUnbounded = true
		case !g.Draws:
		case c.reachAny:
			c.reach0 = c.reach0.ExpandToInclude(g.Bounds)
		default:
			c.reach0, c.reachAny = g.Bounds, true
		}
	}
	c.groupNow = groupMaker{start: len(c.ops)}
	return true
}

// replay records an operation of another list as the canvas method that made it would: it changes the state as
// the method does and groups the operation, but records the value as it is.
func (c *Canvas) replay(op DisplayOp) {
	switch o := op.(type) {
	case OpSave:
		c.stack = append(c.stack, c.state)
		c.record(op)
	case OpSaveLayer:
		c.stack = append(c.stack, c.state)
		c.stack[len(c.stack)-1].layer = true
		if o.HasBounds {
			c.intersectClip(c.state.ctm.TransformRect(o.Bounds))
		}
		c.record(op)
		c.layers++
	case OpRestore:
		c.Restore()
	case OpTransform:
		c.state.ctm.MultiplyBy(&o.Matrix)
		c.record(op)
	case OpClipRect:
		c.record(op)
		if o.Op == ClipOpIntersect {
			c.intersectClip(c.state.ctm.TransformRect(o.Rect))
		} else if c.state.ctm.preservesRects() {
			c.differenceClip(c.state.ctm.TransformRect(o.Rect))
		}
	case OpClipRRect:
		c.record(op)
		c.intersectClip(c.state.ctm.TransformRect(o.RRect.OuterRect()))
	case OpClipRSuperellipse:
		c.record(op)
		c.intersectClip(c.state.ctm.TransformRect(o.RSuperellipse.OuterRect()))
	case OpClipPath:
		c.record(op)
		c.intersectClip(c.state.ctm.TransformRect(o.Path.GetBounds()))
	default:
		c.record(op)
	}
}
