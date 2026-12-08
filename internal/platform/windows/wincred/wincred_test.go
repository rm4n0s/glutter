package wincred

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// memSystem is a Credential Manager in memory, whose calls a test can make fail.
type memSystem struct {
	creds map[string]memCred
	// code is the Win32 error every call returns when it is not 0; broken makes every call fail as if advapi32 were missing.
	code   uint32
	broken bool
}

type memCred struct {
	user, comment string
	secret        []byte
}

func newMemSystem() *memSystem { return &memSystem{creds: map[string]memCred{}} }

// tagTestNoAdvapi is the tag of the error of a missing advapi32.
const tagTestNoAdvapi = "TestNoAdvapi"

func (m *memSystem) fail() (uint32, error) {
	if m.broken {
		return 0, errors.New(tagTestNoAdvapi, "advapi32 is missing")
	}
	return m.code, nil
}

func (m *memSystem) Write(target, userName, comment string, secret []byte) (uint32, error) {
	if code, err := m.fail(); code != 0 || err != nil {
		return code, err
	}
	// Credential Manager does not tell case apart in names.
	for name := range m.creds {
		if strings.EqualFold(name, target) {
			delete(m.creds, name)
		}
	}
	m.creds[target] = memCred{user: userName, comment: comment, secret: slices.Clone(secret)}
	return 0, nil
}

func (m *memSystem) Read(target string) ([]byte, string, uint32, error) {
	if code, err := m.fail(); code != 0 || err != nil {
		return nil, "", code, err
	}
	for name, c := range m.creds {
		if strings.EqualFold(name, target) {
			return slices.Clone(c.secret), c.user, 0, nil
		}
	}
	return nil, "", errorNotFound, nil
}

func (m *memSystem) Enumerate(prefix string) ([]Entry, uint32, error) {
	if code, err := m.fail(); code != 0 || err != nil {
		return nil, code, err
	}
	var out []Entry
	for name, c := range m.creds {
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
			out = append(out, Entry{Target: name, UserName: c.user})
		}
	}
	if len(out) == 0 {
		return nil, errorNotFound, nil
	}
	return out, 0, nil
}

func (m *memSystem) Delete(target string) (uint32, error) {
	if code, err := m.fail(); code != 0 || err != nil {
		return code, err
	}
	for name := range m.creds {
		if strings.EqualFold(name, target) {
			delete(m.creds, name)
			return 0, nil
		}
	}
	return errorNotFound, nil
}

func keyAttrs(app, key string) map[string]string {
	return map[string]string{"application": app, "key": key}
}

func credAttrs(app, service, user string) map[string]string {
	return map[string]string{"application": app, "service": service, "username": user}
}

// TestSecureStorageNames checks the names of the credentials and that they are read back into their attributes.
func TestSecureStorageNames(t *testing.T) {
	tests := []struct {
		attrs map[string]string
		name  string
	}{
		{keyAttrs("io.example.app", "token"), "io.example.app/token"},
		{credAttrs("io.example.app", "example.com", "ada"), "io.example.app/example.com/ada"},
		{keyAttrs("app", "a/b*c%d"), "app/a%2Fb%2Ac%25d"},
		{credAttrs("my app", "https://mail/", "ada@example.com"), "my app/https:%2F%2Fmail%2F/ada@example.com"},
		{keyAttrs("app", ""), "app/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := target(tt.attrs)
			if !ok || got != tt.name {
				t.Fatalf("target = %q, %v; want %q", got, ok, tt.name)
			}
			back, ok := attributes(got)
			if !ok || !maps.Equal(back, tt.attrs) {
				t.Errorf("attributes(%q) = %v, %v", got, back, ok)
			}
		})
	}
	for _, attrs := range []map[string]string{{"application": "app"}, {"key": "k"}, {"application": "a", "key": "k", "x": "y"}} {
		if _, ok := target(attrs); ok {
			t.Errorf("target(%v) made a name", attrs)
		}
	}
}

