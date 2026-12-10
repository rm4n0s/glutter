package mfvideo

import "github.com/rm4n0s/glutter/ui"

// imageOfBGRA copies the BGRA pixels of a frame (rows of stride bytes) into a new RGBA image, opaque as a video's frames are;
// nil when the pixels are fewer than the size needs.
func imageOfBGRA(pix []byte, stride, w, h int) *ui.Image {
	if w <= 0 || h <= 0 || stride < w*4 || len(pix) < (h-1)*stride+w*4 {
		return nil
	}
	out := make([]byte, w*h*4)
	for y := range h {
		src := pix[y*stride : y*stride+w*4]
		dst := out[y*w*4 : (y+1)*w*4]
		for x := 0; x < len(src); x += 4 {
			dst[x], dst[x+1], dst[x+2], dst[x+3] = src[x+2], src[x+1], src[x], 0xff
		}
	}
	return ui.NewImageFromRGBA(out, w, h)
}
