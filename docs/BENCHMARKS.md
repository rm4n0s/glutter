# Benchmarks

How fast Glutter is beside other toolkits. Numbers are from one machine, so read them as ratios, not as promises. Glutter's own
measurements over time are in [PERFORMANCE.md](PERFORMANCE.md).

## 3D in the browser: Glutter and three.js

Frames a second, more is better. Glutter 1.18.1, 1.18.2, 1.19, 1.20 and 1.21 beside three.js 0.187.0, in headless Chromium on a Radeon
RX 6800M; the columns of 1.18.1 to 1.19 are of 2026-12-05, those of 1.20, 1.21 and three.js of one session of 2026-12-07 (step 73.8).
Both draw the same geometry along the same camera path, at 1920x1080 with 4x multisampling; the median of three runs of 3 seconds.
"Mesh" is one object for each item, "fast path" is `InstancedMesh`, or `BatchedMesh` for items with meshes of their own.

| Scene | API | 1.18.1 | 1.18.2 | 1.19 | 1.20 | 1.21 | three.js, Mesh | three.js, fast path |
|---|---|---|---|---|---|---|---|---|
| A mesh of 1,002,528 triangles | WebGL 2 | 574 | 1,963 | 1,979 | 1,771 | 1,818 | 1,966 | |
| | WebGPU | 1,977 | 1,918 | 1,939 | 1,808 | 1,909 | 2,180 | |
| 10,000 items of one mesh | WebGL 2 | 277 | 4,946 | 4,983 | 4,617 | 4,718 | 73 | 4,069 |
| | WebGPU | 354 | 3,944 | 3,847 | 3,743 | 5,065 | 34 | 7,377 |
| 10,000 items of 10,000 meshes | WebGL 2 | 10 | 5,236 | 5,313 | 5,024 | 5,777 | 31 | 377 |
| | WebGPU | 32 | 3,993 | 4,035 | 3,871 | 6,024 | 22 | 620 |
| 10,000 objects of one mesh, all moving | WebGL 2 | 64 | 453 | 1,313 | 1,306 | 2,171 | 70 | 2,487 |
| | WebGPU | 66 | 404 | 1,045 | 1,022 | 1,586 | 16 | 1,544 |

The 1.19 number of the moving scene is with `viewport3d.Instances`; with 10,000 `Item`s it is that of 1.18.2. Glutter is ahead for many
separate meshes and for 10,000 items of one mesh on WebGL 2, and level with three.js's fast path for the moving objects on WebGPU.
three.js is ahead by 8 to 14% on the big mesh, by a factor of 1.5 for 10,000 items of one mesh on WebGPU, and by 15% in the moving scene
on WebGL 2.

The pages and the driver are in [benchmarks/threejs](../benchmarks/README.md) (step 72.1). Run from there later the same day, with five
frames in flight as above, every number of 1.19 and of three.js came out 2 to 15% lower than in the table, the Glutter and three.js
numbers of a scene by about the same share, so the ratios held.

