package discussion

import (
	"sort"
	"strings"
	"unicode"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// ParseMentions finds participant IDs explicitly addressed with @name or @id in
// text. Longest candidate aliases are checked first so names containing spaces
// or parentheses (e.g. "@Claude (架构师)") match cleanly.
func ParseMentions(text string, participants []*nodev1.DiscussionParticipant) []string {
	if !strings.ContainsAny(text, "@＠") || len(participants) == 0 {
		return nil
	}
	type alias struct {
		token string
		id    string
	}
	var aliases []alias
	for _, p := range participants {
		if name := strings.TrimSpace(p.Name); name != "" {
			aliases = append(aliases, alias{token: strings.ToLower(name), id: p.Id})
		}
		if id := strings.TrimSpace(p.Id); id != "" {
			aliases = append(aliases, alias{token: strings.ToLower(id), id: p.Id})
		}
	}
	sort.Slice(aliases, func(i, j int) bool {
		return len(aliases[i].token) > len(aliases[j].token)
	})

	lower := strings.ToLower(text)
	seen := make(map[string]bool)
	var out []string

	for i := 0; i < len(lower); {
		if lower[i] == '@' || strings.HasPrefix(lower[i:], "＠") {
			// Skip email-like substrings such as foo@bar.
			if i > 0 && isMentionWordByte(lower[i-1]) {
				i++
				continue
			}
			sepLen := 1
			if strings.HasPrefix(lower[i:], "＠") {
				sepLen = len("＠")
			}
			rest := lower[i+sepLen:]
			matched := false
			for _, a := range aliases {
				if strings.HasPrefix(rest, a.token) && mentionBoundaryAfter(rest[len(a.token):]) {
					if !seen[a.id] {
						seen[a.id] = true
						out = append(out, a.id)
					}
					i += sepLen + len(a.token)
					matched = true
					break
				}
			}
			if !matched {
				i += sepLen
			}
			continue
		}
		i++
	}
	return out
}

func isMentionWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_' || b == '.'
}

func mentionBoundaryAfter(s string) bool {
	if s == "" {
		return true
	}
	r := []rune(s)[0]
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case ',', '.', ':', ';', '!', '?', ')', ']', '}', '，', '。', '：', '；', '！', '？', '、', '）':
		return true
	}
	return false
}
