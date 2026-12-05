package layout

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"testing"

	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// paragraphState is what a laid-out paragraph answers, to compare two of them.
type paragraphState struct {
	Width, Height, Longest, MinIntrinsic, MaxIntrinsic float64
	Exceeded                                           bool
	Metrics                                            []ui.LineMetrics
	Boxes                                              []ui.TextBox
	Draws                                              []string
}

func stateOf(p *paragraph) paragraphState {
	n := len(p.content.Text)
	s := paragraphState{Width: p.Width(), Height: p.Height(), Longest: p.LongestLine(), MinIntrinsic: p.MinIntrinsicWidth(),
		MaxIntrinsic: p.MaxIntrinsicWidth(), Exceeded: p.DidExceedMaxLines(), Metrics: p.ComputeLineMetrics(),
		Boxes: p.GetBoxesForRange(0, n, ui.BoxHeightStyleTight, ui.BoxWidthStyleTight)}
	p.PaintParagraph(func(d ui.ParagraphDraw) { s.Draws = append(s.Draws, fmt.Sprintf("%v %v %v", d.Op, d.Offset, d.Ink)) })
	return s
}

// TestARelayoutKeepsLinesThatBreakTheSame lays a paragraph out at one width and then at another,
// and compares it with a paragraph laid out at the second width only: the same lines, boxes and
// draws, in every alignment and direction, with and without a limit on the lines, whether the
// second layout kept the lines of the first (step 72.3) or made them again.
func TestARelayoutKeepsLinesThatBreakTheSame(t *testing.T) {
	e := bundledEngine(t)
	texts := []string{"value 000123", "Hello world, this is a longer text that wraps at small widths", "a\tb c", "שלום world", "one\ntwo three", ""}
	aligns := []ui.TextAlign{ui.TextAlignLeft, ui.TextAlignRight, ui.TextAlignCenter, ui.TextAlignStart, ui.TextAlignEnd, ui.TextAlignJustify}
	dirs := []ui.TextDirection{ui.TextDirectionLTR, ui.TextDirectionRTL}
	widths := []float64{20, 60, 120, 400, 1000, math.Inf(1)}
	rng := rand.New(rand.NewSource(3))
	kept := 0
	for _, s := range texts {
		for _, al := range aligns {
			for _, dir := range dirs {
				for _, maxLines := range []int{0, 1, 2} {
					opts := ui.ParagraphStyleOpts{TextAlign: al, TextDirection: dir, FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(14.0), TabSize: 4}
					if maxLines > 0 {
						opts.MaxLines = ui.Ptr(maxLines)
						opts.Ellipsis = "…"
					}
					ps := ui.NewParagraphStyle(opts)
					w1, w2 := widths[rng.Intn(len(widths))], widths[rng.Intn(len(widths))]
					// The second width is often the first layout's max intrinsic width, as TextPainter does.
					a := build(e, s, roboto(14), ps).(*paragraph)
					a.Layout(ui.NewParagraphConstraints(w1))
					if rng.Intn(2) == 0 {
						w2 = a.MaxIntrinsicWidth()
					}
					first := a.lines
					a.Layout(ui.NewParagraphConstraints(w2))
					if len(first) > 0 && len(a.lines) > 0 && first[0] == a.lines[0] {
						kept++
					}
					b := build(e, s, roboto(14), ps).(*paragraph)
					b.Layout(ui.NewParagraphConstraints(w2))
					if got, want := stateOf(a), stateOf(b); !reflect.DeepEqual(got, want) {
						t.Fatalf("%q, %v, %v, %d lines, %v then %v: the relayout differs from a fresh layout\ngot:  %+v\nwant: %+v", s, al, dir, maxLines, w1, w2, got, want)
					}
				}
			}
		}
	}
	if kept == 0 {
		t.Error("no relayout kept its lines")
	}
	t.Logf("%d relayouts kept their lines", kept)
}
