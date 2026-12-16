# Turbo Go

A keyboard-driven terminal IDE for Go on Apple Silicon Macs.

## Start

Download `turbo-go-darwin-arm64.tar.gz` and `SHA256SUMS` from the same [release](https://github.com/cliffom/turbo-go/releases). In Terminal, use a fresh directory containing both files. Check that the first command reports `OK` before unpacking.

```sh
shasum -a 256 -c SHA256SUMS
tar -xzf turbo-go-darwin-arm64.tar.gz
./turbo-go/tgo
```

Keep the extracted directory together. The archive includes Go 1.27.5, Delve 1.27.2 and gopls v0.25.0. Turbo Go uses the SDK only for itself and its child processes. Debugging requires Apple's debugserver from Xcode or Command Line Tools. If macOS requests developer tools access, allow the terminal you use for debugging.

The `tgo`, `dlv` and `gopls` binaries are ad-hoc signed. The SDK’s `go` and `gofmt` retain Google’s Developer ID signatures. The Turbo Go distribution has not been notarized.

## First program

1. Press **F10, F, N** or **F10, Enter, Enter** for **File → New Program**. Type a new directory path, for example `~/turbo-hello`. The parent must exist. Turbo Go creates a module and opens `main.go`.
2. Press Ctrl+F9. Expect `Hello, Turbo Go! 42`. Esc returns to the source. Alt+F5 recalls the output.
3. On line 8, change `fmt` to `fmtt`. Press F9. Enter on the selected error jumps to the bad name. Undo with Ctrl+Z, then F9 to rebuild.
4. On line 7 (`answer += 2`), press Ctrl+F8 and then Ctrl+F9. Locals shows `answer = 40`. Press F8 to see 42, then Ctrl+F9 to finish. Ctrl+C stops a job.

## Keyboard guide

In dialogs, **▶** marks focus and **« »** marks the action Enter will run. The marks follow button focus and return to the default when you leave the buttons. **Tab** and **Shift+Tab** cycle through enabled controls. **Enter** runs the focused button or the default. Use arrows within a list or option group and **Space** to toggle a checkbox. In a field, letters and pasted text enter the draft. Outside fields, use underlined letters for quick actions. Only the focused option group shows its letter shortcuts. **Esc** or the **[■]** close box backs out one level.

**F10** or **Ctrl+P** focuses File on the menu bar. Type a heading letter, then a command letter. **Ctrl+P, E** opens Edit and **Ctrl+P, F, E** reopens a closed file. You can also click a heading or use **Alt** with its underlined letter. For example, **Alt+D**, then **B** toggles a breakpoint. **F1** in the editor lists shortcuts. In a menu or dialog, **F1** explains the highlighted action, including why it may be unavailable. Press **F1** again for the shortcut list. In a narrow terminal the current dialog’s keys come first, with Run and Stop on the first page. **Esc** returns one level at a time, keeping your draft and selection. During a job, **Ctrl+C** still stops it from help. With a completion highlighted, **F1** shows its documentation. **Esc** returns to the previous view.

| Action | Turbo key | Alternative |
| --- | --- | --- |
| New program | Ctrl+N | File → New Program |
| New file | Ctrl+F1 | Alt+F, F |
| Open | F3 | Ctrl+O |
| Quick Open | Ctrl+T | Alt+F, Q |
| Open Recent | Ctrl+E | Alt+F, R |
| Reopen Closed | Shift+F12 | Alt+F, E |
| Save | F2 | Ctrl+S |
| Save As | Ctrl+F2 | Alt+F, A |
| Save a Copy | Shift+F5 | Alt+F, C |
| Reload from Disk | Ctrl+F4 | Alt+F, D |
| Save all | Shift+F2 | Ctrl+P, F, L |
| Next / previous window | F6 / Shift+F6 | Window → Next / Previous Window |
| Tile | Shift+F7 | Alt+W, T |
| Cascade | Shift+F8 | Alt+W, A |
| Maximize / restore | F5 | Alt+W, M |
| Size / move | Ctrl+F5 | Alt+W, S |
| Close window | Alt+F3 | Ctrl+W |
| Close all | Shift+F3 | Ctrl+P, W, O |
| Open workspace | Ctrl+F3 | Alt+F, W |
| Close workspace | Shift+F4 | Alt+F, P |
| Previous / next word | Ctrl+Option+Left / Ctrl+Option+Right | Edit → Previous Word / Next Word |
| Select by word | Ctrl+Option+Shift+Left / Ctrl+Option+Shift+Right | Edit → Select Prev Word / Select Next Word |
| Delete Word Left / Right | Ctrl+F11 / Ctrl+F12 | Edit → Delete Word Left / Right |
| Delete Line | Ctrl+F10 | Alt+E, E |
| Duplicate line or selection | Shift+F10 | Alt+E, D |
| Indent / Unindent | Tab / Shift+Tab | Edit → Indent / Unindent |
| Select all | Ctrl+A | Edit → Select All |
| Cut / copy / paste | Ctrl+X / Ctrl+C / Ctrl+V | Edit menu |
| Complete | Ctrl+K, M | Ctrl+Space |
| Matching Bracket | Ctrl+] | Alt+S, M |
| Go to Line | Ctrl+J | Search → Go to Line |
| Jump to Bookmark | Ctrl+D | Search → Jump to Bookmark |
| Set Bookmark | Ctrl+D, S | Search → Set Bookmark |
| Clear Bookmark | Ctrl+D, C | Search → Clear Bookmark |
| Go to Definition | F12 | Search → Go to Definition |
| Back / Forward | Alt+Left / Alt+Right | Search menu |
| Go Documentation | Shift+F1 | Help → Go Documentation |
| Restart gopls | Ctrl+P, O, G | F10, O, G or Alt+G |
| Find | Ctrl+F | Search → Find |
| Find Next | Ctrl+L | Ctrl+F7 |
| Find Previous | Shift+F11 | Search → Find Previous |
| Find in Files | F11 | Search → Find in Files |
| Return to file results | F11, F5 | Find in Files → Previous results |
| Replace | Ctrl+F6 | Alt+S, R |
| Build | F9 | Ctrl+B |
| Live Problems | Ctrl+K, P | Compile → Live Problems |
| Problem Details | Ctrl+U | Compile → Problem Details |
| Previous / Next Error | Alt+F7 / Alt+F8 | Compile → Previous Error / Next Error |
| Messages | Ctrl+P, C, M | F10, C, M or Alt+C, M |
| Select Target | Shift+F9 | Alt+C, T |
| Run or continue | Ctrl+F9 | Ctrl+R |
| Toggle breakpoint | Ctrl+K, T | Ctrl+F8 or Alt+D, B |
| Step into / over | F7 / F8 | Alt+D, I / O |
| Program output | Alt+F5 | Window → User Screen |
| Stop | Ctrl+C | Run → Stop |
| Exit | Ctrl+Q, Q | Alt+X or File → Exit |

