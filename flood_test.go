package repl

import (
	"context"
	"strings"
	"testing"
	"time"
)

var chunk = []byte(strings.Repeat("x", 1023) + "\n")

// flood is a handler that writes until its context ends.
func flood(t *testing.T) (*harness, chan struct{}) {
	x := newHarness(t, 40, 10)
	returned := make(chan struct{})
	x.r.Line(func(ctx context.Context, s *Session, _ string) error {
		defer close(returned)
		for ctx.Err() == nil {
			s.Write(chunk)
		}
		return ctx.Err()
	})
	x.typ("go")
	x.enter()
	time.Sleep(200 * time.Millisecond) // nothing drains meanwhile
	return x, returned
}

func (x *harness) queued() int {
	x.r.mu.Lock()
	defer x.r.mu.Unlock()
	return x.r.queued
}

func wait(t *testing.T, c chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(3 * time.Second):
		t.Fatal("the handler did not return")
	}
}

// A handler that writes faster than the screen is drawn must wait, not fill
// memory, and cancel, abort and Close must still end it.
func TestHandlerFloodIsHeldBack(t *testing.T) {
	x, returned := flood(t)
	if n := x.queued(); n > 2*maxQueued {
		t.Errorf("%d bytes queued", n)
	}
	x.abortKey()
	wait(t, returned)
}

func TestHandlerFloodGoesOnAsTheScreenDraws(t *testing.T) {
	x, returned := flood(t)
	for range 3 {
		x.flush() // takes what is queued
		time.Sleep(50 * time.Millisecond)
		if n := x.queued(); n <= maxQueued {
			t.Fatalf("the handler did not go on: %d bytes queued", n)
		}
	}
	x.r.cancelJob()
	x.pump(x.idle)
	wait(t, returned)
}

func TestCloseReleasesAFlood(t *testing.T) {
	x, returned := flood(t)
	x.r.Close()
	wait(t, returned)
}

// The writer of Output may be used on the program's own goroutine, before Run
// for one, where waiting would never end.
func TestOutputWriterNeverWaits(t *testing.T) {
	x := newHarness(t, 40, 10)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 3 * maxQueued / len(chunk) {
			x.r.Output().Write(chunk)
		}
	}()
	wait(t, done)
}
