//go:build unix

package repl

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestExecWithoutAScreen(t *testing.T) {
	var out strings.Builder
	s := NewSession(context.Background(), &out)
	err := s.Exec(exec.Command("sh", "-c", "echo out; echo err >&2; exit 3"))
	if ExitCode(err) != 3 {
		t.Errorf("%v, code %d", err, ExitCode(err))
	}
	if !strings.Contains(out.String(), "out\n") || !strings.Contains(out.String(), "err\n") {
		t.Errorf("out %q", out.String())
	}
}

func TestExecWithoutAScreenIsCancelled(t *testing.T) {
	var out strings.Builder
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := NewSession(ctx, &out).Exec(exec.Command("sh", "-c", "sleep 30 & wait"))
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 10*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}
