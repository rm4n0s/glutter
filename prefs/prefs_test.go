package prefs

import (
	"context"
	"reflect"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/internal/prefsfile"
	"github.com/rm4n0s/glutter/widgets"
)

// The values of shared_preferences_async_test.dart.
const (
	stringKey  = "testString"
	boolKey    = "testBool"
	intKey     = "testInt"
	doubleKey  = "testDouble"
	listKey    = "testList"
	testString = "hello world"
	testBool   = true
	testInt    = int64(42)
	testDouble = 3.14159
)

var testList = []string{"foo", "bar"}

// stores are the stores the cases run over: the test platform's, in memory, and the desktops' file, in a temporary folder.
var stores = []struct {
	name string
	make func(t *testing.T) platform.Prefs
}{
	{"memory", func(*testing.T) platform.Prefs { return fake.NewPrefs() }},
	{"file", func(t *testing.T) platform.Prefs { return prefsfile.New(fake.NewPaths(t.Cleanup), prefsfile.FS{}) }},
}

// setAll writes the five values of the test.
func setAll(t *testing.T, p *SharedPreferencesAsync) {
	t.Helper()
	ctx := context.Background()
	for _, err := range []error{
		p.SetString(ctx, stringKey, testString), p.SetBool(ctx, boolKey, testBool), p.SetInt(ctx, intKey, testInt),
		p.SetDouble(ctx, doubleKey, testDouble), p.SetStringList(ctx, listKey, testList),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func must[T any](t *testing.T) func(v T, ok bool, err error) T {
	return func(v T, ok bool, err error) T {
		t.Helper()
		if err != nil || !ok {
			t.Fatalf("got %v, %v, %v", v, ok, err)
		}
		return v
	}
}

// The 13 cases of the group "Async" of shared_preferences_async_test.dart, over each store.
func TestAsync(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		run  func(t *testing.T, p *SharedPreferencesAsync, store platform.Prefs)
	}{
		{"set and get String", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			if err := p.SetString(ctx, stringKey, testString); err != nil {
				t.Fatal(err)
			}
			if got := must[string](t)(p.GetString(ctx, stringKey)); got != testString {
				t.Errorf("GetString = %q", got)
			}
		}},
		{"set and get bool", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			if err := p.SetBool(ctx, boolKey, testBool); err != nil {
				t.Fatal(err)
			}
			if got := must[bool](t)(p.GetBool(ctx, boolKey)); got != testBool {
				t.Errorf("GetBool = %v", got)
			}
		}},
		{"set and get int", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			if err := p.SetInt(ctx, intKey, testInt); err != nil {
				t.Fatal(err)
			}
			if got := must[int64](t)(p.GetInt(ctx, intKey)); got != testInt {
				t.Errorf("GetInt = %v", got)
			}
		}},
		{"set and get double", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			if err := p.SetDouble(ctx, doubleKey, testDouble); err != nil {
				t.Fatal(err)
			}
			if got := must[float64](t)(p.GetDouble(ctx, doubleKey)); got != testDouble {
				t.Errorf("GetDouble = %v", got)
			}
		}},
		{"set and get StringList", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			if err := p.SetStringList(ctx, listKey, testList); err != nil {
				t.Fatal(err)
			}
			if got := must[[]string](t)(p.GetStringList(ctx, listKey)); !reflect.DeepEqual(got, testList) {
				t.Errorf("GetStringList = %q", got)
			}
		}},
		{"getAll", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			setAll(t, p)
			got, err := p.GetAll(ctx)
			want := map[string]any{stringKey: testString, boolKey: testBool, intKey: testInt, doubleKey: testDouble, listKey: testList}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("GetAll = %v, %v", got, err)
			}
		}},
		{"getAll with filter", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			setAll(t, p)
			got, err := p.GetAll(ctx, FilterOpts{AllowList: []string{stringKey, boolKey}})
			if err != nil || !reflect.DeepEqual(got, map[string]any{stringKey: testString, boolKey: testBool}) {
				t.Errorf("GetAll = %v, %v", got, err)
			}
		}},
		{"remove", func(t *testing.T, p *SharedPreferencesAsync, store platform.Prefs) {
			setAll(t, p)
			if err := p.Remove(ctx, stringKey); err != nil {
				t.Fatal(err)
			}
			if ok, err := p.ContainsKey(ctx, stringKey); ok || err != nil {
				t.Errorf("ContainsKey after Remove = %v, %v", ok, err)
			}
			if err := p.Remove(ctx, "testKey"); err != nil {
				t.Errorf("Remove of a key that is not there: %v", err)
			}
		}},
		{"getKeys", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			setAll(t, p)
			got, err := p.GetKeys(ctx)
			if err != nil || !reflect.DeepEqual(got, []string{boolKey, doubleKey, intKey, listKey, stringKey}) {
				t.Errorf("GetKeys = %v, %v", got, err)
			}
		}},
		{"getKeys with filter", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			setAll(t, p)
			got, err := p.GetKeys(ctx, FilterOpts{AllowList: []string{stringKey, boolKey}})
			if err != nil || !reflect.DeepEqual(got, []string{boolKey, stringKey}) {
				t.Errorf("GetKeys = %v, %v", got, err)
			}
		}},
		{"containsKey", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			if ok, err := p.ContainsKey(ctx, stringKey); ok || err != nil {
				t.Errorf("ContainsKey before = %v, %v", ok, err)
			}
			if err := p.SetString(ctx, stringKey, "test"); err != nil {
				t.Fatal(err)
			}
			if ok, err := p.ContainsKey(ctx, stringKey); !ok || err != nil {
				t.Errorf("ContainsKey after = %v, %v", ok, err)
			}
		}},
		{"clear", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			setAll(t, p)
			if err := p.Clear(ctx); err != nil {
				t.Fatal(err)
			}
			for _, k := range []string{stringKey, boolKey, intKey, doubleKey, listKey} {
				if ok, _ := p.ContainsKey(ctx, k); ok {
					t.Errorf("%s is still there", k)
				}
			}
		}},
		{"clear with filter", func(t *testing.T, p *SharedPreferencesAsync, _ platform.Prefs) {
			setAll(t, p)
			if err := p.Clear(ctx, FilterOpts{AllowList: []string{stringKey, boolKey}}); err != nil {
				t.Fatal(err)
			}
			got, err := p.GetKeys(ctx)
			if err != nil || !reflect.DeepEqual(got, []string{doubleKey, intKey, listKey}) {
				t.Errorf("GetKeys after Clear = %v, %v", got, err)
			}
		}},
	}
	for _, s := range stores {
		for _, c := range cases {
			t.Run(s.name+"/"+c.name, func(t *testing.T) {
				store := s.make(t)
				c.run(t, &SharedPreferencesAsync{store: store}, store)
			})
		}
	}
}

