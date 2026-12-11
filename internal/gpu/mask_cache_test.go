package gpu

import (
	"image"
	"math"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/ui"
)

// fakeMasks is a MaskCache whose rasterizer covers the area of the shape's bounds with full
// coverage, and whose pages and uploads are recorded.
type fakeMasks struct {
	*MaskCache
	pages   int          // the pages that are made now
	made    map[int]bool // by index
	log     []string     // "new 3", "free 3", in order
	uploads []image.Rectangle
	areas   []image.Rectangle
}

// newFakeMasks makes a cache whose atlas keeps maxPages pages and does not grow for a frame.
func newFakeMasks(pageSize, maxPages int) *fakeMasks {
	return newGrowingFakeMasks(pageSize, maxPages, maxPages)
}

// newGrowingFakeMasks makes a cache whose atlas keeps maxPages pages and that a frame may make
// grow to framePages. It fails the test when a page is made twice, freed twice, or written to
// while it is not made.
func newGrowingFakeMasks(pageSize, maxPages, framePages int) *fakeMasks {
	f := &fakeMasks{MaskCache: NewMaskCache(pageSize, maxPages, framePages), made: map[int]bool{}}
	f.Rasterize = func(op ui.DisplayOp, m *ui.Matrix4, area image.Rectangle) (image.Rectangle, []float32) {
		f.areas = append(f.areas, area)
		cov := make([]float32, area.Dx()*area.Dy())
		for i := range cov {
			cov[i] = 1
		}
		return area, cov
	}
	f.NewPage = func(page int) error {
		if f.made[page] {
			return errors.New(tagTestBadPage, "the page is made already", "page", page)
		}
		f.made[page] = true
		f.pages++
		f.log = append(f.log, "new "+strconv.Itoa(page))
		return nil
	}
	f.FreePage = func(page int) {
		if !f.made[page] {
			panic(errors.New(tagTestBadPage, "the page is not made", "page", page))
		}
		delete(f.made, page)
		f.pages--
		f.log = append(f.log, "free "+strconv.Itoa(page))
	}
	f.Upload = func(page, x, y, w, h int, data []byte) error {
		if len(data) != w*h {
			return errors.New(tagTestBadUpload, "the data is not w x h bytes")
		}
		if !f.made[page] {
			return errors.New(tagTestBadPage, "an upload to a page that is not made", "page", page)
		}
		f.uploads = append(f.uploads, image.Rect(x, y, x+w, y+h))
		return nil
	}
	return f
}

func TestMaskCacheTilesAndCaches(t *testing.T) {
	f := newFakeMasks(512, 8)
	op := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 300, 100), Paint: *solidPaint(0xFF000000)}
	sh, ok := ShapeOf(op)
	if !ok {
		t.Fatal("not a shape")
	}
	m := ui.NewMatrix4Identity()
	m.Translate(100, 50, 0) // inside the view, so that no edge pixel is cut off by its border
	view := image.Rect(0, 0, 1000, 1000)
	tiles, err := f.Tiles(op, sh, m, 0, view)
	if err != nil {
		t.Fatal(err)
	}
	// 300 x 100 is two tiles of at most MaxAtlasTile (256) across.
	if len(tiles) != 2 || f.Rasterized != 2 || f.pages != f.Atlas().Pages() || f.pages < 1 || len(f.uploads) != 2 {
		t.Fatalf("tiles %d, rasterized %d, pages %d, uploads %d", len(tiles), f.Rasterized, f.pages, len(f.uploads))
	}
	if tiles[0].X0 != 100 || tiles[0].X1 != 100+256 || tiles[1].X0 != 100+256 || tiles[1].X1 != 100+300 {
		t.Errorf("tiles at %+v", tiles)
	}
	// Again, and at another whole-pixel offset: from the atlas.
	m2 := ui.NewMatrix4Identity()
	m2.Translate(140, 70, 0)
	for _, mm := range []*ui.Matrix4{m, m2} {
		f.BeginFrame()
		again, err := f.Tiles(op, sh, mm, 0, view)
		if err != nil {
			t.Fatal(err)
		}
		if len(again) != 2 || f.Rasterized != 2 {
			t.Fatalf("again: tiles %d, rasterized %d", len(again), f.Rasterized)
		}
	}
	// A fractional offset is another coverage.
	m3 := ui.NewMatrix4Identity()
	m3.Translate(100.5, 50, 0)
	f.BeginFrame()
	if _, err := f.Tiles(op, sh, m3, 0, view); err != nil || f.Rasterized != 4 {
		t.Errorf("fractional offset: rasterized %d, err %v", f.Rasterized, err)
	}
	// Only what shows is made.
	f2 := newFakeMasks(512, 8)
	tiles, err = f2.Tiles(op, sh, m, 0, image.Rect(0, 0, 200, 200))
	if err != nil || len(tiles) != 1 || f2.Rasterized != 1 {
		t.Errorf("a partly visible shape: %d tiles, rasterized %d, err %v", len(tiles), f2.Rasterized, err)
	}
	tiles, err = f2.Tiles(op, sh, m, 0, image.Rect(500, 500, 600, 600))
	if err != nil || len(tiles) != 0 {
		t.Errorf("an invisible shape: %d tiles, err %v", len(tiles), err)
	}
}

