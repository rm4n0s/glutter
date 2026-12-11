package soft_test

import (
	"image"
	"math"
	"runtime"
	"slices"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/soft"
	"github.com/rm4n0s/glutter/ui"
)

// waveOp is the stroke of an oscilloscope's wave, as examples/audioplayer and the music player of
// rm4n0s.dev draw it: n points across w x h, joined round, 2 wide. phase moves the wave, as the next
// frame does.
func waveOp(n int, w, h, phase float64) ui.OpDrawPath {
	p := ui.NewPath()
	for i := range n {
		x := float64(i) / float64(n-1) * w
		y := h/2 - math.Sin(float64(i)*0.37+phase)*math.Sin(float64(i)*0.011+phase)*h*0.45
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	paint := ui.NewPaint()
	paint.SetStyle(ui.PaintingStyleStroke)
	paint.SetStrokeWidth(2)
	paint.SetStrokeJoin(ui.StrokeJoinRound)
	return ui.OpDrawPath{Path: p, Paint: *paint}
}

// phoneMatrix is the transform of a view on a phone: 2.625 device pixels a logical pixel, below a bar.
func phoneMatrix() *ui.Matrix4 {
	m := ui.NewMatrix4Identity()
	m.Translate(16*2.625, 300*2.625, 0)
	m.Scale(2.625, 2.625, 1)
	return m
}

// waveCache is a mask cache that rasterizes with a Masker, as the GPU renderers do, and keeps a copy
// of the bytes of each tile it uploads, by page and place.
type waveCache struct {
	*gpu.MaskCache
	uploads map[[3]int][]byte
}

func newWaveCache() *waveCache {
	c := &waveCache{MaskCache: gpu.NewMaskCache(gpu.AtlasPageSize, gpu.AtlasMaxPages, gpu.AtlasFramePages), uploads: map[[3]int][]byte{}}
	masker := new(soft.Masker)
	c.Rasterize = func(op ui.DisplayOp, m *ui.Matrix4, area image.Rectangle) (image.Rectangle, []float32) {
		mask, _ := masker.OpMask(op, m, area)
		if mask == nil {
			return image.Rectangle{}, nil
		}
		return mask.Rect, mask.Cov
	}
	c.NewPage = func(int) error { return nil }
	c.FreePage = func(int) {}
	c.Upload = func(page, x, y, w, h int, data []byte) error {
		c.uploads[[3]int{page, x, y}] = slices.Clone(data)
		return nil
	}
	return c
}

// TestMaskerMatchesOpMask: a Masker gives the coverage of OpMask for shape after shape, larger and
// smaller, though its memory is the last shape's (step 89.1).
func TestMaskerMatchesOpMask(t *testing.T) {
	circle := ui.OpDrawCircle{Center: ui.Offset{Dx: 40, Dy: 30}, Radius: 25, Paint: *ui.NewPaint()}
	rect := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(3.5, 2.25, 300, 7), Paint: *ui.NewPaint()}
	aliased := waveOp(200, 120, 80, 1)
	aliased.Paint.SetIsAntiAlias(false)
	ops := []ui.DisplayOp{waveOp(960, 370, 300, 0), circle, rect, waveOp(960, 370, 300, 0.5), aliased, circle}
	var k soft.Masker
	m := phoneMatrix()
	for i, op := range ops {
		area := image.Rect(0, 0, 1080, 2400)
		want, ok := soft.OpMask(op, m, area)
		got, gotOK := k.OpMask(op, m, area)
		if ok != gotOK || (want == nil) != (got == nil) {
			t.Fatalf("op %d (%T): ok %v, mask %v; want %v, %v", i, op, gotOK, got != nil, ok, want != nil)
		}
		if want == nil {
			continue
		}
		if got.Rect != want.Rect || !slices.Equal(got.Cov, want.Cov) {
			t.Errorf("op %d (%T): the Masker's mask of %v differs from OpMask's of %v", i, op, got.Rect, want.Rect)
		}
	}
}

