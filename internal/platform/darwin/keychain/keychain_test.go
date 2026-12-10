package keychain

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
)

// memSystem is a Keychain in memory: the service and the account are an item's key, as in Keychain Services.
type memSystem struct {
	items  []Item
	data   map[[2]string][]byte
	status int32 // when not zero, every call answers it
}

func newMem() *memSystem { return &memSystem{data: map[[2]string][]byte{}} }

func matches(it, q Item) bool {
	return (q.Service == "" || it.Service == q.Service) && (q.Account == "" || it.Account == q.Account) &&
		(q.Generic == "" || it.Generic == q.Generic)
}

func (m *memSystem) Find(q Item) ([]Item, int32) {
	if m.status != 0 {
		return nil, m.status
	}
	var out []Item
	for _, it := range m.items {
		if matches(it, q) {
			out = append(out, it)
		}
	}
	if len(out) == 0 {
		return nil, StatusItemNotFound
	}
	return out, StatusSuccess
}

func (m *memSystem) Get(q Item) ([]byte, int32) {
	if m.status != 0 {
		return nil, m.status
	}
	for _, it := range m.items {
		if matches(it, q) {
			return slices.Clone(m.data[[2]string{it.Service, it.Account}]), StatusSuccess
		}
	}
	return nil, StatusItemNotFound
}

func (m *memSystem) Add(it Item, secret []byte) int32 {
	if m.status != 0 {
		return m.status
	}
	for _, old := range m.items {
		if old.Service == it.Service && old.Account == it.Account {
			return StatusDuplicateItem
		}
	}
	m.items = append(m.items, it)
	m.data[[2]string{it.Service, it.Account}] = slices.Clone(secret)
	return StatusSuccess
}

func (m *memSystem) Update(q Item, label string, secret []byte) int32 {
	if m.status != 0 {
		return m.status
	}
	n := 0
	for i, it := range m.items {
		if matches(it, q) {
			m.items[i].Label = label
			m.data[[2]string{it.Service, it.Account}] = slices.Clone(secret)
			n++
		}
	}
	if n == 0 {
		return StatusItemNotFound
	}
	return StatusSuccess
}

func (m *memSystem) Delete(q Item) int32 {
	if m.status != 0 {
		return m.status
	}
	n := len(m.items)
	m.items = slices.DeleteFunc(m.items, func(it Item) bool { return matches(it, q) })
	if len(m.items) == n {
		return StatusItemNotFound
	}
	return StatusSuccess
}

func value(app, key string) map[string]string {
	return map[string]string{attrApplication: app, attrKey: key}
}

func credential(app, service, user string) map[string]string {
	return map[string]string{attrApplication: app, attrService: service, attrUsername: user}
}

