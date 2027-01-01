package repl

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// marked is the text the screen shows highlighted, rows joined with "|".
func (x *harness) marked() string {
	var out []string
	for _, row := range strings.Split(x.r.View().Content, "\n") {
		var b strings.Builder
		var state byte
		on := false
		for row != "" {
			seq, w, n, next := ansi.WcWidth.DecodeSequenceInString(row, state, nil)
			state, row = next, row[n:]
			switch {
			case seq == "\x1b[7m":
				on = true
			case seq == "\x1b[27m" || seq == "\x1b[m":
				on = false
			case w > 0 && on:
				b.WriteString(seq)
			}
		}
		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}
	return strings.Join(out, "|")
}

func (x *harness) click(col, row int) {
	x.send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft})
}

func (x *harness) motion(col, row int) {
	x.send(tea.MouseMotionMsg{X: col, Y: row, Button: tea.MouseLeft})
}

func (x *harness) release(col, row int) {
	x.send(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft})
}

func (x *harness) drag(col, row, toCol, toRow int) {
	x.click(col, row)
	x.motion(toCol, toRow)
	x.release(toCol, toRow)
}

// show makes a Repl whose output is text.
func show(t *testing.T, w, h int, text string) *harness {
	x := newHarness(t, w, h)
	io.WriteString(x.r.Output(), text)
	x.flush()
	return x
}

// copied presses ctrl+c and returns what went to the terminal's clipboard.
func (x *harness) copied() string {
	cmd := x.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		return ""
	}
	return fmt.Sprint(cmd())
}

