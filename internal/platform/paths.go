package platform

import (
	"context"

	"github.com/rm4n0s/errors"
)

// Folder is one of the folders of an app that package pathprovider gives (step 80.1): the folders of Flutter's path_provider.
//
// Flutter: no counterpart (path_provider_platform_interface PathProviderPlatform, one method a folder)
type Folder int

// The folders of an app.
const (
	// FolderTemporary is a folder for files that the system may delete (getTemporaryPath).
	//
	// Flutter: no counterpart
	FolderTemporary Folder = iota
	// FolderApplicationSupport is the folder of the files that the app keeps and the user does not see (getApplicationSupportPath).
	//
	// Flutter: no counterpart
	FolderApplicationSupport
	// FolderApplicationDocuments is the folder of the documents of the user (getApplicationDocumentsPath).
	//
	// Flutter: no counterpart
	FolderApplicationDocuments
	// FolderApplicationCache is the folder of the app's cache (getApplicationCachePath).
	//
	// Flutter: no counterpart
	FolderApplicationCache
	// FolderDownloads is the folder of the downloaded files (getDownloadsPath).
	//
	// Flutter: no counterpart
	FolderDownloads
	// FolderLibrary is the Library folder of an Apple app (getLibraryPath).
	//
	// Flutter: no counterpart
	FolderLibrary
	// FolderExternalStorage is the app's folder on Android's shared storage (getExternalStoragePath).
	//
	// Flutter: no counterpart
	FolderExternalStorage
	// FolderExternalCache is the app's cache folders on Android's shared storage, one a storage volume (getExternalCachePaths).
	//
	// Flutter: no counterpart
	FolderExternalCache
)

var folderNames = [...]string{"temporary", "applicationSupport", "applicationDocuments", "applicationCache", "downloads",
	"library", "externalStorage", "externalCache"}

// String returns the name of the folder, such as "applicationSupport": the metadata "folder" of the errors.
//
// Flutter: no counterpart
func (f Folder) String() string {
	if f >= 0 && int(f) < len(folderNames) {
		return folderNames[f]
	}
	return "unknown"
}

// Paths is the service of a platform that knows where an app keeps its files (step 80.1). Its methods may be called from any
// goroutine, and they may block (Android asks its main thread).
//
// Flutter: no counterpart (path_provider_platform_interface PathProviderPlatform)
type Paths interface {
	// Platform names the platform in the metadata of the errors: "linux", "windows", "android", "macos", "ios" or "web".
	Platform() string
	// Folder returns the paths of the folder: one path, or for FolderExternalCache one a storage volume (none when no volume is
	// mounted). The folders that path_provider makes when they are asked for are made. It fails with PathUnavailable when the
	// platform has no such folder, and with PathCreateFailed when the folder cannot be made.
	Folder(ctx context.Context, f Folder) ([]string, error)
}

// PathsHost is implemented by the host of the dispatcher (the engine) and found through ui.PlatformDispatcher.HostAs: it gives the
// folders of the app that runs, named after its application ID.
//
// Flutter: no counterpart
type PathsHost interface {
	// Paths returns the folders service of the app.
	Paths() Paths
}

// UnavailablePaths is the Paths of a platform that has no folders for an app: every folder is PathUnavailable. The web has none
// (a page has no file system), and a platform whose folders are not written yet has none either.
//
// Flutter: no counterpart
type UnavailablePaths struct {
	// Name names the platform, as Paths.Platform does.
	Name string
}

// Platform implements Paths.
func (u UnavailablePaths) Platform() string { return u.Name }

// Folder implements Paths: it fails with PathUnavailable.
func (u UnavailablePaths) Folder(_ context.Context, f Folder) ([]string, error) {
	return nil, errors.New(TagPathUnavailable, "the platform has no such folder", "folder", f.String(), "platform", u.Name)
}

// The tags of the errors a Paths service returns.
const (
	// TagPathUnavailable is the tag of the error of a folder that the platform has not (the metadata "folder" and "platform").
	//
	// Flutter: no counterpart (path_provider MissingPlatformDirectoryException, or the null of a folder that may be missing)
	TagPathUnavailable = "PathUnavailable"
	// TagPathCreateFailed is the tag of the error of a folder that cannot be made (the metadata "folder" and "path").
	//
	// Flutter: no counterpart
	TagPathCreateFailed = "PathCreateFailed"
)
