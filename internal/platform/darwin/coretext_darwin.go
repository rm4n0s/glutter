//go:build darwin

package darwin

import (
	"bytes"
	"os"
	"runtime"
	"sync"
	"unicode/utf16"
	"unsafe"

	"github.com/rm4n0s/glutter/internal/platform/darwin/cf"
	"github.com/rm4n0s/glutter/internal/platform/darwin/dl"
	ot "github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype/tables"
)

// This file is the part of Core Text that the font matcher of macOS needs (SPEC §29.8): the list of the
// font files, the system UI font, and the font that the system chooses for a character that another font
// lacks. Fonts are named by file and by their index in it (a .ttc holds several), the way the text layout
// opens them. Core Text is safe to call from any goroutine.

// FontFile is a font as the matcher needs to know it: the file, the face in it and the family name that
// Core Text gives it.
//
// Flutter: no counterpart
type FontFile struct {
	Path   string
	Index  int
	Family string
}

// kCTFontUIFontSystem is the UI font type of the system font (San Francisco).
const kCTFontUIFontSystem int32 = 2

// kCFURLPOSIXPathStyle is the style of CFURLCopyFileSystemPath that gives a POSIX path.
const kCFURLPOSIXPathStyle int64 = 0

// defaultFontSize is the size of the fonts made for a question about fallback: Core Text's default.
const defaultFontSize = 12.0

type ctFuncs struct {
	availableFontURLs     func() uintptr
	availableCollection   func(options uintptr) uintptr
	matchingDescriptors   func(collection uintptr) uintptr
	createUIFont          func(uiType int32, size float64, language uintptr) uintptr
	createWithName        func(name uintptr, size float64, matrix uintptr) uintptr
	createForString       func(font, str uintptr, rng cf.Range, lang uintptr) uintptr
	copyAttribute         func(font, attribute uintptr) uintptr
	copyPostScriptName    func(font uintptr) uintptr
	copyFamilyName        func(font uintptr) uintptr
	copyTable             func(font uintptr, tag uint32, options uint32) cf.Ref
	dataLength            func(data cf.Ref) int64
	dataBytes             func(data cf.Ref) *byte
	descriptorsFromURL    func(url uintptr) uintptr
	descriptorAttribute   func(desc, attribute uintptr) uintptr
	arrayCount            func(arr uintptr) int64
	arrayAt               func(arr uintptr, i int64) uintptr
	urlPath               func(url uintptr, style int64) uintptr
	urlAttribute, nameKey uintptr
	faceIndices           sync.Map // collectionFace -> int
}

var coreText = sync.OnceValues(func() (*ctFuncs, error) {
	// The fonts of Core Text are made after the UI framework is loaded (see uiFramework).
	if _, err := dl.OpenFramework(uiFramework); err != nil {
		return nil, err
	}
	ct, err := dl.OpenFramework("CoreText")
	if err != nil {
		return nil, err
	}
	cfw, err := dl.OpenFramework("CoreFoundation")
	if err != nil {
		return nil, err
	}
	f := new(ctFuncs)
	type binding struct {
		lib    *dl.Lib
		fptr   any
		symbol string
	}
	bindings := []binding{
		{ct, &f.createUIFont, "CTFontCreateUIFontForLanguage"},
		{ct, &f.createWithName, "CTFontCreateWithName"},
		{ct, &f.createForString, "CTFontCreateForStringWithLanguage"},
		{ct, &f.copyAttribute, "CTFontCopyAttribute"},
		{ct, &f.copyPostScriptName, "CTFontCopyPostScriptName"},
		{ct, &f.copyFamilyName, "CTFontCopyFamilyName"},
		{ct, &f.copyTable, "CTFontCopyTable"},
		{cfw, &f.dataLength, "CFDataGetLength"},
		{cfw, &f.dataBytes, "CFDataGetBytePtr"},
		{ct, &f.descriptorsFromURL, "CTFontManagerCreateFontDescriptorsFromURL"},
		{ct, &f.descriptorAttribute, "CTFontDescriptorCopyAttribute"},
		{cfw, &f.arrayCount, "CFArrayGetCount"},
		{cfw, &f.arrayAt, "CFArrayGetValueAtIndex"},
		{cfw, &f.urlPath, "CFURLCopyFileSystemPath"},
	}
	if runtime.GOOS == "ios" {
		// The font-URL enumeration entry point is macOS-only. On iOS the
		// available-font collection gives descriptors with their file URLs.
		bindings = append(bindings,
			binding{ct, &f.availableCollection, "CTFontCollectionCreateFromAvailableFonts"},
			binding{ct, &f.matchingDescriptors, "CTFontCollectionCreateMatchingFontDescriptors"})
	} else {
		bindings = append(bindings, binding{ct, &f.availableFontURLs, "CTFontManagerCopyAvailableFontURLs"})
	}
	for _, b := range bindings {
		if err := b.lib.Bind(b.fptr, b.symbol); err != nil {
			return nil, err
		}
	}
	for _, c := range []struct {
		dst    *uintptr
		symbol string
	}{{&f.urlAttribute, "kCTFontURLAttribute"}, {&f.nameKey, "kCTFontNameAttribute"}} {
		addr, err := ct.Symbol(c.symbol)
		if err != nil {
			return nil, err
		}
		*c.dst = *(*uintptr)(dl.Pointer(addr)) // the CFString that the exported variable holds
	}
	return f, nil
})

