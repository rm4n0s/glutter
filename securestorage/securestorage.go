// Package securestorage keeps secrets, such as a token or the password of an account, in the secret store of the system (step 81.1).
// Its API is that of Flutter's flutter_secure_storage plugin (strings by key), with a small layer of credentials (a service, a
// username and a password) for the accounts of an app:
//
//   - Linux: the Secret Service of the desktop (GNOME Keyring, KWallet, KeePassXC), over the session bus with an encrypted session;
//     its items show in the desktop's tool (Seahorse, KWallet's manager). A session without one fails with SecureStorageUnavailable,
//     and the store may ask the user to unlock it.
//   - Windows: generic credentials of Credential Manager, named <app ID>/<key> or <app ID>/<service>/<username>; a value has at most
//     2,560 bytes.
//   - Android: values encrypted with an AES-256-GCM key of the Android Keystore, in the app's SharedPreferences glutter_secure_storage,
//     which is left out of backups; an entry that cannot be decrypted (the key was lost) is missing.
//   - Under gluttertest: a store in memory (Tester.SecureStorage).
//
// No secret ever falls back to a plain file: where the system has no store (the web, a Linux session without a Secret Service)
// every call fails with SecureStorageUnavailable. The items of one app are kept apart from another's by its application ID
// (RunAppOpts.AppID, else the program's name). No value is ever put in an error or a log.
//
//	s := securestorage.Of(bc)
//	err := s.Write(ctx, "token", token)
//	token, ok, err := s.Read(ctx, "token")
//	err = s.SaveCredential(ctx, securestorage.Credential{Service: "example.com", Username: "ada", Password: pw})
//
// Every method takes a ctx and may block (the desktop may show a prompt that unlocks the store, and waits for it until ctx ends):
// call it from a goroutine that is not the UI one, such as the work of State.GoErr.
package securestorage

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/widgets"
)

// The tags of the errors of the secret store.
const (
	// TagSecureStorageUnavailable is the tag of the error of a system or a session that has no secret store (the metadata
	// "platform", and "install" with what to install where that helps): the web, a Linux session without a Secret Service. Its
	// message says what to install.
	//
	// flutter_secure_storage: no counterpart
	TagSecureStorageUnavailable = platform.TagSecureStorageUnavailable
	// TagSecureStorageLocked is the tag of the error of a store that stays locked: the user closed the prompt that unlocks it, or
	// ctx ended before the user answered it (the context's error is then the cause).
	//
	// flutter_secure_storage: no counterpart
	TagSecureStorageLocked = platform.TagSecureStorageLocked
	// TagSecureStorageFailed is the tag of the error of any other failure of the store (the metadata "reason").
	//
	// flutter_secure_storage: no counterpart
	TagSecureStorageFailed = platform.TagSecureStorageFailed
)

// The attributes of the items in the store.
const (
	attrApplication = "application"
	attrKey         = "key"
	attrService     = "service"
	attrUsername    = "username"
)

// SecureStorage keeps the secrets of one app. Get it with Of or ForApp. Its methods are safe for concurrent use.
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage
type SecureStorage struct {
	store platform.Secrets
	app   string
}

type storeKey struct{}

// Of returns the secret store of the app of the context. Under gluttertest it is in memory (Tester.SecureStorage).
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage.FlutterSecureStorage
func Of(bc widgets.BuildContext) *SecureStorage {
	b := widgets.WidgetsBindingOf(bc)
	d := b.PlatformDispatcher()
	store := b.Extension(storeKey{}, func() any {
		var host platform.SecretsHost
		if d.HostAs(&host) {
			if s := host.Secrets(); s != nil {
				return s
			}
		}
		return engine.SecretsFor()
	}).(platform.Secrets)
	return &SecureStorage{store: store, app: appName(d.AppID())}
}

// ForApp returns the secret store of an app with the application ID (RunAppOpts.AppID), for code that has no BuildContext, such as
// a program that reads a token before it calls RunApp. An empty ID is the program's name, as it is for Of.
//
// flutter_secure_storage: no counterpart
func ForApp(appID string) *SecureStorage {
	return &SecureStorage{store: engine.SecretsFor(), app: appName(appID)}
}

// appName is the application ID, else the program's name without its extension.
func appName(appID string) string {
	if appID != "" {
		return appID
	}
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0] // the name the program was started with is the next best
	}
	base := filepath.Base(exe)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func (s *SecureStorage) keyAttrs(key string) map[string]string {
	return map[string]string{attrApplication: s.app, attrKey: key}
}

// Write keeps the value under the key, replacing the value it had.
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage.write
func (s *SecureStorage) Write(ctx context.Context, key, value string) error {
	return s.store.Put(ctx, s.keyAttrs(key), s.app+": "+key, []byte(value))
}

