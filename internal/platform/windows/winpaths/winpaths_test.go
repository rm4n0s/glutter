package winpaths

import (
	"context"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// fakeSystem is a Windows of a test: its known folders, the strings of its version resource in one code page, and the folders it
// has made.
type fakeSystem struct {
	known    map[KnownFolder]string
	hresult  uint32
	strings  map[string]string
	language string
	codepage string
	exe      string
	exeErr   bool
	mkdirErr bool
	dirs     map[string]bool
}

func (s *fakeSystem) KnownFolder(id KnownFolder) (string, uint32, error) {
	if p, ok := s.known[id]; ok {
		return p, 0, nil
	}
	return "", s.hresult, nil
}

func (s *fakeSystem) VersionString(key, language, codepage string) (string, bool) {
	if language != s.language || codepage != s.codepage {
		return "", false
	}
	v, ok := s.strings[key]
	return v, ok
}

func (s *fakeSystem) Executable() (string, error) {
	if s.exeErr {
		return "", errors.New(platform.TagPathUnavailable, "no program", "platform", "windows")
	}
	return s.exe, nil
}

func (s *fakeSystem) TempDir() string { return `C:\Users\u\AppData\Local\Temp` }

func (s *fakeSystem) IsDir(path string) bool { return s.dirs[path] }

func (s *fakeSystem) MkdirAll(path string) error {
	if s.mkdirErr {
		return errors.New(platform.TagPathCreateFailed, "access denied", "path", path)
	}
	if s.dirs == nil {
		s.dirs = map[string]bool{}
	}
	s.dirs[path] = true
	return nil
}

func newFake() *fakeSystem {
	return &fakeSystem{
		known: map[KnownFolder]string{
			RoamingAppData: `C:\Users\u\AppData\Roaming`, LocalAppData: `C:\Users\u\AppData\Local`,
			Documents: `C:\Users\u\Documents`, Downloads: `C:\Users\u\Downloads`,
		},
		language: languageEn, codepage: encodingUnicode, exe: `C:\apps\flutter_tester.exe`,
	}
}

// The cases of path_provider_windows_test.dart, with the app's ID that Glutter adds before the program's name.
func TestFolder(t *testing.T) {
	long := strings.Repeat("A", 255)
	tests := []struct {
		name     string
		appID    string
		setup    func(*fakeSystem)
		folder   platform.Folder
		want     string
		notMade  bool
		preExist bool
	}{
		{name: "getTemporaryPath", folder: platform.FolderTemporary, want: `C:\Users\u\AppData\Local\Temp`},
		{name: "getApplicationSupportPath with no version info", folder: platform.FolderApplicationSupport,
			want: `C:\Users\u\AppData\Roaming\flutter_tester`},
		{name: "getApplicationSupportPath with full version info in CP1252", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) {
				s.codepage = encodingCP1252
				s.strings = map[string]string{"CompanyName": "A Company", "ProductName": "Amazing App"}
			},
			want: `C:\Users\u\AppData\Roaming\A Company\Amazing App`},
		{name: "getApplicationSupportPath with full version info in Unicode", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) {
				s.strings = map[string]string{"CompanyName": "A Company", "ProductName": "Amazing App"}
			},
			want: `C:\Users\u\AppData\Roaming\A Company\Amazing App`},
		{name: "getApplicationSupportPath with full version info in Unsupported Encoding", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) {
				s.language, s.codepage = "0000", "0000"
				s.strings = map[string]string{"CompanyName": "A Company", "ProductName": "Amazing App"}
			},
			want: `C:\Users\u\AppData\Roaming\flutter_tester`},
		{name: "getApplicationSupportPath with missing company", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) { s.strings = map[string]string{"ProductName": "Amazing App"} },
			want:  `C:\Users\u\AppData\Roaming\Amazing App`},
		{name: "getApplicationSupportPath with problematic values", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) {
				s.strings = map[string]string{"CompanyName": `A <Bad> Company: Name.`, "ProductName": `A"/Terrible\|App?*Name`}
			},
			want: `C:\Users\u\AppData\Roaming\A _Bad_ Company_ Name\A__Terrible__App__Name`},
		{name: "getApplicationSupportPath with a completely invalid company", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) { s.strings = map[string]string{"CompanyName": "..", "ProductName": "Amazing App"} },
			want:  `C:\Users\u\AppData\Roaming\Amazing App`},
		{name: "getApplicationSupportPath with very long app name", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) {
				s.strings = map[string]string{"CompanyName": "A Company", "ProductName": long + long}
			},
			want: `C:\Users\u\AppData\Roaming\A Company\` + long, notMade: true},
		{name: "getApplicationDocumentsPath", folder: platform.FolderApplicationDocuments, want: `C:\Users\u\Documents`, notMade: true},
		{name: "getApplicationCachePath", folder: platform.FolderApplicationCache,
			setup: func(s *fakeSystem) {
				s.codepage = encodingCP1252
				s.strings = map[string]string{"CompanyName": "A Company", "ProductName": "Amazing App"}
			},
			want: `C:\Users\u\AppData\Local\A Company\Amazing App`},
		{name: "getDownloadsPath", folder: platform.FolderDownloads, want: `C:\Users\u\Downloads`, notMade: true},
		{name: "the app's ID names the folder of a program without a product name", appID: "io.example.notes",
			folder: platform.FolderApplicationSupport, want: `C:\Users\u\AppData\Roaming\io.example.notes`},
		{name: "the product name wins over the app's ID", appID: "io.example.notes", folder: platform.FolderApplicationCache,
			setup: func(s *fakeSystem) { s.strings = map[string]string{"ProductName": "Notes"} },
			want:  `C:\Users\u\AppData\Local\Notes`},
		{name: "a folder that exists is not made again", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) {
				s.dirs = map[string]bool{`C:\Users\u\AppData\Roaming\flutter_tester`: true}
				s.mkdirErr = true
			},
			want: `C:\Users\u\AppData\Roaming\flutter_tester`, preExist: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sys := newFake()
			if tt.setup != nil {
				tt.setup(sys)
			}
			got, err := NewWithSystem(tt.appID, sys).Folder(context.Background(), tt.folder)
			if err != nil {
				t.Fatalf("Folder: %v", err)
			}
			if len(got) != 1 || got[0] != tt.want {
				t.Fatalf("Folder = %q, want %q", got, tt.want)
			}
			if made := sys.dirs[tt.want]; made == tt.notMade && !tt.preExist {
				t.Errorf("made = %v, want %v", made, !tt.notMade)
			}
		})
	}
}

func TestFolderErrors(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(*fakeSystem)
		folder platform.Folder
		route  string
		meta   map[string]any
	}{
		{name: "a known folder that SHGetKnownFolderPath does not give", folder: platform.FolderDownloads,
			setup: func(s *fakeSystem) { delete(s.known, Downloads); s.hresult = 0x80070002 },
			route: "Paths.Folder->Paths.knownFolder.PathUnavailable",
			meta:  map[string]any{"folder": "downloads", "knownFolder": string(Downloads), "hresult": uint32(0x80070002)}},
		{name: "the support folder cannot be made", folder: platform.FolderApplicationSupport,
			setup: func(s *fakeSystem) { s.mkdirErr = true },
			route: "Paths.Folder->fakeSystem.MkdirAll.PathCreateFailed",
			meta:  map[string]any{"folder": "applicationSupport", "path": `C:\Users\u\AppData\Roaming\flutter_tester`}},
		{name: "the temporary folder cannot be made", folder: platform.FolderTemporary,
			setup: func(s *fakeSystem) { s.mkdirErr = true },
			route: "Paths.Folder->fakeSystem.MkdirAll.PathCreateFailed", meta: map[string]any{"folder": "temporary"}},
		{name: "no product, no ID and no program", folder: platform.FolderApplicationCache,
			setup: func(s *fakeSystem) { s.exeErr = true },
			route: "Paths.Folder->Paths.appSubdirectory->fakeSystem.Executable.PathUnavailable"},
		{name: "Windows has no library folder", folder: platform.FolderLibrary,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "library", "platform": "windows"}},
		{name: "Windows has no external cache", folder: platform.FolderExternalCache,
			route: "Paths.Folder.PathUnavailable", meta: map[string]any{"folder": "externalCache"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sys := newFake()
			if tt.setup != nil {
				tt.setup(sys)
			}
			_, err := NewWithSystem("", sys).Folder(context.Background(), tt.folder)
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

func TestSanitizedDirectoryName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Amazing App", "Amazing App"},
		{`A <Bad> Company: Name.`, "A _Bad_ Company_ Name"},
		{"..", ""},
		{"  ", ""},
		{"name. . ", "name. "},
		{strings.Repeat("ü", 300), strings.Repeat("ü", 255)},
		{strings.Repeat("a", 254) + "😀", strings.Repeat("a", 254)},
	}
	for _, tt := range tests {
		if got := SanitizedDirectoryName(tt.in); got != tt.want {
			t.Errorf("SanitizedDirectoryName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
