package repl

import (
	"context"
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
type Session struct {
	r   *Repl
	job *job // nil for the writer from Repl.Output
}

func (s *Session) context() context.Context {
	if s.job != nil {
		return s.job.ctx
	}
	return s.r.ctx
}

// post queues an event from this session.
func (s *Session) post(e event) {
	e.job = s.job
	s.r.post(e)
}

/** Checkpoint is where a command can be paused. It returns at once unless the
 * user has paused, and then waits for resume, cancel or abort. Call it between
 * steps of long work.
 *
 * Returns:
 *   error — the context's error if the command should stop
 *
 * Example:
 *   for _, file := range files {
 *       if err := s.Checkpoint(); err != nil {
 *           return err
 *       }
 *       process(file)
 *   }
 */
func (s *Session) Checkpoint() error {
	ctx := s.context()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var gate chan struct{}
		if s.job != nil {
			s.r.mu.Lock()
			gate = s.job.gate
			s.r.mu.Unlock()
		}
		if gate == nil {
			return nil
		}
		select {
		case <-gate:
		case <-ctx.Done():
		}
	}
}

/** Write adds text to the output. Colour and style escapes are kept, other
 * escapes are dropped, and a carriage return starts the line again. A command
 * that writes faster than the screen is drawn is made to wait; abort and
 * Close release it. The writer from Repl.Output never waits.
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
	// without a command this may be the program's own goroutine, which is the
	// one that draws: it must not wait for itself
	if s.job != nil {
		s.hold()
	}
	s.post(event{kind: evWrite, text: string(p)})
	return len(p), nil
}

// hold waits while too much output is queued, unless the command was aborted,
// whose output is dropped, or the Repl was closed.
func (s *Session) hold() {
	r := s.r
	for {
		r.mu.Lock()
		full := r.queued > maxQueued && !(s.job != nil && s.job.aborted)
		drained := r.drained
		r.mu.Unlock()
		if !full || r.closed() {
			return
		}
		select {
		case <-drained:
		case <-r.done:
		}
	}
}

/** SetPrompt changes the prompt of the input line.
 *
 * Parameters:
 *   prompt (string) — shown before the input; colour escapes are allowed
 *
 * Example:
 *   s.SetPrompt("llama3 > ")
 */
func (s *Session) SetPrompt(prompt string) { s.post(event{kind: evPrompt, text: prompt}) }

/** Quit ends the REPL, after the output written so far.
 *
 * Example:
 *   if line == "/exit" { s.Quit() }
 */
func (s *Session) Quit() { s.post(event{kind: evQuit}) }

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
	evDone // the command returned err
	evBind // text is the key
	evTheme
)

type event struct {
	kind    eventKind
	text    string
	scope   Scope
	command Command
	theme   Theme
	job     *job
	err     error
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
	if e.job != nil && e.job.aborted {
		r.mu.Unlock()
		return
	}
	r.pending = append(r.pending, e)
	r.queued += len(e.text)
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
	r.queued = 0
	close(r.drained)
	r.drained = make(chan struct{})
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
		case evTheme:
			r.SetTheme(e.theme)
		case evQuit:
			quit = true
		case evDone:
			if e.job == r.job {
				e.job.cancel()
				r.finish(outcome(e.job, e.err))
			}
		}
	}
	return quit
}

// panicError is a command's panic.
type panicError struct{ value any }

func (p panicError) Error() string { return fmt.Sprintf("panic: %v", p.value) }
