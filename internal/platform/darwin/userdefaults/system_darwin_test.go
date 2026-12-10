//go:build darwin

package userdefaults

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestRealDefaults writes a value of each type into the suite of a test domain through Foundation, reads them back as Go values,
// reads the values that the defaults tool wrote as Flutter's plugin writes them (an integer, a real, a boolean, an array of
// strings, an array with a number and a date, which are not settings), and removes the domain.
func TestRealDefaults(t *testing.T) {
	ctx := context.Background()
	domain := fmt.Sprintf("dev.glutter.test.userdefaults.%d.%d", os.Getpid(), time.Now().UnixNano())
	t.Cleanup(func() { _ = exec.Command("defaults", "delete", domain).Run() })
	for _, args := range [][]string{
		{"flutter.tint", "-int", "7"}, {"flutter.treal", "-float", "0.5"}, {"flutter.tbool", "-bool", "true"},
		{"flutter.tlist", "-array", "x", "y"}, {"flutter.tmixed", "-array", "x", "-int", "1"},
		{"flutter.tdate", "-date", "2026-12-10 10:00:00 +0000"}, {"flutter.tstring", "-string", "hello"},
	} {
		if out, err := exec.Command("defaults", append([]string{"write", domain}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("defaults write %v: %v\n%s", args, err, out)
		}
	}
	s := NewWithSystem(domain, "macos", noBundle{realSystem{}})
	for k, v := range map[string]any{"flutter.b": false, "flutter.i": int64(1) << 40, "flutter.d": 1.0, "flutter.s": `Ünïcode "q"`,
		"flutter.l": []string{"a", "b c"}, "flutter.e": []string{}} {
		if err := s.Set(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Remove(ctx, []string{"flutter.tstring"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"flutter.tint": int64(7), "flutter.treal": 0.5, "flutter.tbool": true, "flutter.tlist": []string{"x", "y"},
		"flutter.b": false, "flutter.i": int64(1) << 40, "flutter.d": 1.0, "flutter.s": `Ünïcode "q"`, "flutter.l": []string{"a", "b c"},
		"flutter.e": []string{}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("All() =\n%v\nwant\n%v", got, want)
	}
	// What another program sees: the values in the domain's file, in the plugin's types.
	out, err := exec.Command("defaults", "read-type", domain, "flutter.d").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "float") {
		t.Errorf("defaults read-type flutter.d: %s %v", out, err)
	}
	out, err = exec.Command("defaults", "read-type", domain, "flutter.b").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "boolean") {
		t.Errorf("defaults read-type flutter.b: %s %v", out, err)
	}
}

// noBundle is the real system of a test binary, which has no bundle, so that the store uses the suite of the test domain.
type noBundle struct{ realSystem }

func (noBundle) BundleID() string { return "" }