1.20 changed nothing of the 3D view: in a session of 2026-12-06 it drew within 1% of 1.19 in every scene (1,899 and 1,848 frames a
second for the big mesh, 4,844 and 3,864 for the items of one mesh, 5,246 and 3,950 for the separate meshes and 1,312 and 1,043 for the
moving objects, WebGL 2 and WebGPU), and the 1.20 of the table is within 7% of that session. 1.20 ran with its own copy of
`benchmarks/threejs` (the tip's app builds with `webtool.BuildOptions.Symbols`, which 1.20 does not have; the scenes are the same).

**1.21** (step 73.5) took the fixed costs of a frame and the calls of the moving objects. Against 1.20 in the session of the table:
the moving objects draw 1.66 times as many frames a second on WebGL 2 and 1.55 times on WebGPU, the separate meshes 1.15 and 1.56
times, the items of one mesh 1.02 and 1.35 times, and the big mesh 3 and 6% more. So the moving objects are at 0.87 of three.js's fast
path on WebGL 2 and 1.03 on WebGPU (0.53 and 0.66 for 1.20), and the items of one mesh on WebGPU at 0.69 (0.51 for 1.20; the goal of
step 73.5 was 0.8). Step 73.5's own session, against step 73.4, had 2,208 and 1,589 for the moving objects and 5,104 for the items of
one mesh on WebGPU. What is left for the items of one mesh is in `docs/PERFORMANCE.md` ("3D beside three.js, once more"): a frame takes 0.085 ms of CPU against three.js's 0.070, and the rest of the
gap is the two calls from JavaScript into Go that each frame of the benchmark makes (its wait for the event loop, and the end of the
GPU's work), which cost Go's WebAssembly far more than they cost JavaScript.

## 2D interfaces: Glutter, Flutter, egui, iced, gpui and GTK

The CPU time that a frame takes in the whole process, in milliseconds, at 60 frames a second: less is better. Glutter 1.20 and 1.21
beside Flutter 3.50.2 (a release build of its Linux embedding, which draws with Impeller on OpenGL ES), egui (eframe 0.38), iced 0.14,
gpui 0.2.2 and GTK 4.24, on Linux (a headless Wayland compositor), 2026-12-07, all in one session (step 73.8), the whole comparison
twice. All drew on the same GPU, a Radeon 680M, in a window of 1280x800, one after the other; each number is the median of three runs
of 4 seconds, and a range is that of the two passes. The numbers of 1.20 here are within 15% of those of its release, a little lower,
so the laptop was most likely in the same low-power mode, which is not its fastest: read the ratios (`docs/MANUAL-CHECKS.md` § 72.7
asks for a run in another mode).

| Scene | 1.20 | 1.21 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| 480 texts that all change at every frame | 12.6 to 12.9 | 11.0 to 11.4 | 44.1 to 45.6 (24 fps) | 7.4 to 7.5 | 6.5 to 6.7 | 80.8 to 80.9 (12 fps) | 14.4 to 14.8 |
| A list of 10,000 rows that scrolls | 1.6 to 1.8 | 1.6 to 1.8 | 3.4 to 3.7 | 1.2 to 1.3 | 1.4 to 1.5 | 2.1 | 1.1 to 1.2 |
| 2,000 texts, of which nothing changes but one bar | 2.7 to 2.9 | 1.8 to 1.9 | 18.1 | 3.5 to 3.6 | 3.0 to 3.4 | 53.2 (19 fps) | 0.6 |
| The same, with the bar in a `RepaintBoundary` | 1.4 to 1.6 | 1.4 to 1.6 | 13.5 to 13.8 | | | | |

All draw 60 frames a second but where the table says otherwise: there the time is that of the frames they managed. In the two
sessions of 2026-12-06 (the release of 1.20, the comparison twice) 1.19 took 19.1 to 20.2, 1.9 to 2.3, 3.4 to 4.0 and 1.7 to 2.2 ms in
the four scenes, and 1.20 12.7, 1.7 to 2.0, 2.9 to 3.3 and 1.6 to 1.8; in the session of 2026-12-05 (the numbers of the 1.19 release)
Glutter 1.18.2 took 30.3, 3.7 and 13.9 ms in the first three scenes, and 1.19 18.1, 2.4 and 3.9.

| | Glutter 1.20 | Glutter 1.21 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| From the start to the first frame, ms | 39 to 81 | 46 to 78 | 229 to 283 | 129 to 208 | 217 to 279 | 147 to 229 | 238 to 349 |
| Memory of the process, MB | 86 to 109 | 79 to 101 | 136 to 182 | 86 to 91 | 76 to 82 | 57 to 90 | 86 to 93 |
| Anonymous memory, MB | 21.8 to 45.0 | 19.2 to 41.4 | 40.4 to 88.1 | 17.5 to 21.3 | 13.0 to 18.7 | 8.1 to 40.5 | 16.0 to 22.6 |
| Files and shared memory, MB | 64.1 to 64.9 | 59.3 to 59.9 | 93.1 to 95.9 | 68.9 to 69.3 | 62.5 to 63.1 | 48.7 to 49.1 | 69.6 to 70.9 |

Over the four scenes and both passes. The anonymous memory (`anon_mb`: the heaps, the stacks, what the drivers allocate) is what two
versions of an app allocate; the pages of files (the program, its libraries, fonts) move between two builds of one source (see "The
memory in two parts" below). In the sessions of 1.20's release 1.19 took 82 to 133 MB.

Glutter starts fastest. 1.21 takes about half the CPU time of egui and iced when one bar changes among 2,000 texts (1.20 took 80 to 90%
of it), is close to them for the list, and takes less than GTK when 480 texts change at every frame, where egui and iced take about
60% of Glutter's time: each text is laid out again, and the garbage collector takes a share of the time. GTK redraws a small
change for much less than the others. Glutter's memory is level with egui's and GTK's for the changing texts and the list, and about 10
MB above them with 2,000 texts, where its anonymous memory is twice theirs (`docs/PERFORMANCE.md`, "The memory of an app, once more").

Glutter beside Flutter. The two apps are the same code, since Glutter has Flutter's widgets: one is Dart, the other Go. Glutter 1.21
takes less CPU time for a frame in each scene: 4.0 times less when the texts change (where Flutter draws 24 frames a second, not 60),
2.1 times less for the list, 9.6 to 10.2 times less when one bar moves, and 8.8 to 9.4 times less when the bar is in a
`RepaintBoundary`, which is how a Flutter app would be written. It shows its first frame in about a quarter of the time and takes 55 to
80 MB less memory. Where Flutter's time goes, from the CPU time of its threads: with the changing texts its main thread, which builds,
lays out and shapes in Dart, is busy all the time; when one bar moves, its raster thread and the GL driver draw the 2,000 texts again at
every frame, where Glutter's renderer draws only the box that changed (1.19).

**Step by step** (the steps of 1.20, each measured with `benchmarks/ui` in the same power mode against the build before it). 480 texts
that all change: 17.6 → 14.2 ms with the cache of shaped words (step 72.2), the build before the step against the step's, in one session;
in another session 18.8 → 15.5 → 13.7 ms for 1.19, step 72.2 and step 72.3 (fewer allocations; the collector's mark CPU 4.6 → 4.0 → 3.4
ms of a frame). One bar among 2,000 texts: 3.37 → 2.76 ms with the groups of operations of step 72.4 (the build of `step-72.3` against
the step's, one session; the renderer's share of a frame 1.54 → 0.76 ms, the damage tracker's 0.67 → 0.06 ms), and 13.6 → 13.0 ms for the
480 changing texts; with the bar in a `RepaintBoundary`, 1.7 ms either way. The list that scrolls: 1.98 → 1.78 ms with the kept
commands and the scroll of the kept frame of step 72.5 (the build of `step-72.4` against the step's, one session); unthrottled, 0.88 →
0.70 ms a frame. The memory of the process (step 72.6, `benchmarks/ui/run.sh`, three runs; the build of `step-72.1` against the
step's): 109 to 110 → 97 MB for the changing texts, 88 to 89 → 87 MB for the list, 130 to 133 → 108 to 109 MB for the 2,000 texts, of
which a short text keeps 5.9 KB where it kept 10.6. Where the rest goes is in `docs/PERFORMANCE.md` ("The memory of an app").

**Built in another module** (step 75.1). Every Glutter number here is of the app built in Glutter's repository. Until 1.21.1 an
app in a module of its own got go-text without Glutter's changes (SPEC D39) and held 6 to 8 MB more, once it built; from 1.21.2 it
holds the same (`docs/PERFORMANCE.md`, "The memory of D39 in another module").

**The memory in two parts** (step 73.6, 2026-12-07). The RESULT line of every app now has the anonymous memory (`anon_mb`: the heaps,
the stacks, what the drivers allocate) and the pages of mapped files and shared memory (`file_mb`: the program, its libraries, fonts)
beside the resident memory, from `/proc/self/smaps_rollup` (`benchmarks/README.md`). The second moves between two builds of one source,
so the first is what compares two versions. MB over the four scenes (the window with one bar, the changing texts, the list and the
2,000 texts), three runs of 4 seconds each, one session, the build of `step-73.5` against the step's:

| | Glutter, step 73.5 | Glutter, step 73.6 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| Resident memory | 77 to 108 | 72 to 101 | 125 to 182 | 86 to 90 | 76 to 81 | 57 to 89 | 86 to 93 |
| Anonymous memory | 13.8 to 44.0 | 13.3 to 41.5 | 34.4 to 88.8 | 17.5 to 21.3 | 13.0 to 18.5 | 8.1 to 40.5 | 16.0 to 22.6 |
| Files and shared memory | 63.1 to 65.3 | 58.3 to 59.7 | 91.0 to 95.8 | 68.9 to 69.3 | 62.7 to 63.0 | 48.7 to 49.0 | 69.8 to 70.9 |

By scene, the step's build against the one before it: the window with one bar 77 → 72 MB, the changing texts 97 to 99 → 89 to 91, the
list 87 to 88 → 79, the 2,000 texts 107 to 108 → 100 to 101 (anonymous 43.4 to 44.0 → 40.8 to 41.5). Glutter's files are lower than
egui's and GTK's now; its anonymous memory is level with theirs for the window and the list, and twice theirs with 2,000 texts, where
the Go heap holds 17.5 MB of live objects and as much again of room for the collector (`docs/PERFORMANCE.md`, "The memory of an app,
once more").

**The slowest frames** (step 72.1). The averages above hide a frame that comes late now and then, such as one that waits for the
garbage collector. Each app also measures the time between two frames: Glutter and Flutter from the times at which their frames were
presented (`FrameTiming`), GTK from its frame clock, egui, iced and gpui from the calls that build their frames. At 60 frames a second
the time is 16.7 ms; the table has the median, the 99th percentile and the longest, in ms, the median of three runs of 4 seconds, from
the first pass of the session of the first table.

| Scene | Glutter 1.20 | Glutter 1.21 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| 480 texts that all change | 16.3 / 21.3 / 21.8 | 16.3 / 20.8 / 21.8 | 42.1 / 46.4 / 46.4 | 16.4 / 17.1 / 17.2 | 16.5 / 17.7 / 18.0 | 83.2 / 85.0 / 85.0 | 16.4 / 16.6 / 16.7 |
| A list that scrolls | 16.5 / 17.8 / 18.4 | 16.5 / 17.9 / 18.1 | 16.6 / 18.4 / 19.5 | 16.6 / 17.4 / 17.6 | 16.6 / 17.6 / 17.7 | 16.5 / 17.2 / 17.4 | 16.7 / 16.8 / 16.8 |
| One bar moves among 2,000 texts | 16.4 / 17.8 / 18.8 | 16.5 / 17.5 / 18.0 | 16.7 / 22.3 / 22.7 | 16.4 / 17.2 / 17.4 | 16.6 / 17.7 / 17.9 | 53.8 / 57.3 / 57.3 | 16.7 / 16.8 / 16.8 |
| The same, with a `RepaintBoundary` | 16.4 / 17.6 / 18.0 | 16.5 / 17.5 / 17.7 | 16.7 / 20.7 / 22.2 | | | | |

Glutter's frames come on time but in the scene of the changing texts, where one frame in a hundred takes about a quarter of a frame
longer (in the sessions of 1.20's release 1.19's took 24.0 to 24.2 ms and 1.20's 21.8): a frame there takes 11 ms of CPU time, spread
over more than one thread. The other toolkits that keep 60 frames a second keep their 99th percentile within about a millisecond.

How to read it: the apps were written for this comparison and draw the same content, but the people who know Flutter, gpui, egui, iced or
GTK well may write them faster, and gpui's numbers in particular look too high for what it is known for. The apps and the scripts are in
[benchmarks/](../benchmarks/README.md), which says how to run them again; nothing of these toolkits is a dependency of Glutter.

## The 2D scenes on the other platforms (1.21)

The Glutter app of the 2D comparison on Linux with OpenGL ES, on the web, under Wine and on the Android emulator: 1.20 against 1.21,
with the scripts of [benchmarks/](../benchmarks/README.md) (`run.sh`, `web.sh`, `wine.sh`, `android.sh`; step 72.7), on the same
machine as above, 2026-12-07, in the session of the tables above (step 73.8). The median of three runs (two on the emulator).

**OpenGL ES on Linux** (`GLUTTER_RENDERER=gles`, the same compositor and GPU as above). The CPU time of a frame in ms, 1.20 → 1.21:
the changing texts 20.5 → 18.6 (56 → 59 frames a second), the list 3.9 → 1.9, the 2,000 texts 14.5 → 2.3, with the
`RepaintBoundary` 13.1 → 2.0; the memory 126 to 156 → 119 to 145 MB. `gles` now draws only what changed and scrolls the kept frame, as
`vulkan` does (steps 73.1 and 73.2), and is within 0.6 ms of it but for the changing texts.

**The web**, in headless Chromium on the Radeon 680M, beside Flutter 3.50.2's web build of its app (`flutter build web`, its default
renderer). The browser draws as many frames as it can, so this is the frames a second without a limit (more is better), with the
median and the 99th percentile of the times between frames in ms; a page has no CPU time of a process to read.

| Scene | 1.20 WebGPU | 1.21 WebGPU | 1.20 WebGL 2 | 1.21 WebGL 2 | Flutter |
|---|---|---|---|---|---|
| 480 texts that all change | 40 fps (24 / 37) | 48 fps (19.6 / 33.5) | 26 fps (37 / 54) | 28 fps (33.5 / 47) | 18 fps (56 / 67) |
| A list of 10,000 rows that scrolls | 619 fps (1.6 / 2.3) | 678 fps (1.4 / 2.1) | 254 fps (3.8 / 4.8) | 923 fps (1.0 / 1.8) | 935 fps (1.0 / 2.1) |
| 2,000 texts, of which one bar changes | 91 fps (10.7 / 34) | 139 fps (7.0 / 10.8) | 41 fps (24.3 / 32) | 509 fps (1.9 / 3.0) | 183 fps (5.4 / 6.7) |

1.21 draws the changing texts 21% faster than 1.20 on WebGPU and 10% on WebGL 2, 2.7 times as fast as Flutter's web build (step
73.4). WebGL 2 now draws only what changed, scrolls the kept frame and keeps the recordings of render objects (steps 73.1 to 73.3): the
list draws 3.6 times as fast as in 1.20, level with Flutter's web build, and the 2,000 texts 12 times as fast, 2.8 times Flutter's
web build. On WebGPU the 2,000 texts are 1.5 times as fast, and their 99th percentile, which moved between 14 and 34 ms in 1.20, is 11
ms; WebGPU draws that scene at a quarter of WebGL 2's frames, which this step did not look into. In the sessions of 1.20's release 1.19
drew 20 to 21, 536 to 557 and 86 to 88 frames a second on WebGPU and 16, 247 to 251 and 40 on WebGL 2.

**Windows under Wine** (Direct3D 12 on vkd3d and lavapipe, a CPU rasterizer, on a headless Xvfb at 60 frames a second): Wine's
numbers, which say nothing of a Windows PC. Frames a second, with the median and the 99th percentile of the frame times in ms.

| Scene | 1.20 | 1.21 |
|---|---|---|
| 480 texts that all change | 57.3 (16.3 / 23.0) | 57.1 (16.3 / 21.6) |
| A list that scrolls | 57.5 (16.9 / 18.3) | 57.3 (16.9 / 18.6) |
| 2,000 texts, of which one bar changes | 57.8 (16.6 / 18.3) | 57.3 (16.7 / 17.7) |

Both keep the frames of Wine's 60 a second, within their runs. In the sessions of 1.20's release 1.19 drew 55.4 to 56.5, 57.4 to 58.2
and 57.5 to 58.0 frames a second.

**Android on the emulator** (the AVD of the device tests, Android 17 on x86_64, a screen of 1080x2400, Vulkan and OpenGL ES on
SwiftShader through ANGLE: everything is drawn on the CPU). Frames a second and the CPU time of a frame in ms; the memory of the process
with Vulkan.

| Scene | 1.20 Vulkan | 1.21 Vulkan | 1.20 OpenGL ES | 1.21 OpenGL ES | Memory, 1.20 → 1.21 |
|---|---|---|---|---|---|
| 480 texts that all change | 1.4 (433) | 1.4 (468) | 0.4 | 0.4 | 202 to 204 → 201 MB |
| A list that scrolls | 1.6 (409) | 1.6 (407) | 0.3 | 0.3 | 196 → 192 to 193 MB |
| 2,000 texts, of which one bar changes | 23.2 (25.0) | 36.8 (13.3) | 0.4 | 6.7 | 221 → 214 to 215 MB |

The emulator draws a phone's screen of 2.6 million pixels on the CPU, so it is slow and its speed moves by a factor of three within a
run. The 2,000 texts draw 1.6 times as many frames a second with Vulkan for half the CPU time of a frame (the recordings kept by step
73.3, and the slow frames that 1.20 drew in its first seconds gone with step 73.7), and 17 times as many with OpenGL ES, which now
draws only what changed (step 73.1). The CPU time of the changing texts with Vulkan, 433 → 468 ms, is of two runs whose frames a second
are the same; it moved as much from 1.19 to 1.20 (439 → 473) in 1.20's session. In the sessions of 1.20's release 1.19 drew 1.4 to
1.5, 1.5 to 1.6 and 25.1 to 25.6 frames a second with Vulkan, and 0.3 to 0.4 with OpenGL ES.

**In the browsers of the Android emulator** (step 77.1, `benchmarks/ui/androidweb.sh`, WebGL 2, frames a second): Chrome 149 0.5,
0.4 and 9.7 in the three scenes, Firefox 161 for Android 0.8, 0.4 and 8.7; on this machine's GPU at the phone's 1080x2400 and pixel
ratio of 2.625, Chromium 21 to 39, 201 to 203 and 905 to 907, Firefox 36, 186 and 802 to 844. The list draws 200 frames a second at
2.625 where it draws 923 at 1: a step of 7 logical pixels is 18.375 device pixels there, which the kept frame cannot move by
(`docs/PERFORMANCE.md`, "Firefox on Android").

**1.22: the web on a phone** (steps 77.2 and 77.3, measured against step 77.1 in one session, 2026-12-08). `gles`, the renderer of
WebGL 2, draws a glyph from the glyph cache and joins the draw calls of a list; a viewport lays out at whole device pixels, so a
scroll by any amount moves the kept frame. On this machine's GPU at 1080x2400 and 2.625, frames a second: the list 201 to 203 → 816
to 919 in Chromium and 186 → 494 to 509 in Firefox, the changing texts 21 to 39 → 48 to 52 and 36 → 46, the 2,000 texts level (888 to
956 and 896 to 903). In the emulator's Chrome the list went from 0.4 to 5.2 to 5.5; its Firefox stays at 0.2 to 0.4, waiting on the
emulator's pixels drawn on the CPU and not on the page (3.5 to 4.4 ms of WebAssembly a frame; `docs/PERFORMANCE.md`, step 77.4).
Natively at 2.625 a step of 7 costs `gles` 1.67 to 1.76 ms of CPU a frame (3.42 to 3.71 in 1.21). The 2D comparison at scale 1
against 1.21.2: the same with `vulkan`, and with `gles` the changing texts 16.7 to 17.8 → 11.0 to 12.2 ms and the 2,000 texts 2.04 to
2.20 → 1.71.

**1.27: WebGPU draws only what changed** (step 83.5, 2026-12-09, `benchmarks/ui/web.sh 4 3 "glutter@v1.26.0 glutter"`).
Headless Chromium on the Radeon RX 6800M (the tables above used the Radeon 680M), at 1280x800. Flutter's web build was not built
in this session. Frames a second, with the median and the 99th percentile of the times between frames in ms, the median of three
runs of 4 seconds:

| Scene | 1.26 WebGPU | 1.27 WebGPU | 1.26 WebGL 2 | 1.27 WebGL 2 |
|---|---|---|---|---|
| 480 texts that all change | 48.7 (19.4 / 32.8) | 48.3 (19.5 / 35.1) | 48.6 (19.2 / 32.6) | 49.1 (19.0 / 33.0) |
| A list of 10,000 rows that scrolls | 680 (1.43 / 2.07) | 926 (1.00 / 1.94) | 972 (0.93 / 1.88) | 968 (0.94 / 1.98) |
| 2,000 texts, of which one bar changes | 136 (7.17 / 10.68) | 721 (1.34 / 2.07) | 757 (1.25 / 2.20) | 765 (1.27 / 2.07) |

On WebGPU:
- **The 2,000 texts draw 5.3 times as fast.** The engine made the WebGPU renderer without damage, so each frame was drawn whole
  (step 83.4).
- **The list draws 1.4 times as fast.** Its scroll moves the kept frame, as it does with WebGL 2.
- **WebGPU is within 6% of WebGL 2 in both scenes.** The rest is the browser's own cost of a WebGPU frame
  (`docs/PERFORMANCE.md`, "WebGPU and a page of text").
- **The changing texts are level.** Each frame changes almost everywhere there.

WebGL 2 is unchanged. The start and the size of a web app in 1.27 are in `docs/PERFORMANCE.md`, "Measured again for 1.27".

**The steps of 1.21**, each measured against the build before it in one session:

**OpenGL ES and WebGL 2 draw only what changed** (step 73.1, measured against 1.20 in one session). The scene of 2,000 texts with one
bar that moves: on Linux with `GLUTTER_RENDERER=gles` 14.5 → 3.6 ms of CPU a frame (2.3 with the bar in a `RepaintBoundary`, 13.5 in
1.20), on WebGL 2 in Chromium 41 → 201 frames a second (WebGPU 91, Flutter's web build 185), and on the emulator with OpenGL ES 0.4 → 4.0
frames a second. The other scenes are unchanged (`docs/PERFORMANCE.md`, "`gles` and `webgl` draw only what changed").

**OpenGL ES and WebGL 2 scroll the kept frame** (step 73.2, measured against step 73.1 in one session). The list that scrolls: on
Linux with `GLUTTER_RENDERER=gles` 4.0 → 2.0 ms of CPU a frame, on WebGL 2 in Chromium 243 → 906 frames a second (WebGPU 620,
Flutter's web build 957). The scene of 2,000 texts with one bar is unchanged with `gles` (3.3 ms) and on WebGL 2 (200 frames a
second), and went from 3.2 to 2.9 ms with `vulkan`, because the search for a scroll no longer hashes the pictures of a frame that did
not scroll (`docs/PERFORMANCE.md`, "`gles` and `webgl` keep the commands of a picture and scroll the kept frame").

**A render object whose paint did not change keeps its recording** (step 73.3, measured against step 73.2 in one session). One bar
among 2,000 texts without a `RepaintBoundary`: on Linux 2.58 → 1.68 ms of CPU a frame with `vulkan` (the goal was 2.2; with a
`RepaintBoundary` 1.43, GTK 0.7) and 3.16 → 2.26 with `gles`; in Chromium 90 → 122 frames a second with WebGPU (the goal was 120;
Flutter's web build 185) and 196 → 518 with WebGL 2. The scene with a `RepaintBoundary` and the list are unchanged
(`docs/PERFORMANCE.md`, "A render object whose paint did not change keeps its recording").

**Texts that all change, once more** (step 73.4, measured against step 73.3 in one session). 480 texts that all change: on Linux
12.57 → 11.10 ms of CPU a frame with `vulkan` (the goal was 10.5; egui 8.5, iced 7.2) and 20.22 → 18.70 with `gles`; in Chromium
39.2 → 48.6 frames a second with WebGPU (the goal was 46) and 25.1 → 28.3 with WebGL 2. The other scenes are unchanged or faster
(`docs/PERFORMANCE.md`, "Texts that all change, once more").

**The first seconds on the emulator** (step 73.7, 2026-12-07, one session). The 2,000 texts with Vulkan, measured from the first
frame (`GLUTTER_BENCH_WARMUP=0`) for 5 seconds, three runs; the frames a second of those 5 seconds, and the frames over 90 ms after the
first two:

| Build | Frames a second | Frames over 90 ms | The longest of them | The median frame |
|---|---|---|---|---|
| Step 72.3 | 7.8 to 9.6 | 0 | 69 to 84 ms | 47 to 51 ms |
| Step 72.4 (1.20) | 6.9 to 9.8 | 2 to 4 | 120 to 165 ms | 34 to 35 ms |
| Step 73.6 | 10.0 to 16.0 | 0 | 52 to 69 ms | 33 ms |
| Step 73.7 | 11.7 to 14.5 | 0 | 51 to 66 ms | 33 to 34 ms |
| Step 73.6, `GLUTTER_PAINT_REUSE=0` | 7.6 to 9.0 | 3 to 4 | 138 to 169 ms | 34 to 39 ms |
| Step 73.7, `GLUTTER_PAINT_REUSE=0` | 10.4 to 11.7 | 0 | 62 to 67 ms | 34 ms |

The slow frames of 72.4 were not the masks of the glyphs: they come on the same frames of every run (the 29th, 31st, 37th, 44th, 50th
and 56th), where the bar, which grows by 3 pixels a frame, let one more text into its group of the picture and the groups of the whole
row after it moved; the renderer then drew a band of three rows of tiles across the screen. Step 73.3 hid it (it closes the groups at
the recordings it copies); step 73.7 fixes it in the groups themselves, so it no longer comes back where nothing is copied. Measured
warm, as step 72.7 did (the warm-up of 2 seconds, 4 seconds): 1.19 12.6 to 19.9 frames a second, step 73.6 16.9 to 27.1, step 73.7
23.5 to 27.4. The first two frames take about 2 and 1 seconds in every build (the first makes three pipelines in SwiftShader, 1.5 s).
Linux (Vulkan on the Radeon) and Wine show no slow frame after the first two in any build, and the CPU time of a frame on Linux did not
move beyond its runs (1.770 → 1.811 ms, seven runs each). `docs/MANUAL-CHECKS.md` § 73.7 asks for a run on a phone
(`docs/PERFORMANCE.md`, "The first seconds of an app on Android").
