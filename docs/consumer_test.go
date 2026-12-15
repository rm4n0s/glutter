package docs_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/consumertest"
	"github.com/rm4n0s/glutter/internal/iostool"
	"github.com/rm4n0s/glutter/material/fonts"
)

// TestAnotherModuleBuildsWithGlutter builds Glutter as a dependency of another module, as a program
// that is not Glutter's builds it: every package of the module (the examples and the tools too) and
// every Go block of the README and of the guide, for each system that Glutter builds for on this
// machine, and then runs the tests of the counter example in that module. Go reads the replace lines
// of the main module only, so a replace in Glutter's go.mod does nothing there: 1.20 to 1.21.1 did not
// build ("undefined: ot.BytesResource"; the owner's issue of 2026-12-07, step 75.1, SPEC D39).
//
// The module requires Glutter through a replace to this tree and its go.sum, and nothing is
// downloaded (GOPROXY=off): every module that it needs is one that Glutter needs.
func TestAnotherModuleBuildsWithGlutter(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the whole module for every system")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := consumertest.Module(t, root)
	targets := []struct {
		goos, goarch string
	}{
		{"linux", "amd64"},
		{"linux", "arm64"},
		{"windows", "amd64"},
		{"windows", "arm64"},
		{"js", "wasm"},
		{"darwin", "arm64"},
		{"darwin", "amd64"},
		{"android", "arm64"},
		{"android", "amd64"},
	}
	for _, tc := range targets {
		t.Run(tc.goos+"-"+tc.goarch, func(t *testing.T) {
			env := []string{"GOOS=" + tc.goos, "GOARCH=" + tc.goarch, "CGO_ENABLED=0"}
			if tc.goos == "android" {
				cc := ndkClang(tc.goarch)
				if cc == "" {
					t.Skip("the Android NDK was not found (ANDROID_NDK_HOME, or ANDROID_HOME/ndk)")
				}
				env = append(env, "CGO_ENABLED=1", "CC="+cc)
			}
			consumertest.Go(t, mod, env, "build", "github.com/rm4n0s/glutter/...", "./...")
			consumertest.Go(t, mod, env, "vet", "./...")
		})
	}
	// iOS builds only with cgo and the clang of Xcode, which only a Mac has (step 76.1): the module is built and
	// vetted with the environment of glutter-ios (iostool.Env), for the Simulator, as errcheck's iOS pass does, and
	// for a device.
	t.Run("ios-arm64", func(t *testing.T) {
		tc, err := iostool.CheckXcode(context.Background(), nil)
		if err != nil {
			t.Skipf("no Xcode here: %v", err)
		}
		for _, simulator := range []bool{true, false} {
			env := iostool.Env(tc, simulator)
			consumertest.Go(t, mod, env, "build", "github.com/rm4n0s/glutter/...", "./...")
			consumertest.Go(t, mod, env, "vet", "./...")
		}
	})
	t.Run("tests", func(t *testing.T) {
		consumertest.Go(t, mod, nil, "test", "-count=1", "-tags", "debug_mode", "./counter")
	})
	t.Run("Material Icons bytes in the README app", func(t *testing.T) {
		env := []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0"}
		for _, tc := range []struct {
			name      string
			tags      string
			wantIcons bool
		}{
			{name: "default", wantIcons: true},
			{name: "omit Material Icons", tags: "glutter_no_material_icons"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out := filepath.Join(t.TempDir(), "readme-counter")
				consumertest.Go(t, mod, env, "build", "-tags="+tc.tags, "-ldflags=-s -w", "-o", out, "./guide/readme_1")
				program, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				if contains := bytes.Contains(program, fonts.MaterialIcons()); contains != tc.wantIcons {
					t.Errorf("contains the Material Icons font = %v, want %v", contains, tc.wantIcons)
				}
				if !bytes.Contains(program, fonts.Roboto()) {
					t.Error("the README app does not contain its Roboto font")
				}
			})
		}
	})
}

// ndkClang returns the clang of the Android NDK for an architecture at the minimum API level (26,
// SPEC §24.1), as scripts/check-android.sh finds it, or "" when there is none.
func ndkClang(goarch string) string {
	ndk := os.Getenv("ANDROID_NDK_HOME")
	if ndk == "" {
		home := os.Getenv("ANDROID_HOME")
		if home == "" {
			home = os.Getenv("ANDROID_SDK_ROOT")
		}
		if home == "" {
			return ""
		}
		dirs, err := filepath.Glob(filepath.Join(home, "ndk", "*"))
		if err != nil || len(dirs) == 0 {
			return ""
		}
		sort.Slice(dirs, func(i, j int) bool { return versionLess(filepath.Base(dirs[i]), filepath.Base(dirs[j])) })
		ndk = dirs[len(dirs)-1]
	}
	triple := map[string]string{"arm64": "aarch64-linux-android", "amd64": "x86_64-linux-android"}[goarch]
	cc := filepath.Join(ndk, "toolchains", "llvm", "prebuilt", runtime.GOOS+"-x86_64", "bin", triple+"26-clang")
	if _, err := os.Stat(cc); err != nil {
		return ""
	}
	return cc
}

// versionLess compares two versions such as 29.0.9 and 30.0.1 number by number.
func versionLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if len(as[i]) != len(bs[i]) {
			return len(as[i]) < len(bs[i])
		}
		if as[i] != bs[i] {
			return as[i] < bs[i]
		}
	}
	return len(as) < len(bs)
}
