package session

import (
	"regexp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Token is a delegation to an agent, or a link to a session, written in a
// message as markdown (DelegationToken): its place in the text, in bytes,
// and what it names.
type Token struct {
	Start, End int
	// Delegate tells a delegation from a session's link.
	Delegate bool
	Label    string
	Node     string
	// Agent and Workspace ("" for the session's own) are a delegation's,
	// Session a link's resource name.
	Agent, Workspace, Session string
}

var tokenRE = regexp.MustCompile(`\[#([^\]]+)\]\(trizano-delegate://([^/\s)]+)/([^?\s)]+)(?:\?ws=([^\s)]+))?\)|\[@([^\]]+)\]\(trizano-session://([^/\s)]+)/(sessions/[^\s)]+)\)`)

// Tokens are the delegations and session links of a text, in its order
// (parseDelegationSegments).
func Tokens(text string) []Token {
	var out []Token
	for _, m := range tokenRE.FindAllStringSubmatchIndex(text, -1) {
		part := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return text[m[2*i]:m[2*i+1]]
		}
		if m[2] >= 0 {
			out = append(out, Token{Start: m[0], End: m[1], Delegate: true, Label: part(1), Node: part(2), Agent: part(3), Workspace: part(4)})
		} else {
			out = append(out, Token{Start: m[0], End: m[1], Label: part(5), Node: part(6), Session: part(7)})
		}
	}
	return out
}

// DelegationBadge is a token drawn in the text: its agent's mark or a
// session's icon, and its name, in the kind's color, unframed, at size, the
// text's 0.9 (max-w-72, gap-0.5, medium).
func DelegationBadge(t Token, size float32) ui.Element {
	color := theme.SessionLinkText
	if t.Delegate {
		color = theme.DelegateText
	}
	return ui.Row().Style(s.Gap(2), s.MaxWidth(288), s.FontSize(size), s.FontWeight(s.Medium), s.TextColor(color)).Children(func() {
		if t.Delegate {
			icon.Agent(t.Agent, 14)
		} else {
			icon.Of(icon.MessageSquare, 14)
		}
		ui.Text(t.Label).Style(oneLine)
	})
}
