package userdefaults

import (
	"context"
	"maps"
	"reflect"
	"testing"

	"github.com/rm4n0s/errors"
)

// fakeDefaults is an NSUserDefaults of a test: the persistent domains by name, of which it writes the one of its suite.
type fakeDefaults struct {
	sys   *fakeSystem
	write string // the domain that Set and Remove change
}

func (d fakeDefaults) PersistentDomain(name string) map[string]any {
	if v, ok := d.sys.domains[name]; ok {
		return maps.Clone(v)
	}
	return nil
}

func (d fakeDefaults) Set(key string, value any) {
	if d.sys.domains[d.write] == nil {
		d.sys.domains[d.write] = map[string]any{}
	}
	d.sys.domains[d.write][key] = value
}

func (d fakeDefaults) Remove(key string) { delete(d.sys.domains[d.write], key) }

// fakeSystem is a Foundation of a test.
type fakeSystem struct {
	bundleID, process string
	refuse            bool
	domains           map[string]map[string]any
	suites            []string // the suites that were opened
}

func (s *fakeSystem) BundleID() string    { return s.bundleID }
func (s *fakeSystem) ProcessName() string { return s.process }

func (s *fakeSystem) Defaults(suite string) (Defaults, bool) {
	s.suites = append(s.suites, suite)
	if s.refuse {
		return nil, false
	}
	write := suite
	if suite == "" {
		write = s.bundleID
		if write == "" {
			write = s.process
		}
	}
	return fakeDefaults{sys: s, write: write}, true
}

// The domain of the settings: the bundle ID (the plugin's), else the application ID's suite, else the process name.
func TestDomain(t *testing.T) {
	tests := []struct {
		name, appID, bundleID, process string
		wantDomain, wantSuite          string
	}{
		{name: "a bundle", appID: "dev.glutter.id", bundleID: "dev.glutter.app", process: "app", wantDomain: "dev.glutter.app"},
		{name: "go run with an app ID", appID: "dev.glutter.id", process: "main", wantDomain: "dev.glutter.id", wantSuite: "dev.glutter.id"},
		{name: "go run without an app ID", process: "main", wantDomain: "main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sys := &fakeSystem{bundleID: tt.bundleID, process: tt.process, domains: map[string]map[string]any{}}
			s := NewWithSystem(tt.appID, "macos", sys)
			if s.Domain() != tt.wantDomain {
				t.Errorf("Domain() = %q, want %q", s.Domain(), tt.wantDomain)
			}
			if _, err := s.All(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(sys.suites) != 1 || sys.suites[0] != tt.wantSuite {
				t.Errorf("opened the suites %q, want %q", sys.suites, tt.wantSuite)
			}
		})
	}
}

// A value of each type is written and read back, a key is removed, and another app's domain is not read.
func TestSetAllRemove(t *testing.T) {
	ctx := context.Background()
	sys := &fakeSystem{bundleID: "dev.glutter.app", domains: map[string]map[string]any{
		"dev.glutter.app":   {"flutter.old": "x"},
		"dev.glutter.other": {"flutter.foreign": true},
	}}
	s := NewWithSystem("", "ios", sys)
	if s.Platform() != "ios" {
		t.Errorf("Platform() = %q", s.Platform())
	}
	want := map[string]any{"flutter.b": true, "flutter.i": int64(-42), "flutter.d": 1.5, "flutter.s": "Ünïcode",
		"flutter.l": []string{"a", "b c"}}
	for k, v := range want {
		if err := s.Set(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Remove(ctx, []string{"flutter.old", "flutter.missing"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("All() = %v, want %v", got, want)
	}
}

// A domain that does not exist yet has no settings, and is no error.
func TestAllOfANewApp(t *testing.T) {
	got, err := NewWithSystem("", "macos", &fakeSystem{bundleID: "dev.glutter.new", domains: map[string]map[string]any{}}).All(context.Background())
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("All() = %v, %v; want an empty map", got, err)
	}
}

// The routes of the errors: a suite that Foundation refuses, and a value of a type that is not a setting.
func TestErrorRoutes(t *testing.T) {
	ctx := context.Background()
	refused := func() *Store {
		return NewWithSystem("dev.glutter.id", "macos", &fakeSystem{refuse: true, domains: map[string]map[string]any{}})
	}
	tests := []struct {
		name  string
		call  func() error
		route string
	}{
		{name: "All refused", call: func() error { _, err := refused().All(ctx); return err }, route: "Store.All.PrefsUnavailable"},
		{name: "Set refused", call: func() error { return refused().Set(ctx, "flutter.k", true) }, route: "Store.Set.PrefsUnavailable"},
		{name: "Remove refused", call: func() error { return refused().Remove(ctx, []string{"flutter.k"}) },
			route: "Store.Remove.PrefsUnavailable"},
		{name: "a type that is not a setting", call: func() error {
			return NewWithSystem("", "macos", &fakeSystem{bundleID: "a", domains: map[string]map[string]any{}}).Set(ctx, "flutter.k", 3)
		}, route: "Store.Set.PrefsWriteFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, ok := errors.FromError(tt.call())
			if !ok {
				t.Fatal("expected *errors.Error")
			}
			if !e.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", e.Route())
			}
			if e.Metadata["platform"] != "macos" {
				t.Errorf("metadata platform = %v", e.Metadata["platform"])
			}
		})
	}
}
