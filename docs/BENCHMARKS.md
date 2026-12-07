# Benchmarks

How fast Glutter is beside other toolkits. Numbers are from one machine, so read them as ratios, not as promises. Glutter's own
measurements over time are in [PERFORMANCE.md](PERFORMANCE.md).

## 3D in the browser: Glutter and three.js

Frames a second, more is better. Glutter 1.18.1, 1.18.2, 1.19, 1.20 and step 73.5 of 1.21 beside three.js 0.187.0, in headless Chromium
on a Radeon RX 6800M, 2026-12-05 (the column of 1.20: 2026-12-06, and of 73.5: 2026-12-07, see below). Both draw the same geometry along the same camera path, at 1920x1080
with 4x multisampling; the median of three runs of 3 seconds. "Mesh" is one object for each item, "fast path" is `InstancedMesh`, or
`BatchedMesh` for items with meshes of their own.

| Scene | API | 1.18.1 | 1.18.2 | 1.19 | 1.20 | 73.5 | three.js, Mesh | three.js, fast path |
|---|---|---|---|---|---|---|---|---|
| A mesh of 1,002,528 triangles | WebGL 2 | 574 | 1,963 | 1,979 | 1,899 | 1,836 | 2,079 | |
| | WebGPU | 1,977 | 1,918 | 1,939 | 1,848 | 1,900 | 2,237 | |
| 10,000 items of one mesh | WebGL 2 | 277 | 4,946 | 4,983 | 4,844 | 4,853 | 77 | 4,228 |
| | WebGPU | 354 | 3,944 | 3,847 | 3,864 | 5,104 | 36 | 7,302 |
| 10,000 items of 10,000 meshes | WebGL 2 | 10 | 5,236 | 5,313 | 5,246 | 5,941 | 32 | 376 |
| | WebGPU | 32 | 3,993 | 4,035 | 3,950 | 6,104 | 22 | 620 |
| 10,000 objects of one mesh, all moving | WebGL 2 | 64 | 453 | 1,313 | 1,312 | 2,208 | 73 | 2,491 |
| | WebGPU | 66 | 404 | 1,045 | 1,043 | 1,589 | 16 | 1,538 |

The 1.19 number of the moving scene is with `viewport3d.Instances`; with 10,000 `Item`s it is that of 1.18.2. Glutter is ahead for many
separate meshes and for 10,000 items of one mesh on WebGL 2. three.js is ahead by about 5 to 15% on the big mesh, by a factor of two for
10,000 items of one mesh on WebGPU, and by 1.5 to 1.9 in the moving scene.

The pages and the driver are in [benchmarks/threejs](../benchmarks/README.md) (step 72.1). Run from there later the same day, with five
frames in flight as above, every number of 1.19 and of three.js came out 2 to 15% lower than in the table, the Glutter and three.js
numbers of a scene by about the same share, so the ratios held.

1.20 changed nothing of the 3D view. Its column is of a session of 2026-12-06 in which 1.19 and three.js ran again with it: 1.19 drew
1,916 and 1,875 frames a second for the big mesh, 4,799 and 3,858 for the items of one mesh, 5,209 and 3,966 for the separate meshes
and 1,320 and 1,041 for the moving objects (WebGL 2 and WebGPU), so 1.20 is within 1% of it in every scene, and that session's numbers
of 1.19 and of three.js are within 4% of the table's.

