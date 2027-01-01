// Package repl: A Go module for creating and running REPL interfaces in a terminal, with keyboard and mouse input
//
// A Repl is a full screen Bubble Tea model with an output viewer above an input
// line. Register a Line handler, then call Run:
//
//	r := repl.New(repl.WithPrompt("> "))
//	r.Line(func(ctx context.Context, s *repl.Session, line string) error {
//		fmt.Fprintf(s, "you typed %s\n", line)
//		return nil
//	})
//	err := r.Run(ctx)
//
// A Registry holds named commands, called verbs, typed after a prefix such as
// "/". Its Handler wraps a line handler, and NewSession and Registry.Script run
// the same verbs without the screen:
//
//	reg := repl.NewRegistry("/")
//	reg.Add(repl.Verb{Name: "greet", Help: "say hello", Run: greet})
//	r.Line(reg.Handler(ask))
//
// A new Repl has default key bindings, which Bind and Unbind change or remove.
// By default Shift+Tab moves the focus between the viewers, PgUp and PgDn
// scroll the output and Ctrl+D on an empty input line quits. A left click also
// moves the focus and the wheel also scrolls.
//
// Output is selected by dragging, or from the keyboard: with the output focused
// the arrows, Home and End move a cursor and Shift with them selects.
// Home and End go to the oldest and newest output. With text selected Ctrl+C copies it, as does
// Enter while the output has the focus, and
// Ctrl+Y puts the last copy in the input line.
//
// A middle click or Ctrl+click on the output runs the word under the pointer,
// or the selection if the click is inside it: by default the Line handler is
// given it, as if typed. The focus stays where it was, so you can carry on
// typing. Action adds to what can be done with such text.
//
// A double click or double tap on a word, or releasing a drag, opens a bar of
// actions beside the selection, as does Space while the output has the focus.
// Click a button, or move to it with Left and Right and press Enter; the focus
// then goes back to where it was before the bar opened. Esc closes
// the bar; so do other keys, clicks and the wheel, which then do what they
// usually do.
//
// While a command runs, Esc pauses it at its next Session.Checkpoint (and
// resumes it), Ctrl+C cancels its context, and Ctrl+\ aborts it: the Repl stops
// waiting and drops what it writes later. A Go handler that ignores cancel may
// still be running after an abort, alongside the next command, so anything the
// two share must be safe for that.
package repl

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

const (
	defaultPrompt     = "> "
	defaultScrollback = 10000
	wheelRows         = 3
)

/** LineHandler runs one line of input. It runs in its own goroutine, one at a
 * time. A returned error, or a panic, is printed to the output.
 *
 * Parameters:
 *   ctx (context.Context) — done when the REPL closes
 *   s (*Session) — where the command writes
 *   line (string) — the input; pasted text may hold newlines
 *
 * Returns:
 *   error — printed as "error: ..."
 *
 * Example:
 *   var h repl.LineHandler = func(ctx context.Context, s *repl.Session, line string) error {
 *       _, err := io.WriteString(s, line+"\n")
 *       return err
 *   }
 */
type LineHandler func(ctx context.Context, s *Session, line string) error

/** Option sets how New makes a Repl.
 *
 * Example:
 *   r := repl.New(repl.WithPrompt("wil> "))
 */
type Option func(*Repl)

/** WithPrompt sets the first prompt. It may hold colour escapes.
 *
 * Parameters:
 *   prompt (string) — shown before the input
 *
 * Returns:
 *   Option — for New
 *
 * Example:
 *   r := repl.New(repl.WithPrompt("harvey> "))
 */
func WithPrompt(prompt string) Option { return func(r *Repl) { r.in.prompt = prompt } }

/** WithScrollback sets how many lines of output are kept.
 *
 * Parameters:
 *   lines (int) — at least 1; the default is 10000
 *
 * Returns:
 *   Option — for New
 *
 * Example:
 *   r := repl.New(repl.WithScrollback(1000))
 */
func WithScrollback(lines int) Option { return func(r *Repl) { r.out.max = max(lines, 1) } }

/** Repl is a REPL screen. It is a tea.Model, so it can be run with Run or
 * placed inside another Bubble Tea program. A program that embeds it must call
 * Init, pass on messages it does not know (the Repl's own are among them), send
 * the size of the Repl's area as a tea.WindowSizeMsg, make mouse positions
 * relative to that area, and call Close when done.
 *
 * Example:
 *   r := repl.New()
 *   err := r.Run(context.Background())
 */
