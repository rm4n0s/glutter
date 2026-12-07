package main

import (
	"strconv"
	"strings"
	"testing"
	"time"

	f "github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/rendering"
	w "github.com/rm4n0s/glutter/widgets"
)

// TestEveryScenePumps pumps each scene for some frames, so that the app keeps building
// and running when the library changes.
func TestEveryScenePumps(t *testing.T) {
	tests := []struct {
		scene string
		text  string // a text the scene shows; none for the empty scene
	}{
		{"cells", "r39 c11 "},
		{"scroll", "Item 0"},
		{"static", "49"},
		{"staticrb", "49"},
		{"empty", ""},
	}
	for _, tt := range tests {
		t.Run(tt.scene, func(t *testing.T) {
			ts := gluttertest.New(t, gluttertest.Opts{Size: m.Size{Width: 1280, Height: 800}})
			meter := &meter{now: time.Now, cpuMs: func() float64 { return 0 }, rssMB: func() float64 { return 0 }}
			ts.PumpWidget(newApp(tt.scene, meter))
			if n := ts.Count(gluttertest.ByTextContaining(tt.text)); tt.text != "" && n == 0 {
				t.Errorf("the first frame does not show %q", tt.text)
			}
			for i := 0; i < 30; i++ {
				ts.Pump(16 * time.Millisecond)
			}
			if meter.frames < 30 {
				t.Errorf("the meter counted %d frames, want at least 30", meter.frames)
			}
			if tt.scene == "cells" {
				// The first cell shows the number of the frame, which is past 5 now.
				for k := 0; k <= 5; k++ {
					if ts.Count(gluttertest.ByText("r0 c0 "+strconv.Itoa(k))) != 0 {
						t.Errorf("the texts of cells did not change: the first one is still %d", k)
					}
				}
			}
			ts.PumpWidget(m.NewSizedBox(nil))
		})
	}
}

