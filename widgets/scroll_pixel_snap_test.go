package widgets_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/ui"
	. "github.com/rm4n0s/glutter/widgets"
)

// snapRows is a list of rows 50 pixels tall, each of which counts its taps.
func snapRows(controller ScrollController, taps map[int]int) Widget {
	return ltr(NewListViewBuilder(func(_ BuildContext, i int) Widget {
		return NewGestureDetector(NewSizedBox(NewText(fmt.Sprintf("Row %d", i)), SizedBoxOpts{Height: foundation.Some(50.0)}),
			GestureDetectorOpts{Behavior: rendering.HitTestBehaviorOpaque, OnTap: func() { taps[i]++ }})
	}, ListViewOpts{Controller: controller, ItemCount: foundation.Some(100)}))
}

// TestAViewportLaysOutAtWholeDevicePixels scrolls a list to offsets that are not whole device pixels: the rows are laid
// out at the offset rounded to whole device pixels of the view, while the offset of the scroll keeps its exact pixels,
// and DebugOptions.ExactScrollOffsets lays them out at the exact offset, as Flutter does (step 77.3, SPEC §12.10).
func TestAViewportLaysOutAtWholeDevicePixels(t *testing.T) {
	tests := []struct {
		name    string
		dpr     float64
		offset  float64
		exact   bool
		wantTop float64 // the top of row 1, in logical pixels
	}{
		{"a whole ratio rounds to whole pixels", 1, 10.4, false, 40},
		{"a whole ratio rounds up", 1, 10.6, false, 39},
		{"a ratio of 2 rounds to half pixels", 2, 10.3, false, 39.5},
		{"7 at 2.625 is 18.375 device pixels, laid out at 18", 2.625, 7, false, 50 - 18/2.625},
		{"14 at 2.625 is 36.75 device pixels, laid out at 37", 2.625, 14, false, 50 - 37/2.625},
		{"a ratio of 2.75", 2.75, 3.3, false, 50 - 9/2.75},
		{"an offset that is whole device pixels stays", 2.625, 8, false, 42},
		{"exact offsets lay out at the offset", 2.625, 7, true, 43},
		{"exact offsets at a whole ratio", 1, 10.4, true, 39.6},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 400, Height: 600}, DevicePixelRatio: tc.dpr})
			ts.Binding.DebugOptions().Rendering.ExactScrollOffsets = tc.exact
			controller := NewScrollController()
			defer controller.Dispose()
			ts.PumpWidget(snapRows(controller, map[int]int{}))
			controller.JumpTo(tc.offset)
			ts.Pump()
			if got := controller.Offset(); got != tc.offset {
				t.Errorf("the offset is %v, want the exact %v", got, tc.offset)
			}
			got := ts.TopLeft(gluttertest.ByText("Row 1")).Dy
			// The positions come through the float32 transforms of the layers.
			if math.Abs(got-tc.wantTop) > 1e-4 {
				t.Errorf("the top of row 1 is %v, want %v", got, tc.wantTop)
			}
			if shift := (50 - got) * tc.dpr; !tc.exact && math.Abs(shift-math.Round(shift)) > 1e-3 {
				t.Errorf("row 1 moved by %v device pixels, not a whole number", shift)
			}
		})
	}
}

// TestATapHitsTheRowThatIsDrawnWhereItLands taps just above the top that row 1 would have at the exact offset: hit testing
// uses the layout, so the tap lands on the row that is drawn there (step 77.3).
func TestATapHitsTheRowThatIsDrawnWhereItLands(t *testing.T) {
	tests := []struct {
		name  string
		exact bool
		want  int
	}{
		{"laid out at whole pixels, row 0 is drawn at 39.8", false, 0},
		{"laid out at the exact offset, row 1 is drawn at 39.8", true, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 400, Height: 600}})
			ts.Binding.DebugOptions().Rendering.ExactScrollOffsets = tc.exact
			controller := NewScrollController()
			defer controller.Dispose()
			taps := map[int]int{}
			ts.PumpWidget(snapRows(controller, taps))
			controller.JumpTo(10.4)
			ts.Pump()
			ts.TapAt(ui.Offset{Dx: 10, Dy: 39.8})
			ts.Pump()
			if len(taps) != 1 || taps[tc.want] != 1 {
				t.Errorf("the taps are %v, want one on row %d", taps, tc.want)
			}
		})
	}
}

// TestAListThatScrollsByAFractionOfADevicePixelIsAScroll scrolls a list by 7 logical pixels a frame at a pixel ratio of
// 2.625, 18.375 device pixels, as the benchmark of step 77.1 does: laid out at whole device pixels, two frames differ by a
// scroll that the renderer draws by moving the pixels it kept (gpu.FindScroll); laid out at the exact offset, as Flutter
// does, they do not, and every frame is drawn whole (step 77.3).
func TestAListThatScrollsByAFractionOfADevicePixelIsAScroll(t *testing.T) {
	tests := []struct {
		name   string
		dpr    float64
		exact  bool
		scroll bool
	}{
		{"laid out at whole device pixels", 2.625, false, true},
		{"laid out at the exact offset", 2.625, true, false},
		{"7 is whole device pixels at a ratio of 1", 1, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dpr := tc.dpr
			ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 400, Height: 600}, DevicePixelRatio: dpr})
			ts.Binding.DebugOptions().Rendering.ExactScrollOffsets = tc.exact
			controller := NewScrollController()
			defer controller.Dispose()
			ts.PumpWidget(snapRows(controller, map[int]int{}))
			w, h := int(400*dpr), int(600*dpr)
			for frame := 1; frame <= 4; frame++ {
				before := len(ts.Scenes())
				controller.JumpTo(7 * float64(frame))
				ts.Pump()
				scenes := ts.Scenes()
				if len(scenes) < before+1 || before == 0 {
					t.Fatalf("frame %d: %d scenes, then %d", frame, before, len(scenes))
				}
				got, ok := gpu.FindScroll(scenes[len(scenes)-2], scenes[len(scenes)-1], w, h)
				if ok != tc.scroll {
					t.Fatalf("frame %d: FindScroll says %v (%+v), want %v", frame, ok, got, tc.scroll)
				}
				if !ok {
					continue
				}
				// 7*frame*2.625 rounded, less the frame before's.
				want := int(math.Round(7*float64(frame)*dpr)) - int(math.Round(7*float64(frame-1)*dpr))
				if got.DX != 0 || got.DY != -want {
					t.Errorf("frame %d: the pictures moved by (%d, %d), want (0, %d)", frame, got.DX, got.DY, -want)
				}
			}
		})
	}
}
