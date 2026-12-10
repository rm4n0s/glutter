//go:build glutter_ios

package iostest_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/iostest"
	"github.com/rm4n0s/glutter/internal/iostool"
)

// The folders and the settings of an app on iOS (step 85.1): examples/dev/android-paths and examples/dev/android-prefs, the apps
// of the emulator's tests, built for the Simulator under a bundle ID of the test, installed fresh (the old app and its data are
// removed first) and uninstalled at the end.

// freshApp builds the package for the Simulator with the bundle ID, removes an earlier install of the ID (and its data), installs
// the app, and removes it again at the end of the test.
func freshApp(t *testing.T, h *iostest.Harness, pkg, id string) iostool.Device {
	t.Helper()
	root, err := iostest.ModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	res, err := iostool.Build(ctx, iostool.BuildOptions{
		Debug: true, Package: pkg, Dir: root, Out: filepath.Join(t.TempDir(), "App.app"), Simulator: true, ID: id,
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	dev, err := h.Device(ctx, "iphone")
	if err != nil {
		t.Fatalf("device: %v", err)
	}
	uninstall := func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		// An app that is not installed is no failure: uninstall says nothing then.
		_ = exec.CommandContext(ctx, "xcrun", h.Simctl.Args("uninstall", dev.UDID, id)...).Run()
	}
	uninstall()
	t.Cleanup(uninstall)
	if err := h.Simctl.Install(ctx, dev.UDID, res.Layout.App); err != nil {
		t.Fatalf("install: %v", err)
	}
	return dev
}

// container is the data container of the app, with its symbolic links resolved.
func container(t *testing.T, h *iostest.Harness, udid, id string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dir, err := h.Simctl.Container(ctx, udid, id)
	if err != nil {
		t.Fatalf("the app's container: %v", err)
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	return dir
}

// realPath resolves the symbolic links of a path that exists, and keeps one that does not.
func realPath(p string) string {
	if p == "" {
		return p
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

var iosPathLine = regexp.MustCompile(`paths folder=(\w+) path=("[^"]*"|\S*) err=(\w+) writable=(true|false)`)

// TestIOSPathProviderFolders checks the folders of path_provider_foundation on iOS: they are the folders of the app's container
// (no bundle ID after them, as Flutter's plugin on iOS), the temporary folder is the caches folder, the support and cache folders
// are made and writable, and there is no external storage. ForApp, before RunApp, gives the same support folder.
func TestIOSPathProviderFolders(t *testing.T) {
	const id = "dev.glutter.test.pathprovider"
	h := iostest.New(t)
	dev := freshApp(t, h, "./examples/dev/android-paths", id)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	app, err := h.Launch(ctx, dev.UDID, id, "GLUTTER_PATHS_PROBE=own")
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if _, err := app.WaitFor("paths done", 3*time.Minute); err != nil {
		t.Fatalf("the app did not finish: %v", err)
	}
	log := strings.Join(app.Output(), "\n")
	home := container(t, h, dev.UDID, id)

	type result struct {
		path, err string
		writable  bool
	}
	found := map[string]result{}
	for _, m := range iosPathLine.FindAllStringSubmatch(log, -1) {
		p := m[2]
		if u, err := strconv.Unquote(p); err == nil {
			p = u
		}
		found[m[1]] = result{path: realPath(p), err: m[3], writable: m[4] == "true"}
	}
	caches := filepath.Join(home, "Library", "Caches")
	support := filepath.Join(home, "Library", "Application Support")
	for _, c := range []struct {
		folder, path string
		writable     bool
		err          string
	}{
		{"temporary", caches, true, "none"},
		{"applicationSupport", support, true, "none"},
		{"applicationCache", caches, true, "none"},
		{"applicationDocuments", filepath.Join(home, "Documents"), false, "none"},
		{"downloads", filepath.Join(home, "Downloads"), false, "none"},
		{"library", filepath.Join(home, "Library"), false, "none"},
		{"externalStorage", "", false, "PathUnavailable"},
		{"externalCache", "", false, "PathUnavailable"},
	} {
		got, ok := found[c.folder]
		if !ok {
			t.Errorf("%s: no line in the log", c.folder)
			continue
		}
		if got.path != c.path || got.err != c.err || got.writable != c.writable {
			t.Errorf("%s: path=%q err=%s writable=%v, want path=%q err=%s writable=%v", c.folder, got.path, got.err, got.writable,
				c.path, c.err, c.writable)
		}
	}
	if st, err := os.Stat(support); err != nil || !st.IsDir() {
		t.Errorf("the support folder was not made: %v", err)
	}
	m := regexp.MustCompile(`paths forapp support=("[^"]*"|\S*) err=none`).FindStringSubmatch(log)
	if m == nil {
		t.Errorf("ForApp gave no support folder")
	} else {
		p := m[1]
		if u, err := strconv.Unquote(p); err == nil {
			p = u
		}
		if realPath(p) != support {
			t.Errorf("ForApp gave %q, want %q", p, support)
		}
	}
	if t.Failed() {
		t.Logf("the output:\n%s", log)
	}
}

var iosPrefsLine = regexp.MustCompile(`prefs found key=(\S+) value=(.*)`)

// iosPrefsFound is the settings that the app logged, by key, as "<Go type>:<value>".
func iosPrefsFound(log string) map[string]string {
	out := map[string]string{}
	for _, m := range iosPrefsLine.FindAllStringSubmatch(log, -1) {
		v := strings.TrimSpace(m[2])
		if u, err := strconv.Unquote(v); err == nil {
			v = u
		}
		out[m[1]] = v
	}
	return out
}

// seedPlist is what a Flutter app wrote into its NSUserDefaults, in the types of shared_preferences_foundation, with a key that is
// not one of the app's settings.
const seedPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>flutter.fflag</key><true/>
	<key>flutter.fcount</key><integer>7</integer>
	<key>flutter.fratio</key><real>0.5</real>
	<key>flutter.flist</key><array><string>x</string><string>y</string></array>
	<key>flutter.fname</key><string>Grace</string>
	<key>other</key><string>not a setting of the app</string>
</dict>
</plist>
`

// TestIOSPrefsKeepAcrossARestart: the app reads the settings that a Flutter app wrote into its NSUserDefaults (a property list in
// the app's container, written before its first start), writes its own, is stopped, starts again and reads them all; the property
// list then holds the app's values in the plugin's types.
func TestIOSPrefsKeepAcrossARestart(t *testing.T) {
	const id = "dev.glutter.test.prefs"
	h := iostest.New(t)
	dev := freshApp(t, h, "./examples/dev/android-prefs", id)
	home := container(t, h, dev.UDID, id)
	plist := filepath.Join(home, "Library", "Preferences", id+".plist")
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plist, []byte(seedPlist), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	run := func(phase, until string) string {
		t.Helper()
		app, err := h.Launch(ctx, dev.UDID, id, "GLUTTER_PREFS_PHASE="+phase)
		if err != nil {
			t.Fatalf("launch: %v", err)
		}
		if _, err := app.WaitFor(until, 3*time.Minute); err != nil {
			t.Fatalf("the %s phase did not finish: %v", phase, err)
		}
		app.Stop()
		return strings.Join(app.Output(), "\n")
	}

	written := run("write", "prefs written err=")
	if !strings.Contains(written, "prefs written err=none") {
		t.Fatalf("the write phase failed:\n%s", written)
	}
	wantFlutter := map[string]string{"fflag": "bool:true", "fcount": "int64:7", "fratio": "float64:0.5", "flist": "[]string:[x y]",
		"fname": "string:Grace"}
	got := iosPrefsFound(written)
	for k, v := range wantFlutter {
		if got[k] != v {
			t.Errorf("the Flutter app's %s read as %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(wantFlutter) {
		t.Errorf("the first start found %v, want only the Flutter app's settings", got)
	}

	read := run("read", "prefs done err=")
	if !strings.Contains(read, "prefs done err=none") {
		t.Fatalf("the read phase failed:\n%s", read)
	}
	want := map[string]string{"fflag": "bool:true", "fcount": "int64:7", "fratio": "float64:0.5", "flist": "[]string:[x y]",
		"flag": "bool:true", "count": "int64:-42", "ratio": "float64:1", "name": `string:Ünïcode "quoted"`, "list": "[]string:[a b c]"}
	got = iosPrefsFound(read)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("after the restart %s = %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["fname"]; ok || len(got) != len(want) {
		t.Errorf("after the restart the settings are %v", got)
	}

	// The property list keeps shared_preferences_foundation's types, so that a Flutter build of the app reads it. The system
	// writes it a moment after the app's change.
	types := map[string]string{"flutter.ratio": "real", "flutter.count": "integer", "flutter.flag": "true", "flutter.list": "array",
		"flutter.name": "string"}
	var xml string
	deadline := time.Now().Add(30 * time.Second)
	for {
		out, err := exec.CommandContext(ctx, "plutil", "-convert", "xml1", "-o", "-", plist).CombinedOutput()
		xml = string(out)
		missing := err != nil
		for key, typ := range types {
			if !regexp.MustCompile(`<key>` + regexp.QuoteMeta(key) + `</key>\s*<` + typ + `\b`).MatchString(xml) {
				missing = true
			}
		}
		if !missing || time.Now().After(deadline) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	for key, typ := range types {
		if !regexp.MustCompile(`<key>` + regexp.QuoteMeta(key) + `</key>\s*<` + typ + `\b`).MatchString(xml) {
			t.Errorf("the property list has no %s of the type %s", key, typ)
		}
	}
	if t.Failed() {
		t.Logf("the property list:\n%s\nthe output:\n%s\n%s", xml, written, read)
	}
}
