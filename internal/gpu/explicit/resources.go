package explicit

import (
	"image"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/soft"
	"github.com/rm4n0s/glutter/ui"
)

// resources are the GPU objects the renderer keeps from frame to frame: the coverage atlas
// for paths, the textures of clip masks and images, and a white texel for draws without a
// clip mask (SPEC §9.1). What a frame uses is kept until the frame after it; the textures that
// are old, or over the budget and not used in the current frame, are destroyed (the device
// finishes the frames that use them first).
type resources struct {
	dev   Device
	frame uint64

	masks *gpu.MaskCache
	pages []Texture // the atlas pages, by index; nil where the atlas freed a page

	clipMasks map[uint64]*clipMask
	clipBytes int

	images     map[gpu.ImageKey]*imageEntry
	imageBytes int
	// mips are the images uploaded since the last frame was recorded, whose mip levels are
	// still to be made by the downsampling pass.
	mips []*imageEntry

	// frames are the textures of the sources of frames (the players of package video), by texture id: one texture for
	// each source, written again when its frame changes.
	frames map[int64]*frameEntry

	white Texture // a 1x1 R8 texture of 255, for draws without a clip mask
	clear Texture // a 1x1 RGBA texture of transparent black, for the image and destination bindings a draw does not use

	// Counters of work done, for FrameStats (the tiles rasterized are masks.Rasterized).
	clipMasksBuilt, imagesUploaded int
}

// clipMask is the texture of the coverage of a clip's shapes over a rectangle of the surface.
type clipMask struct {
	tex        Texture
	x, y, w, h int // the rectangle of the surface the texture covers
	lastUsed   uint64
}

// imageEntry is an image's texture.
type imageEntry struct {
	tex      Texture
	w, h     int
	levels   int    // the number of mip levels, the image itself included
	pix      []byte // kept so that the address in the key is not reused
	bytes    int
	lastUsed uint64
}

// frameEntry is the texture of a source of frames, and the frame it holds.
type frameEntry struct {
	imageEntry
	frame   *ui.Image // the frame the texture holds, for a source of pixels
	host    bool      // a texture of a source whose frames the platform keeps
	version uint64    // the version of the source that a host texture holds
}

func newResources(dev Device) (*resources, error) {
	r := &resources{
		dev:       dev,
		masks:     gpu.NewMaskCache(gpu.AtlasPageSize, gpu.AtlasMaxPages, gpu.AtlasFramePages),
		clipMasks: map[uint64]*clipMask{},
		images:    map[gpu.ImageKey]*imageEntry{},
		frames:    map[int64]*frameEntry{},
	}
	masker := new(soft.Masker)
	r.masks.Rasterize = func(op ui.DisplayOp, m *ui.Matrix4, area image.Rectangle) (image.Rectangle, []float32) {
		mask, _ := masker.OpMask(op, m, area)
		if mask == nil {
			return image.Rectangle{}, nil
		}
		return mask.Rect, mask.Cov
	}
	r.masks.NewPage = func(page int) error {
		tex, err := dev.NewTexture(TextureDesc{Width: gpu.AtlasPageSize, Height: gpu.AtlasPageSize, Format: TextureFormatR8Unorm, MipLevels: 1, Usage: TextureSampled})
		if err != nil {
			return err
		}
		for len(r.pages) <= page {
			r.pages = append(r.pages, nil)
		}
		r.pages[page] = tex
		return nil
	}
	r.masks.FreePage = func(page int) {
		r.pages[page].Destroy()
		r.pages[page] = nil
	}
	r.masks.Upload = func(page, x, y, w, h int, data []byte) error {
		dev.WriteTexture(r.pages[page], 0, image.Rect(x, y, x+w, y+h), data, w)
		return nil
	}
	return r, nil
}

// whiteTexture returns the 1x1 texture of full coverage, made the first time it is asked for.
func (r *resources) whiteTexture() (Texture, error) {
	if r.white == nil {
		white, err := r.dev.NewTexture(TextureDesc{Width: 1, Height: 1, Format: TextureFormatR8Unorm, MipLevels: 1, Usage: TextureSampled})
		if err != nil {
			return nil, err
		}
		r.dev.WriteTexture(white, 0, image.Rect(0, 0, 1, 1), []byte{255}, 1)
		r.white = white
	}
	return r.white, nil
}

