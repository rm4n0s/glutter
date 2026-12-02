

## 67.7 The 3D view on WebGL: the CAD paths and `examples/cad`

- **Date:** 2026-12-02
- **Branch:** feat/step-67.7-viewport3d-webgl
- **Summary:** every scene of `viewport3d` without a PBR material draws on the WebGL device as on the others, picking works, and `examples/cad` runs on WebGL 2 (Firefox, and Chromium with `?GLUTTER_RENDERER=webgl`), as SPEC §27.13 says ("`viewport3d` on a compatibility device", and the new "Decided in step 67.7").
  - **No change in `viewport3d` was needed.** The tests of `viewport3d` and `examples/cad` that draw run on the full and on the compatibility recording device (`eachDevice` in `viewport3d/devices_test.go`, `anchored_internal_test.go` and `examples/cad/cad_test.go`; `newGPUTester` and the rigs take the device). On the compatibility device no CAD path broke a rule of §27.13; only the PBR draws fail (`vs_pbr` reads storage buffers, so it has no GLSL), and those tests are skipped by name (`storageTests`: 2 for step 67.8, 11 tests and cases for step 67.9).
  - **`internal/scenetest`** has the case `depth-plates`: two unlit plates 1 mm apart, 10 m from the camera, at a slant, with the near plane that `examples/cad` starts with (52.775 mm, measured) and a `Depth24PlusStencil8` target. Its golden was made on Vulkan with lavapipe and looked at: the red plate hides the blue one, which shows as a frame around it.
  - **The page app** has the mode `viewport3d` (the scenes without a PBR material and the pick checks on the renderer's GPU device), and its `doc.go` lists the modes of step 67.6 too.
  - **`examples/cad`:** the comment at the top and the fallback text name WebGL 2 (and Metal), and `GLUTTER_RENDERER` lists `webgl`.
- **Main files:** `viewport3d/devices_test.go` and the tests of `viewport3d`; `internal/scenetest/scenes.go`, `viewport3d/testdata/goldens/depth-plates.png`; `internal/gpu/gles/glwebtest/viewport3d_js.go`, `run_js.go`, `doc.go`; `internal/gpu/gles/browser_test.go`; `examples/cad/main.go`, `cad_test.go`; `examples/web_browser_test.go`; `docs/SPEC.md` §27.13; `docs/MANUAL-CHECKS.md`.
- **Tests:** no Flutter test was ported (Flutter has no 3D view).
  - **`viewport3d` and `examples/cad`, on both recording devices:** 74 tests run twice; on the compatibility device 65 pass and 19 runs are skipped for the PBR materials. The benchmarks keep the full device.
  - **Browser, in Chromium (ANGLE on Vulkan, RADV) and Firefox:**
    - `TestBrowserViewport3DScenesOnWebGL`: the 22 scenes without a PBR material, each within `gputest.ScenesTolerance` of its golden (the worst, `section-torus`: 37 pixels more than 8 levels apart, 17 more than 32, 11 more than 96, in Chromium; every other scene has at most 10 pixels more than 8 levels apart); every pick check of `scenetest.PickChecks` (points, lines, a mesh of points, rectangles, a part far from the origin); and in `depth-plates` no pixel inside the nearer plate shows the farther one.
    - `examples`' `TestBrowserThe3DExamplesDrawOnWebGL` is a table and has `cad` (`GLUTTER_DEV_CAD=proof`): at least 1,000 colored pixels in the view (2,274 measured; the fallback has none), and the WebGL 2 frames against the WebGPU frame within gpu-triangle's tolerance (Chromium within 1 level; Firefox 4 pixels more than 8 levels apart, 2 more than 32, at most 89).
  - **The new case elsewhere:** `depth-plates` matches its golden on Vulkan with lavapipe (display), WebGPU in Chromium (`TestBrowserViewport3DScenes`), Direct3D 12 under Wine (`TestWineScenesAgainstTheirGoldens`) and the Android emulator (`TestVulkanDrawsTheScenesOfThe3DView`).
  - Every existing test passed unchanged.
- **Checks:** gofmt, `go vet ./...`, `golangci-lint run` (also Windows amd64 and arm64, with and without `glutter_wine`), the race tests in both modes, `CGO_ENABLED=0` build and test, errcheck, apicheck, uintptrcheck, the wasm build, vet and unit tests in both modes, `scripts/check-android.sh`, the Windows builds, vet and unit tests under Wine in both modes: all pass. The browser suites of `gles` and of the 3D examples, and the display tests of `viewport3d` and `examples/cad`, pass too.
- **Proof:** `67.7-cad-webgl.png` (method D, Firefox, WebGL 2, 1100x680, `GLUTTER_DEV_CAD=proof`): the built-in part shaded with edges, cut by the X plane with its cap, the boss picked, the grid, the axes and the view cube, as in `30.13-cad-web.png`. **Manual checks:** `docs/MANUAL-CHECKS.md` § 67.7 (orbit, pan and zoom in the owner's Firefox and in Chrome with WebGL 2; a click selects the piece under the pointer).
- **Deviations and follow-ups:**
  - The proof shows the built-in part in the state of the proof pictures (`GLUTTER_DEV_CAD=proof`), not the sample gear, so that it compares with the proofs of step 30.13.
  - `depth-plates` showed no z-fighting, so the owner was not asked about `EXT_clip_control`.
  - The near plane of `depth-plates` is a number measured from `examples/cad` (`cadNear`); a change of the example's camera does not change it.
