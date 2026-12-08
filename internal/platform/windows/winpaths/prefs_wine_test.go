//go:build windows && glutter_wine

package winpaths

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/prefsfile"
)

// The settings file of an app in the Wine prefix (step 80.2): shared_preferences.json in %APPDATA%\<app>, read back by another store
// of the same app (as a program started again), with the file of Flutter's plugin read. The folder the test makes is removed.
func TestWinePrefsKeepAcrossARestart(t *testing.T) {
	const id = "io.example.glutter-prefs-test"
	dir := filepath.Join(os.Getenv("APPDATA"), id)
	t.Cleanup(func() { _ = os.RemoveAll(dir) }) // best effort: what the test made
	ctx := context.Background()
	first := prefsfile.New(New(id), prefsfile.FS{})
	path, err := first.Path(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(path, filepath.Join(dir, "shared_preferences.json")) {
		t.Errorf("the file is %s, want it in %s", path, dir)
	}
	// What shared_preferences_windows writes, by hand from its source.
	if err := os.WriteFile(path, []byte(`{"flutter.fcount":7,"flutter.fratio":0.5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"flutter.flag": true, "flutter.name": "Ünïcode", "flutter.list": []string{"a", "b"}, "flutter.ratio": 1.0} {
		if err := first.Set(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.Remove(ctx, []string{"flutter.fratio"}); err != nil {
		t.Fatal(err)
	}
	got, err := prefsfile.New(New(id), prefsfile.FS{}).All(ctx)
	want := map[string]any{"flutter.fcount": int64(7), "flutter.flag": true, "flutter.name": "Ünïcode", "flutter.list": []string{"a", "b"},
		"flutter.ratio": 1.0}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the second store read %v, %v; want %v", got, err, want)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".shared_preferences-*")); len(matches) != 0 {
		t.Errorf("temporary files are left: %v", matches)
	}
}
