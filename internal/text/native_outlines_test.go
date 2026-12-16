package text

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/glutter/internal/text/fonttest"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font"
	"github.com/rm4n0s/glutter/material/fonts"
)

func TestNativeOnlyFontNeedsAnOutlineSource(t *testing.T) {
	data := fonttest.Replace(t, fonts.Roboto(), map[string][]byte{"hvgl": {0, 0, 0, 0}})
	count := int(binary.BigEndian.Uint16(data[4:6]))
	for i := range count {
		tag := data[12+16*i : 16+16*i]
		if string(tag) == "glyf" {
			copy(tag, "TEST")
			break
		}
	}
	file := FontFile{Path: filepath.Join(t.TempDir(), "native.ttf")}
	if err := os.WriteFile(file.Path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	t.Run("scan matcher without native outlines", func(t *testing.T) {
		_, err := NewCollection().Face(ctx, file)
		if !routeOf(t, err).HasRoute("Collection.Face.FontLoadFailed") {
			t.Fatalf("wrong error: %+v", err)
		}
	})
	t.Run("default supported but bold unavailable", func(t *testing.T) {
		c := NewCollection(CollectionOpts{Matcher: &nativeTestMatcher{}})
		f, err := c.Face(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		if extents, ok := f.GlyphExtents(1); !ok || extents.Width != 70 {
			t.Fatalf("native extents: %+v, %v", extents, ok)
		}
		if glyph, ok := f.GlyphDataOutline(1); !ok || len(glyph.Segments) != 1 {
			t.Fatalf("native outline: %+v, %v", glyph, ok)
		}
		_, err = c.Face(ctx, file, Variation{Tag: "wght", Value: 700})
		if !routeOf(t, err).HasRoute("Collection.Face.FontLoadFailed") {
			t.Fatalf("wrong error: %+v", err)
		}
	})
}

type nativeTestMatcher struct{ fakeMatcher }

func (*nativeTestMatcher) NativeOutlines(_ FontFile, variations []Variation) font.OutlineSource {
	if len(variations) != 0 {
		return nil
	}
	return nativeTestOutline{}
}

type nativeTestOutline struct{}

func (nativeTestOutline) Outline(font.GID) (font.GlyphOutline, bool) {
	return font.GlyphOutline{Segments: []font.Segment{{}}}, true
}

func (nativeTestOutline) Extents(font.GID) (font.GlyphExtents, bool) {
	return font.GlyphExtents{Width: 70}, true
}
