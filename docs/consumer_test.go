package docs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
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
	mod := consumerModule(t, root)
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
			goCmd(t, mod, env, "build", "github.com/rm4n0s/glutter/...", "./...")
			goCmd(t, mod, env, "vet", "./...")
		})
	}
	// iOS builds with the clang of Xcode, which only a Mac has (step 76.1 builds the module there).
	t.Run("tests", func(t *testing.T) {
		goCmd(t, mod, nil, "test", "-count=1", "-tags", "debug_mode", "./counter")
	})
}

// consumerModule writes the module of another program into a temporary directory: the counter
// example with its tests and goldens, and every Go block of the README and of the guide.
func consumerModule(t *testing.T, root string) string {
	t.Helper()
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goDirective := regexp.MustCompile(`(?m)^go \S+$`).Find(goMod)
	if goDirective == nil {
		t.Fatalf("go.mod of the repository has no go directive: %q", goMod)
	}
	goSum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	mod := t.TempDir()
	write := func(name string, data []byte) {
		path := filepath.Join(mod, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", []byte("module example.com/try\n\n"+string(goDirective)+"\n\nrequire github.com/rm4n0s/glutter v0.0.0\n\n"+
		"replace github.com/rm4n0s/glutter => "+root+"\n"))
	write("go.sum", goSum)
	names := []string{}
	for name, src := range docPrograms(t, root) {
		write(filepath.Join("guide", name, "main.go"), []byte(src))
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) < 10 {
		t.Fatalf("found %d Go blocks, want the 10 of the guide and the quick start", len(names))
	}
	counter := filepath.Join(root, "examples", "counter")
	for _, name := range []string{"main.go", "counter_test.go", filepath.Join("testdata", "goldens", "counter.png")} {
		data, err := os.ReadFile(filepath.Join(counter, name))
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join("counter", name), data)
	}
	goCmd(t, mod, nil, "mod", "tidy")
	return mod
}

// goCmd runs the go command in the module of another program, with nothing downloaded and no
// workspace, and fails the test with its output when it fails.
func goCmd(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=-mod=mod", "GOWORK=off", "GOSUMDB=off")
	cmd.Env = append(cmd.Env, env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %s with %v in the module of another program failed: %v\n%s", strings.Join(args, " "), env, err, out)
	}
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
