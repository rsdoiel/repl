---
title: "repl: specification"
---

# repl: specification

This page says what `repl` does now and what a change to it must keep. It does
not describe planned work. Each requirement names its proof: a test in this
repository, or a person who checks it by reading.

## Terms

- **Repl** (`Repl`): the full screen program: two viewers, key bindings and the running command.
- **Viewer** (`Viewer`): a part of the screen that can have the focus: the output or the input line.
- **Command** (`Command`): something a key or gesture can be bound to; one that runs application code runs one at a time.
- **Session** (`Session`): what a handler writes to and controls the `Repl` through.
- **Line handler** (`LineHandler`): the function given each line the person submits.
- **Action** (`ActionHandler`): a named function given text picked from the output.
- **Gesture** (`gestureName`): a mouse click that has a name and can be bound like a key.
- **Action bar** (`actionBar`): the row of buttons, one for each action, beside a selection.
- **Verb** (`Verb`): a command with a name, typed after the application's prefix.
- **Registry** (`Registry`): the verbs of an application; it tells a verb line from any other line.
- **Verb line** (`parse`): a line whose first characters, leading spaces aside, are one prefix and not two.
- **Script** (`Registry.Script`): lines read from an `io.Reader` and run as if typed.
- **Theme** (`Theme`): the colours and cursor shapes of a `Repl`.

## Requirements

### Screen and output

- R-001: A `Repl` MUST use the alternate screen with the mouse reported, with the output viewer above a one row input line.
  Proof: test `TestScreenFillsTheWindow`
- R-002: The output MUST keep its own scrollback and MUST drop the oldest lines beyond the limit.
  Proof: test `TestScrollback`
  Proof: test `TestScrollbackLimit`
- R-003: Output MUST keep colour and style escape sequences and MUST NOT pass other escape sequences or control characters to the terminal.
  Proof: test `TestOutputText`
  Proof: test `TestStyleCarriesAcrossLinesAndStops`
- R-004: A carriage return followed by more text MUST start the unfinished line again.
  Proof: test `TestOutputText`
- R-005: A long line MUST be wrapped to the width of the window and MUST be wrapped again when the width changes.
  Proof: test `TestOutputText`
  Proof: test `TestResizeRewraps`

### Input and focus

- R-006: Enter on the input line MUST give the line to the `Line` handler and show it in the output.
  Proof: test `TestLineHandlerReceivesLineAndOutputIsShown`
- R-007: While a command runs, Enter MUST NOT start another and MUST keep the typed text.
  Proof: test `TestOneCommandAtATime`
- R-043: While the application says an input is not complete, Enter MUST add a newline at the cursor and MUST NOT send it.
  Proof: test `TestEnterContinuesAnIncompleteInput`
  Proof: test `TestContinuingInsertsAtTheCursor`
  Proof: test `TestIncompleteInputWhileACommandRuns`
- R-008: Pasted newlines MUST be kept in the input line.
  Proof: test `TestPasteKeepsNewlines`
- R-009: The focused viewer MUST get the keys: Shift+Tab or a left click moves the focus.
  Proof: test `TestFocus`
- R-010: Ctrl+D on an empty input line MUST quit and cancel the running command.
  Proof: test `TestCtrlDOnEmptyLineQuitsAndCancelsTheHandler`

### Commands and sessions

- R-011: An error or panic from a handler MUST be shown in the output.
  Proof: test `TestHandlerErrorAndPanicAreShown`
- R-012: Esc MUST pause the running command at its next `Session.Checkpoint`, and Esc again MUST resume it.
  Proof: test `TestPauseHoldsAtTheCheckpointAndResumes`
- R-013: Cancel MUST cancel the command's context and MUST keep its output.
  Proof: test `TestCancel`
- R-014: After an abort, what the command writes or asks for MUST be dropped and another command MUST be able to run.
  Proof: test `TestAbortDiscardsLaterOutput`
