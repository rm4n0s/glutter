#!/usr/bin/env bash
# build.sh [apps]: builds the apps of the 2D comparison into BENCH_WORK (../env.sh), one after the other, at idle
# priority. The apps are glutter (this checkout), glutter@<git ref> (the same app against an older Glutter, such as
# glutter@v1.19.0), gtk, egui, iced, gpui and flutter; the default is "glutter gtk egui iced gpui flutter". The Rust apps
# and Flutter need fetch.sh first.
set -uo pipefail
. "$(dirname "$0")/../env.sh"
U="$R/benchmarks/ui"

# links makes the unversioned names of the system libraries that the linker asks for (lib<name>.so), which only the
# development packages install, in a folder of the work folder.
links() {
  mkdir -p "$W/libs"
  for l in gtk-4 gobject-2.0 gio-2.0 glib-2.0 xkbcommon xkbcommon-x11 wayland-client wayland-cursor xcb fontconfig freetype; do
    local so
    so=$(ls /usr/lib64/lib$l.so.[0-9]* /usr/lib/x86_64-linux-gnu/lib$l.so.[0-9]* 2>/dev/null | head -1) || true
    [ -n "$so" ] && ln -sf "$so" "$W/libs/lib$l.so"
  done
}

build() {
  case $1 in
    glutter)
      (cd "$R" && go build -o "$W/bin/glutter" ./benchmarks/ui/glutter) ;;
    glutter@*)
      local ref=${1#glutter@} src="$W/src/${1//\//-}"
      rm -rf "$src" && mkdir -p "$src" &&
        git -C "$R" archive "$ref" | tar -x -C "$src" &&
        mkdir -p "$src/benchmarks/ui" && rm -rf "$src/benchmarks/ui/glutter" && cp -r "$U/glutter" "$src/benchmarks/ui/" &&
        (cd "$src" && go build -o "$(bin_of "$1")" ./benchmarks/ui/glutter) ;;
    gtk)
      links && gcc -O2 -Wall -o "$W/bin/gtk" "$U/gtk/main.c" -L"$W/libs" -lgtk-4 -lgobject-2.0 -lgio-2.0 -lm ;;
    flutter)
      local app="$W/flutter-app"
      [ -d "$app" ] || flutter create --platforms=linux --project-name b_flutter "$app" || return 1
      cp "$U/flutter/lib/main.dart" "$app/lib/main.dart"
      cp "$U/flutter/pubspec.yaml" "$app/"
      local get=(pub get)
      if [ -f "$U/flutter/pubspec.lock" ]; then cp "$U/flutter/pubspec.lock" "$app/" && get+=(--enforce-lockfile); fi
      rm -rf "$app/test"
      # The one change to the runner that flutter create makes: the window has the size of the other apps' windows.
      sed -i 's/gtk_window_set_default_size(window, 1280, 720);/gtk_window_set_default_size(window, 1280, 800);/' "$app/linux/runner/my_application.cc"
      grep -q 'gtk_window_set_default_size(window, 1280, 800);' "$app/linux/runner/my_application.cc" || { echo "the runner has no default size to change"; return 1; }
      (cd "$app" && flutter "${get[@]}" >/dev/null && flutter build linux --release) ;;
    egui | iced | gpui)
      links && cargo_args "$1" && CARGO_TARGET_DIR="$W/target/$1" RUSTFLAGS="-L $W/libs" \
        cargo build -q --release --locked "${CARGO_ARGS[@]}" --manifest-path "$U/$1/Cargo.toml" ;;
    *)
      echo "unknown app $1"; return 1 ;;
  esac
}

renice -n 19 -p $$ >/dev/null
status=0
for a in ${1:-glutter gtk egui iced gpui flutter}; do
  log="$W/build-${a//\//-}.log"
  if (build "$a") >"$log" 2>&1; then
    echo "$a built: $(bin_of "$a")"
  else
    echo "$a FAILED (the log is $log):"; tail -20 "$log"; status=1
  fi
done
exit $status