// The keys of the store have the prefix, other keys are not the app's settings, a value of another type is no value, and an integer is
// read as a double.
func TestAsyncKeysAndTypes(t *testing.T) {
	ctx := context.Background()
	for _, s := range stores {
		t.Run(s.name, func(t *testing.T) {
			store := s.make(t)
			if err := store.Set(ctx, "other.library", "not ours"); err != nil {
				t.Fatal(err)
			}
			if err := store.Set(ctx, "flutter.web.one", int64(1)); err != nil {
				t.Fatal(err)
			}
			p := &SharedPreferencesAsync{store: store}
			if err := p.SetString(ctx, "name", "Ada"); err != nil {
				t.Fatal(err)
			}
			all, err := store.All(ctx)
			if err != nil || all["flutter.name"] != "Ada" {
				t.Errorf("the store has %v, %v; want flutter.name", all, err)
			}
			keys, _ := p.GetKeys(ctx)
			if !reflect.DeepEqual(keys, []string{"name", "web.one"}) {
				t.Errorf("GetKeys = %v", keys)
			}
			if v, ok, err := p.GetInt(ctx, "name"); ok || err != nil || v != 0 {
				t.Errorf("GetInt of a string = %v, %v, %v", v, ok, err)
			}
			if v, ok, err := p.GetDouble(ctx, "web.one"); !ok || err != nil || v != 1 {
				t.Errorf("GetDouble of the int 1 = %v, %v, %v", v, ok, err)
			}
			if _, ok, err := p.GetString(ctx, "missing"); ok || err != nil {
				t.Errorf("GetString of a missing key = %v, %v", ok, err)
			}
			l := []string{"a"}
			if err := p.SetStringList(ctx, "list", l); err != nil {
				t.Fatal(err)
			}
			l[0] = "changed"
			got, _, _ := p.GetStringList(ctx, "list")
			got2, _, _ := p.GetStringList(ctx, "list")
			got[0] = "changed too"
			if got2[0] != "a" {
				t.Errorf("the list was shared: %v", got2)
			}
			if err := p.Clear(ctx, FilterOpts{AllowList: []string{}}); err != nil {
				t.Fatal(err)
			}
			if keys, _ := p.GetKeys(ctx); len(keys) != 3 {
				t.Errorf("an empty allow list cleared %v", keys)
			}
		})
	}
}

