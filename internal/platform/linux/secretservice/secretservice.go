// Package secretservice keeps secrets in the Secret Service of the Linux desktop (step 81.1): GNOME Keyring, KWallet from KDE
// Frameworks 5.97 with its Secret Service on, KeePassXC. It talks to the service over the session bus with godbus, with no C
// library: an encrypted session (Algorithm), the default collection (made when there is none), the prompts that unlock it, and items
// found by their attributes. It has no OS tag, so its tests run anywhere a dbus-daemon runs.
//
// The API is the freedesktop.org Secret Service API, 0.2: https://specifications.freedesktop.org/secret-service-spec/
package secretservice

import (
	"context"
	"os"
	"slices"

	godbus "github.com/godbus/dbus/v5"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/dbus"
	"github.com/rm4n0s/glutter/internal/platform"
)

// The names of the Secret Service API.
const (
	busName        = "org.freedesktop.secrets"
	servicePath    = godbus.ObjectPath("/org/freedesktop/secrets")
	ifaceService   = "org.freedesktop.Secret.Service"
	ifaceColl      = "org.freedesktop.Secret.Collection"
	ifaceItem      = "org.freedesktop.Secret.Item"
	ifacePrompt    = "org.freedesktop.Secret.Prompt"
	ifaceSession   = "org.freedesktop.Secret.Session"
	ifaceProps     = "org.freedesktop.DBus.Properties"
	errIsLocked    = "org.freedesktop.Secret.Error.IsLocked"
	noPrompt       = godbus.ObjectPath("/")
	defaultAlias   = "default"
	contentType    = "text/plain"
	defaultLabel   = "Login"
	installMessage = "no Secret Service on the session bus: install and start GNOME Keyring (gnome-keyring), KWallet with its " +
		"Secret Service, or KeePassXC with its Secret Service integration; in a Flatpak the app needs --talk-name=org.freedesktop.secrets"
)

// Store is the platform.Secrets of the Linux desktop. Each call connects to the session bus, opens an encrypted session, does its
// work and closes the connection: a desktop that starts its keyring later, or restarts it, is found by the next call.
//
// Flutter: no counterpart (flutter_secure_storage_linux FlutterSecureStorageLinuxPlugin)
type Store struct {
	present func() bool
	connect func(ctx context.Context) (dbus.Bus, error)
}

var _ platform.Secrets = (*Store)(nil)

// New makes a Store on the session bus of the process. Without a session bus (no DBUS_SESSION_BUS_ADDRESS and no user bus socket)
// every call fails with SecureStorageUnavailable: no bus is started for it.
//
// Flutter: no counterpart
func New() *Store {
	return &Store{
		present: func() bool { return dbus.SessionBusPresent(os.Getenv) },
		connect: dbus.Connect,
	}
}

// NewWithBus makes a Store that connects with connect, such as a private bus of a test (dbus.ConnectAddress).
//
// Flutter: no counterpart
func NewWithBus(connect func(ctx context.Context) (dbus.Bus, error)) *Store {
	return &Store{present: func() bool { return true }, connect: connect}
}

// Platform implements platform.Secrets: "linux".
func (s *Store) Platform() string { return "linux" }

