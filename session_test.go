package repl

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func (x *harness) pauseKey()  { x.key(tea.KeyEscape, 0) }
func (x *harness) cancelKey() { x.key('c', tea.ModCtrl) }
func (x *harness) abortKey()  { x.key('\\', tea.ModCtrl) }
func (x *harness) input() string {
	rows := x.rows()
	return rows[len(rows)-1]
}

// stepper runs a command that prints a number each time it is allowed past a
// checkpoint. step lets it go round once.
func stepper(x *harness) (step chan struct{}, ended chan error) {
	step, ended = make(chan struct{}), make(chan error, 1)
	x.r.Line(func(ctx context.Context, s *Session, _ string) error {
		for i := 1; ; i++ {
			select {
			case <-step:
			case <-ctx.Done():
				ended <- ctx.Err()
				return ctx.Err()
			}
			if err := s.Checkpoint(); err != nil {
				ended <- err
				return err
			}
			fmt.Fprintf(s, "step %d\n", i)
		}
	})
	x.typ("go")
	x.enter()
	return step, ended
}

func TestPauseHoldsAtTheCheckpointAndResumes(t *testing.T) {
	x := newHarness(t, 40, 10)
	step, _ := stepper(x)
	step <- struct{}{}
	x.pump(x.has("step 1"))
	x.pauseKey()
	if !strings.HasPrefix(x.input(), "[paused] > ") {
		t.Errorf("input row = %q", x.input())
	}
	step <- struct{}{}
	time.Sleep(20 * time.Millisecond)
	x.flush()
	if strings.Contains(x.screen(), "step 2") {
		t.Fatal("did not pause")
	}
	x.pauseKey()
	x.pump(x.has("step 2"))
	if strings.Contains(x.input(), "paused") {
		t.Errorf("input row = %q", x.input())
	}
}

func TestCancel(t *testing.T) {
	for name, paused := range map[string]bool{"running": false, "paused": true} {
		t.Run(name, func(t *testing.T) {
			x := newHarness(t, 40, 10)
			step, ended := stepper(x)
			step <- struct{}{}
			x.pump(x.has("step 1"))
			if paused {
				x.pauseKey()
				step <- struct{}{}
			}
			x.cancelKey()
			x.pump(x.idle)
			if err := <-ended; !errors.Is(err, context.Canceled) {
				t.Errorf("ended with %v", err)
			}
			s := x.screen()
			if !strings.Contains(s, "step 1") || !strings.Contains(s, "cancelled") || strings.Contains(s, "error:") {
				t.Errorf("screen:\n%s", s)
			}
		})
	}
}

// A handler that ignores cancel is told to stop waiting for by abort. What it
// writes or asks for afterwards is dropped, and another command can run.
func TestAbortDiscardsLaterOutput(t *testing.T) {
	x := newHarness(t, 40, 12)
	release, finished := make(chan struct{}), make(chan struct{})
	x.r.Line(func(_ context.Context, s *Session, line string) error {
		if line != "stuck" {
			fmt.Fprintln(s, "next ran")
			return nil
		}
		fmt.Fprintln(s, "before")
		<-release
		fmt.Fprintln(s, "late")
		s.SetPrompt("late> ")
		s.Bind("ctrl+g", Quit)
		s.Quit()
		close(finished)
		return errors.New("late error")
	})
	x.typ("stuck")
	x.enter()
	x.pump(x.has("before"))
	x.cancelKey()
	x.flush()
	if !x.r.Busy() || !strings.HasPrefix(x.input(), "[cancelling] ") {
		t.Fatalf("busy %v, input %q", x.r.Busy(), x.input())
	}
	x.abortKey()
	if x.r.Busy() || !strings.Contains(x.screen(), "before") || !strings.Contains(x.screen(), "aborted") {
		t.Fatalf("screen:\n%s", x.screen())
	}
	close(release)
	<-finished
	x.typ("again")
	x.enter()
	x.pump(x.has("next ran"))
	x.pump(x.idle)
	x.key('g', tea.ModCtrl)
	if s := x.screen(); strings.Contains(s, "late") || x.r.closed() {
		t.Errorf("screen:\n%s", s)
	}
}

func TestControlKeysDoNothingWhenIdle(t *testing.T) {
	x := newHarness(t, 40, 6)
	x.typ("ab")
	x.pauseKey()
	x.cancelKey()
	x.abortKey()
	if x.input() != "> ab" || x.r.closed() {
		t.Errorf("input = %q", x.input())
	}
}

func TestControlKeysCanBeRebound(t *testing.T) {
	x := newHarness(t, 40, 10)
	x.r.Unbind("ctrl+c")
	x.r.Bind("f8", Cancel)
	_, ended := stepper(x)
	x.cancelKey()
	if strings.Contains(x.input(), "cancelling") {
		t.Fatal("ctrl+c still cancels")
	}
	x.key(tea.KeyF8, 0)
	x.pump(x.idle)
	<-ended
}

// A paused command must not outlive the REPL.
func TestCloseReleasesAPausedCommand(t *testing.T) {
	x := newHarness(t, 40, 10)
	step, ended := stepper(x)
	x.pauseKey()
	step <- struct{}{}
	x.r.Close()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("still waiting at the checkpoint")
	}
}

func TestCheckpointOutsideACommand(t *testing.T) {
	r := New()
	s := r.Output().(*Session)
	if err := s.Checkpoint(); err != nil {
		t.Error(err)
	}
	r.Close()
	if err := s.Checkpoint(); err == nil {
		t.Error("want an error after Close")
	}
}
