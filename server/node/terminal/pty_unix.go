//go:build !windows

package terminal

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"syscall"

	"github.com/creack/pty"
)

// loginShell is the user's login shell.
func loginShell() []string {
	return []string{cmp.Or(os.Getenv("SHELL"), "/bin/sh"), "-l"}
}

// unixPTY is cmd on a pty, leading its session and process group.
type unixPTY struct {
	*os.File
	cmd *exec.Cmd
}

func startPTY(cmd *exec.Cmd, s size) (ptyProcess, error) {
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: s.Cols, Rows: s.Rows})
	if err != nil {
		return nil, err
	}
	return &unixPTY{File: f, cmd: cmd}, nil
}

func (p *unixPTY) Resize(s size) error {
	return pty.Setsize(p.File, &pty.Winsize{Cols: s.Cols, Rows: s.Rows})
}

// HangUp sends SIGHUP to the shell's process group, which its jobs share
// unless they made their own.
func (p *unixPTY) HangUp() bool {
	return errors.Is(syscall.Kill(-p.cmd.Process.Pid, syscall.SIGHUP), syscall.ESRCH)
}

func (p *unixPTY) Kill() { syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL) }

func (p *unixPTY) Wait() int {
	p.cmd.Wait()
	return p.cmd.ProcessState.ExitCode()
}
