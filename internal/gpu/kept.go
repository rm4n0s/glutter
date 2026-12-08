package gpu

import (
	"math"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/ui"
)

// maxKeptCommands is the most commands a picture keeps; a picture that makes more is flattened
// each frame, so that a long text drawn through a small window still costs its visible lines.
const maxKeptCommands = 2048

// KeptCommands keeps what Flatten made of the pictures of the last frame, so that a picture that a
// frame draws again under a translation by whole pixels (a row of a list that scrolled) is not
// flattened again: its commands are moved (SPEC §9.3, step 72.5). A picture
// is kept from the second frame that draws it, and forgotten after a frame that does not, so the
// commands go when their picture goes. Give the same value to the Flatten of each frame of one
// surface; use it on one thread.
//
// Flutter: no counterpart (flutter::RasterCache keeps pixels; this keeps the flattened commands)
type KeptCommands struct {
	// prev are the pictures of the last frame, cur those of the frame being flattened.
	prev, cur map[*ui.Picture]*keptPicture
	// Reused and Made count the pictures of the last frame whose commands were moved, and those
	// that were flattened to be kept.
	Reused, Made int
}

// NewKeptCommands returns a KeptCommands that has seen no frame.
//
// Flutter: no counterpart
func NewKeptCommands() *KeptCommands {
	return &KeptCommands{prev: map[*ui.Picture]*keptPicture{}, cur: map[*ui.Picture]*keptPicture{}}
}

// Len is the number of pictures whose commands are kept.
//
// Flutter: no counterpart
func (k *KeptCommands) Len() int {
	n := 0
	for _, kp := range k.prev {
		if kp.made && kp.ok {
			n++
		}
	}
	return n
}

// keptPicture is what a KeptCommands knows of a picture.
type keptPicture struct {
	// made says that cmds were made: under the transform m, with no clip, all of the picture.
	made bool
	// ok says that cmds can be moved: none has clip shapes and they are not too many.
	ok   bool
	m    ui.Matrix4
	cmds []Command
	// reach is, for each command, the pixels it can change under m (with the margin of outside), or
	// nothing for one that must always be drawn.
	reach []ui.Rect
	// bounded says that every command has a reach (none is a layer or must always be drawn), and all
	// is the box of them: a picture whose box does not reach the part drawn is left out whole, in one
	// test (step 73.2: a grid of 2,000 texts that a frame does not redraw).
	bounded bool
	all     ui.Rect
}

// beginFrame starts the frame of a Flatten.
func (k *KeptCommands) beginFrame() {
	clear(k.cur)
	k.Reused, k.Made = 0, 0
}

// endFrame forgets the pictures that the frame did not draw.
func (k *KeptCommands) endFrame() {
	k.prev, k.cur = k.cur, k.prev
	clear(k.cur)
}

// keepable says that commands made under the transform m and the clip of a state can be moved:
// the transform has no perspective and the clip is a rectangle.
func keepable(st *state) bool {
	return st.clip.IsRect() && !HasPerspective(&st.m)
}

// wholePixelSlack is how far from a whole number of pixels a translation may be and still count as one. The
// transforms are float32: a row that a viewport lays out at a whole number of device pixels of a fractional pixel
// ratio (43.142857 logical pixels at 2.625, step 77.3) moves by 17.999998 device pixels, not 18. A 256th of a pixel
// changes the coverage of an edge by one level in 255 at most.
const wholePixelSlack = 1.0 / 256

// shift returns how far, in whole pixels, the transform b is from a, when the two differ only by
// such a translation, within wholePixelSlack of a whole number of pixels.
func shift(a, b *ui.Matrix4) (dx, dy float32, ok bool) {
	sa, sb := a.Storage(), b.Storage()
	for i := range sa {
		if i != 12 && i != 13 && sa[i] != sb[i] {
			return 0, 0, false
		}
	}
	fx, fy := float64(sb[12])-float64(sa[12]), float64(sb[13])-float64(sa[13])
	rx, ry := math.Round(fx), math.Round(fy)
	if math.Abs(fx-rx) > wholePixelSlack || math.Abs(fy-ry) > wholePixelSlack {
		return 0, 0, false
	}
	return float32(rx), float32(ry), true
}

