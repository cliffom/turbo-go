# Contributing to Turbo Go

Start with the [first program](../README.md#first-program) and the
[user guide](USER_GUIDE.md) for current behavior. The
[first five minutes](KICKOFF.md#the-first-five-minutes) explain the design goal.
A user must be able to go from a new program to a real breakpoint with the
keyboard alone. This guide applies to human and agent contributions alike.
Coding agents should also read `AGENTS.md` at the repository root.

## Plan a change

Start new work on a topic branch from current `main`. Check for local changes
first. Use the issue's acceptance criteria to identify what should change and
which existing workflows to exercise. Keep each PR focused enough to review
and revert independently.

Add tests alongside the affected package. For fixes, show that the test
reproduces the original failure. For features, include relevant failure,
cancellation and recovery cases. Update the user guide when commands or behavior
change and keep the README examples in sync. Update this guide and the agent
instructions when the workflow changes.

## Development setup

On an Apple Silicon Mac, install Python 3, the Go version in `go.mod` and Xcode or
Command Line Tools for debugging. From the repository root, run

```sh
make build
make integration
./bin/tgo
```

The development binary uses Go on your `PATH`. The integration target
installs Delve and gopls alongside `tgo` in `bin/`. To open the repository,
run `./bin/tgo .` or `./bin/tgo cmd/tgo/main.go`.

See [verification](#before-opening-a-pull-request) for the checks to run
and [package responsibilities](#package-responsibilities) for where to
make a change.

## Release workflow

Compare the [release plan](https://github.com/cliffom/turbo-go/issues/15)
and `release:` labels with the [published releases](https://github.com/cliffom/turbo-go/releases).
Milestones group related features across releases. Record the agreed workflows,
their issue numbers, stretch items and deferrals. Update GitHub planning records
when authorized. Keep completion tied to the acceptance criteria.

1. Group issues that share a user journey and tests into a reviewable PR.
   Choose a merge order and list the interfaces, command IDs, menu letters
   and shared fixtures before splitting work. Prefer a free local mnemonic.
   Preserve [the keyboard model](https://github.com/cliffom/turbo-go/issues/128)
   through 1.0 and use the existing forms and help.
2. When working in parallel, use a topic branch and worktree per PR. Assign
   ownership of the command catalog, shared files, integration and final
   review. Within a checkout, divide files and coordinate edits and commits.
   Keep each checkout's packaged artifacts separate.
3. Run focused checks during development. Complete the verification and
   [review loop](#pull-request-review) below for each PR. Ask an independent
   reviewer to check interactions across workflows when available. After
   integrating an earlier change, recheck the diff and CI against the new base.
4. Exercise the combined candidate from a clean checkout. Collect one
   keyboard walkthrough covering the changed workflows, the starter, recovery
   and real stepping. Record which terminal, revision and steps were physically
   tested. Repeat affected steps after fixes. Report any gaps alongside the
   separate automated, live tool and injected PTY results.

Opening a PR leaves merge and release decisions with the maintainer unless
they expressly delegate them. Follow any conditions on that delegation and
the [release checks](#release-checks) before publishing.

## Before opening a pull request

Run these commands from the repository root with the Go version in
`go.mod`. The `Makefile` pins the linter and development debugger.
`scripts/gopls.sh` pins the server version and module hash for integration and packaging.

```sh
make fmt
make check
make integration
```

- `make fmt` applies gofmt with simplification and goimports. Review the diff before committing.
- `make check` checks module tidiness and hashes, runs vet and the configured linters, runs tests under the race detector and builds `bin/tgo`. It leaves source files untouched. The Makefile reuses the pinned golangci-lint version from GOPATH/bin when available or builds a local copy under `.cache/tools`.
- `make integration` puts the pinned Delve and gopls binaries on PATH for the test command and forces an uncached race run. It needs permission to create a private socket and debug child processes. Plain `go test ./...` skips live cases for tools missing from PATH.
- `make release` also packages the Apple Silicon archive and exercises it with tmux. Run it for distribution and terminal changes. The first run needs network access for development tools and the SDK. End users do not need the linters or tmux.

Choose additional checks by the behavior at risk. Combine rows when a change
crosses package boundaries.

| Change | Evidence to collect |
| --- | --- |
| Documentation only | Check links, commands and examples against the current tree. Run `git diff --check` and inspect the rendered Markdown. |
| Graphics canvas or window | Run the [graphics checks](#turbo-graphics) including the native window check for display changes. |
| Editing, files or workspace state | Exercise undo, dirty buffers, conflicting writes, cancellation and reopen as applicable. See [workspace persistence](#workspace-persistence). |
| Terminal input or rendering | Follow [terminal review](#terminal-review). Check 80×25, 132×43 and compact recovery. Include a real terminal capture for visual changes. |
| Build, Run or debugger | Confirm the intended command runs, a failed build starts nothing and Stop cleans up. Check that live Delve tests ran when debugging is affected. |
| Changes affecting the packaged starter or multi-file workflow | Run [packaged acceptance](#multi-file-acceptance-on-turbo-go-itself) from a clean commit. Keep the offline starter and self-hosting checks separate. |

## Pull request review

1. Inspect the full change against the merge base with the current target branch.
   Check new files and run `git diff --check`. Exclude generated files under
   `bin/`, `.cache/` and `dist/`, personal paths and local configuration.
2. Use the [PR template](pull_request_template.md). Explain the user-visible
   result, link related issues and describe how to reproduce the change.
   Record the platform, commands, results and any
   skipped or blocked checks. Distinguish simulated screens, real terminal
   input and live debugger results. Use `Closes #N` only for issues fully resolved.
3. Open a draft while checks or fixes are pending. The workflow in
   `.github/workflows/check.yml` runs `make check` and `make integration`
   when a pull request opens, reopens or receives new commits. Verify the
   single pull request run for the latest commit. Pushes to `main`, including
   merges, trigger a separate run.
   Packaging and self-hosting run locally.
4. Review the complete diff and outstanding threads. Fix actionable findings,
   add regression coverage and rerun affected checks. After each push, repeat
   review and verify CI on the new commit. Recheck the diff if the base moves.
   Mark the PR ready when checks pass and findings are resolved.

Reviewers must check [named identifiers and constants](#named-identifiers-and-constants)
in new and changed code. Request changes if a patch hardcodes an internal ID,
duplicates a definition for the same purpose or leaves a shared limit or
sentinel unnamed. Cite the affected use and the definition to reuse or
the package that should own it. Leave unrelated cleanup for a separate change.

## Package responsibilities

| Package | Owns | Boundary |
| --- | --- | --- |
| `cmd/keydiag` | Developer-only physical keyboard checks and local reports | Observe the same input stream as tcell. Keep this command out of the IDE and release archive. |
| `cmd/tgo` | Arguments, private tool discovery, signals, screen creation, exit code | Pass a screen to the IDE. Keep behavior out of main. |
| `internal/ide` | Event loop, commands, focus, menus, dialogs, screen layout and job updates | Only the UI goroutine mutates documents or draws. |
| `internal/editor` | Text, positions, editing, history, breakpoints and formatting | Standard library only. No filesystem, network, processes or terminal types. |
| `internal/project` | Paths, modules, workspace and target discovery, source loading, directory scans, fuzzy matching, recent paths, session storage and safe saves | Define Go metadata queries and interpret their results. No child processes or UI state. Only the Darwin project publisher imports `x/sys/unix` for exclusive directory rename. |
| `internal/runner` | SDK processes, build artifacts, package execution, input pipes, output, macOS clipboard commands, cancellation and debug launch | Take a request snapshot. Emit events without touching the UI. |
| `internal/lsp` | gopls protocol, workspace folders, document synchronization, requests and recovery | Exchange immutable snapshots and typed events. Use `internal/runner` to launch the server and `internal/project` for scratch modules and library paths. |
| `internal/debug` | Delve lifetime, socket, DAP messages and paused state | Keep wire types private. Emit typed stops and accept debugger commands. |
| `graphics` (separate module) | Pixel drawing and the user's standalone graphics window | Keep drawing independent of the window backend. Confine Ebitengine to the window adapter and its tests. Keep the IDE and console starter independent of this module. |

The linter configuration in `.golangci.yml` checks package imports in production code. Cross-package integration tests may exercise the real collaborators. Keep implementation details private and add a package only when it has a distinct responsibility.

## Turbo Graphics

The root `make fmt`, `make check` and `make integration` targets cover
the library and the generated project workflow. A root `go test ./...`
skips nested modules. Keep library dependencies in `graphics/go.mod`.
The bitmap face comes from Go's
[`basicfont.Face7x13`](https://pkg.go.dev/golang.org/x/image/font/basicfont),
derived from the public domain X11 misc-fixed font.

### Gamepad checks

From `graphics`, run `go test -run Gamepad -bench Gamepad -benchmem`.
The headless benchmark compares keyboard and mouse input with discovery
skipped, no connected devices and a supplied standard controller sample.
The supplied sample measures selection and filtering only. Measure native
polling separately inside a focused `Animate` callback with a mapped pad.

For a physical check, try the [gamepad example](USER_GUIDE.md#use-a-gamepad)
with the controller already connected and again after plugging it in.
Hold the stick to one side and the bottom face button down. Switch windows
and back, then repeat with a disconnect and reconnect. Check for a single
release, no movement or color change on return and a fresh response after
releasing and recentering. Check keyboard input throughout. Record the
controller, OS and any delays. On macOS, compare a short Back/Select tap
with Start before and after reconnecting. `TestGamepadBackGesture` checks
the gesture preference on a controller snapshot. Only the physical check
can confirm delivery timing.

### Offline graphics template

`make build` and `make integration` generate `bin/graphics.zip` and its
SHA-256 file beside the IDE. Run `make graphics-bundle` to refresh just
these files. Packaging runs the same [generator](../scripts/graphics.py)
with the bundled SDK. The archive and Homebrew installation include its
source for offline reading. Run the generator from a source checkout.
The IDE creates projects from the prebuilt template without Python or
network access.

The consumer module in `graphics/starter` owns the library pin and
checksums for new projects. The generator checks both modules, copies the
starter unchanged and runs `go mod vendor` for that consumer. A clean
packaging machine needs network access or a populated module cache.

The generator checks each vendored module against its pinned source.
It requires a license and compares all top-level `LICENSE*`, `COPYING*`,
`NOTICE*` and `PATENTS*` files byte for byte. Missing, empty or changed
files fail the build. Run `python3 -B -m unittest discover -s scripts` for
the notice and documentation tests. They also run in `make check`.

Turbo Graphics has its own version history. For an authorized library
release, use a subdirectory tag such as `graphics/v0.1.0` on the tested
merge commit. An IDE tag alone does not release the library. Verify that
the public Go proxy serves the tag before updating the starter. In the
commands below replace `VERSION` with the module version (for example,
`v0.1.0`) without the directory prefix.

```sh
cd graphics/starter
export GOWORK=off
go get github.com/cliffom/turbo-go/graphics@VERSION
go mod tidy
go mod verify
```

Review and commit the starter's `go.mod` and `go.sum`. Update the standalone
install commands in the README and user guide to match. Exercise changes
to local library code with `go test ./...` in `graphics` before pinning
them. Keep the repository and module MIT notices in sync. Check the
vendored notices, rebuild twice and compare the SHA-256 files. Keep
generated archives, local replacements and vendor trees out of Git.

Keep each gallery program in one `graphics/examples/<name>/main.go`
using the public graphics package. Add its directory constant in
`internal/project/graphics.go`, label and experiment in
`internal/ide/graphics.go` and entry in `Terminal.graphics_examples`.
The generator preserves the public import in every example. Only entry points
vary in the archive. Project creation extracts one as `main.go` alongside
the shared library and dependencies. Check the generated source with
`TestGraphicsExamples` and build every selection offline.

The IDE verifies the adjacent template before copying it into a private
sibling directory. A worker owns cleanup until the event loop accepts its
result. Only a successful publish selects the new command. The template
checksum detects damage. Verify the distribution checksum before use.

`make test` exercises the generated template. `make integration` also checks
offline completion, documentation, navigation, restart and dependency
conflicts with the pinned gopls. Run [packaged acceptance](#multi-file-acceptance-on-turbo-go-itself)
on a Mac with a desktop. The graphics scenario opens temporary windows,
checks the library version in the Build As executable against the starter
pin and builds the moved project with empty caches. Inspect
`dist/acceptance-graphics-{40,80,132}.txt` and the corresponding
`acceptance-examples` captures. Check `dist/acceptance-sprites-80.txt` and
`dist/acceptance-sprites-help-80.txt` for Pixel Sprites. Check that the
help explains when to use `MustNewSprite` and `NewSprite` and shows the
palette and leading-space experiments. Check
`dist/acceptance-drawing-sprites-{40,80,132}.txt` for Drawing Sprites
and `dist/acceptance-drawing-sprites-help-80.txt` for its outline and fill
experiments. Check `dist/acceptance-drawing-layers-{40,80,132}.txt` for
the last example. Check `dist/acceptance-drawing-layers-help-80.txt`
and `dist/acceptance-drawing-layers-directory-help-80.txt` for the flower
color experiment and the gallery shortcut. The gallery check uses real Delve on
Hello Graphics and Bouncing Ball. Keep the desktop available for the
ball to take focus. Inspect `acceptance-drawing-step.txt` and
`acceptance-moving-step.txt` for the expanded Locals values.

For the physical check, use the isolated environment and Delve guard
from `prepare` with fresh Go build and module caches. Record the Mac,
OS, terminal, revision, bundled tools and archive size. At 80×25 start
timing at launch and follow the [first drawing](../README.md#first-drawing)
by keyboard through the second visible color. Aim for under two minutes.
Repeat at 132×43 with warm caches. Shrink the gallery to 40×14 and
recover. Try each [example](USER_GUIDE.md#graphics-examples), switch focus,
exercise Paint and Brick Breaker and close with Esc. Follow both debugger
walkthroughs, check Stop while paused and running and confirm the windows
and processes disappear. Record these observations separately from
injected terminal input and live tool results.

### Standalone window checks

On an Apple Silicon Mac with a desktop, run these commands from the repository root.

```sh
cd graphics
export GOWORK=off
TGO_TEST_GRAPHICS_WINDOW=1 CGO_ENABLED=0 go test -count=1 .
CGO_ENABLED=0 go run ./examples/circles
CGO_ENABLED=0 go run -gcflags='all=-N -l' ./examples/circles
CGO_ENABLED=0 go run ./examples/bounce
CGO_ENABLED=0 go run ./examples/paint
```

The native test compares every byte of the rendered image with the canvas
across static, idle and moving frames, writes through a canvas copy and
texture recreation. It also compares a 384×216 checkerboard presented
at 2× and 3× with `DrawCanvas`, including the margins at 1280×720.
Repeat with `TGO_TEST_GRAPHICS_WINDOW=1 go test -race -count=1 .`.
Ordinary tests count texture creations and uploads without opening a window.
Try the [window options](USER_GUIDE.md#pixel-art-windows) with Show and
Animate in separate processes on Retina. Try the
[fixed-rate example](USER_GUIDE.md#fixed-rate-animation) with the local module
too. Check the requested opening size against 80% of the display. Compare
`go test -run Fixed -bench FixedAnimation -benchmem` with a native run.
The benchmark uses synthetic timestamps and excludes the window and device
polling. Record physical controller latency separately. Switch away while
holding a control and verify one interruption on return, with no catch-up
burst. Check the Unicode title and
the default title in circles. Resize through 3×, 2×, below 1× and back.
Check the four corners and click just outside each edge in the margins.
For the two circles commands, check that ten rings remain circular after
covering the window and switching focus. Exit once with Esc and once with
the close button. Repeat with the unpacked SDK's `go` executable to verify
the bundled toolchain.
For a startup failure, set `EBITENGINE_GRAPHICS_LIBRARY=invalid` on a single
run and confirm a nonzero exit with a graphics error.

Check that the ball bounces without trails, pauses in the background and
resumes without a burst. In Paint, hold an arrow, tap Space to change ink,
drag with the left button and clear with C. Resize to add margins. Check
the corners and margins at normal and Retina scale. Switch to the terminal
mid-drag, type, press Esc and return. Check for stray strokes or stuck
keys. Test Esc and window close in the drawing. From Turbo Go, stop with
Ctrl+C while moving, rerun and check the initial state. Repeat the console
input check separately. Keep physical observations separate from injected
input and deterministic tests.

For sprite changes, run the following benchmark in `graphics`. Each
SpriteRow operation scrolls a row of tiles across a 384-pixel canvas.
Compare whole and flipped sprites with regions at the same scale.
Check for zero allocations on every draw path.

```sh
go test -run '^$' -bench 'SpriteBatch|SpriteCoverage|SpriteRow|SpriteStrip' -benchmem -count=5 .
```

## Go conventions

- Follow [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) and [Go module layout](https://go.dev/doc/modules/layout). Use short package names, standard initialisms and comments explaining exported behavior. Prefer concrete types and small functions. Introduce interfaces where a consumer needs more than one implementation.
- Group imports into standard library, third-party and project packages. Use tabs in Go and Makefiles. Let the formatters decide alignment.
- Check errors at the owning boundary. Wrap a cause with `%w` when the caller needs to inspect it. Return failures to the UI without discarding edits. Explicitly ignore only best-effort cleanup errors that cannot change the outcome.
- Pass context first to blocking operations. Give each worker a cancellation path and join it on shutdown. Never start a previous binary after a failed build.
- Avoid lint exceptions. A necessary `//nolint:rule` must name the rule and explain the local reason. Update tool pins and corresponding release checks together.

### Named identifiers and constants

Before adding or changing a feature, look for the value in the package that
owns the behavior. Define each internal identifier once and reuse its named
constant wherever code sets, compares or looks it up. Use distinct Go types
when mixing two kinds of identifier would be a mistake.

- In `internal/ide`, define command and dialog IDs in `identifiers.go`. Keep
  menus as the command catalog. Use the same `commandID` for bindings,
  dispatch, lookup, hints, help and any pending command. Use `promptID` for
  dialog state. For example, Find in Files uses `cmdFindFiles` for the action
  and `promptFindFiles` for the dialog.
- In `internal/lsp`, use `Method` constants for requests and reply handling.
  Map IDE commands to those constants with `languageMethods` in
  `internal/ide/language.go`. Translate to JSON-RPC method names inside
  `internal/lsp`. Preserve wire and saved values when renaming internal IDs.
- Name shared limits, sentinel values and numbers whose purpose or units are
  unclear at the call site. Keep ordinary display text and obvious local
  arithmetic inline. Give unrelated concepts separate names even when their
  values happen to match.

Trace changed IDs from registration through dispatch and the resulting state
or reply. Extend the relevant tests for new routes, including cancellation
where applicable. `make check` runs `TestCommandCatalog` and `TestMenuDescriptions`
for bindings and help, and `TestLanguageCommands` and `TestPositionRequests`
for command routing and protocol behavior. These tests cover specific paths.
Go still accepts a raw string literal for a named string type, so inspect the
diff as well. Keep literal expectations in tests when they independently
verify a shortcut, display label, saved value or wire message.

## Window and rendering rules

- Keep window identity independent of a path or a list position. Use the workspace for opening, focusing and closing files. Cycling follows opening order. Closing reveals the previous focus. A modal layer consumes input before the source.
- Register mouse targets where their cells are painted. Route a gesture to the top layer and keep its owner through release. Dispatch commands through the keyboard bindings. Check clipped hints, overlapping windows, drag cancellation, paste and `--no-mouse` with a simulation screen. For terminal changes, also send mouse reports through a real PTY and distinguish those results from simulations.
- Follow the batch review path for actions that could discard edits. Cover conflicts and cancellation with more than one modified document.
- Run directory scans and search ranking off the UI goroutine. Cancel superseded work and ignore its results. Test pasted paths, rapid typing, cancellation and reopening unsaved files.
- Keep the selected `project.Target` independent of window focus. Use `runner.Go` for cancellable SDK queries. Discovery uses `go list -find`. Build preparation uses `go list -deps` with a temporary overlay of open edits so a changed import affects the save set. Only the event loop marks documents saved, including partial saves on cancellation.
- Exercise command selection with multiple main packages, shared sources and a workspace. Build and launch in the command directory. Resolve relative compiler positions there and keep that directory with Messages. Match breakpoint snapshots against the exact GoFiles and CgoFiles from the dependency query. Use the path Go compiled for Delve and the editor’s path for document identity. A missing target or failed save must never fall back to a different command.
- Diagnostic jumps may add an editor window. A pause borrows an open document or uses a temporary read-only source. Keep that view out of window order, history and workspace persistence. Cancel pending source reads when the location changes or the job ends.
- Define colors in `internal/ide/palette.go` and look up named roles at draw time. Cache syntax roles instead of resolved styles. Exercise the classic and limited-color palettes and verify that changing styles preserves cursor position, markers and geometry.

For source navigation, use the displayed document and check for an unavailable
frame before dispatch. Keep the repeat query tied to the document, job and
stop. A dialog or pending stroke also belongs to its view. Keep read-only
jumps out of editor history. Test the same document at two successive stops
and preserve the editor’s previous selection or all-files search.
Queue terminal events before a job transition and deliver them after redraw.
Check that stale dialog input cannot edit source, send stdin or step Delve,
and that fresh typing and Stop still work. Hold a menu press across a job
change even when the command is enabled in both contexts.

### Dialog forms

Use the [dialog inventory](DIALOGS.md) to check direct and indirect entry points.

For every modal, register its builder in `activeForm` in `internal/ide/dialog.go`. Follow `searchForm` in `search_dialog.go`. Keep draft values in `dialogState` and build controls from them on each event and draw. Commit preferences and edits only after validation and confirmation.

`form.go` owns the frame, tab order, history, paste, focus markers, footer and mouse targets. Declare fields first, then paired panels or a list, then buttons with a safe default first. A nil button action disables it. Reserve destructive actions for explicit confirmation. Explain unavailable choices in the contextual topic. Keep button, shortcut and footer availability in sync. The Enter decoration follows button focus. Leave the painted shadow outside every hit target. Use `actionControl` for modal actions so only release over the same live control activates it. Keep the hit area stable while showing the pressed state. The frame close box dispatches Esc to the top layer. Only the active layer displays focus and the Enter action. Use the double frame for active dialogs, single rules for inset lists and the input background for list rows.

Size raised surfaces with `floatingWidth` and constrain the origin with `floatingX`. Include the shadow when reserving the outer frame and scrollbar columns. Use `formInner` for text that wraps inside a dialog. Check the painted edges on both sides, including popups near the rightmost column. Locate mouse targets from the rendered controls in terminal tests.

Use static lines for instructions and the notice for transient feedback. A list can use the idle notice row for selected file details. Keep metadata reads off the UI thread, bound the outstanding requests and discard stale replies. Preserve a press across a background refresh only when the layer, action and target still match. For lists, supply the selection, number of visible rows, and a formatter that fits the available cells. Keep scanning, ranking and pending operations with the feature. Use the change callback for live queries so paste and typing refresh the same results. Reset form focus when changing the control set. For a nested decision keep its parent state until confirmation. Cancel superseded work inside shared actions, including mouse paths that bypass keyboard dispatch. Derive progress from pending work. Share the Enter action with double-click for files, directories, matches and history entries. A history choice fills the field and leaves the dialog open. Keep clipped rows distinguishable and show the selected path in contextual help. Invalidate cached path labels when replacing rows. Format history values for display only and insert the original value. Use actual pending matches for case-insensitive replacement previews. In decision help, use the document under review. Contextual help has its own form state so its controls never change the underlying draft.

Give checkbox panels a cursor and radio panels one checked choice. Use unique letters within each panel and keep button letters distinct from all panel letters. Underline only active mnemonics. Check short labels at 40×14, full labels at 80×25 and focus after resize. Test both tab directions, literal input, help and cancellation. For a long list check its wheel and thumb with nested help open. Drag the thumb to the midpoint from both directions and verify the same viewport. Wrap help to the inner width before paging. At 40×14 and 60×14 check that the first shortcut page includes the active form’s bindings, Run and Stop.

## Language intelligence

Keep one server per IDE workspace. Use absolute paths for named sources and a distinct key and private module for each unnamed draft. Check diagnostics and navigation with multiple drafts open. Combine queued updates into the latest complete set of open Go documents. Check document versions for diagnostics and request identity, cursor and focus for replies. Convert between UTF-16 positions and editor runes at the boundary. Keep completion and import edits in one undo record. Keep live Problems separate from build Messages and definition previews separate from paused debugger sources.

For Organize Imports, accept only versioned text edits for the active snapshot. Exercise the pinned server with unsaved text and a restart. Check the packaged `dist/acceptance-imports-80.txt` for a kept alias and a newly resolved package. Verify undo, retry and an unchanged file on disk.

When testing gopls shutdown, keep the temporary directory until the server exits. Closing stdin lets gopls stop Go commands in separate process groups. Check both `TestLanguageServerShutdown` and `TestStopHungServer`, then run `TestLiveBrowse` with the pinned server and the race detector.

Run `make integration` for offline scratch, multi-module, Go workspace and unsaved edit tests with the pinned server. The manifest tests check that saving `go.mod` or `go.work` changes dependency resolution for unsaved Go source. Use the packaged smoke test to check that Ctrl+P, ? shows the highlighted completion’s documentation and Esc restores the selection with empty caches. Verify restart while stopped in Delve and operation without gopls. Packaged acceptance checks arrow navigation and the return to text scrolling in **See also**, follows both links from `log.Fatal` and checks that Esc restores the selection. It terminates only the disposable server, edits the buffer during recovery and checks the new diagnostic, undo and build.

## Workspace persistence

Keep the exact saved source revision separate from the editor's LF text. Carry it through open, navigation, workspace restore, reload and build preparation. Test newline-only conflicts and protected files on macOS. Check the destination again under the directory lock before rename. Only an explicit single-file save may request conversion of mixed endings.

Keep the versioned metadata in `internal/project` separate from loaded source. Resolve the launch scope using the same rules as target discovery. The UI owns the document stack and snapshots it only after unsaved-file review succeeds on switch or exit. Stage the incoming workspace before saving the outgoing layout. Keep the original windows until both steps succeed. Save requested bounds, keeping automatic geometry responsive. Revalidate a saved target on both startup and the early Build or Run path.

Use disposable projects with isolated `HOME` and `XDG_CONFIG_HOME` for restoration tests. Exercise fresh app instances, cancellation, two writers, malformed state and a smaller terminal. For a packaged check, launch `tgo .` from a disposable checkout, verify the blank editor and open files with Ctrl+O. Select a command, tile multiple packages and exit with Ctrl+Q, Q. Verify that `tgo .` still starts blank. Restore the layout with Open Workspace from `tgo`, compare the reopened screen and check `tgo --clean .` separately. Keep the offline scratch smoke test independent.

## Terminal review

Follow the [keyboard reference](USER_GUIDE.md#keyboard-reference) and
[#128](https://github.com/cliffom/turbo-go/issues/128) for every change.
Use one model with default terminal settings. Never bind function keys, Alt,
Option or encoded variants. Do not add profiles or compatibility shortcuts.
Keep direct Ctrl commands, Ctrl+P for menus, local destinations and help,
Ctrl+K for actions and Ctrl+Q for navigation and search. Reserve block keys
without advertising unfinished commands. Keep Ctrl+K, G unassigned.

Share commands, sequences and availability across dispatch, menus, mouse
targets, hints and help. Show one primary per row and leave menu-only rows
blank. Keep complete bindings and test the index and resize at 40×14,
intermediate widths and 80×25. Only prefixed words, windows and matches
repeat. Direct Ctrl+Left/Right and Ctrl+Shift+Left/Right, Ctrl+L, menu
actions and destructive edits are single-step. Test
reversals, loss of ownership, Stop, cancellation, Unicode, literal punctuation,
paste, inactive bindings and both terminal encodings. Keep physical, injected
and simulated evidence separate.

1. Register each action in `internal/ide/commands.go`. Choose a unique key and a distinct mnemonic within the menu. In `bind`, put `&` before the exact letter to underline. Check both the keyboard path and the menu path. Help and footer hints should use the same binding. Explain unavailable actions in context.
2. Preserve focus. Escape unwinds one layer. Keep invalid input editable. Intercept paste before shortcuts. Never use color as the only signal for focus, a breakpoint or the current line.
3. Keep document columns in runes, Go diagnostic locations in one-based bytes and terminal coordinates in cells. Test tabs, wide glyphs, scrolling and resize. Keep the source usable at 80×25 and verify a larger terminal and the compact layout.
4. Test interactions with a tcell simulation screen. Assert visible text, state and cursor placement. Test process behavior separately with temporary modules. For debugger changes, verify real locals, stepping, stop and a second run.
5. Include the commands run, platform, observed behavior and any unverified cases in the pull request. For visual changes include a terminal capture at 80×25.

`make integration` includes `TestCrossFileWorkflow` in `internal/ide`. It drives a disposable module through a failed build, an error jump, a repair, stops in two packages, stepping, cancellation, restart, a rejected breakpoint and a call into an unopened file. The scripted DAP tests in `internal/debug` also exercise incomplete and mismatched replies.

For longer randomized editor checks, run `go test -fuzz=FuzzBuffer -fuzztime=30s ./internal/editor`.

### Submenu checks

Use `submenu` in the command catalog for a group of working commands. Mark the
opener and each action with `&`. Letters must be unique within their own level.
Keep command IDs unique across the whole catalog and give each action its
own help and availability checks. Use `menu.entries` for catalog lookups and
`activeMenu` for local navigation. Limit nesting to one child. Keep the
heading and submenu name short enough for the compact frame at 40 columns.

For a physical check in Terminal.app and Kitty outside tmux, run from the
repository root after `make integration`.

```sh
go test -c -tags menufixture -o bin/submenu.test ./internal/ide
bin/submenu.test -test.run '^TestSubmenuTerminal$'
```

This tagged test runs the IDE in a disposable directory with isolated state.
Only this test catalog moves existing actions to Edit → Tools. At 80×25 press
Ctrl+P, E, End. Try Right, Left, Enter, Esc, then O. In Tools, U should do
nothing, F should open Find and S should toggle syntax colors. Before running
Find, highlight Find Next and use ? twice. Return with Esc twice. Check the
same selection at 132×43, below minimum and at 40×14. Scroll both levels,
try the Back control and switch headings with the mouse. Exit with Ctrl+Q, Q
after dismissing menus.

Packaged acceptance builds this test separately from the archived source
with the bundled SDK. Inspect `dist/acceptance-submenu-*.txt` for the 40, 72,
80 and 132 column layouts. Report these injected results separately from
physical input and the packaged IDE, which retains the ordinary catalog.

### Physical keyboard baseline

Start in Terminal.app outside tmux with your usual macOS and terminal settings.
From the repository root, build the developer utility and describe the settings
you actually use. Replace the example values below. Omitted settings appear as
unknown and can be filled in later.

```sh
go build -o bin/keydiag ./cmd/keydiag
bin/keydiag -quick -layout 'U.S.' -fn 'media keys' -option 'Meta off'
```

The quick audit covers prefixes, Ctrl+Space, Ctrl+L, plain and shifted
arrows, punctuation, paused step letters and two Unicode controls.
The full audit also checks direct Ctrl arrows with and without Shift, plus
unbound delivery controls. A decoded Match records
the event even for a key with no IDE command.
Use `bin/keydiag -list` to preview them or `-only 'Option+G,Ctrl+Space'`
for a focused run. Keep Terminal.app and Kitty results separate.

Press Enter once per section. Press the displayed chord once and wait for
the next prompt. Matches, known aliases and unmodified printable characters
advance automatically. The full run pauses before each function-key section.
First use the function row **without Fn**. In the next section **hold Fn**
for every chord. Both gestures can produce the same event.

- If nothing arrives in four seconds or the event is ambiguous, choose
  1 for a macOS action, 2 for a dead key, 3 for a character, 4 for no
  visible response or 5 for a terminal action. A number advances immediately.
  Clear a pending accent with Space before choosing 2. Enter keeps the
  result without a note. Press `r` to retry an ambiguous result.
- Tab skips a chord. Backspace undoes the previous result and pauses.
  Esc or Ctrl+C finishes early and saves completed prompts. Avoid typing
  unrelated text during capture. The tool discards bracketed paste and
  rejects bursts of multiple keys.
- Check the private Markdown file printed on exit. Record the actual IDE
  action and fallback separately. A silent window cannot identify a cause.

To continue, use the filename printed on exit. Add `-from F1` to redo both
function-key sections if Fn was held too early. Use the same terminal and
settings and repeat any metadata flags. Each continuation creates a separate
report referencing the previous one and covering just the new prompts.
Keep the earlier rows up to the restart point.

```sh
bin/keydiag -resume bin/keyboard-123456.md
bin/keydiag -resume bin/keyboard-123456.md -from F1
```

Repeat inside tmux with `-terminal 'Terminal.app <version>'` and in iTerm2
if available. Compare the bytes inside tmux with a direct run. If Ctrl+B
activates the tmux prefix, cancel it before operating the utility again.
Use `-injected` for PTY or scripted input and keep those reports separate.

With a matching unpacked build, use a disposable New Project and isolated
state as in [packaged acceptance](#multi-file-acceptance-on-turbo-go-itself).
Record the build revision and actual result for each chord you try. Verify
a fallback with Ctrl+P, arrows and Enter. Check Ctrl+K, T for breakpoints,
Ctrl+K, M for completion, Ctrl+L for Find Next and Ctrl+P, C, M for Messages. Check word
selection, Find and Replace, a failed build and diagnostic jump, repair,
Run, breakpoint, both steps, Continue, Stop and unsaved review at 80×25 and
40×14. Record remaining gaps for [#128](https://github.com/cliffom/turbo-go/issues/128)
and [#72](https://github.com/cliffom/turbo-go/issues/72).

## Editor performance

From a quiet machine, record the commit, Go version, OS, CPU and benchmark
parallelism (the numeric suffix on each result). Use the same settings and
hardware for both revisions. Run without the race detector.

```sh
git rev-parse HEAD
go version
go test -run '^$' -bench . -benchmem -count=5 ./internal/editor ./internal/ide
TGO_MEASURE_HISTORY=1 go test -run '^TestRetainedHeap$' -count=5 -v ./internal/editor
```

The [fixtures](https://github.com/cliffom/turbo-go/blob/main/internal/benchdata/source.go) contain 100, 10,000 or 50,000
lines of Go with tabs, Unicode, strings and multiline comments, or one line
with an 80 KiB string. Setup and initial draws precede `b.Loop`.

- `BenchmarkBuffer` measures one edit at the start or end, alternating space
  and backspace to bound the input. Paste replaces a selected 2,048-line
  block with a different 30 KiB block, including selection time. UndoRedo
  measures one undo followed by one redo.
- `BenchmarkScreen` uses tcell at 80×25 and 132×43. Each edit dispatches one
  alternating space or backspace at the start, queues a language snapshot
  and draws with highlighting on or off. Cached draws reuse highlighting at
  the end. Scroll moves the cursor back and forth across a viewport boundary
  near the bottom (horizontally on the long line) and draws. These simulations
  exclude live gopls, terminal transport and the system clipboard. Edits
  collect completed background parses without waiting for them. Cached
  draws and scrolling start after the initial parse completes.
- `BenchmarkSyntax` measures a complete scan and parse of 10,000 generic
  functions with nested calls and brackets, independent of drawing.

Compare medians and ranges of the five run averages. `ns/op` measures mean
time per operation within a run. It cannot establish per-keystroke p95.
`B/op` and `allocs/op` count all allocated bytes and objects per operation,
including those later collected. The separate opt-in heap test forces GC
before and after 200 single-character insertions in a live 50,000-line buffer.
Its delta estimates additional live Go heap across the process. Expect some
runtime noise. It excludes memory in other processes such as gopls.

To locate CPU costs, focus on one case and keep the binary and profile
outside the checkout. Profile separately from timing comparisons.

```sh
profile=$(mktemp -d)
go test -run '^$' -bench '^BenchmarkScreen$/^50000$/^80x25$/^EditHighlight$' -benchtime=3s -cpuprofile "$profile/cpu.out" -o "$profile/ide.test" ./internal/ide
go tool pprof -top -cum -nodecount=15 "$profile/ide.test" "$profile/cpu.out"
```

Read the cumulative column as CPU time in a function and its callees.
Compare with `EditPlain` to separate highlighting from shared work.

## Building the distribution

Install tmux and run the following from the repository root on Apple Silicon.

```sh
make release
demo=$(mktemp -d)
tar -xzf dist/turbo-go-darwin-arm64.tar.gz -C "$demo"
"$demo/turbo-go/tgo"
```

`scripts/package.sh` downloads and verifies the pinned SDK and builds
the binaries. The archive includes the README, top-level Markdown files in
`docs/`, the logo, the billboard, the Hello World demo and the Turbo
Graphics drawing in `docs/assets/`.
The archive's `licenses/<module>@<version>/` directories cover the bundled
executables, Turbo Graphics and the starter's dependencies. The graphics
notices also stay in `graphics.zip` so each new project keeps its own copies.

When adding a relative link, include its target in the distribution.
`scripts/package_docs.py` checks the staged README and guides for missing
files. It scans single-line inline Markdown links, images and HTML `href`
and `src` attributes. It skips backtick code spans and fences, external
URLs and heading anchors.

`make release` runs `./scripts/smoke.sh` against the unpacked archive in an
80×25 terminal with empty Go caches, module downloads disabled and no Go
tools on the initial PATH.

## Multi-file acceptance on Turbo Go itself

Use a clean, committed checkout on macOS arm64 with Go 1.27.5, Git, tmux,
Python 3.9 or newer, and Xcode or Command Line Tools with permission to debug
child processes. From the repository root run

```sh
make release
/usr/bin/python3 scripts/acceptance.py
```

`make release` includes the independent offline starter smoke test with
empty caches. It checks blank startup, pastes `internal/project/starter.txt`
for unsaved language checks and exercises New Project separately. The second
command checks the archive's embedded Git revision
against HEAD and opens a disposable `git archive` of that commit. It uses the
packaged SDK to populate a private module cache from the host's Go download
cache via a file proxy. If dependencies are missing, run `go mod download`
with network access first. The IDE starts with module downloads disabled,
private HOME, XDG and temporary directories, and a private tmux socket.
Keep the file at the temporary `$XDG_CONFIG_HOME/dlv` in the test setup.
It prevents Delve 1.27.2 from migrating the real account's `~/.dlv` into
temporary storage even when HOME points elsewhere.

The script sends keys and SGR mouse reports through a PTY. It checks that
`tgo .` starts blank and Ctrl+O lists the repository root, then selects
`./cmd/tgo` in the two-command workspace. It stops the
inner command during flag setup, steps once and stops debugging before
terminal initialization. It then edits two packages, builds from `app.go`,
follows a failed Run to `main.go`, undoes the typo and repeats the debugger
check. It verifies that a blank directory launch preserves the saved layout,
restores it through Open Workspace and compares the reopened screens at 80×25 and 132×43, allowing only
the session-only breakpoint dots to disappear. It also checks the saved
metadata, rebuilds and exercises compact layout recovery. Sibling modules named
`demo[1]` and `demo1` check that the displayed source, Ctrl+S and Run use the
requested folder. A separate fixture checks the manifest fallback.
The draft fixture creates a second unnamed window with Ctrl+N, cancels Save As
and checks the contents of both files after Save All.
The recovery fixture blocks Run on a read-only file and Build on mixed line
endings, saves an LF copy, then chooses CRLF with Ctrl+S and retries Run.
The bookmark fixture jumps between tiled files at both sizes and after compact
recovery. It uses a deliberate Printf format mismatch so gopls can flag an
executable line during a real Delve stop. Check the bookmark locations in the
80×25 Ctrl+D capture. Inspect the tiled and paused captures for the execution
and breakpoint cells. The script checks the tmux underline on the format verb
even while stopped. Keep the third marker cell free for **!** when a problem
cannot be underlined. Check that the cursor number stays distinct and that
breakpoints leave the source colors intact.
Check `dist/acceptance-windows-{40,80,132}.txt` for the Window Selector, duplicate filenames, stable numbering and keyboard hints. The fixture injects Ctrl+. through a PTY. Check physical Ctrl+. separately in Terminal.app and Kitty, including plain period and Ctrl+Q then period.
The editing fixture checks word and line edits, Tab and Shift+Tab, typed braces,
bracket matching and reopening a tiled file at both sizes after compact recovery.
It opens contextual help during Save As and unsaved-file review, then jumps
between build and live diagnostics and checks the repaired bytes. Inspect the
Edit menu and Save As help captures. The self-hosting debugger check opens
help for a disabled command at a real breakpoint and verifies Stop stays visible.
Keep the short footer descriptions in `internal/ide/command_hints.go` and
the contextual effects in `internal/ide/context_help.go` in sync with the catalog.
Check `acceptance-desktop-*.txt` for the starter breakpoint at all three
sizes. Compare `acceptance-preview-find-*.txt` for the single-file scope and
`acceptance-inspect-*.txt` for the inspection cursor on line 6 with execution
on line 7. Check `acceptance-find-destinations-*.txt` for Stop beside the
Find destinations. The packaged run navigates a real gopls definition and a temporary
Delve frame, steps after inspection and stops from Find help. The self-hosting
fixture uses the default line numbers for precise row checks.
Check `dist/acceptance-gutter-{40,80,132}.txt` for the continuous divider and the fallback marker at compact width. The script checks actual terminal attributes before saving plain text captures, hides and restores numbers and scrolls the diagnostic into view. Test every new prompt with Ctrl+P, ?, including Esc back to the same draft.

The tab width fixture checks the session preview, compiler and definition jumps, and unchanged source bytes. Inspect `dist/acceptance-tabs-{40,80,132}.txt`. The mouse fixture drags across tiles and double-clicks an identifier in a cascade. Compare `dist/acceptance-selection-{80,132}.txt`. Exercise the same gestures at each tab width with `TestSelectionAtTabStops`.

The Locals fixture pauses with six variables in a real Delve session. Inspect the last row in `dist/acceptance-locals-{40,80,132}.txt`, including horizontal scrolling at compact width, and verify that Stop works from nested help. The exit fixture compares a nonzero exit and recalled output with and without a breakpoint.

The Browse fixture follows a workspace symbol to its declaration, opens a use after an emoji, recalls the selection and checks for stale results after editing. Inspect `dist/acceptance-symbols-{80,132}.txt` and `dist/acceptance-references-{40,80,132}.txt`. The offline smoke test also looks up commands in Keyboard Help at 40×14 with gopls removed from the temporary installation.

The diagnostics fixture previews an unopened source and explains a compiler error. It then fixes the error in a tiled window and checks a new unsaved diagnostic with gopls. The test clicks Explain, resizes the preview to 40×14, jumps back to the edit and verifies the panel yields to Locals while stepping. Inspect `acceptance-panel-80.txt`, `acceptance-explain.txt` and `acceptance-preview-{40,80,132}.txt` under `dist/`.

The search fixture checks the Find options, forward and reverse repeat,
selection-only review, history recall and a workspace scan with an unsaved
edit. Inspect `acceptance-find.txt`, `acceptance-search-review.txt` and the
two `acceptance-search-files*.txt` captures under `dist/`. The results use
rune columns while the editor status reports display cells. Keep the matcher
in `internal/editor`, file traversal in `internal/project` and the worker
that connects them in `internal/ide`. Include cancellation and stale matches
in focused tests.

The two-command fixture in `Terminal.commands` edits a helper, compares
literal arguments in Run and Delve and changes targets. It cancels and fails
an export, checks the previous binary, repairs the error and executes the
replacement outside the IDE. Inspect `acceptance-arguments-*.txt` and
`acceptance-replace-executable-*.txt` for target identity and safe defaults.

Another disposable module exercises Unicode selection and replacement review, then reads input under Delve and during a normal run. At a breakpoint it checks why Copy is disabled and steps over a silent read using the clickable O hint. After Stop and restart it repeats the step by keyboard and checks EOF and cursor restoration. Use an injected clipboard in automated tests because a private HOME still shares the host pasteboard. Inspect
`dist/acceptance-*.txt` after a successful run for the terminal captures.

To run the deterministic tcell screen checks separately, then confirm the
live definition and Delve cases with verbose output after `make integration`, use

```sh
go test -count=1 -v -run '^Test(ReadOnly.*|BuildSearchEndsWithJob|Navigation.*|MissingSource.*|WorkspaceScreen|InputOwnership|CommandRoutes|CompactOwnership|KeyboardOnlyPendingPaste|StoppingOwnership)$' ./internal/ide
PATH="$PWD/bin:$PATH" go test -race -count=1 -v -run '^(TestLiveDefinitionNavigation|TestCrossFileWorkflow|TestStepIntoStandardLibrary|TestEditorDelve)$' ./internal/ide
```

## Release checks

Check `tgo --version` and `tgo -v` against the IDE tag. Go embeds the
module version at build time. A clean untagged candidate reports `dev`
and its short revision. Packaged acceptance compares **Help → About**
with the bundled binaries and starter manifest at 40×14, 80×25 and 132×43.
Review the `dist/acceptance-about-*.txt` captures and check the credits.

For an authorized release, build from the clean tagged commit and run the
packaged acceptance steps above. Verify the final archive with
`(cd dist && shasum -a 256 -c SHA256SUMS)`. Check the revision, tool versions,
license notices and documentation links in the unpacked directory. Keep
private build paths out of `versions.txt` and any shared terminal captures.
If the archive changes, regenerate its checksum and repeat the packaged tests.
Verify the uploaded files against the tested artifacts before publishing.

### Homebrew updates

After publishing a stable IDE release, start the
[tap workflow](https://github.com/cliffom/homebrew-tap/actions/workflows/update.yml)
for an immediate update. It also checks hourly.

```sh
gh workflow run update.yml --repo cliffom/homebrew-tap
```

The tap selects the highest published stable `vMAJOR.MINOR.PATCH` IDE release.
It skips drafts, prereleases and `graphics/` tags. It compares the archive
digest with `SHA256SUMS`, then tests the install and upgrade on Apple Silicon
before committing a change. Only the tap needs write access to its own repository.

Check the workflow result and confirm the [formula](https://github.com/cliffom/homebrew-tap/blob/main/Formula/turbo-go.rb)
has the tested version and checksum. An unchanged version still gets an
installation test on manual runs. On failure, inspect the logs and retry the
command after correcting the problem. Publish a new patch version for changes
to a distributed archive. If GitHub disabled the schedule after inactivity,
re-enable the workflow in the tap's Actions tab.
