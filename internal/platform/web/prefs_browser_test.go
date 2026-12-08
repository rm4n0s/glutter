//go:build glutter_browser

package web_test

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// The settings test builds internal/platform/web/prefstest, which reads and writes settings with package prefs in the page's
// localStorage (step 80.2).

var (
	prefsOnce sync.Once
	prefsDir  string
	prefsErr  error
)

func prefsSite(t *testing.T) string {
	t.Helper()
	prefsOnce.Do(func() {
		if prefsDir, prefsErr = os.MkdirTemp("", "glutter-web-prefstest-"); prefsErr != nil {
			return
		}
		_, prefsErr = webtool.Build(context.Background(), webtool.BuildOptions{
			Debug:   true,
			Package: "./internal/platform/web/prefstest", Dir: webtest.ModuleRoot(t), OutDir: prefsDir,
		})
	})
	if prefsErr != nil {
		t.Fatalf("building the settings test app for the web: %v", prefsErr)
	}
	return prefsDir
}

func cleanupPrefsSite() {
	if prefsDir != "" {
		_ = os.RemoveAll(prefsDir) // a temporary directory: a leftover is harmless
	}
}

// prefsObservations mirrors what prefstest posts.
type prefsObservations struct {
	Mode    string               `json:"mode"`
	Flutter map[string]any       `json:"flutter"`
	Read    map[string]any       `json:"read"`
	Stored  map[string]string    `json:"stored"`
	Errors  map[string][2]string `json:"errors"`
	Fail    string               `json:"fail"`
}

func runPrefs(t *testing.T, b webtest.Browser, mode string) prefsObservations {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: prefsSite(t), Browser: b, Width: 320, Height: 240,
		Query: url.Values{"GLUTTER_PREFS_MODE": {mode}}}, "prefs")
	if err != nil {
		if appErr, ok := errors.FromError(err); ok {
			t.Fatalf("Await in %s: %v\nmetadata: %v", b, err, appErr.Metadata)
		}
		t.Fatalf("Await in %s: %v", b, err)
	}
	var o prefsObservations
	if err := json.Unmarshal(res.Data, &o); err != nil {
		t.Fatalf("the result is not the observations: %v\n%s", err, res.Data)
	}
	t.Logf("%+v", o)
	if o.Fail != "" {
		t.Fatalf("the app failed: %s", o.Fail)
	}
	return o
}

// TestBrowserPrefs: the settings that shared_preferences_web wrote are read, the ones prefs writes are in localStorage as that plugin
// writes them, and they are there when the page is loaded again. (JSON numbers come back from the page as float64.)
func TestBrowserPrefs(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		o := runPrefs(t, b, "keep")
		wantFlutter := map[string]any{"fcount": 7.0, "fratio": 0.5, "fname": "Grace", "fflag": true, "flist": []any{"x", "y"}}
		if !reflect.DeepEqual(o.Flutter, wantFlutter) {
			t.Errorf("Flutter's settings read as %v, want %v", o.Flutter, wantFlutter)
		}
		wantRead := map[string]any{"fcount": 7.0, "fratio": 0.5, "fflag": true, "flist": []any{"x", "y"},
			"flag": true, "count": 42.0, "ratio": 1.0, "name": "Ada <&>", "list": []any{"a", "b"}}
		if !reflect.DeepEqual(o.Read, wantRead) {
			t.Errorf("after the reload the settings are %v, want %v", o.Read, wantRead)
		}
		wantStored := map[string]string{"flutter.flag": "true", "flutter.count": "42", "flutter.ratio": "1.0",
			"flutter.name": `"Ada <&>"`, "flutter.list": `["a","b"]`, "theme": "dark"}
		for k, v := range wantStored {
			if o.Stored[k] != v {
				t.Errorf("localStorage[%s] = %q, want %q", k, o.Stored[k], v)
			}
		}
		if _, ok := o.Stored["flutter.fname"]; ok {
			t.Error("the removed setting is still in localStorage")
		}
	})
}

// TestBrowserPrefsRefused: a localStorage that throws, as in private mode, is PrefsUnavailable.
func TestBrowserPrefsRefused(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		o := runPrefs(t, b, "refused")
		for call, route := range map[string]string{"get": "SettingsStore.All.PrefsUnavailable", "set": "SettingsStore.Set.PrefsUnavailable"} {
			got := o.Errors[call]
			if got[0] != platform.TagPrefsUnavailable || !strings.Contains(got[1], route) {
				t.Errorf("%s: tag %q route %q, want %s", call, got[0], got[1], route)
			}
		}
	})
}
