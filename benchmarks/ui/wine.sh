#!/usr/bin/env bash
# wine.sh <secs> <runs> <apps>: the Glutter app of the 2D comparison under Wine (scripts/wine-exec.sh: a headless Xvfb, the
# private prefix in .wine-test, Direct3D 12 on vkd3d and lavapipe), each scene of each app in turn, <runs> times, one at a
# time. The apps are glutter (this checkout) and glutter@<git ref> (the same app against an older Glutter, built by that
# version's glutter-windows). The programs are release builds for amd64, console programs (so that the RESULT line reaches
# standard output), in BENCH_WORK/wine. Pipe the output into summary.py.
#
#   benchmarks/ui/wine.sh 4 3 "glutter@v1.19.0 glutter" | tee wine.txt
#
# THESE ARE WINE'S NUMBERS, on a CPU rasterizer: for noticing regressions between versions, not for a Windows PC. The CPU
# time and the memory of the process are not read there (0); fps and the frame times are the measure. SCENES chooses the
# scenes (cells,scroll,static by default); GLUTTER_RENDERER the renderer (d3d12, the default under Wine, or soft).
set -uo pipefail
. "$(dirname "$0")/../env.sh"
U="$R/benchmarks/ui"
mkdir -p "$W/wine"
exes=()
for a in $3; do
  exe="$W/wine/${a//\//-}.exe"
  log="$W/build-wine-${a//\//-}.log"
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
  (cd "$src" && go run ./cmd/glutter-windows build -console -o "$exe" ./benchmarks/ui/glutter) >>"$log" 2>&1 ||
    { echo "$a: the build failed (the log is $log):"; tail -20 "$log"; exit 1; }
  exes+=("$a=$exe")
done
secs=$1
for _ in $(seq "$2"); do
  for s in $(echo "${SCENES:-cells,scroll,static}" | tr , " "); do
    for e in "${exes[@]}"; do
      a=${e%%=*} exe=${e#*=}
      err="$W/err-wine-${a//\//-}-$s.txt"
      out=$(GLUTTER_BENCH_SCENE=$s GLUTTER_BENCH_SECS=$secs GLUTTER_WINE_TIMEOUT=$((secs + 120)) \
        timeout -k 10 $((secs + 180)) "$R/scripts/wine-exec.sh" "$exe" 2>"$err" | grep RESULT)
      echo "$a $s ${out:-FAILED: $(tail -c 200 "$err" | tr '\n' ' ')}"
    done
  done
done
