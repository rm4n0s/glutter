package gles

import (
	"image"
	"slices"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// gpuTexture is a texture of the GPU device, or a view of one level or one layer of one (made by Level
// and Layer, which own nothing). A texture of one sample is a GL texture with immutable storage; a
// multisampled one is a renderbuffer, which a pass draws into and resolves and no shader reads (SPEC
// §27.13 rule 3).
type gpuTexture struct {
	d    *GPUDevice
	desc explicit.TextureDesc
	f    glFormat
	// target is TEXTURE_2D, TEXTURE_CUBE_MAP, TEXTURE_2D_ARRAY or TEXTURE_3D, or RENDERBUFFER for a
	// multisampled texture; id is the GL texture or renderbuffer. A view has its parent's.
	target, id uint32
	// base is the mip level of the GL texture that a view starts at, and baseLayer its layer.
	base, baseLayer int
	parent          *gpuTexture
	levels          []*gpuTexture
	layers          map[[2]int]*gpuTexture
	// fbos are the framebuffers the texture is attached to, which go with it (gpupass.go).
	fbos      []fboKey
	destroyed bool
	// layer is the 2D renderer's handle of the GL texture when a texture layer draws it (texture_layer.go).
	layer *Texture
}

var _ explicit.Texture = (*gpuTexture)(nil)

// Desc implements explicit.Texture.
func (t *gpuTexture) Desc() explicit.TextureDesc { return t.desc }

// Level implements explicit.Texture: a view of one level, which keeps the kind of the texture.
func (t *gpuTexture) Level(i int) explicit.Texture {
	if i < 0 || i >= t.desc.MipLevels {
		panic(errors.New(tagGLDeviceLevelInvalid, "the texture has no such mip level", "level", i, "levels", t.desc.MipLevels))
	}
	if t.desc.MipLevels == 1 || t.parent != nil {
		return t
	}
	if t.levels == nil {
		t.levels = make([]*gpuTexture, t.desc.MipLevels)
	}
	if lv := t.levels[i]; lv != nil {
		return lv
	}
	desc := t.desc
	desc.Width, desc.Height, desc.MipLevels = max(desc.Width>>i, 1), max(desc.Height>>i, 1), 1
	if desc.Kind == explicit.TextureKind3D {
		desc.DepthOrLayers = max(desc.DepthOrLayers>>i, 1)
	}
	lv := &gpuTexture{d: t.d, desc: desc, f: t.f, target: t.target, id: t.id, base: i, parent: t}
	t.levels[i] = lv
	return lv
}

// Layer implements explicit.Texture: a 2D view of one layer of one level.
func (t *gpuTexture) Layer(level, layer int) explicit.Texture {
	t.d.limits.CheckLayer(t.desc, level, layer)
	if t.desc.Kind == explicit.TextureKind2D {
		return t.Level(level)
	}
	if t.parent != nil {
		panic(errors.New(tagGLDeviceLevelInvalid, "Layer is called on the texture, not on a view of a level", "level", level, "layer", layer))
	}
	key := [2]int{level, layer}
	if lv := t.layers[key]; lv != nil {
		return lv
	}
	desc := t.desc
	desc.Kind, desc.DepthOrLayers, desc.MipLevels = explicit.TextureKind2D, 1, 1
	desc.Width, desc.Height = max(desc.Width>>level, 1), max(desc.Height>>level, 1)
	lv := &gpuTexture{d: t.d, desc: desc, f: t.f, target: t.target, id: t.id, base: level, baseLayer: layer, parent: t}
	if t.layers == nil {
		t.layers = map[[2]int]*gpuTexture{}
	}
	t.layers[key] = lv
	return lv
}

// Destroy implements explicit.Texture: it deletes the GL texture or renderbuffer. A view owns nothing;
// twice is fine.
func (t *gpuTexture) Destroy() {
	if t.destroyed || t.parent != nil {
		return
	}
	t.destroyed = true
	delete(t.d.textures, t)
	if t.d.lost {
		t.id, t.fbos = 0, nil // they went with the context
		return
	}
	if !t.d.closed {
		t.d.dropFramebuffers(t)
		t.d.st.forgetTexture(t.id)
	}
	t.d.dev.forgetTexture(t.id) // a texture layer bound it through the 2D device
	t.layer = nil
	if t.target == glRenderbuffer {
		t.d.gl.deleteRenderbuffer(t.id)
	} else {
		t.d.gl.deleteTexture(t.id)
	}
	t.id = 0
}

// textureTarget is the GL target of a texture of the kind.
func textureTarget(k explicit.TextureKind) uint32 {
	switch k {
	case explicit.TextureKindCube:
		return glTextureCubeMap
	case explicit.TextureKind2DArray:
		return glTexture2DArray
	case explicit.TextureKind3D:
		return glTexture3D
	}
	return glTexture2D
}

// NewTexture implements explicit.Device. A texture without a size or a format, and a multisampled
// texture of a format that the context has no 4 samples of, fail with GPUInvalidDescriptor (metadata
// field); a storage texture fails with GPUFeatureUnavailable.
func (d *GPUDevice) NewTexture(desc explicit.TextureDesc) (explicit.Texture, error) {
	d.limits.CheckTexture(desc)
	if err := d.usable(); err != nil {
		return nil, err
	}
	desc = desc.Normalized()
	f, ok := glFormatOf(desc.Format)
	if !ok || desc.Width < 1 || desc.Height < 1 || desc.DepthOrLayers < 1 {
		return nil, errors.New(tagGPUInvalidDescriptor, "a texture needs a size and a format", "field", "Format",
			"width", desc.Width, "height", desc.Height, "format", int(desc.Format))
	}
	if desc.Usage&explicit.TextureStorage != 0 {
		return nil, errors.New(tagGPUFeatureUnavailable, "the GL device has no storage textures", "feature", "Compute")
	}
	t := &gpuTexture{d: d, desc: desc, f: f}
	if desc.SampleCount > 1 {
		// GL ES 3.0 has no multisampled integer renderbuffer (renderbufferStorageMultisample gives
		// INVALID_OPERATION), whatever the query says: Firefox lists 4 samples for R32UI.
		integer := f.format == glRedInteger || f.format == glRgInteger
		if integer || !slices.Contains(d.gl.getInternalformatSamples(glRenderbuffer, f.internal), int32(desc.SampleCount)) {
			return nil, errors.New(tagGPUInvalidDescriptor, "the GL context has no multisampling of the format", "field", "SampleCount",
				"format", int(desc.Format), "samples", desc.SampleCount)
		}
		t.target, t.id = glRenderbuffer, d.gl.genRenderbuffer()
		d.gl.bindRenderbuffer(glRenderbuffer, t.id)
		d.gl.renderbufferStorageMultisample(glRenderbuffer, int32(desc.SampleCount), f.internal, int32(desc.Width), int32(desc.Height))
		d.gl.bindRenderbuffer(glRenderbuffer, 0)
		d.textures[t] = struct{}{}
		return t, nil
	}
	t.target, t.id = textureTarget(desc.Kind), d.gl.genTexture()
	d.gl.bindTexture(t.target, t.id)
	switch t.target {
	case glTexture2D, glTextureCubeMap:
		d.gl.texStorage2D(t.target, int32(desc.MipLevels), f.internal, int32(desc.Width), int32(desc.Height))
	default:
		d.gl.texStorage3D(t.target, int32(desc.MipLevels), f.internal, int32(desc.Width), int32(desc.Height), int32(desc.DepthOrLayers))
	}
	d.unbindTexture(t.target)
	d.textures[t] = struct{}{}
	return t, nil
}

// unbindTexture binds no texture to the target on the active unit (the 2D device's, which the GPU
// device does not change), and tells the 2D device when it is the 2D target that it caches.
func (d *GPUDevice) unbindTexture(target uint32) {
	d.gl.bindTexture(target, 0)
	if u := d.dev.state.activeUnit; u < maxGPUUnits {
		d.st.unitKnown[u] = false
	}
	if target == glTexture2D && d.dev.state.activeUnit < maxTrackedUnits {
		d.dev.state.texture[d.dev.state.activeUnit] = 0
	}
}

// WriteTexture implements explicit.Device.
func (d *GPUDevice) WriteTexture(t explicit.Texture, level int, r image.Rectangle, data []byte, stride int) {
	if r.Empty() {
		d.texture(t)
		return
	}
	d.upload(d.texture(t), level, [3]int{r.Min.X, r.Min.Y, 0}, [3]int{r.Dx(), r.Dy(), 1}, data, stride, r.Dy())
}

// WriteTextureRegion implements explicit.Device.
func (d *GPUDevice) WriteTextureRegion(t explicit.Texture, region explicit.TextureRegion, data []byte, bytesPerRow, rowsPerImage int) {
	gt := d.texture(t)
	if region.Size[0] <= 0 || region.Size[1] <= 0 || region.Size[2] <= 0 {
		return
	}
	d.upload(gt, region.Level, region.Origin, region.Size, data, bytesPerRow, rowsPerImage)
}

// texture returns the device's texture of t, and panics with GLDeviceForeignResource when it is not one.
func (d *GPUDevice) texture(t explicit.Texture) *gpuTexture {
	gt, ok := t.(*gpuTexture)
	if !ok || gt.d != d {
		panic(errors.New(tagGLDeviceForeignResource, "the resource was not made by this GL device", "resource", "texture"))
	}
	return gt
}

// upload fills a box of a level of the texture (or view) from data, whose rows are bytesPerRow apart
// and whose layers or slices rowsPerImage rows apart; the first row is the top row, uploaded as it is
// (SPEC §27.13: clip space is WebGPU's, so row 0 is the top everywhere). A cube is uploaded a face at
// a time; arrays and 3D textures in one call. A texture that cannot be written (a depth format, a
// renderbuffer) is left alone.
func (d *GPUDevice) upload(t *gpuTexture, level int, origin, size [3]int, data []byte, bytesPerRow, rowsPerImage int) {
	if t.destroyed || d.gone() || t.target == glRenderbuffer || !t.desc.Format.CanBeWritten() || len(data) == 0 {
		return
	}
	if p := t.parent; p != nil && p.destroyed {
		return
	}
	bpp := t.desc.Format.BytesPerPixel()
	if bytesPerRow <= 0 {
		bytesPerRow = size[0] * bpp
	}
	if rowsPerImage <= 0 {
		rowsPerImage = size[1]
	}
	if bytesPerRow%bpp != 0 {
		// UNPACK_ROW_LENGTH counts pixels: rows whose distance is not whole pixels (an RGBA32Float row
		// with 8 bytes of padding) are packed first.
		d.packed = packBox(d.packed, data, size, bytesPerRow, rowsPerImage, bpp)
		data, bytesPerRow, rowsPerImage = d.packed, size[0]*bpp, size[1]
	}
	if t.f.swapRB {
		d.swapped = swapRedBlue(d.swapped, data)
		data = d.swapped
	}
	g := d.gl
	g.pixelStorei(glUnpackAlignment, 1)
	g.pixelStorei(glUnpackRowLength, int32(bytesPerRow/bpp))
	g.bindTexture(t.target, t.id)
	lvl := int32(t.base + level)
	x, y, w, h := int32(origin[0]), int32(origin[1]), int32(size[0]), int32(size[1])
	z := t.baseLayer + origin[2]
	switch t.target {
	case glTexture2D:
		g.texSubImage2D(glTexture2D, lvl, x, y, w, h, t.f.format, t.f.kind, data)
	case glTextureCubeMap:
		image := bytesPerRow * rowsPerImage
		for i := 0; i < size[2] && i*image < len(data); i++ {
			g.texSubImage2D(glTextureCubeMapPositiveX+uint32(z+i), lvl, x, y, w, h, t.f.format, t.f.kind, data[i*image:])
		}
	default:
		if rowsPerImage != size[1] {
			g.pixelStorei(glUnpackImageHeight, int32(rowsPerImage))
		}
		g.texSubImage3D(t.target, lvl, x, y, int32(z), w, h, int32(size[2]), t.f.format, t.f.kind, data)
		if rowsPerImage != size[1] {
			g.pixelStorei(glUnpackImageHeight, 0)
		}
	}
	d.unbindTexture(t.target)
	g.pixelStorei(glUnpackRowLength, 0)
}

// packBox copies the rows of a box (size[0] pixels of bpp bytes, size[1] rows of each of size[2] images)
// out of data, whose rows are bytesPerRow apart and images rowsPerImage rows apart, into dst with no gap,
// and returns dst, grown when it is shorter. A row that data does not hold whole is left as it is.
func packBox(dst, data []byte, size [3]int, bytesPerRow, rowsPerImage, bpp int) []byte {
	row := size[0] * bpp
	n := row * size[1] * size[2]
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	for z := 0; z < size[2]; z++ {
		for y := 0; y < size[1]; y++ {
			src := (z*rowsPerImage + y) * bytesPerRow
			if src >= len(data) {
				return dst
			}
			copy(dst[(z*size[1]+y)*row:(z*size[1]+y+1)*row], data[src:min(src+row, len(data))])
		}
	}
	return dst
}

// gpuSampler is a GL sampler object.
type gpuSampler struct {
	d         *GPUDevice
	id        uint32
	destroyed bool
}

var _ explicit.Sampler = (*gpuSampler)(nil)

// Destroy implements explicit.Sampler: it deletes the sampler object. Twice is fine.
func (s *gpuSampler) Destroy() {
	if s.destroyed {
		return
	}
	s.destroyed = true
	delete(s.d.samplers, s)
	if !s.d.lost {
		s.d.st.forgetSampler(s.id)
		s.d.gl.deleteSampler(s.id)
	}
	s.id = 0
}

// NewSampler implements explicit.Device.
func (d *GPUDevice) NewSampler(desc explicit.SamplerDesc) (explicit.Sampler, error) {
	if err := d.usable(); err != nil {
		return nil, err
	}
	s := &gpuSampler{d: d, id: d.makeSampler(desc)}
	d.samplers[s] = struct{}{}
	return s, nil
}

// makeSampler makes a sampler object of the description. A sampler without a mip filter reads level 0
// only, and with its magnification filter, as WebGPU's lodMaxClamp of 0 does: GL clamps the level of
// detail to TEXTURE_MAX_LOD before it chooses between the two filters.
func (d *GPUDevice) makeSampler(desc explicit.SamplerDesc) uint32 {
	g := d.gl
	id := g.genSampler()
	g.samplerParameteri(id, glTextureMinFilter, minFilter(desc.MinFilter, desc.MipmapFilter))
	g.samplerParameteri(id, glTextureMagFilter, filter(desc.MagFilter))
	g.samplerParameteri(id, glTextureWrapS, wrap(desc.AddressU))
	g.samplerParameteri(id, glTextureWrapT, wrap(desc.AddressV))
	g.samplerParameteri(id, glTextureWrapR, wrap(desc.AddressW))
	if desc.MipmapFilter == explicit.FilterUnspecified {
		g.samplerParameterf(id, glTextureMaxLod, 0)
	}
	return id
}

// filter is the GL filter of a filter mode.
func filter(f explicit.FilterMode) int32 {
	if f == explicit.FilterLinear {
		return glLinear
	}
	return glNearest
}

// minFilter is the GL minification filter of a filter and a mip filter.
func minFilter(f, mip explicit.FilterMode) int32 {
	linear := f == explicit.FilterLinear
	switch mip {
	case explicit.FilterNearest:
		if linear {
			return glLinearMipmapNearest
		}
		return glNearestMipmapNearest
	case explicit.FilterLinear:
		if linear {
			return glLinearMipmapLinear
		}
		return glNearestMipmapLinear
	}
	return filter(f)
}

// wrap is the GL wrap mode of an address mode.
func wrap(a explicit.AddressMode) int32 {
	switch a {
	case explicit.AddressRepeat:
		return glRepeat
	case explicit.AddressMirror:
		return glMirroredRepeat
	}
	return glClampToEdge
}
