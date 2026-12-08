package prefsjson

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestDecode(t *testing.T) {
	tests := []struct {
		raw    string
		want   any
		wantOK bool
	}{
		{"true", true, true},
		{"false", false, true},
		{"42", int64(42), true},
		{"-7", int64(-7), true},
		{"9223372036854775807", int64(math.MaxInt64), true},
		{"1.0", 1.0, true},
		{"0.5", 0.5, true},
		{"1e+21", 1e21, true},
		{"1.5e-7", 1.5e-7, true},
		{"18446744073709551616", 18446744073709551616.0, true},
		{`"héllo <&>"`, "héllo <&>", true},
		{`["a","b"]`, []string{"a", "b"}, true},
		{`[]`, []string{}, true},
		{`["a",1]`, nil, false},
		{"null", nil, false},
		{`{"a":1}`, nil, false},
		{"", nil, false},
		{"tru", nil, false},
		{"1.2.3", nil, false},
		{`"unterminated`, nil, false},
	}
	for _, tt := range tests {
		got, ok := Decode([]byte(tt.raw))
		if ok != tt.wantOK || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Decode(%s) = %#v, %v; want %#v, %v", tt.raw, got, ok, tt.want, tt.wantOK)
		}
	}
}

// The doubles as Dart's double.toString writes them.
func TestDartDouble(t *testing.T) {
	tests := []struct {
		f    float64
		want string
	}{
		{1, "1.0"},
		{0, "0.0"},
		{math.Copysign(0, -1), "-0.0"},
		{0.1, "0.1"},
		{-2.5, "-2.5"},
		{123456789012345680000, "123456789012345680000.0"},
		{1e21, "1e+21"},
		{1.5e22, "1.5e+22"},
		{1e-6, "0.000001"},
		{1.5e-7, "1.5e-7"},
		{math.MaxFloat64, "1.7976931348623157e+308"},
		{5e-324, "5e-324"},
	}
	for _, tt := range tests {
		got, ok := DartDouble(tt.f)
		if !ok || got != tt.want {
			t.Errorf("DartDouble(%v) = %q, %v; want %q", tt.f, got, ok, tt.want)
		}
		if back, ok := Decode([]byte(got)); !ok || back != tt.f {
			t.Errorf("Decode(%s) = %v, want the double %v", got, back, tt.f)
		}
	}
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, ok := DartDouble(f); ok {
			t.Errorf("DartDouble(%v) is ok, want refused", f)
		}
	}
}

func TestEncodeReadsBack(t *testing.T) {
	values := []any{true, false, int64(0), int64(-12), int64(math.MinInt64), 3.0, 0.25, "", "a \"quote\" and <html> & \\", []string{}, []string{"x", "y z"}}
	for _, v := range values {
		raw, ok := Encode(v)
		if !ok {
			t.Fatalf("Encode(%#v) refused", v)
		}
		back, ok := Decode(raw)
		if !ok || !reflect.DeepEqual(back, v) {
			t.Errorf("Encode(%#v) = %s, which reads back as %#v", v, raw, back)
		}
	}
	if raw, ok := Encode(7); !ok || string(raw) != "7" {
		t.Errorf("Encode(int 7) = %s, %v", raw, ok)
	}
	if raw, _ := Encode("<&>"); string(raw) != `"<&>"` {
		t.Errorf("Encode escapes HTML: %s", raw)
	}
	for _, v := range []any{math.NaN(), uint8(1), map[string]int{}, nil} {
		if _, ok := Encode(v); ok {
			t.Errorf("Encode(%#v) is ok, want refused", v)
		}
	}
}

// A file as shared_preferences_linux writes it with json.encode: no spaces, the legacy store's keys with the prefix, the async
// store's without.
func TestObjectOfFlutter(t *testing.T) {
	const file = `{"flutter.counter":3,"flutter.ratio":1.0,"flutter.name":"Ada","flutter.dark":true,"flutter.tags":["a","b"],"plain":0.5,"flutter.odd":null}`
	members, ok := DecodeObject([]byte(file))
	if !ok {
		t.Fatal("DecodeObject refused Flutter's file")
	}
	want := map[string]any{"flutter.counter": int64(3), "flutter.ratio": 1.0, "flutter.name": "Ada", "flutter.dark": true,
		"flutter.tags": []string{"a", "b"}, "plain": 0.5}
	got := map[string]any{}
	for k, raw := range members {
		if v, ok := Decode(raw); ok {
			got[k] = v
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("values = %#v, want %#v", got, want)
	}
	out := EncodeObject(map[string]json.RawMessage{"b": json.RawMessage("1"), "a": json.RawMessage(`"x"`)})
	if string(out) != `{"a":"x","b":1}` {
		t.Errorf("EncodeObject = %s", out)
	}
	for _, bad := range []string{"", "[]", "1", `{"a":`, "garbage"} {
		if _, ok := DecodeObject([]byte(bad)); ok {
			t.Errorf("DecodeObject(%q) is ok", bad)
		}
	}
	if m, ok := DecodeObject([]byte("{}")); !ok || len(m) != 0 {
		t.Errorf("DecodeObject({}) = %v, %v", m, ok)
	}
}
