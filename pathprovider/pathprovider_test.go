package pathprovider

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/widgets"
)

// method is a folder of a Provider, by its method.
type method struct {
	name   string
	folder platform.Folder
	call   func(p *Provider, ctx context.Context) (string, error)
}

var methods = []method{
	{"TemporaryDirectory", platform.FolderTemporary, (*Provider).TemporaryDirectory},
	{"ApplicationSupportDirectory", platform.FolderApplicationSupport, (*Provider).ApplicationSupportDirectory},
	{"ApplicationDocumentsDirectory", platform.FolderApplicationDocuments, (*Provider).ApplicationDocumentsDirectory},
	{"ApplicationCacheDirectory", platform.FolderApplicationCache, (*Provider).ApplicationCacheDirectory},
	{"DownloadsDirectory", platform.FolderDownloads, (*Provider).DownloadsDirectory},
	{"LibraryDirectory", platform.FolderLibrary, (*Provider).LibraryDirectory},
	{"ExternalStorageDirectory", platform.FolderExternalStorage, (*Provider).ExternalStorageDirectory},
	{"ExternalCacheDirectories", platform.FolderExternalCache, func(p *Provider, ctx context.Context) (string, error) {
		dirs, err := p.ExternalCacheDirectories(ctx)
		if err != nil {
			return "", err
		}
		if len(dirs) != 1 {
			return "", errors.New(tagTestUnexpectedPaths, "not one path", "count", len(dirs))
		}
		return dirs[0], nil
	}},
}

// Under gluttertest every folder is a folder of its name under the tester's temporary folder, made when it is asked for.
func TestOfGivesTheTestersFolders(t *testing.T) {
	tester := gluttertest.New(t)
	var bc widgets.BuildContext
	tester.PumpWidget(widgets.NewBuilder(func(c widgets.BuildContext) widgets.Widget {
		bc = c
		return widgets.NewSizedBox(nil)
	}))
	p := Of(bc)
	if Of(bc) != p {
		t.Error("Of gives another Provider for the same app")
	}
	root, err := tester.Paths().Root()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range methods {
		t.Run(m.name, func(t *testing.T) {
			got, err := m.call(p, context.Background())
			if err != nil {
				t.Fatalf("%s: %v", m.name, err)
			}
			if want := filepath.Join(root, m.folder.String()); got != want {
				t.Errorf("%s = %q, want %q", m.name, got, want)
			}
			if st, err := os.Stat(got); err != nil || !st.IsDir() {
				t.Errorf("%s was not made: %v", got, err)
			}
		})
	}
}

// ForApp gives the folders of the platform the test runs on: XDG on Linux (where the support and cache folders are made), none on
// the web (Node).
func TestForAppGivesThePlatformsFolders(t *testing.T) {
	switch ForApp("io.example.notes").paths.Platform() {
	case "linux":
		root := t.TempDir()
		t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
		t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
		t.Setenv("TMPDIR", filepath.Join(root, "tmp"))
		p := ForApp("io.example.notes")
		want := map[string]string{
			"TemporaryDirectory":          filepath.Join(root, "tmp"),
			"ApplicationSupportDirectory": filepath.Join(root, "data", "io.example.notes"),
			"ApplicationCacheDirectory":   filepath.Join(root, "cache", "io.example.notes"),
		}
		for _, m := range methods {
			got, err := m.call(p, context.Background())
			w, ok := want[m.name]
			switch {
			case ok && err != nil:
				t.Errorf("%s: %v", m.name, err)
			case ok && got != w:
				t.Errorf("%s = %q, want %q", m.name, got, w)
			case m.folder == platform.FolderLibrary || m.folder == platform.FolderExternalStorage || m.folder == platform.FolderExternalCache:
				if e, isErr := errors.FromError(err); !isErr || e.Tag != TagPathUnavailable {
					t.Errorf("%s = %q, %v; want PathUnavailable", m.name, got, err)
				}
			}
		}
		if st, err := os.Stat(want["ApplicationSupportDirectory"]); err != nil || !st.IsDir() {
			t.Errorf("the support folder was not made: %v", err)
		}
	case "web":
		p := ForApp("io.example.notes")
		for _, m := range methods {
			_, err := m.call(p, context.Background())
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("%s: expected *errors.Error, got %T: %v", m.name, err, err)
			}
			if !appErr.HasRoute("UnavailablePaths.Folder.PathUnavailable") || appErr.Metadata["platform"] != "web" ||
				appErr.Metadata["folder"] != m.folder.String() {
				t.Errorf("%s: %s %v", m.name, appErr.Route(), appErr.Metadata)
			}
		}
	default:
		t.Skip("the folders of this platform are tested on it")
	}
}

// stubPaths answers every folder with the same paths or error.
type stubPaths struct {
	dirs []string
	err  error
}

func (s stubPaths) Platform() string { return "stub" }

func (s stubPaths) Folder(context.Context, platform.Folder) ([]string, error) { return s.dirs, s.err }

func TestErrorRoutes(t *testing.T) {
	tests := []struct {
		name  string
		p     *Provider
		call  func(p *Provider) error
		route string
	}{
		{
			name: "a platform that gives no path",
			p:    &Provider{paths: stubPaths{}},
			call: func(p *Provider) error {
				_, err := p.DownloadsDirectory(context.Background())
				return err
			},
			route: "Provider.DownloadsDirectory->Provider.one.PathUnavailable",
		},
		{
			name: "the platform's error is returned as it is",
			p:    &Provider{paths: platform.UnavailablePaths{Name: "web"}},
			call: func(p *Provider) error {
				_, err := p.ApplicationSupportDirectory(context.Background())
				return err
			},
			route: "Provider.ApplicationSupportDirectory->Provider.one->UnavailablePaths.Folder.PathUnavailable",
		},
		{
			name: "the external caches of a platform without them",
			p:    &Provider{paths: platform.UnavailablePaths{Name: "web"}},
			call: func(p *Provider) error {
				_, err := p.ExternalCacheDirectories(context.Background())
				return err
			},
			route: "Provider.ExternalCacheDirectories->UnavailablePaths.Folder.PathUnavailable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call(tt.p)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}

// tagTestUnexpectedPaths is the tag of the error of a test's call that gets more or fewer paths than one.
const tagTestUnexpectedPaths = "TestUnexpectedPaths"
