package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	f "github.com/rm4n0s/glutter/foundation"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/scheduler"
	"github.com/rm4n0s/glutter/ui"
	w "github.com/rm4n0s/glutter/widgets"
)

// scenes are the names of the scenes, in the order of the comparison.
var scenes = []string{"cells", "scroll", "static", "staticrb", "empty"}

// sceneFrom returns the scene that the arguments or the environment ask for.
func sceneFrom(args []string, getenv func(string) string) string {
	if len(args) > 0 && slices.Contains(scenes, args[0]) {
		return args[0]
	}
	if s := getenv("GLUTTER_BENCH_SCENE"); slices.Contains(scenes, s) {
		return s
	}
	return scenes[0]
}

// stepFrom returns how far the list of the scene scroll moves at each frame, in logical pixels: GLUTTER_BENCH_STEP, 7 by
// default. 7 is a whole number of device pixels at a pixel ratio of 1 or 2 only; 8 is one at 2.625 (21), as a phone has.
func stepFrom(getenv func(string) string) float64 {
	if v, err := strconv.ParseFloat(env(getenv, "STEP"), 64); err == nil && v > 0 {
		return v
	}
	return 7
}

// run runs the app of the scene in a window of 1280x800 until the meter ends it; the list of the scene scroll moves by step
// logical pixels at each frame.
func run(scene string, meter *meter, step float64) error {
	a := newApp(scene, meter)
	a.step = step
	return w.RunApp(a, w.RunAppOpts{AppID: "bench.glutter", Window: w.WindowConfig{Title: "bench", Size: ui.Size{Width: 1280, Height: 800}}})
}

func style(size float64, c uint32) *painting.TextStyle {
	return painting.NewTextStyle(painting.TextStyleOpts{FontSize: f.Some(size), Color: f.Some(ui.NewColor(c))})
}

var (
	dark  = style(14, 0xFF202020)
	light = style(12, 0xFF707070)
)

func box(width, height float64, child w.Widget) w.Widget {
	return w.NewSizedBox(child, w.SizedBoxOpts{Width: f.Some(width), Height: f.Some(height)})
}

// app ticks at every frame.
type app struct {
	w.StatefulWidget
	scene string
	meter *meter
	step  float64
}

func newApp(scene string, meter *meter) *app {
	return &app{StatefulWidget: w.NewStatefulWidgetBase(), scene: scene, meter: meter, step: 7}
}

func (a *app) CreateState() w.State { return &state{} }

type state struct {
	w.StateOf[*app]
	w.SingleTickerProvider
	ticker  *scheduler.Ticker
	timings scheduler.TimingsHandle
	n       int
	scroll  *w.ScrollControllerBase
	bar     *f.ValueNotifier[float64]
	still   w.Widget
}

func (s *state) InitState() {
	s.scroll = w.NewScrollController()
	s.bar = f.NewValueNotifier(0.0)
	if strings.HasPrefix(s.Widget().scene, "static") {
		s.still = grid(40, 50, 24, func(r, c int) string { return strconv.Itoa((r*50 + c) % 100) })
	}
	meter := s.Widget().meter
	s.timings = w.WidgetsBindingOf(s.Context()).Scheduler().AddTimingsCallback(func(timings []ui.FrameTiming) {
		for _, t := range timings {
			meter.present(t.TimestampOf(ui.FramePhaseRasterFinish))
		}
	})
	s.ticker = s.CreateTicker(func(time.Duration) {
		meter.frame()
		s.n++
		switch s.Widget().scene {
		case "cells":
			s.SetState(func() {})
		case "scroll":
			if s.n > 1 && s.scroll.HasClients() {
				s.scroll.JumpTo(math.Mod(float64(s.n)*s.Widget().step, 390000))
			}
		case "static", "staticrb", "empty":
			s.bar.SetValue(float64(s.n%400) / 400)
		}
	})
	s.ticker.Start()
}

func (s *state) Dispose() {
	s.ticker.Dispose()
	w.WidgetsBindingOf(s.Context()).Scheduler().RemoveTimingsCallback(s.timings)
}

func grid(rows, cols int, width float64, text func(r, c int) string) w.Widget {
	lines := make([]w.Widget, 0, rows)
	for r := 0; r < rows; r++ {
		cells := make([]w.Widget, 0, cols)
		for c := 0; c < cols; c++ {
			cells = append(cells, box(width, 19, w.NewText(text(r, c), w.TextOpts{Style: dark, MaxLines: f.Some(1)})))
		}
		lines = append(lines, w.NewRow(cells))
	}
	return w.NewColumn(lines)
}

func (s *state) Build(bc w.BuildContext) w.Widget {
	var body w.Widget
	switch s.Widget().scene {
	case "cells":
		n := s.n
		body = grid(40, 12, 104, func(r, c int) string { return fmt.Sprintf("r%d c%d %d", r, c, (n*(c+1)+r)%10000) })
	case "scroll":
		body = w.NewListViewBuilder(func(_ w.BuildContext, i int) w.Widget {
			return w.NewRow([]w.Widget{
				box(8, 1, nil),
				box(24, 24, w.NewColoredBox(ui.NewColor(0xFF000000|uint32(i*2654435761)>>8), nil)),
				box(8, 1, nil),
				w.NewColumn([]w.Widget{
					w.NewText("Item "+strconv.Itoa(i), w.TextOpts{Style: dark}),
					w.NewText("The second line of item "+strconv.Itoa(i), w.TextOpts{Style: light}),
				}, w.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart, MainAxisSize: m.MainAxisSizeMin}),
			})
		}, w.ListViewOpts{ItemCount: f.Some(10000), ItemExtent: f.Some(40.0), Controller: s.scroll})
	default:
		var moving w.Widget = w.NewValueListenableBuilder(s.bar, func(_ w.BuildContext, v float64, _ w.Widget) w.Widget {
			return box(1200, 10, w.NewAlign(box(10+1190*v, 10, w.NewColoredBox(ui.NewColor(0xFF3060D0), nil)), w.AlignOpts{Alignment: painting.AlignmentCenterLeft}))
		}, nil)
		if s.Widget().scene == "staticrb" {
			moving = w.NewRepaintBoundary(moving)
		}
		body = moving
		if s.still != nil {
			body = w.NewColumn([]w.Widget{moving, s.still})
		}
	}
	return w.NewDirectionality(ui.TextDirectionLTR, w.NewColoredBox(ui.NewColor(0xFFFFFFFF), body))
}
