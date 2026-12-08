package android

import (
	"context"
	"reflect"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// The answer of Preferences.java for the values of a store that shared_preferences_android wrote (as Preferences.all turns them: a
// double from its DOUBLE_PREFIX string, a list from its JSON_LIST_PREFIX string, a BigInteger as its decimal).
func TestDecodePrefs(t *testing.T) {
	text := string(appendFields(nil,
		"flutter.flag", "b", "1",
		"flutter.count", "i", "-42",
		"flutter.ratio", "d", "3.14159",
		"flutter.whole", "d", "1.0E21",
		"flutter.name", "s", "Ada",
		"flutter.tags", "j", `["a","b"]`,
		"flutter.huge", "i", "99999999999999999999999",
		"flutter.badlist", "j", `[1]`,
		"other", "x", "?",
	))
	got, ok := decodePrefs(text)
	if !ok {
		t.Fatal("decodePrefs refused the answer")
	}
	want := map[string]any{"flutter.flag": true, "flutter.count": int64(-42), "flutter.ratio": 3.14159, "flutter.whole": 1e21,
		"flutter.name": "Ada", "flutter.tags": []string{"a", "b"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decodePrefs = %#v\nwant %#v", got, want)
	}
	if _, ok := decodePrefs(string(appendFields(nil, "k", "b"))); ok {
		t.Error("an answer of two fields was taken")
	}
	if _, ok := decodePrefs(text[:len(text)-1]); ok {
		t.Error("an answer cut short was taken")
	}
}

func TestEncodeSet(t *testing.T) {
	tests := []struct {
		value  any
		fields []string
	}{
		{true, []string{"k", "b", "1"}},
		{false, []string{"k", "b", "0"}},
		{int64(-3), []string{"k", "i", "-3"}},
		{7, []string{"k", "i", "7"}},
		{3.14159, []string{"k", "d", "3.14159"}},
		{1.0, []string{"k", "d", "1"}},
		{"hello", []string{"k", "s", "hello"}},
		{[]string{"a", `"b"`}, []string{"k", "j", `["a","\"b\""]`}},
	}
	for _, tt := range tests {
		text, ok := encodeSet("k", tt.value)
		if !ok {
			t.Errorf("encodeSet(%#v) refused", tt.value)
			continue
		}
		if got, _ := splitFields(text); !reflect.DeepEqual(got, tt.fields) {
			t.Errorf("encodeSet(%#v) = %q, want %q", tt.value, got, tt.fields)
		}
	}
	for _, v := range []any{prefsListPrefix + "x", prefsDoublePrefix + "1", prefsBigIntegerPrefix, uint8(1), nil} {
		if _, ok := encodeSet("k", v); ok {
			t.Errorf("encodeSet(%#v) is ok, want refused", v)
		}
	}
}

// prefsCall runs fn while the test plays the main thread: it answers the first command with the code and the text.
func prefsCall(t *testing.T, code int, answer string, fn func(p *Prefs) error) (command, error) {
	t.Helper()
	b, h := newBridge(), newFakeHost()
	got := make(chan error, 1)
	go func() { got <- fn(&Prefs{b: b, h: h}) }()
	c := answerFirst(t, b, h, code, answer)
	return c, <-got
}

func TestPrefsOperations(t *testing.T) {
	ctx := context.Background()
	var all map[string]any
	c, err := prefsCall(t, answerOK, string(appendFields(nil, "flutter.n", "i", "5")), func(p *Prefs) error {
		var err error
		all, err = p.All(ctx)
		return err
	})
	if err != nil || c.Op != opPrefsAll || !reflect.DeepEqual(all, map[string]any{"flutter.n": int64(5)}) {
		t.Errorf("All: %+v %v %v", c, all, err)
	}
	c, err = prefsCall(t, answerOK, "", func(p *Prefs) error { return p.Set(ctx, "flutter.d", 0.5) })
	if f, _ := splitFields(c.S); err != nil || c.Op != opPrefsSet || !reflect.DeepEqual(f, []string{"flutter.d", "d", "0.5"}) {
		t.Errorf("Set: %+v %v", c, err)
	}
	c, err = prefsCall(t, answerOK, "", func(p *Prefs) error { return p.Remove(ctx, []string{"flutter.a", "flutter.b"}) })
	if f, _ := splitFields(c.S); err != nil || c.Op != opPrefsRemove || !reflect.DeepEqual(f, []string{"flutter.a", "flutter.b"}) {
		t.Errorf("Remove: %+v %v", c, err)
	}
}

func TestPrefsErrors(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string
		code   int
		answer string
		fn     func(p *Prefs) error
		route  string
	}{
		{"the settings cannot be read", answerFailed, "no context", func(p *Prefs) error {
			_, err := p.All(ctx)
			return err
		}, "Prefs.All.PrefsUnavailable"},
		{"an answer cut short", answerOK, "\x00\x00", func(p *Prefs) error {
			_, err := p.All(ctx)
			return err
		}, "Prefs.All.PrefsUnavailable"},
		{"commit failed", answerFailed, "SharedPreferences could not write its file", func(p *Prefs) error {
			return p.Set(ctx, "flutter.k", "v")
		}, "Prefs.Set.PrefsWriteFailed"},
		{"a removal failed", answerFailed, "disk full", func(p *Prefs) error {
			return p.Remove(ctx, []string{"flutter.k"})
		}, "Prefs.Remove.PrefsWriteFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := prefsCall(t, tt.code, tt.answer, tt.fn)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
	t.Run("a string with a prefix of shared_preferences_android", func(t *testing.T) {
		err := (&Prefs{b: newBridge(), h: newFakeHost()}).Set(ctx, "flutter.k", prefsDoublePrefix+"1")
		appErr, ok := errors.FromError(err)
		if !ok || !appErr.HasRoute("Prefs.Set.PrefsWriteFailed") || appErr.Metadata["platform"] != "android" {
			t.Errorf("unexpected failure: %v", err)
		}
	})
	t.Run("the context ends", func(t *testing.T) {
		b, h := newBridge(), newFakeHost()
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := (&Prefs{b: b, h: h}).All(cctx)
		if appErr, ok := errors.FromError(err); !ok || appErr.Tag != platform.TagPrefsUnavailable || !errors.Is(err, context.Canceled) {
			t.Errorf("unexpected failure: %v", err)
		}
	})
}
