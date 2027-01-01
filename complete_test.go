package repl

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// balanced says an input is complete when its parentheses are closed.
func balanced(s string) bool { return strings.Count(s, "(") <= strings.Count(s, ")") }

func completeHarness(t *testing.T) (*harness, *[]string) {
	x := newHarness(t, 40, 10)
	var got []string
	x.r.Line(func(_ context.Context, _ *Session, line string) error {
		got = append(got, line)
		return nil
	})
	x.r.Complete(balanced)
	return x, &got
}

func TestEnterContinuesAnIncompleteInput(t *testing.T) {
	x, got := completeHarness(t)
	x.typ("(f")
	x.enter()
	if x.r.Busy() || len(*got) != 0 {
		t.Fatalf("sent %q", *got)
	}
	if row := x.rows()[9]; !strings.Contains(row, "> (f⏎") {
		t.Errorf("input row = %q", row)
	}
	x.typ("1)")
	x.enter()
	x.pump(x.idle)
	if !slices.Equal(*got, []string{"(f\n1)"}) {
		t.Errorf("sent %q", *got)
	}
}

// The newline goes where the cursor is, as it would in an editor.
func TestContinuingInsertsAtTheCursor(t *testing.T) {
	x, got := completeHarness(t)
	x.typ("(ab")
	x.key(tea.KeyLeft, 0)
	x.enter()
	x.typ("))")
	x.key(tea.KeyEnd, 0)
	x.enter() // "(a\n))b" closes more than it opens
	x.pump(x.idle)
	if !slices.Equal(*got, []string{"(a\n))b"}) {
		t.Errorf("sent %q", *got)
	}
}

// While a command runs Enter leaves the input as it is.
func TestIncompleteInputWhileACommandRuns(t *testing.T) {
	x := newHarness(t, 40, 10)
	release := make(chan struct{})
	x.r.Line(func(context.Context, *Session, string) error { <-release; return nil })
	x.r.Complete(balanced)
	x.typ("one")
	x.enter()
	x.typ("(two")
	x.enter()
	if row := x.rows()[9]; !strings.Contains(row, "> (two") || strings.Contains(row, "⏎") {
		t.Errorf("input row = %q", row)
	}
	close(release)
	x.pump(x.idle)
}

// A nil function gives Enter back: every input is sent.
func TestCompleteNil(t *testing.T) {
	x, got := completeHarness(t)
	x.r.Complete(nil)
	x.typ("(f")
	x.enter()
	x.pump(x.idle)
	if !slices.Equal(*got, []string{"(f"}) {
		t.Errorf("sent %q", *got)
	}
}