type Repl struct {
	in       *inputViewer
	out      *outputViewer
	focus    Viewer
	width    int
	height   int
	job      *job // the running command, or nil
	handler  LineHandler
	complete func(string) bool // nil: every input is complete
	actions  map[string]ActionHandler
	added    []string // the names of actions that are not built in, in order
	keys     bindings
	clip     string // the text last copied
	now      func() time.Time
	last     lastClick
	// pointing is set while a command runs for a mouse gesture.
	pointing bool
	bar      *actionBar // nil when closed
	// back is where the focus was before the bar was opened; pressing a button
	// returns it there.
	back  Viewer
	theme Theme

	mu      sync.Mutex
	pending []event
	queued  int           // bytes of text in pending
	drained chan struct{} // closed and replaced when pending is taken
	// processes are the programs Exec is running, and their commands.
	processes map[*exec.Cmd]*job
	wake      chan struct{}
	done      chan struct{}
	once      sync.Once
	ctx       context.Context
	cancel    context.CancelFunc
}

/** New makes a Repl.
 *
 * Parameters:
 *   opts (...Option) — WithPrompt, WithScrollback
 *
 * Returns:
 *   *Repl — ready for Line and Run
 *
 * Example:
 *   r := repl.New()
 */
func New(opts ...Option) *Repl {
	r := &Repl{
		in:   &inputViewer{prompt: defaultPrompt},
		out:  &outputViewer{max: defaultScrollback, follow: true, method: ansi.WcWidth},
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
		keys: defaultBindings(),
		now:  time.Now,

		drained:   make(chan struct{}),
		processes: map[*exec.Cmd]*job{},
	}
	for _, o := range opts {
		o(r)
	}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.setFocus(r.in)
	return r
}

/** Line registers the handler for a whole line of input. Call it before Run.
 *
 * Parameters:
 *   h (LineHandler) — replaces any earlier handler
 *
 * Example:
 *   r.Line(func(ctx context.Context, s *repl.Session, line string) error { return nil })
 */
func (r *Repl) Line(h LineHandler) { r.handler = h }

/** Complete says how to tell a whole input from one that goes on. While the
 * function says an input is not complete, Enter puts a newline at the cursor
 * and nothing is sent. Without it every input is complete. It is asked on the
 * program's goroutine, so it must be quick. Text run by the Run action is sent
 * as it is. Call it before Run.
 *
 * Parameters:
 *   complete (func(string) bool) — the whole input line; nil sends every line
 *
 * Example:
 *   r.Complete(func(line string) bool {
 *       return !strings.HasSuffix(line, `\`)
 *   })
 */
func (r *Repl) Complete(complete func(string) bool) { r.complete = complete }

/** Busy reports whether a handler is running. Like the rest of the model it
 * belongs to the program's goroutine; do not call it from a handler.
 *
 * Returns:
 *   bool — true from Enter until the handler's return is processed
 *
 * Example:
 *   if r.Busy() { status = "working" }
 */
func (r *Repl) Busy() bool { return r.job != nil }

/** Run shows the Repl until it quits, then closes it.
 *
 * Parameters:
 *   ctx (context.Context) — ends the program and cancels the handler
 *   opts (...tea.ProgramOption) — passed to tea.NewProgram
 *
 * Returns:
 *   error — from the Bubble Tea program
 *
 * Example:
 *   err := r.Run(ctx)
 */
func (r *Repl) Run(ctx context.Context, opts ...tea.ProgramOption) error {
	r.cancel()
	r.ctx, r.cancel = context.WithCancel(ctx)
	defer r.Close()
	_, err := tea.NewProgram(r, append([]tea.ProgramOption{tea.WithContext(ctx)}, opts...)...).Run()
	return err
}

/** Close cancels the running handler, kills the programs Exec started and
 * discards later output. It is safe to call more than once.
 *
 * Example:
 *   defer r.Close()
 */
func (r *Repl) Close() {
	r.once.Do(func() {
		close(r.done)
		r.cancel()
		r.killProcesses(nil)
	})
}

func (r *Repl) closed() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

/** Init starts listening for what handlers write. It is part of tea.Model.
 *
 * Returns:
 *   tea.Cmd — waits for the next output
 *
 * Example:
 *   cmd := r.Init()
 */
func (r *Repl) Init() tea.Cmd { return r.wait() }

/** Update handles a Bubble Tea message. It is part of tea.Model.
 *
 * Parameters:
 *   msg (tea.Msg) — a key, mouse, paste, size or internal message
 *
 * Returns:
 *   tea.Model — the Repl
 *   tea.Cmd — the next command, or nil
 *
 * Example:
 *   _, cmd := r.Update(msg)
 */
