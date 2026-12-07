package ui

import "math"

// OpGroup is a run of the operations of a picture, in the order they were recorded, with the
// rectangle that holds every pixel they can change. A canvas divides what it records into groups
// as it records it, so that a renderer that draws a part of a picture, or that looks for what
// changed in it, visits only the groups that reach that part (SPEC §9.3).
//
// Flutter: no counterpart (SkBBoxHierarchy, which Skia's SkPictureRecorder fills)
type OpGroup struct {
	// Start and End are the operations of the group: DisplayList.Ops()[Start:End].
	Start, End int
	// Bounds holds every pixel that the operations of the group can change, in the coordinates
	// the canvas started with, cut to the clip they were recorded under. It is meaningful when
	// Draws is set and Unbounded is not.
	Bounds Rect
	// Draws says that an operation of the group can change pixels; a group of saves, clips and
	// transforms only, or of operations that are clipped away, has none.
	Draws bool
	// Unbounded says that an operation of the group reaches pixels that cannot be bounded (its
	// transform does not keep a rectangle finite).
	Unbounded bool
	// Layer says that the group has a SaveLayer, a Restore of one, or operations drawn inside one:
	// it is visited whole whatever it reaches, since a layer is composited as one.
	Layer bool
}

const (
	// groupMaxOps is the most operations a group holds.
	groupMaxOps = 32
	// groupSpread is how many times the area of its smallest operation the bounds of a group
	// may cover.
	groupSpread = 8
	// groupMinOps is the fewest operations a picture has for its groups to be kept: the
	// renderers visit every operation of a smaller one.
	groupMinOps = 16
	// groupCell is the side of the squares of a grid, in the coordinates the canvas started with:
	// the drawing operations of a group start (their top left corner) in one square. Where a group
	// ends otherwise depends on what came before it in the group, so a drawing that changes its
	// size (a bar that grows) would move the ends of every group after it in the picture, and a
	// renderer that compares the groups of two frames would find all of them changed. A square
	// ends the groups of what came before it wherever they ended: a drawing that changes moves the
	// groups of its square only (step 73.7).
	groupCell = 128
)

// groupMaker is the group that a canvas is filling.
type groupMaker struct {
	start int
	// bounds holds what the group reaches so far, when draws is set.
	bounds    Rect
	draws     bool
	unbounded bool
	// least is the smallest area that an operation of the group reaches, grown by a pixel on each
	// side: the group is closed before its bounds exceed groupSpread times it, so that a change of
	// one of its operations, which damages the whole group, damages little more than it would.
	least float64
	layer bool
	// cellX and cellY are the square of groupCell that the drawing operations of the group start
	// in, when draws is set and unbounded is not.
	cellX, cellY int
}

// cellOf is the square of groupCell that a rectangle starts in.
func cellOf(r Rect) (x, y int) {
	return int(math.Floor(r.Left / groupCell)), int(math.Floor(r.Top / groupCell))
}

// grownArea is the area of a rectangle grown by a pixel on each side: what a hairline reaches.
func grownArea(r Rect) float64 { return (r.Right - r.Left + 2) * (r.Bottom - r.Top + 2) }

// group adds the operation about to be recorded, the len(c.ops)-th, to the group being made,
// first closing that group when the operation would make it too large or too spread out.
// restoresLayer says that the operation is the Restore of a SaveLayer.
func (c *Canvas) group(op DisplayOp, restoresLayer bool) {
	n := len(c.ops)
	g := &c.groupNow
	box, draws, unbounded := Rect{}, false, false
	layer := restoresLayer || c.layers > 0
	switch op.(type) {
	case OpSave, OpRestore, OpTransform, OpClipRect, OpClipRRect, OpClipRSuperellipse, OpClipPath:
	case OpSaveLayer:
		// The layer's blend and filters can change every pixel it is composited on: as far as the
		// clip reaches, which SaveLayer has narrowed to its bounds.
		layer = true
		box, draws, unbounded = c.clipReach()
	default:
		box, draws, unbounded = c.reach(op)
	}
	if count := n - g.start; count > 0 {
		closeIt := count >= groupMaxOps
		if !closeIt && draws && (g.draws || g.unbounded) {
			if unbounded || g.unbounded {
				closeIt = true
			} else if x, y := cellOf(box); x != g.cellX || y != g.cellY {
				closeIt = true
			} else {
				closeIt = grownArea(g.bounds.ExpandToInclude(box)) > groupSpread*min(g.least, grownArea(box))
			}
		}
		if closeIt {
			c.closeGroup(n)
		}
	}
	if layer {
		g.layer = true
	}
	if !draws {
		return
	}
	if unbounded {
		g.unbounded, c.reachUnbounded = true, true
		return
	}
	if g.draws {
		g.bounds, g.least = g.bounds.ExpandToInclude(box), min(g.least, grownArea(box))
	} else {
		g.bounds, g.least, g.draws = box, grownArea(box), true
		g.cellX, g.cellY = cellOf(box)
	}
	if c.reachAny {
		c.reach0 = c.reach0.ExpandToInclude(box)
	} else {
		c.reach0, c.reachAny = box, true
	}
}

