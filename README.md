# repl

A Go module for creating and running REPL interfaces in a terminal, with keyboard and mouse input

**Status: concept.** The first phase works: a full screen with an output
viewer above an input line, and a handler for each line.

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
the output and Ctrl+D on an empty input line quits. A click also moves the focus
and the mouse wheel scrolls; those two cannot be rebound yet.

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

Drag over the output to select, or move the focus to it. A cursor appears at the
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

## Try it

```
go run ./cmd/repldemo
```

To see which key names reach a program, type `log` in the demo, press the keys,
then read `repldemo.log`. The names are the ones `Bind` takes. A key that is
not there was taken by the terminal or the desktop. The log holds what you type.
See `cmd/repldemo/keylog.go` for how it wraps the `Repl`.

## Build and test

```
go test ./...
```

## License

See [LICENSE](LICENSE).
