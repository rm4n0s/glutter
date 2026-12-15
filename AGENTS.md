# Glutter agent guide

Glutter implements Flutter's framework API in Go on its own engine. This guide
summarizes the repository rules in [CLAUDE.md](CLAUDE.md). Follow those rules
for the full command list, package boundaries and platform-specific exceptions.

## Before starting

- [docs/SPEC.md](docs/SPEC.md) is the source of truth. Read the sections relevant
  to the task. Ask if the code conflicts with the spec or a required decision is
  missing. Update the spec on the same branch when a decision changes.
- For a planned step, follow the [implementation rules](docs/IMPLEMENTATION.md#rules).
  Find the first step missing from [docs/IMPLEMENTED.md](docs/IMPLEMENTED.md).
  Read all of `CLAUDE.md`, the whole step, its cited spec sections and its listed
  Flutter sources, in that order. Work on one step at a time.
- Keep file access inside this repository. The exceptions are dependency sources
  in the Go module cache, system headers under `/usr/include` for C layout checks
  and the Android SDK and NDK under `$ANDROID_HOME`. Ask the user to provide
  anything else needed from outside the repository.

## Repository layout

- Root packages such as `foundation`, `rendering`, `widgets`, `material` and
  `cupertino` mirror Flutter libraries. `ui` exposes the engine API.
- `internal/engine` connects the framework to `internal/platform` and
  `internal/gpu`. `internal/text` handles text layout. See the
  [package map](CLAUDE.md#layout) for backend and plugin details.
- `cmd/glutter-gen` generates code and checks conventions. Regenerate
  `*_gen.go` files with `go generate ./...`. Never edit them by hand.
  See [Commands](CLAUDE.md#commands) for generator prerequisites.
- `reference/` contains pinned upstream sources. Never import, vendor or commit
  this directory. Preserve upstream licenses, attribution and `NOTICE` entries.

## Go and platform rules

- Prefer the standard library. Check the [dependency allowlist](CLAUDE.md#go-conventions)
  and ask before adding anything outside it. Run `go mod tidy` after dependency changes.
- Pass `ctx context.Context` first for I/O. Name a `BuildContext` parameter `bc`.
  Avoid mutable globals and singletons. Reach bindings through `bc` or constructors.
- Only the UI thread touches the framework, GL or the display connection.
  Use `SetState` or the binding's `Post` to hand work back to it.
- Use `foundation.TargetPlatform` for framework behavior. Keep backend types
  out of public packages and the platform and renderer interfaces. Follow
  SPEC §6.3 for build tags. Linux desktop files use `linux && !android`.
- Keep builds cgo-free except for JNI and NDK calls in
  `internal/platform/android/*_android.go`. Use purego only in approved packages.
  Avoid variadic C calls, create callbacks once, test C struct layouts and
  allocate data retained by C in C memory.
- Use standard-library `syscall` for Windows. Follow SPEC §25.2 for pointers,
  callbacks and assembly. Keep `syscall/js` in the approved web backends.
  Never block the UI goroutine on a JavaScript promise after installing listeners.

## Flutter API and porting

- Port algorithms, names, defaults, edge cases and layout and paint order from
  `reference/flutter`. Document intentional differences with `// Deviation:`
  and in SPEC §12.10.
- Use `NewX(required..., opts ...XOpts) *X`. Keep required parameters positional,
  including nullable ones. Follow Flutter declaration order with `child` or
  `children` last. Panic on multiple options values.
- Use `foundation.Opt[T]` when null differs from the Go zero value. Reserve enum
  zero for `<Enum>Unspecified`. Named constructors become `NewXName` and static
  methods become `XName`. Generate the `material` re-exports of `widgets`.
- End exported doc comments with the counterpart, such as
  `// Flutter: widgets/basic.dart Padding`. Follow the package's source marker
  for plugins and use `// Flutter: no counterpart` where applicable.
- For SDL 3 ports, identify the upstream file and changes in each file's comment.
  Keep SDL names out of identifiers. See [Porting from Flutter](CLAUDE.md#porting-from-flutter).

## Error handling

Before creating, returning, logging or testing errors, read the entire guide at
`$(go env GOMODCACHE)/github.com/rm4n0s/errors@v0.3.1/AI_GUIDE.md`. Read it again
when the version changes. Follow [Error handling](CLAUDE.md#error-handling) and
SPEC §14.4.

- Handle or return every error. Use `github.com/rm4n0s/errors` and return plain
  `error`. Never use `fmt.Errorf`. Alias the standard package as `stdErrors` if needed.
- Give each failure a unique PascalCase tag constant. Construct errors at the
  failure site with `errors.New` or `errors.NewErrf`. Tag a non-nil external error
  once with `errors.NewErr`. Return errors from this module unchanged.
- Give `New` its metadata directly. For `NewErr` and `NewErrf`, add metadata in
  one `SetMetadata` call. Never mutate shared errors or sentinels.
- Use `State.GoErr` for state work whose errors are shown or logged. For other
  work returning errors across goroutines, create `errors.Async` before dispatch
  and return the error from the closure. Inspect joined errors with `errors.All`.
- Match tag constants or sentinels. Log with `slog` using the `"err"` attribute.
  Test every new tag with `errors.FromError` and `HasRoute` from the entry point
  through the tag. Print `Route()` on failure.

## Testing

Use table-driven tests beside the code. Run a focused test with
`go test ./widgets -run TestName -v` or an example with `go run ./examples/counter`.
Plain builds use release mode. Use `-tags debug_mode` for assertions and diagnostics
and `-tags glutter_profile` for profiling.

- Use `gluttertest` with its fake clock and platform for widget tests. Software
  goldens live in `testdata/goldens/`. Review every changed PNG after running
  `go test ./... -run Golden -update-goldens`.
- Reproduce reported issues in `internal/issues` and test the fix on every
  applicable platform with one shared `-run` pattern. Write and run the tests
  supported by this machine. Schedule the other machine's tests in a separate
  follow-up milestone per SPEC §17. Add a failing regression test for each leak.
- Follow [Testing notes](CLAUDE.md#testing-notes) and the tagged commands for
  display, browser, audio, Wine and device tests. Run shared X11 tests with
  `-p 1`. Keep emulator and adb state under `.android-test/`.
- Run test processes in their own process groups under `timeout -k`. Use Wine
  only on headless Xvfb with `ulimit -c 1` and `.wine-test/prefix`. Stop it with
  `wineserver -k`. Stop all processes you started and verify with `pgrep -a`.
  Remove temporary `.syso` files and `_glutterwin-*` directories.

## Definition of done

Format changed Go files with `gofmt`. Run the [required checks](CLAUDE.md#definition-of-done)
locally, fix failures and explicitly report skipped or failed checks. The race
detector requires a C compiler.

```sh
go vet ./...
golangci-lint run
go test -race -timeout 30m ./...
go test -race -timeout 30m -tags debug_mode ./...
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 go test ./...
go run ./cmd/glutter-gen errcheck -allow cmd/glutter-gen/errcheck.allow
go run ./cmd/glutter-gen uintptrcheck -allow cmd/glutter-gen/uintptrcheck.allow

GOOS=js GOARCH=wasm go build ./...
GOOS=js GOARCH=wasm go vet ./...
scripts/test-wasm.sh
scripts/test-wasm.sh -tags debug_mode
scripts/check-android.sh

GOOS=windows GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=arm64 go build ./...
scripts/test-windows.sh
scripts/test-windows.sh -tags debug_mode
for arch in amd64 arm64
do
    GOOS=windows GOARCH="$arch" golangci-lint run
    GOOS=windows GOARCH="$arch" golangci-lint run --build-tags glutter_wine
done
```

Check API conventions with
`go run ./cmd/glutter-gen apicheck -allow cmd/glutter-gen/apicheck.allow`.
Fix new violations or document the reason in the corresponding allowlist.
Record API exceptions in SPEC §12.10 as well.

## Git and planned work

- Work on `feat/...` or `fix/...` branches. Never commit directly to `main`.
  Use imperative commit messages and small PRs linked to their issues.
  Never commit secrets or `.env` files. Never add `.github/` or GitHub Actions.
- For steps listed in the plan, follow the [step workflow](docs/IMPLEMENTATION.md#rules)
  and [Git and GitHub rules](CLAUDE.md#git-and-github). Record each completed
  step in `docs/IMPLEMENTED.md` on its own branch before fast-forwarding local
  `main`. Create an annotated `step-<id>` tag for each step. Every milestone
  also requires an annotated `v<major>.<minor>.<patch>` tag on its final step
  commit. Use the specified version or default to the next patch version.
  Publish `main` and all milestone tags together. Verify the remote commits
  before reporting the version. Never move or delete tags.
- When working through the plan, report each finished step briefly and continue
  in order without waiting for confirmation. Stop at a milestone assigned to
  the other machine after publishing the completed work.
