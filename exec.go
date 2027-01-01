package repl

import (
	"io"
	"os/exec"
	"time"
)

// maxQueued is how much output may wait to be drawn before the program or
// command writing it is made to wait.
const maxQueued = 1 << 20

/** Exec runs an external program, showing what it writes, and returns when it
 * has ended. Cancel interrupts the program and what it started (on Windows it
 * kills them); abort and Close kill them. The program has no terminal, and its
 * input is empty unless cmd.Stdin is set. Pause does not stop it.
 *
 * Parameters:
 *   cmd (*exec.Cmd) — from exec.Command, not yet started. Stdout and Stderr go to
 *     the session where unset; SysProcAttr and WaitDelay are adjusted
 *
 * Returns:
 *   error — as from cmd.Run, or the context's error if the command was
 *     cancelled or aborted
 *
 * Example:
 *   err := s.Exec(exec.Command("git", "status"))
 */
func (s *Session) Exec(cmd *exec.Cmd) error {
	ctx := s.context()
	if err := ctx.Err(); err != nil {
		return err
	}
	var w io.Writer = &processWriter{s}
	if s.r == nil {
		w = s
	}
	if cmd.Stdout == nil {
		cmd.Stdout = w
	}
	if cmd.Stderr == nil {
		cmd.Stderr = w
	}
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = time.Second
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	if s.r != nil {
		defer s.track(cmd)()
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if ctx.Err() == nil {
			return err
		}
	case <-ctx.Done():
		interrupt(cmd)
		<-done
	}
	sweep(cmd) // whatever the program left behind
	return ctx.Err()
}

// track records a program so that abort and Close can kill it, and returns
// what forgets it.
func (s *Session) track(cmd *exec.Cmd) (forget func()) {
	r := s.r
	r.mu.Lock()
	r.processes[cmd] = s.job
	late := r.closed() || s.job != nil && s.job.aborted
	r.mu.Unlock()
	if late {
		kill(cmd)
	}
	return func() {
		r.mu.Lock()
		delete(r.processes, cmd)
		r.mu.Unlock()
	}
}

// killProcesses kills the programs of one command, or all of them for nil.
func (r *Repl) killProcesses(j *job) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for cmd, owner := range r.processes {
		if j == nil || owner == j {
			kill(cmd)
		}
	}
}

// processWriter holds a program back while too much of its output is queued.
type processWriter struct{ s *Session }

func (w *processWriter) Write(p []byte) (int, error) {
	w.s.hold()
	w.s.post(event{kind: evWrite, text: string(p)})
	return len(p), nil
}
