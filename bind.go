package repl

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

/** Scope names the viewer a binding belongs to.
 *
 * Example:
 *   r.BindIn(repl.Output, "k", repl.ScrollUp)
 */
type Scope int

const (
	// Input bindings apply while the input line has the focus.
	Input Scope = iota + 1
	// Output bindings apply while the output has the focus.
	Output
	global Scope = 0
)

/** Command is what a key can be bound to: one of the built-in commands, or an
 * application's own, made with Run.
 *
 * Example:
 *   r.Bind("f6", repl.FocusNext)
 */
type Command struct{ do func(*Repl) tea.Cmd }

/** Run makes a Command from a function. Like a line handler it runs in its own
 * goroutine, and its error or panic is printed. While a command is running,
 * the keys of other Run commands do nothing.
 *
 * Parameters:
 *   f (func(context.Context, *Session) error) — the work
 *
 * Returns:
 *   Command — for Bind or BindIn
 *
 * Example:
 *   r.Bind("ctrl+g", repl.Run(func(ctx context.Context, s *repl.Session) error {
 *       _, err := io.WriteString(s, "status\n")
 *       return err
 *   }))
 */
func Run(f func(ctx context.Context, s *Session) error) Command {
	return Command{func(r *Repl) tea.Cmd {
		if r.job == nil {
			r.start(f)
		}
		return nil
	}}
}

// simple makes a built-in command that only changes the model.
func simple(f func(*Repl)) Command {
	return Command{func(r *Repl) tea.Cmd { f(r); return nil }}
}

func edit(f func(*inputViewer)) Command { return simple(func(r *Repl) { f(r.in) }) }

func scroll(f func(*outputViewer)) Command { return simple(func(r *Repl) { f(r.out) }) }

func quit(r *Repl) tea.Cmd {
	r.Close()
	return tea.Quit
}

