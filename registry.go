package repl

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The exit codes the registry gives its own errors.
const (
	codeUsage    = 2
	codeData     = 65
	codeInternal = 70
	codeIO       = 74
)

const helpVerb = "help"

/** VerbHandler runs a verb. In a Repl it runs in its own goroutine, like a
 * LineHandler.
 *
 * Parameters:
 *   ctx (context.Context) — done when the verb is cancelled
 *   s (*Session) — where the verb writes
 *   args ([]string) — the words after the name; a Raw verb gets at most one,
 *     all that follows its name
 *
 * Returns:
 *   error — see ExitCode
 *
 * Example:
 *   var greet repl.VerbHandler = func(ctx context.Context, s *repl.Session, args []string) error {
 *       _, err := fmt.Fprintln(s, "hello", strings.Join(args, " "))
 *       return err
 *   }
 */
type VerbHandler func(ctx context.Context, s *Session, args []string) error

/** Verb is a command that has a name.
 *
 * Example:
 *   v := repl.Verb{Name: "ask", Args: "QUESTION", Help: "ask the model", Raw: true, Run: ask}
 */
type Verb struct {
	Name   string      // what is typed after the prefix, with no spaces
	Args   string      // the arguments as help shows them, such as "[NAME]"
	Help   string      // one line
	Detail string      // more, shown by "help NAME"
	Raw    bool        // take what follows the name as one argument, as typed
	Run    VerbHandler // the work
}

/** Registry holds the verbs of an application and tells a verb from any other
 * line. A verb is typed as the prefix and then its name. A doubled prefix
 * makes an ordinary line, with one prefix removed. Add the verbs before using
 * the Registry.
 *
 * Example:
 *   reg := repl.NewRegistry("/")
 *   reg.Add(repl.Verb{Name: "greet", Help: "say hello", Run: greet})
 *   r.Line(reg.Handler(ask))
 *   r.Complete(reg.Complete(nil))
 */
type Registry struct {
	prefix string
	names  []string // in the order added
	verbs  map[string]Verb
}

/** NewRegistry makes a Registry that has one verb, "help", which Add can
 * replace or remove. "help" lists the verbs, and "help NAME" tells about one.
 *
 * Parameters:
 *   prefix (string) — what starts a verb, such as "/"; not empty
 *
 * Returns:
 *   *Registry — ready for Add
 *
 * Example:
 *   reg := repl.NewRegistry("/")
 */
func NewRegistry(prefix string) *Registry {
	g := &Registry{prefix: prefix, verbs: map[string]Verb{}}
	g.Add(Verb{Name: helpVerb, Args: "[NAME]", Help: "list the commands, or tell about one", Run: g.help})
	return g
}

/** Add adds a verb, replacing any of the same name.
 *
 * Parameters:
 *   v (Verb) — an empty Name is ignored; a nil Run removes the verb
 *
 * Example:
 *   reg.Add(repl.Verb{Name: "help"}) // no help
 */
func (g *Registry) Add(v Verb) {
	if v.Name == "" {
		return
	}
	i := slices.Index(g.names, v.Name)
	if v.Run == nil {
		delete(g.verbs, v.Name)
		if i >= 0 {
			g.names = slices.Delete(g.names, i, i+1)
		}
		return
	}
	g.verbs[v.Name] = v
	if i < 0 {
		g.names = append(g.names, v.Name)
	}
}

// parse splits a line. For a verb line, verb is true and rest is what follows
// the prefix. Otherwise rest is the line, less one of a doubled prefix.
func (g *Registry) parse(line string) (rest string, verb bool) {
	text := strings.TrimLeftFunc(line, unicode.IsSpace)
	after, ok := strings.CutPrefix(text, g.prefix)
	switch {
	case !ok:
		return line, false
	case strings.HasPrefix(after, g.prefix):
		return line[:len(line)-len(text)] + after, false
	}
	return after, true
}

