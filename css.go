package repl

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// The named colours of CSS level 2, and orange.
var namedColors = map[string]uint32{
	"black": 0x000000, "silver": 0xc0c0c0, "gray": 0x808080, "white": 0xffffff,
	"maroon": 0x800000, "red": 0xff0000, "purple": 0x800080, "fuchsia": 0xff00ff,
	"green": 0x008000, "lime": 0x00ff00, "olive": 0x808000, "yellow": 0xffff00,
	"navy": 0x000080, "blue": 0x0000ff, "teal": 0x008080, "aqua": 0x00ffff,
	"orange": 0xffa500,
}

/** ParseTheme reads a Theme written in a small part of CSS. It borrows CSS's
 * form only; fonts, sizes and layout belong to the terminal.
 *
 * The selectors are screen, ::selection, .input-cursor and .output-cursor, and
 * several may share a rule, separated by commas. All take color. screen and
 * ::selection take background-color, screen also plain (true or false), and the
 * cursors shape (block, underline or bar) and blink (true or false). A colour is
 * #rgb, #rrggbb or a CSS level 2 name.
 *
 * Parameters:
 *   css (string) — the rules; comments are allowed
 *
 * Returns:
 *   Theme — what was not set keeps its default
 *   error — the first mistake, with its line number
 *
 * Example:
 *   t, err := repl.ParseTheme("screen { color: yellow; background-color: #000; }")
 */
func ParseTheme(css string) (Theme, error) {
	var t Theme
	fail := func(at int, format string, args ...any) (Theme, error) {
		line := 1 + strings.Count(css[:at], "\n")
		return Theme{}, fmt.Errorf("theme line %d: "+format, append([]any{line}, args...)...)
	}
	text, at := blankComments(css)
	if at >= 0 {
		return fail(at, "comment is not closed")
	}
	// skip is the next place at or after i that is not space.
	skip := func(i int) int { return len(text) - len(strings.TrimLeft(text[i:], " \t\r\n")) }
	for i := skip(0); i < len(text); i = skip(i) {
		open := strings.IndexAny(text[i:], "{}")
		if open < 0 || text[i+open] != '{' {
			return fail(i, `expected "{"`)
		}
		var selectors []string
		for _, s := range strings.Split(text[i:i+open], ",") {
			s = strings.TrimSpace(s)
			switch s {
			case "screen", "::selection", ".input-cursor", ".output-cursor":
				selectors = append(selectors, s)
			default:
				return fail(i, "unknown selector %q", s)
			}
		}
		body := i + open + 1
		end := strings.IndexByte(text[body:], '}')
		if end < 0 {
			return fail(i, `missing "}"`)
		}
		for at, decl := body, ""; at < body+end; at += len(decl) + 1 {
			decl, _, _ = strings.Cut(text[at:body+end], ";")
			if strings.TrimSpace(decl) == "" {
				continue
			}
			name, value, ok := strings.Cut(decl, ":")
			if !ok {
				return fail(skip(at), `expected "property: value"`)
			}
			name, value = strings.TrimSpace(name), strings.TrimSpace(value)
			for _, s := range selectors {
				if err := t.set(s, name, value); err != nil {
					return fail(skip(at), "%w", err)
				}
			}
		}
		i = body + end + 1
	}
	return t, nil
}

// blankComments replaces comments with spaces, keeping the line numbers. If one
// is not closed its position is returned, and otherwise -1.
func blankComments(css string) (string, int) {
	b := []byte(css)
	for {
		start := strings.Index(string(b), "/*")
		if start < 0 {
			return string(b), -1
		}
		end := strings.Index(string(b[start+2:]), "*/")
		if end < 0 {
			return "", start
		}
		for i := start; i < start+2+end+2; i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
}

// set applies one declaration.
func (t *Theme) set(selector, name, value string) error {
	cursor := func(c **CursorStyle, shape tea.CursorShape, blink bool) *CursorStyle {
		if *c == nil {
			*c = &CursorStyle{Shape: shape, Blink: blink}
		}
		return *c
	}
	var to *color.Color
	switch selector + " " + name {
	case "screen color":
		to = &t.Text
	case "screen background-color":
		to = &t.Background
	case "::selection color":
		to = &t.SelectionText
	case "::selection background-color":
		to = &t.SelectionBackground
	case "screen plain":
		return setBool(&t.Plain, name, value)
	case ".input-cursor color":
		to = &cursor(&t.InputCursor, tea.CursorBlock, true).Color
	case ".output-cursor color":
		to = &cursor(&t.OutputCursor, tea.CursorUnderline, false).Color
	case ".input-cursor shape":
		return setShape(&cursor(&t.InputCursor, tea.CursorBlock, true).Shape, value)
	case ".output-cursor shape":
		return setShape(&cursor(&t.OutputCursor, tea.CursorUnderline, false).Shape, value)
	case ".input-cursor blink":
		return setBool(&cursor(&t.InputCursor, tea.CursorBlock, true).Blink, name, value)
	case ".output-cursor blink":
		return setBool(&cursor(&t.OutputCursor, tea.CursorUnderline, false).Blink, name, value)
	default:
		return fmt.Errorf("%s has no property %q", selector, name)
	}
	c, ok := parseColor(value)
	if !ok {
		return fmt.Errorf("%s: bad colour %q", name, value)
	}
	*to = c
	return nil
}

func setBool(to *bool, name, value string) error {
	if value != "true" && value != "false" {
		return fmt.Errorf("%s is true or false, not %q", name, value)
	}
	*to = value == "true"
	return nil
}

func setShape(to *tea.CursorShape, value string) error {
	shape, ok := map[string]tea.CursorShape{
		"block": tea.CursorBlock, "underline": tea.CursorUnderline, "bar": tea.CursorBar,
	}[value]
	if !ok {
		return fmt.Errorf("shape is block, underline or bar, not %q", value)
	}
	*to = shape
	return nil
}

func parseColor(s string) (color.Color, bool) {
	s = strings.ToLower(s)
	n, ok := namedColors[s]
	if hex, found := strings.CutPrefix(s, "#"); found {
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		v, err := strconv.ParseUint(hex, 16, 32)
		n, ok = uint32(v), err == nil && len(hex) == 6
	}
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, ok
}
