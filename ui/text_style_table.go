package ui

import (
	"hash/maphash"
	"math"
)

// maxTableStyles is the most styles a TextStyleTable holds; past it, it starts again empty, so that
// an app whose styles keep changing (an animated color) does not grow it for ever. The styles it
// gave out stay valid.
const maxTableStyles = 4096

// TextStyleTable keeps one copy of each resolved text style, so that the paragraphs of one style
// share it instead of keeping one each (step 72.6: 2,000 short texts of one style kept 2,000
// copies of 300 bytes). The styles it gives out must not be changed. It is not safe for concurrent
// use: it belongs to a text engine, which is used on one goroutine.
//
// Flutter: no counterpart
type TextStyleTable struct {
	seed   maphash.Seed
	styles map[uint64][]*ResolvedTextStyle
	n      int
}

// TextStyleTabler is a ParagraphFactory with a TextStyleTable: a ParagraphBuilder of it keeps the
// styles that it resolves in the table.
//
// Flutter: no counterpart
type TextStyleTabler interface {
	TextStyles() *TextStyleTable
}

// NewTextStyleTable returns an empty table.
//
// Flutter: no counterpart
func NewTextStyleTable() *TextStyleTable {
	return &TextStyleTable{seed: maphash.MakeSeed(), styles: map[uint64][]*ResolvedTextStyle{}}
}

// Intern returns the table's copy of the style, which it makes when it has none.
//
// Flutter: no counterpart
func (t *TextStyleTable) Intern(s *ResolvedTextStyle) *ResolvedTextStyle {
	h := t.hash(s)
	for _, c := range t.styles[h] {
		if c == s || sameStyle(c, s) {
			return c
		}
	}
	if t.n >= maxTableStyles {
		clear(t.styles)
		t.n = 0
	}
	c := new(ResolvedTextStyle)
	*c = *s
	t.styles[h] = append(t.styles[h], c)
	t.n++
	return c
}

// hash hashes the fields of the style that tell most styles apart; sameStyle compares all of them.
// Two styles that sameStyle finds equal but whose numbers differ in their bits (0 and -0) hash
// apart, and the table keeps both: a copy too many, not a wrong style.
func (t *TextStyleTable) hash(s *ResolvedTextStyle) uint64 {
	var h maphash.Hash
	h.SetSeed(t.seed)
	var b [8]byte
	put := func(v uint64) {
		for i := range b {
			b[i] = byte(v >> (8 * i))
		}
		_, _ = h.Write(b[:]) // a maphash.Hash never fails
	}
	put(uint64(math.Float32bits(s.Color.A))<<32 | uint64(math.Float32bits(s.Color.R)))
	put(uint64(math.Float32bits(s.Color.G))<<32 | uint64(math.Float32bits(s.Color.B)))
	put(math.Float64bits(s.FontSize))
	put(uint64(s.FontWeight)<<16 | uint64(s.FontStyle)<<8 | uint64(s.Decoration))
	put(math.Float64bits(s.Height))
	put(math.Float64bits(s.LetterSpacing))
	for _, f := range s.FontFamilies {
		_, _ = h.WriteString(f)
		_ = h.WriteByte(0)
	}
	_, _ = h.WriteString(s.Locale.LanguageCode)
	return h.Sum64()
}