// reach is the rectangle, in the coordinates the canvas started with, that a drawing operation
// reaches under the current transform and clip; false when it is clipped away, and unbounded
// when it cannot be bounded.
func (c *Canvas) reach(op DisplayOp) (box Rect, draws, unbounded bool) {
	clip := c.state.clip
	if clip == (Rect{}) {
		return Rect{}, false, false
	}
	local, ok := OpBounds(op)
	if !ok {
		return c.clipReach()
	}
	if m := &c.state.ctm.storage; m[0] == 1 && m[1] == 0 && m[3] == 0 && m[4] == 0 && m[5] == 1 && m[7] == 0 && m[15] == 1 {
		// A translation, as most of a picture of a user interface is drawn under.
		dx, dy := float64(m[12]), float64(m[13])
		box = Rect{Left: local.Left + dx, Top: local.Top + dy, Right: local.Right + dx, Bottom: local.Bottom + dy}
	} else {
		box = c.state.ctm.TransformRect(local)
	}
	if !box.IsFinite() {
		return c.clipReach()
	}
	box = box.Intersect(clip)
	if box.Right < box.Left || box.Bottom < box.Top {
		return Rect{}, false, false
	}
	return box, true, false
}

// clipReach is what an operation that fills the clip reaches.
func (c *Canvas) clipReach() (box Rect, draws, unbounded bool) {
	clip := c.state.clip
	if clip == (Rect{}) {
		return Rect{}, false, false
	}
	if !clip.IsFinite() {
		return Rect{}, true, true
	}
	return clip, true, false
}

// closeGroup ends the group being made before the end-th operation and starts the next there.
func (c *Canvas) closeGroup(end int) {
	g := &c.groupNow
	if end > g.start {
		c.groups = append(c.groups, OpGroup{Start: g.start, End: end, Bounds: g.bounds, Draws: g.draws || g.unbounded, Unbounded: g.unbounded, Layer: g.layer})
	}
	*g = groupMaker{start: end}
}

// endGroups closes the last group and returns every group, and whether the renderers are to see them: not for a
// picture of a few operations or of one group.
func (c *Canvas) endGroups() ([]OpGroup, bool) {
	c.closeGroup(len(c.ops))
	groups := c.groups
	c.groups = nil
	return groups, len(c.ops) >= groupMinOps && len(groups) >= 2
}

// Groups returns the groups of operations that the canvas made while it recorded the list, in
// order, covering every operation once; nil when the list was not divided (a picture of a few
// operations, or one made by NewPictureFromOps): a renderer then visits every operation. The
// slice is the list's own: callers must not change it.
//
// Flutter: no counterpart (SkBigPicture's bounding-box hierarchy)
func (d *DisplayList) Groups() []OpGroup { return d.groups }

// Reach returns a rectangle, in the coordinates the canvas started with, that holds every pixel
// the list can change, and false when the list was not recorded by a canvas or reaches pixels that
// cannot be bounded. A list that draws nothing has an empty rectangle.
//
// Flutter: no counterpart (SkPicture::approximateBounds, which is the cull rectangle)
func (d *DisplayList) Reach() (Rect, bool) { return d.reach, d.reachKnown }
