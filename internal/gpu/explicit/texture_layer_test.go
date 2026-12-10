package explicit_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
	"github.com/rm4n0s/glutter/ui"
)

// textureRig is a renderer over a fake device with a registry, and a log.
type textureRig struct {
	r   *explicit.Renderer
	dev *fakedevice.Device
	reg *explicit.TextureRegistry
	log *bytes.Buffer
}

func newTextureRig(t *testing.T, opts ...explicit.RendererOpts) *textureRig {
	t.Helper()
	var o explicit.RendererOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	rig := &textureRig{reg: explicit.NewTextureRegistry(), log: &bytes.Buffer{}}
	o.Textures = rig.reg
	o.Log = slog.New(slog.NewTextHandler(rig.log, nil))
	r, dev, _ := newRenderer(t, o)
	rig.r, rig.dev = r, dev
	return rig
}

// register makes a texture of the format and registers it.
func (g *textureRig) register(t *testing.T, w, h int, format explicit.TextureFormat, levels int) int64 {
	t.Helper()
	tex, err := g.dev.NewTexture(explicit.TextureDesc{Width: w, Height: h, Format: format, MipLevels: levels, Usage: explicit.TextureSampled})
	if err != nil {
		t.Fatal(err)
	}
	return g.reg.Register(g.dev, tex)
}

func textureScene(f func(b *ui.SceneBuilder)) *ui.Scene {
	b := ui.NewSceneBuilder()
	f(b)
	return b.Build()
}

// imageInstances returns the instances of the image pipeline that the last frame wrote, as floats.
func imageInstances(dev *fakedevice.Device) [][]float32 {
	var out [][]float32
	for _, w := range dev.Writes {
		if w.Usage&explicit.BufferVertex == 0 || len(w.Data)%(4*gpu.ImageFloats) != 0 || len(w.Data) == 0 {
			continue
		}
		for off := 0; off < len(w.Data); off += 4 * gpu.ImageFloats {
			in := make([]float32, gpu.ImageFloats)
			for i := range in {
				in[i] = math.Float32frombits(binary.LittleEndian.Uint32(w.Data[off+4*i:]))
			}
			out = append(out, in)
		}
	}
	return out
}

func TestATextureLayerIsDrawnAsAnImage(t *testing.T) {
	tests := []struct {
		name     string
		format   explicit.TextureFormat
		levels   int
		offset   ui.Offset
		w, h     float64
		quality  ui.FilterQuality
		linear   float32
		level, q float32
	}{
		{"an 8 bit texture", explicit.TextureFormatRGBA8Unorm, 1, ui.Offset{Dx: 10, Dy: 20}, 100, 50, ui.FilterQualityLow, 0, 0, 1},
		{"a BGRA texture with no filter", explicit.TextureFormatBGRA8Unorm, 1, ui.Offset{Dx: 0, Dy: 0}, 64, 32, ui.FilterQualityNone, 0, 0, 0},
		{"a half float texture is linear", explicit.TextureFormatRGBA16Float, 1, ui.Offset{Dx: 5, Dy: 5}, 32, 16, ui.FilterQualityLow, 1, 0, 1},
		{"medium quality scaled down picks a mip level", explicit.TextureFormatRGBA8Unorm, 7, ui.Offset{Dx: 0, Dy: 0}, 16, 8, ui.FilterQualityMedium, 0, 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newTextureRig(t)
			id := g.register(t, 64, 32, tt.format, tt.levels)
			scene := textureScene(func(b *ui.SceneBuilder) {
				b.AddTexture(id, ui.AddTextureOpts{Offset: tt.offset, Width: tt.w, Height: tt.h, FilterQuality: tt.quality})
			})
			if _, err := g.r.Draw(window, 200, 100, scene, false); err != nil {
				t.Fatal(err)
			}
			if got := pipelinesOfScenePass(g.dev); !reflect.DeepEqual(got, []string{"image"}) {
				t.Fatalf("pipelines %v, want the image pipeline", got)
			}
			if st := g.r.LastFrame(); st.Instances != 1 {
				t.Fatalf("stats %+v, want one instance", st)
			}
			ins := imageInstances(g.dev)
			if len(ins) != 1 {
				t.Fatalf("%d image instances written", len(ins))
			}
			in := ins[0]
			// The box is the rectangle drawn, in pixels (the flag says so).
			box := [4]float32{float32(tt.offset.Dx), float32(tt.offset.Dy), float32(tt.offset.Dx + tt.w), float32(tt.offset.Dy + tt.h)}
			if got := [4]float32(in[20:24]); got != box {
				t.Errorf("box = %v, want %v", got, box)
			}
			if in[11] != tt.linear {
				t.Errorf("linear flag = %v, want %v", in[11], tt.linear)
			}
			if in[24] != tt.level || in[25] != tt.q {
				t.Errorf("level, quality = %v, %v; want %v, %v", in[24], in[25], tt.level, tt.q)
			}
			if g.log.Len() != 0 {
				t.Errorf("log: %s", g.log)
			}
		})
	}
}

