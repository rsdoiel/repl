// repldemo is a small REPL for trying the repl module in a terminal.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/rsdoiel/repl"
)

const (
	appName = "repldemo"
	usage   = `Usage: repldemo [-h|--help] [-v|--version] [-l|--license]

A small REPL for trying the repl module. Type "/help" once it is running.

Standard input that is not a terminal is run as a script, without the screen:

  printf '/count 3\\nhello\\n' | repldemo

EXIT STATUS
  0 success, 2 bad command line or command, 65 a script that ends inside an
  input, 66 a theme file could not be read, 70 any other failure, 74 the
  terminal or the script could not be read or written. A program run by /run
  gives its own code.
`
	banner = `repldemo. Type "/help" for the commands, Ctrl+D on an empty line to quit.`
	keys   = `  Shift+Tab   move between the input line and the output
  PgUp, PgDn  scroll
  drag        select output and show the action bar
  double      click a word to show the action bar
  middle      click a word to run it (or Ctrl+click)
  Space       show the action bar, with the output focused
  arrows      move the cursor in the output; with Shift, select
  Home, End   oldest and newest output (Ctrl+A, Ctrl+E: the row)
  Enter       copy the selection, with the output focused
  Ctrl+Y      paste what was copied
  Ctrl+G      a key bound by this program
  Esc         pause or resume
  Ctrl+C      copy the selection, else cancel
  Ctrl+\      abort`
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, in io.Reader, out, errw io.Writer) int {
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var showHelp, showVersion, showLicense bool
	for _, o := range []struct {
		p           *bool
		short, long string
	}{{&showHelp, "h", "help"}, {&showVersion, "v", "version"}, {&showLicense, "l", "license"}} {
		fs.BoolVar(o.p, o.short, false, "")
		fs.BoolVar(o.p, o.long, false, "")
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
	case !isTerminal(in):
		if err := script(ctx, in, out); err != nil {
			fmt.Fprintf(errw, "%s: %v\n", appName, err)
			return repl.ExitCode(err)
		}
	default:
		if err := show(ctx); err != nil {
			fmt.Fprintf(errw, "%s: %v\n", appName, err)
			return 74
		}
	}
	return 0
}

// isTerminal reports whether in is a terminal.
func isTerminal(in io.Reader) bool {
	f, ok := in.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(f.Fd())
}

// script runs the commands and lines of in, without the screen.
func script(ctx context.Context, in io.Reader, out io.Writer) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	reg := verbs(&keyLog{path: logName})
	return reg.Script(ctx, repl.NewSession(ctx, out), in, echo, nil)
}

// demo makes the REPL with its commands and one binding of its own.
func demo(l *keyLog) *repl.Repl {
	r := repl.New(repl.WithPrompt("demo> "))
	fmt.Fprintln(r.Output(), banner)
	r.Bind("ctrl+g", repl.Run(func(_ context.Context, s *repl.Session) error {
		_, err := fmt.Fprintf(s, "Ctrl+G at %s\n", time.Now().Format("15:04:05"))
		return err
	}))
	r.Action("Quote", func(_ context.Context, s *repl.Session, text string) error {
		_, err := fmt.Fprintf(s, "%q is %d bytes\n", text, len(text))
		return err
	})
	reg := verbs(l)
	r.Line(reg.Handler(echo))
	r.Complete(reg.Complete(nil))
	return r
}

// echo is the handler for the lines that are not commands.
func echo(_ context.Context, s *repl.Session, text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	_, err := fmt.Fprintln(s, text)
	return err
}

