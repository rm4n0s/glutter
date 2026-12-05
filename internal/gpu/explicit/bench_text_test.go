package explicit_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// textGrid is a grid of texts that all change when n changes.
func textGrid(rows, cols, n int) widgets.Widget {
	style := painting.NewTextStyle(painting.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: foundation.Some(14.0), Color: foundation.Some(ui.NewColor(0xFF202020))})
	lines := make([]widgets.Widget, rows)
	for r := range lines {
		cells := make([]widgets.Widget, cols)
		for c := range cells {
			cells[c] = widgets.NewSizedBox(widgets.NewText(fmt.Sprintf("r%d c%d %d", r, c, (n*(c+1)+r)%10000), widgets.TextOpts{Style: style, MaxLines: foundation.Some(1)}),
				widgets.SizedBoxOpts{Width: foundation.Some(104.0), Height: foundation.Some(19.0)})
		}
		lines[r] = widgets.NewRow(cells)
	}
	return widgets.NewDirectionality(ui.TextDirectionLTR, widgets.NewColoredBox(ui.NewColor(0xFFFFFFFF), widgets.NewColumn(lines)))
}

// BenchmarkTextGrid is a frame in which 480 texts change: build, layout, paint and the draw on the fake device
// (the benchmark TextGrid of this package, with -benchmem).
func BenchmarkTextGrid(b *testing.B) {
	const w, h = 1280, 800
	ts := gluttertest.New(b, gluttertest.Opts{Size: ui.Size{Width: w, Height: h}})
	dev := fakedevice.New()
	dev.CompleteReadsOnSubmit, dev.Quiet = true, true
	r := explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) { return dev, nil },
		explicit.RendererOpts{Background: ui.NewColor(0xFFFFFFFF), HasBackground: true, Damage: true, RasterCacheAfter: 3})
	defer r.Close()
	frame := func(i int) {
		ts.PumpWidget(textGrid(40, 12, i))
		ts.Pump(16 * time.Millisecond)
		scenes := ts.Scenes()
		if _, err := r.Draw(window, w, h, scenes[len(scenes)-1], false); err != nil {
			b.Fatal(err)
		}
		dev.Reset()
		ts.ClearLogs()
	}
	for i := 0; i < 30; i++ {
		frame(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		frame(30 + i)
	}
}
