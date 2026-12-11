# Glutter

<p align="center">
  <img src="docs/glutter-mascot.jpg" alt="Glutter's mascot: a fat orange cat sprawled on a sofa, burping blue feathers" width="560">
</p>

Glutter is a GUI toolkit for Go that has **Flutter's framework API**: widgets, rendering,
gestures, animation and Material 3. It runs on its own engine: a Wayland and X11 platform
layer and a Vulkan renderer with an OpenGL ES 3.0 fallback (on Windows, Win32 through the standard library and
Direct3D 12; on macOS, AppKit and Metal), with the system libraries called through
[purego](https://github.com/ebitengine/purego), and text layout on
[go-text](https://github.com/go-text/typesetting). **There is no cgo**: `CGO_ENABLED=0 go build`
makes the app, and Go is all you need to build it.

Linux desktop comes first, then the web (`GOOS=js GOARCH=wasm`), Android, Windows (`GOOS=windows`, Direct3D 12; version 1.8)
macOS (`GOOS=darwin`, Metal; version 1.13), the Cupertino look of iOS and macOS (package `cupertino`; version 1.14)
and iOS (`GOOS=ios`, UIKit and Metal; version 1.15).
Every part that depends on the operating system or the GPU sits behind an internal interface, so more platforms can be
added later.

| | |
|---|---|
| ![The counter example](docs/implemented-proof-images/12.5-counter.png) | ![The gallery, light](docs/implemented-proof-images/13.11-gallery-light.png) |
| `examples/counter` | `examples/gallery`, light and dark, every Material 3 component |

## Install

You need Go 1.27 or newer, and nothing else to build:

```
go get github.com/rm4n0s/glutter@latest
```

Apps import one package, the way Flutter's apps import `material.dart`:

```go
import m "github.com/rm4n0s/glutter/material"
```

Try the examples from a clone: `go run ./examples/counter`, `go run ./examples/gallery`, and `go run ./examples/audioplayer`, a player of MP3, Ogg and WAV files that draws the sound as it plays.

## Quick start

This is [`examples/counter`](examples/counter/main.go), the app that `flutter create` makes:

```go
package main

import (
	"log"
	"strconv"

	m "github.com/rm4n0s/glutter/material"
)

func main() {
	err := m.RunApp(NewMyApp(), m.RunAppOpts{
		AppID:  "dev.glutter.counter",
		Window: m.WindowConfig{Title: "Counter", Size: m.Size{Width: 480, Height: 640}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

type MyApp struct{ m.StatelessWidget }

func NewMyApp() *MyApp { return &MyApp{} }

func (a *MyApp) Build(bc m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Counter",
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.Blue.Primary)}),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewCounterPage("Counter"),
	})
}

type CounterPage struct {
	m.StatefulWidget
	title string
}

func NewCounterPage(title string, opts ...m.WidgetOpts) *CounterPage {
	return &CounterPage{StatefulWidget: m.NewStatefulWidgetBase(opts...), title: title}
}

func (p *CounterPage) Title() string        { return p.title }
func (p *CounterPage) CreateState() m.State { return &counterPageState{} }

type counterPageState struct {
	m.StateOf[*CounterPage]
	count int
}

func (s *counterPageState) increment() { s.SetState(func() { s.count++ }) }

func (s *counterPageState) Build(bc m.BuildContext) m.Widget {
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText(s.Widget().Title())}),
		Body: m.NewCenter(
			m.NewColumn([]m.Widget{
				m.NewText("You have pushed the button this many times:"),
				m.NewText(strconv.Itoa(s.count), m.TextOpts{Style: m.ThemeOf(bc).TextTheme.HeadlineMedium}),
			}, m.ColumnOpts{MainAxisAlignment: m.MainAxisAlignmentCenter}),
		),
		FloatingActionButton: m.NewFloatingActionButton(s.increment, m.NewIcon(m.Icons.Add()),
			m.FloatingActionButtonOpts{Tooltip: "Increment"}),
	})
}
```

Run it with `go run .`. The code reads like the Dart one: `SetState`, `Scaffold`, `AppBar`,
`FloatingActionButton`, `ThemeOf(bc).TextTheme.HeadlineMedium`.

## Fonts

An app loads its own fonts, for example a monospace font for a code view, from bytes or from
its assets, and names them in `TextStyle.FontFamily` and `FontFamilyFallback`. The families of a
style are tried in order, and the system's default font comes last, so `monospace` as a fallback
reaches the user's monospace font. `services.FontLoader` and
`PlatformDispatcher.LoadFontFromList` load a font while the app runs, and
`gluttertest.Opts.Fonts` gives a widget test its fonts. [docs/GUIDE.md](docs/GUIDE.md) has the
details.

A code view also wants tab stops: `TextPainterOpts.TabSize` puts the stops that many spaces apart,
measured from the start of each line, as CSS's `tab-size` does (Flutter has none, so the default is
off). The text engine keeps the shaped runs of the lines it builds, so a line whose spans did not
change is built again several times faster than it was the first time.

```go
var editorStyle = m.NewTextStyle(m.TextStyleOpts{
	FontFamily:         "JetBrains Mono",
	FontFamilyFallback: []string{"monospace"},
})

func options(mono []byte) m.RunAppOpts {
	return m.RunAppOpts{Fonts: []m.FontSource{{Family: "JetBrains Mono", Data: mono}}}
}
```

An app that lives in the system tray closes its window to the tray: `SetHidden(true)` on the
window's controller takes it off the screen and the task bar while the app goes on, and
`SetHidden(false)` or `Activate()` brings it back as it was (Flutter has no counterpart;
[`examples/tray`](examples/tray) does it from `AppLifecycleListener.OnExitRequested`). While it answers,
`WidgetsBindingOf(bc).PlatformDispatcher().ExitRequestReason()` says why the app is asked: the close button
(`ui.AppExitReasonWindowClose`), the app's Quit (`AppExitReasonQuit`) or a logout, restart or shutdown
(`AppExitReasonSessionEnd`), so the app can hide on the first and quit on the others. macOS tells all three apart;
the other platforms give `AppExitReasonWindowClose`.

The controller of a window (`WindowControllerOf(bc)`, or the one a `RegularWindow` is made with) sets its
title, activates it, minimizes it, maximizes it, makes it full screen, and takes the state a window opens
in; closing the first window can be an ordinary close that leaves other windows open
(`WindowingOwner().SetImplicitWindowDelegate`; [`examples/multiwindow`](examples/multiwindow) does it).
`MouseRegionOpts.HoldCursorWhilePressed` keeps a region's cursor while a button is held (a sash that the
pointer outruns), and `DraggableOpts.Slop`, `CancelOnEscape` and `DragTargetOpts.RepeatMove` make a draggable
row stay a click, cancel with Escape, and let a list scroll under a waiting drag.
`TreeSliverNode` has `SetChildren`, `InsertChild` and `RemoveChild`, lazy nodes (`HasChildren`) and
`TreeSliverOpts.NodeKey`; `RawTooltip` has a hover delay read on enter, callbacks and a controller.

**What is new in 1.8.** Windows (the "Windows" section below), and three more fixes for the application built on
Glutter that asked for 1.7's. The font fallback no longer parses a font to learn that it lacks a character: it asks the
font's character map first (fontconfig's, the scanner's, or the `cmap` table alone), and control characters such as the
tab go to the first face that loads, so a style with dozens of fonts costs one parse on its first layout instead of
dozens (an app that kept a `ControlsFont` workaround can remove it).
`TreeSliverNode.SetExpanded` sets a node's expansion whether it is shown or not, with no animation and no
`OnNodeToggle`, so a tree whose state lives in a model need not make its nodes again. In `WindowDecoration`, only the
title, the empty space around it and the gap before `Leading` move the window, maximize it on a double tap and open
its menu on a right click; the `Leading` and `Actions` widgets get their own gestures, and a tap on a button in
`Actions` arrives at once.

**What is new in 1.9.** SVG images. The package `svg` has `flutter_svg`'s widgets: `NewSvgPictureAsset`, `NewSvgPictureString`, `NewSvgPictureMemory`, `NewSvgPictureFile` and `NewSvgPictureNetwork`. Glutter's own parser and painter, in plain Go, draw:
- shapes, strokes and dashes;
- gradients and patterns;
- clip paths and masks;
- text, laid out by Glutter's text engine;
- markers and the common filters (blur, drop shadow, color matrix, compositing, blending, morphology).

