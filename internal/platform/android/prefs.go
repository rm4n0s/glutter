package android

import (
	"context"
	"encoding/binary"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/prefsjson"
)

// The operations of the activity's command call for the settings (step 80.2), done by Preferences.java on a thread of its own; the
// answers come back in Native.desktopResult (desktop.go has 19 to 23, audio.go 29 and 30, paths.go 31). A is the number of the
// request; the text is fields of a four-byte big-endian length and that many bytes of UTF-8. The answer's code is answerOK, or
// answerFailed with the reason as its text.
const (
	// opPrefsAll has no fields. The answer's text is fields of three for each value: the key, the type ("b", "i", "d", "s", or "j"
	// for a list as JSON) and the value as text.
	opPrefsAll = 32
	// opPrefsSet has the key, the type and the value as text.
	opPrefsSet = 33
	// opPrefsRemove has the keys.
	opPrefsRemove = 34
)

// The prefixes that shared_preferences_android puts before a string that is not a string, which a string may not start with.
const (
	prefsListPrefix       = "VGhpcyBpcyB0aGUgcHJlZml4IGZvciBhIGxpc3Qu"
	prefsDoublePrefix     = "VGhpcyBpcyB0aGUgcHJlZml4IGZvciBEb3VibGUu"
	prefsBigIntegerPrefix = "VGhpcyBpcyB0aGUgcHJlZml4IGZvciBCaWdJbnRlZ2Vy"
)

// Prefs is the settings store of an Android app: the SharedPreferences named FlutterSharedPreferences, with the encodings of
// shared_preferences_android (a double as a string with a prefix, a list as JSON with a prefix), which the Java side reads and
// writes.
//
// shared_preferences: shared_preferences_android/lib/src/shared_preferences_android.dart SharedPreferencesAndroid
type Prefs struct {
	b *bridge
	h host
}

var _ platform.Prefs = (*Prefs)(nil)

// Platform implements platform.Prefs.
func (p *Prefs) Platform() string { return "android" }

// appendFields encodes the fields of a command.
func appendFields(out []byte, fields ...string) []byte {
	for _, f := range fields {
		out = binary.BigEndian.AppendUint32(out, uint32(len(f)))
		out = append(out, f...)
	}
	return out
}

// splitFields decodes the fields of an answer; ok is false for a text that is cut short.
func splitFields(text string) ([]string, bool) {
	var out []string
	b := []byte(text)
	for len(b) > 0 {
		if len(b) < 4 {
			return nil, false
		}
		n := binary.BigEndian.Uint32(b)
		b = b[4:]
		if uint64(n) > uint64(len(b)) {
			return nil, false
		}
		out = append(out, string(b[:n]))
		b = b[n:]
	}
	return out, true
}

// decodePrefs reads the answer to opPrefsAll. A value whose text does not read as its type is left out.
func decodePrefs(text string) (map[string]any, bool) {
	fields, ok := splitFields(text)
	if !ok || len(fields)%3 != 0 {
		return nil, false
	}
	out := make(map[string]any, len(fields)/3)
	for i := 0; i < len(fields); i += 3 {
		key, typ, v := fields[i], fields[i+1], fields[i+2]
		switch typ {
		case "b":
			out[key] = v == "1"
		case "i":
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				out[key] = n
			}
		case "d":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				out[key] = f
			}
		case "s":
			out[key] = v
		case "j":
			if l, ok := prefsjson.Decode([]byte(v)); ok {
				if list, isList := l.([]string); isList {
					out[key] = list
				}
			}
		}
	}
	return out, true
}

