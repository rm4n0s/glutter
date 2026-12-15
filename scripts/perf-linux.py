#!/usr/bin/env python3
"""Measure Linux startup, resident memory and release executable size."""

import argparse
import collections
import json
import os
from pathlib import Path
import re
import selectors
import signal
import statistics
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
APPS = {
    "readme": None,
    "counter": "./examples/counter",
    "gallery": "./examples/gallery",
    "empty": "./benchmarks/ui/glutter",
}
STARTUP_POINTS = (
    "connected to the display", "window created", "framework started",
    "accessibility started", "gamepads started", "first frame began",
)
DURATION_UNITS = {"ns": 1e-6, "us": 1e-3, "µs": 1e-3, "μs": 1e-3,
                  "ms": 1, "s": 1000, "m": 60000, "h": 3600000}
DURATION_PART = re.compile(r"(\d+(?:\.\d+)?)(ns|us|µs|μs|ms|s|m|h)")
FIELD = re.compile(r' ([a-z_]+)=("(?:[^"\\]|\\.)*"|[^ ]+)')
FIRST_FRAME = " INFO first frame presented "


def milliseconds(value):
    parts = DURATION_PART.findall(value)
    if "".join(amount + unit for amount, unit in parts) != value or not parts:
        raise ValueError(f"invalid duration {value!r}")
    return sum(float(amount) * DURATION_UNITS[unit] for amount, unit in parts)


def startup_report(lines):
    stages = {}
    points = {}
    failed = []
    first = None
    shaders = {}
    for line in lines:
        if FIRST_FRAME not in line and " INFO startup " not in line:
            continue
        fields = {k: json.loads(v) if v.startswith('"') else v
                  for k, v in FIELD.findall(line)}
        if FIRST_FRAME in line:
            first = fields
            break
        stage = fields["stage"]
        if "since_run" in fields:
            points[stage] = milliseconds(fields["since_run"])
        if "took" in fields:
            took = milliseconds(fields["took"])
            if stage == "renderer tried":
                failed.append({"renderer": fields["renderer"], "ms": took})
            else:
                stages[stage] = took
        if stage == "shaders":
            shaders = {k: int(fields[k]) for k in
                       ("built", "from_cache", "refused", "pipeline_cache_bytes") if k in fields}
    if not first or not first.get("renderer"):
        raise ValueError("the app did not log its first presented frame")
    for previous, point in zip((None, *STARTUP_POINTS), STARTUP_POINTS):
        if point in points and (previous is None or previous in points):
            stages[point] = points[point] - points.get(previous, 0)
    for k in ("since_run", "first_build", "first_raster", "since_process_start"):
        if k in first:
            stages[k] = milliseconds(first[k])
    return {"renderer": first["renderer"], "stages_ms": stages,
            "fallback": failed, "shaders": shaders,
            "first_heap_mib": int(first["go_heap_mb"]), "first_go_sys_mib": int(first["go_sys_mb"])}


def same_device(before, after):
    if before["renderer"] != after["renderer"]:
        raise ValueError(f"renderer changed from {before['renderer']} to {after['renderer']}")


def command(*args, **kwargs):
    return subprocess.check_output(args, cwd=ROOT, text=True, **kwargs)


def build_apps(work, names):
    targets = {}
    build_env = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOFLAGS="", GOWORK="off")
    quick_start = (ROOT / "README.md").read_text().split("## Quick start\n", 1)[1]
    source = quick_start.split("```go\n", 1)[1].split("\n```", 1)[0]
    readme = work / "counter.go"
    readme.write_text(source + "\n")
    for name in names:
        source_path = APPS[name] or str(readme)
        exe = work / name
        symbols = exe.with_suffix(".symbols")
        for path, flags in ((exe, "-s -w"), (symbols, "-w")):
            command("go", "build", "-ldflags=" + flags, "-o", str(path),
                    source_path, env=build_env)
        targets[name] = exe, symbols
    return targets


def file_sizes(exe, symbols):
    groups = collections.Counter()
    for line in command("readelf", "-SW", str(exe)).splitlines():
        section = re.match(r"\s*\[\s*\d+\]\s+(\S+)\s+(\S+)\s+[\da-f]+\s+[\da-f]+\s+([\da-f]+)", line)
        if section and section[2] != "NOBITS":
            groups[section[1]] = int(section[3], 16)
    fonts = collections.Counter()
    code = collections.Counter()
    for line in command("go", "tool", "nm", "-size", "-sort", "size", str(symbols)).splitlines():
        fields = line.split(maxsplit=3)
        if len(fields) != 4:
            continue
        _, size, kind, name = fields
        if "/fonts..gobytes." in name and kind.lower() in ("d", "r"):
            family = name.split("..gobytes.", 1)[0]
            fonts[family] += int(size)
        if kind.lower() == "t":
            package = symbol_package(name)
            code[package] += int(size)
    total = exe.stat().st_size
    parts = {"code": groups[".text"], "go_functions": groups[".gopclntab"],
             "go_types": groups[".go.type"], "fonts": fonts.total()}
    return {"bytes": total, **parts, "other": total - sum(parts.values()),
            "font_symbols": dict(fonts), "top_code_packages": dict(code.most_common(12))}


