package repl

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// recorder is a registry whose verbs and line handler note what they were given.
type recorder struct {
	g     *Registry
	got   []string
	out   strings.Builder
	s     *Session
	lines LineHandler
}

func newRecorder(prefix string) *recorder {
	x := &recorder{g: NewRegistry(prefix)}
	note := func(name string) VerbHandler {
		return func(_ context.Context, _ *Session, args []string) error {
			x.got = append(x.got, fmt.Sprintf("%s %q", name, args))
			return nil
		}
	}
	x.g.Add(Verb{Name: "model", Args: "[NAME]", Help: "choose a model", Detail: "With no NAME the models are listed.", Run: note("model")})
	x.g.Add(Verb{Name: "ask", Args: "QUESTION", Help: "ask", Raw: true, Run: note("ask")})
	x.lines = func(_ context.Context, _ *Session, line string) error {
		x.got = append(x.got, fmt.Sprintf("line %q", line))
		return nil
	}
	x.s = NewSession(context.Background(), &x.out)
	return x
}

func (x *recorder) enter(line string) error {
	return x.g.Handler(x.lines)(context.Background(), x.s, line)
}

func (x *recorder) script(text string) error {
	return x.g.Script(context.Background(), x.s, strings.NewReader(text), x.lines, parens)
}

// parens is a completeness check: every "(" has its ")".
func parens(line string) bool { return strings.Count(line, "(") <= strings.Count(line, ")") }

func TestVerbsAndLines(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"/model", `model []`},
		{"/model qwen3", `model ["qwen3"]`},
		{"  /model a  b\tc", `model ["a" "b" "c"]`},
		{`/model "a b" 'c "d"' e""f ""`, `model ["a b" "c \"d\"" "ef" ""]`},
		{`/model C:\new $x *.go`, `model ["C:\\new" "$x" "*.go"]`},
		{"/ask what's  in \"the\" log?", `ask ["what's  in \"the\" log?"]`},
		{"/ask one\ntwo", `ask ["one\ntwo"]`},
		{"/ask   ", `ask []`},
		{"why?", `line "why?"`},
		{"  indented", `line "  indented"`},
		{"", `line ""`},
		{"//etc/hosts has two", `line "/etc/hosts has two"`},
		{"  //model", `line "  /model"`},
	} {
		x := newRecorder("/")
		if err := x.enter(c.in); err != nil {
			t.Errorf("%q: %v", c.in, err)
		}
		if !slices.Equal(x.got, []string{c.want}) {
			t.Errorf("%q: got %q, want %q", c.in, x.got, c.want)
		}
	}
}

func TestAnotherPrefix(t *testing.T) {
	x := newRecorder(`\`)
	x.enter(`\model a`)
	x.enter("/model")
	x.enter(`\\model`)
	want := []string{`model ["a"]`, `line "/model"`, `line "\\model"`}
	if !slices.Equal(x.got, want) {
		t.Errorf("got %q", x.got)
	}
}

func TestUsageErrorsReachNoHandler(t *testing.T) {
	for _, in := range []string{"/nope", "/", "/ model", "/Model", `/model "a`, "/model what's", "/help nope", "/help a b"} {
		x := newRecorder("/")
		err := x.enter(in)
		if ExitCode(err) != 2 {
			t.Errorf("%q: %v, code %d", in, err, ExitCode(err))
		}
		if len(x.got) != 0 {
			t.Errorf("%q: got %q", in, x.got)
		}
	}
}

func TestExitCodes(t *testing.T) {
	plain := errors.New("broken")
	coded := WithExitCode(66, plain)
	for _, c := range []struct {
		err  error
		code int
	}{{nil, 0}, {plain, 70}, {coded, 66}, {fmt.Errorf("wrapped: %w", coded), 66}} {
		if got := ExitCode(c.err); got != c.code {
			t.Errorf("%v: %d, want %d", c.err, got, c.code)
		}
	}
	if coded.Error() != "broken" || !errors.Is(coded, plain) {
		t.Errorf("coded: %v", coded)
	}
	if WithExitCode(66, nil) != nil {
		t.Error("a nil error got a code")
	}
}

func TestDoTakesSplitArguments(t *testing.T) {
	x := newRecorder("/")
	x.g.Do(context.Background(), x.s, "model", []string{"a b", `c"`})
	x.g.Do(context.Background(), x.s, "ask", []string{"what's", "in  here"})
	x.g.Do(context.Background(), x.s, "ask", nil)
	want := []string{`model ["a b" "c\""]`, `ask ["what's in  here"]`, `ask []`}
	if !slices.Equal(x.got, want) {
		t.Errorf("got %q", x.got)
	}
	if err := x.g.Do(context.Background(), x.s, "nope", nil); ExitCode(err) != 2 {
		t.Errorf("unknown: %v", err)
	}
}

func TestHelp(t *testing.T) {
	x := newRecorder("/")
	if err := x.enter("/help"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/help [NAME]", "/model [NAME]", "choose a model", "/ask QUESTION"} {
		if !strings.Contains(x.out.String(), want) {
			t.Errorf("help lacks %q:\n%s", want, x.out.String())
		}
	}
	x.out.Reset()
	x.enter("/help model")
	if out := x.out.String(); !strings.Contains(out, "With no NAME") || strings.Contains(out, "/ask") {
		t.Errorf("help model:\n%s", out)
	}
}