// beginFrame starts a frame: what is used from now on survives until the next.
func (r *resources) beginFrame() {
	r.frame++
	r.masks.BeginFrame()
}

// endFrame drops what is old, or over the budget and not used in this frame.
func (r *resources) endFrame() {
	r.masks.EndFrame()
	for k, m := range r.clipMasks {
		if r.frame-m.lastUsed > gpu.IdleFrames {
			r.dropClipMask(k, m)
		}
	}
	for r.clipBytes > gpu.ClipMaskBudget {
		if !r.dropOldestClipMask() {
			break
		}
	}
	for k, e := range r.images {
		if r.frame-e.lastUsed > gpu.IdleFrames {
			r.dropImage(k, e)
		}
	}
	for r.imageBytes > gpu.ImageBudget {
		if !r.dropOldestImage() {
			break
		}
	}
	for id, e := range r.frames {
		if r.frame-e.lastUsed > gpu.IdleFrames {
			r.dropFrame(id, e)
		}
	}
}

// release destroys every texture. The device is closed after it.
func (r *resources) release() {
	for k, m := range r.clipMasks {
		r.dropClipMask(k, m)
	}
	for k, e := range r.images {
		r.dropImage(k, e)
	}
	for id, e := range r.frames {
		r.dropFrame(id, e)
	}
	for _, p := range r.pages {
		if p != nil {
			p.Destroy()
		}
	}
	r.pages = nil
	r.masks.Clear()
	if r.white != nil {
		r.white.Destroy()
		r.white = nil
	}
	if r.clear != nil {
		r.clear.Destroy()
		r.clear = nil
	}
}

// clearTexture returns the 1x1 transparent texture that stands for a texture a draw does not use,
// made the first time it is asked for.
func (r *resources) clearTexture() (Texture, error) {
	if r.clear == nil {
		t, err := r.dev.NewTexture(TextureDesc{Width: 1, Height: 1, Format: TextureFormatRGBA8Unorm, MipLevels: 1, Usage: TextureSampled})
		if err != nil {
			return nil, err
		}
		r.dev.WriteTexture(t, 0, image.Rect(0, 0, 1, 1), []byte{0, 0, 0, 0}, 4)
		r.clear = t
	}
	return r.clear, nil
}

// clipMask returns the mask of the shapes of the clip over the clip's bounds inside a surface
// of w x h pixels, making it if there is none cached. empty says that the shapes leave nothing.
func (r *resources) clipMask(c gpu.Clip, w, h int) (m *clipMask, empty bool, err error) {
	area := gpu.PixelRect(c.Bounds).Intersect(image.Rect(0, 0, w, h))
	if area.Empty() {
		return nil, true, nil
	}
	key := gpu.ClipKey(area, c.Shapes)
	if m, ok := r.clipMasks[key]; ok {
		m.lastUsed = r.frame
		return m, false, nil
	}
	r.clipMasksBuilt++
	data, empty := gpu.ClipCoverage(c, area, func(path *ui.Path, m *ui.Matrix4, aa bool, a image.Rectangle) (image.Rectangle, []float32) {
		mask := soft.ClipMask(path, m, aa, a)
		if mask == nil {
			return image.Rectangle{}, nil
		}
		return mask.Rect, mask.Cov
	})
	if empty {
		return nil, true, nil
	}
	tex, err := r.dev.NewTexture(TextureDesc{Width: area.Dx(), Height: area.Dy(), Format: TextureFormatR8Unorm, MipLevels: 1, Usage: TextureSampled})
	if err != nil {
		return nil, false, err
	}
	r.dev.WriteTexture(tex, 0, image.Rect(0, 0, area.Dx(), area.Dy()), data, area.Dx())
	m = &clipMask{tex: tex, x: area.Min.X, y: area.Min.Y, w: area.Dx(), h: area.Dy(), lastUsed: r.frame}
	r.clipMasks[key] = m
	r.clipBytes += len(data)
	return m, false, nil
}

