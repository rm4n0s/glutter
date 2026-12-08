package secretservice

import (
	"bytes"
	"context"
	"encoding/hex"
	"math/big"
	"slices"
	"testing"
	"time"

	godbus "github.com/godbus/dbus/v5"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/dbus"
	"github.com/rm4n0s/glutter/internal/platform"
)

// TestSecureStorageSessionKeyKnownAnswer checks the key of a session against one that Python's hmac and hashlib made, for a shared
// secret whose first byte is zero (1011 bits): HKDF must read it padded to the 128 bytes of the prime, as GNOME Keyring does.
func TestSecureStorageSessionKeyKnownAnswer(t *testing.T) {
	x, _ := new(big.Int).SetString("ec9fe0ba20b452d1d22c4276c2c605849b3ad31d253863fcfb3f3f5f4308510607b62bc13f1c13c849570f6b9070b5a39f"+
		"f96d540730cd52ee9f6bb0ab5f3b3efb49bb35d1f6a9eaa371ed48a706c06b7038e51fb89bc2e86a9de4f8e2c7aab85eedcc9bf7c0ceb1602038cf2fc15faa7c"+
		"834cb63dec0af49dd0512a584d6315", 16)
	y, _ := new(big.Int).SetString("27c3548717a4142a990be52db422a3643ace44c15cd63776a18be6512422daf4445bad65e8b16e798a691d99fb25e28d698c"+
		"e69111466986b7ceb313cc850207910dfd3c734567675127efb1225fb3a57fe246fa501f3b88b46ca54ddf512356f1cad5feaa4231d61cdf7de563ccc7629f51"+
		"a56ce92900c7563f4de6ad50a951", 16)
	kx := &keyExchange{private: x}
	key, err := kx.sessionKey(y.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hex.EncodeToString(key), "af881d376489319d6635e639b150053c"; got != want {
		t.Errorf("session key %s, want %s", got, want)
	}
}

func TestSecureStorageCrypt(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 16)
	for _, plain := range []string{"", "a", "exactly sixteen!", "a password of more than one block", "κωδικός"} {
		iv, sealed, err := encrypt(key, []byte(plain))
		if err != nil {
			t.Fatal(err)
		}
		if len(sealed)%16 != 0 || len(sealed) <= len(plain) {
			t.Errorf("%q sealed into %d bytes", plain, len(sealed))
		}
		got, err := decrypt(key, iv, sealed)
		if err != nil || string(got) != plain {
			t.Errorf("decrypt(%q) = %q, %v", plain, got, err)
		}
	}
	iv, sealed, err := encrypt(key, []byte("hunter2"))
	if err != nil {
		t.Fatal(err)
	}
	other := bytes.Repeat([]byte{8}, 16)
	tests := []struct {
		name      string
		key, iv   []byte
		sealed    []byte
		wantRoute string
	}{
		{"a short IV", key, iv[:8], sealed, "decrypt.SecureStorageFailed"},
		{"no blocks", key, iv, nil, "decrypt.SecureStorageFailed"},
		{"half a block", key, iv, sealed[:8], "decrypt.SecureStorageFailed"},
		{"another key", other, iv, sealed, "decrypt.SecureStorageFailed"},
		{"a bad key", key[:5], iv, sealed, "decrypt.SecureStorageFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decrypt(tt.key, tt.iv, tt.sealed)
			if tt.name == "another key" && err == nil {
				t.Skip("the wrong key happened to give valid padding")
			}
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T %v", err, err)
			}
			if !appErr.HasRoute(tt.wantRoute) {
				t.Errorf("route %s, want %s", appErr.Route(), tt.wantRoute)
			}
			if bytes.Contains([]byte(appErr.Error()), []byte("hunter2")) {
				t.Errorf("the error names the secret: %v", appErr)
			}
		})
	}
}

func TestSecureStoragePeerOutOfRange(t *testing.T) {
	kx, err := newKeyExchange()
	if err != nil {
		t.Fatal(err)
	}
	pMinus1 := new(big.Int).Sub(oakley2, big.NewInt(1)).Bytes()
	for _, peer := range [][]byte{nil, {1}, pMinus1, oakley2.Bytes()} {
		_, err := kx.sessionKey(peer)
		appErr, ok := errors.FromError(err)
		if !ok || !appErr.HasRoute("keyExchange.sessionKey.SecureStorageFailed") {
			t.Errorf("peer of %d bytes: %v", len(peer), err)
		}
	}
}

func testCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// TestSecureStorageAgainstAFakeService runs every call against a fake Secret Service on a private bus, so that the values cross a
// real bus.
func TestSecureStorageAgainstAFakeService(t *testing.T) {
	addr := startPrivateBus(t)
	f := newFakeService(t, addr)
	s := storeOn(addr)
	ctx := testCtx(t)

	a := map[string]string{"application": "app", "key": "a"}
	b := map[string]string{"application": "app", "key": "b"}
	other := map[string]string{"application": "other", "key": "a"}
	if _, found, err := s.Get(ctx, a); err != nil || found {
		t.Fatalf("Get of nothing: found %v, %v", found, err)
	}
	if err := s.Put(ctx, a, "app: a", []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, a, "app: a", []byte("second")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, b, "app: b", []byte("bee")); err != nil {
		t.Fatal(err)
	}
	f.addItem(other, "another app's")

	// The encryption both ways: the fake decrypted what the client sent, and the client decrypts what the fake sends.
	it, ok := f.item(a)
	if !ok || string(it.plain) != "second" || it.label != "app: a" {
		t.Fatalf("the service has %+v, %v", it, ok)
	}
	for _, sealed := range f.sealed {
		if bytes.Contains(sealed, []byte("second")) || bytes.Contains(sealed, []byte("bee")) {
			t.Errorf("a secret crossed the bus in the clear: %q", sealed)
		}
	}
	got, found, err := s.Get(ctx, a)
	if err != nil || !found || string(got) != "second" {
		t.Errorf("Get(a) = %q, %v, %v", got, found, err)
	}
	got, found, err = s.Get(ctx, other)
	if err != nil || !found || string(got) != "another app's" {
		t.Errorf("Get(other) = %q, %v, %v", got, found, err)
	}

	found2, err := s.Search(ctx, map[string]string{"application": "app"})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, attrs := range found2 {
		keys = append(keys, attrs["key"])
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"a", "b"}) {
		t.Errorf("Search found %v", found2)
	}

	if err := s.Delete(ctx, map[string]string{"application": "app"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, a); err != nil {
		t.Errorf("Delete of nothing: %v", err)
	}
	if _, ok := f.item(a); ok {
		t.Error("Delete left the item")
	}
	if _, ok := f.item(other); !ok {
		t.Error("Delete took another app's item")
	}
	// Every call closed its session.
	deadline := time.Now().Add(5 * time.Second)
	for f.liveSessions() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := f.liveSessions(); n != 0 {
		t.Errorf("%d sessions are still open", n)
	}
}

