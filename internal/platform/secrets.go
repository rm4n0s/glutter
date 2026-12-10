package platform

import (
	"context"

	"github.com/rm4n0s/errors"
)

// Secrets is the secret store of a platform (step 81.1): the Secret Service on the Linux desktop, Credential Manager on Windows, the
// Android Keystore. An item is a secret with attributes (string pairs), and is found by them: an item matches when its attributes
// include every pair asked for. Package securestorage chooses the attributes. No method puts a secret in an error or a log. The
// methods may be called from any goroutine, and they may block (the desktop may ask the user to unlock the store).
//
// Flutter: no counterpart (flutter_secure_storage_platform_interface FlutterSecureStoragePlatform)
type Secrets interface {
	// Platform names the platform in the metadata of the errors: "linux", "windows", "android", "macos", "ios" or "web".
	Platform() string
	// Search returns the attributes of every item whose attributes include all of attrs.
	Search(ctx context.Context, attrs map[string]string) ([]map[string]string, error)
	// Get returns the secret of the item whose attributes include all of attrs (the first one, if several do); found is false when
	// there is none.
	Get(ctx context.Context, attrs map[string]string) (secret []byte, found bool, err error)
	// Put keeps the secret in an item with exactly these attributes and the label (the name a person sees in the system's tool),
	// replacing the item that has them.
	Put(ctx context.Context, attrs map[string]string, label string, secret []byte) error
	// Delete removes every item whose attributes include all of attrs; none is no error.
	Delete(ctx context.Context, attrs map[string]string) error
}

// SecretsHost is implemented by the host of the dispatcher (the engine) and found through ui.PlatformDispatcher.HostAs: it gives the
// secret store of the app that runs.
//
// Flutter: no counterpart
type SecretsHost interface {
	// Secrets returns the secret store of the app.
	Secrets() Secrets
}

// UnavailableSecrets is the Secrets of a platform that has no secret store: every call fails with SecureStorageUnavailable. The web
// has none (a page cannot keep a secret from its own scripts), and a platform whose store is not written yet has none either.
//
// Flutter: no counterpart
type UnavailableSecrets struct {
	// Name names the platform, as Secrets.Platform does.
	Name string
}

// Platform implements Secrets.
func (u UnavailableSecrets) Platform() string { return u.Name }

// Search implements Secrets: it fails with SecureStorageUnavailable.
func (u UnavailableSecrets) Search(context.Context, map[string]string) ([]map[string]string, error) {
	return nil, errors.New(TagSecureStorageUnavailable, "the platform has no secret store", "platform", u.Name)
}

// Get implements Secrets: it fails with SecureStorageUnavailable.
func (u UnavailableSecrets) Get(context.Context, map[string]string) ([]byte, bool, error) {
	return nil, false, errors.New(TagSecureStorageUnavailable, "the platform has no secret store", "platform", u.Name)
}

// Put implements Secrets: it fails with SecureStorageUnavailable.
func (u UnavailableSecrets) Put(context.Context, map[string]string, string, []byte) error {
	return errors.New(TagSecureStorageUnavailable, "the platform has no secret store", "platform", u.Name)
}

// Delete implements Secrets: it fails with SecureStorageUnavailable.
func (u UnavailableSecrets) Delete(context.Context, map[string]string) error {
	return errors.New(TagSecureStorageUnavailable, "the platform has no secret store", "platform", u.Name)
}

// The tags of the errors a Secrets store returns.
const (
	// TagSecureStorageUnavailable is the tag of the error of a platform or a session that has no secret store (the metadata
	// "platform", and "install" with what to install where that helps): the web, a Linux session without a Secret Service.
	//
	// Flutter: no counterpart
	TagSecureStorageUnavailable = "SecureStorageUnavailable"
	// TagSecureStorageLocked is the tag of the error of a store that stays locked: the user closed the prompt that unlocks it.
	//
	// Flutter: no counterpart
	TagSecureStorageLocked = "SecureStorageLocked"
	// TagSecureStorageFailed is the tag of the error of any other failure of the store (the metadata "reason").
	//
	// Flutter: no counterpart
	TagSecureStorageFailed = "SecureStorageFailed"
)