def symbol_package(name):
    # A generic type argument can include slashes from a different package.
    prefix = name.split("[", 1)[0]
    directory, slash, local = prefix.rpartition("/")
    return directory + slash + local.split(".", 1)[0]


def app_environment(base, work, backend):
    env = {key: value for key, value in base.items()
           if not key.startswith(("GLUTTER_BENCH_", "GLUTTER_GALLERY_", "GLUTTER_DEV_"))
           and key not in {"CPUPROF", "MEMPROF", "MEMREPORT", "SECS", "WARMUP", "FRAMES",
                           "START_NS", "STEP", "GLUTTER_SCREENSHOT", "GLUTTER_SCREENSHOT_AFTER",
                           "GLUTTER_SHADER_CACHE", "MESA_SHADER_CACHE_DISABLE"}}
    return dict(env, GLUTTER_FRAME_STATS="1", GLUTTER_BACKEND=backend,
                XDG_CONFIG_HOME=str(work / "config"))


def memory_kib(pid):
    fields = {}
    for line in Path(f"/proc/{pid}/status").read_text().splitlines():
        key, _, value = line.partition(":")
        if key in ("VmHWM", "VmRSS", "RssAnon", "RssFile", "RssShmem"):
            fields[key] = int(value.split()[0])
    return fields


