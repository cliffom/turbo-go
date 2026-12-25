# Turbo Go user guide

[Installation](../README.md#start) · [First program](../README.md#first-program) · [Contributing](CONTRIBUTING.md)

Start with `tgo` for a blank editor or `tgo .` to reopen the current workspace. This
guide uses the Homebrew command `tgo`. For the manual download, use the
path to the extracted executable, such as `./turbo-go/tgo`.
Press **Ctrl+P, ?** for help in the IDE and **Esc** to return.

| I want to… | Start here |
| --- | --- |
| Get started | [Install Turbo Go](#11-install-turbo-go) · [First session](#12-create-and-run-a-console-project) |
| Learn the controls | [Keyboard reference](#keyboard-reference) · [Menus](#menu-routes) · [Dialogs](#dialog-routes) · [Mouse](#using-a-mouse) |
| Open a project | [Workspaces](#opening-and-switching-workspaces) · [Finding files](#finding-files) · [Windows](#working-with-several-files) |
| Protect my work | [Saving and recovery](#creating-files-and-recovering-edits) · [Line endings](#line-endings) · [Conflicts](#protected-files-and-conflicts) |
| Edit source | [Line numbers and tabs](#editing-and-searching) · [Words and lines](#editing-words-and-lines) · [Clipboard and navigation](#clipboard-and-navigation) · [Bookmarks](#bookmarks) |
| Search a project | [Find and replace](#find-and-replace) · [Review changes](#reviewing-replacements) · [Find in Files](#find-in-files) · [Read-only source](#exploring-read-only-source) |
| Work with Go | [Live problems](#go-language-tools) · [Completion and imports](#completion-and-imports) · [Symbols and references](#symbols-and-references) · [Documentation and definitions](#documentation-and-definitions) |
| Build and run | [Targets and automatic saves](#choosing-what-to-build) · [Arguments](#passing-program-arguments) · [Build As](#saving-an-executable) · [Program input](#entering-program-input) |
| Fix a problem | [Compiler errors](#following-errors-and-execution) · [Chapter 7 · Breakpoints and Locals](#debugging-with-delve) · [Restart gopls](#restarting-gopls) |
| Run a terminal program | [Scoreboard](#81-make-a-scoreboard) · [Input and Stop](#full-screen-run-and-debug) · [Recall](#recalling-the-last-screen) |
| Draw a picture | [Turbo Graphics](#turbo-graphics) · [Examples](#graphics-examples) |
| Look something up | [Troubleshooting](#start-with-the-symptom) · [Task index](#alphabetical-index) |

<!-- chapter: first-session -->

## Chapter 1 · First session

Make a program print 42. Then change one digit, close the IDE and run the
program again. The second answer will tell you whether you opened the
project you saved.

### 1.1 Install Turbo Go

Choose one route on an Apple Silicon Mac. Both include the Go compiler,
standard library, gopls, Delve and the graphics starter. You can finish
this chapter offline after installation.

**Homebrew.** In Terminal, run these commands.

```sh
brew install cliffom/tap/turbo-go
tgo --version
```

The tap puts `tgo` on your path. To upgrade, exit the IDE, run
`brew update` and then `brew upgrade turbo-go`. Check the version again.

**Archive.** Download `turbo-go-darwin-arm64.tar.gz` and `SHA256SUMS`
from the same [release](https://github.com/cliffom/turbo-go/releases).
Put them in a new folder. In Terminal, change to that folder and run
`shasum -a 256 -c SHA256SUMS`. Look for this line.

```text
turbo-go-darwin-arm64.tar.gz: OK
```

If verification fails, stop and download both files again. After a
successful check, extract the archive and check the version.

```sh
tar -xzf turbo-go-darwin-arm64.tar.gz
./turbo-go/tgo --version
```

Keep the extracted folder together. To upgrade, repeat these steps in a
fresh folder. Keep your projects outside it. Wherever the guide uses
`tgo`, substitute the path to the executable you just verified.

The bundled SDK applies to Turbo Go and its child processes. An external
module, cgo or a project requiring a newer Go version can need additional
tools or downloads. For the signing details and debugger requirements,
see [Start](../README.md#start).

### Checking your version

Run `tgo --version` or `tgo -v` to print the IDE version and exit without opening a workspace. A development build shows `dev` and the short Git revision when available. An asterisk marks local changes at build time.

Choose **Help → About** (**Ctrl+P, H, A**) for the same IDE version and the bundled Go SDK, gopls, Delve and Turbo Graphics versions. The graphics version applies to new starter projects. Existing projects can use a different version. Press **Esc** or choose **OK** to return to your previous view, including a diagnostic preview.

About shows **unavailable** when a component is missing or its version cannot be read. For example, `make build` leaves the SDK out of `bin/`, so **Bundled Go SDK** can show **unavailable** even when you can build and run with Go from your shell.

### 1.2 Create and run a console project

1. Start `tgo` without a path. The blank editor is called **NONAME.GO**.
   Press **Ctrl+P**, release both keys, then type **F** and **N**.
   This guide writes that sequence as **Ctrl+P, F, N**.
2. In **File → New Project**, enter `~/turbo-hello` and press **Enter**.
   Use a new directory under an existing parent. If the name is taken,
   choose a different name and use it throughout the exercises.
3. Look for `main.go`. The project also contains `go.mod`, which
   identifies the Go module. On line 6, `answer := 40` gives the variable
   its initial value. Line 7 adds two.
4. Press **Ctrl+R**. The first build can take a little time. On the User
   Screen, look for `Hello, Turbo Go! 42`. Press **Esc** to return to source.

### 1.3 Exercise — prove that the change survived

Press **Ctrl+J**, type **7** and press **Enter**. Press **End**, then
**Backspace** once. If you deleted anything other than the 2, press
**Ctrl+Z** and try again. Type **3** and check for `answer += 3`.

Press **Ctrl+S** to save. Exit with **Ctrl+Q, Q**, releasing Ctrl before
the second Q. From Terminal, run `tgo ~/turbo-hello`. Press **Ctrl+R**.
You should now see `Hello, Turbo Go! 43`. If you see a blank editor,
choose **File → Open Workspace** (**Ctrl+P, F, W**) and enter the project
directory. Check line 7 before running again.

Press **Esc**, change the 3 back to 2 and save. Leave the file open for
[the desktop tour](#21-follow-a-command-through-the-menus). You can also
[step through the addition](#debugging-with-delve) in the debugger.

<!-- /chapter -->

<!-- chapter: desktop -->

## Chapter 2 · The desktop

Find the word `answer` in [the console project](#12-create-and-run-a-console-project).
On the way, open help and return to your unfinished search without typing
the word twice.

### 2.1 Follow a command through the menus

1. Press **Ctrl+P**. Look at the headings across the top. Press **S**
   for Search, then **F** for Find. From source, **Ctrl+F** goes straight
   to the same dialog.
2. Type `answer`. **▶** points to the active field. Try **Tab** to
   visit the options and **Shift+Tab** to come back. The text stays put.
3. Press **Ctrl+P**. Here the bottom line lists places in the dialog you
   can move to. Press **?** to read help for Find.
4. Press **Esc** once. You're back at the list of destinations. Press
   **Esc** again to return to the field. Check that `answer` is still
   there. Press **Enter** to find it, or **Esc** a third time to cancel
   the search. Neither action edits the file.

On a small terminal the headings shrink to letters and the options lose
their group labels. Enlarge the terminal with Find open to see the full
names again. If you lose your place, check the bottom line before pressing
**Esc**. Each press backs out one level.

### Keyboard guide

Use **Ctrl+P** for menus and help, **Ctrl+K** for editing and actions,
and **Ctrl+Q** for navigation and search. A comma separates keystrokes.
For example, **Ctrl+K, T** means press **Ctrl+K**, release Ctrl, then
press **T** to toggle a breakpoint.

**Ctrl+P, ?** explains the current view, dialog, selection or highlighted completion. After navigating a menu, press **?** for the highlighted action, its full path or target, and any reason it is unavailable. **?** after Ctrl+K or Ctrl+Q shows that family. In contextual help **?** opens Keyboard Help. **Ctrl+P, H, H** opens it directly. Scroll with arrows or Page Up/Down. Tab opens the section index, arrows choose a section, Enter jumps and Esc returns. In text, **?** types normally.

**Run a command** from source with **Ctrl+/**. If Terminal.app beeps, press **Ctrl+Q**, release Ctrl, then press **/**. You can also choose **Search → Command Palette** with **Ctrl+P, S, K**. Type a name, menu path, common term or shortcut. For example, `brkp` finds Toggle Breakpoint, `gutter` finds Line Numbers and `save` puts Save before Save As and Save All.

Use **↑/↓** to select a match. Press **→** at the end of the query or choose **Fill** to complete the name without running it. **Enter** or a double-click runs the command with its usual dialogs and confirmations. If a command is unavailable, the palette explains why. **Ctrl+U** clears the query. **Esc** returns to the same cursor and selection. **Ctrl+C** still stops a running job.

During a run or debugging session, the palette is unavailable on the User Screen and in paused frames without source. **Ctrl+/** shows a brief footer notice and preserves the program status or debugger error.

**Look up a command** with **Ctrl+P, H, H** then **/**. You can also press **/** on the Shortcuts page in contextual help. Type a command, a common term such as `args` or `gutter`, a menu path such as `Debug Breakpoint`, or a shortcut such as `Ctrl+K, T`. Results update as you type, even when gopls is offline.

Use **↑/↓** to browse matches and **Page Up/Down** to read longer descriptions. Each match shows its menu path, keys, purpose and availability when you return. **Ctrl+U** clears the search. **Enter** and **Esc** return to the same help page without running a command. **Ctrl+C** still stops a running job.

### Editor preferences

Open **Options** with **Ctrl+P, O**. A check mark means the option is on.
Turbo Go remembers Line Numbers, Syntax Colors, Automatic Identifier
Completion and the tab width you apply. They follow you to other windows
and workspaces, even with `--clean`. To restore the defaults, check all
three switches and choose **Tab Width**, **R**, then **A**.

### 2.2 Arrange the desktop

Open a second window with **Ctrl+N**. Press **Ctrl+P, W, T** to tile
the windows. The double border follows the active file as you press
**Ctrl+Q, ↓**. Use **↑** or **↓** again to cycle, then press **Esc**
to finish switching. If only one window fits, enlarge the terminal.
Press **Ctrl+Q, Z** to give one file the desktop and repeat to restore
the layout.

Try **Window → Size / Move** (**Ctrl+P, W, S**). Move the frame with
the arrows, press **Tab** and use the arrows again to change its size.
Press **Esc** to undo the adjustment or **Enter** to keep it. Return to
the untouched blank window and press **Ctrl+W** to close it.

### Using a mouse

In terminals that report mouse events, click a menu heading and then a command or a file in **Window**. Hover to inspect a row. The wheel moves through the active dropdown. Press and release on the same row to choose it, or drag off to cancel. Click another heading to switch menus or outside to dismiss. You can also click a shortcut or its label along the bottom, including the current dialog’s actions. Click a field to focus it or a dialog row to select it. In long lists, use the wheel, click the scrollbar arrows or track, or drag the thumb. Use Enter or the action button to accept the selection. Double-click a file or folder in Open, Quick Open or Open Recent, or a match in Find in Files, to open it directly.

Pressing a dialog button hides its shadow. Release on the same button to activate it. Drag off and release to cancel the click, including on Discard and Reload. Dialog shortcuts in the footer also wait for release.

- Click visible source to focus that window and place the cursor. Clicking a line number or marker goes to the start of the line. **Ctrl+K, T** still toggles the breakpoint.
- In editable source, drag from one cursor position to another to select text. Reverse direction to extend past the starting point. The selection stays in the original window. Double-click a word to select its letters, digits and underscores. Press **Esc** to clear the selection.
- Wheel over a source window to focus it and scroll three lines. Long files have a scrollbar just inside the right edge. Click the track to page or drag the solid block. The cursor stays on its line until it reaches the edge, then moves with the page.
- Drag the lower right corner to resize, then drag the top border to move within the desktop. Release to accept. **Esc** or a terminal resize cancels a pending move or resize. **Ctrl+Q, Z** still maximizes and restores the window.

In full-screen Run and Debug, the program can request clicks, wheel events,
drags or motion anywhere on its grid, including the first and last rows.
Turbo Go supports cell coordinates with classic, UTF-8, urxvt and SGR
reports. **Ctrl+P** opens the IDE menu. Click **U Editor** or press **U**
to see source, then **Ctrl+Q, U** to return. The menu and frozen debugger
screen keep mouse input local. Release a held button before starting a
new gesture after a switch, resize or breakpoint.

For native terminal selection, start with `tgo --no-mouse .` (also works with `--clean`). With capture enabled, some terminals offer a selection override such as Shift-drag. The modifier depends on your terminal and multiplexer settings. All keyboard commands work without mouse support.

### 2.3 Exercise — find a command without running it

In `main.go`, press **Ctrl+P, H, H** and **/**. Type `gutter`.
Find **Line Numbers** and note its menu path. Press **Esc** to leave
the lookup and **Esc** to close help. Now press **Ctrl+P, O, L**.
The numbers disappear. Repeat the command to bring them back.

Try the same query in the [Command Palette](#keyboard-guide). Press
**Esc** while the result is highlighted to keep the numbers as they are.
See [menu routes](#menu-routes) and [dialog routes](#dialog-routes)
for the complete lists of local keys.

<!-- /chapter -->

<!-- chapter: workspaces -->

## Chapter 3 · Files and workspaces

Put two files side by side and save two different versions of a note.
You'll use the copies to [search across files](#find-in-files) in Chapter 4.

### 3.1 Make a second file

1. Open `tgo ~/turbo-hello` from Terminal. If you used another name
   for [your project](#12-create-and-run-a-console-project), use it here.
2. With `main.go` active, press **Ctrl+N**, type `count count` and
   press **Ctrl+S**. Check the **Base** folder, then enter `notes.txt`
   and press **Enter**. Use a fresh project if this name is taken.
3. Press **Ctrl+P, W, T**. Switch tiles with **Ctrl+Q, ↓**.
   Press **Esc** to finish switching.
   The filename changes as you move. The command in the bottom row stays
   the same. Running the program still runs the Go project.
4. Focus the saved note and close it with **Ctrl+W**. Press **Ctrl+T**,
   type `notes`, select `notes.txt` and press **Enter**. If it isn't listed, press
   **Esc** and use **Ctrl+O** to open it by path.

### Opening and switching workspaces

- `tgo` opens a blank **NONAME.GO** at line 1, column 1, even inside a project. Type immediately or use **Ctrl+P, F, N** for New Project. Opening a file replaces the untouched buffer and keeps an edited draft in its own window. Exiting an untouched buffer creates no source file. Scratch sessions can update Open Recent and your editor preferences.
- `tgo .` or `tgo path/to/project` restores saved windows, focus, cursors and layout. Turbo Go checks the saved command independently of the file you’re editing.
- `tgo path/to/file.go` restores that workspace and focuses the requested file, opening it if necessary.
- **`tgo --clean .`** skips the saved layout and command. Exit normally to save the new arrangement. See also `tgo --help`.

On a first visit, with `--clean` or when no saved files can be opened, Turbo Go uses the directory you requested.

- If the only command includes a `main.go` in that directory, it opens automatically.
- For a library, several commands or other files, **Quick Open** lists files relative to that directory. Type part of a name and press **Enter**. **Esc** leaves a blank draft in the workspace. You can edit without choosing a build target.
- If there are no files to browse, the editor starts blank. **Ctrl+O** and **Save As** start in the requested directory.

The desktop footer shows the workspace name on the right, followed by a divider and the build target. For example, `turbo-graphics│./examples/bounce` means Run starts the bounce example even if you’re editing another file. The footer leaves one space at each end when there’s room. Compact layouts use the full row. The workspace name stays in the footer when you switch files, create a draft or select another target. Each editor keeps its filename centered in the top border as focus changes.

While editing, use **Ctrl+P** for menus, **Ctrl+/** for the Command Palette and **Ctrl+R** to run. You can also click these hints. If a build finishes or a diagnostic moves a shortcut before Turbo Go handles your click, the click won’t activate a different command. As space gets tight, the footer drops the Menu and Commands labels before shortening names. The workspace and target stay together whenever both fit, even beside **Ctrl+U Details**. A canceled scan can appear as **Stopped**, a failed scan as **Failed** and a workspace with no command as **No cmd**. During a run, the footer shows **Ctrl+C Stop**. If the program can read input, **Ctrl+Q, U** opens the User Screen even when the hint doesn’t fit. When paused, stepping, Continue and Stop take priority. Dialogs and other views show their own controls until you return to the editor.

**Ctrl+C** while a workspace is loading at startup cancels the launch and returns to a blank editor.

To switch workspaces in the IDE, press **Ctrl+P, F, W** for **Open Workspace** and enter the directory or a file path. This restores window order, focus, cursors, scroll positions, layout, sizes and zoom. Relative paths start in the directory where you launched Turbo Go. **Ctrl+P, F, P** saves the current layout and returns to a blank editor. Stop running jobs first. Both commands review unsaved files before leaving. Press Esc to cancel during review or while loading. A failed load or save keeps the current windows open. Completed file saves still stand.

Opening more files with Ctrl+O, creating a program or using Close All keeps the current workspace association. **Ctrl+Q, Q** saves that workspace’s layout on exit. Go workspace members share a layout. Otherwise Turbo Go uses the enclosing module or the file’s directory. Symlinks and alternate spellings of the same directory on case-insensitive disks share state. Open Recent shows workspace paths first, then fills unused slots from global history.

Turbo Go reads files from disk, skips missing or unreadable windows and adjusts positions to shorter files and smaller screens. It checks the saved target against current Go discovery. If the command or module changed, use **Ctrl+P, C, T** to select a target before running again. Reopening never saves source, builds or runs a program.

On macOS, private versioned JSON files live in `~/Library/Application Support/turbo-go/workspaces/`, named by a hash of the workspace root. They contain paths, layout and command metadata. Source, unnamed drafts, undo history, breakpoints, watch expressions, debugger views and program output stay out. Finish the unsaved-file prompts to save the layout. Cancelling exit leaves the previous layout intact.

Editor preferences are separate from the layout. On macOS they live in
`~/Library/Application Support/turbo-go/preferences.json`. The file holds
only the settings and their format version. Missing or damaged preferences
start with the defaults. Apply an option to replace damaged settings.
If the file is unwritable or comes from a newer version, you can still
edit and change the display for the current launch.

A damaged layout is ignored and can be replaced with `--clean`. Newer versions are left alone. If another instance already saved a different layout, Turbo Go reports the conflict on exit and keeps the newer file.

### Finding files

**Ctrl+O** starts in the active file’s folder or the folder where you started the draft. On launch this is the directory passed to `tgo` (the current directory if omitted). Use ↑/↓ or Page Up/Down to select a row. Enter opens a file or descends into a folder. With an empty path, press Backspace or click **[../]** to go up one level. Esc returns to your previous view.

The line below the list shows which path **Open** will use for the highlighted row. When there is room, it also shows the file size or folder label and the last modification time.

You can also type or paste a path. Relative paths start in the displayed folder. Press **Ctrl+B** or choose **Browse** to list a typed folder’s contents. **Enter** opens its Go entry file. **Tab** moves focus to the list. Selecting a row makes it the Open target. Click Path or tab back to the field to use the typed path again. **Ctrl+U** clears it from anywhere in Open.

With the list focused, type the start of a name to highlight it. Match the spelling and case. Pause for a second to start another name. Your typed path stays available in the field.

After you open a typed path or browse a typed folder, **Ctrl+Y** or **▼** in Path shows up to 20 distinct destinations from this session. **Enter** copies the full path into the field for editing. **Esc** restores your draft. The arrow keys still navigate the folder when history is closed.

In file and project dialogs, **Base** shows where relative paths start. If a path is rejected, **Ctrl+P, ?** shows the full error. When paths share a filename, the lists keep differing folders visible. A row number distinguishes entries that still look alike after shortening. Open keeps the start and distinguishing part of long filenames visible. Press **Ctrl+P, ?** in a file list, search results or Select Target to inspect the full selection. In Unsaved Changes, Reload and Mixed Line Endings, **Ctrl+P, ?** identifies the file under review, even when a running program keeps another window active. When a field scrolls, click **‹** or **›** to reach the start or end of the text.

Turbo Go treats folder names literally, including `[`, `*` and `?`. When choosing an entry file, it looks for `main.go` first, then `main.go` in the first matching subfolder of `cmd`, then the first `.go` file in the folder. Ties follow filename order.

**Ctrl+T** searches the nearest enclosing Go module, falling back to the current folder. Type letters in order, such as `idmgo` for `internal/ide/messages.go`. Quick Open shows up to 100 matches with relative paths. Yellow characters show how each path matches, including in the startup picker. For example, `main.go` matches c**m**d/gotris/rot**a**t**i**o**n.go** because the `m` comes from `cmd`. It skips hidden entries, symlinks, `vendor` and `node_modules`. Esc cancels a search even while scanning.

Quick Open (including the startup picker) and [Find in Files](#find-in-files) read `.gitignore` in the search root and its subfolders on each scan. A leading `/` anchors a pattern to the folder containing that file. A trailing `/` matches directories only. Use `*`, `?` and character classes within a name or `**` across folders. Later rules win, including more specific rules in subfolders.

For example, put `/bin/` and `*.log` on separate lines at the root. Add `!keep.log` in `pkg/.gitignore` to include `pkg/keep.log`. An exception cannot bring back a file inside a skipped directory or override the built-in exclusions. Missing, unreadable or oversized (over 1 MiB) ignore files are skipped. No Git installation is needed. Rules apply even to tracked files.

Use **Ctrl+O** to browse to an excluded file or type its path. Build and target selection are unchanged.

**Ctrl+E** reopens recent files and Go modules. If a module has no conventional entry file, the browser opens at its root. Delete removes the selected history entry without touching the file. Turbo Go saves up to 24 paths locally on workspace change or exit in `~/Library/Application Support/turbo-go/recent.json` on macOS.

### Working with several files

Press **Ctrl+O** to open another file without losing the current one. **Ctrl+Q, ↓** and **Ctrl+Q, ↑** cycle in opening order. The title shows the window position and an asterisk for unsaved changes. **Ctrl+P, W** lists open windows, with a check mark on the active file. Use arrows and Enter or press a digit from 1 to 9. Duplicate filenames include their parent directories.

Press **Ctrl+.** (Control and period) to open **Window Selector**. If your terminal beeps or inserts a period, press **Ctrl+P**, release Ctrl, then press **W** twice. The highlight starts on the active window. Type letters in order to filter the displayed names, including folders shown for duplicate filenames. For example, `svm` matches `server/main.go`. **Ctrl+U** clears the filter.

- Press **1–9** to focus a matching window immediately. Filtering keeps the original window numbers. A digit with no matching window leaves the selector open. Paste a name to include digits in the filter.
- Use **↑/↓** or **Page Up/Down** and **Enter** for any window, including windows 10 and above. **Esc** cancels without switching. **Ctrl+P, ?** shows the selected file’s full path.

Press **Ctrl+P, F, E** to reopen the last closed file at its previous position. Repeat to go further back. After Close All, the last focused file comes back first. Turbo Go keeps up to 20 positions in this workspace until you switch workspaces or exit. Open Recent has its own history.

Reopen uses an existing window, including unsaved edits, or reads the current file from disk. It adjusts the position if the file or terminal is smaller. A missing file gives an error. Repeat to try the next entry. **Esc** cancels a pending read and keeps the entry. Reopen keeps the selected command. It cannot restore discarded text, unnamed drafts or temporary previews.

Each window keeps its cursor, scroll position, undo and redo history, and breakpoints. Opening a path again brings its existing window forward. Closing a window returns to the most recently focused one. Closing the last window leaves a blank editor.

Use **Ctrl+P, W, T** to tile files side by side or **Ctrl+P, W, A** to cascade them. The double frame marks the active window. **Ctrl+Q, Z** maximizes the active window and restores the previous arrangement on the next press. If the terminal becomes too small to tile, Turbo Go temporarily shows the active file. Enlarge the terminal to see the tiles again.

Press **Ctrl+P, W, S** to adjust the active window. Arrow keys move it and **Shift+arrows** resize it. **Tab** switches between moving and resizing with plain arrows. The bottom border shows the size and position. Press **Enter** to accept or **Esc** to cancel. Tile or Cascade resets manual adjustments.

**Ctrl+P, F, L** saves all modified documents. **Ctrl+P, W, O** and Exit ask about each modified file. Press **Enter** or **S** to save, **D** to discard, or **Esc** to cancel. If an unnamed draft needs a filename, **Esc** in Save As returns to its Unsaved Changes question. Press **Esc** again to cancel the review. No windows close until the whole review succeeds. Cancelling preserves pending discards. Files already saved stay saved. A save conflict stops the operation and shows the affected file.

### Creating files and recovering edits

Click **Save** or press **Ctrl+S** in an unnamed buffer to open **Save As**. Type an unused filename such as `greeting.go` and press **Enter**. The **Base** line shows where a relative name will be saved. **Esc** keeps your draft. Once the file has a name, **Save** writes to it directly.

**Ctrl+N** or **Ctrl+P, F, F** opens **New File**. Start typing immediately. The first save asks for a name and defaults to the folder of the file you were editing. Turbo Go numbers additional drafts, such as **NONAME2.GO**, so you can tell them apart during Save All. To create a Go module with `go.mod` and `main.go`, use **Ctrl+P, F, N** for **New Project**.

**Ctrl+P, F, A** saves the current text under a new name and continues editing there with the same cursor, undo history and breakpoints. The original stays on disk. **Ctrl+P, F, C** writes a copy and keeps the original window and any unsaved changes. Both commands require an unused name in an existing folder. Leading and trailing spaces in typed or pasted paths are part of the filename, just as in Open. Relative paths start in the active file’s folder, or the folder shown on the Base line for an unnamed buffer. The selected command stays the same.

When two Turbo Go instances edit the same file, the first save wins. The other instance reports a conflict and keeps your edits. This also applies to Save All and automatic saves before Build or Run. If a save reports that the folder is busy, retry after the other save finishes.

### Line endings

Saving keeps uniform LF or CRLF endings and writes the final newline only if it is in the buffer. Changing just the line endings outside Turbo Go counts as a disk conflict. For edits to a file with mixed endings, press **Ctrl+S** and choose **L** for LF, **W** for Windows CRLF, **C** for Save a Copy or **Esc** to cancel. L and W convert the whole file. The default is Cancel. Save As and Save a Copy write new files with LF endings. Save All, closing a modified file with Save, Build and Run stop at mixed endings until you choose a format with Ctrl+S. Retry the interrupted command after saving.

### Protected files and conflicts

You can read and build unchanged files. To save edits, you must own the file and have owner write permission at save time. Turbo Go keeps the current ordinary permission bits, including execute bits. Opening a symlink edits its resolved target. Turbo Go refuses to replace a substituted symlink, a file with multiple hard links, or a file with special permission bits, file flags, an access control list or extended attributes. macOS manages its own provenance attribute. Saving creates a new inode with new timestamps and requires matching ownership and group.

If a save fails, your edits stay in the window and Build or Run stops before launch. Use **Ctrl+P, F, C** to write the text to an unused name in a writable folder. A copy has its own permissions and metadata. You can also restore write permission if appropriate and retry, or use a tool that preserves the original metadata. In a batch, earlier successful saves stand and pending edits remain unsaved.

Turbo Go briefly locks the containing folder while it rechecks and replaces a file. This advisory lock coordinates Turbo Go instances. Other editors can still write between the final check and replacement.

When you switch back to an editor, Turbo Go checks the saved file in
the background. It also checks when the terminal reports that it regained
focus. There is no continuous scan. If you edit before a check finishes,
Turbo Go drops that result. You can always reload or save explicitly.

If you see **File changed on disk** or **File missing**, check the name.
An asterisk means you have unsaved edits. Press **Ctrl+P, ?** for the path.

- **K** or **Enter** keeps the window as it is, even if it has no edits.
  Keep acknowledges this disk version. A later change can prompt again.
  Save, Build and Run still check the original file for conflicts.
- **R** reads the current disk version. With edits, confirm **R** again
  to discard them. A missing file cannot be reloaded.
- **C** saves a copy under a separate name. Use this to rescue the text
  even if the original disappeared. Your current window keeps its name
  and any unsaved edits. Canceling the path returns to the decision.
- **Esc** leaves both versions alone. Unlike Keep, it allows the same
  warning when you return. Saving a copy also leaves the change pending.

To reload at any time, use **Ctrl+P, F, D**. With unsaved edits, choose **R** to replace them, **C** to save a copy, or **Esc** to cancel. Cancel is the default. Canceling Save a Copy returns to the Reload or Mixed Line Endings decision that opened it. After saving a copy, reload separately when ready. Replacing text clears line breakpoints. **Ctrl+Z** restores the previous text and breakpoints. Retry the interrupted save, build or run yourself.

### 3.2 Exercise — keep both versions after a conflict

Use only the disposable `notes.txt` you just created. Before you begin,
check that `rescue.txt` doesn't already exist in that directory.

1. In Turbo Go, press **End** and type a space followed by `local`.
   Leave the asterisk beside the title. Your window says `count count local`.
2. In a second editor, open the same `notes.txt` from disk, replace
   its contents with `outside`, save and close that editor.
3. Return to Turbo Go. If the change appears, press **K** to keep your
   edits. Press **Ctrl+S**. The message says the file
   changed on disk. Press **Esc**. Your own line is still in the editor.
4. Press **Ctrl+P, F, C** for **Save a Copy**, type `rescue.txt` and
   press **Enter**. The active window is still `notes.txt`. Open the
   copy with **Ctrl+O** and check for `count count local`. If the copy
   failed, keep the original window open and try another unused name.
5. Return to `notes.txt`. If prompted, press **K**. Press **Ctrl+P, F, D** for **Reload from Disk**,
   then **Esc**. Your edit is still there. Once you've checked the copy,
   repeat **Ctrl+P, F, D** and press **R**. The note now says `outside`.
   Switch to `rescue.txt` to see your own version again.

<!-- /chapter -->

<!-- chapter: editing -->

## Chapter 4 · Editing and searching

Open [the recovery copy](#32-exercise--keep-both-versions-after-a-conflict)
or make a new text file containing `count count local`. Save it as
`rescue.txt` in a disposable project. You'll change the first word, stop
the review at the second and check which version the search sees.

### 4.1 Change one match and stop

1. Go to the beginning with **Ctrl+J**, **1**, **Enter**. Press
   **Ctrl+Q, A** for Replace.
2. Press **Ctrl+U** to clear the search field and type `count`. Press
   **Tab**, clear **New text** with **Ctrl+U** and type `total`.
3. Press **Ctrl+R** inside the dialog to reset the options. Check
   **Current file** and **Forward**. Press **Tab** to reach Options,
   then **P** to turn on **Prompt on replace**. Press **Enter**.
4. At **Confirm Replacement**, press **R** once. At the second match
   press **Esc**. The line now reads `total count local`. Leave it unsaved.
   If the wrong file or word appears in the first prompt, press **Esc**
   before accepting anything and start again.

Press **Ctrl+Q, I**, clear the field with **Ctrl+U**, type `total` and
press **Enter**. Look for `rescue.txt` in the results. The scanner read
your open window even though the disk copy still begins with `count`.
Select that result and press **Enter**. Press **Ctrl+Z** once to get
`count count local` back.

### Editing and searching

The lower left of each window shows the line and display column. **‹** and **›** in the bottom frame indicate horizontal scrolling and more text to the right on this line. The bold title and double frame identify the active window. The window number stays at the right.

Line numbers are on by default in every window and preview. The highlighted number marks the cursor line. **Options → Line Numbers** (**Ctrl+P, O, L**) hides the numbers and highlights the divider at the cursor line instead. Toggle again to restore the numbers. The field reserves at least three digits and grows with the file until the window closes.

Source starts directly after the gutter divider. Any space there is indentation in the file. The gutter keeps the execution arrow **▶**, breakpoint **●** and problem flag **!** in separate columns. A single dot marks a breakpoint, leaving the line number and source colors unchanged. The paused execution line stays highlighted across the window, even when you move the cursor elsewhere.

**Options → Tab Width** (**Ctrl+P, O, T**) changes how source tabs appear in all windows, previews and paused code. Tabs advance to the next multiple of 4 columns by default. Use the arrows or **2**, **4** or **8** to preview a different spacing. Press **Enter** on the choice or **A** to apply. **R** resets the preview to 4. **Esc** cancels. The setting leaves source bytes, selections, undo history and indentation commands unchanged. Live Problems shows display columns. Compiler messages keep the original byte columns.

In source windows, **Ctrl+Q, →** moves to the end of a word and **Ctrl+Q, ←** moves to its start. Words contain Unicode letters, decimal digits and underscores. Movement skips punctuation, spaces, tabs and blank lines. If no word remains it stops at the file boundary. Hold Shift on the arrows to extend from the original anchor, including across it. Try **Ctrl+Q, Shift+→** before π in `pkg.π_2(x)`. In read-only source, shifted word movement moves without selecting.

**Ctrl+← / Ctrl+→** and **Ctrl+Shift+← / Ctrl+Shift+→** work one word at a time when the terminal delivers them. The next plain arrow moves one character. If the system intercepts these keys or you want to repeat, press **Ctrl+Q**, release Ctrl, then use the arrows.

Hold **Shift** with the arrows, Home, End or Page Up/Down to select text. Esc clears a selection. Typing, pasting or deleting replaces the selection in one undoable edit. Use **Ctrl+X**, **Ctrl+C** and **Ctrl+V** across windows and macOS apps. During discovery, Build, Run or debugging, **Ctrl+C** takes priority as Stop. While a job is stopping, pressing **Ctrl+C** again leaves the current view and clipboard unchanged.

### Editing words and lines

Press **Ctrl+P**, then **E** for Edit. Use these local letters.

- **L** or **G** deletes to the previous or next word boundary, following the same rules as word movement. With a selection, either command deletes exactly that text.
- **E** deletes the current line or every line touched by a selection, including partially selected lines. Deleting the only line leaves an empty editor.
- **D** duplicates the current line below it, keeping breakpoints and bookmarks on the original. Duplicating a last line without a final newline adds a separator between the lines and leaves the copy unterminated. With a selection, the command inserts an exact copy immediately after it and selects the copy.
- **I** or **N** shifts the selected lines in or out, just like **Tab** or **Shift+Tab**. Indent adds a tab to each line, including blank lines. Unindent removes one initial tab or up to four leading spaces. The block stays selected for another shift. Without a selection, **Tab** inserts a tab at the cursor. **Shift+Tab** removes a tab immediately before the cursor, even in the middle of a line. Otherwise it unindents the current line by one level. If there’s no indentation to remove, nothing changes.
- **O** toggles line comments. It adds `// ` after indentation on each nonblank line, including existing comments in a mixed selection. If all nonblank lines start with `//`, it removes one pair of slashes and at most one following space. The affected lines stay selected when you start with a selection.

Toggle Comment, Delete Line, Indent and Unindent leave the last line alone if the selection ends at its first column. These editing commands leave the clipboard untouched. Each change takes one **Ctrl+Z** to undo. **Ctrl+Y** redoes it.

In Go source, type `(`, `[`, `{`, a double or single quote, or a backtick to insert both halves and leave the cursor between them. For example, typing `func test(` gives `func test()` with the cursor between the parentheses. Type the closing character to move past it. **Ctrl+Z** removes a newly inserted pair in one step. Pairing works before gopls starts. It leaves pasted text, comments and the contents of literals alone.

In Go source, **Enter** between `{` and `}` creates an indented blank line for the body and aligns the closing brace with the opening line. **Ctrl+Z** returns to the inline pair. Typing `}` on the blank line reuses the closing brace from the split. In other files, **Enter** copies the indentation without expanding braces. Elsewhere in Go source, **Enter** copies leading whitespace and adds a tab after a Go opening brace, even with trailing spaces or a comment. Typing a closing brace on a blank line aligns it with the matching opener. Pasted text keeps its indentation. **Ctrl+G** still formats the file explicitly.

**Options → Syntax Colors** (**Ctrl+P, O, S**) toggles Go colors and bracket highlighting. On the classic blue desktop, type names are mint and function and method declarations and calls are pink. In `b.Text() != b.saved.Text`, only the first `Text` is pink. The colors use the current buffer and work without gopls. In large files, keywords and bracket matches update as you type. During rapid edits or window switches, name colors catch up after a brief pause. Incomplete code and ambiguous calls such as type conversions can affect how names are colored.

Place the cursor directly on `(`, `)`, `[`, `]`, `{` or `}` to highlight its partner in the focused editor if both are visible. This leaves the cursor and scroll position alone.

In source, **Ctrl+]** jumps between matching Go parentheses, brackets or braces. Turbo Go checks the character under the cursor first, then the one just before it, including at the end of a line. It ignores comments, strings and rune literals and works without gopls. Try **Ctrl+P**, **S**, then **M**. If no pair is found, the cursor and selection stay put. In editable source, **Ctrl+Q, P** returns from a successful jump.

### Clipboard and navigation

If macOS clipboard access fails, Turbo Go reports it and uses its internal copy. After a failed Cut or Copy, Paste keeps using that copy until a successful Cut or Copy updates macOS. Terminal paste still works.

If you type while **Ctrl+V** waits for the clipboard, Turbo Go inserts the paste before your edits. Moving the cursor, clicking or switching windows cancels a pending editor paste. Your edits still apply in order in the original window, including line breaks, tabs and deletions.

**Ctrl+J** opens **Search → Go to Line** for the displayed source, including scratch programs and read-only previews. Type or paste a single line number in the displayed range, which includes unsaved edits. A trailing newline is fine. Tabs or line breaks between digits keep the prompt open for correction.

**Enter** moves to the first column, clears the selection and scrolls the line into view. Correct invalid numbers in the prompt or press **Esc** to leave your position and selection unchanged.

In editable source, **Ctrl+Q, P** restores your previous position and selection. **Ctrl+Q, O** revisits the destination. A jump that moves the cursor or clears a selection replaces the previous Forward history. Repeating a jump without changing either keeps that history.

### Bookmarks

In editable source, press **Ctrl+D** to list bookmarks **0–9** across open windows. Press a digit to jump, **S** then a digit to set it on the current line, or **C** then a digit to clear it. You can also select a row with ↑/↓ and press **Enter**. Moving an occupied number shows the old and new locations. Press **Enter** to confirm a move or clear. **Esc** returns to the same slot, then **Esc** closes the list. From **Ctrl+P**, press **S** for Search, then **J**, **S** or **C**.

The list shows the window number, filename and line. **Jump to Bookmark** uses unsaved text. Press **Ctrl+Q, P** to go back or **Ctrl+Q, O** to go forward. On the User Screen, **Ctrl+D** still ends program input.

Several bookmarks can share a line. For example, if you join lines bookmarked as 2 and 7, **Ctrl+D** lists both numbers at the same location. Clearing 2 leaves 7 available. **Ctrl+K, T** changes only the breakpoint. Bookmark commands leave breakpoints and the selected command alone.

Bookmarks follow their lines as you edit. Deleting a whole line removes its marks. Save and Save As keep them with the open window. Save a Copy leaves them in the original window. Closing a window removes its bookmarks. Switching or closing the workspace or exiting Turbo Go clears all bookmarks.

**Ctrl+G** keeps bookmarks and breakpoints on lines it can identify by their Go tokens, including reordered imports. For repeated lines it also checks the surrounding code. A single blank line keeps its bookmarks between two matched lines. If formatting changes the file, collapsed blank lines and lines without a unique match lose their marks. **Ctrl+P, F, D** clears bookmarks in the reloaded window only when the text changes. The status line lists the cleared numbers. **Ctrl+Z** restores the previous text and bookmarks unless you cleared or reassigned those numbers yourself. **Ctrl+Y** reapplies the change.

### Find and replace

Press **Ctrl+F** for Find or **Ctrl+Q, A** for Replace. You can also press **Ctrl+P**, **S** for Search, then **F** or **R**. Type a single line of literal text in **Text to find**. In Replace, press **Tab** to enter **New text**. An empty replacement deletes the match. In **New text** history, **Delete** recalls an empty field. Quoted entries recall literal text, including `"Delete"` and `"(empty)"`. Dollar signs and backslashes are literal.

The active dialog has a double-line frame. **▶** marks keyboard focus. Opening help hides the underlying focus and default indicators until you return. **Tab** and **Shift+Tab** move between fields, panels and buttons, wrapping without changing any values. **Enter** runs the focused button or the default **« OK »**. **Help** or **Ctrl+P, ?** explains the controls. **Esc** returns from help or cancels the dialog.

| Control | Keyboard |
| --- | --- |
| Text fields | Type or paste literally. ↑ recalls the last entry. ↓ from the draft or a click on ▼ opens a history list. Use arrows or Page Up/Down to select an entry. Ctrl+P, ? shows the full value. Enter or a double-click copies it into the field for editing. Esc restores the draft. Ctrl+U clears the field. |
| Options | ↑ and ↓ move between checkboxes. Space toggles the focused box. **C** toggles Case sensitive, **W** Whole words only and **P** Prompt on replace. |
| Direction | Select **F**orward or **B**ackward with the arrows or the underlined letter. |
| Scope | Choose **C**urrent file, **S**elected text or **A**ll open files. Select text before opening the dialog to enable Selected text. |
| Origin | **F**rom cursor includes the caret and wraps once. **E**ntire scope starts at the first eligible match going forward or the last going backward. |
| Buttons | Outside text fields, **O** runs OK, **L** Change All, **N** Cancel and **H** Help. |
| Reset | Ctrl+R restores case-sensitive, forward search from the cursor in the current file, with whole words and prompting off. Both fields keep their text. |

Panel letters work in the focused panel. Case-insensitive search uses Unicode folding. Letters, decimal digits and underscores are word characters.

Try **Ctrl+F**, type `count`, then press **Tab**, **C**, **W**, **Enter** with the initial settings. In `count COUNT counter`, Find highlights the first word without selecting it. Repeat forward to reach `COUNT`. The prefix of `counter` is skipped.

**Ctrl+L** repeats forward once. **Ctrl+Q** then comma repeats backward and period repeats forward. Each wraps once in the last valid scope. All open files includes unsaved edits and follows opening order, reversed for backward search. Selection uses the original bounds, even across lines. Replacements adjust the bounds. After unrelated edits, select the text again and start a new search.

Fresh dialogs start in Current file with From cursor selected. Confirmed matching options and direction carry over. The last 20 distinct queries and 20 replacements, including an empty replacement, stay in memory until you switch workspaces or exit. Cancelling a dialog leaves the defaults alone.

### Exploring read-only source

In a library definition preview, during Build or Run, or when Delve pauses, use the **Search** menu or the usual shortcuts on the source in front of you. Press **Esc** from the User Screen to inspect the source. **Ctrl+Q, U** returns to program input with your draft intact.

- **Ctrl+F** or **Ctrl+Q, F** searches the displayed file only. Selected text and All open files are unavailable, even if an editor has a selection. Case, whole words, direction and origin still work.
- After a successful Find here, **Ctrl+L** moves forward once. **Ctrl+Q** then **comma** or **period** moves backward or forward. Continue with ↑ or ↓, then press **Esc** to finish in place. A new preview, job or stop needs a new Find. Use ↑ in the field to recall a query. Confirmed queries and matching preferences are shared. Your editable search and its scope stay separate.
- **Ctrl+J** or **Ctrl+Q, L** jumps to a line. **Ctrl+]** or **Ctrl+Q** then **[** or **]** jumps to the matching bracket. These jumps leave Back and Forward alone. **Esc** cancels the current dialog or repeat before leaving a preview.

At a breakpoint, try finding a different line. **▶** stays on the execution line. **I**, **O** and **Ctrl+R** still step into, step over and continue from there. If the frame changes or the job ends, any open Find or Go to Line closes. Without source, navigation is unavailable. You can still step, continue, stop or open the User Screen. **Ctrl+C** stops the job even from a dialog or help.

At narrow widths, **Ctrl+P** in Find shows **T O D S R** for Text, Options, Direction, Scope and Origin so **Ctrl+C Stop** stays visible during a job.

### Reviewing replacements

Use **OK** to replace one match. From **New text**, press **Tab** then **L** for Change A**l**l across the scope. With All open files, Change All first lists the affected files and actual change counts. For a case-insensitive search, move through the files with ↑ and ↓ to see an example from each file. Replacing `demo` with `demo` can still change `DEMO`. **Delete** indicates removal. Quoted replacement text is literal, including `"(delete)"`. Long previews keep the changed part visible. Press **Ctrl+P, ?** to read the full values and the selected file’s path. Press **Enter** to apply or **Esc** to cancel. Undo once per changed file with **Ctrl+Z**.

OK and individual review use the chosen origin. Change All without prompting considers each line from the left in Forward mode and from the right in Backward mode. When matches overlap, the first one that would change the text wins.

For individual decisions, Tab to Options and press **P** for **Prompt on replace** before starting. The confirmation dialog centers itself and shifts above or below the match when needed. On short screens, look for the match in brackets inside the dialog. An ellipsis inside the brackets marks a shortened match. **Ctrl+P, ?** shows the complete match and proposed change.

The default button stops review. **R** replaces the displayed match, **S** skips it and **A** applies all remaining changes, with the same confirmation across open files. New text is never searched again during review. **Esc** stops immediately. Before any edits it restores the original window, selection and scroll position. Accepted edits stay in memory. Undo each **R** separately and undo **All Remaining** once per affected file. No search command saves files.

### Find in Files

Press **Ctrl+Q, I**, check the displayed root, type text and press **Enter**. Case, whole words, Ctrl+R and history work as in Find. The search covers the modules listed in the active `go.work` (including external members), a standalone module or a plain directory. An omitted module is searched independently. From an unnamed buffer without a project, the search starts from the launch directory. The same .gitignore exclusions as Quick Open apply to disk files and open windows. Workspace rules apply to members under the workspace root. External members start with their own rules. **Ctrl+O** opens an excluded file without adding it to results. Named open files in scope contribute their current text, including unsaved changes, instead of their disk contents.

Use arrows, Home, End or Page Up/Down to select a result. Long scans show a file count. Rows show a relative path, line, rune column and an excerpt with the match in brackets. Press **Ctrl+P, ?** for the full search text and selected location. **Enter** checks that the line still matches and opens or reuses its window. **Ctrl+Q, I**, then **Tab, P** returns to the last results. In Find in Files, you can also press **Tab** out of the field and press **P** for **Previous results**. **S** from the list starts a fresh search. **Esc** cancels a scan or leaves the list. This search is read-only and keeps your build target, Messages and Live Problems.

Opening a result from disk rechecks the path for symlinks and enforces the same file size limit as the scan. The scan excludes hidden entries, symlinks, `vendor` and `node_modules`. It counts unreadable entries, binary or invalid UTF-8 files and files over 2 MiB as skipped. It reports truncation if it reaches more than 1,000 results, 10,000 files or 50,000 directory entries.

If a shortcut is intercepted, press **Ctrl+P**, **S** for Search, then **F** for Find, **N** for Find Next, **P** for Find Previous, **R** for Replace or **I** for Find in Files.

### 4.2 Exercise — select a Unicode word

In a new draft (**Ctrl+N**), type or paste `π_2 + 1`. Press **Home**,
then **Ctrl+Q**, release Ctrl and hold **Shift** while pressing **→**.
The selection covers `π_2`. Type just `X`. The line becomes `X + 1`.
Press **Ctrl+Z** once to bring back the whole word. This draft is for
editing practice, so you can ignore the missing Go package declaration.

To try the clipboard, press **Esc** to finish any selection. Press
**Home** and select the word again. Press **Ctrl+C** to copy, then
**End** and **Ctrl+V** to paste. Check for a second `π_2` at the end.
Undo the paste. **Ctrl+X** cuts a selection. During a running job,
**Ctrl+C** stops the job, so finish the run before practising.

Set bookmark 2 with **Ctrl+K, 2** if that slot is free. Switch windows
with **Ctrl+Q, ↓** and press **Esc**. Press **Ctrl+D** and choose **2**
to return to the draft. Close it with **Ctrl+W** and choose **D** only
if you want to discard this practice text.

<!-- /chapter -->

<!-- chapter: go-tools -->

## Chapter 5 · Go language tools

How can the editor find an error in a file you haven't saved? Turbo Go
sends the text in your open Go windows to **gopls**, the Go language
server. Try giving it a different spelling from the one on disk.

### 5.1 Check an unsaved edit

1. Open the [console starter](#12-create-and-run-a-console-project)
   with the original `answer += 2`. Save it with **Ctrl+S**. If you
   need a fresh copy, choose **File → New Project** (**Ctrl+P, F, N**)
   and give it a new directory.
2. Press **Ctrl+J**, **8**, **Enter**. Starting at column 1, press **→**
   four times to move past the tab and `fmt`. Type **t**. Leave the
   import on line 3 alone. The call now begins with `fmtt.Println`.
3. Wait for `undefined: fmtt`. Press **Ctrl+K, P** for Live Problems.
   You may also see an unused import. Look for the error on line 8.
   Press **Esc** to return to the editor. The asterisk beside `main.go`
   means the change is still in memory.
4. Choose **Options → Restart gopls** (**Ctrl+P, O, G**). Open Live
   Problems again. The list may be empty while the server starts. Wait
   for the same spelling error to return. The saved file still says
   `fmt.Println`.
5. Press **Esc** and **Ctrl+Z** once. Check for `fmt.Println`. The
   diagnostics clear after gopls checks the corrected text.

If you see a different error, compare the call with the import before
editing anything else. Avoid Build and Run during this experiment.
Both can [save the change](#choosing-what-to-build).

### Go language tools

In a blank session you can explore the menus, Help and file browser without starting gopls. Turbo Go starts the bundled server when you type or paste into a draft, open or restore a Go file, create a project or request a language tool such as completion, Live Problems or Restart gopls.

One server sees unsaved edits in every open Go file, including files from other modules. Turbo Go analyzes each unnamed draft in its own private temporary module. You can keep editing while the first results load.

Live Problems underlines the affected text. On supported terminals, errors use red, warnings yellow, information cyan and hints a muted dotted line. Other terminals may show a plain underline. A **!** in the gutter marks a problem whose range starts on this line but is empty, entirely out of view or otherwise unavailable for underlining.

- Read the message on the current line or press **Ctrl+K, P** for Live Problems across all open files. Use ↑/↓ to select a problem. The selected location and message wrap in place. When a shortened location could refer to several open files, its number matches the Window menu. If more lines remain, scroll with ←/→. Press Enter to jump to the source. **Ctrl+P, C, M** shows the last build messages.
- An ellipsis in the status line means the problem preview is incomplete. Press **Ctrl+U** or click **Details** in the footer to read the full message. If several problems share a line, the one you jumped to appears first. Scroll with ↑/↓ or Page Up/Down and press **Esc** to return to the same spot.

### Completion and imports

In Go source, type three characters of a name and pause for 150 ms. For example,
if another file in the same package defines `func helper(text string)`, type
`hel` inside `main`. The first suggestion is selected. Type `p` to narrow the
list or press **Backspace** to broaden it. Below three characters the list
closes. **Enter** accepts the visible selection and puts you inside `helper()`.
While waiting or when there are no suggestions, **Enter** starts a new line.

**Esc** silences suggestions for the rest of that name. The next name is
eligible again. Automatic suggestions skip comments, literals, known declaration
names, complete keywords, exact matches and pasted text. They include names
already in scope. For names that require a new import, request completion explicitly.

**Options → Automatic Identifier Completion** (**Ctrl+P, O, A**) is on
by default. Turn it off to stop these suggestions. Dot and
manual completion still work immediately, even after **Esc**.

- Type a dot after a package or value, or press **Ctrl+K, M** or **Ctrl+Space**. Keep typing to narrow the list. **Backspace** broadens it again, even after a typo leaves no matches. For example, erase `app` from `fmt.app` to see all of `fmt.` again. Deleting the dot or pressing **Esc** closes the list. Press **Ctrl+Space** or choose **Edit → Complete** to reopen it.
- Use ↑/↓ to highlight a suggestion and **Enter** to accept it. Accepting a function or method such as `fmt.Fprintln` places the cursor inside `()` so you can type arguments immediately. This also works for fields and variables that gopls shows with a function signature, such as `flags.Usage`. Completion keeps the name alone in assignment targets, struct field keys and comparisons with `nil` on either side. A predicate in a switch case gets parentheses, as in `case isReady():`.
- A callback with no return values stays a function reference when you pass it as an argument, store it in a struct or slice, send it through a channel or assign it to a variable. Examples include `t.Cleanup(cleanup)`, `Config{Handle: cleanup}` and `flags.Usage = customUsage`. If the function returns a result, completion defaults to a call. Existing arguments and inline comments stay in place.
- Completing a name in a documentation comment or a function declaration leaves the suggested text intact. **Tab** still indents. When gopls supplies a missing import, Turbo Go applies it with the completion. One undo removes both. Accepting a suggestion neither saves the file nor installs a package.
- **Edit → Organize Imports** (**Ctrl+P, E, Z**) asks gopls to remove unused imports and add missing imports it can resolve in the current Go file, including unsaved changes. **Esc** cancels a pending request. Typing also cancels it. **Ctrl+Z** reverses the whole change. The command leaves files on disk untouched and does not install packages. **Format Go** remains separate.

**Format Go** (**Ctrl+G**) applies Go formatting to the current source
in one undoable edit. If formatting fails, read the syntax error in
Messages, correct it and try again. A syntax error or an already
formatted file leaves every mark in place. Otherwise, check the status
line for cleared [bookmarks](#bookmarks) and breakpoints. A count tells
you how many breakpoints were lost when some survive.

### Symbols and references

From a Go source window, open **Browse** with **Ctrl+P, B**. These commands use gopls and include unsaved changes.

- **P** opens **Package Symbols**. Type part of a name to filter declarations in the current package, ignoring case.
- **W** opens **Workspace Symbols**. Type a name or abbreviation to search across packages. Compare the kind, package and path to tell similar names apart. Both browsers show up to 100 matches. Narrow the filter to see more.
- **R** runs **Find References** on the name at the cursor. Try it on `answer` in the program created with **Ctrl+P, F, N**. **Decl** marks the declaration and **Use** marks a reference. Each row includes the file, line and a source excerpt when available. The list holds up to 500 locations. To find matching text in comments or strings, use [Find in Files](#find-in-files).
- **L** reopens **Reference Results** at the last selection. After an edit, the list is marked stale. Return to the symbol and run **Find References** again before jumping.

Choose a row with ↑/↓ or Page Up/Down. **Ctrl+P, ?** shows the full location. **Enter** or a double-click opens it, reusing unsaved windows and previewing library source read-only. Use **Ctrl+Q, P** for Back and **Ctrl+Q, O** for Forward. **Esc** cancels a pending file load and keeps the selection. Press **Esc** in the list to return to the editor. Browsing preserves your build target.

### Documentation and definitions

- With a suggestion highlighted, press **Ctrl+P, ?** to read its signature and available documentation before inserting it. Links in completion help follow the imports in your editor, including aliases and versioned paths such as `example.com/widget/v2`. Scroll with ↑/↓ or Page Up/Down. **Esc** returns to the same selection. Press **Enter** to accept it or **Esc** again to dismiss the list.
- In the editor, **Ctrl+Q, H** shows documentation for the symbol under the cursor, such as `Println`. Press it just after the opening parenthesis in a call like `log.Fatal(` to see the function signature and documentation while you type. **Ctrl+P, H, H** opens Keyboard Help.
- In either documentation popup, **Tab** selects the first **See also** link and **Shift+Tab** selects the last. Use **↑/↓** to move between links or keep pressing **Tab** or **Shift+Tab** to cycle. **↑** on the first link returns focus to the text. **Page Up/Down** always returns to scrolling the text.
- Press **Enter** to follow a selected link. For example, with `strings` imported, type `strings.NewReader("x").Si` and highlight `Size`. Press **Ctrl+P, ?**, **Tab**, then **Enter** to read about `Reader.ReadAt` without inserting the suggestion. **Esc** cancels a lookup or returns one page at a time, preserving the selection and scroll position. If gopls cannot resolve a link, the current page stays open.
- Press **Ctrl+Q, G** on a name. Project definitions open in editable windows, reusing unsaved buffers. Standard library and module cache sources open in temporary read-only previews outside the window list and recent files. **Page Up** and **Page Down** use the full preview height even when your editors are tiled. Use **Ctrl+Q, P** and **Ctrl+Q, O** to retrace jumps, or Esc to leave a preview. While a definition is loading, Esc cancels only that jump. Closing an editor removes its locations from both directions of the history. Looking up a definition keeps the selected build target.

### Restarting gopls

When you save changes to `go.mod` or `go.work`, Turbo Go restarts gopls to pick up the new dependencies and resends your open Go files, including unsaved edits. Language tools may take a few seconds to refresh.

After a crash, Turbo Go retries after 1, 2 and 4 seconds and sends the latest open text. If the server stays offline, the source status line shows **Ctrl+P, O, G** for Options → Restart gopls. Editing, saving, building, running and debugging work independently of gopls.

### 5.2 Exercise — follow a value and a function

In the corrected starter, go to line 6 with **Ctrl+J**, **6**, **Enter**.
Press **→** once to move past the tab onto `answer`. Press **Ctrl+P, B, R**
for **Find References**. Look for the declaration on line 6, the addition
on line 7 and the value passed to `Println` on line 8. Select the last
use and press **Enter**.

Now press **Ctrl+F**, enter `Println` and press **Enter**. With the
cursor on the name, press **Ctrl+Q, H** to read its documentation.
Press **Esc**, then **Ctrl+Q, G** to see how Go implements the function.
The standard library opens in a read-only preview. Press **Esc** to
return to your program. If the lookup takes too long, **Esc** cancels it.

Compare the three references with the values you see when you
[step over the addition](#72-step-over-the-addition).

<!-- /chapter -->

<!-- chapter: build-run -->

## Chapter 6 · Build and run

A successful build tells you the program compiled. A successful run
tells you what it did. Start by running a working program, then break
one line and see what happens to the previous result.

### 6.1 Follow a compiler error back to source

1. Open the [console starter](#12-create-and-run-a-console-project).
   Press **Ctrl+R**, check for `Hello, Turbo Go! 42` and press **Esc**.
2. Go to line 8 with **Ctrl+J**, **8**, **Enter**. Press **→** four
   times and type **t** so the call begins with `fmtt.Println`.
   Press **Ctrl+R** without saving first.
3. Turbo Go saves the change and builds again. **Messages** opens.
   You should see `undefined: fmtt` instead of a second greeting.
   A failed build never launches the previous executable.
4. Select the error for line 8 with the arrows. Press **E** to read
   the explanation, **Esc** to close it and **Enter** to jump to
   `fmtt`. Press **Ctrl+Z** once, check for `fmt.Println` and press
   **Ctrl+B**. Look for **Build successful**. This time the program
   doesn't run. Press **Ctrl+R** to run it again and **Esc** to return.

Compare this with [the unsaved error](#51-check-an-unsaved-edit).
Live Problems follows your edits. Messages keeps the report from the
last job, even if you've since corrected the line.

### Choosing what to build

Open a project with `tgo .` or **Ctrl+O**. If you started in a blank
editor without a project, press **Ctrl+R** on your draft. **Save Program**
asks for a new directory under an existing parent. Press **Esc** to
keep editing or enter a new path to create `main.go` and `go.mod` and
resume Run. If you return to an unnamed draft after selecting a target,
Build and Run use that target and leave the draft untouched.

**Ctrl+B** checks compilation using a temporary output file. Source is read-only during jobs.

Turbo Go starts its search where you opened the project, even if you switch windows while it scans. It asks Go for commands in the enclosing module or the modules listed in `go.work`. If the workspace omits your module, Turbo Go uses that module on its own. Outside a module it checks just the current package.

A single command is selected automatically. With several commands, the first Build, Run or Debug asks you to choose one. The right end of the desktop footer shows the selected command, even when you switch files. On narrow screens the hints take priority. Highlight Run, Build or Select Target and press **?** for the full package path and module root. A number such as `#2` distinguishes shortened paths in discovery order.

**No target** means several commands are available and you haven't chosen one yet. You can keep editing. To choose which program to build, run or debug, press **Ctrl+P, C, T** (**Compile → Select Target**). **No command** means the scan found no runnable package. Open a workspace with a command or use **Ctrl+P, F, N** for **New Project**. See [build and setup errors](#build-and-setup-errors).

**Scratch** indicates an unnamed buffer. **Finding…** means a scan is running. **Missing** means the saved command no longer matches. **Scan failed** and **Scan stopped** distinguish errors from cancellation. Use **Select Target** to rescan from the file or directory you opened in the active window. The scan includes unsaved package declarations.

Use the arrows, Home, End or Page Up/Down. Enter selects the command and resumes a pending Build, Run or Debug. Esc cancels. Opening, switching or closing source windows keeps your selection. New Project selects the new module. Closing all files returns to a blank editor. Turbo Go remembers the selected command when you leave a workspace.

For example, launch `tgo .` in this repository. Open `internal/ide/jobs.go` in Quick Open (**Ctrl+T** if you restored saved windows) and edit it. Press **Ctrl+B** and choose `./cmd/tgo` when prompted to build Turbo Go while you stay in that file. **Ctrl+R** runs the same command from its package directory. **Ctrl+P, R, D** debugs that same command.

Before a build, Turbo Go checks open Go sources in the command and its dependency packages for external changes, then saves edits in those packages. Unsaved imports count. Automatic saves skip tests, names starting with a dot or underscore and unrelated packages. Use Ctrl+S or Save All for other files, including module and workspace files. A conflict or an unsaved edit to a dependency in the Go module cache stops the build. Choosing Keep in a [disk change warning](#protected-files-and-conflicts) preserves the selected command. Resolve the conflict and retry. A failed Run never launches an earlier binary. If a command disappears, select another one explicitly. **Ctrl+C** stops discovery, a build or a running job.

### Passing program arguments

Press **Ctrl+P, R, A** for **Run → Arguments**. If the project has no selected command, choose one first in Select Target. Check the target in the dialog and enter the arguments only. For example, `--name "Ada Lovelace" "" *` passes four arguments, including an empty string and a literal asterisk.

Separate arguments with spaces. Single or double quotes group text. Outside single quotes, a backslash makes the next character literal. For example, `a\"b` passes `a"b` and `'a\b'` passes `a\b`. Pasted tabs and line breaks become spaces. Turbo Go passes arguments directly, so `$HOME` and wildcards stay literal.

**Enter** confirms without running. **Esc** keeps the previous arguments. **Ctrl+U**, then **Enter**, clears them. **Run** and **Debug** use the same arguments. Continue resumes the current process. Each command keeps its own arguments until you switch or close the workspace or exit. They stay out of saved layouts and recent history.

### Saving an executable

Press **Ctrl+P, C, A** for **Compile → Build As**. Select a target if prompted. Edit the suggested name or clear it with **Ctrl+U**. Relative paths start in the selected command’s directory. Absolute paths and `~/` work too. Use an existing folder. Type spaces directly, without quotes. **Enter** submits the path and **Esc** cancels.

For an existing file, **R** confirms replacement. **Enter** on Cancel or **Esc** returns to the path field. **Ctrl+P, ?** shows the full path. Choose a destination outside open documents, build inputs and protected files. Symlinks, directories, Go source names, `go.mod`, `go.sum`, `go.work` and `go.work.sum` are unavailable.

Build As saves the same source edits as Build and creates a normal executable even with breakpoints set. It never starts the program. **Ctrl+C** stops the build. A failed build or cancellation before publication leaves any previous executable intact. Turbo Go rechecks the destination under the same advisory folder lock used for source saves, then publishes the complete executable atomically. The status line shows the result. For the full path of the last successful export, highlight Build As and press **?**. **Ctrl+B** still builds to a temporary path and **Ctrl+R** always builds afresh.

### Following errors and execution

On a failed build, select a diagnostic in Messages with ↑/↓ and press **Enter**. Turbo Go opens the file at the reported token or brings its existing window forward. **Ctrl+P, C, M** (Compile → Messages) recalls the last list and selection, even after switching targets. Relative paths still use the original build directory. Use ←/→ to read long messages. If a file or position is unavailable, choose another row or press Esc.

**Keep errors beside your code.** Press **Ctrl+P, C, L** for **Compile → Diagnostic Panel**. It opens the last selected list below the editor, using Live Problems if there are no Messages. **▶** marks the focused list. Press **Esc** to edit with the panel visible or **Enter** to jump to the selected error. Use **Ctrl+P, C, L** again to focus the panel and **L** to hide it. In a full list, **L** moves it to the panel. Messages shows the last build or job report. Live Problems follows unsaved edits and marks modified files with an asterisk. The panel gives way to dialogs, jobs and Locals.

**Preview a diagnostic.** With either list focused, press **Space** for a single preview or **P** to follow the selection as you move. The read-only preview uses open edits first. Previewing another file leaves your windows, cursor and recent paths alone. Press **Enter** to jump, or **Esc** to return to the list. Press **Esc** again for source.

**Understand an error.** In either list, press **E** for an offline explanation of an undefined name, unused import, type mismatch or missing return. Other errors show the original message. **Esc** returns to the list.

From source, press **Ctrl+Q, V** for the previous error or **Ctrl+Q, N** for the next. For the keyboard menu route, press **Ctrl+P**, **C** for Compile, then **V** or **N**. A failed build selects Messages. Open Live Problems with **Ctrl+K, P** or Messages with **Ctrl+P, C, M** to choose a list, then return to source. Each list remembers its own selection.

The status line shows the list, row number and whether the jump wrapped. Turbo Go skips unusable locations and leaves you in place if none are available. Live Problems follows the selected diagnostic as the list changes. If you fix it, Next Error visits the row that took its place and Previous Error visits the row before it. **Esc** cancels a pending file lookup.

### Entering program input

Ordinary Run and Debug keep the last 64 KiB of output and submitted lines on the User Screen. Input is line based.

The User Screen opens when a program starts or continues, even before it prints. Edit the bottom line with arrows, Home, End, Backspace and Delete. Ctrl+U clears it. Paste inserts text without submitting it and drops control characters, including newlines. **Enter** sends a line and echoes it into the output. **Ctrl+D** on an empty line closes input while the program keeps running. **Ctrl+C** stops it.

If a clipboard read fails, is interrupted or yields no usable input, the User Screen keeps your draft and adds only the characters you typed while waiting. Queued Enter and Ctrl+D have no effect. Check the draft before pressing Enter again, especially if Turbo Go used an internal copy.

A breakpoint returns you to source and Locals. [Inspect the call stack or watch an expression](#73-inspect-local-variables) while the program is paused. When I or O waits for input, press **Ctrl+Q, U** to type. The draft survives a pause in the same run. After Stop, or after leaving the finished User Screen with Esc, you return to the original editor position.

### Shortcuts during a job

During ordinary line input Ctrl+K and Ctrl+Q leave subsequent text alone. Use **Ctrl+P, F, X** to exit. Output and diagnostic lists keep their own navigation. Ctrl+Q offers Exit there and Ctrl+K offers Live Problems when available. In Keyboard Help only Exit is available through these two prefixes. Read-only source supports [Find, Go to Line and Matching Bracket](#exploring-read-only-source). A pause without source still allows Locals, stepping, Continue, Stop, User Screen and Exit.

Build and Run [save changes in the selected command and its dependencies](#choosing-what-to-build). Open only projects you trust.

### 6.2 Exercise — print a ticket

Create a separate **File → New Project** (**Ctrl+P, F, N**) in a new
directory named `ticket`. Keep the original starter for Chapter 7.
In the new `main.go`, press **Ctrl+A** and paste this whole program.

```go
package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	fmt.Println("Route:", os.Args[1:])
	fmt.Println("Passenger?")
	in := bufio.NewScanner(os.Stdin)
	if in.Scan() {
		fmt.Println("Ticket for", in.Text())
	}
}
```

1. Press **Ctrl+P, R, A** for **Arguments**. Clear the field with
   **Ctrl+U**, enter `"North Pier" 7` including the quotes and press
   **Enter**. The destination and the number are two arguments.
2. Press **Ctrl+R**. Look for `Route: [North Pier 7]` and `Passenger?`.
   The route was available as soon as the program started. Type `Ada`
   and press **Enter**. Only now can the scanner read the passenger's
   name. Check for `Ticket for Ada` and press **Esc**.
3. Run it again. At the question, press **Ctrl+C**. Look for **Stopped**
   back in the editor. You can also choose **Run → Stop**
   (**Ctrl+P, R, S**).
4. Press **Ctrl+P, C, A**, clear the proposed name with **Ctrl+U**
   and enter an unused name such as `ticket-demo`. Press **Enter**.
   Look for **Built** and the path. There is no passenger prompt.
   Repeat with the same name. At **Replace Executable**, press **Esc**
   to go back to the path, then **Esc** to cancel. The first export
   stays in place.

**Try another route.** Clear the arguments with **Ctrl+P, R, A**,
**Ctrl+U**, **Enter**. Predict the first line before running. With no
arguments it reads `Route: []`. Press **Ctrl+D** on the empty input
line. The scanner reaches the end of input and the program finishes
without printing a ticket.

<!-- /chapter -->

<!-- chapter: debugging -->

## Chapter 7 · Working with the debugger

The [console starter](../README.md#first-program) prints `Hello, Turbo Go! 42`.
What value does `answer` have when the debugger highlights the addition?
Stop there, make a prediction and watch one statement change the value.

### Debugging with Delve

Turbo Go includes Delve. On macOS you also need Apple's `debugserver` from
Xcode or Command Line Tools. If macOS asks for developer tools access,
allow the terminal you use for debugging.

### 7.1 Set a breakpoint

1. Choose **File → New Project** (**Ctrl+P, F, N**). Enter a new directory
   named `hello` in a folder where you can create files. If you already
   have the starter open, use its `main.go`. If you just printed a ticket,
   use **Ctrl+P, F, W** to reopen the [Chapter 1 project](#12-create-and-run-a-console-project). Check
   the [selected command](#choosing-what-to-build) in the footer.
2. Go to `answer += 2` on line 7 (**Ctrl+J**, **7**, **Enter**).
   Press **Ctrl+K**, release both keys, then press **T**.
   The **●** beside the line marks a breakpoint.
3. Press **Ctrl+R**. The program prints 42 and finishes. Press **Esc**.
   The dot is still there. Running from the editor preserves breakpoints
   and ignores them for that run.
4. Choose **Run → Debug** (**Ctrl+P, R, D**). You can also click **Debug**
   in the footer when a breakpoint is set. Look for **▶●** on line 7.
   The arrow marks the next statement to execute. The Locals panel below
   the source shows `answer = 40`. The addition is still waiting.

> **Stopped somewhere else?** Debug uses breakpoints in the selected
> [command](#choosing-what-to-build) and its imported packages. Marks in
> other commands, tests and files excluded by build constraints stay in
> their windows. Without an applicable breakpoint, Delve pauses at the
> first executable line of `main()`.

After the debugger exits, try deleting the blank line before `func main` and pressing **Ctrl+G**.
The dot follows `answer += 2` back to line 7. **Ctrl+Z** and **Ctrl+Y**
move it with the statement. If you toggle the breakpoint yourself, that
choice follows the matched line through Undo and Redo. When formatting
splits a line or leaves several possible matches, check the gutter and
set any cleared breakpoints again before debugging. Breakpoints last
only while the file stays open.

If you set a breakpoint on `package main` instead, Delve reports an
**unverified breakpoint**. There is no statement to execute on that line.
The program does not start. Press **Enter** on the message, clear the
mark with **Ctrl+K, T**, set it on the addition and choose **Run → Debug**
again.

### 7.2 Step over the addition

Press **O** (the letter) for **Step Over**. The arrow moves to
`fmt.Println` and the dot stays on line 7. Check Locals again.

![Turbo Go paused on line 8 with a breakpoint on line 7 and answer = 42 in Locals.](assets/debugger-step.png)

*Figure 7.1. The addition has run. The print statement will run next.*

### 7.3 Inspect local variables

Locals shows up to four variables and the total count. Choose
**Debug → Locals** (**Ctrl+P, D, L**) to browse the values Delve supplied
for the current function call. In this example there is only one.

Use **↑** and **↓**, **Page Up**, **Page Down**, **Home** or **End** to
select a row. You can also click a row or scroll with the mouse wheel.
Use **←** and **→** to read long values. Delve may shorten a value before
sending it. Press **Esc** to return to the same pause.

**Watch a value.** At the breakpoint on line 7, choose **Debug → Add
Watch** (**Ctrl+P, D, W**). If there is an identifier under the cursor,
you can edit it. Press **Ctrl+U** to clear it, type `answer + 1` and press
**Enter**. The result is 41. Press **O** to see it change to 43. The
program still prints 42.

With watches, the panel shows up to two locals and two watches. For the
full list, open **Locals**, then press **Tab** twice and **Enter** or click
**Watches**. Select a row and choose **Edit** or **Remove**. Choose
**Locals** to switch back. Press **Esc** to cancel an edit or close the
list. Expressions survive Stop and rerun. Leaving the workspace clears
them. Values disappear as soon as you step, resume or change frames.

**Check once.** Choose **Debug → Evaluate** (**Ctrl+P, D, E**), enter
`answer == 42` and press **Enter**. Use **←** and **→** for long results.
Press **Esc** to return. The watch list stays the same.

Use names, fields, indexes, pointer dereferences, integers, strings,
arithmetic, comparisons and Boolean operators. Calls, assignments and
channel operations are blocked. Each expression uses at most 256 bytes.
You can keep 12 watches. Delve may shorten a result or report an
unavailable or out-of-scope name. Try the frame where you declared it.
A timeout affects that expression. The next pause refreshes the values.

### 7.4 Continue, step into a call or stop

Press **Ctrl+R** while paused to continue until the next stop or exit.
The User Screen shows `Hello, Turbo Go! 42`. Press **Esc** for the editor.
Use **Ctrl+Q, U** to recall the output and **Esc** to return to source.

Run the experiment again with **Ctrl+P, R, D**, then press **O** to
reach the print statement. This time press **I** for **Step Into**.
The debugger takes you inside `fmt.Println` in `print.go`. **O** on the
call would have run it without stepping into the function.

**Look back at the caller.** While inside `fmt.Println`, open **Debug →
Call Stack** (**Ctrl+P, D, C**). The first row (▶) is where execution
stopped. Move down to `main.main` with the arrows and press **Enter** or
double-click the row. The diamond (◆) marks the call in your program.
Locals now shows `answer` from that call. Press **Esc** to return to the
execution point. Looking at a caller never runs code.

Use **Page Up** and **Page Down** in a long stack. Choose **More frames**
to load another page, up to 256 frames. If a file or a value is missing,
you can still choose another frame. If Delve cannot identify the stopped
goroutine, choose Continue or Stop.

**Return from a function.** Choose **Debug → Step Out** (**Ctrl+P, D, U**)
to run until the stopped function returns. This works even while you
inspect its caller. A breakpoint can stop you sooner. Returning from
`main` can finish the program. If it waits for input, use the User Screen
or press **Ctrl+C** to stop.

A stop in an open file uses that buffer. Other files appear temporarily
as read-only source and leave the window list and recent files unchanged.
Even when source is unavailable you can still step, continue or stop.
Press **Ctrl+C** to end the session and return to the window where you
started debugging. Stop also works inside Locals and its help.

In ordinary Debug, a successful exit leaves the User Screen open. A nonzero
exit opens Messages with the exit status. If Delve ends the session without
reporting a status, Messages shows **program exit status unknown**.
Press **Esc** to return to the same workspace and target.

**Try it yourself.** Change `answer += 2` to `answer += 5`. Check that
the dot is still beside the addition and start Debug again. Which of the
two values changes? You should see 40 at the breakpoint and 45 after **O**.
Continue, return to the editor and restore the 2. Press **Ctrl+K, T** on
the marked line to remove the breakpoint.

Next, [debug a scoreboard](#81-make-a-scoreboard) that takes over the
terminal, or try [stepping through a drawing](#step-through-a-drawing).

<!-- /chapter -->

<!-- chapter: terminal -->

## Chapter 8 · Full-screen programs

A terminal program can draw over the menu bar and the bottom row.
Remember **Ctrl+P** before you start. It brings the IDE controls back.

### 8.1 Make a scoreboard

Choose **File → New Project** (**Ctrl+P, F, N**) and give it a fresh
directory named `scoreboard`. In its `main.go`, press **Ctrl+A** and
paste the following program. Press **Ctrl+S**.

```go
package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	fmt.Print("\x1b[2J\x1b[H")
	fmt.Println("Scoreboard ready")
	fmt.Println("Press Enter to score")
	in := bufio.NewScanner(os.Stdin)
	score := 40
	if in.Scan() {
		score += 2
		fmt.Println("Score:", score)
	}
}
```

The first print clears the terminal and moves the cursor to the top
left. The scanner waits for a line, so you have time to switch views.
Go to `score += 2` on line 16 with **Ctrl+J**, **1**, **6**, **Enter**.
Press **Ctrl+K, T** and check for the breakpoint dot.

### 8.2 Visit the editor during play

1. Choose **Run → Run in Terminal** (**Ctrl+P, R, T**). Wait for
   **Scoreboard ready** in the top row. You should see the prompt
   **Press Enter to score** below it.
2. Press **Ctrl+P**, then **U**. You can inspect `main.go` read-only.
   The program is still waiting. Press **Ctrl+Q, U** to go back to it.
3. Press **Enter**. Run ignores the breakpoint. The IDE returns to source
   when the program finishes. Press **Ctrl+Q, U** again. This time
   you're looking at a recording of the last screen. Find `Score: 42`
   and press **Esc** to leave it.

If you see the ordinary User Screen with a line for input, you started
[ordinary Run](#entering-program-input). Stop it with **Ctrl+C** and
use **Ctrl+P, R, T** from source.

### 8.3 Exercise — freeze the score

Keep the dot beside the addition. Choose **Run → Debug in Terminal**
(**Ctrl+P, R, B**). Wait for the scoreboard, then press **Enter**.
Delve returns you to the addition. [Locals](#73-inspect-local-variables)
shows `score = 40`. You can use the same Call Stack, Step Out, Add Watch
and Evaluate commands as in ordinary Debug.

Press **Ctrl+Q, U** to inspect the frozen display. Has the program
printed the new score yet? The arrow in source marks the next statement,
so the display still shows the prompt. Press **Esc** to go back to the
same pause. Press **O** once. The value is now 42, but the print call
is still waiting. Press **Ctrl+R** to continue, then **Ctrl+Q, U** after
the program finishes to check the score. Press **Esc** for source.

If the debugger stops before the scoreboard appears, check the execution
line and the [breakpoint](#71-set-a-breakpoint). Stop with **Ctrl+C**
from paused source and set the dot on the addition before retrying.

**Practise stopping.** Run in Terminal again. At the prompt, press
**Ctrl+P** and then **Ctrl+C**. Check for **Stopped** in the editor.
During play, **Ctrl+C** alone goes to the program. Its response depends
on how it handles terminal input.

### Full-screen Run and Debug

For games, editors and other programs that control the terminal, remember
**Ctrl+P** before you start. The program gets every row. Press **Ctrl+P**
to bring the IDE menu and hints back over it.

1. Choose **Run → Run in Terminal** (**Ctrl+P, R, T**) or **Run → Debug in
   Terminal** (**Ctrl+P, R, B**). Both also appear in the Command Palette.
   They use the same target, arguments, dependency saves and fresh build as
   ordinary Run and Debug. Run in Terminal ignores breakpoints. Debug in
   Terminal uses Delve and the same breakpoints or initial stop as Debug.
2. During play, **Esc**, **Ctrl+C**, **Ctrl+Q**, **Ctrl+K** and **?** go
   straight to the program. Use **Ctrl+P, R, P** for a literal Ctrl+P.
   **Ctrl+P** again closes an open menu. **Esc** backs out one layer.
   Paste is limited to 128 KiB including framing and pending input.
   A full queue or ambiguous pasted key returns to source with a notice.
3. Press **Ctrl+P, U** to inspect read-only source while the program keeps
   running. **Ctrl+Q, U** returns to the latest frame. To stop from play
   use **Ctrl+P, Ctrl+C** or **Ctrl+P, R, S**. From source use **Ctrl+C**.
4. At a breakpoint, inspect the execution line and Locals. **Ctrl+Q, U**
   shows a frozen frame. **Esc** returns to the same stop and **Ctrl+C**
   ends the session. From paused source, **I** steps in, **O** steps over
   and **Ctrl+R** continues. If a step waits for input, type in the program.
   A new stop brings source back automatically.

The embedded terminal needs no separate emulator. Ordinary **Ctrl+R** from
source and **Run → Debug** still provide line input. Turbo Go never switches
to full-screen mode automatically.

### Recalling the last screen

After a terminal session, Turbo Go returns to source on success or Stop.
A failure opens Messages. Press **Esc** there to return to source.
Press **Ctrl+Q, U** to recall the final grid.
Use arrows or PgUp and PgDn for up to 256 earlier rows of normal output.
If the program restored the normal screen, **Tab** switches between that
screen and its last alternate grid. A blank normal screen gives the
alternate grid priority. If the program ended on the alternate screen,
only that grid is available. **Esc** returns to source.

Recall contains display cells only. It cannot send input or restart the
program. The next Run or Debug, a workspace change or quitting releases
the saved grid. Ordinary line history and debugger messages stay separate.

<!-- /chapter -->

<!-- chapter: graphics -->

## Chapter 9 · Turbo Graphics

Start with a circle, then change its color and run the drawing again.
To see how a moving picture works, open a copy of a [gallery example](#graphics-examples)
and [step through a frame](#step-through-a-drawing).

### Turbo Graphics

Press **Ctrl+P, F, G** for **File → New Graphics Project**. Enter a new
directory in an existing folder. The IDE copies a complete Go module and
opens `main.go`. Your other edits stay open. **Esc** cancels copying.
An existing directory, an open file at the destination or a copy error
keeps the previous target and lets you correct the path. If the graphics
template is missing or damaged, run `brew reinstall cliffom/tap/turbo-go`
or unpack the full distribution again.
**Ctrl+P, F, N** still creates a console project.

Press **Ctrl+R** to open a 640×480 drawing with a yellow circle.
Resize the graphics window or cover it and return. Close it with **Esc**
or the window's close button, then press **Esc** on the User Screen.
Change `graphics.Yellow` in `screen.Circle` to `graphics.LightCyan` and
run again. With the terminal focused, **Ctrl+C** stops the running program.

Type `screen.` on a new line before `Show` to explore the drawing methods.
**Ctrl+K, M** reopens completion. Undo your experiment before running.
Place the cursor on `Circle` and use **Ctrl+Q, H** to read its documentation
or **Ctrl+Q, G** to open the definition. **Ctrl+Q, P** returns to the caller.
The [usual build and save rules](#choosing-what-to-build) apply to the
graphics package too. [Build As](#saving-an-executable) produces a
standalone Mac executable. To move the source, copy the entire project,
including `go.mod`, `go.sum` and `vendor/`. With a compatible Go SDK you
can run `GOWORK=off go build .` there offline. New projects import
`github.com/cliffom/turbo-graphics`. Go reads Turbo Graphics v0.22.0 from
`vendor/` even when disconnected. Older projects with a local `graphics/`
folder still work. Keep that folder and their original imports together.

If the window fails to open, read **Messages**, press **Esc** to return to
source, then press **Ctrl+Q, U** to read the error on the User Screen.
Check that you're running on a Mac with an active desktop, then start a
fresh run. A normal close shows **Program finished**. **Ctrl+C** in the
terminal returns to the editor with **Stopped**.

To draw your own picture, replace the starter's `screen.Circle` line with these calls.

```go
screen.Clear(graphics.Blue)
screen.Circle(320, 240, 100, graphics.Yellow)
screen.FloodFill(320, 240, graphics.RGB(40, 120, 160))
screen.Text(270, 234, "Hello, Turbo Go!", graphics.White)
```

`graphics.New(640, 480)` returns a black canvas and an error to check.
Each dimension must be between 1 and `graphics.MaxDimension` (4096).
On this canvas, (0, 0) is the top left and (639, 479) is the bottom right.
Drawing clips at the edges. Rectangle corners and line endpoints are inclusive.
Negative radii have no effect. Text uses 7×13 cells for printable ASCII
with a replacement glyph for other characters.

Draw the whole picture before calling `screen.Show()` from `main`. It returns
nil on close and reports startup failures as errors. Each process gets one
display attempt, even if it fails. In a new project, run
`go doc -all github.com/cliffom/turbo-graphics` for the palette,
drawing methods and coordinate limits.

### 9.1 Exercise — compare two drawings

1. Leave your cyan circle open in the editor. Choose **Ctrl+P, F, M, G**,
   select **Hello Graphics** and press **Enter**. Give the example its own
   new directory. Run it with **Ctrl+R**. Look for ten rings.
2. Press **Esc** in the drawing, then **Esc** on the User Screen to return
   to source. Change `Yellow` to `LightCyan` in the example and run again.
   Which rings changed?
3. Close the drawing with **Esc** and press **Esc** on the User Screen.
   Back in source, press **Ctrl+.** or **Ctrl+P, W, W** to open the [Window Selector](#working-with-several-files).
   Return to the first file and find its single circle call. Check the
   [build target](#choosing-what-to-build) before running again. Switching
   windows alone leaves the example selected.

### Use Turbo Graphics without the IDE

This project uses the same Turbo Graphics version as the IDE starter.

With Go 1.27.5 or later on an Apple Silicon Mac, start in an empty
directory. The initial download needs a network connection.

```sh
go mod init drawing
go get github.com/cliffom/turbo-graphics@v0.22.0
```

Save this as `main.go`.

```go
package main

import (
    "log"

    graphics "github.com/cliffom/turbo-graphics"
)

func main() {
    screen, err := graphics.New(640, 480)
    if err != nil {
        log.Fatal(err)
    }
    screen.Circle(320, 240, 100, graphics.Yellow)
    if err := screen.Show(); err != nil {
        log.Fatal(err)
    }
}
```

Run `go mod tidy` and `go run .`. Press **Esc** in the drawing to close it.
For an offline copy, run `go mod vendor` before moving the project.

### Upgrade an existing drawing

Installing a new IDE leaves existing drawings alone. Keep the original
imports and `vendor/` directory to continue working offline.

To upgrade, work in a copy of the project. Save any edits under
`vendor/` separately because Go replaces that directory. If your Go files
still import `github.com/cliffom/turbo-go/graphics`, change that path to
`github.com/cliffom/turbo-graphics`. Keep any existing alias and calls
such as `graphics.New`.

If you construct `graphics.WindowOptions` or `graphicstest.Sample` by
position, switch to named fields before upgrading. See
[Pixel art windows](#pixel-art-windows). Both types gained fields in v0.18.0.
Since v0.20.0, `LinePattern` uses `uint16`. If you store patterns in one byte
or require `~uint8`, review the [migration steps](https://github.com/cliffom/turbo-graphics/blob/v0.22.0/docs/UPGRADING.md#upgrading-linepattern).

From the project directory, run these commands while online.

```sh
go get github.com/cliffom/turbo-graphics@v0.22.0
go mod tidy
go mod vendor
go build ./...
```

For projects with a local `graphics/` folder, you can also create a new
graphics project and copy your drawing code into it, keeping the new import.

### Pixel sprites

Choose **Pixel Sprites** in the [graphics examples](#graphics-examples)
to see one creature in two colors over a checkerboard. The program builds
one sprite per palette with `graphics.MustNewSprite` and draws each at
1×, 2×, 4× and 8×.

For artwork built into your program, declare a sprite once above
`func main()` in the [standalone program](#use-turbo-graphics-without-the-ide).
Go builds it at startup.

```go
var creature = graphics.MustNewSprite([]string{
    "  GGG  ",
    " GGGGG ",
    " GWGWG ",
    " GGGGG ",
    " G   G ",
}, map[rune]graphics.Color{
    'G': graphics.LightGreen,
    'W': graphics.White,
})
```

Replace the circle inside `main` with these two calls.

```go
screen.DrawSprite(100, 80, creature, 1)
screen.DrawSprite(140, 80, creature, 4)
```

Each rune counts as one cell, even a symbol like `█`. An ordinary space
leaves the background alone. Every other rune needs a palette color,
which can include black. The sprite keeps its own copy of the colors.
`creature.Width()` and `creature.Height()` give the original 7×5 size,
including transparent margins.

The first two arguments place the top-left corner. At scale 4 each cell
covers a 4×4 square. Drawing clips at the canvas edges. A nonpositive
scale, nil sprite or zero-value sprite draws nothing.

Change a `G` to a `W` or change a palette color and run again. Then add a space to
the beginning of every row. How far does each creature move at its scale?

#### Handling artwork errors

`MustNewSprite` panics if the artwork or palette is invalid. Use it when
a mistake in the artwork is a bug in your program. For rows loaded from
a file or supplied by a player, use `NewSprite` (available since v0.2.0)
so you can report the error and let the player try again.

```go
func drawCreature(screen *graphics.Canvas, rows []string, palette map[rune]graphics.Color) {
    sprite, err := graphics.NewSprite(rows, palette)
    if err != nil {
        log.Print(err)
        return
    }
    screen.DrawSprite(100, 80, sprite, 4)
}
```

Both constructors require equal row lengths and dimensions from 1 through
`graphics.MaxDimension`. Missing colors and a palette entry for space are
also errors. Row and column numbers start at one.

### Flip a pose and select a frame

New graphics projects include sprite flipping, frame selection and
[window options](#pixel-art-windows).

Build one right-facing pose before animation starts. The space at the
left counts toward its width.

```go
pose := graphics.MustNewSprite([]string{
    " YY ",
    " YYY",
    " Y  ",
}, map[rune]graphics.Color{'Y': graphics.Yellow})
facing := graphics.FlipNone
```

In the frame callback, keep the last direction when neither arrow is held.

```go
if in.KeyDown(graphics.KeyLeft) {
    facing = graphics.FlipHorizontal
} else if in.KeyDown(graphics.KeyRight) {
    facing = graphics.FlipNone
}
screen.Clear(graphics.Blue)
screen.DrawSpriteFlipped(80, 60, pose, 3, facing)
return true
```

The pose turns within the same 12×9 box. Its transparent margins turn
with it. Use `graphics.FlipVertical` to turn it upside down or
`graphics.FlipHorizontal | graphics.FlipVertical` to do both.

For a sheet of three 16×16 walking poses in a row, import `"image"`
and select the middle pose. Use either a sprite made from text or a
snapshot from `art.Sprite()`.

```go
frame := image.Rect(16, 0, 32, 16)
screen.DrawSpriteRegion(80, 60, sheet, frame, 3, facing)
```

The source starts at (16, 0) and ends just before (32, 16). Only columns
16 through 31 turn and scale. Neither method changes or copies the sprite.
Transparent pixels preserve the background and drawing clips at the canvas
edges. An empty rectangle, any part outside the sheet, a nil or empty
sprite, or a scale of zero or less draws nothing.

### Drawing sprites

Choose **Drawing Sprites** in the [graphics examples](#graphics-examples).
The checkerboard shows through the hollow tiles in the top row.
The bottom row uses a second snapshot with the centers filled.

Use a small canvas for the artwork. Here the first snapshot keeps its
hollow center even though both rows are drawn after the fill.

```go
art, err := graphics.New(16, 16)
if err != nil {
    log.Fatal(err)
}
art.ClearTransparent()
art.Rectangle(1, 1, 14, 14, graphics.Black)
outline := art.Sprite()

art.FillRectangle(2, 2, 13, 13, graphics.Yellow)
tile := art.Sprite()

screen.Clear(graphics.LightBlue)
for column, scale := range []int{1, 2, 4, 8} {
    screen.DrawSprite(16+column*160, 16, outline, scale)
    screen.DrawSprite(16+column*160, 176, tile, scale)
}
```

Change the outline color before the first `Sprite()` and run again.
Which copies change if you edit only the fill color instead?

- `New` and `Clear(graphics.Black)` give you opaque black. Use
  `ClearTransparent()` to start with empty space or reuse the canvas for
  another pose. Every ink color draws opaque pixels. You can draw a sprite
  into the artwork too. Its gaps leave the pixels underneath untouched.
- `GetPixel` returns black for transparent pixels, opaque black and
  coordinates outside the canvas. Transparent pixels look black in the
  window. `FloodFill` distinguishes transparent areas from black ones.
- `Sprite()` copies the whole canvas, including margins and holes. Each
  copy keeps four bytes per pixel, even for gaps. A 16×16 tile needs
  1 KiB of pixels. Save the result and call `DrawSprite` each frame.
  Take another snapshot when you need a different picture.

### Drawing Layers

Choose **Drawing Layers** in the [graphics examples](#graphics-examples).

Watch the bee cross the garden. The yellow flower on the left is a
snapshot. The other three flowers come from one small canvas, drawn at
three sizes. Every 90 frames the program changes the petals on that
canvas. The bee moves every frame.

Try the same idea with two circles on a screen you created with `New`.

```go
art, err := graphics.New(32, 32)
if err != nil {
    log.Fatal(err)
}
art.ClearTransparent()
art.FillCircle(16, 16, 12, graphics.Yellow)
original := art.Sprite()

art.FillCircle(16, 16, 6, graphics.Red)
screen.DrawSprite(20, 20, original, 2)
screen.DrawCanvas(120, 20, art, 2)
```

Change the drawing after `original := art.Sprite()`. Which picture changes
when you run the program?

- Use `Sprite()` to keep an earlier picture. Use `DrawCanvas` when you only
  need the latest picture. Keep the small canvas and redraw it when the
  scene changes. Drawing it reads its pixels immediately without making a
  snapshot. Later edits leave pictures already on the screen alone.
- Both calls put the top left at `(x, y)`, including transparent margins.
  Each opaque pixel becomes a square with sides of length `scale`. Black
  draws black. Gaps preserve the background, even if it is transparent.
  The screen clips the edges. A nil source or nonpositive scale draws nothing.
- Drawing a canvas onto itself does nothing. A copy like `alias := *art`
  still shares its pixels. To copy a picture within the same canvas, use
  `art.DrawSprite(x, y, art.Sprite(), 1)`. Draw from one goroutine.

### Animate a drawing

In a new graphics project, keep the call to `graphics.New(640, 480)` and
its error check. Replace the circle and the call to `Show` with this code.
Hold an arrow to move the ball. Press Space to change its color.

```go
x, y := 320, 240
ink := graphics.Yellow
err = screen.Animate(func(in graphics.Input) bool {
    if in.KeyDown(graphics.KeyLeft)  { x = max(16, x-3) }
    if in.KeyDown(graphics.KeyRight) { x = min(623, x+3) }
    if in.KeyDown(graphics.KeyUp)    { y = max(16, y-3) }
    if in.KeyDown(graphics.KeyDown)  { y = min(463, y+3) }
    if in.KeyPressed(graphics.KeySpace) {
        if ink == graphics.Yellow {
            ink = graphics.LightCyan
        } else {
            ink = graphics.Yellow
        }
    }
    screen.Clear(graphics.Black)
    screen.FillCircle(x, y, 16, ink)
    return true
})
if err != nil {
    log.Fatal(err)
}
```

Each focused display frame calls your function once. The rate depends on
the display and the time you spend drawing. Keep the function short and
draw only there. Returning `true` shows the complete frame. If nothing
changed, you can return `true` without drawing. The previous picture stays
visible and you keep receiving input. Remove `Clear` to leave a trail.
Return `false` to close without showing another frame.
For example, replace `return true` with `return !in.KeyPressed(graphics.KeyEnter)`.
Run again to start over. Call one display method per program.

`KeyDown` includes the first frame of a press. `KeyPressed` and `KeyReleased`
are true for one frame each. Keys include the arrows, A–Z, 0–9, Space,
Enter, left and right Shift, Tab and Backspace. Several changes in one
frame are combined. Releasing and immediately pressing again can set both
`KeyReleased` and `KeyPressed` in the same frame.

For a paintbrush, replace the callback body with these lines.

```go
mx, my, inside := in.MousePosition()
if inside && in.MouseDown(graphics.MouseLeft) {
    screen.FillCircle(mx, my, 3, graphics.LightCyan)
}
return true
```

Remove the now unused `x, y` and `ink` declarations too. The mouse uses
canvas pixels even on Retina displays. The four corner pixels count as
inside. Outside the drawing, including any margins, `MousePosition` returns
`0, 0, false`. A drag can continue outside until release. A press starting
outside is ignored. Use `MousePressed` and `MouseReleased` for transitions
with `MouseLeft`, `MouseMiddle` or `MouseRight`.

Switching to the terminal pauses animation. Returning resumes without
catching up. Held controls report a release on return. Release and press
again to use them. By default **Esc** closes the focused graphics window.
For a quit prompt, set `HandleClose: true` in the window options and check
`in.CloseRequested()` in the animation update. See **Confirm Quit** in
[Graphics Examples](#graphics-examples). Terminal
input stays with Turbo Go, where **Ctrl+C** stops the program.

Projects created with an earlier template keep their original library.
You can [upgrade an existing drawing](#upgrade-an-existing-drawing) or start a new one.

### Pixel art windows

Draw directly on a 384×216 canvas
and let the window enlarge it. For example, Emberfall can present its
playfield without a second canvas or a `DrawCanvas` call each frame.

```go
options := graphics.WindowOptions{
    Title:        "Emberfall — Mosswood Pass",
    InitialScale: 3,
    IntegerScale: true,
}
if err := screen.ShowWithOptions(options); err != nil {
    log.Fatal(err)
}
```

For animation, call `screen.AnimateWithOptions(next, options)` instead,
where `next` is your usual frame callback. An empty title keeps
**Turbo Graphics**. The options apply only to this window. Leave
`IntegerScale` off for the usual smooth fit as the window changes size.

*`InitialScale` selects the opening size.* Here 3 requests a 1152×648
window in points, including on Retina displays. Zero and 1 both request
384×216. A negative value returns an error. Large requests shrink to fit
within 80% of the display. With `IntegerScale` on, a 1280×800 display
allows 2× (768×432). With it off, the window can use 1024×576.

*`IntegerScale` controls how the canvas fits the window.* You can use
either option alone. Resize to 1280×720 with integer fitting on. The
largest whole scale is 3×, leaving black margins of 64 points on each
side and 36 above and below. Enlarge the window further and the picture
can grow past 3×. Below 1× both settings shrink the picture proportionally
to keep it all visible. Drawing, snapshots and mouse positions stay in
384×216 canvas pixels. The pointer counts as outside in the margins.

### Fixed-rate animation

Use `Animate` or `AnimateWithOptions` for one callback per focused
display frame. Use `AnimateFixed` when a game should advance at the same
speed on different displays.

Replace the body of `main` in the [standalone program](#use-turbo-graphics-without-the-ide)
with this code. The ball moves 60 canvas pixels per second. Tap Space to
reverse direction.

```go
screen, err := graphics.New(320, 180)
if err != nil {
    log.Fatal(err)
}
x, dx := 160, 1
update := func(in graphics.Input) bool {
    if in.KeyPressed(graphics.KeySpace) {
        dx = -dx
    }
    if x+dx < 8 || x+dx > 311 {
        dx = -dx
    }
    x += dx
    return true
}
draw := func() {
    screen.Clear(graphics.Blue)
    screen.FillCircle(x, 90, 8, graphics.Yellow)
}
draw()
options := graphics.WindowOptions{InitialScale: 3, IntegerScale: true}
if err := screen.AnimateFixed(60, update, draw, options); err != nil {
    log.Fatal(err)
}
```

- **Update** game state, input and sounds once per tick. Both callbacks
  are required. Choose 1 through 240 ticks per second. Other rates return
  an error. Return `false` from `update` to skip the rest of the batch and
  close immediately. By default **Esc** and the close button also work between ticks.
- **Draw** the initial picture before starting. The first focused frame
  starts the clock. At 60 ticks per second a steady 30 Hz display runs
  two updates per frame and draws once. At 120 Hz, every other frame
  needs no update or draw. Fractional time carries forward. If the scene
  looks the same, leave the canvas untouched in `draw` to reuse its pixels
  without another upload.
- **Read input** on each tick. The first tick of a batch gets presses and
  releases observed since the last tick. A short tap can set both while
  `Down` is false. Use `pad.Pressed(graphics.ButtonSouth)` to jump once
  and `pad.Down(graphics.ButtonSouth)` to keep rising. For both quick
  taps and continuous fire, use `Pressed` **or** `Down`. Later ticks in
  that batch keep the latest held controls, mouse position and axes.
  Repeated transitions coalesce. A tap entirely between display samples
  can go unseen.
- **Handle interruptions** in the game. A slow frame catches up at most
  250 ms of simulation (15 ticks at 60 Hz). After a longer gap or a
  return to focus, the clock discards the backlog and pending actions.
  One immediate update reports `in.Interrupted()`. Previously held
  controls report a release. Release buttons and recenter sticks before
  using them again. The requested rate cannot guarantee evenly spaced
  callbacks or make up lost time after an interruption.
- **Check for disconnects** with `in.Gamepad().Disconnected()`. It reports
  an observed loss once, even if `Connected()` is already true again.
  For example, pause only if a battle is active and either signal is true.
  Leave a paused game paused and let a demo continue.

### Use a gamepad

Turbo Graphics supports one standard gamepad in both animation modes.
Try these changes in [Animate a drawing](#animate-a-drawing).
Replace the two horizontal movement checks with

```go
pad := in.Gamepad()
axis, _ := pad.LeftStick()
if in.KeyDown(graphics.KeyLeft) || pad.Down(graphics.ButtonDPadLeft) || axis < -0.35 {
    x = max(16, x-3)
}
if in.KeyDown(graphics.KeyRight) || pad.Down(graphics.ButtonDPadRight) || axis > 0.35 {
    x = min(623, x+3)
}
```

Change the color test to
`if in.KeyPressed(graphics.KeySpace) || pad.Pressed(graphics.ButtonSouth) {`.
Hold a direction to move continuously. Tap the bottom face button to change
color once. The keyboard and mouse still work in the same frame.

- `Down` reports the latest held state. `Pressed` and `Released` each last one
  callback. For a variable-height jump, start on `Pressed` and use `Down`
  to keep rising. [Fixed-rate animation](#fixed-rate-animation) saves a
  press for the first tick that can use it.
- Face buttons use positions (`ButtonSouth`, `ButtonEast`, `ButtonWest`,
  `ButtonNorth`). The D-pad, shoulders, stick clicks, triggers, Back, Start
  and Guide depend on the controller and OS. On macOS, Turbo Graphics asks
  for immediate Back/Select (`ButtonBack`) input on connected controllers.
  This can disable system shortcuts tied to that button during play.
  Start and other buttons keep their normal system gestures.
- `LeftStick()` and `RightStick()` return X and Y from −1 to 1. Right and
  down are positive. Center is (0, 0). The example ignores horizontal drift
  within ±0.35. Choose your own dead zone. `Triggers()` returns left and
  right pressure from 0 (released) to 1 (fully pressed). Digital triggers
  can give just 0 and 1.

`pad.Connected()` reports whether a standard controller is selected.
The first mapped controller found at launch or during play keeps control
until it disconnects or loses its mapping. On loss, held buttons report
one release and axes and triggers return to zero. There is at least one
disconnected display sample before another controller takes over. With
no controller, all readings stay neutral after the release.

On connection or return to the window, the first sample has neutral gamepad
input and reports any releases from losing focus. Release held buttons
and recenter each deflected stick before using it again. To allow for
drift, a stick within 0.15 of center counts as centered and a released
trigger at or below 0.05 counts as at rest. These thresholds apply only
when resuming input.

### Graphics examples

Choose **File → Examples → Graphics** with **Ctrl+P, F, M, G**. Use ↑/↓
and **Ctrl+P, ?** to see what to try. **Esc** closes help. Press **Enter**
or double-click an example and give it a new directory. **Ctrl+P, ?** here
shows the same experiment. **Esc** closes help and keeps the path you typed.
Press **Esc** in the directory dialog or during copying to return to the
list with your choice highlighted.
Press **Esc** again to return to your work. A successful copy opens
`main.go` and selects the new project. Press **Ctrl+R** when ready.
Each window uses the example name as its title. Press **Esc** to close
the focused drawing. In **Confirm Quit**, follow with **Y** to exit.

| Example | What to try |
| --- | --- |
| Hello Graphics | Draw ten rings. Swap `Yellow` for `LightCyan`. |
| Color Palette | Compare the 16 VGA colors. Change `gap` between swatches. |
| Random Lines | Run twice to see a new pattern. Double `count`. |
| Mandelbrot | Increase `limit` to see more detail along the fractal boundary. |
| Bouncing Ball | Increase `dx` to move faster between the side walls. |
| Starfield | Increase `speed` to fly faster through the stars. |
| Paint | Drag with the left button or hold arrows. Space changes color and C clears. Increase `radius` in `newBrush` for a larger dot. The brush skips drawing when idle. |
| Brick Breaker | Move with ←/→. Space serves or restarts after a miss or win. Increase `paddleWidth` to make catches easier. The [fixed-rate simulation](#fixed-rate-animation) runs at 60 ticks per second. |
| Pixel Sprites | Change a palette color. Add a space to the beginning of every row and compare the shift at 1×, 2×, 4× and 8×. |
| Drawing Sprites | Change the outline color before the first snapshot. Then change the fill color and compare the two rows. |
| [Drawing Layers](#drawing-layers) | Change `LightRed` to `LightBlue` after the snapshot. Which flowers change when you run the program? |
| Draw a House | Move the middle point of `roof` from `{320, 110}` to `{280, 90}`. The fill and outline share the same points. Try `radius := 0` and `radius := 40` for the window corners. |
| Pie Chart | Change `angle := 90` to `angle := 60`. The red slice grows as the yellow one shrinks. Compare the white arcs on the circle and the oval. |
| Text Scoreboard | Change `"SCORES"` to `"TOP SCORES"` and `"9"` to `"1000"`. See how `graphics.TextSize` keeps the heading centered and the scores aligned on the right. |
| Road Map | Change the road width from 9 to 5. Replace `LineDashed` with `LineDotted` on the center line and compare it with the trail. |
| Patchwork Quilt | Set the first row of the diamond to `0b00111100`. Look for the change in each repeat. Swap `FillHorizontal` for `FillVertical` to turn the stripes. |
| Skyline | Change the first height from 48 to 72. Restore 48 and set `gap` to 16. The walls pen draws with `LineBy` and skips each gap with `MoveBy`. The lights pen draws the windows independently. |
| Split-Screen Dashboard | Change `leftPeak` from 24 to 48 to lower the yellow peak. Restore 24 and change `rightTop` from 44 to 56 to move the cyan graph down 12 pixels. |
| Confirm Quit | Press **Esc** or click the close button. Press **N** to resume the ball or **Y** to quit. Set `HandleClose` to `false` and try again. |
| Coloring Book | Click a blue half. Press **R** to reset, **B** to switch to Boundary and click again. Which fill crosses the red line? Try **P** for a pattern, then set `openBorder` to `true` and repeat. |
| Technical Drawing | Change `Width` from 2 to 4 and watch the white rims grow inward. Restore 2, then change the `CustomLinePattern` mask to `0b11000000` to shorten the dashes. |
| Arcade Title Screen | Set `titleFace` to `graphics.BitmapFace{}`. Does the title stay centered? Restore `graphics.Arcade5x7()` and change the score from `"9"` to `"1000"`. Check its right edge against the guide. |
| [Tile Editor](#tile-editor) | Click a tile, press **C** to capture it and **E** to turn the source blue. Click the board to see which colors the stamp kept. |

In **Split-Screen Dashboard**, each call to `screen.View` gives the same
`plot` function a different panel. Each panel starts at its own (0, 0)
and clips the line at its edges. Drawing changes the screen immediately.
Keep each rectangle nonempty and inside its parent.

`DrawCanvas` skips copies between views of the same canvas, even when
they don't overlap. To copy a panel, take a snapshot with `src.Sprite()`
and draw it with `dst.DrawSprite(x, y, snapshot, 1)`.

### Tile Editor

Open **File → Examples → Graphics** with **Ctrl+P, F, M, G**. Press
**End**, then **Enter**. Choose a new directory and run with **Ctrl+R**.

1. Click the flower on the left and press **C**. The middle panel shows
   the stamp captured by `e.selection().Sprite()`.
2. Press **E** to turn the selected tile blue. Click two cells on the right.
   Both flowers keep their original colors. Right-click the blue tile to
   paint a gold pixel. Press **C** again and stamp a third cell.
3. Press **S** to save the board in memory, **R** to reset the editor and
   **L** to load the board. Only the board returns. The in-memory save
   disappears when you quit with **Q** or **Esc**.

To keep a PNG, return to the IDE and set [Run → Arguments](#passing-program-arguments)
to `-png garden.png` before running again. **S** creates a new file and
refuses to overwrite it. In a later run with the same arguments, press
**L** to load it. Use a fresh filename to save a different board.
Clear the arguments to return to in-memory saves.

Follow `load` in `main.go` to see how `graphics.NewFromImage` copies a
decoded image into an independent canvas. The tile editor expects a
96×64 PNG no larger than 1 MiB. Pixels must be fully opaque or fully
transparent. A failed load leaves the current board intact.

### Step through a drawing

Ordinary drawing works offline with the package alone. For breakpoints,
install Xcode or Command Line Tools for Apple's debugserver and allow
developer tools access for your terminal if prompted.

1. In **Hello Graphics**, put the cursor on the `screen.Circle` call. Press
   **Ctrl+K, T** then **Ctrl+P, R, D**. The program pauses before it opens a
   window. **Locals** shows `radius = 20`. Press **O** to step over the
   call and return to the loop header. Press **Ctrl+R** to stop at the
   next circle with `radius = 40`. Continue with **Ctrl+R** at each stop
   until the ten rings appear.
2. In **Bouncing Ball**, mark `x, dx = step(x, dx, width)` and choose **Run → Debug**.
   Give the drawing focus to start the animation. While Delve is paused,
   the window can stop repainting or appear blank. Switch back to the
   terminal using the macOS app switcher. Open **Ctrl+P, D, L** for the
   full Locals list. Find `x = 320`, press **Esc**, step with **O**, then
   reopen Locals to see `x = 323`.
3. Press **Esc**, then **Ctrl+R** to continue. Focus the drawing to
   advance to the next frame. In the terminal **Ctrl+C** stops even at
   a breakpoint. Locals closes and the editor keeps your breakpoint.
   Press **Ctrl+R** to watch the ball move freely with the breakpoint still set.

<!-- /chapter -->

<!-- chapter: troubleshooting -->

## Chapter 10 · Troubleshooting

### Start with the symptom

Read the last line of the screen before pressing **Esc**. If you have
unsaved changes, keep the window open until you have a safe copy.

### Turbo Go will not start

- **Command not found.** For an archive, change to the folder containing
  the extracted directory and try `./turbo-go/tgo --version`. For Homebrew,
  try `tgo --version`. Follow the [installation steps](#11-install-turbo-go)
  for your copy and compare the result with [About](#checking-your-version).
- **Checksum failure or missing tools.** Download the archive and checksums
  from the same release. Verify before extracting into a fresh folder.
  Keep the whole distribution together. Test with a [new console project](#12-create-and-run-a-console-project)
  before trying an external module.
- **A drawing will not open.** Check [Messages and the User Screen](#turbo-graphics).
  Retry from an active Mac desktop. If creating a project fails, use a new
  directory under a writable folder. Reinstall if the template is damaged.

### Save stops or the file changed on disk

- **Permission denied.** Choose **File → Save a Copy** (**Ctrl+P, F, C**).
  Use an unused name in a writable folder. Verify the copy before closing
  the original. The original window still points at the [protected file](#protected-files-and-conflicts).
- **Another editor saved first.** Keep your text or save a copy from
  the [disk change warning](#protected-files-and-conflicts). If the
  file is missing, save a copy before closing. Cancel a failed save. Follow the
  [two-version exercise](#32-exercise--keep-both-versions-after-a-conflict)
  to preserve your edits before reloading the disk version. For a
  [mixed line ending warning](#line-endings), choose Copy if you need to
  compare the files before converting.
- **Build or Run stopped during a save.** Check which document failed.
  Resolve that save and retry the [original command](#choosing-what-to-build).
  Saving a separate copy leaves the original edits pending.

### Completion or navigation stops working

- **No suggestions.** In Go source, try **Ctrl+K, M** after `fmt.` in the
  starter. Check [completion settings](#completion-and-imports). After
  changing a module file, allow a few seconds for gopls to refresh.
  If the server stays offline, [restart gopls](#restarting-gopls) with
  **Ctrl+P, O, G** and try completion again. You can keep editing.
- **Reference Results is stale.** Return to the name in source and run
  [Find References](#symbols-and-references) with **Ctrl+P, B, R**.
  Choose a fresh result and press **Enter**.

### Build and setup errors

In Messages, use **↑↓** to highlight the original Go error. Press **E**
or click **Explain** to read the full row, even at 40×14. Press **Esc**
to return to the list and **Esc** again for source.

- **No command.** A library can be edited on its own. To run it, open
  a project with a `package main` that uses the library. Choose
  **File → Open Workspace** (**Ctrl+P, F, W**).
- **No target.** Several commands are available. Press **Ctrl+P, C, T**
  for [Select Target](#choosing-what-to-build). Check the directory,
  then press **Enter** or double-click the row. **Esc** cancels the choice.
- **Scan failed.** Try **Select Target** to see the error. If Go reports
  a problem with `go.mod` or `go.work`, fix and save that file with
  **Ctrl+S** before retrying.
- **A module is missing.** Check the import path and the project's
  dependencies. The bundled SDK includes the standard library. For
  offline builds, prepare external modules in the Go module cache or
  vendor them in the project before retrying **Ctrl+B**.
- **The project requires newer Go.** Check the SDK version in
  [Help → About](#checking-your-version). The packaged IDE uses
  `GOTOOLCHAIN=local` and cannot switch SDKs for this build. Use a
  compatible Go installation outside Turbo Go.

### Run shows the wrong program or no output

- **Wrong command or Missing in the footer.** Open the intended project,
  then [Select Target](#choosing-what-to-build) with **Ctrl+P, C, T**.
  Check the footer and [Arguments](#passing-program-arguments) before retrying.
- **Messages opens instead of the program.** Highlight the first compiler
  error. Press **E** for an explanation, **Esc** to return and **Enter**
  to [jump to source](#61-follow-a-compiler-error-back-to-source).
  After correcting it, press **Ctrl+B** and look for **Build successful**.
  Press **Ctrl+R** to run.
- **The program waits on a blank screen.** For a line reader, type the
  expected [input](#entering-program-input) and press **Enter**. For a
  program that reads individual keys, use [Run in Terminal](#full-screen-run-and-debug).

### The debugger skips a breakpoint or cannot start

- **The program finished without stopping.** Check the selected command
  and place the dot on an executable line. Use **Ctrl+P, R, D** for Debug.
  An ordinary Run ignores the dot. Try the [addition in the starter](#71-set-a-breakpoint)
  and look for `answer = 40` before stepping.
- **Delve missing.** Reinstall the complete Turbo Go distribution.
  The `dlv` executable belongs beside `tgo` in the archive.
- **Apple debugserver missing.** Install Xcode or Command Line Tools.
  If the error names a specific file, check that path and its permissions.
- **Developer access denied.** Check [Developer Tools access](#debugging-with-delve)
  for your terminal. Retry Debug on the starter.
  Until debugging works, use **Ctrl+B** to build or **Ctrl+R** to run.
- **Source unavailable at a stop.** You can still [step or continue](#74-continue-step-into-a-call-or-stop).
  Press **Ctrl+C** to end the session and return to your starting window.

### The terminal takes my keys

During [full-screen play](#full-screen-run-and-debug), **Esc** and
**Ctrl+C** go to the program. Press **Ctrl+P**, then **Ctrl+C** to stop.
Look for **Stopped**. To send a literal Ctrl+P use **Ctrl+P, R, P**.
If you see a [recalled screen](#recalling-the-last-screen), press **Esc**
to return to source. Start a new run to send new input.

### 10.1 Exercise — recover from a failed run

Use a disposable console project. Follow the [compiler error exercise](#61-follow-a-compiler-error-back-to-source)
through the failed run. Read the first error and use the steps above to
repair the call. Run again. The greeting should end in 42. If you see
another program, check the selected target before editing anything else.

<!-- /chapter -->

<!-- appendix: keyboard -->

## Appendix A · Keyboard shortcuts

### Command reference

Check where the cursor is before using a shortcut. Press **Ctrl+P, ?**
for [contextual help](#keyboard-guide) in the editor or a dialog.

| Where you are | Keys to try |
| --- | --- |
| [Source](#clipboard-and-navigation) | Ctrl+C copies a selection. Ctrl+R starts Run. |
| [Dialog](#dialog-routes) | Tab changes focus. Ctrl+P shows destinations. Esc backs out one level. |
| [Ordinary job](#shortcuts-during-a-job) | Ctrl+C stops the job. See [program input](#entering-program-input) for line editing. |
| [Paused source](#73-inspect-local-variables) | I steps into a call, O steps over, Ctrl+R continues. Ctrl+P, D, L opens Locals. After Ctrl+P, D use C for Call Stack, U for Step Out, W for Add Watch or E for Evaluate. |
| [Full-screen program](#full-screen-run-and-debug) | Ctrl+P, U visits source. Ctrl+P, Ctrl+C stops. Ctrl+C alone goes to the program. |
| [Graphics window](#turbo-graphics) | Esc closes the focused drawing in the starter. Switch to the terminal for debugger keys. |

### Keyboard reference

A slash separates alternatives. For example, **Ctrl+S / W** means
**Ctrl+S** to save or **Ctrl+W** to close the window.

| Direct shortcut | Action |
| --- | --- |
| Ctrl+N / O / T / E | New File / Open / Quick Open / Open Recent |
| Ctrl+S / W | Save / Close Window |
| Ctrl+Z / Y / A | Undo / Redo / Select All |
| Ctrl+X / C / V | Cut / Copy / Paste |
| Tab / Shift+Tab | Indent / Unindent |
| Ctrl+← / Ctrl+→ | Move one word where delivered. Add Shift to select once |
| Ctrl+G / Ctrl+Space | Format Go / Complete |
| Ctrl+/ | Command Palette (also Ctrl+Q, /) |
| Ctrl+. | Window Selector (also Ctrl+P, W, W) |
| Ctrl+F / L | Find / Find Next once |
| Ctrl+J / D / ] | Go to Line / Bookmarks / Matching Bracket |
| Ctrl+B / R / U | Build / Run or Continue / Problem Details |
| Ctrl+C | Stop during a job or discovery. In full-screen play use Ctrl+P then Ctrl+C |
| I / O | Step Into / Step Over in paused source only |

For the next table, press the prefix once, then the second key. Release Ctrl before arrows and before Q for Exit. Either letter case works. You can hold Ctrl for a different letter when the terminal distinguishes it. Release it for H, M and [ if they send Backspace, Enter and Esc. Those keys or repeating the prefix cancel. Unknown and unavailable commands consume one stroke and show feedback. There is no timeout.

| Prefix | Second key | Action |
| --- | --- | --- |
| Ctrl+K | D / L | Duplicate selection or line / Delete Line |
| Ctrl+K | ← / → | Delete one word left / right |
| Ctrl+K | I or Tab / U | Indent / Unindent |
| Ctrl+K | S / F / M | Save / Format Go / Complete |
| Ctrl+K | T / P | Toggle Breakpoint / Live Problems |
| Ctrl+K | 0–9 | Set bookmark |
| Ctrl+Q | S / D | Line start / end |
| Ctrl+Q | R / C | File start / end |
| Ctrl+Q | E / X | Top / bottom visible line, clipping the column to fit |
| Ctrl+Q | [ or ] / L | Matching Bracket / Go to Line |
| Ctrl+Q | `/` | Command Palette |
| Ctrl+Q | F / A / I or Tab | Find / Replace / Find in Files |
| Ctrl+Q | comma / period | Previous / next match |
| Ctrl+Q | G / H | Go to Definition / Go Documentation |
| Ctrl+Q | P / O | Back / Forward |
| Ctrl+Q | V / N | Previous / next error |
| Ctrl+Q | 0–9 | Jump to bookmark |
| Ctrl+Q | ← / → | Previous / next word. Add Shift to select |
| Ctrl+Q | ↑ / ↓ | Previous / next window |
| Ctrl+Q | Z / U / plain Q | Maximize or Restore / User Screen / Exit |

**Repeat navigation.** Move immediately, then continue by word with horizontal arrows, adding or releasing Shift as needed. After switching windows or finding a match with comma or period, use ↑ for previous or ↓ for next. Esc finishes in place, preserving selection or match. Every other key ends repetition and works normally, including punctuation. Menu actions, submitting Find, Ctrl+L and editing actions always work once. Switching focus, clicking elsewhere or pasting ends repetition.

<!-- /appendix -->

<!-- appendix: menus -->

## Appendix B · Menus

### Menu routes

Press **Ctrl+P** for the menu bar. Type a heading letter and then an underlined command letter. For example, **Ctrl+P, F, N** opens New Project. Left and Right wrap. Home and End choose File and Help. Enter or Down opens at the first row, Up at the last. In a dropdown, letters choose only local actions. Up and Down wrap. Home and End select the first and last rows. Esc backs up one level and Ctrl+P closes all menus.

A **►** marks a submenu. Open it with Enter, Right, its underlined letter or a click. On other rows of the first dropdown, Right opens the next heading. Left opens the previous heading. In a submenu, **Left** or **Esc** restores the parent row and scroll position. If there is room for only one panel, look for the path at the top and **← Back** at the bottom.

Use **Menu keys** to follow a command through the menus. A blank last
column means the menu provides the keyboard route. Check
[keyboard contexts](#command-reference) before using a shortcut,
especially during a run or a debugger pause.

<!-- menu-table -->

| Command | Menu keys | Other shortcuts |
| --- | --- | --- |
| File → New Project | Ctrl+P, F, N |  |
| File → New File | Ctrl+P, F, F | Ctrl+N |
| File → New Graphics Project | Ctrl+P, F, G |  |
| File → Examples | Ctrl+P, F, M |  |
| File → Examples → Graphics | Ctrl+P, F, M, G |  |
| File → Open | Ctrl+P, F, O | Ctrl+O |
| File → Quick Open | Ctrl+P, F, Q | Ctrl+T |
| File → Open Recent | Ctrl+P, F, R | Ctrl+E |
| File → Reopen Closed | Ctrl+P, F, E |  |
| File → Save | Ctrl+P, F, S | Ctrl+S or Ctrl+K, S |
| File → Save As | Ctrl+P, F, A |  |
| File → Save a Copy | Ctrl+P, F, C |  |
| File → Save All | Ctrl+P, F, L |  |
| File → Reload from Disk | Ctrl+P, F, D |  |
| File → Open Workspace | Ctrl+P, F, W |  |
| File → Close Workspace | Ctrl+P, F, P |  |
| File → Exit | Ctrl+P, F, X | Ctrl+Q, Q |
| Edit → Undo | Ctrl+P, E, U | Ctrl+Z |
| Edit → Redo | Ctrl+P, E, R | Ctrl+Y |
| Edit → Cut | Ctrl+P, E, T | Ctrl+X |
| Edit → Copy | Ctrl+P, E, C | Ctrl+C |
| Edit → Paste | Ctrl+P, E, P | Ctrl+V |
| Edit → Select All | Ctrl+P, E, A | Ctrl+A |
| Edit → Complete | Ctrl+P, E, M | Ctrl+Space or Ctrl+K, M |
| Edit → Format Go | Ctrl+P, E, F | Ctrl+G or Ctrl+K, F |
| Edit → Organize Imports | Ctrl+P, E, Z |  |
| Edit → Previous Word | Ctrl+P, E, V | Ctrl+Q, ← or Ctrl+← |
| Edit → Next Word | Ctrl+P, E, W | Ctrl+Q, → or Ctrl+→ |
| Edit → Select Prev Word | Ctrl+P, E, S | Ctrl+Q, Shift+← or Ctrl+Shift+← |
| Edit → Select Next Word | Ctrl+P, E, X | Ctrl+Q, Shift+→ or Ctrl+Shift+→ |
| Edit → Delete Word Left | Ctrl+P, E, L | Ctrl+K, ← |
| Edit → Delete Word Right | Ctrl+P, E, G | Ctrl+K, → |
| Edit → Delete Line | Ctrl+P, E, E | Ctrl+K, L |
| Edit → Duplicate | Ctrl+P, E, D | Ctrl+K, D |
| Edit → Indent | Ctrl+P, E, I | Tab or Ctrl+K, I or Ctrl+K, Tab |
| Edit → Unindent | Ctrl+P, E, N | Shift+Tab or Ctrl+K, U |
| Edit → Toggle Comment | Ctrl+P, E, O |  |
| Search → Find | Ctrl+P, S, F | Ctrl+F or Ctrl+Q, F |
| Search → Find Next | Ctrl+P, S, N | Ctrl+L or Ctrl+Q, . |
| Search → Find Previous | Ctrl+P, S, P | Ctrl+Q, , |
| Search → Replace | Ctrl+P, S, R | Ctrl+Q, A |
| Search → Find in Files | Ctrl+P, S, I | Ctrl+Q, I or Ctrl+Q, Tab |
| Search → Command Palette (K) | Ctrl+P, S, K | Ctrl+/ or Ctrl+Q, / |
| Search → Go to Line | Ctrl+P, S, L | Ctrl+J or Ctrl+Q, L |
| Search → Matching Bracket | Ctrl+P, S, M | Ctrl+] or Ctrl+Q, ] or Ctrl+Q, [ |
| Search → Go to Definition | Ctrl+P, S, D | Ctrl+Q, G |
| Search → Back | Ctrl+P, S, B | Ctrl+Q, P |
| Search → Forward | Ctrl+P, S, O | Ctrl+Q, O |
| Search → Jump to Bookmark | Ctrl+P, S, J | Ctrl+D or Ctrl+Q, 0–9 |
| Search → Set Bookmark | Ctrl+P, S, S | Ctrl+D, S or Ctrl+K, 0–9 |
| Search → Clear Bookmark | Ctrl+P, S, C | Ctrl+D, C |
| Search → Line Start | Ctrl+P, S, T | Ctrl+Q, S |
| Search → Line End | Ctrl+P, S, E | Ctrl+Q, D |
| Search → File Start | Ctrl+P, S, A | Ctrl+Q, R |
| Search → End of Text | Ctrl+P, S, X | Ctrl+Q, C |
| Search → Viewport Top | Ctrl+P, S, V | Ctrl+Q, E |
| Search → Lowest Visible Line | Ctrl+P, S, W | Ctrl+Q, X |
| Browse → Package Symbols | Ctrl+P, B, P |  |
| Browse → Workspace Symbols | Ctrl+P, B, W |  |
| Browse → Find References | Ctrl+P, B, R |  |
| Browse → Reference Results | Ctrl+P, B, L |  |
| Run → Run | Ctrl+P, R, R | Ctrl+R |
| Run → Debug | Ctrl+P, R, D |  |
| Run → Run in Terminal | Ctrl+P, R, T |  |
| Run → Debug in Terminal | Ctrl+P, R, B |  |
| Run → Stop | Ctrl+P, R, S | Ctrl+C |
| Run → Send Ctrl+P | Ctrl+P, R, P |  |
| Run → Arguments | Ctrl+P, R, A |  |
| Compile → Build | Ctrl+P, C, B | Ctrl+B |
| Compile → Select Target | Ctrl+P, C, T |  |
| Compile → Messages | Ctrl+P, C, M |  |
| Compile → Live Problems | Ctrl+P, C, P | Ctrl+K, P |
| Compile → Problem Details | Ctrl+P, C, D | Ctrl+U |
| Compile → Previous Error | Ctrl+P, C, V | Ctrl+Q, V |
| Compile → Next Error | Ctrl+P, C, N | Ctrl+Q, N |
| Compile → Build As | Ctrl+P, C, A |  |
| Compile → Diagnostic Panel | Ctrl+P, C, L |  |
| Debug → Toggle Breakpoint | Ctrl+P, D, B | Ctrl+K, T |
| Debug → Step Into | Ctrl+P, D, I | I |
| Debug → Step Over | Ctrl+P, D, O | O |
| Debug → Step Out | Ctrl+P, D, U |  |
| Debug → Call Stack | Ctrl+P, D, C |  |
| Debug → Add Watch | Ctrl+P, D, W |  |
| Debug → Evaluate | Ctrl+P, D, E |  |
| Debug → Locals | Ctrl+P, D, L |  |
| Options → Syntax Colors | Ctrl+P, O, S |  |
| Options → Line Numbers | Ctrl+P, O, L |  |
| Options → Automatic Identifier Completion | Ctrl+P, O, A |  |
| Options → Tab Width | Ctrl+P, O, T |  |
| Options → Restart gopls | Ctrl+P, O, G |  |
| Window → Next Window | Ctrl+P, W, N | Ctrl+Q, ↓ |
| Window → Previous Window | Ctrl+P, W, P | Ctrl+Q, ↑ |
| Window → Window Selector | Ctrl+P, W, W | Ctrl+. |
| Window → Tile | Ctrl+P, W, T |  |
| Window → Cascade | Ctrl+P, W, A |  |
| Window → Maximize / Restore | Ctrl+P, W, M | Ctrl+Q, Z |
| Window → Size / Move | Ctrl+P, W, S |  |
| Window → Close Window | Ctrl+P, W, C | Ctrl+W |
| Window → Close All | Ctrl+P, W, O |  |
| Window → User Screen | Ctrl+P, W, U | Ctrl+Q, U |
| Help → Keyboard Help | Ctrl+P, H, H |  |
| Help → Go Documentation | Ctrl+P, H, G | Ctrl+Q, H |
| Help → About | Ctrl+P, H, A |  |

<!-- /menu-table -->

When [paused](#74-continue-step-into-a-call-or-stop), Run becomes Continue.
The [Window menu](#working-with-several-files) also lists numbered windows.
Use **1–9** for a numbered entry.

For a walkthrough, try [opening a project](#opening-and-switching-workspaces),
[editing](#editing-and-searching), [searching](#find-and-replace),
[browsing Go code](#symbols-and-references), [compiling and running](#choosing-what-to-build)
or [arranging windows](#22-arrange-the-desktop). See the
[keyboard guide](#keyboard-guide) for Help and command search.

<!-- /appendix -->

<!-- appendix: dialogs -->

## Appendix C · Dialogs

### Dialog routes

Dialogs normally leave three rows above and below the frame, including space for the drop shadow. Short terminals keep at least one row on each side. On short screens, lists such as Quick Open and Bookmarks show fewer rows. Use **↑/↓** or **PgUp/PgDn** to reach the other entries. Find and Replace group their options in two columns without headings when space is tight.

In dialogs, **▶** marks focus and **« »** marks the action Enter will run. The marks follow button focus and return to the default when you leave the buttons. **Tab** and **Shift+Tab** cycle through enabled controls. **Enter** runs the focused button or the default. Use arrows within a list or option group and **Space** to toggle a checkbox. In a field, letters and pasted text enter the draft. Outside fields, use underlined letters for quick actions. Only the focused option group shows its letter shortcuts. **Esc** or the **[■]** close box backs out one level.

Ctrl+P shows local destinations. In Find and Replace use T for text, N for replacement, O for options, D for direction, S for scope or R for origin. In Open use P for path or F for files. In Quick Open use F for find or P for project files. In Window Selector use F for Filter or W for Windows. Find in Files offers T and O. A letter moves focus once. Esc or Ctrl+P cancels. Esc from help returns to the pending destinations. Use Ctrl+U to clear fields.

### Projects and files

| Dialog or decision | What to do |
| --- | --- |
| [New Project and Open Workspace](#opening-and-switching-workspaces) | Enter a new directory for a project or an existing one for a workspace. Review unsaved files before switching. |
| [New Graphics Project](#turbo-graphics) | Supply a new path. Esc cancels copying. Correct a rejected path and try again. |
| [Graphics Examples](#graphics-examples) | Select an example and press Enter for its path. Esc returns to the list. Ctrl+P, ? shows the experiment in either view. |
| [Open](#finding-files) | Ctrl+B browses the typed path. Ctrl+Y recalls destinations. Type in the list to select a name. |
| [Quick Open and Open Recent](#finding-files) | Filter project files in Quick Open. Delete in Open Recent removes a history entry. |
| [Save As and Save a Copy](#creating-files-and-recovering-edits) | Use Save As to work under a new name. Save a Copy writes separately and keeps the current name. Save All can ask for names. |
| [Unsaved changes](#creating-files-and-recovering-edits) | Review one file at a time. Cancel to keep pending discards. Earlier completed saves stand. |
| [File changed on disk or missing](#protected-files-and-conflicts) | K keeps the window. R reloads an existing file. C saves a separate copy. Esc allows a reminder. |
| [Reload and Mixed Line Endings](#protected-files-and-conflicts) | Cancel is the default. Copy asks for a path. Esc from that field returns to the decision. |

### Editing and lookup

| Dialog or decision | What to do |
| --- | --- |
| [Tab Width](#editing-and-searching) | Preview 2, 4 or 8 columns. Reset selects 4. Apply saves the width for future launches. Esc discards the preview. |
| [Go to Line](#clipboard-and-navigation) | Enter a number in the displayed range. Correct an invalid number in place. |
| [Bookmarks](#bookmarks) | Choose a digit to set or jump. Check the destination before confirming a move or clearing a mark. |
| [Find and Replace](#find-and-replace) | Choose the text and scope. The two fields keep separate histories. In read-only Find the scope is Current file. |
| [Replacement review](#reviewing-replacements) | Review each match or inspect the file counts before applying the remaining edits. Cancel to stop review. |
| [Find in Files](#find-in-files) | Check the displayed root, type your search text and press Enter. Canceling a scan keeps earlier results. Use S in results to return to search. |
| [Package and Workspace Symbols](#symbols-and-references) | Type to filter. Esc during a jump cancels the load and keeps the selection. |
| [Find References and Reference Results](#symbols-and-references) | Select a location and press Enter. After editing, run the query again before jumping. |

### Building and debugging

| Dialog or decision | What to do |
| --- | --- |
| [Save Program](#choosing-what-to-build) | Give the draft a project directory. A successful save resumes the pending command. |
| [Select Target](#choosing-what-to-build) | Compare the marked command with the highlighted candidate. Enter selects. Esc keeps the previous target. |
| [Arguments](#passing-program-arguments) | Enter accepts the values without launching. Esc keeps the old arguments. |
| [Build As and Replace Executable](#saving-an-executable) | Check the path with Ctrl+P, ?. Cancel returns to the draft. R confirms replacement. |
| [Call Stack](#74-continue-step-into-a-call-or-stop) | Choose a frame with arrows and Enter. Esc from a caller returns to the execution frame. |
| [Add Watch and Evaluate](#73-inspect-local-variables) | Ctrl+U clears the expression. Enter submits. Esc cancels. Use the Watches button in Locals to edit or remove a watch. |
| [Locals](#73-inspect-local-variables) | At a pause, select a variable with ↑/↓ and scroll its value with ←/→. Esc returns to the pause. Ctrl+C ends debugging. |

### Windows and help

| Dialog or decision | What to do |
| --- | --- |
| [Window Selector](#working-with-several-files) | Filter the list. Arrows highlight a window. Enter switches. Esc keeps the original window. |
| [Command Palette](#keyboard-guide) | Type a query. At its end, → fills the name. Enter runs the selection. Esc returns to source. |
| [Command Search](#keyboard-guide) | Press / in Keyboard Help. Browse with arrows, scroll details with Page Up/Down and use Back to return to Help. |
| [Contextual help and Shortcuts](#keyboard-guide) | Use ? in a menu or Ctrl+P, ? in a dialog or Size/Move. Press ? again for shortcuts. Esc restores the previous layer. |
| [About](#checking-your-version) | Check the IDE and tool versions. Choose OK or press Esc to return. |

<!-- /appendix -->

<!-- appendix: index -->

## Appendix D · Task index

### Alphabetical index

Follow a link to the instructions. In the IDE, press **Ctrl+P, H, H**
then **/** to [look up a command](#keyboard-guide) by name or keyword.

| Letter | Tasks and search terms |
| --- | --- |
| A | [About](#checking-your-version) · [Animate a drawing](#animate-a-drawing) · [Arguments, args](#passing-program-arguments) |
| B | [Bookmarks](#bookmarks) · [Breakpoints](#71-set-a-breakpoint) · [Build](#choosing-what-to-build) · [Build As](#saving-an-executable) |
| C | [Call Stack](#74-continue-step-into-a-call-or-stop) · [Clipboard](#clipboard-and-navigation) · [Command Palette](#keyboard-guide) · [Completion](#completion-and-imports) · [Conflicts](#protected-files-and-conflicts) |
| D | [Debug](#debugging-with-delve) · [Definitions](#documentation-and-definitions) · [Dialogs](#dialog-routes) · [Draw a picture](#turbo-graphics) |
| E | [Evaluate](#73-inspect-local-variables) · [External edits](#protected-files-and-conflicts) · [Edit words](#editing-words-and-lines) · [Errors](#following-errors-and-execution) · [Examples](#graphics-examples) · [Export an executable](#saving-an-executable) |
| F | [Find and replace](#find-and-replace) · [Find in Files](#find-in-files) · [Format Go](#completion-and-imports) · [Full-screen programs](#full-screen-run-and-debug) |
| G | [Gamepads](#use-a-gamepad) · [Go documentation](#documentation-and-definitions) · [gopls](#restarting-gopls) · [Graphics without the IDE](#use-turbo-graphics-without-the-ide) · [Gutter](#editing-and-searching) |
| H | [Help](#keyboard-guide) · [Homebrew](#11-install-turbo-go) |
| I | [Imports](#completion-and-imports) · [Input](#entering-program-input) · [Install](#11-install-turbo-go) |
| J | [Jump to a bookmark](#bookmarks) |
| K | [Keyboard shortcuts](#keyboard-reference) |
| L | [Layers](#drawing-layers) · [Line endings](#line-endings) · [Live Problems](#go-language-tools) · [Locals](#73-inspect-local-variables) |
| M | [Menus](#menu-routes) · [Messages](#following-errors-and-execution) · [Mouse](#using-a-mouse) |
| N | [New file](#31-make-a-second-file) · [New project](#12-create-and-run-a-console-project) |
| O | [Open Recent](#finding-files) · [Open Workspace](#opening-and-switching-workspaces) |
| P | [Preferences](#editor-preferences) · [Permissions](#save-stops-or-the-file-changed-on-disk) · [Pixel sprites](#pixel-sprites) · [Program input](#entering-program-input) |
| Q | [Quick Open](#finding-files) · [Quit](#keyboard-reference) |
| R | [Recall a screen](#recalling-the-last-screen) · [References](#symbols-and-references) · [Reload](#protected-files-and-conflicts) · [Review replacements](#reviewing-replacements) · [Run](#choosing-what-to-build) |
| S | [Save a Copy](#creating-files-and-recovering-edits) · [Sprites](#drawing-sprites) · [Step Out](#74-continue-step-into-a-call-or-stop) · [Step Over](#72-step-over-the-addition) · [Stop a job](#shortcuts-during-a-job) · [Symbols](#symbols-and-references) |
| T | [Tab width](#editing-and-searching) · [Target](#choosing-what-to-build) · [Terminal](#full-screen-run-and-debug) · [Troubleshooting](#start-with-the-symptom) |
| U | [Upgrade a drawing](#upgrade-an-existing-drawing) · [User Screen](#recalling-the-last-screen) |
| V | [Version](#checking-your-version) |
| W | [Watches](#73-inspect-local-variables) · [Window layout](#22-arrange-the-desktop) · [Window Selector](#working-with-several-files) · [Workspaces](#opening-and-switching-workspaces) |

<!-- /appendix -->
