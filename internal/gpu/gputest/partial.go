package gputest

import (
	"math/rand"

	"github.com/rm4n0s/glutter/ui"
)

// The size of the surface of PartialFrames.
const (
	PartialWidth  = 480
	PartialHeight = 360
)

// partialItem is one drawing of PartialFrames, as data: each frame records it again.
type partialItem struct {
	kind  int
	x, y  float64
	color uint32
}

const partialKinds = 16

// PartialFrames are n frames of a surface full of drawings of every kind (shapes, blurs, shadows, images, text, groups, clips and
// image filters), in which one drawing changes at a time: a renderer that draws only the part that changed must give the pixels of
// one that draws each frame whole. text makes a laid-out paragraph.
//
// Flutter: no counterpart
func PartialFrames(n int, text func(s string, argb uint32) *ui.Paragraph) []*ui.Scene {
	rng := rand.New(rand.NewSource(72))
	random := func() partialItem {
		return partialItem{kind: rng.Intn(partialKinds), x: float64(rng.Intn(4*PartialWidth)) / 4, y: float64(rng.Intn(4*PartialHeight)) / 4, color: 0xFF000000 | uint32(rng.Intn(1<<24))}
	}
	items := make([]partialItem, 90)
	for i := range items {
		items[i] = random()
	}
	img := Pattern(24)
	var out []*ui.Scene
	for f := 0; f < n; f++ {
		if f > 0 {
			i := rng.Intn(len(items))
			switch rng.Intn(4) {
			case 0:
				items[i].color ^= 0x00FFFFFF
			case 1:
				items[i].x += float64(rng.Intn(60)) - 30
				items[i].y += float64(rng.Intn(60)) - 30
			case 2:
				items[i] = random()
			case 3:
				items[i].kind = -1 // gone
			}
		}
		b := ui.NewSceneBuilder()
		// A third of the drawings is on the surface, a third in a translucent layer with a clip, and a third over them.
		third := len(items) / 3
		b.AddPicture(ui.Offset{}, partialPicture(items[:third], img, text))
		b.PushClipRRect(ui.NewRRectFromRectXY(ui.NewRectFromLTWH(20.5, 30.25, 380, 270), 30, 30))
		b.PushOpacity(170)
		b.AddPicture(ui.Offset{}, partialPicture(items[third:2*third], img, text))
		b.Pop()
		b.Pop()
		b.AddPicture(ui.Offset{Dx: 3.3, Dy: 2.6}, partialPicture(items[2*third:], img, text))
		out = append(out, b.Build())
	}
	return out
}

func partialPicture(items []partialItem, img *ui.Image, text func(string, uint32) *ui.Paragraph) *ui.Picture {
	return PictureOf(func(c *ui.Canvas) {
		for _, it := range items {
			if it.kind < 0 {
				continue
			}
			c.Save()
			c.Translate(it.x, it.y)
			r := ui.NewRectFromLTWH(0, 0, 44, 26)
			fill := FillPaint(it.color)
			switch it.kind {
			case 0:
				c.DrawRect(r, fill)
			case 1:
				c.DrawCircle(ui.Offset{Dx: 14, Dy: 14}, 11, StrokePaint(it.color, 5, ui.StrokeCapRound, ui.StrokeJoinRound))
			case 2:
				c.DrawPath(StarPath(), fill)
			case 3:
				p := ui.NewPath()
				p.AddRRect(ui.NewRRectFromRectXY(r, 5, 5))
				c.DrawShadow(p, ui.NewColor(it.color), 6, false)
			case 4, 5: // the blur of a rectangle, and the one of a path
				fill.SetMaskFilter(ui.NewMaskFilterBlur(ui.BlurStyleNormal, 4))
				if it.kind == 4 {
					c.DrawRRect(ui.NewRRectFromRectXY(r, 6, 6), fill)
				} else {
					c.DrawPath(StarPath(), fill)
				}
			case 6:
				c.DrawImageRect(img, ui.NewRectFromLTWH(0, 0, 24, 24), r, ui.NewPaint())
			case 7:
				c.ClipRect(r)
				c.DrawColor(ui.NewColor(it.color&0x90FFFFFF), ui.BlendModeSrcOver)
			case 8:
				layer := FillPaint(0x80336699)
				layer.SetBlendMode(ui.BlendModeMultiply)
				c.SaveLayer(&r, layer)
				c.DrawOval(r, fill)
				c.Restore()
			case 9:
				c.Rotate(0.5)
				c.DrawRRect(ui.NewRRectFromRectXY(r, 3, 3), fill)
			case 10:
				c.DrawRect(r, ShaderPaint(ui.NewGradientLinear(ui.Offset{}, ui.Offset{Dx: 40}, []ui.Color{ui.NewColor(it.color), ui.NewColor(0xFFFFFFFF)})))
			case 11, 12:
				c.DrawParagraph(text([]string{"a row of text", "typed", "Glutter", "damage"}[it.color%4], it.color), ui.Offset{Dx: 0.3})
			case 13: // a drawing with an image filter
				fill.SetImageFilter(ui.NewImageFilterBlur(ui.ImageFilterBlurOpts{SigmaX: 4, SigmaY: 4}))
				c.DrawRect(r, fill)
			case 14: // one in a group
				c.SaveLayer(nil, FillPaint(0xC0000000))
				fill.SetImageFilter(ui.NewImageFilterBlur(ui.ImageFilterBlurOpts{SigmaX: 5, SigmaY: 2}))
				c.DrawOval(r, fill)
				c.Restore()
			case 15:
				c.DrawLine(ui.Offset{}, ui.Offset{Dx: 60, Dy: 33}, StrokePaint(it.color, 0, ui.StrokeCapButt, ui.StrokeJoinMiter))
			}
			c.Restore()
		}
	})
}

