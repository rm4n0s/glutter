//go:build glutter_android

package androidtest

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The settings of an app on Android (step 80.2): examples/dev/android-prefs reads and writes them with package prefs, in the
// SharedPreferences FlutterSharedPreferences, and logs what it found.

// flutterPrefsXML is the file of the SharedPreferences of a Flutter app that shared_preferences_android wrote (made by hand from its
// source): a boolean, a long, an int of an older version, a double, a list as JSON and a BigInteger, each behind its prefix, and a
// string.
const flutterPrefsXML = `<?xml version='1.0' encoding='utf-8' standalone='yes' ?>
<map>
    <boolean name="flutter.fflag" value="true" />
    <long name="flutter.fcount" value="7" />
    <int name="flutter.fint" value="5" />
    <string name="flutter.fratio">VGhpcyBpcyB0aGUgcHJlZml4IGZvciBEb3VibGUu0.5</string>
    <string name="flutter.flist">VGhpcyBpcyB0aGUgcHJlZml4IGZvciBhIGxpc3Qu![&quot;x&quot;,&quot;y&quot;]</string>
    <string name="flutter.fbig">VGhpcyBpcyB0aGUgcHJlZml4IGZvciBCaWdJbnRlZ2Vyzz</string>
    <string name="flutter.fname">Grace</string>
    <string name="other">not a setting of the app</string>
</map>
`

var prefsLine = regexp.MustCompile(`prefs found key=(\S+) value=(.*)`)

// prefsFound is the settings that the app logged, by key, as "<Go type>:<value>".
func prefsFound(log string) map[string]string {
	out := map[string]string{}
	for _, m := range prefsLine.FindAllStringSubmatch(log, -1) {
		v := strings.TrimSpace(m[2])
		if u, err := strconv.Unquote(v); err == nil { // slog quotes a value with spaces or quotes
			v = u
		}
		out[m[1]] = v
	}
	return out
}

// TestAndroidPrefsKeepAcrossARestart: on Android 8 and 16 the app reads the settings that a Flutter app wrote, writes its own, is
// stopped, starts again and reads them all.
func TestAndroidPrefsKeepAcrossARestart(t *testing.T) {
	forEachDevice(t, func(t *testing.T, e *Emulator, ctx context.Context) {
		appID := installApp(ctx, t, e, "./examples/dev/android-prefs")
		t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
		_, _ = e.ADB.Output(ctx, "shell", "pm", "clear", appID)
		// The Flutter app's file goes into the app's data as the app's own (run-as), through a file of the shell.
		local := filepath.Join(t.TempDir(), "FlutterSharedPreferences.xml")
		if err := os.WriteFile(local, []byte(flutterPrefsXML), 0o644); err != nil {
			t.Fatal(err)
		}
		const remote = "/data/local/tmp/glutter-FlutterSharedPreferences.xml"
		if out, err := e.ADB.Output(ctx, "push", local, remote); err != nil {
			t.Fatalf("adb push: %v\n%s", err, out)
		}
		t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "rm", "-f", remote) })
		shell(ctx, t, e, "run-as "+appID+" mkdir -p shared_prefs && cat "+remote+" | run-as "+appID+
			" sh -c 'cat > shared_prefs/FlutterSharedPreferences.xml'")

		launch := func(phase, want string) string {
			t.Helper()
			if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": "soft", "GLUTTER_PREFS_PHASE": phase}); err != nil {
				t.Fatal(Describe(err))
			}
			log, err := e.WaitLog(ctx, appID, want, time.Minute)
			if err != nil {
				t.Fatal(Describe(err))
			}
			if !regexp.MustCompile(want + ` err=none`).MatchString(log) {
				t.Fatalf("the %s phase failed:\n%s", phase, grep(log, "prefs "))
			}
			return log
		}
		written := prefsFound(launch("write", "prefs written"))
		wantFlutter := map[string]string{"fflag": "bool:true", "fcount": "int64:7", "fint": "int64:5", "fratio": "float64:0.5",
			"flist": "[]string:[x y]", "fbig": "int64:1295", "fname": "string:Grace"}
		for k, v := range wantFlutter {
			if written[k] != v {
				t.Errorf("the Flutter app's %s read as %q, want %q", k, written[k], v)
			}
		}
		if len(written) != len(wantFlutter) {
			t.Errorf("the first start found %v, want only the Flutter app's settings", written)
		}

		if _, err := e.ADB.Output(ctx, "shell", "am", "force-stop", appID); err != nil {
			t.Fatal(err)
		}
		read := prefsFound(launch("read", "prefs done"))
		want := map[string]string{"fflag": "bool:true", "fcount": "int64:7", "fint": "int64:5", "fratio": "float64:0.5",
			"flist": "[]string:[x y]", "fbig": "int64:1295", "flag": "bool:true", "count": "int64:-42", "ratio": "float64:1",
			"name": `string:Ünïcode "quoted"`, "list": "[]string:[a b c]"}
		for k, v := range want {
			if read[k] != v {
				t.Errorf("after the restart %s = %q, want %q", k, read[k], v)
			}
		}
		if _, ok := read["fname"]; ok || len(read) != len(want) {
			t.Errorf("after the restart the settings are %v", read)
		}
		// The file keeps shared_preferences_android's encodings, so that a Flutter build of the app reads it.
		xml := shell(ctx, t, e, "run-as", appID, "cat", "shared_prefs/FlutterSharedPreferences.xml")
		for _, s := range []string{`<string name="flutter.ratio">VGhpcyBpcyB0aGUgcHJlZml4IGZvciBEb3VibGUu1.0</string>`,
			`<long name="flutter.count" value="-42" />`, `<boolean name="flutter.flag" value="true" />`,
			`VGhpcyBpcyB0aGUgcHJlZml4IGZvciBhIGxpc3Qu![&quot;a&quot;,&quot;b c&quot;]`} {
			if !regexp.MustCompile(regexp.QuoteMeta(s)).MatchString(xml) {
				t.Errorf("the file has no %s:\n%s", s, xml)
			}
		}
	})
}
