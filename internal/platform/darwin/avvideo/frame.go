package avvideo

// bgraToRGBA copies a BGRA frame of w×h pixels, rows of stride bytes, into dst, RGBA with rows of 4w bytes, and makes it
// opaque: the frames of a video are.
func bgraToRGBA(dst, src []byte, w, h, stride int) {
	for y := range h {
		s := src[y*stride : y*stride+w*4]
		d := dst[y*w*4 : (y+1)*w*4]
		for x := 0; x < len(s); x += 4 {
			d[x], d[x+1], d[x+2], d[x+3] = s[x+2], s[x+1], s[x], 0xff
		}
	}
}
