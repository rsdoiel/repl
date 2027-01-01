// example is the smallest useful program made with the repl module: a handler
// for each line and one action of its own. repldemo shows more.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/rsdoiel/repl"
)

const (
	appName = "example"
	usage   = `Usage: example [-h|--help] [-v|--version] [-l|--license]

The smallest useful program made with the repl module. It repeats each line
typed, and "quit" leaves. Double click a word and press Count.

EXIT STATUS
  0 success, 2 bad command line, 74 the terminal could not be read or written
`
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var showHelp, showVersion, showLicense bool
	for _, name := range []string{"h", "help"} {
		fs.BoolVar(&showHelp, name, false, "")
	}
	for _, name := range []string{"v", "version"} {
		fs.BoolVar(&showVersion, name, false, "")
	}
	for _, name := range []string{"l", "license"} {
		fs.BoolVar(&showLicense, name, false, "")
	}
	err := fs.Parse(args)
	switch {
	case err != nil:
		fmt.Fprintf(errw, "%s: %v\n", appName, err)
		return 2
	case fs.NArg() > 0:
		fmt.Fprintf(errw, "%s: unexpected argument %q\n", appName, fs.Arg(0))
		return 2
	case showHelp:
		fmt.Fprint(out, usage)
	case showVersion:
		fmt.Fprintf(out, "%s %s %s\n", appName, repl.Version, repl.ReleaseHash)
	case showLicense:
		fmt.Fprint(out, repl.LicenseText)
	default:
		if err := example().Run(ctx); err != nil {
			fmt.Fprintf(errw, "%s: %v\n", appName, err)
			return 74
		}
	}
	return 0
}

// example makes the REPL.
func example() *repl.Repl {
	r := repl.New(repl.WithPrompt("example> "))
	fmt.Fprintln(r.Output(), `Type a line, or double click a word. "quit" leaves.`)
	r.Line(func(_ context.Context, s *repl.Session, line string) error {
		if line == "quit" {
			s.Quit()
			return nil
		}
		_, err := fmt.Fprintf(s, "you typed: %s\n", line)
		return err
	})
	r.Action("Count", func(_ context.Context, s *repl.Session, text string) error {
		_, err := fmt.Fprintf(s, "%q is %d characters\n", text, utf8.RuneCountInString(text))
		return err
	})
	return r
}
