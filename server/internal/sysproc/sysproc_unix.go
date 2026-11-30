//go:build !windows

package sysproc

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// LockExclusive acquires a non-blocking exclusive lock on f.
// It returns (false, nil) when another process already holds the lock.
func LockExclusive(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return false, err
}

// SetProcessGroup places cmd into its own process group so child trees can be
// terminated together.
func SetProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// SetDetached starts cmd in a new session detached from the caller's terminal.
func SetDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// TerminateGroup sends SIGTERM to cmd's process group.
func TerminateGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}

// KillGroup sends SIGKILL to cmd's process group.
func KillGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// HangUpGroup sends SIGHUP to cmd's process group and reports whether the
// group had already exited (ESRCH).
func HangUpGroup(cmd *exec.Cmd) bool {
	if cmd == nil || cmd.Process == nil {
		return true
	}
	return errors.Is(syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP), syscall.ESRCH)
}
