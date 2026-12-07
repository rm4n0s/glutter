//go:build !js

package examples

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// counterBytes is the size of examples/counter built for linux/amd64 without cgo when step 73.6 set the budget
// (Go 1.27.4): 40,293,336 bytes, where it was 53.2 MB before the step.
const counterBytes int64 = 40_293_336

// reflectMethods returns the functions that the linker's -dumpdep output marks <ReflectMethod>: functions that
// look methods up by reflection (reflect.Value.Method, MethodByName). When one is reachable the linker keeps
// every exported method of every type that may be put into an interface, because any of them may be called.
func reflectMethods(dumpdep string) []string {
	seen := map[string]bool{}
	var out []string
	for line := range strings.SplitSeq(dumpdep, "\n") {
		from, _, _ := strings.Cut(line, " -> ")
		name, ok := strings.CutSuffix(strings.TrimSpace(from), " <ReflectMethod>")
		if ok && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// TestTheProgramStaysSmall checks the budget of step 73.6: examples/counter, built for Linux, is at most 5% larger
// than when the budget was set, and the linker reaches no function that looks methods up by reflection. Such a
// function made the binary keep every exported method of the module and of its dependencies: godbus's Export,
// 13 MB of 53 (the D-Bus objects now give the bus tables of their methods, internal/dbus.Object). A failure of the
// second check names the function; follow the linker's graph (-ldflags=-dumpdep) to who calls it.
func TestTheProgramStaysSmall(t *testing.T) {
	if testing.Short() {
		t.Skip("builds examples/counter; skipped by -short")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out := filepath.Join(t.TempDir(), "counter")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", out, "-ldflags=-dumpdep", "./examples/counter")
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "GOFLAGS=")
	var dump strings.Builder
	cmd.Stderr = &dump
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build: %v\n%.2000s", err, dump.String())
	}
	tests := []struct {
		name  string
		check func(t *testing.T)
	}{
		{"size", func(t *testing.T) {
			fi, err := os.Stat(out)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("examples/counter: %d bytes, the budget's base %d", fi.Size(), counterBytes)
			if limit := counterBytes * 105 / 100; fi.Size() > limit {
				t.Errorf("examples/counter is %d bytes, more than the budget of %d (%d and 5%%)", fi.Size(), limit, counterBytes)
			}
		}},
		{"no method found by reflection", func(t *testing.T) {
			if !strings.Contains(dump.String(), " -> ") {
				t.Fatalf("the linker printed no graph for -dumpdep: %.500s", dump.String())
			}
			if fns := reflectMethods(dump.String()); len(fns) > 0 {
				t.Errorf("the program reaches functions that look methods up by reflection, so it keeps every exported method: %s",
					strings.Join(fns, ", "))
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, tt.check)
	}
}
