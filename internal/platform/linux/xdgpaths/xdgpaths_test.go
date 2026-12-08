package xdgpaths

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// fakeEnv is an environment of a test: the variables (with "$ROOT" replaced by the test's folder), the program and the files.
type fakeEnv struct {
	vars  map[string]string
	exe   string
	files map[string]string
}

func (e fakeEnv) env(root string) Env {
	expand := func(s string) string {
		if len(s) >= 5 && s[:5] == "$ROOT" {
			return root + s[5:]
		}
		return s
	}
	return Env{
		Getenv: func(k string) string { return expand(e.vars[k]) },
		Executable: func() (string, error) {
			if e.exe == "" {
				return "", os.ErrNotExist
			}
			return expand(e.exe), nil
		},
		ReadFile: func(name string) ([]byte, error) {
			for k, v := range e.files {
				if expand(k) == name {
					return []byte(v), nil
				}
			}
			return nil, os.ErrNotExist
		},
	}
}

// The cases of path_provider_linux_test.dart are the first eight; the rest are the XDG and user-dirs rules.
func TestFolder(t *testing.T) {
	tests := []struct {
		name   string
		appID  string
		env    fakeEnv
		mkdirs []string
		folder platform.Folder
		want   string
		// made says that the folder must exist after the call.
		made bool
	}{
		{name: "getTemporaryPath defaults to TMPDIR", env: fakeEnv{vars: map[string]string{"TMPDIR": "/run/user/0/tmp"}},
			folder: platform.FolderTemporary, want: "/run/user/0/tmp"},
		{name: "getTemporaryPath uses fallback if TMPDIR is empty", env: fakeEnv{vars: map[string]string{"TMPDIR": ""}},
			folder: platform.FolderTemporary, want: "/tmp"},
		{name: "getTemporaryPath uses fallback if TMPDIR is unset", folder: platform.FolderTemporary, want: "/tmp"},
		{name: "getApplicationSupportPath", appID: "com.example.Test",
			env:    fakeEnv{vars: map[string]string{"XDG_DATA_HOME": "$ROOT/support"}, exe: "/usr/bin/test_binary"},
			folder: platform.FolderApplicationSupport, want: "$ROOT/support/com.example.Test", made: true},
		{name: "getApplicationSupportPath uses executable name if no application Id",
			env:    fakeEnv{vars: map[string]string{"XDG_DATA_HOME": "$ROOT/support"}, exe: "/usr/bin/test_binary"},
			folder: platform.FolderApplicationSupport, want: "$ROOT/support/test_binary", made: true},
		{name: "getApplicationSupportPath uses executable name fallback if subdir already exists", appID: "com.example.Test",
			env:    fakeEnv{vars: map[string]string{"XDG_DATA_HOME": "$ROOT/support"}, exe: "/usr/bin/test_binary"},
			mkdirs: []string{"$ROOT/support/test_binary"}, folder: platform.FolderApplicationSupport, want: "$ROOT/support/test_binary"},
		{name: "getApplicationCachePath", appID: "com.example.Test",
			env:    fakeEnv{vars: map[string]string{"XDG_CACHE_HOME": "$ROOT/cache"}, exe: "/usr/bin/test_binary"},
			folder: platform.FolderApplicationCache, want: "$ROOT/cache/com.example.Test", made: true},
		{name: "getApplicationCachePath uses executable name fallback if subdir already exists", appID: "com.example.Test",
			env:    fakeEnv{vars: map[string]string{"XDG_CACHE_HOME": "$ROOT/cache"}, exe: "/usr/bin/test_binary"},
			mkdirs: []string{"$ROOT/cache/test_binary"}, folder: platform.FolderApplicationCache, want: "$ROOT/cache/test_binary"},
		{name: "the folder of the ID wins when both exist", appID: "com.example.Test",
			env:    fakeEnv{vars: map[string]string{"XDG_DATA_HOME": "$ROOT/support"}, exe: "/usr/bin/test_binary"},
			mkdirs: []string{"$ROOT/support/test_binary", "$ROOT/support/com.example.Test"}, folder: platform.FolderApplicationSupport,
			want: "$ROOT/support/com.example.Test"},
		{name: "XDG_DATA_HOME not set is HOME/.local/share", appID: "app",
			env:    fakeEnv{vars: map[string]string{"HOME": "$ROOT/home"}},
			folder: platform.FolderApplicationSupport, want: "$ROOT/home/.local/share/app", made: true},
		{name: "a relative XDG_DATA_HOME is ignored", appID: "app",
			env:    fakeEnv{vars: map[string]string{"HOME": "$ROOT/home", "XDG_DATA_HOME": "relative/data"}},
			folder: platform.FolderApplicationSupport, want: "$ROOT/home/.local/share/app", made: true},
		{name: "XDG_CACHE_HOME not set is HOME/.cache", appID: "app",
			env:    fakeEnv{vars: map[string]string{"HOME": "$ROOT/home", "XDG_CACHE_HOME": ""}},
			folder: platform.FolderApplicationCache, want: "$ROOT/home/.cache/app", made: true},
		{name: "the program's extension is not in the name",
			env:    fakeEnv{vars: map[string]string{"XDG_DATA_HOME": "$ROOT/support"}, exe: "/opt/app/viewer.bin"},
			folder: platform.FolderApplicationSupport, want: "$ROOT/support/viewer", made: true},
		{name: "documents from user-dirs.dirs with $HOME",
			env: fakeEnv{vars: map[string]string{"HOME": "/home/u"}, files: map[string]string{
				"/home/u/.config/user-dirs.dirs": "# written by xdg-user-dirs-update\nXDG_DESKTOP_DIR=\"$HOME/Desktop\"\nXDG_DOCUMENTS_DIR=\"$HOME/Έγγραφα\"\n"}},
			folder: platform.FolderApplicationDocuments, want: "/home/u/Έγγραφα"},
		{name: "downloads from user-dirs.dirs in XDG_CONFIG_HOME, an absolute path",
			env: fakeEnv{vars: map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/etc/u"}, files: map[string]string{
				"/etc/u/user-dirs.dirs": "XDG_DOWNLOAD_DIR=\"/data/My \\\"Downloads\\\"\"\n"}},
			folder: platform.FolderDownloads, want: "/data/My \"Downloads\""},
		{name: "the last line of the folder wins",
			env: fakeEnv{vars: map[string]string{"HOME": "/home/u"}, files: map[string]string{
				"/home/u/.config/user-dirs.dirs": "XDG_DOWNLOAD_DIR=\"$HOME/A\"\nXDG_DOWNLOAD_DIR=\"$HOME/B\"\n"}},
			folder: platform.FolderDownloads, want: "/home/u/B"},
		{name: "a relative value of user-dirs.dirs is ignored",
			env: fakeEnv{vars: map[string]string{"HOME": "/home/u"}, files: map[string]string{
				"/home/u/.config/user-dirs.dirs": "XDG_DOWNLOAD_DIR=\"Downloads\"\n"}},
			folder: platform.FolderDownloads, want: "/home/u"},
		{name: "without user-dirs.dirs the folder is HOME, as xdg-user-dir answers",
			env:    fakeEnv{vars: map[string]string{"HOME": "/home/u"}},
			folder: platform.FolderApplicationDocuments, want: "/home/u"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, d := range tt.mkdirs {
				if err := os.MkdirAll(root+d[5:], 0o755); err != nil {
					t.Fatal(err)
				}
			}
			got, err := New(tt.appID, tt.env.env(root)).Folder(context.Background(), tt.folder)
			if err != nil {
				t.Fatalf("Folder: %v", err)
			}
			want := tt.want
			if len(want) >= 5 && want[:5] == "$ROOT" {
				want = root + want[5:]
			}
			if len(got) != 1 || got[0] != want {
				t.Fatalf("Folder = %q, want %q", got, want)
			}
			if tt.made && !isDir(want) {
				t.Errorf("%s was not made", want)
			}
		})
	}
}