A comma separates two keystrokes. For **Ctrl+Q, Q**, press Ctrl+Q, release Ctrl, then press Q to exit. For **Ctrl+K, P**, press Ctrl+K then P to open Live Problems. **Ctrl+K, I** or **Ctrl+K, Tab** indents once. Letters work in either case. You can keep Ctrl down for a different letter. For **Ctrl+K, M**, release Ctrl before M if your terminal sends Enter for Ctrl+M. Enter cancels a pending prefix.

After the first key, the footer lists commands that fit. There is no timeout. **F1** opens the full family guide and **Esc** returns one layer at a time. To cancel, repeat the same Ctrl chord or press Esc, Enter or Backspace. An unknown second key cancels without typing or running another shortcut. The footer explains unknown or unavailable commands for up to two seconds. **Ctrl+C** still stops a job or cancels discovery.

The prefixes dismiss editor popups. Switching documents, pasting or losing terminal focus cancels a pending command. Focus reporting stays enabled with `--no-mouse` on terminals that support it. Read-only source and lists offer only available actions. Standalone Help and a paused debugger without source offer only Exit. Menus and dialogs handle their own keys. While the User Screen accepts input, use **Ctrl+P, F, X** for File → Exit. Both prefixes and direct Alt+X are inactive there.

If the terminal intercepts a shortcut or Option types a character, use **Ctrl+P** or **F10** and the menu listed above. For Go to Line, press **Ctrl+P**, **S**, then **L**.

