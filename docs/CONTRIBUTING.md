# Contributing to Turbo Go

Start with the [first program](../README.md#first-program) and the
[user guide](USER_GUIDE.md) for current behavior. The
[first five minutes](KICKOFF.md#the-first-five-minutes) explain the design goal.
A user must be able to go from a new program to a real breakpoint with the
keyboard alone. This guide applies to human and agent contributions alike.
Coding agents should also read `AGENTS.md` at the repository root.

Use **Turbo Go** as the project name in documentation, examples and screenshots.
The GitHub repository is [cliffom/turbo-go](https://github.com/cliffom/turbo-go)
and the website domain is `turbogo.dev`. For screenshots that show the workspace
name, use a checkout named `turbo-go`.

## Plan a change

Start new work on a topic branch from current `main`. Check for local changes
first. Use the issue's acceptance criteria to identify what should change and
which existing workflows to exercise. Keep each PR focused enough to review
and revert independently.

Assess [performance and resource use](#performance-requirements) when
scoping the change. For affected workflows, describe the representative
workload, baseline and success criteria in the issue so reviewers can
reproduce the comparison.

Add tests alongside the affected package. For fixes, show that the test
reproduces the original failure. For features, include relevant failure,
cancellation and recovery cases. Update the user guide when commands or behavior
change and keep the README examples in sync. Update this guide and the agent
instructions when the workflow changes.

## User guide chapters

Edit [the manuscript](USER_GUIDE.md) here so GitHub, the offline archive
and the website can use the same instructions. Keep the ten chapters and four
appendices in reading order.

- Put `<!-- chapter: debugging -->` on its own line before the level-two
  chapter heading and `<!-- /chapter -->` after its last paragraph. Use
  the unique slug from the map below. For a lettered appendix, use
  `<!-- appendix: keyboard -->` before `## Appendix A · Keyboard shortcuts`
  and `<!-- /appendix -->` at the end. Keep markers outside examples and
  never nest sections. Only numbered chapters use the chapter importer.
- Use level-three headings for sections. Keep existing headings, including
  [Debugging with Delve](USER_GUIDE.md#debugging-with-delve), so existing
  fragments still work. Use relative Markdown links, ordinary blockquotes
  for notes and fenced code for listings. Avoid website-only markup.
- Write the task, keys and expected result. Include recovery or cancellation
  and a short exercise. Put PNGs directly in `docs/assets/` with meaningful
  alt text and an italic *Figure 7.1. Description.* paragraph below each.
  Record how to reproduce each figure and exclude personal paths.
- Stage with `python3 scripts/package_docs.py "$destination"` in an empty
  temporary directory. Check Markdown links and fragments, inspect the
  staged guide offline and preview the chapter in Hugo. Check that relative
  links still reach the README, other sections and figures. Compare the
  compressed documentation size before and after adding media.

### Guide checks

Name the affected chapters and appendices in the PR, or explain why
readers are unaffected. Review the README and website quick starts,
screenshots and recordings alongside the workflow. Link follow-up work
for changes outside this repository.

After editing a command, run `make guide-menus` and review the diff in
Appendix B. Only the table between the menu-table comments is generated.
Update the corresponding lessons, keyboard reference and help by hand.
Run the focused checks from the repository root after building the
graphics bundle with `make graphics-bundle`.

```sh
go test ./internal/ide -run '^TestGuide' -count=1
python3 -B -m unittest discover -s scripts -p 'test_guide.py'
```

The existing Go checks job runs both through `make check`. Tests compare
the menu and graphics gallery with the IDE, check the staged guide against
the coverage map, follow links and check Go listings. Complete Go programs
build against the starter module offline. Fragments get syntax checks.
Verify standalone downloads and versions separately. Keep input tests
and manual review for context-sensitive keys, dialogs, mouse actions
and the results readers should see.

### Coverage map

Use the current guide sections below as the coverage checklist. Include
their subheadings. Check the README, [dialog inventory](DIALOGS.md), menu
catalog in `internal/ide/commands.go` and context topics in
`internal/ide/context_help.go` against each workflow. The appendices index
controls that appear in more than one chapter.

| Destination | Existing guide or README material | Menu, dialog and help coverage |
| --- | --- | --- |
| 1 · `first-session` | README Start (both installs and toolchain), First program, Checking your version | File → New Project, Help → About, launch and exit |
| 2 · `desktop` | README Using Turbo Go, Keyboard guide, Using a mouse | Editor, menu bar, submenus, palette, Keyboard Help, command search, contextual Shortcuts, Options, Window layout and Size/Move |
| 3 · `workspaces` | Opening and switching workspaces, Finding files, Working with several files | File and Window selectors, Open, Quick Open, recent files, path history, Save As, Save a Copy, Save All, unsaved changes, reload, conflicts and line endings |
| 4 · `editing` | Editing and searching | Edit and Search, tab width, bookmarks, line and bracket navigation, read-only previews, find and replace, history, file scans, results, review and confirmation |
| 5 · `go-tools` | Go language tools | Completion details, format and imports, Browse symbols and references, definitions, Go Documentation, Live Problems, Restart gopls |
| 6 · `build-run` | Choosing what to build, Following errors and execution, Entering program input, Shortcuts during a job | Compile, Select Target, Save Program, Arguments, Build As and replacement, Run, Messages, diagnostic panel, Explain, read-only jobs and User Screen |
| 7 · `debugging` | Debugging with Delve, README First program steps 4–5 | Run → Debug, Debug menu, paused source including unavailable frames, Call Stack, Step Out, Locals, Watches, Evaluate and Stop |
| 8 · `terminal` | README Full-screen terminal programs, Full-screen Run and Debug | Run and Debug in Terminal, terminal program menu, input ownership, recall and Stop |
| 9 · `graphics` | README First drawing, Turbo Graphics and all its subsections | File → New Graphics Project, Examples → Graphics, example help, directory selection, drawing and debugging |
| 10 · `troubleshooting` | README setup requirements, protected files, restarting gopls, compiler and debugger failures | Link from symptoms to the recovery steps in the owning chapters |
| A · `keyboard` | Both keyboard references and job shortcuts | Context-specific bindings and keyboard help |
| B · `menus` | Menu routes | Every heading, submenu and command in the catalog |
| C · `dialogs` | Dialog routes and dialog inventory | Every form, decision, focus destination and cancellation path |
| D · `index` | The guide's “I want to…” table | Alphabetical task links and synonyms from command search |

### Reproduce Figure 7.1

Use an isolated 80×25 terminal and the packaged IDE (v0.29.0 for this
capture). For automated runs use `prepare` in `scripts/acceptance.py` with
its temporary Delve configuration guard. Create `hello` with File → New
Project. Go to line 7 and toggle the breakpoint. Run normally, return
with Esc, choose Run → Debug and wait for 40. Press O once and capture
the full terminal before opening Locals. Verify the dot on line 7, arrow
on line 8 and `answer = 42`. For the README demo, use the palette query
`brkp` to set the same breakpoint and include Continue and the return
to source. Check the website tour, quick start and video together.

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
| Performance-sensitive work | Follow the [performance requirements](#performance-requirements). Compare the affected workflow on the base and candidate with the same inputs. |
| Documentation only | Check links, commands and examples against the current tree. Run `git diff --check` and inspect the rendered Markdown. |
| Graphics starter, examples or dependency pin | Run the [graphics checks](#turbo-graphics) and packaged acceptance with empty caches. |
| Editing, files or workspace state | Exercise undo, dirty buffers, conflicting writes, cancellation and reopen as applicable. See [workspace persistence](#workspace-persistence). |
| Terminal input or rendering | Follow [terminal review](#terminal-review). Check 80×25, 132×43 and compact recovery. Include a real terminal capture for visual changes. |
| Build, Run or debugger | Confirm the intended command runs, a failed build starts nothing and Stop cleans up. Check that live Delve tests ran when debugging is affected. |
| Changes affecting the packaged starter or multi-file workflow | Run [packaged acceptance](#multi-file-acceptance-on-turbo-go-itself) from a clean commit. Keep the offline starter and self-hosting checks separate. |

## Dependency updates

Dependabot checks the IDE and graphics starter modules weekly. The
`go-dependencies` group covers direct and indirect version updates.
GitHub Actions updates run separately. Review both module files for
changes to shared dependencies. Follow the [offline template checks](#offline-graphics-template)
for starter updates, including indirect dependencies. The generator
supplies the gallery and vendored sources from the starter module.

### Terminal emulator

Keep CVT in the IDE module only. To update it, run `go get charm.land/cvt@VERSION`
with the proposed tag, then `go mod tidy`. Review the module and checksum
diffs, minimum Go versions and transitive licenses, including CVT’s Apache
2.0 license and NOTICE. Check the archive for notices of linked modules.
CI runs the following pure Go checks alongside the usual race and live
tool tests. Delve remains a separate executable.

Use a fresh temporary directory as GOMODCACHE. Run the download online,
then repeat the checks offline with the same cache and local Go toolchain.

```sh
export GOMODCACHE="$(mktemp -d)"
go mod download
export GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0
go mod verify
go test -count=1 ./internal/terminal
go build -o bin/tgo-pure ./cmd/tgo
```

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
| `internal/project` | Paths, modules, workspace and target discovery, source loading, directory scans, fuzzy matching, recent paths, editor preferences, session storage and safe saves | Define Go metadata queries and interpret their results. No child processes or UI state. Use doublestar for matching .gitignore globs in project scans. Only the Darwin project publisher imports `x/sys/unix` for exclusive directory rename. |
| `internal/terminal` | CVT, input modes, local replies and immutable screen captures | Feed raw PTY events in order. Queue replies without blocking. Freeze after the runner drains a stop, resize the live grid behind the snapshot and release it on resume. Close joins the reply reader. |
| `internal/runner` | SDK processes, build artifacts, package execution, input pipes, controlling PTYs, output, macOS clipboard commands, cancellation and debug launch | Take a request snapshot. Emit events without touching the UI. |
| `internal/lsp` | gopls protocol, workspace folders, document synchronization, requests and recovery | Exchange immutable snapshots and typed events. Use `internal/runner` to launch the server and `internal/project` for scratch modules and library paths. |
| `internal/debug` | Delve lifetime, socket, DAP messages and paused state | Keep the DAP socket and diagnostics separate from PTY bytes. Keep wire types private. Emit typed stops and accept debugger commands. |
| `templates/graphics` (separate module) | Starter source, Turbo Graphics pin and dependency checksums | Keep graphics dependencies out of the IDE and console starter. |

The linter configuration in `.golangci.yml` checks package imports in production code. Cross-package integration tests may exercise the real collaborators. Keep implementation details private and add a package only when it has a distinct responsibility.

## Turbo Graphics

[Turbo Graphics](https://github.com/cliffom/turbo-graphics) owns the library,
gallery programs, tests and benchmarks. Follow its
[contribution guide](https://github.com/cliffom/turbo-graphics/blob/main/docs/CONTRIBUTING.md)
for canvas, window and controller changes. Turbo Go owns project creation,
the offline template, gallery menus, help and debugger walkthroughs.
The root Makefile checks the separate starter module explicitly because
`go test ./...` skips nested modules.

### Offline graphics template

`make build` and `make integration` generate `bin/graphics.zip` and its
SHA-256 file beside the IDE. Run `make graphics-bundle` to refresh just
these files. Packaging runs the same [generator](../scripts/graphics.py)
with the bundled SDK. The archive and Homebrew installation include its
source for offline reading. Run the generator from a source checkout.
The IDE creates projects from the prebuilt template without Python or
network access.

The consumer module in `templates/graphics` owns the pin and checksums.
The generator disables workspaces, rejects replacements, verifies the
dependencies and runs `go mod vendor`. It copies the starter unchanged and
takes the gallery entry points from the same verified module as the library.
A clean packaging machine needs network access or a populated module cache.

The generator checks each vendored module against its pinned source.
It requires a license and compares all top-level `LICENSE*`, `COPYING*`,
`NOTICE*` and `PATENTS*` files byte for byte. Missing, empty or changed
files fail the build. Run `python3 -B -m unittest discover -s scripts` for
the notice and documentation tests. They also run in `make check`.

To update the starter, verify that the public Go proxy serves the standalone
release. Replace `VERSION` with the published tag.

```sh
cd templates/graphics
export GOWORK=off
go get github.com/cliffom/turbo-graphics@VERSION
go mod tidy
go mod verify
```

Review and commit the starter's `go.mod` and `go.sum`. Update the README
and user guide to match. Check the vendored notices, rebuild twice and
compare the SHA-256 files. Keep generated archives, local replacements
and vendor trees out of Git.

Each gallery program comes from `examples/<name>/main.go` in the pinned
module. For a new example, add its directory constant in
`internal/project/graphics.go`, label and experiment in
`internal/ide/graphics.go` and entry in `Terminal.graphics_examples`.
Project creation extracts one entry point as `main.go` alongside the
shared dependencies. Check selection with `TestGraphicsExamples` and
build every example offline.

The IDE verifies the adjacent template before copying it into a private
sibling directory. The staging worker joins all file copies before checking
the project or removing the directory. It owns cleanup until the event loop
accepts its result. Only a successful publish selects the new command. The template
checksum detects damage. Verify the distribution checksum before use.

To measure staging with the real vendor tree, run `make graphics-bundle` and
then run this benchmark from the repository root. It excludes cleanup.

```sh
TGO_TEST_GRAPHICS_DIR="$PWD/bin" go test -run '^$' -bench '^BenchmarkStageGraphics$' -benchmem -count=5 ./internal/project
```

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
experiments. Inspect the `drawing-layers`, `house`, `pie`, `scoreboard`,
`roadmap`, `quilt`, `skyline`, `dashboard`, `confirm`, `coloring`, `technical`,
`arcade` and `tileeditor` captures at all three sizes.
Check each example’s `-help-80.txt` and `-directory-help-80.txt`
captures for the gallery shortcut and the same experiment in both dialogs.
Try changing the flower color, moving the roof peak and adjusting the
window radius, then changing the shared angle on the circle and oval.
Check that a longer score stays aligned, the road narrows, the quilt
stripes turn vertical and the first building grows taller.
In Split-Screen Dashboard, change `rightTop` from 44 to 56 and check that
only the cyan graph moves down. In Confirm Quit, check Esc then N resumes
and Esc then Y exits. In Coloring Book, check that Boundary crosses the red
line. In Technical Drawing, shorten the dashes. In Arcade Title Screen,
check that a four-digit score keeps its right edge. In Tile Editor, capture
a tile, turn the source blue and stamp the original. Save, reset and reload
in memory. Repeat with `-png garden.png` in a disposable project and check
that a second save leaves the file unchanged.

The gallery check uses real Delve on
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

Keep language commands available in a blank editor. Defer the first snapshot, `go env`, gopls and scratch modules until a draft has text, a Go file opens or a language command requests analysis. Once started, synchronize empty drafts and closed files too. When changing startup, compare idle memory and time to first completion and diagnostics both immediately and after a pause.

Keep one server per IDE workspace. Use absolute paths for named sources and a distinct key and private module for each unnamed draft. Check diagnostics and navigation with multiple drafts open. Combine queued updates into the latest complete set of open Go documents. Check document versions for diagnostics and request identity, cursor and focus for replies. Convert between UTF-16 positions and editor runes at the boundary. Keep completion and import edits in one undo record. Keep live Problems separate from build Messages and definition previews separate from paused debugger sources.

Send complete text on open and after a restart. Compute incremental changes in the language worker against the last snapshot actually sent to that server. Check the negotiated synchronization mode and reconstruct the new text from UTF-16 ranges in tests, including coalesced edits and non-BMP characters.

For Organize Imports, accept only versioned text edits for the active snapshot. Exercise the pinned server with unsaved text and a restart. Check the packaged `dist/acceptance-imports-80.txt` for a kept alias and a newly resolved package. Verify undo, retry and an unchanged file on disk.

When testing gopls shutdown, keep the temporary directory until the server exits. Closing stdin lets gopls stop Go commands in separate process groups. Check both `TestLanguageServerShutdown` and `TestStopHungServer`, then run `TestLiveBrowse` with the pinned server and the race detector.

Run `make integration` for offline scratch, multi-module, Go workspace and unsaved edit tests with the pinned server. The manifest tests check that saving `go.mod` or `go.work` changes dependency resolution for unsaved Go source. Use the packaged smoke test to check that Ctrl+P, ? shows the highlighted completion’s documentation and Esc restores the selection with empty caches. Verify restart while stopped in Delve and operation without gopls. Packaged acceptance checks arrow navigation and the return to text scrolling in **See also**, follows both links from `log.Fatal` and checks that Esc restores the selection. It terminates only the disposable server, edits the buffer during recovery and checks the new diagnostic, undo and build.

## Workspace persistence

On editor activation, coalesce rapid switches and check the current
source from a worker. Discard stale results before offering recovery.
Keep acknowledges only the observed disk contents or absence. Exercise
Save, Build and Run after Keep with a second writer and a selected target.

Keep the exact saved source revision separate from the editor's LF text. Carry it through open, navigation, workspace restore, reload and build preparation. Test newline-only conflicts and protected files on macOS. Check the destination again under the directory lock before rename. Only an explicit single-file save may request conversion of mixed endings.

Keep editor preferences separate from workspace metadata. Merge applied
options under the metadata lock so an instance changing one option preserves
other instances’ choices. Test with an isolated profile, including a clean
launch, concurrent changes and a newer file version.

Keep the versioned metadata in `internal/project` separate from loaded source. Resolve the launch scope using the same rules as target discovery. The UI owns the document stack and snapshots it only after unsaved-file review succeeds on switch or exit. Stage the incoming workspace before saving the outgoing layout. Keep the original windows until both steps succeed. Save requested bounds, keeping automatic geometry responsive. Revalidate a saved target on both startup and the early Build or Run path.

On directory launch, restore usable windows before considering a root program. For a standalone module without an overlay, the launch worker may narrow Go’s query to the root package only after ruling out nested commands. Fall back to full discovery for ambiguous headers, unreadable files or other possible commands. Keep this shortcut out of explicit target selection and builds, which must consider unsaved sources.

Use disposable projects with isolated `HOME` and `XDG_CONFIG_HOME` for restoration tests. Exercise fresh app instances, cancellation, two writers, malformed state and a smaller terminal. For a packaged check, launch `tgo .` from a disposable checkout, verify the Quick Open folder and press Esc. Check the workspace name in the footer, then open files with Ctrl+O. Select a command, tile multiple packages and exit with Ctrl+Q, Q. Compare the reopened screen with `tgo .` and File → Open Workspace. Check that `tgo --clean .` returns to Quick Open without a saved target. Keep the offline scratch smoke test independent.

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
Run, breakpoint, Debug (Ctrl+P, R, D), both steps, Continue, Stop and unsaved review at 80×25 and
40×14. Record remaining gaps for [#128](https://github.com/cliffom/turbo-go/issues/128)
and [#72](https://github.com/cliffom/turbo-go/issues/72).

## Performance requirements

Keep Turbo Go quick to open, responsive to input and quiet at rest. Apply
these requirements to every feature, fix and refactor. In the PR, identify
the affected workflows and describe how you checked them. A one-line reason
is enough when there is no runtime impact.

- Keep the first edit independent of language server readiness. Preserve
  input during startup and keep Stop and cancellation responsive under load.
- Wait for events when idle. Keep blocking work off the UI goroutine.
  Bound background work and cache growth, combine superseded requests
  where safe and release discarded history, snapshots and workers promptly.
- Preserve the terminal keyboard model, undo depth, Unicode, unsaved
  changes, offline operation and real debugger stepping.
  Exercise failure, cancellation and recovery as well as the fast path.

### Evidence for sensitive paths

For changes that can affect latency, recurring work or retained resources,
choose the relevant rows below. Capture a baseline before editing and rerun
the same workload on the candidate. For new features, compare the existing
workflow with the feature inactive and measure the added cost when active.

| Workflow | What to compare |
| --- | --- |
| Launch and workspace restore | Measure time to an accepted edit in the intended buffer separately from first output and first diagnostics. Cover a blank draft, directory and explicit file as affected. Separate cold and warm caches. |
| Editing, highlighting and drawing | Use the [editor benchmarks](#editor-performance) for ordinary and large inputs. Compare time, bytes and allocations per operation. Check real terminal output for rendering or input changes. |
| History, caches and background workers | Check live memory after repeated use, eviction, cancellation and close. Sample settled CPU over a stated idle interval. Report IDE and child process resident memory separately. |
| Language tools, search, Build, Run and debugging | Measure the affected command through a usable result and through cancellation. Use the actual tools. Include the [large workspace](https://github.com/cliffom/turbo-go/issues/170) when cost scales with project size. |

Report revisions, machine, OS, tools, workload, cache state, commands,
repetitions, medians and ranges. Distinguish simulation, injected terminal
input, physical checks and live tools. Use deterministic tests for invariants
such as bounded queues and released references. Keep machine-specific timing
targets out of shared CI pass/fail checks.

### Review and release decisions

Request changes for missing evidence or unexplained repeatable regressions.
Repeat suspicious results on the same quiet machine.
Fix confirmed regressions before merge or record the maintainer's explicit
acceptance of the measured cost, rationale and linked follow-up. Report
blocked checks and keep them visible in the release decision.

Compare the combined candidate with the previous stable release on the
same machine. Record the first edit, highlighted editing, idle resource
use and any affected workflows in the release tracker. Include the packaged
IDE and check live tools separately. Carry the comparison forward each
release so small changes across PRs remain visible.

### Reproduce the performance comparison

Run `python3 -B scripts/performance.py` on a quiet Apple Silicon Mac from
a clean checkout after `./scripts/package.sh`. The opt-in harness requires
the same tools and populated module cache as packaged acceptance. It
checks that the unpacked IDE matches HEAD. Use `--suite live` for the
packaged IDE or `--suite editor` for the Go tests alone. The latter needs
no archive. Use `--runs 2` for a smoke test and the default five repetitions
for a release comparison.

For a baseline predating the harness, keep the script and its checkout
together. Use the same script from each clean source checkout. For example,
set `harness` in the candidate checkout, then run the following in the same
shell with `baseline` pointing to a separate checkout of v0.17.0.

```sh
harness="$PWD/scripts/performance.py"
(cd "$baseline" && ./scripts/package.sh && python3 -B "$harness" --legacy-directory)
./scripts/package.sh && python3 -B "$harness"
```

For baselines that launch directories blank (including v0.17.0 and v0.18.0),
`--legacy-directory` includes opening `main.go` via Ctrl+T in the edit time.
Omit it when directory launch already opens the fixture’s program.

Record the revisions, tool versions, medians, ranges and sample counts.
Keep raw output outside Git. The harness overlays the editor benchmark
test file from the harness checkout so both builds run the same history
probe. The IDE implementation and screen tests come from the checkout
being measured. The [editor benchmarks](#editor-performance) cover both
screen sizes and run separately from live measurements.

- Each live pair uses a fresh private home followed by a warm launch in
  that home. The host filesystem cache may already be warm. Preparation
  uses the same offline environment and Delve guard as packaged acceptance.
  The small module has one file. The large module follows #170 with 101
  packages, 1,001 files and 10,000 generated functions.
- At 80×25, time from process launch to the first terminal control sequence,
  the injected Ω in the expected editor and a known live diagnostic after
  undo and paste. Both directory and explicit file launches edit the fixture’s
  root main.go. Bare launches edit NONAME.GO. Times include Python process creation,
  PTY transport and marker detection. They exclude physical display latency.
- Separate untouched launches sample RSS about every 100 ms plus `ps`
  overhead for three seconds. A sampled peak can miss short spikes.
  CPU is the change in cumulative process time over the next three seconds
  as a percentage of one core. A 0.01-second counter step is about 0.33%.
  Report settled RSS separately for tgo and gopls. An absent server has
  no CPU or RSS sample. A restart during the idle interval invalidates it.

Use the [reference targets](https://github.com/cliffom/turbo-go/issues/283)
to investigate slow first edits, redraws and high idle costs. Repeat
outliers on the same hardware. For the [large workspace](https://github.com/cliffom/turbo-go/issues/170),
investigate median increases exceeding both 25% and 50 ms, or both 25%
and 32 MiB for RSS. Smaller changes can matter for fast operations.
Keep the separate 1.0 workspace rerun, including search and navigation.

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
- `BenchmarkEditSnapshot` alternates the same insertion and backspace at
  the start of each document, requesting the complete source after every
  edit. Compare it with `BenchmarkBuffer` and `BenchmarkScreen` to isolate
  snapshot construction from editing and drawing.
- `BenchmarkScreen` uses tcell at 80×25 and 132×43. Each edit dispatches one
  alternating space or backspace at the start, queues a language snapshot
  and draws with highlighting on or off. Cached draws reuse highlighting at
  the end. Scroll moves the cursor back and forth across a viewport boundary
  near the bottom (horizontally on the long line) and draws. These simulations
  exclude live gopls, terminal transport and the system clipboard. Edits
  collect completed background parses without waiting for them. Cached
  draws and scrolling start after the initial parse completes.
- `BenchmarkSyntaxBurst` measures one burst of 20 edits spaced 33 ms apart
  in a large file on an 80×25 simulated screen. It counts background parses
  started, canceled and completed, and measures the time from the last edit
  through the redraw with final name colors. The total includes input delays.
  Use `-benchtime=1x -count=5` and compare CPU separately from elapsed time.
- `BenchmarkSyntax` measures a complete scan and parse of 10,000 generic
  functions with nested calls and brackets, independent of drawing.
- `BenchmarkSyntaxScan` forces a full lexical scan on each iteration using
  one document cache, without parsing or drawing. Use `Lines` for 50,000
  short lines and `Brackets` for the same 10,000 generic functions. Profile
  them separately to distinguish span storage from bracket matching.
- `BenchmarkScreenPosition` repeats the 80×25 highlighted edit near the
  beginning, middle and end of 50,000 lines. The final row continues a block
  comment and exercises the full scan. Compare edits against a cold scan
  in `TestLocalSyntaxScan` and `TestSyntaxInvalidation`. Only reuse offsets
  when a single changed line leaves all other tokens and pairs intact.

Compare medians and ranges of the five run averages. `ns/op` measures mean
time per operation within a run. It cannot establish per-keystroke p95.
`B/op` and `allocs/op` count all allocated bytes and objects per operation,
including those later collected. The separate opt-in heap test forces GC
before editing a live 50,000-line buffer, after 200, 250 and 300 single-character
insertions, and after undoing all available edits and typing one new character.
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
the binaries. During extraction it skips Go's API history, compiler tests,
package tests, test fixtures and sources for commands already shipped as
binaries. Keep the standard library implementation, embedded data, headers
and platform files for offline builds, source navigation and Delve.
Go builds some commands from source the first time you run them. Removing
all of `go/src/cmd` breaks tools such as `go tool nm` and `go tool pprof`.

When updating the SDK, compare the command exclusions with `go/bin` and
`go/pkg/tool/darwin_arm64` in the verified download. Packaged acceptance
checks the exclusions, builds `std` and runs `go tool nm` offline using
separate empty caches. The starter checks also exercise completion and
opening and stepping into `fmt.Println`.

The archive includes the README, top-level Markdown files in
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

`scripts/package_archive.py` uses the macOS system tar to record UID and GID
zero with empty owner and group names. It omits extended attributes, ACLs,
file flags and AppleDouble metadata. Before replacing the distribution and
writing its checksum, packaging checks every member for unexpected ownership,
PAX metadata and macOS sidecar files. To check an existing archive, run
`python3 scripts/package_archive.py dist/turbo-go-darwin-arm64.tar.gz`.

`make release` runs `./scripts/smoke.sh` against the unpacked archive in an
80×25 terminal with empty Go caches, module downloads disabled and no Go
tools on the initial PATH.

## Packaged terminal verification

Run the [packaged acceptance suite](#multi-file-acceptance-on-turbo-go-itself)
for changes to Run, Debug or terminal handling. It checks signatures and
the linked CVT module’s LICENSE and NOTICE. The grid and raw recorder in
`internal/ide/testdata/grid` and `internal/runner/testdata/tty` need only
the bundled standard library. The suite injects keys and mouse reports via
tmux, checks corners and hidden resize at all three sizes and steps with
the packaged Delve. Inspect the `dist/acceptance-terminal-*.txt` captures.

Keep external program trials separate. Use the
[full-screen walkthrough](TERMINAL_PLAN.md) with a disposable gofly checkout
and a nested IDE. Record injected PTY results separately from physical
Terminal.app and Kitty input, colors, cursor, selection and resize outside
tmux. Verify the installed launcher resolves its private SDK and tools.

## Multi-file acceptance on Turbo Go itself

Use a clean, committed checkout on macOS arm64 with Go 1.27.5, Git, tmux,
Python 3.9 or newer, and Xcode or Command Line Tools with permission to debug
child processes. From the repository root run

```sh
make release
/usr/bin/python3 -B scripts/acceptance.py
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
`tgo .` shows Quick Open and Ctrl+O after Esc lists the repository root, then selects
`./cmd/tgo` in the two-command workspace. It stops the
inner command during flag setup, steps once and stops debugging before
terminal initialization. It then edits two packages, builds from `app.go`,
follows a failed Run to `main.go`, undoes the typo and repeats the debugger
check. It restores the saved layout with `tgo .` and compares the reopened screens at 80×25 and 132×43, allowing only
the session-only breakpoint dots to disappear. It also checks the saved metadata,
rebuilds, exercises compact layout recovery through Open Workspace and
checks `--clean`. Sibling modules named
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
Check `acceptance-run-debug-*.txt` for both launch hints and `acceptance-desktop-*.txt` for the starter breakpoint at all three
sizes. Compare `acceptance-preview-find-*.txt` for the single-file scope and
`acceptance-inspect-*.txt` for the inspection cursor on line 6 with execution
on line 7. Check `acceptance-find-destinations-*.txt` for Stop beside the
Find destinations. The packaged run navigates a real gopls definition and a temporary
Delve frame, steps after inspection and stops from Find help. The self-hosting
fixture uses the default line numbers for precise row checks.
Check `dist/acceptance-gutter-{40,80,132}.txt` for the continuous divider and the fallback marker at compact width. The script checks actual terminal attributes before saving plain text captures, hides and restores numbers and scrolls the diagnostic into view. Test every new prompt with Ctrl+P, ?, including Esc back to the same draft.

The tab width fixture checks the session preview, compiler and definition jumps, and unchanged source bytes. Inspect `dist/acceptance-tabs-{40,80,132}.txt`. The mouse fixture drags across tiles and double-clicks an identifier in a cascade. Compare `dist/acceptance-selection-{80,132}.txt`. Exercise the same gestures at each tab width with `TestSelectionAtTabStops`.

The inspection fixture debugs the same two-file program in both modes.
Check the caller, stack and watch captures. The caller has a different
`x`, and `y` leaves scope on return. Check the read-only result, Stop,
rerun and switching to another workspace. For a long rehearsal alternate
normal and terminal runs of the disposable repository for at least an
hour. Record the clean revision, digest, active cycles, idle CPU, child
lifetimes and memory before and after.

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

Record the [candidate performance comparison](#review-and-release-decisions)
alongside the functional walkthrough.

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

### Guide handoff

1. Before tagging, stage the documentation and compare the compressed
   archive size with the prior release. Record both sizes and explain new
   media. Give the website maintainer the full candidate commit SHA and
   affected chapters. In the website checkout, use the IDE checkout path
   and that SHA to preview the candidate.

   ```sh
   make sync-manual IDE_DIR="$ide" IDE_COMMIT="$candidate"
   make check-site
   make preview
   ```

2. Compare the preview with the packaged guide. Check the contents,
   appendices, keyboard routes, figures, quick starts and recordings.
   Report missing pages or differences before publication. Keep candidate
   snapshots out of production.
3. After an authorized stable release, send the published tag, verified
   commit and archive link to the website maintainer. Verify the tag
   resolves to the released commit. In the website checkout run
   `make sync-manual IDE_DIR="$ide" IDE_TAG="$tag"` and `make check-site`.
   Review the release snapshot and version labels in a website PR.
   Publish only with approval, then verify the live links and record
   the website revision with the release.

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