func TestATextureLayerThatCannotBeDrawnDrawsNothingAndIsLoggedOnce(t *testing.T) {
	tests := []struct {
		name string
		make func(t *testing.T, g *textureRig) int64
		want string
	}{
		{"an id that is not registered", func(*testing.T, *textureRig) int64 { return 99 }, "not registered"},
		{"an unregistered texture", func(t *testing.T, g *textureRig) int64 {
			id := g.register(t, 8, 8, explicit.TextureFormatRGBA8Unorm, 1)
			g.reg.Unregister(id)
			return id
		}, "not registered"},
		{"a format the shader cannot read", func(t *testing.T, g *textureRig) int64 {
			return g.register(t, 8, 8, explicit.TextureFormatR8Unorm, 1)
		}, "format"},
		{"a texture of another device", func(t *testing.T, g *textureRig) int64 {
			other := fakedevice.New()
			tex, _ := other.NewTexture(explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
			return g.reg.Register(other, tex)
		}, "not registered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newTextureRig(t)
			id := tt.make(t, g)
			scene := func() *ui.Scene {
				return textureScene(func(b *ui.SceneBuilder) { b.AddTexture(id, ui.AddTextureOpts{Width: 50, Height: 50}) })
			}
			for range 3 {
				if _, err := g.r.Draw(window, 100, 100, scene(), false); err != nil {
					t.Fatal(err)
				}
			}
			if got := pipelinesOfScenePass(g.dev); len(got) != 0 {
				t.Errorf("pipelines %v, want none", got)
			}
			if n := strings.Count(g.log.String(), "a texture layer draws nothing"); n != 1 {
				t.Errorf("logged %d times, want once:\n%s", n, g.log)
			}
			if !strings.Contains(g.log.String(), tt.want) {
				t.Errorf("the log lacks %q:\n%s", tt.want, g.log)
			}
		})
	}
}

func TestATextureLayerUnderAClipAndATransform(t *testing.T) {
	g := newTextureRig(t)
	id := g.register(t, 64, 64, explicit.TextureFormatRGBA8Unorm, 1)
	scene := textureScene(func(b *ui.SceneBuilder) {
		b.PushOffset(30, 40)
		b.PushClipRect(ui.NewRectFromLTWH(0, 0, 20, 20))
		b.AddTexture(id, ui.AddTextureOpts{Width: 64, Height: 64})
		b.Pop()
		b.Pop()
	})
	if _, err := g.r.Draw(window, 200, 200, scene, false); err != nil {
		t.Fatal(err)
	}
	if st := g.r.LastFrame(); st.Instances != 1 {
		t.Fatalf("stats %+v", st)
	}
	ins := imageInstances(g.dev)
	if len(ins) != 1 {
		t.Fatalf("%d image instances", len(ins))
	}
	// The clip is the 20 by 20 square at (30, 40): left, top, right, bottom.
	if got := [4]float32(ins[0][16:20]); got != [4]float32{30, 40, 50, 60} {
		t.Errorf("clip = %v, want (30, 40, 50, 60)", got)
	}
}

