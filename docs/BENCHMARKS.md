# Benchmarks

How fast Glutter is beside other toolkits. Numbers are from one machine, so read them as ratios, not as promises. Glutter's own
measurements over time are in [PERFORMANCE.md](PERFORMANCE.md).

## 3D in the browser: Glutter and three.js

Frames a second, more is better. Glutter 1.18.1 and 1.18.2 beside three.js 0.187.0, in headless Chromium on a Radeon RX 6800M,
2026-12-05. Both draw the same geometry along the same camera path, at 1920x1080 with 4x multisampling; the median of three runs
of 3 seconds. "Mesh" is one object for each item, "fast path" is `InstancedMesh`, or `BatchedMesh` for items with meshes of their own.

| Scene | API | Glutter 1.18.1 | Glutter 1.18.2 | three.js, Mesh | three.js, fast path |
|---|---|---|---|---|---|
| A mesh of 1,002,528 triangles | WebGL 2 | 574 | 1,963 | 2,079 | |
| | WebGPU | 1,977 | 1,918 | 2,237 | |
| 10,000 items of one mesh | WebGL 2 | 277 | 4,946 | 77 | 4,228 |
| | WebGPU | 354 | 3,944 | 36 | 7,302 |
| 10,000 items of 10,000 meshes | WebGL 2 | 10 | 5,236 | 32 | 376 |
| | WebGPU | 32 | 3,993 | 22 | 620 |
| 10,000 items of one mesh, all moving | WebGL 2 | 64 | 453 | 73 | 2,491 |
| | WebGPU | 66 | 404 | 16 | 1,538 |

Glutter is ahead for many separate meshes, and level on a big mesh. three.js is ahead when every item moves, and for 10,000 items of
one mesh on WebGPU. In both cases it must be given its fast path by hand; Glutter's items need nothing special.
