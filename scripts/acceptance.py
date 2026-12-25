"""Exercise the packaged IDE on a clean archive of this repository's HEAD."""

import difflib
import json
import os
import re
from pathlib import Path
import shlex
import signal
import subprocess
import tempfile
import time

from graphics import GRAPHICS, STARTER


def run(*args, **kwargs):
    return subprocess.check_output(args, text=True, timeout=120, **kwargs).rstrip("\n")


def prepare(tmp):
    revision = run("git", "rev-parse", "HEAD")
    print("Testing", revision, run("tmux", "-V"), flush=True)
    run("tar", "-xzf", "dist/turbo-go-darwin-arm64.tar.gz", "-C", tmp)
    repo = tmp / "repo"
    repo.mkdir()
    run("git", "archive", "-o", tmp / "src.tar", revision)
    run("tar", "-xf", tmp / "src.tar", "-C", repo)
    app = tmp / "turbo-go"
    sdk = app / "go/bin/go"
    (tmp / "home").mkdir()
    # Delve tries to migrate the account's ~/.dlv even with a private HOME.
    # Prevent creation of its config directory before invoking even "version".
    (tmp / "config").mkdir()
    (tmp / "config/dlv").touch()
    (tmp / "telemetry").mkdir()
    (tmp / "telemetry/mode").write_text("off\n")
    env = dict(
        HOME=str(tmp / "home"),
        XDG_CONFIG_HOME=str(tmp / "config"),
        TMPDIR=str(tmp),
        TEST_TELEMETRY_DIR=str(tmp / "telemetry"),
        PATH="/usr/bin:/bin",
        LANG="en_US.UTF-8",
        TERM="xterm-256color",
        GOPROXY="off",
        GOWORK="off",
        GOTOOLCHAIN="local",
        GOFLAGS="-modcacherw",
    )
    info = run(sdk, "version", "-m", app / "tgo", env=env)
    if f"vcs.revision={revision}\n" not in info or "vcs.modified=false" not in info:
        raise RuntimeError("Repackage a clean HEAD with ./scripts/package.sh")
    print(run(sdk, "version", env=env), run(app / "dlv", "version", env=env))
    print(run(app / "gopls", "version", env=env))
    cache = Path(run("go", "env", "GOMODCACHE")) / "cache/download"
    run(sdk, "mod", "download", cwd=repo, env=dict(env, GOPROXY=cache.as_uri()))
    run(sdk, "mod", "verify", cwd=repo, env=env)
    return env


TARGET = "│./cmd/tgo"
EDITING = "Ctrl+R Run"
DEBUG_HINT = "Ctrl+P, R, D Debug"


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def check_sdk(tmp, env):
    app = tmp / "turbo-go"
    root = app / "go"
    sdk = root / "bin/go"
    for path in ("api", "test", "src/cmd/compile", "src/fmt/fmt_test.go", "src/runtime/testdata"):
        check(not (root / path).exists(), f"Unexpected SDK content: {path}")

    info = run(sdk, "version", "-m", app / "tgo", env=env)
    cvt = next(line.split() for line in info.splitlines() if line.split()[:2] == ["dep", "charm.land/cvt"])
    notices = app / "licenses" / f"{cvt[1]}@{cvt[2]}"
    for name in ("LICENSE", "NOTICE"):
        check((notices / name).stat().st_size > 0, f"Missing CVT {name}")
    for tool in ("tgo", "dlv", "gopls", "go/bin/go"):
        run("codesign", "--verify", "--strict", app / tool, env=env)

    # Keep this build separate from the IDE's cold caches and self-hosting module.
    offline = dict(env, GOCACHE=str(tmp / "sdk-cache"), GOMODCACHE=str(tmp / "sdk-modules"))
    run(sdk, "build", "std", cwd=tmp, env=offline)
    # Go builds nm from src/cmd on first use. A blanket exclusion breaks it.
    symbols = run(sdk, "tool", "nm", app / "tgo", cwd=tmp, env=offline)
    check(" T main.main" in symbols, "Missing IDE entry point in go tool nm output")
    print("PASS offline standard library build and on-demand go tool nm", flush=True)


