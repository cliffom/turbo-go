"""Deterministic checks for the opt-in performance harness."""

from contextlib import nullcontext
import io
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import performance as perf


class Performance(unittest.TestCase):
    def test_editor_measurements_exclude_verbose_benchmark_headings(self):
        output = """BenchmarkScreen
BenchmarkScreen/100/80x25/Cached
BenchmarkScreen/100/80x25/Cached-16    123  200 ns/op  30 B/op  2 allocs/op
BenchmarkBuffer/100/Start-16   456  10.5 ns/op  16 B/op  1 allocs/op
history 200 delta_bytes=1048576
history 250 delta_bytes=1048576
history 300 delta_bytes=1048576
"""
        with self.assertRaisesRegex(RuntimeError, "history/branch"):
            perf.editor_results(output)
        results = perf.editor_results(output + "history branch delta_bytes=0\n")
        self.assertEqual(results["history/300"], [{"live_MiB": 1}])
        self.assertEqual(results["BenchmarkScreen/100/80x25/Cached-16"],
                         [{"ns/op": 200, "B/op": 30, "allocs/op": 2}])
        self.assertNotIn("BenchmarkScreen", results)

    def test_workspace_geometry(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder) / "multi"
            perf.fixture(root, True)
            files = list(root.rglob("*.go"))
            self.assertEqual(len(files), 1001)
            self.assertEqual(len({path.parent for path in files}), 101)
            self.assertIn("Bench099_9_9", (root / "p099/file9.go").read_text())

    def test_missing_marker_and_eof(self):
        reader, writer = os.pipe()
        with os.fdopen(reader, "rb"), os.fdopen(writer, "wb") as stream:
            os.write(writer, b"wrong marker")
            with patch("performance.select.select", side_effect=[([reader], [], []), ([], [], [])]):
                with self.assertRaisesRegex(TimeoutError, "missing"):
                    perf.receive(reader, b"missing", 10)
            stream.close()
            with self.assertRaisesRegex(RuntimeError, "exited"):
                perf.receive(reader, b"missing", 10)

    def test_wrong_editor_does_not_count(self):
        for args in (["main.go"], ["."]):
            with self.subTest(args=args):
                self.check_wrong_editor(args)

    def check_wrong_editor(self, args):
        with patch("performance.launch", return_value=nullcontext((5, 10, 0))), \
                patch("performance.receive", side_effect=[b"NONAME.GO", perf.EDIT]), \
                patch("performance.os.write"):
            with self.assertRaisesRegex(RuntimeError, "main.go"):
                perf.startup(None, args)

    def test_legacy_directory_opens_the_same_file_before_editing(self):
        frames = [b"NONAME.GO", b"main.go", b"EntryPoint", perf.EDIT, perf.PROBLEM]
        with patch("performance.launch", return_value=nullcontext((5, 10, 0))), \
                patch("performance.receive", side_effect=frames), patch("performance.os.write") as write:
            perf.startup(None, ["."], legacy_directory=True)
            self.assertEqual([call.args[1] for call in write.call_args_list[:3]],
                             [b"\x14", b"main.go\r", perf.EDIT])

    def test_offline_notice_interrupts_diagnostic_wait(self):
        reader, writer = os.pipe()
        with os.fdopen(reader, "rb"), os.fdopen(writer, "wb"):
            os.write(writer, b"gopls offline")
            with self.assertRaisesRegex(RuntimeError, "gopls unavailable"):
                perf.receive(reader, perf.PROBLEM, 10)

    def test_unavailable_executable_closes_terminal(self):
        with tempfile.TemporaryDirectory() as folder:
            terminal = perf.Terminal(Path(folder), {})
            terminal.repo = Path(folder)
            with patch.object(terminal, "idle") as idle, patch(
                "performance.subprocess.Popen", side_effect=FileNotFoundError("tgo")
            ), self.assertRaises(FileNotFoundError):
                with perf.launch(terminal, []):
                    self.fail("Expected a launch failure")
            idle.assert_called_once_with(closing=True)

    def test_process_ownership_and_absent_server(self):
        rows = """12 1 0:00.10 10240 /tmp/app/tgo
13 12 1:02.50 65536 /tmp/app/gopls
14 12 0:00.00 4096 /tmp/app/go
15 1 0:00.45 51200 /tmp/app/gopls"""
        self.assertEqual(perf.processes(12, rows), {
            "tgo": (12, 0.10, 10), "gopls": (13, 62.5, 64)
        })
        self.assertEqual(perf.processes(12, rows.splitlines()[0]), {"tgo": (12, 0.10, 10)})
        with self.assertRaisesRegex(RuntimeError, "exited"):
            perf.processes(17, rows)

    def test_summary_counts_only_observed_processes(self):
        with patch("sys.stdout", new_callable=io.StringIO) as output:
            perf.summary("idle", [{"rss": 11}, {"rss": 13, "gopls": 50}])
        self.assertIn("rss  12.000  [11.000, 13.000]  n=2", output.getvalue())
        self.assertIn("gopls  50.000  [50.000, 50.000]  n=1", output.getvalue())
