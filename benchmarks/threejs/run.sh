#!/usr/bin/env bash
# run.sh <runs> <secs>: the 3D comparison in headless Chromium (driver/main.go says what SCENES, KINDS, APIS and Q
# choose). The site and the pictures of the first run go to BENCH_WORK/threejs. fetch.sh comes first.
set -euo pipefail
. "$(dirname "$0")/../env.sh"
cd "$R"
mkdir -p "$W/threejs"
exec go run ./benchmarks/threejs/driver "$W/threejs" "$W/three/package/build" "$1" "$2"
