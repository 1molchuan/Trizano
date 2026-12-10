package terminal

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// oscUpdate captures terminal status transitions detected from ANSI OSC
// sequences (OSC 7501 agent state, OSC 9 / 777 notifications, OSC 133 shell
// integration prompt/running markers, OSC 0 / 2 window titles).
type oscUpdate struct {
	hasAttention bool
	attention    bool
	reason       string
	hasBusy      bool
	busy         bool
	hasTitle     bool
	title        string
}

// oscScanner incrementally scans raw PTY output bytes for OSC sequences
// terminated by BEL (\x07) or ST (ESC \).
type oscScanner struct {
	state   int // 0=idle, 1=saw ESC, 2=in OSC, 3=in OSC saw ESC
	buf     []byte
	maxSize int
}

func newOSCScanner() *oscScanner {
	return &oscScanner{maxSize: 4096}
}

func (s *oscScanner) Feed(chunk []byte) (out oscUpdate) {
	for _, b := range chunk {
		switch s.state {
		case 0:
			if b == 0x1b { // ESC
				s.state = 1
			}
		case 1:
			if b == ']' { // OSC introducer: ESC ]
				s.state = 2
				s.buf = s.buf[:0]
			} else if b != 0x1b {
				s.state = 0
			}
		case 2:
			switch b {
			case 0x07: // BEL terminator
				out.merge(parseOSCPayload(s.buf))
				s.buf = s.buf[:0]
				s.state = 0
			case 0x1b:
				s.state = 3
			default:
				if len(s.buf) < s.maxSize {
					s.buf = append(s.buf, b)
				}
			}
		case 3:
			if b == '\\' { // ST terminator (ESC \)
				out.merge(parseOSCPayload(s.buf))
			}
			s.buf = s.buf[:0]
			s.state = 0
		}
	}
	return out
}

func (u *oscUpdate) merge(other oscUpdate) {
	if other.hasAttention {
		u.hasAttention = true
		u.attention = other.attention
		u.reason = other.reason
	}
	if other.hasBusy {
		u.hasBusy = true
		u.busy = other.busy
	}
	if other.hasTitle {
		u.hasTitle = true
		u.title = other.title
	}
}

func parseOSCPayload(raw []byte) (out oscUpdate) {
	if len(raw) == 0 {
		return out
	}
	// Strip tmux passthrough wrapper if present (DCS handled outside, but inner OSC comes clean).
	sep := bytes.IndexByte(raw, ';')
	if sep <= 0 {
		return out
	}
	code := string(raw[:sep])
	// Programs print whatever bytes they like; what reaches a proto string
	// must be UTF-8.
	rest := strings.ToValidUTF8(strings.TrimSpace(string(raw[sep+1:])), "\uFFFD")
	switch code {
	case "0", "2":
		// Window title: ESC ] 0 ; <title> BEL (0 also sets the icon name).
		out.hasTitle = true
		out.title = cleanTitle(rest)
	case "7501":
		// Custom agent TUI status protocol (e.g. "waiting:Approve tool", "idle", "busy", or JSON).
		if strings.HasPrefix(rest, "{") {
			var payload struct {
				State   string `json:"state"`
				Status  string `json:"status"`
				Reason  string `json:"reason"`
				Message string `json:"message"`
			}
			if json.Unmarshal([]byte(rest), &payload) == nil {
				st := strings.ToLower(strings.TrimSpace(payload.State))
				if st == "" {
					st = strings.ToLower(strings.TrimSpace(payload.Status))
				}
				reason := strings.TrimSpace(payload.Reason)
				if reason == "" {
					reason = strings.TrimSpace(payload.Message)
				}
				applyAgentState(&out, st, reason)
				return out
			}
		}
		st, reason, _ := strings.Cut(rest, ":")
		applyAgentState(&out, strings.ToLower(strings.TrimSpace(st)), strings.TrimSpace(reason))
	case "9":
		// iTerm2 / Claude Code / Codex notification: ESC ] 9 ; <message> BEL
		// Ignore ConEmu/Windows Terminal progress codes ("9;4;...").
		if rest != "" && !strings.HasPrefix(rest, "4;") {
			out.hasAttention = true
			out.attention = true
			out.reason = trimReason(rest)
		}
	case "777":
		// rxvt/OpenCode notification: ESC ] 777 ; notify ; <title> ; <body> BEL
		if strings.HasPrefix(strings.ToLower(rest), "notify;") {
			parts := strings.SplitN(rest, ";", 3)
			msg := ""
			if len(parts) == 3 && strings.TrimSpace(parts[2]) != "" {
				msg = strings.TrimSpace(parts[2])
			} else if len(parts) >= 2 {
				msg = strings.TrimSpace(parts[1])
			}
			out.hasAttention = true
			out.attention = true
			out.reason = trimReason(msg)
		}
	case "133":
		// FinalTerm / VS Code shell integration:
		// 133;C -> command execution started; 133;D[;exit] or 133;A -> back at prompt.
		marker := rest
		if idx := strings.IndexByte(marker, ';'); idx >= 0 {
			marker = marker[:idx]
		}
		switch strings.ToUpper(strings.TrimSpace(marker)) {
		case "C":
			out.hasBusy = true
			out.busy = true
		case "D", "A":
			out.hasBusy = true
			out.busy = false
		}
	}
	return out
}

func applyAgentState(out *oscUpdate, st, reason string) {
	switch st {
	case "waiting", "attention", "needs_input", "approval", "prompt":
		out.hasAttention = true
		out.attention = true
		out.reason = trimReason(reason)
		out.hasBusy = true
		out.busy = false
	case "busy", "running", "working":
		out.hasAttention = true
		out.attention = false
		out.reason = ""
		out.hasBusy = true
		out.busy = true
	case "idle", "done", "completed", "ready":
		out.hasAttention = true
		out.attention = false
		out.reason = ""
		out.hasBusy = true
		out.busy = false
	}
}

// cleanTitle drops the control characters a program can put in a title.
func cleanTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func trimReason(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= 120 {
		return s
	}
	n := 120
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
