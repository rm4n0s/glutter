# Benchmarks

How fast Glutter is beside other toolkits. Numbers are from one machine, so read them as ratios, not as promises. Glutter's own
measurements over time are in [PERFORMANCE.md](PERFORMANCE.md).

## 3D in the browser: Glutter and three.js

Frames a second, more is better. Glutter 1.18.1, 1.18.2 and 1.19 beside three.js 0.187.0, in headless Chromium on a Radeon RX 6800M,
2026-12-05. Both draw the same geometry along the same camera path, at 1920x1080 with 4x multisampling; the median of three runs
of 3 seconds. "Mesh" is one object for each item, "fast path" is `InstancedMesh`, or `BatchedMesh` for items with meshes of their own.

| Scene | API | 1.18.1 | 1.18.2 | 1.19 | three.js, Mesh | three.js, fast path |
|---|---|---|---|---|---|---|
| A mesh of 1,002,528 triangles | WebGL 2 | 574 | 1,963 | 1,979 | 2,079 | |
| | WebGPU | 1,977 | 1,918 | 1,939 | 2,237 | |
| 10,000 items of one mesh | WebGL 2 | 277 | 4,946 | 4,983 | 77 | 4,228 |
| | WebGPU | 354 | 3,944 | 3,847 | 36 | 7,302 |
| 10,000 items of 10,000 meshes | WebGL 2 | 10 | 5,236 | 5,313 | 32 | 376 |
| | WebGPU | 32 | 3,993 | 4,035 | 22 | 620 |
| 10,000 objects of one mesh, all moving | WebGL 2 | 64 | 453 | 1,313 | 73 | 2,491 |
| | WebGPU | 66 | 404 | 1,045 | 16 | 1,538 |

The 1.19 number of the moving scene is with `viewport3d.Instances`; with 10,000 `Item`s it is that of 1.18.2. Glutter is ahead for many
separate meshes and for 10,000 items of one mesh on WebGL 2. three.js is ahead by about 5 to 15% on the big mesh, by a factor of two for
10,000 items of one mesh on WebGPU, and by 1.5 to 1.9 in the moving scene.

The pages and the driver are in [benchmarks/threejs](../benchmarks/README.md) (step 72.1). Run from there later the same day, with five
frames in flight as above, every number of 1.19 and of three.js came out 2 to 15% lower than in the table, the Glutter and three.js
numbers of a scene by about the same share, so the ratios held.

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