// TestMaskCacheGlyphsAreTheTilesOfTheirPath: the tiles of a shared glyph are those of its path wherever it is drawn, from the atlas
// the second time, and made again when the atlas no longer has them.
func TestMaskCacheGlyphsAreTheTilesOfTheirPath(t *testing.T) {
	path := ui.NewPath()
	path.AddRect(ui.NewRectFromLTWH(1, -9, 7, 12)) // above and below the baseline: two tiles
	op := ui.OpDrawPath{Path: path, Paint: *solidPaint(0xFF203040)}
	ink := &ui.GlyphInk{Op: op, Color: ui.NewColor(0xFF203040)}
	f := newFakeMasks(512, 1)
	view := image.Rect(0, 0, 400, 400)
	at := func(x, y float32) *ui.Matrix4 { m := ui.NewMatrix4Identity(); m.Translate(x, y, 0); return m }
	for round := 0; round < 2; round++ {
		for _, p := range [][2]float32{{40, 60}, {40.25, 60}, {-3, 20}, {130.5, 399}, {40, 60}, {140, 77}} {
			f.BeginFrame()
			m := at(p[0], p[1])
			got, err := f.Glyph(ink, m, view)
			if err != nil {
				t.Fatal(err)
			}
			got = slices.Clone(got)
			made := f.Rasterized
			sh, _ := ShapeOf(op)
			want, err := f.Tiles(op, sh, m, MaskMargin(sh, 1), image.Rect(-100, -100, 500, 500))
			if err != nil {
				t.Fatal(err)
			}
			if whole := p[0] > 0 && p[1] < 390; whole && (!slices.Equal(got, want) || f.Rasterized != made) {
				t.Errorf("round %d at %v: the glyph has %v, its path %v", round, p, got, want)
			}
		}
	}
	// The atlas gives the slots of the glyph to others: it is made again.
	f.BeginFrame()
	if _, err := f.Glyph(ink, at(40, 60), view); err != nil {
		t.Fatal(err)
	}
	f.atlas.Clear()
	f.made, f.MaskCache.made = map[int]bool{}, nil
	made := f.Rasterized
	if got, err := f.Glyph(ink, at(40, 60), view); err != nil || len(got) != 2 || f.Rasterized != made+2 {
		t.Errorf("after the atlas was cleared: %v, %d tiles made, %v", got, f.Rasterized-made, err)
	}
}

