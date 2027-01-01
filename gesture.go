package repl

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// The gestures are bound like keys, by these names. A right click is not
// "right", which is the Right arrow key.
const (
	gestureMiddle    = "middle"
	gestureRight     = "right-click"
	gestureCtrlClick = "ctrl+click"
	gestureAltClick  = "alt+click"
	gestureDouble    = "double"
)

// doubleClickTime is the longest between the two clicks of a double click.
const doubleClickTime = 400 * time.Millisecond

// lastClick is the plain left click that a second one would make double. The
// zero value is no click.
type lastClick struct {
	col, row int
	at       time.Time
}

// RunWord does the Run action on the selection (middle, ctrl+click). From a
// key, with nothing selected and the output focused, it takes the word at the
// output cursor.
var RunWord = Command{func(r *Repl) tea.Cmd {
	text := r.out.selectedText()
	if text == "" && !r.pointing && r.focus == Viewer(r.out) {
		text = r.out.cursorWord()
	}
	return r.invoke(actionRun, text)
}}

// gestureName is what a mouse click is called, or "" for a plain left click and
// for one with no name.
func gestureName(msg tea.MouseClickMsg) string {
	switch {
	case msg.Button == tea.MouseLeft && msg.Mod == tea.ModCtrl:
		return gestureCtrlClick
	case msg.Button == tea.MouseLeft && msg.Mod == tea.ModAlt:
		return gestureAltClick
	case msg.Button == tea.MouseMiddle && msg.Mod == 0:
		return gestureMiddle
	case msg.Button == tea.MouseRight && msg.Mod == 0:
		return gestureRight
	}
	return ""
}

// bound is the command a gesture has in the output.
func (r *Repl) bound(name string) (Command, bool) {
	if c, ok := r.keys[Output][name]; ok {
		return c, true
	}
	c, ok := r.keys[global][name]
	return c, ok
}

// mouseClick handles a button press. On the input line it focuses the input. In
// the output it runs the command of a gesture on what was clicked, or else
// starts a selection. Only the left button moves the focus to the output, and
// not when it is held with a modifier that makes it a gesture.
func (r *Repl) mouseClick(msg tea.MouseClickMsg) tea.Cmd {
	last, open := r.last, r.barShown()
	r.last = lastClick{}
	if r.barShown() {
		if cmd, used := r.barClick(msg); used {
			return cmd
		}
	}
	r.bar = nil
	if msg.Y >= r.height-1 {
		r.setFocus(r.in)
		if msg.Button == tea.MouseLeft {
			r.out.deselect()
		}
		return nil
	}
	name := gestureName(msg)
	if msg.Button == tea.MouseLeft && msg.Mod == 0 {
		now := r.now()
		if last.col == msg.X && last.row == msg.Y && now.Sub(last.at) <= doubleClickTime {
			name = gestureDouble
		}
		if _, ok := r.bound(name); !ok || name != gestureDouble {
			r.last = lastClick{msg.X, msg.Y, now}
		}
	}
	// An open bar already moved the focus, as did the first click of a double.
	if !open && name != gestureDouble {
		r.back = r.focus
	}
	c, ok := r.bound(name)
	if msg.Button == tea.MouseLeft && (!ok || msg.Mod == 0) {
		r.setFocus(r.out)
	}
	if ok {
		r.out.target(msg.X, msg.Y)
		r.pointing = true
		defer func() { r.pointing = false }()
		return c.do(r)
	}
	if msg.Button == tea.MouseLeft {
		r.out.click(msg.X, msg.Y)
	}
	return nil
}

// target selects what a gesture on a cell acts on: the selection if the cell is
// inside it, and otherwise the word there, if any.
func (v *outputViewer) target(col, row int) {
	s := v.at(col, row)
	if from, to, ok := v.selected(); ok && !s.from.before(from) && s.from.before(to) {
		return
	}
	v.deselect()
	if s.from == s.to {
		return // no character there
	}
	v.selectWord(s.from)
}

// selectWord selects the word at p, if there is one.
func (v *outputViewer) selectWord(p point) {
	from, to, ok := wordIn(v.plain(p.line-v.first), p.off)
	if !ok {
		return
	}
	v.hold()
	start, end := point{p.line, from}, point{p.line, to}
	v.sel = selection{active: true, anchor: caret(start), head: caret(end)}
	v.cur, v.placed, v.sticky = end, true, false
}

// cursorWord is the word at the output cursor, or "".
func (v *outputViewer) cursorWord() string {
	if v.count() == 0 {
		return ""
	}
	p := v.cursorPoint()
	line := v.plain(p.line - v.first)
	from, to, ok := wordIn(line, p.off)
	if !ok {
		return ""
	}
	return line[from:to]
}
