package web

import (
	"context"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/prefsjson"
)

// storage is the page's localStorage as the settings store uses it. Its errors are the reasons that the browser refused (an exception
// of localStorage: private mode, storage turned off, a full quota), as plain errors.
type storage interface {
	keys() ([]string, error)
	getItem(key string) (value string, found bool, err error)
	setItem(key, value string) error
	removeItem(key string) error
}

// SettingsStore is the settings store of a page: its localStorage, each value as JSON, as shared_preferences_web keeps it (step 80.2). A value
// that is not JSON of a setting (another library's item) is left out.
//
// shared_preferences: shared_preferences_web/lib/shared_preferences_web.dart SharedPreferencesPlugin
type SettingsStore struct {
	s storage
}

var _ platform.Prefs = (*SettingsStore)(nil)

// Platform implements platform.Prefs.
func (p *SettingsStore) Platform() string { return "web" }

// All implements platform.Prefs. It fails with PrefsUnavailable when the browser refuses its localStorage.
//
// shared_preferences: shared_preferences_web/lib/shared_preferences_web.dart SharedPreferencesPlugin.getAllWithParameters
func (p *SettingsStore) All(context.Context) (map[string]any, error) {
	keys, err := p.s.keys()
	if err != nil {
		return nil, errors.New(platform.TagPrefsUnavailable, "the browser refuses its localStorage", "platform", "web", "reason", err.Error())
	}
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		raw, found, err := p.s.getItem(k)
		if err != nil {
			return nil, errors.New(platform.TagPrefsUnavailable, "the browser refuses its localStorage", "platform", "web",
				"reason", err.Error())
		}
		if !found {
			continue
		}
		if v, ok := prefsjson.Decode([]byte(raw)); ok {
			out[k] = v
		}
	}
	return out, nil
}

// Set implements platform.Prefs. It fails with PrefsUnavailable when the browser refuses (a full quota), and with PrefsWriteFailed for
// a double that JSON has not.
//
// shared_preferences: shared_preferences_web/lib/shared_preferences_web.dart SharedPreferencesPlugin.setValue
func (p *SettingsStore) Set(_ context.Context, key string, value any) error {
	raw, ok := prefsjson.Encode(value)
	if !ok {
		return errors.New(platform.TagPrefsWriteFailed, "JSON has no such value (NaN, an infinity, or a type that is not a setting)",
			"key", key, "platform", "web")
	}
	if err := p.s.setItem(key, string(raw)); err != nil {
		return errors.New(platform.TagPrefsUnavailable, "the browser refuses to keep the setting", "key", key, "platform", "web",
			"reason", err.Error())
	}
	return nil
}

// Remove implements platform.Prefs.
//
// shared_preferences: shared_preferences_web/lib/shared_preferences_web.dart SharedPreferencesPlugin.remove
func (p *SettingsStore) Remove(_ context.Context, keys []string) error {
	for _, k := range keys {
		if err := p.s.removeItem(k); err != nil {
			return errors.New(platform.TagPrefsUnavailable, "the browser refuses its localStorage", "key", k, "platform", "web",
				"reason", err.Error())
		}
	}
	return nil
}