func TestATextureOfALostDeviceIsNotDrawnByTheNextOne(t *testing.T) {
	g := newTextureRig(t)
	id := g.register(t, 8, 8, explicit.TextureFormatRGBA8Unorm, 1)
	if g.reg.Len() != 1 {
		t.Fatal("the texture is not registered")
	}
	scene := textureScene(func(b *ui.SceneBuilder) { b.AddTexture(id, ui.AddTextureOpts{Width: 8, Height: 8}) })
	if _, err := g.r.Draw(window, 20, 20, scene, false); err != nil {
		t.Fatal(err)
	}
	g.r.Close()
	if g.reg.Len() != 0 {
		t.Errorf("the registry still has %d textures of the closed device", g.reg.Len())
	}
	if _, ok := g.reg.Lookup(g.dev, id); ok {
		t.Errorf("the texture of the closed device is found")
	}
}

// TestALayerWithATextureIsNotKeptByTheRasterCache: a retained layer is drawn from its pixels after three frames, unless a
// texture layer is under it, since the texture changes without the scene changing (SPEC §27.4).
func TestALayerWithATextureIsNotKeptByTheRasterCache(t *testing.T) {
	tests := []struct {
		name        string
		texture     bool
		wantCaching bool
	}{
		{"a picture", false, true},
		{"a texture", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newTextureRig(t, explicit.RendererOpts{RasterCacheAfter: 3})
			id := g.register(t, 8, 8, explicit.TextureFormatRGBA8Unorm, 1)
			pic := pictureOfRect(ui.NewRectFromLTWH(0, 0, 30, 30))
			first := ui.NewSceneBuilder()
			handle := first.PushOffset(5, 5)
			if tt.texture {
				first.AddTexture(id, ui.AddTextureOpts{Width: 30, Height: 30})
			} else {
				first.AddPicture(ui.Offset{}, pic)
			}
			first.Pop()
			scenes := []*ui.Scene{first.Build()}
			for range 5 {
				b := ui.NewSceneBuilder()
				b.AddRetained(handle)
				scenes = append(scenes, b.Build())
			}
			made, drawn := 0, 0
			for _, s := range scenes {
				if _, err := g.r.Draw(window, 100, 100, s, false); err != nil {
					t.Fatal(err)
				}
				made += g.r.LastFrame().CachedLayersMade
				drawn += g.r.LastFrame().CachedLayersDrawn
			}
			if cached := made+drawn > 0; cached != tt.wantCaching {
				t.Errorf("cached layers made %d, drawn %d; want caching %v", made, drawn, tt.wantCaching)
			}
		})
	}
}

func pictureOfRect(r ui.Rect) *ui.Picture {
	rec := ui.NewPictureRecorder()
	p := ui.NewPaint()
	p.SetColor(ui.NewColor(0xFF336699))
	ui.NewCanvas(rec).DrawRect(r, p)
	return rec.EndRecording()
}

// TestASourceOfFramesIsDrawnFromItsTexture draws a texture layer of a source of frames (package video, step 84.1): nothing
// before its first frame, then the frame from one texture of the source, written only when the frame changes, made again
// when its size changes, and destroyed when no layer has drawn it for gpu.IdleFrames frames.
func TestASourceOfFramesIsDrawnFromItsTexture(t *testing.T) {
	g := newTextureRig(t)
	var cur *ui.Image
	id := g.reg.RegisterFrames(func() *ui.Image { return cur })
	scene := textureScene(func(b *ui.SceneBuilder) { b.AddTexture(id, ui.AddTextureOpts{Width: 40, Height: 30}) })
	empty := textureScene(func(*ui.SceneBuilder) {})
	writes := func() int {
		n := 0
		for _, c := range g.dev.Calls() {
			if c.Op == "WriteTexture" && (strings.Contains(c.Args, "bytes=192 ") || strings.Contains(c.Args, "bytes=400 ")) {
				n++
			}
		}
		return n
	}
	// draw draws the scene and returns the image instances it wrote.
	draw := func(s *ui.Scene) int {
		t.Helper()
		before := len(imageInstances(g.dev))
		if _, err := g.r.Draw(window, 200, 100, s, false); err != nil {
			t.Fatal(err)
		}
		return len(imageInstances(g.dev)) - before
	}
	if n := draw(scene); n != 0 {
		t.Errorf("a source without a frame drew %d instances", n)
	}
	if strings.Contains(g.log.String(), "draws nothing") {
		t.Errorf("a source without a frame was logged: %s", g.log.String())
	}
	steps := []struct {
		name       string
		frame      *ui.Image
		wantWrites int
	}{
		{"the first frame", ui.NewImageFromRGBA(make([]byte, 8*6*4), 8, 6), 1},
		{"the same frame", nil, 1},
		{"a new frame", ui.NewImageFromRGBA(make([]byte, 8*6*4), 8, 6), 2},
		{"a frame of another size", ui.NewImageFromRGBA(make([]byte, 10*10*4), 10, 10), 3},
	}
	live := 0
	for i, s := range steps {
		if s.frame != nil {
			cur = s.frame
			g.reg.MarkFrameAvailable(id)
		}
		if n := draw(scene); n != 1 {
			t.Errorf("%s: %d image instances, want 1", s.name, n)
		}
		if n := writes(); n != s.wantWrites {
			t.Errorf("%s: %d writes of a frame, want %d", s.name, n, s.wantWrites)
		}
		if i == 0 {
			live = g.dev.Live().Textures
		} else if n := g.dev.Live().Textures; n != live {
			t.Errorf("%s: %d textures alive, want %d (one for the source)", s.name, n, live)
		}
	}
	for range gpu.IdleFrames + 2 {
		draw(empty)
	}
	if n := g.dev.Live().Textures; n != live-1 {
		t.Errorf("%d textures alive after the layer went, want %d", n, live-1)
	}
}

