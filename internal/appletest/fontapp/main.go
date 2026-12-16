// Command fontapp draws the font and network-image fixtures for the Apple display and Simulator tests.
package main

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"time"

	"github.com/rm4n0s/glutter/cupertino"
	"github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/offscreen"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/scheduler"
	"github.com/rm4n0s/glutter/svg"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

func main() {
	opts := material.RunAppOpts{Window: material.WindowConfig{Size: ui.Size{Width: 360, Height: 240}}}
	var err error
	if path := os.Getenv("GLUTTER_FONTAPP_SECOND_SHOT"); path != "" {
		err = material.RunWidget(withSecondWindow(path), opts)
	} else {
		err = material.RunApp(fontPage(nil), opts)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func fontPage(afterLateFrame func()) widgets.Widget {
	late, started := false, false
	body := widgets.NewStatefulBuilder(func(bc widgets.BuildContext, setState widgets.StateSetter) widgets.Widget {
		if !started {
			started = true
			b := widgets.WidgetsBindingOf(bc)
			b.RunPostFrame(func(time.Duration) {
				reportMetrics("primary", b.PlatformDispatcher())
				time.AfterFunc(250*time.Millisecond, func() {
					b.Post(func() {
						if err := loadMaterialIcons(b.PlatformDispatcher()); err != nil {
							log.Fatal(err)
						}
						data := cupertino.CupertinoIcons.HeartFill()
						family := data.Font.Family
						if _, ok := b.PlatformDispatcher().ResolveFont(family, ui.FontWeightW400, ui.FontStyleNormal); ok {
							log.Fatal("Cupertino font was resolved before the icon was requested")
						}
						request := time.Now()
						var handle scheduler.TimingsHandle
						handle = b.Scheduler().AddTimingsCallback(func(_ []ui.FrameTiming) {
							b.Scheduler().RemoveTimingsCallback(handle)
							delay := time.Since(request).Round(100 * time.Microsecond)
							if _, ok := b.PlatformDispatcher().ResolveFont(family, ui.FontWeightW400, ui.FontStyleNormal); !ok {
								log.Fatal("Cupertino font was unavailable after rendering the late icon")
							}
							fmt.Printf("fontapp late icon request-to-raster=%v\n", delay)
							if afterLateFrame != nil {
								b.Post(afterLateFrame)
							}
						})
						setState(func() { late = true })
					})
				})
			})
		}
		var heart widgets.Widget
		if late {
			heart = icon(cupertino.CupertinoIcons.HeartFill(), 0xFF9800A0)
		}
		icons := widgets.NewRow([]widgets.Widget{
			cell(icon(material.Icons.Add(), 0xFFC00000)),
			cell(icon(widgets.NewIconData(0xe047, widgets.IconDataOpts{FontFamily: fonts.MaterialIconsFamily}), 0xFF009000)),
			cell(heart),
		}, widgets.RowOpts{MainAxisSize: rendering.MainAxisSizeMin})
		assets := widgets.NewRow([]widgets.Widget{
			cell(widgets.NewImageNetwork(os.Getenv("GLUTTER_FONTAPP_URL") + "/asset.png")),
			cell(svg.NewSvgPictureNetwork(os.Getenv("GLUTTER_FONTAPP_URL") + "/asset.svg")),
		}, widgets.RowOpts{MainAxisSize: rendering.MainAxisSizeMin})
		return widgets.NewCenter(widgets.NewColumn([]widgets.Widget{icons, assets}, widgets.ColumnOpts{MainAxisSize: rendering.MainAxisSizeMin}))
	})
	return material.NewMaterialApp(material.MaterialAppOpts{Home: material.NewScaffold(material.ScaffoldOpts{
		Body: widgets.NewColoredBox(ui.NewColor(0xFFFFFFFF), body),
	})})
}

func withSecondWindow(path string) widgets.Widget {
	var app widgets.Widget
	return widgets.NewBuilder(func(bc widgets.BuildContext) widgets.Widget {
		binding := widgets.WidgetsBindingOf(bc)
		primary := widgets.NewBuilder(func(bc widgets.BuildContext) widgets.Widget {
			if app == nil {
				registry := widgets.WindowRegistryOf(bc)
				app = fontPage(func() {
					controller, err := binding.WindowingOwner().CreateRegularWindowController(ui.Size{Width: 260, Height: 180})
					if err != nil {
						log.Fatal(err)
					}
					registry.Register(widgets.NewWindowEntry(controller, func(widgets.BuildContext) widgets.Widget {
						return secondIconPage(path)
					}))
				})
			}
			return binding.WrapWithDefaultView(binding.WrapWithWindowScope(app))
		})
		return widgets.NewWindowManager(primary)
	})
}

func secondIconPage(path string) widgets.Widget {
	var captured bool
	body := widgets.NewRepaintBoundary(widgets.NewBuilder(func(bc widgets.BuildContext) widgets.Widget {
		if !captured {
			captured = true
			binding := widgets.WidgetsBindingOf(bc)
			boundary, ok := widgets.FindAncestorRenderObjectOfType[*rendering.RenderRepaintBoundary](bc)
			if !ok {
				log.Fatal("second window has no repaint boundary")
			}
			binding.RunPostFrame(func(time.Duration) {
				reportMetrics("secondary", binding.PlatformDispatcher())
				saveBoundary(path, boundary)
			})
		}
		return widgets.NewColoredBox(ui.NewColor(0xFFFFFFFF), widgets.NewCenter(icon(cupertino.CupertinoIcons.HeartFill(), 0xFF9800A0)))
	}))
	return material.NewMaterialApp(material.MaterialAppOpts{Home: material.NewScaffold(material.ScaffoldOpts{Body: body})})
}

func saveBoundary(path string, boundary *rendering.RenderRepaintBoundary) {
	frame, err := boundary.ToImageSync(1, ui.ToImageOpts{Rasterizer: offscreen.NewRasterizer()})
	if err != nil {
		log.Fatal(err)
	}
	defer frame.Dispose()
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	img := &image.RGBA{Pix: frame.Pixels(), Stride: frame.Width() * 4, Rect: image.Rect(0, 0, frame.Width(), frame.Height())}
	encodeErr, closeErr := png.Encode(f, img), f.Close()
	if encodeErr != nil {
		log.Fatal(encodeErr)
	}
	if closeErr != nil {
		log.Fatal(closeErr)
	}
}

func cell(child widgets.Widget) widgets.Widget {
	if child != nil {
		child = widgets.NewCenter(child)
	}
	return widgets.NewSizedBoxFromSize(ui.Size{Width: 64, Height: 56}, child)
}

func icon(data widgets.IconData, color uint32) widgets.Widget {
	return widgets.NewIcon(data, widgets.IconOpts{Size: material.Some(48.0), Color: material.Some(ui.NewColor(color))})
}

func reportMetrics(window string, dispatcher *ui.PlatformDispatcher) {
	font, ok := dispatcher.ResolveFont(fonts.RobotoFamily, ui.FontWeightW400, ui.FontStyleNormal)
	if !ok || font.Origin != ui.FontOriginBundled {
		log.Fatal("the app did not resolve its bundled Roboto")
	}
	engine := dispatcher.TextEngine()
	measure := func(family string, fallback []string) (float64, float64) {
		style := painting.NewTextStyle(painting.TextStyleOpts{FontFamily: family, FontFamilyFallback: fallback, FontSize: material.Some(20.0)})
		p := painting.NewTextPainter(painting.TextPainterOpts{TextEngine: engine, TextDirection: ui.TextDirectionLTR,
			Text: painting.NewTextSpan(painting.TextSpanOpts{Text: material.Some("Roboto metrics 0123"), Style: style})})
		defer p.Dispose()
		p.Layout(0, math.Inf(1))
		return p.Width(), p.Height()
	}
	wantWidth, wantHeight := measure(fonts.RobotoFamily, nil)
	width, height := measure("Missing font in Glutter's Apple font test", []string{fonts.RobotoFamily})
	match := width > 0 && height > 0 && width == wantWidth && height == wantHeight
	fmt.Printf("fontapp %s metrics match=%t width=%.3f height=%.3f\n", window, match, width, height)
}
