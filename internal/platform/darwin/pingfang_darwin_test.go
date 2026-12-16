//go:build darwin

package darwin

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/internal/text/darwinfonts"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype/tables"
)

func TestPingFangFallbackHasDrawableGlyphs(t *testing.T) {
	ctx := context.Background()
	opts, err := FontOptions(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := darwinfonts.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	fonts := text.NewCollection(text.CollectionOpts{Matcher: m})
	for _, tc := range []struct {
		locale, region string
		rune           rune
	}{
		{"zh-Hans", "SC", '汉'},
		{"zh-Hant-TW", "TC", '漢'},
		{"zh-Hant-HK", "HK", '漢'},
		{"zh-Hant-MO", "MO", '澳'},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			file, ok, err := fonts.Fallback(ctx, "", 400, false, tc.locale, tc.rune)
			if err != nil || !ok {
				t.Fatalf("find system fallback: %+v, %v", file, err)
			}
			if !strings.Contains(file.Family, "PingFang") || !strings.HasSuffix(file.Family, " "+tc.region) {
				t.Fatalf("fallback family %q for %U", file.Family, tc.rune)
			}
			candidates, err := fonts.Match(ctx, "sans-serif", 400, false, tc.locale)
			if err != nil {
				t.Fatal(err)
			}
			var first text.FontFile
			for _, candidate := range candidates {
				covers, err := fonts.Covers(ctx, candidate, tc.rune)
				if err != nil {
					t.Fatal(err)
				}
				if covers {
					first = candidate
					break
				}
			}
			if !strings.Contains(first.Family, "PingFang") || !strings.HasSuffix(first.Family, " "+tc.region) {
				t.Errorf("the first generic candidate for %U is %q", tc.rune, first.Family)
			}
			face, err := fonts.Face(ctx, file)
			if err != nil {
				t.Fatal(err)
			}
			if got := face.Describe().Family; got != file.Family {
				t.Errorf("parsed collection face is %q, want %q", got, file.Family)
			}
			gid, ok := face.NominalGlyph(tc.rune)
			if !ok || gid == 0 {
				t.Fatalf("%s has no glyph for %U", file.Family, tc.rune)
			}
			extents, hasExtents := face.GlyphExtents(gid)
			outline, hasOutline := face.GlyphDataOutline(tables.GlyphID(gid))
			advance := face.HorizontalAdvance(gid)
			if !hasExtents || extents.Width <= 0 || extents.Height >= 0 || !hasOutline || len(outline.Segments) < 10 || advance <= 0 {
				t.Fatalf("%s glyph %d: %v extents %+v, %v outline (%d segments), advance %v", file.Family, gid,
					hasExtents, extents, hasOutline, len(outline.Segments), advance)
			}
			t.Logf("%s, glyph %d, native table %t, %d segments, advance %v", file.Family, gid, face.HasHVGL(), len(outline.Segments), advance)
			if face.HasHVGL() {
				checkPingFangWeight(t, fonts, file, gid)
			}
		})
	}
}

func checkPingFangWeight(t *testing.T, fonts *text.Collection, file text.FontFile, gid font.GID) {
	t.Helper()
	var weights [2]font.GlyphOutline
	for i, weight := range []float32{400, 700} {
		face, err := fonts.Face(context.Background(), file, text.Variation{Tag: "wght", Value: weight})
		if err != nil {
			t.Fatal(err)
		}
		outline, ok := face.GlyphDataOutline(tables.GlyphID(gid))
		if !ok || len(outline.Segments) < 10 {
			t.Fatalf("no native outline at weight %v", weight)
		}
		weights[i] = outline
	}
	if reflect.DeepEqual(weights[0], weights[1]) {
		t.Error("regular and bold use the same PingFang outline")
	}
}
