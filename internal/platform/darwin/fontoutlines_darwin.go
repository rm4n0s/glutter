//go:build darwin

package darwin

import (
	"bytes"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"github.com/rm4n0s/glutter/internal/platform/darwin/cf"
	"github.com/rm4n0s/glutter/internal/platform/darwin/dl"
	"github.com/rm4n0s/glutter/internal/platform/darwin/objcx"
	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font"
	ot "github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype"
)

type outlineFuncs struct {
	createURL         func(allocator, path uintptr, style int64, isDirectory bool) uintptr
	createFont        func(descriptor uintptr, size float64, matrix uintptr) uintptr
	copyWithVariation func(descriptor, identifier cf.Ref, value float64) cf.Ref
	unitsPerEm        func(font uintptr) uint32
	createPath        func(font uintptr, glyph uint16, matrix uintptr) uintptr
	bounds            func(font uintptr, orientation uint32, glyph *uint16, bounds *CGRect, count int64) CGRect
	applyPath         func(path uintptr, context objcx.Handle, callback uintptr)
	callback          uintptr
}

var nativeOutlineFuncs = sync.OnceValues(func() (*outlineFuncs, error) {
	ct, err := dl.OpenFramework("CoreText")
	if err != nil {
		return nil, err
	}
	cg, err := dl.OpenFramework("CoreGraphics")
	if err != nil {
		return nil, err
	}
	cfw, err := dl.OpenFramework("CoreFoundation")
	if err != nil {
		return nil, err
	}
	f := new(outlineFuncs)
	for _, b := range []struct {
		lib    *dl.Lib
		ptr    any
		symbol string
	}{
		{cfw, &f.createURL, "CFURLCreateWithFileSystemPath"},
		{ct, &f.createFont, "CTFontCreateWithFontDescriptor"},
		{ct, &f.copyWithVariation, "CTFontDescriptorCreateCopyWithVariation"},
		{ct, &f.unitsPerEm, "CTFontGetUnitsPerEm"},
		{ct, &f.createPath, "CTFontCreatePathForGlyph"},
		{ct, &f.bounds, "CTFontGetBoundingRectsForGlyphs"},
		{cg, &f.applyPath, "CGPathApply"},
	} {
		if err := b.lib.Bind(b.ptr, b.symbol); err != nil {
			return nil, err
		}
	}
	f.callback = dl.Callback(appendPathElement)
	return f, nil
})

// openOutlines uses the PostScript name in the exact font file so the glyph IDs
// agree with the OpenType face. Setting the size to units per em gives paths and
// bounds in design units, which the renderer scales in the same way as other fonts.
func (c *CoreText) openOutlines(path, postScriptName string, upem uint16, variations []text.Variation) font.OutlineSource {
	f, err := nativeOutlineFuncs()
	if err != nil || upem == 0 {
		return nil
	}
	name := cf.NewString(path)
	url := f.createURL(0, uintptr(name), kCFURLPOSIXPathStyle, false)
	cf.Release(name)
	if url == 0 {
		return nil
	}
	defer cf.Release(cf.Ref(url))
	descs := c.f.descriptorsFromURL(url)
	if descs == 0 {
		return nil
	}
	defer cf.Release(cf.Ref(descs))
	for i := range c.f.arrayCount(descs) {
		desc := c.f.arrayAt(descs, i)
		name := cf.Ref(c.f.descriptorAttribute(desc, c.f.nameKey))
		match := cf.String(name) == postScriptName
		cf.Release(name)
		if !match {
			continue
		}
		ref := f.createFont(desc, float64(upem), 0)
		if ref == 0 {
			return nil
		}
		name = cf.Ref(c.f.copyPostScriptName(ref))
		match = cf.String(name) == postScriptName
		cf.Release(name)
		actualURL := cf.Ref(c.f.copyAttribute(ref, c.f.urlAttribute))
		sameFile := actualURL != 0 && c.pathOf(uintptr(actualURL)) == path
		cf.Release(actualURL)
		if !match || !sameFile || f.unitsPerEm(ref) != uint32(upem) {
			cf.Release(cf.Ref(ref))
			return nil
		}
		if len(variations) > 0 {
			varied := f.variedFont(cf.Ref(desc), float64(upem), variations)
			sameFace := varied != 0 && f.unitsPerEm(varied) == uint32(upem) && c.sameNameTable(ref, varied)
			cf.Release(cf.Ref(ref))
			if !sameFace {
				cf.Release(cf.Ref(varied))
				return nil
			}
			ref = varied
		}
		out := &nativeFont{funcs: f, ref: ref}
		runtime.AddCleanup(out, cf.Release, cf.Ref(ref))
		return out
	}
	return nil
}

