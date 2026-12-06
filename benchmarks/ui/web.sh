#!/usr/bin/env bash
# web.sh <secs> <runs> <apps>: the 2D comparison on the web, in headless Chromium (web/main.go), each scene of each app in
# turn, <runs> times. The apps are glutter (this checkout), glutter@<git ref> (the same app against an older Glutter, such
# as glutter@v1.19.0) and flutter (Flutter's web build of its app, with its default renderer); the page of a Glutter app
# runs with WebGPU and with WebGL 2 (RENDERERS). The sites are built into BENCH_WORK/web. Pipe the output into summary.py.
#
#   benchmarks/ui/web.sh 4 3 "glutter@v1.19.0 glutter flutter" | tee web.txt
#
# The browser draws as many frames as it can, so fps is the frames a second without a limit; the CPU time and the memory
# of a process are not to be had in a page (0). SCENES chooses the scenes (cells,scroll,static by default).
set -uo pipefail
. "$(dirname "$0")/../env.sh"
U="$R/benchmarks/ui"
mkdir -p "$W/web"
sites=()
for a in $3; do
  site="$W/web/${a//\//-}"
  log="$W/build-web-${a//\//-}.log"
  case $a in
    glutter)
      (cd "$R" && go run ./cmd/glutter-web build -o "$site" ./benchmarks/ui/glutter) >"$log" 2>&1 ;;
    glutter@*)
      src="$W/src/${a//\//-}"
      { rm -rf "$src" && mkdir -p "$src" &&
        git -C "$R" archive "${a#glutter@}" | tar -x -C "$src" &&
        mkdir -p "$src/benchmarks/ui" && rm -rf "$src/benchmarks/ui/glutter" && cp -r "$U/glutter" "$src/benchmarks/ui/" &&
        (cd "$src" && go run ./cmd/glutter-web build -o "$site" ./benchmarks/ui/glutter); } >"$log" 2>&1 ;;
    flutter)
      app="$W/flutter-app"
      {
        { [ -d "$app" ] || flutter create --platforms=linux,web --project-name b_flutter "$app"; } &&
          { [ -d "$app/web" ] || (cd "$app" && flutter create --platforms=web .); } &&
          cp "$U/flutter/lib/"*.dart "$app/lib/" && cp "$U/flutter/pubspec.yaml" "$U/flutter/pubspec.lock" "$app/" &&
          (cd "$app" && flutter pub get --enforce-lockfile && flutter build web --release) &&
          rm -rf "$site" && cp -r "$app/build/web" "$site"
      } >"$log" 2>&1 ;;
    *)
      echo "unknown app $a"; exit 2 ;;
  esac || { echo "$a: the build failed (the log is $log):"; tail -20 "$log"; exit 1; }
  sites+=("$a=$site")
done
cd "$R" && exec go run ./benchmarks/ui/web "$2" "$1" "${sites[@]}"