// encodeSet is the text of opPrefsSet for a value; ok is false for a type that is not a setting and for a string that starts with
// one of the prefixes that shared_preferences_android keeps for the values that are not strings (it refuses those too).
func encodeSet(key string, value any) (string, bool) {
	var typ, text string
	switch v := value.(type) {
	case bool:
		typ, text = "b", "0"
		if v {
			text = "1"
		}
	case int64:
		typ, text = "i", strconv.FormatInt(v, 10)
	case int:
		typ, text = "i", strconv.Itoa(v)
	case float64:
		typ, text = "d", strconv.FormatFloat(v, 'g', -1, 64)
	case string:
		if strings.HasPrefix(v, prefsListPrefix) || strings.HasPrefix(v, prefsDoublePrefix) || strings.HasPrefix(v, prefsBigIntegerPrefix) {
			return "", false
		}
		typ, text = "s", v
	case []string:
		raw, _ := prefsjson.Encode(v) // a list of strings always encodes
		typ, text = "j", string(raw)
	default:
		return "", false
	}
	return string(appendFields(nil, key, typ, text)), true
}

// All implements platform.Prefs.
//
// shared_preferences: shared_preferences_android/lib/src/shared_preferences_android.dart SharedPreferencesAndroid.getAllWithParameters
func (p *Prefs) All(ctx context.Context) (map[string]any, error) {
	ans, err := p.b.linkOf(p.h).call(ctx, command{Op: opPrefsAll})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			// The wait ended with ctx: the cancellation stays the cause of the error.
			return nil, errors.NewErr(platform.TagPrefsUnavailable, ctxErr).SetMetadata("platform", "android", "reason", err.Error())
		}
		// The link's error is the activity's refusal, a plain reason: it is kept as the metadata "reason".
		return nil, errors.New(platform.TagPrefsUnavailable, "the activity did not give the settings", "platform", "android",
			"reason", err.Error())
	}
	if ans.code != answerOK {
		return nil, errors.New(platform.TagPrefsUnavailable, "the settings could not be read", "platform", "android", "reason", ans.text)
	}
	values, ok := decodePrefs(ans.text)
	if !ok {
		return nil, errors.New(platform.TagPrefsUnavailable, "the answer of the activity is cut short", "platform", "android",
			"length", len(ans.text))
	}
	return values, nil
}

// Set implements platform.Prefs. A string that starts with one of the prefixes of shared_preferences_android fails with
// PrefsWriteFailed, as that plugin refuses it.
//
// shared_preferences: shared_preferences_android/lib/src/shared_preferences_android.dart SharedPreferencesAndroid.setValue
func (p *Prefs) Set(ctx context.Context, key string, value any) error {
	text, ok := encodeSet(key, value)
	if !ok {
		return errors.New(platform.TagPrefsWriteFailed, "the value is not a setting, or a string that starts with a prefix that "+
			"shared_preferences_android keeps", "key", key, "platform", "android")
	}
	ans, err := p.b.linkOf(p.h).call(ctx, command{Op: opPrefsSet, S: text})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return errors.NewErr(platform.TagPrefsWriteFailed, ctxErr).SetMetadata("key", key, "platform", "android", "reason", err.Error())
		}
		return errors.New(platform.TagPrefsWriteFailed, "the activity did not write the setting", "key", key, "platform", "android",
			"reason", err.Error())
	}
	if ans.code != answerOK {
		return errors.New(platform.TagPrefsWriteFailed, "the setting could not be written", "key", key, "platform", "android",
			"reason", ans.text)
	}
	return nil
}

// Remove implements platform.Prefs.
//
// shared_preferences: shared_preferences_android/lib/src/shared_preferences_android.dart SharedPreferencesAndroid.remove
func (p *Prefs) Remove(ctx context.Context, keys []string) error {
	ans, err := p.b.linkOf(p.h).call(ctx, command{Op: opPrefsRemove, S: string(appendFields(nil, keys...))})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return errors.NewErr(platform.TagPrefsWriteFailed, ctxErr).SetMetadata("platform", "android", "reason", err.Error())
		}
		return errors.New(platform.TagPrefsWriteFailed, "the activity did not remove the settings", "platform", "android",
			"reason", err.Error())
	}
	if ans.code != answerOK {
		return errors.New(platform.TagPrefsWriteFailed, "the settings could not be removed", "platform", "android", "reason", ans.text)
	}
	return nil
}
