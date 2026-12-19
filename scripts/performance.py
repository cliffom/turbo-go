"""Opt-in packaged and editor measurements. Run from the checkout under test."""

import argparse
from collections import defaultdict
from contextlib import contextmanager
import fcntl
from functools import partial
import json
import os
from pathlib import Path
import platform
import re
import select
import signal
from statistics import median
import struct
import subprocess
import tempfile
import termios
import time

from acceptance import Terminal, check, interrupt, prepare, run


EDIT = "Ω".encode()
PROBLEM = b"undefined: missing"
UNDO = b"\x1a"
FILE_END = b"\x11c"
PASTE_START, PASTE_END = b"\x1b[200~", b"\x1b[201~"
LIVE_PROBLEMS = b"\x0bp"
START_TIMEOUT = 10
DIAGNOSTIC_TIMEOUT = 45
SETTLE_SECONDS = 3
IDLE_SECONDS = 3
SAMPLE_INTERVAL = 0.1


def fixture(root, large):
    root.mkdir()
    (root / "go.mod").write_text("module example.org/multi\ngo 1.22\n")
    (root / "main.go").write_text("package main\nfunc EntryPoint() {}\nfunc main(){ EntryPoint() }\n")
    if large:
        for i in range(100):
            folder = root / f"p{i:03d}"
            folder.mkdir()
            for j in range(10):
                functions = "".join(f"func Bench{i:03d}_{j}_{k}() {{}}\n" for k in range(10))
                (folder / f"file{j}.go").write_text(f"package p{i:03d}\n{functions}")


def controlling_terminal():
    os.setsid()
    fcntl.ioctl(0, termios.TIOCSCTTY, 0)


@contextmanager
def launch(terminal, args):
    """Keep tmux polling and process sampling out of the timed input path."""
    master, slave = os.openpty()
    try:
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 25, 80, 0, 0))
        command = [terminal.tmp / "turbo-go/tgo", *args]
        start = time.monotonic()
        with subprocess.Popen(command, cwd=terminal.repo, env=terminal.env, stdin=slave,
                              stdout=slave, stderr=slave, preexec_fn=controlling_terminal) as child:
            os.close(slave)
            slave = None
            try:
                yield master, child.pid, start
            finally:
                child.terminate()
                # macOS can wait for the PTY output queue to drain on exit.
                os.close(master)
                master = None
                try:
                    child.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    child.kill()
                    raise
    finally:
        if slave is not None:
            os.close(slave)
        if master is not None:
            os.close(master)
        terminal.idle(closing=True)


def receive(fd, marker, timeout):
    deadline = time.monotonic() + timeout
    data = bytearray()
    while marker not in data:
        remaining = deadline - time.monotonic()
        if remaining <= 0 or not select.select([fd], [], [], remaining)[0]:
            raise TimeoutError(f"Timed out waiting for {marker!r}")
        chunk = os.read(fd, 65536)
        if not chunk:
            raise RuntimeError(f"IDE exited before {marker!r}")
        data.extend(chunk)
        if marker == PROBLEM and b"gopls offline" in data:
            raise RuntimeError("gopls unavailable during diagnostic measurement")
    return data


def startup(terminal, args, *, legacy_directory=False):
    named = bool(args)  # Both fixture directories have one root program.
    with launch(terminal, args) as (fd, _, start):
        first = receive(fd, b"\x1b[", START_TIMEOUT)
        output = time.monotonic()
        if legacy_directory:
            # Older directory launches start blank. Include the cost of
            # opening the same source before accepting an edit.
            os.write(fd, b"\x14")
            first += receive(fd, b"main.go", START_TIMEOUT)
            os.write(fd, b"main.go\r")
            first += receive(fd, b"EntryPoint", START_TIMEOUT)
        os.write(fd, EDIT)
        edited = receive(fd, EDIT, START_TIMEOUT)
        accepted = time.monotonic()
        title = b"main.go" if named else b"NONAME.GO"
        frame = first + edited
        check(title in frame and (b"EntryPoint" in frame) == named, f"Expected edit in {title!r}")
        check(b"gopls offline" not in frame, "gopls unavailable during startup")
        # Undo the marker, append a new error and show Live Problems.
        source = b"" if named else b"package main\n"
        os.write(fd, UNDO + FILE_END + PASTE_START + source + b"var _ = missing\n" + PASTE_END + LIVE_PROBLEMS)
        receive(fd, PROBLEM, DIAGNOSTIC_TIMEOUT)
        diagnostic = time.monotonic()
        return {name: (stamp - start) * 1000 for name, stamp in (
            ("output_ms", output), ("edit_ms", accepted), ("diagnostic_ms", diagnostic))}


def cpu_seconds(stamp):
    # BSD ps reports cumulative CPU time as [[dd-]hh:]mm:ss.cc.
    days, _, clock = stamp.rpartition("-")
    total = int(days or 0) * 86400
    return total + sum(float(v) * 60**i for i, v in enumerate(reversed(clock.split(":"))))


def processes(pid, listing):
    sample = {}
    for row in listing.splitlines():
        fields = row.split(None, 4)
        if len(fields) != 5:
            continue
        process, parent, elapsed, rss, command = fields
        if int(process) == pid:
            name = "tgo"
        elif int(parent) == pid and Path(command).name == "gopls":
            name = "gopls"
        else:
            continue
        sample[name] = (int(process), cpu_seconds(elapsed), int(rss) / 1024)
    check("tgo" in sample, "IDE exited during sampling")
    return sample


