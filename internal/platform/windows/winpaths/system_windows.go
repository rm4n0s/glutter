//go:build windows

package winpaths

import (
	"os"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/windows/win32"
)

// New returns the folders of the app with the application ID on this Windows.
//
// path_provider: path_provider_windows/lib/src/path_provider_windows_real.dart PathProviderWindows
func New(appID string) *Paths { return NewWithSystem(appID, realSystem{}) }

// realSystem is System over Windows.
type realSystem struct{}

func (realSystem) KnownFolder(id KnownFolder) (string, uint32, error) {
	guid, err := win32.ParseGUID(string(id))
	if err != nil {
		return "", 0, err
	}
	path, hr, err := win32.KnownFolderPath(&guid)
	if err != nil {
		return "", 0, err
	}
	return path, hr.Code(), nil
}

func (realSystem) VersionString(key, language, codepage string) (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	return win32.FileVersionString(exe, key, language, codepage)
}

func (realSystem) Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", errors.NewErr(platform.TagPathUnavailable, err).SetMetadata("platform", "windows", "reason", "the program's path is not known")
	}
	return exe, nil
}

// TempDir is os.TempDir, which is GetTempPath2 or GetTempPath without the last backslash.
func (realSystem) TempDir() string { return os.TempDir() }

func (realSystem) IsDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func (realSystem) MkdirAll(path string) error {
	if err := os.MkdirAll(path, 0o777); err != nil {
		return errors.NewErr(platform.TagPathCreateFailed, err).SetMetadata("path", path)
	}
	return nil
}