Use Ctrl+F to find, Ctrl+G to format Go, Ctrl+Z/Y to undo and redo, and F4 to switch syntax colors. Formatting that changes source clears line breakpoints. In file dialogs, use the arrows, Home, End and Delete to edit a path or Ctrl+U to clear it. Build and Run [save changes in the selected command and its dependencies](#choosing-what-to-build). Open only projects you trust.

On the bar, Left and Right wrap between headings. Home and End go to File and Help. Enter or Down opens the first item and Up opens the last. In a dropdown, Left and Right open adjacent menus. Letters match only commands in that dropdown. **Esc** returns to the heading, then to your previous view. **F10** or **Ctrl+P** closes the entire menu system.

When a menu is open, the footer describes the highlighted command or explains why it is unavailable. Use ↑/↓, Home, End or the mouse wheel to reach hidden rows. In Window, **C** closes the active window and **O** starts Close All. Highlight an open file and press **F1** for its full path.

## Editing and searching

The lower left of each window shows the line and display column. **‹** and **›** in the bottom frame indicate horizontal scrolling and more text to the right on this line. The bold title and double frame identify the active window. The window number stays at the right.

The left margin reserves separate positions for execution **▶**, a breakpoint **●** and a diagnostic **!**. The underlined space before source marks the active line. **Options → Line Numbers** toggles numbers in every window and preview. Press **Ctrl+P**, **O**, then **L**. Numbers start off each session. The field keeps at least three digits and grows with the file until the window closes.

In source windows, **Ctrl+Option+Right** moves to the end of a word and **Ctrl+Option+Left** moves to its start. Words contain Unicode letters, decimal digits and underscores. Each move skips any punctuation, spaces, tabs and blank lines in its path before crossing one word. If no word remains, it stops at the start or end of the file.

Add **Shift** to keep the original selection anchor, even when reversing past it. In `pkg.π_2(x)`, press **Ctrl+Option+Shift+Right** just before `π` to select only `π_2`.

In read-only source, the Edit menu disables both word selection commands. The shortcuts still move by word with Shift held down, without selecting text.

The Edit menu abbreviates Option as **Opt**. The same shortcuts also work without Option if your terminal forwards them. If macOS or your terminal intercepts these keys, press **Ctrl+P**, then **E** for Edit. Press **V** or **W** to move left or right, or **S** or **X** to select left or right.

Hold **Shift** with the arrows, Home, End or Page Up/Down to select text. Esc clears a selection. Typing, pasting or deleting replaces the selection in one undoable edit. Use **Ctrl+X**, **Ctrl+C** and **Ctrl+V** across windows and macOS apps. During discovery, Build, Run or debugging, **Ctrl+C** takes priority as Stop. While a job is stopping, pressing **Ctrl+C** again leaves the current view and clipboard unchanged.

### Editing words and lines

Press **Ctrl+P**, then **E** for Edit. The letters below work even when macOS intercepts a function key.

- **L** or **G** deletes to the previous or next word boundary, following the same rules as word movement. With a selection, either command deletes exactly that text.
- **E** deletes the current line or every line touched by a selection, including partially selected lines. Deleting the only line leaves an empty editor.
- **D** duplicates the current line below it, keeping breakpoints and bookmarks on the original. Duplicating a last line without a final newline adds a separator between the lines and leaves the copy unterminated. With a selection, the command inserts an exact copy immediately after it and selects the copy.
- **I** or **N** shifts the selected lines in or out, just like **Tab** or **Shift+Tab**. Indent adds a tab to each line, including blank lines. Unindent removes one initial tab or up to four leading spaces. The block stays selected for another shift. Without a selection, **Tab** inserts a tab at the cursor. **Shift+Tab** removes a tab immediately before the cursor, even in the middle of a line. Otherwise it unindents the current line by one level. If there’s no indentation to remove, nothing changes.

Delete Line, Indent and Unindent leave the last line alone if the selection ends at its first column. These editing commands leave the clipboard untouched. Each change takes one **Ctrl+Z** to undo. **Ctrl+Y** redoes it.

**Enter** copies leading whitespace and adds a tab after a Go opening brace, even with trailing spaces or a comment. Typing a closing brace on a blank line aligns it with the matching opener. Pasted text keeps its indentation. **Ctrl+G** still formats the file explicitly.

In editable source, **Ctrl+]** jumps between matching Go parentheses, brackets or braces. Turbo Go checks the character under the cursor first, then the one just before it, including at the end of a line. It ignores comments, strings and rune literals and works without gopls. Try **Ctrl+P**, **S**, then **M**. If no pair is found, the cursor and selection stay put. **Alt+Left** returns from a successful jump.

### Clipboard and navigation

If macOS clipboard access fails, Turbo Go reports it and uses its internal copy. After a failed Cut or Copy, Paste keeps using that copy until a successful Cut or Copy updates macOS. Terminal paste still works.

If you type while **Ctrl+V** waits for the clipboard, Turbo Go inserts the paste before your edits. Moving the cursor, clicking or switching windows cancels a pending editor paste. Your edits still apply in order in the original window, including line breaks, tabs and deletions.

**Ctrl+J** opens **Search → Go to Line** in the active editable window, including scratch programs. Type or paste a single line number in the displayed range, which includes unsaved edits. A trailing newline is fine. Tabs or line breaks between digits keep the prompt open for correction.

**Enter** moves to the first column, clears the selection and scrolls the line into view. Correct invalid numbers in the prompt or press **Esc** to leave your position and selection unchanged.

**Alt+Left** restores your previous position and selection. **Alt+Right** revisits the destination. A jump that moves the cursor or clears a selection replaces the previous Forward history. Repeating a jump without changing either keeps that history.

In editable source, press **Ctrl+D** to list bookmarks **0–9** across open windows. Press a digit to jump, **S** then a digit to set it on the current line, or **C** then a digit to clear it. You can also select a row with ↑/↓ and press **Enter**. Moving an occupied number shows the old and new locations. Press **Enter** to confirm a move or clear. **Esc** returns to the same slot, then **Esc** closes the list. From **Ctrl+P**, press **S** for Search, then **J**, **S** or **C**.

The list shows the window number, filename and line. **Jump to Bookmark** uses unsaved text. Press **Alt+Left** to go back or **Alt+Right** to go forward. On the User Screen, **Ctrl+D** still ends program input.

Several bookmarks can share a line. For example, if you join lines bookmarked as 2 and 7, **Ctrl+D** lists both numbers at the same location. Clearing 2 leaves 7 available. **Ctrl+F8** changes only the breakpoint. Bookmark commands leave breakpoints and the selected command alone.

Bookmarks follow their lines as you edit. Deleting a whole line removes its marks. Save and Save As keep them with the open window. Save a Copy leaves them in the original window. Closing a window removes its bookmarks. Switching or closing the workspace or exiting Turbo Go clears all bookmarks.

**Ctrl+G** keeps bookmarks on lines it can identify by their Go tokens, including reordered imports. For repeated lines it also checks the surrounding code. A single blank line keeps its bookmarks between two matched lines. If formatting changes the file, collapsed blank lines and lines without a unique match lose their bookmarks. **Ctrl+F4** clears bookmarks in the reloaded window only when the text changes. The status line lists the cleared numbers. **Ctrl+Z** restores the previous text and bookmarks unless you cleared or reassigned those numbers yourself. **Ctrl+Y** reapplies the change.

