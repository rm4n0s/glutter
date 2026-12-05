package gpu_test

import (
	"fmt"
	"image"
	"math"
	"math/rand"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/gpu/soft"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// groupText makes the laid-out paragraphs of the tests of the groups, with the bundled fonts.
func groupText() func(s string, argb uint32) *ui.Paragraph {
	engine := proof.BundledTextEngine()
	return func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(200))
		return p
	}
}

// randomGroupedPicture records n drawings of random kinds at random places, some under
// transforms, clips and layers, nested in saves, with a picture drawn inside it now and then.
func randomGroupedPicture(rng *rand.Rand, n int, text func(string, uint32) *ui.Paragraph, img *ui.Image) *ui.Picture {
	return gputest.PictureOf(func(c *ui.Canvas) {
		depth := 0
		for i := 0; i < n; i++ {
			x, y := float64(rng.Intn(4*gputest.PartialWidth))/4, float64(rng.Intn(4*gputest.PartialHeight))/4
			color := 0xFF000000 | uint32(rng.Intn(1<<24))
			r := ui.NewRectFromLTWH(x, y, float64(4+rng.Intn(40)), float64(2+rng.Intn(30)))
			switch rng.Intn(16) {
			case 0:
				c.Save()
				depth++
				c.Translate(float64(rng.Intn(40)-20), float64(rng.Intn(40)-20))
			case 1:
				if depth > 0 {
					c.Restore()
					depth--
				}
			case 2:
				c.Save()
				depth++
				c.ClipRect(r.Inflate(30))
			case 3:
				c.DrawCircle(r.Center(), 6, gputest.StrokePaint(color, 3, ui.StrokeCapRound, ui.StrokeJoinRound))
			case 4:
				c.DrawParagraph(text([]string{"text", "a longer text", "Glutter"}[rng.Intn(3)], color), ui.Offset{Dx: x, Dy: y})
			case 5:
				p := ui.NewPath()
				p.AddRRect(ui.NewRRectFromRectXY(r, 4, 4))
				c.DrawShadow(p, ui.NewColor(color), float64(rng.Intn(10)), false)
			case 6:
				c.DrawLine(ui.Offset{Dx: x, Dy: y}, ui.Offset{Dx: x + float64(rng.Intn(60)), Dy: y}, gputest.StrokePaint(color, 0, ui.StrokeCapButt, ui.StrokeJoinMiter))
			case 7:
				c.Save()
				c.Translate(x, y)
				c.Rotate(0.4)
				c.DrawRect(ui.NewRectFromLTWH(0, 0, 20, 12), gputest.FillPaint(color))
				c.Restore()
			case 8:
				c.DrawImageRect(img, ui.NewRectFromLTWH(0, 0, 24, 24), r, ui.NewPaint())
			case 9:
				inner := gputest.PictureOf(func(c *ui.Canvas) {
					c.DrawRect(ui.NewRectFromLTWH(0, 0, 10, 10), gputest.FillPaint(color))
					c.DrawOval(ui.NewRectFromLTWH(8, 8, 14, 9), gputest.FillPaint(color^0xFFFFFF))
				})
				c.Save()
				c.Translate(x, y)
				c.DrawPicture(inner)
				c.Restore()
			case 10:
				layer := gputest.FillPaint(0x80336699)
				layer.SetBlendMode(ui.BlendModeMultiply)
				c.SaveLayer(&r, layer)
				c.DrawOval(r, gputest.FillPaint(color))
				c.Restore()
			case 11:
				c.Save()
				c.ClipRect(r)
				c.DrawColor(ui.NewColor(color&0x90FFFFFF), ui.BlendModeSrcOver)
				c.Restore()
			default:
				c.DrawRect(r, gputest.FillPaint(color))
			}
		}
		for ; depth > 0; depth-- {
			c.Restore()
		}
	})
}

