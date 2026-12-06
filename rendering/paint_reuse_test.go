package rendering_test

import (
	"math/rand"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"weak"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/renderhost"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/ui"
)

// reuseLeaf is a leaf of the tests of the reuse of a recording (step 73.3): a box that draws a rectangle of its color,
// counts its paints, and can leave a save open or paint a color that it was given without being marked.
type reuseLeaf struct {
	rendering.RenderBox
	size     ui.Size
	color    uint32
	openSave bool
	// composite makes the leaf need compositing, as a texture does.
	composite bool
	// hidden is a color the leaf paints that changes without MarkNeedsPaint: what CheckPaintReuse finds.
	hidden *uint32
	paints int
}

func newReuseLeaf(w, h float64, color uint32) *reuseLeaf {
	l := &reuseLeaf{size: ui.Size{Width: w, Height: h}, color: color}
	rendering.InitRenderBox(&l.RenderBox, l)
	return l
}

func (l *reuseLeaf) ComputeDryLayout(c rendering.BoxConstraints) ui.Size { return c.Constrain(l.size) }
func (l *reuseLeaf) PerformLayout()                                      { l.SetSize(l.BoxConstraints().Constrain(l.size)) }
func (l *reuseLeaf) AlwaysNeedsCompositing() bool                        { return l.composite }

func (l *reuseLeaf) setColor(c uint32) {
	l.color = c
	l.MarkNeedsPaint()
}

func (l *reuseLeaf) Paint(ctx *rendering.PaintingContext, offset ui.Offset) {
	l.paints++
	canvas := ctx.Canvas()
	if l.openSave {
		canvas.Save()
		canvas.Translate(1, 0)
	}
	p := ui.NewPaint()
	p.SetColor(ui.NewColor(l.color))
	canvas.DrawRect(offset.And(l.Size()), p)
	if l.hidden != nil {
		p.SetColor(ui.NewColor(*l.hidden))
		canvas.DrawCircle(offset, 2, p)
	}
}

// reuseTree is a random tree of the render objects that paint into their parent's picture, with what a frame can
// change in it.
type reuseTree struct {
	root     rendering.Box
	leaves   []*reuseLeaf
	paddings []*rendering.RenderPadding
	clips    []*rendering.RenderClipRect
	moves    []*rendering.RenderTransform
	fades    []*rendering.RenderOpacity
	decos    []*rendering.RenderDecoratedBox
}

// build makes a subtree of the depth, with the random choices of rnd.
func (t *reuseTree) build(rnd *rand.Rand, depth int) rendering.Box {
	if depth == 0 || (depth < 3 && rnd.Intn(4) == 0) {
		l := newReuseLeaf(float64(4+rnd.Intn(30)), float64(4+rnd.Intn(20)), 0xFF000000|rnd.Uint32()>>8)
		t.leaves = append(t.leaves, l)
		return l
	}
	switch rnd.Intn(10) {
	case 0, 1, 2, 9:
		n := 2 + rnd.Intn(3)
		children := make([]rendering.Box, n)
		for i := range children {
			children[i] = t.build(rnd, depth-1)
		}
		dir := painting.AxisHorizontal
		if rnd.Intn(2) == 0 {
			dir = painting.AxisVertical
		}
		return rendering.NewRenderFlex(children, rendering.RenderFlexOpts{Direction: dir, TextDirection: ui.TextDirectionLTR,
			MainAxisSize: rendering.MainAxisSizeMin, CrossAxisAlignment: rendering.CrossAxisAlignmentStart})
	case 3:
		p := rendering.NewRenderPadding(painting.NewEdgeInsetsAll(float64(rnd.Intn(4))), t.build(rnd, depth-1))
		t.paddings = append(t.paddings, p)
		return p
	case 4:
		c := rendering.NewRenderClipRect(t.build(rnd, depth-1), rendering.RenderClipRectOpts{ClipBehavior: ui.ClipHardEdge})
		t.clips = append(t.clips, c)
		return c
	case 5:
		m := rendering.NewRenderTransform(ui.NewMatrix4TranslationValues(float32(rnd.Intn(3)), 0, 0), t.build(rnd, depth-1))
		t.moves = append(t.moves, m)
		return m
	case 6:
		f := rendering.NewRenderOpacity(t.build(rnd, depth-1), rendering.RenderOpacityOpts{Opacity: foundation.Some(1.0)})
		t.fades = append(t.fades, f)
		return f
	case 7:
		d := rendering.NewRenderDecoratedBox(painting.NewBoxDecoration(painting.BoxDecorationOpts{
			Color: foundation.Some(ui.NewColor(0xFF000000 | rnd.Uint32()>>8))}), t.build(rnd, depth-1))
		t.decos = append(t.decos, d)
		return d
	default:
		return rendering.NewRenderRepaintBoundary(t.build(rnd, depth-1))
	}
}

