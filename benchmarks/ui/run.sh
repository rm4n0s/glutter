#!/usr/bin/env bash
# run.sh <secs> <runs> <apps> <scenes>: runs the apps of the 2D comparison one at a time in one headless sway
# (scripts/headless-wayland.sh), each scene of each app in turn, <runs> times, and prints the RESULT line that each app
# prints itself, after its name and scene. Pipe the output into summary.py for the medians.
#
#   benchmarks/ui/run.sh 4 3 "glutter flutter egui iced gpui gtk" "cells scroll static" | tee results.txt
#
# HZ is the refresh rate of the headless output: 60 (the default) gives the CPU time of a frame at 60 frames a second;
# 1000 gives how fast an app can go. Set MESA_VK_DEVICE_SELECT (or DRI_PRIME) to choose the GPU on a machine with more
# than one. The apps are built by build.sh; their names are those of build.sh.
set -uo pipefail
. "$(dirname "$0")/../env.sh"
export SECS=$1 RUNS=$2 APPS=$3 SCENES=$4 HZ=${HZ:-60} W
export WLR_RENDERER=${WLR_RENDERER:-gles2}
export -f bin_of
exec "$R/scripts/headless-wayland.sh" -- bash -c '
  swaymsg -- output HEADLESS-1 mode --custom 1280x800@${HZ}Hz >/dev/null
  sleep 0.5
  for run in $(seq "$RUNS"); do for s in $SCENES; do for a in $APPS; do
    bin=$(bin_of "$a")
    out=$(GDK_BACKEND=wayland START_NS=$(date +%s%N) timeout -k 2 $((SECS + 25)) "$bin" "$s" 2>"$W/err-${a//\//-}-$s.txt" | grep RESULT)
    echo "$a $s ${out:-FAILED: $(tail -c 200 "$W/err-${a//\//-}-$s.txt" | tr "\n" " ")}"
    sleep 0.3
  done; done; done
'
