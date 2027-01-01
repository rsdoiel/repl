package repl

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	tabStop = 8
	// A line that never ends is broken here, to bound what is wrapped again
	// on each write.
	maxLine = 1 << 16
)

// logicalLine is a line as written, before wrapping. The wrapped rows are kept
// until the width changes.
type logicalLine struct {
	text string // text and style escapes only
	rows []string
}

// position is a place in the scrollback: a logical line, counted from the first
// ever written, and a wrapped row within it.
type position struct{ line, row int }

// outputViewer is the scrollback.
type outputViewer struct {
	lines   []logicalLine
	first   int    // number of lines[0]
	partial string // the unfinished line, as written
	style   string // style in effect at the start of partial
	max     int
	width   int
	height  int
	method  ansi.Method
	follow  bool     // show the newest output
	top     position // first row shown when not following
	focused bool
	theme   Theme
	noColor bool // the terminal shows no colour
	sel     selection
	// resume is set while a selection has stopped the view following.
	resume bool
	// cur is the keyboard cursor. Until it is placed it stays at the end of
	// the newest output.
	cur    point
	placed bool
	// goal is the column that moving up and down aims for, while sticky is
	// set. kept says the last movement used it.
	goal         int
	sticky, kept bool
}

var _ Viewer = (*outputViewer)(nil)

// sanitize keeps text and style escapes, expands tabs and drops the rest. style
// is what is in effect before s; the style in effect after it is returned.
func sanitize(s, style string, method ansi.Method) (string, string) {
	var b strings.Builder
	b.WriteString(style)
	var state byte
	column := 0
	for s != "" {
		seq, width, n, next := method.DecodeSequenceInString(s, state, nil)
		if n == 0 {
			break
		}
		state, s = next, s[n:]
		switch {
		case isStyle(seq):
			b.WriteString(seq)
			style = addStyle(style, seq)
		case seq == "\t":
			spaces := tabStop - column%tabStop
			b.WriteString(strings.Repeat(" ", spaces))
			column += spaces
		case width > 0:
			if r, size := utf8.DecodeRuneInString(seq); r != utf8.RuneError || size > 1 {
				b.WriteString(seq)
				column += width
			}
		default:
			// A mark with no width is text; a control or an escape is not.
			if r, _ := utf8.DecodeRuneInString(seq); r != utf8.RuneError && !unicode.IsControl(r) {
				b.WriteString(seq)
			}
		}
	}
	return b.String(), style
}

// isStyle reports whether seq is a complete SGR sequence.
func isStyle(seq string) bool {
	params, ok := strings.CutPrefix(seq, "\x1b[")
	if !ok {
		return false
	}
	params, ok = strings.CutSuffix(params, "m")
	return ok && strings.Trim(params, "0123456789;:") == ""
}

func addStyle(style, seq string) string {
	params := seq[2 : len(seq)-1]
	switch {
	case params == "" || params == "0":
		return ""
	case strings.HasPrefix(params, "0;"):
		return seq
	}
	return strings.ReplaceAll(style, seq, "") + seq
}

// wrap breaks a sanitized line into rows, each carrying its own style.
func wrap(line string, width int, method ansi.Method) []string {
	var rows []string
	var b strings.Builder
	var state byte
	style, styled, used := "", false, 0
	end := func() {
		if styled {
			b.WriteString("\x1b[m")
		}
		rows = append(rows, b.String())
		b.Reset()
		b.WriteString(style)
		styled, used = style != "", 0
	}
	for line != "" {
		seq, w, n, next := method.DecodeSequenceInString(line, state, nil)
		if n == 0 {
			break
		}
		state, line = next, line[n:]
		if isStyle(seq) {
			style, styled = addStyle(style, seq), true
		} else if used > 0 && used+w > width {
			end()
		}
		b.WriteString(seq)
		used += w
	}
	if used > 0 || len(rows) == 0 {
		end()
	}
	return rows
}

// write adds output, which may stop part way through a line.
func (v *outputViewer) write(s string) {
	for {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			break
		}
		v.extend(s[:i])
		v.newline()
		s = s[i+1:]
	}
	v.extend(s)
	for len(v.partial) > maxLine {
		cut := maxLine
		for cut > 0 && !utf8.RuneStart(v.partial[cut]) {
			cut--
		}
		rest := v.partial[cut:]
		v.partial = v.partial[:cut]
		v.newline()
		v.partial = rest
	}
}

// extend adds to the unfinished line. A carriage return followed by more text
// starts the line again.
func (v *outputViewer) extend(s string) {
	v.partial += s
	if i := strings.LastIndexByte(strings.TrimRight(v.partial, "\r"), '\r'); i >= 0 {
		_, v.style = sanitize(v.partial[:i], v.style, v.method)
		v.partial = v.partial[i+1:]
	}
}

func (v *outputViewer) newline() {
	text, style := sanitize(v.partial, v.style, v.method)
	v.lines = append(v.lines, logicalLine{text: text})
	v.partial, v.style = "", style
	if over := len(v.lines) - v.max; over > 0 {
		v.lines = v.lines[over:]
		v.first += over
	}
}

