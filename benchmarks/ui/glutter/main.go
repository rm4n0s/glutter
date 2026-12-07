// The Glutter app of the 2D comparison of docs/BENCHMARKS.md: three scenes that the
// apps of Flutter, egui, iced, gpui and GTK beside it draw the same way. It uses only
// the public packages, as an app would.
//
//	go run ./benchmarks/ui/glutter cells
//
// The scene is the first argument, or GLUTTER_BENCH_SCENE (which the query of the page
// sets on the web: ?GLUTTER_BENCH_SCENE=scroll); the default is cells:
//
//   - cells: 480 texts that all change at every frame (40 rows of 12)
//   - scroll: a list of 10,000 rows that scrolls by 7 pixels a frame
//   - static: 2,000 texts of which nothing changes but one bar above them
//   - staticrb: the same with the bar in a RepaintBoundary
//   - empty: the bar alone, for the memory of a window with next to nothing in it
//
// After a warm-up of 2 seconds (GLUTTER_BENCH_WARMUP, in seconds; 0 measures from the first frame) it measures
// for SECS seconds (GLUTTER_BENCH_SECS; 5 by default), prints a line such as
//
//	RESULT fps=59.8 cpu_ms=3.678 rss_mb=131 anon_mb=32.4 file_mb=98.6 first_ms=79 p50_ms=16.67 p99_ms=17.40 max_ms=18.02
//
// and exits: the frames a second, the CPU time of the process for a frame, its resident
// memory (in all, then its anonymous part and the pages of files and shared memory, from
// /proc/self/smaps_rollup), the time from START_NS (the script's clock when it started the process) to the
// first frame, and the median, 99th percentile and longest time between two presented
// frames. GLUTTER_BENCH_CPUPROF names a file for a CPU profile of the measured part, and
// GLUTTER_BENCH_MEMPROF one for a heap profile of its end. GLUTTER_BENCH_MEMREPORT, set to
// anything, prints where the memory of the process goes at the end (lines that start with MEM:
// the Go runtime's account and the resident memory of the largest mappings, or of every mapping
// when it is "all"). GLUTTER_BENCH_FRAMES=1 prints the time of each of the first 300 frames from the frame
// before, 50 on a line ("FRAMES <index of the first> <ms> ..."; the first frame's from START_NS), for the first
// seconds of an app (step 73.7). benchmarks/README.md says how
// to run the comparison.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"time"
)

func main() {
	if env(os.Getenv, "MEMPROF") != "" {
		runtime.MemProfileRate = 4096 // a sample every 4 KB, not 512 KB: the live heap of a text is small
	}
	scene := sceneFrom(os.Args[1:], os.Getenv)
	m := newMeter(os.Getenv, func(line string) {
		fmt.Println(line)
		pprof.StopCPUProfile()
		if p := env(os.Getenv, "MEMPROF"); p != "" {
			writeHeapProfile(p)
		}
		if r := env(os.Getenv, "MEMREPORT"); r != "" {
			writeMemReport(os.Stdout, r == "all")
		}
		// On Android standard output reaches the log through a pipe that a goroutine reads: an exit at once
		// loses the line that was just printed (the run of ../android.sh waits for it). The measurement is over.
		time.Sleep(500 * time.Millisecond)
		os.Exit(0)
	})
	if p := env(os.Getenv, "CPUPROF"); p != "" {
		m.onStart = func() { startProfile(p) }
	}
	if err := run(scene, m, stepFrom(os.Getenv)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// writeHeapProfile writes a heap profile of the end of the run to the file p, after a collection,
// so that its in-use numbers are the live heap.
func writeHeapProfile(p string) {
	runtime.GC()
	f, err := os.Create(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "the heap profile:", err)
		return
	}
	if err := pprof.WriteHeapProfile(f); err != nil {
		fmt.Fprintln(os.Stderr, "the heap profile:", err)
	}
	if err := f.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "the heap profile:", err)
	}
}

// startProfile writes a CPU profile of the measured part of the run to the file p.
func startProfile(p string) {
	f, err := os.Create(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "the CPU profile:", err)
		return
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		fmt.Fprintln(os.Stderr, "the CPU profile:", err)
	}
}
