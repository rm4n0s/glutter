package text

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/material/fonts"
)

// memMapper is a FileMapper over bytes that the test read before it measured, as a mapping is memory that the Go heap
// does not count. It counts the maps and unmaps; fail makes every map fail.
type memMapper struct {
	data          map[string][]byte
	fail          bool
	maps, unmaps  atomic.Int32
	unmappedPaths chan string
}

func (m *memMapper) MapFile(path string) ([]byte, func(), error) {
	if m.fail {
		return nil, nil, errors.New(tagTestMapFailed, "the test's mapper fails", "path", path)
	}
	m.maps.Add(1)
	return m.data[path], func() {
		m.unmaps.Add(1)
		if m.unmappedPaths != nil {
			m.unmappedPaths <- path
		}
	}, nil
}

// heldBy returns the bytes of the Go heap that the value that open returns holds, after collections.
func heldBy[T any](open func() T) (int64, T) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	v := open()
	runtime.GC()
	runtime.ReadMemStats(&after)
	return int64(after.HeapAlloc) - int64(before.HeapAlloc), v
}

// TestASystemFontFromAMappedFileHoldsLittle: a face of a system font whose file the platform maps holds no copy of the
// file's tables (step 73.6), and with the glyphs parsed when they are asked for, less of the Go heap than half the
// file: 0.84 MB for Roboto-Variable's 2.35 MB, where a file that is read holds more than its size (3.1 MB). What is
// left is what go-text parses when a font is opened, most of it the anchors of GPOS (0.5 MB) and the variation
// store (0.2 MB). A file that cannot be mapped is read; a mapped file that is not a font fails and is unmapped at once.
func TestASystemFontFromAMappedFileHoldsLittle(t *testing.T) {
	dir := t.TempDir()
	roboto := filepath.Join(dir, "Roboto-Variable.ttf")
	notFont := filepath.Join(dir, "not-a-font.ttf")
	size := int64(len(fonts.Roboto()))
	for path, data := range map[string][]byte{roboto: fonts.Roboto(), notFont: []byte("this is not a font file at all")} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name     string
		mapper   bool
		fail     bool
		path     string
		maxHeld  int64 // the most the face may hold; 0 for no bound
		minHeld  int64 // the least it holds (the read file's tables), so that the measure tells the two apart; 0 for no bound
		wantErr  bool
		wantMaps int32
		unmaps   int32
	}{
		{"mapped", true, false, roboto, size / 2, 0, false, 1, 0},
		{"read, with no mapper", false, false, roboto, 0, size, false, 0, 0},
		{"read, when the map fails", true, true, roboto, 0, size, false, 0, 0},
		{"a mapped file that is not a font", true, false, notFont, 0, 0, true, 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(tt.path)
			if err != nil {
				t.Fatal(err)
			}
			m := &memMapper{data: map[string][]byte{tt.path: data}, fail: tt.fail}
			var opts CollectionOpts
			if tt.mapper {
				opts.Mapper = m
			}
			c := NewCollection(opts)
			var faceErr error
			held, face := heldBy(func() any {
				f, err := c.Face(context.Background(), FontFile{Path: tt.path})
				faceErr = err
				return f
			})
			runtime.KeepAlive(face)
			runtime.KeepAlive(data)
			t.Logf("held %d bytes for a file of %d", held, size)
			if tt.wantErr {
				appErr, ok := errors.FromError(faceErr)
				if !ok {
					t.Fatalf("expected *errors.Error, got %T (%v)", faceErr, faceErr)
				}
				if !appErr.HasRoute("Collection.Face->Collection.load->parseFont.FontLoadFailed") {
					t.Errorf("unexpected failure path: %s", appErr.Route())
				}
			} else if faceErr != nil {
				t.Fatal(faceErr)
			}
			if tt.maxHeld > 0 && held > tt.maxHeld {
				t.Errorf("the face holds %d bytes of the Go heap, more than %d (half the file)", held, tt.maxHeld)
			}
			if tt.minHeld > 0 && held < tt.minHeld {
				t.Errorf("the face holds %d bytes, less than %d: the read file's tables are not measured", held, tt.minHeld)
			}
			if got := m.maps.Load(); got != tt.wantMaps {
				t.Errorf("%d maps, want %d", got, tt.wantMaps)
			}
			if got := m.unmaps.Load(); got != tt.unmaps {
				t.Errorf("%d unmaps, want %d", got, tt.unmaps)
			}
			// The cleanup of a mapped font holds the bytes until it runs: the next case measures without them. The
			// collection and the face are no longer used, so the collector may take them.
			for deadline := time.Now().Add(10 * time.Second); m.unmaps.Load() < m.maps.Load(); {
				if time.Now().After(deadline) {
					t.Fatal("the mapping was not given back after the collection was gone")
				}
				runtime.GC()
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}

// TestAMappedFontIsUnmappedWithItsFaces: the mapping of a font file lives as long as the font parsed from it, which
// the collection and its faces hold; when nothing holds them it is unmapped.
func TestAMappedFontIsUnmappedWithItsFaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Roboto-Variable.ttf")
	if err := os.WriteFile(path, fonts.Roboto(), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &memMapper{data: map[string][]byte{path: fonts.Roboto()}, unmappedPaths: make(chan string, 1)}
	open := func() {
		c := NewCollection(CollectionOpts{Mapper: m})
		for _, vs := range [][]Variation{nil, {{Tag: "wght", Value: 700}}} {
			face, err := c.Face(context.Background(), FontFile{Path: path}, vs...)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := face.NominalGlyph('A'); !ok {
				t.Fatal("the mapped face has no glyph for A")
			}
		}
		if got := m.unmaps.Load(); got != 0 {
			t.Fatalf("unmapped %d times while the collection holds the font", got)
		}
	}
	open()
	if got := m.maps.Load(); got != 1 {
		t.Errorf("%d maps for two faces of one font, want 1", got)
	}
	deadline := time.After(10 * time.Second)
	for {
		runtime.GC()
		select {
		case got := <-m.unmappedPaths:
			if got != path {
				t.Errorf("unmapped %q, want %q", got, path)
			}
			return
		case <-deadline:
			t.Fatal("the mapping was not given back after the collection and its faces were gone")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

const tagTestMapFailed = "TestMapFailed"
