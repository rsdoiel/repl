package repl

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	reverseOn  = "\x1b[7m"
	reverseOff = "\x1b[27m"
)

// point is a place in the text: a logical line, counted as in position, and a
// byte offset into that line without its style escapes. It does not change when
// the line is wrapped again.
type point struct{ line, off int }

func (p point) before(q point) bool {
	return p.line < q.line || p.line == q.line && p.off < q.off
}

// span is what one end of a selection covers: a character for the mouse, and
// nothing (from == to) for the keyboard.
type span struct{ from, to point }

func caret(p point) span { return span{p, p} }

type selection struct {
	active       bool
	anchor, head span
	// dragging is set from a left click in the output to its release.
	dragging           bool
	clickCol, clickRow int
}

// plain is the i'th line held, as text alone.
func (v *outputViewer) plain(i int) string {
	return ansi.Strip(strings.Join(v.rows(i), ""))
}

// selected gives the ends of the selection, limited to the lines still held.
func (v *outputViewer) selected() (from, to point, ok bool) {
	s := v.sel
	if !s.active || v.count() == 0 {
		return from, to, false
	}
	from, to = s.anchor.from, s.anchor.to
	if s.head.from.before(from) {
		from = s.head.from
	}
	if to.before(s.head.to) {
		to = s.head.to
	}
	if to.line < v.first {
		return from, to, false
	}
	from, to = v.clamp(from), v.clamp(to)
	return from, to, from.before(to)
}

// clamp moves p onto text that is held.
func (v *outputViewer) clamp(p point) point {
	if p.line < v.first {
		return point{v.first, 0}
	}
	if last := v.first + v.count() - 1; p.line > last {
		return point{last, len(v.plain(last - v.first))}
	}
	text := v.plain(p.line - v.first)
	p.off = min(p.off, len(text))
	for p.off > 0 && p.off < len(text) && !utf8.RuneStart(text[p.off]) {
		p.off--
	}
	return p
}