def resources(terminal, args):
    # Take process samples in a separate launch. Never type into the idle draft.
    with launch(terminal, args) as (fd, pid, start):
        def sample():
            return processes(pid, run("ps", "-axww", "-o", "pid=,ppid=,time=,rss=,comm="))

        peak = defaultdict(float)
        receive(fd, b"main.go" if args else b"NONAME.GO", START_TIMEOUT)
        while True:
            before = sample()
            for name, (_, _, rss) in before.items():
                peak[name] = max(peak[name], rss)
            if time.monotonic() - start >= SETTLE_SECONDS:
                break
            time.sleep(SAMPLE_INTERVAL)
        begin = time.monotonic()
        time.sleep(IDLE_SECONDS)
        after = sample()
        interval = time.monotonic() - begin
        check(before.keys() == after.keys(), "Process set changed while idle")
        check(not args or "gopls" in after, "No gopls for opened file")
        result = {"interval_s": interval, "gopls_present": int("gopls" in after)}
        for name, (process, seconds, rss) in after.items():
            check(process == before[name][0], f"{name} restarted during measurement")
            result[name + "_cpu_pct"] = 100 * (seconds - before[name][1]) / interval
            result[name + "_rss_MiB"] = rss
        for name, rss in peak.items():
            result[name + "_peak_MiB"] = rss
        return result


def summary(label, rows):
    print(label, flush=True)
    for key in sorted(set().union(*rows)):
        values = [row[key] for row in rows if key in row]
        print(f"  {key}  {median(values):.3f}  [{min(values):.3f}, {max(values):.3f}]  n={len(values)}", flush=True)


def live(count, legacy_directory):
    with tempfile.TemporaryDirectory(prefix="tgo-perf-", dir="/private/tmp") as folder:
        root = Path(folder)
        env = prepare(root)
        small, multi = root / "small", root / "multi"
        fixture(small, False)
        fixture(multi, True)
        terminal = Terminal(root, env)
        directory = partial(startup, legacy_directory=legacy_directory)
        cases = [
            ("bare", small, [], startup),
            ("directory", small, ["."], directory),
            ("file", small, ["main.go"], startup),
            ("multi-directory", multi, ["."], directory),
            ("multi-file", multi, ["main.go"], startup),
            ("idle-blank", small, [], resources),
            ("idle-multi-file", multi, ["main.go"], resources),
        ]
        print("80x25 packaged PTY, small 1 package/1 file, multi 101 packages/1001 files")
        print(f"RSS sampled every ~{SAMPLE_INTERVAL}s for {SETTLE_SECONDS}s, then CPU over {IDLE_SECONDS}s")
        try:
            for label, repo, args, measure in cases:
                terminal.repo = repo
                fresh, warm = [], []
                for _ in range(count):
                    with tempfile.TemporaryDirectory(dir=root) as home:
                        terminal.env = dict(env, HOME=home)
                        fresh.append(measure(terminal, args))
                        warm.append(measure(terminal, args))
                summary(label + " fresh", fresh)
                summary(label + " warm", warm)
        finally:
            terminal.cleanup()


def editor(count):
    print("Simulated editor, 100/10000/50000 lines and LongLine, 250ms per benchmark", flush=True)
    # Use the same history probe even for a checkout predating this script.
    benchmark = Path("internal/editor/benchmark_test.go")
    source = Path(__file__).resolve().parents[1] / benchmark
    with tempfile.TemporaryDirectory() as folder:
        overlay = Path(folder) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(benchmark.resolve()): str(source)}}))
        output = subprocess.check_output([
            "go", "test", "-overlay", overlay, "-run", "^TestRetainedHeap$", "-v",
            "-bench", "^Benchmark(Buffer|Screen)$", "-benchmem", "-benchtime=250ms",
            f"-count={count}", "./internal/editor", "./internal/ide",
        ], env=dict(os.environ, TGO_MEASURE_HISTORY="1", GOPROXY="off", GOWORK="off"),
            text=True, timeout=120 * count)
    for key, rows in editor_results(output).items():
        check(len(rows) == count, f"Incomplete measurements for {key}")
        summary(key, rows)


def editor_results(output):
    # Verbose Go output includes standalone benchmark names before the timed rows.
    results = defaultdict(list)
    for line in output.splitlines():
        if line.startswith("Benchmark") and line.endswith("allocs/op"):
            name, _, elapsed, _, size, _, allocations, _ = line.split()
            results[name].append({"ns/op": float(elapsed), "B/op": float(size),
                                  "allocs/op": float(allocations)})
        match = re.search(r"history (\w+) delta_bytes=(-?\d+)", line)
        if match:
            results["history/" + match[1]].append({"live_MiB": int(match[2]) / (1 << 20)})
    for prefix in ("BenchmarkScreen/", "BenchmarkBuffer/", "history/200", "history/250",
                   "history/300", "history/branch"):
        check(any(key.startswith(prefix) for key in results), f"Missing {prefix} measurements")
    return results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--runs", type=int, default=5, help="repetitions per workload (default 5)")
    parser.add_argument("--suite", choices=["live", "editor", "all"], default="all")
    parser.add_argument("--legacy-directory", action="store_true",
                        help="open main.go via Ctrl+T on baselines with blank directory launches")
    args = parser.parse_args()
    if args.runs < 1:
        parser.error("--runs must be positive")
    print("Revision", run("git", "rev-parse", "HEAD"), run("go", "version"))
    print("Harness", run("git", "-C", Path(__file__).resolve().parent, "describe", "--always", "--dirty"))
    print(platform.system(), platform.mac_ver()[0], platform.machine(),
          run("sysctl", "-n", "machdep.cpu.brand_string"), "Python", platform.python_version())
    print(f"{args.runs} repetitions, median [min, max]")
    if args.suite != "editor":
        live(args.runs, args.legacy_directory)
    if args.suite != "live":
        editor(args.runs)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, interrupt)
    main()
