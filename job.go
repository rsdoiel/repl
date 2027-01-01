package repl

import "context"

// job is one running command.
type job struct {
	ctx    context.Context
	cancel context.CancelFunc

	// Guarded by Repl.mu.
	aborted bool          // later events are dropped
	gate    chan struct{} // set while paused, closed to resume

	// Belongs to the program's goroutine.
	cancelled bool
}

// pause holds the running command at its next checkpoint, or lets it go on.
func (r *Repl) pause() {
	j := r.job
	if j == nil || j.cancelled {
		return
	}
	r.mu.Lock()
	if j.gate == nil {
		j.gate = make(chan struct{})
		r.in.status = "[paused] "
	} else {
		close(j.gate)
		j.gate = nil
		r.in.status = ""
	}
	r.mu.Unlock()
}

// cancelJob ends the command's context. A paused command leaves its checkpoint.
func (r *Repl) cancelJob() {
	j := r.job
	if j == nil {
		return
	}
	j.cancelled = true
	r.in.status = "[cancelling] "
	j.cancel()
}

// abort stops waiting for the running command. What it had already written is
// shown; anything later is dropped.
func (r *Repl) abort() (quit bool) {
	j := r.job
	if j == nil {
		return false
	}
	r.mu.Lock()
	j.aborted = true
	r.mu.Unlock()
	j.cancel()
	r.killProcesses(j)
	quit = r.drain()
	if r.job == j {
		r.finish("aborted")
	}
	return quit
}

// finish frees the Repl for the next command and prints how the last ended.
func (r *Repl) finish(note string) {
	r.job = nil
	r.in.status = ""
	r.out.endLine()
	if note != "" {
		r.out.write(note + "\n")
	}
}
