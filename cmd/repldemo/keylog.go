package main

// A way to see which keys reach a program, for working out key bindings. It
// uses only repl's public API: the Repl is a tea.Model, so another model can
// wrap it and look at each message before passing it on. If a key you press is
// not in the log, the terminal or the desktop took it and no binding can see
// it.

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rsdoiel/repl"
)

const logName = "repldemo.log"

// keyLog records input events in a file while it is on. The "log" command
// turns it on and off from the command's goroutine, so it is locked.
type keyLog struct {
	path string
	mu   sync.Mutex
	file *os.File // nil when off
}

// toggle turns the log on or off and reports which it is now.
func (l *keyLog) toggle() (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return false, err
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	l.file = f
	return true, nil
}

// record writes one line for a key, mouse, paste or size message. A key's name
// is the one Bind takes. Pasted text is counted, not copied.
func (l *keyLog) record(msg tea.Msg) {
	var text string
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		text = "key " + msg.String()
	case tea.MouseClickMsg:
		text = mouse("click", tea.Mouse(msg))
	case tea.MouseMotionMsg:
		text = mouse("motion", tea.Mouse(msg))
	case tea.MouseReleaseMsg:
		text = mouse("release", tea.Mouse(msg))
	case tea.MouseWheelMsg:
		text = mouse("wheel", tea.Mouse(msg))
	case tea.PasteMsg:
		text = fmt.Sprintf("paste %d bytes", len(msg.Content))
	case tea.WindowSizeMsg:
		text = fmt.Sprintf("size %dx%d", msg.Width, msg.Height)
	default:
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		fmt.Fprintf(l.file, "%s %s\n", time.Now().Format("15:04:05.000"), text)
	}
}

func mouse(what string, m tea.Mouse) string {
	name := m.String() // the button, with any modifiers
	return fmt.Sprintf("mouse %s %s at %d,%d", what, name, m.X, m.Y)
}

// logged is the Repl with the log in front of it.
type logged struct {
	r   *repl.Repl
	log *keyLog
}

func (m logged) Init() tea.Cmd  { return m.r.Init() }
func (m logged) View() tea.View { return m.r.View() }

func (m logged) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.log.record(msg)
	_, cmd := m.r.Update(msg)
	return m, cmd
}

// show runs the wrapped Repl. It does what Repl.Run does.
func show(ctx context.Context) error {
	l := &keyLog{path: logName}
	r := demo(l)
	defer r.Close()
	_, err := tea.NewProgram(logged{r, l}, tea.WithContext(ctx)).Run()
	return err
}