// Read returns the value of the key, and whether it has one.
//
// Deviation: Flutter's read returns null for a key without a value; Read returns ok false (SPEC §12.10).
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage.read
func (s *SecureStorage) Read(ctx context.Context, key string) (value string, ok bool, err error) {
	b, ok, err := s.store.Get(ctx, s.keyAttrs(key))
	if err != nil || !ok {
		return "", false, err
	}
	value = string(b)
	clear(b)
	return value, true, nil
}

// ContainsKey says whether the key has a value, without reading it.
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage.containsKey
func (s *SecureStorage) ContainsKey(ctx context.Context, key string) (bool, error) {
	found, err := s.store.Search(ctx, s.keyAttrs(key))
	return len(found) > 0, err
}

// Delete removes the value of the key; a key without one is no error.
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage.delete
func (s *SecureStorage) Delete(ctx context.Context, key string) error {
	return s.store.Delete(ctx, s.keyAttrs(key))
}

// keys returns the keys of the app's values, in order; the credentials are not among them.
func (s *SecureStorage) keys(ctx context.Context) ([]string, error) {
	found, err := s.store.Search(ctx, map[string]string{attrApplication: s.app})
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, attrs := range found {
		if key, ok := attrs[attrKey]; ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys), nil
}

// ReadAll returns every value of the app by its key. The credentials are not among them (Credentials lists those).
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage.readAll
func (s *SecureStorage) ReadAll(ctx context.Context) (map[string]string, error) {
	keys, err := s.keys(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		v, ok, err := s.Read(ctx, key)
		if err != nil {
			return nil, err
		}
		if ok { // a value deleted between the search and the read is not one any more
			out[key] = v
		}
	}
	return out, nil
}

// DeleteAll removes every value of the app. The credentials stay (DeleteCredential removes those).
//
// flutter_secure_storage: flutter_secure_storage/lib/flutter_secure_storage.dart FlutterSecureStorage.deleteAll
func (s *SecureStorage) DeleteAll(ctx context.Context) error {
	keys, err := s.keys(ctx)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := s.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

// Credential is the account of a user at a service: a username and its password. Credentials gives them without their passwords.
//
// flutter_secure_storage: no counterpart
type Credential struct {
	// Service names the service, such as "example.com" or "mail".
	Service string
	// Username is the user's name at the service.
	Username string
	// Password is the password, or the token, of the account.
	Password string
}

func (s *SecureStorage) credentialAttrs(service, username string) map[string]string {
	return map[string]string{attrApplication: s.app, attrService: service, attrUsername: username}
}

// SaveCredential keeps a credential: it adds it, or replaces the password of the one with the same service and username. The item
// is labelled "<service> (<username>)" in the system's tool.
//
// flutter_secure_storage: no counterpart
func (s *SecureStorage) SaveCredential(ctx context.Context, c Credential) error {
	return s.store.Put(ctx, s.credentialAttrs(c.Service, c.Username), c.Service+" ("+c.Username+")", []byte(c.Password))
}

// ReadCredential returns the credential of the username at the service, with its password, and whether there is one.
//
// flutter_secure_storage: no counterpart
func (s *SecureStorage) ReadCredential(ctx context.Context, service, username string) (Credential, bool, error) {
	b, ok, err := s.store.Get(ctx, s.credentialAttrs(service, username))
	if err != nil || !ok {
		return Credential{}, false, err
	}
	c := Credential{Service: service, Username: username, Password: string(b)}
	clear(b)
	return c, true, nil
}

// Credentials returns the credentials of the service, in the order of their usernames, without their passwords: ReadCredential reads
// a password when it is needed. An empty service lists the credentials of every service of the app, in the order of their services.
//
// flutter_secure_storage: no counterpart
func (s *SecureStorage) Credentials(ctx context.Context, service string) ([]Credential, error) {
	attrs := map[string]string{attrApplication: s.app}
	if service != "" {
		attrs[attrService] = service
	}
	found, err := s.store.Search(ctx, attrs)
	if err != nil {
		return nil, err
	}
	var out []Credential
	for _, a := range found {
		svc, hasService := a[attrService]
		user, hasUser := a[attrUsername]
		if hasService && hasUser {
			out = append(out, Credential{Service: svc, Username: user})
		}
	}
	slices.SortFunc(out, func(a, b Credential) int {
		if c := strings.Compare(a.Service, b.Service); c != 0 {
			return c
		}
		return strings.Compare(a.Username, b.Username)
	})
	return slices.Compact(out), nil
}

// DeleteCredential removes the credential of the username at the service; none is no error.
//
// flutter_secure_storage: no counterpart
func (s *SecureStorage) DeleteCredential(ctx context.Context, service, username string) error {
	return s.store.Delete(ctx, s.credentialAttrs(service, username))
}