func TestMaskCacheEmptyCoverageAndErrors(t *testing.T) {
	f := newFakeMasks(256, 1)
	f.Rasterize = func(ui.DisplayOp, *ui.Matrix4, image.Rectangle) (image.Rectangle, []float32) {
		return image.Rectangle{}, nil
	}
	op := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 10, 10), Paint: *solidPaint(0xFF000000)}
	sh, _ := ShapeOf(op)
	m := ui.NewMatrix4Identity()
	tiles, err := f.Tiles(op, sh, m, 1, image.Rect(0, 0, 50, 50))
	if err != nil || len(tiles) != 0 || f.pages != 0 || f.Rasterized != 1 {
		t.Errorf("a shape that covers nothing: %d tiles, %d pages, rasterized %d, err %v", len(tiles), f.pages, f.Rasterized, err)
	}
	// An empty tile is remembered too.
	if _, err := f.Tiles(op, sh, m, 1, image.Rect(0, 0, 50, 50)); err != nil || f.Rasterized != 1 {
		t.Errorf("an empty tile was made again: rasterized %d, err %v", f.Rasterized, err)
	}

	g := newFakeMasks(256, 1)
	g.NewPage = func(int) error { return errors.New(tagTestNoPage, "no page") }
	if _, err := g.Tiles(op, sh, m, 1, image.Rect(0, 0, 50, 50)); err == nil {
		t.Error("a page that cannot be made did not fail")
	} else if appErr, ok := errors.FromError(err); !ok || appErr.Tag != tagTestNoPage {
		t.Errorf("got %v, want the error of NewPage unchanged", err)
	}
}

// TestMaskCacheMakesAndFreesThePagesOfAFrame checks what the renderer is told about the pages:
// a frame whose shapes need more pages than the atlas keeps has them made, by index; the frame
// after it, which does not use them, has them freed; a page made later takes a freed index; and
// a shape that does not fit even then fails with AtlasFull and leaves the cache as it was.
func TestMaskCacheMakesAndFreesThePagesOfAFrame(t *testing.T) {
	// Pages of 256 pixels hold one tile of a shape of 200 pixels each.
	f := newGrowingFakeMasks(256, 1, 3)
	shape := func(i int) (ui.OpDrawRect, OpShape) {
		op := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 200+float64(i), 200), Paint: *solidPaint(0xFF000000)}
		sh, _ := ShapeOf(op)
		return op, sh
	}
	m := ui.NewMatrix4Identity()
	view := image.Rect(0, 0, 1000, 1000)
	frames := []struct {
		name   string
		shapes []int    // the shapes drawn
		full   []int    // the shapes that have no room
		log    []string // the pages made and freed in the frame
		pages  int      // the pages made after it
		raster int      // the tiles rasterized in it
	}{
		{"three shapes need three pages", []int{0, 1, 2}, nil, []string{"new 0", "new 1", "new 2"}, 3, 3},
		{"the same three keep them", []int{0, 1, 2}, nil, nil, 3, 0},
		{"a fourth has no room", []int{0, 1, 2, 3}, []int{3}, nil, 3, 1},
		{"one shape: the two pages over the kept one go", []int{0}, nil, []string{"free 2", "free 1"}, 1, 0},
		{"a shape again takes the first freed index", []int{0, 2}, nil, []string{"new 1"}, 2, 1},
		{"another takes the next", []int{0, 2, 1}, nil, []string{"new 2"}, 3, 1},
		{"nothing drawn: back to the kept page", nil, nil, []string{"free 2", "free 1"}, 1, 0},
	}
	for _, fr := range frames {
		f.log = nil
		raster0 := f.Rasterized
		f.BeginFrame()
		for _, i := range fr.shapes {
			op, sh := shape(i)
			tiles, err := f.Tiles(op, sh, m, 0, view)
			if slices.Contains(fr.full, i) {
				if appErr, ok := errors.FromError(err); !ok || appErr.Tag != TagAtlasFull {
					t.Fatalf("%s: shape %d: got %v, want AtlasFull", fr.name, i, err)
				}
				continue
			}
			if err != nil || len(tiles) != 1 {
				t.Fatalf("%s: shape %d: %d tiles, err %v", fr.name, i, len(tiles), err)
			}
			if !f.made[tiles[0].Page] {
				t.Fatalf("%s: shape %d is on the page %d, which is not made", fr.name, i, tiles[0].Page)
			}
		}
		f.EndFrame()
		if !slices.Equal(f.log, fr.log) || f.pages != fr.pages || f.Rasterized-raster0 != fr.raster {
			t.Errorf("%s: pages %v, %d made, %d tiles rasterized; want %v, %d, %d", fr.name, f.log, f.pages, f.Rasterized-raster0, fr.log, fr.pages, fr.raster)
		}
		if st := f.Atlas().Stats(); st.Pages != f.pages {
			t.Errorf("%s: the atlas has %d pages, the renderer %d", fr.name, st.Pages, f.pages)
		}
	}
	// Clear forgets the pages (the renderer frees them itself): the first page is made again.
	f.Clear()
	f.made, f.pages, f.log = map[int]bool{}, 0, nil
	f.BeginFrame()
	op, sh := shape(0)
	if _, err := f.Tiles(op, sh, m, 0, view); err != nil || !slices.Equal(f.log, []string{"new 0"}) {
		t.Errorf("after Clear: pages %v, err %v", f.log, err)
	}
}

