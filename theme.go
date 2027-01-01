package repl

import (
	"image/color"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

/** CursorStyle is how a cursor looks. A terminal may ignore any part of it.
 *
 * Example:
 *   c := &repl.CursorStyle{Shape: tea.CursorBlock, Blink: false}
 */
type CursorStyle struct {
	Color color.Color // nil is the terminal's
	Shape tea.CursorShape
	Blink bool
}

/** Theme is how a Repl looks. The zero Theme is the default: the terminal's
 * colours, a reversed selection, a blinking block cursor in the input line and
 * a steady underline in the output.
 *
 * Example:
 *   t := repl.Theme{Text: ansi.XParseColor("#ffff00"), Background: color.Black}
 */
type Theme struct {
	// Text and Background colour the whole screen; nil is the terminal's.
	Text, Background color.Color
	// SelectionText and SelectionBackground colour selected text. With both
	// nil, or a terminal without colour, it is shown reversed.
	SelectionText, SelectionBackground color.Color
	// InputCursor and OutputCursor are nil for the default.
	InputCursor, OutputCursor *CursorStyle
	// Plain removes the colours in prompts and output, so that only the
	// theme's are seen. Bold, underline and the like stay.
	Plain bool
}

/** WithTheme sets how a new Repl looks.
 *
 * Parameters:
 *   t (Theme) — colours and cursors
 *
 * Returns:
 *   Option — for New
 *
 * Example:
 *   r := repl.New(repl.WithTheme(repl.Theme{Plain: true}))
 */
func WithTheme(t Theme) Option { return func(r *Repl) { r.SetTheme(t) } }

/** SetTheme changes how the Repl looks. Call it before Run; a handler uses
 * Session.SetTheme.
 *
 * Parameters:
 *   t (Theme) — replaces the whole theme
 *
 * Example:
 *   r.SetTheme(repl.Theme{})
 */
func (r *Repl) SetTheme(t Theme) { r.theme, r.out.theme = t, t }

/** SetTheme is Repl.SetTheme for a running command.
 *
 * Example:
 *   s.SetTheme(highContrast)
 */
func (s *Session) SetTheme(t Theme) { s.post(event{kind: evTheme, theme: t}) }

// selectionStyle is what starts and ends the highlight.
func (t Theme) selectionStyle(noColor bool) (on, off string) {
	if noColor || t.SelectionText == nil && t.SelectionBackground == nil {
		return reverseOn, reverseOff
	}
	s := ansi.NewStyle()
	if t.SelectionText != nil {
		s = s.ForegroundColor(t.SelectionText)
	}
	if t.SelectionBackground != nil {
		s = s.BackgroundColor(t.SelectionBackground)
	}
	return s.String(), "\x1b[39;49m"
}

// cursor puts a style on a cursor.
func (c *CursorStyle) apply(to *tea.Cursor) {
	if c != nil {
		to.Color, to.Shape, to.Blink = c.Color, c.Shape, c.Blink
	}
}

// colorless removes the colours from the style sequences in s.
func colorless(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "\x1b[")
		if i < 0 {
			break
		}
		end := strings.IndexByte(s[i:], 'm')
		if end < 0 || !isStyle(s[i:i+end+1]) {
			b.WriteString(s[:i+2])
			s = s[i+2:]
			continue
		}
		b.WriteString(s[:i])
		b.WriteString(withoutColor(s[i+2 : i+end]))
		s = s[i+end+1:]
	}
	b.WriteString(s)
	return b.String()
}

// withoutColor is the style sequence for params less its colours, or nothing if
// only colours were there. An empty params is a reset and stays.
func withoutColor(params string) string {
	if params == "" {
		return "\x1b[m"
	}
	in := strings.Split(params, ";")
	var keep []string
	for i := 0; i < len(in); i++ {
		head, _, sub := strings.Cut(in[i], ":")
		n, _ := strconv.Atoi(head)
		switch {
		case n == 38 || n == 48 || n == 58:
			// The colour follows, in this parameter or the next ones.
			if !sub && i+1 < len(in) {
				switch in[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				}
			}
		case n >= 30 && n <= 49, n == 59, n >= 90 && n <= 107:
		default:
			keep = append(keep, in[i])
		}
	}
	if len(keep) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(keep, ";") + "m"
}
