#!/usr/bin/env bash
# profile.sh [app] [scenes]: a CPU profile of the measured part of each scene of the Glutter app (glutter by default, or
# glutter@<ref>), at HZ frames a second (60 by default), into BENCH_WORK/profile-<app>-<scene>; read one with
# `go tool pprof -top <binary> <profile>`. SECS is how long it measures (6 by default).
set -uo pipefail
. "$(dirname "$0")/../env.sh"
export APP=${1:-glutter} SCENES=${2:-cells scroll static} HZ=${HZ:-60} SECS=${SECS:-6} W
export WLR_RENDERER=${WLR_RENDERER:-gles2}
export -f bin_of
exec "$R/scripts/headless-wayland.sh" -- bash -c '
  swaymsg -- output HEADLESS-1 mode --custom 1280x800@${HZ}Hz >/dev/null
  sleep 0.5
  for s in $SCENES; do
    START_NS=$(date +%s%N) GLUTTER_BENCH_CPUPROF="$W/profile-${APP//\//-}-$s" timeout -k 2 $((SECS + 25)) "$(bin_of "$APP")" "$s" 2>"$W/err-${APP//\//-}-$s.txt" | sed "s/^/$s /"
  done
'
