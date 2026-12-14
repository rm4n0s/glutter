<h1 align="center">Glutter</h1>

<p align="center">
  <img src="docs/glutter-mascot.jpg" width="320" alt="Glutter’s orange cat lounging on a sofa and burping blue feathers">
</p>

<p align="center">
  <strong>Flutter’s widget API, in Go.</strong><br>
  Build desktop, mobile, and web apps with Material 3 and Cupertino.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#examples">Examples</a> ·
  <a href="#platforms">Platforms</a> ·
  <a href="#from-flutter-to-glutter">Coming from Flutter</a> ·
  <a href="docs/GUIDE.md">Developer guide</a>
</p>

Glutter is a GUI toolkit with its own Go engine. You build widget trees,
handle gestures, and animate transitions in Go, without Dart or the Flutter SDK.

## Quick start

With **Go 1.27 or later**, create a desktop app in a new directory.

```sh
mkdir hello-glutter
cd hello-glutter
go mod init example.com/hello-glutter
go get github.com/rm4n0s/glutter/material@latest
```

Save this as `main.go` and run `go run .` on Linux, Windows, or macOS.

```go
package main

import (
	"fmt"
	"log/slog"
	"os"

	m "github.com/rm4n0s/glutter/material"
)

func main() {
	count := 0
	button := m.NewStatefulBuilder(func(bc m.BuildContext, setState m.StateSetter) m.Widget {
		increment := func() {
			setState(func() { count++ })
		}
		return m.NewFilledButton(increment, m.NewText(fmt.Sprintf("Taps: %d", count)))
	})

	app := m.NewMaterialApp(m.MaterialAppOpts{
		Home: m.NewScaffold(m.ScaffoldOpts{Body: m.NewCenter(button)}),
	})
	if err := m.RunApp(app); err != nil {
		slog.Error("Run Glutter", "err", err)
		os.Exit(1)
	}
}
```

The button starts at **Taps: 0**. Each press calls `setState`, which increments
the count and rebuilds the button. The [full counter](examples/counter/main.go)
shows how to move that state into a reusable widget.

## Examples

| [Material 3](examples/gallery) | [CAD viewer](examples/cad) | [Coin Run](examples/game3d) |
|:---:|:---:|:---:|
| <img src="docs/implemented-proof-images/13.11-gallery-light.png" width="960" alt="Material gallery with theme controls"> | ![A section through a 3D part](docs/implemented-proof-images/30.13-cad-linux.png) | ![A character on a platform in Coin Run](docs/implemented-proof-images/31.11-game3d-linux.png) |

To explore Material 3, clone the repository and run the gallery. You can
replace `gallery` with any example name below.

```sh
git clone https://github.com/rm4n0s/glutter.git
cd glutter
go run ./examples/gallery
```

| Source | What to try | Screenshot |
|---|---|---|
| [`counter`](examples/counter) | Update a label with a floating action button | [Counter](docs/implemented-proof-images/12.5-counter.png) |
| [`gallery`](examples/gallery) | Explore Material 3 controls in light and dark themes | [Light](docs/implemented-proof-images/13.11-gallery-light.png) · [Dark](docs/implemented-proof-images/13.11-gallery-dark.png) |
| [`cupertino`](examples/cupertino) | Navigate tabs, open sheets, and try iOS pickers | [Settings](docs/implemented-proof-images/34.10-cupertino-gallery-macos.png) · [Pickers](docs/implemented-proof-images/34.7-cupertino-pickers.png) |
| [`layout`](examples/layout) | Arrange widgets with Row, Column, Stack, Wrap, and Flex | [Layout](docs/implemented-proof-images/7.8-layout.png) |
| [`animations`](examples/animations) | Compare implicit and explicit animations | [Animations](docs/implemented-proof-images/8.4-animations.png) |
| [`scrolling`](examples/scrolling) | Scroll through lists, grids, and slivers | [Scrolling](docs/implemented-proof-images/9.4-scrolling.png) |
| [`navigation`](examples/navigation) | Push routes and animate a Hero between pages | [Routes](docs/implemented-proof-images/10.7-navigation.png) |
| [`editor`](examples/editor) | Edit, select, and paste text | [Editor](docs/implemented-proof-images/11.7-editor.png) |
| [`todo`](examples/todo) | Edit tasks in a DataTable | [Tasks](docs/implemented-proof-images/example-todo.png) |
| [`multiwindow`](examples/multiwindow) | Open multiple windows in one desktop app | [Windows](docs/implemented-proof-images/14.2-multiwindow.png) |
| [`tray`](examples/tray) | Send notifications and hide a window in the system tray | [Window](docs/implemented-proof-images/18.2-tray-window.png) |
| [`passwords`](examples/passwords) | Save accounts in the system’s secret store | [Accounts](docs/implemented-proof-images/81.3-passwords-linux.png) |
| [`audioplayer`](examples/audioplayer) | Seek through a waveform and watch the spectrum | [Spectrum](docs/implemented-proof-images/78.5-audioplayer-linux-spectrum.png) |
| [`video`](examples/video) | Try different video codecs and resolutions | [Desktop](docs/implemented-proof-images/84.6-video-linux.png) · [Android](docs/implemented-proof-images/84.6-video-android.png) |
| [`svg`](examples/svg) | Render icons, gradients, text, and filters | [Icons](docs/implemented-proof-images/29.4-svg.png) |
| [`custompaint`](examples/custompaint) | Draw an analog clock on a canvas | [Clock](docs/implemented-proof-images/7.9-custompaint.png) |
| [`gpu-triangle`](examples/gpu-triangle) | Draw a rotating cube with a custom shader | [Cube](docs/implemented-proof-images/30.6-gpu-triangle-linux.png) |
| [`cad`](examples/cad) | Inspect a 3D model and measure between two points | [Model](docs/implemented-proof-images/30.13-cad-linux.png) |
| [`game3d`](examples/game3d) | Collect coins with a keyboard, gamepad, or touch controls | [Game](docs/implemented-proof-images/31.11-game3d-linux.png) |

