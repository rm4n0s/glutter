package gles

import "github.com/rm4n0s/glutter/internal/gpu/explicit"

// glFormat is how the GPU device (gpudevice.go) stores a texture format in GL and uploads it: the
// internal format of the storage, and the format and type of the pixels of an upload.
type glFormat struct {
	internal, format, kind uint32
	// swapRB says that the bytes 0 and 2 of each pixel are swapped on upload and on read-back:
	// BGRA8Unorm is stored as RGBA8, which GL ES 3.0 can sample, draw into and read.
	swapRB bool
}

// glFormatOf returns how the format is stored (SPEC §27.13); false for a format GL has no
// storage for (the unspecified one).
func glFormatOf(f explicit.TextureFormat) (glFormat, bool) {
	switch f {
	case explicit.TextureFormatRGBA8Unorm:
		return glFormat{internal: glRgba8, format: glRgba, kind: glUnsignedByte}, true
	case explicit.TextureFormatBGRA8Unorm:
		return glFormat{internal: glRgba8, format: glRgba, kind: glUnsignedByte, swapRB: true}, true
	case explicit.TextureFormatR8Unorm:
		return glFormat{internal: glR8, format: glRed, kind: glUnsignedByte}, true
	case explicit.TextureFormatRGBA16Float:
		return glFormat{internal: glRgba16f, format: glRgba, kind: glHalfFloat}, true
	case explicit.TextureFormatRGBA32Float:
		return glFormat{internal: glRgba32f, format: glRgba, kind: glFloat}, true
	case explicit.TextureFormatR32Float:
		return glFormat{internal: glR32f, format: glRed, kind: glFloat}, true
	case explicit.TextureFormatR32Uint:
		return glFormat{internal: glR32ui, format: glRedInteger, kind: glUnsignedInt}, true
	case explicit.TextureFormatRG32Uint:
		return glFormat{internal: glRg32ui, format: glRgInteger, kind: glUnsignedInt}, true
	case explicit.TextureFormatDepth32Float:
		return glFormat{internal: glDepthComponent32f, format: glDepthComponent, kind: glFloat}, true
	case explicit.TextureFormatDepth24PlusStencil8:
		return glFormat{internal: glDepth24Stencil8, format: glDepthStencil, kind: glUnsignedInt248}, true
	}
	return glFormat{}, false
}

// swapRedBlue writes src into dst with the bytes 0 and 2 of each 4-byte pixel swapped, and returns
// dst, grown to the length of src when it is shorter. It turns BGRA into RGBA and back.
func swapRedBlue(dst, src []byte) []byte {
	if cap(dst) < len(src) {
		dst = make([]byte, len(src))
	}
	dst = dst[:len(src)]
	n := len(src) &^ 3
	for i := 0; i < n; i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
	}
	copy(dst[n:], src[n:])
	return dst
}
