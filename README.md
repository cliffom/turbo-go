<h1 align="center">
  <img src="docs/assets/turbo-go-logo.png" width="15%" align="middle" alt="">
  <img src="docs/assets/turbo-go-billboard.png" width="58%" align="middle" alt="Turbo Go">
</h1>

<p align="center">
  <strong>A keyboard-driven terminal IDE for Go on Apple Silicon Macs.</strong>
</p>

<p align="center">
  <a href="https://github.com/cliffom/turbo-go/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/cliffom/turbo-go?label=latest%20release&amp;logo=github&amp;color=2563eb"></a>
  <a href="https://github.com/cliffom/turbo-go/actions/workflows/check.yml"><img alt="CI status on main" src="https://img.shields.io/github/actions/workflow/status/cliffom/turbo-go/check.yml?branch=main&amp;event=push&amp;label=CI&amp;logo=githubactions&amp;logoColor=white"></a>
  <a href="#start"><img alt="macOS on Apple Silicon" src="https://img.shields.io/badge/macOS-Apple%20Silicon-334155?logo=apple"></a>
  <a href="https://github.com/cliffom/turbo-go/blob/main/go.mod"><img alt="Go version from go.mod" src="https://img.shields.io/github/go-mod/go-version/cliffom/turbo-go?label=Go&amp;logo=go&amp;logoColor=white&amp;color=007d9c"></a>
</p>

<p align="center">
  <a href="#start">Get started</a> ·
  <a href="#first-drawing">Turbo Graphics</a> ·
  <a href="https://turbogo.dev/manuals/users-guide/">Online guide</a> ·
  <a href="docs/USER_GUIDE.md">Offline guide</a> ·
  <a href="docs/USER_GUIDE.md#keyboard-reference">Shortcuts</a> ·
  <a href="#contributing">Contribute</a>
</p>

Turbo Go brings the blue desktop and pull-down menus of classic Turbo IDEs
to Go. Edit several files side by side, follow a compiler error to the exact
token, or step through a program with its local variables below the source.
The whole workflow fits in an 80×25 terminal.

![Turbo Go sets a breakpoint, runs past it with Ctrl+R, then starts Debug, steps from 40 to 42 and prints “Hello, Turbo Go! 42”.](docs/assets/hello-world.gif)

