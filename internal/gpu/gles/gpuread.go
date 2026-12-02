package gles

import (
	"encoding/binary"
	"image"
	"math"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// readFormat is how the GPU device reads a texture format with readPixels, which WebGL 2 promises only
// for four channels (SPEC §27.13): the format, the type, and the bytes of a pixel read.
func readFormat(f explicit.TextureFormat) (format, kind uint32, bpp int) {
	switch f {
	case explicit.TextureFormatRGBA32Float, explicit.TextureFormatRGBA16Float, explicit.TextureFormatR32Float:
		return glRgba, glFloat, 16
	case explicit.TextureFormatR32Uint, explicit.TextureFormatRG32Uint:
		return glRgbaInteger, glUnsignedInt, 16
	}
	return glRgba, glUnsignedByte, 4
}

// repack turns n pixels read in the form of readFormat into the bytes of the format: BGRA gets its bytes
// 0 and 2 swapped back, R8 keeps the first byte, RGBA16Float gets its floats as half floats, R32Float
// and R32Uint keep the first word, RG32Uint the first two.
func repack(raw []byte, f explicit.TextureFormat, n int) []byte {
	switch f {
	case explicit.TextureFormatRGBA8Unorm, explicit.TextureFormatRGBA32Float:
		return raw
	case explicit.TextureFormatBGRA8Unorm:
		return swapRedBlue(raw, raw)
	}
	bpp := f.BytesPerPixel()
	_, _, read := readFormat(f)
	out := make([]byte, n*bpp)
	for i := 0; i < n; i++ {
		px := raw[i*read:]
		dst := out[i*bpp:]
		switch f {
		case explicit.TextureFormatR8Unorm:
			dst[0] = px[0]
		case explicit.TextureFormatRGBA16Float:
			for c := 0; c < 4; c++ {
				v := math.Float32frombits(binary.LittleEndian.Uint32(px[c*4:]))
				binary.LittleEndian.PutUint16(dst[c*2:], explicit.Float16Bits(v))
			}
		case explicit.TextureFormatR32Float, explicit.TextureFormatR32Uint:
			copy(dst[:4], px[:4])
		case explicit.TextureFormatRG32Uint:
			copy(dst[:8], px[:8])
		}
	}
	return out
}

// unpackRGBA turns the bytes of a format, w × h pixels in rows of rowBytes, into an image, as the other
// backends do for ReadTexture: BGRA is swapped and a one-channel texture becomes gray.
func unpackRGBA(data []byte, rowBytes, w, h int, f explicit.TextureFormat) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bpp := f.BytesPerPixel()
	for y := 0; y < h; y++ {
		row := data[y*rowBytes:]
		dst := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			p := row[x*bpp:]
			switch f {
			case explicit.TextureFormatBGRA8Unorm:
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = p[2], p[1], p[0], p[3]
			case explicit.TextureFormatR8Unorm:
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = p[0], p[0], p[0], 255
			default:
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = p[0], p[1], p[2], p[3]
			}
		}
	}
	return img
}
