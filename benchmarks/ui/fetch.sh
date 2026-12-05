#!/usr/bin/env bash
# fetch.sh [toolkits]: fetches what the apps of the other toolkits need into BENCH_WORK (../env.sh): the crates of
# egui, iced and gpui at the versions of their lock files, and the Flutter SDK. The default is all of them:
# "egui iced gpui flutter". GTK needs only the GTK 4 library of the system.
set -euo pipefail
. "$(dirname "$0")/../env.sh"
for n in ${1:-egui iced gpui flutter}; do
  case $n in
    flutter)
      if [ ! -x "$W/flutter/bin/flutter" ]; then
        git clone -q --depth 1 --branch "$FLUTTER_VERSION" https://github.com/flutter/flutter.git "$W/flutter"
      fi
      flutter --version
      flutter precache --linux
      ;;
    *)
      cargo_args "$n"
      cargo fetch --locked "${CARGO_ARGS[@]}" --manifest-path "$R/benchmarks/ui/$n/Cargo.toml"
      echo "$n fetched"
      ;;
  esac
done