// secret is the Secret struct of the API, (oayays).
type secret struct {
	Session     godbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// conn is one connection with its encrypted session.
type conn struct {
	bus     dbus.Bus
	session godbus.ObjectPath
	key     []byte
}

// open connects and opens an encrypted session. The caller closes the conn.
func (s *Store) open(ctx context.Context) (*conn, error) {
	if !s.present() {
		return nil, errors.New(platform.TagSecureStorageUnavailable, installMessage, "platform", "linux", "install", "gnome-keyring")
	}
	bus, err := s.connect(ctx)
	if err != nil {
		return nil, errors.NewErr(platform.TagSecureStorageUnavailable, err).
			SetMetadata("platform", "linux", "install", "gnome-keyring")
	}
	c := &conn{bus: bus}
	if err := c.openSession(ctx); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

// openSession opens the encrypted session and makes its key.
func (c *conn) openSession(ctx context.Context) error {
	kx, err := newKeyExchange()
	if err != nil {
		return err
	}
	var output godbus.Variant
	if err := c.call(ctx, servicePath, ifaceService+".OpenSession", []any{&output, &c.session},
		Algorithm, godbus.MakeVariant(kx.public)); err != nil {
		return err
	}
	peer, ok := output.Value().([]byte)
	if !ok {
		return errors.New(platform.TagSecureStorageFailed, "the service answered OpenSession without a public value",
			"reason", "session", "signature", output.Signature().String())
	}
	key, err := kx.sessionKey(peer)
	if err != nil {
		return err
	}
	c.key = key
	return nil
}

// close closes the session and the connection; their errors change nothing, since the service forgets a session whose
// connection is gone.
func (c *conn) close() {
	if c.session != "" && c.session != noPrompt {
		_ = c.call(context.Background(), c.session, ifaceSession+".Close", nil) // the session ends with the connection anyway
	}
	clear(c.key)
	_ = c.bus.Close() // nothing is left to do with a connection that does not close
}

// call calls a method of the service and stores the reply in out. A service that is not on the bus is SecureStorageUnavailable,
// a locked object SecureStorageLocked, and any other failure of the bus SecureStorageFailed; the bus's error stays as the cause.
func (c *conn) call(ctx context.Context, path godbus.ObjectPath, method string, out []any, args ...any) error {
	body, err := c.bus.Call(ctx, busName, path, method, args...)
	if err != nil {
		switch busErrorName(err) {
		case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner",
			"org.freedesktop.DBus.Error.Disconnected":
			return errors.NewErr(platform.TagSecureStorageUnavailable, err).
				SetMetadata("platform", "linux", "install", "gnome-keyring", "method", method)
		case errIsLocked:
			return errors.NewErr(platform.TagSecureStorageLocked, err).SetMetadata("platform", "linux", "method", method)
		}
		return errors.NewErr(platform.TagSecureStorageFailed, err).
			SetMetadata("platform", "linux", "reason", "the service refused the call", "method", method)
	}
	if len(out) == 0 {
		return nil
	}
	if len(body) < len(out) {
		return errors.New(platform.TagSecureStorageFailed, "the service's reply has too few values",
			"reason", "reply", "method", method, "values", len(body))
	}
	if err := godbus.Store(body[:len(out)], out...); err != nil {
		return errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "reply", "method", method)
	}
	return nil
}

// busErrorName returns the name of the bus error in err, or "".
func busErrorName(err error) string {
	// A real bus gives the error as a godbus.Error value; a test double may give a pointer.
	var dbusErr godbus.Error
	var dbusErrPtr *godbus.Error
	switch {
	case errors.As(err, &dbusErr):
		return dbusErr.Name
	case errors.As(err, &dbusErrPtr):
		return dbusErrPtr.Name
	}
	return ""
}

// prompt runs a prompt of the service (path "/" is none) and waits for it to complete, or for ctx to end. It returns the result
// of the prompt: the paths it made or unlocked.
func (c *conn) prompt(ctx context.Context, path godbus.ObjectPath) (godbus.Variant, error) {
	if path == "" || path == noPrompt {
		return godbus.Variant{}, nil
	}
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The subscription is made before the prompt is shown, so that a prompt that completes at once is not missed.
	signals, err := c.bus.Subscribe(subCtx, dbus.SignalMatch{Sender: busName, Path: path, Interface: ifacePrompt, Member: "Completed"})
	if err != nil {
		return godbus.Variant{}, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "prompt")
	}
	if err := c.call(ctx, path, ifacePrompt+".Prompt", nil, ""); err != nil {
		return godbus.Variant{}, err
	}
	for {
		select {
		case sig, ok := <-signals:
			if !ok {
				continue // the subscription ended with ctx: the case below reports it
			}
			var dismissed bool
			var result godbus.Variant
			if err := godbus.Store(sig.Body, &dismissed, &result); err != nil {
				return godbus.Variant{}, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "prompt")
			}
			if dismissed {
				return godbus.Variant{}, errors.New(platform.TagSecureStorageLocked, "the user closed the prompt of the secret store",
					"platform", "linux")
			}
			return result, nil
		case <-ctx.Done():
			// The prompt is taken down; a service that already lost it does not matter.
			_ = c.call(context.WithoutCancel(ctx), path, ifacePrompt+".Dismiss", nil)
			return godbus.Variant{}, errors.NewErr(platform.TagSecureStorageLocked, ctx.Err()).
				SetMetadata("platform", "linux", "reason", "the prompt was not answered")
		}
	}
}

// unlock unlocks the objects and returns the ones that are unlocked, asking the user through a prompt when the service wants one.
func (c *conn) unlock(ctx context.Context, paths []godbus.ObjectPath) ([]godbus.ObjectPath, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	var unlocked []godbus.ObjectPath
	var prompt godbus.ObjectPath
	if err := c.call(ctx, servicePath, ifaceService+".Unlock", []any{&unlocked, &prompt}, paths); err != nil {
		return nil, err
	}
	result, err := c.prompt(ctx, prompt)
	if err != nil {
		return nil, err
	}
	if more, ok := result.Value().([]godbus.ObjectPath); ok {
		unlocked = append(unlocked, more...)
	}
	return unlocked, nil
}

