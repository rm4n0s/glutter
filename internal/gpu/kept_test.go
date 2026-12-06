package gpu_test

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/ui"
)

// drawn are the commands of a list that can draw something: the layers, and the draws that reach
// into their clip (a flatten leaves out some of those that do not, a kept picture none).
func drawn(l *gpu.DrawList) []gpu.Command {
	var out []gpu.Command
	for _, c := range l.Commands {
		if c.Kind != gpu.CommandDraw {
			out = append(out, c)
			continue
		}
		b := c.Clip.Bounds
		if local, ok := ui.OpBounds(c.Op); ok {
			if d := c.Transform.TransformRect(local); d.IsFinite() {
				b = d.Inflate(2).Intersect(c.Clip.Bounds)
			}
		}
		if b.Right > b.Left && b.Bottom > b.Top {
			out = append(out, c)
		}
	}
	return out
}

// closeCommand says that two commands draw the same, their transforms equal within a thousandth
// of a pixel (a translation is added in another order) and their clips within a millionth.
func closeCommand(a, b gpu.Command) bool {
	if a.Kind != b.Kind || a.Ink != b.Ink || reflect.TypeOf(a.Layer) != reflect.TypeOf(b.Layer) || !reflect.DeepEqual(a.Op, b.Op) || len(a.Clip.Shapes) != len(b.Clip.Shapes) {
		return false
	}
	sa, sb := a.Transform.Storage(), b.Transform.Storage()
	for i := range sa {
		if math.Abs(float64(sa[i]-sb[i])) > 1e-3 {
			return false
		}
	}
	if a.Kind == gpu.CommandEndLayer {
		return true
	}
	ca, cb := a.Clip.Bounds, b.Clip.Bounds
	return math.Abs(ca.Left-cb.Left) < 1e-6 && math.Abs(ca.Top-cb.Top) < 1e-6 && math.Abs(ca.Right-cb.Right) < 1e-6 && math.Abs(ca.Bottom-cb.Bottom) < 1e-6
}

// TestKeptCommandsAreThoseOfAFreshFlatten: a picture drawn in frame after frame at other offsets
// (in a clip, as the rows of a list) has, from its second frame on, its commands moved instead
// of made again when the offset moves by whole pixels, and they are those of a flatten of the
// same frame without kept commands; at a fractional offset, under a scale or in a rounded clip,
// it is flattened again, with the same result. A picture that a frame does not draw is forgotten
// (step 72.5).
func TestKeptCommandsAreThoseOfAFreshFlatten(t *testing.T) {
	const w, h = gputest.PartialWidth, gputest.PartialHeight
	text := groupText()
	rng := rand.New(rand.NewSource(725))
	img := gputest.Pattern(24)
	pics := []*ui.Picture{randomGroupedPicture(rng, 40, text, img), randomGroupedPicture(rng, 12, text, img)}
	type frame struct {
		dx, dy float64
		scale  float64
		round  bool
		moved  bool // the frame moves the commands of the pictures it drew before
	}
	frames := []frame{
		{dx: 10, dy: 20},               // first: flattened
		{dx: 10, dy: 25, moved: true},  // second: kept and moved
		{dx: -3, dy: 140, moved: true}, // whole pixels
		{dx: 0, dy: -40, moved: true},  // partly outside the clip
		{dx: 0.5, dy: 7},               // a fractional offset
		{dx: 4, dy: 7, moved: true},    // whole pixels again
		{dx: 4, dy: 7, scale: 1.25},    // a scale
		{dx: 4, dy: 9, round: true},    // a rounded clip
		{dx: 6, dy: 9, moved: true},    // back to a rectangle
		{dx: 6, dy: 9, moved: true},    // the same place
	}
	scene := func(f frame) *ui.Scene {
		b := ui.NewSceneBuilder()
		if f.round {
			b.PushClipRRect(ui.NewRRectFromRectXY(ui.NewRectFromLTWH(10, 10, 400, 300), 20, 20))
		} else {
			b.PushClipRect(ui.NewRectFromLTWH(10.5, 10, 400, 300))
		}
		if f.scale != 0 {
			b.PushTransform(ui.NewMatrix4Diagonal3Values(float32(f.scale), float32(f.scale), 1))
		}
		for i, p := range pics {
			b.AddPicture(ui.Offset{Dx: f.dx, Dy: f.dy + float64(i*90)}, p)
		}
		if f.scale != 0 {
			b.Pop()
		}
		b.Pop()
		return b.Build()
	}
	kept := gpu.NewKeptCommands()
	for i, f := range frames {
		t.Run(fmt.Sprint("frame ", i), func(t *testing.T) {
			s := scene(f)
			opts := gpu.FlattenOpts{Bounds: ui.NewRectFromLTWH(0, 0, w, h)}
			want, err := gpu.Flatten(s, opts)
			if err != nil {
				t.Fatal(err)
			}
			opts.Kept = kept
			got, err := gpu.Flatten(s, opts)
			if err != nil {
				t.Fatal(err)
			}
			if f.moved != (kept.Reused == len(pics)) || (!f.moved && kept.Reused != 0) {
				t.Errorf("%d pictures had their commands moved, want all = %v", kept.Reused, f.moved)
			}
			g, wt := drawn(got), drawn(want)
			if len(g) != len(wt) {
				t.Fatalf("%d commands draw, want %d", len(g), len(wt))
			}
			for j := range g {
				if !closeCommand(g[j], wt[j]) {
					t.Fatalf("command %d is %+v, want %+v", j, g[j], wt[j])
				}
			}
		})
	}
	if kept.Len() == 0 {
		t.Fatal("nothing is kept")
	}
	// A frame without the pictures forgets them.
	if _, err := gpu.Flatten(ui.NewSceneBuilder().Build(), gpu.FlattenOpts{Bounds: ui.NewRectFromLTWH(0, 0, w, h), Kept: kept}); err != nil {
		t.Fatal(err)
	}
	if n := kept.Len(); n != 0 {
		t.Errorf("%d pictures are kept after a frame that drew none", n)
	}
}

