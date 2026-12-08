package android

import (
	"context"
	"encoding/binary"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// opFolders is the operation of the activity's command call that asks for the folders of the app (step 80.1), done on the main thread
// by AppFolders.java: A is the number of the request. The answer's code is answerOK with the folders (see decodeFolders) as its text,
// or answerFailed with the reason. desktop.go has 19 to 23, audio.go 29 and 30.
const opFolders = 31

// appFolders are the folders the Java side gave.
type appFolders struct {
	files, cache, documents, externalFiles, downloads string
	externalCaches                                    []string
}

// decodeFolders reads the answer to opFolders: fields of a four-byte big-endian length and that many bytes of UTF-8, which are the
// files, cache, documents, external files and downloads folders (the last two empty when no shared storage is mounted), then the
// external cache folders. ok is false for a text that is cut short.
func decodeFolders(text string) (appFolders, bool) {
	var fields []string
	b := []byte(text)
	for len(b) > 0 {
		if len(b) < 4 {
			return appFolders{}, false
		}
		n := binary.BigEndian.Uint32(b)
		b = b[4:]
		if uint64(n) > uint64(len(b)) {
			return appFolders{}, false
		}
		fields = append(fields, string(b[:n]))
		b = b[n:]
	}
	if len(fields) < 5 {
		return appFolders{}, false
	}
	return appFolders{files: fields[0], cache: fields[1], documents: fields[2], externalFiles: fields[3], downloads: fields[4],
		externalCaches: fields[5:]}, true
}

// Paths is the folders service of an Android app: the folders of its Context, which the Java side gives (Context.getFilesDir,
// getCacheDir, getDir("flutter"), getExternalFilesDir, getExternalFilesDirs(DIRECTORY_DOWNLOADS) and getExternalCacheDirs).
//
// path_provider: path_provider_android/lib/src/path_provider_android_real.dart PathProviderAndroid
type Paths struct {
	b *bridge
	h host
}

var _ platform.Paths = (*Paths)(nil)

// Platform implements platform.Paths.
func (p *Paths) Platform() string { return "android" }

// Folder implements platform.Paths. It asks the main thread and waits for its answer, until ctx ends: it must not be called on the
// main thread of Android. The temporary folder is the cache folder, as path_provider_android has it; the external storage and the
// downloads folders are PathUnavailable while no shared storage is mounted; Android has no library folder.
//
// path_provider: path_provider_android/lib/src/path_provider_android_real.dart PathProviderAndroid
func (p *Paths) Folder(ctx context.Context, f platform.Folder) ([]string, error) {
	if f == platform.FolderLibrary {
		return nil, errors.New(platform.TagPathUnavailable, "Android has no such folder", "folder", f.String(), "platform", "android")
	}
	ans, err := p.b.linkOf(p.h).call(ctx, command{Op: opFolders})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			// The wait ended with ctx: the cancellation stays the cause of the error.
			return nil, errors.NewErr(platform.TagPathUnavailable, ctxErr).SetMetadata("folder", f.String(), "platform", "android",
				"reason", err.Error())
		}
		// The link's error is the activity's refusal, a plain reason: it is kept as the metadata "reason".
		return nil, errors.New(platform.TagPathUnavailable, "the activity did not give the folders", "folder", f.String(),
			"platform", "android", "reason", err.Error())
	}
	if ans.code != answerOK {
		return nil, errors.New(platform.TagPathUnavailable, "the activity could not read the folders", "folder", f.String(),
			"platform", "android", "reason", ans.text)
	}
	folders, ok := decodeFolders(ans.text)
	if !ok {
		return nil, errors.New(platform.TagPathUnavailable, "the answer of the activity is cut short", "folder", f.String(),
			"platform", "android", "length", len(ans.text))
	}
	var dir string
	switch f {
	case platform.FolderTemporary, platform.FolderApplicationCache:
		dir = folders.cache
	case platform.FolderApplicationSupport:
		dir = folders.files
	case platform.FolderApplicationDocuments:
		dir = folders.documents
	case platform.FolderExternalStorage:
		dir = folders.externalFiles
	case platform.FolderDownloads:
		dir = folders.downloads
	case platform.FolderExternalCache:
		return append([]string(nil), folders.externalCaches...), nil
	}
	if dir == "" {
		return nil, errors.New(platform.TagPathUnavailable, "the folder is not there (no shared storage is mounted)", "folder",
			f.String(), "platform", "android")
	}
	return []string{dir}, nil
}
