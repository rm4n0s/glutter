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

// The secrets of an app on Android (step 81.2): examples/dev/android-secrets keeps them with package securestorage, encrypted with a
// key of the Android Keystore in the SharedPreferences glutter_secure_storage, and logs what it finds.

var (
	secretValueLine = regexp.MustCompile(`secrets value key=(\S+) value=(.*)`)
	secretCredLine  = regexp.MustCompile(`secrets credential service=(\S+) username=(\S+) password=(.*)`)
)

// unquote reads a value of the log, which slog quotes when it has spaces or quotes.
func unquote(v string) string {
	v = strings.TrimSpace(v)
	if u, err := strconv.Unquote(v); err == nil {
		return u
	}
	return v
}

// secretsFound is what the app logged: its values by key, and its credentials as "service/username" to password.
func secretsFound(log string) map[string]string {
	out := map[string]string{}
	for _, m := range secretValueLine.FindAllStringSubmatch(log, -1) {
		out["value "+m[1]] = unquote(m[2])
	}
	for _, m := range secretCredLine.FindAllStringSubmatch(log, -1) {
		out["credential "+m[1]+"/"+m[2]] = unquote(m[3])
	}
	return out
}

// brokenEntry is an entry of the store that no key decrypts, as one copied from another phone would be: the app reports it as
// missing and removes it.
const brokenEntry = `    <string name="{&quot;application&quot;:&quot;dev.glutter.androidsecrets&quot;,&quot;key&quot;:&quot;broken&quot;}">` +
	`AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA</string>
`

// TestAndroidSecureStorageKeepsAcrossARestart: on Android 8 and 16 the app writes a value and two credentials, is stopped, starts
// again and reads them (an entry that cannot be decrypted is dropped), updates one, deletes the others, and a third start reads what
// is left. The file keeps no value in the clear.
func TestAndroidSecureStorageKeepsAcrossARestart(t *testing.T) {
	forEachDevice(t, func(t *testing.T, e *Emulator, ctx context.Context) {
		appID := installApp(ctx, t, e, "./examples/dev/android-secrets")
		t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
		_, _ = e.ADB.Output(ctx, "shell", "pm", "clear", appID)

		launch := func(phase, want string) string {
			t.Helper()
			if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": "soft", "GLUTTER_SECRETS_PHASE": phase}); err != nil {
				t.Fatal(Describe(err))
			}
			log, err := e.WaitLog(ctx, appID, want, time.Minute)
			if err != nil {
				t.Fatal(Describe(err))
			}
			if !regexp.MustCompile(want + ` err=none`).MatchString(log) {
				t.Fatalf("the %s phase failed:\n%s", phase, grep(log, "secrets "))
			}
			return log
		}
		stop := func() {
			t.Helper()
			if _, err := e.ADB.Output(ctx, "shell", "am", "force-stop", appID); err != nil {
				t.Fatal(err)
			}
		}
		const file = "shared_prefs/glutter_secure_storage.xml"

		launch("write", "secrets written")
		stop()
		xml := shell(ctx, t, e, "run-as", appID, "cat", file)
		for _, plain := range []string{"t0k3n", "pa55", "b0b"} {
			if strings.Contains(xml, plain) {
				t.Errorf("the file has %q in the clear:\n%s", plain, xml)
			}
		}
		if !strings.Contains(xml, "&quot;username&quot;:&quot;ada&quot;") {
			t.Errorf("the file has no entry of ada:\n%s", xml)
		}
		// An entry that cannot be decrypted goes into the file, as the app's own, through a file of the shell.
		local := filepath.Join(t.TempDir(), "glutter_secure_storage.xml")
		if err := os.WriteFile(local, []byte(strings.Replace(xml, "</map>", brokenEntry+"</map>", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		const remote = "/data/local/tmp/glutter-secure-storage.xml"
		if out, err := e.ADB.Output(ctx, "push", local, remote); err != nil {
			t.Fatalf("adb push: %v\n%s", err, out)
		}
		t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "rm", "-f", remote) })
		shell(ctx, t, e, "cat "+remote+" | run-as "+appID+" sh -c 'cat > "+file+"'")

		found := secretsFound(launch("update", "secrets updated"))
		want := map[string]string{"value token": "t0k3n κ", "credential mail/ada": "pa55 word", "credential mail/bob": "b0b"}
		for k, v := range want {
			if found[k] != v {
				t.Errorf("after the restart %s = %q, want %q", k, found[k], v)
			}
		}
		if len(found) != len(want) {
			t.Errorf("after the restart the app found %v (the broken entry must be missing)", found)
		}
		stop()
		if xml := shell(ctx, t, e, "run-as", appID, "cat", file); strings.Contains(xml, "broken") {
			t.Errorf("the entry that could not be decrypted was not removed:\n%s", xml)
		}

		found = secretsFound(launch("read", "secrets done"))
		if want := map[string]string{"credential mail/ada": "new pass"}; len(found) != 1 || found["credential mail/ada"] != "new pass" {
			t.Errorf("after the update the app found %v, want %v", found, want)
		}
	})
}
