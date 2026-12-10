package nspaths

import (
	"context"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// fakeSystem is a Foundation of a test: the user domain's directories, the bundle ID and the folders it has made.
type fakeSystem struct {
	dirs     map[Directory]string
	bundleID string
	mkdirErr bool
	made     []string
}

func (s *fakeSystem) UserDirectory(d Directory) string { return s.dirs[d] }

func (s *fakeSystem) BundleID() string { return s.bundleID }

func (s *fakeSystem) MkdirAll(path string) error {
	if s.mkdirErr {
		return errors.New(platform.TagPathCreateFailed, "permission denied", "path", path)
	}
	s.made = append(s.made, path)
	return nil
}

func macFolders() map[Directory]string {
	return map[Directory]string{
		LibraryDirectory: "/Users/u/Library", DocumentDirectory: "/Users/u/Documents", CachesDirectory: "/Users/u/Library/Caches",
		ApplicationSupportDirectory: "/Users/u/Library/Application Support", DownloadsDirectory: "/Users/u/Downloads",
	}
}

const container = "/Users/u/Library/Developer/CoreSimulator/Devices/D/data/Containers/Data/Application/A"

func iosFolders() map[Directory]string {
	return map[Directory]string{
		LibraryDirectory: container + "/Library", DocumentDirectory: container + "/Documents",
		CachesDirectory: container + "/Library/Caches", ApplicationSupportDirectory: container + "/Library/Application Support",
		DownloadsDirectory: container + "/Downloads",
	}
}

// The folders of path_provider_foundation on macOS (the bundle ID under Application Support and Caches) and on iOS (the
// container's folders as they are), and the folders it has not (the plugin's UnsupportedError cases).
func TestFolder(t *testing.T) {
	tests := []struct {
		name     string
		macOS    bool
		appID    string
		bundleID string
		folder   platform.Folder
		want     string
		made     bool
		wantTag  string
	}{
		{name: "macOS support has the bundle ID", macOS: true, bundleID: "dev.glutter.app", folder: platform.FolderApplicationSupport,
			want: "/Users/u/Library/Application Support/dev.glutter.app", made: true},
		{name: "macOS cache has the bundle ID", macOS: true, bundleID: "dev.glutter.app", folder: platform.FolderApplicationCache,
			want: "/Users/u/Library/Caches/dev.glutter.app", made: true},
		{name: "macOS temporary is the cache", macOS: true, bundleID: "dev.glutter.app", folder: platform.FolderTemporary,
			want: "/Users/u/Library/Caches/dev.glutter.app", made: true},
		{name: "macOS documents", macOS: true, bundleID: "dev.glutter.app", folder: platform.FolderApplicationDocuments,
			want: "/Users/u/Documents"},
		{name: "macOS downloads", macOS: true, bundleID: "dev.glutter.app", folder: platform.FolderDownloads, want: "/Users/u/Downloads"},
		{name: "macOS library", macOS: true, bundleID: "dev.glutter.app", folder: platform.FolderLibrary, want: "/Users/u/Library"},
		{name: "the bundle ID comes before the app ID", macOS: true, appID: "dev.glutter.other", bundleID: "dev.glutter.app",
			folder: platform.FolderApplicationSupport, want: "/Users/u/Library/Application Support/dev.glutter.app", made: true},
		{name: "a program without a bundle uses its app ID", macOS: true, appID: "dev.glutter.run",
			folder: platform.FolderApplicationSupport, want: "/Users/u/Library/Application Support/dev.glutter.run", made: true},
		{name: "a program with neither uses the shared folder", macOS: true, folder: platform.FolderApplicationCache,
			want: "/Users/u/Library/Caches", made: true},
		{name: "iOS support is the container's", bundleID: "dev.glutter.app", folder: platform.FolderApplicationSupport,
			want: container + "/Library/Application Support", made: true},
		{name: "iOS cache", bundleID: "dev.glutter.app", folder: platform.FolderApplicationCache, want: container + "/Library/Caches",
			made: true},
		{name: "iOS temporary", bundleID: "dev.glutter.app", folder: platform.FolderTemporary, want: container + "/Library/Caches",
			made: true},
		{name: "iOS documents", bundleID: "dev.glutter.app", folder: platform.FolderApplicationDocuments, want: container + "/Documents"},
		{name: "iOS downloads", bundleID: "dev.glutter.app", folder: platform.FolderDownloads, want: container + "/Downloads"},
		{name: "iOS library", bundleID: "dev.glutter.app", folder: platform.FolderLibrary, want: container + "/Library"},
		{name: "macOS has no external storage", macOS: true, folder: platform.FolderExternalStorage, wantTag: platform.TagPathUnavailable},
		{name: "iOS has no external cache", folder: platform.FolderExternalCache, wantTag: platform.TagPathUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs := iosFolders()
			if tt.macOS {
				dirs = macFolders()
			}
			sys := &fakeSystem{dirs: dirs, bundleID: tt.bundleID}
			got, err := NewWithSystem(tt.appID, tt.macOS, sys).Folder(context.Background(), tt.folder)
			if tt.wantTag != "" {
				e, ok := errors.FromError(err)
				if !ok || e.Tag != tt.wantTag {
					t.Fatalf("err = %v, want %s", err, tt.wantTag)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, []string{tt.want}) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if made := slices.Contains(sys.made, tt.want); made != tt.made {
				t.Errorf("made = %v, want %v (made %q)", made, tt.made, sys.made)
			}
		})
	}
}

func TestPlatform(t *testing.T) {
	for _, tt := range []struct {
		macOS bool
		want  string
	}{{true, "macos"}, {false, "ios"}} {
		if got := NewWithSystem("", tt.macOS, &fakeSystem{}).Platform(); got != tt.want {
			t.Errorf("macOS %v: Platform() = %q, want %q", tt.macOS, got, tt.want)
		}
	}
}

// The routes of the errors: a folder that Apple's platforms have not, a folder that NSFileManager does not give, and one that
// cannot be made.
func TestFolderErrorRoutes(t *testing.T) {
	tests := []struct {
		name   string
		sys    *fakeSystem
		folder platform.Folder
		route  string
		meta   map[string]any
	}{
		{name: "no such folder", sys: &fakeSystem{dirs: macFolders()}, folder: platform.FolderExternalStorage,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "externalStorage", "platform": "macos"}},
		{name: "NSFileManager gives none", sys: &fakeSystem{dirs: map[Directory]string{}}, folder: platform.FolderDownloads,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "downloads", "platform": "macos"}},
		{name: "cannot be made", sys: &fakeSystem{dirs: macFolders(), bundleID: "dev.glutter.app", mkdirErr: true},
			folder: platform.FolderApplicationSupport, route: "Paths.Folder->fakeSystem.MkdirAll.PathCreateFailed",
			meta: map[string]any{"folder": "applicationSupport", "path": "/Users/u/Library/Application Support/dev.glutter.app"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewWithSystem("", true, tt.sys).Folder(context.Background(), tt.folder)
			e, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !e.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", e.Route())
			}
			for k, v := range tt.meta {
				if e.Metadata[k] != v {
					t.Errorf("metadata %s = %v, want %v", k, e.Metadata[k], v)
				}
			}
		})
	}
}
