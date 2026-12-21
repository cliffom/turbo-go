# Turbo Go — project kickoff

Build a keyboard-first, full-screen terminal IDE for Go in this workspace. Use **Turbo Go** as the working name and `tgo` as the executable. Take inspiration from the DOS editions of Borland Turbo C++ and Turbo Pascal. The most important thing to recreate is the short distance between having an idea, writing code, and seeing it work.

## The first five minutes

Imagine I have just unpacked Turbo Go on a machine with no Go tools on my PATH. I launch `tgo`, choose **File → New Project**, pick a directory, and land in a real, editable Go program. I press **Ctrl+R** and see its output. I introduce a typo, press **Ctrl+B**, and hit **Enter** on a compiler error. The cursor lands on the offending token. I fix it, set a breakpoint, choose **Run → Debug** (**Ctrl+P, R, D**), inspect a local variable, step over a line, and see its value change. I press **Ctrl+R** to continue. I never leave the IDE, edit a configuration file, or install a plugin.

Make that sequence the acceptance test for the first release. If scope gets tight, cut features around it. Preserve the working debugger.

## Make it feel like Turbo

- Open directly into a usable editor. Keep the source code dominant even at 80×25. Use a deep blue workspace, bright source text, cyan accents, light gray menus, highlighted mnemonic letters, crisp box-drawing borders, and restrained dialog shadows. Give the active window a distinctive frame and show the filename, modified state, line, and column.
- Put File, Edit, Search, Run, Compile, Debug, Options, Window, and Help across the top. Show relevant shortcuts along the bottom. Use the same command definitions for menus, shortcuts, and help. Only expose commands that work.
- Follow the [keyboard reference](USER_GUIDE.md#keyboard-reference). Keep all commands usable with default terminal settings and Esc restoration.
- Let the user flip between source and the last program screen without losing their place. Open Messages on a failed build and show Locals when execution pauses. Keep these views out of the way while typing. Use both a marker and color to distinguish breakpoints from the current execution line.
- Bring modern conveniences where they remove friction. Prioritize undo/redo, paste, Unicode, Go syntax highlighting, formatting, and useful diagnostics. Avoid a dashboard, a permanent wall of side panels, or a setup wizard.

## Own the complete toolchain experience

Write the IDE in idiomatic Go. Start with [tcell](https://github.com/gdamore/tcell) for terminal input and cell rendering unless a short evaluation identifies a better fit. Reuse maintained libraries where they save substantial work. Keep editor state, terminal rendering, command handling, and external processes independently testable. Keep the design small.

- Use the [official Go toolchain](https://go.dev/doc/toolchain) for package builds, tests, and formatting. Work with ordinary Go modules and source files. Build the active package, including sibling files. Never require a proprietary project format.
- Integrate [Delve](https://github.com/go-delve/delve/blob/master/Documentation/usage/dlv_dap.md) directly through its Debug Adapter Protocol. Manage its lifecycle locally. Run always executes normally and preserves breakpoints. Debug starts Delve and honors breakpoints in the selected command and its dependencies. If none apply, pause at the first executable line of `main()`. While paused, show the source location and real local values. Support continue, step into, step over, and stop. A debugger failure must leave the editor and unsaved work intact.
- Use [gopls](https://go.dev/gopls/) over the Language Server Protocol for live diagnostics, completion, and go-to-definition after the basic build and debug loop works. Keep it off the critical path for opening a file, building, and running.
- Ship a self-contained, platform-specific distribution with a tested combination of the Go SDK, Delve, and any language server used by that release. Pin versions, verify downloads during packaging, and include license notices. Resolve bundled tools relative to the installation. Leave the user's global Go settings and PATH alone.
- Start on macOS Apple Silicon. Verify platform debugger permissions and signing requirements early. Explain any unavoidable OS prompts in context. Test the packaged starter project offline with an empty cache and no system Go tools available. Distinguish this from third-party projects that may need network access for dependencies or a newer SDK.

## How to start

Inspect the workspace first. Give a short implementation plan and then write and run the code in the same session. Initialize the Go module and a runnable `cmd/tgo` entry point. Work in small, testable milestones.

1. **Prove the risky part early.** Create a tiny standard-library-only sample with a local variable that changes across two executable lines. Use a real Delve session to stop at a breakpoint, read the variable, step, verify the new value, and exit cleanly. Keep this as an integration test. Record any platform blocker precisely and continue independent work.
2. **Make the editor useful.** Implement the Turbo screen, menus, help strip, new/open/edit/save, scrolling, and unsaved-change protection. Create new programs in a safe directory with a valid `go.mod` and `main.go`. Support opening an existing module with `tgo .`. Wire up Build, Run, User Screen, and compiler error navigation. Never run a stale executable after a failed build.
3. **Close the loop.** Connect the tested debugger to the editor. Keep the UI responsive during builds and debugging. Handle cancellation, repeated runs, subprocess failure, and terminal restoration on exit. Package the IDE and verify the first-five-minutes scenario from the unpacked distribution.
4. **Expand once the core works.** Add Go formatting and tests, multi-file navigation, search and replace, language intelligence, watches, call stack, and richer window management. Keep other platforms in mind without delaying the first working release.

For the initial coding session, target milestones 1 and 2 and continue into 3 if feasible. Leave a runnable application, automated tests for the behavior implemented, and a concise README with exact build, launch, and demo steps. Test keyboard navigation and rendering at 80×25 and a larger size. Run `go test ./...` and `go vet ./...`. Report what you actually exercised, what still depends on locally installed tools, and what remains before the packaged IDE meets the acceptance test. Never present simulated debugger data or a static mockup as working functionality.
