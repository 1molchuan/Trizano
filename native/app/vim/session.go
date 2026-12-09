// Adapted from github.com/Licoy/huncrow internal/vim/session.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"slices"
	"strings"
)

// Session owns one view's Vim state and can only be used by one goroutine.
// Its zero value starts in Normal mode. The host owns the register.
type Session struct {
	mode          Mode
	pending       pendingCommand
	promptKind    PromptKind
	promptText    string
	lastQuery     string
	lastDirection Direction
	match         *Match
	message       Message
	cursor        CursorState
	charFind      CharFind
	// scrollLines is the distance of the last half-page command that had a
	// count; zero is half the view.
	scrollLines int
}

// Status returns a snapshot with independent match and message data.
func (s *Session) Status() Status {
	message := s.message
	message.Args = slices.Clone(message.Args)
	return Status{
		Mode:          s.mode,
		PendingKeys:   s.pending.keys,
		Count:         s.pending.countValue(),
		Operator:      s.pending.operator,
		Awaiting:      s.pending.awaiting,
		PromptKind:    s.promptKind,
		PromptText:    s.promptText,
		LastQuery:     s.lastQuery,
		LastDirection: s.lastDirection,
		Match:         cloneMatch(s.match),
		Message:       message,
		Cursor:        s.cursor,
		CharFind:      s.charFind,
	}
}

// ScrollLines is the distance a half-page command moves, zero for half the
// view.
func (s *Session) ScrollLines() int { return s.scrollLines }

// Finish applies the host's execution result. Failed operations can update the
// message while leaving the mode and cursor intact.
func (s *Session) Finish(result Result) {
	s.message = result.Message
	if result.Success && result.Match != nil {
		s.match = cloneMatch(result.Match)
	}
	if !result.Success {
		return
	}
	if result.Mode != nil {
		s.mode = *result.Mode
	}
	if result.Cursor != nil {
		s.cursor = *result.Cursor
	}
}

func cloneMatch(value *Match) *Match {
	if value == nil {
		return nil
	}
	match := *value
	return &match
}

// SetMode puts the session in a mode without a command, as the host does when
// the selection was changed from outside Vim.
func (s *Session) SetMode(mode Mode) {
	s.mode = mode
	s.CancelPending()
}

// CancelPending clears only the unfinished Vim key sequence.
func (s *Session) CancelPending() { s.pending = pendingCommand{} }

// SetPromptText receives the entire current draft from the host's input field.
func (s *Session) SetPromptText(text string) {
	if s.promptKind != PromptNone {
		s.promptText = text
	}
}

// CancelPrompt drops the draft, leaving search history and the view intact.
func (s *Session) CancelPrompt() {
	s.promptKind = PromptNone
	s.promptText = ""
}

// SubmitPrompt consumes an active draft exactly once. Search history is recorded
// on valid submission so navigation can repeat a query that failed to match.
func (s *Session) SubmitPrompt() (Request, bool) {
	kind, text := s.promptKind, s.promptText
	if kind == PromptNone {
		return Request{}, false
	}
	s.CancelPrompt()
	if kind == PromptEx {
		if strings.TrimSpace(text) == "" {
			return Request{}, true
		}
		return s.complete(Request{Kind: RequestAction, PromptKind: kind, PromptText: text})
	}
	if text == "" {
		text = s.lastQuery
	}
	if text == "" {
		return s.reject(NoPreviousSearch)
	}
	direction := Forward
	if kind == PromptBackward {
		direction = Backward
	}
	s.lastQuery, s.lastDirection = text, direction
	return s.startSearch(kind, text, direction)
}

func (s *Session) openPrompt(kind PromptKind) (Request, bool) {
	if s.pending.countValue() != 0 {
		return s.reject(UnsupportedCount, s.pending.keys)
	}
	s.promptKind = kind
	s.message = Message{}
	return Request{}, true
}

func (s *Session) startSearch(kind PromptKind, text string, direction Direction) (Request, bool) {
	s.match = nil
	return s.complete(Request{Kind: RequestSearch, PromptKind: kind, PromptText: text, Direction: direction})
}

func reverse(direction Direction) Direction {
	if direction == Forward {
		return Backward
	}
	return Forward
}

func (s *Session) complete(req Request) (Request, bool) {
	req.Mode = s.mode
	req.Count = s.pending.countValue()
	req.HasCount = req.Count != 0
	if !req.HasCount {
		req.Count = 1
	}
	s.CancelPending()
	s.message = Message{}
	return req, true
}

func (s *Session) reject(code MessageCode, args ...string) (Request, bool) {
	s.CancelPending()
	s.message = Message{Code: code, Args: args}
	return Request{}, true
}
