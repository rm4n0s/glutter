//go:build glutter_secrets && linux && !android

package secretservice

// These tests run the real gnome-keyring-daemon on a private session bus (dbus-daemon), with a temporary home whose login keyring
// the test makes and unlocks, so that neither the user's keyring nor the user's session bus is touched. They need the build tag
// glutter_secrets and skip when GNOME Keyring is not installed:
//
//	go test -tags glutter_secrets -run SecureStorage -v ./internal/platform/linux/secretservice

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	godbus "github.com/godbus/dbus/v5"
)

// startRealKeyring starts gnome-keyring-daemon with its secrets component on a private bus, with the login keyring made and
// unlocked with a password from its stdin (--unlock; with --start the daemon makes no login keyring), and returns the bus's address. The daemon and everything it started are stopped when
// the test ends.
func startRealKeyring(t *testing.T) string {
	t.Helper()
	daemon, err := exec.LookPath("gnome-keyring-daemon")
	if err != nil {
		t.Skip("gnome-keyring-daemon is not installed (sudo dnf install gnome-keyring)")
	}
	addr := startPrivateBus(t)
	dir := t.TempDir()
	cmd := exec.Command(daemon, "--foreground", "--components=secrets", "--unlock",
		"--control-directory="+filepath.Join(dir, "keyring"))
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"),
		"XDG_CACHE_HOME=" + filepath.Join(dir, "cache"),
		"XDG_DATA_HOME=" + filepath.Join(dir, "data"),
		"XDG_RUNTIME_DIR=" + dir,
		"DBUS_SESSION_BUS_ADDRESS=" + addr,
		"GSETTINGS_BACKEND=memory",
	}
	cmd.Stdin = strings.NewReader("glutter-test-password\n")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so that its children are stopped with it
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting gnome-keyring-daemon: %v", err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) // the group may have ended already
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait() // killed: Wait reports the signal
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // it did not stop on SIGTERM
			<-done
		}
	})
	probe, err := godbus.Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = probe.Close() }() // a probe
	if err := probe.Auth(nil); err != nil {
		t.Fatal(err)
	}
	if err := probe.Hello(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var owned bool
		err := probe.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, busName).Store(&owned)
		if err == nil && owned {
			return addr
		}
		if time.Now().After(deadline) {
			t.Fatalf("gnome-keyring-daemon did not take %s: %v", busName, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestSecureStorageRealGnomeKeyring writes, reads, searches and deletes items in the real GNOME Keyring, and reads a value back
// over hundreds of sessions: a key made differently by the two sides (the padding of the shared secret) fails one session in 256.
func TestSecureStorageRealGnomeKeyring(t *testing.T) {
	addr := startRealKeyring(t)
	s := storeOn(addr)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	a := map[string]string{"application": "glutter.test", "key": "token"}
	cred := map[string]string{"application": "glutter.test", "service": "example.com", "username": "ada"}
	if err := s.Put(ctx, a, "glutter.test: token", []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, a, "glutter.test: token", []byte("second, κωδικός")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, cred, "example.com (ada)", []byte("pa55")); err != nil {
		t.Fatal(err)
	}
	found, err := s.Search(ctx, map[string]string{"application": "glutter.test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Errorf("Search found %v (a replaced item must not stay)", found)
	}
	for i := range 300 {
		got, ok, err := s.Get(ctx, a)
		if err != nil || !ok || string(got) != "second, κωδικός" {
			t.Fatalf("session %d: Get = %q, %v, %v", i, got, ok, err)
		}
	}
	if err := s.Delete(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Get(ctx, a); err != nil || ok {
		t.Errorf("after Delete: found %v, %v", ok, err)
	}
	got, ok, err := s.Get(ctx, cred)
	if err != nil || !ok || string(got) != "pa55" {
		t.Errorf("the credential: %q, %v, %v", got, ok, err)
	}
	fmt.Fprintln(os.Stderr, "GNOME Keyring kept and gave back every secret")
}