class Terminal:
    def __init__(self, tmp, env):
        self.tmp = tmp
        self.repo = tmp / "repo"
        self.tmux = ["tmux", "-f", "/dev/null", "-S", str(tmp / "socket")]
        self.env = env

    def launch(self, *args, **overrides):
        env = dict(self.env, **overrides)
        command = "exec " + shlex.join([
            "/usr/bin/env", "-i", *(f"{k}={v}" for k, v in env.items()), *map(str, args)
        ])
        run(
            *self.tmux,
            "new-session",
            "-d",
            "-x",
            "80",
            "-y",
            "25",
            "-c",
            self.repo,
            command,
            ";",
            "set",
            "remain-on-exit",
            "on",
        )

    def start(self, target):
        self.launch(self.tmp / "turbo-go/tgo", "main.go")
        return self.expect(target, "main.go")

    def restore(self):
        self.launch(self.tmp / "turbo-go/tgo")
        self.expect("NONAME.GO")
        self.keys("C-p", "f", "w", ".", "Enter")
        self.expect(TARGET, "app.go", "main.go")

    def keys(self, *args):
        # Separate Esc from the next stroke so the terminal cannot encode Alt.
        while "Escape" in args:
            end = args.index("Escape") + 1
            run(*self.tmux, "send-keys", *args[:end])
            time.sleep(0.15)
            args = args[end:]
        if args:
            run(*self.tmux, "send-keys", *args)

    def expect(self, *parts, timeout=10, size=None, row=None, underline=None):
        # tmux emits SGR 4 or 4:style, optionally followed by color changes.
        if underline:
            pattern = re.compile(r"\033\[4(?::[1-5])?m(?:\033\[(?:[3459]\d|10\d)[\d;:]*m)*" + re.escape(underline))
        end = time.monotonic() + timeout
        while True:
            pane = run(*self.tmux, "capture-pane", "-pe" if underline else "-p")
            screen = re.sub(r"\033\[[\d;:]*m", "", pane) if underline else pane
            rows = screen.splitlines()
            # A resize can leave an old frame visible until tcell repaints.
            ready = not size or (
                len(rows) == size[1] and len(rows[1]) == size[0] and "Ctrl+R" in rows[-1]
            )
            content = screen if row is None else "\n".join(rows[row : row + 1])
            if underline and not pattern.search(pane):
                ready = False
            if ready and all(part in content for part in parts):
                return screen
            if time.monotonic() >= end:
                if underline:
                    raise RuntimeError(f"Expected {parts} with {underline!r} underlined\n{screen}")
                raise RuntimeError(f"Expected {parts}\n{screen}")
            time.sleep(0.1)

    def processes(self):
        ps = run("ps", "-axww", "-o", "pid=,command=")
        return [row for row in ps.splitlines() if str(self.tmp) + "/" in row]

    def idle(self, closing=False):
        for _ in range(50):
            jobs = [
                p
                for p in self.processes()
                if closing or "tgo-build-" in p or "dlv dap" in p or "/dlv " in p
            ]
            if not jobs:
                return
            time.sleep(0.1)
        raise RuntimeError(f"Debugger still running: {jobs}")

    def cleanup(self):
        subprocess.run([*self.tmux, "kill-server"], check=False, stderr=subprocess.DEVNULL, timeout=10)
        try:
            self.idle(closing=True)
        except RuntimeError:
            # HUP normally joins all workers. Reap stragglers scoped to this
            # private directory even if the IDE crashed while paused.
            for job in self.processes():
                pid, command = job.split(maxsplit=1)
                if command.startswith((str(self.tmp) + "/", "dlv dap --client-addr=")) or (
                    "/debugserver " in command and f"{self.tmp}/tgo-build-" in command
                ):
                    try:
                        os.kill(int(pid), signal.SIGKILL)
                    except ProcessLookupError:
                        pass
            raise

    def exit(self):
        self.keys("C-q", "q")
        for _ in range(100):
            status = run(*self.tmux, "display-message", "-p", "#{pane_dead}:#{pane_dead_status}")
            if status == "1:0":
                self.cleanup()
                return
            time.sleep(0.1)
        raise RuntimeError(f"Exit failed: {status}\n" + run(*self.tmux, "capture-pane", "-p"))

    def resize(self, width, height, hint=EDITING):
        run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
        if width == 40:
            self.expect("Too small to tile")
        else:
            self.expect(hint, size=(width, height))

    def debug(self, line, window):
        self.keys("C-p", "r", "d")
        first = self.expect(
            f"▶● {line:3}│",
            "clean := flags.Bool",
            " Locals ",
            'name: "tgo"',
            "main.go [read only]",
            TARGET,
            timeout=120,
        )
        jobs = self.processes()
        check(
            any("dlv dap --client-addr=unix:" in p for p in jobs)
            and any(p.split(maxsplit=1)[1].startswith(f"{self.tmp}/tgo-build-") for p in jobs),
            f"Missing live Delve or debuggee: {jobs}",
        )
        self.keys("C-p", "e", "?")
        capture("paused-help", self.expect("Help • Undo", "Stop the current job first", "Ctrl+C Stop"))
        self.keys("Escape")
        self.expect("Stop the current job first", "? Help")
        self.keys("Escape")
        self.expect("Enter Open")
        self.keys("Escape")
        self.expect(f"▶● {line:3}│", "O Step Over")
        self.keys("o")
        step = [
            f"▶  {line + 1:3}│",
            f"● {line:3}│",
            f"step  main.go:{line + 1}",
            "noMouse := flags.Bool",
            "clean = *false",
            "Ctrl+C Stop",
            TARGET,
        ]
        small = self.expect(*step)
        self.resize(132, 43, "Ctrl+R Continue")
        large = self.expect(*step, "no-mouse", "selection")
        self.resize(80, 25, "Ctrl+R Continue")
        self.expect(*step)
        self.keys("C-c")
        self.expect("Stopped", window, EDITING)
        self.idle()
        self.keys("Right")
        self.expect(TARGET, window, EDITING, "┐╔" if "app.go" in window else f"{line}:6")
        self.keys("Left")
        print("PASS live breakpoint, step and stop", line, line + 1, flush=True)
        return first, small, large

    def reopen(self, line, app_line):
        # Accept a smaller left tile. Leave the right one automatic on resize.
        self.keys("C-q", "Down", "Escape", "C-p", "w", "s", "Tab", "Up", "Up")
        self.expect("40×21  [1,1]")
        self.keys("Enter", "C-q", "Down", "Escape")
        parts = [TARGET, " 1/2 ", "main.go", " 2/2 ", "app.go", f"{line}:14", f"{app_line}:5"]
        before = self.expect(*parts, "┐╔", f"● {line:3}│", f"● {app_line:3}│")
        self.resize(132, 43)
        wide = self.expect(*parts, f"● {line:3}│", f"● {app_line:3}│")
        self.exit()

        folder = self.tmp / "home/Library/Application Support/turbo-go/workspaces"
        (state,) = folder.glob("*.json")
        saved = json.loads(state.read_text())
        left, right = saved["Windows"]
        check(
            saved["Tiled"]
            and not saved["Maximized"]
            and saved["Target"]["Dir"] == str(self.repo / "cmd/tgo")
            and left["Path"] == str(self.repo / "cmd/tgo/main.go")
            and right["Path"] == str(self.repo / "internal/ide/app.go")
            and left["Bounds"] == {"Min": {"X": 0, "Y": 1}, "Max": {"X": 40, "Y": 22}}
            and left["Depth"] < right["Depth"]
            and left["Top"] > 0
            and right["Top"] > 0,
            f"Unexpected workspace: {saved}",
        )
        self.launch(self.tmp / "turbo-go/tgo", ".")
        self.expect(*parts, "═ app.go ═", "repo│")
        for width, height, original in [(80, 25, before), (132, 43, wide)]:
            self.resize(width, height)
            actual = self.expect(*parts)
            # The two breakpoint dots and their footer hint are session-only.
            check(original.count("●") == 2, "Expected both breakpoints")
            check(DEBUG_HINT in original.splitlines()[-1], "Expected Debug in footer")
            expected = original.replace("●", " ").replace(DEBUG_HINT, " " * len(DEBUG_HINT))
            check(
                actual == expected,
                "\n".join(
                    difflib.unified_diff(
                        expected.splitlines(), actual.splitlines(), "before", "restored"
                    )
                ),
            )
            capture(f"restored-{width}", actual)
        self.keys("C-b")
        self.expect("Build successful", timeout=120)
        self.exit()
        check(json.loads(state.read_text()) == saved, "Workspace changed on round trip")
        self.restore()
        self.resize(40, 14)
        self.resize(132, 43)
        self.expect(TARGET, " 1/2 ", "main.go", " 2/2 ", "app.go")
        self.resize(80, 25)
        self.expect(TARGET, "┐╔", "a.reset()")
        self.exit()
        self.launch(self.tmp / "turbo-go/tgo", "--clean", ".")
        self.expect("Quick Open", "Project files")
        self.keys("Escape")
        self.expect("═ NONAME.GO ═", "repo│No target")
        self.exit()
        print("PASS directory restore, build, resize recovery and clean launch")

    def drafts(self):
        self.repo = self.tmp / "drafts"
        self.repo.mkdir()
        self.launch(self.tmp / "turbo-go/tgo")
        self.expect("NONAME.GO", "Ctrl+N New File")
        self.keys("package first", "C-n")
        self.expect("NONAME2.GO", " 2/2 ", "1:1 ")
        self.keys("package second", "C-s")
        capture("draft-save", self.expect("Save As", "Choose a file name for NONAME2.GO", "File name"))
        self.keys("wrong.go", "Escape")
        self.expect("NONAME2.GO *", "package second")
        check(not list(self.repo.iterdir()), "New File or cancelled Save wrote to disk")
        self.keys("C-p", "f", "l")
        self.expect("Save As", "Choose a file name for NONAME.GO")
        self.keys("one.go", "Enter")
        self.expect("Save As", "Choose a file name for NONAME2.GO")
        self.keys("two.go", "Enter")
        self.expect("two.go", "All changes saved")
        self.exit()
        files = {f.name: f.read_text() for f in self.repo.iterdir()}
        check(files == {"one.go": "package first", "two.go": "package second"}, "Wrong draft saved")
        print("PASS Ctrl+N drafts, cancel Save As and name each file in Save All", flush=True)

    def desktop(self):
        for width, height in [(80, 25), (132, 43), (40, 14)]:
            self.repo = self.tmp / f"launch{width}"
            self.repo.mkdir()
            (self.repo / "go.mod").write_text("module example.org/start\ngo 1.22\n")
            (self.repo / "main.go").write_text("package main\nfunc main() {}\n")
            self.start(f"│. (launch{width})")
            run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
            self.expect(EDITING, size=(width, height))
            self.keys("C-p", "f", "n", str(self.tmp / f"demo{width}"), "Enter")
            target = [f"│. (demo{width})"] if width >= 80 else []
            self.expect("answer += 2", *target)
            self.keys("C-p", "c", "b")
            self.expect("Build successful", timeout=120)
            self.keys("C-p", "r", "r")
            self.expect("Hello, Turbo Go! 42", "Program finished", timeout=120)
            self.keys("Escape")
            self.expect(EDITING, "answer += 2")
            self.keys("C-j", "8", "Enter")
            self.expect("8:1 ")
            self.keys("Right", "Right", "Right", "Right", "t", "C-b")
            self.expect("undefined: fmtt", timeout=120)
            self.keys("Enter")
            self.expect("8:5")
            self.keys("C-z", "C-b")
            self.expect("Build successful", timeout=120)
            self.keys("C-f", "Println", "Enter", "C-q", "g")
            self.expect("print.go [read only]", "Ctrl+F Find", timeout=45)
            self.keys("C-q", "l", "1", "Enter", "C-p", "s", "f")
            capture(f"preview-find-{width}", self.expect("Find • Read only", "Current file only"))
            self.keys("func Println(", "Enter", "C-f", "(", "Enter", "C-q", "]")
            self.expect("func Println(", "print.go [read only]", "Esc Back")
            self.keys("Escape")
            self.expect("8:9 ", EDITING)
            self.keys("Up", "C-p", "d", "b")
            capture(f"run-debug-{width}", self.expect("●", EDITING, DEBUG_HINT))
            self.keys("C-r")
            self.expect("Hello, Turbo Go! 42", "Program finished", timeout=120)
            self.keys("Escape", "C-p", "r", "d")
            capture(f"desktop-{width}", self.expect("▶●", "answer = 40", "Ctrl+C Stop", *target, timeout=120))
            self.keys("C-q", "f", "answer", "Enter", "C-q", ",", "Up", "Down")
            capture(f"inspect-{width}", self.expect("6:5 ", "▶●", "answer = 40", "Esc Finish", "Ctrl+C Stop"))
            self.keys("Escape", "C-j", "5", "Enter", "End", "C-p", "s", "m")
            self.expect("9:1 ", "answer = 40", "Ctrl+C Stop")
            self.keys("C-p", "d", "o")
            self.expect("answer = 42", "Ctrl+C Stop", *target)
            self.keys("i")
            self.expect("print.go", "Ctrl+C Stop")
            self.keys("C-j", "1", "Enter", "C-f", "func Println(", "Enter")
            self.expect("func Println(", "print.go", "Ctrl+C Stop")
            self.keys("C-f", "draft", "C-p")
            capture(f"find-destinations-{width}", self.expect("Find • Read only", "? Help Esc", "Ctrl+C Stop"))
            self.keys("?")
            self.expect("Help • Find", "Ctrl+C Stop")
            self.keys("C-c")
            self.expect("Stopped")
            self.keys("C-k", "t", "C-p", "r", "d")
            self.expect("▶    6│", "answer := 40", "Ctrl+C Stop", timeout=120)
            self.keys("C-r")
            self.expect("Hello, Turbo Go! 42", "Program finished")
            self.keys("Escape")
            self.exit()
            print(f"PASS New Project, repair and Delve at {width}×{height}", flush=True)

    def literal_directory(self):
        self.repo = self.tmp / "demo[1]"
        sibling = self.tmp / "demo1"
        for folder, module in [(self.repo, "requested"), (sibling, "sibling")]:
            folder.mkdir()
            (folder / "go.mod").write_text(f"module example.org/{module}\ngo 1.22\n")
            (folder / "main.go").write_text(
                f'package main\nfunc main() {{ println("HELLO {folder.name}") }}\n'
            )
        main = self.repo / "main.go"
        original = (sibling / "main.go").read_bytes()
        edited = main.read_text().replace("package main", "package main // edited")
        target = "│. (demo[1])"
        self.launch(self.tmp / "turbo-go/tgo", ".")
        capture("literal-directory", self.expect(target, "═ main.go ═", "demo[1]│", 'println("HELLO demo[1]")'))
        self.keys("End", " // edited", "C-s")
        self.expect("Saved main.go", "package main // edited")
        check(main.read_text() == edited, "Ctrl+S missed the requested module")
        self.keys("C-r")
        self.expect("HELLO demo[1]", "Program finished", timeout=120)
        self.keys("Escape")
        self.expect(EDITING)

        # A module without a Go entry should open its own manifest.
        empty = self.tmp / "empty[1]"
        empty.mkdir()
        (empty / "go.mod").write_text("module example.org/empty\ngo 1.22\n")
        (self.tmp / "empty1").mkdir()
        (self.tmp / "empty1/main.go").write_bytes(original)
        self.keys("C-o", str(empty), "Enter")
        self.expect("go.mod", "module example.org/empty", target)
        self.exit()
        check((sibling / "main.go").read_bytes() == original, "Sibling source changed")
        print("PASS literal directory, Ctrl+S, Run and manifest fallback", flush=True)

    def everyday(self):
        project = self.tmp / "everyday"
        exe = self.tmp / "turbo-go/tgo"
        self.launch(exe)
        self.expect("NONAME.GO")
        self.keys("C-p", "f", "n", str(project), "Enter")
        self.repo = project
        self.expect("answer += 2")
        self.keys("C-r")
        self.expect("Program finished", "Hello, Turbo Go! 42", timeout=120)
        self.keys("Escape")
        main = self.repo / "main.go"
        other = self.repo / "cmd/other/main.go"
        other.parent.mkdir(parents=True)
        other.write_text("package main\nfunc main() {}\n")
        self.keys("C-p", "f", "w", str(project), "Enter")
        self.expect("answer += 2", "│No target")
        switches = ["C-p", "o", "l", "C-p", "o", "a", "C-p", "o", "s"]
        self.keys(*switches, "C-p", "o", "t", "8", "Enter", "C-p", "c", "t")
        self.expect("Select Target", "./cmd/other")
        target = "│. (everyday)"
        self.keys("Home", "Enter")
        self.expect(target, EDITING)
        self.exit()

        self.launch(exe, ".")
        self.expect(target, "answer += 2")
        self.keys("C-p", "o")
        options = self.expect("Line Numbers", "Syntax Colors", "Automatic Identifier Completion")
        check("✓" not in options, "Option switches were reset")
        self.keys("t")
        self.expect("(•) 8")
        self.keys("r", "Enter", *switches)
        # Remove the blank before main so the addition changes line on Format.
        self.keys("C-j", "4", "Enter", "Delete", "C-j", "6", "Enter", "C-k", "t", "C-k", "1")
        self.expect("●   6│", "answer += 2")
        self.keys("C-g", "C-q", "1")
        self.expect("●   7│", "7:", target)
        self.keys("C-z")
        self.expect("●   6│")
        self.keys("C-y", "C-q", "1")
        self.expect("●   7│", "7:")
        self.keys("C-r")
        self.expect("Program finished", "Hello, Turbo Go! 42", timeout=120)
        self.keys("Escape", "C-p", "r", "d")
        self.expect("▶●   7│", "answer = 40", timeout=120)
        self.keys("o")
        self.expect("answer = 42")
        self.keys("C-r")
        self.expect("Program finished", "Hello, Turbo Go! 42")
        self.keys("Escape", "C-j", "1", "Enter", "End", " // local", "C-o", str(other), "Enter")
        self.expect("func main() {}", target)

        def back():
            self.keys("C-q", "1")
            return self.expect("File changed on disk", "Save a Copy")

        original = main.read_text()
        main.write_text(original + "// outside\n")
        capture("external-80", back())
        self.keys("Escape")
        self.expect("// local")
        self.keys("C-q", "Down", "Escape")
        back()
        self.keys("k")
        for key in ("C-s", "C-b", "C-r"):
            self.keys(key)
            self.expect("Cannot save", "changed on disk")
            self.keys("Escape")
            self.expect("// local", target)
        self.keys("C-q", "Down", "Escape")
        main.write_text(original + "// second\n")
        back()
        copy = self.repo / "rescue.txt"
        self.keys("c", str(copy), "Enter")
        self.expect("Saved copy", target)
        check("// local" in copy.read_text(), "Missing edits in recovery copy")
        self.keys("C-p", "f", "d", "r")
        self.expect("// second", target)
        self.keys("C-r")
        self.expect("Program finished", "Hello, Turbo Go! 42", timeout=120)
        self.keys("Escape")
        self.exit()
        print("PASS preferences, restored command, formatted marks, Delve and external edits", flush=True)

    def save_recovery(self):
        self.repo = self.tmp / "recovery"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/recovery\ngo 1.22\n")
        main = self.repo / "main.go"
        original = b'package main\r\nfunc main() { println("RECOVERED") }\n'
        main.write_bytes(original)
        main.chmod(0o444)
        self.start("│. (recovery)")
        self.keys("End", " // edited", "C-r")
        self.expect("Cannot save main.go", "read-only", "Save a Copy")
        check(main.read_bytes() == original, "Run replaced protected source")
        main.chmod(0o750)
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-b")
        self.expect("mixed line endings", "Ctrl+S")
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-s")
        capture("mixed-endings", self.expect("Mixed line endings", "Windows CRLF", "Save a Copy"))
        self.keys("c")
        self.expect("New file will use LF endings")
        self.keys("Escape")
        self.expect("Mixed line endings", "Windows CRLF")
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-s", "c")
        self.expect("New file will use LF endings")
        self.keys("rescue.txt", "Enter")
        self.expect("Saved copy", "package main // edited")
        edited = original.replace(b"main\r\n", b"main // edited\n")
        check((self.repo / "rescue.txt").read_bytes() == edited, "Incorrect recovery copy")
        check(main.read_bytes() == original, "Copy changed original")
        self.keys("C-s", "w")
        self.expect("Saved main.go")
        check(main.read_bytes() == edited.replace(b"\n", b"\r\n"), "Wrong line endings")
        check(main.stat().st_mode & 0o777 == 0o750, "Changed executable mode")
        self.keys("C-r")
        self.expect("RECOVERED", "Program finished", timeout=120)
        self.keys("Escape")
        self.expect(EDITING)
        self.exit()
        print("PASS protected Run, mixed endings, recovery copy and retry", flush=True)

    def inspection(self):
        # The caller is deliberately unopened. Its x differs from the callee's
        # at both stops, so selecting the wrong goroutine frame is observable.
        self.repo = self.tmp / "inspection"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/inspection\ngo 1.22\n")
        src = "package main\nfunc add(x int) int {\n\ty := 3\n\tx += 2\n\treturn x + y\n}\n"
        (self.repo / "main.go").write_text(src)
        (self.repo / "caller.go").write_text(
            'package main\nimport "fmt"\nfunc main() {\n\tx := 7\n\tn := add(40)\n\tfmt.Println(x, n)\n}\n'
        )
        self.start("│. (inspection)")
        line = self.breakpoint(src, "x +=")

        def launch(key):
            self.keys("C-p", "r", key)
            self.expect(f"▶● {line:3}│", "x = 40", timeout=120)

        def watches(*values):
            self.keys("C-p", "d", "l")
            self.expect("Variables", "Enter Back")
            self.keys("Tab", "Tab", "Enter")
            pane = self.expect("Watches", "Expressions", *values)
            self.keys("Escape")
            self.expect("O Step Over")
            return pane

        for mode, key in (("ordinary", "d"), ("terminal", "b")):
            launch(key)
            if mode == "ordinary":
                self.keys("C-p", "d", "w", "C-u", "x + 10", "Enter")
                self.expect("x + 10 = 50")
                self.keys("C-p", "d", "w", "C-u", "y + 1", "Enter")
            watches("x + 10 = 50", "y + 1 = 4")
            self.keys("o")
            self.expect(f"▶  {line + 1:3}│", "x + 10 = 52")
            self.keys("C-p", "d", "e", "C-u", "x + 1", "Enter")
            self.expect("x + 1 = 43")
            self.keys("Escape")
            checked = watches("x + 10 = 52", "y + 1 = 4")
            check("x + 1 =" not in checked, "Evaluate added a watch")
            capture(f"watches-{mode}", checked)
            self.keys("C-p", "d", "c")
            capture(f"stack-{mode}", self.expect("Call Stack", "main.add", "main.main", "caller.go:5"))
            self.keys("Down", "Enter")
            capture(f"caller-{mode}", self.expect("caller.go [read only]", "◆", "x = 7", "x + 10 = 17"))
            self.keys("C-p", "d", "e", "C-u", "x + 1", "Enter")
            self.expect("x + 1 = 8")
            self.keys("Escape")
            self.keys("Escape")
            self.expect(f"▶  {line + 1:3}│", "x + 10 = 52")
            self.keys("C-p", "d", "c", "Down", "Enter")
            self.expect("caller.go", "x + 10 = 17")
            # The step must return from add, even though main is selected.
            self.keys("C-p", "d", "u")
            self.expect("step  caller.go:", "x + 10 = 17", "▶")
            watches("x + 10 = 17", "y + 1 = Unable to evaluate", "could not find symbol")
            self.keys("C-r")
            if mode == "terminal":
                self.expect("Program finished", EDITING)
                self.keys("C-q", "u")
            self.expect("7 45")
            self.keys("Escape")
            restored = self.expect(EDITING, "main.go")
            check(" 1/2 " not in restored, "Borrowed caller opened a window")
            launch(key)
            watches("x + 10 = 50", "y + 1 = 4")
            self.keys("C-c")
            self.expect("Stopped", EDITING)
            self.idle()

        other = self.tmp / "fresh"
        other.mkdir()
        (other / "go.mod").write_text("module example.org/fresh\ngo 1.22\n")
        (other / "main.go").write_text(src + "\nfunc main() { println(add(40)) }\n")
        self.keys("C-p", "f", "w", str(other / "main.go"), "Enter")
        self.expect("│. (fresh)", "println(add(40))")
        self.breakpoint(src, "x +=")
        launch("d")
        empty = watches("(no watches)")
        check("x + 10" not in empty and "y + 1" not in empty, "Watches crossed workspaces")
        self.keys("C-c")
        self.expect("Stopped", EDITING)
        self.idle()
        self.exit()
        print("PASS caller inspection, evaluation, Step Out and watch refresh in both modes", flush=True)

    def inspect_locals(self):
        self.repo = self.tmp / "locals"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/locals\ngo 1.22\n")
        (self.repo / "main.go").write_text(
            'package main\nfunc main() {\n    a, b, c, d, e := 1, 2, 3, 4, 5\n'
            '    f := "01234567890123456789012345678901234567890123456789東京"\n'
            '    println(a, b, c, d, e, f)\n}\n'
        )
        self.start("│. (locals)")
        self.keys("C-j", "5", "Enter", "C-k", "t", "C-p", "r", "d")
        self.expect("▶●", "1–4 of 6", timeout=120)
        self.keys("C-p", "d", "l", "End")
        capture("locals-80", self.expect("Variables", "6 / 6", 'f = "0123'))
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        self.expect("F  E  S  B  R", "6 / 6", "Variables")
        self.keys("Right", "Right", "Right", "Right")
        capture("locals-40", self.expect("6 / 6", '東京"'))
        self.keys("C-p", "?")
        self.expect("Read the values")
        self.keys("Escape")
        self.expect("6 / 6", '東京"')
        self.keys("Tab")
        buttons = self.expect("▶«Back»")
        check("←→ Scroll" not in buttons, buttons)
        self.keys("BTab")
        self.expect("▶ Variables", "6 / 6", '東京"')
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        self.keys("Home")
        capture("locals-132", self.expect("File  Edit", "1 / 6", "a = 1", '東京"'))
        self.keys("Escape", "o")
        self.expect("main.go:6", " Locals ", "Ctrl+C Stop")
        self.keys("C-p", "d", "l", "C-p", "?", "C-c")
        self.expect("Stopped", EDITING)
        self.idle()
        self.exit()
        print("PASS paused locals, long values, help, resize, step and Stop", flush=True)

    def diagnostics(self):
        self.repo = self.tmp / "errors"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/errors\ngo 1.22\n")
        (self.repo / "main.go").write_text("package main\nfunc main() { demo() }\n")
        helper = self.repo / "helper.go"
        source = "package main\nfunc demo() {\n  answer := 40\n  answer += 2\n  println(xanswer, answer)\n}\n"
        helper.write_text(source)
        target = "│. (errors)"
        self.start(target)
        self.keys("C-b")
        self.expect(" Messages ", "undefined: xanswer", "E Explain", timeout=120)
        self.keys("e")
        capture("explain", self.expect("Help • Explain", "Undefined name", "undefined: xanswer"))
        self.keys("Escape", "p")
        follow = ("Preview • helper.go", "5:11  Read only", "▶ Messages • Follow")
        capture("preview-80", self.expect(*follow))
        self.keys("C-p", "h", "a")
        self.expect("About", "Enter OK")
        self.keys("Escape")
        self.expect(*follow)
        self.keys("Escape")
        self.expect("main.go", " Messages ", "P Preview")
        self.keys("C-p", "c", "l", "Enter")
        self.expect("helper.go", "5:11 ", " Messages ", EDITING)
        self.keys("C-p", "w", "t", "Right", "BSpace")
        capture("panel-80", self.expect("┐╔", "helper.go *", "println(answer, answer)", " Messages ", target))
        self.keys("C-b")
        self.expect("Build successful", " Messages ", timeout=120)
        fixed = source.replace("xanswer", "answer")
        check(helper.read_text() == fixed, "Failed to save repair")
        self.resize(132, 43)
        self.keys("x", "C-k", "p")
        screen = self.expect("▶ Live Problems", "undefined: xanswer", "E Explain", timeout=45)
        # Use the actual footer position for a click on Explain.
        x = screen.splitlines()[-1].index("E Explain") + 1
        self.keys("-l", f"\033[<0;{x};43M\033[<0;{x};43m")
        self.expect("Help • Explain", "Undefined name", "undefined: xanswer")
        self.keys("Escape", "Space")
        capture("preview-132", self.expect("Preview • helper.go", "println(xanswer, answer)", "5:11  Read only"))
        check(helper.read_text() == fixed, "Preview saved the buffer")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        capture("preview-40", self.expect("F  E  S  B  R  C", "5:11  Read only", "▶ Live Problems", "println(xanswer, answer)"))
        self.keys("C-p", "h", "a")
        self.expect("About", "Enter OK")
        self.keys("Enter")
        self.expect("5:11  Read only", "▶ Live Problems", "println(xanswer, answer)")
        self.keys("Escape", "Enter")
        self.expect(EDITING, "Too small to tile")
        self.resize(80, 25)
        self.keys("C-z", "Up", "C-k", "t")
        self.expect("Breakpoint set", "┐╔", " Live Problems ", "No problems reported", timeout=45)
        self.keys("C-p", "r", "d")
        paused = self.expect("▶●", "answer = 40", "Ctrl+C Stop", timeout=120)
        check("Live Problems" not in paused, "Panel covered Locals")
        self.keys("o")
        self.expect("answer = 42")
        self.keys("C-r")
        self.expect("Program finished", "42")
        self.keys("Escape", "C-p", "c", "l", "l")
        check("Live Problems" not in self.expect(EDITING, "┐╔", target), "Failed to hide panel")
        self.exit()
        print("PASS diagnostic panel, preview, explanations, repair and Delve", flush=True)

    def organize_imports(self):
        self.repo = self.tmp / "imports"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/imports\ngo 1.22\n")
        main = self.repo / "main.go"
        src = ('package main\n\nimport (\n\tout "fmt" // keep\n\t"os"\n)\n\n'
               'func main(){ out.Println(trings.ToUpper("東京")) }\n')
        main.write_text(src)
        self.start("│. (imports)")
        self.keys("C-f", "trings.ToUpper", "Enter", "s", "C-p", "o", "g")
        self.keys("C-p", "e", "z")
        updated = self.expect("Imports organized", "main.go *", 'out "fmt" // keep',
                              '"strings"', "東京", "strings.ToUpper", timeout=45)
        capture("imports-80", updated)
        check('"os"' not in updated, updated)
        self.keys("C-z")
        self.expect('"os"', "strings.ToUpper")
        self.keys("C-y", "C-p", "e", "z")
        self.expect("Imports unchanged", '"strings"', timeout=45)
        check(main.read_text() == src, "Organize Imports saved the source")
        self.keys("C-z", "C-z")
        self.expect('"os"', "(trings.ToUpper", EDITING)
        self.exit()
        print("PASS Organize Imports, unsaved edit, alias, restart, undo and retry", flush=True)

    def gutter(self):
        self.repo = self.tmp / "gutter"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/gutter\ngo 1.22\n")
        src = 'package main\nfunc main() {\n\tprintln("A long line of text", missing)\n}\n'
        main = self.repo / "main.go"
        main.write_text(src)
        self.start("│. (gutter)")
        self.keys("C-j", "3", "Enter")
        row = "║     3│    println"
        capture("gutter-80", self.expect(row, "undefined: missing", underline="missing", timeout=45))
        self.keys("C-p", "o", "l")
        self.expect("║   │    println", "3:1 ", underline="missing")
        self.keys("C-p", "o", "l")
        self.expect(row)
        # The diagnostic starts beyond the right edge at 40 columns.
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        capture("gutter-40", self.expect("║  !  3│    println", "3:1 ", size=(40, 14)))
        self.keys("C-u")
        self.expect("Problem Details", "undefined: missing")
        self.keys("Escape", "End")
        self.expect("║     3│", "missing)", underline="missing")
        self.keys("Home")
        self.expect("║  !  3│    println")
        self.resize(132, 43)
        capture("gutter-132", self.expect(row, underline="missing"))
        self.exit()
        check(main.read_text() == src, "Gutter navigation changed the source")
        print("PASS numbered gutter, inline diagnostics, compact fallback and Problem Details", flush=True)

    def graphics_examples(self):
        app = self.tmp / "turbo-go"
        self.repo = self.tmp / "example projects"
        self.repo.mkdir()
        offline = dict(CGO_ENABLED="0", GOMODCACHE=str(self.tmp / "example-modules"))
        env = dict(self.env, **offline)
        self.launch(app / "tgo", **offline)
        self.expect("NONAME.GO")
        self.keys("// keep draft", "C-p", "f", "m", "g")
        self.expect("Graphics Examples", "Hello Graphics", "Brick Breaker")
        drawings = [
            ("house", "Draw a House", "Shape a roof and a window.", ("roof peak", "FillPolygon", "window radius")),
            ("pie", "Pie Chart", "Compare a circle and an oval.", ("90 to 60", "PieSlice", "Sector", "white arcs")),
            ("scoreboard", "Text Scoreboard", "Align scores with TextSize.", ("TOP SCORES", "1000", "TextSize")),
            ("roadmap", "Road Map", "Draw a road and a dotted trail.", ("9 to 5", "LineDashed", "LineDotted")),
            ("quilt", "Patchwork Quilt", "Fill patches with patterns.", ("0b00111100", "FillHorizontal", "FillVertical")),
            ("skyline", "Skyline", "Use pens for walls and lights.", ("48 to 72", "gap", "LineBy", "MoveBy")),
            ("dashboard", "Split-Screen Dashboard", "Plot two graphs with View.", ("leftPeak", "24 to 48", "rightTop", "44 to 56")),
            ("confirm", "Confirm Quit", "Pause before quitting.", ("N to resume", "Y to quit", "HandleClose")),
            ("coloring", "Coloring Book", "Compare two fill rules.", ("R to reset", "Boundary", "openBorder")),
            ("technical", "Technical Drawing", "Style the rims and axes.", ("2 to 4", "0b11000000", "axes")),
            ("arcade", "Arcade Title Screen", "Align text with guide marks.", ("Arcade5x7", "BitmapFace", "1000")),
            ("tileeditor", "Tile Editor", "Capture and stamp a tile.", ("C captures", "source blue", "in memory", "L reloads", "-png garden.png")),
        ]
        for width, height in [(132, 43), (40, 14), (80, 25)]:
            self.keys("Home")
            run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
            self.expect("Choose", row=height - 1)
            pane = self.expect("› Hello Graphics", "Graphics Examples")
            capture(f"examples-{width}", pane)
            self.keys("End")
            for slug, name, description, _ in reversed(drawings):
                capture(f"{slug}-{width}", self.expect("› " + name, description))
                self.keys("Up")
            capture(f"drawing-layers-{width}", self.expect("› Drawing Layers", "Reuse a changing flower."))
            self.keys("Up")
            capture(f"drawing-sprites-{width}", self.expect("› Drawing Sprites", "Capture hollow and shaded tiles."))
        self.keys("Up")
        capture("sprites-80", self.expect("› Pixel Sprites", "Graphics Examples"))
        self.keys("Up", "C-p", "?")
        self.expect("paddle", "Space")
        self.keys("Escape", "Down", "C-p", "?")
        capture("sprites-help-80", self.expect("MustNewSprite panics", "Use NewSprite", "palette color", "Add a space"))
        self.keys("Escape", "Down", "C-p", "?")
        capture("drawing-sprites-help-80", self.expect("first Sprite()", "fill color"))
        self.keys("Escape", "Down", "C-p", "?")
        capture("drawing-layers-help-80", self.expect("taking the snapshot", "Which flowers change", "DrawCanvas"))
        self.keys("Escape", "Enter", str(self.repo), "C-p", "?")
        capture("drawing-layers-directory-help-80", self.expect("Help • New Graphics Project", "Drawing Layers",
                                                              "LightRed", "LightBlue", "Ctrl+P, F, M, G"))
        self.keys("Escape", "Enter")
        self.expect("already exists")
        self.keys("Escape")
        self.expect("› Drawing Layers")
        for slug, name, _, hints in drawings:
            self.keys("Down", "C-p", "?")
            capture(f"{slug}-help-80", self.expect(name, *hints, "Ctrl+P, F, M, G"))
            self.keys("Escape", "Enter", slug, "C-p", "?")
            capture(f"{slug}-directory-help-80", self.expect("Help • New Graphics Project", name, *hints, "Ctrl+P, F, M, G"))
            self.keys("Escape")
            self.expect("Example • " + name, slug)
            self.keys("Escape")
            self.expect("› " + name)
        self.keys("Escape")
        self.expect("// keep draft", "NONAME.GO *")

        names = ["Hello Graphics", "Color Palette", "Random Lines", "Mandelbrot",
                 "Bouncing Ball", "Starfield", "Paint", "Brick Breaker", "Pixel Sprites", "Drawing Sprites",
                 "Drawing Layers"]
        names.extend(name for _, name, _, _ in drawings)
        for index, name in enumerate(names):
            self.keys("C-p", "f", "m", "g", *(["Down"] * index), "Enter")
            self.expect("Example • " + name)
            self.keys(name, "Enter")
            target = f"│. ({name})"
            self.expect("main.go", target, EDITING, timeout=30)
            project = self.repo / name
            run(app / "go/bin/go", "build", "-o", self.tmp / name, ".", cwd=project, env=env)
            print("PASS offline example", name, flush=True)
            if name in ("Hello Graphics", "Bouncing Ball"):
                self.debug_graphics(project, target, name == "Bouncing Ball")
        self.keys("C-p", "w", "1")
        self.expect("NONAME.GO *", "// keep draft", target)
        self.keys("C-a", "BSpace")
        self.expect("NONAME.GO", EDITING)
        self.exit()

    def debug_graphics(self, project, target, moving):
        source = (project / "main.go").read_text().splitlines()
        statement = "x, dx = step" if moving else "screen.Circle("
        line = next(i for i, row in enumerate(source, 1) if statement in row)
        before, after = ("x = 320", "x = 323") if moving else ("radius = 20", "radius = 40")

        def locals_value(value):
            self.keys("C-p", "d", "l")
            pane = self.expect(" Locals ", " " + value, "Enter Back")
            self.keys("Escape")
            self.expect("O Step Over")
            return pane

        def stop():
            self.keys("C-c")
            pane = self.expect("Stopped", EDITING, target, "●", f"{line}:1 ")
            check(" Locals " not in pane, "Stale graphics Locals")
            self.idle()

        def toggle(row, status):
            self.keys("C-j", str(row), "Enter", "C-k", "t")
            self.expect("Breakpoint " + status, f"{row}:1 ")

        if moving:
            # Continue to the end of this frame. The next needs window focus.
            end = next(i for i, row in enumerate(source, 1) if "return true" in row)
            toggle(end, "set")
        toggle(line, "set")
        self.keys("C-p", "r", "d")
        self.expect("▶●", " Locals ", timeout=120)
        locals_value(before)
        check(any("dlv dap --client-addr=unix:" in p for p in self.processes()), "No Delve")
        self.keys("o")
        self.expect("step  main.go:", " Locals ")
        if not moving:
            # Step Over returns to the loop header. Inspect radius in the next iteration.
            self.keys("C-r")
            self.expect("▶●", after)
        stepped = locals_value(after)
        capture("moving-step" if moving else "drawing-step", stepped)
        self.keys("C-r")
        if moving:
            self.expect(f"▶● {end:3}│", " Locals ")
            locals_value("y = 242")
        else:
            for radius in range(60, 201, 20):
                self.expect("▶●", f"radius = {radius}")
                self.keys("C-r")
            self.expect("Enter Send", "Ctrl+D EOF")
        stop()
        toggle(line, "cleared")
        if moving:
            toggle(end, "cleared")
        color = next(i for i, row in enumerate(source, 1) if "graphics.Yellow)" in row)
        self.keys("C-j", str(color), "Enter", "End", "Left", *(["BSpace"] * len("Yellow")), "LightCyan")
        self.expect("graphics.LightCyan)", "main.go *")
        self.keys("C-r")
        self.expect("Enter Send", "Ctrl+D EOF", timeout=120)
        check("graphics.LightCyan)" in (project / "main.go").read_text(), "Old example source")
        self.keys("C-c")
        self.expect("Stopped", target)
        self.idle()
        print(f"PASS live graphics Delve {before} to {after}, resume, Stop and rerun", flush=True)

    def graphics_pin(self, sdk, env):
        starter = self.tmp / "repo" / STARTER
        manifest = json.loads(run(sdk, "mod", "edit", "-json", cwd=starter, env=env))
        return next(dep["Version"] for dep in manifest["Require"] if dep["Path"] == GRAPHICS)

    def graphics(self):
        app = self.tmp / "turbo-go"
        self.repo = self.tmp / "graphics projects"
        self.repo.mkdir()
        source = self.repo / "drawing"
        binary = self.tmp / "exported drawing"
        offline = dict(CGO_ENABLED="0", GOMODCACHE=str(self.tmp / "empty-modules"))
        self.launch(app / "tgo", **offline)
        self.expect("NONAME.GO", "Ctrl+P Menu")
        self.keys("C-p", "f")
        pane = self.expect("New Graphics Project")
        y, row = next((i, r) for i, r in enumerate(pane.splitlines(), 1) if "New Graphics Project" in r)
        x = row.index("New Graphics Project") + 1
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m")
        self.expect("New Graphics Project", "Enter Create")
        for width, height in [(40, 14), (132, 43), (80, 25)]:
            run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
            pane = self.expect("Enter Create", row=height - 1)
            check("New Graphics Project" in pane, "Graphics dialog did not resize")
            capture(f"graphics-{width}", pane)
        self.keys("Escape", "C-p", "f", "g", str(source), "Enter")
        self.expect("screen.Circle(", "graphics.Yellow)", "│. (drawing)", timeout=30)
        main = source / "main.go"
        original = main.read_text()
        line = next(i for i, row in enumerate(original.splitlines(), 1) if "screen.Circle(" in row)
        self.keys("C-j", str(line), "Enter", "Home", "Right", *(["Right"] * len("screen.")), "C-q", "h")
        self.expect("Circle outlines", timeout=90)
        self.keys("Escape", "C-q", "g")
        self.expect("shapes.go", "func (c *Canvas) Circle", "│. (drawing)", timeout=45)
        self.keys("C-q", "p")
        self.expect("main.go", "screen.Circle(")

        def run_and_stop():
            self.keys("C-r")
            self.expect("Enter Send", "Ctrl+D EOF", timeout=120)
            self.keys("C-c")
            self.expect("Stopped", EDITING)
            self.idle()

        def export():
            self.keys("C-p", "c", "a", "C-u", str(binary), "Enter")

        run_and_stop()
        export()
        self.expect("Built ", timeout=120)
        first = binary.read_bytes()
        export()
        self.expect("Replace Executable")
        self.keys("Enter", "Escape")
        check(binary.read_bytes() == first, "Cancel changed the export")
        self.keys("C-j", str(line), "Enter", "End", "Home", "Right", *(["Right"] * len("screen.")), "x")
        self.expect("screen.xCircle", "main.go *")
        self.keys("C-p", "o", "g", "C-k", "p")
        self.expect("Live Problems", "xCircle", timeout=90)
        check(main.read_text() == original, "Language restart saved the typo")
        self.keys("Escape")
        for action in ("C-b", "C-r", "export"):
            if action == "export":
                export()
                self.expect("Replace Executable")
                self.keys("r")
            else:
                self.keys(action)
            self.expect(" Messages ", "xCircle", f"main.go:{line}:", timeout=120)
            self.idle()
            self.keys("Enter")
            self.expect("screen.xCircle", EDITING)
        check(binary.read_bytes() == first, "Failed build replaced the export")
        self.keys("C-z", "End", "Left", *(["BSpace"] * len("Yellow")), "LightCyan")
        self.expect("graphics.LightCyan)")
        run_and_stop()
        export()
        self.expect("Replace Executable")
        self.keys("r")
        self.expect("Built ", timeout=120)
        self.exit()
        check(binary.read_bytes() != first, "Export did not change after the edit")
        check("graphics.LightCyan)" in main.read_text(), "Run did not save the new color")

        moved = self.tmp / "moved drawing"
        source.rename(moved)
        env = dict(self.env, **offline, GOCACHE=str(self.tmp / "cold-cache"))
        sdk = app / "go/bin/go"
        pin = self.graphics_pin(sdk, env)
        build = json.loads(run(sdk, "version", "-m", "-json", binary, cwd=moved, env=env))
        linked = next((dep["Version"] for dep in build["Deps"] if dep["Path"] == GRAPHICS), None)
        check(linked == pin, f"Expected {GRAPHICS} {pin} in export, got {linked}")
        run(sdk, "list", "-deps", ".", cwd=moved, env=dict(env, GOCACHE=str(self.tmp / "list-cache")))
        start = time.monotonic()
        run(sdk, "build", "-o", self.tmp / "normal", ".", cwd=moved, env=env)
        cold = time.monotonic() - start
        run(sdk, "build", "-gcflags=all=-N -l", "-o", self.tmp / "debug", ".", cwd=moved, env=env)
        with subprocess.Popen([binary], cwd=self.tmp, env=env) as drawing:
            try:
                drawing.wait(timeout=2)
            except subprocess.TimeoutExpired:
                drawing.terminate()
            else:
                raise RuntimeError("Export closed before the window could be used")
        self.repo = moved
        self.launch(app / "tgo", "main.go", EBITENGINE_GRAPHICS_LIBRARY="invalid", **offline)
        self.expect("graphics.LightCyan)", "│. (moved drawing)")
        self.keys("C-r")
        self.expect(" Messages ", "exit status", timeout=120)
        self.idle()
        self.keys("Escape", "C-q", "u")
        self.expect("unsupported graphics")
        self.keys("Escape")
        self.exit()
        # Exercise the moved module with the bundled server missing in this private unpack.
        hidden = self.tmp / "disabled-gopls"
        (app / "gopls").rename(hidden)
        try:
            self.launch(app / "tgo", "main.go", **offline)
            self.expect("main.go", "graphics.LightCyan)", "│. (moved drawing)")
            self.keys("C-b")
            self.expect("Build successful", timeout=120)
            run_and_stop()
            self.exit()
        finally:
            hidden.rename(app / "gopls")
        print(f"PASS offline graphics, move, debug build, export and missing gopls, cold build {cold:.1f}s", flush=True)

        library = moved / "vendor" / GRAPHICS
        resolved = run(sdk, "list", "-f", "{{.Dir}}", GRAPHICS, cwd=moved, env=env)
        check(library.samefile(resolved), "Graphics resolved outside the moved project")
        check((library / "LICENSE").read_bytes() == (app / "LICENSE").read_bytes(), "Missing MIT notice")
        check(f'"{GRAPHICS}"' in original, "Starter did not import Turbo Graphics")
        # A running graphics program still owns its ordinary stdin/stdout.
        (moved / "main.go").write_text(f'''package main
import (
    "fmt"
    "log"
    graphics "{GRAPHICS}"
)
func main() {{
    screen, err := graphics.New(640, 480)
    if err != nil {{ log.Fatal(err) }}
    go func() {{
        var word string
        if _, err := fmt.Scanln(&word); err == nil {{ fmt.Println("received", word) }}
    }}()
    err = screen.Animate(func(in graphics.Input) bool {{
        screen.FillCircle(320, 240, 16, graphics.Yellow)
        return true
    }})
    if err != nil {{ log.Fatal(err) }}
}}
''')
        self.launch(app / "tgo", "main.go", **offline)
        self.expect("screen.Animate", "│. (moved drawing)")
        for word in ("first", "again"):
            self.keys("C-r")
            self.expect("Enter Send", timeout=120)
            self.keys(word, "Enter")
            self.expect("received " + word)
            self.keys("Escape")
            self.expect("main.go [read only]", "Ctrl+C Stop")
            self.keys("C-c")
            self.expect("Stopped", EDITING)
            self.idle()
        self.exit()
        print("PASS offline animation examples, terminal input, Stop and rerun", flush=True)

    def language(self):
        self.repo = self.tmp / "language"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/language\ngo 1.22\n")
        src = 'package main\nimport "fmt"\nfunc main() { fmt.Println("hello") }\n'
        main = self.repo / "main.go"
        main.write_text(src)
        self.start("│. (language)")
        self.keys("C-f", "fmt.Println", "Enter", "Right", "Right", "Right", "t")
        self.expect("undefined: fmtt", timeout=45)
        # Only terminate the server in this disposable unpacked archive.
        server = str(self.tmp / "turbo-go/gopls")
        servers = [p.split(maxsplit=1) for p in self.processes()]
        (pid,) = [int(pid) for pid, cmd in servers if cmd == server]
        os.kill(pid, signal.SIGKILL)
        self.expect("gopls restarting", "main.go *")
        self.keys("t", "C-k", "p")
        self.expect(" Live Problems ", "undefined: fmttt", timeout=45)
        check(main.read_text() == src, "Restart saved the buffer")
        self.keys("Escape")
        self.expect(EDITING)
        self.resize(132, 43)
        self.keys("C-k", "p")
        capture("problems", self.expect(" Live Problems ", "undefined: fmttt"))
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-z", "C-z", "C-p", "o", "g", "C-b")
        self.expect("Build successful", timeout=120)
        check(main.read_text() == src, "Restart lost undo history")
        self.exit()
        print("PASS packaged gopls crash, unsaved edits, undo and build", flush=True)

    def command_palette(self):
        self.launch(self.tmp / "turbo-go/tgo")
        self.expect("NONAME.GO", EDITING)
        # Legacy Ctrl+/ arrives as the ASCII unit separator.
        self.keys("-H", "1f")
        self.keys("save")
        pane = self.expect("Command Palette", "› File → Save ", "Save As", "Ctrl+S")
        capture("palette-80", pane)
        self.keys("Down", "Right")
        self.expect("Search   Save As")
        self.keys("Escape", "C-q", "/", "brkp")
        self.expect("› Debug → Toggle Breakpoint", "Ctrl+K, T")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        capture("palette-40", self.expect("F  E  S  B", "Command Palette", "Ctrl+K, T"))
        self.keys("Enter")
        self.expect("●", EDITING)
        self.keys("C-p", "s", "k", "breakpoint")
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        pane = self.expect("Window  Help", "› Debug → Clear Breakpoint")
        capture("palette-132", pane)
        y, row = next((i, r) for i, r in enumerate(pane.splitlines(), 1) if "› Debug" in r)
        x = row.index("Debug") + 1
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m" * 2)
        self.expect("Breakpoint cleared", EDITING)
        self.exit()
        print("PASS command palette shortcuts, completion, resize and mouse", flush=True)

    def window_selector(self):
        self.repo = self.tmp / "windows"
        self.repo.mkdir()
        for name in ("client/main.go", "server/main.go", "settings.go"):
            path = self.repo / name
            path.parent.mkdir(exist_ok=True)
            path.write_text("package main\n")
        self.launch(self.tmp / "turbo-go/tgo", "client/main.go")
        self.expect("main.go", EDITING)
        for i, name in enumerate(("server/main.go", "settings.go"), 2):
            self.keys("C-o", str(self.repo / name), "Enter")
            self.expect(f" {i}/{i} ", name)
        self.keys("-l", "\033[200~// draft\033[201~")
        self.keys("C-n")
        self.expect("NONAME.GO", " 4/4 ")
        # Inject the modified period that extended keyboards report via CSI-u.
        self.keys("-l", "\033[46;5u")
        capture("windows-80", self.expect("Window Selector", "client/main.go", "server/main.go",
                                         "settings.go *", "› ✓  4  NONAME.GO", "1–9 Jump"))
        self.keys("mng", "Down")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        capture("windows-40", self.expect("F  E  S  B", "2 / 2", "server/main.go", "Esc Cancel"))
        self.keys("Enter")
        self.expect("server/main.go", " 2/4 ")
        self.keys("C-p", "w", "w", "stg")
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        capture("windows-132", self.expect("Window  Help", "1 / 1", "3  settings.go *"))
        self.keys("3")
        self.expect(" 3/4 ", "// draft", EDITING)
        self.keys("C-z")
        self.expect("│package main")
        self.exit()
        print("PASS Window Selector filter, arrows and numeric focus", flush=True)

    def browse(self):
        self.repo = self.tmp / "browse"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/browse\ngo 1.22\n")
        src = 'package main\nconst Value = 42\nfunc main() { println("🙂", Value) }\n'
        main = self.repo / "main.go"
        main.write_text(src)
        self.start("│. (browse)")
        self.keys("C-p", "b", "w", "Value")
        capture("symbols-80", self.expect("Workspace Symbols", "const", "main.go:2", timeout=45))
        self.keys("Enter")
        self.expect("2:7 ", EDITING)
        self.keys("C-p", "b", "r")
        capture("references-80", self.expect("Decl", "Use", "main.go:3", "Value) }", timeout=45))
        self.keys("Down", "Enter")
        self.expect("3:29 ", EDITING)
        self.keys("C-p", "b", "l")
        self.expect("Reference Results", "2 / 2")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        capture("references-40", self.expect("Reference Results", "2 / 2", "F  E  S  B"))
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        capture("references-132", self.expect("Reference Results", "2 / 2", "Window  Help"))
        self.keys("Escape", "C-q", "p")
        self.expect("2:7 ", EDITING)
        self.keys("X", "C-p", "b", "l")
        self.expect("Stale results")
        self.keys("Escape", "C-p", "b", "p", "XValue")
        capture("symbols-132", self.expect("Package Symbols", "XValue", "main.go:2", timeout=45))
        self.keys("Escape", "C-z")
        self.expect("const Value = 42", EDITING)
        self.exit()
        check(main.read_text() == src, "Browse saved the buffer")
        print("PASS symbols, Unicode references, recall and stale results", flush=True)

    def documentation(self):
        self.repo = self.tmp / "documentation"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/documentation\ngo 1.22\n")
        src = 'package main\nimport "log"\nfunc main() { log.Fatal("example") }\n'
        main = self.repo / "main.go"
        main.write_text(src)
        self.start("│. (documentation)")
        self.keys("C-f", "log.Fatal(", "Enter", *(["Right"] * len("log.Fatal(")), "C-q", "h")
        page = self.expect("func log.Fatal", "equivalent to Print", "os.Exit(1).", "See also", timeout=45)
        check("file:" not in page and "[Print]" not in page, "Raw gopls reference in help")
        self.keys("Tab")
        capture("documentation", self.expect("›Print", "Enter Follow", "↑↓ Select"))
        self.keys("Down")
        self.expect("›os.Exit", "Enter Follow")
        self.keys("Up")
        self.expect("›Print")
        self.keys("Up")
        self.expect("↑↓ Scroll")
        self.keys("Tab")
        self.expect("›Print", "Enter Follow")
        self.keys("Enter")
        self.expect("func Print(", "Print calls Output")
        self.keys("Escape")
        self.expect("func log.Fatal", "›Print")
        # The Tab hint routes a real mouse click through the keyboard binding.
        self.keys("-l", "\033[<0;12;25M\033[<0;12;25m")
        self.expect("›os.Exit", "Enter Follow")
        self.keys("Enter")
        self.expect("func Exit(")
        self.keys("Escape")
        self.expect("func log.Fatal", "›os.Exit")
        self.keys("Escape")
        self.expect(EDITING)
        check(main.read_text() == src, "Documentation modified the source")
        self.exit()
        print("PASS packaged documentation links and history", flush=True)

    def tab_width(self):
        self.repo = self.tmp / "tabs"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/tabs\ngo 1.22\n")
        main = self.repo / "main.go"
        src = "package main\nfunc main() {\n\tanswer := 42\n\tprintln(answer, xanswer)\n}\n"
        main.write_text(src)
        self.start("│. (tabs)")
        self.keys("C-j", "3", "Enter", "Right")
        self.expect("3:5 ")
        self.keys("C-p", "o", "t", "8")
        capture("tabs-80", self.expect("Tab Width", "|        name", "« Apply »"))
        self.keys("C-p", "?")
        self.expect("Help • Tab Width")
        self.keys("Escape", "Enter")
        screen = self.expect("3:9 ", EDITING)
        # Click the last cell of the tab, then move across it with the keyboard.
        x = screen.splitlines()[4].index("answer")
        self.keys("-l", f"\033[<0;{x};5M\033[<0;{x};5m")
        self.expect("3:1 ")
        self.keys("Right", "C-b")
        self.expect(" Messages ", "main.go:4:18: undefined: xanswer", timeout=120)
        self.keys("Enter")
        self.expect("4:25 ", EDITING)
        self.keys(*(["Left"] * 8), "C-q", "g")
        self.expect("3:9 ", timeout=45)
        self.keys("C-p", "o", "t", "2")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        capture("tabs-40", self.expect("F  E  S  B  R", "Tab Width", "|  name", "«Apply»"))
        self.keys("Escape")
        self.expect("3:9 ", EDITING)
        self.resize(132, 43)
        self.keys("C-p", "o", "t", "r")
        capture("tabs-132", self.expect("Tab Width", "|    name", "(•) 4"))
        self.keys("Enter", "C-s")
        self.expect("3:5 ", EDITING)
        self.exit()
        check(main.read_bytes() == src.encode(), "Changed source bytes while adjusting tabs")
        print("PASS tab width preview, mouse, compiler and gopls jumps, reset and cancel", flush=True)

    def bookmarks(self):
        self.repo = self.tmp / "marks"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/marks\ngo 1.22\n")
        (self.repo / "main.go").write_text(
            'package main\nimport "example.org/marks/helper"\nfunc main() { helper.Call() }\n'
        )
        helper = self.repo / "helper/helper.go"
        helper.parent.mkdir()
        # A printf diagnostic that still compiles and can stop in Delve.
        src = 'package helper\nimport "fmt"\nfunc Call() {\n  fmt.Printf("%d", "x")\n}\n'
        helper.write_text(src)
        target = "│. (marks)"
        self.start(target)
        self.keys("C-p", "h", "h", "Tab", "End", "Enter")
        self.expect("Bookmarks in editable source", "Undo/Redo")
        self.keys("Escape", "Escape")
        self.expect(EDITING)
        self.keys("C-j", "3", "Enter", "C-o", str(helper), "Enter", "C-p", "w", "t")
        self.expect("┐╔", "helper.go", "main.go")
        for attempt, (width, height) in enumerate([(80, 25), (132, 43), (80, 25)]):
            self.resize(width, height)
            self.keys("C-q", "Down", "Escape", "C-d", "s1", "C-d", "s2", "C-q", "Down", "Escape")
            self.keys("C-j", "4", "Enter", "End", " //x" if attempt == 0 else "x")
            self.expect("  3│func main", "helper.go *", "//" + "x" * (attempt + 1))
            self.keys("C-d", "s2")
            self.expect("Move bookmark 2?")
            self.keys("Enter", "C-d", "1")
            self.expect("╗┌", "  3│func main", target)
            self.keys("C-d", "2", "C-d", "c2")
            self.expect("Clear bookmark 2?")
            self.keys("Escape")
            self.expect("Clear Bookmark", "▶ 2 ")
            self.keys("Escape")
            self.expect(EDITING, "┐╔", "   4│  fmt.Printf", "4:3", "helper.go *", underline="%d", timeout=45)
            check(helper.read_text() == src, "Bookmark jump saved the helper")
            if width == 132:
                self.keys("C-d", "1")
                self.expect("╗┌", target)
                self.resize(40, 14)
                self.resize(80, 25)
                self.keys("C-d", "2")
                self.expect("┐╔", "   4│  fmt.Printf", underline="%d")
            if attempt == 2:
                break
            self.keys("C-d", "c1", "Enter", "C-d", "c2", "Enter")
            self.expect("Bookmark 2 cleared")

        self.keys("C-k", "t", "C-k", "t")
        self.expect("Breakpoint cleared", "   4│  fmt.Printf", underline="%d")
        self.keys("C-k", "t", "C-d", "s3")
        self.expect("●   4│  fmt.Printf", "Bookmark 3 set", underline="%d")
        self.keys("C-d")
        self.expect("2  #2 helper.go *:4", "3  #2 helper.go *:4")
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-d", "c3", "Enter")
        self.expect("Bookmark 3 cleared")
        self.keys("C-d")
        capture("marks-list", self.expect("1  #1 main.go:3", "2  #2 helper.go *:4", "3  Empty"))
        self.keys("Escape")
        capture("marks-tiled", self.expect(EDITING, "●   4│  fmt.Printf", "Bookmark 3 cleared", underline="%d"))
        self.keys("C-p", "r", "d")
        capture("marks-paused", self.expect("▶●   4│  fmt.Printf", " Locals ", target, underline="%d", timeout=120))
        self.keys("C-r")
        self.expect("Program finished", "%!d(string=x)")
        self.keys("Escape")
        self.exit()
        print("PASS tiled bookmarks, unsaved jumps, diagnostics and live breakpoint", flush=True)

    def comments(self):
        self.repo = self.tmp / "comments"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/comments\ngo 1.22\n")
        main = self.repo / "main.go"
        src = "package main\nfunc main() {\n\tπ := 1\n\t// note\n\tprintln(π)\n}"
        main.write_text(src)
        self.start("│. (comments)")
        self.keys("C-j", "3", "Enter", "S-Down", "S-Down", "C-p", "e", "End")
        capture("comments-80", self.expect("› Toggle Comment", "Enter Choose"))
        self.keys("Enter")
        self.expect("// π := 1", "// // note", "println(π)", "main.go *")
        self.keys("C-p", "e", "o")
        self.expect("═ main.go ═", f"{self.repo.name}│", EDITING)
        self.keys("C-z")
        self.expect("// π := 1", "// // note")
        self.keys("C-y")
        self.expect("═ main.go ═", f"{self.repo.name}│")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        self.expect("F  E  S  B  R")
        self.keys("C-p", "e", "End", "?")
        capture("comments-40", self.expect("Toggle Comment", "Add //"))
        self.keys("Escape", "C-p")
        self.resize(132, 43)
        self.keys("C-j", "5", "Enter", "C-p", "e", "o")
        capture("comments-132", self.expect("// println(π)", "main.go *"))
        self.keys("C-z")
        self.expect("═ main.go ═", f"{self.repo.name}│")
        check(main.read_text() == src, "Toggle Comment wrote to disk")
        self.exit()
        print("PASS Toggle Comment, mixed selection, undo, redo and compact help", flush=True)

    def productivity(self):
        self.repo = self.tmp / "editing"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/editing\ngo 1.22\n")
        main = self.repo / "main.go"
        src = "package main\nfunc main() { // }\n\tπ := 42\n\tprintln(π)\n}\n"
        main.write_text(src)
        helper = self.repo / "helper.go"
        helper.write_text("package main\n// helper\n")
        target = "│. (editing)"
        self.start(target)
        self.keys("C-o", str(helper), "Enter", "C-p", "w", "t")
        self.expect("┐╔", "helper.go")
        self.resize(40, 14)
        for width, height in [(80, 25), (132, 43)]:
            self.resize(width, height)
            self.keys("C-j", "2", "Enter", "End", "C-w")
            self.expect("═ main.go ═", f"{self.repo.name}│", EDITING)
            self.keys("C-p", "f", "e")
            self.expect("helper.go", "2:10", target)
            self.keys("C-q", "Down", "Escape", "C-j", "2", "Enter", *(["Right"] * 12), "C-]")
            self.expect("5:1")
            self.keys("C-]", "End", "Enter")
            self.expect("3:5")
            self.keys("}")
            self.expect("3:2")
            self.keys("C-z", "C-z", "C-j", "3", "Enter", "C-k", "t", "C-k", "d")
            self.expect("●   3│    π := 42", "4:1 ")
            self.expect("π := 42", row=5)
            self.keys("C-k", "l", "C-j", "3", "Enter", "End", "C-k", "Left")
            self.expect("3:10")
            self.keys("C-z", "Home", "C-k", "Right")
            # The parser supplies an empty diagnostic range for the missing name.
            self.expect("3:1 ", "●!  3│ := 42")
            self.keys("C-z", "Home", "S-Down", "Tab")
            self.expect("●   3│        π := 42")
            self.keys("BTab")
            self.expect("●   3│    π := 42")
            self.keys("C-j", "3", "Enter", "End", "BTab")
            self.expect("●   3│π := 42", "3:8 ")
            self.keys("Home", "Tab")
            self.expect("●   3│    π := 42", "3:5 ")
            self.keys("End", "Tab", "BTab")
            self.expect("3:12 ", "●   3│    π := 42")
            self.keys("Home", "C-k", "t", "C-p", "f", "a", "draft", "C-p", "?")
            capture(f"context-{width}", self.expect("Help • Save As", "Ctrl+P, F, A", "? Shortcuts"))
            self.keys("?")
            self.expect("Help • Shortcuts", "Ctrl+P")
            self.keys("Escape")
            self.expect("? Shortcuts")
            self.keys("Escape")
            self.expect("draft", "Enter Save")
            self.keys("Escape")
            self.expect(EDITING)
            self.keys("End", "x", "C-w", "C-p", "?")
            self.expect("Help • Unsaved changes", "Earlier saves stand")
            self.keys("Escape")
            self.expect("D Discard")
            self.keys("Escape")
            self.expect(EDITING)
            self.keys("C-z")
            self.expect("  3│    π := 42", target)
            self.keys("C-p", "e")
            capture(f"edit-{width}", self.expect("Duplicate", "Ctrl+K, ←", "Shift+Tab"))
            self.keys("C-p")
            self.expect(EDITING)
            self.keys("C-q", "Down", "Escape")
        self.keys("C-q", "Down", "Escape", "C-j", "4", "Enter", "End")
        run(*self.tmux, "set-buffer", "; _ = missing")
        run(*self.tmux, "paste-buffer", "-p")
        self.keys("C-b")
        self.expect(" Messages ", "undefined: missing", timeout=120)
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-q", "n")
        self.expect("Messages ", "wrapped", "4:")
        self.resize(80, 25)
        self.keys("Home", "C-q", "v")
        self.expect("Messages ", "wrapped", "4:21")
        self.keys("C-k", "p")
        self.expect(" Live Problems ", "undefined: missing", timeout=45)
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-q", "n")
        self.expect("Live Problems ", "wrapped")
        self.keys("C-z", "C-b")
        self.expect("Build successful", timeout=120)
        check(main.read_text() == src, "Edit and repair changed source bytes")
        self.exit()
        print("PASS editing, bracket pairs, help, reopen, error navigation and repair", flush=True)

    def mouse_selection(self):
        self.repo = self.tmp / "mouse"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/mouse\ngo 1.22\n")
        main, other = self.repo / "main.go", self.repo / "other.go"
        src = "package main\n// 東京e\u0301 tail\nfunc main() {}\n"
        main.write_text(src)
        other.write_text("package main\n// alpha_2.end\n")
        self.start("│. (mouse)")
        self.keys("C-o", str(other), "Enter", "C-p", "w", "t")
        tiled = self.expect("┐╔", "// 東京", "// alpha_2.end")
        y, row = next((i, s) for i, s in enumerate(tiled.splitlines(), 1) if "// 東京" in s)
        x = row.index("// 東京") + 4
        # Cross into the other tile, then reverse past the original anchor.
        self.keys("-l", f"\033[<0;{x+5};{y}M\033[<32;76;{y}M\033[<32;{x};{y}M\033[<0;{x};{y}m")
        self.keys("Z")
        capture("selection-80", self.expect("main.go *", "// Z tail", "// alpha_2.end"))
        self.keys("C-z", "C-p", "w", "a")
        # Cascaded frames stop short of the rightmost column.
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        self.expect("Ctrl+/ Commands", EDITING, "mouse│", row=42)
        self.keys("C-q", "Down", "Escape")
        cascade = self.expect("// alpha_2.end", "other.go", "main.go")
        y, row = next((i, s) for i, s in enumerate(cascade.splitlines(), 1) if "alpha_2.end" in s)
        x = row.index("alpha_2.end") + 2
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m" * 2)
        self.keys("Z")
        capture("selection-132", self.expect("other.go *", "// Z.end"))
        self.keys("C-z", "C-p", "w", "t")
        self.expect("┐╔", "// alpha_2.end")
        self.resize(40, 14)
        self.resize(80, 25)
        self.expect("// 東京", "// alpha_2.end")
        self.exit()
        check(main.read_text() == src, "Mouse selection wrote source")
        print("PASS tiled Unicode drag, overlap double-click, undo and compact recovery", flush=True)

    def dialogs(self):
        # Use a separate module to keep extra files out of the search fixture.
        self.repo = self.tmp / "dialogs"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/dialogs\ngo 1.22\n")
        (self.repo / "main.go").write_text("package main\nfunc main() {}\n")
        folder = self.repo / "sample"
        folder.mkdir()
        (folder / "one.txt").write_text("first row\n")
        (folder / "two.txt").write_text("second row\n")
        for i in range(17):
            (self.repo / f"item{i:02}.txt").write_text("row\n")
        self.start("│. (dialogs)")
        self.keys("C-j", "2")
        capture("line", self.expect("Go to Line", "▶ Line number", "Valid range", "« OK »"))
        self.keys("Enter", "C-o")
        browser = self.expect("Folders and files", "sample/", "[../]", "Open: ", "Folder  ", "1 / 20")
        capture("open", browser)
        # Grab the top of the thumb. A midpoint drag must give the same
        # viewport from either direction, even when row 10 was already visible.
        y, row = next((i, row) for i, row in enumerate(browser.splitlines(), 1) if "█" in row)
        x = row.index("█") + 1
        self.keys("-l", f"\033[<0;{x};{y}M")
        for offset, selected in [(2, 10), (4, 20), (2, 10)]:
            self.keys("-l", f"\033[<32;{x};{y + offset}M")
            dragged = self.expect(f"{selected} / 20")
            top = next(i for i, row in enumerate(dragged.splitlines(), 1) if "█" in row)
            check(top == y + offset, "Scrollbar did not follow the pointer")
        capture("open-drag", dragged)
        self.keys("-l", f"\033[<0;{x};{y + 2}m")
        self.keys("Home", "C-p", "?")
        help_screen = self.expect("Help • Open", "▶« Back »")
        check(help_screen.count("▶") == 1 and help_screen.count("«") == 1, "Parent retained focus in help")
        self.keys("Escape", "Escape")
        self.expect("▶ Folders and files", "1 / 20")
        self.keys("BTab")
        self.keys("sample", "Tab")
        self.expect("▶ Folders and files", "sample/", "Ctrl+B Browse")
        run(*self.tmux, "resize-window", "-x", "29", "-y", "9")
        self.expect("Resize to")
        self.keys("Enter")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        capture("open-compact", self.expect("▶ Folders and files", "[Browse]", "sample/"))
        self.keys("C-p", "?", "?")
        capture("shortcuts-compact", self.expect("Help • Shortcuts", "Ctrl+B Browse", "Run", "Stop", "Ctrl+C"))
        self.keys("Escape")
        self.expect("Help • Open")
        self.keys("Escape", "Escape")
        self.expect("▶ Folders and files", "[Browse]", "sample/")
        self.keys("C-b")
        self.expect("one.txt", "two.txt")
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        large = self.expect("one.txt", "two.txt", "[ Browse ]", "Open: ", "10 bytes")
        capture("open-132", large)
        self.keys("C-y")
        capture("open-history", self.expect("▶ History", "sample", "Enter Select"))
        self.keys("Escape")
        self.expect("▶ Path", "Ctrl+Y History")
        self.keys("Tab", "two")
        capture("open-prefix", self.expect("▶ Folders and files", "› two.txt", "11 bytes"))
        self.keys("Home")
        self.expect("› one.txt", "10 bytes")
        # Send a real SGR mouse press and release to the second file row.
        y, line = next((i, row) for i, row in enumerate(large.splitlines(), 1) if "two.txt" in row)
        x = line.index("two.txt") + 1
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m")
        self.expect("› two.txt", "▶ Folders and files", "11 bytes")
        self.keys("Enter")
        self.expect("second row", EDITING)
        self.resize(80, 25)

        def position(screen, label):
            y, row = next((i, row) for i, row in enumerate(screen.splitlines(), 1) if label in row)
            return f"{row.index(label) + 1};{y}"

        self.keys("C-o")
        pos = position(self.expect("Folders and files", "one.txt"), "one.txt")
        self.keys("-l", f"\033[<0;{pos}M\033[<0;{pos}m" * 2)
        self.expect("first row", EDITING)
        self.keys("C-w")
        self.expect("two.txt", "second row")
        self.keys("C-d")
        capture("bookmarks", self.expect("Jump to Bookmark", "0  Empty"))
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("End", "!", "C-w")
        decision = self.expect("Unsaved • two.txt", "[ Discard ]▄", "« Save »")
        capture("unsaved", decision)
        pos = position(decision, "Discard")
        self.keys("-l", f"\033[<0;{pos}M")
        held = self.expect("Unsaved • two.txt", "[ Discard ] ")
        check("[ Discard ]▄" not in held, "Discard retained its shadow while pressed")
        capture("pressed", held)
        self.keys("-l", "\033[<32;2;2M\033[<0;2;2m")
        self.expect("Unsaved • two.txt", "[ Discard ]▄", "« Save »")
        self.keys("Tab")
        capture("discard-focused", self.expect("▶« Discard »", "[ Save ]", "Enter Discard"))
        close = position(self.expect("[■]", "Enter Discard"), "[■]")
        self.keys("-l", f"\033[<0;{close}M\033[<0;{close}m")
        self.expect("second row!", EDITING)
        self.keys("C-z")
        self.expect("second row", EDITING)
        self.exit()
        print("PASS modal focus, compact recovery, Browse, path history, name lookup, PTY double-click, drag-off and close box", flush=True)

    def search(self):
        self.repo = self.tmp / "search"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/search\ngo 1.22\n")
        main = self.repo / "main.go"
        src = "package main\nfunc main() {}\n// count COUNT counter\n"
        main.write_text(src)
        notes = self.repo / "notes.txt"
        notes.write_text("東京 Count\n")
        target = "│. (search)"
        self.start(target)
        self.keys("C-p", "s", "r", "count", "BTab")
        replace = self.expect("▶« Help »", "New text")
        y, row = next((i, row) for i, row in enumerate(replace.splitlines(), 1) if "New text" in row)
        x = row.index("New text") + 1
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m")
        self.keys("total")
        self.expect("▶ New text", "total")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        compact = self.expect("▶ New ", "count", "total", "«OK» [Change All]")
        capture("replace-compact", compact)
        # Click the gap before Change All, then check Ctrl+A, the retired G and modified L.
        y, row = next((i, row) for i, row in enumerate(compact.splitlines(), 1) if "[Change All]" in row)
        x = row.index("[Change All]")  # SGR columns start at 1.
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m")
        self.keys("C-a", "Tab", "g", "M-l", "w")
        self.expect("▶ [x] Words", "count", "total")
        self.keys("w", "BTab")
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        capture("replace-132", self.expect("▶ New text", "count", "total", "[ Change All ]"))
        self.keys("Escape")
        self.expect("Ctrl+P Menu", "// count COUNT counter")
        self.resize(80, 25)
        self.keys("C-f", "count", "C-p", "o", "c", "w")
        capture("find", self.expect("[ ] Case sensitive", "[x] Whole words only", "Current file"))
        self.keys("Enter", "C-l")
        self.expect("3:10 ", target)
        self.keys("C-q", ",", "Down", "Up", "Escape")
        self.expect("3:4 ")
        self.keys("Home", "S-End", "C-q", "a", "Down")
        history = self.expect("▶ History", "› count", "Enter Select")
        capture("history", history)
        y, row = next((i, row) for i, row in enumerate(history.splitlines(), 1) if "› count" in row)
        x = row.index("count") + 1
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m" * 2)
        capture("history-double-click", self.expect("▶ Text to find", "count", "New text", "Change All"))
        self.keys("Down")
        self.expect("▶ History", "› count", "Enter Select")
        self.keys("Enter", "Tab", "total", "Tab", "p", "Tab", "Tab", "s")
        capture("search-options", self.expect("(•) Selected text", "L Change All", "Text to find", "count", "New text", "total", "[x] Prompt on replace"))
        self.keys("Enter")
        capture("search-review", self.expect("Confirm Replacement", "2 pending", "A All Remaining"))
        self.keys("r", "s")
        self.expect("// total COUNT counter", "main.go *")
        self.keys("C-q", "i", "count", "Enter")
        capture("search-files", self.expect("2 matches in 2 files", "main.go:3:10", "notes.txt:1:4"))
        self.keys("End", "Enter")
        self.expect("notes.txt", "1:6 ", target)
        self.keys("C-q", "i", "Tab", "v")
        capture("previous-results", self.expect("P Previous results", "Find in Files"))
        self.keys("p")
        self.expect("› notes.txt:1:4", "2 matches in 2 files")
        self.keys("Escape")
        self.resize(132, 43)
        self.keys("C-q", "i", "Tab", "p")
        capture("search-files-132", self.expect("› notes.txt:1:4", "2 matches in 2 files"))
        self.keys("Escape")
        self.expect("Ctrl+P Menu", "notes.txt")
        self.keys("C-q", "Down", "Escape", "C-z")
        self.expect("// count COUNT counter", "main.go", target)
        check(main.read_text() == src, "Search wrote the source file")
        self.exit()
        print("PASS search, selection, history, review, unsaved workspace hits and undo", flush=True)

    def exit_status(self):
        self.repo = self.tmp / "status"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/status\ngo 1.22\n")
        (self.repo / "main.go").write_text(
            'package main\nimport "os"\nfunc main() {\n'
            '    println("before exit")\n    os.Exit(7)\n}\n'
        )
        self.start("│. (status)")
        for debug in (False, True):
            if debug:
                self.keys("C-j", "5", "Enter", "C-k", "t", "C-p", "r", "d")
                self.expect("▶●", " Locals ", timeout=120)
            self.keys("C-r")
            self.expect(" Messages ", "exit status 7", "Failed", timeout=120)
            self.keys("Escape", "C-q", "u")
            self.expect("before exit", "Esc Editor")
            self.keys("Escape")
            self.idle()
        self.exit()
        print("PASS Run and Delve report exit status 7 and preserve output", flush=True)

    def full_screen(self):
        source = self.repo
        try:
            for name, fixture in (("grid", "ide/testdata/grid"), ("tty", "runner/testdata/tty")):
                self.repo = self.tmp / name
                self.repo.mkdir()
                (self.repo / "go.mod").write_text(f"module example.org/{name}\ngo 1.22\n")
                src = (source / "internal" / fixture / "main.go").read_text()
                (self.repo / "main.go").write_text(src)
                self.start(f"│. ({name})")
                if name == "grid":
                    self.terminal_grid(src)
                else:
                    self.terminal_input(src)
                self.exit()
        finally:
            self.repo = source
        print("PASS offline terminal grid, hidden resize, mouse, raw input and live Delve", flush=True)

    def breakpoint(self, src, statement):
        line = next(i for i, text in enumerate(src.splitlines(), 1) if statement in text)
        self.keys("C-j", str(line), "Enter", "C-k", "t")
        self.expect(f"● {line:3}│", "Breakpoint set")
        return line

    def terminal_grid(self, src):
        def grid(width, height):
            pane = self.expect(f"{width}x{height} ", timeout=120)
            rows = pane.splitlines()
            check(len(rows) == height and all(len(rows[i]) == width for i in (0, -1))
                  and rows[0][0] + rows[0][-1] + rows[-1][0] + rows[-1][-1] == "ABCD", pane)
            return pane

        self.keys("C-p", "r", "t")
        pid = grid(80, 25).splitlines()[1].split()[0]
        for width, height in ((40, 14), (132, 43), (80, 25)):
            self.keys("C-p", "u")
            self.expect("read only", "Ctrl+C Stop")
            run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
            self.expect("Ctrl+C Stop", row=height - 1)
            self.keys("C-q", "u")
            pane = grid(width, height)
            check(pane.splitlines()[1].split()[0] == pid, "Terminal restarted on resize")
            capture(f"terminal-{width}", pane)
            self.keys("C-p")
            self.expect("U Editor", "Stop", f"{pid} {width}x{height}")
            self.keys("Escape")
            grid(width, height)
        self.keys("C-p", "C-c")
        self.expect("Stopped", EDITING)
        self.idle()
        line = self.breakpoint(src, "time.Sleep")
        self.keys("C-p", "r", "b")
        frames = []
        for _ in range(2):
            self.expect(f"▶● {line:3}│", " Locals ", "frame =", timeout=120)
            self.keys("C-q", "u")
            frames.append(grid(80, 25))
            if len(frames) == 1:
                self.keys("Escape", "C-r")
        check(frames[0] != frames[1], "Continue did not advance the animation")
        self.keys("C-c")
        self.expect("Stopped", EDITING)
        self.idle()

    def terminal_input(self, src):
        def arguments(value):
            self.keys("C-p", "r", "a", "C-u", value, "Enter")
            self.expect(EDITING)

        for width, height in ((40, 14), (132, 43), (80, 25)):
            run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
            self.expect(EDITING, row=height - 1)
            arguments("x 6 1")
            self.keys("C-p", "r", "t")
            self.expect(f"size {width}x{height} x ready", timeout=120)
            self.keys("Escape", "C-c", "C-q", "C-k", "?", "C-p", "r", "p")
            self.expect("recorded 1b03110b3f10")
            self.keys("x")
            self.expect("Program finished", EDITING)
            self.idle()

            reports = "".join(f"\033[<0;{x};{y}{end}" for x in (1, width)
                              for y in (1, height) for end in ("M", "m"))
            arguments(f"mouse {len(reports)} 1")
            self.keys("C-p", "r", "t")
            self.expect(f"size {width}x{height} mouse ready", timeout=120)
            self.keys("-l", reports)
            self.expect("recorded")
            pane = run(*self.tmux, "capture-pane", "-p")
            check(reports.encode().hex() in "".join(pane.splitlines()), pane)
            self.keys("C-p", "u")
            self.expect("read only", "Ctrl+C Stop")
            self.keys("C-c")
            self.expect("Stopped", EDITING)
            self.idle()

        arguments("debug 3")
        before = self.breakpoint(src, "os.OpenFile")
        event = self.breakpoint(src, "report(buf)")
        self.keys("C-p", "r", "b")
        self.expect(f"▶● {before:3}│", " Locals ", timeout=120)
        run(*self.tmux, "resize-window", "-x", "132", "-y", "43")
        self.expect("O Step Over", row=42)
        self.keys("C-r")
        self.expect("size 132x43 debug ready")
        self.keys("Up")
        capture("terminal-event", self.expect(f"▶● {event:3}│", " Locals ", "report(buf)"))
        self.keys("C-q", "u")
        self.expect("debug ready")
        self.keys("Escape", "i")
        entry = next(i for i, text in enumerate(src.splitlines(), 1) if "func report(" in text)
        self.expect(f"▶  {entry:3}│", "buf =", "27,91,65", " Locals ")
        self.keys("o")
        self.expect(f"▶  {entry + 1:3}│", "first :=", " Locals ")
        self.keys("C-r")
        self.expect("Program finished", EDITING)
        self.idle()
        self.keys("C-q", "u")
        self.expect("recorded 1b5b41")
        self.keys("Escape")
        self.keys("C-p", "r", "b")
        self.expect(f"▶● {before:3}│", " Locals ", timeout=120)
        self.keys("C-c")
        self.expect("Stopped", EDITING)
        self.idle()

    def interactive(self):
        self.repo = self.tmp / "input"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/input\ngo 1.22\n")
        src = """package main
import ("bufio"; "fmt"; "os")
func main() {
    s := bufio.NewScanner(os.Stdin)
    s.Scan()
    name := s.Text()
    s.Scan()
    second := s.Text()
    fmt.Println("received", name, second, s.Scan())
}
// café
"""
        main = self.repo / "main.go"
        main.write_text(src)
        self.start("│. (input)")
        self.keys("C-f", "café", "Enter", "S-Right", "S-Right", "S-Right", "S-Right")
        run(*self.tmux, "set-buffer", "東京")
        run(*self.tmux, "paste-buffer", "-p")
        self.expect("// 東京", "main.go *")
        self.keys("C-z", "C-q", "a", "café", "Tab", "東京", "Tab", "Tab", "Tab", "a", "l")
        capture("replace", self.expect("Replace All", "1 replacement", "main.go", "Enter Apply"))
        self.keys("Escape")
        self.expect("// café", EDITING)
        self.keys("C-f", "second :=", "Enter", "Up", "Home", "C-k", "t")
        self.expect("●  ", "Breakpoint set")
        self.keys("Home", "Down", "Right")
        self.expect("8:2")

        for stop in (True, False):
            self.keys("C-p", "r", "d")
            self.expect("Enter Send", "Ctrl+D EOF", timeout=120)
            self.keys("C-q", "q", "C-k", "s", "M-x")
            self.expect("qs", "Enter Send")
            self.keys("C-u", "東京", "Enter")
            self.expect("▶●  ", " Locals ", 'name = "東京"', timeout=30)
            if stop:
                # Check Edit > Copy while Stop owns Ctrl+C, then click Step Over.
                self.keys("C-p", "e", "Down", "Down", "Down")
                capture("ownership", self.expect("› Copy", "Esc Cancel", "Stop the current job first"))
                self.keys("C-p")
                paused = self.expect("▶●  ", " Locals ", "O Step Over")
                col = paused.splitlines()[-1].index("O Step Over") + 1
                self.keys("-l", f"\033[<0;{col};25M\033[<0;{col};25m")
            else:
                self.keys("o")
            self.expect("Ctrl+Q, U User Screen", "Ctrl+C Stop")
            self.keys("C-q", "u")
            self.expect("Enter Send", "東京")
            if stop:
                self.keys("io", "C-p", "?")
                self.expect("Help • User Screen")
                self.keys("Escape", "stale", "C-c")
                self.expect("Stopped", "8:2", EDITING)
                self.idle()
                continue
            self.keys("cafx", "BSpace", "é")
            capture("input", self.expect("café", "Enter Send"))
            self.keys("Enter")
            self.expect("▶    8│    second := s.Text()", " Locals ")
            self.keys("C-r")
            self.expect("Enter Send")
            self.keys("C-d")
            output = self.expect("received 東京 café false", "Program finished")
            check("stale" not in output, output)
            self.keys("Escape")
            self.expect("8:2", EDITING)
        self.keys("Up", "C-k", "t", "Down", "C-r")
        self.expect("Enter Send", timeout=120)
        self.keys("first", "Escape", "C-f", "café", "Enter")
        self.expect("11:4 ", "Ctrl+C Stop", "main.go [read only]")
        self.keys("C-q", "u")
        self.expect("first", "Enter Send")
        self.keys("Enter", "second", "Enter", "C-d")
        self.expect("received first second false", "Program finished")
        self.keys("Escape")
        self.expect("8:2", EDITING)
        check(main.read_text() == src, "Interactive input changed source")
        self.exit()
        print("PASS Unicode selection, replacement review, Run, Delve input, Stop and EOF")

    def about(self):
        app = self.tmp / "turbo-go"
        sdk = app / "go/bin/go"

        def module(name):
            return json.loads(run(sdk, "version", "-m", "-json", app / name, env=self.env))["Main"]["Version"]

        ide = module("tgo")
        if not re.fullmatch(r"v\d+\.\d+\.\d+", ide):
            ide = "dev " + run("git", "rev-parse", "HEAD")[:12]
        for flag in ("--version", "-v"):
            output = run(app / "tgo", flag, env=self.env, cwd=self.tmp)
            check(output == f"Turbo Go {ide}", f"{flag} returned {output!r}")
        versions = {
            "IDE": ide,
            "Bundled Go SDK": run(sdk, "env", "GOVERSION", env=self.env)[2:],
            "gopls": module("gopls"),
            "Delve": module("dlv"),
            "Turbo Graphics": self.graphics_pin(sdk, self.env),
        }
        self.launch(app / "tgo")
        self.expect("NONAME.GO", "Ctrl+P Menu")
        self.keys("C-p", "h", "a")
        for width, height in [(80, 25), (40, 14), (132, 43)]:
            run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
            self.expect("Enter OK", row=height - 1)
            pane = self.expect("About", "Turbo Go", "Michael Clifford (@cliffom)", "A Suite Potato Spud",
                               *versions.values())
            check(len(pane.splitlines()) == height, "About did not resize")
            for label, value in versions.items():
                check(re.search(rf"{label} +{re.escape(value)} ", pane), f"Wrong {label} version\n{pane}")
            capture(f"about-{width}", pane)
        self.keys("Escape")
        self.expect("NONAME.GO", "Ctrl+P Menu")
        self.exit()
        print("PASS version flags and Help → About", flush=True)

    def submenus(self):
        # Build before self-hosting edits the archive. Only the test binary
        # substitutes the menu catalog. Keep it outside the packaged app.
        fixture = self.tmp / "submenu.test"
        app = self.tmp / "turbo-go"
        run(app / "go/bin/go", "test", "-c", "-tags", "menufixture", "-o", fixture,
            "./internal/ide", cwd=self.repo, env=self.env)
        (self.tmp / "gopls").symlink_to(app / "gopls")
        self.launch(fixture, "-test.run=^TestSubmenuTerminal$", PATH=f"{app}/go/bin:/usr/bin:/bin")
        self.expect("NONAME.GO", "Ctrl+P Menu")

        def click(label):
            for y, row in enumerate(self.expect(label).splitlines(), 1):
                if label in row:
                    x = row.index(label) + 1
                    self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m")
                    return

        self.keys("C-p", "e", "End")
        click("►")
        self.keys("Down")
        capture("submenu-80", self.expect("› Tools", "› Find Next", "Use Find first"))
        self.keys("?")
        self.expect("Edit → Tools → Find Next", "Ctrl+P, E, O, N", "Unavailable")
        self.keys("?")
        self.expect("Help • Shortcuts")
        self.keys("Escape", "Escape", "u")
        self.expect("› Find Next", "› Tools")
        self.keys("End")
        self.expect("› Syntax Colors")
        for w, h in [(132, 43), (72, 18), (39, 13), (40, 14)]:
            run(*self.tmux, "resize-window", "-x", str(w), "-y", str(h))
            if w < 40:
                self.expect("Resize to 40")
                continue
            label = "› Tools" if w == 132 else "← Back"
            if w == 132:
                self.expect(label, row=25)
            screen = self.expect(label, "› Syntax Colors")
            if w != 132:
                check("Edit → Tools" in screen and "►" not in screen, screen)
            capture(f"submenu-{w}", screen)
        click("← Back")
        self.expect("› Tools", "11–20 / 20")
        self.keys("Right", "Home", "f")
        self.expect("▶ Find", "«OK»", "Current")
        self.keys("Escape", "C-p", "e", "o", "Left", "Escape", "Escape")
        self.expect(EDITING)
        self.exit()
        print("PASS test-only submenu PTY, mouse, nested help, resize and Back", flush=True)

    def word_navigation(self):
        # Start on "// Command tgo ...". Exercise the terminal decoder and
        # the menu fallback independently, restoring the source after each edit.
        for width, height in [(80, 25), (132, 43)]:
            self.resize(width, height)
            for route in ("prefix", "direct", "menu"):
                self.keys("Home")
                for letter, arrow, column in [
                    ("w", "C", 11), ("v", "D", 4), ("x", "C", 11), ("s", "D", 4)
                ]:
                    select = letter in ("x", "s")
                    if route == "menu":
                        self.keys("C-p", "e")
                        screen = self.expect("Ctrl+Q, Shift+→")
                        if letter == "w":
                            capture(f"word-menu-{width}", screen)
                        self.keys(letter)
                    else:
                        if route == "prefix" and letter != "v":
                            self.keys("C-q")
                        direction = "Right" if arrow == "C" else "Left"
                        modifier = "C-" if route == "direct" else ""
                        self.keys(modifier + ("S-" if select else "") + direction)
                    self.expect(f"1:{column}", row=height - 2)
                    if select:
                        self.keys("Z")
                        self.expect("// Z tgo")
                        self.keys("C-z")
                        self.expect("// Command tgo", TARGET)
                if route == "direct":
                    self.keys("Home", "C-Right", "Right")
                    self.expect("1:12 ", row=height - 2)
        self.resize(80, 25)
        self.keys("Home")

    def workflow(self):
        main = self.repo / "cmd/tgo/main.go"
        app = self.repo / "internal/ide/app.go"
        lines = main.read_text().splitlines()
        app_line = app.read_text().splitlines().index("\ta.reset()") + 1
        edited = {
            path: path.read_text().replace("\n", f" acceptance-{path.stem}\n", 1)
            for path in (main, app)
        }
        line = next(i for i, s in enumerate(lines, 1) if "clean := flags.Bool" in s)
        check(
            "noMouse := flags.Bool" in lines[line]
            and "tcell.NewScreen()" in "\n".join(lines[line + 1 :]),
            "Review pre-terminal breakpoint",
        )
        # A directory launch must not pick the first command's main.go.
        self.launch(self.tmp / "turbo-go/tgo", ".")
        self.expect("Quick Open", "Project files")
        self.keys("cmd/keydiag/main.go")
        capture("directory-quick", self.expect("› cmd/keydiag/main.go", "cmd/keydiag/main_test.go"))
        self.keys("Escape")
        self.expect("repo│No target", "═ NONAME.GO ═", "1:1 ")
        for width, height in [(40, 14), (132, 43), (80, 25)]:
            run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
            pane = self.expect("Ctrl+P, C, T Select Target", "repo│No target", size=(width, height))
            capture(f"no-target-{width}", pane)
        self.keys("C-o")
        capture("directory-open", self.expect("Folders and files", "cmd/"))
        self.keys("cmd/keydiag/main.go", "Enter")
        self.expect("// Command keydiag", "│No target")
        self.keys("C-p", "c", "t")
        self.expect("Select Target", "./cmd/keydiag", "./cmd/tgo")
        self.keys("Down", "Enter")
        self.expect(TARGET, "// Command keydiag")
        self.keys("C-o", str(main), "Enter")
        self.expect("// Command tgo", " 2/2 ", TARGET)
        self.keys("C-q", "Down", "Up", "Down", "Escape", "C-w")
        self.expect("// Command tgo", TARGET)
        self.expect("║     1│// Command tgo")
        self.word_navigation()
        self.keys("C-f", "clean :=", "Enter", "C-k", "t")
        self.expect(f"● {line:3}│", "Breakpoint set")
        self.debug(line, "main.go")

        self.keys("C-f", "// Command", "Enter", "End", " acceptance-main")
        self.keys("C-o", str(app), "Enter")
        self.expect(" 2/2 ", "app.go", TARGET)
        self.keys("End", " acceptance-app")
        self.keys("C-f", "a.reset()", "Enter", "C-k", "t")
        editor = self.expect("Breakpoint set", "a.reset()")
        # SGR mouse reports use one-based coordinates. Click Window, Tile, then wheel.
        x = editor.splitlines()[0].index("Window") + 1
        self.keys("-l", f"\033[<0;{x};1M\033[<0;{x};1m")
        menu = self.expect("2 open", "✓  2  app.go *", "Tile")
        y, row = next((i, row) for i, row in enumerate(menu.splitlines(), 1) if " Tile " in row)
        x = row.index(" Tile ") + 2
        self.keys("-l", f"\033[<0;{x};{y}M\033[<0;{x};{y}m")
        self.expect("┐╔", " 1/2 ", "main.go *", " 2/2 ", "app.go *")
        self.keys("-l", "\033[<65;51;8M")
        self.expect(f"║   {app_line - 17:3}│", row=2)
        self.keys("C-q", "Down", "Escape", "C-f", "clean :=", "Enter", "Home", "C-q", "Down", "Escape")
        self.expect(TARGET, f"● {line:3}│", f"● {app_line:3}│", "a.reset()", "┐╔")
        self.keys("C-b")
        built = self.expect("Build successful", "┐╔", timeout=120)
        check(all(path.read_text() == text for path, text in edited.items()), "Missing edits")
        print("PASS edit and build both packages from app.go", flush=True)

        self.keys("C-q", "Down", "Escape", "C-f", "flags.Bool", "Enter", "x", "C-q", "Down", "Escape")
        self.expect(" 1/2 ", "main.go *", "xflags", "┐╔", TARGET)
        # Run forces a rebuild and would stop at the old breakpoint if reused.
        self.keys("C-r")
        error = self.expect(
            " Messages ",
            f"›./main.go:{line}:11: undefined: xflags",
            "Enter Go to error",
            TARGET,
            timeout=120,
        )
        capture("messages", error)
        self.keys("Escape")
        self.expect(EDITING)
        self.keys("C-p", "c", "m")
        self.expect(" Messages ", f"›./main.go:{line}:11: undefined: xflags")
        self.idle()
        self.keys("Enter")
        jumped = self.expect("clean := xflags", "╗┌", f"{line}:14", f"● {line:3}│", f"● {app_line:3}│", underline="xflags")

        # Compare the other window's entire viewport, excluding its changed frame.
        def viewport(screen):
            return [row[41:79] for row in screen.splitlines()[2:23]]

        check(viewport(built) == viewport(jumped) and f"{app_line}:5" in jumped, jumped)
        self.keys("C-z", "C-q", "Down", "Escape")
        self.expect("clean := flags", "main.go *", "┐╔", TARGET)
        self.keys("C-b")
        self.expect("Build successful", timeout=120)
        check(main.read_text() == edited[main], "Undo failed to repair main.go")
        print("PASS failed Run, diagnostic jump, undo and rebuild", flush=True)
        first, small, large = self.debug(line, "app.go")
        capture("breakpoint", first)
        capture("paused-80", small)
        capture("paused-132", large)
        self.reopen(line, app_line)
        check(all(path.read_text() == text for path, text in edited.items()), "Lost saved edits")

    def commands(self, width, height):
        self.repo = self.tmp / f"commands{width}"
        self.repo.mkdir()
        (self.repo / "go.mod").write_text("module example.org/run\ngo 1.22\n")
        for name in ("one", "two"):
            folder = self.repo / "cmd" / name
            folder.mkdir(parents=True)
            (folder / "main.go").write_text(
                'package main\nimport "example.org/run/helper"\n'
                f'func main() {{ helper.Show("{name}") }}\n'
            )
        helper = self.repo / "helper/show.go"
        helper.parent.mkdir()
        helper.write_text(
            'package helper\nimport ("fmt"; "os")\nfunc Show(name string) {\n'
            '  version := 1\n  version++\n  fmt.Printf("%s v%d %q\\n", name, version, os.Args[1:])\n}\n'
        )
        self.launch(self.tmp / "turbo-go/tgo", ".")
        self.expect("Quick Open", "Project files")
        self.keys("helper/show.go", "Enter")
        self.expect("│No target", "show.go", "version := 1")
        self.keys("C-w")
        self.expect("NONAME.GO")
        self.resize(width, height)
        self.keys("C-p", "c", "t")
        self.expect("Select Target", "./cmd/one", "./cmd/two")
        self.keys("Home", "Enter", "C-o", "cmd/one/main.go", "Enter")
        target = "│./cmd/one"
        self.expect(target, "main.go")
        self.keys("C-k", "1", "C-o", str(helper), "Enter")
        self.expect(target, "show.go")
        self.keys("C-j", "5", "Enter", "C-k", "2", "C-q", "1")
        self.expect('helper.Show("one")', target)
        self.keys("C-q", "2", "Home", "C-q", "S-Right", "version")
        self.expect("version++", "show.go", target)
        self.keys("End", " // edit", "C-p", "r", "a", 'flag "Ada Lovelace" "" * $HOME')
        capture(f"arguments-{width}", self.expect("Arguments", "$HOME", "./cmd/one"))
        self.keys("C-p", "?")
        self.expect("Help • Arguments")
        self.keys("Escape")
        run(*self.tmux, "resize-window", "-x", "40", "-y", "14")
        self.expect("Args", "$HOME")
        run(*self.tmux, "resize-window", "-x", str(width), "-y", str(height))
        self.expect("Arguments", "$HOME")
        self.keys("Enter", "C-r")
        output = 'one v2 ["flag" "Ada Lovelace" "" "*" "$HOME"]'
        self.expect("Program finished", output, timeout=120)
        check("version++ // edit" in helper.read_text(), "Helper edit was not saved")
        self.keys("Escape", "C-k", "t", "C-p", "r", "d")
        self.expect("▶●", " Locals ", "version = 1", target, timeout=120)
        self.keys("o")
        self.expect("version = 2", "step  show.go:6")
        self.keys("C-r")
        self.expect("Program finished", output, timeout=120)
        self.keys("Escape", "C-p", "c", "t")
        self.expect("Select Target")
        self.keys("End", "Enter")
        self.expect("│./cmd/two", EDITING)
        self.keys("C-k", "t")
        self.expect("│./cmd/two", "Breakpoint cleared")
        self.keys("C-r")
        self.expect("Program finished", "two v2 []", timeout=120)
        self.keys("Escape", "C-p", "c", "t")
        self.expect("Select Target")
        self.keys("Home", "Enter")
        self.expect(target)

        name = "demo 雪"
        binary = self.repo / "cmd/one" / name

        def build_as():
            self.keys("C-p", "c", "a", "C-u", name)
            self.expect("Build As", name, "./cmd/one")
            self.keys("Enter")

        build_as()
        self.expect("Built ", timeout=120)
        original = binary.read_bytes(), binary.stat().st_mode
        check(run(binary, env=self.env) == "one v2 []", "Unexpected exported program")
        build_as()
        capture(f"replace-executable-{width}", self.expect("Replace Executable", "« Cancel »"))
        self.keys("Enter")
        self.expect("Build As", name)
        self.keys("Escape")
        check(original == (binary.read_bytes(), binary.stat().st_mode), "Cancel replaced binary")
        self.keys("C-j", "6", "Enter", "Right", "Right", "x")
        build_as()
        self.expect("Replace Executable")
        self.keys("r")
        self.expect(" Messages ", "show.go:6:3: undefined: xfmt", timeout=120)
        self.keys("Enter")
        self.expect("show.go", "6:3", "xfmt.Printf", target)
        self.keys("C-r")
        self.expect(" Messages ", "undefined: xfmt", timeout=120)
        self.idle()
        check(original == (binary.read_bytes(), binary.stat().st_mode), "Failed build replaced binary")
        self.keys("Enter", "C-z", "C-j", "4", "Enter", "End", "BSpace", "9")
        self.expect("version := 9")
        build_as()
        self.expect("Replace Executable")
        self.keys("r")
        self.expect("Built ", timeout=120)
        self.exit()
        check(run(binary, "a b", "", "*", env=self.env) == 'one v10 ["a b" "" "*"]', "Stale output")
        print(f"PASS {width}×{height} arguments, Delve, target isolation and Build As", flush=True)


