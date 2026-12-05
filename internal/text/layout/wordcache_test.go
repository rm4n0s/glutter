package layout

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/internal/text/fonttest"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
	"golang.org/x/image/font/gofont/goregular"
)

// The tests of the cache of shaped words (step 72.2, SPEC §10 "Shaped word cache").

// wordStyles are the styles of the comparison: sizes, spacing and features on and off.
func wordStyles(family string) []ui.TextStyleOpts {
	return []ui.TextStyleOpts{
		{FontFamily: family, FontSize: ui.Ptr(14.0)},
		{FontFamily: family, FontSize: ui.Ptr(20.0), FontWeight: ui.FontWeightW700},
		{FontFamily: family, FontSize: ui.Ptr(12.0), FontStyle: ui.FontStyleItalic},
		{FontFamily: family, FontSize: ui.Ptr(16.0), LetterSpacing: ui.Ptr(1.5)},
		{FontFamily: family, FontSize: ui.Ptr(16.0), WordSpacing: ui.Ptr(4.0)},
		{FontFamily: family, FontSize: ui.Ptr(16.0), LetterSpacing: ui.Ptr(-0.5), WordSpacing: ui.Ptr(2.0)},
		{FontFamily: family, FontSize: ui.Ptr(15.0), FontFeatures: []ui.FontFeature{ui.NewFontFeature("liga", 0)}},
		{FontFamily: family, FontSize: ui.Ptr(15.0), FontFeatures: []ui.FontFeature{ui.NewFontFeature("kern", 0)}},
		{FontFamily: family, FontSize: ui.Ptr(15.0), FontFeatures: []ui.FontFeature{ui.NewFontFeature("smcp", 1), ui.NewFontFeature("onum", 1)}},
		{FontFamily: family, FontSize: ui.Ptr(15.0), FontFeatures: []ui.FontFeature{ui.NewFontFeature("tnum", 1), ui.NewFontFeature("calt", 0)}},
	}
}

// wordTexts are the texts of the table: spaces where words meet the pairs that Roboto kerns with
// the space (T, V, W, Y, A, quotes), at both ends, doubled, beside digits and punctuation, and
// texts that are not cut (tabs, marks, other scripts).
var wordTexts = []string{
	"r12 c5 3471",
	"To Tom, Vy Wo Ya Av \"T\" 'Y'",
	" T",
	"T ",
	"  Two  spaces  ",
	"a  b   c    d",
	"fi ffl ffi fl office",
	"12 345 6.78 -9 +10 1/2 3½ €5 $6",
	"Ты видишь αβγ ΑΒΓ Ελλάδα",
	"Mixed Latin and Кириллица and Ελληνικά",
	"tab\there and there",
	"é combining mark after a space ́",
	"line\nbreak and more",
	"שלום world",
	"“Quotes” — dashes – and … ellipsis • bullets",
	"averylongwordthatisdefinitelylongerthanthirtytworunes and short",
	"",
	" ",
	"   ",
}

// wordPieces are what the random texts are made of.
var wordPieces = []string{
	"T", "To", "V", "W", "Y", "A", "AV", "r12", "c5", "3471", "0", "9", "fi", "ffl", "office", "Wave", "Type", "\"", "'", ",", ".", "-",
	"(", ")", "€", "½", "é", "Ты", "αβγ", "Ελλάδα", "x", "y", "LY", "P.", "1/2",
}

// wordSeparators are what is put between them: mostly spaces, sometimes two, sometimes none, a tab.
var wordSeparators = []string{" ", " ", " ", " ", "  ", "   ", "", "\t"}

func randomWordText(rng *rand.Rand) string {
	var sb strings.Builder
	if rng.Intn(6) == 0 {
		sb.WriteString(" ")
	}
	for n := rng.Intn(12); n >= 0; n-- {
		sb.WriteString(wordPieces[rng.Intn(len(wordPieces))])
		if n > 0 {
			sb.WriteString(wordSeparators[rng.Intn(len(wordSeparators))])
		}
	}
	if rng.Intn(6) == 0 {
		sb.WriteString(" ")
	}
	return sb.String()
}

// fontCase is a set of fonts that the comparison runs over.
type fontCase struct {
	name   string
	engine func(t *testing.T) *Engine
	family string
	// words says whether the word path must have been taken: false for the fonts whose rules the
	// test does not know.
	words bool
}