func (r *resources) dropClipMask(key uint64, m *clipMask) {
	m.tex.Destroy()
	r.clipBytes -= m.w * m.h
	delete(r.clipMasks, key)
}

// dropOldestClipMask drops the least recently used mask that this frame does not use; false
// when there is none.
func (r *resources) dropOldestClipMask() bool {
	var oldestKey uint64
	var oldest *clipMask
	for k, m := range r.clipMasks {
		if m.lastUsed != r.frame && (oldest == nil || m.lastUsed < oldest.lastUsed) {
			oldestKey, oldest = k, m
		}
	}
	if oldest == nil {
		return false
	}
	r.dropClipMask(oldestKey, oldest)
	return true
}

// imageTexture returns the texture of the image, uploading it the first time; its mip levels
// are made when the frame is recorded. It fails with GPUImageTooLarge for an image bigger than
// the device's textures.
func (r *resources) imageTexture(img *ui.Image) (*imageEntry, error) {
	pix := img.Pixels()
	w, h := img.Width(), img.Height()
	key := gpu.KeyOfImage(img)
	if e, ok := r.images[key]; ok {
		e.lastUsed = r.frame
		return e, nil
	}
	if limit := r.dev.Limits().MaxTextureSize; w > limit || h > limit {
		return nil, errors.New(TagGPUImageTooLarge, "the image is larger than the textures of the device", "width", w, "height", h, "limit", limit)
	}
	levels := gpu.MipLevels(w, h)
	usage := TextureSampled
	if levels > 1 {
		usage |= TextureRenderTarget // the downsampling pass draws into the levels
	}
	tex, err := r.dev.NewTexture(TextureDesc{Width: w, Height: h, Format: TextureFormatRGBA8Unorm, MipLevels: levels, Usage: usage})
	if err != nil {
		return nil, err
	}
	r.imagesUploaded++
	r.dev.WriteTexture(tex, 0, image.Rect(0, 0, w, h), pix, w*4)
	e := &imageEntry{tex: tex, w: w, h: h, levels: levels, pix: pix, bytes: len(pix) * 4 / 3, lastUsed: r.frame}
	r.images[key] = e
	r.imageBytes += e.bytes
	if levels > 1 {
		r.mips = append(r.mips, e)
	}
	return e, nil
}

func (r *resources) dropImage(key gpu.ImageKey, e *imageEntry) {
	e.tex.Destroy()
	r.imageBytes -= e.bytes
	delete(r.images, key)
	for i, m := range r.mips {
		if m == e {
			r.mips = append(r.mips[:i], r.mips[i+1:]...)
			break
		}
	}
}

// dropOldestImage drops the least recently used image that this frame does not use; false
// when there is none.
func (r *resources) dropOldestImage() bool {
	var oldestKey gpu.ImageKey
	var oldest *imageEntry
	for k, e := range r.images {
		if e.lastUsed != r.frame && (oldest == nil || e.lastUsed < oldest.lastUsed) {
			oldestKey, oldest = k, e
		}
	}
	if oldest == nil {
		return false
	}
	r.dropImage(oldestKey, oldest)
	return true
}

// frameTexture returns the texture of the source of frames with the id, holding the frame: the texture is made the first
// time and again when the frame's size changes, and written when the frame is not the one it holds. It has one level:
// a video is drawn near its size.
func (r *resources) frameTexture(id int64, frame *ui.Image) (*imageEntry, error) {
	w, h := frame.Width(), frame.Height()
	e, ok := r.frames[id]
	if ok && (e.w != w || e.h != h || e.host) {
		r.dropFrame(id, e)
		ok = false
	}
	if !ok {
		if limit := r.dev.Limits().MaxTextureSize; w > limit || h > limit {
			return nil, errors.New(TagGPUImageTooLarge, "the frame is larger than the textures of the device", "width", w, "height", h, "limit", limit)
		}
		tex, err := r.dev.NewTexture(TextureDesc{Width: w, Height: h, Format: TextureFormatRGBA8Unorm, MipLevels: 1, Usage: TextureSampled})
		if err != nil {
			return nil, err
		}
		e = &frameEntry{imageEntry: imageEntry{tex: tex, w: w, h: h, levels: 1, bytes: w * h * 4}}
		r.frames[id] = e
	}
	e.lastUsed = r.frame
	if e.frame != frame {
		r.dev.WriteTexture(e.tex, 0, image.Rect(0, 0, w, h), frame.Pixels(), w*4)
		r.imagesUploaded++
		e.frame = frame
	}
	return &e.imageEntry, nil
}

