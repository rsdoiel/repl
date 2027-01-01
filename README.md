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
and the mouse wheel scrolls; those two cannot be rebound yet. There is no
way yet to cancel a running command, and no line history or completion.

## Build and test

```
go test ./...
```

## License

See [LICENSE](LICENSE).
