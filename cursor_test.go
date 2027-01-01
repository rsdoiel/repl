package repl

import (
	"io"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// cursor is where the terminal cursor is, or -1,-1.
func (x *harness) cursor() [2]int {
	if c := x.r.View().Cursor; c != nil {
		return [2]int{c.X, c.Y}
	}
	return [2]int{-1, -1}
}

func (x *harness) at(t *testing.T, what string, col, row int) {
	t.Helper()
	if got := x.cursor(); got != [2]int{col, row} {
		t.Errorf("%s: cursor at %v, want [%d %d]", what, got, col, row)
	}
}

func (x *harness) toOutput() { x.key(tea.KeyTab, tea.ModShift) }

func TestOutputCursorStartsAtTheEndOfTheNewestLine(t *testing.T) {
	x := show(t, 40, 6, "one\nhello\n")
	x.at(t, "input", 2, 5)
	x.toOutput()
	x.at(t, "output", 5, 1)
	io.WriteString(x.r.Output(), "more\n")
	x.flush()
	x.at(t, "after more output", 4, 2)
}

func TestOutputCursorMoves(t *testing.T) {
	x := show(t, 40, 6, "one\nhello\n")
	x.toOutput()
	for _, step := range []struct {
		code     rune
		col, row int
		mod      tea.KeyMod
	}{
		{tea.KeyLeft, 4, 1, 0}, {tea.KeyRight, 5, 1, 0}, {'a', 0, 1, tea.ModCtrl}, {tea.KeyLeft, 3, 0, 0},
		{tea.KeyRight, 0, 1, 0}, {tea.KeyUp, 0, 0, 0}, {'e', 3, 0, tea.ModCtrl}, {tea.KeyDown, 3, 1, 0},
	} {
		x.key(step.code, step.mod)
		x.at(t, tea.Key{Code: step.code}.String(), step.col, step.row)
		if x.marked() != "" {
			t.Fatalf("moving selected %q", x.marked())
		}
	}
}

func TestSelectionStartsAtTheCursor(t *testing.T) {
	x := show(t, 40, 6, "one\nhello\n")
	x.toOutput()
	x.key(tea.KeyUp, 0)
	x.key('a', tea.ModCtrl)
	x.key(tea.KeyRight, tea.ModShift)
	x.key(tea.KeyRight, tea.ModShift)
	if got := x.marked(); got != "on" {
		t.Errorf("marked %q", got)
	}
	x.at(t, "the free end", 2, 0)
	x.key(tea.KeyRight, 0)
	if x.marked() != "" {
		t.Error("a plain arrow did not drop the selection")
	}
	x.at(t, "moved on from the free end", 3, 0)
}

func TestClickPlacesTheOutputCursor(t *testing.T) {
	x := show(t, 40, 6, "one\nhello\n")
	x.click(2, 1)
	x.release(2, 1)
	x.at(t, "click", 2, 1)
}

func TestOutputCursorScrollsTheViewAndStaysInIt(t *testing.T) {
	x := show(t, 40, 4, "a\nb\nc\nd\ne\n") // three rows of output
	x.toOutput()
	for range 4 {
		x.key(tea.KeyUp, 0)
	}
	if got := x.rows()[0]; got != "a" {
		t.Errorf("top row = %q", got)
	}
	x.at(t, "at the oldest line", 1, 0)
	x.key(tea.KeyPgDown, 0)
	x.at(t, "paged down", 1, 0)
	x.key(tea.KeyEnd, tea.ModCtrl)
	x.at(t, "ctrl+end", 1, 2)
	x.key(tea.KeyHome, tea.ModCtrl)
	x.at(t, "ctrl+home", 0, 0)
	if got := x.rows()[0]; got != "a" {
		t.Errorf("ctrl+home: top row = %q", got)
	}
}

func TestViewFollowsAgainOnLeavingTheOutput(t *testing.T) {
	x := show(t, 40, 4, "a\nb\nc\n")
	x.toOutput()
	x.key(tea.KeyUp, 0)
	io.WriteString(x.r.Output(), "d\n")
	x.flush()
	if got := x.rows()[2]; got != "c" {
		t.Errorf("view moved under the cursor: %q", got)
	}
	x.key(tea.KeyTab, tea.ModShift)
	if got := x.rows()[2]; got != "d" {
		t.Errorf("view does not follow again: %q", got)
	}
}

func TestEmptyOutputHasACursor(t *testing.T) {
	x := newHarness(t, 40, 4)
	x.toOutput()
	x.key(tea.KeyUp, 0)
	x.key(tea.KeyLeft, tea.ModShift)
	x.at(t, "empty", 0, 0)
}

func TestTheTwoCursorsLookDifferent(t *testing.T) {
	x := show(t, 40, 6, "hello\n")
	in := *x.r.View().Cursor
	x.toOutput()
	out := x.r.View().Cursor
	if in.Shape != tea.CursorBlock || !in.Blink {
		t.Errorf("input cursor = %+v", in)
	}
	if out.Shape != tea.CursorUnderline || out.Blink {
		t.Errorf("output cursor = %+v", *out)
	}
}

func TestHomeAndEndGoToTheEndsOfTheOutput(t *testing.T) {
	x := show(t, 40, 4, "first\nb\nc\nd\nlast one\n") // three rows of output
	x.toOutput()
	x.key(tea.KeyHome, 0)
	x.at(t, "home", 0, 0)
	if got := x.rows()[0]; got != "first" {
		t.Errorf("home: top row = %q", got)
	}
	x.key(tea.KeyEnd, 0)
	x.at(t, "end", 8, 2)
	io.WriteString(x.r.Output(), "more\n")
	x.flush()
	x.at(t, "end follows new output", 4, 2)
	x.key(tea.KeyHome, tea.ModShift)
	x.key(tea.KeyEnter, 0)
	if want := "first\nb\nc\nd\nlast one\nmore"; x.r.clip != want {
		t.Errorf("shift+home copied %q", x.r.clip)
	}
	x.key(tea.KeyHome, 0)
	x.key(tea.KeyEnd, tea.ModShift)
	x.key(tea.KeyEnter, 0)
	if want := "first\nb\nc\nd\nlast one\nmore"; x.r.clip != want {
		t.Errorf("shift+end copied %q", x.r.clip)
	}
}

func TestCtrlAAndCtrlEGoToTheEndsOfTheRow(t *testing.T) {
	x := show(t, 40, 6, "one\nhello\n")
	x.toOutput()
	x.key('a', tea.ModCtrl)
	x.at(t, "ctrl+a", 0, 1)
	x.key('e', tea.ModCtrl)
	x.at(t, "ctrl+e", 5, 1)
}

func TestCursorRemembersItsColumn(t *testing.T) {
	x := show(t, 40, 8, "a long line\nab\n\nanother long line\n")
	x.toOutput()
	x.key(tea.KeyHome, 0)
	for range 7 {
		x.key(tea.KeyRight, 0)
	}
	step := func(code rune, mod tea.KeyMod, col, row int) {
		t.Helper()
		x.key(code, mod)
		x.at(t, tea.Key{Code: code}.String(), col, row)
	}
	step(tea.KeyDown, 0, 2, 1)
	step(tea.KeyDown, 0, 0, 2)
	step(tea.KeyDown, 0, 7, 3)
	step(tea.KeyUp, 0, 0, 2)
	step(tea.KeyUp, tea.ModShift, 2, 1) // selecting remembers it too
	step(tea.KeyUp, 0, 7, 0)
	// Any other movement sets a new column.
	step(tea.KeyDown, 0, 2, 1)
	step(tea.KeyLeft, 0, 1, 1)
	step(tea.KeyUp, 0, 1, 0)
	// So does a click, even where the cursor already is.
	step(tea.KeyEnd, 0, 17, 3)
	step(tea.KeyUp, 0, 0, 2)
	x.click(0, 2)
	x.release(0, 2)
	step(tea.KeyUp, 0, 0, 1)
}
