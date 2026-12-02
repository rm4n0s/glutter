//go:build glutter_browser

package examples

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// TestBrowserEveryWebExampleDrawsItsFirstFrame opens each web example in Chromium (WebGPU) and in
// Firefox (WebGL 2) and waits for its first idle frame (proof method D, SPEC §23.8). The program must
// not end with an error (the harness reports that as WebAppFailed), and the frame must have the size
// of the window and show more than one color: a blank page is a failure. The look of the frames is
// checked by the proofs and by the goldens of each example, not here.
func TestBrowserEveryWebExampleDrawsItsFirstFrame(t *testing.T) {
	const width, height = 900, 640
	root := webtest.ModuleRoot(t)
	for _, name := range webExamples(t) {
		t.Run(name, func(t *testing.T) {
			out, err := os.MkdirTemp("", "glutter-example-web-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(out) }) // a temporary directory: a leftover is harmless
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			if _, err := webtool.Build(ctx, webtool.BuildOptions{Debug: true, Package: "./examples/" + name, Dir: root, OutDir: out}); err != nil {
				t.Fatalf("building %s for the web: %v", name, err)
			}
			webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				defer cancel()
				data, err := webtest.Shot(ctx, webtest.ShotOptions{Dir: out, Browser: b, Width: width, Height: height})
				if err != nil {
					t.Fatalf("%s in %s: %v", name, b, err)
				}
				img, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatalf("the screenshot is not a PNG: %v", err)
				}
				if got := img.Bounds().Size(); got != (image.Point{X: width, Y: height}) {
					t.Errorf("the frame is %v, want %dx%d", got, width, height)
				}
				if !hasTwoColors(img) {
					t.Error("the first frame is blank")
				}
			})
		})
	}
}

// hasTwoColors says whether the image holds at least two different pixels.
func hasTwoColors(img image.Image) bool {
	b := img.Bounds()
	first := image.NewRGBA(image.Rect(0, 0, 1, 1))
	first.Set(0, 0, img.At(b.Min.X, b.Min.Y))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.At(x, y) != first.At(0, 0) {
				return true
			}
		}
	}
	return false
}

// TestBrowserThe3DExamplesDrawOnWebGL draws the 3D examples, each held still, in Chromium with WebGPU, in Chromium with
// WebGL 2 (GLUTTER_RENDERER=webgl) and in Firefox with WebGL 2: examples/gpu-triangle (GLUTTER_DEV_TRIANGLE=still, step
// 67.6), examples/cad (GLUTTER_DEV_CAD=proof: the bracket cut by a plane, with its edges, and a pick; step 67.7) and
// examples/game3d (GLUTTER_DEV_GAME3D=paused: the level, the character and the coins behind the pause menu, still; step
// 67.9). The
// WebGL frames are not the fallback (the view has enough colored pixels) and match the WebGPU frame within the tolerance
// measured on the owner's machine: the two devices rasterize and resolve the same triangles a little differently at the
// edges.
func TestBrowserThe3DExamplesDrawOnWebGL(t *testing.T) {
	const width, height = 640, 480
	for _, ex := range []struct {
		name, env, value string
		// view is the rectangle of the frame that only the 3D view covers; colored is how many of its pixels at least
		// are colored when the view draws (the fallback is gray text).
		view      image.Rectangle
		colored   int
		tolerance gputest.Tolerance
	}{
		{"gpu-triangle", "GLUTTER_DEV_TRIANGLE", "still", image.Rect(width/4, height/4, width*3/4, height*3/4), 5000,
			gputest.Tolerance{Over8Permille: triangleTolerance8, Over32Permille: triangleTolerance32, Over96: triangleTolerance96}},
		{"cad", "GLUTTER_DEV_CAD", "proof", cadView, cadColored,
			gputest.Tolerance{Over8Permille: cadTolerance8, Over32Permille: cadTolerance32, Over96: cadTolerance96}},
		{"game3d", "GLUTTER_DEV_GAME3D", "paused", gameView, gameColored,
			gputest.Tolerance{Over8Permille: gameTolerance8, Over32Permille: gameTolerance32, Over96: gameTolerance96}},
	} {
		t.Run(ex.name, func(t *testing.T) {
			out, err := os.MkdirTemp("", "glutter-example-web-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(out) }) // a temporary directory: a leftover is harmless
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			if _, err := webtool.Build(ctx, webtool.BuildOptions{Debug: true, Package: "./examples/" + ex.name, Dir: webtest.ModuleRoot(t), OutDir: out}); err != nil {
				t.Fatalf("building %s for the web: %v", ex.name, err)
			}
			shot := func(b webtest.Browser, renderer string) *image.RGBA {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				q := url.Values{ex.env: {ex.value}, "GLUTTER_RENDERER": {renderer}}
				data, err := webtest.Shot(ctx, webtest.ShotOptions{Dir: out, Browser: b, Width: width, Height: height, Query: q})
				if err != nil {
					t.Fatalf("%s with %s in %s: %v", ex.name, renderer, b, err)
				}
				img, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatalf("the screenshot is not a PNG: %v", err)
				}
				rgba := image.NewRGBA(img.Bounds())
				draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
				if dir := os.Getenv("GLUTTER_TEST_DUMP"); dir != "" {
					var buf bytes.Buffer
					if err := png.Encode(&buf, rgba); err == nil {
						_ = os.WriteFile(filepath.Join(dir, ex.name+"-"+string(b)+"-"+renderer+".png"), buf.Bytes(), 0o644)
					}
				}
				return rgba
			}
			webgpu := shot(webtest.Chromium, "webgpu")
			if n := coloredIn(webgpu, ex.view); n < ex.colored {
				t.Fatalf("the WebGPU frame has %d colored pixels in the view, want at least %d: it is not the view", n, ex.colored)
			}
			for _, b := range []webtest.Browser{webtest.Chromium, webtest.Firefox} {
				t.Run(string(b), func(t *testing.T) {
					got := shot(b, "webgl")
					if n := coloredIn(got, ex.view); n < ex.colored {
						t.Fatalf("the WebGL 2 frame has %d colored pixels in the view, want at least %d: it shows the fallback", n, ex.colored)
					}
					ex.tolerance.Check(t, "WebGL 2 against WebGPU", gputest.DiffRect(got, webgpu, got.Bounds()))
				})
			}
		})
	}
}