**Step 73.5** (1.21) took the fixed costs of a frame and the calls of the moving objects. Its column is of a session of 2026-12-07 in
which step 73.4 (the 3D view of 1.20) and three.js ran with it, three runs of 3 seconds each: step 73.4 drew 1,854 and 1,836 frames a
second for the big mesh, 4,789 and 3,788 for the items of one mesh, 5,219 and 3,945 for the separate meshes and 1,314 and 1,032 for the
moving objects (WebGL 2 and WebGPU); three.js's fast path drew 4,093 and 7,477 for the items of one mesh and 2,496 and 1,532 for the
moving objects, and its one mesh 1,980 and 2,198. So the moving objects are at 0.88 of three.js's fast path on WebGL 2 and 1.04 on
WebGPU (0.54 and 0.67 before), and the items of one mesh on WebGPU at 0.68 (0.52 before; the goal was 0.8). What is left there is in
`docs/PERFORMANCE.md` ("3D beside three.js, once more"): a frame takes 0.085 ms of CPU against three.js's 0.070, and the rest of the
gap is the two calls from JavaScript into Go that each frame of the benchmark makes (its wait for the event loop, and the end of the
GPU's work), which cost Go's WebAssembly far more than they cost JavaScript.

## 2D interfaces: Glutter, Flutter, egui, iced, gpui and GTK

The CPU time that a frame takes in the whole process, in milliseconds, at 60 frames a second: less is better. Glutter 1.19 and 1.20
beside Flutter 3.50.2 (a release build of its Linux embedding, which draws with Impeller on OpenGL ES), egui (eframe 0.38), iced 0.14,
gpui 0.2.2 and GTK 4.24, on Linux (a headless Wayland compositor), 2026-12-06, all in one session (step 72.7). All drew on the same GPU,
a Radeon 680M, in a window of 1280x800, one after the other; the median of three runs of 4 seconds. The laptop was in its low-power
mode, so the numbers are higher than usual: read the ratios (`docs/MANUAL-CHECKS.md` § 72.7 asks for a run in another mode).

| Scene | 1.19 | 1.20 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| 480 texts that all change at every frame | 19.1 | 12.7 | 45.7 (24 fps) | 7.4 | 6.9 | 79.9 (12 fps) | 13.9 |
| A list of 10,000 rows that scrolls | 1.9 | 1.7 | 3.6 | 1.2 | 1.4 | 2.1 | 1.1 |
| 2,000 texts, of which nothing changes but one bar | 3.4 | 2.9 | 18.8 | 3.6 | 3.2 | 52.0 (19 fps) | 0.6 |
| The same, with the bar in a `RepaintBoundary` | 1.7 | 1.6 | 13.8 | | | | |

All draw 60 frames a second but where the table says otherwise: there the time is that of the frames they managed. In the session of
2026-12-05 (the numbers of the 1.19 release) Glutter 1.18.2 took 30.3, 3.7 and 13.9 ms in the first three scenes, and 1.19 18.1, 2.4 and
3.9.

| | Glutter 1.19 | Glutter 1.20 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| From the start to the first frame, ms | 56 to 90 | 46 to 81 | 156 to 278 | 97 to 194 | 148 to 278 | 141 to 362 | 163 to 338 |
| Memory of the process, MB | 89 to 133 | 87 to 110 | 136 to 180 | 86 to 91 | 76 to 81 | 57 to 89 | 86 to 93 |

Glutter starts fastest. In 1.20 it takes less CPU time than egui and iced when one bar changes among 2,000 texts, is close to them for
the list, and takes less than GTK when 480 texts change at every frame, where egui and iced take about half of Glutter's time: each
text is laid out again, and the garbage collector takes a share of the time. (`GOGC=200` takes about 15% off the CPU time of that scene,
for about 15 MB more memory.) GTK redraws a small change for much less than the others. Glutter's memory is level with egui's and GTK's
for the changing texts and the list, and about 20 MB above them with 2,000 texts (`docs/PERFORMANCE.md`, "The memory of an app").

Glutter beside Flutter. The two apps are the same code, since Glutter has Flutter's widgets: one is Dart, the other Go. Glutter 1.20
takes less CPU time for a frame in each scene: 3.6 times less when the texts change (where Flutter draws 24 frames a second, not 60), 2.1
times less for the list, 6.5 times less when one bar moves, and 8.8 times less when the bar is in a `RepaintBoundary`, which is how a
Flutter app would be written. It shows its first frame in about a third of the time and takes 40 to 70 MB less memory. Where Flutter's
time goes, from the CPU time of its threads: with the changing texts its main thread, which builds, lays out and shapes in Dart, is busy
all the time; when one bar moves, its raster thread and the GL driver draw the 2,000 texts again at every frame, where Glutter's renderer
draws only the box that changed (1.19).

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
the same session as the first table.

| Scene | Glutter 1.19 | Glutter 1.20 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| 480 texts that all change | 16.5 / 24.0 / 24.2 | 16.4 / 21.8 / 23.4 | 42.3 / 46.0 / 46.0 | 16.4 / 17.2 / 17.5 | 16.5 / 17.9 / 18.0 | 82.8 / 85.0 / 85.0 | 16.4 / 16.6 / 16.6 |
| A list that scrolls | 16.5 / 17.8 / 18.2 | 16.5 / 18.0 / 18.1 | 16.7 / 18.5 / 18.8 | 16.5 / 17.4 / 17.7 | 16.5 / 17.6 / 17.8 | 16.5 / 17.3 / 17.4 | 16.6 / 16.7 / 16.8 |
| One bar moves among 2,000 texts | 16.4 / 18.2 / 18.7 | 16.5 / 18.1 / 19.2 | 16.6 / 22.7 / 23.4 | 16.4 / 17.1 / 17.3 | 16.5 / 18.1 / 18.5 | 52.7 / 57.1 / 57.1 | 16.7 / 16.7 / 16.8 |
| The same, with a `RepaintBoundary` | 16.5 / 17.7 / 17.9 | 16.5 / 17.6 / 18.0 | 16.8 / 20.2 / 21.7 | | | | |

Glutter's frames come on time but in the scene of the changing texts, where one frame in a hundred takes a third of a frame longer in
1.19 and a third less than that in 1.20: a frame there takes 12.7 ms of CPU time (19.1 in 1.19), spread over more than one thread. The
other toolkits that keep 60 frames a second keep their 99th percentile within about a millisecond and a half.

How to read it: the apps were written for this comparison and draw the same content, but the people who know Flutter, gpui, egui, iced or
GTK well may write them faster, and gpui's numbers in particular look too high for what it is known for. The apps and the scripts are in
[benchmarks/](../benchmarks/README.md), which says how to run them again; nothing of these toolkits is a dependency of Glutter.

**Run again** (2026-12-06, later the same day, the released 1.20, the same power mode; the whole comparison twice). The changing texts:
1.19 19.7 and 20.2 ms, 1.20 12.7 and 12.7 (the table's number), Flutter 45.7 and 45.8, egui 8.4 and 8.6, iced 7.2 and 7.3, gpui 79.7
and 80.5, GTK 15.0 (egui and GTK about 10% above the table). The two light scenes came out 10 to 20% higher for nearly every app
together (Flutter's and gpui's 2,000 texts stayed), so the ratios held: the list 2.2 to 2.3 ms for 1.19 and 1.9 to 2.0 for 1.20
(Flutter 4.1 to 4.2, egui 1.4, iced 1.6, gpui 2.4 to 2.5, GTK 1.3), the 2,000 texts 3.9 to 4.0 for 1.19 and 3.2 to 3.3 for 1.20
(Flutter 18.9 to 19.5, egui 4.2, iced 3.6 to 3.7, gpui 52, GTK 0.7), and with the `RepaintBoundary` 2.0 to 2.2 for 1.19, 1.8 for 1.20
and 14.4 to 14.6 for Flutter. The first frame: 61 to 136 ms for 1.19 (to 218 in the pass that started right after the builds), 52 to 81
for 1.20. One number moved: the memory of 1.19 was 82 to 126 MB (102 to 104 for the changing texts, 82 to 83 for the list, 124 to 126
for the 2,000 texts) where the table has 89 to 133, while 1.20 was 87 to 109 as in the table. The 7 MB are pages of the program's own
file, not memory that the app allocates: the report of `GLUTTER_BENCH_MEMREPORT=1` has 19.8 MB of the file of that build of 1.19
resident, where the builds of the day before had 23 to 27 and that of 1.20 has 24.2 (how much of a mapped file the kernel counts as
resident changes from one build of a binary to the next). So in that session the list reads 4 MB higher in 1.20 than in 1.19 and the
2,000 texts 16 MB lower, where the table has 2 MB and 22 MB lower. The memory that is the app's own (the anonymous mappings of the same
report) is lower in 1.20 in both: 15.6 → 14.1 MB for the list, 53.6 → 30.3 MB for the 2,000 texts.

## The 2D scenes on the other platforms (1.20)

The Glutter app of the 2D comparison on the web, under Wine and on the Android emulator: 1.19 against 1.20, with the scripts of
[benchmarks/](../benchmarks/README.md) (`web.sh`, `wine.sh`, `android.sh`; step 72.7), on the same machine as above, 2026-12-05 and 06,
in the laptop's low-power mode. The median of three runs (two on the emulator).

**The web**, in headless Chromium on the Radeon 680M, beside Flutter 3.50.2's web build of its app (`flutter build web`, its default
renderer). The browser draws as many frames as it can, so this is the frames a second without a limit (more is better), with the
median and the 99th percentile of the times between frames in ms; a page has no CPU time of a process to read.

