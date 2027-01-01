package repl

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// inputViewer is the one line editor. The text is held as grapheme clusters, so
// that one key moves over one character as it is seen.
type inputViewer struct {
	prompt  string
	status  string // shown before the prompt while a command is held
	cells   []string
	cursor  int // index into cells
	start   int // first cell shown
	width   int
	focused bool
	method  ansi.Method // zero is wcwidth
}

var _ Viewer = (*inputViewer)(nil)

func clusters(s string) []string {
	var out []string
	for s != "" {
		c, _ := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		if c == "" {
			break
		}
		out = append(out, c)
		s = s[len(c):]
	}
	return out
}

func (v *inputViewer) text() string { return strings.Join(v.cells, "") }
func (v *inputViewer) empty() bool  { return len(v.cells) == 0 }
func (v *inputViewer) clear()       { v.cells, v.cursor, v.start = nil, 0, 0 }

func (v *inputViewer) insert(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.Map(func(c rune) rune {
		if c != '\n' && c != '\t' && unicode.IsControl(c) {
			return -1
		}
		return c
	}, s)
	left := clusters(strings.Join(v.cells[:v.cursor], "") + s)
	v.cells = append(left, v.cells[v.cursor:]...)
	v.cursor = len(left)
}

// remove deletes the cells in [from, to) and leaves the cursor at from.
func (v *inputViewer) remove(from, to int) {
	v.cells = append(v.cells[:from:from], v.cells[to:]...)
	v.cursor = from
}

func (v *inputViewer) wordStart() int {
	i := v.cursor
	for i > 0 && strings.TrimSpace(v.cells[i-1]) == "" {
		i--
	}
	for i > 0 && strings.TrimSpace(v.cells[i-1]) != "" {
		i--
	}
	return i
}

func (v *inputViewer) SetSize(width, _ int)  { v.width = width }
func (v *inputViewer) SetFocus(focused bool) { v.focused = focused }

func (v *inputViewer) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		v.insert(strings.TrimRight(msg.Content, "\r\n"))
	case tea.KeyPressMsg:
		v.insert(msg.Key().Text)
	}
	return nil
}

func (v *inputViewer) left()  { v.cursor = max(v.cursor-1, 0) }
func (v *inputViewer) right() { v.cursor = min(v.cursor+1, len(v.cells)) }
func (v *inputViewer) home()  { v.cursor = 0 }
func (v *inputViewer) end()   { v.cursor = len(v.cells) }

func (v *inputViewer) deleteBack() {
	if v.cursor > 0 {
		v.remove(v.cursor-1, v.cursor)
	}
}

func (v *inputViewer) deleteForward() {
	if v.cursor < len(v.cells) {
		v.remove(v.cursor, v.cursor+1)
	}
}

func (v *inputViewer) deleteWord()    { v.remove(v.wordStart(), v.cursor) }
func (v *inputViewer) deleteToStart() { v.remove(0, v.cursor) }
func (v *inputViewer) deleteToEnd()   { v.cells = v.cells[:v.cursor] }

// shown is a cluster as the input line draws it.
func shown(c string) string {
	switch c {
	case "\n":
		return "⏎"
	case "\t":
		return " "
	}
	return c
}

func (v *inputViewer) cellWidth(cells []string) int {
	n := 0
	for _, c := range cells {
		n += v.method.StringWidth(shown(c))
	}
	return n
}

// layout gives the prompt as drawn and its width, and moves start so that the
// cursor is on screen.
func (v *inputViewer) layout() (string, int) {
	prompt, _ := sanitize(strings.ReplaceAll(v.status+v.prompt, "\n", " "), "", v.method)
	prompt = v.method.Truncate(prompt, max(v.width-2, 0), "")
	pw := v.method.StringWidth(prompt)
	room := max(v.width-pw-1, 0) // one cell for the cursor
	v.start = min(v.start, v.cursor)
	for v.start < v.cursor && v.cellWidth(v.cells[v.start:v.cursor]) > room {
		v.start++
	}
	for v.start > 0 && v.cellWidth(v.cells[v.start-1:]) <= room {
		v.start--
	}
	return prompt, pw
}

func (v *inputViewer) View() string {
	prompt, pw := v.layout()
	var b strings.Builder
	b.WriteString(prompt)
	if strings.Contains(prompt, "\x1b") {
		b.WriteString("\x1b[m")
	}
	used := pw
	for _, c := range v.cells[v.start:] {
		w := v.method.StringWidth(shown(c))
		if used+w > v.width {
			break
		}
		b.WriteString(shown(c))
		used += w
	}
	return b.String()
}

func (v *inputViewer) Cursor() *tea.Cursor {
	if !v.focused {
		return nil
	}
	_, pw := v.layout()
	return tea.NewCursor(pw+v.cellWidth(v.cells[v.start:v.cursor]), 0)
}
