package rendering

import (
	"reflect"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/gpu/opsig"
	"github.com/rm4n0s/glutter/ui"
)

// A render object that does not need paint keeps its recording (SPEC §7, step 73.3).
//
// When a repaint boundary paints, every render object between it and the one that changed was marked as needing
// paint by MarkNeedsPaint, and every other child it paints into the same picture paints what it painted the last
// time, if it is painted at the same offset under the same state of the canvas. Such a child is not painted: the
// operations of its last paint are copied from the picture before into the new one (Canvas.AppendRecorded).
//
// Where those operations are: a child that the boundary (or a layer of it) paints directly keeps the number of its
// picture and its range in it; a child that another object paints keeps its range relative to the start of that
// object's, and the version of that object it was made under. The version of an object counts its paints that were
// not copies, so a copy of a parent moves the ranges of all its descendants with it, and a paint of the parent that
// did not paint a child again leaves that child's range unreachable. A boundary keeps the pictures of its last paint
// until its next, which looks the ranges up in them; the new pictures hold copies of the operations, never the old
// pictures.
//
// Deviation: Flutter paints every child of a repaint boundary that paints (SPEC §12.10).

// alignOps is the fewest operations of a child whose range is made of whole groups (Canvas.Mark), so that a copy of it
// copies its groups as they are; a smaller one is grouped again as it is copied, as a new recording would group it.
const alignOps = 64

// paintRecord is where the operations of the last paint of a render object are.
type paintRecord struct {
	// ok says that the range below is the object's.
	ok bool
	// top says that the object was painted by its boundary's context directly: serial is its picture and ops and
	// groups are where its range starts; otherwise they are counted from the start of the parent's range, made under
	// the parent's paint numbered version.
	top     bool
	serial  uint64
	version uint32
	// ops and groups are where the range starts, and nops and ngroups its length. groups and ngroups count whole
	// groups when aligned is set.
	ops, groups   int
	nops, ngroups int
	aligned       bool
	// offset and state are what the object was painted at and under.
	offset ui.Offset
	state  ui.CanvasState
	// pictures are, for a repaint boundary, the pictures of its last paint.
	pictures []recordedPicture
}

// recordedPicture is a picture of a boundary's paint, with its number.
type recordedPicture struct {
	serial uint64
	list   *ui.DisplayList
}

// paintReuse is what the contexts of one paint of a repaint boundary share.
type paintReuse struct {
	owner *PipelineOwner
	// prev are the pictures of the boundary's last paint, and next those of this one.
	prev, next []recordedPicture
	// check paints the children that would be copied, and compares (DebugOptions.CheckPaintReuse).
	check bool
}

// paintFrame is a render object that a context is painting.
type paintFrame struct {
	obj *RenderObjectBase
	// start is where the object's range starts, in the picture numbered serial; pending says that the context was not
	// recording when the object started, so its range starts at the start of the picture begun since.
	start   ui.CanvasMark
	serial  uint64
	pending bool
	// broken says that the context stopped recording during the object's paint (a layer): the range is not one.
	broken bool
	// version is the version the object will have after the paint; state is the state it started under.
	version uint32
	state   ui.CanvasState
	aligned bool
	// check is the range of the last paint, to compare with this one (DebugOptions.CheckPaintReuse).
	check *recordedRange
}

// recordedRange is a range of a picture.
type recordedRange struct {
	list     *ui.DisplayList
	from, to ui.CanvasMark
}

// beginPaintReuse returns what the contexts of a paint of the boundary share, or nil when its children are all to
// paint: the boundary is not attached, the reuse is turned off, or a debug option paints what a copy would hide.
func (b *RenderObjectBase) beginPaintReuse() *paintReuse {
	o := b.DebugOptions()
	if b.owner == nil || o.DisablePaintReuse || (foundation.DebugMode && (o.PaintSizeEnabled || o.PaintBaselinesEnabled ||
		o.PaintTextLayoutBoxes || o.PaintPointersEnabled || o.RepaintTextRainbowEnabled)) {
		if b.paintRec != nil {
			b.paintRec.pictures = nil
		}
		return nil
	}
	u := &paintReuse{owner: b.owner, check: foundation.DebugMode && o.CheckPaintReuse}
	if b.paintRec != nil {
		u.prev = b.paintRec.pictures
	}
	return u
}

