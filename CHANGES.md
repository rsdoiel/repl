# Change log

## v0.0.1, not yet released

First release. A module for full screen REPLs in a terminal, built on Bubble
Tea v2.

- An input line and scrolling output, with a `Line` handler for what is typed.
- Commands run in their own goroutine and can be paused, cancelled and aborted.
- `Session.Exec` runs an external program and shows what it writes.
- Keys and mouse gestures are rebindable.
- Selection and copy by mouse or keyboard.
- Themes, also readable as CSS.
- Actions, run from mouse gestures or an action bar.

Not yet included: history, completion, multi-line editing, asking for input
during a command and syntax highlighting. Tested on Linux only.
