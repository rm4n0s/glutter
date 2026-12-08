package gluttertest

import (
	"strings"

	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
)

// TestPrefs is the settings store of the test platform (step 80.2): package prefs reads and writes it in memory, and a test fills it
// before the app starts, reads what the app wrote, or makes it unavailable.
//
// Flutter: no counterpart (shared_preferences_platform_interface InMemorySharedPreferencesAsync)
type TestPrefs struct {
	p *fake.Prefs
}

// Prefs returns the settings store of the tester.
//
// Flutter: no counterpart
func (t *Tester) Prefs() *TestPrefs { return &TestPrefs{p: t.prefsvc} }

// SetMockInitialValues puts these settings in the place of every setting of the store, by their keys as the app uses them (without
// "flutter."); each value is a bool, an int64 (or an int), a float64, a string or a []string.
//
// shared_preferences: shared_preferences/lib/src/shared_preferences_legacy.dart SharedPreferences.setMockInitialValues
func (p *TestPrefs) SetMockInitialValues(values map[string]any) {
	stored := make(map[string]any, len(values))
	for k, v := range values {
		if i, ok := v.(int); ok {
			v = int64(i)
		}
		if !strings.HasPrefix(k, platform.PrefsKeyPrefix) {
			k = platform.PrefsKeyPrefix + k
		}
		stored[k] = v
	}
	p.p.Replace(stored)
}

// Values returns the settings of the store by their keys as the app uses them (without "flutter.").
//
// Flutter: no counterpart
func (p *TestPrefs) Values() map[string]any {
	out := map[string]any{}
	for k, v := range p.p.Values() {
		if key, ok := strings.CutPrefix(k, platform.PrefsKeyPrefix); ok {
			out[key] = v
		}
	}
	return out
}

// SetUnavailable makes every call of the app fail with PrefsUnavailable, as a browser in private mode, or work again.
//
// Flutter: no counterpart
func (p *TestPrefs) SetUnavailable(unavailable bool) { p.p.SetUnavailable(unavailable) }