func TestMaskMargin(t *testing.T) {
	fill := OpShape{Paint: solidPaint(0xFF000000)}
	thin := OpShape{Paint: linePaint(0xFF000000, 4, ui.StrokeCapButt, ui.StrokeJoinMiter), Stroke: true}
	hair := OpShape{Paint: linePaint(0xFF000000, 0, ui.StrokeCapButt, ui.StrokeJoinMiter), Stroke: true}
	tests := []struct {
		name  string
		sh    OpShape
		scale float64
		want  float64
	}{
		{"a fill reaches an edge pixel", fill, 1, 1},
		{"under a scale the pixel is smaller", fill, 4, 0.25},
		{"a stroke reaches half its width times the miter (4 / 2 * 4)", thin, 1, 1 + 2*4},
		{"a hairline is half a pixel", hair, 2, 0.5 + 0.25*4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MaskMargin(tt.sh, tt.scale); got != tt.want {
				t.Errorf("MaskMargin = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClipCoverage(t *testing.T) {
	area := image.Rect(0, 0, 4, 2)
	all := func(path *ui.Path, m *ui.Matrix4, aa bool, a image.Rectangle) (image.Rectangle, []float32) {
		cov := make([]float32, a.Dx()*a.Dy())
		for i := range cov {
			cov[i] = 1
		}
		return a, cov
	}
	left := func(path *ui.Path, m *ui.Matrix4, aa bool, a image.Rectangle) (image.Rectangle, []float32) {
		r := image.Rect(0, 0, 2, 2)
		cov := make([]float32, r.Dx()*r.Dy())
		for i := range cov {
			cov[i] = 1
		}
		return r, cov
	}
	none := func(*ui.Path, *ui.Matrix4, bool, image.Rectangle) (image.Rectangle, []float32) {
		return image.Rectangle{}, nil
	}
	rr := ClipShape{Kind: ClipShapeRRect, RRect: ui.NewRRectFromRectXY(ui.NewRectFromLTWH(0, 0, 4, 2), 1, 1), Transform: *ui.NewMatrix4Identity()}
	cutOut := rr
	cutOut.Difference = true
	tests := []struct {
		name      string
		shapes    []ClipShape
		rasterize func(*ui.Path, *ui.Matrix4, bool, image.Rectangle) (image.Rectangle, []float32)
		want      []byte
		empty     bool
	}{
		{"a shape that covers all", []ClipShape{rr}, all, []byte{255, 255, 255, 255, 255, 255, 255, 255}, false},
		{"a shape that covers the left half", []ClipShape{rr}, left, []byte{255, 255, 0, 0, 255, 255, 0, 0}, false},
		{"a shape that covers nothing", []ClipShape{rr}, none, nil, true},
		{"a difference of nothing leaves all", []ClipShape{cutOut}, none, []byte{255, 255, 255, 255, 255, 255, 255, 255}, false},
		{"a difference of the left half", []ClipShape{cutOut}, left, []byte{0, 0, 255, 255, 0, 0, 255, 255}, false},
		{"a difference of everything leaves nothing", []ClipShape{cutOut}, all, nil, true},
		{"two shapes multiply", []ClipShape{rr, cutOut}, left, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, empty := ClipCoverage(Clip{Bounds: ui.NewRectFromLTWH(0, 0, 4, 2), Shapes: tt.shapes}, area, tt.rasterize)
			if empty != tt.empty || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ClipCoverage = %v, %v; want %v, %v", got, empty, tt.want, tt.empty)
			}
		})
	}
}

func TestClipKey(t *testing.T) {
	area := image.Rect(0, 0, 10, 10)
	mk := func(kind ClipShapeKind, aa bool, diff bool) []ClipShape {
		return []ClipShape{{Kind: kind, AntiAlias: aa, Difference: diff, RRect: ui.NewRRectFromRectXY(ui.NewRectFromLTWH(0, 0, 5, 5), 1, 1), Transform: *ui.NewMatrix4Identity()}}
	}
	base := ClipKey(area, mk(ClipShapeRRect, true, false))
	if ClipKey(area, mk(ClipShapeRRect, true, false)) != base {
		t.Error("the same clip has two keys")
	}
	for name, other := range map[string]uint64{
		"another area":     ClipKey(image.Rect(0, 0, 11, 10), mk(ClipShapeRRect, true, false)),
		"anti-aliasing":    ClipKey(area, mk(ClipShapeRRect, false, false)),
		"a difference":     ClipKey(area, mk(ClipShapeRRect, true, true)),
		"another kind":     ClipKey(area, mk(ClipShapeRSuperellipse, true, false)),
		"a second shape":   ClipKey(area, append(mk(ClipShapeRRect, true, false), mk(ClipShapeRRect, true, false)...)),
		"no shapes at all": ClipKey(area, nil),
	} {
		if other == base {
			t.Errorf("%s did not change the key", name)
		}
	}
}

func TestClipShapeOutline(t *testing.T) {
	r := ui.NewRectFromLTWH(1, 2, 30, 40)
	path := ui.NewPath()
	path.AddRect(r)
	tests := []struct {
		name  string
		shape ClipShape
	}{
		{"rect", ClipShape{Kind: ClipShapeRect, Rect: r}},
		{"rrect", ClipShape{Kind: ClipShapeRRect, RRect: ui.NewRRectFromRectXY(r, 4, 4)}},
		{"superellipse", ClipShape{Kind: ClipShapeRSuperellipse, RSuperellipse: ui.NewRSuperellipseFromRectXY(r, 4, 4)}},
		{"path", ClipShape{Kind: ClipShapePath, Path: path}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.shape.Outline().GetBounds()
			near := func(a, b float64) bool { return math.Abs(a-b) < 1e-3 }
			if !near(b.Left, r.Left) || !near(b.Top, r.Top) || !near(b.Right, r.Right) || !near(b.Bottom, r.Bottom) {
				t.Errorf("bounds %v, want %v", b, r)
			}
		})
	}
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagTestBadUpload = "TestBadUpload"
	tagTestNoPage    = "TestNoPage"
	tagTestBadPage   = "TestBadPage"
)

func TestMaskCacheTilesOfShapesTheAtlasHasMakeNoAllocation(t *testing.T) {
	f := newFakeMasks(512, 8)
	var op ui.DisplayOp = ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 300, 100), Paint: *solidPaint(0xFF000000)}
	var paint ui.Paint
	sh, ok := ShapeOfInto(op, &paint)
	if !ok {
		t.Fatal("not a shape")
	}
	m := ui.NewMatrix4Identity()
	m.Translate(100, 50, 0)
	view := image.Rect(0, 0, 1000, 1000)
	first, err := f.Tiles(op, sh, m, 0, view)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]MaskTile(nil), first...)
	n := testing.AllocsPerRun(50, func() {
		if _, err := f.Tiles(op, sh, m, 0, view); err != nil {
			t.Fatal(err)
		}
	})
	if n != 0 {
		t.Errorf("%v allocations for tiles that the atlas has, want none", n)
	}
	// The slice is the cache's own and holds the same tiles each time.
	got, _ := f.Tiles(op, sh, m, 0, view)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tiles = %+v, want %+v", got, want)
	}
}