func TestHelpCanBeReplacedAndRemoved(t *testing.T) {
	x := newRecorder("/")
	x.g.Add(Verb{Name: "help", Run: func(_ context.Context, s *Session, _ []string) error {
		fmt.Fprint(s, "mine")
		return nil
	}})
	x.enter("/help")
	if x.out.String() != "mine" {
		t.Errorf("out %q", x.out.String())
	}
	x.g.Add(Verb{Name: "help"})
	if err := x.enter("/help"); ExitCode(err) != 2 {
		t.Errorf("removed help: %v", err)
	}
}

func TestVerbLinesAreComplete(t *testing.T) {
	complete := NewRegistry("/").Complete(parens)
	for line, want := range map[string]bool{"/load notes(1": true, "(a": false, "(a)": true, "//(a": false} {
		if complete(line) != want {
			t.Errorf("%q: %v", line, !want)
		}
	}
	if !NewRegistry("/").Complete(nil)("(a") {
		t.Error("with no function a line is incomplete")
	}
}

func TestScript(t *testing.T) {
	x := newRecorder("/")
	err := x.script("/model a\r\n\n   \nwhy (is\n\nit) so?\n/ask (1\n//x")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`model ["a"]`, `line "why (is\n\nit) so?"`, `ask ["(1"]`, `line "/x"`}
	if !slices.Equal(x.got, want) {
		t.Errorf("got %q", x.got)
	}
}

func TestScriptStopsAtTheFirstFailure(t *testing.T) {
	x := newRecorder("/")
	err := x.script("/model a\n/nope\n/model b\n")
	if ExitCode(err) != 2 || !strings.HasPrefix(err.Error(), "line 2: ") {
		t.Errorf("%v, code %d", err, ExitCode(err))
	}
	if !slices.Equal(x.got, []string{`model ["a"]`}) {
		t.Errorf("got %q", x.got)
	}
}

func TestScriptEndingInsideAnInput(t *testing.T) {
	x := newRecorder("/")
	err := x.script("ok\n(never\nclosed\n")
	if ExitCode(err) != 65 || !strings.HasPrefix(err.Error(), "line 2: ") {
		t.Errorf("%v, code %d", err, ExitCode(err))
	}
	if !slices.Equal(x.got, []string{`line "ok"`}) {
		t.Errorf("got %q", x.got)
	}
}

func TestQuitEndsAScript(t *testing.T) {
	x := newRecorder("/")
	x.g.Add(Verb{Name: "quit", Run: func(_ context.Context, s *Session, _ []string) error {
		s.Quit()
		return nil
	}})
	if err := x.script("a\n/quit\nb\n"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(x.got, []string{`line "a"`}) {
		t.Errorf("got %q", x.got)
	}
}

func TestScriptPanicAndCancel(t *testing.T) {
	x := newRecorder("/")
	x.g.Add(Verb{Name: "boom", Run: func(context.Context, *Session, []string) error { panic("boom") }})
	if err := x.script("/boom\na\n"); ExitCode(err) != 70 || !strings.Contains(err.Error(), "panic: boom") {
		t.Errorf("panic: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := x.g.Script(ctx, x.s, strings.NewReader("a\n"), x.lines, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
	if len(x.got) != 0 {
		t.Errorf("got %q", x.got)
	}
}

func TestSessionWithoutAScreen(t *testing.T) {
	var out strings.Builder
	ctx, cancel := context.WithCancel(context.Background())
	s := NewSession(ctx, &out)
	s.SetPrompt("x")
	s.SetTheme(Theme{})
	s.Bind("f2", Quit)
	s.Unbind("f2")
	if n, err := s.Write([]byte("a\x1b[31mb\n")); n != 8 || err != nil {
		t.Errorf("write: %d, %v", n, err)
	}
	if err := s.Checkpoint(); err != nil {
		t.Errorf("checkpoint: %v", err)
	}
	cancel()
	if err := s.Checkpoint(); !errors.Is(err, context.Canceled) {
		t.Errorf("checkpoint after cancel: %v", err)
	}
	if out.String() != "a\x1b[31mb\n" {
		t.Errorf("out %q", out.String())
	}
}

func TestRegistryOnTheScreen(t *testing.T) {
	x := newHarness(t, 40, 12)
	g := NewRegistry("/")
	g.Add(Verb{Name: "echo", Run: func(_ context.Context, s *Session, args []string) error {
		fmt.Fprintf(s, "got %s\n", strings.Join(args, "+"))
		return nil
	}})
	x.r.Line(g.Handler(func(_ context.Context, s *Session, line string) error {
		fmt.Fprintf(s, "line %s\n", line)
		return nil
	}))
	x.r.Complete(g.Complete(parens))
	for _, c := range []struct{ in, want string }{
		{"/echo a (b", "got a+(b"}, {"hello", "line hello"}, {"/nope", "error: unknown command /nope"},
	} {
		x.typ(c.in)
		x.enter()
		x.pump(x.has(c.want))
		x.pump(x.idle)
	}
}
