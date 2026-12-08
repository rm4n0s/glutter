// Package xdgpaths gives the folders of an app on the Linux desktop, from the XDG Base Directory specification and the
// user-dirs.dirs file of xdg-user-dirs, where path_provider_linux finds them (step 80.1). It is plain Go with no OS tag, so tables
// of environments test it anywhere.
//
// Ported from path_provider_linux (flutter/packages, BSD-3-Clause, lib/src/path_provider_linux.dart) and, for the variables, from
// xdg_directories, which it uses; changed.
package xdgpaths

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// Env is what the folders are made of: the environment, the program and the file system. A zero field is the process's own.
//
// Flutter: no counterpart (PathProviderLinux.private takes the environment and the names)
type Env struct {
	// Getenv reads a variable of the environment; os.Getenv when nil.
	Getenv func(string) string
	// Executable gives the path of the program; os.Executable when nil (on Linux it reads /proc/self/exe, as
	// path_provider_linux does).
	Executable func() (string, error)
	// ReadFile reads a file; os.ReadFile when nil. It reads user-dirs.dirs.
	ReadFile func(name string) ([]byte, error)
}

// Paths is the folders service of an app on the Linux desktop.
//
// path_provider: path_provider_linux/lib/src/path_provider_linux.dart PathProviderLinux
type Paths struct {
	appID string
	env   Env
}

var _ platform.Paths = (*Paths)(nil)

// New returns the folders of the app with the application ID (RunAppOpts.AppID); an empty ID names the folders after the program,
// as path_provider_linux does for an app without a GApplication ID.
//
// path_provider: path_provider_linux/lib/src/path_provider_linux.dart PathProviderLinux.PathProviderLinux
func New(appID string, env Env) *Paths {
	if env.Getenv == nil {
		env.Getenv = os.Getenv
	}
	if env.Executable == nil {
		env.Executable = os.Executable
	}
	if env.ReadFile == nil {
		env.ReadFile = os.ReadFile
	}
	return &Paths{appID: appID, env: env}
}

// Platform implements platform.Paths.
func (p *Paths) Platform() string { return "linux" }

// Folder implements platform.Paths. The temporary folder is TMPDIR, or /tmp; the support and cache folders are the app's own
// folders in XDG_DATA_HOME and XDG_CACHE_HOME, made when they are asked for; the documents and downloads folders are the user's,
// from user-dirs.dirs. Linux has no library or external storage folder.
func (p *Paths) Folder(_ context.Context, f platform.Folder) ([]string, error) {
	switch f {
	case platform.FolderTemporary:
		if dir := p.env.Getenv("TMPDIR"); dir != "" {
			return []string{dir}, nil
		}
		return []string{"/tmp"}, nil
	case platform.FolderApplicationSupport, platform.FolderApplicationCache:
		variable, fallback := "XDG_DATA_HOME", ".local/share"
		if f == platform.FolderApplicationCache {
			variable, fallback = "XDG_CACHE_HOME", ".cache"
		}
		base := p.baseDir(variable, fallback)
		if base == "" {
			return nil, errors.New(platform.TagPathUnavailable, "neither the variable nor HOME is set", "folder", f.String(),
				"platform", "linux", "variable", variable)
		}
		dir, err := p.appDir(f, base)
		if err != nil {
			return nil, err
		}
		return []string{dir}, nil
	case platform.FolderApplicationDocuments, platform.FolderDownloads:
		name := "DOCUMENTS"
		if f == platform.FolderDownloads {
			name = "DOWNLOAD"
		}
		dir := p.userDir(name)
		if dir == "" {
			return nil, errors.New(platform.TagPathUnavailable, "the user's folder is not set, and neither is HOME", "folder",
				f.String(), "platform", "linux", "name", name)
		}
		return []string{dir}, nil
	}
	return nil, errors.New(platform.TagPathUnavailable, "Linux has no such folder", "folder", f.String(), "platform", "linux")
}

