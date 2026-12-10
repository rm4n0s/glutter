package procstat

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
)

// writeProc makes a directory laid out as /proc with the files of each process.
func writeProc(t *testing.T, procs map[string]map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for pid, files := range procs {
		for name, text := range files {
			if err := os.MkdirAll(filepath.Join(dir, pid), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, pid, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// stat is the text of /proc/<pid>/stat of a process of the group, with the times in ticks.
func stat(name string, pgrp, utime, stime, cutime, cstime int) string {
	return "7 (" + name + ") S 1 " + itoa(pgrp) + " 7 0 -1 4194304 10 0 0 0 " + itoa(utime) + " " + itoa(stime) + " " + itoa(cutime) + " " + itoa(cstime) + " 20 0 1 0\n"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func TestOf(t *testing.T) {
	proc := writeProc(t, map[string]map[string]string{
		"10": {
			"stat":         stat("video", 10, 100, 50, 10, 0),
			"smaps_rollup": "00400000-7ffd [rollup]\nRss:              200000 kB\nPss:              150000 kB\n",
			"status":       "Name:\tvideo\nVmRSS:\t  200000 kB\n",
			"environ":      "HOME=/h\x00WINEPREFIX=/p\x00",
		},
		"11": {
			"stat":         stat("gst (a) thread)", 10, 20, 30, 0, 0),
			"smaps_rollup": "Pss: 1000 kB\n",
			"status":       "VmRSS: 2000 kB\n",
		},
		"12":   {"stat": stat("other", 12, 999, 999, 0, 0), "environ": "WINEPREFIX=/p\x00"},
		"13":   {"stat": "13 (broken"},
		"self": {"stat": stat("self", 10, 1, 1, 0, 0)},
	})
	for _, tc := range []struct {
		name  string
		match func(Process) bool
		want  Usage
	}{
		{"a group", InGroups(10), Usage{CPU: 2100 * time.Millisecond, PSS: 151000 << 10, RSS: 202000 << 10, Processes: 2}},
		{"two groups", InGroups(10, 12), Usage{CPU: 2100*time.Millisecond + 19980*time.Millisecond, PSS: 151000 << 10, RSS: 202000 << 10, Processes: 3}},
		{"an environment", WithEnv("WINEPREFIX", "/p"), Usage{CPU: 1600*time.Millisecond + 19980*time.Millisecond, PSS: 150000 << 10, RSS: 200000 << 10, Processes: 2}},
		{"none", InGroups(99), Usage{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, err := Of(proc, tc.match)
			if err != nil {
				t.Fatal(err)
			}
			if u != tc.want {
				t.Errorf("got %+v, want %+v", u, tc.want)
			}
		})
	}
}

func TestOfNames(t *testing.T) {
	proc := writeProc(t, map[string]map[string]string{"11": {"stat": stat("gst (a) thread)", 10, 0, 0, 0, 0)}})
	var names []string
	if _, err := Of(proc, func(p Process) bool { names = append(names, p.Name); return false }); err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "gst (a) thread)" {
		t.Errorf("the names are %q", names)
	}
}

func TestOfWithoutTheDirectory(t *testing.T) {
	_, err := Of(filepath.Join(t.TempDir(), "none"), InGroups(1))
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T", err)
	}
	if !appErr.HasRoute("Of." + TagProcStatUnavailable) {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
}

func TestOfThisProcess(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no /proc")
	}
	pid := os.Getpid()
	u, err := Of("/proc", func(p Process) bool { return p.Pid == pid })
	if err != nil {
		t.Fatal(err)
	}
	if u.Processes != 1 || u.RSS <= 0 {
		t.Errorf("this process: %+v", u)
	}
}
