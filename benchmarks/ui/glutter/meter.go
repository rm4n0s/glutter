package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// warmUp is how long a run draws before it is measured: the first frames load fonts,
// compile shaders and fill caches. The apps of the other toolkits wait as long.
const warmUp = 2 * time.Second

// meter counts the frames of a run and measures its CPU time and its frame times; the
// apps of the other toolkits have the same one (../meter.rs, ../flutter/lib/main.dart,
// ../gtk/main.c), and print the same RESULT line.
type meter struct {
	// secs is how long the measurement lasts after the warm-up; 0 never ends it (tests).
	secs float64
	// startNS is the wall-clock time at which the process was started, in nanoseconds
	// since 1970, from the script that starts it; 0 when unknown.
	startNS int64
	// now, cpuMs, rssMB and splitMB read the clocks and the memory; tests replace them.
	now   func() time.Time
	cpuMs func() float64
	rssMB func() float64
	// splitMB returns the anonymous and the file-backed parts of the resident memory.
	splitMB func() (anon, file float64)
	// done is called with the RESULT line when the measurement ends.
	done func(line string)
	// onStart, if set, is called when the measurement begins (the CPU profile).
	onStart func()

	began      time.Time
	frames     int
	start      time.Time
	startCPU   float64
	startFrame int
	first      float64
	// presented holds the times at which frames were presented during the measurement.
	presented []time.Duration
}

// newMeter returns a meter that reads the process's clocks and the environment.
func newMeter(getenv func(string) string, done func(line string)) *meter {
	secs, err := strconv.ParseFloat(env(getenv, "SECS"), 64)
	if err != nil {
		secs = 5
	}
	startNS, _ := strconv.ParseInt(env(getenv, "START_NS"), 10, 64)
	return &meter{secs: secs, startNS: startNS, now: time.Now, cpuMs: processCPUMs, rssMB: processRSSMB, splitMB: processSplitMB, done: done}
}

// env reads GLUTTER_BENCH_<name> (which a page's query can set on the web), or else
// <name> (which the scripts set for every app of the comparison).
func env(getenv func(string) string, name string) string {
	if v := getenv("GLUTTER_BENCH_" + name); v != "" {
		return v
	}
	return getenv(name)
}

// frame is called once a frame, by the app's ticker.
func (t *meter) frame() {
	now := t.now()
	if t.frames == 0 {
		t.began = now
		if t.startNS > 0 {
			t.first = float64(now.UnixNano()-t.startNS) / 1e6
		}
	}
	t.frames++
	if t.start.IsZero() {
		if now.Sub(t.began) > warmUp {
			t.start, t.startCPU, t.startFrame = now, t.cpuMs(), t.frames
			t.presented = t.presented[:0]
			if t.onStart != nil {
				t.onStart()
			}
		}
		return
	}
	if el := now.Sub(t.start).Seconds(); t.secs > 0 && el >= t.secs && t.done != nil {
		n := float64(t.frames - t.startFrame)
		ft := frameTimes(t.presented)
		anon, file := t.splitMB()
		t.done(fmt.Sprintf("RESULT fps=%.1f cpu_ms=%.3f rss_mb=%.0f anon_mb=%.1f file_mb=%.1f first_ms=%.0f p50_ms=%.2f p99_ms=%.2f max_ms=%.2f",
			n/el, (t.cpuMs()-t.startCPU)/n, t.rssMB(), anon, file, t.first, ft.median, ft.p99, ft.longest))
		t.done = nil
	}
}

// present records that a frame was presented at the time at, on any fixed clock.
func (t *meter) present(at time.Duration) {
	if !t.start.IsZero() {
		t.presented = append(t.presented, at)
	}
}

// times are the median, the 99th percentile and the longest of the times between
// the frames that were presented, in milliseconds.
type times struct{ median, p99, longest float64 }

// frameTimes returns the times between the presented frames: the gaps between
// successive times of presented, by the nearest rank (the value below which a share p
// of the gaps lie, rounded up to a gap that happened). The apps of the other toolkits
// compute them the same way. It is all zeros with fewer than two frames.
func frameTimes(presented []time.Duration) times {
	if len(presented) < 2 {
		return times{}
	}
	gaps := make([]float64, 0, len(presented)-1)
	for i := 1; i < len(presented); i++ {
		gaps = append(gaps, float64(presented[i]-presented[i-1])/float64(time.Millisecond))
	}
	slices.Sort(gaps)
	rank := func(p float64) float64 {
		i := int(math.Ceil(p*float64(len(gaps)))) - 1
		return gaps[max(i, 0)]
	}
	return times{median: rank(0.5), p99: rank(0.99), longest: gaps[len(gaps)-1]}
}

// processCPUMs returns the CPU time of the process, user and system, in milliseconds,
// from /proc/self/stat (Linux and Android; 0 elsewhere, where the benchmark reports
// only frame times). The kernel gives it in ticks of 10 ms: over a run of 4 seconds at
// 60 frames a second that is 0.04 ms of a frame, about 2% of the cheapest scene.
func processCPUMs() float64 {
	b, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0
	}
	return parseStatCPUMs(string(b))
}

// parseStatCPUMs reads utime and stime, the 14th and 15th fields of /proc/<pid>/stat,
// which count from the field after the command name (which may hold spaces).
func parseStatCPUMs(stat string) float64 {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return 0
	}
	f := strings.Fields(stat[i+1:])
	if len(f) < 13 {
		return 0
	}
	utime, err1 := strconv.ParseFloat(f[11], 64)
	stime, err2 := strconv.ParseFloat(f[12], 64)
	if err1 != nil || err2 != nil {
		return 0
	}
	const ticksPerSecond = 100 // USER_HZ, which Linux keeps at 100 on every architecture
	return (utime + stime) * 1000 / ticksPerSecond
}

// processRSSMB returns the resident memory of the process in MB, from
// /proc/self/status; 0 where there is none.
func processRSSMB() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) >= 2 && f[0] == "VmRSS:" {
			kb, err := strconv.Atoi(f[1])
			if err != nil {
				return 0
			}
			return float64(kb) / 1024
		}
	}
	return 0
}

// processSplitMB returns the anonymous and the file-backed parts of the resident memory of the process in MB, from
// /proc/self/smaps_rollup; zeros where there is none.
func processSplitMB() (anon, file float64) {
	b, err := os.ReadFile("/proc/self/smaps_rollup")
	if err != nil {
		return 0, 0
	}
	return parseSmapsRollup(string(b))
}

// parseSmapsRollup reads the resident memory of a process in two parts, in MB: the anonymous memory ("Anonymous":
// the heaps, the stacks, what the drivers allocate) and the rest of "Rss", the pages of files that are mapped
// (the program, the libraries, the fonts) and of shared memory (a window's wl_shm buffer). The second moves
// between two builds of one source, as the kernel maps the pages of the program that a run touches; the first
// is what the app allocates. Both are zero when the text lacks either field.
func parseSmapsRollup(text string) (anon, file float64) {
	var rss, an float64
	var haveRSS, haveAnon bool
	for l := range strings.SplitSeq(text, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		kb, err := strconv.ParseFloat(f[1], 64)
		if err != nil {
			continue
		}
		switch f[0] {
		case "Rss:":
			rss, haveRSS = kb, true
		case "Anonymous:":
			an, haveAnon = kb, true
		}
	}
	if !haveRSS || !haveAnon {
		return 0, 0
	}
	return an / 1024, (rss - an) / 1024
}