/** Handler wraps a line handler: verb lines run their verbs and the other
 * lines go to it. An unknown verb is an error with exit code 2 and does not
 * reach it.
 *
 * Parameters:
 *   line (LineHandler) — for the lines that are not verbs; nil ignores them
 *
 * Returns:
 *   LineHandler — for Repl.Line, or to call with a Session from NewSession
 *
 * Example:
 *   r.Line(reg.Handler(ask))
 */
func (g *Registry) Handler(line LineHandler) LineHandler {
	return func(ctx context.Context, s *Session, input string) error {
		rest, isVerb := g.parse(input)
		if !isVerb {
			if line == nil {
				return nil
			}
			return line(ctx, s, rest)
		}
		name, tail := rest, ""
		if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
			name, tail = rest[:i], strings.TrimLeftFunc(rest[i:], unicode.IsSpace)
		}
		v, err := g.verb(name)
		if err != nil {
			return err
		}
		var args []string
		switch {
		case !v.Raw:
			if args, err = split(tail); err != nil {
				return err
			}
		case tail != "":
			args = []string{tail}
		}
		return v.Run(ctx, s, args)
	}
}

/** Do runs a verb whose arguments are already split, as a shell's are. A Raw
 * verb gets them joined with spaces.
 *
 * Parameters:
 *   ctx (context.Context) — passed to the verb
 *   s (*Session) — where it writes
 *   name (string) — without the prefix
 *   args ([]string) — the arguments
 *
 * Returns:
 *   error — from the verb, or one with exit code 2 for an unknown name
 *
 * Example:
 *   s := repl.NewSession(ctx, os.Stdout)
 *   err := reg.Do(ctx, s, os.Args[1], os.Args[2:])
 *   os.Exit(repl.ExitCode(err))
 */
func (g *Registry) Do(ctx context.Context, s *Session, name string, args []string) error {
	v, err := g.verb(name)
	if err != nil {
		return err
	}
	if v.Raw && len(args) > 0 {
		args = []string{strings.Join(args, " ")}
	}
	return v.Run(ctx, s, args)
}

func (g *Registry) verb(name string) (Verb, error) {
	v, ok := g.verbs[name]
	if !ok {
		return v, WithExitCode(codeUsage, fmt.Errorf("unknown command %s%s", g.prefix, name))
	}
	return v, nil
}

/** Complete wraps a completeness function, as given to Repl.Complete: a verb
 * line is always complete and the other lines are asked of the function.
 *
 * Parameters:
 *   complete (func(string) bool) — nil means every line is complete
 *
 * Returns:
 *   func(string) bool — for Repl.Complete
 *
 * Example:
 *   r.Complete(reg.Complete(balanced))
 */
func (g *Registry) Complete(complete func(string) bool) func(string) bool {
	return func(line string) bool {
		rest, isVerb := g.parse(line)
		return isVerb || complete == nil || complete(rest)
	}
}

/** Script runs lines as if each had been typed, and stops at the first that
 * fails or after a verb calls Session.Quit. Blank lines are skipped, except
 * inside an input that is not complete. There are no comments.
 *
 * Parameters:
 *   ctx (context.Context) — ends the script
 *   s (*Session) — where it writes, usually from NewSession
 *   in (io.Reader) — the script
 *   line (LineHandler) — as given to Handler
 *   complete (func(string) bool) — as given to Complete
 *
 * Returns:
 *   error — "line N: ..." with the exit code of what failed; 65 if the script
 *     ends inside an input and 74 if it could not be read
 *
 * Example:
 *   s := repl.NewSession(ctx, os.Stdout)
 *   err := reg.Script(ctx, s, os.Stdin, ask, nil)
 *   os.Exit(repl.ExitCode(err))
 */