// endPaintReuse keeps the pictures of the boundary's paint for its next.
func (b *RenderObjectBase) endPaintReuse(u *paintReuse) {
	if u == nil {
		return
	}
	if b.paintRec == nil {
		b.paintRec = &paintRecord{}
	}
	b.paintRec.pictures = u.next
}

// locate returns where the operations of the object's last paint are in the pictures of the boundary's last paint.
func (u *paintReuse) locate(b *RenderObjectBase) (list *ui.DisplayList, ops, groups int, ok bool) {
	r := b.paintRec
	if r == nil || !r.ok {
		return nil, 0, 0, false
	}
	if r.top {
		for _, p := range u.prev {
			if p.serial == r.serial {
				return p.list, r.ops, r.groups, true
			}
		}
		return nil, 0, 0, false
	}
	if b.parent == nil {
		return nil, 0, 0, false
	}
	pb := b.parent.AsRenderObject()
	if pb.paintVersion != r.version {
		return nil, 0, 0, false
	}
	list, ops, groups, ok = u.locate(pb)
	return list, ops + r.ops, groups + r.groups, ok
}

// canvasState is the state of the canvas, or of a new one when the context is not recording.
func (c *PaintingContext) canvasState() ui.CanvasState {
	if c.canvas == nil {
		return ui.InitialCanvasState()
	}
	return c.canvas.State()
}

// frameStart returns where the range of the i-th object being painted starts, and in which picture.
func (c *PaintingContext) frameStart(i int) (ui.CanvasMark, uint64) {
	f := &c.frames[i]
	if f.pending && c.canvas != nil {
		f.pending, f.start, f.serial = false, ui.CanvasMark{}, c.serial
	}
	return f.start, f.serial
}

// place writes where a range of the object that starts at start and ends at end is.
func (c *PaintingContext) place(r *paintRecord, start, end ui.CanvasMark) {
	if n := len(c.frames); n == 0 {
		r.top, r.serial, r.ops, r.groups = true, c.serial, start.Ops, start.Groups
	} else {
		ps, _ := c.frameStart(n - 1)
		r.top, r.version, r.ops, r.groups = false, c.frames[n-1].version, start.Ops-ps.Ops, start.Groups-ps.Groups
	}
	r.nops, r.ngroups = end.Ops-start.Ops, end.Groups-start.Groups
}

// paintChildReusing paints a child that is not a repaint boundary into the context, or copies the operations of its
// last paint when it does not need paint and is painted at the same offset under the same state, and notes where its
// operations are.
func (c *PaintingContext) paintChildReusing(child RenderObject, cb *RenderObjectBase, offset ui.Offset) {
	n := len(c.frames)
	if cb.needsCompositingBitsUpdate || cb.needsCompositing || (n > 0 && (cb.parent == nil || c.frames[n-1].obj != cb.parent.AsRenderObject())) {
		// A child that composites pushes layers; one that its parent does not paint is not placed from its parent.
		cb.paintRec = nil
		c.profilePaint(child, cb)
		cb.paintWithContext(c, offset)
		cb.paintVersion++
		return
	}
	parentAligned := n == 0 || c.frames[n-1].aligned
	st := c.canvasState()
	r := cb.paintRec
	var check *recordedRange
	if r != nil && r.ok && !cb.needsPaint && !cb.needsLayout && r.offset == offset && r.state == st {
		if r.nops == 0 {
			if !c.reuse.check {
				var at ui.CanvasMark
				if c.canvas != nil {
					at = c.canvas.Mark(false)
				}
				c.place(r, at, at)
				r.aligned = false
				return
			}
			check = &recordedRange{}
		} else if list, ops, groups, ok := c.reuse.locate(cb); ok {
			src := recordedRange{list: list, from: ui.CanvasMark{Ops: ops, Groups: groups}, to: ui.CanvasMark{Ops: ops + r.nops, Groups: groups + r.ngroups}}
			if !c.reuse.check {
				aligned := r.nops >= alignOps && parentAligned
				canvas := c.Canvas()
				start := canvas.Mark(aligned || r.aligned)
				if canvas.AppendRecorded(src.list, src.from, src.to, r.aligned) {
					end := canvas.Mark(aligned || r.aligned)
					c.place(r, start, end)
					r.aligned = aligned
					return
				}
				// The range is not one of the picture: paint.
			} else {
				check = &src
			}
		}
	}
	aligned := r != nil && r.ok && r.nops >= alignOps && parentAligned
	f := paintFrame{obj: cb, version: cb.paintVersion + 1, state: st, aligned: aligned, check: check}
	if c.canvas != nil {
		f.start, f.serial = c.canvas.Mark(aligned), c.serial
	} else {
		f.pending = true
	}
	c.frames = append(c.frames, f)
	c.profilePaint(child, cb)
	cb.paintWithContext(c, offset)
	n = len(c.frames) - 1
	start, _ := c.frameStart(n)
	f = c.frames[n]
	c.frames = c.frames[:n]
	cb.paintVersion = f.version
	if r == nil {
		r = &paintRecord{}
		cb.paintRec = r
	}
	if f.broken || c.canvasState() != f.state {
		r.ok = false
		return
	}
	end := start
	if c.canvas != nil {
		end = c.canvas.Mark(aligned)
	}
	c.place(r, start, end)
	r.ok, r.aligned, r.offset, r.state = true, aligned, offset, f.state
	if f.check != nil {
		c.checkReuse(child, *f.check, start, end)
	}
}

