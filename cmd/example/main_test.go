package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rsdoiel/repl"
)

func TestOptions(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"-h"}, 0, "EXIT STATUS"}, {[]string{"--help"}, 0, "example"}, {[]string{"-help"}, 0, "example"},
		{[]string{"-v"}, 0, "example " + repl.Version}, {[]string{"--version"}, 0, "example"},
		{[]string{"-l"}, 0, "Redistribution"}, {[]string{"--license"}, 0, "Redistribution"},
		{[]string{"-nope"}, 2, ""}, {[]string{"extra"}, 2, ""},
	} {
		var out, errw bytes.Buffer
		code := run(context.Background(), c.args, &out, &errw)
		if code != c.code || !strings.Contains(out.String(), c.out) {
			t.Errorf("%v: exit %d, out %q, err %q", c.args, code, out.String(), errw.String())
		}
		if code != 0 && (!strings.HasPrefix(errw.String(), "example: ") || strings.Count(errw.String(), "\n") != 1) {
			t.Errorf("%v: error output %q", c.args, errw.String())
		}
	}
}

// screen is the Repl's view as plain text.
func screen(r *repl.Repl) string { return ansi.Strip(r.View().Content) }

// settle passes on what the running command wrote until it has returned.
func settle(r *repl.Repl) {
	for r.Busy() {
		r.Update(r.Init()())
	}
}

// enter types line and presses Enter.
func enter(r *repl.Repl, line string) {
	r.Update(tea.PasteMsg{Content: line})
	r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	settle(r)
}

// find is the cell where text first shows.
func find(t *testing.T, r *repl.Repl, text string) (col, row int) {
	t.Helper()
	for row, line := range strings.Split(screen(r), "\n") {
		if i := strings.Index(line, text); i >= 0 {
			return ansi.StringWidth(line[:i]), row
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, screen(r))
	return 0, 0
}

func click(r *repl.Repl, col, row int) {
	r.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft})
	r.Update(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft})
}

func newScreen(t *testing.T) *repl.Repl {
	r := example()
	t.Cleanup(r.Close)
	r.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
	return r
}

func TestLine(t *testing.T) {
	r := newScreen(t)
	enter(r, "hello there")
	if !strings.Contains(screen(r), "you typed: hello there") {
		t.Errorf("screen:\n%s", screen(r))
	}
}

func TestCountAction(t *testing.T) {
	r := newScreen(t)
	enter(r, "naïve")
	col, row := find(t, r, "naïve")
	click(r, col, row)
	click(r, col, row)
	col, row = find(t, r, "[Count]")
	click(r, col+1, row)
	settle(r)
	if !strings.Contains(screen(r), `"naïve" is 5 characters`) {
		t.Errorf("screen:\n%s", screen(r))
	}
}
