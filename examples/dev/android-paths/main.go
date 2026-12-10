// Command android-paths is a development example (step 80.1): it asks package pathprovider for every folder of the app, once
// through ForApp before RunApp (code without a BuildContext) and once through Of, checks that each folder it gets is writable by
// writing and removing a file in it, and logs what it found, so that the emulator test (TestAndroidPathProviderFolders) can read
// it. It uses the public API only and runs on every platform.
//
// The log lines (the default logger's, so "INFO " comes first):
//
//	paths forapp support=<path> err=<tag or none>
//	paths folder=<name> path=<path> err=<tag or none> writable=<true|false>
//	paths done
//
// ExternalCacheDirectories logs one line for each folder, or one line with an empty path when there is none.
//
// GLUTTER_PATHS_PROBE=own writes the probe file only into the app's own folders (temporary, applicationSupport, applicationCache)
// and logs writable=false for the others: on macOS (step 85.1) the documents and downloads folders are the user's, and a write
// there may make the system ask the user for access.
//
// Run it on a device or the emulator with:
//
//	go run ./cmd/glutter-android run ./examples/dev/android-paths
package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/pathprovider"
)

const appID = "dev.glutter.androidpaths"

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	support, err := pathprovider.ForApp(appID).ApplicationSupportDirectory(ctx)
	cancel()
	slog.Info("paths forapp", "support", support, "err", tagOf(err))
	err = m.RunApp(newApp(), m.RunAppOpts{
		AppID:  appID,
		Window: m.WindowConfig{Title: "Android paths", Size: m.Size{Width: 480, Height: 640}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

func newApp() m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Android paths",
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       &page{StatefulWidget: m.NewStatefulWidgetBase()},
	})
}

type page struct{ m.StatefulWidget }

func (p *page) CreateState() m.State { return &pageState{} }

type pageState struct {
	m.StateOf[*page]
	found []string
}

// folder is one folder of pathprovider, by its method.
type folder struct {
	name string
	get  func(p *pathprovider.Provider, ctx context.Context) ([]string, error)
}

func one(fn func(p *pathprovider.Provider, ctx context.Context) (string, error)) func(*pathprovider.Provider, context.Context) ([]string, error) {
	return func(p *pathprovider.Provider, ctx context.Context) ([]string, error) {
		dir, err := fn(p, ctx)
		if err != nil {
			return nil, err
		}
		return []string{dir}, nil
	}
}

var folders = []folder{
	{"temporary", one((*pathprovider.Provider).TemporaryDirectory)},
	{"applicationSupport", one((*pathprovider.Provider).ApplicationSupportDirectory)},
	{"applicationDocuments", one((*pathprovider.Provider).ApplicationDocumentsDirectory)},
	{"applicationCache", one((*pathprovider.Provider).ApplicationCacheDirectory)},
	{"downloads", one((*pathprovider.Provider).DownloadsDirectory)},
	{"library", one((*pathprovider.Provider).LibraryDirectory)},
	{"externalStorage", one((*pathprovider.Provider).ExternalStorageDirectory)},
	{"externalCache", (*pathprovider.Provider).ExternalCacheDirectories},
}

func (s *pageState) InitState() {
	p := pathprovider.Of(s.Context())
	var lines []string
	s.GoErr(func(ctx context.Context) error {
		for _, f := range folders {
			dirs, err := f.get(p, ctx)
			if err != nil || len(dirs) == 0 {
				dirs = []string{""}
			}
			for _, dir := range dirs {
				writable := dir != "" && probe(f.name) && canWrite(dir)
				slog.Info("paths", "folder", f.name, "path", dir, "err", tagOf(err), "writable", writable)
				lines = append(lines, f.name+": "+dir)
			}
		}
		slog.Info("paths done")
		return nil
	}, func(error) {
		s.SetState(func() { s.found = lines })
	})
}

// probe says whether the app writes its probe file into the folder: always, or with GLUTTER_PATHS_PROBE=own only into its own
// folders.
func probe(folder string) bool {
	if os.Getenv("GLUTTER_PATHS_PROBE") != "own" {
		return true
	}
	return folder == "temporary" || folder == "applicationSupport" || folder == "applicationCache"
}

// canWrite writes a file into the folder and removes it.
func canWrite(dir string) bool {
	name := filepath.Join(dir, "glutter-paths-probe")
	if err := os.WriteFile(name, []byte("probe"), 0o600); err != nil {
		return false
	}
	return os.Remove(name) == nil
}

// tagOf is the tag of the error, "none" for no error.
func tagOf(err error) string {
	if err == nil {
		return "none"
	}
	if e, ok := errors.FromError(err); ok {
		return e.Tag
	}
	return "untagged"
}

func (s *pageState) Build(bc m.BuildContext) m.Widget {
	children := make([]m.Widget, 0, len(s.found))
	for _, l := range s.found {
		children = append(children, m.NewText(l))
	}
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Folders")}),
		Body:   m.NewPadding(m.NewEdgeInsetsAll(16), m.NewColumn(children)),
	})
}
