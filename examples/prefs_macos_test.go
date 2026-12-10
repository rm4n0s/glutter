//go:build darwin && !ios && glutter_display

package examples

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/mactool"
)

// The folders and the settings of an app on macOS (step 85.1): examples/dev/android-paths and examples/dev/android-prefs, the apps
// of the emulator's tests, built as signed bundles with glutter-macos's library (mactool) under a bundle ID of the test, as
// accessory apps that never take the focus. Run them with `go test -tags glutter_display -run 'PathProviderFolders|Prefs' -v
// ./examples`.

// buildBundle builds the package as a debug bundle with the bundle ID.
func buildBundle(ctx context.Context, t *testing.T, pkg, name, id string) string {
	t.Helper()
	res, err := mactool.Build(ctx, mactool.BuildOptions{Debug: true, Package: pkg, Dir: "..", Out: filepath.Join(t.TempDir(), name+".app"),
		Name: name, ID: id})
	if err != nil {
		t.Fatalf("glutter-macos build %s: %v", pkg, err)
	}
	return res.Layout.Executable
}

// runUntil runs the app until its output has a line that matches want, then stops it with SIGTERM (SIGKILL ten seconds later),
// and returns the output.
func runUntil(ctx context.Context, t *testing.T, exe string, env []string, want string) string {
	t.Helper()
	run, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	cmd := exec.CommandContext(run, exe)
	cmd.Env = append(append(os.Environ(), "GLUTTER_MACOS_ACCESSORY=1", "GLUTTER_RENDERER=soft"), env...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(want)
	var (
		mu    sync.Mutex
		out   strings.Builder
		found = make(chan struct{})
	)
	go func() {
		sc := bufio.NewScanner(r)
		seen := false
		for sc.Scan() {
			mu.Lock()
			out.WriteString(sc.Text() + "\n")
			mu.Unlock()
			if !seen && re.MatchString(sc.Text()) {
				seen = true
				close(found)
			}
		}
	}()
	select {
	case <-found:
	case <-run.Done():
	}
	stop()
	_ = cmd.Wait()
	_ = w.Close()
	mu.Lock()
	defer mu.Unlock()
	if !re.MatchString(out.String()) {
		t.Fatalf("the app printed no %q:\n%s", want, out.String())
	}
	return out.String()
}

var macPathLine = regexp.MustCompile(`paths folder=(\w+) path=("[^"]*"|\S*) err=(\w+) writable=(true|false)`)

// TestMacOSPathProviderFolders checks the folders of path_provider_foundation on macOS: the support and cache folders are the
// app's folders, named after its bundle ID, under ~/Library/Application Support and ~/Library/Caches, made and writable; the
// temporary folder is the cache folder; the documents, downloads and library folders are the user's (not written to, so that the
// system asks the user nothing); there is no external storage. ForApp, before RunApp, gives the same support folder. The folders
// that the app made are removed.
func TestMacOSPathProviderFolders(t *testing.T) {
	const id = "dev.glutter.test.pathprovider"
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	support := filepath.Join(home, "Library", "Application Support", id)
	cache := filepath.Join(home, "Library", "Caches", id)
	clean := func() {
		for _, d := range []string{support, cache} {
			if err := os.RemoveAll(d); err != nil {
				t.Errorf("remove %s: %v", d, err)
			}
		}
	}
	clean()
	t.Cleanup(clean)
	exe := buildBundle(ctx, t, "./examples/dev/android-paths", "androidpaths", id)
	log := runUntil(ctx, t, exe, []string{"GLUTTER_PATHS_PROBE=own"}, "paths done")

	type result struct {
		path, err string
		writable  bool
	}
	found := map[string]result{}
	for _, m := range macPathLine.FindAllStringSubmatch(log, -1) {
		p := m[2]
		if u, err := strconv.Unquote(p); err == nil {
			p = u
		}
		found[m[1]] = result{path: p, err: m[3], writable: m[4] == "true"}
	}
	for _, c := range []struct {
		folder, path string
		writable     bool
		err          string
	}{
		{"temporary", cache, true, "none"},
		{"applicationSupport", support, true, "none"},
		{"applicationCache", cache, true, "none"},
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
	if !regexp.MustCompile(`paths forapp support=("?)` + regexp.QuoteMeta(support) + `("?) err=none`).MatchString(log) {
		t.Errorf("ForApp did not give %s", support)
	}
	if t.Failed() {
		t.Logf("the output:\n%s", log)
	}
}

var macPrefsLine = regexp.MustCompile(`prefs found key=(\S+) value=(.*)`)

// macPrefsFound is the settings that the app logged, by key, as "<Go type>:<value>".
func macPrefsFound(log string) map[string]string {
	out := map[string]string{}
	for _, m := range macPrefsLine.FindAllStringSubmatch(log, -1) {
		v := strings.TrimSpace(m[2])
		if u, err := strconv.Unquote(v); err == nil {
			v = u
		}
		out[m[1]] = v
	}
	return out
}

// TestMacOSPrefsKeepAcrossARestart: the app reads the settings that a Flutter app wrote into its NSUserDefaults (written here with
// the defaults tool, in the types of shared_preferences_foundation), writes its own, is stopped, starts again and reads them all;
// the defaults tool then reads the app's values in the plugin's types. The app's domain is removed.
func TestMacOSPrefsKeepAcrossARestart(t *testing.T) {
	const id = "dev.glutter.test.prefs"
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	_ = exec.Command("defaults", "delete", id).Run()
	t.Cleanup(func() { _ = exec.Command("defaults", "delete", id).Run() })
	for _, args := range [][]string{
		{"flutter.fflag", "-bool", "true"}, {"flutter.fcount", "-int", "7"}, {"flutter.fratio", "-float", "0.5"},
		{"flutter.flist", "-array", "x", "y"}, {"flutter.fname", "-string", "Grace"}, {"other", "-string", "not a setting of the app"},
	} {
		if out, err := exec.Command("defaults", append([]string{"write", id}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("defaults write %v: %v\n%s", args, err, out)
		}
	}
	exe := buildBundle(ctx, t, "./examples/dev/android-prefs", "androidprefs", id)

	written := runUntil(ctx, t, exe, []string{"GLUTTER_PREFS_PHASE=write"}, `prefs written err=\w+`)
	if !strings.Contains(written, "prefs written err=none") {
		t.Fatalf("the write phase failed:\n%s", written)
	}
	wantFlutter := map[string]string{"fflag": "bool:true", "fcount": "int64:7", "fratio": "float64:0.5", "flist": "[]string:[x y]",
		"fname": "string:Grace"}
	got := macPrefsFound(written)
	for k, v := range wantFlutter {
		if got[k] != v {
			t.Errorf("the Flutter app's %s read as %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(wantFlutter) {
		t.Errorf("the first start found %v, want only the Flutter app's settings", got)
	}

	read := runUntil(ctx, t, exe, []string{"GLUTTER_PREFS_PHASE=read"}, `prefs done err=\w+`)
	if !strings.Contains(read, "prefs done err=none") {
		t.Fatalf("the read phase failed:\n%s", read)
	}
	want := map[string]string{"fflag": "bool:true", "fcount": "int64:7", "fratio": "float64:0.5", "flist": "[]string:[x y]",
		"flag": "bool:true", "count": "int64:-42", "ratio": "float64:1", "name": `string:Ünïcode "quoted"`, "list": "[]string:[a b c]"}
	got = macPrefsFound(read)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("after the restart %s = %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["fname"]; ok || len(got) != len(want) {
		t.Errorf("after the restart the settings are %v", got)
	}
	// The domain keeps shared_preferences_foundation's types, so that a Flutter build of the app reads it.
	for key, typ := range map[string]string{"flutter.ratio": "float", "flutter.count": "integer", "flutter.flag": "boolean",
		"flutter.list": "array", "flutter.name": "string"} {
		out, err := exec.Command("defaults", "read-type", id, key).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "Type is "+typ) {
			t.Errorf("defaults read-type %s: %s (%v), want %s", key, strings.TrimSpace(string(out)), err, typ)
		}
	}
	if t.Failed() {
		t.Logf("the output:\n%s\n%s", written, read)
	}
}
