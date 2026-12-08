// Package prefsfile is the settings store of the Linux and Windows desktops (step 80.2): the file shared_preferences.json in the
// app's support folder, as shared_preferences_linux and shared_preferences_windows write it (a JSON object of the stored keys, each
// value as Dart's json.encode writes it). It is plain Go with no OS tag.
//
// A write reads the file again, changes the one value and writes the whole file to a temporary file in the same folder, which it
// renames over the old one, so that a crash never leaves half a file. Two processes of one app write in turn without a lock, as
// shared_preferences does: a write that lands between another's read and rename is lost.
//
// Ported from shared_preferences_linux and shared_preferences_windows (flutter/packages, BSD-3-Clause); changed.
package prefsfile

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/prefsjson"
)

// FileName is the name of the settings file in the app's support folder.
//
// shared_preferences: shared_preferences_linux/lib/shared_preferences_linux.dart SharedPreferencesLinuxOptions.fileName
const FileName = "shared_preferences.json"

// FS is what the store needs of the file system; a zero field is the os package's.
//
// Flutter: no counterpart
type FS struct {
	// ReadFile reads the settings file.
	ReadFile func(name string) ([]byte, error)
	// CreateTemp makes the temporary file of a write in the folder.
	CreateTemp func(dir, pattern string) (*os.File, error)
	// Rename puts the temporary file in the place of the settings file.
	Rename func(from, to string) error
}

// Store is the settings file of an app.
//
// shared_preferences: shared_preferences_linux/lib/shared_preferences_linux.dart SharedPreferencesAsyncLinux
type Store struct {
	paths platform.Paths
	fs    FS
	// mu makes the writes of this process wait for each other.
	mu sync.Mutex
}

var _ platform.Prefs = (*Store)(nil)

// New returns the settings file of the app whose folders paths gives.
//
// shared_preferences: shared_preferences_linux/lib/shared_preferences_linux.dart SharedPreferencesAsyncLinux
func New(paths platform.Paths, fs FS) *Store {
	if fs.ReadFile == nil {
		fs.ReadFile = os.ReadFile
	}
	if fs.CreateTemp == nil {
		fs.CreateTemp = os.CreateTemp
	}
	if fs.Rename == nil {
		fs.Rename = os.Rename
	}
	return &Store{paths: paths, fs: fs}
}

// Platform implements platform.Prefs: the platform of the folders.
func (s *Store) Platform() string { return s.paths.Platform() }

// Path returns the path of the settings file, making the support folder when it is missing.
//
// Flutter: no counterpart
func (s *Store) Path(ctx context.Context) (string, error) {
	dirs, err := s.paths.Folder(ctx, platform.FolderApplicationSupport)
	if err != nil {
		return "", err
	}
	if len(dirs) == 0 {
		return "", errors.New(platform.TagPrefsUnavailable, "the platform has no support folder", "platform", s.paths.Platform())
	}
	return filepath.Join(dirs[0], FileName), nil
}

// All implements platform.Prefs. A missing or empty file has no values; a file that is not a JSON object is PrefsCorrupt, and one that
// cannot be read PrefsUnavailable.
func (s *Store) All(ctx context.Context) (map[string]any, error) {
	path, err := s.Path(ctx)
	if err != nil {
		return nil, err
	}
	members, err := s.read(path)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(members))
	for k, raw := range members {
		if v, ok := prefsjson.Decode(raw); ok {
			out[k] = v
		}
	}
	return out, nil
}

// Set implements platform.Prefs.
func (s *Store) Set(ctx context.Context, key string, value any) error {
	raw, ok := prefsjson.Encode(value)
	if !ok {
		return errors.New(platform.TagPrefsWriteFailed, "JSON has no such value (NaN, an infinity, or a type that is not a setting)",
			"key", key)
	}
	return s.change(ctx, func(m map[string]json.RawMessage) { m[key] = raw })
}

// Remove implements platform.Prefs.
func (s *Store) Remove(ctx context.Context, keys []string) error {
	return s.change(ctx, func(m map[string]json.RawMessage) {
		for _, k := range keys {
			delete(m, k)
		}
	})
}

// change reads the file again, changes its members and writes it whole. A corrupt file is replaced; the values that this store does
// not read (a null, an object) are kept as they are.
func (s *Store) change(ctx context.Context, fn func(map[string]json.RawMessage)) error {
	path, err := s.Path(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	members, err := s.read(path)
	if err != nil {
		if e, ok := errors.FromError(err); !ok || e.Tag != platform.TagPrefsCorrupt {
			return err
		}
		members = map[string]json.RawMessage{} // the next write replaces a corrupt file
	}
	fn(members)
	return s.write(path, prefsjson.EncodeObject(members))
}

// read reads the members of the file at path.
func (s *Store) read(path string) (map[string]json.RawMessage, error) {
	data, err := s.fs.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		// A file that cannot be read (its permissions) is not replaced: only one that is not settings is.
		return nil, errors.NewErr(platform.TagPrefsUnavailable, err).SetMetadata("path", path, "platform", s.paths.Platform())
	}
	if len(data) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	members, ok := prefsjson.DecodeObject(data)
	if !ok {
		return nil, errors.New(platform.TagPrefsCorrupt, "the settings file is not a JSON object", "path", path, "size", len(data))
	}
	return members, nil
}

// write writes the data to a temporary file in the folder of path and renames it over path. When any part fails, the old file is
// left as it was and the temporary file is removed.
func (s *Store) write(path string, data []byte) error {
	tmp, err := s.fs.CreateTemp(filepath.Dir(path), ".shared_preferences-*.tmp")
	if err != nil {
		return errors.NewErr(platform.TagPrefsWriteFailed, err).SetMetadata("path", path)
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if werr == nil {
		werr = tmp.Sync()
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = s.fs.Rename(name, path)
	}
	if werr != nil {
		_ = os.Remove(name) // best effort: the temporary file of a write that failed
		return errors.NewErr(platform.TagPrefsWriteFailed, werr).SetMetadata("path", path)
	}
	return nil
}
