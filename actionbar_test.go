package repl

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// barAt is the screen row the action bar starts on, and that row without its
// spaces at the end; -1 with no bar.
func (x *harness) barAt() (int, string) {
	for i, row := range x.rows() {
		if strings.Contains(row, "[Run]") {
			return i, strings.TrimRight(row, " ")
		}
	}
	return -1, ""
}

func (x *harness) open() bool {
	row, _ := x.barAt()
	return row >= 0
}

func (x *harness) double(col, row int) {
	clock := time.Unix(100, 0)
	x.r.now = func() time.Time { return clock }
	x.press(col, row, tea.MouseLeft, 0)
	x.press(col, row, tea.MouseLeft, 0)
}

// button clicks on a button of the bar.
func (x *harness) button(name string) tea.Cmd {
	x.t.Helper()
	for i, row := range x.rows() {
		if col := strings.Index(row, "["+name+"]"); col >= 0 {
			return x.press(col+1, i, tea.MouseLeft, 0)
		}
	}
	x.t.Fatalf("no %q button:\n%s", name, x.screen())
	return nil
}

const barText = "see main.go now\nnext line"

func TestDoubleClickOpensTheBarBelowTheWord(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.double(6, 0)
	if row, s := x.barAt(); row != 1 || s != "    [Run] [Copy]" {
		t.Errorf("bar at %d = %q", row, s)
	}
	if m := x.marked(); m != "main.go" {
		t.Errorf("marked %q", m)
	}
}

func TestADragOpensTheBarAndAClickDoesNot(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.click(1, 0)
	x.release(1, 0)
	if x.open() {
		t.Fatalf("a click opened it:\n%s", x.screen())
	}
	x.drag(0, 0, 3, 1)
	if row, _ := x.barAt(); row != 2 {
		t.Errorf("bar at %d:\n%s", row, x.screen())
	}
}

func TestTheBarGoesAboveWhenThereIsNoRoomBelow(t *testing.T) {
	x, _ := words(t, 40, 5, "a\nb\nc\nlast word")
	x.double(0, 3)
	if row, _ := x.barAt(); row != 2 {
		t.Errorf("bar at %d:\n%s", row, x.screen())
	}
}

func TestTheBarStaysOnTheScreen(t *testing.T) {
	x, _ := words(t, 20, 10, "0123456789 abcdefg")
	x.double(17, 0)
	if row, s := x.barAt(); row != 1 || s != "        [Run] [Copy]" {
		t.Errorf("bar at %d = %q", row, s)
	}
}

func TestTheBarWraps(t *testing.T) {
	x, _ := words(t, 14, 10, "word")
	x.r.Action("Explain", given("e"))
	x.r.Action("AVeryLongActionName", given("l"))
	x.double(0, 0)
	rows := x.rows()
	for i, want := range []string{"[Run] [Copy]", "[Explain]", "[AVeryLongAct…"} {
		if got := strings.TrimRight(rows[i+1], " "); got != want {
			t.Errorf("row %d = %q, want %q", i+1, got, want)
		}
	}
}

func TestClickingAButtonRunsItsAction(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.r.Action("Open", given("open"))
	x.double(6, 0)
	x.button("Open")
	x.pump(x.has("open got main.go"))
	if x.open() || x.marked() != "" {
		t.Errorf("still open or marked:\n%s", x.screen())
	}
}

func TestTheCopyButton(t *testing.T) {
	x, got := words(t, 40, 10, barText)
	x.double(6, 0)
	x.button("Copy")
	if x.r.clip != "main.go" || x.open() || ranWith(x, got) != "" {
		t.Errorf("clip %q:\n%s", x.r.clip, x.screen())
	}
}

func TestClickBetweenButtonsOnlyCloses(t *testing.T) {
	for name, col := range map[string]int{"gap": 9, "before": 1, "after": 30} {
		t.Run(name, func(t *testing.T) {
			x, got := words(t, 40, 10, barText)
			x.double(6, 0)
			x.press(col, 1, tea.MouseLeft, 0)
			if x.open() || x.marked() != "" || ranWith(x, got) != "" {
				t.Errorf("marked %q:\n%s", x.marked(), x.screen())
			}
		})
	}
}

func TestMiddleClickOnTheBarDoesNotReachTheText(t *testing.T) {
	x, got := words(t, 40, 10, barText)
	x.double(6, 0)
	x.middle(1, 1)
	if s := ranWith(x, got); s != "" || x.open() {
		t.Errorf("ran %q", s)
	}
}

// keyed opens the bar from the keyboard on the drag of "see".
func keyed(t *testing.T) (*harness, chan string) {
	x, got := words(t, 40, 10, barText)
	x.drag(0, 0, 2, 0)
	x.key(tea.KeyEscape, 0)
	x.key(tea.KeySpace, 0)
	return x, got
}

func TestSpaceOpensTheBarWithRunHighlighted(t *testing.T) {
	x, got := keyed(t)
	if m := x.marked(); m != "see|[Run]" {
		t.Errorf("marked %q", m)
	}
	x.key(tea.KeyEnter, 0)
	if s := ranWith(x, got); s != "see" || x.open() {
		t.Errorf("ran %q", s)
	}
}

func TestArrowsMoveAroundTheBar(t *testing.T) {
	x, _ := keyed(t)
	for _, step := range []struct {
		key  rune
		want string
	}{{tea.KeyRight, "see|[Copy]"}, {tea.KeyRight, "see|[Run]"}, {tea.KeyLeft, "see|[Copy]"}} {
		x.key(step.key, 0)
		if m := x.marked(); m != step.want {
			t.Fatalf("marked %q, want %q", m, step.want)
		}
	}
	x.key(tea.KeyEnter, 0)
	if x.r.clip != "see" {
		t.Errorf("clip %q", x.r.clip)
	}
}

