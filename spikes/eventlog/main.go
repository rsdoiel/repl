// Spike (b) of PL-0001: record what a terminal or touch device really sends.
// Throwaway code.
//
//	go run ./eventlog LABEL     # e.g. LABEL = tablet-termius
//
// Every event is shown and appended to events-LABEL.log. Press q to quit.
package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

const help = `Try each, then press q to quit. Note anything that did nothing.
 1 tap/click a word        6 middle click, Ctrl+click
 2 double tap the word     7 Alt+x  Ctrl+x  Ctrl+Shift+x  Cmd/Super+x
 3 drag across words       8 Esc  Ctrl+C  Ctrl+\
 4 swipe up and down       9 press c, then paste somewhere else
 5 long press             10 type: café 漢字 🚀
word word word word word word word word`

type model struct {
	log    *os.File
	lines  []string
	height int
	start  time.Time
	last   time.Time // previous click
	lx, ly int
}

func (m *model) add(format string, a ...any) {
	s := fmt.Sprintf("%7.3f ", time.Since(m.start).Seconds()) + fmt.Sprintf(format, a...)
	fmt.Fprintln(m.log, s)
	m.lines = append(m.lines, s)
	if len(m.lines) > 200 {
		m.lines = m.lines[100:]
	}
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		k := msg.Key()
		m.add("key press %q code=%U mod=%d text=%q", msg.String(), k.Code, k.Mod, k.Text)
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "c":
			m.add("asked the terminal to copy %q", "repl-clipboard-test")
			return m, tea.SetClipboard("repl-clipboard-test")
		}
	case tea.MouseClickMsg:
		now := time.Now()
		if !m.last.IsZero() && now.Sub(m.last) < time.Second {
			m.add("  gap since last click %dms, moved dx=%d dy=%d",
				now.Sub(m.last).Milliseconds(), msg.X-m.lx, msg.Y-m.ly)
		}
		m.last, m.lx, m.ly = now, msg.X, msg.Y
		m.add("mouse click   %v x=%d y=%d mod=%d", msg.Button, msg.X, msg.Y, msg.Mod)
	case tea.MouseReleaseMsg:
		m.add("mouse release %v x=%d y=%d mod=%d", msg.Button, msg.X, msg.Y, msg.Mod)
	case tea.MouseMotionMsg:
		m.add("mouse motion  %v x=%d y=%d mod=%d", msg.Button, msg.X, msg.Y, msg.Mod)
	case tea.MouseWheelMsg:
		m.add("mouse wheel   %v x=%d y=%d mod=%d", msg.Button, msg.X, msg.Y, msg.Mod)
	case tea.PasteMsg:
		m.add("paste %q", msg.Content)
	case tea.WindowSizeMsg:
		m.height = msg.Height
		m.add("window %dx%d", msg.Width, msg.Height)
	case tea.KeyboardEnhancementsMsg:
		m.add("keyboard enhancements flags=%d disambiguation=%v", msg.Flags, msg.SupportsKeyDisambiguation())
	case tea.ModeReportMsg:
		m.add("mode report mode=%v value=%v", msg.Mode, msg.Value)
	case tea.ColorProfileMsg, tea.EnvMsg:
		// not interesting, and EnvMsg would copy the environment into the log
	default:
		m.add("other %T", msg)
	}
	return m, nil
}

func (m *model) View() tea.View {
	n := max(m.height-strings.Count(help, "\n")-2, 1)
	tail := m.lines[max(len(m.lines)-n, 0):]
	v := tea.NewView(help + "\n\n" + strings.Join(tail, "\n"))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func main() {
	if len(os.Args) != 2 || strings.ContainsAny(os.Args[1], `/\`) || strings.HasPrefix(os.Args[1], "-") {
		fmt.Fprintln(os.Stderr, "usage: eventlog LABEL")
		os.Exit(2)
	}
	name := "events-" + os.Args[1] + ".log"
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "eventlog:", err)
		os.Exit(73)
	}
	defer f.Close()
	m := &model{log: f, start: time.Now()}
	m.add("start %s %s/%s TERM=%s TERM_PROGRAM=%s ssh=%v", time.Now().Format(time.RFC3339),
		runtime.GOOS, runtime.GOARCH, os.Getenv("TERM"), os.Getenv("TERM_PROGRAM"), os.Getenv("SSH_TTY") != "")
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "eventlog:", err)
		os.Exit(74)
	}
	fmt.Println("wrote", name)
}