// groupPictures are pictures to check the groups of: those of frames of gputest.PartialFrames and
// random ones.
func groupPictures(t *testing.T) []*ui.Picture {
	text := groupText()
	var pics []*ui.Picture
	for _, s := range gputest.PartialFrames(1, text) {
		pics = append(pics, picturesOf(s.Root())...)
	}
	rng := rand.New(rand.NewSource(724))
	img := gputest.Pattern(24)
	for i := 0; i < 3; i++ {
		pics = append(pics, randomGroupedPicture(rng, 60+rng.Intn(200), text, img))
	}
	// A grid of texts with a bar, as the benchmark's scene of one bar among 2,000 texts.
	pics = append(pics, gputest.PictureOf(func(c *ui.Canvas) {
		c.DrawRect(ui.NewRectFromLTWH(0, 0, gputest.PartialWidth, gputest.PartialHeight), gputest.FillPaint(0xFFFFFFFF))
		c.DrawRect(ui.NewRectFromLTWH(0, 0, 300, 10), gputest.FillPaint(0xFF3060D0))
		for r := 0; r < 16; r++ {
			for col := 0; col < 18; col++ {
				c.DrawParagraph(text(fmt.Sprint((r*18+col)%100), 0xFF202020), ui.Offset{Dx: float64(col * 24), Dy: float64(10 + r*19)})
			}
		}
	}))
	grouped := 0
	for _, p := range pics {
		if p.DisplayList().Groups() != nil {
			grouped++
		}
	}
	if grouped < len(pics)/2 {
		t.Fatalf("only %d of %d pictures have groups", grouped, len(pics))
	}
	return pics
}

func picturesOf(l ui.Layer) []*ui.Picture {
	if p, ok := l.(*ui.PictureLayer); ok {
		return []*ui.Picture{p.Picture}
	}
	var out []*ui.Picture
	for _, c := range l.Children() {
		out = append(out, picturesOf(c)...)
	}
	return out
}

// isState says that an operation draws nothing by itself.
func isState(op ui.DisplayOp) bool {
	switch op.(type) {
	case ui.OpSave, ui.OpSaveLayer, ui.OpRestore, ui.OpTransform, ui.OpClipRect, ui.OpClipRRect, ui.OpClipRSuperellipse, ui.OpClipPath:
		return true
	}
	return false
}

