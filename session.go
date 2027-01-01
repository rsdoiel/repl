package repl

import (
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"
)

/** Session is what a running command writes to. It is an io.Writer and its
 * methods are safe for use from several goroutines.
 *
 * Example:
 *   fmt.Fprintln(s, "working")
 */
type Session struct{ r *Repl }

/** Write adds text to the output. Colour and style escapes are kept, other
 * escapes are dropped, and a carriage return starts the line again.
 *
 * Parameters:
 *   p ([]byte) — UTF-8 text; it may end part way through a line or a character
 *
 * Returns:
 *   int — len(p)
 *   error — always nil
 *
 * Example:
 *   fmt.Fprintf(s, "%d files\n", n)
 */
func (s *Session) Write(p []byte) (int, error) {
	s.r.post(event{kind: evWrite, text: string(p)})
	return len(p), nil
}

/** SetPrompt changes the prompt of the input line.
 *
 * Parameters:
 *   prompt (string) — shown before the input; colour escapes are allowed
 *
 * Example:
 *   s.SetPrompt("llama3 > ")
 */
func (s *Session) SetPrompt(prompt string) { s.r.post(event{kind: evPrompt, text: prompt}) }

/** Quit ends the REPL, after the output written so far.
 *
 * Example:
 *   if line == "/exit" { s.Quit() }
 */
func (s *Session) Quit() { s.r.post(event{kind: evQuit}) }

/** Output is a writer to the output that lasts as long as the Repl, for a
 * library that takes its output stream once, before any command runs.
 *
 * Returns:
 *   io.Writer — behaves as Session.Write does
 *
 * Example:
 *   w, err := wil.New(ctx, wil.WithStreams(nil, r.Output(), r.Output()))
 */
func (r *Repl) Output() io.Writer { return &Session{r: r} }

type eventKind int

const (
	evWrite eventKind = iota
	evPrompt
	evQuit
	evDone // the handler returned; text is its error line, if any
	evBind // text is the key
)

type event struct {
	kind    eventKind
	text    string
	scope   Scope
	command Command
}

// eventsMsg says events are waiting. Handlers queue rather than send, so the
// Repl needs no *tea.Program and works inside another model.
type eventsMsg struct{ r *Repl }

// post queues an event. It never blocks.
func (r *Repl) post(e event) {
	if r.closed() {
		return
	}
	r.mu.Lock()
	r.pending = append(r.pending, e)
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Repl) wait() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-r.wake:
			return eventsMsg{r: r}
		case <-r.done:
			return nil
		}
	}
}

// drain applies the queued events and reports whether to quit.
func (r *Repl) drain() bool {
	r.mu.Lock()
	events := r.pending
	r.pending = nil
	r.mu.Unlock()
	quit := false
	for _, e := range events {
		switch e.kind {
		case evWrite:
			r.out.write(e.text)
		case evPrompt:
			r.in.prompt = e.text
		case evBind:
			r.keys.set(e.scope, e.text, e.command)
		case evQuit:
			quit = true
		case evDone:
			r.busy = false
			r.out.endLine()
			if e.text != "" {
				r.out.write(e.text + "\n")
			}
		}
	}
	return quit
}

func fmtPanic(p any) string { return fmt.Sprintf("panic: %v", p) }
