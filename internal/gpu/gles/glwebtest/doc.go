// Command glwebtest is the program of the browser tests of the WebGL 2 renderer (step 21.4,
// SPEC §9.1, §17). The query parameter "mode" says what it does, and it posts what it saw to the
// test server as a result of kind "glweb":
//
//   - parity: draws every proof scene with the gles renderer on WebGL 2, reads the frame back
//     and compares it with the software renderer's, in the same program
//   - issue: runs the reproduction of a reported issue (internal/issues, the query parameter "issue"):
//     atlas-full with the gles renderer, and view-children, which runs an app with a 3D view whose
//     overlays come and go (step 68.1)
//   - unavailable: asks for a context on canvases that cannot give one and reports the tags
//   - loss: loses the context with WEBGL_lose_context, has it restored, and reports what the
//     renderer did in each state
//   - glsl: compiles the GLSL ES 3.00 of every vertex and fragment entry point of the shaders of
//     viewport3d and examples/gpu-triangle with the browser's WebGL 2, and links each pair that a
//     pipeline may join (step 67.1, SPEC §27.13)
//   - resources: makes the GPU device over the renderer's context and runs resourcetest on it (a
//     texture of every format and kind, a buffer of every usage, a sampler), with the GL errors
//     after each call, the features and the limits (step 67.3, SPEC §27.13)
//   - scenes: runs the scenes of explicit/devicetest on the GPU device over the renderer's context,
//     with the GL errors that the device logged after its submissions (step 67.4, SPEC §27.13)
//   - gpuloss: starts a read on the GPU device, loses the context, tells the device (Lose), reports
//     what the read and Begin got, has the context restored and draws a scene of devicetest on a
//     new device over it (step 67.5, SPEC §27.13)
//   - gpuapi: runs package gpu over the GPU device that the renderer opens at its first frame: a
//     triangle read back, the loss of the context, the calls on the lost device, the device opened
//     after the restoration, and a leak (step 67.6)
//   - texture: draws the texture layers of step 30.5 (8-bit, BGRA, half float) with the renderer and
//     its GPU device, and compares each frame with the software renderer's (step 67.6)
//   - viewport3d: draws the scenes of internal/scenetest through package gpu on the renderer's GPU
//     device, posts each picture as a PNG for the test to compare with the goldens of viewport3d, and
//     makes the pick checks (steps 67.7 to 67.9)
//   - partial: draws the frames of gputest.PartialFrames with a renderer that draws only what changed (RendererOpts.Partial) and
//     with one that draws each frame whole, on two canvases, with the context of the first lost and restored halfway, and reports
//     the frames whose pixels differ (step 73.1)
//   - scroll: partial with the frames of gputest.ScrollFrames, a list that scrolls, in which the renderer that draws by parts moves
//     the kept commands of the rows and the pixels of the last frame, and the one that draws whole frames flattens every picture
//     (step 73.2)
//   - choose: runs a small Material app through the engine and reports the kind of context its
//     canvas ended up with, and what RunApp returned (the query parameter "poison" makes
//     getContext("webgl2") answer null, as a browser without WebGL 2 does)
//   - restore: the same app, with the context lost and restored while it is idle, counting the
//     animation frames that were asked for
//   - viewrestore: an app with a gpu.View, with the context lost and restored: the view's OnDispose
//     and OnInit, and its frames on the new device (step 67.6)
//
// It only does something on the web; elsewhere it says so and exits. It is built by the tests with
// the web build tool (webtool.Build), not run by hand.
//
// Flutter: no counterpart
package main
