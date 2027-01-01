# repl

A Go module for creating and running REPL interfaces in a terminal, with keyboard and mouse input

**Status: work in progress.** To add it to your project see
[INSTALL.md](INSTALL.md). What works: a full screen with an output viewer above an
input line, a handler for each line, key bindings, pause, cancel and abort,
themes, selecting and copying, and actions on words in the output. It has been
tried on Linux, not yet on macOS, Windows or a touch device.

```go
r := repl.New(repl.WithPrompt("> "))
r.Line(func(ctx context.Context, s *repl.Session, line string) error {
	fmt.Fprintf(s, "you typed %s\n", line)
	return nil
})
err := r.Run(ctx)
```

A new REPL has default key bindings, and the application can change or remove
any of them, or add its own:

```go
r.Bind("ctrl+q", repl.Quit)      // a built-in command
r.Unbind("ctrl+d")               // remove a default
r.Bind("ctrl+g", repl.Run(show)) // the application's own
```

By default Shift+Tab moves the focus between the viewers, PgUp and PgDn scroll
the output and Ctrl+D on an empty input line quits. A left click also moves the
focus and the mouse wheel scrolls. The left click, dragging and the wheel cannot
be rebound; other [mouse gestures](#mouse-gestures) can.

A command that writes faster than the screen is drawn is made to wait. Writes
through `Repl.Output` never wait, so a command that may write a lot should
write to its `Session`.

One command runs at a time; until it ends, keys bound with `repl.Run` do
nothing. While a command runs:

| Key | Command | Effect |
|-----|---------|--------|
| Esc | `repl.Pause` | waits at the next `Session.Checkpoint`; again to resume |
| Ctrl+C | `repl.CopyOrCancel` | with nothing selected, cancels the command's context; its output stays |
| Ctrl+\\ | `repl.Abort` | stops waiting and drops what it writes later |

A Go function that ignores cancel keeps running after an abort, beside the next
command, so what they share must be safe for that. The same applies to writes
through `Repl.Output`, which belong to no command and are never dropped.

`Session.Exec` runs an external program and shows its output. Cancel interrupts
it and abort kills it (on Windows cancel kills it too). Pause does not stop it.

## Input over more than one line

The application can say whether an input is whole:

```go
r.Complete(func(line string) bool {
	return !strings.HasSuffix(line, `\`)
})
```

While the answer is no, Enter puts a newline at the cursor and sends nothing.
The input stays on one row, where a newline shows as `⏎`.

## Commands, shells and scripts

A `Registry` holds named commands, called verbs. A verb is typed as a prefix
that the application chooses, then its name. Every other line goes to your line
handler, so the screen, a shell and a script share one small language.

```go
reg := repl.NewRegistry("/")
reg.Add(repl.Verb{Name: "greet", Args: "NAME", Help: "say hello",
	Run: func(_ context.Context, s *repl.Session, args []string) error {
		_, err := fmt.Fprintln(s, "hello", strings.Join(args, " "))
		return err
	}})

// on the screen
r.Line(reg.Handler(ask))
r.Complete(reg.Complete(nil))

// without a screen
s := repl.NewSession(ctx, os.Stdout)
err := reg.Do(ctx, s, "greet", []string{"you"}) // arguments from a shell
err = reg.Script(ctx, s, os.Stdin, ask, nil)    // a script
os.Exit(repl.ExitCode(err))
```

- Arguments are split at spaces. `'...'` and `"..."` keep words together; there
  are no backslash escapes, variables or wildcards.
- A `Raw` verb gets what follows its name as one argument, as typed.
- `//` sends the line handler a line that starts with `/`.
- `/help` lists the verbs. Replace or remove it with `Add`.
- A script stops at the first line that fails. Blank lines are skipped and there
  are no comments.
- `WithExitCode` gives an error an exit code; an unknown verb is 2.

## Colours and cursors

A `repl.Theme` sets the text and background colours, the selection colours, and
each cursor's colour, shape and blink. Anything left unset keeps the default.
`Plain` removes the colours that prompts and programs write, so that only the
theme's are seen. The application decides how its users choose a theme.

```go
r := repl.New(repl.WithTheme(repl.Theme{
	Text:       ansi.XParseColor("#ffff00"), // github.com/charmbracelet/x/ansi
	Background: ansi.XParseColor("#000000"),
}))
```

A theme can also be written in a small part of CSS and read with
`repl.ParseTheme`, so that people can change it without rebuilding the program:

```css
screen         { color: #ffff00; background-color: #000000; plain: true; }
::selection    { color: #000000; background-color: #ffff00; }
.input-cursor  { color: #ffff00; shape: block; blink: true; }
.output-cursor { shape: underline; }
```

Every selector takes `color`. `screen` and `::selection` take
`background-color`, `screen` also `plain`, and the cursors `shape` (`block`,
`underline` or `bar`) and `blink`. A colour is `#rgb`, `#rrggbb` or a CSS level
2 name such as `navy`. Anything else is an error that gives the line.

A command changes it with `s.SetTheme`. Type `theme yellow` in the demo to try
one. A program that puts a `Repl` inside its own Bubble Tea model must pass on
the view's `ForegroundColor` and `BackgroundColor`.

## Selecting and copying

Drag over the output to select, which also opens the
[action bar](#the-action-bar), or move the focus to it. A cursor appears at the
end of the newest line, a steady underline to tell it from the input line's
cursor; the arrows move it, remembering the column when moving up and
down. Home and End go to the oldest and newest output, Ctrl+A and Ctrl+E to the
start and end of the row. Shift with the arrows, Home or End selects. PgUp and
PgDn scroll by pages. Ctrl+C copies the selection and drops it; press it again
to cancel a running command. While the output has the focus, as it does after
a drag, Enter copies too, for where Ctrl+C does not reach the program. Ctrl+Y puts the last copy in the input line.

A copy is also sent to the terminal's clipboard (OSC 52). Some terminals, such
as LXTerminal, ignore that, and then the text can only be used in the REPL.
Holding Shift while dragging makes the terminal's own selection in most
terminals, LXTerminal among them. `repl` never sees it, so use the terminal's
copy and paste keys for that one.

The input line cannot be selected yet.

There is no line history or completion yet.

## Acting on output

Words in the output can be run, copied or given to the application's own
actions. A word is what lies between spaces, less surrounding brackets and
quotes and trailing `.` `,` `;` `:` `!` `?`. Paths, `file:line`, URLs, flags
and `/commands` stay whole, and so does a word that wraps onto the next row.

### Actions

`Run` and `Copy` are built in. `Run` shows the text in the output as if it had
been typed and sends it to the `Line` handler. `Copy` copies it. The
application adds its own with `Action`:

```go
r.Action("Open", func(ctx context.Context, s *repl.Session, text string) error {
	_, err := fmt.Fprintf(s, "opening %s\n", text)
	return err
})
```

An action is a command, like a line: it runs in its own goroutine and only one
runs at a time. Registering `Run` or `Copy` replaces what it does, and a nil
handler gives it back. A nil handler also removes an added action.

The text can be a selection over several lines, so an action, and the `Line`
handler through `Run`, must expect newlines.

### Mouse gestures

Gestures are bound like keys, by these names:

| Gesture | Default | Effect |
|---------|---------|--------|
| `middle` | `repl.RunWord` | runs the word |
| `ctrl+click` | `repl.RunWord` | runs the word |
| `double` | `repl.ShowActions` | opens the action bar |
| `right-click` | none | |
| `alt+click` | none | |

A gesture acts on the selection if the pointer is inside it, and otherwise on
the word under the pointer, which it selects first. The middle and right buttons
leave the focus where it was, as Ctrl+click and Alt+click do when bound, so
typing can carry on. A double click begins with a left click, so it moves the
focus to the output.

```go
r.Bind("right-click", repl.ShowActions)
r.Unbind("middle") // for a Line handler where a stray word would be costly
```

The terminal or desktop may keep some of these for itself; see
[Try it](#try-it) for how to find out.

### The action bar

The bar is a row of buttons, one for each action, below the selection or above
it when there is no room. It opens on releasing a drag, on a double click or
double tap, and on Space while the output has the focus (on the selection, or
the word at the output cursor).

Click a button, or move to it with Left and Right and press Enter. The focus
then goes back to where it was before the bar opened, so after a double click
from the input line you can carry on typing. A bar opened
by the mouse highlights nothing until Left or Right is pressed, so Enter still
copies. Esc closes the bar. Any other key, a click elsewhere or the wheel closes
it and then does what it usually does. A click beside or between the buttons, on
the rows the bar covers, only closes it.

While a command runs only the built-in `Copy` can be used, and the other buttons
are dimmed. A middle click or Ctrl+click then selects the word and does not run
it.

## Try it

[cmd/example](cmd/example/main.go) is the smallest useful program: a `Line`
handler and one action.

```
go run ./cmd/example
```

`repldemo` shows more of what the module does.

```
go run ./cmd/repldemo
```

Type `/help` for its commands, which are verbs of a `Registry`. It adds a sample
action, `Quote`. The same commands run from a script:

```
printf '/count 3\nhello\n' | go run ./cmd/repldemo
```

To see which key names reach a program, type `/log` in the demo, press the keys,
then read `repldemo.log`. The names are the ones `Bind` takes. A key that is
not there was taken by the terminal or the desktop. The log holds what you type.
See `cmd/repldemo/keylog.go` for how it wraps the `Repl`.

## Build and test

```
go test ./...
```

## License

BSD-3-Clause, copyright R. S. Doiel. See [LICENSE](LICENSE).
