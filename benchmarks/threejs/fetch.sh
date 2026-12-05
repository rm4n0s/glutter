#!/usr/bin/env bash
# fetch.sh: fetches the three package of npm (THREE_VERSION of ../env.sh) into BENCH_WORK/three; its build folder is
# what run.sh gives the driver.
set -euo pipefail
. "$(dirname "$0")/../env.sh"
rm -rf "$W/three" && mkdir -p "$W/three"
curl -fsSL "https://registry.npmjs.org/three/-/three-$THREE_VERSION.tgz" | tar -xz -C "$W/three"
ls "$W/three/package/build"
