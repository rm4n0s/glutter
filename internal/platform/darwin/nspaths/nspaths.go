// Package nspaths gives the folders of an app on macOS and iOS where path_provider_foundation finds them (step 85.1): the user
// domain's folders of NSFileManager, with the bundle ID under Application Support and Caches on macOS. The rules are plain Go over
// a System, so tables test them on any host; system_darwin.go has the calls into Foundation.
//
// Ported from path_provider_foundation (flutter/packages, BSD-3-Clause, lib/src/path_provider_foundation_real.dart); changed.
package nspaths

import (
	"context"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// Directory is an NSSearchPathDirectory of Foundation, by its value.
//
// Flutter: no counterpart (path_provider_foundation: ffi_bindings.g.dart NSSearchPathDirectory)
type Directory int

// The directories that path_provider_foundation uses.
const (
	// LibraryDirectory is NSLibraryDirectory, ~/Library.
	//
	// path_provider: path_provider_foundation/lib/src/ffi_bindings.g.dart NSSearchPathDirectory.NSLibraryDirectory
	LibraryDirectory Directory = 5
	// DocumentDirectory is NSDocumentDirectory, ~/Documents.
	//
	// path_provider: path_provider_foundation/lib/src/ffi_bindings.g.dart NSSearchPathDirectory.NSDocumentDirectory
	DocumentDirectory Directory = 9
	// CachesDirectory is NSCachesDirectory, ~/Library/Caches.
	//
	// path_provider: path_provider_foundation/lib/src/ffi_bindings.g.dart NSSearchPathDirectory.NSCachesDirectory
	CachesDirectory Directory = 13
	// ApplicationSupportDirectory is NSApplicationSupportDirectory, ~/Library/Application Support.
	//
	// path_provider: path_provider_foundation/lib/src/ffi_bindings.g.dart NSSearchPathDirectory.NSApplicationSupportDirectory
	ApplicationSupportDirectory Directory = 14
	// DownloadsDirectory is NSDownloadsDirectory, ~/Downloads.
	//
	// path_provider: path_provider_foundation/lib/src/ffi_bindings.g.dart NSSearchPathDirectory.NSDownloadsDirectory
	DownloadsDirectory Directory = 15
)

// System is what the rules need of Foundation.
//
// Flutter: no counterpart
type System interface {
	// UserDirectory is the first URL that NSFileManager gives for the directory in the user domain, as a path; "" when it gives
	// none.
	UserDirectory(d Directory) string
	// BundleID is the bundle identifier of the main bundle; "" for a program that is not in a bundle.
	BundleID() string
	// MkdirAll makes the folder with its parents (PathCreateFailed, with the metadata "path"). The errors of System are tagged by
	// it.
	MkdirAll(path string) error
}

// Paths is the folders service of an app on macOS or iOS.
//
// path_provider: path_provider_foundation/lib/src/path_provider_foundation_real.dart PathProviderFoundation
type Paths struct {
	appID string
	macOS bool
	sys   System
}

var _ platform.Paths = (*Paths)(nil)

// NewWithSystem returns the folders of the app with the application ID over the system. macOS says whether it is macOS, whose
// support and cache folders are shared by every app, so that each app has a folder of its own in them, named after its bundle ID;
// iOS gives every app its own container, and its folders are the container's.
//
// path_provider: path_provider_foundation/lib/src/path_provider_foundation_real.dart PathProviderFoundation
func NewWithSystem(appID string, macOS bool, sys System) *Paths {
	return &Paths{appID: appID, macOS: macOS, sys: sys}
}

// Platform implements platform.Paths.
func (p *Paths) Platform() string {
	if p.macOS {
		return "macos"
	}
	return "ios"
}

// Folder implements platform.Paths. The temporary folder is the caches folder, as path_provider_foundation has it (not
// NSTemporaryDirectory); the support, cache and temporary folders are made when they are asked for. There is no external storage.
func (p *Paths) Folder(_ context.Context, f platform.Folder) ([]string, error) {
	var dir Directory
	makeIt := false
	switch f {
	case platform.FolderTemporary:
		dir, makeIt = CachesDirectory, true
	case platform.FolderApplicationSupport:
		dir, makeIt = ApplicationSupportDirectory, true
	case platform.FolderApplicationCache:
		dir, makeIt = CachesDirectory, true
	case platform.FolderApplicationDocuments:
		dir = DocumentDirectory
	case platform.FolderDownloads:
		dir = DownloadsDirectory
	case platform.FolderLibrary:
		dir = LibraryDirectory
	default:
		return nil, errors.New(platform.TagPathUnavailable, "Apple's platforms have no such folder", "folder", f.String(),
			"platform", p.Platform())
	}
	path := p.directoryPath(dir)
	if path == "" {
		return nil, errors.New(platform.TagPathUnavailable, "NSFileManager has no such folder in the user domain", "folder", f.String(),
			"platform", p.Platform(), "directory", int(dir))
	}
	if makeIt {
		if err := p.sys.MkdirAll(path); err != nil {
			if e, ok := errors.FromError(err); ok {
				return nil, e.SetMetadata("folder", f.String())
			}
			return nil, err
		}
	}
	return []string{path}, nil
}

// directoryPath is the path of the directory in the user domain, with the app's folder under Application Support and Caches on
// macOS: the bundle ID, or the application ID for a program that is not in a bundle (go run), or none when it has neither.
//
// path_provider: path_provider_foundation/lib/src/path_provider_foundation_real.dart PathProviderFoundation._getDirectoryPath
//
// Deviation: a program that is not in a bundle uses its application ID, so that two such apps do not share a folder; a Flutter
// app is always in a bundle.
func (p *Paths) directoryPath(d Directory) string {
	path := p.sys.UserDirectory(d)
	if path == "" || !p.macOS || (d != ApplicationSupportDirectory && d != CachesDirectory) {
		return path
	}
	id := p.sys.BundleID()
	if id == "" {
		id = p.appID
	}
	if id == "" {
		return path
	}
	return path + "/" + id
}
