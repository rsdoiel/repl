package repl

import (
	"os/exec"
	"strconv"
	"syscall"
)

// detach keeps console control events of the REPL away from the program.
func detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}

// Windows has no interrupt that can be relied on, so cancel kills.
func interrupt(cmd *exec.Cmd) { kill(cmd) }

// sweep does nothing: once the program has ended its children cannot be found
// by its process id, which may already belong to another.
func sweep(*exec.Cmd) {}

// kill ends the program and its children.
func kill(cmd *exec.Cmd) {
	if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run() != nil {
		cmd.Process.Kill()
	}
}