// TestAKeptPictureOutsideThePartIsLeftOut: a kept picture whose draws all have bounds is left out
// whole when its box does not reach the part that a frame draws, and otherwise gives the draws of
// a fresh flatten that reach the part (step 73.2).
func TestAKeptPictureOutsideThePartIsLeftOut(t *testing.T) {
	const w, h = gputest.PartialWidth, gputest.PartialHeight
	rec := ui.NewPictureRecorder()
	c := ui.NewCanvas(rec)
	for i := range 50 {
		c.DrawRect(ui.NewRectFromLTWH(float64(i%10)*20, float64(i/10)*20, 18, 18), gputest.FillPaint(0xFF000000|uint32(i)*0x10101))
	}
	pic := rec.EndRecording()
	scene := func(dy float64) *ui.Scene {
		b := ui.NewSceneBuilder()
		b.AddPicture(ui.Offset{Dx: 10, Dy: dy}, pic)
		return b.Build()
	}
	tests := []struct {
		name  string
		dy    float64
		part  ui.Rect
		draws int // the draws of the kept picture
	}{
		{name: "a part below the picture", dy: 10, part: ui.NewRectFromLTWH(0, 300, 100, 20), draws: 0},
		{name: "a part that reaches one square", dy: 10, part: ui.NewRectFromLTWH(15, 15, 4, 4), draws: 1},
		{name: "the picture moved onto the part", dy: 290, part: ui.NewRectFromLTWH(0, 300, 100, 20), draws: 10},
		{name: "the whole surface", dy: 10, part: ui.NewRectFromLTWH(0, 0, w, h), draws: 50},
	}
	kept := gpu.NewKeptCommands()
	// Two frames make the picture kept.
	for range 2 {
		if _, err := gpu.Flatten(scene(10), gpu.FlattenOpts{Bounds: ui.NewRectFromLTWH(0, 0, w, h), Kept: kept}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, err := gpu.Flatten(scene(tt.dy), gpu.FlattenOpts{Bounds: ui.NewRectFromLTWH(0, 0, w, h), Part: tt.part, Kept: kept})
			if err != nil {
				t.Fatal(err)
			}
			if kept.Reused != 1 {
				t.Fatalf("%d pictures had their commands moved, want 1", kept.Reused)
			}
			if n := len(l.Commands); n != tt.draws {
				t.Errorf("%d commands, want %d", n, tt.draws)
			}
		})
	}
}
