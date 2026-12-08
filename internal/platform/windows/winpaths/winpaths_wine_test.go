//go:build windows && glutter_wine

package winpaths

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/windows/win32"
)

// The folders of an app in the Wine prefix (.wine-test/prefix): the known folders that SHGetKnownFolderPath gives, and the app's
// own folders in them, named after its ID because a test binary has no version resource. The folders the test makes are removed.
func TestWinePathProviderFolders(t *testing.T) {
	const id = "io.example.glutter-paths-test"
	appData, localAppData := os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
	if appData == "" || localAppData == "" {
		t.Fatalf("APPDATA=%q LOCALAPPDATA=%q: the prefix has no profile", appData, localAppData)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join(appData, id))      // best effort: what the test made
		_ = os.RemoveAll(filepath.Join(localAppData, id)) // best effort
	})
	p := New(id)
	tests := []struct {
		folder platform.Folder
		// want is the path, or suffix the end of the path when want is empty.
		want, suffix string
		made         bool
	}{
		{folder: platform.FolderTemporary, want: os.TempDir(), made: true},
		{folder: platform.FolderApplicationSupport, want: filepath.Join(appData, id), made: true},
		{folder: platform.FolderApplicationCache, want: filepath.Join(localAppData, id), made: true},
		{folder: platform.FolderApplicationDocuments, suffix: `\Documents`},
		{folder: platform.FolderDownloads, suffix: `\Downloads`},
	}
	for _, tt := range tests {
		t.Run(tt.folder.String(), func(t *testing.T) {
			got, err := p.Folder(context.Background(), tt.folder)
			if err != nil {
				t.Fatalf("Folder: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("Folder = %q, want one path", got)
			}
			if tt.want != "" && !strings.EqualFold(got[0], tt.want) {
				t.Errorf("Folder = %q, want %q", got[0], tt.want)
			}
			if tt.suffix != "" && (!strings.HasSuffix(got[0], tt.suffix) || !strings.HasPrefix(strings.ToUpper(got[0]), `C:\`)) {
				t.Errorf("Folder = %q, want a folder of C: that ends in %s", got[0], tt.suffix)
			}
			if st, err := os.Stat(got[0]); tt.made && (err != nil || !st.IsDir()) {
				t.Errorf("%s was not made: %v", got[0], err)
			}
			t.Logf("%s: %s", tt.folder, got[0])
		})
	}
	for _, f := range []platform.Folder{platform.FolderLibrary, platform.FolderExternalStorage, platform.FolderExternalCache} {
		if _, err := p.Folder(context.Background(), f); err == nil {
			t.Errorf("%s: no error, want PathUnavailable", f)
		}
	}
}

// The strings of a version resource: Wine's kernel32.dll has one, whose product is Wine.
func TestWineFileVersionString(t *testing.T) {
	dir, err := win32.SystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	dll := filepath.Join(dir, "kernel32.dll")
	product, ok := win32.FileVersionString(dll, "ProductName", languageEn, encodingCP1252)
	if !ok {
		product, ok = win32.FileVersionString(dll, "ProductName", languageEn, encodingUnicode)
	}
	if !ok || !strings.Contains(product, "Wine") {
		t.Errorf("ProductName of %s = %q, %v; want Wine's", dll, product, ok)
	}
	if v, ok := win32.FileVersionString(dll, "NoSuchKey", languageEn, encodingUnicode); ok {
		t.Errorf("NoSuchKey = %q, want none", v)
	}
	if v, ok := win32.FileVersionString(filepath.Join(dir, "no-such-file.dll"), "ProductName", languageEn, encodingUnicode); ok {
		t.Errorf("the product of a missing file = %q, want none", v)
	}
}