// TestSecureStorageOverASystem runs every call of the store over a Credential Manager in memory.
func TestSecureStorageOverASystem(t *testing.T) {
	ctx := context.Background()
	sys := newMemSystem()
	s := NewWithSystem(sys)
	put := func(attrs map[string]string, label, secret string) {
		t.Helper()
		if err := s.Put(ctx, attrs, label, []byte(secret)); err != nil {
			t.Fatal(err)
		}
	}
	put(keyAttrs("app", "token"), "app: token", "t1")
	put(keyAttrs("app", "token"), "app: token", "t2")
	put(keyAttrs("app", "a/b"), "app: a/b", "slash")
	put(credAttrs("app", "mail", "ada"), "mail (ada)", "pw")
	put(credAttrs("app", "mail", "bob"), "mail (bob)", "pw2")
	put(credAttrs("app", "git", "ada"), "git (ada)", "g")
	put(keyAttrs("other", "token"), "other: token", "o")
	put(keyAttrs("app2", "token"), "app2: token", "x") // a name that starts like "app"

	if c := sys.creds["app/mail/ada"]; c.user != "ada" || c.comment != "mail (ada)" || string(c.secret) != "pw" {
		t.Errorf("the credential of ada is %+v", c)
	}
	if c := sys.creds["app/token"]; c.user != "" || string(c.secret) != "t2" {
		t.Errorf("the value of token is %+v", c)
	}
	if got, ok, err := s.Get(ctx, keyAttrs("app", "a/b")); string(got) != "slash" || !ok || err != nil {
		t.Errorf("Get(a/b) = %q, %v, %v", got, ok, err)
	}
	if _, ok, err := s.Get(ctx, keyAttrs("app", "none")); ok || err != nil {
		t.Errorf("Get(none) = %v, %v", ok, err)
	}

	names := func(found []map[string]string) []string {
		var out []string
		for _, a := range found {
			if k, ok := a["key"]; ok {
				out = append(out, "key:"+k)
			} else {
				out = append(out, a["service"]+":"+a["username"])
			}
		}
		sort.Strings(out)
		return out
	}
	found, err := s.Search(ctx, map[string]string{"application": "app"})
	if want := []string{"git:ada", "key:a/b", "key:token", "mail:ada", "mail:bob"}; err != nil || !reflect.DeepEqual(names(found), want) {
		t.Errorf("Search(app) = %v, %v; want %v", names(found), err, want)
	}
	found, err = s.Search(ctx, map[string]string{"application": "app", "service": "mail"})
	if want := []string{"mail:ada", "mail:bob"}; err != nil || !reflect.DeepEqual(names(found), want) {
		t.Errorf("Search(app, mail) = %v, %v; want %v", names(found), err, want)
	}
	found, err = s.Search(ctx, keyAttrs("app", "token"))
	if err != nil || len(found) != 1 {
		t.Errorf("Search(token) = %v, %v", found, err)
	}
	found, err = s.Search(ctx, map[string]string{"application": "nobody"})
	if err != nil || len(found) != 0 {
		t.Errorf("Search(nobody) = %v, %v", found, err)
	}

	if err := s.Delete(ctx, map[string]string{"application": "app", "service": "mail"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, keyAttrs("app", "token")); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, keyAttrs("app", "token")); err != nil {
		t.Errorf("Delete of none: %v", err)
	}
	var left []string
	for name := range sys.creds {
		left = append(left, name)
	}
	sort.Strings(left)
	if want := []string{"app/a%2Fb", "app/git/ada", "app2/token", "other/token"}; !reflect.DeepEqual(left, want) {
		t.Errorf("left %v, want %v", left, want)
	}
}

// TestSecureStorageErrorRoutes checks the errors of the store: a value that is too long, attributes it does not keep, a session
// without a profile, any other refusal, and advapi32 missing.
func TestSecureStorageErrorRoutes(t *testing.T) {
	ctx := context.Background()
	long := make([]byte, MaxSecretBytes+1)
	tests := []struct {
		name      string
		setup     func(m *memSystem)
		call      func(s *Store) error
		wantRoute string
		wantMeta  map[string]any
	}{
		{"a value over 2,560 bytes", nil, func(s *Store) error { return s.Put(ctx, keyAttrs("a", "k"), "l", long) },
			"Store.Put.SecureStorageFailed", map[string]any{"reason": "too long", "bytes": MaxSecretBytes + 1}},
		{"attributes it does not keep", nil, func(s *Store) error {
			_, err := s.Search(ctx, map[string]string{"key": "k"})
			return err
		}, "Store.Search.SecureStorageFailed", map[string]any{"reason": "attributes"}},
		{"Get of attributes it does not keep", nil, func(s *Store) error {
			_, _, err := s.Get(ctx, map[string]string{"application": "a"})
			return err
		}, "Store.Get.SecureStorageFailed", map[string]any{"reason": "attributes"}},
		{"no profile", func(m *memSystem) { m.code = errorNoSuchLogonSession }, func(s *Store) error {
			return s.Put(ctx, keyAttrs("a", "k"), "l", nil)
		}, "Store.Put.SecureStorageUnavailable", map[string]any{"code": errorNoSuchLogonSession}},
		{"a refused read", func(m *memSystem) { m.code = 5 }, func(s *Store) error {
			_, _, err := s.Get(ctx, keyAttrs("a", "k"))
			return err
		}, "Store.Get.SecureStorageFailed", map[string]any{"function": "CredReadW", "code": 5}},
		{"a refused list", func(m *memSystem) { m.code = 5 }, func(s *Store) error {
			_, err := s.Search(ctx, map[string]string{"application": "a"})
			return err
		}, "Store.Search.SecureStorageFailed", map[string]any{"function": "CredEnumerateW"}},
		{"a refused delete", func(m *memSystem) { m.code = 5 }, func(s *Store) error {
			return s.Delete(ctx, keyAttrs("a", "k"))
		}, "Store.Delete.SecureStorageFailed", map[string]any{"function": "CredDeleteW"}},
		{"a refused delete of a search", func(m *memSystem) { m.code = 5 }, func(s *Store) error {
			return s.Delete(ctx, map[string]string{"application": "a"})
		}, "Store.Delete->Store.Search.SecureStorageFailed", nil},
		{"advapi32 missing", func(m *memSystem) { m.broken = true }, func(s *Store) error {
			return s.Put(ctx, keyAttrs("a", "k"), "l", []byte("hunter2"))
		}, "Store.Put.SecureStorageUnavailable", map[string]any{"platform": "windows"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sys := newMemSystem()
			if tt.setup != nil {
				tt.setup(sys)
			}
			err := tt.call(NewWithSystem(sys))
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T %v", err, err)
			}
			if !appErr.HasRoute(tt.wantRoute) {
				t.Errorf("route %s, want %s", appErr.Route(), tt.wantRoute)
			}
			for k, v := range tt.wantMeta {
				if appErr.Metadata[k] != v {
					t.Errorf("metadata %s = %v, want %v (%v)", k, appErr.Metadata[k], v, appErr.Metadata)
				}
			}
			if strings.Contains(appErr.Error(), "hunter2") {
				t.Errorf("the error has the value: %v", appErr)
			}
		})
	}
	if (&Store{}).Platform() != "windows" {
		t.Error("Platform")
	}
	var _ platform.Secrets = NewWithSystem(newMemSystem())
}