- R-015: Closing the `Repl` MUST release a paused command.
  Proof: test `TestCloseReleasesAPausedCommand`
- R-016: The writer from `Repl.Output` MUST work before any command has run.
  Proof: test `TestOutputWriterOutsideAHandler`
- R-017: A `Session` MUST accept writes from several goroutines.
  Proof: test `TestWritesFromManyGoroutines`

### Verbs and scripts

- R-045: A `Session` from `NewSession` MUST work without a screen: `Write` goes to its writer, `Checkpoint` reports only that the context is done, and `SetPrompt`, `SetTheme`, `Bind` and `Unbind` do nothing.
  Proof: test `TestSessionWithoutAScreen`
- R-046: Without a screen, `Session.Exec` MUST show the program's output and cancel MUST stop it.
  Proof: test `TestExecWithoutAScreen`
  Proof: test `TestExecWithoutAScreenIsCancelled`
- R-047: The handler from `Registry.Handler` MUST run a verb line as its verb and MUST give every other line to the line handler, with one prefix removed from a doubled one.
  Proof: test `TestVerbsAndLines`
  Proof: test `TestAnotherPrefix`
  Proof: test `TestRegistryOnTheScreen`
- R-048: Arguments MUST be split at spaces, with only single and double quotes, and a `Raw` verb MUST get what follows its name as one argument. `Registry.Do` MUST NOT split arguments again.
  Proof: test `TestVerbsAndLines`
  Proof: test `TestDoTakesSplitArguments`
- R-049: An unknown verb or an unclosed quote MUST be an error with exit code 2 and MUST NOT reach a handler.
  Proof: test `TestUsageErrorsReachNoHandler`
- R-050: `ExitCode` MUST give 0 for no error, the code of an error that has one, and otherwise 70.
  Proof: test `TestExitCodes`
- R-051: A `Registry` MUST have a `help` verb that the application can replace or remove.
  Proof: test `TestHelp`
  Proof: test `TestHelpCanBeReplacedAndRemoved`
- R-052: `Registry.Complete` MUST call every verb line complete and MUST ask the application about the others.
  Proof: test `TestVerbLinesAreComplete`
- R-053: `Registry.Script` MUST skip blank lines between inputs, MUST join lines while an input is not complete, and MUST stop at the first failure, at `Quit` or when its context is done.
  Proof: test `TestScript`
  Proof: test `TestScriptStopsAtTheFirstFailure`
  Proof: test `TestQuitEndsAScript`
  Proof: test `TestScriptPanicAndCancel`
- R-054: A script that ends inside an input MUST be an error with exit code 65.
  Proof: test `TestScriptEndingInsideAnInput`

### External programs

- R-044: A command that writes faster than the screen is drawn MUST be made to wait, and abort and close MUST release it. The writer from `Repl.Output` MUST NOT wait.
  Proof: test `TestHandlerFloodIsHeldBack`
  Proof: test `TestHandlerFloodGoesOnAsTheScreenDraws`
  Proof: test `TestCloseReleasesAFlood`
  Proof: test `TestOutputWriterNeverWaits`
- R-018: `Session.Exec` MUST show what the program writes to standard output and standard error.
  Proof: test `TestExecShowsOutput`
- R-019: Cancel MUST interrupt the program and the processes it started, and abort and close MUST kill them.
  Proof: test `TestExecCancelInterruptsTheGroup`
  Proof: test `TestExecAbortKillsTheGroup`
  Proof: test `TestExecCloseKillsTheGroup`
- R-020: A program that writes faster than the screen is drawn MUST be made to wait.
  Proof: test `TestExecFloodIsHeldBack`

### Key bindings

- R-021: An application MUST be able to remove, move and add key bindings.
  Proof: test `TestDefaultBindingCanBeRemoved`
  Proof: test `TestDefaultBindingCanBeMoved`
  Proof: test `TestApplicationCommandIsBoundUpdatedAndRemoved`