func (g *Registry) Script(ctx context.Context, s *Session, in io.Reader, line LineHandler, complete func(string) bool) error {
	run, whole := g.Handler(line), g.Complete(complete)
	r := bufio.NewReader(in)
	var input []string
	first := 0 // the line the input started on
	for n := 1; ; n++ {
		text, readErr := r.ReadString('\n')
		if readErr != nil && readErr != io.EOF {
			return WithExitCode(codeIO, fmt.Errorf("line %d: %w", n, readErr))
		}
		text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
		ended := readErr != nil && text == ""
		if !ended && (input != nil || strings.TrimSpace(text) != "") {
			if input == nil {
				first = n
			}
			input = append(input, text)
			if joined := strings.Join(input, "\n"); whole(joined) {
				input = nil
				err := ctx.Err()
				if err == nil {
					err = call(ctx, s, run, joined)
				}
				if err != nil {
					return fmt.Errorf("line %d: %w", first, err)
				}
				if s.quit.Load() {
					return nil
				}
			}
		}
		if readErr != nil {
			break
		}
	}
	if input != nil {
		return WithExitCode(codeData, fmt.Errorf("line %d: the input is not complete", first))
	}
	return nil
}

// call runs h and makes an error of its panic, as a Repl does.
func call(ctx context.Context, s *Session, h LineHandler, line string) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = panicError{p}
		}
	}()
	return h(ctx, s, line)
}

func (g *Registry) help(_ context.Context, s *Session, args []string) error {
	usage := func(v Verb) string { return strings.TrimSpace(g.prefix + v.Name + " " + v.Args) }
	switch len(args) {
	case 0:
		width := 0
		for _, name := range g.names {
			width = max(width, utf8.RuneCountInString(usage(g.verbs[name])))
		}
		for _, name := range g.names {
			v := g.verbs[name]
			fmt.Fprintf(s, "  %-*s  %s\n", width, usage(v), v.Help)
		}
	case 1:
		v, err := g.verb(args[0])
		if err != nil {
			return err
		}
		fmt.Fprintf(s, "%s\n  %s\n", usage(v), v.Help)
		if v.Detail != "" {
			fmt.Fprintf(s, "\n%s\n", strings.TrimRight(v.Detail, "\n"))
		}
	default:
		return WithExitCode(codeUsage, fmt.Errorf("usage: %s%s [NAME]", g.prefix, helpVerb))
	}
	return nil
}

// split makes words of text. Single and double quotes keep what they hold, and
// there are no escapes.
func split(text string) ([]string, error) {
	var (
		words []string
		word  strings.Builder
		in    bool // inside a word
		quote rune
	)
	for _, c := range text {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteRune(c)
			}
		case c == '"' || c == '\'':
			quote, in = c, true
		case unicode.IsSpace(c):
			if in {
				words = append(words, word.String())
				word.Reset()
				in = false
			}
		default:
			word.WriteRune(c)
			in = true
		}
	}
	if quote != 0 {
		return nil, WithExitCode(codeUsage, fmt.Errorf("no closing %c", quote))
	}
	if in {
		words = append(words, word.String())
	}
	return words, nil
}

type exitError struct {
	error
	code int
}

func (e exitError) ExitCode() int { return e.code }
func (e exitError) Unwrap() error { return e.error }

/** WithExitCode gives an error an exit code. The error reads the same and
 * still matches errors.Is and errors.As.
 *
 * Parameters:
 *   code (int) — what ExitCode reports
 *   err (error) — nil stays nil
 *
 * Returns:
 *   error — err with the code
 *
 * Example:
 *   return repl.WithExitCode(66, err)
 */
func WithExitCode(code int, err error) error {
	if err == nil {
		return nil
	}
	return exitError{err, code}
}

/** ExitCode is the exit code an error stands for. Any error with an
 * ExitCode() int method gives its own, as one from a program run by
 * Session.Exec does.
 *
 * Parameters:
 *   err (error) — from a verb, Do or Script
 *
 * Returns:
 *   int — 0 for nil, else the error's code, else 70
 *
 * Example:
 *   os.Exit(repl.ExitCode(err))
 */
func ExitCode(err error) int {
	var c interface{ ExitCode() int }
	switch {
	case err == nil:
		return 0
	case errors.As(err, &c) && c.ExitCode() > 0:
		return c.ExitCode()
	}
	return codeInternal
}
