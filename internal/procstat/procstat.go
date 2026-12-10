// Package procstat reads the CPU time and the memory of processes from a directory laid out as Linux's /proc: the measurements
// of docs/PERFORMANCE.md that look at a program from outside (step 84.6: a video's playback in an app on Linux, under Wine, in a
// browser). It is plain Go with no OS tag; on a system without /proc its reads fail.
//
// Flutter: no counterpart
package procstat

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
)

// clockTicks is the kernel's USER_HZ, the unit of the times in /proc/<pid>/stat: 100 on every Linux that Glutter runs on.
const clockTicks = 100

// Process is one process of the directory.
//
// Flutter: no counterpart
type Process struct {
	// Pid and Pgrp are its ID and the ID of its process group.
	Pid, Pgrp int
	// Name is the name of its command, as /proc/<pid>/stat has it.
	Name string
	dir  string
}

// Environ returns the environment that the process started with, or nil when it cannot be read (another user's process).
//
// Flutter: no counterpart
func (p Process) Environ() []string {
	data, err := os.ReadFile(filepath.Join(p.dir, "environ"))
	if err != nil {
		return nil
	}
	var env []string
	for _, kv := range bytes.Split(data, []byte{0}) {
		if len(kv) > 0 {
			env = append(env, string(kv))
		}
	}
	return env
}

// Usage is what a set of processes used.
//
// Flutter: no counterpart
type Usage struct {
	// CPU is their user and system time, with the time of the children that they waited for, so that the sum does not go down
	// when a child ends between two readings.
	CPU time.Duration
	// PSS and RSS are their proportional and resident memory, in bytes: the PSS of processes that share pages adds up to the
	// memory that they hold together, where their RSS counts a shared page in each.
	PSS, RSS int64
	// Processes is how many there were.
	Processes int
}

// Of adds up the usage of the processes of proc (a directory laid out as /proc) for which match is true. A process that ends
// while it is read is left out.
//
// Flutter: no counterpart
func Of(proc string, match func(Process) bool) (Usage, error) {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return Usage{}, errors.NewErr(TagProcStatUnavailable, err).SetMetadata("dir", proc)
	}
	var u Usage
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join(proc, e.Name())
		stat, err := os.ReadFile(filepath.Join(dir, "stat"))
		if err != nil {
			continue
		}
		name, pgrp, ticks, ok := parseStat(string(stat))
		if !ok {
			continue
		}
		p := Process{Pid: pid, Pgrp: pgrp, Name: name, dir: dir}
		if !match(p) {
			continue
		}
		u.Processes++
		u.CPU += time.Duration(ticks) * time.Second / clockTicks
		u.PSS += kBField(filepath.Join(dir, "smaps_rollup"), "Pss:")
		u.RSS += kBField(filepath.Join(dir, "status"), "VmRSS:")
	}
	return u, nil
}

// InGroups matches the processes of the process groups.
//
// Flutter: no counterpart
func InGroups(groups ...int) func(Process) bool {
	return func(p Process) bool {
		for _, g := range groups {
			if p.Pgrp == g {
				return true
			}
		}
		return false
	}
}

// WithEnv matches the processes whose environment has the variable with the value.
//
// Flutter: no counterpart
func WithEnv(key, value string) func(Process) bool {
	want := key + "=" + value
	return func(p Process) bool {
		for _, kv := range p.Environ() {
			if kv == want {
				return true
			}
		}
		return false
	}
}

// parseStat reads the name, the process group and the user plus system time in ticks (with the time of the children waited
// for) from the text of /proc/<pid>/stat. The name, in parentheses, may hold blanks and parentheses, so the fields are counted
// from the last closing parenthesis.
func parseStat(stat string) (name string, pgrp, ticks int, ok bool) {
	open, end := strings.Index(stat, "("), strings.LastIndex(stat, ")")
	if open < 0 || end < open {
		return "", 0, 0, false
	}
	// After the name: state ppid pgrp session tty_nr tpgid flags minflt cminflt majflt cmajflt utime stime cutime cstime.
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 15 {
		return "", 0, 0, false
	}
	vals := make([]int, 0, 5)
	for _, i := range []int{2, 11, 12, 13, 14} {
		v, err := strconv.Atoi(fields[i])
		if err != nil {
			return "", 0, 0, false
		}
		vals = append(vals, v)
	}
	return stat[open+1 : end], vals[0], vals[1] + vals[2] + vals[3] + vals[4], true
}

// kBField reads the number of kilobytes of the line that starts with key in the file, in bytes; 0 when there is none (a
// kernel thread, or a process that ended).
func kBField(path, key string) int64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }() // a file only read: nothing to report
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if rest, ok := strings.CutPrefix(line, key); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				if v, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
					return v << 10
				}
			}
			return 0
		}
	}
	return 0
}

// TagProcStatUnavailable is the tag of the error of a directory of processes that cannot be read.
//
// Flutter: no counterpart
const TagProcStatUnavailable = "ProcStatUnavailable"