### Find and replace

Press **Ctrl+F** for Find or **Ctrl+F6** for Replace. You can also press **Ctrl+P**, **S** for Search, then **F** or **R**. Type a single line of literal text in **Text to find**. In Replace, press **Tab** to enter **New text**. An empty replacement deletes the match. In **New text** history, **Delete** recalls an empty field. Quoted entries recall literal text, including `"Delete"` and `"(empty)"`. Dollar signs and backslashes are literal.

The active dialog has a double-line frame. **▶** marks keyboard focus. Opening help hides the underlying focus and default indicators until you return. **Tab** and **Shift+Tab** move between fields, panels and buttons, wrapping without changing any values. **Enter** runs the focused button or the default **« OK »**. **Help** or **F1** explains the controls. **Esc** returns from help or cancels the dialog.

| Control | Keyboard |
| --- | --- |
| Text fields | Type or paste literally. ↑ recalls the last entry. ↓ from the draft or a click on ▼ opens a history list. Use arrows or Page Up/Down to select an entry. F1 shows the full value. Enter or a double-click copies it into the field for editing. Esc restores the draft. Ctrl+U clears the field. |
| Options | ↑ and ↓ move between checkboxes. Space toggles the focused box. **C** toggles Case sensitive, **W** Whole words only and **P** Prompt on replace. |
| Direction | Select **F**orward or **B**ackward with the arrows or the underlined letter. |
| Scope | Choose **C**urrent file, **S**elected text or **A**ll open files. Select text before opening the dialog to enable Selected text. |
| Origin | **F**rom cursor includes the caret and wraps once. **E**ntire scope starts at the first eligible match going forward or the last going backward. |
| Buttons | Outside text fields, **O** runs OK, **L** Change All, **N** Cancel and **H** Help. |
| Reset | Ctrl+R or F6 restores case-sensitive, forward search from the cursor in the current file, with whole words and prompting off. Both fields keep their text. |

Panel letters work in the focused panel. F2, F3, F4 and F5 still toggle case, whole words, direction and prompting respectively. Case-insensitive search uses Unicode folding. Letters, decimal digits and underscores are word characters.

Try **Ctrl+F**, type `count`, then press **Tab**, **C**, **W**, **Enter** with the initial settings. In `count COUNT counter`, Find highlights the first word without selecting it. Repeat forward to reach `COUNT`. The prefix of `counter` is skipped.

**Ctrl+L** or **Ctrl+F7** repeats forward. **Shift+F11** repeats backward. Each wraps once in the last valid scope. All open files includes unsaved edits and follows opening order, reversed for backward search. Selection uses the original bounds, even across lines. Replacements adjust the bounds. After unrelated edits, select the text again and start a new search.

Fresh dialogs start in Current file with From cursor selected. Confirmed matching options and direction carry over. The last 20 distinct queries and 20 replacements, including an empty replacement, stay in memory until you switch workspaces or exit. Cancelling a dialog leaves the defaults alone.

### Reviewing replacements

Use **OK** to replace one match. From **New text**, press **Tab** then **L** for Change A**l**l across the scope. With All open files, Change All first lists the affected files and actual change counts. For a case-insensitive search, move through the files with ↑ and ↓ to see an example from each file. Replacing `demo` with `demo` can still change `DEMO`. **Delete** indicates removal. Quoted replacement text is literal, including `"(delete)"`. Long previews keep the changed part visible. Press **F1** to read the full values and the selected file’s path. Press **Enter** to apply or **Esc** to cancel. Undo once per changed file with **Ctrl+Z**.

OK and individual review use the chosen origin. Change All without prompting considers each line from the left in Forward mode and from the right in Backward mode. When matches overlap, the first one that would change the text wins.

For individual decisions, Tab to Options and press **P** for **Prompt on replace** before starting. The confirmation dialog centers itself and shifts above or below the match when needed. On short screens, look for the match in brackets inside the dialog. An ellipsis inside the brackets marks a shortened match. **F1** shows the complete match and proposed change.

The default button stops review. **R** replaces the displayed match, **S** skips it and **A** applies all remaining changes, with the same confirmation across open files. New text is never searched again during review. **Esc** stops immediately. Before any edits it restores the original window, selection and scroll position. Accepted edits stay in memory. Undo each **R** separately and undo **All Remaining** once per affected file. No search command saves files.

### Find in Files

Press **F11**, check the displayed root, type text and press **Enter**. **F2**, **F3**, **F6** and history work as in Find. The search covers the modules listed in the active `go.work` (including external members), a standalone module or a plain directory. An omitted module is searched independently. From an unnamed starter without a project, the search starts from the launch directory. Named open files in scope contribute their current text, including unsaved changes, instead of their disk contents.

Use arrows, Home, End or Page Up/Down to select a result. Long scans show a file count. Rows show a relative path, line, rune column and an excerpt with the match in brackets. Press **F1** for the full search text and selected location. **Enter** checks that the line still matches and opens or reuses its window. **F11**, then **F5** returns to the last results. In Find in Files, you can also press **Tab** out of the field and press **P** for **Previous results**. **F11** from the list starts a fresh search. **Esc** cancels a scan or leaves the list. This search is read-only and keeps your build target, Messages and Live Problems.

