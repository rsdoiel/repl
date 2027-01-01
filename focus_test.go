package repl

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// focused is the name of the viewer that has the focus.
func (x *harness) focused() string {
	switch x.r.focus {
	case Viewer(x.r.in):
		return "input"
	case Viewer(x.r.out):
		return "output"
	}
	return "?"
}

func TestAButtonPutsTheFocusBack(t *testing.T) {
	cases := []struct {
		name string
		// open shows the bar, starting from the focus the harness has.
		open    func(x *harness)
		fromOut bool
		want    string
	}{
		{"double click", func(x *harness) { x.double(6, 0) }, false, "input"},
		{"double click in the output", func(x *harness) { x.double(6, 0) }, true, "output"},
		{"drag", func(x *harness) { x.drag(0, 0, 3, 1) }, false, "input"},
		{"drag in the output", func(x *harness) { x.drag(0, 0, 3, 1) }, true, "output"},
		{"drag again with the bar open", func(x *harness) {
			x.drag(0, 1, 3, 1) // the bar goes below
			x.drag(0, 0, 3, 0)
		}, false, "input"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			x, _ := words(t, 40, 10, barText)
			if c.fromOut {
				x.r.focusNext()
			}
			c.open(x)
			x.button("Copy")
			if got := x.focused(); got != c.want {
				t.Errorf("focus on %s, want %s", got, c.want)
			}
		})
	}
}

// A bar opened by a gesture that does not move the focus leaves it there.
func TestAButtonAfterARightClickKeepsTheFocus(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.double(6, 0)
	x.press(20, 5, tea.MouseLeft, 0) // off the bar: closes it, focus on the output
	x.r.focusNext()
	x.r.BindIn(Output, gestureRight, ShowActions)
	x.press(6, 0, tea.MouseRight, 0)
	x.button("Copy")
	if got := x.focused(); got != "input" {
		t.Errorf("focus on %s, want input", got)
	}
}

// A button that cannot be pressed leaves the focus and the bar alone.
func TestADisabledButtonLeavesTheFocus(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.double(6, 0)
	x.r.job = &job{}
	x.button("Run")
	if got := x.focused(); got != "output" || !x.open() {
		t.Errorf("focus on %s, open %v", got, x.open())
	}
	x.r.job = nil
}

// Enter presses a button the same way a click does.
func TestEnterOnAButtonPutsTheFocusBack(t *testing.T) {
	x, got := words(t, 40, 10, barText)
	x.double(6, 0)
	x.key(tea.KeyRight, 0)
	x.key(tea.KeyEnter, 0)
	ranWith(x, got)
	if got := x.focused(); got != "input" {
		t.Errorf("focus on %s, want input", got)
	}
}