| Scene | 1.19 WebGPU | 1.20 WebGPU | 1.19 WebGL 2 | 1.20 WebGL 2 | Flutter |
|---|---|---|---|---|---|
| 480 texts that all change | 20 fps (47 / 77) | 40 fps (24 / 37) | 16 fps (61 / 84) | 26 fps (37 / 51) | 18 fps (56 / 68) |
| A list of 10,000 rows that scrolls | 536 fps (1.8 / 3.0) | 605 fps (1.6 / 2.6) | 247 fps (3.9 / 5.4) | 252 fps (3.9 / 5.4) | 914 fps (1.0 / 2.2) |
| 2,000 texts, of which one bar changes | 86 fps (11.3 / 13.1) | 89 fps (10.9 / 14 to 34) | 40 fps (24.7 / 33) | 40 fps (24.7 / 48) | 180 fps (5.4 / 7.1) |

The changing texts draw twice as fast as in 1.19 on WebGPU and 1.6 times as fast on WebGL 2, ahead of Flutter's web build; the list is
13% faster on WebGPU. The scene of 2,000 texts is where 1.20 changed nothing on the web, and Flutter's web build draws it twice as fast:
a frame there records the 2,000 texts again (no `RepaintBoundary`) and the collector of a page has one thread. The 99th percentile of
that scene moves between 14 and 34 ms from one session to the next in 1.20, where 1.19 stays at 13: a smaller heap (step 72.6) is
collected more often, in shorter pauses (the longest frame is 37 ms, 49 to 51 in 1.19), and whether a fourth pause falls into a run of
4 seconds decides the percentile. The WebGL 2 renderer draws every frame whole: the damage of 1.19 and 1.20 is not used there yet.