// change makes the change that the frame's random number chooses.
func (t *reuseTree) change(k, v int) {
	switch k % 6 {
	case 0:
		if len(t.leaves) > 0 {
			t.leaves[v%len(t.leaves)].setColor(0xFF000000 | uint32(v)*2654435761>>8)
		}
	case 1:
		if len(t.paddings) > 0 {
			t.paddings[v%len(t.paddings)].SetPadding(painting.NewEdgeInsetsAll(float64(v % 4)))
		}
	case 2:
		if len(t.clips) > 0 {
			b := ui.ClipHardEdge
			if v%2 == 0 {
				b = ui.ClipNone
			}
			t.clips[v%len(t.clips)].SetClipBehavior(b)
		}
	case 3:
		if len(t.moves) > 0 {
			t.moves[v%len(t.moves)].SetTransform(ui.NewMatrix4TranslationValues(float32(v%3), float32(v%2), 0))
		}
	case 4:
		if len(t.fades) > 0 {
			o := 1.0
			if v%3 == 0 {
				o = 0.5 // a layer: the subtree composites
			}
			t.fades[v%len(t.fades)].SetOpacity(o)
		}
	case 5:
		if len(t.decos) > 0 {
			t.decos[v%len(t.decos)].SetDecoration(painting.NewBoxDecoration(painting.BoxDecorationOpts{
				Color: foundation.Some(ui.NewColor(0xFF000000 | uint32(v)*40503))}))
		}
	}
}

// reusePictures are the operations of every picture of the scene, in order.
func reusePictures(s *ui.Scene) [][]ui.DisplayOp {
	var out [][]ui.DisplayOp
	var walk func(l ui.Layer)
	walk = func(l ui.Layer) {
		if p, ok := l.(*ui.PictureLayer); ok {
			out = append(out, p.Picture.DisplayList().Ops())
		}
		for _, c := range l.Children() {
			walk(c)
		}
	}
	walk(s.Root())
	return out
}

// TestPaintReuseRecordsWhatAFreshPaintRecords changes random trees at random for 200 frames: the pictures of the tree
// whose children that did not change have their recordings copied are those of the same tree that paints every child,
// operation by operation, and fewer leaves painted.
func TestPaintReuseRecordsWhatAFreshPaintRecords(t *testing.T) {
	tests := []struct {
		name  string
		seed  int64
		depth int
	}{
		{"shallow", 1, 3},
		{"deep", 2, 7},
		{"wide", 3, 5},
		{"another", 4, 6},
		{"more", 5, 6},
		{"deeper", 6, 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reusing, fresh := &reuseTree{}, &reuseTree{}
			reusing.root = reusing.build(rand.New(rand.NewSource(tt.seed)), tt.depth)
			fresh.root = fresh.build(rand.New(rand.NewSource(tt.seed)), tt.depth)
			sr := renderhost.New(renderhost.Opts{Size: ui.Size{Width: 400, Height: 400}})
			off := rendering.NewDebugOptions()
			off.DisablePaintReuse = true
			sf := renderhost.New(renderhost.Opts{Size: ui.Size{Width: 400, Height: 400}, Debug: off})
			sr.SetRoot(reusing.root)
			sf.SetRoot(fresh.root)
			rnd := rand.New(rand.NewSource(tt.seed * 7))
			for frame := 0; frame < 200; frame++ {
				for n := rnd.Intn(3); n >= 0; n-- {
					k, v := rnd.Intn(60), rnd.Intn(1000)
					reusing.change(k, v)
					fresh.change(k, v)
				}
				sr.Pump()
				sf.Pump()
				a, b := reusePictures(sr.LastScene()), reusePictures(sf.LastScene())
				if len(a) != len(b) {
					t.Fatalf("frame %d: %d pictures with the reuse, %d without", frame, len(a), len(b))
				}
				for i := range a {
					if len(a[i]) != len(b[i]) {
						t.Fatalf("frame %d, picture %d: %d operations with the reuse, %d without", frame, i, len(a[i]), len(b[i]))
					}
					for j := range a[i] {
						if !reflect.DeepEqual(a[i][j], b[i][j]) {
							t.Fatalf("frame %d, picture %d, operation %d: %#v with the reuse, %#v without", frame, i, j, a[i][j], b[i][j])
						}
					}
				}
			}
			pr, pf := 0, 0
			for i := range reusing.leaves {
				pr += reusing.leaves[i].paints
				pf += fresh.leaves[i].paints
			}
			if len(reusing.leaves) < 4 {
				t.Fatalf("the tree has %d leaves", len(reusing.leaves))
			}
			if pr >= pf {
				t.Errorf("the leaves painted %d times with the reuse, %d without: nothing was copied", pr, pf)
			}
		})
	}
}

