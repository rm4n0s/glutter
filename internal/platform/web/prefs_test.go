package web

import (
	"context"
	"reflect"
	"testing"

	"github.com/rm4n0s/errors"
)

// mapStorage is a localStorage of a test; refuse makes every call throw, as a browser in private mode, and full makes setItem throw, as
// a full quota.
type mapStorage struct {
	items        map[string]string
	refuse, full bool
}

type storageRefused struct{}

func (storageRefused) Error() string { return "SecurityError: The operation is insecure." }

func (m *mapStorage) keys() ([]string, error) {
	if m.refuse {
		return nil, storageRefused{}
	}
	var out []string
	for k := range m.items {
		out = append(out, k)
	}
	return out, nil
}

func (m *mapStorage) getItem(key string) (string, bool, error) {
	if m.refuse {
		return "", false, storageRefused{}
	}
	v, ok := m.items[key]
	return v, ok, nil
}

func (m *mapStorage) setItem(key, value string) error {
	if m.refuse || m.full {
		return storageRefused{}
	}
	m.items[key] = value
	return nil
}

func (m *mapStorage) removeItem(key string) error {
	if m.refuse {
		return storageRefused{}
	}
	delete(m.items, key)
	return nil
}

// The localStorage of a page where shared_preferences_web wrote (each value json.encode'd; a double that is whole is written as an
// integer by dart2js, so it reads back as one), with another library's items beside.
func TestSettingsStoreReadsWhatFlutterWrote(t *testing.T) {
	m := &mapStorage{items: map[string]string{
		"flutter.counter": "3", "flutter.ratio": "0.75", "flutter.whole": "2", "flutter.name": `"Ada"`, "flutter.dark": "true",
		"flutter.tags": `["x","y"]`, "theme": "dark", "flutter.broken": "{",
	}}
	got, err := (&SettingsStore{s: m}).All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"flutter.counter": int64(3), "flutter.ratio": 0.75, "flutter.whole": int64(2), "flutter.name": "Ada",
		"flutter.dark": true, "flutter.tags": []string{"x", "y"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("All = %#v\nwant %#v", got, want)
	}
}

func TestSettingsStoreWrites(t *testing.T) {
	m := &mapStorage{items: map[string]string{}}
	s := &SettingsStore{s: m}
	ctx := context.Background()
	for k, v := range map[string]any{"flutter.d": 1.0, "flutter.l": []string{"a"}, "flutter.s": "x"} {
		if err := s.Set(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if want := map[string]string{"flutter.d": "1.0", "flutter.l": `["a"]`, "flutter.s": `"x"`}; !reflect.DeepEqual(m.items, want) {
		t.Errorf("localStorage = %v", m.items)
	}
	if err := s.Remove(ctx, []string{"flutter.d", "missing"}); err != nil || len(m.items) != 2 {
		t.Errorf("Remove: %v %v", m.items, err)
	}
}

func TestSettingsStoreErrors(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		m     *mapStorage
		call  func(s *SettingsStore) error
		route string
	}{
		{"private mode", &mapStorage{refuse: true}, func(s *SettingsStore) error {
			_, err := s.All(ctx)
			return err
		}, "SettingsStore.All.PrefsUnavailable"},
		{"a full quota", &mapStorage{items: map[string]string{}, full: true}, func(s *SettingsStore) error {
			return s.Set(ctx, "flutter.k", "v")
		}, "SettingsStore.Set.PrefsUnavailable"},
		{"a double that JSON has not", &mapStorage{items: map[string]string{}}, func(s *SettingsStore) error {
			inf := 1e308
			return s.Set(ctx, "flutter.k", inf*10)
		}, "SettingsStore.Set.PrefsWriteFailed"},
		{"a removal refused", &mapStorage{refuse: true}, func(s *SettingsStore) error {
			return s.Remove(ctx, []string{"flutter.k"})
		}, "SettingsStore.Remove.PrefsUnavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appErr, ok := errors.FromError(tt.call(&SettingsStore{s: tt.m}))
			if !ok {
				t.Fatal("expected *errors.Error")
			}
			if !appErr.HasRoute(tt.route) || appErr.Metadata["platform"] != "web" {
				t.Errorf("unexpected failure: %s %v", appErr.Route(), appErr.Metadata)
			}
		})
	}
}
