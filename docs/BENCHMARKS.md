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

The CPU time that a frame takes in the whole process, in milliseconds, at 60 frames a second: less is better. Glutter 1.18.2 and 1.19
beside Flutter 3.50.2 (a release build of its Linux embedding, which draws with Impeller on OpenGL ES), egui (eframe 0.38), iced 0.14,
gpui 0.2.2 and GTK 4.24, on Linux (a headless Wayland compositor), 2026-12-05. All drew on the same GPU, a Radeon 680M, in a window
of 1280x800, one after the other; the median of three runs of 4 seconds (the ranges below are of two sessions). The laptop was in its
low-power mode, so the numbers are higher than usual: read the ratios.

| Scene | 1.18.2 | 1.19 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|---|
| 480 texts that all change at every frame | 30.3 | 18.1 | 45.5 (24 fps) | 8.3 | 7.4 | 80.0 (12 fps) | 14.8 |
| A list of 10,000 rows that scrolls | 3.7 | 2.4 | 4.1 | 1.5 | 1.7 | 2.4 | 1.3 |
| 2,000 texts, of which nothing changes but one bar | 13.9 | 3.9 | 19.1 | 4.3 | 3.8 | 51.6 (19 fps) | 0.7 |
| The same, with the bar in a `RepaintBoundary` | | 2.2 | 14.5 | | | | |

All draw 60 frames a second but where the table says otherwise: there the time is that of the frames they managed.

| | Glutter 1.19 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|
| From the start to the first frame, ms | 55 to 97 | 217 to 275 | 168 to 188 | 217 to 273 | 171 to 209 | 239 to 334 |
| Memory of the process, MB | 88 to 131 | 136 to 183 | 87 to 90 | 76 to 81 | 57 to 90 | 86 to 92 |

Glutter starts fastest. It is level with egui and iced when little changes, and slower than egui, iced and GTK when hundreds of texts
change at every frame: each is shaped again, and the garbage collector takes a share of the time. (`GOGC=200` takes about 15% off the CPU time
of that scene, for about 15 MB more memory.) GTK redraws a small change for much less than the others.

Glutter beside Flutter. The two apps are the same code, since Glutter has Flutter's widgets: one is Dart, the other Go. Glutter takes
less CPU time for a frame in each scene: 2.5 times less when the texts change (where Flutter draws 24 frames a second, not 60), 1.7 times
less for the list, 5 times less when one bar moves, and 6.7 times less when the bar is in a `RepaintBoundary`, which is how a Flutter app would
be written. It shows its first frame in about a third of the time and takes about 50 MB less memory. Where Flutter's time goes, from the
CPU time of its threads: with the changing texts its main thread, which builds, lays out and shapes in Dart, is busy all the time; when
one bar moves, its raster thread and the GL driver draw the 2,000 texts again at every frame, where Glutter's renderer draws only the box
that changed (1.19).

**Since 1.19** (steps of 1.20, measured with `benchmarks/ui` in the same power mode; the other toolkits were not run again). 480 texts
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
the time is 16.7 ms; the table has the median, the 99th percentile and the longest, in ms, the median of three runs of 4 seconds. The same
machine and power mode as above, in a later session of the same day, run from `benchmarks/`; in that session the CPU times of the apps
were 5 to 15% lower than in the table above, and Glutter's for the changing texts 4% higher (18.9 ms).

| Scene | Glutter 1.19 | Flutter | egui | iced | gpui | GTK |
|---|---|---|---|---|---|---|
| 480 texts that all change | 16.5 / 22.7 / 23.3 | 41.6 / 45.5 / 47.8 | 16.4 / 17.4 / 18.0 | 16.5 / 17.9 / 18.0 | 83.6 / 86.4 / 86.4 | 16.5 / 16.8 / 16.9 |
| A list that scrolls | 16.5 / 17.9 / 18.4 | 16.6 / 18.8 / 18.9 | 16.6 / 17.4 / 17.6 | 16.5 / 17.8 / 18.0 | 16.5 / 17.4 / 17.7 | 16.7 / 16.8 / 16.9 |
| One bar moves among 2,000 texts | 16.4 / 18.3 / 19.2 | 16.6 / 22.0 / 22.7 | 16.4 / 17.3 / 17.5 | 16.5 / 18.1 / 19.1 | 55.2 / 58.2 / 58.2 | 16.7 / 16.8 / 16.8 |
| The same, with a `RepaintBoundary` | 16.5 / 18.0 / 18.5 | 16.8 / 20.7 / 21.6 | | | | |

Glutter's frames come on time but in the scene of the changing texts, where one frame in a hundred takes a third of a frame longer:
a frame there takes 18.9 ms of CPU time, more than the 16.7 ms between two frames, and the work is spread over more than one thread, so
most frames still make it. The other toolkits that keep 60 frames a second keep their 99th percentile within about a millisecond and a half.

How to read it: the apps were written for this comparison and draw the same content, but the people who know Flutter, gpui, egui, iced or
GTK well may write them faster, and gpui's numbers in particular look too high for what it is known for. The apps and the scripts are in
[benchmarks/](../benchmarks/README.md), which says how to run them again; nothing of these toolkits is a dependency of Glutter.
