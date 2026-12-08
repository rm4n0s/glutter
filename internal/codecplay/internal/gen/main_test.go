package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/errors"
)

// fakeTool writes a program named ffmpeg into a directory of its own that exits with a status, and returns the directory. It
// skips the test where there is no sh.
func fakeTool(t *testing.T, status string) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh to run a stand-in program")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte("#!/bin/sh\nexit "+status+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestGeneratorErrorsHaveTheirRoutes(t *testing.T) {
	tests := []struct {
		name  string
		path  func(t *testing.T) string
		dir   func(t *testing.T) string
		route string
	}{
		{"no ffmpeg", func(t *testing.T) string { return t.TempDir() }, func(t *testing.T) string { return t.TempDir() },
			"run.CodecPlayGenFFmpegMissing"},
		{"ffmpeg fails", func(t *testing.T) string { return fakeTool(t, "1") }, func(t *testing.T) string { return t.TempDir() },
			"run.CodecPlayGenEncodeFailed"},
		{"no temporary directory", func(t *testing.T) string {
			t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
			return fakeTool(t, "0")
		}, func(t *testing.T) string { return t.TempDir() }, "run.CodecPlayGenWriteFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", tt.path(t))
			err := run(t.Context(), tt.dir(t))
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
