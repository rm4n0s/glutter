// Package winpaths gives the folders of an app on Windows, from the known folders and the version resource of the program, where
// path_provider_windows finds them (step 80.1). The rules are plain Go over a System, so tables test them on any host;
// system_windows.go has the calls into Windows.
//
// Ported from path_provider_windows (flutter/packages, BSD-3-Clause, lib/src/path_provider_windows_real.dart); changed.
package winpaths

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// KnownFolder is a known folder of Windows, by the text of its ID (KNOWNFOLDERID).
//
// Flutter: no counterpart (path_provider_windows: folders.dart WindowsKnownFolder)
type KnownFolder string

// The known folders that path_provider_windows uses.
const (
	// RoamingAppData is %APPDATA%, the folder of the support files.
	//
	// path_provider: path_provider_windows/lib/src/folders.dart WindowsKnownFolder.RoamingAppData
	RoamingAppData KnownFolder = "{3EB685DB-65F9-4CF6-A03A-E3EF65729F3D}"
	// LocalAppData is %LOCALAPPDATA%, the folder of the cache.
	//
	// path_provider: path_provider_windows/lib/src/folders.dart WindowsKnownFolder.LocalAppData
	LocalAppData KnownFolder = "{F1B32785-6FBA-4FCF-9D55-7B8E7F157091}"
	// Documents is the user's documents.
	//
	// path_provider: path_provider_windows/lib/src/folders.dart WindowsKnownFolder.Documents
	Documents KnownFolder = "{FDD39AD0-238F-46AF-ADB4-6C85480369C7}"
	// Downloads is the user's downloads.
	//
	// path_provider: path_provider_windows/lib/src/folders.dart WindowsKnownFolder.Downloads
	Downloads KnownFolder = "{374DE290-123F-4565-9164-39C4925E467B}"
)

// The language and the code pages of the strings of the version resource that path_provider_windows reads: English, in CP1252
// and then in Unicode (the one glutter-windows writes).
const (
	languageEn      = "0409"
	encodingCP1252  = "04e4"
	encodingUnicode = "04b0"
)

// maxPath is MAX_PATH: a folder with a longer path is not made, as path_provider_windows does not.
const maxPath = 260

// System is what the rules need of Windows.
//
// Flutter: no counterpart
type System interface {
	// KnownFolder returns the path of the known folder; on failure the path is empty and hresult is the code of
	// SHGetKnownFolderPath, or err is set when the function cannot be called.
	KnownFolder(id KnownFolder) (path string, hresult uint32, err error)
	// VersionString reads a string of the program's version resource; ok is false when there is none.
	VersionString(key, language, codepage string) (value string, ok bool)
	// Executable is the path of the program.
	Executable() (string, error)
	// TempDir is the temporary folder (GetTempPath, without its last backslash).
	TempDir() string
	// IsDir says whether the path is a folder that exists, and MkdirAll makes it with its parents (PathCreateFailed, with the
	// metadata "path"). The errors of System are tagged by it.
	IsDir(path string) bool
	MkdirAll(path string) error
}

// Paths is the folders service of an app on Windows.
//
// path_provider: path_provider_windows/lib/src/path_provider_windows_real.dart PathProviderWindows
type Paths struct {
	appID string
	sys   System
}

var _ platform.Paths = (*Paths)(nil)

// NewWithSystem returns the folders of the app with the application ID over the system: the program's product name names the
// app's folders, and the ID does when the program has none.
//
// path_provider: path_provider_windows/lib/src/path_provider_windows_real.dart PathProviderWindows
func NewWithSystem(appID string, sys System) *Paths { return &Paths{appID: appID, sys: sys} }

// Platform implements platform.Paths.
func (p *Paths) Platform() string { return "windows" }

