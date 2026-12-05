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
