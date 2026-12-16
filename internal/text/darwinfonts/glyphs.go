package darwinfonts

import (
	"os"
	"sync"

	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font"
	ot "github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype/tables"
)

// glyphChecker caches each face's character map and native outline source.
type glyphChecker struct {
	mu    sync.Mutex
	faces map[glyphKey]func() glyphData
	open  func(path, postScriptName string, upem uint16, variations []text.Variation) font.OutlineSource
}

type glyphKey struct {
	path  string
	index int
}

type glyphData struct {
	cmap     font.Cmap
	outlines font.OutlineSource
	name     string
	upem     uint16
	axes     []tables.VariationAxisRecord
}

func newGlyphChecker(open func(path, postScriptName string, upem uint16, variations []text.Variation) font.OutlineSource) *glyphChecker {
	return &glyphChecker{faces: map[glyphKey]func() glyphData{}, open: open}
}

// hasGlyph says whether the face at index of the file has a glyph for r.
func (c *glyphChecker) hasGlyph(path string, index int, r rune) bool {
	has, _ := c.covers(path, index, r)
	return has
}

// covers is hasGlyph that also says whether it could tell: known is false for a file that cannot be read
// or has no face at the index, which text.Collection.Covers then reads itself and reports.
func (c *glyphChecker) covers(path string, index int, r rune) (has, known bool) {
	cmap := c.data(path, index).cmap
	if cmap == nil {
		return false, false
	}
	gid, found := cmap.Lookup(r)
	return found && gid != 0, true
}

func (c *glyphChecker) data(path string, index int) glyphData {
	key := glyphKey{path, index}
	c.mu.Lock()
	load := c.faces[key]
	if load == nil {
		load = sync.OnceValue(func() glyphData { return c.read(path, index) })
		c.faces[key] = load
	}
	c.mu.Unlock()
	return load()
}

// noGlyphs is the cmap of a face that cannot be drawn: it has no glyph for any character.
type noGlyphs struct{}

func (noGlyphs) Lookup(rune) (font.GID, bool) { return 0, false }

func (noGlyphs) Iter() font.CmapIter { return nil }

// read loads the cmap and opens a native source for an HVGL face. A face with no drawable
// glyphs reports an empty cmap so the matcher keeps looking for a font.
func (c *glyphChecker) read(path string, index int) glyphData {
	file, err := os.Open(path)
	if err != nil {
		return glyphData{}
	}
	defer func() { _ = file.Close() }() // the cmap is in memory; a failed close of a read-only file loses nothing
	loaders, err := ot.NewLoaders(file)
	if err != nil || index < 0 || index >= len(loaders) {
		return glyphData{}
	}
	ld := loaders[index]
	regular := font.HasDrawableGlyphTable(ld)
	hvgl := ld.HasTable(ot.MustNewTag("hvgl"))
	native := c.open != nil && hvgl
	if !regular && !native {
		return glyphData{cmap: noGlyphs{}}
	}
	ft, err := font.NewFont(ld)
	if err != nil {
		return glyphData{}
	}
	data := glyphData{cmap: ft.Cmap, upem: ft.Upem()}
	if native {
		// OpenType name ID 6 is the PostScript name. The native outline source
		// must refer to this exact face so its glyph IDs match the shaper's.
		raw, _ := ld.RawTable(ot.MustNewTag("name"))
		names, _, _ := tables.ParseName(raw)
		if name := names.Name(6); name != "" {
			data.name = name
			data.outlines = c.open(path, name, data.upem, nil)
			if raw, err := ld.RawTable(ot.MustNewTag("fvar")); err == nil {
				if fvar, _, err := tables.ParseFvar(raw); err == nil {
					data.axes = fvar.Axis
				}
			}
		}
	}
	if !regular && data.outlines == nil {
		data.cmap = noGlyphs{}
	}
	return data
}

func (c *glyphChecker) outlineSource(path string, index int, variations []text.Variation) font.OutlineSource {
	data := c.data(path, index)
	if data.outlines == nil || len(variations) == 0 || len(data.axes) == 0 {
		return data.outlines
	}
	var settings []text.Variation
	for _, axis := range data.axes {
		tag := axis.Tag.String()
		value := float32(axis.Default)
		for _, v := range variations {
			if v.Tag == tag {
				value = min(max(v.Value, float32(axis.Minimum)), float32(axis.Maximum))
			}
		}
		if value != float32(axis.Default) {
			settings = append(settings, text.Variation{Tag: tag, Value: value})
		}
	}
	if len(settings) == 0 {
		return data.outlines
	}
	return c.open(path, data.name, data.upem, settings)
}
