package secretservice

import (
	"bufio"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	godbus "github.com/godbus/dbus/v5"
	"github.com/rm4n0s/glutter/internal/dbus"
)

const privateBusConfig = `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:path=%s</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>`

// startPrivateBus starts a dbus-daemon of its own and returns its address; the test is skipped without the daemon.
func startPrivateBus(t *testing.T) string {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	dir := t.TempDir()
	socket, config := filepath.Join(dir, "bus"), filepath.Join(dir, "bus.conf")
	if err := os.WriteFile(config, []byte(strings.Replace(privateBusConfig, "%s", socket, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, daemon, "--config-file="+config, "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait() // killed by cancel, so Wait reports that
	})
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("reading the address of dbus-daemon: %v", err)
	}
	return strings.TrimSpace(addr)
}

// storeOn is a Store whose calls connect to the private bus at addr.
func storeOn(addr string) *Store {
	return NewWithBus(func(ctx context.Context) (dbus.Bus, error) { return dbus.ConnectAddress(ctx, addr) })
}

// fakeItem is an item of the fake service.
type fakeItem struct {
	path  godbus.ObjectPath
	coll  godbus.ObjectPath
	label string
	attrs map[string]string
	plain []byte // the secret as the fake decrypted it
}

// promptMode says what a prompt of the fake service does when it is shown.
type promptMode int

const (
	promptAccept  promptMode = iota // completes with the result
	promptDismiss                   // completes dismissed
	promptHang                      // never completes
)

// fakeService is a Secret Service on a private bus: one collection or none, sessions with the encrypted algorithm only, and
// prompts that the test scripts.
type fakeService struct {
	t    *testing.T
	conn *godbus.Conn

	mu        sync.Mutex
	sessions  map[godbus.ObjectPath][]byte // the session keys
	coll      godbus.ObjectPath            // "" when there is no default collection
	locked    bool
	needsPrmt bool // unlocking the collection asks through a prompt
	mode      promptMode
	items     map[godbus.ObjectPath]*fakeItem
	sealed    [][]byte // the values of the secrets as they came over the bus
	next      int
	dismissed int // the prompts taken down with Dismiss
	prompts   int // the prompts shown
	lockedErr bool
}

// newFakeService serves a fake Secret Service on the private bus at addr, with a default collection.
func newFakeService(t *testing.T, addr string) *fakeService {
	t.Helper()
	conn, err := godbus.Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.Auth(nil); err != nil {
		t.Fatal(err)
	}
	if err := conn.Hello(); err != nil {
		t.Fatal(err)
	}
	f := &fakeService{t: t, conn: conn, sessions: map[godbus.ObjectPath][]byte{}, items: map[godbus.ObjectPath]*fakeItem{}}
	f.export(servicePath, ifaceService, map[string]any{
		"OpenSession":      f.openSession,
		"SearchItems":      f.searchItems,
		"Unlock":           f.unlock,
		"GetSecrets":       f.getSecrets,
		"ReadAlias":        f.readAlias,
		"CreateCollection": f.createCollection,
	})
	f.makeCollection()
	reply, err := conn.RequestName(busName, godbus.NameFlagDoNotQueue)
	if err != nil || reply != godbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("taking %s: %v %v", busName, reply, err)
	}
	return f
}

func (f *fakeService) export(path godbus.ObjectPath, iface string, methods map[string]any) {
	if err := f.conn.ExportMethodTable(methods, path, iface); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeService) newPath(kind string) godbus.ObjectPath {
	f.next++
	return godbus.ObjectPath(fmt.Sprintf("/org/freedesktop/secrets/%s/%d", kind, f.next))
}

// makeCollection makes the default collection.
func (f *fakeService) makeCollection() godbus.ObjectPath {
	f.mu.Lock()
	coll := f.newPath("collection")
	f.coll = coll
	f.mu.Unlock()
	f.export(coll, ifaceColl, map[string]any{"CreateItem": f.createItemIn(coll)})
	return coll
}

