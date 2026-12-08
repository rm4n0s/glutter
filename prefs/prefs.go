// Package prefs keeps the settings of an app: booleans, integers, doubles, strings and lists of strings by key (step 80.2). Its API is
// that of Flutter's shared_preferences plugin, SharedPreferencesAsync and SharedPreferencesWithCache, and the settings are kept where
// that plugin keeps them on each platform, so that an app ported from Flutter finds the settings its users already have:
//
//   - Linux and Windows: shared_preferences.json in the app's support folder (package pathprovider), a JSON object, written to a
//     temporary file and renamed over the old one, so that a crash never leaves half a file;
//   - Android: the SharedPreferences named FlutterSharedPreferences, with the encodings of shared_preferences_android;
//   - the web: the page's localStorage, each value as JSON.
//
// A key is stored with the prefix "flutter." on every platform, as the shared_preferences store that most Flutter apps use (the
// SharedPreferences class) stores it. Two processes of one app write in turn without a lock, as shared_preferences does.
//
//	p := prefs.Async(bc)
//	err := p.SetInt(ctx, "counter", 3)
//	n, ok, err := p.GetInt(ctx, "counter")
//
// Every method that takes a ctx may block (Android asks its main thread, a desktop writes a file): call it from a goroutine that is not
// the UI one, such as the work of State.GoErr.
package prefs

import (
	"context"
	"slices"
	"strings"

	"github.com/rm4n0s/glutter/internal/engine"
	intopts "github.com/rm4n0s/glutter/internal/opts"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/widgets"
)

// Prefix is put before every key in the store, as shared_preferences' SharedPreferences class does.
//
// Deviation: Flutter's SharedPreferencesAsync keeps a key as it is on Linux, Windows and the web; prefs uses the older class's keys
// everywhere, the ones that most Flutter apps have written (SPEC §12.10).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_legacy.dart SharedPreferences._prefix
const Prefix = platform.PrefsKeyPrefix

// The tags of the errors of the settings.
const (
	// TagPrefsUnavailable is the tag of the error of a store that cannot be used (the metadata "platform"): a browser that refuses
	// its localStorage (private mode, a full quota), a settings file that cannot be read (its permissions), a platform without a
	// store.
	//
	// shared_preferences: no counterpart
	TagPrefsUnavailable = platform.TagPrefsUnavailable
	// TagPrefsCorrupt is the tag of the error of a settings file that cannot be read as settings (the metadata "path"); the next
	// write replaces it.
	//
	// shared_preferences: no counterpart
	TagPrefsCorrupt = platform.TagPrefsCorrupt
	// TagPrefsWriteFailed is the tag of the error of a value that cannot be written (the metadata "key", and "path" for a file): a
	// folder that cannot be written, a double that JSON has not (NaN, an infinity).
	//
	// shared_preferences: no counterpart
	TagPrefsWriteFailed = platform.TagPrefsWriteFailed
)

// FilterOpts are the optional parameters of GetKeys, GetAll and Clear.
//
// shared_preferences: shared_preferences_platform_interface/lib/types.dart PreferencesFilters
type FilterOpts struct {
	// AllowList keeps only these keys. nil keeps every key; an empty list that is not nil keeps none.
	AllowList []string
}

type storeKey struct{}

// storeOf returns the settings store of the binding: the host's (the fake one under gluttertest), else the platform's.
func storeOf(b *widgets.WidgetsBinding) platform.Prefs {
	return b.Extension(storeKey{}, func() any {
		d := b.PlatformDispatcher()
		var host platform.PrefsHost
		if d.HostAs(&host) {
			if p := host.Prefs(); p != nil {
				return p
			}
		}
		return engine.PrefsFor(d.AppID())
	}).(platform.Prefs)
}

// SharedPreferencesAsync reads and writes the settings in the store at each call: it sees what another process of the app wrote.
// Get it with Async or AsyncForApp. Its methods are safe for concurrent use.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync
type SharedPreferencesAsync struct {
	store platform.Prefs
}

// Async returns the settings of the app of the context. Under gluttertest they are in memory (Tester.Prefs).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.SharedPreferencesAsync
func Async(bc widgets.BuildContext) *SharedPreferencesAsync {
	return &SharedPreferencesAsync{store: storeOf(widgets.WidgetsBindingOf(bc))}
}

// AsyncForApp returns the settings of an app with the application ID (RunAppOpts.AppID), for code that has no BuildContext, such as
// a program that reads its settings before it calls RunApp.
//
// shared_preferences: no counterpart
func AsyncForApp(appID string) *SharedPreferencesAsync {
	return &SharedPreferencesAsync{store: engine.PrefsFor(appID)}
}

// all returns the settings of the store by their keys without the prefix, keeping only the allowed ones.
func all(ctx context.Context, store platform.Prefs, allowList []string) (map[string]any, error) {
	stored, err := store.All(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(stored))
	for k, v := range stored {
		key, ok := strings.CutPrefix(k, Prefix)
		if !ok || (allowList != nil && !slices.Contains(allowList, key)) {
			continue
		}
		out[key] = v
	}
	return out, nil
}

// GetKeys returns the keys of the settings, in order.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.getKeys
func (p *SharedPreferencesAsync) GetKeys(ctx context.Context, opts ...FilterOpts) ([]string, error) {
	m, err := all(ctx, p.store, filter(opts))
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys, nil
}

