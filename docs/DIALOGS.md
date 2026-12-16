# Dialog inventory

[Issue #124](https://github.com/cliffom/turbo-go/issues/124) covers the modal layer. Use [the contribution guide](CONTRIBUTING.md#dialog-forms) for the implementation pattern. Find and Replace define the visual baseline. Compare the focus marker, action row, input boundaries and palette at 80×25 before testing compact layouts.

| Entry points | Form and interaction | Regression coverage in internal/ide |
| --- | --- | --- |
| Ctrl+J and Search menu | Go to Line shows the displayed source range and keeps invalid input editable. A changed source owner closes the dialog | TestGoToLineAvailability, TestNavigationDialogOwner, TestGoToLineValidation, TestCompactLineBounds, TestGoToLinePasteSeparators, TestActiveFrameAndListSurface |
| Ctrl+N, Ctrl+P, F, F, Ctrl+P, F, W | New Program, New File and Open Workspace accept paths. Workspace changes can lead to batch review | TestModalResizeRecovery, TestBatchReview, TestEntrySpacing |
| Ctrl+S, Ctrl+P, F, A, Ctrl+P, F, C, Save All and unnamed buffers during close | Save As and Save a Copy distinguish changing identity from writing a separate file | TestScratchSaveAll, TestSaveAsRespectsOpenPath, TestContextHelp, TestEntryFeedback |
| Build or Run on an unnamed starter | Save Program creates a module and resumes the pending command on success | TestScratchRun, TestModalResizeRecovery |
| Close, Close All, workspace changes and Exit | Unsaved changes reviews one file at a time. Pending discards wait for completion | TestBatchReview, TestExitReviewKeepsRunningDocument, TestLongDiscardNamesRemainDistinct, TestNestedSaveAsReturnsToReview, TestModalButtonRelease, TestDecisionHelpDocument |
| Ctrl+P, F, D with edits and Ctrl+S on mixed endings | Reload and line ending decisions default to Cancel. Copy opens a path field | TestDecisionDefaultAndReturn, TestModalDecisions, TestChooseLineEndings, packaged recovery |
| Ctrl+O | Open combines a path field and directory list. Ctrl+B browses a typed path. Ctrl+Y recalls destinations. Typing in the list selects a name. The selected path and available metadata appear below the list | TestOpenPathAndListOwnership, TestListMouseAndDisabledHints, TestBrowseAndDirectPath, TestOpenFormMouseAndPaste, TestPickerDoubleClick, TestDistinguishLongRows, TestThumbFollowsDrag, TestOpenFileInfo, TestOpenByteUnits, TestOpenFilenameGroups, TestOpenPathHistory, TestOpenListTyping, TestOpenBrowseHistory, TestOpenHistoryScroll |
| Ctrl+T and Ctrl+E | Quick Open filters a scan. Open Recent removes history with Delete and can enter Open | TestQueuedPickerSelection, TestRecentModuleWithoutRootSource, TestPathGroups |
| Ctrl+P, C, T and pending Build, Run, Arguments or Build As | Select Target marks the active command separately from the candidate. Choosing a command for Arguments or Build As opens the requested form | TestSelectTarget, TestPendingTargetNotice, TestTargetQueuedBoundaries, TestCancelImplicitSelectorRestoresView, TestArgumentForm, TestBuildAs |
| Ctrl+P, R, A | Arguments edits the current command’s session values. Enter confirms without launching. Esc leaves previous values intact | TestParseArguments, TestArgumentForm, TestProgramArguments |
| Ctrl+P, C, A | Build As proposes an executable name in the command directory. Replace Executable defaults to Cancel and returns to the original draft | TestBuildAs, packaged acceptance |
| Ctrl+P, D, L during a pause | Locals lists the current frame’s variables. Select a row and scroll long values with ←→. Stop or a changed frame closes the list and its help | TestPausedLocals, TestLocalsMouse, TestLocalsLifetime |
| Ctrl+D and Search menu | Bookmark list, digit selection, move and clear confirmation | TestBookmarkDialog, TestBookmarkRoutes |
| Ctrl+F and Ctrl+Q, A | Find and Replace have grouped options and separate query and replacement histories. Read-only Find limits scope to Current file | TestReadOnlyNavigation, TestReadOnlyControls, TestReadOnlySearchLifetime, TestHistoryDropdown, TestReplacementHistoryIntent, TestLongReplacementHistory, TestDoubleClickHistory, TestSearchFormFocus, TestSearchFormDraft, TestCompactReplaceButtonGap, TestActiveDialogMnemonics, TestReplaceIgnoresCtrlA, TestReplaceMnemonicScope, TestPreviousResultsMnemonic |
| Ctrl+Q, I then Tab, P for previous results or S in results | Find in Files resolves the root, scans, then shows navigable results. Cancel keeps earlier results | TestNewSearchSupersedesOpeningMatch, TestFindFiles, TestFindFilesHelpDuringScan, TestFindFilesChangedPath, TestResultTabCancelsNotice, TestCancelDuringRootLookup, TestPathGroups, TestLongFileQuery |
| Prompt on replace, Change All across files and All Remaining | Per-match review moves around source. The file preview counts in-memory edits before applying | TestReviewPlacement, TestReviewReplace, TestClippedReplacePreview, TestReplacementIntent, TestFoldedReplacementExample, TestReviewLongMatch, TestPreviewFileIdentity |
| Ctrl+P, ? in a dialog or Size/Move, ? in menus, then ? again | Contextual help and nested shortcuts scroll independently and restore focus | TestModalOverflowAndShadows, TestContextHelp, TestContextStop, TestContextHelpEndsWithPicker, TestDialogCloseBox, TestHelpOwnsFocus, TestCompactShortcutsFirstPage, TestShortcutPageFit |

See [dialog routes](../README.md#keyboard-reference) for Ctrl+P focus destinations. TestLocalNavigation checks every destination and nested help. Esc returns to navigation before returning to the draft.

TestNavigationQueuedInput covers Find and Go to Line across job transitions. TestNavigationMenuPress covers mouse releases after a build or pause changes. TestReadOnlyFindDestinationStop checks the compact Stop control. TestMissingSourceStatusAcrossViews checks the frame error after returning from User Screen.

## Other input layers

Messages, Problems, standalone Help and User Screen are views with their own selection, scroll or program input. They allow IDE commands and can sit behind a dialog. The inline Locals panel and source previews belong to the debugger or editor. Completion, documentation and diagnostic details are editor popups that permit editing or global shortcuts. Menus dispatch commands. Size/Move edits window geometry directly. Workspace loading blocks navigation while waiting for a worker and has no form controls. Keep these paths independent. See TestMouseModalOwnership, TestWorkspaceScreen and TestModalFocus. TestOverlayChrome checks the frame and scrollbar columns after drawing raised surfaces and shadows, including Problems at 108×48.

Use **Ctrl+P, C, L** to show a diagnostic list in a lower panel. Preview keeps focus in that list. Explain uses the contextual help form with a snapshot of the selected diagnostic. Check TestDiagnosticPanel, TestDiagnosticPreview, TestExplainMessages and TestExplainLiveProblems.

## Terminal evidence

Run the [packaged workflow](CONTRIBUTING.md#multi-file-acceptance-on-turbo-go-itself). Compare the local acceptance captures for line entry, Open, bookmarks, unsaved changes before and after Tab, mixed endings, Find, history, replacement review, file results and help. Open exercises a real mouse press and release at 132×43 after recovery from below minimum and 40×14. The packaged run also checks compact shortcuts and double-clicking a history entry to continue editing. Keep captures outside commits and redact local paths in reviews.
