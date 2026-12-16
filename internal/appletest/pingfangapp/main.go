//go:build darwin

// Command pingfangapp exercises the system Chinese fonts through the native framework entry point.
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype/tables"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

func main() {
	ctx := context.Background()
	fonts := text.NewCollection(text.CollectionOpts{Matcher: engine.SystemFontMatcher(ctx, nil)})
	var rows []widgets.Widget
	for _, sample := range []struct {
		locale       ui.Locale
		text, region string
		ink          uint32
		weight       ui.FontWeight
	}{
		{ui.Locale{LanguageCode: "zh", ScriptCode: "Hans"}, "汉字排版", "SC", 0xFFB00000, ui.FontWeightW400},
		{ui.Locale{LanguageCode: "zh", ScriptCode: "Hant", CountryCode: "TW"}, "繁體中文", "TC", 0xFF008000, ui.FontWeightW700},
		{ui.Locale{LanguageCode: "zh", ScriptCode: "Hant", CountryCode: "HK"}, "香港字形", "HK", 0xFF0030C0, ui.FontWeightW400},
	} {
		faces, err := fonts.Match(ctx, "sans-serif", int(sample.weight), false, sample.locale.LanguageTag())
		if err != nil {
			log.Fatal(err)
		}
		for _, character := range sample.text {
			verify(ctx, fonts, faces, character, sample.locale.LanguageTag(), sample.region, sample.weight)
		}
		style := painting.NewTextStyle(painting.TextStyleOpts{Inherit: m.Some(false), FontFamily: "sans-serif",
			FontWeight: sample.weight, FontSize: m.Some(36.0), Color: m.Some(ui.NewColor(sample.ink)), Locale: m.Some(sample.locale)})
		rows = append(rows, m.NewText(sample.text, m.TextOpts{Style: style}))
	}
	body := widgets.NewBuilder(func(bc widgets.BuildContext) widgets.Widget {
		fmt.Printf("pingfang pixel ratio=%g\n", widgets.ViewOf(bc).DevicePixelRatio())
		return m.NewCenter(m.NewColumn(rows, widgets.ColumnOpts{MainAxisSize: rendering.MainAxisSizeMin}))
	})
	app := m.NewMaterialApp(m.MaterialAppOpts{Home: m.NewScaffold(m.ScaffoldOpts{Body: m.NewColoredBox(ui.NewColor(0xFFFFFFFF), body)})})
	if err := m.RunApp(app, m.RunAppOpts{Window: m.WindowConfig{Size: ui.Size{Width: 420, Height: 260}}}); err != nil {
		log.Fatal(err)
	}
}

func verify(ctx context.Context, fonts *text.Collection, faces []text.FontFile, r rune, locale, region string, weight ui.FontWeight) {
	for _, file := range faces {
		has, err := fonts.Covers(ctx, file, r)
		if err != nil {
			log.Fatal(err)
		}
		if !has {
			continue
		}
		if !strings.Contains(file.Family, "PingFang") || !strings.HasSuffix(file.Family, " "+region) {
			log.Fatalf("%s U+%04X resolved to %s", locale, r, file.Family)
		}
		face, err := fonts.Face(ctx, file, text.Variation{Tag: "wght", Value: float32(weight)})
		if err != nil {
			log.Fatal(err)
		}
		gid, found := face.NominalGlyph(r)
		outline, drawn := face.GlyphDataOutline(tables.GlyphID(gid))
		if !found || !drawn || len(outline.Segments) < 10 || face.HorizontalAdvance(gid) <= 0 {
			log.Fatalf("%s U+%04X has no usable PingFang glyph", locale, r)
		}
		fmt.Printf("pingfang %s %U %s glyph=%d advance=%g native=%t\n", locale, r, file.Family, gid, face.HorizontalAdvance(gid), face.HasHVGL())
		return
	}
	log.Fatalf("no PingFang glyph for %s %U", locale, r)
}