// The 10 cases of the group "withCache" and the 11 of "withCache with filter" of shared_preferences_async_test.dart, over each store.
func TestWithCache(t *testing.T) {
	ctx := context.Background()
	allow := []string{stringKey, boolKey, intKey, doubleKey, listKey}
	type tc struct {
		name string
		run  func(t *testing.T, c *SharedPreferencesWithCache, store platform.Prefs)
	}
	shared := []tc{
		{"set and get String", func(t *testing.T, c *SharedPreferencesWithCache, _ platform.Prefs) {
			if err := c.SetString(ctx, stringKey, testString); err != nil {
				t.Fatal(err)
			}
			if got, ok := c.GetString(stringKey); !ok || got != testString {
				t.Errorf("GetString = %q, %v", got, ok)
			}
		}},
		{"set and get bool", func(t *testing.T, c *SharedPreferencesWithCache, _ platform.Prefs) {
			if err := c.SetBool(ctx, boolKey, testBool); err != nil {
				t.Fatal(err)
			}
			if got, ok := c.GetBool(boolKey); !ok || got != testBool {
				t.Errorf("GetBool = %v, %v", got, ok)
			}
		}},
		{"set and get int", func(t *testing.T, c *SharedPreferencesWithCache, _ platform.Prefs) {
			if err := c.SetInt(ctx, intKey, testInt); err != nil {
				t.Fatal(err)
			}
			if got, ok := c.GetInt(intKey); !ok || got != testInt {
				t.Errorf("GetInt = %v, %v", got, ok)
			}
		}},
		{"set and get double", func(t *testing.T, c *SharedPreferencesWithCache, _ platform.Prefs) {
			if err := c.SetDouble(ctx, doubleKey, testDouble); err != nil {
				t.Fatal(err)
			}
			if got, ok := c.GetDouble(doubleKey); !ok || got != testDouble {
				t.Errorf("GetDouble = %v, %v", got, ok)
			}
		}},
		{"set and get StringList", func(t *testing.T, c *SharedPreferencesWithCache, _ platform.Prefs) {
			if err := c.SetStringList(ctx, listKey, testList); err != nil {
				t.Fatal(err)
			}
			if got, ok := c.GetStringList(listKey); !ok || !reflect.DeepEqual(got, testList) {
				t.Errorf("GetStringList = %v, %v", got, ok)
			}
		}},
		{"reloading", func(t *testing.T, c *SharedPreferencesWithCache, store platform.Prefs) {
			if err := c.SetString(ctx, stringKey, testString); err != nil {
				t.Fatal(err)
			}
			// Another writer changes the store: the cache answers the old value until it reloads.
			if err := store.Set(ctx, Prefix+stringKey, "new value"); err != nil {
				t.Fatal(err)
			}
			if got, _ := c.GetString(stringKey); got != testString {
				t.Errorf("before ReloadCache = %q", got)
			}
			if err := c.ReloadCache(ctx); err != nil {
				t.Fatal(err)
			}
			if got, _ := c.GetString(stringKey); got != "new value" {
				t.Errorf("after ReloadCache = %q", got)
			}
		}},
		{"containsKey", func(t *testing.T, c *SharedPreferencesWithCache, _ platform.Prefs) {
			if c.ContainsKey(stringKey) {
				t.Error("ContainsKey before")
			}
			if err := c.SetString(ctx, stringKey, "test"); err != nil {
				t.Fatal(err)
			}
			if !c.ContainsKey(stringKey) {
				t.Error("ContainsKey after")
			}
		}},
		{"getKeys", func(t *testing.T, c *SharedPreferencesWithCache, _ platform.Prefs) {
			for _, err := range []error{c.SetString(ctx, stringKey, testString), c.SetBool(ctx, boolKey, testBool),
				c.SetInt(ctx, intKey, testInt), c.SetDouble(ctx, doubleKey, testDouble), c.SetStringList(ctx, listKey, testList)} {
				if err != nil {
					t.Fatal(err)
				}
			}
			if got := c.Keys(); !reflect.DeepEqual(got, []string{boolKey, doubleKey, intKey, listKey, stringKey}) {
				t.Errorf("Keys = %v", got)
			}
		}},
		{"remove", func(t *testing.T, c *SharedPreferencesWithCache, store platform.Prefs) {
			if err := c.SetString(ctx, stringKey, testString); err != nil {
				t.Fatal(err)
			}
			if err := c.Remove(ctx, stringKey); err != nil {
				t.Fatal(err)
			}
			if c.ContainsKey(stringKey) {
				t.Error("the cache still has the key")
			}
			if all, _ := store.All(ctx); all[Prefix+stringKey] != nil {
				t.Error("the store still has the key")
			}
		}},
		{"clear", func(t *testing.T, c *SharedPreferencesWithCache, store platform.Prefs) {
			for _, err := range []error{c.SetString(ctx, stringKey, testString), c.SetBool(ctx, boolKey, testBool)} {
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := c.Clear(ctx); err != nil {
				t.Fatal(err)
			}
			if len(c.Keys()) != 0 {
				t.Errorf("Keys after Clear = %v", c.Keys())
			}
			if all, _ := store.All(ctx); len(all) != 0 {
				t.Errorf("the store after Clear = %v", all)
			}
		}},
	}
	for _, s := range stores {
		for _, filtered := range []bool{false, true} {
			opts := SharedPreferencesWithCacheOptions{}
			group := "withCache"
			if filtered {
				opts.AllowList = allow
				group = "withCache with filter"
			}
			for _, c := range shared {
				t.Run(s.name+"/"+group+"/"+c.name, func(t *testing.T) {
					store := s.make(t)
					cache, err := newWithCache(ctx, store, opts)
					if err != nil {
						t.Fatal(err)
					}
					c.run(t, cache, store)
				})
			}
		}
		t.Run(s.name+"/withCache with filter/throws ArgumentError if key is not included in filter", func(t *testing.T) {
			cache, err := newWithCache(ctx, s.make(t), SharedPreferencesWithCacheOptions{AllowList: allow})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				e, ok := recover().(*errors.Error)
				if !ok || e.Tag != TagPrefsKeyNotAllowed || e.Metadata["key"] != "notInFilter" ||
					!e.HasRoute("SharedPreferencesWithCache.GetString->SharedPreferencesWithCache.Get->SharedPreferencesWithCache.check.PrefsKeyNotAllowed") {
					t.Errorf("recovered %v", e)
				}
			}()
			cache.GetString("notInFilter")
		})
		t.Run(s.name+"/withCache with filter/reads only the allowed keys", func(t *testing.T) {
			store := s.make(t)
			for k, v := range map[string]any{Prefix + stringKey: "x", Prefix + "notInFilter": "y"} {
				if err := store.Set(ctx, k, v); err != nil {
					t.Fatal(err)
				}
			}
			cache, err := newWithCache(ctx, store, SharedPreferencesWithCacheOptions{AllowList: allow})
			if err != nil {
				t.Fatal(err)
			}
			if got := cache.Keys(); !reflect.DeepEqual(got, []string{stringKey}) {
				t.Errorf("Keys = %v", got)
			}
		})
	}
}