Opening a result from disk rechecks the path for symlinks and enforces the same file size limit as the scan. The scan excludes hidden entries, symlinks, `vendor` and `node_modules`. It counts unreadable entries, binary or invalid UTF-8 files and files over 2 MiB as skipped. It reports truncation if it reaches more than 1,000 results, 10,000 files or 50,000 directory entries.

If a shortcut is intercepted, press **Ctrl+P**, **S** for Search, then **F** for Find, **N** for Find Next, **P** for Find Previous, **R** for Replace or **I** for Find in Files.

## Go language tools

Turbo Go starts one bundled gopls server for the workspace as soon as a Go file opens. It sees unsaved edits in every open Go file, including files from other modules. The initial **NONAME.GO** program uses a private temporary module. You can try the following before saving or building. The first analysis may take a few seconds.

- Change `fmt` on line 8 to `fmtt`. A **!** marks the line. Read the message on the current line or press **Ctrl+K, P** for Live Problems across all open files. Use ↑/↓ to select a problem. The selected location and message wrap in place. When a shortened location could refer to several open files, its number matches the Window menu. If more lines remain, scroll with ←/→. Press Enter to jump to the source. **Ctrl+P, C, M** shows the last build messages. Undo with **Ctrl+Z**.
- On a line marked **!**, an ellipsis means the preview is incomplete. Press **Ctrl+U** or click **Details** in the footer to read the full message. If several problems share a line, the one you jumped to appears first. Scroll with ↑/↓ or Page Up/Down and press **Esc** to return to the same spot.
- Type a dot after a package or value, or press **Ctrl+K, M** or **Ctrl+Space**. Keep typing to narrow the list. **Backspace** broadens it again, even after a typo leaves no matches. For example, erase `app` from `fmt.app` to see all of `fmt.` again. Deleting the dot or pressing **Esc** closes the list. Press **Ctrl+Space** or choose **Edit → Complete** to reopen it.
- Use ↑/↓ to highlight a suggestion and **Enter** to accept it. **Tab** still indents. When gopls supplies a missing import, Turbo Go applies it with the completion. One undo removes both. Accepting a suggestion neither saves the file nor installs a package.
- With a suggestion highlighted, press **F1** to read its signature and available documentation before inserting it. Links in completion help follow the imports in your editor, including aliases and versioned paths such as `example.com/widget/v2`. Scroll with ↑/↓ or Page Up/Down. **Esc** returns to the same selection. Press **Enter** to accept it or **Esc** again to dismiss the list.
- In the editor, **Shift+F1** shows documentation for the symbol under the cursor, such as `Println`. Press it just after the opening parenthesis in a call like `log.Fatal(` to see the function signature and documentation while you type. **F1** opens shortcut help.
- In either documentation popup, **Tab** selects the first **See also** link and **Shift+Tab** selects the last. Use **↑/↓** to move between links or keep pressing **Tab** or **Shift+Tab** to cycle. **↑** on the first link returns focus to the text. **Page Up/Down** always returns to scrolling the text.
- Press **Enter** to follow a selected link. For example, with `strings` imported, type `strings.NewReader("x").Si` and highlight `Size`. Press **F1**, **Tab**, then **Enter** to read about `Reader.ReadAt` without inserting the suggestion. **Esc** cancels a lookup or returns one page at a time, preserving the selection and scroll position. If gopls cannot resolve a link, the current page stays open.
- Press **F12** on a name. Project definitions open in editable windows, reusing unsaved buffers. Standard library and module cache sources open in temporary read-only previews outside the window list and recent files. **Page Up** and **Page Down** use the full preview height even when your editors are tiled. Use **Alt+Left** and **Alt+Right** to retrace jumps, or Esc to leave a preview. While a definition is loading, Esc cancels only that jump. Closing an editor removes its locations from both directions of the history. Looking up a definition keeps the selected build target.

When you save changes to `go.mod` or `go.work`, Turbo Go restarts gopls to pick up the new dependencies and resends your open Go files, including unsaved edits. Language tools may take a few seconds to refresh.

After a crash, Turbo Go retries after 1, 2 and 4 seconds and sends the latest open text. If the server stays offline, the source status line shows **Ctrl+P, O, G** for Options → Restart gopls. **F10, O, G** also works. Use **Alt+G** if your terminal sends it. Editing, saving, building, running and debugging work independently of gopls.

## Using a mouse

In terminals that report mouse events, click a menu heading and then a command or a file in **Window**. Click outside to dismiss the menu. You can also click a shortcut or its label along the bottom, including the current dialog’s actions. Click a field to focus it or a dialog row to select it. In long lists, use the wheel, click the scrollbar arrows or track, or drag the thumb. Use Enter or the action button to accept the selection. Double-click a file or folder in Open, Quick Open or Open Recent, or a match in Find in Files, to open it directly.

Pressing a dialog button hides its shadow. Release on the same button to activate it. Drag off and release to cancel the click, including on Discard and Reload. Dialog shortcuts in the footer also wait for release.

