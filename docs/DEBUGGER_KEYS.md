# Debugger shortcuts and help

Follow the [keyboard reference](USER_GUIDE.md#keyboard-reference) and
[#128](https://github.com/cliffom/turbo-go/issues/128). Keep the debugger
usable with default terminal settings. Do not assign function or Alt keys.

| Action | Shortcut | Menu after Ctrl+P |
| --- | --- | --- |
| Toggle Breakpoint | Ctrl+K, T | D, B |
| Build | Ctrl+B | C, B |
| Debug | Menu or Command Palette | R, D |
| Run in Terminal / Debug in Terminal | Menu or Command Palette | R, T / R, B |
| Send Ctrl+P during play | Run menu | R, P |
| Run or Continue | Ctrl+R | R, R |
| Step Into / Step Over | I / O in paused source | D, I / O |
| Step Out | While paused | D, U |
| Call Stack | While paused with frames | D, C |
| Add Watch | Paused source | D, W |
| Evaluate | Paused frame | D, E |
| Locals | While paused | D, L |
| User Screen | Ctrl+Q, U from source | W, U |
| Stop | Ctrl+C from source or the menu | R, S |

Run ignores breakpoints. Debug starts Delve and stops at the first executable
line of `main()` when no breakpoints apply. While paused, Ctrl+R continues.

Both cases of I and O work in paused source, including temporary library
frames and unavailable source. Dispatch one request per pause. Clear the
pause immediately when requesting a step. Ignore additional step requests
until the next stop. A key delivered after a new pause is a new request.

Preserve ordinary typing, clipboard and bracketed paste. Menus, prompts,
documentation, prefixes and help take precedence over direct stepping.
Ctrl+P, ? explains the current context. Press ? on a menu row to inspect
availability. Esc returns one level. Ctrl+C stops even from help and ignores
late debugger events during shutdown.

[Full-screen Run and Debug](USER_GUIDE.md#full-screen-run-and-debug) reserve
only Ctrl+P during play. Press U on the menu bar for source or Ctrl+C to
stop. From paused source, Ctrl+Q, U opens the frozen display. Esc returns
to the same stop. A step waiting for terminal input opens the live display.

For an ordinary Debug step waiting on input, open the User Screen with Ctrl+Q, U. Enter
sends the line, Ctrl+U clears it and Ctrl+D on an empty line closes input.
Ctrl+Q and Ctrl+K leave the next character for the program. File → Exit
remains available. Esc returns to source without stopping.

## Inspecting a pause

[Read-only navigation](USER_GUIDE.md#exploring-read-only-source) uses the
displayed document. Find and Go to Line own input until dismissed. In the
fields I and O are text. Ctrl+R resets Find options. Ctrl+C still stops.
Moving to another line leaves ▶, Locals and the next step tied to the
original stop. A new stop invalidates the old search even in the same file.
Keep User Screen and debugger controls available while source loads or fails.

Call Stack shows ▶ at the execution frame and ◆ at an inspected caller.
Arrows, paging and Enter select a frame. Esc from the caller restores
the execution source. I, O, Step Out and Continue always operate on the
stopped goroutine. A stop without a known goroutine offers Continue and
Stop. An inspection error leaves the execution controls usable.

Debug → Locals opens a read-only list for the current stop, even when
source is missing or still loading. Use ↑↓, PgUp/PgDn, Home and End for
rows and ←→ for long values. Esc returns to the same pause. Stepping and
Continue wait until the list closes. Ctrl+C stops from the list or help.

## Verification

Follow the [first program](../README.md#first-program) at 80×25 and 40×14.
Verify the execution marker and local value before and after O. Test I on
a call, then Continue, Stop and rerun. Exercise both menu and keyboard
routes. Check the compact footer and click each visible step hint once.

Run the [live integration and packaged tests](CONTRIBUTING.md#before-opening-a-pull-request).
TestPausedLocals, TestLocalsMouse and TestLocalsLifetime exercise the
summary, scrolling, help, missing source and invalidation across stops.
TestStepOwnershipBurst checks input priority and duplicate suppression.
TestCrossFileWorkflow and TestStepIntoStandardLibrary use real Delve.
Packaged acceptance checks a blocking read, Stop, restart, EOF and restoration.

## Expressions

Use Ctrl+P, D, W from paused source and Ctrl+P, D, E for one result.
Enter submits and Esc cancels. In Locals, press Tab twice, then Enter to open Watches.
Use Edit or Remove on the selected expression. Ctrl+C still stops.
Expressions belong to the workspace session and never enter saved state.
Results belong to a frame at a single pause. The wider footer shows Add
Watch only when the entire hint fits after the execution controls.

TestWatchControls, TestWatchLifetime and TestEvaluationProtocol cover
editing, delayed replies and unsafe expressions. The packaged inspection
exercise checks both modes. Test debugging remains deferred under
[#13](https://github.com/cliffom/turbo-go/issues/13).