// TestPaintReusePaintsAgainWhatItCannotCopy paints a tree twice, the second time after a change of a sibling of the
// leaf, so that their boundary paints again: the leaf's recording is copied only when nothing it was painted at or
// under changed.
func TestPaintReusePaintsAgainWhatItCannotCopy(t *testing.T) {
	tests := []struct {
		name   string
		change func(pad *rendering.RenderPadding, clip *rendering.RenderClipRect, move *rendering.RenderTransform, leaf *reuseLeaf)
		debug  func(o *rendering.DebugOptions)
		want   int // the leaf's paints in the second frame
	}{
		{"nothing of the leaf changed", nil, nil, 0},
		{"the leaf moved", func(pad *rendering.RenderPadding, _ *rendering.RenderClipRect, _ *rendering.RenderTransform, _ *reuseLeaf) {
			pad.SetPadding(painting.NewEdgeInsetsAll(3))
		}, nil, 1},
		{"under another clip", func(_ *rendering.RenderPadding, clip *rendering.RenderClipRect, _ *rendering.RenderTransform, _ *reuseLeaf) {
			clip.SetClipBehavior(ui.ClipNone)
		}, nil, 1},
		{"under another transform", func(_ *rendering.RenderPadding, _ *rendering.RenderClipRect, move *rendering.RenderTransform, _ *reuseLeaf) {
			move.SetTransform(ui.NewMatrix4TranslationValues(2, 0, 0))
		}, nil, 1},
		{"it composites", func(_ *rendering.RenderPadding, _ *rendering.RenderClipRect, _ *rendering.RenderTransform, leaf *reuseLeaf) {
			leaf.composite = true
			leaf.MarkNeedsCompositingBitsUpdate()
		}, nil, 2},
		{"its paint leaves a save open", func(_ *rendering.RenderPadding, _ *rendering.RenderClipRect, _ *rendering.RenderTransform, leaf *reuseLeaf) {
			leaf.openSave = true
			leaf.MarkNeedsPaint()
		}, nil, 2},
		{"the reuse is turned off", nil, func(o *rendering.DebugOptions) { o.DisablePaintReuse = true }, 2},
	}
	if foundation.DebugMode {
		tests = append(tests, struct {
			name   string
			change func(pad *rendering.RenderPadding, clip *rendering.RenderClipRect, move *rendering.RenderTransform, leaf *reuseLeaf)
			debug  func(o *rendering.DebugOptions)
			want   int
		}{"under a debug paint option", nil, func(o *rendering.DebugOptions) { o.PaintSizeEnabled = true }, 2})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := rendering.NewDebugOptions()
			if tt.debug != nil {
				tt.debug(o)
			}
			s := renderhost.New(renderhost.Opts{Size: ui.Size{Width: 200, Height: 200}, Debug: o})
			leaf := newReuseLeaf(20, 10, 0xFF102030)
			sibling := newReuseLeaf(20, 10, 0xFF405060)
			move := rendering.NewRenderTransform(ui.NewMatrix4Identity(), leaf)
			clip := rendering.NewRenderClipRect(move, rendering.RenderClipRectOpts{ClipBehavior: ui.ClipHardEdge})
			pad := rendering.NewRenderPadding(painting.NewEdgeInsetsAll(1), clip)
			root := rendering.NewRenderFlex([]rendering.Box{sibling, pad}, rendering.RenderFlexOpts{Direction: painting.AxisVertical,
				TextDirection: ui.TextDirectionLTR, MainAxisSize: rendering.MainAxisSizeMin, CrossAxisAlignment: rendering.CrossAxisAlignmentStart})
			s.SetRoot(root)
			s.Pump()
			sibling.setColor(0xFF708090)
			if tt.change != nil {
				tt.change(pad, clip, move, leaf)
			}
			leaf.paints = 0
			s.Pump()
			sibling.setColor(0xFF8090A0)
			s.Pump()
			if leaf.paints != tt.want {
				t.Errorf("the leaf painted %d times in the two frames after the change, want %d", leaf.paints, tt.want)
			}
		})
	}
}