// TestGroupsHoldWhatTheirOperationsDraw: the groups of a picture cover its operations in order,
// once each, and the bounds of a group hold every pixel that its operations draw: the pixels of
// the picture drawn without the group's drawings differ from those of the whole picture only
// inside the group's bounds (step 72.4).
func TestGroupsHoldWhatTheirOperationsDraw(t *testing.T) {
	const w, h = gputest.PartialWidth, gputest.PartialHeight
	render := func(t *testing.T, p *ui.Picture) *image.RGBA {
		b := ui.NewSceneBuilder()
		b.AddPicture(ui.Offset{}, p)
		img, err := soft.Render(b.Build(), w, h)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	var checked atomic.Int64
	t.Cleanup(func() {
		if checked.Load() == 0 {
			t.Error("no group was checked")
		}
	})
	for pi, p := range groupPictures(t) {
		list := p.DisplayList()
		groups := list.Groups()
		if groups == nil {
			continue
		}
		// Not in parallel: the paragraphs share a text engine, which is for one thread.
		t.Run(fmt.Sprint("picture ", pi), func(t *testing.T) {
			ops := list.Ops()
			next := 0
			for gi, g := range groups {
				if g.Start != next || g.End <= g.Start {
					t.Fatalf("group %d is [%d, %d), want it to start at %d", gi, g.Start, g.End, next)
				}
				next = g.End
			}
			if next != len(ops) {
				t.Fatalf("the groups end at %d of %d operations", next, len(ops))
			}
			whole := render(t, p)
			// Some 12 groups of each picture, spread over it: each costs a drawing of the picture.
			step := max(1, len(groups)/12)
			for gi, g := range groups {
				if g.Unbounded || gi%step != 0 {
					continue
				}
				var without []ui.DisplayOp
				drops := false
				for n, op := range ops {
					if n >= g.Start && n < g.End && !isState(op) {
						drops = true
						continue
					}
					without = append(without, op)
				}
				if !drops {
					continue
				}
				checked.Add(1)
				part := render(t, ui.NewPictureFromOps(list.CullRect(), without))
				// A group that draws nothing (its drawings are clipped away) changes no pixel.
				box := ui.Rect{Left: math.Inf(1), Top: math.Inf(1), Right: math.Inf(-1), Bottom: math.Inf(-1)}
				if g.Draws {
					box = g.Bounds.Inflate(1)
				}
				for y := 0; y < h; y++ {
					for x := 0; x < w; x++ {
						i := whole.PixOffset(x, y)
						if reflect.DeepEqual(whole.Pix[i:i+4], part.Pix[i:i+4]) {
							continue
						}
						if fx, fy := float64(x), float64(y); fx+1 < box.Left || fx > box.Right || fy+1 < box.Top || fy > box.Bottom {
							t.Fatalf("group %d [%d, %d) draws the pixel (%d,%d), outside its bounds %v", gi, g.Start, g.End, x, y, g.Bounds)
						}
					}
				}
			}
		})
	}
}

// ungrouped is the scene with each picture replaced by one of the same operations without
// groups, for the layers that gputest.PartialFrames makes.
func ungrouped(t *testing.T, s *ui.Scene) *ui.Scene {
	b := ui.NewSceneBuilder()
	var walk func(l ui.Layer)
	walk = func(l ui.Layer) {
		switch v := l.(type) {
		case *ui.PictureLayer:
			b.AddPicture(v.Offset, ui.NewPictureFromOps(v.Picture.CullRect(), v.Picture.DisplayList().Ops()))
			return
		case *ui.ClipRRectLayer:
			b.PushClipRRect(v.RRect, ui.PushClipRRectOpts{ClipBehavior: v.ClipBehavior})
		case *ui.OpacityLayer:
			b.PushOpacity(v.Alpha, ui.PushOpacityOpts{Offset: v.Offset})
		case *ui.ContainerLayer:
			for _, c := range l.Children() {
				walk(c)
			}
			return
		default:
			t.Fatalf("ungrouped does not know the layer %T", l)
		}
		for _, c := range l.Children() {
			walk(c)
		}
		b.Pop()
	}
	walk(s.Root())
	return b.Build()
}

// sameCommand says that two commands draw the same.
func sameCommand(a, b gpu.Command) bool {
	return a.Kind == b.Kind && a.Transform == b.Transform && a.Clip.Bounds == b.Clip.Bounds && len(a.Clip.Shapes) == len(b.Clip.Shapes) &&
		a.Ink == b.Ink && reflect.TypeOf(a.Layer) == reflect.TypeOf(b.Layer) && reflect.DeepEqual(a.Op, b.Op)
}

// reachesPart says that a command can draw in the part of the surface.
func reachesPart(c gpu.Command, part ui.Rect) bool {
	if c.Kind != gpu.CommandDraw {
		return true
	}
	b := c.Clip.Bounds
	if local, ok := ui.OpBounds(c.Op); ok {
		if d := c.Transform.TransformRect(local); d.IsFinite() {
			b = d.Inflate(2).Intersect(c.Clip.Bounds)
		}
	}
	return b.Right >= part.Left && b.Left <= part.Right && b.Bottom >= part.Top && b.Top <= part.Bottom
}

// TestAFlattenThroughTheGroupsHasTheCommandsOfAFullOne: a flatten of a part of the surface, which
// visits only the groups of a picture that reach the part, makes the commands of a flatten that
// visits every operation, but for some of those that do not reach the part, in the same order
// (step 72.4).
func TestAFlattenThroughTheGroupsHasTheCommandsOfAFullOne(t *testing.T) {
	const w, h = gputest.PartialWidth, gputest.PartialHeight
	rng := rand.New(rand.NewSource(7240))
	scenes := gputest.PartialFrames(4, groupText())
	fewer := 0
	for si, s := range scenes {
		full := ungrouped(t, s)
		for k := 0; k < 12; k++ {
			x, y := rng.Intn(w), rng.Intn(h)
			part := ui.Rect{Left: float64(x), Top: float64(y), Right: float64(min(w, x+16+rng.Intn(160))), Bottom: float64(min(h, y+16+rng.Intn(120)))}
			opts := gpu.FlattenOpts{Bounds: ui.NewRectFromLTWH(0, 0, w, h), Part: part}
			got, err := gpu.Flatten(s, opts)
			if err != nil {
				t.Fatal(err)
			}
			want, err := gpu.Flatten(full, opts)
			if err != nil {
				t.Fatal(err)
			}
			// got is a subsequence of want that has every command of want that reaches the part.
			i := 0
			for _, c := range want.Commands {
				if i < len(got.Commands) && sameCommand(got.Commands[i], c) {
					i++
					continue
				}
				if reachesPart(c, part) {
					t.Fatalf("scene %d, part %v: the flatten through the groups leaves out a command that reaches the part: %+v", si, part, c)
				}
			}
			if i != len(got.Commands) {
				t.Fatalf("scene %d, part %v: command %d of the flatten through the groups is not one of the full flatten's, in order: %+v", si, part, i, got.Commands[i])
			}
			if len(got.Commands) < len(want.Commands) {
				fewer++
			}
		}
	}
	if fewer == 0 {
		t.Error("no flatten through the groups left anything out")
	}
}

// TestTheDamageThroughTheGroupsHoldsTheDamageOfEveryOperation: over the frames of
// gputest.PartialFrames, each also recorded again, a tracker that measures the pictures by their
// groups damages every pixel that one that measures each operation damages, and not many more; a
// grid of texts recorded again with the same drawings damages nothing, and one whose bar moved
// damages the bar (step 72.4).
func TestTheDamageThroughTheGroupsHoldsTheDamageOfEveryOperation(t *testing.T) {
	const w, h = gputest.PartialWidth, gputest.PartialHeight
	text := groupText()
	var frames []*ui.Scene
	again := gputest.PartialFrames(80, text)
	for i, s := range gputest.PartialFrames(80, text) {
		frames = append(frames, s, again[i])
	}
	grid := func(bar float64) *ui.Scene {
		b := ui.NewSceneBuilder()
		b.AddPicture(ui.Offset{}, gputest.PictureOf(func(c *ui.Canvas) {
			c.DrawRect(ui.NewRectFromLTWH(0, 0, w, h), gputest.FillPaint(0xFFFFFFFF))
			c.DrawRect(ui.NewRectFromLTWH(0, 0, bar, 10), gputest.FillPaint(0xFF3060D0))
			for r := 0; r < 16; r++ {
				for col := 0; col < 18; col++ {
					c.DrawParagraph(text(fmt.Sprint((r*18+col)%100), 0xFF202020), ui.Offset{Dx: float64(col * 24), Dy: float64(12 + r*19)})
				}
			}
		}))
		return b.Build()
	}
	frames = append(frames, grid(100), grid(100), grid(140))
	perOp, byGroups := gpu.NewDamageTracker(), gpu.NewDamageTracker()
	gpu.DamageByGroups(byGroups)
	area := func(d gpu.Damage) int {
		if d.Full {
			return w * h
		}
		n := 0
		for _, r := range d.Rects {
			n += r.Dx() * r.Dy()
		}
		return n
	}
	var opArea, groupArea int
	var last gpu.Damage
	for i, s := range frames {
		want, got := perOp.Update(s, w, h), byGroups.Update(s, w, h)
		last = got
		if i == len(frames)-2 && (len(want.Rects) != 0 || len(got.Rects) != 0 || want.Full || got.Full) {
			t.Fatalf("the grid recorded again: damage %v by operations and %v by groups, want none", want, got)
		}
		opArea, groupArea = opArea+area(want), groupArea+area(got)
		if got.Full {
			continue
		}
		if want.Full {
			t.Fatalf("frame %d: the operations damage the whole surface, the groups %v", i, got.Rects)
		}
		for _, r := range want.Rects {
			for y := r.Min.Y; y < r.Max.Y; y += 8 {
				for x := r.Min.X; x < r.Max.X; x += 8 {
					p := image.Pt(x, y)
					in := false
					for _, g := range got.Rects {
						in = in || p.In(g)
					}
					if !in {
						t.Fatalf("frame %d: %v is damaged by the operations (%v) and not by the groups (%v)", i, p, want.Rects, got.Rects)
					}
				}
			}
		}
	}
	// The bar, 140 pixels wide where it was 100, is in the first three tiles of the first row.
	if last.Full || area(last) > 3*64*64 {
		t.Errorf("the bar that moved damages %v, want the tiles of the bar", last)
	}
	t.Logf("damaged pixels: %d by the operations, %d by the groups", opArea, groupArea)
	if float64(groupArea) > 1.5*float64(opArea) {
		t.Errorf("the groups damage %d pixels where the operations damage %d", groupArea, opArea)
	}
}

// TestOpBoundsKeepsToTheRenderersBounds: ui.OpBounds, which the groups are made with, holds the
// bounds that the renderers know of a shape (ShapeBounds) and a shadow (ShadowBounds).
func TestOpBoundsKeepsToTheRenderersBounds(t *testing.T) {
	star := gputest.StarPath()
	shadowPath := ui.NewPath()
	shadowPath.AddRRect(ui.NewRRectFromRectXY(ui.NewRectFromLTWH(10, 20, 40, 30), 6, 6))
	stroke := gputest.StrokePaint(0xFF000000, 7, ui.StrokeCapSquare, ui.StrokeJoinMiter)
	fill := gputest.FillPaint(0xFF000000)
	ops := []ui.DisplayOp{
		ui.OpDrawRect{Rect: ui.NewRectFromLTWH(1, 2, 30, 40), Paint: *fill},
		ui.OpDrawRect{Rect: ui.NewRectFromLTWH(1, 2, 30, 40), Paint: *stroke},
		ui.OpDrawRRect{RRect: ui.NewRRectFromRectXY(ui.NewRectFromLTWH(5, 5, 20, 20), 4, 4), Paint: *stroke},
		ui.OpDrawOval{Rect: ui.NewRectFromLTWH(-3, 4, 9, 9), Paint: *fill},
		ui.OpDrawCircle{Center: ui.Offset{Dx: 3, Dy: 4}, Radius: 5, Paint: *stroke},
		ui.OpDrawArc{Rect: ui.NewRectFromLTWH(0, 0, 20, 10), StartAngle: 0.3, SweepAngle: 2, Paint: *stroke},
		ui.OpDrawPath{Path: star, Paint: *stroke},
		ui.OpDrawLine{P1: ui.Offset{Dx: 1, Dy: 1}, P2: ui.Offset{Dx: 40, Dy: 1}, Paint: *gputest.StrokePaint(0xFF000000, 0, ui.StrokeCapButt, ui.StrokeJoinMiter)},
		ui.OpDrawPoints{Mode: ui.PointModePolygon, Points: []ui.Offset{{Dx: 1, Dy: 2}, {Dx: 9, Dy: -3}, {Dx: 4, Dy: 8}}, Paint: *stroke},
		ui.OpDrawShadow{Path: shadowPath, Color: ui.NewColor(0xFF000000), Elevation: 8},
		ui.OpDrawShadow{Path: shadowPath, Color: ui.NewColor(0xFF000000), Elevation: 0},
	}
	for _, op := range ops {
		t.Run(fmt.Sprintf("%T", op), func(t *testing.T) {
			got, ok := ui.OpBounds(op)
			if !ok {
				t.Fatal("OpBounds does not bound it")
			}
			var want ui.Rect
			if sh, isShadow := op.(ui.OpDrawShadow); isShadow {
				want, ok = gpu.ShadowBounds(sh)
			} else {
				want, ok = gpu.ShapeBounds(op)
			}
			if !ok {
				t.Fatal("the renderers do not bound it")
			}
			const eps = 1e-9
			if got.Left > want.Left+eps || got.Top > want.Top+eps || got.Right < want.Right-eps || got.Bottom < want.Bottom-eps || math.IsNaN(got.Left) {
				t.Errorf("OpBounds = %v, which does not hold %v", got, want)
			}
		})
	}
}
