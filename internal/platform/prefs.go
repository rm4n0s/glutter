package platform

import (
	"context"

	"github.com/rm4n0s/errors"
)

// PrefsKeyPrefix is put before every key in a settings store, as shared_preferences' SharedPreferences class does.
//
// Flutter: no counterpart (shared_preferences/lib/src/shared_preferences_legacy.dart SharedPreferences._prefix)
const PrefsKeyPrefix = "flutter."

// Prefs is the settings store of a platform (step 80.2): the store that Flutter's shared_preferences plugin of that platform keeps
// (a JSON file on Linux and Windows, Android's SharedPreferences, the browser's localStorage), by the keys it stores, which package
// prefs prefixes with "flutter.". The values are bool, int64, float64, string and []string. Its methods may be called from any
// goroutine, and they may block.
//
// Flutter: no counterpart (shared_preferences_platform_interface SharedPreferencesStorePlatform)
type Prefs interface {
	// Platform names the platform in the metadata of the errors: "linux", "windows", "android", "macos", "ios" or "web".
	Platform() string
	// All returns every value of the store by its stored key. A value of a type that is not one of the five is left out.
	All(ctx context.Context) (map[string]any, error)
	// Set writes one value, of one of the five types.
	Set(ctx context.Context, key string, value any) error
	// Remove removes the keys; a key that is not there is no error.
	Remove(ctx context.Context, keys []string) error
}

// PrefsHost is implemented by the host of the dispatcher (the engine) and found through ui.PlatformDispatcher.HostAs: it gives the
// settings store of the app that runs.
//
// Flutter: no counterpart
type PrefsHost interface {
	// Prefs returns the settings store of the app.
	Prefs() Prefs
}

// UnavailablePrefs is the Prefs of a platform that has no settings store yet: every call fails with PrefsUnavailable.
//
// Flutter: no counterpart
type UnavailablePrefs struct {
	// Name names the platform, as Prefs.Platform does.
	Name string
}

// Platform implements Prefs.
func (u UnavailablePrefs) Platform() string { return u.Name }

// All implements Prefs: it fails with PrefsUnavailable.
func (u UnavailablePrefs) All(context.Context) (map[string]any, error) {
	return nil, errors.New(TagPrefsUnavailable, "the platform has no settings store", "platform", u.Name)
}

// Set implements Prefs: it fails with PrefsUnavailable.
func (u UnavailablePrefs) Set(_ context.Context, key string, _ any) error {
	return errors.New(TagPrefsUnavailable, "the platform has no settings store", "platform", u.Name, "key", key)
}

// Remove implements Prefs: it fails with PrefsUnavailable.
func (u UnavailablePrefs) Remove(context.Context, []string) error {
	return errors.New(TagPrefsUnavailable, "the platform has no settings store", "platform", u.Name)
}

// The tags of the errors a Prefs store returns.
const (
	// TagPrefsUnavailable is the tag of the error of a store that cannot be used (the metadata "platform"): a browser that refuses
	// its localStorage (private mode, a full quota), a settings file that cannot be read (its permissions), a platform without a
	// store.
	//
	// Flutter: no counterpart
	TagPrefsUnavailable = "PrefsUnavailable"
	// TagPrefsCorrupt is the tag of the error of a settings file that cannot be read as settings (the metadata "path"); the next
	// write replaces it.
	//
	// Flutter: no counterpart
	TagPrefsCorrupt = "PrefsCorrupt"
	// TagPrefsWriteFailed is the tag of the error of a value that cannot be written (the metadata "key", and "path" for a file).
	//
	// Flutter: no counterpart
	TagPrefsWriteFailed = "PrefsWriteFailed"
)