func (v *outputViewer) selectedText() string {
	from, to, ok := v.selected()
	if !ok {
		return ""
	}
	var lines []string
	for n := from.line; n <= to.line; n++ {
		text := v.plain(n - v.first)
		if n == to.line {
			text = text[:to.off]
		}
		if n == from.line {
			text = text[from.off:]
		}
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n")
}

// rowStart is the offset in its line at which row r begins.
func rowStart(rows []string, r int) int {
	n := 0
	for _, row := range rows[:r] {
		n += len(ansi.Strip(row))
	}
	return n
}

// cellAt gives the start and end offsets, within a row, of the character at
// column col. Past the end of the row both are the row's length.
func cellAt(row string, col int, method ansi.Method) (int, int) {
	text := ansi.Strip(row)
	var state byte
	off, x := 0, 0
	for off < len(text) {
		_, w, n, next := method.DecodeSequenceInString(text[off:], state, nil)
		if n == 0 {
			break
		}
		if col < x+w {
			return off, off + n
		}
		state, off, x = next, off+n, x+w
	}
	return len(text), len(text)
}

// at is what is under a cell of the viewer.
func (v *outputViewer) at(col, row int) span {
	if v.count() == 0 || v.width <= 0 {
		return caret(point{v.first, 0})
	}
	p := v.start()
	for i := p.line - v.first; i < v.count(); i++ {
		rows := v.rows(i)
		if row < len(rows)-p.row {
			r := p.row + max(row, 0)
			from, to := cellAt(rows[r], col, v.method)
			base := rowStart(rows, r)
			return span{point{v.first + i, base + from}, point{v.first + i, base + to}}
		}
		row -= len(rows) - p.row
		p.row = 0
	}
	last := v.count() - 1
	return caret(point{v.first + last, len(v.plain(last))})
}

// hold stops the view following new output, so that text being selected stays
// where it is. release lets it follow again.
func (v *outputViewer) hold() {
	if v.follow {
		v.top, v.follow, v.resume = v.start(), false, true
	}
}

func (v *outputViewer) release() {
	if v.resume {
		v.follow, v.resume = true, false
	}
}

func (v *outputViewer) deselect() {
	v.sel = selection{}
	v.release()
}

func (v *outputViewer) click(col, row int) {
	v.deselect()
	v.hold()
	s := v.at(col, row)
	v.cur, v.placed, v.sticky = s.from, true, false
	v.sel = selection{anchor: s, head: s, dragging: true, clickCol: col, clickRow: row}
}

// drag extends the selection. Below the viewer it also scrolls.
func (v *outputViewer) drag(col, row int) {
	if !v.sel.dragging || !v.sel.active && col == v.sel.clickCol && row == v.sel.clickRow {
		return
	}
	if row >= v.height {
		v.step(1)
		row = v.height - 1
	}
	v.sel.active = true
	v.sel.head = v.at(col, row)
	if v.sel.head.from.before(v.sel.anchor.from) {
		v.cur = v.sel.head.from
	} else {
		v.cur = v.sel.head.to
	}
}

func (v *outputViewer) drop() {
	v.sel.dragging = false
	if !v.sel.active {
		v.release()
	}
}

// locate gives the wrapped row a point is on and its column there.
func (v *outputViewer) locate(p point) (position, int) {
	rows := v.rows(p.line - v.first)
	r, base := 0, 0
	for r < len(rows)-1 {
		n := len(ansi.Strip(rows[r]))
		if p.off < base+n {
			break
		}
		r, base = r+1, base+n
	}
	text := ansi.Strip(rows[r])
	return position{p.line, r}, v.method.StringWidth(text[:min(p.off-base, len(text))])
}

// vertical is p moved up (-1) or down (1) one row, keeping the column.
func (v *outputViewer) vertical(p point, n int) point {
	at, col := v.locate(p)
	if v.sticky {
		col = v.goal
	}
	v.goal, v.kept = col, true
	i := at.line - v.first
	switch {
	case n < 0 && at.row > 0:
		at.row--
	case n < 0 && i > 0:
		at.line--
		i--
		at.row = len(v.rows(i)) - 1
	case n < 0:
		return point{p.line, 0}
	case at.row < len(v.rows(i))-1:
		at.row++
	case i < v.count()-1:
		at.line, at.row, i = at.line+1, 0, i+1
	default:
		return point{p.line, len(v.plain(i))}
	}
	rows := v.rows(i)
	off, _ := cellAt(rows[at.row], col, v.method)
	// The end of a wrapped row is the start of the next; stay on this one.
	if text := ansi.Strip(rows[at.row]); off == len(text) && at.row < len(rows)-1 {
		off, _ = cellAt(rows[at.row], v.method.StringWidth(text)-1, v.method)
	}
	return point{at.line, rowStart(rows, at.row) + off}
}

// adjacent is p moved one character back (-1) or forward (1), crossing lines.
func (v *outputViewer) adjacent(p point, n int) point {
	i := p.line - v.first
	text := v.plain(i)
	chars := clusters(text)
	off := 0
	for _, c := range chars {
		if n > 0 && off >= p.off {
			return point{p.line, off + len(c)}
		}
		if n < 0 && off+len(c) >= p.off && p.off > 0 {
			return point{p.line, off}
		}
		off += len(c)
	}
	switch {
	case n < 0 && i > 0:
		return point{p.line - 1, len(v.plain(i - 1))}
	case n > 0 && i < v.count()-1:
		return point{p.line + 1, 0}
	}
	return p
}

// newest is the end of the last row shown that has text.
func (v *outputViewer) newest() point {
	for row := v.height - 1; row > 0; row-- {
		p := v.at(v.width, row).to
		if v.count() > 0 && v.plain(p.line-v.first) != "" {
			return p
		}
	}
	return v.at(v.width, 0).to
}

// screenRow is the row of the view a point is on, negative above it and height
// or more below, and its column.
func (v *outputViewer) screenRow(p point) (int, int) {
	at, col := v.locate(p)
	top := v.start()
	if at.before(top) {
		return -1, col
	}
	row := at.row - top.row
	for i := top.line; i < at.line; i++ {
		row += len(v.rows(i - v.first))
	}
	return row, col
}

// cursorPoint is where the keyboard cursor is. With nothing selected it is kept
// in the view when that is scrolled.
func (v *outputViewer) cursorPoint() point {
	switch {
	case v.count() == 0 || v.width <= 0 || v.height <= 0:
		return point{v.first, 0}
	case v.sel.active:
		return v.clamp(v.cur)
	case !v.placed:
		return v.newest()
	}
	p := v.clamp(v.cur)
	switch row, col := v.screenRow(p); {
	case row < 0:
		return v.at(col, 0).from
	case row >= v.height:
		return v.at(col, v.height-1).from
	}
	return p
}

// setCursor puts the cursor at p and scrolls to show it.
func (v *outputViewer) setCursor(p point) {
	v.cur, v.placed = p, true
	row, _ := v.screenRow(p)
	if row < 0 {
		v.top, _ = v.locate(p)
		v.follow = false
		return
	}
	for ; row >= v.height; row-- {
		v.step(1)
	}
}

// moveBy moves the cursor, dropping any selection.
func (v *outputViewer) moveBy(move func(point) point) {
	if v.count() == 0 || v.width <= 0 || v.height <= 0 {
		return
	}
	p := v.cursorPoint()
	v.sel = selection{}
	v.hold()
	v.setCursor(v.travel(move, p))
}

// travel applies a movement, and remembers the column only after moving up or
// down.
func (v *outputViewer) travel(move func(point) point, p point) point {
	v.kept = false
	p = move(p)
	v.sticky = v.kept
	return p
}

// extendBy moves the free end of the selection, starting one at the cursor if
// there is none.
func (v *outputViewer) extendBy(move func(point) point) {
	if v.count() == 0 || v.width <= 0 || v.height <= 0 {
		return
	}
	var anchor, head point
	switch s := v.sel; {
	case !s.active:
		anchor = v.cursorPoint()
		head = anchor
	case s.head.from.before(s.anchor.from):
		anchor, head = s.anchor.to, s.head.from
	default:
		anchor, head = s.anchor.from, s.head.to
	}
	v.hold()
	head = v.travel(move, v.clamp(head))
	v.sel = selection{active: true, anchor: caret(anchor), head: caret(head)}
	v.setCursor(head)
}

// highlight draws row, which begins at offset base, with [from, to) reversed.
func highlight(row string, base, from, to int, method ansi.Method, start, stop string) string {
	var b strings.Builder
	var state byte
	style, on := "", false
	for row != "" {
		seq, _, n, next := method.DecodeSequenceInString(row, state, nil)
		if n == 0 {
			break
		}
		state, row = next, row[n:]
		if isStyle(seq) {
			style, on = addStyle(style, seq), false
			b.WriteString(seq)
			continue
		}
		switch want := base >= from && base < to; {
		case want && !on:
			b.WriteString(start)
			on = true
		case !want && on:
			b.WriteString(stop + style)
			on = false
		}
		b.WriteString(seq)
		base += len(seq)
	}
	if on {
		b.WriteString(stop)
	}
	return b.String()
}

// marked is the i'th line's rows with the selection highlighted.
func (v *outputViewer) marked(i int) []string {
	rows := v.rows(i)
	if v.theme.Plain {
		plain := make([]string, len(rows))
		for r, row := range rows {
			plain[r] = colorless(row)
		}
		rows = plain
	}
	from, to, ok := v.selected()
	n := v.first + i
	if !ok || n < from.line || n > to.line {
		return rows
	}
	lo, hi := 0, len(v.plain(i))
	if n == from.line {
		lo = from.off
	}
	if n == to.line {
		hi = to.off
	}
	out := make([]string, len(rows))
	base := 0
	start, stop := v.theme.selectionStyle(v.noColor)
	for r, row := range rows {
		out[r] = highlight(row, base, lo, hi, v.method, start, stop)
		base += len(ansi.Strip(row))
	}
	return out
}

// copySelection keeps the selected text, sends it to the terminal's clipboard
// and drops the selection.
func (r *Repl) copySelection() tea.Cmd {
	text := r.out.selectedText()
	if text == "" {
		return nil
	}
	return r.copyText(text)
}

// copyText is copySelection for text however it was picked.
func (r *Repl) copyText(text string) tea.Cmd {
	r.clip = text
	r.out.deselect()
	return tea.SetClipboard(text)
}

// motion is a way the cursor can go.
type motion func(*outputViewer, point) point

func move(m motion) Command {
	return simple(func(r *Repl) {
		r.out.moveBy(func(p point) point { return m(r.out, p) })
	})
}

func extend(m motion) Command {
	return simple(func(r *Repl) {
		r.out.extendBy(func(p point) point { return m(r.out, p) })
	})
}

func toLeft(v *outputViewer, p point) point  { return v.adjacent(p, -1) }
func toRight(v *outputViewer, p point) point { return v.adjacent(p, 1) }
func toAbove(v *outputViewer, p point) point { return v.vertical(p, -1) }
func toBelow(v *outputViewer, p point) point { return v.vertical(p, 1) }

func toRowStart(v *outputViewer, p point) point {
	row, _ := v.locate(p)
	return point{p.line, rowStart(v.rows(p.line-v.first), row.row)}
}

func toRowEnd(v *outputViewer, p point) point {
	row, _ := v.locate(p)
	rows := v.rows(p.line - v.first)
	return point{p.line, rowStart(rows, row.row) + len(ansi.Strip(rows[row.row]))}
}

func toTop(v *outputViewer, _ point) point { return point{v.first, 0} }

func toBottom(v *outputViewer, _ point) point {
	last := v.count() - 1
	return point{v.first + last, len(v.plain(last))}
}
