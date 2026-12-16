// Package pingfang checks native renderings of the system Chinese fonts.
package pingfang

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/goldens"
)

// App is the package of the native PingFang test fixture.
//
// Flutter: no counterpart
const App = "./internal/appletest/pingfangapp"

// CheckCapture verifies the fixture's font selection and that the renderer painted all three samples.
//
// Flutter: no counterpart
func CheckCapture(t *testing.T, path, output string) {
	t.Helper()
	for _, locale := range []string{"zh-Hans", "zh-Hant-TW", "zh-Hant-HK"} {
		if n := strings.Count(output, "pingfang "+locale+" "); n != 4 {
			t.Errorf("%s: got %d resolved glyphs, want 4\n%s", locale, n, output)
		}
	}
	img, err := goldens.ReadPNG(path)
	if err != nil {
		t.Fatalf("read the PingFang frame: %v\n%s", err, output)
	}
	var ratio float64
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "pingfang pixel ratio=") {
			if _, err := fmt.Sscanf(line, "pingfang pixel ratio=%f", &ratio); err != nil {
				t.Fatalf("read the view scale: %v", err)
			}
		}
	}
	if ratio <= 0 {
		t.Fatalf("no view scale in the fixture log:\n%s", output)
	}
	for i, rgb := range [][3]uint8{{176, 0, 0}, {0, 128, 0}, {0, 48, 192}} {
		var bounds image.Rectangle
		columns := make([]int, img.Bounds().Dx())
		near := func(a, b uint8) bool { return max(int(a)-int(b), int(b)-int(a)) <= 12 }
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				p := img.RGBAAt(x, y)
				if p.A == 255 && near(p.R, rgb[0]) && near(p.G, rgb[1]) && near(p.B, rgb[2]) {
					bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
					columns[x-img.Bounds().Min.X]++
				}
			}
		}
		// Four 36-pixel Han glyphs span well over three advances of this face.
		if bounds.Dx() < int(36*3.4*ratio) {
			t.Errorf("PingFang sample %d is only %.1f logical pixels wide, want four glyphs", i+1, float64(bounds.Dx())/ratio)
			continue
		}
		for glyph := range 4 {
			lo := bounds.Min.X - img.Bounds().Min.X + bounds.Dx()*glyph/4
			hi := bounds.Min.X - img.Bounds().Min.X + bounds.Dx()*(glyph+1)/4
			count := 0
			for _, n := range columns[lo:hi] {
				count += n
			}
			if count < 25 {
				t.Errorf("PingFang sample %d, glyph %d: %d ink pixels", i+1, glyph+1, count)
			}
		}
	}
}
