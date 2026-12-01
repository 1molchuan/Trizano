//go:build !windows

package terminal

import (
	"errors"
	"os/exec"
	"syscall"
)

// hangUpGroup sends SIGHUP to the process group the shell leads, the
// pty's session, and reports whether it had already exited.
func hangUpGroup(cmd *exec.Cmd) bool {
	return errors.Is(syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP), syscall.ESRCH)
}

// killGroup sends SIGKILL to the process group the shell leads.
func killGroup(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