// kept draws the picture from what was kept of it, and says false when it cannot: the picture
// was not drawn in the last frame, or cannot be kept, or is drawn under another transform than a
// translation by whole pixels of the one it was kept under. A picture of the last frame that has
// not been kept yet is flattened whole, under no clip, and kept.
func (f *flattener) kept(p *ui.Picture, st *state) bool {
	k := f.keep
	kp, ok := k.cur[p]
	if !ok {
		if kp, ok = k.prev[p]; ok {
			k.cur[p] = kp
		} else {
			k.cur[p] = &keptPicture{}
			return false
		}
	}
	if !keepable(st) {
		return false
	}
	if !kp.made {
		kp.made, kp.m = true, st.m
		kp.ok = f.flattenToKeep(p, kp)
		k.Made++
	}
	if !kp.ok {
		return false
	}
	dx, dy, ok := shift(&kp.m, &st.m)
	if !ok {
		return false
	}
	k.Reused++
	cull := f.depth == 0 && !f.part.IsEmpty()
	if cull && kp.bounded && !f.inPart(shiftRect(kp.all, dx, dy)) {
		return true
	}
	for i := range kp.cmds {
		c := kp.cmds[i]
		if c.Kind == CommandEndLayer {
			f.emit(c)
			continue
		}
		if r := kp.reach[i]; cull && r != (ui.Rect{}) && !f.inPart(shiftRect(r, dx, dy)) {
			continue
		}
		s := c.Transform.Storage()
		s[12] += dx
		s[13] += dy
		b := c.Clip.Bounds
		b = ui.Rect{Left: b.Left + float64(dx), Top: b.Top + float64(dy), Right: b.Right + float64(dx), Bottom: b.Bottom + float64(dy)}
		c.Clip = Clip{Bounds: b.Intersect(st.clip.Bounds)}
		f.emit(c)
		if f.err != nil {
			return true
		}
	}
	return true
}

// flattenToKeep flattens all of the picture under the transform of kp and no clip into kp.cmds,
// and says whether they can be kept.
func (f *flattener) flattenToKeep(p *ui.Picture, kp *keptPicture) bool {
	const huge = 1 << 30
	cmds := make([]Command, 0, 16)
	ok := true
	sub := &flattener{sink: func(c *Command) error {
		if len(c.Clip.Shapes) > 0 || len(cmds) >= maxKeptCommands {
			// The error stops the walk; it never leaves this function.
			ok = false
			return errors.New(tagFlattenNotKept, "the picture cannot be kept", "commands", len(cmds))
		}
		cmds = append(cmds, *c)
		return nil
	}}
	if err := sub.picture(p, state{m: kp.m, clip: Clip{Bounds: ui.Rect{Left: -huge, Top: -huge, Right: huge, Bottom: huge}}}); err != nil {
		ok = false
	}
	if sub.err != nil {
		ok = false
	}
	if ok {
		kp.cmds = cmds
		kp.reach = make([]ui.Rect, len(cmds))
		kp.bounded = len(cmds) > 0
		depth := 0
		for i, c := range cmds {
			switch c.Kind {
			case CommandBeginLayer:
				depth++
				continue
			case CommandEndLayer:
				depth--
				continue
			}
			if depth > 0 {
				continue // inside a layer, a command is drawn with the layer
			}
			local, bounded := ui.OpBounds(c.Op)
			if !bounded {
				continue
			}
			if b := c.Transform.TransformRect(local); b.IsFinite() {
				kp.reach[i] = b.Inflate(2)
			}
		}
		for i, c := range cmds {
			if c.Kind != CommandDraw || kp.reach[i] == (ui.Rect{}) {
				kp.bounded = false
				break
			}
			if i == 0 {
				kp.all = kp.reach[i]
			} else {
				kp.all = kp.all.ExpandToInclude(kp.reach[i])
			}
		}
	}
	return ok
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const tagFlattenNotKept = "FlattenNotKept"