*Hello World demo (23 seconds) · [Try it with New Project](#first-program) · [Chapter 7 walkthrough](docs/USER_GUIDE.md#debugging-with-delve)*

## Start

The Apple Silicon release includes **Go 1.27.5**, **gopls v0.25.0** for
completion and live diagnostics, and **Delve 1.27.2** for debugging.
The console starter, **Turbo Graphics v0.22.0** starter and all 23 graphics
examples run offline. You don't need to install Go or Python.

Run `tgo --version` or `tgo -v` to check your installation. In the IDE,
open **Help → About** (**Ctrl+P, H, A**) to see the bundled versions too.

### Install with Homebrew

```sh
brew install cliffom/tap/turbo-go
tgo
```

The [Turbo Go tap](https://github.com/cliffom/homebrew-tap) adds only
`tgo` to your PATH. Run `brew update` followed by `brew upgrade turbo-go`
to upgrade, or `brew uninstall turbo-go` to remove the IDE.

### Install from the archive

1. From [GitHub Releases](https://github.com/cliffom/turbo-go/releases),
   download `turbo-go-darwin-arm64.tar.gz` and `SHA256SUMS` for the same version.
2. Put both files in a new folder. In Terminal, switch to that folder and verify the archive.

   ```sh
   shasum -a 256 -c SHA256SUMS
   ```

3. Continue only if you see `turbo-go-darwin-arm64.tar.gz: OK`.

   ```sh
   tar -xzf turbo-go-darwin-arm64.tar.gz
   ./turbo-go/tgo
   ```

Keep the extracted folder together.

### Toolchain and debugging

Both installations use the bundled SDK only for Turbo Go and its child
processes. It includes the standard library source for browsing and
debugging. It omits Go's own tests, API history and the source for
prebuilt commands such as the compiler.

**Debugging** requires Apple's `debugserver` from
Xcode or Command Line Tools. If macOS asks for developer tools access,
allow the terminal you use for debugging. If Debug fails, select the
original error in Messages and press **E** for the full text. **Esc**
returns to the list. You can still build with **Ctrl+B** or run with
**Ctrl+R**. See [Troubleshooting](docs/USER_GUIDE.md#the-debugger-skips-a-breakpoint-or-cannot-start)
for missing tools and permission errors.

<details>
<summary>macOS signing and project requirements</summary>

The distribution has not been notarized. The `tgo`, `dlv` and `gopls`
binaries are ad-hoc signed. The SDK's `go` and `gofmt` retain Google's
Developer ID signatures.

The packaged SDK uses `GOTOOLCHAIN=local`. For an offline build, external
modules must already be in the module cache or vendored in the project.
Projects using cgo may need a C compiler. If a project requires a newer Go
version, build it outside Turbo Go with a compatible SDK. See
[build and setup errors](docs/USER_GUIDE.md#build-and-setup-errors).

</details>

## First program

Running `tgo` without a path opens a blank **NONAME.GO** editor, even inside
a project. Start typing, press **Ctrl+O** to open a file, or follow the steps
below to create a runnable example.

A comma separates keystrokes. For **Ctrl+P, F, N**, press **Ctrl+P**,
release Ctrl, then press **F** and **N**.

1. **Create a module.** Press **Ctrl+P, F, N** for
   **File → New Project**. Enter a new directory such as `~/turbo-hello`.
   Its parent must exist. Turbo Go opens `main.go`.
2. **Run it.** Press **Ctrl+R**. The User Screen shows `Hello, Turbo Go! 42`.
   Press **Esc** to return to the editor.
3. **Follow an error.** On line 8, change `fmt` to `fmtt`.
   Press **Ctrl+B** to build, then **Enter** on the error to jump to it.
   Press **Ctrl+Z** to undo the typo and **Ctrl+B** to rebuild.
4. **Set a breakpoint.** On line 7 (`answer += 2`), press **Ctrl+Q**, release Ctrl,
   then press **/** to open the Command Palette.
   Type `brkp` and press **Enter** on **Toggle Breakpoint**.
   A red dot appears beside line 7.
5. **Watch a value change.** Choose **Run → Debug** (**Ctrl+P, R, D**)
   to stop at the breakpoint.
   Locals shows `answer = 40`. Press **O** to step over the addition and see
   `answer = 42`, then **Ctrl+R** to finish.

To follow an expression, pause again and choose **Debug → Add Watch**
(**Ctrl+P, D, W**). Clear the field with **Ctrl+U**, type `answer + 1`
and press **Enter**. Step over the addition to see 41 change to 43.
[Chapter 7](docs/USER_GUIDE.md#73-inspect-local-variables) also shows
how to inspect a caller and evaluate an expression once.

From the editor, **Ctrl+R** always runs normally and keeps your breakpoints.
**Run → Debug** with no applicable breakpoints stops at the first statement in `main()`.
Press **Ctrl+C** from source to stop a running job. From the editor, **Ctrl+Q, U**
recalls the output and **Ctrl+Q, Q** exits.

## Full-screen terminal programs

For a game or text UI, choose **Run → Run in Terminal** (**Ctrl+P, R, T**)
or **Debug in Terminal** (**Ctrl+P, R, B**). Turbo Go provides the terminal.
During play the program gets the full screen, including the menu and footer
rows. **Esc** and **Ctrl+C** go to the program.

Press **Ctrl+P** to bring back the IDE menu. Press **U** to see source or
**Ctrl+C** to stop. From source, **Ctrl+Q, U** returns to the program.
See [full-screen Run and Debug](docs/USER_GUIDE.md#full-screen-run-and-debug)
for breakpoints, input and output recall.

## First drawing

Choose **File → New Graphics Project** with **Ctrl+P, F, G** and enter
a new directory such as `~/first-drawing`. Press **Ctrl+R** to see a yellow
circle. Close the graphics window with **Esc**, then press **Esc** on
the User Screen to edit. Change `graphics.Yellow` in the call to
`screen.Circle` to `graphics.LightCyan` and run again.

To turn one circle into two sets of overlapping rings, replace the
`screen.Circle` line with this loop. Try changing the step from 10 to 20.

```go
for r := 10; r <= 200; r += 10 {
    screen.Circle(220, 240, r, graphics.LightCyan)
    screen.Circle(420, 240, r, graphics.LightMagenta)
}
```

![Overlapping cyan and magenta rings drawn by the loop above.](docs/assets/turbo-graphics.png)

The [drawing project](docs/USER_GUIDE.md#turbo-graphics) contains its
own Go source and dependencies. Keep the whole directory together.
Press **Ctrl+P, F, M, G** for [23 offline examples](docs/USER_GUIDE.md#graphics-examples).
Press **End** for [Tile Editor](docs/USER_GUIDE.md#tile-editor). Click a tile,
press **C** to capture it and **E** to turn the original blue. Click the
board to stamp the original colors. Press **S**, **R**, then **L** to save
in memory, reset and reload the board.

In **Arcade Title Screen**, change the score from `"9"` to `"1000"` and
watch the digits grow to the left of the same guide mark.
Try **Split-Screen Dashboard** to draw two graphs with the same code.
Change `rightTop` from 44 to 56 to move just the cyan graph down.
Choose **Skyline** and change the first building’s height from 48 to 72.
One pen draws the walls and another lights the windows. Try **Text Scoreboard**
to line up scores, **Road Map** to draw dashed lines or **Patchwork Quilt**
to design a repeating pattern.

Choose [Pixel Sprites](docs/USER_GUIDE.md#pixel-sprites) to turn built-in
artwork into a creature with `MustNewSprite` and draw it in two palettes
at four scales. In
[Drawing Sprites](docs/USER_GUIDE.md#drawing-sprites), capture a hollow
outline and a shaded tile from the same canvas.
In [Drawing Layers](docs/USER_GUIDE.md#drawing-layers), one flower stays
yellow while three flowers drawn from the same canvas change color together.
Press **Ctrl+P, ?** on any example for controls and an experiment to try.

[Turbo Graphics](https://github.com/cliffom/turbo-graphics) is a standalone Go library.
To use the same version in your own module, run
`go get github.com/cliffom/turbo-graphics@v0.22.0` and
[draw your first circle](docs/USER_GUIDE.md#use-turbo-graphics-without-the-ide).
Projects created in Turbo Go already include the library and work offline.
[Upgrading an existing drawing](docs/USER_GUIDE.md#upgrade-an-existing-drawing) is optional.

## Using Turbo Go

To reopen the example, run `tgo ~/turbo-hello/main.go` with Homebrew
or `./turbo-go/tgo ~/turbo-hello/main.go` from the archive's parent folder.

Run `tgo .` to reopen the current workspace. The desktop footer shows the
workspace name beside the build target. On a first visit, Turbo Go opens a sole
program’s root `main.go` or shows **Quick Open** so you can choose a file.
An empty folder starts with a blank editor. Use `tgo --clean .` to skip the
[saved layout and command](docs/USER_GUIDE.md#opening-and-switching-workspaces).
Your [editor preferences](docs/USER_GUIDE.md#editor-preferences) still apply across
workspaces and launches.

Press **Ctrl+N** for a new blank file. **Ctrl+S** opens Save As so you can
name your draft.

If a project has several commands, the first Build, Run or Debug asks which one to
use. Switching files keeps that choice.

Open only projects you trust. Build and Run [automatically save edits](docs/USER_GUIDE.md#choosing-what-to-build)
in the selected command and its dependencies.

### Keyboard reference

Press **Ctrl+P** for menus or **Ctrl+P, ?** for help with the current view.
**Esc** backs out one level. The [user guide](docs/USER_GUIDE.md) covers
[all shortcuts and menu letters](docs/USER_GUIDE.md#keyboard-reference)
and [mouse controls](docs/USER_GUIDE.md#using-a-mouse).

If Terminal.app beeps when you press **Ctrl+/** or **Ctrl+.**, release Ctrl
after the first key combination in these sequences.

- **Ctrl+Q, /** opens **Search → Command Palette**.
- **Ctrl+P, W, W** opens **Window → Window Selector**.

In the Command Palette, type `brkp` and press **Enter** to toggle a breakpoint.
From the editor, **Ctrl+K, T** toggles it directly.
Press **Ctrl+P, H, H** then **/** to [look up a command](docs/USER_GUIDE.md#keyboard-guide) by name, menu path or shortcut.

| Task | Keys |
| --- | --- |
| [Open a file or search by name](docs/USER_GUIDE.md#finding-files) | **Ctrl+O** to browse, **Ctrl+T** for Quick Open |
| [Work across windows](docs/USER_GUIDE.md#working-with-several-files) | **Ctrl+.** or **Ctrl+P, W, W** for Window Selector, **Ctrl+Q, ↓** for the next window, **Ctrl+P, W, T** to tile |
| [Find and replace](docs/USER_GUIDE.md#find-and-replace) | **Ctrl+F** to find, **Ctrl+Q, A** to replace |
| [Browse Go symbols](docs/USER_GUIDE.md#symbols-and-references) | **Ctrl+P, B, P** for the package, **Ctrl+P, B, W** for the workspace |
| [Trace a symbol](docs/USER_GUIDE.md#symbols-and-references) | **Ctrl+P, B, R** to find references, **Ctrl+P, B, L** to reopen the list |
| [Use Go language tools](docs/USER_GUIDE.md#go-language-tools) | **Ctrl+K, M** to complete, **Ctrl+Q, G** for a definition |
| [Inspect diagnostics](docs/USER_GUIDE.md#following-errors-and-execution) | **Ctrl+K, P** for live problems, **Ctrl+P, C, M** for build messages |
| [Debug a program](docs/USER_GUIDE.md#debugging-with-delve) | **Ctrl+P, R, D** to debug, **I** to step into a call, **O** to step over it while paused |

## Contributing

[Report a bug or suggest a feature](https://github.com/cliffom/turbo-go/issues).
For a bug, include the Turbo Go version, terminal, window size, keys you
pressed and what happened.

To work on the code, [set up Go and the developer tools](docs/CONTRIBUTING.md#development-setup)
on your Apple Silicon Mac. From the repository root, run

```sh
make build
make integration
./bin/tgo .
```

The development build uses Go and Python 3 on your `PATH` to build the IDE and graphics template. `make integration` installs
the pinned Delve and gopls binaries in `bin/` and runs the integration
tests. Choose `./cmd/tgo` when prompted to build Turbo Go itself.

Read the [contribution guide](docs/CONTRIBUTING.md) for
[package boundaries](docs/CONTRIBUTING.md#package-responsibilities),
[checks before a pull request](docs/CONTRIBUTING.md#before-opening-a-pull-request)
and [packaging](docs/CONTRIBUTING.md#building-the-distribution).
The [project kickoff](docs/KICKOFF.md#the-first-five-minutes) explains the
keyboard-first design.

## License

Turbo Go uses the [MIT License](LICENSE).
[Turbo Graphics](https://github.com/cliffom/turbo-graphics/blob/main/LICENSE)
also uses MIT. Bundled tools and third-party dependencies retain their own licenses.