func TestFolderErrors(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		appID  string
		env    fakeEnv
		folder platform.Folder
		route  string
		meta   map[string]any
	}{
		{name: "no XDG_DATA_HOME and no HOME", appID: "app", folder: platform.FolderApplicationSupport,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "applicationSupport", "variable": "XDG_DATA_HOME"}},
		{name: "no ID and no program", env: fakeEnv{vars: map[string]string{"XDG_CACHE_HOME": "/c"}}, folder: platform.FolderApplicationCache,
			route: "Paths.Folder->Paths.appDir.PathUnavailable", meta: map[string]any{"folder": "applicationCache", "platform": "linux"}},
		{name: "a folder under a file", appID: "app", env: fakeEnv{vars: map[string]string{"XDG_DATA_HOME": file}},
			folder: platform.FolderApplicationSupport, route: "Paths.Folder->Paths.appDir.PathCreateFailed",
			meta: map[string]any{"folder": "applicationSupport", "path": filepath.Join(file, "app")}},
		{name: "no documents folder and no HOME", folder: platform.FolderApplicationDocuments,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "applicationDocuments", "name": "DOCUMENTS"}},
		{name: "Linux has no library folder", folder: platform.FolderLibrary,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "library", "platform": "linux"}},
		{name: "Linux has no external storage", folder: platform.FolderExternalStorage,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "externalStorage"}},
		{name: "Linux has no external cache", folder: platform.FolderExternalCache,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "externalCache"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.appID, tt.env.env(root)).Folder(context.Background(), tt.folder)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			for k, v := range tt.meta {
				if appErr.Metadata[k] != v {
					t.Errorf("metadata %s = %v, want %v", k, appErr.Metadata[k], v)
				}
			}
		})
	}
}

func TestUserDir(t *testing.T) {
	tests := []struct {
		name, text, key, home, want string
	}{
		{"a line with $HOME", `XDG_MUSIC_DIR="$HOME/Music"`, "MUSIC", "/h", "/h/Music"},
		{"$HOME alone", `XDG_DESKTOP_DIR="$HOME"`, "DESKTOP", "/h", "/h"},
		{"$HOME without HOME is skipped", `XDG_MUSIC_DIR="$HOME/Music"`, "MUSIC", "", ""},
		{"another folder's line", `XDG_MUSIC_DIR="$HOME/Music"`, "VIDEOS", "/h", ""},
		{"no closing quote", `XDG_MUSIC_DIR="$HOME/Music`, "MUSIC", "/h", ""},
		{"no quotes", `XDG_MUSIC_DIR=$HOME/Music`, "MUSIC", "/h", ""},
		{"a comment", `# XDG_MUSIC_DIR="/m"`, "MUSIC", "/h", ""},
		{"escapes", `XDG_MUSIC_DIR="/a\\b\$c\` + "`" + `d"`, "MUSIC", "/h", "/a\\b$c`d"},
		{"$HOMER is not $HOME", `XDG_MUSIC_DIR="$HOMER/x"`, "MUSIC", "/h", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := UserDir(tt.text, tt.key, tt.home); got != tt.want {
				t.Errorf("UserDir = %q, want %q", got, tt.want)
			}
		})
	}
}
