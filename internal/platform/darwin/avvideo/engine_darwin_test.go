//go:build darwin

package avvideo

import (
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/darwin/objcx"
)

// TestEngineOfAURLThatIsNotOne opens a URL that NSURL refuses: the engine is not made.
func TestEngineOfAURLThatIsNotOne(t *testing.T) {
	if err := objcx.Init(); err != nil {
		t.Fatal(err)
	}
	var err error
	objcx.WithPool(func() {
		_, err = avSystem{name: "macos"}.open(platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: "http://[::1"})
	})
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
	}
	if !appErr.HasRoute("avSystem.open.VideoOpenFailed") {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
	if _, err := loadAV("macos"); err != nil {
		t.Errorf("AVFoundation did not load: %v", err)
	}
}
