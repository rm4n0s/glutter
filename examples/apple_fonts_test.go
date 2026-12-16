//go:build darwin && (glutter_display || glutter_ios)

package examples

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/goldens"
	"github.com/rm4n0s/glutter/material/fonts"
)

const appleFontsApp = "./internal/appletest/fontapp"

var appleFontBuilds = []struct {
	name, goflags string
	wantPlus      bool
}{
	{name: "bundled", wantPlus: true},
	{name: "omitted", goflags: "-tags=glutter_no_material_icons"},
	{name: "explicit", goflags: "-tags=glutter_no_material_icons,glutter_apple_fontapp_explicit", wantPlus: true},
}

func checkAppleFontBytes(t *testing.T, path string, wantMaterialIcons bool) {
	t.Helper()
	program, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := bytes.Contains(program, fonts.MaterialIcons()); got != wantMaterialIcons {
		t.Errorf("the packaged executable contains the Material Icons font = %v, want %v", got, wantMaterialIcons)
	}
	if !bytes.Contains(program, fonts.Roboto()) {
		t.Error("the packaged executable is missing the Roboto font")
	}
}

func appleFontAssets(t *testing.T) string {
	t.Helper()
	pngImage := image.NewRGBA(image.Rect(0, 0, 28, 28))
	draw.Draw(pngImage, pngImage.Bounds(), image.NewUniform(color.RGBA{R: 8, G: 35, B: 230, A: 255}), image.Point{}, draw.Src)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/asset.png":
			w.Header().Set("Content-Type", "image/png")
			if err := png.Encode(w, pngImage); err != nil {
				t.Errorf("serve PNG: %v", err)
			}
		case "/asset.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			if _, err := io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg" width="28" height="28"><rect width="28" height="28" fill="#ff8000"/></svg>`); err != nil {
				t.Errorf("serve SVG: %v", err)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func checkAppleFontFrame(t *testing.T, shot, output string, wantPlus bool) {
	t.Helper()
	if !strings.Contains(output, "fontapp primary metrics match=true") {
		t.Errorf("Roboto fallback metrics differ:\n%s", output)
	}
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "fontapp late icon request-to-raster=") || strings.Contains(line, "fontapp primary metrics match=") {
			t.Log(line)
		}
	}
	if !strings.Contains(output, "fontapp late icon request-to-raster=") {
		t.Errorf("the late icon frame was not reported:\n%s", output)
	}
	img, err := goldens.ReadPNG(shot)
	if err != nil {
		t.Fatalf("read app frame: %v\n%s", err, output)
	}
	for _, ink := range []struct {
		name string
		rgb  color.RGBA
	}{
		{"named Material icon", color.RGBA{R: 192, A: 255}},
		{"runtime Material icon", color.RGBA{G: 144, A: 255}},
	} {
		if got := drawsApplePlus(img, ink.rgb); got != wantPlus {
			t.Errorf("%s draws a plus = %v, want %v", ink.name, got, wantPlus)
		}
	}
	if !drawsAppleHeart(img) {
		t.Error("the late Cupertino icon does not draw a heart")
	}
	for _, ink := range []struct {
		name string
		rgb  color.RGBA
	}{
		{"loopback PNG", color.RGBA{R: 8, G: 35, B: 230, A: 255}},
		{"loopback SVG", color.RGBA{R: 255, G: 128, A: 255}},
	} {
		if bounds := appleInkBounds(img, ink.rgb); bounds.Dx() < 12 || bounds.Dy() < 12 {
			t.Errorf("%s has no visible pixels, bounds %v", ink.name, bounds)
		}
	}
}

func drawsAppleHeart(img *image.RGBA) bool {
	ink := color.RGBA{R: 152, B: 160, A: 255}
	b := appleInkBounds(img, ink)
	if b.Dx() < 12 || b.Dy() < 12 {
		return false
	}
	x := b.Min.X + b.Dx()/2
	quarters := b.Dx() / 4
	lobes := b.Min.Y + b.Dy()/10
	middle := b.Min.Y + b.Dy()/2
	tip := b.Min.Y + b.Dy()*7/8
	return appleInkAt(img, ink, x-quarters, lobes) && appleInkAt(img, ink, x+quarters, lobes) && !appleInkAt(img, ink, x, lobes) &&
		appleInkAt(img, ink, x, middle) && appleInkAt(img, ink, x, tip) &&
		!appleInkAt(img, ink, x-quarters, tip) && !appleInkAt(img, ink, x+quarters, tip)
}

func appleInkAt(img *image.RGBA, rgb color.RGBA, x, y int) bool {
	p := img.RGBAAt(x, y)
	near := func(a, b uint8) bool { return max(int(a)-int(b), int(b)-int(a)) <= 12 }
	return p.A == 255 && near(p.R, rgb.R) && near(p.G, rgb.G) && near(p.B, rgb.B)
}

func appleInkBounds(img *image.RGBA, rgb color.RGBA) image.Rectangle {
	var bounds image.Rectangle
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if appleInkAt(img, rgb, x, y) {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds
}

func drawsApplePlus(img *image.RGBA, ink color.RGBA) bool {
	b := appleInkBounds(img, ink)
	if b.Dx() < 12 || b.Dy() < 12 {
		return false
	}
	x, y := b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2
	dx, dy := b.Dx()/3, b.Dy()/3
	return appleInkAt(img, ink, x, y) && appleInkAt(img, ink, x-dx, y) && appleInkAt(img, ink, x+dx, y) &&
		appleInkAt(img, ink, x, y-dy) && appleInkAt(img, ink, x, y+dy) && !appleInkAt(img, ink, x-dx, y-dy)
}
