//go:build linux

package filemap

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/material/fonts"
)

// TestMapFile: a file is mapped with its bytes; a missing or empty file fails with the route of its failure.
func TestMapFile(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{"font.ttf": fonts.Roboto(), "empty.ttf": nil}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		file  string
		want  []byte
		route string // the route of the failure; empty when MapFile succeeds
	}{
		{"a font file", "font.ttf", fonts.Roboto(), ""},
		{"an empty file", "empty.ttf", nil, "Mapper.MapFile.FileMapFailed"},
		{"a missing file", "missing.ttf", nil, "Mapper.MapFile.FileMapFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, unmap, err := Mapper{}.MapFile(filepath.Join(dir, tt.file))
			if tt.route != "" {
				appErr, ok := errors.FromError(err)
				if !ok {
					t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
				}
				if !appErr.HasRoute(tt.route) {
					t.Errorf("unexpected failure path: %s", appErr.Route())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, tt.want) {
				t.Errorf("the mapping has %d bytes that are not the file's %d", len(data), len(tt.want))
			}
			unmap()
		})
	}
}

// TestASystemFontThatIsMappedHoldsLittleOfTheHeap: a face of a font file that the Collection maps with this package
// holds less of the Go heap than half the file, where a face of the same file read holds more than the file
// (internal/text.TestASystemFontFromAMappedFileHoldsLittle has the cases of the Collection).
func TestASystemFontThatIsMappedHoldsLittleOfTheHeap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Roboto-Variable.ttf")
	size := int64(len(fonts.Roboto()))
	if err := os.WriteFile(path, fonts.Roboto(), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		mapper   text.FileMapper
		min, max int64
	}{
		{"mapped", Mapper{}, 0, size / 2},
		{"read", nil, size, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := text.NewCollection(text.CollectionOpts{Mapper: tt.mapper})
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			face, err := c.Face(context.Background(), text.FontFile{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			runtime.GC()
			runtime.ReadMemStats(&after)
			if _, ok := face.NominalGlyph('A'); !ok {
				t.Fatal("the face has no glyph for A")
			}
			held := int64(after.HeapAlloc) - int64(before.HeapAlloc)
			t.Logf("held %d bytes for a file of %d", held, size)
			if tt.max > 0 && held > tt.max {
				t.Errorf("the face holds %d bytes of the Go heap, more than %d", held, tt.max)
			}
			if held < tt.min {
				t.Errorf("the face holds %d bytes, less than %d: the read file's tables are not measured", held, tt.min)
			}
		})
	}
}
