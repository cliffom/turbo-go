# Turbo Go

A keyboard-driven terminal IDE for Go on Apple Silicon Macs.

## Start

Unpack the release and run `./turbo-go/tgo` from Terminal. Keep the directory together. The archive includes Go 1.27.5 and Delve 1.27.2. It uses the SDK for this process only. Debugging requires Apple's debugserver from Xcode or Command Line Tools. If macOS requests developer tools access, allow the terminal you use for debugging. The local build is ad-hoc signed and has not been notarized.

## First program

1. Press F10, then Enter on **File → New Program**. Type a new directory path, for example `~/turbo-hello`. The parent must exist. Turbo Go creates a module and opens `main.go`.
2. Press Ctrl+F9. Expect `Hello, Turbo Go! 42`. Esc returns to the source. Alt+F5 recalls the output.
3. On line 8, change `fmt` to `fmtt`. Press F9. Enter on the selected error jumps to the bad name. Undo with Ctrl+Z, then F9 to rebuild.
4. On line 7 (`answer += 2`), press Ctrl+F8 and then Ctrl+F9. Locals shows `answer = 40`. Press F8 to see 42, then Ctrl+F9 to finish. Ctrl+C stops a job.

## Keyboard guide

**F10** or **Ctrl+P** opens the menus. Use arrows and Enter, or press **Alt** with an underlined menu letter and then the underlined command letter. For example, **Alt+D**, then **B** toggles a breakpoint. **F1** shows all shortcuts. **Esc** returns to the previous view.

| Action | Turbo key | Alternative |
| --- | --- | --- |
| New program | Ctrl+N | File → New Program |
| Open | F3 | Ctrl+O |
| Save | F2 | Ctrl+S |
| Build | F9 | Ctrl+B |
| Run or continue | Ctrl+F9 | Ctrl+R |
| Toggle breakpoint | Ctrl+F8 | Alt+D, B |
| Step into / over | F7 / F8 | Alt+D, I / O |
| Program output | Alt+F5 | Window → User Screen |
| Stop | Ctrl+C | Run → Stop |
| Exit | Alt+X | Ctrl+Q |

Use Ctrl+F to find, Ctrl+G to format Go, Ctrl+Z/Y to undo and redo, and F4 to switch syntax colors. Formatting that changes source clears line breakpoints. In file dialogs, use the arrows, Home, End and Delete to edit a path or Ctrl+U to clear it. Build and Run save changes first. Open only projects you trust.

## Development

With Go 1.27.5 installed, run

```sh
make build
make integration
./bin/tgo
# Or open a module or source file
./bin/tgo .
./bin/tgo cmd/tgo/main.go
```

The development binary uses the Go SDK on PATH. The integration target installs the pinned Delve locally when needed. No plugins are required.

Run `make fmt` to format source and `make check` to verify the build, formatting, imports, vet, lint and race tests. See [CONTRIBUTING.md](CONTRIBUTING.md) for package boundaries and review guidelines.

To build and verify the complete Apple Silicon distribution, run

```sh
make release
demo=$(mktemp -d)
tar -xzf dist/turbo-go-darwin-arm64.tar.gz -C "$demo"
"$demo/turbo-go/tgo"
```

With tmux installed, `./scripts/smoke.sh` drives the unpacked archive in an 80×25 terminal with empty Go caches, module downloads disabled and no Go tools on the initial PATH.

The packaging script downloads and verifies the pinned SDK and builds the binaries. The starter uses only the standard library and works offline. Projects with external modules, cgo or a newer Go requirement may need additional downloads or tools. The packaged SDK uses `GOTOOLCHAIN=local`.

## Current scope

One editable file at a time. Breakpoints are local to that buffer. Source is read-only during jobs. Program output is captured (last 64 KiB), with no interactive stdin. F9 checks compilation using a temporary output file. Use File → New Program for a standalone module. Running the initial scratch buffer prompts for a new module directory and keeps your edits. Language-server features, watches and multi-window editing are future work.