// TestMaskCacheRasterizesTheMissingTilesOfAShapeAtOnce: the tiles of a shape that the atlas does not
// have are rasterized together (step 89.1): one call of Rasterize for the area of a shape of twelve
// tiles, one for what is missing of a shape that is partly in the atlas, and bands of at most
// MaxBandPixels for a shape larger than that, each tile counted and uploaded as before.
func TestMaskCacheRasterizesTheMissingTilesOfAShapeAtOnce(t *testing.T) {
	f := newFakeMasks(2048, 8)
	op := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 1000, 700), Paint: *solidPaint(0xFF000000)}
	sh, _ := ShapeOf(op)
	m := ui.NewMatrix4Identity()
	m.Translate(10, 10, 0)
	tiles, err := f.Tiles(op, sh, m, 0, image.Rect(0, 0, 2000, 2000))
	if err != nil {
		t.Fatal(err)
	}
	if len(tiles) != 12 || f.Rasterized != 12 || len(f.uploads) != 12 {
		t.Fatalf("tiles %d, rasterized %d, uploads %d; want 12 each", len(tiles), f.Rasterized, len(f.uploads))
	}
	if want := []image.Rectangle{image.Rect(0, 0, 1000, 700)}; !slices.Equal(f.areas, want) {
		t.Errorf("rasterized %v, want the shape's area once, %v", f.areas, want)
	}
	covered := 0
	for i, tile := range tiles {
		x, y := 10+(i%4)*MaxAtlasTile, 10+(i/4)*MaxAtlasTile
		want := image.Rect(x, y, min(x+MaxAtlasTile, 1010), min(y+MaxAtlasTile, 710))
		if got := image.Rect(tile.X0, tile.Y0, tile.X1, tile.Y1); got != want {
			t.Errorf("tile %d covers %v, want %v", i, got, want)
		}
		covered += (tile.X1 - tile.X0) * (tile.Y1 - tile.Y0)
	}
	if covered != 1000*700 {
		t.Errorf("the tiles cover %d pixels, want %d", covered, 1000*700)
	}

	// The shape grows by a column and a row of tiles: only those are rasterized. The two together span
	// more than MaxBandPixels, so the column is one band and the row another.
	f.areas = f.areas[:0]
	big := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 1200, 900), Paint: op.Paint}
	shBig, _ := ShapeOf(big)
	shBig.Geom = sh.Geom // the same key: the tiles of the first shape are in the atlas
	f.BeginFrame()
	if tiles, err = f.Tiles(big, shBig, m, 0, image.Rect(0, 0, 2000, 2000)); err != nil {
		t.Fatal(err)
	}
	if len(tiles) != 20 || f.Rasterized != 20 {
		t.Errorf("a grown shape: tiles %d, rasterized %d; want 20 and 20", len(tiles), f.Rasterized)
	}
	if want := []image.Rectangle{image.Rect(1024, 0, 1200, 768), image.Rect(0, 768, 1200, 900)}; !slices.Equal(f.areas, want) {
		t.Errorf("rasterized %v, want the missing column and row, %v", f.areas, want)
	}

	// A shape of 3072 x 1024 pixels is three times MaxBandPixels: bands of whole tiles of at most that.
	g := newGrowingFakeMasks(2048, 8, 32)
	huge := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 3072, 1024), Paint: op.Paint}
	shHuge, _ := ShapeOf(huge)
	if tiles, err = g.Tiles(huge, shHuge, ui.NewMatrix4Identity(), 0, image.Rect(0, 0, 4000, 2000)); err != nil {
		t.Fatal(err)
	}
	if len(tiles) != 48 || g.Rasterized != 48 {
		t.Errorf("a huge shape: tiles %d, rasterized %d; want 48 and 48", len(tiles), g.Rasterized)
	}
	pixels := 0
	for _, a := range g.areas {
		if a.Dx()*a.Dy() > MaxBandPixels || a.Min.Y%MaxAtlasTile != 0 || a.Dy()%MaxAtlasTile != 0 {
			t.Errorf("a band of %v: more than %d pixels, or not whole rows of tiles", a, MaxBandPixels)
		}
		pixels += a.Dx() * a.Dy()
	}
	if len(g.areas) < 3 || pixels != 3072*1024 {
		t.Errorf("bands %v: want at least 3 that cover the shape once", g.areas)
	}
}

