//go:build darwin && !ios && glutter_display

package examples

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The secrets of an app on macOS (step 86.1): examples/dev/android-secrets, the app of the emulator's test, built as a signed bundle
// (ad hoc, so its items go into the login keychain) under a bundle ID of the test. Run it with `go test -tags glutter_display -run
// SecureStorage -v ./examples`.

var (
	macSecretValueLine = regexp.MustCompile(`secrets value key=(\S+) value=(.*)`)
	macSecretCredLine  = regexp.MustCompile(`secrets credential service=(\S+) username=(\S+) password=(.*)`)
)

// macSecretsFound is what the app logged: its values by key, and its credentials as "service/username" to password.
func macSecretsFound(log string) map[string]string {
	unquote := func(v string) string {
		v = strings.TrimSpace(v)
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
		return v
	}
	out := map[string]string{}
	for _, m := range macSecretValueLine.FindAllStringSubmatch(log, -1) {
		out["value "+m[1]] = unquote(m[2])
	}
	for _, m := range macSecretCredLine.FindAllStringSubmatch(log, -1) {
		out["credential "+m[1]+"/"+m[2]] = unquote(m[3])
	}
	return out
}

// keychainItem is what the security tool says of the generic password with the service and the account (its attributes, never its
// secret, so no prompt is shown), and whether there is one.
func keychainItem(service, account string) (string, bool) {
	out, err := exec.Command("security", "find-generic-password", "-s", service, "-a", account).CombinedOutput()
	return string(out), err == nil
}

// TestMacOSSecureStorageKeepsAcrossARestart: the app writes a value and two credentials, which the security tool finds in the login
// keychain as generic passwords with their labels; it is stopped, starts again and reads them, updates one and deletes the others, and
// a third start reads what is left. A last start deletes what the app kept.
func TestMacOSSecureStorageKeepsAcrossARestart(t *testing.T) {
	const id = "dev.glutter.test.securestorage"
	const app = "dev.glutter.androidsecrets" // the app's ID (RunAppOpts.AppID), which names its items
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	t.Cleanup(cancel) // after the last clear below, which needs the context
	exe := buildBundle(ctx, t, "./examples/dev/android-secrets", "androidsecrets", id)
	run := func(phase, want string) string {
		t.Helper()
		log := runUntil(ctx, t, exe, []string{"GLUTTER_SECRETS_PHASE=" + phase}, want+` err=\w+`)
		if !strings.Contains(log, want+" err=none") {
			t.Fatalf("the %s phase failed:\n%s", phase, log)
		}
		return log
	}
	// What an earlier run left, then what this one keeps, is deleted by the app itself: the items' access list names the app
	// that made them.
	run("clear", "secrets cleared")
	t.Cleanup(func() { run("clear", "secrets cleared") })

	run("write", "secrets written")
	for _, c := range []struct{ service, account, label string }{
		{app, "token", app + ": token"}, {"mail", "ada", "mail (ada)"}, {"mail", "bob", "mail (bob)"},
	} {
		out, ok := keychainItem(c.service, c.account)
		if !ok || !strings.Contains(out, `class: "genp"`) || !strings.Contains(out, `0x00000007 <blob>="`+c.label+`"`) {
			t.Errorf("the keychain has no generic password %s/%s labeled %q:\n%s", c.service, c.account, c.label, out)
		}
		if strings.Contains(out, "t0k3n") || strings.Contains(out, "pa55") {
			t.Errorf("the attributes of %s/%s show the secret:\n%s", c.service, c.account, out)
		}
	}

	found := macSecretsFound(run("update", "secrets updated"))
	want := map[string]string{"value token": "t0k3n κ", "credential mail/ada": "pa55 word", "credential mail/bob": "b0b"}
	for k, v := range want {
		if found[k] != v {
			t.Errorf("after the restart %s = %q, want %q", k, found[k], v)
		}
	}
	if len(found) != len(want) {
		t.Errorf("after the restart the app found %v", found)
	}
	found = macSecretsFound(run("read", "secrets done"))
	if len(found) != 1 || found["credential mail/ada"] != "new pass" {
		t.Errorf("after the update the app found %v, want only mail/ada with the new password", found)
	}
	if _, ok := keychainItem("mail", "bob"); ok {
		t.Errorf("the keychain still has mail/bob")
	}
	run("clear", "secrets cleared")
	if _, ok := keychainItem("mail", "ada"); ok {
		t.Errorf("the keychain still has mail/ada after the app deleted it")
	}
}
