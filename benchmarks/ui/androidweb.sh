#!/usr/bin/env bash
# androidweb.sh <secs> <runs>: the Glutter app's web build in the browsers of the Android emulator (androidweb/main.go: Chrome
# of the image, and Firefox for Android when FIREFOX_APK names its APK), each scene with WebGL 2 (RENDERERS), <runs> times.
# With DESKTOP=1 it runs the pages in Chromium and Firefox on a headless sway whose output is the emulator phone's 1080x2400,
# at a pixel ratio of 2.625 (DPR), on this machine's GPU, with no limit on the frames. The site is built into BENCH_WORK/web.
# Pipe the output into summary.py.
#
#   FIREFOX_APK=$BENCH_WORK/apk/fenix-161.0.1-x86_64.apk benchmarks/ui/androidweb.sh 4 2 | tee androidweb.txt
#   DESKTOP=1 SCENES=scroll benchmarks/ui/androidweb.sh 4 3
#
# The emulator draws on the CPU (SwiftShader): its numbers compare the two browsers, not a phone. The browsers' first-run
# screens are answered with their data choices off (Firefox's Terms of Use are accepted in the test emulator, the owner's choice
# of 2026-12-07). The benchmark app's GLUTTER_BENCH_STEP (7 by default) is how far the list moves at each frame.
set -uo pipefail
. "$(dirname "$0")/../env.sh"
site="$W/web/glutter"
log="$W/build-web-glutter.log"
(cd "$R" && go run ./cmd/glutter-web build -o "$site" ./benchmarks/ui/glutter) >"$log" 2>&1 ||
  { echo "the build failed (the log is $log):"; tail -20 "$log"; exit 1; }
export SECS=$1 RUNS=$2 SITE=$site R
if [ -n "${DESKTOP:-}" ]; then
  export WLR_RENDERER=${WLR_RENDERER:-gles2}
  exec "$R/scripts/headless-wayland.sh" -- bash -c '
    swaymsg -- output HEADLESS-1 mode --custom 1080x2400@60Hz >/dev/null
    sleep 0.5
    cd "$R" && DESKTOP=1 go run ./benchmarks/ui/androidweb "$RUNS" "$SECS" "$SITE"
  '
fi
cd "$R" && APKS=${FIREFOX_APK:-} exec go run ./benchmarks/ui/androidweb "$RUNS" "$SECS" "$SITE"
