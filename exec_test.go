//go:build unix

package repl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// shell runs script as the command of a new harness.
func shell(t *testing.T, script string) (*harness, chan error) {
	x := newHarness(t, 60, 20)
	result := make(chan error, 1)
	x.r.Line(func(_ context.Context, s *Session, _ string) error {
		err := s.Exec(exec.Command("sh", "-c", script))
		result <- err
		return err
	})
	x.typ("go")
	x.enter()
	return x, result
}

// child waits for the script to print "pid N" and returns N.
func child(x *harness) int {
	var pid int
	x.pump(func() bool {
		for _, row := range x.rows() {
			if v, ok := strings.CutPrefix(strings.TrimSpace(row), "pid "); ok {
				pid, _ = strconv.Atoi(v)
			}
		}
		return pid > 0
	})
	return pid
}

func gone(t *testing.T, pid int) {
	t.Helper()
	for range 300 {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		// A killed process may wait a moment to be reaped.
		if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil && strings.Contains(string(b), ") Z ") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("process %d is still running", pid)
}

func TestExecShowsOutput(t *testing.T) {
	x, result := shell(t, "echo out; echo err >&2; exit 3")
	x.pump(x.has("error: exit status 3"))
	var exit *exec.ExitError
	if err := <-result; !errors.As(err, &exit) {
		t.Errorf("err = %v", err)
	}
	if !x.has("out")() || !x.has("err")() {
		t.Errorf("screen:\n%s", x.screen())
	}
}

func TestExecCancelInterruptsTheGroup(t *testing.T) {
	x, result := shell(t, "sleep 30 & echo pid $!; wait")
	pid := child(x)
	x.cancelKey()
	x.pump(x.has("cancelled"))
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	// A shell's background job ignores the interrupt; it is killed once the
	// shell has ended.
	gone(t, pid)
}

func TestExecAbortKillsTheGroup(t *testing.T) {
	x, result := shell(t, "trap '' INT; sleep 30 & echo pid $!; wait")
	pid := child(x)
	x.cancelKey()
	time.Sleep(50 * time.Millisecond)
	x.flush()
	if !x.r.Busy() {
		t.Fatal("a process that ignores the interrupt should still be running")
	}
	x.abortKey()
	gone(t, pid)
	select {
	case <-result:
	case <-time.After(3 * time.Second):
		t.Fatal("Exec did not return")
	}
}

func TestExecCloseKillsTheGroup(t *testing.T) {
	x, _ := shell(t, "trap '' INT; sleep 30 & echo pid $!; wait")
	pid := child(x)
	x.r.Close()
	gone(t, pid)
}

// A program that writes faster than the screen is drawn must wait, not fill
// memory, and abort must still stop it.
func TestExecFloodIsHeldBack(t *testing.T) {
	x, result := shell(t, "yes")
	time.Sleep(200 * time.Millisecond) // nothing drains meanwhile
	x.r.mu.Lock()
	queued := x.r.queued
	x.r.mu.Unlock()
	if queued > 2*maxQueued {
		t.Errorf("%d bytes queued", queued)
	}
	x.abortKey()
	select {
	case <-result:
	case <-time.After(3 * time.Second):
		t.Fatal("Exec did not return")
	}
}

func TestExecNotStarted(t *testing.T) {
	x := newHarness(t, 60, 6)
	x.r.Line(func(_ context.Context, s *Session, _ string) error {
		return s.Exec(exec.Command("no-such-program-here"))
	})
	x.typ("go")
	x.enter()
	x.pump(x.has("error: exec:"))
}