func TestPutGetSearchDelete(t *testing.T) {
	ctx := context.Background()
	sys := newMem()
	s := NewWithSystem("macos", sys)
	if s.Platform() != "macos" {
		t.Errorf("Platform() = %q", s.Platform())
	}
	for _, p := range []struct {
		attrs  map[string]string
		label  string
		secret string
	}{
		{value("app", "token"), "app: token", "t0k3n"},
		{credential("app", "mail", "ada"), "mail (ada)", "pa55"},
		{credential("app", "mail", "bob"), "mail (bob)", "b0b"},
		{credential("app", "chat", "ada"), "chat (ada)", "c"},
		{value("other", "token"), "other: token", "theirs"},
	} {
		if err := s.Put(ctx, p.attrs, p.label, []byte(p.secret)); err != nil {
			t.Fatalf("Put %v: %v", p.attrs, err)
		}
	}
	// The items are those of Keychain Services: a value's service is the app, a credential's its service.
	want := []Item{
		{Service: "app", Account: "token", Generic: "app", Label: "app: token"},
		{Service: "mail", Account: "ada", Generic: "app", Label: "mail (ada)"},
		{Service: "mail", Account: "bob", Generic: "app", Label: "mail (bob)"},
		{Service: "chat", Account: "ada", Generic: "app", Label: "chat (ada)"},
		{Service: "other", Account: "token", Generic: "other", Label: "other: token"},
	}
	if !slices.Equal(sys.items, want) {
		t.Errorf("the items are %v, want %v", sys.items, want)
	}
	if err := s.Put(ctx, value("app", "token"), "app: token", []byte("new")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		attrs map[string]string
		want  string
		found bool
	}{
		{value("app", "token"), "new", true},
		{credential("app", "mail", "ada"), "pa55", true},
		{value("app", "none"), "", false},
		{credential("app", "mail", "eve"), "", false},
		{value("other", "token"), "theirs", true},
	} {
		got, found, err := s.Get(ctx, c.attrs)
		if err != nil || found != c.found || string(got) != c.want {
			t.Errorf("Get %v = %q, %v, %v; want %q, %v", c.attrs, got, found, err, c.want, c.found)
		}
	}
	for _, c := range []struct {
		attrs map[string]string
		want  []map[string]string
	}{
		{map[string]string{attrApplication: "app"}, []map[string]string{value("app", "token"), credential("app", "mail", "ada"),
			credential("app", "mail", "bob"), credential("app", "chat", "ada")}},
		{map[string]string{attrApplication: "app", attrService: "mail"}, []map[string]string{credential("app", "mail", "ada"),
			credential("app", "mail", "bob")}},
		{value("app", "token"), []map[string]string{value("app", "token")}},
		{map[string]string{attrApplication: "nobody"}, nil},
	} {
		got, err := s.Search(ctx, c.attrs)
		if err != nil || !slices.EqualFunc(got, c.want, maps.Equal) {
			t.Errorf("Search %v = %v, %v; want %v", c.attrs, got, err, c.want)
		}
	}
	if err := s.Delete(ctx, map[string]string{attrApplication: "app", attrService: "mail"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, value("app", "none")); err != nil {
		t.Errorf("deleting nothing: %v", err)
	}
	got, err := s.Search(ctx, map[string]string{attrApplication: "app"})
	if err != nil || !slices.EqualFunc(got, []map[string]string{value("app", "token"), credential("app", "chat", "ada")}, maps.Equal) {
		t.Errorf("after the delete: %v, %v", got, err)
	}
	if err := s.Delete(ctx, map[string]string{attrApplication: "app"}); err != nil {
		t.Fatal(err)
	}
	if want := []Item{{Service: "other", Account: "token", Generic: "other", Label: "other: token"}}; !slices.Equal(sys.items, want) {
		t.Errorf("after deleting the app's items: %v, want only the other app's", sys.items)
	}
}

// An item of another program with the same service and account is not the app's: it is not found, and a write is refused.
func TestAnotherProgramsItem(t *testing.T) {
	ctx := context.Background()
	sys := newMem()
	sys.items = []Item{{Service: "mail", Account: "ada"}}
	sys.data[[2]string{"mail", "ada"}] = []byte("theirs")
	s := NewWithSystem("macos", sys)
	if _, found, err := s.Get(ctx, credential("app", "mail", "ada")); found || err != nil {
		t.Errorf("Get found %v, %v", found, err)
	}
	if got, err := s.Search(ctx, map[string]string{attrApplication: "app", attrService: "mail"}); len(got) != 0 || err != nil {
		t.Errorf("Search = %v, %v", got, err)
	}
	err := s.Put(ctx, credential("app", "mail", "ada"), "mail (ada)", []byte("mine"))
	appErr, ok := errors.FromError(err)
	if !ok || !appErr.HasRoute("Store.Put.SecureStorageFailed") || appErr.Metadata["reason"] != "taken" {
		t.Errorf("Put over another program's item: %v", err)
	}
	if string(sys.data[[2]string{"mail", "ada"}]) != "theirs" {
		t.Errorf("the other program's item was changed")
	}
}

func TestErrorRoutes(t *testing.T) {
	ctx := context.Background()
	bad := map[string]string{attrApplication: "app", "other": "x"}
	for _, c := range []struct {
		name   string
		status int32
		call   func(*Store) error
		route  string
	}{
		{"search attributes", 0, func(s *Store) error { _, err := s.Search(ctx, bad); return err }, "Store.Search.SecureStorageFailed"},
		{"search a credential named after the app", 0, func(s *Store) error {
			_, err := s.Search(ctx, map[string]string{attrApplication: "app", attrService: "app"})
			return err
		}, "Store.Search.SecureStorageFailed"},
		{"get attributes", 0, func(s *Store) error {
			_, _, err := s.Get(ctx, map[string]string{attrApplication: "app"})
			return err
		}, "Store.Get.SecureStorageFailed"},
		{"put attributes", 0, func(s *Store) error { return s.Put(ctx, credential("app", "app", "ada"), "", nil) }, "Store.Put.SecureStorageFailed"},
		{"delete attributes", 0, func(s *Store) error { return s.Delete(ctx, bad) }, "Store.Delete.SecureStorageFailed"},
		{"search locked", StatusInteractionNotAllowed, func(s *Store) error {
			_, err := s.Search(ctx, map[string]string{attrApplication: "app"})
			return err
		}, "Store.Search.SecureStorageLocked"},
		{"search no keychain", StatusMissingEntitlement, func(s *Store) error {
			_, err := s.Search(ctx, map[string]string{attrApplication: "app"})
			return err
		}, "Store.Search.SecureStorageUnavailable"},
		{"search failed", -50, func(s *Store) error {
			_, err := s.Search(ctx, map[string]string{attrApplication: "app"})
			return err
		}, "Store.Search.SecureStorageFailed"},
		{"get canceled", StatusUserCanceled, func(s *Store) error { _, _, err := s.Get(ctx, value("app", "k")); return err }, "Store.Get.SecureStorageLocked"},
		{"get no keychain", StatusNotAvailable, func(s *Store) error { _, _, err := s.Get(ctx, value("app", "k")); return err }, "Store.Get.SecureStorageUnavailable"},
		{"get failed", -50, func(s *Store) error { _, _, err := s.Get(ctx, value("app", "k")); return err }, "Store.Get.SecureStorageFailed"},
		{"put locked", StatusAuthFailed, func(s *Store) error { return s.Put(ctx, value("app", "k"), "", nil) }, "Store.Put.SecureStorageLocked"},
		{"put no keychain", StatusNoSuchKeychain, func(s *Store) error { return s.Put(ctx, value("app", "k"), "", nil) }, "Store.Put.SecureStorageUnavailable"},
		{"put failed", -50, func(s *Store) error { return s.Put(ctx, value("app", "k"), "", nil) }, "Store.Put.SecureStorageFailed"},
		{"delete locked", StatusInteractionNotAllowed, func(s *Store) error { return s.Delete(ctx, value("app", "k")) }, "Store.Delete.SecureStorageLocked"},
		{"delete no keychain", StatusMissingEntitlement, func(s *Store) error { return s.Delete(ctx, value("app", "k")) }, "Store.Delete.SecureStorageUnavailable"},
		{"delete failed", -50, func(s *Store) error { return s.Delete(ctx, value("app", "k")) }, "Store.Delete.SecureStorageFailed"},
		{"delete by the app, search failed", -50, func(s *Store) error {
			return s.Delete(ctx, map[string]string{attrApplication: "app"})
		}, "Store.Delete->Store.Search.SecureStorageFailed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sys := newMem()
			sys.status = c.status
			err := c.call(NewWithSystem("ios", sys))
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(c.route) {
				t.Errorf("unexpected failure path: %s, want %s", appErr.Route(), c.route)
			}
			if appErr.Metadata["platform"] != "ios" {
				t.Errorf("platform = %v", appErr.Metadata["platform"])
			}
		})
	}
}