// baseDir is the folder of an XDG variable: its value when it is an absolute path, else $HOME/fallback (the specification ignores a
// relative value), or "" when HOME is not set either.
func (p *Paths) baseDir(variable, fallback string) string {
	if v := p.env.Getenv(variable); filepath.IsAbs(v) {
		return v
	}
	home := p.env.Getenv("HOME")
	if home == "" {
		return ""
	}
	return filepath.Join(home, fallback)
}

// appDir is the app's folder in base: base/<app ID>, or base/<program> when only that one exists (the folder of an older version
// of the app, which had no ID), made when neither exists.
//
// path_provider: path_provider_linux/lib/src/path_provider_linux.dart PathProviderLinux.getApplicationSupportPath
func (p *Paths) appDir(f platform.Folder, base string) (string, error) {
	exe := p.executableName()
	id := p.appID
	if id == "" {
		id = exe
	}
	if id == "" {
		return "", errors.New(platform.TagPathUnavailable, "the app has no ID, and the program's name is not known", "folder",
			f.String(), "platform", "linux")
	}
	dir := filepath.Join(base, id)
	if isDir(dir) {
		return dir, nil
	}
	if exe != "" {
		if legacy := filepath.Join(base, exe); isDir(legacy) {
			return legacy, nil
		}
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return "", errors.NewErr(platform.TagPathCreateFailed, err).SetMetadata("folder", f.String(), "path", dir)
	}
	return dir, nil
}

// executableName is the name of the program without its extension, with its links resolved, or "" when it is not known.
func (p *Paths) executableName() string {
	exe, err := p.env.Executable()
	if err != nil || exe == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	name := filepath.Base(exe)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// userDir is the user's folder of the name (DOCUMENTS, DOWNLOAD) from user-dirs.dirs in XDG_CONFIG_HOME, else HOME, as xdg-user-dir
// answers, or "" when HOME is not set either.
//
// Flutter: no counterpart (xdg_directories getUserDirectory runs xdg-user-dir, which reads the same file)
func (p *Paths) userDir(name string) string {
	home := p.env.Getenv("HOME")
	if config := p.baseDir("XDG_CONFIG_HOME", ".config"); config != "" {
		if data, err := p.env.ReadFile(filepath.Join(config, "user-dirs.dirs")); err == nil {
			if dir := UserDir(string(data), name, home); dir != "" {
				return dir
			}
		}
	}
	return home
}

// UserDir finds the folder of the name in the text of a user-dirs.dirs file: the last line XDG_<name>_DIR="<value>", whose value is
// an absolute path or one that starts with $HOME (the only two forms the file may have; the others are ignored), with the shell's
// backslash escapes undone. It returns "" when the file does not set the folder.
//
// Flutter: no counterpart
func UserDir(text, name, home string) string {
	key := "XDG_" + name + "_DIR="
	found := ""
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, key) {
			continue
		}
		value := strings.TrimPrefix(line, key)
		if len(value) < 2 || value[0] != '"' {
			continue
		}
		value, ok := unquote(value[1:])
		if !ok {
			continue
		}
		switch {
		case value == "$HOME" || strings.HasPrefix(value, "$HOME/"):
			if home == "" {
				continue
			}
			value = home + strings.TrimPrefix(value, "$HOME")
		case !strings.HasPrefix(value, "/"):
			continue
		}
		found = filepath.Clean(value)
	}
	return found
}

// unquote reads a double-quoted shell word after its opening quote, up to the closing quote, undoing the escapes \", \\, \$ and \`.
func unquote(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"':
			return b.String(), true
		case '\\':
			if i+1 < len(s) && strings.IndexByte("\"\\$`", s[i+1]) >= 0 {
				i++
			}
			b.WriteByte(s[i])
		default:
			b.WriteByte(c)
		}
	}
	return "", false
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}
