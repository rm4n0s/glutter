//go:build darwin

package userdefaults

import (
	"github.com/ebitengine/purego/objc"
	"github.com/rm4n0s/glutter/internal/platform/darwin/cf"
	"github.com/rm4n0s/glutter/internal/platform/darwin/objcx"
)

// New returns the settings store of the app with the application ID on this Mac or iPhone; platformName is "macos" or "ios".
//
// shared_preferences: shared_preferences_foundation/darwin/shared_preferences_foundation/Sources/shared_preferences_foundation/SharedPreferencesPlugin.swift SharedPreferencesPlugin
func New(appID, platformName string) *Store { return NewWithSystem(appID, platformName, realSystem{}) }

// realSystem is System over Foundation. NSUserDefaults may be used from any thread.
type realSystem struct{}

func (realSystem) BundleID() string {
	var id string
	objcx.WithPool(func() {
		bundle := objc.ID(objcx.MustClass("NSBundle")).Send(objcx.Sel("mainBundle"))
		if bundle != 0 {
			id = objcx.String(bundle.Send(objcx.Sel("bundleIdentifier")))
		}
	})
	return id
}

func (realSystem) ProcessName() string {
	var name string
	objcx.WithPool(func() {
		info := objc.ID(objcx.MustClass("NSProcessInfo")).Send(objcx.Sel("processInfo"))
		name = objcx.String(info.Send(objcx.Sel("processName")))
	})
	return name
}

func (realSystem) Defaults(suite string) (Defaults, bool) {
	if suite == "" {
		return defaults{suite: ""}, true
	}
	ok := false
	objcx.WithPool(func() {
		d := openDefaults(suite)
		ok = d != 0
		objcx.Release(d)
	})
	return defaults{suite: suite}, ok
}

// openDefaults returns the NSUserDefaults of the suite (+1: release it), or the standard one (+1 as well) for "". 0 when Foundation
// refuses the suite.
func openDefaults(suite string) objc.ID {
	cls := objc.ID(objcx.MustClass("NSUserDefaults"))
	if suite == "" {
		return objcx.Retain(cls.Send(objcx.Sel("standardUserDefaults")))
	}
	name := objcx.NewString(suite)
	defer objcx.Release(name)
	return cls.Send(objcx.Sel("alloc")).Send(objcx.Sel("initWithSuiteName:"), name)
}

// defaults is Defaults over the NSUserDefaults of a suite, opened at each call: NSUserDefaults keeps one copy of a suite's values
// for the process, so opening it again is cheap.
type defaults struct{ suite string }

func (d defaults) PersistentDomain(name string) map[string]any {
	var out map[string]any
	objcx.WithPool(func() {
		ud := openDefaults(d.suite)
		if ud == 0 {
			return
		}
		defer objcx.Release(ud)
		n := objcx.NewString(name)
		defer objcx.Release(n)
		dict := ud.Send(objcx.Sel("persistentDomainForName:"), n)
		if dict == 0 {
			return
		}
		keys := dict.Send(objcx.Sel("allKeys"))
		out = make(map[string]any, objcx.ArrayCount(keys))
		for i := range objcx.ArrayCount(keys) {
			k := objcx.ArrayAt(keys, i)
			if !isKind(k, "NSString") {
				continue
			}
			if v, ok := goValue(dict.Send(objcx.Sel("objectForKey:"), k)); ok {
				out[objcx.String(k)] = v
			}
		}
	})
	return out
}

func (d defaults) Set(key string, value any) {
	objcx.WithPool(func() {
		ud := openDefaults(d.suite)
		if ud == 0 {
			return
		}
		defer objcx.Release(ud)
		obj := newObject(value)
		if obj == 0 {
			return
		}
		defer objcx.Release(obj)
		k := objcx.NewString(key)
		defer objcx.Release(k)
		ud.Send(objcx.Sel("setObject:forKey:"), obj, k)
	})
}

func (d defaults) Remove(key string) {
	objcx.WithPool(func() {
		ud := openDefaults(d.suite)
		if ud == 0 {
			return
		}
		defer objcx.Release(ud)
		k := objcx.NewString(key)
		defer objcx.Release(k)
		ud.Send(objcx.Sel("removeObjectForKey:"), k)
	})
}

// newObject makes the Foundation object of a value of one of the five types (+1: release it), as the plugin's UserDefaults.set
// stores it; 0 for another type.
func newObject(value any) objc.ID {
	switch v := value.(type) {
	case bool:
		return objcx.NewNumberBool(v)
	case int64:
		return objcx.NewNumberInt(v)
	case float64:
		return objcx.NewNumberFloat(v)
	case string:
		return objcx.NewString(v)
	case []string:
		items := make([]objc.ID, len(v))
		for i, s := range v {
			items[i] = objcx.NewString(s)
		}
		arr := objcx.NewArray(items...)
		for _, it := range items {
			objcx.Release(it)
		}
		return arr
	}
	return 0
}

// goValue is the Go value of an object of a persistent domain: a CFBoolean is a bool, another NSNumber an int64 or a float64 by
// the type it holds, an NSString a string, an NSArray of strings a []string. ok is false for any other object.
//
// shared_preferences: shared_preferences_foundation/darwin/shared_preferences_foundation/Sources/shared_preferences_foundation/SharedPreferencesPlugin.swift SharedPreferencesPlugin.isTypeCompatible
func goValue(obj objc.ID) (any, bool) {
	switch {
	case obj == 0:
		return nil, false
	case isKind(obj, "NSString"):
		return objcx.String(obj), true
	case isKind(obj, "NSNumber"):
		switch r := cf.Ref(obj); {
		case cf.IsBoolean(r):
			return objcx.Bool(obj), true
		case cf.NumberIsFloat(r):
			return objcx.Float(obj), true
		default:
			return objcx.Int(obj), true
		}
	case isKind(obj, "NSArray"):
		n := objcx.ArrayCount(obj)
		list := make([]string, 0, n)
		for i := range n {
			it := objcx.ArrayAt(obj, i)
			if !isKind(it, "NSString") {
				return nil, false
			}
			list = append(list, objcx.String(it))
		}
		return list, true
	}
	return nil, false
}

// isKind says whether the object is an instance of the class or of a subclass of it.
func isKind(obj objc.ID, class string) bool {
	return objc.Send[bool](obj, objcx.Sel("isKindOfClass:"), objcx.MustClass(class))
}