func TestDragSelects(t *testing.T) {
	for _, tc := range []struct {
		name, text           string
		width                int
		col, row, toC, toRow int
		want, marked         string
	}{
		{"in a line", "hello world\n", 40, 6, 0, 10, 0, "world", "world"},
		{"backwards", "hello world\n", 40, 10, 0, 6, 0, "world", "world"},
		{"two lines", "one\ntwo\n", 40, 1, 0, 1, 1, "ne\ntw", "ne|tw"},
		{"a wrapped line stays one line", "abcdefgh\n", 5, 3, 0, 1, 1, "defg", "de|fg"},
		{"from the second half of a wide character", "a漢字b\n", 40, 2, 0, 3, 0, "漢字", "漢字"},
		{"past the end of a row", "ab\ncd\n", 40, 1, 0, 30, 1, "b\ncd", "b|cd"},
		{"below the text", "ab\n", 40, 0, 0, 3, 3, "ab", "ab"},
		{"over colour", "\x1b[31mred\x1b[0m plain\n", 40, 1, 0, 5, 0, "ed pl", "ed pl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := show(t, tc.width, 6, tc.text)
			x.drag(tc.col, tc.row, tc.toC, tc.toRow)
			if got := x.marked(); got != tc.marked {
				t.Errorf("marked %q, want %q", got, tc.marked)
			}
			if got := x.copied(); got != tc.want {
				t.Errorf("copied %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHighlightKeepsTheTextAndItsColour(t *testing.T) {
	x := show(t, 40, 4, "\x1b[31mred text\x1b[0m\n")
	x.drag(1, 0, 2, 0)
	if got := x.rows()[0]; got != "red text" {
		t.Errorf("row = %q", got)
	}
	_, after, _ := strings.Cut(x.r.View().Content, "\x1b[27m")
	if !strings.HasPrefix(after, "\x1b[31m") {
		t.Errorf("colour is not restored after the highlight: %q", after)
	}
}

func TestClickAloneSelectsNothing(t *testing.T) {
	x := show(t, 40, 4, "hello\n")
	x.drag(0, 0, 3, 0)
	x.click(1, 0)
	x.release(1, 0)
	if got := x.marked(); got != "" {
		t.Errorf("marked %q", got)
	}
	if got := x.copied(); got != "" {
		t.Errorf("copied %q", got)
	}
}

func TestSelectionStaysOnItsTextWhenOutputArrivesAndOnResize(t *testing.T) {
	x := show(t, 40, 4, "one\ntwo\nthree\n")
	x.drag(0, 2, 4, 2) // "three"
	io.WriteString(x.r.Output(), "four\nfive\nsix\n")
	x.flush()
	if got := x.marked(); got != "three" {
		t.Errorf("after more output, marked %q", got)
	}
	x.send(tea.WindowSizeMsg{Width: 3, Height: 8})
	if got := x.marked(); got != "thr|ee" {
		t.Errorf("after resize, marked %q", got)
	}
}

func TestViewHeldDuringADragFollowsAgainAfterwards(t *testing.T) {
	x := show(t, 40, 4, "one\ntwo\nthree\n")
	x.click(0, 0)
	io.WriteString(x.r.Output(), "four\n")
	x.flush()
	x.release(0, 0) // selected nothing
	if got := x.rows()[2]; got != "four" {
		t.Errorf("view does not follow after a click: %q", got)
	}
}

func TestEvictedSelectionIsDropped(t *testing.T) {
	x := newHarness(t, 40, 4, WithScrollback(3))
	io.WriteString(x.r.Output(), "one\ntwo\nthree\n")
	x.flush()
	x.drag(0, 0, 2, 0)
	io.WriteString(x.r.Output(), "four\nfive\nsix\n")
	x.flush()
	if got := x.copied(); got != "" {
		t.Errorf("copied %q", got)
	}
}

func TestCtrlCCopiesThenCancels(t *testing.T) {
	x := newHarness(t, 40, 8)
	x.r.Line(func(ctx context.Context, s *Session, _ string) error {
		io.WriteString(s, "waiting\n")
		<-ctx.Done()
		return ctx.Err()
	})
	x.typ("go")
	x.enter()
	x.pump(x.has("waiting"))
	x.drag(0, 1, 6, 1)
	if got := x.copied(); got != "waiting" {
		t.Fatalf("copied %q", got)
	}
	if got := x.marked(); got != "" {
		t.Errorf("still marked %q", got)
	}
	if strings.Contains(x.screen(), "[cancelling]") {
		t.Fatal("copying cancelled the command")
	}
	x.key('c', tea.ModCtrl)
	x.pump(x.has("cancelled"))
}

func TestTypingAndSubmitDropTheSelection(t *testing.T) {
	x := show(t, 40, 6, "hello\n")
	x.drag(0, 0, 4, 0)
	x.click(0, 5) // back to the input line
	x.release(0, 5)
	if x.marked() != "" {
		t.Error("a click did not drop the selection")
	}
	x.key(tea.KeyTab, tea.ModShift)
	x.key(tea.KeyLeft, tea.ModShift)
	x.key(tea.KeyTab, tea.ModShift)
	x.typ("a")
	if x.marked() != "" {
		t.Error("typing did not drop the selection")
	}
	x.drag(0, 0, 4, 0)
	x.send(tea.PasteMsg{Content: "b"})
	if x.marked() != "" {
		t.Error("pasting did not drop the selection")
	}
	x.drag(0, 0, 4, 0)
	x.key(tea.KeyTab, tea.ModShift) // the drag moved the focus
	x.enter()
	if x.marked() != "" {
		t.Error("submit did not drop the selection")
	}
}

func TestPasteCopiedText(t *testing.T) {
	x := show(t, 40, 6, "hello\n")
	x.drag(0, 0, 4, 0)
	x.copied()
	x.click(0, 5)
	x.release(0, 5)
	x.key('y', tea.ModCtrl)
	if got := x.rows()[5]; got != "> hello" {
		t.Errorf("input row = %q", got)
	}
}

func TestKeyboardSelection(t *testing.T) {
	x := show(t, 40, 6, "one\nhello\n")
	x.key(tea.KeyTab, tea.ModShift)
	press := func(code rune, want string) {
		t.Helper()
		x.key(code, tea.ModShift)
		if got := x.marked(); got != want {
			t.Errorf("marked %q, want %q", got, want)
		}
	}
	press(tea.KeyLeft, "o")
	press(tea.KeyLeft, "lo")
	press(tea.KeyRight, "o")
	press(tea.KeyHome, "hello")
	press(tea.KeyUp, "one|hello")
	press(tea.KeyDown, "hello")
	press(tea.KeyEnd, "")
	press(tea.KeyLeft, "o")
	if got := x.copied(); got != "o" {
		t.Errorf("copied %q", got)
	}
}

func TestKeyboardSelectionScrollsToItsEnd(t *testing.T) {
	x := show(t, 40, 4, "a\nb\nc\nd\ne\n")
	x.key(tea.KeyTab, tea.ModShift)
	for range 4 {
		x.key(tea.KeyUp, tea.ModShift)
	}
	if got := x.rows()[0]; got != "a" {
		t.Errorf("top row = %q", got)
	}
}

// For where ctrl+c does not reach the program.
func TestEnterCopiesFromTheOutput(t *testing.T) {
	x := show(t, 40, 6, "hello\n")
	x.drag(0, 0, 4, 0) // leaves the focus on the output
	cmd := x.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || fmt.Sprint(cmd()) != "hello" {
		t.Fatal("enter did not copy")
	}
	if got := x.marked(); got != "" {
		t.Errorf("still marked %q", got)
	}
	if x.send(tea.KeyPressMsg{Code: tea.KeyEnter}) != nil {
		t.Error("enter with nothing selected did something")
	}
	x.key(tea.KeyTab, tea.ModShift)
	x.key('y', tea.ModCtrl)
	if got := x.rows()[5]; got != "> hello" {
		t.Errorf("input row = %q", got)
	}
}
