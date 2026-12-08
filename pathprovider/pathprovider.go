// Package pathprovider gives an app the folders where it keeps its files, its cache and its settings, where the platform expects
// them: the folders of Flutter's path_provider plugin, with its names, found where that plugin's package for each platform finds
// them (step 80.1), so that an app ported from Flutter finds the files its users already have.
//
//	dir, err := pathprovider.Of(bc).ApplicationSupportDirectory(ctx)
//
// On Linux the folders come from the XDG variables and user-dirs.dirs, named after the app's ID (RunAppOpts.AppID); on Windows
// from the known folders, named after the product name of the program; on Android from the app's Context. A page on the web has
// no file system: every folder is PathUnavailable there (package prefs keeps a page's settings). The folders that path_provider
// makes when they are asked for (the support and cache folders, Windows' temporary folder) are made.
//
// Every method takes a ctx and may block (Android asks its main thread): call it from a goroutine that is not the UI one, such as
// the work of State.GoErr.
package pathprovider

import (
	"context"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/widgets"
)

// The tags of the errors of the folders.
const (
	// TagPathUnavailable is the tag of the error of a folder that the platform has not (the metadata "folder", such as
	// "downloads", and "platform", such as "web"): the library folder anywhere but on Apple's systems, the external folders
	// anywhere but on Android, any folder on the web, and a folder of shared storage that is not mounted.
	//
	// path_provider: path_provider/lib/path_provider.dart MissingPlatformDirectoryException
	TagPathUnavailable = platform.TagPathUnavailable
	// TagPathCreateFailed is the tag of the error of a folder that cannot be made (the metadata "folder" and "path").
	//
	// path_provider: no counterpart
	TagPathCreateFailed = platform.TagPathCreateFailed
)

// Provider gives the folders of one app. Get it with Of or ForApp. Its methods are safe for concurrent use.
//
// path_provider: path_provider/lib/path_provider.dart (its top-level functions)
type Provider struct {
	paths platform.Paths
}

type providerKey struct{}

// Of returns the folders of the app of the context: the folders of the platform the app runs on, named after its application ID
// (RunAppOpts.AppID). Under gluttertest they are folders under a temporary folder of the test (Tester.Paths).
//
// path_provider: no counterpart (the plugin's functions reach the platform without a context)
func Of(bc widgets.BuildContext) *Provider {
	b := widgets.WidgetsBindingOf(bc)
	return b.Extension(providerKey{}, func() any {
		d := b.PlatformDispatcher()
		var host platform.PathsHost
		if d.HostAs(&host) {
			if p := host.Paths(); p != nil {
				return &Provider{paths: p}
			}
		}
		return &Provider{paths: engine.PathsFor(d.AppID())}
	}).(*Provider)
}

// ForApp returns the folders of an app with the application ID (RunAppOpts.AppID; on Android the package names the folders and the
// ID is not used), for code that has no BuildContext, such as a program that reads its settings before it calls RunApp.
//
// path_provider: no counterpart
func ForApp(appID string) *Provider { return &Provider{paths: engine.PathsFor(appID)} }

// TemporaryDirectory returns a folder for files that the system may delete at any time, such as a download that has not finished:
// TMPDIR or /tmp on Linux, GetTempPath on Windows, the cache folder on Android.
//
// path_provider: path_provider/lib/path_provider.dart getTemporaryDirectory
func (p *Provider) TemporaryDirectory(ctx context.Context) (string, error) {
	return p.one(ctx, platform.FolderTemporary)
}

// ApplicationSupportDirectory returns the folder of the files that the app keeps and the user does not see, such as its settings
// and its databases: $XDG_DATA_HOME/<app ID> on Linux, %APPDATA%\<company>\<product> on Windows, the files folder on Android. It is
// made when it is missing.
//
// path_provider: path_provider/lib/path_provider.dart getApplicationSupportDirectory
func (p *Provider) ApplicationSupportDirectory(ctx context.Context) (string, error) {
	return p.one(ctx, platform.FolderApplicationSupport)
}

// ApplicationDocumentsDirectory returns the folder of the documents that the user makes with the app: the user's documents folder
// on Linux (XDG_DOCUMENTS_DIR) and Windows, the app_flutter folder of the app on Android.
//
// path_provider: path_provider/lib/path_provider.dart getApplicationDocumentsDirectory
func (p *Provider) ApplicationDocumentsDirectory(ctx context.Context) (string, error) {
	return p.one(ctx, platform.FolderApplicationDocuments)
}

// ApplicationCacheDirectory returns the folder of the app's cache, which the app may lose: $XDG_CACHE_HOME/<app ID> on Linux,
// %LOCALAPPDATA%\<company>\<product> on Windows, the cache folder on Android. It is made when it is missing.
//
// path_provider: path_provider/lib/path_provider.dart getApplicationCacheDirectory
func (p *Provider) ApplicationCacheDirectory(ctx context.Context) (string, error) {
	return p.one(ctx, platform.FolderApplicationCache)
}

// DownloadsDirectory returns the folder of the downloaded files: the user's downloads folder on Linux (XDG_DOWNLOAD_DIR) and
// Windows, the app's Download folder on Android's shared storage (PathUnavailable while none is mounted).
//
// path_provider: path_provider/lib/path_provider.dart getDownloadsDirectory
func (p *Provider) DownloadsDirectory(ctx context.Context) (string, error) {
	return p.one(ctx, platform.FolderDownloads)
}

// LibraryDirectory returns the Library folder of an Apple app. Every other platform answers PathUnavailable.
//
// path_provider: path_provider/lib/path_provider.dart getLibraryDirectory
func (p *Provider) LibraryDirectory(ctx context.Context) (string, error) {
	return p.one(ctx, platform.FolderLibrary)
}

// ExternalStorageDirectory returns the app's folder on Android's shared storage (Context.getExternalFilesDir), which the user can
// reach from a computer; PathUnavailable while none is mounted. Every other platform answers PathUnavailable.
//
// path_provider: path_provider/lib/path_provider.dart getExternalStorageDirectory
func (p *Provider) ExternalStorageDirectory(ctx context.Context) (string, error) {
	return p.one(ctx, platform.FolderExternalStorage)
}

// ExternalCacheDirectories returns the app's cache folders on Android's shared storage, one a mounted volume
// (Context.getExternalCacheDirs; none while none is mounted). Every other platform answers PathUnavailable.
//
// path_provider: path_provider/lib/path_provider.dart getExternalCacheDirectories
func (p *Provider) ExternalCacheDirectories(ctx context.Context) ([]string, error) {
	return p.paths.Folder(ctx, platform.FolderExternalCache)
}

// one returns the one path of a folder.
func (p *Provider) one(ctx context.Context, f platform.Folder) (string, error) {
	dirs, err := p.paths.Folder(ctx, f)
	if err != nil {
		return "", err
	}
	if len(dirs) == 0 {
		return "", errors.New(TagPathUnavailable, "the platform gave no path for the folder", "folder", f.String(),
			"platform", p.paths.Platform())
	}
	return dirs[0], nil
}
