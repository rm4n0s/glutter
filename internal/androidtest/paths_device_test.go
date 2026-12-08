//go:build glutter_android

package androidtest

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The folders of an app on Android (step 80.1): examples/dev/android-paths asks package pathprovider for every folder, through
// ForApp before RunApp and through Of, checks that each one is writable, and logs them.

var pathLine = regexp.MustCompile(`paths folder=(\w+) path=(\S*) err=(\w+) writable=(true|false)`)

// pathResult is one "paths folder=" line of the log.
type pathResult struct {
	path, err string
	writable  bool
}

// TestAndroidPathProviderFolders checks the folders on Android 8 and 16: the app's own folders under /data/user/0/<package>, the
// folders of the shared storage under /storage/emulated/0/Android/data/<package>, each one writable by the app, and no library
// folder.
func TestAndroidPathProviderFolders(t *testing.T) {
	forEachDevice(t, func(t *testing.T, e *Emulator, ctx context.Context) {
		appID := installApp(ctx, t, e, "./examples/dev/android-paths")
		t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
		_, _ = e.ADB.Output(ctx, "shell", "pm", "clear", appID)
		if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": "soft"}); err != nil {
			t.Fatal(Describe(err))
		}
		log, err := e.WaitLog(ctx, appID, "paths done", time.Minute)
		if err != nil {
			t.Fatal(Describe(err))
		}
		found := map[string][]pathResult{}
		for _, m := range pathLine.FindAllStringSubmatch(log, -1) {
			found[m[1]] = append(found[m[1]], pathResult{path: m[2], err: m[3], writable: m[4] == "true"})
		}
		// The data folder is /data/user/0/<package> or, on older systems, /data/data/<package>.
		internal := func(p, sub string) bool {
			return (strings.HasPrefix(p, "/data/user/0/"+appID+"/") || strings.HasPrefix(p, "/data/data/"+appID+"/")) &&
				strings.HasSuffix(p, "/"+sub)
		}
		external := "/storage/emulated/0/Android/data/" + appID + "/"
		checks := []struct {
			folder string
			ok     func(p string) bool
		}{
			{"temporary", func(p string) bool { return internal(p, "cache") }},
			{"applicationSupport", func(p string) bool { return internal(p, "files") }},
			{"applicationDocuments", func(p string) bool { return internal(p, "app_flutter") }},
			{"applicationCache", func(p string) bool { return internal(p, "cache") }},
			{"externalStorage", func(p string) bool { return p == external+"files" }},
			{"downloads", func(p string) bool { return p == external+"files/Download" }},
			{"externalCache", func(p string) bool { return p == external+"cache" }},
		}
		for _, c := range checks {
			got := found[c.folder]
			if len(got) == 0 {
				t.Errorf("%s: no line in the log:\n%s", c.folder, grep(log, "paths "))
				continue
			}
			if g := got[0]; g.err != "none" || !c.ok(g.path) || !g.writable {
				t.Errorf("%s: path=%q err=%s writable=%v", c.folder, g.path, g.err, g.writable)
			}
		}
		if got := found["library"]; len(got) != 1 || got[0].err != "PathUnavailable" {
			t.Errorf("library: %+v, want PathUnavailable", got)
		}
		// ForApp, before RunApp, gives the same support folder as Of.
		if sup := found["applicationSupport"]; len(sup) > 0 && !strings.Contains(log, "paths forapp support="+sup[0].path+" err=none") {
			t.Errorf("ForApp did not give %s:\n%s", sup[0].path, grep(log, "paths forapp"))
		}
	})
}
