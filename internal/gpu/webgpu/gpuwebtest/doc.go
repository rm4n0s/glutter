// Command gpuwebtest is the program of the browser tests of the WebGPU renderer (step 21.5,
// SPEC §9.5, §17). The query parameter "mode" says what it does, and it posts what it saw to the
// test server as a result of kind "gpuweb":
//
//   - parity: draws every proof scene with the explicit renderer over WebGPU, reads the frame
//     back (a read that finishes in a later task) and compares it with the software renderer's,
//     in the same program; the snapshot (soft) is compared too, and the browser's validation
//     errors are collected
//   - unavailable: makes WebGPU fail in each of the ways it can (no navigator.gpu, no adapter, no
//     device, a rejected shader, an adapter that draws on the CPU, no answer in time) and asks for
//     swapchains that cannot be made, and reports the tags and routes
//   - issue: runs the reproduction of a reported issue (internal/issues, the query parameter "issue"):
//     atlas-full with the explicit renderer, and software-adapter, which runs a small Material app
//     through the engine and reports the renderer that the page ended with, the browser's adapter and
//     the engine's log (step 67.10), and view-children, which runs an app with a 3D view whose overlays
//     come and go (step 68.1)
//   - loss: destroys the GPUDevice under a running renderer, twice, and reports what the renderer
//     did: the first loss is recovered on a device that was asked for without waiting, the second
//     within ten seconds ends the frame with GPUDeviceLost
//   - gpuapi: runs package gpu over the WebGPU device: a triangle drawn into a texture and read back,
//     GPUDevice.destroy() under the app (the OnLost functions, the errors of the calls on the lost
//     device), a triangle on the device that replaces it, and the leak report at the end
//   - viewport3d: draws the scenes of internal/scenetest (the 3D view, step 30.9) through package gpu and posts each
//     picture as a PNG, for the test to compare with the goldens of viewport3d
//   - choose: runs a small Material app through the engine and reports the kind of context its
//     canvas ended up with and what RunApp returned (the query parameter "poison" hides
//     navigator.gpu, and "poisongl" makes getContext("webgl2") answer null)
//   - calls: runs the scene of 2,000 texts of docs/BENCHMARKS.md, whose only change is a bar above them, through the
//     engine, and reports what a steady frame asks of JavaScript: the calls into it, the calls of the WebGPU API, the
//     objects made and the bytes written (step 83.4)
//   - partial, scroll: draws the frames of gputest.PartialFrames (or of a list that scrolls) with a renderer that draws
//     only what changed and with one that draws every frame whole, and reports the frames whose pixels differ (step 83.4)
//
// It only does something on the web; elsewhere it says so and exits. It is built by the tests with
// the web build tool (webtool.Build), not run by hand.
//
// Flutter: no counterpart
package main