func wordFontCases() []fontCase {
	loaded := func(family string, data func(t *testing.T) []byte) func(t *testing.T) *Engine {
		return func(t *testing.T) *Engine {
			e := bundledEngine(t)
			if err := e.LoadFontFromList(data(t), family); err != nil {
				t.Fatal(err)
			}
			return e
		}
	}
	return []fontCase{
		{"Roboto", bundledEngine, fonts.RobotoFamily, true},
		{"Go Mono", func(t *testing.T) *Engine { return codeEngine(t) }, "Go Mono", true},
		{"Go", loaded("Go", func(*testing.T) []byte { return goregular.TTF }), "Go", false},
		{"Roboto with another cmap", loaded("Shuffled", func(t *testing.T) []byte {
			return fonttest.WithCmap(t, fonts.Roboto(), append(fonttest.Range(' ', 95), fonttest.Range(0x391, 40)...))
		}), "Shuffled", false},
		{"the system's sans-serif", func(t *testing.T) *Engine { return NewEngine(context.Background(), text.NewCollection()) }, "sans-serif", false},
		{"the system's serif", func(t *testing.T) *Engine { return NewEngine(context.Background(), text.NewCollection()) }, "serif", false},
		{"the system's monospace", func(t *testing.T) *Engine { return NewEngine(context.Background(), text.NewCollection()) }, "monospace", false},
	}
}

// TestShapedWordsAreTheShapedRuns lays out texts with the cache of words and with the cache off
// (every run shaped whole, as before the step), and compares every glyph of every run: its id,
// cluster, advance and offsets.
func TestShapedWordsAreTheShapedRuns(t *testing.T) {
	rng := rand.New(rand.NewSource(72))
	random := make([]string, 2000)
	for i := range random {
		random[i] = randomWordText(rng)
	}
	for _, fc := range wordFontCases() {
		t.Run(fc.name, func(t *testing.T) {
			e := fc.engine(t)
			styles := wordStyles(fc.family)
			check := func(what, s string, si int) {
				t.Helper()
				st := ui.NewTextStyle(styles[si])
				e.shapes.off = false
				words := runsOf(build(e, s, st, nil).(*paragraph))
				e.shapes.off = true
				whole := runsOf(build(e, s, st, nil).(*paragraph))
				e.shapes.off = false
				if !reflect.DeepEqual(words, whole) {
					t.Fatalf("%s %q in style %d: the runs differ\nwords: %+v\nwhole: %+v", what, s, si, words, whole)
				}
			}
			for _, s := range wordTexts {
				for si := range styles {
					check("text", s, si)
				}
			}
			for i, s := range random {
				check(fmt.Sprintf("random text %d", i), s, i%len(styles))
			}
			if fc.words && e.shapes.pieces == 0 {
				t.Errorf("no run of %s was shaped a word at a time", fc.name)
			}
		})
	}
}

// kernTable is a 'kern' table of format 0 with the pairs (left, right, value).
func kernTable(pairs [][3]int) []byte {
	b := binary.BigEndian.AppendUint16(nil, 0) // version
	b = binary.BigEndian.AppendUint16(b, 1)    // one subtable
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, uint16(14+6*len(pairs)))
	b = binary.BigEndian.AppendUint16(b, 0x0001) // horizontal, format 0
	b = binary.BigEndian.AppendUint16(b, uint16(len(pairs)))
	b = binary.BigEndian.AppendUint16(b, 6)
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, uint16(6*len(pairs)-6))
	for _, p := range pairs {
		b = binary.BigEndian.AppendUint16(b, uint16(p[0]))
		b = binary.BigEndian.AppendUint16(b, uint16(p[1]))
		b = binary.BigEndian.AppendUint16(b, uint16(int16(p[2])))
	}
	return b
}

// kerxTable is a 'kerx' table of format 0 with the pairs (left, right, value): AAT, which the check
// does not read.
func kerxTable(pairs [][3]int) []byte {
	b := binary.BigEndian.AppendUint16(nil, 2) // version
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint32(b, 1) // one subtable
	b = binary.BigEndian.AppendUint32(b, uint32(12+16+6*len(pairs)))
	b = binary.BigEndian.AppendUint32(b, 0) // horizontal, format 0
	b = binary.BigEndian.AppendUint32(b, 0) // tuple count
	b = binary.BigEndian.AppendUint32(b, uint32(len(pairs)))
	b = binary.BigEndian.AppendUint32(b, 6)
	b = binary.BigEndian.AppendUint32(b, 0)
	b = binary.BigEndian.AppendUint32(b, uint32(6*len(pairs)-6))
	for _, p := range pairs {
		b = binary.BigEndian.AppendUint16(b, uint16(p[0]))
		b = binary.BigEndian.AppendUint16(b, uint16(p[1]))
		b = binary.BigEndian.AppendUint16(b, uint16(int16(p[2])))
	}
	return b
}

