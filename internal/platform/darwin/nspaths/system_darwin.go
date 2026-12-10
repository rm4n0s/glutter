//go:build darwin

package nspaths

import (
	"os"

	"github.com/ebitengine/purego/objc"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/darwin/objcx"
)

// nsUserDomainMask is NSUserDomainMask.
const nsUserDomainMask = 1

// New returns the folders of the app with the application ID on this Mac (macOS true) or iPhone.
//
// path_provider: path_provider_foundation/lib/src/path_provider_foundation_real.dart PathProviderFoundation
func New(appID string, macOS bool) *Paths { return NewWithSystem(appID, macOS, realSystem{}) }

// realSystem is System over Foundation. NSFileManager's defaultManager and NSBundle's mainBundle may be used from any thread.
type realSystem struct{}

func (realSystem) UserDirectory(d Directory) string {
	var path string
	objcx.WithPool(func() {
		fm := objc.ID(objcx.MustClass("NSFileManager")).Send(objcx.Sel("defaultManager"))
		urls := fm.Send(objcx.Sel("URLsForDirectory:inDomains:"), uint64(d), uint64(nsUserDomainMask))
		if urls == 0 || objcx.ArrayCount(urls) == 0 {
			return
		}
		path = objcx.URLPath(objcx.ArrayAt(urls, 0))
	})
	return path
}

func (realSystem) BundleID() string {
	var id string
	objcx.WithPool(func() {
		bundle := objc.ID(objcx.MustClass("NSBundle")).Send(objcx.Sel("mainBundle"))
		if bundle != 0 {
			id = objcx.String(bundle.Send(objcx.Sel("bundleIdentifier")))
		}
	})
	return id
}

func (realSystem) MkdirAll(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return errors.NewErr(platform.TagPathCreateFailed, err).SetMetadata("path", path)
	}
	return nil
}