// profilePaint calls DebugOptions.OnProfilePaint for a child that paints.
func (c *PaintingContext) profilePaint(child RenderObject, cb *RenderObjectBase) {
	if foundation.DebugMode {
		if o := cb.DebugOptions(); o.OnProfilePaint != nil {
			o.OnProfilePaint(child)
		}
	}
}

// checkReuse panics when the operations a child painted differ from those of its last paint, which would have been
// copied (DebugOptions.CheckPaintReuse).
func (c *PaintingContext) checkReuse(child RenderObject, old recordedRange, start, end ui.CanvasMark) {
	var now []ui.DisplayOp
	if c.canvas != nil {
		now = c.canvas.RecordedOps(start, end)
	}
	var was []ui.DisplayOp
	if old.list != nil {
		was = old.list.Ops()[old.from.Ops:old.to.Ops]
	}
	at := -1
	if len(now) != len(was) {
		at = min(len(now), len(was))
	} else {
		for i := range now {
			if !sameOp(was[i], now[i]) {
				at = i
				break
			}
		}
	}
	if at >= 0 {
		panic(errors.New(tagPaintReuseMismatch, "a render object that did not need paint painted other operations than in its last paint: "+
			"it paints from state that MarkNeedsPaint does not cover",
			"object", foundation.DescribeIdentity(child), "type", reflect.TypeOf(child).String(), "op", at, "ops", len(now), "lastOps", len(was)))
	}
}

// sameOp says whether two operations draw the same: their signatures (opsig) when both have one, or their values.
func sameOp(a, b ui.DisplayOp) bool {
	sa, oka := opsig.Op(a)
	sb, okb := opsig.Op(b)
	if oka && okb {
		return sa == sb
	}
	return reflect.DeepEqual(a, b)
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const tagPaintReuseMismatch = "PaintReuseMismatch"

// PaintReuseEnv is the environment variable that, set to "0", makes every render object paint whenever its repaint
// boundary paints, as DebugOptions.DisablePaintReuse does (step 73.3).
//
// Flutter: no counterpart
const PaintReuseEnv = "GLUTTER_PAINT_REUSE"

// CheckPaintReuseEnv is the environment variable that, set to "1" in a debug build, paints every child whose
// operations would be copied and compares them with those of its last paint, as DebugOptions.CheckPaintReuse does.
//
// Flutter: no counterpart
const CheckPaintReuseEnv = "GLUTTER_DEV_CHECK_PAINT_REUSE"

// ApplyPaintReuseEnv sets DisablePaintReuse and, in a debug build, CheckPaintReuse from the environment that getenv
// reads (PaintReuseEnv, CheckPaintReuseEnv). RunApp and gluttertest call it with os.Getenv.
//
// Flutter: no counterpart
func (o *DebugOptions) ApplyPaintReuseEnv(getenv func(string) string) {
	if getenv(PaintReuseEnv) == "0" {
		o.DisablePaintReuse = true
	}
	if foundation.DebugMode && getenv(CheckPaintReuseEnv) == "1" {
		o.CheckPaintReuse = true
	}
}