func (f *fakeService) openSession(alg string, input godbus.Variant) (godbus.Variant, godbus.ObjectPath, *godbus.Error) {
	if alg != Algorithm {
		return godbus.Variant{}, "", godbus.NewError("org.freedesktop.DBus.Error.NotSupported", []any{"only " + Algorithm})
	}
	peer, ok := input.Value().([]byte)
	if !ok {
		return godbus.Variant{}, "", godbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"not bytes"})
	}
	kx, err := newKeyExchange()
	if err != nil {
		return godbus.Variant{}, "", godbus.MakeFailedError(err)
	}
	key, err := kx.sessionKey(peer)
	if err != nil {
		return godbus.Variant{}, "", godbus.MakeFailedError(err)
	}
	f.mu.Lock()
	path := f.newPath("session")
	f.sessions[path] = key
	f.mu.Unlock()
	f.export(path, ifaceSession, map[string]any{"Close": func() *godbus.Error {
		f.mu.Lock()
		delete(f.sessions, path)
		f.mu.Unlock()
		return nil
	}})
	return godbus.MakeVariant(kx.public), path, nil
}

func matches(have, want map[string]string) bool {
	for k, v := range want {
		if have[k] != v {
			return false
		}
	}
	return true
}

func (f *fakeService) searchItems(attrs map[string]string) ([]godbus.ObjectPath, []godbus.ObjectPath, *godbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	unlocked, locked := []godbus.ObjectPath{}, []godbus.ObjectPath{}
	for path, it := range f.items {
		if !matches(it.attrs, attrs) {
			continue
		}
		if f.locked {
			locked = append(locked, path)
		} else {
			unlocked = append(unlocked, path)
		}
	}
	return unlocked, locked, nil
}

// showPrompt makes a prompt whose result is result.
func (f *fakeService) showPrompt(result godbus.Variant, accept func()) godbus.ObjectPath {
	f.mu.Lock()
	path := f.newPath("prompt")
	f.mu.Unlock()
	f.export(path, ifacePrompt, map[string]any{
		"Prompt": func(windowID string) *godbus.Error {
			f.mu.Lock()
			f.prompts++
			mode := f.mode
			f.mu.Unlock()
			go func() { // the completion comes after the reply, as a real prompt's does
				switch mode {
				case promptAccept:
					accept()
					f.emitCompleted(path, false, result)
				case promptDismiss:
					f.emitCompleted(path, true, godbus.MakeVariant(""))
				case promptHang:
				}
			}()
			return nil
		},
		"Dismiss": func() *godbus.Error {
			f.mu.Lock()
			f.dismissed++
			f.mu.Unlock()
			return nil
		},
	})
	return path
}

func (f *fakeService) emitCompleted(path godbus.ObjectPath, dismissed bool, result godbus.Variant) {
	if err := f.conn.Emit(path, ifacePrompt+".Completed", dismissed, result); err != nil {
		f.t.Error(err)
	}
}

func (f *fakeService) unlock(objects []godbus.ObjectPath) ([]godbus.ObjectPath, godbus.ObjectPath, *godbus.Error) {
	f.mu.Lock()
	locked, needsPrompt := f.locked, f.needsPrmt
	f.mu.Unlock()
	if !locked {
		return objects, noPrompt, nil
	}
	if !needsPrompt {
		f.mu.Lock()
		f.locked = false
		f.mu.Unlock()
		return objects, noPrompt, nil
	}
	return []godbus.ObjectPath{}, f.showPrompt(godbus.MakeVariant(objects), func() {
		f.mu.Lock()
		f.locked = false
		f.mu.Unlock()
	}), nil
}

func (f *fakeService) getSecrets(items []godbus.ObjectPath, session godbus.ObjectPath) (map[godbus.ObjectPath]secret, *godbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key, ok := f.sessions[session]
	if !ok {
		return nil, godbus.NewError("org.freedesktop.Secret.Error.NoSession", []any{"no session"})
	}
	if f.locked || f.lockedErr {
		return nil, godbus.NewError(errIsLocked, []any{"locked"})
	}
	out := map[godbus.ObjectPath]secret{}
	for _, path := range items {
		it, ok := f.items[path]
		if !ok {
			continue
		}
		iv, sealed, err := encrypt(key, it.plain)
		if err != nil {
			return nil, godbus.MakeFailedError(err)
		}
		out[path] = secret{Session: session, Parameters: iv, Value: sealed, ContentType: contentType}
	}
	return out, nil
}

func (f *fakeService) readAlias(name string) (godbus.ObjectPath, *godbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name != defaultAlias || f.coll == "" {
		return noPrompt, nil
	}
	return f.coll, nil
}

