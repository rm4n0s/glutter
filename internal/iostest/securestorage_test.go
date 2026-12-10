//go:build glutter_ios

package iostest_test

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/iostest"
)

// The secrets of an app on iOS (step 86.1): examples/dev/android-secrets, built for the Simulator under a bundle ID of the test, keeps
// them in the Simulator's keychain.

var (
	iosSecretValueLine = regexp.MustCompile(`secrets value key=(\S+) value=(.*)`)
	iosSecretCredLine  = regexp.MustCompile(`secrets credential service=(\S+) username=(\S+) password=(.*)`)
)

// iosSecretsFound is what the app logged: its values by key, and its credentials as "service/username" to password.
func iosSecretsFound(log string) map[string]string {
	unquote := func(v string) string {
		v = strings.TrimSpace(v)
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
		return v
	}
	out := map[string]string{}
	for _, m := range iosSecretValueLine.FindAllStringSubmatch(log, -1) {
		out["value "+m[1]] = unquote(m[2])
	}
	for _, m := range iosSecretCredLine.FindAllStringSubmatch(log, -1) {
		out["credential "+m[1]+"/"+m[2]] = unquote(m[3])
	}
	return out
}

// TestIOSSecureStorageKeepsAcrossARestart: the app writes a value and two credentials, is stopped, starts again and reads them,
// updates one and deletes the others, and a third start reads what is left. A last start deletes what the app kept (the keychain
// of an app outlives its uninstall).
func TestIOSSecureStorageKeepsAcrossARestart(t *testing.T) {
	const id = "dev.glutter.test.securestorage"
	h := iostest.New(t)
	dev := freshApp(t, h, "./examples/dev/android-secrets", id)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	run := func(phase, want string) string {
		t.Helper()
		app, err := h.Launch(ctx, dev.UDID, id, "GLUTTER_SECRETS_PHASE="+phase)
		if err != nil {
			t.Fatalf("launch: %v", err)
		}
		if _, err := app.WaitFor(want+" err=", 3*time.Minute); err != nil {
			t.Fatalf("the %s phase did not finish: %v", phase, err)
		}
		app.Stop()
		log := strings.Join(app.Output(), "\n")
		if !strings.Contains(log, want+" err=none") {
			t.Fatalf("the %s phase failed:\n%s", phase, log)
		}
		return log
	}
	run("clear", "secrets cleared")
	run("write", "secrets written")
	found := iosSecretsFound(run("update", "secrets updated"))
	want := map[string]string{"value token": "t0k3n κ", "credential mail/ada": "pa55 word", "credential mail/bob": "b0b"}
	for k, v := range want {
		if found[k] != v {
			t.Errorf("after the restart %s = %q, want %q", k, found[k], v)
		}
	}
	if len(found) != len(want) {
		t.Errorf("after the restart the app found %v", found)
	}
	found = iosSecretsFound(run("read", "secrets done"))
	if len(found) != 1 || found["credential mail/ada"] != "new pass" {
		t.Errorf("after the update the app found %v, want only mail/ada with the new password", found)
	}
	run("clear", "secrets cleared")
	if found := iosSecretsFound(run("read", "secrets done")); len(found) != 0 {
		t.Errorf("after the clear the app found %v", found)
	}
}
