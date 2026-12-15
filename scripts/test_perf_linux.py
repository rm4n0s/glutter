"""Tests for the Linux startup report."""

import runpy
import os
import sys
import unittest
from pathlib import Path

perf = runpy.run_path(str(Path(__file__).with_name("perf-linux.py")))
startup_report = perf["startup_report"]
same_device = perf["same_device"]
milliseconds = perf["milliseconds"]

PRESENTED = (
    "2026/12/15 10:00:00 INFO first frame presented since_run=91ms "
    'first_build=250µs first_raster=72ms renderer="gles: Sample GPU" '
    "since_process_start=100ms go_heap_mb=2 go_sys_mb=13"
)


class StartupReportTest(unittest.TestCase):
    def test_discards_unrelated_messages(self):
        report = startup_report(["INFO reporter error=ignored", PRESENTED])
        self.assertEqual(report["renderer"], "gles: Sample GPU")
        self.assertEqual(report["first_heap_mib"], 2)
        self.assertNotIn("window created", report["stages_ms"])
        self.assertEqual(report["stages_ms"]["first_build"], 0.25)

    def test_startup_stages_and_fallback(self):
        report = startup_report([
            '2026/12/15 10:00:00 INFO startup stage="connected to the display" since_run=4ms',
            '2026/12/15 10:00:00 INFO startup stage="window created" since_run=8ms',
            '2026/12/15 10:00:00 INFO startup stage="first frame began" since_run=14ms',
            '2026/12/15 10:00:00 INFO startup stage="renderer tried" renderer=vulkan took=50ms err.Tag=NoGPU',
            '2026/12/15 10:00:00 INFO startup stage="shaders" renderer=gles took=2ms built=1 from_cache=2 refused=0',
            PRESENTED,
        ])
        self.assertEqual(report["fallback"], [{"renderer": "vulkan", "ms": 50}])
        self.assertEqual(report["stages_ms"]["window created"], 4)
        self.assertNotIn("first frame began", report["stages_ms"])
        self.assertEqual(report["stages_ms"]["shaders"], 2)
        self.assertEqual(report["shaders"]["from_cache"], 2)

    def test_requires_first_frame_and_same_device(self):
        with self.assertRaisesRegex(ValueError, "first presented frame"):
            startup_report(['2026/12/15 10:00:00 INFO startup stage="window created" since_run=8ms'])
        before = startup_report([PRESENTED])
        same_device(before, before)
        with self.assertRaisesRegex(ValueError, "renderer changed"):
            same_device(before, startup_report([PRESENTED.replace("Sample GPU", "Other GPU")]))

    def test_units(self):
        for value, expected in (("100ns", 0.0001), ("2µs", 0.002),
                                ("2.4ms", 2.4), ("1s200ms", 1200), ("1m2s", 62000)):
            with self.subTest(value=value):
                self.assertAlmostEqual(milliseconds(value), expected)
        with self.assertRaisesRegex(ValueError, "invalid duration"):
            milliseconds("12ms unexpected")

    def test_generic_symbol_is_charged_to_its_own_package(self):
        symbol = "example.org/layout.(*Cache[example.org/widgets.Text]).Get"
        self.assertEqual(perf["symbol_package"](symbol), "example.org/layout")

    def test_app_environment_replaces_benchmark_inputs(self):
        env = perf["app_environment"]({
            "GLUTTER_BENCH_WARMUP": "0", "GLUTTER_BENCH_MEMPROF": "other.prof",
            "CPUPROF": "existing.prof", "GLUTTER_GALLERY_PAGE": "data",
            "DISPLAY": ":1", "VK_DRIVER_FILES": "driver.json",
        }, Path("/private"), "x11")
        self.assertEqual(env, {
            "DISPLAY": ":1", "VK_DRIVER_FILES": "driver.json",
            "GLUTTER_FRAME_STATS": "1", "GLUTTER_BACKEND": "x11",
            "XDG_CONFIG_HOME": "/private/config",
        })

    def test_empty_scene_requires_benchmark_output(self):
        for output in ("", "RESULT fps=1\nMEM go runtime, MB:"):
            with self.subTest(output=output):
                child = f"import time; print({PRESENTED!r}, flush=True); print({output!r}, flush=True); time.sleep(.2)"
                with self.assertRaisesRegex(ValueError, "did not finish its memory report"):
                    perf["measure"](sys.executable, ["-c", child], dict(os.environ),
                                    settle=0.4, timeout=2, expect_report=True)

    def test_early_output_close_cannot_be_a_settled_sample(self):
        child = f"import os, time; print({PRESENTED!r}, flush=True); os.close(1); os.close(2); time.sleep(2)"
        with self.assertRaisesRegex(ValueError, "closed its output before"):
            perf["measure"](sys.executable, ["-c", child], dict(os.environ), settle=1, timeout=2)


if __name__ == "__main__":
    unittest.main()