func TestErrorRoutes(t *testing.T) {
	ctx := context.Background()
	unavailable := func() platform.Prefs {
		p := fake.NewPrefs()
		p.SetUnavailable(true)
		return p
	}
	tests := []struct {
		name  string
		call  func() error
		route string
	}{
		{"a get of a store that is unavailable", func() error {
			_, _, err := (&SharedPreferencesAsync{store: unavailable()}).GetBool(ctx, "k")
			return err
		}, "SharedPreferencesAsync.GetBool->SharedPreferencesAsync.get->all->Prefs.All.PrefsUnavailable"},
		{"a set of a store that is unavailable", func() error {
			return (&SharedPreferencesAsync{store: unavailable()}).SetInt(ctx, "k", 1)
		}, "SharedPreferencesAsync.SetInt->Prefs.Set.PrefsUnavailable"},
		{"a cache of a store that is unavailable", func() error {
			_, err := newWithCache(ctx, unavailable(), SharedPreferencesWithCacheOptions{})
			return err
		}, "newWithCache->SharedPreferencesWithCache.ReloadCache->SharedPreferencesAsync.GetAll->all->Prefs.All.PrefsUnavailable"},
		{"a platform without a store", func() error {
			return (&SharedPreferencesAsync{store: platform.UnavailablePrefs{Name: "macos"}}).Remove(ctx, "k")
		}, "SharedPreferencesAsync.Remove->UnavailablePrefs.Remove.PrefsUnavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appErr, ok := errors.FromError(tt.call())
			if !ok {
				t.Fatal("expected *errors.Error")
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}

// Under gluttertest, Async and WithCache of a context use the tester's store, which a test fills with SetMockInitialValues.
func TestTheTestersStore(t *testing.T) {
	tester := gluttertest.New(t)
	tester.Prefs().SetMockInitialValues(map[string]any{"count": 3, "name": "Ada", "flutter.dark": true})
	var bc widgets.BuildContext
	tester.PumpWidget(widgets.NewBuilder(func(c widgets.BuildContext) widgets.Widget {
		bc = c
		return widgets.NewSizedBox(nil)
	}))
	ctx := context.Background()
	p := Async(bc)
	if n, ok, err := p.GetInt(ctx, "count"); n != 3 || !ok || err != nil {
		t.Errorf("GetInt = %v, %v, %v", n, ok, err)
	}
	if err := p.SetStringList(ctx, "tags", []string{"x"}); err != nil {
		t.Fatal(err)
	}
	c, err := WithCache(ctx, bc, SharedPreferencesWithCacheOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Keys(); !reflect.DeepEqual(got, []string{"count", "dark", "name", "tags"}) {
		t.Errorf("Keys = %v", got)
	}
	want := map[string]any{"count": int64(3), "name": "Ada", "dark": true, "tags": []string{"x"}}
	if got := tester.Prefs().Values(); !reflect.DeepEqual(got, want) {
		t.Errorf("the tester's store has %v, want %v", got, want)
	}
	tester.Prefs().SetUnavailable(true)
	if _, err := p.GetKeys(ctx); err == nil {
		t.Error("GetKeys of an unavailable store succeeded")
	}
}
