# Installing repl

`repl` is a Go module, not a program, so there is nothing to install by itself.
You add it to your own project. It needs Go 1.27.5 or later.

In your project's directory, where `go.mod` is:

```shell
go get github.com/rsdoiel/repl
```

Then import it:

```go
import "github.com/rsdoiel/repl"
```

A small program that repeats each line typed:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/rsdoiel/repl"
)

func main() {
	r := repl.New(repl.WithPrompt("> "))
	r.Line(func(_ context.Context, s *repl.Session, line string) error {
		_, err := fmt.Fprintf(s, "you typed: %s\n", line)
		return err
	})
	if err := r.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

Press Ctrl+D on an empty line to quit.

To move to a newer release:

```shell
go get github.com/rsdoiel/repl@latest
```
