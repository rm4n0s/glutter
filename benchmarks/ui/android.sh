#!/usr/bin/env bash
# android.sh <secs> <runs> <apps>: the Glutter app of the 2D comparison on the Android emulator (android/main.go: the AVD
# glutter-37 of the device tests, ANGLE over SwiftShader), with Vulkan and with OpenGL ES (RENDERERS), each scene of each
# app in turn, <runs> times. The apps are glutter (this checkout) and glutter@<git ref> (the same app against an older
# Glutter, built by that version's glutter-android). The APKs are release builds for amd64, in BENCH_WORK/android, signed
# with a debug key kept in BENCH_WORK. Needs ANDROID_HOME. Pipe the output into summary.py.
#
#   benchmarks/ui/android.sh 4 3 "glutter@v1.19.0 glutter" | tee android.txt
#
# These are the emulator's numbers, on a CPU rasterizer: for noticing regressions, not for a phone.
set -uo pipefail
. "$(dirname "$0")/../env.sh"
U="$R/benchmarks/ui"
mkdir -p "$W/android" "$W/xdg"
apks=()
for a in $3; do
  apk="$W/android/${a//\//-}.apk"
  log="$W/build-android-${a//\//-}.log"
  case $a in
    glutter) src="$R" ;;
    glutter@*)
      src="$W/src/${a//\//-}"
      { rm -rf "$src" && mkdir -p "$src" &&
        git -C "$R" archive "${a#glutter@}" | tar -x -C "$src" &&
        mkdir -p "$src/benchmarks/ui" && rm -rf "$src/benchmarks/ui/glutter" && cp -r "$U/glutter" "$src/benchmarks/ui/"; } >"$log" 2>&1 ||
        { echo "$a: the source failed (the log is $log)"; exit 1; } ;;
    *) echo "unknown app $a"; exit 2 ;;
  esac
  (cd "$src" && XDG_CONFIG_HOME="$W/xdg" go run ./cmd/glutter-android build -abi amd64 -o "$apk" ./benchmarks/ui/glutter) >>"$log" 2>&1 ||
    { echo "$a: the build failed (the log is $log):"; tail -20 "$log"; exit 1; }
  apks+=("$a=$apk")
done
cd "$R" && exec go run ./benchmarks/ui/android "$2" "$1" "${apks[@]}"
