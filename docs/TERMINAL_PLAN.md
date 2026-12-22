# Full-screen Run and Debug

## Assignment

Deliver [#196](https://github.com/cliffom/turbo-go/issues/196) in **one PR
against `main`**. Treat #321–#330 as ten ordered steps on one feature branch.
This delivery decision supersedes earlier per-issue PR instructions in GitHub.
Keep the technical dependencies and every acceptance criterion.

Use this brief to assign the implementation to a new agent.

> Implement #196 using docs/TERMINAL_PLAN.md. Work autonomously through
> #321–#330 in order. You may create or resume one feature branch, commit
> focused changes, push that branch and open or update one draft PR against
> main. Delegate independent read-only reviews to fresh agents using the
> review-agent skill after each step and on the combined PR. Fix findings,
> repeat verification and monitor CI through completion. Mark the PR ready
> only when all handoff conditions pass. Return the PR link, verified head
> SHA, evidence and remaining risks. Leave merging, closing issues, tagging
> and publishing to the maintainer.

## Start or resume

1. Read the [README](../README.md), [AGENTS.md](https://github.com/cliffom/turbo-go/blob/main/AGENTS.md),
   [project vision](KICKOFF.md), [contribution guide](CONTRIBUTING.md),
   [user guide](USER_GUIDE.md), [debugger keys](DEBUGGER_KEYS.md),
   [dialog inventory](DIALOGS.md) and [PR template](pull_request_template.md).
   Check [#128](https://github.com/cliffom/turbo-go/issues/128), #196 and
   every linked sub-issue, including current comments and dependencies.
2. Inspect `git status -sb`, staged and unstaged diffs, untracked files,
   recent commits and overlapping PRs. Preserve existing work. Record the
   current `main` SHA and the starting feature SHA. If this guide is only
   on the planning branch, carry its commit and AGENTS.md link into the
   feature branch from current `main`. Include them in the same PR.
3. Use one branch such as `codex/196-terminal`. Confirm that the
   `review-agent` skill is available. Reuse an existing implementation
   branch and PR on resumption. Compare the last verified checkpoint with
   the current diff and CI. Recheck changed steps and affected dependents.
   Keep a local record of each issue, starting and ending SHAs, evidence,
   review findings, deferred checks and next action outside tracked files.
4. Give a short plan and begin work. Report progress at each milestone.
   Resolve routine problems without waiting for approval. If blocked, continue
   independent checks and report the exact blocker. Escalate decisions that
   change scope, compatibility or data safety, and any performance trade-off
   that requires maintainer acceptance.

## Behavior to preserve throughout

- Keep the path from idea to working program short. At 80×25 a new user
  must be able to create a project, run it, follow a compiler error, fix it,
  inspect a local and step through real code without leaving the IDE.
  Preserve the classic Turbo layout, immediate editing and offline starter.
- Keep ordinary Ctrl+R and Run → Debug line based. Offer explicit Run in
  Terminal (Ctrl+P, R, T) and Debug in Terminal. The proposed local mnemonic
  for Debug in Terminal is **B** (Ctrl+P, R, B). Verify menu uniqueness
  against the current catalog. No automatic detection or new global shortcut.
- Use pure Go CVT. Keep the child on its own controlling PTY. The IDE owns
  the host terminal. No native emulator, prototype flags, hardcoded breakpoints
  or required local demo files. Keep editor mutation and drawing on the UI
  goroutine. Source remains read only during execution.

| State | Input and visible result |
| --- | --- |
| Live game | Give the program every cell and every delivered key except Ctrl+P. Esc and Ctrl+C go to the PTY. |
| Ctrl+P overlay | Open on File. U shows source. R, P sends one literal Ctrl+P. Ctrl+C or R, S stops. Esc backs out one layer. Closing the overlay restores the covered cells without a resize. |
| Running source | Ctrl+Q, U returns to the latest frame. Ctrl+C stops. Keep processing output without hidden redraws. |
| Breakpoint or completed step | Return to source and Locals, dismiss stale menus and invalidate queued input. Keep [debugger controls](DEBUGGER_KEYS.md), including unavailable source and steps waiting for input. |
| Paused source | I and O step. Ctrl+R continues to the live screen. Ctrl+Q, U inspects the frozen frame. Ctrl+C stops. |
| Frozen frame | The IDE owns input. Esc restores the same stop. Ctrl+C stops. Never replay inspection keys, gestures or paste on resume. |

## Validate every step

Apply this cycle to **each issue**, including #330, even when several
issues contribute to the same milestone.

1. **Define the evidence.** Record the step's starting SHA. Map each issue
   criterion to a test or observable result. Trace affected callers and tests.
   Capture a comparable baseline before editing sensitive paths. If a check
   needs a later integration step, name its owner and keep it pending.
2. **Implement and exercise the change.** Cover success, failure, cancellation
   and recovery. Use disposable projects, `isolateState` and the acceptance
   script's `prepare` guard, including the temporary `$XDG_CONFIG_HOME/dlv`
   file. Keep global tool settings and personal state untouched.
3. **Check the design against the repo.** Review package boundaries,
   [named identifiers](CONTRIBUTING.md#named-identifiers-and-constants),
   UI ownership, cancellation, queue bounds, idle work and stale events.
   Check input ownership, discoverability, compact layouts, unsaved edits
   and target preservation. Revisit the first-five-minutes workflow.
   Update affected guides, command help and contributor instructions.
4. **Run the checks.** For Go changes run `make fmt`, inspect the full diff
   including new files, then run `git diff --check`, `make check` and
   `make integration`. Confirm the relevant live Delve and gopls tests ran.
   Follow [terminal review](CONTRIBUTING.md#terminal-review), packaging
   and [performance requirements](CONTRIBUTING.md#performance-requirements)
   for the affected paths. Investigate repeatable regressions. Keep failed,
   skipped and simulated results distinct from passing live checks.
5. **Commit and review.** Make a focused local checkpoint commit referencing
   the issue. Give a fresh independent reviewer the `review-agent` skill,
   the issue criteria, applicable repo instructions and the entire diff
   from the step's starting SHA through the checkpoint. The reviewer reads
   the change, callers and tests and reports findings and gaps. The implementing
   agent fixes every actionable finding, adds regression coverage, reruns
   affected checks and commits fixes. Repeat independent review of the
   **whole corrected step** from the same starting SHA until the result is
   `No findings.` Record the reviewed SHA and any remaining test gaps.
6. **Advance or resume.** Start the next dependent step only when applicable
   checks and review pass. Revisit deferred criteria as soon as their
   prerequisites land on the branch. Keep missing evidence visible. Never
   substitute self-review for an unavailable independent reviewer.

## Execution order

Use a deterministic repository fixture for automated checks. The gofly
experiment in #196 and any local `bin/cvt-debug/` artifacts are reference
material only. Keep user-facing launch commands out of the catalog until
#329. Test earlier changes through package interfaces.

### 1. Prove terminal ownership under Delve

1. [#321](https://github.com/cliffom/turbo-go/issues/321) · Pin
   `charm.land/cvt` in the IDE module, starting with the tested v1.0.1.
   Check licenses, module integrity, clean and offline cached builds, and a
   create/write/read/close smoke test. Run
   `CGO_ENABLED=0 go build -o bin/tgo-pure ./cmd/tgo`. Keep normal race checks enabled.
2. [#322](https://github.com/cliffom/turbo-go/issues/322) · In
   [runner](https://github.com/cliffom/turbo-go/blob/main/internal/runner/run.go) and [debug](https://github.com/cliffom/turbo-go/blob/main/internal/debug/session.go),
   launch a fresh binary directly or through the pinned Delve. Keep DAP on its
   private socket. Start with the proven slave controlling terminal and DAP
   `stdinFrom`, `stdoutTo`, `stderrTo` redirects. Keep diagnostics separate.
   Build a disposable fixture that checks foreground ownership, /dev/tty,
   size and raw input. Break before initialization and after a key. Continue,
   cancel a blocked session and rerun. Verify cleanup of the process group,
   debugger, descriptors and workers. A simulation cannot pass this milestone.

### 2. Make the terminal usable without a public command

3. [#323](https://github.com/cliffom/turbo-go/issues/323) · Isolate CVT
   in a small adapter. Serialize emulator updates, drain replies and bound
   history. Specify how pending PTY bytes become a stable pause snapshot.
   Test fragmented UTF-8, split control sequences, queries, alternate screens,
   resize during pause and cancellation. Keep escape sequences and clipboard
   requests isolated from the host.
4. [#324](https://github.com/cliffom/turbo-go/issues/324) · Extend the
   fixture with a raw recorder and readiness signals. Encode keys and paste
   from the active modes. Test partial writes, saturated queues and stale
   input across pauses. Never silently drop input or block Stop. Preserve
   protocol replies independently of user input.
5. [#325](https://github.com/cliffom/turbo-go/issues/325) · Connect job
   events to [drawing](https://github.com/cliffom/turbo-go/blob/main/internal/ide/draw.go). Prove full-grid colors,
   attributes, cursor, graphemes and wide cells. Assert all four corners at
   80×25, 132×43 and 40×14. Exercise hidden resize, stable frozen inspection,
   resume and a changed frame. Coalesce repaints without dropping PTY bytes.

### 3. Make changes of ownership safe

6. [#326](https://github.com/cliffom/turbo-go/issues/326) · Implement the
   table above in IDE focus, menus, help and [job updates](https://github.com/cliffom/turbo-go/blob/main/internal/ide/jobs.go).
   Assert exactly `1b 03 11 0b 3f 10` for Esc, Ctrl+C, Ctrl+Q, Ctrl+K,
   question mark and Send Ctrl+P. Test a breakpoint during an overlay, a
   step that needs program input and immediate re-break after Continue.
7. [#327](https://github.com/cliffom/turbo-go/issues/327) · Route mouse
   reports by terminal mode and visible controls. Exercise the top and
   bottom rows, drags across a pause, overlay dismissal and `--no-mouse`.
8. [#328](https://github.com/cliffom/turbo-go/issues/328) · Reconcile PTY
   drain with DAP termination. Keep bounded final-screen recall separate
   from line history. Test normal exit, nonzero exit, crash, lost debugger,
   Stop from every state, shutdown and immediate restart. Assert no surviving
   workers or children, input leakage, lost final output or changed target.

### 4. Expose and verify the combined workflow

9. [#329](https://github.com/cliffom/turbo-go/issues/329) · Register both
   choices in the [catalog](https://github.com/cliffom/turbo-go/blob/main/internal/ide/commands.go), menu, palette and
   help. Reuse target selection, saves, conflict checks, working directory,
   literal arguments and fresh builds. Run ignores breakpoints. Debug uses
   verified user breakpoints or the existing entry stop. Launch nothing
   after cancellation or failure. Update README, user and debugger guides.
10. [#330](https://github.com/cliffom/turbo-go/issues/330) · Extend packaged
    acceptance with the offline fixture, real Delve and the walkthrough below.
    Check the archive, signing, installation and offline behavior. Compare the
    combined candidate to the previous stable release on the same Mac. Include
    first edit, highlighted editing, idle CPU/RSS, size, sustained output,
    visible and hidden animation, breakpoint and resume latency, Stop and
    repeated-run memory. Separate IDE and child measurements. Report physical
    checks as pending until a person performs them.

## Combined acceptance and physical handoff

Refresh the comparison with `origin/main` and inspect the full merge-base
diff. From a clean committed candidate on Apple Silicon, follow
[packaged acceptance](CONTRIBUTING.md#multi-file-acceptance-on-turbo-go-itself).

```sh
make fmt
git diff --exit-code
git diff --check origin/main...HEAD
make check
make integration
make release
/usr/bin/python3 -B scripts/acceptance.py
```

Run the walkthrough with the packaged IDE and a disposable copy of gofly
at `bb44b89` through an injected PTY. Collect separate physical results in
Terminal.app and Kitty outside tmux. Keep the external demo separate from
offline CI. Match source statements if fixture lines move.

1. Set breakpoints before `getScreen()` and on `b.AddFly()` in main.go
   (24 and 100). Debug in Terminal. Inspect Locals, then Ctrl+R.
2. Check all four corners. Open Ctrl+P, U and return with Ctrl+Q, U.
   Press Up. Expect `KeyUp (257)` in Locals. Inspect the frozen game with
   Ctrl+Q, U and return with Esc. I then O twice should expose the new fly.
3. Continue and quit with Esc. Repeat with a breakpoint just after
   `s.Show()` in backyard.go (31). Inspect two successive frames and
   confirm they differ. Stop from paused source and frozen inspection in
   separate sessions. Restart and Stop from live play with Ctrl+P, Ctrl+C,
   then from source with Ctrl+C. Check for surviving processes after each.
4. Exercise compact and large resize, mouse and overlays. Run nested Turbo Go
   as a secondary check for Unicode draft retention and Send Ctrl+P. Finish
   with ordinary console input, diagnostic navigation, real Delve stepping,
   workspace restoration and the graphics starter.
   Report the builds, terminal versions and any untested steps separately.

## One PR and final review

Open or update the single draft PR against `main` while verification is
pending. Use the
[PR template](pull_request_template.md). Reference #196 and #321–#330.
Include a table mapping each criterion to its implementation, test result
and evidence. Include an 80×25 capture, compact and large layout results,
and before/after measurements with revisions, machine, cache state,
commands, repetitions, medians and ranges. Distinguish simulation, injected
PTY input, live tools, packaged checks and physical testing.

Follow the [review loop](CONTRIBUTING.md#pull-request-review). Verify the
latest base and ask a fresh `review-agent` reviewer to inspect the complete
merge-base diff against current `main`, including interactions between steps,
tests, docs and packaging. Give the reviewer the full scope even after a
small fix. Resolve actionable findings and PR threads. After each correction,
rerun affected checks, push to the same PR and repeat the whole-PR review.
Monitor CI through completion on the latest push. Recheck the merge base
and affected tests if `main` moves.

Mark the PR ready only when all of these conditions hold.

- [ ] All ten steps and deferred criteria have passing evidence. Required
      physical checks are complete and performance decisions are resolved.
- [ ] The combined candidate passes local and packaged checks. The working
      tree is clean and the PR is mergeable.
- [ ] The latest independent whole-PR review reports `No findings.` and no
      actionable findings remain.
- [ ] The reviewed SHA, tested candidate and PR head match. The PR's
      **Go checks** run and every other required CI check passed on that SHA.

Return the PR URL, head SHA, evidence, review result and remaining risks.
If any required condition is blocked, keep the PR in draft and identify the
missing evidence. Consolidate human-only checks into one walkthrough with
focused retests for later changes. Leave the merge to the maintainer.
