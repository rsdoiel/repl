package repl

import (
	"image/color"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestParseTheme(t *testing.T) {
	got, err := ParseTheme(`/* high
  contrast */
screen         { color: #FF0; background-color: #000000; plain: true }
::selection    { color: black; background-color: yellow; }
.input-cursor  { color: #ffff00; shape: bar; blink: false; }
.output-cursor { shape: block; }
`)
	if err != nil {
		t.Fatal(err)
	}
	want := Theme{
		Text: yellow, Background: black,
		SelectionText: black, SelectionBackground: yellow,
		InputCursor:  &CursorStyle{Color: yellow, Shape: tea.CursorBar},
		OutputCursor: &CursorStyle{Shape: tea.CursorBlock},
		Plain:        true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v %+v %+v", got, got.InputCursor, got.OutputCursor)
	}
}

// What a cursor rule leaves out keeps that cursor's default.
func TestParseThemeCursorDefaults(t *testing.T) {
	got, err := ParseTheme(".input-cursor, .output-cursor { color: white }")
	if err != nil {
		t.Fatal(err)
	}
	white := color.RGBA{255, 255, 255, 255}
	if want := (CursorStyle{white, tea.CursorBlock, true}); *got.InputCursor != want {
		t.Errorf("input = %+v", *got.InputCursor)
	}
	if want := (CursorStyle{white, tea.CursorUnderline, false}); *got.OutputCursor != want {
		t.Errorf("output = %+v", *got.OutputCursor)
	}
}

func TestParseEmptyTheme(t *testing.T) {
	for _, css := range []string{"", "  /* nothing */\n", "screen {}"} {
		if got, err := ParseTheme(css); err != nil || !reflect.DeepEqual(got, Theme{}) {
			t.Errorf("%q: %+v %v", css, got, err)
		}
	}
}

func TestParseThemeErrors(t *testing.T) {
	for css, want := range map[string]string{
		"body { color: red }":             `line 1: unknown selector "body"`,
		"screen {\n  font-size: 12px;\n}": `line 2: screen has no property "font-size"`,
		"screen { color: #12345 }":        `line 1: color: bad colour "#12345"`,
		"screen { color: #ggg }":          `bad colour "#ggg"`,
		"screen { color: rebeccapurple }": `bad colour`,
		".input-cursor { shape: round }":  `shape is block, underline or bar`,
		".input-cursor { blink: yes }":    `blink is true or false`,
		".input-cursor { plain: true }":   `.input-cursor has no property "plain"`,
		"screen { color }":                `expected "property: value"`,
		"\n\nscreen { color: red":         `line 3: missing "}"`,
		"screen":                          `expected "{"`,
		"/* open":                         `comment is not closed`,
		"screen { color: red; } }":        `expected "{"`,
	} {
		got, err := ParseTheme(css)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", css, err, want)
		}
		if !reflect.DeepEqual(got, Theme{}) {
			t.Errorf("%q: a theme came with the error", css)
		}
	}
}
