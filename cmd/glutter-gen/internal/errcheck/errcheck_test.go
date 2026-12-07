package errcheck

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/internal/iostool"
)

// fixtureModule writes a module with the path of Glutter, so that the checker treats its
// packages as the module's, and with the dependency on rm4n0s/errors of the real module.
func fixtureModule(t *testing.T, files map[string]string) string {
	t.Helper()
	repo := filepath.Join("..", "..", "..", "..")
	goMod, err := os.ReadFile(filepath.Join(repo, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goSum, err := os.ReadFile(filepath.Join(repo, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	var version, goDirective string
	for _, line := range strings.Split(string(goMod), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "go "):
			goDirective = line
		case strings.HasPrefix(line, "github.com/rm4n0s/errors "):
			version = strings.Fields(line)[1]
		}
	}
	if version == "" || goDirective == "" {
		t.Fatalf("go.mod of the repository has no go directive or no rm4n0s/errors: %q", goMod)
	}
	root := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module "+modulePath+"\n\n"+goDirective+"\n\nrequire github.com/rm4n0s/errors "+version+"\n")
	write("go.sum", string(goSum))
	for name, content := range files {
		write(name, content)
	}
	return root
}

// check returns the violations as "rule Func" lines, without the tag-literal ones unless
// literals is true.
func check(t *testing.T, files map[string]string, literals bool) []string {
	t.Helper()
	root := fixtureModule(t, files)
	vs, err := CheckModule(context.Background(), root, []Pass{{GOOS: "linux", GOARCH: "amd64"}})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, v := range vs {
		if v.Rule == RuleTagLiteral && !literals {
			continue
		}
		out = append(out, v.Rule+" "+v.Func)
	}
	sort.Strings(out)
	return out
}

const violations = `package fix

import (
	stdErrors "errors"
	"fmt"
	"os"
	"strings"

	"github.com/rm4n0s/errors"
)

var sentinel = errors.New("Sentinel", "bad")

var fine = &errors.Error{Tag: "Fine"}

var _ = stdErrors.Join

func helper() error { return errors.New("Helper", "x") }

func panicHelper() { panic(errors.New("Panic", "x")) }

func chainNew() error { return errors.New("ChainNew", "x").SetMetadata("a", 1) }

func chainTwice(err error) error {
	return errors.NewErr("ChainTwice", err).SetMetadata("a", 1).SetMetadata("b", 2)
}

func oddPairs(n int) error {
	if n > 0 {
		return errors.New("OddPairs", "x", "a")
	}
	return nil
}

func numberKey(n int) error {
	if n > 0 {
		return errors.New("NumberKey", "x", 1, "a")
	}
	return nil
}

func format() error { return fmt.Errorf("x") }

func untagged(path string) error {
	_, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return nil
}

func inner(path string) error {
	_, err := os.ReadFile(path)
	if err != nil {
		return errors.NewErr("Inner", err)
	}
	return nil
}

func rewrap(path string) error {
	if err := inner(path); err != nil {
		return errors.NewErr("Rewrap", err)
	}
	return nil
}

func rewrapf(path string) error {
	if err := inner(path); err != nil {
		return errors.NewErrf("Rewrapf", "context: %w", err)
	}
	return nil
}

func branch(err error) bool {
	appErr, ok := errors.FromError(err)
	if !ok {
		return strings.Contains(err.Error(), "boom")
	}
	switch appErr.Tag {
	case "A":
		return true
	}
	return appErr.Tag == "B" || appErr.Message == "m"
}

func logged(err *errors.Error) any { return err.ToJson() }
`

const clean = `package fix

import (
	stdErrors "errors"
	"os"

	"github.com/rm4n0s/errors"
)

const (
	tagReadFailed = "ReadFailed"
	tagTooBig     = "TooBig"
)

var sentinel = &errors.Error{Tag: tagTooBig}

var _ = stdErrors.Join

func read(path string) error {
	if _, err := os.ReadFile(path); err != nil {
		return errors.NewErr(tagReadFailed, err).SetMetadata("path", path, "mode", "r")
	}
	return nil
}

func size(n int) error {
	if n > 10 {
		return errors.New(tagTooBig, "too big", "n", n)
	}
	return nil
}

func load(path string, n int) error {
	if err := read(path); err != nil {
		return err
	}
	return size(n)
}

func tooBig(err error) bool {
	appErr, ok := errors.FromError(err)
	return (ok && appErr.Tag == tagTooBig) || errors.Is(err, sentinel)
}

func addLater(err *errors.Error, id int) *errors.Error { return err.SetMetadata("id", id) }

func validate(n int) error {
	if n < 0 {
		return errors.New(tagTooBig, "negative", "n", n)
	}
	return nil
}
`

func TestRules(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name:  "every rule fires once, in the function that holds the code",
			files: map[string]string{"fix/fix.go": violations},
			want: []string{
				"error-helper helper",
				"error-helper panicHelper",
				"error-rewrap rewrap",
				"error-rewrap rewrapf",
				"error-tojson logged",
				"error-untagged format",
				"error-untagged untagged",
				"fmt-errorf format",
				"metadata-chain chainNew",
				"metadata-chain chainTwice",
				"metadata-pairs numberKey",
				"metadata-pairs oddPairs",
				"sentinel-ctor -",
				"tag-branch branch",
				"tag-branch branch",
				"tag-branch branch",
				"tag-branch branch",
			},
		},
		{
			name:  "code that follows the rules has no violation",
			files: map[string]string{"fix/fix.go": clean},
		},
		{
			name: "a copy of another module is not checked, and its errors come from outside",
			files: map[string]string{
				"internal/third_party/lib/lib.go": `package lib

import "fmt"

func Open() error { return fmt.Errorf("bad") }
`,
				"fix/fix.go": `package fix

import (
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/third_party/lib"
)

func wrapped() error {
	if err := lib.Open(); err != nil {
		return errors.NewErr(tagOpen, err)
	}
	return nil
}

func untagged() error { return lib.Open() }

const tagOpen = "Open"
`},
			want: []string{"error-untagged untagged"},
		},
		{
			name: "the standard errors package needs an alias",
			files: map[string]string{"fix/fix.go": `package fix

import "errors"

var _ = errors.Join
`},
			want: []string{"std-errors -"},
		},
		{
			name: "a test file may compare a tag or a message with a string, and call ToJson",
			files: map[string]string{
				"fix/fix.go": clean,
				"fix/fix_test.go": `package fix

import (
	"testing"

	"github.com/rm4n0s/errors"
)

func TestReplay(t *testing.T) {
	err := errors.New(tagTooBig, "x")
	if err.ToJson().Tag != tagTooBig || err.Tag != "TooBig" || err.Message != "x" {
		t.Fatal("tag")
	}
}
`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := check(t, tt.files, false)
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("violations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestTagLiteral(t *testing.T) {
	got := check(t, map[string]string{"fix/fix.go": `package fix

import "github.com/rm4n0s/errors"

const tagOK = "OK"

func a(n int) error {
	if n > 0 {
		return errors.New("Literal", "x")
	}
	return nil
}

func b(n int) error {
	if n > 0 {
		return errors.New(tagOK, "x")
	}
	return nil
}

func c(n int) error {
	if n > 0 {
		return errors.NewErrf(prefix()+"Dynamic", "x")
	}
	return nil
}

func prefix() string { return "p" }
`}, true)
	want := []string{"tag-literal a"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// TestAsyncInGoroutine: errors.Async belongs to the goroutine that hands the work off (R7).
func TestAsyncInGoroutine(t *testing.T) {
	got := check(t, map[string]string{"fix/fix.go": `package fix

import "github.com/rm4n0s/errors"

const tagWork = "Work"

func work(n int) error {
	if n > 0 {
		return errors.New(tagWork, "x", "n", n)
	}
	return nil
}

func inside(n int) error {
	ch := make(chan error, 1)
	go func() { ch <- errors.Async(func() error { return work(n) })() }()
	return <-ch
}

func recoverInside(n int) error {
	ch := make(chan error, 1)
	go func() {
		run := errors.AsyncRecover(func() error { return work(n) })
		ch <- run()
	}()
	return <-ch
}

func outside(n int) error {
	ch := make(chan error, 1)
	run := errors.Async(func() error { return work(n) })
	go func() { ch <- run() }()
	return <-ch
}

func send(ch chan<- error, run func() error) { ch <- run() }

func asArgument(n int) error {
	ch := make(chan error, 1)
	go send(ch, errors.Async(func() error { return work(n) }))
	return <-ch
}
`}, false)
	want := []string{"async-in-goroutine inside", "async-in-goroutine recoverInside"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestRunReportsAndAccepts(t *testing.T) {
	// One pass is enough for the fixture, and the test must not need an NDK.
	passes := []Pass{{GOOS: "linux", GOARCH: "amd64"}}
	root := fixtureModule(t, map[string]string{"fix/fix.go": violations})
	allowDir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(allowDir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	tests := []struct {
		name      string
		args      []string
		wantTag   string
		wantRoute string
		wantOut   string
	}{
		{"violations", []string{"-root", root}, "ErrCheckViolations", "run.ErrCheckViolations", "[error-helper] helper"},
		{"stale line of the allow file", []string{"-root", root, "-allow", write("stale", "error-helper nowhere.go:nothing\n")}, "ErrCheckViolations", "run.ErrCheckViolations", "the allow file lists a violation that is gone"},
		{"unknown flag", []string{"-nope"}, "ErrCheckBadFlags", "run.ErrCheckBadFlags", ""},
		{"missing allow file", []string{"-root", root, "-allow", filepath.Join(allowDir, "missing")}, "ErrCheckAllowUnreadable", "ReadAllow.ErrCheckAllowUnreadable", ""},
		{"bad line of the allow file", []string{"-root", root, "-allow", write("bad", "error-helper\n")}, "ErrCheckAllowSyntax", "ReadAllow.ErrCheckAllowSyntax", ""},
		{"root that does not exist", []string{"-root", filepath.Join(allowDir, "nowhere")}, "ErrCheckListFailed", "checkPass.ErrCheckListFailed", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(tt.args, &out, passes)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if appErr.Tag != tt.wantTag {
				t.Errorf("Tag = %q, want %q", appErr.Tag, tt.wantTag)
			}
			if !appErr.HasRoute(tt.wantRoute) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("output %q does not contain %q", out.String(), tt.wantOut)
			}
		})
	}

	t.Run("the allow file accepts a violation by rule, file and function", func(t *testing.T) {
		vs, err := CheckModule(context.Background(), root, []Pass{{GOOS: "linux", GOARCH: "amd64"}})
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, v := range vs {
			lines = append(lines, v.Key()+" # "+v.Message)
		}
		allow := write("all", strings.Join(lines, "\n")+"\n")
		var out bytes.Buffer
		if err := run([]string{"-root", root, "-allow", allow}, &out, passes); err != nil {
			t.Fatalf("run failed: %v\n%s", err, out.String())
		}
		if !strings.Contains(out.String(), "0 violations") {
			t.Errorf("output = %q", out.String())
		}
	})
}

func TestViolationFormat(t *testing.T) {
	v := Violation{Rule: RuleErrorHelper, File: "a/b.go", Func: "T.f", Line: 7, Message: "m"}
	if got, want := v.Key(), "error-helper a/b.go:T.f"; got != want {
		t.Errorf("Key = %q, want %q", got, want)
	}
	if got, want := v.String(), "a/b.go:7: [error-helper] T.f: m"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
}

// TestTheModuleKeepsTheErrorRules runs the check on the module itself: code that breaks a
// rule of rm4n0s/errors fails here, unless cmd/glutter-gen/errcheck.allow accepts it.
func TestTheModuleKeepsTheErrorRules(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks the whole module")
	}
	root := filepath.Join("..", "..", "..", "..")
	allow, err := ReadAllow(filepath.Join(root, "cmd", "glutter-gen", "errcheck.allow"))
	if err != nil {
		t.Fatal(err)
	}
	passes := DefaultPasses
	if _, err := ndkClang(os.Getenv, AndroidPass.GOARCH); err != nil {
		// Without an NDK the *_android.go files cannot be read; scripts/check-android.sh and
		// the errcheck command fail in that case (SPEC §24.13).
		t.Logf("the Android pass is left out: %v", err)
		passes = WithoutAndroid(DefaultPasses)
	}
	if _, err := iostool.CheckXcode(context.Background(), nil); err != nil {
		// Without Xcode the *_ios.go files cannot be read; the Mac runs them, and the errcheck command leaves the pass out too.
		t.Logf("the iOS pass is left out: %v", err)
		passes = WithoutIOS(passes)
	}
	vs, err := CheckModule(context.Background(), root, passes)
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, v := range vs {
		if allow[v.Key()] {
			used[v.Key()] = true
			continue
		}
		t.Errorf("%s", v)
	}
	for key := range allow {
		if !used[key] {
			t.Errorf("the allow file lists %q, which is not a violation any more", key)
		}
	}
}

// TestNDKClang finds the NDK's clang the way scripts/check-android.sh does, and fails with
// ErrCheckAndroidNDKNotFound, with the install command, when there is none.
func TestNDKClang(t *testing.T) {
	tree := func(t *testing.T, versions ...string) string {
		home := t.TempDir()
		for _, v := range versions {
			bin := filepath.Join(home, "ndk", v, "toolchains", "llvm", "prebuilt", ndkHostTag(), "bin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, "aarch64-linux-android26-clang"), nil, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		return home
	}
	tests := []struct {
		name    string
		env     func(t *testing.T) map[string]string
		goarch  string
		wantEnd string // the end of the clang's path
		wantErr bool
	}{
		{name: "the newest NDK of the SDK", goarch: "arm64", wantEnd: filepath.Join("ndk", "30.0.1", "toolchains", "llvm", "prebuilt", ndkHostTag(), "bin", "aarch64-linux-android26-clang"),
			env: func(t *testing.T) map[string]string {
				return map[string]string{"ANDROID_HOME": tree(t, "29.0.9", "30.0.1")}
			}},
		{name: "ANDROID_SDK_ROOT is used when ANDROID_HOME is not set", goarch: "arm64", wantEnd: "aarch64-linux-android26-clang",
			env: func(t *testing.T) map[string]string { return map[string]string{"ANDROID_SDK_ROOT": tree(t, "30.0.1")} }},
		{name: "ANDROID_NDK_HOME wins", goarch: "arm64", wantEnd: filepath.Join("pinned", "toolchains", "llvm", "prebuilt", ndkHostTag(), "bin", "aarch64-linux-android26-clang"),
			env: func(t *testing.T) map[string]string {
				home := tree(t, "30.0.1")
				pinned := filepath.Join(home, "pinned")
				if err := os.Rename(filepath.Join(home, "ndk", "30.0.1"), pinned); err != nil {
					t.Fatal(err)
				}
				return map[string]string{"ANDROID_NDK_HOME": pinned, "ANDROID_HOME": home}
			}},
		{name: "no SDK", goarch: "arm64", wantErr: true, env: func(t *testing.T) map[string]string { return nil }},
		{name: "an SDK without an NDK", goarch: "arm64", wantErr: true,
			env: func(t *testing.T) map[string]string { return map[string]string{"ANDROID_HOME": t.TempDir()} }},
		{name: "an NDK without the clang of the architecture", goarch: "amd64", wantErr: true,
			env: func(t *testing.T) map[string]string { return map[string]string{"ANDROID_HOME": tree(t, "30.0.1")} }},
		{name: "an architecture with no triple", goarch: "riscv64", wantErr: true,
			env: func(t *testing.T) map[string]string { return map[string]string{"ANDROID_HOME": tree(t, "30.0.1")} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := tt.env(t)
			got, err := ndkClang(func(k string) string { return env[k] }, tt.goarch)
			if tt.wantErr {
				appErr, ok := errors.FromError(err)
				if !ok {
					t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
				}
				if !appErr.HasRoute("ndkClang." + TagErrCheckAndroidNDKNotFound) {
					t.Errorf("unexpected failure path: %s", appErr.Route())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(got, tt.wantEnd) {
				t.Errorf("clang = %s, want it to end with %s", got, tt.wantEnd)
			}
		})
	}
}

// TestNDKClangNamesTheInstallCommand checks the metadata of the error for a missing NDK.
func TestNDKClangNamesTheInstallCommand(t *testing.T) {
	_, err := ndkClang(func(string) string { return "" }, "arm64")
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
	}
	if got, _ := appErr.Metadata["install"].(string); !strings.HasPrefix(got, "sdkmanager ") {
		t.Errorf("install = %q, want an sdkmanager command (route %s)", got, appErr.Route())
	}
}

// TestAndroidPassWithoutAnNDK checks the route of the error that the Android pass gives when the
// NDK is missing: CheckModule stops before it lists anything.
func TestAndroidPassWithoutAnNDK(t *testing.T) {
	t.Setenv("ANDROID_NDK_HOME", "")
	t.Setenv("ANDROID_HOME", "")
	t.Setenv("ANDROID_SDK_ROOT", "")
	_, err := CheckModule(context.Background(), t.TempDir(), []Pass{AndroidPass})
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
	}
	if !appErr.HasRoute("CheckModule->checkPass->ndkClang." + TagErrCheckAndroidNDKNotFound) {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
}

// TestDefaultPassesCoverEveryBuild checks that the default passes read the files of each target:
// Linux, the web, the display, browser and Wine tests of the host, Android, and Windows with the
// tag of the tests that run in Wine (SPEC §14.4, §25.13).
func TestDefaultPassesCoverEveryBuild(t *testing.T) {
	tests := []struct {
		name         string
		goos, goarch string
		tag          string // a tag that the pass must have; empty means any
	}{
		{"Linux", "linux", "amd64", ""},
		{"the web", "js", "wasm", ""},
		{"the display and browser tests", "linux", "amd64", "glutter_display"},
		{"the browser tests", "linux", "amd64", "glutter_browser"},
		{"the host-side Wine tests", "linux", "amd64", "glutter_wine"},
		{"Android", "android", "arm64", ""},
		{"Windows with the Wine tests", "windows", "amd64", "glutter_wine"},
		{"macOS with the display tests", "darwin", "arm64", "glutter_display"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, p := range DefaultPasses {
				if p.GOOS != tt.goos || p.GOARCH != tt.goarch {
					continue
				}
				if tt.tag == "" || slices.Contains(p.Tags, tt.tag) {
					return
				}
			}
			t.Errorf("no default pass for %s/%s with the tag %q", tt.goos, tt.goarch, tt.tag)
		})
	}
}

// TestWithoutAndroid checks that only the Android pass is left out of a list.
func TestWithoutAndroid(t *testing.T) {
	got := WithoutAndroid(DefaultPasses)
	if len(got) != len(DefaultPasses)-1 {
		t.Fatalf("len = %d, want %d", len(got), len(DefaultPasses)-1)
	}
	for _, p := range got {
		if p.GOOS == "android" {
			t.Errorf("the Android pass is still there: %+v", p)
		}
	}
	if len(DefaultPasses) != len(WithoutAndroid(append(WithoutAndroid(DefaultPasses), AndroidPass)))+1 {
		t.Error("WithoutAndroid of a list that has one Android pass should drop exactly one")
	}
}

// TestRunSkipAndroid checks that -skip-android lets the command run on a machine with no NDK, says
// so, and still reports the violations of the other passes; without the flag the same machine fails
// with ErrCheckAndroidNDKNotFound.
func TestRunSkipAndroid(t *testing.T) {
	t.Setenv("ANDROID_NDK_HOME", "")
	t.Setenv("ANDROID_HOME", "")
	t.Setenv("ANDROID_SDK_ROOT", "")
	root := fixtureModule(t, map[string]string{"fix/fix.go": violations})
	passes := []Pass{{GOOS: "linux", GOARCH: "amd64"}, AndroidPass}

	var out bytes.Buffer
	err := run([]string{"-root", root, "-skip-android"}, &out, passes)
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	if appErr.Tag != tagErrCheckViolations || !appErr.HasRoute("run."+tagErrCheckViolations) {
		t.Errorf("tag %q, route %s", appErr.Tag, appErr.Route())
	}
	if !strings.Contains(out.String(), "the Android pass is left out") || !strings.Contains(out.String(), "[error-helper] helper") {
		t.Errorf("output = %q", out.String())
	}

	out.Reset()
	err = run([]string{"-root", root}, &out, passes)
	appErr, ok = errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	if !appErr.HasRoute("run->CheckModule->checkPass->ndkClang." + TagErrCheckAndroidNDKNotFound) {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
}

// TestWithoutIOS checks that only the iOS pass is left out of a list, and that the default passes have it with the tag of the
// Simulator tests, so that the *_ios.go files are read.
func TestWithoutIOS(t *testing.T) {
	got := WithoutIOS(DefaultPasses)
	if len(got) != len(DefaultPasses)-1 {
		t.Fatalf("%d passes, want one less than %d", len(got), len(DefaultPasses))
	}
	for _, p := range got {
		if p.GOOS == "ios" {
			t.Errorf("the iOS pass is still there: %+v", p)
		}
	}
	if IOSPass.GOOS != "ios" || IOSPass.GOARCH != "arm64" || len(IOSPass.Tags) != 1 || IOSPass.Tags[0] != "glutter_ios" {
		t.Errorf("IOSPass = %+v", IOSPass)
	}
	found := false
	for _, p := range DefaultPasses {
		found = found || p.GOOS == "ios"
	}
	if !found {
		t.Error("the default passes have no iOS pass")
	}
}
