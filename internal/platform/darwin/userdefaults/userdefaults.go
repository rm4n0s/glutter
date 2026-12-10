// Package userdefaults is the settings store of an app on macOS and iOS where shared_preferences_foundation keeps it (step 85.1):
// NSUserDefaults, the app's persistent domain, each value as the plugin writes it (a bool, an integer and a double as NSNumbers, a
// string, a list as an NSArray of strings). The rules are plain Go over a System, so tables test them on any host;
// system_darwin.go has the calls into Foundation.
//
// Ported from shared_preferences_foundation (flutter/packages, BSD-3-Clause, darwin/shared_preferences_foundation/Sources/
// shared_preferences_foundation/SharedPreferencesPlugin.swift); changed.
package userdefaults

import (
	"context"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// Defaults is one NSUserDefaults: the standard one or a suite's.
//
// Flutter: no counterpart (shared_preferences_foundation: UserDefaults)
type Defaults interface {
	// PersistentDomain returns the values of the persistent domain of that name: a bool, an int64, a float64, a string or a
	// []string; a value of another type (data, a date, a dictionary, a list of something other than strings) is left out. A domain
	// that does not exist yet has no values.
	PersistentDomain(name string) map[string]any
	// Set writes one value of one of the five types.
	Set(key string, value any)
	// Remove removes the key; a key that is not there is nothing.
	Remove(key string)
}

// System is what the store needs of Foundation.
//
// Flutter: no counterpart
type System interface {
	// BundleID is the bundle identifier of the main bundle; "" for a program that is not in a bundle.
	BundleID() string
	// ProcessName is the name of the process (NSProcessInfo's processName), the domain of the standard NSUserDefaults of a program
	// that is not in a bundle.
	ProcessName() string
	// Defaults opens the NSUserDefaults of the suite, or the standard one when suite is ""; ok is false when Foundation refuses the
	// suite.
	Defaults(suite string) (d Defaults, ok bool)
}

// Store is the settings store of an app on macOS or iOS.
//
// shared_preferences: shared_preferences_foundation/darwin/shared_preferences_foundation/Sources/shared_preferences_foundation/SharedPreferencesPlugin.swift SharedPreferencesPlugin
type Store struct {
	platform string
	suite    string // "" for the standard NSUserDefaults
	domain   string // the persistent domain that All reads
	sys      System
}

var _ platform.Prefs = (*Store)(nil)

// NewWithSystem returns the settings store of the app with the application ID over the system; platformName is "macos" or "ios".
// An app in a bundle keeps its settings in the standard NSUserDefaults, whose persistent domain is its bundle ID, as a Flutter app
// does. A program that is not in a bundle (go run) keeps them in the suite of its application ID, and one without an ID in the
// standard NSUserDefaults of its process name.
//
// shared_preferences: shared_preferences_foundation/darwin/shared_preferences_foundation/Sources/shared_preferences_foundation/SharedPreferencesPlugin.swift SharedPreferencesPlugin.getUserDefaults
//
// Deviation: a program that is not in a bundle keeps its settings in the suite of its application ID, so that they do not depend on
// the name of the binary; a Flutter app is always in a bundle.
func NewWithSystem(appID, platformName string, sys System) *Store {
	s := &Store{platform: platformName, sys: sys}
	switch id := sys.BundleID(); {
	case id != "":
		s.domain = id
	case appID != "":
		s.suite, s.domain = appID, appID
	default:
		s.domain = sys.ProcessName()
	}
	return s
}

// Platform implements platform.Prefs.
func (s *Store) Platform() string { return s.platform }

// Domain is the persistent domain of the settings: the bundle ID, the application ID or the process name.
func (s *Store) Domain() string { return s.domain }

// All implements platform.Prefs: the values of the app's persistent domain, of the five types.
//
// shared_preferences: shared_preferences_foundation/darwin/shared_preferences_foundation/Sources/shared_preferences_foundation/SharedPreferencesPlugin.swift SharedPreferencesPlugin.getAllPrefs
func (s *Store) All(context.Context) (map[string]any, error) {
	d, ok := s.sys.Defaults(s.suite)
	if !ok {
		return nil, errors.New(platform.TagPrefsUnavailable, "NSUserDefaults refused the suite", "platform", s.platform, "suite", s.suite)
	}
	values := d.PersistentDomain(s.domain)
	if values == nil {
		values = map[string]any{}
	}
	return values, nil
}

// Set implements platform.Prefs.
//
// shared_preferences: shared_preferences_foundation/darwin/shared_preferences_foundation/Sources/shared_preferences_foundation/SharedPreferencesPlugin.swift SharedPreferencesPlugin.set
func (s *Store) Set(_ context.Context, key string, value any) error {
	switch value.(type) {
	case bool, int64, float64, string, []string:
	default:
		return errors.New(platform.TagPrefsWriteFailed, "a setting is a bool, an int64, a float64, a string or a []string", "platform",
			s.platform, "key", key)
	}
	d, ok := s.sys.Defaults(s.suite)
	if !ok {
		return errors.New(platform.TagPrefsUnavailable, "NSUserDefaults refused the suite", "platform", s.platform, "suite", s.suite,
			"key", key)
	}
	d.Set(key, value)
	return nil
}

// Remove implements platform.Prefs.
//
// shared_preferences: shared_preferences_foundation/darwin/shared_preferences_foundation/Sources/shared_preferences_foundation/SharedPreferencesPlugin.swift SharedPreferencesPlugin.remove
func (s *Store) Remove(_ context.Context, keys []string) error {
	d, ok := s.sys.Defaults(s.suite)
	if !ok {
		return errors.New(platform.TagPrefsUnavailable, "NSUserDefaults refused the suite", "platform", s.platform, "suite", s.suite)
	}
	for _, k := range keys {
		d.Remove(k)
	}
	return nil
}