- R-022: A viewer's binding MUST win over a binding for every viewer.
  Proof: test `TestViewerBindingWinsOverGlobal`
- R-023: The input line MUST take a plain character as text, and a modified character bound for every viewer MUST run from either.
  Proof: test `TestPlainCharacters`
  Proof: test `TestModifiedCharactersWorkInEveryViewer`

### Selection and copy

- R-024: A left drag MUST select output, and a click alone MUST NOT select anything.
  Proof: test `TestDragSelects`
  Proof: test `TestClickAloneSelectsNothing`
- R-025: With the output focused a cursor MUST show, and it MUST look different from the input cursor.
  Proof: test `TestOutputCursorStartsAtTheEndOfTheNewestLine`
  Proof: test `TestTheTwoCursorsLookDifferent`
- R-026: Shift with the arrows, Home or End MUST select from the output cursor.
  Proof: test `TestKeyboardSelection`
  Proof: test `TestSelectionStartsAtTheCursor`
- R-027: Ctrl+C with text selected MUST copy it and drop the selection, and MUST NOT cancel the command.
  Proof: test `TestCtrlCCopiesThenCancels`
- R-028: Enter with the output focused MUST copy the selection, and Ctrl+Y MUST put the last copy in the input line.
  Proof: test `TestEnterCopiesFromTheOutput`
  Proof: test `TestPasteCopiedText`
- R-029: Typing or submitting MUST drop the selection.
  Proof: test `TestTypingAndSubmitDropTheSelection`
- R-030: A selection MUST stay on its text when output arrives or the window changes size.
  Proof: test `TestSelectionStaysOnItsTextWhenOutputArrivesAndOnResize`

### Actions and gestures

- R-031: The `Run` action MUST give its text to the `Line` handler, newlines kept, and show it as if typed.
  Proof: test `TestRunSendsTheTextToTheLineHandler`
  Proof: test `TestRunKeepsNewlines`
- R-032: A word MUST be the text between spaces, less surrounding brackets, quotes and trailing punctuation.
  Proof: test `TestWordIn`
- R-033: A middle click or Ctrl+click MUST run the selection when the pointer is inside it, and otherwise the word under the pointer.
  Proof: test `TestMiddleAndCtrlClickRunTheWord`
  Proof: test `TestClickInsideTheSelectionRunsIt`
  Proof: test `TestClickOutsideTheSelectionRunsTheWord`
- R-034: A middle or right click MUST NOT move the focus.
  Proof: test `TestGesturesLeaveTheFocus`
- R-035: A double click or releasing a drag MUST open the action bar.
  Proof: test `TestDoubleClickOpensTheBarBelowTheWord`
  Proof: test `TestADragOpensTheBarAndAClickDoesNot`
- R-036: Space with the output focused MUST open the action bar with a button highlighted.
  Proof: test `TestSpaceOpensTheBarWithRunHighlighted`
- R-037: While a command runs, only the built-in `Copy` action MUST work.
  Proof: test `TestActionsWaitForTheRunningCommandButCopyDoesNot`
  Proof: test `TestOnlyCopyWorksWhileACommandRuns`
- R-038: Pressing a bar button MUST put the focus back where it was before the bar opened.
  Proof: test `TestAButtonPutsTheFocusBack`
  Proof: test `TestEnterOnAButtonPutsTheFocusBack`

### Themes

- R-039: With no theme the terminal's own colours MUST be used.
  Proof: test `TestNoThemeLeavesTheTerminalsColours`
- R-040: `ParseTheme` MUST return an error, and no theme, for anything it does not know.
  Proof: test `TestParseThemeErrors`
- R-041: A `Plain` theme MUST remove colours and MUST keep other styles.
  Proof: test `TestPlainRemovesColoursAndKeepsOtherStyles`

### Platforms

- R-042: The module MUST build for Linux, macOS and Windows.
  Proof: review R. S. Doiel
