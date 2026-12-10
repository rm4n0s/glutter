//go:build darwin && !ios

package keychain

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// TestRealKeychain keeps a value and a credential in the login keychain of this Mac through Keychain Services, under an app ID made
// for the run, reads them back, finds them with the security tool (their attributes only, which needs no prompt; the label is attribute 0x00000007), updates and
// deletes them. Whatever it made is deleted at its end.
func TestRealKeychain(t *testing.T) {
	ctx := context.Background()
	app := fmt.Sprintf("dev.glutter.test.keychain.%d.%d", os.Getpid(), time.Now().UnixNano())
	s := New("macos")
	t.Cleanup(func() {
		if err := s.Delete(ctx, map[string]string{attrApplication: app}); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	if err := s.Put(ctx, value(app, "token"), app+": token", []byte("t0k3n κ")); err != nil {
		if e, ok := errors.FromError(err); ok && (e.Tag == platform.TagSecureStorageLocked || e.Tag == platform.TagSecureStorageUnavailable) {
			t.Skipf("the login keychain cannot be used in this session: %v", err)
		}
		t.Fatalf("Put the value: %v", err)
	}
	svc := app + ".mail"
	if err := s.Put(ctx, credential(app, svc, "ada"), svc+" (ada)", []byte("pa55 word")); err != nil {
		t.Fatalf("Put the credential: %v", err)
	}
	got, found, err := s.Get(ctx, value(app, "token"))
	if err != nil || !found || string(got) != "t0k3n κ" {
		t.Errorf("Get the value = %q, %v, %v", got, found, err)
	}
	all, err := s.Search(ctx, map[string]string{attrApplication: app})
	if err != nil || len(all) != 2 {
		t.Errorf("Search by the app = %v, %v", all, err)
	}
	// The security tool sees a generic password with the service, the account and the label.
	out, err := exec.Command("security", "find-generic-password", "-s", svc, "-a", "ada").CombinedOutput()
	if err != nil || !strings.Contains(string(out), `0x00000007 <blob>="`+svc+` (ada)"`) || !strings.Contains(string(out), `class: "genp"`) {
		t.Errorf("security find-generic-password: %v\n%s", err, out)
	}
	if err := s.Put(ctx, credential(app, svc, "ada"), svc+" (ada)", []byte("new pass")); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got, _, err := s.Get(ctx, credential(app, svc, "ada")); err != nil || string(got) != "new pass" {
		t.Errorf("after the update: %q, %v", got, err)
	}
	if err := s.Delete(ctx, credential(app, svc, "ada")); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.Get(ctx, credential(app, svc, "ada")); found || err != nil {
		t.Errorf("after the delete: found %v, %v", found, err)
	}
	if err := exec.Command("security", "find-generic-password", "-s", svc, "-a", "ada").Run(); err == nil {
		t.Errorf("the security tool still finds the deleted credential")
	}
}