- Click visible source to focus that window and place the cursor. Clicking a line number or marker goes to the start of the line. **Ctrl+F8** still toggles the breakpoint.
- Wheel over a source window to focus it and scroll three lines. Long files have a scrollbar just inside the right edge. Click the track to page or drag the solid block. The cursor stays on its line until it reaches the edge, then moves with the page.
- Drag the lower right corner to resize, then drag the top border to move within the desktop. Release to accept. **Esc** or a terminal resize cancels a pending move or resize. **F5** still maximizes and restores the window.

For native terminal selection, start with `tgo --no-mouse .` (also works with `--clean`). With capture enabled, some terminals offer a selection override such as Shift-drag. The modifier depends on your terminal and multiplexer settings. All keyboard commands work without mouse support.

## Finding files

**F3** starts in the active file’s folder or the launch directory for an unnamed program. Use ↑/↓ or Page Up/Down to select a row. Enter opens a file or descends into a folder. With an empty path, press Backspace or click **[../]** to go up one level. Esc returns to your previous view.

The line below the list shows which path **Open** will use for the highlighted row. When there is room, it also shows the file size or folder label and the last modification time.

You can also type or paste a path. Relative paths start in the displayed folder. Press **F4** or choose **Browse** to list a typed folder’s contents. **Enter** opens its Go entry file. **Tab** moves focus to the list. Selecting a row makes it the Open target. Click Path or tab back to the field to use the typed path again. **Ctrl+U** clears it from anywhere in Open.

With the list focused, type the start of a name to highlight it. Match the spelling and case. Pause for a second to start another name. Your typed path stays available in the field.

After you open a typed path or browse a typed folder, **F2** or **▼** in Path shows up to 20 distinct destinations from this session. **Enter** copies the full path into the field for editing. **Esc** restores your draft. The arrow keys still navigate the folder when history is closed.

In file and project dialogs, **Base** shows where relative paths start. If a path is rejected, **F1** shows the full error. When paths share a filename, the lists keep differing folders visible. A row number distinguishes entries that still look alike after shortening. Open keeps the start and distinguishing part of long filenames visible. Press **F1** in a file list, search results or Select Target to inspect the full selection. In Unsaved Changes, Reload and Mixed Line Endings, **F1** identifies the file under review, even when a running program keeps another window active. When a field scrolls, click **‹** or **›** to reach the start or end of the text.

Turbo Go treats folder names literally, including `[`, `*` and `?`. When choosing an entry file, it looks for `main.go` first, then `main.go` in the first matching subfolder of `cmd`, then the first `.go` file in the folder. Ties follow filename order.

**Ctrl+T** searches the nearest enclosing Go module, falling back to the current folder. Type letters in order, such as `idmgo` for `internal/ide/messages.go`. Quick Open shows up to 100 matches with relative paths. It skips hidden entries, symlinks, `vendor` and `node_modules`. Use F3 to reach those directly. Esc cancels a search even while scanning.

**Ctrl+E** reopens recent files and Go modules. If a module has no conventional entry file, the browser opens at its root. Delete removes the selected history entry without touching the file. Turbo Go saves up to 24 paths locally on workspace change or exit in `~/Library/Application Support/turbo-go/recent.json` on macOS.

## Opening and switching workspaces

- `tgo` starts an editable scratch program. Scratch sessions only update Open Recent. Use **Ctrl+N** for New Program.
- `tgo .` or `tgo path/to/project` restores named windows in opening order with their focus, cursors, scroll positions, tile or cascade layout, manual sizes and zoom. **Ctrl+C** while opening cancels to scratch. The first visit opens a Go entry file or the workspace or module manifest.
- `tgo path/to/file.go` restores that workspace and focuses the requested file, opening it if necessary.
- **`tgo --clean .`** skips the saved layout and command. Exit normally to save the new arrangement. See also `tgo --help`.

**Ctrl+F3** opens another workspace by directory or file path. Relative paths start in the directory where you launched Turbo Go. **Shift+F4** saves the current layout and returns to scratch. Stop running jobs first. Both commands review unsaved files before leaving. Press Esc to cancel during review or while loading. A failed load or save keeps the current windows open. Completed file saves still stand.

Opening more files with F3, creating a program or using Close All keeps the current workspace association. **Alt+X** saves that workspace’s layout on exit. Go workspace members share a layout. Otherwise Turbo Go uses the enclosing module or the file’s directory. Symlinks and alternate spellings of the same directory on case-insensitive disks share state. Open Recent shows workspace paths first, then fills unused slots from global history.

Turbo Go reads files from disk, skips missing or unreadable windows and adjusts positions to shorter files and smaller screens. It checks the saved target against current Go discovery. If the command or module changed, use **Shift+F9** to select a target before running again. Reopening never saves source, builds or runs a program.

On macOS, private versioned JSON files live in `~/Library/Application Support/turbo-go/workspaces/`, named by a hash of the workspace root. They contain paths, layout and command metadata. Source, unnamed drafts, undo history, breakpoints, debugger views and program output stay out. Finish the unsaved-file prompts to save the layout. Cancelling exit leaves the previous layout intact.

A damaged layout is ignored and can be replaced with `--clean`. Newer versions are left alone. If another instance already saved a different layout, Turbo Go reports the conflict on exit and keeps the newer file.

## Working with several files

