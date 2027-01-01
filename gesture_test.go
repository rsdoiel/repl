package repl

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func (x *harness) press(col, row int, b tea.MouseButton, mod tea.KeyMod) tea.Cmd {
	cmd := x.send(tea.MouseClickMsg{X: col, Y: row, Button: b, Mod: mod})
	x.send(tea.MouseReleaseMsg{X: col, Y: row, Button: b, Mod: mod})
	return cmd
}

func (x *harness) middle(col, row int) { x.press(col, row, tea.MouseMiddle, 0) }

// words shows text with an action in place of Run that records what it gets.
func words(t *testing.T, w, h int, text string) (*harness, chan string) {
	x := newHarness(t, w, h)
	got := make(chan string, 10)
	x.r.Action("Run", func(_ context.Context, _ *Session, s string) error {
		got <- s
		return nil
	})
	io.WriteString(x.r.Output(), text)
	x.flush()
	return x, got
}

// ranWith is what Run was given, or "" if it was not run.
func ranWith(x *harness, got chan string) string {
	x.t.Helper()
	x.pump(func() bool { return !x.r.Busy() })
	select {
	case s := <-got:
		return s
	default:
		return ""
	}
}

func TestMiddleAndCtrlClickRunTheWord(t *testing.T) {
	for name, click := range map[string]func(*harness){
		"middle":     func(x *harness) { x.middle(6, 0) },
		"ctrl+click": func(x *harness) { x.press(6, 0, tea.MouseLeft, tea.ModCtrl) },
	} {
		t.Run(name, func(t *testing.T) {
			x, got := words(t, 40, 10, "see (main.go:4).")
			click(x)
			if s := ranWith(x, got); s != "main.go:4" {
				t.Errorf("ran %q", s)
			}
			if m := x.marked(); m != "" {
				t.Errorf("still marked %q", m)
			}
		})
	}
}

func TestClickOnNoWordRunsNothing(t *testing.T) {
	for name, at := range map[string][2]int{
		"space": {3, 0}, "past the end": {20, 0}, "empty row": {1, 5},
	} {
		t.Run(name, func(t *testing.T) {
			x, got := words(t, 40, 10, "see it")
			x.drag(0, 0, 2, 0) // a selection the click is outside
			x.middle(at[0], at[1])
			if s := ranWith(x, got); s != "" {
				t.Errorf("ran %q", s)
			}
		})
	}
}

func TestClickInsideTheSelectionRunsIt(t *testing.T) {
	x, got := words(t, 40, 10, "git log -3 now\nmore text here")
	x.drag(0, 0, 9, 0)
	x.middle(5, 0)
	if s := ranWith(x, got); s != "git log -3" {
		t.Errorf("ran %q", s)
	}
	x.drag(4, 0, 3, 1)
	x.press(30, 0, tea.MouseLeft, tea.ModCtrl) // past the end of a selected line
	if s := ranWith(x, got); s != "log -3 now\nmore" {
		t.Errorf("ran %q", s)
	}
}

func TestClickOutsideTheSelectionRunsTheWord(t *testing.T) {
	x, got := words(t, 40, 10, "git log -3 now")
	x.drag(0, 0, 6, 0)
	x.middle(12, 0)
	if s := ranWith(x, got); s != "now" {
		t.Errorf("ran %q", s)
	}
}

func TestClickOnAWrappedWordRunsAllOfIt(t *testing.T) {
	x, got := words(t, 10, 10, "abc defghijklmno p")
	x.middle(1, 1)
	if s := ranWith(x, got); s != "defghijklmno" {
		t.Errorf("ran %q", s)
	}
}

func TestClickDuringACommandKeepsTheWordSelected(t *testing.T) {
	x, got := words(t, 40, 10, "see it\n")
	release := make(chan struct{})
	x.r.Line(func(context.Context, *Session, string) error { <-release; return nil })
	x.typ("go")
	x.enter()
	x.middle(1, 0)
	if x.marked() != "see" {
		t.Errorf("marked %q", x.marked())
	}
	close(release)
	if s := ranWith(x, got); s != "" {
		t.Errorf("ran %q", s)
	}
}

func TestGesturesAreRebound(t *testing.T) {
	x, got := words(t, 40, 10, "see it")
	x.r.Unbind("middle")
	x.r.Bind("alt+click", RunWord)
	x.r.BindIn(Output, "right-click", RunWord)
	x.middle(1, 0)
	if s := ranWith(x, got); s != "" {
		t.Errorf("unbound middle ran %q", s)
	}
	x.press(1, 0, tea.MouseLeft, tea.ModAlt)
	if s := ranWith(x, got); s != "see" {
		t.Errorf("alt+click ran %q", s)
	}
	x.press(4, 0, tea.MouseRight, 0)
	if s := ranWith(x, got); s != "it" {
		t.Errorf("right click ran %q", s)
	}
}

