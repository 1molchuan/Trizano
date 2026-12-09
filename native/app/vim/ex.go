// Adapted from github.com/Licoy/huncrow internal/vim/ex.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"strconv"
	"strings"
)

// Action is an application intent from a complete Ex command.
type Action uint8

const (
	ActionNone Action = iota
	Save
	Close
	SaveAndClose
	GoToLine
)

// Ex is a parsed Ex command; Line, from 1, is GoToLine's.
type Ex struct {
	Action Action
	Line   int
}

// ParseEx accepts the entire submitted text after the colon: :w, :q, :wq, :x
// and a line number. A blank command has no action, and an unknown command
// never yields a partial one.
func ParseEx(text string) (Ex, error) {
	command := strings.TrimSpace(text)
	switch command {
	case "":
		return Ex{}, nil
	case "w":
		return Ex{Action: Save}, nil
	case "q":
		return Ex{Action: Close}, nil
	case "wq", "x":
		return Ex{Action: SaveAndClose}, nil
	}
	if line, err := strconv.Atoi(command); err == nil && line >= 0 {
		return Ex{Action: GoToLine, Line: max(1, line)}, nil
	}
	return Ex{}, commandError(NotEditorCommand, command)
}