// hostDevice is a fake device that copies frames that the platform keeps (explicit.HostImageWriter), or refuses to.
type hostDevice struct {
	*fakedevice.Device
	copies []string // the handles copied
	refuse bool
}

func (d *hostDevice) WriteHostImage(_ explicit.Texture, handle any, w, h int) bool {
	if d.refuse {
		return false
	}
	d.copies = append(d.copies, handle.(string))
	return true
}

// TestASourceOfHostFramesIsCopiedFromThePlatform draws a texture layer of a source whose frames the platform keeps (the web's
// <video>, step 84.3): a device that can copies the frame from the platform's handle into the source's texture when the
// source's version changes, and never asks for the frame's pixels; it makes the texture again when the size changes. A device
// that refuses the handle, or that cannot take one, draws the frame's pixels instead.
func TestASourceOfHostFramesIsCopiedFromThePlatform(t *testing.T) {
	tests := []struct {
		name       string
		host       bool // the device is a HostImageWriter
		refuse     bool
		wantCopies int
		wantPixels bool
	}{
		{"a device that copies", true, false, 3, false},
		{"a device that refuses the handle", true, true, 0, true},
		{"a device that takes no handle", false, false, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := fakedevice.New()
			fake.CompleteReadsOnSubmit = true
			hd := &hostDevice{Device: fake, refuse: tt.refuse}
			var dev explicit.Device = fake
			if tt.host {
				dev = hd
			}
			reg := explicit.NewTextureRegistry()
			r := explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) { return dev, nil }, explicit.RendererOpts{Textures: reg})
			w, h := 8, 6
			pixelCalls := 0
			id := reg.RegisterHostFrames(func() *ui.Image {
				pixelCalls++
				return ui.NewImageFromRGBA(make([]byte, w*h*4), w, h)
			}, func() (any, int, int, bool) { return "video", w, h, true })
			if handle, gw, gh, ok := reg.HostFrame(id); !ok || handle != "video" || gw != w || gh != h {
				t.Fatalf("HostFrame = %v %d %d %v", handle, gw, gh, ok)
			}
			if _, _, _, ok := reg.HostFrame(id + 1); ok {
				t.Error("an id that is not registered has a host frame")
			}
			scene := textureScene(func(b *ui.SceneBuilder) { b.AddTexture(id, ui.AddTextureOpts{Width: 40, Height: 30}) })
			draw := func() {
				t.Helper()
				if _, err := r.Draw(window, 100, 100, scene, false); err != nil {
					t.Fatal(err)
				}
			}
			draw() // the first frame: copied
			draw() // the same version: not copied again
			reg.MarkFrameAvailable(id)
			draw()        // a new frame: copied
			w, h = 10, 10 // a frame of another size: a new texture, copied
			reg.MarkFrameAvailable(id)
			before := len(imageInstances(fake))
			draw()
			if len(hd.copies) != tt.wantCopies {
				t.Errorf("%d copies from the handle, want %d", len(hd.copies), tt.wantCopies)
			}
			if (pixelCalls > 0) != tt.wantPixels {
				t.Errorf("the frame's pixels were asked for %d times; want them asked: %v", pixelCalls, tt.wantPixels)
			}
			if n := len(imageInstances(fake)) - before; n != 1 {
				t.Errorf("the last frame drew %d image instances, want 1", n)
			}
		})
	}
}