// search returns the unlocked items whose attributes include attrs, in order of their paths, unlocking the locked ones.
func (c *conn) search(ctx context.Context, attrs map[string]string) ([]godbus.ObjectPath, error) {
	var unlocked, locked []godbus.ObjectPath
	if err := c.call(ctx, servicePath, ifaceService+".SearchItems", []any{&unlocked, &locked}, attrs); err != nil {
		return nil, err
	}
	if len(locked) > 0 {
		more, err := c.unlock(ctx, locked)
		if err != nil {
			return nil, err
		}
		unlocked = append(unlocked, more...)
	}
	slices.Sort(unlocked)
	return slices.Compact(unlocked), nil
}

// Search implements platform.Secrets.
func (s *Store) Search(ctx context.Context, attrs map[string]string) ([]map[string]string, error) {
	c, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	defer c.close()
	items, err := c.search(ctx, attrs)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]string, 0, len(items))
	for _, item := range items {
		var v godbus.Variant
		if err := c.call(ctx, item, ifaceProps+".Get", []any{&v}, ifaceItem, "Attributes"); err != nil {
			return nil, err
		}
		var found map[string]string
		if err := godbus.Store([]any{v.Value()}, &found); err != nil {
			return nil, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "attributes")
		}
		out = append(out, found)
	}
	return out, nil
}

// Get implements platform.Secrets.
func (s *Store) Get(ctx context.Context, attrs map[string]string) ([]byte, bool, error) {
	c, err := s.open(ctx)
	if err != nil {
		return nil, false, err
	}
	defer c.close()
	items, err := c.search(ctx, attrs)
	if err != nil || len(items) == 0 {
		return nil, false, err
	}
	var secrets map[godbus.ObjectPath]secret
	if err := c.call(ctx, servicePath, ifaceService+".GetSecrets", []any{&secrets}, items[:1], c.session); err != nil {
		return nil, false, err
	}
	sec, ok := secrets[items[0]]
	if !ok {
		// The item went between the search and the read.
		return nil, false, nil
	}
	plain, err := decrypt(c.key, sec.Parameters, sec.Value)
	if err != nil {
		return nil, false, err
	}
	return plain, true, nil
}

// collection returns the default collection, unlocked, making it when there is none.
func (c *conn) collection(ctx context.Context) (godbus.ObjectPath, error) {
	var coll godbus.ObjectPath
	if err := c.call(ctx, servicePath, ifaceService+".ReadAlias", []any{&coll}, defaultAlias); err != nil {
		return "", err
	}
	if coll == noPrompt || coll == "" {
		var prompt godbus.ObjectPath
		props := map[string]godbus.Variant{ifaceColl + ".Label": godbus.MakeVariant(defaultLabel)}
		if err := c.call(ctx, servicePath, ifaceService+".CreateCollection", []any{&coll, &prompt}, props, defaultAlias); err != nil {
			return "", err
		}
		result, err := c.prompt(ctx, prompt)
		if err != nil {
			return "", err
		}
		if made, ok := result.Value().(godbus.ObjectPath); ok {
			coll = made
		}
		if coll == noPrompt || coll == "" {
			return "", errors.New(platform.TagSecureStorageFailed, "the service made no default collection", "reason", "collection")
		}
	}
	unlocked, err := c.unlock(ctx, []godbus.ObjectPath{coll})
	if err != nil {
		return "", err
	}
	if !slices.Contains(unlocked, coll) {
		return "", errors.New(platform.TagSecureStorageLocked, "the default collection stays locked", "platform", "linux")
	}
	return coll, nil
}

// Put implements platform.Secrets.
func (s *Store) Put(ctx context.Context, attrs map[string]string, label string, value []byte) error {
	c, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer c.close()
	coll, err := c.collection(ctx)
	if err != nil {
		return err
	}
	iv, sealed, err := encrypt(c.key, value)
	if err != nil {
		return err
	}
	props := map[string]godbus.Variant{
		ifaceItem + ".Label":      godbus.MakeVariant(label),
		ifaceItem + ".Attributes": godbus.MakeVariant(attrs),
	}
	sec := secret{Session: c.session, Parameters: iv, Value: sealed, ContentType: contentType}
	var item, prompt godbus.ObjectPath
	if err := c.call(ctx, coll, ifaceColl+".CreateItem", []any{&item, &prompt}, props, sec, true); err != nil {
		return err
	}
	_, err = c.prompt(ctx, prompt)
	return err
}

// Delete implements platform.Secrets.
func (s *Store) Delete(ctx context.Context, attrs map[string]string) error {
	c, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer c.close()
	items, err := c.search(ctx, attrs)
	if err != nil {
		return err
	}
	for _, item := range items {
		var prompt godbus.ObjectPath
		if err := c.call(ctx, item, ifaceItem+".Delete", []any{&prompt}); err != nil {
			return err
		}
		if _, err := c.prompt(ctx, prompt); err != nil {
			return err
		}
	}
	return nil
}
