package web

import (
	"fmt"
	"syscall/js"
)

// NewPrefs returns the settings store of the page: its localStorage.
//
// shared_preferences: shared_preferences_web/lib/shared_preferences_web.dart SharedPreferencesPlugin
func NewPrefs() *SettingsStore { return &SettingsStore{s: localStorage{}} }

// localStorage is window.localStorage as the storage. Each call reads the global again: a page may lose it (storage turned off), and
// reading it can throw.
type localStorage struct{}

// call runs f with the page's localStorage and turns an exception into a refused error.
func (localStorage) call(f func(ls js.Value)) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = refused{fmt.Sprint(r)}
		}
	}()
	// Reflect.get, not Get: a browser with storage turned off throws from the getter of window.localStorage, and syscall/js catches
	// an exception only in a call (a throwing Get unwinds the program's stack and crashes it).
	ls := global().Get("Reflect").Call("get", global(), "localStorage")
	if !isObject(ls) {
		return refused{"the page has no localStorage"}
	}
	f(ls)
	return nil
}

func (s localStorage) keys() ([]string, error) {
	var out []string
	err := s.call(func(ls js.Value) {
		n := ls.Get("length").Int()
		out = make([]string, 0, n)
		for i := range n {
			if k := ls.Call("key", i); k.Type() == js.TypeString {
				out = append(out, k.String())
			}
		}
	})
	return out, err
}

func (s localStorage) getItem(key string) (string, bool, error) {
	var value string
	var found bool
	err := s.call(func(ls js.Value) {
		if v := ls.Call("getItem", key); v.Type() == js.TypeString {
			value, found = v.String(), true
		}
	})
	return value, found, err
}

func (s localStorage) setItem(key, value string) error {
	return s.call(func(ls js.Value) { ls.Call("setItem", key, value) })
}

func (s localStorage) removeItem(key string) error {
	return s.call(func(ls js.Value) { ls.Call("removeItem", key) })
}
