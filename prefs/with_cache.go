package prefs

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/widgets"
)

// SharedPreferencesWithCacheOptions are the options of WithCache.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCacheOptions
type SharedPreferencesWithCacheOptions struct {
	// AllowList is the only keys that the cache reads and writes. nil allows every key. Asking for a key that it does not allow is a
	// programmer error, and panics with the tag PrefsKeyNotAllowed.
	AllowList []string
}

// SharedPreferencesWithCache reads the settings once and answers from memory; each write updates the memory at once and then the
// store. It does not see what another process writes until ReloadCache. Get it with WithCache. Its methods are safe for concurrent
// use.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache
type SharedPreferencesWithCache struct {
	async *SharedPreferencesAsync
	opts  SharedPreferencesWithCacheOptions

	mu    sync.Mutex
	cache map[string]any
}

// WithCache reads the settings of the app of the context into memory. It fails as the store fails (PrefsUnavailable, PrefsCorrupt).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.create
func WithCache(ctx context.Context, bc widgets.BuildContext, opts SharedPreferencesWithCacheOptions) (*SharedPreferencesWithCache, error) {
	return newWithCache(ctx, storeOf(widgets.WidgetsBindingOf(bc)), opts)
}

// WithCacheForApp is WithCache for an app with the application ID, for code that has no BuildContext.
//
// shared_preferences: no counterpart
func WithCacheForApp(ctx context.Context, appID string, opts SharedPreferencesWithCacheOptions) (*SharedPreferencesWithCache, error) {
	return newWithCache(ctx, engine.PrefsFor(appID), opts)
}

func newWithCache(ctx context.Context, store platform.Prefs, opts SharedPreferencesWithCacheOptions) (*SharedPreferencesWithCache, error) {
	c := &SharedPreferencesWithCache{async: &SharedPreferencesAsync{store: store}, opts: opts}
	if err := c.ReloadCache(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// ReloadCache reads the settings again, with what another process wrote.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.reloadCache
func (c *SharedPreferencesWithCache) ReloadCache(ctx context.Context) error {
	m, err := c.async.GetAll(ctx, FilterOpts{AllowList: c.opts.AllowList})
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.cache = m
	c.mu.Unlock()
	return nil
}

// check panics when the cache does not allow the key.
func (c *SharedPreferencesWithCache) check(key string) {
	if c.opts.AllowList != nil && !slices.Contains(c.opts.AllowList, key) {
		panic(errors.New(TagPrefsKeyNotAllowed, "the key is not in the allow list of the cache", "key", key))
	}
}

// ContainsKey says whether the key has a value.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.containsKey
func (c *SharedPreferencesWithCache) ContainsKey(key string) bool {
	c.check(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.cache[key]
	return ok
}

// Keys returns the keys of the settings in the cache, in order.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.keys
func (c *SharedPreferencesWithCache) Keys() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Sorted(maps.Keys(c.cache))
}

// Get returns the value of the key: a bool, an int64, a float64, a string or a []string (a copy); ok is false when there is none.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.get
func (c *SharedPreferencesWithCache) Get(key string) (any, bool) {
	c.check(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.cache[key]
	if l, isList := v.([]string); isList {
		return append([]string{}, l...), true
	}
	return v, ok
}

// GetBool returns the boolean of the key; ok is false when the key has none (no value, or a value of another type).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.getBool
func (c *SharedPreferencesWithCache) GetBool(key string) (value, ok bool) {
	v, _ := c.Get(key)
	return asBool(v)
}

// GetInt returns the integer of the key; ok is false when the key has none (no value, or a value of another type).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.getInt
func (c *SharedPreferencesWithCache) GetInt(key string) (int64, bool) {
	v, _ := c.Get(key)
	return asInt(v)
}

// GetDouble returns the double of the key, an integer read as a double; ok is false when the key has none.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.getDouble
func (c *SharedPreferencesWithCache) GetDouble(key string) (float64, bool) {
	v, _ := c.Get(key)
	return asDouble(v)
}

// GetString returns the string of the key; ok is false when the key has none.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.getString
func (c *SharedPreferencesWithCache) GetString(key string) (string, bool) {
	v, _ := c.Get(key)
	s, ok := v.(string)
	return s, ok
}

// GetStringList returns a copy of the list of strings of the key; ok is false when the key has none.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.getStringList
func (c *SharedPreferencesWithCache) GetStringList(key string) ([]string, bool) {
	v, _ := c.Get(key)
	return asStringList(v)
}

// set puts the value in the cache and writes it.
func (c *SharedPreferencesWithCache) set(ctx context.Context, key string, value any) error {
	c.check(key)
	c.mu.Lock()
	c.cache[key] = value
	c.mu.Unlock()
	return c.async.store.Set(ctx, Prefix+key, value)
}

// SetBool writes a boolean.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.setBool
func (c *SharedPreferencesWithCache) SetBool(ctx context.Context, key string, value bool) error {
	return c.set(ctx, key, value)
}

// SetInt writes an integer.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.setInt
func (c *SharedPreferencesWithCache) SetInt(ctx context.Context, key string, value int64) error {
	return c.set(ctx, key, value)
}

// SetDouble writes a double.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.setDouble
func (c *SharedPreferencesWithCache) SetDouble(ctx context.Context, key string, value float64) error {
	return c.set(ctx, key, value)
}

// SetString writes a string.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.setString
func (c *SharedPreferencesWithCache) SetString(ctx context.Context, key, value string) error {
	return c.set(ctx, key, value)
}

// SetStringList writes a list of strings (a copy of it).
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.setStringList
func (c *SharedPreferencesWithCache) SetStringList(ctx context.Context, key string, value []string) error {
	return c.set(ctx, key, append([]string{}, value...))
}

// Remove removes the value of the key.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.remove
func (c *SharedPreferencesWithCache) Remove(ctx context.Context, key string) error {
	c.check(key)
	c.mu.Lock()
	delete(c.cache, key)
	c.mu.Unlock()
	return c.async.Remove(ctx, key)
}

// Clear removes every setting that the cache allows.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_async.dart SharedPreferencesWithCache.clear
func (c *SharedPreferencesWithCache) Clear(ctx context.Context) error {
	c.mu.Lock()
	c.cache = map[string]any{}
	c.mu.Unlock()
	return c.async.Clear(ctx, FilterOpts{AllowList: c.opts.AllowList})
}

// TagPrefsKeyNotAllowed is the tag of the panic of a SharedPreferencesWithCache asked for a key that its allow list does not have
// (the metadata "key"): a programmer error, as Flutter's ArgumentError.
//
// shared_preferences: no counterpart (SharedPreferencesWithCache throws ArgumentError)
const TagPrefsKeyNotAllowed = "PrefsKeyNotAllowed"
