package discussion

import (
	"strings"
	"unicode"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

const metaMarker = "<!-- discussion-meta -->"

// ParsedMeta holds the structured footer extracted from a participant's reply.
type ParsedMeta struct {
	Body       string
	Stance     string
	Confidence string // "high" | "medium" | "low" | ""
	Status     nodev1.DiscussionVoteStatus
	Parsed     bool
}

// ParseMeta extracts the trailing discussion-meta block (tolerating Chinese
// colons, code fences, bullet prefixes, and case differences) and strips it
// from the display body. Parse failures safely fall back to CONTINUE so hard
// round/budget limits always govern termination.
func ParseMeta(raw string) ParsedMeta {
	text := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if text == "" {
		return ParsedMeta{Status: nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE}
	}

	// Search from the LAST occurrence of the marker directly in text (without
	// strings.ToLower on the whole string, which can change UTF-8 byte lengths
	// for characters such as 'İ' and shift slice offsets).
	if idx := lastMetaMarkerIndex(text); idx >= 0 {
		prefix := text[:idx]
		tail := text[idx:]

		// If the marker sits immediately after an opening fence line, include that fence in strip range.
		stripStart := idx
		trimmedPrefix := strings.TrimRight(prefix, " \t\n")
		if nl := strings.LastIndex(trimmedPrefix, "\n"); nl >= 0 {
			prevLine := strings.TrimSpace(trimmedPrefix[nl+1:])
			if strings.HasPrefix(prevLine, "```") {
				stripStart = nl
			}
		} else if strings.HasPrefix(strings.TrimSpace(trimmedPrefix), "```") {
			stripStart = 0
		}

		// Strip leading marker line and optional closing fence.
		if endComment := strings.Index(tail, "-->"); endComment >= 0 {
			block := tail[endComment+3:]
			if closeFence := strings.Index(block, "\n```"); closeFence >= 0 {
				block = block[:closeFence]
			} else if strings.HasSuffix(strings.TrimSpace(block), "```") {
				block = strings.TrimSuffix(strings.TrimSpace(block), "```")
			}

			meta := parseMetaLines(block)
			if meta.Parsed {
				meta.Body = strings.TrimSpace(text[:stripStart])
				return meta
			}
			// Marker existed (e.g., template echoed with placeholders), strip block only if
			// it wasn't the entire content, and fall back safely to CONTINUE.
			body := strings.TrimSpace(text[:stripStart])
			if body == "" {
				body = text
			}
			return ParsedMeta{
				Body:   body,
				Status: nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE,
			}
		}
	}

	// Fallback 1: check trailing lines for bare STANCE/CONFIDENCE/STATUS key-values
	// or a standalone trailing "PASS" line.
	lines := strings.Split(text, "\n")
	lastNonEmpty := len(lines) - 1
	for lastNonEmpty >= 0 && strings.TrimSpace(lines[lastNonEmpty]) == "" {
		lastNonEmpty--
	}
	if lastNonEmpty >= 0 {
		lastLine := strings.TrimSpace(stripDecorators(lines[lastNonEmpty]))
		if strings.EqualFold(lastLine, "PASS") {
			return ParsedMeta{
				Body:   strings.TrimSpace(strings.Join(lines[:lastNonEmpty], "\n")),
				Status: nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS,
				Parsed: true,
			}
		}
	}

	// Check up to last 4 lines for unlabeled key:value metadata footer.
	tailStart := max(0, len(lines)-4)
	if meta := parseMetaLines(strings.Join(lines[tailStart:], "\n")); meta.Parsed && meta.hasTrailingStructure(lines[tailStart:]) {
		cut := tailStart
		for cut < len(lines) && !isMetaLine(lines[cut]) {
			cut++
		}
		meta.Body = strings.TrimSpace(strings.Join(lines[:cut], "\n"))
		return meta
	}

	return ParsedMeta{
		Body:   text,
		Status: nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE,
	}
}

func lastMetaMarkerIndex(text string) int {
	pos := len(text)
	for {
		idx := strings.LastIndex(text[:pos], "<!--")
		if idx < 0 {
			return -1
		}
		end := strings.Index(text[idx:], "-->")
		if end >= 0 {
			inside := strings.TrimSpace(text[idx+4 : idx+end])
			if strings.EqualFold(inside, "discussion-meta") {
				return idx
			}
		}
		pos = idx
	}
}

func (m ParsedMeta) hasTrailingStructure(lines []string) bool {
	matched := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isMetaLine(line) {
			matched++
		}
	}
	return matched >= 2
}

func isMetaLine(line string) bool {
	k, _, ok := splitMetaKV(line)
	if !ok {
		return false
	}
	switch k {
	case "stance", "立场", "结论", "confidence", "置信度", "status", "状态":
		return true
	default:
		return false
	}
}

func parseMetaLines(block string) ParsedMeta {
	res := ParsedMeta{
		Status: nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE,
	}
	var gotAny bool
	for _, rawLine := range strings.Split(block, "\n") {
		k, v, ok := splitMetaKV(rawLine)
		if !ok {
			continue
		}
		if isPlaceholderValue(v) {
			continue
		}
		switch k {
		case "stance", "立场", "结论":
			if v != "" {
				if strings.EqualFold(v, "PASS") {
					res.Status = nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS
				} else {
					res.Stance = trimStance(v)
				}
				gotAny = true
			}
		case "confidence", "置信度":
			if c := parseConfidence(v); c != "" {
				res.Confidence = c
				gotAny = true
			}
		case "status", "状态":
			if st, valid := parseVoteStatus(v); valid {
				res.Status = st
				gotAny = true
			}
		}
	}
	res.Parsed = gotAny
	return res
}

func splitMetaKV(line string) (key, val string, ok bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "```") {
		return "", "", false
	}
	s = strings.TrimLeft(s, "-*• \t")
	// Normalize full-width Chinese colon to ASCII colon for the first delimiter.
	idxASCII := strings.IndexByte(s, ':')
	idxCN := strings.Index(s, "：")
	var idx, sepLen int
	switch {
	case idxASCII >= 0 && (idxCN < 0 || idxASCII < idxCN):
		idx, sepLen = idxASCII, 1
	case idxCN >= 0:
		idx, sepLen = idxCN, len("：")
	default:
		return "", "", false
	}
	key = strings.ToLower(strings.TrimSpace(stripDecorators(s[:idx])))
	val = strings.TrimSpace(stripDecorators(s[idx+sepLen:]))
	return key, val, key != ""
}

func stripDecorators(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "*_`\"'“”")
	return strings.TrimSpace(s)
}

func isPlaceholderValue(v string) bool {
	if v == "" {
		return true
	}
	if strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">") {
		return true
	}
	if strings.Contains(v, "|") && (strings.Contains(strings.ToUpper(v), "PASS") || strings.Contains(strings.ToLower(v), "medium")) {
		return true
	}
	return false
}

func parseConfidence(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "high", "高":
		return "high"
	case "medium", "med", "中":
		return "medium"
	case "low", "低":
		return "low"
	default:
		return ""
	}
}

func parseVoteStatus(v string) (nodev1.DiscussionVoteStatus, bool) {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "PASS", "通过", "无新观点":
		return nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS, true
	case "BLOCKED", "阻塞":
		return nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_BLOCKED, true
	case "CONTINUE", "继续":
		return nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE, true
	default:
		return nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE, false
	}
}

func trimStance(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 64 {
		return string(r[:64]) + "…"
	}
	return s
}

// NormalizeStance canonicalizes a stance string for convergence comparison:
// lowercase, strip punctuation/whitespace, keep letters and digits.
func NormalizeStance(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
