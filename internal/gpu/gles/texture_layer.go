package gles

import (
	"image"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/ui"
)

// This file draws a texture layer (SPEC §27.4, §27.13) with the renderer's GPUDevice: the registered texture is
// drawn as an image, by the image program, over its GL texture. The texture is the device's: it is never pooled or
// deleted here.

// textureCommand draws a CommandTexture. Without a GPUDevice (Linux, Android, or a WebGL context without float
// color targets) only a layer of a source of frames (a player of package video) is drawn; another is skipped and
// counted, and the engine logs it once.
func (b *frameBuilder) textureCommand(c gpu.Command) error {
	b.stats.Commands++
	if b.gpuDev == nil && (b.textures == nil || !b.textures.IsFrameSource(c.Layer.(*ui.TextureLayer).TextureID)) {
		b.stats.Skipped++
		return nil
	}
	switch {
	case b.skipping > 0:
		b.stats.Skipped++
		return nil
	case b.culled > 0:
		b.stats.Drawn++
		return nil
	}
	if len(b.layers) > 0 {
		// The raster cache never keeps a texture layer: its texture changes without the scene.
		b.layers[0].keyed = false
	}
	drawn, err := b.texture(c)
	if err != nil {
		return err
	}
	if drawn {
		b.stats.Drawn++
	} else {
		b.stats.Skipped++
	}
	return nil
}

// texture sets up the transform and the clip of a texture command and draws its layer. It reports whether the
// command was drawn, or needed no drawing.
func (b *frameBuilder) texture(c gpu.Command) (bool, error) {
	if c.Clip.IsEmpty() {
		return true, nil
	}
	if gpu.HasPerspective(&c.Transform) {
		t, ok := gpu.AffinePerspective(c.Op, &c.Transform)
		if !ok {
			return false, b.unsupported("perspective transform")
		}
		c.Transform = t
	}
	ctx := b.context(c)
	defer b.release()
	if done, ok, err := ctx.setupClip(); done {
		return ok, err
	}
	return ctx.texture(c.Layer.(*ui.TextureLayer))
}

// texture draws a texture layer: the registered texture of the renderer's GPUDevice, scaled to the layer's
// rectangle, premultiplied, top row first, with the layer's filter quality, under the command's transform and clip.
// An RGBA16Float texture holds linear values, which the image shader encodes to sRGB. A texture that is not
// registered for the device, was destroyed, or that the image program cannot read draws nothing and is logged once.
// A source of frames draws its newest frame (frameTexture).
func (s *shapeContext) texture(l *ui.TextureLayer) (bool, error) {
	b := s.b
	if b.textures == nil {
		b.logTextureOnce(l.TextureID, "the app has no GPU textures")
		return true, nil
	}
	if b.textures.IsFrameSource(l.TextureID) {
		if handle, w, h, ok := b.textures.HostFrame(l.TextureID); ok && l.Width > 0 && l.Height > 0 && s.b.res != nil {
			entry, can, err := s.b.res.hostFrameTexture(l.TextureID, handle, w, h, b.textures.Version(l.TextureID))
			if err != nil {
				return false, err
			}
			if can {
				s.drawTextureLayer(l, entry, false)
				return true, nil
			}
		}
		frame, ok := b.textures.ExternalFrame(l.TextureID)
		if !ok { // no frame yet
			return true, nil
		}
		return s.frameTexture(l, frame)
	}
	if b.gpuDev == nil {
		b.logTextureOnce(l.TextureID, "the app has no GPU textures")
		return true, nil
	}
	reg, ok := b.textures.Lookup(b.gpuDev, l.TextureID)
	if !ok {
		b.logTextureOnce(l.TextureID, "the texture is not registered")
		return true, nil
	}
	t, ok := reg.(*gpuTexture)
	if !ok || t.d != b.gpuDev || t.destroyed {
		b.logTextureOnce(l.TextureID, "the texture was destroyed")
		return true, nil
	}
	d := t.desc
	if d.Kind != explicit.TextureKind2D || d.SampleCount > 1 || d.Usage&explicit.TextureSampled == 0 || t.target != glTexture2D {
		b.logTextureOnce(l.TextureID, "the texture is not a 2D texture of one sample that shaders sample")
		return true, nil
	}
	linear := false
	switch d.Format {
	case explicit.TextureFormatRGBA8Unorm, explicit.TextureFormatBGRA8Unorm:
	case explicit.TextureFormatRGBA16Float:
		linear = true
	default:
		b.logTextureOnce(l.TextureID, "the format of the texture is not RGBA8Unorm, BGRA8Unorm or RGBA16Float")
		return true, nil
	}
	if l.Width <= 0 || l.Height <= 0 {
		return true, nil
	}
	s.drawTextureLayer(l, &imageEntry{tex: t.layerTexture(t.d.dev), w: d.Width, h: d.Height, levels: d.MipLevels}, linear)
	return true, nil
}

