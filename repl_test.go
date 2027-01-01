package repl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestVersion(t *testing.T) {
	if Version == "" {
		t.Error("no version")
	}
}

// harness drives a Repl the way a Bubble Tea program does, without a terminal.
type harness struct {
	t    *testing.T
	r    *Repl
	quit bool
}

func newHarness(t *testing.T, w, h int, opts ...Option) *harness {
	r := New(opts...)
	x := &harness{t: t, r: r}
	t.Cleanup(r.Close)
	x.send(tea.WindowSizeMsg{Width: w, Height: h})
	return x
}

func (x *harness) send(msg tea.Msg) tea.Cmd {
	_, cmd := x.r.Update(msg)
	if cmd != nil && x.r.closed() {
		x.quit = true
	}
	return cmd
}

// pump delivers what handlers have queued until ok reports true.
func (x *harness) pump(ok func() bool) {
	x.t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		x.flush()
		if ok() {
			return
		}
		select {
		case <-deadline:
			x.t.Fatalf("timed out; screen:\n%s", x.screen())
		case <-time.After(time.Millisecond):
		}
	}
}

func (x *harness) flush() { x.send(eventsMsg{r: x.r}) }

func (x *harness) typ(s string) {
	for _, c := range s {
		x.send(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
}

func (x *harness) key(code rune, mod tea.KeyMod) { x.send(tea.KeyPressMsg{Code: code, Mod: mod}) }
func (x *harness) enter()                        { x.key(tea.KeyEnter, 0) }
func (x *harness) screen() string                { return ansi.Strip(x.r.View().Content) }
func (x *harness) rows() []string                { return strings.Split(x.screen(), "\n") }
func (x *harness) has(s string) func() bool {
	return func() bool { return strings.Contains(x.screen(), s) }
}
func (x *harness) idle() bool { return !x.r.Busy() }

func TestLineHandlerReceivesLineAndOutputIsShown(t *testing.T) {
	x := newHarness(t, 40, 10)
	x.r.Line(func(ctx context.Context, s *Session, line string) error {
		fmt.Fprintf(s, "got %q\n", line)
		return nil
	})
	x.typ("(+ 1 2)")
	x.enter()
	x.pump(x.has(`got "(+ 1 2)"`))
	if !strings.Contains(x.screen(), "> (+ 1 2)") {
		t.Errorf("submitted line is not echoed:\n%s", x.screen())
	}
	if got := x.rows()[9]; strings.TrimRight(got, " ") != ">" {
		t.Errorf("input row = %q", got)
	}
}

func TestScreenFillsTheWindow(t *testing.T) {
	x := newHarness(t, 20, 6)
	rows := x.rows()
	if len(rows) != 6 {
		t.Fatalf("%d rows, want 6", len(rows))
	}
	v := x.r.View()
	if !v.AltScreen || v.MouseMode != tea.MouseModeCellMotion {
		t.Error("want alternate screen and mouse")
	}
	if v.Cursor == nil || v.Cursor.Y != 5 || v.Cursor.X != 2 {
		t.Errorf("cursor = %+v", v.Cursor)
	}
}

func TestHandlerErrorAndPanicAreShown(t *testing.T) {
	x := newHarness(t, 60, 12)
	x.r.Line(func(_ context.Context, _ *Session, line string) error {
		if line == "p" {
			panic("boom")
		}
		return errors.New("bad form")
	})
	x.typ("e")
	x.enter()
	x.pump(x.has("error: bad form"))
	x.pump(x.idle)
	x.typ("p")
	x.enter()
	x.pump(x.has("panic: boom"))
	x.pump(x.idle)
}

// One command runs at a time: Enter while busy keeps the typed text.
func TestOneCommandAtATime(t *testing.T) {
	x := newHarness(t, 40, 10)
	release := make(chan struct{})
	var seen []string
	x.r.Line(func(_ context.Context, s *Session, line string) error {
		seen = append(seen, line)
		<-release
		return nil
	})
	x.typ("one")
	x.enter()
	x.typ("two")
	x.enter()
	if !x.r.Busy() {
		t.Fatal("not busy")
	}
	if got := x.rows()[9]; !strings.Contains(got, "> two") {
		t.Errorf("input row = %q", got)
	}
	close(release)
	x.pump(x.idle)
	x.enter()
	x.pump(x.idle)
	if strings.Join(seen, ",") != "one,two" {
		t.Errorf("seen %v", seen)
	}
}

func TestSessionSetPromptAndQuit(t *testing.T) {
	x := newHarness(t, 40, 10, WithPrompt("wil> "))
	x.r.Line(func(_ context.Context, s *Session, line string) error {
		if line == "q" {
			s.Quit()
			return nil
		}
		s.SetPrompt("[" + line + "] ")
		return nil
	})
	x.typ("llama")
	x.enter()
	x.pump(x.idle)
	if !strings.HasPrefix(x.rows()[9], "[llama] ") || !strings.Contains(x.screen(), "wil> llama") {
		t.Errorf("screen:\n%s", x.screen())
	}
	x.typ("q")
	x.enter()
	x.pump(func() bool { return x.quit })
}

func TestCtrlDOnEmptyLineQuitsAndCancelsTheHandler(t *testing.T) {
	x := newHarness(t, 40, 10)
	done := make(chan error, 1)
	x.r.Line(func(ctx context.Context, _ *Session, _ string) error {
		<-ctx.Done()
		done <- ctx.Err()
		return ctx.Err()
	})
	x.typ("go")
	x.enter()
	x.typ("a")
	x.key('d', tea.ModCtrl)
	if x.r.closed() {
		t.Fatal("ctrl+d with text on the line quit")
	}
	x.key(tea.KeyBackspace, 0)
	x.key('d', tea.ModCtrl)
	if !x.quit {
		t.Fatal("did not quit")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handler not cancelled")
	}
}

// A library such as wil takes its output stream once, before any command runs.
func TestOutputWriterOutsideAHandler(t *testing.T) {
	r := New()
	defer r.Close()
	w := r.Output()
	io.WriteString(w, "banner\n")
	r.Update(tea.WindowSizeMsg{Width: 20, Height: 5})
	r.Update(eventsMsg{r: r})
	if s := ansi.Strip(r.View().Content); !strings.Contains(s, "banner") {
		t.Errorf("screen:\n%s", s)
	}
}

func TestWritesFromManyGoroutines(t *testing.T) {
	x := newHarness(t, 40, 60)
	x.r.Line(func(_ context.Context, s *Session, _ string) error {
		done := make(chan struct{})
		for i := range 8 {
			go func() {
				for range 5 {
					fmt.Fprintf(s, "w%d\n", i)
				}
				done <- struct{}{}
			}()
		}
		for range 8 {
			<-done
		}
		return nil
	})
	x.typ("x")
	x.enter()
	x.pump(x.idle)
	if n := strings.Count(x.screen(), "\nw"); n < 39 {
		t.Errorf("%d lines", n)
	}
}

// fill writes n numbered lines to the output.
func fill(x *harness, n int) {
	for i := 1; i <= n; i++ {
		fmt.Fprintf(x.r.Output(), "line %d\n", i)
	}
	x.flush()
}

func (x *harness) top() string { return strings.TrimRight(x.rows()[0], " ") }

func TestScrollback(t *testing.T) {
	x := newHarness(t, 20, 6) // five output rows and the input row
	fill(x, 30)
	if x.top() != "line 26" {
		t.Fatalf("following: top = %q", x.top())
	}
	x.key(tea.KeyPgUp, 0)
	if x.top() != "line 22" {
		t.Fatalf("pgup: top = %q", x.top())
	}
	fmt.Fprintln(x.r.Output(), "line 31")
	x.flush()
	if x.top() != "line 22" {
		t.Errorf("new output moved a scrolled view: %q", x.top())
	}
	x.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if x.top() != "line 19" {
		t.Errorf("wheel: top = %q", x.top())
	}
	for range 10 {
		x.key(tea.KeyPgDown, 0)
	}
	fmt.Fprintln(x.r.Output(), "line 32")
	x.flush()
	if x.top() != "line 28" {
		t.Errorf("back at the end it should follow: %q", x.top())
	}
}

func TestScrollbackLimit(t *testing.T) {
	x := newHarness(t, 20, 6, WithScrollback(10))
	fill(x, 100)
	for range 20 {
		x.key(tea.KeyPgUp, 0)
	}
	if x.top() != "line 91" {
		t.Errorf("oldest kept = %q", x.top())
	}
}

func TestFocus(t *testing.T) {
	x := newHarness(t, 20, 6)
	fill(x, 30)
	x.key(tea.KeyUp, 0)
	if x.top() != "line 26" {
		t.Fatalf("up with input focused scrolled: %q", x.top())
	}
	x.key(tea.KeyTab, tea.ModShift)
	x.key(tea.KeyUp, 0) // moves the cursor, which has room
	if c := x.r.View().Cursor; x.top() != "line 26" || c == nil || c.Y != 3 {
		t.Errorf("output focus: top %q, cursor %+v", x.top(), c)
	}
	x.typ("z")
	x.key(tea.KeyHome, tea.ModCtrl)
	if x.top() != "line 1" || strings.Contains(x.screen(), "z") {
		t.Errorf("home: %q", x.screen())
	}
	x.send(tea.MouseClickMsg{Button: tea.MouseLeft, Y: 5})
	if c := x.r.View().Cursor; c == nil || c.Y != 5 {
		t.Error("click on input did not focus it")
	}
	x.send(tea.MouseClickMsg{Button: tea.MouseLeft, Y: 1})
	if c := x.r.View().Cursor; c == nil || c.Y != 1 {
		t.Error("click on output did not focus it")
	}
}

func output(t *testing.T, w int, chunks ...string) []string {
	x := newHarness(t, w, 8)
	for _, c := range chunks {
		io.WriteString(x.r.Output(), c)
		x.flush()
	}
	rows := x.rows()[:7]
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return strings.Split(strings.TrimRight(strings.Join(rows, "\n"), "\n"), "\n")
}

func TestOutputText(t *testing.T) {
	for name, c := range map[string]struct {
		in   []string
		want []string
	}{
		"wrap":                 {[]string{"abcdefghijkl\n"}, []string{"abcdefgh", "ijkl"}},
		"wide":                 {[]string{"abcdefg漢\n"}, []string{"abcdefg", "漢"}},
		"tab":                  {[]string{"a\tb\n"}, []string{"a       ", "b"}},
		"split across writes":  {[]string{"ab", "cd\n", "e"}, []string{"abcd", "e"}},
		"split rune":           {[]string{"caf\xc3", "\xa9\n"}, []string{"café"}},
		"crlf":                 {[]string{"a\r", "\nb\r\n"}, []string{"a", "b"}},
		"carriage return":      {[]string{"10%\r", "50%\r", "99%"}, []string{"99%"}},
		"cursor and erase":     {[]string{"a\x1b[2Kb\x1b[10Cc\x1b[2Jd\n"}, []string{"abcd"}},
		"split escape":         {[]string{"a\x1b[", "31mb\n"}, []string{"ab"}},
		"title":                {[]string{"\x1b]0;title\x07ok\x07\b\n"}, []string{"ok"}},
		"blank lines are kept": {[]string{"a\n\nb\n"}, []string{"a", "", "b"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := output(t, 8, c.in...)
			want := c.want
			if name == "tab" {
				want = []string{"a", "b"} // the tab fills the first row
			}
			if strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("got %q want %q", got, want)
			}
		})
	}
}

func TestStyleCarriesAcrossLinesAndStops(t *testing.T) {
	x := newHarness(t, 8, 6)
	io.WriteString(x.r.Output(), "\x1b[31mred\nstill\x1b[0m\nplain\n")
	x.flush()
	rows := strings.Split(x.r.View().Content, "\n")
	if !strings.Contains(rows[1], "\x1b[31m") || !strings.HasSuffix(strings.TrimRight(rows[1], " "), "\x1b[m") {
		t.Errorf("row 1 = %q", rows[1])
	}
	if strings.Contains(rows[2], "\x1b[31m") {
		t.Errorf("row 2 = %q", rows[2])
	}
}

func TestResizeRewraps(t *testing.T) {
	x := newHarness(t, 8, 6)
	fmt.Fprintln(x.r.Output(), "abcdefghijkl")
	x.flush()
	x.send(tea.WindowSizeMsg{Width: 20, Height: 6})
	if x.top() != "abcdefghijkl" {
		t.Errorf("top = %q", x.top())
	}
}

func TestInputEditing(t *testing.T) {
	x := newHarness(t, 40, 5)
	var got string
	x.r.Line(func(_ context.Context, _ *Session, line string) error { got = line; return nil })
	x.typ("helo wrld")
	x.key(tea.KeyLeft, 0)
	x.key(tea.KeyLeft, 0)
	x.key(tea.KeyLeft, 0)
	x.typ("o")
	x.key('a', tea.ModCtrl)
	x.key(tea.KeyRight, 0)
	x.key(tea.KeyRight, 0)
	x.key(tea.KeyRight, 0)
	x.typ("l")
	x.key('e', tea.ModCtrl)
	x.typ(" 👩‍💻")
	x.key(tea.KeyBackspace, 0) // one whole character
	x.typ("junk")
	x.key('w', tea.ModCtrl)
	x.enter()
	x.pump(x.idle)
	if got != "hello world " {
		t.Errorf("line = %q", got)
	}
}

func TestPasteKeepsNewlines(t *testing.T) {
	x := newHarness(t, 40, 5)
	var got string
	x.r.Line(func(_ context.Context, _ *Session, line string) error { got = line; return nil })
	x.send(tea.PasteMsg{Content: "(define (f)\r\n\t1)\n"})
	if !strings.Contains(x.rows()[4], "(define (f)⏎ 1)") {
		t.Errorf("input row = %q", x.rows()[4])
	}
	x.enter()
	x.pump(x.idle)
	if got != "(define (f)\n\t1)" {
		t.Errorf("line = %q", got)
	}
}

func TestLongInputScrollsSideways(t *testing.T) {
	x := newHarness(t, 10, 4)
	x.typ("abcdefghijklmnop")
	v := x.r.View()
	if got := x.rows()[3]; !strings.HasSuffix(strings.TrimRight(got, " "), "mnop") {
		t.Errorf("input row = %q", got)
	}
	if v.Cursor.X >= 10 {
		t.Errorf("cursor x = %d", v.Cursor.X)
	}
}

// The whole path, through a real tea.Program reading terminal bytes.
func TestRunInAProgram(t *testing.T) {
	in, typed := io.Pipe()
	r := New()
	got := make(chan string, 1)
	r.Line(func(_ context.Context, s *Session, line string) error {
		got <- line
		s.Quit()
		return nil
	})
	done := make(chan error, 1)
	go func() {
		done <- r.Run(context.Background(), tea.WithInput(in), tea.WithOutput(io.Discard),
			tea.WithWindowSize(40, 10))
	}()
	io.WriteString(typed, "hi\r")
	select {
	case line := <-got:
		if line != "hi" {
			t.Errorf("line = %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no line")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("did not quit")
	}
}
