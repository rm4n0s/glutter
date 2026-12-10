package explicit

import (
	"image"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// logTextureOnce logs, at Info level, that a texture layer draws nothing, once for each texture id and reason.
func (b *frameBuilder) logTextureOnce(id int64, reason string) {
	if b.log == nil {
		return
	}
	key := id
	if b.missing[key] {
		return
	}
	if b.missing == nil || len(b.missing) > maxMissingTextures {
		b.missing = map[int64]bool{}
	}
	b.missing[key] = true
	b.log.Info("a texture layer draws nothing", "texture", id, "reason", reason)
}

// maxMissingTextures is how many ids the log-once table holds before it starts over.
const maxMissingTextures = 1024

// texture draws a texture layer (SPEC §27.4): the registered texture, scaled to the layer's rectangle, premultiplied,
// with the layer's filter quality, under the command's transform and clip. It is an image draw: the image shader reads
// the texture directly, so nothing is copied; an RGBA16Float texture holds linear values, which the shader encodes.
// A texture that is not registered, or that the shader cannot read, draws nothing and is logged once.
func (s *shapeContext) texture(l *ui.TextureLayer) (bool, error) {
	b := s.b
	if b.textures == nil {
		b.logTextureOnce(l.TextureID, "the app has no GPU textures")
		return true, nil
	}
	tex, ok := b.textures.Lookup(b.dev, l.TextureID)
	if !ok {
		if handle, w, h, ok := b.textures.HostFrame(l.TextureID); ok {
			if done, ok, err := s.hostFrameTexture(l, handle, w, h); done {
				return ok, err
			}
		}
		if frame, ok := b.textures.ExternalFrame(l.TextureID); ok {
			return s.frameTexture(l, frame)
		}
		if !b.textures.IsFrameSource(l.TextureID) { // a source without a frame yet draws nothing, and is no mistake
			b.logTextureOnce(l.TextureID, "the texture is not registered")
		}
		return true, nil
	}
	d := tex.Desc()
	if d.Kind != TextureKind2D || d.SampleCount != 1 || d.Usage&TextureSampled == 0 {
		b.logTextureOnce(l.TextureID, "the texture is not a 2D texture of one sample that shaders sample")
		return true, nil
	}
	linear := false
	switch d.Format {
	case TextureFormatRGBA8Unorm, TextureFormatBGRA8Unorm:
	case TextureFormatRGBA16Float:
		linear = true
	default:
		b.logTextureOnce(l.TextureID, "the format of the texture is not RGBA8Unorm, BGRA8Unorm or RGBA16Float")
		return true, nil
	}
	if l.Width <= 0 || l.Height <= 0 {
		return true, nil
	}
	s.drawTextureLayer(l, &imageEntry{tex: tex, w: d.Width, h: d.Height, levels: d.MipLevels}, linear)
	return true, nil
}

// frameTexture draws a texture layer that names a source of frames (a player of package video, step 84.1): its newest
// frame, written into the source's texture when it changed, drawn as the texture of a layer is. A source without a
// frame yet draws nothing.
func (s *shapeContext) frameTexture(l *ui.TextureLayer, frame *ui.Image) (bool, error) {
	if l.Width <= 0 || l.Height <= 0 || frame.Width() == 0 || frame.Height() == 0 {
		return true, nil
	}
	entry, err := s.b.res.frameTexture(l.TextureID, frame)
	if err != nil {
		return false, err
	}
	s.drawTextureLayer(l, entry, false)
	return true, nil
}

// hostFrameTexture draws a texture layer that names a source whose frames the platform keeps (the web's <video>, step
// 84.3): the device copies the newest frame into the source's texture, which is drawn as the texture of a layer is. done is
// false when the device cannot copy from the platform's handle, and the caller draws the frame's pixels instead.
func (s *shapeContext) hostFrameTexture(l *ui.TextureLayer, handle any, w, h int) (done, ok bool, err error) {
	if l.Width <= 0 || l.Height <= 0 {
		return true, true, nil
	}
	entry, can, err := s.b.res.hostFrameTexture(l.TextureID, handle, w, h, s.b.textures.Version(l.TextureID))
	if err != nil {
		return true, false, err
	}
	if !can {
		return false, false, nil
	}
	s.drawTextureLayer(l, entry, false)
	return true, true, nil
}

// drawTextureLayer draws the texture of the entry into the layer's rectangle, premultiplied, with the layer's filter
// quality; linear says that it holds linear values, which the shader encodes.
func (s *shapeContext) drawTextureLayer(l *ui.TextureLayer, entry *imageEntry, linear bool) {
	b := s.b
	var info paintInfo
	var sp gpu.PaintSpec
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
			in[11] = 1
			emit(in, covers)
		}
	}
	enc.Rect(entry.w, entry.h, ui.NewRectFromLTWH(0, 0, float64(entry.w), float64(entry.h)),
		ui.NewRectFromLTWH(l.Offset.Dx, l.Offset.Dy, l.Width, l.Height))
}
