//go:build js && wasm

package securestorage

import (
	"context"
	"testing"

	"github.com/rm4n0s/errors"
)

// TestSecureStorageOnTheWebIsUnavailable: under Node, as in a page, every call of the platform's store (ForApp) fails with
// SecureStorageUnavailable and the platform "web".
func TestSecureStorageOnTheWebIsUnavailable(t *testing.T) {
	s := ForApp("dev.glutter.test")
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			err := c.call(context.Background(), s)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T %v", err, err)
			}
			if appErr.Tag != TagSecureStorageUnavailable || appErr.Metadata["platform"] != "web" || !appErr.HasRoute(c.route+"UnavailableSecrets.") {
				t.Errorf("tag %s, metadata %v, route %s", appErr.Tag, appErr.Metadata, appErr.Route())
			}
		})
	}
}
