package explicit_test

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// The screen of the emulator of the Android tests (internal/androidtest: 1080x2400 at 420 dpi), in pixels, and its
// pixels per logical pixel.
const (
	phoneWidth, phoneHeight = 1080, 2400
	phoneRatio              = 2.625
)

// growingBarApp is the scene of 2,000 texts of benchmarks/ui/glutter ("static"): a bar of 10 pixels whose width bar
// sets, and below it 40 rows of 50 short texts of 24x19 pixels, all in one picture.
func growingBarApp(bar *foundation.ValueNotifier[float64]) widgets.Widget {
	style := painting.NewTextStyle(painting.TextStyleOpts{FontSize: foundation.Some(14.0), Color: foundation.Some(ui.NewColor(0xFF202020))})
	sized := func(width, height float64, child widgets.Widget) widgets.Widget {
		return widgets.NewSizedBox(child, widgets.SizedBoxOpts{Width: foundation.Some(width), Height: foundation.Some(height)})
	}
	rows := make([]widgets.Widget, 0, 40)
	for r := 0; r < 40; r++ {
		cells := make([]widgets.Widget, 0, 50)
		for c := 0; c < 50; c++ {
			cells = append(cells, sized(24, 19, widgets.NewText(strconv.Itoa((r*50+c)%100), widgets.TextOpts{Style: style, MaxLines: foundation.Some(1)})))
		}
		rows = append(rows, widgets.NewRow(cells))
	}
	moving := widgets.NewValueListenableBuilder(bar, func(_ widgets.BuildContext, v float64, _ widgets.Widget) widgets.Widget {
		return sized(1200, 10, widgets.NewAlign(sized(10+1190*v, 10, widgets.NewColoredBox(ui.NewColor(0xFF3060D0), nil)),
			widgets.AlignOpts{Alignment: painting.AlignmentCenterLeft}))
	}, nil)
	return widgets.NewDirectionality(ui.TextDirectionLTR,
		widgets.NewColoredBox(ui.NewColor(0xFFFFFFFF), widgets.NewColumn([]widgets.Widget{moving, widgets.NewColumn(rows)})))
}

// TestAGrowingBarDamagesWhatItCovers draws the first 80 frames of the scene of 2,000 texts on the emulator's screen
// with the options the engine gives the renderer, the bar growing by 3 pixels a frame (step 73.7): each frame after the
// first damages the bar's tiles and those of the texts beside it, two rows of tiles at most, and makes no mask again.
// Before, the bar's width decided where the groups of the picture ended along the first rows of texts, and in about
// one frame of seven the groups of a whole row moved and the renderer drew the whole band of three rows of tiles
// (207,360 pixels; 135 ms a frame on the emulator); the frames between damaged the texts that the bar's group took in.
// With and without the copies of the recordings of step 73.3, which closed the groups at the texts by chance.
func TestAGrowingBarDamagesWhatItCovers(t *testing.T) {
	tests := []struct {
		name    string
		noReuse bool
	}{
		{"the recordings of the texts copied", false},
		{"every text painted again", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			debug := &widgets.DebugOptions{Rendering: rendering.NewDebugOptions()}
			debug.Rendering.DisablePaintReuse = tt.noReuse
			ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: phoneWidth / phoneRatio, Height: phoneHeight / phoneRatio},
				DevicePixelRatio: phoneRatio, Debug: debug})
			bar := foundation.NewValueNotifier(0.0)
			ts.PumpWidget(growingBarApp(bar))
			dev := fakedevice.New()
			dev.CompleteReadsOnSubmit = true
			dev.Quiet = true
			r := explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) { return dev, nil },
				explicit.RendererOpts{Background: ui.NewColor(0xFF000000), HasBackground: true, Damage: true, RasterCacheAfter: 3})
			defer r.Close()
			const tile = 64 // the damage tracker's
			for n := 0; n < 80; n++ {
				if n > 0 {
					bar.SetValue(float64(n) / 400)
					ts.Pump(16 * time.Millisecond)
				}
				scenes := ts.Scenes()
				if _, err := r.Draw(window, phoneWidth, phoneHeight, scenes[len(scenes)-1], false); err != nil {
					t.Fatal(err)
				}
				dev.Reset()
				st := r.LastFrame()
				if n == 0 {
					continue
				}
				// The bar's tiles and one more, in two rows: the bar and the first row of texts.
				barTiles := int(math.Ceil((10+1190*float64(n)/400)*phoneRatio/tile)) + 1
				if most := barTiles * 2 * tile * tile; st.DamagedPixels > most {
					t.Errorf("frame %d damaged %d pixels, more than the %d of %d tiles: %d commands drawn", n, st.DamagedPixels, most, barTiles*2, st.Drawn)
				}
				if st.TilesRasterized != 0 {
					t.Errorf("frame %d rasterized %d tiles of masks again", n, st.TilesRasterized)
				}
			}
			// The rows of 1,200 pixels overflow the phone's screen, as the benchmark's do; a debug build reports it.
			for _, err := range ts.TakeErrors() {
				if appErr, ok := errors.FromError(err); !ok || appErr.Tag != tagRenderOverflow {
					t.Errorf("the framework reported %v, want only overflows", err)
				}
			}
		})
	}
}

// tagRenderOverflow is the tag of the error of a flex that overflows in a debug build (rendering's).
const tagRenderOverflow = "RenderOverflow"