The same pixels come out on every platform and every renderer. `examples/svg` shows it, and [the guide](docs/GUIDE.md#13-svg-images) compares it with `flutter_svg`.

```go
func logo() m.Widget {
	return svg.NewSvgPictureAsset("assets/logo.svg", svg.SvgPictureAssetOpts{
		SvgPictureOpts: svg.SvgPictureOpts{Width: m.Some(48.0)},
	})
}
```

**What is new in 1.9.1.** Drawing a view off screen, for an app that needs the pixels of a second view (a remote
view, a thumbnail, a preview). The package `offscreen` has:
- `NewRasterizer`, a `ui.Rasterizer` on the software renderer (for `Scene.ToImage`), safe on any goroutine;
- `NewDetacher`, which copies a scene on the UI thread into one that any goroutine can draw;
- `NewSurface`, the pixels of one view across frames, which redraws only the rectangles that changed;
- `NewView`, which runs a widget tree in a view of its own, on its own binding, at most 30 frames a second, and
  calls your function on a goroutine with the image and the damage of each frame ([the guide](docs/GUIDE.md#14-drawing-a-view-off-screen)).

The software renderer is also faster, with the same pixels: a full 1280x800 frame takes about 6 ms (16 ms full of text) where it took about 50.

```go
func startView(parent *m.WidgetsBinding, root m.Widget, send func(pixels []byte, width int)) (*offscreen.View, error) {
	return offscreen.NewView(parent, m.Size{Width: 1280, Height: 800}, root, func(f offscreen.Frame) {
		send(append([]byte(nil), f.Image.Pix...), f.Image.Rect.Dx()) // the image is valid only in this call
	})
}
```

**What is new in 1.28.** Video, with each platform's own player.

![examples/video playing the 1080p VP9 test video on Linux, at frame 28 of 60](docs/implemented-proof-images/84.6-video-linux.png)

- **`video`** is Flutter's `video_player`: `NewVideoPlayerControllerAsset`, `NewVideoPlayerControllerNetworkURL` (with its HTTP
  headers) and `NewVideoPlayerControllerFile`, `Initialize`, `Play`, `Pause`, `SeekTo`, `SetLooping`, `SetVolume`,
  `SetPlaybackSpeed` and `VideoPlayerValue`. The widgets are `VideoPlayer`, `VideoProgressIndicator` (a bar that seeks when it is
  tapped or dragged), `VideoScrubber` and `ClosedCaption`, with SubRip and WebVTT caption files
  ([the guide](docs/GUIDE.md#27-video)).
- The platform's own player decodes the video and plays its sound, so the picture keeps in step with the sound:
  - GStreamer on Linux, loaded at the first video, with no C library linked;
  - a `<video>` element on the web, whose frames WebGPU and WebGL 2 copy on the GPU;
  - `MediaPlayer` on Android;
  - Media Foundation's media engine on Windows.
- H.264, VP9 and AV1 play at 320x240 and 1080p on Linux, in Chromium and Firefox, on the Android emulator and under Wine; Windows
  itself plays H.264, and VP9 and AV1 with the Microsoft Store's extensions where it has none (SPEC §34.3 has the table). A codec
  that the system cannot play is `VideoUnsupported`, with the codec and, on Linux, the packages that add it.
- A 1080p video took 0.6 of a core in Chromium and 0.7 for the app's process on the Android emulator, where the frames are
  converted on the CPU ([docs/PERFORMANCE.md](docs/PERFORMANCE.md), "Video on every platform", has every platform). The software
  renderer no longer keeps the video's old frames, which had reached 4.3 GB.
- **`examples/video`** plays the toolkit's test videos and chooses one by codec and size. `gluttertest` has `tester.Video()`, a
  player whose frames show their numbers and come on the fake clock.
- **Not yet:** macOS and iOS (AVFoundation, a milestone on the Mac). The frames are copied into the renderer's texture rather than
  shared with the decoder.
- **Fixed** (1.28.5): a large path that changes at every frame, such as the wave of an oscilloscope or a live chart, is rasterized
  once a frame instead of once for each of its 256-pixel tiles, without allocating buffers for its pixels, and without Go's float
  `min` and `max`, which are calls of the runtime in WebAssembly. A wave at the size of a phone's screen took 79 ms a frame in
  WebAssembly and now takes 15 ms. On a phone's browser in fullscreen, a music player that drew its wave played its music at 84%
  to 92% of its speed, since the main thread left the audio ring empty; it now plays at full speed
  ([docs/PERFORMANCE.md](docs/PERFORMANCE.md), "A wave in the browser of a phone").

**What is new in 1.27.** Web apps that download less and start sooner, and WebGPU as fast as WebGL 2
([docs/PERFORMANCE.md](docs/PERFORMANCE.md), "Measured again for 1.27", has the numbers).

- **A smaller program.** The counter's `app.wasm` is 7.07 MB with gzip, against 9.65 MB in 1.26. The gallery's is 10.52 MB,
  against 13.03 MB. Three things left the web build:
  - `net/http` and its TLS: on the web, network images and SVG pictures use the browser's `fetch`;
  - the bundled fonts: they are now files beside the program, and the page fetches them while the program downloads;
  - the font scan, the other systems' gamepad mappings and the PNG encoder, which a page never used.

  The files' names hold a hash of their contents, so a second visit takes them from the browser's cache without asking the
  server.
- **A first frame sooner.** The page asks for the WebGPU device while the program downloads, and the framework builds the first
  frame while the device comes. The counter's first frame from the cache takes 0.73 s in Chromium with WebGPU, against 0.93 s,
  and 0.40 s in Firefox, against 0.54 s. A cold start in Firefox takes 0.49 s, against 0.72 s.
- **WebGPU draws only what changed**, as WebGL 2 and the native renderers already did. A page of 2,000 texts with one moving bar
  draws 720 frames a second in Chromium, against 130.
- **Changed API:** `painting.PaintingBindingOpts.HTTPClient`, `RunAppOpts.HTTPClient` and `gluttertest.Opts.HTTPClient` are now
  the interface `painting.HTTPClient`, not an `*http.Client`. An app that set its own client passes `nethttp.New(client)`, from
  `painting/nethttp`.
- **`glutter-web`** gained three things:
  - `size` prints what `app.wasm` is made of;
  - `perf` measures the parts of a start, and `perf -browser-up` measures a first visit in a browser that is already running;
  - `build -brotli` also writes brotli copies of the files, with the `brotli` program.

**What is new in 1.26.** Ogg Opus files, the codec of voice and of most new Ogg files.

- **`audio/ogg`** reads Ogg Opus files as it reads Ogg Vorbis, through the same `Decode`, `DecodeBytes` and `NewDecoder`: mono,
  stereo, 5.1 and 7.1, at 48 kHz, with the pre-skip dropped, the end trimmed, the output gain applied, the tags read and a seek that
  decodes 80 ms ahead, as RFC 7845 asks.
- The decoder is plain Go ported from libopus 1.6.1 (CELT, SILK, the hybrid mode, concealment, in-band FEC and multiple streams),
  with no C library, on every platform. On amd64 it gives libopus's samples bit for bit: every test vector of RFC 8251, and lost
  packets too. It decodes at 84 times real time in Chromium, about 260 times natively and 399 on the Android emulator, and allocates
  nothing while it plays.
- **`examples/audioplayer`** opens `.opus` files too.

**What is new in 1.25.** Secrets and passwords, in the system's own store.

![examples/passwords: three accounts read from GNOME Keyring, their passwords hidden](docs/implemented-proof-images/81.3-passwords-linux.png)

- **`securestorage`** is Flutter's `flutter_secure_storage`: `securestorage.Of(bc).Write(ctx, "token", token)` and `Read`,
  `ContainsKey`, `Delete`, `ReadAll` and `DeleteAll`, with credentials for the accounts of an app (`SaveCredential`,
  `ReadCredential`, `Credentials`, `DeleteCredential`).
- The secrets are where the system keeps its own: the desktop's Secret Service on Linux (GNOME Keyring, KWallet, KeePassXC, over an
  encrypted session in plain Go, with no C library), Credential Manager on Windows, and a key of the Android Keystore on Android.
  A page on the web has no store, and no secret ever falls back to a file.
- **`examples/passwords`** is a list of accounts that the user adds, shows, edits and deletes. `gluttertest` has
  `tester.SecureStorage()`.

**What is new in 1.24.** Settings and the folders of an app, where Flutter's plugins keep them.

- **`pathprovider`** is Flutter's `path_provider`: `pathprovider.Of(bc).ApplicationSupportDirectory(ctx)` and the other folders
  (temporary, documents, cache, downloads, and Android's shared storage), from XDG on Linux, the known folders on Windows and the
  app's `Context` on Android. A page on the web has none.
- **`prefs`** is Flutter's `shared_preferences`: `prefs.Async(bc)` and `prefs.WithCache(ctx, bc, opts)` keep booleans, integers,
  doubles, strings and lists of strings. They are where the Flutter plugin of each platform keeps them (a JSON file in the support
  folder on Linux and Windows, written so that a crash never leaves half of it; `SharedPreferences` on Android; `localStorage` on
  the web), so an app ported from Flutter reads the settings its users already have.
- **`examples/todo`** keeps its list across restarts. `gluttertest` has `tester.Paths()` and `tester.Prefs()`.

**What is new in 1.23.** MP3 and Ogg Vorbis files, and an audio player.

![The audio player: the wave of a track with its playhead, and the bars of its spectrum](docs/implemented-proof-images/78.5-audioplayer-linux-spectrum.png)

- **`audio/mp3` and `audio/ogg`** read MP3 (MPEG-1, 2 and 2.5, Layers I to III) and Ogg Vorbis files in plain Go, ported from
  dr_mp3 and stb_vorbis, on every platform, with no C library. They are 28 to 1,800 times faster than real time (the slowest, a short
  5.1 file under Node), and a playing Ogg file takes about 4% of a core for the whole app on Linux.
- **`Device.Play`** plays a decoder as it is read, a quarter of a second ahead of the device, so a song of minutes holds a few hundred
  KB, not tens of MB; it loops from a frame with no gap (an Ogg file's `LOOPSTART`), starts at a frame (`PlayOpts.StartFrame`) and
  allocates nothing while it plays. `Stream.Position` says which frame the device takes next.
- **`examples/audioplayer`** plays MP3, Ogg and WAV files and draws them as they play: the wave of the track with a playhead that a
  tap or a drag moves, the bars of the spectrum with their peaks, and an oscilloscope (`go run ./examples/audioplayer`).
- The music of Coin Run (`examples/game3d`) is an Ogg file of 27 KB where its WAV was 345 KB.

**What is new in 1.22.** Web apps scroll faster on a phone, in Firefox above all
([docs/BENCHMARKS.md](docs/BENCHMARKS.md) has the numbers).
- A list lays out its rows at whole device pixels of the screen, as browsers do, so a scroll by any amount (a finger, a fling, a
  pixel ratio of 2.625) moves the pixels of the last frame and draws only what came into view. The offset of the scroll keeps its
  exact value; `rendering.DebugOptions.ExactScrollOffsets` lays out at it, as Flutter does.
- OpenGL ES and WebGL 2 draw text from the glyph cache and put the rows of a list into a few draw calls: a frame of a screen of text
  costs them what it costs Vulkan and WebGPU. Firefox for Android has no WebGPU, so its pages draw this way.
- At the phone's size and pixel ratio, on a GPU, the list draws 816 to 919 frames a second in Chromium (201 in 1.21) and 494 to 509
  in Firefox (186).

**What is new in 1.21.** OpenGL ES and WebGL 2 draw only what changed, a frame that changes little costs less, the 3D view makes fewer calls, and programs are smaller ([docs/BENCHMARKS.md](docs/BENCHMARKS.md) has the numbers, measured against 1.20 in one session on Linux, the web, Windows under Wine and the Android emulator).
- **Fixed** (1.21.2): another program builds with Glutter again. 1.20, 1.21.0 and 1.21.1 failed with `undefined: ot.BytesResource` in every module but Glutter's own: Glutter's changed copy of go-text/typesetting was used through a `replace` line, which Go reads only in the main module. The copy is now a part of Glutter's module, so `go get github.com/rm4n0s/glutter@latest` gives the same text code, and the same memory, as a build in the repository.
- **Fixed** (1.21.1): on arm64 (a Mac with Apple silicon, an arm64 Linux or Windows PC) `vecmath.Mat4.TransformPoint` gave a point one unit in the last place away from the box that `Box3.Transform` gives around it, since Go fuses a product and a sum there; it now rounds the same way on every machine.
- **OpenGL ES and WebGL 2** draw only the part of the window that changed and scroll the pixels of the last frame, as Vulkan and WebGPU do. When one bar moves among 2,000 texts, a frame with `gles` on Linux takes 2.3 ms of CPU time where 1.20 took 14.5, and WebGL 2 draws 509 frames a second where 1.20 drew 41; a list scrolls 3.6 times as fast on WebGL 2.
- **A render object whose paint did not change keeps its recording**: the same frame takes 1.8 to 1.9 ms with Vulkan where 1.20 took 2.7 to 2.9, about half of egui's and iced's time and a tenth of Flutter's.
- **Text that changes** at every frame costs a little less again: 480 changing texts take 11.0 to 11.4 ms a frame (1.20: 12.6 to 12.9), and draw 48 frames a second in a browser with WebGPU (1.20: 40).
- **3D**: a frame of `viewport3d` has fewer fixed costs, and moving `Instances` cost fewer calls: 10,000 moving objects draw 2,171 frames a second on WebGL 2 and 1,586 on WebGPU where 1.20 drew 1,306 and 1,022, level with three.js's `InstancedMesh` on WebGPU.
- **Smaller programs and less memory:** a D-Bus object gives the bus a table of its methods instead of being found by reflection, so the linker drops the methods that nothing calls (the program of the counter example 53.2 → 39.7 MB); system fonts are mapped instead of read and a glyph's outline is parsed when it is asked for (a variable Roboto holds 0.8 MB of the heap where it held 3.9); and the renderer gives back the buffers of its frames 3 seconds after the last one. The app with 2,000 texts takes 100 to 101 MB (1.20: 108 to 109).
- **Android:** the slow frames that 1.20 drew in the first seconds of an app on the emulator are gone (a group of drawings now ends where a drawing starts in another square of 128 units, so one that grows moves the groups of its own square only), and the 2,000 texts draw 37 frames a second with Vulkan where 1.20 drew 23. The benchmark app takes `GLUTTER_BENCH_WARMUP` and `GLUTTER_BENCH_FRAMES` to measure the first seconds.

**What is new in 1.20.** Frames of text that cost less, and less memory ([docs/BENCHMARKS.md](docs/BENCHMARKS.md) has the numbers, on Linux, the web, Windows under Wine and the Android emulator).
- **Text that changes** at every frame takes a third less CPU time: shaped words are cached, and a text that changes allocates less. In our benchmark 480 changing texts take 12.7 ms a frame where 1.19 took 19.1, and 3.6 times less than Flutter; in a browser they draw twice as many frames a second as 1.19.
- **A picture that was recorded again** is drawn by the groups of its operations: when one bar moves among 2,000 texts, only the group that changed is compared and drawn.
- **A list that scrolls** moves the pixels of the last frame and draws only the rows that came into view.
- **Less memory:** a short `Text` keeps 5.9 KB where it kept 10.6 (no semantics data when nothing asks for semantics, one copy of each text style, small sets without maps), a font in memory is no longer copied when it is parsed, and the renderer gives back the buffers of its largest frame when the frames after it need less. The app with 2,000 texts takes 108 MB where 1.19 took 124 to 131 (two sessions).
- **Benchmarks on every platform:** `benchmarks/ui/web.sh`, `wine.sh` and `android.sh` run the 2D comparison in headless Chromium, under Wine and on the Android emulator, and the benchmark app reports where its memory goes (`GLUTTER_BENCH_MEMREPORT=1`).

**What is new in 1.19.** Faster drawing, in 3D and in 2D ([docs/BENCHMARKS.md](docs/BENCHMARKS.md) has the comparisons with three.js, Flutter, egui, iced, gpui and GTK).
- **`viewport3d.Instances`**: thousands of moving copies of one mesh in one draw, each moved by one call (`SetPosition`). 10,000 moving copies draw at about 1,300 frames a second on WebGL 2, where 10,000 `Item`s draw at 450.
- **Still 3D scenes** also keep their edges, PBR items and shadows on the GPU.
- **2D frames** draw only the part of the window that changed, text is drawn from shared glyphs, and draws that do not overlap become one call: in our benchmark a frame that changes little takes about a quarter of the CPU time it did, and a scrolling list about a third less.

**What is new in 1.18.** 3D in a browser that has no WebGPU.
- **Faster** (1.18.2): 3D scenes of many items. The opaque items of a still scene stay on the GPU and small meshes are merged, so 10,000 items that each have a mesh draw at thousands of frames a second in a browser, where they drew at 10 (WebGL 2) and 32 (WebGPU); meshes are in the memory of the GPU on WebGL 2 in Chromium, which draws a million triangles 3.4 times faster; a view in which many items move no longer works out the bounds of its scene at each move.
- **Fixed** (1.18.1): a `viewport3d.View` goes on drawing when its first overlay comes or its last one goes (`Children`, `Axes`, `ViewCube`) and when `NoNavigation` changes; it kept its last picture, and every pick failed with `PickUnavailable`. A drag of the camera goes on through such a change. A `gpu.ViewController` keeps its view when the view moves in the tree, or when two views exchange their controllers; `MarkNeedsPaint` did nothing afterwards.
- **A GPU device on WebGL 2.** The web's `webgl` renderer, which `auto` chooses where a browser or a phone has no WebGPU, now gives `gpu.DeviceOf` a device, so `gpu.View` draws and `viewport3d` shows its scenes. `examples/gpu-triangle`, `examples/cad` and `examples/game3d` run on it unchanged. It is a compatibility device: `gpu.Features` says what it lacks (`Compute`, `StorageBuffers`, `IndirectDraw`, `IndependentBlend`), a call that needs one of them fails with `GPUFeatureUnavailable`, and `Features.Compatibility` turns on six rules of WebGL that `gpu` checks on every device in a test (`gluttertest.Opts.GPUCompatibility`). The guide's sections 16 and 17 say how to write a shader and a pipeline that run on both.
- **Shaders.** `glutter-gen gpushaders` also writes the GLSL ES 3.00 of each vertex and fragment entry point, so the shaders of an app run on WebGL 2 with no change to their WGSL.
- **`viewport3d` without compute.** On a device without compute the image-based lighting is made with render passes, and skins and morph targets are read from float textures instead of storage buffers; the devices with compute keep their compute passes.
- **`auto` skips a WebGPU adapter that draws on the CPU.** Chrome on Linux with only "Unsafe WebGPU" switched on gives WebGPU through SwiftShader, which made `examples/cad` very slow; `auto` now goes on to WebGL 2, which draws on the GPU there. `?GLUTTER_RENDERER=webgpu` still takes such an adapter, with a warning in the log.
- **Speed.** In Chromium on the owner's machine `examples/game3d` draws at the browser's rate on WebGL 2 and `examples/cad` orbits in 9 to 10 ms a frame, inside 60 frames a second. `glutter-web perf -drag x,y` measures a view that draws only while it is dragged. On WebGPU a frame of `examples/game3d` takes 3 ms of the main thread instead of 8 ms, and a debug build draws 120 frames a second instead of 16.
- **Fixed:** the coverage atlas of the 2D renderer never dropped a tile that covers nothing, so a view whose shapes change at every frame (the view cube of `cad` as it turns) grew it for as long as the app ran, on every platform; it now keeps at most 16,384 of them. On WebGL the 2D renderer no longer asks `getError` after each upload, a round trip to the browser's GPU process.

**What is new in 1.17.** Release builds by default, and the Linux run of 1.13 to 1.16.
- **Fixed** (1.17.19): an app that lives in the system tray keeps its icon up to date while its window is hidden. With every window hidden (`SetHidden(true)`) the platform gives no frame, and a `SetState` built nothing, so a `SystemTray` kept the tooltip and the menu of the moment the window was hidden. The tree is now built, laid out and painted without the platform when the app hid its windows itself (tickers and animations still wait for a window). `IsMinimized()` is true right after `SetMinimized(true)` also when the window had the focus, as it has when its close button was just clicked (it answered no, and on Wayland, which does not say when a window is minimized, it went on answering no), until the window is shown again. In tests, `gluttertest`'s `FakeDesktop.DisableNotifications()` makes a desktop without notifications (`ShowNotification` fails with `NotificationsUnavailable`), and `Pump` gives no platform frame while every window is hidden, as a desktop does.
- **Fixed** (1.17.18): an app that draws with Metal no longer ends at its start on a real iPhone or iPad. The swap chain gave its `CAMetalLayer` an autoresizing mask, which the iOS Simulator takes and a real device refuses with `NSInvalidArgumentException`; on iOS the layer now takes the view's bounds at each configure (when the view turns, too), and only macOS sets the mask.
- **Fixed** (1.17.17): `gluttertest`'s `Screenshot` and `MatchesGolden` show the main window (the implicit view) while other windows of a `WindowManager` are open; they showed the window that drew last. `ScreenshotView(view)` and `MatchesViewGolden(view, name)` take the golden of another window, by the ID of its controller's `RootView`: `ts.MatchesViewGolden(report.RootView().ViewID(), "report_window")`.
- **New** (1.17.16): `desktop.TrayAvailable(ctx, bc)` says whether the desktop shows tray icons, so an app can say "no tray on this desktop" (and turn off its tray setting) before it places a `SystemTray`. On Linux it is whether a StatusNotifierWatcher runs on the session bus (KDE Plasma, XFCE, Cinnamon; GNOME only with the AppIndicator extension), false without a session bus; it is true on Windows and macOS and false on Android, iOS and the web. Call it from a goroutine, as the other calls of `desktop`. The tag of the tray's error is exported, so an app matches it without its text: `errors.Is(err, &errors.Error{Tag: desktop.TagTrayUnavailable})`. In tests, `gluttertest`'s `FakeDesktop.DisableTray()` makes a desktop without a tray: `TrayAvailable` answers false and a tray reports `TagTrayUnavailable`.

```go
package main

import (
	"context"

	"github.com/rm4n0s/glutter/desktop"
	m "github.com/rm4n0s/glutter/material"
)

type Settings struct{ m.StatefulWidget }

func (w *Settings) CreateState() m.State { return &settingsState{} }

type settingsState struct {
	m.StateOf[*Settings]
	noTray bool // the switch of the tray is off: this desktop shows no tray icons
}

func (s *settingsState) InitState() {
	bc := s.Context()
	var shown bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		shown, err = desktop.TrayAvailable(ctx, bc) // it waits for the bus: not on the UI thread
		return err
	}, func(err error) {
		s.SetState(func() { s.noTray = err != nil || !shown })
	})
}

func (s *settingsState) Build(bc m.BuildContext) m.Widget {
	if s.noTray {
		return m.NewText("This desktop shows no tray icons")
	}
	return m.NewText("Keep running in the tray")
}

func main() {}
```
- **Changed** (1.17.15): an error that `State.GoErr` cannot hand to `done` is no longer lost. When `done` is `nil`, or the state was disposed before `done` could run (a screen that was closed while its work ran), a non-nil error of the work is reported once to the app's error reporter (`RunAppOpts.ErrorReporter`, which logs it by default) as an error with the tag `GoErrUndelivered` (`m.TagGoErrUndelivered`). Its `OriginalErr` is the error of the work, and its metadata has `state`, `reason` (`"no callback"` or `"disposed"`), `originalTag` and `originalRoute`; `errors.All(err)` gives the report and then the original error with its own tag and whole route. It is no panic (its tag is not `CallbackPanicked`, and `foundation.IsRecoveredPanic` is false), so a reporter that ends the program on a crash must log it instead. Work that ended with the cancellation of the state's context (`context.Canceled`, or the cause of the context, however it is wrapped) is not reported, and a nil error never is. Without an error reporter the report panics, as the error of a build owner does. Nothing else of `GoErr` changes; `FutureBuilder` uses it, so a future that fails with a real error after its widget was disposed is now reported. A `gluttertest` test that expects such an error takes it with `TakeError()`. The functions that give up when their context ends now keep its error as the cause on every platform (the Android and web `OpenURI`, the Android notifications and audio permission, the web clipboard writes, the `xdg-open` run of `OpenURI`), so `errors.Is(err, context.Canceled)` finds the cancellation ([the guide](docs/GUIDE.md#8-asynchronous-data)).
- **New** (1.17.14): `State.GoErr(fn func(ctx context.Context) error, done func(err error))` is `State.Go` for work that returns an error. It calls `errors.Async` for you, so the route of an `*errors.Error` that `fn` returns goes on with the method that called `GoErr` (`screenState.unlock->StateOf[...].GoErr->StateOf[...].GoErr.func1->...->Unlock->...Tag`) instead of starting at the goroutine, and it calls `done` with the error on the UI thread, where you show or log it and call `SetState`. `done` is not called when the state was disposed meanwhile, and a panic in `fn` or in `done` is reported as `CallbackPanicked`, as in `State.Go`. `State.Go` is unchanged. Glutter's `FutureBuilder` uses it, so the route of its future's error has the two frames of `GoErr` after `futureBuilderState.subscribe` ([the guide](docs/GUIDE.md#8-asynchronous-data)).
- **Fixed** (1.17.14): `go.mod` has the line `toolchain go1.27.4`, so that Glutter's own builds and checks use the Go release that fixes GO-2026-6859 (`net/http`, a crash of an HTTP/1 server through `MaxBytesReader`; the `svg` network loader, `glutter-web serve` and the web tests use `net/http`). It is a library: the `go` line is still 1.27, and an app builds with the Go of its own `go.mod`; use Go 1.27.4 or newer. No module that Glutter requires changed.
- **Changed** (1.17.13): Glutter makes its errors with `github.com/rm4n0s/errors` v0.3.1 (v0.2.0 before). An error that one of the library's goroutines makes now has the route of the call that started the work, as if nothing ran in between: an image that cannot be read is `...->FileImage.LoadImage->FileImage.LoadImage.func1.ImageFileReadFailed` after the functions that resolved it, where its route was the goroutine's alone, and so are an SVG that does not load and the error of a `FutureBuilder`'s future (the build that asked for them), a tray without a session bus, the bus error behind every `…Unavailable` of `desktop`, a clipboard read that fails or times out (Wayland, Windows, the web, iOS), and on Windows a file dialog, `OpenURI`, a notification, the gamepad monitor and an audio device that does not open. A test that matches the end of a route with `HasRoute` passes as before. Routes no longer have frames of the Go runtime (`goexit`). The library now re-exports `errors.Join`, and `errors.All(err)` returns every tagged error of an error and its causes, such as the bus's `DBusConnectFailed` behind `TrayUnavailable`. A goroutine that you start from a `State` gets the same with `State.GoErr` (1.17.14), and one that no `State` starts hands its work off with `errors.Async` ([the guide](docs/GUIDE.md#8-asynchronous-data)).
- **New** (1.17.11): on macOS the system's requests to open a link or a file reach the app: `WidgetsBindingOf(bc).PlatformDispatcher().AddOpenRequestListener(func(r ui.OpenRequest) { ... })` gets the URLs of a scheme the app handles (a click on a magnet link) and the paths of the files of its types (a double click in the Finder, a drop on the Dock icon), also the ones that started the app, which macOS never gives as arguments. `glutter-macos build -url-scheme magnet -doc-type "BitTorrent file=torrent"` writes the plist's `CFBundleURLTypes` and `CFBundleDocumentTypes`. A test sends one with `tester.SendOpenRequest`. Found by Theatro.
- **Fixed** (1.17.12): a motion of the mouse that does not move it makes no hover. GNOME's compositor sends such motions while the window under a mouse that stays redraws, and Windows sends `WM_MOUSEMOVE` when a window under it changes, so a widget that redraws all the time (a video) got a stream of hovers with a delta of 0 and could not tell that the mouse had stopped. Wayland, Windows, macOS and the web now drop such a hover, as Flutter's engine does (X11, Android and iOS already did). Found by Theatro.
- **New** (1.17.10): `ui.WindowAction` has a `Token`: a window activated with the `XDG_ACTIVATION_TOKEN` (Wayland) or `DESKTOP_STARTUP_ID` (X11) of another process, such as the second instance of a single-instance app that hands its work to the running one, gets the focus on a desktop that prevents focus stealing; a token of the app's own carries no recent input of the user. Read the variable before `RunApp`, which removes `XDG_ACTIVATION_TOKEN` from the environment. Found by Theatro.
- **New** (1.17.10): `gluttertest`'s `FakeDesktop` answers `desktop.OpenURI`: `OpenedURIs()` lists the URIs the app opened, `SetOpenURIAnswer` makes the portal open, cancel or fail, and `DisableOpenURI` takes it away. A test's `OpenURI` no longer falls back to `xdg-open`, which could open the developer's browser. Found by Theatro.
- **New** (1.17.10): `gluttertest`'s `FakeDesktop.FileChoosers()` tells a test what the app asked of each file dialog: the folder it opens in, the filters, the title, whether it chooses folders or several files, the names to save. Found by Theatro.
- **Faster** (1.17.9): the layout, resize and paint of a render object no longer build a string for an error report that is never made, and the dispatch of a pointer event no longer describes every widget under the pointer: a frame of the render-tree benchmark makes half the allocations it did (a scroll frame of 150 pictures spent a quarter of its time on that string). Found by Fishball.
- **Fixed** (1.17.8): `glutter-macos build` builds an app that needs cgo (`CGO_ENABLED=1` in the environment is kept; it was always 0), signs with a keychain identity (`-sign "Developer ID Application: …"`; ad hoc without it), and takes the bundle's minimum macOS (`-min-macos 14.0`), which also goes to the compiler and the linker, so the executable never needs a newer macOS than its plist says. The minimum is macOS 13, not 12: Go 1.27 links every executable for 13.0. Found by mardp.
- **Fixed** (1.17.8): on macOS a logout, restart or shutdown is no longer stopped by a Glutter app that quits: Glutter answers the system's quit event itself and says "cancelled" only when the app refuses. While the app answers a request to exit, `PlatformDispatcher.ExitRequestReason` says whether it is the close button, the app's Quit or the end of the session (`ui.AppExitReason`), so an app that hides to the tray on the close button quits at a logout. Found by mardp.
- **Clearer** (1.17.8): `gluttertest`'s `FakeDesktop` replaces the desktop of every platform, so a test of an app's tray, notifications or file dialogs can run as macOS or Windows; it never needed the Linux target platform. Found by mardp.
- **Fixed** (1.17.5): quitting an app on a Linux desktop with IBus no longer logs "closing the input method failed". The private bus of IBus was closed as soon as the input method's context ended, before its input context was destroyed, and the input context was destroyed through an interface IBus does not declare it on (the IBus portal refused it). Found by Emetos.
- **Fixed** (1.17.5): in `gluttertest`, `TestGesture.Up` and `Cancel` send the event with no button down, as every platform and Flutter's `TestPointer` do; they kept the buttons of the press, so a test of code that reads the button of a release saw what no desktop sends. On iOS the release of a mouse or trackpad click on an iPad has no button down either. Found by Emetos.
- **Fixed** (1.17.7): on a Mac (and in the iOS Simulator), a test of `gluttertest` that chose no platform runs as Linux in a release build too, as it does in a debug build: since 1.17 made a plain build a release build, the pin of the platform was left out of the default test run, and the tests of `widgets`, `material` and the examples saw macOS. `foundation.DefaultTargetPlatform` reads the platform that `gluttertest` sets in every build mode.
- **Fixed** (1.17.6): the software renderer keeps the mipmaps of a picture it scales down from one frame to the next, as the GPU renderers keep their textures, and makes only the levels a draw needs; it made them again in every frame, so a spinner over a picture cost about 5 ms and 1.3 MB of garbage a frame. On every platform's software renderer (Linux, macOS, iOS, Windows, Android, the web) and in `offscreen.Surface`. Found by Fishball.
- **Fixed** (1.17.4): a frame with many shadows no longer stops the app. Each shadow puts the mask of its path in the GPU renderer's coverage atlas, and a screen of panels and cards with elevation needed more of it at once than its 8 pages: the frame failed with `AtlasFull` and `RunApp` returned. The atlas now grows for such a frame (up to 32 pages, freed when a frame no longer needs them), and a shape that still has no room is left out and logged once; a full atlas is never an error of a frame. Found by Fishball.
- **Faster** (1.17.3), in the software renderer and so in `offscreen` views and in windows without a GPU, with the same pixels: a clip to a rectangle on whole pixels (every viewport, every `ClipRect`) and a fill of one no longer make a coverage mask (a frame of rectangular clips at 1920x1080 took 101 ms and 150 MB, and takes 4 ms and 57 KB), and a frame redraws only what changed in a layer that was painted again, not the whole layer: a rebuild that paints the same redraws nothing, and a typed character redraws its row. `RenderDecoratedBox` (so `Container` and `DecoratedBox`) no longer paints again for a decoration that equals the one it has (`painting.DecorationsEqual`), as in Flutter. Found by Emetos.
- **Fixed** (1.17.2): the first tap on a button beside a focused text field, inside a scroll view (the content of an `AlertDialog` that scrolls), is no longer lost when it comes less than 100 ms after the field got the focus or a key. Showing the caret asked a scroll view that could not scroll to animate past its edge, and a scrollable ignores pointers while it animates; `ShowOnScreen` now clamps to the scroll extents, as Flutter does (`ViewportOffset` has `MoveTo`).
- **Fixed** (1.17.1): `gluttertest.BySemanticsLabel` and `BySemanticsLabelMatching` find the same elements in a release build (a test run without tags) as in a debug build; they found nothing there, so a test that looked for a label failed and one that checked that a label was gone passed without looking. `RenderObjectBase.SemanticsNode` is the node of a render object in every build mode (`DebugSemantics` stays debug-only, as in Flutter).
- **A plain `go build`, `go run` or `go install` is a release build** (`foundation.ReleaseMode`): no asserts, no diagnostics, no `GLUTTER_DEV_*` hooks. `-tags debug_mode` makes a debug build, and the tag `glutter_release` is gone (a build that still passes it is a release build, as before). The tools build release builds unless given `-debug`, which replaces `-release`; their `shot` builds a debug build. `glutter-android` signs a store APK, not debuggable, when given `-key` and `-cert`, and otherwise the debug key, debuggable, as before.
- **Fixed on Linux**, found by running there what was built on a Mac: a HID pad (PlayStation, Switch Pro, a Bluetooth Xbox pad) that was asked to rumble at once after it was added was not found; a pad unplugged during the first look at `/dev/input`, when inotify is not there, was kept; and `glutter-windows shot -screen` captured the screen before Wine had drawn the window.

**What is new in 1.16.** macOS, used for real.
- **An app that draws its own title bar keeps the Mac's window buttons** (1.16.2). With `DecorationsApp` and `WindowDecoration`, macOS shows its red, yellow and green buttons at the left of your bar, centered in its height, and `WindowDecoration` draws no buttons, border or resize strips of its own there: the bar starts after them, so nothing of yours is under them. `ui.WindowInfo.SystemButtons` is the area they take (empty on the other platforms and where the system draws the title bar), for a bar you draw yourself.
- **A Mac that is used from another computer** (1.16.3). The view's `CADisplayLink` gives no tick to a window on a display that is asleep, which is how a Mac looks through Screen Sharing with its own monitor off: an app drew its first frame and then nothing, and no click did anything. The link is watched now, and a `CVDisplayLink` takes over while it is silent. A mouse that leaves the window and comes back is added again before its next event, as Flutter's embedder does.
- **Less memory on macOS and iOS** (1.16.0). The system font is a variable font of 7.8 MB, and its `gvar` deltas were unpacked for every glyph when the first text was drawn (31 MB). They are read a glyph at a time now: the counter's footprint went from 121 MB to 78 MB and its resident memory from 193 MB to 139 MB ([docs/PERFORMANCE.md](docs/PERFORMANCE.md), "macOS memory").
- **Three more accessibility switches** (1.16.0): Reduce Transparency, Differentiate Without Color and On/Off Labels of macOS and iOS reach the framework (`MediaQueryReduceTransparencyOf`, `MediaQueryDifferentiateWithoutColorOf`, `MediaQueryOnOffSwitchLabelsOf`), and the Cupertino bars and popups become opaque, without their blur, under Reduce Transparency.
- **A generic pad rumbles on macOS** (1.16.0) through the Force Feedback framework, as SDL's does. No such pad was connected to the Mac this was written on, so it is tested against a fake of the framework only.
- **Fixed** (1.16.1): a `Post` from a goroutine that outlives the app crashed a macOS app at exit; it is dropped now, as on Linux.
- **Safari** (1.16.5): the browser tests ran in Safari for the first time ("Browsers" below says what passed and what was not tested), and two bugs they found are fixed: in a text field of a web app on a Mac, an iPhone or an iPad, Command+V is left to the browser, which pastes without the "Paste" button that a clipboard read makes Safari show; and the A button of a gamepad activates the focused widget on macOS and iOS too, natively and in the browser (the D-pad moved the focus there and A did nothing).
- **Fixed** (1.16.4): `PopupMenuButton` calls `OnSelected` and `OnCanceled` after the menu's route has been popped, so they can open a dialog or push a page (it reported `NavigatorLocked` before); and text whose font family nothing has (`monospace` in a widget test, a name that is not installed) is drawn with the bundled Roboto and no longer laid out empty.

**What is new in 1.14.** The Cupertino look.
- **Package `cupertino`**: Flutter's `cupertino` library, file by file, drawn the same on every platform: `CupertinoApp`, the page route with the parallax slide and the back swipe, sheets, popups and dialogs, the tab scaffold, the navigation bars with the large title that collapses and flies between routes, the controls, the text and search fields and form rows, list sections and tiles, the expansion tile, the pull to refresh, alert dialogs, action sheets, context menus and menu anchors, the pickers, the scrollbar, text selection with its handles, toolbars and magnifier, `CupertinoColors` and `CupertinoDynamicColor`, and `CupertinoIcons`. San Francisco is used on macOS (and iOS) through Core Text and is never bundled; elsewhere the default font draws.
- **Material's adaptive widgets** are Flutter's: the switch, checkbox, radio, slider, progress and refresh indicators, scrollbar, alert dialog, list tiles, page transitions, text field, text selection toolbar and magnifier take the Cupertino look when the theme's platform is iOS or macOS, and `Theme` gives its subtree a `CupertinoTheme` made from the Material one. Chapter 24 of [docs/GUIDE.md](docs/GUIDE.md) shows them.

**What is new in 1.15.1.** Gamepads start when they are wanted.
- **The gamepad service can be turned off and no longer writes to pads on its own.** `RunAppOpts.Gamepads` is `"auto"` (the default: a pad moves the focus, as before, but the service only reads the pads until the app uses package `gamepad`, so the light bar, the enhanced mode and the other HID writes happen only for an app that wants them), `"ondemand"` (nothing starts until the app uses the package) or `"off"` (no goroutine, no watch on `/dev/input`, no device opened, no pad key events); `GLUTTER_GAMEPADS` overrides it for one run. See chapter 20 of [docs/GUIDE.md](docs/GUIDE.md).

**What is new in 1.15.** iOS.
- **iOS** (the "iOS" section below): UIKit and Metal, on the Simulator and on a device, from iOS 15: touch, the Pencil, the pointer and hardware keyboards, the soft keyboard and input methods, the pasteboard, haptics, notifications, the spell checker, VoiceOver and Dynamic Type, game controllers, audio with the audio session, Core Motion, and `glutter-ios`, which makes a signed `.app`. Every example but `multiwindow` and `tray` draws on the Simulator. Unlike every other target, iOS needs cgo (the Go linker has to link UIKit with Xcode's clang): the library stays cgo-free, and the cgo is in the `internal/platform/ios` files that end in `_ios.go`.

**What is new in 1.13.** macOS.
- **macOS** (the "macOS" section below): AppKit and Metal through purego, no cgo, on Apple silicon and Intel, from macOS 13: windows and several windows, the mouse, trackpad and tablets, the keyboard and input methods, the pasteboard, menus, drag and drop, the tray, notifications, file dialogs, VoiceOver, gamepads, audio, the `gpu` package and the 3D view on Metal, and `glutter-macos`, which makes a signed `.app`. Every example draws on a Mac.

**What is new in 1.12.** Linux without a GPU.
- **The `soft` renderer on Linux.** `GLUTTER_RENDERER=soft` draws the app on the CPU into the window's shared memory (`wl_shm` on Wayland, MIT-SHM on X11, `XPutImage` over a remote display or with `GLUTTER_X11_NOSHM=1`) and rasterizes and sends only the rectangles that changed. In a virtual machine whose OpenGL is llvmpipe, OpenGL rasterizes the whole window for every frame.
- **`auto` chooses it when there is no GPU.** Vulkan first, then OpenGL ES, then `soft`; OpenGL ES gives up when its `GL_RENDERER` is llvmpipe, softpipe, swrast, a software rasterizer or SwiftShader, and the log says which string decided. A name (`GLUTTER_RENDERER=gles`) is never second-guessed. An X11 window made for `soft` never initializes EGL, so Mesa's `DRI3 error` line does not appear.
- **Speed.** An idle editor with a blinking caret takes about 4 ms of CPU for each second with `soft` on Wayland and X11, against 190 to 460 ms with OpenGL ES on llvmpipe (`docs/PERFORMANCE.md`).
- **Fixes.** The event loop of Linux no longer starves the display connection, the posted functions and the input when frames take longer than the display's interval (it ran the timers that a frame set for "at once" one after the other), which also helped OpenGL ES on a rasterizer on the CPU.

**What is new in 1.11.** Games.
- **The package `gamepad`.** `gamepad.Of(bc).Pads()` (or `AppendPads`, which allocates nothing) gives the connected pads, each with the same buttons and axes whatever it is (Xbox, PlayStation, Switch, generic), from SDL 3's table of mappings and your own lines; listeners and the state to poll; rumble, lights, battery, touchpads and sensors where the pad has them. Linux (evdev, hotplug, force feedback), Windows (XInput and Raw Input HID), browsers and Android. The pads also make key events (the D-pad is the arrows, A activates the focused widget, Start is `GameButtonStart`), so a Material menu works with a pad and no code of yours.
- **The package `audio`.** Playback and capture devices (PulseAudio and ALSA, WASAPI, AAudio, Web Audio) with streams of any rate, channel count and speed that are converted and mixed for you, callback streams, WAV files in `audio/wav`, and a device that follows the system's default. `sensors` gives a phone's or a pad's accelerometer and gyroscope; browsers vibrate for haptic feedback.
- **Models and materials.** `model/gltf` (`.gltf` and `.glb`, the common extensions, meshopt), `model/ply` and `model/threemf` load into `model.Model`; `viewport3d` draws PBR metallic-roughness materials with image-based lighting, a shadow, tone mapping, skins, morph targets and animations, and point clouds with colors.
- **`examples/game3d`.** Coin Run uses all of them: a skinned character in a glTF level, played with a pad, the keyboard, a locked mouse or touch, with music, effects, rumble and a pause menu. Its guide chapter is "A game, from the pieces".
- **Speed and memory.** A pad button reaches the app in the next frame; the output latency on PulseAudio is about 19 ms; the renderer draws the example's frame at 1920x1080 with 4x multisampling at about 700 frames a second on a Radeon RX 6800M; a steady frame of the 3D view, the pads and the audio allocates nothing; pads connected and removed 1,000 times, streams opened and closed 1,000 times and a level loaded 100 times leave the heap flat. **One target is not met:** in ten-minute recordings of a test tone the null sink's monitor had one or two glitches of 128 frames while the UI drew (`docs/PERFORMANCE.md`, "Games"); the cause is not found.
- **Fixes.** The loop of the Windows platform no longer starves when frames take longer than the display's interval (an app now ends when asked, even over a software rasterizer), and a pad's listeners are no longer copied for each event.

**What is new in 1.10.** The GPU and 3D.
- **The package `gpu`.** The device of the renderer (`gpu.DeviceOf`, `gpu.OnDevice`) with buffers, textures, samplers, shader modules (made from your WGSL by `glutter-gen gpushaders`), render and compute pipelines, bind groups, command encoders, indirect draws, copies and read-back, on Vulkan, Direct3D 12 and WebGPU. `gpu.NewView` is a widget with a render target of its own (depth, 4x multisampling, `RGBA16Float`) that your function draws into; it is shown in the widget tree with no copy and draws only when it changes. `examples/gpu-triangle` is a lit cube drawn this way.
- **A locked pointer** for a game or a 3D view: `widgets.PointerLock` on Linux (Wayland and X11), Windows, the web and Android.
- **`vecmath`, `viewport3d` and `model`.** A 3D view with a camera and its navigation (orbit, pan, zoom, the standard views; a mouse, touch, a trackpad, keys), meshes, materials, lines, points and the edges of a model, four display modes, section planes with caps, picking and selection, a grid, axes, a view cube and widgets anchored to points of the scene. Matrices are `float64` on the CPU and `float32` relative to the eye on the GPU, so a part 50 km from the origin keeps its 0.1 mm. `model/stl` and `model/obj` read STL and OBJ files (a million triangles in 137 ms and 0.64 s), and `viewport3d.Upload` makes a scene of them. `examples/cad` is a viewer that opens a file, cuts a section, picks a face and measures a distance.
- **Speed and memory.** A steady frame allocates nothing; a million triangles with edges draw at about 400 frames a second on a Radeon RX 6800M with 0.12 ms of CPU; 10,000 items of one mesh cost under a millisecond. 10,000 items that each have a mesh of their own cost about 20 ms (see `docs/PERFORMANCE.md`). A model opened and closed, a view resized and a device lost leave the heap flat.
- **A fix:** a `gpu.View` whose device was lost now draws again on the new one (its `OnDispose` for the lost device ran after the `OnInit` of the new one).

**What is new in 1.9.9.** A fix for Emetos: a `SliverVariedExtentList` (or a `ListView` with `ItemExtentBuilder`) and a `TreeSliver` remember the heights their builder gave, so a list of 100,000 rows of different heights jumps to its end in about a millisecond instead of 40 to 60, and lands on the last row. The builder must give the same heights until the list is rebuilt.

**What is new in 1.9.8.** A fix for Emetos: `RunAppContext(ctx, app)` (and `RunWidgetContext`) ends the app when the context ends, with the same clean exit as a closed window. With `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`, the app closes on Ctrl+C or when it is told to terminate.

**What is new in 1.9.7.** Four fixes for Emetos:
- **Input:** a frame that handles a key or a click no longer asks for a second frame that draws nothing, so a held key types at the full repeat rate.
- **Key repeat:** on Wayland a held key repeats at the compositor's rate; a slow frame no longer slows the repeats that follow.
- **Clipboard:** `services.ClipboardData` has an `HTML` field (`services.ClipboardKTextHTML`): copy formatted text next to the plain text, and a rich editor pastes it formatted. It works on Linux, Windows, the web and Android.
- **Text fields:** when the text of a scrolled field gets shorter, the field shows the end of the text at once instead of springing back over a second.

**What is new in 1.9.6.** A fix for Emetos: a button's `TextStyle` (from `FilledButtonStyleFrom`, `OutlinedButtonStyleFrom` or `TextButtonStyleFrom`, on the button or its theme) is merged with the default label style. A style that gives only a size or a weight keeps the theme's font and the foreground color; before, the label could vanish.

**What is new in 1.9.5.** Two more for Emetos:
- **Focus:** a focus node that leaves the tree while it has the focus tells its listeners, once, that it lost it. Give a `Focus` a `FocusNode` you own and listen to it to know when a focused widget went away.
- **Glyphs:** `PlatformDispatcher.FontMetrics(style)` measures a font (ascent, descent, line height, the width of "0") without a paragraph, and `offscreen.NewGlyphSheet` rasterizes glyphs into one image with each glyph's place and metrics, for a grid drawn with a single `DrawAtlas` (a terminal, for example).

**What is new in 1.9.4.** A fix for 1.9.3's faster UI-thread check: it could take a background goroutine for the UI thread once the goroutine that drove the UI had ended (a test's subtest, for example), and that goroutine's `SetState` then ran at once instead of being posted. The check now uses the goroutine's number, which is never reused, and still takes a few nanoseconds.

**What is new in 1.9.3.** Two more fixes for Emetos:
- **Keys:** the focus manager's early and late key handlers also see the keys that arrive while nothing has the focus, for example in the frames between a closed tab and the next one taking the focus. An app can claim a key before any focused widget with one early handler.
- **Faster debug builds:** the check that a call comes from the UI goroutine takes about 2 nanoseconds instead of 4 to 33 microseconds. Debug builds ran it each time something was marked for rebuild; it also ran in every `SetState`, in all builds.

**What is new in 1.9.2.** Fixes for an app built on Glutter (Emetos):
- **Lists:**
  - `MaintainVisibleContentPosition` in `ListViewOpts` (and the list slivers' options): rows inserted before the one the user reads no longer push it away, as in a chat or a live log. At the start, the list still follows the newest row.
  - `EstimateItemOffsets`: a jump far into a long list of items of different heights builds one window of items, not every item in between.
- **`offscreen.View`:** a view can have a clipboard of its own (`ViewOpts.Clipboard`), follows the app's platform configuration, and has a window (`ViewOpts.Window`, `View.SetWindow`). `SetSize` keeps the rest of its configuration.
- **Gestures:** a gesture arena no longer panics when a pointer goes down again before its arena is resolved, and it resolves in the order Flutter does. Each press on Linux gets a new pointer id.
- **Renderers:** they skip what lies outside the clip. A frame in which only the caret blinks allocates tens of kilobytes, not megabytes that grow with the text.
- **Text fields:** a field mounted again with the focus takes keys, and the caret of an obscured field sits on the right bullet.
- **Memory:** eight memory leaks fixed. The largest kept every frame an app had repainted alive, about 40 KB for each page pushed. Tests now check that the live heap stays flat while an app runs. The undo history of a text field keeps at most 1,000 steps and 16 MB of text.
- **Other:**
  - unplugging the last Wayland keyboard no longer logs an error;
  - programs no longer link the `testing` package.

**What is new in 1.8.1 to 1.8.3.**
- **1.8.1:** `ErrorBoundary`. When anything below it fails to build, it shows a fallback in place of its whole child,
  in the same frame. It is told about the error before the app's error reporter ([the guide](docs/GUIDE.md#12-a-widget-that-fails)).
- **1.8.2:** `WindowDecoration` lays out its `Actions` first, then its `Leading` widgets, which may take all the room that
  is left, and gives the title the rest. Tabs in the title bar no longer need the bar's sizes copied into the app.
- **1.8.3:** a line that ends with an ellipsis keeps every character that fits before it, as in Flutter. A long word
  with no place to break no longer leaves only the `…`.

## From Flutter to Glutter

| Flutter | Glutter |
|---|---|
| `Text('hi')` | `m.NewText("hi")` |
| `Padding(padding: EdgeInsets.all(8), child: c)` | `m.NewPadding(m.NewEdgeInsetsAll(8), c)` |
| `Container(width: 100, color: Colors.blue, child: c)` | `m.NewContainer(c, m.ContainerOpts{Width: m.Some(100.0), Color: m.Some(m.Colors.Blue.Primary)})` |
| `ListView.builder(itemBuilder: ...)` | `m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {...})` |
| `Theme.of(context)` | `m.ThemeOf(bc)` |
| `Navigator.push(context, route)` | `m.NavigatorPush(bc, route)`; the result comes from a channel |
| `MainAxisAlignment.center` | `m.MainAxisAlignmentCenter` |
| `Icons.add` | `m.Icons.Add()` |
| `setState(() {...})` | `s.SetState(func() {...})` |
| `Future`, `await` | `func(ctx context.Context) (T, error)`, goroutines, `State.Go` |

The required parameters are positional (`child` and `children` last), the optional ones are
fields of a trailing `XOpts` struct, a nullable parameter is `m.Some(v)`, and the zero value of
an enum, `XUnspecified`, means the widget's default. The rules are in
[SPEC §12](docs/SPEC.md#12-api-conventions-flutter--go), every difference from Flutter is in
§12.10, and [docs/GUIDE.md](docs/GUIDE.md) shows eleven things side by side in Dart and Go.

## What runs where

**Required** at run time:

- a Wayland compositor with `xdg_wm_base`, or an X server
- a GPU driver: **either** Vulkan 1.3 (or 1.1 with dynamic rendering and synchronization 2;
  `libvulkan.so.1` and a driver such as Mesa's RADV, ANV or NVK, or NVIDIA's), **or** an EGL driver
  with OpenGL ES 3.0 (Mesa 20 or newer, NVIDIA through glvnd, or llvmpipe). Glutter uses Vulkan
  where it works and falls back to OpenGL ES where it does not, without being told
- the libraries that every Linux desktop has (Wayland, xkbcommon, libdecor where the
  compositor draws no title bars, EGL); a missing one is reported as a tagged error

**Optional**: a D-Bus session bus (file dialogs, notifications, the tray, settings, opening
URLs), xdg-desktop-portal and a backend, a StatusNotifierItem host for the tray, and
at-spi2-core for accessibility (screen readers such as Orca). SPEC §16 has the list.

`GLUTTER_BACKEND=x11|wayland` chooses the backend; the default is Wayland when it is there.
`GLUTTER_RENDERER=auto|vulkan|gles|soft` chooses the renderer (`RunAppOpts.Renderer` does the same).
`soft` draws on the CPU into shared memory and redraws only what changed, which is the fast way on a
machine with no GPU (a virtual machine whose OpenGL is llvmpipe); on Wayland (`wl_shm`) and X11 (MIT-SHM,
or `XPutImage` on a remote display) it is there from 1.12. `GLUTTER_X11_NOSHM=1` turns MIT-SHM off, so
that the pixels go with `XPutImage`.
The default is `auto`: Vulkan first, then OpenGL ES when there is no Vulkan loader, no driver
that can present to the window, or only a software device (llvmpipe, lavapipe), and `soft` when
there is no GPU at all (the OpenGL ES context is Mesa's llvmpipe, softpipe or swrast, or there is no
OpenGL ES); each fallback is logged once at Info level with its error, and the error of OpenGL ES
names the string that decided. A name never falls back, and is the only way to use a
software Vulkan device. The log line `renderer chosen` names the renderer and the GPU. If the
GPU is lost, Glutter makes its resources again once and draws the frame again; a second loss
within ten seconds ends the app with `VulkanDeviceLost`. `GLUTTER_VULKAN_DEVICE=<index or part of
the name>` picks another Vulkan device, `GLUTTER_VULKAN_VALIDATION=1` turns on the validation layer,
and `GLUTTER_DAMAGE=0` and `GLUTTER_RASTER_CACHE=0` turn off the damage rectangles and the raster
cache of both renderers. What the GPU drivers compile (the program binaries of GLES, the pipeline cache of
Vulkan) is kept in `$XDG_CACHE_HOME/glutter/shaders` (`~/.cache/glutter/shaders`) so that a second start
compiles nothing; `GLUTTER_SHADER_CACHE=0` turns it off, and `GLUTTER_FRAME_STATS=1` logs the parts of the
start (the renderers tried, the GPU context, the shaders, the first frame).

## Web

Glutter runs in the browser too: `GOOS=js GOARCH=wasm` with the standard Go toolchain (no TinyGo).
Every example except `multiwindow` and `tray` builds and runs there (a page has no second window
and no tray).

```sh
go run ./cmd/glutter-web serve ./examples/gallery          # builds, serves at http://localhost:8080/
go run ./cmd/glutter-web build -o dist ./examples/counter   # a directory for any static server
go run ./cmd/glutter-web shot -browser firefox -o gallery.png ./examples/gallery
```

`build` writes `index.html` (the loader), `wasm_exec.js`, `app.wasm` and `app.wasm.gz`; it is a release
build, stripped with `-ldflags=-s -w` (`-debug` builds with `-tags debug_mode` instead). Serve the `.gz` with `Content-Encoding: gzip`
and `app.wasm` as `application/wasm`, which `glutter-web serve` does. The page needs no
configuration; `globalThis.glutterConfig.hostElement` (a CSS selector, set in `index.html`) puts the
view in an element instead of the whole page.

**Browsers.** Tried: Chromium 155 (WebGPU, WebGL 2) and Firefox 158 (WebGL 2; its WebGPU is off by
default on Linux), both on Fedora 44, with the browser tests of the repository. **Safari** 27.2 on macOS 27 (Apple
silicon) since 1.16.5: the same browser tests were run in it on 2026-11-11 (through a stand-in that opens each
test page in Safari; its WebDriver needs "Allow remote automation", which was off). All fourteen web examples
draw their first frame; the WebGPU renderer (what the page picks there) and the WebGL 2 renderer match the
software renderer on every proof scene, and the 3D scenes of `viewport3d` match theirs; pointer, wheel and key
input, the cursor, the context menu, text input with an input method, paste, copy, the host element, the
renderer names, notifications and opening a URI, and gamepads pass. Real clicks on the counter's button count
with all three renderers. Two bugs that only showed there are fixed in 1.16.5 (Command+V, and a gamepad's A
button on Apple systems). **Not tested in Safari**, because it wants a person for them: sound and the
microphone (Safari starts audio only after a real gesture, and the Mac had no microphone), motion sensors (a
Mac has none, and a script cannot make a `DeviceMotionEvent` there), a device pixel ratio of 2, the keyboard
of a real person, and what the WebGL 2 fallback looks like on the screen (its frames were read back, not
looked at); `docs/MANUAL-CHECKS.md` 42.1 lists those. A page in a background tab draws nothing until it is
shown, as in every browser. Other engines were not tried.

**Renderers.** The page tries WebGPU, then WebGL 2, then a software renderer on a 2D canvas, once, at the
first frame. From 1.18 the WebGL 2 renderer also gives package `gpu` a device, so the 3D view and
`gpu.View` draw there: `examples/gpu-triangle`, `examples/cad` and `examples/game3d` run in Firefox on Linux
and in Chrome without WebGPU (in headless Chromium 158 on the Radeon RX 6800M, `cad` orbiting draws 58 frames
a second on WebGL 2 and `game3d` 120, the browser's own rate; [docs/PERFORMANCE.md](docs/PERFORMANCE.md)
has the numbers). `?GLUTTER_RENDERER=webgpu|webgl|soft` in the page's address (or `RunAppOpts.Renderer`)
chooses one; a name never falls back, and a browser that cannot give it shows the error in the page. Any
query parameter that starts with `GLUTTER_` is the program's environment variable of that name. From 1.18
the page does not keep a WebGPU adapter that draws on the CPU (SwiftShader and the like): it goes on to
WebGL 2 and says why in the console; `?GLUTTER_RENDERER=webgpu` still uses such an adapter, with a warning.

**WebGPU in Chrome on Linux** is off by default. Switching on "Unsafe WebGPU" alone
(`chrome://flags/#enable-unsafe-webgpu`) gives SwiftShader, an adapter that draws on the CPU, which Glutter
passes over for WebGL 2. For WebGPU on the GPU switch on Vulkan as well (`chrome://flags/#enable-vulkan`),
or start Chrome with `--enable-unsafe-webgpu --enable-features=Vulkan --use-angle=vulkan`. The console's
`renderer chosen` line names the adapter.

**What the web lacks** (SPEC §3, §23): accessibility (no ARIA tree in 1.1), a second window or view on a
page, system fonts (the text uses the bundled Roboto and Material Icons and the fonts an app loads),
drag and drop out of the app, file dialogs, the tray, `KeepScreenOn`, and closing the page from the
app. Opening a link and notifications (without buttons) work. An app asks `foundation.IsWeb` where it
must differ; [docs/GUIDE.md](docs/GUIDE.md) has a note for Flutter web developers.

A release build of the counter is 36 MB of WebAssembly, 7.1 MB gzipped, and the gallery's is 58 MB, 10.5 MB gzipped (1.27).
The page also fetches the fonts of its first frame beside the program, at the same time: 1.9 MB gzipped.
[docs/PERFORMANCE.md](docs/PERFORMANCE.md) has the web numbers and the targets that are not met.

## Android

Glutter runs on Android 8.0 (API 26) and later, on arm64 and x86_64 (Android is the one target that uses cgo, for the NDK and the Java embedding, in one package; `CGO_ENABLED=0 go build ./...` still builds the library). An app is the same Go program: `GOOS=android` is chosen by the tool, and the result is an APK.

**What to install:** Go 1.27, the Android SDK (`ANDROID_HOME`) with `build-tools`, a `platforms/android-<level>` and the NDK (`sdkmanager "ndk;30.0.16248370"`; `ANDROID_NDK_HOME` or the newest `ndk/` under the SDK is used), and a Java runtime for `apksigner`. A missing piece is an error that names the `sdkmanager` package. A phone needs USB debugging; an emulator needs a system image.

```sh
go run ./cmd/glutter-android run ./examples/gallery            # builds, installs, starts, streams the log
go run ./cmd/glutter-android build -key key.pk8 -cert cert.pem -o gallery.apk ./examples/gallery
go run ./cmd/glutter-android shot -screen -o gallery.png ./examples/gallery
scripts/perf-android.sh -m                                      # sizes, start, CPU, frames, memory
```

`build` makes one APK for both ABIs (`-abi arm64` for one); the program is a stripped release build (`-debug` builds with `-tags debug_mode`), and the APK is signed with the debug key and debuggable unless `-key` and `-cert` are given, which make a store APK. `-env GLUTTER_X=v` (repeatable, on `run` and `shot`) reaches the app's environment as an intent extra, as the web's query parameters do. The app's `HOME` is its files directory, `slog` goes to `logcat` with the level as the priority (`adb logcat -s <app id>`), and `GLUTTER_RENDERER=vulkan|gles|soft` chooses the renderer (the default is Vulkan where the device's driver is good, then OpenGL ES, then the CPU).

**What works:** everything of the framework, Material 3, touch, stylus and mouse, the soft keyboard and input methods (composition, actions, the keyboard's height as `ViewInsets`), the clipboard, the back button and the predictive back gesture, the status and navigation bars, the system's fonts and emoji, TalkBack, system settings (dark mode, text size, languages, 24-hour clock, reduced motion), the overscroll glow and stretch, the text selection toolbar and magnifier, spell check, `desktop.OpenURI` and notifications.

**What Android lacks:** a second window or view (`multiwindow`), the tray (`tray`) and file dialogs, autofill, content that a keyboard inserts (stickers, GIFs), plugins and platform channels (call the NDK or Java through your own code, or use the standard library), and an Android App Bundle for Google Play (an APK only). SPEC §3 and §24 have the list and the reasons; [docs/GUIDE.md](docs/GUIDE.md) has a note for Flutter Android developers.

Every example except `multiwindow` and `tray` builds and runs on a phone (`examples/examples_test.go` builds them and a device test draws the first frame of each). The gallery keeps its list of pages in a drawer when the window is narrow. A release build of the counter is an APK of 26 MiB per ABI and the gallery 37 MiB; [docs/PERFORMANCE.md](docs/PERFORMANCE.md) has the numbers, the targets and what the emulator cannot measure.

## Windows

Glutter runs on Windows 10 (version 1809) and later, on amd64 and arm64, and it is the same Go program: `GOOS=windows CGO_ENABLED=0 go build` makes an `.exe` with no DLL next to it. Windows is called through the standard library's `syscall` (no cgo, no purego, no `golang.org/x/sys/windows`), frames are drawn with Direct3D 12 at feature level 11_0 (any GPU from about 2012, or WARP, which Windows has) and fall back to the software renderer drawn into the window with GDI, and the same shaders as the other targets are compiled to DXBC by Windows' own `d3dcompiler_47.dll`.

**What to install:** Go 1.27, and nothing else, on Windows or on any other OS (no C compiler, no SDK, no DLL to ship). To run on a PC an `.exe` needs nothing that Windows 10 or 11 does not have; a screen reader that uses UI Automation (Narrator, NVDA, JAWS) and an input method are optional. To try an app on **Linux**, install Wine (`sudo dnf install wine-core wine-cms`), a headless X server (`xorg-x11-server-Xvfb`) and Mesa's lavapipe (`mesa-vulkan-drivers`): Wine's Direct3D 12 is vkd3d on the host's Vulkan.

```sh
go run ./cmd/glutter-windows build -o gallery.exe ./examples/gallery          # an .exe with its manifest and icon
go run ./cmd/glutter-windows build -arch amd64,arm64 -o app.exe ./your/app   # app_amd64.exe and app_arm64.exe
go run ./cmd/glutter-windows run ./examples/gallery            # builds, then starts it (on Linux, under Wine)
go run ./cmd/glutter-windows shot -o gallery.png ./examples/gallery   # the frame the app draws
scripts/perf-windows.sh -m                                     # sizes, start, CPU, frames, memory (Wine's numbers)
```

**Running under Wine** (Linux): `run` and `shot` start Wine on your display, or on a headless X server with `-headless` (`shot` always does), with a private prefix in `.wine-test/prefix` of the checkout, so nothing of `~/.wine` is touched. The tests of the Windows code run there too: `scripts/test-windows.sh` and `go test -tags glutter_wine -p 1 ./examples` (every example draws its first frame with Direct3D 12). Wine is not Windows: its adapter is a made-up GeForce, its fonts are Liberation Sans, and it has no WARP, no debug layer, no real input methods and no DWM, so a PC is the last word (`docs/MANUAL-CHECKS.md`).

`build` puts the manifest (per-monitor DPI awareness v2, UTF-8, long paths, Common Controls 6), the icon (`-icon logo.png`) and the version information (`-version 1.2.3.4`, `-name`) into the `.exe`, in pure Go, and builds a GUI program (`-console` for a console one). `GLUTTER_RENDERER=auto|d3d12|soft` chooses the renderer, `GLUTTER_D3D12_ADAPTER=warp|<index>` the adapter, `GLUTTER_D3D12_DEBUG=1` the debug layer (Graphics Tools), and `GLUTTER_FRAME_STATS=1` logs the start and the frames. A GUI program has no console: start it from a terminal and its log shows there, otherwise it goes to `OutputDebugString`.

**What works:** everything of the framework, Material 3 with Segoe UI, the mouse, touch and pen, the keyboard (every layout, dead keys, AltGr), input methods through IMM32, the clipboard (text, files, images), the system's settings (dark mode, accent, text size, high contrast, reduced motion, caret blink), several windows, drag and drop (OLE), the tray, notifications, the common file dialogs, `desktop.OpenURI`, and screen readers through UI Automation.

**What Windows lacks:** notifications with buttons and a place in the notification center (a notification is a tray balloon with one action, a click: real toasts need a registered app identity), the snap layouts of the maximize button for an app that draws its own title bar (`WindowDecoration`; Aero Snap by dragging works), `DirectManipulation` (a precision touchpad scrolls by its wheel messages, without inertia of its own, and a pinch is Control plus wheel), TSF-only input (reconversion, the handwriting panel), the clipboard's primary selection, and plugins and platform channels (call Win32 through your own `syscall` code, or use the standard library). SPEC §25 has the list and the reasons; [docs/GUIDE.md](docs/GUIDE.md) has a note for Flutter Windows developers.

Every example builds for `windows/amd64` and `windows/arm64` and runs on Windows, `multiwindow` and `tray` included (`examples/examples_test.go` builds them, and a Wine test draws the first frame of each). A release build of the counter is an `.exe` of 25 MiB and the gallery 36 MiB (amd64); [docs/PERFORMANCE.md](docs/PERFORMANCE.md) has the numbers, which are Wine's and not a GPU's, and the targets that the owner still has to confirm on a PC.

## macOS

Glutter runs on macOS 13 (Ventura) and later, on Apple silicon and Intel, and it is the same Go program: `GOOS=darwin CGO_ENABLED=0 go build` makes a Mach-O file with no `.dylib` next to it. AppKit, Foundation, Core Foundation, Core Graphics, Core Text, QuartzCore, IOSurface, IOKit, Core Audio and Metal are called through purego and its `objc` package (no cgo, no Objective-C, no Xcode), frames are drawn with Metal (the same shaders as the other targets, compiled to Metal Shading Language by naga when Glutter is built) and fall back to the software renderer drawn into IOSurfaces.

**What to install:** Go 1.27, and nothing else, to build and run: `go run ./examples/counter` works on a Mac as it does on Linux. To make an app bundle, signed, you need the `codesign` that every Mac has; the Command Line Tools are enough, Xcode is not needed. To work on Glutter itself, `naga` 30.0.1 (`cargo install naga-cli --version 30.0.1`) makes the shaders again, and a clone of the repository runs the macOS checks of `docs/IMPLEMENTATION.md`.

```sh
go run ./cmd/glutter-macos build -o Gallery.app ./examples/gallery            # a signed bundle, with its plist and icon
go run ./cmd/glutter-macos build -universal -o App.app ./your/app    # one executable for arm64 and amd64
CGO_ENABLED=1 go run ./cmd/glutter-macos build -min-macos 14.0 -sign "Apple Development: You" ./your/app   # cgo, a later minimum, an identity
go run ./cmd/glutter-macos build -url-scheme magnet -doc-type "BitTorrent file=torrent" ./your/app   # the app opens magnet links and .torrent files
go run ./cmd/glutter-macos run ./examples/gallery                             # builds the bundle, starts it, shows its log
go run ./cmd/glutter-macos shot -bundle -o gallery.png ./examples/gallery     # the frame the app draws, with no screen recording
scripts/perf-macos.sh -m                                                      # size, start, CPU, frames, memory
```

`build` writes `<App>.app/Contents` with the `Info.plist` (the identifier from `-id`, the version, the minimum system, a high-resolution app, the microphone's usage string and any `-usage KEY=text`), the icon (`-icon logo.png`, a square PNG of at least 16 pixels, made into an `.icns`), and the executable (`-universal` writes one with two slices, in pure Go, no `lipo`), and signs the bundle ad hoc with `codesign`. `-hardened` turns the hardened runtime on, which a notarized app needs. **Signing with a Developer ID and notarization are yours**, not the tool's: [docs/GUIDE.md](docs/GUIDE.md) has the commands. An app that is only ad-hoc signed makes Gatekeeper warn about an unidentified developer when it was downloaded.

**What works:** everything of the framework, Material 3 with the system font, the mouse, the trackpad (scrolling with momentum, pinch, rotation) and tablets, the keyboard (every layout, dead keys, Cmd shortcuts), input methods (Chinese, Japanese and Korean), the pasteboard (text, HTML, files, images), the system's settings (dark mode, accent, text size, reduced motion, Reduce Transparency, Differentiate Without Color, On/Off Labels), several windows, full screen, the menu bar, a title bar of your own beside the system's window buttons (`WindowDecoration`), drag and drop with other apps, the tray (a status item), notifications from a bundle, file dialogs, VoiceOver (through `NSAccessibility`), gamepads (IOKit, with the HID drivers of PlayStation, Switch and Xbox pads, and the Force Feedback rumble of the others), audio playback and capture (Core Audio), the `gpu` package and the 3D view on Metal.

**What macOS lacks:** the pointer lock (`widgets.PointerLock`; `examples/game3d` is played there with the keyboard, a pad or the mouse without it), the Dock icon's menu and badge, motion sensors (there are none on a Mac but a pad's), plugins and platform channels (call AppKit through your own `objc` code, or use the standard library), an installer or notarization, and the Mac App Store's sandbox (an app that is sandboxed needs entitlements that the tool does not write). SPEC §29 has the list and the reasons; [docs/GUIDE.md](docs/GUIDE.md) has a note for Flutter macOS developers.

Every example builds as a signed bundle and draws its first frame with Metal (`examples/macos_test.go`, `-tags glutter_display`), `multiwindow` and `tray` included. A release build of the counter is an executable of 24 MiB for arm64 and the gallery 35 MiB; on the Apple M6 of [docs/PERFORMANCE.md](docs/PERFORMANCE.md) a warm start takes about 150 ms to the first frame, the gallery animates at the display's 120 frames a second with about 40% of a core, and an idle app uses no CPU. The resident memory is 139 MB for the counter and 159 MB for the gallery since 1.16 (it was 193 MB and 227 MB); what is left is the system's frameworks, Metal and the window's surfaces.

**A Mac you look at through Screen Sharing** (or any remote desktop, with its own monitor asleep) works since 1.16.3: the frames are paced by a `CVDisplayLink` while the view's `CADisplayLink` is silent. `GLUTTER_DISPLAYLINK=cv` or `ca` chooses one of the two by hand, to find out which one a problem belongs to.


## iOS

Glutter runs on iOS 15 and later, on the iPhone and the iPad, in the Simulator and on a device. It is the same Go program, with one difference from every other target: `GOOS=ios` needs cgo, because Go's external linker has to link the UIKit program with the `clang` of Xcode; a Glutter library file never contains `import "C"`, and only the `*_ios.go` files of `internal/platform/ios` do. UIKit, Core Animation, Metal, Core Text, Core Audio, Core Motion, Game Controller, Core Haptics and User Notifications are called through purego and its `objc` package, and frames are drawn with Metal (the same shaders as the other targets) into a `CAMetalLayer`.

**What to install:** Go 1.27 and the full Xcode (not only the Command Line Tools: the iOS SDK and the Simulator's runtime are in it; `xcode-select -s /Applications/Xcode.app/Contents/Developer`). To run on a device, an Apple Developer team and a provisioning profile.

```sh
go run ./cmd/glutter-ios run ./examples/gallery                              # builds for the Simulator, installs, launches, shows the log
go run ./cmd/glutter-ios run -device ipad ./examples/gallery                 # the same on an iPad Simulator
go run ./cmd/glutter-ios shot -o gallery.png ./examples/gallery              # the frame the app draws, with no screen capture
go run ./cmd/glutter-ios build -sim -o Gallery.app ./examples/gallery        # a bundle for the Simulator, signed ad hoc
go run ./cmd/glutter-ios build -team ABCDE12345 -profile app.mobileprovision -o Gallery.app ./examples/gallery   # for a device
scripts/check-ios.sh                                                         # build and vet the module for the device and the Simulator
```

`build` writes `<App>.app` with the `Info.plist` (the identifier from `-id`, the version, iOS 15 as the minimum, a launch screen that is a dictionary so that no storyboard is compiled, the scene manifest, the orientations of `-orientations`, the usage strings of `-usage KEY=text`), the icons as PNG files (`-icon logo.png`, a square PNG of at least 167 pixels), the executable, and signs it. **Signing a device build** needs `-team` and `-profile` (a development profile that has the device and the app's identifier); `-identity` names the certificate (`Apple Development` by default). The tool does not make profiles, upload to App Store Connect or notarize: Xcode's organizer and `xcrun altool` do that with the `.app` this tool makes.

**What works:** everything of the framework, Material 3 and the Cupertino library with the system font, touch with multi-touch, the Apple Pencil (pressure, tilt and azimuth), the pointer of an iPad, hardware keyboards, the soft keyboard (the insets, the keyboard types, autocorrect, input methods that compose), the pasteboard (text, HTML, images, URLs), the system's settings (dark mode, Dynamic Type, Bold Text, Reduce Motion, Increase Contrast, the 24-hour clock, languages), VoiceOver, Switch Control and Voice Control, haptics, notifications, spell check, game controllers (with rumble and the light), audio through the audio session (interruptions, routes), the accelerometer and gyroscope, the `gpu` package and the 3D view on Metal, safe areas, rotation and the status bar. The framework takes Flutter's iOS branches: bouncing scroll physics, the Cupertino page transition with the back swipe, the Cupertino text selection with its handles and magnifier.

**What iOS lacks:** several windows (an iPad's second scene), the tray and the file dialogs (`desktop.OpenFiles` says `FileChooserUnavailable`: the document picker gives URLs, not paths), drag and drop between apps, the pointer lock (`widgets.PointerLock`), plugins and platform channels (call UIKit through your own `objc` code, or use the standard library), the trigger motors of a controller, the device motion (gravity and attitude: the `sensors` package has the two raw kinds), app extensions, widgets and Live Activities, and platform views (`UiKitView`). A background app is not drawn (iOS ends an app that has GPU work in the background).

Every example but `multiwindow` and `tray` is built as a bundle for the Simulator and draws its first frame with Metal (`examples/ios_test.go`, `-tags glutter_ios`), and the framework's behaviors on iOS are checked on the Simulator: the bounce of a list, the back swipe from the left edge, a double tap and a long press on a field. A release build of the counter is an executable of 24 MB and the gallery 35 MB; on the Simulator of [docs/PERFORMANCE.md](docs/PERFORMANCE.md) (an Apple M6 Mac, so the Mac's numbers) the first frame comes 130 to 160 ms after `Run`, an idle app uses no CPU, and an animation that runs for a minute keeps its memory flat. What only a phone shows (ProMotion, the Pencil, haptics, VoiceOver, the real keyboard, notifications, background behavior, the memory limit) is the list in `docs/MANUAL-CHECKS.md`.

## Examples

Each one uses only the public packages and has tests that run on a fake platform.

| Example | Shows | Screenshot |
|---|---|---|
| [`counter`](examples/counter) | the reference app of SPEC §12.12 | ![](docs/implemented-proof-images/12.5-counter.png) |
| [`layout`](examples/layout) | Row, Column, Stack, Wrap, Flex | ![](docs/implemented-proof-images/7.8-layout.png) |
| [`animations`](examples/animations) | implicit and explicit animations | ![](docs/implemented-proof-images/8.4-animations.png) |
| [`scrolling`](examples/scrolling) | lists, grids and slivers | ![](docs/implemented-proof-images/9.4-scrolling.png) |
| [`navigation`](examples/navigation) | Navigator, routes, Hero, the Pages API | ![](docs/implemented-proof-images/10.7-navigation.png) |
| [`editor`](examples/editor) | text editing, selection, clipboard, input methods | ![](docs/implemented-proof-images/11.7-editor.png) |
| [`gallery`](examples/gallery) | every Material 3 component, light and dark | ![](docs/implemented-proof-images/13.11-gallery-dark.png) |
| [`multiwindow`](examples/multiwindow) | several windows of one app | ![](docs/implemented-proof-images/14.2-multiwindow.png) |
| [`tray`](examples/tray) | system tray, notifications, file dialog (the window alone is shown: a tray needs a desktop) | ![](docs/implemented-proof-images/18.2-tray-window.png) |
| [`custompaint`](examples/custompaint) | `CustomPaint` and the `Canvas` | ![](docs/implemented-proof-images/7.9-custompaint.png) |
| [`todo`](examples/todo) | a `DataTable` of tasks; each row has a checkbox, an Edit button (a dialog) and a Delete button | ![](docs/implemented-proof-images/example-todo.png) |
| [`svg`](examples/svg) | SVG pictures (package `svg`): icons with `currentColor` and a `ColorFilter`, a logo with gradients, text and a drop-shadow filter | ![](docs/implemented-proof-images/29.4-svg.png) |
| [`gpu-triangle`](examples/gpu-triangle) | package `gpu` and `vecmath`: a lit cube drawn by the program's own shader into a `gpu.View`, with reversed-Z depth and 4x multisampling, a slider and a switch | ![](docs/implemented-proof-images/30.6-gpu-triangle-linux.png) |
| [`cad`](examples/cad) | package `viewport3d` and `model`: a 3D viewer with an STL or OBJ opened from a dialog, navigation, the view cube and the grid, four display modes, a section plane on a slider, picks with a side panel, and a distance between two picks drawn as a dimension | ![](docs/implemented-proof-images/30.13-cad-linux.png) |
| [`game3d`](examples/game3d) | packages `gamepad`, `audio`, `viewport3d`, `model/gltf` and `widgets.PointerLock` together: Coin Run, a skinned character that runs and jumps through a glTF level with PBR materials and a shadow, played with a pad, the keyboard, a locked mouse or touch, with music, effects, rumble on a hit and a Material pause menu that a pad drives | ![](docs/implemented-proof-images/31.11-game3d-linux.png) |
| [`cupertino`](examples/cupertino) | package `cupertino`: a `CupertinoApp` with a tab scaffold (a navigator per tab) whose first tab is a settings page under a large-title bar that collapses as it scrolls (a pull to refresh control above inset grouped sections of list tiles with a switch, additional info and chevrons, an expansion tile and a form section with text rows), whose rows push a page (the iOS parallax and the back swipe), a fullscreen page, present a sheet (dragged down to dismiss it, with a drag handle) and show a modal popup, with a dark mode switch; its second tab shows the controls (switch, checkbox, radios, slider, activity indicators and the two segmented controls), its third the text (text fields with a placeholder, prefix and clear button, the search field and the selection) its fourth the popups (an alert dialog, an action sheet, a context menu and a menu anchor) and its fifth the pickers (the date and time picker, the countdown timer picker and a wheel); it shows every widget of the library | ![](docs/implemented-proof-images/34.10-cupertino-gallery-macos.png) ![](docs/implemented-proof-images/34.10-cupertino-gallery-web.png) ![](docs/implemented-proof-images/34.3-cupertino-tabs.png) ![](docs/implemented-proof-images/34.4-cupertino-controls.png) ![](docs/implemented-proof-images/34.5-cupertino-text.png) ![](docs/implemented-proof-images/34.6-cupertino-dialogs.png) ![](docs/implemented-proof-images/34.7-cupertino-pickers.png) ![](docs/implemented-proof-images/34.8-cupertino-lists.png) ![](docs/implemented-proof-images/34.8-cupertino-lists-expanded.png) |
| [`audioplayer`](examples/audioplayer) | packages `audio`, `audio/mp3`, `audio/ogg` and `animation`: a player of MP3, Ogg and WAV files that draws the sound as it plays: the wave of the track with a playhead that a tap or a drag moves, the bars of the spectrum with their peak marks, an oscilloscope, a loop of an Ogg file's `LOOPSTART`, a volume and the next track | ![](docs/implemented-proof-images/78.5-audioplayer-linux-spectrum.png) |
| [`passwords`](examples/passwords) | package `securestorage`: a list of accounts (a service, a username and a password) kept in the system's secret store, which the user adds, shows (the password hidden until asked), edits and deletes; it says so when the system has no store | ![](docs/implemented-proof-images/81.3-passwords-linux.png) |
| [`video`](examples/video) | package `video`: the toolkit's test videos (H.264, VP9 and AV1, at 320x240 and 1080p), chosen by codec and size, played by the platform's own player in a loop, with a progress bar that seeks, a button that goes back to the start, a play and pause button and the time; it names the codec and the packages to install when the system cannot play it | ![](docs/implemented-proof-images/84.6-video-linux.png) ![](docs/implemented-proof-images/84.6-video-chromium.png) ![](docs/implemented-proof-images/84.6-video-wine.png) ![](docs/implemented-proof-images/84.6-video-android.png) |

## Performance

[docs/BENCHMARKS.md](docs/BENCHMARKS.md) compares Glutter with other toolkits.

On release builds (the default; `-tags debug_mode` makes a debug build) an animation-only frame costs microseconds on the UI
thread, a full rebuild of the gallery page about 4 ms, and an idle app uses no CPU.
[docs/PERFORMANCE.md](docs/PERFORMANCE.md) has the numbers, the machine they were measured on and
the targets that are not met yet. On Windows the numbers under Wine (`scripts/perf-windows.sh`) are for
noticing regressions only, and the targets are proposed until the owner confirms them on a PC.

## Working on Glutter

Go 1.27 and a C compiler (only because `go test -race` needs cgo). `docs/SPEC.md` is the
source of truth, `docs/IMPLEMENTATION.md` the plan and `docs/IMPLEMENTED.md` the log of what is
done. [CLAUDE.md](CLAUDE.md) lists the commands:

```
go build ./...                  # CGO_ENABLED=0 go build ./... must always work
go test -race -timeout 30m ./...                    # a release build, as go build makes
go test -race -timeout 30m -tags debug_mode ./...   # and a debug build
go vet ./... && golangci-lint run
go generate ./...
go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow
```

The web, Android and Windows have their own checks (`GOOS=js GOARCH=wasm go build ./...` and `scripts/test-wasm.sh`,
`scripts/check-android.sh`, `GOOS=windows go build ./...` and `scripts/test-windows.sh` under Wine); CLAUDE.md lists
them.

## License

BSD-3-Clause, see [LICENSE](LICENSE). Glutter is a derivative of the Flutter framework
(BSD-3-Clause, `third_party/flutter/LICENSE`); [NOTICE](NOTICE) lists the other components.