// endLine finishes an unfinished line and clears the style.
func (v *outputViewer) endLine() {
	if v.partial != "" {
		v.newline()
	}
	v.style = ""
}

func (v *outputViewer) count() int {
	if v.partial != "" {
		return len(v.lines) + 1
	}
	return len(v.lines)
}

// rows gives the wrapped rows of the i'th line held.
func (v *outputViewer) rows(i int) []string {
	if i == len(v.lines) {
		text, _ := sanitize(v.partial, v.style, v.method)
		return wrap(text, v.width, v.method)
	}
	l := &v.lines[i]
	if l.rows == nil {
		l.rows = wrap(l.text, v.width, v.method)
	}
	return l.rows
}

func (v *outputViewer) invalidate() {
	for i := range v.lines {
		v.lines[i].rows = nil
	}
}

func (v *outputViewer) setMethod(m ansi.Method) {
	v.method = m
	v.invalidate()
}

// bottom is the first row shown when the newest output is at the foot.
func (v *outputViewer) bottom() position {
	need := v.height
	for i := v.count() - 1; i >= 0; i-- {
		n := len(v.rows(i))
		if n >= need {
			return position{v.first + i, n - need}
		}
		need -= n
	}
	return position{v.first, 0}
}

func (p position) before(q position) bool {
	return p.line < q.line || p.line == q.line && p.row < q.row
}

// start is the first row shown now.
func (v *outputViewer) start() position {
	end := v.bottom()
	if v.follow {
		return end
	}
	p := v.top
	if p.line < v.first {
		p = position{v.first, 0}
	}
	if !p.before(end) {
		return end
	}
	p.row = min(p.row, len(v.rows(p.line-v.first))-1)
	return p
}

// scroll moves by n rows at the user's request.
func (v *outputViewer) scroll(n int) {
	v.resume = false
	v.step(n)
}

// step moves by n rows; negative is towards older output.
func (v *outputViewer) step(n int) {
	p := v.start()
	for ; n < 0; n++ {
		if p.row > 0 {
			p.row--
		} else if p.line > v.first {
			p.line--
			p.row = len(v.rows(p.line-v.first)) - 1
		}
	}
	for ; n > 0 && p.line-v.first < v.count(); n-- {
		if p.row++; p.row >= len(v.rows(p.line-v.first)) {
			p = position{p.line + 1, 0}
		}
	}
	v.top = p
	v.follow = !p.before(v.bottom())
}

func (v *outputViewer) SetSize(width, height int) {
	if width != v.width {
		v.width = width
		v.invalidate()
	}
	v.height = height
}

func (v *outputViewer) SetFocus(focused bool) {
	switch {
	case focused && !v.focused:
		v.placed, v.sticky = v.sel.active, false
	case !focused && !v.sel.active:
		v.release()
	}
	v.focused = focused
}

func (v *outputViewer) page() int { return max(v.height-1, 1) }
func (v *outputViewer) toTop() {
	v.top, v.follow, v.resume = position{v.first, 0}, false, false
	v.cur, v.placed, v.sticky = point{v.first, 0}, true, false
}
func (v *outputViewer) toBottom() { v.follow, v.resume, v.placed, v.sticky = true, false, false, false }

// Update handles the wheel; keys reach the output through bindings.
func (v *outputViewer) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(tea.MouseWheelMsg); ok {
		switch msg.Button {
		case tea.MouseWheelUp:
			v.scroll(-wheelRows)
		case tea.MouseWheelDown:
			v.scroll(wheelRows)
		}
	}
	return nil
}

func (v *outputViewer) View() string {
	shown := make([]string, 0, v.height)
	if v.width > 0 {
		p := v.start()
		for i := p.line - v.first; i < v.count() && len(shown) < v.height; i++ {
			rows := v.marked(i)[p.row:]
			p.row = 0
			shown = append(shown, rows[:min(len(rows), v.height-len(shown))]...)
		}
	}
	for len(shown) < v.height {
		shown = append(shown, "")
	}
	return strings.Join(shown, "\n")
}

func (v *outputViewer) Cursor() *tea.Cursor {
	if !v.focused || v.width <= 0 || v.height <= 0 {
		return nil
	}
	if v.count() == 0 {
		return v.outputCursor(0, 0)
	}
	row, col := v.screenRow(v.cursorPoint())
	if row < 0 || row >= v.height {
		return nil // a selection's end has been scrolled away
	}
	return v.outputCursor(min(col, v.width-1), row)
}

// outputCursor is a steady underline, to tell it from the input line's, unless
// the theme says otherwise.
func (v *outputViewer) outputCursor(col, row int) *tea.Cursor {
	c := tea.NewCursor(col, row)
	c.Shape, c.Blink = tea.CursorUnderline, false
	v.theme.OutputCursor.apply(c)
	return c
}