// The tolerance of the WebGL 2 frames of gpu-triangle against the WebGPU frame (TestBrowserThe3DExamplesDrawOnWebGL):
// permille of the pixels that differ by more than 8 and 32 levels, and the number that differ by more than 96.
// Measured on 2026-12-02 (Chromium 158 with ANGLE on Vulkan, RADV; Firefox with Mesa): Chromium's WebGL 2 frame is
// the WebGPU frame to the pixel, Firefox's has 2 of the 307,200 pixels more than 32 levels apart (at most 45), on
// the edges of the cube. The tolerance is about a hundred times that: 1 permille is 307 pixels.
const (
	triangleTolerance8  = 1
	triangleTolerance32 = 1
	triangleTolerance96 = 50
)

// The band of examples/game3d's view above the pause menu and right of the HUD (the sky, the walls, the grass and the coins), how
// many of its pixels at least are colored, and the tolerance of its WebGL 2 frames against the WebGPU frame. Measured on
// 2026-12-02 (as gpu-triangle's): 1,086 colored pixels in each frame (the fallback is gray text); Chromium's WebGL 2 frame is its
// WebGPU frame within 1 level, Firefox's has 14 pixels more than 8 levels apart and none more than 32 (at most 22). The
// tolerance is gpu-triangle's.
var gameView = image.Rect(200, 80, 640, 120)

const (
	gameColored     = 500
	gameTolerance8  = 1
	gameTolerance32 = 1
	gameTolerance96 = 50
)

// The view of examples/cad in a frame of 640 by 480 (the narrow layout: the view under the app bar, the panel under it),
// how many of its pixels at least are colored (the orange post, the axes; the fallback is gray text), and the tolerance
// of its WebGL 2 frames against the WebGPU frame. Measured on 2026-12-02 (as gpu-triangle's): 2,274 colored pixels in
// each frame; Chromium's WebGL 2 frame is its WebGPU frame within 1 level, Firefox's has 4 pixels more than 8 levels
// apart, 2 more than 32, none more than 96 (at most 89), on the edges. The tolerance is gpu-triangle's.
var cadView = image.Rect(0, 60, 640, 198)

const (
	cadColored     = 1000
	cadTolerance8  = 1
	cadTolerance32 = 1
	cadTolerance96 = 50
)

// coloredIn counts the pixels of the rectangle of the image that are not gray: the faces of the cube are green,
// brown and blue, and the fallback is gray text on the page.
func coloredIn(img *image.RGBA, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := img.PixOffset(x, y)
			c := img.Pix[i : i+3]
			if int(max(c[0], c[1], c[2]))-int(min(c[0], c[1], c[2])) > 30 {
				n++
			}
		}
	}
	return n
}
