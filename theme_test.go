package repl

import (
	"context"
	"image/color"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

var (
	yellow = color.RGBA{255, 255, 0, 255}
	black  = color.RGBA{0, 0, 0, 255}
)

func TestNoThemeLeavesTheTerminalsColours(t *testing.T) {
	x := show(t, 40, 6, "hello\n")
	v := x.r.View()
	if v.ForegroundColor != nil || v.BackgroundColor != nil || v.Cursor.Color != nil {
		t.Errorf("colours set without a theme: %v %v %v", v.ForegroundColor, v.BackgroundColor, v.Cursor.Color)
	}
}

func TestThemeColoursTheScreenAndCursors(t *testing.T) {
	x := newHarness(t, 40, 6, WithTheme(Theme{
		Text:         yellow,
		Background:   black,
		InputCursor:  &CursorStyle{Color: yellow, Shape: tea.CursorBar},
		OutputCursor: &CursorStyle{Color: black, Shape: tea.CursorBlock, Blink: true},
	}))
	v := x.r.View()
	if v.ForegroundColor != color.Color(yellow) || v.BackgroundColor != color.Color(black) {
		t.Errorf("screen = %v on %v", v.ForegroundColor, v.BackgroundColor)
	}
	if c := v.Cursor; c.Color != color.Color(yellow) || c.Shape != tea.CursorBar || c.Blink {
		t.Errorf("input cursor = %+v", *c)
	}
	x.toOutput()
	if c := x.r.View().Cursor; c.Color != color.Color(black) || c.Shape != tea.CursorBlock || !c.Blink {
		t.Errorf("output cursor = %+v", *c)
	}
}

func TestThemeSelectionColours(t *testing.T) {
	x := newHarness(t, 40, 6, WithTheme(Theme{SelectionText: black, SelectionBackground: yellow}))
	io.WriteString(x.r.Output(), "\x1b[31mred\x1b[0m plain\n")
	x.flush()
	x.drag(1, 0, 5, 0)
	got := x.r.View().Content
	for _, want := range []string{"38;2;0;0;0", "48;2;255;255;0", "\x1b[39;49m"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	if got := x.rows()[0]; got != "red plain" {
		t.Errorf("row = %q", got)
	}
	if got := x.copied(); got != "ed pl" {
		t.Errorf("copied %q", got)
	}
}

// With no colour at all a coloured highlight would not be seen.
func TestSelectionIsReversedWithoutColour(t *testing.T) {
	x := newHarness(t, 40, 6, WithTheme(Theme{SelectionBackground: yellow}))
	x.send(tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	io.WriteString(x.r.Output(), "hello\n")
	x.flush()
	x.drag(0, 0, 4, 0)
	if got := x.marked(); got != "hello" {
		t.Errorf("marked %q", got)
	}
}

func TestPlainRemovesColoursAndKeepsOtherStyles(t *testing.T) {
	const text = "\x1b[1;31mbold\x1b[0m \x1b[38;5;200;4munder\x1b[0m \x1b[48;2;1;2;3mbg\x1b[m \x1b[38:2::1:2:3;7mrev\x1b[m \x1b[92mhi\x1b[m\n"
	x := newHarness(t, 60, 6, WithPrompt("\x1b[32m> \x1b[0m"), WithTheme(Theme{Plain: true}))
	io.WriteString(x.r.Output(), text)
	x.flush()
	got := x.r.View().Content
	for _, gone := range []string{"31", "32m", "38", "48", "92"} {
		if strings.Contains(got, gone) {
			t.Errorf("colour %q is left in %q", gone, got)
		}
	}
	for _, kept := range []string{"\x1b[1mbold", "\x1b[4munder", "\x1b[7mrev"} {
		if !strings.Contains(got, kept) {
			t.Errorf("no %q in %q", kept, got)
		}
	}
	x.r.SetTheme(Theme{})
	if got := x.r.View().Content; !strings.Contains(got, "31") || !strings.Contains(got, "32m") {
		t.Errorf("colours did not come back: %q", got)
	}
}

func TestSetThemeFromACommand(t *testing.T) {
	x := newHarness(t, 40, 6)
	x.r.Line(func(_ context.Context, s *Session, _ string) error {
		s.SetTheme(Theme{Text: yellow})
		return nil
	})
	x.typ("theme")
	x.enter()
	x.pump(x.idle)
	if got := x.r.View().ForegroundColor; got != color.Color(yellow) {
		t.Errorf("text colour = %v", got)
	}
}