Press **F3** to open another file without losing the current one. **F6** and **Shift+F6** cycle in opening order. The title shows the window position and an asterisk for unsaved changes. **Alt+W** lists open windows, with a check mark on the active file. Use arrows and Enter or press a digit from 1 to 9. Duplicate filenames include their parent directories.

Press **Shift+F12** or **Ctrl+P, F, E** to reopen the last closed file at its previous position. Repeat to go further back. After Close All, the last focused file comes back first. Turbo Go keeps up to 20 positions in this workspace until you switch workspaces or exit. Open Recent has its own history.

Reopen uses an existing window, including unsaved edits, or reads the current file from disk. It adjusts the position if the file or terminal is smaller. A missing file gives an error. Repeat to try the next entry. **Esc** cancels a pending read and keeps the entry. Reopen keeps the selected command. It cannot restore discarded text, unnamed drafts or temporary previews.

Each window keeps its cursor, scroll position, undo and redo history, and breakpoints. Opening a path again brings its existing window forward. Closing a window returns to the most recently focused one. Closing the last window leaves an editable starter.

Use **Shift+F7** to tile files side by side or **Shift+F8** to cascade them. The double frame marks the active window. **F5** maximizes the active window and restores the previous arrangement on the next press. If the terminal becomes too small to tile, Turbo Go temporarily shows the active file. Enlarge the terminal to see the tiles again.

Press **Ctrl+F5** to adjust the active window. Arrow keys move it and **Shift+arrows** resize it. **Tab** switches between moving and resizing with plain arrows. The bottom border shows the size and position. Press **Enter** to accept or **Esc** to cancel. Tile or Cascade resets manual adjustments.

**Shift+F2** saves all modified documents. **Shift+F3** and Exit ask about each modified file. Press **Enter** or **S** to save, **D** to discard, or **Esc** to cancel. If an unnamed draft needs a filename, **Esc** in Save As returns to its Unsaved Changes question. Press **Esc** again to cancel the review. No windows close until the whole review succeeds. Cancelling preserves pending discards. Files already saved stay saved. A save conflict stops the operation and shows the affected file.

### Creating files and recovering edits

**Ctrl+F1** creates an empty file in a new window. **Ctrl+F2** saves the current text under a new name and continues editing there with the same cursor, undo history and breakpoints. The original stays on disk. **Shift+F5** writes a copy and keeps the original window and any unsaved changes. All three commands require an unused name in an existing folder. Relative paths start in the active file’s folder, or the launch directory for an unnamed buffer. The selected command stays the same.

When two Turbo Go instances edit the same file, the first save wins. The other instance reports a conflict and keeps your edits. This also applies to Save All and automatic saves before Build or Run. If a save reports that the folder is busy, retry after the other save finishes.

**Line endings.** Saving keeps uniform LF or CRLF endings and writes the final newline only if it is in the buffer. Changing just the line endings outside Turbo Go counts as a disk conflict. For edits to a file with mixed endings, press **F2** and choose **L** for LF, **W** for Windows CRLF, **C** for Save a Copy or **Esc** to cancel. L and W convert the whole file. The default is Cancel. Save As and Save a Copy write new files with LF endings. Save All, closing a modified file with Save, Build and Run stop at mixed endings until you choose a format with F2. Retry the interrupted command after saving.

**Protected files.** You can read and build unchanged files. To save edits, you must own the file and have owner write permission at save time. Turbo Go keeps the current ordinary permission bits, including execute bits. Opening a symlink edits its resolved target. Turbo Go refuses to replace a substituted symlink, a file with multiple hard links, or a file with special permission bits, file flags, an access control list or extended attributes. macOS manages its own provenance attribute. Saving creates a new inode with new timestamps and requires matching ownership and group.

If a save fails, your edits stay in the window and Build or Run stops before launch. Use **Shift+F5** to write the text to an unused name in a writable folder. A copy has its own permissions and metadata. You can also restore write permission if appropriate and retry, or use a tool that preserves the original metadata. In a batch, earlier successful saves stand and pending edits remain unsaved.

Turbo Go briefly locks the containing folder while it rechecks and replaces a file. This advisory lock coordinates Turbo Go instances. Other editors can still write between the final check and replacement.

If another editor changed the file, use **Ctrl+F4** to reload it from disk. With unsaved edits, choose **R** to replace them, **C** to save a copy, or **Esc** to cancel. Cancel is the default. Canceling Save a Copy returns to the Reload or Mixed Line Endings decision that opened it. After saving a copy, reload separately when ready. Replacing text clears line breakpoints. **Ctrl+Z** restores the previous text and breakpoints. Retry the interrupted save, build or run yourself.

## Choosing what to build

Open a file or directory with `tgo .` or F3. Turbo Go starts its search where you opened the project, even if you switch windows while it scans. It asks Go for commands in the enclosing module or the modules listed in `go.work`. If the workspace omits your module, Turbo Go uses that module on its own. Outside a module it checks just the current package.

A single command is selected automatically. With several commands, the first Build or Run asks you to choose one. The right end of the desktop footer shows the selected command, even when you switch files. On narrow screens the hints take priority. Highlight Run, Build or Select Target and press **F1** for the full package path and module root. A number such as `#2` distinguishes shortened paths in discovery order.

