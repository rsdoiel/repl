//go:build unix

package repl

import (
	"os/exec"
	"syscall"
)

// detach gives the program its own session, so that it and what it starts can
// be signalled together and cannot write on the terminal behind the screen.
func detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}

// sweep kills what is left of the group after the program has ended.
func sweep(cmd *exec.Cmd) { kill(cmd) }

func interrupt(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGINT) }

func kill(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
