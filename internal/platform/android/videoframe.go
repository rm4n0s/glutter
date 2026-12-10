package android

import "github.com/rm4n0s/glutter/ui"

// yuvPlanes is an image of YUV 4:2:0 of an ImageReader (android.media.Image, YUV_420_888): the planes of Y, U and V with their row
// and pixel strides (U and V are interleaved when their pixel stride is 2), and the crop rectangle of the picture in them.
type yuvPlanes struct {
	Width, Height, CropLeft, CropTop int
	Y                                []byte
	YRow, YPix                       int
	U, V                             []byte
	UVRow, UVPix                     int
}

// The coefficients of the conversion of limited-range YUV into RGB, times 1024: 1.164 for Y, then those of V for red, of U and V
// for green, and of U for blue.
var (
	bt601 = [5]int{1192, 1634, -401, -832, 2066}
	bt709 = [5]int{1192, 1836, -218, -546, 2163}
)

// rgba converts the picture into a frame (opaque, so premultiplied already), with the coefficients of BT.709 or BT.601; nil when
// the planes are too small for their strides.
func (p yuvPlanes) rgba(useBT709 bool) *ui.Image {
	w, h := p.Width, p.Height
	if w <= 0 || h <= 0 || p.CropLeft < 0 || p.CropTop < 0 || p.YPix < 1 || p.UVPix < 1 || p.YRow < 1 || p.UVRow < 1 {
		return nil
	}
	yLast := (p.CropTop+h-1)*p.YRow + (p.CropLeft+w-1)*p.YPix
	cLast := (p.CropTop+h-1)/2*p.UVRow + (p.CropLeft+w-1)/2*p.UVPix
	if yLast >= len(p.Y) || cLast >= len(p.U) || cLast >= len(p.V) {
		return nil
	}
	k := bt601
	if useBT709 {
		k = bt709
	}
	pix := make([]byte, 4*w*h)
	for row := range h {
		yOff := (p.CropTop+row)*p.YRow + p.CropLeft*p.YPix
		cOff := (p.CropTop + row) / 2 * p.UVRow
		out := pix[4*w*row : 4*w*(row+1)]
		for x := range w {
			c := cOff + (p.CropLeft+x)/2*p.UVPix
			yy := (int(p.Y[yOff+x*p.YPix]) - 16) * k[0]
			u := int(p.U[c]) - 128
			v := int(p.V[c]) - 128
			o := out[4*x : 4*x+4 : 4*x+4]
			o[0] = clamp8((yy + k[1]*v + 512) >> 10)
			o[1] = clamp8((yy + k[2]*u + k[3]*v + 512) >> 10)
			o[2] = clamp8((yy + k[4]*u + 512) >> 10)
			o[3] = 255
		}
	}
	return ui.NewImageFromRGBA(pix, w, h)
}

func clamp8(v int) byte {
	switch {
	case v < 0:
		return 0
	case v > 255:
		return 255
	}
	return byte(v)
}