// ScrollFrames are n frames of a list of rows in a clip that scrolls by a random amount at each
// frame, most often by whole pixels and now and then by a fraction, under a header that does not
// move: the rows are the same pictures from frame to frame, at other offsets, as the rows of a
// ListView. A renderer that moves what it kept of a picture must give the pixels of one that draws
// each frame whole. text makes a laid-out paragraph.
//
// Flutter: no counterpart
func ScrollFrames(n int, text func(s string, argb uint32) *ui.Paragraph) []*ui.Scene {
	return scrollFrames(n, newScroller(text, false))
}

// ScrollFramesFilling are the frames of ScrollFrames with a list that fills the surface, with no header above it, as the list of
// the benchmarks: the boxes that a frame that scrolled draws (the row that left at the top, the strip that came into view at the
// bottom) then span the surface (step 73.2).
//
// Flutter: no counterpart
func ScrollFramesFilling(n int, text func(s string, argb uint32) *ui.Paragraph) []*ui.Scene {
	return scrollFrames(n, newScroller(text, true))
}

// scrollFrames are the first n frames that next makes.
func scrollFrames(n int, next func() *ui.Scene) []*ui.Scene {
	out := make([]*ui.Scene, n)
	for i := range out {
		out[i] = next()
	}
	return out
}

// NewScroller returns a function that makes the next frame of ScrollFrames each time it is called,
// for ever: the list scrolls down on the whole, and the pictures of the rows that left the view are
// dropped, as a ListView drops the rows it no longer shows.
//
// Flutter: no counterpart
func NewScroller(text func(s string, argb uint32) *ui.Paragraph) func() *ui.Scene {
	return newScroller(text, false)
}

// newScroller is NewScroller, with a list that fills the surface and no header when filling is set.
func newScroller(text func(s string, argb uint32) *ui.Paragraph, filling bool) func() *ui.Scene {
	rng := rand.New(rand.NewSource(725))
	const rowH = 40
	rows := map[int]*ui.Picture{}
	row := func(i int) *ui.Picture {
		if p, ok := rows[i]; ok {
			return p
		}
		color := 0xFF000000 | uint32(i)*2654435761>>8
		p := PictureOf(func(c *ui.Canvas) {
			c.DrawRect(ui.NewRectFromLTWH(8, 8, 24, 24), FillPaint(color))
			c.DrawCircle(ui.Offset{Dx: 50, Dy: 20}, 7, StrokePaint(color^0xFFFFFF, 2, ui.StrokeCapRound, ui.StrokeJoinRound))
			c.DrawParagraph(text([]string{"Item", "The second line of an item", "Glutter", "a row"}[i%4], 0xFF202020), ui.Offset{Dx: 64, Dy: 4})
			c.DrawParagraph(text("row", 0xFF808080), ui.Offset{Dx: 64.25, Dy: 21})
			c.DrawLine(ui.Offset{Dx: 0, Dy: rowH - 0.5}, ui.Offset{Dx: PartialWidth, Dy: rowH - 0.5}, StrokePaint(0xFFDDDDDD, 1, ui.StrokeCapButt, ui.StrokeJoinMiter))
		})
		rows[i] = p
		return p
	}
	// The header is tall enough for its text, whose bounds reach twice its size past its lines, to
	// stay out of the list; the badge is drawn over the list.
	top := 56.0
	if filling {
		top = 0
	}
	header := PictureOf(func(c *ui.Canvas) {
		c.DrawRect(ui.NewRectFromLTWH(0, 0, PartialWidth, top), FillPaint(0xFF3060D0))
		c.DrawParagraph(text("A list that scrolls", 0xFFFFFFFF), ui.Offset{Dx: 10, Dy: 2})
	})
	badge := PictureOf(func(c *ui.Canvas) {
		c.DrawCircle(ui.Offset{Dx: 440, Dy: 320}, 18, FillPaint(0xE0D04020))
	})
	scroll, f := 0.0, 0
	return func() *ui.Scene {
		if f > 0 {
			switch rng.Intn(10) {
			case 0:
				scroll += float64(rng.Intn(400)) / 4 // a fraction now and then
			case 1:
				// no move
			default:
				scroll += float64(rng.Intn(81) - 30)
			}
			scroll = max(scroll, 0)
		}
		f++
		first := int(scroll) / rowH
		for i := range rows {
			if i < first-4 || i > first+40 {
				delete(rows, i)
			}
		}
		b := ui.NewSceneBuilder()
		b.PushClipRect(ui.NewRectFromLTWH(0, top, PartialWidth, PartialHeight-top))
		for i := first; float64(i*rowH)-scroll < PartialHeight; i++ {
			b.AddPicture(ui.Offset{Dx: 0, Dy: top + float64(i*rowH) - scroll}, row(i))
		}
		b.Pop()
		if !filling {
			b.AddPicture(ui.Offset{}, header)
		}
		b.AddPicture(ui.Offset{}, badge)
		return b.Build()
	}
}
