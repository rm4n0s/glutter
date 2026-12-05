package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"sort"
	"strconv"
	"strings"
)

// writeMemReport writes where the memory of the process goes (GLUTTER_BENCH_MEMREPORT), after a
// collection: the Go runtime's own account (the live heap, the heap it keeps free, the stacks and
// the rest of what it took from the system) and the resident memory of each mapping of the
// process, from /proc/self/smaps, grouped by the file it maps and the permissions of the part (r-xp is code, r--p read-only data, rw-p data) (the Vulkan driver and its compiler,
// the fonts, libwayland) or its kind (the Go heap, the GPU's memory that the driver maps, the C
// heap): the 20 largest of half a megabyte or more, or all of them when all is set. On a system
// without /proc the second part is left out.
func writeMemReport(w io.Writer, all bool) {
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	defer func() {
		if _, err := io.WriteString(w, strings.Join(out, "")); err != nil {
			fmt.Fprintln(os.Stderr, "the memory report:", err)
		}
	}()
	runtime.GC()
	runtime.GC()
	names := []string{
		"/memory/classes/heap/objects:bytes",
		"/memory/classes/heap/unused:bytes",
		"/memory/classes/heap/free:bytes",
		"/memory/classes/heap/released:bytes",
		"/memory/classes/heap/stacks:bytes",
		"/memory/classes/os-stacks:bytes",
		"/memory/classes/metadata/other:bytes",
		"/memory/classes/metadata/mspan/inuse:bytes",
		"/memory/classes/metadata/mcache/inuse:bytes",
		"/memory/classes/other:bytes",
		"/memory/classes/profiling/buckets:bytes",
		"/memory/classes/total:bytes",
	}
	samples := make([]metrics.Sample, len(names))
	for i, n := range names {
		samples[i].Name = n
	}
	metrics.Read(samples)
	add("MEM go runtime, MB:\n")
	for _, s := range samples {
		if s.Value.Kind() == metrics.KindUint64 {
			add("MEM   %-45s %8.1f\n", s.Name, float64(s.Value.Uint64())/(1<<20))
		}
	}
	f, err := os.Open("/proc/self/smaps")
	if err != nil {
		add("MEM no /proc/self/smaps: %v\n", err)
		return
	}
	defer func() { _ = f.Close() }()
	rss := map[string]int{}
	var name string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if !strings.HasSuffix(fields[0], ":") || strings.Contains(fields[0], "-") {
			// A mapping: address range, permissions, offset, device, inode, and the path if any.
			name = "[anonymous]"
			if len(fields) >= 6 {
				name = fields[5]
				if strings.HasPrefix(name, "/") {
					name = filepath.Base(name) + " " + fields[1] // the file and the permissions of its part
				}
				if strings.HasPrefix(name, "/dev/dri") || strings.Contains(fields[5], "/dev/dri") {
					name = "[gpu: /dev/dri]"
				}
			}
			continue
		}
		if fields[0] == "Rss:" && len(fields) >= 2 {
			kb, _ := strconv.Atoi(fields[1])
			rss[name] += kb
		}
	}
	type entry struct {
		name string
		kb   int
	}
	var entries []entry
	total := 0
	for n, kb := range rss {
		entries = append(entries, entry{n, kb})
		total += kb
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].kb > entries[j].kb })
	add("MEM resident by mapping, MB (total %.1f):\n", float64(total)/1024)
	for i, e := range entries {
		if !all && (i >= 20 || e.kb < 512) {
			break
		}
		add("MEM   %-45s %8.1f\n", e.name, float64(e.kb)/1024)
	}
}
