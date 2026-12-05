#!/usr/bin/env bash
# threads.sh [app] [scenes]: where the CPU time of an app goes, by thread: the CPU time of each thread over 5 seconds, after
# 3 seconds of warm-up, in milliseconds a second, the six busiest. The default app is flutter (its threads are named:
# the UI thread, the raster thread, the IO thread); any app of build.sh works.
set -uo pipefail
. "$(dirname "$0")/../env.sh"
export APP=${1:-flutter} SCENES=${2:-cells static} W
export WLR_RENDERER=${WLR_RENDERER:-gles2}
export -f bin_of
exec "$R/scripts/headless-wayland.sh" -- bash -c '
  swaymsg -- output HEADLESS-1 mode --custom 1280x800@60Hz >/dev/null
  snap() { for t in /proc/$1/task/*; do echo "$(cat "$t/comm" | tr " " _) $(awk "{print \$14+\$15}" "$t/stat")"; done | awk "{a[\$1]+=\$2} END {for (k in a) print k, a[k]}" | sort; }
  for s in $SCENES; do
    SECS=30 START_NS=0 GDK_BACKEND=wayland timeout -k 1 12 "$(bin_of "$APP")" "$s" >/dev/null 2>&1 & p=$!
    sleep 3
    q=$(pgrep -P $p | head -1) # the app, under timeout
    snap $q >"$W/threads-a.txt"; sleep 5; snap $q >"$W/threads-b.txt"
    echo "== $APP $s (CPU ms a second, by thread)"
    join "$W/threads-a.txt" "$W/threads-b.txt" | awk "{d=(\$3-\$2)*10/5; if (d>0) print \$1, d}" | sort -k2 -n -r | head -6
    kill $p 2>/dev/null; wait $p 2>/dev/null
  done
  true
'