// frameTexture draws a texture layer that names a source of frames (a player of package video, step 84.1): its newest
// frame, written into the source's texture when it changed, drawn as the texture of a layer is.
func (s *shapeContext) frameTexture(l *ui.TextureLayer, frame *ui.Image) (bool, error) {
	if l.Width <= 0 || l.Height <= 0 || frame.Width() == 0 || frame.Height() == 0 || s.b.res == nil {
		return true, nil
	}
	entry, err := s.b.res.frameTexture(l.TextureID, frame)
	if err != nil {
		return false, err
	}
	s.drawTextureLayer(l, entry, false)
	return true, nil
}

// drawTextureLayer draws the texture of the entry into the layer's rectangle, premultiplied, with the layer's filter
// quality; linear says that it holds linear values, which the image shader encodes.
func (s *shapeContext) drawTextureLayer(l *ui.TextureLayer, entry *imageEntry, linear bool) {
	b := s.b
	var info paintInfo
	var sp paintSpec
	b.setBlend(&info, &sp, ui.BlendModeSrcOver)
	info.color = [4]float32{1, 1, 1, 1}
	info.aa = true
	info.spec = b.intern(&sp)
	paint := ui.NewPaint()
	paint.SetFilterQuality(l.FilterQuality)
	enc := s.imageEncoder(info, entry, paint)
	if linear {
		emit := enc.Emit
		enc.Emit = func(in *gpu.ImageInstance, covers image.Rectangle) {
			in[11] = 1 // the image shader encodes the linear texels to sRGB
			emit(in, covers)
		}
	}
	enc.Rect(entry.w, entry.h, ui.NewRectFromLTWH(0, 0, float64(entry.w), float64(entry.h)),
		ui.NewRectFromLTWH(l.Offset.Dx, l.Offset.Dy, l.Width, l.Height))
}

// layerTexture returns the 2D renderer's handle of the GL texture, made the first time, whose sampling parameters
// are those of an image (the filters of the image program, clamped at the edges). It is not a texture of the pools:
// the device deletes the GL texture.
func (t *gpuTexture) layerTexture(dev *Device) *Texture {
	if t.layer == nil || t.layer.id != t.id {
		t.layer = &Texture{id: t.id, w: t.desc.Width, h: t.desc.Height, dev: dev}
		dev.SetTextureParams(t.layer, glLinearMipmapNearest, glLinear, glClampToEdge, glClampToEdge)
	}
	return t.layer
}

// logTextureOnce logs, at Info level, that a texture layer draws nothing, once for each texture id.
func (b *frameBuilder) logTextureOnce(id int64, reason string) {
	if b.log == nil || b.missing[id] {
		return
	}
	if b.missing == nil || len(b.missing) > maxMissingTextures {
		b.missing = map[int64]bool{}
	}
	b.missing[id] = true
	b.log.Info("a texture layer draws nothing", "texture", id, "reason", reason)
}

// maxMissingTextures is how many ids the log-once table holds before it starts over.
const maxMissingTextures = 1024
