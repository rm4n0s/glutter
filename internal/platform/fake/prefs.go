package fake

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// Prefs is the settings store of the fake platform (step 80.2): the stored keys and their values in memory, as package prefs writes
// them. A test can fill it before the app reads it, and make it unavailable.
//
// Flutter: no counterpart (shared_preferences_platform_interface InMemorySharedPreferencesAsync)
type Prefs struct {
	mu          sync.Mutex
	values      map[string]any
	unavailable bool
}

var _ platform.Prefs = (*Prefs)(nil)

// NewPrefs makes an empty store.
//
// Flutter: no counterpart
func NewPrefs() *Prefs { return &Prefs{values: map[string]any{}} }

// Platform implements platform.Prefs: "test".
func (p *Prefs) Platform() string { return "test" }

// Replace puts these values, by their stored keys, in the place of every value of the store.
//
// Flutter: no counterpart
func (p *Prefs) Replace(values map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.values = map[string]any{}
	for k, v := range values {
		p.values[k] = copyValue(v)
	}
}

// Values returns a copy of the values of the store by their stored keys.
//
// Flutter: no counterpart
func (p *Prefs) Values() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]any, len(p.values))
	for k, v := range p.values {
		out[k] = copyValue(v)
	}
	return out
}

// SetUnavailable makes every call fail with PrefsUnavailable, or work again.
//
// Flutter: no counterpart
func (p *Prefs) SetUnavailable(unavailable bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.unavailable = unavailable
}

// All implements platform.Prefs.
func (p *Prefs) All(context.Context) (map[string]any, error) {
	p.mu.Lock()
	unavailable := p.unavailable
	p.mu.Unlock()
	if unavailable {
		return nil, errors.New(platform.TagPrefsUnavailable, "the test made the store unavailable", "platform", "test")
	}
	return p.Values(), nil
}

// Set implements platform.Prefs.
func (p *Prefs) Set(_ context.Context, key string, value any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unavailable {
		return errors.New(platform.TagPrefsUnavailable, "the test made the store unavailable", "platform", "test", "key", key)
	}
	p.values[key] = copyValue(value)
	return nil
}

// Remove implements platform.Prefs.
func (p *Prefs) Remove(_ context.Context, keys []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unavailable {
		return errors.New(platform.TagPrefsUnavailable, "the test made the store unavailable", "platform", "test")
	}
	for _, k := range keys {
		delete(p.values, k)
	}
	return nil
}

// Keys returns the stored keys in order.
//
// Flutter: no counterpart
func (p *Prefs) Keys() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Sorted(maps.Keys(p.values))
}

func copyValue(v any) any {
	if l, ok := v.([]string); ok {
		return append([]string{}, l...)
	}
	return v
}
