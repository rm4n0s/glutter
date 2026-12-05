#!/usr/bin/env bash
# shots.sh <apps> <scenes>: a screenshot of each app's window after 4 seconds, into BENCH_WORK/shot-<app>-<scene>.png, to
# see that all draw the same content.
set -uo pipefail
. "$(dirname "$0")/../env.sh"
export APPS=$1 SCENES=$2 W
export WLR_RENDERER=${WLR_RENDERER:-gles2}
export -f bin_of
exec "$R/scripts/headless-wayland.sh" -- bash -c '
  swaymsg -- output HEADLESS-1 mode --custom 1280x800@60Hz >/dev/null
  for a in $APPS; do for s in $SCENES; do
    SECS=20 START_NS=0 GDK_BACKEND=wayland timeout -k 1 6 "$(bin_of "$a")" "$s" >/dev/null 2>"$W/err-${a//\//-}-$s.txt" & p=$!
    sleep 4; grim "$W/shot-$a-$s.png" || echo "no shot of $a $s"
    kill $p 2>/dev/null; wait $p 2>/dev/null
  done; done
  true
'
