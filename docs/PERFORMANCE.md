# Performance

This page tracks the [performance targets](SPEC.md#15-performance-targets) on each
test machine. See the [combined Linux results](#combined-linux-results-step-927)
for startup time, memory use and executable size before and after M92.

## Machine

| | |
|---|---|
| CPU | AMD Ryzen AI Max+ 395 (32 threads) |
| Memory | 32 GB |
| OS | Linux 7.3, Fedora 44 |
| Graphics | Mesa **llvmpipe** (software OpenGL ES) under a headless Sway at 1920×1080, scale 1.25. There is no GPU |
| Date | 2026-10-21 |

SPEC §15 names a 2020 laptop with an Iris Xe. This machine is faster on the CPU side and
has no GPU, so: the numbers of the UI thread (build, layout, paint, allocations) are
usable, the raster time is **not** (the software renderer runs on the CPU, in the
compositor's process and in ours), and the cold start and the resident memory include the
software driver. The numbers must be taken again on the reference hardware before 1.0
(see "Pending").

The targets are for release builds (the default, without the tag `debug_mode`). Debug builds check the
thread of every call and the invariants of the framework, and are 8–10 times slower on
the frames of the framework (most of it `UIThread.AssertCurrent`).

## How to measure

```
# the framework alone (UI thread, no display)
go test ./widgets ./rendering ./examples/gallery ./internal/gpu/soft -run xxx -bench . -benchmem

# the numbers that need a running app: idle CPU, cold start, memory, the gallery's frames
scripts/perf.sh -n 7 -s 10

# the Android numbers (step 26.5): sizes, cold start, idle CPU, frames, memory, on the emulator or a phone (-d serial)
scripts/perf-android.sh -m

# the Windows numbers (step 28.15): .exe sizes, cold start with an empty and a warm shader cache, idle CPU, frames, memory, under Wine
scripts/perf-windows.sh -m

# the web numbers (step 21.7): sizes, start, idle CPU, frames, a full rebuild, clicks; Chromium and Firefox
scripts/perf-web.sh
# the framework in WebAssembly under Node (the same V8 as Chromium's): add -cpuprofile with node --cpu-prof
GOOS=js GOARCH=wasm go test ./examples/gallery -run xxx -bench 'Gallery' -benchmem
```

`GLUTTER_FRAME_STATS=1` makes a running app log its frame times (and the stages of the
start) once a second; `perf.sh` reads those lines. The performance overlay
(`ShowPerformanceOverlay`) shows the same numbers on screen.

| Benchmark | Measures |
|---|---|
| `widgets` `BenchmarkAnimationFrame` | a frame in which one animation changes a `RenderObject` (no build, no paint of the page) |
| `widgets` `BenchmarkAnimationFramePaint` | the same, with a `CustomPaint` that repaints (9 draw ops) |
| `widgets` `BenchmarkFullRebuildFrame` | a frame that rebuilds every element of a 1033-element screen |
| `widgets` `BenchmarkIdleFrame` | a pump with nothing scheduled |
| `rendering` `BenchmarkLayoutFrame`, `BenchmarkPaintFrame`, `BenchmarkIdleFrame` | layout and paint of a render tree, and the cost of nothing |
| `examples/gallery` `BenchmarkGalleryAnimationFrame` | the data page of the gallery with its indeterminate indicators (3465 elements) |
| `examples/gallery` `BenchmarkGalleryFullRebuildFrame` | every element of the gallery page (4889 elements) built again |
| `examples/gallery` `BenchmarkGalleryPageSwitch` | a click on an entry of the navigation rail and the frame that builds the new page (every page built from nothing) |
| `internal/gpu/soft` `BenchmarkRenderScene/<scene>` | the software renderer on the proof scenes (not a GPU number) |
| `internal/text/layout` `BenchmarkCodeLine*`, `BenchmarkCodePage*` | building, laying out and painting lines of 100 columns of monospace text in 5, 10 and 20 spans, and a page of 50 lines (step 22.6); the same line again, with one span changed, and cold, and a page with one line changed (step 22.10) |

The benchmarks drop the scenes (`DiscardScenes`), so they measure the framework and not
the renderer.

## Numbers

| Metric (SPEC §15) | Target | Measured | |
|---|---|---|---|
| Idle CPU | ~0% | 0.00%: no frame logged in 10 s | met |
| Frame rate, gallery data page with indeterminate indicators | the display's refresh rate, no dropped frames | 62 frames per second on a 60 Hz output, 0 frames over 16.7 ms | met |
| UI thread per frame, animation only, no rebuild | < 2 ms | 1.3 µs (one animated render object), 90.5 µs (gallery page, indicators repainting); the build time the app logs is 0.68 ms on average and 2.16 ms at worst | met |
| UI thread per frame, full rebuild of the gallery page | < 8 ms | 4.4 ms for 4889 elements (1.5 ms for 1033) | met |
| Allocations, animation-only frame | ≤ 1 KB | 932 B, 26 allocs (no repaint); 4.3 KB, 47 allocs (9-op repaint); 28.6 KB, 463 allocs (gallery page) | **met only without a repaint** |
| Cold start to first frame | < 150 ms | 300 ms from the start of the process (293 ms from the start of `Run`), median of 7 | **not met** |
| Resident memory, counter | < 60 MB | 287 MB; Go runtime 41 MB from the system, 24 MB heap in use | **not met** |

The raster time of the gallery on this machine is 9.2 ms on average and 12.1 ms at worst,
on llvmpipe; it is not a SPEC target.

## Vulkan and GLES (step 20.7)

`scripts/perf.sh -n 5 -s 10` with `GLUTTER_RENDERER=gles` and with `GLUTTER_RENDERER=vulkan` (Mesa's
**lavapipe**, with `VK_DRIVER_FILES` pointing at it), on the same machine and the same headless
Sway, 2026-10-21. Both are software rasterizers on the CPU, so the raster time compares two
drivers' JITs, not a GPU through its two APIs; the rest of the numbers are the engine's.

| Metric | GLES (llvmpipe) | Vulkan (lavapipe) |
|---|---|---|
| Idle CPU, counter | 0.00% | 0.00% |
| Cold start to first frame, counter (median of 5) | 280 ms | 330 ms |
| Resident memory, counter | 281 MB | 253 MB |
| Gallery frames per second / over 16.7 ms | 60.3 / 1 | 61.0 / 100 |
| Gallery build time per frame, average / worst | 0.61 / 1.09 ms | 0.43 / 0.80 ms |
| Gallery raster time per frame, average / worst | 10.2 / 299.6 ms | 15.2 / 21.1 ms |

**Not decided by these numbers.** Step 20.7 asks that Vulkan is not more than 10% slower than
GLES on any metric. Here Vulkan's raster time is 49% higher on average and its cold start 18%
higher, but its worst frame is far better and its memory lower, and with a software device all
of it is the CPU's work inside lavapipe against llvmpipe. A GPU can present only to a window it
can import buffers from, which the headless compositor does not give (the real GPU of this
machine fails at the swapchain there), so the comparison that counts has to be run on the
user's desktop (the commands are in the manual checks of step 20.7).

## Web (step 21.7)

`scripts/perf-web.sh` (release builds, `glutter-web perf`, SPEC §15 and §23.8), 2026-10-22.

| | |
|---|---|
| Machine | the one above: AMD Ryzen AI Max+ 395, Radeon 8060S, Fedora 44, Go 1.27.0 |
| Chromium | 155.0.8059.84, headless, WebGPU on the machine's **AMD GPU through Mesa RADV** (`--enable-features=Vulkan --use-angle=vulkan`, adapter `amd rdna-3`) |
| Firefox | 158.0, headless, WebGL 2 on **Mesa's software rasterizer behind a private Xvfb**: it is not a GPU (headless Firefox on Linux has no GL without a display, and the browser reports a masked "Radeon R9 200 Series" name). Its raster times and CPU numbers include the rasterizer, and say nothing of a GPU |
| View | 1536x864 CSS pixels at a device pixel ratio of 1.25 (a 1920x1080 display), a temporary profile for each run, nothing of the user's reached |
| What is run | the counter (idle), and the gallery: the data page with its indicators animating, the buttons page rebuilt in every frame (`GLUTTER_GALLERY_REBUILD=1`), and a click on every entry of the navigation rail, twice through |

Headless browsers have no display, so their frame cadence is the browser's own (about 120 a second
here) and not a monitor's vertical sync. The "UI thread per frame" figures are the engine's own
(`GLUTTER_FRAME_STATS`): the time on the UI goroutine of the build, layout and paint, and of the
renderer's calls into the browser; the GPU's work after them is not in it.

| Metric (SPEC §15, web) | Target | Chromium, WebGPU (AMD) | Firefox, WebGL 2 (software) | |
|---|---|---|---|---|
| Idle CPU, counter | ~0%: nothing asked for while nothing is scheduled | 0 `requestAnimationFrame` and 0 timers armed in 10 s; 0.4% of a core, against 0.8% for a blank page | 0 and 0; 3.7% of a core against 6.5% for a blank page (Xvfb and Firefox's own work) | met |
| Frame rate, gallery data page, one animation | the display's refresh rate with no dropped frames | 117.8 frames a second; 13 of 1,172 intervals between animation callbacks over 16.7 ms, longest 47.7 ms | 119.2; 12 of 1,194 over 16.7 ms, longest 35 ms | **not met strictly**: about 1% of the frames are late. No frame took over 16.7 ms on the Go side |
| UI thread per frame, animation only | < 4 ms | 3.2 ms (build 0.6, raster 2.6); worst second 3.4 ms | 3.2 ms (build 0.65, raster 2.5); worst second 3.3 ms | met on average (other runs of the same build: 3.5 ms, worst second 4.2 ms) |
| UI thread per frame, full rebuild of a gallery page | < 16 ms | 11.1 ms (build 9.5, raster 1.7); worst second 12.3 ms. Before this step: 20.6 ms | 13.0 ms (build 11.2, raster 1.8); worst second 13.4 ms. Before: 22.8 ms | met |
| Size of `app.wasm.gz`, counter | < 4 MB | **8.8 MB** (9,255,700 bytes) | the same file | **not met**, 2.2 times |
| Size of `app.wasm.gz`, gallery | < 5 MB | **11.9 MB** (12,499,424 bytes) | the same file | **not met**, 2.4 times |
| Start to first frame, `app.wasm` in the cache | < 1 s | counter 440 ms, gallery 601 ms (median of 3 loads) | counter 284 ms, gallery 419 ms | met |

Sizes of the release builds (`-tags glutter_release`), counter / gallery: 40.0 MB / 61.4 MB with
symbols, 38.3 MB / 58.3 MB with `-ldflags=-s -w`, and 8.8 MB / 11.9 MB gzipped as `glutter-web`
serves it (best compression). With an empty cache the first frame comes after 1.05 s (counter) and
1.15 s (gallery) in Chromium, and 0.90 s and 1.11 s in Firefox; the target is for the cache. The Go
runtime's memory while the gallery animates or switches pages is 150 to 280 MB (see "The collector").

### Targets not met

1. **Size of `app.wasm.gz`: 8.8 MB against 4 MB (counter), 11.9 MB against 5 MB (gallery).** The
   figure of SPEC §15 for these programs without the web platform and the renderers (2.3 MB / 2.4 MB)
   was not a measurement of them; a "hello world" in Go for js/wasm is 2.4 MB (0.7 MB gzipped) alone.
   Where the size is: the WebAssembly module has 18.5 MB of code and 21.6 MB of data; 4 MB of the data
   are the two bundled fonts, which gzip to 1.96 MB (Roboto 1.4 MB, Material Icons 0.56 MB), and the rest of
   the data (Go's function tables and type information, the shader sources, the tables of go-text) was not
   broken down. The Linux binary of the counter is also 35 MB, so this is the framework and not the web
   layer: by the symbol sizes of that binary, `material` is 1.4 MB, `widgets` 1.1 MB and `rendering` 0.6 MB. Levers, none applied (each needs a decision): brotli instead of gzip
   (measured: 6.5 MB counter, 8.6 MB gallery, 29% less, but a `.br` file and a server that sends it);
   the fonts fetched as separate files on demand (the same bytes, but not in the module, and cached
   apart); a subset of Roboto and of the icon font; fewer generated methods (`DebugFillProperties`,
   `Lerp` and `Equal` of every theme class). None of them reaches 4 MB / 5 MB alone; brotli with
   subset fonts would be about 5 / 7 MB. **Recommendation:** the user decides between raising the
   targets to what a Go framework can do (about 10 MB / 12 MB gzipped, 7 / 9 with brotli) and a size
   work item of its own (a step after 1.1).
2. **Frame rate, "no dropped frames": about 1% of the frames are late** (13 of 1,172 animation
   callbacks in Chromium were over 16.7 ms apart, the longest 47.7 ms, and 12 of 1,194 in Firefox). The
   frames themselves are short (3.2 ms), so the cause is something else that takes the thread between
   frames; the likely one is the garbage collector (one thread: its marking runs when the frame is done
   and the goroutine waits), which was not proved. A headless browser has no vertical sync, so the
   cadence is also the browser's own. **Recommendation:** measure it again with a real display on the
   reference machine before deciding; it may be met there.

The other web targets are met on this machine. They were met by the changes below; the machine is
faster than the laptop of SPEC §15, so the margin there is smaller (the full rebuild is 11 to 13 ms of a
16 ms target here).

### What was changed for the web numbers

A profile of the benchmarks under Node (`node --cpu-prof` on the test binaries; the browser gives the
same numbers as Node, see `scripts/perf-web.sh`) found, in the full rebuild of the gallery page
(20.6 ms in Chromium, 22.8 ms in Firefox before):

- `RuntimeTypeName` (two regular-expression replacements) was called for every `CustomPaint` and every
  clipper in every build: 10%. Now `foundation.SameRuntimeType`.
- Every button made a new `ThemeData` (`copyWith(iconTheme:)`) and its `AnimatedTheme` compared it field
  by field with the last: 11%. Now the same copy comes back for an equal icon theme (SPEC §12.10).
- The gallery made its two themes again in every build (a color scheme is solved from the seed) and
  compared them: 17%. Now it makes them when the seed changes.
- The inherited-widget maps were written again for every dependency in every build: 2%.
- 21.2 ms to 12.2 ms under Node, and in the browsers 20.6 ms to 11.1 ms (Chromium), 22.8 ms to 13.0 ms (Firefox).

### Clicks on the gallery's navigation

The owner found a click on the page list of the gallery slow, in both browsers. The measurement is the
time from the release of the mouse button to the end of the next frame (`glutter-web perf -clicks`, the
frame's callback, which includes the build, layout, paint and the renderer's calls; the GPU after it is not
counted), clicking on every entry twice through, in a release build. There is no target in SPEC §15.

| | Before (first visit / second) | After (first visit / second) |
|---|---|---|
| Chromium, median of 13 clicks | 122 ms / 124 ms | **119 ms / 66 ms** |
| Chromium, mean; worst | 119, 201 ms / 115, 204 ms | 109, 196 ms / 72, 179 ms |
| Firefox, median of 13 clicks | 132 ms / 128 ms | **110 ms / 79 ms** |
| Firefox, mean; worst | 120, 212 ms / 116, 192 ms | 102, 172 ms / 80, 130 ms |

**It is still slow** on a first visit (about 110 to 120 ms, up to 200 ms), which is what a user sees when
they click around a page they have not opened; the second visit is better (66 to 79 ms). What the profile
shows, the same in both browsers (so it is not the renderer):

- **Go on one thread in WebAssembly.** The frame that follows a click builds a new screen from nothing:
  a page of the gallery is 3 to 16 ms in a native build (`BenchmarkGalleryPageSwitch`: 8.5 ms) and 17 to
  90 ms in WebAssembly (33 ms on average under Node, warm), four to seven times. It is split between the
  build (element, state and render object creation, text layout 13%, theme and semantics objects) and
  layout; there is no one hot spot left, the profile is flat. About 5% of it is `runtime.Stack` in the
  check that `SetState` is on the UI goroutine (`goid.ID`), which only a change of how that check is made
  (SPEC §13) can remove.
- **The raster of a new scene** is 25 to 90 ms: the explicit renderer draws the clips of the page's cards on the CPU
  (about half: coverage masks, then their upload) and flattens the scene; a scene whose layers it has
  not seen has no raster cache hits. The calls into the browser are not the cost (SPEC §23.8, §22).
- **The collector.** With the default settings about a quarter of the click's time was garbage
  collection (a page allocates 5.7 MB in 57,000 objects), and a collection can take the thread for tens of
  milliseconds. The web now collects at five times the live heap (`engine.tuneGC`): mean click 112 ms
  to 88 ms in the experiment that chose the setting, and 84 ms with no collection at all.
- **A first visit** is slower than the second, after the changes, by about 50 ms in Chromium and 30 ms in
  Firefox. Likely causes, not separated: the browser compiles the WebAssembly code the first time it runs
  (`--no-liftoff`, which compiles each function when it is first called, made a click take 0.2 to 1 s), and
  the caches of the text, the masks and the glyphs are empty. Before the changes the second visit was
  not faster (the collector's work grew with the heap through the run), so the two effects were mixed.
- Changes that came out of it: `min` and `max` of Go in the rasterizer's loops (the `math` functions are
  not inlined in WebAssembly: 80 ms of 315 in the cold raster of 13 pages), a faster clip-coverage
  loop, and the collector setting. A first visit is not better because most of its time is code
  that has not run before.

Not done, in the order of what it would give: make the UI-thread check cheap on the web (about 5% of a
page switch); allocate the semantics configuration of a render object when it is needed, not when it is
attached (about 2% and many small objects); cache the text layouts of the page across page switches;
draw rounded-rectangle clips analytically on the GPU instead of through CPU masks (the largest part of
the raster of a new page); and a gallery that builds fewer widgets for a page that is mostly below the
fold. None of these is a one-line change; the largest ones change SPEC §9 or §13.

### The collector

A WebAssembly program has one thread, so the collector takes its time from the frames. `engine.tuneGC` sets
`GOGC` to 400 and a soft memory limit of 768 MiB when the program has not been given `GOGC` or
`GOMEMLIMIT`. The cost is memory: the Go runtime held 150 to 280 MB in the runs above against 66 to 85 MB
at the default.

### Instrumentation

- `GLUTTER_FRAME_STATS=1` also logs each frame over a 60th of a second on its own (`slow frame
  build=... raster=...`), so that the frame behind a click can be told from its second's average.
- `glutter-web perf` is described in SPEC §23.8; it needs `chromium`, `firefox` and `Xvfb`.

## Android (step 26.5)

`scripts/perf-android.sh` (`glutter-android perf`, SPEC §15 and §24.13), release builds (`-tags glutter_release`, `-ldflags=-s -w`), 2026-10-25.

| | |
|---|---|
| Device | the emulator `glutter-37`: Android 17 (API 37, 16 KB pages), x86_64, 1080x2400 at density 2.625, on the machine above |
| GPU | **SwiftShader**: the emulator's Vulkan (gfxstream) is a software rasterizer, and its OpenGL ES is ANGLE on top of it. A frame's GPU time here is the host's CPU, not a phone's GPU |
| Phone | not measured yet: the owner runs `scripts/perf-android.sh -d <serial>` (docs/MANUAL-CHECKS.md, 26.5) |
| What is run | the counter (cold start, idle, memory) and the gallery (the data page with its indicators animating, `GLUTTER_GALLERY_ANIMATE=1`; the same page rebuilt in every frame, `GLUTTER_GALLERY_REBUILD=1`), each with the renderer the row says |

The "build" figures are the engine's own (`GLUTTER_FRAME_STATS`): the time on the UI goroutine of the build, layout, paint and the scene. They are CPU time on the host and are usable. The "raster" figures are the renderer's calls: with SwiftShader they wait for a software GPU and mean nothing for a phone, so the frame rate is a target for the phone only.

| Metric (SPEC §15, Android) | Target | Emulator | |
|---|---|---|---|
| Idle CPU, counter | ~0% | 0 CPU ticks (`/proc/<pid>/stat`) in 10 s, no frame logged | met |
| Frame rate, gallery data page, one animation | the display's refresh rate, no dropped frames | Vulkan (SwiftShader) 0.7 frames a second (a frame takes 1.4 to 1.6 s); the software renderer 6.8 frames a second (150 ms a frame at 1080x2400) | **phone only** |
| UI thread build time, animation-only frame | < 4 ms | 0.4 to 0.65 ms (software renderer and Vulkan); the first second 7 to 28 ms | met |
| UI thread build time, full rebuild of the gallery data page | < 16 ms | 5.5 to 7.4 ms a frame, worst frame 12 ms; the first second 14.8 ms (software renderer) | met |
| Cold start to first frame (`since_run`), software renderer | < 1 s | counter median 633 ms (552 to 963); gallery 866 ms (535 to 902) | met |
| APK size per ABI, counter | < 30 MiB | arm64 **25.8 MiB** (27,030,049 bytes), amd64 27.6 MiB | met |
| APK size per ABI, gallery | < 42 MiB | arm64 **37.0 MiB** (38,773,281 bytes), amd64 39.8 MiB | met |
| Memory, counter (`dumpsys meminfo` TOTAL PSS) | < 100 MB | 74 MB after the settle and after 10 idle seconds (RSS 191 MB, VmRSS 194 MB) | met |

Other numbers of the same runs, for the record (the emulator, medians of 3 to 5 starts):

- Cold start to the first frame with the other renderers, counter: Vulkan (SwiftShader) 1.5 s (1.45 to 1.64), OpenGL ES (ANGLE over SwiftShader) 3.3 s (3.0 to 5.4). The part that is not the renderer is the software run's 0.55 to 0.65 s: the Go runtime, the fonts, the first build, layout and paint. `am start -W` says 0.24 to 0.38 s for the same starts: it ends when the activity's window shows, before the first frame of the app.
- APK with both ABIs: 53.3 MiB (counter), 76.7 MiB (gallery). The program (`libapp.so`) is 25.7 MiB (arm64) and 27.5 MiB (amd64) for the counter, 36.9 MiB and 39.7 MiB for the gallery, and is **stored uncompressed and aligned to 16 KB** in the APK so that the system maps it from the file (§24.1, tested by `TestLibrariesAre16KBAligned`); compressing it would take the APK to roughly 40% of its size (`gzip -9` of the debug library gives 42%) and the installed app would be the same size.
- Memory of the gallery data page animating: PSS 105 to 109 MB with Vulkan, 190 to 220 MB with the software renderer (its framebuffers). A debug build, scrolling and changing pages in the gallery (`GLUTTER_DEV_EVENTS`, the default of `scripts/perf-android.sh -t navigation`), reaches PSS 282 MB, and a page change costs 50 to 150 ms of build time in it: debug builds check the thread of every call; the targets are for release builds.

### Exceptions and what is not measured

1. **Frame rate on a phone.** The emulator cannot say it. `scripts/perf-android.sh -d <serial> -t animation` on the owner's phone gives it, and the manual check of 26.5 asks the owner to judge the gallery by eye. If the phone drops frames, the profile starts from the raster column of that run.
2. **Cold start with a GPU renderer.** On the emulator the renderer's own start (Vulkan or OpenGL ES through SwiftShader) is 1 to 3 s and is not a phone's; the target is for the software renderer, which is the framework's own cost, and the phone's number with its Vulkan is read from the same command.
3. **The sizes are large for an APK**: the program is a Go binary with the framework, the renderers, the shaders and two bundled fonts (Roboto and Material Icons), and the web's size work (see "Targets not met" above, items about brotli, font subsets and generated methods) applies to the APK too. The targets are set at what the measurements give with a margin; none of the levers is applied.

## Windows (step 28.15)

`scripts/perf-windows.sh` (`glutter-windows perf`, SPEC §15 and §25.13), release builds (`-tags glutter_release`, `-ldflags=-s -w`) except the navigation run, 2026-10-26. **These are Wine's numbers, not a GPU's on Windows.** The app runs under Wine 11.0 on a headless Xvfb; Wine's Direct3D 12 is vkd3d on the host's Vulkan, which here is Mesa's **lavapipe**, a CPU rasterizer, so the frame's GPU work, the first frame and the memory are the host CPU's and vkd3d's, and the CPU and the memory are those of the Wine processes of the prefix, read from `/proc`. They are for noticing regressions between steps. Nothing here says what a PC does: the targets are proposed from them and the owner confirms them on a PC (`docs/MANUAL-CHECKS.md`, 28.15).

| | |
|---|---|
| Machine | the one above (AMD Ryzen AI Max+ 395, 32 GB, Fedora 44), no display: Xvfb 1280x800 |
| Wine | 11.0 (staging, `wine-wow64`), a private prefix in `.wine-test/prefix` |
| Direct3D 12 | vkd3d over lavapipe; the adapter is a made-up "NVIDIA GeForce GTX 470" at feature level 11_0 (max 11_1), no WARP, no debug layer, no pipeline library (`CreatePipelineLibrary` is unsupported) |
| What is run | the counter and the gallery's home page (size, cold start, idle CPU, memory); the gallery's data page with its indicators animating (`GLUTTER_GALLERY_ANIMATE=1`) and the buttons page rebuilt in every frame (`GLUTTER_GALLERY_REBUILD=1`) for the frame times; a debug build of the gallery driven by `GLUTTER_DEV_EVENTS` (wheel scrolls, three page changes, two taps on the theme switch) |
| Host cost | the whole script lowered the host's `MemAvailable` by 2.8 GB at most (one app at a time, about 1 GB for the app's process and Wine) |

The "build" figures are the engine's own (`GLUTTER_FRAME_STATS=1`): the time on the UI goroutine of the build, layout, paint and the scene. The "raster" figures are the renderer's calls (recording the Direct3D 12 command lists, the present); under vkd3d the work behind them runs on other threads of the same process, which is why an animating app shows more CPU than one core (below).

| Metric (SPEC §15, Windows) | Proposed target | Wine (vkd3d on lavapipe) | |
|---|---|---|---|
| Idle CPU, counter (Wine processes of the prefix over 10 s) | ~0%: no frames scheduled, no timers armed | the app **0 ticks** (0.00%), all five Wine processes 2 ticks (0.20%: `wineserver`); no frame logged | met |
| Idle CPU, gallery home page | ~0% | the app 3 ticks (0.30%), all processes 5 ticks (0.50%); no frame logged | within 0.5% |
| Frame rate, gallery data page, one animation | the display's refresh rate, no dropped frames | 60.6 frames a second (60 to 61) for 10 s | met (Xvfb has no refresh rate: this is the engine's own frame pacing, not a display's) |
| UI thread build + raster calls, animation-only frame | < 2 ms | build 0.39 to 0.50 ms and raster 1.16 to 1.39 ms a second (about 1.7 ms); the first second 0.77 + 45 ms, because it holds the first frame (2.6 s) | met |
| UI thread build + raster calls, full rebuild of a page | < 8 ms | build 1.8 to 2.4 ms and raster 2.3 to 3.1 ms (about 5 ms), worst frame 20.5 ms (the first second) | met |
| Steady-state allocations, animation-only frame | <= 1 KB a frame | **not measured**: `perf` has no allocation counter; `go test -bench` on a PC measures it | open |
| Cold start to first frame (`since_run`), warm shader cache | < 500 ms | counter 2.57 s median (2.52 to 2.64), gallery 1.53 s (1.49 to 1.56) | **not met under Wine** |
| Cold start to first frame, empty shader cache (the first start after an install) | < 2 s | counter 11.6 s median (11.5 to 11.9), gallery 6.8 s (6.7 to 7.4) | **not met under Wine** |
| Resident memory, counter (private working set, 10 s after the start) | < 100 MB | app VmRSS 680 MB, PSS 639 MB (all Wine processes PSS 676 MB); Go heap 8 MB and Go sys 38 MB at the first frame | **Wine's number is lavapipe's** |
| Resident memory, gallery | < 150 MB | app VmRSS 635 MB, PSS 594 MB on the home page; 751 to 771 MB animating | same |
| `.exe` size, counter / gallery | no target (SPEC §15) | amd64 25.3 MiB (26,567,168 bytes) / 36.3 MiB (38,038,016 bytes); arm64 23.3 MiB / 33.1 MiB | recorded |

**How the proposed targets were chosen.** The UI-thread, idle-CPU and frame-rate rows are the desktop targets (SPEC §15), which Wine's numbers already meet: build, layout, paint and the renderer's calls do not depend on the GPU. The cold start and the memory are not the desktop's, because they depend on the Direct3D 12 driver, which Wine's is not: of the 2.5 s of the counter's warm start only 0.11 to 0.13 s is opening the device and 0.2 to 0.3 s reading the 10 shaders from the cache (the Go side); the other 2.0 s is vkd3d making the pipeline state objects, with lavapipe's JIT compiling each shader on first use. With an empty cache 9.2 s more go to `D3DCompile` (vkd3d-shader) of 10 entry points. A real driver makes a pipeline state object in some milliseconds and Microsoft's `D3DCompile` is the compiler of the shipped DirectX (whether it is faster than vkd3d-shader on these shaders is a manual check, 28.7), so 0.5 s warm and 2 s cold, which are a Go start plus the device plus the pipeline state objects of 10 shaders plus the first draw, are a proposal and not a measurement. The memory is the proposal of the Android target (100 MB) for the counter and a 50% margin for the gallery, because the Go runtime's own sys memory is 38 to 60 MB here and the D3D12 runtime and the driver's user-mode memory come on top of it; the 640 MB of Wine is lavapipe's JIT and vkd3d, which a PC does not have.

Other numbers of the same runs, for the record:

- Cold start parts (medians of 5, `GLUTTER_FRAME_STATS=1`): counter, empty cache: device 0.12 s, shaders 9.3 s (10 built), the rest of the first frame 2.2 s; warm cache: device 0.12 s, shaders 0.26 s (10 from the cache), rest 2.0 s. Gallery home page, empty: 0.12 s, 5.4 s (6 built), 1.2 s; warm: 0.13 s, 0.18 s (6 from the cache), 1.1 s. The whole command (Wine, Xvfb and the self-capture included) takes 5.9 s warm and 15 s cold for the counter.
- The animating gallery (data page) uses **8.7 cores** in its own process (8,691 ticks in 10 s) and the rebuilt buttons page 5.3 cores, while the engine's own build and raster-call times stay at 2 to 4 ms: lavapipe's rasterizer and JIT threads are in the process. So the CPU of an animation under Wine says nothing about a PC; the idle rows above are the useful ones.
- The debug build of the gallery under scrolling, page changes and the theme switch (`-t navigation`): 25 frames a second on average over the 11 seconds that had frames (1 to 44), build 5.5 ms on average and 160 ms at worst (a page built for the first time), raster calls 27.8 ms on average, 95 of 277 frames over 16 ms, and the app's memory grows from 654 MB to 1,066 MB. A debug build checks the thread of every call and lavapipe draws the frames, so this run is for regressions only; the targets are for release builds.
- `.exe` sizes: the debug gallery is 53.0 MiB (amd64), 49.0 MiB (arm64). The arm64 `.exe` is 8% smaller than the amd64 one (counter and gallery alike). Windows needs no companion file: the manifest, the icon and the version information are in the `.exe` (SPEC §25.1).

### Exceptions and what is not measured

1. **Everything that depends on the GPU or its driver.** The first frame, the memory and the frames' raster side are vkd3d's and lavapipe's. The owner runs `scripts/perf-windows.sh`'s numbers by hand on a PC with Task Manager and `GLUTTER_FRAME_STATS=1` (`docs/MANUAL-CHECKS.md`, 28.15), and the proposed targets become confirmed ones, or change, after that.
2. **Allocations per frame** have no Windows measurement: the frame statistics have no allocation counter. `go test -bench` of `rendering`, `widgets` and `examples/gallery` on a PC, with `-benchmem`, gives them; the benchmarks are the same as the desktop's.
3. **Idle CPU is the CPU time of the Wine processes of the prefix**, `utime+stime` from `/proc/<pid>/stat`: it counts Wine's own `wineserver`, `services.exe`, `winedevice.exe` and `explorer.exe` (0 to 2 ticks in 10 s) and not the `Xvfb` of the harness. Windows has no such processes, so the app's own row is the one that corresponds.
4. **The `.exe` is large** for the same reasons as the APK (the program is a Go binary with the framework, the renderers, the shaders and two bundled fonts); no lever is applied and there is no target.

## The 3D view (step 30.13)

The targets of SPEC §27.10, measured with `go test -run '^$' -bench 'Frame|Display' ./viewport3d` (`bench_test.go` on the recording device, `display_bench_test.go` with `-tags glutter_display` on Vulkan: lavapipe, or the machine's GPU with `GLUTTER_BENCH_GPU=hardware`, always through `.claude/no-nvidia.sh`). The scenes are in `internal/scenetest/bench.go`: a stepped surface of 1,002,528 triangles with its edges (shaded with edges, 4x multisampling, 1920x1080), 10,000 items that share a mesh, and 10,000 items that each have a mesh of their own. "CPU" is the time that the UI thread spends running in `Draw`, `Finish` and `Submit` (the thread's own CPU time, so the wait for the GPU is not in it). Machine: AMD Ryzen 9 6900HX, AMD Radeon RX 6800M (RADV NAVI22), release build (`-tags glutter_release`); three runs each, the range is given.

| What | Target | Measured on the RX 6800M | Met |
|---|---|---|---|
| 1,000,000 triangles with edges | 60 fps, 2 ms of CPU | 396 to 402 fps, 0.12 to 0.13 ms | yes |
| 10,000 items of one mesh | 1 ms of CPU | 0.93 to 0.95 ms (a debug build: 0.98 to 1.02 ms) | yes, with little room |
| 10,000 items of 10,000 meshes | 4 ms of CPU | 19.9 to 22.5 ms (35 to 39 fps) | **no** |
| A steady frame allocates | nothing | 0 allocations on the recording device (`TestASteadyFrameAllocatesNothing`, 10 scenes); the Vulkan backend allocates 125 to 170 times for the scenes of one to 10,000 draws, and 3 for each separate draw | yes, on the recording device |
| An idle view | no frame | no frame (the view tests of `gpu` and `viewport3d`) | yes |
| A pick | its result in the next frame | the next frame (`TestAPickIsMadeInTheNextFrameAndAnsweredWhenTheGPUHasFinished`) | yes |

On lavapipe (a CPU rasterizer, so the frame rate is the rasterizer's and the CPU time of `Submit` is in part its own; not targets): 4.6 fps for the million triangles, 29 fps for the instanced scene, 18 fps for the separate one.

On the recording device (the work of the renderer and of package `gpu` only, release build): the million triangles 0.003 ms, the instanced scene 0.60 to 0.63 ms, the separate scene 3.2 to 4.2 ms, and a frame after the camera moved (10,000 instanced items, everything is worked out again) 0.71 ms.

**What was changed for these numbers.** `gpu` records a frame in lists that it keeps (encoders, passes, replays, an operation as a struct, not a closure) and the checks that make metadata are made only when they fail, so that a steady frame allocates nothing; a buffer is counted busy by a stamp, not by a set. `viewport3d` computes the model-view matrix of an affine item with 36 products instead of 64, skips the test of the frustum when the scene is wholly in view, keeps the last mesh, material and pipeline of a batch, and skips the sort of a list that is sorted. The Vulkan backend calls the commands of a draw (bind pipeline, bind descriptor sets, bind vertex buffers, bind index buffer, set viewport, set scissor, set stencil reference, draw, draw indexed) through `purego.SyscallN`, which costs 180 ns and one allocation where `RegisterFunc`'s reflection costs 830 ns and seven; it binds the vertex buffers of a draw in one call for the slots that are next to each other, and does not bind an index buffer that is bound already. The separate scene went from 58 ms to 21 ms of CPU.

**Target not met: 10,000 items of different meshes, 4 ms.** What is left is the price of the calls: an item with a mesh of its own is three calls into the driver (the vertex buffers, the index buffer, the draw), 30,000 in a frame, and each costs about 0.7 microseconds with the driver's own work, so a frame cannot be under 4 ms while each mesh is a buffer of its own. The ways to meet it are in the design, not in this step, and need the owner's decision: (1) one big vertex buffer and one big index buffer for the meshes of a scene (an arena in `viewport3d`), so that the draws need no binds, and (2) a multi-draw indirect call in `gpu` (`DrawIndexedIndirect` is one draw today), which makes the 10,000 draws one call. The target is not relaxed.

## The 3D view on Metal (step 33.9)

The same benchmarks on the Mac of step 33.9 (an Apple M6, unified memory, macOS 27.2; the validation layer off), with `go test -tags glutter_display -run '^$' -bench Display -benchtime 100x ./viewport3d` (`display_bench_test.go` with `bench_darwin_test.go`: the CPU time of a frame is the time of the calling thread, `clock_gettime_nsec_np(CLOCK_THREAD_CPUTIME_ID)`, at 1920 x 1080 with 4x multisampling):

| What | Target (§27.10) | Measured on the Apple M6 | Met |
|---|---|---|---|
| 1,000,000 triangles with edges | 60 fps, 2 ms of CPU | 156 fps, 0.04 ms | yes (the 400 fps of the Linux row is that machine's number, not a target) |
| 10,000 items of one mesh | 1 ms of CPU | 0.25 ms (742 fps) | yes |
| 10,000 items of 10,000 meshes | 4 ms of CPU | 13.0 ms (55 fps) | **no**, as on Linux (19.9 to 22.5 ms there): the price of the calls |
| The game scene (`examples/game3d`) | 60 fps | 425 fps, 0.17 ms | yes |
| A steady frame allocates | nothing | 0 allocations on the recording device; the Metal backend allocates 400 to 500 times (about 11 to 15 KB) for a frame of one to 10,000 instanced draws, and 36 for each separate draw | yes on the recording device; no on Metal |

**Allocations on Metal.** Every message to Metal goes through purego's `objc.Send`, whose arguments are `...any`, and each argument that is not a pointer is boxed: that is where the allocations are. A frame of the million-triangle scene sends about 500 messages. Typed senders for the hot calls (the draws, `setVertexBuffer:`, `setBindGroup`) would remove most of them; they are not made in this step, since the targets of §27.10 about allocation are those of the renderer and of package `gpu`, which hold on the recording device.

## Cupertino (step 34.10)

The three benchmarks of SPEC §31.5 (`cupertino/bench_test.go`), the UI thread's time and allocations for a frame at 1536 x 864 with a pixel ratio of 1.25, on the Mac of step 33.15 (an Apple M6), without the debug checks: `go test ./cupertino -run xxx -bench . -benchmem -benchtime 200x -count 3`. The framework only (no renderer, scenes discarded), as the gallery's benchmarks of SPEC §15. Three runs each; the spread is under 5% except for the worst frame.

| What | Time of a frame | Allocated by a frame | Target (SPEC §15) |
|---|---|---|---|
| The page transition: a page of 100 list tiles under a large title pushed and popped over another one (66 frames in the two transitions): the mean frame | 57 µs | 113 KB (7.46 MB and 66,600 allocations for the two transitions) | < 2 ms: met |
| The same, the worst frame (the first of the push, which builds the page and its bar) | 1.7 to 2.1 ms | | < 8 ms for a full rebuild: met |
| The large title collapsing while the list scrolls (the bar's title, border and the first rows of the list change) | 25 to 26 µs | 26.8 KB (439 allocations) | < 2 ms: met |
| A picker wheel flinging (1,000 rows, the magnifier, the squeeze and the selection overlay) | 37 to 39 µs | 71 KB (791 allocations) | < 2 ms: met |

**Targets not met.** The steady allocation target of SPEC §15 (≤ 1 KB for an animation-only frame) is not met by any of the three: a frame of the scrolling list allocates 26.8 KB and a frame of the flinging picker 71 KB. Where the allocations come from was not profiled. The times are far under the targets, so the allocations were not worked on in this step; a profile of the picker's frame (`-memprofile`) is where to start if a long picker or list is ever slow on a slower machine. The page transition's mean and worst frames are the framework's time with the first frame included; the raster side is the renderer's (§15) and was not measured for these scenes.

**Memory over time.** The memory tests of the package (`TestLeaks*` in `cupertino/leak_test.go`: routes, navigation, controls, text, popups, pickers and lists) pass at the default scale and, in three runs after the failure described next, at `LEAKTEST_SCALE=5`. While running them at the default scale in the order of the whole package, the heap-in-use check flagged runs of 660 to 700 KB with the live bytes and objects flat (the objects moved by 15 in 600 steps, the goroutines not at all); the slack of the spans in use in `internal/leaktest` is now 4% of the heap instead of 2% (SPEC §15).

## macOS (step 33.15)

`scripts/perf-macos.sh` (`glutter-macos perf`, SPEC §15 and §29.1), release builds made by `glutter-macos` as signed bundles (`-tags glutter_release`, `-ldflags=-s -w`; the navigation run is a debug build, which `GLUTTER_DEV_EVENTS` needs), Metal, 2026-11-09. **One machine:** a Mac18,5 with an Apple M6 (12 cores, 12-core GPU, unified memory, 24 GB), macOS 27.2, a 2560 x 1440 display that refreshes at 120 Hz, nothing else running. The apps are accessory apps (`GLUTTER_MACOS_ACCESSORY=1`, `GLUTTER_DISPLAYLINK=cv`, so that they never take the focus), each in a process of its own; the CPU time and the resident memory are `ps`'s for that process, over a window that begins 5 s after the start. The first start of each measurement has an empty shader cache (`XDG_CACHE_HOME` is a new directory) and is also the first start of a binary that macOS has never run, which most likely costs it a check by the system before the program begins (the difference between "since Run" and "since process start" in the table; the cause was not isolated). These are the numbers of this Mac: they are for noticing regressions between steps, and the targets of SPEC §15 that this section proposes are confirmed by the owner on other Macs (`docs/MANUAL-CHECKS.md`, 33.15).

| What | Measured | Target (SPEC §15) |
|---|---|---|
| Idle CPU, counter and gallery home page, no input | 0.0 % and 0.1 % of one core | ~0 %: met |
| Frame rate, gallery data page with its indicators animating | 120.4 a second (119 to 121 over 14 s), 1 frame in 1,685 over 16 ms | the display's refresh rate: met |
| Frame rate, a full rebuild of the buttons page in every frame | 120.4 a second, build 2.10 ms (worst 31 ms), 1 frame in 1,686 over 16 ms | the display's refresh rate: met |
| Debug build, scrolling, three page changes and the theme (dev events, 10 s of frames) | 64 a second on average with the pauses of the script between the moves, 8 frames in 641 over 16 ms (1.2 %), build 1.28 ms | not a target (a debug build) |
| Cold start to the first frame, warm shader cache, `since_run` (counter, gallery) | 143 ms and 163 ms medians of 4 starts (the first run of the same measurement: 139 and 136 ms) | < 150 ms: met for the counter, 13 ms over for the gallery in the second run |
| Cold start, empty shader cache, since the process began (the first start of a new binary) | 680 ms and 760 ms (196 and 188 ms of it since `Run`) | proposed: < 1 s |
| Resident memory 10 s after the start, counter and gallery | 193 MB and 227 MB (233 MB animating, 318 MB for the debug build that scrolls); **after step 37.1: 139 MB and 159 MB** (`ps`), the counter's footprint 78 MB (`footprint`) | < 60 MB: **not met** (see below); proposed for macOS: < 250 MB and < 300 MB: met |
| Size of the executable (counter, gallery), release | 24.5 MB (arm64) and 26.1 MB (amd64), 50.5 MB universal; 34.7, 37.3 and 72.0 MB | recorded |

**Targets not met.** The resident memory is three times the target of SPEC §15 (which is the 2020 laptop's, with a driver that is not Metal's). The Go runtime is a part of it (`go_sys_mb` in the log is 90 to 130 MB in these runs); the rest is what a Metal app maps: the frameworks, the Metal device and its shader library, the drawables and the IOSurfaces of the window. Which part is which has not been measured (`vmmap` on the counter would say); the proposed target for macOS is a guess from these numbers, and the exception is item 4 of "Exceptions that need the user's approval". **The raster side.** The "raster" time of an animation at 120 frames a second is 8.15 ms on average (6.24 ms for the rebuilding page): about the length of a frame at 120 Hz, which is what it takes when the renderer waits for the next drawable (the display's rhythm) and is not the cost of drawing; the CPU of the process (40 % and 47 % of one core while animating) is the better number for the work a frame takes. A GPU time per frame (a Metal counter set) is not measured.

**Memory over time** (SPEC §15). The memory tests of the darwin packages carry `glutter_display` (`go test -tags glutter_display -run TestLeaks ./internal/platform/macos ./internal/gpu/metal`): windows opened and closed (with a frame each), window resizes, input method sessions, and Metal buffers, textures and a frame that copies and reads, each compared at N and 4N steps with `internal/leaktest`. Besides the Go heap and the goroutines they compare the handles of the Objective-C registry, the blocks of C memory, the C callbacks of the process (counted by package `dl`: they are never freed, so a scenario that made one for each step would wear them out), the resident memory (a growth of more than 24 MB between N and 4N is a failure) and, for Metal, `currentAllocatedSize` of the device. None grows. `LEAKTEST_SCALE=5` makes the soak five times longer.

### Reports of `scripts/perf-macos.sh -m -u`

### counter (release)

#### glutter-macos perf

- **app**: ./examples/counter
- **build**: release (-tags glutter_release, stripped)
- **where**: macOS 27.2, arm64
- **renderer**: metal: Apple M6

##### Executable

| file | MB |
|---|---|
| arm64+amd64 | 50.55 |
| slice amd64 | 26.06 |
| slice arm64 | 24.47 |

##### Start to the first frame

| shader cache | starts | since Run median (ms) | since process median (ms) | whole run median (ms) | worst since Run (ms) |
|---|---|---|---|---|---|
| empty | 1 | 196.0 | 680.0 | 743.4 | 196.0 |
| warm | 4 | 143.0 | 150.0 | 204.1 | 150.0 |

##### Window of 10 s

| what | value |
|---|---|
| CPU of the process (percent of one core) | 0.0 |
| resident memory at the end (MB) | 185.4 |

### gallery, home page (release)

#### glutter-macos perf

- **app**: ./examples/gallery
- **build**: release (-tags glutter_release, stripped)
- **where**: macOS 27.2, arm64
- **renderer**: metal: Apple M6

##### Executable

| file | MB |
|---|---|
| arm64+amd64 | 72.03 |
| slice amd64 | 37.27 |
| slice arm64 | 34.74 |

##### Start to the first frame

| shader cache | starts | since Run median (ms) | since process median (ms) | whole run median (ms) | worst since Run (ms) |
|---|---|---|---|---|---|
| empty | 1 | 188.0 | 760.0 | 844.0 | 188.0 |
| warm | 4 | 163.0 | 170.0 | 232.5 | 173.0 |

##### Window of 10 s

| what | value |
|---|---|
| CPU of the process (percent of one core) | 0.0 |
| resident memory at the end (MB) | 227.1 |

### gallery, an animation with no input (release)

#### glutter-macos perf

- **app**: ./examples/gallery
- **build**: release (-tags glutter_release, stripped)
- **where**: macOS 27.2, arm64
- **renderer**: metal: Apple M6
- **environment**: GLUTTER_GALLERY_PAGE=data GLUTTER_GALLERY_ANIMATE=1

##### Executable

| file | MB |
|---|---|
| arm64+amd64 | 72.01 |
| slice amd64 | 37.27 |
| slice arm64 | 34.72 |

##### Start to the first frame

| shader cache | starts | since Run median (ms) | since process median (ms) | whole run median (ms) | worst since Run (ms) |
|---|---|---|---|---|---|
| empty | 1 | 246.0 | 0.0 | 5792.7 | 246.0 |

##### Window of 10 s

| what | value |
|---|---|
| CPU of the process (percent of one core) | 40.3 |
| resident memory at the end (MB) | 233.0 |

##### Frames (the seconds that had a frame)

| what | value |
|---|---|
| seconds, frames | 14, 1685 |
| frames a second: mean, lowest, highest | 120.4, 119, 121 |
| build: average, worst (ms) | 0.17, 30.97 |
| raster: average, worst (ms) | 8.15, 18.82 |
| frames over 16 ms | 1 (0.1%) |
| Go heap: highest, last; from the system (MB) | 86, 80; 126 |

### gallery, a full rebuild in every frame (release)

#### glutter-macos perf

- **app**: ./examples/gallery
- **build**: release (-tags glutter_release, stripped)
- **where**: macOS 27.2, arm64
- **renderer**: metal: Apple M6
- **environment**: GLUTTER_GALLERY_PAGE=buttons GLUTTER_GALLERY_REBUILD=1

##### Executable

| file | MB |
|---|---|
| arm64+amd64 | 72.01 |
| slice amd64 | 37.27 |
| slice arm64 | 34.72 |

##### Start to the first frame

| shader cache | starts | since Run median (ms) | since process median (ms) | whole run median (ms) | worst since Run (ms) |
|---|---|---|---|---|---|
| empty | 1 | 178.0 | 0.0 | 5775.6 | 178.0 |

##### Window of 10 s

| what | value |
|---|---|
| CPU of the process (percent of one core) | 47.3 |
| resident memory at the end (MB) | 232.6 |

##### Frames (the seconds that had a frame)

| what | value |
|---|---|
| seconds, frames | 14, 1686 |
| frames a second: mean, lowest, highest | 120.4, 119, 121 |
| build: average, worst (ms) | 2.10, 31.20 |
| raster: average, worst (ms) | 6.24, 26.70 |
| frames over 16 ms | 1 (0.1%) |
| Go heap: highest, last; from the system (MB) | 92, 89; 118 |

### gallery, scrolling, changing pages and the theme (debug build: dev events)

#### glutter-macos perf

- **app**: ./examples/gallery
- **build**: debug
- **where**: macOS 27.2, arm64
- **renderer**: metal: Apple M6
- **environment**: GLUTTER_DEV_EVENTS=wait:1s;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:300ms;wheel:650,400,0,-300;wait:40ms;wheel:650,400,0,-300;wait:300ms;tap:100,482;wait:1200ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:300ms;wheel:650,400,0,-300;wait:40ms;wheel:650,400,0,-300;wait:300ms;tap:100,526;wait:1200ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:300ms;wheel:650,400,0,-300;wait:40ms;wheel:650,400,0,-300;wait:300ms;tap:100,218;wait:1200ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:40ms;wheel:650,400,0,150;wait:300ms;wheel:650,400,0,-300;wait:40ms;wheel:650,400,0,-300;wait:300ms;tap:1072,28;wait:1200ms;tap:1072,28;wait:1200ms;tap:100,86;wait:1200ms;wait:1s

##### Executable

| file | MB |
|---|---|
| arm64+amd64 | 106.42 |
| slice amd64 | 54.86 |
| slice arm64 | 51.55 |

##### Start to the first frame

| shader cache | starts | since Run median (ms) | since process median (ms) | whole run median (ms) | worst since Run (ms) |
|---|---|---|---|---|---|
| empty | 1 | 204.0 | 0.0 | 13348.1 | 204.0 |

##### Window of 18 s

| what | value |
|---|---|
| CPU of the process (percent of one core) | 11.9 |
| resident memory at the end (MB) | 318.1 |

##### Frames (the seconds that had a frame)

| what | value |
|---|---|
| seconds, frames | 10, 641 |
| frames a second: mean, lowest, highest | 64.1, 4, 88 |
| build: average, worst (ms) | 1.28, 32.31 |
| raster: average, worst (ms) | 7.22, 14.21 |
| frames over 16 ms | 8 (1.2%) |
| Go heap: highest, last; from the system (MB) | 158, 110; 200 |

## Games (step 31.11)

The targets of SPEC §28.6, measured on the Ryzen 9 6900HX with the Radeon RX 6800M (RADV), through `.claude/no-nvidia.sh`. The numbers are in the table of "Decided in step 31.11" of that section; how to run them:

| What | Command |
|---|---|
| A frame of `examples/game3d` at 1920x1080 | `.claude/no-nvidia.sh -- env GLUTTER_BENCH_GPU=hardware go test -tags glutter_display -run '^$' -bench DisplayGame -benchtime 300x ./viewport3d` (704 fps, 0.36 ms of CPU) |
| The program's own part of a frame | `go test -run '^$' -bench Tick ./examples/game3d` (0.43 ms, 0 allocations) |
| Reading two pads in a frame | `go test -run '^$' -bench ReadPads ./gamepad` (0.3 µs, 0 allocations) |
| The mixing of a game's streams, 10 ms of 48 kHz stereo | `go test -run '^$' -bench Mix ./audio` (0.14 ms, 0 allocations) |
| The latency of the output on Linux | `scripts/headless-audio.sh -- go test -tags glutter_audio -run TestLiveOutputLatency -v ./internal/platform/linux/pulse` (median 19 ms) |
| Ten minutes of sound while the UI draws | `GLUTTER_AUDIO_SOAK=600 scripts/headless-audio.sh -- go test -p 1 -tags glutter_audio -run TestLiveNoGapWhileDrawing -v ./internal/platform/linux/pulse` |

**Target not met: ten minutes of sound with no gap.** In four runs of 600 s with the software renderer drawing 60 frames a second, the recording of the monitor had one or two glitches each (a block of exactly 128 frames, at a multiple of 128 frames; the test now logs where the jumps are), though the monitor got every frame, the server ran out of frames 0 times and the handler was never kept waiting more than 8.4 ms; runs of 90 s have none. The logs of the server are empty. It is reported to the owner: the cause (the recording of the monitor, or the null sink's graph, at the private server's 128-frame quantum) was not found, and the test is not changed to pass.

What was changed for the numbers: `Gamepads.AppendPads` (a frame of a game no longer makes a slice of the pads), and the pad's listeners are no longer copied for each event (`internal/pads`).

## A game on the web (step 67.13)

The owner's request of 2026-12-02: the speed of a game on WebGPU in Chrome. `examples/game3d` (Coin Run: a skinned character, a PBR level with a shadow, coins, a Material HUD; the view draws at every frame) measured with `glutter-web perf` in headless Chromium 158 on WebGPU on the Radeon RX 6800M (RADV, through `--enable-features=Vulkan --use-angle=vulkan`), 15 s, through `.claude/no-nvidia.sh`. "UI thread" is the engine's build and raster of a frame (`GLUTTER_FRAME_STATS=1`): the Go code and the calls into the browser that it makes. Headless Chromium calls `requestAnimationFrame` at most 120 times a second, so the frame rate stops there; the UI thread is the number to read.

| | Before | After |
|---|---|---|
| Release, 1536x864 at 1.25: UI thread a frame | 7.97 ms (build 3.79, raster 4.18) | **3.05 ms** (build 1.10, raster 1.95) |
| Release, 1536x864 at 1.25: worst second, average frame | 10.18 ms | 3.37 ms |
| Release, 1536x864 at 1.25: longest gap between two frames | 116 ms (7 gaps over 33 ms) | 46 ms (3) |
| Release, 1536x864 at 1.25: CPU of the browser | 131% of a core | 84% |
| Release, 1920x1080 at 1: UI thread a frame | 6.37 ms | **2.77 ms** |
| Debug: frames a second | 16 | **120** |
| Debug: UI thread a frame | 61.7 ms | **3.6 ms** |
| Native Vulkan (`BenchmarkDisplayGame`, for comparison) | 0.284 ms of CPU | 0.284 ms (unchanged) |

What the time went to, from a V8 profile of the release build (share of the main thread's samples), and what was done:

| Before | What it was | Done |
|---|---|---|
| 29% | `webgpu.Device.makeBindGroup`: the explicit contract makes bind groups for one frame, so every group was made again in every frame, a descriptor built in Go property by property | the WebGPU device keeps its groups between frames (`groupcache.go`) |
| 15% | `BeginRenderPass`: the descriptor was Go maps | the helper builds it from numbers (`beginPass`) |
| 17% | `runtime.addspecial` and `SetFinalizer`: every JavaScript object or string that `syscall/js` makes gets a Go finalizer | gone with the two above |
| 27% | the calls of the 3D view's draws (five a draw), each one crossing into JavaScript | a render pass is a command stream that the helper replays at `End` (`handles_js.go`); now 6% |
| 7% | `frameBuilder.intern` hashed a paint spec of about 130 floats for every paint | a plain paint gets the zero spec without hashing it |
| 4% (and growing with the square of the moving items) | every `Item.SetTransform` made `Scene.Bounds` walk every item, because the view gives the bounds to the camera at each change | the bounds stay exact with a union when the item was inside them: `BenchmarkMoveAThousandItemsInsideALevel`, 389 ms → 0.93 ms natively |
| debug: 91% | `gpu`'s goroutine check walked the stack on wasm (`goid.ID`) for every command, view and write | those calls check it only where `goid.TokenIsCheap` (amd64, arm64) |

What is left, after: half of the main thread is the browser's own WebGPU work (Dawn's encoding and its bindings), the 2D renderer flattens the whole scene again in every frame (24%, most of it the HUD's glyphs: `textdraw.expandIn`, 17%), and a few gaps of 40 ms a run, which the profile does not tie to a function.

How to measure and how to profile:

```
# the numbers (release; -debug for a debug build; -width 1920 -height 1080 -scale 1 for the other size)
.claude/no-nvidia.sh -- go run ./cmd/glutter-web perf -browser chromium -renderer webgpu -loads 2 -measure 15s ./examples/game3d

# a V8 profile of the page: -symbols keeps the names of Go's functions in a release build, and V8 writes
# isolate-*-v8.log into the current directory (the biggest one is the page's); the processor is Node's
GLUTTER_WEBTEST_FLAGS="--no-sandbox --js-flags=--prof" .claude/no-nvidia.sh -- go run ./cmd/glutter-web perf -browser chromium -renderer webgpu -symbols -loads 1 -measure 15s ./examples/game3d
node --prof-process isolate-<the biggest>-v8.log          # bottom-up, with the callers
node --prof-process --preprocess isolate-<...>-v8.log      # JSON of every sample with its stack, for inclusive shares
rm isolate-*-v8.log

# the bounds of a scene with a thousand moving items, natively
go test ./viewport3d -run '^$' -bench MoveAThousand
```

## 3D on WebGL 2 (step 67.11)

The targets of SPEC §27.13: `examples/cad` with its sample model and the level of `examples/game3d` hold 60 frames a second in Chromium with `?GLUTTER_RENDERER=webgl` on the owner's machine; the million triangles of §27.10 are measured with no target. Headless Chromium 158 on the Radeon RX 6800M (RADV; WebGL 2 through ANGLE on Vulkan, WebGPU through Dawn on Vulkan), 1536x864 at a ratio of 1.25, release builds, 15 s of measurement after the start, through `.claude/no-nvidia.sh`, one measurement at a time, 2026-12-02. "Main thread" is the engine's build and raster of a frame (`GLUTTER_FRAME_STATS=1`). `cad` draws only when something changes, so it is measured with a drag that keeps the camera orbiting (`glutter-web perf -drag 768,480`: the primary button held and the pointer going round a circle, a move every 4 ms, from step 67.11). Headless Chromium calls `requestAnimationFrame` 120 times a second: a frame that takes more than 8.3 ms of the main thread is drawn at every second call, 60 a second. With `--disable-frame-rate-limit` it calls it as often as the page can draw, which shows what the page can do.

| | WebGL 2 | WebGPU |
|---|---|---|
| `cad` orbiting, before the step | 32.2 fps, main thread 28.9 ms a frame | 47.6 fps, 19.2 ms |
| `cad` orbiting, after | **58.1 to 59.0 fps**, 8.7 to 10.0 ms (three runs) | 55.6 fps, 10.4 ms |
| `cad` orbiting, after, no frame-rate limit | 106.9 fps, 6.0 ms | 134.1 fps, 6.4 ms |
| `game3d`, the level | **120.5 fps** (the browser's rate), 4.45 ms | 120.0 fps, 2.68 ms |
| `game3d`, no frame-rate limit | 51.0 fps, 2.55 ms, with pauses of up to 813 ms | 603.6 fps, 1.40 ms |
| The million triangles with edges (1920x1080, 4x multisampling, 300 frames, at most two in flight) | 273.0 fps, 0.66 ms (Firefox: 184.6 fps, 0.90 ms) | 423.4 fps, 0.55 ms (Firefox: 20.0 fps, 0.98 ms) |

The million triangles are drawn by the page apps of the browser tests (`TestBrowserBenchMillionTrianglesOnWebGL` in `internal/gpu/gles`, `…OnWebGPU` in `internal/gpu/webgpu`; debug builds; the loop sleeps a millisecond between two looks at the GPU, which gives the browser its event loop, so the frame rate is a floor). `game3d` on WebGL without the frame-rate limit pauses for up to 813 ms while its main thread needs 2.6 ms a frame: unthrottled WebGL fills Chromium's queue to the GPU process; with the limit it holds 120 frames a second with no frame over 16 ms. Firefox's WebGPU on Linux draws the million triangles at 20 frames a second with the same main thread: the time is in the browser.

**What was changed for the numbers** (`cad` orbiting was 32 frames a second on WebGL; a V8 profile of the release build showed where the main thread went):
- **The coverage atlas evicted no empty tile** (`internal/gpu/atlas.go`). A mask tile that covers nothing is cached as an empty entry, so that it is not rasterized again; nothing ever evicted one, so a view whose shapes change at every frame (the view cube of `cad` turning with the camera) added empty entries for as long as it ran, and the search for a slot to evict walked them all, with the tiles of the other sizes (17% of the main thread). An atlas now keeps one list of the tiles of each size and one of the empty tiles, at most 16,384 of them, the least recently used going first but never one of the frame; the slot to evict is the back of its list. `TestLeaksNoEmptyTilesInTheAtlas` failed before (49,104 entries after 491 frames of new empty tiles). On WebGL this took `cad` to 41 frames a second; it is the same on every renderer that draws paths with the coverage atlas (`gles` and the explicit renderer on every platform).
- **WebGL's `getError` is a round trip** to Chromium's GPU process. The 2D renderer's device asked it after each upload of a tile into the atlas (and after each copy, buffer write and allocation): 46% of the main thread. On WebGL (`Device.webgl`, from the version string) these are no longer checked one by one, and a frame is checked once in 30: GL keeps the first error until it is asked, so the next check finds it (`TestWebGLChecksTheWritesAtTheEndOfTheFrame`). OpenGL ES on Linux and Android checks as before.

What is left in an orbiting frame of `cad` on WebGL (inclusive shares of the main thread): the 2D renderer rasterizing the masks of paths that change at every frame (36%) and the glyphs of text (12%); the 3D view's own frame is a few percent.

**Memory** (the soak, `TestBrowserSoakGame3DOnWebGL` in `examples`, run with `GLUTTER_WEB_SOAK=1`): ten minutes of `game3d` on WebGL 2 in Chromium (`TestBrowserSoakGame3DOnWebGL` in `examples`, `GLUTTER_WEB_SOAK=1`; a release build; the browser started with `--js-flags=--expose-gc --enable-precise-memory-info`, so that the page collects its JavaScript garbage before each report, every two seconds): 120.4 frames a second; the Go heap 25 MB, then 26 MB; the Go runtime's memory from the system (the WebAssembly memory) 50 MB, then 53 MB; the JavaScript heap 3.1 MB, then 3.4 MB, between 2.9 and 3.6 MB throughout (the lows of the first and of the last quarter 2.9 and 3.1 MB). The limits of the test are 16 MB of growth of the Go runtime's memory and of the lows of the JavaScript heap. A first run, without the collections, showed the heap's lows rising by about 47 bytes a frame: that was the measurement, whose counter of `requestAnimationFrame` kept every frame's times for the clicks (`window.glutterFrames`); the page of `glutter-web perf` now empties it at each report. On WebGPU (`GLUTTER_WEB_SOAK_RENDERER=webgpu`, five minutes) the heap goes from 3.6 to 5.0 MB and back, its lows flat: the handles that the garbage collector of Go frees.

How to measure:

```
# cad orbiting and game3d (release builds); -renderer webgpu for WebGPU; GLUTTER_WEBTEST_FLAGS=--disable-frame-rate-limit for no limit
.claude/no-nvidia.sh -- go run ./cmd/glutter-web perf -browser chromium -renderer webgl -loads 2 -measure 15s -drag 768,480 ./examples/cad
.claude/no-nvidia.sh -- go run ./cmd/glutter-web perf -browser chromium -renderer webgl -loads 2 -measure 15s ./examples/game3d

# the million triangles in Chromium and Firefox
.claude/no-nvidia.sh -- go test -tags 'glutter_browser debug_mode' -run BenchMillionTriangles -v ./internal/gpu/gles ./internal/gpu/webgpu

# the soak: ten minutes of game3d on WebGL 2 in Chromium
GLUTTER_WEB_SOAK=1 .claude/no-nvidia.sh -- go test -tags 'glutter_browser debug_mode' -timeout 25m -run SoakGame3D -v ./examples
```

## The software renderer on Linux (step 32.3)

The goal of M32: on a machine with no GPU an idle app whose only change is a blinking text caret must cost at least several times less CPU with `soft` than with `gles` (Mesa's llvmpipe), which is what the Emetos report found slow (SPEC §9.6, "Decided in step 32.3"). The app is `examples/editor` (a release build), whose caret blinks twice a second; each case runs 4 seconds to settle and 20 seconds of measurement, three times. The CPU time is the user and system time of the whole process (every thread, llvmpipe's included) from `/proc/<pid>/stat`, so it is what `top` shows. The display is a headless Sway (pixman, 1280x800, the window 820x460) or Xvfb, and the GL is llvmpipe (LLVM 23.1.2, 256 bits) on both: the machine has 16 threads, so a virtual machine with a few CPUs pays more for `gles`, not less. The machine is the Ryzen 9 6900HX of "Games", through `.claude/no-nvidia.sh`, 2026-11-08.

```
.claude/no-nvidia.sh -- scripts/perf-soft.sh -s 20 -r 3
```

| Display | Renderer | CPU, % of one thread | CPU, ms for each second | Frames a second |
|---|---|---|---|---|
| Wayland | `gles` (llvmpipe) | 45.4, 46.2, 46.0 | 454, 462, 460 | 2.0 to 2.3 |
| Wayland | `soft` (`wl_shm`) | 0.4, 0.4, 0.3 | 4, 4, 4 | 2.0 |
| X11 | `gles` (llvmpipe) | 19.1, 19.1, 19.1 | 192, 191, 192 | 2.0 to 2.1 |
| X11 | `soft` (MIT-SHM) | 0.3, 0.5, 0.5 | 4, 5, 4 | 2.0 |

`soft` costs about 4 ms of CPU for each second of blinking, which is 2 ms for each frame (the build of the frame, the rasterization of one 64x64 tile and the copy of it), where `gles` on llvmpipe costs 90 to 230 ms for each frame: **100 times less on Wayland and 45 times less on X11**, far beyond the goal of several times, so nothing is reported to the owner. Wayland's `gles` is dearer than X11's, probably because the headless Sway has no GPU buffers and Mesa then copies each frame through `wl_shm` (not measured apart). The frames of the framework are the same in both (`GLUTTER_FRAME_STATS=1`: build 0.1 to 0.2 ms, raster of `soft` 0.25 to 0.6 ms for a caret frame).

What these numbers do not say: a frame that changes a large part of the window (a scroll, an animation of the whole page) is rasterized by `soft` on one thread with no vectorized pipeline of a GPU, so it can cost more than llvmpipe's threads on a machine with many CPUs; the damage keeps that to the part that changed. The first frame of `soft` is the whole window (about 9 ms for the editor's 820x460). The cold start of `auto` on such a machine has the Vulkan try and one GLES context that is opened and closed again (SPEC §9.6); `GLUTTER_RENDERER=soft` skips both.

## Text: code-like paragraphs (step 22.6)

A code view draws many short lines of monospace text, each in many styled spans. The
benchmarks of `internal/text/layout` (`bench_test.go`) measure a line of 100 columns of Go Mono
(regular, bold and italic, as a highlighter makes them) in 5, 10 and 20 spans, and a page of
50 such lines:

```
go test ./internal/text/layout -run xxx -bench Code -benchmem
```

| Benchmark | What it measures | 5 spans | 10 spans | 20 spans |
|---|---|---|---|---|
| `CodeLineBuild` | `ParagraphBuilder` to `Build`: segmentation, font lookup and shaping | 68 µs, 315 allocs | 79 µs, 383 allocs | 87 µs, 507 allocs |
| `CodeLineLayout` | `Layout` of the built line at another width (line breaking, positions) | 8.4 µs, 36 allocs | 6.8 µs, 57 allocs | 13 µs, 88 allocs |
| `CodeLinePaint` | `Canvas.DrawParagraph` into a recorder (a display op) | 0.14 µs, 6 allocs | 0.16 µs | 0.15 µs |
| `CodeLine` | build, layout and paint of a line that changed | 65 µs, 357 allocs | 74 µs, 446 allocs | 96 µs, 601 allocs |
| `CodePage` | 50 lines of 10 spans, built, laid out and painted | 3.2 ms, 22 377 allocs, 5.9 MB | | |
| `CodePageRaster` | the software renderer drawing that page at 900×1000 | 38 ms, 80 421 allocs, 20 MB | | |

(AMD Ryzen AI Max+ 395, 2026-10-22, the machine above; the times vary by about 15% from run
to run on this machine, the allocations do not.)

- **Where the time is.** Almost all of it is in the build, which shapes: a CPU profile of
  `CodePage` has `shapeRuns` at 45% (HarfBuzz `Shape` 18%, `splitPiece` 34%), `measure` at 14%
  and the garbage collector at about 15%. A relayout (`CodeLineLayout`) is a tenth of a build,
  and painting only records a display op: the glyph outlines are made when a renderer draws the
  op (`CodePageRaster`, the software renderer, which is CPU work that a GPU renderer does
  differently). A page of 50 lines is 3.2 ms to build: an editor that builds the lines that
  changed, and keeps the paragraphs of the others, spends 60 to 100 µs per edited line.
- **What was changed.** `Engine.fontsFor` is called for every span of every paragraph and built
  its cache key with `fmt.Fprintf` and a new slice of variations each time: 10% of the profile. It
  now builds the key in a buffer the engine keeps and looks the style up without allocating.
  A line of 20 spans allocated 755 times and now 507; a page 28 593 times and now 22 377.
- **The glyph outline cache** (`maxCachedGlyphs`, 16 384 outlines, and the same for color glyph
  pictures) drops the least recently used entry when it is full. Before, it was emptied, so
  a page of text that crossed the limit drew every outline again at once.

## Text: the cache of shaped runs (step 22.10)

An editor builds again lines whose spans mostly did not change, so the engine keeps what it
works out of a text between builds (SPEC §10, "Shaped run cache"). The same benchmarks of
`internal/text/layout` (`bench_test.go`) measure it, with the lines of step 22.6 (100 columns of
Go Mono in 5, 10 and 20 spans); `forgetText` empties the caches for the cold ones:

```
go test ./internal/text/layout -run xxx -bench Code -benchmem
```

**The profile that decided the work** (`CodeLineBuild` and `CodePage` before the step; the
build of a paragraph was 15.2 s of the 22.6 s sampled):

| What | Share of the build |
|---|---|
| HarfBuzz `Shape` | 27% |
| `shaping.Segmenter.Split` (go-text's own bidi again, 15%, then the scripts) | 20% |
| the UAX #14 line breaks (`measure`) | 14% |
| the grapheme clusters (`measure`) | 14% |
| `SplitByFace`, `fontsFor` (twice per span), the metrics of the face | 12% |
| the first layout, at infinite width, that `BuildParagraph` made and `TextPainter` threw away | 10% |
| the garbage collector | about 15% of all the time |

A cache of the shaped runs alone would have taken the 27%; an unchanged line needs the
rest to go too, so the step keeps the analysis of each text (levels, scripts, breaks, clusters)
in a cache of its own, takes shortcuts for ASCII and left-to-right text, and stops laying out at
build time. The builder kept a copy of the 312-byte `ResolvedTextStyle` of every run three times
(`AddText` growing its slice, `Build`, the paragraph): there is one for each pushed style now.

| Benchmark (same machine and day, medians of 3) | Before (step 22.6 code) | After: the line built again | Faster |
|---|---|---|---|
| `CodeLineBuild` 5 spans | 40.8 µs, 315 allocs, 81 KB | 4.9 µs, 61 allocs, 15 KB | 8.4× |
| `CodeLineBuild` 10 spans | 48.5 µs, 383 allocs, 93 KB | 6.2 µs, 88 allocs, 19 KB | 7.9× |
| `CodeLineBuild` 20 spans | 58.4 µs, 507 allocs, 119 KB | 9.6 µs, 141 allocs, 27 KB | 6.1× |
| `CodeLine` (build, layout, paint), 5 / 10 / 20 spans | 45.0 / 51.8 / 62.7 µs | 9.3 / 10.8 / 14.9 µs | 4.8 / 4.8 / 4.2× |
| `CodePage` (50 lines of 10 spans, built, laid out and painted) | 2.81 ms, 22 377 allocs, 5.9 MB | 0.56 ms, 7 609 allocs, 2.1 MB | 5.0× |
| `CodeLineLayout`, `CodeLinePaint` | 3.5 to 4.3 µs, 87 ns | the same | |

(The laying out of a line, 3.5 to 4.6 µs, is the whole `Layout` of a built paragraph; `BuildParagraph`
no longer does it, so `CodeLine` is the build plus that.) The step asks for at least 5×
on an unchanged line's build: that is met for 5, 10 and 20 spans (the 20-span line is the
closest, at 6.1×; 9.1× against the 87 µs that step 22.6 wrote down).

| Benchmark | 5 spans | 10 spans | 20 spans |
|---|---|---|---|
| `CodeLineBuildCold` (the caches emptied: a line the engine has not seen) | 22.1 µs, 116 allocs | 26.6 µs, 183 allocs | 33.9 µs, 316 allocs |
| `CodeLineBuild` (the same spans again) | 4.9 µs, 61 allocs | 6.2 µs, 88 allocs | 9.6 µs, 141 allocs |
| `CodeLineBuildOneSpanChanged` (one span of the line has another text) | 13.7 µs, 83 allocs | 14.5 µs, 110 allocs | 17.6 µs, 163 allocs |

- **One span changed.** Exactly one run is shaped (`shaped/op` is 1.00: the test
  `TestUnchangedLineShapesNothing` counts the runs that reach the shaper). The rest of the cost is
  the analysis of the text, which is new because the text of the line is: go-text's UAX #14
  segmenter still runs for the whole line (the shortcuts for the clusters and for the script split
  are in the cold numbers too).
- **A page of 50 lines (10 spans) where one line changed**, all 50 built through the engine:
  `CodePageBuildOneLineChanged`, 364 µs, 4 424 allocs, 0.99 runs shaped. A page of lines the engine has
  not seen (`CodePageBuildCold`) is 1.24 ms and 8 389 allocs. The step asks for "about the cost of one
  line's build"; that is **not met**: the page costs 14 times the 26.6 µs of one line that is built from
  nothing, because each of the 49 lines that did not change still costs the builder and the engine
  about 7 µs (6.2 µs for the 10-span line; in a profile of the 20-span line a quarter of that is the
  `ui.ParagraphBuilder` and the styles that the caller makes, before the engine is called). An editor that wants a page to cost one
  line keeps the `Paragraph` of the lines that did not change; the caches make building the ones it
  rebuilds anyway 4 to 8 times cheaper.

- **What does not change.** The first build of a text, as in `CodeLineBuildCold`, is still the cost of
  shaping it (22 to 34 µs, from 41 to 58 before). The raster time (`CodePageRaster`, 36 ms) is not
  touched.

## Text: font fallback (step 28.16)

A character that no font of a style has (a tab, a control character, a zero-width space, an
unassigned code point) made `styleFonts.ResolveFace` parse every font of the style before it fell back
to the first one: `font.NewFont` reads every table and every outline of a file. Emetos listed 62 files for
`monospace` (116 MB on disk), and the first row with a tab parsed all of them: 170 MB of Go heap and
300 MB more resident memory, on the UI thread in the first frame. The search now asks a character map
first (`Collection.Covers`: fontconfig's character set, the `fontscan` footprint, the `winfonts` and
`androidfonts` reading, else the `cmap` table alone) and parses a font only when it can have the glyph;
the control and default-ignorable characters resolve to the first face with no search.

```
go test ./internal/text/layout -run xxx -bench FirstLayoutManyFonts -benchtime=3x -count=3 -benchmem
```

`BenchmarkFirstLayoutManyFonts` builds and lays out the 10 000 lines of a Go file with tabs (the
indentation and the tab before a comment are spans of their own, as a highlighter makes them), in a
style whose `monospace` lists 60 fonts: the outlines of Roboto (2.3 MB each, 141 MB in all), each
under another character map, of which only the first and the last have Latin. Every iteration starts
with a collection and an engine that have parsed nothing. The "before" is the tree of step 28.15 with
only a counter of `Collection.load` added; the machine is the one of the other sections (32 cores, `GOMAXPROCS`
unset).

| | time (3 runs) | allocated | allocations | fonts parsed |
|---|---|---|---|---|
| before | 640, 643, 648 ms | 1 657 MB | 7.72 million | 60 |
| after | 172, 177, 234 ms | 315 MB | 1.15 million | 1 |

The first layout is 3.7 times faster at the best, and allocates a fifth of the memory (the 60
parses were 1.34 GB of the 1.66 GB). What is left is the first font's parse (Roboto 2.3 MB) and the shaping of the
lines. The change is on the first look-up of each character of a style; the answer is kept per character
as before. The `cmap` of a font that no matcher knows is read once and kept; fontconfig and `fontscan`
keep their own sets, so a font that is only looked at costs no read.

go-text cannot read outlines lazily (`font.NewFont` parses `glyf`, `CFF ` and the other tables at once), so
the font that is chosen is still parsed in full (SPEC §10, "Decided in step 28.16").

## Cold start (step 27.10)

`scripts/perf.sh -n 5 -s 5` (the counter, release tags, headless Sway 1920×1080 at 1.25, Mesa's llvmpipe for GLES, the
AMD GPU of this machine (RADV) for the Vulkan try), 2026-10-25. The script now starts the counter with three states of
the caches (Glutter's shader cache, SPEC §9.7, and Mesa's own disk cache, which `MESA_SHADER_CACHE_DIR` moves): both empty
(a machine that never ran the app), the driver's warm and Glutter's empty, and both warm. The parts come from
`GLUTTER_FRAME_STATS=1`: the renderers tried that failed, the GPU context, the shaders, the rest of the frame.

| Cold start to the first frame, median of 5 (from the start of the process) | `auto` (Vulkan tried first) | `GLUTTER_RENDERER=gles` |
|---|---|---|
| both caches empty | 4090 ms | 3570 ms |
| the driver's cache warm, Glutter's empty | 960 ms | 330 ms |
| both warm | 960 ms | 320 ms |

| Part of the first draw, last start (ms) | both empty | driver's warm | both warm |
|---|---|---|---|
| `auto`: the Vulkan try that fails | 592 | 612 | 614 |
| GPU context (EGL, llvmpipe) | 137 | 155 | 161 |
| the 4 programs of the counter's first frame | 231 (compiled) | 64 (compiled) | 61 (from Glutter's cache) |
| the frame itself (llvmpipe JIT of the first draws, the rest) | 2875 | 37 | 38 |
| first draw, all of it | 3835 | 869 | 875 |

What the numbers say:

- **The cache works and counts as designed** (the second start finds 4 of 4 programs, `built=0 from_cache=4`; the display
  test `TestDisplayASecondStartFindsEveryProgramInTheCache` checks it), **but on Mesa it buys almost nothing**: Mesa keeps a
  disk cache of its own, so with it warm the programs are compiled in 56 ms (4 of them) and loaded from Glutter's cache in
  42 ms (`GLUTTER_RENDERER=gles`, 14 ms for the counter). The large gain, 3.6 s → 0.3 s, is Mesa's cache: llvmpipe compiles the
  shaders to machine code at the first draw (the "frame itself" row). Glutter's cache is for the drivers that keep nothing of
  their own, and for the start after the driver's cache was cleared or the driver was updated. Where it is measured only
  on a real GPU (the manual check below), the answer may be different.
- **The Vulkan try that fails costs 600 ms of the 960 ms**, on a headless compositor, with `auto`: the machine has a GPU
  that Vulkan chooses and cannot present to the compositor's output, so the try ends at the swapchain, after the instance, the
  device and the surface were made. With `GLUTTER_RENDERER=gles` the same start is 320 ms. On a desktop with a compositor that
  gives the GPU buffers the Vulkan try succeeds and this cost is not paid. **Decision for the user**: whether `auto` should try
  GLES first where Vulkan presents to no output (SPEC §9.6 says `auto` tries Vulkan first; this changes it). Nothing was changed.
- **What is left of the 150 ms target** on this machine is the context (140–160 ms: EGL display and context on llvmpipe), the
  programs (40–60 ms), and about 85 ms of the framework before the first draw. A GPU driver starts faster than llvmpipe; the
  reference laptop has to say.

The Vulkan pipeline cache was checked on the GPU of this machine (`TestPipelineCacheSurvivesAClose`, offscreen, no window): the
second device loads what the first saved, a cache with another vendor in its header is not given to the device, and the file
is replaced. lavapipe returns a header that is cut short for an empty cache, so nothing is saved there.

## What was changed for the numbers

Before this step the full rebuild of the gallery was 14.6 ms. The profile was dominated by
`Theme.of`, which made a localized copy of the whole theme (and of its two text themes,
every style of them) on each call. Now:

- `ThemeOf` keeps the localized copy in the `ThemeData` it was made from, one per script
  category (SPEC §12.10: Flutter keeps five in a static). 14.6 ms → 4.4 ms; a rebuild
  of the gallery page now allocates 3.1 MB.
- The shaders are compiled when a frame first needs them, not all at the start
  (`Device.CompileAll` compiles all of them, for the tests).
- `Guard` of a build (the error handler of `ErrorWidget`) no longer makes the build
  context's description at every call (`GuardLazy`).
- The binding runs the persistent frame callbacks without copying the list.

## Exceptions that need the user's approval

These are listed because the "Done when" of step 17.4 asks for it. The user was not
available during this work, so they are **pending approval**.

1. **Cold start, 300 ms against 150 ms.** About 185 ms of it is the opening of the EGL
   display and the creation of the context in Mesa's software driver; the framework's own
   part (fonts, the first build and layout, the first paint) is about 100 ms. A GPU driver
   starts faster; this has to be measured on the reference laptop. If it is still above
   150 ms there, the next work is to load the fonts in parallel with the window creation.
2. **Resident memory, 287 MB against 60 MB.** The Go runtime holds 41 MB; the rest is
   llvmpipe (its JIT, its thread stacks and its textures), the Wayland buffers and the
   mapped executable and fonts. Same remark: it needs the reference hardware.
3. **Allocations of a frame in which a `CustomPaint` repaints.** A recorded display op
   keeps its `Paint` by value (152 bytes), so an op is about 200 bytes and a frame that
   repaints N ops allocates N × 200 bytes. The target holds for frames that do not repaint
   (a transform, an opacity or a scroll offset animation, 932 B). Lowering the size of
   `Paint` (pointers for the shader and filters) is a change of the `ui` API and of the
   layout of every op; it is not done here.

4. **Resident memory on macOS, 139 MB (counter) against 60 MB** (193 MB before step 37.1, which found the biggest part, below). The Go runtime asks the system for 90 to 130 MB (`go_sys_mb`); the rest is what a Metal app maps (see "macOS (step 33.15)"). The target is the 2020 laptop's; it needs the owner's decision (a target for macOS of 250 MB for the counter is proposed in SPEC §15) and, to get lower, a measurement of what the process maps with `vmmap`.

## iOS (step 35.9)

`go test -p 1 -tags glutter_ios -run 'TestSimulatorPerformance|TestAnimatingAppMemoryStaysFlat' -v ./internal/iostest` (`internal/iostest/perf_test.go`; `GLUTTER_IOS_PERF_REPORT=<file>` writes the table), release builds made by `glutter-ios` for the Simulator (`-tags glutter_release`, stripped, ad hoc signed), Metal, 2026-11-10. **On the Simulator only, and on the machine of the macOS section (the Apple M6 Mac, macOS 27.2, an iPhone Simulator of iOS 27.2).** A Simulator app is a process of the Mac that draws with the Mac's GPU, so these are the Mac's numbers for a Glutter iOS app, not an iPhone's: they are for noticing regressions between steps, and the numbers of a phone (ProMotion, the A-series CPU, jetsam) are the owner's (`docs/MANUAL-CHECKS.md`, 35.9). The Simulator booted by the harness has no screen, so its display links do not fire and the frames are paced by the timer that the engine falls back to after 300 ms (SPEC §30.2): the frame rate below is that timer's (about 53 frames a second), not the display's. The CPU time and the resident memory are `ps`'s for the app's process, over a window of 10 s that begins 3 s after the first frame; "since process start" is not known on iOS (the engine reads it from the process table of Linux and macOS only).

| App | Executable | Start to the first frame (wall, since Run, since process start) | Memory at 3 s and at 13 s | CPU in 10 s | Frames a second (mean, min, max) | Build and raster (mean) | Frames over 16 ms |
|---|---|---|---|---|---|---|---|
| counter | 24.0 MB | 1.6s, 160ms, not known | 199 MB and 199 MB | 0 % | 0.0, 0, 0 | 0s and 0s | 0.0 % |
| gallery | 34.7 MB | 430ms, 143ms, not known | 220 MB and 218 MB | 0 % | 0.0, 0, 0 | 0s and 0s | 0.0 % |
| animations | 19.4 MB | 390ms, 133ms, not known | 218 MB and 221 MB | 10 % | 52.7, 48, 55 | 110µs and 880µs | 0.0 % |

The first row's wall time of 1.6 s is the first launch of an app on a Simulator that the harness has just booted (the system starts the app's services then); the later rows are 0.4 s from the command to the line of the first frame, of which the engine's own time from `Run` to the frame is 130 to 160 ms. The executables are 24 MB (counter), 35 MB (gallery) and 19 MB (animations: no Material). An idle app draws nothing and uses no CPU, as on the other platforms; the animation takes 10 % of a core for 53 frames a second, of which 0.11 ms is the build and 0.88 ms the renderer's calls (the Metal drawable's wait is not in them at this pacing).

**Memory over time.** `TestAnimatingAppMemoryStaysFlat` runs an app that animates for ever (`internal/iostest/spinner`) for 60 s (`GLUTTER_IOS_SOAK=<seconds>` for a longer one) and reads the resident memory every 5 s after the first 15: 195 MB at 15 s, then 195, 193, 192, 192, 191, 191, 191, 191, 191, 191, 191 and 191 MB (it goes down by the 4 MB that the first seconds map and the system gives back), and the Go heap of the app's statistics does not grow; the test fails for a growth of 30 MB in the resident memory or 10 MB in the heap. The framework's own memory tests (`TestLeaks*` of the packages, `LEAKTEST_SCALE=5`) run on the Mac, where the framework and the shared Darwin code are the same.

**Targets not met.** The resident memory of 199 to 221 MB is more than three times the 60 MB of SPEC §15, for the reasons of the macOS section (the Go runtime's 90 to 130 MB and what a Metal app maps); on a phone jetsam's limit for an app is in the gigabytes, so it is not a risk, but the number on a phone is the owner's. The frame rate on a ProMotion phone (120 frames a second with `CADisableMinimumFrameDurationOnPhone`) and the cold start of a never-run app on a device are not measured.

## Pending

- Windows: the same numbers on the owner's PC (Task Manager and `GLUTTER_FRAME_STATS=1`, `docs/MANUAL-CHECKS.md` 28.15), the allocations of an animation-only frame (`go test -bench -benchmem`), and the confirmation of the proposed targets of SPEC §15 ("Windows"); `scripts/perf-windows.sh` is Wine's table until then (see "Windows (step 28.15)").
- macOS: the same numbers on another Mac, an Intel one in particular (`scripts/perf-macos.sh`), what the resident memory is made of (`vmmap`), the GPU time of a frame, and the confirmation of the proposed targets of SPEC §15 ("macOS"); see "macOS (step 33.15)".
- Android: the same numbers on the owner's phone (`scripts/perf-android.sh -d <serial>`), and the frame rate of the gallery there (see "Android (step 26.5)"); the targets of SPEC §15 are proposed from the emulator until then.
- Text: the benchmarks of steps 22.6 and 22.10 were not run under `GOOS=js`. A page where one line changed still costs 14 lines (see "Text: the cache of shaped runs"): the next step would be to skip the builder and the analysis for a line whose content is the same as the last frame's, which only the caller knows.
- The web table: measure the targets again with a real display, and Firefox on a GPU (the Firefox numbers here are Mesa's software rasterizer). The two targets that are not met (sizes, late frames) need the user's decision (see "Targets not met" under Web).

- The cold start with the GPU of the reference hardware, in the user's session: `scripts/perf.sh` (it needs a compositor that gives the GPU buffers, which a headless one does not), and the table above with the shader cache empty and warm (step 27.10).
- Run `GLUTTER_RENDERER=gles scripts/perf.sh` and `GLUTTER_RENDERER=vulkan scripts/perf.sh` (a headless compositor cannot present GPU buffers: use the benchmarks of the gallery with `GLUTTER_FRAME_STATS=1` on the desktop) on a machine with a GPU, and record the comparison of step 20.7.
- Measure again on the reference hardware (Iris Xe, 1920×1080 at 1.25): the cold start,
  the memory and the raster time.
- iOS: the same numbers on an iPhone and an iPad (Xcode's Instruments or `devicectl`, the frame rate of the gallery and the animation with ProMotion, the cold start of an app the system has never run, the memory against the system's limit), what the resident memory is made of (`vmmap`), and the GPU time of a frame (`docs/MANUAL-CHECKS.md`, 35.9).

## macOS memory (step 37.1)

`vmmap -summary`, `footprint` and a heap profile of the counter (release build, 2026-11-10, the Mac of the macOS section). The counter's footprint was 121 to 148 MB (the Go heap about 100 MB dirty, the rest the system's frameworks, Metal and the window). A heap profile of the live heap after a collection (41 MB) said that 90 % of it was `go-text`'s `newGvar`: the system font `/System/Library/Fonts/SFNS.ttf`, a variable font of 7.8 MB, is parsed for the first text, and `font.NewFont` unpacked the deltas of the 'gvar' table of every glyph. `third_party/typesetting` (since 1.21.2 `internal/third_party/typesetting`) now unpacks a glyph's data the first time the glyph is drawn with variations (SPEC D39); the same outlines come out.

| | Before | After |
|---|---|---|
| Go heap at the first frame (`go_heap_mb`) | 60 MB | 15 MB |
| Go memory from the system (`go_sys_mb`) | 104 MB | 39 MB |
| Footprint of the counter, 12 s after the start (`footprint`) | 121 MB (148 MB in the first run) | 78 MB |
| Resident memory at the end of the 10 s window (`ps`), counter and gallery | 193 MB and 227 MB | 139 MB and 159 MB |

`debug.FreeOSMemory()` after the start was tried and takes 5 MB more (73 MB): not done. What is left is the system's: the frameworks Metal and AppKit map, the window's surfaces (`IOSurface`, `IOAccelerator`) and about 15 MB of `malloc`. The 60 MB target of SPEC §15 stays the Linux laptop's; for macOS the proposed 250 MB and 300 MB are met by a wide margin. On the iOS Simulator the animating app went from 195 MB to 183 MB (`TestAnimatingAppMemoryStaysFlat`, still flat: 181 to 183 MB over 60 s), and the counter, gallery and animations rows of the table above from 199, 220 and 218 MB at 3 s to 182, 218 and 200 MB (a gain of 2 to 18 MB, not 60: an iOS Simulator app carries more of the system than a macOS one, and the gallery's text is mostly Roboto, which is small). Linux, when `fontconfig` gives a variable font: not measured here.

## The software renderer for the view of an app (step 45.1)

Emetos draws the views of its Remote Work with `soft` on the host (`offscreen.NewView`), and measured a frame of its workbench at 1920x1080 with 1.17.2: about 80 ms and 158 MB for a typed character or a scroll, of which about 150 MB were the coverage masks of rectangular clips (`newAccum`, `accum.mask`, `clip.intersect`, `threshold`), 44% of the raster time was making them, and the garbage collector took 30% of the frame's CPU. A clip to a rectangle on whole pixels now narrows the clip's bounds and makes no mask, and a fill of such a rectangle is composited without one (SPEC §12.10); the pixels are the same.

`BenchmarkRectangleClips` of `internal/gpu/soft` is a frame of that kind (four panes at 1920x1080, each a hard-edge clip layer with an anti-aliased one inside it, and 53 rows that each clip and fill two rectangles), on the Linux laptop of this file, 2026-11-14:

| | Before (1.17.2) | After |
|---|---|---|
| Time of the frame | 100.9 ms | 4.3 ms |
| Memory allocated by the frame | 149.7 MB | 57 KB |
| Allocations | 9,644 | 667 |

Emetos's own trial of the clip part alone, in a copy of 1.17.2, took its frames from 80 ms to 42 ms; the fill of rectangles (`fillPolys`, `compositeRow`) was 65% of what was left.

## The damage of a layer that was painted again (step 45.2)

Before this step a layer whose picture was recorded again was redrawn whole, whatever it drew: with `soft` (an `offscreen` view, a window without a GPU) a typed character or a rebuild above a `LayoutBuilder` cost the layer. The damage tracker now compares what the pictures draw, operation by operation (SPEC §12.10), so the redrawn pixels are those of the operations that differ. `offscreen.TestAPictureRecordedAgainDamagesWhatItChanges` (rows of text in a `Container` with a decoration, 480x360, through the detacher and a `Surface`):

| Change | Pixels redrawn before | After |
|---|---|---|
| A rebuild that changes nothing | 172,800 (everything) | 0 (and nothing is painted again without a `LayoutBuilder`) |
| A rebuild of a `LayoutBuilder` that changes nothing | 172,800 | 0 |
| A row whose text changed | 172,800 | the tiles of the row, at most 61,440 |

What it costs: the tracker hashes each operation of a picture once, when it first sees the picture, and in every frame it puts an item for each operation of each picture (at most 768 for a picture, which is folded into a grid past 512 operations) into the tiles it reaches, where it put one item for each picture. `BenchmarkDamageOfKeptPictures` of `internal/gpu` (an update of 40 kept pictures of 31 operations each at 1920x1080, 2026-11-14, the Linux laptop of this file while other tests ran): 12 µs before, 65 µs after, with 2.3 KB allocated instead of 4.6 KB.

## 3D scenes of many items, beside three.js (step 70.1)

Glutter 1.18.1 and 1.18.2 beside three.js 0.187.0 (`WebGLRenderer` and `WebGPURenderer`), headless Chromium on the Radeon RX 6800M (RADV), 2026-12-05, through `.claude/no-nvidia.sh`, one browser at a time. Each draws the same geometry along the same camera path into a 1920x1080 target with 4x multisampling, with at most six frames in flight; 3 s of measurement, the median of three runs, in frames a second. (With two frames in flight the numbers were those of the browser's report that a frame is done, not of the drawing.) The pictures cover the same pixels on WebGPU. "Mesh" is an object for each item, "fast path" is `InstancedMesh`, or `BatchedMesh` for the items that have meshes of their own. The benchmark was a page outside the repository; three.js is not a dependency.

| Scene | API | 1.18.1 | 1.18.2 | three.js, Mesh | three.js, fast path |
|---|---|---|---|---|---|
| A mesh of 1,002,528 triangles | WebGL 2 | 574 | 1,963 | 2,079 | |
| | WebGPU | 1,977 | 1,918 | 2,237 | |
| 10,000 items of one mesh | WebGL 2 | 277 | 4,946 | 77 | 4,228 |
| | WebGPU | 354 | 3,944 | 36 | 7,302 |
| 10,000 items of 10,000 meshes | WebGL 2 | 10 | 5,236 | 32 | 376 |
| | WebGPU | 32 | 3,993 | 22 | 620 |
| 10,000 items of one mesh, all moving | WebGL 2 | 64 | 453 | 73 | 2,491 |
| | WebGPU | 66 | 404 | 16 | 1,538 |

What is still slower than three.js: the items that all move (2.1 to 2.3 ms of the main thread a frame, against 0.4 to 0.6: `InstancedMesh` writes the numbers straight into the buffer, and an `Item` has a transform in float64, bounds and listeners), and a steady frame of few draws on WebGPU (0.11 ms against 0.07: the calls from WebAssembly).

On the recording device (the CPU of the renderer and of package `gpu`, release build): a steady frame of 10,000 items 0.011 ms, of 10,000 items with a mesh each 0.011 ms (the target of 4 ms, which step 30.13 did not meet), and a frame after the camera moved 0.006 ms (0.71 ms before).

## 2D frames (step 71.2)

`docs/BENCHMARKS.md` has the comparison with other toolkits. On the Linux laptop of this file in its low-power mode, the CPU time of a frame that changes one bar among 2,000 texts went from 13.9 to 3.9 ms at 60 frames a second, a scrolling list of text rows from 3.7 to 2.4 ms, and 480 changing texts from 30.3 to 18.1 ms.

## Shaped words (step 72.2)

A text that changes is shaped only where its pieces (a word with the spaces before it) are new (SPEC §10, "Shaped word cache").
Measured with `benchmarks/ui` on the laptop of this file in its low-power mode, the scene of 480 texts that all change at every frame
(`cells`), at 60 frames a second, the median of three runs of 4 seconds, the build of `step-72.1` beside the step's:

| | Before | After |
|---|---|---|
| CPU time of a frame | 17.6 ms | 14.2 ms |
| The shaper (`HarfbuzzShaper.Shape`, from a CPU profile of 6 seconds) | 2.7 ms a frame (15.6% of the samples) | 0.08 ms a frame (0.6%) |
| Frame times: median / 99th percentile / longest | 16.3 / 20.7 / 22.7 ms | 16.3 / 20.3 / 21.6 ms |
| Pieces shaped after the first frame (`TestAChangingTableHitsTheWordCache`, 100 frames) | | 1,188 of 142,560 (0.8%) |

`BenchmarkTextGrid` of `internal/gpu/explicit` (the same 480 texts on the fake device, six runs): 17.9 → 15.3 ms a frame, and
51,500 → 36,200 allocations (4.30 → 3.64 MB), since a hit costs no glyphs of the shaper.

Roboto kerns the space with about eighteen glyphs on each side (a space before T, V, W or Y, and the reverse), so Firefox's rule (shape
a font whole if any of its rules involves the space) would have shaped every run of Roboto whole. The cut of a piece (a word with the
spaces before it, shaped with the space after it as context) holds for pair kerning whose second value is empty, which is Roboto's.

## Fewer allocations for a text that changes (step 72.3)

Measured first: an allocation profile of `BenchmarkTextGrid` (480 texts that all change, on the fake device; with the word cache of
72.2: 3.64 MB and 36,200 allocations a frame). The ten largest sources by bytes, before any change:

| | Source | Share of the bytes | What it is |
|---|---|---|---|
| 1 | `layout.(*Engine).BuildParagraph` | 11.9% | the paragraph (880 bytes, 312 of them a copy of its paragraph style's text style), its runes and byte offsets |
| 2 | `layout.(*paragraph).cut` | 9.5% | the placed glyphs of a line (80 bytes each) |
| 3 | `layout.(*paragraph).shapeRun` | 7.0% | the run and its glyphs (48 bytes each) |
| 4 | `painting.NewTextStyle` | 5.6% | the style that `Text.Build` merges from the default one and its own, at every build |
| 5 | `ui.NewParagraphBuilder` | 5.3% | the builder and the resolved text style of the paragraph style |
| 6 | the fake device's textures | 4.8% | the test device, not the app |
| 7 | `ui.(*ParagraphBuilder).PushStyle` | 3.9% | the resolved text style of the span |
| 8 | `widgets.NewText` | 3.7% | the widget |
| 9 | `layout.(*paragraph).geometry` | 3.5% | the boxes of the runes of a line, made at every paint for the backgrounds, which the texts have none of |
| 10 | `widgets.NewRichText` | 3.3% | the widget |

By count, the largest were `widgets.ExtractWidgetsFromInlineSpan` (7%), the builder, the paragraph, and the small pointers that
`painting` makes for a `ui.TextStyle`, each 3 to 4%. The real app (`benchmarks/ui`, a heap profile of the end of a run of the scene
`cells`, `GLUTTER_BENCH_MEMPROF`) allocates in the same proportions.

What the step changed, in order: the line's rune boxes only when a run has a background; the paragraph style's text style only when it
is used (the paragraph went from 880 to 600 bytes); a placed glyph of 56 bytes (its position computed, a shared mark for no ink, a
32-bit cluster) and a shaped glyph of 40; a second layout of `TextPainter` at the max intrinsic width keeps the lines of the first when
they break at the same places; the style that `Text.Build` merges is kept in the build owner by the two styles; the analysis of
left-to-right ASCII text is not kept in the cache.

| | 1.19 | 72.2 | 72.3 |
|---|---|---|---|
| `BenchmarkTextGrid`, bytes and allocations of a frame | 4.30 MB, 51,500 | 3.64 MB, 36,200 | 2.93 MB, 33,800 |
| `TestAChangedTextAllocatesLittle`: a frame in which one Text of 12 characters changes | | 9,451 B, 122 | 8,232 B, 119 (budget 130) |
| `cells` in the app: CPU time of a frame | 18.8 ms | 15.5 ms | 13.7 ms |
| `cells` in the app: the collector's mark CPU of a frame (`gctrace`: assist, background and idle) | 4.56 ms | 4.04 ms | 3.38 ms |
| `cells` in the app: cycles of the collector a second | 20.1 | 19.1 | 17.4 |
| `cells` in the app: frame times, median / 99th percentile / longest | 16.5 / 23.7 / 24.8 ms | 16.4 / 22.2 / 23.6 ms | 16.3 / 22.3 / 22.8 ms |

The app's numbers are of one session on the laptop of this file in its low-power mode: the three builds (`step-72.1`, `step-72.2` and the
step's) one after the other, three runs of 6 seconds for the collector and three of 4 seconds for the frame times. The goal was half of
the collector's 4.6 ms; the step took it to 3.4 (a quarter less since 1.19, a sixth in this step). The collector's work follows the bytes
allocated, divided by the live heap and multiplied by what it scans of it: the bytes of a frame fell by a fifth, but the live heap shrank
with them (smaller paragraphs), so the cycles fell by only an eighth. What is left is spread thin: every changed text still makes its
widgets (`Text`, `RichText`, `TextSpan`), its painter's paragraph style, `ui.TextStyle` and paragraph builder with two resolved text
styles of 312 bytes, a paragraph of 600 bytes with its runes, its run with its glyphs and its line with its placed glyphs, about 6 KB
in all, of which no part is more than an eighth. Halving the collector would take a different way of building a text: a paragraph that
reuses the buffers of the one it replaces (which needs to know that no picture, `offscreen` scene or kept frame still holds it), or a
`ui.TextStyle` and resolved styles kept with the `painting.TextStyle` that makes them.

## A picture that was recorded again (step 72.4)

The scene of one bar among 2,000 texts (`benchmarks/ui`, `static`), without a `RepaintBoundary`: every frame records the picture of the
window again (2,002 operations), the damage tracker measures it, and the renderer draws the box of the bar. A CPU profile of 18 seconds
of the build of `step-72.3` and of the step's, in ms of a frame:

| | 72.3 | 72.4 |
|---|---|---|
| CPU time of a frame (`run.sh`, three runs of 4 seconds) | 3.37 | 2.76 |
| paint (`PipelineOwner.FlushPaint`) | 0.75 | 1.26 |
| of which the groups made while recording (`Canvas.group`) | | 0.25 |
| the renderer (`explicit.Renderer.draw`) | 1.54 | 0.76 |
| of which the damage tracker | 0.67 | 0.06 |
| of which the flattener | 0.41 | 0.28 |
| the collector's background marking | 0.56 | 0.28 |

The damage tracker no longer bounds each operation, folds the picture into a grid or asks each paragraph for its box: it reads the
groups, and signs the operations of each. The flattener skips the groups that do not reach the box of the bar. Paint grew by half a
millisecond, of which a quarter is the groups and most of the rest the first touch of each paragraph in the frame (`PaintBounds`, a
cache miss for each of 2,000 paragraphs), which the damage tracker took before. The goal was 1.5 ms: paint alone is 1.26 ms now, the
largest part left. What is left of it: `RenderParagraph.Paint` lays its text out again to check it (0.15 ms, as Flutter does), the
recording boxes each operation into an interface (0.19 ms) and makes the groups (0.25 ms), and the walk of 4,000 render objects takes
the rest. A later step that kept the recording of a render object whose paint did not change (its operations and groups reused in the
parent's picture, without a layer) would take most of it away; this step does not.

The 480 changing texts: the renderer's share of a frame went from 3.74 to 3.36 ms (a tenth; the goal was a third). The damage tracker
signs the glyphs of a changed paragraph from their shared inks (`opsig.Draws.AddInk`); most of that walk was the look-up of the inks,
which a cache of one entry per slot in front of the text engine's LRU (`Engine.inkFront`) takes from 0.83 to 0.14 ms, and
`MaskCache.Glyph` has the same kind of cache in front of its map (0.52 → 0.35 ms). What is left is drawing 5,760 glyphs that all changed:
their expansion into commands (0.9 ms) and their instances (1.3 ms), which no group can skip.

## A list that scrolls (step 72.5)

Measured first: the scene of the list (`benchmarks/ui`, `scroll`, 10,000 rows of 40 pixels, moved by 7 pixels a frame), CPU profiles
of 18 seconds of the build of `step-72.4`, in ms of a frame, of the UI thread (the CPU time of the process, which `run.sh` reports,
also has the threads of the driver):

| | 60 frames a second | unthrottled (850 a second) |
|---|---|---|
| CPU time of a frame (`run.sh`) | 1.98 | 0.88 |
| the renderer (`explicit.Renderer.draw`) | 1.08 | 0.61 |
| of which the flatten of pictures that did not change (`gpu.FlattenFunc` less the commands) | 0.21 | 0.08 |
| of which the placing of glyphs and the instances (`frameBuilder.command`) | 0.32 | 0.14 |
| of which the drawing (`drawScene`: the instance data, the pass, the draws) | 0.20 | 0.11 |
| of which the submit, the acquire and the present | 0.19 | 0.23 |
| the layout and the paint of the rows that came into view | 0.09 | 0.04 |

Drawing (the instances and the pass) is the larger part, so both tasks were done: the commands of a picture are kept and moved
(`gpu.KeptCommands`), and a frame that only scrolled moves the pixels of the last one and draws what came into view (`gpu.FindScroll`;
the strip, the scroll bar of the list, which moves too, and the rows that came). After the step:

| | 72.4 | 72.5 |
|---|---|---|
| CPU time of a frame at 60 Hz | 1.98 | 1.78 |
| CPU time of a frame, unthrottled | 0.88 | 0.70 |
| the renderer at 60 Hz | 1.08 | 0.80 |
| of which building the frame (flatten and commands) | 0.53 | 0.14 |

The goal was 1.7 ms: 1.78 is left. Of the renderer's 0.80 ms, 0.54 is the frame on the device whatever it draws (the acquire, the
submit and the present take 0.3 ms in the driver, and the blit of the frame texture into the swapchain image is a whole-window draw);
the rest of the frame is the platform's: the Wayland events and the frame callback, the scheduler and the layout of the list. A frame
of boxes leaves the raster cache out, and one in which the list scrolls by a fraction of a pixel (a fling that slows down, a trackpad)
is drawn as before.


## The memory of an app (step 72.6)

Where the memory of the 2D benchmark app goes. `benchmarks/ui/glutter` with `GLUTTER_BENCH_MEMREPORT=1` prints the Go runtime's account
after two collections and the resident memory of each mapping of `/proc/self/smaps` (`=all` lists every mapping). The setup: Linux, a
headless sway at 60 Hz, a window of 1280x800, Vulkan on the Radeon 680M (RADV), the build of the step, 2026-12-05. MB of resident
memory:

| Part | Empty window (one bar) | 480 changing texts | The list | 2,000 short texts |
|---|---|---|---|---|
| Resident memory of the process (`rss_mb`) | 76 to 80 | 97 to 101 | 87 to 90 | 108 to 112 |
| The Go heap: live objects | 1.2 | 9.2 | 4.8 | 14.6 to 15.0 |
| The Go heap: free, kept for the next cycle of the collector | 1.0 to 1.2 | 5.6 to 7.4 | 1.8 to 2.2 | 12.7 to 15.5 |
| All anonymous memory (the Go heap, its spans' gaps, stacks and metadata, and the driver's own) | 6.4 to 6.8 | 20.7 to 25.3 | 14.2 to 14.5 | 29.3 to 32.4 |
| The program: code / read-only data, tables and types / data (the embedded fonts) | 10.0 / 10.9 / 2.0 | 10.4 / 11.6 / 2.0 | 10.4 / 11.6 / 2.0 | 10.4 / 11.4 / 2.0 |
| `libLLVM.so` (code and data), which RADV links on this machine | 24.1 | 24.1 | 24.1 | 24.1 |
| `libvulkan_radeon.so`, `libvulkan_lvp.so` (the loader loads every driver), the Vulkan loader | 5.0, 2.5, 0.6 | the same | the same | the same |
| The C heap (`[heap]`: the drivers, libwayland, fontconfig) | 2.5 | 3.2 | 3.2 | 3.2 |
| `libc`, `libstdc++`, glib, libxml2 and the rest | 5 | 5 | 5 | 5 |

The GPU's buffers and textures are not counted in the resident memory of the process: their mappings of `/dev/dri/renderD128` count
0 KB. This machine's GPU has no memory of its own, though, so they do take the system's memory.

**The renderers** (task 4). The same app with `GLUTTER_RENDERER` set, in resident MB:

| | Empty window | 2,000 short texts | What it adds |
|---|---|---|---|
| `soft` (the software renderer into `wl_shm`) | 54 | 86 | the 7.8 MB of the window's shared memory (`memfd:glutter-shm`); a Go heap 3 to 4 MB larger (the rasterizer's buffers) |
| `vulkan` (the default) | 76 | 108 | 29 MB of the driver: RADV with the `libLLVM` that it links (24 MB), lavapipe, the loader |
| `gles` (radeonsi) | 119 to 126 | 156 to 161 | 50 to 55 MB of the driver: `libgallium` (16 MB) and `libLLVM` (34 MB resident here); also 18 to 22 MB more anonymous memory and 7 MB more C heap that the GL driver takes |

So the Vulkan driver costs about 22 MB in an empty window and GL about 65 MB. Neither is Glutter's to fix.
`VK_LOADER_DRIVERS_DISABLE='*lvp*'` leaves lavapipe out and saves 2.5 MB; `libLLVM` belongs to RADV here and stays. The `gles`
renderer took 10 to 12 ms of CPU for a frame of the scene of 2,000 texts, against 2.3 ms for `vulkan`, because it draws every frame
whole. Step 72.7 looks at that together with the web, whose WebGL 2 renderer shares that code.

**What one short text keeps** (task 2). The measure is `widgets.TestAShortTextKeepsLittle`: a tree of 10,000 `Text`s of one or two
characters in `SizedBox`es, against the same window with none, after two collections (`TEXT_MEMORY_PROFILE=dir` writes the two heap
profiles). A short text went from 10,644 bytes in 72 objects to 5,929 bytes in 50, in three changes:

1. 10,644 → 6,482 bytes. The semantics configuration of each render object was 2.6 KB of a text. It is no longer made when a render
   object is attached and nothing asks for semantics (no `SemanticsOwner`), only at the first `MarkNeedsSemanticsUpdate` once
   semantics are turned on (a deviation, SPEC §12.10). The rest of the drop came from the dependencies on inherited widgets: an
   element's set of them, and the inherited element's map of its dependents with their aspects. These are now a slice for up to 8
   entries, and a map only past that (`orderedSet`, `orderedMap`).
2. 6,482 → 6,158 bytes. Each paragraph kept its own resolved text style (`ParagraphBuilder.PushStyle`, 305 bytes). The paragraphs now
   share one copy of each style (`ui.TextStyleTable`, which the text engine keeps).
3. 6,158 → 5,929 bytes. The font tables (below). This is a cost paid once, which the measure spreads over the texts.

What a short text keeps now, by object (bytes for each text, from the profile):

| Object | Bytes |
|---|---|
| The paragraph of the text engine: its struct (718), its line (234), its run and glyphs (216), the analysis and its pieces (180), the pieces cut from runs for the line (105), the segments and breaks (62) | 1,530 |
| The render objects: `RenderParagraph` (625), `RenderConstrainedBox` (313), the parent data of the row (79), the rest of a layout (93) | 1,110 |
| The elements: of `RichText` (372), of `SizedBox` (281), of `Text` (234) | 887 |
| The widgets: `Text` (313), `RichText` (281), `TextSpan` (219), `SizedBox` (63) | 876 |
| The dependencies on inherited widgets (`MediaQuery`, `DefaultTextStyle` and the like): the inherited elements' records of the text and its aspects, the element's set | 394 |
| `TextPainter` (281) and its layout cache (109) | 390 |
| The `ui.Paragraph` and what built it: the paragraph style (125), the content and the builder's runs (101), the wrapper (31), the style of the painter (16) | 273 |
| The picture's operation, the glyphs parsed for the digits, and the rest | about 470 |

What is left follows the shape of Flutter's tree: four widgets, three elements and two render objects for a text in a box, each with
its fields. Nothing is out of proportion any more. No buffer keeps spare capacity for good, the string is not copied for each layer of
the stack, and the analysis that a paragraph keeps is what a layout at another width and the hit tests need.

**The font tables.** A face of a font in memory (the bundled Roboto, or a font loaded at run time) kept a copy of the tables it parsed.
Now `third_party/typesetting` gives a table of an `opentype.BytesResource` as a part of the font's bytes (`internal/text.memFont`):

- opening Roboto held 3.9 MB and holds 1.6 MB now (`internal/text.TestOpeningAVariableFontKeepsLittle`, whose bound is now the size of
  the file);
- checking a bundled font when it is registered no longer reads all of it, so the resident data of the program went from 4.5 to 2.0 MB.

The benchmark app's texts use the system's sans-serif font. That font is read from a file, which still copies its tables.

**What the renderer keeps** (task 3). Its CPU side is small: 512 KB of staging bytes for the frames in flight in the scene of 2,000
texts, and 430 KB of arrays in the frame builder. Several things grew for the largest frame and were never given back: the buffers of
the frames in flight, the staging bytes, the uniform ring, the frame builder's arrays, and the texture through which a scroll moves
pixels. Now:

- each of them watches 120 of its own frames. When it is four times larger than the most those frames used (and larger than 64 KB),
  it is given back for one of twice that size;
- the scroll texture is only as large as the part that scrolled (not the whole window), and it is given back after 120 frames without
  a scroll.

`explicit.TestAQuietRendererGivesBackWhatItsLargestFrameNeeded` checks it: the buffers of a frame of 20,000 shapes, 7.8 MB, go back to
263 KB after quiet frames. An app that draws nothing draws no frame, so it gives nothing back until it draws again; the caches of masks
and images work the same way (`gpu.IdleFrames`). The atlas pages and the pipeline cache are kept: the atlas gives back its pages by its
own rules (step 29.21), and the pipelines are what the next frame needs.

**The goal** was 100 MB or less for the app with 2,000 short texts (1.19: 131 MB). It takes 108 to 112 MB. What is left, and why it
stays:

- **The Go collector's room.** With `GOGC=100` the heap grows to twice the live heap before a collection, so the 12 MB of live objects
  of 2,000 texts (and 3 MB of the rest) take about 30 MB. `GOGC=50` gives 106 MB and `GOGC=25` gives 102 MB, for 15% and 35% more CPU
  time in a frame. An app can set this (`debug.SetGCPercent`, or `GOMEMLIMIT`); Glutter does not set it for the app.
- **The program.** 23 to 24 MB of code, tables and data are resident, out of a 47 MB binary (Flutter's widgets, Material and
  Cupertino, the text engine, the renderers of every platform). The kernel maps what the start touches.
- **The driver.** 29 MB for RADV with its LLVM and lavapipe. The other toolkits that draw with Vulkan pay this too (egui and iced
  through wgpu), and GTK pays as much for GL.

The memory row of `docs/BENCHMARKS.md` was measured again with `benchmarks/ui/run.sh` (three runs of each scene). For the changing
texts, the list and the static texts: 1.19 (the build of `step-72.1`) took 109 to 110, 88 to 89 and 130 to 133 MB; the build of the
step took 97, 87 and 108 to 109 MB.

## `gles` and `webgl` draw only what changed (step 73.1)

Until 1.20 the OpenGL ES renderer drew every frame whole, on Linux, on Android and on the web (WebGL 2), and used the damage tracker
only to tell the compositor what changed. Where a frame of the 2D benchmark's scene of 2,000 texts with one bar that moves went, in
1.20 with `GLUTTER_RENDERER=gles` on Linux (radeonsi on the Radeon 680M, `benchmarks/ui/profile.sh`, 360 frames, the laptop in its
low-power mode), against the build of the step:

| Part of a frame | 1.20 | Step 73.1 |
|---|---|---|
| CPU time of the process for a frame (`benchmarks/ui/run.sh`, median of three runs) | 14.5 ms | 3.6 ms |
| The flattener and the frame builder | 10.2 ms, of which 7.3 asking the coverage atlas for the masks of the glyphs of the 2,000 texts | 0.5 ms |
| Paint (the framework records the 2,000 texts again; step 73.3) | 1.1 ms | 1.4 ms |
| The damage tracker | 0.06 ms (only for the compositor) | 0.14 ms |
| The garbage collector's mark | 0.8 ms | 0.4 ms |
| The copy of the kept frame to the window (`glBlitFramebuffer`) | none | no sample in 360 frames: under 0.03 ms |

Now a frame draws the box of what changed into a framebuffer that keeps the last frame, and copies the whole framebuffer to the window
(SPEC §9.1, "Decided in step 73.1"). The framebuffer is GPU memory of the size of the window (4 MB at 1280x800), which does not show in
the resident memory of the process (157 → 153 MB for that scene). A draw in a frame that draws a part has the quads it has in a whole
frame, cut by the scissor only: with quads cut to the part, Chromium (ANGLE on Vulkan) and Firefox (Mesa's software rasterizer) drew a
few pixels a level away from the whole frame, which the desktop drivers did not.

The same benchmark, 1.20 against the build of the step, one session:

| Scene | Linux `gles`, CPU ms a frame | WebGL 2 in Chromium, frames a second | The Android emulator's OpenGL ES, frames a second |
|---|---|---|---|
| 480 texts that all change | 20.0 → 20.0 | 25.7 → 25.2 | |
| A list that scrolls (step 73.2) | 4.3 → 4.3 | 250 → 241 | 0.3 → 0.3 |
| One bar among 2,000 texts | 14.5 → 3.6 | 41 → 201 | 0.4 → 4.0 |
| The same in a `RepaintBoundary` | 13.5 → 2.3 | | |

The scenes in which everything changes or moves are drawn whole, as before. On WebGL 2 the scene of 2,000 texts now draws more frames a
second than on WebGPU (91, unchanged) and than Flutter's web build (185 on 2026-12-06). Drawing into the window's own buffer by its age
(`EGL_EXT_buffer_age`) instead was not built: it saves only the copy, and has to draw what changed in the last two or three frames.

## `gles` and `webgl` keep the commands of a picture and scroll the kept frame (step 73.2)

Step 72.5 made a list that scrolls cheap for the explicit renderer: the commands of a picture that only moved are moved, and the
pixels of the kept frame are moved and only what came into view is drawn. Step 73.2 gives both to the OpenGL ES renderer, which
draws on Linux without Vulkan, on Android without Vulkan and on the web without WebGPU (SPEC §9.1, "Decided in step 73.2"). Where a
frame of the benchmark's list that scrolls by 7 pixels a frame went, on Linux with `GLUTTER_RENDERER=gles` (radeonsi on the Radeon
680M, `benchmarks/ui/profile.sh`, 480 frames, the laptop in its low-power mode), before the step and after it:

| Part of a frame | Step 73.1 | Step 73.2 |
|---|---|---|
| CPU time of the process for a frame (`benchmarks/ui/run.sh`, median of three runs) | 4.0 ms | 2.0 ms |
| The flattener and the frame builder | 1.8 ms, of which 1.4 asking the coverage atlas for the masks of the glyphs of the whole list | 0.2 ms |
| The draw calls (`drawFrame`) | 0.9 ms | 0.4 ms |
| The swap with damage (`eglSwapBuffersWithDamageKHR`) | 0.1 ms | 0.3 ms (the damage is the list's clip in both; not explained) |
| The move of the kept pixels (two `glBlitFramebuffer`s through a scratch framebuffer) | none | under 0.05 ms |

Three things the first measurement found. The boxes of a frame that scrolled in a list that fills the window (the row that left at
the top, the strip that came into view at the bottom) span the window; the first build took that for a whole frame, cleared it and
drew it whole, and saved nothing: a frame that moves pixels now never clears, its boxes are each filled with the background, and
`gputest.ScrollFramesFilling` tests that list. The kept commands of the scene of 2,000 texts are one picture of under 2,048
commands, which a frame that redraws only the bar walked command by command: a kept picture whose commands all have bounds now keeps
their box and is left out in one test. And `gpu.FindScroll` hashed every operation of the root picture, which the framework records
again at each frame, twice a frame, to know whether it drew the same: it now compares such pictures only once a scroll is found, so
a frame that did not scroll hashes nothing (0.19 ms a frame of the scene of 2,000 texts with `gles`; the explicit renderer, which
has asked `FindScroll` since step 72.5, gained the same: 3.18 → 2.93 ms with `vulkan`).

The same benchmark, step 73.1 against step 73.2, one session:

| Scene | Linux `gles`, CPU ms a frame | Linux `vulkan`, CPU ms a frame | WebGL 2 in Chromium, frames a second | WebGPU in Chromium, frames a second |
|---|---|---|---|---|
| A list that scrolls | 4.00 → 2.02 | 1.82 → 1.83 | 243 → 906 | 619 → 620 |
| One bar among 2,000 texts | 3.28 → 3.33 | 3.18 → 2.93 | 205 → 200 | 91 → 90 |
| 480 texts that all change | 19.6 → 20.1 | | 24.9 → 25.2 | 39.7 → 40.4 |

On WebGL 2 the list now draws more frames a second than on WebGPU (620), and near Flutter's web build (957 on 2026-12-06): the goal
was 400. The frame builder of `gles` also gives back, at the end of a window of 120 frames, the arrays of its frame that are four
times larger than the most that a frame of the window used, as step 72.6 did for the explicit renderer; the GL buffers that the
arrays are copied into come from the device's pool, which deletes those that 120 frames did not use.

## A render object whose paint did not change keeps its recording (step 73.3)

The scene of one bar among 2,000 texts (`benchmarks/ui`, `static`), without a `RepaintBoundary`: when the bar moves its boundary is
the window, so before the step every frame painted the 4,047 render objects of the window again, to record a picture of 2,002
operations of which two changed. Since the step a child that does not need paint, painted at the same offset under the same state of
the canvas, has the operations of its last paint copied from the picture before (SPEC §7, "Decided in step 73.3"); a frame of the
scene paints 6 render objects (`TestAFrameOfTheStaticScenePaintsFewRenderObjects`). Where a frame went, a CPU profile of 12 seconds on
Linux with `vulkan` (the build of `step-73.2` and the step's, `benchmarks/ui/profile.sh`, the laptop in its low-power mode), and the
same frame in WebAssembly under Node, the V8 of Chromium (`BenchmarkStaticFrame` of `benchmarks/ui/glutter`, 400 frames, its CPU
profile; build, layout and paint, no renderer), in ms of a frame:

| | Linux, 73.2 | Linux, 73.3 | WebAssembly, 73.2 | WebAssembly, 73.3 |
|---|---|---|---|---|
| CPU time of a frame (`run.sh`, three runs of 4 seconds) | 2.58 | 1.68 | | |
| a frame of the framework (`BenchmarkStaticFrame`, natively and under Node) | 0.55 to 0.93 | 0.04 to 0.06 | 3.34 to 3.48 | 0.34 to 0.52 |
| paint (`PipelineOwner.FlushPaint`) | 1.03 | 0.05 | 3.47 | 0.16 |
| of which `RenderParagraph.Paint` | 0.56 | | 1.91 | 0.01 |
| of which the groups made while recording (`Canvas.group`) | 0.22 | | 0.82 | |
| of which the copies (`Canvas.AppendRecorded`) | | 0.03 | | 0.10 |
| the renderer (`explicit.Renderer.draw`) | 0.73 | 0.97 | | |
| the collector's background marking | 0.33 | 0.21 | | |
| memory a frame allocates (`BenchmarkStaticFrame`) | 167 KB, 2,068 allocations | 54 KB, 65 allocations | | |

The pictures are the same: 2,002 operations in 122 groups, with or without the copies; the renderer's share of the profile after the
step is larger with the same pictures, which this step does not explain. In the page the paint was nine tenths of a frame of the
framework. The same benchmark, step 73.2 against step 73.3, one session:

| Scene | Linux `vulkan`, CPU ms a frame | Linux `gles`, CPU ms a frame | WebGPU in Chromium, frames a second | WebGL 2 in Chromium, frames a second |
|---|---|---|---|---|
| One bar among 2,000 texts | 2.58 → 1.68 | 3.16 → 2.26 | 90 → 122 | 196 → 518 |
| The same with a `RepaintBoundary` around the bar | 1.43 → 1.43 (five runs) | 2.00 → 2.06 | 125 → 126 | 625 → 645 |
| A list that scrolls | 1.82 → 1.78 | | 615 → 619 | 913 → 894 |

The goals were 2.2 ms on Linux and 120 frames a second on WebGPU. Without a `RepaintBoundary` the scene now costs on Linux about what
it costs with one (1.43 ms): the rest of a frame is the renderer, which draws the box of the bar in a picture recorded again
(step 72.4). A copy keeps a record for each render object that is painted into its parent's picture (where its operations are, its
offset and the state of the canvas): the memory of the app is the same (108 to 109 MB on Linux).

How to measure:

```
# the framework alone, natively and in WebAssembly under Node (add node --cpu-prof for a profile)
go test ./benchmarks/ui/glutter -run '^$' -bench StaticFrame -benchmem
GOOS=js GOARCH=wasm go test -c -o bench.wasm ./benchmarks/ui/glutter
node "$(go env GOROOT)/lib/wasm/wasm_exec_node.js" bench.wasm -test.run '^$' -test.bench StaticFrame

# every render object paints, as in Flutter: GLUTTER_PAINT_REUSE=0; a debug build that checks every copy: GLUTTER_DEV_CHECK_PAINT_REUSE=1
```

## Texts that all change, once more (step 73.4)

The scene of 480 texts that all change at every frame (`benchmarks/ui`, `cells`). Measured first, on the build of `step-73.3`: a CPU
profile of 12 seconds on Linux with `vulkan` (`benchmarks/ui/profile.sh`, the laptop in its low-power mode) and an allocation profile
of a frame of the scene without the renderer (`BenchmarkCellsFrame` of `benchmarks/ui/glutter`, every 512 bytes sampled). The ten
largest shares by function, in ms of a frame (what each includes of the others):

| | Function | ms of a frame |
|---|---|---|
| 1 | the layout of the texts (`TextPainter.Layout`) | 4.2 |
| 2 | of which the paragraphs made (`TextPainter.createParagraph`) | 3.4 |
| 3 | the renderer (`explicit.Renderer.draw`) | 3.1 |
| 4 | the collector's background marking | 3.0 |
| 5 | the glyphs drawn (`paragraph.paintGlyphs` in the renderer: a matrix, a command, the flattener and the frame builder for each of 5,760) | 2.3 |
| 6 | the paragraphs shaped (`Engine.BuildParagraph`) | 2.1 |
| 7 | the build (`BuildOwner.BuildScope`) | 1.7 |
| 8 | `runtime.mallocgc` | 1.3 |
| 9 | the instances of the glyphs (`frameBuilder.glyph`), of which the cull of each glyph (`gpu.OutsideClip`) 0.25 | 1.3 |
| 10 | the line breaker and the lines (`paragraph.Layout`) | 0.6 |

And the ten largest sources of allocations, by bytes (2.59 MB and 29,500 allocations a frame) and by count:

| | By bytes | Share | By count | Share |
|---|---|---|---|---|
| 1 | `layout.(*Engine).BuildParagraph` (the paragraph, its runes and offsets) | 15.2% | `widgets.ExtractWidgetsFromInlineSpan` (the walk of a span that has no widget) | 9.1% |
| 2 | `layout.(*paragraph).cut` (the placed glyphs) | 10.9% | `layout.(*Engine).BuildParagraph` | 5.4% |
| 3 | `layout.(*paragraph).shapeRun` (the run and its glyphs) | 10.4% | `widgets.findModels` (the list of the models of `MediaQuery`) | 5.4% |
| 4 | `widgets.NewText` | 5.8% | `painting.optPtr` of a float (the engine text style) | 4.5% |
| 5 | `widgets.NewRichText` | 5.2% | `painting.optPtr` of a color | 3.6% |
| 6 | `ui.NewTextStyle` (made again for each text at each layout) | 4.3% | `layout.(*paragraph).shapeRun` | 3.6% |
| 7 | `layout.(*paragraph).buildLine` | 4.3% | `painting.optPtr` of a locale | 3.6% |
| 8 | `painting.NewTextSpan` | 4.0% | `layout.(*paragraph).buildLine` | 3.6% |
| 9 | `ui.NewParagraphBuilder` | 3.2% | `layout.(*paragraph).measure` | 3.6% |
| 10 | `widgets.(*orderedMap).reindex` (the scene taken down at the end, not a frame) | 2.9% | `layout.(*paragraph).assignStyles` | 3.6% |

What the step changed, in that order (SPEC §10, "Texts that all change, once more"): the engine styles of a `TextStyle` are kept on it,
and what a builder interned of them on them; the span of a `Text` is not walked for widgets, and the closest `MediaQuery` is depended
on without a list; a glyph is culled from the bounds of its ink, and a command reaches the renderer without being copied on the way;
the ASCII text is split by script without a search for each rune. The removal of an inherited element's dependents, which made a map of
the dependents left at each removal (4,000 elements took 4.7 s to take down in WebAssembly, step 73.3), makes it once. The merged styles of
`Text` that the build owner keeps are those of the last two frames, so that the styles of texts that are gone do not keep their engine
styles.

| | 73.3 | 73.4 |
|---|---|---|
| CPU time of a frame on Linux, `vulkan` (`run.sh`, three runs of 4 seconds) | 12.57 | 11.10 |
| the layout of the texts (the profile, ms of a frame) | 4.2 | 3.35 |
| the renderer | 3.07 | 2.81 |
| the collector's background marking | 2.99 | 2.61 |
| the build | 1.72 | 1.56 |
| `BenchmarkCellsFrame` natively: time, bytes and allocations of a frame | 4.1 to 4.7 ms, 2.59 MB, 29,500 | 3.4 to 3.9 ms, 2.22 MB, 18,000 |
| `BenchmarkCellsFrame` in WebAssembly under Node | 21.6 to 25.7 ms, 2.55 MB, 29,000 | 17.3 to 20.2 ms, 2.18 MB, 17,500 |
| `TestAChangedTextAllocatesLittle`: a frame in which one Text of 12 characters changes | 9,393 B, 121 | 8,625 B, 97 (budget 107) |
| `TestAShortTextKeepsLittle`: what a short text keeps | 6,248 B, 51.1 objects | 6,080 B, 47.6 objects |

The same benchmark, step 73.3 against step 73.4, one session:

| Scene | Linux `vulkan`, CPU ms a frame | Linux `gles`, CPU ms a frame | WebGPU in Chromium, frames a second | WebGL 2 in Chromium, frames a second |
|---|---|---|---|---|
| 480 texts that all change | 12.57 → 11.10 | 20.22 → 18.70 | 39.2 → 48.6 | 25.1 → 28.3 |
| One bar among 2,000 texts | 1.64 → 1.60 | | 124 → 139 | 520 → 526 |
| A list that scrolls | 1.60 → 1.69 | | 608 → 667 | 894 → 922 |

The goals were 10.5 ms on Linux and 46 frames a second on WebGPU: WebGPU passed it, Linux took 1.5 ms of the 2.2 (egui takes 8.5, iced
7.2). The frame times of the scene on Linux: the median 16.4 ms in both, the 99th percentile 20.5 to 24.8 against 21.2 to 21.9 (one run
of the step had a pause of 44 ms; the five other sessions of the step measured 20.5 to 21.4 against 21.0 to 22.0). What is left, in ms
of a frame: the layout of the texts (3.35, of which the shaping 1.5 and the paragraph and its lines 0.6), the glyphs drawn (1.85: a
matrix, a command, the flattener and the frame builder for each glyph, 320 ns each), the collector (2.6, driven by 4.6 KB that each text
allocates: the paragraph of 600 bytes, its shaped glyphs and their copies placed on the line, 40 and 56 bytes each, its widgets and its
span) and the build (1.56, spread over the widgets and elements of each text). A layout without the line breaker for a text that fits
its width would take 0.05 ms (the breaker; the line and its placed glyphs are still made), and was not made. The next steps would be a
line that keeps the shaped glyphs of its run instead of a copy, and the glyphs of a paragraph written into the frame's instances in one
pass, without a command each.

How to measure:

```
go test ./benchmarks/ui/glutter -run '^$' -bench CellsFrame -benchmem
GOOS=js GOARCH=wasm go test -c -o bench.wasm ./benchmarks/ui/glutter
node "$(go env GOROOT)/lib/wasm/wasm_exec_node.js" bench.wasm -test.run '^$' -test.bench CellsFrame -test.benchmem
GLUTTER_RENDERER=vulkan benchmarks/ui/run.sh 4 3 "glutter@step-73.3 glutter" cells
```

## 3D beside three.js, once more (step 73.5)

The scenes where three.js was ahead in the 3D comparison (`benchmarks/threejs`, `docs/BENCHMARKS.md`): 10,000 moving objects of one mesh
(0.53 of three.js's fast path on WebGL 2, 0.67 on WebGPU) and 10,000 items of one mesh on WebGPU (0.52). Measured first, on the build of
`step-73.4`: the device calls of a frame by kind (the benchmark's frame on the fake device with the features of the browsers' devices,
`TestAFrameOfTheComparisonScenesMakesFewDeviceCalls` of `viewport3d`), the GL calls of a frame on WebGL 2's device over the fake GL
(`TestAFrameOfTheComparisonScenesMakesFewGLCalls` of `internal/gpu/gles`), the parts of the CPU time of a frame in both pages
(`PHASES=1` of the driver), and a CPU profile of the page in Chromium (its startup tracing of V8's profiler, with the names of Go's
functions kept by `SYMBOLS=1`).

| A frame of | Before | After |
|---|---|---|
| 10,000 items of one mesh: device calls | 19 (2 `NewBindGroup`), and a submission of its own for `OnSubmittedWorkDone` (`Begin`, `Submit`, `OnComplete`) | 17 (no bind group, no second submission) |
| 10,000 moving instances: device calls and bytes written | 21, 641,536 | 19, 641,536 (the matrices in one write) |
| 10,000 items of one mesh: GL calls on WebGL 2 | 112 (some seventy put back the 2D renderer's state after each submission: 16 texture units, blend, stencil, depth) | 44 |

| CPU time of a frame, ms | Glutter before | Glutter after | three.js |
|---|---|---|---|
| Moving objects, WebGL 2: the update (positions), the draw, the submission | 0.527, 0.063, 0.112 | 0.284, 0.061, 0.075 | 0.351, 0.039 (`render`) |
| Moving objects, WebGPU | 0.534, 0.211, 0.088 | 0.284, 0.211, 0.054 | 0.383, 0.229 |
| Items of one mesh, WebGPU | 0.003, 0.030, 0.078 | 0.003, 0.030, 0.053 | 0.002, 0.068 |

The update of the moving scene was 10,000 calls of `Instances.SetPosition`: in WebAssembly under Node `BenchmarkMovingInstances` gives
0.24 ms to the app's own loop (its `math.Sin`, which is Go's code where JavaScript has the engine's) and 0.29 ms to the calls; the same
moves written in one loop take 0.04 ms. What the step changed:

- `Instances.SetPositions(first, positions)` moves a range of copies in one call (an addition to the API, SPEC §27.8), and
  `SetPosition` makes no call in its common case (0.54 → 0.46 ms for 10,000 in WebAssembly; `SetPositions` 0.28, of which the app's
  loop 0.24). The benchmark's app uses `SetPositions`, as three.js's page writes its array.
- `gpu.Queue.OnSubmittedWorkDone` waits for the last submission instead of making one of its own (one when writes came after it), and a
  bind group keeps its explicit groups on a device whose groups last (`explicit.Features.LastingBindGroups`, WebGPU and WebGL 2).
- WebGL 2's device puts back the 2D renderer's state when the 2D renderer next uses the context (`settle`), not after each submission.
- The WebGPU backend keeps the command encoder and the render pass in its helper's table (a value returned to Go gets a finalizer:
  `runtime.addspecial` was the largest of Go's own functions in the profile), keeps the descriptors of the passes that come again,
  calls its helper's functions with `Invoke` (`Call` decodes the name of the method at each call), finishes and submits in one call,
  and waits once for the functions of a submission.

The comparison, step 73.4 beside step 73.5 in one session (three runs of 3 seconds, frames a second):

| Scene | API | 73.4 | 73.5 | three.js, fast path | 73.5 / three.js |
|---|---|---|---|---|---|
| 10,000 objects of one mesh, all moving | WebGL 2 | 1,314 | 2,208 | 2,496 | 0.88 |
| | WebGPU | 1,032 | 1,589 | 1,532 | 1.04 |
| 10,000 items of one mesh | WebGL 2 | 4,789 | 4,853 | 4,093 | 1.19 |
| | WebGPU | 3,788 | 5,104 | 7,477 | 0.68 |
| 10,000 items of 10,000 meshes | WebGL 2 | 5,219 | 5,941 | 375 | |
| | WebGPU | 3,945 | 6,104 | 622 | |
| A mesh of 1,002,528 triangles (three.js's one mesh) | WebGL 2 | 1,854 | 1,836 | 1,980 | 0.93 |
| | WebGPU | 1,836 | 1,900 | 2,198 | 0.86 |

The goals were 0.8 of three.js for the moving objects (met on both) and for the items of one mesh on WebGPU (0.68). What is left there:
the frame takes 0.085 ms of CPU against three.js's 0.070 (the submission 0.053: the browser's own `beginRenderPass`, `submit` and
`onSubmittedWorkDone`, and the replay of the pass by package `gpu`), but a frame of the benchmark lasts 0.196 ms against 0.134. The rest
is the two calls from JavaScript into Go that each frame makes, the benchmark's wait for the event loop (a `MessageChannel`, as in the
three.js page) and the end of the GPU's work: in Go's WebAssembly a call into Go resumes the runtime and makes a Go value with a
finalizer for its arguments (`syscall/js.handleEvent`: 17% of the main thread, and every finalizer left in the profile), which costs
JavaScript nothing. An app at 60 frames a second makes the same two calls in 16.7 ms. The big mesh is drawn by the GPU, in both.

How to measure:

```
benchmarks/threejs/run.sh 3 3
PHASES=1 SCENES=moving,shared KINDS=glutter,three-best benchmarks/threejs/run.sh 2 3
go test ./viewport3d -run '^$' -bench 'BenchmarkMovingInstances$'
go test ./viewport3d ./internal/gpu/gles -run 'TestAFrameOfTheComparisonScenes' -v
```

## The memory of an app, once more (step 73.6)

Step 72.6 left the app with 2,000 short texts at 108 to 112 MB, with the goal at 100, and named the program, a font read from a file
and a renderer that gives memory back only while it draws. The run of 2026-12-06 showed that the resident memory of one version moved
by 7 MB between two builds, all of it pages of the program's file. Setup: Linux, a headless sway at 60 Hz, 1280x800, Vulkan on the
Radeon 680M, the laptop in its low-power mode, 2026-12-07.

**The meter.** The RESULT line of every app of `benchmarks/ui` has `anon_mb` and `file_mb` beside `rss_mb`, from
`/proc/self/smaps_rollup`: `Anonymous`, and the rest of `Rss` (the pages of mapped files and of shared memory). `summary.py` prints their
ranges. Of the 2,000 texts' 100 MB, 41 are anonymous and 59 are files: the program, the Vulkan driver with the `libLLVM` it links,
libc and the rest.

**The program.** `examples/counter` built for Linux was 53.2 MB, the benchmark's app 46.9 MB. By section, MB (the counter, before → after):

| Part | Before | After |
|---|---|---|
| Code (`.text`) | 13.5 | 9.9 |
| The tables of functions and lines (`.gopclntab`) | 13.3 | 8.9 |
| Types and their names (`.go.type`) | 4.0 | 3.3 |
| Data of no pointers: the embedded fonts (Roboto 2.2, Material Icons 1.6) and tables | 4.6 | 4.5 |
| Read-only data | 1.6 | 1.5 |
| Debugging information (DWARF; never resident) | 8.2 | 6.2 |
| Symbols and their names | 5.4 | 3.4 |
| All of the file | 53.2 | 39.7 |

The linker keeps every exported method of every type that can be put into an interface as soon as one function that looks methods up by
reflection (`reflect.Value.Method`, `MethodByName`) is reachable, because any of them may be called. One was: godbus's `Conn.Export`,
which finds the methods of the object it serves that way, and which the tray, the menu of the tray, AT-SPI and the properties of
`internal/dbus` used. Even a program that never serves an object reached it, through `Bus.Export`, whose signature is godbus's.
`go build -ldflags=-dumpdep` shows such a function as `<ReflectMethod>`; with it gone the program loses 13.5 MB (`net/http`, `crypto/tls`,
the encoders of JSON and the methods of every widget that nothing calls). A D-Bus object now gives the bus a table of its methods
(`internal/dbus.Object.DBusMethods`, served with godbus's `ExportMethodTable`), and the fake bus checks that the table has every method
that `Export` would have served. `examples.TestTheProgramStaysSmall` builds the counter: at most 5% over 40,293,336 bytes (built without
cgo), and no `<ReflectMethod>` function. In an app that uses few of them, the rest costs little: the wrappers of `material` that it does
not call are not linked, the icons of `Icons` are a table of 0.1 MB (`material.init`), the gamepad tables 0.1 MB, the key tables less;
the embedded fonts (3.8 MB) are the Material look. The debugging information and the symbols (9.6 MB) are never resident; an app that
wants a smaller file builds with `-ldflags=-s -w`. The resident pages of the program, with the 2,000 texts:
code 10.5 → 8.0 MB, read-only data 11.7 → 9.4, data 1.8 → 1.6 (24.0 → 19.0, `GLUTTER_BENCH_MEMREPORT`).

**A font from a file.** The system font of the benchmark's texts (`NotoSans-Regular.ttf` here, which fontconfig chooses) is mapped, not
read (`text.CollectionOpts.Mapper`; `engine.SystemFontMapper` is `internal/platform/linux/filemap` on Linux and Android, mmap read-only
and private): its tables are parts of the file's pages, which the kernel shares with the other processes that map the file. The
mapping lives as long as the font parsed from it (`runtime.AddCleanup`); a file that cannot be mapped is read. Besides, go-text parsed
the points of every glyph of the `glyf` table when a font was opened; Glutter's copy now parses a glyph when it is asked for (D39). A
face of `Roboto-Variable.ttf` (2.35 MB), opened from a file:

| | Held in the Go heap |
|---|---|
| Read, as before | 3.87 MB |
| Read, glyphs parsed when asked for | 3.06 MB |
| Mapped, glyphs parsed when asked for | 0.79 to 0.84 MB |

What is left is what go-text parses when it opens a font, most of it the anchors of `GPOS` (0.5 MB) and the variation store (0.2 MB).
The goal of the step's test was a tenth of the file; it is a third (`internal/text.TestASystemFontFromAMappedFileHoldsLittle` holds it
under half). The outlines, extents and vertical origins of every glyph of `Roboto-Variable.ttf` and `CupertinoIcons.ttf` at three
settings of the axes hash to the same values as before, and the CPU time of the changing texts is the same (two CPU profiles of the
scene: 51.1 and 51.3 ms of CPU a frame on `gles`, no function of the glyph table among the costs).

**A renderer that stopped drawing.** The explicit renderer gives back what its frames needed 3 seconds after its last frame
(`explicit.Renderer.GiveBackIfIdle`, `IdleGiveBack`): the buffers of the frames in flight with their staging bytes and uniform rings,
the frame builder's arrays, the windows' scroll textures and the free textures of layers. The engine asks it on a timer that each frame
arms, and a device that keeps what was destroyed until the frames in flight are done releases it then (`explicit.Reclaimer`: Vulkan and
Direct3D 12). The next frame takes them again. A frame of 20,000 shapes leaves 7.8 MB of buffers, and 1 KB after the wait
(`explicit.TestAnIdleRendererGivesBackWhatItsFramesNeeded`, which also checks that the next frame writes and draws what a renderer that
kept everything does). What stays: the pipelines, the swapchains and the windows' textures of the last frame (a frame that changes little
draws only that part), the atlases of masks and images (their own rule, `gpu.IdleFrames`) and the one texture of the shader's blends.
The buffers are GPU memory, which the resident memory of the process does not count on this machine; the staging bytes and the builder's
arrays (about 1 MB with 2,000 texts) are the Go heap's. The `gles` renderer keeps its own pool, which deletes what 120 frames did not use.

**The result**, three runs of each scene, the build of `step-73.5` against the step's, MB:

| Scene | Resident | Anonymous | Files and shared memory |
|---|---|---|---|
| The window with one bar | 77 → 72 | 13.8 to 14.1 → 13.3 to 14.0 | 63.1 to 63.2 → 58.3 to 58.4 |
| 480 changing texts | 97 to 99 → 89 to 91 | 33.1 to 34.9 → 30.1 to 31.0 | 64.0 to 64.3 → 59.3 to 59.6 |
| The list | 87 to 88 → 79 | 22.2 to 23.0 → 19.3 to 19.6 | 64.3 to 65.3 → 59.6 to 59.7 |
| 2,000 short texts | 107 to 108 → 100 to 101 | 43.4 to 44.0 → 40.8 to 41.5 | 63.9 to 64.2 → 59.3 to 59.5 |

The goal was 100 MB or less for the 2,000 texts: 100 to 101. What is left there, by the memory report: the Go heap's 17.5 MB of live
objects (18.8 before) and 17.6 MB of room for the collector (`GOGC=100`, the app's choice), 59 MB of files of which the Vulkan driver
with its `libLLVM` is 29 MB and the program 19, and the driver's own anonymous memory. The CPU time of a frame did not move beyond
the noise of the runs (11.2 → 11.6 ms for the changing texts, whose runs overlap: 11.06 to 11.22 and 10.94 to 11.76; the others within
0.05 ms).

How to measure:

```
benchmarks/ui/build.sh "glutter glutter@step-73.5"
benchmarks/ui/run.sh 4 3 "glutter@step-73.5 glutter" "empty cells scroll static" | tee mem.txt
benchmarks/ui/summary.py mem.txt
go build -ldflags=-dumpdep -o /dev/null ./examples/counter 2>&1 | grep ReflectMethod
```

## The first seconds of an app on Android (step 73.7)

Step 72.7 found one number that 1.20 made worse: the scene of 2,000 texts with Vulkan on the Android emulator, 25.6 → 23.5 frames a
second, bisected to step 72.4, whose first frames were slower than 72.3's. Setup: the emulator of the device tests (the AVD `glutter-37`,
1080x2400 at 420 dpi, Vulkan on SwiftShader, which draws on the CPU), the laptop in its low-power mode, 2026-12-07.

**The meter.** The benchmark app takes `GLUTTER_BENCH_WARMUP` (the warm-up in seconds, 2 by default; 0 measures from the first frame)
and, with `GLUTTER_BENCH_FRAMES=1`, prints the time of each of its first 300 frames from the frame before, 50 on a line (`FRAMES <index
of the first> <ms> ...`). `benchmarks/ui/android.sh` passes them with `EXTRAS`, and with `LOGDIR` keeps the app's log of each run, where
`GLUTTER_FRAME_STATS=1` adds each slow frame's build and raster times.

**Where the first seconds go.** In every build, 72.3 to 73.7, the first frame takes about 1.8 s (1.5 s of it making three pipelines,
which SwiftShader compiles and a new install has no cache of) and the second about 1.0 s, in raster; this step did not look into the
second. After them, step 72.4 drew frames of 33 ms where 72.3 drew 50 (what 72.4 gained), but with 2 to 4 frames of 100 to 165 ms in
the next 5 seconds, always the same frames: the 29th, 31st, 37th, 44th, 50th and 56th. The engine's log put them in raster; the same
frames drawn on the fake device make no mask of a glyph. The bisection found them in 72.4, 72.6 and 73.2, and not from step 73.3 on.

**The cause.** Step 72.4 divides what a canvas records into groups (`ui.OpGroup`), which the damage tracker compares between two frames
instead of each operation. A group was closed at 32 operations or before an operation that made its bounds more than 8 times the area
of its smallest operation, so where a group ended depended on what came before it in the group. The scene draws the bar and then the
texts into one picture: the bar, which grows by 3 pixels a frame, decided how many texts of the first row joined its group, and every
few frames one more did, so that every group after it in the row moved by one text. The tracker found all of them changed and the renderer
drew the band of three rows of tiles across the screen (207,360 pixels, 162 commands, where the frames around it drew 14 to 82), and in
the frames between, the bar's group, wide with the texts it had taken in, damaged them all. On the emulator, which rasterizes on the
CPU, such a frame takes 100 to 165 ms; on Linux it is lost in a frame of 16.7. Step 73.3 hid it by chance: it closes the groups at the
recordings of render objects that it copies, so the texts no longer share a group with the bar. With the copies turned off
(`GLUTTER_PAINT_REUSE=0`), or with a drawing that changes among others that one render object paints, it came back.

**The fix.** A group is also closed before a drawing whose top left corner is in another square of a grid of 128 units than the group's
drawings (`ui.groupCell`, SPEC §9.3). A square ends the groups of what came before it wherever they ended, so a drawing that changes
its size moves the groups of its own square only. `internal/gpu/explicit.TestAGrowingBarDamagesWhatItCovers` draws the first 80 frames
of the scene on the emulator's screen with the fake device, with and without the copies of step 73.3: every frame damages the bar's tiles
and one more in two rows at most, and makes no mask again (before, frame 28 damaged 207,360 pixels); `ui.TestADrawingThatChangesSizeMovesTheGroupsOfItsSquareOnly`
compares the groups of a bar of four widths over a grid.

The squares make more groups: the picture of the 2,000 texts has 402 where it had 122 (242 with squares of 256 units, 162 with 512).
Their cost on Linux was in the collector, not in the tracker (which measures the groups faster: 75 µs a frame against 105 to 158) or
the flattener (28.5 → 30.6 µs): a canvas that copies a recording grew its groups by doubling, and the tracker its items. Both now grow
once to the size they need (`slices.Grow`), and a frame of the scene allocates 62.7 KB (53.8 before the step, 102.9 with the squares
alone). The CPU time of a frame on Linux, seven runs each, 4 seconds after the warm-up: step 73.6 1.73 to 1.82 ms (median 1.770), step
73.7 1.73 to 1.93 (median 1.811); squares of 512 would cost nothing but leave a phone's screen (411 units wide) in one square.

**The result**, from the first frame, three runs of 5 seconds each, one session:

| Build | Frames a second, first 5 s | Frames over 90 ms | The longest of them |
|---|---|---|---|
| Step 72.3 | 7.8 to 9.6 | 0 | 69 to 84 ms |
| Step 72.4 | 6.9 to 9.8 | 2 to 4 | 120 to 165 ms |
| Step 73.6 | 10.0 to 16.0 | 0 | 52 to 69 ms |
| Step 73.7 | 11.7 to 14.5 | 0 | 51 to 66 ms |
| Step 73.6, no copies of recordings | 7.6 to 9.0 | 3 to 4 | 138 to 169 ms |
| Step 73.7, no copies of recordings | 10.4 to 11.7 | 0 | 62 to 67 ms |

Warm, as step 72.7 measured (the warm-up of 2 seconds, 4 seconds, three runs): 1.19 12.6 to 19.9 frames a second, step 73.6 16.9 to
27.1, step 73.7 23.5 to 27.4; the emulator's speed moves by a factor of three within a run, so only what comes back in every run
counts. Linux (a headless sway at 60 Hz, Vulkan on the Radeon 680M) and Wine (Direct3D 12 on vkd3d and lavapipe), from the first frame:
no frame over 90 ms after the first two in any of the four builds, the longest 17 to 21 ms. A real phone is `docs/MANUAL-CHECKS.md`
§ 73.7.

How to measure:

```
RENDERERS=vulkan SCENES=static LOGDIR=logs EXTRAS=GLUTTER_BENCH_WARMUP=0,GLUTTER_BENCH_FRAMES=1,GLUTTER_FRAME_STATS=1 \
  benchmarks/ui/android.sh 5 3 "glutter@step-72.3 glutter@step-72.4 glutter"
grep -h FRAMES logs/*
```

## 1.21 against 1.20 on every platform (step 73.8)

Steps 73.1 to 73.7 each measured their own scene against the build before them. Step 73.8 measured every comparison of
`docs/BENCHMARKS.md` again with the released 1.20 and the tip in one session, 2026-12-07, so that a gain in one place that costs another
would show before the release: the 2D scenes on Linux with every toolkit, twice, with `vulkan` and once more with `gles`; the web
beside Flutter's web build; Wine; the Android emulator with Vulkan and OpenGL ES; and the 3D scenes beside three.js. The numbers are in
`docs/BENCHMARKS.md`, and the steps' own sections above say where each gain comes from.

No number of 1.21 is worse than 1.20's beyond the spread of its runs. The CPU time of a frame on Linux: one bar among 2,000 texts 2.7 to
2.9 → 1.8 to 1.9 ms with `vulkan` and 14.5 → 2.3 with `gles`, 480 changing texts 12.6 to 12.9 → 11.0 to 11.4 and 20.5 → 18.6, the list
3.9 → 1.9 with `gles` and the same 1.6 to 1.8 with `vulkan`; the memory of the process 86 to 109 → 79 to 101 MB (anonymous 21.8 to 45.0 →
19.2 to 41.4). In Chromium, frames a second: WebGL 2 41 → 509 for the 2,000 texts and 254 → 923 for the list, WebGPU 40 → 48 for the
changing texts and 91 → 139 for the 2,000 texts. On the emulator with Vulkan the 2,000 texts 23.2 → 36.8 frames a second, with OpenGL ES
0.4 → 6.7. Under Wine every scene stays at Wine's 60 frames a second. In 3D, the moving objects 1,306 → 2,171 frames a second on WebGL
2 and 1,022 → 1,586 on WebGPU. Two numbers moved the other way within their spread: the CPU time of the changing texts on the emulator
(433 → 468 ms, two runs whose frames a second are the same; 1.19 → 1.20 moved as much), and the scene with a `RepaintBoundary` on Linux,
1.4 to 1.6 ms in both.

Left for later: WebGPU draws the scene of 2,000 texts at a quarter of WebGL 2's frames a second (139 against 509), where on Linux
`vulkan` is ahead of `gles`; this step did not look into why. The 3D comparison of 1.20 used 1.20's own `benchmarks/threejs`,
because the tip's app builds with an option that 1.20 does not have.

## The memory of D39 in another module (step 75.1)

Until 1.21.1 Glutter's changed copy of go-text/typesetting (SPEC D39) was used through a `replace` line of `go.mod`, which Go reads
only when Glutter is the main module. Every number of D39 and of this file was measured inside Glutter's repository, where the copy
was used; an app, in a module of its own, got the unchanged go-text, and from 1.20 it did not build at all. From 1.21.2 the copy is a
part of Glutter's module. The app of `benchmarks/ui/glutter`, built three ways on 2026-12-07 and run in one session (one headless
sway, `vulkan`, the four scenes, three runs of 4 seconds each; the Go heap's live objects after two collections, from
`GLUTTER_BENCH_MEMREPORT`):

- **in the repository**, at step 75.1, as `docs/BENCHMARKS.md` builds it;
- **in another module, plain go-text**: 1.21.1 with only `var _ ot.BytesResource = memFont{}` removed, so that it builds, which
  gives go-text v0.3.4 unchanged: what an app got;
- **in another module, step 75.1**: the copy comes with Glutter.

| Scene | | In the repository | Another module, plain go-text | Another module, step 75.1 |
|---|---|---|---|---|
| 480 changing texts | resident, MB | 90 | 97 to 98 | 89 to 91 |
| | anonymous, MB | 30.4 to 30.8 | 34.1 to 35.5 | 29.1 to 30.9 |
| | live Go heap, MB | 8.0 | 9.3 to 9.4 | 8.0 |
| A list that scrolls | resident, MB | 79 | 86 | 79 to 80 |
| | anonymous, MB | 19.5 to 19.6 | 23.1 to 23.3 | 19.3 to 19.7 |
| | live Go heap, MB | 3.6 | 4.9 | 3.5 to 3.6 |
| 2,000 texts, one bar | resident, MB | 100 to 102 | 107 | 100 to 101 |
| | anonymous, MB | 40.2 to 42.1 | 43.9 to 44.6 | 40.5 to 41.4 |
| | live Go heap, MB | 14.3 | 15.7 | 14.3 |
| The same, `RepaintBoundary` | resident, MB | 99 to 100 | 104 to 106 | 99 to 100 |
| | anonymous, MB | 39.1 to 40.1 | 41.1 to 42.9 | 40.0 to 40.3 |
| | live Go heap, MB | 14.3 to 14.4 | 15.7 | 14.3 |

The files and shared memory were 59.3 to 60.0 MB for both builds of step 75.1 and 62.6 to 63.1 MB with plain go-text. So an app of
1.20 and 1.21.x, once it built, held 6 to 8 MB more of resident memory (the medians of the scenes) than the numbers of `docs/BENCHMARKS.md` say and 1.3 to 1.4 MB
more of live Go heap (the tables of the bundled Roboto copied out of its bytes, and the outlines of its glyphs parsed when it is
opened); with 1.21.2 an app built in its own module holds what the repository's build holds, within the spread of the runs. On
macOS, where the system font is a variable font of 7.8 MB, the difference was larger (31 MB of the 'gvar' table, step 37.1); it was
not measured again here.

## Firefox on Android (step 77.1)

The owner found Glutter's web apps slow in Firefox on Android, the scroll above all (2026-12-07). `benchmarks/ui/androidweb.sh`
opens the web build of the benchmark app in the browsers of the emulator (Chrome 149 of the image, Firefox 161 for Android from
Mozilla's APK) and, with `DESKTOP=1`, in Chromium and Firefox on this machine's GPU at the phone's size and pixel ratio; all with
WebGL 2, frames a second, one session:

| Scene | Emulator, Chrome | Emulator, Firefox | GPU at 2.625, Chromium | GPU at 2.625, Firefox |
|---|---|---|---|---|
| 480 texts that all change | 0.5 | 0.8 | 21 to 39 | 36 |
| A list that scrolls by 7 logical pixels | 0.4 | 0.4 | 201 to 203 | 186 |
| 2,000 texts, of which one bar changes | 9.7 | 8.7 | 905 to 907 | 802 to 844 |

The emulator draws on the CPU (SwiftShader), so its numbers are small, and its second pass did not finish (every page timed out
after the first pass): it compares the two browsers, and they are level. On a GPU at a pixel ratio of 2.625 Firefox draws within
10% of Chromium. Firefox is not slower at what Glutter asks of WebGL; what a phone does differently is its pixel ratio, and
what Firefox for Android does differently from Chrome is that it has no WebGPU, so a page draws with `webgl`, the renderer of
`internal/gpu/gles`.

At a pixel ratio of 2.625 the list draws 200 frames a second on the GPU where it draws 923 at a pixel ratio of 1 on the desktop.
The native app on a headless sway whose output is 1080x2400, CPU time of a frame in ms, at scale 1 (one run) and at 2.625 (three runs), and at
2.625 with a step of 7 logical pixels (18.375 device pixels) and of 8 (21, `GLUTTER_BENCH_STEP=8`):

| Renderer | Scale 1, step 7 | Scale 2.625, step 7 | Scale 2.625, step 8 |
|---|---|---|---|
| `gles` | 1.76 | 3.42 to 3.71 | 1.75 to 1.80 |
| `vulkan` | 1.47 | 1.72 to 1.80 | 1.47 to 1.52 |

Two causes. **The kept frame moves by whole pixels only**: `gpu.FindScroll` (steps 72.5 and 73.2) finds a scroll when the
pictures of a clip moved by a whole number of device pixels; at 2.625 a step of 7 is 18.375, so every row of the list is drawn
again at every frame, and on a phone almost every scroll is such a step (pixel ratios of 2.625, 2.75 or 3.5, and the fling's
physics). **A full redraw costs `gles` twice what it costs the explicit renderer**: the profile of `gles` at 2.625 has each glyph
drawn as a path mask of its own (`shapeContext.pathMask`), with its paint interned through a map keyed by the floats of a
`gpu.PaintSpec` (`frameBuilder.intern`, 20% of the frame: `runtime.f32hash` and the comparison of its matrix) and a draw call of
its own (`drawer.call`, 13%); the explicit renderer draws a glyph from `gpu.MaskCache.Glyph` with the plain spec and puts the glyphs
of a page of the atlas into one call. Chrome on Android, which has WebGPU, takes the cheaper path; Firefox takes the dearer one,
and WebAssembly on a phone's CPU multiplies both. Step 77.2 gives `gles` the glyph path of the explicit renderer; step 77.3 paints
a viewport's content at whole device pixels (the owner's choice, as browsers do), so that the kept frame moves on a phone too.

## `gles` and `webgl` draw a glyph from the glyph cache (step 77.2)

Step 77.1 found that a frame that draws a screenful of text costs `gles`, the renderer of `webgl` (a browser without WebGPU, such
as Firefox for Android), twice what it costs the explicit renderer. Three changes bring it level. A glyph that the text engine
shares (`gpu.Command.Ink`) under a rectangle clip is drawn from `gpu.MaskCache.Glyph`, found by its identity with no hash of its
outline, with the plain spec, and the pixels of the clip are worked out once for the glyphs that share it (the explicit renderer's
`drawGlyph` of step 73.4); a glyph under a clip that is not a rectangle is still a path mask. `intern` compares a spec with the one it
gave last before it hashes it, in both renderers. And an item joins the last draw call of its state up to six calls back when the
calls it passes do not overlap it (the explicit renderer's `addItems`), so that the rows of a list, a box and a text each, are two
draw calls and not two a row: a call costs `gles` the pointers of its attributes, as GLES 3.0 and WebGL 2 have no base instance, and
in WebAssembly those are calls into JavaScript. `RendererOpts.KeepOrder` draws in the order of the scene, which
`TestGLESReorderedFramesAreFramesInOrder` compares pixel for pixel.

The native app on a headless sway whose output is 1080x2400 at scale 2.625, the list that scrolls by 7 logical pixels (18.375 device
pixels, a full redraw), CPU time of a frame in ms, three runs each, one session:

| | Step 77.1 | The glyph path | And the draw calls | `vulkan` |
|---|---|---|---|---|
| A step of 7 | 3.42 to 3.71 | 2.49 to 2.61 | 1.76 to 1.88 | 1.71 to 1.84 |
| A step of 8 (21 device pixels, the kept frame moves) | 1.75 to 1.80 | 1.67 to 1.76 | 1.63 to 1.76 | 1.48 to 1.56 |

The pages at a pixel ratio of 2.625 on this machine's GPU (`DESKTOP=1 benchmarks/ui/androidweb.sh`, WebGL 2, frames a second, two
runs), step 77.1 and this step: the list that scrolls 201 to 203 → 503 to 548 in Chromium and 186 → 456 to 463 in Firefox, whose
time of a frame in WebAssembly went from 5.2 to 2.0 ms; the 480 changing texts 21 to 39 → 46 to 50 and 36 → 45; the 2,000 texts 905
to 907 → 953 to 954 and 802 to 844 → 866 to 876. The goldens of `gles` and `webgl` are the same pixels.

## A viewport lays out at whole device pixels (step 77.3)

A list that scrolls by a fraction of a device pixel moved its rows off the pixel grid, and `gpu.FindScroll`, which moves the pixels
of the kept frame only by whole pixels, said no: every frame of a scroll on a phone was drawn whole. Since this step a viewport lays
its slivers out at the scroll offset rounded to whole device pixels of its view, as browsers round the offset of a scroller (SPEC
§12.10; the offset's `Pixels` stays exact). A second change was needed: the transforms are float32, so a row laid out at a whole
number of device pixels at 2.625 (43.142857 logical pixels) moves by 17.999998 device pixels; a move within a 256th of a pixel of a
whole number now counts as whole (`wholePixelSlack` of `internal/gpu/kept.go`), for the scroll and for the kept pictures.

The same native app as above (1080x2400 at scale 2.625, CPU time of a frame in ms, three runs each, one session):

| | Step 77.2 | This step |
|---|---|---|
| `gles`, a step of 7 (18.375 device pixels) | 1.76 to 1.88 | 1.67 to 1.76 |
| `gles`, a step of 8 (21) | 1.63 to 1.76 | 1.76 |
| `vulkan`, a step of 7 | 1.71 to 1.84 | 1.60 to 1.65 |
| `vulkan`, a step of 8 | 1.48 to 1.56 | 1.60 to 1.73 |

A step of 7 now costs what a step of 8 costs. Step 77.4 measures the pages and the emulator again.

## Firefox on Android measured again (step 77.4)

The numbers of step 77.1 again on the code of 1.22, 2026-12-08, one session. The pages of the benchmark app with WebGL 2, frames a
second:

| Scene | Emulator, Chrome | Emulator, Firefox | GPU at 2.625, Chromium | GPU at 2.625, Firefox |
|---|---|---|---|---|
| 480 texts that all change | 0.5 → 0.4 | 0.8 → 0.2 | 21 to 39 → 48 to 52 | 36 → 46 |
| A list that scrolls by 7 logical pixels | 0.4 → 5.2 to 5.5 | 0.4 → 0.2 to 0.4 | 201 to 203 → 816 to 919 | 186 → 494 to 509 |
| 2,000 texts, of which one bar changes | 9.7 → 10.1 | 8.7 → 9.7 | 905 to 907 → 888 to 956 | 802 to 844 → 896 to 903 |

On this machine's GPU at the phone's size and pixel ratio the list is 4 times as fast in Chromium and 2.7 times in Firefox, and it
draws in Chromium what it draws at a pixel ratio of 1 (923). On the emulator, which draws on the CPU, Chrome's list is 13 times as
fast. Firefox's is not: in the two scenes that touch most of the screen's pixels at each frame (the list, whose kept pixels are
moved, and the changing texts, drawn whole) it shows a frame every 2.5 to 5 seconds, while the work of the page for a frame is 3.5
to 4.4 ms of WebAssembly (the median); the 2,000 texts, of which a frame changes a small part, it draws at 9.7 frames a second. So
what Firefox waits for there is the work of the pixels, which the emulator's GPU does on the CPU (SwiftShader) under Firefox's own
layers of WebGL, and not Glutter's work; how Firefox does on a phone's GPU the emulator cannot tell, and the manual check of step
77.3 asks the owner to look. The emulator's numbers move by a factor of two or three from one run to the next (step 77.1), so the
changing texts and the 2,000 texts are level there. WebGPU did not start in the emulator's browsers, as in step 77.1. A run of the
emulator's pages with 10 seconds a scene instead of 4 timed out on every page (3 minutes each), as the second pass of step 77.1
did; the runs of 4 seconds finished.

Natively at 2.625 (step 77.3): a step of 7 costs what a step of 8 costs, `gles` 3.42 to 3.71 ms of CPU a frame in step 77.1 → 1.67
to 1.76, `vulkan` 1.72 to 1.80 → 1.60 to 1.65.

The 2D comparison on Linux (1280x800, scale 1), 1.21.2 against the tip in one session, CPU time of a frame in ms, three runs with
`vulkan` and two with `gles`:

| Scene | `vulkan`, 1.21.2 | `vulkan`, 1.22 | `gles`, 1.21.2 | `gles`, 1.22 |
|---|---|---|---|---|
| 480 texts that all change | 10.8 | 10.7 to 11.1 | 16.7 to 17.8 | 11.0 to 12.2 |
| A list that scrolls | 1.51 to 1.60 | 1.52 to 1.60 | 1.71 to 1.88 | 1.76 to 1.79 |
| 2,000 texts, of which one bar changes | 1.63 to 1.76 | 1.63 to 1.72 | 2.04 to 2.20 | 1.71 |

No number is worse beyond the spread of its runs; `gles` draws the changing texts in two thirds of the time (the glyph path of step
77.2), and the memory of the process is the same (79 to 101 MB with `vulkan`, 119 to 146 with `gles`).

## MP3 and Ogg on every platform (step 78.4)

The decoders of `audio/mp3` and `audio/ogg`, measured on 2026-12-08. The speed is how many seconds of sound a second of decoding
gives (realtime-x); a stream needs 1, and the step asked for at least 4 under Node. Each number is one run.

The files of `internal/codecplay` (a sine of 440 Hz, three seconds of 48 kHz stereo; the MP3 at 192 kbit/s, the Ogg file at
quality 5), decoded in `examples/dev/codecplay` while it plays them with `Device.Play`, the time spent in `Read`:

| Where | MP3 | Ogg |
|---|---|---|
| Linux, natively (a release build; two runs, PulseAudio and ALSA) | 286 to 305 | 506 to 623 |
| Windows under Wine (a release build; Wine's clock, not a Windows PC's) | 868 | 1,800 |
| Chromium, WebAssembly (the debug build of the browser test) | 92 | 141 |
| The Android emulator (x86_64, on this machine's CPU; a release build) | 223 | 149 |

The benchmarks of the packages (`BenchmarkDecode`, through a Decoder, steps 78.2 and 78.3), natively and under Node
(`scripts/test-wasm.sh -run '^$' -bench Decode ./audio/mp3 ./audio/ogg`):

| File | Natively | Node |
|---|---|---|
| MP3, 44.1 kHz stereo, variable rate, 3 s | 289 | 97 |
| MP3, 48 kHz stereo, 320 kbit/s | 383 | 50 |
| MP3, 22 kHz mono | 1,410 | 210 |
| Ogg, 44.1 kHz stereo at quality 0, 40 s | 685 | 98 |
| Ogg, 44.1 kHz stereo at quality 10 (0.15 s: mostly the setup) | 200 | 47 |
| Ogg, 22 kHz 5.1 (0.12 s: mostly the setup) | 118 | 28 |

The slowest, a short 5.1 file under Node, is 28 times real time, so no decoder had to be made faster.

The CPU time of the whole process of `examples/dev/codecplay` on Linux while it plays a file, from `/proc/<pid>/stat` (two runs):
the decoder's goroutine, the stream's conversion and mixing, the backend's thread, the run's look at the stream every 5 ms and the
two frames of the lines it shows. The MP3 file starts while the app still draws its first frame, so its number holds the end of
the start too; the Ogg file is the steady one.

| File | CPU in its 3 s | Share of a core |
|---|---|---|
| MP3 | 200 to 240 ms | 6.7 to 8.0% |
| Ogg | 110 to 130 ms | 3.7 to 4.3% |

The commands:

- Linux: `scripts/headless-audio.sh -- scripts/headless-x11.sh -- go test -tags glutter_audio -run PlaysAnMP3AndAnOgg -v ./internal/platform/linux/pulse`
- Wine: `scripts/headless-audio.sh -- go test -tags 'glutter_wine glutter_audio' -p 1 -run PlaysAnMP3AndAnOgg -v ./internal/platform/windows/wasapi`
- Chromium: `go test -tags 'glutter_browser debug_mode' -run TestBrowserAudioPlaysAnMP3AndAnOgg -v ./internal/platform/web`
- The emulator: `go test -p 1 -tags 'glutter_android debug_mode' -run TestAudioPlaysAnMP3AndAnOgg -v ./internal/androidtest`

## Opus on every platform (step 82.4)

The Opus decoder of `audio/internal/opus` (ported from libopus 1.6.1, M82) and the Ogg Opus files of `audio/ogg`, measured on
2026-12-09. The speed is how many seconds of sound a second of decoding gives (realtime-x); a stream needs 1, and the step asked for
at least 4 under Node. Each number is one run.

The Ogg Opus file of `internal/codecplay` (the sine of 440 Hz of step 78.4, three seconds of 48 kHz stereo, at 128 kbit/s), decoded
in `examples/dev/codecplay` while it plays it with `Device.Play`, the time spent in `Read`:

| Where | Opus |
|---|---|
| Linux, natively (a release build; two runs, PulseAudio and ALSA) | 261 |
| Windows under Wine (a release build; Wine's clock, not a Windows PC's) | 376 |
| Chromium, WebAssembly (the debug build of the browser test) | 84 |
| The Android emulator (x86_64, on this machine's CPU; a release build) | 399 |

The benchmarks of the packages, natively and under Node (`scripts/test-wasm.sh -run '^$' -bench Decode ./audio/ogg
./audio/internal/opus`). The packets of the test vectors of RFC 8251 go straight to the decoder (`audio/internal/opus`), and the
files of `audio/ogg` go through a Decoder, with its Ogg pages and its setup:

| What | Natively | Node |
|---|---|---|
| The packets of vector 1 (CELT, stereo) | 115 to 270 | 45 |
| The packets of vector 2 (SILK, mono) | 290 to 650 | 245 |
| The packets of vector 10 (hybrid and CELT) | 120 to 290 | 126 |
| Ogg Opus, stereo music at 32 kbit/s, 40 s | 172 to 399 | 59 |
| Ogg Opus, stereo music at 510 kbit/s, 0.3 s | 95 to 129 | 25 |
| Ogg Opus, 7.1 music at 320 kbit/s, 0.2 s (mostly the setup of five decoders) | 25 to 47 | 8.3 |
| Ogg Opus, mono speech at 6 kbit/s (SILK), 0.5 s | 343 to 569 | 148 |

The native ranges come from runs on different days and loads of this machine (Ryzen 9 6900HX). The slowest, the short 7.1 file
under Node, is 8.3 times real time, so the decoder did not have to be made faster. CELT is the slowest layer under WebAssembly
(its float loops have no SIMD there). A decoded packet allocates nothing (`TestDecodeAllocatesNothing`,
`TestASteadyOpusReadAllocatesNothing`).

The CPU time of the whole process of `examples/dev/codecplay` on Linux while it plays the Opus file, from `/proc/<pid>/stat` (two
runs; the file starts while the app still draws its first frame, as the MP3 file of step 78.4 does): 220 to 250 ms in its 3 s, 7.3
to 8.3% of a core.

The commands:

- Linux: `scripts/headless-audio.sh -- scripts/headless-x11.sh -- go test -tags glutter_audio -run PlaysAnOpus -v ./internal/platform/linux/pulse`
- Wine: `scripts/headless-audio.sh -- go test -tags 'glutter_wine glutter_audio' -p 1 -run PlaysAnOpus -v ./internal/platform/windows/wasapi`
- Chromium: `go test -tags 'glutter_browser debug_mode' -run TestBrowserAudioPlaysAnOpus -v ./internal/platform/web`
- The emulator: `go test -p 1 -tags 'glutter_android debug_mode' -run TestAudioPlaysAnOpus -v ./internal/androidtest`

## What a web app downloads and does before its first frame (step 83.1)

Measured on 2026-12-09 for M83, whose targets are set from these numbers (`docs/IMPLEMENTATION.md`, under steps 83.2 to 83.4).
Release builds (stripped with `-ldflags=-s -w`, as `glutter-web build` makes them). MB here is 2^20 bytes.

### The size of `app.wasm`

`glutter-web size <package>` (new in this step):

| | counter | gallery | game3d |
|---|---|---|---|
| raw | 42.80 MB | 65.03 MB | 48.41 MB |
| gzip (best level) | 9.65 MB | 13.03 MB | 10.94 MB |
| brotli (quality 11) | 6.77 MB | 8.82 MB | 7.64 MB |
| code (functions) | 19.57 MB (26,807) | 28.83 MB (46,928) | 22.34 MB (29,427) |
| data | 22.37 MB | 35.26 MB | 25.21 MB |
| of which embedded files | 4.39 MB | 4.39 MB | 4.70 MB |

The embedded files of the counter: Material's fonts 3.83 MB (Roboto, a variable font of 2.35 MB, and Material Icons, 1.65
MB), the WGSL shaders of `explicit` 0.26 MB, Cupertino Icons 0.25 MB (through `material`, which imports `cupertino`), the GLSL
of `gles` 0.04 MB. The rest of the data is Go's own: a Linux build of the same program has 9.4 MB of function tables
(`.gopclntab`), 3.4 MB of types (`.go.type`) and 1.5 MB of read-only data, and all three grow with the number of functions.

The largest packages of the counter's code:

| Package | Code |
|---|---|
| widgets | 2.91 MB |
| material | 1.59 MB |
| rendering | 1.36 MB |
| runtime | 1.18 MB |
| the OpenType tables of go-text | 0.89 MB |
| harfbuzz (go-text) | 0.65 MB |
| internal/gpu/gles | 0.58 MB |
| type: (the equality functions of types) | 0.56 MB |
| painting | 0.51 MB |
| encoding/json/v2 | 0.42 MB |
| gestures, ui | 0.40 MB, 0.39 MB |
| internal/platform/web, internal/gpu/explicit, internal/gpu | 0.31, 0.28, 0.28 MB |
| internal/gpu/soft (the fallback renderer), internal/gpu/webgpu | 0.24, 0.22 MB |

Packages that a counter does not need hold more than 1 MB of its code, and the function tables and types that come with them:
`net/http` with `crypto/tls`, `crypto/x509`, `math/big` and the FIPS 140 code (through `painting`, whose network image uses
`net/http`), `image/jpeg` and `image/gif` (`ui` and the text layout), and `cupertino` (through `material`). Two more are large
but needed: `encoding/json` (0.7 MB with `jsontext`; the errors package and `log/slog` import it) and `regexp` (0.27 MB; the API
of `services`' `FilteringTextInputFormatter` takes a `*regexp.Regexp`, as Flutter's takes a `RegExp`).

### The start

The time from the start of the page to its first frame, in parts (`glutter-web perf`, new lines `start_cold_*` and
`start_warm_*`, and `benchmarks/ui/androidweb` with `START=1`): **page**, until the loader asks for `app.wasm`; **download**,
of `app.wasm`; **compile**, the rest of the compilation after the download (`WebAssembly.instantiateStreaming` compiles as it
downloads); **init**, from the instantiation to the engine's `Run` (Go's runtime, the `init` functions, `main`); **setup**,
from `Run` to the first frame (the platform, the renderer's device, the framework); **build** and **raster** of the first frame.
"Cold" is the first load with an empty cache; "warm" the median of the next three (the files and the compiled module in the
browser's caches). The site is served from this machine, so the download is a local one: 9.65 MB with gzip
(`start_cold_bytes` 10,119,602 for the counter); on a phone's network it is seconds more.

Desktop browsers, headless, on the Radeon RX 6800M (`glutter-web perf -loads 4`):

| App, browser | Load | Total | Page | Download | Compile | Init | Setup | Build | Raster |
|---|---|---|---|---|---|---|---|---|---|
| counter, Chromium, WebGPU | cold | 2,054 | 22 | 101 | 50 | 62 | 1,715 | 59 | 46 |
| | warm | 932 | 23 | 119 | 186 | 11 | 588 | 17 | 21 |
| counter, Chromium, WebGL 2 | cold | 2,519 | 23 | 100 | 50 | 59 | 1,007 | 61 | 1,218 |
| | warm | 438 | 17 | 121 | 184 | 14 | 46 | 16 | 42 |
| counter, Firefox, WebGPU | cold | 715 | 55 | 127 | 188 | 9 | 301 | 14 | 23 |
| | warm | 544 | 55 | 73 | 244 | 8 | 115 | 14 | 20 |
| gallery, Chromium, WebGPU | cold | 2,331 | 26 | 152 | 80 | 73 | 1,663 | 159 | 178 |
| | warm | 1,111 | 24 | 113 | 142 | 6 | 597 | 83 | 213 |
| gallery, Chromium, WebGL 2 | cold | 2,322 | 22 | 150 | 83 | 76 | 904 | 157 | 931 |
| | warm | 831 | 18 | 178 | 265 | 11 | 48 | 87 | 175 |
| gallery, Firefox, WebGPU | cold | 1,112 | 82 | 163 | 289 | 11 | 299 | 74 | 194 |
| | warm | 892 | 16 | 21 | 434 | 11 | 129 | 88 | 247 |

All times in milliseconds. What the setup is (the engine's `startup` stages of the cold load):

- **Chromium with WebGPU:** "connected to the display" at 1,518 to 1,598 ms since `Run`: acquiring the WebGPU adapter and device
  (`webgpu.Acquire`) is most of the cold start, and about 0.6 s of a warm one, before anything else of the app starts.
- **Chromium with WebGL 2:** connected at 6 to 9 ms and the framework started at 143 to 146 ms, but the first frame began at 904
  to 984 ms: the platform asks for it at once, and the time goes to the code that V8 compiles as it first runs (Chromium compiles
  a module's functions when they are first called; a warm load has them in its code cache, and its setup is 46 ms). The first
  raster then compiles the shaders (585 to 617 ms, the stage "shaders") and draws (510 to 538 ms more).
- **Firefox:** it compiles the whole module at once (the compile part, 0.19 to 0.43 s, and again at every load), and its WebGPU
  device is ready at 257 to 262 ms.

The emulator's browsers (`START=1 RENDERERS=webgl go run ./benchmarks/ui/androidweb 4 0 <site>`; AVD `glutter-37`, x86_64 on
this machine's CPU; the GPU is SwiftShader, so a first raster compiles the shaders on the CPU; neither browser has WebGPU there;
Firefox for Android 161.0.1 from Mozilla's archive):

| App, browser | Load | Total | Page | Download | Compile | Init | Setup | Build | Raster |
|---|---|---|---|---|---|---|---|---|---|
| counter, Chrome | cold | 11,501 | 435 | 1,140 | 58 | 177 | 465 | 172 | 9,053 |
| | warm (3) | 1,493 to 2,026 | 164 to 539 | 323 to 476 | 327 to 393 | 65 to 131 | 138 to 155 | 26 to 64 | 210 to 531 |
| counter, Firefox | cold | 5,723 | 1,022 | 652 | 890 | 17 | 50 | 16 | 3,075 |
| | warm (3) | 1,725 to 1,948 | 267 to 273 | 221 to 644 | 810 to 1,008 | 8 to 10 | 34 to 38 | 12 to 13 | 161 to 170 |
| gallery, Chrome | cold | 10,524 to 10,815 | 490 to 861 | 965 to 1,015 | 53 to 63 | 97 to 155 | 489 to 556 | 296 to 478 | 7,892 to 7,930 |
| | warm (3) | 2,666 to 3,205 | 350 to 546 | 830 to 1,156 | 69 to 73 | 66 to 146 | 307 to 446 | 277 to 384 | 421 to 763 |
| gallery, Firefox | cold | 3,838 | 564 | 446 | 1,138 | 15 | 56 | 90 | 1,530 |
| | warm (2) | 1,943 to 2,078 | 216 to 227 | 71 to 195 | 1,357 to 1,386 | 8 to 9 | 39 to 44 | 53 to 54 | 180 to 181 |

Firefox compiles the module again at each load, warm too (0.8 to 1.4 s on the emulator): there the size of the code is the
start. Chrome keeps its compiled code, and its cold start is the shaders that SwiftShader compiles.

### Go's `init` functions

A CPU profile of the counter's start under Node (`node --cpu-prof` of `wasm_exec_node.js` with the build that keeps the names;
the program stops when it reaches the DOM, after every `init` function has run): 56 ms in `runtime.doInit1`, of which the
largest are `foundation` 5.7 ms (its regular expressions), the font scanner of go-text 4.4 ms, `material` 3.1 ms, `unicode` 2.6
ms, `cupertino` 2.5 ms, `syscall` 2.2 ms, `net/netip` 2.1 ms, `net/http` 1.7 ms, `syscall/js` 1.5 ms, `widgets` 1.3 ms. In the
browsers the whole init part is 6 to 75 ms (and 8 to 177 ms on the emulator): not where the start goes.

The commands:

- `go run ./cmd/glutter-web size ./examples/counter` (and `./examples/gallery`, `./examples/game3d`)
- `go run ./cmd/glutter-web perf -browser chromium -loads 4 ./examples/counter` (`-renderer webgl`, `-browser firefox`)
- `go run ./cmd/glutter-web build -o <site> ./examples/counter`, then
  `START=1 RENDERERS=webgl APKS=<fenix-161.0.1.multi.android-x86_64.apk> go run ./benchmarks/ui/androidweb 4 0 <site>`

## Less to download (step 83.2)

Measured on 2026-12-09 with `glutter-web size`, as in step 83.1: release builds, stripped, MB is 2^20 bytes.

| | counter, 83.1 | counter | gallery, 83.1 | gallery | game3d, 83.1 | game3d |
|---|---|---|---|---|---|---|
| raw | 42.80 MB | 35.97 MB | 65.03 MB | 58.46 MB | 48.41 MB | 41.55 MB |
| gzip (best level) | 9.65 MB | 7.07 MB | 13.03 MB | 10.52 MB | 10.94 MB | 8.36 MB |
| brotli (quality 11) | 6.77 MB | 4.81 MB | 8.82 MB | 6.97 MB | 7.64 MB | 5.64 MB |
| code | 19.57 MB | 17.88 MB | 28.83 MB | 27.33 MB | 22.34 MB | 20.64 MB |
| data | 22.37 MB | 17.23 MB | 35.26 MB | 30.20 MB | 25.21 MB | 20.05 MB |
| embedded files | 4.39 MB | 0.31 MB | 4.39 MB | 0.31 MB | 4.70 MB | 0.62 MB |

The targets of step 83.2 were met: the counter's at most 36 MB raw, 8.2 MB with gzip and 5.8 MB with brotli, and the gallery's
at most 11.0 MB with gzip and 7.6 MB with brotli. What went, for the counter, in the order it was done:

| Change | raw |
|---|---|
| step 83.1 | 42.80 MB |
| `net/http`, `crypto/tls`, `crypto/x509`: the network images use the platform's client, the browser's `fetch` | 40.84 MB |
| Roboto, Material Icons and Cupertino Icons: files beside the program, which the page fetches | 37.09 MB |
| the font scan and its tables, which a page never uses | 36.55 MB |
| the gamepad mappings of the other systems | 36.35 MB |
| Go's PNG encoder and the deflate compressor (the browser encodes the self-capture) | 36.05 MB |
| the equality function of `CupertinoColorsType` (87 KB of code) | 35.97 MB |

`foundation`'s two regular expressions are scanners now too: that saved no size, because `services` still needs `regexp`, but
`init` no longer compiles them (83.1 found `foundation`'s `init` the largest, 5.7 ms under Node).

A page now downloads the fonts beside the program, at the same time: Roboto is 1.33 MB with gzip and Material Icons 0.54 MB, so
the counter's whole first download is 8.94 MB with gzip (9.65 MB in 83.1, with the fonts inside `app.wasm`). The Cupertino icons
(0.11 MB with gzip) come only when an icon needs them, which the counter's first frame does not.

A second visit takes the program, `wasm_exec.js` and the fonts from the browser's cache without asking the server: their names
hold the hash of their contents, served with `Cache-Control: immutable`. `TestBrowserPerfMeasuresTheCounter` counts one request
for the program in two loads in Chromium and in Firefox. Chromium's resource timing gives 0 bytes for the second load; Firefox
gives the size even from its cache.

The commands: `go run ./cmd/glutter-web size ./examples/counter` (and `./examples/gallery`, `./examples/game3d`); the size of
each change came from `GOOS=js GOARCH=wasm go build -ldflags=-s -w ./examples/counter` after it.


## A first frame sooner (step 83.3)

Measured on 2026-12-09 with `glutter-web perf -loads 4`, as in step 83.1 (headless, the Radeon RX 6800M, release builds), the
median of three runs for each line; the parts are the medians of the parts, so they need not add up to the total. What changed:

- **The WebGPU device is not awaited.** The loader asks for the adapter and the device while the program downloads, and the
  engine starts the framework and builds the first frame while it comes (`webgpu.Start`; the chooser keeps the renderer on
  trial while its first device is coming). The first frame's build now happens inside the setup, while the device comes, so
  the build part of a WebGPU start is 0: the frame that is presented is the one that the device's arrival asks for, which
  draws the tree that was built.
- **The shader modules compile side by side**: the renderer hands every module to the browser before it awaits the first
  answer (about 50 ms of a cold start, 4 ms of a warm one).
- **Preloads.** `index.html` preloads the program and the start fonts in its head.
- **`init`.** `gles`'s two regular expressions are a scanner. A profile of the counter's start under Node now gives 39 ms
  of `init` functions (56 ms in 83.1); the largest left are 2 to 4.5 ms each (`material`, `cupertino`, `unicode`,
  `net/netip`, which `net/url` imports, `widgets`): no more worth moving.

First frame, in milliseconds (step 83.1 in brackets; the targets of step 83.3 after them):

| App, browser | Cold | Warm | Target cold | Target warm |
|---|---|---|---|---|
| counter, Chromium, WebGPU | 1,863 (2,054) | 741 (932) | 1,600: not met | 700: not met |
| counter, Chromium, WebGL 2 | 2,487 (2,519) | 396 (438) | 2,000: not met | 450: met |
| gallery, Chromium, WebGPU | 1,973 (2,331) | 835 (1,111) | 1,900: not met | 850: met |
| gallery, Chromium, WebGL 2 | 2,333 (2,322) | 673 (831) | | |
| counter, Firefox, WebGPU | 451 (715) | 370 (544) | | |
| gallery, Firefox, WebGPU | 802 (1,112) | 759 (892) | | |

The parts (as in step 83.1's table):

| App, browser | Load | Page | Download | Compile | Init | Setup | Build | Raster |
|---|---|---|---|---|---|---|---|---|
| counter, Chromium, WebGPU | cold | 12 | 107 | 46 | 52 | 1,602 | 0 | 44 |
| | warm | 15 | 78 | 78 | 5 | 421 | 0 | 20 |
| counter, Chromium, WebGL 2 | cold | 12 | 105 | 48 | 50 | 1,023 | 60 | 1,190 |
| | warm | 15 | 110 | 154 | 8 | 44 | 16 | 42 |
| counter, Firefox, WebGPU | cold | 42 | 25 | 283 | 6 | 76 | 0 | 23 |
| | warm | 6 | 12 | 270 | 5 | 51 | 0 | 21 |
| gallery, Chromium, WebGPU | cold | 13 | 151 | 74 | 62 | 1,524 | 0 | 149 |
| | warm | 10 | 153 | 238 | 9 | 337 | 0 | 178 |
| gallery, Chromium, WebGL 2 | cold | 13 | 150 | 82 | 63 | 923 | 170 | 927 |
| | warm | 12 | 130 | 217 | 10 | 46 | 89 | 176 |
| gallery, Firefox, WebGPU | cold | 35 | 46 | 386 | 7 | 147 | 0 | 171 |
| | warm | 11 | 23 | 386 | 5 | 138 | 0 | 152 |

**Why the cold targets of Chromium are not met.** Step 83.1 took the 1.5 to 1.6 s of the device for time that the loader
could hide behind the download. It is not: a Chromium that has just started gives its first WebGPU adapter about 1.6 s
after its launch however early it is asked for. With timing lines in the loader, the request began at 30 ms and the adapter
came at 1,680 ms, against 227 and 1,661 ms when the program asked for it; and its first animation frame comes about 0.9 s
after `Run` too (the cold WebGL 2 setup). Both wait for the browser's GPU process, which starts with the browser. A cold
load of `glutter-web perf` is the first page of a browser that has just been launched. In a browser that runs already the
adapter comes in 0.12 to 0.7 s: `glutter-web perf -browser-up`, new in this step, starts the first load once the browser
draws frames, and then the cold first frame is

| App, browser | Cold, browser up | Setup | Build | Raster |
|---|---|---|---|---|
| counter, Chromium, WebGPU | 1,094 | 718 | 0 | 58 |
| counter, Chromium, WebGL 2 | 2,257 | 214 | 81 | 1,601 |
| gallery, Chromium, WebGPU | 1,320 | 631 | 0 | 209 |

Its warm loads are slower than those of the plain runs (1,263 ms for the counter), because in that mode Chromium gave every
later adapter in about 0.9 s, with the framework ready at 55 ms: the adapter's time in Chromium goes from 0.12 to 0.9 s from
one load to the next with nothing changed in the page, which is also why the warm target of the counter (0.70 s, 0.74 s
measured: the adapter came about 0.4 s after `Run`, the framework 30 ms after it) is out of reach of the page. The cold
WebGL 2 start is the shaders that ANGLE compiles for the first frame (the raster, 1.2 to 1.6 s cold, 40 ms warm), which a
browser that ran before keeps in its cache.

The emulator's browsers (`START=1 RENDERERS=webgl`, as in step 83.1: AVD `glutter-37`, SwiftShader, Firefox for Android
161.0.1; neither browser has WebGPU there, so the device is not part of these starts):

| App, browser | Load | Total | Page | Download | Compile | Init | Setup | Build | Raster |
|---|---|---|---|---|---|---|---|---|---|
| counter, Chrome | cold | 11,126 | 668 | 831 | 81 | 79 | 217 | 90 | 9,160 |
| | warm (3) | 1,732 to 2,127 | 356 to 427 | 352 to 803 | 36 to 104 | 128 to 177 | 152 to 445 | 85 to 123 | 299 to 498 |
| counter, Firefox | cold | 2,281 | 335 | 141 | 1,203 | 10 | 54 | 16 | 522 |
| | warm (3) | 1,656 to 1,865 | 138 to 241 | 47 to 69 | 1,217 to 1,319 | 5 to 6 | 36 to 66 | 13 to 17 | 166 to 185 |
| gallery, Chrome | cold | 4,559 | 606 | 1,455 | 77 | 127 | 372 | 203 | 1,719 |
| | warm (3) | 1,632 to 1,942 | 214 to 236 | 554 to 591 | 56 to 136 | 71 to 132 | 175 to 370 | 158 to 297 | 314 to 406 |
| gallery, Firefox | cold | 2,719 | 227 | 256 | 1,783 | 12 | 68 | 84 | 289 |
| | warm (3) | 2,003 to 2,205 | 216 to 275 | 120 to 487 | 1,147 to 1,518 | 6 to 9 | 40 to 42 | 51 to 59 | 183 to 185 |

The target of the emulator (the counter warm at most 1.5 s in Firefox and in Chrome) is not met: 1.66 to 1.87 s in Firefox
(1.73 to 1.95 s in 83.1) and 1.73 to 2.13 s in Chrome (1.49 to 2.03 s). Firefox compiles the module again at each load,
1.2 to 1.3 s here (0.8 to 1.0 s in 83.1, on the same emulator: its times move by a third from one session to the next),
and step 83.2 made the code only 9% smaller; Chrome's warm loads spend 0.35 to 0.8 s on the page and on taking the
program from its cache. Neither part is the engine's: its own part (init to raster) is 0.25 to 0.3 s in Firefox and
0.7 to 1.1 s in Chrome. The first run of this measurement timed out in every load of both apps (no report from the page in
three minutes), and so did one more run of a site without the preloads; a run of `main`'s build, of the branch's program
with `main`'s loader and of the same site again then passed, and so did this run: the emulator, not the page (the cause
was not found).

The commands:

- `go run ./cmd/glutter-web perf -browser chromium -loads 4 ./examples/counter` (`-renderer webgl`, `-browser firefox`,
  `./examples/gallery`; `-browser-up` for the browser that runs already), three runs each
- `go run ./cmd/glutter-web build -o <site> ./examples/counter`, then
  `START=1 RENDERERS=webgl APKS=<fenix-161.0.1.multi.android-x86_64.apk> go run ./benchmarks/ui/androidweb 4 0 <site>`

## WebGPU and a page of text (step 83.4)

1.21 left this open: in Chromium WebGPU drew the scene of 2,000 texts (`benchmarks/ui`, `static`: 40 rows of 50 texts under a bar
that changes in every frame) at 139 frames a second, against WebGL 2's 509. Measured on 2026-12-09 in headless Chromium on the
Radeon RX 6800M, `benchmarks/ui/web.sh 4 3` (1280x800 pixels, no frame-rate limit), against the build of step 83.3, three runs:

| Scene | WebGPU, 83.3 | WebGPU, 83.4 | WebGL 2, 83.3 | WebGL 2, 83.4 |
|---|---|---|---|---|
| 2,000 texts (`static`) | 130.0 to 131.5 | 717.8 to 727.0 | 739.5 to 752.8 | 740.0 to 768.7 |
| a list that scrolls (`scroll`) | 651.5 to 663.2 | 924.2 to 928.7 | 955.4 to 988.9 | 978.1 to 991.4 |
| 480 texts that change (`cells`) | 48.4 to 49.3 | 47.6 to 48.1 | 48.5 to 49.3 | 47.6 to 49.7 |

**The cause.** With `GLUTTER_FRAME_STATS=1` a frame of the 2,000 texts took the WebGPU renderer 14 ms of WebAssembly (the
`raster` of the engine's statistics), against 0.9 ms for WebGL 2's. The engine made the WebGPU renderer without `Damage`,
because the browser presents the whole canvas and is told no damage; but the renderer draws into a frame texture that it
keeps, and copies all of it into the canvas, so it can draw only what changed, as `vulkan` and `gles` do. With damage the
raster of that frame is 1.0 ms: the damage tracker 0.34 ms and the frame's build 0.40 ms, as for WebGL 2, then 0.15 ms to
record and submit it.

**The calls.** Counted through `Reflect` (every call from Go into JavaScript goes through it in `wasm_exec.js`) and the
prototypes of the WebGPU API, a steady frame makes 19 calls into JavaScript and 29 of the API. It made 24: `Configure` no
longer reads the canvas's size (two), `Acquire` no longer reads the texture's size or makes a view (three), and the pass into
the canvas begins with a descriptor that the device keeps, whose view the helper makes. WebGL 2 makes some 52 calls into
JavaScript for the same frame.

**What is left.** WebGPU stays 3 to 5% under WebGL 2 for the 2,000 texts: 0.08 ms of a frame of 1.3 ms. A page that does
nothing in each frame but take the canvas's texture, clear it in a pass and submit takes 0.23 ms with WebGPU and 0.16 ms with
WebGL 2's clear (four runs, 2,000 frames each): Chromium's own cost of a WebGPU frame is about the gap. A V8 profile of the two
renderers (`--js-flags=--prof`, the wasm functions named from the program's name section) puts the rest of the frame within a
few microseconds of each other. An opaque canvas costs that empty page 0.12 ms more than WebGL 2 instead of 0.065, but a
premultiplied one made no difference to Glutter's frames, so the canvas stays opaque.

**The list** gains 40%: its frames that scroll move the kept pixels and draw the rows that came in (step 72.5), which the WebGPU
renderer did not do without damage. **The texts that change** lose 2%: every frame changes almost everywhere, so the damage
tracker's work buys nothing; WebGL 2 pays it too.

The commands: `BENCH_WORK=<dir> SCENES=static benchmarks/ui/web.sh 4 3 glutter`, and `"glutter@step-83.3 glutter"` for the
comparison.

## Measured again for 1.27 (step 83.5)

Step 83.1's tables, measured again on 2026-12-09 on the code of 1.27 with the same tools on the same machine. Step 83.1 measured
the code of 1.26, so its numbers are in brackets.

### The size of `app.wasm`

`glutter-web size` (release builds, stripped; MB is 2^20 bytes):

| | counter | gallery | game3d |
|---|---|---|---|
| raw | 35.90 MB (42.80) | 58.47 MB (65.03) | 41.49 MB (48.41) |
| gzip (best level) | 7.07 MB (9.65) | 10.52 MB (13.03) | 8.34 MB (10.94) |
| brotli (quality 11) | 4.81 MB (6.77) | 6.93 MB (8.82) | 5.67 MB (7.64) |
| code (functions) | 17.84 MB, 25,645 (19.57 MB, 26,807) | 27.34 MB, 45,904 (28.83 MB, 46,928) | 20.60 MB, 28,245 (22.34 MB, 29,427) |
| data | 17.21 MB (22.37) | 30.20 MB (35.26) | 20.03 MB (25.21) |
| of which embedded files | 0.31 MB (4.39) | 0.31 MB (4.39) | 0.62 MB (4.70) |

These are within 0.1 MB of step 83.2's. A page also downloads the start fonts beside the program, at the same time: Roboto is
1.33 MB with gzip and Material Icons 0.54 MB.

### The start

The first frame on the desktop, headless, on the Radeon RX 6800M (`glutter-web perf -loads 4`, the median of three runs), in
milliseconds:

| App, browser | Cold | Warm |
|---|---|---|
| counter, Chromium, WebGPU | 1,869 (2,054) | 728 (932) |
| counter, Chromium, WebGL 2 | 2,521 (2,519) | 390 (438) |
| counter, Firefox, WebGPU | 492 (715) | 402 (544) |
| gallery, Chromium, WebGPU | 1,984 (2,331) | 802 (1,111) |
| gallery, Chromium, WebGL 2 | 2,309 (2,322) | 772 (831) |
| gallery, Firefox, WebGPU | 790 (1,112) | 760 (892) |

The parts, as in step 83.1's table:

| App, browser | Load | Page | Download | Compile | Init | Setup | Build | Raster |
|---|---|---|---|---|---|---|---|---|
| counter, Chromium, WebGPU | cold | 14 | 108 | 48 | 52 | 1,602 | 0 | 46 |
| | warm | 12 | 79 | 80 | 5 | 418 | 0 | 20 |
| counter, Chromium, WebGL 2 | cold | 13 | 107 | 49 | 51 | 1,012 | 62 | 1,221 |
| | warm | 16 | 115 | 156 | 8 | 41 | 16 | 43 |
| counter, Firefox, WebGPU | cold | 60 | 36 | 292 | 6 | 80 | 0 | 23 |
| | warm | 5 | 12 | 291 | 6 | 64 | 0 | 20 |
| gallery, Chromium, WebGPU | cold | 12 | 156 | 78 | 64 | 1,520 | 0 | 152 |
| | warm | 10 | 173 | 253 | 9 | 333 | 0 | 165 |
| gallery, Chromium, WebGL 2 | cold | 13 | 160 | 80 | 65 | 915 | 169 | 921 |
| | warm | 18 | 167 | 251 | 9 | 47 | 85 | 165 |
| gallery, Firefox, WebGPU | cold | 34 | 82 | 369 | 7 | 144 | 0 | 171 |
| | warm | 6 | 17 | 397 | 5 | 139 | 0 | 171 |

The emulator's browsers (`START=1 RENDERERS=webgl`; AVD `glutter-37`, SwiftShader; Firefox for Android 161.0.1):

| App, browser | Load | Total | Page | Download | Compile | Init | Setup | Build | Raster |
|---|---|---|---|---|---|---|---|---|---|
| counter, Chrome | cold | 11,102 (11,501) | 510 | 1,009 | 100 | 110 | 213 | 95 | 9,065 |
| | warm (3) | 1,469 to 1,751 (1,493 to 2,026) | 234 to 335 | 384 to 480 | 38 to 57 | 109 to 207 | 151 to 373 | 56 to 93 | 214 to 473 |
| counter, Firefox | cold | 3,331 (5,723) | 368 | 274 | 1,473 | 51 | 538 | 2 | 624 |
| | warm (3) | 1,640 to 2,041 (1,725 to 1,948) | 202 to 233 | 39 to 112 | 1,145 to 1,490 | 6 to 10 | 36 to 55 | 12 to 15 | 165 to 171 |
| gallery, Chrome | cold | 3,757 (10,524 to 10,815) | 474 | 1,171 | 70 | 78 | 243 | 184 | 1,536 |
| | warm (3) | 1,719 to 2,155 (2,666 to 3,205) | 228 to 341 | 415 to 737 | 67 to 467 | 67 to 153 | 183 to 243 | 133 to 307 | 307 to 372 |
| gallery, Firefox | cold | 3,044 (3,838) | 348 | 488 | 1,790 | 10 | 57 | 71 | 282 |
| | warm (3) | 1,804 to 2,156 (1,943 to 2,078) | 146 to 523 | 101 to 122 | 1,057 to 1,479 | 6 to 8 | 41 to 44 | 50 to 55 | 175 to 190 |

What 1.27 changed, against step 83.1:

- **Desktop Chromium with WebGPU.** The warm first frame is 0.2 to 0.3 s sooner (728 against 932 ms for the counter, 802
  against 1,111 for the gallery). The cold one is 0.2 to 0.35 s sooner. Most of it is still the adapter of a Chromium that
  has just started (step 83.3).
- **Desktop Firefox.** The first frame is 0.13 to 0.32 s sooner, cold and warm, now that the device is not awaited.
- **WebGL 2 in desktop Chromium.** The cold start is the same, because it is the shaders that ANGLE compiles. The warm one is
  40 to 60 ms sooner.
- **The emulator's Chrome.** The counter's cold start is still the shaders that SwiftShader compiles on the CPU (a raster of
  9 s). Its warm start is 1.47 to 1.75 s, against 1.49 to 2.03 s.
  - The gallery's cold start is 3.8 s, against 10.5 to 10.8 s in 83.1 and 4.6 s in 83.3. The difference is the raster: 1.5 s,
    against 7.9 s.
  - The run measures the gallery after the counter, in the same browser. Clearing the site's data does not clear the browser's
    GPU shader cache, so the gallery's cold raster may find the counter's shaders there.
  - This is not shown to be a change of the page.
- **The emulator's Firefox.** It compiles the module again at every load, 1.1 to 1.5 s, warm too, so it is level with 83.1:
  1.64 to 2.04 s for the counter warm.

**The targets of M83.** These are the targets that SPEC §15 and steps 83.2 to 83.4 set:
- **Met:**
  - the sizes of step 83.2;
  - SPEC §15's start under 1 s with `app.wasm` in the cache, in every desktop browser;
  - the warm targets of step 83.3 for the gallery and for WebGL 2.
- **Not met:**
  - SPEC §15's size of `app.wasm.gz`, under 4 MB for the counter and 5 MB for the gallery. Those limits were written in 1.1 for a
    program without the web platform and renderers;
  - the cold targets of Chromium, for the reason in step 83.3;
  - the counter's warm 0.7 s in Chromium with WebGPU (0.73 s);
  - the emulator's 1.5 s for the counter warm, which Chrome reaches in one load of three and Firefox in none;
  - WebGPU at least as fast as WebGL 2 for the 2,000 texts: 3 to 5% under, which is the browser's floor (step 83.4).

The commands are those of step 83.1: `go run ./cmd/glutter-web size ./examples/counter`, then
`go run ./cmd/glutter-web perf -browser chromium -loads 4 ./examples/counter` (`-renderer webgl`, `-browser firefox`,
`./examples/gallery`, three runs each), and `START=1 RENDERERS=webgl APKS=<fenix-161.0.1.multi.android-x86_64.apk> go run
./benchmarks/ui/androidweb 4 0 <site>`.

## Video on every platform (step 84.6)

`examples/video`, a release build, playing the 1080p H.264 test video (`count-1920x1080-h264.mp4`, 1920x1080 at 30 frames a
second, with AAC sound) in a loop in its 640x640 window (the video drawn at 480x270), measured on 2026-12-10: the CPU time over 10
seconds after 5 seconds of playback, as a share of one core, and the proportional memory (PSS) at the end. Each number is one run,
on this machine (16 threads). On every platform each frame is copied out of the decoder into a `ui.Image` (or, on the web, by the
browser into the texture), so the numbers hold that copy; none of these environments has a GPU that decodes.

| Where | Renderer | CPU, share of a core | PSS | What the number holds |
|---|---|---|---|---|
| Linux, under Xvfb | `vulkan` (llvmpipe) | 153% | 454 MB | the app's process: GStreamer's `avdec_h264` decodes in its threads; Xvfb has no GPU, so the drawing is on the CPU too |
| | `gles` (llvmpipe) | 114% | 504 MB | the same |
| | `soft` | 136% | 296 MB | the same, the frame scaled on the CPU |
| Windows under Wine | `d3d12` (vkd3d on lavapipe) | 223% (238% with every process of the prefix) | 961 MB (1,096 MB) | the app's process: Wine's media engine decodes through the host's GStreamer and converts the frames; lavapipe draws on the CPU |
| | `soft` | 208% (221%) | 347 MB (472 MB) | the same |
| Chromium | `webgpu` | 62% | 719 MB | every process of the browser (the GPU process decodes; the page copies the element into its texture), without the page's X server |
| | `webgl` | 61% | 707 MB | the same |
| The Android emulator (x86_64, API 37) | `vulkan` (SwiftShader behind gfxstream) | 73% | 137 MB | the app's process only (`dumpsys meminfo` for the PSS): it converts each YUV frame into RGBA and uploads it; `MediaPlayer` decodes in the system's media service, whose `c2.goldfish.h264.decoder` decodes on the host |
| | `gles` (ANGLE on SwiftShader) | 67% | 139 MB | the same |

What the numbers say:

- The frames are copied, on every platform: a 1080p frame is 8 MB, 240 MB a second. A later step can share the decoder's buffers
  (dma-bufs on Linux, a Direct3D 11 texture on Windows, `AHardwareBuffer`s on Android) with the renderer; on the web the browser
  copies on the GPU already, which is why Chromium is the cheapest here.
- On a machine with a GPU the drawing leaves the CPU (llvmpipe and lavapipe take most of the share of `vulkan`, `gles` and `d3d12`
  here), and a hardware decoder (VA-API through GStreamer's `va` plugin, Media Foundation's DXVA, the phone's codec) takes the
  decoding.
- **A leak that the measurement found:** with `soft` the first run on Linux reached a PSS of 3,550 MB in 15 seconds and 4.3 GB
  after 20. The software renderer's mipmap cache kept the chain of each video frame, which holds the frame, for the 240 frames of
  its idle limit. It now keeps the chain of a source's newest frame only (SPEC §9.1, step 84.6), and the same run stays at 296 MB;
  Vulkan and OpenGL ES, which keep one texture for each source, were flat already.

The commands (each test runs only with `GLUTTER_VIDEO_PERF=1`):

- Linux: `scripts/headless-audio.sh -- scripts/headless-x11.sh -- go test -tags glutter_display -run TestVideoPerfOnLinux -v ./examples`
- Wine: `scripts/headless-audio.sh -- go test -tags glutter_wine -p 1 -run TestVideoPerfUnderWine -v ./examples`
- Chromium: `go test -tags glutter_browser -run TestVideoPerfInChromium -v ./examples`
- The emulator: `go run ./cmd/glutter-android perf -avd glutter-37-audio -renderer vulkan -starts 1 -settle 5s -seconds 10 -frames=false -env GLUTTER_VIDEO=count-1920x1080-h264.mp4 ./examples/video` (its "idle" window is the playback)

**An hour of looping.** `TestLeaksGStreamerPlayerThatLoops` (`internal/platform/linux/gst`) plays the 320x240 VP9 video in a loop,
a step being one loop of its two seconds: 15 loops by default, and with `LEAKTEST_SCALE=150` 1,803 loops, an hour. Run on 2026-12-10: 1,803 loops and 108,181 frames in 3,620 s. The live Go heap was 508 KB at the base, 844 KB after 450 loops (a frame of 300 KB that the player was copying at that moment) and 539 KB after 1,800; the live objects 1,325, 1,504 and 1,521; GStreamer's C heap 9 MB at all three; 4 goroutines, no C block of package `dl` and no handle left. The first hour's run failed on the frame in flight, which a heap profile (`LEAKTEST_PROFILE`) found in `copyFrame`: the test's slack is now three frames.

## A wave in the browser of a phone (step 89.1)

The owner's report of 2026-12-11: the music player of rm4n0s.dev's Playground played its music slower in its Wave view, on Android
in Chrome, in fullscreen. The view draws the wave of the last 20 ms of the music (960 points, a path stroked 2 wide, joined round)
over 370 x 300 logical pixels, a new path at every frame. A path is rasterized on the CPU into the coverage atlas (SPEC §9.1); at a
ratio of 2.625 the wave covers 13 tiles of 256 pixels.

**The cost of the wave's coverage.** `soft.BenchmarkMaskOfAWave` (`internal/gpu/soft/masker_test.go`): a new wave at every frame
through `gpu.MaskCache` with the renderers' rasterizer, on this machine (AMD Ryzen 9 6900HX), Go 1.27.3; WebAssembly under Node
22 (`GOOS=js GOARCH=wasm go test -exec "$(go env GOROOT)/lib/wasm/go_js_wasm_exec"`). Three runs each; 1.28.4 measured from a
worktree of `v1.28.4` with the same benchmark and `soft.OpMask` as the rasterizer.

| | 1.28.4 | step 89.1 |
|---|---|---|
| A frame, native | 18.6 to 19.3 ms | 4.4 to 4.6 ms |
| A frame, WebAssembly | 78.1 to 82.0 ms | 14.6 to 15.0 ms |
| Allocated a frame | 16.0 MB in 600 allocations | 0.50 MB in 66 (0.58 MB in 67 in WebAssembly) |

Three things made 1.28.4's frame: each tile was rasterized by itself, so the stroke was outlined and every edge of it walked 13
times; each tile allocated an accumulation buffer of 8 bytes a pixel, a coverage of 4 and bytes of 1; and the conversion of the
coverage to bytes called Go's `min` and `max` of floats, which in WebAssembly are calls of the runtime (`runtime.fmin64`,
`runtime.fmax64`), for each pixel. A CPU profile of the page in Chrome on the emulator, with the wave rasterized once a frame but
the conversion unchanged, had 41% of the main thread in the conversion's loop and 24% in `fmin64` and `fmax64`.

**The app on the Android emulator.** The music player as rm4n0s.dev released it at 0.1.5, on Glutter 1.28.4 (a stroked path for the
wave, at every frame, and the web's default audio buffer of 100 ms), with only a line that publishes the position of the music,
built by `glutter-web build` (a release build) against 1.28.4 and against the step. The emulator `glutter-37-audio` (the image `android-37.2`, Google APIs,
x86_64, `-gpu host` on the Radeon of this machine), Chrome, the page in fullscreen (411 x 809 CSS pixels, a ratio of 2.625), served
from `localhost` through `adb reverse` (an AudioWorklet needs a secure context), the first track, the Wave view. The speed is the
music's position against the page's clock over three windows of 10 s; the main thread's busy share is Chrome's `TaskDuration` over
5 s after them. The runs alternate between the two builds.

| Build | The three windows | The music's speed | Main thread busy |
|---|---|---|---|
| 1.28.4 | 82% 93% 98% | 91% | 99% |
| | 83% 95% 94% | 91% | 98% |
| | 86% 97% 97% | 93% | 98% |
| step 89.1 | 101% 100% 100% | 100% | 66% |
| | 100% 94% 101% | 98% | 52% |
| | 101% 100% 100% | 100% | 67% |

With 1.28.4 the main thread is always busy and a frame of the Wave view takes longer than the 100 ms of the audio ring, so the
ring runs dry and the worklet plays silence: the music is held back. With the step the main thread has room, and the music keeps
its speed; one window of the second run was at 94%. The emulator runs on a desktop CPU, so `docs/MANUAL-CHECKS.md` § 89.1 asks
for a phone. The app's own fix (rm4n0s.dev 0.1.6: half a second of audio buffer, the wave drawn with rectangles, the visuals at
30 Hz) is independent of this one.

## Linux startup, resident memory and executable size

Step 92.1 measures Glutter release builds on a running Linux display. Run
`scripts/perf-linux.py` from the repository root with Python 3, Go and
`readelf`. On a scale-1 display, use the commands below for each backend. Set
the display and driver labels to match the machine. Run X11 in a session with
accelerated X11 or Xwayland, and Wayland in a native Wayland session. A headless
Sway session can use `WLR_RENDERER=gles2` with `scripts/headless-wayland.sh`.
Use `glxinfo -B` to check X11 acceleration. Label Xvfb or other software runs
explicitly.

```sh
timeout -k 10s 10m scripts/perf-linux.py --backend x11 \
    --display-label 'Accelerated Xwayland' --driver-label 'Mesa 26.2.8' \
    --report linux-x11.json
timeout -k 10s 10m scripts/perf-linux.py --backend wayland \
    --display-label 'Native Wayland' --driver-label 'Mesa 26.2.8' \
    --report linux-wayland.json
```

Add `--app empty --renderer vulkan gles soft` and name a fresh report file to
compare the named renderers. The default `auto` run covers the README counter,
the counter example, the default gallery page and the animated bar. The bar
opens a 1280×800 window. The README counter, example counter and gallery use
their own default sizes. Use the same display settings for later runs.

Each configuration launches five cold and warm pairs. The first launch of
each pair gets empty caches for Glutter's shaders and Mesa's shaders. The
second reuses them. The runner shares private font cache directories. The OS
page cache and the system font caches remain available. A cold shader cache
does not represent a reboot.

The wall clock starts immediately before launch and stops when the first
presentation log reaches the runner. The engine's timings include startup
stages, draw time and renderer failures. The driver reports shader cache
counts where available. Linux process status supplies current and peak RSS,
including file-backed mappings. The first-frame heap figure comes from the
engine. Use the settled sample from the last warm launch for memory comparison.
For the animated bar, it comes from the benchmark after two seconds of warm-up
and ten seconds of drawing. The JSON includes the benchmark's separate memory
report after collection. The pre-draw to first-presentation change in RSS spans
GPU initialization and first-frame rendering.

### Executable sizes at the baseline revision

Linux amd64, Go 1.27.4, revision `b38f96dde1af1d71f19be5c8c2092624f2bf76b7`.
The figures are bytes in the stripped programs. The counter size guard uses a
separate unstripped build. The symbol build attributes the 3,997,992 embedded
font bytes to Roboto Variable and Material Icons, including in the two apps
that draw no icons. Other bytes include data, section alignment and ELF
headers.

| App | Total | Code | Go function tables | Go types | Embedded fonts | Other |
|---|---:|---:|---:|---:|---:|---:|
| README counter | 29,536,519 | 10,272,145 | 9,288,782 | 3,402,640 | 3,997,992 | 2,574,960 |
| Counter example | 29,774,087 | 10,358,929 | 9,399,721 | 3,435,408 | 3,997,992 | 2,582,037 |
| Gallery | 41,865,479 | 14,980,369 | 14,629,822 | 5,484,144 | 3,997,992 | 2,773,152 |
| Animated bar | 25,878,791 | 8,757,457 | 7,742,165 | 2,837,080 | 3,997,992 | 2,544,097 |

### Startup and memory on the Radeon 680M

AMD Ryzen 9 6900HX, Radeon 680M, Mesa 26.2.8 and Go 1.27.4 with
`GOMAXPROCS=8`. The displays were
accelerated Xwayland and native headless Sway with GLES2, both at scale 1.
Vulkan selected the Radeon 680M with `GLUTTER_VULKAN_DEVICE='Radeon 680M'`
on this dual-GPU machine. The system loader's driver discovery was enabled.

The timings are medians and ranges in milliseconds over five pairs per
row. RSS is in MiB from the settled warm run. Peak is the high-water mark
of that same process. The settled column gives total, anonymous, file-backed
and shared memory in that order. Both `auto` paths chose Vulkan.

| Backend | Configuration | Cold, ms (range) | Warm, ms (range) | Peak RSS | Settled RSS / anon / file / shared |
|---|---|---:|---:|---:|---:|
| x11 | auto/readme | 605.9 (588.3–613.4) | 323.7 (322.3–328.1) | 162.2 | 135.8 / 27.1 / 108.7 / 0.0 |
| x11 | auto/counter | 1417.5 (1333.3–1543.0) | 517.1 (432.4–534.5) | 163.4 | 137.4 / 28.6 / 108.7 / 0.0 |
| x11 | auto/gallery | 653.2 (649.5–673.4) | 373.6 (368.7–382.1) | 177.0 | 155.0 / 37.5 / 117.6 / 0.0 |
| x11 | auto/empty | 455.9 (452.3–470.8) | 290.7 (287.2–296.5) | 157.7 | 131.2 / 25.9 / 105.3 / 0.0 |
| x11 | vulkan/empty | 455.5 (444.2–465.8) | 294.6 (291.2–296.7) | 156.9 | 131.2 / 25.9 / 105.2 / 0.0 |
| x11 | gles/empty | 611.1 (599.7–620.5) | 153.4 (144.0–159.3) | 161.6 | 157.8 / 46.7 / 111.1 / 0.0 |
| x11 | soft/empty | 42.9 (41.7–44.4) | 43.0 (42.9–43.3) | 47.2 | 47.2 / 17.0 / 26.3 / 3.9 |
| wayland | auto/readme | 543.9 (540.3–557.4) | 274.0 (270.2–277.9) | 140.5 | 80.2 / 17.7 / 62.5 / 0.0 |
| wayland | auto/counter | 743.6 (735.1–763.9) | 281.9 (276.0–286.6) | 142.1 | 82.0 / 19.3 / 62.8 / 0.0 |
| wayland | auto/gallery | 593.9 (584.5–612.9) | 321.6 (316.6–328.6) | 153.2 | 99.5 / 28.9 / 70.6 / 0.0 |
| wayland | auto/empty | 397.8 (392.9–413.1) | 236.6 (234.7–246.4) | 136.1 | 75.5 / 16.3 / 59.3 / 0.0 |
| wayland | vulkan/empty | 398.3 (395.9–418.1) | 239.4 (235.8–241.2) | 135.7 | 75.4 / 16.3 / 59.0 / 0.0 |
| wayland | gles/empty | 571.0 (548.3–602.9) | 110.1 (109.4–114.1) | 159.3 | 155.7 / 46.0 / 109.7 / 0.0 |
| wayland | soft/empty | 36.1 (34.5–36.3) | 36.2 (35.2–37.4) | 49.1 | 49.1 / 16.4 / 24.9 / 7.8 |

For the animated bar with `auto` and warm Vulkan shaders, Xwayland took a
median 6 ms to connect and another 59 ms to create the window. Native Wayland
connected in 1 ms, and window creation rounded to 0 ms. The GPU device stage took 192 ms on Xwayland
and 205 ms on Wayland, with shader work at or below 0.1 ms. The empty cache
added 148 ms of shader work on Xwayland and 141 ms on Wayland. The last warm
process on each backend loaded 40,064 bytes of Vulkan pipeline cache. The
bar's first-frame Go heap was about 2 MiB. Its live heap after collection
was 1.0 MiB on both backends.

Use the empty scene for small changes to setup. Its warm launches varied
by 9–12 ms in the two `auto` configurations. The Xwayland counter example
varied much more. Keep the range visible and alternate versions on the same
display before drawing a conclusion. For 92.2, measure the window-creation
stage and peak RSS while checking renderer fallback. For 92.3, measure device
opening with the normal driver set and report the shader cache separately.
For the size steps, compare the two counters, preserve the gallery glyphs
and include decode cost, retained memory and the final linked bytes.

### X11 Vulkan without EGL at window creation (step 92.2)

The parent revision was `8f4058e1`. I built the parent and candidate with the
same Go 1.27.4 toolchain and flags as the baseline. Each configuration used
five pairs of cold and warm starts per build. I alternated the build order
and kept the shader caches private. The display, device and driver match the
baseline. Compare within each row because absolute times varied between the
two sessions.

The table reports median and range in milliseconds. Window creation is the
median engine stage after display connection. Peak RSS is the median
high-water mark of the warm samples in MiB.

| Backend | Configuration | Cold before | Warm before | Cold after | Warm after | Window creation | Peak RSS |
|---|---|---:|---:|---:|---:|---:|---:|
| x11 | `vulkan/empty` | 815.3 (765.6–879.8) | 525.8 (489.5–536.7) | 730.6 (686.7–832.6) | 441.1 (405.0–465.6) | 107 → 1 | 157.5 → 136.9 |
| x11 | `vulkan/readme` | 1064.6 (1038.9–1090.3) | 576.0 (560.1–610.3) | 968.8 (962.4–1000.6) | 501.4 (479.3–512.8) | 108 → 1 | 162.5 → 142.0 |
| x11 | `vulkan/counter` | 1424.9 (1394.2–1459.0) | 616.4 (595.2–661.3) | 1308.0 (1279.8–1379.6) | 510.8 (472.2–574.8) | 112 → 0 | 163.7 → 142.8 |
| x11 | `auto/empty` | 786.9 (760.2–836.6) | 519.7 (461.7–542.5) | 789.1 (756.2–805.1) | 489.5 (470.4–496.1) | 105 → 106 | 157.6 → 157.8 |
| x11 | `auto/readme` | 1077.7 (1037.5–1157.4) | 575.1 (564.0–703.7) | 1092.0 (1016.1–1109.5) | 586.7 (564.3–630.9) | 115 → 108 | 162.8 → 162.2 |
| x11 | `auto/counter` | 1332.0 (1300.5–1386.4) | 560.0 (547.2–594.0) | 1341.5 (1317.0–1358.6) | 570.4 (558.3–579.9) | 100 → 101 | 163.8 → 163.5 |
| x11 | `auto/gallery` | 1128.0 (1104.4–1145.8) | 662.2 (649.8–683.3) | 1124.1 (1092.5–1168.1) | 663.0 (620.2–687.9) | 100 → 99 | 175.6 → 176.3 |
| x11 | `gles/empty` | 1097.1 (1077.5–1239.9) | 240.8 (231.1–259.3) | 1118.5 (1091.3–1188.3) | 238.5 (232.0–252.3) | 94 → 91 | 161.8 → 162.0 |
| x11 | `soft/empty` | 78.6 (74.1–82.6) | 83.9 (81.0–85.4) | 85.3 (79.3–92.8) | 81.3 (75.6–84.8) | 0 → 1 | 46.5 → 46.7 |
| wayland | `vulkan/empty` | 575.9 (569.7–604.8) | 327.7 (322.1–334.9) | 566.8 (505.5–575.2) | 319.3 (303.8–336.3) | 1 → 1 | 135.7 → 135.5 |
| wayland | `auto/empty` | 490.5 (483.3–501.5) | 272.1 (271.5–278.5) | 470.4 (466.5–505.5) | 275.3 (268.1–279.0) | 0 → 0 | 135.4 → 135.1 |

The three named Vulkan apps saved 75–106 ms in warm startup and about
20–21 MiB in peak RSS. Window creation fell by 106–112 ms. The remainder
varied, including the time inside the Vulkan loader.

A named Vulkan window on X11 uses a native 24-bit TrueColor visual when one
is available. A display without a suitable visual keeps the EGL query.
The display test presents without logging an EGL lookup when the library is
deliberately unavailable. It reports the old lookup when run with the
parent's X11 window code.
The software path keeps its own visual. The `auto` and GLES paths keep the
EGL choice on the first window. For later windows, the backend reuses the
visual to preserve live GLES contexts. A regression test creates a second
surface after the first has presented and then presents again on the first.
The parent's X11 window code fails when it tries to create the second
surface. The window stage and RSS of the
`auto`, GLES, software and Wayland controls changed little.

### Vulkan discovery (step 92.3)

The comparison uses `84c83318` with the new timing hooks as the baseline.
Each build ran five cold and warm pairs per app and backend, alternating the
build order and keeping shader caches private. Both builds used Go 1.27.4,
Mesa 26.2.8 and the Vulkan 1.4.363 loader. The unfiltered Wayland runs
selected the Radeon 680M (Rembrandt). The unfiltered Xwayland runs selected
the Radeon RX 6800M (Navi 22). Each A/B pair used the same GPU.

First-frame times are median and range in milliseconds.

| Backend | App | Cold before | Cold after | Warm before | Warm after |
|---|---|---:|---:|---:|---:|
| Wayland | `empty` | 1132.0 (1099.9–1168.7) | 584.2 (565.5–595.0) | 886.1 (877.9–942.7) | 343.3 (329.2–354.8) |
| Wayland | `counter` | 1629.9 (1608.5–1688.0) | 1085.8 (1066.7–1107.9) | 963.1 (954.0–980.4) | 405.5 (392.3–418.7) |
| Xwayland | `empty` | 578.8 (568.2–590.0) | 574.0 (565.4–576.5) | 348.5 (339.6–351.9) | 331.0 (313.2–342.9) |
| Xwayland | `counter` | 1093.1 (1076.7–1121.4) | 1096.5 (1082.9–1108.4) | 415.1 (403.7–430.9) | 413.6 (399.1–430.8) |

The empty app reports the following warm median stage times in milliseconds.
A dash means the successful launch did not run extension enumeration.

| Stage | Wayland before | Wayland after | Xwayland before | Xwayland after |
|---|---:|---:|---:|---:|
| Loader opening and binding | 0.34 | 0.34 | 0.46 | 0.34 |
| Instance extension enumeration | 582.77 | — | 129.65 | — |
| Instance creation | 208.62 | 243.82 | 100.08 | 223.94 |
| Physical device enumeration | 32.35 | 33.14 | 34.32 | 31.68 |
| Physical device properties | 0.44 | 0.47 | 0.62 | 0.48 |
| Window surface creation | 0.01 | 0.01 | 0.01 | 0.01 |
| Device choice and presentation checks | 0.00 | 0.01 | 0.43 | 0.39 |
| Logical device creation and binding | 2.82 | 2.65 | 3.24 | 3.21 |
| Pipeline cache setup | 0.33 | 0.35 | 0.31 | 0.31 |
| Shader pipeline work | 0.10 | 0.10 | 0.10 | 0.10 |

Wayland warm startup improved by 543 ms for the empty app and 558 ms for
the counter. Instance creation took about 27–35 ms longer and the extension
query disappeared from successful launches. On Xwayland most of the query
time moved into instance creation and the startup ranges still overlap.
Cold pipeline work remained about 214 ms for the empty app and 648 ms for
the counter on Wayland, with warm pipeline work below 1 ms.

The initial Wayland experiments used the Radeon 680M in every run. The table
shows median warm first-frame time in milliseconds across five samples.

| Diagnostic | Empty | Counter |
|---|---:|---:|
| Normal loader and caches | 881.0 | 944.8 |
| Loader restricted to Radeon drivers in the child process | 94.0 | 167.6 |
| One upfront extension query | 684.1 | 770.7 |
| Extension checks during instance creation | 328.0 | 410.9 |
| Glutter and Mesa shader caches disabled | 1103.2 | 1619.7 |

`VK_LOADER_DRIVERS_SELECT=*radeon*` in the diagnostic child removed
llvmpipe from enumeration and let the same Radeon present. The product
keeps the normal driver list. The one-query prototype used a fixed array
and still repeated some loader work. The retained path lets the loader
check the byte-for-byte same extension names as it creates the instance.
It queries extension names only when the loader reports a missing one.

To repeat the normal measurements from the repository root, run
`timeout -k 10s 10m scripts/perf-linux.py --backend wayland --display-label 'Native Wayland' --driver-label 'Mesa 26.2.8' --app empty counter --renderer vulkan --report discovery-wayland.json`.
Use `--backend x11` and a fresh report filename on accelerated Xwayland.
The JSON records the detailed Vulkan stages with `GLUTTER_FRAME_STATS=1`.

### Native Material Icons packaging (step 92.4)

The README counter has no Material Icons glyphs. In a default build,
`widgets.RunApp` reaches `material/fonts.Register`, and that registration
keeps the complete 1,645,184-byte OTF in the executable. With
`glutter_no_material_icons`, the linker drops the font from this app. The
consumer-module test checks for the exact font bytes in the built programs
and verifies that both retain Roboto. The README counter rendered identical
pixels in both builds.

These are stripped Linux amd64 executable sizes from Go 1.27.4 with
`CGO_ENABLED=0`, `-buildvcs=false` and `-ldflags="-s -w"`.

| App | Font configuration | Bytes | Savings for the same app |
|---|---|---:|---:|
| README counter | Full Material Icons | 29,544,711 | — |
| README counter | `glutter_no_material_icons` | 27,894,023 | 1,650,688 |
| Counter example | Full Material Icons | 29,774,087 | — |
| Counter example | Seven-glyph subset experiment | 28,131,591 | 1,642,496 |

HarfBuzz 15.0.0 produced an identical 1,492-byte subset in two runs. The
glyphs covered the counter's add button, the Linux and iOS back-button
variants, a runtime check mark, and the close, expand and more controls. The
counter's plus sign matched the full font pixel for pixel. So did an RTL
route and a dialog opened after startup, including the built-in controls,
an icon constructed from a code point at runtime, and text styled with the
font family directly. A runtime request for the delete glyph disappeared
from both the icon and the styled text when its code point was outside the
subset. This makes complete glyph coverage an app-specific requirement.

The supported choices are the full font and explicit omission. Use the full
font for apps with unknown coverage. Web builds continue to ship the pinned
font asset beside `app.wasm`. The source font and its license are the same in
both native build configurations. See the [build command](GUIDE.md#build-a-native-app-without-bundled-material-icons).

### Lossless font compression (step 92.5)

The experiments used Go 1.27.4's `compress/zlib` at `BestCompression` on the
three pinned fonts separately. Two runs produced the same bytes. Each decoded
font matched its pinned source. Each candidate used `go build -overlay` to
substitute the packed data for the `go:embed` input and to decode it in the
font accessor. The decoder read into a buffer sized to the original file and
checked the stream's checksum and length. The two startup fonts each kept
one decoded buffer for registration. The Cupertino prototype decoded on first
use and let the existing font collection own the retained copy.

| Font | Original bytes | Packed bytes |
|---|---:|---:|
| Roboto Variable | 2,352,808 | 1,397,780 |
| Material Icons | 1,645,184 | 562,021 |
| Cupertino Icons | 257,628 | 116,711 |

Stripped Linux amd64 executable sizes, including decoder code and metadata.
The builds used `CGO_ENABLED=0`, `-buildvcs=false` and `-ldflags="-s -w"` on
the parent of this step, `b1923db5`.

| App | Packed font | Original executable bytes | Candidate bytes | Saved bytes |
|---|---|---:|---:|---:|
| README counter | Roboto | 29,544,711 | 28,590,343 | 954,368 |
| README counter | Material Icons | 29,544,711 | 28,463,367 | 1,081,344 |
| README counter | Roboto and Material Icons | 29,544,711 | 27,504,903 | 2,039,808 |
| README counter with `glutter_no_material_icons` | Roboto | 27,894,023 | 26,943,751 | 950,272 |
| Counter example | Roboto and Material Icons | 29,774,087 | 27,746,567 | 2,027,520 |
| Cupertino link fixture with an icon | Cupertino Icons | 8,089,863 | 7,954,695 | 135,168 |
| Cupertino link fixture without an icon | Cupertino Icons | 7,831,815 | 7,831,815 | 0 |

The reduced README build was the same size with both fonts packed as with
only Roboto packed. An executable scan confirmed that it held the packed
Roboto and omitted the packed Material Icons. The fixture without a Cupertino
icon had neither the original nor the packed Cupertino font bytes.

On Xvfb with the software renderer, the runs used `GOMAXPROCS=8` and the
startup runner's private caches. Launch timings and peak RSS are medians and
ranges from five cold and warm pairs per row. The settled values are medians
from two warm samples taken ten seconds after first presentation. The four
settled values give total, anonymous, file-backed and shared RSS in MiB.

| App and fonts | Cold ms (range) | Warm ms (range) | Warm peak MiB (range) | Settled MiB | First-frame Go heap MiB |
|---|---:|---:|---:|---:|---:|
| README, original | 93.7 (92.4–98.4) | 92.6 (90.2–94.1) | 56.7 (56.4–56.9) | 56.8 / 23.9 / 29.2 / 3.7 | 9 |
| README, packed Roboto | 117.9 (112.0–124.5) | 117.3 (114.7–119.0) | 61.6 (61.4–61.8) | 61.7 / 27.8 / 30.3 / 3.7 | 11 |
| README, packed Material Icons | 102.5 (98.1–110.9) | 103.8 (100.0–106.8) | 58.3 (58.2–58.9) | 58.6 / 25.8 / 29.1 / 3.7 | 11 |
| README, both packed | 125.1 (124.3–126.0) | 126.9 (122.6–129.6) | 62.4 (62.2–62.7) | 62.5 / 29.0 / 29.9 / 3.7 | 13 |
| README without Material Icons, original | 92.3 (87.9–95.5) | 91.6 (87.8–95.5) | 55.2 (53.9–55.6) | 45.3 / 23.3 / 18.3 / 3.7 | 9 |
| README without Material Icons, packed Roboto | 116.7 (116.1–118.5) | 116.0 (113.7–119.7) | 57.8 (57.3–59.8) | 58.6 / 25.5 / 29.5 / 3.7 | 11 |
| README without Material Icons, both packed | 116.0 (112.1–118.2) | 115.4 (111.5–120.0) | 59.3 (57.4–59.8) | 58.4 / 25.5 / 29.3 / 3.7 | 11 |
| Counter, original | 108.0 (100.8–116.2) | 106.3 (99.6–115.3) | 52.7 (52.0–53.3) | 53.1 / 21.1 / 29.7 / 2.3 | 9 |
| Counter, both packed | 137.0 (134.0–140.7) | 140.7 (133.5–147.7) | 57.6 (57.4–58.3) | 57.7 / 25.5 / 29.9 / 2.3 | 13 |

Across the cold and warm software launches of the README counter, inflating
Roboto took 23.8–29.1 ms and inflating Material Icons took 9.4–12.4 ms.
Across 100 isolated decodes per font, Roboto allocated 2,988,547 bytes in
2,406 allocations per decode and Material Icons allocated 1,758,081 bytes in
454 allocations. The respective retained font buffers are 2,352,808 and
1,645,184 bytes. Their parsed tables refer into those buffers. The
uncompressed build uses file-backed font bytes for those tables.

Native Wayland with the Radeon 680M (RADV, Mesa 26.2.8) used headless Sway
with its GLES2 compositor renderer and ordinary Vulkan driver discovery.
The paired runs used the same device throughout. The memory columns use the
same sampling as the software runs.

| App and fonts | Cold ms (range) | Warm ms (range) | Warm peak MiB (range) | Settled MiB | First-frame Go heap MiB |
|---|---:|---:|---:|---:|---:|
| README, original | 626.1 (608.9–729.4) | 311.1 (290.1–327.0) | 132.4 (132.1–133.0) | 79.1 / 16.8 / 62.3 / 0.0 | 2 |
| README, both packed | 665.6 (651.0–689.1) | 344.7 (338.1–357.6) | 138.1 (137.6–138.4) | 84.9 / 21.9 / 63.0 / 0.0 | 7 |
| Counter, original | 863.2 (859.3–875.0) | 320.4 (310.7–326.1) | 134.2 (133.9–134.6) | 81.7 / 18.9 / 62.8 / 0.0 | 4 |
| Counter, both packed | 913.2 (889.0–921.5) | 353.0 (347.6–362.6) | 139.2 (138.6–139.9) | 86.4 / 23.2 / 63.2 / 0.0 | 8 |

Keep the two startup fonts in their original form. On software, the README
counter's warm launch took 12% longer with only Material Icons packed and
27% longer with only Roboto packed. Compressing both increased median warm
startup on Vulkan Wayland by 11% for the README and 10% for the counter
example. It added around 5 MiB to the warm peak on both renderers. The
reduced build also incurred Roboto's full decoding delay. Software captures
of the example counter's first frame matched byte for byte.

A two-window variant of `examples/multiwindow` added a Cupertino heart to
its already visible first window, then opened a second window with the same
icon. It ran five times per build on Xvfb, alternating the order. The late
frame time starts at the state change and ends at the post-frame callback.
Peak and settled RSS were sampled ten seconds after a collection following
the second window's first frame. The packed executable was 139,264 bytes
smaller (30,220,551 to 30,081,287).

| Cupertino Icons | Late frame ms (range) | Peak RSS MiB (range) | Settled MiB | Go heap after GC MiB |
|---|---:|---:|---:|---:|
| Original | 25.61 (23.99–26.39) | 51.03 (50.22–53.59) | 50.02 / 17.39 / 30.12 / 2.51 | 5.41 |
| Packed | 29.77 (28.00–33.94) | 51.20 (50.49–52.38) | 49.86 / 17.56 / 29.98 / 2.51 | 5.41 |

The packed build inflated once across the two windows in every run, in
2.04–2.94 ms. The frame that first used it allocated about 349 KB and 245
objects more than the original, using the median process-wide deltas. The
isolated benchmark averaged 349,064 bytes in 237 allocations per decode.
The extra decode buffer became collectible after registration. Both builds
kept one collection copy of the 257,628-byte font. Settled RSS ranges overlapped.

A README counter variant that showed a heart in its first frame saved
135,168 bytes with compression. In five more software cold and warm pairs,
cold startup was 96.2 ms (93.1–101.0) with the original and 101.0 ms
(96.3–104.9) with compression. Warm startup was 100.5 ms (96.2–103.8) and
101.7 ms (99.7–105.3) respectively. Captures of the first frame matched
byte for byte. Keep the original format for Cupertino Icons. In the two-window
app, compression saved 0.46% of the executable and increased median late
frame time by 16%, adding 3.1–9.5 ms in the five pairs.

### Linked code and metadata (step 92.6)

These are Linux amd64 release builds from Go 1.27.4 with `CGO_ENABLED=0`
and `-buildvcs=false`. Build each program with `-ldflags="-s -w"` for the
file size, `-ldflags=-w` for `go tool nm -size -sort size`, and
`-ldflags=-dumpdep` in a separate build for the linker graph. Use
`go list -deps -f '{{.ImportPath}} {{.Imports}}'` for the package edges and
`readelf -SW` for the stripped sections. The before revision is `e3666096`.

| App | Before | HTTP on first use | With media callback changes | Total saved |
|---|---:|---:|---:|---:|
| README counter | 29,544,711 | 29,417,735 | 29,380,871 | 163,840 |
| Counter example | 29,774,087 | 29,651,207 | 29,610,247 | 163,840 |
| Gallery | 41,869,575 | 41,738,503 | 41,705,735 | 163,840 |
| README counter with `glutter_no_material_icons` | 27,894,023 | 27,771,143 | 27,730,183 | 163,840 |

The omission tag had already saved 1,650,688 bytes in the README app.
Step 92.5 retained the original font files. The savings above come from
code and linker data. Bytes in the final stripped executables are divided
below. Other includes the remaining data, section alignment and ELF
headers. The 32 MiB DRBG buffer reported by `nm` is zero-initialized memory
in `.noptrbss` and has no file bytes.

| App | Code | Go function tables | Go types | Embedded fonts | Other |
|---|---:|---:|---:|---:|---:|
| README counter | 10,201,809 | 9,237,487 | 3,368,872 | 3,997,992 | 2,574,711 |
| Counter example | 10,288,593 | 9,348,406 | 3,401,664 | 3,997,992 | 2,573,592 |
| Gallery | 14,910,033 | 14,578,783 | 5,450,464 | 3,997,992 | 2,768,463 |
| README counter with `glutter_no_material_icons` | 10,201,649 | 9,237,375 | 3,368,592 | 2,352,808 | 2,569,759 |

In the counter, `widgets.NewWidgetsBinding` reached `painting.platformHTTPClient`
through `painting.NewPaintingBinding`. The interface lookup kept the engine's
HTTP method and extra code and type information, including `net/http.(*Cookie).String`.
Resolving the default client through `PaintingBinding.HTTPClient()` lets the
linker drop that path when no caller uses the client. The package imports
still include the native HTTP dependencies and their Go initializers. An app
that requests a network image or SVG can still use the same platform client.

The GStreamer and PulseAudio package initializers created function values
that held references to their callbacks. The graph showed them reachable from
`go:main.inittasks`, including `gst.onSourceSetup` for video URL headers and
`pulse.onStreamRequest` for audio samples. The runtime callbacks are set up
once when the feature needs them. In the example counter the two changes
together removed 72,448 bytes of code, 52,643 bytes of Go function tables
and 33,872 bytes of Go types. The largest code groups still belong to the
Material and widget trees, the runtime, rendering and OpenType layout. The
Material palette and Wayland protocol declarations are used by the normal
framework and display paths.

A native app rendered a PNG and an SVG served on loopback with the default
client. The server recorded one request per asset and the captured frame
contained both expected colors. The GStreamer asset and URL tests exercised
the video callbacks, as did playback under Vulkan and GLES on Wayland.
The codec example played MP3, Vorbis and Opus through PulseAudio and ALSA
using a private audio server.

`TestTheProgramStaysSmall` checks that the counter cannot reach the three
optional entry points in the linker graph. It also checks the existing
reflection rule and unstripped size ceiling of 42,308,002 bytes. The
unstripped counter is 40,234,936 bytes and has about 2.07 MB of headroom.
The existing raw, gzip and Brotli WebAssembly budgets still apply.

Run the web size check without competing builds. The five-minute limit
for each Brotli process starts after the build and gzip measurement. The
Go race detector slows the gzip stage, so the whole test can take longer
than five minutes. On this machine, `brotli -q 11 -c` took 170.0 seconds
for the 61,384,017-byte gallery on a quiet system. Two copies sharing a
physical core took 228.9 and 229.3 seconds each. All three outputs were
identical at 7,273,968 bytes, below the 7,450,000-byte limit. Under heavier
load one run received only 230 seconds of CPU in 296 seconds of wall time
and hit the deadline. To repeat that check in isolation, run
`go test -p 1 -race -timeout 30m ./examples -run '^TestTheWebProgramsStaySmall$/^gallery$' -count=1 -v`.

### Combined Linux results (step 92.7)

**Default builds saved 152–164 KiB per executable.** With automatic
renderer selection, all eight median launch times for each cache condition
stayed within 6% of baseline. Settled RSS moved by at most 1.3 MiB. The
counter still exceeded the §15 targets of 150 ms to first presentation and
60 MB resident memory on this machine.

**Named Vulkan on Xwayland showed the clearest startup gain.** For the
animated bar, warm launch fell from 441.2 to 378.5 ms. Median window
creation fell from 91 to 1 ms. The last warm process peaked 20.7 MiB
lower and settled 53.8 MiB lower, including 44.8 MiB less file-backed
memory. Automatic selection still prepares an EGL visual for fallback.
The earlier [discovery experiment](#vulkan-discovery-step-923) measured
a much larger Wayland gain without a device preference. The two runs
started from different loader costs. No driver filter is part of Glutter.

The comparison used `b38f96dd` and `1460e5c6` on the same Ryzen 9 6900HX
with Go 1.27.4 and Mesa 26.2.8. Both versions ran with the normal driver
list, the same Radeon 680M selected for Vulkan and scale 1. X11 denotes
accelerated Xwayland. Wayland ran directly on headless Sway. Every timed
`auto` launch used Vulkan. The `empty` scene is the 1280×800 animated bar.

#### First presentation

Times are milliseconds from launching the executable to receiving its first
presentation log. Each cell gives the median and range of five launches.
Cold starts have empty application and Mesa shader caches. Warm starts
reuse the paired cold launch's caches. System font and OS page caches
remain available. The final six rows use a named renderer for the bar.

| Backend | Renderer/app | Cold before | Cold after | Warm before | Warm after |
|---|---|---:|---:|---:|---:|
| wayland | auto/readme | 970.0 (937.2–980.4) | 926.3 (890.3–1005.3) | 481.3 (449.7–499.6) | 472.8 (460.0–510.1) |
| wayland | auto/counter | 1315.2 (1278.2–1334.0) | 1297.1 (1286.4–1351.3) | 511.1 (458.8–512.7) | 493.2 (476.6–531.1) |
| wayland | auto/gallery | 1037.1 (1021.2–1090.3) | 1054.6 (1018.3–1105.0) | 589.6 (570.9–599.2) | 583.4 (563.2–628.3) |
| wayland | auto/empty | 664.8 (651.5–679.7) | 668.2 (658.5–689.7) | 402.6 (395.2–424.0) | 382.2 (352.6–392.1) |
| x11 | auto/readme | 696.6 (654.0–743.0) | 693.9 (611.6–731.8) | 366.8 (346.8–376.7) | 371.5 (332.0–380.8) |
| x11 | auto/counter | 913.9 (806.7–1059.7) | 961.4 (804.9–1071.3) | 393.1 (350.4–420.3) | 407.4 (339.7–420.6) |
| x11 | auto/gallery | 837.8 (820.2–862.9) | 816.5 (751.2–853.2) | 488.2 (463.2–521.1) | 480.3 (436.1–493.9) |
| x11 | auto/empty | 465.7 (451.5–506.3) | 466.9 (460.9–526.5) | 295.2 (289.8–299.4) | 292.7 (284.4–393.5) |
| wayland | vulkan/empty | 675.7 (661.4–697.7) | 648.2 (631.0–718.4) | 384.0 (374.9–448.3) | 409.0 (386.1–435.3) |
| wayland | gles/empty | 1179.3 (1029.0–1256.6) | 1126.6 (1110.0–1240.9) | 206.4 (183.9–231.2) | 203.4 (186.5–214.3) |
| wayland | soft/empty | 66.8 (63.8–132.8) | 65.3 (60.3–78.2) | 67.3 (57.5–86.6) | 69.1 (64.2–87.8) |
| x11 | vulkan/empty | 730.4 (724.0–767.6) | 658.1 (636.4–674.1) | 441.2 (416.2–487.7) | 378.5 (359.3–386.8) |
| x11 | gles/empty | 1179.9 (1033.0–1259.9) | 1202.6 (1088.2–1250.6) | 298.1 (252.7–355.6) | 270.7 (244.7–312.0) |
| x11 | soft/empty | 132.8 (124.6–158.4) | 123.7 (114.6–141.0) | 110.7 (99.5–137.0) | 123.2 (104.2–128.6) |

**Run variation.** The tables use the complete run after the test suites
finished. Other work on the host continued. An earlier pass during builds
showed a 28% longer warm Xwayland gallery launch (465.2 to 594.0 ms).
Median device setup and first build each took about 50 ms longer. In
the repeat those stages took 230.0 and 103.9 ms before, 229.0 and 96.8 ms
after. The higher settled RSS seen in that first pass for the Xwayland
README and gallery also disappeared. The earlier cold Wayland bar median
rose from 588.5 to 689.7 ms. The repeat differed by 3.4 ms.

On Xwayland the software bar's warm median rose 11.4%, from 110.7 to
123.2 ms. The ranges overlapped. Both builds spent a median of 0 ms on
window creation, while first raster rose from 27.2 to 32.3 ms. In 12
additional pairs per build the warm medians were 67.6 and 67.7 ms, and
first raster took 14.65 and 14.15 ms. The slowdown did not repeat.

#### Memory

All figures are MiB. Read each cell as **peak RSS / settled RSS / anonymous /
file-backed / shared / first-frame Go heap**. Peak is the high-water mark
of the last warm process. The next four figures come from one sample ten
seconds after presentation, or at the end of the bar's ten-second run after
two seconds of warm-up. The heap figure comes from the earlier first-frame
log, which truncates the heap size to whole MiB. A change from 1 to 2
can mean crossing the 2 MiB boundary. RSS already includes resident heap
pages.

| Backend | Renderer/app | Before | After |
|---|---|---:|---:|
| wayland | auto/readme | 141.1 / 102.6 / 33.7 / 68.9 / 0.0 / 2 | 140.5 / 102.4 / 33.8 / 68.6 / 0.0 / 2 |
| wayland | auto/counter | 142.0 / 82.5 / 19.8 / 62.7 / 0.0 / 4 | 141.4 / 81.2 / 18.9 / 62.3 / 0.0 / 4 |
| wayland | auto/gallery | 153.2 / 123.1 / 46.0 / 77.2 / 0.0 / 13 | 153.1 / 123.3 / 46.1 / 77.1 / 0.0 / 13 |
| wayland | auto/empty | 136.3 / 75.9 / 16.6 / 59.3 / 0.0 / 2 | 136.4 / 75.6 / 16.4 / 59.2 / 0.0 / 1 |
| x11 | auto/readme | 162.1 / 135.1 / 26.5 / 108.6 / 0.0 / 3 | 162.7 / 135.2 / 26.7 / 108.4 / 0.0 / 3 |
| x11 | auto/counter | 163.9 / 137.6 / 28.6 / 109.0 / 0.0 / 5 | 163.5 / 137.5 / 28.8 / 108.7 / 0.0 / 5 |
| x11 | auto/gallery | 176.9 / 154.5 / 37.5 / 116.9 / 0.0 / 11 | 175.5 / 154.0 / 37.5 / 116.4 / 0.0 / 10 |
| x11 | auto/empty | 156.8 / 131.3 / 25.8 / 105.5 / 0.0 / 2 | 157.9 / 131.1 / 25.7 / 105.4 / 0.0 / 1 |
| wayland | vulkan/empty | 135.2 / 75.7 / 16.6 / 59.1 / 0.0 / 1 | 135.9 / 75.8 / 16.5 / 59.3 / 0.0 / 1 |
| wayland | gles/empty | 160.5 / 156.8 / 46.5 / 110.3 / 0.0 / 1 | 159.8 / 155.2 / 45.8 / 109.4 / 0.0 / 2 |
| wayland | soft/empty | 48.3 / 48.3 / 16.0 / 24.5 / 7.8 / 5 | 48.4 / 48.4 / 15.9 / 24.7 / 7.8 / 5 |
| x11 | vulkan/empty | 157.3 / 132.1 / 26.4 / 105.7 / 0.0 / 2 | 136.6 / 78.3 / 17.4 / 60.9 / 0.0 / 2 |
| x11 | gles/empty | 161.6 / 158.6 / 46.9 / 111.7 / 0.0 / 2 | 162.8 / 159.5 / 48.3 / 111.2 / 0.0 / 2 |
| x11 | soft/empty | 50.9 / 50.9 / 16.7 / 26.3 / 7.8 / 5 | 51.2 / 51.2 / 16.9 / 26.5 / 7.8 / 5 |

#### Frame pacing and idle CPU

The animated bar reports **frames per second / median / p99 / longest**
for one ten-second warm sample per build. Intervals are in milliseconds.

| Backend | Renderer/app | Before | After |
|---|---|---:|---:|
| wayland | auto/empty | 60.4 / 16.42 / 20.07 / 23.49 | 60.4 / 16.40 / 19.89 / 20.70 |
| x11 | auto/empty | 59.7 / 16.75 / 17.03 / 17.28 | 59.2 / 16.76 / 19.65 / 20.56 |
| wayland | vulkan/empty | 60.3 / 16.44 / 19.99 / 21.18 | 60.3 / 16.41 / 20.19 / 22.62 |
| wayland | gles/empty | 60.8 / 16.32 / 19.99 / 21.02 | 60.8 / 16.33 / 19.95 / 21.58 |
| wayland | soft/empty | 62.3 / 16.05 / 19.05 / 20.10 | 62.3 / 16.05 / 18.47 / 20.04 |
| x11 | vulkan/empty | 59.1 / 16.79 / 19.97 / 23.05 | 59.0 / 16.76 / 19.63 / 35.21 |
| x11 | gles/empty | 58.7 / 16.82 / 21.00 / 23.66 | 58.7 / 16.79 / 21.99 / 24.50 |
| x11 | soft/empty | 58.2 / 16.86 / 21.18 / 23.63 | 58.6 / 16.80 / 19.80 / 22.38 |

On Xwayland the automatic renderer's p99 rose 15% and its longest frame
rose 19%. Named Vulkan's longest frame rose 53% even though its p99
fell slightly. We repeated each case four times per build, alternating
the order. With automatic selection the median of the four p99 values
went from 17.06 to 17.05 ms and the median of the maxima from 17.30 to
17.21 ms. For named Vulkan those figures went from 17.10 to 17.06 ms and
18.02 to 17.43 ms. The repeats averaged 59.7 fps to one decimal place
in all four groups. The longer intervals in the table were intermittent.

Both versions used 0.00% CPU and logged no frames during the counter's
ten idle seconds, with and without focus on both backends. On the gallery
data page, the animated indicators ran at 60.0 fps on Xwayland in both
builds (CPU 15.5% to 15.3% of one core). On Wayland they ran at 61.8
and 62.0 fps (CPU 15.0% to 14.7%). Neither ten-second gallery sample
reported a frame over 16.7 ms.

#### Executable sizes

The four release apps use the same pinned fonts as before. Each includes
3,997,992 bytes of font data. The [linker breakdown](#linked-code-and-metadata-step-926)
isolates the effect of lazy service initialization. The totals below include
all the other changes in M92 too.

| Linux amd64 executable | Baseline bytes | Final bytes | Saved bytes |
|---|---:|---:|---:|
| README counter | 29,536,519 | 29,380,871 | 155,648 |
| Counter example | 29,774,087 | 29,610,247 | 163,840 |
| Gallery | 41,865,479 | 41,705,735 | 159,744 |
| Animated bar | 25,878,791 | 25,710,855 | 167,936 |

The bar now contains 8,687,121 bytes of code, 7,690,899 of Go function
tables, 2,803,312 of Go types and 2,531,531 of other data in addition to
the fonts. Compare file sizes at the same checkout path. The baseline
column uses the original [92.1 measurements](#executable-sizes-at-the-baseline-revision).
A second copy of the baseline built in a deeper worktree for the timing
runs was 32–48 KiB larger. Go records source paths even in a stripped
executable.

**Optional build.** The README counter with `-tags glutter_no_material_icons`
weighed 27,730,183 bytes. That saves another 1,650,688 bytes over the new
default, or 1,806,336 bytes in total. The example counter and gallery need
icons. Keep the default for those programs. [Subsetting](#native-material-icons-packaging-step-924)
missed glyphs outside the supplied set, and [lossless compression](#lossless-font-compression-step-925)
increased startup or first-use latency. Neither experiment changed the
bundled files.

#### Reproduce the comparison

Use the [baseline commands](#linux-startup-resident-memory-and-executable-size)
on a scale-1 display. For the original app sources with the measurement
script already present, use `step-92.1`. Its only changes from `b38f96dd`
were scripts and documentation. Use `step-92.7` for the final run. Keep
the checkout path, Go toolchain, display, GPU and driver list fixed.
On this dual-GPU laptop the shell settings were

```sh
export GOMAXPROCS=8
export GLUTTER_VULKAN_DEVICE='Radeon 680M'
export WLR_RENDERER=gles2
```

For each backend run the default command first, then repeat with
`--app empty --renderer vulkan gles soft` and a separate report path.
For an interleaved comparison, keep the four stripped programs from
each revision in separate directories. Extract the first Go block of the
README quick start as `counter.go`. Build it and the three package paths
with `CGO_ENABLED=0 GOFLAGS='' GOWORK=off go build -ldflags="-s -w"`.
Check `go version -m` on each example counter before running. The timing
run alternated the order of the two revisions on each pair. The runner's
`run_pair` uses a new cache directory per pair and the same one for the
second launch. The last warm launch supplies the settled sample.

<details>
<summary>Run the two revisions in alternating order</summary>

The CLI cleans up its own builds. Put the separately built executables
in `before/` and `after/`, named `readme`, `counter`, `gallery` and `empty`
(from `./benchmarks/ui/glutter`). Run the following from the final
checkout on each display. Replace `wayland` with `x11` for Xwayland.
The output is one JSON file per backend.

```sh
timeout -k 15s 20m python3 - wayland <<'PY'
import json, os, runpy, signal, sys, tempfile
from pathlib import Path

perf = runpy.run_path("scripts/perf-linux.py")
signal.signal(signal.SIGTERM, perf["terminate"])
backend = sys.argv[1]
cases = [("auto", app) for app in perf["APPS"]]
cases += [(mode, "empty") for mode in ("vulkan", "gles", "soft")]
results = {}
with tempfile.TemporaryDirectory(dir=".") as scratch:
    work = Path(scratch).resolve()
    for folder in ("fonts", "fontconfig"):
        (work / folder).mkdir()
    env = perf["app_environment"](os.environ, work, backend)
    for mode, app in cases:
        env["GLUTTER_RENDERER"] = mode
        rows = results[f"{mode}/{app}"] = {"before": [], "after": []}
        for i in range(5):
            settle = (15 if app == "empty" else 10) if i == 4 else 0.25
            for version in (reversed(rows) if i % 2 else rows):
                cache = work / f"{mode}-{app}-{i}-{version}"
                exe = Path(version).resolve() / app
                pair = perf["run_pair"](exe, app, env, cache, 15, settle)
                rows[version].append(pair)
                perf["same_device"](rows["before"][0][0], pair[0])
Path(f"{backend}.json").write_text(json.dumps(results, indent=2))
PY
```

</details>

Measure the idle counter and the animated gallery separately with
`scripts/perf.sh`. With the stripped executables named `counter` and
`gallery` in `$bin`, run this inside the same display session, once for
each revision and backend.

```sh
GLUTTER_BACKEND=wayland GLUTTER_RENDERER=auto PERF_BIN="$bin" \
    PERF_RUNS=1 PERF_SECONDS=10 PERF_TAGS='' \
    timeout -k 10s 3m scripts/perf.sh --inner
```

#### Compatibility checks

The README, counter with its add icon, gallery and multiwindow captures
matched the baseline byte for byte on both backends. The tagged README
matched its default build. For the fallback checks, run the counter with
`GLUTTER_RENDERER=auto` and `VK_DRIVER_FILES=/nonexistent/icd.json` in
the child process. The renderer log selected accelerated GLES. Adding
`GLUTTER_EGL_LIBRARY=/nonexistent/libEGL.so.1` selected MIT-SHM on X11
and shared memory on Wayland. Both fallback captures matched the
corresponding baseline. For the multiwindow check use a debug build of
`examples/multiwindow` with `GLUTTER_DEV_OPEN=window,dialog`. Capture
the Wayland output with `grim` after moving the two windows apart.

The pattern `ExampleDrawsItsFirstFrame` selects the counter, Cupertino
and gallery launch suites with these subtest filters. The browser test
covers Chromium and Firefox. The Android test covers API 26 and 37.

```sh
apps='^(counter|cupertino|gallery)$'
timeout -k 15s 35m go test -p 1 -timeout 30m -tags 'glutter_browser debug_mode' \
    -run "ExampleDrawsItsFirstFrame/$apps" ./examples
timeout -k 15s 35m go test -p 1 -timeout 30m -tags 'glutter_android debug_mode' \
    -run "ExampleDrawsItsFirstFrame/.*/$apps" ./internal/androidtest
(ulimit -c 1
 timeout -k 15s 35m go test -p 1 -timeout 30m -tags 'glutter_wine debug_mode' \
     -run "ExampleDrawsItsFirstFrame/$apps" ./examples)
```

#### Mac handoff for 93.1

Use `b38f96dd` and `step-92.7` with the same Go version, checkout path,
architecture and release flags. Measure the README app, counter, gallery
and animated bar. Record the executable and bundle sizes separately. Run
`scripts/perf-macos.sh -m -t counter,gallery -n 5 -S 10s` for the counter and gallery. Label
Metal, software, iOS Simulator and device results separately. Record the
first presentation, settled RSS and the first frame that displays a late
icon. Repeat the README case with `-tags glutter_no_material_icons`.

| Shared files | Test pattern for each applicable platform | Expected result |
|---|---|---|
| `material/fonts/{fonts,icons_default,icons_omitted}.go`, `material/icons*_test.go`, `docs/consumer_test.go` | `IconsRenderFrom\|AnotherModuleBuildsWithGlutter` | The default app draws the same plus from its name and a runtime code point offline. The tagged README app omits the OTF. A tagged app can still load it explicitly. |
| `internal/text/fonts_test.go`, `material/fonts/fonts_test.go`, unchanged Cupertino font loader | `BundledFonts\|LastResortIsTheFirstBundledFont\|IconDrawsAGlyphOfTheFont\|TheFontIsLinkedOnlyWhenAnIconIsUsed` | Roboto fallback and text metrics match. A late Cupertino icon renders on first use. Check both windows on macOS. |
| `painting/{binding,image_provider}.go` and `painting/http_test.go` | `HTTPClient\|NetworkImage` | No early lookup, one default lookup on demand, custom client preserved. Check a network image and SVG served from loopback. |
| `internal/engine/engine.go` | `ExampleDrawsItsFirstFrame\|CounterDrawsItsFirstFrame\|NewWindowsHaveTheirOwnCounters` | Compare the counter and gallery to their baseline frames. Open a second macOS window and check independent input and close. |

Run the shared Go tests in their packages. Use the same case names for
the native display and Simulator coverage added in 93.1. The X11 visual
choice, Linux audio and video callbacks and Linux/Android Vulkan loader
changes need no Apple equivalents. The web still packages the full fonts
separately. No font subset or compressed font format shipped.

## Apple native size, font, and startup checks (step 93.1)

Compared `b38f96dd` with `step-92.7` on an Apple M6 Mac using macOS 27.2,
Xcode 27.3, Go 1.27.4 and the iOS 27.2 iPhone Simulator. Both revisions
used the same build path and arm64 release flags. The README source
came from the baseline for both revisions. The animated bar was the
`empty` scene of `benchmarks/ui/glutter`. Simulator memory is host
process RSS. See the [physical-device check](MANUAL-CHECKS.md#931-native-size-and-font-checks-on-apple-devices).

### Signed release sizes in bytes

Bundle size sums the logical sizes of the files, including signing
data and app resources. The two README omission rows apply the same
build tag to both revisions. The baseline predates the tag.

| Platform | App | Baseline executable | M92 executable | Baseline bundle | M92 bundle |
|---|---|---:|---:|---:|---:|
| macOS | README | 26,305,344 | 26,185,152 | 26,422,113 | 26,301,921 |
| macOS | Counter | 26,526,320 | 26,389,664 | 26,643,090 | 26,506,434 |
| macOS | Gallery | 37,928,192 | 37,791,664 | 38,044,962 | 37,908,434 |
| macOS | Animated bar | 22,908,144 | 22,754,752 | 23,024,910 | 22,871,518 |
| macOS | README with icon omission tag | 26,305,344 | 24,543,488 | 26,422,118 | 24,660,262 |
| iOS Simulator | README | 25,461,392 | 25,346,272 | 25,485,694 | 25,370,574 |
| iOS Simulator | Counter | 25,675,392 | 25,560,256 | 25,699,695 | 25,584,559 |
| iOS Simulator | Gallery | 36,815,984 | 36,668,016 | 36,840,287 | 36,692,319 |
| iOS Simulator | Animated bar | 22,138,064 | 22,006,512 | 22,162,363 | 22,030,811 |
| iOS Simulator | README with icon omission tag | 25,461,392 | 23,704,464 | 25,485,699 | 23,728,771 |

The ordinary executables dropped by 112–150 KiB. Compared with the full
M92 README build, `glutter_no_material_icons` removed about 1.57 MiB from
the executable on each platform. The full README executables contained
both font files. The reduced M92 executables contained Roboto and omitted
the complete Material Icons OTF.

### First presentation and settled RSS

`scripts/perf-macos.sh -m -t counter,gallery -n 5 -S 10s -r metal`
produced the five-launch macOS results below. Wall time runs from launch
to the first presentation log. The subsequent-launch column is the
median of four launches. Metal can use a shared system shader cache
across those launches and both revisions.

| macOS Metal app | First launch wall, baseline → M92 (ms) | Subsequent-launch median, baseline → M92 (ms) | Settled RSS, baseline → M92 (MiB) |
|---|---:|---:|---:|
| Counter | 633.0 → 545.7 | 231.0 → 164.2 | 92.1 → 133.0 |
| Gallery | 621.8 → 611.5 | 191.4 → 201.3 | 148.2 → 144.0 |

The counter’s RSS varied across runs. Its separate single-launch samples
after ten seconds were 132.0 MiB at baseline and 131.7 MiB at M92.
The results give different estimates of settled RSS, so the counter comparison is inconclusive.

| macOS Metal app | Engine start to first presentation, baseline → M92 (ms) | RSS ten seconds later, baseline → M92 (MiB) |
|---|---:|---:|
| README | 359 → 230 | 131.3 → 131.8 |
| Animated bar | 306 → 201 | 115.4 → 115.1 |
| README with icon omission tag | 359 → 235 | 131.6 → 130.7 |

| Software renderer | Engine start to first presentation, baseline → M92 (ms) | RSS ten seconds later, baseline → M92 (MiB) |
|---|---:|---:|
| macOS README | 104 → 98 | 128.7 → 129.5 |
| macOS Counter | 105 → 106 | 126.6 → 127.9 |
| iOS Simulator README | 100 → 100 | 240.6 → 240.7 |
| iOS Simulator Counter | 125 → 127 | 237.7 → 238.4 |

The first Simulator revision initially ran before the system renderer was
warm. For the Metal comparison below, each revision and app had one priming
launch after installation. The measurements alternated the revision order
between apps and sampled RSS ten seconds after first presentation. These
are single observations per cell.

| iOS Simulator Metal app | Launch to first log, baseline → M92 (ms) | Engine start to first presentation, baseline → M92 (ms) | Settled RSS, baseline → M92 (MiB) |
|---|---:|---:|---:|
| README | 386.6 → 365.1 | 101 → 106 | 185.4 → 188.1 |
| Counter | 586.2 → 596.0 | 123 → 144 | 182.5 → 163.9 |
| Gallery | 347.4 → 443.4 | 111 → 125 | 214.0 → 213.7 |
| Animated bar | 326.2 → 358.5 | 85 → 87 | 173.2 → 173.3 |
| README with icon omission tag | 367.5 → 359.2 | 100 → 104 | 185.2 → 184.7 |

### Font and frame checks

The counter and gallery Metal captures matched byte for byte within each
platform. The native font fixture verified the named and runtime Material
plus glyphs in the full bundle, their absence in the reduced bundle, and
their restoration when the app explicitly loaded the font. The fixtures
also verified Roboto fallback, a late Cupertino heart, and both PNG and
SVG requests to a loopback server. The text sample's Roboto fallback
metrics were 186.123 × 23.000 logical pixels at both revisions on both
platforms. The macOS second window produced a matching Roboto result and
a Cupertino heart in its software-rendered repaint boundary. A separate
AppKit test checked pointer delivery and closing the second window.

The late-icon probe first confirmed that Cupertino Icons was unregistered.
It measured from the request for the heart to the completion of its first
raster and then checked the pixels in a Metal capture. The delay was
12.0 → 11.6 ms on macOS and 54.2 → 75.4 ms in the Simulator. Each number
is one sample that includes frame scheduling. The Simulator used its
headless timer fallback, so these figures do not establish a raster cost
regression or a physical-device latency.

X11 visual selection, Linux audio and video callbacks, and Linux/Android
Vulkan loader changes had no Apple test cases. The web packaging test
still emitted both complete fonts in ordinary and `glutter_no_material_icons`
builds.