// TestTilesOfAWaveAreItsMaskTileByTile: the tiles that the cache cuts out of the bands of a wave are the
// coverage that OpMask gives for each tile alone, within a step of 8 bits (the edges left of a tile are
// summed in another order).
func TestTilesOfAWaveAreItsMaskTileByTile(t *testing.T) {
	c := newWaveCache()
	op := waveOp(960, 370, 300, 0)
	sh, _ := gpu.ShapeOf(op)
	m := phoneMatrix()
	margin := gpu.MaskMargin(sh, 2.625)
	tiles, err := c.Tiles(op, sh, m, margin, image.Rect(0, 0, 1080, 2400))
	if err != nil {
		t.Fatal(err)
	}
	if len(tiles) < 12 {
		t.Fatalf("%d tiles, want the wave's 12 or more", len(tiles))
	}
	st := m.Storage()
	ox, oy := int(math.Floor(float64(st[12]))), int(math.Floor(float64(st[13])))
	local := *m
	local.SetEntry(0, 3, st[12]-float32(ox))
	local.SetEntry(1, 3, st[13]-float32(oy))
	for _, tile := range tiles {
		data := c.uploads[[3]int{tile.Page, tile.AX, tile.AY}]
		area := image.Rect(tile.X0-ox, tile.Y0-oy, tile.X1-ox, tile.Y1-oy)
		const t256 = gpu.MaxAtlasTile
		at := image.Pt(gpu.FloorDiv(area.Min.X, t256)*t256, gpu.FloorDiv(area.Min.Y, t256)*t256)
		alone, _ := soft.OpMask(op, &local, image.Rectangle{Min: at, Max: at.Add(image.Pt(t256, t256))})
		if alone == nil || alone.Rect != area {
			t.Fatalf("tile %v: OpMask of the tile alone is nil or covers another area", area)
		}
		want := gpu.CoverageBytes(alone.Cov)
		for i := range want {
			if d := int(data[i]) - int(want[i]); d < -1 || d > 1 {
				t.Fatalf("tile %v, pixel %d: byte %d, want %d", area, i, data[i], want[i])
			}
		}
	}
}

// TestMaskOfANewWaveAllocatesLittle: a wave that is new at every frame, at the size of a phone's
// screen, allocates for its outline, not for its pixels: under 2 MB a frame. Before step 89.1 each of
// its tiles allocated an accumulation buffer, a coverage and bytes, 15.7 MB a frame.
func TestMaskOfANewWaveAllocatesLittle(t *testing.T) {
	c := newWaveCache()
	c.Upload = func(page, x, y, w, h int, data []byte) error { return nil }
	m := phoneMatrix()
	frame := func(i int) {
		op := waveOp(960, 370, 300, float64(i)/10)
		sh, _ := gpu.ShapeOf(op)
		c.BeginFrame()
		if _, err := c.Tiles(op, sh, m, gpu.MaskMargin(sh, 2.625), image.Rect(0, 0, 1080, 2400)); err != nil {
			t.Fatal(err)
		}
		c.EndFrame()
	}
	frame(0) // the memory of the Masker and of the cache
	const frames = 10
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 1; i <= frames; i++ {
		frame(i)
	}
	runtime.ReadMemStats(&after)
	if perFrame := (after.TotalAlloc - before.TotalAlloc) / frames; perFrame > 2<<20 {
		t.Errorf("%d bytes allocated a frame, want under 2 MB", perFrame)
	}
}

// BenchmarkMaskOfAWave is the coverage of a wave that is new at every frame, at the size of a phone's
// screen, through the coverage atlas as a GPU renderer makes it. In WebAssembly (step 89.1):
//
//	GOOS=js GOARCH=wasm go test -exec "$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./internal/gpu/soft -run xxx -bench MaskOfAWave -benchmem
func BenchmarkMaskOfAWave(b *testing.B) {
	c := newWaveCache()
	c.Upload = func(page, x, y, w, h int, data []byte) error { return nil }
	m := phoneMatrix()
	ops := make([]ui.OpDrawPath, 16)
	for i := range ops {
		ops[i] = waveOp(960, 370, 300, float64(i)/10)
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		op := ops[i%len(ops)]
		sh, _ := gpu.ShapeOf(op)
		sh.Geom = uint64(i) // a new wave
		i++
		c.BeginFrame()
		if _, err := c.Tiles(op, sh, m, gpu.MaskMargin(sh, 2.625), image.Rect(0, 0, 1080, 2400)); err != nil {
			b.Fatal(err)
		}
		c.EndFrame()
	}
}
