// Spike (a) of PL-0001: can text be drawn into an Ultraviolet cell buffer and
// read back for selection? Throwaway code. Run: go test -v ./cellbuf
package cellbuf

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func draw(m ansi.Method, w, h int, s string, wrap bool) uv.ScreenBuffer {
	b := uv.NewScreenBuffer(w, h)
	b.Method = m
	ss := uv.NewStyledString(s)
	ss.Wrap = wrap
	ss.Draw(b, b.Bounds())
	return b
}

// row returns the text of cells [from, to) on row y. A selection that starts in
// the second half of a wide character takes the whole character.
func row(b uv.ScreenBuffer, y, from, to int) string {
	for from > 0 && b.CellAt(from, y).IsZero() {
		from--
	}
	var sb strings.Builder
	for x := from; x < to; x++ {
		if c := b.CellAt(x, y); c != nil && !c.IsZero() {
			sb.WriteString(c.Content)
		}
	}
	return strings.TrimRight(sb.String(), " ")
}

// widths lists "content:width" for each occupied cell of row 0.
func widths(b uv.ScreenBuffer) []string {
	var out []string
	for x := 0; x < b.Width(); x++ {
		if c := b.CellAt(x, 0); c != nil && !c.IsZero() && c.Content != " " {
			out = append(out, strings.Trim(strings.ReplaceAll(
				strings.Join([]string{c.Content, string(rune('0' + c.Width))}, ":"), " ", "_"), ""))
		}
	}
	return out
}

var methods = []struct {
	name string
	m    ansi.Method
}{{"wcwidth", ansi.WcWidth}, {"grapheme", ansi.GraphemeWidth}}

func TestReadBack(t *testing.T) {
	cases := map[string]string{
		"ascii":     "ls -l file.go",
		"cjk":       "a 漢字 b",
		"emoji":     "a 🚀 b",
		"combining": "cafe\u0301 ok",
		"zwj":       "a 👩\u200d💻 b",
		"flag":      "a 🇨🇦 b",
		"vs16":      "a ❤\ufe0f b",
		"styled":    "\x1b[31mred\x1b[0m and \x1b[1;4mbold\x1b[0m",
		"tab":       "a\tb",
		"cursor":    "ab\x1b[10Ccd\x1b[2Jef",
		"link":      "\x1b]8;;https://example.org\x07site\x1b]8;;\x07 end",
	}
	for _, m := range methods {
		for name, in := range cases {
			b := draw(m.m, 30, 1, in, false)
			got := row(b, 0, 0, 30)
			plain := ansi.Strip(in)
			t.Logf("%-8s %-9s match=%-5v got=%q cells=%q", m.name, name, got == plain, got, widths(b))
		}
	}
}

func TestHitInsideWideCharacter(t *testing.T) {
	b := draw(ansi.WcWidth, 20, 1, "a漢字b", false)
	if got := row(b, 0, 2, 4); got != "漢字" {
		t.Errorf("selection from a continuation cell = %q", got)
	}
}

// Highlighting by editing cells and rendering the buffer back to a string is
// what a repl View would do.
func TestHighlightRoundTrip(t *testing.T) {
	for _, m := range methods {
		b := draw(m.m, 20, 2, "\x1b[31mred\x1b[0m 漢字\nnext", false)
		for x := 4; x < 8; x++ {
			if c := b.CellAt(x, 0); c != nil && !c.IsZero() {
				c.Style.Attrs |= uv.AttrReverse
			}
		}
		out := b.Render()
		again := draw(m.m, 20, 2, out, false)
		for y := 0; y < 2; y++ {
			for x := 0; x < 20; x++ {
				if a, z := b.CellAt(x, y), again.CellAt(x, y); !a.Equal(z) {
					t.Errorf("%s cell %d,%d differs: %+v %+v", m.name, x, y, a, z)
				}
			}
		}
		t.Logf("%s render=%q", m.name, out)
	}
}

// A buffer cannot tell a wrapped line from two lines.
func TestSoftWrapIsLost(t *testing.T) {
	a := draw(ansi.WcWidth, 5, 2, "abcdefgh", true)
	b := draw(ansi.WcWidth, 5, 2, "abcde\nfgh", true)
	same := a.Render() == b.Render()
	t.Logf("wrapped and two-line text look identical: %v (%q)", same, a.Render())
}