**Scratch** is an unnamed starter. **Finding…** means a scan is running. **Choose…** means several commands are available. **No command** means the scan found no runnable package. **Missing** means the saved command no longer matches. **Scan failed** and **Scan stopped** distinguish errors from cancellation. To retry or choose another command, open a project file. Press **Shift+F9** or choose **Compile → Select Target** to rescan from the file or directory you opened in the active window. The scan includes unsaved package declarations.

Use the arrows, Home, End or Page Up/Down. Enter selects the command and resumes a pending Build or Run. Esc cancels. Opening, switching or closing source windows keeps your selection. New Program selects the new module. Closing all files returns to the scratch program. Turbo Go remembers the selected command when you leave a workspace.

For example, launch `tgo .` in this repository. Choose `./cmd/tgo`, open `internal/ide/jobs.go` with Ctrl+T and edit it. **F9** builds Turbo Go while you stay in that file. **Ctrl+F9** runs the same command from its package directory, under Delve if any open file compiled into the command has breakpoints.

Before a build, Turbo Go checks open Go sources in the command and its dependency packages for external changes, then saves edits in those packages. Unsaved imports count. Automatic saves skip tests, names starting with a dot or underscore and unrelated packages. Use F2 or Save All for other files, including module and workspace files. A conflict or an unsaved edit to a dependency in the Go module cache stops the build. If a command disappears, select another one explicitly. **Ctrl+C** stops discovery, a build or a running job.

## Following errors and execution

On a failed build, select a diagnostic in Messages with ↑/↓ and press **Enter**. Turbo Go opens the file at the reported token or brings its existing window forward. **Ctrl+P, C, M** (Compile → Messages) recalls the last list and selection, even after switching targets. Relative paths still use the original build directory. Use ←/→ to read long messages. If a file or position is unavailable, choose another row or press Esc.

From source, press **Alt+F7** for the previous error or **Alt+F8** for the next. For the keyboard menu route, press **Ctrl+P**, **C** for Compile, then **V** or **N**. A failed build selects Messages. Open Live Problems with **Ctrl+K, P** or Messages with **Ctrl+P, C, M** to choose a list, then return to source. Each list remembers its own selection.

The status line shows the list, row number and whether the jump wrapped. Turbo Go skips unusable locations and leaves you in place if none are available. Live Problems follows the selected diagnostic as the list changes. If you fix it, Next Error visits the row that took its place and Previous Error visits the row before it. **Esc** cancels a pending file lookup.

Press **Ctrl+K, T** or **Ctrl+F8** to toggle breakpoints on executable lines in the command and its imported packages. **Ctrl+F9** starts debugging from any source window. Breakpoints in other commands, tests and files excluded by build constraints stay in their windows. If Delve rejects a breakpoint, execution stops before the program runs. Press Enter on the message, clear the breakpoint with Ctrl+F8, choose an executable line and run again.

A pause expands the source above Locals. **●** marks a breakpoint, **▶** marks the execution line and **▶●** shows both. **F7** steps into a call, **F8** steps over it and **Ctrl+F9** continues. A stop in an open file uses that buffer. Other files, including standard-library code, appear temporarily as read-only source. They leave the window list and recent files unchanged. You can still step, continue or stop if source is unavailable.

**Ctrl+C** stops debugging and returns to the window that started the run. After normal completion, Esc leaves the User Screen. After a failure, Esc leaves Messages. Both return to the same workspace and target.

### Entering program input

**Ctrl+F9** opens the User Screen when a program starts or continues, even before it prints. Edit the bottom line with arrows, Home, End, Backspace and Delete. Ctrl+U clears it. Paste inserts text without submitting it and drops control characters, including newlines. **Enter** sends a line and echoes it into the output. **Ctrl+D** on an empty line closes input while the program keeps running. **Ctrl+C** stops it.

If a clipboard read fails, is interrupted or yields no usable input, the User Screen keeps your draft and adds only the characters you typed while waiting. Queued Enter and Ctrl+D have no effect. Check the draft before pressing Enter again, especially if Turbo Go used an internal copy.

A breakpoint returns you to source and Locals. When F7 or F8 waits for input, press **Alt+F5** to type. The draft survives a pause in the same run. After Stop, or after leaving the finished User Screen with Esc, you return to the original editor position.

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

The development binary uses the Go SDK on PATH. Run `make integration` to install the pinned Delve and gopls binaries locally. Turbo Go looks for gopls alongside `tgo`. No plugins are required.

Run `make fmt` to format source and `make check` to verify the build, formatting, imports, vet, lint and race tests.

## Contributing

Read the [contribution guide](docs/CONTRIBUTING.md) for package boundaries, verification steps and PR review. The [project kickoff](docs/KICKOFF.md) explains the keyboard-first design. Coding agents should start with `AGENTS.md` at the repository root.

## Building the distribution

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

Source is read-only during jobs. The User Screen keeps the last 64 KiB of output and submitted lines. Input is line based. Programs that require a raw terminal need a separate terminal. F9 checks compilation using a temporary output file. Use File → New Program for a standalone module. Running the initial scratch buffer prompts for a new module directory and keeps your edits. If you return to an unnamed draft after selecting a target, Build and Run use that target and leave the draft untouched. Watches and user-selectable themes are future work.
