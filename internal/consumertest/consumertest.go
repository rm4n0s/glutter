// Package consumertest writes the module of another program that uses Glutter, as a visitor of the site makes one with
// `go get` (step 75.1, SPEC D39, §17): a module `example.com/try` in a temporary directory that requires Glutter through a
// replace to this tree, with the counter example (its tests and golden) in `counter/` and every Go block of the README and of
// the guide in `guide/`. Go reads the replace lines of the main module only, so the module builds Glutter as another program
// would. Nothing is downloaded (GOPROXY=off): every module that it needs is one that Glutter needs. The docs tests build it for
// every system (`docs.TestAnotherModuleBuildsWithGlutter`), and the Mac's runners build and start its counter with
// glutter-macos and glutter-ios (step 76.1). It imports `testing`, so no program imports it.
//
// Flutter: no counterpart
package consumertest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Header turns a fragment of declarations of the guide into a program: the packages that the
// guide says it leaves out, and a use of each of them so that the fragment need not use all.
//
// Flutter: no counterpart
const Header = `package main

import (
	"context"
	"strconv"
	"time"

	"github.com/rm4n0s/glutter/animation"
	"github.com/rm4n0s/glutter/foundation"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/offscreen"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/svg"
	"github.com/rm4n0s/glutter/ui"
)

var (
	_ = context.Background
	_ = strconv.Itoa
	_ = time.Second
	_ animation.Animation[float64]
	_ foundation.Key
	_ painting.EdgeInsets
	_ rendering.Box
	_ = svg.Parse
	_ = offscreen.NewView
	_ ui.Color
)

func main() {}

`

// goBlock finds the Go blocks of a Markdown document.
var goBlock = regexp.MustCompile("(?s)```go\n(.*?)```")

// Programs returns every Go block of the README and of the guide as a program, by a name made
// of the document and the block's number: a block that starts with "package" is a program of its
// own, any other is wrapped by Header.
//
// Flutter: no counterpart
func Programs(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, doc := range []string{"README.md", filepath.Join("docs", "GUIDE.md")} {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			t.Fatal(err)
		}
		for i, m := range goBlock.FindAllStringSubmatch(string(data), -1) {
			src := m[1]
			if strings.HasPrefix(src, "import ") {
				continue // the import line that the text shows is not a program
			}
			if !strings.HasPrefix(src, "package ") {
				src = Header + src
			}
			out[fmt.Sprintf("%s_%d", strings.TrimSuffix(strings.ToLower(filepath.Base(doc)), ".md"), i+1)] = src
		}
	}
	return out
}

// Module writes the module of another program into a temporary directory of the test and returns
// it: the counter example with its tests and goldens in `counter/`, and every Go block of the README
// and of the guide in `guide/`. root is the root of Glutter's module.
//
// Flutter: no counterpart
func Module(t *testing.T, root string) string {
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
	for name, src := range Programs(t, root) {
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
	Go(t, mod, nil, "mod", "tidy")
	return mod
}

// Go runs the go command in the module of another program, with nothing downloaded and no
// workspace, and fails the test with its output when it fails. env is added to the environment.
//
// Flutter: no counterpart
func Go(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), Env()...)
	cmd.Env = append(cmd.Env, env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %s with %v in the module of another program failed: %v\n%s", strings.Join(args, " "), env, err, out)
	}
}

// Env is what the go command gets in the module of another program, after the environment of the
// test: nothing downloaded, no checksum database and no workspace. A test that runs a program which
// runs the go command itself (glutter-macos, glutter-ios) gives it this too.
//
// Flutter: no counterpart
func Env() []string {
	return []string{"GOPROXY=off", "GOFLAGS=-mod=mod", "GOWORK=off", "GOSUMDB=off"}
}