// wrapDevice is a fake device that makes a texture of a frame that the platform keeps (explicit.HostImageWrapper), or
// refuses to.
type wrapDevice struct {
	*fakedevice.Device
	wraps  []string // the handles wrapped
	refuse bool
}

func (d *wrapDevice) WrapHostImage(handle any, w, h int) (explicit.Texture, bool) {
	if d.refuse {
		return nil, false
	}
	tex, err := d.NewTexture(explicit.TextureDesc{Width: w, Height: h, Format: explicit.TextureFormatBGRA8Unorm, MipLevels: 1,
		Usage: explicit.TextureSampled})
	if err != nil {
		return nil, false
	}
	d.wraps = append(d.wraps, handle.(string))
	return tex, true
}

// TestASourceOfHostFramesIsWrappedByTheDevice draws a texture layer of a source whose frames the platform keeps on a device
// that makes a texture of each frame without a copy (Metal and AVFoundation's CVPixelBuffers, step 88.1): a new version of
// the source wraps its new frame and destroys the texture of the old one, the same version keeps the texture, and the
// frame's pixels are never asked for; a device that refuses the handle draws the pixels. The texture goes with the layer.
func TestASourceOfHostFramesIsWrappedByTheDevice(t *testing.T) {
	tests := []struct {
		name       string
		refuse     bool
		wantWraps  []string
		wantPixels bool
	}{
		{"a device that wraps", false, []string{"frame 1", "frame 2", "frame 3"}, false},
		{"a device that refuses the handle", true, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := fakedevice.New()
			fake.CompleteReadsOnSubmit = true
			wd := &wrapDevice{Device: fake, refuse: tt.refuse}
			reg := explicit.NewTextureRegistry()
			r := explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) { return wd, nil }, explicit.RendererOpts{Textures: reg})
			w, h, n := 8, 6, 1
			pixelCalls := 0
			id := reg.RegisterHostFrames(func() *ui.Image {
				pixelCalls++
				return ui.NewImageFromRGBA(make([]byte, w*h*4), w, h)
			}, func() (any, int, int, bool) { return fmt.Sprintf("frame %d", n), w, h, true })
			layer := textureScene(func(b *ui.SceneBuilder) { b.AddTexture(id, ui.AddTextureOpts{Width: 40, Height: 30}) })
			empty := textureScene(func(*ui.SceneBuilder) {})
			draw := func(scene *ui.Scene) {
				t.Helper()
				if _, err := r.Draw(window, 100, 100, scene, false); err != nil {
					t.Fatal(err)
				}
			}
			draw(layer) // the first frame: wrapped
			live := fake.Live().Textures
			draw(layer) // the same version: kept
			if got := fake.Live().Textures; got != live {
				t.Errorf("%d textures alive after the same frame, want %d", got, live)
			}
			n++
			reg.MarkFrameAvailable(id)
			draw(layer) // a new frame: wrapped, and the old texture destroyed
			if got := fake.Live().Textures; got != live {
				t.Errorf("%d textures alive after a new frame, want %d: the old frame's texture was destroyed", got, live)
			}
			n++
			w, h = 10, 10 // a frame of another size
			reg.MarkFrameAvailable(id)
			before := len(imageInstances(fake))
			draw(layer)
			if !slices.Equal(wd.wraps, tt.wantWraps) {
				t.Errorf("wrapped %v, want %v", wd.wraps, tt.wantWraps)
			}
			if (pixelCalls > 0) != tt.wantPixels {
				t.Errorf("the frame's pixels were asked for %d times; want them asked: %v", pixelCalls, tt.wantPixels)
			}
			if got := len(imageInstances(fake)) - before; got != 1 {
				t.Errorf("the last frame drew %d image instances, want 1", got)
			}
			for range gpu.IdleFrames + 2 {
				draw(empty)
			}
			if got := fake.Live().Textures; got != live-1 {
				t.Errorf("%d textures alive after the layer went, want %d", got, live-1)
			}
		})
	}
}