// TestAFaceWithSpaceRulesIsShapedByRun finds the rules of test fonts: Roboto's pair kerning with the
// space can be cut around, a kerning pair with the space in a 'kern' table cannot (HarfBuzz splits it
// over both glyphs), and a font with a table the check does not read counts as having rules. A face
// with rules is shaped a run at a time; one without is shaped a piece at a time.
func TestAFaceWithSpaceRulesIsShapedByRun(t *testing.T) {
	base := bundledEngine(t)
	roboto := base.fontsFor([]string{fonts.RobotoFamily}, ui.FontWeightW400, false, ui.Locale{}, nil).ResolveFace('a')
	sp, _ := roboto.NominalGlyph(' ')
	a, _ := roboto.NominalGlyph('A')
	tests := []struct {
		name  string
		font  []byte // nil: Roboto as bundled
		rules bool
	}{
		{"Roboto, whose pair kerning involves the space", nil, false},
		{"Go Mono, which has no layout tables", nil, false},
		{"a kern pair: the space, then A", fonttest.Replace(t, fonts.Roboto(), map[string][]byte{"kern": kernTable([][3]int{{int(sp), int(a), -50}})}), true},
		{"a kern pair: A, then the space", fonttest.Replace(t, fonts.Roboto(), map[string][]byte{"kern": kernTable([][3]int{{int(a), int(sp), -50}})}), true},
		{"a kern table without the space", fonttest.Replace(t, fonts.Roboto(), map[string][]byte{"kern": kernTable([][3]int{{int(a), int(a), -50}})}), false},
		{"a kerx table, which the check does not read", fonttest.Replace(t, fonts.Roboto(), map[string][]byte{"kerx": kerxTable([][3]int{{int(a), int(a), -50}})}), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, family := bundledEngine(t), "Test"
			switch {
			case tt.font != nil:
				if err := e.LoadFontFromList(tt.font, family); err != nil {
					t.Fatal(err)
				}
			case strings.HasPrefix(tt.name, "Go Mono"):
				e, family = codeEngine(t), "Go Mono"
			default:
				family = fonts.RobotoFamily
			}
			face := e.fontsFor([]string{family}, ui.FontWeightW400, false, ui.Locale{}, nil).ResolveFace('a')
			if got := e.shapes.info(face).spaceRules; got != tt.rules {
				t.Fatalf("space rules = %v, want %v", got, tt.rules)
			}
			shaped := e.shapes.shaped
			build(e, "Av ab ac", ui.NewTextStyle(ui.TextStyleOpts{FontFamily: family, FontSize: ui.Ptr(14.0)}), nil)
			want := 3 // three pieces
			if tt.rules {
				want = 1 // the run
			}
			if got := e.shapes.shaped - shaped; got != want {
				t.Errorf("%d shapings for the text, want %d", got, want)
			}
		})
	}
}

// TestAChangingTableHitsTheWordCache lays out the 480 texts of the benchmark's scene of changing
// texts (benchmarks/ui, "cells") for 100 frames: after the first frame, fewer than 1 piece in 10 is
// shaped, the others are found in the cache.
func TestAChangingTableHitsTheWordCache(t *testing.T) {
	e := bundledEngine(t)
	st := roboto(14)
	frame := func(n int) {
		for r := 0; r < 40; r++ {
			for c := 0; c < 12; c++ {
				build(e, fmt.Sprintf("r%d c%d %d", r, c, (n*(c+1)+r)%10000), st, nil)
			}
		}
	}
	frame(0)
	shaped, hits := e.shapes.shaped, e.shapes.hits
	for n := 1; n < 100; n++ {
		frame(n)
	}
	s, h := e.shapes.shaped-shaped, e.shapes.hits-hits
	if s+h == 0 {
		t.Fatal("nothing was looked up")
	}
	if share := float64(s) / float64(s+h); share >= 0.1 {
		t.Errorf("%d of %d pieces were shaped (%.1f%%), want fewer than 1 in 10", s, s+h, 100*share)
	}
	t.Logf("%d of %d pieces were shaped (%.2f%%)", s, s+h, 100*float64(s)/float64(s+h))
}
