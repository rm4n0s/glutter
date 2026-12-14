# Glutter benchmarks

[Linux](#linux) · [Web](#web) · [3D](#3d-in-the-browser) · [Wine and Android](#wine-and-android) · [History](#earlier-measurements) · [Run the benchmarks](#run-the-benchmarks)

These comparisons measure specific releases on one machine. Compare results
**within the same session**. GPU choice, power mode, and frame limits vary
between sessions. See [Performance](PERFORMANCE.md) for profiling and release history.

| Workload | What the runs showed |
|---|---|
| Desktop UI | Glutter 1.21 reached its first frame in **46–78 ms**, ahead of the other toolkits in this Linux run. iced and egui used less CPU when all 480 labels changed. |
| Web UI | Redrawing only the changed area raised WebGPU throughput from **136 to 721 FPS** for a moving bar in 1.27. Replacing all the text stayed near 48 FPS. |
| 3D | Glutter 1.21 led on 10,000 distinct meshes. On WebGPU, three.js led on a single large mesh and on 10,000 static copies of one mesh. |

## Linux

**CPU time per frame in milliseconds · lower is better**

Each app drew the same content in a 1280 × 800 window on headless Wayland
with a Radeon 680M. The target was 60 FPS. Parentheses show the actual rate
when an app fell short. A dash means the scene was unavailable.

| Toolkit | Changing text | Scrolling list | Moving bar | Isolated bar |
|---|---:|---:|---:|---:|
| Glutter 1.20 | 12.6–12.9 | 1.6–1.8 | 2.7–2.9 | 1.4–1.6 |
| **Glutter 1.21** | 11.0–11.4 | 1.6–1.8 | 1.8–1.9 | 1.4–1.6 |
| Flutter 3.50.2 | 44.1–45.6 (24 FPS) | 3.4–3.7 | 18.1 | 13.5–13.8 |
| egui 0.38 | 7.4–7.5 | 1.2–1.3 | 3.5–3.6 | — |
| iced 0.14 | 6.5–6.7 | 1.4–1.5 | 3.0–3.4 | — |
| gpui 0.2.2 | 80.8–80.9 (12 FPS) | 2.1 | 53.2 (19 FPS) | — |
| GTK 4.24 | 14.4–14.8 | 1.1–1.2 | 0.6 | — |

| Scene | Work per frame |
|---|---|
| Changing text · `cells` | Update all 480 labels in a 40 × 12 grid. |
| Scrolling list · `scroll` | Scroll a 10,000-row list by 7 logical pixels. |
| Moving bar · `static` | Resize one bar above 2,000 unchanged labels. |
| Isolated bar · `staticrb` | Wrap the same bar in a `RepaintBoundary` so it can repaint independently. |

Glutter used less CPU per frame than Flutter in all four scenes. For the
moving bar, Flutter’s raster thread and GL driver redrew the labels. GTK handled that small update in 0.6 ms. Changing every
label made text layout and garbage collection more expensive for Glutter.

### Startup and memory

**Time to first frame and process memory · lower is better**

| Toolkit | First frame (ms) | Resident (MB) | Anonymous (MB) | Files + shared (MB) |
|---|---:|---:|---:|---:|
| Glutter 1.20 | 39–81 | 86–109 | 21.8–45.0 | 64.1–64.9 |
| **Glutter 1.21** | 46–78 | 79–101 | 19.2–41.4 | 59.3–59.9 |
| Flutter 3.50.2 | 229–283 | 136–182 | 40.4–88.1 | 93.1–95.9 |
| egui 0.38 | 129–208 | 86–91 | 17.5–21.3 | 68.9–69.3 |
| iced 0.14 | 217–279 | 76–82 | 13.0–18.7 | 62.5–63.1 |
| gpui 0.2.2 | 147–229 | 57–90 | 8.1–40.5 | 48.7–49.1 |
| GTK 4.24 | 238–349 | 86–93 | 16.0–22.6 | 69.6–70.9 |

These ranges cover all four scenes and both passes. Resident memory includes
mapped files and shared pages, which can vary across builds of the same code.
Use **anonymous memory** to compare allocations such as heaps, stacks, and
driver buffers. With 2,000 labels, Glutter used about twice the anonymous
memory of egui or GTK.

<details>
<summary>Test setup, toolkit versions, and limits of the comparison</summary>

On December 7, 2026, the apps ran one at a time in two passes. Each pass
reports the median of three four-second runs after a two-second warm-up.
The ranges span both passes. CPU time sums work across all process threads.
A frame can use more CPU time than the elapsed time between frames.

Glutter used Vulkan. Flutter used its Linux release build with Impeller on
OpenGL ES. The egui app used eframe 0.38. The apps implement the same scenes
in each toolkit. Different implementations could change the results,
especially for gpui, whose timings were unusually high.

The laptop likely ran in low-power mode. Glutter 1.20’s CPU times were
within 15% of its release measurements. A run in another power mode remains
a [manual check](MANUAL-CHECKS.md) for step 72.7.

</details>

<details>
<summary>Frame pacing · median, 99th percentile, and longest interval</summary>

At 60 FPS, frames arrive about **16.7 ms** apart. Each cell gives
**median / p99 / maximum** in milliseconds for the first pass, taking the
median of three runs. Lower p99 and maximum intervals mean fewer long waits.

| Toolkit | Changing text | Scrolling list | Moving bar | Isolated bar |
|---|---:|---:|---:|---:|
| Glutter 1.20 | 16.3 / 21.3 / 21.8 | 16.5 / 17.8 / 18.4 | 16.4 / 17.8 / 18.8 | 16.4 / 17.6 / 18.0 |
| **Glutter 1.21** | 16.3 / 20.8 / 21.8 | 16.5 / 17.9 / 18.1 | 16.5 / 17.5 / 18.0 | 16.5 / 17.5 / 17.7 |
| Flutter 3.50.2 | 42.1 / 46.4 / 46.4 | 16.6 / 18.4 / 19.5 | 16.7 / 22.3 / 22.7 | 16.7 / 20.7 / 22.2 |
| egui 0.38 | 16.4 / 17.1 / 17.2 | 16.6 / 17.4 / 17.6 | 16.4 / 17.2 / 17.4 | — |
| iced 0.14 | 16.5 / 17.7 / 18.0 | 16.6 / 17.6 / 17.7 | 16.6 / 17.7 / 17.9 | — |
| gpui 0.2.2 | 83.2 / 85.0 / 85.0 | 16.5 / 17.2 / 17.4 | 53.8 / 57.3 / 57.3 | — |
| GTK 4.24 | 16.4 / 16.6 / 16.7 | 16.7 / 16.8 / 16.8 | 16.7 / 16.8 / 16.8 | — |

Glutter 1.21’s p99 rose to 20.8 ms when every label changed. Scrolling
and both bar scenes stayed below 18 ms at p99. In the 1.20 release runs,
the changing-text p99 was 24.0–24.2 ms for 1.19 and 21.8 ms for 1.20.

Glutter and Flutter use `FrameTiming` timestamps, GTK uses its frame clock,
and egui, iced, and gpui use frame-building callbacks. These capture
different points in the rendering process.

</details>

<details>
<summary>OpenGL ES on Linux · Glutter 1.20 and 1.21</summary>

The same December 7 session used `GLUTTER_RENDERER=gles` on the Radeon 680M.

| Scene | 1.20 CPU ms/frame | 1.21 CPU ms/frame |
|---|---:|---:|
| Changing text | 20.5 (56 FPS) | 18.6 (59 FPS) |
| Scrolling list | 3.9 | 1.9 |
| Moving bar | 14.5 | 2.3 |
| Isolated bar | 13.1 | 2.0 |

Resident memory fell from 126–156 MB to 119–145 MB. With partial redraw
and reuse of the previous frame during scrolling, OpenGL ES came within
0.6 ms of Vulkan in every scene except changing text.

</details>

## Web

**Uncapped frames per second · higher is better**

Each cell shows **FPS (median / p99 interval in ms)**. Shorter intervals
are better. The browser runs without a frame limit, so these numbers measure
rendering throughput. A display may show far fewer frames.

### Glutter 1.26 and 1.27

Headless Chromium on a **Radeon RX 6800M**, 1280 × 800, December 9, 2026.
Each value is the median of three four-second runs. This session compared
Glutter renderers only.

| Toolkit | Changing text | Scrolling list | Moving bar |
|---|---:|---:|---:|
| 1.26 WebGPU | 48.7 (19.4 / 32.8) | 680 (1.43 / 2.07) | 136 (7.17 / 10.68) |
| **1.27 WebGPU** | 48.3 (19.5 / 35.1) | 926 (1.00 / 1.94) | 721 (1.34 / 2.07) |
| 1.26 WebGL 2 | 48.6 (19.2 / 32.6) | 972 (0.93 / 1.88) | 757 (1.25 / 2.20) |
| 1.27 WebGL 2 | 49.1 (19.0 / 33.0) | 968 (0.94 / 1.98) | 765 (1.27 / 2.07) |

WebGPU now redraws the changed area and reuses the previous frame when
scrolling. Throughput rose **5.3× for the moving bar** and **1.4× for the
list**, bringing WebGPU within 6% of WebGL 2 in both scenes. Changing every
label still requires redrawing most of the window.

See [WebGPU profiling](PERFORMANCE.md#webgpu-and-a-page-of-text-step-834)
and [web startup and download size](PERFORMANCE.md#measured-again-for-127-step-835).

### Glutter and Flutter on the web

Headless Chromium on a **Radeon 680M**, December 7, 2026. This earlier
session used Flutter’s default `flutter build web` renderer. The GPU differs
from the 1.27 session above.

| Toolkit | Changing text | Scrolling list | Moving bar |
|---|---:|---:|---:|
| 1.20 WebGPU | 40 (24 / 37) | 619 (1.6 / 2.3) | 91 (10.7 / 34) |
| 1.21 WebGPU | 48 (19.6 / 33.5) | 678 (1.4 / 2.1) | 139 (7.0 / 10.8) |
| 1.20 WebGL 2 | 26 (37 / 54) | 254 (3.8 / 4.8) | 41 (24.3 / 32) |
| 1.21 WebGL 2 | 28 (33.5 / 47) | 923 (1.0 / 1.8) | 509 (1.9 / 3.0) |
| Flutter 3.50.2 | 18 (56 / 67) | 935 (1.0 / 2.1) | 183 (5.4 / 6.7) |

In 1.21, WebGL 2 scrolled at 923 FPS, close to Flutter’s 935 FPS. It
also rendered the moving bar at 509 FPS, up from 41 FPS in 1.20. WebGPU
led on changing text at 48 FPS.

<details>
<summary>Phone-sized viewports · desktop GPU and Android emulator</summary>

The December 8 comparison used WebGL 2 at **1080 × 2400** and a device
pixel ratio of **2.625**. The first table uses the desktop GPU at phone
resolution. Each cell shows FPS before and after the 1.22 changes.

| Desktop browser | Changing text | Scrolling list | Moving bar |
|---|---:|---:|---:|
| Chromium | 21–39 → 48–52 | 201–203 → 816–919 | 905–907 → 888–956 |
| Firefox | 36 → 46 | 186 → 494–509 | 802–844 → 896–903 |

At this scale a 7-pixel scroll moves 18.375 device pixels. Glutter 1.22
aligns the viewport to whole device pixels so the renderer can reuse the
previous frame. It also caches glyphs and combines draw calls.

The emulator draws pixels on the CPU. These are separate runs of
`benchmarks/ui/androidweb.sh` with the same viewport.

| Emulator browser | Changing text, baseline | List, baseline | Moving bar, baseline | List, 1.22 |
|---|---:|---:|---:|---:|
| Chrome 149 | 0.5 | 0.4 | 9.7 | 5.2–5.5 |
| Firefox 161 | 0.8 | 0.4 | 8.7 | 0.2–0.4 |

Firefox spent 3.5–4.4 ms per frame in WebAssembly. Rendering the emulator’s
pixels dominated the wait. See [Firefox on Android](PERFORMANCE.md#firefox-on-android-measured-again-step-774).

In native OpenGL ES, scrolling at 2.625× fell from 3.42–3.71 to
1.67–1.76 CPU ms/frame. At 1×, compared with 1.21.2, changing text fell
from 16.7–17.8 to 11.0–12.2 ms and the moving bar from 2.04–2.20 to
1.71 ms. Vulkan stayed level.

</details>

## 3D in the browser

**Frames per second · higher is better**

Glutter and three.js 0.187.0 drew identical geometry along the same camera
path in headless Chromium on a Radeon RX 6800M. Each scene used 1920 × 1080
pixels, 4× multisampling, and five frames in flight. Results are medians
of three runs of three seconds on December 7, 2026.

| Scene | API | Glutter 1.20 | Glutter 1.21 | three.js Mesh | three.js optimized |
|---|---|---:|---:|---:|---:|
| 1,002,528 triangles | WebGL 2 | 1,771 | 1,818 | 1,966 | — |
| 1,002,528 triangles | WebGPU | 1,808 | 1,909 | 2,180 | — |
| 10,000 copies of one mesh | WebGL 2 | 4,617 | 4,718 | 73 | 4,069 |
| 10,000 copies of one mesh | WebGPU | 3,743 | 5,065 | 34 | 7,377 |
| 10,000 distinct meshes | WebGL 2 | 5,024 | 5,777 | 31 | 377 |
| 10,000 distinct meshes | WebGPU | 3,871 | 6,024 | 22 | 620 |
| 10,000 moving copies | WebGL 2 | 1,306 | 2,171 | 70 | 2,487 |
| 10,000 moving copies | WebGPU | 1,022 | 1,586 | 16 | 1,544 |

The **Mesh** column uses one three.js `Mesh` per object. **Optimized** uses
`InstancedMesh` for repeated geometry and `BatchedMesh` for distinct meshes.
Glutter uses `viewport3d.Instances` for moving copies.

- **Distinct meshes** gave Glutter its largest lead on both APIs.
- **Moving copies** reached 1,586 FPS on WebGPU, close to three.js’s 1,544.
  On WebGL 2, three.js reached 2,487 FPS against Glutter’s 2,171.
- **Static copies on WebGPU** reached 69% of three.js’s optimized rate,
  below the 80% target. [Profiling](PERFORMANCE.md#3d-beside-threejs-once-more-step-735)
  measured 0.085 versus 0.070 CPU ms/frame and identified two JavaScript-to-Go
  calls per frame as another source of overhead.

<details>
<summary>Earlier 3D results and variation between sessions</summary>

The December 5 runs used the same scenes. The 1.19 moving scene used
`viewport3d.Instances`. With 10,000 separate `Item` values, it matched 1.18.2.

| Scene | API | 1.18.1 | 1.18.2 | 1.19 |
|---|---|---:|---:|---:|
| 1,002,528 triangles | WebGL 2 | 574 | 1,963 | 1,979 |
| 1,002,528 triangles | WebGPU | 1,977 | 1,918 | 1,939 |
| 10,000 copies of one mesh | WebGL 2 | 277 | 4,946 | 4,983 |
| 10,000 copies of one mesh | WebGPU | 354 | 3,944 | 3,847 |
| 10,000 distinct meshes | WebGL 2 | 10 | 5,236 | 5,313 |
| 10,000 distinct meshes | WebGPU | 32 | 3,993 | 4,035 |
| 10,000 moving copies | WebGL 2 | 64 | 453 | 1,313 |
| 10,000 moving copies | WebGPU | 66 | 404 | 1,045 |

A repeat run produced 2–15% lower FPS for both Glutter 1.19 and three.js.
Their relative performance stayed similar. On December 6, 1.20 was within
1% of 1.19 in all scenes. That build used its own benchmark driver because
it predates `webtool.BuildOptions.Symbols`.

| Scene | 1.20 WebGL 2, Dec 6 | 1.20 WebGPU, Dec 6 | 1.21 vs 1.20 WebGL 2, Dec 7 | 1.21 vs 1.20 WebGPU, Dec 7 |
|---|---:|---:|---:|---:|
| Large mesh | 1,899 | 1,848 | 1.03× | 1.06× |
| Shared mesh | 4,844 | 3,864 | 1.02× | 1.35× |
| Distinct meshes | 5,246 | 3,950 | 1.15× | 1.56× |
| Moving copies | 1,312 | 1,043 | 1.66× | 1.55× |

The ratios compare builds from the December 7 session only. In a separate
step 73.5 run, moving copies reached 2,208 FPS on WebGL 2 and 1,589 on
WebGPU. Static copies reached 5,104 FPS on WebGPU.

</details>

## Wine and Android

These December 7 runs track regressions under **software rendering**.
They cannot predict performance on a Windows PC or a physical phone.

### Windows under Wine

Direct3D 12 ran through vkd3d and lavapipe on a headless Xvfb display
targeting 60 FPS. Both builds sustained about 57 FPS. Each cell shows
**FPS (median / p99 interval in ms)**, taking the median of three runs.

| Scene | Glutter 1.20 | Glutter 1.21 |
|---|---:|---:|
| Changing text | 57.3 (16.3 / 23.0) | 57.1 (16.3 / 21.6) |
| Scrolling list | 57.5 (16.9 / 18.3) | 57.3 (16.9 / 18.6) |
| Moving bar | 57.8 (16.6 / 18.3) | 57.3 (16.7 / 17.7) |

### Android emulator

Android 17 ran on x86_64 at 1080 × 2400 with SwiftShader and ANGLE.
Values are medians of two runs. Vulkan cells show **FPS (CPU ms/frame)**,
OpenGL ES (GLES) cells show **FPS**, and memory is for Vulkan only.

| Scene | 1.20 Vulkan | 1.21 Vulkan | 1.20 GLES | 1.21 GLES | Vulkan memory, 1.20 → 1.21 |
|---|---:|---:|---:|---:|---:|
| Changing text | 1.4 (433) | 1.4 (468) | 0.4 | 0.4 | 202–204 → 201 MB |
| Scrolling list | 1.6 (409) | 1.6 (407) | 0.3 | 0.3 | 196 → 192–193 MB |
| Moving bar | 23.2 (25.0) | 36.8 (13.3) | 0.4 | 6.7 | 221 → 214–215 MB |

Throughput for the moving bar rose from 23.2 to 36.8 FPS on Vulkan and from 0.4 to 6.7 FPS
on OpenGL ES. Changing text and scrolling stayed slow. Throughput could vary
threefold within a run as the CPU rendered 2.6 million pixels per frame.

<details>
<summary>Android startup · slow frames during the first five seconds</summary>

Step 73.7 measured the moving bar with Vulkan from the first frame
(`GLUTTER_BENCH_WARMUP=0`). FPS covers all five seconds. The slow-frame
measurements exclude the first two frames, which took about two seconds
and one second respectively. Creating three pipelines in SwiftShader
accounted for 1.5 seconds of the first frame. Ranges cover three runs.

| Step | FPS | Frames > 90 ms | Longest | Median |
|---|---:|---:|---:|---:|
| 72.3 | 7.8–9.6 | 0 | 69–84 ms | 47–51 ms |
| 72.4 (1.20) | 6.9–9.8 | 2–4 | 120–165 ms | 34–35 ms |
| 73.6 | 10.0–16.0 | 0 | 52–69 ms | 33 ms |
| 73.7 | 11.7–14.5 | 0 | 51–66 ms | 33–34 ms |
| 73.6 (reuse off) | 7.6–9.0 | 3–4 | 138–169 ms | 34–39 ms |
| 73.7 (reuse off) | 10.4–11.7 | 0 | 62–67 ms | 34 ms |

With `GLUTTER_PAINT_REUSE=0`, step 73.6 still produced three or four slow
frames. As the bar grew by three pixels per frame, grouping it with another
label forced a redraw across three rows of tiles. Step 73.7 fixed the
grouping, eliminating those spikes even with reuse disabled.

After a two-second warm-up, four-second runs measured 12.6–19.9 FPS in
1.19, 16.9–27.1 in step 73.6, and 23.5–27.4 in step 73.7. Linux and Wine
had no slow frames after the first two. Linux CPU time stayed within run
variation at 1.770 → 1.811 ms/frame over seven runs per build.

See [Android startup profiling](PERFORMANCE.md#the-first-seconds-of-an-app-on-android-step-737)
and [manual device checks](MANUAL-CHECKS.md).

</details>

## Earlier measurements

Each comparison below used builds measured together. The same version
can have different results across sessions.

<details>
<summary>Glutter 1.18.2–1.20 · earlier 2D results</summary>

Linux CPU time in ms/frame across the December 5 and 6 release sessions.

| Date | Glutter | Changing text | Scrolling list | Moving bar | Isolated bar |
|---|---|---:|---:|---:|---:|
| Dec 5 | 1.18.2 | 30.3 | 3.7 | 13.9 | — |
| Dec 5 | 1.19 | 18.1 | 2.4 | 3.9 | — |
| Dec 6 | 1.19 | 19.1–20.2 | 1.9–2.3 | 3.4–4.0 | 1.7–2.2 |
| Dec 6 | 1.20 | 12.7 | 1.7–2.0 | 2.9–3.3 | 1.6–1.8 |

In the December 6 sessions, Glutter 1.19 used 82–133 MB on Linux.
On other platforms, that version recorded the following FPS.

| Platform | Changing text | Scrolling list | Moving bar |
|---|---:|---:|---:|
| Chromium, WebGPU | 20–21 | 536–557 | 86–88 |
| Chromium, WebGL 2 | 16 | 247–251 | 40 |
| Wine | 55.4–56.5 | 57.4–58.2 | 57.5–58.0 |
| Android emulator, Vulkan | 1.4–1.5 | 1.5–1.6 | 25.1–25.6 |

Android OpenGL ES ranged from 0.3 to 0.4 FPS. Vulkan CPU time for changing
text rose from 439 to 473 ms/frame between 1.19 and 1.20 in that session.

</details>

<details>
<summary>Glutter 1.20 · text, painting, and scrolling optimizations</summary>

Each row compares a change with its predecessor in the same session.
Times are CPU ms/frame on Linux.

| Step | Change | Result |
|---|---|---|
| 72.2 | Cache shaped words | Changing text fell from 17.6 to 14.2. |
| 72.3 | Reduce allocations | In a second run from 1.19 through 72.2 and 72.3, changing text fell from 18.8 to 15.5 to 13.7. GC marking fell from 4.6 to 4.0 to 3.4. |
| 72.4 | Group drawing operations | Moving bar fell from 3.37 to 2.76. Rendering fell from 1.54 to 0.76 and damage tracking from 0.67 to 0.06. Changing text fell from 13.6 to 13.0. The isolated bar stayed at 1.7. |
| 72.5 | Reuse commands and scroll the previous frame | Scrolling fell from 1.98 to 1.78 at 60 FPS and from 0.88 to 0.70 uncapped. |

Step 72.6 compared resident memory with step 72.1 over three runs. Changing
text fell from 109–110 to 97 MB, the list from 88–89 to 87 MB, and the
moving bar from 130–133 to 108–109 MB. Each short label retained 5.9 KB,
down from 10.6 KB. See the [memory breakdown](PERFORMANCE.md#the-memory-of-an-app-step-726).

</details>

<details>
<summary>Glutter 1.21 · rendering changes by step</summary>

Values show before → after for each change. Step 73.1 starts from 1.20.
Each subsequent step compares against the one immediately before it.

| Step and scene | Linux Vulkan (CPU ms) | Linux GLES (CPU ms) | Chromium WebGPU (FPS) | Chromium WebGL 2 (FPS) |
|---|---:|---:|---:|---:|
| 73.1 · Moving bar | — | 14.5 → 3.6 | 91 | 41 → 201 |
| 73.2 · Scrolling list | — | 4.0 → 2.0 | 620 | 243 → 906 |
| 73.3 · Moving bar | 2.58 → 1.68 | 3.16 → 2.26 | 90 → 122 | 196 → 518 |
| 73.4 · Changing text | 12.57 → 11.10 | 20.22 → 18.70 | 39.2 → 48.6 | 25.1 → 28.3 |

- **73.1 · Partial redraw.** The isolated bar fell from 13.5 to 2.3 ms
  on GLES. The moving bar rose from 0.4 to 4.0 FPS on Android GLES.
  Flutter web reached 185 FPS in Chromium.
- **73.2 · Scroll reuse.** Flutter web scrolled at 957 FPS. The moving bar
  held at 3.3 ms on GLES and 200 FPS on WebGL 2. Vulkan fell from 3.2 to
  2.9 ms by skipping picture hashes when the viewport stayed still.
- **73.3 · Reuse recorded paint commands.** The moving bar beat the targets
  of 2.2 ms on Vulkan and 120 FPS on WebGPU. The isolated bar took 1.43 ms
  on Vulkan. GTK took 0.7 ms for the moving bar and Flutter web drew 185 FPS.
- **73.4 · Changing text.** WebGPU beat its 46 FPS target. Vulkan missed
  its 10.5 ms target. egui took 8.5 ms and iced took 7.2 ms.

</details>

<details>
<summary>Glutter 1.21 · resident memory and builds in other modules</summary>

Memory in MB across the bar-only window, changing text, scrolling list,
and moving bar. Step 73.6 compared three four-second runs per scene on
December 7. The benchmark reads `anon_mb` and `file_mb` from
`/proc/self/smaps_rollup`.

| Toolkit | Resident (MB) | Anonymous (MB) | Files + shared (MB) |
|---|---:|---:|---:|
| Glutter step 73.5 | 77–108 | 13.8–44.0 | 63.1–65.3 |
| Glutter step 73.6 | 72–101 | 13.3–41.5 | 58.3–59.7 |
| Flutter 3.50.2 | 125–182 | 34.4–88.8 | 91.0–95.8 |
| egui 0.38 | 86–90 | 17.5–21.3 | 68.9–69.3 |
| iced 0.14 | 76–81 | 13.0–18.5 | 62.7–63.0 |
| gpui 0.2.2 | 57–89 | 8.1–40.5 | 48.7–49.0 |
| GTK 4.24 | 86–93 | 16.0–22.6 | 69.8–70.9 |

| Scene | Resident MB, step 73.5 | Resident MB, step 73.6 |
|---|---:|---:|
| Bar only | 77 | 72 |
| Changing text | 97–99 | 89–91 |
| Scrolling list | 87–88 | 79 |
| Moving bar | 107–108 | 100–101 |

With 2,000 labels, anonymous memory fell from 43.4–44.0 to 40.8–41.5 MB.
The Go heap held 17.5 MB of live objects and about as much space for the
collector. See the [heap analysis](PERFORMANCE.md#the-memory-of-an-app-once-more-step-736).

All Glutter apps here were built in this repository. Before 1.21.2, builds
in another module could use an unmodified go-text and retain an extra
6–8 MB. [Step 75.1](PERFORMANCE.md#the-memory-of-d39-in-another-module-step-751)
resolved the difference.

</details>

## Run the benchmarks

Check the [prerequisites and output locations](../benchmarks/README.md)
before running these commands from the repository root. They use the
current checkout. Keep the GPU and power mode fixed, close other apps, and
compare builds in the same session.

**Linux UI** · Three runs of four seconds per scene

```sh
benchmarks/ui/fetch.sh
benchmarks/ui/build.sh
benchmarks/ui/run.sh 4 3 "glutter flutter egui iced gpui gtk" "cells scroll static" | tee results.txt
benchmarks/ui/summary.py results.txt
```

**Browser UI** · Compare the checkout with Glutter 1.26

```sh
benchmarks/ui/web.sh 4 3 "glutter@v1.26.0 glutter"
```

**Browser 3D** · Three runs of three seconds per scene and API

```sh
benchmarks/threejs/fetch.sh
benchmarks/threejs/run.sh 3 3
```

The [platform scripts](../benchmarks/README.md#the-2d-scenes-on-the-other-platforms)
also cover Wine, Android, and phone-sized browser windows. The comparison
toolkits build separately from Glutter.
