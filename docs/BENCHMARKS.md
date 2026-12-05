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

How to read it: the apps were written for this comparison and draw the same content, but the people who know Flutter, gpui, egui, iced or
GTK well may write them faster, and gpui's numbers in particular look too high for what it is known for. The apps are outside the repository;
nothing of these toolkits is a dependency of Glutter.
