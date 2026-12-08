package securestorage

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/dbus"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/internal/platform/linux/secretservice"
	"github.com/rm4n0s/glutter/widgets"
)

func newTestStorage(app string) (*SecureStorage, *fake.Secrets) {
	store := fake.NewSecrets()
	return &SecureStorage{store: store, app: app}, store
}

// TestSecureStorageKeys runs each call of the keys through the test store.
func TestSecureStorageKeys(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		run  func(t *testing.T, s *SecureStorage)
	}{
		{"write and read", func(t *testing.T, s *SecureStorage) {
			if err := s.Write(ctx, "token", "abc"); err != nil {
				t.Fatal(err)
			}
			if v, ok, err := s.Read(ctx, "token"); v != "abc" || !ok || err != nil {
				t.Errorf("Read = %q, %v, %v", v, ok, err)
			}
		}},
		{"read of a key without a value", func(t *testing.T, s *SecureStorage) {
			if v, ok, err := s.Read(ctx, "none"); v != "" || ok || err != nil {
				t.Errorf("Read = %q, %v, %v", v, ok, err)
			}
		}},
		{"write replaces", func(t *testing.T, s *SecureStorage) {
			for _, v := range []string{"one", "two", ""} {
				if err := s.Write(ctx, "k", v); err != nil {
					t.Fatal(err)
				}
			}
			if v, ok, err := s.Read(ctx, "k"); v != "" || !ok || err != nil {
				t.Errorf("Read = %q, %v, %v (an empty value is a value)", v, ok, err)
			}
		}},
		{"contains key", func(t *testing.T, s *SecureStorage) {
			if err := s.Write(ctx, "k", "v"); err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]bool{"k": true, "other": false} {
				if got, err := s.ContainsKey(ctx, key); got != want || err != nil {
					t.Errorf("ContainsKey(%q) = %v, %v", key, got, err)
				}
			}
		}},
		{"delete", func(t *testing.T, s *SecureStorage) {
			if err := s.Write(ctx, "k", "v"); err != nil {
				t.Fatal(err)
			}
			if err := s.Delete(ctx, "k"); err != nil {
				t.Fatal(err)
			}
			if err := s.Delete(ctx, "k"); err != nil {
				t.Errorf("Delete of a key without a value: %v", err)
			}
			if _, ok, _ := s.Read(ctx, "k"); ok {
				t.Error("Delete left the value")
			}
		}},
		{"read all and delete all", func(t *testing.T, s *SecureStorage) {
			want := map[string]string{"a": "1", "b": "2", "κλειδί": "τιμή"}
			for k, v := range want {
				if err := s.Write(ctx, k, v); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.ReadAll(ctx)
			if err != nil || !maps.Equal(got, want) {
				t.Errorf("ReadAll = %v, %v", got, err)
			}
			if err := s.DeleteAll(ctx); err != nil {
				t.Fatal(err)
			}
			if got, err := s.ReadAll(ctx); len(got) != 0 || err != nil {
				t.Errorf("ReadAll after DeleteAll = %v, %v", got, err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestStorage("app")
			tt.run(t, s)
		})
	}
}

// TestSecureStorageCredentials checks the credentials over the keys: their CRUD, and that the keys and the credentials, and two
// apps, are kept apart.
func TestSecureStorageCredentials(t *testing.T) {
	ctx := context.Background()
	s, store := newTestStorage("app")
	other := &SecureStorage{store: store, app: "other"}
	for _, c := range []Credential{
		{"mail", "bob", "b1"}, {"mail", "ada", "a1"}, {"git", "ada", "g1"}, {"mail", "ada", "a2"},
	} {
		if err := s.SaveCredential(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Write(ctx, "token", "t"); err != nil {
		t.Fatal(err)
	}
	if err := other.SaveCredential(ctx, Credential{"mail", "eve", "e1"}); err != nil {
		t.Fatal(err)
	}
	if err := other.Write(ctx, "token", "other's"); err != nil {
		t.Fatal(err)
	}

	c, ok, err := s.ReadCredential(ctx, "mail", "ada")
	if err != nil || !ok || c != (Credential{"mail", "ada", "a2"}) {
		t.Errorf("ReadCredential = %+v, %v, %v (saving again replaces the password)", c, ok, err)
	}
	if _, ok, err := s.ReadCredential(ctx, "mail", "eve"); ok || err != nil {
		t.Errorf("another app's credential was read: %v, %v", ok, err)
	}
	list, err := s.Credentials(ctx, "mail")
	if want := []Credential{{"mail", "ada", ""}, {"mail", "bob", ""}}; err != nil || !reflect.DeepEqual(list, want) {
		t.Errorf("Credentials(mail) = %+v, %v; want %+v", list, err, want)
	}
	all, err := s.Credentials(ctx, "")
	if want := []Credential{{"git", "ada", ""}, {"mail", "ada", ""}, {"mail", "bob", ""}}; err != nil || !reflect.DeepEqual(all, want) {
		t.Errorf("Credentials() = %+v, %v; want %+v", all, err, want)
	}
	if got, err := s.ReadAll(ctx); err != nil || !maps.Equal(got, map[string]string{"token": "t"}) {
		t.Errorf("ReadAll = %v, %v (no credential, no other app's key)", got, err)
	}
	if err := s.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Credentials(ctx, ""); len(list) != 3 {
		t.Errorf("DeleteAll took credentials: %+v", list)
	}
	if err := s.DeleteCredential(ctx, "mail", "ada"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCredential(ctx, "mail", "ada"); err != nil {
		t.Errorf("DeleteCredential of none: %v", err)
	}
	if list, _ := s.Credentials(ctx, "mail"); !reflect.DeepEqual(list, []Credential{{"mail", "bob", ""}}) {
		t.Errorf("after DeleteCredential: %+v", list)
	}
	if v, ok, _ := other.Read(ctx, "token"); v != "other's" || !ok {
		t.Errorf("the other app's key: %q, %v", v, ok)
	}
	if list, _ := other.Credentials(ctx, ""); !reflect.DeepEqual(list, []Credential{{"mail", "eve", ""}}) {
		t.Errorf("the other app's credentials: %+v", list)
	}
	// The labels a person reads in the system's tool.
	labels := map[string]bool{}
	for _, it := range store.Items() {
		labels[it.Label] = true
	}
	for _, want := range []string{"mail (bob)", "git (ada)", "other: token", "mail (eve)"} {
		if !labels[want] {
			t.Errorf("no item is labelled %q: %v", want, labels)
		}
	}
}

// calls are every call of the package, each with the values it is given.
var calls = []struct {
	name, route string
	call        func(ctx context.Context, s *SecureStorage) error
}{
	{"Write", "SecureStorage.Write->", func(ctx context.Context, s *SecureStorage) error { return s.Write(ctx, "k", "hunter2") }},
	{"Read", "SecureStorage.Read->", func(ctx context.Context, s *SecureStorage) error {
		_, _, err := s.Read(ctx, "k")
		return err
	}},
	{"ContainsKey", "SecureStorage.ContainsKey->", func(ctx context.Context, s *SecureStorage) error {
		_, err := s.ContainsKey(ctx, "k")
		return err
	}},
	{"Delete", "SecureStorage.Delete->", func(ctx context.Context, s *SecureStorage) error { return s.Delete(ctx, "k") }},
	{"ReadAll", "SecureStorage.ReadAll->SecureStorage.keys->", func(ctx context.Context, s *SecureStorage) error {
		_, err := s.ReadAll(ctx)
		return err
	}},
	{"DeleteAll", "SecureStorage.DeleteAll->SecureStorage.keys->", func(ctx context.Context, s *SecureStorage) error {
		return s.DeleteAll(ctx)
	}},
	{"SaveCredential", "SecureStorage.SaveCredential->", func(ctx context.Context, s *SecureStorage) error {
		return s.SaveCredential(ctx, Credential{"mail", "ada", "correct horse"})
	}},
	{"ReadCredential", "SecureStorage.ReadCredential->", func(ctx context.Context, s *SecureStorage) error {
		_, _, err := s.ReadCredential(ctx, "mail", "ada")
		return err
	}},
	{"Credentials", "SecureStorage.Credentials->", func(ctx context.Context, s *SecureStorage) error {
		_, err := s.Credentials(ctx, "mail")
		return err
	}},
	{"DeleteCredential", "SecureStorage.DeleteCredential->", func(ctx context.Context, s *SecureStorage) error {
		return s.DeleteCredential(ctx, "mail", "ada")
	}},
}

// The fake store's method of each call.
var fakeMethod = map[string]string{
	"Write": "Secrets.Put", "Read": "Secrets.Get", "ContainsKey": "Secrets.Search", "Delete": "Secrets.Delete",
	"ReadAll": "Secrets.Search", "DeleteAll": "Secrets.Search", "SaveCredential": "Secrets.Put",
	"ReadCredential": "Secrets.Get", "Credentials": "Secrets.Search", "DeleteCredential": "Secrets.Delete",
}

// TestSecureStorageErrorRoutes checks the route of each call's error when the store is unavailable or locked.
func TestSecureStorageErrorRoutes(t *testing.T) {
	for _, state := range []struct {
		tag string
		set func(store *fake.Secrets)
	}{
		{TagSecureStorageUnavailable, func(store *fake.Secrets) { store.SetUnavailable(true) }},
		{TagSecureStorageLocked, func(store *fake.Secrets) { store.SetLocked(true) }},
	} {
		for _, c := range calls {
			t.Run(state.tag+"/"+c.name, func(t *testing.T) {
				s, store := newTestStorage("app")
				state.set(store)
				err := c.call(context.Background(), s)
				appErr, ok := errors.FromError(err)
				if !ok {
					t.Fatalf("expected *errors.Error, got %T %v", err, err)
				}
				if want := c.route + fakeMethod[c.name] + "." + state.tag; !appErr.HasRoute(want) {
					t.Errorf("route %s, want %s", appErr.Route(), want)
				}
			})
		}
	}
}

// TestSecureStorageNoValueInErrorsOrLogs logs every error of the failing stores (the test store, unavailable and locked, and the
// Linux store without a session bus or without its service) as an app would, and looks for the values in the log.
func TestSecureStorageNoValueInErrorsOrLogs(t *testing.T) {
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))
	unavailable, u := newTestStorage("app")
	u.SetUnavailable(true)
	locked, l := newTestStorage("app")
	l.SetLocked(true)
	noBus := &SecureStorage{app: "app", store: secretservice.NewWithBus(func(ctx context.Context) (dbus.Bus, error) {
		return dbus.ConnectAddress(ctx, "unix:path=/nonexistent/glutter-test-bus")
	})}
	stores := map[string]*SecureStorage{"unavailable": unavailable, "locked": locked, "no bus": noBus}
	for name, s := range stores {
		for _, c := range calls {
			err := c.call(context.Background(), s)
			if err == nil {
				t.Errorf("%s: %s succeeded", name, c.name)
				continue
			}
			logger.Error("a call of the secret store failed", "store", name, "call", c.name, "err", err)
		}
	}
	for _, value := range []string{"hunter2", "correct horse"} {
		if strings.Contains(log.String(), value) {
			t.Errorf("the log has the value %q:\n%s", value, log.String())
		}
	}
	if !strings.Contains(log.String(), platform.TagSecureStorageUnavailable) {
		t.Errorf("the log has no error:\n%s", log.String())
	}
}

// TestSecureStorageOfTheTester checks Of under gluttertest: the tester's store, the app's name, and the states a test sets.
func TestSecureStorageOfTheTester(t *testing.T) {
	tester := gluttertest.New(t)
	var bc widgets.BuildContext
	tester.PumpWidget(widgets.NewBuilder(func(c widgets.BuildContext) widgets.Widget {
		bc = c
		return widgets.NewSizedBox(nil)
	}))
	ctx := context.Background()
	s := Of(bc)
	if err := s.SaveCredential(ctx, Credential{"mail", "ada", "pw"}); err != nil {
		t.Fatal(err)
	}
	items := tester.SecureStorage().Items()
	if len(items) != 1 || items[0].Secret != "pw" || items[0].Label != "mail (ada)" || items[0].Attributes["application"] == "" {
		t.Errorf("the tester's store has %+v", items)
	}
	tester.SecureStorage().SetLocked(true)
	if _, _, err := s.ReadCredential(ctx, "mail", "ada"); !errors.Is(err, &errors.Error{Tag: TagSecureStorageLocked}) {
		t.Errorf("a locked store: %v", err)
	}
	tester.SecureStorage().SetLocked(false)
	tester.SecureStorage().SetUnavailable(true)
	if _, err := s.Credentials(ctx, ""); !errors.Is(err, &errors.Error{Tag: TagSecureStorageUnavailable}) {
		t.Errorf("an unavailable store: %v", err)
	}
}

func TestSecureStorageAppName(t *testing.T) {
	if got := appName("org.example.app"); got != "org.example.app" {
		t.Errorf("appName(id) = %q", got)
	}
	if got := appName(""); got == "" || strings.Contains(got, "/") || strings.HasSuffix(got, ".test") {
		t.Errorf("appName(\"\") = %q, want the program's name", got)
	}
}