// TestMaskCacheBandsLeaveTheTilesThatCoverNothingEmpty: a tile of a band whose coverage is all zero is
// an empty tile of the atlas, as a tile rasterized alone that covers nothing: it is not uploaded and
// not drawn, and it is not rasterized again.
func TestMaskCacheBandsLeaveTheTilesThatCoverNothingEmpty(t *testing.T) {
	f := newFakeMasks(2048, 8)
	// The coverage of the left half of the area only: the shape's right tiles have none.
	f.Rasterize = func(op ui.DisplayOp, m *ui.Matrix4, area image.Rectangle) (image.Rectangle, []float32) {
		f.areas = append(f.areas, area)
		cov := make([]float32, area.Dx()*area.Dy())
		for y := 0; y < area.Dy(); y++ {
			for x := 0; x < 512-area.Min.X && x < area.Dx(); x++ {
				cov[y*area.Dx()+x] = 0.5
			}
		}
		return area, cov
	}
	op := ui.OpDrawRect{Rect: ui.NewRectFromLTWH(0, 0, 1024, 256), Paint: *solidPaint(0xFF000000)}
	sh, _ := ShapeOf(op)
	tiles, err := f.Tiles(op, sh, ui.NewMatrix4Identity(), 0, image.Rect(0, 0, 2000, 2000))
	if err != nil {
		t.Fatal(err)
	}
	if len(tiles) != 2 || len(f.uploads) != 2 || f.Rasterized != 4 || len(f.areas) != 1 {
		t.Fatalf("tiles %d, uploads %d, rasterized %d, rasterizations %d; want 2, 2, 4, 1", len(tiles), len(f.uploads), f.Rasterized, len(f.areas))
	}
	if tiles[1].X1 != 512 {
		t.Errorf("the second tile ends at %d, want 512", tiles[1].X1)
	}
	f.BeginFrame()
	if _, err := f.Tiles(op, sh, ui.NewMatrix4Identity(), 0, image.Rect(0, 0, 2000, 2000)); err != nil || f.Rasterized != 4 {
		t.Errorf("again: rasterized %d, err %v; want the four tiles from the atlas", f.Rasterized, err)
	}
}

