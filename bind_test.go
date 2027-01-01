package repl

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestDefaultBindingCanBeRemoved(t *testing.T) {
	x := newHarness(t, 40, 6)
	x.r.Unbind("ctrl+d")
	x.key('d', tea.ModCtrl)
	if x.r.closed() {
		t.Fatal("unbound ctrl+d quit")
	}
	x.r.UnbindIn(Input, "left")
	x.typ("ab")
	x.key(tea.KeyLeft, 0)
	x.typ("c")
	if got := x.rows()[5]; got != "> abc" {
		t.Errorf("input row = %q", got)
	}
}

func TestDefaultBindingCanBeMoved(t *testing.T) {
	x := newHarness(t, 40, 6)
	x.r.Unbind("shift+tab")
	x.r.Bind("f6", FocusNext)
	x.key(tea.KeyTab, tea.ModShift)
	if x.r.View().Cursor.Y != 5 {
		t.Fatal("shift+tab still moves the focus")
	}
	x.key(tea.KeyF6, 0)
	if x.r.View().Cursor.Y == 5 {
		t.Fatal("f6 did not move the focus")
	}
	x.r.Bind("ctrl+q", Quit)
	x.typ("ignored while the output is focused")
	x.key('q', tea.ModCtrl)
	if !x.quit {
		t.Error("ctrl+q did not quit")
	}
}

func say(text string) Command {
	return Run(func(_ context.Context, s *Session) error {
		_, err := s.Write([]byte(text + "\n"))
		return err
	})
}

func TestApplicationCommandIsBoundUpdatedAndRemoved(t *testing.T) {
	x := newHarness(t, 40, 10)
	press := func() {
		x.key('g', tea.ModCtrl)
		x.pump(x.idle)
	}
	x.r.Bind("ctrl+g", say("first"))
	press()
	x.pump(x.has("first"))
	x.r.Bind("ctrl+g", say("second"))
	press()
	x.pump(x.has("second"))
	x.r.Unbind("ctrl+g")
	x.r.Bind("ctrl+t", Run(func(context.Context, *Session) error { return errors.New("no") }))
	press()
	if x.r.Busy() {
		t.Error("unbound key ran a command")
	}
	x.key('t', tea.ModCtrl)
	x.pump(x.has("error: no"))
}

func TestViewerBindingWinsOverGlobal(t *testing.T) {
	x := newHarness(t, 40, 10)
	x.r.Bind("ctrl+g", say("global"))
	x.r.BindIn(Output, "ctrl+g", say("output"))
	x.key('g', tea.ModCtrl)
	x.pump(x.has("global"))
	x.pump(x.idle)
	x.key(tea.KeyTab, tea.ModShift)
	x.key('g', tea.ModCtrl)
	x.pump(x.has("output"))
}

// The input viewer takes plain characters as text, whatever is bound globally.
func TestPlainCharacters(t *testing.T) {
	x := newHarness(t, 40, 10)
	x.r.Bind("y", say("global y"))
	x.typ("y")
	if x.r.Busy() || x.rows()[9] != "> y" {
		t.Fatalf("y was not typed: %q", x.rows()[9])
	}
	x.key(tea.KeyTab, tea.ModShift)
	x.typ("y")
	x.pump(x.has("global y"))
	x.pump(x.idle)
	x.key(tea.KeyTab, tea.ModShift)
	x.r.BindIn(Input, "y", say("input y"))
	x.typ("y")
	x.pump(x.has("input y"))
}

func TestBindFromAHandler(t *testing.T) {
	x := newHarness(t, 40, 10)
	x.r.Line(func(_ context.Context, s *Session, line string) error {
		switch line {
		case "on":
			s.Bind("ctrl+g", say("bound"))
			s.BindIn(Input, "ctrl+t", say("input bound"))
		case "off":
			s.Unbind("ctrl+g")
			s.UnbindIn(Input, "ctrl+t")
		}
		return nil
	})
	line := func(text string) {
		x.typ(text)
		x.enter()
		x.pump(x.idle)
	}
	line("on")
	x.key('g', tea.ModCtrl)
	x.pump(x.has("bound"))
	x.pump(x.idle)
	x.key('t', tea.ModCtrl)
	x.pump(x.has("input bound"))
	x.pump(x.idle)
	line("off")
	x.key('g', tea.ModCtrl)
	x.key('t', tea.ModCtrl)
	if x.r.Busy() {
		t.Error("removed binding still runs")
	}
}

// A modified character is not text, so a global binding runs from either viewer.
func TestModifiedCharactersWorkInEveryViewer(t *testing.T) {
	for _, tc := range []struct {
		key string
		mod tea.KeyMod
	}{{"alt+x", tea.ModAlt}, {"super+x", tea.ModSuper}} {
		t.Run(tc.key, func(t *testing.T) {
			x := newHarness(t, 40, 10)
			ran := 0
			x.r.Bind(tc.key, Run(func(context.Context, *Session) error {
				ran++
				return nil
			}))
			press := func(want int) {
				x.key('x', tc.mod)
				x.pump(x.idle)
				if ran != want {
					t.Fatalf("ran %d times, want %d", ran, want)
				}
			}
			press(1) // input focused
			if got := x.rows()[9]; got != ">" && got != "> " {
				t.Errorf("input row = %q, want an empty line", got)
			}
			x.key(tea.KeyTab, tea.ModShift)
			press(2) // output focused
		})
	}
}