// hostFrameTexture returns the texture of a source whose frames the platform keeps (RegisterHostFrames, steps 84.3 and
// 88.1), holding its newest frame. When the source's version changed, a device that wraps the platform's frames
// (HostImageWrapper: Metal, a CVPixelBuffer) gives a texture of the new frame without a copy, and the texture of the old
// one is destroyed; a device that copies them (HostImageWriter: WebGPU, the <video> element) copies the frame into the
// source's texture. ok is false when the device can do neither with the handle; the frame is then drawn from its pixels.
func (r *resources) hostFrameTexture(id int64, handle any, w, h int, version uint64) (entry *imageEntry, ok bool, err error) {
	if hw, can := r.dev.(HostImageWrapper); can {
		return r.wrappedFrameTexture(hw, id, handle, w, h, version)
	}
	hw, can := r.dev.(HostImageWriter)
	if !can {
		return nil, false, nil
	}
	e, found := r.frames[id]
	if found && (e.w != w || e.h != h || !e.host) {
		r.dropFrame(id, e)
		found = false
	}
	if !found {
		if limit := r.dev.Limits().MaxTextureSize; w > limit || h > limit {
			return nil, false, errors.New(TagGPUImageTooLarge, "the frame is larger than the textures of the device", "width", w, "height", h, "limit", limit)
		}
		tex, err := r.dev.NewTexture(TextureDesc{Width: w, Height: h, Format: TextureFormatRGBA8Unorm, MipLevels: 1, Usage: TextureSampled | TextureRenderTarget})
		if err != nil {
			return nil, false, err
		}
		e = &frameEntry{imageEntry: imageEntry{tex: tex, w: w, h: h, levels: 1, bytes: w * h * 4}, host: true}
		r.frames[id] = e
	}
	e.lastUsed = r.frame
	if e.version != version {
		if !hw.WriteHostImage(e.tex, handle, w, h) {
			r.dropFrame(id, e)
			return nil, false, nil
		}
		r.imagesUploaded++
		e.version = version
	}
	return &e.imageEntry, true, nil
}

// wrappedFrameTexture is hostFrameTexture for a device that wraps the platform's frames (step 88.1): the source's entry
// holds the texture of the frame of its version, and a new version wraps the new frame and destroys the old texture.
func (r *resources) wrappedFrameTexture(hw HostImageWrapper, id int64, handle any, w, h int, version uint64) (entry *imageEntry, ok bool, err error) {
	e, found := r.frames[id]
	if found && !e.host {
		r.dropFrame(id, e)
		found = false
	}
	if found && e.version == version {
		e.lastUsed = r.frame
		return &e.imageEntry, true, nil
	}
	if limit := r.dev.Limits().MaxTextureSize; w > limit || h > limit {
		return nil, false, errors.New(TagGPUImageTooLarge, "the frame is larger than the textures of the device", "width", w, "height", h, "limit", limit)
	}
	tex, can := hw.WrapHostImage(handle, w, h)
	if !can {
		if found {
			r.dropFrame(id, e)
		}
		return nil, false, nil
	}
	if found {
		e.tex.Destroy()
	} else {
		e = &frameEntry{host: true}
		r.frames[id] = e
	}
	e.imageEntry = imageEntry{tex: tex, w: w, h: h, levels: 1, bytes: w * h * 4, lastUsed: r.frame}
	e.version = version
	r.imagesUploaded++
	return &e.imageEntry, true, nil
}

// dropFrame destroys the texture of a source of frames.
func (r *resources) dropFrame(id int64, e *frameEntry) {
	e.tex.Destroy()
	delete(r.frames, id)
}