// GetAll returns the settings by key: each value a bool, an int64, a float64, a string or a []string.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.getAll
func (p *SharedPreferencesAsync) GetAll(ctx context.Context, opts ...FilterOpts) (map[string]any, error) {
	return all(ctx, p.store, filter(opts))
}

// get returns the value of the key, or ok false when there is none.
func (p *SharedPreferencesAsync) get(ctx context.Context, key string) (any, bool, error) {
	m, err := all(ctx, p.store, []string{key})
	if err != nil {
		return nil, false, err
	}
	v, ok := m[key]
	return v, ok, nil
}

// GetBool returns the boolean of the key; ok is false when the key has none (no value, or a value of another type).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.getBool
func (p *SharedPreferencesAsync) GetBool(ctx context.Context, key string) (value, ok bool, err error) {
	v, found, err := p.get(ctx, key)
	if err != nil || !found {
		return false, false, err
	}
	value, ok = asBool(v)
	return value, ok, nil
}

// GetInt returns the integer of the key; ok is false when the key has none (no value, or a value of another type).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.getInt
func (p *SharedPreferencesAsync) GetInt(ctx context.Context, key string) (value int64, ok bool, err error) {
	v, found, err := p.get(ctx, key)
	if err != nil || !found {
		return 0, false, err
	}
	value, ok = asInt(v)
	return value, ok, nil
}

// GetDouble returns the double of the key; ok is false when the key has none (no value, or a value of another type). An integer is
// read as a double: the web's JSON writes the double 1.0 as 1.
//
// Deviation: Flutter throws a type error for a value of another type; here it is no value (SPEC §12.10).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.getDouble
func (p *SharedPreferencesAsync) GetDouble(ctx context.Context, key string) (value float64, ok bool, err error) {
	v, found, err := p.get(ctx, key)
	if err != nil || !found {
		return 0, false, err
	}
	value, ok = asDouble(v)
	return value, ok, nil
}

// GetString returns the string of the key; ok is false when the key has none (no value, or a value of another type).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.getString
func (p *SharedPreferencesAsync) GetString(ctx context.Context, key string) (value string, ok bool, err error) {
	v, found, err := p.get(ctx, key)
	if err != nil || !found {
		return "", false, err
	}
	value, ok = v.(string)
	return value, ok, nil
}

// GetStringList returns the list of strings of the key, a copy; ok is false when the key has none (no value, or a value of another
// type).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.getStringList
func (p *SharedPreferencesAsync) GetStringList(ctx context.Context, key string) (value []string, ok bool, err error) {
	v, found, err := p.get(ctx, key)
	if err != nil || !found {
		return nil, false, err
	}
	value, ok = asStringList(v)
	return value, ok, nil
}

// ContainsKey says whether the key has a value.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.containsKey
func (p *SharedPreferencesAsync) ContainsKey(ctx context.Context, key string) (bool, error) {
	_, found, err := p.get(ctx, key)
	return found, err
}

// SetBool writes a boolean.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.setBool
func (p *SharedPreferencesAsync) SetBool(ctx context.Context, key string, value bool) error {
	return p.store.Set(ctx, Prefix+key, value)
}

// SetInt writes an integer.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.setInt
func (p *SharedPreferencesAsync) SetInt(ctx context.Context, key string, value int64) error {
	return p.store.Set(ctx, Prefix+key, value)
}

// SetDouble writes a double. NaN and the infinities fail with PrefsWriteFailed where the store is JSON (the desktops, the web).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.setDouble
func (p *SharedPreferencesAsync) SetDouble(ctx context.Context, key string, value float64) error {
	return p.store.Set(ctx, Prefix+key, value)
}

// SetString writes a string.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.setString
func (p *SharedPreferencesAsync) SetString(ctx context.Context, key, value string) error {
	return p.store.Set(ctx, Prefix+key, value)
}

// SetStringList writes a list of strings (a copy of it).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.setStringList
func (p *SharedPreferencesAsync) SetStringList(ctx context.Context, key string, value []string) error {
	return p.store.Set(ctx, Prefix+key, append([]string{}, value...))
}

// Remove removes the value of the key.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.remove
func (p *SharedPreferencesAsync) Remove(ctx context.Context, key string) error {
	return p.store.Remove(ctx, []string{Prefix + key})
}

// Clear removes every setting, or only the allowed ones.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesAsync.clear
func (p *SharedPreferencesAsync) Clear(ctx context.Context, opts ...FilterOpts) error {
	m, err := all(ctx, p.store, filter(opts))
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, Prefix+k)
	}
	if len(keys) == 0 {
		return nil
	}
	slices.Sort(keys)
	return p.store.Remove(ctx, keys)
}

// filter is the allow list of the options; more than one options value panics (MultipleOptions), as for a constructor.
func filter(opts []FilterOpts) []string { return intopts.First(opts).AllowList }

func asBool(v any) (bool, bool) {
	b, ok := v.(bool)
	return b, ok
}

func asInt(v any) (int64, bool) {
	i, ok := v.(int64)
	return i, ok
}

func asDouble(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	}
	return 0, false
}

func asStringList(v any) ([]string, bool) {
	l, ok := v.([]string)
	if !ok {
		return nil, false
	}
	return append([]string{}, l...), true
}