func TestSpaceWithNothingSelectedTakesTheCursorWord(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.click(5, 0)
	x.release(5, 0)
	x.key(tea.KeySpace, 0)
	if !x.open() || !strings.HasPrefix(x.marked(), "main.go") {
		t.Errorf("marked %q:\n%s", x.marked(), x.screen())
	}
}

func TestSpaceInTheInputLineIsText(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.typ("a b")
	if x.open() || !strings.Contains(x.input(), "a b") {
		t.Errorf("input %q", x.input())
	}
}

func TestEnterStillCopiesAfterADrag(t *testing.T) {
	x, got := words(t, 40, 10, barText)
	x.drag(0, 0, 2, 0)
	if m := x.marked(); m != "see" {
		t.Errorf("marked %q", m)
	}
	x.key(tea.KeyEnter, 0)
	if x.r.clip != "see" || x.open() || ranWith(x, got) != "" {
		t.Errorf("clip %q", x.r.clip)
	}
}

func TestArrowThenEnterAfterADrag(t *testing.T) {
	x, got := words(t, 40, 10, barText)
	x.drag(0, 0, 2, 0)
	x.key(tea.KeyRight, 0)
	if m := x.marked(); m != "see|[Run]" {
		t.Errorf("marked %q", m)
	}
	x.key(tea.KeyEnter, 0)
	if s := ranWith(x, got); s != "see" {
		t.Errorf("ran %q", s)
	}
}

func TestEscOnlyClosesTheBar(t *testing.T) {
	x, _ := words(t, 40, 10, "word\n")
	release := make(chan struct{})
	defer close(release)
	x.r.Line(func(context.Context, *Session, string) error { <-release; return nil })
	x.typ("go")
	x.enter()
	x.double(0, 0)
	x.key(tea.KeyEscape, 0)
	if x.open() || strings.Contains(x.input(), "paused") || x.marked() != "word" {
		t.Errorf("input %q:\n%s", x.input(), x.screen())
	}
	x.key(tea.KeyEscape, 0)
	if !strings.Contains(x.input(), "paused") {
		t.Errorf("input %q", x.input())
	}
}

func TestOtherKeysCloseTheBarAndDoTheirJob(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.drag(0, 0, 2, 0)
	if s := x.copied(); s != "see" || x.open() {
		t.Errorf("ctrl+c copied %q", s)
	}
	x.drag(0, 0, 2, 0)
	x.key(tea.KeyRight, tea.ModShift)
	if x.open() || x.marked() != "see " {
		t.Errorf("shift+right marked %q", x.marked())
	}
}

func TestTypingClosesABarOpenedFromTheInput(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.r.Bind("right-click", ShowActions)
	x.press(5, 0, tea.MouseRight, 0)
	if !x.open() || x.r.focus != Viewer(x.r.in) {
		t.Fatalf("not open, or focus moved:\n%s", x.screen())
	}
	x.typ("z")
	if x.open() || !strings.Contains(x.input(), "> z") {
		t.Errorf("input %q:\n%s", x.input(), x.screen())
	}
}

func TestMouseAndPasteCloseTheBar(t *testing.T) {
	for name, tc := range map[string]struct {
		do   func(*harness)
		want string
	}{
		"middle elsewhere": {func(x *harness) { x.middle(1, 2) }, ""},
		"wheel":            {func(x *harness) { x.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp}) }, ""},
		"paste":            {func(x *harness) { x.send(tea.PasteMsg{Content: "p"}) }, ""},
		"input line":       {func(x *harness) { x.press(1, 9, tea.MouseLeft, 0) }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			x, _ := words(t, 40, 10, "see main.go now\n\nnext")
			x.double(6, 0)
			tc.do(x)
			if x.open() {
				t.Errorf("still open:\n%s", x.screen())
			}
		})
	}
}

func TestClickElsewhereStillDoesItsJob(t *testing.T) {
	x, got := words(t, 40, 10, "see main.go now\n\nnext")
	x.double(6, 0)
	x.middle(1, 2)
	if s := ranWith(x, got); s != "next" {
		t.Errorf("ran %q", s)
	}
}

func TestOnlyCopyWorksWhileACommandRuns(t *testing.T) {
	x, got := words(t, 40, 10, "word\n")
	x.r.Action("Open", given("open"))
	release := make(chan struct{})
	x.r.Line(func(context.Context, *Session, string) error { <-release; return nil })
	x.typ("go")
	x.enter()
	x.double(0, 0)
	x.button("Run")
	x.button("Open")
	if !x.open() {
		t.Fatalf("a dead button closed the bar:\n%s", x.screen())
	}
	x.key(tea.KeyRight, 0)
	if m := x.marked(); m != "word|[Copy]" {
		t.Errorf("marked %q", m)
	}
	x.key(tea.KeyRight, 0) // there is nowhere else to go
	x.key(tea.KeyEnter, 0)
	if x.r.clip != "word" || x.open() {
		t.Errorf("clip %q", x.r.clip)
	}
	close(release)
	if s := ranWith(x, got); s != "" || strings.Contains(x.screen(), "open got") {
		t.Errorf("ran %q", s)
	}
}

func TestNoBarOnBlankSpace(t *testing.T) {
	x, _ := words(t, 40, 10, barText)
	x.click(5, 0)
	x.release(5, 0) // the cursor is on a word
	x.double(30, 0)
	if x.open() {
		t.Errorf("open:\n%s", x.screen())
	}
}
