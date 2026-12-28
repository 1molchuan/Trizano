//go:build !windows

package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	promptPoll = 20 * time.Millisecond
	// editorWait covers a slow rc file of a shell known to edit its line
	// itself; plainWait is for one that may never do so, such as dash.
	editorWait = 10 * time.Second
	plainWait  = 500 * time.Millisecond
)

// awaitPrompt waits until the shell reads a command line. A line editor
// switches the tty's echo and line mode off right before it draws its prompt.
// Output is no sign of it: a login shell may print a window title or a
// greeting long before. A shell without a line editor is not waited for
// long, as only the tty echoes there and nothing shows twice.
func (m *Manager) awaitPrompt(t *Terminal, shell string) {
	tty, err := m.shellTTY(t)
	if err != nil {
		return // the shell is gone already
	}
	if t.tmuxSession != "" {
		defer tty.Close()
	}
	wait := plainWait
	switch filepath.Base(shell) {
	case "bash", "zsh", "fish":
		wait = editorWait
	}
	deadline := time.After(wait)
	for !editingLine(tty) {
		select {
		case <-time.After(promptPoll):
		case <-deadline:
			return
		case <-t.done:
			return
		}
	}
}

// shellTTY is the terminal the shell itself is on: in tmux the pane's, not
// the one its client runs on.
func (m *Manager) shellTTY(t *Terminal) (*os.File, error) {
	if t.tmuxSession == "" {
		return t.proc.(*unixPTY).File, nil
	}
	out, err := m.tmuxCmd("display-message", "-p", "-t", t.tmuxSession, "#{pane_tty}").Output()
	if err != nil {
		return nil, err
	}
	return os.OpenFile(strings.TrimSpace(string(out)), os.O_RDONLY|syscall.O_NOCTTY, 0)
}

func editingLine(tty *os.File) bool {
	conn, err := tty.SyscallConn()
	if err != nil {
		return false
	}
	editing := false
	// Not Fd, which would switch the pty the terminal reads from to blocking mode.
	_ = conn.Control(func(fd uintptr) {
		mode, err := unix.IoctlGetTermios(int(fd), getTermios)
		editing = err == nil && mode.Lflag&(unix.ICANON|unix.ECHO) == 0
	})
	return editing
}
