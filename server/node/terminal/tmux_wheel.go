package terminal

import "log/slog"

// The keys the web client sends for the mouse wheel in a tmux terminal
// (web/src/components/panes/terminal/tmuxWheel.ts names the same ones). With
// tmux's own mouse support off, so that drags select text in the client, the
// wheel needs keys of its own: only tmux knows whether a line means its
// history or an arrow key for a full-screen program such as vim.
const (
	wheelUpKey   = "\x1b[1;9001~"
	wheelDownKey = "\x1b[1;9002~"
	// wheelEndKey goes ahead of typed input and leaves the history, if in it.
	wheelEndKey = "\x1b[1;9003~"
)

// tmuxWheelArgs binds the wheel keys on the tmux server, idempotently.
func tmuxWheelArgs() []string {
	args := []string{
		"set-option", "-s", "user-keys[0]", wheelUpKey,
		";", "set-option", "-s", "user-keys[1]", wheelDownKey,
		";", "set-option", "-s", "user-keys[2]", wheelEndKey,
		";", "bind-key", "-n", "User0", "if-shell", "-F", "#{alternate_on}", "send-keys Up", "copy-mode -e ; send-keys -X scroll-up",
		";", "bind-key", "-n", "User1", "if-shell", "-F", "#{alternate_on}", "send-keys Down",
		// Bound to nothing, so that the shell never sees it.
		";", "bind-key", "-n", "User2", "if-shell", "-F", "0", "",
	}
	// Which of the two tables copy mode uses follows from $EDITOR.
	for _, table := range []string{"copy-mode", "copy-mode-vi"} {
		args = append(args,
			";", "bind-key", "-T", table, "User0", "send-keys", "-X", "scroll-up",
			";", "bind-key", "-T", table, "User1", "send-keys", "-X", "scroll-down-and-cancel",
			";", "bind-key", "-T", table, "User2", "send-keys", "-X", "cancel",
		)
	}
	return args
}

// bindTmuxWheel binds the wheel keys on the running tmux server and reports
// whether all of them took. A tmux before 3.0 has no user keys: its terminals
// work, and clients are told not to send the wheel.
func (m *Manager) bindTmuxWheel() bool {
	if out, err := m.tmuxCmd(tmuxWheelArgs()...).CombinedOutput(); err != nil {
		slog.Warn("bind the wheel keys in tmux", "err", err, "output", string(out))
		return false
	}
	return true
}