func (f *outlineFuncs) variedFont(desc cf.Ref, size float64, variations []text.Variation) uintptr {
	current := cf.Retain(desc)
	for _, v := range variations {
		tag := ot.NewTag(v.Tag[0], v.Tag[1], v.Tag[2], v.Tag[3])
		identifier := cf.NewNumber(int64(tag))
		next := f.copyWithVariation(current, identifier, float64(v.Value))
		cf.Release(identifier)
		cf.Release(current)
		if next == 0 {
			return 0
		}
		current = next
	}
	defer cf.Release(current)
	return f.createFont(uintptr(current), size, 0)
}

func (c *CoreText) sameNameTable(first, second uintptr) bool {
	tag := uint32(ot.MustNewTag("name"))
	a, b := c.f.copyTable(first, tag, 0), c.f.copyTable(second, tag, 0)
	defer cf.Release(a)
	defer cf.Release(b)
	if a == 0 || b == 0 {
		return false
	}
	return bytes.Equal(unsafe.Slice(c.f.dataBytes(a), int(c.f.dataLength(a))), unsafe.Slice(c.f.dataBytes(b), int(c.f.dataLength(b))))
}

type nativeFont struct {
	funcs *outlineFuncs
	ref   uintptr
}

func (f *nativeFont) Outline(gid font.GID) (font.GlyphOutline, bool) {
	if gid > math.MaxUint16 {
		return font.GlyphOutline{}, false
	}
	path := f.funcs.createPath(f.ref, uint16(gid), 0)
	runtime.KeepAlive(f)
	if path == 0 {
		return font.GlyphOutline{}, false
	}
	defer cf.Release(cf.Ref(path))
	var result font.GlyphOutline
	handle := objcx.NewHandle(&result)
	defer objcx.DropHandle(handle)
	f.funcs.applyPath(path, handle, f.funcs.callback)
	return result, true
}

func (f *nativeFont) Extents(gid font.GID) (font.GlyphExtents, bool) {
	if gid > math.MaxUint16 {
		return font.GlyphExtents{}, false
	}
	glyph := uint16(gid)
	b := f.funcs.bounds(f.ref, 0, &glyph, nil, 1)
	runtime.KeepAlive(f)
	if math.IsInf(b.Origin.X, 0) || math.IsInf(b.Origin.Y, 0) {
		return font.GlyphExtents{}, false
	}
	return font.GlyphExtents{XBearing: float32(b.Origin.X), YBearing: float32(b.Origin.Y + b.Size.Height),
		Width: float32(b.Size.Width), Height: -float32(b.Size.Height)}, true
}

func appendPathElement(handle objcx.Handle, element *cgPathElement) {
	outline, ok := objcx.LookupAs[*font.GlyphOutline](handle)
	if !ok {
		return
	}
	var segment font.Segment
	count := 1
	switch element.Type {
	case cgPathMoveTo:
		segment.Op = ot.SegmentOpMoveTo
	case cgPathLineTo:
		segment.Op = ot.SegmentOpLineTo
	case cgPathQuadTo:
		segment.Op, count = ot.SegmentOpQuadTo, 2
	case cgPathCurveTo:
		segment.Op, count = ot.SegmentOpCubeTo, 3
	default:
		// The renderer closes each outline contour before the next move and at the end.
		return
	}
	for i, point := range unsafe.Slice(element.Points, count) {
		segment.Args[i] = font.SegmentPoint{X: float32(point.X), Y: float32(point.Y)}
	}
	outline.Segments = append(outline.Segments, segment)
}