// TestCoverageBytes: a coverage is the byte of its value times 255, rounded to the nearest; below 0
// (and NaN) is 0 and above 1 is 255. The bytes are those of Go's min and max, which the conversion
// no longer calls (step 89.1).
func TestCoverageBytes(t *testing.T) {
	var cov []float32
	for i := -300; i <= 300; i++ {
		cov = append(cov, float32(i)/255, float32(i)/255+0.5/255, math.Nextafter32(float32(i)/255+0.5/255, 0))
	}
	cov = append(cov, 0, 1, 2, -1, 1e-9, -1e-9, float32(math.Inf(1)), float32(math.Inf(-1)))
	got := CoverageBytes(cov)
	for i, c := range cov {
		if want := byte(min(max(float64(c)*255+0.5, 0), 255)); got[i] != want {
			t.Errorf("coverage %v: byte %d, want %d", c, got[i], want)
		}
	}
	if b := CoverageBytes([]float32{float32(math.NaN())}); b[0] != 0 {
		t.Errorf("NaN: byte %d, want 0", b[0])
	}
	// Appended after what is there.
	if b := appendCoverageBytes([]byte{7}, []float32{0, 1, 0.5}); !slices.Equal(b, []byte{7, 0, 255, 128}) {
		t.Errorf("appended: %v", b)
	}
}