// The built-in commands. The key given for each is its default binding.
var (
	// Quit ends the REPL. It has no default key; see EndOfInput.
	Quit = Command{quit}
	// EndOfInput quits when the input line is empty, and otherwise deletes the
	// character at the cursor when the input has the focus (ctrl+d).
	EndOfInput = Command{func(r *Repl) tea.Cmd {
		switch {
		case r.in.empty():
			return quit(r)
		case r.focus == Viewer(r.in):
			r.in.deleteForward()
		}
		return nil
	}}
	// Pause holds the running command at its next checkpoint, or resumes it
	// (esc).
	Pause = simple((*Repl).pause)
	// Cancel cancels the running command's context.
	Cancel = simple((*Repl).cancelJob)
	// Abort stops waiting for the running command (ctrl+\).
	Abort = Command{func(r *Repl) tea.Cmd {
		if r.abort() {
			return quit(r)
		}
		return nil
	}}
	// Copy copies the selected output, if any (Output: enter).
	Copy = Command{(*Repl).copySelection}
	// CopyOrCancel copies the selected output, and with nothing selected does
	// what Cancel does (ctrl+c).
	CopyOrCancel = Command{func(r *Repl) tea.Cmd {
		if r.out.selectedText() != "" {
			return r.copySelection()
		}
		r.cancelJob()
		return nil
	}}
	// Paste puts the text last copied into the input line (Input: ctrl+y).
	Paste = simple(func(r *Repl) {
		r.out.deselect()
		r.in.Update(tea.PasteMsg{Content: r.clip})
	})
	// MoveLeft moves the output cursor back a character (Output: left).
	MoveLeft = move(toLeft)
	// MoveRight moves it forward a character (Output: right).
	MoveRight = move(toRight)
	// MoveUp moves it up a row (Output: up).
	MoveUp = move(toAbove)
	// MoveDown moves it down a row (Output: down).
	MoveDown = move(toBelow)
	// MoveTop moves it to the start of the oldest output (Output: home,
	// ctrl+home).
	MoveTop = simple(func(r *Repl) {
		r.out.sel = selection{}
		r.out.toTop()
	})
	// MoveBottom moves it to the end of the newest output, and follows what
	// comes (Output: end, ctrl+end).
	MoveBottom = simple(func(r *Repl) {
		r.out.sel = selection{}
		r.out.toBottom()
	})
	// SelectTop extends the selection to the oldest output (Output:
	// shift+home).
	SelectTop = extend(toTop)
	// SelectBottom extends it to the newest output (Output: shift+end).
	SelectBottom = extend(toBottom)
	// MoveStart moves it to the start of the row (Output: ctrl+a).
	MoveStart = move(toRowStart)
	// MoveEnd moves it to the end of the row (Output: ctrl+e).
	MoveEnd = move(toRowEnd)
	// SelectLeft extends the selection back a character (Output: shift+left).
	SelectLeft = extend(toLeft)
	// SelectRight extends it forward a character (Output: shift+right).
	SelectRight = extend(toRight)
	// SelectUp extends it up a row (Output: shift+up).
	SelectUp = extend(toAbove)
	// SelectDown extends it down a row (Output: shift+down).
	SelectDown = extend(toBelow)
	// SelectStart extends it to the start of the row. It has no default key.
	SelectStart = extend(toRowStart)
	// SelectEnd extends it to the end of the row. It has no default key.
	SelectEnd = extend(toRowEnd)
	// FocusNext moves the focus to the other viewer (shift+tab).
	FocusNext = simple((*Repl).focusNext)

	// Submit sends the input line to the Line handler (Input: enter).
	Submit = simple((*Repl).submit)
	// CursorLeft moves back one character (Input: left, ctrl+b).
	CursorLeft = edit((*inputViewer).left)
	// CursorRight moves forward one character (Input: right, ctrl+f).
	CursorRight = edit((*inputViewer).right)
	// CursorStart moves to the start of the line (Input: home, ctrl+a).
	CursorStart = edit((*inputViewer).home)
	// CursorEnd moves to the end of the line (Input: end, ctrl+e).
	CursorEnd = edit((*inputViewer).end)
	// DeleteBack deletes before the cursor (Input: backspace, ctrl+h).
	DeleteBack = edit((*inputViewer).deleteBack)
	// DeleteForward deletes at the cursor (Input: delete).
	DeleteForward = edit((*inputViewer).deleteForward)
	// DeleteWord deletes the word before the cursor (Input: ctrl+w).
	DeleteWord = edit((*inputViewer).deleteWord)
	// DeleteToStart deletes from the start to the cursor (Input: ctrl+u).
	DeleteToStart = edit((*inputViewer).deleteToStart)
	// DeleteToEnd deletes from the cursor to the end (Input: ctrl+k).
	DeleteToEnd = edit((*inputViewer).deleteToEnd)

	// PageUp shows older output (pgup).
	PageUp = scroll(func(v *outputViewer) { v.scroll(-v.page()) })
	// PageDown shows newer output (pgdown).
	PageDown = scroll(func(v *outputViewer) { v.scroll(v.page()) })
	// ScrollUp moves back one row. It has no default key.
	ScrollUp = scroll(func(v *outputViewer) { v.scroll(-1) })
	// ScrollDown moves forward one row. It has no default key.
	ScrollDown = scroll(func(v *outputViewer) { v.scroll(1) })
	// ScrollTop shows the oldest output. It has no default key.
	ScrollTop = scroll((*outputViewer).toTop)
	// ScrollBottom follows the newest output. It has no default key.
	ScrollBottom = scroll((*outputViewer).toBottom)
)

type bindings map[Scope]map[string]Command

func (b bindings) set(scope Scope, key string, c Command) {
	if c.do == nil {
		delete(b[scope], key)
		return
	}
	if b[scope] == nil {
		b[scope] = map[string]Command{}
	}
	b[scope][key] = c
}

func defaultBindings() bindings {
	b := bindings{}
	for scope, keys := range map[Scope]map[string]Command{
		global: {
			"ctrl+d": EndOfInput, "shift+tab": FocusNext,
			"esc": Pause, "ctrl+c": CopyOrCancel, "ctrl+\\": Abort,
			"pgup": PageUp, "pgdown": PageDown,
			gestureMiddle: RunWord, gestureCtrlClick: RunWord,
			gestureDouble: ShowActions,
		},
		Input: {
			"enter": Submit,
			"left":  CursorLeft, "ctrl+b": CursorLeft,
			"right": CursorRight, "ctrl+f": CursorRight,
			"home": CursorStart, "ctrl+a": CursorStart,
			"end": CursorEnd, "ctrl+e": CursorEnd,
			"backspace": DeleteBack, "ctrl+h": DeleteBack,
			"delete": DeleteForward,
			"ctrl+y": Paste,
			"ctrl+w": DeleteWord, "ctrl+u": DeleteToStart, "ctrl+k": DeleteToEnd,
		},
		Output: {
			"left": MoveLeft, "right": MoveRight,
			"up": MoveUp, "down": MoveDown,
			"home": MoveTop, "end": MoveBottom,
			"ctrl+a": MoveStart, "ctrl+e": MoveEnd,
			"ctrl+home": MoveTop, "ctrl+end": MoveBottom,
			"enter": Copy, "space": ShowActions,
			"shift+left": SelectLeft, "shift+right": SelectRight,
			"shift+up": SelectUp, "shift+down": SelectDown,
			"shift+home": SelectTop, "shift+end": SelectBottom,
		},
	} {
		for key, c := range keys {
			b.set(scope, key, c)
		}
	}
	return b
}

