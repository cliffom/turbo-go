# Working on Turbo Go

These instructions apply throughout the repository. Start with the
[README](README.md) for setup and the first program. Keep only `README.md` and
`AGENTS.md` at the root for documentation. Put other Markdown files in
`docs/` and update the links here when adding or moving a guide.

| Document | When to use it |
| --- | --- |
| [User guide](docs/USER_GUIDE.md) | Check current behavior, keyboard and mouse controls, and workflows from editing through debugging. |
| [User guide chapters](docs/CONTRIBUTING.md#user-guide-chapters) | Preserve chapter markers and existing anchors. Check the coverage map, offline package and website preview when editing the manuscript. |
| [Contribution guide](docs/CONTRIBUTING.md) | Read before editing. Humans and agents share the same package boundaries, conventions, tests and review process. |
| [Performance requirements](docs/CONTRIBUTING.md#performance-requirements) | Assess every change, measure affected workflows and compare the combined release candidate with the previous stable build. |
| [Dependency updates](docs/CONTRIBUTING.md#dependency-updates) | Review Dependabot changes to the IDE, graphics starter and CI. |
| [Offline graphics template](docs/CONTRIBUTING.md#offline-graphics-template) | Update the standalone module pin in `templates/graphics` and verify the bundled starter and gallery. |
| [Dialog inventory](docs/DIALOGS.md) | Check dialog entry points, ownership and regression coverage. |
| [Project kickoff](docs/KICKOFF.md) | Check the design goals and first five minutes. The initial setup steps are historical. |
| [Debugger shortcuts](docs/DEBUGGER_KEYS.md) | Check the approved mappings, help and input tests before changing debugger commands. |
| [Full-screen Run and Debug plan](docs/TERMINAL_PLAN.md) | Deliver #196 in one PR. Validate and independently review each step (#321–#330) and the combined change. |
| [Pull request template](docs/pull_request_template.md) | Use when preparing a PR, including when supplying the body from the command line. |
| [v0.24.0 release notes](docs/releases/v0.24.0.md) | Use for the Skyline walkthrough and the other new Turbo Graphics v0.16.0 examples. |
| [v0.13.1 release notes](docs/releases/v0.13.1.md) | Use for the version flags and Help → About walkthrough. |
| [v0.13.0 release notes](docs/releases/v0.13.0.md) | Use for the Turbo Graphics v0.1.2 starter and existing project upgrade. |
| [v0.12.0 release notes](docs/releases/v0.12.0.md) | Use for the first drawing, gallery and graphics debugger walkthrough. |
| [v0.10.0 release notes](docs/releases/v0.10.0.md) | Use for the symbol, reference and command lookup walkthrough. |
| [v0.9.1 release notes](docs/releases/v0.9.1.md) | Use for the gutter, inline diagnostics and breakpoint walkthrough. |
| [v0.9.0 release notes](docs/releases/v0.9.0.md) | Use for the editing, import cleanup, mouse selection and tab width walkthrough. |
| [v0.8.1 release notes](docs/releases/v0.8.1.md) | Use for the debugger exit and Locals walkthrough. |
| [v0.8.0 release notes](docs/releases/v0.8.0.md) | Use for the Run, Build As and diagnostics walkthrough. |
| [v0.6.0 release notes](docs/releases/v0.6.0.md) | Use for the search and replacement release and keyboard walkthrough. |
| [v0.5.0 release notes](docs/releases/v0.5.0.md) | Use for the editor productivity release and keyboard walkthrough. |
| [v0.4.0 release notes](docs/releases/v0.4.0.md) | Use for the GitHub release description and the unsaved starter walkthrough. |

## Start with the requested change

1. Check `git status -sb` and inspect the existing diff. Preserve other people's
   changes, including untracked files. Keep unrelated cleanup out of the patch.
2. Read the issue and its acceptance criteria when available. Identify the
   existing workflows the change could affect.
3. Trace the affected behavior through its callers and tests. For a bug,
   reproduce it and add a regression test that fails before the fix. For a
   feature, cover the normal path and relevant failure or cancellation paths.
4. Apply [named identifiers and constants](docs/CONTRIBUTING.md#named-identifiers-and-constants)
   to new and changed code. Reuse the owning package's constants for internal
   IDs and states. Name shared limits, sentinels and values whose meaning
   would otherwise be unclear. Keep ordinary display text and obvious local
   values inline.
5. Apply the [performance requirements](docs/CONTRIBUTING.md#performance-requirements)
   to features, fixes and refactors. Identify affected workflows and capture
   a baseline before changing a performance-sensitive path. Explain briefly
   when a change has no runtime impact.

## Deliver a release batch

- Follow the [release workflow](docs/CONTRIBUTING.md#release-workflow).
  Compare the published release with the tracker and issue labels. Group the
  agreed issues by user workflow and state which ones are deferred.
- When parallel work is authorized, assign separate worktrees to independent
  PRs. Give shared files and final integration an explicit owner. Coordinate
  menu letters and interfaces before editing. Reuse the keyboard decisions in
  [#128](https://github.com/cliffom/turbo-go/issues/128) through 1.0.
- Carry each authorized batch through tests, review fixes and CI. Make routine
  choices within the existing conventions. Escalate product decisions that
  would change scope, compatibility or data safety.
- Verify the combined candidate. Give the maintainer one physical walkthrough
  with focused retests for subsequent changes. Report untested physical steps
  separately and respect the authorization boundaries below.
- After an authorized stable IDE release, follow the
  [Homebrew update checks](docs/CONTRIBUTING.md#homebrew-updates).

## Protect the working IDE

- Keep the keyboard path from New Program through Build, Run, diagnostic
  navigation and real Delve stepping usable at 80×25. Share command bindings
  across menus, shortcuts, help and mouse controls.
- Use one keyboard model on every terminal. Never add function-key, Alt or
  Option bindings, encoded aliases or keyboard profiles. Preserve direct Ctrl
  keys and local mnemonics. Ctrl+P owns menus, dialog focus and help, Ctrl+K
  editing and actions, Ctrl+Q navigation and search. Only word, window and
  match navigation repeat. Keep Ctrl+L and destructive edits single-step.
  Preserve input ownership, Unicode, paste, Stop and layered Esc. Check the
  [terminal review](docs/CONTRIBUTING.md#terminal-review) at 40×14 and 80×25.
- Keep editor state and drawing on the UI goroutine. Give workers snapshots,
  cancellation and a shutdown path. Ignore results from superseded work.
- Keep the first edit independent of language server readiness. Wait for
  events when idle. Bound queued work and caches, coalesce stale work and
  release discarded history and worker resources promptly.
- Test language changes with the pinned gopls from `make integration`.
  Keep scratch analysis isolated and check unsaved edits after server restart.
- Preserve unsaved edits on errors and cancellation. Switching focus must
  leave the selected command alone. Never run an old binary after a failure.
- Use disposable projects and isolated state for tests. Reuse `isolateState`
  in IDE tests and `prepare` in [the acceptance script](scripts/acceptance.py).
  Preserve the temporary Delve configuration guard described in the guide.
- Keep the bundled toolchain private to the process. Leave global Go, Git
  and debugger settings alone. Keep builds, caches, captures, private paths
  and local workspace state out of commits.

## Verify and hand off

- Report comparable before/after measurements for affected workflows.
  Request changes for missing evidence or unexplained repeatable regressions.
  Follow the [review and release requirements](docs/CONTRIBUTING.md#performance-requirements)
  before accepting a trade-off or recommending a release.
- During review, request changes for hardcoded internal IDs, duplicate definitions
  of the same concept or unnamed shared limits and sentinels. Trace each affected
  identifier from its definition to its consumers and check the tests.
  Go accepts untyped string literals even where a named string type is required.
- Follow the [verification guide](docs/CONTRIBUTING.md#before-opening-a-pull-request).
  For Go changes run `make fmt`, inspect the diff, then run `make check` and
  `make integration`. Check the guide for packaged and terminal tests.
  Do not weaken checks or replace live debugger evidence with a simulation.
- Update the user guide for changed behavior and the contribution guide for
  changed tooling, boundaries or checks. In the PR, name affected chapters
  and appendices or explain why readers are unaffected. Run `make guide-menus`
  after binding changes and review the generated diff. Check quick starts,
  recordings and screenshots. Follow the [guide handoff](docs/CONTRIBUTING.md#guide-handoff)
  for candidates and published tags. Keep version pins in their owning
  files. Review the complete patch, including new files, and run
  `git diff --check` before handoff.
- Report changes, commands, outcomes, unverified cases and remaining risks.
  When handling a PR, follow the [review loop](docs/CONTRIBUTING.md#pull-request-review)
  on its latest commit. Expect one Go checks run per PR update and a separate
  run on pushes to `main`. Use the available review skill when requested.
- Stay within the requested Git and GitHub scope. A request to open a PR
  leaves the merge decision with the maintainer. Merge, close tracking items,
  tag or publish only when authorized.
