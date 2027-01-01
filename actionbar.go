package repl

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	faintOn  = "\x1b[2m"
	faintOff = "\x1b[22m"
)

// actionBar is the row of buttons beside the selection. It is open while there
// is one and text is selected.
type actionBar struct {
	cur int // the highlighted button, or -1 for none
}

// button is where one action is on the bar, by its row in the bar and its
// column on the screen.
type button struct {
	name, label     string
	row, col, width int
}

// ShowActions opens the action bar on the selection (space in the output,
// double). From a key, with nothing selected and the output focused, it takes
// the word at the output cursor and highlights the first button.
var ShowActions = Command{func(r *Repl) tea.Cmd {
	if !r.pointing && !r.barShown() {
		r.back = r.focus
	}
	if !r.pointing && r.out.selectedText() == "" && r.focus == Viewer(r.out) && r.out.count() > 0 {
		r.out.selectWord(r.out.cursorPoint())
	}
	r.openBar(!r.pointing)
	return nil
}}

// openBar shows the bar if any text is selected. keyed highlights a button, so
// that Enter presses it.
func (r *Repl) openBar(keyed bool) {
	r.bar = nil
	if r.out.selectedText() == "" {
		return
	}
	r.bar = &actionBar{cur: -1}
	if keyed {
		r.moveBar(1)
	}
}

func (r *Repl) barShown() bool { return r.bar != nil && r.out.selectedText() != "" }

// enabled reports whether the action can be done now: all but the built-in Copy
// wait for the running command.
func (r *Repl) enabled(name string) bool {
	return r.job == nil || name == actionCopy && r.actions[actionCopy] == nil
}

// moveBar highlights the next button that can be pressed, n being 1 or -1.
func (r *Repl) moveBar(n int) {
	names := r.actionNames()
	i := r.bar.cur
	if i < 0 && n < 0 {
		i = len(names)
	}
	for range names {
		i = (i + n + len(names)) % len(names)
		if r.enabled(names[i]) {
			r.bar.cur = i
			return
		}
	}
}

// pressButton does a button's action on the selection, closes the bar and puts
// the focus back. One that cannot be done now leaves both as they are.
func (r *Repl) pressButton(name string) tea.Cmd {
	if !r.enabled(name) {
		return nil
	}
	r.bar = nil
	r.setFocus(r.back)
	return r.invoke(name, r.out.selectedText())
}

// barKey handles a key the open bar uses, and reports whether it did.
func (r *Repl) barKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "left":
		r.moveBar(-1)
	case "right":
		r.moveBar(1)
	case "enter":
		if r.bar.cur < 0 {
			return nil, false
		}
		return r.pressButton(r.actionNames()[r.bar.cur]), true
	case "esc":
		r.bar = nil
	default:
		return nil, false
	}
	return nil, true
}

// barClick handles a button press on the bar's rows, and reports whether it was
// on them. What the bar covers never gets the click.
func (r *Repl) barClick(msg tea.MouseClickMsg) (tea.Cmd, bool) {
	top, height, buttons := r.barLayout()
	if msg.Y < top || msg.Y >= top+height {
		return nil, false
	}
	if msg.Button == tea.MouseLeft && msg.Mod == 0 {
		for _, b := range buttons {
			if msg.Y == top+b.row && msg.X >= b.col && msg.X < b.col+b.width {
				return r.pressButton(b.name), true
			}
		}
	}
	r.bar = nil
	r.out.deselect()
	return nil, true
}

// barLayout places the open bar: the output row it starts on, how many rows it
// has and its buttons. It goes below the selection, or above it without room,
// and starts at the selection's column unless that would not fit.
func (r *Repl) barLayout() (top, height int, buttons []button) {
	v := r.out
	from, to, ok := v.selected()
	if !ok || v.width <= 0 || v.height <= 0 {
		return 0, 0, nil
	}
	x, row, widest := 0, 0, 0
	for _, name := range r.actionNames() {
		label := ansi.Truncate("["+name+"]", v.width, "…")
		w := v.method.StringWidth(label)
		if x > 0 && x+1+w > v.width {
			x, row = 0, row+1
		} else if x > 0 {
			x++
		}
		buttons = append(buttons, button{name, label, row, x, w})
		x += w
		widest = max(widest, x)
	}
	height = row + 1
	first, col := v.screenRow(from)
	last, _ := v.screenRow(point{to.line, max(to.off-1, 0)})
	top = last + 1
	if top+height > v.height {
		top = first - height
	}
	top = max(min(top, v.height-height), 0)
	shift := max(min(col, v.width-widest), 0)
	for i := range buttons {
		buttons[i].col += shift
	}
	return top, min(height, v.height-top), buttons
}

// withBar draws the open bar over the output.
func (r *Repl) withBar(output string) string {
	if !r.barShown() {
		return output
	}
	rows := strings.Split(output, "\n")
	top, height, buttons := r.barLayout()
	on, off := r.theme.selectionStyle(r.out.noColor)
	lines, ends := make([]strings.Builder, height), make([]int, height)
	for i, b := range buttons {
		if b.row >= height {
			break
		}
		label := b.label
		switch {
		case i == r.bar.cur:
			label = on + label + off
		case !r.enabled(b.name):
			label = faintOn + label + faintOff
		}
		lines[b.row].WriteString(strings.Repeat(" ", b.col-ends[b.row]) + label)
		ends[b.row] = b.col + b.width
	}
	for i := range lines {
		rows[top+i] = lines[i].String()
	}
	return strings.Join(rows, "\n")
}
