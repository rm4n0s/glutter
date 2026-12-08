// Package prefsjson is the JSON of a settings value as shared_preferences writes it with Dart's json.encode (step 80.2): the file of
// shared_preferences_linux and shared_preferences_windows, and each value in the localStorage of shared_preferences_web. A number
// with a fraction or an exponent is a double and any other number an int, so a double is written as Dart writes it: 1.0, 0.5, 1e+21.
// It is plain Go with no OS tag.
package prefsjson

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Decode reads one value: a bool, an int64, a float64, a string or a []string. ok is false for any other JSON (null, an object, a list
// with something that is not a string) and for text that is not JSON.
//
// Flutter: no counterpart
func Decode(raw []byte) (value any, ok bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, false
	}
	switch raw[0] {
	case 't', 'f':
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return nil, false
		}
		return b, true
	case '"':
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, false
		}
		return s, true
	case '[':
		var items []any
		if json.Unmarshal(raw, &items) != nil {
			return nil, false
		}
		list := make([]string, 0, len(items))
		for _, it := range items {
			s, isString := it.(string)
			if !isString {
				return nil, false
			}
			list = append(list, s)
		}
		return list, true
	case 'n', '{':
		return nil, false
	}
	text := string(raw)
	if !json.Valid(raw) {
		return nil, false
	}
	if !strings.ContainsAny(text, ".eE") {
		if i, err := strconv.ParseInt(text, 10, 64); err == nil {
			return i, true
		}
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, false
	}
	return f, true
}

// DecodeObject reads a JSON object into its members, each still JSON. ok is false for text that is not a JSON object.
//
// Flutter: no counterpart
func DecodeObject(data []byte) (members map[string]json.RawMessage, ok bool) {
	if len(bytes.TrimSpace(data)) == 0 || bytes.TrimSpace(data)[0] != '{' {
		return nil, false
	}
	if err := json.Unmarshal(data, &members); err != nil {
		return nil, false
	}
	if members == nil {
		members = map[string]json.RawMessage{}
	}
	return members, true
}

// Encode writes a bool, an int64 (or an int), a float64, a string or a []string as JSON, a double as Dart writes it. ok is false for
// another type and for a double that JSON has not (NaN, an infinity), which Dart's json.encode refuses too.
//
// Flutter: no counterpart
func Encode(value any) (raw []byte, ok bool) {
	switch v := value.(type) {
	case bool:
		if v {
			return []byte("true"), true
		}
		return []byte("false"), true
	case int64:
		return strconv.AppendInt(nil, v, 10), true
	case int:
		return strconv.AppendInt(nil, int64(v), 10), true
	case float64:
		s, ok := DartDouble(v)
		return []byte(s), ok
	case string:
		return encodeString(v), true
	case []string:
		var b bytes.Buffer
		b.WriteByte('[')
		for i, s := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(encodeString(s))
		}
		b.WriteByte(']')
		return b.Bytes(), true
	}
	return nil, false
}

// EncodeObject writes the members as a JSON object, with no spaces and the keys in order, as Dart's json.encode writes a map (whose
// order is the map's; any order reads back the same).
//
// Flutter: no counterpart
func EncodeObject(members map[string]json.RawMessage) []byte {
	keys := make([]string, 0, len(members))
	for k := range members {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(encodeString(k))
		b.WriteByte(':')
		b.Write(members[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}

// DartDouble writes a double as Dart's double.toString does: the shortest digits that read back the same, with ".0" after an integer,
// and an exponent (1e+21, 1.5e-7) when the value is at least 1e21 or below 1e-6. ok is false for NaN and the infinities.
//
// Flutter: no counterpart (dart:core double.toString)
func DartDouble(f float64) (string, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", false
	}
	if f == 0 {
		if math.Signbit(f) {
			return "-0.0", true
		}
		return "0.0", true
	}
	if a := math.Abs(f); a >= 1e21 || a < 1e-6 {
		s := strconv.FormatFloat(f, 'e', -1, 64) // 1.5e-07, 1e+21
		mant, exp, _ := strings.Cut(s, "e")
		sign := exp[0]
		exp = strings.TrimLeft(exp[1:], "0")
		return mant + "e" + string(sign) + exp, true
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s, true
}

// encodeString writes a string as JSON without escaping <, > and &, as Dart does not.
func encodeString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