func (r *Repl) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case eventsMsg:
		if msg.r != r || r.closed() {
			return r, nil
		}
		if r.drain() {
			r.Close()
			return r, tea.Quit
		}
		return r, r.wait()
	case tea.WindowSizeMsg:
		r.width, r.height = msg.Width, msg.Height
		r.out.SetSize(msg.Width, max(msg.Height-1, 0))
		r.in.SetSize(msg.Width, 1)
	case tea.ColorProfileMsg:
		r.out.noColor = msg.Profile <= colorprofile.ASCII
	case tea.ModeReportMsg:
		// Follow Bubble Tea's width method (mode 2027).
		if msg.Mode == ansi.ModeUnicodeCore && !msg.Value.IsNotRecognized() && !msg.Value.IsPermanentlyReset() {
			r.out.setMethod(ansi.GraphemeWidth)
			r.in.method = ansi.GraphemeWidth
		}
	case tea.KeyPressMsg:
		if r.barShown() {
			if cmd, used := r.barKey(msg); used {
				return r, cmd
			}
		}
		r.bar = nil
		return r, r.press(msg)
	case tea.PasteMsg:
		r.bar = nil
		r.out.deselect()
		return r, r.in.Update(msg)
	case tea.MouseClickMsg:
		return r, r.mouseClick(msg)
	case tea.MouseMotionMsg:
		if msg.Button == tea.MouseLeft {
			if msg.X != r.last.col || msg.Y != r.last.row {
				r.last = lastClick{}
			}
			r.out.drag(msg.X, msg.Y)
		}
	case tea.MouseReleaseMsg:
		dragged := r.out.sel.dragging && r.out.sel.active
		r.out.drop()
		if dragged {
			r.openBar(false)
		}
	case tea.MouseWheelMsg:
		r.last, r.bar = lastClick{}, nil
		return r, r.out.Update(msg)
	}
	return r, nil
}

/** View draws the output above the input line. It is part of tea.Model.
 *
 * Returns:
 *   tea.View — full screen, with the mouse reported
 *
 * Example:
 *   v := r.View()
 */
func (r *Repl) View() tea.View {
	var rows []string
	if r.width > 0 && r.height > 0 {
		if r.height > 1 {
			rows = append(rows, strings.Split(r.withBar(r.out.View()), "\n")...)
		}
		line := r.in.View()
		if r.theme.Plain {
			line = colorless(line)
		}
		rows = append(rows, line)
	}
	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen = true
	v.ForegroundColor, v.BackgroundColor = r.theme.Text, r.theme.Background
	v.MouseMode = tea.MouseModeCellMotion
	if len(rows) > 0 {
		// The bar may cover the output cursor, and has its own highlight.
		hidden := r.barShown() && r.focus == Viewer(r.out)
		if c := r.focus.Cursor(); c != nil && !hidden {
			if r.focus == Viewer(r.in) {
				c.Y += r.height - 1
				r.theme.InputCursor.apply(c)
			}
			v.Cursor = c
		}
	}
	return v
}

func (r *Repl) focusNext() {
	if r.focus == Viewer(r.in) {
		r.setFocus(r.out)
	} else {
		r.setFocus(r.in)
	}
}

func (r *Repl) setFocus(v Viewer) {
	if r.focus != nil {
		r.focus.SetFocus(false)
	}
	r.focus = v
	v.SetFocus(true)
}

// submit starts the handler for the input line. While one runs, the line stays.
func (r *Repl) submit() {
	if r.job != nil {
		return
	}
	line := r.in.text()
	if r.complete != nil && !r.complete(line) {
		r.out.deselect() // as typing does
		r.in.insert("\n")
		return
	}
	r.in.clear()
	r.runLine(line)
}

// runLine shows line after the prompt, as if typed, and gives it to the Line
// handler. No command may be running.
func (r *Repl) runLine(line string) {
	r.out.deselect()
	r.out.endLine()
	r.out.write(r.in.prompt + line + "\x1b[m\n")
	r.out.follow = true
	if h := r.handler; h != nil {
		r.start(func(ctx context.Context, s *Session) error { return h(ctx, s, line) })
	}
}

// start runs f in its own goroutine, as the running command.
func (r *Repl) start(f func(context.Context, *Session) error) {
	j := &job{}
	j.ctx, j.cancel = context.WithCancel(r.ctx)
	r.job = j
	s := &Session{r: r, job: j}
	go func() {
		var err error
		defer func() {
			if p := recover(); p != nil {
				err = panicError{p}
			}
			r.post(event{kind: evDone, job: j, err: err})
		}()
		err = f(j.ctx, s)
	}()
}

// outcome is the line printed when a command returns, if any.
func outcome(j *job, err error) string {
	var p panicError
	switch {
	case errors.As(err, &p):
		return p.Error()
	case j.cancelled && (err == nil || errors.Is(err, context.Canceled)):
		return "cancelled"
	case err != nil:
		return "error: " + err.Error()
	}
	return ""
}
