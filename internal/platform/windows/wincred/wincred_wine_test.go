//go:build windows && glutter_wine

package wincred

import (
	"bytes"
	"context"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/windows/win32"
)

// TestWineSecureStorageCredentialManager runs every call of the store against Wine's Credential Manager in the test prefix
// (.wine-test/prefix): values and credentials, a search by service, the limit of 2,560 bytes, and a delete; what the test writes is
// deleted.
func TestWineSecureStorageCredentialManager(t *testing.T) {
	const app = "io.example.glutter-secrets-test"
	ctx := context.Background()
	s := New()
	t.Cleanup(func() {
		_ = s.Delete(ctx, map[string]string{"application": app}) // best effort: what the test wrote
	})
	full := bytes.Repeat([]byte("x"), MaxSecretBytes)
	for _, item := range []struct {
		attrs  map[string]string
		secret []byte
	}{
		{keyAttrs(app, "token"), []byte("first")},
		{keyAttrs(app, "token"), []byte("second, κωδικός")},
		{keyAttrs(app, "a/b"), full},
		{credAttrs(app, "mail", "ada"), []byte("pw")},
		{credAttrs(app, "mail", "bob"), []byte("")},
	} {
		if err := s.Put(ctx, item.attrs, "label", item.secret); err != nil {
			t.Fatalf("Put(%v): %v", item.attrs, err)
		}
	}
	if got, ok, err := s.Get(ctx, keyAttrs(app, "token")); string(got) != "second, κωδικός" || !ok || err != nil {
		t.Errorf("Get(token) = %q, %v, %v", got, ok, err)
	}
	if got, ok, err := s.Get(ctx, keyAttrs(app, "a/b")); !bytes.Equal(got, full) || !ok || err != nil {
		t.Errorf("Get(a/b) = %d bytes, %v, %v", len(got), ok, err)
	}
	if got, ok, err := s.Get(ctx, credAttrs(app, "mail", "bob")); len(got) != 0 || !ok || err != nil {
		t.Errorf("Get(bob) = %q, %v, %v (an empty password is one)", got, ok, err)
	}
	if _, user, code, err := win32.CredRead(app + "/mail/ada"); user != "ada" || code != 0 || err != nil {
		t.Errorf("the credential's UserName is %q (code %d, %v)", user, code, err)
	}
	found, err := s.Search(ctx, map[string]string{"application": app})
	if err != nil || len(found) != 4 {
		t.Errorf("Search(app) = %v, %v", found, err)
	}
	found, err = s.Search(ctx, map[string]string{"application": app, "service": "mail"})
	if err != nil || len(found) != 2 {
		t.Errorf("Search(mail) = %v, %v", found, err)
	}

	err = s.Put(ctx, keyAttrs(app, "long"), "label", append(full, 'x'))
	if appErr, ok := errors.FromError(err); !ok || !appErr.HasRoute("Store.Put.SecureStorageFailed") {
		t.Errorf("a value over the limit: %v", err)
	}

	if err := s.Delete(ctx, map[string]string{"application": app, "service": "mail"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, keyAttrs(app, "token")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Get(ctx, keyAttrs(app, "token")); ok || err != nil {
		t.Errorf("after Delete: %v, %v", ok, err)
	}
	found, err = s.Search(ctx, map[string]string{"application": app})
	if err != nil || len(found) != 1 || found[0]["key"] != "a/b" {
		t.Errorf("left %v, %v", found, err)
	}
	var _ platform.Secrets = s
}