def capture(name, text):
    Path(f"dist/acceptance-{name}.txt").write_text(text + "\n")


def interrupt(signum, frame):
    raise KeyboardInterrupt


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, interrupt)
    os.chdir(Path(__file__).resolve().parents[1])
    with tempfile.TemporaryDirectory(prefix="accept-", dir="/private/tmp") as folder:
        root = Path(folder)
        terminal = Terminal(root, prepare(root))
        try:
            check_sdk(root, terminal.env)
            terminal.about()
            terminal.submenus()
            # Keep the restoration test's single workspace isolated. Preserve
            # the private Delve guard and start with empty Go caches.
            home = root / "terminal-home"
            home.mkdir()
            Terminal(root, dict(terminal.env, HOME=str(home))).full_screen()
            terminal.workflow()
            terminal.drafts()
            terminal.desktop()
            terminal.literal_directory()
            terminal.save_recovery()
            terminal.inspect_locals()
            terminal.inspection()
            terminal.diagnostics()
            terminal.organize_imports()
            terminal.gutter()
            terminal.language()
            terminal.command_palette()
            terminal.window_selector()
            terminal.browse()
            terminal.documentation()
            terminal.tab_width()
            terminal.bookmarks()
            terminal.comments()
            terminal.productivity()
            terminal.mouse_selection()
            terminal.dialogs()
            terminal.search()
            terminal.exit_status()
            terminal.interactive()
            terminal.commands(80, 25)
            terminal.commands(132, 43)
            terminal.graphics()
            terminal.graphics_examples()
            profile = root / "everyday-home"
            profile.mkdir()
            Terminal(root, dict(terminal.env, HOME=str(profile))).everyday()
        finally:
            terminal.cleanup()