// TestCheckPaintReuseNamesTheRenderObject paints, with CheckPaintReuse, a leaf whose paint reads a color that changed
// without MarkNeedsPaint: the frame reports PaintReuseMismatch naming it (a debug build's check).
func TestCheckPaintReuseNamesTheRenderObject(t *testing.T) {
	if !foundation.DebugMode {
		t.Skip("CheckPaintReuse is read by debug builds only")
	}
	tests := []struct {
		name    string
		change  bool
		wantErr bool
	}{
		{"a paint that did not change", false, false},
		{"a paint from state that was not marked", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errs []error
			o := rendering.NewDebugOptions()
			o.CheckPaintReuse = true
			s := renderhost.New(renderhost.Opts{Size: ui.Size{Width: 200, Height: 200}, Debug: o, ReportError: func(err error) { errs = append(errs, err) }})
			hidden := uint32(0xFF00FF00)
			leaf := newReuseLeaf(20, 10, 0xFF102030)
			leaf.hidden = &hidden
			sibling := newReuseLeaf(20, 10, 0xFF405060)
			s.SetRoot(rendering.NewRenderFlex([]rendering.Box{sibling, rendering.NewRenderPadding(painting.NewEdgeInsetsAll(1), leaf)},
				rendering.RenderFlexOpts{Direction: painting.AxisVertical, TextDirection: ui.TextDirectionLTR}))
			s.Pump()
			if tt.change {
				hidden = 0xFFFF0000
			}
			sibling.setColor(0xFF708090)
			s.Pump()
			if !tt.wantErr {
				if len(errs) != 0 {
					t.Fatalf("errors = %v, want none", errs)
				}
				return
			}
			if len(errs) == 0 {
				t.Fatal("no error was reported")
			}
			appErr, ok := errors.FromError(errs[0])
			if !ok {
				t.Fatalf("expected *errors.Error, got %T", errs[0])
			}
			if !appErr.HasRoute("PaintingContext.PaintChild->PaintingContext.paintChildReusing->PaintingContext.checkReuse.PaintReuseMismatch") {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if typ, _ := appErr.Metadata["type"].(string); !strings.Contains(typ, "reuseLeaf") {
				t.Errorf("the error names %q, want the leaf", typ)
			}
		})
	}
}

// TestPaintReuseLeaksNoPicture paints a tree whose leaf's recording is copied in every frame: the picture of a frame
// goes when the next frames replace it, since the new picture holds copies of its operations.
func TestPaintReuseLeaksNoPicture(t *testing.T) {
	tests := []struct {
		name   string
		frames int
	}{
		{"one frame later", 2},
		{"many frames later", 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := renderhost.New(renderhost.Opts{Size: ui.Size{Width: 200, Height: 200}})
			s.Host.DiscardScenes = true
			still := newReuseLeaf(20, 10, 0xFF102030)
			bar := newReuseLeaf(20, 10, 0xFF405060)
			s.SetRoot(rendering.NewRenderFlex([]rendering.Box{bar, rendering.NewRenderPadding(painting.NewEdgeInsetsAll(1), still)},
				rendering.RenderFlexOpts{Direction: painting.AxisVertical, TextDirection: ui.TextDirectionLTR}))
			s.Pump()
			var first weak.Pointer[ui.DisplayList]
			var walk func(l rendering.Layer)
			walk = func(l rendering.Layer) {
				if p, ok := l.(*rendering.PictureLayer); ok && p.Picture() != nil {
					first = weak.Make(p.Picture().DisplayList())
				}
				if c, ok := l.(rendering.ContainerLayerLike); ok {
					for ch := c.AsContainerLayer().FirstChild(); ch != nil; ch = ch.AsLayer().NextSibling() {
						walk(ch)
					}
				}
			}
			walk(s.RenderView.Layer())
			if first.Value() == nil {
				t.Fatal("the first frame has no picture")
			}
			for i := 0; i < tt.frames; i++ {
				bar.setColor(0xFF000000 | uint32(i))
				s.Pump()
			}
			if still.paints != 1 {
				t.Errorf("the still leaf painted %d times, want 1", still.paints)
			}
			runtime.GC()
			runtime.GC()
			if first.Value() != nil {
				t.Error("the picture of the first frame is still reachable")
			}
		})
	}
}
