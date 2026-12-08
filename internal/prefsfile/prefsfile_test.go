package prefsfile

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
)

// newStore makes a store in a temporary folder and returns it with the path of its file.
func newStore(t *testing.T, fs FS) (*Store, string) {
	t.Helper()
	s := New(fake.NewPaths(t.Cleanup), fs)
	path, err := s.Path(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

// A file as shared_preferences_linux and shared_preferences_windows write it (json.encode of the legacy store's map: no spaces, a double
// with its fraction), made by hand from their source.
const flutterFile = `{"flutter.counter":7,"flutter.volume":0.5,"flutter.scale":2.0,"flutter.name":"Ada \"the first\"","flutter.dark":false,"flutter.recent":["a.txt","b.txt"],"flutter.big":1e+21}`

func TestReadsTheFileOfFlutter(t *testing.T) {
	s, path := newStore(t, FS{})
	if err := os.WriteFile(path, []byte(flutterFile), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"flutter.counter": int64(7), "flutter.volume": 0.5, "flutter.scale": 2.0, "flutter.name": `Ada "the first"`,
		"flutter.dark": false, "flutter.recent": []string{"a.txt", "b.txt"}, "flutter.big": 1e21}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("All = %#v\nwant %#v", got, want)
	}
}

func TestWritesAsFlutterDoes(t *testing.T) {
	s, path := newStore(t, FS{})
	ctx := context.Background()
	for k, v := range map[string]any{"flutter.n": int64(3), "flutter.d": 1.0, "flutter.s": "<b>&", "flutter.l": []string{"x"}, "flutter.b": true} {
		if err := s.Set(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"flutter.b":true,"flutter.d":1.0,"flutter.l":["x"],"flutter.n":3,"flutter.s":"<b>&"}`; string(data) != want {
		t.Errorf("the file is %s\nwant %s", data, want)
	}
	if err := s.Remove(ctx, []string{"flutter.n", "flutter.missing"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "flutter.n") {
		t.Errorf("the removed key is still in %s", data)
	}
	if matches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".shared_preferences-*")); len(matches) != 0 {
		t.Errorf("temporary files are left: %v", matches)
	}
}

// Values that this store does not read (a null, an object of another program) are kept by a write.
func TestKeepsWhatItDoesNotRead(t *testing.T) {
	s, path := newStore(t, FS{})
	if err := os.WriteFile(path, []byte(`{"flutter.odd":null,"other":{"a":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(context.Background(), "flutter.x", int64(1)); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != `{"flutter.odd":null,"flutter.x":1,"other":{"a":1}}` {
		t.Errorf("the file is %s", data)
	}
}

// A write that fails half way (the rename) leaves the old file as it was, and no temporary file.
func TestAFailedWriteLeavesTheOldFile(t *testing.T) {
	failRename := FS{Rename: func(string, string) error { return os.ErrPermission }}
	s, path := newStore(t, failRename)
	if err := os.WriteFile(path, []byte(flutterFile), 0o600); err != nil {
		t.Fatal(err)
	}
	err := s.Set(context.Background(), "flutter.counter", int64(8))
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	if !appErr.HasRoute("Store.Set->Store.change->Store.write.PrefsWriteFailed") || appErr.Metadata["path"] != path {
		t.Errorf("unexpected failure: %s %v", appErr.Route(), appErr.Metadata)
	}
	if data, _ := os.ReadFile(path); string(data) != flutterFile {
		t.Errorf("the file changed: %s", data)
	}
	if matches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".shared_preferences-*")); len(matches) != 0 {
		t.Errorf("temporary files are left: %v", matches)
	}
}

// A corrupt file is PrefsCorrupt when it is read, and the next write replaces it.
func TestACorruptFile(t *testing.T) {
	for _, content := range []string{"{not json", "[1,2]", `"a string"`} {
		t.Run(content, func(t *testing.T) {
			s, path := newStore(t, FS{})
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := s.All(context.Background())
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute("Store.All->Store.read.PrefsCorrupt") || appErr.Metadata["path"] != path {
				t.Errorf("unexpected failure: %s %v", appErr.Route(), appErr.Metadata)
			}
			if err := s.Set(context.Background(), "flutter.k", "v"); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(path); string(data) != `{"flutter.k":"v"}` {
				t.Errorf("the file is %s", data)
			}
		})
	}
}

// Two processes of one app write in turn: each write reads the file again, so neither loses the other's value.
func TestTwoProcessesWriteInTurn(t *testing.T) {
	paths := fake.NewPaths(t.Cleanup)
	a, b := New(paths, FS{}), New(paths, FS{})
	ctx := context.Background()
	if err := a.Set(ctx, "flutter.a", int64(1)); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(ctx, "flutter.b", int64(2)); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(ctx, "flutter.c", int64(3)); err != nil {
		t.Fatal(err)
	}
	got, err := b.All(ctx)
	if err != nil || !reflect.DeepEqual(got, map[string]any{"flutter.a": int64(1), "flutter.b": int64(2), "flutter.c": int64(3)}) {
		t.Errorf("All = %v, %v", got, err)
	}
}

func TestErrors(t *testing.T) {
	ctx := context.Background()
	t.Run("a double that JSON has not", func(t *testing.T) {
		s, _ := newStore(t, FS{})
		err := s.Set(ctx, "flutter.nan", nanValue())
		appErr, ok := errors.FromError(err)
		if !ok || !appErr.HasRoute("Store.Set.PrefsWriteFailed") || appErr.Metadata["key"] != "flutter.nan" {
			t.Errorf("unexpected failure: %v", err)
		}
	})
	t.Run("a folder that cannot be written", func(t *testing.T) {
		s, path := newStore(t, FS{CreateTemp: func(string, string) (*os.File, error) { return nil, os.ErrPermission }})
		err := s.Remove(ctx, []string{"flutter.k"})
		appErr, ok := errors.FromError(err)
		if !ok || !appErr.HasRoute("Store.Remove->Store.change->Store.write.PrefsWriteFailed") || appErr.Metadata["path"] != path {
			t.Errorf("unexpected failure: %v", err)
		}
	})
	t.Run("a file that cannot be read", func(t *testing.T) {
		s, path := newStore(t, FS{ReadFile: func(string) ([]byte, error) { return nil, os.ErrPermission }})
		_, err := s.All(ctx)
		appErr, ok := errors.FromError(err)
		if !ok || !appErr.HasRoute("Store.All->Store.read.PrefsUnavailable") || appErr.Metadata["path"] != path {
			t.Errorf("unexpected failure: %v", err)
		}
		// A write over a file that cannot be read fails too; it is replaced only when it is not settings.
		if err := s.Set(ctx, "flutter.k", "v"); err == nil {
			t.Error("Set over an unreadable file succeeded")
		}
	})
	t.Run("a platform without a support folder", func(t *testing.T) {
		s := New(platform.UnavailablePaths{Name: "web"}, FS{})
		_, err := s.All(ctx)
		appErr, ok := errors.FromError(err)
		if !ok || !appErr.HasRoute("Store.All->Store.Path->UnavailablePaths.Folder.PathUnavailable") {
			t.Errorf("unexpected failure: %v", err)
		}
	})
}

func nanValue() float64 {
	zero := 0.0
	return zero / zero
}
