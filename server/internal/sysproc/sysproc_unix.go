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

// Group is a started command and the processes it starts: a process group
// it leads, which they join unless they make their own.
type Group struct{ cmd *exec.Cmd }

// Start starts cmd as the leader of a process group of its own.
func Start(cmd *exec.Cmd) (*Group, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Group{cmd: cmd}, nil
}

// Terminate asks the group to exit (SIGTERM).
func (g *Group) Terminate() { syscall.Kill(-g.cmd.Process.Pid, syscall.SIGTERM) }

// Kill ends the group (SIGKILL).
func (g *Group) Kill() { syscall.Kill(-g.cmd.Process.Pid, syscall.SIGKILL) }

// Wait waits for the command to exit.
func (g *Group) Wait() error { return g.cmd.Wait() }

// SetDetached starts cmd in a new session detached from the caller's terminal.
func SetDetached(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return nil
}
