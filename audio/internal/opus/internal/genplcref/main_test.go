package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/errors"
)

// fakeCompiler writes a program that exits with a status into a directory of its own and returns its path. It skips the test
// where there is no sh.
func fakeCompiler(t *testing.T, status string) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh to run a stand-in program")
	}
	path := filepath.Join(t.TempDir(), "cc")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit "+status+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeReference makes the files that run looks for in reference/opus and in the test vectors, and returns their directories.
func fakeReference(t *testing.T) (reference, vectors string) {
	t.Helper()
	reference, vectors = t.TempDir(), t.TempDir()
	for _, f := range []string{filepath.Join(reference, "celt", "celt_decoder.c"), filepath.Join(vectors, "testvector01.bit")} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return reference, vectors
}

func TestGeneratorErrorsHaveTheirRoutes(t *testing.T) {
	tests := []struct {
		name     string
		compiler func(t *testing.T) string
		dirs     func(t *testing.T) (string, string)
		// out is where the files are written, t.TempDir() when nil.
		out   func(t *testing.T) string
		route string
	}{
		{"no compiler", func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing-cc") }, fakeReference, nil,
			"run.OpusGenCompilerMissing"},
		{"no reference/opus", func(t *testing.T) string { return fakeCompiler(t, "0") },
			func(t *testing.T) (string, string) { return t.TempDir(), t.TempDir() }, nil, "run.OpusGenReferenceMissing"},
		{"no test vectors", func(t *testing.T) string { return fakeCompiler(t, "0") },
			func(t *testing.T) (string, string) {
				reference, _ := fakeReference(t)
				return reference, t.TempDir()
			}, nil, "run.OpusGenReferenceMissing"},
		{"the build fails", func(t *testing.T) string { return fakeCompiler(t, "1") }, fakeReference, nil,
			"run.OpusGenBuildFailed"},
		{"the harness does not run", func(t *testing.T) string { return fakeCompiler(t, "0") }, fakeReference, nil,
			"run.OpusGenBuildFailed"},
		{"the output cannot be made", func(t *testing.T) string { return fakeCompiler(t, "0") }, fakeReference,
			func(t *testing.T) string {
				file := filepath.Join(t.TempDir(), "file")
				if err := os.WriteFile(file, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				return filepath.Join(file, "testdata")
			}, "run.OpusGenWriteFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CC", tt.compiler(t))
			reference, vectors := tt.dirs(t)
			out := t.TempDir()
			if tt.out != nil {
				out = tt.out(t)
			}
			err := run(t.Context(), reference, vectors, out)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}
