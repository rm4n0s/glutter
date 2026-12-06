package widgets_test

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/ui"
	. "github.com/rm4n0s/glutter/widgets"
)

// changedTextAllocBudget is the most allocations that a frame in which one Text of 12 characters
// changes may make: its build, layout and paint, and the frame around them. Step 72.3 brought it
// from 122 (1.19 with the word cache of 72.2) to 119; the budget is that plus a tenth, so that it
// does not grow back. The bytes, which drive the collector, are logged: 9,451 before the step,
// 8,232 after.
const changedTextAllocBudget = 107

// changedTextFrameAllocs counts the allocations of a frame in which the only change is the text of
// one Text widget among others that keep theirs, and of a frame in which nothing changes.
func changedTextFrameAllocs(t *testing.T) (changed, idle float64) {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 400, Height: 300}, DiscardScenes: true})
	value := foundation.NewValueNotifier("")
	// As in the benchmark's scene of changing texts (benchmarks/ui, "cells"): a style of the text's
	// own, which is merged with the default one, in a box of a fixed width.
	style := painting.NewTextStyle(painting.TextStyleOpts{FontSize: foundation.Some(14.0), Color: foundation.Some(ui.NewColor(0xFF202020))})
	ts.PumpWidget(NewDirectionality(ui.TextDirectionLTR, NewColumn([]Widget{
		NewText("a label that stays", TextOpts{Style: style}),
		NewValueListenableBuilder(value, func(_ BuildContext, s string, _ Widget) Widget {
			return NewSizedBox(NewText(s, TextOpts{Style: style, MaxLines: foundation.Some(1)}), SizedBoxOpts{Width: foundation.Some(104.0), Height: foundation.Some(19.0)})
		}, nil),
		NewText("another label that stays", TextOpts{Style: style}),
	})))
	n := 0
	next := func() {
		n++
		value.SetValue(fmt.Sprintf("value %06d", n)) // 12 characters, a new text every time
		ts.Pump()
		ts.ClearLogs()
	}
	for range 10 { // warm the caches
		next()
	}
	changed = testing.AllocsPerRun(100, next)
	idle = testing.AllocsPerRun(100, func() {
		ts.Pump()
		ts.ClearLogs()
	})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 100 {
		next()
	}
	runtime.ReadMemStats(&after)
	t.Logf("a frame with one changed text: %d bytes", (after.TotalAlloc-before.TotalAlloc)/100)
	return changed, idle
}

// TestAChangedTextAllocatesLittle keeps the allocations of a changed Text within a budget.
func TestAChangedTextAllocatesLittle(t *testing.T) {
	if foundation.DebugMode {
		t.Skip("the budget is of a release build: a debug build checks more and allocates for it")
	}
	changed, idle := changedTextFrameAllocs(t)
	t.Logf("a frame with one changed text: %.0f allocations; a frame with no change: %.0f", changed, idle)
	if changed > changedTextAllocBudget {
		t.Errorf("a frame with one changed text made %.0f allocations, over the budget of %d", changed, changedTextAllocBudget)
	}
}

// TestATextKeepsItsMergedStyle: a Text that is built again with the styles it had (its own and
// the default one) gets the style it got before, which equals a fresh merge; another default
// style gives another merge (step 72.3).
func TestATextKeepsItsMergedStyle(t *testing.T) {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 400, Height: 300}})
	own := painting.NewTextStyle(painting.TextStyleOpts{FontSize: foundation.Some(14.0)})
	defaults := []*painting.TextStyle{
		painting.NewTextStyle(painting.TextStyleOpts{Color: foundation.Some(ui.NewColor(0xFF112233))}),
		painting.NewTextStyle(painting.TextStyleOpts{Color: foundation.Some(ui.NewColor(0xFF445566)), FontSize: foundation.Some(20.0)}),
	}
	merged := func(d int, text string) *painting.TextStyle {
		ts.PumpWidget(NewDirectionality(ui.TextDirectionLTR, NewDefaultTextStyle(defaults[d], NewText(text, TextOpts{Style: own}))))
		span, ok := ts.Widget(gluttertest.ByType[*RichText]()).(*RichText).Text().(*painting.TextSpan)
		if !ok {
			t.Fatal("the RichText of a Text has no TextSpan")
		}
		if want := defaults[d].Merge(own); !span.Style().Equal(want) {
			t.Fatalf("the merged style differs from a fresh merge")
		}
		return span.Style()
	}
	first := merged(0, "one")
	if again := merged(0, "two"); again != first {
		t.Error("a Text built again with the same styles got a new merged style")
	}
	other := merged(1, "three")
	if other == first {
		t.Error("another default style gave the same merged style")
	}
	if other.FontSize.OrElse(0) != 14 || other.Color.OrElse(ui.Color{}) != ui.NewColor(0xFF445566) {
		t.Errorf("the merge took the wrong values: size %v, color %v", other.FontSize, other.Color)
	}
}