/** Bind binds a key in every viewer, replacing any command it had there. A
 * viewer's own binding wins over this one, and the input line takes plain
 * characters as text. Call it before Run; a handler uses Session.Bind.
 *
 * Mouse gestures on the output are bound the same way, by the names "middle",
 * "right-click", "ctrl+click", "alt+click" and "double" (a double click or
 * double tap). The command acts on the selection if the pointer is inside it,
 * and otherwise on the word under the pointer.
 *
 * Parameters:
 *   key (string) — a Bubble Tea key name, such as "ctrl+g", "alt+x" or "f6",
 *     or a gesture
 *   c (Command) — a built-in command or one from Run
 *
 * Example:
 *   r.Bind("ctrl+q", repl.Quit)
 */
func (r *Repl) Bind(key string, c Command) { r.keys.set(global, key, c) }

/** BindIn binds a key in one viewer. Call it before Run.
 *
 * Parameters:
 *   scope (Scope) — Input or Output
 *   key (string) — a Bubble Tea key name
 *   c (Command) — a built-in command or one from Run
 *
 * Example:
 *   r.BindIn(repl.Output, "k", repl.ScrollUp)
 */
func (r *Repl) BindIn(scope Scope, key string, c Command) { r.keys.set(scope, key, c) }

/** Unbind removes a key's binding for every viewer, default or not. Bindings
 * made in one viewer stay; see UnbindIn.
 *
 * Parameters:
 *   key (string) — a Bubble Tea key name
 *
 * Example:
 *   r.Unbind("ctrl+d")
 */
func (r *Repl) Unbind(key string) { r.keys.set(global, key, Command{}) }

/** UnbindIn removes a key's binding in one viewer.
 *
 * Parameters:
 *   scope (Scope) — Input or Output
 *   key (string) — a Bubble Tea key name
 *
 * Example:
 *   r.UnbindIn(repl.Input, "ctrl+k")
 */
func (r *Repl) UnbindIn(scope Scope, key string) { r.keys.set(scope, key, Command{}) }

/** Bind is Repl.Bind for a running command.
 *
 * Example:
 *   s.Bind("f2", accept)
 */
func (s *Session) Bind(key string, c Command) { s.BindIn(global, key, c) }

/** BindIn is Repl.BindIn for a running command.
 *
 * Example:
 *   s.BindIn(repl.Input, "ctrl+y", accept)
 */
func (s *Session) BindIn(scope Scope, key string, c Command) {
	s.post(event{kind: evBind, scope: scope, text: key, command: c})
}

/** Unbind is Repl.Unbind for a running command.
 *
 * Example:
 *   s.Unbind("f2")
 */
func (s *Session) Unbind(key string) { s.BindIn(global, key, Command{}) }

/** UnbindIn is Repl.UnbindIn for a running command.
 *
 * Example:
 *   s.UnbindIn(repl.Input, "ctrl+y")
 */
func (s *Session) UnbindIn(scope Scope, key string) { s.BindIn(scope, key, Command{}) }

// press runs what the key is bound to: the focused viewer's binding first, then,
// unless it is text for the input line, the global one.
func (r *Repl) press(msg tea.KeyPressMsg) tea.Cmd {
	scope := Output
	if r.focus == Viewer(r.in) {
		scope = Input
	}
	key := msg.String()
	if c, ok := r.keys[scope][key]; ok {
		return c.do(r)
	}
	if scope == Input && msg.Key().Text != "" {
		r.out.deselect()
		return r.in.Update(msg)
	}
	if c, ok := r.keys[global][key]; ok {
		return c.do(r)
	}
	return nil
}
