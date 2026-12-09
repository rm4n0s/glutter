#!/usr/bin/env python3
"""summary.py [results]: the median of the runs of each app and scene in the output of run.sh (lines
"<app> <scene> RESULT fps=... cpu_ms=... rss_mb=... anon_mb=... file_mb=... first_ms=... p50_ms=... p99_ms=... max_ms=..."),
and the range of the memory (the resident memory, then its anonymous part and the pages of files and shared memory; the
two are missing from the lines of older builds) and of the time to the first frame. A line "HZ <n>" starts the results of a refresh rate.
Without a file it reads its standard input, so that the output of a script can be piped into it."""
import collections
import re
import statistics
import sys

FIELDS = ("fps", "cpu_ms", "rss_mb", "anon_mb", "file_mb", "first_ms", "p50_ms", "p99_ms", "max_ms")
hz = "60"
runs = collections.defaultdict(list)
for line in open(sys.argv[1]) if len(sys.argv) > 1 else sys.stdin:
    if line.startswith("HZ"):
        hz = line.split()[1]
        continue
    m = re.match(r"(\S+) (\S+) RESULT (.*)", line)
    if not m:
        if line.strip():
            print("??", line[:200].strip())
        continue
    values = dict(kv.split("=") for kv in m[3].split())
    runs[hz, m[2], m[1]].append({k: float(values[k]) for k in FIELDS if k in values})
print(f"{'Hz':>5} {'scene':<9} {'app':<16} {'n':>2} {'fps':>7} {'cpu ms':>8} {'p50':>6} {'p99':>6} {'max':>7}  memory MB  anon MB    file MB    first ms")
for (hz, scene, app), rs in runs.items():
    med = {k: statistics.median(r[k] for r in rs if k in r) if any(k in r for r in rs) else float("nan") for k in FIELDS}
    rss = [r["rss_mb"] for r in rs]
    first = [r["first_ms"] for r in rs]

    def span(k):
        v = [r[k] for r in rs if k in r]
        return f"{min(v):5.1f}-{max(v):<5.1f}" if v else f"{'-':^11}"

    print(f"{hz:>5} {scene:<9} {app:<16} {len(rs):>2} {med['fps']:7.1f} {med['cpu_ms']:8.3f} {med['p50_ms']:6.2f} "
          f"{med['p99_ms']:6.2f} {med['max_ms']:7.2f}  {min(rss):4.0f}-{max(rss):<4.0f}  {span('anon_mb')} {span('file_mb')} "
          f"{min(first):4.0f}-{max(first):<4.0f}")