func TestSceneFrom(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"default", nil, nil, "cells"},
		{"argument", []string{"scroll"}, nil, "scroll"},
		{"environment", nil, map[string]string{"GLUTTER_BENCH_SCENE": "static"}, "static"},
		{"the argument wins", []string{"staticrb"}, map[string]string{"GLUTTER_BENCH_SCENE": "static"}, "staticrb"},
		{"unknown argument", []string{"-test.v"}, map[string]string{"GLUTTER_BENCH_SCENE": "scroll"}, "scroll"},
		{"unknown everything", []string{"x"}, map[string]string{"GLUTTER_BENCH_SCENE": "y"}, "cells"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sceneFrom(tt.args, func(k string) string { return tt.env[k] }); got != tt.want {
				t.Errorf("sceneFrom = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStepFrom(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want float64
	}{
		{"default", nil, 7},
		{"whole at 2.625", map[string]string{"GLUTTER_BENCH_STEP": "8"}, 8},
		{"a fraction", map[string]string{"GLUTTER_BENCH_STEP": "6.5"}, 6.5},
		{"the short name of the web's query", map[string]string{"STEP": "8"}, 8},
		{"not a number", map[string]string{"GLUTTER_BENCH_STEP": "fast"}, 7},
		{"zero", map[string]string{"GLUTTER_BENCH_STEP": "0"}, 7},
		{"negative", map[string]string{"GLUTTER_BENCH_STEP": "-3"}, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stepFrom(func(k string) string { return tt.env[k] }); got != tt.want {
				t.Errorf("stepFrom = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFrameTimes(t *testing.T) {
	ms := func(v ...float64) []time.Duration {
		var at time.Duration
		out := []time.Duration{0}
		for _, d := range v {
			at += time.Duration(d * float64(time.Millisecond))
			out = append(out, at)
		}
		return out
	}
	many := make([]float64, 100)
	for i := range many {
		many[i] = 16
	}
	many[30], many[60] = 40, 70 // two late frames of 100: the 99th percentile is the 99th gap
	tests := []struct {
		name      string
		presented []time.Duration
		want      times
	}{
		{"no frame", nil, times{}},
		{"one frame", []time.Duration{5}, times{}},
		{"one gap", ms(16), times{16, 16, 16}},
		{"odd count", ms(10, 30, 20), times{20, 30, 30}},
		{"even count: the lower middle", ms(10, 20, 30, 40), times{20, 40, 40}},
		{"unsorted gaps", ms(33, 16, 16, 17, 50), times{17, 50, 50}},
		{"two late frames in a hundred", ms(many...), times{16, 40, 70}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := frameTimes(tt.presented)
			const eps = 1e-9
			if d := got.median - tt.want.median; d > eps || d < -eps {
				t.Errorf("median = %v, want %v", got.median, tt.want.median)
			}
			if d := got.p99 - tt.want.p99; d > eps || d < -eps {
				t.Errorf("p99 = %v, want %v", got.p99, tt.want.p99)
			}
			if d := got.longest - tt.want.longest; d > eps || d < -eps {
				t.Errorf("longest = %v, want %v", got.longest, tt.want.longest)
			}
		})
	}
}

// TestTheMeterReportsTheMeasuredPart runs a meter on a fake clock: the warm-up is not
// measured, nor what was presented during it; with no warm-up the first frames are.
func TestTheMeterReportsTheMeasuredPart(t *testing.T) {
	tests := []struct {
		name   string
		warmUp time.Duration
		want   []string
	}{
		// The pause of frame 20 is in the warm-up; the late frame 200 is measured.
		{"a warm-up of 2 seconds", 2 * time.Second,
			[]string{"fps=", "cpu_ms=2.000", "rss_mb=99", "anon_mb=41.2", "file_mb=57.5", "first_ms=50", "p50_ms=10.00", "max_ms=30.00"}},
		// The pause of frame 20 is measured, and the run ends at its second.
		{"no warm-up", 0, []string{"fps=", "cpu_ms=2.000", "first_ms=50", "p50_ms=10.00", "max_ms=500.00"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := time.Unix(1000, 0)
			cpu := 0.0
			var line string
			mt := &meter{secs: 1, warmUp: tt.warmUp, startNS: clock.Add(-50 * time.Millisecond).UnixNano(),
				now: func() time.Time { return clock }, cpuMs: func() float64 { return cpu }, rssMB: func() float64 { return 99 },
				splitMB: func() (float64, float64) { return 41.25, 57.5 },
				done:    func(l string) { line = l }}
			at := time.Duration(0)
			for i := 0; line == "" && i < 1000; i++ {
				mt.frame()
				gap := 10 * time.Millisecond
				if i == 200 {
					gap = 30 * time.Millisecond // a late frame
				}
				if i == 20 {
					gap = 500 * time.Millisecond // a pause
				}
				at += gap
				mt.present(at)
				clock = clock.Add(gap)
				cpu += 2
			}
			for _, want := range tt.want {
				if !strings.Contains(line, want) {
					t.Errorf("the line %q does not have %q", line, want)
				}
			}
		})
	}
}

// TestTheMeterPrintsTheTimesOfTheFirstFrames: with GLUTTER_BENCH_FRAMES=1 the meter prints the time of each of the
// first 300 frames from the frame before, 50 on a line, and what is left of them when the run ends; GLUTTER_BENCH_WARMUP
// sets the warm-up.
func TestTheMeterPrintsTheTimesOfTheFirstFrames(t *testing.T) {
	tests := []struct {
		name       string
		env        map[string]string
		frames     int
		warmUp     time.Duration
		lines      int    // FRAMES lines printed
		first      string // the start of the first FRAMES line
		last       string // the start of the last
		lastFrames int    // the times on the last line
	}{
		{"no frames asked for", map[string]string{}, 400, defaultWarmUp, 0, "", "", 0},
		{"more frames than are kept", map[string]string{"GLUTTER_BENCH_FRAMES": "1"}, 400, defaultWarmUp, 6, "FRAMES 0 50.0 135.0 135.0", "FRAMES 250 ", 50},
		// 64 frames reach the end of the second: three of 135 ms and 61 of 10.
		{"a run that ends first", map[string]string{"GLUTTER_BENCH_FRAMES": "1", "GLUTTER_BENCH_WARMUP": "0", "SECS": "1"}, 400, 0, 2, "FRAMES 0 50.0 135.0", "FRAMES 50 ", 14},
		{"a warm-up of half a second", map[string]string{"GLUTTER_BENCH_WARMUP": "0.5"}, 10, 500 * time.Millisecond, 0, "", "", 0},
		{"a warm-up that is no number", map[string]string{"GLUTTER_BENCH_WARMUP": "soon"}, 10, defaultWarmUp, 0, "", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var lines []string
			ended := false
			mt := newMeter(func(k string) string { return tt.env[k] }, func(string) { ended = true })
			if mt.warmUp != tt.warmUp {
				t.Errorf("the warm-up is %v, want %v", mt.warmUp, tt.warmUp)
			}
			clock := time.Unix(1000, 0)
			mt.startNS = clock.Add(-50 * time.Millisecond).UnixNano()
			mt.now = func() time.Time { return clock }
			mt.cpuMs, mt.rssMB = func() float64 { return 0 }, func() float64 { return 0 }
			mt.splitMB = func() (float64, float64) { return 0, 0 }
			mt.log = func(l string) { lines = append(lines, l) }
			for i := 0; i < tt.frames && !ended; i++ {
				mt.frame()
				gap := 10 * time.Millisecond
				if i < 3 {
					gap = 135 * time.Millisecond // the slow first frames
				}
				clock = clock.Add(gap)
			}
			if len(lines) != tt.lines {
				t.Fatalf("%d FRAMES lines, want %d: %q", len(lines), tt.lines, lines)
			}
			if tt.lines == 0 {
				return
			}
			if !strings.HasPrefix(lines[0], tt.first) {
				t.Errorf("the first line %q does not start with %q", lines[0], tt.first)
			}
			last := lines[len(lines)-1]
			if !strings.HasPrefix(last, tt.last) {
				t.Errorf("the last line %q does not start with %q", last, tt.last)
			}
			if n := len(strings.Fields(last)) - 2; n != tt.lastFrames {
				t.Errorf("the last line has %d times, want %d", n, tt.lastFrames)
			}
		})
	}
}

func TestParseStatCPUMs(t *testing.T) {
	tests := []struct {
		name string
		stat string
		want float64
	}{
		{"plain", "4242 (bench) S 1 4242 4242 0 -1 4194304 100 0 0 0 250 75 0 0 20 0 9 0 100 0 0", 3250},
		{"a name with spaces and a parenthesis", "7 (a (b) c) R 1 7 7 0 -1 0 0 0 0 0 1 2 0 0", 30},
		{"too short", "7 (x) R 1 2", 0},
		{"no name", "garbage", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseStatCPUMs(tt.stat); got != tt.want {
				t.Errorf("parseStatCPUMs = %v, want %v", got, tt.want)
			}
		})
	}
}

// BenchmarkStaticFrame is a frame of the scene of 2,000 texts whose bar moved, without and with a RepaintBoundary
// around the bar: the build, the layout and the paint of the frame and the scene made of its layers, with no renderer
// (step 73.3). Under Node it is the framework in WebAssembly, in the V8 of Chromium.
func BenchmarkStaticFrame(b *testing.B) {
	for _, scene := range []string{"static", "staticrb"} {
		b.Run(scene, func(b *testing.B) { benchmarkFrame(b, scene) })
	}
}

// BenchmarkCellsFrame is a frame of the scene of 480 texts that all change: the build, the layout and the paint of
// the frame and the scene made of its layers, with no renderer (step 73.4).
func BenchmarkCellsFrame(b *testing.B) { benchmarkFrame(b, "cells") }

// benchmarkFrame measures the frames of a scene after 30 frames to warm it up.
func benchmarkFrame(b *testing.B, scene string) {
	ts := gluttertest.New(b, gluttertest.Opts{Size: m.Size{Width: 1280, Height: 800}})
	meter := &meter{now: time.Now, cpuMs: func() float64 { return 0 }, rssMB: func() float64 { return 0 }}
	ts.PumpWidget(newApp(scene, meter))
	for i := 0; i < 30; i++ {
		ts.Pump(16 * time.Millisecond)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ts.Pump(16 * time.Millisecond)
	}
	b.StopTimer()
	ts.PumpWidget(m.NewSizedBox(nil))
}

// TestAFrameOfTheStaticScenePaintsFewRenderObjects counts the render objects that paint in a frame of the scene of
// 2,000 texts whose bar moved, without a RepaintBoundary: those between the bar and the window, since the texts that
// did not change keep their recording (step 73.3; a debug build, which calls OnProfilePaint).
func TestAFrameOfTheStaticScenePaintsFewRenderObjects(t *testing.T) {
	if !f.DebugMode {
		t.Skip("OnProfilePaint is called by debug builds only")
	}
	tests := []struct {
		name  string
		reuse bool
		most  int
		least int
	}{
		{"the recordings kept", true, 49, 1},
		{"every render object painted", false, 1 << 30, 4000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			debug := w.NewDebugOptions()
			paints := 0
			debug.Rendering.OnProfilePaint = func(rendering.RenderObject) { paints++ }
			ts := gluttertest.New(t, gluttertest.Opts{Size: m.Size{Width: 1280, Height: 800}, Debug: debug})
			// After New, which reads GLUTTER_PAINT_REUSE and GLUTTER_DEV_CHECK_PAINT_REUSE: the check
			// paints every child that would be copied.
			ro := ts.Binding.DebugOptions().Rendering
			ro.DisablePaintReuse, ro.CheckPaintReuse = !tt.reuse, false
			meter := &meter{now: time.Now, cpuMs: func() float64 { return 0 }, rssMB: func() float64 { return 0 }}
			ts.PumpWidget(newApp("static", meter))
			for i := 0; i < 5; i++ {
				ts.Pump(16 * time.Millisecond)
			}
			paints = 0
			ts.Pump(16 * time.Millisecond)
			if paints > tt.most || paints < tt.least {
				t.Errorf("a frame painted %d render objects, want between %d and %d", paints, tt.least, tt.most)
			}
			ts.PumpWidget(m.NewSizedBox(nil))
		})
	}
}

// TestSmapsRollupSplitsTheResidentMemory: the anonymous part of the resident memory and the rest, from the texts of
// /proc/<pid>/smaps_rollup.
func TestSmapsRollupSplitsTheResidentMemory(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		anon, file float64
	}{
		{"a process", `55a0c0000000-7ffd5a7fe000 ---p 00000000 00:00 0                          [rollup]
Rss:              110592 kB
Pss:              104857 kB
Pss_Anon:          30720 kB
Pss_File:          70000 kB
Shared_Clean:       8192 kB
Anonymous:         30720 kB
Swap:                  0 kB
`, 30, 78},
		{"no anonymous memory", "Rss:   2048 kB\nAnonymous:   0 kB\n", 0, 2},
		{"no Anonymous line", "Rss:   2048 kB\n", 0, 0},
		{"no Rss line", "Anonymous:   2048 kB\n", 0, 0},
		{"a value that is not a number", "Rss:   x kB\nAnonymous:   1024 kB\n", 0, 0},
		{"empty", "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			anon, file := parseSmapsRollup(tt.text)
			if anon != tt.anon || file != tt.file {
				t.Errorf("parseSmapsRollup = %v, %v; want %v, %v", anon, file, tt.anon, tt.file)
			}
		})
	}
}