// Folder implements platform.Paths. The support and cache folders are the app's own folders in RoamingAppData and LocalAppData,
// made when they are asked for; the documents and downloads folders are the user's; the temporary folder is made when it is
// missing. Windows has no library or external storage folder.
func (p *Paths) Folder(_ context.Context, f platform.Folder) ([]string, error) {
	switch f {
	case platform.FolderTemporary:
		dir := p.sys.TempDir()
		if !p.sys.IsDir(dir) {
			if err := p.sys.MkdirAll(dir); err != nil {
				return nil, withFolder(err, f)
			}
		}
		return []string{dir}, nil
	case platform.FolderApplicationSupport, platform.FolderApplicationCache:
		known := RoamingAppData
		if f == platform.FolderApplicationCache {
			known = LocalAppData
		}
		base, err := p.knownFolder(f, known)
		if err != nil {
			return nil, err
		}
		sub, err := p.appSubdirectory()
		if err != nil {
			return nil, err
		}
		dir := base + `\` + sub
		if len(utf16.Encode([]rune(dir))) <= maxPath && !p.sys.IsDir(dir) {
			if err := p.sys.MkdirAll(dir); err != nil {
				return nil, withFolder(err, f)
			}
		}
		return []string{dir}, nil
	case platform.FolderApplicationDocuments, platform.FolderDownloads:
		known := Documents
		if f == platform.FolderDownloads {
			known = Downloads
		}
		dir, err := p.knownFolder(f, known)
		if err != nil {
			return nil, err
		}
		return []string{dir}, nil
	}
	return nil, errors.New(platform.TagPathUnavailable, "Windows has no such folder", "folder", f.String(), "platform", "windows")
}

// knownFolder is the path of the known folder, or PathUnavailable with the HRESULT of SHGetKnownFolderPath.
//
// path_provider: path_provider_windows/lib/src/path_provider_windows_real.dart PathProviderWindows.getPath
func (p *Paths) knownFolder(f platform.Folder, id KnownFolder) (string, error) {
	path, hr, err := p.sys.KnownFolder(id)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", errors.New(platform.TagPathUnavailable, "SHGetKnownFolderPath failed", "folder", f.String(), "platform", "windows",
			"knownFolder", string(id), "hresult", hr)
	}
	return path, nil
}

// appSubdirectory is the app's folder under a known folder: <company>\<product> of the program's version resource, or <product>
// alone; the product is the application ID when the resource has none, and the program's name when there is no ID either.
//
// path_provider: path_provider_windows/lib/src/path_provider_windows_real.dart PathProviderWindows._getApplicationSpecificSubdirectory
func (p *Paths) appSubdirectory() (string, error) {
	company := SanitizedDirectoryName(p.versionString("CompanyName"))
	product := SanitizedDirectoryName(p.versionString("ProductName"))
	if product == "" {
		product = SanitizedDirectoryName(p.appID)
	}
	if product == "" {
		exe, err := p.sys.Executable()
		if err != nil {
			return "", err
		}
		name := exe[strings.LastIndexAny(exe, `\/`)+1:]
		if dot := strings.LastIndexByte(name, '.'); dot > 0 {
			name = name[:dot]
		}
		product = name
	}
	if company != "" {
		return company + `\` + product, nil
	}
	return product, nil
}

// versionString is the string of the version resource in English, in CP1252 or else in Unicode.
func (p *Paths) versionString(key string) string {
	if v, ok := p.sys.VersionString(key, languageEn, encodingCP1252); ok {
		return v
	}
	v, _ := p.sys.VersionString(key, languageEn, encodingUnicode)
	return v
}

// withFolder adds the folder to the metadata of an error of the System, which knows only the path.
func withFolder(err error, f platform.Folder) error {
	if e, ok := errors.FromError(err); ok {
		return e.SetMetadata("folder", f.String())
	}
	return err
}

var reservedChars = regexp.MustCompile(`[<>:"/\\|?*]`)

// SanitizedDirectoryName makes a name that Windows takes as a folder: the reserved characters become "_", the spaces and the dots
// at the end go, and the name is cut to 255 UTF-16 units. It returns "" for a name that is left empty.
//
// path_provider: path_provider_windows/lib/src/path_provider_windows_real.dart PathProviderWindows._sanitizedDirectoryName
func SanitizedDirectoryName(raw string) string {
	s := reservedChars.ReplaceAllString(raw, "_")
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	s = strings.TrimRight(s, ".")
	const maxComponentLength = 255
	if u := utf16.Encode([]rune(s)); len(u) > maxComponentLength {
		u = u[:maxComponentLength]
		if utf16.IsSurrogate(rune(u[len(u)-1])) && u[len(u)-1] < 0xDC00 {
			u = u[:len(u)-1] // the first half of a pair would be cut from its second
		}
		s = string(utf16.Decode(u))
	}
	return s
}