// CoreText is the Core Text of the process.
//
// Flutter: no counterpart
type CoreText struct{ f *ctFuncs }

// OpenCoreText loads Core Text. It fails with MacOSFrameworkMissing or SymbolMissing when the system lacks
// it or one of its functions.
//
// Flutter: no counterpart
func OpenCoreText() (*CoreText, error) {
	f, err := coreText()
	if err != nil {
		return nil, err
	}
	return &CoreText{f: f}, nil
}

// FontFiles returns the installed or activated font files in Core Text's order without duplicates.
//
// Flutter: no counterpart
func (c *CoreText) FontFiles() []string {
	var arr uintptr
	if runtime.GOOS == "ios" {
		collection := c.f.availableCollection(0)
		if collection == 0 {
			return nil
		}
		defer cf.Release(cf.Ref(collection))
		arr = c.f.matchingDescriptors(collection)
	} else {
		arr = c.f.availableFontURLs()
	}
	if arr == 0 {
		return nil
	}
	defer cf.Release(cf.Ref(arr))
	n := c.f.arrayCount(arr)
	files := make([]string, 0, n)
	seen := make(map[string]bool, n)
	for i := range n {
		entry := c.f.arrayAt(arr, i)
		var path string
		if runtime.GOOS == "ios" {
			url := c.f.descriptorAttribute(entry, c.f.urlAttribute)
			if url != 0 {
				path = c.pathOf(url)
				cf.Release(cf.Ref(url))
			}
		} else {
			path = c.pathOf(entry)
		}
		if path != "" && !seen[path] {
			seen[path] = true
			files = append(files, path)
		}
	}
	return files
}

// SystemUIFont returns the system UI font (San Francisco), made for the language (a BCP 47 tag, "" for the
// default), as a file and a face. It is false when Core Text gives none or the font has no file.
//
// Flutter: no counterpart
func (c *CoreText) SystemUIFont(lang string) (FontFile, bool) {
	font := c.uiFont(lang)
	if font == 0 {
		return FontFile{}, false
	}
	defer cf.Release(cf.Ref(font))
	return c.fileOf(font)
}

