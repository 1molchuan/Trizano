// Ported from github.com/Licoy/huncrow internal/lsp/messages.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// maxServerTextRunes bounds the text of a server's message or progress,
	// as huncrow does.
	maxServerTextRunes = 200
	// serverMessageWindow is how long the same message is not passed on
	// again, as huncrow has it.
	serverMessageWindow = 10 * time.Second
	messageError        = 1
	messageWarning      = 2
)

func (m *Manager) messageNotification(r *run, params json.RawMessage) error {
	var notice struct {
		Type    int     `json:"type"`
		Message *string `json:"message"`
	}
	if err := json.Unmarshal(params, &notice); err != nil {
		return err
	}
	if notice.Message != nil && (notice.Type == messageError || notice.Type == messageWarning) {
		m.serverMessage(r, notice.Type == messageError, *notice.Message)
	}
	return nil
}

// serverMessage passes an error or warning of a server on to the leases of
// its workspace, unless it said the same within serverMessageWindow.
func (m *Manager) serverMessage(r *run, isErr bool, message string) {
	s := r.srv
	// Hash the full text so very long messages do not stay in memory.
	key := sha256.Sum256([]byte(message))
	now := m.clock.Now()
	if previous, ok := s.recent[key]; ok && now.Sub(previous) < serverMessageWindow {
		return
	}
	for k, previous := range s.recent {
		if now.Sub(previous) >= serverMessageWindow {
			delete(s.recent, k)
		}
	}
	s.recent[key] = now
	ev := &nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Message{Message: &nodev1.LanguageServerMessage{
		Server: s.spec.Name, Error: isErr, Text: truncateServerText(message),
	}}}
	for l := range s.space.leases {
		l.out.push(ev, "")
	}
}

func truncateServerText(text string) string {
	count := 0
	for end := range text {
		if count == maxServerTextRunes {
			return strings.Clone(text[:end])
		}
		count++
	}
	return text
}