func (f *fakeService) createCollection(props map[string]godbus.Variant, alias string) (godbus.ObjectPath, godbus.ObjectPath, *godbus.Error) {
	if alias != defaultAlias {
		return "", "", godbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"alias " + alias})
	}
	if _, ok := props[ifaceColl+".Label"]; !ok {
		return "", "", godbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"no label"})
	}
	// GNOME Keyring asks for the new keyring's password through a prompt.
	var coll godbus.ObjectPath
	f.mu.Lock()
	f.next++
	coll = godbus.ObjectPath(fmt.Sprintf("/org/freedesktop/secrets/collection/made%d", f.next))
	f.mu.Unlock()
	return noPrompt, f.showPrompt(godbus.MakeVariant(coll), func() {
		f.export(coll, ifaceColl, map[string]any{"CreateItem": f.createItemIn(coll)})
		f.mu.Lock()
		f.coll = coll
		f.mu.Unlock()
	}), nil
}

// createItemIn returns the CreateItem of the collection coll; replace replaces an item of that collection only, as GNOME Keyring
// does.
func (f *fakeService) createItemIn(coll godbus.ObjectPath) func(map[string]godbus.Variant, secret, bool) (godbus.ObjectPath, godbus.ObjectPath, *godbus.Error) {
	return func(props map[string]godbus.Variant, sec secret, replace bool) (godbus.ObjectPath, godbus.ObjectPath, *godbus.Error) {
		return f.createItem(coll, props, sec, replace)
	}
}

func (f *fakeService) createItem(coll godbus.ObjectPath, props map[string]godbus.Variant, sec secret, replace bool) (godbus.ObjectPath, godbus.ObjectPath, *godbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.locked {
		return "", "", godbus.NewError(errIsLocked, []any{"locked"})
	}
	key, ok := f.sessions[sec.Session]
	if !ok {
		return "", "", godbus.NewError("org.freedesktop.Secret.Error.NoSession", []any{"no session"})
	}
	plain, err := decrypt(key, sec.Parameters, sec.Value)
	if err != nil {
		return "", "", godbus.MakeFailedError(err)
	}
	label, _ := props[ifaceItem+".Label"].Value().(string)
	var attrs map[string]string
	if err := godbus.Store([]any{props[ifaceItem+".Attributes"].Value()}, &attrs); err != nil {
		return "", "", godbus.MakeFailedError(err)
	}
	f.sealed = append(f.sealed, sec.Value)
	if replace {
		for path, it := range f.items {
			if it.coll == coll && maps.Equal(it.attrs, attrs) {
				it.label, it.plain = label, plain
				return path, noPrompt, nil
			}
		}
	}
	path := f.newPath("item")
	f.items[path] = &fakeItem{path: path, coll: coll, label: label, attrs: attrs, plain: plain}
	f.exportItem(path) // the handlers of the item lock f.mu only when they are called
	return path, noPrompt, nil
}

func (f *fakeService) exportItem(path godbus.ObjectPath) {
	f.export(path, ifaceItem, map[string]any{"Delete": func() (godbus.ObjectPath, *godbus.Error) {
		f.mu.Lock()
		delete(f.items, path)
		f.mu.Unlock()
		return noPrompt, nil
	}})
	f.export(path, ifaceProps, map[string]any{"Get": func(iface, name string) (godbus.Variant, *godbus.Error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		it, ok := f.items[path]
		if !ok || iface != ifaceItem || name != "Attributes" {
			return godbus.Variant{}, godbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", []any{name})
		}
		return godbus.MakeVariant(maps.Clone(it.attrs)), nil
	}})
}

// addItem puts an item in the fake service, as another program would.
func (f *fakeService) addItem(attrs map[string]string, plain string) {
	f.mu.Lock()
	path := f.newPath("item")
	f.items[path] = &fakeItem{path: path, coll: f.coll, label: "added", attrs: attrs, plain: []byte(plain)}
	f.mu.Unlock()
	f.exportItem(path)
}

// item returns the item with exactly these attributes.
func (f *fakeService) item(attrs map[string]string) (fakeItem, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, it := range f.items {
		if maps.Equal(it.attrs, attrs) {
			return *it, true
		}
	}
	return fakeItem{}, false
}

// itemsWith returns every item with exactly these attributes.
func (f *fakeService) itemsWith(attrs map[string]string) []fakeItem {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeItem
	for _, it := range f.items {
		if maps.Equal(it.attrs, attrs) {
			out = append(out, *it)
		}
	}
	return out
}

func (f *fakeService) set(fn func(f *fakeService)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeService) liveSessions() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sessions)
}
