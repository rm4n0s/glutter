# Sourced by the scripts of the benchmarks: the paths they share.
#
# BENCH_WORK is the folder outside the repository that holds what the comparisons fetch and build: the Flutter SDK and
# its caches, the caches and build folders of cargo, the three.js package, the binaries. It is
# ${XDG_CACHE_HOME:-$HOME/.cache}/glutter-bench unless set. Nothing is written into the repository.
R=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
W=${BENCH_WORK:-${XDG_CACHE_HOME:-$HOME/.cache}/glutter-bench}
mkdir -p "$W/bin"
export CARGO_HOME="$W/cargo"

# The Flutter release of docs/BENCHMARKS.md, and the three.js release of its 3D comparison.
FLUTTER_VERSION=${FLUTTER_VERSION:-3.50.2}
THREE_VERSION=${THREE_VERSION:-0.187.0}

# flutter runs the Flutter SDK of the work folder with its home, caches and settings kept there, and no analytics.
flutter() {
  HOME="$W/flutter-home" PUB_CACHE="$W/flutter-home/pub-cache" FLUTTER_SUPPRESS_ANALYTICS=true CI=true \
    "$W/flutter/bin/flutter" "$@"
}

# bin_of prints the binary of an app of the 2D comparison: glutter, glutter@<git ref>, flutter, egui, iced, gpui or gtk.
bin_of() {
  case $1 in
    glutter*) echo "$W/bin/${1//\//-}" ;; # a ref's slashes become dashes
    gtk) echo "$W/bin/gtk" ;;
    flutter) echo "$W/flutter-app/build/linux/x64/release/bundle/b_flutter" ;;
    *) echo "$W/target/$1/release/b-$1" ;;
  esac
}

# cargo_args sets CARGO_ARGS to the arguments that cargo needs for an app. gpui 0.2.2 reaches xattr 0.2.3 (through zed-async-tar),
# which uses libc::ENOATTR, a name that the libc crate no longer has on Linux, where the error is ENODATA: the app is
# built with a copy of xattr that says ENODATA (the lock file of ui/gpui names that copy), made here once.
cargo_args() {
  CARGO_ARGS=()
  if [ "$1" = gpui ]; then
    local x="$W/xattr-patched"
    if [ ! -f "$x/Cargo.toml" ]; then
      mkdir -p "$x" && curl -fsSL https://static.crates.io/crates/xattr/xattr-0.2.3.crate | tar -xz -C "$x" --strip-components=1 &&
        sed -i 's/::libc::ENOATTR;/::libc::ENODATA;/' "$x/src/sys/mod.rs"
    fi
    CARGO_ARGS=(--config "patch.crates-io.xattr.path=\"$x\"")
  fi
}