**Windows under Wine** (Direct3D 12 on vkd3d and lavapipe, a CPU rasterizer, on a headless Xvfb at 60 frames a second): Wine's
numbers, which say nothing of a Windows PC. Frames a second, with the median and the 99th percentile of the frame times in ms.

| Scene | 1.19 | 1.20 |
|---|---|---|
| 480 texts that all change | 55.4 (15.7 / 24.5) | 58.2 (16.4 / 21.7) |
| A list that scrolls | 58.2 (16.7 / 17.9) | 57.5 (16.7 / 18.4) |
| 2,000 texts, of which one bar changes | 58.0 (16.7 / 18.7) | 58.3 (16.7 / 18.5) |

**Android on the emulator** (the AVD of the device tests, Android 17 on x86_64, a screen of 1080x2400, Vulkan and OpenGL ES on
SwiftShader through ANGLE: everything is drawn on the CPU). Frames a second and the CPU time of a frame in ms; the memory of the process.

| Scene | 1.19 Vulkan | 1.20 Vulkan | 1.19 OpenGL ES | 1.20 OpenGL ES | Memory, 1.19 → 1.20 |
|---|---|---|---|---|---|
| 480 texts that all change | 1.4 (439) | 1.4 (473) | 0.3 | 0.4 | 214 to 219 → 205 to 207 MB |
| A list that scrolls | 1.6 (395) | 1.6 (384) | 0.3 | 0.3 | 200 to 204 → 193 to 194 MB |
| 2,000 texts, of which one bar changes | 25.6 (22.4) | 23.5 (23.8) | 0.4 | 0.4 | 241 to 244 → 218 to 221 MB |

The emulator draws a phone's screen of 2.6 million pixels on the CPU, so it is slow and its speed moves by a factor of three within a
run (from 44 to 15 frames a second, and from 7 to 42, in two runs of 20 seconds); OpenGL ES through ANGLE on SwiftShader draws less than
a frame a second whatever the version. The one difference that comes back in every run is the scene of 2,000 texts with Vulkan, 8% fewer
frames: bisected to step 72.4, whose first frames after the start draw slower there (135 ms a frame for about 2 seconds, while the
masks of the glyphs are made), which the warm-up of 2 seconds does not cover; once warm, 72.4 draws 38 to 42 frames a second against 44
to 47 for 72.3, within the emulator's own spread. On Linux the same step made that scene 18% faster.

**Run again** (2026-12-06, later the same day, the released 1.20): the three tables came out the same. The web: the changing texts 21
→ 40 frames a second on WebGPU and 16 → 26 on WebGL 2 (Flutter 18), the list 557 → 619 and 251 → 250 (Flutter 957), the 2,000 texts
88 → 91 and 40 → 41 (Flutter 185), their 99th percentile on WebGPU 13.8 → 15.4 ms. Wine: 56.5 → 57.1, 57.4 → 58.1 and 57.5 → 57.3
frames a second, the 99th percentile of the changing texts 23.9 → 21.8 ms. The emulator with Vulkan: 1.5 → 1.4, 1.5 → 1.6 and 25.1 →
23.1 frames a second (the same 8% of the 2,000 texts), the memory 215 to 223 → 206 to 207, 200 to 201 → 197 to 198 and 244 to 245 →
219 MB; OpenGL ES 0.3 to 0.4 frames a second in both versions.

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