// verbs are the demo's commands. The same ones serve the screen and a script.
func verbs(l *keyLog) *repl.Registry {
	reg := repl.NewRegistry("/")
	reg.Add(repl.Verb{Name: "count", Args: "N", Help: "print N numbered lines, one every 200ms",
		Detail: "Try Esc to pause it and Ctrl+C to cancel it.",
		Run: func(ctx context.Context, s *repl.Session, args []string) error {
			var n int
			var err error
			if len(args) == 1 {
				n, err = strconv.Atoi(args[0])
			}
			if len(args) != 1 || err != nil {
				return usageError("/count N")
			}
			for i := 1; i <= n; i++ {
				fmt.Fprintln(s, i)
				if err := step(ctx, s, 200*time.Millisecond); err != nil {
					return err
				}
			}
			return nil
		}})
	reg.Add(repl.Verb{Name: "colors", Help: "print some colour",
		Run: func(_ context.Context, s *repl.Session, _ []string) error {
			for i := 31; i < 37; i++ {
				fmt.Fprintf(s, "\x1b[%dmcolour %d\x1b[0m ", i, i)
			}
			fmt.Fprintln(s)
			return nil
		}})
	reg.Add(repl.Verb{Name: "progress", Help: "redraw one line",
		Run: func(ctx context.Context, s *repl.Session, _ []string) error {
			for i := 0; i <= 100; i += 5 {
				fmt.Fprintf(s, "\r%3d%%", i)
				if err := step(ctx, s, 100*time.Millisecond); err != nil {
					return err
				}
			}
			fmt.Fprintln(s)
			return nil
		}})
	reg.Add(repl.Verb{Name: "stubborn", Help: "count for 10s, ignoring cancel (try abort)",
		Run: func(_ context.Context, s *repl.Session, _ []string) error {
			for i := 1; i <= 50; i++ {
				fmt.Fprintln(s, "still going", i)
				time.Sleep(200 * time.Millisecond)
			}
			return nil
		}})
	reg.Add(repl.Verb{Name: "run", Args: "PROG [ARG ...]", Help: "run a program",
		Detail: "Quotes keep words together: /run sh -c 'echo one; echo two'",
		Run: func(_ context.Context, s *repl.Session, args []string) error {
			if len(args) == 0 {
				return usageError("/run PROG [ARG ...]")
			}
			return s.Exec(exec.Command(args[0], args[1:]...))
		}})
	reg.Add(repl.Verb{Name: "say", Args: "TEXT", Help: "print the text exactly as typed", Raw: true,
		Run: func(_ context.Context, s *repl.Session, args []string) error {
			_, err := fmt.Fprintln(s, strings.Join(args, ""))
			return err
		}})
	reg.Add(repl.Verb{Name: "theme", Args: "NAME", Help: "default, yellow, light, plain or a .css file",
		Run: func(_ context.Context, s *repl.Session, args []string) error {
			if len(args) != 1 {
				return usageError(themeUsage)
			}
			t, err := theme(args[0])
			if err != nil {
				return err
			}
			s.SetTheme(t)
			return nil
		}})
	reg.Add(repl.Verb{Name: "keys", Help: "show the keys and mouse gestures",
		Run: func(_ context.Context, s *repl.Session, _ []string) error {
			_, err := fmt.Fprintln(s, keys)
			return err
		}})
	reg.Add(repl.Verb{Name: "log", Help: "start or stop recording keys and mouse in " + logName,
		Run: func(_ context.Context, s *repl.Session, _ []string) error {
			on, err := l.toggle()
			if err != nil {
				return err
			}
			if on {
				fmt.Fprintf(s, "logging keys and mouse to %s, including what you type; \"/log\" again to stop\n", l.path)
			} else {
				fmt.Fprintln(s, "logging stopped")
			}
			return nil
		}})
	reg.Add(repl.Verb{Name: "quit", Help: "leave",
		Run: func(_ context.Context, s *repl.Session, _ []string) error {
			s.Quit()
			return nil
		}})
	return reg
}

// usageError is the error for a command typed wrongly.
func usageError(usage string) error {
	return repl.WithExitCode(2, errors.New("usage: "+usage))
}

const themeUsage = "/theme default|yellow|light|plain|FILE.css"

// themes are samples of what a Theme can do, not tested for any kind of
// vision.
var themes = map[string]repl.Theme{
	"default": {},
	"yellow":  contrast("#ffff00", "#000000"),
	"light":   contrast("#000000", "#ffffff"),
	"plain":   {Plain: true},
}

// theme is a sample by name, or one read from a CSS file.
func theme(name string) (repl.Theme, error) {
	if t, ok := themes[name]; ok {
		return t, nil
	}
	if !strings.HasSuffix(name, ".css") {
		return repl.Theme{}, usageError(themeUsage)
	}
	css, err := os.ReadFile(name)
	if err != nil {
		return repl.Theme{}, repl.WithExitCode(66, err)
	}
	return repl.ParseTheme(string(css))
}

// contrast is a theme of two colours, with block cursors.
func contrast(text, background string) repl.Theme {
	fg, bg := ansi.XParseColor(text), ansi.XParseColor(background)
	return repl.Theme{
		Text: fg, Background: bg,
		SelectionText: bg, SelectionBackground: fg,
		InputCursor:  &repl.CursorStyle{Color: fg, Shape: tea.CursorBlock, Blink: true},
		OutputCursor: &repl.CursorStyle{Color: fg, Shape: tea.CursorUnderline},
		Plain:        true,
	}
}

// step is one step of long work: a place to pause, then a wait.
func step(ctx context.Context, s *repl.Session, d time.Duration) error {
	if err := s.Checkpoint(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
