package repl

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestWordIn(t *testing.T) {
	for _, tc := range []struct{ text, on, want string }{
		{"see (./cmd/repldemo/main.go:42), then /help.", "cmd", "./cmd/repldemo/main.go:42"},
		{"see (./cmd/repldemo/main.go:42), then /help.", "(", "./cmd/repldemo/main.go:42"},
		{"see (./cmd/repldemo/main.go:42), then /help.", "help", "/help"},
		{"see (./cmd/repldemo/main.go:42), then /help.", " then", ""},
		{"run --flag=1 now!", "flag", "--flag=1"},
		{"at https://en.wikipedia.org/wiki/Go_(game).", "wiki", "https://en.wikipedia.org/wiki/Go_(game)"},
		{"call f(x) twice", "f(", "f(x)"},
		{"call foo() twice", "foo", "foo()"},
		{"pick (a)/(b) here", "a", "(a)/(b)"},
		{"the [Run] button", "Run", "Run"},
		{`he said "hello".`, "hello", "hello"},
		{"(done.)", "done", "done"},
		{"<https://example.org>", "https", "https://example.org"},
		{`set --name="x"`, "name", `--name="x"`},
		{"don't stop", "don", "don't"},
		{"'quoted words'", "quoted", "quoted"},
		{"'quoted words'", "words", "words"},
		{"error: no", "error", "error"},
		{"wait ... then", "...", ""},
		{"\u201csmart\u201d quotes", "smart", "smart"},
		{"漢字です。 next", "字", "漢字です。"},
	} {
		off := strings.Index(tc.text, tc.on)
		from, to, ok := wordIn(tc.text, off)
		got := ""
		if ok {
			got = tc.text[from:to]
		}
		if got != tc.want {
			t.Errorf("wordIn(%q, on %q) = %q, want %q", tc.text, tc.on, got, tc.want)
		}
	}
	for _, off := range []int{-1, 3, 9} {
		if _, _, ok := wordIn("abc", off); ok {
			t.Errorf("a word at offset %d of %q", off, "abc")
		}
	}
}

// ran registers a Line handler that echoes what it is given.
func ran(x *harness) {
	x.r.Line(func(_ context.Context, s *Session, line string) error {
		_, err := fmt.Fprintf(s, "line %q\n", line)
		return err
	})
}

func TestRunSendsTheTextToTheLineHandler(t *testing.T) {
	x := newHarness(t, 40, 10)
	ran(x)
	x.typ("half typed")
	x.r.invoke("Run", "/help")
	x.pump(x.has(`line "/help"`))
	if !strings.Contains(x.screen(), "> /help") {
		t.Errorf("not shown as typed:\n%s", x.screen())
	}
	if !strings.Contains(x.input(), "half typed") {
		t.Errorf("input row = %q", x.input())
	}
}

func TestRunKeepsNewlines(t *testing.T) {
	x := newHarness(t, 40, 10)
	ran(x)
	x.r.invoke("Run", "a\nb")
	x.pump(x.has(`line "a\nb"`))
}

// given is an action that reports what it got.
func given(label string) ActionHandler {
	return func(_ context.Context, s *Session, text string) error {
		_, err := io.WriteString(s, label+" got "+text+"\n")
		return err
	}
}

func TestRegisteredActions(t *testing.T) {
	x := newHarness(t, 40, 10)
	x.r.Action("Open", given("open"))
	x.r.invoke("Open", "a.go")
	x.pump(x.has("open got a.go"))
	if strings.Contains(x.screen(), "> a.go") {
		t.Errorf("an added action echoed its text:\n%s", x.screen())
	}
}

func TestRunCanBeReplacedAndRestored(t *testing.T) {
	x := newHarness(t, 40, 10)
	ran(x)
	x.r.Action("Run", given("mine"))
	x.r.invoke("Run", "one")
	x.pump(x.has("mine got one"))
	if strings.Contains(x.screen(), "line") {
		t.Errorf("the Line handler ran too:\n%s", x.screen())
	}
	x.pump(func() bool { return !x.r.Busy() })
	x.r.Action("Run", nil)
	x.r.invoke("Run", "two")
	x.pump(x.has(`line "two"`))
}

func TestActionNames(t *testing.T) {
	x := newHarness(t, 40, 10)
	want := func(names ...string) {
		t.Helper()
		if got := x.r.actionNames(); !slices.Equal(got, names) {
			t.Errorf("names = %q, want %q", got, names)
		}
	}
	want("Run", "Copy")
	x.r.Action("Open", given("open"))
	x.r.Action("Explain", given("explain"))
	x.r.Action("Open", given("again"))
	x.r.Action("Run", given("mine"))
	x.r.Action("", given("nameless"))
	want("Run", "Copy", "Open", "Explain")
	x.r.Action("Open", nil)
	x.r.Action("Copy", nil)
	want("Run", "Copy", "Explain")
}

func TestActionsWaitForTheRunningCommandButCopyDoesNot(t *testing.T) {
	x := newHarness(t, 40, 10)
	release := make(chan struct{})
	x.r.Line(func(context.Context, *Session, string) error { <-release; return nil })
	x.r.Action("Open", given("open"))
	x.typ("go")
	x.enter()
	x.r.invoke("Open", "a.go")
	x.r.invoke("Run", "again")
	cmd := x.r.invoke("Copy", "kept")
	if cmd == nil || fmt.Sprint(cmd()) != "kept" || x.r.clip != "kept" {
		t.Errorf("Copy did not copy while busy, clip = %q", x.r.clip)
	}
	close(release)
	x.pump(func() bool { return !x.r.Busy() })
	if s := x.screen(); strings.Contains(s, "open got") || strings.Contains(s, "again") {
		t.Errorf("ran while busy:\n%s", s)
	}
}

func TestInvokeWithNoTextDoesNothing(t *testing.T) {
	x := newHarness(t, 40, 10)
	ran(x)
	for _, name := range []string{"Run", "Copy", "Missing"} {
		if cmd := x.r.invoke(name, ""); cmd != nil || x.r.Busy() {
			t.Errorf("%s did something", name)
		}
	}
	if x.r.invoke("Missing", "x") != nil || x.r.Busy() {
		t.Error("an unregistered action did something")
	}
}
