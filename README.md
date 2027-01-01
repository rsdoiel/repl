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
| Ctrl+C | `repl.Cancel` | cancels the command's context; its output stays |
| Ctrl+\\ | `repl.Abort` | stops waiting and drops what it writes later |

A Go function that ignores cancel keeps running after an abort, beside the next
command, so what they share must be safe for that. The same applies to writes
through `Repl.Output`, which belong to no command and are never dropped.

`Session.Exec` runs an external program and shows its output. Cancel interrupts
it and abort kills it (on Windows cancel kills it too). Pause does not stop it.

There is no line history or completion yet.

## Try it

```
go run ./cmd/repldemo
```

## Build and test

```
go test ./...
```

## License

See [LICENSE](LICENSE).