// TestSecureStoragePrompts runs the calls against a locked collection, a missing one and prompts that the user answers, closes or
// leaves.
func TestSecureStoragePrompts(t *testing.T) {
	a := map[string]string{"application": "app", "key": "a"}
	tests := []struct {
		name      string
		setup     func(f *fakeService)
		timeout   time.Duration
		call      func(ctx context.Context, s *Store) error
		wantRoute string
		wantCause error
		check     func(t *testing.T, f *fakeService)
	}{
		{
			name:  "a locked collection unlocked through a prompt",
			setup: func(f *fakeService) { f.locked, f.needsPrmt = true, true },
			call:  func(ctx context.Context, s *Store) error { return s.Put(ctx, a, "a", []byte("v")) },
			check: func(t *testing.T, f *fakeService) {
				_, ok := f.item(a)
				var prompts int
				f.set(func(f *fakeService) { prompts = f.prompts })
				if !ok || prompts != 1 {
					t.Errorf("item %v, %d prompts", ok, prompts)
				}
			},
		},
		{
			name:  "a locked collection unlocked without a prompt",
			setup: func(f *fakeService) { f.locked = true },
			call: func(ctx context.Context, s *Store) error {
				_, _, err := s.Get(ctx, a)
				return err
			},
		},
		{
			name:  "a missing collection made through a prompt",
			setup: func(f *fakeService) { f.coll = "" },
			call:  func(ctx context.Context, s *Store) error { return s.Put(ctx, a, "a", []byte("v")) },
			check: func(t *testing.T, f *fakeService) {
				var coll godbus.ObjectPath
				f.set(func(f *fakeService) { coll = f.coll })
				items := f.itemsWith(a)
				if coll == "" || !slices.ContainsFunc(items, func(it fakeItem) bool { return it.coll == coll && string(it.plain) == "v" }) {
					t.Errorf("items %+v, the new collection %s", items, coll)
				}
			},
		},
		{
			name:      "a closed unlock prompt",
			setup:     func(f *fakeService) { f.locked, f.needsPrmt, f.mode = true, true, promptDismiss },
			call:      func(ctx context.Context, s *Store) error { return s.Put(ctx, a, "a", []byte("v")) },
			wantRoute: "Store.Put->conn.collection->conn.unlock->conn.prompt.SecureStorageLocked",
		},
		{
			name:      "a closed prompt of a new collection",
			setup:     func(f *fakeService) { f.coll, f.mode = "", promptDismiss },
			call:      func(ctx context.Context, s *Store) error { return s.Put(ctx, a, "a", []byte("v")) },
			wantRoute: "Store.Put->conn.collection->conn.prompt.SecureStorageLocked",
		},
		{
			name:    "a prompt left until the context ends",
			setup:   func(f *fakeService) { f.locked, f.needsPrmt, f.mode = true, true, promptHang },
			timeout: 300 * time.Millisecond,
			call: func(ctx context.Context, s *Store) error {
				_, err := s.Search(ctx, a)
				return err
			},
			wantRoute: "Store.Search->conn.search->conn.unlock->conn.prompt.SecureStorageLocked",
			wantCause: context.DeadlineExceeded,
			check: func(t *testing.T, f *fakeService) {
				deadline := time.Now().Add(5 * time.Second)
				for {
					f.mu.Lock()
					n := f.dismissed
					f.mu.Unlock()
					if n == 1 || time.Now().After(deadline) {
						if n != 1 {
							t.Errorf("%d prompts dismissed", n)
						}
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
			},
		},
		{
			name:  "an item the service says is locked",
			setup: func(f *fakeService) { f.lockedErr = true },
			call: func(ctx context.Context, s *Store) error {
				_, _, err := s.Get(ctx, a)
				return err
			},
			wantRoute: "Store.Get->conn.call.SecureStorageLocked",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := startPrivateBus(t)
			f := newFakeService(t, addr)
			f.addItem(a, "old")
			f.set(tt.setup)
			ctx := testCtx(t)
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}
			err := tt.call(ctx, storeOn(addr))
			if tt.wantRoute == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				appErr, ok := errors.FromError(err)
				if !ok {
					t.Fatalf("expected *errors.Error, got %T %v", err, err)
				}
				if !appErr.HasRoute(tt.wantRoute) {
					t.Errorf("route %s, want %s", appErr.Route(), tt.wantRoute)
				}
				if tt.wantCause != nil && !errors.Is(err, tt.wantCause) {
					t.Errorf("the cause is not %v: %v", tt.wantCause, err)
				}
			}
			if tt.check != nil {
				tt.check(t, f)
			}
		})
	}
}

// TestSecureStorageUnavailable checks the errors of a session without a bus and of a bus without the service.
func TestSecureStorageUnavailable(t *testing.T) {
	addr := startPrivateBus(t)
	noBus := &Store{present: func() bool { return false }, connect: dbus.Connect}
	noDial := NewWithBus(func(ctx context.Context) (dbus.Bus, error) {
		return dbus.ConnectAddress(ctx, "unix:path=/nonexistent/glutter-test-bus")
	})
	tests := []struct {
		name      string
		store     *Store
		wantRoute string
	}{
		{"no session bus", noBus, "Store.Get->Store.open.SecureStorageUnavailable"},
		{"a bus that cannot be reached", noDial, "Store.Get->Store.open.SecureStorageUnavailable"},
		{"no service on the bus", storeOn(addr), "Store.Get->Store.open->conn.openSession->conn.call.SecureStorageUnavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := tt.store.Get(testCtx(t), map[string]string{"application": "app", "key": "a"})
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T %v", err, err)
			}
			if !appErr.HasRoute(tt.wantRoute) {
				t.Errorf("route %s, want %s", appErr.Route(), tt.wantRoute)
			}
			if appErr.Metadata["install"] != "gnome-keyring" || appErr.Metadata["platform"] != "linux" {
				t.Errorf("metadata %v", appErr.Metadata)
			}
		})
	}
	if appErr, ok := errors.FromError(platform.UnavailableSecrets{Name: "web"}.Delete(context.Background(), nil)); !ok ||
		appErr.Tag != platform.TagSecureStorageUnavailable {
		t.Errorf("UnavailableSecrets: %v", appErr)
	}
}
