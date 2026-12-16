# Debugger shortcuts and help

**Approved by the maintainer on December 13, 2026** for
[#13](https://github.com/cliffom/turbo-go/issues/13) during
[#34](https://github.com/cliffom/turbo-go/issues/34) planning.

The [keyboard guide](../README.md#keyboard-guide) describes what ships.
In v0.4.0, Ctrl+F7 only means Find Next and is disabled during a job.
Add Watch, Call Stack and Evaluate are deferred with #13. The decisions
below apply if work resumes.

## Which Turbo keys to keep

Use the DOS Alternate layout as the reference. Turbo C++ 3.0 selected it
under Native, but also offered Common User Access (CUA). The two columns
below follow the [User’s Guide, tables 2.1, 2.4–2.6](https://bitsavers.org/pdf/borland/turbo_c/Turbo_C%2B%2B_3.0_Users_Guide_1992.pdf#page=46).
A dash means the debugger table lists no key for that action in CUA.
[Turbo Pascal 7.0, chapter 5](https://turbopascal.nl/docs/Turbo_Pascal_Version_7.0_Users_Guide_1992.pdf#page=98)
also uses Ctrl+F7 for Add Watch and suggests the word at the cursor.

| Borland action | Alternate | CUA | Turbo Go today | Decision and reason |
| --- | --- | --- | --- | --- |
| Add Watch | Ctrl+F7 | Ctrl+F5 | Search → Find Next (Alt+S, N) on Ctrl+F7 | Share Ctrl+F7 only in paused source, where Find Next is already unavailable. Keep Ctrl+F5 for Size / Move. |
| Call Stack | Ctrl+F3 | — | File → Open Workspace (Alt+F, W) | Keep workspace switching predictable. Use Debug → Call Stack to inspect frames without replacing the workspace. |
| Evaluate/Modify | Ctrl+F4 | — | File → Reload from Disk (Alt+F, D) | Preserve file recovery. Offer read-only Evaluate through Debug so inspection cannot change program state. |
| Program Reset | Ctrl+F2 | Ctrl+F2 | File → Save As (Alt+F, A) | Keep Save As available to rescue edits under a fresh name. Ctrl+C already stops the job. Restart explicitly with Run. |
| Go to Cursor | F4 | — | Options → Syntax Colors (Alt+O, S) | Keep F4 safe in every source view. Defer Run to Cursor until temporary breakpoints can coexist with user breakpoints. |
| Trace Into / Step Over | F7 / F8 | F7 / F8 | Debug → Step Into / Step Over (Alt+D, I / O) | Keep paused steps only. Starting from idle could save files, build and execute code before reaching a useful Go frame. Require an explicit Run. |

CUA also uses Ctrl+F4 for Window → Close. Its Inspect command is distinct
from Evaluate/Modify. Keep one command catalog for Turbo Go.

## Who gets the key

Apply these rules to [shortcut and menu dispatch](https://github.com/cliffom/turbo-go/blob/main/internal/ide/commands.go)
after the [active input layer](https://github.com/cliffom/turbo-go/blob/main/internal/ide/keys.go) has had its turn.

| Context | Behavior for #13 |
| --- | --- |
| Editing | Ctrl+F7 repeats the last search or reports `Use Find first`. Ctrl+F3, Ctrl+F4 and Ctrl+F2 retain their file and workspace checks. F4 toggles colors. F7/F8 explain `Pause at a breakpoint to step`. |
| Building, running or accepting input | Disable search, watches, frame inspection, file and workspace changes and stepping. F4 still toggles colors. While the User Screen accepts input, Enter sends a line. Esc returns to source without stopping the job. |
| Paused source | Ctrl+F7 opens Add Watch for the selected frame. F7/F8 step, Ctrl+F9 continues and F4 toggles colors. Keep file and workspace commands disabled. A temporary Delve source counts as paused source. With no usable frame, explain why inspection is unavailable and keep step, continue and Stop reachable. |
| Read-only definition preview | F4 still works. Disable the other keys in the table above. A library preview has no debugger frame. Esc cancels a pending jump first, then returns from the preview. |
| Dialogs, menus and overlays | File dialogs, confirmations and debugger prompts consume their own input. Esc backs out one layer. Menus retain shortcuts for the underlying context. Opening Help or the User Screen must not turn Ctrl+F7 into Add Watch. Return to paused source first. Bracketed paste never invokes a command. |

**Ctrl+C** copies a source selection when idle. During target discovery
or a job it means Stop, even with a selection. Keep Run → Stop (Alt+R, S)
available until stopping begins. Then disable Stop and ignore repeated
requests. When saving a named file fails, keep Reload from Disk,
Save a Copy (Shift+F5, Alt+F, C) and Save As visible in Messages.
Esc preserves edits.

## Menus and context help for #13

Keep Debug's existing B (Toggle Breakpoint), I (Step Into) and O (Step Over).
Add each command to the [catalog](https://github.com/cliffom/turbo-go/blob/main/internal/ide/commands.go) only when
it works. If Alt or function keys are intercepted, press Ctrl+P or F10,
type the heading letter and then the command letter, or use arrows and
Enter to open a menu and choose an item.

Keep Ctrl+B or Compile → Build for F9, Alt+D, B for Ctrl+F8 and
Ctrl+R or Alt+R, R for Ctrl+F9. Use Help → Keyboard Help for the shortcut list.

| Debug command | Menu keys | Interaction while paused |
| --- | --- | --- |
| Add Watch | Alt+D, W | Offer the identifier under the cursor when available. Let the user edit it. Enter adds one watch. Esc cancels without changing the selection. |
| Call Stack | Alt+D, C | Use arrows and Enter to inspect a frame. Distinguish the inspected frame from the execution marker. Esc returns to the prior source and cursor. Keep the selected build target. |
| Evaluate | Alt+D, E | Inspect an expression in the selected frame. Reject assignments and calls that could execute user code. Show errors locally and leave execution paused. |

**F1** opens shortcut Help. With a completion selected it shows that
item’s documentation instead. A second F1 stays there. Esc restores the
selection. Preserve Enter on documentation links and Shift+F1 for Go
Documentation. On the first Help page opened from paused source, show
two lines when inspection is available.

```text
Ctrl+F7 Add Watch (paused source)  Alt+D, W
Alt+D, C Call Stack  Alt+D, E Evaluate
```

Show Find Next in editing Help. Never advertise both Ctrl+F7 actions
as available together. Show the menu paths for Call Stack and Evaluate.
Leave their shortcut fields empty. A missing shortcut must never match
a keystroke.

Keep the [paused footer](https://github.com/cliffom/turbo-go/blob/main/internal/ide/chrome.go) at 80 columns.

```text
 F7 Step Into  F8 Step Over  Ctrl+F9 Continue  Ctrl+C Stop  F10 Menu
```

Append `Ctrl+F7 Add Watch` when available and the full hint fits, as it
does at 132 columns. Drop clipped hints and their click targets. Keep the
menu and Help routes. In a watch prompt show `Enter Add  Esc Cancel`.

## Verification and migration

The [first five minutes](KICKOFF.md#the-first-five-minutes) passed on
the packaged [baseline](https://github.com/cliffom/turbo-go/commit/c5b5550249b3806026638c9c79fa3bd41889bca1)
in 80×25 and 132×43 tmux terminals with real Delve. Repeat at both sizes.

1. Create a program with F10, F, N and a new directory. Ctrl+F9 prints
   `Hello, Turbo Go! 42`. Esc returns to source.
2. Change `fmt` to `fmtt` on line 8. F9 opens Messages. Enter jumps to
   8:5. Undo with Ctrl+Z and rebuild with F9.
3. Toggle a breakpoint on line 7 with Ctrl+F8 and run again. Verify
   `▶●` beside `answer += 2`, Locals showing 40 and the paused footer.
   Open Debug and press Esc. The pause and source must remain visible.
4. F8 leaves `●` on line 7, moves `▶` to line 8 and shows 42.
   Ctrl+F9 finishes. Esc returns to the launch cursor with the breakpoint intact.

Before shipping #13, extend the [#33 input matrix](https://github.com/cliffom/turbo-go/blob/main/internal/ide/ownership_test.go)
and [catalog tests](https://github.com/cliffom/turbo-go/blob/main/internal/ide/navigation_test.go) for the single
contextual Ctrl+F7 binding. Check shortcuts, mnemonics, disabled reasons,
F1, clipped clicks, compact recovery and one action per gesture. Repeat
with live Delve on a failing Go test. Discard obsolete replies after a
frame change, step, continue, Stop or restart. Clear stale values on exit.
Update the README and release notes when commands ship. Explain the
paused-only change and show both menu routes. No workspace data needs
migration.

**Scope for #13.** Start with the stopped goroutine. Keep watch expressions
in memory across reruns in the same workspace, clear stale values on resume
and label unavailable values explicitly. Keep Run to Cursor separate.
Before adding it, specify cleanup on
Stop, failed launch, an earlier breakpoint and a non-executable line.