def stop_process(proc):
    try:
        os.killpg(proc.pid, signal.SIGTERM)
    except ProcessLookupError:
        proc.wait()
        return
    try:
        proc.wait(timeout=2)
    except subprocess.TimeoutExpired:
        pass
    finally:
        # A descendant can remain after the group leader has exited.
        try:
            os.killpg(proc.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        proc.wait()


def measure(exe, args, env, settle, timeout, expect_report=False):
    started = time.monotonic()
    lines = []
    result_lines = []
    startup = None
    benchmark_memory = {}
    phase_memory = {}
    buffer = b""
    with subprocess.Popen([exe, *args], env=env, stdin=subprocess.DEVNULL,
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                          start_new_session=True) as proc, selectors.DefaultSelector() as selector:
        selector.register(proc.stdout, selectors.EVENT_READ)
        try:
            until = started + timeout
            while time.monotonic() < until:
                if not selector.select(max(0, until - time.monotonic())):
                    break
                data = os.read(proc.stdout.fileno(), 65536)
                now = time.monotonic()
                if not data:
                    if startup is not None and not expect_report:
                        raise ValueError("app closed its output before the memory sample")
                    break
                buffer += data
                while b"\n" in buffer:
                    raw, buffer = buffer.split(b"\n", 1)
                    line = raw.decode(errors="replace").rstrip()
                    if startup is None:
                        lines.append(line)
                        for phase in ("window created", "first frame began"):
                            if f'stage="{phase}"' in line:
                                phase_memory[phase] = memory_kib(proc.pid)
                    if startup is None and FIRST_FRAME in line:
                        startup = startup_report(lines)
                        startup["wall_ms"] = (now - started) * 1000
                        startup["first_memory_kib"] = memory_kib(proc.pid)
                        startup["startup_memory_kib"] = phase_memory
                        until = now + settle
                    elif line.startswith(("RESULT ", "MEM ", "FRAMES ")):
                        result_lines.append(line)
                        if line.startswith("RESULT "):
                            benchmark_memory = memory_kib(proc.pid)
            if startup is None:
                raise ValueError("\n".join(lines[-15:]) or "deadline elapsed without an app log")
            if expect_report:
                required = ("MEM   /memory/classes/heap/objects:bytes",
                            "MEM resident by mapping, MB")
                if not benchmark_memory or not all(
                        any(line.startswith(prefix) for line in result_lines) for prefix in required):
                    raise ValueError("the empty scene did not finish its memory report")
                try:
                    exit_code = proc.wait(timeout=2)
                except subprocess.TimeoutExpired as failure:
                    raise ValueError("the empty scene did not exit after its report") from failure
                if exit_code != 0:
                    raise ValueError("the empty scene failed after its memory report")
                probe = benchmark_memory
            else:
                probe = memory_kib(proc.pid) if proc.poll() is None else {}
            if not probe:
                raise ValueError("app exited before the memory sample")
            startup["memory_kib"] = probe
            startup["settled_sample"] = settle >= 10
            startup["benchmark"] = result_lines
            return startup
        finally:
            stop_process(proc)


def run_pair(exe, name, env, cache, timeout, settle):
    args = ["empty"] if name == "empty" else []
    (cache / "glutter").mkdir(parents=True)
    (cache / "glutter" / "fonts").symlink_to(cache.parent / "fonts", target_is_directory=True)
    (cache / "fontconfig").symlink_to(cache.parent / "fontconfig", target_is_directory=True)
    env = dict(env, XDG_CACHE_HOME=str(cache), MESA_SHADER_CACHE_DIR=str(cache))
    if args:
        env.update(GLUTTER_BENCH_SECS="10", GLUTTER_BENCH_MEMREPORT="1")
    cold = measure(exe, args, env, 0.25, timeout)
    warm = measure(exe, args, env, settle, timeout, expect_report=bool(args and settle >= 10))
    same_device(cold, warm)
    requested = env["GLUTTER_RENDERER"]
    if requested != "auto" and cold["renderer"].partition(":")[0] != requested:
        raise ValueError(f"{requested} was requested but {cold['renderer']} presented the frame")
    return cold, warm


def summarize(runs, mode):
    first = runs[0]
    for run in runs[1:]:
        same_device(first, run)
    starts = [run["wall_ms"] for run in runs]
    print(f'{mode:4} {statistics.median(starts):6.1f} ms '
          f'[{min(starts):.1f}–{max(starts):.1f}]  {first["renderer"]}', flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--backend", choices=("x11", "wayland"), required=True)
    parser.add_argument("--display-label", required=True, help="e.g. accelerated Xwayland, native Wayland, Xvfb")
    parser.add_argument("--driver-label", required=True, help="installed graphics driver and version")
    parser.add_argument("--scale", type=float, default=1, help="configured display scale, for the report")
    parser.add_argument("--renderer", nargs="+", choices=("auto", "vulkan", "gles", "soft"), default=["auto"])
    parser.add_argument("--app", nargs="+", choices=APPS, default=list(APPS))
    parser.add_argument("--runs", type=int, default=5)
    parser.add_argument("--timeout", type=float, default=15, help="first frame deadline in seconds")
    parser.add_argument("--report", type=Path, required=True, help="destination for the JSON report")
    options = parser.parse_args()
    if options.runs < 1 or options.timeout <= 0 or options.scale <= 0:
        parser.error("runs, timeout and scale must be positive")
    if len(set(options.app)) != len(options.app) or len(set(options.renderer)) != len(options.renderer):
        parser.error("choose each app and renderer at most once")
    data = {"revision": command("git", "rev-parse", "HEAD").strip(),
            "modified": bool(command("git", "diff", "HEAD", "--name-only").strip()),
            "go": command("go", "version").strip(),
            "cpu": next((line.partition(":")[2].strip() for line in
                         Path("/proc/cpuinfo").read_text().splitlines() if line.startswith("model name")), None),
            "backend": options.backend, "display": options.display_label,
            "driver": options.driver_label, "scale": options.scale,
            "build": 'CGO_ENABLED=0 GOOS=linux GOFLAGS="" GOWORK=off go build -ldflags="-s -w"',
            "app_options": {"empty": {"scene": "empty", "seconds": 10, "warmup_seconds": 2},
                            "gallery": {"page": "default"}},
            "settings": {key: value for key, value in os.environ.items()
                         if (key.startswith(("VK_", "MESA_", "GLUTTER_VULKAN"))
                             or key in ("WLR_RENDERER", "GOMAXPROCS", "DRI_PRIME", "LIBGL_ALWAYS_SOFTWARE"))
                         and key not in ("MESA_SHADER_CACHE_DIR", "MESA_SHADER_CACHE_DISABLE")},
            "sizes": {}, "measurements": {}, "unavailable": {}}
    with tempfile.TemporaryDirectory(prefix=".perf-linux-", dir=ROOT) as temp:
        work = Path(temp)
        env = app_environment(os.environ, work, options.backend)
        (work / "fonts").mkdir()
        (work / "fontconfig").mkdir()
        targets = build_apps(work, options.app)
        for app, (exe, symbols) in targets.items():
            data["sizes"][app] = file_sizes(exe, symbols)
        for renderer in options.renderer:
            for app, (exe, _) in targets.items():
                key = f"{renderer}/{app}"
                print(key, flush=True)
                runs = {"cold": [], "warm": []}
                try:
                    for i in range(options.runs):
                        settle = (15 if app == "empty" else 10) if i == options.runs - 1 else 0.25
                        cold, warm = run_pair(exe, app, dict(env, GLUTTER_RENDERER=renderer),
                                              work / f"{renderer}-{app}-{i}", options.timeout, settle)
                        runs["cold"].append(cold)
                        runs["warm"].append(warm)
                    for mode, samples in runs.items():
                        summarize(samples, mode)
                    data["measurements"][key] = runs
                except ValueError as failure:
                    data["unavailable"][key] = str(failure)
                    print(str(failure), flush=True)
                options.report.write_text(json.dumps(data, indent=2) + "\n")
    return 0 if not data["unavailable"] else 1


def terminate(signum, _):
    raise SystemExit(128 + signum)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, terminate)
    raise SystemExit(main())
