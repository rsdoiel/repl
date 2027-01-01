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
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rsdoiel/repl"
)

const (
	appName = "repldemo"
	usage   = `Usage: repldemo [-h|--help] [-v|--version] [-l|--license]

A small REPL for trying the repl module. Type "help" once it is running.

EXIT STATUS
  0 success, 2 bad command line, 74 the terminal could not be read or written
`
	banner = `repldemo. Type "help" for the commands, Ctrl+D on an empty line to quit.`
	help   = `  help        this text
  count N     print N numbered lines, one every 200ms
  colors      print some colour
  progress    redraw one line
  stubborn    count for 10s, ignoring cancel (try abort)
  run PROG    run a program, such as: run ping -c 5 localhost
  log         start or stop recording keys and mouse in repldemo.log
  theme NAME  default, yellow, light, plain or a .css file
  quit        leave
  anything else is printed back

  Shift+Tab   move between the input line and the output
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
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, out, errw io.Writer) int {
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
	default:
		if err := show(ctx); err != nil {
			fmt.Fprintf(errw, "%s: %v\n", appName, err)
			return 74
		}
	}
	return 0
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
	r.Line(func(ctx context.Context, s *repl.Session, text string) error {
		if strings.TrimSpace(text) != "log" {
			return line(ctx, s, text)
		}
		on, err := l.toggle()
		if err != nil {
			return err
		}
		if on {
			fmt.Fprintf(s, "logging keys and mouse to %s, including what you type; \"log\" again to stop\n", l.path)
		} else {
			fmt.Fprintln(s, "logging stopped")
		}
		return nil
	})
	return r
}

func line(ctx context.Context, s *repl.Session, text string) error {
	verb, rest, _ := strings.Cut(strings.TrimSpace(text), " ")
	switch verb {
	case "":
	case "help":
		fmt.Fprintln(s, help)
	case "theme":
		t, err := theme(rest)
		if err != nil {
			return err
		}
		s.SetTheme(t)
	case "quit":
		s.Quit()
	case "colors":
		for i := 31; i < 37; i++ {
			fmt.Fprintf(s, "\x1b[%dmcolour %d\x1b[0m ", i, i)
		}
		fmt.Fprintln(s)
	case "progress":
		for i := 0; i <= 100; i += 5 {
			fmt.Fprintf(s, "\r%3d%%", i)
			if err := step(ctx, s, 100*time.Millisecond); err != nil {
				return err
			}
		}
		fmt.Fprintln(s)
	case "count":
		var n int
		if _, err := fmt.Sscan(rest, &n); err != nil {
			return errors.New("usage: count N")
		}
		for i := 1; i <= n; i++ {
			fmt.Fprintln(s, i)
			if err := step(ctx, s, 200*time.Millisecond); err != nil {
				return err
			}
		}
	case "stubborn":
		for i := 1; i <= 50; i++ {
			fmt.Fprintln(s, "still going", i)
			time.Sleep(200 * time.Millisecond)
		}
	case "run":
		args := strings.Fields(rest)
		if len(args) == 0 {
			return errors.New("usage: run PROG [ARG ...]")
		}
		return s.Exec(exec.Command(args[0], args[1:]...))
	default:
		fmt.Fprintln(s, text)
	}
	return nil
}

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
		return repl.Theme{}, errors.New("usage: theme default|yellow|light|plain|FILE.css")
	}
	css, err := os.ReadFile(name)
	if err != nil {
		return repl.Theme{}, err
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