func TestRightArrowIsNotARightClick(t *testing.T) {
	x, got := words(t, 40, 10, "see it")
	x.r.Bind("right-click", RunWord)
	x.key(tea.KeyTab, tea.ModShift)
	x.key(tea.KeyRight, 0)
	if s := ranWith(x, got); s != "" {
		t.Errorf("ran %q", s)
	}
}

func TestUnboundCtrlClickIsAnOrdinaryClick(t *testing.T) {
	x, got := words(t, 40, 10, "see it")
	x.r.Unbind("ctrl+click")
	x.press(4, 0, tea.MouseLeft, tea.ModCtrl)
	if c := x.r.out.cursorPoint(); ranWith(x, got) != "" || c.off != 4 {
		t.Errorf("cursor at %d", c.off)
	}
}

func TestGesturesIgnoreTheInputLine(t *testing.T) {
	x, got := words(t, 40, 10, "see it")
	x.typ("word")
	x.middle(3, 9)
	if s := ranWith(x, got); s != "" {
		t.Errorf("ran %q", s)
	}
}

func TestDoubleClick(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after time.Duration
		col   int
		move  bool
		want  string
	}{
		{"quick", 100 * time.Millisecond, 5, false, "it"},
		{"slow", time.Second, 5, false, ""},
		{"elsewhere", 100 * time.Millisecond, 1, false, ""},
		{"after a drag", 100 * time.Millisecond, 5, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, got := words(t, 40, 10, "see it")
			x.r.Bind("double", RunWord)
			clock := time.Unix(0, 0)
			x.r.now = func() time.Time { return clock }
			x.click(5, 0)
			if tc.move {
				x.motion(8, 0)
			}
			x.release(5, 0)
			clock = clock.Add(tc.after)
			x.press(tc.col, 0, tea.MouseLeft, 0)
			if s := ranWith(x, got); s != tc.want {
				t.Errorf("ran %q, want %q", s, tc.want)
			}
		})
	}
}

func TestATripleClickIsOneDoubleClick(t *testing.T) {
	x, got := words(t, 40, 10, "see it")
	x.r.Bind("double", RunWord)
	for range 3 {
		x.press(1, 0, tea.MouseLeft, 0)
		x.pump(func() bool { return !x.r.Busy() })
	}
	if len(got) != 1 {
		t.Errorf("ran %d times", len(got))
	}
}

func TestRunWordFromAKey(t *testing.T) {
	x, got := words(t, 40, 10, "see it now")
	x.r.Bind("f5", RunWord)
	x.drag(0, 0, 5, 0)
	x.key(tea.KeyF5, 0)
	if s := ranWith(x, got); s != "see it" {
		t.Errorf("with a selection ran %q", s)
	}
	x.click(8, 0)
	x.release(8, 0)
	x.key(tea.KeyF5, 0)
	if s := ranWith(x, got); s != "now" {
		t.Errorf("at the cursor ran %q", s)
	}
	x.key(tea.KeyTab, tea.ModShift)
	x.key(tea.KeyF5, 0)
	if s := ranWith(x, got); s != "" {
		t.Errorf("from the input line ran %q", s)
	}
}

func TestGestureRunShowsTheWord(t *testing.T) {
	x := show(t, 40, 10, "say /help\n")
	x.middle(6, 0)
	if !strings.Contains(x.screen(), "> /help") {
		t.Errorf("screen:\n%s", x.screen())
	}
}

func TestClickOnNoWordIgnoresTheCursorWord(t *testing.T) {
	x, got := words(t, 40, 10, "see it")
	x.click(1, 0)
	x.release(1, 0) // the output cursor is on "see"
	x.middle(20, 0)
	if s := ranWith(x, got); s != "" {
		t.Errorf("ran %q", s)
	}
}

func TestGesturesLeaveTheFocus(t *testing.T) {
	x, got := words(t, 40, 10, "see it")
	x.r.Unbind("ctrl+click")
	x.r.Bind("ctrl+click", RunWord)
	for name, click := range map[string]func(){
		"middle":         func() { x.middle(1, 0) },
		"ctrl+click":     func() { x.press(1, 0, tea.MouseLeft, tea.ModCtrl) },
		"unbound right":  func() { x.press(1, 0, tea.MouseRight, 0) },
		"ctrl+middle":    func() { x.press(1, 0, tea.MouseMiddle, tea.ModCtrl) },
		"on blank space": func() { x.middle(20, 0) },
	} {
		for _, focus := range []Viewer{x.r.in, x.r.out} {
			x.r.setFocus(focus)
			click()
			ranWith(x, got)
			for len(got) > 0 {
				<-got
			}
			if x.r.focus != focus {
				t.Errorf("%s moved the focus", name)
			}
		}
	}
}

func TestLeftClicksStillTakeTheFocus(t *testing.T) {
	for name, mod := range map[string]tea.KeyMod{"plain": 0, "unbound alt": tea.ModAlt, "shift": tea.ModShift} {
		x, _ := words(t, 40, 10, "see it")
		x.press(1, 0, tea.MouseLeft, mod)
		if x.r.focus != Viewer(x.r.out) {
			t.Errorf("%s left click did not focus the output", name)
		}
	}
}
