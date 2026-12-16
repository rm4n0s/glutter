# Glutter: Implementation guide

This file breaks the milestones in `docs/SPEC.md` §18 into small steps. Each step is one unit of work for one coding agent session. Work goes strictly top to bottom. Every finished step is recorded in `docs/IMPLEMENTED.md`.

**Who this is for**: coding agents (and humans) implementing Glutter. You don't need to read the whole file; you need the Rules below and the one step you're doing.

---

## Rules

### Before you start a step

1. **Find your step.** It's the first step in this file that has no entry in `docs/IMPLEMENTED.md`. Do only that step. Never work on two steps at once, and never skip ahead.
2. **Read, in this order:**
   1. `CLAUDE.md`, all of it.
   2. The whole step in this file.
   3. Every section of `docs/SPEC.md` listed under **Read**.
   4. The Flutter files listed under **Port from**. They're under `reference/` (created by step 0.2). If `reference/` is missing, run `scripts/fetch-reference.sh`.
3. **Create the branch.**
   ```sh
   git switch main && git pull --ff-only
   git switch -c feat/step-<id>-<slug>     # e.g. feat/step-6.5-multi-child-render-objects
   ```

### While you work

4. **Do exactly the step's Tasks.** Don't do work that belongs to a later step, even if it looks easy. If a later step will need a hook, leave only a comment: `// TODO(step 9.2): ...`.
5. **Follow CLAUDE.md.** In particular: `rm4n0s/errors` v0.3.1 for every error, used the way its `AI_GUIDE.md` says (the "Errors" rules below), the Version 2 constructors (SPEC §12), no cgo and the purego rules (SPEC §8.1), and doc comments ending in `// Flutter: <file> <Symbol>`.
6. **Port, don't invent.** When Flutter has the behavior, port Flutter's algorithm, defaults and edge cases from `reference/flutter`. Port the relevant cases from the test files listed under **Tests** as table-driven Go tests. In `docs/IMPLEMENTED.md`, say how many test cases you ported.
7. **Stop and ask the user** when any of these happens:
   - the step is ambiguous
   - the spec looks wrong or contradicts Flutter
   - a tool is missing (give the exact install command, e.g. `sudo dnf install sway grim`)
   - a new dependency seems necessary
   - something needs `sudo`
   - a check still fails after a real attempt to fix it

   Never weaken or delete a test, skip a check, or mark a step done just to get unblocked.

**Processes you start.** Every compositor, browser, Wine instance or app you start for a test, a proof or a check is stopped when you are done with it: run it under `timeout -k`, in its own process group, and stop it from `t.Cleanup` or `defer` in Go code. Wine is started under `timeout -k` with `ulimit -c 1` (so that a crash never reaches the system's crash reporter, ABRT), on a headless Xvfb, and stopped with `wineserver -k` (never `wineserver -w`: `winedevice` stays alive); `scripts/wine-exec.sh` and `internal/winetest` do this. Before you finish a step, check with `pgrep -a` that nothing you started is still running (no `wine`, `wineserver`, `winedevice`, `Xvfb`, `explorer.exe`). The user works on this desktop and sees every stray window.

**Errors.** `github.com/rm4n0s/errors` is used to the fullest, as its `AI_GUIDE.md` says. This is a requirement of the project owner, not a style choice. It is in the module cache, so reading it is allowed: `$(go env GOMODCACHE)/github.com/rm4n0s/errors@v0.3.1/AI_GUIDE.md` (347 lines; v0.2.0 until Glutter 1.17.13). Read all of it before you write or change code that makes, returns, logs or tests an error, and again after the dependency moves to a new version (then also read the library's `errors.go` for changed signatures). The rules, with the guide's numbers (SPEC §14.4 has the same list with the reasons):
- **R1.** `errors.New(tag, message, metadata...)` always has a tag and a message. A tag names one thing a function cannot do.
- **R2.** Metadata is given in one call, as alternating `"key", value` pairs, with string keys: to `errors.New` itself, and after `NewErr` or `NewErrf` (which take no metadata) in exactly one `SetMetadata`. A later `SetMetadata` is only for data that becomes known in another function. `RemoveMetadata` and `SetMessage` exist for the rest.
- **R3.** An error is tagged once, where it first appears. An error from a function of this module is returned as it is (`return err`): no `NewErr`, no `NewErrf("... %w")`, no `fmt.Errorf`, no new tag on the way up. An error from outside the module (the standard library, purego calls, godbus, go-text, `x/image`) is tagged where it first appears with `errors.NewErr`, so a function of this module never returns an untagged foreign error. A failure the code detects itself is `errors.New`.
- **R4.** The constructor is called in the function that fails, never in a helper that builds and returns the error (the helper would be a frame in the route). A table that turns a C error code into a tag with a switch (`vkError`) is the one accepted exception, listed with its reason in `cmd/glutter-gen/errcheck.allow`; an exported function or method is not a helper.
- **R5.** A tag is a constant declared next to the code that produces it (`const tagX = "X"` at the end of the file that makes the error, exported as `TagX` with a doc comment when another package matches on it). Code branches on `appErr.Tag == pkg.TagX` or `errors.Is(err, sentinel)`, never on a string literal or on `Error()` or `Message`. A sentinel is a struct literal, `&errors.Error{Tag: TagX}`, never a package-level `errors.New`. A tag built at run time from a prefix (a widget's name in a debug check) stays an expression and is listed in `errcheck.allow`.
- **R6.** Import only `github.com/rm4n0s/errors` (it re-exports `Is`, `As`, `Unwrap` and `Join`). When something else of the standard library's `errors` is needed (`ErrUnsupported`), import it as `stdErrors "errors"`.
- **R7.** Work whose error leaves its goroutine (a result channel or struct, a worker thread, a job of a pool, a function posted to the UI thread while the caller waits) is handed off through `errors.Async`: `work := errors.Async(func() error { return s.load() })` in the goroutine that starts the work (for a pool or a queue, where the job is submitted), and `work()` in the goroutine that does it. The function returns its error, and a value it produces is assigned from inside the closure; the route then reads as if the function had been called directly. Never call `Async` inside the goroutine. When one error goes to several goroutines (a cache that answers every waiter), the `Async` is around the part that makes the error, not around the cache: the first `Async` that an error returns through sets its route. Errors of several goroutines are combined with `errors.Join` and read back with `errors.All`. `errors.AsyncRecover` is not used for the panics of app code, which keep the recovery points of SPEC §14.2. Work that a `State` starts, whose error is logged or shown, is started with `State.GoErr(fn, done)` (1.17.14), which calls `errors.Async` itself and gives the error to `done` on the UI thread (an error that `done` cannot get, because it is nil or the state was disposed, is reported as `GoErrUndelivered` unless it is the cancellation of the state's context, 1.17.15); a goroutine that is not started by a State keeps the rule above. A goroutine that only logs its own errors needs nothing. SPEC §14.4 ("Decided in 1.17.13") lists where the module does this and what it leaves alone.
- **Logging.** An error is logged with `slog` as the attribute `"err"`: `logger.Error("...", "err", err)`. `*errors.Error` is an `slog.LogValuer`, so the entry has `Tag`, `Message`, `Route`, `OriginalErr`, `Metadata` and `StackFrames`, and a test replays it through `errors.ErrorJson` and `errors.FromJson`. Code does not call `ToJson` or `json.Marshal` on an error to log it.
- **Tests.** Every tag has a test that asserts the path with `HasRoute("Outer->Inner.Tag")` (the entry function you call, down to the tag), and the metadata when it matters. Function names in a route are written the way the guide says: `Type.Method`, no package names, and no frames of the Go runtime. An error that crosses a goroutine through `errors.Async` is tested with the whole route, from the function that started the work.
- `go run ./cmd/glutter-gen errcheck -allow cmd/glutter-gen/errcheck.allow` checks R2 to R6, the logging rule and, of R7, that `Async` is not called inside the goroutine, over the whole module (SPEC §14.4). A new violation is fixed, or accepted in that file with a reason.

### Finishing a step

8. **The standard checks must all pass.** Run them from the repo root:
   ```sh
   test -z "$(gofmt -l .)"
   go vet ./...
   golangci-lint run
   go test -race -timeout 30m ./...
   go test -race -timeout 30m -tags debug_mode ./...  # the tests in both modes: a plain build is a release build (SPEC §12.9); the leak tests need more than 10 minutes a package under -race
   CGO_ENABLED=0 go build ./...
   CGO_ENABLED=0 go test ./...
   go run ./cmd/glutter-gen errcheck -allow cmd/glutter-gen/errcheck.allow   # from step 24.1 on
   GOOS=js GOARCH=wasm go build ./...    # from step 19.1 on
   GOOS=js GOARCH=wasm go vet ./...      # from step 19.1 on
   scripts/test-wasm.sh                  # from step 19.1 on
   scripts/test-wasm.sh -tags debug_mode # and in a debug build
   scripts/check-android.sh              # from step 25.1 on: build and vet for android/arm64 and android/amd64
   GOOS=windows GOARCH=amd64 go build ./...   # from step 28.1 on
   GOOS=windows GOARCH=amd64 go vet ./...     # from step 28.1 on
   GOOS=windows GOARCH=arm64 go build ./...   # from step 28.1 on (build only: there is no arm64 Wine here)
   scripts/test-windows.sh               # from step 28.1 on: the unit tests of the packages that build for Windows, under Wine
   scripts/test-windows.sh -tags debug_mode   # and in a debug build
   ```
   **On a Mac** (from step 33.1 on; the Mac has no Wine, no headless Wayland and no Linux display), run instead:
   ```sh
   test -z "$(gofmt -l .)"
   go vet ./...
   golangci-lint run
   go test -race -timeout 30m ./...
   go test -race -timeout 30m -tags debug_mode ./...  # the tests in both modes: a plain build is a release build (SPEC §12.9); the leak tests need more than 10 minutes a package under -race
   CGO_ENABLED=0 go build ./...
   CGO_ENABLED=0 go test ./...
   go run ./cmd/glutter-gen errcheck -allow cmd/glutter-gen/errcheck.allow -skip-android   # drop -skip-android when ANDROID_HOME is set
   go run ./cmd/glutter-gen uintptrcheck -allow cmd/glutter-gen/uintptrcheck.allow
   GOOS=darwin GOARCH=amd64 go build ./...
   GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./... && GOOS=linux GOARCH=amd64 go vet ./...
   GOOS=js GOARCH=wasm go build ./... && GOOS=js GOARCH=wasm go vet ./...
   scripts/test-wasm.sh                  # needs Node
   scripts/test-wasm.sh -tags debug_mode # and in a debug build
   GOOS=windows GOARCH=amd64 go build ./... && GOOS=windows GOARCH=amd64 go vet ./... && GOOS=windows GOARCH=arm64 go build ./...
   GOOS=windows golangci-lint run        # amd64 and arm64, with and without --build-tags glutter_wine
   scripts/check-android.sh              # when ANDROID_HOME is set; otherwise say it was skipped
   scripts/check-ios.sh                  # from step 35.1 on
   ```
   `scripts/test-windows.sh`, the Wine tests, the Linux display tests and the emulator tests are not run on a Mac: the step says so in `docs/IMPLEMENTED.md`, and the owner runs the full list above on the Linux machine before the milestone is published (SPEC §21). Display tests of a darwin step run on the Mac: `go test -race -tags 'glutter_display debug_mode' <packages>` (SPEC §29.13).
   If the step lists **Simulator tests**, run them too: `go test -p 1 -tags 'glutter_ios debug_mode' <packages>` (SPEC §30.11; the harness suites run as debug builds, whose hooks they drive). They boot the Simulator of `.ios-test/` themselves and shut it down.
   If the step lists **Display tests**, run them too: `go test -race -tags 'glutter_display debug_mode' <packages>`. They run under a headless compositor (step 1.5) unless the step says otherwise.
   If the step lists **Browser tests**, run them too: `go test -tags 'glutter_browser debug_mode' <packages>` (SPEC §17).
   If the step lists **Device tests**, run them too: `go test -tags 'glutter_android debug_mode' <packages>` (SPEC §24.13). They start the emulator themselves and stop it; run them one package at a time (`-p 1`), since one emulator needs 2–4 GB of memory.
   If the step lists **Wine tests**, run them too (SPEC §25.13). Tests that run inside Wine: `GOOS=windows go test -tags 'glutter_wine debug_mode' -exec "$PWD/scripts/wine-exec.sh" -p 1 <packages>`; host-side tests that start Wine themselves (`internal/winetest`, `cmd/glutter-windows`, `examples`): `go test -tags 'glutter_wine debug_mode' -p 1 <packages>`. They start Xvfb and Wine themselves and stop them (`wineserver -k`); the tests of different packages share one prefix, so run one package at a time.
9. **Proof images.** Only when the step has a **Proof** item:
   - Produce exactly the images it lists, in `docs/implemented-proof-images/`, named `<id>-<name>.png` (e.g. `6.6-rendering-tour.png`).
   - Use the method it names (A to F, see below).
   - **Open every image with your image-viewing tool** (the Read tool shows images) and check that it shows what **Proof** describes. If it doesn't, fix the code. The step isn't done.
   - Never draw, edit, crop or generate a proof image any other way, and never reuse an older image.
10. **Record the step.** On the step branch, add an entry to `docs/IMPLEMENTED.md`, using the format at the top of that file. Embed the proof images.
11. **Commit on the step branch.** Use one commit per step, with the message `Step <id>: <imperative summary>`:
    ```sh
    git add -A && git commit -m "Step 6.5: Add multi-child render objects"
    ```
12. **Merge every finished step into the local `main` right away; publish to GitHub only a finished milestone** (the owner's rule of 2026-10-27; until then every step was pushed).
    - A step counts as finished when its commit is on the local `main` with its tag. Merge before you start the next step, and never leave a finished step only on its branch.
    - Merge only after rules 8–11 are complete: checks green, proof verified, `IMPLEMENTED.md` entry committed.
    ```sh
    git switch main
    git merge --ff-only feat/step-6.5-multi-child-render-objects
    git tag -a step-6.5 -m "Step 6.5: Add multi-child render objects"
    git branch -d feat/step-6.5-multi-child-render-objects
    ```
    - **Tag every finished step** with an annotated tag `step-<id>` (the step's id as in this file) on its commit on `main`. If the tag already exists, stop and tell the user; never move or delete a tag.
    - **Give every milestone a version.** Create an annotated `v<major>.<minor>.<patch>` tag on the same commit as its final `step-<id>` tag, even for a milestone with no release step. Check local and remote release tags first. Use the version specified by the owner or the plan. Otherwise reuse the version already assigned to this commit or increment the patch number of the latest stable version. For example, M92 followed `v1.28.5`, so `v1.28.6` and `step-92.7` point to the same commit. Never move or delete a tag. If a version tag already exists, verify that it is annotated and points to the intended commit. Stop and report any conflict.
    - **Publish the milestone** only after all step tags and the version tag are ready. Run `git push --atomic --follow-tags origin main` to publish them together. Verify `git ls-remote origin refs/heads/main` and `git ls-remote --tags origin` against the local refs. Each annotated tag's `^{}` entry must match its step commit. The milestone is finished only when the remote `main`, final step tag and version tag all resolve to the same commit and all earlier step tags are verified.
    - Tag releases without asking for confirmation, including when an older release step says to ask. For a patch release outside a milestone, create its annotated version tag on the closing fix commit and publish it when the version is finished.
    If `--ff-only` fails, rebase the step branch onto `main`, run the standard checks again, and retry. If the push of a milestone is rejected or fails (authentication, network), retry; if it still fails, stop and tell the user.
13. **Report to the user.** Give the step id, a two-line summary, the check results, the proof image paths, and the commit hash now on `main`. When publishing a milestone, include its verified version tag.

**Default "Done when".** A step without a **Done when** line is done when its Tasks are complete, its **Tests** are ported and passing, its **Display tests** pass, its **Proof** images are verified, and the standard checks pass.

### Proof methods

| Method | Use it for | How |
|---|---|---|
| **A. Software render** | drawing and layout before real apps exist | `go run ./cmd/glutter-proof -scene <name> -o docs/implemented-proof-images/<file>.png`. The tool comes from step 2.6. Scenes are registered in `internal/proof/scenes.go`, and a step that uses method A adds its scene there |
| **B. App self-capture** | anything drawn inside an app window | Run the example with `GLUTTER_SCREENSHOT=docs/implemented-proof-images/<file>.png`, and optionally `GLUTTER_SCREENSHOT_AFTER=500ms` for mid-animation shots. The app saves its own window content and exits (from steps 1.6 and 7.4). If `WAYLAND_DISPLAY` is set, run it in the user's session; otherwise use `scripts/headless-wayland.sh -- <command>` (step 1.5) |
| **C. Desktop capture** | things outside the app's surface: several windows, server-side decorations | `scripts/screenshot-headless.sh <file.png> -- <command...>` runs the command in a headless sway session and captures the whole output with `grim` (step 1.5) |
| **C (user desktop)** | things only a real desktop shows: GNOME/libdecor title bar, tray icon in a panel, notification bubble, portal dialog | Ask the user to run the command given in the step and save a screenshot at the given path. Then view and verify the image yourself |
| **D. Browser capture** (from step 21.1) | anything drawn by an app on the web | `go run ./cmd/glutter-web shot -browser chromium\|firefox [-renderer r] -o docs/implemented-proof-images/<file>.png <package>`: builds the app for js/wasm, opens it in a headless browser with a temporary profile, and saves the frame the app reads back and posts (SPEC §23.8). `GLUTTER_DEV_*` values are given as URL query parameters with `-query` |
| **E. Android capture** (from step 25.3) | anything drawn by an app on Android | `go run ./cmd/glutter-android shot [-avd glutter-37] [-renderer r] [-env GLUTTER_X=v]... -o docs/implemented-proof-images/<file>.png <package>`: builds the APK, starts the emulator if no device is given, runs the app with `GLUTTER_SCREENSHOT=1` and pulls the frame the app saved (SPEC §24.13). `-screen` captures the device's whole screen instead (status bar, keyboard, notifications). The emulator is stopped afterwards |
| **F. Wine capture** (from step 28.2) | anything drawn by an app on Windows | `GOOS=windows go build -o <app>.exe <package>`, then `GLUTTER_SCREENSHOT=docs/implemented-proof-images/<file>.png scripts/wine-exec.sh ./<app>.exe`: the app saves its own frame under Wine on a headless Xvfb and exits (SPEC §25.13); from step 28.14 `go run ./cmd/glutter-windows shot -o <file.png> <package>` does both. For what lies outside the app's window (the tray, a dialog, several windows), `scripts/wine-screenshot.sh <file.png> -- <command...>` saves the root window of the Xvfb. Wine's fonts, its DXGI and its dialogs are not Windows', so a proof shows that the app draws, not what a PC's screen looks like; that is the manual checks |
| **G. macOS self-capture** (from step 33.2) | anything drawn by an app on macOS | `go run ./cmd/glutter-macos shot -o docs/implemented-proof-images/<file>.png <package>`: runs the app on the Mac with `GLUTTER_SCREENSHOT`, and the app saves its own frame and exits (SPEC §29.13); no screen-recording permission is needed. What is outside the app's view (the menu bar, the tray, a banner) is method C (user desktop) |
| **H. iOS Simulator capture** (from step 35.2) | anything drawn by an app on iOS | `go run ./cmd/glutter-ios shot [-device iphone\|ipad] -o docs/implemented-proof-images/<file>.png <package>`: builds for the Simulator, runs the app with `GLUTTER_SCREENSHOT=1` in the private device set and copies the frame it saved; `-screen` takes `simctl io screenshot` for the status bar and the keyboard (SPEC §30.11) |

### Examples

- Public examples live in `examples/<name>/main.go` and use **only public packages**, the way an app would.
- Early development examples (milestones 1–4, before the public API exists) live in `examples/dev/<name>/` and may use `internal/` packages.
- Every example starts with a comment saying what it shows and how to run it (`go run ./examples/<name>`).
- An example step is done only when the example runs, its proof image is verified, and the standard checks pass.
- To reach a specific state for a proof screenshot (a page, a tab, an open menu, a number of taps), an example may read `GLUTTER_DEV_*` environment variables. It reads them **only in debug builds** (`foundation.DebugMode`), and lists them in its header comment.

---

## Milestone overview

| Milestone (SPEC §18) | Steps | Examples |
|---|---|---|
| M0 Skeleton | 0.1–0.3 | |
| M1 Platform core | 1.1–1.10 | `dev/window`, `dev/input` |
| M2 `ui` engine + software renderer | 2.1–2.10 | |
| M3 GLES renderer | 3.1–3.7 | `dev/canvas-tour` |
| M4 Text | 4.1–4.4 | `dev/text-tour` |
| M5 foundation, scheduler, physics, gestures | 5.1–5.6 | |
| M6 painting, rendering, semantics | 6.1–6.7 | |
| M7 widgets core, `gluttertest` | 7.1–7.9 | `layout`, `custompaint` |
| M8 animation | 8.1–8.4 | `animations` |
| M9 scrolling | 9.1–9.4 | `scrolling` |
| M10 navigation, services, focus | 10.1–10.7 | `navigation` |
| M11 text editing, IME, clipboard | 11.1–11.7 | `editor` |
| M12 Material foundation | 12.1–12.5 | `counter` |
| M13 Material components | 13.1–13.11 | `gallery` |
| M14 desktop windowing, Wayland quality | 14.1–14.8 | `multiwindow` |
| M15 D-Bus services | 15.1–15.5 | `tray` |
| M16 accessibility | 16.1–16.2 | |
| M17 effects and performance | 17.1–17.4 | |
| M18 1.0 | 18.1–18.3 | |
| M19 Portability groundwork (1.1) | 19.1–19.3 | |
| M20 Vulkan renderer | 20.1–20.7 | |
| M21 Web | 21.1–21.8 | the examples on the web |
| M22 Fonts and trees for code editors (1.2, 1.4) | 22.1–22.11 | |
| M23 Windows for tray apps | 23.1 | `tray` |
| M24 Errors to the fullest (`rm4n0s/errors` v0.2.0; v0.3.1 from Glutter 1.17.13, outside the steps) | 24.1 | |
| M25 Android platform (1.6) | 25.1–25.12 | `dev/android-hello`, `dev/android-services`; the examples on the emulator |
| M26 Android behaviors of the framework, and 1.6 | 26.1–26.6 | every example but `multiwindow` and `tray` on Android |
| M27 Fixes for Emetos (1.7) | 27.1–27.11 | `multiwindow` |
| M28 Windows (1.8) | 28.1–28.19 | every example, `tray` and `multiwindow` included |
| M29 SVG images (1.9), and the fixes of 1.9.1 to 1.9.9 | 29.1–29.41 | `svg` |
| M30 3D and the GPU (1.10) | 30.1–30.14 | `gpu-triangle`, `cad` |
| M31 Games (1.11) | 31.1–31.12 | `game3d` |
| M32 The software renderer on Linux (1.12) | 32.1–32.4 | |
| M33 macOS (1.13) | 33.1–33.16 | every example on macOS, `tray` and `multiwindow` included |
| M34 Cupertino (1.14) | 34.1–34.10 | `cupertino` |
| M35 iOS (1.15) | 35.1–35.9 | every example but `multiwindow` and `tray` on the iOS Simulator |
| M36 Fixes (1.15.1), and the Linux run of 1.13 to 1.15.1 | 36.1–36.2 |
| M37 macOS and iOS gaps (after 1.15.1) | 37.1–37.4 | the counter on macOS | `game3d` (a pad), any other example (no pad is touched) |
| M38 Fixes found by the apps on macOS (1.16.1) | 38.1 | none | none |

The next performance work is [M92](#m92-linux-startup-memory-and-native-executable-size) (92.1–92.7, Linux), followed by [M93](#m93-native-size-and-font-checks-on-the-mac) (93.1, Mac).

---

## M0: Skeleton

### 0.1 Module and package layout
**Goal:** an empty but complete repository skeleton that passes all checks.
**Read:** SPEC §6.2, §20; CLAUDE.md "Layout".
**Tasks:**
1. `go mod init github.com/rm4n0s/glutter`, set `go 1.27`.
2. Create every package directory in SPEC §6.2: the public packages, `internal/...`, `cmd/glutter-gen`, `examples/`. Give each one a `doc.go` whose package comment states its purpose and the Flutter library it mirrors.
3. Add `third_party/flutter/LICENSE` (Flutter's BSD-3-Clause text; download it from `https://raw.githubusercontent.com/flutter/flutter/master/LICENSE`) and a `NOTICE` file at the root listing every row in SPEC §20.
4. Add `.golangci.yml` enabling the default linters plus `gofmt`, `govet`, `errcheck`, `staticcheck`, `revive` (exported doc comments).
5. Create `scripts/` (empty except a `README.md` listing the scripts to come).
**Done when:** the standard checks pass.

### 0.2 Reference sources
**Goal:** a pinned local copy of Flutter's sources for porting (SPEC §20).
**Read:** SPEC §20 "Reference sources"; CLAUDE.md "Porting from Flutter".
**Files:** `scripts/fetch-reference.sh`, `reference/VERSION` (git-ignored, written by the script).
**Tasks:**
1. Write `scripts/fetch-reference.sh` (bash, `set -euo pipefail`). It must:
   1. If `reference/VERSION` exists, check out exactly the commits recorded there. Otherwise clone the `stable` branch of `https://github.com/flutter/flutter`, using `--depth 1 --filter=blob:none --sparse`.
   2. Sparse-checkout these paths: `packages/flutter/lib`, `packages/flutter/test`, `engine/src/flutter/lib/ui` (the `dart:ui` sources), `dev/tools/gen_keycodes/data`, `LICENSE`, `version` (if present).
   3. Clone `https://github.com/material-foundation/material-color-utilities` (sparse: `dart`, `LICENSE`) into `reference/material-color-utilities`.
   4. Write `reference/VERSION` with both repositories' commit hashes and dates, plus Flutter's version string.
2. Run it. Then check that every sparse path exists. If one is missing (Flutter reorganizes sometimes), find it with `git -C reference/flutter ls-tree -r --name-only HEAD | grep <name>` and **ask the user** before changing the paths.
3. Confirm with `git status` that `reference/` is ignored.
**Done when:** the script runs twice in a row without errors (the second run uses `VERSION`), and the standard checks pass.

### 0.3 Code generator skeleton
**Goal:** `cmd/glutter-gen` with subcommands, wired to `go generate`.
**Read:** SPEC §6.2, §12.11; CLAUDE.md "Error handling".
**Tasks:**
1. `cmd/glutter-gen/main.go`: dispatch on the first argument to the subcommands `wayland`, `keys`, `reexport`, `copywith`, `icons`. Each one returns a tagged error `NotImplemented` for now. Keep `main.go` thin; put the subcommands in `cmd/glutter-gen/internal/<name>/`.
2. Add `github.com/rm4n0s/errors` to `go.mod` (its first use). Errors are printed with `ToJson()`, and the exit code is 1.
3. Add a table test for the dispatch (an unknown command gives the tagged error `UnknownCommand`, plus a route test).
**Done when:** `go run ./cmd/glutter-gen wayland` prints the `NotImplemented` error; the standard checks pass.

---

## M1: Platform core (Linux)

### 1.1 Platform interfaces and the fake platform
**Goal:** the internal contract between the engine and OS backends, plus a scriptable fake for tests.
**Read:** SPEC §6.3, §7 (only the geometry, pointer data and key data rows), §8.4.
**Files:** `ui/geometry.go` (`Offset`, `Size`, `Rect` only, the rest is in 2.1), `ui/pointer.go`, `ui/key.go` (data types only), `internal/platform/platform.go`, `internal/platform/fake/`.
**Tasks:**
1. Define the `ui` value types needed by the interface: `Offset`, `Size`, `Rect`, `ViewID`, `PointerData` (all fields from `engine/src/flutter/lib/ui/pointer.dart`), `KeyData` (from `key.dart`), `AppLifecycleState`.
2. Define `Platform`, `Window`, `Handler`, `WindowConfig`, `Display`, `Settings`, `Services`, `WindowState`, exactly as sketched in SPEC §6.3. Use placeholder types for things that come later (e.g. `TextInputState`) and mark them with a `// TODO(step X.Y)` comment.
3. Implement `internal/platform/fake`:
   - `Run` drives scripted events from a queue
   - `Post` works from any goroutine
   - `NewWindow` records configs
   - `Inject(event)` adds input
   - it has an inspectable log
4. Tests: `Post` from 100 goroutines arrives in order per goroutine; `Run` stops when `ctx` is cancelled.
**Done when:** the standard checks pass.

### 1.2 Library loader (purego)
**Goal:** one safe way to load C libraries and bind functions, used by every backend.
**Read:** SPEC §8.1 (all of it), §22; CLAUDE.md purego rules.
**Files:** `internal/platform/linux/dl/`.
**Tasks:**
1. Add `github.com/ebitengine/purego` to `go.mod`.
2. `dl.Open(names ...string) (*Lib, error)`: tries each name with `purego.Dlopen(RTLD_NOW|RTLD_LOCAL)`. If all fail, it returns `LibraryLoadFailed` with metadata `names` and `dlerror`.
3. `dl.OpenOverride(env string, names ...string)`: an absolute path in the environment variable wins (for `GLUTTER_EGL_LIBRARY`, `GLUTTER_GLES_LIBRARY`).
4. `(*Lib).Bind(fptr any, symbol string) error` wraps `purego.RegisterLibFunc`. A missing symbol gives `SymbolMissing` (metadata: library, symbol). `(*Lib).Has(symbol) bool` checks without failing.
5. Bind libc (`libc.so.6`): `malloc`, `calloc`, `free`, `strlen`. Add helpers `CString(string) uintptr`, `GoString(uintptr) string`, `Free(uintptr)`.
6. Add the callback registry `dl.Callback(fn any) uintptr` around `purego.NewCallback`. It counts callbacks and panics with tag `CallbackLimit` past 1,500, leaving a safety margin under purego's 2,000.
7. Add `dl.AssertLayout(t, name string, size uintptr, offsets map[string]uintptr, got any)`, a test helper for struct layout tests (SPEC §8.1 rule 3).
**Tests:** load libc; bind `strlen` and call it; route test for `LibraryLoadFailed` and `SymbolMissing`; the callback counter.
**Done when:** the standard checks pass (including `CGO_ENABLED=0 go test`).

### 1.3 Wayland protocol bindings generator
**Goal:** Go bindings for every Wayland protocol in SPEC §8.2, generated from XML.
**Read:** SPEC §8.1 "Wayland protocol bindings" and "Rules for calling C through purego", §8.2.
**Files:** `scripts/fetch-wayland-protocols.sh`, `internal/platform/linux/wayland/protocols/*.xml` + `VERSIONS`, `cmd/glutter-gen/internal/wayland/`, `internal/platform/linux/wayland/wl/` (generated output + runtime).
**Tasks:**
1. Write `scripts/fetch-wayland-protocols.sh`:
   - Find the latest release tags of `https://gitlab.freedesktop.org/wayland/wayland` and `.../wayland/wayland-protocols` with `git ls-remote --tags`.
   - Download `protocol/wayland.xml`, plus every protocol in the SPEC §8.2 tables: xdg-shell, xdg-decoration-v1, fractional-scale-v1, viewporter, cursor-shape-v1, tablet-v2, text-input-v3, primary-selection-v1, pointer-gestures-v1, xdg-activation-v1, presentation-time, xdg-toplevel-icon-v1, xdg-foreign-v2, xdg-dialog-v1, xdg-output-v1, idle-inhibit-v1, content-type-v1.
   - Write the tags and file list into `VERSIONS`.
2. In the generated **runtime** (hand-written, in `wl/`):
   - Bind `libwayland-client.so.0`: `wl_display_connect`, `wl_display_disconnect`, `wl_display_get_fd`, `wl_display_flush`, `wl_display_prepare_read`, `wl_display_read_events`, `wl_display_cancel_read`, `wl_display_dispatch_pending`, `wl_display_get_error`, `wl_display_get_protocol_error`, `wl_proxy_marshal_array_flags`, `wl_proxy_add_dispatcher`, `wl_proxy_destroy`, `wl_proxy_set_user_data`, `wl_proxy_get_user_data`, `wl_proxy_get_version`, `wl_proxy_get_id`.
   - Mirror `wl_interface`, `wl_message` and `wl_argument` in Go, with layout tests.
   - Install **one** dispatcher callback for all proxies. Its user data is an integer handle into a Go object table, **never a Go pointer**.
3. The **generator** (`glutter-gen wayland`) reads all the XML files and writes one `*_gen.go` per protocol:
   - a Go type per interface
   - typed request methods, which build a `[]wl_argument` in C memory and call `wl_proxy_marshal_array_flags`
   - an event handler struct of typed func fields (`OnConfigure func(width, height int32, states []uint32)`)
   - enum constants
   - the `wl_interface` tables, built in C memory at `init`
4. Add `//go:generate go run ../../../cmd/glutter-gen wayland` and run it.
**Tests:** generator golden test on a small test XML (in `testdata/`); layout tests; the generated code compiles under `CGO_ENABLED=0`.
**Done when:** the standard checks pass, and the generated files carry the "Code generated ... DO NOT EDIT." header.

### 1.4 Wayland connection and event loop
**Goal:** connect to a compositor, bind globals, and run the UI thread's event loop (SPEC §8.4).
**Read:** SPEC §8.2 (required protocols), §8.4.
**Files:** `internal/platform/linux/loop.go` (shared with X11), `internal/platform/linux/wayland/conn.go`, `scripts/headless-wayland.sh`.
**Tasks:**
1. Event loop (`linux/loop.go`):
   - `epoll` on the display fd, an `eventfd` (for `Post`) and a `timerfd` (for timers), using the `syscall` package
   - `runtime.LockOSThread()` in an `init` of `internal/platform`
   - `Post(fn)` is safe from any goroutine and wakes the loop
2. Wayland reading follows the `prepare_read` / `poll` / `read_events` / `dispatch_pending` pattern, with a flush before every wait.
3. Registry: bind the required globals at the versions listed in SPEC §8.2. A missing required global gives `WaylandProtocolMissing` (metadata: interface). Record the optional globals that are present.
4. Errors: a failed connect gives `WaylandConnectFailed`. A protocol error ends `Run` with `WaylandProtocolError` (interface, id, code).
5. `scripts/headless-wayland.sh -- <cmd>` starts a headless compositor and runs the command with `WAYLAND_DISPLAY` set to it, then stops it:
   - prefer `sway` with `WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1`
   - fall back to `weston --backend=headless`
   - if neither exists, print the install command (`sudo dnf install sway grim weston`) and exit 2
**Tests:** unit tests for the loop (`Post` ordering, timers); **Display tests**: connect to the headless compositor, list globals, assert that the required ones are present.
**Done when:** the standard checks pass; the display tests pass under `scripts/headless-wayland.sh`.

### 1.5 First Wayland window (shared-memory buffer)
**Goal:** a mapped `xdg_toplevel` filled with a solid color through `wl_shm`, before any GPU code exists.
**Read:** SPEC §8.2, §8.7 (properties), §8.11 "Lifecycle and correctness".
**Files:** `internal/platform/linux/wayland/window.go`, `scripts/screenshot-headless.sh`, `examples/dev/window/main.go`.
**Tasks:**
1. Create `wl_surface` → `xdg_surface` → `xdg_toplevel`. Set the title and the app id **before** the first commit.
2. Handle `configure`: store the size and states (maximized, fullscreen, activated, suspended, ...), then `ack_configure`. `close` calls `Handler.OnCloseRequest`.
3. Request server-side decorations through `zxdg_decoration_manager_v1` when it's available.
4. Draw a solid-color buffer: `memfd_create` + `ftruncate` + `mmap` (via `syscall`), then `wl_shm_pool` → `wl_buffer`. Re-create it on resize.
5. Write `scripts/screenshot-headless.sh <out.png> -- <cmd...>`: start headless sway (as in 1.4), run the command, wait until a window is mapped (poll `swaymsg -t get_tree`, max 10 s), run `grim <out.png>`, then stop everything.
6. `examples/dev/window`: open a 640×400 window titled "Glutter dev window", filled with `#6750A4`, which closes on the close request.
**Display tests:** the window maps, a configure is received, and the close request ends `Run`.
**Proof:** C, `1.5-shm-window.png`: a purple 640×400 rectangle (the window) on sway's background.
**Example:** `examples/dev/window` (shm version).

### 1.6 EGL and GLES on Wayland, and self-capture
**Goal:** a GLES 3.0 context rendering into the window, paced by frame callbacks; plus the `GLUTTER_SCREENSHOT` capture used by proof method B.
**Read:** SPEC §8.1 (EGL rows, lookup rules), §8.11 "Frame pacing", "GPU drivers", §9.1 first bullets.
**Files:** `internal/gpu/gles/egl.go`, `internal/gpu/gles/gl.go` (only the functions needed now), `internal/platform/linux/wayland/egl.go`, `internal/engine/screenshot.go`.
**Tasks:**
1. Load `libEGL` and `libGLESv2` with `dl.OpenOverride`.
   - `eglGetPlatformDisplay(EGL_PLATFORM_WAYLAND_KHR, wl_display)`, then `eglInitialize`.
   - Choose a config with RGBA8, `EGL_OPENGL_ES3_BIT` and a window surface. None gives `EGLNoConfig`.
   - Create an ES 3.0 context (failure gives `GLES3Unsupported`) and query `GL_VERSION`.
2. Bind `libwayland-egl.so.1`: `wl_egl_window_create`, `_resize`, `_destroy`. Create the EGL window surface.
3. `eglSwapInterval(0)`. Render only on `wl_surface.frame` callbacks: request the next callback before each swap.
4. Render: `glClearColor(#6750A4)`, `glClear`, `eglSwapBuffers`. On configure, resize the egl window and render **before** `ack_configure` + commit (§8.11 "Resizing").
5. Self-capture: if `GLUTTER_SCREENSHOT` is set, after the first presented frame call `glReadPixels` (RGBA, then flip rows), encode a PNG to that path, log it, and exit with code 0. `GLUTTER_SCREENSHOT_AFTER=<duration>` delays the capture. Idle detection comes in 7.4.
6. Switch `examples/dev/window` to EGL; keep the shm path only behind `GLUTTER_DEV_SHM=1`.
**Tests:** layout tests for any EGL structs; route tests for `EGLLoadFailed` (using an override pointing to a missing file) and `EGLNoConfig` (with a fake that returns 0 configs).
**Display tests:** context creation succeeds under headless sway.
**Proof:** B, `1.6-egl-window.png`: an evenly purple image of the window size.
**Example:** `examples/dev/window` (EGL version).

### 1.7 Keyboard (xkbcommon) and key tables
**Goal:** correct key events for any layout, on Wayland, mapped to Flutter's physical and logical keys.
**Read:** SPEC §8.5 "Keyboard", §8.11 "Input".
**Port from:** `reference/flutter/dev/tools/gen_keycodes/data/physical_key_data.g.json`, `logical_key_data.g.json` (the Linux/GTK columns).
**Files:** `internal/platform/linux/xkb/`, `cmd/glutter-gen/internal/keys/`, `internal/platform/linux/keymap_gen.go`, `internal/platform/linux/wayland/keyboard.go`.
**Tasks:**
1. Bind `libxkbcommon.so.0`:
   - context, keymap from string, state, `key_get_syms`, `key_get_utf8`, `state_update_mask`, `mod_name_is_active`, `keymap_key_repeats`
   - the compose table and compose state, for dead keys
2. `glutter-gen keys`: generate `keymap_gen.go`, with an XKB keycode → Flutter physical key id map and a keysym → Flutter logical key id map. Unknown keysyms become Flutter's "unprintable" plane ids (follow Flutter's GTK embedder rules in the JSON comments).
3. `wl_keyboard`: `keymap` (mmap the fd read-only), `enter`/`leave` (synthesize key up for keys still down on leave), `key`, `modifiers`, `repeat_info`. Key repeat runs on the loop's `timerfd`, producing `KeyData` with type repeat.
4. Deliver `ui.KeyData` (with physical, logical and character) to `Handler.OnKey`.
**Tests:** xkb tests **without a display**, using a keymap string built from the "us" and "de" layouts (`xkb_keymap_new_from_names`). Cover: `a`, `Shift+a`, `AltGr+q` on de (`@`), the dead key `^` + `e` = `ê`, and repeat timing with the fake clock.
**Done when:** the standard checks pass.

### 1.8 Pointer, touch and cursors (Wayland)
**Goal:** complete pointer and touch input as `ui.PointerData`, plus basic cursors.
**Read:** SPEC §8.5 "Pointer", §8.11 "Input".
**Files:** `internal/platform/linux/wayland/pointer.go`, `touch.go`, `cursor.go`, `examples/dev/input/main.go`.
**Tasks:**
1. `wl_pointer`: collect `enter`, `leave`, `motion`, `button`, `axis`, `axis_value120`, `axis_source`, `axis_stop` and `axis_relative_direction` until `frame`, then emit one batch of `PointerData`. Use device kind mouse, or trackpad when the axis source is finger. Map Linux button codes to Flutter's button bits.
2. `zwp_pointer_gestures_v1` pinch/swipe → `PointerData` pan/zoom start/update/end.
3. `wl_touch` → touch `PointerData` (down, motion, up, cancel, frame).
4. Cursors: `wp_cursor_shape_v1` when present, else `libwayland-cursor.so.0` loading the theme from `XCURSOR_THEME`/`XCURSOR_SIZE`. Wire `Window.SetCursor` for `basic`, `click` (pointer), `text`, `grab`, `grabbing`, `resize*`, `wait`, `forbidden` and `none`.
5. `examples/dev/input`: a window that logs every key and pointer event (with `slog`) and changes cursor when the mouse is in the left vs right half.
**Tests:** unit tests feeding recorded event sequences into the batcher (a high-resolution wheel, a kinetic touchpad scroll with stop, a pinch).
**Done when:** the standard checks pass. Manually, run `go run ./examples/dev/input` in the user's session if one is available; otherwise note in `IMPLEMENTED.md` that the manual check is pending.
**Example:** `examples/dev/input`.

### 1.9 X11 backend
**Goal:** the same window, rendering, keyboard and pointer support on X11.
**Read:** SPEC §8.3, §8.4.
**Files:** `internal/platform/linux/x11/`, `scripts/headless-x11.sh`.
**Tasks:**
1. Bind `libX11.so.6`:
   - `XOpenDisplay`, `XCloseDisplay`, `ConnectionNumber`, `XPending`, `XNextEvent`, `XCreateWindow`, `XMapWindow`, `XDestroyWindow`, `XInternAtom`, `XChangeProperty`, `XSetWMProtocols`, `XSelectInput`, `XFlush`, `XSetErrorHandler` (one callback)
   - plus `libX11-xcb.so.1` `XGetXCBConnection`
   - mirror `XEvent` (192 bytes) and the event structs used, with layout tests
2. EGL with `EGL_PLATFORM_X11_KHR` on the Xlib `Display`. Frame pacing: a `timerfd` at the monitor's refresh rate (from XRandR, default 60 Hz), with swap interval 0.
3. Window properties: `_NET_WM_NAME`, `WM_CLASS` (the app id), `WM_DELETE_WINDOW` → close request, `_NET_WM_PING`.
4. Keyboard: `libxkbcommon-x11.so.0` (`xkb_x11_keymap_new_from_device`, `xkb_x11_state_new_from_device`) with the same key tables as 1.7.
5. Pointer: XInput2 (`libXi.so.6`: `XIQueryVersion`, `XISelectEvents`, `XGetEventData`) for motion, buttons, smooth scroll valuators and touch. Cursors with `libXcursor.so.1`.
6. Self-capture (`GLUTTER_SCREENSHOT`) works here too.
7. `scripts/headless-x11.sh -- <cmd>` runs the command under `Xvfb :99` (if missing, print `sudo dnf install xorg-x11-server-Xvfb` and exit 2).
**Display tests (X11):** window and EGL context under `scripts/headless-x11.sh`.
**Proof:** B under `scripts/headless-x11.sh`, `1.9-x11-window.png`: a purple image (the dev window running on X11).

### 1.10 Backend selection and engine skeleton
**Goal:** `internal/engine` chooses Wayland or X11 per SPEC §6.3 rule 5 and owns the run loop.
**Read:** SPEC §6.1, §6.3 rules 5–6, §8.4, §14.1.
**Files:** `internal/engine/engine.go`, `internal/platform/linux/select.go`.
**Tasks:**
1. Selection order: `GLUTTER_BACKEND`, then Wayland when `WAYLAND_DISPLAY` connects **and** the Wayland libraries load, then X11 via `DISPLAY`, then `NoDisplay`. Log which backend was chosen and why.
2. `engine.Run(ctx, cfg)` creates the platform, the first window and the renderer, and runs the loop. Errors are returned unchanged (route tests).
3. Make both dev examples go through `engine.Run`.
**Tests:** table tests for the selection with a fake environment and fake loaders, plus route tests for `NoDisplay`.
**Done when:** the standard checks pass; `examples/dev/window` runs under both headless scripts.

---

## M2: `ui` engine and software renderer

### 2.1 Geometry
**Goal:** all of `dart:ui`'s geometry in Go.
**Read:** SPEC §7 "Geometry"; CLAUDE.md "Flutter API conventions".
**Port from:** `reference/flutter/engine/src/flutter/lib/ui/geometry.dart`, `painting.dart` (RRect, RSuperellipse, Radius); the `Matrix4` operations Flutter uses from `vector_math` (`translate`, `scale`, `rotateZ`, `multiply`, `invert`, `transformPoint`, `transformRect`).
**Files:** `ui/geometry.go` (extend), `ui/rrect.go`, `ui/matrix4.go`.
**Tasks:**
1. Port `Offset`, `Size`, `Rect`, `Radius`, `RRect`, `RSuperellipse` with every method and lerp. Operators become methods (SPEC §12.8).
2. `Matrix4`: float32, column-major, with the methods listed above plus `IsIdentity`, `Determinant` and `MatrixUtils`-style helpers.
**Tests:** port the cases from Flutter's `dart:ui` geometry tests (if absent in `reference/`, write cases from the Dart doc comments); fuzz test `Rect` intersect/union invariants.

### 2.2 Color, Paint, shaders and filters
**Goal:** the paint-describing value types (no drawing yet).
**Read:** SPEC §7 "Color", "Paint", "Shaders", "Filters".
**Port from:** `engine/src/flutter/lib/ui/painting.dart`.
**Files:** `ui/color.go`, `ui/paint.go`, `ui/shader.go`, `ui/filter.go`.
**Tasks:**
1. `Color` with float32 ARGB components plus `ColorSpace`; `FromARGB32`, `WithAlpha`, `WithValues`, `Lerp`, `ComputeLuminance`, and `AlphaBlend` exactly as in Dart.
2. `BlendMode` (all 29, same order as Dart), `FilterQuality`, `StrokeCap`, `StrokeJoin`, `PaintingStyle`, `TileMode`, `BlurStyle`.
3. `Paint` as a plain struct with Flutter's defaults (zero values per SPEC §12.3).
4. Shaders: `NewGradientLinear`, `NewGradientRadial` (with focal point), `NewGradientSweep`, `NewImageShader` (the image type is a stub until 2.10). Filters: `ColorFilterMode`, `ColorFilterMatrix`, `ColorFilterLinearToSrgbGamma`, `ColorFilterSrgbToLinearGamma`, `ImageFilterBlur`, `ImageFilterMatrix`, `ImageFilterCompose`, `ImageFilterDilate`, `ImageFilterErode`, `MaskFilterBlur`.
**Tests:** table tests for color math (lerp, luminance, alpha blend) against values computed from the Dart implementation.

### 2.3 Path and PathMetrics
**Goal:** a complete `Path` with flattening and measurement.
**Read:** SPEC §7 "Path".
**Port from:** `engine/src/flutter/lib/ui/painting.dart` (`Path`, `PathMetrics` API). The algorithms follow Skia's behavior (arc-to-conic conversion, `arcToPoint` radii scaling), so reproduce Skia's documented semantics.
**Files:** `ui/path.go`, `ui/path_flatten.go`, `ui/path_metrics.go`.
**Tasks:**
1. Store verbs and points (move, line, quad, conic, cubic, close). Add every builder method in SPEC §7, including the relative variants, `FillType`, `Transform`, `Shift`, `GetBounds` (tight) and `Contains` (non-zero and even-odd).
2. Flattening with a tolerance (`Flatten(transform, tolerance) [][]Offset`).
3. `PathMetrics`: length, `GetTangentForOffset`, `ExtractPath`. `PathCombine` comes in 17.1: leave it out entirely.
**Tests:** table tests (bounds of arcs and curves, contains, metrics length of a circle ≈ 2πr); fuzz flatten (no NaN, bounded output).

### 2.4 Canvas, PictureRecorder and Picture
**Goal:** record drawing commands into an immutable display list.
**Read:** SPEC §7 "Canvas".
**Port from:** `engine/src/flutter/lib/ui/painting.dart` (`Canvas`, `PictureRecorder`, `Picture`).
**Files:** `ui/canvas.go`, `ui/picture.go`, `internal/displaylist/` (the op encoding shared with the renderers).
**Tasks:**
1. Implement the complete `Canvas` API from SPEC §7, recording into a display list. Save/restore and the transform and clip stacks have Flutter's semantics (`GetSaveCount`, `RestoreToCount`, `GetTransform`, `GetLocalClipBounds`, `GetDestinationClipBounds`).
2. `Picture` is immutable, with `CullRect` and `ApproximateBytesUsed`. `ToImage` is a stub returning a tagged `NotImplemented` until 2.10.
**Tests:** recorded ops for a sequence of calls; save-count semantics; clip-bounds queries.

### 2.5 SceneBuilder and Scene
**Goal:** the compositing layer tree.
**Read:** SPEC §7 "Compositing".
**Port from:** `engine/src/flutter/lib/ui/compositing.dart`.
**Files:** `ui/scene.go`.
**Tasks:** implement `SceneBuilder` with every push method listed in SPEC §7, plus `AddPicture`, `AddRetained`, `Pop` and `Build`. A `Scene` is an immutable tree. Each `Push*` returns an `EngineLayer` handle that can be retained.
**Tests:** the tree shape for nested pushes; that a retained layer is reused.

### 2.6 Software rasterizer core, golden harness and proof tool
**Goal:** pixels. Fills and strokes with exact-area antialiasing, the golden-test harness, and `cmd/glutter-proof`.
**Read:** SPEC §9.2, §17 "Golden tests"; this file's "Proof methods".
**Files:** `internal/gpu/soft/raster.go`, `stroke.go`, `soft.go`, `internal/goldens/`, `internal/proof/scenes.go`, `cmd/glutter-proof/main.go`.
**Tasks:**
1. A scanline rasterizer with exact area coverage (accumulation buffer, as in font rasterizers), non-zero and even-odd fill, premultiplied RGBA8.
2. A stroker: width, caps (butt, round, square), joins (miter with limit, round, bevel), hairlines.
3. `soft.Render(scene, size) *image.RGBA` for picture layers containing paths with solid paint and transforms. Other ops return a tagged `NotImplemented` until 2.7–2.9.
4. `internal/goldens`: `goldens.Check(t, name, img)` compares against `testdata/goldens/<name>.png` with a per-pixel tolerance, writes `<name>.actual.png` and `<name>.diff.png` on mismatch, and rewrites the golden under `-update-goldens`.
5. `cmd/glutter-proof -scene <name> -o <file>` renders a scene registered in `internal/proof/scenes.go`. `-list` lists the scenes. Register the scene `shapes-basic`: filled star, stroked curves with every cap and join, an even-odd ring, a rotated rectangle.
**Tests:** goldens for each cap and join, the fill rules, and a transformed path.
**Proof:** A, `2.6-shapes-basic.png`: the star, the curves with visible cap and join differences, the ring with a hole, and the rotated rectangle, all with smooth antialiased edges.

### 2.7 Software renderer: shapes, clips and images
**Goal:** every geometric drawing op and clip.
**Read:** SPEC §9.1 table rows "Rect, RRect…", "Clips", "Images" (for the semantics), §9.2.
**Files:** `internal/gpu/soft/`.
**Tasks:**
1. Analytic coverage for rect, rrect, rsuperellipse, oval, circle, DRRect, arc (with and without center), lines and points (point modes).
2. Clips: rect, rrect, rsuperellipse and path, antialiased or not. Clip stacks intersect correctly with transforms.
3. Images: `DrawImage`, `DrawImageRect` and `DrawImageNine`, with nearest/linear/mipmapped filtering per `FilterQuality`; `DrawAtlas`; `DrawVertices` (triangles, strips, fans, per-vertex colors).
4. Register the proof scene `shapes-clips`.
**Tests:** goldens per op and per clip type, including a rotated rrect clip.
**Proof:** A, `2.7-shapes-clips.png`: a grid with one cell per shape type, plus a cell showing an image clipped by a rotated rounded rectangle.

### 2.8 Software renderer: gradients, blend modes, filters and layers
**Goal:** paint effects and layer compositing.
**Read:** SPEC §9.1 rows "Gradients", "Blend modes", "Layers"; SPEC §9.1 "Color" (sRGB blending).
**Files:** `internal/gpu/soft/`.
**Tasks:**
1. Linear, radial, two-point conical and sweep gradients with every `TileMode`; image shaders.
2. All 29 blend modes, with formulas matching Skia's definitions, blending in non-linear sRGB.
3. Color filters (mode, matrix, gamma); `SaveLayer` with paint (opacity, blend, color filter); scene layers for offset, transform, opacity, color filter and clip.
4. Register `gradients` and `blend-modes` (a 6×5 grid labelled by drawing order; labels come in M4, so use the grid position only).
**Tests:** goldens per gradient type and tile mode; a blend-mode grid golden; a SaveLayer opacity golden.
**Proof:** A, `2.8-gradients.png` (smooth, banding-free gradients of every type), `2.8-blend-modes.png` (29 visibly different cells).

### 2.9 Software renderer: blur, shadows, backdrop filter and shader mask
**Goal:** the remaining effects.
**Read:** SPEC §9.1 rows "BoxShadow / drawShadow", "Blur", "Layers".
**Port from:** Flutter's `drawShadow` semantics (`engine/src/flutter/lib/ui/painting.dart` docs); Material elevation shadows are tuned later (12.3).
**Files:** `internal/gpu/soft/`.
**Tasks:**
1. Gaussian blur (separable; downsampled for large sigma) for `MaskFilterBlur` (every `BlurStyle`) and `ImageFilterBlur` with tile modes. Add `ImageFilterMatrix`, `ImageFilterCompose`, dilate and erode.
2. Analytic rrect shadow (closed form); `DrawShadow` for arbitrary paths via blur.
3. `PushBackdropFilter` and `PushShaderMask` in scenes.
4. Register `effects`.
**Tests:** goldens for every blur style, the shadow at elevations 1, 4 and 12, a backdrop blur over stripes, and a gradient shader mask.
**Proof:** A, `2.9-effects.png`: soft shadows under cards, a frosted-glass rectangle over stripes, and text-less shapes faded by a gradient mask.

### 2.10 Images and codecs
**Goal:** decode images, and make `Picture.ToImage` work.
**Read:** SPEC §7 "Images", D12.
**Files:** `ui/image.go`, `ui/codec.go`.
**Tasks:**
1. Add `golang.org/x/image` to `go.mod`.
2. `InstantiateImageCodec(ctx, data, opts)`: PNG, JPEG and GIF (including every frame with its duration) from the standard library; WebP and BMP from `x/image`. Decode into premultiplied RGBA. Support `TargetWidth`/`TargetHeight` resizing. Failure gives `ImageDecodeFailed`.
3. `DecodeImageFromPixels`; `Picture.ToImage` through the software renderer (later through the GPU, in 3.x).
**Tests:** decode the test images in `testdata/` (create small ones with Go's image encoders in a test helper); animated GIF frame count and durations; route test for `ImageDecodeFailed`.
**Done when:** the standard checks pass.

---

## M3: GLES renderer

### 3.1 GLES device layer
**Goal:** the infrastructure every GPU draw needs.
**Read:** SPEC §9.1 (first bullets), §6.3 rule 4, §8.1 rules.
**Files:** `internal/gpu/gles/gl.go` (complete function list), `device.go`, `shaders/*.glsl` (embedded with `embed`).
**Tasks:**
1. Bind the GLES 3.0 functions used in SPEC §9.1 through `eglGetProcAddress` + `purego.RegisterFunc`. Keep the list in one table, so a missing function is a clear `SymbolMissing`.
2. Shader programs: GLSL ES 3.00 sources compiled at startup. A compile or link failure gives `ShaderCompileFailed`, with the info log in its metadata.
3. Resource pools for buffers, textures and framebuffers; a GL state cache (avoids redundant calls); `GLES3Unsupported` if `GL_VERSION` is below 3.0.
4. A `gpu.Renderer` implementation skeleton (SPEC §6.3) whose `Render` clears to the scene's background.
**Tests:** shader sources compile under the display tag; pool reuse unit tests.
**Display tests:** create the device under headless sway.

### 3.2 Draw lists, batching and analytic shapes
**Goal:** the GLES backend draws solid shapes with SDF antialiasing.
**Read:** SPEC §9.1 "Pipeline" and table rows "Rect, RRect…", "Clips" (scissor part).
**Files:** `internal/gpu/flatten.go` (shared: `ui.Scene` → draw list), `internal/gpu/gles/shapes.go`.
**Tasks:**
1. Flatten a `ui.Scene` into draw commands with transforms, clip state and paint. This is shared code, also used by tests.
2. Batch by pipeline, texture and blend mode; instanced quads carrying SDF parameters for rect, rrect, rsuperellipse, oval, circle, DRRect, lines and points.
3. Rect clips through the scissor test.
4. `examples/dev/canvas-tour`: a window showing the proof scenes from 2.6–2.9 one per page; arrow keys switch pages, and `GLUTTER_DEV_PAGE=<n>` picks the start page.
**Display tests:** render the `shapes-clips` scene through `gles` (shape cells only) and compare with the software golden within tolerance.
**Proof:** B, `3.2-canvas-tour-shapes.png`: the shape grid from 2.7, drawn by the GPU.
**Example:** `examples/dev/canvas-tour` (first version).

### 3.3 Paths, clips and images on the GPU
**Goal:** general paths, antialiased clips and textures.
**Read:** SPEC §9.1 rows "General paths", "Clips", "Images".
**Files:** `internal/gpu/atlas.go` (coverage atlas shared with glyphs later), `internal/gpu/gles/paths.go`, `images.go`.
**Tasks:**
1. Coverage atlas: rasterize paths with the software rasterizer from 2.6 into 8-bit tiles, cached by path + transform, with LRU eviction; composite on the GPU. Paths larger than a tile use a tiled mask.
2. RRect/path clips with the stencil buffer, or antialiased through coverage masks.
3. Image textures with mipmaps; nine-patch, atlas and vertices draws.
**Display tests:** the `shapes-basic` and `shapes-clips` scenes match the software goldens.
**Proof:** B, `3.3-canvas-tour-paths.png` (page 1, the star and strokes on the GPU).

### 3.4 Gradients, blend modes and layers on the GPU
**Goal:** paint effects on the GPU.
**Read:** SPEC §9.1 rows "Gradients", "Blend modes", "Layers".
**Tasks:**
1. Gradient shaders (linear, radial, two-point conical, sweep, every tile mode) and image shaders.
2. Porter-Duff modes through `glBlendFunc`. The advanced modes use `KHR_blend_equation_advanced` when present, else a shader that reads a copy of the destination.
3. `SaveLayer`, opacity, color filters and layer pushes through pooled offscreen framebuffers.
**Display tests:** the `gradients` and `blend-modes` scenes match the software goldens.
**Proof:** B, `3.4-canvas-tour-blend.png` (the blend-mode page).

### 3.5 Blur, shadows, backdrop filter and shader mask on the GPU
**Read:** SPEC §9.1 rows "BoxShadow / drawShadow", "Blur", "Layers".
**Tasks:** an analytic rrect shadow shader; a separable blur with downsampling; backdrop filter (copy the destination, blur, composite); shader mask.
**Display tests:** the `effects` scene matches the software golden.
**Proof:** B, `3.5-canvas-tour-effects.png`.

### 3.6 GPU parity and the raster cache groundwork
**Goal:** `gles` and `soft` agree on every golden; `Picture.ToImage` on the GPU.
**Read:** SPEC §9.1 "Raster cache", §9.2.
**Tasks:**
1. A test that renders **every** golden scene registered so far through both backends and compares them within tolerance (display tag).
2. `Renderer.Snapshot` / `Picture.ToImage` through `gles`.
3. Retained `EngineLayer` textures (needed later by `RepaintBoundary`); the 3-frame caching rule stays off until 17.2.
**Display tests:** the parity test.

### 3.7 Frame pacing, resizing and fractional scale
**Goal:** the §8.11 frame-pacing and resizing requirements on Wayland.
**Read:** SPEC §8.11 "Frame pacing" and "Resizing and scaling", §8.2 rows `wp_fractional_scale_v1`, `wp_viewporter`, `xdg_wm_base` v6.
**Files:** `internal/platform/linux/wayland/` (frames, scale), `internal/engine/frames.go`.
**Tasks:**
1. At most one frame in flight per window; input is batched into the next frame.
2. Suspended windows don't render. When a window resumes, frame timestamps continue from "now".
3. On `configure`, render the new size before `ack_configure` + commit, without waiting for a frame callback.
4. Fractional scale: the buffer is `ceil(logical × scale)`, and the viewport destination is the logical size. Report `devicePixelRatio` to the handler. Fall back to `preferred_buffer_scale` (`wl_surface` v6), then integer output scale.
5. `examples/dev/canvas-tour`: add a page whose content depends on the window size (a grid of 1-px lines), to check scaling sharpness.
**Display tests:** a resize sequence never presents a buffer of the old size after `ack_configure`; under sway with `output HEADLESS-1 scale 1.5`, the buffer size is 1.5× the logical size.
**Proof:** C, `3.7-fractional-scale.png`: headless sway at scale 1.5 showing the 1-px grid page with crisp, evenly spaced lines.

---

## M4: Text

### 4.1 Fonts: collection, fontconfig and bundled fonts
**Goal:** find and load fonts the way Flutter's Linux engine does.
**Read:** SPEC §10 (first bullets and the fontconfig bullet), §8.1 (the libfontconfig row), D4, D16.
**Files:** `internal/text/fonts.go`, `internal/text/fontconfig/`, `material/fonts/` (font files + licenses), `scripts/fetch-fonts.sh`.
**Tasks:**
1. Add `github.com/go-text/typesetting` to `go.mod`.
2. Bind `libfontconfig.so.1` (non-variadic functions only: `FcInitLoadConfigAndFonts`, `FcPatternCreate`, `FcPatternAddString`, `FcPatternAddInteger`, `FcConfigSubstitute`, `FcDefaultSubstitute`, `FcFontSort`, `FcPatternGetString`, `FcPatternGetInteger`, `FcFontSetDestroy`, `FcPatternDestroy`). `Match(family, weight, slant, lang) []FontFile` returns the fallback order.
3. Without fontconfig, use `fontscan` (cache in `$XDG_CACHE_HOME/glutter/fonts`).
4. `scripts/fetch-fonts.sh`: download Roboto (variable TTF) and `MaterialIcons-Regular.ttf`, with their license files, from Google's official GitHub repositories, at pinned commits recorded in `material/fonts/VERSIONS`. Run it and commit the files. They're embedded with `embed` in `material/fonts/fonts.go`.
5. A face cache keyed by file + index + variations. Loading failures give `FontLoadFailed`.
**Tests:** fontconfig `Match("sans-serif")` returns at least one file (display-independent, but skipped with a logged reason if fontconfig is missing); `fontscan` fallback path; route test for `FontLoadFailed`.

### 4.2 Paragraph layout core
**Goal:** `ui.ParagraphBuilder` / `ui.Paragraph` with shaping, bidi and line breaking.
**Read:** SPEC §7 "Text", §10 "Paragraph layout" steps 1–5 and 8.
**Port from:** `engine/src/flutter/lib/ui/text.dart` (the API and its documented behavior).
**Files:** `internal/text/layout/`, `ui/text.go`.
**Tasks:**
1. `ui` types: `TextStyle`, `ParagraphStyle`, `StrutStyle`, `FontWeight`, `FontStyle`, `TextAlign`, `TextDirection`, `TextDecoration`, `TextBaseline`, `TextHeightBehavior`, `FontFeature`, `FontVariation`, `Locale`.
2. Layout pipeline: spans → runs (script, direction and font fallback through 4.1) → `go-text` shaping → UAX #14 line breaking honoring `softWrap` → `maxLines` and ellipsis → bidi reordering per line → alignment and justification → height, leading distribution and strut → metrics.
3. `Paragraph`: `Layout(width)`, `Width`, `Height`, `MinIntrinsicWidth`, `MaxIntrinsicWidth`, `AlphabeticBaseline`, `IdeographicBaseline`, `LongestLine`, `DidExceedMaxLines`, `ComputeLineMetrics`.
**Tests:** table tests: line breaks for Latin text at several widths; ellipsis with `maxLines=2`; RTL Arabic run order; mixed LTR/RTL; CJK breaking; intrinsic widths.

### 4.3 Paragraph queries, placeholders and decorations
**Goal:** everything editing and selection need, and inline widgets.
**Read:** SPEC §7 "Text" (`Paragraph` query methods), §10 steps 6–7 and "Queries for editing".
**Tasks:**
1. `GetBoxesForRange` (with `BoxHeightStyle` and `BoxWidthStyle`), `GetPositionForOffset`, `GetWordBoundary`, `GetLineBoundary`, `GetGlyphInfoAt`, `GetClosestGlyphInfoForOffset`, `GetBoxesForPlaceholders`.
2. Placeholders (`AddPlaceholder` with every `PlaceholderAlignment`).
3. Decorations: underline, overline and line-through in solid, double, dotted, dashed and wavy styles, with thickness and color; letter and word spacing; font features and variations passed to shaping.
**Tests:** caret positions inside ligatures and grapheme clusters (emoji with ZWJ); boxes across a bidi boundary; placeholder baseline alignment.

### 4.4 Drawing text (glyph atlas)
**Goal:** `Canvas.DrawParagraph` on both renderers.
**Read:** SPEC §9.1 row "Text".
**Files:** `internal/gpu/glyphs.go` (shared atlas), `internal/gpu/soft/text.go`, `internal/gpu/gles/text.go`, `examples/dev/text-tour/main.go`.
**Tasks:**
1. Rasterize glyph outlines with the 2.6 rasterizer into a grayscale atlas, at 4 horizontal subpixel positions; color glyphs (COLR, CBDT/sbix bitmaps) as far as go-text supports them.
2. `DrawParagraph` in `soft` and `gles`, including decorations and shadows (`TextStyle.Shadows`).
3. Register the proof scene `text-tour` covering:
   - Latin text in several sizes and weights
   - italic
   - Arabic and Hebrew (RTL)
   - a CJK line
   - an emoji line
   - every decoration style
   - an ellipsized paragraph
   - a justified paragraph
4. `examples/dev/text-tour` shows the same content in a window.
**Tests:** text goldens through `soft`; parity through `gles` (display tag).
**Proof:** A, `4.4-text-tour.png`; B, `4.4-text-tour-window.png`. Both show readable, correctly shaped text: Arabic letters joined and right-to-left, emoji in color, and an ellipsis on the clipped paragraph.
**Example:** `examples/dev/text-tour`.

---

## M5: foundation, scheduler, physics, gestures

### 5.1 foundation
**Read:** SPEC §11.1 (`foundation` row), §12.3 (`Opt`), §12.9, §14.3.
**Port from:** `packages/flutter/lib/src/foundation/` (`key.dart`, `change_notifier.dart`, `diagnostics.dart`, `platform.dart`, `constants.dart`).
**Tests:** `packages/flutter/test/foundation/change_notifier_test.dart`, `diagnostics_test.dart` (the relevant cases).
**Tasks:**
1. `Key`, `LocalKey`, `ValueKey[T]`, `ObjectKey`, `UniqueKey` (`GlobalKey` is declared in 7.2).
2. `Opt[T]` + `Some`, `None`; `Listenable`, `ChangeNotifier`, `ValueNotifier[T]` with Flutter's listener semantics (adding or removing during notification).
3. `TargetPlatform` (+ test override); `DebugMode`, `ProfileMode`, `ReleaseMode` constants chosen by the build tags `glutter_release` / `glutter_profile`.
4. `DiagnosticsNode`, `Diagnosticable` and the text tree dump.
5. The internal helper `opts.First[T](opts []T) T`, which panics with tag `MultipleOptions` when given more than one (SPEC §12.1).

### 5.2 `ui.PlatformDispatcher`, `ui.View` and engine wiring
**Goal:** the framework-facing engine API on top of `internal/engine`.
**Read:** SPEC §7 "Platform", §13.
**Port from:** `engine/src/flutter/lib/ui/platform_dispatcher.dart`, `window.dart`.
**Tasks:**
1. `PlatformDispatcher`: views, `OnBeginFrame`/`OnDrawFrame`, `ScheduleFrame`, the pointer data packet callback, the key data callback, locales, text scale factor, platform brightness, accessibility features, app lifecycle, `RequestAppExit`. `View`: id, physical size, DPR, padding/insets, display, `Render(scene)`.
2. `internal/engine` translates the platform `Handler` calls into dispatcher callbacks, and `View.Render` into `Renderer.Render`.
3. The dispatcher works over the fake platform (for tests) and the Linux platform.
**Tests:** with the fake platform: `ScheduleFrame` → begin/draw callbacks with monotonic timestamps; metrics changes reach the view.

### 5.3 scheduler
**Read:** SPEC §11.1 (`scheduler` row).
**Port from:** `packages/flutter/lib/src/scheduler/binding.dart`, `ticker.dart`, `priority.dart`.
**Tests:** `packages/flutter/test/scheduler/` (binding, ticker, scheduler tests).
**Tasks:** `SchedulerBinding` (transient, persistent and post-frame callbacks, `SchedulerPhase`, frame scheduling through the dispatcher, `TimeDilation`); `Ticker`, `TickerProvider`, `TickerFuture` (completion as a channel plus callbacks, SPEC §12.6). Add `internal/fakeclock` for tests.

### 5.4 physics
**Port from:** `packages/flutter/lib/src/physics/`.
**Tests:** `packages/flutter/test/physics/`.
**Tasks:** every simulation in SPEC §11.1's `physics` row, plus `Tolerance`. That includes `BouncingScrollSimulation` and `ClampingScrollSimulation`, which Flutter keeps in `widgets/scroll_simulation.dart`: port that file here (step 9.2 does not).

### 5.5 gestures, part 1: events, hit testing, arena
**Read:** SPEC §11.1 (`gestures` row), §8.5.
**Port from:** `gestures/events.dart`, `converter.dart`, `hit_test.dart`, `pointer_router.dart`, `arena.dart`, `pointer_signal_resolver.dart`, `binding.dart`, `resampler.dart`.
**Tests:** `packages/flutter/test/gestures/` (events, converter, arena, pointer_router, hit_test).
**Tasks:** every `PointerEvent` type; converting `ui.PointerData` into events (`PointerEventConverter`); `HitTestResult`/`HitTestEntry`; `PointerRouter`; `GestureArenaManager`; `PointerSignalResolver`; `GestureBinding`, which dispatches through hit testing.

### 5.6 gestures, part 2: recognizers
**Port from:** `gestures/recognizer.dart`, `tap.dart`, `tap_and_drag.dart`, `long_press.dart`, `monodrag.dart`, `multidrag.dart`, `scale.dart`, `multitap.dart`, `eager.dart`, `velocity_tracker.dart`, `lsq_solver.dart`, `drag_details.dart`, `gesture_settings.dart`; `rendering/mouse_tracker.dart`.
**Tests:** the matching files in `packages/flutter/test/gestures/`, plus `rendering/mouse_tracker_test.dart`.
**Tasks:** every recognizer in SPEC §11.1; `VelocityTracker` (and the iOS/macOS variants); `MouseTracker` (enter, exit, hover; it lives in `rendering`). Recognizer callbacks are recovery points (SPEC §14.2), wired in 7.3: mark them `// TODO(step 7.3)`.

---

## M6: painting, rendering, semantics

### 6.1 painting: geometry, borders and decorations
**Read:** SPEC §11.1 (`painting` row), §12.3–12.4.
**Port from:** `painting/` `edge_insets.dart`, `alignment.dart`, `border_radius.dart`, `borders.dart`, `box_border.dart`, `box_decoration.dart`, `box_shadow.dart`, `gradient.dart`, `decoration.dart`, `shape_decoration.dart`, `rounded_rectangle_border.dart`, `rounded_superellipse_border.dart`, `stadium_border.dart`, `circle_border.dart`, `oval_border.dart`, `beveled_rectangle_border.dart`, `continuous_rectangle_border.dart`, `star_border.dart`, `linear_border.dart`, `colors.dart`, `matrix_utils.dart`, `basic_types.dart`, `flutter_logo.dart`, `clip.dart`.
**Tests:** the matching files in `packages/flutter/test/painting/`.
**Tasks:** port every type with its constructors (Version 2: `NewEdgeInsetsAll`, `NewBorderRadiusCircular`, …), lerps and painters (`BoxPainter`), using `ui.Canvas`. Register the proof scene `decorations`: boxes with every border type, gradients, shadows, and `FlutterLogoDecoration`.
**Proof:** A, `6.1-decorations.png`.

### 6.2 painting: text and images
**Port from:** `painting/` `text_style.dart`, `strut_style.dart`, `inline_span.dart`, `text_span.dart`, `placeholder_span.dart`, `text_painter.dart`, `text_scaler.dart`, `image_provider.dart`, `image_resolution.dart`, `image_cache.dart`, `image_stream.dart`, `decoration_image.dart`, `binding.dart` (`PaintingBinding`).
**Tests:** `painting/text_painter_test.dart`, `text_style_test.dart`, `text_span_test.dart`, `image_cache_test.dart`, `image_provider_test.dart`, `image_stream_test.dart`, `decoration_image_test.dart` (the relevant cases).
**Tasks:**
1. `TextStyle`, its lerp and `Merge`; spans; `TextPainter` on `ui.Paragraph`; `TextScaler`.
2. `ImageProvider` implementations: `AssetImage`/`ExactAssetImage` over `fs.FS` (resolution variants `2.0x/`), `FileImage`, `MemoryImage`, `NetworkImage` (`net/http` with a context), `ResizeImage`. `ImageCache` with size limits; `ImageStream` and its completers (multi-frame for GIF). Errors: `AssetNotFound`, `ImageDecodeFailed`.

### 6.3 rendering core
**Goal:** the render tree, layout protocol, paint, compositing and hit testing.
**Read:** SPEC §11.1 (`rendering` row), §12.5 (`InitRenderBox`).
**Port from:** `rendering/object.dart`, `box.dart`, `layer.dart`, `view.dart`, `binding.dart`, `debug.dart`, `layout_helper.dart`.
**Tests:** `packages/flutter/test/rendering/` `box_test.dart`, `object_test.dart`, `layer_test.dart`, `relayout_boundary_test.dart`, `repaint_boundary_test.dart`, `view_test.dart`, `box_constraints_test.dart`, `dynamic_intrinsics_test.dart`.
**Tasks:**
1. `RenderObject` and `RenderBox`, with the outer-pointer pattern `InitRenderBox(&r.RenderBox, r)`. `BoxConstraints` with every method; `ParentData`/`BoxParentData`/`ContainerBoxParentData`; the child-list mixin as an embedded helper.
2. `PipelineOwner`: layout, compositing bits, paint and semantics flush; relayout and repaint boundaries; `PaintingContext`.
3. The layer tree (every layer in SPEC §11.1) → `ui.SceneBuilder`; `RenderView` per `ui.View`; `RendererBinding`.
4. Hit testing (`BoxHitTestResult`, transforms). Layout and paint are recovery points (SPEC §14.2), wired in 7.3: mark them `// TODO(step 7.3)`.
5. A temporary test harness that pumps a render tree into a software image, used until `gluttertest` exists.

### 6.4 render objects: single child
**Port from:** `rendering/proxy_box.dart`, `shifted_box.dart`, `custom_paint.dart`, `rotated_box.dart`, `performance_overlay.dart` (skip; it's in 17.3).
**Tests:** `rendering/` `proxy_box_test.dart`, `shifted_box_test.dart`, `constraints_test.dart`, `aspect_ratio_test.dart`, `intrinsic_width_test.dart`, `limited_box_test.dart`, `fractionally_sized_box_test.dart`, `baseline_test.dart`, `transform_test.dart`, `custom_paint_test.dart`, `mouse_region_test.dart`, `annotated_region_test.dart`, `offstage_test.dart`, `rotated_box_test.dart`.
**Tasks:** every single-child render object listed in SPEC §11.1's `rendering` row.

### 6.5 render objects: multiple children
**Port from:** `rendering/flex.dart`, `stack.dart`, `wrap.dart`, `flow.dart`, `table.dart`, `table_border.dart`, `list_body.dart`, `custom_layout.dart`.
**Tests:** `rendering/flex_test.dart`, `flex_overflow_test.dart`, `stack_test.dart`, `wrap_test.dart`, `flow_test.dart`, `table_test.dart`, `table_border_test.dart`, `list_body_test.dart`.
**Tasks:** `RenderFlex` (including Flutter's overflow indicator in debug builds), `RenderStack`, `RenderIndexedStack`, `RenderWrap`, `RenderFlow`, `RenderTable`, `RenderListBody`, `RenderCustomMultiChildLayoutBox`.

### 6.6 RenderParagraph, RenderImage and the rendering tour
**Port from:** `rendering/paragraph.dart`, `image.dart`, `selection.dart`.
**Tests:** `rendering/paragraph_test.dart`, `paragraph_intrinsics_test.dart`, `image_test.dart`.
**Tasks:**
1. `RenderParagraph`, including placeholders for `WidgetSpan` children and `SelectionRegistrar` hooks; `RenderImage`.
2. Register the proof scene `rendering-tour`: a render tree with a `RenderFlex` row of three decorated boxes, a `RenderStack` with a positioned badge, a `RenderWrap` of chips, and a `RenderParagraph`. It's laid out by the pipeline, not drawn by hand.
**Proof:** A, `6.6-rendering-tour.png`.

### 6.7 semantics
**Read:** SPEC §11.1 (`semantics` row), §8.10 (first sentence).
**Port from:** `semantics/semantics.dart`, `semantics_event.dart`, `binding.dart`; the semantics parts of `rendering/object.dart` and `proxy_box.dart`.
**Tests:** `packages/flutter/test/semantics/semantics_test.dart`, `rendering/semantics_test.dart`.
**Tasks:** `SemanticsNode`, `SemanticsConfiguration`, `SemanticsOwner`, actions, flags, roles, `SemanticsProperties`, sort keys; the `PipelineOwner` semantics flush producing `ui.SemanticsUpdate` (add `ui.SemanticsUpdateBuilder` now). Semantics is enabled only on request (SPEC §8.10).

---

## M7: widgets core and `gluttertest`

### 7.1 Element tree, stateless and stateful widgets, keys
**Goal:** the heart of the framework: widgets build elements, and elements reconcile.
**Read:** SPEC §11.1 (`widgets` row, "Framework"), §12.1–12.5 (all of it), §12.6 (`SetState`).
**Port from:** `widgets/framework.dart` (`Widget`, `Element`, `ComponentElement`, `StatelessElement`, `StatefulElement`, `State`, `BuildOwner`, `BuildContext`, `updateChild`, `updateChildren`, the inactive-element lifecycle).
**Tests:** `packages/flutter/test/widgets/framework_test.dart`, `key_test.dart`, `reparent_state_test.dart`, `stateful_component_test.dart`, `build_scope_test.dart` (the relevant cases, run against a minimal internal harness until 7.5).
**Tasks:**
1. The `Widget` interface and base structs `StatelessWidget`/`StatefulWidget` carrying the key; `NewStatelessWidgetBase(opts ...WidgetOpts)`, `NewStatefulWidgetBase(...)`.
2. The element kind is chosen from the interfaces the outer type implements (SPEC §12.5).
3. `StateOf[W]`: `Widget()`, `Context()`, `Mounted()`, `SetState`, `Lifetime()`. The optional lifecycle interfaces are `InitState`, `DidChangeDependencies`, `DidUpdateWidget(old W)`, `Deactivate`, `Activate`, `Dispose`, `Reassemble`.
4. `BuildOwner` with dirty lists and build scopes. `updateChildren` must be Flutter's keyed reconciliation algorithm, ported exactly.
5. `SetState` on the UI thread runs immediately and marks the element dirty. Calling it after dispose panics with `SetStateAfterDispose`. The goroutine-safe path is in 7.3.

### 7.2 Inherited widgets, GlobalKey, ParentDataWidget, RenderObjectWidget
**Port from:** `widgets/framework.dart` (`InheritedWidget`, `InheritedElement`, `ProxyWidget`, `ParentDataWidget`, `RenderObjectWidget`, `LeafRenderObjectWidget`, `SingleChildRenderObjectWidget`, `MultiChildRenderObjectWidget`, `GlobalKey`); `widgets/inherited_notifier.dart`, `inherited_model.dart`, `inherited_theme.dart`.
**Tests:** `widgets/inherited_test.dart`, `inherited_model_test.dart`, `global_key_test.dart` (if present; otherwise the `GlobalKey` cases in `framework_test.dart`), `parent_data_test.dart`.
**Tasks:** every type above; `DependOn[T](bc)` and `GetInherited[T](bc)` (SPEC §12.5); `GlobalKey[S]` with `CurrentState()`, `CurrentContext()` and reparenting; `ErrorWidget` (the type only; display rules in 7.3).

### 7.3 Error containment, goroutines and thread checks (D15)
**Goal:** SPEC §14.2, completely.
**Read:** SPEC §14.2 (all of it), §13, §12.6.
**Port from:** `foundation/assertions.dart` (`FlutterError`, `FlutterErrorDetails`, `reportError`); the try/catch sites in `framework.dart`, `rendering/object.dart`, `gestures/recognizer.dart`, `foundation/change_notifier.dart`, `scheduler/binding.dart` and `painting/image_stream.dart`.
**Tasks:**
1. `recover` at every recovery point in the SPEC §14.2 table, replacing the `// TODO(step 7.3)` markers from 5.6 and 6.3. Each recovered panic becomes `BuildPanicked`, `LayoutPanicked`, `PaintPanicked` or `CallbackPanicked`, carrying the panic value, the stack and the element path.
2. `ErrorReporter` (default: `slog` + `ToJson()`) and `ErrorWidgetBuilder` (default: red box with the message in debug, gray box in release).
3. `SetState` from other goroutines is queued through the binding's `Post` and dropped if the state is unmounted. `State.Go(func(ctx))` runs under the same recovery.
4. Debug builds check the calling goroutine on the main entry points (`SetState` on the UI path, `MarkNeedsBuild`, `MarkNeedsLayout`, `ChangeNotifier.NotifyListeners`) and report `WrongThread`.
**Tests:** a panic in `Build` → the error widget shows and the siblings keep working; a panic in layout or paint; a panic in a tap callback; `SetState` from 50 goroutines; `State.Go` recovery; a route test for every tag.

### 7.4 WidgetsBinding, RunApp and capture-on-idle
**Read:** SPEC §13, §7 "Platform", §8.7 "Closing".
**Port from:** `widgets/binding.dart`, `widgets/view.dart`, `widgets/media_query.dart`, `widgets/basic.dart` (`Directionality`), `widgets/app_lifecycle_listener.dart`.
**Tests:** `widgets/binding_test.dart`, `media_query_test.dart`, `app_lifecycle_listener_test.dart`, `view_test.dart` (the relevant cases).
**Tasks:**
1. `WidgetsBinding` combines the gesture, scheduler, painting, semantics, renderer and widgets bindings, as an instance created by `RunApp` and reachable through `WidgetsBindingOf(bc)` (no global; SPEC §13).
2. `widgets.RunApp(app, opts ...RunAppOpts) error`. Its options are listed in SPEC §13 and §14.2. It creates the engine, the first window and the root view, and returns when the last window closes or after `SystemNavigatorPop`.
3. `View`, `MediaQuery` (every `MediaQueryData` field Glutter can provide), `Directionality`, `AppLifecycleListener` (including `OnExitRequested`), `DebugOptions` (SPEC §14.3 flags as fields).
4. Capture on idle: with `GLUTTER_SCREENSHOT` set and no `GLUTTER_SCREENSHOT_AFTER`, capture after the first frame at which no further frame is scheduled and no images are pending (max 5 s, then capture anyway and log a warning). With several windows, write `<name>-<viewID>.png` per window.
**Tests:** `RunApp` over the fake platform; the lifecycle states; route tests for environment errors coming from the engine.

### 7.5 `gluttertest`
**Goal:** Flutter-style widget tests, no display needed.
**Read:** SPEC §17 "Widget tests", "Golden tests", §14.2 "Tests".
**Port from:** `packages/flutter_test` is **not** in `reference/`. Port the behavior from Flutter's documentation of `WidgetTester`, `Finder` and `TestWidgetsFlutterBinding`, and ask the user if a behavior is unclear.
**Files:** `gluttertest/`.
**Tasks:**
1. `gluttertest.New(tb)` → `*Tester` over the fake platform, `internal/fakeclock` and the software renderer.
2. Methods: `PumpWidget`, `Pump(d)`, `PumpAndSettle`, `PumpFrames`, `Tap`, `LongPress`, `Drag`, `Fling`, `Hover`, `Scroll`, `EnterText` (stub until 11.4), `SendKeyEvent`, `SendKeyDownEvent`, `SendKeyUpEvent`, `TakeError`.
3. Finders: `ByText`, `ByKey`, `ByType[T]`, `ByIcon`, `ByTooltip`, `BySemanticsLabel`, `Descendant`, `Ancestor`.
4. `MatchesGolden(name)`, using `internal/goldens`.
5. Any reported error fails the test unless taken.
6. Move the tests from 7.1–7.4 off the internal harness onto `gluttertest`.
**Tests:** `gluttertest`'s own tests (a counter-like widget built from `GestureDetector`).

### 7.6 Basic widgets, part 1: layout and painting
**Read:** SPEC §11.1 (`widgets` row, "Basic", first half), §12.1–12.4.
**Port from:** `widgets/basic.dart`, `container.dart`, `visibility.dart`, `spacer.dart`, `placeholder.dart`.
**Tests:** `widgets/` `basic_test.dart`, `container_test.dart`, `align_test.dart`, `center_test.dart`, `sized_box_test.dart`, `flex_test.dart`, `row_test.dart`, `column_test.dart`, `stack_test.dart`, `wrap_test.dart`, `flow_test.dart`, `table_test.dart`, `opacity_test.dart`, `transform_test.dart`, `clip_test.dart`, `custom_paint_test.dart`, `visibility_test.dart`, `offstage_test.dart`, `placeholder_test.dart`, `fitted_box_test.dart`, `aspect_ratio_test.dart`.
**Tasks:** every widget from Container through RepaintBoundary in the SPEC §11.1 "Basic" list (layout, painting and clipping widgets), each with a Version 2 constructor (SPEC §12.1–12.2).

### 7.7 Basic widgets, part 2: text, images, input and builders
**Port from:** `widgets/text.dart`, `icon.dart`, `icon_theme.dart`, `icon_data.dart`, `image.dart`, `image_icon.dart`, `gesture_detector.dart`, `layout_builder.dart`, `value_listenable_builder.dart`, `async.dart`, `localizations.dart`, `title.dart`, `safe_area.dart`, `basic.dart` (`Builder`, `StatefulBuilder`, `Listener`, `MouseRegion`, `Semantics`, …), `transitions.dart` (`ListenableBuilder`, `AnimatedBuilder` only).
**Tests:** `widgets/` `text_test.dart`, `rich_text_test.dart`, `icon_test.dart`, `image_test.dart`, `gesture_detector_test.dart`, `listener_test.dart`, `mouse_region_test.dart`, `layout_builder_test.dart`, `value_listenable_builder_test.dart`, `async_test.dart`, `localizations_test.dart`, `semantics_test.dart` (the relevant cases).
**Tasks:**
1. The rest of the SPEC §11.1 "Basic" list.
2. `FutureBuilder` takes `func(ctx context.Context) (T, error)`, and `StreamBuilder` takes `<-chan T` (SPEC §12.6).
3. English `WidgetsLocalizations`.

### 7.8 `examples/layout`
**Goal:** the first public example, using only public packages.
**Read:** SPEC §19; this file's "Examples" rules.
**Tasks:** `examples/layout/main.go`, using `widgets.RunApp`, with five labelled sections:
- `Row` with `Expanded` and `Flexible` ratios
- `Column` with every `MainAxisAlignment`
- `Stack` with a `Positioned` badge
- `Wrap` of 12 colored tags
- a `Table`

It uses `DecoratedBox` borders and `Text` labels. Window title: "Glutter – layout".
**Tests:** a `gluttertest` golden of the example's root widget (`examples/layout/layout_test.go`).
**Proof:** B, `7.8-layout.png`: all five sections visible and labelled.
**Example:** `examples/layout`.

### 7.9 `examples/custompaint`
**Tasks:** `examples/custompaint/main.go`: a `CustomPaint` with a custom painter that draws an analog clock (ticks, hands, a gradient face, a shadow). A `StatefulWidget` updates it every second with `State.Go` + `SetState`. It repaints only through `ShouldRepaint`.
**Tests:** golden at a fixed time, with the clock injected through the widget's constructor.
**Proof:** B, `7.9-custompaint.png`: a smooth, antialiased clock face with the hands at the current time.
**Example:** `examples/custompaint`.

---

## M8: animation

### 8.1 Animation library
**Read:** SPEC §11.1 (`animation` row), §12.7.
**Port from:** `animation/animation.dart`, `animation_controller.dart`, `animations.dart`, `curves.dart`, `tween.dart`, `tween_sequence.dart`, `listener_helpers.dart`, `animation_style.dart`.
**Tests:** `packages/flutter/test/animation/` (every file, relevant cases).
**Tasks:** every type in SPEC §11.1's `animation` row. `Tween[T]` has built-in lerps for the types in SPEC §12.7, plus the `Lerp(T, float64) T` interface. `NewAnimationController(vsync, opts...)` (SPEC §12.1).

### 8.2 Ticker providers and implicit animations
**Port from:** `widgets/ticker_provider.dart`, `implicit_animations.dart`, `tween_animation_builder.dart`.
**Tests:** `widgets/ticker_provider_test.dart`, `implicit_animations_test.dart`, `tween_animation_builder_test.dart`.
**Tasks:** `SingleTickerProvider`, `TickerProvider` and `TickerMode` as embeddable structs (SPEC §12.5); every implicitly animated widget in SPEC §11.1 except `AnimatedTheme` (12.2); `TweenAnimationBuilder`. Animation listeners are recovery points (7.3).

### 8.3 Transitions and switchers
**Port from:** `widgets/transitions.dart`, `animated_switcher.dart`, `animated_cross_fade.dart`, `animated_size.dart`, `modal_barrier.dart` (`AnimatedModalBarrier`); `rendering/animated_size.dart`.
**Tests:** `widgets/transitions_test.dart`, `animated_switcher_test.dart`, `animated_cross_fade_test.dart`, `animated_size_test.dart`.
**Tasks:** every `XTransition`, `AnimatedSwitcher`, `AnimatedCrossFade`, `AnimatedSize`, `AnimatedModalBarrier`. (`AnimatedList` comes in 9.3, `Hero` in 10.2.)

### 8.4 `examples/animations`
**Tasks:** `examples/animations/main.go`, with four tiles:
1. an `AnimatedContainer` that changes size, color and border radius on tap
2. the `Pulse` widget from SPEC §12 (`ScaleTransition` with a repeating controller)
3. an `AnimatedSwitcher` cycling a counter
4. a `TweenAnimationBuilder` rotating an icon-like shape

A `Text` shows `Curves` names.
**Tests:** golden tests at t = 0, 150 ms and 300 ms using `Pump`.
**Proof:** B with `GLUTTER_SCREENSHOT_AFTER=400ms`, `8.4-animations.png`: all four tiles visible mid-animation (the pulse scaled, the container part-way between colors).
**Example:** `examples/animations`.

---

## M9: scrolling

### 9.1 Viewports and slivers (rendering)
**Port from:** `rendering/viewport.dart`, `viewport_offset.dart`, `sliver.dart`, `sliver_list.dart`, `sliver_fixed_extent_list.dart`, `sliver_varied_extent_list.dart` (if present), `sliver_grid.dart`, `sliver_multi_box_adaptor.dart`, `sliver_padding.dart`, `sliver_fill.dart`, `sliver_persistent_header.dart`, `sliver_group.dart`, `proxy_sliver.dart`, `sliver_tree.dart` (skip if it's experimental).
**Tests:** `rendering/viewport_test.dart`, `slivers_test.dart`, `sliver_cache_test.dart`, `slivers_block_test.dart`, `sliver_group_test.dart` (the relevant cases).
**Tasks:** the sliver protocol (`SliverConstraints`, `SliverGeometry`), `RenderViewport`, `RenderShrinkWrappingViewport`, `RenderAbstractViewport`, and every sliver render object in SPEC §11.1's `rendering` row, including the grid delegates.

### 9.2 Scrollable, physics and scrollbars
**Port from:** `widgets/scrollable.dart`, `scroll_controller.dart`, `scroll_position.dart`, `scroll_position_with_single_context.dart`, `scroll_physics.dart`, `scroll_activity.dart`, `scroll_configuration.dart`, `scroll_notification.dart`, `scroll_metrics.dart`, `scrollbar.dart`, `scroll_delegate.dart`, `scroll_context.dart`, `scrollable_helpers.dart`.
**Tests:** `widgets/scrollable_test.dart`, `scroll_controller_test.dart`, `scroll_physics_test.dart`, `scroll_activity_test.dart`, `scroll_behavior_test.dart`, `scrollbar_test.dart`, `scroll_notification_test.dart` (the relevant cases).
**Tasks:**
1. `Scrollable`, `ScrollController`, `ScrollPosition` and the physics.
2. `ScrollConfiguration`/`ScrollBehavior` with the desktop defaults (SPEC §11.1): scrollbars visible, no mouse drag-scroll, high-resolution wheel, trackpad kinetic scrolling from `PointerPanZoom`.
3. Notifications; `RawScrollbar`.

### 9.3 Scroll views and lists
**Port from:** `widgets/scroll_view.dart`, `sliver.dart`, `single_child_scroll_view.dart`, `page_view.dart`, `nested_scroll_view.dart`, `reorderable_list.dart`, `list_wheel_scroll_view.dart`, `interactive_viewer.dart`, `animated_scroll_view.dart`, `sliver_fill.dart`, `sliver_persistent_header.dart`, `automatic_keep_alive.dart`, `keep_alive` (in `sliver.dart`), `two_dimensional_scroll_view.dart`, `two_dimensional_viewport.dart`.
**Tests:** the matching `widgets/*_test.dart` files (list_view, grid_view, custom_scroll_view, page_view, nested_scroll_view, reorderable_list, list_wheel_scroll_view, interactive_viewer, animated_list, animated_grid, keep_alive, two_dimensional_*).
**Tasks:** every widget in SPEC §11.1's "Scrolling" list, plus `AnimatedList`, `SliverAnimatedList` and `AnimatedGrid`. Named constructors follow SPEC §12.4 (`NewListViewBuilder`, `NewListViewSeparated`, `NewGridViewCount`, …).

### 9.4 `examples/scrolling`
**Tasks:** `examples/scrolling/main.go`, with a tab-like row of buttons (plain `GestureDetector`s; Material isn't available yet) switching between:
1. a `ListViewBuilder` with 10,000 rows of text
2. a `GridViewCount` of colored tiles
3. a `CustomScrollView` with a pinned `SliverPersistentHeader`, a list and a grid
4. a `PageView` of three pages
5. a `ReorderableListView`

Scrollbars are visible.
**Tests:** a golden of each tab; a fling test with `gluttertest`.
**Proof:** B, `9.4-scrolling.png` (the `CustomScrollView` tab, scrolled so the pinned header overlaps the list; use `GLUTTER_DEV_TAB=2` and `GLUTTER_DEV_SCROLL=600` read by the example in debug builds).
**Example:** `examples/scrolling`.

---

## M10: navigation, services, focus

### 10.1 Overlay and OverlayPortal
**Port from:** `widgets/overlay.dart`, `modal_barrier.dart`.
**Tests:** `widgets/overlay_test.dart`, `overlay_portal_test.dart`, `modal_barrier_test.dart`.
**Tasks:** `Overlay`, `OverlayEntry`, `OverlayPortal`, `ModalBarrier`.

### 10.2 Navigator (imperative API) and Hero
**Read:** SPEC §12.6 (`NavigatorPush` returns a channel), D13.
**Port from:** `widgets/navigator.dart`, `routes.dart`, `pages.dart`, `heroes.dart`, `pop_scope.dart`, `navigator_pop_handler.dart`, `transitions.dart` (route transitions).
**Tests:** `widgets/navigator_test.dart`, `routes_test.dart`, `heroes_test.dart`, `pop_scope_test.dart`, `page_route_builder_test.dart` (the relevant cases).
**Tasks:**
1. `Navigator`, `Route`, `OverlayRoute`, `TransitionRoute`, `ModalRoute`, `PageRoute`, `PopupRoute`, `RawDialogRoute`, `PageRouteBuilder`, `PopScope`, `BackButtonListener` (no back button on desktop; keep it for API parity), `Hero`.
2. `NavigatorOf(bc)` and `NavigatorPush(bc, route) <-chan any`, with every static method mapped per SPEC §12.4.

### 10.3 Navigator Pages API and Router
**Port from:** `widgets/navigator.dart` (`Page`, `pages:`, `onDidRemovePage`), `router.dart`, `route_notification_messages.dart`.
**Tests:** `widgets/router_test.dart`, `navigator_test.dart` (the Pages cases).
**Tasks:** `Page`, `MaterialPage`-independent `CustomPage`; `Router`, `RouterDelegate`, `RouteInformationParser`, `RouteInformationProvider` (`PlatformRouteInformationProvider` keeps routes in memory on desktop), `BackButtonDispatcher`.

### 10.4 services: keyboard, cursors, clipboard text, assets
**Read:** SPEC §11.1 (`services` row), §8.5.
**Port from:** `services/hardware_keyboard.dart`, `keyboard_key.g.dart` (generate it: extend `glutter-gen keys` to write `services/keyboard_key_gen.go` with every named constant), `keyboard_maps.g.dart` (Linux parts), `mouse_cursor.dart`, `mouse_tracking.dart`, `clipboard.dart`, `asset_bundle.dart`, `system_navigator.dart`, `system_sound.dart`.
**Tests:** `services/hardware_keyboard_test.dart`, `keyboard_key_test.dart`, `mouse_cursor_test.dart`, `asset_bundle_test.dart` (the relevant cases).
**Tasks:**
1. `HardwareKeyboard`, `KeyEvent` types, lock modes, focus-loss synthesis (SPEC §8.5).
2. `MouseCursor` / `SystemMouseCursors`, wired to `Window.SetCursor` for every cursor 1.8 supports.
3. `Clipboard.SetData`/`GetData` for text. The platform side uses `wl_data_device` and X11 `CLIPBOARD`, read and written through pipes on a goroutine (SPEC §8.11 "Data exchange").
4. `AssetBundle` over `RunAppOpts.Assets`. `SystemNavigatorPop` closes the window.

### 10.5 Focus system
**Port from:** `widgets/focus_manager.dart`, `focus_scope.dart`, `focus_traversal.dart`.
**Tests:** `widgets/focus_manager_test.dart`, `focus_scope_test.dart`, `focus_traversal_test.dart`.
**Tasks:** `FocusNode`, `FocusScopeNode`, `FocusManager`, `Focus`, `FocusScope`, `ExcludeFocus`, `FocusTraversalGroup`, every traversal policy, and highlight mode (keyboard vs pointer).

### 10.6 Shortcuts, Actions and Intents
**Port from:** `widgets/shortcuts.dart`, `actions.dart`, `text_editing_intents.dart` (the intent types only), `widgets/app.dart` (the default shortcuts map).
**Tests:** `widgets/shortcuts_test.dart`, `actions_test.dart`.
**Tasks:** `Shortcuts`, `ShortcutManager`, `SingleActivator`, `CharacterActivator`, `LogicalKeySet`, `Actions`, `Action[T]`, `CallbackAction`, `Intent`, `CallbackShortcuts`, `DefaultTextEditingShortcuts` (Linux bindings), and `WidgetsApp` with its default shortcuts and actions.

### 10.7 `examples/navigation`
**Tasks:** `examples/navigation/main.go` using `WidgetsApp` (no Material yet):
- Imperative navigation with a custom `PageRouteBuilder` slide transition.
- A detail page with a `Hero` image.
- A route returning a value read through the channel from `NavigatorPush`.
- A second tab using the Pages API.
- Keyboard: Tab/Shift+Tab move focus between links (visible focus highlight); Escape pops.
**Tests:** `gluttertest` tests for push, pop with a result, and keyboard focus traversal.
**Proof:** B, `10.7-navigation.png` (the detail page with a focused link highlighted).
**Example:** `examples/navigation`.

---

## M11: text editing, IME, clipboard

### 11.1 D-Bus connection and settings portal
**Read:** SPEC §8.8, §8.9 (the last paragraph: calls on a goroutine, results through `Post`), D14.
**Files:** `internal/dbus/`.
**Tasks:**
1. Add `github.com/godbus/dbus/v5`. Session bus connection with `DBusConnectFailed`; a helper for portal request/response (`org.freedesktop.portal.Request`).
2. Settings portal: read and watch the keys in SPEC §8.8 (color scheme, accent, contrast, text scaling, animations, cursor size and theme, font antialiasing and hinting).
3. Deliver settings through `Handler.OnSettings` → `PlatformDispatcher` (brightness, text scale, `DisableAnimations`, accessibility features).
**Tests:** against an in-process fake bus (SPEC §17): read, change signal, and portal missing (fallback values).

### 11.2 Text input service and Wayland text-input-v3
**Read:** SPEC §8.6, §8.11 "Input" (the IME bullet).
**Port from:** `services/text_input.dart`, `text_editing.dart`, `text_editing_delta.dart`, `text_formatter.dart`, `text_layout_metrics.dart`.
**Tests:** `services/text_input_test.dart`, `text_formatter_test.dart`, `text_editing_delta_test.dart` (the relevant cases).
**Tasks:**
1. `TextInput`, `TextInputConnection`, `TextInputClient`, `TextEditingValue`, `TextSelection`, `TextRange`, `TextEditingDelta`, the formatters.
2. Platform: `Window.SetTextInput` → `zwp_text_input_v3` (enable/disable, surrounding text, cursor rectangle, content type, preedit, commit, delete surrounding text, done serials) → `Handler.OnTextInput`.

### 11.3 IME over D-Bus (X11, and Wayland without text-input-v3)
**Read:** SPEC §8.3 (the IME bullet), §8.11 "Input".
**Port from:** nothing in `reference/`. Implement the IBus and Fcitx5 D-Bus protocols from their public documentation (the IBus `InputContext` interface, Fcitx5's `org.fcitx.Fcitx.InputContext1`). If a detail is unclear, ask the user instead of guessing.
**Tasks:**
1. IBus: `org.freedesktop.IBus` → `CreateInputContext`; `ProcessKeyEvent`, `SetCursorLocation`, `FocusIn`/`FocusOut`; the signals `CommitText`, `UpdatePreeditText`, `DeleteSurroundingText`.
2. Fcitx5: its D-Bus input-method frontend (`org.fcitx.Fcitx5`, `CreateInputContext`), with the same mapping.
3. Choose whichever is running; neither means plain keys plus xkb compose.
**Tests:** the fake bus scripts IBus and Fcitx5 sessions, checking that preedit and commit reach `OnTextInput`.

### 11.4 EditableText
**Port from:** `rendering/editable.dart`, `widgets/editable_text.dart`, `text_selection.dart`, `text_editing_intents.dart`, `default_text_editing_shortcuts.dart`, `undo_history.dart`, `spell_check.dart` (skip; no spell checking in 1.0).
**Tests:** `widgets/editable_text_test.dart`, `editable_text_shortcuts_test.dart`, `undo_history_test.dart`, `rendering/editable_test.dart` (the relevant cases; there are many, so prioritize keyboard navigation, selection, composing and undo).
**Tasks:**
1. `RenderEditable` (caret, selection painting, composing underline).
2. `EditableText`, `TextEditingController`, `UndoHistory`.
3. The Linux shortcuts (word and line movement, select all, cut/copy/paste through 10.4's clipboard).
4. Mouse selection: double-click selects a word, triple-click a line.
5. IME preedit display. `gluttertest`'s `EnterText` now works.

### 11.5 Selection, context menus, forms, autocomplete, menus, tooltip
**Port from:** `widgets/selectable_region.dart`, `selection_container.dart`, `context_menu_controller.dart`, `context_menu_button_item.dart`, `system_context_menu.dart` (skip if mobile-only), `form.dart`, `autocomplete.dart`, `raw_menu_anchor.dart`, `raw_tooltip.dart` (if present; otherwise the widgets-level tooltip basis).
**Tests:** the matching `widgets/*_test.dart` files.
**Tasks:** `SelectableRegion`, `SelectionContainer`, the context-menu infrastructure, `Form`/`FormField[T]`, `RawAutocomplete[T]`, `RawMenuAnchor`, and the tooltip basis.

### 11.6 Primary selection and rich clipboard
**Read:** SPEC §3 (the "Data exchange" row), §8.11 "Data exchange".
**Tasks:**
1. Primary selection on Wayland (`zwp_primary_selection_device_manager_v1`) and X11 (`PRIMARY`): selecting text sets it, and middle-click pastes into `EditableText`.
2. Clipboard images (`image/png`) and files (`text/uri-list`) through a `services` extension API.
3. Large X11 transfers with `INCR`.
**Tests:** fake-platform tests; display tests that copy text between two windows of one test process.

### 11.7 `examples/editor`
**Tasks:** `examples/editor/main.go` using `WidgetsApp`:
- A multi-line `EditableText` editor with a line count, word count and cursor position in a status bar.
- Undo/redo shortcuts.
- A `Shortcuts` binding for Ctrl+S that writes the text to `$XDG_DATA_HOME/glutter-editor/notes.txt` (with a `context.Context`; errors shown in the status bar).
- A read-only `SelectableRegion` panel showing the saved file.
**Tests:** `gluttertest`: type, select a word, undo, save (with a temp directory).
**Proof:** B, `11.7-editor.png`: text with a visible selection and a caret, and the status bar.
**Manual check (user):** ask the user to type with IBus or Fcitx5 (e.g. Pinyin or Japanese) on Wayland and X11 and confirm that the preedit underline shows and commit works. Record the answer in `IMPLEMENTED.md`.
**Example:** `examples/editor`.

---

## M12: Material foundation

### 12.1 Port material-color-utilities
**Read:** SPEC §11.2 (Theming), §20 (license row).
**Port from:** `reference/material-color-utilities/dart/lib/` (`hct/`, `scheme/`, `dynamiccolor/`, `palettes/`, `quantize/` (only if `ColorScheme.fromImageProvider` is needed; skip otherwise), `utils/`, `contrast/`, `blend/`).
**Tests:** `reference/material-color-utilities/dart/test/` (port the HCT, CAM16, tonal palette, dynamic scheme and contrast tests).
**Files:** `material/internal/mcu/`.
**Tasks:** port HCT, CAM16, `TonalPalette`, `DynamicScheme`, every scheme variant (tonal spot, neutral, vibrant, expressive, fidelity, content, monochrome, rainbow, fruit salad) and contrast levels. Keep a NOTICE entry (Apache-2.0).

### 12.2 Color schemes, typography and ThemeData
**Port from:** `material/color_scheme.dart`, `colors.dart`, `typography.dart`, `text_theme.dart`, `theme_data.dart`, `theme.dart`, `material_state.dart` / `widgets/widget_state.dart`, `visual_density` (in `theme_data.dart`), `constants.dart`.
**Tests:** `material/color_scheme_test.dart`, `theme_data_test.dart`, `theme_test.dart`, `typography_test.dart`, `text_theme_test.dart` (the relevant cases).
**Tasks:**
1. `ColorScheme` + `ColorSchemeFromSeed` (on 12.1), `Colors`, `Typography` (2021; Linux uses the "Helsinki" set, as in `typography.dart`), `TextTheme`, `VisualDensity` (compact on desktop), `MaterialTapTargetSize`, `WidgetState`/`WidgetStateProperty[T]`.
2. `ThemeData` (`NewThemeData`, `CopyWith`) and `Theme`/`ThemeOf`/`AnimatedTheme`.
3. Platform brightness from 11.1 picks between light and dark when `MaterialApp` is given both.
4. Implement `glutter-gen copywith`: from a struct annotated `//glutter:copywith`, it generates the `XCopy` struct (all fields `Opt[T]`) and the `CopyWith` method (SPEC §12.3). Use it for `ThemeData`, `ColorScheme`, `TextTheme` and `TextStyle`.

### 12.3 Material, ink, icons and localizations
**Port from:** `material/material.dart`, `elevation_overlay.dart`, `shadows.dart`, `ink_well.dart`, `ink_decoration.dart`, `ink_ripple.dart`, `ink_splash.dart`, `ink_highlight.dart`, `icons.dart`, `material_localizations.dart`.
**Tests:** `material/material_test.dart`, `ink_well_test.dart`, `ink_paint_test.dart`, `ink_splash_test.dart`, `localizations_test.dart` (the relevant cases).
**Tasks:**
1. `Material` (type, elevation, surface tint, shape, shadows tuned to match Material 3 shadows using 2.9/3.5).
2. `Ink`, `InkWell`, `InkResponse`, `InkRipple` (the default on Linux), `InkHighlight`, `InkSplash`.
3. Implement `glutter-gen icons`: generate `material/icons_gen.go` from the codepoints in `material/icons.dart`, wired to the embedded Material Icons font.
4. English `MaterialLocalizations`.
**Proof:** A, `12.3-material-ink.png`: Material surfaces at elevations 0, 1, 3, 6, 8 and 12 in light and dark, plus an `InkWell` frozen mid-ripple. Render it through `gluttertest` into the proof scene registry.

### 12.4 MaterialApp, re-exports and m.RunApp
**Read:** SPEC §12.11, §12.12, §13.
**Port from:** `material/app.dart`, `material/page.dart` (`MaterialPageRoute`, `MaterialPage`), `page_transitions_theme.dart`, `scrollbar.dart` (only `MaterialScrollBehavior`).
**Tests:** `material/app_test.dart`, `page_test.dart` (the relevant cases).
**Tasks:**
1. Implement `glutter-gen reexport`: it writes `material/widgets_reexport_gen.go`, with type aliases (generic too) and thin wrapper functions for every exported identifier of `widgets` (and of the `foundation`, `painting`, `animation`, `gestures`, `services` and `ui` identifiers that Flutter's `material.dart` exports).
2. `MaterialApp` (title, theme, darkTheme, themeMode, home, routes, the navigator options, routerConfig, localizations, scroll behavior, debug banner), `MaterialPageRoute`, `MaterialPage`, the page transitions theme (the Linux default), and `m.RunApp`.

### 12.5 `examples/counter`
**Goal:** the reference example from SPEC §12.12, **character for character**, except for anything the user approves changing.
**Tasks:** `examples/counter/main.go`. Before the Scaffold exists, the counter can't use `Scaffold`/`AppBar`/`FloatingActionButton`. So implement the **minimum** of those three widgets needed for the counter as part of this step: `Scaffold` with `AppBar`, `Body` and `FloatingActionButton` slots and Material 3 styling. They get completed in 13.1 and 13.3. Mark them `// TODO(step 13.1)` / `// TODO(step 13.3)`.
**Tests:** `gluttertest`: tap the FAB three times → the text shows `3`; a golden test.
**Proof:** B, `12.5-counter.png` (after tapping 3 times: use `GLUTTER_DEV_TAPS=3`, read by the example in debug builds), showing the AppBar title "Counter", the text "You have pushed the button this many times:", the number 3 and the FAB with a "+" icon.
**Example:** `examples/counter`.

---

## M13: Material components

For every step in M13:
- Port each widget **with its component theme** (`XThemeData`, `XTheme`), its Material 3 defaults (the `_XDefaultsM3` classes in Flutter's files), and its tests from `packages/flutter/test/material/<file>_test.dart` (the relevant cases).
- Add a page for the components to `examples/gallery` (created in 13.1, see below). Each page is reachable from the gallery's navigation rail.
- **Proof:** B, `13.N-gallery-<page>.png`, the gallery opened on the new page (`GLUTTER_DEV_PAGE=<page>`), in light mode.

### 13.1 App structure 1, and the gallery shell
**Port from:** `material/scaffold.dart`, `app_bar.dart`, `app_bar_theme.dart`, `bottom_app_bar.dart`, `snack_bar.dart`, `snack_bar_theme.dart`, `banner.dart`, `banner_theme.dart`, `flexible_space_bar.dart`.
**Tasks:** complete `Scaffold`, `AppBar`, `SliverAppBar` (+ medium, large), `BottomAppBar`, `ScaffoldMessenger`, `SnackBar`, `MaterialBanner`. Create `examples/gallery` with a `NavigationRail`-like side list (a plain `ListView` until 13.2), a theme toggle (light/dark) in the app bar, and the first page, "App bars & snack bars".
**Proof:** `13.1-gallery-app-bars.png`.

### 13.2 App structure 2
**Port from:** `material/navigation_bar.dart`, `navigation_rail.dart`, `navigation_drawer.dart`, `drawer.dart`, `drawer_header.dart`, `tabs.dart`, `tab_controller.dart`, `tab_indicator.dart`, `bottom_sheet.dart`, and their theme files.
**Tasks:** every widget in SPEC §11.2 "App structure" not done in 13.1, plus `ShowModalBottomSheet`. Switch the gallery's side list to a real `NavigationRail`. New page: "Navigation & tabs".
**Proof:** `13.2-gallery-navigation.png`.

### 13.3 Buttons
**Port from:** `material/button_style.dart`, `button_style_button.dart`, `elevated_button.dart`, `filled_button.dart`, `outlined_button.dart`, `text_button.dart`, `icon_button.dart`, `floating_action_button.dart`, `floating_action_button_location.dart`, `segmented_button.dart`, and their theme files.
**Tasks:** every button in SPEC §11.2 "Actions" before `MenuAnchor`, in enabled, disabled, hovered, focused and pressed states. New page: "Buttons", showing every variant and state.
**Proof:** `13.3-gallery-buttons.png`.

### 13.4 Menus
**Port from:** `material/menu_anchor.dart`, `menu_style.dart`, `menu_theme.dart`, `menu_bar_theme.dart`, `menu_button_theme.dart`, `popup_menu.dart`, `popup_menu_theme.dart`, `dropdown.dart`.
**Tasks:** the rest of SPEC §11.2 "Actions", plus `ShowMenu`. Menus open inside the window's `Overlay` (SPEC §8.7). Include keyboard navigation and nested submenus. New page: "Menus", with a `MenuBar` (File/Edit/View, with shortcuts shown), a popup menu and dropdowns.
**Proof:** `13.4-gallery-menus.png`, with the File menu and one submenu open (`GLUTTER_DEV_OPEN_MENU=file/recent`).

### 13.5 Text fields
**Port from:** `material/input_decorator.dart`, `text_field.dart`, `text_form_field.dart`, `adaptive_text_selection_toolbar.dart`, `desktop_text_selection.dart`, `desktop_text_selection_toolbar.dart`, `desktop_text_selection_toolbar_button.dart`, `text_selection.dart`, `selection_area.dart`, `text_selection_theme.dart`.
**Tasks:** `InputDecoration`/`InputDecorator`, `TextField`, `TextFormField` (with `Form` validation), `DropdownButtonFormField`, `DropdownMenu` with `DropdownMenuTheme` and `DropdownMenuEntry` (from `material/dropdown_menu.dart` and `dropdown_menu_theme.dart`, moved from 13.4: they are text fields with a menu), the desktop context menu on right-click, and the material `SelectionArea`. New page: "Text fields" (filled, outlined, with errors, prefix/suffix, multi-line, password).
**Proof:** `13.5-gallery-text-fields.png`, with one field focused and one showing a validation error.

### 13.6 Selection controls and chips
**Port from:** `material/checkbox.dart`, `radio.dart`, `radio_group` (in `widgets/radio_group.dart` or `material/radio.dart`, whichever has it), `switch.dart`, `slider.dart`, `range_slider.dart`, `slider_theme.dart`, `chip.dart`, `input_chip.dart`, `filter_chip.dart`, `choice_chip.dart`, `action_chip.dart`, `chip_theme.dart`, `circle_avatar.dart`.
**Tasks:** the rest of SPEC §11.2 "Inputs", except Autocomplete and Search. New page: "Selection & chips".
**Proof:** `13.6-gallery-selection.png`.

### 13.7 Search and autocomplete
**Port from:** `material/autocomplete.dart`, `search_anchor.dart`, `search_bar_theme.dart`, `search_view_theme.dart`.
**Tasks:** `Autocomplete`, `SearchAnchor`, `SearchBar`. New page: "Search", with a search bar filtering a list of countries and an autocomplete field.
**Proof:** `13.7-gallery-search.png`, with suggestions open (`GLUTTER_DEV_QUERY=gr`).

### 13.8 Dialogs and pickers
**Port from:** `material/dialog.dart`, `dialog_theme.dart`, `date_picker.dart`, `calendar_date_picker.dart`, `date_picker_theme.dart`, `time_picker.dart`, `time_picker_theme.dart`, `date.dart`, `input_date_picker_form_field.dart`.
**Tasks:** every widget and `Show*` function in SPEC §11.2 "Pickers and dialogs". `ShowDialog[T]` returns `<-chan T` (SPEC §12.6). New page: "Dialogs & pickers".
**Proof:** `13.8-gallery-date-picker.png`, with the date picker dialog open (`GLUTTER_DEV_OPEN=datepicker`).

### 13.9 Display, part 1
**Port from:** `material/card.dart`, `card_theme.dart`, `list_tile.dart`, `list_tile_theme.dart`, `checkbox_list_tile.dart`, `switch_list_tile.dart`, `radio_list_tile.dart`, `expansion_tile.dart`, `expansion_tile_theme.dart`, `expansion_panel.dart`, `divider.dart`, `divider_theme.dart`, `badge.dart`, `badge_theme.dart`, `tooltip.dart`, `tooltip_theme.dart`.
**Tasks:** those widgets. Tooltips show on hover after the Material delay. New page: "Lists & cards".
**Proof:** `13.9-gallery-lists.png`, with one tooltip visible (`GLUTTER_DEV_HOVER=tooltip-demo`).

### 13.10 Display, part 2
**Port from:** `material/data_table.dart`, `data_table_theme.dart`, `paginated_data_table.dart`, `progress_indicator.dart`, `progress_indicator_theme.dart`, `refresh_indicator.dart`, `scrollbar.dart`, `scrollbar_theme.dart`, `stepper.dart`, `carousel.dart`, `carousel_theme.dart`, `chip.dart` (the `Chip` display variant, if not done).
**Tasks:** the rest of SPEC §11.2 "Display". New page: "Data & progress".
**Proof:** `13.10-gallery-data.png`.

### 13.11 Gallery completion (light and dark)
**Tasks:**
1. The gallery covers **every** component in SPEC §11.2. Add a test that lists the widget constructors in `material` and fails if one isn't used on some page.
2. A home page with a component index.
3. Theme seed color picker; light/dark/system mode.
4. The window title "Glutter – Material 3 gallery".
**Proof:** B, `13.11-gallery-light.png` and `13.11-gallery-dark.png`: the home page in both modes (`GLUTTER_DEV_THEME=dark`).
**Example:** `examples/gallery`.

---

## M14: desktop windowing and Wayland quality

### 14.1 Window decorations
**Read:** SPEC §8.2 "Window decorations", §8.1 (the libdecor row), §8.11, D16, §22 (the libdecor risk).
**Files:** `internal/platform/linux/wayland/decor/` (libdecor binding), `widgets/window_decoration.go`.
**Tasks:**
1. Order of preference: server-side decorations → libdecor → `WindowDecoration` (SPEC §8.2). Add `WindowConfig.Decorations` with `DecorationsAuto` and `DecorationsApp`.
2. Bind `libdecor-0.so.0`: `libdecor_new` with an error callback, `libdecor_decorate`, `libdecor_frame_set_title`, `_set_app_id`, `_set_min_content_size`, `_set_max_content_size`, `_map`, `_commit`, `libdecor_configuration_get_content_size`, `_get_window_state`, `libdecor_state_new`/`_free`, `libdecor_dispatch` (the fd is integrated into the loop). The frame callbacks (configure, close, commit, dismiss popup) are created once (SPEC §8.1 rule 2).
3. `WindowDecoration` widget: title, buttons limited by `wm_capabilities`, double-click to maximize, right-click for the window menu, edge resize and move.
4. Measure memory and first-window time with and without libdecor's GTK plugin; record them in `IMPLEMENTED.md`.
**Display tests:** decorations mode chosen per compositor (sway → server-side).
**Proof:**
- C, `14.1-ssd-sway.png`: the counter example with sway's server-side title bar.
- C (user desktop), `14.1-libdecor-gnome.png`: ask the user to run `go run ./examples/counter` on GNOME and take a window screenshot (e.g. with the GNOME screenshot tool, "Window" mode) saved to that path. It must show a native GNOME (Adwaita) title bar.
- B, `14.1-app-decoration.png`: the counter with `GLUTTER_DECORATIONS=app` showing `WindowDecoration`.

### 14.2 Multiple windows
**Read:** SPEC §8.7 (all of it).
**Port from:** `widgets/_window.dart` and `widgets/_window_linux.dart` (the API shapes only; the Linux implementation there uses GTK, so Glutter's backend is its own), `widgets/view.dart` (`ViewCollection`).
**Tasks:**
1. `ViewCollection`; `WindowController` + `Window`; `DialogWindowController` + `DialogWindow` (parent, modal; `xdg_dialog_v1` on Wayland, `_NET_WM_WINDOW_TYPE_DIALOG` + `WM_TRANSIENT_FOR` on X11).
2. One shared EGL context, made current per surface.
3. The binding keeps one `RenderView` per window; focus and the keyboard follow the active window.
4. `examples/multiwindow`: a main window with "New window" and "Open dialog" buttons; each new window shows its own counter; the dialog is modal over its parent.
**Tests:** `gluttertest` with several views over the fake platform.
**Display tests:** create and close 3 windows; the dialog's parent relation is visible to the compositor.
**Proof:** C, `14.2-multiwindow.png`: headless sway showing the main window, a second window and the dialog. Run it with `GLUTTER_DEV_OPEN=window,dialog`, read by the example in debug builds.
**Example:** `examples/multiwindow`.

### 14.3 Outputs and scaling
**Read:** SPEC §8.11 "Resizing and scaling", §8.2 rows `zxdg_output_manager_v1`, `wl_output` v4.
**Tasks:**
1. Logical output geometry (`zxdg_output_v1` / `wl_output` v4 names), and `Displays()` with refresh rates.
2. Moving between monitors with different scales re-renders at the new scale with no blurry frame.
3. X11: per-monitor DPI from XRandR + `Xft.dpi`.
**Display tests:** sway headless with two outputs at scales 1 and 2; move the window and assert the buffer size changes in the next frame.

### 14.4 Cursors, complete
**Tasks:** every `SystemMouseCursors` value mapped to `wp_cursor_shape_v1` shapes and to XCursor names (with Flutter's GTK-embedder fallback names); cursor size and theme from the settings (11.1), scaled per output; X11 equivalents.
**Tests:** table test covering every cursor name.

### 14.5 Live system settings
**Read:** SPEC §8.8.
**Tasks:** changing dark mode, accent color, text scale or "reduce animations" in system settings updates the running app immediately (`MediaQuery`, `ThemeMode.system`); XSETTINGS fallback on X11; locale from `LC_ALL`/`LC_MESSAGES`/`LANG`.
**Tests:** a fake-bus signal changes `MediaQuery.PlatformBrightness`.
**Manual check (user):** ask the user to toggle dark mode in GNOME Settings while the gallery is running, and confirm it switches. Record the answer.

### 14.6 Drag and drop with other apps
**Read:** SPEC §3 (the "Data exchange" row), §8.11 "Data exchange".
**Port from:** `widgets/drag_target.dart` (`Draggable`, `LongPressDraggable`, `DragTarget`).
**Tasks:**
1. In-app drag and drop (`Draggable` / `DragTarget`).
2. Platform drag and drop:
   - Wayland `wl_data_device` as source and target: `start_drag` with an icon surface, the actions copy/move/ask, MIME negotiation
   - X11 XDND v5
3. A bridge so `DragTarget` accepts external drops (files as `text/uri-list`, text) and `Draggable` can export data.
4. `examples/multiwindow` gains "drag a file onto this window to see its path".
**Display tests:** drag between two windows of the test process.
**Manual check (user):** drag a file from GNOME Files or Dolphin onto the example, and drag text from the example into a text editor. Record the results.

### 14.7 The remaining Wayland quality items
**Read:** SPEC §8.11 (every item), §8.2 (the remaining rows), §17 (the Wayland compatibility matrix).
**Files:** `scripts/wayland-matrix.sh`, `docs/wayland-checklist.md`.
**Tasks:**
1. `XDG_ACTIVATION_TOKEN` consumed at startup; activation requests.
2. `desktop.KeepScreenOn(bc, on bool) error` through idle inhibit.
3. Tablet/stylus input (`zwp_tablet_v2` → stylus `PointerData`); `wp_content_type_v1`.
4. Window icon (`xdg_toplevel_icon_v1`).
5. `scripts/wayland-matrix.sh` runs the display tests and the examples (with screenshots into a temp directory) under every headless compositor that's installed (weston, sway, `mutter --headless`, `kwin_wayland --virtual`). It prints a pass/fail table and lists the compositors that were skipped because they're missing.
6. `docs/wayland-checklist.md` has one checkbox per §8.11 item, per compositor and GPU in the SPEC §17 matrix, for the user to fill in.
**Done when:** the standard checks pass; `scripts/wayland-matrix.sh` passes on every installed compositor (paste its table into `IMPLEMENTED.md`). Ask the user to fill in the checklist for their machine.

### 14.8 X11 parity
**Read:** SPEC §8.3 (every item).
**Tasks:** EWMH states (maximize, fullscreen, minimize), `_NET_WM_ICON`, `_MOTIF_WM_HINTS` for `DecorationsApp`, XI2 touch, XRandR hot-plug, selections with `INCR`, XDND (from 14.6), all checked under Xvfb.
**Display tests (X11):** each item above.
**Proof:** B under `scripts/headless-x11.sh`, `14.8-x11-gallery.png` (the gallery on X11).

---

## M15: D-Bus services

### 15.1 Portal plumbing and OpenURI
**Read:** SPEC §8.9 (the table rows "Open URI", "Settings"; the closing paragraph).
**Tasks:**
1. The parent-window handle for portals: `wayland:<handle>` through `zxdg_exporter_v2`, `x11:<window id hex>`.
2. `desktop.OpenURI(ctx, bc, uri) error` through `org.freedesktop.portal.OpenURI`, falling back to `xdg-open`, then `OpenURIUnavailable`.
**Tests:** fake-bus request/response; route tests.

### 15.2 File dialogs
**Tasks:** `desktop.OpenFiles`, `desktop.SaveFile`, `desktop.SaveFiles` through `org.freedesktop.portal.FileChooser`: filters, multiple selection, directory mode, current folder and name. Cancelling returns a result with `Cancelled: true`, not an error; a missing portal gives `FileChooserUnavailable`.
**Tests:** fake-bus scripted responses (selected, cancelled, unavailable).

### 15.3 Notifications
**Tasks:** `desktop.ShowNotification(ctx, bc, summary, opts) (id, error)` through `org.freedesktop.Notifications` (actions, icon, urgency, replaces-id, timeout). Action and close signals arrive as callbacks on the UI thread. Inside Flatpak (detected by `/.flatpak-info`), use the portal instead. `CloseNotification`.
**Tests:** fake-bus notify, action invoke and close signal.

### 15.4 System tray
**Read:** SPEC §8.9 (the tray row, and the API sketch).
**Tasks:**
1. Export a `StatusNotifierItem` object (properties, signals, `Activate`, `SecondaryActivate`, `Scroll`) and register it with `org.kde.StatusNotifierWatcher`. Export `com.canonical.dbusmenu` for the menu (layout, properties, events, `LayoutUpdated` on rebuild).
2. `desktop.NewSystemTray(icon, child, opts)`: a widget whose rebuilds update the tray (SPEC §8.9). The icon is rendered to ARGB32 pixmaps at 16, 22, 24, 32 and 48 px. No watcher gives `TrayUnavailable`, reported once through `ErrorReporter`.
**Tests:** fake bus: register, menu layout, a click on a menu item calls its callback on the UI thread, tooltip and icon updates.

### 15.5 `examples/tray`
**Tasks:** `examples/tray/main.go`:
- A window with a note field, plus a tray icon whose menu has "Show window", "New notification", "Open file…", a separator and "Quit".
- Closing the window hides it (the app keeps running in the tray).
- "New notification" shows a notification with an "Open" action that brings the window back.
- "Open file…" uses `desktop.OpenFiles` and shows the chosen path.
**Tests:** fake-bus integration tests for each menu item.
**Proof:** C (user desktop), `15.5-tray-menu.png`: ask the user to run `go run ./examples/tray` (on KDE, or GNOME with the AppIndicator extension), open the tray menu and save a screenshot to that path. Also C (user desktop), `15.5-notification.png`, with the notification visible.
**Example:** `examples/tray`.

---

## M16: Accessibility

### 16.1 AT-SPI2 bridge: tree, roles, actions
**Read:** SPEC §8.10.
**Tasks:**
1. Get the accessibility bus address (`org.a11y.Bus.GetAddress`) and connect.
2. Watch `org.a11y.Status.ScreenReaderEnabled`, and turn the framework's semantics on and off to match.
3. Export one AT-SPI2 object per semantics node, implementing `Accessible`, `Component` and `Action`, with roles and states mapped from `SemanticsFlag`/`SemanticsRole` (write the full mapping table in code, with comments).
4. Register the application with the registry.
**Tests:** fake bus: the tree for a small widget tree, `DoAction` triggers a tap, focus events.

### 16.2 Text, value, selection and events
**Tasks:** the `Text`, `EditableText`, `Value` and `Selection` interfaces; the events state-changed, text-changed, text-caret-moved, children-changed and visible-data-changed.
**Tests:** fake-bus tests for each interface.
**Manual check (user):** ask the user to run `examples/gallery` with Orca, navigate with Tab, and confirm that buttons, text fields and checkboxes are announced. Record the answer.

---

## M17: Effects and performance

### 17.1 Path boolean operations
**Read:** SPEC §7 (`PathCombine`).
**Tasks:** `ui.PathCombine(op, a, b)` for difference, intersect, union, xor and reverse difference. Use a robust polygon-clipping algorithm on flattened curves (document the choice), and keep curves where possible.
**Tests:** goldens for every operation on overlapping circles and stars; fuzz test for robustness (no panics, bounded output).

### 17.2 Raster cache and GPU efficiency
**Read:** SPEC §9.1 (the "Raster cache" row), §15.
**Tasks:** cache a `RepaintBoundary` subtree as a texture once it's unchanged for 3 frames, with eviction; `eglSwapBuffersWithDamageKHR` when available; checks for redundant state changes.
**Tests:** a frame counter proves that cached layers aren't re-rasterized; display tests for damage.

### 17.3 Debugging aids
**Read:** SPEC §14.3.
**Port from:** `rendering/debug.dart`, `widgets/debug.dart`, `rendering/performance_overlay.dart`, `widgets/performance_overlay.dart`.
**Tasks:** every flag in SPEC §14.3 as a `DebugOptions` field, `DebugDump*`, the performance overlay (`MaterialApp.ShowPerformanceOverlay`), and `runtime/trace` regions around the frame phases.
**Proof:** B, `17.3-debug-paint.png`: the layout example with `DebugPaintSizeEnabled` (`GLUTTER_DEV_DEBUG_PAINT=1`).

### 17.4 Benchmarks and the performance targets
**Read:** SPEC §15.
**Files:** `docs/PERFORMANCE.md`.
**Tasks:**
1. Benchmarks (`go test -bench`) for each SPEC §15 metric, in `rendering`, `widgets` and `internal/gpu/soft`, plus `scripts/perf.sh`, which measures idle CPU, startup time and memory of the counter and gallery examples on the current machine.
2. Profile and fix until the targets are met.
3. Record the machine and the numbers in `docs/PERFORMANCE.md`.
**Done when:** every target is met, or the user has approved the exceptions you list.

---

## M18: 1.0

### 18.1 API review
**Read:** SPEC §12 (all of it).
**Tasks:**
1. Add `cmd/glutter-gen apicheck`. For every exported constructor and type in the public packages, it checks:
   - the `NewX(required..., opts ...XOpts)` shape, with `child`/`children` last
   - the doc comment ends with a `Flutter:` reference or `Glutter-specific:`
   - the enum zero values are `Unspecified`
   - there's no exported mutable package variable
2. Run it, then fix the violations or list them for the user.
3. Update SPEC §12.10 with every deliberate deviation found.

### 18.2 Documentation and examples
**Tasks:**
1. A `README.md` with installation (only Go is needed), a quick start (the counter), the Flutter → Glutter translation table (link to SPEC §12), runtime requirements, and screenshots taken from `docs/implemented-proof-images/`.
2. Check that every example in SPEC §19 exists, runs, and has a proof image.
3. Write a `docs/GUIDE.md` "For Flutter developers" page with 10 side-by-side translations.

### 18.3 Release checklist
**Tasks:** confirm and record in `IMPLEMENTED.md`:
- the standard checks
- the Wayland matrix (14.7) and the checklist filled in by the user
- the Orca check (16.2)
- the performance targets (17.4)
- the API check (18.1)

Then **ask the user** before tagging `v1.0.0` and pushing the tag.

---

## Tools for M19–M21

Install a missing tool only by asking the user (rule 7), with the command from this table.

| Tool | Needed from | Check | Install (Fedora) |
|---|---|---|---|
| Node.js | 19.1 (`scripts/test-wasm.sh`) | `node --version` | `sudo dnf install nodejs` |
| naga | 19.3 (WGSL → SPIR-V) | `naga --version` | `cargo install naga-cli --locked` |
| Mesa lavapipe | 20.1 | `ls /usr/share/vulkan/icd.d/lvp_icd.*.json` | `sudo dnf install mesa-vulkan-drivers` |
| Vulkan validation layers | 20.1 | `ls /usr/share/vulkan/explicit_layer.d/` lists `VkLayer_khronos_validation.json` | `sudo dnf install vulkan-validation-layers` |
| Vulkan headers | 20.1 (layout tests) | `ls /usr/include/vulkan/vulkan_core.h` | `sudo dnf install vulkan-headers` |
| Chromium | 21.1 | `chromium-browser --version` or `chromium --version` | `sudo dnf install chromium` |
| Firefox | 21.1 | `firefox --version` | `sudo dnf install firefox` |

---

## M19: Portability groundwork (1.1)

### 19.1 Per-OS backends and the js/wasm build
**Goal:** `GOOS=js GOARCH=wasm go build ./...`, `go vet` and the wasm unit tests pass, and nothing changes on Linux.
**Read:** SPEC §6.2, §6.3 (rules 1, 2, 7 and 8), §17 "Web unit tests", §23.1, D18.
**Files:** `internal/engine/backends_linux.go`, `backends_js.go`, `backends_other.go`; `foundation/web_js.go`, `foundation/web_other.go`; `scripts/test-wasm.sh`; build tags in `internal/platform/linux/...` (including `dl` and `wayland/fakecomp`) and in the purego files of `internal/gpu/gles`; `widgets/run_app.go`.
**Tasks:**
1. Put `//go:build linux` on every file of `internal/platform/linux/...` and on the files of `internal/gpu/gles` that use purego or EGL. Each package whose files are all tagged keeps an untagged `doc.go` (SPEC §6.3 rule 2).
2. Move the choice of the platform, the renderer and the font matcher out of `internal/engine/engine.go` and `widgets/run_app.go` (which imports `internal/text/fontconfig` today) into `internal/engine/backends_<goos>.go`. Linux keeps today's behavior exactly. On js and on other OSes, `Run` fails with `BackendUnavailable` for now (step 21.1 adds the web). No public package imports an OS-specific package.
3. `foundation.IsWeb`, true only under `js && wasm` (`// Flutter: foundation/constants.dart kIsWeb`).
4. `scripts/test-wasm.sh`: runs `GOOS=js GOARCH=wasm go test` for every package that has no OS tag, with `$(go env GOROOT)/lib/wasm` on `PATH` and a minimal environment (`env -i` with `HOME`, `PATH`, `GOCACHE`, `GOMODCACHE`, `GOFLAGS`): Go's wasm loader fails when the environment is larger than its limit. The tests of `fontscan` (system fonts) skip on js, with the reason.
5. The three wasm checks of rule 8 are standard from this step on (CLAUDE.md "Definition of done" lists them).
**Tests:** the js and other-OS backends return `BackendUnavailable` (route test, run by `scripts/test-wasm.sh`); `foundation.IsWeb` is false in the normal test run.
**Done when:** the default "Done when", and the display tests of steps 1.10 and 7.4 still pass.

### 19.2 Choosing the renderer
**Goal:** the engine chooses a renderer by `RunAppOpts.Renderer` or `GLUTTER_RENDERER`, with fallback, while GLES is still the only renderer on Linux.
**Read:** SPEC §9.6, §6.3 (the `SurfaceHandle` sketch), §14.1.
**Files:** `internal/engine/renderers.go`, `internal/engine/backends_linux.go`, `internal/gpu/surface.go`, `internal/platform/linux/wayland/window.go`, `internal/platform/linux/x11/window.go`, `widgets/run_app.go`, the `material` re-exports (regenerate with `go generate ./...`).
**Tasks:**
1. `RunAppOpts.Renderer string` and the environment variable `GLUTTER_RENDERER`, with the values of SPEC §9.6; `RendererUnknown` and `RendererUnavailable`. Until step 20.2, `vulkan` is `RendererUnavailable`.
2. The engine keeps an ordered list of renderer candidates per OS and chooses at the first window, as SPEC §9.6 says: a candidate is kept once it has presented its first frame; otherwise its error is logged once at Info level and the next one is tried. A renderer asked for by name never falls back. The Linux list is `gles` for now; step 20.7 puts `vulkan` before it.
3. `gpu.SurfaceHandle` gains `Surface uintptr`: the `wl_surface` on Wayland, the window again on X11. `Window` stays the `wl_egl_window`, which `gles` uses.
4. The startup debug log and the `GLUTTER_FRAME_STATS` lines name the renderer and its device.
**Tests:** a table test of the choice with fake candidates: asked for by name, `auto` with the first candidate failing (falls back, logs once), every candidate failing (the last error is returned), an unknown value, a known but unavailable value; route tests for `RendererUnknown` and `RendererUnavailable`.
**Display tests:** `examples/dev/window` runs with `GLUTTER_RENDERER=gles` and with `auto`.

### 19.3 WGSL shaders and the explicit device interface
**Goal:** the shader toolchain of D20 and the `explicit.Device` interface exist, with a fake device for tests.
**Read:** SPEC §9.3, D19, D20, §20 (the naga row).
**Files:** `cmd/glutter-gen/internal/shaders/`, `internal/gpu/explicit/device.go`, `internal/gpu/explicit/shaders/*.wgsl`, `internal/gpu/explicit/shaders_gen.go` and `*.spv`, `internal/gpu/explicit/fakedevice/`.
**Tasks:**
1. `glutter-gen shaders` runs `naga` on each `shaders/*.wgsl`: it validates the shader, writes `<name>.spv`, and writes `shaders_gen.go` with the WGSL text, the SPIR-V (through `embed`) and the bindings of each entry point (group, binding, kind), read from the WGSL declarations. The generated header records naga's version. `go generate ./internal/gpu/explicit` runs it.
2. A test that the generated files are up to date: it generates into a temporary directory and compares. Without `naga` on `PATH` it skips with a message; builds always use the checked-in files.
3. `explicit.Device`, `Encoder`, `Pass` and `Swapchain` as sketched in SPEC §9.3, with the design limits as `Limits`. In debug builds a call that breaks a limit panics with `GPULimitExceeded` (SPEC §14.2).
4. `fakedevice`: records every call (resources, passes, draws, copies) for unit tests, and checks the design limits.
5. The first shaders, ported from the GLES `blit` and `solid` shaders: `blit.wgsl` (frame texture → swapchain image) and `solid.wgsl` (instanced solid rectangles).
**Tests:** table tests of the generator's binding parser; the fake device rejects each broken limit (route tests for `GPULimitExceeded`).

---

## M20: Vulkan renderer

### 20.1 Vulkan loader, instance and device
**Goal:** Vulkan is loaded through purego and draws into an offscreen texture.
**Read:** SPEC §9.4, §8.1 (all rules), D17.
**Files:** `internal/gpu/vulkan/` (`lib.go`, `vk.go` with the function table, `structs.go`, `structs_layout_test.go`, `arena.go`, `instance.go`, `device.go`, `memory.go`).
**Tasks:**
1. Load `libvulkan.so.1` (`GLUTTER_VULKAN_LIBRARY` overrides it) and `vkGetInstanceProcAddr`; the function table with the functions SPEC §9.4 needs; `SymbolMissing` for a missing one. A test checks that no function in the table takes a struct by value.
2. Go mirrors of the Vulkan structs used, each with a layout test against `/usr/include/vulkan/vulkan_core.h`; the C-memory arena for create infos and the arrays they point to.
3. The instance (with `GLUTTER_VULKAN_VALIDATION=1`: the validation layer and the debug-utils messenger, the one callback, logging through the engine's logger), the choice of physical device of SPEC §9.4 (including `GLUTTER_VULKAN_DEVICE` and the CPU rule), the logical device and its queue, the memory allocator, the staging ring, fences, and command buffers for at most 2 frames in flight.
4. `explicit.Device` for Vulkan, offscreen only: buffers, textures, samplers, pipelines from the SPIR-V of step 19.3, bind groups (descriptor sets from a pool per frame), passes with dynamic rendering, copies, and `ReadTexture` (it waits for the fence).
5. Errors `VulkanLoadFailed`, `VulkanUnsupported`, `VulkanNoDevice` and `GPUOutOfMemory`, each with a route test.
**Tests:** the layout tests; the arena; the device choice as a table test over fake lists of physical devices.
**Display tests:** with lavapipe (`VK_DRIVER_FILES` pointing at `lvp_icd.*.json`) and validation on; they need Vulkan but no display: clear an offscreen texture, draw `solid` rectangles, read back and compare the pixels; no validation message.

### 20.2 Vulkan windows: surfaces and swapchains
**Goal:** a Glutter window presents through Vulkan, on Wayland and on X11.
**Read:** SPEC §9.4 (swapchain, damage), §9.3 "Frames", §8.11 "Frame pacing" and "Resizing and scaling", §9.6.
**Files:** `internal/gpu/vulkan/surface.go`, `swapchain.go`; `internal/gpu/explicit/renderer.go` (skeleton); `internal/engine/backends_linux.go`.
**Tasks:**
1. A `VkSurfaceKHR` from the `SurfaceHandle` (Wayland: `Display` and `Surface`; X11: the Xlib display and the window) and the swapchain of SPEC §9.4: format, the order of present modes, image count, recreation on `VK_ERROR_OUT_OF_DATE_KHR`, `VK_SUBOPTIMAL_KHR` and a new size. Errors `VulkanSurfaceFailed` and `VulkanSwapchainFailed`.
2. The skeleton of `explicit.Renderer`, implementing the engine's renderer: the frame texture, the clear to the background, the blit, and presenting with damage rectangles through `VK_KHR_incremental_present` when the device has it.
3. `GLUTTER_RENDERER=vulkan` works, with no fallback yet. `GLUTTER_SCREENSHOT` reads the frame texture back.
4. On Wayland, the order of SPEC §8.11: `ack_configure`, then the swapchain at the new size, then the present. A suspended window presents nothing. Several windows share the device.
**Display tests:** under headless sway with lavapipe and validation on: a window opens and presents its background; the resize test of step 3.7, run with the Vulkan renderer, never sees a buffer of the old size after `ack_configure`; on X11 (the server step 1.9's tests use), a window presents.

### 20.3 Shapes and rect clips on Vulkan
**Goal:** the explicit renderer draws every analytic shape.
**Read:** SPEC §9.1 table rows "Rect, RRect…", "Clips" (the scissor part) and "State changes"; §9.3.
**Port from:** `internal/gpu/gles/shapes.go` and `internal/gpu/gles/shaders/` (`shape.*.glsl`, `sdf.glsl`, `common.glsl`, `paint.glsl`). `gles` is the reference for these algorithms.
**Files:** `internal/gpu/explicit/renderer.go`, `shapes.go`, `batch.go`; `shaders/shape.wgsl`; the code moved from `gles` into `internal/gpu`.
**Tasks:**
1. Move the code that does not depend on GL (instance encoding, paint parameters and uniform layouts, batching keys) from `gles` into `internal/gpu`, so that both renderers use it. The `gles` tests pass unchanged.
2. From `gpu.Flatten`'s draw list to instanced draws batched by pipeline, texture and blend mode; the uniform ring with dynamic offsets aligned to 256 bytes; rect clips through the scissor.
3. Every analytic shape in WGSL (rect, rrect, rsuperellipse, oval, circle, DRRect, lines, points), drawing what the GLES shaders draw.
4. `examples/dev/canvas-tour` honors `GLUTTER_RENDERER`.
**Display tests:** the shape cells of `shapes-clips`, drawn through Vulkan, match the `soft` goldens within the tolerance `gles` uses; no validation message.
**Proof:** B, `20.3-vulkan-canvas-tour-shapes.png`: the shapes page of `examples/dev/canvas-tour` with `GLUTTER_RENDERER=vulkan`.

### 20.4 Paths, clip masks, images and text on Vulkan
**Goal:** general paths, antialiased clips, images and text through the explicit renderer.
**Read:** SPEC §9.1 table rows "General paths", "Text", "Images" and "Clips"; §9.3 (design limits, mipmaps).
**Port from:** `internal/gpu/gles/paths.go`, `clipmask.go`, `images.go`, and the text drawing of step 4.4.
**Tasks:**
1. The coverage atlas (`internal/gpu/atlas.go`, shared) in r8unorm textures, uploaded with rows aligned to 256 bytes.
2. Clip masks, as `gles` makes them.
3. Image textures with mipmaps made by the downsampling pass; bicubic sampling; nine-patch, atlas and vertices draws.
4. Glyphs through the path atlas, as `gles` draws them.
**Display tests:** the `shapes-basic`, `shapes-clips`, image and text scenes match the `soft` goldens.
**Proof:** B, `20.4-vulkan-canvas-tour-paths.png` (the paths page of `examples/dev/canvas-tour`) and `20.4-vulkan-text-tour.png` (`examples/dev/text-tour`), both with `GLUTTER_RENDERER=vulkan`.

### 20.5 Gradients, blend modes and layers on Vulkan
**Goal:** paint effects through the explicit renderer.
**Read:** SPEC §9.1 table rows "Gradients", "Blend modes" and "Layers"; §9.3 "Frames".
**Port from:** `internal/gpu/gles/layers.go`, `filters.go`, `shaders/blend.glsl`, `layer.*.glsl`, `filter.*.glsl`.
**Tasks:**
1. Gradient shaders (linear, radial, two-point conical, sweep, every tile mode) and image shaders.
2. The Porter-Duff modes through the pipeline's blend state; every other mode in a shader that reads a copy of the frame texture's region.
3. `SaveLayer`, opacity, color filters and layer pushes, in pooled textures.
**Display tests:** the `gradients` and `blend-modes` scenes match the `soft` goldens.
**Proof:** B, `20.5-vulkan-canvas-tour-blend.png` (the blend-mode page, `GLUTTER_RENDERER=vulkan`).

### 20.6 Effects, raster cache, snapshots and full parity on Vulkan
**Goal:** Vulkan draws everything `gles` draws.
**Read:** SPEC §9.1 table rows "BoxShadow / drawShadow", "Blur", "Layers", "Raster cache" and "Damage"; §9.3; §12.10 (the raster-cache and damage rows).
**Port from:** `internal/gpu/gles/effects.go`, `rastercache.go`, `renderer.go` (`Snapshot`).
**Tasks:**
1. The analytic shadow, the separable blur with downsampling, backdrop filters, shader masks and image filters.
2. The raster cache, with the rule of step 17.2.
3. `Snapshot` and `RasterizeScene` (`ui.Rasterizer`) through Vulkan.
4. Damage tracking (`gpu.DamageTracker`) into `VK_KHR_incremental_present`.
5. The parity test of step 3.6 over every golden scene, for Vulkan.
**Display tests:** the full parity test; the raster-cache and damage tests of `gles`, run for Vulkan.
**Proof:** B, `20.6-vulkan-gallery.png`: `examples/gallery` with `GLUTTER_RENDERER=vulkan`.

### 20.7 Vulkan by default, with GLES as the fallback
**Goal:** D17 holds: an app uses Vulkan where it works and GLES elsewhere, without being told.
**Read:** SPEC §9.6, §9.4 (device choice, device lost), §15, §17 (the Wayland matrix).
**Tasks:**
1. The Linux candidates for `auto` become `vulkan`, then `gles`. A Vulkan whose only device is a CPU gives GLES. Each fallback is logged once at Info level with its tagged error.
2. Device loss as SPEC §9.4 says (`VulkanDeviceLost`), tested with a fake device that reports a loss.
3. Run the benchmarks of step 17.4 and `scripts/perf.sh` with both renderers and record them in `docs/PERFORMANCE.md`. Vulkan meets SPEC §15 and is not more than 10% slower than GLES on any metric; otherwise list the exceptions for the user.
4. `README.md`: the runtime requirements and `GLUTTER_RENDERER`.
**Tests:** the choice with fake candidates: no Vulkan gives GLES; a CPU device gives GLES; `vulkan` asked for by name without Vulkan returns `VulkanLoadFailed` from `RunApp`; route tests.
**Display tests:** under headless sway: with `VK_DRIVER_FILES` pointing at a file that does not exist, an app falls back to GLES and runs; with lavapipe and `auto` it uses GLES (the CPU rule); with lavapipe and `GLUTTER_RENDERER=vulkan` it uses Vulkan.
**Manual checks:** ask the user to run `go run ./examples/gallery` on their desktop with no environment variables set, and to confirm that the log names `vulkan` and their GPU, and that resizing, moving between monitors and scrolling work; then once with `GLUTTER_RENDERER=gles`, to compare. Record the answers in `IMPLEMENTED.md`.
**Done when:** the default "Done when", the performance targets are met or the user approved the exceptions, and the manual checks are recorded.

---

## M21: Web

### 21.1 Web platform skeleton and glutter-web
**Goal:** `examples/counter` opens in a browser, drawn by `soft` into a 2D canvas.
**Read:** SPEC §23.1, §23.2, §23.3, §23.6 (settings), §23.8, §9.6 (the web candidates), §13, §17 "Browser tests".
**Port from:** `engine/src/flutter/lib/web_ui/lib/src/engine/view_embedder/`, `engine/src/flutter/lib/web_ui/lib/src/engine/browser_detection.dart`, `packages/flutter/lib/src/foundation/_platform_web.dart`.
**Files:** `scripts/fetch-reference.sh`, `internal/platform/web/`, `internal/gpu/canvas2d/`, `internal/engine/backends_js.go`, `cmd/glutter-web/`, `internal/webtest/`.
**Tasks:**
1. Add `engine/src/flutter/lib/web_ui` to the sparse paths of `scripts/fetch-reference.sh`, at the pinned commit, and run it.
2. The web `Platform`: `Run` and `Post` as SPEC §23.3 says; one window (a canvas in the host element, or the full page); size and device pixel ratio; frames through `requestAnimationFrame`; lifecycle (focus, `visibilitychange`); settings (SPEC §23.6); `Displays`; `TargetPlatform` from the browser; `HostElementNotFound`, `WindowUnsupported`.
3. `canvas2d`: draws with `soft` and puts the image into the canvas with `putImageData`, one `js.CopyBytesToJS` per frame (the web's last fallback, SPEC §9.6).
4. `backends_js.go`: the web platform, the renderer list (`soft` only for now) and the bundled fonts only.
5. `cmd/glutter-web` with `build`, `serve` and `shot` (SPEC §23.1, §23.8); the engine's capture on idle (step 7.4) posts the PNG on the web.
6. `internal/webtest`: the harness of SPEC §17 (an `httptest` server, the launcher for Chromium and Firefox with temporary profiles, killed by process group, and the endpoint the page posts its results to).
**Tests:** the parts of the platform that are plain Go (size math, device pixel ratio, config parsing, query parameters → environment), under `scripts/test-wasm.sh`; `glutter-web` (the `index.html` it makes, gzip serving).
**Browser tests:** in Firefox and Chromium, the first frame of `examples/counter` matches its `soft` golden; resizing the browser window gives a frame of the new size.
**Proof:** D, `21.1-web-counter-soft.png`: `examples/counter` in headless Firefox, drawn by `soft`.

### 21.2 Web input
**Goal:** mouse, touch, wheel and keyboard input on the web, as Flutter web delivers it.
**Read:** SPEC §23.4, §23.3.
**Port from:** `lib/web_ui/lib/src/engine/pointer_binding.dart`, `pointer_converter.dart`, `keyboard_binding.dart`, `key_map.g.dart`, `mouse/cursor.dart` (or the files that hold this code at the pinned commit); `packages/flutter/lib/src/services/browser_context_menu.dart`; the web names in `dev/tools/gen_keycodes/data`.
**Tests:** `lib/web_ui/test/engine/pointer_binding_test.dart` and `keyboard_binding_test.dart` (the relevant cases), as table tests of the conversion functions. These take plain Go values, not JavaScript objects, so they run under `scripts/test-wasm.sh`.
**Files:** `internal/platform/web/pointer.go`, `keyboard.go`, `keymap_gen.go`, `cursor.go`; `cmd/glutter-gen/internal/keys` (the web tables); `services` (`BrowserContextMenu`).
**Tasks:**
1. Pointer, wheel and touch input as SPEC §23.4 says.
2. The keyboard, with the generated tables and the synthesized modifier events; `preventDefault` from the framework's answer (SPEC §23.3).
3. Cursors, focus handling, and `BrowserContextMenu`.
**Browser tests:** the test program dispatches synthetic DOM events: three taps on the counter's button show 3; a key that a `Shortcuts` widget handles has `defaultPrevented`; wheel events scroll a `ListView`.
**Proof:** D, `21.2-web-scrolling.png`: `examples/scrolling` after a scripted wheel scroll.

### 21.3 Web text input, IME and clipboard
**Goal:** text editing on the web, with IMEs, virtual keyboards and the clipboard.
**Read:** SPEC §23.5, §23.3.
**Port from:** `lib/web_ui/lib/src/engine/text_editing/` (`text_editing.dart`, `composition_aware_mixin.dart`, `input_type.dart`, `input_action.dart`), `lib/web_ui/lib/src/engine/clipboard.dart`.
**Tests:** `lib/web_ui/test/engine/text_editing_test.dart` and `composition_test.dart` (the relevant cases).
**Tasks:**
1. The hidden text field, kept in sync with the editing state; composition; its placement at the caret; `inputmode` and `enterkeyhint`.
2. The clipboard as SPEC §23.5 says.
**Browser tests:** synthetic `beforeinput`/`input` events type into a `TextField`; a `compositionstart`/`compositionupdate`/`compositionend` sequence commits its text; paste through the `paste` event; keys sent while a clipboard read is pending do not deadlock (SPEC §23.3).
**Proof:** D, `21.3-web-editor.png`: `examples/editor` with text typed by the test script.
**Manual checks:** ask the user to run `go run ./cmd/glutter-web serve ./examples/editor` and to try an IME (for example IBus or Fcitx5 with a Chinese or Japanese input method) in Chrome and in Firefox. Record the answers.

### 21.4 WebGL 2 through gles
**Goal:** `gles` draws on the web through WebGL 2, with the same shaders.
**Read:** SPEC §9.1, §9.6, §6.3 rule 8, §22 (the risk about calls into JavaScript).
**Files:** `internal/gpu/gles/gl_purego.go` (Linux), `gl_js.go` and `context_js.go` (js).
**Tasks:**
1. Split the GL function table into a purego binding (Linux) and a WebGL 2 binding through `syscall/js`: a `js.Value` per GL object, and reused typed arrays for uploads.
2. The context from the canvas: `getContext("webgl2", {alpha, premultipliedAlpha, antialias: false, preserveDrawingBuffer: false, ...})`, matching SPEC §9.1. Handle what WebGL 2 lacks (BGRA, some `readPixels` formats, swap with damage). `webglcontextlost` and `webglcontextrestored` drop and recreate every resource, and the next frame is drawn whole. `WebGL2Unavailable` when there is no context.
3. The web renderer list becomes `webgl`, then `soft`.
**Tests:** both bindings have the same set of functions.
**Browser tests:** the parity test over every golden scene, in Chromium and in Firefox with WebGL 2, within the `gles` tolerance.
**Proof:** D, `21.4-web-gallery-webgl.png`: `examples/gallery` in Firefox with `GLUTTER_RENDERER=webgl`.

### 21.5 WebGPU
**Goal:** the explicit renderer draws on the web through WebGPU.
**Read:** SPEC §9.3, §9.5, §23.3.
**Files:** `internal/gpu/webgpu/`.
**Tasks:**
1. `explicit.Device` over `navigator.gpu`, as SPEC §9.5 says: adapter and device awaited at startup, before the listeners; the canvas context as the swapchain; `writeBuffer` and `writeTexture`; `ReadTexture` that finishes later; `Snapshot` through `soft`.
2. Errors `WebGPUUnavailable`, `WebGPUDeviceFailed` and `ShaderModuleInvalid`, with route tests.
3. The web renderer list becomes `webgpu`, `webgl`, `soft`.
**Browser tests:** the parity test over every golden scene, in Chromium with WebGPU (the flags it needs are kept in `internal/webtest`), and in Firefox when its WebGPU is on.
**Proof:** D, `21.5-web-gallery-webgpu.png`: `examples/gallery` in Chromium with WebGPU.

### 21.6 Web fallback, GPU loss and services
**Goal:** the web chooses its renderer as SPEC §9.6 says, survives a lost GPU, and has the services of SPEC §23.7.
**Read:** SPEC §9.6, §9.5 (device lost), §23.7.
**Tasks:**
1. `auto` tries `webgpu`, `webgl`, then `soft` at the first frame, with a new canvas element before each try.
2. A lost WebGPU device or WebGL context is recovered as SPEC §9.5 and step 21.4 say; WebGPU's last resort switches the page to WebGL 2.
3. `desktop.OpenURI` and `desktop.ShowNotification` on the web (SPEC §23.7). The other services return their `Unavailable` tags.
**Tests:** the choice with fake candidates on js (under `scripts/test-wasm.sh`); route tests.
**Browser tests:** Chromium with WebGPU turned off uses WebGL 2; with WebGL turned off too, `soft`; `GLUTTER_RENDERER=webgpu` without WebGPU fails with `WebGPUUnavailable`, which the loader shows; a refused notification permission gives `NotificationsUnavailable`.

### 21.7 Web examples, size and performance
**Goal:** the examples run on the web, within the web targets of SPEC §15.
**Read:** SPEC §15 (the web table), §19, §23.1, §22.
**Tasks:**
1. `examples/examples_test.go` builds every example except `multiwindow` and `tray` for js/wasm.
2. `scripts/perf-web.sh` measures the sizes, the time to first frame, idle CPU and frame times in Chromium (WebGPU) and Firefox (WebGL 2), with release builds.
3. Profile and fix until the targets are met. If calls into JavaScript dominate, use the remedy SPEC §22 names.
4. `docs/PERFORMANCE.md`: the web table. `README.md`: a "Web" section (building, serving, browsers, what the web lacks). `docs/GUIDE.md`: a note for Flutter web developers (renderers, fonts, `IsWeb`).
**Manual checks:** ask the user to open `go run ./cmd/glutter-web serve ./examples/gallery` in their Chrome and Firefox and try scrolling, the theme switch and a text field. Record the answers.
**Done when:** the default "Done when", the web targets are met or the user approved the exceptions, and the manual checks are recorded.

### 21.8 Release checklist for 1.1
**Tasks:** confirm and record in `IMPLEMENTED.md`:
- the standard checks, the display tests and the browser tests
- the manual checks of 20.7, 21.3 and 21.7
- the performance targets (20.7, 21.7)
- the API check (`go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow`)

Then **ask the user** before tagging `v1.1.0` and pushing the tag.

---

## M22: Fonts and trees for code editors (1.2)

These steps come from a request by the Emetos code editor, which is built on Glutter. Steps 22.1 to 22.3 are what it needs first; 22.4 releases them. Steps 22.5 to 22.8 follow, each on its own branch. The tests that need a monospace font use Go Mono from `golang.org/x/image/font/gofont/gomono` (already a dependency), so that they give the same result on every machine.

### 22.1 Fonts loaded at run time
**Goal:** an app loads TrueType and OpenType fonts under a family name while it runs, and the family is usable in `TextStyle`.
**Read:** SPEC §7, §10 ("Loaded fonts"), §12.10 (the rows on `LoadFontFromList`, `FontLoader`, `RunAppOpts.Fonts` and `RelayoutWhenSystemFontsChangeMixin`), §13, §14.1.
**Port from:** `packages/flutter/lib/src/services/font_loader.dart`, `packages/flutter/lib/src/painting/binding.dart` (`handleSystemMessage`, `systemFonts`), `packages/flutter/lib/src/rendering/object.dart` (`RelayoutWhenSystemFontsChangeMixin`). `dart:ui`'s `loadFontFromList` is not in `reference/`; SPEC §12.10 says what it does here.
**Files:** `internal/text/fonts.go`, `internal/text/layout/engine.go`, `ui/platform_dispatcher.go`, `services/font_loader.go`, `painting/binding.go`, `widgets/binding.go`, `widgets/run_app.go`, `docs/GUIDE.md`.
**Tasks:**
1. `text.Collection.AddFont(family string, data []byte) error`: a family can hold several fonts. Read each font's weight and slant (OS/2, and the `wght` and `ital` axes of a variable font). `Match` puts the loaded fonts of a family first, the closest to the requested weight and slant first, then the bundled font, then the system fonts. The same bytes under the same family are loaded once. `Collection.Generation()` grows with every change of the loaded fonts. An empty family takes the family name of the font (`FontFamilyMissing` when it has none); data that is not a font is `FontDataInvalid`.
2. `layout.Engine.LoadFontFromList(list []byte, family string) error`; the engine drops what it resolved for a style (`byStyle`, the faces per character) when the generation changes, so a family that was missing a moment ago now resolves to the loaded font.
3. `ui.PlatformDispatcher.LoadFontFromList(list, family) error` (`FontLoadUnsupported` when the text engine cannot load fonts) and `OnFontsChanged`, called after a font was added.
4. The widgets binding sets `OnFontsChanged` to `PaintingBinding.HandleSystemFontsChange`, and listens to `SystemFonts()`: it calls `SystemFontsDidChange` on every render object that has the method, in every view's render tree, and schedules a frame.
5. `services.FontLoader` as SPEC §12.10 says (`NewFontLoader`, `AddFont`, `AddFontBytes`, `AddFontAsset`, `Load`), with `FontLoaderReused`, `FontLoadCanceled`.
6. `widgets.RunAppOpts.Fonts []FontSource{Family, Data, Asset}`, loaded in `RunApp` before the first frame with the `AssetBundle` of `Assets`; `FontSourceInvalid` for a source with both or neither, `AssetNotFound` for a missing asset (the loader's own tag). The failure is returned by `RunApp`. `systemTextEngine` moves its work to a function that takes the sources and that `gluttertest` does not need.
7. `docs/GUIDE.md`: a section "Fonts" (a code editor's monospace font: loading, `FontFamily`, `FontFamilyFallback`, weights and italics).
**Tests:** table tests for `AddFont` (one font, a family of regular + bold + italic and which one `Match` puts first for each request, a variable font, the same bytes twice, a family from the font, invalid data); the generation; a paragraph that uses a family before and after it is loaded (widths of Go Mono: every glyph the same advance); `FontLoader` (order, reuse, a failing source, cancel); `RunApp` with `Fonts` on the fake platform (bytes and asset; the error of a bad source); a `RenderParagraph` laid out again after `LoadFontFromList` through the binding; route tests for every new tag.
**Display tests:** none. **Browser tests:** a font loaded from bytes is used on the web (the Go Mono widths), run with `GOOS=js` under `scripts/test-wasm.sh` for the pure parts.

### 22.2 Fonts in `gluttertest`
**Goal:** a widget test can show text in a font that is not Roboto, the same on every machine.
**Read:** SPEC §17, §12.10 (the `gluttertest` row).
**Files:** `gluttertest/tester.go`, `internal/renderingtest/renderingtest.go`, `gluttertest/doc.go`.
**Tasks:**
1. `gluttertest.Font{Family string; Data []byte}` and `Opts.Fonts []Font`. `New` builds a text engine with Roboto, Material Icons and these fonts (no system fonts) with `renderingtest.NewTextEngine(fonts ...)`; the engine of a test without `Fonts` stays the shared one. A font that fails to load fails the test with its tag; `Fonts` together with `TextEngine` fails the test (`tb.Fatalf`).
2. A golden test with monospace text: a `Text` in Go Mono at several sizes and weights (Go Mono has regular, bold, italic and bold italic: `gomono`, `gomonobold`, `gomonoitalic`, `gomonobolditalic`).
**Tests:** the engine of `Fonts` has the family (widths); the shared engine is untouched by another test's fonts; `Fonts` with `TextEngine`; a bad font. Golden: `gluttertest/testdata/goldens/monospace_text.png`, looked at.
**Proof:** none.

### 22.3 Fallback to the listed families first
**Goal:** `FontFamily`, then each `FontFamilyFallback` entry in order, then the system default.
**Read:** SPEC §10 ("Font fallback order"), §12.10 (the fallback row).
**Files:** `internal/text/fonts.go`, `internal/text/scan.go`, `internal/text/layout/engine.go`, `internal/platform/linux/fontconfig/fontconfig.go`, `internal/engine/backends_linux.go`.
**Tasks:**
1. `text.Aliaser` (optional on a `Matcher`): the family names that a name stands for. fontconfig: the `FC_FAMILY` values of the pattern after `FcConfigSubstitute` that a name that matches nothing (a probe name) does not get as well. fontscan: the family of the font it substitutes, when it differs from the one it gives for the probe name.
2. `Collection.Match` gives, for a family that is not generic, the loaded and bundled fonts, and the system fonts that belong to the family (or to one of its aliases); for a generic family (`sans-serif`, `serif`, `monospace`, `cursive`, `fantasy`, `emoji`, `math`) the whole list as before.
3. The engine's candidates are the families of the style, in order, then `sans-serif`; the rule of the last-resort `Fallback` by character stays.
**Tests:** a fake matcher that, like fontconfig, answers a missing family with the default sans font first: `FontFamily: "Missing", FontFamilyFallback: ["monospace"]` draws a Latin glyph with the monospace face; `FontFamily: "Go Mono"` (loaded) with a fallback `Roboto`: a glyph Go Mono lacks comes from Roboto; a system font that is an alias (`Arial` → `Liberation Sans`) is used; a missing family with no fallback uses the default; order of the candidates; the fontconfig and fontscan `Aliases` (skipped with the reason when the library or fonts are not there). A paragraph in the soft renderer: the same widths as Go Mono's advance.
**Display tests:** none.

### 22.4 Release 1.2
**Tasks:**
1. Run every check of the "Finishing a step" list and the API check; record them in `IMPLEMENTED.md`.
2. `README.md` and `docs/GUIDE.md` mention loading fonts; the SPEC version line says 1.2.
3. Tag `v1.2.0` on `main` and push the tag. The owner asked for this release in the request that added M22, so no further question is asked.

### 22.5 Font queries and the desktop's font settings
**Goal:** an app can ask which face a family resolves to, which families exist, and which fonts the desktop uses.
**Read:** SPEC §10 ("Font queries"), §8.8.
**Files:** `ui/platform_dispatcher.go`, `internal/text/`, `internal/text/layout/engine.go`, `internal/platform/linux/` (portal settings), `internal/platform/fake`, `internal/engine`, `ui/platform_configuration.go`.
**Tasks:**
1. `ui.ResolvedFont{Family, Path string; Index int; Origin FontOrigin; Weight int; Italic bool}` (`FontOriginLoaded`, `FontOriginBundled`, `FontOriginSystem`; the zero value `FontOriginUnspecified`) and `PlatformDispatcher.ResolveFont(family string, weight FontWeight, style FontStyle) (ResolvedFont, bool)`: the first face of the family's candidates (what a `TextStyle` with only that family draws a Latin letter with); false when the family has no face. `Collection.Families(ctx) ([]string, error)`, `PlatformDispatcher.InstalledFontFamilies() []string`: sorted, without duplicates, from fontconfig's `FcFontList` (or the footprints of fontscan), the bundled and the loaded fonts.
2. `PlatformConfiguration.UIFontFamily/UIFontSize/MonospaceFontFamily/MonospaceFontSize`, read from the settings portal's `org.gnome.desktop.interface` `font-name` and `monospace-font-name`, followed live; a Pango description (`Family [style] size`) parsed by a function with its own table test (styles, no size, quoted names).
3. The fake platform sets them for tests (`gluttertest` `SetPlatformConfiguration`-like helper that exists for the other settings).
**Tests:** the parser (table); `ResolveFont` for a loaded, a bundled and a missing family; `InstalledFontFamilies` with a fake matcher; the settings on the fake portal; fontconfig's list (skipped with the reason when the library is missing).

### 22.6 Text benchmarks and an LRU glyph cache
**Goal:** the cost of code-like paragraphs is measured, and the glyph path cache drops the oldest entries instead of everything.
**Read:** SPEC §10 ("Glyph outline cache"), §15, `docs/PERFORMANCE.md`.
**Files:** `internal/text/layout/paint.go`, `internal/text/layout/bench_test.go`, `painting/` or `gluttertest` benchmarks, `docs/PERFORMANCE.md`.
**Tasks:**
1. Benchmarks for building (`ParagraphBuilder`), laying out and painting (`Canvas.DrawParagraph` into a recorder, and through `soft`) a paragraph of 100 columns of monospace text with 5, 10 and 20 styled spans, with Go Mono; plus a 50-line page. Record `ns/op` and allocations in `docs/PERFORMANCE.md`.
2. The cache of glyph outlines (`maxCachedGlyphs = 1<<14`) evicts the least recently used entry (a list and a map), not everything; the same for the color glyph pictures if they are cleared the same way. A cache hit moves the entry to the front.
3. Profile the benchmarks once; fix what is the biggest avoidable cost if it is small and local, otherwise write it under "Pending" in `docs/PERFORMANCE.md`.
**Tests:** the cache (size bound, the oldest goes first, a hit protects an entry, the same outline after eviction), table-driven.

### 22.7 `TreeSliver`
**Goal:** Flutter's tree view.
**Read:** SPEC §11.3.
**Port from:** `packages/flutter/lib/src/widgets/sliver_tree.dart`, `packages/flutter/lib/src/rendering/sliver_tree.dart` if present, `packages/flutter/test/widgets/sliver_tree_test.dart`.
**Files:** `widgets/sliver_tree.go`, `rendering/sliver_tree.go` (if Flutter has the render object in `rendering`), `widgets/sliver_tree_test.go`, the generated `material` re-exports, `examples/scrolling` (a tree section).
**Tasks:** port `TreeSliver`, `TreeSliverNode`, `TreeSliverController`, `TreeSliverIndentationType`, `TreeSliverNodeCallback`, `TreeSliverNodeBuilder`, `RenderTreeSliver` and its parent data, with the toggle animation. Update SPEC §12.10 (the "not ported" row becomes the list of deviations).
**Tests:** every case of `sliver_tree_test.dart`, as table tests.
**Proof:** B, `22.7-tree-sliver.png`: `examples/scrolling` with a tree that has some nodes expanded.

### 22.8 `ReorderableListView`
**Goal:** Material's reorderable list.
**Read:** SPEC §11.3.
**Port from:** `packages/flutter/lib/src/material/reorderable_list.dart`, `packages/flutter/test/material/reorderable_list_test.dart`.
**Files:** `material/reorderable_list.go`, `material/reorderable_list_test.go`, the generated re-exports.
**Tasks:** port `ReorderableListView` (default and `builder`), its default drag handles for the platform (`ReorderableDragStartListener` on desktop), the proxy decorator and `buildDefaultDragHandles`, on `widgets.ReorderableList`. Update SPEC §11.2 and §12.10.
**Tests:** every case of `reorderable_list_test.dart` that does not need what Glutter lacks, as table tests; say which ones were skipped and why.
**Proof:** B, `22.8-reorderable-list-view.png`: `examples/scrolling` with a `ReorderableListView` mid-drag.

### 22.9 Tab stops in paragraph layout
**Goal:** a code editor's paragraph puts each `\t` on the next tab stop, and every query sees the tab's whole advance.
**Read:** SPEC §10 ("Tab stops", "Paragraph layout"), §12.10 (the tab stops row), §14.1 (the tags).
**Files:** `ui/text_style.go` (`ParagraphStyleOpts.TabSize`, `ParagraphStyle.TabSize`), `painting/text_painter.go`, `painting/text_style.go` (`GetParagraphStyleOpts`), `internal/text/layout/` (`paragraph.go`, `lines.go`, `paint.go`, a new `tabs.go`), tests in `internal/text/layout/tabs_test.go`, `painting/text_painter_test.go`, `ui/`; `docs/GUIDE.md`.
**Tasks:**
1. `ui.ParagraphStyleOpts.TabSize float64`: the distance between tab stops as a count of the advance of U+0020 in the paragraph's own font (SPEC §10). 0 means no tab stops. `NewParagraphStyle` panics with the tag `TabSizeInvalid` for a negative, `NaN` or infinite value. `(*ParagraphStyle).TabSize() float64`.
2. `painting.TextPainterOpts.TabSize`, `TextPainter.TabSize()` and `SetTabSize` (which marks the layout stale when the value changes), `TextPainterComputeWidthOpts.TabSize` and `GetParagraphStyleOpts.TabSize`, passed to `ui.ParagraphStyleOpts`.
3. The text engine: the tab width is `TabSize` times the advance of a space shaped with the paragraph's base style (zero, so that nothing changes, when the paragraph has no tab or no font). The advance of the runes is measured from the start of the line: line breaking (`breakLines`), the intrinsic widths, the width of a line, `ellipsize` and the hanging space at the end all use a function that gives the width of a rune range that starts at a given distance from the line start. A tab at the end of a line hangs. When a line is built, its tab glyphs get the advance of their stop (plus the letter and word spacing of their style), so that boxes, positions, glyph info, carets, justification and `LongestLine` follow from the glyphs. A tab draws nothing.
4. `docs/GUIDE.md` says how to turn it on.
**Tests:** tables, with Go Mono (the same on every machine): tabs at columns 0 to 9 of a line (a tab on a stop advances a whole width); a tab size of 1, 2, 4, 8 and 2.5; mixed with CJK (wide glyphs) and emoji; inside styled spans (bold, a bigger size, letter and word spacing); a right-to-left paragraph and a right-to-left run inside a left-to-right paragraph; under wrapping (a tab at the end of a line hangs, the next line starts its stops again, a word wider than the line); with `maxLines` and an ellipsis; justified; and, for each of these cases, `GetBoxesForRange`, `GetPositionForOffset`, `GetGlyphInfoAt`, `GetClosestGlyphInfoAt`, the line metrics, the intrinsic widths and the caret (`TextPainter.GetOffsetForCaret` after a tab is at the stop). `TabSize` 0 gives the layout of today for text with tabs (byte for byte, compared with a paragraph made without the option); the painter passes the option; `TabSizeInvalid` has a route test. A fuzz test builds random text with tabs and checks that every query is consistent (boxes tile each line, caret positions are monotonic).

### 22.10 A cache of shaped runs
**Goal:** building a paragraph again, when its spans mostly did not change, shapes only what changed.
**Read:** SPEC §10 ("Shaped run cache"), §12.10 (the cache row), §13, `docs/PERFORMANCE.md` (step 22.6 and "Pending").
**Files:** `internal/text/layout/` (`shape.go`, `engine.go`, a new `shapecache.go`, `lru.go`), `internal/text/layout/bench_test.go`, `docs/PERFORMANCE.md`.
**Tasks:**
1. Profile `CodeLineBuild` first and write the numbers in `docs/PERFORMANCE.md`: the cost of the shaping, and of what is around it (bidi, script segmentation, `SplitByFace`, `measure`).
2. The cache: the engine keeps the shaped glyphs of an itemized run (`shapeRun`), keyed as SPEC §10 says (text, face, features, direction, script, language, and the context HarfBuzz reads). A hit copies the glyphs with their clusters moved to the place of the run and scaled to the size; letter and word spacing are applied after it, as now. Bounded by a number of entries (4,096) and by bytes (8 MiB) with a least recently used order (the generic `lruCache` of step 22.6 gets a weight), UI thread only, emptied when the fonts change (`LoadFontFromList` and the `SystemFontsDidChange` path, through the font generation the engine already checks).
3. Make the rest of the build cheap enough that an unchanged line is at least 5 times faster than the 65 to 96 µs of step 22.6: a second cache of what is found out about a text (levels, pieces by script, line breaks, clusters, words), shortcuts for ASCII and left-to-right text, an array of the faces of the ASCII characters, a memory of the last styles looked up, one `ResolvedTextStyle` for each pushed style instead of copies, and no layout at build time (a paragraph is laid out when something asks). Every shortcut is checked against the general path by a test.
4. Benchmarks, in `bench_test.go` and `docs/PERFORMANCE.md`, with times and allocations: `CodeLineBuild` of an unchanged line (the same spans again), a line with one span changed (only the runs of that span shape: the test counts the calls of the shaper), and a page of 50 lines with one line changed (about the cost of one line). Keep the numbers of step 22.6 beside them.
**Tests:** the cache returns what fresh shaping returns, fuzzed text (Latin, Arabic and Hebrew, CJK, emoji, combining marks, tabs, newlines) and styles (sizes, weights, features, letter spacing), compared glyph by glyph with an engine whose cache is off; two runs with different contexts do not share an entry (Arabic joining at a run's edge; a combining mark at the start of a run); eviction respects the entry bound and the byte bound, and the oldest goes first; a hit protects an entry; `LoadFontFromList` and a system fonts change empty the cache; the sizes differ and the entry is shared; a run with a missing face is not cached.

### 22.11 Release 1.4
**Tasks:**
1. Run every check of the "Finishing a step" list and the API check; record them in `IMPLEMENTED.md`.
2. `docs/GUIDE.md` and `README.md` mention tab stops; the SPEC version line says 1.4.
3. Tag `v1.4.0` on `main` and push the tag. The owner asked for this release in the request that added steps 22.9 and 22.10 ("Release a new Glutter version tag when both are done"), so no further question is asked.

## M23: Windows for tray apps

This step comes from a request for an app built on Glutter (English Tutor) that has a system tray icon: pressing the window's ✕ should take the window off the screen and the task bar while the process and the tray icon keep running, and a click on the icon should bring it back. The owner chose the API. It was done on the branch `feat/window-hide` before it was written here.

### 23.1 Hiding a window (close to the tray)
**Goal:** an app hides a window for real (no surface, no task-bar entry, no input, no focus) and shows it again as it was, while the app keeps running.
**Read:** SPEC §8.2 ("Hiding a window"), §8.3 ("Hidden windows"), §8.7 ("Hiding", "Closing"), §8.11 ("Frame pacing"), §13 (the lifecycle), §12.10 (the hiding row), §23.2.
**Files:** `widgets/window_controller.go`, `ui/window_control.go`, `internal/platform/platform.go`, `internal/engine/engine.go`, `internal/platform/linux/x11/{lib,window,wmstate}.go`, `internal/platform/linux/wayland/{window,decoration,extras}.go`, `internal/platform/linux/wayland/decor/decor.go`, `internal/platform/linux/wayland/fakecomp/windowing.go`, `internal/platform/fake/`, `internal/platform/web/window_js.go`, `internal/renderhost/renderhost.go`, `gluttertest/{tester,windows}.go`, `examples/tray/`, `docs/GUIDE.md`.
**Tasks:**
1. `RegularWindowController.SetHidden(hidden bool)` and `IsHidden() bool`; `Activate` (and `SetMinimized(false)`) shows a hidden window first. The view, the widget tree and its state stay. Doc comments end with `// Flutter: no counterpart`, with a `// Deviation:` and a row in SPEC §12.10.
2. The request goes through `ui.PlatformDispatcher.SetWindowHidden` (`ui.WindowControlHost`) to `platform.Window.SetHidden(hidden) bool`, which says whether the platform can hide windows.
3. X11: withdraw the window per ICCCM (`XWithdrawWindow`, loaded through purego); show it by restoring `_NET_WM_STATE`, `XMapWindow` and `_NET_ACTIVE_WINDOW`. A withdrawn window is not minimized; the frame timer stops and the requests that would map it again do nothing.
4. Wayland: unmap with a null buffer and destroy the role objects (decoration, dialog, export, `xdg_toplevel`, `xdg_surface`, or the libdecor frame); show by making a new role on the same `wl_surface`, with the initial commit, and draw nothing before its configure. The idle inhibitor and what else hangs on the surface stay; a frame callback in flight is forgotten. Both the plain `xdg_toplevel` path and the libdecor path.
5. The web ignores it (returns false); the fake platform records it.
6. The engine asks a hidden window for no frame (the one wanted is asked for on show, presented whole) and derives the desktop lifecycle from the windows: `Hidden` when every window is hidden, `Resumed` when one has the focus, `Inactive` otherwise, after the view focus events of a change. A hidden window still counts as open: `RunApp` goes on, and closing, `ExitApplication` and `RequestAppExit` work as before.
7. `examples/tray` hides its window on close and shows it from the tray; SPEC and `docs/GUIDE.md` say how.
**Tests:** table tests in `widgets` (hide, show, `Activate` on a hidden window, state kept, lifecycle `Hidden` and frames, exiting with the only window hidden); the engine over the fake platform (lifecycle, frames, `Run` going on and ending on exit, focus between windows); Wayland against the fake compositor (the requests, both decoration paths, the EGL path); `glutter_display` tests that hide and show a real window on X11 (Xvfb, with the test window manager) and Wayland (headless sway, with libdecor too); the tray example's tests.
**Proof:** none (a hidden window shows nothing); a manual check on a real desktop of `go run ./examples/tray`: ✕ takes the window off the task bar, a click on the tray icon brings it back, "Quit" exits.

## M24: Errors to the fullest

The owner asked that `github.com/rm4n0s/errors` v0.2.0 is used to the fullest, the way its `AI_GUIDE.md` says, and that the requirement is written into this file. The rules are in "While you work" ("Errors") above, in CLAUDE.md and in SPEC §14.4. This step brings the code that existed before the requirement in line with them.

### 24.1 Errors the way `AI_GUIDE.md` says
**Goal:** every error of the module is made, returned, logged and tested as the v0.2.0 guide says, and a checker keeps it so.
**Read:** `AI_GUIDE.md` of `rm4n0s/errors` v0.2.0 (all of it), SPEC §14.1, §14.2, §14.4, CLAUDE.md ("Error handling").
**Files:** `go.mod`, `go.sum`, `cmd/glutter-gen/` (`run.go`, `errcheck.allow`, `internal/errcheck/`), every package that makes or returns an error, `widgets/binding.go` (the default reporter), `docs/`.
**Tasks:**
1. Move the dependency to v0.2.0 (`ToJson` returns one value and `FromJson` returns an `*Error`; `RemoveMetadata`, `SetMessage` and the `slog.LogValuer` are new). Fix what no longer builds.
2. `glutter-gen errcheck` (SPEC §14.4): the checker reads the module for Linux, `js/wasm` and the display and browser tags, tests included, and reports `std-errors`, `fmt-errorf`, `metadata-chain`, `metadata-pairs`, `sentinel-ctor`, `error-helper`, `error-rewrap`, `error-untagged`, `tag-branch`, `tag-literal` and `error-tojson`. `cmd/glutter-gen/errcheck.allow` lists the accepted places with a reason; `TestTheModuleKeepsTheErrorRules` runs it on the module. The check is part of the standard checks from this step on.
3. R4: the functions that only built and returned an error are gone; the constructor is called in the function that fails, and the route tests say so. Only the tables that turn a C error code into a tag stay (`errcheck.allow`).
4. R3: an error is tagged where it first appears (`NewErr` on the foreign call) and goes up as it is. The wraps of errors of this module (`NewErr`, `NewErrf` with `%w`, `fmt.Errorf`) are gone. The public tags of SPEC §14.1 are the same as before.
5. R5: every tag that `errors.New`, `NewErr` or `NewErrf` is given is a constant declared in the file that produces it (`tagX`; exported `TagX` where another package matches on it); code compares tags with constants or `errors.Is`; the one package-level `errors.New` is a struct-literal sentinel. A tag built at run time from a prefix stays an expression and is listed in `errcheck.allow`.
6. Logging: errors are logged as the `slog` attribute `"err"` (the default error reporter, `glutter-gen`, the run-time logs of the engine, the platform and the D-Bus services); no `ToJson` outside tests. A test replays a logged entry through `errors.ErrorJson` and `errors.FromJson`.
7. Update CLAUDE.md, SPEC §14.2, §14.4 and §18 (M24), and `docs/GUIDE.md` where it shows error handling.
**Tests:** the checker (a fixture module per rule, a clean fixture, the allow file, the flags, every tag of the checker has a route test); the default reporter's log entry replays; every route assertion that went through a removed helper or a removed wrap is updated; every tag still has a route test.
**Proof:** none. **Done when:** `go run ./cmd/glutter-gen errcheck -allow cmd/glutter-gen/errcheck.allow` reports nothing and the standard checks pass.

## Tools for M25–M26

Install a missing tool only by asking the user (rule 7), with the command from this table. `ANDROID_HOME` is the SDK (`$HOME/Android/Sdk` on the owner's machine, with `cmdline-tools/latest/bin`, `platform-tools` and `emulator` on `PATH`). The owner allowed reading and running what is inside `ANDROID_HOME`; everything a test writes goes into `.android-test/` at the module root. On 2026-10-23 every row but the last three was installed and checked.

| Tool | Needed from | Check | Install (Fedora) |
|---|---|---|---|
| NDK 30.0.16248370 | 25.1 | `ls $ANDROID_HOME/ndk/` | `sdkmanager "ndk;30.0.16248370"` |
| SDK command-line tools | 25.2 | `sdkmanager --version` | "Command line tools only" from developer.android.com, unzipped to `$ANDROID_HOME/cmdline-tools/latest` |
| platform-tools, build-tools 37.0.0, platform 37.2 | 25.2 | `ls $ANDROID_HOME/build-tools/37.0.0/aapt2 $ANDROID_HOME/platforms/android-37.2/android.jar` | `sdkmanager "platform-tools" "build-tools;37.0.0" "platforms;android-37.2"` |
| JDK 17+ (`javac`) | 25.2 (only to change the Java) | `javac -version` | `sudo dnf install java-25-openjdk-devel` |
| Emulator and the API 37 images | 25.2 | `emulator -accel-check` says KVM is usable; `ls $ANDROID_HOME/system-images/android-37.0 $ANDROID_HOME/system-images/android-37.2` | `sdkmanager "emulator" "system-images;android-37.0;google_apis;x86_64" "system-images;android-37.2;google_apis_ps16k;x86_64"` |
| `adb` | 25.2 | `adb version` | `sudo dnf install android-tools` (or the SDK's `platform-tools`) |
| API 26 image (the minimum API level) | 25.7 | `ls $ANDROID_HOME/system-images/android-26` | `sdkmanager "system-images;android-26;google_apis;x86_64"` |
| Vulkan validation layer for Android | 25.5 | `ls .android-test/vvl/x86_64/libVkLayer_khronos_validation.so` | the `android-binaries-*.zip` of the newest release at github.com/KhronosGroup/Vulkan-ValidationLayers/releases, unzipped into `.android-test/vvl/` |
| The owner's phone with USB debugging | 25.4 (manual checks) | `adb devices` lists it | Settings → About phone → tap "Build number" 7 times; Developer options → USB debugging |

---

## M25: Android platform (1.6)

The owner asked for Android support "like Flutter" on 2026-10-23 and chose: cgo only on Android (D21), a small Java embedding (D22), Vulkan with GLES as the fallback (D23), and the platform plus the Android behaviors of the framework (M26). SPEC §24 is the design; each step adds a "Decided in step" paragraph to the section it settles, as the web's steps did in §23.

### 25.1 Build tags and the Android check
**Goal:** the module builds and vets for `android/arm64` and `android/amd64`, an Android build has none of the desktop backends, and nothing changes on Linux or the web.
**Read:** SPEC §24 (the introduction, "Build tags"), §6.3 (rules 2, 7 and 9), §24.13 (the first bullet), D21.
**Files:** the build tags of `internal/platform/linux/...` and `internal/engine/backends_linux.go`; `internal/engine/backends_android.go`; `foundation/host_android.go`, `foundation/web_other.go`; `scripts/check-android.sh`; `scripts/fetch-reference.sh`; `cmd/glutter-gen/internal/errcheck` (and `apicheck` if it reads the module per OS).
**Tasks:**
1. `linux && !android` on every file that only the Linux desktop has: `internal/platform/linux/...` (Wayland, X11, xkb, the IME, fontconfig; `dl` keeps `linux` if `gles` and `vulkan` use it) and `internal/engine/backends_linux.go` with its tests. Each package whose files are then all tagged keeps its untagged `doc.go`. The purego files of `gles` and `vulkan` keep `linux`. The pure-Go packages (`internal/dbus`, `desktop`) get no OS tag (SPEC §6.3 rule 2); if an Android build reaches `internal/platform/linux` through another import, the import is cut where it starts.
2. `internal/engine/backends_android.go`: `Run` fails with `BackendUnavailable` for now (step 25.3 adds the platform), no renderer candidates, no system font matcher (step 25.10).
3. `foundation/host_android.go`: the host platform is `TargetPlatformAndroid`; `web_other.go` becomes `!(js && wasm) && !android`.
4. `scripts/check-android.sh`: finds the NDK (`ANDROID_NDK_HOME`, else the newest `$ANDROID_HOME/ndk/*`) and runs `go build ./...` and `go vet ./...` for `android/arm64` and `android/amd64` with `CGO_ENABLED=1` and the NDK's clang for API 26 (`aarch64-linux-android26-clang`, `x86_64-linux-android26-clang`). Without an NDK it fails and prints the install command. It is a standard check from this step on (rule 8, CLAUDE.md).
5. `glutter-gen errcheck`: an `android/arm64` pass with `CGO_ENABLED=1` and the NDK's clang, so that the `*_android.go` files are checked; without an NDK it fails with `ErrCheckAndroidNDKNotFound` and the install command. The same for `apicheck` if it reads the module per OS.
6. `scripts/fetch-reference.sh`: add `engine/src/flutter/shell/platform/android` (the Java embedding and its tests) and `engine/src/flutter/impeller/renderer/backend/vulkan` (the driver deny list and the swapchain), at the pinned commit, and run it.
**Tests:** `go list -deps` of `examples/counter` for `GOOS=android` has no package of `internal/platform/linux` (it needs no NDK); the Linux and js lists are unchanged; the route test of `ErrCheckAndroidNDKNotFound`.
**Done when:** the default "Done when", `scripts/check-android.sh` passes, and the display tests of steps 1.10 and 7.4 still pass.

### 25.2 The Java embedding and `glutter-android`
**Goal:** `go run ./cmd/glutter-android run ./examples/dev/android-hello` builds an APK, installs it on the emulator and shows the program's log lines; `main` runs on its own thread and the activity finishes when it returns.
**Read:** SPEC §24.1, §24.2, §24.3 ("Two threads", "`main`"), §24.9 ("Directories", "Logging"), §24.13 ("Device tests"), D22, D24, CLAUDE.md ("Don't": processes).
**Port from:** `shell/platform/android/io/flutter/embedding/android/FlutterActivity.java` (`onCreate`, the launch flow) and `FlutterActivityAndFragmentDelegate.java` (the order of the setup), only the parts this step needs.
**Files:** `internal/androidtool/` (`sdk.go`, `manifest.go`, `apk.go`, `sign.go`, `java/io/github/rm4n0s/glutter/{GlutterActivity,Native}.java`, `classes.dex`), `cmd/glutter-android/`, `cmd/glutter-gen/` (`android-dex`), `internal/platform/android/` (`doc.go`, `jni_android.go`, `main_android.go`, `log_android.go`, `env_android.go`, and the plain-Go files), `internal/androidtest/`, `examples/dev/android-hello/`, `.gitignore` (`.android-test/`).
**Tasks:**
1. The Java classes `GlutterActivity` and `Native` (SPEC §24.2): `onCreate` copies the `GLUTTER_` extras and the app's directories into the environment (`Native.setenv`), loads `libapp.so` and calls `Native.start`; the activity finishes when Go reports that `main` ended. The other classes come in the steps that need them.
2. `glutter-gen android-dex` (SPEC §24.2) and a test that the checked-in `classes.dex` is up to date (skips without `javac`).
3. `internal/androidtool`: the SDK and NDK finder with its tags (SPEC §24.1), the generated manifest (with Flutter's `configChanges`: `orientation|keyboardHidden|keyboard|screenSize|smallestScreenSize|locale|layoutDirection|fontScale|screenLayout|density|uiMode`), the `go build -buildmode=c-shared` per ABI, `aapt2 link`, the dex and the libraries, `zipalign -P 16`, the debug key made with Go's `crypto`, `apksigner`.
4. `internal/platform/android`: `JNI_OnLoad`, `Native.start` running `main.main` on a goroutine locked to a new OS thread, the end of `main` (finish, exit code), standard output and error to `logcat` (SPEC §24.9), the directories and the extras.
5. `cmd/glutter-android` with `build`, `install` and `run` (SPEC §24.1); `-device` picks the device, else the only one connected, else an error that lists them.
6. `internal/androidtest`: the harness of SPEC §24.13: it creates `glutter-37` and `glutter-37-16k` in `.android-test/`, starts the emulator headless in its own process group under `timeout -k` with its own `adb` server port and `HOME`, waits for `sys.boot_completed`, installs, starts with extras, waits for the app to end, reads its `logcat` lines, and stops the emulator and the `adb` server. A test that nothing it started is still running.
7. `examples/dev/android-hello`: logs a line, the `GLUTTER_` variables it got and its directories, and exits with the code `GLUTTER_DEV_EXIT` names (debug builds only).
**Tests:** table tests of the finder (temporary SDK trees: none, no build-tools, no platform, several versions), the manifest (golden text), the command lines the builder runs (a fake runner), the zip layout (the libraries stored and 16 KB-aligned, the dex, the manifest), the key (made once, reused); route tests of every tag.
**Device tests:** on `glutter-37` and on `glutter-37-16k`: `android-hello` logs its line, sees an extra, has `HOME` in its files directory, exits with code 3 and its activity is gone; `llvm-readelf` shows 16 KB-aligned segments in both libraries.
**Proof:** none (nothing is drawn yet).

### 25.3 The Android platform: looper, surface, frames and `soft`
**Goal:** `examples/counter` shows its first frame on the emulator, drawn by `soft` into the window.
**Read:** SPEC §24.2 ("One view"), §24.3, §24.4 (`SurfaceKindAndroid`, `soft`), §24.13 (proof method E), §13, §9.6.
**Port from:** `FlutterView.java` and `FlutterSurfaceView.java` (the surface's life), `shell/platform/android/vsync_waiter_android.cc` (frames from `AChoreographer`).
**Files:** `internal/platform/android/` (`platform_android.go`, `loop_android.go`, `window_android.go`, `surface_android.go`, and plain-Go `metrics.go`, `frames.go`, `surfacestate.go`), `java/.../GlutterView.java`, `internal/gpu/surface.go` (`SurfaceKindAndroid`), `internal/gpu/nativewindow/`, `internal/engine/backends_android.go`, `internal/engine/screenshot.go`, `cmd/glutter-android` (`shot`).
**Tasks:**
1. The UI thread's `ALooper`, the `eventfd` behind `Post`, and the frames from `AChoreographer` (SPEC §24.3).
2. `GlutterView` (a `SurfaceView`) and the surface handshake: `surfaceCreated`, `surfaceChanged`, and `surfaceDestroyed` waiting for the renderer to let go (SPEC §24.3 "The one wait").
3. The platform: `Run`, `Post`, one window (`WindowUnsupported` for a second), `RequestFrame`, the size and the device pixel ratio, `Displays` (density and refresh rate), a first lifecycle (`Resumed` while the activity is resumed, `Hidden` while it is stopped; step 25.9 completes it), settings with their defaults (step 25.7), a clipboard that fails with `ClipboardUnavailable` (step 25.8), no services.
4. `internal/gpu/nativewindow` (SPEC §24.4 `soft`); the Android renderer list is `soft` for now, and `vulkan` and `gles` are `RendererUnavailable` until steps 25.4 and 25.5.
5. Self-capture on Android: the PNG goes to the app's files directory; `glutter-android shot` (proof method E, both modes).
**Tests:** the plain-Go parts: metrics, merging frame requests, the surface state machine (created, changed, destroyed while a frame is drawn, destroyed with no renderer) with fakes; route tests.
**Device tests:** the first frame of `examples/counter` equals its `soft` golden; turning the emulator (`adb emu rotate`) gives a frame of the new size; Home and back to the app draws again; the surface destroyed during a frame neither crashes nor blocks longer than the limit.
**Proof:** E, `25.3-android-counter-soft.png`.

### 25.4 GLES on Android
**Goal:** `gles` draws on Android through EGL, with the same shaders, at parity with `soft`.
**Read:** SPEC §24.4 (GLES, "A lost surface"), §9.1, §9.6.
**Files:** `internal/gpu/gles/egl.go` (`SurfaceKindAndroid`, the Android library names), `internal/engine/backends_android.go`, a parity test program for the device tests.
**Tasks:**
1. EGL on the `ANativeWindow`: `libEGL.so` and `libGLESv3.so`, the config, `eglCreateWindowSurface`; the context outlives the surfaces (SPEC §24.4). `EGLLoadFailed` and the other EGL tags as on Linux.
2. The Android renderer list becomes `gles`, `soft`.
3. A parity program that draws every golden scene with the chosen renderer and writes the images for the device test.
**Tests:** the choice of the EGL config (plain Go, as on Linux); the surface kinds.
**Device tests:** parity over every golden scene with `gles` on `glutter-37`, within the `gles` tolerance; Home and back keeps the textures (no new uploads of the atlases); `GLUTTER_RENDERER=gles` given as an extra is used.
**Proof:** E, `25.4-android-gallery-gles.png`: `examples/gallery` with `-renderer gles`.
**Manual checks:** ask the user to run `go run ./cmd/glutter-android run -env GLUTTER_RENDERER=gles ./examples/gallery` on their phone and to scroll and switch the theme. Record the answers and the renderer line of the log.

### 25.5 Vulkan on Android, and choosing the renderer
**Goal:** the explicit renderer draws on Android through Vulkan, `auto` chooses as SPEC §24.4 says, and the validation layer finds nothing.
**Read:** SPEC §24.4, §9.3, §9.4, §9.6, D23, §24.13 ("Vulkan validation").
**Port from:** `impeller/renderer/backend/vulkan/driver_info_vk.cc` (the deny list), the pre-rotation of `impeller/renderer/backend/vulkan/swapchain/` (or the files that hold it at the pinned commit).
**Files:** `internal/gpu/vulkan/surface.go`, `swapchain.go`, `instance.go`; `internal/gpu/explicit` (load and store operations); `internal/engine/backends_android.go`; `internal/androidtool` (`-vulkan-validation`).
**Tasks:**
1. `VK_KHR_android_surface` and `libvulkan.so`; the swapchain's `preTransform` from `currentTransform`, with the frame drawn rotated (SPEC §24.4).
2. The render passes of `explicit` checked for tile-based GPUs (SPEC §24.4), on every platform: the goldens and the Linux parity must not change.
3. `auto` on Android: API 29, Vulkan 1.1, the deny list (ported as a table, tested), the first frame presented; the list becomes `vulkan`, `gles`, `soft`.
4. `glutter-android build -vulkan-validation <dir>` packs the layer for the device tests (SPEC §24.13).
**Tests:** the deny list (table: driver, version, API level → allowed); the choice with fake candidates on Android; the pre-rotation transform for the four rotations; route tests.
**Device tests:** parity over every golden scene with `vulkan` and validation on, in portrait and landscape; `auto` on the emulator logs its choice and why; `GLUTTER_RENDERER=vulkan` on an emulator started without Vulkan (`-feature -Vulkan`) fails with its tag and `auto` uses `gles`.
**Proof:** E, `25.5-android-gallery-vulkan.png`, and with `-screen` in landscape, `25.5-android-gallery-landscape.png`.
**Manual checks:** ask the user to run `go run ./cmd/glutter-android run ./examples/gallery` on their phone, read the renderer and device from the log, turn the phone, and scroll. Record the answers.

### 25.6 Touch, mouse, stylus and keys
**Goal:** input on Android as Flutter's embedding delivers it.
**Read:** SPEC §24.5, §24.3 ("Events"), §24.13 ("Debug-only scripted events").
**Port from:** `AndroidTouchProcessor.java`, `KeyboardManager.java`, `KeyEmbedderResponder.java`, `KeyboardMap.java` (generated in Flutter from `android_keyboard_map_java.tmpl`), `MouseCursorPlugin.java`; the Android names in `dev/tools/gen_keycodes/data`.
**Tests:** `AndroidTouchProcessorTest.java`, `KeyboardManagerTest.java` and `KeyEmbedderResponderTest.java` (the relevant cases), as table tests of the plain-Go conversions.
**Files:** `internal/platform/android/` (`pointer.go`, `keyboard.go`, `keymap_gen.go`, `cursor.go`, and the `_android.go` glue), `java/.../GlutterView.java`, `cmd/glutter-gen/internal/keys` (the Android tables).
**Tasks:**
1. Pointers, hover, scroll and the mouse buttons (SPEC §24.5), with the historical samples; the Java side copies the values out of the `MotionEvent`.
2. Keys with the generated tables, the synthesized modifier and lock events, and the dispatch again of what the framework did not handle (SPEC §24.5).
3. Mouse cursors through `PointerIcon`.
4. `GLUTTER_DEV_EVENTS` for Android (SPEC §24.13) with `tap`, `swipe`, `key` and `wait`; the later steps add theirs.
**Device tests:** three `adb shell input tap` on the counter's button show 3; a swipe scrolls `examples/scrolling`; a key that a `Shortcuts` widget handles is taken, and Back, which no widget handles, reaches the activity.
**Proof:** E, `25.6-android-scrolling.png`: `examples/scrolling` after a scripted swipe.
**Manual checks:** ask the user to try on their phone: a fling in `examples/scrolling`, a two-finger gesture in the gallery, and, if they have one, a mouse or a stylus. Record the answers.

### 25.7 Insets, system UI, feedback and settings
**Goal:** the app draws edge to edge with the right insets, controls the system bars and the orientation, gives haptic feedback, and follows the system settings.
**Read:** SPEC §24.7, §24.13 (`glutter-26`).
**Port from:** `PlatformPlugin.java` (system chrome, haptics, sounds), `SettingsChannel.java` and its callers, the viewport metrics of `FlutterView.java` (`onApplyWindowInsets`); the framework side: `services/system_chrome.dart`, `services/haptic_feedback.dart`, and the system UI style of `rendering/view.dart` (`_updateSystemChrome`) where it is not ported yet.
**Tests:** `services/system_chrome_test.dart`, `services/haptic_feedback_test.dart`, and the system chrome cases of `rendering/view_test.dart` and `material/app_bar_test.dart` (the relevant cases).
**Files:** `services/system_chrome.go`, `services/haptic_feedback.go`, `widgets/binding.go` (the hooks), `rendering/view.go`, `ui` (the host interfaces), `internal/engine`, `internal/platform/android/` (`insets.go`, `settings.go`, `systemui.go` and their glue), `java/...`.
**Tasks:**
1. Edge to edge, and `ViewPadding`, `ViewInsets` (the keyboard, completed in step 25.8) and `SystemGestureInsets` from the insets, with the calls below API 30.
2. The framework's `SystemChrome` (SPEC §24.7), reached through a host interface of `ui.PlatformDispatcher` as the other platform services are; the overlay style of the `AnnotatedRegion` sent after each frame. On Linux and the web the calls do nothing.
3. `HapticFeedback` and `SystemSound` on Android; nothing elsewhere.
4. The settings (SPEC §24.7) and their changes; `Displays` from `DisplayManager`; `KeepScreenOn`; fullscreen as immersive mode; the requested orientation.
5. The harness creates `glutter-26`; the device tests of this step run on it too.
**Device tests:** on `glutter-37` and `glutter-26`: the app bar of the gallery sits below the status bar (`MediaQuery.padding.top` equals the status bar height `dumpsys window` reports); `cmd uimode night yes` makes the theme dark; `settings put system font_scale 1.5` scales the text; `settings put global animator_duration_scale 0` turns animations off; `SetPreferredOrientations` landscape turns the activity; immersive mode hides the bars.
**Proof:** E with `-screen`, `25.7-android-gallery-dark-insets.png`: the dark gallery under the status bar, with light status bar icons.
**Manual checks:** on the user's phone (with a display cutout and gesture navigation, if it has them): the app bar below the cutout, nothing under the gesture bar, a haptic tick from a long press. Record the answers.

### 25.8 Text input, the soft keyboard and the clipboard
**Goal:** text fields work with the soft keyboard and IMEs as in a Flutter app, the `Scaffold` moves with the keyboard, and copy and paste work with other apps.
**Read:** SPEC §24.6, §23.5 ("Decided in step 21.3", the contract), §24.3.
**Port from:** `TextInputPlugin.java`, `InputConnectionAdaptor.java`, `ListenableEditingState.java`, `ImeSyncDeferringInsetsCallback.java`, the clipboard of `PlatformPlugin.java`.
**Tests:** `InputConnectionAdaptorTest.java`, `ListenableEditingStateTest.java` and `TextInputPluginTest.java` (the relevant cases, as Go tables of the plain-Go model and as device tests where they need the Java class).
**Files:** `java/.../GlutterInputConnection.java`, `GlutterView.java`; `internal/platform/android/` (`textinput.go`, `clipboard.go` and their glue); `ui` (additions to the contract), `services/text_input.go` if the contract grows.
**Tasks:**
1. The input connection and its copy of the editing state (SPEC §24.6); what the contract needs beyond Linux and the web, added without changing the old fields.
2. The soft keyboard, `EditorInfo` from the configuration, the editor action.
3. The keyboard's insets and their animation (API 30 and later).
4. The clipboard (SPEC §24.6).
5. `GLUTTER_DEV_EVENTS`: `text:` and `compose:` through the input connection.
**Device tests:** scripted `text:` types into a `TextField` of `examples/editor`; `compose:` commits its text; the action of the keyboard submits a single-line field; a password field asks for a password keyboard (`dumpsys input_method` shows the `inputType`); copy in the app and `cmd clipboard` (or a second app) read the text, and paste brings it back; the bottom `ViewInsets` equals the keyboard's height.
**Proof:** E with `-screen`, `25.8-android-editor-keyboard.png`: `examples/editor` with typed text and the soft keyboard up, the editor above it.
**Manual checks:** ask the user to try on their phone with Gboard (or their keyboard): typing with autocorrect, swipe typing, a Japanese or Chinese input method, an emoji from the keyboard, a password field, a multiline field, and copy and paste with another app. Record the answers.

### 25.9 Lifecycle, back navigation and exit
**Goal:** the app's lifecycle, the back button and gesture (with predictive back) and exiting work as in a Flutter app.
**Read:** SPEC §24.8, §24.2 ("`main`"), §13.
**Port from:** `LifecycleChannel.java`, the lifecycle and back parts of `FlutterActivityAndFragmentDelegate.java` and `FlutterActivity.java` (`OnBackInvokedCallback`, `OnBackAnimationCallback`), `BackGestureChannel.java`; on the framework side, `services/predictive_back_event.dart` and the back gesture of `widgets/binding.dart` where they are not ported yet.
**Tests:** `LifecycleChannelTest.java` and the back cases of `FlutterActivityTest.java` (as tables of the plain-Go state machine), and the predictive back cases of `widgets/binding_test.dart` and `widgets/pop_scope_test.dart` that §12.10 left out (`setFrameworkHandlesBack`).
**Files:** `java/.../GlutterActivity.java`, `internal/platform/android/` (`lifecycle.go`, `back.go` and their glue), `internal/engine` (following the platform's lifecycle, `Paused`), `services/system_navigator.go`, `widgets/binding.go`.
**Tasks:**
1. The lifecycle of SPEC §24.8; the engine follows it, with `Paused`; no frames while paused or without a surface.
2. The back callbacks, `SetFrameworkHandlesBack`, and the predictive back events into the framework's back gesture handlers.
3. `SystemNavigatorPop`, `RequestAppExit`, the end of `main`, and a new activity in a living process (SPEC §24.2).
4. `onTrimMemory` (SPEC §24.8, §24.4).
5. `GLUTTER_DEV_EVENTS`: `back:`.
**Device tests:** Home makes the app `Hidden` then `Paused`, and coming back `Resumed`; Back pops a route of `examples/navigation`, and Back on the first route finishes the activity and the process exits; a `PopScope` that cannot pop keeps the activity; a scripted predictive back gesture gives the framework start, progress and commit (on `glutter-37`) and a plain pop (on `glutter-26`); `am kill` of a backgrounded app and a new start runs `main` again.
**Proof:** none (the transitions come in step 26.3).
**Manual checks:** ask the user to try on their phone: the back gesture in `examples/navigation` (with the system's predictive back animation on the first route), Home and back, and the recent-apps screen. Record the answers.

### 25.10 Fonts on Android
**Goal:** text uses the system's fonts and fallback as an Android app does, including CJK by locale and emoji on every supported version.
**Read:** SPEC §24.9 ("Fonts"), §10, the color glyph rows of §9 and §12.10.
**Port from:** Skia's `src/ports/SkFontMgr_android_parser.cpp` and `SkFontMgr_android.cpp`: add a sparse clone of `https://skia.googlesource.com/skia` at the revision Flutter's `DEPS` pins at the pinned commit to `scripts/fetch-reference.sh` (`reference/skia`), and record it in `reference/VERSION`.
**Files:** `internal/text/androidfonts/` (the parser and the matcher, plain Go), `internal/engine/backends_android.go` (`SystemFontMatcher`, the cache directory of `fontscan`), the glyph drawing of `internal/gpu` and `internal/text` (CBDT bitmaps), `scripts/fetch-reference.sh`.
**Tasks:**
1. The parser of `fonts.xml` (the formats of API 26 to 37) and of `fonts_customization.xml`: families, names, aliases, languages, variants, weights and styles.
2. The matcher (`text.Matcher`): a family by name or alias, and the fallback chain by language, as Skia's Android manager chooses.
3. `fontscan` with its cache directory in the app's cache directory.
4. CBDT color glyphs (go-text's bitmap glyph data), drawn scaled as Skia draws them, so the emoji font of Android 8 to 12 shows (SPEC §24.9). On Linux this also draws CBDT fonts that fontconfig picks.
**Tests:** table tests of the parser over fixture files written for the tests (the elements of each format version), and of the matcher's choices (`sans-serif`, `serif`, `monospace`, `zh-Hans`, `ja`, `ko`, an emoji, an unknown family); a golden of CBDT glyphs from a small test font (a subset of Noto Color Emoji, with its OFL license next to it; ask the user if a tool is needed to make the subset).
**Device tests:** on `glutter-37` and `glutter-26`: a text page with Latin, Greek, Arabic, Hebrew, Chinese, Japanese and emoji draws every character with a system font (no missing-glyph box) in both locales `en-US` and `ja-JP`.
**Proof:** E, `25.10-android-text.png` (on `glutter-37`), and `25.10-android-text-api26.png` (on `glutter-26`, CBDT emoji).

### 25.11 TalkBack
**Goal:** apps are usable with TalkBack.
**Read:** SPEC §24.10, §8.10 (the bridge on Linux), §7 (the semantics updates of `ui`).
**Port from:** `AccessibilityBridge.java` (and what it reads of the semantics updates).
**Tests:** `AccessibilityBridgeTest.java` (the relevant cases, as tables of the plain-Go parts and as device tests).
**Files:** `java/.../GlutterAccessibility.java`, `GlutterView.java`; `internal/platform/android/` (`accessibility.go` and its glue); `internal/engine` (the Android bridge as `Services().Accessibility()`).
**Tasks:**
1. The bridge (SPEC §24.10): the screen reader's state, the copy of the tree on the main thread, the node infos, the actions, the events.
2. `GLUTTER_DEV_EVENTS`: `a11y:` (an action on the node with a label).
**Device tests:** with the bridge forced on (a debug extra; the `google_apis` images have no TalkBack), `uiautomator dump` lists the gallery's buttons, texts and text fields with their labels and bounds; a scripted `a11y:click` on the counter's button increments it; a scroll action scrolls a list; a live region's change is announced (`logcat` of the event).
**Proof:** none.
**Manual checks:** ask the user to turn on TalkBack on their phone and try the gallery: explore by touch, swipe to the next element, double-tap a button, scroll a list, type in a text field. Record the answers.

### 25.12 Services on Android
**Goal:** opening URIs and notifications work on Android; the other services say they are unavailable.
**Read:** SPEC §24.11, §23.7 ("Decided in step 21.6", how the web plugs into `desktop`), §8.9.
**Files:** `internal/platform/android/` (`desktop.go` plain Go, and its glue), `java/...` (intents, the notification channel, the permission request, the pending intents of the actions), `desktop/` (the Android services, as the web's are plugged in), `examples/dev/android-services/`.
**Tasks:**
1. `desktop.OpenURI` through `ACTION_VIEW` (SPEC §24.11).
2. `desktop.ShowNotification` and `CloseNotification`: the channels, the permission, the actions, the closes.
3. `TrayUnavailable` and `FileChooserUnavailable`; D-Bus is never tried.
4. `examples/dev/android-services`: buttons that open a URI and show a notification with an action.
**Tests:** the plain-Go parts over fakes (validation, the notification's fields, the permission states, replace by ID); route tests of every tag.
**Device tests:** `OpenURI` of an `https:` URI starts an activity for it (`dumpsys activity` shows the intent); a notification appears in `dumpsys notification` with its title, body and action; with the permission revoked (`pm revoke`) and denied, `NotificationsUnavailable`.
**Proof:** E with `-screen`, `25.12-android-notification.png`: the notification shade with the example's notification and its action button.
**Manual checks:** ask the user to try `examples/dev/android-services` on their phone: the link opens the browser, the permission prompt appears once, the action button calls the app. Record the answers.

---

## M26: Android behaviors of the framework, and 1.6

These steps port what earlier steps left out because only Android (or a touch screen) uses it (SPEC §24.12). They are framework steps: their tests run with `gluttertest` and `TargetPlatformAndroid`, and their proofs come from the emulator.

### 26.1 Overscroll indicators
**Goal:** scrolling past the end stretches the content on Android, as Material 3 does in Flutter.
**Read:** SPEC §24.12, §12.10 (the rows of the overscroll indicators).
**Port from:** `widgets/overscroll_indicator.dart`, the `buildOverscrollIndicator` of `widgets/scroll_configuration.dart` and of `material/app.dart` (`MaterialScrollBehavior`).
**Tests:** `widgets/overscroll_indicator_test.dart`, `widgets/overscroll_stretch_indicator_test.dart`, and the overscroll cases of `widgets/scroll_behavior_test.dart` and `material/app_test.dart` (including the case that was skipped).
**Files:** `widgets/overscroll_indicator.go`, `widgets/scroll_configuration.go`, `material/scroll_behavior.go` (or where `MaterialScrollBehavior` lives), the `material` re-exports.
**Tasks:**
1. `GlowingOverscrollIndicator`, `StretchingOverscrollIndicator` and `OverscrollIndicatorNotification`, as at the pinned commit. If the stretch needs a shader image filter that `ui` lacks, port the form without it and record the deviation.
2. The scroll behaviors build them on Android and Fuchsia, as Flutter does; the §12.10 rows that said they are not ported are updated.
**Proof:** E, `26.1-android-stretch.png`: `examples/scrolling` held past its top with a scripted swipe (`GLUTTER_SCREENSHOT_AFTER`).

### 26.2 The Material text selection toolbar and the magnifier
**Goal:** selecting text on Android shows Material's toolbar, handles and magnifier.
**Read:** SPEC §24.12, §12.10 (the `TextSelectionThemeData` row and its deviation).
**Port from:** `material/text_selection_toolbar.dart`, `material/text_selection_toolbar_text_button.dart`, the Android branch of `material/adaptive_text_selection_toolbar.dart`, `material/magnifier.dart`, `widgets/magnifier.dart`, and the magnifier parts of `widgets/text_selection.dart` and `widgets/editable_text.dart`.
**Tests:** `material/text_selection_toolbar_test.dart`, `material/text_selection_toolbar_text_button_test.dart`, the Android cases of `material/adaptive_text_selection_toolbar_test.dart` and `material/text_field_test.dart` (toolbar and handles), `material/magnifier_test.dart`, `widgets/magnifier_test.dart`.
**Files:** `material/text_selection_toolbar.go`, `material/text_selection_toolbar_text_button.go`, `material/adaptive_text_selection_toolbar.go`, `material/magnifier.go`, `widgets/magnifier.go`, `widgets/text_selection.go`, the re-exports.
**Tasks:**
1. The toolbar with its overflow menu and its buttons; the adaptive toolbar's Android branch; the §12.10 deviation ("the toolbar of every platform is the desktop one") is narrowed to iOS and macOS.
2. `RawMagnifier`, `MagnifierDecoration`, `TextMagnifier` and their use while a handle is dragged.
**Proof:** E with `-screen`, `26.2-android-selection-toolbar.png` (a long-pressed word in `examples/editor`, with its handles and toolbar) and `26.2-android-magnifier.png` (a handle being dragged).

### 26.3 Predictive back transitions
**Goal:** a route follows the back gesture on Android as in Flutter.
**Read:** SPEC §24.8 ("Back"), §24.12, §12.10 (the `PageTransitionsTheme` row).
**Port from:** `material/predictive_back_page_transitions_builder.dart`, the Android defaults of `material/page_transitions_theme.dart` at the pinned commit.
**Tests:** `material/predictive_back_page_transitions_builder_test.dart`, the Android cases of `material/page_transitions_theme_test.dart`.
**Files:** `material/predictive_back_page_transitions_builder.go`, `material/page_transitions_theme.go`, `gluttertest` (a back gesture: start, progress, commit, cancel), the re-exports.
**Tasks:**
1. `PredictiveBackPageTransitionsBuilder` and the Android default of `PageTransitionsTheme`; the §12.10 row is updated.
2. `gluttertest` drives a back gesture through the same framework entry points the platform calls (step 25.9).
**Proof:** E, `26.3-android-predictive-back.png`: `examples/navigation` halfway through a scripted back gesture.
**Manual checks:** ask the user to try the back gesture in `examples/navigation` on their phone and compare with a Flutter or system app. Record the answers.

### 26.4 Spell check
**Goal:** misspelled words in text fields are marked on Android and the suggestions toolbar replaces them, as in Flutter.
**Read:** SPEC §24.6 ("Spell check"), §24.12.
**Port from:** `services/spell_check.dart`, `widgets/spell_check.dart`, `material/spell_check_suggestions_toolbar.dart`, `material/spell_check_suggestions_toolbar_layout_delegate.dart`, the spell check parts of `widgets/editable_text.dart`; `SpellCheckPlugin.java` for the platform side.
**Tests:** `services/spell_check_test.dart`, `widgets/spell_check_test.dart`, `material/spell_check_suggestions_toolbar_test.dart`, the spell check cases of `widgets/editable_text_test.dart`.
**Files:** `services/spell_check.go`, `widgets/spell_check.go`, `material/spell_check_suggestions_toolbar.go`, `widgets/editable_text.go`, `internal/platform/android/` (`spellcheck.go` and its glue), `java/...`.
**Tasks:**
1. The framework's spell check (`SpellCheckConfiguration`, `SpellCheckService`, the suggestion spans, the toolbar).
2. The Android service through `TextServicesManager` (SPEC §24.6). Linux and the web have none, so spell check stays off there, as in Flutter.
**Device tests:** a misspelled word typed with `text:` is underlined (the framework's spell check results, read in the test program).
**Proof:** E with `-screen`, `26.4-android-spell-check.png`: a misspelled word underlined, with the suggestions toolbar open.

### 26.5 The examples on Android, size and performance
**Goal:** every example except `multiwindow` and `tray` runs on Android, and the Android targets of SPEC §15 are set and met.
**Read:** SPEC §15, §19, §24.1, §24.13.
**Files:** `examples/examples_test.go`, the examples where Android needs a change, `cmd/glutter-android` (`perf`), `scripts/perf-android.sh`, `docs/PERFORMANCE.md`, `README.md`, `docs/GUIDE.md`.
**Tasks:**
1. `examples/examples_test.go` builds every example except `multiwindow` and `tray` for `android/arm64` (skipped without an NDK, and under `-short`); a device test draws the first frame of each.
2. `glutter-android perf` and `scripts/perf-android.sh`: cold start to the first frame (`am start -W` and the engine's own timing), idle CPU, frame times with `GLUTTER_FRAME_STATS=1`, memory, and the APK size per ABI, with release builds, on the emulator and on the owner's phone.
3. Propose the Android targets for §15 from the measurements and Flutter's numbers on the same phone if the owner can give them; profile and fix until they are met, or the owner approves the exceptions.
4. `docs/PERFORMANCE.md`: the Android table. `README.md`: an "Android" section (what to install, building, running, what Android lacks). `docs/GUIDE.md`: notes for Flutter Android developers (the APK tool, intent extras, files and logs, no plugins).
**Manual checks:** ask the user to run `examples/gallery` (release build) on their phone and judge scrolling, the theme switch and a page change. Record the answers.
**Done when:** the default "Done when", the Android targets are in §15 and met or approved, and the manual checks are recorded.

### 26.6 Release 1.6
**Tasks:** confirm and record in `IMPLEMENTED.md`:
- the standard checks, the display tests, the browser tests and the device tests
- the manual checks of 25.4–25.12 and 26.3–26.5
- the performance targets (26.5)
- the API check and the error rules check

Then update the SPEC's version paragraph and the README, and **ask the user** before tagging `v1.6.0` and pushing the tag.

## M27: Fixes for Emetos (1.7)

These steps come from the issues that the Emetos code editor (built on Glutter, see M22) found and worked around. Each issue names the Emetos workaround, which is a `// Glutter:` comment in Emetos; the steps here only change Glutter, and never read the Emetos sources (they are outside this project folder). 27.1 and 27.2 are bugs (Glutter differs from Flutter and something breaks), 27.3–27.5 are gaps of the desktop windows, 27.6–27.9 are additions to Flutter's API, each with a `// Deviation:` comment and a row in SPEC §12.10, and 27.10 is the cold start. 27.11 releases them.

### 27.1 Scroll positions after their Scrollable is gone
**Goal:** a `Scrollable` that leaves the tree in the frame after its metrics changed no longer makes the program panic.
**Read:** SPEC §11.1 (scrolling), §13 (`Post`), §14.2.
**Port from:** `packages/flutter/lib/src/widgets/scroll_position.dart` (`didUpdateScrollMetrics`, `dispose`, the `scheduleMicrotask` calls), `scrollable.dart` (`notificationContext`, `storageContext`).
**Files:** `widgets/scroll_position.go`, `widgets/scroll_position_with_single_context.go`, `widgets/scrollable.go`, `internal/engine/` (the test).
**Tasks:**
1. `ScrollPositionBase.DidUpdateScrollMetrics` panics in debug builds when the position was disposed before the function it posted ran: it reaches the binding through `widgetsBinding()`, which calls `StorageContext()`, the context of an unmounted state. Flutter asserts on the global scheduler and never touches the context there. Keep a `disposed` flag (set by `Dispose`); a function that a position posted does nothing once it is set. The debug checks read the binding the position kept when it was attached (no context lookup).
2. Look at every other function a position, an activity or a `ScrollableState` posts or schedules (`post`, timers, `AddPostFrameCallback`), and at every use of `StorageContext()` or `Context()` that can run after `Dispose`; give each the same guard.
**Tests:** `DidUpdateScrollMetrics` after `Dispose` does nothing (table: each posted function); a widget test where a `TextField` inside a `Scrollable` is removed in the frame after its metrics changed. `gluttertest` runs the posted functions inside `Pump`, in the same frame, which hides the bug, so also add a test that runs the real loop (the engine over the fake platform): a window whose width drops under the size where a `Scrollable` is taken out of the tree, then one more frame, and no panic.
**Proof:** none.

### 27.2 `gluttertest`: unmount the tree at the end of a test, and a fake desktop without a file chooser
**Goal:** the states of a widget test are disposed when the test ends, and a test can see the failure of a desktop that has no file chooser portal.
**Read:** SPEC §17, §12.10 (the `gluttertest` rows), §8.9 (file dialogs).
**Port from:** flutter_test's `TestWidgetsFlutterBinding._runTestBody` (not in `reference/`): after the test body, when no error is pending, it runs `runApp(Container(key: UniqueKey()))` and pumps, so every state is disposed.
**Files:** `gluttertest/tester.go`, `gluttertest/desktop.go`, `gluttertest/doc.go`, `desktop/` (only if the tag is not reachable).
**Tasks:**
1. The `Tester`'s cleanup pumps an empty widget before it cancels the binding's context, unless the test failed already (as flutter_test does), so `State.Dispose` runs and every `State.Lifetime()` is cancelled. An error that the unmounting reports fails the test like any other. Cleanups run last in, first out, so a cleanup that the test registered after `New` still sees the tree.
2. Fix the tests of this module that break because their states now get disposed (each one is a real disposal bug, or a test that relied on the tree outliving it); never weaken a test.
3. `FakeDesktop.DisableFileChooser()`: the file chooser calls then fail with the tag the real desktop gives when there is no portal (`FileChooserUnavailable`), until the test ends.
4. Measure `go test -race ./...` of the module before and after, and say both in `IMPLEMENTED.md`.
**Tests:** a state's `Dispose` runs and its lifetime is cancelled at the end of a test (a `t.Run` subtest that checks afterwards); a test that already failed is not unmounted; an error while unmounting is reported; `DisableFileChooser` with open, save and directory dialogs (route tests of the failure).
**Proof:** none.

### 27.3 The focus of a window
**Goal:** an app knows whether each window has the focus from the moment it is created, also on a compositor whose seat has no keyboard.
**Read:** SPEC §8.2, §8.3, §8.7, §12.10 (the `ViewFocusEvent` row), §13, §15 (idle and unfocused).
**Port from:** Flutter's GTK embedder follows `GtkWindow`'s `is-active` (the compositor's activation) for the view focus (`shell/platform/linux/fl_view.cc`, not in `reference/`; SPEC §12.10 says what is done here).
**Files:** `internal/platform/linux/wayland/{window,decoration,keyboard}.go`, `internal/platform/linux/wayland/decor/`, `internal/platform/linux/wayland/fakecomp/`, `internal/platform/linux/x11/`, `internal/engine/engine.go`, `internal/platform/fake/`, `gluttertest/`.
**Tasks:**
1. Wayland: the view focus follows the toplevel's `activated` state (the states of `xdg_toplevel.configure`, and libdecor's `LIBDECOR_WINDOW_STATE_ACTIVE`), not `wl_keyboard.enter` and `leave`, which keep routing the keys. A seat without a keyboard (the headless sway of the tests) then has focused windows too.
2. A new window gets a `ViewFocusEvent` as soon as its focus is known (Wayland: its first configure; X11: its first focus event, or the active window of `_NET_ACTIVE_WINDOW` when it is mapped), so `DidChangeViewFocus` is called once for it; until then it counts as focused, as before.
3. Update the SPEC §12.10 row and §8.2/§8.3, and the idle-and-unfocused measurement of `scripts/perf.sh` (it can now run headless: a second window takes the focus).
**Tests:** Wayland against the fake compositor (activated with and without a keyboard, with libdecor, the first configure sends the event, keys still follow `wl_keyboard`); X11 on its fake or under Xvfb; the engine queues the initial event with the first frame's input.
**Display tests:** headless sway (no keyboard): two windows, the focus moves to the one the compositor activates; X11 under Xvfb with the test window manager.
**Proof:** none. A manual check on a real desktop: two windows of `examples/multiwindow`, the focus follows the clicks and `Alt+Tab`.

### 27.4 What a window controller can do, and the first window in tests
**Goal:** the title, activation and full screen of any window, the first one included, are reachable without an interface assertion, a window can open maximized or full screen, and a test sees the first window like the others.
**Read:** SPEC §8.7, §12.10 (the window controller rows), §17.
**Port from:** `packages/flutter/lib/src/widgets/_window.dart` (`BaseWindowController`, `RegularWindowController`, `DialogWindowController`).
**Files:** `widgets/window_controller.go`, `widgets/window_scope.go`, `ui/window_control.go`, `internal/platform/` (initial state), `internal/engine/`, `gluttertest/windows.go`, `docs/GUIDE.md`.
**Tasks:**
1. An exported interface, beside `BaseWindowController`, with what both regular and dialog windows can do: `Title`, `SetTitle`, `Activate`, `IsActivated`, `SetMinimized`, `IsMinimized`, and for regular windows `SetMaximized`, `IsMaximized`, `SetFullscreen`, `IsFullscreen` (in a second interface or with a "can" query; decide and write it in SPEC §12.10). `WindowScopeOf` stays Flutter's (`BaseWindowController`); a new `WindowScopeControllerOf`-style accessor, or the interface on the value it returns, reaches the rest. `// Flutter: no counterpart`, with a `// Deviation:`.
2. `RegularWindowControllerOpts.State` (normal, maximized, full screen; the zero value is normal), as `WindowConfig.State` of the first window: the platform creates the window in that state, so it never shows at its size first. No position (Wayland gives clients none).
3. `Tester.Windows()` lists the implicit view too (its title, size and state), or the `Tester` gets `ViewTitle(view)`; choose the one that keeps the existing tests meaningful, and say which in SPEC §12.10.
**Tests:** table tests over the regular, dialog and implicit controllers (each method, through `WindowScope`); a window created maximized and full screen on the fake platform; Wayland and X11 send the state before the first commit or map (fake compositor, X11 fake); the implicit view's title in `Tester`.
**Display tests:** headless sway and Xvfb: a window opened maximized has the output's size in its first frame.
**Proof:** none.

### 27.5 Closing and destroying the first window
**Goal:** an app with several windows handles the close request of the first window like any other window's, and can destroy the first window while others stay.
**Read:** SPEC §8.7 ("Closing"), §12.10 (the rows on `WindowingOwner.ImplicitWindowController`, `WindowScope` and closing), §13 (the lifecycle and `RunApp`).
**Port from:** `packages/flutter/lib/src/widgets/_window.dart` (`RegularWindowControllerDelegate.onWindowCloseRequested`, `WindowingOwner`), `widgets/app_lifecycle_listener.dart`.
**Files:** `widgets/window_controller.go`, `widgets/binding.go`, `widgets/run_app.go`, `widgets/app_lifecycle_listener.go`, `internal/engine/`, `gluttertest/windows.go`, `examples/multiwindow/`, `docs/GUIDE.md`.
**Tasks:**
1. The close request of the implicit window goes to a delegate the app can give it (`WindowingOwner.SetImplicitWindowDelegate`, or a `RunAppOpts` field; decide and record it), with the view; without one it stays an exit request, as now, so a single-window app does not change.
2. `ImplicitWindowController().Destroy()` when other windows exist removes the implicit view: the `View` that `RunApp` wrapped the app in is taken out of the tree (its states are disposed) and the platform window is closed. `RunApp` ends when the last window is destroyed, as for the other windows. Destroying it when it is the only window is an exit, as closing it is.
3. `examples/multiwindow`: closing the first window while a second one is open keeps the app running.
**Tests:** the close request of the first window reaches the delegate with its view, and an exit request without one; destroying the first window with others open (its states disposed, the view gone from the dispatcher, frames go on for the others, `RunApp` goes on, then ends with the last); destroying it alone; the multiwindow example's test.
**Display tests:** headless sway and Xvfb: two windows, the first is closed, the second keeps drawing and receiving input.
**Proof:** none.

### 27.6 `RawTooltip`: a delay read on enter, show and hide callbacks, a controller, dismissal by a key
**Goal:** a hover can follow the rules of an editor (shown at once when another hover hid less than a moment ago, shown for the item that got the keyboard focus, hidden by Escape) with `RawTooltip` alone.
**Read:** SPEC §11.1 and §11.2 (tooltips), §12.10 (the `RawTooltip` row).
**Port from:** `packages/flutter/lib/src/widgets/raw_tooltip.dart` (Glutter's port is `widgets/raw_tooltip.go`).
**Files:** `widgets/raw_tooltip.go`, `material/tooltip.go` (pass the options through when it builds a `RawTooltip`), `material/widgets_reexport_gen.go` (regenerated).
**Tasks:**
1. `RawTooltipOpts.HoverDelayFunc func() time.Duration`, read when the pointer enters; it wins over `HoverDelay`.
2. `OnShown` and `OnHidden` callbacks, called when the overlay's animation starts showing and when it is dismissed (whatever hid it: exit, tap, `RawTooltipDismissAll`, the controller, the key).
3. `RawTooltipController` (`Show`, `Hide`, `IsShowing`), given in the options; it works on the state that it is attached to and does nothing when none is.
4. `DismissOnKey bool`: a key down while the tooltip shows hides it, and the key is not handled (a `HardwareKeyboard` handler that returns false), as Flutter's `Tooltip` does for Escape on desktop.
5. Every addition gets `// Deviation:` and a row in SPEC §12.10.
**Tests:** table tests for each option (the delay function read at each enter, the callbacks for every way of hiding, the controller on a mounted and an unmounted tooltip, a key hides it and still reaches the focused widget); the Flutter test cases of `raw_tooltip_test.dart` that the port has still pass.
**Proof:** none.

### 27.7 The cursor of a pressed pointer
**Goal:** while a button is held after a press in a region, the cursor stays the one of that region, whatever the pointer moves over, until the button is released.
**Read:** SPEC §8.5 (cursors), §11.1 (`MouseRegion`), §12.10.
**Port from:** `packages/flutter/lib/src/rendering/mouse_tracker.dart`, `services/mouse_cursor.dart` (`MouseCursorManager.handleDeviceCursorUpdate`), `rendering/proxy_box.dart` (`RenderMouseRegion`).
**Files:** `widgets/pointer_widgets.go`, `rendering/mouse_tracker.go`, `rendering/proxy_box*.go` (`RenderMouseRegion`), `services/mouse_cursor.go`, `material/widgets_reexport_gen.go`.
**Tasks:**
1. `MouseRegionOpts.HoldCursorWhilePressed bool`: when a pointer goes down inside such a region, the mouse tracker keeps that region as the cursor's source for the device until the pointer goes up or is cancelled; the cursor changes if the region's own cursor changes meanwhile, and the region being removed ends the hold. The hover events (`OnEnter`, `OnExit`, `OnHover`) stay as they are.
2. `// Deviation:` and a row in SPEC §12.10.
**Tests:** table tests: press in a sash-like region and move over a region with its own cursor and over empty space, release; the region's cursor changing during the hold; the region removed during the hold; a touch pointer (no cursor); several mice.
**Proof:** none. A manual check: `examples/gallery`'s split pane (or a small `examples/dev` sash) keeps the resize cursor while the pointer outruns it.

### 27.8 `Draggable` and `DragTarget` for lists and tabs
**Goal:** a click on a draggable row stays a click, a running drag can be cancelled with Escape, and a target can scroll or expand while the pointer rests over it.
**Read:** SPEC §11.1 (drag and drop), §12.10 (the `Draggable` rows), §8.5 (input).
**Port from:** `packages/flutter/lib/src/widgets/drag_target.dart`, `gestures/multidrag.dart` (`computeHitSlop`), `rendering/proxy_box.dart` (`RenderMouseRegion.hitTest`, `RenderProxyBoxWithHitTestBehavior`).
**Files:** `widgets/drag_target.go`, `gestures/multidrag.go`, `rendering/`, `material/widgets_reexport_gen.go`.
**Tasks:**
1. `MultiDragGestureRecognizerOpts.Slop` and `DraggableOpts.Slop` (`foundation.Opt[float64]`): the distance before a drag starts, for every pointer kind; the default stays Flutter's (`computeHitSlop`: 1 px for a mouse).
2. `DraggableOpts.CancelOnEscape bool`: while its drag runs, Escape (a `HardwareKeyboard` handler) cancels it as a cancelled pointer would: `OnDraggableCanceled`, the targets' `OnLeave`, the avatar removed.
3. `DragTargetOpts.RepeatMove bool`: while a drag is over the target, `OnMove` is called once per frame even when the pointer does not move (a frame is scheduled for it only while such a drag is over such a target, so idle CPU stays 0 otherwise).
4. Check the report that the non-opaque `MouseRegion` of `ScrollableElement` makes the rows' hit test report "not hit" to what is above it, so a deferring `Listener` above misses the press. Flutter's `RenderMouseRegion` reports a hit when a child was hit. If Glutter differs, fix it as a bug with a test from `proxy_box_test.dart` or `mouse_region_test.dart`; if not, write a test that shows the case works.
5. `// Deviation:` and rows in SPEC §12.10 for 1–3.
**Tests:** table tests: a mouse moving 3 px with a slop of 4 px is a tap, 5 px is a drag; Escape during a drag and outside one; `RepeatMove` calls per frame and no frames when not over the target; the hit test of a `Listener` above a list.
**Proof:** none.

### 27.9 `TreeSliver`: changing children, lazy nodes, node identity
**Goal:** a tree can keep its nodes between changes: remove and replace children, show a chevron on a folder whose children are not read yet, and find nodes by a key.
**Read:** SPEC §11.3 (`TreeSliver`, step 22.7), §12.10 (the `TreeSliver` rows).
**Port from:** `packages/flutter/lib/src/widgets/sliver_tree.dart` (`TreeSliverNode.children` is a mutable list in Flutter; `toggleNode`, `getNodeFor`, `onNodeToggle`).
**Files:** `widgets/sliver_tree.go`, `material/widgets_reexport_gen.go`.
**Tasks:**
1. `TreeSliverNode.SetChildren`, `RemoveChild` and `InsertChild` (Flutter's children list is mutable, so these are a port, not a deviation): the parent and depth of the nodes are kept right, and the sliver is told to rebuild its active nodes, as Flutter's "modifying the children ... will cause the tree to be rebuilt".
2. `TreeSliverNodeOpts.HasChildren bool` (a lazy node): it can be toggled with no children; toggling it calls `OnNodeToggle`, where the app adds the children, and the node then shows them (with the animation of the sliver).
3. `TreeSliverOpts.NodeKey func(T) any` (comparable keys): `GetNodeFor`, `IsExpanded` and keeping the expansion when the tree is rebuilt with new nodes use it; without it, `reflect.DeepEqual` as now.
4. `// Deviation:` and rows in SPEC §12.10 for 2 and 3.
**Tests:** the cases of `sliver_tree_test.dart` that touch children and the controller, still passing; table tests for each new function (depth and parent after a move, removal of an expanded node, a lazy node toggled and filled, keys across a rebuild with new node values).
**Proof:** none.

### 27.10 Cold start: what the first draw costs, and a shader cache
**Goal:** the first draw is profiled part by part, a second start compiles no shader, and the cold start is closer to SPEC §15.
**Read:** SPEC §9.1, §9.4, §9.6, §15, `docs/PERFORMANCE.md`.
**Files:** `internal/engine/{engine,renderers}.go`, `internal/gpu/gles/device.go` (and a new cache file), `internal/gpu/vulkan/` (`VkPipelineCache`), `scripts/perf.sh`, `docs/PERFORMANCE.md`.
**Tasks:**
1. With `GLUTTER_FRAME_STATS=1`, the startup log splits "first draw" into each renderer tried (with its error and how long it took), the context or device, the shaders or pipelines, and the first frame.
2. GLES: a program cache with `glGetProgramBinary`/`glProgramBinary` (GLES 3.0) in `$XDG_CACHE_HOME/glutter/shaders/`, keyed by the hash of the sources and the driver (`GL_VENDOR`, `GL_RENDERER`, `GL_VERSION`); a binary the driver refuses is compiled again and replaced; a cache that cannot be written is logged once and ignored. Not on the web.
3. Vulkan: a `VkPipelineCache` saved in the same directory, checked by the header's vendor, device and UUID.
4. Compile only the programs the first frame needs before it; the others when first used (or in the idle time after the first frame), so a rare path does not delay the start.
5. Measure the cold start with `scripts/perf.sh` (warm and empty caches), and with the Vulkan try that fails on the headless compositor; record the numbers in `docs/PERFORMANCE.md`. If the failed Vulkan try costs a large part, say so and ask the user whether `auto` should try GLES first where Vulkan presents to no output.
**Tests:** the cache over the fake GL (hit, miss, a refused binary, a changed driver, an unwritable directory, route tests for new tags); lazy compilation (a program compiled once, at first use); the startup log's parts.
**Display tests:** headless sway: a second start finds every program in the cache (counted in the log).
**Proof:** none. A manual check: the cold start of `examples/counter` with the GPU, `scripts/perf.sh` in the user's session, recorded in `docs/PERFORMANCE.md`.

### 27.11 Release 1.7
**Tasks:** confirm and record in `IMPLEMENTED.md`:
- the standard checks, the display tests, the browser tests and the device tests
- the manual checks of 27.3, 27.7 and 27.10
- the API check and the error rules check

Then update the SPEC's version paragraph and the README, and **ask the user** before tagging `v1.7.0` and pushing the tag.

## Tools for M28

Install a missing tool only by asking the user (rule 7), with the command from this table. On 2026-10-25 `wine`, `Xvfb`, lavapipe, `naga` and ImageMagick were installed (Wine 11.0), and `wine-cms` and `mingw64-gcc` were not. Everything a test writes goes into `.wine-test/` at the module root (git-ignored); nothing of the user's `~/.wine` is read or written. Wine is LGPL and mingw-w64 is GPL: they are tools, nothing of them ships (SPEC §20).

| Tool | Needed from | Check | Install (Fedora) |
|---|---|---|---|
| Wine (`wine-core`) | 28.1 | `wine --version` says 11 or later; `wineserver --version` | `sudo dnf install wine-core` |
| `wine-cms` (without it a new Wine prefix hangs at its first boot, on `mscms.dll`; `scripts/wine-exec.sh` has a workaround, but the package is better) | 28.1 | `rpm -q wine-cms` | `sudo dnf install wine-cms` |
| Xvfb | 28.1 (`scripts/headless-x11.sh`) | `Xvfb -help` | `sudo dnf install xorg-x11-server-Xvfb` |
| Mesa lavapipe (Wine's Direct3D 12 runs on the host's Vulkan, and only lavapipe presents on Xvfb) | 28.8 | `ls /usr/share/vulkan/icd.d/lvp_icd.*.json` | `sudo dnf install mesa-vulkan-drivers` |
| mingw-w64 (`mingw64-gcc`, `mingw64-headers`): the layout tests of the Win32 and COM mirrors compile a C file against its headers | 28.1 | `x86_64-w64-mingw32-gcc --version`, and `ls /usr/x86_64-w64-mingw32/sys-root/mingw/include/d3d12.h` | `sudo dnf install mingw64-gcc mingw64-headers` |
| naga (it writes the HLSL too, `--shader-model 51`) | 28.7 | `naga --version`, and `naga --help` lists `--shader-model` | `cargo install naga-cli --locked` |
| ImageMagick (`import -window root`, the root-window captures of proof method F) | 28.1 (`scripts/wine-screenshot.sh`) | `import -version` | `sudo dnf install ImageMagick` |
| A Windows 10 (1809 or later) or 11 PC, with a second monitor, a touch screen and a pen if possible, and Narrator (built in) and NVDA (free) | 28.2 (manual checks) | `go run ./cmd/glutter-windows build` works on it, or the owner copies the `.exe` that the tool built here | none: the owner's machine |

---

## M28: Windows (1.8)

The owner chose on 2026-10-25 to port to Windows next, as release 1.8, "everything at once": every example that runs on Linux runs on Windows, `tray` and `multiwindow` included. That is the platform layer (windows, input, text input and IMEs, clipboard, cursors, DPI, displays, settings, fonts, lifecycle), the desktop services (tray, notifications, file dialogs, open URI), OLE drag and drop, UI Automation, the packaging of an `.exe`, and a Direct3D 12 renderer. The owner also decided: the renderer is Direct3D 12 at feature level 11_0 with shader model 5.1, as a new `explicit.Device` (D25, replacing the ANGLE plan of §6.4); the shaders are HLSL that naga writes and `D3DCompile` compiles at run time; Windows is called with `syscall`, not purego and not `golang.org/x/sys/windows`; and the tests run under Wine, with the rest as manual checks on a real PC. SPEC §25 and §9.8 are the design; each step adds a "Decided in step" paragraph to the section it settles, as the web and Android steps did.

Before 28.1 there is no Flutter Windows embedder in `reference/`: **step 28.1 adds `engine/src/flutter/shell/platform/windows` and `shell/platform/common` to the fetch and checks every "Port from" path below**, and corrects this plan where a file is named differently or is missing. Windows is tested under Wine (SPEC §25.13): the steps that open windows or use the GPU list **Wine tests**, the visible ones list a **Proof** of method F, and the things Wine cannot show are **Manual checks** on a Windows PC, which 28.15 collects in `docs/MANUAL-CHECKS.md`. Step order: the platform (28.2 to 28.6) draws with `soft`; the Direct3D 12 renderer (28.7 to 28.10) comes after it; the services, drag and drop and accessibility (28.11 to 28.13) need both. Steps 28.16 to 28.18 fix what Emetos asked for (its issues file, the owner's decision of 2026-10-25), so that they ship in 1.8.

### 28.1 Windows groundwork
**Goal:** `GOOS=windows` builds and vets, an `.exe` can call Windows (DLLs, COM, callbacks), Go's mirrors of Windows structures are checked against the mingw-w64 headers, and the Windows tests run under Wine with one command.
**Read:** SPEC §25 (the introduction, "Build tags"), §25.2, §25.13, §6.3 (rules 2, 7, 10, 11 and 12), §8.1 (the purego rules this mirrors), §14.4, §17, D25, D26, CLAUDE.md ("Don't": processes).
**Port from:** none (the plumbing is Glutter's).
**Files:** `internal/engine/backends_windows.go`, `backends_other.go`, `foundation/host_windows.go`, `foundation/web_other.go`, `internal/gpu/surface.go`, `internal/platform/windows/` (`doc.go`, `win32/`), `internal/winetest/`, `scripts/wine-exec.sh`, `scripts/wine-screenshot.sh`, `scripts/test-windows.sh`, `scripts/fetch-reference.sh`, `cmd/glutter-gen/internal/errcheck`, `.gitignore` (`.wine-test/`), every package that does not build for Windows yet.
**Tasks:**
1. Make `GOOS=windows GOARCH=amd64` and `arm64` build and vet: find the packages that do not (a file with a Unix-only call and no tag, a package whose files all say `linux`) and give each the tag or the split that SPEC §6.3 says; every package whose files all carry an OS tag keeps an untagged `doc.go`. `backends_windows.go`: `Run` fails with `BackendUnavailable`, no renderer candidates and no font matcher until steps 28.2, 28.6 and 28.10; `backends_other.go` becomes `!linux && !js && !windows`. `foundation/host_windows.go` (the host platform is `TargetPlatformWindows`, `IsWeb` is false) and the constraint of `web_other.go`. `gpu.SurfaceKindWin32` (`Window` is the `HWND`, `Display` the `HINSTANCE`).
2. `internal/platform/windows/win32` (SPEC §25.2): `LoadSystemDLL` (`LoadLibraryExW` with `LOAD_LIBRARY_SEARCH_SYSTEM32`; `LibraryLoadFailed` and `SymbolMissing` with the names), a proc table, UTF-16 helpers (a Go string to a `*uint16`, a fixed `[N]uint16` to a string), `GetLastError` errors, the `HRESULT` type with the failure check and the table of codes that become tags, and the first bindings that the later steps need to start (`kernel32`: `HeapAlloc`, `HeapFree`, `GetModuleHandleW`, `GlobalAlloc`, `Sleep`, events and waits). The Go mirrors of structures and the COM method indexes are in files with no OS tag.
3. COM: the `Object` type and `Call(index, args...)` over a vtable; GUID and IID parsing; the Go-implemented COM object of SPEC §25.2 (blocks from `HeapAlloc`, vtables filled once with `syscall.NewCallback` functions, `QueryInterface` by IID, atomic `AddRef`/`Release`, the table that finds the Go object by handle); a counter of the callbacks made so far (`CallbackCount`) and a test that fails above 1,500.
4. The layout-test harness (SPEC §25.2): it writes a C file of `_Static_assert`s from a Go mirror (`unsafe.Sizeof`, `Offsetof`, the vtable indexes) and compiles it with `x86_64-w64-mingw32-gcc -fsyntax-only` (`-DCOBJMACROS`); it skips with the install command when the compiler or the headers are missing. The first mirrors checked are those the harness itself needs (a `GUID`, a `RECT`, a `POINT`, `WNDCLASSEXW`, `MSG`) and the vtables of `IUnknown`.
5. `internal/winetest` (SPEC §25.13): the Linux-side harness (`linux` tag, a process group, as `internal/webtest` has it) that makes the prefix in `.wine-test/prefix` (the first-boot workaround when `wine-cms` is missing, under a lock), starts Xvfb through `scripts/headless-x11.sh` and a Windows program under `timeout -k`, in its own process group with the environment of SPEC §25.13, stops them with `wineserver -k`, and reports `Leftovers` (it reads `/proc/*/environ` for the prefix). And a `windows`-tagged helper that tells a test whether it runs under Wine (`ntdll`'s `wine_get_version`).
6. `scripts/wine-exec.sh`, `scripts/wine-screenshot.sh` and `scripts/test-windows.sh` as SPEC §25.13 describes them; `.wine-test/` in `.gitignore`.
7. `scripts/fetch-reference.sh`: add `engine/src/flutter/shell/platform/windows` and `shell/platform/common` (and `engine/src/flutter/third_party/accessibility` if it exists at the pinned commit), at the pinned commit, and run it. Then check every Flutter file named in SPEC §25 and in the "Port from" lines of M28; where one is missing or has another name, fix the SPEC and this plan in the same commit, and tell the manager.
8. `glutter-gen errcheck`: a `windows/amd64` pass, and the files with the `glutter_wine` tag, so that the Windows files are checked (as the Android pass does, step 25.1). The test of the whole module keeps passing on a machine that has no Wine.
9. Tell the manager the lines that CLAUDE.md needs (the commands, the definition of done, the layout, the build-tag list and the allowed `syscall` use, the Wine testing note); the manager edits CLAUDE.md.
**Tests:** `go list -deps` of `examples/counter` for `GOOS=windows` has no package of `internal/platform/linux`, `android` or `web`, and the Linux, js and android lists are unchanged (extend `TestBuildsHaveTheirOwnBackends`); the HRESULT table (code → tag); UTF-16 round trips (BMP, surrogate pairs, an embedded NUL, a string longer than a fixed buffer); the GUID parser; the layout harness over a fixture mirror, right and wrong (the wrong one fails with the structure's name); the `winetest` command lines (a fake runner); route tests of every new tag.
**Wine tests:** under `scripts/test-windows.sh` (they need no window): `LoadSystemDLL` finds `kernel32.dll` and `user32.dll` and not a DLL planted in the current directory or next to the test binary; a COM object made in Go is called back through its own vtable with `Call` (`QueryInterface` to another interface and to an unknown IID, `AddRef`/`Release` to zero frees the blocks); `CallbackCount` stays under the limit after the packages' init; `winetest` starts a tiny Windows program (built by the test), reads its exit code and output, and leaves nothing running.
**Proof:** none.
**Done when:** the default "Done when", the four Windows checks of rule 8 pass, and `pgrep -a` shows no `wine`, `wineserver` or `Xvfb`.

### 28.2 Windows and the message loop
**Goal:** `examples/counter` shows its first frame in a Win32 window under Wine, drawn by `soft` with GDI; windows open, resize, move between scales, minimize, maximize, go full screen, hide and close; and an idle app sleeps.
**Read:** SPEC §25.3, §25.4, §25.5 (`soft` into the window), §13, §8.4, §8.7, §8.11 ("Frame pacing", "Resizing and scaling"), §9.6, D26.
**Port from:** `shell/platform/windows/flutter_window.cc` (the window class, `WndProc`, `HandleMessage`, `OnResize`, `OnDpiScale`, activation; the pinned commit has no `win32_window.cc`, `FlutterWindow` holds what it held), `host_window.cc` (`HostWindow::HandleMessage`: `WM_DPICHANGED`, `WM_SIZE`, full screen), `window_binding_handler.h`, `task_runner_window.cc` (the window that wakes the loop), `dpi_utils.cc`.
**Files:** `internal/platform/windows/` (`platform_windows.go`, `loop_windows.go`, `class_windows.go`, `window_windows.go`, `displays_windows.go`, `titlebar_windows.go`, `console_windows.go`, plain-Go `timers.go`, `pacer.go`, `winstyle.go`, `frames.go`), `internal/platform/windows/win32` (user32, gdi32, dwmapi, shcore, shell32 bindings), `internal/gpu/gdiwindow/`, `internal/engine/backends_windows.go`.
**Tasks:**
1. Process start (SPEC §25.1, §25.3): the DPI awareness call when the manifest did not set it, `OleInitialize`, the explicit AppUserModelID, the console attach and `OutputDebugStringW` logging for a GUI program.
2. The service window and `Post` (SPEC §25.3); the loop with its timer heap and `MsgWaitForMultipleObjectsEx`; the modal-loop timers.
3. The vsync thread and the fallback pacer (SPEC §25.3), with the plain-Go state machine (`pacer.go`) separate from the `DwmFlush` call; `RequestFrame` with the merging rules of the other platforms.
4. `NewWindow` and the window procedure (SPEC §25.4): the class, the styles from `WindowConfig` (`winstyle.go`, plain Go), sizes in logical pixels, DPI and `WM_DPICHANGED`, the constraints, the states and full screen, hidden windows, the first show after the first frame, the title, the icon and the app id, `KeepScreenOn`, close requests and the end of `Run`, `DecorationsApp` and `PerformWindowAction`, the dark title bar (the setting itself comes in step 28.6; here it is read once with the registry call), `OnViewFocus` and `OnKeyboardFocus`.
5. `Displays()` and `OnDisplaysChanged` (SPEC §25.4).
6. `internal/gpu/gdiwindow`: `soft` plus a `Presenter` (SPEC §25.5, the design of `nativewindow` and `canvas2d`); the sequence is plain Go over a `windowAPI` interface, tested with a fake.
7. The engine's Windows list: the backend `win32` (`GLUTTER_BACKEND=win32` or empty), the renderer names `auto`, `d3d12` and `soft` with `d3d12` still `RendererUnavailable`, `auto` is `soft` for now; settings with defaults (step 28.6), a clipboard that fails with `ClipboardUnavailable` (step 28.6), no services (step 28.11).
8. `GLUTTER_DEV_EVENTS` for Windows (SPEC §25.6): the script reader, the replay from the first frame and `wait` (the later steps add `move`, `tap`, `wheel`, `key`, `text` and `compose`); `GLUTTER_SCREENSHOT` works through the engine, with the paths of SPEC §25.5.
**Tests:** table tests of the plain-Go parts: the pacer (a `DwmFlush` that returns at once twice, one that fails, one that is normal, a wanted frame while none is wanted), the timer heap (order, cancel, the next deadline), the frame-request merging, the style from the config (resizable or not, decorated or not, dialog, modal, borderless), the outer size from the client size at several scales and `WM_GETMINMAXINFO`, the full-screen rectangle and the restore, the `WM_SIZE` to window-info mapping, the `gdiwindow` presenter over a fake (a new size, damage rectangles, the kept frame and an exposure), the UTF-16 title; route tests of every new tag.
**Wine tests:** a window opens and the handler gets `OnMetrics` with the size and scale; `SetWindowPos` to a new size gives a new `OnMetrics` and a frame at that size before the handler returns; a prefix with `LogPixels` 144 gives a scale of 1.5 and a window of the right physical size (the harness writes the registry value); the constraints hold (`GetWindowRect` after `SetWindowPos` past them); minimize, maximize, restore and full screen report their states and the full-screen window has the monitor's rectangle; `SetHidden` removes and restores the window and asks for no frame while hidden; a close request that the handler refuses keeps the window, one it accepts ends `Run` when it was the last window; `DecorationsApp` has a client area as large as the window (`WM_NCCALCSIZE`) and the hit test answers the resize directions; `Post` from 100 goroutines runs every function once, in order for each goroutine; an idle app runs no loop turn for a second (counted by the platform) and the process uses no CPU ticks; the counter's first frame (`GLUTTER_SCREENSHOT`) equals its `soft` golden.
**Proof:** F, `28.2-windows-counter-soft.png`: `examples/counter`, drawn by `soft` into the window, saved by self-capture.
**Manual checks:** on the owner's PC: build the counter with `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags=-H=windowsgui -o counter.exe ./examples/counter` (on Linux, then copy the file; or on Windows itself) and run it; the window opens without a white flash; resize it by a corner and by the edges, the content follows the pointer; maximize, restore, full screen (the task bar is covered); drag it from a monitor at 100% to one at 150%, it stays sharp at once; change the scale in Settings while it runs; light and dark system mode change the title bar; Alt+Tab; minimize to the task bar and back; close it. Record the answers.

### 28.3 Mouse, touch, pen and cursors
**Goal:** pointer input on Windows as Flutter's embedder delivers it, and the cursors of `SystemMouseCursors`.
**Read:** SPEC §25.6 (mouse, wheel, touch and pen, cursors, scripted events), §8.5, §8.11 ("Input"), §12.10 (the rows on `PointerData` if any).
**Port from:** `flutter_window.cc` (`OnPointerMove`, `OnPointerDown`, `OnPointerUp`, `OnPointerLeave`, `OnScroll`), `flutter_windows_view.cc` (the pointer state and `SendPointerEventWithData`), `cursor_handler.cc`, `sequential_id_generator.cc` (the touch ids).
**Files:** `internal/platform/windows/` (`mouse.go`, `wheel.go`, `pointer.go`, `cursor.go`, `devevents.go`, and the `_windows.go` glue), `win32` (the input and cursor bindings), `cmd/glutter-gen` docs only if a table is added.
**Tasks:**
1. The mouse state machine (plain Go): buttons to Flutter's bits, the add, hover, down, move, up and remove events with the rules of SPEC §25.6, capture and the loss of it, `WM_MOUSELEAVE`, signed 16-bit coordinates.
2. The wheel (vertical and horizontal) with the amount per notch of Flutter's embedder and the system's lines setting.
3. Touch and pen from `WM_POINTER*`: the decoding of `POINTER_INFO`, `POINTER_TOUCH_INFO` and `POINTER_PEN_INFO` into plain values (pressure, tilt, rotation, the eraser end, the barrel button, the frame), the conversion to `PointerData`, the ids, no `DefWindowProc` for a handled message, the feedback setting.
4. Cursors: `WM_SETCURSOR`, the table of `SystemMouseCursors` (SPEC §25.6), the cursors with no stock counterpart in §12.10 with a `// Deviation:` comment, `MouseCursorNone`.
5. `GLUTTER_DEV_EVENTS`: `move`, `tap` and `wheel`, sent as the messages of a real mouse.
**Tests:** `flutter_window_unittests.cc` and the pointer cases of `flutter_windows_view_unittests.cc` (the relevant cases, as table tests of the plain-Go conversions); the state machine (a click, a drag outside the window with capture, leaving with a button down, two buttons, side buttons, the capture taken by another window); the wheel (one notch, a precision touchpad's small deltas, `WHEEL_PAGESCROLL`, horizontal); the pointer decoding (touch with several contacts in one frame, a pen with tilt and rotation, the eraser, hover, a lost capture); the cursor table covers every name of `SystemMouseCursors`.
**Wine tests:** `SendInput` (and the scripted events) give a click on the counter's button three times and the count is 3; a drag that leaves the window and is released outside still ends in an up; `WM_MOUSELEAVE` removes the pointer; a wheel scroll moves `examples/scrolling`; `GetCursorInfo` after a move over a text field and a button shows the cursors of the table (`IDC_IBEAM`, `IDC_HAND`).
**Proof:** F, `28.3-windows-scrolling.png`: `examples/scrolling` after a scripted wheel scroll.
**Manual checks:** on the owner's PC: all mouse buttons including the side ones (back and forward in the gallery's navigation, if mapped); a click-drag that goes outside the window; a wheel with notches and a free-spinning one; a precision touchpad (two-finger scroll, pinch in the gallery's `InteractiveViewer`); a touch screen (tap, drag, two fingers, long press) and a pen (pressure in a custom painting, the eraser end, the barrel button), if there are any; the cursors in the gallery (text field, buttons, a resize edge). Record the answers.

### 28.4 Keyboard
**Goal:** keys on Windows as Flutter's embedder reports them, on any layout, with the Windows text editing shortcuts.
**Read:** SPEC §25.6 (keyboard), §25.12, §8.5 (keyboard), §11.1 and §12.10 (the `DefaultTextEditingShortcuts` row).
**Port from:** `shell/platform/windows/keyboard_manager.cc`, `keyboard_key_embedder_handler.cc`, `keyboard_key_handler.cc`, `keyboard_utils.cc`, `flutter_window.cc` (`OnKey`, `OnText`); the data in `dev/tools/gen_keycodes/data` (`physical_key_data.g.json`, `logical_key_data.g.json`, `windows_scancode_logical_map.json`, `windows_logical_to_window_vk.json`, `layout_goals.json`, `windows_flutter_key_map_cc.tmpl`); `packages/flutter/lib/src/widgets/default_text_editing_shortcuts.dart` (`_windowsShortcuts`, `_commonShortcuts`, `_clipboardShortcuts`, the choice by platform).
**Files:** `cmd/glutter-gen/internal/keys` (`-windows-out`), `internal/platform/windows/` (`keyboard.go`, `keymap_gen.go`, `deadkeys.go`, and the glue), `widgets/default_text_editing_shortcuts.go`, `material/widgets_reexport_gen.go` if it changes, SPEC §11.1 and §12.10.
**Tasks:**
1. `glutter-gen keys -windows-out`: the tables of SPEC §25.6 from Flutter's data, with the layout goals; the header names the pinned commit.
2. The key converter (plain Go): scan code and extended flag to the physical key, character, virtual key and scan code to the logical key as Flutter's embedder does, the character from the queued `WM_CHAR` or `WM_DEADCHAR`, surrogate pairs, repeats, the AltGr fake Control, the synthesized modifier and lock events, the held keys released on `WM_KILLFOCUS`, `WM_INPUTLANGCHANGE`.
3. The window procedure's key messages: `OnKeySync` for the answer, `DefWindowProc` for unhandled system keys, `F10` and Alt alone consumed when handled (SPEC §25.6).
4. `DefaultTextEditingShortcutMap()` chooses the Windows map on Windows; the other platforms keep theirs; update the §12.10 row and the sentence in §11.1.
5. `GLUTTER_DEV_EVENTS`: `key:`.
**Tests:** the relevant cases of `keyboard_unittests.cc`, `keyboard_key_embedder_handler_unittests.cc` and `keyboard_key_handler_unittests.cc` as table tests of the converter (a plain letter, Shift, Control+letter, a dead key then a letter, AltGr on a German layout, a Cyrillic layout where the letter keys take the US character, the numpad with and without Num Lock, repeats, a lost focus with keys down, a surrogate pair); the generated tables against Flutter's data (spot checks of 40 keys, and every key of the data has a physical or a logical entry); `default_text_editing_shortcuts_test.dart` and `editable_text_shortcuts_test.dart` (the Windows cases).
**Wine tests:** `SendInput` keys type into the editor's field (letters, Shift, Backspace, Delete, arrows, Control+A, Control+C and Control+V with the clipboard, Home and End, Page Down); Wine's US layout and a loaded German layout (`LoadKeyboardLayoutW`) give the right logical keys for `Z` and `Y` (the layout goals); Alt alone does not open the system menu while Alt+F4 closes the window; Num Lock and Caps Lock states are seen after the focus returns.
**Proof:** F, `28.4-windows-editor.png`: `examples/editor` with typed text and a selection made by scripted keys.
**Manual checks:** on the owner's PC with at least a German or French layout and a Russian or Greek one: letters and shortcuts on each (Control+C works on every layout), AltGr characters, dead keys (`^`, `´`, `` ` `` then a letter), the numpad, Windows key combinations (they stay the system's), Alt+F4, Alt+Space, `F10`, key repeat while holding, switching layouts with Win+Space while the app runs. Record the answers.

### 28.5 Text input and IMEs
**Goal:** text fields work with the Windows input methods: composition is drawn in the field, the candidate window follows the caret.
**Read:** SPEC §25.7 (IMM32), §23.5 ("Decided in step 21.3", the contract), §24.6 (the Android model, for `TextEditor`), §8.6.
**Port from:** `shell/platform/windows/text_input_manager.cc` (`TextInputManager`: `GetComposingString`, `GetResultString`, `UpdateImeWindow`), `text_input_plugin.cc`, `flutter_window.cc` (`OnComposeBegin`, `OnComposeChange`, `OnComposeCommit`, `OnComposeEnd`, `UpdateCursorRect`).
**Files:** `internal/platform/windows/ime/` (plain-Go `composition.go` over an `imm` interface, `imm_windows.go`), `internal/platform/windows/textinput_windows.go`, `win32` (imm32 bindings), the window procedure, `GLUTTER_DEV_EVENTS` (`text:`, `compose:`).
**Tasks:**
1. The IMM32 bindings (`ImmGetContext`, `ImmReleaseContext`, `ImmGetCompositionStringW`, `ImmSetCandidateWindow`, `ImmSetCompositionWindow`, `ImmAssociateContext`, `ImmAssociateContextEx`).
2. The composition model (plain Go): `WM_IME_STARTCOMPOSITION`, `WM_IME_COMPOSITION` (`GCS_COMPSTR` and `GCS_CURSORPOS` to a preedit, `GCS_RESULTSTR` to a commit), `WM_IME_ENDCOMPOSITION`, `WM_IME_SETCONTEXT`, turned into `TextInputEvent`s by `textedit.TextEditor`; UTF-16 offsets to bytes; characters from `WM_CHAR` for a key with no IME, with surrogate pairs.
3. `SetTextInput`: turning the IME on and off with the focus, the candidate and composition windows at the caret rectangle (SPEC §25.7), moved when it changes.
4. `GLUTTER_DEV_EVENTS`: `text:` types as `WM_CHAR`, `compose:a,b,c` sends the composition messages of an IME through the `imm` interface's test double or Wine's own IME.
**Tests:** the composition model over a fake `imm` (a Japanese session: start, several updates with the caret inside, a conversion, the result; a Chinese session with a candidate commit; a cancelled composition; a commit with no preedit; a surrogate pair; a composition that crosses a framework state change; text with combining marks); the offsets; the candidate window math at scales 1, 1.25 and 1.5; a key with `VK_PROCESSKEY` is logical key "Process" and types nothing; the cases of `text_input_plugin_unittest.cc` and `window_unittests.cc` (it holds the `TextInputManager` cases; there is no `text_input_manager_unittests.cc` at the pinned commit) that concern composition.
**Wine tests:** `ImmGetContext` of the window works and `ImmAssociateContext(NULL)` turns the IME off and back on with the focus; the composition messages sent by the scripted events arrive as `Preedit` and `Commit` in an `EditableText` of `examples/editor`; the candidate window position is the caret rectangle's (`ImmGetCandidateWindow`); if Wine's default IME produces composition with `ImmSetCompositionStringW`, a test uses it, else it says so and the fake stands in.
**Proof:** F, `28.5-windows-editor-preedit.png`: `examples/editor` with a composition in progress (`compose:` events), the preedit underlined.
**Manual checks:** on the owner's PC with the Microsoft IMEs added (Settings → Time & language): Japanese (type, convert, choose a candidate), Chinese Pinyin, Korean; the candidate window opens next to the caret at 100%, 150% and on the second monitor; the emoji panel (Win+.) inserts an emoji; the touch keyboard and handwriting panel on a touch screen, if there is one (they may not work: record it). Record the answers.

### 28.6 Clipboard, settings, fonts and lifecycle
**Goal:** copy and paste work with other programs, the app follows the system's settings live, text uses the system's fonts, and the app's lifecycle is Windows'.
**Read:** SPEC §25.7 (clipboard), §25.8, §10, §13, §23.6 (the web's settings), §24.7 and §24.9 (Android's, for the shape), §12.10 (rows to add).
**Port from:** `shell/platform/windows/platform_handler.cc` (the clipboard), `settings_plugin.cc`, `system_utils.cc`, `windows_lifecycle_manager.cc`.
**Files:** `internal/platform/windows/` (`clipboard.go` plain-Go conversions, `clipboard_windows.go`, `settings.go`, `settings_windows.go`, `lifecycle.go`, `fonts_windows.go`), `internal/text/winfonts/` (plain Go), `internal/platform/settings.go` and `ui` (`CaretBlinkTime`, `DoubleClickTime`), `widgets/editable_text.go` (the blink), `internal/engine/backends_windows.go` (`SystemFontMatcher`), SPEC §12.10.
**Tasks:**
1. The clipboard (SPEC §25.7): text with the line-break conversion, `CF_HDROP` files, PNG and `CF_DIBV5` images, the retry on a busy clipboard, the read on a worker thread with the context, the errors.
2. The settings of SPEC §25.8 read from the registry and the system calls, followed on every `WM_SETTINGCHANGE`; `Settings` and `PlatformConfiguration` get the caret blink time and the double-click time (`// Deviation:` and a row in §12.10); `EditableText` blinks at that rate and does not blink when the system says never.
3. `internal/text/winfonts`: the family and file list from the directories and the registry (the reading is `_windows.go`, the matching plain Go), the generic families and the fallback chain of SPEC §25.8; `engine.SystemFontMatcher` on Windows; go-text's `fontscan` cache in `os.UserCacheDir()`.
4. The lifecycle of SPEC §25.8, the session end, and `Hidden` stopping the frames.
5. The dark title bar follows the setting (step 28.2 read it once); the title bars of all windows change live.
6. Self-capture under Wine with a Windows path and a relative one, and `GLUTTER_SCREENSHOT_AFTER`.
**Tests:** the clipboard conversions (CRLF, a lone `\r`, an embedded NUL, UTF-16 surrogates, a `DROPFILES` with several paths and one with a network path, PNG and DIB to image and back); the settings from fixture registry values (dark and light, absent keys, text scale 225, the blink time `INFINITE`, a locale list with a script tag, a 24-hour pattern); the font matcher over a list of families and files written for the tests as a stock Windows 10 and 11 have them (`sans-serif`, `serif`, `monospace`, an emoji, `zh-Hans`, `zh-Hant`, `ja`, `ko`, an Indic script, Thai, a missing family); the lifecycle table (visible, active, minimized, hidden, several windows, the session end); `EditableText` blink period.
**Wine tests:** a clipboard round trip of text, files and an image through the real clipboard (a second window, and a second process, stand in for another program); a busy clipboard (another thread holds it) is retried and then `ClipboardBusy`; a read cancelled by its context is `ClipboardReadTimeout`; writing `AppsUseLightTheme` in the prefix's registry and broadcasting `WM_SETTINGCHANGE` gives `OnSettings` with the new brightness; the matcher finds Wine's own fonts (Tahoma) and a generic family; minimize and restore give `Hidden` then `Resumed`; `GLUTTER_SCREENSHOT` with a Windows path writes the file.
**Proof:** F, `28.6-windows-text.png`: `examples/dev/text-tour` drawn with the fonts Wine has (Latin, Greek and Cyrillic; the missing glyphs of CJK and emoji are boxes there and a manual check on a PC).
**Manual checks:** on the owner's PC: copy and paste text, files and an image to and from Notepad, Explorer and Paint; switch Windows between dark and light and see the gallery change at once; change the accent color, the text size (Settings → Accessibility → Text size), turn on a high contrast theme and animation effects off; the CJK text and the color emoji of `examples/dev/text-tour`; the caret blink follows Control Panel's setting; log off or restart with the app open (it ends without a hang). Record the answers.

### 28.7 Shaders for Direct3D 12
**Goal:** every shader of the explicit renderer has HLSL for shader model 5.1 in `shaders_gen.go`, and `D3DCompile` turns each entry point into DXBC, with the bytecode kept in the shader cache.
**Read:** SPEC §9.3 ("Decided in step 19.3", the shader paragraphs), §9.8 ("Shaders", "Binding model"), §9.7 (Direct3D 12), D20, D25, §20 (naga).
**Port from:** none.
**Files:** `cmd/glutter-gen/internal/shaders` (the HLSL pass), `internal/gpu/explicit/shader.go` (`HLSL` and the register mapping), `internal/gpu/explicit/shaders_gen.go` (regenerated), `internal/gpu/d3d12/` (`compile_windows.go`, `hlslcache.go` plain Go, `doc.go`), `internal/gpu/shadercache`.
**Tasks:**
1. Find out what naga's command line does for HLSL (`naga in.wgsl out.hlsl --shader-model 51`, and the option that sets the register of a binding): the register of binding B in group G must be `register(<kind>B, spaceG)`. If the command line cannot say this, stop and ask (rule 7); the generator must not need a tool beyond naga.
   *Result (owner's decision, 2026-10-25):* naga 30.0.1's command line cannot say this for samplers (it writes a sampler heap and a buffer of indexes, `nagaSamplerHeap` and `nagaGroupNSamplerIndexArray` at `space255`, and has no option for the binding map or the special constants), and writes the registers of group 0 without a space. The generator therefore rewrites naga's HLSL in Go (`rewriteHLSL`, `checkHLSL`) and fails with a tagged error on any shape it does not know; it needs no tool beyond naga. Because the special constants cannot be asked for either, no shader may read `instance_index`: the pre-rotation of the blit moved from the first instance into a uniform (SPEC §9.8, "Decided in step 28.7").
2. `glutter-gen shaders` also writes, for each module, the HLSL, and puts it in `shaders_gen.go` as the new field `HLSL string` of `explicit.Shader` next to the WGSL and the SPIR-V; the entry points keep their stage and their HLSL names; the register mapping of each binding (kind, space, register) is recorded in `Shader`. The header records naga's version, and the test that compares a fresh generation with the checked-in files covers the HLSL.
3. Check every shader for what differs on Direct3D: `instance_index` and `vertex_index` (`SV_InstanceID` does not include the first instance: where a shader needs it, the generator uses naga's special constants binding and the register is recorded), derivatives in non-uniform control flow, the vertex semantics. Change a WGSL file only if the Vulkan and WebGPU goldens stay the same.
4. `d3d12.Compile(hlsl, entry, target, flags)` over `D3DCompile` (`win32` loads `d3dcompiler_47.dll` from System32): the blob, the messages, `D3D12ShaderCompileFailed` with them; flags per SPEC §9.8 (optimization level 3 in release builds, debugging information and no optimization with `GLUTTER_D3D12_DEBUG=1`).
5. The DXBC cache (SPEC §9.7): the key from the HLSL, entry point, target, flags and the file version of `d3dcompiler_47.dll` (`GetFileVersionInfoW`); a file with a bad `DXBC` header is dropped; no cache directory is not an error.
6. `D3DReflect` of each compiled entry point: the bound resources match the recorded mapping (the contract with the root signature of step 28.9).
**Tests:** the generator over fixture WGSL (bindings of every kind, two groups, an entry with a texture and a sampler, a vertex shader with `instance_index`) with the expected HLSL fragments and mapping; the cache key (each part changes it); the cache over a temporary directory (hit, miss, a bad header, an unwritable directory); route tests of `D3D12ShaderCompileFailed`; the regeneration test when naga is installed.
**Wine tests:** every entry point of every shader compiles to `vs_5_1` or `ps_5_1` and starts with `DXBC`; a second `Compile` with the cache is a hit and does not call `D3DCompile` (counted); a changed compiler version string is a miss; reflection reports the registers and spaces of the mapping; a deliberately broken HLSL gives `D3D12ShaderCompileFailed` with the compiler's line.
**Proof:** none.

### 28.8 The Direct3D 12 device: adapter, memory and resources
**Goal:** `explicit.Device` on Direct3D 12 offscreen: the adapter choice, the device at feature level 11_0, the queue and fences, buffers, textures, samplers, uploads and read-back.
**Read:** SPEC §9.3 (the device interface and every "Decided" paragraph about buffers, textures, limits and frames), §9.8 (all but "Binding model", "Shaders", "Pipelines" and "Swap chain"), §9.4 (the model), §9.7, D19, D25.
**Port from:** none (the Vulkan backend is the model: `internal/gpu/vulkan`, `memory.go`, `resources.go`, `frames.go`, `check.go`).
**Files:** `internal/gpu/d3d12/` (`dll_windows.go`, `types.go` and `vtables.go` with no OS tag, `adapter.go` plain Go, `device_windows.go`, `memory_windows.go`, `resources_windows.go`, `fence_windows.go`, `states.go` plain Go, `errors.go`, `check.go`), `internal/platform/windows/win32` (the COM helpers for DXGI and D3D12).
**Tasks:**
1. Loading and the entry points (SPEC §9.8 "Loading"); the interfaces and structures that the device calls (the mirrors and the vtable indexes, with their layout tests against `d3d12.h` and `dxgi1_6.h` of mingw-w64).
2. The adapter choice as a pure function over a list of adapter descriptions (hardware order, software skipped, WARP by name, an index, a part of a name), the DXGI enumeration, `D3D12CreateDevice` at 11_0, the optional debug layer and its messages, `D3D12Unsupported`, `D3D12NoAdapter`.
3. The queue, the fence and the event; the two frame slots; `Begin` and `Submit` without passes yet; waiting idle; device removal detection to `GPUDeviceLost` (`GetDeviceRemovedReason`); `d3d12Error` (the one function that turns an `HRESULT` into `GPUOutOfMemory`, `GPUDeviceLost` or `D3D12CallFailed`, listed in `errcheck.allow`).
4. Memory (SPEC §9.8): committed resources, the upload heaps of the ring buffers, the staging ring with its alignments, the readback buffers.
5. `NewBuffer`, `WriteBuffer`, `NewTexture` (rgba8, bgra8 and r8 with mip levels, `Level(i)`), `NewSampler`, `WriteTexture` through the staging ring, `ReadTexture` with `done` after the fence, `CopyTexture`; the state tracker and its batching of barriers (SPEC §9.8 "States"); `Limits` and the checks of §9.3.
6. The startup report lines of §9.7 for the device (adapter, feature level, binding tier).
**Tests:** the adapter choice (a table over fake adapter lists: the order, a software adapter skipped, WARP by name and by `auto`, an index out of range, a name that matches two, none); the state tracker (a texture drawn then sampled then copied: the barriers, batched; two levels of one texture in different states; a conflict is `D3D12StateConflict`); the staging ring (wrap, alignment of 256 and 512, a request larger than the ring, the release by frame); the row-pitch and size math against `explicit.Limits.AlignedRowPitch`; the `HRESULT` table; the limits checks; route tests of every tag.
**Wine tests:** a device is made at feature level 11_0 with the adapter `auto` chooses; `GLUTTER_D3D12_ADAPTER=` an index and a part of the name pick the same adapter, and a wrong one is `D3D12NoAdapter`; `GLUTTER_D3D12_DEBUG=1` logs that the layer is missing and goes on; a buffer is written and read back exactly; textures of each format are written and read back exactly (with a pitch that is not 256-aligned in the source), with mip levels and a view of one level; `CopyTexture` between textures; the fence wait returns once the GPU is done, and 100 frames in a row do not grow memory; `Close` leaves nothing; a second device in the same process.
**Proof:** none.

### 28.9 The Direct3D 12 device: pipelines, passes and parity
**Goal:** the explicit renderer draws every proof scene through Direct3D 12 offscreen and matches `soft`.
**Read:** SPEC §9.8 ("Binding model", "Shaders", "Pipelines", "Descriptors"), §9.3 (bind groups, passes, layers, "Frames"), §9.4 (the model), §17.
**Port from:** none (`internal/gpu/vulkan/resources.go`, `frames.go` and `parity_display_test.go` are the model).
**Files:** `internal/gpu/d3d12/` (`rootsig.go` plain Go, `rootsig_windows.go`, `descriptors_windows.go`, `pipeline_windows.go`, `bindgroup_windows.go`, `encoder_windows.go`, `mapping.go` plain Go, `parity_wine_test.go`), `internal/gpu/explicit` (only if a gap in the interface shows; any change is additive and shared by the other backends).
**Tasks:**
1. The root signature planner (plain Go): from the bindings of a pipeline's two entry points to root parameters (a root constant buffer view for each uniform binding, a table for the textures and one for the samplers of a group, spaces = groups), the DWORD count, the serialization with `D3D12SerializeRootSignature` version 1.0, the root signatures kept by the shape of the bindings. (No root constant for a first instance: step 28.7 moved the blit's rotation to a uniform and no shader reads `instance_index`.)
2. Descriptors (SPEC §9.8): the CPU heaps, the shader-visible heaps of a frame slot in blocks, `CopyDescriptorsSimple` into them when a bind group is made, the stand-ins for unused slots, `SetDescriptorHeaps`.
3. `NewPipeline`: the DXBC through the cache of step 28.7, the input layout from `VertexBufferLayout` (the semantics naga wrote), the blend state, the target format, the rasterizer without culling, the PSO; the pipeline library where `CreatePipelineLibrary` works, with its blob in the shader cache keyed as SPEC §9.8 says; PSOs are made at first use.
4. `NewBindGroup` and the encoder: `BeginPass` (clear, load and don't-care as `LoadOp` says), `SetPipeline`, `SetBindGroup` with the dynamic offsets as root CBV addresses, vertex and index buffers, the scissor and the viewport, `Draw` and `DrawIndexed`, `End`; `CopyTexture`; the barriers before each pass; the closing of the command list and `Submit` with the fence.
5. The parity test: the proof scenes of `gputest` through `explicit.Renderer` on the device, `Snapshot` against `soft` within `gputest.ProofTolerances`, as the Vulkan parity test does; the device loss rule of §9.3 with a device that reports removal on demand (a test hook).
**Tests:** the planner over every shader's bindings (each pipeline of the renderer: the parameter list, at most 20 DWORDs, spaces equal to groups, the offsets map to the right parameters); the blend, format, vertex-format, filter and address-mode mappings (tables); the load-op mapping; descriptor block allocation and reuse (plain-Go allocator); the pipeline cache key; the encoder over a fake COM layer (the order of barriers, heaps and root arguments of a frame that draws, copies and reads back); route tests of every tag.
**Wine tests:** every proof scene matches `soft` within the tolerance (the first run of each scene also compiles its pipelines: the time is logged); a second run with the cache compiles nothing (counted); a scene with more than one layer, a backdrop filter, a blend that reads the destination and a mask filter; a device lost on demand is recovered once and a second loss in 10 seconds ends with `GPUDeviceLost`; no leaks across 200 frames (the resource counts of the device).
**Proof:** none (offscreen).

### 28.10 Presentation and the renderer choice
**Goal:** windows are drawn by `d3d12` under Wine: the swap chain, resizing, damage, the choice of the renderer with its fallbacks, and the startup log.
**Read:** SPEC §9.8 ("Swap chain", "Synchronization", "Device removal"), §9.6, §9.7, §25.5, §25.3, §8.11 ("Frame pacing"), §22 (the GDI risk).
**Port from:** none.
**Files:** `internal/gpu/d3d12/` (`swapchain_windows.go`, `present.go` plain Go for the damage math), `internal/engine/backends_windows.go` and `renderers.go` (the candidates), `internal/gpu/gdiwindow` (the fallback checked), `internal/platform/windows` (the surface handle).
**Tasks:**
1. The swap chain (SPEC §9.8): creation on the command queue for the `HWND`, the format fall back, `MakeWindowAssociation`, `Configure` with `ResizeBuffers`, `Acquire` of the back buffer in the right state, `Present` with dirty rectangles and sync interval 0, `DXGI_STATUS_OCCLUDED` and the device-loss statuses; `D3D12SwapchainFailed`.
2. The engine's Windows candidates: `d3d12` on hardware, `d3d12` on WARP (`Options.Adapter` `warp`), `soft` (SPEC §9.6); by name `d3d12` has no WARP fallback; the chooser logs each failed try once; the first frame is the test of a candidate; `RendererUnavailable` for `gles` and `vulkan`.
3. The startup log lines of §9.7 for Direct3D 12 (`renderer chosen`, the adapter, the shaders built and from the cache, the pipeline library).
4. The window part: a swap chain that was released and `soft` drawing into the same window (SPEC §22): test it; if GDI shows nothing, make the surface a child window that `platform.SurfaceRenewer` makes again and record the decision in SPEC §25.5.
5. `GLUTTER_SCREENSHOT` reads the frame texture back; `Snapshot`; `GLUTTER_DAMAGE=0` and `Config.DisableDamage` work.
**Tests:** the candidate list and the choice with fake renderers (the first fails with each tag, WARP missing, all fail but `soft`, a name given); the damage rectangles to `DXGI_PRESENT_PARAMETERS` (clipping, from the top left, the empty case); the format fall back; the swap chain over a fake COM layer (resize while a frame is in flight waits for the GPU, a zero size does nothing); route tests of every tag.
**Wine tests:** the counter and the gallery draw their first frame with `d3d12` and the self-capture equals `soft`'s within the tolerance; resizing to three sizes presents each at its size; a damage frame equals a whole frame; `auto` with `GLUTTER_D3D12_ADAPTER` naming nothing logs the failure and ends on `soft` (and the frame is drawn); `GLUTTER_RENDERER=d3d12` with the same variable ends `RunApp` with `D3D12NoAdapter`; `GLUTTER_RENDERER=soft` works; an idle `d3d12` app asks for no frames; two windows share one device; scale 1.5 (the prefix with `LogPixels` 144).
**Proof:** F, `28.10-windows-gallery-d3d12.png`: `examples/gallery` drawn by `d3d12`.
**Manual checks:** on the owner's PC: run the gallery and read the renderer line of the log (which adapter?); on a laptop with two GPUs, which one is used; resize and drag between monitors without tearing or stretched frames; `GLUTTER_D3D12_ADAPTER=warp` and `GLUTTER_RENDERER=soft` both work; with the Graphics Tools feature installed, `GLUTTER_D3D12_DEBUG=1` reports no errors while scrolling the gallery; switch the user (fast user switching), lock the screen and sleep and wake the PC, and disable and enable the GPU in Device Manager: the app recovers or ends with the tag, never hangs; a Remote Desktop session. Record the answers.

### 28.11 Desktop services: tray, notifications, file dialogs, open URI
**Goal:** `examples/tray` works on Windows: the tray icon with its menu, balloons, the file dialogs and opening links.
**Read:** SPEC §25.9, §8.9 (the API of package `desktop`), §23.7 and §24.11 (how the web and Android plug in), §6.3 (rule 12), §21 (toasts).
**Port from:** none (Flutter has no counterpart; its apps use plugins).
**Files:** `internal/platform/windows/` (`tray_windows.go`, `menu_windows.go`, `balloon_windows.go`, `filedialog_windows.go`, `openuri_windows.go`, `services.go` plain Go, `worker_windows.go`), `desktop/` (the Windows plumbing, as `web.go` is the web's), `internal/platform/platform.go` (the optional interfaces), `gluttertest` if its fake desktop needs a Windows switch, `examples/tray`, SPEC §25.9.
**Tasks:**
1. The plumbing: the Windows value that `platform.DesktopProvider` returns, implementing Android's `Desktop` interface (open URI and notifications) and the new optional interfaces for a tray and for file dialogs; package `desktop` takes it in `servicesOf` and fails with `DBusUnavailableOnWindows` when it needs a bus; the worker thread (locked, `CoInitializeEx`, results posted).
2. The tray (SPEC §25.9): the notify icon, the callback message, the menu build and the modal show, the activation, `TaskbarCreated`, the diff of a rebuilt model, one tray at a time.
3. Balloons (SPEC §25.9): the queue, replace by ID, the fields and their limits, the owner icon, the close reasons, `NotificationsUnavailable`; check on Windows 10 and 11 whether a hidden icon shows its balloon (a manual check), and make the icon visible for the time of a notification if it does not.
4. File dialogs (SPEC §25.9): open (one, several, a folder), save, save-several, the filters, the owner, cancel as a result; `PortalHandle` as `win32:<hwnd>`.
5. Open URI (SPEC §25.9) with the Windows validation.
6. `examples/tray` runs: the tray, the menu, a notification and a file dialog; the example's header says what Windows lacks (buttons in balloons).
**Tests:** the tray model diff and the item numbering; the label escaping (`&`); the balloon queue (replace in place, replace queued, close of the shown one starts the next, the expiry); the limits of the fields (title 63, body 255, tooltip 127, with the ellipsis); the file-filter spec (`*.png;*.jpg`, no patterns, many filters); the URI validation table (`https`, `mailto`, `C:\x`, `javascript:`, a `file:` URI of an `.exe` and of a `.txt`, an empty string, a control character); the ERROR_CANCELLED to `Cancelled` mapping; route tests of every tag.
**Wine tests:** with a shell tray (`explorer /desktop=glutter,800x600` started by the harness) `Shell_NotifyIconW` adds, modifies and deletes the icon, and a click message that the test posts as the shell would reaches `OnActivate`; the menu built for a model has the items, separators, checks and submenus in order (`GetMenuItemInfoW`); a balloon is accepted by `NIM_MODIFY` and its click message calls `OnAction("default")`; `IFileOpenDialog` is made with the options and filters, shown on the worker thread, and closed by the test (`IDCANCEL` posted to the dialog window) as `Cancelled`; a custom URI scheme registered in the prefix's registry for a test program is opened by `OpenURI` and the program writes a file; the blocked schemes are refused before `ShellExecuteExW` is called.
**Proof:** F, `28.11-windows-tray.png` (root window: `examples/tray` with its icon in Wine's tray), and `28.11-windows-file-dialog.png` (the open dialog of `examples/tray`, with its filters), both by `scripts/wine-screenshot.sh`.
**Manual checks:** on the owner's PC (Windows 10 and, if possible, 11): the icon appears (in the overflow area at first: drag it to the bar), a left click shows the window, a right click shows the menu with its separators and checks, the tooltip; a click outside closes the menu; restart Explorer (`taskkill /f /im explorer.exe`, then `explorer`): the icon comes back; a notification appears as a toast, a click calls the app, a second one waits for the first; with Focus Assist on nothing appears and nothing breaks; the file dialogs (open one and several files, a folder, save with the overwrite prompt, the filters, cancel); open `https://` and `mailto:` links, and a `file:` link to an `.exe` is refused. Record the answers.

### 28.12 Drag and drop, and several windows
**Goal:** drag and drop with other programs and between the app's windows through OLE, and `examples/multiwindow` with dialogs and several windows.
**Read:** SPEC §25.10, §25.4 (dialogs and owners), §8.11 ("Drag and drop, how it works"), §8.7, §13, §12.10 (the rows on windows and drag).
**Port from:** none (Flutter has no drag and drop between applications).
**Files:** `internal/platform/windows/ole/` (`droptarget.go`, `dropsource.go`, `dataobject.go`, `formats.go` plain Go, the COM glue), `internal/platform/windows/drag_windows.go`, `window_windows.go` (owners, modal), `internal/engine` if the several windows need changes, `examples/multiwindow`.
**Tasks:**
1. The COM objects made in Go for `IDropTarget`, `IDropSource`, `IDataObject` and `IEnumFORMATETC` (SPEC §25.2); the formats model (plain Go): `CF_HDROP` with `DROPFILES`, `CF_UNICODETEXT`, `CF_TEXT`, the URL formats, the app's private format, the effects mapping.
2. Targets: `RegisterDragDrop` for each window, `DragEnter`/`Over`/`Leave`/`Drop` to `ui.DropEvent` and the returned effect, the data read at the drop with the 5 s limit.
3. Sources: `StartDrag` posts `DoDragDrop` with the loop timer, `QueryContinueDrag`, `GiveFeedback`, the data object from the `DragRequest`, the in-app recognition, `OnDragEnd`, the synthesized pointer up.
4. Several windows: dialog windows with an owner and the modal disable, the focus and activation between windows (`OnViewFocus` moves from one to the other), the task bar, closing the first window while others stay, one device and one renderer for all windows, `DestroyWindow` order.
5. `examples/multiwindow` runs with all of it.
**Tests:** the formats model (a `DROPFILES` with wide paths, relative and network paths, a text with `\r\n`, a URL, a data object that offers nothing we know, the enumerator's order and `Reset`/`Skip`/`Clone`); the effects mapping both ways; the drag state machine over fakes (enter, over with a changed key state, leave, drop, a drop that the app refuses, `DoDragDrop` cancelled by Escape, a drag that returns to the app's own window); the dialog and modal logic (a modal dialog disables its owner and enables it on close, a dialog whose parent is destroyed); route tests of every tag.
**Wine tests:** two windows of the test process: a drag from one (`DoDragDrop` driven by `SendInput`) to the other arrives as the app's own data (the private format); a data object made by the test with `CF_HDROP` and one with text, handed to the window's registered `IDropTarget` (found with `RegisterDragDrop`'s table through a probe), arrive as `ExternalDragData` with the files and the text; the effect the framework chooses is returned; Escape cancels a drag; a modal dialog's owner is disabled (`IsWindowEnabled`) until the dialog closes; closing the first window keeps the second; two windows draw with one `d3d12` device.
**Proof:** F, `28.12-windows-multiwindow.png`: two windows of `examples/multiwindow` and a dialog (root window, `scripts/wine-screenshot.sh`).
**Manual checks:** on the owner's PC: drag files from Explorer into the editor and the tray example, text from Notepad and from a web page, and the reverse (text and files out of the app to Notepad and Explorer, copy and move with Shift and Control); a drag between two windows of the app; Escape during a drag; a modal dialog blocks its owner and the owner's task-bar button flashes when clicked; Alt+Tab and the task bar with several windows; closing the first window of `multiwindow` while the second is open. Record the answers.

### 28.13 Accessibility: UI Automation
**Goal:** the semantics tree reaches Narrator, NVDA and the other UI Automation clients.
**Read:** SPEC §25.11, §25.2 (callbacks, floating-point thunks, COM objects), §8.10 (the AT-SPI2 bridge, whose model this follows), §7 (semantics updates), §22.
**Port from:** `shell/platform/windows/accessibility_bridge_windows.cc`, `flutter_platform_node_delegate_windows.cc`, `shell/platform/common/accessibility_bridge.cc` and `flutter_platform_node_delegate.cc`, and the Windows platform nodes of `engine/src/flutter/third_party/accessibility/ax/platform` (`ax_platform_node_win.cc`: the property and pattern mapping; `ax_fragment_root_win.cc`: the root of the tree, which the pinned commit has instead of `accessibility_root_node.cc`).
**Files:** `internal/platform/windows/uia/` (`model.go` plain Go, `controltype.go`, `props.go`, `patterns.go`, the COM provider objects, the events, the thunk files `thunk_amd64.s` and `thunk_arm64.s` with their Go declarations), `win32` (uiautomationcore bindings and the interface mirrors), `internal/platform/windows/window_windows.go` (`WM_GETOBJECT`), the engine's accessibility wiring.
**Tasks:**
1. The model: look at `internal/dbus/atspi` (`Model`, which mirrors one tree per view from `ui.SemanticsUpdate`); if it can move to a package with no bus in it without changing its behavior, move it and use it from both; else write the Windows one. The mapping from role and flags to control type, name, help text, states and the patterns a node supports (SPEC §25.11) is plain Go.
2. The floating-point thunks for `ElementProviderFromPoint` and `IRangeValueProvider::SetValue` in Go assembly for amd64 and arm64 (SPEC §25.2), with a test that proves the values arrive.
3. The providers as COM objects made in Go: the root fragment root, the node fragments, the pattern interfaces; the `ProviderOptions` for COM threading; `Navigate`, `GetRuntimeId`, `BoundingRectangle`, `SetFocus`, `GetFocus`, `ElementProviderFromPoint`.
4. `WM_GETOBJECT` and the on/off of SPEC §25.11 through `platform.Services.Accessibility()`; the actions of the patterns to `SemanticsActionEvent`s posted to the UI thread; the events with `UiaClientsAreListening`.
5. A test client in `internal/platform/windows/uia/uiatest` (`IUIAutomation`, from `uiautomationcore`/`UIAutomationClient`): walks the tree of a window, reads properties, calls patterns, listens to events.
**Tests:** the model over semantics updates (add, remove, move, reorder, a node unreachable from the root, several views); the control-type table; the pattern selection per node (flags and actions to patterns); the rectangle math at scales 1 and 1.5 and with the window not at the origin; the runtime id; the UTF-8 to UTF-16 offsets of the Text pattern; the enable/disable state machine; route tests of every tag.
**Wine tests:** `CUIAutomation::ElementFromHandle(hwnd)` returns the root; walking the gallery lists its buttons, texts and fields with their names, control types and bounding rectangles; `Invoke` on the counter's button increments it; `Toggle` on a checkbox, `Value.SetValue` on a text field, `RangeValue.SetValue` on a slider (the thunk), `Scroll` on a list; `SetFocus` moves the framework's focus; focus and property-change events are received by a client that subscribed. If Wine's `uiautomationcore` lacks something (it implements part of the client and of the core), the test skips that case with a message that says what is missing, and the case becomes a manual check.
**Proof:** none.
**Manual checks:** on the owner's PC: turn on Narrator (Win+Ctrl+Enter) and explore `examples/gallery`: moving through the elements reads their names and roles, Enter or Space activates a button, a checkbox says its state, a slider says its value and changes with the arrows, a text field reads its text and the caret while typing, a list scrolls; `examples/counter` says the new count; repeat with NVDA; inspect the tree with Accessibility Insights for Windows or Inspect (names, control types, patterns, bounds), and a high contrast theme. Record the answers.

### 28.14 The `.exe` and `glutter-windows`
**Goal:** `go run ./cmd/glutter-windows build ./examples/counter` makes an `.exe` with its manifest and icon that runs on Windows and under Wine; `run` and `shot` work on Linux.
**Read:** SPEC §25.1, §25.13 (proof method F), §16, D26.
**Port from:** none.
**Files:** `cmd/glutter-windows/`, `internal/wintool/` (`manifest.go`, `coff.go` and `rsrc.go` (the `.syso` writer), `ico.go`, `versioninfo.go`, `build.go`, `wine.go`), `.gitignore` (`*.syso`, if the fallback writes one), `docs/GUIDE.md` (a note), `internal/winetest` (use).
**Tasks:**
1. The manifest generator (SPEC §25.1) and its golden text.
2. The `.syso` writer in pure Go: a COFF object for amd64 and arm64 with a `.rsrc` section (the resource directory, the data entries, the relocations the linker needs), holding `RT_MANIFEST`, `RT_ICON` with `RT_GROUP_ICON` (16 to 256 pixels from the PNG, the 256 one stored as PNG) and `RT_VERSION`; the default icon (Glutter's) when none is given.
3. `build`: the overlay (or the temporary copy: find out which the go command accepts, SPEC §25.1), `-H=windowsgui` or `-console`, `-release`, the architectures, the output name; the version from `-version`.
4. `run`: builds and starts the `.exe` under Wine through `internal/winetest` (on the user's display, or `-headless` on Xvfb), shows its output, stops everything; on Windows it runs the `.exe` itself. `shot`: proof method F: builds, runs with `GLUTTER_SCREENSHOT` on Xvfb, reads the PNG; `-screen` takes the root window; `-env GLUTTER_X=v` is given to the app.
5. `docs/GUIDE.md`: how to build for Windows, the manifest, the icon, the GUI subsystem and where the log goes.
**Tests:** the manifest text (golden); the `.syso` written and read back with `debug/pe` and a small resource-directory reader (the entries, their sizes, the relocations); the icon sizes; the version info; the command lines the builder runs (a fake runner); the overlay file; route tests of every tag.
**Wine tests:** the built `.exe` of `examples/counter` runs under Wine; it reports `PerMonitorV2` awareness (`GetThreadDpiAwarenessContext`), the code page 65001, and loads its icon resource (`LoadImageW` of resource 1 has the right size); an `.exe` built with plain `go build` still runs and sets DPI awareness at run time; a GUI build has no console subsystem (`debug/pe` header) and a `-console` build has; `shot` of the counter equals the `soft` golden within the `d3d12` tolerance; `run` leaves nothing behind.
**Proof:** F, `28.14-windows-counter-exe.png`: the counter built by `glutter-windows` and captured with `shot`.
**Manual checks:** on the owner's PC: copy the `.exe` that `go run ./cmd/glutter-windows build ./examples/gallery` made (or build it on Windows with the same command) and double-click it: no console window opens, the icon shows in Explorer and the task bar, Properties → Details shows the version, the window is sharp at 150%, SmartScreen asks once (the file is unsigned); start it from a terminal and read the log lines there. Record the answers.

### 28.15 Every example, performance, and the manual checks
**Goal:** every example runs on Windows under Wine with Direct3D 12, the numbers are recorded, and the manual checks of the milestone are written for the owner.
**Read:** SPEC §15 (Windows), §19, §25.13, §17.
**Files:** `examples/examples_test.go` (and a Windows-tagged file), the examples where Windows needs a change, `cmd/glutter-windows` (`perf`), `scripts/perf-windows.sh`, `docs/PERFORMANCE.md`, `docs/MANUAL-CHECKS.md`, `README.md`, `docs/GUIDE.md`.
**Tasks:**
1. `examples/examples_test.go` builds every example, `tray` and `multiwindow` included, for `windows/amd64` and `windows/arm64` with `CGO_ENABLED=0` (skipped under `-short`); a Wine test (`TestEveryExampleDrawsItsFirstFrameUnderWine`, `glutter_wine`) starts each under Wine with `d3d12` and waits for its first frame; fix what an example needs (a path, a file name, a feature the platform lacks, with the example's header saying so).
2. `glutter-windows perf` and `scripts/perf-windows.sh` (the design of `glutter-android perf`, SPEC §24.13, and `internal/perfstats`): the cold start to the first frame (the engine's own timing, with an empty and with a warm shader cache), the idle CPU (the CPU time of the Wine processes of the prefix over a window), the engine's frame statistics (`GLUTTER_FRAME_STATS=1`), the memory (`/proc` of the Wine processes), the `.exe` size of the counter and the gallery. `docs/PERFORMANCE.md`: the Windows table, saying plainly that these are vkd3d on lavapipe under Wine and not a GPU on Windows.
3. `docs/MANUAL-CHECKS.md`: a section for each step 28.2 to 28.14 with the checks its **Manual checks** line lists, the command to run, numbered questions, "Status: pending" and "Answers: (not yet recorded)", as the phone sections have; and a section 28.15 for the whole sweep on a PC: every example, the gallery's scrolling and theme switch, the idle CPU in Task Manager, the cold start by eye, the memory of the counter. The introduction of the file says that it now also holds the checks of a Windows PC.
4. Propose the Windows performance targets for SPEC §15 from the Wine numbers and the owner's PC (the owner confirms them); `README.md`: a "Windows" section (what to install, building, running under Wine, what Windows lacks: toast buttons, snap layouts, `DirectManipulation`); `docs/GUIDE.md`: notes for Flutter Windows developers (no plugins, the `.exe` tool, the manifest, the log).
**Tests:** the examples build; the first-frame test; the plain-Go parts of `perf` (parsing, as the Android one).
**Wine tests:** as above.
**Proof:** none.
**Manual checks:** the sweep of task 3.
**Done when:** the default "Done when", every example draws its first frame under Wine, the Windows numbers are in `docs/PERFORMANCE.md`, and `docs/MANUAL-CHECKS.md` has a section for each step.

### 28.16 Font fallback that loads only the fonts that can help (Emetos)
**Goal:** a character that no font of the style has, a tab or another control character among them, no longer makes Glutter parse every font file of the style. A candidate is ruled out by its character map before its outlines are read, so a font that covers only another script costs nothing until that script is shown.
**Why:** Emetos found it (issues file, "A character no font has makes Glutter load every font of the style"). The first row with a tab made `styleFonts.ResolveFace` (`internal/text/layout/engine.go`) parse the 62 files that fontconfig lists for `monospace`: 116 MB on disk, 170 MB of Go heap and 300 MB more resident memory, on the UI thread in the first frame. Emetos works around it with a tiny font that has a glyph for U+0009.
**Read:** SPEC §10 (text, fonts, the fallback order of 1.2), §12.10 (the `Collection` and fallback rows), the 22.1–22.3 and 27.x entries of `docs/IMPLEMENTED.md` about fonts.
**Port from:** none. HarfBuzz and go-text's `shaping` take the default-ignorable characters out of the run and give the control characters no glyph of their own. `fontscan`'s footprints keep a font's coverage (`Runes`) without parsing it.
**Files:** `internal/text/layout/engine.go` (`styleFonts`), `internal/text/fonts.go` (`Collection`: coverage, lazy loading), `internal/text/scan.go` and the matchers if they must hand out coverage (`fontconfig`, `androidfonts`, `winfonts`, the web's), SPEC §10 and §12.10.
**Tasks:**
1. Control characters (general category `Cc`) and default-ignorable code points resolve to the first face of the style that loads, without the search and without the system fallback. The shaper keeps measuring a tab as before (tab stops of 1.4).
2. Each candidate's coverage is known before it is parsed: from the matcher where it has it (fontconfig's charset, `fontscan` footprints, the `winfonts` and `androidfonts` caches), else from the `cmap` table alone, read once and kept. A candidate whose coverage lacks the rune is skipped without `font.NewFont`.
3. A face is parsed only when it is chosen. If go-text can read glyph outlines lazily (a glyph the first time it is drawn), use that; if it cannot without changing go-text, say so and keep the full parse of the chosen face only.
4. A rune that no candidate covers goes to the system fallback (unchanged), then to the first face's missing-glyph box, still without parsing the rest.
**Tests:** a style of many fonts, written for the test, in which only the first and the last have Latin: a tab, `\r`, U+200B, U+FEFF and an unassigned code point parse at most the first file (count `Collection.load` calls); a Greek letter that only the third font has parses the first and the third; the result per rune is cached as before; the measures of a paragraph with tabs are unchanged (the tab-stop tests of 1.4 and a golden of a paragraph with tabs); the coverage from each matcher and from a `cmap` alone; a font whose `cmap` cannot be read is skipped with `FontLoadFailed` logged once. A benchmark: the first layout of a 10,000-line Go file with tabs against a style of 60 fonts, with its allocations, before and after (recorded in the entry).
**Display tests:** none.
**Proof:** none.
**Manual checks:** none; Emetos removes its `fonts.ControlsFont` workaround and checks its memory (its own issue).

### 28.17 `TreeSliverNode.SetExpanded` (Emetos)
**Goal:** an app can say which nodes of a `TreeSliver` are expanded without making the nodes again, also for nodes that are not shown.
**Why:** Emetos found it (issues file, "TreeSliver cannot set the expansion of a node that exists"). Its tree keeps the expansion in its model, by key, and must build every node again at each change, because a node's expansion can be given only when the node is made or toggled while it is shown.
**Read:** SPEC §11.3 (`TreeSliver`), §12.10 (the `sliver_tree.dart` rows), the 22.7 and 27.9 entries of `docs/IMPLEMENTED.md`.
**Port from:** none (Flutter's `TreeSliverNode._expanded` is private; the setter is a Glutter addition).
**Files:** `widgets/sliver_tree.go`, its tests, `material/widgets_reexport_gen.go` if it changes, SPEC §12.10.
**Tasks:**
1. `TreeSliverNode.SetExpanded(expanded bool)`: sets the expansion of a node whether it is shown or not; a node with no children and not lazy stays collapsed (as the constructor does). When the node belongs to a shown `TreeSliver`, the tree makes its active nodes again (the callback of 27.9), with no animation; `TreeSliverController.ExpandNode` and `CollapseNode` keep animating. Setting the value the node has does nothing.
2. The `// Deviation:` comment and a §12.10 row: a Glutter addition, because Go apps keep their tree's state in a model and Dart apps rebuild the nodes.
**Tests:** a hidden descendant expanded with `SetExpanded`, then its ancestor expanded: the descendant's children show; a shown node expanded and collapsed: the rows, `Parent()` and `Depth()` are right and no animation runs; a leaf stays collapsed; a lazy node expands; the same value twice rebuilds nothing; `NodeKey` with nodes made again keeps the model's expansion when the app sets it with `SetExpanded` (Emetos's case); the controller still animates.
**Proof:** none.
**Manual checks:** none.

### 28.18 The drag area of `WindowDecoration` (Emetos)
**Goal:** only the title and the empty part of `WindowDecoration`'s bar move the window, maximize it on a double click and open the window menu on a right click; the widgets an app puts in `Leading` and `Actions` get their own gestures only.
**Why:** Emetos found it (issues file, "WindowDecoration: the whole bar is the drag area"). Its menu button, workspace tabs and `+` button sit in the bar, so a drag of a tab moved the window, a double click maximized it and a right click asked for the window menu. Emetos works around it with a `GestureDetector` of no-op callbacks around its strip.
**Read:** SPEC §8.2 (step 3, `WindowDecoration`), §12.10 (the `WindowDecoration` row), the 27.4 entry of `docs/IMPLEMENTED.md`.
**Port from:** none (Glutter's own widget).
**Files:** `widgets/window_decoration.go`, its tests, SPEC §8.2 and §12.10.
**Tasks:**
1. The bar is a row of the `Leading` widgets, the draggable area and the `Actions` widgets; the gesture detector of the window (pan, double tap, secondary tap) covers the draggable area only: the title (default or `Title`) and the space around it, which takes the rest of the row. The window buttons stay as they are.
2. Update the §12.10 row and the sentence of §8.2.
**Tests:** a drag starting on a `Leading` widget and one on an `Actions` widget do not call `PerformWindowAction`; a drag on the title and one on the empty space between the title and the actions start a move; a double tap and a right click the same way; a `GestureDetector` with `OnTap` in `Actions` gets its tap at once (no wait for a double tap of the bar); the golden of the bar is unchanged.
**Proof:** none.
**Manual checks:** none; Emetos removes its no-op detector (its own issue).

### 28.19 Release 1.8
**Tasks:** confirm and record in `IMPLEMENTED.md`:
- the standard checks including the four Windows ones, the display tests, the browser tests, the device tests and the Wine tests (`GOOS=windows go test -tags glutter_wine -exec "$PWD/scripts/wine-exec.sh" -p 1 ./...` and the host-side Wine tests)
- the manual checks of 28.2 to 28.15 on a Windows PC, with the owner's answers in `docs/MANUAL-CHECKS.md`
- the performance numbers (28.15) and the Windows targets of SPEC §15, confirmed by the owner
- the API check and the error rules check
- the Emetos fixes of 28.16 to 28.18, listed in the release notes with what Emetos can remove (`fonts.ControlsFont`, the rebuilt tree nodes, the no-op detector of its title bar)

Then update the SPEC's version paragraph (the 1.8 sentence: Windows, and the fixes for Emetos) and the scope table, the README, and `third_party/flutter` NOTICE entries for the Windows embedder, and **ask the user** before tagging `v1.8.0` and pushing the tag.

### 28.20 An error boundary (Emetos, 1.8.1)
**Goal:** `widgets.NewErrorBoundary`, a widget that takes over the build errors of its subtree: when a widget under it fails to build, the boundary is told first and builds a fallback in place of its whole child, in the same frame.
**Why:** Emetos found it (issues file, "No error boundary: the host cannot tell whose widget failed"). Its views of extensions must show "<Name> failed" and turn the extension off in that tab when anything the extension built fails. Glutter catches a panic at the element that failed and tells only the one `OnError` of the application, so a panic deeper than the extension's own `Build` (in a widget it built, or in a `State` it wrote) is invisible to Emetos's `recover`. The owner chose (2026-10-26): the boundary replaces its whole subtree, and the step goes in 1.8.1.
**Read:** SPEC §14.2 (recovery points, `ErrorWidgetBuilder`, D15), §12.10, §12.13; `widgets/build_owner.go` (`errorWidgetFor`, `reportError`), `widgets/component_element.go` (`PerformRebuild`), `widgets/layout_builder.go`, `widgets/scroll_delegate.go`.
**Port from:** none (Flutter has no error boundary; a deviation, recorded in §12.10).
**Files:** `widgets/error_boundary.go` and its tests, `widgets/build_owner.go` and the places that call `errorWidgetFor`, the generated `material` re-exports (`go generate ./...`), SPEC §14.2 and §12.10.
**Tasks:**
1. `NewErrorBoundary(fallback func(bc BuildContext, err error) Widget, child Widget, opts ...ErrorBoundaryOpts) *ErrorBoundary`, with `ErrorBoundaryOpts{Key, OnError func(err error)}`. A `nil` fallback means the owner's error widget (`ErrorWidgetBuilder`, or `ErrorWidget`).
2. Every failure that now becomes an error widget (`errorWidgetFor`: a panic in `Build`, in `UpdateChild`, so in the `InitState`, `DidUpdateWidget` and `DidChangeDependencies` of a state below, in a `LayoutBuilder`'s builder, in a lazily built child of a sliver) finds the nearest `ErrorBoundary` above the failing element. If there is one:
   - its `OnError` is called with the error, once per error, before the owner's `OnError` (which is still called, as now);
   - the boundary becomes failed and is rebuilt in the same build pass: it builds `fallback(bc, err)` (the first error) in place of its child, so the failed subtree is unmounted (its states disposed) and never reaches a painted frame.

   Marking an ancestor dirty while a descendant builds is what Flutter forbids. Give the boundary its own way into the current build scope (the dirty list is re-sorted, as `dirtyElementsNeedsResorting` does), not a post-frame callback, which would paint the error widget for a frame.
3. A failed boundary stays failed: a rebuild of it, or a new child from its parent, builds the fallback again, and the old child is not tried again. A new `Key` makes a new boundary (the way to try again). Further errors while it is failed are only reported.
4. Boundaries nest: the nearest one takes the error. A panic in a fallback (or in the `OnError` callback) is an error of the boundary's own element, and goes to the next boundary up, or to the owner as now.
5. Without a boundary nothing changes. It works in release builds too.
6. SPEC: §14.2 says what a boundary does; a §12.10 row records the deviation (no Flutter counterpart). The doc comments end with `// Flutter: no counterpart`.
**Tests (table-driven):**
- a panic in a child's `Build`, in a grandchild state's `Build`, in a deeper `InitState`, in a `LayoutBuilder` and in an item of `ListView.builder` each show the fallback in the same pump, and the boundary's `OnError` is called before the owner's;
- the failed subtree's states are disposed;
- after the failure, a rebuild of the parent with a new child still shows the fallback; a new `Key` shows the child again;
- nested boundaries: the inner one takes it; a panic in the inner fallback goes to the outer one;
- a `nil` fallback shows `ErrorWidget`;
- without a boundary, the error widget takes the failed widget's place as before;
- a golden is not needed.
**Proof:** none.
**Manual checks:** none; Emetos replaces its `recover` in `ui.NewBuilder` and in its box with a boundary (its own issue).

### 28.21 The room of `WindowDecoration`'s `Leading` widgets (Emetos, 1.8.2)
**Goal:** the `Leading` widgets of `WindowDecoration` can take the room of the bar that is left after the gap, the `Actions` and the window buttons: they are laid out before the title, as one group with a bounded maximum width, and the title (the draggable area) gets what they leave.
**Why:** Emetos found it (issues file, "WindowDecoration: a Leading widget cannot take the room that is left"). Since 28.18 its menu and workspace tabs are `Leading` widgets, so that a drag, double click or right click on a tab is the tab's. But `Leading` widgets are children of the bar's row, next to the title, which is an `Expanded` with flex 1:
- a `Leading` widget with an unbounded width gets no limit;
- a `Flexible` one shares the row with the title, so the tabs get half of the bar at most.

Emetos works around it with a `ConstrainedBox` whose maximum is the window's width less Glutter's private constants (the 12-pixel gap and 46 pixels for each window button). If those constants change, the workaround breaks.
**Read:** SPEC §8.2 (step 3, `WindowDecoration`), §12.10 (the `WindowDecoration` row), the 28.18 entry of `docs/IMPLEMENTED.md`, `widgets/window_decoration.go`, and `widgets/navigation_toolbar.go` (Flutter's `NavigationToolbar` lays out leading and trailing first and gives the middle the rest, through a `MultiChildLayoutDelegate`).
**Port from:** none (Glutter's own widget); the layout follows `NavigationToolbar`'s delegate.
**Files:** `widgets/window_decoration.go`, its tests, SPEC §8.2 and §12.10.
**Tasks:**
1. Lay out the bar (the part before the window buttons) in this order, in the bar's height:
   - the `Actions` first, as one group with loose constraints;
   - then the `Leading` widgets, as one group (a row of minimum main-axis size) whose maximum width is what is left after the 12-pixel gap and the `Actions`. A loose `Flexible` among them takes what it needs, up to that room, and an `Expanded` one takes all of it;
   - then the title's draggable area, which gets exactly the rest (it may be 0 wide).

   The gap and the title area keep the window's gestures, as in 28.18. Right-to-left text direction mirrors the bar, as the `Row` did.
2. Nothing changes for a bar whose `Leading` and `Actions` have fixed widths: same positions, same golden.
3. Update the sentence of §8.2 and the §12.10 row. The doc comment of `WindowDecorationOpts.Leading` says what room the widgets get.
**Tests (table-driven):**
- a `Leading` group with a loose `Flexible` wider than the bar ends where the `Actions` begin, and the title area is 0 wide;
- a narrow one takes its own width, and the title gets the rest;
- an `Expanded` `Leading` takes all the room;
- a `Leading` widget with an unbounded width (for example a `Row` of max size) is limited and does not overflow;
- `Actions` keep their width; the window buttons are unchanged for each set of capabilities;
- right to left mirrors;
- the 28.18 gesture tests still pass (a drag on the gap and on the title moves; one on `Leading` does not);
- the existing golden is unchanged.
**Proof:** none.
**Manual checks:** none; Emetos removes its `ConstrainedBox` and the copied constants (its own issue).

### 28.22 The ellipsis cuts the last line at a character (Emetos, 1.8.3)
**Goal:** a line that ends with an ellipsis keeps every character that fits before the ellipsis, as Flutter does: the last line allowed by `MaxLines` is filled by grapheme cluster, not by word, before the ellipsis is added.
**Why:** Emetos found it (issues file, "Text with `TextOverflowEllipsis`: a line with no place to break gets only the ellipsis"). A one-line `RichText` with `Overflow: TextOverflowEllipsis` and a text with no place to break that is wider than the box (`fmt.Println(Shout(Greet("ev...`, after the tab of the indentation) shows only the ellipsis. Flutter shows the characters that fit, then the ellipsis.

The likely cause: `paragraph.Layout` (`internal/text/layout/lines.go`) breaks the lines by word first, keeps `MaxLines` of them, and only then calls `ellipsize` on the last kept line. When the word after the leading white space does not fit, it goes to a second line, which is dropped, so the last line is the white space and the ellipsis. A text with spaces shows the words that fit and then the ellipsis, where Flutter cuts inside the word that does not fit. With soft wrap on, a break after an ellipsis character `…` in the text leaves only that on the line.

Emetos works around it in its peek view: no soft wrap, an ellipsis only when the row has spaces, otherwise a clip, and the text before the match cut short.
**Read:** SPEC §10 (paragraph layout, `MaxLines`, ellipsis); `internal/text/layout/lines.go` (`Layout`, `breakLines`, `ellipsize`); `rendering/paragraph.go` (how `softWrap`, `MaxLines` and `Overflow` reach the paragraph); Flutter's `painting/text_painter.dart` (`ellipsis`, `maxLines`) and `rendering/paragraph.dart`.
**Port from:** the behavior of SkParagraph's line wrapper, which is not in `reference/`. When the line being built is the last one allowed (`maxLines` reached, or the only line when there is no limit) and the paragraph has an ellipsis, it takes clusters up to the width less the ellipsis, from the start of the line, without looking for a word break, and adds the ellipsis.
**Files:** `internal/text/layout/lines.go` and its tests, a widget-level test (`rendering` or `widgets`), and SPEC §10.
**Tasks:**
1. First write a test that shows the bug, at the paragraph level and through `RichText`. For each of these, give the result before and after the fix in the report:
   - a tab and then `fmt.Println(Shout(Greet("ev...`, wider than the box, with `MaxLines: 1`;
   - the same with `SoftWrap: false`;
   - a text with spaces;
   - a text that contains `…`.
2. When a line is the last one kept and the paragraph is ellipsized, the line runs from its start to the next hard break (or the end of the text), and `ellipsize` cuts it at the last grapheme cluster boundary where the text and the ellipsis fit. Trailing white space before the ellipsis is dropped, as now.
3. Nothing changes for text that fits, for text without an ellipsis, or for lines before the last.
4. If the box is narrower than the ellipsis itself, the ellipsis alone is shown, as in Flutter.
5. SPEC §10: say how the last line is cut.
**Tests (table-driven):**
- the four cases of task 1 keep the characters that fit, then `…`;
- the width of the line is at most the box's width;
- a right-to-left text;
- a line made of a combining sequence and an emoji with ZWJ is not cut inside a cluster;
- a box narrower than the ellipsis;
- `MaxLines: 2`: the first line still breaks at a word, and the second is cut at a character;
- `SoftWrap: false` without `MaxLines`.

A golden that changes because an ellipsized line now keeps more characters is looked at, and the reason is written in the report.
**Proof:** none.
**Manual checks:** none. Emetos removes its workaround in `peek_widget.go` (its own issue).

## M29: SVG images (1.9)

The owner asked on 2026-10-26 for Glutter to draw SVG images. They chose:
- `flutter_svg`'s API, in a package `svg`;
- the larger scope: text, masks, filters and CSS as well as shapes;
- a release, 1.9.

SPEC §26 and D27 are the design. The parser and the painter are Glutter's own, in plain Go, so the steps need no platform work. Each step is checked on every platform by the standard checks. The reference images of the tests are made once with `rsvg-convert` (SPEC §26.6), which is installed on the development machine.

`flutter_svg` is not in `reference/`. Step 29.1 adds `flutter_svg` (MIT) at a pinned version to `scripts/fetch-reference.sh` and to `reference/VERSION`, for the API's names, defaults and sizing only. The parser and the painter follow the SVG 1.1 and SVG 2 specifications, not `flutter_svg`'s compiler. Glutter's code ports none of `flutter_svg`'s code, so no license file is needed. If a step ports some, it adds the license and a NOTICE entry (SPEC §20).

### 29.1 The SVG parser
**Goal:** `internal/svg` parses an SVG document into a tree with the values resolved: XML, the CSS cascade, units, colors, transforms, path data, and `use`/`defs`/`symbol` references. Nothing is drawn yet.
**Read:** SPEC §26 (all), D27, §14.4, §12.
**Port from:** none (the SVG specifications). `flutter_svg` is fetched for the API of 29.4.
**Files:**
- `internal/svg/` (`doc.go`, the XML reader, `css.go`, `values.go` for lengths, colors, paints and transforms, `pathdata.go`, the tree and its resolution), its tests, and `internal/svg/testdata/` (the first test documents);
- `scripts/fetch-reference.sh`, `reference/VERSION`.
**Tasks:**
1. Fetch `flutter_svg` at its latest release into `reference/flutter_svg`, and pin it in the script and in `VERSION`.
2. The XML reader:
   - elements and attributes of the SVG and xlink namespaces;
   - `CDATA` and entities;
   - the text content of `text`, `tspan` and `style`;
   - every other element skipped with its children.
3. CSS:
   - the `style` attribute and `<style>` sheets, with the selectors of §26.2;
   - specificity, `!important` and order;
   - `@media` and `@import` skipped;
   - the properties that inherit, inherited down the tree.
4. Values, as SPEC §26.2 lists them: lengths and their units (a percentage resolved against the viewport, in its dimension), colors, paints, `transform`, `viewBox`, `preserveAspectRatio`, and number lists. An invalid value is ignored, except where §26.5 says it is an error.
5. Path data:
   - every command, absolute and relative;
   - the shorthand of numbers (`1.5.5`, `-1-2`) and the flags of arcs written without spaces;
   - the output is a `ui.Path`, with `ui.Path`'s SVG arc;
   - drawing stops at the first error, as browsers do.
6. The resolved tree:
   - each element with its computed style;
   - `use` expanded, with cycles cut and a depth limit;
   - `symbol` and nested `svg` as viewports;
   - `switch` (`requiredFeatures`, `systemLanguage` against the locale);
   - references by id (gradients, patterns, clip paths, masks, filters, markers ignored) kept for the painter.

   `Document.Size()` comes from `width`/`height` and the `viewBox`.
7. The errors of §26.5, each with a route test.
8. `BenchmarkParse` on a small icon and on a large document made by the test.
**Tests (table-driven):**
- every unit, color syntax, transform and path command;
- the CSS cascade: specificity, `!important`, inheritance, the `style` attribute over the sheet over the presentation attribute;
- `use` with a transform and an override, and a cycle;
- the size of a document with and without `viewBox`, `width` and `height`;
- the errors and their routes;
- a document of another namespace in the tree is skipped.
**Proof:** none.
**Manual checks:** none.

### 29.2 The SVG painter
**Goal:** a parsed document is recorded into a `ui.Picture` that draws its shapes, strokes, gradients, patterns, clip paths, group opacity, nested viewports and `data:` images (SPEC §26.3, except text, masks and filters), matching reference renders made by `rsvg-convert`.
**Read:** SPEC §26.3, §26.4, §26.6, §9 (what the renderers draw), `ui` (`Canvas`, `Path`, `Paint`, `Gradient`, `ImageShader`, `SaveLayer`).
**Port from:** none.
**Files:** `internal/svg/paint*.go`, its tests, `internal/svg/testdata/` (documents and their reference PNGs), the reference harness.
**Tasks:**
1. The harness (SPEC §26.6):
   - for each test document, a reference PNG made by `rsvg-convert` at a fixed size (`-update-references`, which skips with the install command when `rsvg-convert` is missing);
   - a test that renders each document with the software renderer and compares it with its reference within a tolerance.
2. The viewport: `viewBox` and `preserveAspectRatio` (every alignment, `meet`, `slice`, `none`), nested `svg` and `symbol` viewports, `overflow`.
3. The shapes of §26.3 (the `rx`/`ry` rules of `rect`), fill and stroke with every property, dashes, and `non-scaling-stroke`.
4. Paint servers:
   - linear and radial gradients with `href` inheritance, units, transforms and spread methods (focal radial gradients through the two-point conical gradient);
   - patterns, as an image shader of the tile, recorded at the device scale.
5. Group opacity through a save layer (only when the group has more than one child or overlaps itself), `clip-path` with its rules and units, and `display` and `visibility`.
6. `<image>` with a `data:` URL: raster formats through `ui`'s decoder, and SVG through this painter.
7. At least 40 test documents, one feature each, with their references.
**Tests:**
- the reference comparison of every document;
- unit tests of the viewport transform for every `preserveAspectRatio`;
- dashes along a curve.

A golden that differs from its reference beyond the tolerance is explained in the report, never widened silently.
**Proof:** none.
**Manual checks:** none.

### 29.3 Text, masks, filters and markers
**Goal:** SVG text, masks and the filters of SPEC §26.3 are drawn, matching their reference renders.
**Read:** SPEC §26.3 (text, masks, filters, color), §10 (paragraphs and fonts), `ui`'s image filters, color filters and save layers.
**Port from:** none.
**Files:** `internal/svg/text.go`, `mask.go`, `filter*.go`, their tests and test documents. Additions to `ui` if a filter needs one (an image filter run on the CPU), with their goldens.
**Tasks:**
1. Text:
   - `text`, `tspan` and `textPath`, as SPEC §26.3 says;
   - glyphs from Glutter's layout (shaped runs, the app's font collection);
   - placement by the per-character `x`, `y`, `dx` and `dy` lists, `text-anchor` per chunk, letter and word spacing, decorations, and fill and stroke of the glyphs;
   - the reference renders are made with the same font, a bundled one (Roboto), so that they can be compared.
2. Masks: a luminance or alpha mask through a save layer, a color matrix and `dstIn`, with the units of the mask.
3. Filters:
   - the filter region and its units;
   - the graph of primitives with named results;
   - each primitive of §26.3 on `ui.ImageFilter`s where they exist (blur, offset, color matrix, morphology, compose);
   - the rest on an image filter that runs on the CPU, added to `ui` with the soft renderer's support and, for the GPU renderers, a readback or an equivalent. Say which in the report.
   - `color-interpolation-filters` (linearRGB through the gamma color filters).
4. Markers (`marker-start`, `marker-mid`, `marker-end`, `orient`, `markerUnits`), which icons with arrows use.
5. Test documents for each, with their references.
**Tests:**
- the reference comparison;
- a filter graph with named results;
- a mask in a group with opacity;
- text with each anchor and in right-to-left text;
- the GPU renderers draw the filtered documents within the tolerance of `soft` (the display tests, `glutter_display`).
**Proof:** none.
**Manual checks:** none.

### 29.4 The `svg` package and its example
**Goal:** apps draw SVG with `flutter_svg`'s widgets. `svg.NewSvgPictureAsset`, `.String`, `.Memory`, `.File` and `.Network` load, cache and size the picture as SPEC §26.1 says, and `examples/svg` shows it on every platform.
**Read:** SPEC §26.1, §12, §13 (goroutines and `Post`), `reference/flutter_svg` (`svg.dart`, `SvgPicture`, `SvgTheme`, the loaders, the cache), `widgets/image.go` (how `Image` loads and sizes).
**Port from:** `flutter_svg`'s `SvgPicture` and its loaders: names, defaults and sizing only (MIT; if code is ported, the license goes in `third_party/flutter_svg` with a NOTICE entry).
**Files:**
- `svg/` (`svg.go`, `picture.go`, `loaders.go`, `cache.go`, `theme.go`) and its tests;
- `examples/svg/` with its assets and a golden;
- `examples` registry entries (the Windows, web and Android example lists);
- `cmd/glutter-gen` apicheck if the new package needs it.
**Tasks:**
1. The widget, its options and its sizing, as SPEC §26.1 says. `MatchTextDirection` mirrors in RTL. `ColorFilter` is applied to the picture. `SemanticsLabel` (or the document's `title`) goes to the semantics tree, unless `ExcludeFromSemantics`.
2. The loaders: assets through the bundle of the context (or `Bundle`), files, and network through `net/http` with `Headers`. Each runs on a goroutine with a context cancelled when the widget leaves the tree, and parses there. `PlaceholderBuilder` shows while it loads, and `ErrorBuilder` on failure (the error is also reported, §26.5).
3. `svg.Cache`: an LRU by source and theme with a byte limit, shared by the widgets of an app (no global state: it hangs off the binding, or is given in the options).
4. `svg.Parse`, `Document.Picture` and `Document.Size` (SPEC §26.1).
5. `examples/svg`: a grid of icons (`currentColor` from the theme, with a `ColorFilter`), a logo with gradients, a card with SVG text and a drop-shadow filter, and the same icon at three sizes. Add it to the lists of examples that run on the web, Android and Windows.
**Tests:**
- widget tests for each loader;
- the sizes: `Width` only, `Height` only, both, neither, under tight and loose constraints, and each `Fit`;
- the cache: one parse for two widgets of the same asset, and an eviction by size;
- `ErrorBuilder` and `PlaceholderBuilder`;
- semantics;
- the example's golden.
**Proof:** a screenshot of `examples/svg` on Linux in `docs/implemented-proof-images/`.
**Manual checks:** none.

### 29.5 Release 1.9
**Goal:** 1.9 is checked and published with the tag `v1.9.0` (CLAUDE.md, "Tags": a finished version is tagged without asking).
**Read:** the 28.19 entry of `docs/IMPLEMENTED.md` (the form of a release), SPEC §1, §3, §18.
**Tasks:**
1. Documents:
   - the SPEC's version paragraph gets a 1.9 sentence, and the scope of §3 a "Scope of 1.9" paragraph;
   - `README.md` gets a "What is new in 1.9" note and a short SVG example;
   - `docs/GUIDE.md` gets a section "13. SVG images", with `flutter_svg` in Dart beside `svg` in Go (checked by the docs test).
2. The checks:
   - the standard checks;
   - the display tests and the browser tests;
   - `examples/svg` under Wine, and on one Android emulator only (one AVD at a time, for memory);
   - the parse benchmark against the numbers of §26.4.
3. Merge into `main`, tag `step-29.5` and `v1.9.0`, and publish milestone M29 (rule 12): `git push --follow-tags origin main`, which takes steps 29.2 to 29.5 and their tags to GitHub.
**Proof:** none.
**Manual checks:** none.

### 29.6 A public software rasterizer that draws on any goroutine (Emetos, 1.9.1)
**Goal:** an app can turn a scene into pixels without `gluttertest`: package `offscreen` has a public software `ui.Rasterizer`, a `Surface` that redraws only what changed since its last frame, and a `Detacher` that makes a copy of a scene that any goroutine can draw. Full frames of the software renderer get faster.
**Why:** Emetos found it (issues file, "No public way to draw a view off screen and to read its pixels"). Its Remote Work view needs the pixels of a second view of a workspace, drawn when it changes and handed to a goroutine that sends them. Today it uses a `gluttertest.Tester` as its rasterizer, which puts `gluttertest` and the `testing` package in the editor binary. It draws on the UI thread, where a 1280x800 frame takes about 85 ms, so its caret does not blink. Drawing on another goroutine races with the next frame's layout (`go test -race`):
- a paragraph draws by asking the text engine that laid it out (`ui.ParagraphPainter`, through `textdraw.Expand`), whose caches have no lock;
- the paragraph object itself is laid out again by the next frame (`paragraph.Layout`).

The manager measured the software renderer on 2026-10-27: a 1280x800 `Scaffold` with no text takes about 50 ms, and one full of text about 45 ms. The time goes to compositing pixels one at a time (`composite`, `mix`, `store`), not to the glyphs. The owner chose (2026-10-27): 1.9.1, and the offscreen view on a binding of its own (step 29.7). The package and its names are SPEC D28.
**Read:** SPEC D28, §9.1 ("Damage"), §9.2, §9.9 (new, written with this step), §13, §12.10; `internal/gpu/soft/soft.go` (`Render`, `ImageRasterizer`, `composite`), `internal/gpu/damage.go` (`DamageTracker`), `internal/gpu/textdraw/textdraw.go`, `internal/text/layout/paint.go` and `lines.go`, `ui/picture.go` (`Rasterizer`), `ui/display_list.go`, `ui/scene.go`.
**Port from:** none (Flutter has no public software rasterizer; a deviation, recorded in §12.10).
**Files:** the new package `offscreen` (`rasterizer.go`, `surface.go`, `detach.go` and tests), `internal/gpu/soft` (fast paths, a region to draw), `ui` (what the detacher needs: the way to make a picture from operations, a paragraph that replays a recorded drawing), SPEC §9.2, §9.9 and §12.10.
**Tasks:**
1. `offscreen.NewRasterizer() *Rasterizer`, a `ui.Rasterizer` that draws with `internal/gpu/soft`. It keeps nothing after `RasterizeScene` returns, and two goroutines may use one at once. Apps use it in `ui.ToImageOpts{Rasterizer: ...}` (for `Scene.ToImage`, `Picture.ToImage`, `RenderRepaintBoundary.ToImage`).
2. `offscreen.NewDetacher() *Detacher` and `Detach(scene *ui.Scene) *ui.Scene`. Run it on the UI thread. It returns a scene that draws the same pixels and holds nothing that the framework changes later:
   - each `OpDrawParagraph` is replaced by what its paragraph draws now (`PaintParagraph`'s `ParagraphDraw`s, recorded and replayed), so the copy never reaches the text engine or the paragraph. Glyph snapping still happens when the copy is drawn, under its transform;
   - the pictures inside pictures are detached too;
   - a picture without a paragraph is kept as it is;
   - the copy of a picture is reused when the next scene has the same picture, so that the damage tracker still sees what did not change. The `Detacher` keeps only the copies of the last scene.

   Find anything else a scene reaches that the UI thread changes later (images that are disposed, retained layers, paths) and make the copy safe from it; say in the report what you found. Everything the renderer reads while drawing must also be safe for two goroutines at once (no lazy cache inside a `ui.Path` or a `ui.Image`).
3. `offscreen.NewSurface(width, height int) *Surface`, the pixels of one view across frames, used on one goroutine at a time:
   - `Draw(scene *ui.Scene) (damage []image.Rectangle, err error)` uses a `gpu.DamageTracker`. It redraws only the damaged rectangles over the last frame: each is cleared, then the scene is drawn with that rectangle as its clip, so the pixels equal those of a whole redraw;
   - the first frame, a new size (`Resize`) and a scene the tracker cannot bound redraw everything;
   - a scene that changes nothing returns no damage and draws nothing. This deviates from the tracker's rule for windows (the same scene again means draw everything): the surface's pixels are never lost;
   - `Image() *image.RGBA` is the last frame, valid until the next `Draw` or `Resize`.
4. The software renderer:
   - `soft` gets the way to draw a scene into a region of an existing image;
   - profile a full 1280x800 frame (a `Scaffold` with an `AppBar`, and the same full of 14-pixel text) and add fast paths where the time goes: an opaque solid color with `srcOver` (or `src`) over full coverage written without blending, rows of a mask that are full or empty, no allocation for each draw where one can be avoided;
   - pixels stay exactly the same: every golden test passes unchanged, and the display and parity tests that compare with `soft` keep their tolerances;
   - targets, in `BenchmarkFrame*` benchmarks in `offscreen`: a 1280x800 frame with no text under 10 ms, the frame full of text under 25 ms, a frame where only a caret (2x18 pixels) changed under 2 ms through a `Surface`. Report the numbers before and after. If a target cannot be met, report where the time goes.
5. `internal/gpu/soft.ImageRasterizer` and `gluttertest` keep working; `gluttertest.Tester.Screenshot` may use the new code.
6. SPEC: the new §9.9 gets the decisions of the step; §9.2 says what `soft` serves now; a §12.10 row records the public rasterizer (no Flutter counterpart). The doc comments end with `// Flutter: no counterpart`.
**Tests (table-driven):**
- `RasterizeScene` gives the same pixels as `soft.Render` for the `gputest` proof scenes, and as `Tester.Screenshot` for a widget tree;
- `Surface.Draw` after a change gives the same pixels as a whole redraw, for: text typed into a field, a moved caret, a scrolled list, a color change under an opacity layer, a backdrop blur (the tracker damages everything), a resize; and returns the damage rectangles it drew;
- a scene that changes nothing: no damage;
- the detached copy draws the same pixels as the scene. After the paragraphs of the source are laid out again with another width, and its images disposed, the copy still draws the old pixels;
- a race test (`go test -race`): the UI goroutine builds frames of a widget tree whose text changes and is laid out again, while another goroutine draws the detached scenes through a `Surface`. The race detector reports nothing;
- a picture that did not change keeps its detached copy (the damage of an unchanged frame is empty);
- the benchmarks of task 4.
**Proof:** none (no visible change); the numbers go in the report and `IMPLEMENTED.md`.
**Manual checks:** none.

### 29.7 An offscreen view, and release 1.9.1 (Emetos)
**Goal:** `offscreen.NewView` runs a widget tree in a view of its own, on the app's UI thread. It draws its frames on a goroutine of its own and hands their pixels and damage to the app. Then 1.9.1 is released.
**Why:** the rest of the same Emetos issue. Its Remote Work view makes a binding by hand today, over a `ui.PlatformHost` of its own, and paces its frames by the time the last picture took. The owner chose (2026-10-27) a view on a binding of its own, not a view in the app's binding. Glutter's binding composites every view in each frame, so a view in the app's binding would get a scene at the main window's rate, and none while that window is hidden. A binding of its own has its own frame rate, and its frames never wait for the main window.
**Read:** SPEC D28, §9.9, §13, §12.10; the 29.6 entry of `docs/IMPLEMENTED.md`; `ui/platform_dispatcher.go` (`PlatformHost`, `SetTextEngine`, the views), `widgets/binding.go` (`NewWidgetsBinding`, `WidgetsBindingOpts`, `AttachRootWidget`, `Post`), `widgets/run_app.go` (how `RunApp` attaches the root and the `View`), `internal/renderhost` (the fake platform's host).
**Port from:** none.
**Files:** `offscreen/view.go` and its tests, SPEC §9.9, §12.10, §1 and §3, `README.md`, `docs/GUIDE.md`.
**Tasks:**
1. `offscreen.NewView(parent *widgets.WidgetsBinding, size ui.Size, root widgets.Widget, onFrame func(Frame), opts ...ViewOpts) (*View, error)`, called on the parent's UI thread:
   - it makes a `ui.PlatformDispatcher` over a host of its own, with one view of `size` logical pixels times `ViewOpts.DevicePixelRatio` (default 1);
   - the dispatcher shares the parent dispatcher's text engine, so fonts loaded by the app work;
   - it makes a `widgets.WidgetsBinding` with the parent's `UIThread`, `Logger`, `ErrorReporter`, `ErrorWidgetBuilder` and `Debug`, and attaches `root` in a `widgets.View`, as `RunWidget` does;
   - `Post` and `ScheduleFrame` go through the parent's `Post`.
2. Frames:
   - `ScheduleFrame` asks for one frame, at most `ViewOpts.MaxFrameRate` per second (default 30; a timer, then a post to the UI thread). Begin-frame times come from a monotonic clock;
   - `RenderView` detaches the scene on the UI thread (29.6) and gives it to the view's raster goroutine. While that goroutine is drawing, a newer scene replaces the one waiting, so frames never queue up;
   - the goroutine draws it into a `Surface` and calls `onFrame(Frame{Image, Damage, Number})` there. `Image` is valid only during the call (the next frame draws into it), so the callback copies what it sends. A frame with no damage calls nothing;
   - a panic in `onFrame` is recovered and reported to the parent's error reporter; the view goes on.
3. `View.Binding()`, so the app can send input through its dispatcher; `View.SetSize(size)`; `View.Close()`, which detaches the root, stops the timer and the goroutine, and waits for it. It is safe to call twice. After `Close` nothing is posted, and nothing is kept: no scene list grows with the frames.
4. The tags of the errors (a nil parent or root, a size that is not positive, a view that is closed) with route tests.
5. Documents and release:
   - SPEC §9.9 (the view), §12.10, §1 (a 1.9.1 sentence) and §3;
   - `README.md` "What is new in 1.9.1";
   - `docs/GUIDE.md`: a short part on drawing a view off screen, in the section on windows or a new one (checked by the docs test).
6. The standard checks. Then merge, tag `step-29.7` and `v1.9.1`, and publish: `git push --follow-tags origin main` (CLAUDE.md, "Tags": a fix step that closes a patch version is published with its tag).
**Tests (table-driven):**
- a view of a counter: a tap through its dispatcher makes a frame whose image shows the new count (compared with `Tester.Screenshot` of the same tree);
- frames are paced: 100 `SetState` calls in a burst make at most a few frames;
- a blinking caret in a focused `TextField` makes small damage rectangles, and the callback gets them;
- a slow `onFrame`: the scenes in between are dropped, and the last one is drawn;
- `Close` while a frame is being drawn waits for it, and nothing runs after;
- 1000 frames: the memory the view holds does not grow (count the scenes kept, no timing);
- a panic in `onFrame` is reported and the next frame is still drawn;
- the error tags;
- `go test -race` with the parent on its UI thread.
**Proof:** a PNG of a frame of the view (the counter) in `docs/implemented-proof-images/29.7-offscreen.png`.
**Manual checks:** none. Emetos removes its host, its rasterizer made of a `Tester`, and `headlessPaceFactor` (its own issue).

### 29.8 A list keeps what the user reads in place when items are inserted before it (Emetos, 1.9.2)
**Goal:** a list with keyed items can keep its visible items where they are on the screen when items are inserted (or moved) before them, and it keeps following the start while the user is at the start. The new option is `MaintainVisibleContentPosition`, the name React Native's `FlatList` gives the same behavior.
**Why:** Emetos found it (issues file, "A reverse list does not keep what the user reads in place when items are added at its start"). The Events panel of its Parasite tab is a live log in a `ListView` with `Reverse: true`, so offset 0 is the newest row. When rows are added at item 0 while the user reads an older row, that row moves away by the height of the new rows. Emetos works around it with `ScrollController.JumpTo` by the added rows times their height, when the offset is not 0 (`keepPlace` in `extensions/parasite/clienttab.go`).

Flutter behaves the same way: `SliverMultiBoxAdaptorElement.performRebuild` sets the layout offset of a child that moved to a new index to null and gives the old offsets to the children now at the old indices (`widgets/sliver.dart`), even with keys and `findChildIndexCallback`. The manager checked on 2026-10-27 that Glutter matches it: in a reverse list of 50-pixel keyed rows, inserting 3 rows at item 0 moves a visible row by 150 pixels, with and without `FindChildIndexCallback`, at offset 0 and at offset 500. The owner chose (2026-10-27) the cheapest design that does what Emetos needs, in 1.9.2:
- the sliver keeps the layout offset of a child that moved, so the visible children stay put and the scroll offset does not change;
- the rows inserted before them are built only when they come into view, and the existing correction at item 0 (`ScrollOffsetCorrection`) fixes the offsets then;
- a correction of the scroll offset in every frame with new rows (anchoring in the viewport, as CSS scroll anchoring does) was rejected: it costs an extra layout pass for each insertion.

**Read:** SPEC §11 (scrolling, slivers), §12.10; `widgets/sliver.go` (`SliverMultiBoxAdaptorElement.PerformRebuild`, `indexToLayoutOffset`, the options structs `SliverListWidgetOpts`, `SliverBuilderOpts`, `SliverListOpts`, `SliverSeparatedOpts`), `widgets/sliver_prototype_extent_list.go`, `widgets/scroll_view.go` (`ListViewOpts`, how `ListView` picks its sliver), `widgets/scroll_delegate.go` (`FindIndexByKey`), `rendering/sliver_list.go` (`PerformLayout`: the leading children without a layout offset are collected and laid out again before the first child, and `ScrollOffsetCorrection` when item 0 does not land at 0), `rendering/sliver_fixed_extent_list.go`.
**Port from:** none (Flutter has no such option; a deviation, recorded in §12.10). Flutter's `widgets/sliver.dart` (`performRebuild`) and `rendering/sliver_list.dart` are the code it changes.
**Files:** `widgets/sliver.go`, `widgets/sliver_prototype_extent_list.go`, `widgets/scroll_view.go`, `rendering/sliver_list.go` and `rendering/sliver_fixed_extent_list.go` if they need it, their tests, the generated `material` re-exports (`go generate ./material`), SPEC §11 and §12.10, `docs/GUIDE.md` (the section on lists).
**Tasks:**
1. First write the test that shows the problem: a reverse `ListView.builder` of keyed rows of known heights with `FindChildIndexCallback`, rows inserted at item 0, at offset 0 and at an offset inside the list; the top-left of a visible row before and after. Give the numbers before and after the fix in the report.
2. Add `MaintainVisibleContentPosition bool` to `ListViewOpts` and to the options of `SliverList`, `SliverFixedExtentList`, `SliverVariedExtentList` and `SliverPrototypeExtentList` (every options struct that their constructors take). `ListView` passes it to the sliver it makes. It works only for children whose element moves to a new index by its key (keys and `FindChildIndexCallback`, or the keys of a list of children); without keys it does nothing, and the doc comment says so.
3. `SliverList` (the sliver whose children carry their layout offsets): when the option is on and the sliver is not at its leading edge (the `ScrollOffset` of its last constraints is above `precisionErrorTolerance`), `PerformRebuild` keeps the layout offset of a child that moved to a new index, and does not give the old offsets to the children that took its old indices. The new children then have no layout offset. `RenderSliverList.PerformLayout` already collects such leading children and lays them out before the first child that has an offset. Check that it does so for a child without an offset in the middle of the list, and fix it if it does not. When the first laid-out child is item 0 and does not land at 0, the existing `ScrollOffsetCorrection` fixes the offset, with no visible jump.
4. At the leading edge (offset 0 of the sliver: the newest row of a reverse log, the top of a feed), nothing changes from Flutter: the new items appear at the start and the rest moves, so the list follows the start.
5. The slivers whose layout offsets come from the index (`SliverFixedExtentList`, `SliverPrototypeExtentList`, `SliverVariedExtentList`): with the option on and not at the leading edge, the next layout returns a `ScrollOffsetCorrection` equal to the layout offset of the first visible child's new index less its offset before the rebuild. That is one correction pass, only in the frame where items were inserted before it.
6. With the option off, nothing changes: every existing test and golden passes as it is.
7. SPEC §11 says what the option does and why it is cheap. A §12.10 row records the deviation (Flutter has no such option; React Native's name). The doc comments of the new fields end with `// Flutter: no counterpart`, as other Glutter-only fields do, and `apicheck` passes.
8. `docs/GUIDE.md`: a short example of a live log (a reverse list that follows the newest row and keeps an older one in place while the user reads it), checked by the docs test.
**Tests (table-driven):**
- reverse and forward lists, at an offset inside the list: rows inserted at item 0, several at a time, in a run of frames; the visible rows keep their top-left to the pixel, and the scroll offset does not change;
- at offset 0: the new rows are shown at the start (the list follows), as without the option;
- after the insertion, scrolling to the start shows every new row in order, contiguous, with no gap or overlap, and the final offset is consistent (`ScrollController.Offset` at the start is 0);
- the fixed-extent, prototype and varied-extent lists: the same, through the correction;
- rows inserted after the visible ones: nothing moves;
- a visible row removed: the rest stays where Flutter puts it, with no panic;
- no keys: the option changes nothing;
- the option off: Flutter's behavior, as the check of 2026-10-27 measured (the row moves by the height of the new rows).
**Proof:** none.
**Manual checks:** none. Emetos removes `keepPlace` (its own issue).

### 29.9 The clipboard of an offscreen view (Emetos, 1.9.2)
**Goal:** an `offscreen.View` can have a clipboard of its own: `ViewOpts.Clipboard` takes a `ui.ClipboardHost`, and every clipboard path of the view's tree (copy, cut, paste, the paste check, the primary selection, rich content) goes to it and never to the desktop.
**Why:** Emetos found it (issues file, "An `offscreen.View` has no clipboard of its own"). The clipboard calls of a view go to its parent binding (`viewHost.SetClipboardText` and the others call `parent.PlatformDispatcher()`), which is the application's, and `WidgetsBinding.Clipboard()` cannot be replaced. A view that another machine types in (Emetos's Remote Work) must not read or replace the clipboard or the primary selection of the host's desktop. Its client must hear of the text its user copies, and give it the text to paste. Emetos works around it with a second binding, made only to be the view's parent, whose platform host is the view's clipboard (`internal/gui/app/headless_clipboard.go`).
**Read:** SPEC §9.9, D28, §12.10; `offscreen/view.go` (`viewHost`, its clipboard methods, `guardErr`), `ui/platform_dispatcher.go` (`ClipboardHost`), `ui/clipboard.go` (`RichClipboardHost`, `ClipboardKind`, the formats), `services` (the clipboard API the widgets use), `widgets/binding.go` (`Clipboard`), `widgets/editable_text.go` (copy, cut, paste, the primary selection, the paste check).
**Port from:** none.
**Files:** `offscreen/view.go` and its tests, SPEC §9.9.
**Tasks:**
1. `ViewOpts.Clipboard ui.ClipboardHost`. When it is nil, the view uses the app's clipboard, as in 1.9.1. When it is set:
   - `SetClipboardText` and `GetClipboardText` go to it;
   - if it also implements `ui.RichClipboardHost`, `SetClipboard` and `GetClipboard` (every kind, the primary selection included) go to it;
   - if it does not, a rich call for the clipboard kind and the text format goes to its text methods, and every other rich call (the primary selection, other formats) does nothing: an empty content, no error. The desktop is never reached.
2. Find every path from a widget of the view to a clipboard (the `services` clipboard, `EditableText`'s copy, cut and paste, the primary selection on a middle click and on a selection change, the paste check of the context menu, `SelectableRegion`, anything else the search finds) and check that each goes through the view's dispatcher. Say in the report what you found. A path that bypasses the dispatcher is fixed in this step.
3. The host's callbacks run on the UI thread: the app calls `done` there (or posts it). The view keeps its guard: after `Close` a late `done` does nothing. Say so in the doc comment.
4. SPEC §9.9: the clipboard of a view.
**Tests (table-driven):**
- a `TextField` in a view with a fake clipboard (text only, and rich): select all and copy, cut, paste through key events sent to the view's dispatcher; the fake gets and gives the text;
- a selection on a platform with a primary selection (Linux, through `foundation.TargetPlatform`): it goes to a rich fake, and to nothing with a text-only fake;
- the paste check (`HasStrings`) reads the fake;
- in every case, the app's clipboard (the parent's fake platform) is neither read nor written;
- nil: the app's clipboard, as in 1.9.1;
- a `done` called after `Close` does nothing.
**Proof:** none.
**Manual checks:** none. Emetos removes `clipboardParent` and its second binding (its own issue).

### 29.10 The platform configuration and the window of an offscreen view (Emetos, 1.9.2)
**Goal:** an `offscreen.View` starts with the app's platform configuration and follows its changes, can be given a `ui.WindowInfo`, and `SetSize` changes only the size.
**Why:** Emetos found it (issues file, "An `offscreen.View` starts with a default platform configuration and a blank window"). The view's platform configuration is the default one, not the app's (the 29.7 entry lists it as a follow-up). Its `ui.ViewConfiguration` has a blank `Window`: no decoration, not activated, not maximized. An app that draws its own title bar and its inactive state reads that window. `ViewOpts` sets neither. `View.SetSize` writes the view's own copy of the configuration, with a blank `Window` again, so a window set with `UpdateViewConfiguration` is lost at the next resize. The tree is mounted inside `NewView`, so a state that reads the configuration in `InitState` sees the default one. Emetos works around it with a root widget whose `InitState` sets both, and a call after each `SetSize` (`internal/gui/app/headless.go`). The owner chose (2026-10-27): the view follows the parent's configuration by default, since it needs no work from the app and mounts the tree once with the right values.
**Read:** SPEC §9.9, D28, §12.10; `offscreen/view.go` (`newView`, `SetSize`, `cfg`), `ui/platform_dispatcher.go` (`PlatformConfiguration`, `UpdatePlatformConfiguration`, `UpdateViewConfiguration`, the `On…Changed` callbacks), `ui/window_info.go`, `widgets/binding.go` (`WidgetsBindingObserver`, `AddObserver`), and how the binding hears of fonts and the caret blink time when they change.
**Port from:** none.
**Files:** `offscreen/view.go` and its tests, `ui` or `widgets` if the hook of task 2 needs it, SPEC §9.9.
**Tasks:**
1. Before the root is attached, the view's dispatcher gets the parent dispatcher's platform configuration (all of it: locales, text scale and its scaler, brightness, accessibility features, fonts, caret blink, the rest of the struct).
2. The view follows the parent's later changes of any field, until `Close`. The parent dispatcher's `OnPlatformConfigurationChanged` is one slot, owned by the parent binding, so do not take it. Use what the parent binding offers (a `WidgetsBindingObserver` on it, which `Close` removes), and check that every field is covered, including those with no observer method. If a field cannot be followed without a new public API, stop and report what you propose.
3. `ViewOpts.PlatformConfiguration foundation.Opt[ui.PlatformConfiguration]`: a fixed configuration instead of the parent's, which is not followed. The app may still change it through the view's dispatcher.
4. `ViewOpts.Window ui.WindowInfo` is the window of the view's configuration from the start; `View.SetWindow(info ui.WindowInfo) error` changes it (tag `ViewClosed` after `Close`) and the framework hears of it as a change of the view's metrics.
5. `View.SetSize` reads the view's current configuration from the dispatcher and changes only `PhysicalSize`, so the window and what the app set with `UpdateViewConfiguration` (padding, insets, display features) are kept.
6. SPEC §9.9: what the view's configuration is and when it changes. The 29.7 follow-up is closed.
**Tests (table-driven):**
- a state that reads `MediaQuery` (text scale, brightness, locale) and the window in `InitState` sees the app's values in the first frame, with no second build;
- a change of each field of the parent's configuration reaches the view (a rebuild, the new value);
- `ViewOpts.PlatformConfiguration`: the view keeps it and ignores the parent's changes;
- `ViewOpts.Window` and `SetWindow`: `WindowDecoration` draws the active and inactive state; `SetWindow` after `Close` returns `ViewClosed` (a route test);
- `SetSize` keeps the window and a padding set with `UpdateViewConfiguration`;
- after `Close`, a change of the parent's configuration does nothing (the observer is gone).
**Proof:** none.
**Manual checks:** none. Emetos removes `viewSetup`, `configure` and `applyWindow` (its own issue).

### 29.11 A default win after the arena is gone (Emetos, 1.9.2)
**Goal:** the gesture arena never panics when its default resolution runs after the arena it was scheduled for has resolved, been emptied, or been replaced by a new arena for the same pointer.
**Why:** Emetos found it (second issues list of 2026-10-27, "Crash (panic) in the gesture arena"): `gestures/arena.go` `resolveByDefault` panics with an index out of range, after the arena's members are gone, in a run with a real configuration. The manager's reading on 2026-10-27:
- `tryToResolveArena` schedules `resolveByDefault(pointer, state)` when one member is left. Flutter does it with `scheduleMicrotask`, which runs before the next event. Glutter's "microtask" is `GestureBinding.Post`, a post to the UI thread, so other pointer events can run first;
- `resolveByDefault` checks only that some arena exists for the pointer (`m.arenas[pointer]`), not that it is the arena it was scheduled for. If the last member rejected (the arena became empty and was removed) and a new down opened a new arena with the same pointer id before the post ran, the old, empty `state.members[0]` is read.
**Read:** SPEC §13 (the UI thread, `Post`), the gestures part of SPEC §11; `gestures/arena.go`, `gestures/binding.go` (`Post`, how pointer events are dispatched, `Close` and `Sweep`), how pointer ids are given to a mouse, touch and pen down on each platform (`gestures/converter.go` or where `PointerData.Pointer` is set); Flutter's `gestures/arena.dart`.
**Port from:** Flutter's `gestures/arena.dart` `_resolveByDefault` (the same check, with the identity of the arena added; a deviation, since Glutter's microtask is a post).
**Files:** `gestures/arena.go` and its tests, SPEC §12.10 if the deviation needs a row.
**Tasks:**
1. First write a test that panics on the current code: the sequence of Emetos's crash, reproduced with the arena manager and a scheduler that holds the posted function until the test runs it (down, close with one member, the member rejects, a new down for the same pointer id, then the post runs). Find any other sequence that reaches the panic (a hold and release, a sweep before the post, a pointer cancel) and add each.
2. `resolveByDefault` does nothing unless the arena of the pointer is still the one it was scheduled for and it still has exactly one member, open or closed as Flutter expects. Look at the other functions that read `state` after a post or a callback (`resolveInFavorOf` and `Sweep` call members, which may add or remove members of the same or another arena) and make them safe in the same way.
3. A member that is told it lost or won must still be told exactly once, as now: no gesture is accepted twice, and none is left without an answer.
4. If the cause is that pointer ids are reused on some platform where Flutter's are unique, say so in the report; do not change the ids in this step.
**Tests (table-driven):**
- every sequence of task 1, without a panic, and with the right member accepted or rejected once;
- the existing arena tests, ported from Flutter's `arena_test.dart`, unchanged;
- a widget test: two taps on a `GestureDetector` with a double-tap recognizer whose second down comes before the post of the first arena runs.
**Proof:** none.
**Manual checks:** none.

### 29.12 A new pointer id for each down on Linux (Emetos, 1.9.2)
**Goal:** the Linux platform (Wayland and X11) gives every pointer a new id at each down, as Flutter's engine does and as Glutter's Windows, Android and web platforms already do, so two gestures never share an arena key.
**Why:** step 29.11 found the trigger of Emetos's arena crash. On Linux the mouse never sets `PointerIdentifier`, so every press has id 0. A touch keeps the Wayland touch id, which the compositor reuses, and a stylus keeps its tool id. Flutter's `PointerDataPacketConverter` (`engine/src/flutter/lib/ui/window/pointer_data_packet_converter.cc`, `UpdatePointerIdentifier`) gives a new id at each down of a device and keeps it until the up or cancel. Windows (`internal/platform/windows/pointerstate.go`), Android (`internal/platform/android/pointerconv.go`) and the web do the same. Step 29.11 made the arena safe when ids repeat; this step removes the repetition, which also fixes what 29.11 left (`Hold` and `Release` look the arena up by pointer id alone, as in Flutter).
**Read:** SPEC §8.5 (input), §12.10; `internal/platform/linux/input` (`pointer.go`, `touch.go`, `stylus.go`, their tests), the Wayland and X11 code that calls them, `internal/platform/windows/pointerstate.go` and `internal/platform/android/pointerconv.go` (the model), the 29.11 entry of `docs/IMPLEMENTED.md`.
**Port from:** Flutter's `engine/src/flutter/lib/ui/window/pointer_data_packet_converter.cc` (`UpdatePointerIdentifier`, the pointer states by device).
**Files:** `internal/platform/linux/input` and its tests; the Wayland and X11 backends only if they must keep the state.
**Tasks:**
1. A pointer state per device (the mouse, each touch slot or id, each stylus tool), as the engine keeps: at a down the device gets a new id (a counter of the platform, never reused in a run), every event of that contact until its up or cancel carries it, and hover events between contacts carry the id of the last contact, as Flutter's converter does.
2. The device id (`Device`) stays what it is now; only `PointerIdentifier` changes.
3. Wayland and X11 both go through it; a touch frame with several touches gives each its own id.
4. Nothing else changes in what the framework sees: positions, buttons, kinds and the synthesized events are the same.
**Tests (table-driven):**
- two mouse presses in a row get two different ids, and the moves and the up of a press carry its id;
- a touch id that the compositor reuses gets a new pointer id at each down; two touches at once have different ids;
- a stylus: each contact of the same tool gets a new id;
- a cancel ends the contact like an up;
- a widget test through the fake platform's Linux input path, if it has one: a double tap with the mouse is recognized, and the 29.11 sequence no longer reaches the guarded paths.
**Proof:** none.
**Manual checks:** none.

### 29.13 Shapes outside the clip are skipped before their mask is made (Emetos, 1.9.2)
**Goal:** the GPU renderers do no work for a shape that is outside the visible area. The geometry hash of a path is not made again in each frame.
**Why:** Emetos found it (second issues list of 2026-10-27, "Drawing cost grows with everything on the page, including what's off screen"). In its preview, 85% of the drawing time is spent hashing paths and masking them, so a frame takes over a second. The manager's reading on 2026-10-27:
- `explicit`'s `pathMask` (`internal/gpu/explicit/primitives.go`) calls `gpu.ShapeOf`, then asks the coverage atlas for tiles (`masks.Tiles`), for every path, arc and stroke the analytic pipeline cannot draw;
- `ShapeOf` hashes the path with `ui.Path.Fingerprint`, an FNV over each byte of each point (`ui/path_flatten.go`), in every frame;
- nothing checks first whether the shape's bounds, under its transform and widened by its stroke, meet the clip of the command (`s.outer`, the clip's bounds). The command is skipped only when its clip is empty;
- `gles/paths.go` has the same order, and `gpu.ClipKey` hashes the paths of clips the same way (`internal/gpu/clipmask.go`).
**Read:** SPEC §9.1 (GLES, the coverage atlas), §9.2, §9.3 (the explicit renderer), §9.9 (a detached scene is drawn on another goroutine: nothing the renderer reads may be a lazy cache that two goroutines write); `internal/gpu/mask.go` (`ShapeOf`, `MaskMargin`), `internal/gpu/clipmask.go`, `internal/gpu/explicit/primitives.go`, `frame.go` (`shape`), `scene.go`, `internal/gpu/gles/paths.go`, `internal/gpu/soft` (how `soft` bounds its work, for comparison), `ui/path.go` and `ui/path_flatten.go` (how a path is built and changed, `Fingerprint`), `ui/display_list.go` (what `OpDrawPath` keeps of a path).
**Port from:** none (Impeller culls by coverage, `Entity::GetCoverage`, but Glutter's renderers are its own).
**Files:** `internal/gpu` (`mask.go`, `clipmask.go`, a cull helper), `internal/gpu/explicit`, `internal/gpu/gles`, `ui` (the path's fingerprint), their tests and benchmarks, SPEC §9.1 and §9.3.
**Tasks:**
1. First a benchmark that shows the cost: a scene with many paths (icons, SVG-like shapes, strokes) in a tall scrolled list where most of them are outside the viewport, drawn through `explicit` on the fake device (`internal/gpu/explicit/fakedevice`) and through `gles` where a benchmark can run without a display. Report the time and the share of `Fingerprint` and `masks.Tiles` before and after (a CPU profile).
2. Cull early: before anything else of a shape command (the paint, `ShapeOf`, the atlas), compute the shape's device bounds (its bounds under the transform, widened by the stroke width, the joins and the anti-aliasing margin, as `MaskMargin` does) and skip the command when they do not meet the clip bounds of the command. The test is conservative: a shape that touches the visible area is drawn as now. Do the same for the analytic shapes, images, text runs and any other command whose bounds are cheap, if they are not culled already; say which were.
3. The fingerprint of a path is made once, not in every frame:
   - it is computed eagerly when the path changes (or when it is recorded into a display list), never lazily on first read, so two goroutines drawing the same detached scene never write it (SPEC §9.9);
   - a path that is not changed again keeps its fingerprint across frames, so a scene that redraws the same pictures hashes nothing;
   - pick the cheapest design that keeps that rule (for example, a hash updated as verbs and points are added, reset by the operations that rewrite the path), and say why in the report;
   - hash 64-bit words, not one byte at a time, if the atlas and clip-mask keys keep their quality.
4. Nothing else changes: every golden, parity and display test passes with its current tolerances; the atlas still finds a mask it made in an earlier frame.
5. SPEC §9.3 (and §9.1 for `gles`) says how commands are culled and how path keys are made.
**Tests (table-driven):**
- a shape fully outside the clip makes no atlas request and no instance (count them on the fake device), for each kind of shape command, under a translation, a scale and a rotation;
- a shape that only touches the clip with its stroke or its anti-aliased edge is still drawn;
- a path's fingerprint is the same as before for the same path, changes when the path changes, and is not written while the path is drawn (`go test -race` with two goroutines drawing one detached scene, as in 29.6);
- the benchmark of task 1, with the numbers before and after in the report; the goal is that the cost of a frame grows with what is visible, not with what is in the scene.
**Proof:** none.
**Manual checks:** none.

### 29.14 A keyboard without a keymap is not an error (Emetos, 1.9.2)
**Goal:** when a Wayland compositor sends `wl_keyboard.keymap` with the format `no_keymap` (when the last keyboard is unplugged), Glutter drops the layout without logging an error, and keys work again when a keyboard with a keymap returns.
**Why:** Emetos found it (second issues list of 2026-10-27, "Spurious error log"). The protocol allows `no_keymap` (format 0), but `keyboard.onKeymap` (`internal/platform/linux/wayland/keyboard.go`) logs every format other than `xkb_v1` with `slog.Error`.
**Read:** SPEC §8.2 and §8.5 (Wayland, input); `internal/platform/linux/wayland/keyboard.go`, the `wl_keyboard.keymap` event in the Wayland protocol (`wl/wayland_gen.go`, `WlKeyboardKeymapFormatNoKeymap`).
**Port from:** none.
**Files:** `internal/platform/linux/wayland/keyboard.go` and its tests.
**Tasks:**
1. `no_keymap`: drop the layout, stop the key repeat, release the keys that are held as the compositor's leave would, and log at `Debug` at most. A format that is neither `no_keymap` nor `xkb_v1` (one the protocol may add later) stays a `Warn`, not an `Error`, since the app goes on.
2. The keys sent while there is no keymap are ignored without a log for each key.
3. A later `xkb_v1` keymap makes the keyboard work again, as now.
**Tests (table-driven):** with the keyboard's handlers called directly, as the existing keyboard tests do: `no_keymap` logs nothing above `Debug` (a captured `slog` handler), drops the layout and the repeat; a key without a keymap is ignored; a new `xkb_v1` keymap restores the keys; an unknown format logs a `Warn`.
**Proof:** none.
**Manual checks:** none.

### 29.15 What an idle frame allocates (Emetos, 1.9.2)
**Goal:** a frame in which only a caret blinks allocates little, and nothing in proportion to the parts of the scene that did not change. Glutter's share of Emetos's idle allocations is found and cut.
**Why:** Emetos found it (second issues list of 2026-10-27, "while idle with only the cursor blinking, about 2 frames per second, the Go heap grows by about 11 MB/s until garbage collection runs"). That is about 5 MB for each idle frame. Emetos cannot yet tell whether it comes from Emetos or from Glutter; this step measures Glutter's part, with Glutter's own `examples/editor` and a large text, and fixes what is Glutter's.
**Read:** SPEC §9.1 (damage, retained layers), §9.2, §9.9, §13, §15 (performance targets); the 29.6 entry of `docs/IMPLEMENTED.md` (how `soft` was profiled); `widgets/editable_text_state.go` (the caret blink), `rendering` (repaint boundaries, the layer tree, `compositeFrame`), `ui/scene.go`, `internal/gpu/explicit/frame.go` and `scene.go`, `internal/gpu/damage.go`, `internal/engine` (the frame loop).
**Port from:** none.
**Files:** wherever the allocations are; benchmarks in the packages that own them; SPEC §15.
**Tasks:**
1. Measure first. Benchmarks with `b.ReportAllocs` (and a heap profile, `-memprofile`) of one caret-blink frame of a focused `TextField` in a large page (`examples/editor` with a long text, and a `Scaffold` with many widgets), split by stage:
   - the framework's frame (build, layout, paint, `compositeFrame`), through `gluttertest` or the fake platform;
   - the renderers: `explicit` on its fake device, `gles` where a benchmark can run, `soft`;
   - the damage tracker and, for `offscreen.View`, the detacher and the surface.
   Report the bytes and allocations of each stage, and the top allocation sites.
2. Cut the allocations that grow with the scene and not with the change: a repaint of the caret should not record, copy, hash into new memory or encode again the pictures that did not change. Reuse the frame's buffers across frames (instance arrays, command lists, maps, slices) where the code makes them new for each frame.
3. Target: a caret frame of `examples/editor` with a 5,000-line text allocates under 256 KB in each of the framework and the renderer, and the bytes do not grow with the length of the text. If a target is not met, report where the rest goes and why it cannot be cut in this step.
4. Nothing visible changes: every golden, parity and display test passes as it is.
5. SPEC §15: the new numbers. Say in the report what of Emetos's 5 MB per frame Glutter's own example reproduces, so that Emetos knows what is its own.
**Tests (table-driven):**
- the benchmarks of task 1, with the numbers before and after in the report and `IMPLEMENTED.md`;
- an allocation test (`testing.AllocsPerRun`, or a bytes count from `runtime.ReadMemStats` around the frame) for the caret frame of the framework and of `explicit` on the fake device, with a bound well above the measured value so that it is not flaky, and below the old one;
- `go test -race` of the buffers that are now reused across frames.
**Proof:** none.
**Manual checks:** none.

### 29.16 No `testing` in programs (Emetos, 1.9.2)
**Goal:** no Glutter program links the `testing` package, and a test keeps it that way.
**Why:** Emetos found it (issues file, "`testing` is linked into every Glutter program"). `internal/platform/linux/dl/layout.go` is not a test file, and it imports `testing` for `AssertLayout`, so every program that links the Linux platform (Linux desktop and Android) links `testing`. The manager checked on 2026-10-27 with `go list -deps ./examples/counter`: it is the only cause on linux/amd64 and android/arm64; js/wasm and windows/amd64 do not link `testing`. It costs size, nothing else (Go registers its flags only in a test binary).
**Read:** SPEC §8.1 (rule 3, the layout tests), §25.2 (the Windows `layouttest` package, the model for this one); `internal/platform/linux/dl/layout.go` and every test that calls `dl.AssertLayout` (`xkb`, `fontconfig`, `x11`, `wayland`, `wayland/decor`, `wayland/wl`, `internal/gpu/nativewindow`, `dl` itself); `examples/examples_test.go`.
**Port from:** none.
**Files:** a new package `internal/platform/linux/dl/layouttest` (or the place SPEC §8.1 names, if it names one), the tests that call it, a guard test, SPEC §8.1.
**Tasks:**
1. Move `AssertLayout` out of package `dl` into a package that only tests import, `internal/platform/linux/dl/layouttest`, as Windows has `win32/layouttest`. The tests call it from there. `dl` no longer imports `testing`.
2. A guard test (in `examples`, next to the build tests): `go list -deps` of every example, for linux/amd64, android/arm64 (`CGO_ENABLED=1` is not needed for the list), js/wasm, windows/amd64 and windows/arm64, and none of them lists `testing` (or `testing/...`) or `gluttertest`. When it fails, it names the package that imports it (`go list -f '{{.ImportPath}} {{.Imports}}'`).
3. Search for any other non-test file that imports `testing`, `net/http/httptest` or `gluttertest` outside the test helper packages, and say what you found.
**Tests (table-driven):**
- the guard test of task 2, which fails on the code before the move (say so in the report);
- every layout test passes from its new place.
**Proof:** none.
**Manual checks:** none.

### 29.17 The arena's microtasks run before the next pointer event (Emetos, 1.9.2)
**Goal:** what the gesture arena schedules as a microtask (the default win of `tryToResolveArena`) runs before the binding handles the next pointer event, as a Dart microtask does, also when a slow frame makes several pointer events be dispatched in one turn of the event loop.
**Why:** Emetos found it (third issues list of 2026-10-27, "The gesture arena resolves its default winner on the next turn of the event loop"). Steps 29.11 and 29.12 removed the panic and the wrong resolution, but `GestureBinding.Post` still runs the default win on the next turn of the loop. A tap whose arena is resolved by default therefore fires after the pointer events that were queued behind it, out of order. Emetos works around it with a scheduler of its own (`fixGestureArena`), chained to `GestureBinding.OnDispatchEvent`.
**Read:** SPEC §13 (the UI thread, `Post`), §8.5; `gestures/arena.go` (`scheduleMicrotask`), `gestures/binding.go` (`flushPointerEventQueue`, `HandlePointerEvent`, `handlePointerEventImmediately`, `Post`), where the binding makes its `GestureArenaManager`; Flutter's `GestureBinding._flushPointerEventQueue` and `GestureArenaManager._tryToResolveArena` in `reference/flutter`.
**Port from:** `gestures/binding.dart`, `gestures/arena.dart` (the behavior of Dart's microtask queue around them).
**Files:** `gestures/binding.go`, `gestures/arena.go` if needed, their tests, SPEC §13.
**Tasks:**
1. The gesture binding keeps a queue of microtasks. The arena manager it makes schedules into that queue. The queue is drained, first in first out (including the tasks a task schedules), before each pointer event is handled. A single `Post` is also made when the queue goes from empty to non-empty, so that a lone event's microtasks still run on the next turn when no other event comes.
2. Nothing else changes order: a `Post` of anything else is still a post, and a gesture binding made without the queue (tests that pass their own `scheduleMicrotask`) works as now.
3. SPEC §13: say where Glutter's microtasks run, and that this is Dart's order for the arena.
**Tests (table-driven):**
- several pointer events dispatched in one turn (`flushPointerEventQueue` with a queue of events, nothing posted run in between): a tap rejected by a move past the slop, then a new press, with the same id and with new ids; the first arena is resolved before the second press is handled, and every callback fires in the order Flutter gives;
- a lone tap still wins by default on the next turn;
- a microtask that schedules another runs both before the next event.
**Proof:** none.
**Manual checks:** none.

### 29.18 A field mounted with the focus opens its input connection (Emetos, 1.9.2)
**Goal:** an `EditableText` whose `FocusNode` already has the primary focus when the field is mounted (or its state made again) takes keys, without a click.
**Why:** Emetos found it (third issues list, "An `EditableText` mounted again with the focus on its node gets no input connection"). `EditableTextState` opens its input connection only when the focus changes (`handleFocusChanged` → `openOrCloseInputConnectionIfNeeded`), as Flutter's does. A field mounted again under a node that kept the focus shows the focus and the caret, but `services.TextInput` has no client, so every key is lost. Emetos also saw that a tap on a raw `EditableText` did not change its selection or bring the connection back.
**Read:** SPEC §11 (text input), §13; `widgets/editable_text_state.go` (`InitState`, `DidChangeDependencies`, `DidUpdateWidget`), `widgets/editable_text_input.go` (`handleFocusChanged`, `openOrCloseInputConnectionIfNeeded`, `RequestKeyboard`), `widgets/focus_manager.go` (`ConsumeKeyboardToken`), `rendering/editable.go` (its tap recognizer); Flutter's `EditableTextState` and `RenderEditable._handleTapDown`/`_handleTap` in `reference/flutter`.
**Port from:** `widgets/editable_text.dart`, `rendering/editable.dart` (for the tap).
**Files:** `widgets/editable_text_state.go`, `widgets/editable_text_input.go`, maybe `rendering/editable.go`, their tests, SPEC §11 and §12.10.
**Tasks:**
1. When the state is made (after its first build, a post-frame callback as Flutter uses for autofocus) and the node has the primary focus, the field does what a focus change would do: it opens the input connection (when it should have one: not read only), starts the caret and puts the caret on screen. The same when `DidUpdateWidget` gets a new node that already has the focus, if that path does not do it yet. A `// Deviation:` comment and a §12.10 row: Flutter opens the connection only on a focus change or a tap.
2. The tap: find why a tap on a raw `EditableText` did not move the caret in Emetos's test. Port Flutter's behavior: where Flutter's `RenderEditable` moves the selection and the field asks for the keyboard on a tap, Glutter does the same. Report what was wrong (or that nothing was, with the test that shows it).
3. No second connection: a field that already has one does not open another, and nothing changes for a field without the focus.
**Tests (table-driven):**
- a field mounted again under a node with the primary focus (a `Stack` removed around it, a key changed) takes typed text; with and without a placeholder, as in Emetos;
- a node given to a new field in `DidUpdateWidget` while it has the focus;
- a read-only field opens nothing;
- a tap on a raw `EditableText` with the focus moves the caret and the field takes keys.
**Proof:** none.
**Manual checks:** none.

### 29.19 The caret of obscured text (Emetos, 1.9.2)
**Goal:** with `ObscureText`, the caret, the selection and a tap's position fall on the right bullet, for any text and any obscuring character.
**Why:** Emetos found it (third issues list, "The caret of an obscured `EditableText` is placed by byte offsets into the string of bullets"). The field shows `strings.Repeat(ObscuringCharacter, GraphemeCount(text))` (`EditableTextState.BuildTextSpan`, `RenderEditable.obscured`), but the selection keeps the byte offsets of the real text. The bullet U+2022 is three bytes, so after "secret" (offset 6) the caret is drawn after two bullets instead of six. Text that is not ASCII is wrong in other ways. In Flutter the obscured string has one character for each UTF-16 unit of the text, so its offsets are the text's; Glutter's offsets are bytes, so it must map them. Emetos works around it with `ObscuringCharacter: "*"`, which is still wrong for text that is not ASCII.
**Read:** SPEC §10, §11; `rendering/editable.go` (every place that turns a selection or caret offset into a position of the paragraph and back: the caret rect, the selection boxes, `GetPositionForPoint`, word and line boundaries, semantics), `widgets/editable_text_state.go` (`BuildTextSpan`, the obscured last character if Glutter ports `obscureShowCharacterAtIndex`); Flutter's `RenderEditable` in `reference/flutter`.
**Port from:** `rendering/editable.dart` (behavior; the offset map is Glutter's).
**Files:** `rendering/editable.go`, `widgets/editable_text_state.go`, their tests and goldens, SPEC §10 or §11 and §12.10.
**Tasks:**
1. One grapheme of the text is one obscuring character. The render object maps an offset of the text to an offset of the obscured string (its grapheme index times the length of the obscuring character), and back (a position in the obscured string to the start of the grapheme). Every place that reads or writes paragraph offsets while the text is obscured goes through the map. An offset inside a grapheme maps to its start.
2. If the widget shows the last typed character (Flutter's `obscureShowCharacterAtIndex`, on mobile), the map holds for it too.
3. A `// Deviation:` comment (Flutter's map is the identity because Dart counts UTF-16 units) and a §12.10 row.
**Tests (table-driven):**
- the caret after "secret" is after six bullets, with the bullet and with `*`;
- text that is not ASCII (`pässwörd`), an emoji with a ZWJ, and a combining accent: the caret, the selection boxes and a tap in the middle of the bullets each fall on the right grapheme;
- a golden of an obscured field with the caret in the middle of its text.
**Proof:** none.
**Manual checks:** none.

### 29.20 A jump into a long list costs one window of items (Emetos, 1.9.2)
**Goal:** a list whose items have different heights can jump to any offset (a click on the scroll bar, `JumpTo`), and the jump lays out only the items near the new offset, not every item between the old one and the new one.
**Why:** Emetos found it (third issues list, "A `SliverList` lays out every item between the first one it has and the offset of a jump"). `RenderSliverList.PerformLayout` finds the first child at the scroll offset from the children it has and adds more with `InsertAndLayoutChild`, as Flutter's does, so a jump into a Markdown preview of 3,000 blocks builds and lays out every block in between, in one frame. `ItemExtentBuilder` would find an item at once, but it fixes each child's extent, which a paragraph only knows after its layout. Emetos wrote its own list for this (a Fenwick tree of heights and an anchor block).
**Read:** SPEC §11.4 (slivers, and `MaintainVisibleContentPosition` of step 29.8); `rendering/sliver_list.go` (`PerformLayout`, the leading-children path and the `ScrollOffsetCorrection` at item 0), `rendering/sliver_multi_box_adaptor.go`, `widgets/sliver.go` (`EstimateMaxScrollOffset`, the element's child manager), `widgets/scroll_view.go`; Flutter's `RenderSliverList.performLayout` in `reference/flutter`.
**Port from:** none (Flutter has no counterpart; the default stays Flutter's).
**Files:** `rendering/sliver_list.go`, `rendering/sliver_multi_box_adaptor.go`, `widgets/sliver.go`, `widgets/scroll_view.go`, the material re-exports, their tests, SPEC §11.4 and §12.10, `docs/GUIDE.md`.
**Tasks:**
1. An option `EstimateItemOffsets bool` in `ListViewOpts` and in the options of `SliverList` (the same structs that got `MaintainVisibleContentPosition`). With it, when the scroll offset is more than one viewport plus the cache extent past the last child the sliver has (or before its first), the sliver does not walk there. It drops its children and makes the child at the estimated index: the offset divided by the average extent of the items it has measured (kept across layouts), capped by the child count when it is known. That child gets the estimated layout offset. Layout goes on from there as usual.
2. The estimate is corrected as items are measured: when the user scrolls back to item 0 and its offset is not 0, the existing `ScrollOffsetCorrection` fixes it. The scroll extent comes from `EstimateMaxScrollOffset`, as now. Nothing jumps on screen after a jump: the window shown is laid out exactly; only the offsets far from it are estimates.
3. With the option off, nothing changes (every existing test and golden passes). With both options on, `MaintainVisibleContentPosition` still keeps the first visible row in place.
4. A `// Deviation:` comment, a §12.10 row, SPEC §11.4, and a short example in `docs/GUIDE.md` (its docs test passes).
**Tests (table-driven):**
- a list of 3,000 items of varied heights: a `JumpTo` to the middle and to the end builds and lays out at most the items of one window plus the cache extent (count the builder calls), with the option; without it, the count is Flutter's (all items in between);
- after a jump, scrolling back to the start ends with item 0 at offset 0 and no gap or overlap;
- a jump backwards from the end;
- with `MaintainVisibleContentPosition` too, an insert before the visible row after a jump keeps the row in place;
- a benchmark of the jump with and without the option.
**Proof:** none.
**Manual checks:** none.

### 29.21 No memory leaks in a running app (1.9.2)
**Goal:** an app that runs for hours keeps a flat live heap, a flat goroutine count and flat C memory: what a frame, a gesture, a route, a field, a window or an off-screen view takes is given back when it is done. Every leak found is fixed.
**Why:** the owner made memory leaks a priority (2026-10-27). Step 29.15 cut the garbage of an idle frame, but nothing tests that the memory an app holds stays flat over time. Emetos measured a flat live heap in one idle run (34 to 64 MB); a leak would show only in longer use: routes pushed and popped, fields focused, windows and views opened and closed, images and fonts loaded.
**Read:** SPEC §9 (caches: glyph, raster, atlas, mask, path, shader, image), §10 (font and shaped-run caches), §13 (the UI thread, `Post`, timers), §14, §9.9 (`offscreen.View.Close`); `foundation` (`ChangeNotifier` listeners), `scheduler` (tickers, frame callbacks), `gestures` (`hitTests`, the arena and router maps by pointer, the 29.17 microtask queue), `widgets` (element and state disposal, `GlobalKey` registry, `FocusManager`), `painting` (image cache), `internal/gpu` caches, `internal/platform/*` (per-window and per-pointer state, purego C memory).
**Port from:** none.
**Files:** wherever the leaks are; leak tests next to the code; SPEC §15 (a "memory over time" paragraph).
**Tasks:**
1. A leak harness for tests (`gluttertest` or an internal test helper): run a scenario N times, then `runtime.GC()` (twice) and read `runtime.MemStats.HeapInuse`/`HeapObjects` and `runtime.NumGoroutine()`. A scenario leaks when the live heap or the goroutines grow with N (compare N and 4N runs, not an absolute bound, so it is not flaky). Where a leak is found, a heap profile (`pprof` `inuse_space`, diffed between the two runs) names the site.
2. Scenarios, each table-driven:
   - idle caret frames of `examples/editor` (the 29.15 scene), with `explicit`, `gles` (fake devices) and `soft`;
   - scrolling a long list back and forth, with `MaintainVisibleContentPosition` and `EstimateItemOffsets`;
   - pushing and popping a route with an animation, a dialog, a tooltip, a menu;
   - mounting and unmounting widgets with tickers, focus nodes, text controllers, scroll controllers, `GlobalKey`s, images, `SvgPicture`s;
   - focusing and unfocusing a text field (input connection, caret timer, selection overlay, the 29.18 post-frame path);
   - taps, drags, double taps and long presses with new pointer ids each time (the arena, router and `hitTests` maps; 29.12 makes every press a new id, so a map keyed by pointer that is not cleaned grows);
   - opening and closing windows on the fake platform (multiwindow), and `offscreen.NewView`/`Close` (goroutines, binding, surface);
   - loading fonts and images at run time (the caches must stay within their bounds).
3. Fix every leak found, at its cause (a missing `RemoveListener`, `Dispose`, `Stop`, map delete, cache bound). A cache that grows by design gets a bound and a test of the bound.
4. C memory: for the Linux backends (purego), check that what is malloc'd per frame, per event or per window is freed (count allocations and frees through `dl`'s helpers in a test, on the fake compositor where possible). Report what cannot be tested without a display.
5. SPEC §15: what is tested, and the numbers (live heap and goroutines after N and 4N runs of each scenario).
**Tests (table-driven):** the scenarios of task 2 as tests under the default `go test` (fast enough: a few seconds each; longer soaks behind `-short=false` only if needed), each failing before its fix when a leak was found.
**Proof:** none.
**Manual checks:** none.

### 29.22 Release 1.9.2 (Emetos)
**Goal:** 1.9.2 is released with steps 29.8 to 29.21.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.2 sentence: lists that keep what the user reads in place and jump without laying out what is in between, an offscreen view with its own clipboard and the app's configuration and a window, a gesture arena that no longer panics and runs its microtasks before the next event, a new pointer id for each down on Linux, shapes outside the clip culled before their masks, fewer allocations in idle frames, a field mounted with the focus that takes keys, the caret of obscured text, no error log without a keymap, no `testing` in programs), and a "Scope of 1.9.2" paragraph next to the one of 1.9.1.
2. `README.md`: "What is new in 1.9.2".
3. The standard checks of rule 8, and `go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow`.
4. Merge, tag `step-29.22` and `v1.9.2`, and publish: `git push --follow-tags origin main`, which takes steps 29.8 to 29.22 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

### 29.23 Early key handlers also run when nothing has the focus (Emetos, 1.9.3)
**Goal:** a `FocusManager` early key handler (and a late one) sees every key event, also when no node has the primary focus, so that an app can claim a key before any focused widget sees it at any time.
**Why:** Emetos found it (fourth issues list, 2026-10-28, "A key handled by a hardware keyboard handler still reaches the focused widget"). `HardwareKeyboard.HandleKeyData` gives every key to the focus system, also those a hardware handler handled, as Flutter's `KeyEventManager` does; so after F2 a fast next letter also starts the Explorer tree's find, and Enter adds a line in the editor. An early handler could claim the key, but `highlightModeManager.handleKeyMessage` returns before the early handlers when `primaryFocus` is nil (Flutter's `FocusManager.handleKeyMessage` does the same), which Emetos hits for a few frames when a tab closes and the next one takes its place (Ctrl+, opening Settings). Emetos works around it in `internal/gui/kit/typeahead.go` with a hardware handler and an early handler together. The owner's issue offered two fixes; this step takes the smaller one (early handlers that run without a focus), which keeps `HandleKeyData` Flutter's and lets Emetos drop the hardware handler.
**Read:** SPEC §8.5 (keys), §11 (focus), §12.10; `widgets/focus_manager.go` (`handleKeyMessage`, `AddEarlyKeyEventHandler`, `AddLateKeyEventHandler`, `ApplyFocusChangesIfNeeded`), `services/hardware_keyboard.go` (`HandleKeyData`, `SetKeyMessageHandler`); Flutter's `FocusManager.handleKeyMessage` in `reference/flutter`.
**Port from:** `widgets/focus_manager.dart` (the order of the handlers; the run without a focus is Glutter's).
**Files:** `widgets/focus_manager.go`, its tests, SPEC §11 (where the key handlers are described) and §12.10, `docs/GUIDE.md` if it shows a way to claim keys.
**Tasks:**
1. When `primaryFocus` is nil, `handleKeyMessage` still updates the highlight mode, runs the early handlers (a `Handled` result handles the event, `SkipRemainingHandlers` stops it unhandled, as now), skips the walk up the focus chain, and runs the late handlers when no early handler stopped the event, as it does after a chain that ignored the key. The debug message "No primary focus" stays, for the chain.
2. A `// Deviation:` comment and a §12.10 row: Flutter ignores a key when nothing has the focus.
3. The doc comments of `AddEarlyKeyEventHandler` and `AddLateKeyEventHandler` say that they see the keys also when nothing has the focus.
**Tests (table-driven):**
- with no primary focus: an early handler that returns `Handled`, `Ignored`, `SkipRemainingHandlers`; what `HandleKeyData` returns, and whether the late handler is called, for each;
- the Emetos case: a focused field is disposed (its node loses the focus; before the focus update runs, `primaryFocus` is nil), a key arrives and an early handler claims it, then the focus moves to another field and that field never sees the key;
- with a primary focus, nothing changes (the existing tests pass).
**Proof:** none.
**Manual checks:** none.

### 29.24 A UI-thread check that costs a nanosecond (Emetos, 1.9.3)
**Goal:** `foundation.UIThread.IsCurrent` and `AssertCurrent` find the calling goroutine in about a nanosecond, with no `runtime.Stack`, on amd64 and arm64, and stay exact.
**Why:** Emetos found it (fourth issues list, "In a debug build, the UI-thread check calls `runtime.Stack` every time something is marked for rebuild"). `AssertCurrent` runs in `MarkNeedsLayout`, `MarkNeedsBuild`, `State.Go`, `NotifyListeners` and a few more, and `goid.ID` parses the header of `runtime.Stack`, which walks the stack: measured here at 5 µs on a shallow stack and 33 µs at 200 frames. At startup plus two Markdown previews the check took 63 ms of about 150 ms of UI-thread work, and the first frame takes 100 to 114 ms in a debug build against 10 to 20 ms in a release build, so Emetos's display tests need budgets 5 to 10 times looser than the targets. `StateOf.SetState` and `BuildOwner.reportFromAnyGoroutine` call `IsCurrent` in every build, so release builds pay it on each `SetState` too. The owner chose (2026-10-28) a small function in Go assembly that returns the running goroutine's `g` pointer, which a live goroutine keeps for its whole life and no other live goroutine shares: measured at 1 ns.
**Read:** SPEC §13 (the UI thread, `SetState`, `Post`), §6.3 (the rules for assembly and build tags), §25.2 (the COM thunks, the other assembly); `internal/goid`, `foundation/ui_thread.go`, every caller of `IsCurrent` and `AssertCurrent`.
**Port from:** none (Dart has no goroutines).
**Files:** `internal/goid` (`getg_amd64.s`, `getg_arm64.s`, a Go file with the declaration for those architectures, one with the `runtime.Stack` fallback for the others), `foundation/ui_thread.go`, their tests, SPEC §6.3 and §13; CLAUDE.md gets one line from the manager.
**Tasks:**
1. `internal/goid` gets a token of the calling goroutine: on amd64 (`MOVQ (TLS), AX`) and arm64 (`MOVD g, R0`) the `g` pointer as a `uintptr`, from a `NOSPLIT` function with no frame; on every other architecture (wasm, and any other) the number from `runtime.Stack`, as now. The parse of `runtime.Stack` stays and is tested on every architecture. `go vet` (asmdecl) is clean on amd64 and arm64, also for `GOOS=windows` and `GOOS=android`.
2. `UIThread` stores the token of the UI goroutine (set by `NewUIThread` and `Adopt`) and compares it in `IsCurrent`. The goroutine numbers in the `WrongThread` error's metadata are read only on that path (from `runtime.Stack`, after the check failed); `NewUIThread` and `Adopt` may also keep the UI goroutine's number for it.
3. A token can be reused once its goroutine has ended (the runtime reuses `g`s). Say in the doc comment that `Adopt` must be called again by a new UI goroutine (as the test driver already does), and check that no caller compares against a goroutine that has ended.
4. SPEC §13: how the check finds the goroutine and what it costs. SPEC §6.3 (and §25.2 where it says assembly is only for the COM thunks): the second use of assembly, `internal/goid`. Give the manager the CLAUDE.md line.
**Tests (table-driven):**
- the same goroutine gets the same token at any stack depth, and two live goroutines get different ones (many at once);
- `IsCurrent` on the UI goroutine and on others, after `Adopt` on a new goroutine;
- `AssertCurrent` from another goroutine still panics with `WrongThread` and its metadata has the two goroutine numbers (route test);
- the fallback parse of `runtime.Stack` headers (table of headers);
- benchmarks of `IsCurrent` at depths 5 and 200, before and after (in the report);
- the Wine run of `scripts/test-windows.sh` covers amd64 Windows; the arm64 builds and vets (no arm64 machine runs it).
**Proof:** none.
**Manual checks:** none.

### 29.25 Release 1.9.3 (Emetos)
**Goal:** 1.9.3 is released with steps 29.23 and 29.24.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.3 sentence: early and late key handlers that run also when nothing has the focus, and a UI-thread check that no longer walks the stack), and a "Scope of 1.9.3" paragraph next to the one of 1.9.2.
2. `README.md`: "What is new in 1.9.3".
3. The standard checks of rule 8, and `go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow`.
4. Merge, tag `step-29.25` and `v1.9.3`, and publish: `git push --follow-tags origin main`, which takes steps 29.23 to 29.25 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

### 29.26 A UI-thread token that is never reused (Emetos, 1.9.4)
**Goal:** `foundation.UIThread.IsCurrent` stays about a nanosecond and is exact again: a goroutine that is not the UI thread never passes it, also after the goroutine that adopted the UI thread has ended.
**Why:** Emetos found it (2026-10-28, "Glutter 1.9.3 regression"): `TestTheInputBoxesOfAViewNeverTouchTheClipboardOfTheHost` fails in about 19 of 20 runs on 1.9.3 and passes on 1.9.2; with 1.9.2's `UIThread` and `internal/goid` it passes. Step 29.24's token is the address of the goroutine's `g`, and the runtime gives the `g` of a goroutine that ended to the next new one. A probe here confirmed it: after a goroutine adopted the UI thread and ended, one of eight new goroutines passed `IsCurrent` in every one of 200 rounds. A test driver that runs on a goroutine that ends (a `t.Run` subtest, a helper goroutine) leaves the UI thread's token free, and a background goroutine that gets it runs `SetState`'s function at once on itself instead of posting it. 1.9.2's goroutine numbers are never reused, so it never did that.
**Read:** SPEC §13 ("How the UI thread is recognized"), §6.3 rule 13; `internal/goid` (all of it), `foundation/ui_thread.go`, `gluttertest/tester.go` (`adopt`), `offscreen/view.go` (the view's binding shares the parent's `UIThread`).
**Port from:** none.
**Files:** `internal/goid` (the assembly, the calibration, the fallback), `foundation/ui_thread.go`, their tests, SPEC §6.3 and §13; maybe `gluttertest` tests.
**Tasks:**
1. `goid.Token` returns the goroutine's number (`goid`), which the runtime never reuses, read from the running `g` in Go assembly at an offset found once (on amd64: `MOVQ (TLS), AX` then a load at `AX + offset`; on arm64 from `g`). The offset is not hard-coded for a Go version: on first use, a calibration reads the words of the first bytes of the `g` (a bounded window, at most 256 bytes) of the calling goroutine and of a few new goroutines, and takes the one offset whose word equals the number that `runtime.Stack` gives on every one of them. If there is not exactly one such offset, `Token` uses the `runtime.Stack` number for the life of the process (slow, but exact). The calibration is safe to run from several goroutines at once (`sync.Once` or equivalent).
2. Other architectures keep the `runtime.Stack` number, as now.
3. `UIThread`: with tokens never reused, the warnings about reuse in the doc comments and SPEC §13 go; `Adopt` stays as it is.
4. SPEC §13 and §6.3 rule 13: what the assembly reads now, the calibration and its fallback, and the regression of 1.9.3 with its cause.
**Tests (table-driven):**
- the probe: a goroutine adopts the UI thread and ends, then many new goroutines call `IsCurrent`: none passes (fails on 1.9.3); and the same through `gluttertest`: a tester driven from a `t.Run` subtest, then goroutines that call `SetState` after the subtest ended post their work instead of running it at once;
- `Token` equals `ID` on many goroutines, at any stack depth, and two live goroutines differ;
- the calibration: a fake window of words where exactly one offset matches, none matches, two match (the last two fall back);
- `IsCurrent` and the `WrongThread` route test as in 29.24; the benchmarks of `IsCurrent` at depths 5 and 200 stay in nanoseconds.
**Proof:** none.
**Manual checks:** none.

### 29.27 Release 1.9.4 (Emetos)
**Goal:** 1.9.4 is released with step 29.26.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.4 sentence: the UI-thread check of 1.9.3 could take a goroutine for the UI thread after the UI goroutine ended; its token is now the goroutine's number, never reused) and a "Scope of 1.9.4" paragraph next to the one of 1.9.3.
2. `README.md`: "What is new in 1.9.4".
3. The standard checks of rule 8, and `go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow`.
4. Merge, tag `step-29.27` and `v1.9.4`, and publish: `git push --follow-tags origin main`. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

### 29.28 A focused node that leaves the tree is told that it lost the focus (Emetos, 1.9.5)
**Goal:** the listeners of a focus node that is detached from the focus tree while it has the focus hear, once, that `HasFocus` is now false, so that an app that owns the node of a `Focus` learns that the focus went away with the widget.
**Why:** Emetos found it (fifth issues list, 2026-10-28, "A pane that has the focus and leaves the tree is not told that it lost it"). The terminal draws a filled cursor while its pane has the focus and an outline otherwise; when another tab replaces the tab of a focused pane, the pane's `Focus` is unmounted and `OnFocusChange` is never called with false, so the flag stays true (Emetos clears it itself in `paneView.unmounted`). Glutter does what Flutter does: `FocusManager.markDetached` drops the node from the dirty nodes, so it is never notified, and `focusState.Dispose` removes its listener before it detaches the node.
**Read:** SPEC §11 (focus), §11.6, §12.10, §13; `widgets/focus_manager.go` (`FocusAttachment.Detach`, `leaveTree`, `markDetached`, `ApplyFocusChangesIfNeeded`, the dirty nodes and `notify`), `widgets/focus_scope.go` (`focusState`: `InitState`, `Deactivate`, `Dispose`, `handleFocusChanged`, `hadFocus`), the order in which `BuildOwner.FinalizeTree` unmounts and disposes, and what `SetState`/`MarkNeedsBuild` do on an inactive and on a defunct state; Flutter's `FocusAttachment.detach`, `_markDetached`, `_FocusState` in `reference/flutter`.
**Port from:** `widgets/focus_manager.dart`, `widgets/focus_scope.dart` (the notification on detach is Glutter's).
**Files:** `widgets/focus_manager.go`, `widgets/focus_scope.go`, their tests, SPEC §11 and §12.10.
**Tasks:**
1. A node detached while it has the focus (`HasFocus`: the primary focus or one of its ancestors) is notified at the next focus update, with `HasFocus` false: the manager records it (and its ancestors, which may leave after it) instead of forgetting it, and the update notifies each that is out of the tree, not disposed and without the focus, once. Its listeners that are still there (a node that the app owns and keeps) hear it.
2. `Focus` does not call `OnFocusChange(false)` when it leaves the tree. A first version did, from `Dispose` while the tree was finalized: `InkWell`, `FocusableActionDetector` and `FormField` then failed (a lookup of an inherited widget from an unmounting context panics), and so would an app's callback that reads `Theme.of`. The doc comments of `FocusNode` and `FocusOpts.OnFocusChange` say how to hear it: give the `Focus` a node you own and listen to it.
3. `// Deviation:` comments and a §12.10 row (Flutter does not notify a detached node), and §11.7.
**Tests (table-driven):**
- an app-owned `FocusNode` given to a `Focus` in a tab replaced while the node (or a descendant) has the primary focus: the node's listener hears `HasFocus` false once, at the next focus update, and not again; its `OnFocusChange` gets no false, and no error is reported;
- a listener that calls `SetState` on a state that stays works;
- `FocusAttachment.Detach` of a focused node; a node disposed between the detach and the update is not notified; a node without the focus is not notified; a `Focus` moved with a `GlobalKey` keeps the focus and nobody is notified;
- the existing focus tests pass.
**Proof:** none.
**Manual checks:** none.

### 29.29 Glyphs rasterized into an image, and the metrics of a font (Emetos, 1.9.5)
**Goal:** an app can get the pixels of glyphs (the coverage, as Glutter's text draws them) in one image with each glyph's place and metrics, and the metrics of a font at a size, without laying out and drawing a paragraph for each glyph.
**Why:** Emetos found it (fifth issues list, "There is no way to rasterize one glyph into an image"). Its terminal draws its grid with `Canvas.DrawAtlas` from a sprite sheet of glyphs (one draw tints thousands of glyphs with `BlendModeModulate`); to fill the sheet it lays out a paragraph for each new glyph, draws it in white on a recording, and reads the picture back with `Picture.ToImage` and `offscreen`'s rasterizer, and it measures the cell (the advance of the zero, the height, the baseline) from a paragraph of its own (`extensions/terminal/atlas.go`, `atlas.rasterize`). Flutter has no such call either (`dart:ui` draws text only through paragraphs).
**Read:** SPEC §9.1 (glyphs as paths, the coverage cache, subpixel positions), §9.9 (`offscreen`), §10 (the text engine, fallback fonts, hinting if any); `ui/text_style.go` (`ParagraphFactory`, `FontLoadingEngine`, `FontQueryEngine`), `ui/platform_dispatcher.go` (`ResolveFont`, the wrappers), `internal/text/layout` (shaping, the fallback, the font's metrics), `internal/gpu/textdraw`, `internal/gpu/soft` and `offscreen` (how a glyph's path becomes coverage); `Canvas.DrawAtlas`.
**Port from:** none.
**Files:** `ui` (the types and the dispatcher's wrappers), `internal/text/layout` (the engine's side), `offscreen` (the rasterizing, if it must live next to the software rasterizer), their tests, SPEC §9.9 or §10 and §12.10, `docs/GUIDE.md`.
**Tasks:**
1. Font metrics: an optional engine interface next to `FontQueryEngine` (e.g. `FontMetricsEngine`) and a `PlatformDispatcher.FontMetrics(style *TextStyle)` (or a name that fits the package) that gives, for the face that the style resolves to at its size: ascent, descent, line gap (leading), the height a paragraph of one line with that style gets, the advance of "0", and whether the face is monospaced if the font says so. The numbers equal what a one-line paragraph of that style measures (test that).
2. Glyph rasterizing: a call that takes a text style, a device pixel ratio and a list of grapheme clusters (strings), shapes each cluster with the same engine and fallback as a paragraph, and returns one image (`*ui.Image`, an alpha coverage in white, so `BlendModeModulate`/`DrawAtlas` tints it) and, for each cluster, its rectangle in the image, its offset from the pen position on the baseline, and its advance. The pixels are those Glutter's text draws for that cluster at a pixel-aligned origin (same paths, same coverage; the `soft` renderer's coverage is the reference). A cluster with no glyph (a space) gets an empty rectangle and its advance. Put it where the layering allows (`ui` cannot import `internal/gpu`; `offscreen` has the software rasterizer): decide, and say why in the SPEC.
3. Neither call needs a paragraph or a picture per glyph, and neither keeps state that grows: the image is the caller's. A benchmark of rasterizing 256 clusters against Emetos's way (a paragraph and a `Picture.ToImage` each) shows the gain.
4. `docs/GUIDE.md`: a short example of a glyph sheet drawn with `DrawAtlas`, and its docs test.
**Tests (table-driven):**
- the metrics of the bundled fonts at two sizes equal a one-line paragraph's;
- each rasterized cluster (ASCII, an accented letter, a CJK character from a fallback font, an emoji, a space) matches, pixel for pixel, the same cluster drawn by a paragraph with `soft` at a pixel-aligned origin;
- the rectangles do not overlap and lie inside the image; an empty list and a bad ratio are errors with their own tags (route tests);
- the benchmark.
**Proof:** none.
**Manual checks:** none.

### 29.30 Release 1.9.5 (Emetos)
**Goal:** 1.9.5 is released with steps 29.28 and 29.29.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.5 sentence: a focused widget that leaves the tree is told it lost the focus; glyphs rasterized into an image and the metrics of a font without a paragraph) and a "Scope of 1.9.5" paragraph next to the one of 1.9.4.
2. `README.md`: "What is new in 1.9.5".
3. The standard checks of rule 8, and `go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow`.
4. Merge, tag `step-29.30` and `v1.9.5`, and publish: `git push --follow-tags origin main`. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

### 29.31 A button's text style merges with the label style (Emetos, 1.9.6)
**Goal:** a `ButtonStyle.TextStyle` that gives a size or a weight (from `FilledButtonStyleFrom`, `OutlinedButtonStyleFrom`, `TextButtonStyleFrom`, on the button or on its theme) changes only that: the label keeps the font family and the rest of the default label style, and the foreground color.
**Why:** Emetos found it (2026-10-30, "ButtonStyle.TextStyle hides the label"): a button whose style has a `TextStyle` draws its background and shape but no label, also with a `ForegroundColor`; without the `TextStyle` the label is drawn. Emetos sets `TextTheme.LabelLarge` to the larger size instead. As in Flutter, `ButtonStyleButton` takes the first text style of the widget, the theme and the defaults, so a style with only a size replaces `LabelLarge` and the label has no family. The engine then looks for the generic `sans-serif`; where that finds no font (the bundled fonts alone: `gluttertest`, an off-screen engine) the label is 0 wide and nothing is drawn. With the system fonts the label is drawn, but in the system's sans-serif rather than the theme's font.
**Read:** SPEC §12.10; `material/button_style_button.go` (`buttonStyleNil`, the build), `material/button_style.go`, `material/button_style_from.go`, `painting/text_style.go` (`Merge`, `Inherit`), `internal/text/layout/engine.go` (`defaultFamily`).
**Port from:** `material/button_style_button.dart` (the merge is Glutter's).
**Files:** `material/button_style_button.go`, `material/button_style.go`, `material/button_style_from.go` (doc comments), `material/button_test.go`, SPEC §12.10; the lint fixes in `internal/platform/android/back_test.go` and `internal/platform/linux/wayland/{keyboard,settings,window}_test.go`; `internal/platform/windows/win32/kernel32_windows_test.go`.
**Tasks:**
1. The label's text style is the text style of the defaults, merged with the one of the theme and then the one of the widget, each resolved in the states (`TextStyle.Merge`, so a style whose `Inherit` is false still replaces the others, as in Flutter). The foreground color is applied after, as before.
2. The doc comments of `ButtonStyle.TextStyle` and `ButtonStyleFromOpts.TextStyle` say so; a `// Deviation:` comment and a §12.10 row.
3. `golangci-lint` 2.15.0 (installed on 2026-10-29) reports a receive from a `chan error` that drops the value (the cleanups of four platform tests that wait for `Run`): check the error, as the other platform tests do.
4. `TestSleepAndTimeouts` (`internal/platform/windows/win32`) measures the sleep with `QueryPerformanceCounter`: under Wine Go's clock is the interrupt time of the shared user data, which Wine updates in steps, and a 20ms `Sleep` read 10 to 26ms.
**Tests (table-driven):**
- with the bundled fonts alone, the filled, outlined and text buttons with a size, a weight, or a size and a foreground color on the button, and a size or a weight on the theme (and one on each): the label has the default family, the given size and weight, the foreground color, and a width; these failed before the fix;
- a style whose `Inherit` is false replaces the label style;
- the existing button, theme and golden tests pass unchanged.
**Proof:** none.
**Manual checks:** none.

### 29.32 Release 1.9.6 (Emetos)
**Goal:** 1.9.6 is released with step 29.31.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.6 sentence: a button's text style is merged with the default label style) and a "Scope of 1.9.6" paragraph next to the one of 1.9.5.
2. `README.md`: "What is new in 1.9.6".
3. The standard checks of rule 8, and `go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow`.
4. Merge, tag `step-29.32` and `v1.9.6`, and publish: `git push --follow-tags origin main`, which takes steps 29.31 and 29.32 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

### 29.33 The frame after input is not wasted (Emetos, 1.9.7)
**Goal:** a frame that handles a key or a click does not ask for a second frame that draws nothing new.
**Why:** Emetos found it (sixth issues list, 2026-10-30, "the frame after input is wasted"). `handler.OnFrame` (`internal/engine/engine.go`) flushes the input queued since the last frame (`h.input.flush()`) before `BeginFrame`; what the input changes (`SetState`) schedules a frame, `ScheduleFrame` asks every window for one (`askFrame`, `RequestFrame`), and the frame that is running already builds and draws that change. The platform then runs a second frame in which the framework renders nothing and the last scene is drawn again. On the software renderer that halves the speed of a held key: about 31 characters a second at a repeat rate of 50. Emetos patched a copy to cancel the request made during the flush, before `BeginFrame`, and it typed exactly 51.
**Read:** SPEC §8 (frames: `RequestFrame`, `OnFrame`), §9 (presenting), §13 (the frame loop); `internal/engine/engine.go` (`queueInput`, `askFrame`, `OnFrame`, `ScheduleFrame`, the `wanted`/`pending`/`rendered` flags), `internal/platform/platform.go` (`Window.RequestFrame`), each backend's `RequestFrame` (Wayland `frameRequested`, X11, Windows, web, Android, fake), `ui/platform_dispatcher.go` (`BeginFrame`, the framework's scheduled-frame state), `scheduler` (`ScheduleFrame`, `handleBeginFrame`).
**Port from:** none (Flutter's engine dispatches input outside frames).
**Files:** `internal/engine` (and, if a request cannot be withdrawn otherwise, `internal/platform/platform.go` and the backends), their tests, SPEC §13.
**Tasks:**
1. A frame request that is made while `OnFrame` flushes the input, for the window whose frame it is, before `BeginFrame`, is dropped: the frame that runs builds and draws it. A request made during `BeginFrame` or `DrawFrame` (an animation, a `SetState` in a build or a post-frame callback), or one for another window, still gets its frame, and so does input that arrives after the flush.
2. Decide how a request is withdrawn (an engine-side flag that `askFrame` consults while flushing, so the backend is never asked, is preferred to a new platform method); bring back a change of the `platform.Window` interface before making it.
3. SPEC §13: a sentence on the input flush and the frame request.
**Tests (table-driven):** with the fake platform, a frame whose input calls `SetState` (a key, a click) runs one frame and asks for no other; a held key repeated N times at a rate gives N frames, not 2N; an animation started by the input still gets its next frame; input arriving between frames still asks for one; a frame request of another window during the flush is kept; the existing engine tests pass.
**Proof:** none.
**Manual checks:** none.

### 29.34 Key repeat at a fixed rate (Emetos, 1.9.7)
**Goal:** a held key repeats at the compositor's rate, measured from when each repeat was due, not from when the previous one was handled.
**Why:** Emetos found it (sixth issues list, "key repeat drifts"). The Wayland backend makes the repeats itself (`internal/platform/linux/wayland/keyboard.go`: `fireRepeat` schedules the next repeat one period after it ran), so every delay in handling a repeat is added to the next, and a busy frame slows the repeat down. X11, Windows, the web and Android take the system's repeats.
**Read:** SPEC §8.4 (keyboard), §13; `internal/platform/linux/wayland/keyboard.go` (`press`, `fireRepeat`, `cancelRepeat`, `after`), `platform.go` (`afterFunc`), the fake clock of the keyboard tests (`keyboard_test.go`).
**Port from:** none (Flutter's GTK embedder leaves the repeat to GTK).
**Files:** `internal/platform/linux/wayland/keyboard.go`, `keyboard_test.go`, SPEC §8.4.
**Tasks:**
1. The repeats of a key are due at `press + delay + n/rate`; each one is scheduled for its due time. When the handler is late by a full period or more, the repeats that are a full period late are skipped (never sent in a burst), and the next is scheduled at its due time.
2. A change of the rate or delay (`repeat_info`), a new key, a release, the loss of the focus and a closed window stop or restart the repeat as before.
**Tests (table-driven):** with the fake clock: on-time handling gives a repeat at each due time; a handler that takes half a period does not move the later repeats; one that takes 2.5 periods skips the missed ones and sends no burst; the existing keyboard tests pass.
**Proof:** none.
**Manual checks:** none.

### 29.35 HTML on the clipboard (Emetos, 1.9.7)
**Goal:** an app can put HTML next to the plain text on the clipboard (and read it), so that a rich editor pastes formatted text.
**Why:** Emetos found it (fifth and sixth issues lists, "The clipboard carries plain text only"). Its terminal's "Copy Output as HTML" puts the markup on the clipboard as text, so a rich editor pastes the markup. `services.ClipboardData` has `Text`, `PNG` and `URIs`; Emetos asked for a map of MIME types. The decision (the manager's, following §12.10's design of one field per format): a field `HTML` (`text/html`) and a format constant `ClipboardKTextHTML`, not a generic map.
**Read:** SPEC §12.10 (the clipboard row), §25 (the Windows clipboard, step 28.6), §23 and §24 (web and Android clipboards); `services/clipboard.go`, `ui/clipboard.go`, each backend's clipboard (`internal/platform/linux/wayland/clipboard.go`, `linux/x11/clipboard.go`, `windows/clipboard*.go`, `web/clipboard.go`, `android/clipboard.go` and its Java side, `fake/fake.go`), `offscreen` and `gluttertest` clipboards.
**Port from:** none (Flutter's clipboard has text only).
**Files:** `ui/clipboard.go`, `services/clipboard.go`, the backends' clipboards, their tests, SPEC §12.10, `docs/GUIDE.md` if it shows the clipboard.
**Tasks:**
1. `ui.ClipboardContent.HTML` and `services.ClipboardData.HTML` (a UTF-8 HTML fragment; "" is none), `services.ClipboardKTextHTML = "text/html"`; `SetData` puts it with the other formats as one copy, `GetData(ClipboardKTextHTML)` reads it.
2. Every backend offers and reads it: Wayland and X11 offer `text/html` (with `INCR` on X11) next to the text; Windows registers "HTML Format" (CF_HTML, with its header of byte offsets) and reads it back to the fragment; the web writes a `ClipboardItem` with `text/html` (and reads it where the browser allows); Android uses `ClipData.newHtmlText` (if the Java embedding has to change, its `classes.dex` is rebuilt as SPEC §24 says); the fake platform, `offscreen` and `gluttertest` keep it.
3. Reading HTML from a clipboard that has none gives nil, like the other formats.
**Tests (table-driven):** the round trip of text plus HTML on each backend that has unit or fake tests (Wayland's fake compositor, X11's tests, the CF_HTML header written and parsed, including non-ASCII text and a fragment with no `<html>`); the Wine clipboard test copies text and HTML between two programs; `services` tests; the existing clipboard tests pass.
**Wine tests:** the clipboard tests of `internal/platform/windows`.
**Proof:** none.
**Manual checks:** pasting into a rich editor (LibreOffice Writer) on Linux and Windows, by the owner.

### 29.36 A text field scrolled past its end is corrected in the same layout (Emetos, 1.9.7)
**Goal:** when the text of a field gets shorter than its scroll offset, the field shows the end of the text in that frame, not for about a second later.
**Why:** Emetos found it (sixth issues list, "a text field stays scrolled out of range for about a second after its text gets shorter"; its input box works around it). `RenderEditable` gives the shorter content to its `ViewportOffset` (`ApplyContentDimensions`); the position keeps its out-of-range pixels and the idle activity goes ballistic, so the field springs back over about a second, unless the caret is brought on screen first.
**Read:** SPEC §11.5 (text editing), §12.10; `widgets/editable_text*.go` (`showCaretOnScreen`, `scheduleShowCaretOnScreen`), `rendering/editable.go` (the offset, `performLayout`), `widgets/scroll_position*.go` (`ApplyContentDimensions`, `CorrectForNewDimensions`), `widgets/scroll_physics.go` (`AdjustPositionForNewDimensions`); Flutter's `editable_text.dart` (`_scheduleShowCaretOnScreen`, `_showCaretOnScreen`), `editable.dart`, `scroll_position.dart`, `scroll_physics.dart`.
**Port from:** `widgets/editable_text.dart`, `rendering/editable.dart` (if Glutter differs from Flutter here, the difference is fixed; if Flutter does the same, the correction is a deviation).
**Files:** the files above, their tests, SPEC §12.10 if it is a deviation.
**Tasks:**
1. Reproduce: a single-line and a multi-line field scrolled to the end, the text replaced by a shorter one (by the controller, and by deleting with keys): record the pixels of the offset over the next frames, and do the same in Flutter's logic as ported (show-caret with and without animation). Report whether Glutter differs from Flutter.
2. Fix it so that the offset is in range in the frame of the change (the layout corrects it, as `CorrectForNewDimensions` allows, or the show-caret logic does what Flutter does); a field the user is dragging or flinging is not cut short.
**Tests (table-driven):** single and multi-line, shrink by the controller and by Backspace held, a field not scrolled, a field being dragged; the offset is in range after one pump; the existing editable, text field and scroll tests pass.
**Proof:** none.
**Manual checks:** none.

### 29.37 Release 1.9.7 (Emetos)
**Goal:** 1.9.7 is released with steps 29.33 to 29.36, after every environment's tests have run.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.7 sentence) and a "Scope of 1.9.7" paragraph next to the one of 1.9.6.
2. `README.md`: "What is new in 1.9.7".
3. The standard checks of rule 8, `apicheck` and `uintptrcheck`, and the suites of every environment (the owner asked, 2026-10-30): `go test -race -tags glutter_display` under `scripts/headless-wayland.sh` and under `scripts/headless-x11.sh`; `go test -tags glutter_browser`; `go test -p 1 -tags glutter_android`; the Wine tests (`GOOS=windows go test -tags glutter_wine -exec "$PWD/scripts/wine-exec.sh" -p 1` for the packages that run inside Wine, and the host-side `go test -tags glutter_wine -p 1` packages, the `d3d12` suite alone). A failure is fixed, or reported with its cause if it is the machine's.
4. Merge, tag `step-29.37` and `v1.9.7`, and publish: `git push --follow-tags origin main`, which takes steps 29.33 to 29.37 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

### 29.38 RunApp ends when a context ends (Emetos, 1.9.8)
**Goal:** a program can end `RunApp` from outside the widget tree, for example on SIGTERM or SIGINT, with a `context.Context`.
**Why:** Emetos found it (2026-10-31, "RunApp cannot be ended from outside the widget tree"). `RunApp` and `RunWidget` make their own `context.Background()` (`widgets/run_app.go`, `run`), so a program that catches the signals (`signal.NotifyContext`) keeps its window open: the only ways to end the run are `WidgetsBinding.ExitApplication` and `PlatformDispatcher.RequestAppExit`, which need the binding. Emetos wraps its root widget in a `QuitOnDone` that waits for the context on a goroutine and posts `ExitApplication(AppExitTypeRequired)`. Emetos asked for a `RunAppOpts.Context`; the owner chose (2026-10-31) the Go form: functions that take the context as their first parameter, as CLAUDE.md asks for anything that does I/O.
**Read:** SPEC §13 (`RunApp`, `RunAppOpts`, exit), §8.7 (exit requests), §12.10, §23.3 (the web cannot exit); `widgets/run_app.go`, `widgets/binding.go` (`ExitApplication`), `internal/engine/engine.go` (`Run`, `handler.RequestAppExit`, `release`), the platforms' `Run` (`internal/platform/linux/loop.go`, `windows/platform_windows.go`, `android/platform.go`, `web/platform_js.go`, `fake`).
**Port from:** none (Flutter's `runApp` has no context; the embedder ends the process).
**Files:** `widgets/run_app.go`, `internal/engine/engine.go` (if needed), their tests, `material` (regenerated), SPEC §13 and §12.10, `docs/GUIDE.md` if it shows how a program starts.
**Tasks:**
1. `RunAppContext(ctx, app, opts...)` and `RunWidgetContext(ctx, app, opts...)`; `RunApp` and `RunWidget` call them with `context.Background()`. The context is the parent of the one the run uses for the text engine, the binding and the engine.
2. When the context ends, the run ends as `ExitApplication(AppExitTypeRequired)` ends it: the observers are not asked, the platform loop returns, the renderer and the display are closed, and the function returns nil. A context that has already ended returns nil before connecting to the display (no window is opened).
3. The web: a page cannot close itself (§23.3); what a cancelled context does there is checked and written in SPEC §13.
4. SPEC §13 (the two functions, the exit) and a §12.10 row (Flutter has no context).
**Tests (table-driven):** with the engine's fake connection: a context cancelled from another goroutine while the loop runs ends `Run` with nil, the window and the renderer are closed; a context ended before the call opens no window; the existing exit paths are unchanged. In `widgets`: the context reaches the engine. Display (`glutter_display`, under `scripts/headless-wayland.sh` and `scripts/headless-x11.sh`) and Wine (inside, `glutter_wine`): a real window ends when the context is cancelled after the first frame.
**Proof:** none.
**Manual checks:** none.

### 29.39 Release 1.9.8 (Emetos)
**Goal:** 1.9.8 is released with step 29.38.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.8 sentence) and a "Scope of 1.9.8" paragraph next to the one of 1.9.7.
2. `README.md`: "What is new in 1.9.8".
3. The standard checks of rule 8, `apicheck` and `uintptrcheck`, and the display and Wine tests of `internal/engine`.
4. Merge, tag `step-29.39` and `v1.9.8`, and publish: `git push --follow-tags origin main`, which takes steps 29.38 and 29.39 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

### 29.40 A varied extent list finds its rows without adding up every row (Emetos, 1.9.9)
**Goal:** `SliverVariedExtentList` and `TreeSliver` find the offset of a row in constant time and the row at an offset with a binary search, and report their exact scroll extent, so that a list of 100,000 rows of different heights jumps to its end in one cheap frame and lands on the last row.
**Why:** Emetos found it (2026-10-31, "SliverVariedExtentList is linear in the number of rows", in its step 24.4). `RenderSliverFixedExtentBoxAdaptor` (`rendering/sliver_fixed_extent_list.go`) adds up the builder's extents from row 0 in `IndexToLayoutOffset` (once for each child laid out), `GetMinChildIndexForScrollOffset`, `GetMaxChildIndexForScrollOffset` and `ComputeMaxScrollOffset`, and `RenderTreeSliver` (`rendering/sliver_tree.go`) does the same in its overrides: a frame that jumps to the end of 100,000 rows takes 40 to 60 ms. The scroll extent is the child manager's estimate until the last row is laid out, so a jump to the end stops short of it. Flutter does the same (`sliver_fixed_extent_list.dart`, `sliver_tree.dart`). Emetos works around it with its own sliver (`FixedExtentLayoutOverrides` answered from its model's row tops). The owner chose (2026-10-31) a cache in the render objects, with no new API, over an API through which the owner gives the row tops.
**Read:** SPEC §11.4 (lists), §12.10; `rendering/sliver_fixed_extent_list.go`, `rendering/sliver_tree.go`, `rendering/sliver_multi_box_adaptor.go` (the layout that calls them), `widgets/sliver.go` (`SliverVariedExtentList`, `EstimateMaxScrollOffset`), `widgets/sliver_tree.go`; Flutter's `rendering/sliver_fixed_extent_list.dart` (`performLayout`, the estimate), `rendering/sliver_tree.dart`.
**Port from:** none (a deviation from the files above).
**Files:** `rendering/sliver_fixed_extent_list.go`, `rendering/sliver_tree.go`, their tests, SPEC §11.4 and §12.10, the doc comments of `ItemExtentBuilder`, `SliverVariedExtentList` and `TreeSliver`.
**Tasks:**
1. The varied extent list keeps the running sums of the extents, filled lazily up to the highest row a layout asks for (the whole list when the extent is needed). It drops them when the builder is set (each rebuild of the widget), when the layout dimensions change, and when the child count changes. `IndexToLayoutOffset` reads them; the index at a scroll offset is a binary search; `ComputeMaxScrollOffset` is their total. A builder that gives no extent (none) ends the list there, as now.
2. The scroll extent is exact: when the child count is known and the builder gives every extent, the sliver reports the total instead of the child manager's estimate, so a jump to the end lands on the last row.
3. `TreeSliver`: the same sums, with the space of the running animations added (they are few: their offsets are kept per animating row), so its lookups are not linear in the rows either.
4. The rule, in the doc comments and SPEC §12.10 (a deviation: Flutter adds up the extents each time and estimates the scroll extent): the builder gives the same extents until the widget is rebuilt (or the layout dimensions or the child count change).
**Tests (table-driven):** the offsets, the rows at offsets (on a boundary, inside a row, past the end, with rows of 0 extent) and the scroll extent equal those of the old adding up for lists of fixed, alternating and random extents; the builder is called at most once for each row between two rebuilds (a counting builder over many frames of scrolling); a new builder, new dimensions and a new child count are taken; a builder that gives none part way; a jump to the end of 100,000 rows lands on the last row in one frame; `TreeSliver` with an expanding and a collapsing node during its animation; a benchmark of a jump to the end of 100,000 rows (before and after in the `IMPLEMENTED.md` entry); the existing sliver, list, tree and carousel tests pass.
**Proof:** none.
**Manual checks:** none.

### 29.41 Release 1.9.9 (Emetos)
**Goal:** 1.9.9 is released with step 29.40.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.9.9 sentence) and a "Scope of 1.9.9" paragraph next to the one of 1.9.8.
2. `README.md`: "What is new in 1.9.9".
3. The standard checks of rule 8, `apicheck` and `uintptrcheck`.
4. Merge, tag `step-29.41` and `v1.9.9`, and publish: `git push --follow-tags origin main`, which takes steps 29.40 and 29.41 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

---

## Tools for M30–M31

Install a missing tool only by asking the user (rule 7), with the command from this table.

**Never on the NVIDIA eGPU.** Every test, example, script, browser, emulator or GPU tool runs as `.claude/no-nvidia.sh -- <command>`; a hook refuses commands without it.

| Tool | Needed from | Check | Install (Fedora) |
|---|---|---|---|
| naga 30.0.1 (D20) | 30.1 | `naga --version` | `cargo install naga-cli@30.0.1 --locked` |
| Mesa lavapipe, and RADV for the owner's AMD GPUs | 30.1 | `ls /usr/share/vulkan/icd.d/lvp_icd.*.json /usr/share/vulkan/icd.d/radeon_icd.*.json` | `sudo dnf install mesa-vulkan-drivers` |
| The Vulkan validation layers | 30.1 | `ls /usr/share/vulkan/explicit_layer.d/VkLayer_khronos_validation.json` | `sudo dnf install vulkan-validation-layers` |
| `spirv-val` (optional: `glutter-gen gpushaders` validates the SPIR-V when it is there) | 30.3 | `spirv-val --version` | `sudo dnf install spirv-tools` |
| Wine, Xvfb, mingw-w64 (as for M28) | 30.1 | see "Tools for M28" | see "Tools for M28" |
| Chromium with WebGPU (as for M21) | 30.1 | the browser tests of `internal/gpu/webgpu` pass | see "Tools for M19–M21" |
| The Android SDK, NDK and emulator (as for M25) | 30.1 | `scripts/check-android.sh` | see "Tools for M25–M26" |
| Write access to `/dev/uinput` (the virtual pad of the gamepad tests) | 31.1 | `test -w /dev/uinput` | a udev rule from the owner, e.g. `echo 'KERNEL=="uinput", TAG+="uaccess"' \| sudo tee /etc/udev/rules.d/70-glutter-uinput.rules && sudo udevadm control --reload && sudo udevadm trigger /dev/uinput` |
| A PulseAudio server for tests (`pipewire` with `pipewire-pulse`, or `pulseaudio`) and `pactl`, `parec` | 31.5 | `pactl --version`; `pipewire --version` or `pulseaudio --version` | `sudo dnf install pipewire-pulseaudio pulseaudio-utils` |
| Real pads (Xbox, DualSense, Switch Pro, one generic), a Windows PC with a GPU, an Android phone | 31.1 (manual checks) | none | none: the owner's |

---

## M30: 3D and the GPU (1.10)

The owner asked on 2026-11-05 for Glutter to let an app write 3D applications, CAD first and games too, with no game engine inside and no cgo. They chose:
- Glutter's own API, with no game engine inside Glutter;
- not to use `flutter_scene` as a reference;
- `float64` on the CPU, so the 3D view suits CAD;
- SDL 3 (zlib) as a reference, with its license in the NOTICE and no SDL names in the code (D32);
- the loaders STL, OBJ, glTF, PLY and 3MF (glTF, PLY and 3MF in M31).
- two releases: 1.10 with M30, 1.11 with M31;
- the performance targets of SPEC §27.10 and §28.6, no 3D under `gles` and `soft`, the pads as keys by default, and PulseAudio then ALSA on Linux.

SPEC §27 and D29–D31 are the design. The new pieces run on the explicit renderer only (`vulkan`, `d3d12`, `webgpu`); `gles` and `soft` report `GPUUnavailable` (SPEC §27).

Each step that adds GPU code runs these tests:
- **Display tests** on Vulkan with lavapipe (`glutter_display`, under `scripts/headless-wayland.sh` and `scripts/headless-x11.sh`)
- **Wine tests** of `d3d12` (`glutter_wine`; the `internal/gpu/d3d12` suite alone, as CLAUDE.md says)
- **Browser tests** of `webgpu` in Chromium (`glutter_browser`)
- **Device tests** on the Android emulator (`glutter_android`)

Steps 30.1 and 30.2 change `explicit.Device`, which the 2D renderer uses, so every golden and parity test must pass unchanged.

### 30.1 The explicit device: formats, textures, depth and multisampling
**Goal:** `explicit.Device` has the formats, texture kinds, render pass attachments and pipeline state of SPEC §27.1, on `vulkan`, `d3d12`, `webgpu` and `fakedevice`, and the 2D renderer draws exactly as before.
**Read:** SPEC §27 (intro), §27.1, §9.3 (all, with the "Decided" paragraphs), §9.4, §9.5, §9.8, D19, D25, D29, §20 (the SDL row), §28.1.
**Port from:** none (SDL 3's `SDL_gpu.h` and the WebGPU specification are read for the shape of the descriptors only).
**Files:** `internal/gpu/explicit/device.go`, `limits.go`, `fakedevice/`, `internal/gpu/vulkan/`, `internal/gpu/d3d12/`, `internal/gpu/webgpu/`, their tests; `scripts/fetch-reference.sh`, `reference/VERSION`; SPEC §9.3 ("Decided in step 30.1").
**Tasks:**
1. Fetch SDL 3's latest 3.x release into `reference/sdl` (a sparse checkout of `include/`, `src/gpu`, `src/joystick`, `src/audio`, `src/sensor` and `test/`), and pin it in the script and in `VERSION`. Check that `third_party/sdl/LICENSE` is the `LICENSE.txt` of that release, and update its copyright line if it differs.
2. Add the formats `RGBA16Float`, `RGBA32Float`, `R32Float`, `R32Uint`, `RG32Uint`, `Depth32Float` and `Depth24PlusStencil8`, with their bytes per pixel, the usages each allows, and the features they need (`float32-filterable` and the like).
3. Textures:
   - kinds 2D, 2D array, cube and 3D;
   - mip levels and views of one level or one layer;
   - a sample count of 1 or 4;
   - storage textures.
4. Render passes:
   - up to 4 color attachments and one depth-stencil attachment;
   - load and store operations and clear values for each;
   - resolve targets.

   `BeginPass` keeps its current form for the 2D renderer and calls the general form.
5. Pipeline state:
   - topologies, cull mode and front face;
   - depth test, depth write and depth bias, and stencil;
   - blend and color write mask per attachment;
   - the vertex formats an app needs (`float32x1` to `x4`, `uint32`, `unorm8x4`, `snorm16x2` and the like).
6. Clip space: WebGPU's on every backend for the pipelines made through the new descriptors (Vulkan: a negative viewport height). The 2D renderer's pipelines keep what they do now, and a parity test shows that nothing moved.
7. The limits checks of §9.3 for each new descriptor (panic in debug builds with `GPULimitExceeded`), and `fakedevice` records the new state.
**Tests:**
- table-driven tests of the descriptor checks on `fakedevice`: every format with every usage, every kind with mip levels and layers, sample counts, attachments over the limit, and a resolve target of the wrong size;
- a route test for each new tag;
- the existing goldens and parity tests unchanged.

**Display tests (`vulkan` on lavapipe, validation on):**
- each new format is written, rendered to where it can be, and read back exactly;
- a depth test with three overlapping triangles, with depth write on and off, and reversed-Z with `GreaterEqual`;
- 4× multisampling resolved, its edge pixels compared with a tolerance;
- each face of a cube map and each layer of an array is drawn and read;
- a 3D texture is sampled;
- a pass with 4 color attachments;
- the clip space: a triangle at y > 0 lands in the top half.

**Wine tests (`d3d12`) and browser tests (`webgpu`):** the same scenes, compared with the Vulkan readbacks within `gputest.Tolerance`.
**Device tests:** the same scenes on the emulator's Vulkan.
**Proof:** none.
**Manual checks:** the same scenes on the owner's AMD GPU through RADV (`GLUTTER_VULKAN_DEVICE` naming it).

### 30.2 The explicit device: storage, compute, indirect draws, copies and readback
**Goal:** the rest of SPEC §27.1:
- storage buffers and storage textures;
- compute pipelines and dispatches (direct and indirect), and indirect draws;
- the four copies, `ReadBuffer` and timestamp queries;
- several encoders in a frame, and the rule for the first instance and the first vertex.
**Read:** SPEC §27.1, §9.3, §9.8 ("Binding model", "Shaders", the instance index paragraph), §9.5.
**Port from:** none.
**Files:** as in 30.1, and `internal/gpu/explicit/shader.go` (the binding kinds and compute entry points that a generated shader may have; the 2D renderer's generator keeps refusing them for its own shaders).
**Tasks:**
1. Buffers: storage (read-only, read-write), indirect, copy source and destination, and map-read. `ReadBuffer` with `done` after the GPU finished, never inside the frame that asked.
2. Compute pipelines from a shader's compute entry point; `BeginComputePass`, `Dispatch` and `DispatchIndirect`; the bind groups of compute; on Direct3D 12, a compute root signature built from the bindings, with UAVs for storage.
3. `DrawIndirect` and `DrawIndexedIndirect`: Vulkan's `vkCmdDrawIndirect`, Direct3D 12's `ExecuteIndirect` with command signatures made once, WebGPU's.
4. The copies between buffers and textures, with `Limits.AlignedRowPitch`.
5. Timestamp queries where the device has them (`Features.TimestampQuery`), resolved into a buffer.
6. Several encoders in a frame, submitted in order on the one queue, and a callback when the submitted work is done. The 2D renderer's frame stays one encoder, submitted last.
7. The rule of §27.1 for `instance_index` and `vertex_index` in debug builds (`GPUFirstInstanceRead`), with the reflection of a shader saying whether an entry point reads them.
**Tests:**
- unit tests on `fakedevice`: the bind group kinds, a storage buffer bound as a uniform, an indirect buffer without the usage, a dispatch over the limit, `GPUFirstInstanceRead`;
- route tests.

**Display, Wine, browser and device tests:**
- a compute shader that squares 1,000,000 numbers, read back exactly;
- a compute pass writes a storage texture that a render pass samples;
- `DrawIndirect` and `DrawIndexedIndirect` with arguments written by a compute pass;
- each copy, with pitches that are not aligned in the source;
- two encoders in a frame, in order;
- a timestamp pair where the feature exists, skipped where it does not;
- 1,000 frames of readback do not grow memory.
**Proof:** none.
**Manual checks:** the same on the owner's AMD GPU.

### 30.3 The app's shaders: `glutter-gen gpushaders`
**Goal:** an app's WGSL files become a generated Go file of `*gpu.Shader` values with WGSL, SPIR-V, HLSL and the reflection (SPEC §27.3, D31).
**Read:** SPEC §27.3, §9.3 ("Decided in step 19.3", the shader generator), §9.8 ("Shaders"), D20, D31.
**Port from:** none.
**Files:**
- `cmd/glutter-gen/gpushaders*.go` and its tests, and `cmd/glutter-gen/testdata/gpushaders/` (small shaders and their expected output);
- the `gpu.Shader` type: `gpu/shader.go` (the rest of `gpu` comes in 30.4);
- `docs/GUIDE.md` (a section on shaders).
**Tasks:**
1. `glutter-gen gpushaders [-check] <dir>`:
   - every `<dir>/*.wgsl` is compiled with naga to SPIR-V (one module per file) and to HLSL for shader model 5.1, with the registers of §27.3;
   - it writes `<name>.spv` and `<dir>/shaders_gen.go` (`// Code generated ... DO NOT EDIT.`, naga's version in the header, the package name of the directory).
2. The reflection, read from naga's output (its `--validate` IR dump or the generated text, whichever the 2D renderer's generator already reads):
   - entry points and their stages;
   - bindings with their kind and the size of their structs;
   - vertex inputs with location and format;
   - workgroup sizes;
   - whether `instance_index` or `vertex_index` is read.
3. Checks:
   - an unsupported binding is `GPUShadersBindingUnsupported`;
   - a naga failure is `GPUShadersCompileFailed`, with its messages;
   - naga missing is `GPUShadersNagaMissing`, with the install command;
   - `spirv-val` runs on each module when installed;
   - the HLSL is compiled with `D3DCompile` under Wine when `scripts/wine-exec.sh` works.
4. `-check` compares a fresh generation with the files in the directory and fails on a difference (for an app's tests and CI).
**Tests:**
- table-driven tests over the testdata shaders: every binding kind, a vertex shader with several input formats, a compute shader with a workgroup size, a shader that reads `instance_index`, an unsupported binding;
- the generated Go compiles (`go vet` on it);
- `-check` passes on fresh output and fails after an edit;
- route tests;
- the tests skip when naga is not installed, naming the command.
**Proof:** none.
**Manual checks:** none.

### 30.4 The `gpu` package
**Goal:** the public `gpu` API of SPEC §27.2 over `explicit.Device`, reached through the binding, with the rules on threads, lifetime, device loss and errors.
**Read:** SPEC §27.2, §27.11, §13, §14, §15 ("Memory over time"), §12 (the conventions: `NewX`, options structs, `foundation.Opt`), §9.4 and §9.5 (device loss), §6.3.
**Port from:** none.
**Files:**
- `gpu/` (`doc.go`, `device.go`, `buffer.go`, `texture.go`, `sampler.go`, `shader.go`, `pipeline.go`, `bindgroup.go`, `encoder.go`, `queue.go`, `query.go`, `errors.go`) and its tests;
- `internal/engine` (the device of the chosen renderer, given to the binding; `GPUUnavailable` under `gles` and `soft`);
- `widgets` (the binding gives its GPU device to `gpu` through an interface, with no import of `internal` in public code: the engine registers it as a service);
- `gluttertest` (`Tester.GPUDevice`, a recording device on `fakedevice`);
- `material` (regenerated if `widgets` changed);
- SPEC §27.2 ("Decided in step 30.4"), §6.2.
**Tasks:**
1. `DeviceOf` and `DeviceOfBinding`; `Limits` and `Features`.
2. Every type and method of the sketch in §27.2, mapped onto `explicit.Device`, with WebGPU's names in Go form. Every exported identifier has a doc comment that ends `// Flutter: no counterpart`.
3. The UI-thread check (`GPUWrongThread`, debug builds only), with the goroutine check of §13.
4. `Release` on every resource. A resource used by submitted work is freed when the work is done. Debug builds log each resource still alive when the binding ends (`GPUResourceLeaked`, a warning, with what made it), and a counter for the memory tests.
5. Device loss:
   - the `OnLost` functions are called once;
   - every call on the old device does nothing or returns `GPUDeviceLost`;
   - `DeviceOf` gives the new device after the renderer has made it.
6. Descriptor errors with the field in their metadata (`GPUInvalidDescriptor`, `GPULimitExceeded`). The encoding checks panic in debug builds and are skipped in release builds.
7. The recording device of `gluttertest`, which keeps what was encoded for a test to check.
8. `apicheck`: the new package follows §12, and accepted exceptions go into `apicheck.allow` with a reason and a row in SPEC §12.10.
**Tests:**
- unit tests on `fakedevice`: every constructor with valid and invalid descriptors (a table), and every encoding misuse panics in debug builds;
- `GPUWrongThread` from another goroutine;
- release of a resource in use (freed after the work);
- a leak logged at the binding's end;
- device loss: `OnLost` called once, then `GPUDeviceLost`, then a new device;
- route tests of every tag;
- a memory test (`go test -run Leaks ./gpu`) that makes and releases resources for 1,000 frames with a flat heap and no live resources;
- `GPUUnavailable` under `soft` in `gluttertest`.

**Display, Wine, browser and device tests:** a triangle drawn through `gpu` into a texture and read back; device loss through WebGPU's `destroy` in the browser test.
**Proof:** none.
**Manual checks:** none.

### 30.5 GPU textures in the widget tree
**Goal:** Flutter's `Texture` widget, `TextureBox`, `TextureLayer` and `SceneBuilder.AddTexture`, and the registry of SPEC §27.4. The explicit renderer composites a registered texture with no copy.
**Read:** SPEC §27.4, §9.3 (the composite and the layers), §9.1 (the raster cache, damage), §12.
**Port from:** `widgets/texture.dart` (`Texture`), `rendering/texture.dart` (`TextureBox`), `rendering/layer.dart` (`TextureLayer`), `dart:ui` `SceneBuilder.addTexture` (in `reference/flutter`'s engine `lib/ui/compositing.dart`); tests: `test/widgets/texture_test.dart`, `test/rendering/layers_test.dart` (the texture cases).
**Files:**
- `ui/scene*.go`, `rendering/texture.go`, `rendering/layer*.go`, `widgets/texture.go`, `gpu/registry.go`;
- `internal/gpu` (flattening a texture layer), `internal/gpu/explicit` (the draw);
- `material` (regenerated);
- SPEC §12.10 (if anything differs).
**Tasks:**
1. Port the widget, the render box, the layer and `AddTexture`, with Flutter's names, defaults and the `freeze` and `filterQuality` behavior.
2. The registry on `gpu.Device`: `RegisterTexture`, `UnregisterTexture`, `MarkTextureFrameAvailable`. The last schedules a frame and damages the layer's rectangle.
3. The explicit renderer draws a texture layer by sampling the registered texture:
   - premultiplied;
   - `RGBA8Unorm` as sRGB-encoded values, `RGBA16Float` linear and encoded in the composite;
   - with its filter quality, clips and transforms like an image.

   The app's submitted work comes before the composite.
4. `gles` and `soft`: a texture layer draws nothing, logged once at Info level. It is never raster-cached. `Scene.ToImage` follows §27.4.
**Tests:**
- the ported Flutter tests (count them in `IMPLEMENTED.md`);
- the layer tree of a `Texture` in `gluttertest`;
- damage from `MarkTextureFrameAvailable`;
- an unregistered id draws nothing and logs once.

**Display, Wine, browser and device tests:** a texture filled by a compute pass is shown under a rotated, clipped, semi-transparent 2D layer, and the frame is compared within the tolerance across the backends; an `RGBA16Float` texture with linear values is encoded correctly (a gradient's pixels checked).
**Proof:** none.
**Manual checks:** none.

### 30.6 The GPU view, and `examples/gpu-triangle`
**Goal:** `gpu.View` (SPEC §27.5), and a public example that draws a lit, rotating cube with depth and 4× multisampling, using only `gpu`, on Linux, Windows, the web and Android.
**Read:** SPEC §27.5, §13 (frames, `Ticker`), §19, "Examples" in the Rules.
**Port from:** none.
**Files:**
- `gpu/view.go` and its tests;
- `examples/gpu-triangle/` (`main.go`, `shaders/cube.wgsl` and its generated files), and `examples/examples_test.go` (the Windows and Android builds, the Wine first-frame test);
- `docs/GUIDE.md` (a section on `gpu.View`);
- SPEC §19.
**Tasks:**
1. The view's render object:
   - its size in device pixels;
   - targets made for it (color, depth, resolve), and made again on a resize or a change of device pixel ratio, with the old ones released after the frame;
   - its texture registered and shown through a texture layer.
2. `onPaint` runs after the paint phase and before the composite, in paint order. The view submits the encoder and marks its frame available.
3. `ViewOpts`: `Continuous` (a `Ticker`), `Controller.MarkNeedsPaint`, `OnInit` and `OnDispose` (again after a device loss), `Fallback`, `SemanticsLabel`, `Format`, `DepthFormat`, `SampleCount`.
4. An idle view draws nothing (no frame is scheduled).
5. The example:
   - a cube with normals, a uniform buffer of its matrices (`vecmath` does not exist yet: the example has its own few lines of matrix math, replaced in 30.8), Blinn-Phong in WGSL;
   - `Continuous`, with a Material slider for the speed and a switch for multisampling.
**Tests:**
- widget tests with the recording device: sizes, a resize making new targets, the order of `onPaint` and the composite, `Continuous` asking for frames, an idle view asking for none, `Fallback` under `soft`, `OnInit` again after a loss;
- a memory test: 1,000 resizes with a flat heap and no live resources.

**Display, Wine, browser and device tests:** the example's first frame on each backend; `TestEveryExampleDrawsItsFirstFrameUnderWine` includes it.
**Proof:**
- `30.6-gpu-triangle-linux.png` (method B on Wayland with Vulkan on lavapipe);
- `30.6-gpu-triangle-web.png` (method D, Chromium, WebGPU);
- `30.6-gpu-triangle-windows.png` (method F);
- `30.6-gpu-triangle-android.png` (method E, Vulkan).

Each shows the lit cube with smooth edges and the slider.
**Manual checks:** on the owner's AMD GPU, the cube turns smoothly at the display's rate and a window resize has no frame with a stretched or empty view; the same on a Windows PC and a phone.

### 30.7 Pointer lock
**Goal:** SPEC §27.6 on Wayland, X11, Windows, the web and Android.
**Read:** SPEC §27.6, §8.5 (pointer input), §8.11, §23.4 (web input), §24.6 (Android input), §25.4 (Windows input), §12.10.
**Port from:** none (Flutter has no pointer lock).
**Files:**
- `widgets/pointer_lock.go` (`PointerLockOf`, `PointerLock`), `gestures` (the `Delta` of a locked pointer), `internal/platform` (the window's lock call);
- `internal/platform/linux/wayland/protocols/` (`pointer-constraints-unstable-v1.xml`, `relative-pointer-unstable-v1.xml`, `VERSIONS`), regenerated bindings, `internal/platform/linux/wayland`, `internal/platform/linux/x11`;
- `internal/platform/windows`, `internal/platform/web`, `internal/platform/android` and the Java embedding (`classes.dex` regenerated with `glutter-gen android-dex`), `internal/platform/fake`;
- `material` (regenerated), SPEC §12.10.
**Tasks:**
1. The API and the fake platform:
   - `Lock`, `Unlock`, `Locked`, listeners when the lock ends;
   - pointer events with `Delta` and a fixed `Position` while locked, and the cursor hidden;
   - `PointerLockUnavailable`, `PointerLockDenied`.
2. Each backend as in the table of §27.6:
   - the lock ends on focus loss;
   - the lock comes back only when the app asks again;
   - Wayland without the protocol returns `PointerLockUnavailable`.
3. A §12.10 row (Flutter has none).
**Tests:**
- widget tests with the fake platform: lock, motion with `Delta`, unlock, focus loss ending the lock, the listener told;
- route tests.

**Display tests:** under the headless sway session, which has the two protocols, a locked pointer gets relative motion from injected events and keeps its position; X11 under Xvfb with `XTest` motion.
**Wine tests:** `WM_INPUT` motion from `SendInput` reaches the app as `Delta`, and `ClipCursor` is set and released.
**Browser tests:** `requestPointerLock` after a synthetic gesture (Chromium with the flag that allows it in tests) and `movementX`.
**Device tests:** `requestPointerCapture` on the emulator with a mouse injected through `adb shell input mouse`.
**Proof:** none.
**Manual checks:** mouse look in `examples/gpu-triangle` (a debug key turns lock on) on GNOME, KDE and X11, on a Windows PC, in Chrome and Firefox, and with a mouse on an Android phone; the lock ends with Alt+Tab and Escape (web).

### 30.8 `vecmath`, the camera and the navigation
**Goal:** the package `vecmath` (SPEC §27.7), and `viewport3d`'s camera and navigation (SPEC §27.8, "The camera").
**Read:** SPEC §27.7, §27.8, D30, §5 and §11 of the gesture arena (§12, `gestures`).
**Port from:** none.
**Files:**
- `vecmath/` and its tests;
- `viewport3d/` (`doc.go`, `camera.go`, `navigation.go`, `recognizers.go`) and their tests;
- `examples/gpu-triangle` (its matrix math replaced by `vecmath`).
**Tasks:**
1. `vecmath`: every type and operation of §27.7, as values with no allocation, with the conversions to `float32` and `ui.Matrix4`.
2. The camera:
   - perspective (reversed-Z, infinite far plane, the near plane from bounds) and orthographic;
   - `float64` view and projection;
   - the camera-relative matrices of D30 (a method that gives an item's `float32` model-view);
   - `Ray`, `Project`, `FitTo`, the standard views;
   - animated moves with an `AnimationController`.
3. The navigation as gesture recognizers in the arena, with the defaults and `NavigationOpts` of §27.8, keyboard actions through `Shortcuts` and `Actions`, and `LockPointer`.
**Tests:**
- `vecmath` tables of known values (matrices against hand-computed results) and property tests (inverse, rotation, `LookAt`, projections mapping their frustum corners onto clip space's), with no allocation;
- precision: a point 50 km from the origin and one 0.1 mm from it, seen from 1 m, project to positions that differ by the right number of pixels, which `float32` math alone would not give;
- navigation with `gluttertest`: drags, the wheel toward the pointer, pinch and twist, a double click to fit, each binding of `NavigationOpts`, the arena with another recognizer above the view.
**Proof:** none.
**Manual checks:** none.

### 30.9 The 3D view: meshes, materials, lines, points and edges
**Goal:** `viewport3d.NewView` draws a `Scene` (SPEC §27.8): meshes with instancing, the unlit, Blinn-Phong, line and point materials, transparency sorting, and the display modes with feature edges.
**Read:** SPEC §27.8, §27.10, D30.
**Port from:** none.
**Files:** `viewport3d/` (`scene.go`, `mesh.go`, `material.go`, `view.go`, `edges.go`, `draw.go`, `shaders/` and their generated files) and their tests; `viewport3d/testdata/goldens/`.
**Tasks:**
1. `Scene` and its items:
   - a change marks the view;
   - batching by pipeline and material;
   - instancing of items that share a mesh and a material;
   - transparent items sorted back to front.
2. Meshes:
   - upload once;
   - positions relative to a `float64` origin;
   - `uint16` and `uint32` indices;
   - bounds;
   - `Release`.
3. The materials of §27.8:
   - the lines expanded into quads in the vertex shader, with width in logical pixels, anti-aliasing and stipple;
   - points round or square.
4. `FeatureEdges(mesh, angle)` on the CPU. The display modes are shaded, shaded with edges, wireframe and hidden line.
5. A steady frame allocates nothing (an allocation test).
**Tests:**
- unit tests of the batching and sorting, the edges of a cube and of a cylinder at several angles, the camera-relative matrices of items far from the origin;
- an allocation test of a steady frame.

**Display tests:** goldens on lavapipe, each looked at:
- every material, display mode and line style;
- 10,000 instances;
- a transparent item in front of and behind an opaque one;
- a part 50 km from the origin drawn without jitter (two frames 1 mm apart).

**Wine, browser and device tests:** the same scenes, compared with the goldens within the tolerance.
**Proof:** `30.9-viewport3d-modes.png` (method B, Vulkan on lavapipe): the four display modes of one part side by side.
**Manual checks:** none.

### 30.10 Section planes, picking and selection
**Goal:** SPEC §27.8 "Section planes", "Picking" and the selection highlight.
**Read:** SPEC §27.8, §27.10.
**Port from:** none.
**Files:** `viewport3d/` (`section.go`, `pick.go`, `select.go`, their shaders) and their tests.
**Tasks:**
1. Up to 6 section planes in `float64` world coordinates, made camera-relative in each frame:
   - clipped in the shaders;
   - a cap drawn with the stencil for closed meshes;
   - the outline of the cut.
2. `Pick(at, done)`:
   - an `RG32Uint` ID target and a depth target of a small rectangle, drawn only on request;
   - read back;
   - `PickResult` with the world point in `float64` from the depth and the inverse matrices, and the normal.

   `PickRect` for box selection.
3. The highlight color and the outline of selected items.
**Tests:**
- unit tests of the world point (a known depth and camera give the known point, far from the origin too);
- the cap's stencil rule on a cube and a torus.

**Display tests:**
- a pick of each face of a cube and of a line within its width, and a box selection;
- a pick result arrives in the next frame;
- goldens of a section with its cap and outline, and of a selected item.

**Wine, browser and device tests:** the picks and the section goldens.
**Proof:** `30.10-section-pick.png` (method B): a part cut by a plane with its cap, one face selected.
**Manual checks:** none.

### 30.11 Overlays: grid, axes, view cube and anchored widgets
**Goal:** SPEC §27.8 "Overlays".
**Read:** SPEC §27.8, §12 (multi-child render objects), `widgets` `Stack`.
**Port from:** none.
**Files:** `viewport3d/` (`grid.go`, `axes.go`, `viewcube.go`, `anchored.go`, their shaders) and their tests.
**Tasks:**
1. The infinite grid with minor and major lines that fade with distance, on any plane.
2. The axes at a corner.
3. The view cube widget: faces, edges and corners go to the standard views with an animation, and it turns with the camera.
4. `Anchored(point, child)`:
   - the view is a multi-child render object whose overlay children are laid out at projected points each frame;
   - they are hidden behind the camera, and when covered with the depth option (one readback a frame, only when such a child exists).

   `View.Project` is for `CustomPainter`s.
5. Semantics: the anchored children are in the semantics tree; the view cube has labels.
**Tests:**
- widget tests of `Anchored` (positions after a camera move, hidden behind the camera, the order of hit testing with the navigation);
- the view cube's targets.

**Display tests:** goldens of the grid at several angles and of the view cube.
**Proof:** none.
**Manual checks:** none.

### 30.12 Model data, and the STL and OBJ loaders
**Goal:** `model.Model`, `stl` and `obj` (SPEC §27.9), and `viewport3d.Upload`.
**Read:** SPEC §27.9, §27.10, §27.11, §14.4, CLAUDE.md ("Pass `context.Context` as the first parameter").
**Port from:** none (the STL and OBJ formats: Wavefront's OBJ and MTL descriptions).
**Files:** `model/`, `model/stl/`, `model/obj/` and their tests and `testdata/` (small files and fuzz seeds), `viewport3d/upload.go`.
**Tasks:**
1. `model.Model` and its parts, as plain Go.
2. STL as §27.9 says.
3. OBJ as §27.9 says, with the MTL subset (`Kd`, `Ks`, `Ns`, `d`, `map_Kd`) mapped to the material.
4. `ctx` is checked while reading, with errors and their metadata (line or byte offset).
5. `viewport3d.Upload`.
6. Benchmarks of 1,000,000 triangles, made by the test.
**Tests:**
- tables of small files: binary and ASCII STL, a binary file whose header begins with `solid`, colors, welding;
- OBJ with negative indices, concave polygons, groups, materials, a missing material file, lines and points, `float64` positions;
- errors with their routes;
- a cancelled context;
- fuzz tests (run for a minute in the step, and their seeds kept);
- the benchmarks, with results in `IMPLEMENTED.md`.
**Proof:** none.
**Manual checks:** none.

### 30.13 `examples/cad`, performance and memory
**Goal:** a public example that shows the M30 work together, and the targets of SPEC §27.10 measured and met.
**Read:** SPEC §27 (all), §15, §19, "Examples" in the Rules.
**Port from:** none.
**Files:**
- `examples/cad/` (`main.go`, a small built-in part made by code, and a sample STL), `examples/examples_test.go`;
- benchmarks in `viewport3d` and `gpu`, and the memory tests (`go test -run Leaks ./gpu ./viewport3d`);
- `docs/GUIDE.md` (3D chapter), `README.md`;
- SPEC §19, §15 (a row that points to §27.10), CLAUDE.md (the new packages in "Layout").
**Tasks:**
1. The example:
   - opens an STL or OBJ file (the file dialog of `desktop`; on the web an `<input type=file>` is not there yet, so the web build opens the sample);
   - navigation, the view cube and the grid;
   - the display modes;
   - a section plane dragged by a slider;
   - a pick that shows the face's item and world point in a side panel;
   - a distance measured between two picks, drawn as a dimension with an `Anchored` label.
2. Benchmarks:
   - 1,000,000 triangles with edges;
   - 10,000 instanced and 10,000 separate items;
   - a steady frame's allocations.

   On lavapipe, measure and record. On the owner's AMD GPU, check against §27.10 (a manual measurement through `.claude/no-nvidia.sh`, recorded in `IMPLEMENTED.md`). A missed target is reported to the owner, never relaxed.
3. Memory tests: open and close a model 100 times, resize 1,000 times, and lose the device; the heap stays flat and no GPU resource is left.
4. The guide and the README.
**Tests:** a widget test of the example with the recording device; the benchmarks; the memory tests.
**Display, Wine, browser and device tests:** the example's first frame; `TestEveryExampleDrawsItsFirstFrameUnderWine`.
**Proof:**
- `30.13-cad-linux.png` (method B, Vulkan);
- `30.13-cad-web.png` (method D, WebGPU);
- `30.13-cad-windows.png` (method F);
- `30.13-cad-android.png` (method E).

Each shows a part with edges, a section plane and a picked face with its panel.
**Manual checks:** the example on the owner's AMD GPU with a 1,000,000-triangle STL (the frame rate recorded), on a Windows PC with a GPU, on a phone, and in Chrome and Safari Technology Preview.

### 30.14 Release 1.10
**Goal:** 1.10 is released with steps 30.1 to 30.13.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.10 sentence) and a "Scope of 1.10" paragraph next to the others.
2. `README.md`: "What is new in 1.10".
3. The standard checks of rule 8, `apicheck` and `uintptrcheck`, and the suites of every environment:
   - `go test -race -tags glutter_display` under `scripts/headless-wayland.sh` and under `scripts/headless-x11.sh`;
   - `go test -tags glutter_browser`;
   - `go test -p 1 -tags glutter_android`;
   - the Wine tests, the `d3d12` suite alone.

   A failure is fixed, or reported with its cause if it is the machine's.
4. Merge, tag `step-30.14` and `v1.10.0`, and publish: `git push --follow-tags origin main`, which takes steps 30.1 to 30.14 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

---

## M31: Games (1.11)

The owner asked on 2026-11-05 for what a game needs beyond drawing, as capable as SDL 3 for what is worth having from it: gamepads, audio and motion sensors, with SDL 3 as the reference and no SDL names in the code (D32). SPEC §28 is the design. M31 also adds the glTF, PLY and 3MF loaders and the PBR materials of `viewport3d` (SPEC §28.5).

Every step that ports from SDL 3:
- names the SDL 3 files it ports under **Port from**;
- starts each ported file with the comment of SPEC §28.1 (the SDL 3 file, translated to Go and changed);
- gives every type and function Glutter's own name, with no `SDL_` and no `Sdl`. A test in `cmd/glutter-gen apicheck` (added in 31.1) fails on an identifier that contains `SDL` or `Sdl`.

### 31.1 Gamepads: the API, the mapping table and Linux
**Goal:** the package `gamepad` (SPEC §28.2), the mapping parser and table, the Linux evdev backend with hotplug, the pads as game-button keys, and the fake platform's scripted pads.
**Read:** SPEC §28 (intro), §28.1, §28.2, §28.7, §28.8, D32, §6.3, §8.4 (keys), §11.6 (focus), §12.10.
**Port from:**
- `reference/sdl`: `src/joystick/SDL_gamepad.c` (the mapping format and its parser), `src/joystick/SDL_gamepad_db.h` (the table), `src/joystick/SDL_joystick.c` (the pad's identity), `src/joystick/linux/SDL_sysjoystick.c` (evdev: axes, hats, the button order);
- tests from `test/testautomation_joystick.c` where they apply.
**Files:**
- `gamepad/` and its tests;
- `internal/gamepaddb/` (`mappings_gen.go`) and `cmd/glutter-gen gamepaddb`;
- `internal/platform` (`Services.Gamepads`), `internal/platform/linux/evdev/` (plain Go with `syscall`: the ioctls and their struct mirrors with layout tests against `/usr/include/linux/input.h`), `internal/platform/fake`;
- `services` (the game-button key events), `cmd/glutter-gen/apicheck` (the SDL-name rule);
- SPEC §12.10, `docs/GUIDE.md`.
**Tasks:**
1. The API of §28.2 (the sketch; the details decided here and written into SPEC §28.2), with `ApplyDeadZone`.
2. The mapping parser and the pad identity. `glutter-gen gamepaddb` turns SDL's table into `mappings_gen.go`. `AddMappings`.
3. The evdev backend:
   - enumeration, capabilities and absolute axis ranges;
   - reading on a goroutine of its own, handed over with `Post`;
   - hotplug through inotify;
   - no device opened that is not a pad (keyboards and mice are left to the windowing backend).
4. The pads as keys (the game-button keys and the arrows), on by default, `SetKeyEvents(false)`; a §12.10 row.
5. The fake platform's scripted pads, for `gluttertest` (`Tester.ConnectPad` and the like).
6. The apicheck rule against `SDL` and `Sdl` in identifiers.
**Tests:**
- the parser (valid and invalid lines, platform fields, axis ranges and inversion, half axes);
- the identity of known pads;
- evdev event decoding (tables of events);
- the keys reaching `ActivateIntent` in a Material button through focus;
- hotplug with the fake;
- route tests of every tag;
- the apicheck rule.

**Display tests:** none.
**Linux tests:** a virtual pad through `/dev/uinput` (an Xbox-like and a generic one): connect, buttons, axes, disconnect, the mapping found. These tests skip without write access, naming the udev rule.
**Proof:** none.
**Manual checks:** an Xbox pad, a DualSense, a Switch Pro and a generic pad on Linux over USB and Bluetooth: names, buttons and axes in a debug page of `examples/gallery` (added in this step, debug builds only), and focus moving through the gallery with the D-pad.

### 31.2 Gamepads: rumble, Windows, the web and Android
**Goal:** rumble on Linux, and the Windows, web and Android backends of SPEC §28.2.
**Read:** SPEC §28.2, §28.8, §25.2 (Windows calls), §23.3, §24.6.
**Port from:** `reference/sdl`: `src/joystick/linux/SDL_sysjoystick.c` (force feedback), `src/joystick/windows/SDL_xinputjoystick.c`, `src/joystick/windows/SDL_rawinputjoystick.c` (hotplug), `src/joystick/emscripten/SDL_sysjoystick.c` (the web's mapping), `src/joystick/android/SDL_sysjoystick.c`.
**Files:** `internal/platform/linux/evdev/`, `internal/platform/windows/` (`xinput`, `hid` and Raw Input files, mirrors and layout tests against mingw-w64), `internal/platform/web/`, `internal/platform/android/` and the Java embedding (with `classes.dex` regenerated), and their tests.
**Tasks:**
1. Linux rumble with `FF_RUMBLE`: upload, play and stop, and `GamepadRumbleUnavailable` for a pad without it.
2. Windows:
   - XInput polled once a frame, with its rumble;
   - HID enumeration through `hid.dll` and `SetupAPI` for pads XInput does not cover;
   - Raw Input hotplug;
   - the same pad never listed twice (an XInput pad's HID interface is skipped).
3. The web:
   - `getGamepads` read once a frame only while a pad is connected;
   - the `standard` mapping, else the table;
   - `dual-rumble`.
4. Android:
   - the pads' motion and key events routed to the service (each press arrives once);
   - hotplug;
   - rumble through `VibratorManager` on Android 12 and later.
**Tests:** unit tests of the XInput state decoding, the web's mapping, and the Android event routing.
**Linux tests:** rumble uploaded to the virtual pad.
**Wine tests:** XInput under Wine with the virtual pad where `winebus` sees it, else skipped with the reason.
**Browser tests:** a replaced `navigator.getGamepads` drives a Material button through focus.
**Device tests:** `adb shell input gamepad keyevent BUTTON_A` activates a focused button on the emulator.
**Proof:** none.
**Manual checks:** the four pads with rumble on a Windows PC (XInput and HID), on an Android phone (Bluetooth), and in Chrome and Firefox.

### 31.3 Gamepads: the HID drivers
**Goal:** the HID drivers of SPEC §28.1 for PlayStation 4 and 5, Switch Pro and Xbox over Bluetooth, on Linux (`/dev/hidraw*`) and Windows (`hid.dll`): LEDs, touchpads, motion sensors, trigger rumble and battery.
**Read:** SPEC §28.1, §28.2, §28.4.
**Port from:** `reference/sdl`: `src/joystick/hidapi/SDL_hidapi_ps4.c`, `SDL_hidapi_ps5.c`, `SDL_hidapi_switch.c`, `SDL_hidapi_xboxone.c`, `SDL_hidapi_rumble.c`, `src/joystick/hidapi/SDL_hidapijoystick.c` (choosing a driver), and the CRC and report helpers they use.
**Files:** `internal/gamepadhid/` (the drivers in plain Go, over a small transport interface) and its tests, the transports in `internal/platform/linux/evdev/` (hidraw) and `internal/platform/windows/`, `gamepad` (sensors, touchpad, LED, battery).
**Tasks:**
1. The transport interface (read a report, write a report, feature reports), with hidraw and Windows HID behind it. On Linux a pad goes through its HID driver when hidraw is readable, else through evdev, logged once with the udev rule.
2. The four drivers:
   - input reports to the layout;
   - output reports for rumble, trigger rumble (PS5, Xbox), LEDs (the PS4 and PS5 light bar, the player LEDs);
   - the touchpad fingers;
   - the gyroscope and accelerometer with their calibration (feature reports);
   - battery.
3. The `sensors.Sensor` values of a pad (the types come from 31.7; until then a pad's sensors are read through an internal type that 31.7 makes public).
**Tests:**
- recorded reports in tables for each driver: buttons, axes, touchpad, sensors with calibration, battery;
- the output reports byte for byte for rumble and LEDs, compared with SDL's;
- the CRC of the PS5's Bluetooth reports.
**Proof:** none.
**Manual checks:** each of the four pads on Linux and on a Windows PC: the light bar's color set by the app, trigger rumble on a DualSense, the touchpad, the gyroscope turning a cube in a debug page.

### 31.4 Audio: the API, conversion and mixing
**Goal:** the package `audio` (SPEC §28.3) with streams, conversion, resampling and mixing, `audio/wav`, and the fake platform's audio device.
**Read:** SPEC §28.3, §28.6, §28.7, §13, §15.
**Port from:** `reference/sdl`: `src/audio/SDL_audiocvt.c` (conversion), `src/audio/SDL_audioresample.c` (the resampler), `src/audio/SDL_audio_channel_converters.h`, `src/audio/SDL_mixer.c` (mixing and clipping), `src/audio/SDL_wave.c` (the WAV subset of §28.3); tests from `test/testautomation_audio.c`.
**Files:** `audio/`, `audio/wav/` and their tests; `internal/platform` (`Services.Audio`), `internal/platform/fake` (a device that pulls at a scripted rate into a buffer the test reads).
**Tasks:**
1. The API of §28.3 (the details decided here and written into SPEC §28.3).
2. Sample formats, channel conversion with SDL's channel order, the resampler, gain and speed.
3. Mixing of a device's streams in `float32` with clipping, with no allocation in the device's callback.
4. `Put` and `Get` from any goroutine.
5. The callback streams.
6. `audio/wav` for the subset of §28.3.
7. The fake device.
**Tests:**
- sine tones through every conversion and resampling ratio (44.1 to 48 kHz and back, 8 to 192 kHz) with a signal-to-noise threshold;
- channel mixes against SDL's tables;
- mixing and clipping;
- streams from several goroutines under `-race`;
- WAV files of every supported format, written by the test, plus invalid ones with their routes;
- no allocation in the mix;
- a memory test.
**Proof:** none.
**Manual checks:** none.

### 31.5 Audio on Linux: PulseAudio and ALSA
**Goal:** the Linux backends of SPEC §28.3, with playback, capture and hotplug.
**Read:** SPEC §28.3, §8.1 (the purego rules), D2, D3, §20.
**Port from:** `reference/sdl`: `src/audio/pulseaudio/SDL_pulseaudio.c`, `src/audio/alsa/SDL_alsa_audio.c` (their structure and their choices of buffer sizes and recovery).
**Files:** `internal/platform/linux/pulse/` and `internal/platform/linux/alsa/` (purego; the struct mirrors with layout tests against `/usr/include/pulse` and `/usr/include/alsa` when installed), `internal/platform/linux` (choosing the backend), `scripts/headless-audio.sh` (a PulseAudio server with a null sink in a temporary runtime directory, stopped at the end).
**Tasks:**
1. PulseAudio:
   - the threaded main loop;
   - `pa_stream` for playback and capture, with write and read callbacks made once (§8.1);
   - the latency attributes for the target of §28.6;
   - the default device and hotplug through the subscription;
   - the server lost becomes `AudioDeviceLost`, then a new connection.
2. ALSA where no PulseAudio server answers: `snd_pcm_*` with no variadic call, recovery from underruns, no hotplug.
3. The choice: PulseAudio, then ALSA, then `AudioUnavailable`. Every library is loaded at run time (D3).
**Tests:** layout tests; the choice of backend (a table with fakes); route tests.
**Linux tests (under `scripts/headless-audio.sh`):**
- a sine tone played and recorded from the monitor, matched;
- capture from a null source;
- the default device changed while playing;
- the server killed and started again;
- ten minutes of play while 60 frames a second are drawn, with no gap (run once in the step, and a one-minute version in the suite).
**Proof:** none.
**Manual checks:** playback and capture on the owner's desktop (PipeWire), the latency measured with a loopback cable or the monitor, and a USB headset plugged in and out while playing.

### 31.6 Audio on Windows, Android and the web
**Goal:** the WASAPI, AAudio and Web Audio backends of SPEC §28.3.
**Read:** SPEC §28.3, §25.2 (COM objects made in Go), §24.2, §23.3, §23.1 (`glutter-web`).
**Port from:** `reference/sdl`: `src/audio/wasapi/SDL_wasapi.c`, `src/audio/aaudio/SDL_aaudio.c`, `src/audio/emscripten/SDL_emscriptenaudio.c`.
**Files:** `internal/platform/windows/` (WASAPI, the COM mirrors and vtables with layout tests, the `IMMNotificationClient` object), `internal/platform/android/` (AAudio through purego, `RECORD_AUDIO` through the Java embedding), `internal/platform/web/` (the worklet), `cmd/glutter-web` (the worklet script in the build, COOP and COEP in `serve`).
**Tasks:**
1. WASAPI:
   - shared mode, driven by events, on a thread in the multithreaded apartment;
   - `IAudioClient3` where present;
   - capture;
   - the default device through the notification client;
   - device invalidation becomes `AudioDeviceLost`, then a new device.
2. AAudio:
   - the data callback (a purego callback made once);
   - low-latency mode;
   - the stream made again after a disconnect;
   - `PauseInBackground`;
   - capture with the permission.
3. Web Audio:
   - the worklet, fed through `postMessage` or the `SharedArrayBuffer` ring;
   - the 100 ms buffer;
   - resume at the first gesture (`DeviceStateSuspended` until then);
   - capture through `getUserMedia`.
**Tests:** layout tests of the COM mirrors; the worklet's ring buffer (a plain-Go model of it shared with the JavaScript's tests); route tests.
**Wine tests:** `winepulse` to the server of `scripts/headless-audio.sh`: a sine tone recorded from the monitor; the default device changed.
**Browser tests:** Chromium with `--autoplay-policy=no-user-gesture-required` plays a tone that a tap node reads; frames of 50 ms do not make a gap with the default buffer; resume after a synthetic gesture without the flag.
**Device tests:** AAudio's callbacks run and the timestamps advance on the emulator; the stream survives the app hidden and shown.
**Proof:** none.
**Manual checks:** playback, capture and a device change on a Windows PC; latency on the owner's phone; Chrome, Firefox and Safari Technology Preview.

### 31.7 Motion sensors and haptics
**Goal:** the package `sensors` (SPEC §28.4) on Android, the web and the pads, and `navigator.vibrate` for `services.HapticFeedback` on the web.
**Read:** SPEC §28.4, §24.2, §23.3.
**Port from:** `reference/sdl`: `src/sensor/SDL_sensor.c` (the model), `src/sensor/android/SDL_androidsensor.c`, `src/sensor/emscripten/SDL_emscriptensensor.c`.
**Files:** `sensors/` and its tests, `internal/platform/android/` (`ASensorManager` through purego on a looper thread), `internal/platform/web/`, `gamepad` (the pads' sensors made public), `internal/platform/fake`, `services` (the web's haptics).
**Tasks:**
1. The API of §28.4: readings batched once a frame, `Latest`, `Rate`.
2. The backends above, with the pads' sensors from 31.3.
3. The web's permission at a gesture.
4. `HapticFeedback` on the web through `navigator.vibrate`.
**Tests:** the batching with the fake; the units and axes of each backend (tables of raw values); route tests.
**Browser tests:** `DeviceMotionEvent`s sent by the test reach a listener.
**Device tests:** `adb emu sensor set acceleration` reaches a listener with the right values and axes.
**Proof:** none.
**Manual checks:** a phone tilted turns the cube of a debug page; the same in a phone's browser; a DualSense's gyroscope.

### 31.8 The glTF loader
**Goal:** `model/gltf` (SPEC §28.5), with the extensions it lists and skins, morph targets and animations as data.
**Read:** SPEC §27.9, §28.5, §20.
**Port from:** the glTF 2.0 specification and the extensions' specifications (Khronos); meshoptimizer's `src/vertexcodec.cpp` and `src/indexcodec.cpp` (MIT) for `EXT_meshopt_compression`: this step adds `third_party/meshoptimizer/LICENSE`, a NOTICE entry and a SPEC §20 row.
**Files:** `model/gltf/` and its tests and `testdata/` (models made by the tests, and CC0 sample models with their license), `model` (skins, morph targets and animations).
**Tasks:**
1. `.gltf` (buffers and images through the `fs.FS` or `data:` URIs) and `.glb`.
2. Every part of §28.5, with accessors (strides, sparse accessors, normalized integers) and the quantization extension.
3. The extensions of §28.5; an unknown required one is `GLTFExtensionUnsupported`, an unknown optional one is logged once.
4. Validation of indices and accessor bounds, errors with the JSON path in their metadata.
**Tests:**
- tables of small models written by the tests for every accessor type, sparse accessors, every extension;
- invalid files with their routes;
- fuzz tests;
- the CC0 sample models read with their expected counts.
**Proof:** none.
**Manual checks:** none.

### 31.9 PBR, lighting and skinning in the 3D view
**Goal:** `viewport3d`'s PBR material, image-based lighting, the directional shadow map, tone mapping, skinning, morph targets and `Animation.Sample` (SPEC §28.5).
**Read:** SPEC §27.8, §28.5, the glTF specification's appendix on the BRDF.
**Port from:** none (the glTF specification's BRDF and Khronos' PBR Neutral tone mapper; their formulas are written in WGSL).
**Files:** `viewport3d/` (`pbr.go`, `ibl.go`, `shadow.go`, `tonemap.go`, `skin.go`, `animation.go`, their shaders) and their tests, `viewport3d/testdata/goldens/`.
**Tasks:**
1. The PBR metallic-roughness material with normal, occlusion and emissive maps, the glTF alpha modes and double-sided materials.
2. Image-based lighting from a cube map prefiltered by a compute pass, and a neutral default environment.
3. One directional shadow map with a stable fit to the view.
4. Tone mapping into `RGBA16Float` (PBR Neutral, ACES).
5. Skinning and morph targets in the vertex shader, with the joint matrices in a storage buffer.
6. `Animation.Sample` with step, linear and cubic-spline interpolation.
7. `viewport3d.Upload` for glTF models.
**Tests:** `Animation.Sample` against hand-computed values; the joint matrices of a two-bone chain; allocation tests.
**Display tests:** goldens on lavapipe, each looked at:
- a grid of spheres by metallic and roughness;
- a normal-mapped plane;
- a skinned figure at two times;
- morph targets;
- the shadow of a box on a plane;
- the CC0 sample models.

**Wine, browser and device tests:** the same goldens within the tolerance.
**Proof:** `31.9-pbr.png` (method B): the sphere grid and a sample model.
**Manual checks:** the sample models on the owner's AMD GPU and a phone.

### 31.10 The PLY and 3MF loaders
**Goal:** `model/ply` and `model/threemf` (SPEC §28.5), and point clouds in the 3D view.
**Read:** SPEC §27.9, §28.5.
**Port from:** none (the PLY description; the 3MF core specification and its materials extension).
**Files:** `model/ply/`, `model/threemf/` and their tests and `testdata/`, `viewport3d` (the point material for clouds, if anything is missing).
**Tasks:**
1. PLY as §28.5 says, with `float64` positions from doubles.
2. 3MF as §28.5 says, with `archive/zip` and `encoding/xml`, and units into `model.Model`.
**Tests:** tables of small files written by the tests (ASCII and both binary orders, point clouds, faces with many vertices; 3MF with components, transforms, units and colors); invalid files with their routes; fuzz tests; benchmarks of 1,000,000 points.
**Display tests:** a golden of a point cloud.
**Proof:** none.
**Manual checks:** none.

### 31.11 `examples/game3d`, performance and memory
**Goal:** a small public 3D game that uses M30 and M31 together, and the targets of SPEC §28.6 measured and met.
**Read:** SPEC §27, §28 (all), §15, §19, "Examples" in the Rules.
**Port from:** none.
**Files:**
- `examples/game3d/` (`main.go`, shaders, a few glTF models and sounds made or chosen with CC0 licenses, kept with their license), `examples/examples_test.go`;
- benchmarks and memory tests in `gamepad`, `audio` and `viewport3d`;
- `docs/GUIDE.md` (a games chapter), `README.md`;
- SPEC §19, CLAUDE.md (the new packages in "Layout").
**Tasks:**
1. The game:
   - a third-person character (a skinned glTF model) moving through a small level;
   - control by gamepad, by keyboard and by a locked mouse;
   - sound effects and music through `audio`;
   - rumble on a hit;
   - a Material pause menu driven by the pad's keys;
   - continuous frames.
2. Benchmarks and allocation tests of a steady frame, and the latency measurements of §28.6 (on lavapipe and the null sink here; on the owner's machine manually, recorded in `IMPLEMENTED.md`). A missed target is reported to the owner, never relaxed.
3. Memory tests: pads connected and removed 1,000 times, streams opened and closed 1,000 times, the game's level loaded 100 times. The heap stays flat and no GPU resource is left.
4. The guide and the README.
**Tests:** a widget test of the game with scripted pads and the fake audio device; the benchmarks; the memory tests.
**Display, Wine, browser and device tests:** the game's first frame; `TestEveryExampleDrawsItsFirstFrameUnderWine`.
**Proof:**
- `31.11-game3d-linux.png` (method B);
- `31.11-game3d-web.png` (method D);
- `31.11-game3d-windows.png` (method F);
- `31.11-game3d-android.png` (method E).
**Manual checks:** the game with each real pad on Linux, a Windows PC, a phone and in Chrome and Firefox: the frame rate, the sound's latency and gaps, rumble, the pause menu with the D-pad.

### 31.12 Release 1.11
**Goal:** 1.11 is released with steps 31.1 to 31.11.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.11 sentence) and a "Scope of 1.11" paragraph next to the others.
2. `README.md`: "What is new in 1.11".
3. The standard checks of rule 8, `apicheck` and `uintptrcheck`, and the suites of every environment as in 30.14, plus the Linux audio tests under `scripts/headless-audio.sh` and the virtual pad tests. A failure is fixed, or reported with its cause if it is the machine's.
4. Merge, tag `step-31.12` and `v1.11.0`, and publish: `git push --follow-tags origin main`, which takes steps 31.1 to 31.12 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

---

## M32: The software renderer on Linux (1.12)

The owner asked on 2026-11-06 (a report from Emetos): Linux is very slow without a GPU, for example in a virtual machine (X11, "libEGL warning: DRI3 error: Could not get DRI3 device", `glxinfo` says "OpenGL renderer string: llvmpipe"). The cause, as the report found it with Glutter 1.9.9:
- on Linux the renderer list is `vulkan`, `gles` (`internal/engine`, SPEC §9.6). With no GPU, `gles` runs on Mesa's llvmpipe and draws the whole frame every frame: the damage only goes to `eglSwapBuffersWithDamageKHR` (SPEC §9.1, "Damage"), so the CPU still rasterizes the whole window, about 13 ms a frame at 1280x800 on 32 threads, and far more in a VM with few virtual CPUs. Without DRI3 the X11 present is a CPU copy too;
- the `soft` renderer redraws only the damaged rectangles (`offscreen.Surface`, SPEC §9.9) and is the fallback on Windows (`gdiwindow`), Android (`nativewindow`) and the web (`canvas2d`), but not on Linux.

M32 adds `soft` to Linux and makes `auto` choose it when the machine has no GPU. Everything stays cgo-free and goes through purego like the rest of `internal/platform/linux`. SPEC §9.6, §9.9 and §25.5 (the same idea on Windows) are the design; a step that needs a decision they do not make asks for it (rule 7).

### 32.1 `soft` on Wayland: `wl_shm`
**Goal:** `GLUTTER_RENDERER=soft` draws on Wayland: the frame is rasterized by `soft` into a shared-memory buffer and only the damaged rectangles are rasterized and reported.
**Read:** SPEC §9.1 ("Damage"), §9.3, §9.6, §9.9, §25.5 (`gdiwindow`), the Wayland part of §8 and §9.4; `internal/gpu/soft`, `internal/gpu/gdiwindow`, `internal/gpu/nativewindow`, `internal/platform/linux/wayland`.
**Port from:** none (the `wl_shm`, `wl_shm_pool` and `wl_buffer` protocol of `wayland.xml`; `gdiwindow` for the structure).
**Files:** `internal/gpu/shmwindow/` (a renderer like `gdiwindow`: `soft` into a buffer that the platform gives, with its damage), `internal/platform/linux/wayland` (the `wl_shm` pool, buffers with release tracking, `wl_surface.attach`, `damage_buffer` for each rectangle, `commit`; generated bindings through `go generate`), `internal/engine` (`backends_linux.go`: `soft` in the list of Linux renderers when asked for by name), tests, `docs/SPEC.md` (§9.6, §9.9), `docs/GUIDE.md`, `README.md`.
**Tasks:**
1. The `wl_shm` pool and its buffers, in the C memory that purego maps (an anonymous file or `memfd_create`, `mmap`); two or three buffers, one is never drawn into while the compositor holds it (`wl_buffer.release`); `ARGB8888` or `XRGB8888`; the scale of the surface (`wl_surface.set_buffer_scale`, or the viewporter when the compositor has it) as the GLES and Vulkan windows do.
2. A renderer that draws with `soft` and `offscreen.Surface` semantics: only the damaged rectangles of the frame are rasterized, and the rectangles of the buffer that is reused (buffer age: the damage of the frames since that buffer was drawn) are added, so the pixels are right; the damage of a frame goes to `wl_surface.damage_buffer`.
3. Resize, scale change, a lost buffer pool, the window hidden and shown, and several windows, each with its own pool.
4. `GLUTTER_RENDERER=soft` on Linux chooses it; the log says so at Info level as it does for the other renderers.
5. SPEC: the decisions (the buffer count, the buffer age, the formats).
**Tests:** unit tests of the buffer pool and the damage with the buffer age (a table: damage sequences, a resize, a buffer that is not released yet), with the routes of every new error tag; the fake compositor of the tests has `wl_shm`.
**Display tests (`glutter_display`, headless sway through `scripts/headless-wayland.sh`):** an example draws its first frame with `soft` on `wl_shm`; a blinking caret rasterizes and reports only its rectangle (counted); a resize; the picture equals the one of `offscreen`.
**Proof:** `32.1-soft-wayland.png` (method B with `GLUTTER_RENDERER=soft`), looked at.
**Manual checks:** a real Wayland session in a virtual machine.

### 32.2 `soft` on X11: MIT-SHM and `XPutImage`
**Goal:** `soft` draws on X11: the damaged rectangles go to the window with `XShmPutImage` (MIT-SHM), or with `XPutImage` when the server has no SHM (a remote display).
**Read:** SPEC §9.1, §9.6, §9.9, the X11 part of §8; `internal/platform/linux/x11`, `internal/gpu/shmwindow` (32.1).
**Port from:** none (the MIT-SHM extension protocol; the core protocol's `PutImage`).
**Files:** `internal/platform/linux/x11` (the SHM extension: `shmget`, `shmat` and the segment attached to the server through the extension, `XShmPutImage` of each damaged rectangle, a completion event so that the segment is not written while the server reads it; the `XPutImage` path), `internal/gpu/shmwindow` (the shared part), `internal/engine`, tests, docs.
**Tasks:**
1. Detect the extension (`XShmQueryExtension`, and that the server is local: SHM needs a segment the server can attach), and use plain `XPutImage` otherwise; a log line at Info level says which.
2. Draw only the damaged rectangles, and send only those; a frame with no damage sends nothing.
3. Resize, scale, several windows, a window that is hidden and shown; the segments are detached and removed when the window closes, and when the app ends.
4. The same decisions as 32.1 for the formats (the visual of the window: 24 or 32 bits, the byte order).
**Tests:** unit tests of the damage and the choice of the path (a fake X server with and without the extension); routes of the new error tags.
**Display tests (`glutter_display`, Xvfb through `scripts/headless-x11.sh`):** the first frame with SHM and with SHM turned off (`GLUTTER_X11_NOSHM=1`, a debug variable, listed in the example's header comment if an example uses it); a caret that blinks sends only its rectangle; a resize; the picture equals the one of `offscreen`.
**Proof:** `32.2-soft-x11.png` (the Xvfb screenshot with `GLUTTER_RENDERER=soft`), looked at.
**Manual checks:** a real X11 session in a virtual machine, and a remote X display (ssh -X) for the no-SHM path.

### 32.3 `auto` chooses `soft` when there is no GPU, and the benchmark
**Goal:** on a machine whose only renderers are software (a virtual machine), `auto` picks `soft` and the app is fast again.
**Read:** SPEC §9.4, §9.6, §15; `internal/engine`; `internal/gpu/gles` (how the renderer and the GL string are known); `internal/gpu/vulkan` (the device type).
**Port from:** none.
**Files:** `internal/engine` (the choice, the log), `internal/gpu/gles` (the `GL_RENDERER` string and a `Software()` predicate), `internal/gpu/vulkan` (the device types it already has), `internal/engine` tests, benchmarks in `internal/engine` or `examples/editor`, `docs/SPEC.md` (§9.6), `docs/PERFORMANCE.md`.
**Tasks:**
1. In `auto` on Linux: try Vulkan; when it has no device or only a CPU device (lavapipe, SwiftShader), and when the GLES context's `GL_RENDERER` names a software rasterizer (`llvmpipe`, `softpipe`, `swrast`, `Software Rasterizer`), choose `soft` instead of `gles`; the list in the report is a start, and the check is a table in the code. `GLUTTER_RENDERER=gles` or `vulkan` still choose them by name, even on software. The decision is logged at Info level like the other tries, with the string that decided it.
2. If the owner's report also asks to measure both on the first frames: do not (a measurement at start adds time to every start); the rule above decides, and SPEC §9.6 says why.
3. A benchmark of an idle frame in which only a text caret blinks (the editor's frame of §15), `soft` against `gles` on llvmpipe, in the headless Wayland and X11 environments; the numbers go to `docs/PERFORMANCE.md`. The goal: at least several times less CPU for `soft`; if it is not, report it to the owner.
**Tests:** a table of `GL_RENDERER` and device-type strings and the renderer that `auto` chooses (a fake GLES and a fake Vulkan); the route and log of the choice.
**Display tests:** under `scripts/headless-wayland.sh` and `scripts/headless-x11.sh` with llvmpipe, `auto` chooses `soft` (the log is checked) and draws its first frame.
**Proof:** none (32.1 and 32.2 have them).
**Manual checks:** the Emetos app in a virtual machine without a GPU, before and after: the owner's feeling of speed.

### 32.4 Release 1.12
**Goal:** 1.12 is released with steps 32.1 to 32.3, so that Emetos can update its `go.mod`.
**Tasks:**
1. SPEC: the version paragraph of §1 (a 1.12 sentence: `soft` on Linux through `wl_shm` and MIT-SHM, and `auto` choosing it without a GPU) and a "Scope of 1.12" paragraph next to the others; §9.6 and §9.9 say what `soft` is on Linux.
2. `README.md`: "What is new in 1.12", and the renderer names of the Linux section.
3. The standard checks of rule 8, `apicheck`, `errcheck`, `uintptrcheck`, and the suites of every environment as in 30.14 (`go test -race -tags glutter_display` under `scripts/headless-wayland.sh` and `scripts/headless-x11.sh`, the browser, Android and Wine suites). A failure is fixed, or reported with its cause if it is the machine's.
4. Merge, tag `step-32.4` and `v1.12.0`, and publish: `git push --follow-tags origin main`, which takes steps 32.1 to 32.4 and their tags to GitHub. Check with `git ls-remote --tags origin`.
**Tests:** none of its own.
**Proof:** none.
**Manual checks:** none.

## M33: macOS (1.13)

The owner asked on 2026-11-09 for macOS "like in Flutter", drawn with Metal (D33), followed by Cupertino (M34) and iOS (M35) in the order of D38. Release 1.13 is the platform layer (the app and the run loop, windows and displays, the mouse, the trackpad and tablets, the keyboard, text input and IMEs, the pasteboard, cursors, settings, fonts, lifecycle, menus), the desktop services (tray, notifications, file dialogs, open URI), drag and drop, NSAccessibility, gamepads and audio, the packaging of an `.app`, and a Metal renderer that also carries the `gpu` package and the 3D view. Every example that runs on Linux runs on macOS, `tray` and `multiwindow` included.

The steps are developed on the owner's Mac (Apple silicon, macOS 27, the Command Line Tools; no Xcode is needed for M33). Rule 8 has a list "On a Mac" for what runs there; the Linux, Wine and Android checks are run on the Linux machine before the milestone is published (SPEC §21). Before 33.1 there is no Flutter macOS embedder in `reference/`: **step 33.1 adds `engine/src/flutter/shell/platform/darwin` to the fetch and checks every "Port from" path below**, and corrects this plan where a file is named differently or is missing. The steps that open windows list **Display tests** (real windows on the Mac, SPEC §29.13), the visible ones a **Proof** of method G, and what a test cannot show is a **Manual check**, collected in `docs/MANUAL-CHECKS.md` by 33.15. Step order: the plumbing (33.1), the platform with `soft` (33.2 to 33.7), Metal (33.8, 33.9), the rest of the desktop (33.10 to 33.14), the packaging and every example (33.15), the release (33.16).

### 33.1 macOS groundwork
**Goal:** the module's tests pass on a Mac, a program can call AppKit (frameworks, Objective-C classes made in Go, blocks), Go's mirrors of C structures are checked against the SDK headers, and the checks of a Mac are one list.
**Read:** SPEC §29 (the introduction, "Build tags"), §29.2, §29.13, §6.3 (rules 2, 6, 7 and 11), §8.1, §14.4, §17, D33, D34, D38, CLAUDE.md ("Don't": processes, files outside the project).
**Port from:** none (the plumbing is Glutter's).
**Files:** `internal/engine/backends_darwin.go`, `backends_other.go`, `foundation/host_darwin.go`, `foundation/web_other.go`, `internal/gpu/surface.go` (`SurfaceKindMetalLayer`), `internal/platform/darwin/` (`doc.go`, `dl/`, `objcx/`, `cf/`, `layouttest/`), `internal/platform/macos/doc.go`, `cmd/glutter-gen/internal/errcheck`, `scripts/fetch-reference.sh`, `docs/IMPLEMENTATION.md` (rule 8), the packages whose tests fail on a Mac.
**Tasks:**
1. Make `go test ./...` and `CGO_ENABLED=0 go test ./...` pass on a Mac. On 2026-11-09 five packages failed there: `cmd/glutter-gen/internal/errcheck` (the Android pass fails without the NDK instead of being skipped), `cmd/glutter-gen/internal/reexport` (`the working directory is gone`: macOS keeps a removed working directory usable differently), `internal/platform/windows/win32/layouttest` (the host-compiler fixture expects mingw's message and gets the Apple clang's), `internal/text` (`TestScanMatcher` expects the Linux cache directory; `TestFallback` finds a font for U+10FFFD in the Mac's fonts), `material/internal/mcu` (`TestSchemeCorrectness` on arm64: the contrast falls short, most likely fused multiply-add, which Go uses on arm64 and not on amd64; compare with the reference's values and make the code compute as the reference does with explicit `float64()` conversions, which stop the fusion). Fix each cause, never the expectation alone; a test that is only meaningful on Linux gets a `linux` tag with the reason.
2. `backends_darwin.go` (`darwin && !ios`): `Run` fails with `BackendUnavailable` until 33.2, no renderer candidates and no font matcher until 33.6 and 33.8; `backends_other.go` becomes `!linux && !js && !windows && !darwin`; `foundation/host_darwin.go` (the host platform is `TargetPlatformMacOS`) and `web_other.go`.
3. `internal/platform/darwin/dl`: frameworks loaded by absolute path from `/System/Library/Frameworks` (`MacOSFrameworkMissing` with the path), the symbol table pattern of `linux/dl`, and C blocks counted as `linux/dl` counts them (`LiveBlocks`).
4. `internal/platform/darwin/objcx`: helpers over purego's `objc` (selectors registered once, `NSString` to and from Go strings, `NSArray`, `NSNumber`, `NSURL`, `NSError` to a tagged error), the class registry of SPEC §29.2 (classes with the `Glutter` prefix and the process id, the ivar that holds a Go handle, the handle table, `MacOSClassRegistrationFailed`), autorelease pools (`WithPool(func())`), blocks made once and reused, and a counter of the callbacks made so far with a test that fails above 1,500.
5. `internal/platform/darwin/cf`: Core Foundation strings, dictionaries, the run loop, version-0 sources and timers, with `CFRelease` rules written down in the package doc.
6. The layout-test harness (SPEC §29.2): it writes a C file of `_Static_assert`s from a Go mirror and compiles it with `xcrun clang -fsyntax-only -isysroot $(xcrun --show-sdk-path)`; it skips with `xcode-select --install` when the tools are missing, and on Linux. The first mirrors checked are `CGPoint`, `CGSize`, `CGRect`, `NSEdgeInsets`, `NSRange`, `CVTimeStamp`.
7. `scripts/fetch-reference.sh`: add `engine/src/flutter/shell/platform/darwin` at the pinned commit, and run it. Then check every Flutter file named in SPEC §29, §30 and in the "Port from" lines of M33 and M35; where one is missing or has another name, fix the SPEC and this plan in the same commit, and tell the manager.
8. `glutter-gen errcheck`: a `darwin/arm64` pass (and later `ios/arm64`, step 35.1); the test of the whole module passes on a machine with no NDK (the Android pass skips with a note, as the Wine pass does without Wine).
9. Rule 8 of this file gains the list "On a Mac" (below), and the proof methods G (this milestone) and H (M35) are added to the table. Tell the manager the lines that CLAUDE.md needs (the Mac commands, the layout, the build tags, the purego `objc` rules, the testing note); the manager edits CLAUDE.md.
**Tests:** `go list -deps` of `examples/counter` for `GOOS=darwin` has no package of `internal/platform/linux`, `windows`, `android` or `web`, and the lists of the other targets are unchanged (extend `TestBuildsHaveTheirOwnBackends`); `NSString` round trips (ASCII, BMP, surrogate pairs, an embedded NUL, an empty string); the class registry (a class made twice with the same name fails with the tag, a handle that is gone is not found); a block called back by `dispatch_sync_f`-free code (`NSArray enumerateObjectsUsingBlock:`); the pool drains (an object autoreleased inside `WithPool` is freed: `retainCount` through a weak reference); the layout harness over a fixture mirror, right and wrong; route tests of every new tag.
**Proof:** none.
**Done when:** the default "Done when", and the checks "On a Mac" pass, `go test ./...` included.

### 33.2 The app, the run loop and windows with `soft`
**Goal:** `examples/counter` shows its first frame in an `NSWindow`, drawn by `soft` into IOSurfaces; windows open, resize live, move between displays and scales, minimize, zoom, go full screen, hide and close; an idle app sleeps.
**Read:** SPEC §29.3, §29.4, §29.5 (`soft` into the window), §13, §8.4, §8.7, §8.11 ("Frame pacing", "Resizing and scaling"), §9.6.
**Port from:** `shell/platform/darwin/macos/framework/Source/FlutterViewController.mm` (the view, `viewDidChangeBackingProperties`, the layout), `FlutterView.mm`, `FlutterDisplayLink.mm`, `FlutterVSyncWaiter.mm`, `FlutterAppDelegate.mm`, `FlutterRunLoop.swift` (if the pinned commit has it), `FlutterWindowController.mm` (the multi-window code of the pinned commit, if it has it).
**Files:** `internal/platform/macos/` (`platform_darwin.go`, `loop_darwin.go`, `window_darwin.go`, `view_darwin.go`, `displays_darwin.go`, `displaylink_darwin.go`, plain-Go `timers.go`, `pacer.go`, `winstyle.go`, `geometry.go`), `internal/platform/darwin/` (`iosurface_darwin.go`, the pixel target), `internal/engine/backends_darwin.go`.
**Tasks:**
1. Process start: the main thread locked in `init`, `NSApplication` with the activation policy of SPEC §29.1 (regular; accessory under the display tests), the app delegate, `MacOSNotMainThread`.
2. `Post` through the version-0 run loop source in the common modes, the timer heap on one `CFRunLoopTimer`, `Run` and its end.
3. Frames: the display link of SPEC §29.3 (the `NSView` one on macOS 14+, `CVDisplayLink` before, both behind one interface with the plain-Go pacer separate), `RequestFrame` with the merging rules of the other platforms, the link stopped while no frame is wanted.
4. `NewWindow` (SPEC §29.4): the styles from `WindowConfig` (`winstyle.go`, plain Go), sizes in points, the backing scale and its changes, the constraints, the states (minimize, zoom, native full screen, restore), hidden windows and the first show after the first frame, the title, close requests, live resize drawn before `setFrameSize:` returns, `OnViewFocus` and `OnKeyboardFocus`, `KeepScreenOn` through `IOPMAssertion`.
5. `Displays()` and `OnDisplaysChanged`, with frames flipped to the top-left origin (`geometry.go`, plain Go).
6. `soft` into the window: the IOSurface `gpu.PixelTarget` of SPEC §29.5 (a pool of at most 8, `IOSurfaceIsInUse`, the buffer age), shown as the layer's contents; `internal/gpu/shmwindow` is reused unchanged.
7. The engine's macOS list: the backend `appkit`, the renderer names `auto`, `metal` and `soft` with `metal` still `RendererUnavailable` and `auto` = `soft`; settings with defaults (33.6), the pasteboard failing with `ClipboardUnavailable` (33.5), no services (33.12).
8. `GLUTTER_DEV_EVENTS` (`wait` here; `move`, `tap`, `wheel` in 33.3, `key`, `text`, `compose` in 33.4 and 33.5) and `GLUTTER_SCREENSHOT` through the engine; `cmd/glutter-macos shot` in its first form (it runs `go run` with the variable and waits for the file; the bundle comes in 33.15), so proof method G works from this step on.
**Tests:** table tests of the plain-Go parts: the pacer (a link that fires late, twice, not at all while no frame is wanted), the timer heap, the frame-request merging, the style from the config (resizable or not, decorated or not, dialog, modal, borderless), the flipped geometry on two displays of different heights and scales, the frame size of a content size at scale 1 and 2, the pixel pool over a fake IOSurface (age, in-use buffers skipped, a new size).
**Display tests:** a window opens and the handler gets `OnMetrics` with its size and scale; `setFrame:` to a new size gives a new `OnMetrics` and a frame at that size before it returns; the constraints hold; minimize, zoom, full screen and restore report their states; `SetHidden` removes and restores the window and asks for no frame while hidden; a `Post` from another goroutine runs while a menu is tracking (a menu opened with `popUpMenuPositioningItem:` and closed by a timer) and during a live resize driven by the test; an idle app wakes up fewer than 2 times a second after its last frame; `pgrep` shows no test app after the test.
**Proof:** G, `33.2-macos-counter-soft.png`: `examples/counter`, drawn by `soft`.
**Manual checks:** the counter with `go run ./examples/counter` from Terminal: the window opens without a white flash and is in front; resize it by a corner, the content follows the pointer without stretching; zoom (green button with Option), full screen (green button) and back, minimize to the Dock and back; drag it to a second display with another scale if there is one; `Cmd+Q` quits; the app's name in the menu bar is the executable's. Record the answers.

### 33.3 Mouse, trackpad, tablets and cursors
**Goal:** pointer input on macOS as Flutter's embedder delivers it, the trackpad's pan and zoom included, and the cursors of `SystemMouseCursors`.
**Read:** SPEC §29.6 (mouse, scrolling, tablets, cursors), §8.5, §8.11 ("Input"), §12.10.
**Port from:** `FlutterViewController.mm` (`mouseEntered:`, `mouseDown:`…, `scrollWheel:`, `magnifyWithEvent:`, `rotateWithEvent:`, `touchesBeganWithEvent:`, `dispatchMouseEvent:phase:`, the gesture state), `FlutterMouseCursorPlugin.mm`.
**Files:** `internal/platform/macos/` (`mouse.go`, `scroll.go`, `gesture.go`, `tablet.go`, `cursor.go`, `devevents.go`, and the `_darwin.go` glue).
**Tasks:**
1. The mouse state machine (plain Go): buttons to Flutter's bits, add, hover, down, move, up and remove, the tracking area, a drag outside the window (AppKit keeps sending the drags to the view), Control-click as the secondary button (Flutter's rule).
2. Scrolling: notched wheels in lines with Flutter's scale; precise deltas as pan/zoom from the phases, the momentum phase dropped, `PointerScrollInertiaCancel` on a touch during the framework's ballistic scroll; pinch and rotate joining the pan/zoom gesture (Flutter's `_panZoom` state).
3. Tablets: pressure, tilt, rotation, the eraser end, proximity as add and remove.
4. Cursors: `NSCursor` for each name of `SystemMouseCursors` with Flutter's table; the ones without a public cursor fall back as Flutter does (a `// Deviation:` comment and a §12.10 row only if Glutter differs from Flutter); `MouseCursorNone`.
5. `GLUTTER_DEV_EVENTS`: `move`, `tap`, `wheel` and `pan` (a trackpad scroll with phases), posted to the app as `NSEvent`s.
**Tests:** the relevant cases of `FlutterViewControllerTest.mm` as table tests of the plain-Go conversions (the pointer events of a click, a drag, a trackpad scroll with momentum, a pinch, a pinch while scrolling, the inertia cancel, the mouse leaving with a button down); the wheel scale; the tablet conversion; the cursor table covers every name of `SystemMouseCursors`.
**Display tests:** posted events click the counter's button three times and the count is 3; a posted trackpad scroll moves `examples/scrolling` and its fling continues in the framework; `NSCursor.currentCursor` over a text field and over a button is the I-beam and the pointing hand.
**Proof:** G, `33.3-macos-scrolling.png`: `examples/scrolling` after a scripted trackpad scroll.
**Manual checks:** a mouse with a wheel and side buttons; the trackpad: two-finger scroll with momentum and a touch that stops it, pinch and rotate in the gallery's `InteractiveViewer`, a force click; a tablet if there is one; the cursors in the gallery. Record the answers.

### 33.4 Keyboard
**Goal:** keys on macOS as Flutter's embedder reports them, on any layout, with the Command shortcuts and the macOS text editing shortcuts.
**Read:** SPEC §29.6 (keyboard), §29.12, §8.5 (keyboard), §11.1 and §12.10 (the `DefaultTextEditingShortcuts` row).
**Port from:** `FlutterKeyboardManager.mm`, `FlutterEmbedderKeyResponder.mm`, `FlutterKeyboardLayout.mm` (or where the pinned commit has the layout code), `KeyCodeMap.g.mm` and the data in `dev/tools/gen_keycodes/data` (`macos_key_code_map`, the macOS columns of `physical_key_data.g.json` and `logical_key_data.g.json`, `layout_goals.json`); `default_text_editing_shortcuts.dart` (`_macShortcuts`), `intentForMacOSSelector`.
**Files:** `cmd/glutter-gen/internal/keys` (`-macos-out`), `internal/platform/macos/` (`keyboard.go`, `keymap_gen.go`, `layout.go`, and the glue with `UCKeyTranslate` and the text input source), `widgets/default_text_editing_shortcuts.go`, `material/widgets_reexport_gen.go` if it changes.
**Tasks:**
1. The generated tables for macOS (physical from the key code, logical for the keys that are not characters).
2. The embedder responder: down, up and repeat, the synthesized events for modifiers and CapsLock, the events of keys that went down in another app, the order with the text input client (the manager's redispatch).
3. The logical key of a character key from the current layout, rebuilt when the input source changes (`kTISNotifySelectedKeyboardInputSourceChanged`), as Flutter's layout code does; the layout data is read through the Carbon calls in `internal/platform/darwin`.
4. `DefaultTextEditingShortcuts` and the selectors of `doCommandBySelector:` (`intentForMacOSSelector`) for `TargetPlatformMacOS`, if any of Flutter's are missing.
5. `GLUTTER_DEV_EVENTS`: `key`.
**Tests:** the cases of `FlutterEmbedderKeyResponderTest.mm` and `FlutterKeyboardManagerTest.mm` as table tests (a key, a repeat, Shift and CapsLock, a modifier released in another app, a dead key, a non-Latin layout giving Latin logical keys for shortcuts, the Fn key); the shortcut table for macOS against Flutter's.
**Display tests:** posted key events type into a `TextField` of `examples/editor` and `Cmd+A`, `Cmd+C`, `Option+Left` act as on macOS.
**Proof:** none (33.5 shows text).
**Manual checks:** the editor with a US, a German, a French (AZERTY) and a Russian layout: letters, `Cmd+Z`, `Cmd+Shift+Z`, `Option+Backspace`, `Cmd+Left`, `Ctrl+A` and `Ctrl+E` (Emacs bindings), the Fn and Globe key. Record the answers.

### 33.5 Text input, IMEs and the pasteboard
**Goal:** text fields take text from every input method of macOS, show the composing text and put the candidate window and the accent menu at the caret; copy and paste work with other apps.
**Read:** SPEC §29.7, §8.6, §11 (text editing), §12.10.
**Port from:** `FlutterTextInputPlugin.mm`, `FlutterTextInputSemanticsObject.mm` (if it exists), `FlutterViewController.mm` (`keyDown:` with `interpretKeyEvents:`), `FlutterPlatformPlugin` clipboard code (where the pinned commit has it).
**Files:** `internal/platform/macos/` (`textinput.go` plain Go for the ranges and the UTF-16 offsets, `textinput_darwin.go`, `pasteboard_darwin.go`, `devevents.go`).
**Tasks:**
1. `NSTextInputClient` on the `GlutterView` (SPEC §29.7): the marked text and its selected range, `insertText:replacementRange:`, `firstRectForCharacterRange:actualRange:` in screen coordinates from `SetTextInput`, `characterIndexForPoint:`, `attributedSubstringForProposedRange:` for the IMEs that read the text, UTF-16 offsets to and from the framework's.
2. `doCommandBySelector:` to the intents, press-and-hold (the accent menu needs `ApplePressAndHoldEnabled` respected and the marked text path), the Emoji & Symbols viewer, the dictation path.
3. The pasteboard: plain text, a change count so that a read of an unchanged pasteboard is cheap.
4. `GLUTTER_DEV_EVENTS`: `text` and `compose` (an input method simulated by calling the view's `NSTextInputClient` methods in order, as the real one does).
**Tests:** the UTF-16 range conversions (emoji, combining marks, a replacement range at the end, an empty marked text that ends the composition); the cases of `FlutterTextInputPluginTest.mm` that are about the state and the ranges, as table tests.
**Display tests:** the scripted composition of a Japanese word and of a Korean syllable gives the composing region and then the committed text in `examples/editor`; `firstRectForCharacterRange:` is within the window near the caret; copy in the app and read `NSPasteboard` in the test, and the reverse.
**Proof:** G, `33.5-macos-editor-ime.png`: `examples/editor` with a composing Japanese word underlined.
**Manual checks:** Pinyin, Japanese (Kotoeri) with the candidate window at the caret, Korean, the accent menu (hold `e`), the emoji viewer (`Ctrl+Cmd+Space`), dictation; copy and paste with TextEdit both ways. Record the answers.

### 33.6 Settings, fonts, lifecycle and quit
**Goal:** an app follows the Mac's appearance and accessibility settings as they change, draws with San Francisco and finds fallback fonts through Core Text, reports its lifecycle, and `Cmd+Q` asks the app before quitting.
**Read:** SPEC §29.8 (settings, fonts, lifecycle and quit), §10, §13, §8.8.
**Port from:** `FlutterViewController.mm` / `FlutterEngine.mm` (`sendUserLocales`, `updateDisplayConfig`, the appearance observation, `applicationShouldTerminate`, the lifecycle notifications), `FlutterAppLifecycleDelegate.mm`.
**Files:** `internal/platform/macos/` (`settings.go`, `settings_darwin.go`, `lifecycle_darwin.go`), `internal/platform/darwin/coretext_darwin.go`, `internal/text/darwinfonts/` (plain Go), `internal/text` (the `sbix` emoji, if not drawn yet), `internal/engine/backends_darwin.go` (`SystemFontMatcher`).
**Tasks:**
1. The settings of SPEC §29.8, observed (`effectiveAppearance` by key-value observation, `NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification`, `NSSystemColorsDidChangeNotification`, `NSCurrentLocaleDidChangeNotification`) and turned into `OnSettings`.
2. Fonts: the Core Text matcher (the system UI font by its file URL, families by name, the fallback for a character, `.ttc` indexes), the default family; `sbix` color glyphs drawn if `internal/text` does not draw them yet (Apple Color Emoji), with goldens over a small `sbix` test font made by `fonttest`.
3. Lifecycle: active, inactive, hidden as Flutter's macOS mapping, and the exit request of `applicationShouldTerminate:` with `NSTerminateLater` and the reply.
**Tests:** the settings conversion (dark and light, the accent color to a `ui.Color`, each accessibility flag); the matcher over a fake Core Text (a family, a missing family, a fallback, a collection); the lifecycle mapping (activate, deactivate, hide, unhide, minimize all, a window closed while hidden); the exit request answered yes and no.
**Display tests:** switching the app's appearance (`NSApp.appearance`, not the system's) gives `OnSettings` with the brightness; the default font of a `Text` is the system font's file; a Han character and an emoji find fonts; a scripted `terminate:` asks the app, which answers no and stays, then yes and ends.
**Proof:** G, `33.6-macos-gallery-dark.png`: `examples/gallery` in dark mode with San Francisco and an emoji.
**Manual checks:** System Settings: dark and light while the gallery runs, the accent color, Reduce Motion, Increase Contrast; the Dock's Quit and a logout with an app that asks to save. Record the answers.

### 33.7 Menus
**Goal:** `PlatformMenuBar` puts the app's menus in the macOS menu bar, and an app without one gets the default menu bar of Flutter's macOS template.
**Read:** SPEC §29.8 ("Menus"), §11 (the `PlatformMenuBar` row of §12.10).
**Port from:** `FlutterMenuPlugin.mm`; `packages/flutter/lib/src/widgets/platform_menu_bar.dart` (the delegate and `PlatformProvidedMenuItem`); the default `MainMenu.xib` of Flutter's macOS template (`packages/flutter_tools/templates/app_shared/macos.tmpl/Runner/Base.lproj/MainMenu.xib`, fetched for this step if it is not in `reference/`).
**Files:** `internal/platform/macos/` (`menu.go` plain Go, `menu_darwin.go`), `widgets/platform_menu_bar.go` (the platform delegate, if it needs a hook), `internal/platform` (the menu host interface, if there is none yet).
**Tasks:**
1. The menu host: the tree of `PlatformMenu`s to `NSMenu` items with key equivalents from the shortcuts, enabled state, the selection callback on the UI thread, the provided items to the standard selectors.
2. The default menu bar (app, Edit, Window) and the Edit items routed to the focused text field as intents.
**Tests:** the shortcut to key-equivalent table (Command, Option, Control, Shift, function keys, arrows); the tree conversion with dividers and submenus; the provided items.
**Display tests:** the app's menu items are in `NSApp.mainMenu` with their key equivalents; `performActionForItemAtIndex:` on an item calls its callback; the default Edit menu's Paste pastes into a focused field.
**Proof:** C (user desktop), `33.7-macos-menu.png`: the owner opens the File menu of `examples/menus` (or the gallery's menu page) and saves a screenshot.
**Manual checks:** the menus with the keyboard (`Ctrl+F2`), the shortcuts, the Help menu's search finding an item. Record the answers.

### 33.8 The Metal device
**Goal:** the explicit renderer draws on Metal: `metal` matches the `soft` goldens within the tolerance, `auto` chooses it, and the shaders are MSL generated from the WGSL.
**Read:** SPEC §29.5, §9.3, §9.6, §9.7, §9.8 (how `d3d12` became an `explicit.Device`), D20, D33.
**Port from:** none for the device (the design is `d3d12`'s); Flutter's `FlutterMetalLayer.mm` for the layer's settings.
**Files:** `internal/gpu/metal/` (`device_darwin.go`, `resources_darwin.go`, `pipeline_darwin.go`, `swapchain_darwin.go`, `readback_darwin.go`, plain-Go `bindings.go`, `formats.go`), `cmd/glutter-gen/internal/shaders` (the MSL output with the binding map), `internal/gpu/explicit/shaders_gen.go` (regenerated), `internal/engine/backends_darwin.go`, `internal/gpu/gputest` (the Metal pass).
**Tasks:**
1. `glutter-gen shaders` writes MSL 2.4 with naga (D20) and the binding map of SPEC §29.5; a test on a Mac compiles every MSL with `newLibraryWithSource:` and checks the reflected indexes against the map.
2. The device: `MTLCreateSystemDefaultDevice` (`GLUTTER_METAL_DEVICE`), the queue, buffers (shared on unified memory, managed with `didModifyRange:` otherwise), textures and their uploads, samplers, render pipelines from the explicit renderer's descriptors, render passes, readback; `MetalDeviceUnavailable`, `MetalShaderCompileFailed`, `MetalPipelineFailed`.
3. The swap chain over `CAMetalLayer` (SPEC §29.5), the size and scale changes, `presentsWithTransaction` during a live resize, `MetalDrawableTimeout` when `nextDrawable` returns nil.
4. The pipeline cache as `MTLBinaryArchive`s in the shader cache of §9.7.
5. The engine: `metal` is a candidate, `auto` is `metal` then `soft`; the startup log names the device (`metal: Apple M4 Pro`).
**Tests:** the binding map rule (every WGSL binding of the explicit shaders gets a unique Metal index per kind); the format table; the managed-memory upload path over a fake (dirty ranges merged); the renderer's tests over `explicit/fakedevice` stay green.
**Display tests:** (with `MTL_DEBUG_LAYER=1`) every golden of `internal/gpu` drawn by `metal` matches `soft` within `gputest.Tolerance`; a window resized live keeps presenting; the second start of an app compiles no pipeline (the archive is used); `auto` picks `metal`.
**Proof:** G, `33.8-macos-gallery-metal.png`: `examples/gallery` drawn by `metal`.
**Manual checks:** the gallery with `GLUTTER_FRAME_STATS=1` on the Mac's display: frame times within §15; a ProMotion display at 120 Hz if there is one. Record the answers.

### 33.9 The `gpu` package and the 3D view on Metal
**Goal:** what 1.10 and 1.11 added to the explicit device works on Metal, so `examples/gpu-triangle`, `examples/cad` and `examples/game3d` run on a Mac.
**Read:** SPEC §27 (all), §28.5, §29.5, D29, D31.
**Port from:** none.
**Files:** `internal/gpu/metal/` (depth, multisampling, the extra formats, storage buffers, compute, indirect draws, timestamps if the explicit device uses them), `cmd/glutter-gen/internal/shaders` (`gpushaders` writes MSL too), the generated shader files of `gpu`, `viewport3d` and the examples (regenerated).
**Tasks:**
1. Depth and stencil, multisample targets and resolves, `RGBA16Float` and the other formats of §27.1, storage buffers, compute pipelines and dispatches, indirect draws, readback of any target.
2. `glutter-gen gpushaders` emits MSL with the binding map; every app shader in the module is regenerated, and the Mac test compiles them all.
3. The rules of §9.8 for shaders (a thread id turned into a float through `i32`, no linear filter on a cube) hold for MSL; any Metal-specific rule found is written in SPEC §29.5.
**Tests:** the device tests of `internal/gpu/explicit/devicetest` run against `metal` on a Mac (they are the conformance suite of an explicit device).
**Display tests:** `gpu`'s and `viewport3d`'s display tests run on `metal` with validation, and their goldens match within the tolerance; the benchmarks of `viewport3d` and `game3d` run and meet §27.10 and §28.6 on the Mac.
**Proof:** G, `33.9-macos-cad.png` (`examples/cad`) and `33.9-macos-game3d.png` (`examples/game3d`).
**Manual checks:** `game3d` with a pad if there is one (after 33.14) and with the keyboard: smooth at the display's rate. Record the answers.

### 33.10 More windows and decorations
**Goal:** `examples/multiwindow` runs on a Mac: several windows, dialog and modal windows, app-drawn decorations with the traffic lights kept, and the macOS conventions for the last window.
**Read:** SPEC §29.4, §8.7, §14 (the window rows of §12.10).
**Port from:** `FlutterWindowController.mm` and the windowing code of the pinned commit, if it has them (Flutter's multi-window API); otherwise none.
**Files:** `internal/platform/macos/` (`window_darwin.go`, `decorations.go`, `modal_darwin.go`).
**Tasks:**
1. Child windows for dialogs, modal windows with the parent disabled, the order and the focus when one closes.
2. `DecorationsApp`: the full-size content view with a transparent title bar, the title bar's height as padding in `ViewMetrics.Window`, `PerformWindowAction` (move by dragging the app's title area through `performWindowDragWithEvent:`, zoom on a double click as the system setting says).
3. `QuitOnLastWindowClosed`, the Dock icon's click reopening a hidden window (`applicationShouldHandleReopen:hasVisibleWindows:`).
**Tests:** the decoration geometry (the traffic lights' area at each scale), the modal state machine (open, nested, close in another order).
**Display tests:** `multiwindow`'s windows open, a modal blocks its parent's input, closing the last window ends `Run` (and not, when the option says so), the app-drawn title area drags the window.
**Proof:** C (user desktop), `33.10-macos-multiwindow.png`: the owner runs `examples/multiwindow` and saves a screenshot of its windows.
**Manual checks:** Mission Control and Spaces with several windows, a window in full screen with a dialog, Stage Manager. Record the answers.

### 33.11 Drag and drop
**Goal:** files, URLs and text dropped from Finder and other apps reach the app, and `StartDrag` drags out of it.
**Read:** SPEC §29.9 ("Drag and drop"), §8.7 (drops), §25.10 (for the contract the other desktops keep).
**Port from:** none in Flutter's embedder (plugins do this); the contract is Glutter's §8.7.
**Files:** `internal/platform/macos/` (`dnd.go` plain Go, `dnd_darwin.go`).
**Tasks:**
1. `NSDraggingDestination` on the view: enter, update with the position, exit, perform; the pasteboard's file URLs, URLs and strings to `DropEvent`; the operation the app accepts.
2. `StartDrag`: an `NSDraggingSession` with `NSPasteboardItem`s and the drag image from the data, the end reported to the app.
**Tests:** the conversion of pasteboard types to `DropEvent` (one file, several, a URL, text, a type the app does not take).
**Display tests:** a drag simulated through the destination protocol delivers the files to the app; a `StartDrag` puts the items on the dragging pasteboard.
**Proof:** none.
**Manual checks:** drop files from Finder onto the gallery's drop page, drag text out of the app into TextEdit. Record the answers.

### 33.12 Tray, notifications, file dialogs and open URI
**Goal:** `examples/tray` and the services of `desktop` work on a Mac.
**Read:** SPEC §29.9, §8.9 (the contract of the services), §25.9.
**Port from:** none (Flutter leaves these to plugins).
**Files:** `internal/platform/macos/` (`tray_darwin.go`, `notify_darwin.go`, `filedialog_darwin.go`, `openuri_darwin.go`, plain-Go `filters.go`), `desktop` if a doc comment changes.
**Tasks:**
1. The tray (`NSStatusItem`, template image, the menu, the click), removed when the app ends.
2. Notifications through `UNUserNotificationCenter` with the authorization, the actions as categories and the response; `NotificationsUnavailable` without a bundle.
3. File dialogs (`NSOpenPanel`, `NSSavePanel`) with the filters as `UTType`s, multiple selection, folders, the default name and folder, run with `beginWithCompletionHandler:` so the UI keeps drawing.
4. Open URI with `NSWorkspace`.
**Tests:** the filter conversion (extensions, MIME types, "all files"); the tray menu conversion; the notification request built from `desktop.Notification`.
**Display tests:** the tray item exists in `NSStatusBar` with its menu; a file dialog opened by the test is answered by the test through the panel's `ok:` and returns the file; without a bundle `Notify` fails with the tag.
**Proof:** C (user desktop), `33.12-macos-tray.png`: the owner runs `examples/tray` and saves a screenshot of the menu bar with its icon and menu open.
**Manual checks:** the tray icon in light and dark menu bars, a notification from the bundled tray app (after 33.15, or with a bundle made by hand) with its button, the file dialogs from the gallery, opening a link. Record the answers.

### 33.13 Accessibility
**Goal:** VoiceOver reads and drives the gallery: roles, labels, values, actions, text fields, focus and the changes.
**Read:** SPEC §29.10, §25.11, §8.10, §11 (semantics).
**Port from:** `AccessibilityBridgeMac.mm`, `FlutterPlatformNodeDelegateMac.mm`, `FlutterTextInputSemanticsObject.mm`; `third_party/accessibility/ax/platform/ax_platform_node_mac.mm` (`AXPlatformNodeCocoa`) and what it uses.
**Files:** `internal/platform/macos/a11y/` (plain-Go model and the `_darwin.go` element class), the shared model with `internal/platform/windows/uia` where it is the same code, moved to `internal/platform/axmodel` if both need it.
**Tasks:**
1. The element class (one Go-made `NSAccessibilityElement` subclass) and the tree from the semantics updates, with stable ids.
2. Roles, labels, values, hints, states, the actions (press, increment, decrement, scroll, show menu), text fields (value, selected range, the insertion point, `AXSelectedTextChanged`).
3. The notifications: focus, value, layout, the announcements of the framework.
**Tests:** the role and action tables against Chromium's; the tree updates (insert, remove, move a node) give the right notifications.
**Display tests:** the tree read back through the view's `accessibilityChildren` matches the gallery's semantics; `accessibilityPerformPress` on a button presses it; a text field's value and selection are readable and settable.
**Proof:** none.
**Manual checks:** VoiceOver (`Cmd+F5`) through the gallery: buttons, switches, sliders, a text field (typing and moving the caret), a list, a dialog; the Accessibility Inspector on the same. Record the answers.

### 33.14 Gamepads and audio
**Goal:** pads and audio streams work on a Mac with the APIs of 1.11.
**Read:** SPEC §29.11, §28.2, §28.3, §28.8, D32.
**Port from:** SDL 3's `src/joystick/darwin/SDL_iokitjoystick.c`, `src/hidapi/mac/hid.c` (for the HID transport), `src/audio/coreaudio/SDL_coreaudio.m`; the SDL-name rule applies.
**Files:** `internal/platform/macos/iokit/` (the `Gamepads` backend and the HID `Transport`), `internal/platform/darwin/coreaudio/` (the `Audio` backend, shared with iOS from 35.10), their plain-Go parts and tests.
**Tasks:**
1. The IOKit HID manager on the main run loop, matching and removal, raw reports to `internal/gamepadhid` and the mapping table, output reports for rumble and lights.
2. Core Audio: `AudioQueue` output and capture at the stream's format, the device list and its changes, the default device following the system's, `CoreAudioFailed`.
**Tests:** the HID value decoding (tables of reports); the Core Audio format conversion (`AudioStreamBasicDescription` from `audio` formats, with its layout test); the device-change state machine over a fake.
**Display tests:** (tag `glutter_audio` too) a stream plays a sine into the default output and its callback keeps time; the HID manager starts and stops with no pad.
**Proof:** none.
**Manual checks:** an Xbox, a DualSense and a Switch Pro pad over Bluetooth and USB in `game3d` and the gallery's pad page, with rumble; sound out of the speakers and headphones while switching between them; the microphone of the bundled app. Record the answers.

### 33.15 `glutter-macos`, every example, performance and memory
**Goal:** an app is packaged as a signed `.app` (universal if asked), every example runs on a Mac, the performance targets of §15 are measured, and a long run does not grow.
**Read:** SPEC §29.1, §29.13, §15 (all), §19.
**Port from:** none.
**Files:** `cmd/glutter-macos/`, `internal/mactool/`, `examples/*` (fixes only), `examples/macos_test.go` (`glutter_display`), `docs/MANUAL-CHECKS.md`, `docs/PERFORMANCE.md`, the leak tests of the darwin packages.
**Tasks:**
1. `glutter-macos build|run|shot|perf` as SPEC §29.1 says: the plist, the `.icns` writer, the fat Mach-O writer, ad-hoc signing with the entitlements, the bundled run.
2. `TestEveryExampleDrawsItsFirstFrameOnMacOS`: each example bundled and run with `GLUTTER_SCREENSHOT`, its frame not empty.
3. The §15 measurements on the Mac (cold start, frame times of the gallery and the scrolling benchmark, memory) into `docs/PERFORMANCE.md`; the autorelease and C-block counts in the memory tests of `internal/platform/macos` and `internal/gpu/metal` (`LEAKTEST_SCALE` soak of open and close windows, resizes, IME sessions).
4. `docs/MANUAL-CHECKS.md` gets the section of M33 from the manual checks of 33.2 to 33.14.
**Tests:** `internal/mactool`: the plist (keys, escaping), the `.icns` (the sizes and the header, read back), the fat Mach-O (read back by `debug/macho`), the bundle layout.
**Display tests:** every example's first frame; `codesign --verify` passes on a built bundle.
**Proof:** G, `33.15-macos-examples.png` is not one image: the step saves `33.15-macos-<example>.png` for `counter`, `gallery`, `editor`, `svg`, `cad` and `game3d`.
**Manual checks:** the bundled gallery opened from Finder (Gatekeeper's warning for an ad-hoc signed app is expected), its Dock icon and name. Record the answers.

### 33.16 Release 1.13
**Goal:** macOS is documented and released.
**Read:** SPEC §29, §18; `docs/GUIDE.md`; `README.md`.
**Files:** `README.md`, `docs/GUIDE.md` (building and signing for macOS, notarization by the owner), `docs/SPEC.md` (§29's "Decided in step …" notes are complete), `NOTICE` (Chromium's code for NSAccessibility if new files were ported), `docs/IMPLEMENTED.md`.
**Tasks:**
1. The README's platform table and the guide's macOS chapter.
2. The checks "On a Mac" all pass; the owner runs rule 8 on the Linux machine (SPEC §21) and its result is recorded; a failure there is fixed before the release.
3. The release tag `v1.13.0` and the milestone published (rule 12).
**Proof:** none.

## M34: Cupertino (1.14)

The owner asked on 2026-11-09 for "the macOS and iOS theme": Flutter's `cupertino` library, ported as the package `cupertino` (D37, SPEC §31). It is plain Go over `widgets`, so every step is tested on any host with `gluttertest` and goldens drawn by `soft`; the visible steps add pages to `examples/cupertino`, shown on macOS with proof method G. The tests are ported from `packages/flutter/test/cupertino`. Step order: the foundation (34.1), navigation (34.2, 34.3), controls (34.4), text (34.5), overlays (34.6), pickers (34.7), lists and forms (34.8), material's adaptive widgets (34.9), the example, performance and the release (34.10).

### 34.1 The package, colors, theme, icons and localizations
**Goal:** `cupertino` exists, re-exports `widgets`, and has the colors, the theme, the text theme, the icons and the localizations that every other Cupertino widget needs.
**Read:** SPEC §31 (all), §12 (all), §12.11, D37.
**Port from:** `cupertino/colors.dart`, `constants.dart`, `icons.dart`, `icon_theme_data.dart`, `interface_level.dart`, `theme.dart`, `text_theme.dart`, `localizations.dart`, `debug.dart`; the `cupertino_icons` package (its font and its code point map, fetched by `scripts/fetch-reference.sh` at a pinned version).
**Files:** `cupertino/` (`doc.go`, the files above, `widgets_reexport_gen.go`), `cupertino/fonts/CupertinoIcons.ttf`, `third_party/cupertino_icons/LICENSE`, `NOTICE`, `cmd/glutter-gen/internal/reexport` (a second target), `cmd/glutter-gen/internal/icons` (`-cupertino`), `scripts/fetch-reference.sh`, `internal/text` or `internal/engine` (the `CupertinoSystemText` and `CupertinoSystemDisplay` family names, SPEC §31.2).
**Tasks:**
1. List the files of `lib/src/cupertino` at the pinned commit and fix SPEC §31.1 and this milestone where they differ.
2. The re-export of `widgets` (generated, as `material`'s), and `glutter-gen apicheck` covering the package.
3. Colors with `CupertinoDynamicColor.resolve` (brightness, high contrast, interface level), the theme and its inheritance (`CupertinoTheme.of`, `NoDefaultCupertinoThemeData`, `resolveFrom`), the text theme with Flutter's styles, `CupertinoIcons` with the bundled font, `DefaultCupertinoLocalizations` (English).
4. The system family names of SPEC §31.2 (Core Text on macOS from 33.6; the default family elsewhere).
**Tests:** `colors_test.dart`, `theme_test.dart`, `text_theme_test.dart`, `icon_theme_data_test.dart`, `localizations_test.dart`, `interface_level_test.dart` (the relevant cases as table tests); the icon map is complete; the font is linked only when an icon is used (`go list`-based test of a program without icons).
**Proof:** A, `34.1-cupertino-colors.png`: a scene of the system colors in light, dark and high contrast, and a row of icons.

### 34.2 `CupertinoApp`, routes and page transitions
**Goal:** a Cupertino app with Cupertino routes: the parallax page transition with the back swipe, full-screen dialogs, modal popups and sheets.
**Read:** SPEC §31.1, §31.6, §11.1 (the navigator).
**Port from:** `cupertino/app.dart`, `route.dart`, `sheet.dart`, `page_scaffold.dart`.
**Files:** `cupertino/` (those files), `examples/cupertino/` (its first form).
**Tasks:** the app and the router form; `CupertinoPageRoute` and `CupertinoPageTransition` (the parallax, the shadow, the back swipe gesture from the left edge and its fling), the full-screen dialog transition, `CupertinoModalPopupRoute` and `showCupertinoModalPopup`, `CupertinoDialogRoute` and `showCupertinoDialog`, `CupertinoSheetRoute`, `CupertinoPageScaffold`.
**Tests:** `app_test.dart`, `route_test.dart`, `sheet_test.dart`, `scaffold_test.dart` (the relevant cases); goldens of the transition at 0.3 and 0.7 and of a sheet.
**Proof:** G, `34.2-cupertino-route.png`: `examples/cupertino` in the middle of a back swipe (`GLUTTER_DEV_EVENTS`).

### 34.3 Navigation bars and tabs
**Goal:** the navigation bar, the large-title sliver bar that collapses as it scrolls, the transitions between the bars of two routes, and the tab bar and tab scaffold.
**Read:** SPEC §31.1, §31.5.
**Port from:** `cupertino/nav_bar.dart`, `bottom_tab_bar.dart`, `tab_scaffold.dart`, `tab_view.dart`, and, because the back button and the Cancel button of the bars are `CupertinoButton`s, `button.dart` (with `CupertinoButtonSize` and the maps of `constants.dart`) and `cupertino_focus_halo.dart` (moved here from step 34.4; their tests, `button_test.dart` and `cupertino_focus_halo_test.dart`, are ported here too).
**Files:** `cupertino/` (those files), `examples/cupertino/`.
**Tasks:** `CupertinoButton` (plain, tinted, filled), `CupertinoFocusHalo`, `CupertinoNavigationBar` (with the middle, the leading back button and its label), `CupertinoSliverNavigationBar` (the large title, the search field form if the pinned commit has it), the hero-like flight of the bars between routes, `CupertinoTabBar`, `CupertinoTabScaffold`, `CupertinoTabController`, `CupertinoTabView` (a navigator per tab).
**Tests:** `nav_bar_test.dart`, `nav_bar_transition_test.dart`, `bottom_tab_bar_test.dart`, `tab_scaffold_test.dart`, `tab_test.dart` (the relevant cases); goldens of the large title expanded and collapsed and of the transition in flight.
**Proof:** G, `34.3-cupertino-tabs.png`: the example's tab scaffold with a large title.

### 34.4 Buttons and controls
**Goal:** the Cupertino switch, checkbox, radio, slider, activity indicator and the two segmented controls.
**Read:** SPEC §31.1.
**Port from:** `cupertino/switch.dart`, `checkbox.dart`, `radio.dart`, `slider.dart`, `activity_indicator.dart`, `segmented_control.dart`, `sliding_segmented_control.dart`, `thumb_painter.dart` (`button.dart` and `cupertino_focus_halo.dart` were done in step 34.3).
**Files:** `cupertino/` (those files), `examples/cupertino/`.
**Tasks:** each widget with its states, its haptic feedback calls (on platforms that have them), its semantics and its keyboard behavior on the desktop.
**Tests:** the test files of each (the relevant cases); goldens of each in light and dark, enabled and disabled.
**Proof:** G, `34.4-cupertino-controls.png`.

### 34.5 Text fields and text selection
**Goal:** Cupertino text fields and the Cupertino text selection on iOS and macOS: handles, toolbars, magnifier and the spell check toolbar.
**Read:** SPEC §31.1, §31.6, §11 (text editing), §12.10 (the text selection rows).
**Port from:** `cupertino/text_field.dart`, `search_field.dart`, `text_selection.dart`, `text_selection_toolbar.dart`, `text_selection_toolbar_button.dart`, `desktop_text_selection.dart`, `desktop_text_selection_toolbar.dart`, `desktop_text_selection_toolbar_button.dart`, `adaptive_text_selection_toolbar.dart`, `magnifier.dart`, `spell_check_suggestions_toolbar.dart`.
**Files:** `cupertino/` (those files), `examples/cupertino/`.
**Tasks:** `CupertinoTextField` (the placeholder, the clear button, the prefix and suffix, the iOS caret and selection behavior), `CupertinoSearchTextField`, `cupertinoTextSelectionControls` and the desktop ones, the toolbars with their paging, `CupertinoTextMagnifier`, the spell check suggestions toolbar.
**Tests:** the test files of each (the relevant cases, including the iOS selection gestures of `text_field_test.dart` under `TargetPlatformIOS` and the macOS ones under `TargetPlatformMacOS`); goldens of the toolbar and the magnifier.
**Proof:** G, `34.5-cupertino-text.png`: a field with a selection and the toolbar.

### 34.6 Dialogs, action sheets and context menus
**Goal:** alert dialogs, action sheets, the popup surface and the context menu with its preview.
**Read:** SPEC §31.1.
**Port from:** `cupertino/dialog.dart`, `context_menu.dart`, `context_menu_action.dart`, `menu_anchor.dart` (`CupertinoMenuAnchor`, `CupertinoMenuItem`, `CupertinoMenuDivider`: 3040 lines, which the pinned commit has and §31.1 did not list; the test is `menu_anchor_test.dart`; it is the last piece of the step and the largest one).
**Files:** `cupertino/` (those files), `examples/cupertino/`.
**Tasks:** `CupertinoAlertDialog`, `CupertinoDialogAction`, `CupertinoActionSheet`, `CupertinoActionSheetAction`, `CupertinoPopupSurface` (the blur), `CupertinoContextMenu` (the long press, the preview's lift, the actions) and `CupertinoContextMenuAction`.
**Tests:** `dialog_test.dart`, `action_sheet_test.dart`, `context_menu_test.dart`, `context_menu_action_test.dart` (the relevant cases); goldens.
**Proof:** G, `34.6-cupertino-dialogs.png`: an action sheet over the example.

### 34.7 Pickers
**Goal:** the wheel picker, the date picker in its modes and the timer picker.
**Read:** SPEC §31.1, §31.5, §11.1 (`ListWheelScrollView`).
**Port from:** `cupertino/picker.dart`, `date_picker.dart`.
**Files:** `cupertino/` (those files), `examples/cupertino/`.
**Tasks:** `CupertinoPicker` (the magnifier, the selection overlay, looping), `CupertinoDatePicker` (time, date, date and time, month and year; the English formats of the localizations), `CupertinoTimerPicker`.
**Tests:** `picker_test.dart`, `date_picker_test.dart` (the relevant cases); goldens.
**Proof:** G, `34.7-cupertino-pickers.png`.

### 34.8 Lists, forms, refresh and scrollbar
**Goal:** list and form sections, list tiles, the expansion tile, the pull-to-refresh sliver and the Cupertino scrollbar.
**Read:** SPEC §31.1.
**Port from:** `cupertino/list_section.dart`, `list_tile.dart`, `form_section.dart`, `form_row.dart`, `text_form_field_row.dart` (moved here from step 34.5, which has no `CupertinoFormRow` to build it on), `expansion_tile.dart` (present at the pinned commit), `refresh.dart`, `scrollbar.dart`.
**Files:** `cupertino/` (those files), `examples/cupertino/`.
**Tasks:** each widget with its inset-grouped and base forms, the refresh control's states and its indicator, the scrollbar's thickness and the drag of its thumb.
**Tests:** the test files of each (the relevant cases); goldens.
**Proof:** G, `34.8-cupertino-lists.png`: a settings-like page of inset-grouped sections.

### 34.9 Material's adaptive widgets
**Goal:** `material` picks Cupertino where Flutter does, and the deviations that existed for want of a Cupertino library are gone.
**Read:** SPEC §31.3, §31.6, §12.10 (every row that says "Glutter has no Cupertino library").
**Port from:** the adaptive constructors and the platform branches in `material/switch.dart`, `checkbox.dart`, `radio.dart`, `slider.dart`, `progress_indicator.dart`, `refresh_indicator.dart`, `dialog.dart`, `scrollbar.dart`, `list_tile.dart`, `text_field.dart`, `selectable_text.dart`, `magnifier.dart`, `page_transitions_theme.dart`, `theme.dart` (`MaterialBasedCupertinoThemeData`), `adaptive_text_selection_toolbar.dart`, `text_selection.dart`.
**Files:** the `material` files that have the deviations (found with `grep -rn "no Cupertino" material`), their tests, SPEC §12.10.
**Tasks:** remove each deviation, port the branch, change the tests that expected the Material widget on iOS and macOS back to Flutter's expectations, and remove the §12.10 rows.
**Tests:** the iOS and macOS cases of the material tests that were left out for want of Cupertino (each file's header comment names them).
**Proof:** G, `34.9-material-adaptive-macos.png`: `examples/gallery` on macOS with an adaptive switch and dialog.

### 34.10 `examples/cupertino`, performance, memory and release 1.14
**Goal:** the Cupertino gallery is complete and runs on every platform of 1.13, the targets of §31.5 are met, and 1.14 is released.
**Read:** SPEC §31.4, §31.5, §15, §19.
**Files:** `examples/cupertino/`, `cupertino` benchmarks and leak tests, `docs/PERFORMANCE.md`, `README.md`, `docs/GUIDE.md` (a Cupertino chapter), `docs/IMPLEMENTED.md`.
**Tasks:** the example's last pages and its dark mode switch; the benchmarks of the transition, the collapsing bar and the picker; the memory tests; the guide; on a Mac, the example on macOS and in the browser; the owner's run of rule 8 on Linux (the example under Wine and on the emulator included); the release tag `v1.14.0` and the milestone published.
**Proof:** G, `34.10-cupertino-gallery-macos.png`; D, `34.10-cupertino-gallery-web.png` (Chromium).

## M35: iOS (1.15)

iOS after Cupertino (D38). It needs Xcode (the full app, not only the Command Line Tools): **M35 starts only when `xcode-select -p` points into `Xcode.app` and an iOS Simulator runtime is installed**; step 35.1 stops and asks the owner otherwise, with the commands (`xcode-select -s /Applications/Xcode.app`, `xcodebuild -downloadPlatform iOS`). Running on a device needs the owner's Apple developer team: the steps' manual checks on a device say so, and the automated tests use the Simulator only (SPEC §30.11). The steps that render or take input list **Simulator tests** (`go test -p 1 -tags glutter_ios <packages>`) and a **Proof** of method H.

### 35.1 iOS groundwork and `glutter-ios`
**Goal:** the module builds and vets for iOS, a Go program becomes an `.app` that runs in the Simulator, and the Simulator tests have their harness.
**Read:** SPEC §30 (introduction, "Build tags"), §30.1, §30.11, D35, D36, §24.1 (how Android's cgo is fenced), §29.2.
**Port from:** none.
**Files:** `internal/engine/backends_ios.go`, `foundation/host_ios.go`, `internal/platform/ios/` (`doc.go`, `main_ios.go` with the cgo entry), `cmd/glutter-ios/`, `internal/iostool/`, `internal/iostest/`, `scripts/check-ios.sh`, `.gitignore` (`.ios-test/`), `cmd/glutter-gen/internal/errcheck` (the `ios/arm64` pass), CLAUDE.md lines through the manager.
**Tasks:**
1. Check Xcode and the Simulator runtime (stop and ask otherwise).
2. `GOOS=ios` builds and vets for the device and the Simulator (`scripts/check-ios.sh`); the macOS-only files carry `!ios`; `backends_ios.go` fails with `BackendUnavailable` until 35.2.
3. The cgo entry of SPEC §30.2 in `main_ios.go` (`UIApplicationMain` with the Go-made delegate classes), and nothing else in C.
4. `glutter-ios build|run|shot` (SPEC §30.1) for the Simulator; a device build with `-team` and `-profile` (checked by building only).
5. `internal/iostest`: the private device set in `.ios-test/devices`, an iPhone and an iPad created on first use, boot, install, launch, log, screenshot, shutdown, `Leftovers`.
**Tests:** `go list -deps` for `GOOS=ios` has no package of the other platforms; the plist and bundle layout of `internal/iostool`; the `simctl` command lines over a fake runner.
**Simulator tests:** a tiny app built by the test starts in the Simulator and its log line arrives; nothing stays booted.
**Proof:** none.

### 35.2 The scene, the view and frames with `soft`
**Goal:** `examples/counter` shows its first frame in the Simulator, drawn by `soft`, with the safe area, rotation and the lifecycle.
**Read:** SPEC §30.2, §30.3, §30.8, §29.3, §29.5 (the IOSurface target), §13.
**Port from:** `FlutterViewController.mm` (iOS: `viewDidLayoutSubviews`, `viewSafeAreaInsetsDidChange`, the keyboard frame notifications, `surfaceUpdated`), `FlutterView.mm`, `vsync_waiter_ios.mm`, `FlutterAppDelegate.mm`, `FlutterSceneDelegate.mm`, `FlutterSceneLifeCycle.mm` (if present).
**Files:** `internal/platform/ios/` (`platform_ios.go`, `scene_ios.go`, `view_ios.go`, `displaylink_ios.go`, plain-Go `metrics.go`, `lifecycle.go`), `internal/engine/backends_ios.go`.
**Tasks:** the app and scene delegates, the view controller and the `GlutterView`, `Post` and timers (shared with macOS through `internal/platform/darwin`), the `CADisplayLink` with the frame rate range, `ViewMetrics` with the safe area and the keyboard insets, rotation and `SetPreferredOrientations`, the lifecycle of SPEC §30.8, frames stopped in the background, `soft` through the IOSurface target.
**Tests:** the metrics conversion (the notch, the home indicator, a rotation, the keyboard frame in each orientation); the lifecycle mapping.
**Simulator tests:** the counter's first frame (self-capture); a rotation gives new metrics; the app sent to the background asks for no frame and comes back.
**Proof:** H, `35.2-ios-counter-soft.png` (iPhone).

### 35.3 Metal on iOS
**Goal:** `metal` draws on iOS (the Simulator and devices), with no GPU work in the background.
**Read:** SPEC §29.5, §30.2 ("Background").
**Files:** `internal/gpu/metal/` (the files become `darwin` and get the iOS differences: no managed memory, the Simulator's limits), `internal/engine/backends_ios.go`.
**Tasks:** `metal` on iOS with `auto` = `metal` then `soft`; the Simulator's Metal limits handled (or written in SPEC §30 as known differences); the wait for the last command buffer at the background transition.
**Simulator tests:** the `internal/gpu` goldens drawn by `metal` match `soft` within the tolerance on the Simulator; a background transition during an animation commits no command buffer after `sceneDidEnterBackground:` returns.
**Proof:** H, `35.3-ios-gallery-metal.png`.
**Manual checks:** on a device (with the owner's team): the gallery at 120 Hz on a ProMotion iPhone or iPad. Record the answers.

### 35.4 Touch, the Pencil, the pointer and hardware keys
**Goal:** input on iOS as Flutter's embedder delivers it.
**Read:** SPEC §30.4, §8.5.
**Port from:** `FlutterViewController.mm` (iOS: `touchesBegan:`…, `dispatchTouches:`, the hover and scroll recognizers, `pressesBegan:`), `FlutterKeyboardManager.mm`, `FlutterEmbedderKeyResponder.mm` (iOS), `KeyCodeMap.g.mm` (iOS) and the iOS data of `gen_keycodes`.
**Files:** `internal/platform/ios/` (`touch.go`, `pencil.go`, `pointer_ios.go`, `keyboard.go`, `keymap_gen.go`), `cmd/glutter-gen/internal/keys` (`-ios-out`).
**Tasks:** touches with stable ids and coalesced samples, the Pencil's values and hover, the iPad pointer's hover and scroll as pan/zoom, pinch and rotate, hardware key events and the iOS tables; `GLUTTER_DEV_EVENTS` (taps and drags through the Simulator's input, keys through the responder).
**Tests:** the cases of the iOS `FlutterViewControllerTest.mm` and `FlutterEmbedderKeyResponderTest.mm` that are about the conversions, as table tests.
**Simulator tests:** taps on the counter count; a drag scrolls `examples/scrolling` and bounces at the end; hardware keys typed into a field.
**Proof:** H, `35.4-ios-scrolling.png`.
**Manual checks:** on a device: multi-touch in `InteractiveViewer`, the Pencil's pressure and hover on an iPad, a trackpad and a Magic Keyboard on an iPad. Record the answers.

### 35.5 Text input and the soft keyboard
**Goal:** text fields take text from the soft keyboard and from IMEs, with the keyboard's type, the insets and autocorrection.
**Read:** SPEC §30.5, §30.3 (the keyboard insets), §8.6, §11.
**Port from:** `FlutterTextInputPlugin.mm` (`FlutterTextInputView`, `FlutterTextPosition`, `FlutterTextRange`, the configuration), `FlutterTextInputDelegate.h`.
**Files:** `internal/platform/ios/` (`textinput.go` plain Go, `textinput_ios.go`).
**Tasks:** the `UITextInput` view of SPEC §30.5, the configuration (keyboard type, return key, capitalization, autocorrect, smart punctuation, secure entry, content type), show and hide, the composing text of IMEs, the floating cursor, the keyboard insets animated.
**Tests:** the ranges and positions (UTF-16 offsets, emoji, marked text), the configuration conversion; the relevant cases of `FlutterTextInputPluginTest.mm`.
**Simulator tests:** a field focused shows the keyboard and the view's insets grow; text typed through the Simulator's keyboard reaches the field; a scripted marked-text sequence (Japanese) composes and commits.
**Proof:** H with `-screen`, `35.5-ios-editor-keyboard.png`: `examples/editor` with the soft keyboard up.
**Manual checks:** on a device: the QWERTY keyboard with autocorrection and suggestions, Japanese and Chinese input, dictation, the space-bar cursor, a password field with AutoFill. Record the answers.

### 35.6 System UI and services
**Goal:** status bar style, orientations, haptics, the clipboard, open URL, notifications and spell check on iOS.
**Read:** SPEC §30.3 ("System UI"), §30.6.
**Port from:** `FlutterPlatformPlugin.mm` (system chrome, haptics, clipboard, `SystemSound`), `FlutterSpellCheckPlugin.mm`.
**Files:** `internal/platform/ios/` (`systemui_ios.go`, `haptics_ios.go`, `pasteboard_ios.go`, `services_ios.go`, `spellcheck_ios.go`).
**Tasks:** each service of SPEC §30.3 and §30.6, with the clipboard asynchronous (the paste prompt) and `FileChooserUnavailable` for the file dialogs.
**Tests:** the conversions (overlay style, orientation masks, haptic kinds); the spell check result conversion.
**Simulator tests:** copy and paste between the app and the test (`simctl pbcopy`/`pbpaste`), a misspelled word underlined, the status bar style changes with the app's.
**Proof:** H with `-screen`, `35.6-ios-gallery-statusbar.png`.
**Manual checks:** on a device: haptics of each kind, the paste prompt, a notification with an action. Record the answers.

### 35.7 VoiceOver, Dynamic Type and the settings
**Goal:** VoiceOver reads and drives the gallery, and the app follows Dynamic Type and the accessibility settings.
**Read:** SPEC §30.7, §29.10.
**Port from:** `accessibility_bridge.mm`, `SemanticsObject.mm`, `SemanticsObjectTest.mm`, `accessibility_bridge_test.mm`; the settings code of `FlutterViewController.mm` (`onUserSettingsChanged`, `textScaleFactor`, `_platformBrightness`).
**Files:** `internal/platform/ios/a11y/`, `internal/platform/ios/settings_ios.go`.
**Tasks:** the elements and containers, traits, actions, scrolling, announcements and screen changes; the settings of SPEC §30.7 with the Dynamic Type scale.
**Tests:** the trait and action tables; the tree updates; the content size category to text scale table (iOS 17's nonlinear scale).
**Simulator tests:** the accessibility tree read back from the view (`accessibilityElements`) matches the gallery's semantics; a Dynamic Type change (`simctl ui <device> content_size`) gives a new text scale; dark mode (`simctl ui appearance dark`) gives the brightness.
**Proof:** H, `35.7-ios-gallery-largetext.png`: the gallery at the largest accessibility size.
**Manual checks:** on a device: VoiceOver through the gallery, the rotor, three-finger scrolling. Record the answers.

### 35.8 Gamepads, audio and Core Motion
**Goal:** pads, audio streams and the motion sensors on iOS with the APIs of 1.11.
**Read:** SPEC §30.9, §28.2 to §28.4.
**Port from:** SDL 3's `src/joystick/apple/SDL_mfijoystick.m`, `src/audio/coreaudio/SDL_coreaudio.m` (the iOS session parts), `src/sensor/coremotion/SDL_coremotionsensor.m`; the SDL-name rule applies.
**Files:** `internal/platform/ios/` (`gamecontroller_ios.go`, `audiosession_ios.go`, `coremotion_ios.go`), `internal/platform/darwin/coreaudio` (shared).
**Tasks:** the Game Controller backend with rumble and lights, Core Audio with the session and interruptions, Core Motion at the asked rate.
**Tests:** the controller element mapping to the standard layout; the session state machine (interruption begin and end, a route change); the sensor conversion.
**Simulator tests:** a stream plays (the Simulator's audio output) and keeps time; Core Motion reports unavailable sensors as the Simulator does, with the tag.
**Proof:** none.
**Manual checks:** on a device: a pad in `game3d`, sound with a call interrupting it, the accelerometer in the sensors page. Record the answers.

### 35.9 Every example on iOS, performance, memory and release 1.15
**Goal:** every example but `multiwindow` and `tray` runs on the Simulator, the iOS performance and memory are measured, and 1.15 is released.
**Read:** SPEC §30.10, §30.11, §15, §19.
**Files:** `examples/ios_test.go` (`glutter_ios`), `examples/*` (fixes only), `docs/PERFORMANCE.md`, `docs/MANUAL-CHECKS.md` (the iOS section), `README.md`, `docs/GUIDE.md` (an iOS chapter: Xcode, the Simulator, signing for a device), `docs/IMPLEMENTED.md`.
**Tasks:** `TestEveryExampleDrawsItsFirstFrameOnIOS`; the framework's iOS behaviors checked on the Simulator (bouncing, the back swipe, the selection handles and magnifier); the cold start and frame times on the Simulator (recorded as such) and on a device (the owner's numbers); the memory tests; the guide; the owner's run of rule 8 on Linux; the release tag `v1.15.0` and the milestone published.
**Proof:** H, `35.9-ios-<example>.png` for `counter`, `gallery`, `cupertino`, `editor` and `game3d`, on the iPhone, and `35.9-ios-gallery-ipad.png`.
**Manual checks:** on a device: the whole iOS section of `docs/MANUAL-CHECKS.md`.

## M36: Fixes (1.15.1)

Fixes found after M35, one step each. A fix step that closes a patch version is tagged `step-<id>` and `v1.15.1` on its commit (CLAUDE.md, "Tags"). 1.13.0 to 1.15.0 are not tagged yet (they wait for the owner's run of rule 8 on Linux), so the owner may fold 36.1 into 1.15.0 by tagging `v1.15.0` on the commit of `step-36.1`; the step's work is the same.

### 36.1 Gamepads start only when they are wanted, and can be turned off
**Goal:** an app can turn the gamepad service off (no goroutine, no watch on `/dev/input`, no device opened, nothing written to a pad), and an app that does not use package `gamepad` no longer wakes the HID drivers and force feedback of the pads on the machine.
**Why:** the owner asked on 2026-11-10 why the evdev service of the gamepads runs in every app and cannot be disabled. Found on 2026-11-10:
- `internal/engine/engine.go` calls `h.startGamepads()` for every window of every app, after the framework starts (`internal/engine/gamepads.go`). Its comment says it is on purpose: the pads make key events (SPEC §28.2, "Pads as keys", the owner's choice of 2026-11-05), so every app has focus traversal with a pad "whether or not the app uses package gamepad". `gamepad.ForBinding` only fetches the manager that is already there.
- There is no switch for it. `engine.Config` and `widgets.RunAppOpts` have no field, and no environment variable stops it: `GLUTTER_GAMEPAD_HID=0` turns off only the HID drivers (Linux, Windows), and `Gamepads.SetKeyEvents(false)` turns off only the key events, at run time, in an app whose service already runs.
- On Linux each app therefore creates an epoll and an inotify watch on `/dev/input` (or looks at the directory every two seconds when inotify is not there), runs a goroutine, reads the sysfs of every event node, and opens every joystick; a pad with force feedback is opened for writing; and for a PlayStation 4 or 5, Switch Pro or Xbox One pad over Bluetooth it opens `/dev/hidraw*` and starts a driver that **writes to the pad** (the enhanced mode and the light bar, the Switch handshake, a rumble report every two seconds). Every Glutter app on a machine reconfigures the pads, and two apps fight over one.
- The same call starts the backends of Windows (XInput and Raw Input, with the HID drivers), macOS, iOS, Android and the web.
**Read:** SPEC §28.2 ("Pads as keys", "Decided in step 31.1" to "31.3"), §12.10, §13; `internal/engine/gamepads.go`, `internal/engine/engine.go`, `internal/pads/pads.go` (`Manager.Start`, `Host`), `gamepad/gamepad.go` (`ForBinding`, `SetKeyEvents`), `internal/platform/gamepads.go` (the interface), `internal/platform/linux/evdev/service_linux.go` (`Start`, `newRun`) and `hid_linux.go` (`tryHID`), `internal/platform/windows/gamepads_windows.go`, the macOS, iOS and Android gamepad services.
**Port from:** none.
**Files:** `internal/engine` (`Config.Gamepads`, `gamepads.go`), `widgets/run_app.go` (`RunAppOpts.Gamepads`), `internal/pads` (`Host.UsePads`, a manager that starts its extras on demand), `gamepad/gamepad.go`, `internal/platform` (an optional interface for the extras), the evdev and Windows services, `gluttertest`, `internal/platform/fake`, `docs/SPEC.md`, `docs/GUIDE.md`, `README.md`, `docs/MANUAL-CHECKS.md`, `docs/IMPLEMENTED.md`.
**Tasks:**
1. **The mode.** `Gamepads` in `engine.Config` and `widgets.RunAppOpts`, a small enum with these values (the zero value is `GamepadsAuto`):
   - `GamepadsAuto`: as today for the keys, the service starts with the app, but it only **reads**: an event device is opened read only, no hidraw node is opened, no driver runs, nothing is written to a pad. The extras (HID drivers, force feedback, lights, trigger motors, touchpads, sensors) wake up when the app first uses package `gamepad` (task 3);
   - `GamepadsOnDemand`: nothing starts until the app first uses package `gamepad`; until then there are no pad key events;
   - `GamepadsOff`: the service never starts. `PadManager()` is nil, `gamepad.Available()` is false, `Pads()` is empty, there are no keys, nothing is opened, no goroutine and no watch exist, and the log says so once at Info level.
2. **The environment.** `GLUTTER_GAMEPADS` is `auto`, `ondemand` or `off` and overrides the option, so a user can turn the pads off for one run of any app, as `GLUTTER_RENDERER` overrides `Renderer`; another value is an error in the log and means `auto`. `GLUTTER_GAMEPAD_HID=0` keeps its meaning. `Gamepads.SetKeyEvents(false)` stays as it is.
3. **The first use.** `pads.Host` gains `UsePads()`; the first `gamepad.ForBinding` of a binding calls it. In `OnDemand` the engine starts the manager then (on the UI thread, with the pads that are there reported as connected); in `Auto` the manager asks the platform service to wake its extras through an optional interface (`platform.PadExtras`, `EnableExtras()`), which the Linux and Windows services implement (the pads already open are offered to the HID drivers and, for force feedback, reopened for writing; the Windows service starts its drivers) and the others ignore. A pad that has a driver is read through evdev, or Raw Input, until the extras are woken, and moves to its driver when they are. **Decided in the step:** it cannot keep its `PadID`: a pad read through its driver is a `Standard` pad with another layout and capabilities, so the handler is told it is removed and added again, once; `GamepadsOnDemand` has no such step because the service starts awake at the first use.
4. **Linux.** `evdev.Opts.Asleep` (the service of `NewServices` starts asleep): `tryHID` returns false, and the force-feedback open is read only with a descriptor opened for writing at the first rumble (`PadInfo.Rumble` says whether the user may write, by `access(2)`). `EnableExtras` tells the loop, which lets go of the pads that have a driver and looks at them again. Nothing in `newRun` changes for the `Off` mode because it is never called.
5. **The other backends.** Windows (no XInput polling goroutine and no Raw Input window for `Off` and for `OnDemand` before the first use, HID drivers as in 3), macOS and iOS (no `GCController` observers), Android (no `InputDevice` listener), the web (no `gamepadconnected` handler and no polling) all start through the same `Manager.Start`, so they follow the mode with no change of their own. A test per backend checks that nothing is registered (the platform fakes count their calls) for `Off`.
6. **The tags.** An unknown `GLUTTER_GAMEPADS` is logged, not an error of `Run`; no new tag is needed unless a step fails. If one is added, it has a route test (CLAUDE.md, errors).
7. **The documents.** SPEC §28.2 "Decided in step 36.1" says why the default stays `Auto` (the owner's choice of 2026-11-05 about keys) and what changed (the extras and the switches); §12.10 gains the row; `docs/GUIDE.md` has "Turning the pads off" with a `go` block (checked by the docs test) and the environment variable; `README.md` has "What is new in 1.15.1"; the Linux guide text on the udev rule says that the drivers wake only for an app that uses `gamepad`; `docs/MANUAL-CHECKS.md` has the 36.1 list.
8. The standard checks. Then merge, tag `step-36.1` and `v1.15.1` (held with the other release tags, see CLAUDE.md "Tags" and the owner's rule 8).
**Tests (table-driven):**
- the evdev service over the fake `/dev/input` and sysfs (the fake kernel counts calls): `Off` makes no `Start` call and no descriptor; `OnDemand` opens nothing before `UsePads`; `Auto` opens the nodes read only, never opens a hidraw node and never opens a device for writing before a rumble, whatever the pad;
- the first `gamepad.ForBinding` wakes the extras: a fake PlayStation 4 pad starts its driver once, is told removed and added once, and `Rumble` works afterwards; a second `ForBinding` wakes nothing again;
- the keys: `Auto` gives key events before any use of `gamepad`; `OnDemand` and `Off` give none; `SetKeyEvents` still works after the wake-up;
- the environment: each value, an unknown value (logged, means `auto`), the option overridden by the variable, `GLUTTER_GAMEPAD_HID=0` together with each mode;
- `Off`: `gamepad.Available()` is false and `Pads()`, `Rumble` and `AddMappings` do nothing and do not panic; the goroutine count after `Run` starts is the same as with no gamepad service (no leak);
- the Windows and Linux services' `EnableExtras` is safe to call twice and after `Stop`;
- `gluttertest`: `Tester` keeps its fake pads working in `Auto` and in `OnDemand`;
- the leak soak of step 31.11 passes in each mode, and `go test -race` passes.
**Proof:** none (no picture changes). Record in `docs/IMPLEMENTED.md` the `strace -f -e trace=openat,inotify_add_watch` of `examples/counter` on Linux before and after: before, `/dev/input` is watched and the event nodes opened; after, with `GLUTTER_GAMEPADS=off`, neither.
**Manual checks:** with a real PlayStation 4 or 5 pad on Bluetooth and a udev rule for hidraw: `examples/counter` leaves the light bar as the pad had it (it changed before); `examples/dev/pad-hid` and `game3d` still get the light, rumble and touchpad; `GLUTTER_GAMEPADS=off go run ./examples/game3d` has no pad and no keys from one; a pad moves focus in `examples/gallery` in `Auto`. Record the answers.

### 36.2 The Linux run: what the Mac could not check, and the release tags
**Goal:** the checks that need the Linux machine pass for everything since 1.12 (M33 to M36), the Linux tests of step 36.1 are run and fixed where they fail, and the releases 1.13.0, 1.14.0, 1.15.0 and 1.15.1 are tagged and published. This step is for the Linux machine: a Mac cannot do it.
**Why:** M33 to M36 were built on a Mac. The owner had the work pushed on 2026-11-10, before the Linux run, and asked for this step. What was not run there: the unit tests of `internal/platform/linux/evdev` (they have the `linux` build tag; 36.1 added `asleep_linux_test.go`, compiled and vetted with `GOOS=linux` but never executed, and its first version of the lazy open had a bug found only by reading), the Android pass of errcheck (no NDK), `scripts/test-windows.sh` and the Wine tests (no Wine), the Linux display, audio and browser tests, and `golangci-lint`.
**Read:** rule 8 of this file, CLAUDE.md ("Commands", "Tags"), `docs/MANUAL-CHECKS.md` (sections 35.9 and 36.1), the 36.1 entry of `docs/IMPLEMENTED.md`.
**Tasks:**
1. Pull `main` and its tags. `go build ./...`, `CGO_ENABLED=0 go build ./...`, `go vet ./...`, `gofmt -l .` and `golangci-lint run` are clean.
2. `go test -race ./...` on Linux. **First** `go test -race -count=1 ./internal/platform/linux/evdev ./internal/pads ./internal/engine ./gamepad`, which holds the code of 36.1 that has never run: a failure there is a bug of 36.1, fixed with a test in a commit on a branch `fix/step-36.2-<what>` (never a changed expectation without a reason in `IMPLEMENTED.md`).
3. The rest of rule 8: the Wayland and X11 display tests (`scripts/headless-wayland.sh`, `scripts/headless-x11.sh`, CLAUDE.md "Commands"), the audio tests (`scripts/headless-audio.sh`), the web checks (`scripts/test-wasm.sh`, `-tags glutter_browser`), the Android check and emulator tests (`scripts/check-android.sh`), `glutter-gen errcheck` without `-skip-android`, apicheck and uintptrcheck, `scripts/test-windows.sh` and the Wine tests, and the memory tests.
4. The 36.1 checks of `docs/MANUAL-CHECKS.md` that a Linux machine can do: the `strace` of `examples/counter` before (`git stash` or the commit `eaa5682`) and after, with `GLUTTER_GAMEPADS=off` and by default, recorded in `IMPLEMENTED.md`; and, with a real pad when there is one, items 2 to 5.
5. A failure that is not 36.1's is a bug of the step that caused it (`git log -S` finds it): it is fixed in a branch of its own with a test that fails before the fix, merged and tagged `step-36.2-<n>`.
6. **The release tags were made on 2026-11-10, before this run** (the owner needed the apps Emetos, Radio Tutor, Save Editor, English Tutor and Desktop Mirror to move to the new Glutter on macOS, and they pin released versions): `v1.13.0`, `v1.14.0`, `v1.15.0`, `v1.15.1` on the commits below, and `v1.16.0` on the last commit of M37 (SPEC D39 and the new `MediaQuery` and `AccessibilityFeatures` fields are a minor version). A tag is never moved: **a failure of this run is fixed in a patch version** (`v1.16.1` and on) with its own tag. What was to be tagged here, for the record:
   ```
   git tag -a v1.13.0 -m "Glutter 1.13: macOS" f466f2e23b8f977a47953499eb76e118b8b36450
   git tag -a v1.14.0 -m "Glutter 1.14: Cupertino" 386258b8272d9c38f45f6ea6bab06f048e82a00a
   git tag -a v1.15.0 -m "Glutter 1.15: iOS" eaa56822edb945ce5dd7a92caf066ade84cfa390
   git tag -a v1.15.1 -m "Glutter 1.15.1: gamepads on demand" 7b768c7
   git push --follow-tags origin main
   ```
   (Use the full hash of `step-36.1` for the last.) If a fix of task 5 changed what a version contains, tag the version on the commit that has the fix instead, and say so in `IMPLEMENTED.md`.
7. `docs/IMPLEMENTED.md` has the 36.2 entry with a Checks line written after the runs (what passed, what failed and was fixed, what was not run), and `docs/MANUAL-CHECKS.md` section 35.9 item 1 is marked done.
**Tests:** none new, unless a failure needs one.
**Proof:** none.
**Manual checks:** the pad checks of 36.1 items 2 to 5, and of 35.9, which need hardware; the answers are recorded in `docs/MANUAL-CHECKS.md` when known.

## M37: macOS and iOS gaps

The owner asked on 2026-11-10 to finish macOS and iOS support without stopping. Every step of M33 to M35 is done; what was left out is listed in the "Deviations and follow-ups" of their `docs/IMPLEMENTED.md` entries, and the owner chose from it the gaps to close (the others stay as they are: the accessibility settings, the Force Feedback rumble of macOS pads and the system's Chinese font). One step each.

### 37.1 The memory of a macOS (and iOS) app
**Goal:** find what the counter's memory on macOS is made of, and lower the part that Glutter owns, with a test that keeps it low.
**Why:** `docs/PERFORMANCE.md` listed the 193 MB resident memory of the counter on macOS as a target not met (exception 4) and left a measurement with `vmmap` open.
**Read:** SPEC §10, §15, D33; `docs/PERFORMANCE.md` ("macOS (step 33.15)"); `internal/text` (`parseFont`, `Collection.load`).
**Tasks:** (done in the step)
1. `footprint`, `vmmap -summary` and a heap profile of a release counter (a copy of the example that writes `pprof`'s heap after a collection).
2. Fix what the profile shows: `go-text`'s `font.NewFont` unpacked the 'gvar' deltas of every glyph of the 7.8 MB system font (31 MB). `third_party/typesetting` (a copy of v0.3.4 through a `replace`, SPEC D39) unpacks a glyph's data when it is first drawn with variations.
3. Check that no outline changed: a program that hashes the outlines of every glyph of `Roboto-Variable.ttf` and `SFNS.ttf` at four settings of the axes gives the same value with the module and with the copy.
4. `internal/text.TestVariableOutlinesAreReadOnDemand` (the weight moves the outline, a second draw and a second face agree, goroutines on one font agree under `-race`) and `TestOpeningAVariableFontKeepsLittle` (opening Roboto-Variable holds less than twice its file; 11.4 MB with the module, a fraction with the copy).
5. `docs/PERFORMANCE.md` ("macOS memory (step 37.1)": the table before and after, and what is left), SPEC D39, NOTICE and `third_party/typesetting/GLUTTER.md`.
**Tests:** the two above; the whole suite with its goldens (text is drawn with variable fonts in most of them).
**Proof:** none (no picture changes).
**Manual checks:** none.

### 37.2 The display accessibility switches of macOS and iOS
**Goal:** Reduce Transparency, Differentiate Without Color and On/Off Labels reach the framework, and the Cupertino bars and popups follow Reduce Transparency.
**Why:** SPEC §29.8 and §30.7 listed them as read and not used (no field in `platform.Settings`).
**Read:** SPEC §29.8, §30.7, §12.10; `internal/platform/macos/settings*.go`, `internal/platform/ios/settings*.go`, `internal/engine/engine.go` (`PlatformConfiguration`), `widgets/media_query.go`, `cupertino/nav_bar.go`, `bottom_tab_bar.go`, `dialog.go`.
**Tasks:** (done in the step)
1. `platform.Settings` gets `OnOffSwitchLabels`, `ReduceTransparency` and `DifferentiateWithoutColor`; `ui.AccessibilityFeatures` gets the last two; `MediaQueryData`, its options, copy options, aspects, equality, diagnostics and `MediaQuery...Of` functions follow; the engine fills them (and `onOffSwitchLabels`, which it never did); the generated re-exports of `material` and `cupertino` are regenerated.
2. macOS reads `accessibilityDisplayShouldReduceTransparency` and `accessibilityDisplayShouldDifferentiateWithoutColor`; iOS passes on what it read and reads `UIAccessibilityShouldDifferentiateWithoutColor` with its notification.
3. Reduce Transparency makes the color of the Cupertino navigation bars, the tab bar and the popup surfaces opaque and takes their blur away.
4. SPEC §12.10 row, §29.8, §30.7 and "Decided in step 37.2"; `docs/MANUAL-CHECKS.md` 37.2.
**Tests:** `settingsOf` on both platforms, the engine's conversion, `MediaQuery` (aspects, copy, from the view), the Cupertino bars and popup with the setting on and off and turned on while shown.
**Proof:** none.
**Manual checks:** `docs/MANUAL-CHECKS.md`, 37.2: the three switches in System Settings and Settings.

### 37.3 The rumble of a macOS pad that no HID driver serves
**Goal:** a pad read through its HID elements rumbles with the Force Feedback framework, as SDL's iokit joystick does.
**Why:** SPEC §29.11 left it out; such a pad failed with `GamepadRumbleUnavailable`.
**Read:** SPEC §28.2, §29.11; `internal/platform/macos/iokit/service.go`, `device_darwin.go`; SDL 3's `src/joystick/darwin/SDL_iokitjoystick.c` (`DARWIN_JoystickRumble`, `CreateRumbleEffectData`).
**Port from:** SDL's iokit joystick (the SDL-name rule applies: no SDL identifier is used).
**Tasks:** (done in the step) `ff.go` (the strengths, the duration, the effect structs and the rumble over an `ffAPI`), `ff_darwin.go` (the framework's calls with `dl`, the device's IOService and the UUID), the service (`PadInfo.Rumble`, the lazy open at the first rumble, the closing with the pad and the service), the layout of `FFEFFECT` and `FFPERIODIC` checked with the C compiler.
**Tests:** the layout, the strengths and durations, the rumble's calls in order over a fake, each failure's tag and route, the service (once opened, closed with the pad and the service, no force feedback, an error of opening returned untouched), the real framework loads, the device over a fake table.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md`, 37.3 (a pad with force feedback on a Mac).

### 37.4 The system's Chinese font on macOS and iOS

**Goal** — Render Apple’s PingFang for Chinese text on macOS and iOS, including the font selected by locale and the requested weight.

**Why** — The 2026-11-10 investigation found that PingFang stores its outlines in Apple’s `hvgl` table. The owner reopened the work on 2026-12-16. Core Text provides the glyph paths and bounds while the file’s standard OpenType tables supply character mapping, advances, shaping and line metrics.

**Tasks**

1. Resolve the file and raw face for a Core Text font. Match the collection’s name tables so named variation instances resolve to the right face. Discover iOS fonts through the available-font descriptor collection.
2. Use Core Text to obtain the `hvgl` face’s vector paths and bounds in design units. Use the same variation values in the Core Text outline source and the shared Go shaper. Keep the existing glyph caches and the binding’s text layout and painting pipeline.
3. Include the system’s private PingFang UI fonts in the generic fallback chain when Core Text supplies them. Choose Simplified, Taiwan Traditional, Hong Kong or Macao variants by locale. Keep the existing fallback families available when the native face lacks a character.

**Tests** — Native path and bounds tests, regular and bold, Simplified and Traditional locale variants, and the Core Graphics structure layout. Draw the three locale samples with the actual Metal renderer on macOS and in the iPhone Simulator.

**Proof** — None. **Manual checks** — `docs/MANUAL-CHECKS.md` section 37.4.

## M38: Fixes found by the apps on macOS (1.16.1)

### 38.1 A `Post` after the macOS platform closed
**Goal:** `WidgetsBinding.Post` (and `PlatformDispatcher.Post`) from a goroutine that outlives the app does nothing on macOS, as it does on Linux, and does not crash.
**Why:** Emetos on macOS died with a nil pointer dereference at exit: the goroutine that turns the end of the context of `Run` into a quit posts one more function, and by then `Platform.close` had set the run loop source to nil (`p.source.Signal()` read it without the lock).
**Read:** SPEC §29.3; `internal/platform/macos/platform_darwin.go` (`Post`, `runPosted`, `close`), `internal/platform/darwin/cf` (`Source`).
**Tasks:** (done in the step) `Post` takes the lock, drops the function when the source is gone and signals under the lock; `close` takes the source and the queue away under the same lock before it closes the source.
**Tests:** `TestPostAfterTheAppEndedIsDropped` (display test; panics before the fix).
**Proof:** none. **Manual checks:** none.

## M39: The title bar of an app on macOS (1.16.2)

### 39.1 `WindowDecoration` leaves the window buttons to macOS
**Goal:** an app that draws its own title bar (`DecorationsApp` with `WindowDecoration`) has one set of window buttons on macOS, the traffic lights, in the middle of its bar, and nothing of the bar is under them.
**Why:** Emetos on macOS showed the traffic lights at the left over its menu button and first workspace tab (their clicks went to the traffic lights) and the bar's own minimize, maximize and close at the right (the owner's report, 2026-11-10).
**Read:** SPEC §8.2, §12.10 (`WindowDecoration`), §29.4; `widgets/window_decoration.go`, `internal/platform/macos/{decorations.go,window_darwin.go,winstyle.go}`; Electron's `shell/browser/ui/cocoa/window_buttons_proxy.mm` for the placing of the buttons.
**Tasks:** (done in the step) `ui.WindowInfo.SystemButtons`, `ui.WindowActionTitleBarHeight` with `WindowAction.Height`; the macOS window reports the area of its traffic lights and centers them in the height it is told, again after AppKit's own layout; `WindowDecoration` draws no buttons, border or resize strips where the system has its buttons, starts after them, tells its height and takes the title bar's top padding from its child.
**Tests:** `TestTrafficLightY`; the display tests `TestSystemButtonsOfAWindowWhoseAppDrawsTheTitleBar` and `TestSystemButtonsAreEmptyWhereTheSystemDrawsTheTitleBar`; the widget tests `TestWindowDecorationLeavesTheButtonsToTheSystem`, `TestWindowDecorationTellsTheHeightOfItsBar` and `TestWindowDecorationTakesTheTitleBarPaddingFromTheChild`.
**Proof:** none (a screenshot that the app takes of itself has no traffic lights in it). **Manual checks:** `docs/MANUAL-CHECKS.md`, 39.1.

## M40: A Mac that is used from another computer (1.16.3)

### 40.1 A mouse that leaves the window and comes back is added again
**Goal:** the pointer data of a mouse that left a macOS window and came back start with an add, as Flutter's embedder sends them.
**Why:** found while tracing the owner's dead clicks in Emetos (2026-11-10): after `mouseExited:` the state machine sent the remove but kept the pointer as added, so the hovers and clicks that followed had no add before them (`FlutterViewController` resets its `MouseState` after a remove). The framework took them here, but the order was wrong.
**Read:** SPEC §29.6; `internal/platform/macos/mouse.go` (`exited`, `send`, `removeState`); `FlutterViewController.mm` `dispatchMouseEvent:phase:`.
**Tasks:** (done in the step) a remove that `send` sends resets the state of the pointer (it is deleted, and a waiting exit is dropped).
**Tests:** the rows of `TestMouseSequences` for a mouse that leaves and comes back (by an enter, by a move, by a click, many times, a second exit, after a drag that ended outside); they fail before the change.
**Proof:** none. **Manual checks:** none.

### 40.2 Frames when the view's display link is silent
**Goal:** a macOS app draws and answers input when the Mac's own screen is asleep and somebody looks at it through Screen Sharing.
**Why:** the owner uses the Mac through Screen Sharing with its monitor asleep. The view's `CADisplayLink` (macOS 14 and later) does not tick for a window on a display that sleeps, so after its first frame Emetos drew nothing and handled no click (the pointer data arrived; nothing ran, because no frame came). The self-captures that were the proof of the port used `CVDisplayLink`, which ticks, so they never showed it.
**Read:** SPEC §29.3; `internal/platform/macos/displaylink_darwin.go`, `internal/platform/darwin/loop/pacer.go`; Flutter's `FlutterDisplayLink.mm` (a `CVDisplayLink` on every version).
**Tasks:** `loop.LinkWatch` (plain Go: a link that was started and did not tick within the watch interval gives way to the fallback, a tick of it takes the pacing back, and the next start goes to the fallback at once while it is silent); the macOS window's link is the view's `CADisplayLink` watched by a timer, with a `CVDisplayLink` made at the first silence; `GLUTTER_DISPLAYLINK=ca` stays the view's link alone and `cv` the `CVDisplayLink` alone; SPEC §29.3.
**Tests:** `TestLinkWatch...` (the table of the state machine); a display test that asks for frames with the default link and gets them whether the screen is awake or asleep.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md`, 40.2.

## M41: Fixes found by Fishball (1.16.4)

The owner passed on two entries of Fishball's list of Glutter issues on 2026-11-11 and asked to check them and fix those that exist. Both do.

### 41.1 A style whose family nothing has is drawn with the bundled font
**Goal:** text whose families no loaded, bundled or system font has is laid out with the bundled Roboto, as Flutter falls back to its default font, and not with no glyph.
**Why:** in `gluttertest` (no system fonts) a style with `FontFamily: "monospace"`, with a name that is not installed, or with no family outside a `MaterialApp` was 0 wide and invisible in widget tests and goldens; Fishball had to name Roboto in `FontFamilyFallback`. The same held for an app on a machine with no fonts.
**Read:** SPEC §10 ("Font fallback order"); `internal/text/fonts.go` (`Match`, `AddBundled`), `internal/text/layout/engine.go` (`candidates`, `ResolveFace`, `firstFace`).
**Tasks:** (done in the step) `text.Collection.LastResort` (the first font of `AddBundled`); the layout tries it for a character after the families, `sans-serif` and the matcher's fallback, and as the first face of a style that has no other; SPEC §10 rule 4; the doc comments of `gluttertest`.
**Tests:** `internal/text.TestLastResortIsTheFirstBundledFont`; `internal/text/layout.TestAFamilyThatNothingHasIsDrawnWithTheBundledFont` and the changed `TestLoadedSansSerifIsTheDefaultFont` (which asserted the 0 width); `gluttertest.TestTextOfAFamilyTheTestDoesNotHaveIsDrawnWithRoboto` (width and pixels); the whole suite with its goldens.
**Proof:** none. **Manual checks:** none.

### 41.2 `PopupMenuButton` calls `OnSelected` after the pop
**Goal:** `OnSelected` and `OnCanceled` of `PopupMenuButton` may push a route (a confirmation dialog after "Delete").
**Why:** they ran inside `route.PoppedThen`, while the navigator was popping the menu's route, so `ShowDialog` from `OnSelected` reported `NavigatorLocked` and showed nothing. Flutter calls them from the `then` of `showMenu`'s future, after the pop. Fishball posted its action to the next frame.
**Read:** SPEC §12.10 (the `PopupMenuButton` row); `material/popup_menu.go` (`showButtonMenu`), `material/dropdown.go` (which already posts its `OnChanged`), `widgets/route.go` (`PoppedThen`).
**Tasks:** (done in the step) the callback of `PoppedThen` posts its work to the binding (`Post`), reads the widget again there and does nothing when the state has left the tree; the SPEC row.
**Tests:** `material.TestPopupMenuButtonCallbacksMayChangeTheNavigator` (a dialog and a page from `OnSelected`, a dialog from `OnCanceled`; fails with `NavigatorLocked` before the change); `TestPopupMenuButtonSelects` unchanged.
**Proof:** none. **Manual checks:** none.

## M42: Safari (1.16.5)

The owner asked on 2026-11-11 whether Glutter had been checked in Safari (it had not: the README said so) and then to test it there. Safari's WebDriver refuses until "Allow remote automation" is on in Safari's settings, which is the owner's to turn on, so the browser tests of the repository were run in the owner's own Safari 27.2 (macOS 27, Apple silicon) with two stand-ins on `PATH` (a `timeout` that runs its command, and a `chromium` that opens the page with `open -a Safari` and waits to be killed): the test apps report to the test server by themselves, so the `chromium` subtests ran in Safari. What failed and was Glutter's is fixed in the steps below; what failed because Safari will not do it for a page without a person (sound and the microphone before a real gesture, a `DeviceMotionEvent` made by script) is listed in the entry of step 42.2.

### 42.1 Command+V is the browser's paste on macOS and iOS
**Goal:** in a text field of a web app on a Mac, an iPhone or an iPad, Command+V pastes through the browser's `paste` event, with no clipboard prompt.
**Why:** `IsNativePasteKey` left Control+V and Shift+Insert to the browser and nothing on macOS ("Command+V needs nothing": true when the framework had only its Linux bindings). Since 1.13 the framework has the macOS bindings, so Command+V was its own paste, which reads with `navigator.clipboard.readText`; Safari answers that with a "Paste" button the user must press. `TestBrowserTextInput` failed in Safari on it.
**Read:** SPEC §23.5 ("Paste", "Who types a character"); `internal/platform/web/textkeys.go`, `input_js.go` (`onKey`), `texttest/run_js.go`.
**Tasks:** (done in the step) `IsNativePasteKey`: Command+V and Command+Shift+V on macOS and iOS (not with Control or Option), the other systems unchanged; the test app of the browser text test sends the platform's modifier (Command on Apple systems, Control elsewhere); SPEC §23.5.
**Tests:** ten new rows of `TestIsNativePasteKey`; `TestBrowserTextInput` passes in Safari (it failed on four checks before).
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md`, 42.1 (a real Command+V in Safari and Chrome on a Mac).

### 42.2 A gamepad's A button activates on macOS and iOS
**Goal:** the A button of a pad activates the widget that its D-pad focused on every platform.
**Why:** SPEC §28.2 says every Glutter app has focus traversal and activation with a pad, but the default shortcuts of macOS and iOS are Flutter's Apple map, which has no `GameButtonA`: on a Mac (natively and in Safari) the D-pad moved the focus and A did nothing. `TestBrowserGamepads` failed in Safari on it.
**Read:** SPEC §28.2, §12.10 (the `WidgetsApp` row); `widgets/app.go` (`WidgetsAppDefaultShortcuts`), `internal/pads/pad.go`.
**Tasks:** (done in the step) `GameButtonA` is an activation in the Apple map too (a deviation, SPEC §12.10); `Select` stays out of it, as in Flutter.
**Tests:** `TestWidgetsApp` "the A button of a gamepad activates on every platform" (nine rows); `TestBrowserGamepads` passes in Safari.
**Proof:** none. **Manual checks:** none new (a real pad on a Mac is check 37.3's).

## M43: Fixes found by Emetos (1.17.1)

The owner passed on an entry of Emetos's list of Glutter issues on 2026-11-12, found when Emetos moved to 1.17.0.

### 43.1 The semantics finders find in a release build
**Goal:** `gluttertest.BySemanticsLabel` and `BySemanticsLabelMatching` find the same elements in a release build (a test run without tags) as in a debug build.
**Why:** they read `RenderObject.DebugSemantics`, which is nil in a release build, so since 1.17 (a plain `go test` is a release build) a test that looks for a label failed and one that checks that a label is gone passed without looking. Emetos skipped its tests of the window buttons in a release build. Flutter's finder reads `debugSemantics` too, but Flutter's tests always run in debug mode.
**Read:** SPEC §12.9, §12.10; `gluttertest/finders.go` (`bySemantics`), `rendering/semantics_object.go` (`DebugSemantics`, `cachedSemanticsNode`).
**Tasks:** (done in the step) `RenderObjectBase.SemanticsNode`, the node that the object formed, in every build mode (the node that the `SemanticsOwner` holds and sends to the platform); `DebugSemantics` is it in a debug build and nil in the others, as before; the finders read it; the tests that skipped in a release build only because of the finders run in both modes; SPEC §12.10.
**Tests:** `rendering.TestSemanticsNodeInEveryBuildMode`; `gluttertest.TestSemanticsLabelFinders` and the tests of `widgets`, `material`, `cupertino`, `svg`, `viewport3d` and `rendering` that use the finders or the node, now in both modes.
**Proof:** none. **Manual checks:** none.

## M44: Fixes found by Fishball (1.17.2)

The owner passed on the one entry left in Fishball's list of Glutter issues on 2026-11-14 ("The first click beside a focused text field in a dialog is lost"), still there in 1.17.0.

### 44.1 The first tap beside a focused field in a scroll view
**Goal:** a button beside a focused text field, in a scroll view that cannot scroll (the content of Fishball's save points dialog), runs on the first tap, also right after a key or the focus.
**Why:** each edit and focus shows the caret with its scroll padding (20 pixels) and an animation of 100 ms (`scheduleShowCaretOnScreen`). Flutter's `RenderViewportBase.showInViewport` calls `offset.moveTo`, which `ScrollPosition.moveTo` overrides to clamp the target to the scroll extents, so a view that cannot scroll does not move. Glutter's `ViewportOffset` had no `MoveTo`, and `RenderViewportShowInViewport` called the base `ViewportOffsetMoveTo`, which does not clamp: the view animated toward -20, and a scrollable ignores pointers while a driven activity runs (as in Flutter), so the tap was lost. A tap outside the scroll view (the dialog's actions) or in a page with no scroll view worked, which is what Fishball saw.
**Read:** SPEC §12.1, §12.10; `rendering/viewport_offset.go`, `rendering/viewport.go` (`RenderViewportShowInViewport`), `widgets/scroll_position.go` (`MoveTo`, `EnsureVisible`), `widgets/editable_text_input.go` (`scheduleShowCaretOnScreen`); Flutter's `rendering/viewport.dart` `showInViewport`, `rendering/viewport_offset.dart` `moveTo`, `widgets/scroll_position.dart` `moveTo`.
**Tasks:** (done in the step) `MoveTo` is a method of `rendering.ViewportOffset` (Flutter's `moveTo`); the fixed offset implements it with `ViewportOffsetMoveTo`, a scroll position with its clamping `MoveTo`; `RenderViewportShowInViewport` calls the offset's `MoveTo`.
**Tests:** `widgets.TestShowOnScreenClampsToTheScrollExtents` (a `SingleChildScrollView` and a `ListView`, content that fits and that overflows, a rect past each end; four of the six rows failed before); `material.TestTheFirstTapBesideAFocusedFieldInAScrollingDialog` (Fishball's layout; failed before); Fishball's `TestASavePointIsMadeAndLoaded` with Save beside the field, against this branch.
**Proof:** none. **Manual checks:** none.

## M45: Fixes found by Emetos (1.17.3)

The owner passed on Emetos's list of Glutter issues on 2026-11-14: two entries, found measuring the views of Remote Work, which `soft` draws on the host (a frame of the workbench at 1920x1080 with Glutter 1.17.2: about 80 ms and 158 MB for a typed character or a scroll). One step for each entry.

### 45.1 Rectangles on whole pixels make no mask in `soft`
**Goal:** a clip to a rectangle whose edges lie between pixels, and a fill of one, cost no coverage mask in the software renderer; the pixels do not change.
**Why:** `shapeClip` rasterized every clip into a mask the size of the clip around it (`newAccum`, `accum.mask`), thresholded it when the clip was not anti-aliased, and multiplied it into the clip (`clip.intersect`); `fillPolys` did the same for every filled rectangle. A widget tree clips with rectangles everywhere (each viewport, each `ClipRect`, each clip layer), nearly always on whole pixels under a transform that only translates, where the mask says nothing the bounds do not: about 150 MB of the 158 MB of Emetos's frame, 44% of its raster time, and a garbage collector that took 30% of the frame's CPU.
**Read:** SPEC §9.2, §9.9, §12.10 ("Skia clips are rasterized per primitive"); `internal/gpu/soft/{soft,clip,layers,raster}.go`.
**Tasks:** (done in the step) `pixelRect(m, rect)`: the pixels of a rectangle under a transform that only scales along the axes and translates, when its corners land on whole numbers; `rectClip`, which `OpClipRect` (intersect) and `ClipRectLayer` (every behavior) use: such a rectangle narrows the bounds of the clip (`clip.intersectRect`, which crops a mask the clip already has) and anything else is rasterized as before; `drawRect`: the fill of such a rectangle, without a mask filter, is composited over its pixels directly (any paint, any blend mode); the difference clip, strokes and every other shape are as before; SPEC §12.10.
**Tests:** `soft.TestPixelRect`; `TestRectClipIsTheClipOfTheRasterizedRectangle` (the clip of 200 random rectangles for each of four clips so far, on whole pixels or not, anti-aliased or not, against the clip of the rasterized path); `TestRectanglesDrawThePixelsOfTheirPaths` (300 random scenes of clip layers of each behavior, clips in pictures and fills, byte for byte against the same scenes with each rectangle as a path); `TestRectanglesOnWholePixelsMakeNoMasks` (a frame of clips and fills at 1920x1080 allocates less than a quarter of its surface; 149 MB before); `BenchmarkRectangleClips`; every golden image of the module unchanged.
**Proof:** none. **Manual checks:** none.

### 45.2 A change damages what it changes, not every picture that was recorded again
**Goal:** a frame whose pictures were recorded again redraws only the pixels where the new pictures draw something else than the old ones: a rebuild that paints the same damages nothing, and a typed character damages its row.
**Why:** three things made every rebuild redraw the whole layer. (1) `gpu.DamageTracker` hashed a picture by its identity, so a layer whose picture was recorded again was damaged where its operations reach, even when it drew the same; Flutter's `DiffContext` compares the display lists of the two layers. (2) `RenderDecoratedBox.SetDecoration` compared decorations with Go's `==`, the identity of the pointer, where Flutter's setter uses the decoration's `operator ==`: every rebuild of a `DecoratedBox` or a `Container`, which make a new decoration each build, marked it for paint. (3) A `LayoutBuilder` that is built again lays out again, and every layout ends with `markNeedsPaint`; this is Flutter's behavior (`RenderObject.layout`, `updateShouldRebuild` true) and stays: with (1) the picture it is recorded into again damages nothing when it draws the same.
**Read:** SPEC §9.1 ("Damage"), §9.9, §12.10 ("Skia's Linux embedder presents whole frames"); `internal/gpu/damage.go`, `offscreen/{surface,detach}.go`, `rendering/proxy_box_paint.go`, `painting/{decoration,box_decoration,shape_decoration}.go`, `widgets/layout_builder.go`; Flutter's `rendering/proxy_box.dart` `RenderDecoratedBox.decoration`, `rendering/object.dart` `layout`, and the engine's `flow/diff_context.cc` and `flow/layers/display_list_layer.cc` for the idea.
**Tasks:** (done in the step) `painting.DecorationsEqual` (Dart's `==` of two decorations: the `Equal` of the types that have one, identity for the rest), used by `RenderDecoratedBox.SetDecoration`, `InkDecoration.SetDecoration` and the clipper of `Container`, which compared the pointers; `internal/gpu/opsig`, the signature of an operation by its contents (geometry, paint with its gradient and filters, a path by its fingerprint, an image by the identity of its pixels, a `Vertices` by identity, a picture by its operations, a paragraph by what it draws); `gpu.DamageTracker` hashes into each tile the signatures of the operations that reach it, with the transform and the clips and layers around them inside the picture, no longer the identity of the picture; the operations of a picture are measured once for each picture, and a picture of more than 512 operations is folded into a grid, so that a frame costs little for the pictures that were kept; `opsig.Signed`, which the text engine's paragraph (the signature of its draws, kept until the next layout) and the detacher's frozen paragraph (the signature of its source) implement; the mixing of the tracker's hashes takes whole words (`Hasher`'s); SPEC §9.9, §12.10.
**Tests:** `painting.TestDecorationsEqual`; `rendering.TestRenderDecoratedBoxKeepsAnEqualDecoration`; `opsig`'s tests (every kind of operation and every part of a paint has a signature of its own, and the same made again from new objects has the same; images, pictures, paragraphs); `gpu.TestDamageOfAPictureRecordedAgain` (a picture of 30 rows recorded again, the same or with one row changed in 15 ways: the damage is the tiles of the row), `TestDamageOfAPictureOfManyOperations`, `TestAnOperationWithoutASignatureIsDamagedWhenRecordedAgain`, `BenchmarkDamageOfKeptPictures`; `soft.TestDamageOfPicturesRecordedAgainCoversEveryChangedPixel` (300 random pairs of scenes whose pictures were all recorded again, text included: every changed pixel is in the damage, and a frame that draws the same has none); `layout.TestPaintSignatureIsOfWhatTheParagraphDraws`; `offscreen.TestDetachedParagraphsHaveTheSignatureOfTheirSource` and `TestAPictureRecordedAgainDamagesWhatItChanges` (rows of text in a `Container` with a decoration, with and without a `LayoutBuilder`, through the detacher and a `Surface`: a rebuild that changes nothing draws nothing, a row whose text changed redraws the tiles of the row; the whole surface before).
**Proof:** none. **Manual checks:** none.

## M46: Fixes found by Fishball (1.17.4)

The owner passed on an entry of Fishball's list of Glutter issues on 2026-11-15: "A frame with many shadows stops the app (AtlasFull)", in 1.17.2 and 1.17.3 (the user's crash of 2026-11-15, in `shapeContext.shadow -> pathMask -> MaskCache.rasterizeTile`).

### 46.1 A frame that fills the coverage atlas is drawn, not failed
**Goal:** a frame whose shapes need more tiles of the coverage atlas at once than its pages hold is drawn whole, and no frame ever fails because the atlas is full; Fishball can have its shadows back.
**Why:** `Canvas.drawShadow` draws the path of the shadow three times through the coverage atlas (the ambient shadow, the spot shadow under another transform, and the cut of the occluder), cut into tiles of 256 pixels, and no tile that a draw of the frame reads can be evicted before the frame is submitted (the tiles are uploaded while the frame is built; the draws are encoded after it). The atlas had 8 pages of 2048 pixels at most, 512 tiles of 256 pixels when no page holds smaller slots, so a screen of panels and cards with elevation needed more: `Atlas.allocate` returned `AtlasFull`, the renderers returned it (only a renderer with `SkipUnsupported`, which no app can set, left the shape out), and an error of a frame ends `RunApp`. The issue proposes three ways: flush the commands drawn so far and reuse the atlas within the frame; leave the shadow out and log it once; expose `SkipUnsupported` in `RunAppOpts` meanwhile. Chosen: the atlas grows for the frame, which draws the frame whole and keeps its tiles for the next frame (a flush in the middle of a frame would rasterize the tiles over the limit again in every frame, and needs both renderers to submit a frame in parts, with its open layers), with a limit on the growth, past which the shape is left out and logged once. `SkipUnsupported` is not exposed: no frame needs it for this any more.
**Read:** SPEC §9.1 ("General paths"), §9.3, §12.10 ("General paths are drawn by Skia's scan converter"); `internal/gpu/{atlas,mask}.go`, `internal/gpu/explicit/{primitives,effects,resources,frame,renderer}.go`, `internal/gpu/gles/{paths,resources,shapes}.go`, `internal/engine/gles_renderer.go`.
**Tasks:** (done in the step) `gpu.Atlas`: the pages it keeps (`NewAtlas`'s `maxPages`) and a frame limit (`SetFrameLimit`); a tile for which every slot is in use by the frame gets a page over the kept number, after every way that evicts (a free slot, a new page under the kept number, the least recently used tile of the class, an idle page of another class); `EndFrame` frees the pages over the kept number that the frame did not use and returns their indices; a freed index is taken by the next new page, so a page never changes its index; `AtlasStats.PagesOverBudget` and `PagesFreed`. `gpu.MaskCache`: `NewPage(page)` and `FreePage(page)` by index, `EndFrame`; `gpu.AtlasFramePages` = 32 (128 MB) beside `AtlasMaxPages` = 8. `explicit` and `gles`: the page textures by index, freed at the end of the frame; a shape for which `Tiles` returns `AtlasFull` is left out in every mode, counted in `FrameStats.AtlasFull` (and `Skipped` for a command of its own) with `gpu.FeatureAtlasFull` in `Unsupported`; the explicit renderer logs it once at Warn level, and the engine's `gles` renderer does (`reportLeftOut`). SPEC §9.1, §12.10; README.
**Tests:** `gpu.TestAtlasGrowsForAFrame` (twelve scripts: growth, the pages a frame uses stay, a page freed in the middle and its index taken again, eviction before growth, the frame limit, no limit, empty tiles, `Clear`; the invariants of the atlas after every step), `TestMaskCacheMakesAndFreesThePagesOfAFrame`; `explicit.TestAFullAtlasNeverFailsTheFrame` and `gles.TestAFullAtlasNeverFailsTheFrame` (strict and skipping: no error, the shapes that fit and the command after them are drawn, three frames, one line in the log), `TestAtlasPagesOfAFrameAreFreedAfterIt` in both (the textures of the pages, frame by frame, and none left at the end), `explicit.TestAFrameOfManyShadowsIsDrawnWhole` (ten shadows of panels at 1920x1080 with the atlas as it ships: `AtlasFull` before the step); `engine.TestGLESReportsWhatAFrameLeftOut`. Display tests, on real devices: `vulkan.TestVulkanDrawsAFrameThatFillsTheAtlas` (lavapipe, validation on) and `gles.TestDisplayDrawsAFrameThatFillsTheAtlas`: the frame of many shadows, again, a small frame that frees the pages, and the first again on new pages with the pixels it had.
**Proof:** none. **Manual checks:** Fishball with its shadows back, on the owner's machine.

### 46.2 The frame that fills the coverage atlas, on every platform the Linux machine runs
**Goal:** the fix of 46.1 is tested on every platform that the Linux machine can run: one reproduction of the issue that Linux, Windows, Android and the web all run, with the same check, and a step for the Mac (47.1) for macOS and iOS.
**Why:** the owner asked on 2026-11-15 for tests of 46.1 to try on a Mac, and then for the rule: after an issue is fixed, its tests are written for all platforms, Android and iOS included, and the Windows and Android ones are run on the Linux machine; a test that the machine cannot run (iOS) is not written there but is a step for the agent on the Mac. The display tests of 46.1 were Vulkan's and OpenGL ES's on Linux, each with a copy of the scene and its own assertions; nothing drew the frame on Direct3D 12, Metal, WebGPU, WebGL 2 or a phone's GPU. The renderer code is shared (`explicit` for Vulkan, Metal, Direct3D 12 and WebGPU; `gles` for OpenGL ES and WebGL 2), so the tests are expected to pass; a platform that differs is a finding.
**Read:** `internal/gpu/vulkan/atlas_display_test.go`, the rigs of the parity tests of each backend (`internal/gpu/metal/parity_display_darwin_test.go`, `internal/gpu/d3d12/parity_wine_test.go`), `examples/dev/android-parity` and `internal/androidtest/gles_device_test.go`, the page apps `internal/gpu/webgpu/gpuwebtest` and `internal/gpu/gles/glwebtest`; SPEC §17, §24.13, §25.13.
**Tasks:** (done in the step) `internal/issues`, the reproductions of reported issues that the tests of every platform share (plain Go, no OS tag, no `testing`, so that the apps of the device tests link it): `atlasfull.go` has the four frames of the issue (`AtlasFullScenes`: ten shadows of panels at 1920x1080, the same again, one shadow, the ten again), `RunAtlasFull`, which draws them through a function of the platform, the report of a run (`AtlasFullReport`: for each frame the tiles rasterized, the shapes left out, the hash of the pixels and whether the shadow is there), its check (`Problems`) and the report as lines of text (`Lines`, `ParseAtlasFull`), which an app prints on a device and the test reads on the host; `issues.Env` (`GLUTTER_ISSUE`) names the issue for an app. A runner on each platform: the Vulkan and OpenGL ES display tests of 46.1 now run it; `d3d12.TestWineDrawsAFrameThatFillsTheAtlas`; `examples/dev/android-parity` runs it when `GLUTTER_ISSUE` names it, for `androidtest.TestAndroidDrawsAFrameThatFillsTheAtlas` (Vulkan, with the validation layer when it is installed, and OpenGL ES); the mode `issue` of the page apps `gpuwebtest` and `glwebtest` for `TestBrowserDrawsAFrameThatFillsTheAtlas` of WebGPU and of WebGL 2. One pattern selects the issue on every platform: `-run DrawsAFrameThatFillsTheAtlas`. `metal.TestMetalDrawsAFrameThatFillsTheAtlas` was written first, when the owner asked for a test to try on the Mac; it is kept, builds and is vetted for darwin, has never run, and is 47.1's to run. The Simulator test is not written here: 47.1. SPEC §17; CLAUDE.md ("Layout", "Testing notes"); `docs/MANUAL-CHECKS.md` section 46.2. No code of the library changes, so no version.
**Tests:** `issues`: `TestAtlasFullProblems` (a good report and twelve ways a renderer can be wrong, each with its finding), `TestAtlasFullReportIsReadBackFromItsLines`, `TestParseAtlasFullRejectsALineThatDoesNotRead` (route), `TestRunAtlasFull` (a frame that fails ends the run with its error, as before the fix; no frame: route). **Display tests** (Linux, under the headless compositor): Vulkan on lavapipe with validation, OpenGL ES. **Wine tests:** Direct3D 12. **Emulator tests:** Android, Vulkan and OpenGL ES. **Browser tests:** WebGPU and WebGL 2, in Chromium and Firefox.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 46.2: the Direct3D 12 test on a Windows PC; Fishball with its shadows.

## M47: The issues of M46 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M46 is published first, so the Mac has the reproduction.

### 47.1 The frame that fills the coverage atlas, on Metal and in the Simulator
**Goal:** the reproduction of step 46.2 (`internal/issues`, `atlas-full`) passes on the Metal of macOS and of the iOS Simulator, with the same check as on the other platforms.
**Why:** 46.1 fixed the issue in `internal/gpu/explicit`, which Metal shares; 46.2 ran the reproduction on Vulkan, OpenGL ES, Direct3D 12 (Wine), the Android emulator and the browsers. macOS and iOS were left for the machine that runs them. The Metal test of macOS exists (46.2 kept it) and has never run: its first failure can be the test's own mistake. The Simulator test does not exist.
**Read:** step 46.2 and its entry in `docs/IMPLEMENTED.md`; `internal/issues/atlasfull.go`; `internal/gpu/metal/atlas_display_darwin_test.go` and `parity_display_darwin_test.go` (the rig); `internal/androidtest/issue_device_test.go` and `drawIssue` of `examples/dev/android-parity/main.go` (how an app runs the reproduction on a device and the host reads its report); `internal/iostest/sceneapp`, `scene_test.go` (`installed`, `Launch`, `Output`), `internal/engine/backends_ios.go` (`newMetalRenderer`); SPEC §29.13, §30.11.
**Tasks:**
1. Run `MTL_DEBUG_LAYER=1 go test -race -tags 'glutter_display debug_mode' -run DrawsAFrameThatFillsTheAtlas -v ./internal/gpu/metal`. Fix the test if the test is wrong; if Metal draws the frames differently (something left out, tiles not kept, other pixels the second time), it is the issue on Metal: fix it in the library, with a version.
2. The whole Metal display suite (`MTL_DEBUG_LAYER=1 go test -race -tags 'glutter_display debug_mode' ./internal/gpu/metal`), which 46.1 could have broken and which only a Mac runs.
3. An app of the Simulator tests that runs the reproduction: `internal/iostest/issueapp`, on the pattern of `sceneapp` (the iOS platform with a handler of its own; at the first frame it makes the explicit renderer over `metal.Open`, as the engine does, strict), which runs the issue that `issues.Env` names with `issues.RunAtlasFull` and prints the lines of the report (`AtlasFullReport.Lines`) and then a line that says it is done, or a line of the failure with the error. The frames are 1920x1080 whatever the phone's screen is: draw into a texture of that size (the swap chain of the Metal parity rig) or through the window, whichever the Simulator's Metal takes. Put the lines the app and the test agree on in `internal/issues`, beside `Env`.
4. `iostest.TestIOSDrawsAFrameThatFillsTheAtlas` (`glutter_ios`): installs the app, launches it with `GLUTTER_ISSUE=atlas-full`, waits for the line of the end, parses the report with `issues.ParseAtlasFull` and fails for each of its `Problems`.
5. Record the answers of the Mac in section 46.2 of `docs/MANUAL-CHECKS.md`; SPEC §17 and CLAUDE.md name the iOS app once it exists.
**Tests:** **Display tests** (on the Mac): `metal.TestMetalDrawsAFrameThatFillsTheAtlas`. **Simulator tests:** `iostest.TestIOSDrawsAFrameThatFillsTheAtlas`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and both tests pass there. No version unless the library changes.

## M48: Fixes found by Emetos (1.17.5)

This milestone is for the Linux machine, and it comes after M47 only because it was added later: the owner passed on Emetos's list of Glutter issues on 2026-11-17, with two entries and then a third, and the Linux machine does it while M47 waits for the Mac (M48 does not depend on M47, and M47 does not depend on it). Entries 1 and 2 are one fault seen twice, the input context of IBus that is not destroyed when the app quits: step 48.1. IBus is only on the Linux desktop, so 48.1 has no tests for Windows, Android, the web, macOS or iOS. Entry 3, the buttons of a release in `gluttertest`, is step 48.2. Neither needs a step for the Mac.

### 48.1 An IBus input context is destroyed when the app quits
**Goal:** quitting an app with IBus destroys its input context, on the private bus of ibus-daemon and through the IBus portal, and logs nothing.
**Why:** (1) `dbus.ConnectAddress` dialed with `godbus.WithContext(ctx)`, and godbus closes a connection when the context it was made with ends. The input method bridge opens the private bus of IBus with its own context (`ime.Bridge`'s, through `IBusBusFromEnvironment`), cancels it first when it closes, and then closes the input method: `Destroy` went to a closed connection and the bridge logged `DBusCallFailed` "dbus: connection closed by user" at every quit. `dbus.Connect` already dials without the context (`dialWithoutContext`). (2) `ibusContext.Close` called `Destroy` of `org.freedesktop.IBus.InputContext`, which IBus does not declare: it is on `org.freedesktop.IBus.Service`, which every IBus object extends. The portal answered "No such method", and so does ibus-daemon (hidden by (1)); the context lived until the connection ended. And ibus-portal (IBus 1.5.35) answers `Service.Destroy` with `UnknownMethod` "not implemented" after it destroyed the context: its handler (`portal/portal.c`, `ibus_portal_context_handle_destroy`) returns `FALSE`.
**Read:** SPEC §8.3, §12.10 (the row of IBus and Fcitx5), §14.4; `internal/dbus/{bus,ibus}.go`, `internal/dbus/atspi/bridge.go` (the other caller of `ConnectAddress`), `internal/platform/linux/ime/bridge.go`.
**Tasks:** (done in the step) `ConnectAddress` dials, authenticates and says Hello through `dialWithoutContext`: ctx bounds the wait and does not end the connection, and it fails with `DBusConnectFailed` (with the address) when ctx ends first; the AT-SPI bridge closes its accessibility bus itself (`disconnect`), as before, and its comment says so. `ibusContext.Close` and the clean-up of a failed open call `org.freedesktop.IBus.Service.Destroy`; an answer `org.freedesktop.DBus.Error.UnknownMethod` counts as done (`destroyedAnyway`). The tests of the real IBus with the build tag `glutter_ibus`. SPEC §12.10, §17; CLAUDE.md ("Commands", "Testing notes"); README.
**Tests:** `dbus.TestConnectAddressOutlivesItsContext` (a call after the context ended; "connection closed by user" before), `TestConnectAddressStopsWaitingWhenItsContextEnds` (a socket that never answers: `DBusConnectFailed` when ctx ends, with the address), `TestConnectAddress` (the routes of `DBusAddressDialFailed` and `DBusAddressAuthFailed`), `TestIBusCloseDestroysTheContextAndStopsTheEvents` (five rows, the portal and the private bus, with the bridge's context cancelled before `Close`: `Service.Destroy` once and never `InputContext.Destroy`; the portal's "not implemented" and a context already gone count as done; another failure is reported), `TestIBusOnTheRealWire` (Destroy only on the service interface). **IBus tests** (Linux, the real ibus-daemon and ibus-portal on private buses): `TestRealIBusClosesTheInputContextAfterItsContextEnds` (the private bus and the portal: `Close` succeeds after the context ended, and the portal's context is gone; both failed before, with the two errors of the issue).
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 48.1: Emetos quits on a desktop with IBus and logs nothing about the input method.
**Done when:** the default "Done when". No release of its own: 1.17.5 is made by 48.2.

### 48.2 The release of a gesture has no button down
**Goal:** `gluttertest`'s `TestGesture.Up` and `Cancel` send the event with no button down, as every platform and Flutter's `TestPointer` do, and no platform of Glutter sends a release with a button down.
**Why:** `TestGesture.Up` sent the `PointerUpEvent` with the buttons of the press (`eventOpts` copies `GestureOpts.Buttons`), so a test of code that reads the button of a release from the event saw the button that was pressed, where a desktop sends none: Emetos's terminal reported every release of the secondary and the middle button to a program that tracks the mouse as a release of the primary one, and its tests passed (entry 3 of Emetos's list, 2026-11-17). `Cancel` had the same. Flutter's `TestPointer.up` and `cancel` make the event without buttons. The same mistake was looked for in every platform's pointer code: Linux, Windows, macOS and the web send a release with no button (their tests check it), Android sends the button state of the event as Flutter does, and iOS gave an indirect pointer's click (a mouse or a trackpad on an iPad) the primary button at every phase, its up and cancel included, where Flutter reads `UIEvent.buttonMask`, which has no button at the end of the click.
**Read:** SPEC §17, §30 (the touches of iOS, "Decided in step 35.4"); `gluttertest/gestures.go`, `internal/platform/ios/touch.go`, the pointer code of each platform (`internal/platform/linux/input/pointer.go`, `windows/pointerstate.go`, `macos/mouse.go`, `web/pointer.go`, `android/touch.go`); Flutter's `flutter_test/lib/src/test_pointer.dart` `TestPointer.up` and `cancel`, and the engine's `FlutterViewController.mm` `dispatchTouches:`.
**Tasks:** (done in the step) `TestGesture.Up` and `Cancel` send `Buttons: 0`; a test that wants other buttons on the release sends the event itself. iOS's `touchTracker.convert` gives an indirect pointer the primary button only at its down and moves. SPEC §30; README.
**Tests:** `gluttertest.TestTheReleaseOfAGestureHasNoButtonDown` (touch, the mouse's primary, secondary, middle and two buttons, the stylus's secondary: the down and the move have the buttons of the press, the up and the cancel none; four of the six rows failed before); `ios.TestTouchReleaseHasNoButtonDown` (an indirect pointer's click ended and cancelled, a finger, the Pencil; plain Go, run on Linux; the click's rows failed before). The release of each other platform is in its existing tests: `windows.TestPointerTracker` and `TestPointerTrackerMouseButtons`, `macos.TestMouseSequences`, `web.TestPointerInputSequences`, `input.TestPointerEnterMotionButtonsLeave` (Linux), `android.TestTouchProcessor`; and, new, `input.TestPointerReleaseHasNoButtonDown` (Linux: the primary, secondary and middle button pressed alone and released).
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 48.2: Emetos's terminal tests with `Up` instead of the release sent by hand.
**Done when:** the default "Done when". Release **1.17.5** (`v1.17.5` on the commit of `step-48.2`), and M48 is published.

## M49: Fixes found by Fishball (1.17.6)

This milestone is for the Linux machine. The owner passed on an entry of Fishball's list of Glutter issues on 2026-11-18: "The software renderer makes every picture's mipmaps again on every frame", in 1.17.4. The fix is in `internal/gpu/soft` and in every renderer that draws with it frame after frame, so each platform's software renderer gets a test of the issue: the Linux machine writes and runs Linux, Windows (Wine), Android (emulator) and the web; macOS and iOS are step 50.1, the Mac's.

### 49.1 The software renderer keeps the mipmaps of a picture across frames
**Goal:** a picture that the software renderer draws scaled down, frame after frame (a spinner over it), has its mipmap chain made once and kept while it is drawn, on every platform's software renderer; the reproduction of the issue passes on every platform the Linux machine runs.
**Why:** `soft.renderInto` made a new map of mipmap chains for every call, and the renderers call it for every frame (`shmwindow` and `offscreen.Surface` once for each damaged rectangle of a frame), so `levels` made the whole chain of every image the region touched, again: for a picture of 1024 x 768 about 5 ms and 1.3 MB of garbage a frame (Fishball's numbers of 2026-11-18), at the rate of the animation. The issue proposes keeping the chains across frames keyed by the image, as `gpu.KeyOfImage` keys the GPU renderers' textures, and dropping a chain when its image is disposed. Chosen: a `soft.Cache` that a renderer keeps, keyed by `gpu.KeyOfImage`; a chain goes when its image has not been drawn for `gpu.IdleFrames` frames (as the GPU renderers' textures), when the handle that last drew it is disposed (Dispose only marks a handle, and clones share the pixels: a clone drawn again makes the chain again), and the oldest while the levels are over a budget; and only the levels a draw needs are made (the old chain went down to one pixel for any draw of the image, at its size too).
**Read:** SPEC §9.1 (Images), §9.2, §9.6, §9.9, §17; `internal/gpu/soft/{soft,image,gradient}.go`, `internal/gpu/images.go` (`KeyOfImage`, `IdleFrames`), `internal/gpu/explicit/resources.go` (`endFrame`), the renderers `internal/gpu/{shmwindow,gdiwindow,nativewindow,canvas2d}/renderer.go`, `offscreen/surface.go`, `internal/engine/shm_renderer.go`; `internal/issues/atlasfull.go` and its runners (the model of the reproduction).
**Tasks:** (done in the step) `soft.Cache` (`NewCache`, `RenderInto`, `Render`, `EndFrame`, `Stats` with `CacheStats`, `MipBudget` 64 MB), safe on several goroutines; `Render` and `RenderInto` draw with a cache of their own, as before; a chain makes the levels a draw needs. The renderers keep one cache and end a frame after each: `shmwindow`, `gdiwindow`, `nativewindow`, `canvas2d` (each with `MipmapStats`) and `offscreen.Surface`. The reproduction `internal/issues/softmips.go` (`soft-mipmaps`): eight frames of 640 x 480, a spinner turning over a picture of 1024 x 768 drawn at half its size with medium quality, in layers of their own, then another picture of the same size, then the first again; the report has, for each frame, the chains it made and the chains the renderer holds, the hashes of a band of the picture and of the spinner's box, and whether the picture's first block has its color; `Problems`, `Lines`, `ParseSoftMipmaps`, `RunSoftMipmaps`. A runner on each platform: `engine.TestDisplayKeepsTheMipmapsOfAPicture` (the engine's software renderer in an app of its own on a Wayland compositor and an X server, with MIT-SHM and with XPutImage; `CheckSoftRenderer` keeps each frame's buffer on display and the cache's numbers, `SoftStats.KeepFrames`); `gdiwindow.TestWineKeepsTheMipmapsOfAPicture` (a window under Wine, read back with GetPixel); `examples/dev/android-parity` gets `GLUTTER_RENDERER=soft` (`nativewindow` into the window) and the issue, for `androidtest.TestAndroidKeepsTheMipmapsOfAPicture`; the page app `internal/gpu/canvas2d/canvaswebtest` (mode `issue`, the canvas read back with `getImageData`) for `canvas2d.TestBrowserKeepsTheMipmapsOfAPicture` in Chromium and Firefox. One pattern selects the issue on every platform: `-run KeepsTheMipmapsOfAPicture`. SPEC §9.2 ("Decided in step 49.1"), §17; CLAUDE.md ("Layout"); `docs/MANUAL-CHECKS.md` section 49.1.
**Tests:** `soft`: `TestCacheKeepsTheMipmapsOfAPicture` (the spinner's region of six frames over a picture: one chain, made once, with level 1 only, and the pixels of a drawing without a cache), `TestCacheMakesOnlyTheLevelsADrawNeeds` (six rows), `TestCacheSharesAChainBetweenClones`, `TestCacheDropsChains` (eight rows: idle, kept while drawn, disposed after and in the frame of a draw, a clone after the dispose, the budget, none drawn in the frame), `TestCacheOnSeveralGoroutines` (race), `TestCacheFailsAsTheFunctionsDo` (routes), `BenchmarkSpinnerOverAPicture`; `issues`: `TestSoftMipmapsProblems` (a good report and twelve ways a renderer can be wrong), `TestSoftMipmapsReportIsReadBackFromItsLines`, `TestParseSoftMipmapsRejectsALineThatDoesNotRead` (route), `TestRunSoftMipmaps` (routes), `TestRunSoftMipmapsOnTheSoftwareRenderer` (a window's way of drawing: passes with one cache, finds the issue with a cache for each frame); `TestRendererKeepsTheMipmapsOfAPicture` of `shmwindow`, `gdiwindow`, `nativewindow` and `canvas2d` (fake presenters), `offscreen.TestSurfaceKeepsTheMipmapsOfAPicture`; memory: `TestLeaksOffscreen` gets a new picture under a spinner in each frame (its handle disposed after the next) and a spinner over one picture. **Display tests** (Linux): Wayland, X11 with MIT-SHM and with XPutImage. **Wine tests:** the GDI window. **Emulator tests:** Android's software renderer. **Browser tests:** canvas2d in Chromium and Firefox.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 49.1: Fishball's spinner over a picture on the software renderer; the Wine test on a Windows PC.
**Done when:** the default "Done when". Release **1.17.6** (`v1.17.6` on the commit of `step-49.1`), and M49 is published.

## M50: The issue of M49 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M49 is published first, so the Mac has the reproduction. M47 is still open beside it: they do not depend on each other.

### 50.1 The software renderer keeps the mipmaps of a picture, on macOS and in the Simulator
**Goal:** the reproduction of step 49.1 (`internal/issues`, `soft-mipmaps`) passes with the software renderer of macOS and of iOS (`shmwindow` into IOSurfaces), with the same check as on the other platforms.
**Why:** 49.1 fixed the issue in `internal/gpu/soft` and made `shmwindow`, the software renderer of Linux, macOS and iOS, keep one `soft.Cache`; the reproduction ran on Wayland, X11, Windows (Wine), the Android emulator and the browsers. The IOSurfaces of macOS and iOS were left for the machine that runs them: the renderer code is the same as on Linux, so the tests are expected to pass; a platform that differs is a finding.
**Read:** step 49.1 and its entry in `docs/IMPLEMENTED.md`; `internal/issues/softmips.go`; `internal/engine/soft_issue_display_test.go` (the Linux runner: an app of its own through `engine.CheckSoftRenderer` with `SoftStats.KeepFrames`, which keeps each frame's buffer on display and the cache's numbers) and `export_test.go`; `internal/engine/display_darwin_test.go` (`TestDisplayRunDrawsWithSoftAndEndsWhenCancelled`, how the macOS display tests run the engine with soft); `internal/androidtest/issue_device_test.go` (`TestAndroidKeepsTheMipmapsOfAPicture`) and `drawIssue` of `examples/dev/android-parity/main.go` (an app that runs the reproduction on a device and a host that reads its report); `internal/iostest` (`sceneapp`, `scene_test.go`: `installed`, `Launch`, `Output`), `internal/engine/backends_ios.go` (`newSoftWindowRenderer`); SPEC §9.2 ("Decided in step 49.1"), §29.5, §30.
**Tasks:**
1. `engine.TestDisplayKeepsTheMipmapsOfAPicture` for macOS, in a `_darwin` display test file beside `display_darwin_test.go`: the engine with `Renderer: "soft"` and `CheckSoftRenderer` (with `KeepFrames`) draws the frames of `issues.SoftMipmapsScenes()` into an IOSurface, one frame each, and the report (`issues.RunSoftMipmaps` over the kept frames, by their index, as the Linux child does) has no `Problems`. Run it in a process of its own if the macOS display tests need the main thread (`mainthread.Main`). Run `go test -race -tags 'glutter_display debug_mode' -run KeepsTheMipmapsOfAPicture -v ./internal/engine`. Fix the test if the test is wrong; if macOS draws or keeps differently, it is the issue there: fix it in the library, with a version.
2. The macOS display tests of the software renderer (`go test -race -tags 'glutter_display debug_mode' -run Soft ./internal/engine`), which 49.1 could have broken and which only a Mac runs.
3. An app of the Simulator tests that runs the reproduction with the software renderer: `internal/iostest/issueapp` (or a mode of an existing app), which makes `shmwindow` over the window's IOSurface as `newSoftWindowRenderer` does, runs `issues.RunSoftMipmaps` with the renderer's `MipmapStats`, prints the lines of the report (`SoftMipmapsReport.Lines`) and then a line that says it is done, or a line of the failure with the error. Put the lines the app and the test agree on in `internal/issues`, beside `Env`, if 47.1 has not already.
4. `iostest.TestIOSKeepsTheMipmapsOfAPicture` (`glutter_ios`): installs the app, launches it with `GLUTTER_ISSUE=soft-mipmaps`, waits for the line of the end, parses the report with `issues.ParseSoftMipmaps` and fails for each of its `Problems`.
5. Record the answers of the Mac in section 49.1 of `docs/MANUAL-CHECKS.md`; SPEC §17 and CLAUDE.md name the iOS app once it exists.
**Tests:** **Display tests** (on the Mac): `engine.TestDisplayKeepsTheMipmapsOfAPicture` (macOS). **Simulator tests:** `iostest.TestIOSKeepsTheMipmapsOfAPicture`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and both tests pass there. No version unless the library changes.

## M51: Fixes found by mardp (1.17.8)

This milestone is for the agent on the owner's Mac: every issue is of macOS, and only a Mac builds a cgo app for it, signs it with an identity and answers the quit Apple events. On 2026-11-20 the owner passed on mardp's list of Glutter issues (`docs/GLUTTER-ISSUES.md` of mardp, on 1.17.7) and asked for the true ones to be fixed. Of its five entries four are true; the fifth ("The fake desktop serves only the Linux tray") is not: `gluttertest.FakeDesktop` replaces the platform's desktop on every platform, so a test of a `desktop.SystemTray` passes with the target platform macOS too (mardp's own window tests pass on the Mac with their Linux override removed). The documentation did not say so; step 51.3 says it and tests it.

### 51.1 glutter-macos builds a cgo app, signs it with an identity and builds for the minimum it writes
**Goal:** `glutter-macos build` (and `run`, `shot -bundle`, `perf`) builds an app whose packages need cgo when `CGO_ENABLED=1` is in the environment, signs it with an identity of `-sign`, and builds and writes the oldest macOS of `-min-macos` (12.0 by default) into both the plist and the cgo code.
**Why:** mardp's issues "glutter-macos builds without cgo", "glutter-macos signs only ad hoc" and "glutter-macos builds for the macOS that builds". `BuildOptions.compile` put `CGO_ENABLED=0` after the environment, so a cgo app did not build; `SignOptions.Identity` had no flag, and macOS ties Screen Recording and Accessibility to the signature, which an ad hoc build changes at every build; `LSMinimumSystemVersion` was always 12.0 while clang, which compiles the cgo code and links, built for the macOS of the machine (its default without `MACOSX_DEPLOYMENT_TARGET`), so the executable did not open on an older system. mardp works around all three in `scripts/build-app.sh`.
**Read:** SPEC §29.1 ("Decided in step 33.15"); `internal/mactool/{build,plist,sign}.go`, `cmd/glutter-macos/{app,build,shot}.go`.
**Tasks:** `mactool.BuildEnv` is the environment of the go command (GOOS, GOARCH, `CGO_ENABLED=0` unless the environment sets it, `MACOSX_DEPLOYMENT_TARGET`), used by `Build` and by `shot` without `-bundle`; `BuildOptions.MinMacOS` and `Info.MinSystemVersion` (checked: a version of at least 12.0, `MacOSBundleInvalid` otherwise); the flags `-sign` and `-min-macos` of the shared build flags. SPEC §29.1, README, CLAUDE.md.
**Tests:** `mactool.TestBuildEnv`, the plist's minimum and its errors, the flags into the options; on the Mac a cgo package built with `CGO_ENABLED=1` and `-min-macos 14.0`, whose executable's `minos` is 14.0.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac". No release of its own: 1.17.8 is made by the last step of M51.

### 51.2 macOS says why the app is asked to exit, and a logout is not cancelled
**Goal:** the app can tell the close button, its Quit (Cmd+Q, the app menu, the Dock) and the end of the session (logout, restart, shutdown) apart while it answers an exit request; a quit Apple event that the app agrees to is answered with no error, so a logout goes on.
**Why:** mardp's issue "Cmd+Q, the close button and a logout are one request on macOS". All three reached `OnExitRequested` through `OnCloseRequest` with nothing that told them apart, and `applicationShouldTerminate:` answered `NSTerminateCancel` before the app had decided: AppKit's handler of the quit Apple event then replies "User cancelled" (-128), which stops a logout even when the app quits (checked on the Mac with `osascript` and `«event aevtquit»` with the reason `logo`: the app quit and the reply was -128). The issue proposes `NSTerminateLater` and `replyToApplicationShouldTerminate:`; a reply YES makes AppKit end the process with `exit` before `Run` returns, so the app's code after `RunApp` would not run.
**Read:** SPEC §8.7 ("Closing"), §29.8 ("Decided in step 33.6", *Quit*); `ui/platform_dispatcher.go` (`RequestClose`), `ui/lifecycle.go`, `internal/platform/platform.go` (`Handler`), `internal/engine/engine.go` (`OnCloseRequest`), `internal/platform/macos/{classes,platform}_darwin.go`, `gluttertest/windows.go`, `internal/platform/fake/events.go`.
**Tasks:** `ui.AppExitReason` and `PlatformDispatcher.ExitRequestReason`/`RequestCloseFor`; `platform.CloseReasonHandler`, which the engine implements; macOS installs its own handler of the quit Apple event, reads the reason (`keyAEQuitReason`), asks the windows and replies `userCanceledErr` only when the app refuses; `applicationShouldTerminate:` asks with the reason Quit. `gluttertest.Tester.RequestWindowCloseFor` and the fake's `CloseRequestEvent.Reason`. SPEC §8.7, §29.8, §12.10; README.
**Tests:** the dispatcher's reason during and after the request, the engine's handler, the fake event; on the Mac (`glutter_display`) the quit Apple event with each reason, an app that refuses (the reply -128) and one that agrees (no error, the loop ends), and Cmd+Q's reason.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 51.2: a Glutter app that agrees to quit does not stop a logout.
**Done when:** the default "Done when" with the checks "On a Mac". No release of its own.

### 51.3 The fake desktop's tray on every platform
**Goal:** the documentation of `gluttertest.FakeDesktop` says that it replaces the platform's desktop (the D-Bus services, the Windows and macOS desktop, the web's and Android's) on every platform, and a test shows the fake tray with each target platform.
**Why:** mardp's issue "The fake desktop serves only the Linux tray" took the D-Bus of the fake for the Linux tray and set the target platform to Linux in its tests; `desktop.InstallBus` already drops the platform's desktop.
**Read:** `gluttertest/desktop.go`, `desktop/install.go`, `desktop/tray.go`.
**Tasks:** the doc comments of `FakeDesktop` and `InstallBus`; SPEC §17 (the fake desktop), README.
**Tests:** `gluttertest.TestFakeDesktopTrayOnEveryTargetPlatform`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when". Release **1.17.8** (`v1.17.8` on the commit of `step-51.3`), and M51 is published.

## M52: Fixes found by Fishball (1.17.9)

This milestone is for the Linux machine. On 2026-11-20 the owner passed on an entry of Fishball's list of Glutter issues, on 1.17.6: "A string built on every layout and paint". It is true, and the same fault was in the dispatch of a pointer event. The code is the framework's, plain Go that every platform runs, so the reproduction runs in the test process where the test process is the platform (Linux, Windows under Wine, WebAssembly under Node) and in an app where it is not (Android, the browsers); macOS and iOS are step 53.1, the Mac's.

### 52.1 Layout, paint and dispatch build no context string unless something panicked
**Goal:** the recovery points of the layout, resize and paint of a render object, and of the dispatch of a pointer event to each target of a hit test, allocate nothing when nothing panics; a panic is still reported with the same context ("during PerformLayout()", "during paint()", "while dispatching a pointer event to <target>").
**Why:** `RenderObjectBase.guard` built `"during "+method+"()"` for `foundation.Guard` on every call: on every `Layout`, `PerformResize` and `Paint` of every render object, in release builds too. A CPU profile of a scroll frame of Fishball's editor with 150 pictures spent 27% of the frame in `runtime.concatstring3` from it (Fishball, fix/smooth-generation, 2026-11-20). `GestureBinding.DispatchEvent` had the same fault for each target of every pointer event, and worse: the context named the target with `foundation.DescribeIdentity`, whose `RuntimeTypeName` runs regular expressions (11 allocations a target). `rawViewElement.updateChild` built `"while building "+e.String()` for each build of a view. The issue proposes passing the method's name to `Guard` and building the context in the recover path; `foundation.GuardLazy`, made in step 17.4 for the build of an element, already takes the context as a function, and a function literal passed to it does not escape.
**Read:** SPEC §14.2, §15, §17; `foundation/error_report.go` (`Guard`, `GuardLazy`), `rendering/object.go` (`guard`), `gestures/binding.go` (`DispatchEvent`), `widgets/view.go` (`updateChild`); `internal/issues/softmips.go` and its runners (the model of the reproduction); `internal/renderhost`.
**Tasks:** (done in the step) `guard`, `DispatchEvent` and `updateChild` call `foundation.GuardLazy` with the context as a function literal. The reproduction `internal/issues/guardallocs.go` (`guard-allocs`): a parent with 200 leaves through the pipeline of `renderhost`'s binding with an error reporter, as an app's; the allocations of a frame of layout (leaves that size themselves), of resize (leaves sized by their parent: `PerformResize` and `PerformLayout`) and of paint, less those of a frame with no leaves, divided by 200; the allocations of a dispatch of a pointer event to 200 targets less those to none; the least of five runs of ten frames, with `GOMAXPROCS` 1 while it counts; and for each case the context of the report of a panic in one child. The report says whether the build is a debug build, whose check of the constraints of each `Layout` makes two allocations (Flutter's assert). `Problems`, `Lines`, `ParseGuardAllocs`, `RunGuardAllocs`. A runner on each platform: the test `issues.TestLaysOutAndPaintsWithoutBuildingAString` in the test process (Linux; Windows under Wine through `scripts/wine-exec.sh`; WebAssembly under Node through `scripts/test-wasm.sh`); `examples/dev/android-parity` gets the issue (any renderer; no frame) for `androidtest.TestAndroidLaysOutAndPaintsWithoutBuildingAString`; the page app `internal/gpu/canvas2d/canvaswebtest` (mode `issue`, in the page's Go with no canvas) for `canvas2d.TestBrowserLaysOutAndPaintsWithoutBuildingAString` in Chromium and Firefox. One pattern selects the issue on every platform: `-run LaysOutAndPaintsWithoutBuildingAString`. SPEC §14.2 ("Decided in step 52.1"), §17; README; `docs/MANUAL-CHECKS.md` section 52.1.
**Tests:** `rendering.TestGuardAllocatesNothingWithoutAPanic` (no owner, an owner without a reporter, one with a reporter; the three methods: one allocation each before); `issues`: `TestGuardAllocsProblems` (a good release and debug report, the noise of other goroutines, and eleven ways to be wrong), `TestGuardAllocsReportIsReadBackFromItsLines`, `TestParseGuardAllocsRejectsALineThatDoesNotRead` (route), `TestLaysOutAndPaintsWithoutBuildingAString` (before the step, release: layout 1, resize 2, paint 1, dispatch 11 a target; debug: 3, 4, 1, 11); the context of each report is in the existing tests of the recovery points, unchanged. **Wine tests:** the test of the issue under Wine, both modes. **Web:** under Node, both modes; **browser tests:** Chromium and Firefox. **Emulator tests:** Android. **Display tests:** none: the reproduction needs no display.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 52.1: Fishball's profile of the scroll frame.
**Done when:** the default "Done when". Release **1.17.9** (`v1.17.9` on the commit of `step-52.1`), and M52 is published.

## M53: The issue of M52 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M52 is published first, so the Mac has the reproduction.

### 53.1 Layout, paint and dispatch build no context string, on macOS and in the Simulator
**Goal:** the reproduction of step 52.1 (`internal/issues`, `guard-allocs`) passes on macOS (darwin/arm64) and in the iOS Simulator, with the same check as on the other platforms.
**Why:** 52.1 fixed the issue in `rendering`, `gestures` and `widgets`, plain Go that every platform runs; the reproduction ran on Linux, under Wine, under Node, in Chromium and Firefox and on the Android emulator. What Go code allocates can differ with the architecture and the build (iOS links a c-archive with cgo), so each platform runs the reproduction; a platform that differs is a finding.
**Read:** step 52.1 and its entry in `docs/IMPLEMENTED.md`; `internal/issues/guardallocs.go` and `guardallocs_test.go`; `drawIssue` of `examples/dev/android-parity/main.go` and `TestAndroidLaysOutAndPaintsWithoutBuildingAString` of `internal/androidtest/issue_device_test.go` (an app that runs the reproduction on a device and a host that reads its report); `internal/iostest/issueapp/main.go` (`run`) and `internal/iostest/issue_test.go` (`runIssue`, `TestIOSKeepsTheMipmapsOfAPicture`); SPEC §17, §30.
**Tasks:**
1. macOS: the test process is the platform, so nothing is written: run `go test -race -run LaysOutAndPaintsWithoutBuildingAString -v ./internal/issues`, and again with `-tags debug_mode`. A failure is a finding: read the lines of the report (the allocations of each case), find with a memory profile (`-memprofile`, `-memprofilerate=1`) what allocates, and fix it in the library, with a version.
2. iOS: a `case issues.GuardAllocsName` in `run` of `internal/iostest/issueapp` that returns `issues.RunGuardAllocs().Lines()` (it draws nothing; the app prints the lines and `issues.DoneLine` as for the other issues), and the issue in the list of the error of an unknown issue.
3. `iostest.TestIOSLaysOutAndPaintsWithoutBuildingAString` (`glutter_ios`) beside `TestIOSKeepsTheMipmapsOfAPicture`: `runIssue` with `issues.GuardAllocsName`, `issues.ParseGuardAllocs`, a test error for each of its `Problems`. Run `go test -p 1 -tags 'glutter_ios debug_mode' -run LaysOutAndPaintsWithoutBuildingAString -v ./internal/iostest`. Fix the test if the test is wrong; if iOS allocates where the other platforms do not, it is the issue there: fix it in the library, with a version.
4. Record the answers of the Mac in section 52.1 of `docs/MANUAL-CHECKS.md`; SPEC §17 names the issue's iOS runner.
**Tests:** **macOS:** `issues.TestLaysOutAndPaintsWithoutBuildingAString` in both modes. **Simulator tests:** `iostest.TestIOSLaysOutAndPaintsWithoutBuildingAString`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and both tests pass there. No version unless the library changes.

## M54: Fixes found by Theatro (1.17.10)

This milestone is for the Linux machine. On 2026-11-22 the owner passed on three entries of Theatro's list of Glutter issues, on 1.17.9: "The fake desktop does not tell a test the options of a file chooser", "The fake desktop has no OpenURI portal" and "A window cannot be activated with a token from another process". All three are true. The first two are in `gluttertest`, which runs in the test process on the developer's machine, so their tests run wherever a test process runs here (Linux; Windows under Wine; WebAssembly under Node), with each target platform; Android and iOS run no test process of an app, and macOS's is step 55.1. The third is of the Linux desktop only: an activation token exists on Wayland (`xdg_activation_v1`) and X11 (startup notification); Windows, macOS, the web, Android and iOS have none, and a token given there is ignored.

### 54.1 The fake desktop tells a test the options of each file dialog
**Goal:** a test reads what the app asked of each file dialog: the method (`OpenFile`, `SaveFile`, `SaveFiles`), the title, the accept label, the filters and the one chosen first, whether it chooses several and whether it chooses folders, the folder it opens in, the name and the file it starts with, the names of `SaveFiles`, and whether it is modal; and whether the test has answered it.
**Why:** Theatro's issue: the fake answered `desktop.OpenFiles` but kept only the request path, so a test could not check that the add dialog opens in the folder chosen last (Theatro's SPEC D9); Theatro wraps `desktop.OpenFiles` in its own function to record the options.
**Read:** SPEC §8.9 (file dialogs), §17 (the fake desktop); `gluttertest/desktop.go`, `desktop/file_chooser.go`.
**Tasks:** `gluttertest.FakeFileChooser` and `FakeDesktop.FileChoosers()`, decoded from the portal's arguments (the options of `OpenFile`, `SaveFile` and `SaveFiles`: `current_folder`, `filters`, `current_filter`, `multiple`, `directory`, `accept_label`, `modal`, `current_name`, `current_file`, `files`; the paths without their closing NUL); the dialogs stay in the list after the test answers them, with `Answered`. SPEC §17, README.
**Tests:** `gluttertest.TestFakeDesktopFileChooserOptions` (each method, with every option and without any; answered and cancelled dialogs; with each target platform). **Wine tests:** the same test under Wine, in both modes (`GOOS=windows go test -exec "$PWD/scripts/wine-exec.sh" -p 1 -run FakeDesktop ./gluttertest`; `scripts/test-windows.sh` runs only the packages with files for Windows, which `gluttertest` has not). **Web:** `scripts/test-wasm.sh` in both modes. **Display, emulator, browser tests:** none (no display; the fake runs in the test process).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when". No release of its own: 1.17.10 is made by step 54.3.

### 54.2 The fake desktop answers OpenURI
**Goal:** with a fake desktop, `desktop.OpenURI` reaches the fake's OpenURI portal and never starts a program; the test reads the URIs the app opened and chooses how the portal answers: it opens (the default), the user cancels the app chooser (`OpenURI` returns nil), the portal fails, or there is no portal (both `OpenURIUnavailable`, since the fallback to `xdg-open` starts nothing; the metadata `portalTag` tells them apart).
**Why:** Theatro's issue: the fake had no `org.freedesktop.portal.OpenURI`, so a widget test's `desktop.OpenURI` went past the fake's bus to `xdg-open`, which could open a window on the developer's desktop, and the test could not see the URI; Theatro calls `desktop.OpenURI` through a function that its tests replace. `desktop.InstallBus` replaced the bus but kept the program runner.
**Read:** SPEC §8.9 (`OpenURI`), §17; `desktop/open_uri.go`, `desktop/install.go`, `desktop/services.go`, `gluttertest/desktop.go`.
**Tasks:** `InstallBus` replaces the runner with one that starts nothing (the fallback then fails with `OpenURIUnavailable`, whose cause is the sentinel `ProgramNotStarted`); the fake handles `OpenURI.OpenURI` and records the URI; `FakeDesktop.OpenedURIs()`, `FakeDesktop.SetOpenURIAnswer(FakeOpenURIAnswer)` (`FakeOpenURIAnswerUnspecified`, the default, which opens; `FakeOpenURIAnswerOpens`, `FakeOpenURIAnswerCancelled`, `FakeOpenURIAnswerFails`) and `FakeDesktop.DisableOpenURI()`. SPEC §17, README.
**Tests:** `gluttertest.TestFakeDesktopOpenURI` (opens, cancelled, fails with its route, no portal with its route, with each target platform); `desktop.TestInstalledBusStartsNoProgram` (route). **Wine tests**, **Web:** as in 54.1.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when". No release of its own.

### 54.3 A window is activated with a token of another process
**Goal:** `ui.WindowAction{Kind: WindowActionActivate, Token: t}` activates the window with the token `t` that another process got from the desktop and handed to the app: on Wayland `xdg_activation_v1.activate` with `t` (no token of its own is asked for), on X11 the window's `_NET_STARTUP_ID` is set to `t` and the `_NET_ACTIVE_WINDOW` request carries the time of the startup id (`..._TIME<time>`). An empty token keeps today's behavior. Windows, macOS, the web, Android and iOS ignore the token.
**Why:** Theatro's issue: when a second Theatro hands its argument to the running one, the running one activates its window, but Wayland's `activate` always made a token of its own, with no input of the user behind it (the last serial of this app, from long ago), so a compositor that prevents focus stealing refuses it. The token that should be used is the one the second process was started with (`XDG_ACTIVATION_TOKEN` on Wayland, `DESKTOP_STARTUP_ID` on X11), which desktop launchers and browsers set. On X11 the request carried the time 0, which a window manager that prevents focus stealing treats as old.
**Read:** SPEC §8.7, §8.11 (activation), §8.3 (X11); `ui/window_info.go`, `internal/platform/linux/wayland/{extras,decoration,window}.go`, `internal/platform/linux/x11/window.go`, `internal/platform/linux/x11/wm_display_test.go` (its window manager), `internal/platform/linux/wayland/display_test.go` (`TestDisplayViewFocusFollowsTheActivatedWindow`).
**Tasks:** `ui.WindowAction.Token`; Wayland: `activate(token)`, a window that is being shown again keeps the token for its map; X11: `_NET_STARTUP_ID` (UTF8_STRING) and the time of the id in `_NET_ACTIVE_WINDOW`. Windows and macOS document that they ignore it. SPEC §8.3, §8.7, §8.11, §12.10 (a field Flutter's `activate` has not), README; `docs/MANUAL-CHECKS.md` section 54.3 (GNOME and KDE refuse a token of the app's own and take the launcher's).
**Tests:** Wayland (fake compositor): `TestActivationWithATokenOfAnotherProcess` (the token is used and none is asked for; a window being shown again uses it at its map; without the protocol nothing). X11: the time of a startup id (table). `gluttertest.TestWindowActionsKeepTheActivationToken` (a test of an app sees the token). **Display tests** (one pattern, `-run ActivatesWithATokenOfAnotherProcess`): Wayland `TestDisplayActivatesWithATokenOfAnotherProcess` on sway (a token that another client of the compositor got is taken for the window, which sway marks urgent: the headless sway has no input device, so no token carries a user's input and none gives the focus; a token sway never gave does nothing); X11 `TestDisplayActivatesWithATokenOfAnotherProcess` (the test window manager reads `_NET_STARTUP_ID` and the time of the request). **Wine, emulator, browser tests:** none: the platforms have no token (the field is ignored; the existing Windows activation tests run unchanged in `scripts/test-windows.sh`).
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 54.3.
**Done when:** the default "Done when". Release **1.17.10** (`v1.17.10` on the commit of `step-54.3`), and M54 is published.

## M55: The issues of M54 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of fixed issues for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M54 is published first, so the Mac has the fixes.

### 55.1 The fake desktop's file dialogs and OpenURI, on macOS
**Goal:** the tests of steps 54.1 and 54.2 pass in the test process on macOS (darwin/arm64), where the fake desktop replaces the macOS desktop (NSWorkspace, the open and save panels).
**Why:** 54.1 and 54.2 changed `gluttertest` and `desktop.InstallBus`, plain Go that the test process of every desktop runs; they ran on Linux, under Wine and under Node. On the Mac `desktop` has the macOS desktop in place of the bus until `InstallBus` drops it, so a mistake there shows only on a Mac (for example a call that reaches NSWorkspace). The token of step 54.3 has no form on macOS or iOS (AppKit's activation takes none), and iOS runs no test process of an app, so neither is part of this step.
**Read:** steps 54.1 and 54.2 and their entries in `docs/IMPLEMENTED.md`; `gluttertest/desktop.go`, `gluttertest/desktop_test.go`, `desktop/install.go`; SPEC §17.
**Tasks:**
1. Run `go test -race -run 'FakeDesktop|InstalledBus' -v ./gluttertest ./desktop`, and again with `-tags debug_mode`. Nothing is written: the tests exist.
2. A failure is a finding: if the test is wrong, fix the test; if the fake reaches the macOS desktop (a URI opened in a browser of the Mac, a panel), fix `desktop.InstallBus` or the fake, with a version.
3. Record the result in `docs/IMPLEMENTED.md`'s entry of this step.
**Tests:** **macOS:** `gluttertest.TestFakeDesktopFileChooserOptions`, `gluttertest.TestFakeDesktopOpenURI`, `desktop.TestInstalledBusStartsNoProgram`, in both modes. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and the tests pass there. No version unless the library changes.

## M56: Fixes found by Theatro on macOS (1.17.11)

This milestone is for the agent on the owner's Mac. On 2026-11-22 the owner passed on one entry of Theatro's list of Glutter issues, on 1.17.10: "The system's open-URL and open-file events on macOS". It is true: on macOS a click on a link of a scheme an app handles and a double click on a document of its type reach the app as Apple events (`application:openURLs:`), not as arguments; Glutter did not deliver them, and `glutter-macos build` wrote no `CFBundleURLTypes` or `CFBundleDocumentTypes`, so `Theatro.app` could not be the handler of magnet links and `.torrent` files. The event is macOS's: Linux, Windows and the web give the same things as arguments, which an app reads from `os.Args`; Android's intents and iOS's `application:openURL:options:` are not part of this milestone.

### 56.1 The system's requests to open URLs and files, on macOS
**Goal:** an app hears what the system asks it to open, also what started it: `ui.OpenRequest{URLs, Files}` through `PlatformDispatcher.AddOpenRequestListener`, which keeps the requests that come before the first listener; macOS sends them from `application:openURLs:`; `glutter-macos build -url-scheme s -doc-type "NAME=ext[,ext...][:viewer|editor]"` writes the schemes and the document types into the plist.
**Why:** Theatro's issue (above). Without the event a link is pasted or dropped on the window; without the plist keys macOS never offers the app.
**Read:** SPEC §8.7, §29.1, §29.8, §29.13, §12.10; `ui/platform_dispatcher.go`, `internal/platform/platform.go` (`CloseReasonHandler`, the model), `internal/platform/macos/classes_darwin.go`, `internal/mactool/plist.go`, `cmd/glutter-macos/app.go`; Flutter's `FlutterAppDelegate.mm` (`application:openURLs:`).
**Tasks:**
1. `ui.OpenRequest`, `PlatformDispatcher.AddOpenRequestListener` and `DispatchOpenRequest` (pending requests go to the first listener; each listener gets a copy).
2. `platform.OpenRequestHandler` and `platform.OpenRequest`; the engine's handler; the fake's `OpenRequestEvent`; `gluttertest.Tester.SendOpenRequest`.
3. macOS: `application:openURLs:` in the app delegate (files as paths, the other URLs as written; a request before `Run` waits).
4. `mactool.Info.URLSchemes` and `DocumentTypes`, `BuildOptions`, the flags `-url-scheme` and `-doc-type`, with their checks.
5. `examples/dev/macos-open`, which lists what it was asked to open.
6. SPEC §8.7, §12.10, §29.1, §29.8, §29.13; README; `docs/GUIDE.md`; `docs/MANUAL-CHECKS.md` section 56.1.
**Tests:** one pattern, `-run 'OpenRequest|OpenEvents|LaunchServices'`. `ui`: the listeners and the pending requests. `internal/platform`: `TestOpenRequestGoesToAHandlerThatTakesIt`. `internal/platform/fake`: the event. `internal/engine`: `TestAnOpenRequestReachesTheApp`. `gluttertest.TestOpenRequestReachesTheApp` (with each target platform). `internal/platform/macos`: `TestOpenRequestOf`. `internal/mactool`: the plist with the keys (read back by `plutil`), what it refuses (route). `cmd/glutter-macos`: the flags (route of a bad `-doc-type`). **Display tests (macOS):** `internal/platform/macos` `TestOpenEventsReachTheHandler` (the real Apple events `GURL` and `odoc`, sent to the test process) and `TestOpenRequestBeforeRunWaitsForTheHandler`; `examples` `TestLaunchServicesSendsTheAppItsLinksAndDocuments` (a bundle registered with Launch Services, a document that starts the app, a link and two documents to the running app, through `open`). **Web:** `scripts/test-wasm.sh` in both modes (the `ui` and `gluttertest` tests under Node). **Linux, Wine:** step 57.1. **Emulator, Simulator, browser tests:** none: the platforms send no request, and they run no test process of an app.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 56.1 (the Finder's double click, the Dock, a browser's link, the default app).
**Done when:** the default "Done when" with the checks "On a Mac". Release **1.17.11** (`v1.17.11` on the commit of `step-56.1`), and M55 and M56 are published.

## M57: The issue of M56 on the Linux machine

This milestone is for the Linux machine (the owner's rule of 2026-11-15, with the roles turned around: a test is run on the machine that can run it). M56 is published first.

### 57.1 The open requests in the test process on Linux and under Wine
**Goal:** the tests of step 56.1 that are plain Go pass on Linux and under Wine, where `gluttertest` runs the test process of an app that also ships for macOS.
**Why:** 56.1 changed `ui`, `internal/platform`, `internal/platform/fake`, `internal/engine` and `gluttertest`; they ran on the Mac and under Node. An app's tests that send an open request (`Tester.SendOpenRequest`) run on the developer's machine, whatever it is. The Linux and Windows platforms send no request (the links and the files are arguments there), so there is no display test and no Wine test of a window.
**Read:** step 56.1 and its entry in `docs/IMPLEMENTED.md`; SPEC §8.7 ("Open requests").
**Tasks:**
1. Run `go test -race -run 'OpenRequest' -v ./ui ./internal/platform ./internal/platform/fake ./internal/engine ./gluttertest`, and again with `-tags debug_mode`; under Wine `GOOS=windows go test -exec "$PWD/scripts/wine-exec.sh" -p 1 -run OpenRequest ./ui ./gluttertest`, in both modes. Nothing is written: the tests exist.
2. Run the full list of rule 8 (the Linux machine's), which the Mac could not: `scripts/test-windows.sh`, the display tests, the emulator tests that the steps since M54 list.
3. A failure is a finding: fix it, with a version. Record the result in `docs/IMPLEMENTED.md`.
**Tests:** as in the tasks.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when", and the tests pass there. No version unless the library changes.

## M58: Fixes found by Theatro (1.17.12)

This milestone is for the Linux machine. On 2026-11-25 the owner passed on an entry of Theatro's list of Glutter issues: "A hover for a motion event that did not move the pointer (Linux)". It is true on Wayland, and the same fault was in the Windows, macOS and web backends, which make their pointer data themselves; X11 already reported a pointer only at a new place, and Android and iOS run the engine's converter, which drops such a hover. The reproduction runs through each platform's own input path; macOS (AppKit) and iOS (the Simulator) are step 59.1, the Mac's.

### 58.1 A motion that does not move the pointer makes no hover
**Goal:** a motion of a mouse to the place it already has reaches the framework as nothing, on every platform: no `PointerHoverEvent` with a delta of 0. A move (a button down) that does not move is still sent, as Flutter's engine sends it, and so are a scroll signal where the pointer is and the motion of a locked pointer (a hover with a delta at a place that does not change).
**Why:** Theatro's issue: `input.PointerBatcher.Motion` made a hover of every `wl_pointer.motion`, also of one at the place the pointer had. GNOME's mutter sends such motions while the window under a pointer that does not move redraws, so a widget that redraws all the time (Theatro's video) got a stream of hovers while the mouse did not move, and the player's bars and pointer never hid on GNOME (Theatro took a hover at the place of the last one as no movement, `playerview/screen.go`). Flutter's engine drops a hover whose place did not change (`PointerDataPacketConverter`, `LocationNeedsUpdate`) for every native embedder. Glutter's desktops make their final data themselves: Windows (which sends `WM_MOUSEMOVE` when a window under the pointer changes) and macOS made a hover of every motion message and a hover at the place of the add they synthesize before a pointer's first move; the web did as Flutter's web engine does, a hover for every `pointermove`.
**Read:** SPEC §8.5 (the Wayland pointer), §12.10 (the rows of `PointerDataPacketConverter`), §17 (reported issues on every platform), §23.4, §24.13 (the dev events), §25.6; `internal/platform/linux/input/pointer.go`, `internal/platform/linux/x11/input.go` (`moveTo`), `internal/platform/pointerconv/pointerconv.go`, `internal/platform/windows/pointerstate.go`, `internal/platform/macos/mouse.go`, `internal/platform/web/input_js.go`; Flutter's `lib/ui/window/pointer_data_packet_converter.cc` (the case `kHover`).
**Tasks:** (done in the step) `PointerBatcher.Motion` makes no hover for a motion to the place the pointer has (Wayland and X11); `pointerconv.DropStillHovers` drops a hover that is no signal and has no delta, and Windows (`pointerTracker.takeForFramework`), macOS (`pointerMachine.takeForFramework`) and the web (`Platform.postPointer`) apply it where they hand their data to the framework, so the ported tests of the embedders keep Flutter's expectations; the web's is a deviation from Flutter's web engine (`// Deviation:`, §12.10). The reproduction `internal/issues/stillhover.go` (`still-hover`): an enter at a first place and a motion to each of ten places, four at the first, three at a second and three a pixel from the second; the report is the hovers of the mouse that reached the framework; the check wants one hover at each place after the first, with the delta from the hover before, and at most one at the first, as the first event (a browser's first `pointermove`); `StillHoverSteps`, `StillHoverReportOf`, `RunStillHover` (a mouse in the runner's process), `Problems`, `Lines`, `ParseStillHover`. The Android dev event `hover:x,y`: the Java view dispatches a hover move of a mouse (`ACTION_HOVER_MOVE`, `SOURCE_MOUSE`) as a generic motion event (`adb shell input` has no hover; `classes.dex` made again). One pattern selects the issue on every platform: `-run HoversOnlyWhenThePointerMoves`. SPEC §8.5, §12.10, §17, §24.13 ("Decided in step 58.1"); README; `docs/MANUAL-CHECKS.md` section 58.1.
**Tests:** `issues`: `TestStillHoverProblems` (a good report, a browser's, none, the issue, a move that did not arrive, a place where the mouse never was, a wrong delta, the places out of order), `TestStillHoverReportIsReadBackFromItsLines`, `TestParseStillHoverRejectsALineThatDoesNotRead` (route), `TestRunStillHover`; `pointerconv.TestDropStillHovers`; `input.TestPointerMotionWhereThePointerIsMakesNoHover` and `input.TestLinuxHoversOnlyWhenThePointerMoves` (the batcher at scale 1 and 1.5); `wayland.TestWaylandHoversOnlyWhenThePointerMoves` (the fake compositor; before the step: 4, 3 and 3 hovers at the three places); `windows.TestPointerTrackerHoversOnlyWhenThePointerMoves` and `macos.TestMouseMachineHoversOnlyWhenThePointerMoves` (plain Go, run on Linux too); `android.TestParseDevEvents` (the hover step). **Display tests:** X11 `TestDisplayHoversOnlyWhenThePointerMoves` (XTest motions through `xdotool`; the server sends an XI2 motion for each, at the same place too, and `moveTo` drops them). **Wine tests:** `windows.TestWineHoversOnlyWhenThePointerMoves` (`WM_MOUSEMOVE` to a window). **Emulator tests:** `androidtest.TestAndroidHoversOnlyWhenThePointerMoves` (the dev event `hover` over `examples/dev/input`). **Browser tests:** `web.TestBrowserHoversOnlyWhenThePointerMoves` (`pointermove` events in `inputtest`; Chromium and Firefox). Each runner was run against the code without the fix and failed.
**Proof:** none (nothing drawn changes). **Manual checks:** `docs/MANUAL-CHECKS.md` section 58.1.
**Done when:** the default "Done when". Release **1.17.12** (`v1.17.12` on the commit of `step-58.1`), and M58 is published.

## M59: The issue of M58 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M58 is published first, so the Mac has the fix and the reproduction.

### 59.1 A motion that does not move the pointer makes no hover, on macOS and in the Simulator
**Goal:** the reproduction of step 58.1 (`internal/issues`, `still-hover`) passes through AppKit's mouse events on macOS and through the iOS platform's pointer path in the Simulator, with the same check as on the other platforms.
**Why:** 58.1 made the macOS platform drop a hover that does not move its pointer where it hands its data to the framework (`Platform.flushPointers`, `pointerMachine.takeForFramework`): the state machine's part is plain Go and its test ran on Linux (`macos.TestMouseMachineHoversOnlyWhenThePointerMoves`), but `input_darwin.go`, which reads the `NSEvent`s and calls `flushPointers`, ran only through `GOOS=darwin go vet`. iOS runs the engine's converter (`internal/platform/pointerconv`), which drops such a hover, as Android does; the Simulator shows whether a mouse or trackpad hover (`UIHoverGestureRecognizer`, an iPad's pointer) takes that path.
**Read:** step 58.1 and its entry in `docs/IMPLEMENTED.md`; `internal/issues/stillhover.go` and `stillhover_test.go`; the runners of another platform that do the same job: `internal/platform/linux/x11/stillhover_display_test.go` (a real display, the report from the pointer data the handler got) and `internal/androidtest/stillhover_device_test.go` with the dev event `hover` of `internal/platform/android/devevents.go` (an app whose own dispatch gets the hovers, and a host that reads the report from its log); the macOS dev events (SPEC §29, step 33.3: they call the view's methods with real `NSEvent`s) and the display tests of `internal/platform/macos`; `internal/platform/ios/pointer.go`, `internal/iostest/issueapp/main.go` (`run`) and `internal/iostest/issue_test.go` (`runIssue`); SPEC §17, §29, §30.
**Tasks:**
1. macOS: `macos.TestDisplayHoversOnlyWhenThePointerMoves` (a `*_display_darwin_test.go`, the display tag of the package): a window, and a `mouseMoved:` (a real `NSEvent` of type `NSEventTypeMouseMoved` at the window's place, as the dev events make one) at the first place of `issues.StillHoverSteps()` and then at each place, most of them where the pointer already is; the report is `issues.StillHoverReportOf` of the pointer data the handler got (the places in the view's physical pixels: the scale is the window's backing scale factor), and each of its `Problems` is a test error. Then the whole display suite of `internal/platform/macos`, which the change of `flushPointers` could have broken (the pointer lock's first hover, which has no delta at the place the pointer has, is now dropped like any other).
2. iOS: a `case issues.StillHoverName` in `run` of `internal/iostest/issueapp` that runs `issues.RunStillHover` over the iOS platform's pointer path for an indirect pointer (a hover of the iPad's pointer, through the same conversion and `pointerconv.Converter` that `pointer.go` uses for `UIHoverGestureRecognizer`) and returns the report's `Lines()`; the issue in the list of the error of an unknown issue; `iostest.TestIOSHoversOnlyWhenThePointerMoves` (`glutter_ios`) beside `TestIOSKeepsTheMipmapsOfAPicture`: `runIssue` with `issues.StillHoverName`, `issues.ParseStillHover`, a test error for each of its `Problems`. If the Simulator can deliver real hover events to the app (a pointer of the Simulator's iPad), drive those instead of the in-app path and say which one ran.
3. Run `go test -tags 'glutter_display debug_mode' -run HoversOnlyWhenThePointerMoves -v ./internal/platform/macos` and `go test -p 1 -tags 'glutter_ios debug_mode' -run HoversOnlyWhenThePointerMoves -v ./internal/iostest`, and the plain-Go `go test -race -run HoversOnlyWhenThePointerMoves -v ./internal/platform/macos ./internal/issues`. Fix the test if the test is wrong; if a platform still sends a hover that does not move (AppKit's events, the iOS path), it is the issue there: fix it in the library, with a version.
4. Record the answers of the Mac in section 58.1 of `docs/MANUAL-CHECKS.md`; SPEC §17 names the issue's macOS and iOS runners.
**Tests:** **Display tests (macOS):** `macos.TestDisplayHoversOnlyWhenThePointerMoves`, and the display suite of `internal/platform/macos`. **Simulator tests:** `iostest.TestIOSHoversOnlyWhenThePointerMoves`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and the tests pass there. No version unless the library changes.

## M60: Fixes found by an app: the tray's availability (1.17.16)

This milestone is for the Linux machine. On 2026-11-27 the owner passed on an entry of an app's list of Glutter issues, on 1.17.15: "The tray's availability". It is true: package `desktop` did not export the tag of the error `TrayUnavailable` (it was the unexported `tagTrayUnavailable`), so the app's error reporter matched the tag by its text (`internal/gui/tray.go`, `trayWatch.report`), and nothing said whether the desktop shows tray icons before a `SystemTray` is placed, so the app learned it only after its user turned the tray on. The reproduction runs in an app of each platform; macOS and iOS are step 61.1, the Mac's.

### 60.1 An app asks whether the desktop shows tray icons
**Goal:** `desktop.TagTrayUnavailable` is exported, and `desktop.TrayAvailable(ctx, bc) (bool, error)` answers, on every platform, whether a `SystemTray` placed now would be shown, before it is placed.
**Why:** the app's issue. An app that offers "keep running in the tray" must tell its user, before the switch is turned on, that this desktop (GNOME without the AppIndicator extension, a phone, a browser) shows no tray icons, and must match the tray's report by its tag, not its text (SPEC §14.4).
**Read:** SPEC §8.9 (the system tray), §14.1, §14.4, §17 (reported issues on every platform), §23.7, §24.11, §25.9; `desktop/tray.go`, `desktop/services.go` (`connect`), `desktop/{android,windows,web}.go`, `internal/dbus/fakebus`, `gluttertest/desktop.go`.
**Tasks:** (done in the step) `desktop.TagTrayUnavailable` (the tag's constant, exported, used by the tray, `connect` and the reasons of Android, iOS, Windows and macOS); `desktop.TrayAvailable`: refused on the UI thread (`DesktopCallOnUIThread`) and without a binding (`DesktopWithoutBinding`); a bus in place is asked whatever the platform; otherwise false on Android, iOS and the web and true on Windows and macOS, without D-Bus; on Linux `NameHasOwner("org.kde.StatusNotifierWatcher")` on the session bus, false without a session bus, the bus's error when the call fails, `TrayAvailabilityInvalid` for an answer that is not one boolean, and `TrayUnavailable` with the context's error as its cause when `ctx` ends while the bus connects. `fakebus` answers `org.freedesktop.DBus.NameHasOwner` itself (a name that a handler serves or a connection owns) unless a test handles it; `gluttertest.FakeDesktop.DisableTray`. The reproduction `internal/issues/trayavailable.go` (`tray-available`): the report is the platform, what its desktop is expected to answer, the answer of `TrayAvailable` and what the `SystemTray` placed after it did (shown, `TrayUnavailable` matched with `errors.Is` and the exported tag, or another error); the check wants no error, the expected answer, and a tray that agrees with it; `TrayAnswerOf`, `TrayOutcomeOf`, `Problems`, `Lines`, `ParseTrayAvailable`. `internal/issues/trayrun` runs it in an app (ask from a goroutine, place the tray beside the app's content on the UI thread, take what the error reporter gets); `examples/dev/trayavailable` is the app of the Wine and emulator tests (prints the line, `issues.DoneLine` and exits); `internal/platform/web/desktoptest` runs it too and posts the result `tray-available`. One pattern selects the issue on every platform: `-run TellsWhetherTheDesktopShowsTrayIcons`. SPEC §8.9 ("Decided in step 60.1"), §14.1, §17; README (1.17.16); `docs/MANUAL-CHECKS.md` section 60.1.
**Tests:** `desktop`: `TestTrayAvailable` (Linux with and without a watcher, without a session bus, Windows, macOS, Android, iOS, the web), `TestTrayAvailableAgreesWithTheTray`, `TestTrayAvailableErrors` (routes: the bus's error, an answer that is not a boolean, no value, the context), `TestTrayAvailableOnTheUIThreadFails`, `TestTrayAvailableWithoutABinding` (routes); `fakebus.TestNameHasOwner`; `gluttertest.TestFakeDesktopDisableTray` (every target platform); `issues`: `TestTrayAvailableProblems`, `TestTrayAnswerAndOutcome`, `TestTrayAvailableReportIsReadBackFromItsLines`, `TestParseTrayAvailableRejectsALineThatDoesNotRead` (route). **Linux:** `desktop.TestLinuxTellsWhetherTheDesktopShowsTrayIcons` (a `dbus-daemon` of its own: a watcher, none, no session bus). **Wine tests:** `examples.TestWineTellsWhetherTheDesktopShowsTrayIcons`. **Emulator tests:** `androidtest.TestAndroidTellsWhetherTheDesktopShowsTrayIcons`. **Browser tests:** `web.TestBrowserTellsWhetherTheDesktopShowsTrayIcons` (Chromium and Firefox).
**Proof:** none (nothing drawn changes). **Manual checks:** `docs/MANUAL-CHECKS.md` section 60.1.
**Done when:** the default "Done when". Release **1.17.16** (`v1.17.16` on the commit of `step-60.1`), and M60 is published.

## M61: The issue of M60 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M60 is published first, so the Mac has the fix and the reproduction.

### 61.1 An app asks whether the desktop shows tray icons, on macOS and in the Simulator
**Goal:** the reproduction of step 60.1 (`internal/issues`, `tray-available`, run by `internal/issues/trayrun`) passes in a macOS app and in an app in the iOS Simulator, with the same check as on the other platforms: on macOS the answer is yes and the tray (an `NSStatusItem` of the menu bar) is shown; on iOS the answer is no and the tray reports `TrayUnavailable` (cause `DBusUnavailableOnIOS`).
**Why:** 60.1 answers for macOS and iOS without asking them (the services of macOS have the interface of Windows', iOS's that of Android's), and the unit tests of `desktop` ran those answers with fakes on Linux only. Whether the macOS menu bar tray is then really shown with no error, and whether the iOS services are found as Android's in a real app, only a Mac shows.
**Read:** step 60.1 and its entry in `docs/IMPLEMENTED.md`; `internal/issues/trayavailable.go`, `internal/issues/trayrun/trayrun.go`, `examples/dev/trayavailable/main.go` (it names the platform `macos` or `ios` from the target platform and prints the report's line and `issues.DoneLine`); the runners of other platforms that do the same job: `examples/trayavailable_wine_test.go` (builds the app, runs it, parses its output) and `internal/androidtest/trayavailable_device_test.go` (an app on a device, the report from its log); the macOS app tests (`examples/macos_test.go`, `glutter-macos`), `internal/iostest/issueapp/main.go` and `internal/iostest/issue_test.go` (`runIssue`); SPEC §17, §29.9, §30.6.
**Tasks:**
1. macOS: `TestMacOSTellsWhetherTheDesktopShowsTrayIcons` beside the macOS app tests of `examples` (their tag): build `examples/dev/trayavailable` for macOS as those tests build an example, run it, wait for `issues.DoneLine` in its output, read the report with `issues.ParseTrayAvailable`, want the platform `macos`, and make each of its `Problems` a test error.
2. iOS: `iostest.TestIOSTellsWhetherTheDesktopShowsTrayIcons` (`glutter_ios`): run the same steps in the Simulator. Either add a `case issues.TrayAvailableName` to `run` of `internal/iostest/issueapp` that runs `trayrun` in the app's binding (the app's `RunApp` with an `ErrorReporter` that calls `Runner.Report`, and `Runner.Wrap` around its content) and returns the report's `Lines()`, with the issue in the list of the error of an unknown issue; or run `examples/dev/trayavailable` in the Simulator as `internal/iostest` runs its other apps. Say which was done. The platform must be `ios`.
3. Run the two tests with `-run TellsWhetherTheDesktopShowsTrayIcons -v` (the macOS one with the tag of the macOS app tests of `examples`, the Simulator one with `-p 1 -tags 'glutter_ios debug_mode'` in `./internal/iostest`), and the plain-Go tests of `./desktop`, `./internal/issues` and `./gluttertest` with `-race -run 'TrayAvailable|TellsWhether'`. Fix the test if the test is wrong; if macOS reports an error after a yes, or iOS answers or behaves otherwise, it is the issue there: fix it in the library, with a version.
4. Record the answers of the Mac in section 60.1 of `docs/MANUAL-CHECKS.md`; SPEC §17 names the issue's macOS and iOS runners.
**Tests:** **macOS:** `TestMacOSTellsWhetherTheDesktopShowsTrayIcons`. **Simulator tests:** `iostest.TestIOSTellsWhetherTheDesktopShowsTrayIcons`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and the tests pass there. No version unless the library changes.

## M62: Fixes found by an app: a golden of one window (1.17.17)

This milestone is for the Linux machine. On 2026-11-28 the owner passed on an entry of an app's list of Glutter issues: "A golden of one window while others are open". It is true: `gluttertest.Tester.MatchesGolden` and `Screenshot` rendered the last scene that was composited, of any view, and each frame draws every view, the windows of a `WindowRegistry` after the implicit view, so while a window of a `WindowManager` was open a golden never showed the main window; and a test could not turn the scenes of one view (`ViewScenes`) into a golden, because the renderer and the golden check are internal. The fix is in `gluttertest`, which runs in the test process on the developer's machine, so its tests run wherever a test process runs here (Linux; Windows under Wine; WebAssembly under Node); Android and iOS run no test process of an app, and macOS's is step 63.1, the Mac's.

### 62.1 A golden of one window while others are open
**Goal:** `Screenshot` and `MatchesGolden` render the implicit view's last scene whatever other windows are open, and `Tester.ScreenshotView(view ui.ViewID)` and `Tester.MatchesViewGolden(view ui.ViewID, name string)` render another view's (a window by the ID of its controller's `RootView`), at that view's present size.
**Why:** the app's issue. Its test of the main window's golden (`internal/gui/gui_test.go`, `mainGolden`) had to destroy the report windows first, as their user would close them, and check through `ViewScenes` that the main window drew last; and it had no way to take the golden of a report window.
**Read:** SPEC §12.10 (the row "`gluttertest` has one view"), §17 (widget tests, golden tests); `gluttertest/tester.go` (`Screenshot`, `MatchesGolden`), `gluttertest/windows.go` (`ViewScenes`), `internal/renderhost/renderhost.go` (`RenderView`, `ScenesOf`), `widgets/window_manager.go`.
**Tasks:** (done in the step) `Screenshot` renders the last scene of `ui.ImplicitViewID` at the tester's physical size; `ScreenshotView` renders the last scene of the view at the physical size of the dispatcher's view; it fails the test with `ScreenshotViewUnknown` (metadata `view`) when no view has the ID (never made, or its window destroyed), and both fail with `ScreenshotNoFrame` (metadata `view`) when the view drew no frame yet; `MatchesViewGolden` checks `ScreenshotView`'s image against `testdata/goldens/<name>.png`. `Scenes` keeps every view's scenes in order (its doc says so). SPEC §12.10, §17 ("decided in step 62.1"); README (1.17.17); `docs/MANUAL-CHECKS.md` section 62.1. No reproduction in `internal/issues`: the issue is in the test package itself, and its test runs in each platform's test process unchanged. One pattern selects the issue: `-run GoldenOfOneWindow`.
**Tests:** `gluttertest.TestTesterTakesTheGoldenOfOneWindow` (a `WindowManager` with a regular window of 400x300 that draws after the implicit view: `Screenshot` and `ScreenshotView(ImplicitViewID)` show the main window at 800x600, `ScreenshotView` of the window shows the window at 400x300), `TestTesterMatchesTheGoldenOfOneWindow` (the goldens `one_window_main` and `one_window_report`), `TestScreenshotViewErrors` (routes: a view never made, a destroyed window, a window that drew no frame, `MatchesViewGolden`, `Screenshot` without a frame). **Wine tests:** the same tests under Wine, in both modes (`GOOS=windows`, `-exec "$PWD/scripts/wine-exec.sh" -p 1 -run 'GoldenOfOneWindow|ScreenshotView' ./gluttertest`). **Web:** the same under Node (`scripts/test-wasm.sh` in both modes). **Display, emulator, browser tests:** none (no display; the fake runs in the test process).
**Proof:** none (the goldens are of the tests). **Manual checks:** `docs/MANUAL-CHECKS.md` section 62.1.
**Done when:** the default "Done when". Release **1.17.17** (`v1.17.17` on the commit of `step-62.1`), and M62 is published.

## M63: The issue of M62 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M62 is published first, so the Mac has the fix.

### 63.1 A golden of one window while others are open, on macOS
**Goal:** the tests of step 62.1 pass in the test process on macOS (darwin/arm64).
**Why:** 62.1 changed `gluttertest`, plain Go that the test process of every desktop runs; it ran on Linux, under Wine and under Node. The goldens are drawn by the software renderer, so they must match on the Mac too, and the Mac's test process pins the Apple target platform (`pinApplePlatform`), which the window controllers see. iOS runs no test process of an app, so it is not part of this step.
**Read:** step 62.1 and its entry in `docs/IMPLEMENTED.md`; `gluttertest/tester.go` (`screenshot`), `gluttertest/view_golden_test.go`; SPEC §17.
**Tasks:**
1. Run the tests of `./gluttertest` with `-race -run 'GoldenOfOneWindow|ScreenshotView|Golden' -v`, and again with `-tags debug_mode`. Nothing is written: the tests exist.
2. A failure is a finding: if the test is wrong, fix the test; if a golden differs on the Mac, or a window cannot be made with the Mac's target platform, fix `gluttertest` or the library, with a version. Never rewrite a golden to make the Mac pass without finding why it differs.
3. Record the result in section 62.1 of `docs/MANUAL-CHECKS.md` and in `docs/IMPLEMENTED.md`'s entry of this step.
**Tests:** **macOS:** `gluttertest.TestTesterTakesTheGoldenOfOneWindow`, `TestTesterMatchesTheGoldenOfOneWindow`, `TestScreenshotViewErrors`, in both modes. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and the tests pass there. No version unless the library changes.

## M64: Fixes found by an app: an app on a real iPhone (1.17.18)

This milestone was made on the owner's Mac (the roles of rule 8 turned around: the fix and its tests are the Mac's). On 2026-11-29 an app (Soft, on Glutter 1.17.17) was run on the owner's iPhone 12 (iOS 18.7.3) for the first time, and it ended as soon as it started, while the same app ran in the Simulator: the Metal swap chain sent `setAutoresizingMask:` to its `CAMetalLayer`, which the Simulator's `CALayer` answers and a real device's does not (iOS has no autoresizing of layers; UIKit lays out views, not layers), so the device raised `NSInvalidArgumentException` at the first frame. With that call left out (a patch of the app's copy of Glutter) the app showed its screen on the iPhone. The issue exists only where a `CAMetalLayer` does: Linux, Windows, Android and the web are left out (SPEC §17).

### 64.1 An app on a real iPhone
**Goal:** the Metal swap chain sets the autoresizing mask of its layer only on macOS, and on both platforms `Configure` gives the layer the bounds of the view's layer when they differ, without the implicit animation of a frame, so that on iOS the layer follows a view that turns.
**Why:** the app's issue: no app that draws with Metal (`auto` on iOS) could start on a real iPhone or iPad, and nothing in the Simulator showed it.
**Read:** SPEC §17 (reported issues on every platform), §30 (iOS), the swap chain of the Metal device (§29.5); `internal/gpu/metal/swapchain_darwin.go`, `internal/iostest/issueapp/main.go`, `internal/iostest/issue_test.go`.
**Tasks:** (done in the step) `followSuperlayer` in `swapchain_macos.go` (the mask, width and height) and `swapchain_ios.go` (nothing); `swapchain.takeHostBounds`, called by `Configure` after the scale is taken, in a `CATransaction` with `setDisableActions:`; `metal.LayerInfo` and `metal.SwapchainLayer`, which read the sizes of the drawables, of the view's layer and of the swap chain's layer in pixels and its mask (read only where the layer has the selector `autoresizingMask`). The reproduction `internal/issues/metallayer.go` (`metal-layer`): the report is the platform and, after each configure, those sizes and the mask; the check wants macOS or iOS, at least one state, the layer and the drawables at the view's size after each configure, no mask on iOS, and a view whose size changed. `issueapp` runs it with `GLUTTER_ISSUE=metal-layer`: a swap chain on the window's layer, configured at the view's size, the scene turned away from the orientation it started in (a launch can find the Simulator still turned by the run before) and configured again at the turned size. One pattern selects the issue: `-run MetalLayerFollowsItsView`. SPEC §17 and the swap chain's description; README (1.17.18); `docs/MANUAL-CHECKS.md` section 64.1.
**Tests:** `issues`: `TestMetalLayerProblems`, `TestMetalLayerReportIsReadBackFromItsLines`, `TestParseMetalLayerRejectsALineThatDoesNotRead` (route). **macOS:** `metal.TestMacOSMetalLayerFollowsItsView` (a plain test: a layer of its own as the view's layer, 200x100 points at scale 2, then 150x320; the mask is width and height). **Simulator tests:** `iostest.TestIOSMetalLayerFollowsItsView`. It fails with the old code (the mask 18 after each configure) and with the mask left out but no frame in `Configure` (the layer keeps the size of the first orientation after the turn). The macOS test passes with the old code too: macOS never had the issue.
**Proof:** none (nothing drawn changes in the Simulator). **Manual checks:** `docs/MANUAL-CHECKS.md` section 64.1.
**Done when:** the default "Done when" with the checks "On a Mac". Release **1.17.18** (`v1.17.18` on the commit of `step-64.1`), and M64 is published.

## M65: Fixes found by an app: an app in the tray (1.17.19)

This milestone is for the Linux machine. On 2026-11-29 the owner passed on three findings of an app that lives in the system tray (Tube's `gtube`, on 1.17.18) and asked for them to be fixed here: "An app in the tray". They are true. (1) While every window of the app was hidden (`RegularWindowController.SetHidden`, §8.7) the platform gave no frame and the framework built nothing, so a `SetState` changed nothing in the tree and the `desktop.SystemTray` of the app, a widget, kept the tooltip and the menu of the moment the window was hidden ("connected" while the connection was down) until the window was shown again. (2) `IsMinimized` answered no right after `SetMinimized(true)` when the window had the focus, which it has when its user just clicked its close button: on a platform that does not say when a window is minimized, the focus that the window still had counted as the window being shown again. (3) `gluttertest.FakeDesktop` could take away the tray, the file chooser and the portal for links, and not the notifications, so an app could not test what it does on a desktop that shows none. The reproduction runs in an app of each platform; macOS and iOS are step 66.1, the Mac's.

### 65.1 An app in the tray
**Goal:** the tree of an app that hid every window it has is still built when its state changes, so its `SystemTray` follows the app; `IsMinimized` is true after `SetMinimized(true)` until the window is shown again, whether or not it had the focus; `gluttertest.FakeDesktop.DisableNotifications` takes the notification service away.
**Why:** the app's issue. An app in the tray goes on working behind a hidden window (a connection that ends and comes back, a download that finishes), and its icon is the only thing of it that the user sees: an icon that says what was true an hour ago is worse than none. The same app minimizes its window on a desktop that shows no tray icons and must know that it did.
**Read:** SPEC §8.7 (hiding, minimizing), §8.9 (the system tray), §12.10 (the row of `SetHidden`), §13 (the lifecycle of the desktop, the frames), §17 (reported issues on every platform, the fake desktop); `scheduler/binding.go` (`EnsureVisualUpdate`, `HandleBeginFrame`, `HandleDrawFrame`, `FramesEnabled`), `widgets/binding.go` (`handleAppLifecycleStateChanged`, `handleBuildScheduled`), `widgets/window_controller.go` (`refresh`, `SetMinimized`, `SetHidden`), `internal/engine/engine.go` (`RenderView`, the lifecycle from the windows), `gluttertest/tester.go` (`PumpFrame`, `hiddenChanged`), `gluttertest/desktop.go`.
**Tasks:** (done in the step) **A frame without the platform**: `scheduler.SchedulerBinding.OnVisualUpdateWhileDisabled` (called by `EnsureVisualUpdate` when frames are disabled) and `HandleHiddenFrame` (the persistent and the post-frame callbacks at the time of the last frame; no transient callback, so no ticker and no animation runs; nothing while a frame is in progress); the widgets binding's `scheduleHiddenFrame` posts such a frame to the UI thread when the root widget is attached and the app hid every window itself (`WindowingOwner.everyWindowHidden`: the app has a window and the host says of each that it took it off the screen, through the new `ui.PlatformDispatcher.WindowHidden(view)`, which the engine answers with what the platform did and the test host with what was asked; a first window whose controller was never asked for is on the screen, and so is every window of a platform that ignores `SetHidden`), one at a time, and a frame that asks for the next one gets it 1/60 s later; `runHiddenFrame` does nothing when a window was shown meanwhile; the transition to `AppLifecycleStateHidden` asks for one too (the frame that was asked for before the last window was hidden never comes). The engine keeps the scene that such a frame renders for a hidden window and draws nothing (`RenderView`). Nothing changes where the platform itself puts the app in the background (Android, iOS, a browser tab): no window was hidden by the app. **Minimized with the focus**: the controller remembers that the window had the focus when it was asked to minimize (`minimizedWithFocus`), and the focus ends `IsMinimized` only after the window lost it once; `Activate` and `SetMinimized(false)` end it at once; a platform that says when a window is minimized is believed as before. **The test kit**: `FakeDesktop.DisableNotifications`; `Tester.PumpFrame` gives no platform frame while every window is hidden, as a platform does (the hidden frames run from the posted calls and the fake clock's timers). The reproduction `internal/issues/hiddentray.go` (`hidden-tray`): the report is the platform, whether it hides windows, whether the window had the focus when it was asked to minimize, what `IsMinimized` answered at once, whether the app was hidden after `SetHidden(true)` (lifecycle `Hidden`, frames disabled), and whether the tree was built with a state that a goroutine changed meanwhile; the check wants minimized yes, hidden as the platform hides, built yes; `HiddenTrayWord`, `Problems`, `Lines`, `ParseHiddenTray`. `internal/issues/hiddenrun` runs it in an app (a `SystemTray` beside the content, whose tooltip and menu say the state); `examples/dev/hiddentray` is the app of the display, Wine and emulator tests (prints the line, `issues.DoneLine` and exits); `internal/platform/web/desktoptest` runs it too and posts the result `hidden-tray`. One pattern selects the issue on every platform: `-run AnAppInTheTrayBuildsWhileItsWindowIsHidden`. SPEC §8.7, §8.9, §12.10, §13, §17 ("decided in step 65.1"); README (1.17.19); GUIDE ("Closing to the tray"); `docs/MANUAL-CHECKS.md` section 65.1.
**Tests:** `ui`: `TestWindowHidden`. `scheduler`: `TestEnsureVisualUpdateWhileFramesAreDisabled`, `TestHandleHiddenFrame`. `widgets`: `TestTheTreeIsBuiltWhileEveryWindowIsHidden`, `TestNoFrameWithoutThePlatformUnlessTheAppHidItsWindows`, `TestAWindowThatWasNeverAskedForIsNotHidden`, `TestAFrameThatAsksForTheNextOneWhileHiddenIsPaced`, `TestAWindowShownBeforeItsHiddenFrameRanIsDrawnByThePlatform`, `TestAFrameAskedForBeforeTheWindowWasHiddenIsBuiltWithoutThePlatform`, `TestAWindowMinimizedWhileItHasTheFocusStaysMinimized`. `engine`: `TestAHiddenWindowKeepsTheSceneOfAFrameWithoutThePlatform`. `gluttertest`: `TestFakeDesktopTrayFollowsTheStateWhileTheWindowIsHidden`, `TestFakeDesktopDisableNotifications` (route), `TestAnAppInTheTrayBuildsWhileItsWindowIsHidden` (the reproduction on the fake desktop, as Linux, Windows and macOS). `issues`: `TestHiddenTrayProblems`, `TestHiddenTrayWord`, `TestHiddenTrayReportIsReadBackFromItsLines`, `TestParseHiddenTrayRejectsALineThatDoesNotRead` (route). **Display tests:** `examples.TestDisplayAnAppInTheTrayBuildsWhileItsWindowIsHidden` (Wayland and X11, each with the GPU and the software renderer; a session bus that does not exist, so no icon is put on the desktop of the machine). **Wine tests:** `examples.TestWineAnAppInTheTrayBuildsWhileItsWindowIsHidden`. **Emulator tests:** `androidtest.TestAndroidAnAppInTheTrayBuildsWhileItsWindowIsHidden`. **Browser tests:** `web.TestBrowserAnAppInTheTrayBuildsWhileItsWindowIsHidden` (Chromium and Firefox).
**Proof:** none (nothing drawn changes). **Manual checks:** `docs/MANUAL-CHECKS.md` section 65.1.
**Done when:** the default "Done when". Release **1.17.19** (`v1.17.19` on the commit of `step-65.1`), and M65 is published.

## M66: The issue of M65 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (the owner's rule of 2026-11-15: a test is written on the machine that can run it; SPEC §17). M65 is published first, so the Mac has the fix and the reproduction.

### 66.1 An app in the tray, on macOS and in the Simulator
**Goal:** the reproduction of step 65.1 (`internal/issues`, `hidden-tray`, run by `internal/issues/hiddenrun`) passes in a macOS app and in an app in the iOS Simulator, with the same check as on the other platforms: on macOS the window is hidden (`hides yes`, `hidden yes`), `IsMinimized` is yes right after `SetMinimized(true)`, and the tree is built with the state that changed while the window was hidden; and what iOS does with the same steps is found out, recorded and, where it is wrong, fixed.
**Why:** 65.1 changed the scheduler, the widgets binding, the window controllers and the engine, plain Go that every platform runs, and ran its reproduction on Linux (Wayland, X11), under Wine, on the Android emulator and in two browsers. Whether macOS hides a window so that the engine gives the lifecycle `Hidden` and the frames stop, whether AppKit says by itself when a window is minimized (the controller then believes it, and the mark of step 65.1 is not used), and whether a frame without the platform runs on the Mac's UI thread while the display link is stopped, only a Mac shows. iOS is not like Android: its window does hide when asked (`setHidden:` of the `UIWindow`, and the display link stops), while its lifecycle is the platform's and stays `Resumed`, so frames are not disabled, nothing asks for a hidden frame, and the reproduction is expected to say `hidden no built no` there, which its check calls a problem. Step 65.1 left that as it was (an iOS app has no tray, and a hidden only window is a black screen); this step decides it with the Simulator in front of it.
**Read:** step 65.1 and its entry in `docs/IMPLEMENTED.md`; `internal/issues/hiddentray.go`, `internal/issues/hiddenrun/hiddenrun.go`, `examples/dev/hiddentray/main.go` (it names the platform `macos` or `ios` from the target platform, and whether it hides windows, and prints the report's line and `issues.DoneLine`); the runners of other platforms: `examples/hiddentray_display_test.go`, `examples/hiddentray_wine_test.go`, `internal/androidtest/hiddentray_device_test.go`; the Mac's runners of step 61.1, which do the same job for another issue: `examples/trayavailable_macos_test.go`, `internal/iostest/trayavailable_test.go`; SPEC §8.7, §13, §17, §29, §30.
**Tasks:**
1. macOS: `TestMacOSAnAppInTheTrayBuildsWhileItsWindowIsHidden` beside `examples/trayavailable_macos_test.go` (its tag): build `examples/dev/hiddentray` for macOS as that test builds its app, run it, wait for `issues.DoneLine` in its output, read the report with `issues.ParseHiddenTray`, want the platform `macos` and `hides yes`, and make each of its `Problems` a test error. The app places a real `NSStatusItem` for the time of the run, as the app of step 61.1 does.
2. iOS: `iostest.TestIOSAnAppInTheTrayBuildsWhileItsWindowIsHidden` (`glutter_ios`): run the same app in the Simulator as `internal/iostest/trayavailable_test.go` runs its app. The platform must be `ios` (the app expects `hides no`). When the report says `built no`, it is the finding that the "Why" expects: either the iOS window ignores `SetHidden` as Android's does (it returns false, the window stays, the platform's frames build the tree; SPEC §8.7 and §30 then say that iOS, like Android and the web, ignores it), or the tree of a hidden iOS window is built without the platform too (the app then expects `hides yes`, and the engine must give `Hidden` for it). Choose the first unless something on iOS needs a hidden window; say which was done, with a version, and ask the owner when neither fits.
3. Run the two tests with `-run AnAppInTheTrayBuildsWhileItsWindowIsHidden -v -count=1` (the Simulator one with `-p 1 -tags 'glutter_ios debug_mode'` in `./internal/iostest`), and the plain-Go tests of `./scheduler`, `./widgets`, `./internal/engine`, `./internal/issues` and `./gluttertest` with `-race -run 'Hidden|Minimized|DisableNotifications|AnAppInTheTray'`, and again with `-tags debug_mode`. Fix the test if the test is wrong; if macOS does not hide, does not build, or answers no for `IsMinimized`, it is the issue there: fix it in the library, with a version.
4. Record the answers of the Mac in section 65.1 of `docs/MANUAL-CHECKS.md`; SPEC §17 names the issue's macOS and iOS runners.
**Tests:** **macOS:** `TestMacOSAnAppInTheTrayBuildsWhileItsWindowIsHidden`. **Simulator tests:** `iostest.TestIOSAnAppInTheTrayBuildsWhileItsWindowIsHidden`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and the tests pass there. No version unless the library changes.

## M67: 3D on WebGL 2 (1.18)

This milestone is for the Linux machine. The owner said on 2026-12-01 to go ahead with it: start at step 67.1 even though step 66.1 (the Mac's) has no entry in `docs/IMPLEMENTED.md` yet. M67 and M66 touch different code.

### What the owner asked for

"I want the examples to work on webgl as well, when webgpu is not found to fallback to webgl."

### Where we are today

- On the web a Glutter page tries three renderers in order: `webgpu`, then `webgl`, then `soft` (SPEC §9.6). This already works for 2D.
- The 3D packages (`gpu`, `viewport3d`) need a **device**: an object that makes buffers, textures and pipelines. Only the `webgpu` renderer has one on the web. The `webgl` renderer has none.
- So in a browser without WebGPU (Firefox by default), `gpu.DeviceOf` fails with `GPUUnavailable`, and the three 3D examples show one line of text instead of 3D: `examples/gpu-triangle`, `examples/cad` and `examples/game3d`.
- This was a decision (D29), not a limit of WebGL 2. D40 changes it. SPEC §27.13 is the design. **Read §27.13 before any step of this milestone.**

### What we build, in one picture

```
app code ──> package gpu ──> explicit.Device (an interface)
                                ├── vulkan, d3d12, metal, webgpu   (exist)
                                └── gles.GPUDevice over WebGL 2     (NEW, steps 67.3 to 67.5)

WGSL shader ──> glutter-gen ──> SPIR-V, HLSL, MSL                   (exist)
                            └── GLSL ES 3.00                        (NEW, step 67.1)

2D renderer on WebGL (gles.Renderer) ──> draws the 3D texture into the page   (NEW, step 67.6)
```

### The steps

| Step | What it does | The example that works after it |
|---|---|---|
| 67.1 | The shader generator also writes GLSL ES 3.00 | |
| 67.2 | `gpu.Features` says what a device lacks; `GPUFeatureUnavailable` | |
| 67.13 | The speed of a game on the web (the owner's request of 2026-12-02; done after 67.2, before 67.3) | `game3d` in Chromium |
| 67.3 | The WebGL device: buffers, textures, samplers, limits | |
| 67.4 | The WebGL device: pipelines, bind groups, passes, draws | |
| 67.5 | The WebGL device: copies, read-back, a lost context | |
| 67.6 | The engine gives the device to `gpu`; `gles` draws texture layers | `gpu-triangle` |
| 67.7 | `viewport3d`: the CAD paths on WebGL | `cad` |
| 67.8 | `viewport3d`: the environment without compute | |
| 67.9 | `viewport3d`: skins and morph targets without storage buffers | `game3d` |
| 67.10 | `auto` does not keep a software WebGPU adapter (the slow CAD example in Chrome) | |
| 67.11 | Speed, memory, documents | |
| 67.12 | Release 1.18 | |

### Words used in these steps

- **Explicit device**: the Go interface `explicit.Device` in `internal/gpu/explicit/device.go`. It looks like WebGPU. Package `gpu` is a thin layer over it.
- **Compatibility device**: a device with fewer features and six extra rules (SPEC §27.13). The WebGL device is the only one.
- **`glAPI`**: the Go interface in `internal/gpu/gles/glapi.go` with the OpenGL ES 3.0 functions the code calls. It has three implementations, and a new method must be added to all three: `gl_js.go` (WebGL 2, the browser), `gl_purego.go` (the system's GLES library, Linux and Android) and `fakegl_test.go` (a fake that records calls, for unit tests).
- **UBO** (uniform buffer object): a GL buffer that a shader reads as a `uniform` block.
- **FBO** (framebuffer object): the GL object that says which textures a pass draws into.
- **VAO** (vertex array object): the GL object that says which buffers feed which vertex attributes.
- **Renderbuffer**: a GL image that can be drawn into but not read by a shader. A multisampled target is one.
- **Sampler object**: a GL object with the filter and wrap settings. It is bound to a texture unit beside the texture.
- **Fence**: a GL sync object. It tells, later, that the GPU has finished the commands before it.
- **Reflection**: what the generator knows about a shader (its entry points and its bindings), written into `shaders_gen.go`.

### Rules for every step of this milestone

1. **Do not change what the other devices do.** Vulkan, Direct3D 12, Metal and WebGPU must be told exactly what they were told before. Their golden images, their recorded calls in tests and their generated SPIR-V, HLSL and MSL must not change. If a test of another backend changes its expected output, you made a mistake: undo it.
2. **Generated files are never edited by hand.** Run the generator (`go generate ./viewport3d`, `go generate ./examples/gpu-triangle`, `go generate ./internal/gpu/explicit/devicetest`).
3. **All GL calls stay in package `internal/gpu/gles`**, and `syscall/js` stays in its files with the `js` build tag (CLAUDE.md, SPEC §6.3 rule 4).
4. **On the owner's Linux machine** every command that runs tests, an app or a GPU tool goes through the wrapper: `.claude/no-nvidia.sh -- <command>`. A hook refuses the command otherwise. The commands below are written without the wrapper.
5. **How to run the tests of this milestone:**
   - unit tests of one package: `go test ./internal/gpu/gles -run <Name> -v`, and again with `-tags debug_mode`;
   - browser tests: `go test -tags 'glutter_browser debug_mode' -run <Name> -v <package>`;
   - display tests: `scripts/headless-x11.sh -- go test -p 1 -race -tags 'glutter_display debug_mode' -run <Name> -v <package>`.
6. **When a browser test fails, read the browser's own message first.** The harness (`internal/webtest`) reports the page's console output and the result the page posted. A GLSL compile error or a GL error is written there.
7. **Stop and ask the owner** (rule 7 of this file) when a step says "stop and ask", and when one of these planning choices turns out wrong. They were made when this was planned and the owner has not confirmed them one by one (D40):
   - the web only: `gles` on Linux and Android keeps `GPUUnavailable`;
   - the missing features are reported, not emulated;
   - a WebGL context without `EXT_color_buffer_float` has no device;
   - the devices with compute and storage keep their paths and goldens, so `viewport3d` has two paths;
   - the targets of SPEC §27.13 ("Performance and memory");
   - the version, 1.18.
8. Every step ends with the default "Done when" of this file (rules 8 to 12), plus what the step lists.

---

### 67.1 The shaders: GLSL ES 3.00 from the generator

**Goal:** every generated shader carries, for each vertex and fragment entry point, the GLSL ES 3.00 text that WebGL 2 compiles, and the names a GL program needs. An entry point that GLSL ES 3.00 cannot express carries the reason instead.

**Why first:** everything else stands on this. If naga cannot write GLSL that the browsers accept, the milestone needs another design. Better to know now.

**What exists now**
- The generator is `cmd/glutter-gen/internal/shaders/`. Two commands use it:
  - `glutter-gen gpushaders <dir>` for an app's shaders (used by `viewport3d/gen.go` and `examples/gpu-triangle/main.go`);
  - `glutter-gen shaders -dir . -gpu` (used by `internal/gpu/explicit/devicetest/doc.go`).
  - `glutter-gen shaders -dir .` without `-gpu` makes the 2D shaders of `internal/gpu/explicit`. **These get no GLSL.**
- Both go through `compile` in `shaders.go`. It runs naga three times: `Naga.Compile` (SPIR-V), `Naga.CompileHLSL`, `Naga.CompileMSL`. Then `rewriteHLSL`/`checkHLSL` (`hlsl.go`) and `rewriteMSL`/`checkMSL` (`msl.go`) fix and check naga's text. **`msl.go` is your model**: it reads names from naga's output and checks them against the WGSL.
- `parse.go` reads the WGSL itself: `Module` (all bindings, all entries), `Entry` (name, stage, the bindings it reaches), `Binding` (name, group, binding, kind).
- The generated types are `gpu.Shader`, `gpu.EntryPoint`, `gpu.ShaderBinding` (`gpu/shader.go`) and the same three in `internal/gpu/explicit/shader.go`. Two functions copy between them: `toExplicit` in `gpu/module.go` and `ShaderOf` in `internal/gpuhost/shader.go`.

**Read:** SPEC §27.13 (all), §27.3, §9.8 ("Shaders"), §29.5 (the MSL), D20, D31, D40. Code: every file of `cmd/glutter-gen/internal/shaders/`.

**Port from:** none.

**Tasks**

1. **Check naga.** Run `naga --version`. It must say 30.0.1. If naga is missing, stop and give the owner this command: `cargo install naga-cli --version 30.0.1 --locked`. On the Linux machine it is `~/.cargo/bin/naga`, which the agent's shell may not have on its `PATH`: `go generate` and the tests call plain `naga`, so run them with `PATH=$HOME/.cargo/bin:$PATH` (the owner said where it is on 2026-12-01).

2. **Look before you code.** By hand, in a temporary directory outside the repository, make naga write GLSL for one shader:
   - Take the expanded WGSL of `cube` (the `WGSL` string in `examples/gpu-triangle/shaders/shaders_gen.go`) and save it as `cube.wgsl`.
   - Run `naga --help` and find the options for the GLSL profile and the entry point. When this was planned, the expected form was `naga cube.wgsl cube.vert --profile es300 --entry-point vs_main` and the same with `cube.frag` and `fs_main`. Use what `--help` says. (Found in the step: `--compact` is needed too, or naga writes every global of the module and a storage texture of a compute entry makes the text invalid; SPEC §27.13 "Decided in step 67.1".)
   - Do the same for `mesh`, `line`, `pick` and `section` of `viewport3d/shaders` (take the expanded text from `viewport3d/shaders/shaders_gen.go`).
   - Write into SPEC §27.13, under a new paragraph "Decided in step 67.1", what you saw:
     - the exact command line;
     - how a uniform block is declared (expected: `uniform <Type>_block_<n><Stage> { <Type> _group_<g>_binding_<b>_<vs|fs>; };`);
     - how a texture is declared (expected: one `uniform ... sampler2D _group_<g>_binding_<b>_<vs|fs>;` for a texture and its sampler together);
     - how vertex inputs are declared (expected: `layout(location = N) in ...`);
     - the last lines of a vertex `main` (expected: a line that negates `gl_Position.y` and remaps `gl_Position.z` to `2z - w`);
     - what happens for `@builtin(instance_index)` (expected: a uniform named like `naga_vs_first_instance`).
   - **If naga refuses one of these five shaders, or the output looks different from "expected" in a way you cannot handle, stop and ask.**

3. **New fields.** Add them to both `gpu/shader.go` and `internal/gpu/explicit/shader.go`, with doc comments (the ones in `gpu` end with `// Flutter: no counterpart`):
   ```go
   // in EntryPoint
   GLSL            string // the GLSL ES 3.00 text of this entry point; "" when there is none
   GLSLUnsupported string // why there is no GLSL; "" when GLSL is set or the stage is compute

   // in ShaderBinding
   GLName    string      // uniform buffer: the name of the uniform block. Texture: the name of the sampler uniform. Else "".
   GLSampler *BindingRef // texture only: the sampler the shader reads it with; nil when it is read only with textureLoad
   ```
   `BindingRef` is a new small struct `{ Group, Binding int }` in each package. Copy the new fields in `toExplicit` (`gpu/module.go`) and in `ShaderOf` (`internal/gpuhost/shader.go`).

4. **`Naga.CompileGLSL(wgsl, out, entry string) error`** in `shaders.go`, next to `CompileMSL`, and in the `Compiler` interface. `out` ends in `.vert` or `.frag`. The test fakes that implement `Compiler` need the method too.

5. **New file `glsl.go`**, modeled on `msl.go`:
   - `glslOf(mod Module, e Entry, naga Compiler, expanded, tmp string) (text string, names map[bindingKey]string, unsupported string, err error)` (shape it as you need).
   - **Decide "unsupported" before calling naga**, from the parsed module. The reasons, as fixed strings:
     - the entry is a compute entry (then `GLSL` and `GLSLUnsupported` both stay empty: compute is handled by `Features.Compute`);
     - the entry reaches a storage buffer: `"storage buffer"`;
     - the entry reaches a storage texture: `"storage texture"`;
     - a texture is read with two different samplers: `"texture with two samplers"`;
     - a texture or a sampler is passed to a function as an argument: `"texture passed to a function"` (the generator finds the sampler of a texture from calls like `textureSample(tex, samp, ...)` where both names are globals; no shader of the module passes them on today);
     - the entry uses `sample_index`, `sample_mask` or `@interpolate(..., sample)`: `"per-sample shading"`. naga does **not** refuse this one: it writes a text with `#extension GL_OES_sample_variables`, which WebGL 2 rejects, so the generator must catch it before naga runs.
     - (Found in the step: a multisampled texture, a depth texture and a comparison sampler need no reason: the parser of `gpushaders` refuses them already. naga writes `sampler2DMS` for a multisampled texture and refuses `textureLoad` of a depth texture; if the parser ever accepts those, add reasons for them.)
   - Otherwise run naga, read the text, and find the names with regular expressions on the declarations you recorded in task 2. Map each name to its binding by the `_group_<g>_binding_<b>_` part.
   - For each texture binding, find its sampler from the WGSL: the calls `textureSample`, `textureSampleLevel`, `textureSampleBias`, `textureSampleGrad`, `textureSampleCompare`, `textureSampleCompareLevel`, `textureGather`, `textureGatherCompare` in the function bodies the entry reaches (`functionBodies` and `reachable` in `parse.go` give them). First argument: the texture. Second: the sampler.
   - **Check** (`checkGLSL`): every uniform buffer binding and every texture binding of the entry has a name in the text, and the text has no name the entry does not have. A mismatch is the error `ShadersGLSLMismatch`. A text with a shape the code does not know (a carriage return, a declaration it cannot read) is `ShadersGLSLUnexpected`. Tags are constants at the end of the file, as in `msl.go`.
   - When `glslangValidator` is on the `PATH`, run it on each text (`glslangValidator -S vert|frag file`), the way `validateWithSpirvVal` in `gpushaders.go` runs `spirv-val`. A failure is `ShadersGLSLInvalid` with the tool's output.

6. **Call it from `compile`** in `shaders.go`, only when `gpu` is true. Add the results to `compiled`, and write the new fields in `render` and `renderApp`.

7. **`-check`** (`CheckApp`) must see a changed GLSL text as a difference.

8. **Generate again**: `go generate ./viewport3d ./examples/gpu-triangle ./internal/gpu/explicit/devicetest`, and any other directory that `git grep -l "glutter-gen gpushaders"` finds. Then run `git diff --stat`. **Only `shaders_gen.go` files may change, and inside them only the new fields.** No `.spv` file may change. If an HLSL or MSL string changed, your naga is not 30.0.1 or you changed `compile`: fix that.

9. **A browser test that compiles every GLSL text.** This is the only GL code of the step:
   - In `internal/gpu/gles/glwebtest/run_js.go` add the mode `glsl`. It makes a canvas, gets a `webgl2` context with `syscall/js` directly, and for each pair (vertex entry, fragment entry) of each shader with GLSL: `createShader`, `shaderSource`, `compileShader`, `getShaderInfoLog`, then `createProgram`, `attachShader` twice, `linkProgram`, `getProgramInfoLog`. It posts a result with one record per pair: shader, entries, ok, log.
   - The shaders to test: all of `viewport3d/shaders` and `examples/gpu-triangle/shaders`. The pairs: every vertex entry with every fragment entry of the same module.
   - In `internal/gpu/gles/browser_test.go` add `TestBrowserGPUShadersCompileAsGLSL`. It runs the mode in Chromium and Firefox (`webtest.EachBrowser`) and fails for each pair that did not link, printing the log. Look at an existing test of that file for how a mode is run.

**Pitfalls**
- naga renames things. `msl.go` has `lookupMSLName` for that. Expect the same in GLSL.
- A uniform that both the vertex and the fragment entry read has **two** block names, one per stage. Store each in the bindings of its own entry (`EntryPoint.Bindings` is per entry, so this fits).
- Do not try to make the 2D shaders (no `-gpu`) produce GLSL.

**Tests**
- Table-driven tests in `glsl_test.go` over small WGSL files in `cmd/glutter-gen/testdata/gpushaders/`: a uniform, a texture with a sampler, a texture read only with `textureLoad` (`GLSampler` nil), a uniform read by both stages, and one case for each "unsupported" reason.
- Route tests for `ShadersGLSLMismatch`, `ShadersGLSLUnexpected`, `ShadersGLSLInvalid`.
- A test that a fresh generation of a testdata directory equals the checked-in one, and that `-check` fails after one GLSL byte is changed.
- These tests skip, naming the install command, when naga is not installed (see `hlsl_test.go` for the pattern).

**Browser tests:** `TestBrowserGPUShadersCompileAsGLSL` (task 9).

**Stop and ask when:** naga is missing; naga cannot write GLSL for a shader of the CAD paths (`mesh`, `line`, `point`, `grid`, `section`, `pick`, `select`, `tonemap`); a browser refuses a text and the cause is in naga's output, not in your code.

**Proof:** none. **Manual checks:** none.

**Done when:** the default "Done when"; the generated diff has only the new fields; the browser test passes in both browsers; `pbr` and `shadow` have `GLSLUnsupported: "storage buffer"` on their vertex entries and `env` has no GLSL (expected, steps 67.8 and 67.9 deal with them).

---

### 67.2 What a device lacks: `Features` and `GPUFeatureUnavailable`

**Goal:** a device can say that it has no compute, no storage buffers, no indirect draws and no independent blend, and that it is a compatibility device. A call that needs a missing feature fails in a defined way. The fake device can pretend to be such a device. **No real backend changes its behavior in this step.**

**What exists now**
- `explicit.Features` (`internal/gpu/explicit/device.go`, three fields) and its public copy `gpu.Features` (`gpu/limits.go`, `featuresOf`).
- Each backend has a `Features()` method: `internal/gpu/vulkan`, `d3d12`, `webgpu`, `metal`, and `internal/gpu/explicit/fakedevice`.
- The descriptor checks are the `Check…` functions in `internal/gpu/explicit/checks.go` and `limits.go`. Package `gpu` validates in its constructors (for example `validateBuffer` in `gpu/buffer.go`) and reports encoding mistakes with `misuse(...)` in `gpu/queue.go` (a panic with `GPUEncodingInvalid` in debug builds only).
- The test device of `gluttertest` is `GPURecorder` (`gluttertest/gpu.go`), turned on by `gluttertest.Opts{GPU: true}`. It wraps `fakedevice.New()`.

**Read:** SPEC §27.13 ("What WebGL 2 does not have", "The rules of a compatibility device"), §27.1, §27.2, §27.11, §14.4. Code: the files named above.

**Port from:** none.

**Tasks**

1. Add five `bool` fields to `explicit.Features` and to `gpu.Features`, each with a doc comment that says what `false` means for an app: `Compute`, `StorageBuffers`, `IndirectDraw`, `IndependentBlend`, `Compatibility`. Copy them in `featuresOf`.
2. In the four real backends and in `fakedevice`, return `Compute`, `StorageBuffers`, `IndirectDraw` and `IndependentBlend` as `true` and `Compatibility` as `false`. This is one line in each `Features()` method. `metal` builds only for darwin: check it with `GOOS=darwin GOARCH=arm64 go build ./...`, and say in `docs/IMPLEMENTED.md` that its tests were not run here.
3. New tag in `gpu/errors.go`: `TagGPUFeatureUnavailable = "GPUFeatureUnavailable"`, with a doc comment. The error has the metadata `feature` (one of `"compute"`, `"storage-buffers"`, `"indirect-draw"`, `"independent-blend"`, `"glsl"`), `label`, and for `"glsl"` also `reason` (the entry's `GLSLUnsupported`). Create each error in the function that fails, never in a helper (CLAUDE.md "Error handling").
4. Return `GPUFeatureUnavailable` from these constructors of package `gpu`, before the device is called:
   - `NewComputePipeline` when `!Features.Compute`;
   - `NewBuffer` with `BufferUsageStorage` when `!StorageBuffers`, and with `BufferUsageIndirect` when `!IndirectDraw`;
   - `NewTexture` with `TextureUsageStorageBinding` when `!Compute`;
   - `NewRenderPipeline` when two color targets differ in blend or in write mask and `!IndependentBlend`;
   - `NewRenderPipeline` when `Compatibility` is true and the vertex or the fragment entry has no `GLSL` (feature `"glsl"`).
5. Encoding mistakes, with `misuse` (debug builds panic, release builds return without doing anything): `BeginComputePass` without `Compute`; `DrawIndirect`, `DrawIndexedIndirect` and `DispatchWorkgroupsIndirect` (use the real method names of `gpu/pass.go`) without `IndirectDraw`.
6. The six rules of SPEC §27.13, checked only when `Compatibility` is true. Put each check where the same kind of check already is (a `Check…` function of `explicit`, or the validation of `gpu`), and return `GPUInvalidDescriptor` with the metadata `field` and `rule` (the rule's number):
   - rule 1: a bind group entry whose texture view is one layer of an array or one face of a cube;
   - rule 2: two views of one texture with different mip ranges in the bind groups of one draw (this one is found at the draw: `misuse`);
   - rule 3: a bind group entry whose texture has more than one sample (done in step 67.2: already true on every device, because `validateTexture` lets a multisampled texture be only a render attachment, so it cannot be bound; the test checks the refusal);
   - rule 4 and rule 6 are already covered: such a shader has no GLSL (task 4, last line);
   - rule 5: `CopyTextureToBuffer` into a buffer whose usage has anything besides `CopySrc` and `CopyDst` (`misuse`).
7. `fakedevice`: add `NewCompatibility() *Device`. It reports the five features as the WebGL device will (`Compute`, `StorageBuffers`, `IndirectDraw`, `IndependentBlend` false; `Compatibility` true), and these limits: `MaxUniformBindingSize` 16384, `MaxTextureSize` 2048, `MaxTextureArrayLayers` 256, the storage and compute limits 0, the rest as `explicit.DefaultLimits()`.
8. `gluttertest`: add `Opts.GPUCompatibility bool`. With `GPU` and `GPUCompatibility` both true, the recorder wraps `fakedevice.NewCompatibility()`.
9. `devicetest` (`internal/gpu/explicit/devicetest`): each scene that needs a feature starts with a skip, for example `if !env.Dev.Features().Compute { t.Skipf("needs Features.Compute") }`. The scenes of `scenes_compute.go` need `Compute`; find the ones that use storage buffers and indirect draws by reading them.
10. Documents: SPEC §27.2 (the API sketch gets the new fields), §27.11 (the new tag), `docs/GUIDE.md` (a short paragraph in the `gpu` section: how to read `Features` before using compute).

**Pitfalls**
- Do not check the new rules when `Compatibility` is false. The four real backends must accept everything they accepted before.
- `errcheck` (`go run ./cmd/glutter-gen errcheck -allow cmd/glutter-gen/errcheck.allow`) will complain if you build an error in a helper function.

**Tests**
- Table-driven, on `fakedevice.NewCompatibility()` through package `gpu` (see `gpu/*_test.go` for how a `gpu.Device` is made over a fake): each constructor of task 4 returns the tag, the route and the metadata; the same calls on `fakedevice.New()` succeed.
- In a file with `//go:build debug_mode`: each call of task 5 and the `misuse` rules of task 6 panic with `GPUEncodingInvalid`.
- The rules 1, 3 of task 6: error on the compatibility device, no error on the full one.
- `gluttertest`: `Opts{GPU: true, GPUCompatibility: true}` gives a device whose `Features().Compatibility` is true.
- Every existing test passes unchanged.

**Display, Wine, browser and device tests:** add one assertion to an existing device test of each backend you can run here (`vulkan`, `d3d12` under Wine, `webgpu` in Chromium): the four features are true and `Compatibility` is false.

**Proof:** none. **Manual checks:** none.

---

### 67.13 The speed of a game on the web (done after 67.2)

**Goal:** a game on the web spends its frames on drawing, not on crossing from wasm into JavaScript; a debug build of a game runs at the display's rate.

**Why:** the owner's request of 2026-12-02: "Benchmark glutter on webgpu on chrome and optimize it for FPS game". Measured with `glutter-web perf` in headless Chromium, WebGPU on the AMD GPU, `examples/game3d` (1536x864 at a ratio of 1.25): 7.97 ms of the UI thread a frame (native Vulkan: 0.28 ms of CPU), frames of up to 116 ms, and a debug build at 16 frames a second. Its number is after 67.12 so that the steps of the plan keep theirs; it was done between 67.2 and 67.3.

**What was done** (SPEC §9.5 "Decided in step 67.13", §23.1, §27.2 "Threads", §27.8):
1. `glutter-web build`, `serve` and `perf` take `-symbols`: a release build that keeps the names of the functions, for a V8 profile (`docs/PERFORMANCE.md`, "A game on the web", says how).
2. `internal/gpu/webgpu` keeps its bind groups between frames (`groupcache.go`), begins a render pass from numbers in the helper (`beginPass`), and writes the commands of a render pass into a stream that the helper replays at `End` (`handles_js.go`), the objects named by handles.
3. `internal/gpu/explicit`: a paint with no shader, no color filter and a fixed blend gets the zero spec without hashing it (`plainSpec`).
4. `viewport3d`: `Scene.Bounds` stays exact without a walk over every item when an item moves inside them.
5. `gpu`: the calls that a frame makes many times and that neither make, release nor submit check the goroutine only where `goid.TokenIsCheap` (new) says it costs nanoseconds; on wasm it walked the stack for every command.

**Tests:** `internal/gpu/webgpu` `TestGroupKeysNameTheEntriesByIdentity`, `TestTheGroupCacheForgetsWhatIsNotUsed`, and the browser suite (the device scenes draw through the stream, Chromium and Firefox); `viewport3d` `TestTheBoundsOfTheSceneStayExact` and `BenchmarkMoveAThousandItemsInsideALevel`; `gpu` `TestFrequentCallsCheckTheGoroutineWhereItIsCheap`; `internal/goid` `TestTheTokenIsCheapWhenTheCalibrationFoundTheOffset` and `TestTheTokenIsNotCheapWithoutTheAssembly` (wasm).

**Proof:** none (the numbers are in `docs/PERFORMANCE.md`). **Manual checks:** none.

### 67.3 The WebGL device: buffers, textures, samplers and limits

**Goal:** a new type `gles.GPUDevice` exists, implements `explicit.Device`, and can make and fill buffers, textures and samplers on a real WebGL 2 context and on Mesa. Pipelines and passes come in 67.4: their methods return an error for now.

**What exists now**
- `internal/gpu/gles/glapi.go`: the interface `glAPI`. It has what the 2D renderer needs. It lacks uniform buffers, sampler objects, 3D and array textures, multisampled renderbuffers, depth state and more.
- `gl_js.go`: `glJS` implements `glAPI` over WebGL 2. Each GL function is a bound `js.Value` in the struct `glFns`. GL objects are JavaScript values kept in a table (`objs`); their index is the `uint32` name. Read the comment at the top of the file before adding to it.
- `gl_purego.go`: the same over the system library. `fakegl_test.go`: `fakeGL` records calls and hands out names.
- `context.go`: `Context` (one GL context) with `Device()` returning `*gles.Device`. **`gles.Device` is the 2D renderer's own helper** (programs, pooled textures, a cache of GL state). It is not an `explicit.Device`. Do not confuse the two; the new type is `GPUDevice`.
- `explicit.Device` and the resource interfaces (`Buffer`, `Texture`, `Sampler`, ...) are in `internal/gpu/explicit/device.go`. `internal/gpu/webgpu` is another implementation for the browser: read it to see what each method must do.
- `internal/gpu/explicit/fakedevice` shows the checks every backend calls (`explicit.Check…`).

**Read:** SPEC §27.13 ("The device", "Clip space is still WebGPU's"), §27.1, §9.1, §9.3, §6.3 rules 4 and 9, D40. Code: `internal/gpu/gles/glapi.go`, `gl_js.go`, `gl_purego.go`, `fakegl_test.go`, `context.go`; `internal/gpu/explicit/device.go`; `internal/gpu/webgpu/` (the device file and its texture and buffer files).

**Port from:** none. Read the WebGL 2 specification and the OpenGL ES 3.0 specification for the calls.

**Files:** `internal/gpu/gles/glapi.go`, `gl_js.go`, `gl_purego.go`, `glconst.go`, `fakegl_test.go`; new files `internal/gpu/gles/gpudevice.go`, `gpubuffer.go`, `gputexture.go`, `gpuformat.go` and their `_test.go` files; `internal/gpu/gles/glwebtest/run_js.go`; `internal/gpu/gles/browser_test.go`; CLAUDE.md (the `internal/gpu/` line of "Layout": add that `gles` also has `GPUDevice`, the `explicit.Device` of the web's `webgl` renderer).

**Tasks**

1. **Extend `glAPI`**, in all three implementations, with what this step needs. Add the constants to `glconst.go`.
   - buffers: `bindBufferBase`, `bindBufferRange`, `copyBufferSubData`;
   - sampler objects: `genSampler`, `deleteSampler`, `bindSampler`, `samplerParameteri`, `samplerParameterf`;
   - textures: `texStorage2D`, `texStorage3D`, `texSubImage3D`, `texParameterf`;
   - renderbuffers: `renderbufferStorageMultisample`, `getInternalformatSamples(target, format uint32) []int32` (WebGL: `getInternalformatParameter(target, format, SAMPLES)`; GLES: `glGetInternalformativ`);
   - extensions: `hasExtension(name string) bool` that also turns the extension on (WebGL: `getExtension(name)` is truthy; GLES: the name is in the extension list).
   - In `fakeGL`: record each call as the existing methods do (`g.rec(...)`), keep the live objects in `g.live` under a new kind (`"sampler"`), and add a field for the extensions that a test wants (`extensionList` exists).
2. **`gpuformat.go`**: one table from `explicit.TextureFormat` to the GL internal format, the upload format and the upload type:

   | Format | internal format | format | type |
   |---|---|---|---|
   | `RGBA8Unorm` | `RGBA8` | `RGBA` | `UNSIGNED_BYTE` |
   | `BGRA8Unorm` | `RGBA8` | `RGBA` | `UNSIGNED_BYTE` (swap bytes 0 and 2 of each pixel on upload and on read-back) |
   | `R8Unorm` | `R8` | `RED` | `UNSIGNED_BYTE` |
   | `RGBA16Float` | `RGBA16F` | `RGBA` | `HALF_FLOAT` |
   | `RGBA32Float` | `RGBA32F` | `RGBA` | `FLOAT` |
   | `R32Float` | `R32F` | `RED` | `FLOAT` |
   | `R32Uint` | `R32UI` | `RED_INTEGER` | `UNSIGNED_INT` |
   | `RG32Uint` | `RG32UI` | `RG_INTEGER` | `UNSIGNED_INT` |
   | `Depth32Float` | `DEPTH_COMPONENT32F` | `DEPTH_COMPONENT` | `FLOAT` |
   | `Depth24PlusStencil8` | `DEPTH24_STENCIL8` | `DEPTH_STENCIL` | `UNSIGNED_INT_24_8` |

3. **`gpudevice.go`**: the type and its constructor.
   ```go
   // GPUDeviceOpts are the options of NewGPUDevice.
   type GPUDeviceOpts struct {
       Log         *slog.Logger
       CheckErrors bool                // call getError after each submission and log what it says; tests turn it on
       Soon        func(fn func())     // runs fn on the UI thread a little later; used from step 67.5 on; may be nil
   }
   func NewGPUDevice(c *Context, opts GPUDeviceOpts) (*GPUDevice, error)
   ```
   - It keeps `c.dev.gl` (the `glAPI`) and `c.dev` (the 2D helper, for `ResetState` in step 67.4).
   - It fails with a new error `GLDeviceExtensionMissing` (metadata `extension`) when `hasExtension("EXT_color_buffer_float")` is false.
   - `Features()`: `Float32Filterable` = `hasExtension("OES_texture_float_linear")`; `IndependentBlend` = `hasExtension("OES_draw_buffers_indexed")`; `Compute`, `StorageBuffers`, `IndirectDraw`, `TimestampQuery` false; `Compatibility` true.
   - `Limits()`: start from `explicit.DefaultLimits()` and lower each value to what the context reports with `getInteger`: `MAX_TEXTURE_SIZE`, `MAX_3D_TEXTURE_SIZE`, `MAX_ARRAY_TEXTURE_LAYERS`, `MAX_COLOR_ATTACHMENTS` and `MAX_DRAW_BUFFERS` (the smaller of the two), `MAX_VERTEX_ATTRIBS`, `MAX_UNIFORM_BLOCK_SIZE`, `MAX_UNIFORM_BUFFER_BINDINGS`, `MAX_TEXTURE_IMAGE_UNITS`, `UNIFORM_BUFFER_OFFSET_ALIGNMENT` (the offset alignment is the larger of the two). The storage and compute limits are 0. Never report more than the default.
   - `NewSwapchain` fails with `GLDeviceNoSwapchain`. `NewComputePipeline`, `NewComputeBindGroup` and `NewQuerySet` fail with the errors that `fakedevice.NewCompatibility()` gives for them (read how `webgpu` reports `GPUQueryUnsupported`).
   - `NewPipeline`, `NewBindGroup`, `Begin`: return an error `GLDeviceNotImplemented` with a `// TODO(step 67.4)` comment. Step 67.4 removes the tag.
   - `Close`: delete every GL object the device still has.
4. **Buffers** (`gpubuffer.go`): `NewBuffer(size, usage)` and `WriteBuffer`.
   - Call the same `explicit.Check…` function that `webgpu` calls.
   - The GL target used to create and fill: `ELEMENT_ARRAY_BUFFER` when the usage has `BufferIndex`, else `ARRAY_BUFFER`.
   - **WebGL rule:** a buffer that was ever bound to `ELEMENT_ARRAY_BUFFER` can never be bound to another target, and the other way around. So when the usage has `BufferIndex` **and** another data usage (`BufferVertex`, `BufferUniform`), make **two** GL buffers, one for each kind, and write every `WriteBuffer` into both.
   - A buffer whose usage has only `BufferCopySource` and `BufferCopyDestination` also keeps its bytes in a Go slice of its size (step 67.5 reads it back from there). `WriteBuffer` writes the slice too.
   - `Destroy` deletes the GL buffers. Twice is fine.
5. **Textures** (`gputexture.go`): `NewTexture`, `WriteTexture`, `WriteTextureRegion`, `Level`, `Layer`, `Destroy`.
   - One sample: a GL texture with **immutable storage**: `texStorage2D` for 2D (`TEXTURE_2D`) and cubes (`TEXTURE_CUBE_MAP`), `texStorage3D` for arrays (`TEXTURE_2D_ARRAY`) and 3D (`TEXTURE_3D`).
   - Four samples: a **renderbuffer** made with `renderbufferStorageMultisample`. First ask `getInternalformatSamples`; when 4 is not in the list, fail with `GPUInvalidDescriptor` (metadata `field` `SampleCount`).
   - Upload: `pixelStorei(UNPACK_ALIGNMENT, 1)` and `pixelStorei(UNPACK_ROW_LENGTH, stride / bytesPerPixel)` before, and **set `UNPACK_ROW_LENGTH` back to 0 after**. The data's first row is the top row; upload it as it is (no flipping). A cube face is uploaded with `texSubImage2D` on `TEXTURE_CUBE_MAP_POSITIVE_X + face`; arrays and 3D with `texSubImage3D`.
   - `Level(i)` and `Layer(level, layer)` return small view values that remember the parent texture, the level and the layer. They own nothing.
   - After a texture upload, bind texture 0 again on the unit you used, so the 2D renderer's cache is not wrong (step 67.4 adds the full clean-up).
6. **Samplers**: `NewSampler(desc)` makes a sampler object. Map the filters, the address modes and the compare function with `samplerParameteri`. Also make, once for the device, a **default sampler**: nearest filters, clamp to edge. Step 67.4 binds it for a texture that a shader reads only with `textureLoad`.
7. **A way to run it for real.**
   - `glwebtest`: a mode `resources` that makes a `gles.Renderer`, attaches a canvas, gets its `Context`, calls `NewGPUDevice`, and then makes one texture of every format and kind, one buffer of every usage and one sampler, writes into each, calls `getError` after each, and posts the features, the limits and the GL errors. If `Renderer` has no accessor for its `Context`, add `func (r *Renderer) Context() *Context` (nil before the first attach).
   - `browser_test.go`: `TestBrowserGPUDeviceResources`, in both browsers: no GL error, `Compatibility` true, `MaxTextureSize` at least 2048.
   - A display test `TestDisplayGPUDeviceResources` beside `device_display_test.go` (use its helper `onDisplay`), doing the same on Mesa.

**Pitfalls**
- **Integer and depth textures cannot be filtered.** Nothing to do here, but remember it for 67.4: such a texture must be bound with a nearest sampler or it reads as black.
- `texStorage` fixes the number of levels. Use `desc.MipLevels` (1 when it is 0).
- A WebGL context reports GL errors lazily and `getError` is slow. Only call it when `CheckErrors` is on.
- The UI goroutine must never wait for a JavaScript promise (SPEC §23.3). Nothing in this step needs one.

**Tests (unit, over `fakeGL`, table-driven)**
- For every format, kind and usage: the GL calls that `NewTexture` and `NewBuffer` make (compare with `fakeGL`'s log).
- An index buffer with the vertex usage makes two GL buffers, and a write goes to both.
- `Limits()` on a fake with small answers is lowered; on a fake with huge answers it stays at the defaults.
- Route tests: `GLDeviceExtensionMissing`, `GLDeviceNoSwapchain`, `GPUInvalidDescriptor` for 4 samples on a format without them.
- A memory test with `internal/leaktest` (see `leak_test.go` of the package): 1,000 textures, buffers and samplers made and destroyed leave no live GL object in the fake and a flat heap.

**Browser tests:** `TestBrowserGPUDeviceResources`. **Display tests:** `TestDisplayGPUDeviceResources`.

**Proof:** none. **Manual checks:** none.

---

### 67.4 The WebGL device: pipelines, bind groups, passes and draws

**Goal:** the device draws. The render scenes of `explicit/devicetest` pass on it in Chromium, in Firefox and on Mesa, and a submission leaves the GL context in the state the 2D renderer expects.

**What exists now**
- After 67.3: `gles.GPUDevice` with buffers, textures and samplers. After 67.1: every shader has `GLSL`, `GLName` and `GLSampler`.
- The interfaces to implement are in `internal/gpu/explicit/device.go`: `Pipeline`, `BindGroup`, `Encoder`, `Pass`, and the descriptors `PipelineDesc`, `PassDesc`, `ColorAttachment`, `DepthAttachment`, `Binding`.
- `internal/gpu/explicit/devicetest`: `Run(t, env)` runs every scene on `env.Dev`. `NewCollector()` makes a `T` that collects results where there is no `*testing.T` (a browser page). `internal/gpu/webgpu/gpuwebtest/run_js.go` (function `scenes`) and `TestBrowserScenes` in `internal/gpu/webgpu/browser_test.go` show how the WebGPU device runs it in a page: **copy that pattern.**
- The scenes read their results back through the encoder (`ReadTexture`, `ReadTextureBytes`, `ReadBuffer`). Those are step 67.5. **For this step, implement `ReadTexture` and `ReadTextureBytes` in the simplest way: a blocking `readPixels` at `Submit`, with `done` called from the next call of `GPUDevice.Poll()`.** Step 67.5 replaces it with the non-blocking form.

**Read:** SPEC §27.13 ("The device", "Clip space is still WebGPU's"), §27.1 (clip space; first instance and first vertex), §9.3. Code: `internal/gpu/webgpu` (its pipeline, bind group and pass files), `internal/gpu/explicit/devicetest/scenes.go` and `env.go`, `internal/gpu/gles/device.go` (`ResetState`, `resetState`).

**Port from:** none.

**Files:** `internal/gpu/gles/glapi.go` and its three implementations; new `internal/gpu/gles/gpupipeline.go`, `gpupass.go`, `gpustate.go` and tests; `gpudevice.go`; `glwebtest/run_js.go`; `browser_test.go`; a display test file.

**Tasks**

1. **Extend `glAPI`** (all three implementations):
   - programs: `getUniformBlockIndex`, `uniformBlockBinding`;
   - framebuffers: `framebufferTextureLayer`, `drawBuffers`, `readBuffer`, `clearBufferfv`, `clearBufferiv`, `clearBufferuiv`, `clearBufferfi`, `invalidateFramebuffer`;
   - state: `depthFunc`, `depthMask`, `clearDepthf`, `polygonOffset`, `cullFace`, `frontFace`, `stencilFuncSeparate`, `stencilOpSeparate`, `stencilMaskSeparate`, `blendEquationSeparate`, `blendColor`;
   - with `OES_draw_buffers_indexed` only: `blendFuncSeparatei`, `blendEquationSeparatei`, `colorMaski` (on WebGL these are methods of the extension object).
2. **Pipelines** (`NewPipeline(desc)`):
   - Find the vertex and the fragment entry in `desc.Shader` (`Shader.Entry(name)`). When either has no `GLSL`, fail with a new error `GLDeviceShaderUnsupported` (metadata `entry` and `reason`, the entry's `GLSLUnsupported`). An app never sees it: package `gpu` already refused such a pipeline with `GPUFeatureUnavailable` (step 67.2 task 4). It is for code that uses the device directly, such as `devicetest`.
   - **Link lazily**: make the GL program at the first draw that uses the pipeline, then keep it. Keep programs in a map keyed by (shader pointer, vertex entry, fragment entry), so two pipelines with the same shader share one program.
   - Compile failure or link failure: return an error with the browser's log in the metadata `log`. Package `gpu` turns it into `GPUShaderCompileFailed` (read how it does that for the other backends in `gpu/pipeline.go` and do what they do).
   - **After the link, once:**
     - Uniform blocks. Collect the uniform buffer bindings of both entries. Give each distinct (group, binding) a **binding point**: 0, 1, 2, ... in the order of group then binding. For each entry's `GLName`: `i := getUniformBlockIndex(program, name)`, then `uniformBlockBinding(program, i, point)`.
     - Textures. Collect the texture bindings of both entries. Give each distinct (group, binding) a **texture unit** 0, 1, 2, ... the same way. `useProgram(program)`, then for each entry's `GLName`: `uniform1i(getUniformLocation(program, name), unit)`.
     - Remember, for each texture unit: the texture's (group, binding), its `GLSampler` (or none), and its GL target from the binding's `Dimension`.
   - Keep the fixed state of the descriptor: topology, cull mode, front face, depth and stencil state, blend and mask per target.
3. **Bind groups** (`NewBindGroup(p, group, entries)`): a plain Go value that keeps the entries. No GL call.
4. **The encoder.** `Begin()` returns an encoder. **GL is immediate: each encoder method makes its GL calls at once.** `Submit()` does the clean-up of task 9.
5. **Render passes** (`BeginRenderPass(desc)`; `BeginPass(target, load, clear)` calls it):
   - **FBO.** Keep a map from the list of attachments (texture identity, level, layer, for each color and for depth) to an FBO. Make it when missing: `framebufferTexture2D` for a 2D texture or a cube face (`TEXTURE_CUBE_MAP_POSITIVE_X + layer`), `framebufferTextureLayer` for an array layer or a 3D slice, `framebufferRenderbuffer` for a multisampled target. Attach depth to `DEPTH_ATTACHMENT`, or to `DEPTH_STENCIL_ATTACHMENT` for `Depth24PlusStencil8`. Call `drawBuffers` with one entry per color attachment. Check `checkFramebufferStatus` and return an error with the status when it is not complete. When a texture is destroyed, delete the FBOs that use it.
   - **Viewport:** `viewport(0, 0, width, height)` of the target level.
   - **Clears.** Before clearing: `disable(SCISSOR_TEST)`, `colorMask(true, true, true, true)`, `depthMask(true)`, `stencilMask(0xFFFFFFFF)` — a clear obeys the scissor and the masks. Then for each color attachment with `Load` = clear: `clearBufferfv(COLOR, i, rgba)` for a float or normalized format, `clearBufferuiv` for `R32Uint` and `RG32Uint`. Depth: `clearBufferfv(DEPTH, 0, [d])`; depth with stencil: `clearBufferfi(DEPTH_STENCIL, 0, d, s)`.
   - **End.** For each color attachment with a `Resolve` target: bind the pass's FBO as `READ_FRAMEBUFFER` and an FBO of the resolve texture as `DRAW_FRAMEBUFFER`, select the attachment with `readBuffer(COLOR_ATTACHMENT0 + i)`, and `blitFramebuffer` the whole size with `NEAREST`. For an attachment whose `Store` is discard, `invalidateFramebuffer`.
6. **Pipeline state at `SetPipeline`**: `useProgram`; topology kept for the draw; `enable/disable(CULL_FACE)` and `cullFace`; depth test, `depthFunc`, `depthMask`, `polygonOffset` with `POLYGON_OFFSET_FILL`; stencil test with the separate calls for front and back; blend and color mask (per target with the `…i` calls only when the pipeline needs them).
   - **Front face is swapped:** `explicit` `Ccw` → `frontFace(CW)`, `Cw` → `frontFace(CCW)`. Reason: naga's GLSL turns y around at the end of the vertex shader, which mirrors every triangle. Because of the same turn, the cull mode is **not** swapped, and the stencil's front and back states are **not** swapped (they follow the front face you set).
   - Blending is off for integer targets (`R32Uint`, `RG32Uint`).
7. **Resources at each draw.** Before `drawArrays…` or `drawElements…`, bind what the pipeline reads from the groups that were set with `SetBindGroup`:
   - each uniform binding: `bindBufferRange(UNIFORM_BUFFER, point, glBuffer, entry.Offset + dynamicOffset, size)`, where `size` is `entry.Size`, or the buffer's size minus the offset when `entry.Size` is 0;
   - each texture unit: `activeTexture(TEXTURE0 + unit)`, `bindTexture(target, glTexture)`, and `bindSampler(unit, s)` where `s` is the sampler object of the entry that `GLSampler` names (it may be in **another group**), or the device's default nearest sampler when `GLSampler` is nil;
   - a view of one mip level (`Level(i)`): set `TEXTURE_BASE_LEVEL` and `TEXTURE_MAX_LEVEL` of the texture to `i`, and set them back to the whole range after the draw.
   - Skip the calls when nothing changed since the last draw (keep the last bound values in `gpustate.go`). Every GL call crosses into JavaScript, so this cache matters.
8. **Vertex input and draws.**
   - One VAO per pipeline. Before a draw, when the vertex buffers, their offsets, the index buffer, the base vertex or the first instance differ from what this VAO was last set up with, set it up again: for each attribute of each `VertexBufferLayout`, `bindBuffer(ARRAY_BUFFER, buf)`, `enableVertexAttribArray(location)`, `vertexAttribPointer` (or `vertexAttribIPointer` for integer formats) with the attribute's location, and `vertexAttribDivisor(location, 1)` for a per-instance layout (0 otherwise). The location is the WGSL `@location`.
   - **WebGL 2 has no base vertex and no first instance.** Add them to the pointer's offset instead: `offset + baseVertex*stride` for a per-vertex buffer, `offset + firstInstance*stride` for a per-instance buffer.
   - `Draw(vertices, instances, firstVertex, firstInstance)` → `drawArraysInstanced(mode, firstVertex, vertices, instances)`.
   - `DrawIndexed(indices, instances, firstIndex, baseVertex, firstInstance)` → `drawElementsInstanced(mode, indices, type, indexOffset + firstIndex*indexSize, instances)`, with `UNSIGNED_SHORT` after `SetIndexBuffer` and `UNSIGNED_INT` after `SetIndexBuffer32`. Bind the index buffer's **element-array** GL buffer (see step 67.3 task 4) while the VAO is bound.
   - `SetScissor(r)`: `enable(SCISSOR_TEST)` and `scissor(r.Min.X, r.Min.Y, r.Dx(), r.Dy())`. **No y flip**: thanks to the turn in the vertex shader, row 0 of a target is its top row, exactly as the rectangle says.
   - `SetStencilReference(ref)`: set it with the stencil functions.
   - `DrawIndirect` and `DrawIndexedIndirect`: do nothing (package `gpu` already refused them).
9. **The end of a submission** (`Submit()`), so that the 2D renderer finds the context as it expects:
   - `bindVertexArray(0)`, `bindFramebuffer(FRAMEBUFFER, 0)`, `useProgram(0)`;
   - for every texture unit the submission used: `bindSampler(unit, 0)` and `bindTexture(target, 0)`; then `activeTexture(TEXTURE0)`;
   - `bindBuffer` 0 for `ARRAY_BUFFER`, `UNIFORM_BUFFER`, `PIXEL_PACK_BUFFER`, `PIXEL_UNPACK_BUFFER`;
   - back to GL's defaults: `disable(DEPTH_TEST)`, `depthMask(true)`, `depthFunc(LESS)`, `disable(CULL_FACE)`, `frontFace(CCW)`, `disable(POLYGON_OFFSET_FILL)`, `drawBuffers([BACK])` is **not** needed (it is state of each FBO), `pixelStorei(UNPACK_ROW_LENGTH, 0)`;
   - then call the 2D helper's `ResetState()` (`gles.Device.ResetState` in `device.go`): it sets the rest and makes the 2D renderer forget what it cached;
   - forget the device's own cached state;
   - when `CheckErrors` is on: `getError()` until it returns 0, and log each error with `opts.Log` at Error level.
10. **`GPUDevice.Poll()`** (exported): runs the `done` functions that are ready. In this step: those of the blocking reads.
11. **Run the scenes.**
    - `glwebtest`: a mode `scenes`, copied from `gpuwebtest`'s `scenes`: `env := &devicetest.Env{Dev: dev, Pixels: true, Settle: func() { time.Sleep(time.Millisecond); dev.Poll() }}`, then `devicetest.Run(c, env)` with a collector, and post the results. Open the device with `CheckErrors: true`.
    - `browser_test.go`: `TestBrowserGPUDeviceScenes`, in both browsers: every scene passes or is skipped with a reason that names a feature. Print the skipped names.
    - A display test `TestDisplayGPUDeviceScenes` that does the same on Mesa with `devicetest/gotest` (see how `internal/gpu/vulkan/scenes_display_test.go` uses it).

**Pitfalls (each of these has cost people days)**
- **A texture with integer or depth format, or any texture read with `textureLoad`, must have a nearest sampler bound.** With the default filter it is "incomplete" and reads as zero, with no GL error.
- **A uniform block must be backed by at least as many bytes as the block's size**, or the draw fails with `INVALID_OPERATION`.
- **A clear obeys the scissor and the write masks.** Reset them before clearing.
- **The element-array binding belongs to the VAO.** Bind the index buffer after `bindVertexArray`.
- **Do not draw into a texture that the same draw reads.** WebGPU forbids it too; if a scene does it, the scene is wrong.
- **Forgetting `bindSampler(unit, 0)` at the end** makes the 2D renderer's images look wrong (wrong filter) in a later frame. The test of task "Tests" below catches it.
- When a scene fails only in one browser, read the GL error the page logged before changing code.

**Tests (unit, over `fakeGL`, table-driven)**
- The GL calls of each pipeline state (every topology, cull mode, compare function, stencil operation, blend factor).
- The calls after a link: block bindings and sampler units, for a shader whose uniform is read by both stages.
- A draw with a base vertex and a first instance: the pointer offsets.
- A second draw with the same state makes only the draw call.
- The calls of `Submit()` (task 9), in order.
- Route tests: an incomplete framebuffer, a link failure.
- A memory test: 1,000 pipelines and bind groups made and destroyed, and 1,000 passes on 10 different targets, leave no live GL object.

**Browser tests:** `TestBrowserGPUDeviceScenes`. **Display tests:** `TestDisplayGPUDeviceScenes`.

**Stop and ask when:** a render scene of `devicetest` fails in both browsers and on Mesa after a real attempt, and the cause is the GLSL that naga wrote.

**Proof:** none. **Manual checks:** none.

---

### 67.5 The WebGL device: copies, read-back and a lost context

**Goal:** the device copies between buffers and textures, reads data back **without ever blocking the UI goroutine**, tells when submitted work is done, and survives a lost and restored WebGL context. Every scene of `devicetest` that the features allow passes.

**What exists now**
- The `Encoder` methods still missing: `CopyTexture`, `CopyBuffer`, `CopyBufferToTexture`, `CopyTextureToBuffer`, `ReadBuffer`, `OnComplete`; and the blocking `ReadTexture`/`ReadTextureBytes` of step 67.4.
- A lost context today: `internal/gpu/gles/webgl.go` (`lossState`, the interface `lossy`), `context_js.go` (`webEGL`, the events `webglcontextlost` and `webglcontextrestored`), `context.go` (`Context.Lost`, `Context.rebuild`), `renderer.go` (`Renderer.recover`). The 2D renderer makes all its objects again after a restore.
- `internal/gpu/explicit/half.go` converts between 32-bit and 16-bit floats.

**Read:** SPEC §27.13 ("Read-back and work done", "Loss", rule 5), §27.2 (device loss, `Buffer.Read`), §23.3. Code: the files above; how `internal/gpu/webgpu` implements `ReadBuffer` and device loss.

**Port from:** none.

**Tasks**

1. **Extend `glAPI`**: `fenceSync() uint32`, `clientWaitSync(sync uint32) (signaled bool, failed bool)` (always with a timeout of 0), `deleteSync`, and `getBufferSubData(target uint32, offset int, dst []byte)` (WebGL: `getBufferSubData`; GLES has no such call: use `glMapBufferRange` with `GL_MAP_READ_BIT`, copy, `glUnmapBuffer`).
2. **Copies that are simple:**
   - `CopyBuffer`: `bindBuffer(COPY_READ_BUFFER, src)`, `bindBuffer(COPY_WRITE_BUFFER, dst)`, `copyBufferSubData`. When the destination has two GL buffers (step 67.3 task 4), return the error of SPEC §27.13 ("a GPU copy into such a buffer is `GPUFeatureUnavailable`" — here an `explicit` error that names the buffer; check it in package `gpu` beside the other feature checks of step 67.2 and add the test there).
   - `CopyBufferToTexture`: bind the source to `PIXEL_UNPACK_BUFFER` and call `texSubImage2D`/`texSubImage3D` with an offset instead of data (add the `glAPI` variants that take an offset). Unbind afterwards.
   - `CopyTexture` (texture to texture): bind an FBO of the source level and layer as the read framebuffer, bind the destination texture, `copyTexSubImage2D` (add `copyTexSubImage3D` for an array or 3D destination). For arrays and cubes, one layer or face at a time. `viewport3d` uses this to copy a 2D array of six layers into the six faces of a cube: test exactly that.
3. **Read-back, non-blocking.** One mechanism for `CopyTextureToBuffer`, `ReadTexture`, `ReadTextureBytes` and `ReadBuffer`:
   - For a texture: bind an FBO of the source as read framebuffer; make a temporary GL buffer on `PIXEL_PACK_BUFFER` sized for the **widened** data; `readPixels` into it (offset 0). `readPixels` in WebGL 2 only promises these forms, so always use them:

     | Texture format | read as | bytes per pixel read | what to do on the CPU |
     |---|---|---|---|
     | `RGBA8Unorm` | `RGBA`, `UNSIGNED_BYTE` | 4 | nothing |
     | `BGRA8Unorm` | `RGBA`, `UNSIGNED_BYTE` | 4 | swap bytes 0 and 2 |
     | `R8Unorm` | `RGBA`, `UNSIGNED_BYTE` | 4 | keep byte 0 |
     | `RGBA32Float` | `RGBA`, `FLOAT` | 16 | nothing |
     | `RGBA16Float` | `RGBA`, `FLOAT` | 16 | convert each float to a half float (`explicit/half.go`) |
     | `R32Float` | `RGBA`, `FLOAT` | 16 | keep the first float |
     | `R32Uint` | `RGBA_INTEGER`, `UNSIGNED_INT` | 16 | keep the first uint32 |
     | `RG32Uint` | `RGBA_INTEGER`, `UNSIGNED_INT` | 16 | keep the first two |

     A depth texture cannot be read (SPEC §27.2 already says it is not copied).
   - Make a fence right after: `fenceSync()`, then `flush()`.
   - Put a record in a list of pending reads: the fence, the temporary buffer, the format, the size, the row layout the caller asked for, and what to do with the bytes.
   - **`Poll()`** walks the list in order. For each record whose fence is signaled: `getBufferSubData`, do the CPU step of the table, lay the rows out as the caller asked (the first row is the top row; no flip), delete the fence and the temporary buffer, and then:
     - `ReadTexture`/`ReadTextureBytes`: call `done`.
     - `CopyTextureToBuffer`: write the bytes into the destination buffer's Go slice (the buffer has only copy usages, rule 5, so it has one: step 67.3 task 4) and into its GL buffer with `bufferSubData`.
   - `ReadBuffer(src, offset, size, done)`: add a record with a fence and no temporary buffer. When its fence is signaled, and every earlier record that writes into `src` is done, call `done` with the bytes of the Go slice. For a buffer without a Go slice (it has a data usage), read the GL buffer with `getBufferSubData`.
   - A record that stops at an unsignaled fence stops the walk: order is kept.
   - `done` is never called inside the encoder call or inside `Submit`. Only from `Poll`.
4. **Who calls `Poll`:**
   - `Submit()` calls it at its start (for older records);
   - the 2D renderer will call it at each frame (step 67.6);
   - while the list is not empty, the device asks `opts.Soon(d.Poll)` once per `Poll` that left something pending. `Soon` is given by whoever made the device. In `glwebtest` and in the display tests it can be nil: their loops call `Poll` themselves.
5. **`OnComplete(fn)`**: a record with a fence and nothing else; `fn` runs from `Poll`.
6. **A lost context.**
   - `GPUDevice.Lose(err error)`: marks the device lost. Afterwards every method does nothing, or returns the one `GPUDeviceLost` error of `explicit` (read `internal/gpu/explicit/errors.go` and how `webgpu` makes it); every pending read gets that error through `done` at the next `Poll`. GL objects are **not** deleted (they are already gone with the context).
   - Nothing else in this step: step 67.6 calls `Lose` from the renderer and opens a new device after the restore.
7. Remove the blocking read of step 67.4.
8. `glwebtest` mode `gpuloss` and `TestBrowserGPUDeviceLost`: open a device, start a read, lose the context with `WEBGL_lose_context` (see the existing mode `loss`), call `Lose`, check that the read's `done` gets `GPUDeviceLost`; restore, open a **new** device on the restored context, draw one `devicetest` scene on it.

**Pitfalls**
- **A WebGL fence never becomes signaled inside the task that made it.** A loop that calls `clientWaitSync` again and again without returning to the browser's event loop waits forever. In Go on the web, `time.Sleep` lets the event loop run. Never write a waiting loop in the device; tests wait with `Settle`.
- Call `flush()` after `fenceSync()`, or some browsers never signal it.
- `readPixels` into a pixel pack buffer takes a **byte offset**, not a slice. That needs its own `glAPI` method.
- Rows: the caller's `bytesPerRow` can be larger than width × bytes per pixel. Copy row by row.

**Tests (unit, over `fakeGL`; give the fake a way to say when a fence is signaled)**
- Each copy: its GL calls.
- A read whose fence is signaled at the first `Poll`, at the fourth `Poll`, and never: `done` runs once, at the right time, and `Soon` was asked again each time something stayed pending.
- The CPU step of each row of the table, against hand-written bytes.
- Two reads in order: the second's `done` never runs before the first's.
- `CopyTextureToBuffer` then `ReadBuffer` of the same buffer gives the copied bytes (this is what `viewport3d`'s pick does: `viewport3d/pick.go`).
- A read pending at `Lose` gets `GPUDeviceLost`; its route is tested.
- A leak test: 10,000 reads leave no live fence and no live buffer in the fake, and a flat heap.

**Browser tests:** `TestBrowserGPUDeviceScenes` again, now with every scene that the features allow (copies, read-back of every format, work done); `TestBrowserGPUDeviceLost`. **Display tests:** `TestDisplayGPUDeviceScenes` again.

**Proof:** none. **Manual checks:** none.

---

### 67.6 The page shows it: the engine, texture layers in `gles`, and `examples/gpu-triangle`

**Goal:** with the `webgl` renderer, `gpu.DeviceOf` returns the device and `gpu.View` draws. `examples/gpu-triangle` shows its lit cube in Firefox, and in Chromium with `?GLUTTER_RENDERER=webgl`.

**What exists now**
- `internal/engine/gpuhost.go`: `gpuHub` keeps the device for package `gpu`. `hasDevice()` decides from a list of names, `explicitRenderers`, and `"webgl"` is not in it. The renderers tell the hub about their device through `cfg.gpuEvent` (a `func(explicit.DeviceEvent)`), and read the registered textures from `cfg.gpuTextures` (an `*explicit.TextureRegistry`). See `internal/engine/webgpu_renderer.go`: `OnDevice: cfg.gpuEvent, Textures: cfg.gpuTextures`.
- `internal/engine/gles_renderer.go`: `glesRenderer` wraps `gles.Renderer` for both `"gles"` (Linux, Android) and `"webgl"`. `internal/engine/backends_js.go`: `newWebGLRenderer` makes the `"webgl"` one.
- `internal/gpu/gles/renderer.go`: `RendererOpts` and `Renderer`. `internal/gpu/gles/shapes.go`, around `case gpu.CommandTexture:`: the 2D renderer **skips** a texture layer today.
- `internal/gpu/explicit/texture_layer.go`: how the explicit 2D renderer draws a texture layer. **This is the behavior to copy.** `internal/gpu/explicit/renderer.go` sets `tracker.TextureVersion` so that a layer is redrawn when its texture changed.
- `gpu/view.go`: `gpu.View` draws into its texture and submits **while the scene is built**, before the renderer's `Draw` of that frame.

**Read:** SPEC §27.13 ("The texture layer in `gles`", "The engine"), §27.4 (all), §27.5, §9.1, §9.6. Code: the files above, and `internal/gpu/gles/images.go` (how the 2D renderer draws an image).

**Port from:** none.

**Tasks**

1. **`gles.RendererOpts`** gets four fields, with doc comments:
   ```go
   GPUDevice bool                             // open a GPUDevice at the first frame (the web's webgl renderer sets it)
   OnDevice  func(explicit.DeviceEvent)       // told about the device, as explicit.RendererOpts.OnDevice
   Textures  *explicit.TextureRegistry        // the textures that texture layers show
   Soon      func(fn func())                  // given to the device (GPUDeviceOpts.Soon)
   ```
2. **`gles.Renderer` opens the device.** At the first frame, after the context exists and when `opts.GPUDevice` is true: `NewGPUDevice`. On success, call `OnDevice` with `DeviceOpened`. On `GLDeviceExtensionMissing`, remember that there will be no device and log once at Info: `"no GPU device: the WebGL 2 context has no EXT_color_buffer_float"`. Add `func (r *Renderer) GPUDeviceState() explicit.HostState`: `HostPending` before the first frame, `HostReady` with a device, `HostUnavailable` when the option is off or the extension is missing.
3. **Each frame**, at the start of `render`: call the device's `Poll()`.
4. **Loss.** Where the renderer finds its context lost (`Renderer.recover`, `Context.Lost`): call the device's `Lose(err)` and `OnDevice` with `DeviceLost` (**before** anything else is rebuilt), and forget the device. After the context is restored and the 2D objects are rebuilt: open a new device and send `DeviceOpened`. In `Renderer.Close`: `DeviceClosed`, then close the device.
5. **The engine.**
   - `glesRenderer` (engine) passes the four new options only when its name is `"webgl"`: `GPUDevice: true`, `OnDevice: cfg.gpuEvent`, `Textures: cfg.gpuTextures`, and `Soon`: a function that runs `fn` on the UI thread a few milliseconds later. Find how the engine posts work to the UI thread (search `internal/engine` for the platform's `Post`); a timer goroutine must **post** `fn`, never call it itself, because only the UI thread may touch GL.
   - `glesRenderer` gets `DeviceState() explicit.HostState` (it returns `HostPending` before its `gles.Renderer` exists).
   - `gpuHub.hasDevice()`: when the chosen renderer has a `DeviceState()` method, a device exists unless the state is `HostUnavailable`. Renderers without the method keep the list of names.
   - The Info line that the engine logs for a texture layer without GPU textures names WebGL 2 too.
6. **The texture layer in `gles`** (`shapes.go`, `case gpu.CommandTexture:`):
   - With no device (Linux, Android, or the extension missing): keep today's skip.
   - With a device: look the id up in `opts.Textures` (`Lookup(dev, id)`), for this device. Not found, another device's, destroyed, or a format other than `RGBA8Unorm`, `BGRA8Unorm`, `RGBA16Float`: draw nothing and log once for that id.
   - Otherwise draw it **the way the 2D renderer draws an image into a rectangle** (read `images.go` and reuse its path): the layer's transform, clip and opacity, and the filter quality. The texture is premultiplied RGBA. Row 0 is the top row.
   - `RGBA16Float` holds linear colors: the fragment shader must encode them to sRGB before output (premultiply **after** encoding). Add a flag to the image shader of `internal/gpu/gles/shaders/` and port the encoding function from the explicit renderer's WGSL (search `internal/gpu/explicit/shaders` for the linear-to-sRGB function used by the texture layer).
   - Never put a texture layer in the raster cache.
   - Damage: set the damage tracker's `TextureVersion` the way `internal/gpu/explicit/renderer.go` does, so a layer is redrawn when `MarkTextureFrameAvailable` was called.
7. **Two users of one context.** `gpu.View` submits before `Draw`. Step 67.4 made `Submit` clean up. Prove it with a test (below).
8. **`examples/gpu-triangle`**: change only texts. The comment at the top of `main.go` and the `Fallback` text say which renderers work: Vulkan, Direct3D 12, Metal, WebGPU and WebGL 2. Add a dev hook for tests: in a debug build, the value `GLUTTER_DEV_TRIANGLE=still` stops the rotation (look at how `examples/cad/main.go` reads `GLUTTER_DEV_CAD`).
9. **Tests in the browser for package `gpu` on WebGL.** `gpuwebtest` has a mode `gpuapi` (`internal/gpu/webgpu/gpuwebtest/gpuapi_js.go`) and the test `TestBrowserGPUPackage`. Give `glwebtest` the same mode over the WebGL device (through `internal/gpuhost`, as `gpuapi_js.go` does), skipping what needs a missing feature, and add `TestBrowserGPUPackageOnWebGL`.

**Pitfalls**
- The device is opened in the **first frame**, so `gpu.DeviceOf` fails with `GPUDeviceNotReady` before it. `gpu.View` already handles that (it waits for `OnDevice`).
- `"gles"` on Linux and Android must behave exactly as before. Check `GPUDeviceState()` is `HostUnavailable` there.
- A texture layer's GL texture belongs to the device, not to the 2D helper's pools. Do not put it into a pool and do not delete it.

**Tests**
- `gles`, over `fakeGL`: the GL calls of a texture layer for each of the three formats and each filter quality; an unknown id draws nothing and logs once.
- `gles`, over `fakeGL`: a frame with 2D content, then a device submission, then 2D content: the 2D calls after the submission are the same as without the submission (the state was reset).
- `engine`: the host's state for the names `gles`, `webgl`, `webgl` without the extension, `vulkan`, `soft`.
- `gpu`: the widget tests of `gpu.View` (`gpu/view_test.go`) run a second time with `gluttertest.Opts{GPU: true, GPUCompatibility: true}`. Make it a table over the two, not a copy of the file.

**Browser tests**
- `TestBrowserTextureLayerOnWebGL` (package `gles`): an 8-bit and a half-float texture, each with a red top half and a blue bottom half, under a rotated, clipped, half-transparent layer; the frame matches the software renderer's image of the same pixels within 2 levels. Model: `internal/gpu/vulkan/texture_display_test.go`.
- `TestBrowserGPUPackageOnWebGL` (task 9).
- `TestBrowserThe3DExamplesDrawOnWebGL` in `examples/web_browser_test.go`: build `gpu-triangle` with `GLUTTER_DEV_TRIANGLE=still` (a query parameter), take a shot in Chromium with WebGPU, in Chromium with `?GLUTTER_RENDERER=webgl`, and in Firefox. The two WebGL frames must not be the fallback (they have more than a handful of colors in the view's rectangle) and must match the WebGPU frame within a tolerance that you measure and write in the test.
- A lost and restored context in the engine (`glwebtest` mode `restore` is the model): the cube draws again, and the view's `OnInit` ran twice.

**Display tests:** `gpu.DeviceOf` still fails with `GPUUnavailable` on Linux `gles`, and a texture layer is still skipped there.

**Proof:** `67.6-gpu-triangle-webgl.png` (method D, Firefox, WebGL 2): the lit cube with smooth edges, and the slider. Compare it by eye with `30.6-gpu-triangle-web.png`.

**Manual checks** (`docs/MANUAL-CHECKS.md`, a section 67.6): the cube turns smoothly in Firefox on the owner's machine; resizing the browser window never shows a stretched or empty view.

---

### 67.7 The 3D view on WebGL: the CAD paths and `examples/cad`

**Goal:** every scene of `viewport3d` that uses no PBR material draws on the WebGL device like on the others; picking works; `examples/cad` runs on WebGL.

**What exists now**
- `viewport3d` draws through package `gpu`. Its shaders `mesh`, `line`, `point`, `grid`, `section`, `pick`, `select` and `tonemap` use no storage and no compute, and step 67.1 gave them GLSL.
- `internal/scenetest`: `Cases()` lists test scenes; `Render(dev, wait, case)` draws one and returns the image. The goldens are in `viewport3d/testdata/goldens` (35 files; the 11 named `pbr-…` are for steps 67.8 and 67.9).
- `gpuwebtest` has a mode `viewport3d` and the test `TestBrowserViewport3DScenes` (`internal/gpu/webgpu/browser_test.go`): the model for this step.
- The pick (`viewport3d/pick.go`) draws ids into an `R32Uint` target, copies it into a buffer with the usage `CopySrc | CopyDst`, and reads the buffer. That obeys rule 5.

**Read:** SPEC §27.8 (the "Decided" paragraphs about triangles, lines and points, edges, caps and picking), §27.13 ("`viewport3d` on a compatibility device", the six rules). Code: `viewport3d/draw.go`, `gpustate.go`, `pick.go`, `select.go`, `section.go`; `internal/scenetest`; `examples/cad/`.

**Port from:** none.

**Tasks**

1. **Find the rule breaks without a browser.** Run the tests of `viewport3d` on the compatibility recording device: in the test helper that makes the tester for these tests, add a second run with `GPUCompatibility: true` (a table over the two devices; do not copy test files). Skip, by name, the tests that need a PBR material; steps 67.8 and 67.9 remove those skips. Each failure is a rule of SPEC §27.13 that `viewport3d` breaks. Fix it **in `viewport3d`**, in a way that does not change the calls the full device records (rule 1 of this milestone). Likely places:
   - a texture view of one array layer or cube face in a bind group (rule 1);
   - a uniform buffer binding above 16,384 bytes;
   - a buffer with the index usage and another usage.
2. **Draw the scenes in the browsers.** Give `glwebtest` the mode `viewport3d` (copy `gpuwebtest`'s) and add `TestBrowserViewport3DScenesOnWebGL`: each non-PBR case of `scenetest.Cases()` is drawn on the WebGL device and compared with its golden within `gputest.Tolerance`.
3. **When a scene differs**, the cause is in the device (steps 67.3 to 67.5) or in a shader's GLSL — not in the golden. Find which draw is wrong by drawing the scene with fewer items. **Never update a golden in this step.**
4. **Picking**: a pick at a point, with a radius, and with a rectangle returns the same items on WebGL as the existing pick tests expect.
5. **Depth precision.** WebGL's depth is less precise far from the camera (SPEC §27.13). Add one scene to `internal/scenetest` (and its golden, made on Vulkan with lavapipe as the others, and looked at): two flat plates 1 mm apart, 10 m from the camera, with the camera's near plane where `examples/cad` puts it. On WebGL the nearer plate must hide the farther one with no speckles (z-fighting). **If it speckles, stop and ask** the owner about `EXT_clip_control`.
6. **`examples/cad`**: change the texts (the comment at the top of `main.go` and the `Fallback` text name WebGL 2 too). Its tests run on both recording devices.

**Tests:** the `viewport3d` and `examples/cad` tests on both recording devices (task 1).

**Browser tests:** `TestBrowserViewport3DScenesOnWebGL` (the non-PBR goldens, the pick, the depth scene), in Chromium and Firefox. `TestBrowserThe3DExamplesDrawOnWebGL` gains `cad` (with the dev value of `GLUTTER_DEV_CAD` that gives a still picture; read `examples/cad/main.go` for its values).

**Proof:** `67.7-cad-webgl.png` (method D, Firefox, WebGL 2): the sample model shaded with edges, a section plane with its cap, the grid and the view cube.

**Manual checks** (section 67.7): orbit, pan and zoom in Firefox on the owner's machine; a click selects the part under the pointer.

---

### 67.8 The 3D view on WebGL: the environment without compute

**Goal:** the environment that lights PBR materials is made with render passes on a device without compute. The devices with compute keep their compute passes, and their goldens do not change.

**What exists now**
- `viewport3d/ibl.go`, `buildEnvironment`: it makes cube textures (`spec`, `irr`, and `sky` for the default environment). For each mip level it runs a **compute** pass from `viewport3d/shaders/env.wgsl` (`cs_sky`, `cs_specular`, `cs_irradiance`) that writes a temporary **2D array texture of six layers** through a storage binding, and then copies the six layers into the level of the cube with `CopyTextureToTexture`.
- `env.wgsl`: a `Params` uniform, the source cube `src` with a sampler, and helper functions (`face_direction`, `sky`, `source`, `hammersley`). Each compute entry computes one color for the texel `(x, y)` of the face `z`.

**The idea:** keep everything, and only replace "a compute pass writes the six layers" by "six small render passes, one for each layer, each drawing one full-screen triangle whose fragment shader computes the same color". The temporary array textures, the copies into the cubes and the sampling of the source stay as they are.

**Read:** SPEC §28.5 ("Decided in step 31.9": the environment), §27.13. Code: `viewport3d/ibl.go` (all), `viewport3d/shaders/env.wgsl` (all), `viewport3d/pbrdraw.go` (`ensureEnvironment` and where it is called).

**Port from:** none.

**Tasks**

1. **Share the math.** Move everything of `env.wgsl` except the three `@compute` functions and the `dst` binding into a new include `viewport3d/shaders/env_common.wgsl.inc`. In `env.wgsl`, write `//#include "env_common.wgsl.inc"` in its place. Then split each compute function: the color computation becomes a plain function in the include (`sky_color(d)` exists as `sky`; add `specular_color(n: vec3<f32>) -> vec3<f32>` and `irradiance_color(n: vec3<f32>) -> vec3<f32>`), and the compute function only finds the direction, calls it and stores the result. Generate, and check that **the Vulkan goldens of the PBR scenes still pass** (`viewport3d` display tests). This refactoring must not change a pixel.
2. **`Params` gets the face.** `options.z` is free today: it becomes the face (0 to 5) for the render version. The compute version ignores it.
3. **New shader `viewport3d/shaders/env_render.wgsl`:**
   - it includes `env_common.wgsl.inc`;
   - `vs_main`: a full-screen triangle from **vertex data** (a buffer of three 2D positions: `(-1,-1)`, `(3,-1)`, `(-1,3)`); do not use `vertex_index` (SPEC §27.1);
   - `fs_sky`, `fs_specular`, `fs_irradiance`: take `@builtin(position) p`, compute `x = i32(p.x)`, `y = i32(p.y)`, the face from `params.options.z`, the direction with `face_direction(face, x, y, params.size.x)`, and return `vec4(color, 1.0)`.
   - Row 0 of the target is the top row on every device (SPEC §27.13), so `p.y` is the same `y` that the compute version's `id.y` was. The test of task 6 proves it.
4. **New file `viewport3d/ibl_render.go`** with `buildEnvironmentRender`, a copy of `buildEnvironment` with these differences:
   - the temporary array textures have the usage `RenderAttachment | CopySrc` instead of `StorageBinding | CopySrc`;
   - the uniform buffer has one `Params` record for each (level, face), six times as many as before, with the face in `options.z`;
   - instead of one compute pass per level: six render passes, each with the color attachment `temps[i]`'s view of **layer `face`** (a render attachment may be one layer: rule 1 is about views that shaders **read**), one pipeline per entry (`fs_sky`, `fs_specular`, `fs_irradiance`) with the target format `RGBA16Float`, the bind group with the record's dynamic offset, and `Draw(3, 1, 0, 0)`;
   - the copies into the cubes are unchanged.
5. **Choose the path** in `ensureEnvironment`: `if r.dev.Features().Compute { buildEnvironment } else { buildEnvironmentRender }`. Read `Features()` once when the renderer gets its device and keep it.
6. **Compare the two paths on one device.** Add an unexported test hook that forces the render path on a device that has compute. A display test on Vulkan with lavapipe draws `pbr-environment` and `pbr-spheres` both ways and compares the two images. They must be equal within a small tolerance; measure it, write it in the test, and write it in SPEC §27.13. A visible difference (a flipped or rotated face shows as a seam in the reflections) is a bug in task 3.
7. **CLAUDE.md** says: "A compute shader ... never reads a cube with the linear filter (SwiftShader on Android gets it wrong)". The render path reads the source cube with the **same sampler** as the compute path (`csamp` in `buildEnvironment`: nearest inside a level, linear between levels). Keep it.

**Pitfalls**
- The fragment shader loops over up to 128 samples per texel. That is fine: the passes run once, not every frame.
- Drawing into level `n` of a texture while reading the same texture is forbidden. The code never does it: it draws into the temporary arrays and reads the source cube.
- Do not change `buildEnvironment` beyond what task 1 needs.

**Tests**
- Unit, on the compatibility recording device: the passes that `buildEnvironmentRender` encodes (how many, their sizes, the face of each record), and that no compute call is made.
- Unit, on the full recording device: the recorded calls of the existing environment tests are unchanged.
- The tests of `viewport3d` that step 67.7 skipped for the environment are no longer skipped.

**Display tests:** task 6. **Browser tests:** `TestBrowserViewport3DScenesOnWebGL` gains `pbr-environment`, `pbr-spheres`, `pbr-samples`, `pbr-alpha`, `pbr-normal-maps` and `pbr-shadow` (the PBR goldens that need no skin and no morph target), compared with the goldens within the tolerance of task 6 or a wider one that you measure, write down and look at.

**Proof:** none (67.9 has the picture). **Manual checks:** none.

---

### 67.9 The 3D view on WebGL: skins and morph targets, and `examples/game3d`

**Goal:** skinned and morphed meshes draw on a device without storage buffers, from float textures. `examples/game3d` runs on WebGL.

**What exists now**
- `viewport3d/shaders/pbr.wgsl` and `shadow.wgsl` declare three storage buffers:
  ```wgsl
  var<storage, read> joint_matrices: array<mat4x4<f32>>;   // all the joints of the frame
  var<storage, read> morph_weights: array<f32>;            // all the morph weights of the frame
  var<storage, read> morph_deltas: array<vec4<f32>>;       // per mesh: for each vertex and target, two vec4
  ```
  and read them by index in the vertex function (search the two files for the three names).
- `viewport3d/pbrdraw.go`: `ensureStorage` makes and fills the buffers of the joints and the weights each frame; the mesh upload makes `g.deltas`; `pbrGroup` and `morphGroup` put them into bind groups; the pipelines are made from the modules `shaders.Pbr` and `shaders.Shadow`.
- Because of the storage buffers, step 67.1 gave the vertex entries of `pbr` and `shadow` no GLSL.

**The idea:** on a device without storage buffers, the same numbers live in `RGBA32Float` 2D textures, and the shader reads them with `textureLoad`. An array index `i` becomes the texel `(i % W, i / W)` with `W = 1024`.
- `joint_matrices[j]`: four texels, the four columns of the matrix: indices `4j`, `4j+1`, `4j+2`, `4j+3`.
- `morph_weights[k]`: one texel, the weight in `.x`.
- `morph_deltas[i]`: one texel.

**Read:** SPEC §28.5 ("Decided in step 31.9": skinning and morph targets, the shadow), §27.13. Code: `viewport3d/pbrdraw.go`, `shadow.go`, `skin.go`, `shaders/pbr.wgsl`, `shaders/shadow.wgsl`; `examples/game3d/`.

**Port from:** none.

**Tasks**

1. **Put the reads behind functions.** In `pbr.wgsl` and `shadow.wgsl`, replace every direct read by a function call: `joint_matrix(i: u32) -> mat4x4<f32>`, `morph_weight(i: u32) -> f32`, `morph_delta(i: u32) -> vec4<f32>`. Put the three storage declarations and the three functions into an include, `viewport3d/shaders/skin_storage.wgsl.inc`. The declarations need their group and binding numbers, which differ between `pbr` and `shadow`: keep the **declarations** in each shader file and only the **functions** in the include, if that is simpler. Generate, and check that the Vulkan goldens and the recorded calls still pass unchanged.
2. **The texture version.** `viewport3d/shaders/skin_texture.wgsl.inc` has the same three functions over three `texture_2d<f32>` globals, read with `textureLoad(tex, vec2<i32>(i32(i % 1024u), i32(i / 1024u)), 0)`.
3. **Two new modules:** `pbr_tex.wgsl` and `shadow_tex.wgsl`. Each is the body of the original with the texture declarations (same group and binding numbers as the storage buffers they replace) and the texture include. To avoid two copies of the body, move the body of `pbr.wgsl` into `pbr_body.wgsl.inc` and of `shadow.wgsl` into `shadow_body.wgsl.inc`, and let the four top files be only: declarations, one skin include, the body include. Generate. `shaders.PbrTex` and `shaders.ShadowTex` must have GLSL on every entry (`GLSLUnsupported` empty); `shaders.Pbr` and `shaders.Shadow` must generate **byte-identical** SPIR-V, HLSL and MSL to before task 3 (compare with `git diff`; if the includes changed the text, restructure until they do not, or accept a changed text only when every backend's golden and parity test still passes and say so in `docs/IMPLEMENTED.md`).
4. **The data on the Go side** (`pbrdraw.go`), when `!Features.StorageBuffers`:
   - joints and weights: instead of two storage buffers, two `RGBA32Float` textures of width 1024 and a height that grows by doubling, as the buffers grow today (`ensureStorage`'s `need`). Fill them each frame with `Queue.WriteTexture`, only the rows that hold data. Reuse the Go slices that exist (`p.jf`, `p.wf`); the weights need one texel (4 floats) for each weight, so keep a second slice for them, allocated once and reused: **a steady frame must not allocate** (the allocation tests check it).
   - morph deltas of a mesh: one `RGBA32Float` texture of width 1024, written once at upload. The zero deltas (`p.zero`) become a 1 by 1 texture.
   - `pbrGroup` and `morphGroup`: `TextureView` entries instead of `Buffer` entries.
   - the pipelines: `shaders.PbrTex` and `shaders.ShadowTex` instead of `shaders.Pbr` and `shaders.Shadow`.
   - Keep the two paths apart with small functions, not with `if` in every line. The path for devices with storage buffers must make exactly the calls it made before.
5. **The HDR target** (`viewport3d/tonemap.go`, `ensureHDR`): it asks for an `RGBA16Float` texture with the view's sample count. When that fails with `GPUInvalidDescriptor` for the sample count (step 67.3: the format has no 4 samples), make it with one sample and log once at Info.
6. **`examples/game3d`**: the texts (the comment at the top of `main.go` and the `Fallback` text name WebGL 2 too). Its tests run on both recording devices.
7. Remove the remaining skips that step 67.7 added.

**Pitfalls**
- A `texture_2d<f32>` read with `textureLoad` needs no sampler, and `RGBA32Float` needs no filtering extension for it. The device binds its default nearest sampler (step 67.4 task 7).
- The vertex shader reads textures: WebGL 2 promises 16 texture units for vertex shaders; `pbr_tex` uses 3 there.
- 1024 texels wide and `RGBA32Float`: a row is 16,384 bytes. Write whole rows.

**Tests**
- Unit: the texel of an index (0, 1023, 1024, 4095); the bytes written into the joint texture equal the bytes written into the joint buffer for the same skin (the chain of two bones of the existing test).
- The PBR tests of `viewport3d` and the tests of `examples/game3d` on both recording devices; the recorded calls on the full device are unchanged.
- Allocation tests (`viewport3d/alloc_test.go`): a steady PBR frame with a skin, morph weights and a shadow allocates nothing on the compatibility device.
- A memory test: 1,000 frames of the game's level on the compatibility device: a flat heap and no live resources (see the existing test of the level for the full device).

**Display tests:** on Vulkan with lavapipe, with a test hook that forces the texture path: `pbr-skin-a`, `pbr-skin-b`, `pbr-morph`, `pbr-sample-skin-a`, `pbr-sample-skin-b` drawn both ways are equal within a tolerance you measure and write down.

**Browser tests:** `TestBrowserViewport3DScenesOnWebGL` gains those five goldens. `TestBrowserThe3DExamplesDrawOnWebGL` gains `game3d` (with the dev value of `GLUTTER_DEV_GAME` that gives a still picture; read `examples/game3d/main.go`).

**Proof:** `67.9-game3d-webgl.png` (method D, Firefox, WebGL 2): the level with the character, its shadow and the coins, lit by the environment.

**Manual checks** (section 67.9): one round of the game in Firefox on the owner's machine, with a pad and with the keys.

---

### 67.10 `auto` does not keep a software WebGPU adapter

**Goal:** when the browser's WebGPU adapter draws on the CPU, `auto` goes on to WebGL 2 instead of keeping it. WebGPU asked for by name still uses it, with a warning in the log.

**Why:** the owner's report of 2026-12-01: "I enabled the webgpu on chrome and run CAD example and it was really slow". It was looked into the same day, on the Linux machine, with Chromium 158:
- Chrome on Linux has WebGPU off. With only its switch on (`chrome://flags/#enable-unsafe-webgpu`, the flag `--enable-unsafe-webgpu`) the adapter it gives is **SwiftShader, a software adapter**: `vendor "google"`, `architecture "swiftshader"`, `info.isFallbackAdapter true`. The GPU's adapter needs Vulkan turned on too (`chrome://flags/#enable-vulkan`, or `--enable-features=Vulkan --use-angle=vulkan`).
- Measured with `glutter-web perf` in headless Chromium (1536×864 at a ratio of 1.25):

  | | WebGPU on the AMD GPU | WebGPU on SwiftShader |
  |---|---|---|
  | `examples/cad`, idle | 3% CPU | **930% CPU** |
  | `examples/gpu-triangle` | 120 frames a second | **2 frames in 6 seconds**, 1,238% CPU |

- Glutter keeps that adapter for two reasons. (1) `auto` has no rule against a software WebGPU adapter, unlike Linux, where Vulkan refuses a CPU device and `gles` refuses a software rasterizer (SPEC §9.6). (2) The page asks `adapter.isFallbackAdapter`, which Chromium removed: the flag is now `adapter.info.isFallbackAdapter`. So the engine does not even notice, and its log line "the WebGPU adapter is a fallback adapter (software)" is never written.

This step comes after 67.9 so that the page that `auto` falls back to (WebGL 2) shows the 3D examples.

**What exists now**
- `internal/gpu/webgpu/script_js.go`: the script that awaits `requestAdapter()` and `requestDevice()`. Its last line returns `fallback: !!adapter.isFallbackAdapter`.
- `internal/gpu/webgpu/provider_js.go`: reads `fallback` into the provider (`fallback bool`). `device_js.go`: logs it at Info and goes on.
- `internal/gpu/webgpu`: `Acquire(ctx, Options)` fails with `WebGPUUnavailable`, `WebGPUDeviceFailed` or `ShaderModuleInvalid`.
- `internal/engine/backends_js.go`: `connectDisplay` calls `webgpu.Acquire` when the renderer is `auto` or `webgpu`. When it fails, it keeps the error in `cfg.webgpuOpen`; the WebGPU renderer then returns that error from its first frame, and the chooser of `auto` goes on to `webgl`. **This is the path to reuse**: a software adapter under `auto` becomes one more reason why WebGPU's first frame fails.
- `internal/webtest/browser.go`: the flags of the test Chromium, and `GLUTTER_WEBTEST_FLAGS` (`ExtraFlagsEnv`) for more. `--use-webgpu-adapter=swiftshader` makes Chromium give the software adapter while everything else stays on the GPU.
- `internal/gpu/webgpu/gpuwebtest` has the modes `choose` and `switch`, and the tests `TestBrowserRendererChoice` and `TestBrowserLastResortSwitchesToWebGL` (`internal/gpu/webgpu/browser_test.go`): the models for the test of this step.

**Read:** SPEC §9.5 (startup, the browser flags), §9.6 (`auto` on the web, and "Decided in step 32.3": the same rule on Linux), §17 (a fixed issue is tested on every platform), §23.3. Code: the files above.

**Port from:** none.

**Tasks**

1. **Read the flag where the browser has it.** In `script_js.go`: `fallback: !!((adapter.info && adapter.info.isFallbackAdapter) || adapter.isFallbackAdapter)`. Keep the old property for browsers that still have it.
2. **Also know a software adapter by its name**, for a browser that sets neither property: the adapter's description (already built in the script from `vendor`, `architecture`, `device`, `description`) contains, in lower case, `swiftshader`, `llvmpipe`, `lavapipe` or `softpipe`. Put the test in a plain Go function `softwareAdapter(description string, fallback bool) bool` in a file with no build tag, so it is unit tested on any machine. Look at how `internal/gpu/gles` decides `SoftwareRenderer` (`software.go`) and use the same list of names if it has one.
3. **`webgpu.Options` gets `AllowSoftware bool`.** When it is false and the adapter is software, `Acquire` destroys the device and fails with a new error, `WebGPUSoftwareAdapter` (`webgpu.TagSoftwareAdapter`, exported with a doc comment; metadata `adapter`). The error is made in `Acquire` itself (or in the function of it that reads the script's answer), not in a helper.
4. **The engine** (`connectDisplay`): `AllowSoftware` is true only when WebGPU was asked for by name (`want == "webgpu"`), false for `auto`. Nothing else changes: the failed `Acquire` already sends `auto` on to `webgl`.
5. **Logs.**
   - Under `auto`: one Info line, where the chooser logs why a candidate failed: the adapter's name, and that the page goes on to WebGL 2.
   - By name: one **Warn** line, replacing today's Info line in `device_js.go`: "the WebGPU adapter draws on the CPU (software): expect it to be slow", with the adapter.
6. **`webgpuLastResort`** (`internal/engine/webgpu_renderer.go`) is about errors **after** a first frame. Do not add the new tag there: the failure happens before the first frame, where `auto` already moves on. Check it with the test of task 8.
7. **The reproduction** (the owner's rule of 2026-11-15; SPEC §17). The issue exists only where there is a WebGPU adapter: the web. Linux, Windows, Android, macOS and iOS are left out, and the step's entry in `docs/IMPLEMENTED.md` says why (on Linux the same case is already refused: `vulkan` with `Options.AllowCPU`, step 32.3). Add `internal/issues/softwareadapter.go` (`software-adapter`) in the shape of the other files of that package: the report is the renderer that the page ended with, the adapter's description, whether it was software, and whether WebGPU was asked for by name; `Problems` wants: under `auto`, a software adapter never ends with the renderer `webgpu`. One pattern selects it: `-run AutoDoesNotKeepASoftwareWebGPUAdapter`.
8. **Browser test** `TestBrowserAutoDoesNotKeepASoftwareWebGPUAdapter` in `internal/gpu/webgpu/browser_test.go`, Chromium only (Firefox has no WebGPU; say so in a comment). It runs the page app's mode `issue` (see how `TestBrowserDrawsAFrameThatFillsTheAtlas` runs an issue) three times:
   - with `GLUTTER_WEBTEST_FLAGS=--use-webgpu-adapter=swiftshader` and `auto`: the page ends with `webgl`, and the log has the Info line;
   - with the same flag and `?GLUTTER_RENDERER=webgpu`: the page ends with `webgpu`, and the log has the Warn line;
   - without the flag and `auto`: the page ends with `webgpu` (the GPU's adapter), as before.

   Set the environment variable for the test's own browser only (`t.Setenv`).
9. **Documents:** SPEC §9.6 (the bullet "`auto` on the web" and a "Decided in step 67.10" paragraph with the measurements above), §9.5 (the fallback flag), §17 (the issue and its runner); `README.md` (the web section: how to turn on WebGPU with the GPU in Chrome on Linux, both switches); `docs/GUIDE.md` (the web's renderers).

**Pitfalls**
- `Acquire` is the one place where the UI goroutine waits for promises (SPEC §23.3). Do not add a second wait.
- The canvas: a canvas keeps the first kind of context it was asked for. The failure must come **before** the WebGPU renderer configures the canvas, which is the case when `Acquire` fails. If you find the canvas already configured, the chooser's "new canvas before each try" handles it; do not write your own.
- Do not reject WebGL 2 for being software here. On the web a software WebGL is still chosen on purpose (`webContextAttributes` in `internal/gpu/gles/webgl.go` says why).

**Tests**
- `softwareAdapter`: a table (the four names in any case, a GPU's name, the flag alone, an empty description).
- The route test of `WebGPUSoftwareAdapter`.
- `engine`: `AllowSoftware` for `auto`, `webgpu`, `webgl`, and an empty renderer (a table).
- `issues`: the report's problems, its lines read back, a line that does not read (route), as the other issues have.

**Browser tests:** task 8. Also run `TestBrowserRendererChoice` and `TestBrowserLastResortSwitchesToWebGL`: they must pass unchanged.

**Proof:** none.

**Manual checks** (`docs/MANUAL-CHECKS.md`, a section 67.10): on the owner's machine, in Chrome with only "Unsafe WebGPU" switched on, `examples/cad` runs smoothly (on WebGL 2), and the page's console says why WebGPU was not used; with Vulkan switched on too, the console names the AMD adapter.

---

### 67.11 Speed, memory and the documents

**Goal:** the targets of SPEC §27.13 are measured, and met or reported to the owner. The documents say that 3D runs on WebGL 2 and what is missing there.

**Read:** SPEC §27.10, §28.6, §27.13 ("Performance and memory"), §15. Code: how `docs/IMPLEMENTED.md` says steps 30.13 and 31.11 measured the web (search it for "web" and "Chromium" in those entries); `cmd/glutter-web`.

**Port from:** none.

**Tasks**

1. **Measure**, one measurement at a time, on the owner's machine, in Chromium with `?GLUTTER_RENDERER=webgl` and again with WebGPU:
   - `examples/cad` with its sample model;
   - the level of `examples/game3d`;
   - the 1,000,000 triangle scene of SPEC §27.10.

   Record frames per second and CPU milliseconds per frame in SPEC §27.10, WebGL beside WebGPU. If steps 30.13 and 31.11 had no measurement for the web, write one: a test page that draws 300 frames and reports the times.
2. **If a target is missed** (60 frames per second for the first two), look at the GL calls of one frame first, with the device's own counters (add counters of GL calls per frame to the device's state cache, readable by tests): state set again though it did not change, VAOs set up again, textures and samplers bound again. Fix what you find. If the target is still missed, report the numbers and the cause to the owner and ask.
3. **Memory.** The leak tests of the earlier steps cover the fake. Add a soak in a real browser, behind an environment variable as the other soaks are (see `GLUTTER_AUDIO_SOAK` for the pattern): 10 minutes of `game3d` in Chromium on WebGL, with the page's memory read at the start and at the end. Run it once and record the numbers.
4. **Documents:**
   - `docs/GUIDE.md`: in the sections on `gpu`, `gpu.View`, shaders and `viewport3d`: what a compatibility device is; how to read `Features`; the six rules; how to write a shader that works on both (no storage, one sampler per texture); how to test both with `gluttertest.Opts.GPUCompatibility`. Fix the sentences that say WebGL shows the fallback.
   - `README.md`: the paragraph on the web's renderers and the browsers tried.
   - `docs/MANUAL-CHECKS.md`: a section 67.11 with the three examples in Firefox and Safari on real machines and in a phone's browser without WebGPU.
   - CLAUDE.md: the lines of "Layout" for `gpu/` and `viewport3d/` (WebGL 2, the two paths).

**Tests:** the benchmarks and the soak. **Proof:** none.

**Done when:** the default "Done when", and the targets are met or the owner approved the exceptions.

---

### 67.12 Release 1.18

**Goal:** 1.18 is released with steps 67.1 to 67.11 and 67.13.

**Tasks**
1. SPEC: the version paragraph of §1 gets a 1.18 sentence; the "Scope of 1.18" paragraph says "built" instead of "planned on 2026-12-01, not built yet"; §27.13's first paragraph no longer says that nothing of it exists.
2. `README.md`: "What is new in 1.18".
3. Run the standard checks of rule 8, `apicheck` and `uintptrcheck`, and the suites of every environment: display (Wayland and X11), browser, emulator, and Wine with the `d3d12` suite alone. A failure is fixed, or reported with its cause if it is the machine's.
4. Merge, tag `step-67.12` and `v1.18.0`, and publish: `git push --follow-tags origin main`. Check with `git ls-remote --tags origin`.

**Tests:** none of its own. **Proof:** none. **Manual checks:** none.

## M68: Fixes found by an app: the overlays of a 3D view (1.18.1)

This milestone is for the Linux machine. On 2026-12-04 the owner passed on an issue of an app on 1.18.0: "viewport3d.View stops drawing when Children goes from none to one (or back)". It is true, and so are the two things that the report had only read in the code: `Axes` and `ViewCube` do the same, and `gpu`'s view takes a shared controller away from the view that replaced it. A change of `NoNavigation` does the same too. macOS and iOS are step 69.1, the Mac's.

### 68.1 A 3D view keeps drawing when its overlays come and go

**Goal:** a `viewport3d.View` goes on drawing and picking, and a drag of its camera goes on, when its first overlay comes, its last one goes, or its navigation is switched; a `gpu.ViewController` keeps the view that has it.
**Why:** the app's issue: the picture froze with nothing in the log when the first label was put on a part.
**Read:** SPEC §17 (reported issues on every platform), §27.5, §27.8 ("Overlays"); `viewport3d/view.go`, `gpu/view.go`.
**Tasks:** (done in the step) global keys of the view's state on the `gpu.View` and on the navigation (`viewKey`, `navKey`), so that they move in the tree with their states; `gpu`'s `detachController`, which lets a controller go only while it is still the view's. The reproduction `internal/issues/viewchildren.go` (`view-children`), run by `internal/issues/viewrun` in `examples/dev/viewchildren` and in the page apps `gpuwebtest` and `glwebtest`. One pattern selects the issue on every platform: `-run AViewKeepsDrawingWhenItsOverlaysComeAndGo`.
**Tests:** `viewport3d`: `TestAViewKeepsDrawingWhenItsOverlaysComeAndGo`, `TestADragGoesOnWhenTheFirstChildComes`. `gpu`: `TestAControllerKeepsTheViewThatMovedInTheTree`, `TestTwoViewsExchangeTheirControllers`. `issues`: `TestViewChildrenProblems`, `TestViewChildrenReportIsReadBackFromItsLines`, `TestParseViewChildrenRejectsALineThatDoesNotRead` (route). `viewrun`: `TestAViewKeepsDrawingWhenItsOverlaysComeAndGo`. **Display tests:** `examples.TestDisplayAViewKeepsDrawingWhenItsOverlaysComeAndGo` (Wayland and X11, Vulkan). **Wine tests:** `examples.TestWineAViewKeepsDrawingWhenItsOverlaysComeAndGo`. **Emulator tests:** `androidtest.TestAndroidAViewKeepsDrawingWhenItsOverlaysComeAndGo`. **Browser tests:** `webgpu.TestBrowserAViewKeepsDrawingWhenItsOverlaysComeAndGo` and `gles.TestBrowserAViewKeepsDrawingWhenItsOverlaysComeAndGo`.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 68.1.
**Done when:** the default "Done when". Release **1.18.1** (`v1.18.1` on the commit of `step-68.1`), and M68 is published.

## M69: The issue of M68 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (SPEC §17). M68 is published first, so the Mac has the fix and the reproduction.

### 69.1 A 3D view keeps drawing when its overlays come and go, on macOS and in the Simulator

**Goal:** the reproduction of step 68.1 (`internal/issues`, `view-children`, run by `internal/issues/viewrun`) passes with Metal in a macOS app and in an app in the iOS Simulator: the pick after each of its steps is `hit`.
**Why:** the fix is plain Go that every platform runs, and it ran on Vulkan, Direct3D 12 (Wine), WebGPU and WebGL 2. That the view draws and answers its picks with Metal after each change, only a Mac shows.
**Read:** step 68.1 and its entry in `docs/IMPLEMENTED.md`; `internal/issues/viewchildren.go`, `internal/issues/viewrun/viewrun.go`, `examples/dev/viewchildren/main.go` (it names the platform `macos` or `ios`, and prints the report and `issues.DoneLine`); the runners `examples/viewchildren_display_test.go` and `internal/androidtest/viewchildren_device_test.go`; the Mac's runners of step 61.1, which do the same job for another issue: `examples/trayavailable_macos_test.go`, `internal/iostest/trayavailable_test.go`.
**Tasks:**
1. macOS: `TestMacOSAViewKeepsDrawingWhenItsOverlaysComeAndGo` beside `examples/trayavailable_macos_test.go` (its tag): build `examples/dev/viewchildren` as that test builds its app, run it with `GLUTTER_RENDERER=metal`, wait for `issues.DoneLine`, read the report with `issues.ParseViewChildren`, want the platform `macos`, and make each of its `Problems` a test error.
2. iOS: `iostest.TestIOSAViewKeepsDrawingWhenItsOverlaysComeAndGo` (`glutter_ios`): the same app in the Simulator, run as `internal/iostest/trayavailable_test.go` runs its app; the platform is `ios`.
3. Run the two with `-run AViewKeepsDrawingWhenItsOverlaysComeAndGo -v -count=1` (the Simulator one with `-p 1 -tags 'glutter_ios debug_mode'` in `./internal/iostest`), and the tests of `./gpu`, `./viewport3d` and `./internal/issues/...` in both modes, with the Metal display tests of `./viewport3d`. Fix the test if the test is wrong; if the view does not draw after a step, it is the issue there: fix it in the library, with a version.
4. Record the answers of the Mac in section 68.1 of `docs/MANUAL-CHECKS.md`; SPEC §17 names the issue's macOS and iOS runners.
**Tests:** **macOS:** `TestMacOSAViewKeepsDrawingWhenItsOverlaysComeAndGo`. **Simulator tests:** `iostest.TestIOSAViewKeepsDrawingWhenItsOverlaysComeAndGo`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and the tests pass there. No version unless the library changes.

## M70: 3D scenes of many items (1.18.2)

This milestone is for the Linux machine. On 2026-12-05 the owner asked for a benchmark of three.js beside Glutter on WebGL and WebGPU, and then: "Can you make glutter as fast as threejs?" (M69, before it, is the Mac's and does not wait for it.)

### 70.1 A scene of many items stays on the GPU

**Goal:** the scenes of the benchmark (a million triangles, 10,000 items of one mesh, 10,000 of their own meshes, 10,000 that move) draw as fast as with three.js, or the difference is measured and written down.
**Why:** Glutter drew 10,000 separate meshes at 10 frames a second on WebGL 2, where three.js drew 32 with a `Mesh` each and 376 with `BatchedMesh`.
**Read:** SPEC §27.8, §27.10, §27.13; `viewport3d/draw.go`, `viewport3d/scene.go`, `internal/gpu/gles/gpubuffer.go`.
**Tasks:** (done in the step) `gles`: vertex and index buffers with the hint `STATIC_DRAW`; `explicit.Features.OrderedWrites`, with which `gpu` writes a busy buffer in place; `viewport3d/retained.go` and the entry points `vs_merged_p` and `vs_merged_pn` of `mesh.wgsl`; the boxes of moved items are made when they are asked for, and a view tells its camera the bounds once a frame.
**Tests:** `viewport3d`: `retained_test.go`, the scene `retained` of `internal/scenetest` with its golden (every platform draws it). `gpu`: the write on a device that orders its writes. `vecmath`: `TestABoxUnderATransformIsTheBoxOfItsCorners`. **Display tests:** `TestTheRetainedItemsAreTheItemsDrawnOneByOne`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when". Release **1.18.2** (`v1.18.2` on the commit of `step-70.1`), and M70 is published.

## M71: Many moving objects, and retained edges, PBR items and shadows (1.19)

This milestone is for the Linux machine. On 2026-12-05, after the numbers of M70, the owner asked: "Develop any new feature that will improve performance!!!"

### 71.1 `viewport3d.Instances`, and the rest of a still scene on the GPU

**Goal:** 10,000 objects that move at every frame draw as fast as with the `InstancedMesh` of three.js, and what M70 does for the faces of a still scene also holds for its edges, its PBR items and its shadows.
**Why:** after M70 the one scene of the benchmark in which three.js was still ahead by much was the one whose objects move: an `Item` keeps a transform, a box and listeners for picking and selection, which particles do not need.
**Read:** SPEC §27.8 ("Retained items", "Instances"); `viewport3d/retained.go`.
**Tasks:** (done in the step) `viewport3d/instances.go`; `shaders/edges.wgsl` and the merged edges; the retained PBR items and shadow casters.
**Tests:** `viewport3d`: `instances_test.go`, `retained_test.go`, the steady frames of `alloc_test.go`; the scenes `instances-api`, `retained-edges` and `retained-pbr` of `internal/scenetest` with their goldens (every platform draws them).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 71.2 Faster 2D frames: what changed, shared glyphs, joined draw calls

**Goal:** the 2D interfaces of the benchmark of egui, iced, gpui and GTK (`docs/BENCHMARKS.md`) are drawn as fast as by those, or the difference is measured and written down.
**Why:** the owner asked for that benchmark, and for what is slower to be fixed where it is known how. Glutter drew 2,000 texts again when one bar moved (14 ms of CPU a frame), and a list drew two draw calls for each row.
**Read:** SPEC §9.1 ("Damage"), §9.4; `internal/gpu/explicit`, `internal/text/layout/paint.go`.
**Tasks:** (done in the step) the explicit renderer draws only the box of what changed into the kept frame; the shared glyphs of the text engine and their atlas tiles; draws join earlier calls; fewer allocations for a text, and no segmenter for plain text.
**Tests:** display: `TestVulkanPartialFramesAreWholeFrames` (120 frames of random drawings, partial and reordered, against whole frames in order). `internal/gpu`: `TestMaskCacheGlyphsAreTheTilesOfTheirPath`. `internal/text/layout`: `TestThePlainLineSegmentsAreTheGeneralOnes`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when". Release **1.19** (`v1.19.0` on the commit of `step-71.2`), and M71 is published.

### 71.3 Glutter beside Flutter

**Goal:** `docs/BENCHMARKS.md` has the 2D scenes of 71.2 drawn by Flutter too, with the same app in Dart.
**Why:** after 1.19 the owner asked: "Benchmark glutter against flutter". Glutter reproduces Flutter's API, so Flutter is the toolkit that readers compare it with first.
**Read:** `docs/BENCHMARKS.md`.
**Tasks:** (done in the step) the app of the comparison in Dart, built with the stable Flutter of the day for Linux as a release build, run with the others in the same session; a variant of the static scene with the bar in a `RepaintBoundary`, in both apps; where Flutter's CPU time goes, by thread.
**Tests:** none: documents only, no code changes.
**Proof:** none. **Manual checks:** none.
**Done when:** the document is published with M71. No new version: nothing of the library changed.

## M72: Frames of text that cost less (1.20)

This milestone is for the Linux machine. On 2026-12-05, after the benchmarks of M71 (`docs/BENCHMARKS.md`), the owner asked whether Glutter needs any optimization, and then: "Create steps for all the fixes you mention". The fixes are the 2D ones: many texts that change at once (the one that matters: 18 ms of CPU a frame, over the 16.7 ms of 60 frames a second), the scrolling list, a small change in a big window, and the memory of an app; and what the benchmarks did not cover (the slowest frames, the other platforms, the laptop out of its low-power mode). 3D is not in it: three.js is ahead with 10,000 moving objects, but Glutter draws those scenes at more than 1,000 frames a second.

Where the CPU time of a frame goes in 1.19, from CPU profiles of the benchmark app at 60 frames a second (the laptop in its low-power mode, 2026-12-05):

| Scene | A frame | Build | Layout | Paint | Renderer | Garbage collector |
|---|---|---|---|---|---|---|
| 480 texts that all change | 18.4 ms | 2.0 | 6.7 (`BuildParagraph` 4.4, of which the shaper 2.3) | | 3.9 (flatten 2.0, damage 1.2, all of it `opsig.Paragraph`) | 4.6 |
| A list that scrolls | 1.9 ms | | 0.1 | | 1.2 (flatten 0.6, the frame builder 0.4) | 0.1 |
| 2,000 texts and one bar that moves | 3.5 ms | | | 1.2 (the whole picture is recorded again) | 1.5 (damage 0.6, flatten 0.6) | 0.6 |

The sources of the benchmark apps, the scripts, the results and these profiles are in `.bench/` of the Linux machine's checkout (git-ignored; saved there from a temporary folder before a restart). Step 72.1 moves them into the repository. The Flutter SDK and the caches of cargo were not kept: they are fetched again (`.bench/scripts/fenv.sh`, `.bench/ui/fetch.sh`).

### 72.1 The benchmark in the repository, and the slowest frames

**Goal:** anyone can run the comparisons of `docs/BENCHMARKS.md` again from the repository, and the meter also says how long the slowest frames took.
**Why:** the apps were in a temporary folder, so the numbers could not be checked by a reader, and the steps of this milestone need them before and after each change. The benchmark has only averages: a pause of the garbage collector that makes one frame in a hundred late does not show in them.
**Read:** `docs/BENCHMARKS.md`; `.bench/` (above); SPEC §15.
**Tasks:**
1. Move the apps into `benchmarks/` at the root: `benchmarks/ui/glutter` (Go, public packages only), `benchmarks/ui/{flutter,egui,iced,gpui,gtk}` (their sources, lock files and the one changed line of Flutter's runner; no build output: add `target/`, `build/` and the like to `.gitignore`), `benchmarks/threejs` (the page, the Glutter app and the driver), and the scripts with the paths of the repository instead of the temporary folder. `benchmarks/README.md` says what each needs (the Flutter SDK, cargo, the GTK 4 library), how to fetch it into a folder outside the repository, and how to run one scene or all. Nothing of the other toolkits becomes a dependency of the module: `go build ./...` builds only the Glutter app.
2. The meter of the Glutter app reports, beside the average CPU time, the frame times: the median, the 99th percentile and the longest, from the time between the frames that were presented. The other apps get the same where their toolkit gives the time of a frame (at least Flutter, egui and GTK).
3. The Glutter app takes its scene from an argument, an environment variable or the query of the page's address, and builds for every platform (step 72.7 runs it on the web, under Wine and on Android).
4. Run everything once from the repository and compare with `docs/BENCHMARKS.md`: the same numbers within the noise. Add the frame times of 1.19 to the document.
5. Remove `.bench/` from the machine and its line from `.gitignore`.
**Tests:** `benchmarks/ui/glutter`: a `gluttertest` test that pumps each scene for some frames (so that the app keeps building and running when the library changes). The meter's percentiles: a table of frame times.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when", and the three comparisons ran from the repository.

### 72.2 A cache of shaped words

**Goal:** a text that changes is shaped only where its words are new: the shaper's share of the scene of 480 changing texts (2.3 ms of 18.4) falls to a tenth.
**Why:** the cache of shaped runs (SPEC §10, "Shaped run cache", `internal/text/layout/shapecache.go`) has the whole run as its key, so a table of numbers that change misses at every frame, though its words ("r12", "c5", a number) come again and again. In 71.2 a cache of words was not made, because it is wrong for a font whose rules reach across a space (Inter's contextual alternates). Firefox's word cache solves that: it asks each font once whether a rule can involve the space glyph, and shapes whole runs for such a font.
**Read:** SPEC §10; `internal/text/layout/{shapecache,shape,analysis,engine}.go`; in go-text `font/opentype/tables` (GSUB and GPOS lookups, coverage, class definitions, contexts) and `harfbuzz` (which features are on by default); Firefox's `gfxFont::ShapeTextWithoutWordCache` and `gfxFontEntry::HasSpaceFeatures` for the idea only (MPL: port nothing; describe the rule in your own code).
**Tasks:**
1. For a face, once: does any GSUB or GPOS lookup that a default feature (or a feature that the style turns on) reaches have the space glyph in a coverage, a class, a context, a backtrack or a lookahead, or does its `kern` table have a pair with it? If yes, or if it cannot be told (an `morx` table, a lookup type the check does not read), the face has "space rules" and is shaped a run at a time, as today.
2. For a face without space rules, a run of one script, direction, language, size and feature set is cut at its spaces, each word (and each run of spaces) is looked up in the cache and shaped when it is new, and the glyphs are joined with their clusters moved. The key has everything that the key of a run has. Letter spacing and word spacing are applied after, as today. A run with anything but simple left-to-right text without marks that reach across a space is shaped whole (start narrow: Latin, Greek, Cyrillic, digits and punctuation; say in the spec what is left out).
3. The limits of the cache (runs and bytes) count words too; a word longer than 32 runes is not cached alone.
4. SPEC §10 ("Shaped word cache") and `docs/PERFORMANCE.md`.
**Tests:** `TestShapedWordsAreTheShapedRuns`: for the bundled Roboto, the system fonts that the tests of the package already use, and the test fonts of `internal/text/fonttest`, a table of texts and 2,000 random texts of words and spaces (also double spaces, a space at each end, tabs, digits beside letters, letter spacing, word spacing, features on and off) laid out with the word cache and with it off give the same glyphs, advances, offsets and clusters. `TestAFaceWithSpaceRulesIsShapedByRun`: a test font with a rule on the space glyph (made with `fonttest`: the bundled Roboto has none to rely on, and Inter, the font that showed the problem, is not bundled) is found, a font without one is not, and a font with a table the check cannot read counts as having rules. `TestAChangingTableHitsTheWordCache`: the 480 texts of the benchmark over 100 frames shape fewer than 1 word in 10. A benchmark: `BenchmarkTextGrid` of `internal/gpu/explicit` before and after.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when"; the scene of 480 texts measured before and after with `benchmarks/ui`, and the number in `docs/BENCHMARKS.md`.

### 72.3 Fewer allocations for a text that changes

**Goal:** the garbage collector's share of the scene of 480 changing texts (4.6 ms of 18.4) is halved, without a setting of the collector.
**Why:** a quarter of the CPU time of that scene is the collector marking what a frame allocated: each `Text` that changes makes a new element's widgets, a `TextPainter`'s paragraph, its analysis, lines, glyphs and the picture's operations. `GOGC=200` took only 15% off, and it is the app's choice, not the library's.
**Read:** SPEC §10, §15 ("Memory over time"); `internal/text/layout/{engine,analysis,lines,paragraph,paint}.go`, `painting/text_painter.go`, `rendering` (`RenderParagraph`), `widgets/text.go`; the notes on allocations of 71.2 in `docs/PERFORMANCE.md`.
**Tasks:**
1. Measure first: `BenchmarkTextGrid` with `-benchmem` and an allocation profile (`-memprofile`, `alloc_space` and `alloc_objects`) of the scene; write the ten largest sources into `docs/PERFORMANCE.md` before changing anything.
2. Take the largest ones, in order, while each is worth it. The candidates seen in 71.2: the slices of a paragraph (glyphs, lines, runs) allocated one by one where one block for a paragraph would do; the analysis of a text that has one style and one script; a paragraph that a `RenderParagraph` replaces giving its buffers to the next one (only when nothing else holds it: a picture that was recorded holds its paragraph until it is recorded again); the strings and keys of the caches built with `fmt` or by concatenation; the closures of `GuardLazy` on the layout path.
3. Never share a buffer that something still reads: a paragraph in a picture, in a `ui.Scene` that another goroutine draws (`offscreen`), or in the damage tracker's last frame, keeps what it has.
4. A budget in a test, so that it does not grow back: the allocations of one changed `Text` of 12 characters (build, layout, paint), measured with `testing.AllocsPerRun`, at most the number reached plus a tenth.
**Tests:** the budget test (`TestAChangedTextAllocatesLittle`); the leak tests of `widgets`, `material` and `internal/gpu/...` (`-run Leaks`); the golden tests of text unchanged; `offscreen`'s tests with the race detector (a buffer that was reused too early shows there).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when"; the memory tests pass; the scene measured before and after, with the frame times of 72.1 (the 99th percentile is what the collector moves), and the numbers in `docs/BENCHMARKS.md` and `docs/PERFORMANCE.md`.

### 72.4 A picture that was recorded again costs what changed in it

**Goal:** when one bar moves among 2,000 texts, the frame costs about what the bar costs: 1.5 ms of CPU or less where 1.19 takes 3.9 (egui 4.3, iced 3.8, GTK 0.7), without a `RepaintBoundary` in the app; and the renderer's share of the 480 changing texts (3.9 ms) falls by a third.
**Why:** 1.19 draws only the box that changed, but finds it the long way. A change repaints its repaint boundary, which without a `RepaintBoundary` is the whole window: 2,000 paragraphs are recorded again (1.2 ms), the damage tracker makes the signature of every operation again (0.6 ms; for a paragraph that changed, `opsig.Paragraph` walks its glyphs, 1.2 ms in the other scene), and the flattener visits every operation to drop those outside the box (0.6 ms). Flutter's answer is the `RepaintBoundary`, which also works here (2.2 ms), but an app that has none should not pay for 2,000 texts.
**Read:** SPEC §9.3 (the partial redraw of 71.2) and the row of §12.10 on damage (`gpu.DamageTracker`, with the signatures of step 45.2), §7 (pictures); `internal/gpu/{damage,flatten}.go`, `internal/gpu/opsig`, `ui` (the recorder of a picture, `DisplayOp`), `rendering` (`PaintingContext`, `RenderParagraph.Paint`), `internal/text/layout/paint.go` (`PaintSignature`, the shared inks).
**Tasks:**
1. A paragraph already keeps the signature of its draws until it is laid out again (`opsig.Signed`, step 45.2), so one that did not change costs a number. One that changed is walked glyph by glyph for it, after it was painted: make the signature while the paragraph is painted (from the signatures of its shared inks and their places, which 71.2 has), so that there is no second walk.
2. A picture keeps the bounds of its operations in groups (a grid or a tree over the operations in their order, made while it is recorded, as Skia's bounding-box hierarchy), so that the flattener and the damage tracker visit only the groups that touch the box they ask for. The order of drawing is kept. The damage tracker has a grid of its own for a picture of more than 512 operations, but makes it again for every picture that was recorded again: it reads the picture's groups instead.
3. The damage of a picture that was recorded again is found by comparing its groups with those of the picture it replaces (the same signature at the same place: nothing to do), not by measuring and hashing every operation into the tiles again.
4. Not in this step: skipping the recording itself (a render object whose paint did not change keeping its part of the picture). Measure what is left of the 1.2 ms of paint after tasks 1 to 3 and write it down; if it is the largest part left, say so in the entry, with what a step for it would do.
5. SPEC §9.3 and `docs/PERFORMANCE.md`.
**Tests:** `internal/gpu`: the bounds of the groups hold every operation (a table and random pictures); a flatten of a box through the groups gives the commands of the flatten that visits everything; the damage through the groups is the damage of the full hash, over the random frames of `gputest.PartialFrames`. Display: `TestVulkanPartialFramesAreWholeFrames` still passes, with pictures of more than one group. `opsig`: the kept signature of a paragraph is the walked one, for every case of its test table. The suites of every renderer that shares the code (the display tests of `vulkan` and `gles`, the browser tests, `d3d12` under Wine, the goldens of `soft`).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" and the display, browser and Wine suites of `internal/gpu`; the two scenes measured before and after, and the numbers in `docs/BENCHMARKS.md`.

### 72.5 A list that scrolls

**Goal:** the scrolling list of the benchmark takes 1.7 ms of CPU a frame or less where 1.19 takes 2.4 (egui 1.5, iced 1.7, GTK 1.3), or what is left is measured and written down.
**Why:** when a list scrolls, everything in the window moves, so the partial redraw of 71.2 has nothing to skip: every row's picture is flattened and its glyphs are placed again (the renderer is 1.2 ms of the 1.9 ms of a frame), though the rows are the pictures of the last frame at another offset.
**Read:** SPEC §9.3; `internal/gpu/flatten.go`, `internal/gpu/explicit/{frame,renderer,layers}.go`; `rendering` (the viewport and its layers: each row of a `ListView` is a repaint boundary); the profiles of the scene in `benchmarks/`.
**Tasks:**
1. Measure first, with the scene at 60 frames a second and unthrottled: how much of a frame is the flatten of pictures that did not change, the placing of glyphs, the upload of the instance data, the submit and the present. Write it into `docs/PERFORMANCE.md`.
2. Keep what the flattener made of a picture that did not change (its commands, relative to the picture's origin) with the picture, and use it again under a new translation. Only for a transform that is a translation by whole physical pixels, where the tiles of the glyphs stay the same; anything else is flattened as today.
3. If task 1 says that drawing is the larger part: scroll the kept frame. When the only change of a frame is that one clipped layer moved by whole pixels, copy the kept frame's part inside the clip by the offset and draw the strip that came into view and what lies over the list. Decide by the measurement; if it is not done, say why in the entry.
4. SPEC §9.3 and `docs/PERFORMANCE.md`.
**Tests:** `internal/gpu`: a picture flattened once and used again at other offsets gives the commands of a fresh flatten (whole pixels), and a fractional offset or a scale flattens again. Display: a list scrolled by random offsets for 120 frames, each frame compared with the whole frame drawn fresh (a new mode of `gputest.PartialFrames`); the atlas dropping a tile between two frames (the kept commands must not point at it: `AtlasFull`, step 46.1's test still passes). The memory tests of `internal/gpu/...`: the kept commands go when their picture goes.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" and the display, browser and Wine suites of `internal/gpu`; the scene measured before and after, and the number in `docs/BENCHMARKS.md`.

### 72.6 The memory of an app

**Goal:** it is known where the 88 to 131 MB of the benchmark app go, and what can go is gone: the app with 2,000 short texts takes 100 MB or less where 1.19 takes 131 (egui 88, iced 81, GTK 92), or what is left is named and written down.
**Why:** Glutter takes less memory than Flutter (136 to 183 MB) but 30 to 40 MB more than the native toolkits, and nobody has looked where. One number stands out: the app with 2,000 texts of one or two characters takes 40 MB more than the one with the list, which is 20 KB for a text.
**Read:** SPEC §15 ("Memory over time"); `internal/leaktest`; `docs/PERFORMANCE.md`.
**Tasks:**
1. Measure, for the three scenes and an empty window: the Go heap by type (`runtime/metrics`, a heap profile with `inuse_space`), the stacks, the memory the Go runtime holds but does not use, and what is not Go's (`/proc/self/smaps_rollup` and `smaps` by mapping: the Vulkan driver and its shader compiler, the GPU buffers that are mapped, the fonts, libwayland). Write the table into `docs/PERFORMANCE.md`.
2. What one short text keeps (its widget, element, render object, `TextPainter`, paragraph, analysis, glyphs, the picture's operation, the damage tracker's record): a table by object, from the heap profile of 10,000 texts against none. Fix what is out of proportion (buffers with spare capacity kept for good, a copy of the string for each layer of the stack, an analysis kept after layout).
3. What the renderer keeps and does not need: staging buffers and instance buffers sized for the largest frame ever, the kept frame of 71.2, atlas pages, the pipeline cache. Give back what a quiet app does not use.
4. What the driver takes is not ours to fix; say how much it is (the same app with `GLUTTER_RENDERER=soft` and with `gles`, for the difference).
**Tests:** a memory test with a budget, which fails if it grows back: the retained bytes of a short `Text`, from a tree of 10,000 against none, at most the number reached plus a tenth (`widgets` or `material`, with `leaktest`). The leak tests unchanged.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when"; the memory row of `docs/BENCHMARKS.md` measured again.

### 72.7 The 2D scenes on the other platforms, and 1.20

**Goal:** `docs/BENCHMARKS.md` has the three 2D scenes on every platform this machine runs, with the frame times of 72.1, and the numbers of the laptop out of its low-power mode; 1.20 is released.
**Why:** the 2D numbers are of Linux with Vulkan only, and the changes of this milestone are in code that the web, Windows and Android share (the text engine, the flattener, the explicit renderer). A change that helps Vulkan can cost a browser, where a call into JavaScript is dear. All numbers so far were taken in the laptop's low-power mode, which the owner had set.
**Read:** `benchmarks/README.md`; SPEC §23, §24, §25; `scripts/perf-windows.sh`; `cmd/glutter-web`, `cmd/glutter-android`.
**Tasks:**
1. The web: the Glutter app of the benchmark in headless Chromium with WebGPU and with WebGL 2, and Flutter's web build of the same app beside it (`flutter build web`, its default renderer). The meter there is the frame times and the frames a second without a limit; the CPU time of a process is not to be had in a page.
2. Windows under Wine (`d3d12` on vkd3d and lavapipe): Glutter 1.19 against the tip only, since these are Wine's numbers and say nothing of a Windows PC. Android on the emulator (Vulkan and OpenGL ES on SwiftShader): the same, 1.19 against the tip.
3. A regression on a platform is fixed in this step or, if it is larger than a step, written down with a step for it.
4. Linux again, everything, on the tip: the tables of `docs/BENCHMARKS.md` with a column for 1.20, and `README.md` ("What is new in 1.20").
5. For the owner (`docs/MANUAL-CHECKS.md` § 72.7): one command that runs the 2D comparison with the laptop in its balanced or performance mode, and what to send back. The agent does not change the power mode.
**Tests:** none new; every suite of rule 8 for the platforms touched in 72.2 to 72.6, once more on the final code: the display tests, the browser tests, the Wine tests of `d3d12`, the Android tests.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 72.7 (the power mode).
**Done when:** the default "Done when". Release **1.20** (`v1.20.0` on the commit of `step-72.7`), and M72 is published.

## M73: What the benchmarks of 1.20 left (1.21)

This milestone is for the Linux machine. On 2026-12-06 every benchmark was run again on the released 1.20 (`docs/BENCHMARKS.md`, the paragraphs "Run again" and the column of 1.20 in the 3D table). The owner then asked "Any new improvements that you want to make?", and of the answer: "Yes put all in clear steps". The steps are the places where the numbers of that day leave Glutter behind:

| Where | Glutter 1.20 | Beside it | Step |
|---|---|---|---|
| One bar among 2,000 texts, WebGL 2 in Chromium | 41 frames a second | WebGPU 91, Flutter's web build 185 | 73.1 |
| The same scene on Linux with `GLUTTER_RENDERER=gles` | 10 to 12 ms of CPU a frame (step 72.6) | `vulkan` 3.2 | 73.1 |
| The list that scrolls, WebGL 2 | 250 frames a second | WebGPU 619, Flutter's web build 957 | 73.2 |
| One bar among 2,000 texts, Linux, Vulkan | 3.2 ms of CPU a frame | 1.8 with a `RepaintBoundary`, GTK 0.7 | 73.3 |
| The same scene, WebGPU in Chromium | 91 frames a second | Flutter's web build 185 | 73.3 |
| 480 texts that all change, Linux | 12.7 ms of CPU a frame | egui 8.5, iced 7.2 | 73.4 |
| 10,000 moving objects of one mesh (WebGL 2, WebGPU) | 1,312 and 1,043 frames a second | three.js 2,486 and 1,555 | 73.5 |
| 10,000 items of one mesh, WebGPU | 3,864 frames a second | three.js 7,428 | 73.5 |
| The memory of the app with 2,000 texts | 108 to 109 MB | the goal of 72.6 was 100; egui 88, iced 81, GTK 93 | 73.6 |
| One bar among 2,000 texts, the Android emulator, Vulkan | 23.1 frames a second | 1.19: 25.1 | 73.7 |

What is not in it, because step 72.6 found that it is not Glutter's to change: the memory of the Vulkan driver (29 MB, of which 24 are the `libLLVM` that RADV itself links; leaving lavapipe out saves 2.5 MB) and the setting of the garbage collector, which is the app's choice (`GOGC`).

Every step measures with `benchmarks/` before and after, in one session and in the same power mode, the build before the step against the step's (`benchmarks/ui/build.sh "glutter glutter@<ref>"`), and gives both numbers in its entry. A goal that is not met is not hidden: the entry says what was reached and where the rest goes.

### 73.1 `gles` and `webgl` draw only what changed

**Goal:** the OpenGL ES renderer and the web's WebGL 2 renderer draw the part of a window that changed, as the explicit renderer does since 1.19. One bar among 2,000 texts: 4 ms of CPU a frame or less on Linux with `GLUTTER_RENDERER=gles` where 1.20 takes 10 to 12, and 70 frames a second or more on WebGL 2 in Chromium where 1.20 draws 41 (WebGPU 91).
**Why:** `gles` draws every frame whole. It uses the damage tracker only to tell the compositor what changed (`EGL_KHR_swap_buffers_with_damage`, `Renderer.Render` in `internal/gpu/gles/renderer.go`), and on the web not at all (`newGLRenderer` gets no damage there, and the canvas has `preserveDrawingBuffer: false`). It is the renderer of every browser without WebGPU, of a Linux machine without Vulkan and of an Android phone without it, and it is the one renderer left that pays for 2,000 texts when one bar moves.
**Read:** SPEC §9.1, §9.3 (step 71.2, "Only the part that changed is drawn"), §23 (the WebGL 2 renderer: the context, its loss and restoration), §24 (Android's `gles`); `internal/gpu/explicit/renderer.go` (`Renderer.draw` and the texture that keeps the last frame), `internal/gpu/gles/{renderer,frame,layers,context,webgl}.go`, `internal/engine/gles_renderer.go`, `internal/gpu/{damage,flatten}.go`, `internal/gpu/gputest` (`PartialFrames`).
**Tasks:**
1. Measure first: a CPU profile of the scene with `gles` on Linux, and the frame times on WebGL 2. Write where a frame goes into `docs/PERFORMANCE.md` before changing anything.
2. The renderer draws into a texture of its own that keeps the last frame (a framebuffer object of the size of the surface). A frame asks the damage tracker before it builds anything, flattens and draws only the box of the damaged rectangles under a scissor, and then copies the texture to the window. The rules are those of §9.3: the whole surface when the box is more than three quarters of it, when the background is translucent, at the first frame, after a resize and for a capture.
3. On Linux and Android, compare the kept texture with drawing into the window's own back buffer by its age (`EGL_EXT_buffer_age`), and keep the cheaper one where the extension is there; say which in the entry. The web has no buffer age: the kept texture is the way there.
4. The web: the damage tracker is on for `webgl` (the page has no call that tells the browser what changed; the tracker only says what to draw). A lost context loses the kept texture: the first frame after `webglcontextrestored` is drawn whole.
5. `GLUTTER_DAMAGE=0` and `Config.DisableDamage` turn the partial redraw off, as for the explicit renderer. `FrameStats` (`DamagedPixels`, `DamageRects`) says what was drawn.
6. SPEC §9.3 and §23, and `docs/PERFORMANCE.md`.
**Tests:** Display: `TestGLESPartialFramesAreWholeFrames`, the random frames of `gputest.PartialFrames`, each compared with the whole frame drawn fresh (the test that Vulkan has). The same in the browser on WebGL 2 (`glwebtest`), and on the Android emulator with `gles`. A resize, a capture, a translucent background and a lost and restored WebGL context each draw a whole frame (a table). The memory tests of `internal/gpu/gles`: the kept texture goes with its surface.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" and the display, browser and Android suites of `internal/gpu/gles`; the scene measured before and after on Linux with `gles`, on WebGL 2 and on the emulator with OpenGL ES, and the numbers in `docs/BENCHMARKS.md`.

### 73.2 `gles` and `webgl` keep the commands of a picture and scroll the kept frame

**Goal:** the list that scrolls draws 400 frames a second or more on WebGL 2 in Chromium where 1.20 draws 250 (WebGPU 619), or what is left is measured and written down.
**Why:** step 72.5 made a scrolling list cheap for the explicit renderer only: `gpu.KeptCommands` (a picture that did not change is not flattened again, its commands are moved) and the scroll of the kept frame (`gpu.FindScroll`: the pixels of the last frame are moved and only the strip that came into view is drawn). `gles` has neither, and needs the kept texture of step 73.1 for the second.
**Read:** SPEC §9.3 (step 72.5, "A list that scrolls"); `internal/gpu/{kept,scroll,flatten}.go`, `internal/gpu/explicit/renderer.go` (the scroll and its scratch texture), `internal/gpu/gles/{renderer,frame}.go`; `docs/PERFORMANCE.md` ("A list that scrolls").
**Tasks:**
1. Measure first, on WebGL 2 and on Linux with `gles`: how much of a frame of the list is the flatten, the buffers, the draw calls and the present.
2. `FlattenOpts.Kept`, one `gpu.KeptCommands` for each window, as in the explicit renderer. The commands of a picture name tiles of the atlas: when the atlas drops a tile, the kept commands that name it go (the rule of 72.5).
3. The scroll of the kept frame, when `FindScroll` finds one: the part inside the clip is moved by the offset and the strip that came into view is drawn, with what lies over the list. OpenGL ES 3.0 does not copy between two overlapping parts of one framebuffer: copy through a scratch texture of the size of the moved part, given back after 120 frames without a scroll (as the explicit renderer does).
4. The buffers of the renderer: if `gles` keeps vertex or instance buffers sized for its largest frame, give them back as step 72.6 did for the explicit renderer (`shrunk`); if it has none of that, say so.
5. SPEC §9.3 and `docs/PERFORMANCE.md`.
**Tests:** Display and browser: the scroll mode of `gputest.PartialFrames` on `gles` and on WebGL 2 (a list scrolled by random offsets for 120 frames, each frame compared with the whole frame drawn fresh). The test of step 46.1 (a frame that fills the atlas) still passes on `gles` on every platform. The memory tests of `internal/gpu/gles`: the kept commands go when their picture goes, the scratch texture after a scroll ends.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" and the display, browser and Android suites of `internal/gpu/gles`; the list measured before and after on WebGL 2 and on Linux with `gles`, and the numbers in `docs/BENCHMARKS.md`.

### 73.3 A render object whose paint did not change keeps its recording

**Goal:** one bar among 2,000 texts, without a `RepaintBoundary` in the app: 2.2 ms of CPU a frame or less on Linux where 1.20 takes 3.2 (1.8 with a `RepaintBoundary`, GTK 0.7), and 120 frames a second or more on WebGPU in Chromium where 1.20 draws 91 (Flutter's web build 185), or what is left is measured and written down.
**Why:** this is the follow-up that step 72.4 named. When the bar moves, its repaint boundary is the whole window, so the 2,000 texts are painted again into a new picture: 1.26 ms of the 2.76 ms of a frame after 72.4 (the walk of 4,000 render objects, the relayout check of `RenderParagraph.Paint`, the boxing of each operation, the groups). The renderer no longer pays for them, the recording still does. `MarkNeedsPaint` already marks every render object from the one that changed up to its repaint boundary, as Flutter's does, so a child that is not marked has nothing new to paint.
**Read:** SPEC §7 (pictures), §9.3, §12.10; `rendering/object.go` (`MarkNeedsPaint`, `PaintingContext`, `PaintChild`, the repaint boundaries), `ui` (the recorder of a `Canvas`, `DisplayList`, `OpGroup`), `internal/gpu/{damage,flatten,kept}.go`; Flutter's `rendering/object.dart` (`markNeedsPaint`, `PaintingContext.paintChild`) for what a paint may depend on.
**Tasks:**
1. Measure first: a CPU profile of paint in the scene, on Linux and in the page. Write the table into `docs/PERFORMANCE.md`.
2. While the picture of a repaint boundary is recorded, the recorder notes for each child that is painted without a layer: the range of operations (and groups) that the child recorded, the offset it was painted at, and the state of the canvas when it started (transform, clip, depth of the save stack).
3. When the boundary is painted again, a child that is not marked as needing paint, at the same offset and under the same canvas state, whose earlier recording pushed no layer and left the save stack as it found it, is not painted: its range of the old picture is copied into the new one, with its groups, bounds and signatures. Everything else is painted as today. The new picture holds copies, never the old picture.
4. What a copy must never hide: a child that needs compositing, a child whose paint pushed a layer, a debug paint option that is on (`DebugOptions`), and anything that paints from state that `MarkNeedsPaint` does not cover. Look for such render objects in `rendering`, `widgets`, `material` and `cupertino` (a paint that reads a clock, an animation or a listenable without marking) and fix them to mark, or give them a way to opt out.
5. This is a deliberate difference from Flutter, which paints every child of a boundary again: a `// Deviation:` comment and a row in SPEC §12.10. `GLUTTER_PAINT_REUSE=0` turns it off. In a debug build `GLUTTER_DEV_CHECK_PAINT_REUSE=1` paints every copied child too and panics when the two recordings differ, naming the render object.
6. SPEC §7 and §9.3, `docs/PERFORMANCE.md`.
**Tests:** `rendering`: random trees with random changes over 200 frames; the picture with the copies equals the picture recorded fresh, operation by operation (a table of cases and the random run). A child that moved, a child under another clip or transform, a child with a layer, a child whose paint leaves a save open, and a child under a debug paint option are painted again (a table). A budget: a frame of the benchmark's scene of 2,000 texts calls `Paint` on fewer than 50 render objects. The golden tests unchanged. The widget suites of `widgets`, `material` and `cupertino` once with `GLUTTER_DEV_CHECK_PAINT_REUSE=1`. The leak tests (`-run Leaks`): a new picture does not keep the one before it.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when"; the scene measured before and after on Linux and on the web (WebGPU and WebGL 2), with and without a `RepaintBoundary`, and the numbers in `docs/BENCHMARKS.md`.

### 73.4 Texts that all change, once more

**Goal:** the 480 changing texts take 10.5 ms of CPU a frame or less on Linux where 1.20 takes 12.7 (egui 8.5, iced 7.2), and draw 46 frames a second or more on WebGPU in Chromium where 1.20 draws 40, or what is left is measured and written down.
**Why:** 1.20 took a third off this scene (19.1 → 12.7 ms) and egui and iced still take two thirds of Glutter's time. What was left after steps 72.3 and 72.4: the renderer's 3.4 ms, of which 2.2 are the commands and the instances of 5,760 glyphs that all changed; the collector's 3.4 ms; and the build and layout of 480 texts.
**Read:** SPEC §10, §9.3; `docs/PERFORMANCE.md` ("Shaped words", "Fewer allocations for a text that changes", "A picture that was recorded again"); `internal/text/layout`, `painting/text_painter.go`, `widgets/text.go`, `internal/gpu/flatten.go`, `internal/gpu/explicit/frame.go`.
**Tasks:**
1. Measure first, on 1.20: a CPU profile and an allocation profile of the scene, and the ten largest shares by function and by allocation site, in `docs/PERFORMANCE.md`.
2. Take the largest, in order, while each is worth it. The candidates that 72.3 and 72.4 left: the glyphs of a paragraph written into the frame's commands and instances in one pass for a paragraph (not a command for each glyph); the layout of a text of one style that has no place to break and fits its width (no line breaker, no second pass); the widgets and elements that a `Text` builds when only its string changed; the allocations that are left on that path.
3. Nothing changes what is drawn: the goldens of text are the same, pixel for pixel.
4. The budget of `TestAChangedTextAllocatesLittle` is lowered to what is reached plus a tenth.
**Tests:** the budget test; `TestShapedWordsAreTheShapedRuns` and the golden tests of text unchanged; for a layout fast path, a table and 2,000 random texts laid out with it and without it give the same lines, glyphs and metrics; the leak tests; `offscreen`'s tests with the race detector.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when"; the scene measured before and after on Linux and on the web, with the frame times, and the numbers in `docs/BENCHMARKS.md` and `docs/PERFORMANCE.md`.

### 73.5 3D beside three.js: moving objects, and many items on WebGPU

**Goal:** it is known where a frame goes in the scenes where three.js is ahead, and the cheap part is gone: 10,000 moving objects at 0.8 of three.js's fast path or more where 1.20 is at 0.53 (WebGL 2) and 0.67 (WebGPU), and 10,000 items of one mesh on WebGPU at 0.8 or more where 1.20 is at 0.52; or what is left is measured and written down.
**Why:** M72 left 3D out because Glutter draws these scenes at more than 1,000 frames a second. The ratios are what a reader of `docs/BENCHMARKS.md` sees, though, and at 0.3 to 1 ms a frame they are fixed costs of a frame (calls from Go into the page, uniforms and bind groups made again, the upload of 10,000 transforms), which also cost an app that draws at 60.
**Read:** SPEC §27.8, §27.13, D29; `viewport3d` (`Instances`, the retained scene of steps 70.1 and 71.1, `pbrdraw.go`), `internal/gpu/webgpu`, `internal/gpu/gles` (`GPUDevice`), `benchmarks/threejs`; `docs/PERFORMANCE.md` ("3D scenes of many items, beside three.js").
**Tasks:**
1. Measure first, for the moving objects (both APIs), the items of one mesh (WebGPU) and the big mesh: the calls into the page that a frame makes, by kind, and the bytes it uploads (a counting wrapper of the device in the benchmark app, and Chromium's CPU profile of the page). Beside it, what the three.js page does in a frame of the same scene. Write the table into `docs/PERFORMANCE.md`.
2. The moving objects: the transforms of a frame go to the GPU in one upload from one block of memory, with no call and no allocation for each object.
3. The fixed cost of a frame: what a frame makes again though nothing of it changed (bind groups, pass descriptors, uniform writes, state calls) is kept from the frame before.
4. No change to the public API of `gpu` or `viewport3d` unless a task needs it; if it does, say so in the entry and in SPEC §27. Glutter stays a 3D view, not a game engine (D29).
**Tests:** `viewport3d` with the recording device (`internal/gpuhost`): a frame of a still scene makes at most the number of device calls reached, and a frame of 10,000 moving `Instances` makes no call for each object (budgets that fail if they grow back). The display, browser and Wine suites of `viewport3d` and `gpu` unchanged. The leak tests of `viewport3d` and `gpu`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" and the display, browser and Wine suites of `viewport3d`; the 3D comparison (`benchmarks/threejs/run.sh 3 3`) before and after in one session, and the table of `docs/BENCHMARKS.md` with a column for the step.

### 73.6 The memory of an app, once more

**Goal:** the app with 2,000 short texts takes 100 MB or less where 1.20 takes 108 to 109, or what is left is named; and the benchmark tells the memory that the app allocates apart from the files that are mapped into it.
**Why:** step 72.6 left three things: the program (a binary of 47 MB, of which 20 to 27 MB are resident), a font read from a file, which is still copied, and a renderer that gives memory back only while it draws. The run of 2026-12-06 showed a fourth: the resident memory of one version moved by 7 MB between two builds of the same source, all of it pages of the program's file, so `rss_mb` alone cannot compare two versions.
**Read:** `docs/PERFORMANCE.md` ("The memory of an app"); `docs/BENCHMARKS.md` ("Run again"); SPEC §15; `benchmarks/ui/glutter/{meter,memreport}.go`, `internal/text/fonts.go`, `internal/gpu/explicit/{slot,frame,renderer}.go`.
**Tasks:**
1. The meter: the RESULT line of every app of `benchmarks/ui` gets `anon_mb` and `file_mb` (the anonymous and the file-backed resident memory, from `/proc/self/smaps_rollup`) beside `rss_mb`; `summary.py` prints them, `benchmarks/README.md` says what they are, and the memory row of `docs/BENCHMARKS.md` gets the anonymous memory of each app.
2. The program: what the 47 MB are, by package and by kind (code, types and names, tables, embedded files), from the linker's and `go tool nm`'s sizes. Does a use of reflection that the linker cannot follow (`reflect.Value.Method`, `MethodByName`, in the module or in a dependency) make it keep every exported method? What do the generated wrappers of `material`, the key and gamepad tables, the icons and the bundled fonts cost in an app that uses few of them? Write the table into `docs/PERFORMANCE.md`, and fix what is cheap and changes no API.
3. A font from a file is mapped, not read, where the platform can (Linux first: the platform layer gives the bytes), so that its tables are not copied (`opentype.BytesResource`, step 72.6). The mapping lives as long as the face.
4. A renderer that has stopped drawing gives back what its last frames needed (the buffers of the frames in flight, the frame builder's arrays, the scroll's scratch texture), a few seconds after its last frame; the next frame takes them again. Say what stays and why (the caches of masks and images have their own limits).
5. Not in this step: a setting of the garbage collector by the library, and the driver's memory.
**Tests:** `internal/text`: a system font opened from a file holds less Go memory than a tenth of its size. `internal/gpu/explicit`: a renderer that drew a large frame and then nothing gives back its buffers after the wait (a fake clock), and draws the next frame right. A budget for the program: the size of `examples/counter` built for Linux, at most what is reached plus 5% (a test that builds it, beside `examples/no_testing_test.go`). The meter's new fields: a table of `smaps_rollup` texts. The leak tests.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when"; the memory of the four scenes measured before and after (`rss_mb`, `anon_mb`, `file_mb`, three runs), and the rows of `docs/BENCHMARKS.md` and `docs/PERFORMANCE.md`.

### 73.7 The first seconds of an app on Android

**Goal:** the scene of 2,000 texts on the Android emulator with Vulkan draws its first seconds as fast as 1.19 did, or the cause is named and written down with what a fix would take.
**Why:** step 72.7 found one number that 1.20 made worse: 25.6 → 23.5 frames a second there (25.1 → 23.1 in the second run), bisected to step 72.4, whose first frames after the start take 135 ms each for about 2 seconds, while the masks of the glyphs are made. The warm-up of the meter hides most of it, a person who starts the app does not have one. Linux did not show it; a real phone was never measured.
**Read:** the entries of steps 72.4 and 72.7 in `docs/IMPLEMENTED.md`; `docs/BENCHMARKS.md` ("Android on the emulator"); `internal/text/layout` (the inks, `MaskCache`), `internal/gpu/explicit` (the atlas, its uploads), `benchmarks/ui/android`.
**Tasks:**
1. The meter: `GLUTTER_BENCH_WARMUP` sets the warm-up in seconds (2 by default, 0 to measure from the first frame), and with `GLUTTER_BENCH_FRAMES=1` the app prints the time of each of its first 300 frames.
2. Measure on the emulator, with Vulkan, the first 5 seconds of the scene for the builds of `step-72.3`, `step-72.4` and the tip, and the same on Linux and under Wine: where the frames of the first 2 seconds go (masks made, atlas tiles uploaded, pipelines made, commands built).
3. Find what 72.4 changed for those frames (the caches of one entry in front of the inks and of `MaskCache.Glyph`, the groups, the signatures of paragraphs) and fix it, without losing what the step gained on Linux.
4. `docs/PERFORMANCE.md` and the paragraph of `docs/BENCHMARKS.md`.
**Tests:** a test that fails before the fix, where the cause can be counted without a device (for example: the first frames of the scene make the mask of a glyph at most once, counted in `internal/text/layout` or `internal/gpu/explicit` with the fake device). The Android suite of `internal/androidtest`.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 73.7: the benchmark app on a real phone (`benchmarks/ui/android.sh` with a phone connected, the warm-up at 0), and what to send back.
**Done when:** the default "Done when" and the Android suite; the first seconds measured before and after on the emulator, and the numbers in `docs/BENCHMARKS.md`.

### 73.8 Everything measured again, and 1.21

**Goal:** `docs/BENCHMARKS.md` has every comparison with a column for 1.21, measured in one session, and 1.21 is released.
**Why:** steps 73.1 to 73.7 each measure their own scene. The release needs all of them together, on every platform, so that a gain in one place that costs another is seen before it is published.
**Read:** `benchmarks/README.md`; `docs/BENCHMARKS.md`; `docs/MANUAL-CHECKS.md` § 72.7.
**Tasks:**
1. Linux: the 2D comparison with every toolkit (1.20, the tip and the others; `cells scroll static staticrb`; three runs of 4 seconds, twice), with `anon_mb` in the memory row.
2. The web, Wine and the Android emulator: 1.20 against the tip (`web.sh`, `wine.sh`, `android.sh`), with Flutter's web build beside it on the web, and `gles` on Linux beside `vulkan`.
3. The 3D comparison: 1.20 and the tip beside three.js in one session.
4. A regression on a platform is fixed in this step or, if it is larger than a step, written down with a step for it.
5. `docs/BENCHMARKS.md` (the tables with a column for 1.21; what was a "Run again" paragraph of 1.20 is folded into them), `README.md` ("What is new in 1.21"; the line of 1.20 that says the app with 2,000 texts took 131 MB in 1.19 gets the range of the two sessions, 125 to 131), `docs/PERFORMANCE.md`.
6. If the owner has answered `docs/MANUAL-CHECKS.md` § 72.7 (the run in another power mode) or § 73.7 (the phone), their numbers go into `docs/BENCHMARKS.md`.
**Tests:** none new; every suite of rule 8 for the platforms touched in 73.1 to 73.7, once more on the final code: the display tests, the browser tests, the Wine tests of `d3d12` and `viewport3d`, the Android tests.
**Proof:** none. **Manual checks:** none new.
**Done when:** the default "Done when". Release **1.21** (`v1.21.0` on the commit of `step-73.8`), and M73 is published.

## M74: Fixes found on the Mac: a point under a transform on arm64 (1.21.1)

This milestone was made on the owner's Mac (the roles of rule 8 turned around: the fix is the Mac's). On 2026-12-07 the checks "On a Mac" of 1.21.0 were run on the Mac (Apple silicon, arm64), and one unit test failed: `vecmath.TestABoxUnderATransformIsTheBoxOfItsCorners` (added with 1.19) found box 1 one unit in the last place away from the box of its transformed corners (35.52405461879043 against 35.52405461879044). Go fuses `a*b + c` into one fused multiply-add on arm64 and not on amd64, so `Mat4.TransformPoint` rounded once where `Box3.Transform` (whose products are compared before they are added, and so are not fused) rounds twice; on Linux and Windows (amd64) the two agree. M69 (step 69.1, the Mac's tests of the issue of M68) is still open, and stays for the Mac.

### 74.1 A point under a transform on arm64
**Goal:** `vecmath.Mat4.TransformPoint` gives the same point on every machine, the one that the corners of `Box3.Transform`'s box give.
**Why:** the unit tests failed on every arm64 machine (the Mac, an arm64 Linux or Windows PC), and a point and the box around it could disagree by one unit in the last place there, so a box test (picking, culling) could miss a point that lies on its edge.
**Read:** SPEC §27.7 (`vecmath`); `vecmath/mat.go`, `vecmath/geometry.go` (`Box3.Transform`), `vecmath/geometry_test.go`; `material/internal/mcu/utils.go` (the same cure, step 33.1).
**Tasks:** (done in the step) `TransformPoint` converts each product with `float64()`, which rounds it and stops the fusion (the Go specification: an explicit conversion rounds to the type's precision), with a comment that says why.
**Tests:** none new: `vecmath.TestABoxUnderATransformIsTheBoxOfItsCorners` is the reproduction, and it runs in the unit tests of every platform (Linux, Windows under Wine, the web under Node, macOS). It fails on arm64 without the fix and passes with it, on arm64 and with `GOARCH=amd64`.
**Proof:** none (nothing drawn changes). **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac". Release **1.21.1** (`v1.21.1` on the commit of `step-74.1`), and M74 is published.

## M75: Fixes found by the owner: Glutter in another module (1.21.2)

This milestone is for the Linux machine. On 2026-12-07 the owner tried Glutter as a visitor of the site would, in a new, empty folder: `go mod init example.com/try`, `go get github.com/rm4n0s/glutter/examples/counter@latest`, `go build github.com/rm4n0s/glutter/examples/counter`. The build failed: `internal/text/fonts.go:826:10: undefined: ot.BytesResource`. Glutter's changed copy of go-text/typesetting (SPEC D39) was used through a `replace` line of `go.mod`, which Go obeys only when Glutter is the main module; from 1.20, `internal/text` uses `BytesResource`, which only the copy has. The owner also asked that every example, the README and the guide be checked with the new version. A second report of the same issue (an agent that updates the owner's 20 apps) added: for the same reason no app ever used the copy, so the memory savings of D39 (steps 37.1, 72.6, 73.6), measured inside Glutter's repository, never reached an app; done when a test builds Glutter from another module with no `replace` of go-text and the memory numbers of D39 are measured from such a module. iOS and macOS are step 76.1, the Mac's.

### 75.1 Another module builds with Glutter

**Goal:** a program in another module builds every package of Glutter (the examples and the tools too) and every Go block of the README and of the guide, for every system, with `go get` and nothing else, and gets the same text code as a build in the repository.
**Why:** the owner's issue: 1.20, 1.21.0 and 1.21.1 cannot be used by another Go program.
**Read:** SPEC D39, §17 (reported issues on every platform); `go.mod`; `third_party/typesetting/GLUTTER.md`; `docs/docs_test.go`; `cmd/glutter-gen/internal/errcheck/errcheck.go`.
**Tasks:** (done in the step)
1. The copy becomes packages of Glutter's module: `third_party/typesetting` moves to `internal/third_party/typesetting` (its license stays in `third_party/typesetting/LICENSE`), its `go.mod`, `go.sum` and `CODEOWNERS` go, every import of `github.com/go-text/typesetting` becomes `github.com/rm4n0s/glutter/internal/third_party/typesetting`, its three `go:generate` lines become comments (their generator is in `typesetting-utils`), and `go.mod` loses the `replace` and the requirement of go-text.
2. The checks leave the copy out: `golangci-lint` (`exclusions.paths`), `glutter-gen apicheck` (it skips `third_party` already), and `glutter-gen errcheck`, which also counts an error that the copy returns as one from outside (`ownPackage`), so the code that calls it keeps wrapping it.
3. `docs.TestAnotherModuleBuildsWithGlutter`: a module `example.com/try` in a temporary directory that requires Glutter through a `replace` to the tree (Go ignores the replace lines of Glutter's own `go.mod` there, as for a visitor), with every Go block of the README and of the guide and the counter example with its tests and golden; it builds `github.com/rm4n0s/glutter/...` and its own packages and vets them for linux, windows (amd64 and arm64), js/wasm, darwin (amd64 and arm64) and android (arm64 and amd64, with the NDK), then runs the counter's tests in a debug build. Nothing is downloaded (`GOPROXY=off`). It fails on the code of `step-73.8` and of `step-74.1` (1.21.1) with the owner's error.
4. The memory of D39 measured from another module: the app of `benchmarks/ui/glutter` built in the repository, in another module against 1.21.1 with only `var _ ot.BytesResource = memFont{}` removed (the unchanged go-text, what every app got), and in another module against the fix; the four scenes, three runs of 4 seconds, with the Go heap's live objects; the numbers in `docs/PERFORMANCE.md` and SPEC D39.
5. SPEC D39 and the license table, NOTICE, `GLUTTER.md`, `README.md` (a "Fixed (1.21.2)" line under 1.21), `docs/MANUAL-CHECKS.md` § 75.1.
**Tests:** `docs`: `TestAnotherModuleBuildsWithGlutter` (every system that this machine builds for; one pattern: `-run AnotherModuleBuildsWithGlutter`), `TestGoBlocksCompile`. `errcheck`: the case "a copy of another module is not checked, and its errors come from outside" of `TestRules`. The text tests of `internal/text` (`TestOpeningAVariableFontKeepsLittle` and the others) unchanged. **Display, browser, Wine and emulator tests:** the whole suites of rule 8, since every text of every platform goes through the moved packages: `examples.TestEveryExampleDrawsItsFirstFrameUnderWine`, the browser tests of `./examples`, and the Android suite run the examples on each platform.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 75.1.
**Done when:** the default "Done when". Release **1.21.2** (`v1.21.2` on the commit of `step-75.1`), and M75 is published.

## M76: The issue of M75 on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It has the tests of a fixed issue for the platforms that only a Mac runs (SPEC §17). M75 is published first, so the Mac has the fix and the test.

### 76.1 Another module builds with Glutter, on macOS and for iOS

**Goal:** a program in another module builds and runs Glutter on macOS and in the iOS Simulator, as `docs.TestAnotherModuleBuildsWithGlutter` showed for the other systems.
**Why:** the fix is a change of the module that every system builds; the Linux machine built the module of another program for linux, windows, js/wasm, android and darwin (built, not run), and ran the counter's tests there, but iOS builds only with the clang of Xcode, and only a Mac runs the apps.
**Read:** step 75.1 and its entry in `docs/IMPLEMENTED.md`; `docs/consumer_test.go`; `internal/iostool` (`CheckXcode`, `Env`), as `cmd/glutter-gen/internal/errcheck` uses them for its iOS pass; `cmd/glutter-ios` and `cmd/glutter-macos`.
**Tasks:**
1. In `docs/consumer_test.go`, a subtest `ios-arm64` of `TestAnotherModuleBuildsWithGlutter` that builds and vets the module of another program for iOS with the environment of `iostool.Env` (skipped when `iostool.CheckXcode` finds no Xcode), as errcheck's iOS pass does.
2. `TestMacOSAnotherModuleBuildsWithGlutter` and `iostest.TestIOSAnotherModuleBuildsWithGlutter` (`glutter_ios`): in the module of another program (the helper of `docs/consumer_test.go`, moved where both can use it if needed), `go run github.com/rm4n0s/glutter/cmd/glutter-macos build` and `glutter-ios build` of its counter, then start each (the macOS app, and the app in the Simulator) and wait for its first frame, as the runners of step 61.1 do.
3. Run `go test -run AnotherModuleBuildsWithGlutter -v -count=1 ./docs` and the two runners, and the checks "On a Mac". Fix the test if the test is wrong; if the module does not build or run there, it is the issue there: fix it in the library, with a version.
4. Record the answers of the Mac in section 75.1 of `docs/MANUAL-CHECKS.md`; SPEC §17 names the issue's macOS and iOS runners.
**Tests:** `docs.TestAnotherModuleBuildsWithGlutter` with `ios-arm64`. **macOS:** `TestMacOSAnotherModuleBuildsWithGlutter`. **Simulator tests:** `iostest.TestIOSAnotherModuleBuildsWithGlutter`. The checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac", and the tests pass there. No version unless the library changes.

## M77: Web apps in Firefox on Android (1.22)

This milestone is for the Linux machine. On 2026-12-07 the owner asked why wasm apps in Firefox on Android are slow, especially when they scroll. Measured first (step 77.1): in Chrome and Firefox on the emulator and in Chromium and Firefox on this machine's GPU at a phone's size and pixel ratio, Firefox draws as Chromium does with WebGL 2; what a phone does differently is its pixel ratio. At 2.625 a list that scrolls by 7 logical pixels moves 18.375 device pixels, and `gpu.FindScroll` moves the kept frame only by whole pixels, so every row is drawn again at every frame; that full redraw costs `gles` (and `webgl`, the renderer of a browser without WebGPU, such as Firefox for Android) twice what it costs the explicit renderer (WebGPU, which Chrome on Android has): 3.4 to 3.7 ms of CPU a frame against 1.7 to 1.8 natively, and several times that in WebAssembly on a phone. The owner's choices of 2026-12-07: the browsers' first-run screens are answered with their data choices off (Firefox's Terms of Use accepted in the test emulator), and a viewport paints its content at whole device pixels, as browsers do (a deviation from Flutter). M76, before it, is the Mac's and does not wait for it.

### 77.1 The web measured as a phone runs it

**Goal:** the 2D comparison runs in the browsers of the Android emulator, and on this machine's GPU at a phone's size and pixel ratio, and the scroll of the benchmark can move by a step that is or is not a whole number of device pixels; what makes Firefox on Android slow is written down.
**Why:** the owner's report; `benchmarks/ui/web.sh` measures desktop Chromium at a pixel ratio of 1 only, where a scroll of 7 pixels is whole.
**Read:** `benchmarks/README.md`; `benchmarks/ui/web/main.go`, `benchmarks/ui/android/main.go`; `internal/webtest` (`Server`), `internal/androidtest`; `internal/gpu/scroll.go`.
**Tasks:** (done in the step) `benchmarks/ui/androidweb`: the emulator's browsers (Chrome, and Firefox from an APK that `APKS` names; their first-run screens answered as the owner chose, `firstrun.go`), the page served on the host and reached as `http://localhost` through `adb reverse`; `DESKTOP=1` runs Chromium and Firefox on a headless sway whose output is 1080x2400 at a pixel ratio of 2.625. `GLUTTER_BENCH_STEP` in `benchmarks/ui/glutter` (7 by default). The numbers and the two causes in `docs/PERFORMANCE.md` ("Firefox on Android", step 77.1), a paragraph in `docs/BENCHMARKS.md`, the driver in `benchmarks/README.md`.
**Tests:** `benchmarks/ui/glutter`: `TestStepFrom`. `benchmarks/ui/androidweb`: `TestParseNodes` (the elements of a screen from uiautomator's dump).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 77.2 `gles` and `webgl` draw a glyph from the glyph cache

**Goal:** a frame that draws many glyphs costs `gles` and `webgl` about what it costs the explicit renderer: the list that scrolls by 7 logical pixels at a pixel ratio of 2.625 (natively, `GLUTTER_RENDERER=gles`) within 20% of `vulkan`'s CPU time a frame, from twice.
**Why:** step 77.1: each glyph of `gles` is a path mask of its own, with a paint interned through a map whose key is a `gpu.PaintSpec` of floats (20% of the frame) and a draw call of its own (13%); the explicit renderer draws a glyph from `gpu.MaskCache.Glyph` with the plain spec and puts the glyphs of one page of the atlas into one call.
**Read:** `internal/gpu/explicit/frame.go` (`drawGlyph`, `glyph`, `glyphClip`), `internal/gpu/gles` (`frameBuilder.command`, `shapeContext.pathMask`, `paintspec.go`, `scene.go`), `internal/gpu/maskcache.go`; SPEC §9.1.
**Tasks:**
1. `gles`: a command with a glyph (`gpu.Command.Ink`) under a rectangle clip is drawn from `MaskCache.Glyph` with the plain spec, as the explicit renderer does; the glyphs that follow each other on one page of the atlas, with one blend and one scissor, are one draw call.
2. `intern` keeps the last spec it gave, so that a run of commands with one paint hashes nothing (both renderers).
3. The pixels are the same: the goldens of `gles` and `webgl` unchanged, or changed only where the glyphs of a path mask and of the glyph cache differ, and those looked at.
**Tests:** `gles`: the glyphs of a paragraph are one draw call (`drawStats`), the frame of a text the same as before (golden), a glyph under a clip that is not a rectangle still drawn as a path mask. The display tests of `gles` (Linux, Android) and the browser tests of `webgl`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 77.3 A viewport paints its content at whole device pixels

**Goal:** a list that scrolls by any amount, on a phone, moves the pixels of the kept frame and draws only what came into view.
**Why:** step 77.1: `gpu.FindScroll` moves pixels by whole numbers only, and a phone almost never scrolls by one. The owner's choice of 2026-12-07: snap, as browsers do (Chrome snaps the offset of a scroller to device pixels), though Flutter does not.
**Read:** SPEC §12.10 (deviations), §9.1; `rendering/viewport.go` (`RenderViewportBase.Paint`), `rendering` `RenderShrinkWrappingViewport`, `internal/gpu/scroll.go`.
**Tasks:**
1. `RenderViewportBase` paints its slivers at the scroll offset rounded to a whole number of device pixels of its view, always, so that a list does not move when the scroll stops; a `// Deviation:` comment and a row in SPEC §12.10. *Changed while it was done:* the offset is rounded where the viewport lays its slivers out, not where it paints them (a pinned or floating sliver works its place out from the offset at layout, and would move by a fraction of a pixel against a paint offset that was rounded), so layout, paint and hit testing agree; `ScrollPosition.Pixels` keeps the exact offset.
2. The goldens of lists at an offset that is not a whole device pixel, looked at.
3. The benchmark's list at a pixel ratio of 2.625 and a step of 7 costs what it costs at a step of 8.
**Tests:** `rendering`: the paint offset of a viewport at offsets and pixel ratios (table: whole, half, 2.625 and 2.75); a hit test at a fractional offset finds the child that is drawn there within half a device pixel. `gpu`: `FindScroll` finds the scroll of two frames of a list at a pixel ratio of 2.625. The display tests (Wayland, X11), Wine, the browser tests, the emulator.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 77.3: a list in Firefox and Chrome on a real phone (the scroll of `examples/scrolling`).
**Done when:** the default "Done when".

### 77.4 Firefox on Android measured again, and 1.22

**Goal:** the numbers of step 77.1 again on the final code; release 1.22.
**Tasks:** `benchmarks/ui/androidweb` on the emulator (Chrome and Firefox) and `DESKTOP=1` (Chromium and Firefox at 2.625), the steps 7 and 8, natively `gles` and `vulkan` at 2.625; the 2D comparison of `docs/BENCHMARKS.md` on Linux for 1.21.2 and the tip (no regression); `docs/BENCHMARKS.md`, `docs/PERFORMANCE.md`, `README.md` ("What is new in 1.22").
**Tests:** none new; every suite of rule 8.
**Proof:** none. **Manual checks:** none new.
**Done when:** the default "Done when". Release **1.22** (`v1.22.0` on the commit of `step-77.4`), and M77 is published.

## M78: MP3 and Ogg Vorbis (1.23)

This milestone is for the Linux machine, after M77. On 2026-12-08 the owner asked for MP3 and Ogg support. SPEC §28.3 said until now that an app decodes other codecs than WAV itself; this milestone changes that decision (a new D-row in SPEC §2, and §28.3). The choices taken (the recommended ones): both decoders are plain Go in Glutter, ported, not dependencies (`CLAUDE.md` allows no new one): MP3 from dr_mp3 of dr_libs (public domain or MIT No Attribution; itself derived from minimp3, CC0), Ogg Vorbis from stb_vorbis (public domain or MIT), the decoders that SDL_mixer uses, so that SDL 3 stays the reference of `audio` (D32). They run on every platform, the web included: a browser's `decodeAudioData` answers through a promise, which the UI goroutine never waits for (SPEC §23.3), and the same decoder everywhere gives the same samples everywhere. Ogg Opus is not in this milestone (a stream of it is refused with its own tag, and is a milestone of its own if it is wanted). M79, after it, is the Mac's.

### 78.1 Decoders that stream, and a stream that plays them

**Goal:** a decoded sound plays without being held whole in memory: three minutes of stereo music at 44.1 kHz is 63 MB of float32, too much for a phone or a page.
**Why:** `audio/wav` gives the whole file as `[]float32`; MP3 and Ogg files are mostly music, which is long.
**Read:** SPEC §28.3; `audio/stream.go`, `audio/device.go`, `audio/wav/wav.go`; SDL 3's `SDL_AudioStream` (`reference/sdl`, `src/audio/SDL_audiocvt.c`: `SDL_PutAudioStreamData` and its callback).
**Tasks:**
1. `audio.Decoder`, an interface: `Format() Format`, `Read(out []float32) (frames int, err error)` (whole frames, `io.EOF` at the end), `Seek(frame int64) error`, `Frames() int64` (-1 when not known), `Close() error`.
2. `Device.Play(dec Decoder, opts PlayOpts) *Stream`: a stream that a goroutine of its own fills from the decoder a little ahead of the device (a quarter of a second by default, `PlayOpts.Ahead`), with `PlayOpts.Loop` (from frame 0 again, or from `PlayOpts.LoopStart`), and the gain and speed of any stream; `Stream.Close` stops the goroutine and closes the decoder. The decoder's errors go to `PlayOpts.OnError` on the UI thread, through `errors.Async` (CLAUDE.md, "Goroutines"). A steady playback allocates nothing.
3. `audio/wav`: `NewDecoder(r io.ReadSeeker) (*Decoder, error)`, which reads the samples as it is asked for them; `Decode` and `DecodeBytes` stay as they are. *Changed while it was done:* `Seek` is `SeekFrame` (`go vet` takes a method named `Seek` for `io.Seeker`'s), and `NewDecoder` takes a `ctx` first, as everything that does I/O (CLAUDE.md); 78.2 and 78.3 follow both.
4. SPEC §28.3: the interface, `Play`, the goroutine, and the errors with their tags and routes.
**Tests:** `audio`: a decoder of a sine of known frames played into the fake device (`gluttertest`'s `Tester.Audio()`): every frame arrives in order, a loop has no gap and no repeated frame at the seam, `Close` ends the goroutine (a leak test), an error of the decoder reaches `OnError` with its route; `AllocsPerRun` of a steady fill is 0. `wav`: the decoder and `DecodeBytes` give the same samples for every file of its tests, and `Seek` lands on the frame asked for.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 78.2 `audio/mp3`

**Goal:** an MP3 file decodes to the samples that a reference decoder gives, as a whole (`Decode`, `DecodeBytes`) or as an `audio.Decoder`.
**Why:** the owner's request.
**Read:** `reference/dr_libs/dr_mp3.h` (fetched by `scripts/fetch-reference.sh`, pinned to a commit; add it there with its license); SDL_mixer's use of it, for the choices (`reference/sdl_mixer`, `src/codecs/music_mp3.c` or its decoder of the same name, if fetched); `internal/meshopt` (how a ported C library is laid out and credited).
**Tasks:**
1. `scripts/fetch-reference.sh` fetches dr_libs at a pinned commit; `third_party/dr_libs/LICENSE` and a NOTICE entry; each ported file says that it comes from `dr_mp3.h` and that it is changed.
2. `audio/mp3`, plain Go: MPEG-1, 2 and 2.5, Layers I, II and III (as dr_mp3 decodes them), mono and stereo (joint, intensity and mid-side), every bit rate with the free format, CRC skipped; the frames found by their sync words, an ID3v2 tag at the start and an ID3v1 or APE tag at the end skipped; the Xing or Info header with LAME's encoder delay and padding, so that the samples are exactly those that were encoded (gapless); `Frames` from that header or -1; `Seek` by scanning the frames from the nearest one before (a table of frame offsets made as it goes), with the decoder's reservoir warmed by the frames before the one asked for, as dr_mp3 does.
3. `Decode(ctx, r)`, `DecodeBytes(data)` into an `Audio` (as `audio/wav`'s, with the bit rate and the MPEG version and layer), and `NewDecoder(r io.ReadSeeker)`; the errors `MP3Invalid` (with a `reason`) and `MP3ReadFailed`, each with a route test; a file that lies (a frame length past the end, a header that changes the rate in the middle) ends where it can be read, as dr_mp3 does, and never panics. *Changed while it was done:* as 78.1 said, `NewDecoder` takes a `ctx` and the seek is `SeekFrame`; the decoder has `audio/wav`'s two other tags, `MP3SeekOutOfRange` and `MP3CloseFailed`; the seek table has a mark every 4 frames (SPEC §28.3, "Decided in step 78.2").
4. Test files in `audio/mp3/testdata`: short sounds made from numbers (sines, a sweep, noise, silence; no recording of anyone), encoded by `ffmpeg` with LAME at several rates and modes (CBR 32 to 320 kbit/s, VBR, mono, joint stereo, 8 to 48 kHz, MPEG-2 and 2.5, a Layer II file), with the PCM that `ffmpeg`'s own decoder gives each; `go generate ./audio/mp3` remakes them with the command in a comment and fails with `MP3GenFFmpegMissing` without `ffmpeg`. The files are a few hundred KB in all. *Changed while it was done:* the reference PCM comes from ffmpeg's float decoders, named (ffmpeg's default for Layer II is its decoder of 16-bit samples, which alone is past the limit); Layer I frames are written by the generator (ffmpeg has no Layer I encoder), and two files have intensity stereo set afterwards, without a reference (ffmpeg and dr_mp3 do not agree on such frames); the silence has no reference (its samples are checked to be 0). About 600 KB.
**Tests:** `mp3`: each test file against `ffmpeg`'s PCM within the tolerance of the standard's "full accuracy" test (ISO/IEC 11172-4: an RMS difference under 2^-15 / sqrt(12) of full scale, no sample off by more than 2^-14), table-driven; the gapless files have exactly the frames that were encoded; `Seek` to 20 frames of each file gives what `Decode` gives from there; the decoder and `Decode` agree; truncated and corrupted files (a fuzz test, `FuzzDecode`, seeded with the test files) never panic and end with `MP3Invalid` or the samples before the damage; the route of each tag. A benchmark: seconds of sound decoded per second of CPU, natively and under Node (`scripts/test-wasm.sh -bench`).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 78.3 `audio/ogg`: Ogg Vorbis

**Goal:** an Ogg Vorbis file decodes to the samples that a reference decoder gives, as a whole or as an `audio.Decoder`.
**Why:** the owner's request; most `.ogg` files are Vorbis (games use it for music and effects).
**Read:** `reference/stb/stb_vorbis.c` (fetched by `scripts/fetch-reference.sh`, pinned; add it with its license); the Vorbis I specification (xiph.org, for the names of the parts) and RFC 3533 (Ogg).
**Tasks:**
1. `scripts/fetch-reference.sh` fetches stb at a pinned commit; `third_party/stb/LICENSE` and a NOTICE entry; each ported file says that it comes from `stb_vorbis.c` and that it is changed.
2. `audio/ogg`, plain Go: Ogg pages (capture pattern, the CRC checked, lacing, packets across pages, continued and lost pages), the first logical stream that is Vorbis (a file with an Opus or a FLAC stream and no Vorbis one fails with `OggCodecUnsupported`, which names the codec), the three headers of Vorbis I (codebooks with their lookup types 1 and 2, floors 0 and 1, residues 0, 1 and 2, mappings with coupling, modes), the inverse MDCT and the windows, 1 to 8 channels in Vorbis's order turned into SDL's; chained streams (a new rate or channel count ends the first: `Decode` reads the first chain, the decoder reports the change with `OggFormatChanged`); `Frames` from the granule position of the last page (read with a seek to the end when the reader seeks) or -1; `Seek` by bisection on the granule positions of the pages, as stb_vorbis does, then decoding to the frame asked for. The comment header's tags (`TITLE`, `ARTIST`, `LOOPSTART` and `LOOPLENGTH`, which games use for a music's loop) in `Audio.Tags` and `Decoder.Tags()`. *Changed while it was done:* floor 0 is refused with `OggCodecUnsupported` and the codec `Vorbis floor 0`, as stb_vorbis refuses it (no current encoder writes it); 3 and 5 channels become 5.1 with silent channels, because SDL has no layout of 3 or 5 channels with a center; the frames before the start that the first granule position gives are dropped, as the specification says; residue type 0 decodes every partition, where stb adds only the first (SPEC §28.3, "Decided in step 78.3").
3. `Decode(ctx, r)`, `DecodeBytes(data)`, `NewDecoder(r io.ReadSeeker)`; the errors `OggInvalid` (with a `reason`), `OggReadFailed`, `OggCodecUnsupported`, `OggFormatChanged`, each with a route test; never a panic on a file that lies. *Changed while it was done:* as in 78.2, `NewDecoder` takes a `ctx`, the seek is `SeekFrame`, and the decoder has the two other tags of the decoders, `OggSeekOutOfRange` and `OggCloseFailed`.
4. Test files in `audio/ogg/testdata`, made as those of 78.2 (sounds from numbers, `ffmpeg` with libvorbis at qualities -1 to 10, mono to 5.1, 8 to 96 kHz, a chained file, a file with `LOOPSTART`), with `ffmpeg`'s PCM; `go generate ./audio/ogg` remakes them (`OggGenFFmpegMissing` without it). *Changed while it was done:* 1 to 8 channels; the links of the chained files get serial numbers of their own (RFC 3533; ffmpeg's bit-exact files all have the same one); a file of 40 seconds, larger than the 128 KB the reader keeps, so that the seeks seek; ffmpeg's frame counts are not the reference (it gives a whole last packet for some files and ends early for others): the frames are compared with those that were encoded, and the samples with ffmpeg's where both have them. About 1 MB.
**Tests:** `ogg`: each file against `ffmpeg`'s PCM within 2^-14 of full scale for every sample (Vorbis decoders differ only by the rounding of floats), table-driven; the frames of each file exactly; the 5.1 file's channels in SDL's order; `Seek` against `Decode`; the decoder and `Decode` agree; the chained file; the tags; `FuzzDecode` seeded with the test files; a page with a bad CRC is skipped as stb_vorbis skips it; the route of each tag. A benchmark as in 78.2.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 78.4 MP3 and Ogg on every platform

**Goal:** an MP3 and an Ogg file play on every platform this machine runs, through the platform's audio, with the samples that the decoders give.
**Why:** the decoders are plain Go, but the playback of 78.1 runs a goroutine against each platform's audio thread, and WebAssembly and the emulator are the slow ones (SPEC §17: what is fixed or added is tested on every platform).
**Read:** the audio tests of step 31.5 and 31.6 (`internal/platform/linux/pulse`, `internal/platform/windows/wasapi`, `internal/androidtest` `TestAudio`, `internal/platform/web/audiotest`), `examples/dev/android-audio`, `examples/game3d` (its WAV assets).
**Tasks:**
1. The playback tests of each platform, with one pattern for all (`-run PlaysAnMP3AndAnOgg`): a sine of 440 Hz in an MP3 and in an Ogg file, played with `Device.Play`, recorded from the sink's monitor (Linux, under `scripts/headless-audio.sh`; Windows under Wine, `winepulse` to the same server) or from the page's recording (Chromium, `audiotest`) or from the emulator's audio (`glutter-37-audio`), with the frequency and the level of the recording checked, and no gap longer than a quantum. *Changed while it was done:* the files, the run and the checks are one reproduction, `internal/codecplay`, with its app `examples/dev/codecplay`; the emulator sends its sound to a null device, so its test checks the app's report (the tone of what the decoder gave, every frame, no moment with nothing queued, three seconds of playing) and not a recording; the run in Chromium found that a stream that resamples kept a frame queued after its flush for ever, fixed in `internal/audiocvt` as SDL does it (SPEC §28.3, "Decided in step 78.4").
2. `examples/game3d` plays its music from an Ogg file (made by `internal/genassets` from numbers as its WAV files are, then encoded with `ffmpeg`, which `go generate ./examples/game3d` needs from now on; the WAV of the music goes), so that an example uses a decoder on every platform; its test of the level's memory and frames is run again.
3. The speed of the decoders under Node and on the emulator, and the CPU time of a steady playback, in `docs/PERFORMANCE.md`; a decoder that is slower than four times real time under Node is made faster in this step.
**Tests:** the tests of task 1 on Linux (PulseAudio and ALSA), Windows (Wine), the web (Chromium; Firefox has no recording of a page's audio in its test), and the emulator; `examples/game3d`'s tests.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 78.4: `examples/game3d`'s music on a Windows PC, an Android phone and a phone's browser.
**Done when:** the default "Done when".

### 78.5 `examples/audioplayer`: a player that shows the sound

**Goal:** an example app that plays MP3, Ogg and WAV files and draws the sound as it plays with Glutter's animation: the wave of the track with a playhead that moves, bars of the spectrum that rise and fall with the music, and the shape of the wave at the playhead, on every platform.
**Why:** the owner's request (2026-12-08): an example that shows that audio works, with the sound drawn and animated. It is the first example that puts the decoders, `Device.Play` and the animation framework together, and the test of a steady frame that draws from audio as it plays.
**Read:** `examples/game3d` (assets made from numbers by `internal/genassets` with `go generate`), `examples/custompaint` and `examples/animations` (`CustomPainter`, `AnimationController`, `Ticker`), `audio/play.go` and `audio/stream.go`, `desktop.OpenFiles` (`desktop/file_chooser.go`), Flutter's `widgets/ticker_provider.dart` and `animation/animation_controller.dart`, `material/animated_icons`.
**Tasks:**
1. `audio`: what a player needs from a stream that plays a decoder. `Stream.Position() int64` is the frame of the decoder that the device plays now: counted where the device takes the stream's samples, on the audio thread, with an atomic, less what the platform's buffer still holds where the backend knows it; it follows a loop back to `LoopStart`. `PlayOpts.StartFrame` is the frame that the stream starts at (`Play` seeks the decoder there first; an error of that seek goes to `OnError` like any other error of the decoder). A seek of the player closes the stream and plays a new decoder from the frame, so no seek of a stream that plays is added. The fake device of `gluttertest` counts the position as the test takes frames. SPEC §28.3, "Decided in step 78.5"; the API conventions check and the docs of the new names.
2. `examples/audioplayer` (public packages only, imports `material`, `audio`, `audio/mp3`, `audio/ogg`, `audio/wav`, `desktop`):
   - **Tracks:** three of its own, made from numbers by `examples/audioplayer/internal/gentracks` (a tune of about 30 seconds: a melody over chords with a bass line and a drum pattern, synthesized, CC0), encoded by `ffmpeg` as an MP3, an Ogg file with `TITLE`, `ARTIST`, `LOOPSTART` and `LOOPLENGTH`, and a WAV, by `go generate ./examples/audioplayer` (it fails with a tag of its own without `ffmpeg`); they are embedded. "Open…" plays a file that `desktop.OpenFiles` returns where the platform has a file chooser, the kind found from its first bytes (`ID3` or a frame sync, `OggS`, `RIFF`); a file that is none of them, or that its decoder refuses, shows the decoder's error in a `SnackBar`.
   - **The wave:** the whole track as a bar for each column of pixels (the smallest and the largest sample of its frames, computed once on a goroutine with `State.GoErr` from a second decoder, and shown as it comes), drawn by a `CustomPainter`: the part played in the theme's primary color, the rest dimmed, and the playhead. A tap or a drag on it seeks.
   - **The spectrum:** 48 bars on a logarithmic scale of frequencies from 40 Hz to 16 kHz, from an FFT (plain Go in the example, a Hann window of 2,048 frames at the playhead, of the samples that the example keeps of what it gave the stream); each bar rises at once and falls at a rate of its own over the time between frames, with a peak mark that holds for half a second and then falls, as a level meter does. A `SegmentedButton` changes the view to the oscilloscope: the wave of the last 20 ms at the playhead, drawn as a path, steadied on a rising zero crossing so that a tone stands still.
   - **Controls:** play and pause with `AnimatedIcon` (`AnimatedIcons.play_pause`, driven by an `AnimationController`), the time played and the length, a loop button that uses an Ogg file's `LOOPSTART` and `LOOPLENGTH` when it has them (and the whole track when it has not), a volume slider (`Stream.SetGain`), the list of tracks with the one that plays marked, and the next track when one ends.
   - **Frames:** a `Ticker` repaints the wave, the spectrum and the time from `Stream.Position()` while the sound plays, and stops when it is paused, so an idle player draws no frame. A steady frame allocates nothing (the FFT, the bars and the paths use buffers of their own).
3. It runs on Linux (Wayland and X11), Windows (`glutter-windows`), the web (`glutter-web`, which serves the tracks with the app) and Android (`glutter-android`); it is added to the lists of `examples/examples_test.go` (the first frame under Wine, the build for the web and for Android, the size of the program) and to the examples of `README.md`.
*Changed while it was done:* the backends do not say how much their buffers hold, so `Stream.Position` is the frame that the device took (10 to 40 ms before it is heard); Material has no `AnimatedIcon`, so play and pause change with an `AnimatedSwitcher`; "Open…" works where `desktop.OpenFiles` does (Linux, Windows, macOS), and the web and Android show its error; `examples/examples_test.go` finds the examples by their folders, so the player is in its tests with no list to change; the WAV track is 6 s of 22 kHz mono to keep the program small (SPEC §28.3, "Decided in step 78.5").
**Tests:**
- `audio`: `Stream.Position` with the fake device: it advances with the frames that the device takes, follows a loop, and starts at `StartFrame`; the route of a decoder's error from the seek to `StartFrame`.
- `examples/audioplayer`: widget tests with the fake audio of `gluttertest` (the playhead follows the frames that the fake device takes; a tap on the wave seeks; play and pause pause the device and stop the ticker; the loop button plays from `LOOPSTART`; the next track starts at the end; a file that is not audio shows its error); the FFT against a direct DFT, table-driven; the spectrum of a sine of 1 kHz puts its largest bar in the band of 1 kHz; golden images of the player at a set position in both views (the wave of a known track, and the bars of a known tone); a steady frame allocates nothing (as `examples/game3d`'s test does it); a memory test (`internal/leaktest`: play, seek and change tracks for a while, and the live heap stays flat); the error routes of `gentracks`.
- The display test of the example on Linux, the first frame under Wine, the web build in Chromium, and the Android build, as for the other examples.
**Proof:** screenshots of the player as it plays on Linux, under Wine, in Chromium and on the emulator, in both views (`docs/implemented-proof-images/78.5/`).
**Manual checks:** `docs/MANUAL-CHECKS.md` § 78.5: the player on a Windows PC, an Android phone and a phone's browser: the sound heard, the bars moving with it, a seek by a drag on the wave, and a file opened with "Open…".
**Done when:** the default "Done when".

### 78.6 The codecs documented, and 1.23

**Goal:** release 1.23 with the codecs.
**Tasks:** `docs/GUIDE.md` (§21 "Audio": playing an MP3 or an Ogg file, a loop with `LOOPSTART`, a sound effect decoded whole with `DecodeBytes`, the position of a stream for a player, with `examples/audioplayer` as the example), `README.md` ("What is new in 1.23", with a screenshot of the player), SPEC §28.3 and its D-row with the speeds and the memory of 78.4.
**Tests:** none new; every suite of rule 8.
**Proof:** none. **Manual checks:** none new.
**Done when:** the default "Done when". Release **1.23** (`v1.23.0` on the commit of `step-78.6`), and M78 is published.

## M79: MP3 and Ogg on the Mac

This milestone is for the agent on the owner's Mac (Apple silicon; rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. M78 is published first.

### 79.1 MP3 and Ogg play on macOS and in the iOS Simulator

**Goal:** the playback test of step 78.4 (`-run PlaysAnMP3AndAnOgg`) passes on macOS and in the Simulator, through their audio backends.
**Why:** the decoders and `Device.Play` are plain Go that the Linux machine tested on Linux, Windows, the web and Android; macOS's and iOS's audio, and arm64's floats (a fused multiply-add can move a sample by a unit in the last place, as step 74.1 found in `vecmath`), only a Mac runs.
**Read:** step 78.4 and its entry in `docs/IMPLEMENTED.md`; its Linux and Android tests; the audio backend and tests of macOS and iOS (their step of M31's port to the Mac).
**Tasks:**
1. `TestMacOSPlaysAnMP3AndAnOgg` and `iostest.TestIOSPlaysAnMP3AndAnOgg`, as the Android test does it (the recording of the Simulator's output, or of a loopback device on macOS, as the audio tests there do).
2. The unit tests of `audio/mp3` and `audio/ogg` on arm64: if a sample is off the reference by more than the tolerance there, find whether a fused multiply-add is the cause (`float64()` of each product, as step 74.1 did) and fix the decoder, with a version.
3. `examples/audioplayer` (step 78.5) on macOS and in the Simulator: it plays its tracks and draws the wave and the spectrum; a screenshot of each in `docs/implemented-proof-images/79.1/`.
4. Record the results in `docs/MANUAL-CHECKS.md` § 78.4 and § 78.5.
**Tests:** the two tests, and the checks "On a Mac" of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac". No version unless the library changes.

## M80: Settings and app folders (1.24)

The milestones of the Linux machine come first (M80 to M84) and the Mac's after them (M85 to M88), so that neither agent waits for the other in the middle (the owner's choice, 2026-12-08). The Linux agent publishes each of its milestones and stops at M85; the Mac's agent then does M85 to M88 in order.

This milestone is for the Linux machine, after M79 (the Mac's). On 2026-12-08 the owner asked for what Flutter's two most used plugins give, `shared_preferences` and `path_provider`, which every app of the owner wrote for itself. Their API names and behavior are ported from flutter/packages (BSD-3-Clause, `reference/flutter_packages`, fetched by `scripts/fetch-reference.sh` as `cupertino_icons` is), so a Flutter developer finds them; their doc comments end with `// shared_preferences: <file> <Name>` and `// path_provider: <file> <Name>`, which `glutter-gen apicheck` accepts as it accepts `flutter_svg`'s. The data of each platform stays where Flutter's plugin of that platform keeps it, so that an app ported from Flutter finds the settings its users already have. macOS and iOS are M85, the Mac's, after the Linux milestones.

### 80.1 `pathprovider`: the folders of an app

**Goal:** `pathprovider.Of(bc)` (and `pathprovider.ForApp(appID)` for code without a `BuildContext`) gives the folders of path_provider on every platform this machine runs.
**Why:** an app needs a place for its files, its cache and its settings that the platform expects.
**Read:** `reference/flutter_packages/packages/path_provider` (the platform interface and `path_provider_linux`, `_windows`, `_android`); the XDG Base Directory specification; SPEC §6 (platforms), §24 (Android), §25 (Windows); `desktop/` (how a service reaches the platform through the binding).
**Tasks:**
1. The API, with path_provider's names: `TemporaryDirectory`, `ApplicationSupportDirectory`, `ApplicationDocumentsDirectory`, `ApplicationCacheDirectory`, `DownloadsDirectory`, `LibraryDirectory` (Apple only), `ExternalStorageDirectory` and `ExternalCacheDirectories` (Android only); each takes a `ctx` and returns the path or an error. A folder that the platform has not is `PathUnavailable` (with the folder and the platform); one that cannot be made is `PathCreateFailed`.
2. Linux: XDG (`XDG_DATA_HOME`, `XDG_CACHE_HOME`, `XDG_DOWNLOAD_DIR` of `user-dirs.dirs`), each with the app's id (`RunAppOpts.AppID`) as `path_provider_linux` makes it, created when asked for. Windows: the known folders (`SHGetKnownFolderPath` through `win32`: RoamingAppData, LocalAppData, Documents, Downloads) with the company and product of the executable's version resource as `path_provider_windows` does, else the app's id. Android: `Context.getFilesDir`, `getCacheDir`, `getExternalFilesDir` through the Java embedding (a method of its own, the `classes.dex` made again). The web: `PathUnavailable` for every folder (a page has no file system; `prefs` of 80.2 is how a page keeps data).
3. `gluttertest`: `Tester.Paths()` gives folders under the test's temporary directory.
**Tests:** `pathprovider`: the folders from tables of environments (XDG set, not set, relative values ignored as the specification says), the error routes; Wine: the known folders of the test prefix; the emulator: each folder exists and is writable by the app (`TestAndroidPathProviderFolders`); Node: every folder is `PathUnavailable`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 80.2 `prefs`: the settings of an app

**Goal:** `prefs.Async(bc)` (shared_preferences' `SharedPreferencesAsync`) and `prefs.WithCache(ctx, bc, opts)` (`SharedPreferencesWithCache`) keep booleans, integers, floats, strings and lists of strings, on every platform this machine runs, where Flutter's plugin keeps them.
**Why:** the owner's apps each keep their settings their own way.
**Read:** `reference/flutter_packages/packages/shared_preferences` (the platform interface, `shared_preferences_linux`, `_windows`, `_android`, `_web`); step 80.1.
**Tasks:**
1. The API, with shared_preferences' names and its `allowList` option; every call takes a `ctx`; `WithCache` reads everything once and answers from memory, writing through.
2. Linux and Windows: a JSON file, `shared_preferences.json` in the folder of `ApplicationSupportDirectory`, as `shared_preferences_linux` and `_windows` write it (the same keys, the same JSON of each type), written to a temporary file in the same folder and renamed over the old one, so that a crash never leaves half a file; an unreadable file is `PrefsCorrupt` with its path, and the next write replaces it. Two processes of one app write in turn: the file is read again before each write (shared_preferences does not lock either; the documentation says so).
3. Android: `android.content.SharedPreferences` through the Java embedding, under the name and the key prefix of `shared_preferences_android`'s legacy store, so that a Flutter app's data is read. The web: `localStorage`, with the `flutter.` prefix and the JSON encoding of `shared_preferences_web`; when the browser refuses (private mode, a full quota) `PrefsUnavailable`.
4. `gluttertest`: `Tester.Prefs()` is in memory, with `SetMockInitialValues` as shared_preferences has it for tests.
**Tests:** `prefs`: each type through each store (table), the allow list, a write that fails half way leaves the old file (a test that fails the rename), a corrupt file, a file written by Flutter's plugin (a fixture made by hand from its source) is read; Wine; the emulator (`TestAndroidPrefsKeepAcrossARestart`: an app writes, is stopped, starts again and reads); Chromium and Firefox (`TestBrowserPrefs`, the page loaded twice); the error routes.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 80.3 Settings and folders documented, and 1.24

**Tasks:** `docs/GUIDE.md` (a section "Settings and files", with the Flutter code beside the Go), `README.md` ("What is new in 1.24"), SPEC (a section for both packages, with the place of the data on each platform, and a D-row for the choice to keep it where Flutter's plugins do).
**Tests:** none new; every suite of rule 8.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 80.3: on a Windows PC and an Android phone, a setting of `examples/todo` (which keeps its list with `prefs` from this step) is there after a restart.
**Done when:** the default "Done when". Release **1.24** (`v1.24.0` on the commit of `step-80.3`), and M80 is published.

## M81: Secrets and passwords (1.25)

This milestone is for the Linux machine, after M80. On 2026-12-08 the owner asked for the CRUD of usernames and passwords, kept where each system keeps secrets, and decided with the agent:
- the API is that of Flutter's `flutter_secure_storage` plugin (`juliansteenbakker/flutter_secure_storage`; its license is checked when `scripts/fetch-reference.sh` fetches it at a pinned release into `reference/flutter_secure_storage`, and kept in `third_party/flutter_secure_storage/LICENSE` with a NOTICE entry and a row of SPEC §20): strings by key, and a small layer of credentials (a service, a username and a password) over it for the CRUD;
- each system's own store, used the standard way, so that its tools show the items (Seahorse, KWallet's manager, Windows' Credential Manager, Keychain Access); not the formats that `flutter_secure_storage` wrote, which change between its versions;
- no secret ever falls back to a plain file: where the system has no store (a Linux session without a Secret Service, the web) the calls fail with `SecureStorageUnavailable`;
- on Windows, Credential Manager (not files encrypted with DPAPI);
- the web has no secure store (`PasswordCredential` is Chromium's only and fills login forms; a WebCrypto key kept by the page protects nothing from the page's own scripts), so a page gets `SecureStorageUnavailable`.

The package is `securestorage`; its doc comments end with `// flutter_secure_storage: <file> <Name>`, which `glutter-gen apicheck` is taught to accept. M86, after the Linux milestones, is the Mac's (the Keychain).

### 81.1 The API, the test store, and Linux's Secret Service

**Goal:** `securestorage.Of(bc)` (and `securestorage.ForApp(appID)` for code without a `BuildContext`) keeps secrets on the Linux desktop through the Secret Service, and in memory under `gluttertest`.
**Why:** an app that logs in to a service needs a place for the user's password or token that other users and a copied disk cannot read.
**Read:** `reference/flutter_secure_storage` (the app-facing package, its platform interface, and its Linux package, which uses libsecret); the Secret Service API specification (freedesktop.org: sessions, collections, items, prompts, the `default` alias, the encrypted session `dh-ietf1024-sha256-aes128-cbc-pkcs7`); `internal/dbus` and `desktop/` (how Glutter talks to D-Bus services); steps 80.1 and 80.2.
**Tasks:**
1. The reference: `scripts/fetch-reference.sh` fetches `flutter_secure_storage` at a pinned release; its license into `third_party` with a NOTICE entry and a row of SPEC §20; `apicheck` accepts `// flutter_secure_storage:`.
2. The API, with `flutter_secure_storage`'s names: `Write(ctx, key, value)`, `Read(ctx, key)` (the value, whether there is one, the error), `ContainsKey`, `Delete`, `ReadAll`, `DeleteAll`; and the credentials: `Credential{Service, Username, Password}`, `SaveCredential` (adds, or replaces the password of the same service and username), `ReadCredential(ctx, service, username)`, `Credentials(ctx, service)` (every username of a service, without reading the passwords until asked), `DeleteCredential`. The items of one app are kept apart from another's by its ID. Errors: `SecureStorageUnavailable` (no store), `SecureStorageLocked` (the user closed the prompt that unlocks the store), `SecureStorageFailed` (any other failure), with their routes; a value is never in an error's metadata or in a log.
3. Linux: the Secret Service over `internal/dbus` (godbus), with no C library: an encrypted session (Diffie-Hellman of RFC 2409's 1024-bit group, HKDF-SHA256 and AES-128-CBC, from the standard library), the `default` collection (made when there is none), the unlock prompt waited for until `ctx` ends, items with the attributes `application` (the app's ID) and `key` (and `service` and `username` for the credentials) and a label that a person can read. GNOME Keyring, KWallet from KDE Frameworks 5.97 (with its Secret Service on) and KeePassXC all provide it. Without the service on the session bus: `SecureStorageUnavailable`, whose message says what to install; in a Flatpak the app needs `--talk-name=org.freedesktop.secrets`, which the guide says.
4. `gluttertest`: `Tester.SecureStorage()` in memory, with a store that a test can make unavailable or locked.
**Tests:** `securestorage`: each call through the test store (table), the credentials over the keys, the error routes, no value in an error or a log (a test that logs every error of a failing store and searches the log); the Secret Service against a fake service on a private bus (the session's encryption both ways, a prompt, a locked collection, a missing collection, the service missing); with the build tag `glutter_secrets`, the real `gnome-keyring-daemon` on a private session bus with a temporary home, unlocked by the test (`-run SecureStorage`; it skips without the daemon: `sudo dnf install gnome-keyring` is asked for before the step starts, rule 7).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 81.2 Windows' Credential Manager and Android's Keystore

**Goal:** the same API on Windows and on Android, in each system's own store.
**Read:** step 81.1; `reference/flutter_secure_storage` (its Windows and Android packages); `CredWriteW`, `CredReadW`, `CredEnumerateW`, `CredDeleteW` and `CREDENTIALW`; Android's `KeyStore` (`AndroidKeyStore`), `KeyGenParameterSpec` and `Cipher` (AES/GCM/NoPadding); SPEC §24 and §25; `internal/androidtool` (the Java embedding, its `classes.dex` and the manifest).
**Tasks:**
1. Windows: generic credentials of Credential Manager through `win32` (`CRED_TYPE_GENERIC`, `CRED_PERSIST_LOCAL_MACHINE`), named `<app ID>/<key>` and, for a credential, with its username in `UserName`; a value over Credential Manager's 2,560 bytes fails with `SecureStorageFailed` and the reason; the Go mirror of `CREDENTIALW` with its layout test against mingw-w64's headers.
2. Android: a Java class of the embedding (operations of its own, answered through `Native.desktopResult` as step 80.1's) that keeps an AES-256-GCM key in the Android Keystore (hardware-backed where the phone has it; no user authentication asked) and the values encrypted with it, each with its own nonce, in the app's `SharedPreferences` file `glutter_secure_storage`; a value that cannot be decrypted (the key was lost, or a backup was restored on another phone) is reported as missing and removed; `glutter-android`'s manifest leaves that file out of the backups; the `classes.dex` made again.
**Tests:** Wine (`-run SecureStorage`): every call against Wine's Credential Manager, the limit of size, the routes; the emulator (`TestAndroidSecureStorageKeepsAcrossARestart`: an app writes and saves a credential, is stopped, starts again, reads them, updates, deletes; on Android 8 and 16); host-side tests of the Go side of both (the encoding of the operations, the names of the credentials).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 81.3 The web, `examples/passwords`, the documentation, and 1.25

**Tasks:**
1. The web: every call fails with `SecureStorageUnavailable` (no secret is kept by a page).
2. `examples/passwords`: a list of the user's accounts, with a service, a username and a password each, which the user adds, sees (the password hidden until asked), edits and deletes, kept with `securestorage`'s credentials; it says so when the system has no store.
3. `docs/GUIDE.md` (a section "Secrets and passwords", Flutter's code beside the Go), `README.md` ("What is new in 1.25"), SPEC (a section for the package: the store of each platform, what each protects from and what it does not, the errors; and a D-row for the decisions above).
**Tests:** Node and the browsers (`-run SecureStorage`): `SecureStorageUnavailable` for every call; `examples/passwords`' widget tests over the test store; every suite of rule 8.
**Proof:** a screenshot of `examples/passwords` on Linux.
**Manual checks:** `docs/MANUAL-CHECKS.md` § 81.3: on a GNOME desktop, a KDE desktop, a Windows PC and an Android phone, a password saved with `examples/passwords` is there after a restart and shows in the system's own tool (Seahorse, KWallet's manager, Credential Manager; Android has none).
**Done when:** the default "Done when". Release **1.25** (`v1.25.0` on the commit of `step-81.3`), and M81 is published.

## M82: Ogg Opus (1.26)

This milestone is for the Linux machine, after M81. On 2026-12-08 the owner asked for Opus after MP3 and Ogg Vorbis (M78). Opus is the codec of voice and of most new Ogg files; its decoder is ported from libopus (BSD-3-Clause, with the royalty-free patent licenses that come with it; `reference/opus`, fetched at a pinned release by `scripts/fetch-reference.sh`; `third_party/opus/LICENSE` and a NOTICE entry; each ported file says that it comes from libopus and that it is changed). Only the decoder, in floating point, as libopus builds it without `FIXED_POINT`; the encoder is not in Glutter. M87, after it, is the Mac's.

### 82.1 The CELT decoder

**Goal:** the CELT layer of Opus (music and wide bands) decodes as libopus decodes it.
**Read:** RFC 6716 (section 4.3), RFC 8251 (its updates); `reference/opus/celt` (`celt_decoder.c`, `bands.c`, `quant_bands.c`, `vq.c`, `cwrs.c`, `rate.c`, `entdec.c`, `mdct.c`, `kiss_fft.c`, `pitch.c`, `modes.c`, `static_modes_float.h`).
**Tasks:** `audio/internal/opus`, plain Go: the range decoder, the CELT mode tables (from `static_modes_float.h`, generated into `_gen.go` files by `glutter-gen opustables` from `reference/opus`, as the SDL tables are), the decoding of energy, the allocation, the PVQ bands, the inverse MDCT, the post filter, the de-emphasis, and the packet loss concealment of CELT. A frame allocates nothing.
**Tests:** the test vectors of RFC 8251 (`opus_testvectors-rfc8251`, fetched by `scripts/fetch-reference.sh`) that have only CELT packets (1, 7 and 11) pass `opus_compare`, ported into the test (its metric and threshold unchanged), in mono and in stereo; every CELT packet of the vectors that have them (also 8, 9 and 10, which have SILK or hybrid packets too; 12 has none) decodes to the encoder's final range (what a CELT frame reads depends on its bytes only); the concealment against libopus's samples (`go generate` builds libopus from `reference/opus`); table-driven; a benchmark. (Corrected in step 82.1: the plan had taken 8, 9, 10 and 12 for CELT-only vectors; step 82.2 runs all twelve through `opus_compare`.)
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 82.2 The SILK decoder and the hybrid mode

**Goal:** every Opus packet decodes: SILK (speech), CELT and both together.
**Read:** RFC 6716 (sections 4.2 and 4.5); `reference/opus/silk` (the decoder's files and the float tables), `reference/opus/src/opus_decoder.c`.
**Tasks:** SILK's decoding (LSF, LTP and LPC synthesis, the stereo prediction, the resampler of SILK to 48 kHz), the hybrid mode and the transitions between modes with their redundancy frames, the TOC byte and the frame packing (codes 0 to 3, padding), `Decoder.Decode(packet, out)` with the loss of a packet (`nil`), at 48 kHz with 1 or 2 channels.
**Tests:** all twelve test vectors of RFC 8251 pass `opus_compare`, mono and stereo; the transitions; a lost packet; `FuzzDecodePacket`; the error routes (`OpusPacketInvalid` with a `reason`).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 82.3 Ogg Opus in `audio/ogg`

**Goal:** `audio/ogg` decodes Ogg Opus files as it decodes Ogg Vorbis, through `Decode`, `DecodeBytes` and `NewDecoder`.
**Read:** RFC 7845 (Ogg Opus); step 78.3; `reference/opus` `src/opus_multistream_decoder.c`.
**Tasks:** `OpusHead` (the version, the pre-skip, the output gain, the channel mapping families 0, 1 and 255, the multistream decoding with its coupled streams up to 8 channels, in SDL's order), `OpusTags` into `Tags`, the granule positions at 48 kHz with the pre-skip and the end trimming, `Seek` by bisection with the 80 ms of pre-roll that RFC 7845 asks for; the output is 48 kHz (the device's stream resamples). An Opus stream no longer fails with `OggCodecUnsupported`.
**Tests:** files made by `ffmpeg` with libopus from numbers (`go generate ./audio/ogg`), mono, stereo, 5.1 and 7.1, 6 to 510 kbit/s, speech-like and music-like sounds, against libopus's PCM (`ffmpeg`'s libopus decoder) within `opus_compare`'s threshold; the exact frames with the pre-skip; `Seek` against `Decode`; chained Vorbis and Opus; `FuzzDecode`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 82.4 Opus on every platform, and 1.26

**Goal:** an Ogg Opus file plays on every platform this machine runs; release 1.26.
**Tasks:** the playback tests of step 78.4 with an Opus file (`-run PlaysAnOpus`); the speed of the decoder natively, under Node and on the emulator in `docs/PERFORMANCE.md` (a decoder slower than four times real time under Node is made faster in this step); `docs/GUIDE.md`, `README.md` ("What is new in 1.26"), SPEC §28.3.
**Tests:** the playback tests on Linux, Windows (Wine), Chromium and the emulator; every suite of rule 8.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when". Release **1.26** (`v1.26.0` on the commit of `step-82.4`), and M82 is published.

## M83: A web app that starts sooner and weighs less (1.27)

This milestone is for the Linux machine, after M82. On 2026-12-08 the owner asked for a web app that starts faster and downloads less: on a phone the first impression is the download and the start of `app.wasm`, before any frame (M77 made the frames cheaper). It also takes the gap that 1.21 left: WebGPU draws the scene of 2,000 texts at a quarter of WebGL 2's frames a second (139 against 509; `docs/PERFORMANCE.md`, "1.21 against 1.20").

### 83.1 What a web app downloads and does before its first frame

**Goal:** the size of each part of `app.wasm` and the time of each part of the start, measured, and the targets of M83 set from them.
**Read:** SPEC §23 (the web), §15 (the "Web" table); `cmd/glutter-web` (`build`, `perf`), `internal/webtool`, `internal/webtest/perf.go`, `scripts/perf-web.sh`, `examples/program_size_test.go`; step 77.1's `benchmarks/ui/androidweb`.
**Tasks:**
1. The size of `app.wasm` of the counter, the gallery and `game3d`, raw, gzip and brotli, by package (`go tool nm -size -sort size` of the wasm build, summed by package; the embedded files, fonts above all, apart), in a table of `docs/PERFORMANCE.md`.
2. The time from the request of the page to its first frame, cold and with the files in the cache, in desktop Chromium and Firefox and in the emulator's Chrome and Firefox (`benchmarks/ui/androidweb`, a mode `start`), split into the download, the compilation of the module, Go's `init` functions (the largest by name, from a CPU profile of the start under Node), the first build and layout, and the first frame.
3. From the numbers, the targets of 83.2 to 83.4, written into this file under each step before it starts (for example: the counter's `app.wasm` as brotli under a size, its first frame in the emulator's Firefox under a time).
**Tests:** `glutter-web perf` reports the parts of the start (a test of its report).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 83.2 Less to download

**Goal:** the targets of size that 83.1 set.
**Targets (set by step 83.1 from `docs/PERFORMANCE.md`, "What a web app downloads and does before its first frame"; `glutter-web size`):**
- the counter's `app.wasm`: at most 36 MB raw (42.8 MB in 83.1), 8.2 MB with gzip (9.65) and 5.8 MB with brotli (6.77);
- the gallery's: at most 11.0 MB with gzip (13.0) and 7.6 MB with brotli (8.8);
- the counter's web build links none of `net/http`, `crypto/tls` and `crypto/x509` (a test of `go list -deps` for js/wasm), and `cupertino` only when the app imports it; `encoding/json` stays (the errors package and `log/slog` import it) and so does `regexp` (the API of `services`' `FilteringTextInputFormatter` takes a `*regexp.Regexp`, as Flutter's takes a `RegExp`);
- the fonts are not all embedded: a font that the first frame does not draw (the Cupertino icons, the Material icons of an app that shows none) is not in `app.wasm`;
- a second visit downloads no byte of `app.wasm` and sends no request to revalidate it (hashed names, `Cache-Control: immutable`).
Brotli: Go's standard library has no brotli encoder and none is an allowed dependency. If `app.wasm.br` is to be written, how (an encoder in plain Go, or the `brotli` program when it is installed, which rule 7 asks the owner about) is decided in this step; gzip is always written.
**Tasks:** what 83.1 found is fixed where it is (the likely parts: tables built by `init` or kept by reflection, fonts that are embedded whole where a page could fetch them when a text needs them, the Material and Cupertino icon fonts, unused code that `go build` keeps); `glutter-web build` writes `app.wasm.br` and `app.wasm.gz` beside `app.wasm` and `glutter-web serve` sends them with `Content-Encoding` (and the guide says how to serve them from any server); the files get names with a hash of their contents, served with `Cache-Control: immutable`, so that a second visit downloads nothing. A tool that is not Go (such as binaryen's `wasm-opt`) is used only if `glutter-web build` works without it, and only after asking the owner (rule 7).
**Tests:** `examples/program_size_test.go` gets the web sizes, with a limit for each example a little above the new size; `webtool`: the compressed files and the hashed names; a browser test that the page loads from the compressed files.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 83.3 A first frame sooner

**Goal:** the targets of time that 83.1 set.
**Targets (set by step 83.1; desktop Chromium, headless, on this machine, with `glutter-web perf -loads 4`; the medians of three runs):**
- the counter with WebGPU: the first frame cold at most 1.6 s (2.05 s in 83.1) and warm at most 0.7 s (0.93 s): most of it is the WebGPU adapter and device (1.5 to 1.6 s cold, about 0.6 s warm), which the loader can ask for while `app.wasm` downloads and compiles, so that on a network it is hidden behind the download, and the framework can start before the device is there;
- the counter with WebGL 2: cold at most 2.0 s (2.52 s) and warm at most 0.45 s (0.44 s, kept);
- the gallery with WebGPU: cold at most 1.9 s (2.33 s) and warm at most 0.85 s (1.11 s);
- the emulator (`benchmarks/ui/androidweb`, `START=1`): the counter warm at most 1.5 s in Firefox (1.7 to 1.9 s, of which 0.8 to 1.0 s compiling the module, which 83.2 makes smaller) and in Chrome (1.5 to 2.0 s).
**Tasks:** `WebAssembly.instantiateStreaming` with the module downloading while the page loads (`<link rel="preload">`), the work of `init` that 83.1 found moved to when it is needed, the fonts of the first frame first and the others after it, and a first frame drawn as soon as the tree is built (no wait for what the frame does not show). Each change measured with 83.1's tools.
**Tests:** the browser tests that measure the start (`glutter-web perf`) within the targets in Chromium; the tests of the moved `init` work.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 83.4 WebGPU draws text as fast as WebGL 2

**Goal:** the scene of 2,000 texts in Chromium with WebGPU at least at WebGL 2's frames a second (509 in 1.21's session).
**Target (kept by step 83.1):** WebGPU's frames a second of that scene at least WebGL 2's in the same session, measured as 1.21 measured them; 83.1 measured the start, not this scene.
**Why:** in 1.21 WebGPU drew it at 139: a browser with WebGPU (Chrome on Android, desktop Chrome) takes the slower path for a page of text.
**Read:** `internal/gpu/webgpu`, `internal/gpu/explicit` (`frame.go`, the uploads and bind groups of a frame); step 77.2 (what made `gles` fast).
**Tasks:** a profile of the page (Chromium's tracing, `glutter-web perf`), the cause found (the calls into JavaScript of a frame, the buffers written, the bind groups made) and fixed in `webgpu` or `explicit`.
**Tests:** a browser test that counts the calls into JavaScript of a steady frame of that scene, with a limit; the browser tests of `webgpu`.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 83.5 Measured again, and 1.27

**Tasks:** 83.1's tables on the final code; the 2D comparison on the web of `docs/BENCHMARKS.md` (1.26 against the tip); `README.md` ("What is new in 1.27"), SPEC §23 and §15.
**Tests:** none new; every suite of rule 8.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 83.5: the start of the gallery on a phone's Firefox and Chrome, cold and cached.
**Done when:** the default "Done when". Release **1.27** (`v1.27.0` on the commit of `step-83.5`), and M83 is published.

## M84: Video (1.28)

This milestone is for the Linux machine, after M83. On 2026-12-08 the owner asked for video. A decoder of video in plain Go is not realistic (H.264, VP9 and AV1 each need a hardware decoder or years of work), so each platform's own player decodes, and its frames reach the renderer as textures; the sound plays through the platform's player too, which keeps it in step with the picture. The API is that of Flutter's `video_player` package (BSD-3-Clause, `reference/flutter_packages/packages/video_player`): `VideoPlayerController` (`NewVideoPlayerControllerFile`, `...Asset`, `...NetworkURL`), `Initialize`, `Play`, `Pause`, `SeekTo`, `SetLooping`, `SetVolume`, `SetPlaybackSpeed`, `Value` (`VideoPlayerValue`: duration, position, size, playing, buffering, looping, the error), the widgets `VideoPlayer`, `VideoProgressIndicator` and `ClosedCaption`; the doc comments end with `// video_player: <file> <Name>`. Which codecs play depends on the platform, and SPEC says so in a table (for example H.264 in MP4 and VP9 in WebM everywhere but where a Linux machine lacks GStreamer's plugins). No new Go dependency: the players are system libraries and APIs, called as the rest of each platform is. M88, after the Linux milestones, is the Mac's.

### 84.1 The API, the frames as textures, and a fake player

**Goal:** a `VideoPlayer` widget shows the frames that a player gives, in step with the frame clock, on every renderer, with a fake player for the tests.
**Read:** `reference/flutter_packages/packages/video_player` (the app-facing package and its platform interface); SPEC §9 (renderers), §27.2 (`gpu`); `internal/gpu/explicit` `TextureRegistry`, `internal/gpu/gles` `texture_layer.go` (how texture layers draw an outside texture today); `ui` `TextureLayer`.
**Tasks:**
1. `internal/platform.Video`: open a source, play, pause, seek, loop, volume, speed, and the frames, each a texture the renderer can draw (a GPU texture where the platform gives one, else pixels uploaded into one), with its time; events (ready with the size and duration, buffering, ended, error) posted to the UI thread.
2. `video` (the package): the API above, with `VideoPlayerValue` changes as a `foundation.ValueNotifier`; the `VideoPlayer` widget draws the frame that the controller's player shows now as a `TextureLayer`, and asks for a frame when a new one arrives.
3. `internal/platform/fake` and `gluttertest`: a player whose frames are pictures made from numbers (each frame shows its number), so that a widget test steps through a video with the fake clock.
4. SPEC: a section for video, with the API, the threads, the errors (`VideoOpenFailed`, `VideoUnsupported` with the codec, `VideoPlaybackFailed`) and their routes.
**Tests:** `video`: the controller's states and values against the fake player (table: initialize, play, pause, seek, loop at the end, speed, an error), the widget shows the frame of the time (a golden of three frames), `VideoProgressIndicator` (ported from the package's tests, the number of cases said), the error routes, a leak test (a controller that is disposed lets its player and textures go).
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 84.2 Test videos, and video on Linux through GStreamer

**Goal:** a video plays on the Linux desktop with Vulkan and OpenGL ES.
**Read:** GStreamer's `playbin` and `appsink` documentation; `internal/platform/linux/dl` and the purego rules (SPEC §8.1: no variadic function, so `g_object_set_property` with a `GValue`, not `g_object_set`; callbacks made once).
**Tasks:**
1. Test videos made from numbers by `ffmpeg` (`go generate ./video`): each frame shows its number as blocks of color that survive the compression and a sine as its sound; H.264 in MP4, VP9 and AV1 in WebM, 2 seconds, 320x240 and 1920x1080; kept small.
2. `internal/platform/linux/gst`: `libgstreamer-1.0` and `libgstapp-1.0` through purego, a `playbin` with an `appsink` of RGBA frames (and its audio sink the system's, PulseAudio or ALSA), the bus watched on a goroutine of its own, the frames uploaded into a texture of the renderer; without GStreamer, or without the plugin of a codec, `VideoUnsupported` names what is missing (the message has the `dnf` and `apt` package). A later step may import the decoder's dmabuf without a copy; this one copies.
**Tests:** display tests (`glutter_display`, Wayland and X11, `vulkan` and `gles`): each test video plays, the numbers of the frames shown rise with the clock and none is far from its time, a seek lands on its frame, the end with and without a loop (`-run PlaysAVideo`); a test without GStreamer's codec plugin (an environment that hides it) gets `VideoUnsupported`; a layout test of the GObject structs read through purego.
**Proof:** a screenshot of `examples/video` on Linux.
**Manual checks:** none.
**Done when:** the default "Done when".

### 84.3 Video in the browser

**Goal:** a video plays in Chromium and Firefox with WebGPU and WebGL 2.
**Read:** SPEC §23 (no wait for a promise on the UI goroutine); `internal/platform/web`; the `<video>` element, `requestVideoFrameCallback`, WebGL 2's `texImage2D` of a video and WebGPU's `copyExternalImageToTexture`.
**Tasks:** a `<video>` element that is not shown, whose frames are copied into a texture of the renderer when `requestVideoFrameCallback` says one is new; the browser's rule that a video with sound starts only after a gesture of the user (`VideoPlaybackFailed` with that reason, and `SetVolume(0)` lets it start); an asset or a URL as the source; the source of another origin only with CORS.
**Tests:** browser tests in Chromium and Firefox, WebGPU and WebGL 2 (`-run PlaysAVideo`): the frames' numbers, a seek, the end; the codec of each browser from the SPEC table.
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when".

### 84.4 Video on Android

**Goal:** a video plays on Android with Vulkan and OpenGL ES.
**Read:** SPEC §24; `internal/platform/android` and the Java embedding (`internal/androidtool`, its checked-in `classes.dex`); Android's `MediaPlayer` (or `MediaCodec` and `MediaExtractor`), `ImageReader` and `AHardwareBuffer`.
**Tasks:** a Java class that plays with `MediaPlayer` into an `ImageReader`'s surface, whose images reach Go as `AHardwareBuffer`s and are imported into Vulkan (`VK_ANDROID_external_memory_android_hardware_buffer`) or OpenGL ES (`EGL_ANDROID_get_native_client_buffer` and an external image), with a copy through pixels where the import is not offered; the sound through `MediaPlayer`; the `classes.dex` made again.
**Tests:** the emulator (`-run PlaysAVideo`, `vulkan` and `gles`): as on Linux; a video of a codec the emulator has not (AV1 on an image without it) gets `VideoUnsupported`.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 84.4: `examples/video` on a real phone, each test video.
**Done when:** the default "Done when".

### 84.5 Video on Windows

**Goal:** a video plays on Windows with Direct3D 12.
**Read:** SPEC §25; `internal/platform/windows/win32` (COM); Media Foundation's `IMFMediaEngine` and `TransferVideoFrame`.
**Tasks:** `IMFMediaEngine` through `win32` (a COM callback object made once, as the others), frames transferred into pixels and uploaded into a Direct3D 12 texture (a later step may share a Direct3D 11 texture without a copy; this one copies), the sound through the engine; the layout tests of the new structures against mingw-w64's headers.
**Tests:** under Wine (`-run PlaysAVideo`): what Wine's Media Foundation plays of the test videos (Wine 11 plays through its GStreamer); what Wine cannot play is written in the SPEC table and left to the manual check.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 84.5: `examples/video` on a Windows PC, each test video.
**Done when:** the default "Done when".

### 84.6 `examples/video`, the documentation, and 1.28

**Tasks:** `examples/video` (a player with the progress bar, play and pause, a seek, the test videos as assets); `docs/GUIDE.md` (a section "Video", Flutter's code beside the Go), `README.md` ("What is new in 1.28"), SPEC's table of codecs and platforms, the memory and the CPU of a playback of the 1080p video on each platform in `docs/PERFORMANCE.md`, and a leak test of an hour of looping (`LEAKTEST_SCALE`).
**Tests:** `examples/video`'s tests; every suite of rule 8.
**Proof:** a screenshot of `examples/video` on Linux, in Chromium, under Wine and on the emulator.
**Manual checks:** none new.
**Done when:** the default "Done when". Release **1.28** (`v1.28.0` on the commit of `step-84.6`), and M84 is published.

## M85: Settings and app folders on the Mac

This milestone is for the agent on the owner's Mac (rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It comes after every Linux milestone (M84 is published first).

### 85.1 `pathprovider` and `prefs` on macOS and iOS

**Goal:** both packages work on macOS and iOS, with the data where `path_provider_foundation` and `shared_preferences_foundation` keep it.
**Read:** steps 80.1 and 80.2; `reference/flutter_packages/packages/path_provider/path_provider_foundation` and `shared_preferences/shared_preferences_foundation`; the Objective-C bridge of the macOS and iOS ports.
**Tasks:**
1. The folders from `NSFileManager`'s `URLsForDirectory` (Application Support with the bundle id as the plugin adds it, Caches, Documents, Downloads, Library), and `NSTemporaryDirectory`.
2. `prefs` on `NSUserDefaults` (`standardUserDefaults`, the `flutter.` prefix of the plugin), so that a Flutter app's settings are read.
3. Tests as on Linux: `TestMacOSPathProviderFolders`, `TestMacOSPrefsKeepAcrossARestart`, and the same two in the Simulator (`iostest`).
**Tests:** the four, and the checks "On a Mac".
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac". A version (the next patch of the latest release) if the library changes.

## M86: Secrets and passwords on the Mac

This milestone is for the agent on the owner's Mac (rule 8 has the list "On a Mac"): the Linux machine cannot do it, and its agent stops before it. It comes after every Linux milestone (M84 is published first).

### 86.1 `securestorage` on macOS and iOS through the Keychain

**Goal:** the API of M81 on macOS and iOS, in the Keychain.
**Read:** steps 81.1 to 81.3; `reference/flutter_secure_storage` (its Darwin package); Keychain Services (`SecItemAdd`, `SecItemCopyMatching`, `SecItemUpdate`, `SecItemDelete`, `kSecClassGenericPassword`); the Objective-C bridge of the macOS and iOS ports.
**Tasks:** generic passwords with `kSecAttrService` the app's ID (and the credential's service) and `kSecAttrAccount` the key (or the username), accessible after the first unlock; on macOS the data-protection keychain where the app is signed with an access group, and the login keychain otherwise (the guide says which a build gets); `TestMacOSSecureStorageKeepsAcrossARestart` and `iostest.TestIOSSecureStorageKeepsAcrossARestart`, as the emulator's test.
**Tests:** the two, and the checks "On a Mac".
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` § 86.1: a password of `examples/passwords` shows in Keychain Access.
**Done when:** the default "Done when" with the checks "On a Mac". A version (the next patch of the latest release) if the library changes.

## M87: Opus on the Mac

This milestone is for the agent on the owner's Mac: the Linux machine cannot do it, and its agent stops before it. It comes after every Linux milestone (M84 is published first).

### 87.1 Opus on macOS, in the Simulator, and on arm64

**Goal:** the test vectors pass on Apple silicon, and an Opus file plays on macOS and in the Simulator.
**Why:** a fused multiply-add of arm64 changes the floats of a decoder (step 74.1); `opus_compare`'s threshold allows some, and the test says whether it is within it.
**Tasks:** the unit tests of `audio/internal/opus` and `audio/ogg` on arm64 (a vector over the threshold is fixed in the decoder, with a version); `TestMacOSPlaysAnOpus` and `iostest.TestIOSPlaysAnOpus` as step 79.1's tests; the results in `docs/MANUAL-CHECKS.md`.
**Tests:** those, and the checks "On a Mac".
**Proof:** none. **Manual checks:** none.
**Done when:** the default "Done when" with the checks "On a Mac". A version (the next patch of the latest release) only if the library changes.

## M88: Video on the Mac

This milestone is for the agent on the owner's Mac: the Linux machine cannot do it, and its agent stops before it. It comes after every Linux milestone (M84 is published first).

### 88.1 Video on macOS and iOS through AVFoundation

**Goal:** a video plays on macOS and in the iOS Simulator with Metal.
**Read:** steps 84.1 to 84.6; `reference/flutter_packages/packages/video_player/video_player_avfoundation`; the Objective-C bridge of the macOS and iOS ports; `AVPlayer`, `AVPlayerItemVideoOutput`, `CVMetalTextureCache`.
**Tasks:** `AVPlayer` with an `AVPlayerItemVideoOutput` whose `CVPixelBuffer`s become Metal textures through `CVMetalTextureCache` (no copy), the sound through `AVPlayer`; `TestMacOSPlaysAVideo` and `iostest.TestIOSPlaysAVideo` as the Linux test; the codecs of Apple's platforms in SPEC's table.
**Tests:** the two, and the checks "On a Mac".
**Proof:** a screenshot of `examples/video` on macOS.
**Manual checks:** `docs/MANUAL-CHECKS.md` § 88.1: `examples/video` on a real iPhone.
**Done when:** the default "Done when" with the checks "On a Mac". A version (the next patch of the latest release) if the library changes.

## M89: Fixes found by rm4n0s.dev: a wave in the browser of a phone (1.28.5)

This milestone is for the Linux machine. On 2026-12-11 the owner reported that the music player of rm4n0s.dev's Playground (an app on Glutter 1.28.4, built from `examples/audioplayer`'s parts) played its music slower in its Wave view, on Android in Chrome, in fullscreen. On the Android emulator with Chrome, in fullscreen (411 x 809 CSS pixels at a ratio of 2.625), the music went at 84% to 92% of its speed in the Wave view and at 100% in the Spectrum view. A CPU profile of the page named the cause: the main thread was busy all the time, and 65% of it was the conversion of the coverage of the wave's stroke to bytes, in `runtime.fmin64` and `runtime.fmax64`. The wave is a path that is new at every frame, so the coverage atlas rasterized it at every frame; it did so one tile at a time, outlining the path and walking its edges again for each of its tiles and allocating each tile's buffers; and in WebAssembly Go's `min` and `max` of floats are calls of the runtime. A frame of more than 100 ms leaves the web's audio ring (100 ms, SPEC §28.3) empty, and an underrun plays silence and holds the music back. The code is the framework's, plain Go that every platform runs.

### 89.1 A shape that changes at every frame is rasterized once a frame, not once a tile

**Goal:** the coverage of a large path that is new at every frame (a chart, an oscilloscope's wave) costs one rasterization of the shape, with no buffer allocated for its pixels, and no call of the runtime for each pixel in WebAssembly; the music of the owner's app keeps its speed on the Android emulator in fullscreen with the app's code of 1.28.4.
**Why:** the owner's report above.
**Read:** SPEC §9.1 (general paths), §9.2; `internal/gpu/mask.go` (`MaskCache.Tiles`), `internal/gpu/soft/masks.go` (`OpMask`), `internal/gpu/soft/raster.go` (`rasterize`, `accum`), the `Rasterize` hooks of `internal/gpu/gles/resources.go` and `internal/gpu/explicit/resources.go`.
**Tasks:** (done in the step)
1. `MaskCache.Tiles` collects the tiles of a shape that the atlas does not have and rasterizes them together, in bands of whole tiles of at most `MaxBandPixels` (1 << 20, 12 MB of the rasterizer's memory), then cuts each tile out of its band; a tile of a band that covers nothing is an empty tile, as one rasterized alone. One missing tile is rasterized alone, as before. The bytes of a tile are the cache's own buffer (`Upload` copies them during the call, as every device does).
2. `soft.Masker`: `OpMask` with the memory of the last shape (the accumulation buffer and the coverage it returns), which the GPU renderers' `Rasterize` hooks use.
3. No `min` or `max` of floats in the loops of a mask: `appendCoverageBytes` (behind `CoverageBytes`) compares and writes by index, and the rasterizer's `minF` and `maxF` compare.
4. SPEC §9.1 ("Decided in step 89.1"), `docs/PERFORMANCE.md` ("A wave in the browser of a phone"), README ("Fixed (1.28.5)"), `docs/MANUAL-CHECKS.md` § 89.1.
**Tests:** `gpu`: `TestMaskCacheRasterizesTheMissingTilesOfAShapeAtOnce`, `TestMaskCacheBandsLeaveTheTilesThatCoverNothingEmpty`, `TestCoverageBytes`; `soft`: `TestMaskerMatchesOpMask`, `TestTilesOfAWaveAreItsMaskTileByTile`, `TestMaskOfANewWaveAllocatesLittle` (16 MB a frame on 1.28.4; under 2 MB), `BenchmarkMaskOfAWave` (also in WebAssembly under Node). The goldens of every renderer unchanged. **Web:** the tests under Node, both modes. **Emulator:** the owner's app of 1.28.4 built against 1.28.4 and against the step, three runs of three windows of 10 s each, in fullscreen in the Wave view.
**Proof:** none. **Manual checks:** `docs/MANUAL-CHECKS.md` section 89.1: the music player on the owner's phone.
**Done when:** the default "Done when". Release **1.28.5** (`v1.28.5` on the commit of `step-89.1`), and M89 is published.

## M92 Linux startup, memory and native executable size

**Handoff for Sol.** The Linux assignment covers [92.1](#921-establish-a-reproducible-linux-baseline) through 92.7 in order. Start with the first unrecorded step in M92. Use one branch per step and the checks in [Rules](#rules). Keep the same measurements throughout. The platform and packaging work here has no Flutter algorithm to port. Preserve Flutter's observable behavior.

M93 belongs to the Mac. Earlier Apple work remains separate. Step 37.4 records its investigation in this plan, and steps 53.1 and 66.1 cover unrelated Mac and Simulator tests. Leave their status unchanged during M92.

| Step | Question to answer | Evidence |
|---|---|---|
| 92.1 | Where do the time, memory and bytes go? | Repeatable baseline and run variation |
| 92.2 | Can Vulkan start without EGL on X11? | EGL call counts, fallback tests, first frame and peak RSS |
| 92.3 | Which Vulkan loader calls can be avoided? | Timings and device selection with the normal driver set |
| 92.4 | Can an app omit unused icons? | Executable size, font coverage and pixel checks |
| 92.5 | Does font compression pay for itself? | Net file savings, decode latency and retained memory |
| 92.6 | Which optional code does a small app link? | Dependency paths and size regression tests |
| 92.7 | What does a default build gain? | Combined results and Mac handoff |

Use the current renderer choices and bundled fonts as the compatibility baseline. Keep experiments isolated. For each optimization, record the before and after results, the tests and the decision in [PERFORMANCE.md](PERFORMANCE.md). If a prototype loses functionality, moves the delay to first use or produces no repeatable gain, discard that change and document the evidence. Never relax a test or the targets in SPEC §15 to accept a result.

### 92.1 Establish a reproducible Linux baseline

**Goal** — Attribute launch time, memory and executable bytes before changing the engine.

**Read** — SPEC §9.6–9.7 and §15, steps 72.6, 73.6 and 83.1, `scripts/perf.sh`, `benchmarks/ui/glutter`, `internal/engine/{engine,renderers,timings}.go` and `examples/program_size_test.go`.

1. Extend the existing measurements with a repeatable command. Build the [README counter](../README.md#quick-start) with no icons, `examples/counter` with its add icon, `examples/gallery` and the `empty` scene of `benchmarks/ui/glutter`. Keep the README program in a temporary directory. Build once per variant with `CGO_ENABLED=0 go build -ldflags="-s -w"`. Time the executable directly.
2. Run the empty scene at 1280×800 and scale 1. Measure the counters and gallery at fixed sizes. Record the revision, Go version, CPU, GPU, driver, scale, backend and actual renderer. Use accelerated X11 or Xwayland and native Wayland. Keep Xvfb and software results separate. Compare `auto`, `vulkan`, `gles` and `soft` where available. Report missing configurations.
3. Save the baseline revision and build commands. Run at least five cold and warm pairs per configuration. Alternate each candidate with its parent revision to isolate that step's effect. Use the original baseline again in 92.7. For each pair, start with a fresh private shader cache, then launch again with the same cache. Report median and range separately for each condition. Keep system font caches consistent.
4. Time process launch to the first presented frame. Use `GLUTTER_FRAME_STATS=1` to separate display connection, window creation, framework startup, first build, device opening, shaders and remaining draw time. Subtract successive cumulative timestamps. Record cache hits and bytes where available.
5. Collect process peak RSS and a settled sample after ten seconds. Split the latter into anonymous, file-backed and shared memory and report Go heap separately. Run the empty scene with `GLUTTER_BENCH_SECS=10 GLUTTER_BENCH_MEMREPORT=1` after the default warm-up. Attribute changes at window creation, driver loading and first presentation without adding peak samples together.
6. Record stripped file sizes in bytes. Use a matching build with symbols and `go tool nm -size -sort size` for attribution. Reconcile code, Go function and type tables, embedded assets and other file sections against the stripped file. Keep the existing unstripped size test separate.

**Tests** — Exercise the report parser with sample logs, missing stages, renderer fallback and time units. Reject a missing first frame or a different device in a paired comparison. Run the existing program size tests.

**Done when** — The default checks pass and another developer can repeat the baseline using the commands and tables in `docs/PERFORMANCE.md`. Record the observed variation and the improvements each later step will try to demonstrate.

### 92.2 Avoid opening EGL for Vulkan windows on X11

**Goal** — Reduce first-frame time and peak RSS while preserving every renderer fallback.

**Read** — SPEC §8.3, §9.4 and §9.6, `internal/platform/linux/x11/{platform,window,pixels}.go`, `internal/gpu/gles/egl.go` and `internal/engine/{backends_linux,renderers}.go`.

1. Trace the effective renderer choice from the engine to `window.chooseVisual`. Add a test that counts calls to `visualFor`. Start with explicit Vulkan. Choose a Vulkan-compatible visual and colormap without EGL. Keep explicit GLES and software behavior intact.
2. For `auto`, cover a Vulkan failure both before device creation and during first presentation. Prove that GLES can use the chosen visual or provide a compatible surface before switching. If neither is safe, retain eager selection for that case. Never change a live window's visual in place. Preserve focus, input, window state, view IDs and all later windows.
3. Release failed surfaces, contexts, colormaps and windows exactly once. Keep X11 details inside the backend. Repeat 92.1 for X11 and use Wayland as a control.

**Tests** — Table-test each renderer, an incompatible visual, absent EGL and software GL. Force Vulkan → GLES and Vulkan → GLES → software, including the first swap failing. Check pixels, resize, a second window and close. Run `scripts/headless-x11.sh -- go test -p 1 -race -tags 'glutter_display debug_mode' ./internal/engine ./internal/platform/linux/x11 ./internal/gpu/shmwindow` and the accelerated runs from 92.1.

**Done when** — Show the EGL call counts, time and memory deltas for each path. Verify that every supported fallback still presents the correct frame and named renderers still report failures. Update §8.3 and §9.6 to describe the paths that shipped.

### 92.3 Reduce the cost of Vulkan discovery

**Goal** — Find avoidable loader work while keeping device selection portable.

**Read** — SPEC §9.4, §9.6–9.7 and §24, `internal/gpu/vulkan/{vk,instance,device,choose,pipeline_cache}.go` and `internal/engine/shader_cache_display_test.go`.

1. Time loader opening, extension enumeration, instance creation, physical device enumeration, presentation checks, logical device creation and pipeline work separately. Keep detailed logging behind the existing statistics switch. Count repeated calls with a fake loader.
2. Compare normal discovery with a driver filter applied only to a child process as a diagnostic. Check the same GPU was selected. Look for repeated scans or queries whose results can be reused within one initialization. Measure the whole launch to catch work that merely moved to instance creation.
3. Keep the system loader in control. Preserve device order, name and index selection, validation layers, extension diagnostics, CPU rejection in `auto`, presentation support, shader cache behavior and Android driver exclusions. Never ship a vendor filter or alter the user's environment.

**Tests** — Simulate multiple devices, a missing extension, an unavailable requested device, CPU-only devices and a device that cannot present. Exercise the cache empty, warm and disabled. Run the Vulkan display tests with validation and test real hardware separately. If shared Vulkan code changes, exercise Android Vulkan and its GLES fallback on the emulator.

**Done when** — The report separates loader cost from shader cost. Any retained optimization improves ordinary unfiltered launches beyond run variation with the same device, output and fallback behavior. If the cost belongs to the system loader, retain the measurements and leave driver selection alone.

### 92.4 Leave unused Material icons out of native builds

**Goal** — Give apps with known icon requirements a smaller executable without changing the default build.

**Read** — SPEC §10, §12.10, §15, §20 and §23.6, `widgets/run_app.go` (`systemTextEngine`), `widgets/icon.go` (`IconFont`), `material/fonts`, `cmd/glutter-gen/internal/icons` and `examples/counter/main.go`. Use `cupertino/icons.go` and `cupertino.TestTheFontIsLinkedOnlyWhenAnIconIsUsed` as a working example of conditional linking.

1. Trace registration and all references that keep the embedded OTF linked. Demonstrate omission on the README counter first. Verify the font bytes disappear from the executable. Delaying registration alone cannot save file space.
2. Provide an explicit, reproducible build choice for apps that need no Material icons. Evaluate subsetting separately with a known glyph set. Include icons used by framework controls, variants, dialogs and routes opened later. A scan of calls to `Icons` alone misses runtime `IconData` and direct font-family use. Keep the full font for unknown coverage. Preserve code points, metrics, directionality, the source font, its license and NOTICE.
3. Keep the default and web paths unchanged. Use the existing generator for generated changes. Document how to select the smaller build, its limitations and how to restore the full font in `docs/GUIDE.md`. Follow rule 7 if a new dependency or public configuration decision is needed.

**Tests** — Compare the README counter before and after omission. The separate `examples/counter` must still draw `Icons.Add()` with the full font and any applicable subset. Cover an icon supplied at runtime, a built-in control, RTL, missing coverage and deterministic generation. Test a consumer module and the existing icon and text goldens.

**Done when** — Record actual file savings for each supported choice and verify matching pixels for its supported cases. Plain builds still draw dynamic icons offline.

### 92.5 Measure lossless compression of embedded fonts

**Goal** — Reduce total executable bytes without spending the startup or memory savings from the earlier steps.

**Read** — SPEC §10, §15, §20 and §23.6, `material/fonts`, `cupertino/fonts`, `internal/text/fonts.go` and the registration paths from 92.4.

1. Try deterministic lossless compression with the Go standard library on each bundled font separately. Measure the final executable including decoder code and metadata. Compare full and reduced icon builds independently. Keep the original pinned files and license text.
2. Measure decompression at registration and on first use, including a late icon, two windows and repeated app starts. Check peak and settled memory, retained copies, allocations and first-use delay. Avoid holding redundant decoded copies or pulling an otherwise unused family into the binary.
3. Keep only a measured improvement that preserves the font API and costs established in 92.1. If decoding outweighs the saving, publish the measurements and leave the existing representation in place.

**Tests** — Verify exact byte equality after decoding, malformed and truncated data, concurrent access, repeatable output and unchanged text and icon goldens. Keep the Cupertino link test meaningful by measuring the bytes actually embedded if their representation changes. Confirm a web build still serves its separate font assets.

**Done when** — The report shows net bytes saved and the time and memory trade-off for each candidate, including rejected ones.

### 92.6 Reduce unnecessary linked code and metadata

**Goal** — Remove avoidable dependencies in small apps while preserving the public API and runtime diagnostics.

**Read** — SPEC D14, §12, §14.4 and §15 (step 73.6), `examples/program_size_test.go`, `examples/no_testing_test.go` and the size breakdown from 92.1.

1. Compare the README counter, example counter and gallery. Use `go list -deps`, the symbol build and a separate `-ldflags=-dumpdep` build to trace the largest avoidable symbols back to their callers. Inspect package initializers, generated tables, reflection and optional services. Separate Go runtime tables from removable application data.
2. Remove only dependencies proven unnecessary by the graph. Keep API compatibility, stack traces, error routes and renderer fallback. Avoid binary rewriting. Re-run the size breakdown after each change and account for bytes already saved by 92.4 and 92.5.
3. Keep the current unstripped counter, reflection and web checks. Add a regression test for any removed dependency or a reproducible stripped-size limit based on the measured result. Document the toolchain and headroom.

**Tests** — Run `go test ./examples -run 'TestTheProgramStaysSmall|TestTheWebProgramsStaySmall' -count=1 -v`, the affected packages and `go test ./docs -run TestAnotherModuleBuildsWithGlutter`. Verify that a larger app still exercises each optional feature removed from a small one.

**Done when** — The report explains the largest retained costs, the verified savings and the regression checks. A smaller file obtained only by changing compiler flags does not count.

### 92.7 Verify the combined result

**Goal** — Show what a user gets with ordinary settings and which savings require an explicit choice.

**Read** — SPEC §15 and §17, steps 92.1–92.6 and their entries in `docs/IMPLEMENTED.md`.

1. Repeat 92.1 against the recorded baseline on the same machine. Put default builds first. Show optional builds and filtered-driver experiments separately. Report measured totals, including variability, cold and warm starts, memory after settling, file size, idle CPU and frame pacing. Explain any regression above the §15 threshold.
2. Check both X11 and Wayland. Verify the counter, gallery, icon and multiwindow cases, including renderer fallback, against the baseline. For shared changes run the affected tests under Wine, in the Android emulator and in browsers. Keep one test name pattern per case across platforms. Leave Apple tests to 93.1.
3. Finish the commands and results in `docs/PERFORMANCE.md`. Update SPEC and the guide to reflect only retained behavior. List the shared files, test patterns, build choices and expected output for the Mac in 93.1.

**Done when** — The default checks pass, every candidate has a recorded outcome and the results can be reproduced without local patches. Follow rule 12 for M92. Stop here on Linux.

## M93 Native size and font checks on the Mac

This milestone belongs to the Mac after M92. It covers shared changes only. X11 and Vulkan discovery remain Linux work.

### 93.1 Verify the shared changes on macOS and iOS

**Goal** — Check native packaging, startup and font coverage on Apple platforms.

**Read** — SPEC §10, §15, §17, §29 and §30, the handoff in 92.7 and `scripts/perf-macos.sh`.

1. Compare the same apps at the baseline and M92 revisions using the same architecture and build mode on each platform. Report executable and bundle sizes separately. Record first presentation, settled memory and any delay when a previously unused icon appears. Label Simulator values separately from device measurements.
2. Write and run the applicable macOS display and iOS Simulator cases from 92.7. Cover full and supported reduced builds, dynamic icons, Roboto fallback, Cupertino icons, text metrics and a second window on macOS. Check the web packaging tests if shared tooling changed.
3. Record results in `docs/PERFORMANCE.md`. If no shared behavior changed, record which changes were Linux-only and why no new Apple test applies.

**Done when** — The checks “On a Mac” in rule 8 and all applicable display and Simulator tests pass. Document any remaining device-only checks in `docs/MANUAL-CHECKS.md`.