## Platforms

Desktop and web builds work with `CGO_ENABLED=0`. Android and iOS use cgo.
Glutter [selects a renderer](docs/SPEC.md#96-choosing-the-renderer) at startup
and can fall back to software rendering on every platform.

| Platform guide | Runtime | GPU support |
|---|---|---|
| [Linux](docs/SPEC.md#16-build-and-runtime-requirements) | Wayland or X11 | Vulkan or OpenGL ES 3.0 |
| [Windows](docs/GUIDE.md#for-flutter-windows-developers) | Windows 10 version 1809 or later | Direct3D 12 |
| [macOS](docs/GUIDE.md#for-flutter-macos-developers) | macOS 13 or later | Metal |
| [Web](docs/GUIDE.md#for-flutter-web-developers) | Browser with WebAssembly and WebGL 2 | WebGPU or WebGL 2 |
| [Android](docs/GUIDE.md#for-flutter-android-developers) | Android 8.0 (API 26) or later | Vulkan or OpenGL ES 3.0 |
| [iOS](docs/GUIDE.md#for-flutter-ios-developers) | iOS 15 or later | Metal |

From the repository root, choose the command for your target. The
`multiwindow` and `tray` examples require a desktop.

```sh
go run ./cmd/glutter-web serve ./examples/gallery         # Local web server
go run ./cmd/glutter-web build -o dist ./examples/gallery # Static site
go run ./cmd/glutter-windows build ./examples/gallery     # Windows executable
go run ./cmd/glutter-macos build ./examples/gallery       # macOS app bundle
go run ./cmd/glutter-android run ./examples/gallery       # Device or emulator
go run ./cmd/glutter-ios run ./examples/gallery           # iOS Simulator
```

Android builds need the SDK, NDK, and a Java runtime. iOS builds need a Mac
with Xcode. To force software rendering on Linux, run
`GLUTTER_RENDERER=soft go run ./examples/gallery`.

## From Flutter to Glutter

The `material` package re-exports the widget API. Pass required arguments first,
with the child last, then supply optional fields in an `Opts` struct.

| Flutter (Dart) | Glutter (Go) |
|---|---|
| `Text('Hello')` | `m.NewText("Hello")` |
| `Padding(padding: EdgeInsets.all(8), child: c)` | `m.NewPadding(m.NewEdgeInsetsAll(8), c)` |
| `Text('Hi', maxLines: 1)` | `m.NewText("Hi", m.TextOpts{MaxLines: m.Some(1)})` |
| `Theme.of(context)` | `m.ThemeOf(bc)` |
| `Icons.add` | `m.Icons.Add()` |
| `setState(() { count++; })` | `s.SetState(func() { s.count++ })` |

For fields of type `Opt[T]`, use `m.Some(value)` to set a value explicitly.
The [developer guide](docs/GUIDE.md) pairs Dart and Go examples
and explains [where the APIs differ](docs/GUIDE.md#what-is-not-the-same).

## Documentation

- **Widgets** · [State](docs/GUIDE.md#2-a-widget-with-state) · [Layout](docs/GUIDE.md#3-layout-with-options) · [Navigation](docs/GUIDE.md#6-navigation-and-results) · [Forms](docs/GUIDE.md#9-text-input-and-forms) · [Cupertino](docs/GUIDE.md#24-the-cupertino-look)
- **Graphics** · [Fonts](docs/GUIDE.md#11-fonts) · [SVG](docs/GUIDE.md#13-svg-images) · [Offscreen rendering](docs/GUIDE.md#14-drawing-a-view-off-screen) · [GPU](docs/GUIDE.md#17-drawing-with-the-gpu) · [3D](docs/GUIDE.md#19-3d-math-and-a-camera)
- **Media and storage** · [Audio](docs/GUIDE.md#21-audio) · [Video](docs/GUIDE.md#27-video) · [Settings and files](docs/GUIDE.md#25-settings-and-files) · [Secrets and passwords](docs/GUIDE.md#26-secrets-and-passwords)
- **Performance** · [Measurements by platform](docs/PERFORMANCE.md) · [Toolkit benchmarks](docs/BENCHMARKS.md)

## Working on Glutter

Start with the [specification](docs/SPEC.md), [implementation plan](docs/IMPLEMENTATION.md),
and [change history](docs/IMPLEMENTED.md). The [contributor commands](CLAUDE.md#commands)
cover code generation, linting, and platform tests.

Plain `go build` and `go run` use release mode. Add `-tags debug_mode` for
assertions and diagnostics. The race detector requires a C compiler.

```sh
go vet ./...
go test -race -timeout 30m ./...
go test -race -timeout 30m -tags debug_mode ./...
```

## License

Glutter is a derivative of the [Flutter framework](third_party/flutter/LICENSE).
Both use the [BSD 3-Clause license](LICENSE). See [NOTICE](NOTICE) for
third-party acknowledgments.
