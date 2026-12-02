//go:build js && wasm

package main

import (
	"image"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/gpu/soft"
	"github.com/rm4n0s/glutter/ui"
)

// textureResult is the result of the mode texture: for each case of gputest.TextureCases, how the frame of the gles
// renderer differs from what the software renderer draws for the same pixels as an image.
type textureResult struct {
	Error string              `json:"error"`
	Cases []textureCaseResult `json:"cases"`
}

type textureCaseResult struct {
	Name  string    `json:"name"`
	Error string    `json:"error"`
	Diff  diffStats `json:"diff"`
	// Drawn and Skipped are the renderer's counts of the frame; Middle is the pixel in the middle of the layer.
	Drawn   int    `json:"drawn"`
	Skipped int    `json:"skipped"`
	Middle  [4]int `json:"middle"`
}

// textureLayer draws the texture layers of gputest (step 30.5's cases: a rotated, clipped, half transparent layer of
// an 8-bit, a BGRA and a half-float texture) with the gles renderer and its GPU device (step 67.6), and compares each
// frame with the software renderer's image of the same pixels.
func textureLayer() textureResult {
	var res textureResult
	for _, tc := range gputest.TextureCases() {
		res.Cases = append(res.Cases, textureCase(tc))
	}
	return res
}

func textureCase(tc gputest.TextureCase) textureCaseResult {
	out := textureCaseResult{Name: tc.Name}
	canvas := newCanvas(0, gputest.TextureWindow, gputest.TextureWindow)
	defer canvas.Call("remove")
	reg := explicit.NewTextureRegistry()
	var dev explicit.Device
	r := gles.NewRenderer(gles.RendererOpts{
		Background: ui.NewColor(0xFFFFFFFF), HasBackground: true, GPUDevice: true, Textures: reg,
		OnDevice: func(e explicit.DeviceEvent) {
			if e.Kind == explicit.DeviceOpened {
				dev = e.Device
			}
		},
	})
	defer func() { _ = r.Close() }()
	s, err := r.Attach(handleOf(0))
	if err != nil {
		out.Error = "Attach: " + describe(err)
		return out
	}
	size := ui.Size{Width: gputest.TextureWindow, Height: gputest.TextureWindow}
	if err := r.Render(s, nil, size, 1); err != nil {
		out.Error = "the first frame: " + describe(err)
		return out
	}
	if dev == nil {
		out.Error = "the renderer opened no GPU device"
		return out
	}
	format := map[gputest.TextureKind]explicit.TextureFormat{gputest.TextureRGBA8: explicit.TextureFormatRGBA8Unorm,
		gputest.TextureBGRA8: explicit.TextureFormatBGRA8Unorm, gputest.TextureRGBA16F: explicit.TextureFormatRGBA16Float}[tc.Kind]
	tex, err := dev.NewTexture(explicit.TextureDesc{Width: gputest.TextureSize, Height: gputest.TextureSize, Format: format, MipLevels: 1, Usage: explicit.TextureSampled})
	if err != nil {
		out.Error = "NewTexture: " + describe(err)
		return out
	}
	dev.WriteTexture(tex, 0, image.Rect(0, 0, gputest.TextureSize, gputest.TextureSize), tc.Texels, gputest.TextureSize*tc.Kind.TexelBytes())
	id := reg.Register(dev, tex)
	got, err := r.RenderCapture(s, gputest.TextureScene(id, tc.Quality), size, 1)
	if err != nil {
		out.Error = "the frame: " + describe(err)
		return out
	}
	st := r.LastFrame()
	out.Drawn, out.Skipped = st.Drawn, st.Skipped
	c := got.PixOffset(60, 60)
	out.Middle = [4]int{int(got.Pix[c]), int(got.Pix[c+1]), int(got.Pix[c+2]), int(got.Pix[c+3])}
	want, err := soft.Render(gputest.ImageScene(tc.Reference, tc.Quality), gputest.TextureWindow, gputest.TextureWindow)
	if err != nil {
		out.Error = "soft: " + describe(err)
		return out
	}
	out.Diff = diff(got, want)
	return out
}