// Fallback returns the font that Core Text chooses to show the character r where the font of the family
// lacks it (CTFontCreateForStringWithLanguage): the family is a name that CTFontCreateWithName knows, or "" for the
// system UI font, which is made for the language when it is not "". The result may be the font of the
// family itself, or the LastResort font, which the caller decides about. It is false when Core Text gives no
// font with a file.
//
// Flutter: no counterpart
func (c *CoreText) Fallback(family string, r rune, lang string) (FontFile, bool) {
	var base uintptr
	if family == "" {
		base = c.uiFont(lang)
	} else {
		name := cf.NewString(family)
		base = c.f.createWithName(uintptr(name), defaultFontSize, 0)
		cf.Release(name)
	}
	if base == 0 {
		return FontFile{}, false
	}
	defer cf.Release(cf.Ref(base))
	str := cf.NewString(string(r))
	if str == 0 {
		return FontFile{}, false
	}
	defer cf.Release(str)
	units := int64(len(utf16.Encode([]rune{r})))
	var language cf.Ref
	if lang != "" {
		language = cf.NewString(lang)
		defer cf.Release(language)
	}
	font := c.f.createForString(base, uintptr(str), cf.Range{Location: 0, Length: units}, uintptr(language))
	if font == 0 {
		return FontFile{}, false
	}
	defer cf.Release(cf.Ref(font))
	return c.fileOf(font)
}

// uiFont makes the system UI font for the language (+1: release it); 0 when Core Text gives none.
func (c *CoreText) uiFont(lang string) uintptr {
	var language cf.Ref
	if lang != "" {
		language = cf.NewString(lang)
		defer cf.Release(language)
	}
	return c.f.createUIFont(kCTFontUIFontSystem, 0, uintptr(language))
}

// fileOf is the file, the face and the family of a Core Text font.
func (c *CoreText) fileOf(font uintptr) (FontFile, bool) {
	url := c.f.copyAttribute(font, c.f.urlAttribute)
	if url == 0 {
		return FontFile{}, false
	}
	defer cf.Release(cf.Ref(url))
	path := c.pathOf(url)
	if path == "" {
		return FontFile{}, false
	}
	family := c.f.copyFamilyName(font)
	ps := c.f.copyPostScriptName(font)
	defer cf.Release(cf.Ref(family))
	defer cf.Release(cf.Ref(ps))
	index := c.faceIndex(font, path, cf.String(cf.Ref(ps)))
	if index < 0 {
		return FontFile{}, false
	}
	return FontFile{Path: path, Index: index, Family: cf.String(cf.Ref(family))}, true
}

type collectionFace struct {
	path, postScript string
}

// faceIndex maps a Core Text font to its raw OpenType face. A variable face may
// have several named Core Text descriptors, each with a different PostScript name.
func (c *CoreText) faceIndex(font uintptr, path, postScript string) int {
	key := collectionFace{path, postScript}
	if known, ok := c.f.faceIndices.Load(key); ok {
		return known.(int)
	}
	index := c.readFaceIndex(font, path, postScript)
	if index >= 0 {
		c.f.faceIndices.Store(key, index)
	}
	return index
}

func (c *CoreText) readFaceIndex(font uintptr, path, postScript string) int {
	f, err := os.Open(path)
	if err != nil {
		return -1
	}
	defer func() { _ = f.Close() }()
	loaders, err := ot.NewLoaders(f)
	if err != nil {
		return -1
	}
	if len(loaders) == 1 {
		return 0
	}
	tag := ot.MustNewTag("name")
	data := c.f.copyTable(font, uint32(tag), 0)
	var target []byte
	if data != 0 {
		defer cf.Release(data)
		target = unsafe.Slice(c.f.dataBytes(data), int(c.f.dataLength(data)))
	}
	match := -1
	ambiguous := false
	for i, ld := range loaders {
		raw, err := ld.RawTable(tag)
		if err != nil {
			continue
		}
		if len(target) != 0 && bytes.Equal(raw, target) {
			ambiguous = match >= 0
			match = i
		}
		names, _, err := tables.ParseName(raw)
		if err == nil && postScript != "" && names.Name(6) == postScript {
			return i
		}
	}
	if ambiguous {
		return -1
	}
	return match
}

// pathOf is the POSIX path of a CFURL, "" when it has none.
func (c *CoreText) pathOf(url uintptr) string {
	s := c.f.urlPath(url, kCFURLPOSIXPathStyle)
	if s == 0 {
		return ""
	}
	defer cf.Release(cf.Ref(s))
	return cf.String(cf.Ref(s))
}
